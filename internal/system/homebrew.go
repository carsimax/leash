package system

import (
	"path/filepath"
	"strings"
)

// IsHomebrewManagedPath reports whether the executable at path belongs to
// Homebrew. A symlink is judged by its target; a path that cannot be resolved
// is judged as given.
func IsHomebrewManagedPath(path string) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	path = filepath.Clean(path)
	return strings.Contains(path, "/Cellar/") ||
		strings.HasPrefix(path, "/opt/homebrew/") ||
		strings.HasPrefix(path, "/usr/local/Homebrew/")
}

// HomebrewManagedWarning tells the user that lsh leaves the named
// Homebrew-owned tools alone and how to hand them over.
func HomebrewManagedWarning(tools ...string) string {
	names := strings.Join(tools, " ")
	return names + " is managed by Homebrew; lsh will not install over it or run brew. " +
		"To move to the managed install, run `brew uninstall " + names +
		"` yourself, then rerun `lsh install`."
}
