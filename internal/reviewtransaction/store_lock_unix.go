package reviewtransaction

import (
	"errors"
	"os"
	"syscall"
)

// tryLockFile attempts a non-blocking exclusive flock on file.
func tryLockFile(file *os.File) (bool, error) {
	return tryLockFileMode(file, true)
}

// tryLockFileMode makes exactly one non-blocking flock attempt. A holder that
// refuses the request yields (false, nil); any other failure, including EINTR,
// is reported unchanged and never retried.
func tryLockFileMode(file *os.File, exclusive bool) (bool, error) {
	how := syscall.LOCK_SH | syscall.LOCK_NB
	if exclusive {
		how = syscall.LOCK_EX | syscall.LOCK_NB
	}
	err := syscall.Flock(int(file.Fd()), how)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
		return false, nil
	}
	return false, err
}

// unlockFile drops whatever flock the descriptor holds.
func unlockFile(file *os.File) error {
	return syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
}
