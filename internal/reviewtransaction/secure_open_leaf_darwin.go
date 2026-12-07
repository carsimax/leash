package reviewtransaction

import (
	"errors"

	"golang.org/x/sys/unix"
)

// secureOpenLeafOperation opens name relative to parentFD; production uses
// unix.Openat and tests inject their own.
type secureOpenLeafOperation func(parentFD int, name string, flags int, mode uint32) (int, error)

// secureOpenLocalStoreLockLeaf opens the lock file itself below parentFD.
func secureOpenLocalStoreLockLeaf(parentFD int, name string, flags int, mode uint32) (int, error) {
	return secureOpenLocalStoreLockLeafWith(parentFD, name, flags, mode, unix.Openat)
}

// secureOpenLocalStoreLockLeafWith calls openat at most three times with the
// same arguments. It stops at the first result whose error is nil or is not
// ENOENT; after the third call it returns that call's result as is, without
// any pause between attempts.
func secureOpenLocalStoreLockLeafWith(parentFD int, name string, flags int, mode uint32, openat secureOpenLeafOperation) (int, error) {
	const attempts = 3
	var (
		fd  int
		err error
	)
	for attempt := 0; attempt < attempts; attempt++ {
		fd, err = openat(parentFD, name, flags, mode)
		if err == nil || !errors.Is(err, unix.ENOENT) {
			return fd, err
		}
	}
	return fd, err
}
