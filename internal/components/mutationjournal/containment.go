package mutationjournal

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Validate reports whether the journal may touch path: it must be non-empty,
// must not itself be a symlink, and must land inside one of the roots once
// the symlinks in its existing ancestors are resolved. It reads the
// filesystem and creates nothing.
func (j *Journal) Validate(path string) error {
	if path == "" {
		return errors.New("empty mutation journal path")
	}
	if info, err := os.Lstat(path); err == nil && info.Mode()&fs.ModeSymlink != 0 {
		return fmt.Errorf("refuse symlink mutation journal path %q", path)
	}
	resolved, err := resolveExisting(path)
	if err != nil {
		return fmt.Errorf("resolve absolute path for %q: %w", path, err)
	}
	for _, root := range j.roots {
		resolvedRoot, err := resolveExisting(root)
		if err != nil {
			continue
		}
		// Rel gives "." for the root itself and a local path for anything
		// below it; a sibling or a parent starts with a ".." element.
		if rel, err := filepath.Rel(resolvedRoot, resolved); err == nil && filepath.IsLocal(rel) {
			return nil
		}
	}
	return fmt.Errorf("path %q is outside mutation journal roots", path)
}

// resolveExisting returns the absolute form of path with every symlink in its
// longest existing ancestor resolved. The part that does not exist yet cannot
// contain symlinks and is appended as written.
func resolveExisting(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	existing, missing := absolute, ""
	for {
		resolved, err := filepath.EvalSymlinks(existing)
		if err == nil {
			return filepath.Join(resolved, missing), nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		// "Does not exist" must mean the name is free. A dangling symlink
		// also reports it, and treating one as free would judge the path by
		// its spelling instead of by where a later write would land.
		if _, statErr := os.Lstat(existing); statErr == nil {
			return "", err
		}
		parent := filepath.Dir(existing)
		if parent == existing {
			return filepath.Join(existing, missing), nil
		}
		missing = filepath.Join(filepath.Base(existing), missing)
		existing = parent
	}
}
