package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/backup"
)

// k9BackupRoot is where lsh keeps snapshots under home.
func k9BackupRoot(home string) string {
	return filepath.Join(home, ".lsh", "backups")
}

// k9WriteBackup stores m as a snapshot under home. RootDir is set to the
// snapshot directory and a nil Entries becomes an empty slice.
func k9WriteBackup(t *testing.T, home string, m backup.Manifest) {
	t.Helper()
	dir := filepath.Join(k9BackupRoot(home), m.ID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	m.RootDir = dir
	if m.Entries == nil {
		m.Entries = []backup.ManifestEntry{}
	}
	if err := backup.WriteManifest(filepath.Join(dir, backup.ManifestFilename), m); err != nil {
		t.Fatalf("WriteManifest: %v", err)
	}
}

// k9OnlyBackup lists the backups and requires exactly one.
func k9OnlyBackup(t *testing.T) backup.Manifest {
	t.Helper()
	manifests := ListBackups()
	if len(manifests) != 1 {
		t.Fatalf("ListBackups() returned %d manifests, want 1", len(manifests))
	}
	return manifests[0]
}

func TestListBackupsNewestFirst(t *testing.T) {
	home := t.TempDir()
	k9WriteBackup(t, home, backup.Manifest{ID: "older", CreatedAt: time.Date(2026, 3, 20, 10, 0, 0, 0, time.UTC)})
	k9WriteBackup(t, home, backup.Manifest{ID: "newer", CreatedAt: time.Date(2026, 3, 22, 15, 4, 5, 0, time.UTC)})
	setupMockHome(t, home)

	manifests := ListBackups()
	if len(manifests) != 2 {
		t.Fatalf("ListBackups() returned %d manifests, want 2", len(manifests))
	}
	if manifests[0].ID != "newer" {
		t.Errorf("ListBackups()[0].ID = %q, want \"newer\" (newest first)", manifests[0].ID)
	}
	if manifests[1].ID != "older" {
		t.Errorf("ListBackups()[1].ID = %q, want \"older\"", manifests[1].ID)
	}
}

func TestListBackupsWithSourceMetadata(t *testing.T) {
	home := t.TempDir()
	const description = "pre-install snapshot"
	k9WriteBackup(t, home, backup.Manifest{
		ID:          "test-with-source",
		CreatedAt:   time.Now().UTC(),
		Source:      backup.BackupSourceInstall,
		Description: description,
	})
	setupMockHome(t, home)

	got := k9OnlyBackup(t)
	if got.Source != backup.BackupSourceInstall {
		t.Errorf("Source = %q, want %q", got.Source, backup.BackupSourceInstall)
	}
	if got.Description != description {
		t.Errorf("Description = %q, want %q", got.Description, description)
	}
}

func TestListBackupsFallsBackGracefullyForOldManifests(t *testing.T) {
	home := t.TempDir()
	k9WriteBackup(t, home, backup.Manifest{ID: "old-backup", CreatedAt: time.Now().UTC()})
	setupMockHome(t, home)

	if label := k9OnlyBackup(t).DisplayLabel(); label == "" {
		t.Error("DisplayLabel() returned empty string, want non-empty fallback label")
	}
}

func TestRunArgsRestoreListIsDispatched(t *testing.T) {
	setupMockHome(t, t.TempDir())

	out, err := k9Run("restore", "--list")
	if err != nil {
		t.Fatalf("RunArgs(restore --list) error = %v", err)
	}
	if out == "" {
		t.Fatal("restore --list produced no output")
	}
	if strings.Contains(out, "unknown command") {
		t.Errorf("restore is not registered in RunArgs; got: %s", out)
	}
}

func TestRunArgsRestoreByIDWithYes(t *testing.T) {
	home := t.TempDir()
	target := filepath.Join(home, "config.md")
	if err := os.WriteFile(target, []byte("original\n"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	const id = "test-backup-001"
	snapshotDir := filepath.Join(k9BackupRoot(home), id)
	snapshotFile := filepath.Join(snapshotDir, "files", "config.md")
	if err := os.MkdirAll(filepath.Dir(snapshotFile), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(snapshotFile, []byte("backup-content\n"), 0o644); err != nil {
		t.Fatalf("WriteFile snapshot: %v", err)
	}
	manifest := backup.Manifest{
		ID:        id,
		CreatedAt: time.Now().UTC(),
		RootDir:   snapshotDir,
		Source:    backup.BackupSourceInstall,
		Entries: []backup.ManifestEntry{{
			OriginalPath: target,
			SnapshotPath: snapshotFile,
			Existed:      true,
			Mode:         0o644,
		}},
	}
	if err := backup.WriteManifest(filepath.Join(snapshotDir, backup.ManifestFilename), manifest); err != nil {
		t.Fatalf("WriteManifest: %v", err)
	}
	setupMockHome(t, home)

	out, err := k9Run("restore", id, "--yes")
	if err != nil {
		t.Fatalf("RunArgs(restore %s --yes) error = %v", id, err)
	}
	if !strings.Contains(strings.ToLower(out), "restor") {
		t.Errorf("restore output should confirm restoration; got:\n%s", out)
	}
}

func TestRunArgsRestoreUnknownIDReturnsError(t *testing.T) {
	setupMockHome(t, t.TempDir())

	_, err := k9Run("restore", "no-such-backup", "--yes")
	if err == nil {
		t.Fatal("RunArgs(restore no-such-backup) expected error")
	}
	if strings.Contains(err.Error(), "unknown command") {
		t.Errorf("restore returned 'unknown command' — not dispatched: %v", err)
	}
}
