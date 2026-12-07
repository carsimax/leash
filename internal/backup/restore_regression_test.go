package backup

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Regression tests for RestoreService: #2451 (scope containment through
// Roots), lsh#5006 F5 (the recorded mode wins), the PR #2021 review findings
// (path kinds, symlink collisions, ancestor-symlink escape) and BKUP-T30..T32
// (compressed and uncompressed restores).
//
// On macOS t.TempDir() returns an unresolved /var/folders/... spelling. These
// tests keep that spelling on purpose; do not resolve it.

// pinHomeDir points UserHomeDirFn at dir for this test.
func pinHomeDir(t *testing.T, dir string) {
	t.Helper()
	saved := UserHomeDirFn
	t.Cleanup(func() { UserHomeDirFn = saved })
	UserHomeDirFn = func() (string, error) { return dir, nil }
}

// pinBackupRoot points BackupRootFn at dir for this test.
func pinBackupRoot(t *testing.T, dir string) {
	t.Helper()
	saved := BackupRootFn
	t.Cleanup(func() { BackupRootFn = saved })
	BackupRootFn = func() (string, error) { return dir, nil }
}

// seedFile creates path (and its parents) with content and mode.
func seedFile(t *testing.T, path, content string, mode fs.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create parent of %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// requireContent fails the test unless path reads exactly want.
func requireContent(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if string(got) != want {
		t.Fatalf("%s = %q, want %q", path, got, want)
	}
}

// requireAbsent fails the test unless path does not exist.
func requireAbsent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("%s should not exist; stat err = %v", path, err)
	}
}

// requireErrorContaining fails unless err is non-nil and mentions every part.
func requireErrorContaining(t *testing.T, err error, parts ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("Restore succeeded, want an error containing %q", parts)
	}
	for _, part := range parts {
		if !strings.Contains(err.Error(), part) {
			t.Fatalf("Restore error %q does not contain %q", err.Error(), part)
		}
	}
}

func clockedSnapshotter() Snapshotter {
	return Snapshotter{now: func() time.Time { return time.Now() }}
}

// lsh#5006 F5: a restored file gets its recorded mode back, and a path the
// install created is removed.
func TestRestoreRecoversExistingFileAndRemovesCreatedOne(t *testing.T) {
	home := t.TempDir()
	pinHomeDir(t, home)
	pinBackupRoot(t, home)

	originalPath := filepath.Join(home, "config", "settings.json")
	removedPath := filepath.Join(home, "config", "extra.json")
	snapshot := filepath.Join(home, "backup", "files", "settings.json")
	seedFile(t, originalPath, "new\n", 0o644)
	seedFile(t, removedPath, "temporary\n", 0o644)
	seedFile(t, snapshot, "old\n", 0o600)

	manifest := Manifest{Entries: []ManifestEntry{
		{OriginalPath: originalPath, SnapshotPath: snapshot, Existed: true, Mode: 0o600},
		// An empty Kind is a legacy unknown kind that restore keeps, so the
		// created file must be marked as a regular file to be removed.
		{OriginalPath: removedPath, Existed: false, Kind: PathKindRegularFile},
	}}
	if err := (RestoreService{}).Restore(manifest); err != nil {
		t.Fatalf("Restore: %v", err)
	}

	requireContent(t, originalPath, "old\n")
	info, err := os.Stat(originalPath)
	if err != nil {
		t.Fatalf("stat restored file: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("restored mode = %o, want 600 (the recorded mode)", perm)
	}
	requireAbsent(t, removedPath)
}

func TestRestoreFailsWhenSnapshotIsMissing(t *testing.T) {
	tmp := t.TempDir()
	pinHomeDir(t, tmp)
	pinBackupRoot(t, tmp)

	manifest := Manifest{Entries: []ManifestEntry{{
		OriginalPath: filepath.Join(tmp, "out.json"),
		SnapshotPath: filepath.Join(tmp, "missing.json"),
		Existed:      true,
		Mode:         0o644,
	}}}
	if err := (RestoreService{}).Restore(manifest); err == nil {
		t.Fatal("Restore with a missing snapshot succeeded, want an error")
	}
}

// BKUP-T31.
func TestRestoreCompressedBackup(t *testing.T) {
	home := t.TempDir()
	pinHomeDir(t, home)
	src := filepath.Join(home, "config", "settings.json")
	seedFile(t, src, "original content\n", 0o644)

	manifest, err := clockedSnapshotter().Create(filepath.Join(home, "backup"), []string{src})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if !manifest.Compressed {
		t.Fatal("new snapshot is not compressed")
	}

	seedFile(t, src, "modified content\n", 0o644)
	if err := (RestoreService{}).Restore(manifest); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	requireContent(t, src, "original content\n")
}

// BKUP-T30.
func TestRestoreUncompressedLegacyBackup(t *testing.T) {
	home := t.TempDir()
	pinHomeDir(t, home)
	pinBackupRoot(t, home)

	app := filepath.Join(home, "config", "app.json")
	snapshot := filepath.Join(home, "backup", "files", "app.json")
	seedFile(t, app, "modified\n", 0o644)
	seedFile(t, snapshot, "original\n", 0o600)

	manifest := Manifest{Compressed: false, Entries: []ManifestEntry{
		{OriginalPath: app, SnapshotPath: snapshot, Existed: true, Mode: 0o600},
	}}
	if err := (RestoreService{}).Restore(manifest); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	requireContent(t, app, "original\n")
}

func TestRestoreCompressedBackupWithTwoFiles(t *testing.T) {
	home := t.TempDir()
	pinHomeDir(t, home)
	a := filepath.Join(home, "config", "a.json")
	b := filepath.Join(home, "config", "b.json")
	seedFile(t, a, "content-a\n", 0o644)
	seedFile(t, b, "content-b\n", 0o644)

	manifest, err := clockedSnapshotter().Create(filepath.Join(home, "backup"), []string{a, b})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	seedFile(t, a, "dirty-a\n", 0o644)
	seedFile(t, b, "dirty-b\n", 0o644)

	if err := (RestoreService{}).Restore(manifest); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	requireContent(t, a, "content-a\n")
	requireContent(t, b, "content-b\n")
}

func TestRestoreCompressedManifestWithoutArchiveFails(t *testing.T) {
	home := t.TempDir()
	rootDir := filepath.Join(home, "backup-no-archive")
	if err := os.MkdirAll(rootDir, 0o755); err != nil {
		t.Fatalf("create backup dir: %v", err)
	}

	manifest := Manifest{RootDir: rootDir, Compressed: true, Entries: []ManifestEntry{{
		OriginalPath: filepath.Join(home, "config", "settings.json"),
		SnapshotPath: "files/config/settings.json",
		Existed:      true,
		Mode:         0o644,
	}}}
	if err := (RestoreService{}).Restore(manifest); err == nil {
		t.Fatal("Restore without snapshot.tar.gz succeeded, want an error")
	}
}

// BKUP-T32.
func TestRestoreCompressedRemovesCreatedFiles(t *testing.T) {
	home := t.TempDir()
	pinHomeDir(t, home)
	kept := filepath.Join(home, "config", "kept.json")
	seedFile(t, kept, "data\n", 0o644)

	manifest, err := clockedSnapshotter().Create(filepath.Join(home, "backup"), []string{kept})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	extra := filepath.Join(home, "config", "extra.json")
	seedFile(t, extra, "should be removed\n", 0o644)
	manifest.Entries = append(manifest.Entries, ManifestEntry{OriginalPath: extra, Existed: false, Kind: PathKindRegularFile})

	if err := (RestoreService{}).Restore(manifest); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	requireAbsent(t, extra)
}

// #2451 property 1: with the workspace among the roots, a rollback restores
// and removes paths there without complaint.
func TestRestoreWithWorkspaceRootRestoresAndRemoves(t *testing.T) {
	home := t.TempDir()
	workspace := t.TempDir()
	pinBackupRoot(t, home)

	settings := filepath.Join(workspace, ".claude", "settings.json")
	snapshot := filepath.Join(home, "backup", "files", "settings.json")
	created := filepath.Join(workspace, ".config", "opencode", "opencode.json")
	seedFile(t, settings, "modified\n", 0o644)
	seedFile(t, snapshot, "original\n", 0o600)
	seedFile(t, created, "written by the failed install\n", 0o644)

	manifest := Manifest{RootDir: filepath.Join(home, "backup"), Entries: []ManifestEntry{
		{OriginalPath: settings, SnapshotPath: snapshot, Existed: true, Mode: 0o600},
		{OriginalPath: created, Existed: false, Kind: PathKindRegularFile},
	}}
	if err := (RestoreService{Roots: []string{home, workspace}}).Restore(manifest); err != nil {
		t.Fatalf("workspace-scoped rollback must not fail: %v", err)
	}
	requireContent(t, settings, "original\n")
	requireAbsent(t, created)
}

// #2451 property 2: a home-only root behaves as before.
func TestRestoreWithHomeOnlyRootUnchanged(t *testing.T) {
	home := t.TempDir()
	pinBackupRoot(t, home)

	settings := filepath.Join(home, "config", "settings.json")
	snapshot := filepath.Join(home, "backup", "files", "settings.json")
	seedFile(t, settings, "modified\n", 0o644)
	seedFile(t, snapshot, "original\n", 0o600)

	manifest := Manifest{Entries: []ManifestEntry{
		{OriginalPath: settings, SnapshotPath: snapshot, Existed: true, Mode: 0o600},
	}}
	if err := (RestoreService{Roots: []string{home}}).Restore(manifest); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	requireContent(t, settings, "original\n")
}

// #2451 property 3a: a ".." path that leaves the root is refused.
func TestRestoreRefusesTraversalOutsideRoot(t *testing.T) {
	parent := t.TempDir()
	workspace := filepath.Join(parent, "workspace")
	for _, dir := range []string{workspace, filepath.Join(parent, "secret")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("create %s: %v", dir, err)
		}
	}
	// filepath.Join cleans this to parent/secret/payload.json.
	escaping := filepath.Join(workspace, "..", "secret", "payload.json")

	manifest := Manifest{Entries: []ManifestEntry{{OriginalPath: escaping, Existed: false}}}
	err := (RestoreService{Roots: []string{workspace}}).Restore(manifest)
	requireErrorContaining(t, err, "invalid OriginalPath")
}

// #2451 property 3b: a path that leaves the root through a symlink is refused
// and the file behind the link is untouched.
func TestRestoreRefusesSymlinkOutsideRoot(t *testing.T) {
	workspace := t.TempDir()
	outside := t.TempDir()
	secret := filepath.Join(outside, "secret.json")
	seedFile(t, secret, "outside\n", 0o644)
	if err := os.Symlink(outside, filepath.Join(workspace, "link")); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	manifest := Manifest{Entries: []ManifestEntry{{
		OriginalPath: filepath.Join(workspace, "link", "secret.json"),
		Existed:      false,
	}}}
	err := (RestoreService{Roots: []string{workspace}}).Restore(manifest)
	requireErrorContaining(t, err, "invalid OriginalPath")
	requireContent(t, secret, "outside\n")
}

// #2451 property 4: the refusal names the roots it validated against.
func TestRestoreRefusalNamesValidatedRoots(t *testing.T) {
	t.Run("implicit home root", func(t *testing.T) {
		home := t.TempDir()
		pinHomeDir(t, home)
		outsidePath := filepath.Join(t.TempDir(), "outside.json")

		manifest := Manifest{Entries: []ManifestEntry{{OriginalPath: outsidePath, Existed: false}}}
		err := (RestoreService{}).Restore(manifest)
		requireErrorContaining(t, err, home)
	})

	t.Run("explicit home and workspace roots", func(t *testing.T) {
		home := t.TempDir()
		workspace := t.TempDir()
		outsidePath := filepath.Join(t.TempDir(), "outside.json")

		manifest := Manifest{Entries: []ManifestEntry{{OriginalPath: outsidePath, Existed: false}}}
		err := (RestoreService{Roots: []string{home, workspace}}).Restore(manifest)
		requireErrorContaining(t, err, home, workspace)
	})
}

// PR #2021 review: a not-yet-existing leaf below a symlinked ancestor must not
// count as inside the root.
func TestIsPathUnderRootFailsClosedOnAncestorSymlink(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "foo")); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	leaf := filepath.Join(root, "foo", "subdir", "newfile.json")
	if _, err := os.Lstat(leaf); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("precondition: %s should not exist; lstat err = %v", leaf, err)
	}

	if isPathUnderRoot(leaf, root) {
		t.Errorf("isPathUnderRoot(%q, %q) = true, want false (ancestor symlink leaves the root)", leaf, root)
	}
	plain := filepath.Join(root, "bar", "newfile.json")
	if !isPathUnderRoot(plain, root) {
		t.Errorf("isPathUnderRoot(%q, %q) = false, want true", plain, root)
	}
}

// PR #2021: a symlink-directory entry never replaces a regular file.
func TestRestoreRefusesSymlinkEntryOverRegularFile(t *testing.T) {
	home := t.TempDir()
	linkDir := filepath.Join(home, "link_dir")
	seedFile(t, linkDir, "regular file, not a symlink", 0o644)

	manifest := Manifest{Entries: []ManifestEntry{{
		OriginalPath: linkDir,
		Existed:      true,
		Kind:         PathKindSymlinkDirectory,
		LinkTarget:   "../somewhere_safe",
	}}}
	err := (RestoreService{Roots: []string{home}}).Restore(manifest)
	requireErrorContaining(t, err, "symlink-directory", "refusing")
	requireContent(t, linkDir, "regular file, not a symlink")
}

// PR #2021: a symlink whose on-disk target disagrees with the recorded one is
// refused rather than silently redirected.
func TestRestoreRefusesToRedirectMismatchedSymlink(t *testing.T) {
	home := t.TempDir()
	if err := os.Mkdir(filepath.Join(home, "on_disk_target"), 0o755); err != nil {
		t.Fatalf("create target dir: %v", err)
	}
	linkDir := filepath.Join(home, "link_dir")
	if err := os.Symlink("on_disk_target", linkDir); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	manifest := Manifest{Entries: []ManifestEntry{{
		OriginalPath: linkDir,
		Existed:      true,
		Kind:         PathKindSymlinkDirectory,
		LinkTarget:   "../somewhere_else",
	}}}
	err := (RestoreService{Roots: []string{home}}).Restore(manifest)
	requireErrorContaining(t, err, "redirect", "../somewhere_else")

	target, err := os.Readlink(linkDir)
	if err != nil {
		t.Fatalf("readlink: %v", err)
	}
	if target != "on_disk_target" {
		t.Fatalf("link target = %q, want %q", target, "on_disk_target")
	}
}

// PR #2021: a compressed snapshot holding a file, a directory and a directory
// symlink restores each kind, and removes a file created afterwards.
func TestRestoreCompressedWithMixedEntryKinds(t *testing.T) {
	home := t.TempDir()
	pinHomeDir(t, home)

	src := filepath.Join(home, "source")
	sub := filepath.Join(src, ".config", "sub")
	appJSON := filepath.Join(src, ".config", "app.json")
	linkToSub := filepath.Join(src, ".config", "link_to_sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatalf("create sub dir: %v", err)
	}
	seedFile(t, appJSON, "original app.json\n", 0o644)
	if err := os.Symlink("sub", linkToSub); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	manifest, err := clockedSnapshotter().Create(filepath.Join(home, "backup-mixed-entries"), []string{appJSON, sub, linkToSub})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if !manifest.Compressed {
		t.Fatal("new snapshot is not compressed")
	}

	created := filepath.Join(home, "restore_root", "created_by_sync")
	seedFile(t, created, "created-by-sync content\n", 0o644)
	manifest.Entries = append(manifest.Entries, ManifestEntry{
		OriginalPath: created,
		SnapshotPath: "files/created_by_sync",
		Existed:      false,
		Mode:         0o644,
		Kind:         PathKindRegularFile,
	})

	if err := (RestoreService{}).Restore(manifest); err != nil {
		t.Fatalf("Restore: %v", err)
	}

	data, err := os.ReadFile(appJSON)
	if err != nil {
		t.Fatalf("read app.json: %v", err)
	}
	if string(data) != "original app.json\n" {
		t.Errorf("app.json = %q, want %q", data, "original app.json\n")
	}

	subInfo, err := os.Stat(sub)
	if err != nil {
		t.Fatalf("stat sub: %v", err)
	}
	if !subInfo.IsDir() {
		t.Errorf("%s is not a directory after restore", sub)
	}

	linkInfo, err := os.Lstat(linkToSub)
	if err != nil {
		t.Fatalf("lstat link_to_sub: %v", err)
	}
	if linkInfo.Mode()&fs.ModeSymlink == 0 {
		t.Errorf("%s is not a symlink after restore (mode %v)", linkToSub, linkInfo.Mode())
	}
	if target, _ := os.Readlink(linkToSub); target != "sub" {
		t.Errorf("link_to_sub target = %q, want %q", target, "sub")
	}

	if _, err := os.Lstat(created); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%s should be removed; lstat err = %v", created, err)
	}
}
