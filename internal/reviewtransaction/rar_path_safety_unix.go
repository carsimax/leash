package reviewtransaction

import (
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/unix"
)

// psOwnerUID returns the owner uid recorded in info's platform stat structure.
func psOwnerUID(info fs.FileInfo) (uint32, bool) {
	if info == nil {
		return 0, false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat == nil {
		return 0, false
	}
	return stat.Uid, true
}

// psOwnedBy reports whether info is owned by uid. A negative uid owns nothing.
func psOwnedBy(info fs.FileInfo, uid int) bool {
	owner, ok := psOwnerUID(info)
	return ok && uid >= 0 && uint64(owner) == uint64(uid)
}

// psPrivateInfo reports whether info is owned by the real effective user and
// grants nothing to group or other.
func psPrivateInfo(info fs.FileInfo) bool {
	return info != nil && psOwnedBy(info, os.Geteuid()) && info.Mode().Perm()&0o077 == 0
}

// rarPathUnsafe reports a missing observation or a symlink.
func rarPathUnsafe(_ string, info fs.FileInfo) bool {
	return info == nil || info.Mode()&fs.ModeSymlink != 0
}

func privateRARPathSafe(_ string, info fs.FileInfo) bool {
	return psPrivateInfo(info)
}

func privateOpenRARPathSafe(_ *os.File, info fs.FileInfo) bool {
	return psPrivateInfo(info)
}

// rarRepositoryDirectorySafe accepts a directory owned by rarCurrentEUID with
// any mode.
func rarRepositoryDirectorySafe(_ string, info fs.FileInfo) bool {
	return info != nil && info.IsDir() && psOwnedBy(info, rarCurrentEUID())
}

func rarRepositoryOpenDirectorySafe(_ *os.File, info fs.FileInfo) bool {
	return rarRepositoryDirectorySafe("", info)
}

// openRARPathNoFollow opens path read-only without following a symlink in any
// component: the parent is reached by a no-follow walk from the root and the
// final component is opened relative to it with O_NOFOLLOW.
func openRARPathNoFollow(path string, directory bool) (*os.File, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	parentFD, err := secureOpenLockParent("/", filepath.Dir(absolute))
	if err != nil {
		return nil, err
	}
	defer unix.Close(parentFD)

	flags := unix.O_RDONLY | unix.O_CLOEXEC | unix.O_NOFOLLOW
	if directory {
		flags |= unix.O_DIRECTORY
	} else {
		// A FIFO without a writer would block a plain read-only open forever;
		// O_NONBLOCK has no effect on regular files.
		flags |= unix.O_NONBLOCK
	}
	fd, err := psOpenatRetry(parentFD, filepath.Base(absolute), flags)
	if err != nil {
		return nil, &fs.PathError{Op: "openat", Path: absolute, Err: err}
	}
	return os.NewFile(uintptr(fd), absolute), nil
}

func psOpenatRetry(dirFD int, name string, flags int) (int, error) {
	for {
		fd, err := unix.Openat(dirFD, name, flags, 0)
		if err != unix.EINTR {
			return fd, err
		}
	}
}

// repairPrivateRARDirectoryNoFollow tightens an empty directory owned by the
// effective user to mode through its descriptor. It never follows a symlink and
// never repairs a directory that already holds entries.
func repairPrivateRARDirectoryNoFollow(path string, mode fs.FileMode) error {
	file, err := openRARPathNoFollow(path, true)
	if err != nil {
		return err
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !info.IsDir() || !psOwnedBy(info, os.Geteuid()) {
		return unsafeRARPathError(path, true)
	}
	names, err := file.Readdirnames(-1)
	if err != nil || len(names) > 0 {
		return unsafeRARPathError(path, true)
	}
	if err := file.Chmod(mode); err != nil {
		return err
	}
	info, err = file.Stat()
	if err != nil {
		return err
	}
	if !info.IsDir() || !privateOpenRARPathSafe(file, info) {
		return unsafeRARPathError(path, true)
	}
	return nil
}

// posixPrivateModeIneffective probes whether dir's filesystem keeps group or
// other bits after an explicit chmod to 0600. Any failure answers false.
func posixPrivateModeIneffective(dir string) bool {
	file, err := os.CreateTemp(dir, ".lsh-private-mode-probe-*")
	if err != nil {
		return false
	}
	defer file.Close()
	if err := os.Remove(file.Name()); err != nil {
		return false
	}
	if err := file.Chmod(0o600); err != nil {
		return false
	}
	info, err := file.Stat()
	if err != nil {
		return false
	}
	return info.Mode().Perm()&0o077 != 0
}
