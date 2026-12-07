package reviewtransaction

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

var (
	// refusal:by-design world-action: the way out is restoring ownership or removing a symlink on disk, which no lsh command can do for the operator
	errUnsafeRARAuthorityPath   = errors.New("unsafe RAR authority path; restore trusted ownership of the reported path (chown on POSIX; takeown or icacls /setowner on Windows) or remove the symlink/reparse point, then rerun the command")
	errRARAuthorityPathReplaced = errors.New("RAR authority path changed during access")

	errFUSEProjectedRAROwnership error = errFUSEProjectedRAROwnershipType{innerErr: errUnsafeRARAuthorityPath}
)

// Filesystem primitives and probes, swappable by tests only.
var (
	rarPrivateDirectoryMkdir       func(string, fs.FileMode) error = os.Mkdir
	rarPrivateDirectoryChmod       func(string, fs.FileMode) error = repairPrivateRARDirectoryNoFollow
	rarPOSIXPrivateModeIneffective func(string) bool               = posixPrivateModeIneffective
	rarPOSIXFUSEProjectedOwnership func(string) (bool, error)      = posixFUSEProjectedOwnership
	rarCurrentEUID                 func() int                      = os.Geteuid
)

const (
	psPrivateDirectoryMode  fs.FileMode = 0o700
	psPrivateFileMode                   = 0o600
	psTempFileAttempts                  = 100
	psLockRetryInterval                 = 10 * time.Millisecond
	psSwitchRootRelative                = "lsh/" + rddModeSwitchDirectory + "/" + rarAuthorityDirectory + "/" + rarAuthorityVersion
	psSwitchRootPrivateFrom             = 2
)

// UnsafeRARPathError names a private RAR file or directory that failed the
// owner-only, no-symlink checks.
type UnsafeRARPathError struct {
	Path      string
	Directory bool
	Cause     error
}

func (err *UnsafeRARPathError) Error() string {
	return fmt.Sprintf("unsafe private RAR %s %q: %v", psKind(err.Directory), err.Path, err.Cause)
}

func (err *UnsafeRARPathError) Unwrap() error { return err.Cause }

// PrivateModeIneffectiveError refines an unsafe-directory refusal on a
// filesystem that cannot store private POSIX modes at all.
type PrivateModeIneffectiveError struct {
	Path      string
	Directory bool
	Cause     error
}

func (err *PrivateModeIneffectiveError) Error() string {
	return fmt.Sprintf("the filesystem hosting the private RAR %s %q cannot represent private POSIX modes: permissions stay world-accessible even after a successful chmod, so no chmod can repair it; remount the volume with POSIX metadata enabled (WSL DrvFS: add the metadata mount option), or move the repository to a filesystem that persists per-file permission modes", psKind(err.Directory), err.Path)
}

func (err *PrivateModeIneffectiveError) Unwrap() error { return err.Cause }

// errFUSEProjectedRAROwnershipType refuses a repository parent whose owner is
// projected by a FUSE mount and so cannot be repaired by chown.
type errFUSEProjectedRAROwnershipType struct {
	path     string
	innerErr error
}

func (e errFUSEProjectedRAROwnershipType) Error() string {
	return fmt.Sprintf("RAR authority parent %q is on a filesystem that projects a fixed owner for every path (a FUSE mount, such as ntfs-3g given a fixed user_id=), so its reported ownership cannot be repaired by changing it: remount without a fixed user_id=/uid= owner projection, or move the repository to a filesystem that persists real per-file ownership", e.path)
}

func (e errFUSEProjectedRAROwnershipType) Unwrap() error { return e.innerErr }

// Is matches any FUSE refusal with the same inner error, whatever its path.
func (e errFUSEProjectedRAROwnershipType) Is(target error) bool {
	other, ok := target.(errFUSEProjectedRAROwnershipType)
	return ok && psSameError(e.innerErr, other.innerErr)
}

func psSameError(left, right error) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	leftType := reflect.TypeOf(left)
	return leftType == reflect.TypeOf(right) && leftType.Comparable() && left == right
}

func psKind(directory bool) string {
	if directory {
		return "directory"
	}
	return "file"
}

func unsafeRARPathError(path string, directory bool) error {
	return &UnsafeRARPathError{Path: path, Directory: directory, Cause: errUnsafeRARAuthorityPath}
}

// psFirstError returns the first non-nil error, or fallback.
func psFirstError(fallback error, errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return fallback
}

// psSameObject reports whether every observation names one device and inode.
func psSameObject(first fs.FileInfo, rest ...fs.FileInfo) bool {
	for _, info := range rest {
		if !os.SameFile(first, info) {
			return false
		}
	}
	return true
}

func validatePrivateRARFile(path string) error { return validatePrivateRARPath(path, false) }

func validatePrivateRARDirectory(path string) error { return validatePrivateRARPath(path, true) }

// validatePrivateRARPath checks that path is an existing private object of the
// requested kind and that it stays the same object while it is opened.
func validatePrivateRARPath(path string, directory bool) error {
	first, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if rarPathUnsafe(path, first) || first.IsDir() != directory || !privateRARPathSafe(path, first) {
		return unsafeRARPathError(path, directory)
	}
	file, err := openRARPathNoFollow(path, directory)
	if err != nil {
		return err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil {
		return err
	}
	second, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !psSameObject(first, opened, second) || !privateOpenRARPathSafe(file, opened) {
		return errRARAuthorityPathReplaced
	}
	return nil
}

// readPrivateRARFile reads a private regular file of 1..rarAuthorityMaxBytes
// bytes, refusing any replacement observed during the read.
func readPrivateRARFile(path string) ([]byte, error) {
	first, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if rarPathUnsafe(path, first) || !first.Mode().IsRegular() || !privateRARPathSafe(path, first) {
		return nil, unsafeRARPathError(path, false)
	}
	file, err := openRARPathNoFollow(path, false)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !opened.Mode().IsRegular() || !psSameObject(first, opened) || !privateOpenRARPathSafe(file, opened) {
		return nil, errRARAuthorityPathReplaced
	}
	if opened.Size() < 1 || opened.Size() > rarAuthorityMaxBytes {
		return nil, errors.New("RAR authority file size is invalid")
	}
	payload, err := io.ReadAll(io.LimitReader(file, rarAuthorityMaxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(payload) > rarAuthorityMaxBytes {
		return nil, errors.New("RAR authority file exceeds size limit")
	}
	after, err := file.Stat()
	if err != nil {
		return nil, err
	}
	current, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !psSameObject(first, opened, after, current) || after.Size() != int64(len(payload)) || !privateOpenRARPathSafe(file, after) {
		return nil, errRARAuthorityPathReplaced
	}
	return payload, nil
}

// createPrivateRARFile exclusively creates path as an owner-only regular file
// without following a symlink at the final component.
func createPrivateRARFile(path string) (*os.File, error) {
	fd, err := unix.Open(path, unix.O_RDWR|unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC|unix.O_NOFOLLOW, psPrivateFileMode)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: path, Err: err}
	}
	file := os.NewFile(uintptr(fd), path)
	opened, statErr := file.Stat()
	var current fs.FileInfo
	var lstatErr error
	if statErr == nil {
		current, lstatErr = os.Lstat(path)
	}
	if statErr != nil || lstatErr != nil || !opened.Mode().IsRegular() ||
		!psSameObject(opened, current) || !privateOpenRARPathSafe(file, opened) {
		_ = file.Close()
		_ = os.Remove(path)
		return nil, psFirstError(errUnsafeRARAuthorityPath, statErr, lstatErr)
	}
	return file, nil
}

// createPrivateRARTempFile creates a fresh private file named
// .rar-<32 hex> in dir.
func createPrivateRARTempFile(dir string) (*os.File, error) {
	for range psTempFileAttempts {
		owner, err := newStoreLockOwner()
		if err != nil {
			return nil, err
		}
		file, err := createPrivateRARFile(filepath.Join(dir, ".rar-"+owner.OwnerID))
		if err == nil {
			return file, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
	}
	return nil, errors.New("cannot allocate private RAR temporary file")
}

// createPrivateRARDirectory creates path owner-only, or repairs an existing
// empty one, and reports whether this call created it. A refused directory is
// left on disk so the printed repair can name it.
func createPrivateRARDirectory(path string) (bool, error) {
	created := true
	if err := rarPrivateDirectoryMkdir(path, psPrivateDirectoryMode); err != nil {
		if !errors.Is(err, fs.ErrExist) {
			return false, err
		}
		created = false
	}
	if err := repairAndValidatePrivateRARDirectory(path); err != nil {
		return false, err
	}
	return created, nil
}

// repairAndValidatePrivateRARDirectory validates path as a private directory,
// attempting one chmod repair when the first validation fails.
func repairAndValidatePrivateRARDirectory(path string) error {
	err := validatePrivateRARDirectory(path)
	if err != nil {
		if chmodErr := rarPrivateDirectoryChmod(path, psPrivateDirectoryMode); chmodErr == nil {
			err = validatePrivateRARDirectory(path)
		}
	}
	return refinePrivateModeRepairFailure(path, err)
}

// refinePrivateModeRepairFailure turns an unsafe-directory refusal into the
// capability diagnostic when the directory is ours, still weak, and its
// filesystem cannot hold private modes.
func refinePrivateModeRepairFailure(path string, err error) error {
	var unsafe *UnsafeRARPathError
	if err == nil || !errors.As(err, &unsafe) {
		return err
	}
	info, statErr := os.Lstat(path)
	if statErr != nil || info.Mode()&fs.ModeSymlink != 0 || !info.IsDir() ||
		!psOwnedBy(info, os.Geteuid()) || info.Mode().Perm()&0o077 == 0 {
		return err
	}
	if !rarPOSIXPrivateModeIneffective(path) {
		return err
	}
	return &PrivateModeIneffectiveError{Path: path, Directory: true, Cause: err}
}

// ensureRARSwitchRoot validates, and when create is set builds, the
// kill-switch root <commonDir>/lsh/review-mode/rar-authority/v1.
func ensureRARSwitchRoot(commonDir, root string, create bool) error {
	return ensureRARDirectoryChain(commonDir, root, psSwitchRootRelative, psSwitchRootPrivateFrom, create)
}

func ensureRARDirectoryChain(commonDir, root, want string, privateFrom int, create bool) error {
	commonDir, root = filepath.Clean(commonDir), filepath.Clean(root)
	relative, err := filepath.Rel(commonDir, root)
	if err != nil || psEscapes(relative) || relative == "." {
		return errors.New("RAR authority root escapes the Git common directory")
	}
	if relative != want {
		return errors.New("RAR authority root is not the canonical Git-common-dir path")
	}
	if err := validateRARRepositoryParent(commonDir); err != nil {
		return fmt.Errorf("validate RAR Git common directory %q: %w", commonDir, err)
	}
	current := commonDir
	for index, component := range strings.Split(relative, string(filepath.Separator)) {
		next, err := psEnsureComponent(current, component, create)
		if err != nil {
			return err
		}
		current = next
		if index >= privateFrom {
			if err := repairAndValidatePrivateRARDirectory(current); err != nil {
				return fmt.Errorf("validate private RAR directory %q: %w", current, err)
			}
			continue
		}
		if err := validateRARRepositoryParent(current); err != nil {
			return fmt.Errorf("validate RAR repository parent %q: %w", current, err)
		}
	}
	return nil
}

// ensurePrivateRARDirectoryTree validates every directory from base down to
// dir as private, creating missing ones when create is set.
func ensurePrivateRARDirectoryTree(base, dir string, create bool) error {
	base, dir = filepath.Clean(base), filepath.Clean(dir)
	relative, err := filepath.Rel(base, dir)
	if err != nil || psEscapes(relative) {
		return errors.New("RAR private directory escapes repository root")
	}
	if err := validatePrivateRARDirectory(base); err != nil {
		return fmt.Errorf("validate RAR directory root %q: %w", base, err)
	}
	if relative == "." {
		return nil
	}
	current := base
	for _, component := range strings.Split(relative, string(filepath.Separator)) {
		next, err := psEnsureComponent(current, component, create)
		if err != nil {
			return err
		}
		current = next
		info, err := os.Lstat(current)
		if err != nil {
			return err
		}
		if rarPathUnsafe(current, info) || !info.IsDir() {
			return unsafeRARPathError(current, true)
		}
		if err := validatePrivateRARDirectory(current); err != nil {
			return fmt.Errorf("validate nested private RAR directory %q: %w", current, err)
		}
	}
	return nil
}

func psEscapes(relative string) bool {
	return relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative)
}

// psEnsureComponent observes parent/component, creating it as a private
// directory (and syncing parent) when it is missing and create is set.
func psEnsureComponent(parent, component string, create bool) (string, error) {
	if component == "" || component == "." || component == ".." {
		return "", errUnsafeRARAuthorityPath
	}
	path := filepath.Join(parent, component)
	_, err := os.Lstat(path)
	if create && errors.Is(err, fs.ErrNotExist) {
		created, createErr := createPrivateRARDirectory(path)
		if createErr != nil {
			return "", createErr
		}
		if created {
			if syncErr := SyncReviewDirectory(parent); syncErr != nil {
				return "", syncErr
			}
		}
		_, err = os.Lstat(path)
	}
	if err != nil {
		return "", err
	}
	return path, nil
}

// validateRARRepositoryParent accepts a real directory owned by
// rarCurrentEUID, whatever its mode, that stays the same object while opened.
func validateRARRepositoryParent(path string) error {
	first, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if rarPathUnsafe(path, first) || !first.IsDir() {
		return errUnsafeRARAuthorityPath
	}
	if !rarRepositoryDirectorySafe(path, first) {
		return formatRARAuthorityRefusal(path)
	}
	file, err := openRARPathNoFollow(path, true)
	if err != nil {
		return err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil {
		return err
	}
	second, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !psSameObject(first, opened, second) || !rarRepositoryOpenDirectorySafe(file, opened) {
		return errRARAuthorityPathReplaced
	}
	return nil
}

// formatRARAuthorityRefusal explains a repository parent with a foreign owner.
func formatRARAuthorityRefusal(path string) error {
	if projected, err := rarPOSIXFUSEProjectedOwnership(path); err == nil && projected {
		return errFUSEProjectedRAROwnershipType{path: path, innerErr: errUnsafeRARAuthorityPath}
	}
	return fmt.Errorf("RAR authority parent %q is owned by %s, which is neither the current user nor a trusted administrative authority: %w",
		path, rarRepositoryOwnerDescription(path), errUnsafeRARAuthorityPath)
}

func rarRepositoryOwnerDescription(path string) string {
	info, err := os.Lstat(path)
	if err != nil {
		return "an unreadable owner"
	}
	owner, ok := psOwnerUID(info)
	if !ok {
		return "an unreadable owner"
	}
	return fmt.Sprintf("uid %d (current euid %d)", owner, rarCurrentEUID())
}

// publishPrivateRARImmutable publishes payload at path exactly once: identical
// bytes already there are a no-op, different bytes are a conflict, and an
// existing slot is never overwritten.
func publishPrivateRARImmutable(path string, payload []byte) error {
	if len(payload) == 0 || len(payload) > rarAuthorityMaxBytes {
		return errors.New("RAR immutable payload size is invalid")
	}
	dir := filepath.Dir(path)
	if err := validatePrivateRARDirectory(dir); err != nil {
		return err
	}
	existing, err := readPrivateRARFile(path)
	switch {
	case err == nil:
		if !bytes.Equal(existing, payload) {
			return &RARAuthorityConflictError{Slot: path}
		}
		return SyncReviewDirectory(dir)
	case !errors.Is(err, fs.ErrNotExist):
		return err
	}

	tempPath, err := psWritePrivateTemp(dir, payload)
	if tempPath != "" {
		defer os.Remove(tempPath)
	}
	if err != nil {
		return err
	}
	if err := validatePrivateRARFile(tempPath); err != nil {
		return err
	}
	if err := publishNoReplace(tempPath, path); err != nil {
		if !errors.Is(err, fs.ErrExist) {
			return err
		}
		existing, readErr := readPrivateRARFile(path)
		if readErr != nil {
			return readErr
		}
		if !bytes.Equal(existing, payload) {
			return &RARAuthorityConflictError{Slot: path}
		}
	}
	if err := validatePrivateRARFile(path); err != nil {
		return err
	}
	return SyncReviewDirectory(dir)
}

// psWritePrivateTemp writes payload durably to a new private temporary file in
// dir and returns its path (also on failure, once the file exists).
func psWritePrivateTemp(dir string, payload []byte) (string, error) {
	file, err := createPrivateRARTempFile(dir)
	if err != nil {
		return "", err
	}
	path := file.Name()
	if _, err := file.Write(payload); err != nil {
		_ = file.Close()
		return path, err
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return path, err
	}
	return path, file.Close()
}

// acquireRARAuthorityLock takes the owner-only advisory lock file at path,
// creating it on first use, within the bounded maintenance wait.
func acquireRARAuthorityLock(ctx context.Context, path string) (*storeLock, error) {
	dir := filepath.Dir(path)
	if err := validatePrivateRARDirectory(dir); err != nil {
		return nil, err
	}
	if err := psEnsureLockFile(dir, path); err != nil {
		return nil, err
	}
	if err := validatePrivateRARFile(path); err != nil {
		return nil, err
	}
	lock, err := acquireBoundedRARLock(ctx, func() (*storeLock, error) {
		return acquirePrivateRARLocalStoreLock(path)
	})
	if err != nil {
		return nil, err
	}
	opened, statErr := lock.file.Stat()
	var current fs.FileInfo
	var lstatErr error
	if statErr == nil {
		current, lstatErr = os.Lstat(path)
	}
	if statErr != nil || lstatErr != nil || !psSameObject(opened, current) || !privateOpenRARPathSafe(lock.file, opened) {
		_ = lock.release()
		return nil, psFirstError(errRARAuthorityPathReplaced, statErr, lstatErr)
	}
	return lock, nil
}

func psEnsureLockFile(dir, path string) error {
	_, err := os.Lstat(path)
	if err == nil {
		return nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	file, err := createPrivateRARFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrExist) {
			return nil
		}
		return err
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return SyncReviewDirectory(dir)
}

// acquirePrivateRARLocalStoreLock makes one non-blocking attempt on the lock
// file and records a fresh owner when it succeeds.
func acquirePrivateRARLocalStoreLock(path string) (*storeLock, error) {
	file, err := secureOpenLocalStoreLock(path)
	if err != nil {
		return nil, err
	}
	opened, statErr := file.Stat()
	var current fs.FileInfo
	var lstatErr error
	if statErr == nil {
		current, lstatErr = os.Lstat(path)
	}
	if statErr != nil || lstatErr != nil || !opened.Mode().IsRegular() ||
		!psSameObject(opened, current) || !privateOpenRARPathSafe(file, opened) {
		_ = file.Close()
		return nil, psFirstError(errRARAuthorityPathReplaced, statErr, lstatErr)
	}
	acquired, err := tryLockFile(file)
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	if !acquired {
		_ = file.Close()
		return nil, storeLockBusyError{}
	}
	owner, err := newStoreLockOwner()
	if err == nil {
		err = psWriteLockOwner(file, owner)
	}
	if err != nil {
		_ = unlockFile(file)
		_ = file.Close()
		return nil, fmt.Errorf("write RAR authority lock owner: %w", err)
	}
	return &storeLock{file: file, owner: owner}, nil
}

func psWriteLockOwner(file *os.File, owner storeLockOwner) error {
	payload, err := json.Marshal(owner)
	if err != nil {
		return err
	}
	if err := file.Truncate(0); err != nil {
		return err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if _, err := file.Write(append(payload, '\n')); err != nil {
		return err
	}
	return file.Sync()
}

// acquireBoundedRARLock retries a busy acquire every 10ms until it succeeds,
// the context ends, or maintenanceLockTimeout passes. A cancelled context still
// makes one attempt.
func acquireBoundedRARLock(ctx context.Context, acquire func() (*storeLock, error)) (*storeLock, error) {
	timeout := maintenanceLockTimeout
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	for {
		lock, err := acquire()
		if err == nil {
			return lock, nil
		}
		if !errors.Is(err, ErrConcurrentUpdate) {
			return nil, err
		}
		retry := time.NewTimer(psLockRetryInterval)
		select {
		case <-ctx.Done():
			retry.Stop()
			return nil, &AuthorityLockCancelledError{Cause: ctx.Err()}
		case <-deadline.C:
			retry.Stop()
			return nil, &AuthorityLockTimeoutError{Timeout: timeout}
		case <-retry.C:
		}
	}
}
