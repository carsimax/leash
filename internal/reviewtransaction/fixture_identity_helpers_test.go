package reviewtransaction

import (
	"path/filepath"
	"strings"
	"testing"
)

// canonicalTempDir returns a fresh per-test directory spelled through its
// resolved path.
//
// On Darwin t.TempDir() lives under /var/folders, and /var is itself a
// symlink to /private/var. The store lock walks its parent chain without
// following symlinks and refuses any path that has a symlinked ancestor, so a
// fixture that will take a store lock has to start from the resolved spelling,
// exactly as production callers do.
func canonicalTempDir(t *testing.T) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatalf("resolve temp dir: %v", err)
	}
	return resolved
}

// hash builds a digest-shaped fixture: "sha256:" followed by char repeated 64
// times. A multi-character argument yields a deliberately invalid digest, which
// some callers depend on.
func hash(char string) string {
	return "sha256:" + strings.Repeat(char, 64)
}

// tree builds a tree-id-shaped fixture: char repeated 40 times, unprefixed.
func tree(char string) string {
	return strings.Repeat(char, 40)
}
