package backup

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
)

// RestoreService writes a snapshot back. Roots, when non-empty, replaces the
// home directory as the set of directories a restore may touch.
type RestoreService struct {
	Roots []string
}

// restoreRun is the state of one Restore call.
type restoreRun struct {
	roots      []string
	compressed bool
	// extractDir holds the extracted archive of a compressed snapshot.
	extractDir string
}

// Restore applies the manifest's entries in order: captured files, recorded
// directories and directory symlinks are put back, and paths recorded as
// absent regular files are removed. The first failing entry stops the
// restore; entries already applied stay applied.
func (s RestoreService) Restore(manifest Manifest) error {
	run := restoreRun{roots: s.Roots, compressed: manifest.Compressed}
	if len(run.roots) == 0 {
		home, err := UserHomeDirFn()
		if err != nil {
			return fmt.Errorf("resolve restore roots: %w", err)
		}
		run.roots = []string{home}
	}

	if manifest.Compressed {
		// Refuse a manifest that points outside its own archive before the
		// archive is extracted or any entry is applied.
		for _, entry := range manifest.Entries {
			if !restoresFileContent(entry) {
				continue
			}
			if err := checkArchiveSnapshotPath(entry); err != nil {
				return err
			}
		}

		tempDir, err := os.MkdirTemp("", "lsh-restore-*")
		if err != nil {
			return fmt.Errorf("create temp restore dir: %w", err)
		}
		defer os.RemoveAll(tempDir)

		archivePath := filepath.Join(manifest.RootDir, ArchiveFilename)
		if _, err := ExtractArchive(archivePath, tempDir); err != nil {
			return fmt.Errorf("extract archive %q: %w", archivePath, err)
		}
		run.extractDir = tempDir
	}

	for _, entry := range manifest.Entries {
		if err := run.apply(entry); err != nil {
			return err
		}
	}
	return nil
}

// restoresFileContent reports whether restoring the entry reads snapshot
// content: it existed and is not a directory or a directory symlink. An
// empty or unknown kind counts as a regular file.
func restoresFileContent(entry ManifestEntry) bool {
	return entry.Existed && entry.Kind != PathKindDirectory && entry.Kind != PathKindSymlinkDirectory
}

// checkArchiveSnapshotPath validates the snapshot path of a compressed
// manifest's file entry: it must be relative and, once cleaned, must not
// climb out of the backup's own content.
func checkArchiveSnapshotPath(entry ManifestEntry) error {
	if filepath.IsAbs(entry.SnapshotPath) {
		return fmt.Errorf("manifest entry %q has absolute SnapshotPath %q, expected relative", entry.OriginalPath, entry.SnapshotPath)
	}
	cleaned := filepath.Clean(entry.SnapshotPath)
	if cleaned == ".." || strings.HasPrefix(cleaned, ".."+separator) {
		return fmt.Errorf("manifest entry %q has SnapshotPath %q that escapes the backup directory", entry.OriginalPath, entry.SnapshotPath)
	}
	return nil
}

func (r restoreRun) apply(entry ManifestEntry) error {
	path := entry.OriginalPath
	if !filepath.IsAbs(path) || !r.allowed(path) {
		return fmt.Errorf("manifest entry has invalid OriginalPath %q: must be an absolute path under an allowed root (%s)", path, strings.Join(r.roots, ", "))
	}

	switch {
	case entry.Existed && entry.Kind == PathKindDirectory:
		if err := os.MkdirAll(path, os.FileMode(entry.Mode).Perm()); err != nil {
			return fmt.Errorf("ensure pre-existing directory %q: %w", path, err)
		}
		return nil
	case entry.Existed && entry.Kind == PathKindSymlinkDirectory:
		return r.restoreDirectorySymlink(entry)
	case entry.Existed:
		return r.restoreFile(entry)
	case entry.Kind == PathKindRegularFile:
		// The path was recorded as absent, so whatever the operation created
		// there goes away. Entries without this kind (legacy manifests) are
		// never removed.
		if err := os.Remove(path); err != nil && !isAbsence(err) {
			return fmt.Errorf("remove path %q: %w", path, err)
		}
		return nil
	default:
		return nil
	}
}

// allowed reports whether path is under at least one restore root.
func (r restoreRun) allowed(path string) bool {
	for _, root := range r.roots {
		if isPathUnderRoot(path, root) {
			return true
		}
	}
	return false
}

func (r restoreRun) restoreFile(entry ManifestEntry) error {
	var source string
	if r.compressed {
		if err := checkArchiveSnapshotPath(entry); err != nil {
			return err
		}
		source = filepath.Join(r.extractDir, entry.SnapshotPath)
	} else {
		if !insideBackupRoot(entry.SnapshotPath) {
			return fmt.Errorf("manifest entry has invalid SnapshotPath %q: must be under the backup root directory", entry.SnapshotPath)
		}
		source = entry.SnapshotPath
	}

	content, err := os.ReadFile(source)
	if err != nil {
		return fmt.Errorf("read snapshot file %q: %w", source, err)
	}
	if err := os.MkdirAll(filepath.Dir(entry.OriginalPath), 0o755); err != nil {
		return fmt.Errorf("create restore directory for %q: %w", entry.OriginalPath, err)
	}
	if _, err := filemerge.WriteFileAtomicMode(entry.OriginalPath, content, os.FileMode(entry.Mode)); err != nil {
		return fmt.Errorf("restore path %q: %w", entry.OriginalPath, err)
	}
	return nil
}

// restoreDirectorySymlink recreates a missing directory symlink and verifies
// a present one. It never replaces a non-symlink and never redirects a link.
func (r restoreRun) restoreDirectorySymlink(entry ManifestEntry) error {
	path, target := entry.OriginalPath, entry.LinkTarget

	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		if reason := r.unsafeLinkTarget(path, target); reason != "" {
			return fmt.Errorf("manifest entry %q has unsafe LinkTarget %q: %s", path, target, reason)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return fmt.Errorf("create parent directory for symlink %q: %w", path, err)
		}
		if err := os.Symlink(target, path); err != nil {
			return fmt.Errorf("restore symlink %q -> %q: %w", path, target, err)
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("stat pre-existing symlink %q: %w", path, err)
	}
	if info.Mode()&fs.ModeSymlink == 0 {
		return fmt.Errorf("manifest entry %q declares symlink-directory but on-disk node is %s — refusing to clobber a non-symlink with a symlink", path, info.Mode())
	}
	actual, err := os.Readlink(path)
	if err != nil {
		return fmt.Errorf("readlink pre-existing symlink %q: %w", path, err)
	}
	if actual != target {
		return fmt.Errorf("manifest entry %q declares LinkTarget %q but on-disk symlink points at %q — refusing to redirect", path, target, actual)
	}
	return nil
}

// unsafeLinkTarget returns why a recorded link text must not be recreated at
// linkPath, or "" when it is safe.
func (r restoreRun) unsafeLinkTarget(linkPath, target string) string {
	if target == "" {
		return "empty target"
	}
	if filepath.IsAbs(target) || strings.HasPrefix(target, "/") || strings.HasPrefix(target, `\`) {
		return "absolute targets are not allowed"
	}
	joined := filepath.Clean(filepath.Join(filepath.Dir(linkPath), target))
	if !r.allowed(joined) {
		return fmt.Sprintf("target %q resolved to %q is outside allowed roots", target, joined)
	}
	return ""
}

// isPathUnderRoot reports whether path lies strictly below root, both as
// written and after resolving the symlinks that exist along the way.
func isPathUnderRoot(path, root string) bool {
	root = filepath.Clean(root)
	if root == "." {
		return false
	}
	path = filepath.Clean(path)
	if !strictlyInside(path, root) {
		return false
	}
	resolvedRoot := root
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		resolvedRoot = resolved
	}
	return strictlyInside(resolveExisting(path, root), resolvedRoot)
}

// resolveExisting resolves symlinks in path, which lies below root. When the
// path does not exist, its nearest existing ancestor (no higher than root) is
// resolved and the missing tail re-attached. When nothing resolves, the path
// comes back unchanged.
func resolveExisting(path, root string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	for current := path; ; current = filepath.Dir(current) {
		if _, err := os.Lstat(current); err == nil {
			resolved, err := filepath.EvalSymlinks(current)
			if err != nil {
				// The nearest existing node is a link that leads nowhere.
				return path
			}
			return filepath.Join(resolved, strings.TrimPrefix(path, current))
		}
		if current == root {
			return path
		}
	}
}
