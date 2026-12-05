package backup_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/backup"
)

// The compatibility corpus lives in testdata/compat:
//
//	manifests/  standalone manifest.json documents of every era
//	backups/    whole backup directories (manifest plus stored files); the
//	            token __HOME__ in a manifest stands for the home directory
//	            and is replaced when the fixture is copied into a temp home
//
// TestCompatGolden renders into testdata/compat.golden what the public API
// reads from each fixture, the bytes it writes back, the result of restoring
// each fixture backup, and one full create, list, prune and restore round
// trip over a tree built in a temp home.
//
// -update-backup-golden rewrites the golden from the implementation under
// test. -update-backup-compat-fixtures rewrites the fixtures that the
// snapshot code produces (names starting with current_, and the archive of
// legacy_compressed_no_kind). Both flags record whatever code is compiled
// in, so a rewrite of the package must pass with the committed files
// untouched.
var (
	updateBackupGolden   = flag.Bool("update-backup-golden", false, "rewrite internal/backup/testdata/compat.golden")
	updateBackupFixtures = flag.Bool("update-backup-compat-fixtures", false, "rewrite the generated fixtures under internal/backup/testdata/compat")
)

const (
	compatDir    = "testdata/compat"
	homeToken    = "__HOME__"
	fixtureFiles = "files/fixture-home"
)

// isolate points HOME and TMPDIR at fresh temp directories, clears LSH_HOME
// and fixes the umask, so nothing here can reach the real home directory and
// created modes are the same on every machine. The package resolves its
// default roots from HOME through os.UserHomeDir.
func isolate(t *testing.T) string {
	t.Helper()
	base := t.TempDir()
	// macOS temp directories sit behind a symlink; use the resolved spelling
	// so rendered paths can be replaced by one token.
	if resolved, err := filepath.EvalSymlinks(base); err == nil {
		base = resolved
	}
	home := filepath.Join(base, "home")
	tmp := filepath.Join(base, "tmp")
	for _, dir := range []string{home, tmp} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("TMPDIR", tmp)
	t.Setenv("LSH_HOME", "")
	old := syscall.Umask(0o022)
	t.Cleanup(func() { syscall.Umask(old) })

	if got, err := backup.BackupRootFn(); err != nil || got != filepath.Join(home, ".lsh", "backups") {
		t.Fatalf("BackupRootFn() = %q, %v; want the backups folder under the isolated HOME", got, err)
	}
	if got, err := backup.UserHomeDirFn(); err != nil || got != home {
		t.Fatalf("UserHomeDirFn() = %q, %v; want the isolated HOME", got, err)
	}
	return home
}

func backupsRoot(home string) string { return filepath.Join(home, ".lsh", "backups") }

func writeFile(t *testing.T, path, content string, mode fs.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func fixtureNames(t *testing.T, kind string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(compatDir, kind))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	if len(names) == 0 {
		t.Fatalf("no %s fixtures", kind)
	}
	return names
}

func indentBytes(data []byte) string {
	if len(data) == 0 {
		return "    <empty>\n"
	}
	var b strings.Builder
	for _, line := range strings.SplitAfter(string(data), "\n") {
		if line == "" {
			continue
		}
		b.WriteString("    |" + strings.TrimSuffix(line, "\n"))
		if strings.HasSuffix(line, "\n") {
			b.WriteString("\n")
		} else {
			b.WriteString("<no newline>\n")
		}
	}
	return b.String()
}

// renderError keeps package-owned text and reduces standard-library decode
// errors to their kind.
func renderError(err error, home string) string {
	if err == nil {
		return "nil"
	}
	var syntaxErr *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	var timeErr *time.ParseError
	prefix := ""
	if msg := err.Error(); strings.HasPrefix(msg, "unmarshal manifest ") {
		prefix = "unmarshal manifest <path>: "
	}
	switch {
	case errors.As(err, &syntaxErr):
		return prefix + "json syntax error"
	case errors.As(err, &typeErr):
		return prefix + fmt.Sprintf("json type error: field=%q value=%s", typeErr.Field, typeErr.Value)
	case errors.As(err, &timeErr):
		return prefix + "time parse error"
	}
	return normalize(err.Error(), home)
}

func normalize(s, home string) string {
	if home == "" {
		return s
	}
	s = strings.ReplaceAll(s, strings.TrimPrefix(home, "/"), "<HOME-REL>")
	return strings.ReplaceAll(s, "/<HOME-REL>", "<HOME>")
}

func renderManifest(b *strings.Builder, m backup.Manifest, home string) {
	fmt.Fprintf(b, "  ID: %q\n", m.ID)
	fmt.Fprintf(b, "  CreatedAt: %s\n", m.CreatedAt.Format(time.RFC3339Nano))
	fmt.Fprintf(b, "  RootDir: %q\n", normalize(m.RootDir, home))
	fmt.Fprintf(b, "  Source: %q (label %q)\n", string(m.Source), m.Source.Label())
	fmt.Fprintf(b, "  Description: %q\n", m.Description)
	fmt.Fprintf(b, "  FileCount: %d\n", m.FileCount)
	fmt.Fprintf(b, "  CreatedByVersion: %q\n", m.CreatedByVersion)
	fmt.Fprintf(b, "  Pinned: %t\n", m.Pinned)
	fmt.Fprintf(b, "  Compressed: %t\n", m.Compressed)
	fmt.Fprintf(b, "  Checksum: %q\n", m.Checksum)
	label := strings.Replace(m.DisplayLabel(), m.CreatedAt.Local().Format("2006-01-02 15:04"), "<local created_at>", 1)
	fmt.Fprintf(b, "  DisplayLabel(): %q\n", label)
	if m.Entries == nil {
		b.WriteString("  Entries: nil\n")
		return
	}
	fmt.Fprintf(b, "  Entries: %d\n", len(m.Entries))
	for i, e := range m.Entries {
		fmt.Fprintf(b, "    [%d] original=%q snapshot=%q existed=%t mode=%#o kind=%q link_target=%q\n",
			i, normalize(e.OriginalPath, home), normalize(e.SnapshotPath, home), e.Existed, e.Mode, string(e.Kind), e.LinkTarget)
	}
}

// renderTree lists everything under root except the .lsh folder, without
// following symlinks.
func renderTree(t *testing.T, b *strings.Builder, root string) {
	t.Helper()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		if rel == "." {
			return nil
		}
		if rel == ".lsh" {
			return filepath.SkipDir
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		switch {
		case info.Mode()&fs.ModeSymlink != 0:
			target, _ := os.Readlink(path)
			fmt.Fprintf(b, "    %s -> %s (symlink)\n", rel, target)
		case info.IsDir():
			fmt.Fprintf(b, "    %s/ (dir %#o)\n", rel, info.Mode().Perm())
		default:
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			fmt.Fprintf(b, "    %s (file %#o) %q\n", rel, info.Mode().Perm(), string(data))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func renderArchive(t *testing.T, b *strings.Builder, archivePath, home string) {
	t.Helper()
	f, err := os.Open(archivePath)
	if err != nil {
		fmt.Fprintf(b, "  archive: %s\n", renderError(err, home))
		return
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintf(b, "  archive %s: gzip header name=%q comment=%q modtime-zero=%t\n", filepath.Base(archivePath), gz.Name, gz.Comment, gz.ModTime.IsZero())
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(b, "    %s type=%q mode=%#o size=%d uid=%d gid=%d uname=%q modtime-zero=%t sha256=%x\n",
			normalize(hdr.Name, home), string(hdr.Typeflag), hdr.Mode, hdr.Size, hdr.Uid, hdr.Gid, hdr.Uname,
			hdr.ModTime.IsZero() || hdr.ModTime.Unix() == 0, sha256.Sum256(data))
	}
}

func renderManifestFixtures(t *testing.T, b *strings.Builder) {
	for _, name := range fixtureNames(t, "manifests") {
		fmt.Fprintf(b, "== manifests/%s\n", name)
		got, err := backup.ReadManifest(filepath.Join(compatDir, "manifests", name))
		if err != nil {
			fmt.Fprintf(b, "ReadManifest: error: %s\n\n", strings.Replace(renderError(err, ""), filepath.Join(compatDir, "manifests", name), "<path>", 1))
			continue
		}
		b.WriteString("ReadManifest:\n")
		renderManifest(b, got, "")
		out := filepath.Join(t.TempDir(), "out", "manifest.json")
		if err := backup.WriteManifest(out, got); err != nil {
			t.Fatalf("%s: WriteManifest: %v", name, err)
		}
		written, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		b.WriteString("WriteManifest:\n")
		b.WriteString(indentBytes(written))
		b.WriteString("\n")
	}
}

// materializeBackup copies one backups/ fixture into the temp home's backup
// root, replacing the home token in its manifest.
func materializeBackup(t *testing.T, name, home string) string {
	t.Helper()
	src := filepath.Join(compatDir, "backups", name)
	dest := filepath.Join(backupsRoot(home), name)
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		target := filepath.Join(dest, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if rel == backup.ManifestFilename {
			data = bytes.ReplaceAll(data, []byte(homeToken), []byte(home))
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dest
}

// simulateInstall puts the home into the state a later install would leave:
// every regular file the backup recorded is overwritten, and every path it
// recorded as absent is created.
func simulateInstall(t *testing.T, m backup.Manifest) {
	t.Helper()
	for _, e := range m.Entries {
		switch {
		case e.Existed && (e.Kind == backup.PathKindRegularFile || e.Kind == backup.PathKindUnknown):
			writeFile(t, e.OriginalPath, "MODIFIED AFTER BACKUP\n", 0o644)
		case !e.Existed:
			// A path below a regular file cannot be created; leave it absent.
			if err := os.MkdirAll(filepath.Dir(e.OriginalPath), 0o755); err != nil {
				continue
			}
			writeFile(t, e.OriginalPath, "CREATED AFTER BACKUP\n", 0o644)
		}
	}
}

func renderBackupFixtures(t *testing.T, b *strings.Builder) {
	for _, name := range fixtureNames(t, "backups") {
		home := isolate(t)
		dir := materializeBackup(t, name, home)
		fmt.Fprintf(b, "== backups/%s\n", name)
		m, err := backup.ReadManifest(filepath.Join(dir, backup.ManifestFilename))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		b.WriteString("ReadManifest:\n")
		renderManifest(b, m, home)
		if _, err := os.Stat(filepath.Join(dir, backup.ArchiveFilename)); err == nil {
			renderArchive(t, b, filepath.Join(dir, backup.ArchiveFilename), home)
		}
		simulateInstall(t, m)
		b.WriteString("Home before restore:\n")
		renderTree(t, b, home)
		fmt.Fprintf(b, "Restore: %s\n", renderError(backup.RestoreService{}.Restore(m), home))
		b.WriteString("Home after restore:\n")
		renderTree(t, b, home)
		leftovers, err := os.ReadDir(os.Getenv("TMPDIR"))
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(b, "Temp entries left behind: %d\n\n", len(leftovers))
	}
}

// buildSourceTree creates the tree the round trip snapshots and returns the
// paths handed to the snapshotter, in order.
func buildSourceTree(t *testing.T, home string) []string {
	t.Helper()
	claude := filepath.Join(home, ".claude")
	writeFile(t, filepath.Join(claude, "CLAUDE.md"), "# instructions\n", 0o644)
	writeFile(t, filepath.Join(claude, "settings.json"), "{\"private\":true}\n", 0o600)
	writeFile(t, filepath.Join(claude, "hooks", "run.sh"), "#!/bin/sh\necho hi\n", 0o755)
	writeFile(t, filepath.Join(claude, "empty.txt"), "", 0o644)
	writeFile(t, filepath.Join(claude, "rules", "lsh-odd.md"), "rule\n", 0o644)
	if err := os.Mkdir(filepath.Join(claude, "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(claude, "skills", "empty-dir"), 0o700); err != nil {
		t.Fatal(err)
	}
	for link, target := range map[string]string{
		"link-to-dir":  "skills",
		"link-to-file": "CLAUDE.md",
		"dangling":     "missing-target",
	} {
		if err := os.Symlink(target, filepath.Join(claude, link)); err != nil {
			t.Fatal(err)
		}
	}
	return []string{
		filepath.Join(claude, "CLAUDE.md"),
		filepath.Join(claude, "settings.json"),
		filepath.Join(claude, "hooks", "run.sh"),
		filepath.Join(claude, "empty.txt"),
		filepath.Join(claude, "rules"),
		filepath.Join(claude, "skills", "empty-dir"),
		filepath.Join(claude, "link-to-dir"),
		filepath.Join(claude, "dangling"),
		filepath.Join(claude, "new-file.json"),
		filepath.Join(claude, "new-dir", "nested.json"),
		filepath.Join(claude, "CLAUDE.md", "below-a-file"),
		filepath.Join(claude, "link-to-file"),
	}
}

func regularSources(m backup.Manifest) []string {
	var paths []string
	for _, e := range m.Entries {
		if e.Existed && e.SnapshotPath != "" {
			paths = append(paths, e.OriginalPath)
		}
	}
	return paths
}

func listBackupRoot(t *testing.T, b *strings.Builder, home string) {
	t.Helper()
	entries, err := os.ReadDir(backupsRoot(home))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		m, err := backup.ReadManifest(filepath.Join(backupsRoot(home), e.Name(), backup.ManifestFilename))
		if err != nil {
			fmt.Fprintf(b, "    %s: no readable manifest\n", e.Name())
			continue
		}
		var files []string
		inner, _ := os.ReadDir(filepath.Join(backupsRoot(home), e.Name()))
		for _, f := range inner {
			files = append(files, f.Name())
		}
		fmt.Fprintf(b, "    %s: id=%q created_at=%s pinned=%t description=%q files=%v\n",
			e.Name(), m.ID, m.CreatedAt.Format(time.RFC3339), m.Pinned, m.Description, files)
	}
}

func renderRoundTrip(t *testing.T, b *strings.Builder) {
	home := isolate(t)
	paths := buildSourceTree(t, home)
	b.WriteString("== round trip\nSource tree:\n")
	renderTree(t, b, home)

	// Create.
	before := time.Now().UTC().Add(-time.Second)
	firstDir := filepath.Join(backupsRoot(home), "20260101000000.000000001")
	first, err := backup.NewSnapshotter().Create(firstDir, paths)
	if err != nil {
		t.Fatal(err)
	}
	if first.CreatedAt.Location() != time.UTC || first.CreatedAt.Before(before) || first.CreatedAt.After(time.Now().UTC().Add(time.Second)) {
		t.Fatalf("CreatedAt = %v, want the current UTC time", first.CreatedAt)
	}
	onDisk, err := backup.ReadManifest(filepath.Join(firstDir, backup.ManifestFilename))
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintf(b, "Create: manifest on disk equals the returned manifest: %t\n", manifestsEqual(first, onDisk))
	want, err := backup.ComputeChecksum(regularSources(first))
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintf(b, "Create: checksum equals ComputeChecksum over the archived source paths: %t\n", first.Checksum == want && want != "")
	first.CreatedAt = time.Date(2026, 1, 1, 0, 0, 0, 1, time.UTC)
	first.Checksum = "<checksum>"
	b.WriteString("Create: returned manifest (created_at and checksum replaced):\n")
	renderManifest(b, first, home)
	renderArchive(t, b, filepath.Join(firstDir, backup.ArchiveFilename), home)
	raw, err := os.ReadFile(filepath.Join(firstDir, backup.ManifestFilename))
	if err != nil {
		t.Fatal(err)
	}
	b.WriteString("Create: manifest.json bytes (home, created_at and checksum replaced):\n")
	b.WriteString(indentBytes([]byte(scrubManifestBytes(string(raw), home, onDisk))))
	for _, name := range []string{backup.ManifestFilename, backup.ArchiveFilename} {
		info, err := os.Stat(filepath.Join(firstDir, name))
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(b, "Create: %s mode %#o\n", name, info.Mode().Perm())
	}

	// Give every backup a fixed creation time through the public writer, the
	// way callers stamp source and description after Create.
	stamp := func(m backup.Manifest, at time.Time, source backup.BackupSource) backup.Manifest {
		m.CreatedAt = at
		m.Source = source
		m.Checksum = onDisk.Checksum
		if err := backup.WriteManifest(filepath.Join(m.RootDir, backup.ManifestFilename), m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	first = stamp(first, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), backup.BackupSourceInstall)
	var all []backup.Manifest
	all = append(all, first)
	for i, id := range []string{"20260102000000.000000000", "20260103000000.000000000", "20260104000000.000000000"} {
		m, err := backup.NewSnapshotter().Create(filepath.Join(backupsRoot(home), id), paths)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, stamp(m, time.Date(2026, 1, 2+i, 0, 0, 0, 0, time.UTC), backup.BackupSourceSync))
	}
	// Things in the backup root that are not backups.
	writeFile(t, filepath.Join(backupsRoot(home), "stray-file.txt"), "x", 0o644)
	writeFile(t, filepath.Join(backupsRoot(home), "no-manifest", "note.txt"), "x", 0o644)
	writeFile(t, filepath.Join(backupsRoot(home), "broken-manifest", backup.ManifestFilename), "{", 0o644)

	// List.
	b.WriteString("Backup root after four snapshots:\n")
	listBackupRoot(t, b, home)
	dup, found, err := backup.DuplicateManifest(backupsRoot(home), onDisk.Checksum)
	fmt.Fprintf(b, "DuplicateManifest(same checksum): id=%q found=%t err=%v\n", dup.ID, found, err)
	dup, found, err = backup.DuplicateManifest(backupsRoot(home), "different")
	fmt.Fprintf(b, "DuplicateManifest(other checksum): id=%q found=%t err=%v\n", dup.ID, found, err)

	// Pin the oldest, describe the second, prune to two unpinned.
	fmt.Fprintf(b, "TogglePin(oldest): %v\n", backup.TogglePin(all[0]))
	fmt.Fprintf(b, "RenameBackup(second): %v\n", backup.RenameBackup(all[1], "before the big change"))
	deleted, err := backup.Prune(backupsRoot(home), 2)
	fmt.Fprintf(b, "Prune(keep 2): deleted=%q err=%v\n", deleted, err)
	b.WriteString("Backup root after prune:\n")
	listBackupRoot(t, b, home)
	deleted, err = backup.Prune(backupsRoot(home), 2)
	fmt.Fprintf(b, "Prune(keep 2) again: deleted=%q err=%v\n", deleted, err)

	// Change the tree the way an install would, then restore the pinned backup.
	claude := filepath.Join(home, ".claude")
	writeFile(t, filepath.Join(claude, "CLAUDE.md"), "# changed\n", 0o600)
	if err := os.Chmod(filepath.Join(claude, "settings.json"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{"hooks", "empty.txt", "rules", "skills", "link-to-dir", "dangling"} {
		if err := os.RemoveAll(filepath.Join(claude, gone)); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(claude, "new-file.json"), "{}\n", 0o644)
	writeFile(t, filepath.Join(claude, "new-dir", "nested.json"), "{}\n", 0o644)
	writeFile(t, filepath.Join(claude, "unrelated.txt"), "not in the backup\n", 0o644)
	b.WriteString("Home after simulated install:\n")
	renderTree(t, b, home)

	pinned, err := backup.ReadManifest(filepath.Join(firstDir, backup.ManifestFilename))
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintf(b, "Restore(pinned) with the file symlink still in place: %s\n", renderError(backup.RestoreService{}.Restore(pinned), home))
	b.WriteString("Home after the failed restore (entries before the failing one were applied):\n")
	renderTree(t, b, home)
	if err := os.Remove(filepath.Join(claude, "link-to-file")); err != nil {
		t.Fatal(err)
	}
	fmt.Fprintf(b, "Restore(pinned) after removing the file symlink: %s\n", renderError(backup.RestoreService{}.Restore(pinned), home))
	b.WriteString("Home after restore:\n")
	renderTree(t, b, home)
	fmt.Fprintf(b, "Restore(pinned) a second time: %s\n", renderError(backup.RestoreService{}.Restore(pinned), home))
	leftovers, err := os.ReadDir(os.Getenv("TMPDIR"))
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintf(b, "Temp entries left behind: %d\n", len(leftovers))
	fmt.Fprintf(b, "DeleteBackup(pinned): %v\n", backup.DeleteBackup(pinned))
	b.WriteString("Backup root after delete:\n")
	listBackupRoot(t, b, home)
}

func manifestsEqual(a, b backup.Manifest) bool {
	left, _ := json.Marshal(a)
	right, _ := json.Marshal(b)
	return bytes.Equal(left, right) && a.CreatedAt.Equal(b.CreatedAt)
}

func scrubManifestBytes(raw, home string, m backup.Manifest) string {
	created, _ := json.Marshal(m.CreatedAt)
	raw = strings.Replace(raw, string(created), `"<created_at>"`, 1)
	raw = strings.Replace(raw, m.Checksum, "<checksum>", 1)
	return normalize(raw, home)
}

func TestCompatGolden(t *testing.T) {
	var b strings.Builder
	b.WriteString("# Generated by `go test ./internal/backup -run TestCompatGolden -update-backup-golden`.\n")
	b.WriteString("# <HOME> is the temp home directory; <HOME-REL> is the same path without its leading slash.\n\n")
	renderManifestFixtures(t, &b)
	renderBackupFixtures(t, &b)
	renderRoundTrip(t, &b)

	goldenPath := compatDir + ".golden"
	if *updateBackupGolden {
		if err := os.WriteFile(goldenPath, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := b.String(); got != string(want) {
		gotLines, wantLines := strings.Split(got, "\n"), strings.Split(string(want), "\n")
		where := fmt.Sprintf("line count: got %d, want %d", len(gotLines), len(wantLines))
		for i := 0; i < len(gotLines) && i < len(wantLines); i++ {
			if gotLines[i] != wantLines[i] {
				where = fmt.Sprintf("line %d:\n got %q\nwant %q", i+1, gotLines[i], wantLines[i])
				break
			}
		}
		t.Fatalf("compatibility rendering differs from %s at %s\n--- got ---\n%s", goldenPath, where, got)
	}
}

// TestCompatGenerateFixtures rewrites the snapshot-produced fixtures. It only
// runs with -update-backup-compat-fixtures.
func TestCompatGenerateFixtures(t *testing.T) {
	if !*updateBackupFixtures {
		t.Skip("run with -update-backup-compat-fixtures to regenerate")
	}
	fixedTime := time.Date(2026, 8, 12, 9, 30, 0, 123456789, time.UTC)

	// tokenise rewrites a manifest produced in the temp home so it no longer
	// names that home: original paths use the home token and archive paths
	// use a fixed folder name.
	tokenise := func(m backup.Manifest, home, id string) backup.Manifest {
		m.CreatedAt = fixedTime
		m.RootDir = filepath.Join(homeToken, ".lsh", "backups", id)
		prefix := "files/" + strings.TrimPrefix(home, "/")
		for i := range m.Entries {
			m.Entries[i].OriginalPath = strings.Replace(m.Entries[i].OriginalPath, home, homeToken, 1)
			m.Entries[i].SnapshotPath = strings.Replace(m.Entries[i].SnapshotPath, prefix, fixtureFiles, 1)
		}
		return m
	}
	// rebuildArchive re-creates the archive with the fixed folder name.
	rebuildArchive := func(src, dest, home string) {
		scratch := t.TempDir()
		extracted, err := backup.ExtractArchive(src, scratch)
		if err != nil {
			t.Fatal(err)
		}
		prefix := "files/" + strings.TrimPrefix(home, "/")
		for i := range extracted {
			extracted[i].RelPath = strings.Replace(extracted[i].RelPath, prefix, fixtureFiles, 1)
		}
		if err := backup.CreateArchive(dest, extracted); err != nil {
			t.Fatal(err)
		}
	}
	forManifestsDir := func(m backup.Manifest) backup.Manifest {
		m.RootDir = strings.Replace(m.RootDir, homeToken, "/Users/fixture", 1)
		m.Entries = append([]backup.ManifestEntry(nil), m.Entries...)
		for i := range m.Entries {
			m.Entries[i].OriginalPath = strings.Replace(m.Entries[i].OriginalPath, homeToken, "/Users/fixture", 1)
		}
		return m
	}

	// current_compressed: the full tree, stamped the way the installer does.
	home := isolate(t)
	paths := buildSourceTree(t, home)
	id := "current_compressed"
	created, err := backup.NewSnapshotter().Create(filepath.Join(backupsRoot(home), id), paths)
	if err != nil {
		t.Fatal(err)
	}
	m := tokenise(created, home, id)
	m.Source = backup.BackupSourceSync
	m.Description = "pre-sync snapshot"
	m.CreatedByVersion = "5.1.0"
	dest := filepath.Join(compatDir, "backups", id)
	if err := os.RemoveAll(dest); err != nil {
		t.Fatal(err)
	}
	if err := backup.WriteManifest(filepath.Join(dest, backup.ManifestFilename), m); err != nil {
		t.Fatal(err)
	}
	rebuildArchive(filepath.Join(created.RootDir, backup.ArchiveFilename), filepath.Join(dest, backup.ArchiveFilename), home)
	if err := backup.WriteManifest(filepath.Join(compatDir, "manifests", "current_compressed.json"), forManifestsDir(m)); err != nil {
		t.Fatal(err)
	}
	pinned := forManifestsDir(m)
	pinned.Pinned = true
	pinned.Source = backup.BackupSourceUpgrade
	pinned.Description = "pre-upgrade snapshot"
	if err := backup.WriteManifest(filepath.Join(compatDir, "manifests", "current_pinned_upgrade.json"), pinned); err != nil {
		t.Fatal(err)
	}

	// current_no_files: nothing to archive, so no archive is written.
	home = isolate(t)
	claude := filepath.Join(home, ".claude")
	if err := os.MkdirAll(filepath.Join(claude, "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("skills", filepath.Join(claude, "link-to-dir")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing-target", filepath.Join(claude, "dangling")); err != nil {
		t.Fatal(err)
	}
	id = "current_no_files"
	created, err = backup.NewSnapshotter().Create(filepath.Join(backupsRoot(home), id), []string{
		filepath.Join(claude, "skills"),
		filepath.Join(claude, "link-to-dir"),
		filepath.Join(claude, "dangling"),
		filepath.Join(claude, "CLAUDE.md"),
	})
	if err != nil {
		t.Fatal(err)
	}
	m = tokenise(created, home, id)
	m.Source = backup.BackupSourceInstall
	m.Description = "pre-install snapshot"
	m.CreatedByVersion = "5.1.0"
	dest = filepath.Join(compatDir, "backups", id)
	if err := os.RemoveAll(dest); err != nil {
		t.Fatal(err)
	}
	if err := backup.WriteManifest(filepath.Join(dest, backup.ManifestFilename), m); err != nil {
		t.Fatal(err)
	}
	if err := backup.WriteManifest(filepath.Join(compatDir, "manifests", "current_no_files.json"), forManifestsDir(m)); err != nil {
		t.Fatal(err)
	}

	// current_empty: a snapshot of no paths at all.
	home = isolate(t)
	id = "current_empty"
	created, err = backup.NewSnapshotter().Create(filepath.Join(backupsRoot(home), id), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := backup.WriteManifest(filepath.Join(compatDir, "manifests", "current_empty.json"), forManifestsDir(tokenise(created, home, id))); err != nil {
		t.Fatal(err)
	}

	// legacy_compressed_no_kind keeps its hand-written manifest; only its
	// archive is produced here, from the two files that manifest names.
	home = isolate(t)
	writeFile(t, filepath.Join(home, "CLAUDE.md"), "# legacy instructions\n", 0o644)
	writeFile(t, filepath.Join(home, "settings.json"), "{\"legacy\":true}\n", 0o600)
	if err := backup.CreateArchive(filepath.Join(compatDir, "backups", "legacy_compressed_no_kind", backup.ArchiveFilename), []backup.ArchiveEntry{
		{RelPath: fixtureFiles + "/.claude/CLAUDE.md", SourcePath: filepath.Join(home, "CLAUDE.md"), Mode: 0o644},
		{RelPath: fixtureFiles + "/.claude/settings.json", SourcePath: filepath.Join(home, "settings.json"), Mode: 0o600},
	}); err != nil {
		t.Fatal(err)
	}
}
