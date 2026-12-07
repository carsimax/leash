package main

import (
	"os"
	"syscall"
)

// lockFile takes an exclusive flock on the file, waiting until it is free,
// and returns the function that releases it. When the lock cannot be taken
// the returned function does nothing.
func lockFile(file *os.File) func() {
	descriptor := int(file.Fd())
	if err := syscall.Flock(descriptor, syscall.LOCK_EX); err != nil {
		return func() {}
	}
	return func() {
		_ = syscall.Flock(descriptor, syscall.LOCK_UN)
	}
}
