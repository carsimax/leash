package reviewtransaction

import (
	"os"
	"path/filepath"
	"syscall"
)

// snapshotTempBaseSafe reports whether path may host the private directory
// that holds a scratch index. Every component from path up to the filesystem
// root must be a real directory (never a symlink), owned by root or by the
// effective user, and closed to group and other writers unless it carries the
// sticky bit. Anything that cannot be proven is refused.
func snapshotTempBaseSafe(path string) bool {
	current := filepath.Clean(path)
	effectiveUID := os.Geteuid()
	for {
		info, err := os.Lstat(current)
		// guard:population snapshot-temp-ancestor-shape fail-closed: legitimate ancestors are existing real directories, never symlinks or other file types
		if err != nil || !info.IsDir() || rarPathUnsafe(current, info) {
			return false
		}
		stat, ok := info.Sys().(*syscall.Stat_t)
		// guard:population snapshot-temp-ancestor-owner too-loose: legitimate ancestors belong to root or to the effective user running the review
		if !ok || (stat.Uid != 0 && int(stat.Uid) != effectiveUID) {
			return false
		}
		perm := info.Mode()
		// guard:population snapshot-temp-ancestor-write too-loose: legitimate ancestors deny group and other writes unless the sticky bit protects their entries
		if perm.Perm()&0o022 != 0 && perm&os.ModeSticky == 0 {
			return false
		}
		parent := filepath.Dir(current)
		if parent == current {
			return true
		}
		current = parent
	}
}
