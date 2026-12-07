package reviewtransaction

import (
	"errors"
	"io"
	"os"

	"golang.org/x/sys/unix"
)

// renameNoReplace is the exclusive rename system call. Tests replace it.
var renameNoReplace = unix.RenameatxNp

// publishNoReplace moves source to destination only when destination does
// not exist. Filesystems without exclusive rename fall back to an exclusive
// copy.
func publishNoReplace(source, destination string) error {
	err := renameNoReplace(unix.AT_FDCWD, source, unix.AT_FDCWD, destination, unix.RENAME_EXCL)
	if err == nil {
		return nil
	}
	if errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.EINVAL) || errors.Is(err, unix.ENOSYS) {
		return publishNoReplaceByCopy(source, destination)
	}
	return err
}

// publishNoReplaceByCopy creates destination exclusively, copies and syncs
// the source into it, then removes the source. A failed copy removes the
// partial destination.
func publishNoReplaceByCopy(source, destination string) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer func() { _ = input.Close() }()
	info, err := input.Stat()
	if err != nil {
		return err
	}
	output, err := os.OpenFile(destination, os.O_RDWR|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(output, input); err != nil {
		_ = output.Close()
		_ = os.Remove(destination)
		return err
	}
	if err := output.Sync(); err != nil {
		_ = output.Close()
		_ = os.Remove(destination)
		return err
	}
	if err := output.Close(); err != nil {
		_ = os.Remove(destination)
		return err
	}
	return os.Remove(source)
}

// replaceFileAtomic renames source over destination, replacing it.
func replaceFileAtomic(source, destination string) error {
	return os.Rename(source, destination)
}
