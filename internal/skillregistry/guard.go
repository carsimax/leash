package skillregistry

import (
	"os"
	"path/filepath"
)

// SkipReason says why a directory gets no skill registry.
type SkipReason string

const (
	SkipNone            SkipReason = ""
	SkipFilesystemRoot  SkipReason = "filesystem-root"
	SkipHomeDirectory   SkipReason = "home-directory"
	SkipNoProjectMarker SkipReason = "no-project-marker"
)

// RefreshSkip decides whether cwd is a project that should get a registry.
// The paths are compared as written, without resolving symlinks.
func RefreshSkip(cwd, home string) SkipReason {
	cwd = filepath.Clean(cwd)
	switch {
	case filepath.Dir(cwd) == cwd:
		return SkipFilesystemRoot
	case cwd == filepath.Clean(home):
		return SkipHomeDirectory
	case hasProjectMarker(cwd):
		return SkipNone
	default:
		return SkipNoProjectMarker
	}
}

// hasProjectMarker reports whether cwd holds a .git entry of any kind, an
// .atl directory or one of the project skill directories.
func hasProjectMarker(cwd string) bool {
	if _, err := os.Lstat(filepath.Join(cwd, ".git")); err == nil {
		return true
	}
	if isDir(filepath.Join(cwd, atlDirName)) {
		return true
	}
	for _, dir := range ProjectSkillDirs(cwd) {
		if isDir(dir) {
			return true
		}
	}
	return false
}

// isDir reports whether path is a directory, following symlinks.
func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
