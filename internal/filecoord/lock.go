// Package filecoord provides a cooperative, per-target file lock. Callers
// that all use this package can serialize work on one target path across
// processes. It protects nothing against writers that do not use it.
//
// The lock for a target is a file inside a caller-supplied lock root, named
// after the SHA-256 of the target's cleaned absolute path. Identity is
// lexical: two spellings of one file (through a symlink, or in another letter
// case) are two locks, so callers must pass canonical targets. The target
// itself is never opened. Locking is delegated to
// reviewtransaction.AcquireAuthorityFileLock, so a lease excludes every other
// holder of the same lock file that uses that primitive.
package filecoord

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// Lease is a held lock. Release it exactly when the protected work is done;
// the kernel also drops it when the process exits.
type Lease struct {
	// Release steps. A lease from Acquire sets only unlock; file and close
	// exist so a lease can be assembled from separate unlock and close steps.
	file   *os.File
	unlock func(*os.File) error
	close  func() error

	once   sync.Once
	result error
}

// Release gives the lock up. It runs the unlock step and then the close step,
// both even when the first fails, and reports their failures as one
// *OperationalError. Later and concurrent calls return the first call's
// result without repeating the steps. A nil or zero lease releases nothing.
// The lock file is emptied and kept.
func (l *Lease) Release() error {
	if l == nil {
		return nil
	}
	l.once.Do(func() {
		var failures []error
		if l.unlock != nil {
			if err := l.unlock(l.file); err != nil {
				failures = append(failures, err)
			}
		}
		if l.close != nil {
			if err := l.close(); err != nil {
				failures = append(failures, err)
			}
		}
		if len(failures) > 0 {
			l.result = &OperationalError{Cause: errors.Join(failures...)}
		}
	})
	return l.result
}

// LockPath returns the lock file path for target under lockRoot without
// touching the filesystem. The root must be absolute; the target is made
// absolute against the working directory. The root is validated first.
func LockPath(lockRoot, target string) (string, error) {
	if lockRoot == "" || strings.ContainsRune(lockRoot, 0) || !filepath.IsAbs(lockRoot) {
		return "", &InvalidRootError{}
	}
	if target == "" || strings.ContainsRune(target, 0) {
		return "", &InvalidTargetError{}
	}
	absolute, err := filepath.Abs(target)
	if err != nil {
		return "", &InvalidTargetError{}
	}
	// Abs cleans its result, so absolute is the lexical identity of target.
	key := sha256.Sum256([]byte(absolute))
	return filepath.Join(lockRoot, hex.EncodeToString(key[:])+".lock"), nil
}

// Acquire makes one non-blocking attempt to take the exclusive lease for
// target. A lock held by anyone else, in this process or another, gives a
// *BusyError at once; the caller owns any retry. ctx is consulted once,
// before the attempt, because there is no wait to cancel: a done context
// gives an *OperationalError and leaves the filesystem untouched. The lock
// root must be a canonical path, since the lock primitive refuses a symlink
// in any component.
func Acquire(ctx context.Context, target, lockRoot string) (*Lease, error) {
	path, err := LockPath(lockRoot, target)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, &OperationalError{Cause: err}
	}
	lock, err := reviewtransaction.AcquireAuthorityFileLock(path)
	if errors.Is(err, reviewtransaction.ErrStoreLockContended) {
		return nil, &BusyError{Cause: err}
	}
	if err != nil {
		return nil, &OperationalError{Cause: err}
	}
	return &Lease{unlock: func(*os.File) error { return lock.Release() }}, nil
}
