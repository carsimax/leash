// Package retired removes the files of components leash no longer installs.
package retired

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// GGAPaths lists the files the retired GGA component managed: the global
// config, the starter AGENTS.md and the pr_mode.sh runtime asset. The
// upstream-installed gga script, its other runtime files and any file the user
// added next to them are not leash's and stay.
func GGAPaths(homeDir string) []string {
	return []string{
		filepath.Join(homeDir, ".config", "gga", "config"),
		filepath.Join(homeDir, ".config", "gga", "AGENTS.md"),
		filepath.Join(homeDir, ".local", "share", "gga", "lib", "pr_mode.sh"),
	}
}

// RemoveGGA deletes GGAPaths, then the directories that became empty, and
// returns the files it removed. Missing files are not an error.
func RemoveGGA(homeDir string) ([]string, error) {
	var removed []string
	for _, path := range GGAPaths(homeDir) {
		if isSymlink(filepath.Dir(path)) {
			continue // a symlinked dir points at user-owned files (e.g. dotfiles); leave them
		}
		err := os.Remove(path)
		switch {
		case err == nil:
			removed = append(removed, path)
		case errors.Is(err, os.ErrNotExist):
		default:
			return removed, fmt.Errorf("remove retired gga file %q: %w", path, err)
		}
	}
	for _, dir := range []string{
		filepath.Join(homeDir, ".local", "share", "gga", "lib"),
		filepath.Join(homeDir, ".local", "share", "gga"),
		filepath.Join(homeDir, ".config", "gga"),
	} {
		if isSymlink(dir) {
			continue // os.Remove would unlink the symlink itself
		}
		// shortcut: a non-empty dir simply stays; only real failures surface.
		if err := os.Remove(dir); err != nil && !errors.Is(err, os.ErrNotExist) && !errors.Is(err, syscall.ENOTEMPTY) {
			return removed, fmt.Errorf("remove empty gga directory %q: %w", dir, err)
		}
	}
	return removed, nil
}

func isSymlink(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode()&os.ModeSymlink != 0
}
