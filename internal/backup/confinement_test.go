package backup_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/backup"
)

// Prune deletes the directory a manifest was found in, never the directory
// the manifest names, and keeps a backup whose manifest names another one.
func TestPruneDeletesOnlyTheDirectoryTheManifestWasFoundIn(t *testing.T) {
	home := isolate(t)
	root := backupsRoot(home)
	outside := filepath.Join(home, "outside")
	writeFile(t, filepath.Join(outside, "keep"), "x", 0o644)

	stampedBackup(t, root, "newest", backup.Manifest{CreatedAt: day(9)})
	// A pinned backup that a forged manifest points at.
	stampedBackup(t, root, "victim", backup.Manifest{CreatedAt: day(8), Pinned: true})
	writeFile(t, filepath.Join(root, "victim", "payload"), "x", 0o644)
	// Excess backups, newest first: two that name another directory, one
	// whose root_dir is merely spelled differently, one ordinary.
	stampedBackup(t, root, "forged-sibling", backup.Manifest{CreatedAt: day(6), RootDir: filepath.Join(root, "victim")})
	stampedBackup(t, root, "forged-outside", backup.Manifest{CreatedAt: day(5), RootDir: outside})
	stampedBackup(t, root, "unclean", backup.Manifest{CreatedAt: day(4), RootDir: filepath.Join(root, "victim") + "/../unclean/"})
	stampedBackup(t, root, "oldest", backup.Manifest{CreatedAt: day(1)})

	deleted, err := backup.Prune(root, 1)
	if err != nil || !slices.Equal(deleted, []string{"unclean", "oldest"}) {
		t.Fatalf("Prune = %q, %v; want the two backups whose root_dir names their own directory, the refused ones skipped", deleted, err)
	}
	for _, kept := range []string{
		filepath.Join(root, "newest"),
		filepath.Join(root, "victim", "payload"),
		filepath.Join(root, "victim", backup.ManifestFilename),
		filepath.Join(root, "forged-sibling", backup.ManifestFilename),
		filepath.Join(root, "forged-outside", backup.ManifestFilename),
		filepath.Join(outside, "keep"),
	} {
		if !exists(kept) {
			t.Errorf("%s was removed", kept)
		}
	}
	for _, gone := range []string{"unclean", "oldest"} {
		if exists(filepath.Join(root, gone)) {
			t.Errorf("%s was kept", gone)
		}
	}

	// The refused backups stay refused; nothing else is left to delete.
	if deleted, err := backup.Prune(root, 1); deleted != nil || err != nil {
		t.Errorf("second Prune = %v, %v; want nil, nil", deleted, err)
	}
}

// A backup directory that is itself outside the configured backup root is
// not deleted even when its manifest names a directory inside the root.
func TestPruneRefusesFoundDirectoryOutsideTheBackupRoot(t *testing.T) {
	home := isolate(t)
	root := backupsRoot(home)
	other := filepath.Join(home, "other-backups")
	stampedBackup(t, root, "inside", backup.Manifest{CreatedAt: day(1)})
	stampedBackup(t, other, "new", backup.Manifest{CreatedAt: day(3)})
	stampedBackup(t, other, "old", backup.Manifest{CreatedAt: day(2), RootDir: filepath.Join(root, "inside")})

	if deleted, err := backup.Prune(other, 1); deleted != nil || err != nil {
		t.Errorf("Prune = %v, %v; want nil, nil", deleted, err)
	}
	if !exists(filepath.Join(root, "inside")) || !exists(filepath.Join(other, "old")) {
		t.Error("a directory was removed through a manifest found elsewhere")
	}
}

// A compressed restore rejects a snapshot path that leaves the backup's own
// content before it extracts the archive or applies any entry.
func TestCompressedRestoreConfinesSnapshotPath(t *testing.T) {
	home := isolate(t)
	src := filepath.Join(home, "src.txt")
	writeFile(t, src, "from archive", 0o644)
	secret := filepath.Join(home, "secret.txt")
	writeFile(t, secret, "secret", 0o600)
	root := filepath.Join(backupsRoot(home), "c1")
	if err := backup.CreateArchive(filepath.Join(root, backup.ArchiveFilename), []backup.ArchiveEntry{{RelPath: "files/a.txt", SourcePath: src, Mode: 0o644}}); err != nil {
		t.Fatal(err)
	}
	first := filepath.Join(home, "first.txt")
	created := filepath.Join(home, "created.txt")
	dest := filepath.Join(home, "dest.txt")
	good := backup.ManifestEntry{OriginalPath: first, SnapshotPath: "files/a.txt", Existed: true, Mode: 0o644}
	absent := backup.ManifestEntry{OriginalPath: created, Kind: backup.PathKindRegularFile}
	restore := func(entries ...backup.ManifestEntry) error {
		return backup.RestoreService{}.Restore(backup.Manifest{RootDir: root, Compressed: true, Entries: entries})
	}
	untouched := func(t *testing.T) {
		t.Helper()
		if exists(first) || exists(dest) || !exists(created) {
			t.Errorf("first written = %t, dest written = %t, created kept = %t; want nothing applied", exists(first), exists(dest), exists(created))
		}
		if leftovers, _ := os.ReadDir(os.Getenv("TMPDIR")); len(leftovers) != 0 {
			t.Errorf("temp entries left behind: %v", leftovers)
		}
	}
	writeFile(t, created, "x", 0o644)

	// The extraction directory is <TMPDIR>/lsh-restore-*, so two levels up
	// and into home reaches the secret file.
	for _, escaping := range []string{"../../home/secret.txt", "..", "files/../../../home/secret.txt", "files/../.."} {
		err := restore(good, absent, backup.ManifestEntry{OriginalPath: dest, SnapshotPath: escaping, Existed: true, Mode: 0o644})
		wantErr(t, err, fmt.Sprintf("manifest entry %q has SnapshotPath %q that escapes the backup directory", dest, escaping))
		untouched(t)
	}

	// An absolute snapshot path keeps its message and is now refused up front too.
	err := restore(good, absent, backup.ManifestEntry{OriginalPath: dest, SnapshotPath: secret, Existed: true, Mode: 0o644})
	wantErr(t, err, fmt.Sprintf("manifest entry %q has absolute SnapshotPath %q, expected relative", dest, secret))
	untouched(t)

	// Entries that never read snapshot content are not subject to the check.
	inert := []backup.ManifestEntry{
		{OriginalPath: filepath.Join(home, "dir"), SnapshotPath: "../../x", Existed: true, Mode: 0o755, Kind: backup.PathKindDirectory},
		{OriginalPath: filepath.Join(home, "absent"), SnapshotPath: "../../x"},
	}
	if err := restore(inert...); err != nil {
		t.Errorf("entries without content = %v", err)
	}

	// A path that cleans to a member inside the archive is still accepted.
	if err := restore(backup.ManifestEntry{OriginalPath: dest, SnapshotPath: "files/sub/../a.txt", Existed: true, Mode: 0o600}); err != nil {
		t.Fatal(err)
	}
	if readFile(t, dest) != "from archive" || readFile(t, secret) != "secret" {
		t.Errorf("dest = %q", readFile(t, dest))
	}
}
