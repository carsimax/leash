package reviewtransaction

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// secureOpenLocalStoreLock opens (creating when missing) the lock file at path
// without following a symlink anywhere below the walk anchor. The anchor is
// the Git common directory when path lies under exactly one authority root,
// and "/" otherwise. Only the file type of the result is checked.
func secureOpenLocalStoreLock(path string) (*os.File, error) {
	runSecureOpenLocalStoreLockBeforeOpen(path)
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	anchor, ok := secureLockRoot(abs)
	if !ok {
		anchor = string(filepath.Separator)
	}
	parentFD, err := secureOpenLockParent(anchor, filepath.Dir(abs))
	if err != nil {
		return nil, err
	}
	defer unix.Close(parentFD)

	leafFlags := unix.O_RDWR | unix.O_CREAT | unix.O_CLOEXEC | unix.O_NOFOLLOW | unix.O_NONBLOCK
	fd, err := secureOpenLocalStoreLockLeaf(parentFD, filepath.Base(abs), leafFlags, 0o600)
	if err != nil {
		return nil, err
	}
	var stat unix.Stat_t
	if err := unix.Fstat(fd, &stat); err != nil {
		_ = unix.Close(fd)
		return nil, err
	}
	if stat.Mode&unix.S_IFMT != unix.S_IFREG {
		_ = unix.Close(fd)
		return nil, fmt.Errorf("review store lock %q is not a regular file", path)
	}
	return os.NewFile(uintptr(fd), path), nil
}

// secureOpenLockParent returns a descriptor for the directory path itself,
// reached from an anchor descriptor one component at a time with O_NOFOLLOW.
// The anchor is root when path lies under it, else "/" with path walked as
// spelled. The anchor open itself follows symlinks. The caller closes the
// returned descriptor.
func secureOpenLockParent(root, path string) (int, error) {
	anchor := root
	relative := ""
	rel, err := filepath.Rel(root, path)
	if err == nil && rel != ".." && !strings.HasPrefix(rel, "../") && !filepath.IsAbs(rel) {
		relative = rel
	} else {
		anchor = "/"
		relative = strings.TrimPrefix(path, "/")
	}

	flags := secureDirectoryOpenFlags()
	fd, err := unix.Open(anchor, flags, 0)
	if err != nil {
		return -1, err
	}
	if relative == "." {
		return fd, nil
	}
	for _, component := range strings.Split(relative, "/") {
		if component == "" || component == "." {
			continue
		}
		next, err := unix.Openat(fd, component, flags|unix.O_NOFOLLOW, 0)
		if err != nil {
			_ = unix.Close(fd)
			return -1, err
		}
		_ = unix.Close(fd)
		fd = next
	}
	return fd, nil
}

// secureLockRoot reports the Git common directory that anchors the lock walk
// for path: the grandparent of its single lsh/review-transactions ancestor.
// No such ancestor, or more than one, reports none.
func secureLockRoot(path string) (string, bool) {
	roots := slAuthorityRoots(filepath.Clean(path))
	if len(roots) != 1 {
		return "", false
	}
	return filepath.Dir(filepath.Dir(roots[0])), true
}
