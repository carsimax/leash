// Package pathidentity decides whether paths name the same directory by
// asking the operating system. Strings are never compared: only a lookup is
// right for symlinked ancestors, case-insensitive volumes and
// Unicode-equivalent names all at once.
package pathidentity

import (
	"os"
	"path/filepath"
)

// SameDirectory reports whether left and right both name one existing
// directory. Any lookup failure, and any operand that is not a directory,
// yields false, so a missing path is not even the same as itself.
func SameDirectory(left, right string) bool {
	leftInfo, ok := statDirectory(left)
	if !ok {
		return false
	}
	rightInfo, ok := statDirectory(right)
	return ok && os.SameFile(leftInfo, rightInfo)
}

// Contains reports whether path is the existing directory root or lies
// beneath it. The climb from path towards the filesystem root is lexical,
// while each level is identified by lookup, so a descendant that does not
// exist yet is decided by its deepest existing ancestor. Levels that are
// missing, unreadable or not directories are skipped.
func Contains(root, path string) bool {
	rootInfo, ok := statDirectory(root)
	if !ok {
		return false
	}
	candidate, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	for {
		if info, ok := statDirectory(candidate); ok && os.SameFile(rootInfo, info) {
			return true
		}
		parent := filepath.Dir(candidate)
		if parent == candidate {
			return false
		}
		candidate = parent
	}
}

// statDirectory follows symlinks and succeeds only for an existing directory.
func statDirectory(path string) (os.FileInfo, bool) {
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return nil, false
	}
	return info, true
}
