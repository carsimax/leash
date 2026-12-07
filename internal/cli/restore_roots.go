package cli

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/backup"
)

// RestoreManagedBackup restores manifest within the standalone restore roots.
func RestoreManagedBackup(manifest backup.Manifest) error {
	roots, err := StandaloneRestoreRoots(manifest)
	if err != nil {
		return err
	}
	return backup.RestoreService{Roots: roots}.Restore(manifest)
}

// StandaloneRestoreRoots returns the directories a standalone restore may
// write under: the home directory, plus the process working directory when
// the manifest holds an entry strictly inside it. The working directory comes
// from this process, never from the manifest.
func StandaloneRestoreRoots(manifest backup.Manifest) ([]string, error) {
	home, err := backup.UserHomeDirFn()
	if err != nil {
		return nil, err
	}
	roots := []string{home}

	workdir, err := os.Getwd()
	if err != nil {
		return roots, nil
	}
	workdir, err = filepath.Abs(workdir)
	if err != nil {
		return roots, nil
	}
	// guard:population workspace-restore-root too-loose: legitimate workspace roots are the running directory, other than the home root, holding at least one manifest entry lexically strictly inside it
	if filepath.Clean(workdir) != filepath.Clean(home) && manifestHasEntryInside(manifest, workdir) {
		roots = append(roots, workdir)
	}
	return roots, nil
}

func manifestHasEntryInside(manifest backup.Manifest, dir string) bool {
	for _, entry := range manifest.Entries {
		if pathStrictlyInside(entry.OriginalPath, dir) {
			return true
		}
	}
	return false
}

// pathStrictlyInside reports whether the absolute path lies lexically below
// dir, excluding dir itself and paths whose cleaned form leaves it.
func pathStrictlyInside(path, dir string) bool {
	if !filepath.IsAbs(path) {
		return false
	}
	rel, err := filepath.Rel(filepath.Clean(dir), filepath.Clean(path))
	if err != nil || rel == "." {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
