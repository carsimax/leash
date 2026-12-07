package backup

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fixedManifestTime is the creation time shared by the metadata fixtures.
var fixedManifestTime = time.Date(2026, 3, 22, 15, 4, 5, 0, time.UTC)

// writeLegacyManifest stores a manifest in the format used before the
// metadata fields existed: only id, created_at, root_dir and entries.
func writeLegacyManifest(t *testing.T, dir, id, rootDir string) string {
	t.Helper()
	doc := "{\n" +
		"  \"id\": \"" + id + "\",\n" +
		"  \"created_at\": \"2026-03-22T15:04:05Z\",\n" +
		"  \"root_dir\": \"" + rootDir + "\",\n" +
		"  \"entries\": []\n" +
		"}"
	path := filepath.Join(dir, ManifestFilename)
	if err := os.WriteFile(path, []byte(doc), 0o644); err != nil {
		t.Fatalf("write legacy manifest %s: %v", path, err)
	}
	return path
}

// marshalManifest renders a manifest as indented JSON text.
func marshalManifest(t *testing.T, m Manifest) string {
	t.Helper()
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		t.Fatalf("marshal manifest: %v", err)
	}
	return string(data)
}

// roundTripManifest encodes a manifest and decodes it into a fresh value.
func roundTripManifest(t *testing.T, m Manifest) Manifest {
	t.Helper()
	text := marshalManifest(t, m)
	var decoded Manifest
	if err := json.Unmarshal([]byte(text), &decoded); err != nil {
		t.Fatalf("unmarshal manifest: %v", err)
	}
	return decoded
}

// newBackupDir creates a named directory inside a fresh temp dir.
func newBackupDir(t *testing.T, name string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("create backup dir %s: %v", dir, err)
	}
	return dir
}

// writeMetadataManifest stores m as the manifest of dir.
func writeMetadataManifest(t *testing.T, dir string, m Manifest) string {
	t.Helper()
	path := filepath.Join(dir, ManifestFilename)
	if err := WriteManifest(path, m); err != nil {
		t.Fatalf("write manifest %s: %v", path, err)
	}
	return path
}

// readMetadataManifest reads a manifest back, failing the test on error.
func readMetadataManifest(t *testing.T, path string) Manifest {
	t.Helper()
	m, err := ReadManifest(path)
	if err != nil {
		t.Fatalf("read manifest %s: %v", path, err)
	}
	return m
}

func TestManifestSourceLabel(t *testing.T) {
	cases := []struct {
		source BackupSource
		want   string
	}{
		{BackupSourceInstall, "install"},
		{BackupSourceSync, "sync"},
		{BackupSourceUpgrade, "upgrade"},
		{BackupSourceUninstall, "uninstall"},
		{BackupSource(""), "unknown source"},
		{BackupSource("other"), "unknown source"},
	}
	for _, tc := range cases {
		t.Run(string(tc.source), func(t *testing.T) {
			if got := tc.source.Label(); got != tc.want {
				t.Errorf("Label() of %q = %q, want %q", tc.source, got, tc.want)
			}
		})
	}
}

func TestManifestDisplayLabel(t *testing.T) {
	cases := []struct {
		name   string
		source BackupSource
		want   string
	}{
		{"install source shows install label", BackupSourceInstall, "install"},
		{"sync source shows sync label", BackupSourceSync, "sync"},
		{"upgrade source shows upgrade label", BackupSourceUpgrade, "upgrade"},
		{"uninstall source shows uninstall label", BackupSourceUninstall, "uninstall"},
		{"no source falls back to unknown", "", "unknown source"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := Manifest{ID: "20260322150405.000000000", CreatedAt: fixedManifestTime, Source: tc.source}
			if label := m.DisplayLabel(); !strings.Contains(label, tc.want) {
				t.Errorf("DisplayLabel() = %q, want it to contain %q", label, tc.want)
			}
		})
	}
}

func TestManifestSourceSerializationRoundTrip(t *testing.T) {
	got := roundTripManifest(t, Manifest{
		ID:          "test-id",
		CreatedAt:   fixedManifestTime,
		RootDir:     "/tmp/test",
		Source:      BackupSourceInstall,
		Description: "pre-install snapshot",
		Entries:     []ManifestEntry{},
	})
	if got.Source != BackupSourceInstall {
		t.Errorf("Source = %q, want %q", got.Source, BackupSourceInstall)
	}
	if got.Description != "pre-install snapshot" {
		t.Errorf("Description = %q, want %q", got.Description, "pre-install snapshot")
	}
}

func TestOldManifestRemainsReadable(t *testing.T) {
	path := writeLegacyManifest(t, t.TempDir(), "20260322150405.000000000",
		"/home/user/.lsh/backups/20260322150405.000000000")
	m, err := ReadManifest(path)
	if err != nil {
		t.Fatalf("ReadManifest of a legacy manifest: %v", err)
	}
	if m.Source != "" {
		t.Errorf("Source = %q, want empty", m.Source)
	}
	if m.Description != "" {
		t.Errorf("Description = %q, want empty", m.Description)
	}
	if label := m.DisplayLabel(); !strings.Contains(label, "unknown source") {
		t.Errorf("DisplayLabel() = %q, want it to contain %q", label, "unknown source")
	}
}

func TestNewManifestOmitsEmptySourceFromJSON(t *testing.T) {
	text := marshalManifest(t, Manifest{ID: "test", CreatedAt: time.Now().UTC(), RootDir: "/tmp", Entries: []ManifestEntry{}})
	for _, key := range []string{`"source"`, `"description"`} {
		if strings.Contains(text, key) {
			t.Errorf("JSON contains %s, want it omitted:\n%s", key, text)
		}
	}
}

func TestManifestFileCountField(t *testing.T) {
	t.Run("non-zero FileCount round-trips via JSON", func(t *testing.T) {
		got := roundTripManifest(t, Manifest{ID: "test-fc", CreatedAt: fixedManifestTime, RootDir: "/tmp/test", FileCount: 3, Entries: []ManifestEntry{}})
		if got.FileCount != 3 {
			t.Errorf("FileCount = %d, want 3", got.FileCount)
		}
	})
	t.Run("zero FileCount is omitted from JSON", func(t *testing.T) {
		text := marshalManifest(t, Manifest{ID: "test-fc-zero", CreatedAt: time.Now().UTC(), RootDir: "/tmp", Entries: []ManifestEntry{}})
		if strings.Contains(text, `"file_count"`) {
			t.Errorf("JSON contains \"file_count\", want it omitted:\n%s", text)
		}
	})
	t.Run("old manifest without file_count reads as zero", func(t *testing.T) {
		m := readMetadataManifest(t, writeLegacyManifest(t, t.TempDir(), "old-no-fc", "/home/user/.lsh/backups/old"))
		if m.FileCount != 0 {
			t.Errorf("FileCount = %d, want 0", m.FileCount)
		}
	})
}

func TestManifestCreatedByVersionField(t *testing.T) {
	t.Run("non-empty CreatedByVersion round-trips via JSON", func(t *testing.T) {
		got := roundTripManifest(t, Manifest{ID: "test-ver", CreatedAt: fixedManifestTime, RootDir: "/tmp/test", CreatedByVersion: "1.2.3", Entries: []ManifestEntry{}})
		if got.CreatedByVersion != "1.2.3" {
			t.Errorf("CreatedByVersion = %q, want %q", got.CreatedByVersion, "1.2.3")
		}
	})
	t.Run("empty CreatedByVersion is omitted from JSON", func(t *testing.T) {
		text := marshalManifest(t, Manifest{ID: "test-ver-empty", CreatedAt: time.Now().UTC(), RootDir: "/tmp", Entries: []ManifestEntry{}})
		if strings.Contains(text, `"created_by_version"`) {
			t.Errorf("JSON contains \"created_by_version\", want it omitted:\n%s", text)
		}
	})
	t.Run("old manifest without created_by_version reads as empty string", func(t *testing.T) {
		m := readMetadataManifest(t, writeLegacyManifest(t, t.TempDir(), "old-no-ver", "/home/user/.lsh/backups/old"))
		if m.CreatedByVersion != "" {
			t.Errorf("CreatedByVersion = %q, want empty", m.CreatedByVersion)
		}
	})
}

func TestManifestDisplayLabelIncludesFileCount(t *testing.T) {
	cases := []struct {
		name       string
		id         string
		fileCount  int
		contains   string
		notContain string
	}{
		{name: "non-zero FileCount shown in label", id: "test-fc", fileCount: 5, contains: "5"},
		{name: "zero FileCount not shown in label", id: "test-fc-zero", fileCount: 0, notContain: "files"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := Manifest{ID: tc.id, CreatedAt: fixedManifestTime, Source: BackupSourceInstall, FileCount: tc.fileCount}
			label := m.DisplayLabel()
			if tc.contains != "" && !strings.Contains(label, tc.contains) {
				t.Errorf("DisplayLabel() = %q, want it to contain %q", label, tc.contains)
			}
			if tc.notContain != "" && strings.Contains(label, tc.notContain) {
				t.Errorf("DisplayLabel() = %q, want it not to contain %q", label, tc.notContain)
			}
		})
	}
}

func TestSnapshotterPopulatesFileCount(t *testing.T) {
	home := t.TempDir()
	first := filepath.Join(home, "config1.json")
	second := filepath.Join(home, "config2.json")
	missing := filepath.Join(home, "missing.json")
	for _, path := range []string{first, second} {
		if err := os.WriteFile(path, []byte("{}"), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
	m, err := NewSnapshotter().Create(filepath.Join(home, "snap"), []string{first, second, missing})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if m.FileCount != 2 {
		t.Errorf("FileCount = %d, want 2 (only paths that existed)", m.FileCount)
	}
}

func TestSnapshotterSkipsDirectories(t *testing.T) {
	home := t.TempDir()
	config := filepath.Join(home, "config.json")
	if err := os.WriteFile(config, []byte("{}"), 0o644); err != nil {
		t.Fatalf("write %s: %v", config, err)
	}
	skillDir := filepath.Join(home, "skills", "my-skill")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatalf("create %s: %v", skillDir, err)
	}
	m, err := NewSnapshotter().Create(filepath.Join(home, "snap"), []string{config, skillDir})
	if err != nil {
		t.Fatalf("Create with a directory in the list: %v (directories should be skipped, not rejected)", err)
	}
	if m.FileCount != 1 {
		t.Errorf("FileCount = %d, want 1", m.FileCount)
	}
}

func TestDeleteBackup_Success(t *testing.T) {
	dir := t.TempDir()
	pinBackupRoots(t, dir)
	backupDir := filepath.Join(dir, "backup-01")
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		t.Fatalf("create %s: %v", backupDir, err)
	}
	m := Manifest{ID: "backup-01", RootDir: backupDir, Entries: []ManifestEntry{}}
	writeMetadataManifest(t, backupDir, m)
	if err := DeleteBackup(m); err != nil {
		t.Fatalf("DeleteBackup: %v", err)
	}
	if _, err := os.Stat(backupDir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("backup directory still exists (stat error: %v)", err)
	}
}

func TestDeleteBackup_EmptyRootDir(t *testing.T) {
	if err := DeleteBackup(Manifest{ID: "no-root", RootDir: ""}); err == nil {
		t.Fatal("DeleteBackup with an empty RootDir returned nil, want an error")
	}
}

func TestRenameBackup_Success(t *testing.T) {
	backupDir := newBackupDir(t, "backup-02")
	m := Manifest{ID: "backup-02", RootDir: backupDir, Description: "original description", Entries: []ManifestEntry{}}
	writeMetadataManifest(t, backupDir, m)
	if err := RenameBackup(m, "new description"); err != nil {
		t.Fatalf("RenameBackup: %v", err)
	}
}

func TestRenameBackup_UpdatesManifestFile(t *testing.T) {
	backupDir := newBackupDir(t, "backup-03")
	m := Manifest{ID: "backup-03", RootDir: backupDir, Description: "before rename", Entries: []ManifestEntry{}}
	path := writeMetadataManifest(t, backupDir, m)
	if err := RenameBackup(m, "after rename"); err != nil {
		t.Fatalf("RenameBackup: %v", err)
	}
	if got := readMetadataManifest(t, path); got.Description != "after rename" {
		t.Errorf("Description = %q, want %q", got.Description, "after rename")
	}
}

func TestDisplayLabelPin(t *testing.T) {
	cases := []struct {
		name       string
		id         string
		source     BackupSource
		fileCount  int
		pinned     bool
		contains   []string
		notContain []string
	}{
		{name: "pinned shows [pinned] prefix", id: "pinned-backup", source: BackupSourceInstall, fileCount: 5, pinned: true, contains: []string{"[pinned]"}},
		{name: "unpinned shows no pin indicator", id: "unpinned-backup", source: BackupSourceInstall, fileCount: 5, pinned: false, notContain: []string{"[pinned]"}},
		{name: "pinned with zero FileCount still shows [pinned]", id: "pinned-no-count", source: BackupSourceSync, fileCount: 0, pinned: true, contains: []string{"[pinned]"}, notContain: []string{"files"}},
		{name: "pinned label still includes source", id: "pinned-with-source", source: BackupSourceUpgrade, fileCount: 0, pinned: true, contains: []string{"[pinned]", "upgrade"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := Manifest{ID: tc.id, CreatedAt: fixedManifestTime, Source: tc.source, FileCount: tc.fileCount, Pinned: tc.pinned}
			label := m.DisplayLabel()
			for _, want := range tc.contains {
				if !strings.Contains(label, want) {
					t.Errorf("DisplayLabel() = %q, want it to contain %q", label, want)
				}
			}
			for _, unwanted := range tc.notContain {
				if strings.Contains(label, unwanted) {
					t.Errorf("DisplayLabel() = %q, want it not to contain %q", label, unwanted)
				}
			}
		})
	}
}

func TestTogglePin_PinsUnpinnedBackup(t *testing.T) {
	backupDir := newBackupDir(t, "backup-toggle-01")
	m := Manifest{ID: "backup-toggle-01", RootDir: backupDir, Pinned: false, Entries: []ManifestEntry{}}
	path := writeMetadataManifest(t, backupDir, m)
	if err := TogglePin(m); err != nil {
		t.Fatalf("TogglePin: %v", err)
	}
	if got := readMetadataManifest(t, path); !got.Pinned {
		t.Error("Pinned = false after toggling an unpinned backup, want true")
	}
}

func TestTogglePin_UnpinsPinnedBackup(t *testing.T) {
	backupDir := newBackupDir(t, "backup-toggle-02")
	m := Manifest{ID: "backup-toggle-02", RootDir: backupDir, Pinned: true, Entries: []ManifestEntry{}}
	path := writeMetadataManifest(t, backupDir, m)
	if err := TogglePin(m); err != nil {
		t.Fatalf("TogglePin: %v", err)
	}
	if got := readMetadataManifest(t, path); got.Pinned {
		t.Error("Pinned = true after toggling a pinned backup, want false")
	}
}

func TestTogglePin_PersistsToManifest(t *testing.T) {
	backupDir := newBackupDir(t, "backup-toggle-03")
	m := Manifest{ID: "backup-toggle-03", RootDir: backupDir, Pinned: false, Entries: []ManifestEntry{}}
	path := writeMetadataManifest(t, backupDir, m)
	if err := TogglePin(m); err != nil {
		t.Fatalf("first TogglePin: %v", err)
	}
	after1 := readMetadataManifest(t, path)
	if !after1.Pinned {
		t.Fatal("Pinned = false after the first toggle, want true")
	}
	if err := TogglePin(after1); err != nil {
		t.Fatalf("second TogglePin: %v", err)
	}
	if after2 := readMetadataManifest(t, path); after2.Pinned {
		t.Error("Pinned = true after the second toggle, want false")
	}
}

func TestTogglePin_ErrorOnEmptyRootDir(t *testing.T) {
	if err := TogglePin(Manifest{ID: "no-root", Pinned: false}); err == nil {
		t.Fatal("TogglePin with an empty RootDir returned nil, want an error")
	}
}

func TestManifestNewFields(t *testing.T) {
	t.Run("old JSON without new fields parses with zero values", func(t *testing.T) {
		m := readMetadataManifest(t, writeLegacyManifest(t, t.TempDir(), "old-no-new-fields", "/home/user/.lsh/backups/old"))
		if m.Pinned {
			t.Error("Pinned = true, want false")
		}
		if m.Compressed {
			t.Error("Compressed = true, want false")
		}
		if m.Checksum != "" {
			t.Errorf("Checksum = %q, want empty", m.Checksum)
		}
	})
	t.Run("non-zero new fields round-trip via JSON", func(t *testing.T) {
		got := roundTripManifest(t, Manifest{
			ID:         "test-new-fields",
			CreatedAt:  fixedManifestTime,
			RootDir:    "/tmp/test",
			Pinned:     true,
			Compressed: true,
			Checksum:   "abc123def456",
			Entries:    []ManifestEntry{},
		})
		if !got.Pinned {
			t.Error("Pinned = false, want true")
		}
		if !got.Compressed {
			t.Error("Compressed = false, want true")
		}
		if got.Checksum != "abc123def456" {
			t.Errorf("Checksum = %q, want %q", got.Checksum, "abc123def456")
		}
	})
	t.Run("zero-value new fields are omitted from JSON (omitempty)", func(t *testing.T) {
		text := marshalManifest(t, Manifest{ID: "test-omitempty", CreatedAt: time.Now().UTC(), RootDir: "/tmp", Entries: []ManifestEntry{}})
		for _, key := range []string{`"pinned"`, `"compressed"`, `"checksum"`} {
			if strings.Contains(text, key) {
				t.Errorf("JSON contains %s, want it omitted:\n%s", key, text)
			}
		}
	})
}
