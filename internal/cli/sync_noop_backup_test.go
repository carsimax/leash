package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/backup"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/persona"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

func isolateSyncHome(t *testing.T, home string) {
	t.Helper()
	restoreHome := osUserHomeDir
	restoreBackupHome := backup.UserHomeDirFn
	restoreBackupRoot := backup.BackupRootFn
	restoreCommand := runCommand
	restoreLookPath := cmdLookPath
	t.Cleanup(func() {
		osUserHomeDir = restoreHome
		backup.UserHomeDirFn = restoreBackupHome
		backup.BackupRootFn = restoreBackupRoot
		runCommand = restoreCommand
		cmdLookPath = restoreLookPath
	})
	osUserHomeDir = func() (string, error) { return home, nil }
	backup.UserHomeDirFn = func() (string, error) { return home, nil }
	backup.BackupRootFn = func() (string, error) { return filepath.Join(home, ".lsh", "backups"), nil }
	runCommand = func(string, ...string) error { return nil }
	cmdLookPath = func(name string) (string, error) { return "/usr/bin/" + name, nil }
}

func countBackups(t *testing.T, home string) int {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(home, ".lsh", "backups"))
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return len(entries)
}

func TestRunSyncNoOpCreatesNoBackup(t *testing.T) {
	home := t.TempDir()
	isolateSyncHome(t, home)
	args := []string{"--agents", "claude-code"}

	first, err := RunSync(args)
	if err != nil || first.NoOp {
		t.Fatalf("first RunSync() noOp=%v err=%v, want a real change", first.NoOp, err)
	}
	before := countBackups(t, home)
	if before != 1 {
		t.Fatalf("backups after first sync = %d, want 1", before)
	}

	second, err := RunSync(args)
	if err != nil {
		t.Fatalf("second RunSync() error = %v", err)
	}
	if !second.NoOp {
		t.Fatalf("second sync NoOp = false, want true")
	}
	if got := countBackups(t, home); got != before {
		t.Fatalf("backups after no-op sync = %d, want %d", got, before)
	}
}

func TestRunSyncNoOpDoesNotPruneOrDeletePinnedBackups(t *testing.T) {
	home := t.TempDir()
	isolateSyncHome(t, home)
	args := []string{"--agents", "claude-code"}
	if _, err := RunSync(args); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(home, ".lsh", "backups")
	// Fill the store to the retention limit so any extra snapshot would evict one.
	var oldest string
	for i := 0; i < backup.DefaultRetentionCount-1; i++ {
		id := "seed-" + string(rune('a'+i))
		dir := filepath.Join(root, id)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		m := backup.Manifest{ID: id, RootDir: dir, CreatedAt: backupTestTime(i)}
		if err := backup.WriteManifest(filepath.Join(dir, backup.ManifestFilename), m); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			oldest = dir
		}
	}
	before := countBackups(t, home)
	if _, err := RunSync(args); err != nil {
		t.Fatal(err)
	}
	if got := countBackups(t, home); got != before {
		t.Fatalf("backups = %d, want %d", got, before)
	}
	if _, err := os.Stat(oldest); err != nil {
		t.Fatalf("oldest backup was pruned by a no-op sync: %v", err)
	}
}

// A snapshot pinned after it was created (for example from the backups screen
// while the sync runs) must survive a no-op sync: the discard decision reads
// the pin from disk, not from the manifest captured at creation time.
func TestRunSyncNoOpKeepsSnapshotPinnedDuringTheRun(t *testing.T) {
	home := t.TempDir()
	isolateSyncHome(t, home)
	args := []string{"--agents", "claude-code"}
	if _, err := RunSync(args); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(home, ".lsh", "backups")
	existing := map[string]bool{}
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		existing[e.Name()] = true
	}

	restoreInject := injectSyncPersona
	t.Cleanup(func() { injectSyncPersona = restoreInject })
	pinned := ""
	injectSyncPersona = func(dir string, adapter agents.Adapter, id model.PersonaID) (persona.InjectionResult, error) {
		entries, _ := os.ReadDir(root)
		for _, e := range entries {
			if existing[e.Name()] {
				continue
			}
			path := filepath.Join(root, e.Name(), backup.ManifestFilename)
			m, err := backup.ReadManifest(path)
			if err != nil {
				t.Fatalf("read fresh manifest: %v", err)
			}
			if err := backup.TogglePin(m); err != nil {
				t.Fatalf("pin fresh snapshot: %v", err)
			}
			pinned = e.Name()
		}
		return restoreInject(dir, adapter, id)
	}

	second, err := RunSync(args)
	if err != nil || !second.NoOp {
		t.Fatalf("second RunSync() noOp=%v err=%v, want no-op", second.NoOp, err)
	}
	if pinned == "" {
		t.Fatal("test never saw the run's fresh snapshot")
	}
	if _, err := os.Stat(filepath.Join(root, pinned)); err != nil {
		t.Fatalf("pinned snapshot was deleted by a no-op sync: %v", err)
	}
}

func TestRestoreLatestAfterNoOpSyncReturnsPreSyncState(t *testing.T) {
	home := t.TempDir()
	isolateSyncHome(t, home)
	args := []string{"--agents", "claude-code"}

	// Discover a managed markdown file that sync writes.
	probe := t.TempDir()
	isolateSyncHome(t, probe)
	probeResult, err := RunSync(args)
	if err != nil {
		t.Fatal(err)
	}
	var rel string
	for _, p := range probeResult.ChangedFiles {
		if strings.HasSuffix(p, ".md") && strings.HasPrefix(p, probe) {
			rel, _ = filepath.Rel(probe, p)
			break
		}
	}
	if rel == "" {
		t.Fatalf("no managed .md file among %v", probeResult.ChangedFiles)
	}

	isolateSyncHome(t, home)
	target := filepath.Join(home, rel)
	preUpgrade := []byte("PRE-UPGRADE CONTENT\n")
	mustWriteFile(t, target, preUpgrade)

	first, err := RunSync(args)
	if err != nil || first.NoOp {
		t.Fatalf("first RunSync() noOp=%v err=%v", first.NoOp, err)
	}
	synced, _ := os.ReadFile(target)
	if bytes.Equal(synced, preUpgrade) {
		t.Fatalf("first sync did not change %s", target)
	}
	second, err := RunSync(args)
	if err != nil || !second.NoOp {
		t.Fatalf("second RunSync() noOp=%v err=%v, want no-op", second.NoOp, err)
	}

	var out strings.Builder
	if err := RunRestore([]string{"latest", "--yes"}, &out); err != nil {
		t.Fatalf("RunRestore(latest --yes) error = %v", err)
	}
	got, err := os.ReadFile(target)
	if err != nil || !bytes.Equal(got, preUpgrade) {
		t.Fatalf("restored bytes = %q (err=%v), want pre-upgrade %q", got, err, preUpgrade)
	}
}

func backupTestTime(i int) time.Time {
	return time.Date(2020, 1, 1+i, 0, 0, 0, 0, time.UTC)
}
