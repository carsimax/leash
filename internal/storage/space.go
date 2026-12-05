// Package storage reports free disk space and renders byte counts.
package storage

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"syscall"
)

// statfs is the filesystem query. It is a variable only so that tests can
// make it fail; nothing else replaces it.
var statfs = syscall.Statfs

// AvailableBytes returns how many bytes an unprivileged user can still write
// on the volume that holds path. The path does not have to exist yet: the
// nearest existing ancestor directory is queried instead.
func AvailableBytes(path string) (int64, error) {
	dir, err := existingDirectory(path)
	if err != nil {
		return 0, err
	}
	var stat syscall.Statfs_t
	if err := statfs(dir, &stat); err != nil {
		if errors.Is(err, syscall.EACCES) {
			return 0, permissionDenied(dir)
		}
		return 0, fmt.Errorf("statfs %q: %w", dir, err)
	}
	return saturatingProduct(uint64(stat.Bavail), uint64(stat.Bsize)), nil
}

// existingDirectory climbs lexically from path, exactly as given, to the
// first candidate that is a directory. Only a missing or non-directory
// candidate lets the climb continue; any other stat failure ends it.
func existingDirectory(path string) (string, error) {
	for candidate := path; ; {
		info, err := os.Stat(candidate)
		switch {
		case err == nil:
			if info.IsDir() {
				return candidate, nil
			}
		case errors.Is(err, os.ErrPermission):
			return "", permissionDenied(candidate)
		case !errors.Is(err, os.ErrNotExist):
			return "", fmt.Errorf("stat %q: %w", candidate, err)
		}
		parent := filepath.Dir(candidate)
		if parent == candidate {
			// Only reachable when even the filesystem root cannot be found.
			return "", fmt.Errorf("no existing ancestor found for %q", candidate)
		}
		candidate = parent
	}
}

func permissionDenied(path string) error {
	return fmt.Errorf("permission denied checking space at %q", path)
}

// saturatingProduct multiplies two kernel counters and clamps the result to
// the largest int64 instead of wrapping.
func saturatingProduct(a, b uint64) int64 {
	if b != 0 && a > math.MaxInt64/b {
		return math.MaxInt64
	}
	return int64(a * b)
}
