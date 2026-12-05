// Package statecoord serializes read-modify-write cycles of the install state
// file across processes. It only locks; it never reads or writes the state
// file. The lock is the one reviewtransaction.AcquireAuthorityFileLock takes,
// so any holder of the same lock file through that primitive excludes
// WithLock and is excluded by it.
package statecoord

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
)

// LockPath returns the lock file path for the install state under homeDir.
// The home's symlinks are resolved first, so every spelling of one home maps
// to one lock. The home must exist: a mistyped home is an error and creates
// nothing.
func LockPath(homeDir string) (string, error) {
	resolved, err := filepath.EvalSymlinks(homeDir)
	if err != nil {
		return "", fmt.Errorf("resolve install state home: %w", err)
	}
	return state.Path(resolved) + ".lock", nil
}

// WithLock runs operation while holding the install state lock for homeDir
// and returns the operation's own error value. It makes one non-blocking
// attempt: when the lock is held by anyone else, including a caller in this
// process (the lock is not reentrant), it fails with an error that matches
// reviewtransaction.ErrStoreLockContended and operation does not run. Callers
// own any retry. The lock is released even when operation panics.
func WithLock(homeDir string, operation func() error) (err error) {
	path, err := LockPath(homeDir)
	if err != nil {
		return fmt.Errorf("acquire install state lock: %w", err)
	}
	lock, err := reviewtransaction.AcquireAuthorityFileLock(path)
	if err != nil {
		return fmt.Errorf("acquire install state lock: %w", err)
	}
	defer func() {
		if releaseErr := lock.Release(); releaseErr != nil {
			err = errors.Join(err, fmt.Errorf("release install state lock: %w", releaseErr))
		}
	}()
	return operation()
}
