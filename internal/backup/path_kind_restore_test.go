package backup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// pinBackupRoots points both confinement seams at dir for the test's
// duration, so snapshot and restore accept paths under it.
func pinBackupRoots(t *testing.T, dir string) {
	t.Helper()
	savedHome := UserHomeDirFn
	savedRoot := BackupRootFn
	UserHomeDirFn = func() (string, error) { return dir, nil }
	BackupRootFn = func() (string, error) { return dir, nil }
	t.Cleanup(func() {
		UserHomeDirFn = savedHome
		BackupRootFn = savedRoot
	})
}

// symlinkEntry describes a directory symlink that existed at path.
func symlinkEntry(path, target string) ManifestEntry {
	return ManifestEntry{
		OriginalPath: path,
		Existed:      true,
		Kind:         PathKindSymlinkDirectory,
		LinkTarget:   target,
		Mode:         uint32(os.ModeSymlink | 0o777),
	}
}

// singleEntryManifest wraps one entry in an uncompressed manifest.
func singleEntryManifest(entry ManifestEntry) Manifest {
	return Manifest{Compressed: false, Entries: []ManifestEntry{entry}}
}

// assertSymlinkText checks that path is a symlink whose stored text is want.
func assertSymlinkText(t *testing.T, path, want string) {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatalf("expected symlink after restore: lstat %s: %v", path, err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("expected symlink after restore at %s, mode is %v", path, info.Mode())
	}
	got, err := os.Readlink(path)
	if err != nil {
		t.Fatalf("readlink %s: %v", path, err)
	}
	if got != want {
		t.Errorf("link text of %s = %q, want %q", path, got, want)
	}
}

func TestSnapshotterClassifiesPreExistingDirectory(t *testing.T) {
	home := t.TempDir()
	pinBackupRoots(t, home)
	dir := filepath.Join(home, "existing-dir")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("create %s: %v", dir, err)
	}

	m, err := NewSnapshotter().Create(filepath.Join(home, "backup"), []string{dir})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if len(m.Entries) != 1 {
		t.Fatalf("got %d entries, want 1", len(m.Entries))
	}
	entry := m.Entries[0]
	if entry.Kind != PathKindDirectory {
		t.Fatalf("Kind = %q, want %q", entry.Kind, PathKindDirectory)
	}
	if !entry.Existed {
		t.Fatal("Existed = false, want true")
	}

	if err := os.Remove(dir); err != nil {
		t.Fatalf("remove %s: %v", dir, err)
	}
	if err := (RestoreService{}).Restore(m); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		t.Fatalf("expected dir to remain after restore: %s (err %v)", dir, err)
	}
}

func TestSnapshotterClassifiesPreExistingSymlinkDirectory(t *testing.T) {
	home := t.TempDir()
	pinBackupRoots(t, home)
	dir := filepath.Join(home, "existing-dir")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("create %s: %v", dir, err)
	}
	link := filepath.Join(home, "existing-dir-link")
	if err := os.Symlink("existing-dir", link); err != nil {
		t.Skipf("Symlink not available: %v", err)
	}

	m, err := NewSnapshotter().Create(filepath.Join(home, "backup"), []string{dir, link})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	var found *ManifestEntry
	for i := range m.Entries {
		if m.Entries[i].OriginalPath == link {
			found = &m.Entries[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("symlink entry not found for %s in %+v", link, m.Entries)
	}
	if found.Kind != PathKindSymlinkDirectory {
		t.Fatalf("Kind = %q, want %q", found.Kind, PathKindSymlinkDirectory)
	}
	if found.LinkTarget != "existing-dir" {
		t.Fatalf("LinkTarget = %q, want %q", found.LinkTarget, "existing-dir")
	}
	if !found.Existed {
		t.Fatal("Existed = false, want true")
	}

	if err := os.Remove(link); err != nil {
		t.Fatalf("remove %s: %v", link, err)
	}
	if err := (RestoreService{}).Restore(m); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	assertSymlinkText(t, link, "existing-dir")
}

func TestRestoreRejectsUnsafeSymlinkTarget(t *testing.T) {
	home := t.TempDir()
	pinBackupRoots(t, home)
	link := filepath.Join(home, "link")
	cases := []struct {
		name   string
		target string
		want   string
	}{
		{"absolute", "/etc/passwd", "absolute targets are not allowed"},
		{"parent-traversal", "../etc/passwd", ".."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := (RestoreService{}).Restore(singleEntryManifest(symlinkEntry(link, tc.target)))
			if err == nil {
				t.Fatalf("Restore with link target %q returned nil, want an error", tc.target)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Restore error = %q, want it to contain %q", err.Error(), tc.want)
			}
		})
	}
}

func TestLegacyManifestWithUnknownKindDoesNotDelete(t *testing.T) {
	home := t.TempDir()
	pinBackupRoots(t, home)
	const body = "i was here before the backup\n"
	path := filepath.Join(home, "pre-existing", "keepme.txt")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create parent of %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}

	m := singleEntryManifest(ManifestEntry{OriginalPath: path, Existed: false, Kind: PathKindUnknown})
	if err := (RestoreService{}).Restore(m); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("file was removed by restore: %v", err)
	}
	if string(got) != body {
		t.Errorf("content = %q, want %q", got, body)
	}
}

func TestRestoreRejectsExistingOutsideRootSymlink(t *testing.T) {
	home := t.TempDir()
	pinBackupRoots(t, home)
	outside := t.TempDir()
	link := filepath.Join(home, "pre-existing-link")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("Symlink not available: %v", err)
	}
	before, err := os.Readlink(link)
	if err != nil {
		t.Fatalf("readlink %s: %v", link, err)
	}

	err = (RestoreService{}).Restore(singleEntryManifest(symlinkEntry(link, filepath.Base(outside))))
	if err == nil {
		t.Fatal("Restore over a symlink that leaves the allowed root returned nil, want an error")
	}
	if !strings.Contains(err.Error(), "invalid OriginalPath") {
		t.Fatalf("Restore error = %q, want it to contain %q", err.Error(), "invalid OriginalPath")
	}
	after, err := os.Readlink(link)
	if err != nil {
		t.Fatalf("readlink %s after restore: %v", link, err)
	}
	if after != before {
		t.Errorf("link text changed from %q to %q", before, after)
	}
}

func TestRestoreCreatesMissingParentDirForSymlink(t *testing.T) {
	home := t.TempDir()
	pinBackupRoots(t, home)
	if err := os.MkdirAll(filepath.Join(home, "target-dir"), 0o755); err != nil {
		t.Fatalf("create target-dir: %v", err)
	}
	link := filepath.Join(home, "missing-parent", "link")

	probe := filepath.Join(home, ".probe-symlink")
	if err := os.Symlink("x", probe); err != nil {
		t.Skipf("Symlink not available: %v", err)
	}
	_ = os.Remove(probe)

	target := filepath.Join("..", "target-dir")
	if err := (RestoreService{}).Restore(singleEntryManifest(symlinkEntry(link, target))); err != nil {
		t.Fatalf("Restore: %v; want nil when missing parent dir can be created", err)
	}
	assertSymlinkText(t, link, "../target-dir")
}
