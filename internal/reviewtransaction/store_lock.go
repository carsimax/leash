package reviewtransaction

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const storeLockSchema = "lsh.review-store-lock/v1"

// maintenanceLockMode selects the flock kind of a maintenance lease.
type maintenanceLockMode bool

const (
	maintenanceShared    maintenanceLockMode = false
	maintenanceExclusive maintenanceLockMode = true
)

// maintenanceLockTimeout bounds every maintenance lease wait. Each acquisition
// reads it once; tests shorten it.
var maintenanceLockTimeout = 2 * time.Second

// slMaintenancePollInterval is the pause between two lease attempts.
const slMaintenancePollInterval = 10 * time.Millisecond

// slMaintenanceLockName is the file name of the canonical maintenance lease.
const slMaintenanceLockName = "REVIEW-MAINTENANCE.lock"

var ErrAuthorityLockTimeout = errors.New("authority lock acquisition timed out")

var ErrAuthorityLockCancelled = errors.New("authority lock acquisition cancelled")

// ErrStoreLockContended means the non-blocking lock call was refused and the
// guarded work never started. It is narrower than ErrConcurrentUpdate.
var ErrStoreLockContended = errors.New("authoritative review store advisory lock is held")

// AuthorityLockTimeoutError reports that the bounded lease wait expired.
type AuthorityLockTimeoutError struct {
	Timeout time.Duration
}

func (e *AuthorityLockTimeoutError) Error() string {
	return fmt.Sprintf("%s after %s", ErrAuthorityLockTimeout.Error(), e.Timeout)
}

func (e *AuthorityLockTimeoutError) Unwrap() error {
	return ErrAuthorityLockTimeout
}

// AuthorityLockCancelledError reports that the caller's context ended the
// lease wait.
type AuthorityLockCancelledError struct {
	Cause error
}

func (e *AuthorityLockCancelledError) Error() string {
	if e.Cause == nil {
		return ErrAuthorityLockCancelled.Error()
	}
	return fmt.Sprintf("%s: %v", ErrAuthorityLockCancelled.Error(), e.Cause)
}

func (e *AuthorityLockCancelledError) Unwrap() []error {
	if e.Cause == nil {
		return []error{ErrAuthorityLockCancelled}
	}
	return []error{ErrAuthorityLockCancelled, e.Cause}
}

// storeLockBusyError is the contention refusal: another descriptor holds the
// flock. The owner payload on disk is never treated as proof of the holder.
type storeLockBusyError struct{}

func (storeLockBusyError) Error() string {
	return fmt.Sprintf("%s: %s; persisted PID and host metadata are not current-holder proof",
		ErrConcurrentUpdate.Error(), ErrStoreLockContended.Error())
}

func (storeLockBusyError) Unwrap() []error {
	return []error{ErrStoreLockContended, ErrConcurrentUpdate}
}

// StoreLockPreAcquisitionError classifies a failure that happened before the
// lock was held, so nothing was mutated.
type StoreLockPreAcquisitionError struct {
	Err error
}

func (e *StoreLockPreAcquisitionError) Error() string {
	if e == nil || e.Err == nil {
		// refusal:by-design world-action: the cause-less form carries no condition to resolve; the wrapped cause names what to fix on the machine
		return "review store lock could not be acquired"
	}
	return fmt.Sprintf("review store lock could not be acquired: %v", e.Err)
}

func (e *StoreLockPreAcquisitionError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// storeLockOwner is the one-line JSON hint written into a held store lock.
// Its keys are an on-disk contract read by status.go.
type storeLockOwner struct {
	Schema     string    `json:"schema"`
	OwnerID    string    `json:"owner_id"`
	PID        int       `json:"pid"`
	Host       string    `json:"host"`
	AcquiredAt time.Time `json:"acquired_at"`
}

// storeLock is a held flock on a lock file, optionally together with the
// shared maintenance lease that was taken before it.
type storeLock struct {
	file        *os.File
	owner       storeLockOwner
	maintenance *MaintenanceLock
}

// MaintenanceLock is a held shared or exclusive maintenance lease.
type MaintenanceLock struct {
	lock *storeLock
}

// AuthorityFileLock is the store lock offered to other packages; it never
// takes a maintenance lease.
type AuthorityFileLock struct {
	lock *storeLock
}

func newStoreLockOwner() (storeLockOwner, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return storeLockOwner{}, fmt.Errorf("generate review store lock owner: %w", err)
	}
	host, err := os.Hostname()
	if err != nil {
		host = "unknown"
	}
	return storeLockOwner{
		Schema:     storeLockSchema,
		OwnerID:    hex.EncodeToString(id[:]),
		PID:        os.Getpid(),
		Host:       host,
		AcquiredAt: time.Now().UTC(),
	}, nil
}

// acquireStoreLock takes the shared maintenance lease first when path lies
// under an authority root, then the exclusive store lock.
func acquireStoreLock(path string) (*storeLock, error) {
	leasePath, err := maintenanceLockPathForStoreLock(path)
	if err != nil {
		return nil, err
	}
	if leasePath == "" {
		return acquireLocalStoreLock(path)
	}
	lease, err := acquireMaintenanceLock(context.Background(), leasePath, maintenanceShared)
	if err != nil {
		return nil, err
	}
	lock, err := acquireLocalStoreLock(path)
	if err != nil {
		_ = lease.Release()
		return nil, err
	}
	lock.maintenance = lease
	return lock, nil
}

// acquireLocalStoreLock makes one non-blocking attempt at the exclusive store
// lock and, once held, replaces the file content with a fresh owner payload.
func acquireLocalStoreLock(path string) (*storeLock, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, &StoreLockPreAcquisitionError{Err: err}
	}
	file, err := secureOpenLocalStoreLock(path)
	if err != nil {
		return nil, &StoreLockPreAcquisitionError{Err: err}
	}
	locked, err := tryLockFile(file)
	if err != nil {
		_ = file.Close()
		return nil, &StoreLockPreAcquisitionError{Err: fmt.Errorf("acquire bounded review store lock: %w", err)}
	}
	if !locked {
		_ = file.Close()
		return nil, storeLockBusyError{}
	}
	abandon := func() {
		_ = unlockFile(file)
		_ = file.Close()
	}
	owner, err := newStoreLockOwner()
	if err != nil {
		abandon()
		return nil, err
	}
	payload, err := json.Marshal(owner)
	if err != nil {
		abandon()
		return nil, err
	}
	if err := slWriteOwnerPayload(file, append(payload, '\n')); err != nil {
		abandon()
		return nil, fmt.Errorf("write review store lock owner: %w", err)
	}
	return &storeLock{file: file, owner: owner}, nil
}

// slWriteOwnerPayload replaces the whole content of file with payload and
// syncs it, stopping at the first failing step.
func slWriteOwnerPayload(file *os.File, payload []byte) error {
	if err := file.Truncate(0); err != nil {
		return err
	}
	if _, err := file.Seek(0, 0); err != nil {
		return err
	}
	if _, err := file.Write(payload); err != nil {
		return err
	}
	return file.Sync()
}

// release empties the lock file while the flock is still held, then unlocks,
// closes and drops any maintenance lease. Every step runs even when an earlier
// one failed. The file is never removed, and a second call is a no-op.
func (lock *storeLock) release() error {
	if lock == nil || lock.file == nil {
		return nil
	}
	truncateErr := lock.file.Truncate(0)
	unlockErr := unlockFile(lock.file)
	closeErr := lock.file.Close()
	lock.file = nil
	var maintenanceErr error
	if lock.maintenance != nil {
		maintenanceErr = lock.maintenance.Release()
		lock.maintenance = nil
	}
	return errors.Join(truncateErr, unlockErr, closeErr, maintenanceErr)
}

// AcquireAuthorityFileLock takes the exclusive store lock at path without a
// maintenance lease, whatever directory it lives in.
func AcquireAuthorityFileLock(path string) (*AuthorityFileLock, error) {
	lock, err := acquireLocalStoreLock(path)
	if err != nil {
		return nil, err
	}
	return &AuthorityFileLock{lock: lock}, nil
}

func (l *AuthorityFileLock) Release() error {
	if l == nil || l.lock == nil {
		return nil
	}
	err := l.lock.release()
	l.lock = nil
	return err
}

func (l *MaintenanceLock) Release() error {
	if l == nil {
		return nil
	}
	return l.lock.release()
}

// AcquireReviewMaintenanceExclusive takes the exclusive maintenance lease of
// the repository's review store. The caller must bound the wait with a
// context deadline.
func AcquireReviewMaintenanceExclusive(ctx context.Context, repo string) (*MaintenanceLock, error) {
	if _, ok := ctx.Deadline(); !ok {
		return nil, errors.New("maintenance lock requires a context deadline")
	}
	authorityRoot, _, err := reviewAuthorityRoot(ctx, repo)
	if err != nil {
		return nil, err
	}
	return acquireMaintenanceLock(ctx, filepath.Join(filepath.Dir(authorityRoot), slMaintenanceLockName), maintenanceExclusive)
}

func acquireMaintenanceLock(ctx context.Context, path string, mode maintenanceLockMode) (*MaintenanceLock, error) {
	return acquireMaintenanceLockInternal(ctx, path, mode, false)
}

// acquireMaintenanceLockInternal polls for the lease until it is held, the
// context ends, or maintenanceLockTimeout expires. A fresh descriptor is
// opened on every pass and closed again while waiting.
func acquireMaintenanceLockInternal(ctx context.Context, path string, mode maintenanceLockMode, allowPreparedBatch bool) (*MaintenanceLock, error) {
	if err := ensureMaintenanceLockPath(path); err != nil {
		return nil, err
	}
	timeout := maintenanceLockTimeout
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		if err := ctx.Err(); err != nil {
			return nil, &AuthorityLockCancelledError{Cause: err}
		}
		info, err := os.Lstat(path)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		if err == nil && !info.Mode().IsRegular() {
			return nil, errors.New("maintenance lock is not a regular file")
		}
		file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
		if err != nil {
			return nil, err
		}
		locked, err := tryLockFileMode(file, bool(mode))
		if err != nil {
			_ = file.Close()
			return nil, err
		}
		if locked {
			lease := &MaintenanceLock{lock: &storeLock{file: file}}
			if !allowPreparedBatch && filepath.Base(path) == slMaintenanceLockName {
				if err := ensureNoPreparedCompactBatchReconciliation(filepath.Join(filepath.Dir(path), "review-transactions")); err != nil {
					_ = lease.Release()
					return nil, err
				}
			}
			return lease, nil
		}
		_ = file.Close()
		select {
		case <-ctx.Done():
			return nil, &AuthorityLockCancelledError{Cause: ctx.Err()}
		case <-timer.C:
			return nil, &AuthorityLockTimeoutError{Timeout: timeout}
		case <-time.After(slMaintenancePollInterval):
		}
	}
}

// ensureMaintenanceLockPath prepares the directory chain of an absolute lease
// path and then refuses it unless every ancestor is a real directory. It may
// leave newly created directories behind when it refuses, and it never
// creates the lock file.
func ensureMaintenanceLockPath(path string) error {
	if !filepath.IsAbs(path) {
		return fmt.Errorf("maintenance lock path %q must be absolute", path)
	}
	dir := filepath.Dir(path)
	for current := dir; ; {
		info, err := os.Lstat(current)
		if err == nil {
			if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
				return fmt.Errorf("maintenance authority component %q is not a directory", current)
			}
			break
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		parent := filepath.Dir(current)
		if parent == current {
			return err
		}
		current = parent
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for current := dir; ; {
		info, err := os.Lstat(current)
		if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return fmt.Errorf("maintenance authority component %q is unsafe", current)
		}
		parent := filepath.Dir(current)
		if parent == current {
			return nil
		}
		current = parent
	}
}

// maintenanceLockPathForStoreLock names the maintenance lease that guards a
// store lock under an authority root, or "" when path is under none.
func maintenanceLockPathForStoreLock(path string) (string, error) {
	clean := filepath.Clean(path)
	roots := slAuthorityRoots(clean)
	switch len(roots) {
	case 0:
		return "", nil
	case 1:
	default:
		return "", errors.New("review store lock path has ambiguous authority roots")
	}
	rel, err := filepath.Rel(roots[0], clean)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, "../") {
		return "", errors.New("review store lock path escapes canonical authority")
	}
	return filepath.Join(filepath.Dir(roots[0]), slMaintenanceLockName), nil
}

// slAuthorityRoots lists every proper ancestor of the cleaned path that is a
// directory named review-transactions inside a directory named lsh, nearest
// first.
func slAuthorityRoots(clean string) []string {
	var roots []string
	for current := filepath.Dir(clean); ; {
		if filepath.Base(current) == "review-transactions" && filepath.Base(filepath.Dir(current)) == "lsh" {
			roots = append(roots, current)
		}
		parent := filepath.Dir(current)
		if parent == current {
			return roots
		}
		current = parent
	}
}
