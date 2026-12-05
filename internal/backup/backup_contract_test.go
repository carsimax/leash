package backup_test

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/backup"
)

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func permOf(t *testing.T, path string) fs.FileMode {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func wantErr(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v\n want %q", err, want)
	}
}

func wantErrPrefix(t *testing.T, err error, prefix string) {
	t.Helper()
	if err == nil || !strings.HasPrefix(err.Error(), prefix) {
		t.Fatalf("error = %v\n want prefix %q", err, prefix)
	}
}

// writeTarGz builds an archive by hand, for shapes CreateArchive never emits.
func writeTarGz(t *testing.T, path string, headers []tar.Header, bodies []string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	gw := gzip.NewWriter(f)
	tw := tar.NewWriter(gw)
	for i := range headers {
		hdr := headers[i]
		hdr.Size = int64(len(bodies[i]))
		if err := tw.WriteHeader(&hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(bodies[i])); err != nil {
			t.Fatal(err)
		}
	}
	for _, closer := range []func() error{tw.Close, gw.Close, f.Close} {
		if err := closer(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestContractConstants(t *testing.T) {
	for name, pair := range map[string][2]string{
		"ManifestFilename":         {backup.ManifestFilename, "manifest.json"},
		"ArchiveFilename":          {backup.ArchiveFilename, "snapshot.tar.gz"},
		"BackupSourceInstall":      {string(backup.BackupSourceInstall), "install"},
		"BackupSourceSync":         {string(backup.BackupSourceSync), "sync"},
		"BackupSourceUpgrade":      {string(backup.BackupSourceUpgrade), "upgrade"},
		"BackupSourceUninstall":    {string(backup.BackupSourceUninstall), "uninstall"},
		"PathKindUnknown":          {string(backup.PathKindUnknown), ""},
		"PathKindRegularFile":      {string(backup.PathKindRegularFile), "regular"},
		"PathKindDirectory":        {string(backup.PathKindDirectory), "directory"},
		"PathKindSymlinkDirectory": {string(backup.PathKindSymlinkDirectory), "symlink_directory"},
	} {
		if pair[0] != pair[1] {
			t.Errorf("%s = %q, want %q", name, pair[0], pair[1])
		}
	}
	if backup.DefaultRetentionCount != 5 {
		t.Errorf("DefaultRetentionCount = %d, want 5", backup.DefaultRetentionCount)
	}
}

// The package's own default for the backup root is derived from HOME only;
// the LSH_HOME override is wired in by internal/app, not here.
func TestContractDefaultRootsComeFromHome(t *testing.T) {
	home := isolate(t)
	t.Setenv("LSH_HOME", filepath.Join(home, "override"))
	if got, err := backup.BackupRootFn(); err != nil || got != filepath.Join(home, ".lsh", "backups") {
		t.Errorf("BackupRootFn() = %q, %v", got, err)
	}
	if got, err := backup.UserHomeDirFn(); err != nil || got != home {
		t.Errorf("UserHomeDirFn() = %q, %v", got, err)
	}
}

func TestContractManifestFile(t *testing.T) {
	isolate(t)

	t.Run("exact bytes, key order and omitted fields", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "a", "b", backup.ManifestFilename)
		m := backup.Manifest{
			ID:        "id-1",
			CreatedAt: time.Date(2026, 8, 12, 9, 30, 0, 5, time.FixedZone("", 2*60*60)),
			RootDir:   "/r/<x>&",
			Entries: []backup.ManifestEntry{
				{OriginalPath: "/h/a", SnapshotPath: "files/h/a", Existed: true, Mode: 0o644, Kind: backup.PathKindRegularFile},
				{OriginalPath: "/h/l", Existed: true, Mode: 0o755, Kind: backup.PathKindSymlinkDirectory, LinkTarget: "d"},
				{OriginalPath: "/h/n"},
			},
			Source:           backup.BackupSourceInstall,
			Description:      "note",
			FileCount:        1,
			CreatedByVersion: "5.1.0",
			Pinned:           true,
			Compressed:       true,
			Checksum:         "abc",
		}
		if err := backup.WriteManifest(path, m); err != nil {
			t.Fatal(err)
		}
		want := `{
  "id": "id-1",
  "created_at": "2026-08-12T09:30:00.000000005+02:00",
  "root_dir": "/r/` + jsonEscape("003c") + `x` + jsonEscape("003e") + jsonEscape("0026") + `",
  "entries": [
    {
      "original_path": "/h/a",
      "snapshot_path": "files/h/a",
      "existed": true,
      "mode": 420,
      "kind": "regular"
    },
    {
      "original_path": "/h/l",
      "snapshot_path": "",
      "existed": true,
      "mode": 493,
      "kind": "symlink_directory",
      "link_target": "d"
    },
    {
      "original_path": "/h/n",
      "snapshot_path": "",
      "existed": false
    }
  ],
  "source": "install",
  "description": "note",
  "file_count": 1,
  "created_by_version": "5.1.0",
  "pinned": true,
  "compressed": true,
  "checksum": "abc"
}
`
		if got := readFile(t, path); got != want {
			t.Errorf("manifest bytes =\n%s\nwant\n%s", got, want)
		}
		if got := permOf(t, path); got != 0o644 {
			t.Errorf("manifest mode = %o, want 0644", got)
		}
		if got := permOf(t, filepath.Dir(path)); got != 0o755 {
			t.Errorf("created parent mode = %o, want 0755", got)
		}
		back, err := backup.ReadManifest(path)
		if err != nil {
			t.Fatal(err)
		}
		if !back.CreatedAt.Equal(m.CreatedAt) {
			t.Errorf("CreatedAt = %v, want %v", back.CreatedAt, m.CreatedAt)
		}
		back.CreatedAt, m.CreatedAt = time.Time{}, time.Time{}
		if !reflect.DeepEqual(back, m) {
			t.Errorf("round trip = %#v, want %#v", back, m)
		}
	})

	t.Run("zero manifest", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), backup.ManifestFilename)
		if err := backup.WriteManifest(path, backup.Manifest{}); err != nil {
			t.Fatal(err)
		}
		want := "{\n  \"id\": \"\",\n  \"created_at\": \"0001-01-01T00:00:00Z\",\n  \"root_dir\": \"\",\n  \"entries\": null\n}\n"
		if got := readFile(t, path); got != want {
			t.Errorf("bytes = %q, want %q", got, want)
		}
	})

	t.Run("overwrite keeps the existing mode and truncates in place", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), backup.ManifestFilename)
		writeFile(t, path, strings.Repeat("x", 4096), 0o600)
		before, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := backup.WriteManifest(path, backup.Manifest{ID: "new"}); err != nil {
			t.Fatal(err)
		}
		after, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if after.Mode().Perm() != 0o600 || !os.SameFile(before, after) {
			t.Errorf("mode = %o, same file = %t; want the existing 0600 file rewritten in place", after.Mode().Perm(), os.SameFile(before, after))
		}
		if m, err := backup.ReadManifest(path); err != nil || m.ID != "new" {
			t.Errorf("ReadManifest = %#v, %v", m, err)
		}
	})

	t.Run("a symlinked manifest is written through", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "real.json")
		writeFile(t, target, "{}", 0o644)
		link := filepath.Join(dir, backup.ManifestFilename)
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		if err := backup.WriteManifest(link, backup.Manifest{ID: "through"}); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(readFile(t, target), `"id": "through"`) {
			t.Error("WriteManifest did not follow the symlink")
		}
	})

	t.Run("errors", func(t *testing.T) {
		dir := t.TempDir()
		missing := filepath.Join(dir, "missing.json")
		_, err := backup.ReadManifest(missing)
		wantErrPrefix(t, err, fmt.Sprintf("read manifest %q: ", missing))
		if !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("missing manifest error = %v, want it to wrap fs.ErrNotExist", err)
		}

		corrupt := filepath.Join(dir, "corrupt.json")
		writeFile(t, corrupt, "{", 0o644)
		got, err := backup.ReadManifest(corrupt)
		wantErrPrefix(t, err, fmt.Sprintf("unmarshal manifest %q: ", corrupt))
		if !reflect.DeepEqual(got, backup.Manifest{}) {
			t.Errorf("ReadManifest next to an error = %#v, want the zero manifest", got)
		}

		asDir := filepath.Join(dir, "is-a-dir")
		if err := os.Mkdir(asDir, 0o755); err != nil {
			t.Fatal(err)
		}
		wantErrPrefix(t, backup.WriteManifest(asDir, backup.Manifest{}), fmt.Sprintf("write manifest %q: ", asDir))

		blocker := filepath.Join(dir, "blocker")
		writeFile(t, blocker, "x", 0o644)
		below := filepath.Join(blocker, "sub", backup.ManifestFilename)
		// The message quotes the manifest path, not the directory it tried to create.
		wantErrPrefix(t, backup.WriteManifest(below, backup.Manifest{}), fmt.Sprintf("create manifest directory %q: ", below))
	})
}

func TestContractDisplayLabelFormat(t *testing.T) {
	at := time.Date(2026, 8, 12, 9, 30, 59, 0, time.UTC)
	local := at.Local().Format("2006-01-02 15:04")
	for _, tt := range []struct {
		m    backup.Manifest
		want string
	}{
		{backup.Manifest{CreatedAt: at}, "unknown source — " + local},
		{backup.Manifest{CreatedAt: at, Source: "migration", FileCount: -1}, "unknown source — " + local},
		{backup.Manifest{CreatedAt: at, Source: backup.BackupSourceUninstall, FileCount: 1}, "uninstall — " + local + " (1 files)"},
		{backup.Manifest{CreatedAt: at, Source: backup.BackupSourceSync, FileCount: 12, Pinned: true, Description: "ignored"}, "[pinned] sync — " + local + " (12 files)"},
	} {
		if got := tt.m.DisplayLabel(); got != tt.want {
			t.Errorf("DisplayLabel = %q, want %q", got, tt.want)
		}
	}
}

func TestContractDeleteBackup(t *testing.T) {
	home := isolate(t)
	root := backupsRoot(home)

	wantErr(t, backup.DeleteBackup(backup.Manifest{}), "backup has no root directory")

	inside := filepath.Join(root, "b1")
	writeFile(t, filepath.Join(inside, "nested", "f"), "x", 0o644)
	if err := backup.DeleteBackup(backup.Manifest{RootDir: inside}); err != nil || exists(inside) {
		t.Fatalf("DeleteBackup inside the root = %v, still exists = %t", err, exists(inside))
	}
	if err := backup.DeleteBackup(backup.Manifest{RootDir: inside}); err != nil {
		t.Errorf("DeleteBackup of an already missing directory = %v, want nil", err)
	}
	if err := backup.DeleteBackup(backup.Manifest{RootDir: filepath.Join(root, "x", "..", "b2", "deep")}); err != nil {
		t.Errorf("DeleteBackup of a missing nested path = %v, want nil", err)
	}

	outside := filepath.Join(home, "outside")
	sibling := root + "-evil"
	link := filepath.Join(root, "link")
	for _, dir := range []string{outside, sibling} {
		writeFile(t, filepath.Join(dir, "keep"), "x", 0o644)
	}
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	for _, refused := range []string{outside, sibling, root, root + "/", filepath.Join(root, "..", "outside"), filepath.Join(root, "b", "..", "..", "outside"), "/", "relative/path", link, filepath.Join(link, "keep")} {
		err := backup.DeleteBackup(backup.Manifest{RootDir: refused})
		wantErr(t, err, fmt.Sprintf("backup RootDir %q is outside the expected backup directory — refusing to delete", refused))
	}
	for _, kept := range []string{filepath.Join(outside, "keep"), filepath.Join(sibling, "keep"), link} {
		if !exists(kept) {
			t.Errorf("%s was removed by a refused delete", kept)
		}
	}

	original := backup.BackupRootFn
	t.Cleanup(func() { backup.BackupRootFn = original })
	backup.BackupRootFn = func() (string, error) { return "", errors.New("no home") }
	wantErr(t, backup.DeleteBackup(backup.Manifest{RootDir: inside}), "validate backup root dir: no home")
}

func TestContractRenameAndTogglePin(t *testing.T) {
	home := isolate(t)

	wantErr(t, backup.RenameBackup(backup.Manifest{}, "x"), "backup has no root directory")
	wantErr(t, backup.TogglePin(backup.Manifest{}), "backup has no root directory")

	// Both rewrite the manifest from the value they are given: what is on
	// disk is not read first, and the directory need not be a backup or sit
	// under the backup root.
	dir := filepath.Join(home, "anywhere", "b1")
	writeFile(t, filepath.Join(dir, backup.ManifestFilename), `{"id":"on-disk","description":"on disk","pinned":true,"checksum":"on-disk"}`, 0o644)
	inMemory := backup.Manifest{ID: "in-memory", RootDir: dir, Description: "old", Checksum: "mem"}

	if err := backup.RenameBackup(inMemory, "new <name>"); err != nil {
		t.Fatal(err)
	}
	if inMemory.Description != "old" {
		t.Error("RenameBackup changed the caller's manifest")
	}
	got, err := backup.ReadManifest(filepath.Join(dir, backup.ManifestFilename))
	if err != nil {
		t.Fatal(err)
	}
	if want := (backup.Manifest{ID: "in-memory", RootDir: dir, Description: "new <name>", Checksum: "mem"}); !reflect.DeepEqual(got, want) {
		t.Errorf("after RenameBackup = %#v, want %#v", got, want)
	}

	if err := backup.TogglePin(inMemory); err != nil {
		t.Fatal(err)
	}
	if inMemory.Pinned {
		t.Error("TogglePin changed the caller's manifest")
	}
	got, err = backup.ReadManifest(filepath.Join(dir, backup.ManifestFilename))
	if err != nil {
		t.Fatal(err)
	}
	if want := (backup.Manifest{ID: "in-memory", RootDir: dir, Description: "old", Checksum: "mem", Pinned: true}); !reflect.DeepEqual(got, want) {
		t.Errorf("after TogglePin = %#v, want %#v (the earlier rename is overwritten by the stale value)", got, want)
	}
	// Toggling the same stale value again pins again; it does not unpin.
	if err := backup.TogglePin(inMemory); err != nil {
		t.Fatal(err)
	}
	if got, _ = backup.ReadManifest(filepath.Join(dir, backup.ManifestFilename)); !got.Pinned {
		t.Error("TogglePin flips the value it is given, not the value on disk")
	}
	pinned := inMemory
	pinned.Pinned = true
	if err := backup.TogglePin(pinned); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(readFile(t, filepath.Join(dir, backup.ManifestFilename)), "pinned") {
		t.Error("an unpinned manifest must omit the pinned key")
	}

	// A missing directory is created.
	fresh := filepath.Join(home, "anywhere", "fresh")
	if err := backup.RenameBackup(backup.Manifest{RootDir: fresh}, "d"); err != nil || !exists(filepath.Join(fresh, backup.ManifestFilename)) {
		t.Errorf("RenameBackup into a missing directory = %v", err)
	}
}

func TestContractComputeChecksum(t *testing.T) {
	home := isolate(t)
	a := filepath.Join(home, "a.txt")
	b := filepath.Join(home, "b.txt")
	writeFile(t, a, "alpha", 0o644)
	writeFile(t, b, "", 0o600)
	dir := filepath.Join(home, "dir")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(home, "link-to-a")
	if err := os.Symlink("a.txt", link); err != nil {
		t.Fatal(err)
	}
	dangling := filepath.Join(home, "dangling")
	if err := os.Symlink("nowhere", dangling); err != nil {
		t.Fatal(err)
	}

	// Independent statement of the algorithm: for each regular file, in
	// byte order of the path as given, "<path>:<sha256 hex of content>\n";
	// the result is the sha256 hex of that text.
	composite := func(pairs ...string) string {
		var text strings.Builder
		for i := 0; i < len(pairs); i += 2 {
			fmt.Fprintf(&text, "%s:%x\n", pairs[i], sha256.Sum256([]byte(pairs[i+1])))
		}
		return fmt.Sprintf("%x", sha256.Sum256([]byte(text.String())))
	}

	for _, tt := range []struct {
		name  string
		paths []string
		want  string
	}{
		{"nil", nil, ""},
		{"only skipped kinds", []string{dir, dangling, filepath.Join(home, "missing")}, ""},
		{"sorted by path", []string{b, a}, composite(a, "alpha", b, "")},
		{"a single empty file is not the empty checksum", []string{b}, composite(b, "")},
		{"duplicates are hashed twice", []string{a, a}, composite(a, "alpha", a, "alpha")},
		{"symlink is followed and hashed under its own path", []string{link}, composite(link, "alpha")},
		{"paths are used as given, not cleaned", []string{home + "/./a.txt"}, composite(home+"/./a.txt", "alpha")},
		{"skipped entries do not contribute", []string{dir, a, dangling}, composite(a, "alpha")},
	} {
		got, err := backup.ComputeChecksum(tt.paths)
		if err != nil || got != tt.want {
			t.Errorf("%s: ComputeChecksum = %q, %v; want %q", tt.name, got, err, tt.want)
		}
	}

	below := filepath.Join(a, "below-a-file")
	_, err := backup.ComputeChecksum([]string{below})
	wantErrPrefix(t, err, fmt.Sprintf("stat %q: ", below))

	if os.Getuid() != 0 {
		secret := filepath.Join(home, "secret")
		writeFile(t, secret, "x", 0o000)
		_, err := backup.ComputeChecksum([]string{a, secret})
		wantErrPrefix(t, err, fmt.Sprintf("read %q: ", secret))
	}
}

func TestContractSnapshotCreate(t *testing.T) {
	t.Run("no paths", func(t *testing.T) {
		home := isolate(t)
		dir := filepath.Join(backupsRoot(home), "deep", "id-0") + "/"
		m, err := backup.NewSnapshotter().Create(dir, nil)
		if err != nil {
			t.Fatal(err)
		}
		if m.ID != "id-0" || m.RootDir != dir {
			t.Errorf("ID = %q, RootDir = %q; want the base name and the directory exactly as given", m.ID, m.RootDir)
		}
		if m.Entries == nil || len(m.Entries) != 0 || m.FileCount != 0 || m.Compressed {
			t.Errorf("manifest = %#v, want an empty non-nil entry list, no files, not compressed", m)
		}
		if want := fmt.Sprintf("%x", sha256.Sum256(nil)); m.Checksum != want {
			t.Errorf("Checksum = %q, want the sha256 of no bytes %q", m.Checksum, want)
		}
		if m.Source != "" || m.Description != "" || m.CreatedByVersion != "" || m.Pinned {
			t.Errorf("Create must leave source, description, version and pin unset: %#v", m)
		}
		if exists(filepath.Join(dir, backup.ArchiveFilename)) {
			t.Error("an archive was written for a snapshot without files")
		}
		raw := readFile(t, filepath.Join(dir, backup.ManifestFilename))
		if !strings.Contains(raw, "\"entries\": [],\n") || strings.Contains(raw, "compressed") || strings.Contains(raw, "file_count") {
			t.Errorf("manifest bytes = %s", raw)
		}
		if got := permOf(t, filepath.Join(backupsRoot(home), "deep")); got != 0o755 {
			t.Errorf("created snapshot parent mode = %o, want 0755", got)
		}
	})

	t.Run("entries follow the given order, duplicates included", func(t *testing.T) {
		home := isolate(t)
		file := filepath.Join(home, "f.txt")
		writeFile(t, file, "data", 0o640)
		missing := filepath.Join(home, "missing")
		dir := filepath.Join(backupsRoot(home), "id-1")
		m, err := backup.NewSnapshotter().Create(dir, []string{missing, home + "/x/../f.txt", file, missing})
		if err != nil {
			t.Fatal(err)
		}
		rel := "files/" + strings.TrimPrefix(file, "/")
		want := []backup.ManifestEntry{
			{OriginalPath: missing, Kind: backup.PathKindRegularFile},
			{OriginalPath: file, SnapshotPath: rel, Existed: true, Mode: 0o640, Kind: backup.PathKindRegularFile},
			{OriginalPath: file, SnapshotPath: rel, Existed: true, Mode: 0o640, Kind: backup.PathKindRegularFile},
			{OriginalPath: missing, Kind: backup.PathKindRegularFile},
		}
		if !reflect.DeepEqual(m.Entries, want) {
			t.Errorf("entries = %#v\nwant %#v", m.Entries, want)
		}
		if m.FileCount != 2 || !m.Compressed {
			t.Errorf("FileCount = %d, Compressed = %t; want 2 (duplicates counted), true", m.FileCount, m.Compressed)
		}
		wantSum, _ := backup.ComputeChecksum([]string{file, file})
		if m.Checksum != wantSum {
			t.Errorf("Checksum = %q, want the checksum over the cleaned source paths, duplicates included (%q)", m.Checksum, wantSum)
		}
		extracted, err := backup.ExtractArchive(filepath.Join(dir, backup.ArchiveFilename), filepath.Join(home, "out"))
		if err != nil || len(extracted) != 2 || extracted[0].RelPath != rel || extracted[1].RelPath != rel {
			t.Errorf("archive entries = %#v, %v; want the file stored twice under %q", extracted, err, rel)
		}
	})

	t.Run("an existing snapshot directory is reused and overwritten", func(t *testing.T) {
		home := isolate(t)
		file := filepath.Join(home, "f.txt")
		writeFile(t, file, "one", 0o644)
		dir := filepath.Join(backupsRoot(home), "id-2")
		writeFile(t, filepath.Join(dir, "stale.txt"), "stale", 0o644)
		if _, err := backup.NewSnapshotter().Create(dir, []string{file}); err != nil {
			t.Fatal(err)
		}
		// Second run with nothing to archive: the old archive stays on disk
		// while the manifest says the backup is not compressed.
		m, err := backup.NewSnapshotter().Create(dir, []string{filepath.Join(home, "missing")})
		if err != nil {
			t.Fatal(err)
		}
		if m.Compressed || !exists(filepath.Join(dir, backup.ArchiveFilename)) || !exists(filepath.Join(dir, "stale.txt")) {
			t.Errorf("Compressed = %t, archive kept = %t, stale file kept = %t; want false, true, true",
				m.Compressed, exists(filepath.Join(dir, backup.ArchiveFilename)), exists(filepath.Join(dir, "stale.txt")))
		}
	})

	t.Run("special files and relative paths", func(t *testing.T) {
		home := isolate(t)
		t.Chdir(home)
		writeFile(t, filepath.Join(home, "rel", "f.txt"), "data", 0o644)
		m, err := backup.NewSnapshotter().Create(filepath.Join(backupsRoot(home), "id-3"), []string{"rel/f.txt", "", "/"})
		if err != nil {
			t.Fatal(err)
		}
		if got := m.Entries[0]; got.OriginalPath != "rel/f.txt" || got.SnapshotPath != "files/rel/f.txt" || !got.Existed {
			t.Errorf("relative path entry = %#v", got)
		}
		if got := m.Entries[1]; got.OriginalPath != "." || got.Kind != backup.PathKindDirectory || !got.Existed {
			t.Errorf("empty path entry = %#v, want the current directory recorded as a directory", got)
		}
		if got := m.Entries[2]; got.OriginalPath != "/" || got.Kind != backup.PathKindDirectory || got.SnapshotPath != "" {
			t.Errorf("root path entry = %#v", got)
		}
	})

	t.Run("failures leave a directory without a manifest", func(t *testing.T) {
		if os.Getuid() == 0 {
			t.Skip("permission checks do not apply to root")
		}
		home := isolate(t)
		ok := filepath.Join(home, "ok.txt")
		writeFile(t, ok, "fine", 0o644)
		secret := filepath.Join(home, "secret.txt")
		writeFile(t, secret, "x", 0o000)
		dir := filepath.Join(backupsRoot(home), "id-4")
		m, err := backup.NewSnapshotter().Create(dir, []string{ok, secret})
		archive := filepath.Join(dir, backup.ArchiveFilename)
		wantErrPrefix(t, err, fmt.Sprintf("create archive %q: read source file %q: ", archive, secret))
		if !reflect.DeepEqual(m, backup.Manifest{}) {
			t.Errorf("manifest next to an error = %#v, want zero", m)
		}
		if exists(filepath.Join(dir, backup.ManifestFilename)) || !exists(dir) {
			t.Errorf("after a failed create: manifest exists = %t, directory exists = %t; want false, true",
				exists(filepath.Join(dir, backup.ManifestFilename)), exists(dir))
		}

		locked := filepath.Join(home, "locked")
		writeFile(t, filepath.Join(locked, "inner.txt"), "x", 0o644)
		if err := os.Chmod(locked, 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
		inner := filepath.Join(locked, "inner.txt")
		_, err = backup.NewSnapshotter().Create(filepath.Join(backupsRoot(home), "id-5"), []string{inner})
		wantErrPrefix(t, err, fmt.Sprintf("lstat source path %q: ", inner))

		blocker := filepath.Join(home, "blocker")
		writeFile(t, blocker, "x", 0o644)
		below := filepath.Join(blocker, "snap")
		_, err = backup.NewSnapshotter().Create(below, nil)
		wantErrPrefix(t, err, fmt.Sprintf("create snapshot directory %q: ", below))
	})

	t.Run("setuid, setgid and sticky bits are recorded in Go's encoding", func(t *testing.T) {
		home := isolate(t)
		file := filepath.Join(home, "tool")
		writeFile(t, file, "x", 0o755)
		if err := os.Chmod(file, 0o755|fs.ModeSticky); err != nil {
			t.Skipf("cannot set the sticky bit: %v", err)
		}
		info, err := os.Stat(file)
		if err != nil || info.Mode()&fs.ModeSticky == 0 {
			t.Skip("the filesystem dropped the sticky bit")
		}
		m, err := backup.NewSnapshotter().Create(filepath.Join(backupsRoot(home), "id-6"), []string{file})
		if err != nil {
			t.Fatal(err)
		}
		if want := uint32(fs.ModeSticky | 0o755); m.Entries[0].Mode != want {
			t.Errorf("Mode = %#o, want %#o (the io/fs mode value, not the Unix st_mode)", m.Entries[0].Mode, want)
		}
	})
}

func TestContractArchive(t *testing.T) {
	home := isolate(t)

	t.Run("empty archive", func(t *testing.T) {
		archive := filepath.Join(home, "new", "dir", "empty.tar.gz")
		if err := backup.CreateArchive(archive, nil); err != nil {
			t.Fatal(err)
		}
		dest := filepath.Join(home, "empty-out")
		got, err := backup.ExtractArchive(archive, dest)
		if err != nil || got != nil {
			t.Errorf("ExtractArchive of an empty archive = %#v, %v; want nil, nil", got, err)
		}
		if exists(dest) {
			t.Error("extracting nothing created the destination directory")
		}
	})

	t.Run("create errors", func(t *testing.T) {
		missing := filepath.Join(home, "missing-source")
		archive := filepath.Join(home, "partial.tar.gz")
		err := backup.CreateArchive(archive, []backup.ArchiveEntry{{RelPath: "files/x", SourcePath: missing, Mode: 0o644}})
		wantErrPrefix(t, err, fmt.Sprintf("read source file %q: ", missing))
		if !exists(archive) {
			t.Error("a failed CreateArchive currently leaves the partial archive file behind")
		}

		blocker := filepath.Join(home, "archive-blocker")
		writeFile(t, blocker, "x", 0o644)
		err = backup.CreateArchive(filepath.Join(blocker, "sub", "a.tar.gz"), nil)
		wantErrPrefix(t, err, fmt.Sprintf("create archive directory %q: ", filepath.Join(blocker, "sub")))

		asDir := filepath.Join(home, "archive-is-dir")
		if err := os.Mkdir(asDir, 0o755); err != nil {
			t.Fatal(err)
		}
		wantErrPrefix(t, backup.CreateArchive(asDir, nil), fmt.Sprintf("create archive file %q: ", asDir))
	})

	t.Run("extract: modes, order, overwrite and returned entries", func(t *testing.T) {
		src := filepath.Join(home, "src.txt")
		writeFile(t, src, "payload", 0o644)
		archive := filepath.Join(home, "modes.tar.gz")
		entries := []backup.ArchiveEntry{
			{RelPath: "files/b/exec", SourcePath: src, Mode: 0o755},
			{RelPath: "files/a/private", SourcePath: src, Mode: 0o600},
			{RelPath: "files/a/zero-mode", SourcePath: src, Mode: 0},
		}
		if err := backup.CreateArchive(archive, entries); err != nil {
			t.Fatal(err)
		}
		dest := filepath.Join(home, "modes-out")
		writeFile(t, filepath.Join(dest, "files", "a", "private"), "previous content that is longer", 0o644)
		got, err := backup.ExtractArchive(archive, dest)
		if err != nil {
			t.Fatal(err)
		}
		want := []backup.ArchiveEntry{
			{RelPath: "files/b/exec", SourcePath: filepath.Join(dest, "files/b/exec"), Mode: 0o755},
			{RelPath: "files/a/private", SourcePath: filepath.Join(dest, "files/a/private"), Mode: 0o600},
			{RelPath: "files/a/zero-mode", SourcePath: filepath.Join(dest, "files/a/zero-mode"), Mode: 0},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("extracted = %#v\nwant %#v", got, want)
		}
		if permOf(t, want[0].SourcePath) != 0o755 || permOf(t, want[2].SourcePath) != 0 {
			t.Errorf("extracted modes = %o, %o; want 0755 and 0000", permOf(t, want[0].SourcePath), permOf(t, want[2].SourcePath))
		}
		// An existing destination file is truncated and keeps its own mode.
		if readFile(t, want[1].SourcePath) != "payload" || permOf(t, want[1].SourcePath) != 0o644 {
			t.Errorf("overwritten file = %q mode %o", readFile(t, want[1].SourcePath), permOf(t, want[1].SourcePath))
		}
		if permOf(t, filepath.Join(dest, "files", "b")) != 0o755 {
			t.Errorf("intermediate directory mode = %o, want 0755", permOf(t, filepath.Join(dest, "files", "b")))
		}
	})

	t.Run("extract: names that leave the destination", func(t *testing.T) {
		for name, wantMsg := range map[string]string{
			"../escape.txt":      `archive entry "../escape.txt" escapes destination directory`,
			"a/../../escape.txt": `archive entry "a/../../escape.txt" escapes destination directory`,
			".":                  `archive entry "." escapes destination directory`,
			"a/..":               `archive entry "a/.." escapes destination directory`,
		} {
			archive := filepath.Join(home, "escape.tar.gz")
			writeTarGz(t, archive, []tar.Header{
				{Typeflag: tar.TypeReg, Name: "first.txt", Mode: 0o644},
				{Typeflag: tar.TypeReg, Name: name, Mode: 0o644},
				{Typeflag: tar.TypeReg, Name: "last.txt", Mode: 0o644},
			}, []string{"1", "2", "3"})
			dest := filepath.Join(home, "escape-out")
			if err := os.RemoveAll(dest); err != nil {
				t.Fatal(err)
			}
			got, err := backup.ExtractArchive(archive, dest)
			wantErr(t, err, wantMsg)
			if got != nil {
				t.Errorf("%s: entries next to an error = %#v, want nil", name, got)
			}
			// Extraction stops at the offending entry; what came before stays.
			if !exists(filepath.Join(dest, "first.txt")) || exists(filepath.Join(dest, "last.txt")) || exists(filepath.Join(home, "escape.txt")) {
				t.Errorf("%s: first kept = %t, last written = %t, escaped = %t", name,
					exists(filepath.Join(dest, "first.txt")), exists(filepath.Join(dest, "last.txt")), exists(filepath.Join(home, "escape.txt")))
			}
		}
	})

	t.Run("extract: absolute names land inside the destination, other types are skipped", func(t *testing.T) {
		archive := filepath.Join(home, "mixed.tar.gz")
		writeTarGz(t, archive, []tar.Header{
			{Typeflag: tar.TypeDir, Name: "only-a-dir/", Mode: 0o755},
			{Typeflag: tar.TypeSymlink, Name: "link", Linkname: "/etc/passwd"},
			{Typeflag: tar.TypeLink, Name: "hard", Linkname: "abs.txt"},
			{Typeflag: tar.TypeReg, Name: "/abs.txt", Mode: 0o644},
		}, []string{"", "", "", "abs"})
		dest := filepath.Join(home, "mixed-out")
		got, err := backup.ExtractArchive(archive, dest)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0].RelPath != "/abs.txt" || got[0].SourcePath != filepath.Join(dest, "abs.txt") {
			t.Errorf("extracted = %#v", got)
		}
		for _, skipped := range []string{"only-a-dir", "link", "hard"} {
			if exists(filepath.Join(dest, skipped)) {
				t.Errorf("%s was created", skipped)
			}
		}
	})

	t.Run("extract: unreadable archives", func(t *testing.T) {
		missing := filepath.Join(home, "no-such.tar.gz")
		_, err := backup.ExtractArchive(missing, filepath.Join(home, "x"))
		wantErrPrefix(t, err, fmt.Sprintf("open archive %q: ", missing))
		if !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("error = %v, want it to wrap fs.ErrNotExist", err)
		}

		notGzip := filepath.Join(home, "not-gzip.tar.gz")
		writeFile(t, notGzip, "plain text", 0o644)
		_, err = backup.ExtractArchive(notGzip, filepath.Join(home, "x"))
		wantErrPrefix(t, err, fmt.Sprintf("create gzip reader for %q: ", notGzip))

		empty := filepath.Join(home, "zero-bytes.tar.gz")
		writeFile(t, empty, "", 0o644)
		_, err = backup.ExtractArchive(empty, filepath.Join(home, "x"))
		wantErrPrefix(t, err, fmt.Sprintf("create gzip reader for %q: ", empty))

		src := filepath.Join(home, "big.txt")
		writeFile(t, src, strings.Repeat("0123456789abcdef", 4096), 0o644)
		whole := filepath.Join(home, "whole.tar.gz")
		if err := backup.CreateArchive(whole, []backup.ArchiveEntry{{RelPath: "files/big.txt", SourcePath: src, Mode: 0o644}}); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(whole)
		if err != nil {
			t.Fatal(err)
		}
		cut := filepath.Join(home, "cut.tar.gz")
		writeFile(t, cut, string(data[:len(data)/2]), 0o644)
		got, err := backup.ExtractArchive(cut, filepath.Join(home, "cut-out"))
		if err == nil || got != nil {
			t.Errorf("ExtractArchive of a truncated archive = %#v, %v; want an error", got, err)
		}
	})
}

func stampedBackup(t *testing.T, root, name string, m backup.Manifest) backup.Manifest {
	t.Helper()
	if m.ID == "" {
		m.ID = name
	}
	if m.RootDir == "" {
		m.RootDir = filepath.Join(root, name)
	}
	if err := backup.WriteManifest(filepath.Join(root, name, backup.ManifestFilename), m); err != nil {
		t.Fatal(err)
	}
	return m
}

func day(n int) time.Time { return time.Date(2026, 1, n, 0, 0, 0, 0, time.UTC) }

func TestContractDuplicateManifest(t *testing.T) {
	home := isolate(t)
	root := backupsRoot(home)

	if m, ok, err := backup.DuplicateManifest(root, "abc"); ok || err != nil || !reflect.DeepEqual(m, backup.Manifest{}) {
		t.Errorf("missing backup dir = %#v, %t, %v; want no match", m, ok, err)
	}
	blocker := filepath.Join(home, "file")
	writeFile(t, blocker, "x", 0o644)
	_, _, err := backup.DuplicateManifest(blocker, "abc")
	wantErrPrefix(t, err, fmt.Sprintf("list backup dir %q: ", blocker))
	if _, ok, err := backup.DuplicateManifest(blocker, ""); ok || err != nil {
		t.Errorf("an empty checksum must return before touching the directory, got %t, %v", ok, err)
	}

	stampedBackup(t, root, "a-old", backup.Manifest{CreatedAt: day(1), Checksum: "abc"})
	newest := stampedBackup(t, root, "b-new", backup.Manifest{CreatedAt: day(3), Checksum: "abc", Pinned: true, Source: backup.BackupSourceSync})
	// Not backups: a file, a directory without a manifest, a broken manifest,
	// and a symlink to a real backup directory.
	writeFile(t, filepath.Join(root, "z-file"), "x", 0o644)
	writeFile(t, filepath.Join(root, "z-broken", backup.ManifestFilename), `{"created_at":"2099-01-01T00:00:00Z","checksum":"abc"`, 0o644)
	if err := os.Mkdir(filepath.Join(root, "z-empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	elsewhere := filepath.Join(home, "elsewhere")
	stampedBackup(t, home, "elsewhere", backup.Manifest{CreatedAt: day(9), Checksum: "zzz"})
	if err := os.Symlink(elsewhere, filepath.Join(root, "z-link")); err != nil {
		t.Fatal(err)
	}

	got, ok, err := backup.DuplicateManifest(root, "abc")
	if err != nil || !ok || !reflect.DeepEqual(got, newest) {
		t.Errorf("DuplicateManifest = %#v, %t, %v; want the newest manifest %#v (pinned backups count, non-backups are ignored)", got, ok, err, newest)
	}

	// Equal timestamps: the first directory in name order wins.
	stampedBackup(t, root, "c-tie", backup.Manifest{CreatedAt: day(3), Checksum: "other"})
	if got, ok, _ := backup.DuplicateManifest(root, "abc"); !ok || got.ID != "b-new" {
		t.Errorf("tie = %q, %t; want b-new", got.ID, ok)
	}
	if _, ok, _ := backup.DuplicateManifest(root, "other"); ok {
		t.Error("the later directory of a tie must not be treated as the most recent backup")
	}
}

func TestContractPrune(t *testing.T) {
	t.Run("no-op cases", func(t *testing.T) {
		home := isolate(t)
		root := backupsRoot(home)
		for _, n := range []int{0, -1} {
			if deleted, err := backup.Prune(filepath.Join(home, "file-or-missing"), n); deleted != nil || err != nil {
				t.Errorf("Prune(%d) = %v, %v; want nil, nil without reading the directory", n, deleted, err)
			}
		}
		if deleted, err := backup.Prune(root, 3); deleted != nil || err != nil {
			t.Errorf("Prune of a missing directory = %v, %v", deleted, err)
		}
		blocker := filepath.Join(home, "file")
		writeFile(t, blocker, "x", 0o644)
		_, err := backup.Prune(blocker, 1)
		wantErrPrefix(t, err, fmt.Sprintf("list backup dir %q: ", blocker))
	})

	t.Run("order, pins and non-backups", func(t *testing.T) {
		home := isolate(t)
		root := backupsRoot(home)
		// Directory names deliberately disagree with creation times: age is
		// decided by created_at only.
		stampedBackup(t, root, "a", backup.Manifest{CreatedAt: day(5)})
		stampedBackup(t, root, "b", backup.Manifest{CreatedAt: day(1), ID: "id-of-b"})
		stampedBackup(t, root, "c", backup.Manifest{CreatedAt: day(4), Pinned: true})
		stampedBackup(t, root, "d", backup.Manifest{CreatedAt: day(2)})
		stampedBackup(t, root, "e", backup.Manifest{CreatedAt: day(3)})
		stampedBackup(t, root, "f", backup.Manifest{CreatedAt: day(0), Pinned: true})
		writeFile(t, filepath.Join(root, "stray.txt"), "x", 0o644)
		writeFile(t, filepath.Join(root, "no-manifest", "data"), "x", 0o644)
		writeFile(t, filepath.Join(root, "broken", backup.ManifestFilename), "{", 0o644)

		deleted, err := backup.Prune(root, 1)
		if err != nil || !slices.Equal(deleted, []string{"e", "d", "id-of-b"}) {
			t.Fatalf("Prune = %q, %v; want the excess unpinned backups newest first, by manifest ID", deleted, err)
		}
		var left []string
		entries, _ := os.ReadDir(root)
		for _, e := range entries {
			left = append(left, e.Name())
		}
		if want := []string{"a", "broken", "c", "f", "no-manifest", "stray.txt"}; !slices.Equal(left, want) {
			t.Errorf("left in the backup root = %v, want %v", left, want)
		}
		if deleted, err := backup.Prune(root, 1); deleted != nil || err != nil {
			t.Errorf("second Prune = %v, %v; want nil, nil", deleted, err)
		}
	})

	t.Run("a backup whose recorded root is outside the backup root is kept and not reported", func(t *testing.T) {
		home := isolate(t)
		root := backupsRoot(home)
		outside := filepath.Join(home, "outside")
		writeFile(t, filepath.Join(outside, "keep"), "x", 0o644)
		stampedBackup(t, root, "new", backup.Manifest{CreatedAt: day(3)})
		stampedBackup(t, root, "stale-root", backup.Manifest{CreatedAt: day(2), RootDir: outside})
		stampedBackup(t, root, "no-root", backup.Manifest{CreatedAt: day(1), RootDir: " "})
		if err := os.WriteFile(filepath.Join(root, "no-root", backup.ManifestFilename), []byte(`{"id":"no-root","created_at":"2026-01-01T00:00:00Z"}`), 0o644); err != nil {
			t.Fatal(err)
		}
		deleted, err := backup.Prune(root, 1)
		if deleted != nil || err != nil {
			t.Errorf("Prune = %v, %v; want nil, nil (failed deletions are logged, not returned)", deleted, err)
		}
		for _, kept := range []string{filepath.Join(outside, "keep"), filepath.Join(root, "stale-root"), filepath.Join(root, "no-root")} {
			if !exists(kept) {
				t.Errorf("%s was removed", kept)
			}
		}
	})

	t.Run("pruning a directory other than the configured backup root deletes nothing", func(t *testing.T) {
		home := isolate(t)
		other := filepath.Join(home, "other-backups")
		stampedBackup(t, other, "new", backup.Manifest{CreatedAt: day(2)})
		stampedBackup(t, other, "old", backup.Manifest{CreatedAt: day(1)})
		if deleted, err := backup.Prune(other, 1); deleted != nil || err != nil || !exists(filepath.Join(other, "old")) {
			t.Errorf("Prune = %v, %v, old kept = %t; want nil, nil, true", deleted, err, exists(filepath.Join(other, "old")))
		}
	})
}

func TestContractRestore(t *testing.T) {
	regular := backup.PathKindRegularFile

	// plainBackup stores content as a legacy plain snapshot file under the
	// backup root and returns its absolute path.
	plainBackup := func(t *testing.T, home, name, content string) string {
		t.Helper()
		path := filepath.Join(backupsRoot(home), "plain", "files", name)
		writeFile(t, path, content, 0o644)
		return path
	}

	t.Run("roots", func(t *testing.T) {
		home := isolate(t)
		workspace := filepath.Join(filepath.Dir(home), "workspace")
		snap := plainBackup(t, home, "f", "restored")
		inHome := filepath.Join(home, "f.txt")
		inWorkspace := filepath.Join(workspace, "f.txt")
		entryFor := func(path string) backup.Manifest {
			return backup.Manifest{Entries: []backup.ManifestEntry{{OriginalPath: path, SnapshotPath: snap, Existed: true, Mode: 0o644}}}
		}

		// Explicit roots replace the home default; they do not add to it.
		err := backup.RestoreService{Roots: []string{workspace}}.Restore(entryFor(inHome))
		wantErr(t, err, fmt.Sprintf("manifest entry has invalid OriginalPath %q: must be an absolute path under an allowed root (%s)", inHome, workspace))
		if err := (backup.RestoreService{Roots: []string{workspace, home}}).Restore(entryFor(inHome)); err != nil {
			t.Fatal(err)
		}
		if err := (backup.RestoreService{Roots: []string{workspace}}).Restore(entryFor(inWorkspace)); err != nil || readFile(t, inWorkspace) != "restored" {
			t.Fatalf("restore into a workspace root = %v", err)
		}
		err = backup.RestoreService{Roots: []string{"", ".", "relative"}}.Restore(entryFor(inHome))
		wantErr(t, err, fmt.Sprintf("manifest entry has invalid OriginalPath %q: must be an absolute path under an allowed root (, ., relative)", inHome))

		// A root itself, a relative path and a sibling with the same prefix are refused.
		for _, bad := range []string{home, "relative/f.txt", home + "-sibling/f.txt", filepath.Join(home, "..", "x")} {
			err := backup.RestoreService{}.Restore(entryFor(bad))
			wantErr(t, err, fmt.Sprintf("manifest entry has invalid OriginalPath %q: must be an absolute path under an allowed root (%s)", bad, home))
		}
		// The check also applies to entries that would only be preserved.
		outside := filepath.Join(filepath.Dir(home), "outside.txt")
		err = backup.RestoreService{}.Restore(backup.Manifest{Entries: []backup.ManifestEntry{{OriginalPath: outside}}})
		wantErrPrefix(t, err, fmt.Sprintf("manifest entry has invalid OriginalPath %q: ", outside))

		original := backup.UserHomeDirFn
		t.Cleanup(func() { backup.UserHomeDirFn = original })
		backup.UserHomeDirFn = func() (string, error) { return "", errors.New("no home") }
		wantErr(t, backup.RestoreService{}.Restore(backup.Manifest{}), "resolve restore roots: no home")
		wantErr(t, backup.RestoreService{}.Restore(backup.Manifest{Compressed: true}), "resolve restore roots: no home")
		if err := (backup.RestoreService{Roots: []string{home}}).Restore(backup.Manifest{}); err != nil {
			t.Errorf("explicit roots must not consult the home resolver: %v", err)
		}
	})

	t.Run("regular files: content, mode and parents", func(t *testing.T) {
		home := isolate(t)
		snap := plainBackup(t, home, "f", "restored")
		deep := filepath.Join(home, "new", "deep", "f.txt")
		sameBytes := filepath.Join(home, "same.txt")
		writeFile(t, sameBytes, "restored", 0o644)
		zeroMode := filepath.Join(home, "zero-mode.txt")
		unknownKind := filepath.Join(home, "unknown-kind.txt")
		m := backup.Manifest{Entries: []backup.ManifestEntry{
			{OriginalPath: deep, SnapshotPath: snap, Existed: true, Mode: 0o640, Kind: regular},
			{OriginalPath: sameBytes, SnapshotPath: snap, Existed: true, Mode: 0o600},
			{OriginalPath: zeroMode, SnapshotPath: snap, Existed: true},
			{OriginalPath: unknownKind, SnapshotPath: snap, Existed: true, Mode: uint32(fs.ModeDir | 0o755), Kind: "socket"},
		}}
		if err := (backup.RestoreService{}).Restore(m); err != nil {
			t.Fatal(err)
		}
		if readFile(t, deep) != "restored" || permOf(t, deep) != 0o640 || permOf(t, filepath.Dir(deep)) != 0o755 {
			t.Errorf("deep file = %q mode %o, parent mode %o", readFile(t, deep), permOf(t, deep), permOf(t, filepath.Dir(deep)))
		}
		if permOf(t, sameBytes) != 0o600 {
			t.Errorf("mode of a file whose bytes already matched = %o, want the recorded 0600", permOf(t, sameBytes))
		}
		if permOf(t, zeroMode) != 0o600 {
			t.Errorf("mode for a recorded mode of 0 = %o, want 0600", permOf(t, zeroMode))
		}
		if readFile(t, unknownKind) != "restored" || permOf(t, unknownKind) != 0o755 {
			t.Errorf("an entry with an unrecognised kind is restored as a regular file with the permission bits of its mode; got %q mode %o", readFile(t, unknownKind), permOf(t, unknownKind))
		}
	})

	t.Run("entries recorded as absent", func(t *testing.T) {
		home := isolate(t)
		file := filepath.Join(home, "created.txt")
		emptyDir := filepath.Join(home, "created-empty-dir")
		fullDir := filepath.Join(home, "created-full-dir")
		linkTarget := filepath.Join(home, "link-target.txt")
		link := filepath.Join(home, "created-link")
		writeFile(t, file, "x", 0o644)
		writeFile(t, linkTarget, "x", 0o644)
		writeFile(t, filepath.Join(fullDir, "inner"), "x", 0o644)
		if err := os.Mkdir(emptyDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(linkTarget, link); err != nil {
			t.Fatal(err)
		}
		keep := map[string]backup.PathKind{"keep-unknown": "", "keep-directory": backup.PathKindDirectory, "keep-symlink": backup.PathKindSymlinkDirectory, "keep-other": "socket"}
		var entries []backup.ManifestEntry
		for name, kind := range keep {
			writeFile(t, filepath.Join(home, name), "x", 0o644)
			entries = append(entries, backup.ManifestEntry{OriginalPath: filepath.Join(home, name), Kind: kind})
		}
		entries = append(entries,
			backup.ManifestEntry{OriginalPath: file, Kind: regular},
			backup.ManifestEntry{OriginalPath: emptyDir, Kind: regular},
			backup.ManifestEntry{OriginalPath: link, Kind: regular},
			backup.ManifestEntry{OriginalPath: filepath.Join(home, "never-created"), Kind: regular},
			backup.ManifestEntry{OriginalPath: filepath.Join(home, "no", "such", "parent"), Kind: regular},
		)
		if err := (backup.RestoreService{}).Restore(backup.Manifest{Entries: entries}); err != nil {
			t.Fatal(err)
		}
		for name := range keep {
			if !exists(filepath.Join(home, name)) {
				t.Errorf("%s was removed; only kind %q is removed", name, regular)
			}
		}
		if exists(file) || exists(emptyDir) || exists(link) || !exists(linkTarget) {
			t.Errorf("file removed = %t, empty directory removed = %t, symlink removed = %t, symlink target kept = %t; want all true",
				!exists(file), !exists(emptyDir), !exists(link), exists(linkTarget))
		}

		err := backup.RestoreService{}.Restore(backup.Manifest{Entries: []backup.ManifestEntry{{OriginalPath: fullDir, Kind: regular}}})
		wantErrPrefix(t, err, fmt.Sprintf("remove path %q: ", fullDir))
		if !exists(filepath.Join(fullDir, "inner")) {
			t.Error("a non-empty directory must be left alone")
		}
	})

	t.Run("directories", func(t *testing.T) {
		home := isolate(t)
		existing := filepath.Join(home, "existing")
		writeFile(t, filepath.Join(existing, "inner"), "x", 0o644)
		if err := os.Chmod(existing, 0o700); err != nil {
			t.Fatal(err)
		}
		missing := filepath.Join(home, "p1", "p2", "missing")
		asFile := filepath.Join(home, "now-a-file")
		writeFile(t, asFile, "x", 0o644)
		dirMode := uint32(fs.ModeDir | 0o750)
		if err := (backup.RestoreService{}).Restore(backup.Manifest{Entries: []backup.ManifestEntry{
			{OriginalPath: existing, Existed: true, Mode: uint32(fs.ModeDir | 0o755), Kind: backup.PathKindDirectory},
			{OriginalPath: missing, Existed: true, Mode: dirMode, Kind: backup.PathKindDirectory},
		}}); err != nil {
			t.Fatal(err)
		}
		if permOf(t, existing) != 0o700 || !exists(filepath.Join(existing, "inner")) {
			t.Errorf("an existing directory must be left untouched, mode = %o", permOf(t, existing))
		}
		// The recorded mode is used for the directory and for every parent
		// that had to be created with it.
		if permOf(t, missing) != 0o750 || permOf(t, filepath.Join(home, "p1")) != 0o750 {
			t.Errorf("recreated directory mode = %o, created parent mode = %o; want 0750 for both", permOf(t, missing), permOf(t, filepath.Join(home, "p1")))
		}
		err := backup.RestoreService{}.Restore(backup.Manifest{Entries: []backup.ManifestEntry{{OriginalPath: asFile, Existed: true, Mode: dirMode, Kind: backup.PathKindDirectory}}})
		wantErrPrefix(t, err, fmt.Sprintf("ensure pre-existing directory %q: ", asFile))
		if readFile(t, asFile) != "x" {
			t.Error("the file standing where a directory was recorded must be kept")
		}
	})

	t.Run("directory symlinks", func(t *testing.T) {
		home := isolate(t)
		if err := os.Mkdir(filepath.Join(home, "target"), 0o755); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(home, "sub", "link")
		entry := backup.ManifestEntry{OriginalPath: link, Existed: true, Mode: 0o755, Kind: backup.PathKindSymlinkDirectory, LinkTarget: "../target"}
		for _, compressed := range []bool{false, true} {
			m := backup.Manifest{Entries: []backup.ManifestEntry{entry}, Compressed: compressed, RootDir: filepath.Join(backupsRoot(home), "links")}
			if compressed {
				if err := backup.CreateArchive(filepath.Join(m.RootDir, backup.ArchiveFilename), nil); err != nil {
					t.Fatal(err)
				}
			}
			_ = os.Remove(link)
			if err := (backup.RestoreService{}).Restore(m); err != nil {
				t.Fatalf("compressed=%t: %v", compressed, err)
			}
			if target, err := os.Readlink(link); err != nil || target != "../target" {
				t.Errorf("compressed=%t: recreated link = %q, %v", compressed, target, err)
			}
			// Present with the recorded target: accepted without change.
			if err := (backup.RestoreService{}).Restore(m); err != nil {
				t.Errorf("compressed=%t: restore over the same link = %v", compressed, err)
			}

			for target, reason := range map[string]string{
				"":                "empty target",
				"/abs/target":     "absolute targets are not allowed",
				"../../../escape": fmt.Sprintf("target %q resolved to %q is outside allowed roots", "../../../escape", filepath.Join(filepath.Dir(filepath.Dir(home)), "escape")),
			} {
				_ = os.Remove(link)
				bad := entry
				bad.LinkTarget = target
				m.Entries = []backup.ManifestEntry{bad}
				err := backup.RestoreService{}.Restore(m)
				wantErr(t, err, fmt.Sprintf("manifest entry %q has unsafe LinkTarget %q: %s", link, target, reason))
				if exists(link) {
					t.Errorf("compressed=%t: a link with target %q was created", compressed, target)
				}
			}
			m.Entries = []backup.ManifestEntry{entry}

			// A dangling target inside the roots is accepted.
			_ = os.Remove(link)
			dangling := entry
			dangling.LinkTarget = "not-there-yet"
			m.Entries = []backup.ManifestEntry{dangling}
			if err := (backup.RestoreService{}).Restore(m); err != nil {
				t.Errorf("compressed=%t: dangling in-root target = %v", compressed, err)
			}
		}
	})

	t.Run("plain snapshots must live under the backup root", func(t *testing.T) {
		home := isolate(t)
		outside := filepath.Join(home, "not-a-backup.txt")
		writeFile(t, outside, "secret", 0o644)
		dest := filepath.Join(home, "dest.txt")
		for _, snap := range []string{outside, "", "relative/snap", backupsRoot(home)} {
			err := backup.RestoreService{}.Restore(backup.Manifest{Entries: []backup.ManifestEntry{{OriginalPath: dest, SnapshotPath: snap, Existed: true, Mode: 0o644}}})
			wantErr(t, err, fmt.Sprintf("manifest entry has invalid SnapshotPath %q: must be under the backup root directory", snap))
		}
		gone := filepath.Join(backupsRoot(home), "plain", "files", "gone")
		err := backup.RestoreService{}.Restore(backup.Manifest{Entries: []backup.ManifestEntry{{OriginalPath: dest, SnapshotPath: gone, Existed: true, Mode: 0o644}}})
		wantErrPrefix(t, err, fmt.Sprintf("read snapshot file %q: ", gone))
		if exists(dest) {
			t.Error("a refused restore wrote the destination")
		}
	})

	t.Run("compressed snapshots", func(t *testing.T) {
		home := isolate(t)
		src := filepath.Join(home, "src.txt")
		writeFile(t, src, "from archive", 0o644)
		root := filepath.Join(backupsRoot(home), "c1")
		archive := filepath.Join(root, backup.ArchiveFilename)
		if err := backup.CreateArchive(archive, []backup.ArchiveEntry{{RelPath: "files/a.txt", SourcePath: src, Mode: 0o644}}); err != nil {
			t.Fatal(err)
		}
		dest := filepath.Join(home, "dest.txt")
		restore := func(entries ...backup.ManifestEntry) error {
			return backup.RestoreService{}.Restore(backup.Manifest{RootDir: root, Compressed: true, Entries: entries})
		}

		// The archive location comes from RootDir and is not checked against the backup root.
		if err := restore(backup.ManifestEntry{OriginalPath: dest, SnapshotPath: "files/a.txt", Existed: true, Mode: 0o600}); err != nil {
			t.Fatal(err)
		}
		if readFile(t, dest) != "from archive" || permOf(t, dest) != 0o600 {
			t.Errorf("dest = %q mode %o", readFile(t, dest), permOf(t, dest))
		}

		abs := filepath.Join(home, "abs-snapshot")
		wantErr(t, restore(backup.ManifestEntry{OriginalPath: dest, SnapshotPath: abs, Existed: true}),
			fmt.Sprintf("manifest entry %q has absolute SnapshotPath %q, expected relative", dest, abs))
		wantErrPrefix(t, restore(backup.ManifestEntry{OriginalPath: dest, SnapshotPath: "files/not-in-archive", Existed: true}), `read snapshot file "`)

		// A compressed manifest needs its archive even when no entry reads it,
		// and the archive is opened before any entry is looked at.
		missingRoot := filepath.Join(backupsRoot(home), "no-archive")
		created := filepath.Join(home, "created.txt")
		writeFile(t, created, "x", 0o644)
		err := backup.RestoreService{}.Restore(backup.Manifest{RootDir: missingRoot, Compressed: true, Entries: []backup.ManifestEntry{{OriginalPath: created, Kind: regular}}})
		wantErrPrefix(t, err, fmt.Sprintf("extract archive %q: open archive %q: ", filepath.Join(missingRoot, backup.ArchiveFilename), filepath.Join(missingRoot, backup.ArchiveFilename)))
		if !exists(created) {
			t.Error("an entry was applied although the archive could not be opened")
		}
		leftovers, _ := os.ReadDir(os.Getenv("TMPDIR"))
		if len(leftovers) != 0 {
			t.Errorf("temp entries left behind after failed and successful restores: %v", leftovers)
		}
	})

	t.Run("entries apply in order and the first failure stops the restore without undoing", func(t *testing.T) {
		home := isolate(t)
		snap := plainBackup(t, home, "f", "restored")
		first := filepath.Join(home, "first.txt")
		created := filepath.Join(home, "created.txt")
		last := filepath.Join(home, "last.txt")
		writeFile(t, first, "changed", 0o644)
		writeFile(t, created, "x", 0o644)
		writeFile(t, last, "changed", 0o644)
		bad := filepath.Join(filepath.Dir(home), "outside.txt")
		err := backup.RestoreService{}.Restore(backup.Manifest{Entries: []backup.ManifestEntry{
			{OriginalPath: first, SnapshotPath: snap, Existed: true, Mode: 0o644},
			{OriginalPath: created, Kind: regular},
			{OriginalPath: bad, SnapshotPath: snap, Existed: true, Mode: 0o644},
			{OriginalPath: last, SnapshotPath: snap, Existed: true, Mode: 0o644},
		}})
		wantErrPrefix(t, err, fmt.Sprintf("manifest entry has invalid OriginalPath %q: ", bad))
		if readFile(t, first) != "restored" || exists(created) || readFile(t, last) != "changed" || exists(bad) {
			t.Errorf("first = %q, created exists = %t, last = %q; want the first two applied and the last untouched", readFile(t, first), exists(created), readFile(t, last))
		}
	})

	t.Run("a destination that is a symlink is refused", func(t *testing.T) {
		home := isolate(t)
		snap := plainBackup(t, home, "f", "restored")
		target := filepath.Join(home, "target.txt")
		writeFile(t, target, "user data", 0o644)
		link := filepath.Join(home, "link.txt")
		if err := os.Symlink("target.txt", link); err != nil {
			t.Fatal(err)
		}
		err := backup.RestoreService{}.Restore(backup.Manifest{Entries: []backup.ManifestEntry{{OriginalPath: link, SnapshotPath: snap, Existed: true, Mode: 0o644}}})
		wantErr(t, err, fmt.Sprintf("restore path %q: read existing file %q: refusing to read symlink %q", link, link, link))
		if readFile(t, target) != "user data" {
			t.Error("the symlink target was overwritten")
		}
	})

	t.Run("the manifest and the backup are never modified by a restore", func(t *testing.T) {
		home := isolate(t)
		file := filepath.Join(home, "f.txt")
		writeFile(t, file, "original", 0o644)
		dir := filepath.Join(backupsRoot(home), "keep")
		m, err := backup.NewSnapshotter().Create(dir, []string{file})
		if err != nil {
			t.Fatal(err)
		}
		before := readFile(t, filepath.Join(dir, backup.ManifestFilename)) + readFile(t, filepath.Join(dir, backup.ArchiveFilename))
		writeFile(t, file, "changed", 0o644)
		if err := (backup.RestoreService{}).Restore(m); err != nil {
			t.Fatal(err)
		}
		after := readFile(t, filepath.Join(dir, backup.ManifestFilename)) + readFile(t, filepath.Join(dir, backup.ArchiveFilename))
		if before != after || readFile(t, file) != "original" {
			t.Error("restore changed the backup or did not restore the file")
		}
	})
}

// jsonEscape returns the six-character JSON escape for a code point given as
// four hex digits, built at run time so the source holds no escape sequence.
func jsonEscape(hex4 string) string {
	return string([]byte{'\\', 'u'}) + hex4
}
