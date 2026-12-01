package system

import (
	"fmt"
	"path/filepath"
	"strings"
)

// IsHomebrewManagedPath reports whether an executable lives in a Homebrew
// prefix or Cellar, following symlinks (Homebrew's bin entries link into the
// Cellar). gentle-ai never runs brew; it only uses this to avoid installing
// over a copy Homebrew owns.
func IsHomebrewManagedPath(path string) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	p := filepath.ToSlash(filepath.Clean(path))
	if strings.Contains(p, "/Cellar/") {
		return true
	}
	for _, prefix := range []string{"/opt/homebrew/", "/usr/local/Homebrew/", "/home/linuxbrew/.linuxbrew/"} {
		if strings.HasPrefix(p, prefix) {
			return true
		}
	}
	return false
}

// HomebrewManagedWarning is the warning printed when tools resolve to a
// Homebrew-managed binary: gentle-ai neither installs over it nor runs brew.
func HomebrewManagedWarning(tools ...string) string {
	names := strings.Join(tools, " ")
	return fmt.Sprintf("%s is managed by Homebrew; gentle-ai will not install over it or run brew. "+
		"To move to the managed install, run `brew uninstall %s` yourself, then rerun `gentle-ai install`.", names, names)
}
