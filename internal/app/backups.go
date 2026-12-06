package app

import (
	"os"
	"path/filepath"
	"slices"

	"github.com/gentleman-programming/gentle-ai/v5/internal/backup"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
)

// ListBackups returns the readable backup manifests, newest first. Every
// failure is hidden: an unreadable directory gives nil and an unreadable
// manifest is skipped.
func ListBackups() []backup.Manifest {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	backupsDir := state.BackupsDir(homeDir)
	entries, err := os.ReadDir(backupsDir)
	if err != nil {
		return nil
	}

	manifests := make([]backup.Manifest, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		manifest, err := backup.ReadManifest(filepath.Join(backupsDir, entry.Name(), backup.ManifestFilename))
		if err != nil {
			continue
		}
		manifests = append(manifests, manifest)
	}
	slices.SortStableFunc(manifests, func(a, b backup.Manifest) int {
		return b.CreatedAt.Compare(a.CreatedAt)
	})
	return manifests
}
