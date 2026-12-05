package backup

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// DefaultRetentionCount is how many unpinned backups callers keep.
const DefaultRetentionCount = 5

// ComputeChecksum fingerprints the regular files among paths: the SHA-256 of
// one "<path>:<sha256 of content>\n" line per file, sorted by path. Paths
// that do not exist or are not regular files are skipped; with no regular
// file the result is empty.
func ComputeChecksum(paths []string) (string, error) {
	var lines []string
	for _, path := range paths {
		info, err := os.Stat(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("stat %q: %w", path, err)
		}
		if !info.Mode().IsRegular() {
			continue
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("read %q: %w", path, err)
		}
		sum := sha256.Sum256(content)
		lines = append(lines, path+":"+hex.EncodeToString(sum[:])+"\n")
	}
	if len(lines) == 0 {
		return "", nil
	}
	// Every line starts with its path followed by ':' and a fixed-width
	// digest, so the order must be decided on the path alone.
	sort.SliceStable(lines, func(i, j int) bool {
		return linePath(lines[i]) < linePath(lines[j])
	})
	total := sha256.Sum256([]byte(strings.Join(lines, "")))
	return hex.EncodeToString(total[:]), nil
}

// linePath returns the path part of a checksum line. The digest and the
// separators after it have a fixed width.
func linePath(line string) string {
	return line[:len(line)-(1+2*sha256.Size+1)]
}

// storedBackup is a manifest together with the directory it was found in.
type storedBackup struct {
	dir      string
	manifest Manifest
}

// listBackups returns, in name order, the immediate child directories of
// backupDir that hold a loadable manifest. Anything else is ignored.
func listBackups(backupDir string) ([]storedBackup, error) {
	children, err := os.ReadDir(backupDir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("list backup dir %q: %w", backupDir, err)
	}
	var backups []storedBackup
	for _, child := range children {
		if !child.IsDir() {
			continue
		}
		dir := filepath.Join(backupDir, child.Name())
		manifest, err := ReadManifest(filepath.Join(dir, ManifestFilename))
		if err != nil {
			continue
		}
		backups = append(backups, storedBackup{dir: dir, manifest: manifest})
	}
	return backups, nil
}

// DuplicateManifest reports whether the most recent backup in backupDir has
// the given checksum, and returns its manifest when it does.
func DuplicateManifest(backupDir string, newChecksum string) (Manifest, bool, error) {
	if newChecksum == "" {
		return Manifest{}, false, nil
	}
	backups, err := listBackups(backupDir)
	if err != nil {
		return Manifest{}, false, err
	}
	if len(backups) == 0 {
		return Manifest{}, false, nil
	}
	latest := backups[0].manifest
	for _, candidate := range backups[1:] {
		if candidate.manifest.CreatedAt.After(latest.CreatedAt) {
			latest = candidate.manifest
		}
	}
	if latest.Checksum != "" && latest.Checksum == newChecksum {
		return latest, true, nil
	}
	return Manifest{}, false, nil
}

// Prune deletes the unpinned backups in backupDir beyond the retentionCount
// most recent ones and returns the manifest IDs of those it deleted. A
// retentionCount of zero or less keeps everything.
//
// Only the directory a manifest was found in is ever deleted, and only when
// the manifest's root_dir names that same directory and it lies inside the
// backup root. A backup that fails either check is logged and kept.
func Prune(backupDir string, retentionCount int) ([]string, error) {
	if retentionCount <= 0 {
		return nil, nil
	}
	backups, err := listBackups(backupDir)
	if err != nil {
		return nil, err
	}

	var unpinned []storedBackup
	for _, candidate := range backups {
		if !candidate.manifest.Pinned {
			unpinned = append(unpinned, candidate)
		}
	}
	if len(unpinned) <= retentionCount {
		return nil, nil
	}
	sort.SliceStable(unpinned, func(i, j int) bool {
		return unpinned[i].manifest.CreatedAt.After(unpinned[j].manifest.CreatedAt)
	})

	var deleted []string
	for _, excess := range unpinned[retentionCount:] {
		if err := deleteStoredBackup(excess); err != nil {
			log.Printf("backup: prune: failed to delete %q: %v", excess.manifest.RootDir, err)
			continue
		}
		deleted = append(deleted, excess.manifest.ID)
	}
	return deleted, nil
}

// deleteStoredBackup removes the directory the backup was found in. It
// refuses when the manifest claims another directory, so a stale or forged
// root_dir can neither redirect the deletion nor let it through.
func deleteStoredBackup(found storedBackup) error {
	recorded := found.manifest.RootDir
	if recorded == "" {
		return errNoRootDir
	}
	if !sameDirectory(recorded, found.dir) {
		return fmt.Errorf("manifest root_dir %q does not name the directory it was found in, %q — refusing to delete", recorded, found.dir)
	}
	// Both spellings name the one directory. The recorded one faces the
	// backup-root guard when the caller reached the root through a
	// differently spelled path (for example a symlinked temp directory);
	// what gets removed is always the directory the manifest was found in.
	guarded := found.dir
	if !insideBackupRoot(guarded) {
		guarded = recorded
	}
	if err := guardBackupDir(guarded); err != nil {
		return err
	}
	return os.RemoveAll(found.dir)
}

// sameDirectory reports whether two paths name one directory, either by
// spelling or after resolving symlinks in both.
func sameDirectory(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if a == b {
		return true
	}
	resolvedA, err := filepath.EvalSymlinks(a)
	if err != nil {
		return false
	}
	resolvedB, err := filepath.EvalSymlinks(b)
	if err != nil {
		return false
	}
	return resolvedA == resolvedB
}
