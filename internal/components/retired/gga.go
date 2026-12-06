// Package retired cleans up what components and names lsh no longer ships
// left on a user's machine.
package retired

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

// GGAPaths returns the files the retired GGA component managed.
func GGAPaths(homeDir string) []string {
	return []string{
		filepath.Join(homeDir, ".config", "gga", "config"),
		filepath.Join(homeDir, ".config", "gga", "AGENTS.md"),
		filepath.Join(homeDir, ".local", "share", "gga", "lib", "pr_mode.sh"),
	}
}

func ggaDirs(homeDir string) []string {
	return []string{
		filepath.Join(homeDir, ".local", "share", "gga", "lib"),
		filepath.Join(homeDir, ".local", "share", "gga"),
		filepath.Join(homeDir, ".config", "gga"),
	}
}

// RemoveGGA deletes the managed GGA files and the directories they leave
// empty. It returns the files it removed.
func RemoveGGA(homeDir string) ([]string, error) {
	var removed []string
	for _, path := range GGAPaths(homeDir) {
		if isSymlink(filepath.Dir(path)) {
			continue
		}
		err := os.Remove(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return removed, fmt.Errorf("remove retired gga file %q: %w", path, err)
		}
		removed = append(removed, path)
	}
	for _, dir := range ggaDirs(homeDir) {
		if isSymlink(dir) {
			continue
		}
		if err := os.Remove(dir); err != nil && !isMissingOrNotEmpty(err) {
			return removed, fmt.Errorf("remove empty gga directory %q: %w", dir, err)
		}
	}
	return removed, nil
}

func isSymlink(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode()&fs.ModeSymlink != 0
}

func isMissingOrNotEmpty(err error) bool {
	return errors.Is(err, fs.ErrNotExist) ||
		errors.Is(err, syscall.ENOTEMPTY) ||
		errors.Is(err, syscall.EEXIST)
}
