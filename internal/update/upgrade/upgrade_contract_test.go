package upgrade

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/backup"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
	"github.com/gentleman-programming/gentle-ai/v5/internal/update"
)

// The contract tests are in the internal package: the download, the PATH
// lookup and the snapshot step can only be replaced through unexported
// package variables.

var (
	contractProfile  = system.PlatformProfile{OS: "darwin", Supported: true}
	contractBackupID = regexp.MustCompile(`^upgrade-\d{8}T\d{6}Z$`)
)

const contractPreamble = "  Upgrades managed tool binaries only.\n" +
	"  Agent configs are preserved — no install or sync is performed.\n" +
	"  lsh is updated manually: git pull && go install ./cmd/lsh\n\n"

type contractBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (c *contractBuffer) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.b.Write(p)
}

func (c *contractBuffer) String() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.b.String()
}

type contractWorld struct {
	t           *testing.T
	home        string
	binDir      string
	stableCalls []system.PlatformProfile
	betaCalls   []system.PlatformProfile
	lookups     []string
	downloadErr error
	toolPath    string
}

func newContractWorld(t *testing.T) *contractWorld {
	t.Helper()
	w := &contractWorld{t: t, home: t.TempDir(), binDir: t.TempDir()}
	t.Setenv("HOME", w.home)
	t.Setenv("LSH_HOME", "")
	t.Setenv("LSH_CHANNEL", "")
	t.Setenv("PATH", os.Getenv("PATH")) // the strategy prepends to PATH; restore it afterwards
	origDL, origBeta, origLook, origSnap, origVersion := engramDownloadFn, engramBetaInstallFn, toolLookPath, snapshotCreator, AppVersion
	t.Cleanup(func() {
		engramDownloadFn, engramBetaInstallFn, toolLookPath, snapshotCreator, AppVersion = origDL, origBeta, origLook, origSnap, origVersion
	})
	engramDownloadFn = func(p system.PlatformProfile) (string, error) {
		w.stableCalls = append(w.stableCalls, p)
		if w.downloadErr != nil {
			return "", w.downloadErr
		}
		return filepath.Join(w.binDir, "engram"), nil
	}
	engramBetaInstallFn = func(p system.PlatformProfile) (string, error) {
		w.betaCalls = append(w.betaCalls, p)
		if w.downloadErr != nil {
			return "", w.downloadErr
		}
		return filepath.Join(w.binDir, "engram"), nil
	}
	toolLookPath = func(name string) (string, error) {
		w.lookups = append(w.lookups, name)
		if w.toolPath == "" {
			return "", os.ErrNotExist
		}
		return w.toolPath, nil
	}
	return w
}

func (w *contractWorld) backupRoot() string { return filepath.Join(w.home, ".lsh", "backups") }

func (w *contractWorld) backupDirs() []string {
	w.t.Helper()
	entries, err := os.ReadDir(w.backupRoot())
	if err != nil && !os.IsNotExist(err) {
		w.t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func (w *contractWorld) selectAgents(ids ...string) {
	w.t.Helper()
	if err := state.Write(w.home, state.InstallState{InstalledAgents: ids, SelectionConfigured: true}); err != nil {
		w.t.Fatal(err)
	}
}

func contractResult(name string, status update.UpdateStatus, installed, latest string) update.UpdateResult {
	return update.UpdateResult{
		Tool:             update.ToolInfo{Name: name, Repo: name + "-repo", DetectCmd: []string{name, "version"}, InstallMethod: update.InstallBinary},
		InstalledVersion: installed, LatestVersion: latest, Status: status,
	}
}

func TestContractStatusesAndManualFallback(t *testing.T) {
	if UpgradeSucceeded != "succeeded" || UpgradeFailed != "failed" || UpgradeSkipped != "skipped" {
		t.Fatalf("statuses = %q %q %q", UpgradeSucceeded, UpgradeFailed, UpgradeSkipped)
	}
	if AppVersion != "dev" {
		t.Fatalf("AppVersion default = %q, want dev", AppVersion)
	}
	err := &ManualFallbackError{Hint: "do it by hand"}
	if err.Error() != "do it by hand" {
		t.Fatalf("Error() = %q", err.Error())
	}
	if hint, ok := AsManualFallback(err); !ok || hint != "do it by hand" {
		t.Fatalf("AsManualFallback(direct) = %q, %v", hint, ok)
	}
	if hint, ok := AsManualFallback(fmt.Errorf("outer: %w", err)); !ok || hint != "do it by hand" {
		t.Fatalf("AsManualFallback(wrapped) = %q, %v", hint, ok)
	}
	for _, other := range []error{nil, errors.New("do it by hand")} {
		if hint, ok := AsManualFallback(other); ok || hint != "" {
			t.Fatalf("AsManualFallback(%v) = %q, %v", other, hint, ok)
		}
	}
}

func TestContractNothingToReport(t *testing.T) {
	w := newContractWorld(t)
	progress := &contractBuffer{}
	results := []update.UpdateResult{
		contractResult("a", update.UpToDate, "1.0.0", "1.0.0"),
		contractResult("b", update.NotInstalled, "", "1.0.0"),
		contractResult("c", update.CheckFailed, "1.0.0", ""),
		contractResult("d", "some-future-status", "1.0.0", "2.0.0"),
	}
	for _, dry := range []bool{false, true} {
		for _, in := range [][]update.UpdateResult{nil, results} {
			got := Execute(context.Background(), in, contractProfile, w.home, dry, progress)
			if !reflect.DeepEqual(got, UpgradeReport{DryRun: dry}) {
				t.Fatalf("Execute = %+v, want an empty report", got)
			}
		}
	}
	if progress.String() != "" || len(w.backupDirs()) != 0 || len(w.stableCalls) != 0 || len(w.lookups) != 0 {
		t.Fatal("an empty upgrade wrote progress, took a backup or ran a strategy")
	}
}

func TestContractDevBuildAndUnknownVersionAreManualSkips(t *testing.T) {
	w := newContractWorld(t)
	bare := update.UpdateResult{Tool: update.ToolInfo{Name: "bare", Repo: "bare-repo"}, Status: update.VersionUnknown, LatestVersion: "3.0.0"}
	got := Execute(context.Background(), []update.UpdateResult{
		contractResult("unknown", update.VersionUnknown, "", "2.0.0"),
		contractResult("skipme", update.UpToDate, "1.0.0", "1.0.0"),
		contractResult("devtool", update.DevBuild, "dev", "2.0.0"),
		bare,
	}, contractProfile, w.home, false)
	want := UpgradeReport{Results: []ToolUpgradeResult{
		{ToolName: "devtool", OldVersion: "dev", NewVersion: "2.0.0", Method: update.InstallBinary, Status: UpgradeSkipped,
			ManualHint: "source build — upgrade manually or install a release binary from https://github.com/Gentleman-Programming/devtool-repo/releases"},
		{ToolName: "unknown", OldVersion: "", NewVersion: "2.0.0", Method: update.InstallBinary, Status: UpgradeSkipped,
			ManualHint: "installed binary was found but its version could not be determined — check `unknown version` and reinstall if it is a stale source/dev build"},
		{ToolName: "bare", NewVersion: "3.0.0", Status: UpgradeSkipped,
			ManualHint: "installed binary was found but its version could not be determined — check `bare` and reinstall if it is a stale source/dev build"},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Execute =\n%+v\nwant\n%+v", got, want)
	}
	if len(w.backupDirs()) != 0 || len(w.stableCalls) != 0 {
		t.Fatal("manual skips took a backup or ran a strategy")
	}
}

func TestContractDryRunExecutesNothing(t *testing.T) {
	w := newContractWorld(t)
	progress := &contractBuffer{}
	got := Execute(context.Background(), []update.UpdateResult{
		contractResult("engram", update.UpdateAvailable, "1.0.0", "1.1.0"),
		contractResult("devtool", update.DevBuild, "dev", "2.0.0"),
	}, contractProfile, w.home, true, progress)
	if !got.DryRun || got.BackupID != "" || got.BackupWarning != "" || got.ExitRequested || len(got.Results) != 2 {
		t.Fatalf("report = %+v", got)
	}
	if got.Results[0].ToolName != "devtool" || got.Results[0].ManualHint == "" {
		t.Fatalf("first result = %+v, want the dev build", got.Results[0])
	}
	want := ToolUpgradeResult{ToolName: "engram", OldVersion: "1.0.0", NewVersion: "1.1.0", Method: update.InstallBinary, Status: UpgradeSkipped}
	if !reflect.DeepEqual(got.Results[1], want) {
		t.Fatalf("dry-run result = %+v, want %+v", got.Results[1], want)
	}
	if len(w.backupDirs()) != 0 || len(w.stableCalls) != 0 || len(w.lookups) != 0 {
		t.Fatal("a dry run took a backup or consulted a strategy")
	}
	out := progress.String()
	if strings.Contains(out, "Creating pre-upgrade backup") || !strings.HasSuffix(out, "  -- Upgrading engram via binary (1.0.0 → 1.1.0)\n") {
		t.Fatalf("progress = %q", out)
	}
}

func TestContractSuccessfulUpgradeTakesBackupFirst(t *testing.T) {
	w := newContractWorld(t)
	w.selectAgents("claude-code")
	if err := os.MkdirAll(filepath.Join(w.home, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(w.home, ".claude", "CLAUDE.md"), []byte("# mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	AppVersion = "9.8.7"
	var snapshotDirSeen string
	var downloadsAtSnapshot int
	real := snapshotCreator
	snapshotCreator = func(dir string, paths []string) (backup.Manifest, error) {
		snapshotDirSeen, downloadsAtSnapshot = dir, len(w.stableCalls)
		return real(dir, paths)
	}
	progress := &contractBuffer{}
	started := time.Now().UTC().Truncate(time.Second)
	got := Execute(context.Background(), []update.UpdateResult{contractResult("engram", update.UpdateAvailable, "1.0.0", "1.1.0")}, contractProfile, w.home, false, progress)

	want := []ToolUpgradeResult{{ToolName: "engram", OldVersion: "1.0.0", NewVersion: "1.1.0", Method: update.InstallBinary, Status: UpgradeSucceeded}}
	if !reflect.DeepEqual(got.Results, want) || got.DryRun || got.ExitRequested || got.BackupWarning != "" {
		t.Fatalf("report = %+v", got)
	}
	if !contractBackupID.MatchString(got.BackupID) {
		t.Fatalf("BackupID = %q, want upgrade-<UTC yyyymmddThhmmssZ>", got.BackupID)
	}
	stamp, err := time.Parse("20060102T150405Z", strings.TrimPrefix(got.BackupID, "upgrade-"))
	if err != nil || stamp.Before(started) || stamp.After(time.Now().UTC()) {
		t.Fatalf("backup stamp %v is not the current UTC time (%v)", stamp, err)
	}
	dir := filepath.Join(w.backupRoot(), got.BackupID)
	if snapshotDirSeen != dir || downloadsAtSnapshot != 0 {
		t.Fatalf("snapshot dir %q taken after %d downloads; want %q before any", snapshotDirSeen, downloadsAtSnapshot, dir)
	}
	manifest, err := backup.ReadManifest(filepath.Join(dir, backup.ManifestFilename))
	if err != nil {
		t.Fatal(err)
	}
	if manifest.ID != got.BackupID || manifest.Source != backup.BackupSourceUpgrade || manifest.Description != "pre-upgrade snapshot" || manifest.CreatedByVersion != "9.8.7" {
		t.Fatalf("manifest = %+v", manifest)
	}
	captured := false
	for _, e := range manifest.Entries {
		if e.OriginalPath == filepath.Join(w.home, ".claude", "CLAUDE.md") && e.Existed {
			captured = true
		}
	}
	if !captured {
		t.Fatal("the snapshot does not hold the existing prompt file")
	}
	if !reflect.DeepEqual(w.stableCalls, []system.PlatformProfile{contractProfile}) || len(w.betaCalls) != 0 || !reflect.DeepEqual(w.lookups, []string{"engram"}) {
		t.Fatalf("strategy calls: stable %v beta %v lookups %v", w.stableCalls, w.betaCalls, w.lookups)
	}
	if first := strings.Split(os.Getenv("PATH"), string(os.PathListSeparator))[0]; first != w.binDir {
		t.Fatalf("PATH starts with %q, want the install directory %q", first, w.binDir)
	}
	out := progress.String()
	backupAt := strings.Index(out, "  ✓ Creating pre-upgrade backup\n")
	if backupAt < 0 || !strings.HasSuffix(out, "  ✓ Upgrading engram via binary (1.0.0 → 1.1.0)\n") || backupAt > strings.Index(out, "Upgrading engram") {
		t.Fatalf("progress = %q", out)
	}
}

func TestContractStrategyOutcomes(t *testing.T) {
	boom := errors.New("network down")
	for _, tc := range []struct {
		name    string
		channel string
		setup   func(w *contractWorld, r *update.UpdateResult)
		want    ToolUpgradeStatus
		hint    string
		err     string
		stable  int
		beta    int
		mark    string
	}{
		{name: "stable by default", want: UpgradeSucceeded, stable: 1, mark: "✓"},
		{name: "stable named", channel: "Stable", want: UpgradeSucceeded, stable: 1, mark: "✓"},
		{name: "beta", channel: "beta", want: UpgradeSucceeded, beta: 1, mark: "✓"},
		{name: "nightly is beta", channel: " NIGHTLY ", want: UpgradeSucceeded, beta: 1, mark: "✓"},
		{name: "unknown channel falls back to stable", channel: "canary", want: UpgradeSucceeded, stable: 1, mark: "✓"},
		{name: "stable download fails", setup: func(w *contractWorld, _ *update.UpdateResult) { w.downloadErr = boom },
			want: UpgradeFailed, err: "download engram binary: network down", stable: 1, mark: "✗"},
		{name: "beta install fails", channel: "beta", setup: func(w *contractWorld, _ *update.UpdateResult) { w.downloadErr = boom },
			want: UpgradeFailed, err: "install engram from main (beta): network down", beta: 1, mark: "✗"},
		{name: "homebrew-managed copy", setup: func(w *contractWorld, _ *update.UpdateResult) { w.toolPath = "/x/Cellar/engram/1.0.0/bin/engram" },
			want: UpgradeSkipped, hint: system.HomebrewManagedWarning("engram"), mark: "--"},
		{name: "unsupported install method", setup: func(_ *contractWorld, r *update.UpdateResult) { r.Tool.InstallMethod = "script" },
			want: UpgradeSkipped, hint: `upgrade "engram": unsupported install method "script" — please update manually. See: https://github.com/Gentleman-Programming/engram-repo`, mark: "--"},
		{name: "empty install method", setup: func(_ *contractWorld, r *update.UpdateResult) { r.Tool.InstallMethod = "" },
			want: UpgradeSkipped, hint: `upgrade "engram": unsupported install method "" — please update manually. See: https://github.com/Gentleman-Programming/engram-repo`, mark: "--"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newContractWorld(t)
			t.Setenv("LSH_CHANNEL", tc.channel)
			r := contractResult("engram", update.UpdateAvailable, "1.0.0", "1.1.0")
			if tc.setup != nil {
				tc.setup(w, &r)
			}
			progress := &contractBuffer{}
			got := ExecuteWithOptions(context.Background(), []update.UpdateResult{r}, contractProfile, w.home, false, ExecuteOptions{SkipBackup: true, Progress: progress})
			if len(got.Results) != 1 || got.ExitRequested {
				t.Fatalf("report = %+v", got)
			}
			res := got.Results[0]
			if res.Status != tc.want || res.ManualHint != tc.hint || res.ToolName != "engram" || res.OldVersion != "1.0.0" || res.NewVersion != "1.1.0" || res.Method != r.Tool.InstallMethod || res.ExitRequested {
				t.Fatalf("result = %+v", res)
			}
			if (res.Err == nil) != (tc.err == "") || (res.Err != nil && (res.Err.Error() != tc.err || !errors.Is(res.Err, boom))) {
				t.Fatalf("Err = %v, want %q wrapping the cause", res.Err, tc.err)
			}
			if len(w.stableCalls) != tc.stable || len(w.betaCalls) != tc.beta {
				t.Fatalf("stable calls %d, beta calls %d", len(w.stableCalls), len(w.betaCalls))
			}
			if !strings.HasSuffix(progress.String(), "  "+tc.mark+" Upgrading engram via "+string(r.Tool.InstallMethod)+" (1.0.0 → 1.1.0)\n") {
				t.Fatalf("progress = %q, want the %s marker", progress.String(), tc.mark)
			}
		})
	}
}

func TestContractOneFailureDoesNotStopTheRest(t *testing.T) {
	w := newContractWorld(t)
	calls := 0
	engramDownloadFn = func(system.PlatformProfile) (string, error) {
		calls++
		if calls == 1 {
			return "", errors.New("first fails")
		}
		return filepath.Join(w.binDir, "engram"), nil
	}
	got := ExecuteWithOptions(context.Background(), []update.UpdateResult{
		contractResult("one", update.UpdateAvailable, "1.0.0", "1.1.0"),
		contractResult("unknown", update.VersionUnknown, "", "5.0.0"),
		contractResult("two", update.UpdateAvailable, "2.0.0", "2.1.0"),
	}, contractProfile, w.home, false, ExecuteOptions{SkipBackup: true})
	var summary []string
	for _, r := range got.Results {
		summary = append(summary, r.ToolName+"="+string(r.Status))
	}
	if !reflect.DeepEqual(summary, []string{"unknown=skipped", "one=failed", "two=succeeded"}) {
		t.Fatalf("results = %v", summary)
	}
}

func TestContractBackupFailureIsAWarningNotAStop(t *testing.T) {
	w := newContractWorld(t)
	snapshotCreator = func(string, []string) (backup.Manifest, error) { return backup.Manifest{}, errors.New("disk full") }
	progress := &contractBuffer{}
	got := Execute(context.Background(), []update.UpdateResult{contractResult("engram", update.UpdateAvailable, "1.0.0", "1.1.0")}, contractProfile, w.home, false, progress)
	if got.BackupID != "" || got.BackupWarning != "pre-upgrade backup failed — upgrade will run without a backup: disk full" {
		t.Fatalf("report = %+v", got)
	}
	if len(got.Results) != 1 || got.Results[0].Status != UpgradeSucceeded || len(w.stableCalls) != 1 {
		t.Fatalf("the upgrade did not run after a failed backup: %+v", got)
	}
	if !strings.Contains(progress.String(), "  ✗ Creating pre-upgrade backup\n") {
		t.Fatalf("progress = %q", progress.String())
	}
}

func TestContractBackupMetadataFailureKeepsTheBackupID(t *testing.T) {
	w := newContractWorld(t)
	// The snapshot step reports success without creating the directory, so the metadata rewrite fails.
	snapshotCreator = func(dir string, _ []string) (backup.Manifest, error) {
		return backup.Manifest{ID: "reported-id", RootDir: dir}, nil
	}
	if err := os.MkdirAll(filepath.Dir(w.backupRoot()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(w.backupRoot(), []byte("file"), 0o644); err != nil {
		t.Fatal(err)
	}
	progress, diag := &contractBuffer{}, &contractBuffer{}
	got := ExecuteWithOptions(context.Background(), []update.UpdateResult{contractResult("engram", update.UpdateAvailable, "1.0.0", "1.1.0")},
		contractProfile, w.home, false, ExecuteOptions{Progress: progress, BackupDiagnostics: diag})
	if got.BackupID != "reported-id" || !strings.HasPrefix(got.BackupWarning, "backup created but metadata update failed: ") {
		t.Fatalf("report = %+v", got)
	}
	if !strings.Contains(progress.String(), "  -- Creating pre-upgrade backup\n") {
		t.Fatalf("progress = %q", progress.String())
	}
	if !strings.Contains(diag.String(), "backup: failed to write upgrade metadata to manifest: ") {
		t.Fatalf("diagnostics = %q", diag.String())
	}
	if got.Results[0].Status != UpgradeSucceeded {
		t.Fatalf("result = %+v", got.Results[0])
	}
}

func contractSeedBackups(t *testing.T, root string, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		dir := filepath.Join(root, fmt.Sprintf("old-%d", i))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		m := backup.Manifest{ID: fmt.Sprintf("old-%d", i), RootDir: dir, CreatedAt: time.Date(2020, 1, 1+i, 0, 0, 0, 0, time.UTC), Entries: []backup.ManifestEntry{}}
		if err := backup.WriteManifest(filepath.Join(dir, backup.ManifestFilename), m); err != nil {
			t.Fatal(err)
		}
	}
}

func TestContractRetentionPruning(t *testing.T) {
	one := []update.UpdateResult{contractResult("engram", update.UpdateAvailable, "1.0.0", "1.1.0")}

	t.Run("after a successful snapshot", func(t *testing.T) {
		w := newContractWorld(t)
		contractSeedBackups(t, w.backupRoot(), 6)
		got := Execute(context.Background(), one, contractProfile, w.home, false)
		dirs := w.backupDirs()
		sort.Strings(dirs)
		if !reflect.DeepEqual(dirs, []string{"old-2", "old-3", "old-4", "old-5", got.BackupID}) {
			t.Fatalf("backups after prune = %v, want the five newest", dirs)
		}
	})
	t.Run("also after a failed snapshot", func(t *testing.T) {
		w := newContractWorld(t)
		contractSeedBackups(t, w.backupRoot(), 7)
		snapshotCreator = func(string, []string) (backup.Manifest, error) { return backup.Manifest{}, errors.New("disk full") }
		Execute(context.Background(), one, contractProfile, w.home, false)
		if dirs := w.backupDirs(); !reflect.DeepEqual(dirs, []string{"old-2", "old-3", "old-4", "old-5", "old-6"}) {
			t.Fatalf("backups after prune = %v", dirs)
		}
	})
	t.Run("not with SkipBackup, a dry run or manual skips only", func(t *testing.T) {
		w := newContractWorld(t)
		contractSeedBackups(t, w.backupRoot(), 7)
		snapshots := 0
		snapshotCreator = func(string, []string) (backup.Manifest, error) { snapshots++; return backup.Manifest{}, nil }
		got := ExecuteWithOptions(context.Background(), one, contractProfile, w.home, false, ExecuteOptions{SkipBackup: true})
		if got.BackupID != "" || got.BackupWarning != "" || got.Results[0].Status != UpgradeSucceeded {
			t.Fatalf("SkipBackup report = %+v", got)
		}
		Execute(context.Background(), one, contractProfile, w.home, true)
		Execute(context.Background(), []update.UpdateResult{contractResult("d", update.DevBuild, "dev", "1.0.0")}, contractProfile, w.home, false)
		if snapshots != 0 || len(w.backupDirs()) != 7 {
			t.Fatalf("%d snapshots taken, %d backups left; want the backup directory untouched", snapshots, len(w.backupDirs()))
		}
	})
}

func TestContractBackupPathSelection(t *testing.T) {
	statePath := func(w *contractWorld) string { return filepath.Join(w.home, ".lsh", "state.json") }
	capture := func(w *contractWorld, diag *contractBuffer) []string {
		var seen []string
		snapshotCreator = func(_ string, paths []string) (backup.Manifest, error) {
			seen = append([]string(nil), paths...)
			return backup.Manifest{}, errors.New("stop here")
		}
		opts := ExecuteOptions{}
		if diag != nil {
			opts.BackupDiagnostics = diag
		}
		ExecuteWithOptions(context.Background(), []update.UpdateResult{contractResult("engram", update.UpdateAvailable, "1.0.0", "1.1.0")}, contractProfile, w.home, false, opts)
		sort.Strings(seen)
		return seen
	}

	t.Run("configured claude-code selection", func(t *testing.T) {
		w := newContractWorld(t)
		w.selectAgents("claude-code")
		diag := &contractBuffer{}
		paths := capture(w, diag)
		set := map[string]bool{}
		for _, p := range paths {
			if set[p] {
				t.Fatalf("duplicate path %s", p)
			}
			if p != filepath.Clean(p) || !strings.HasPrefix(p, w.home+string(filepath.Separator)) {
				t.Fatalf("path %q is not a clean path under home", p)
			}
			set[p] = true
		}
		for _, rel := range []string{
			".lsh/state.json", ".claude.json", ".claude/CLAUDE.md", ".claude/settings.json",
			".claude/agents/lsh-work.md", ".claude/agents/lsh-judge-b.md", ".claude/skills/_shared/review-ledger-contract.md",
		} {
			if !set[filepath.Join(w.home, rel)] {
				t.Errorf("backup paths lack %s", rel)
			}
		}
		for _, rel := range []string{".claude", ".claude/agents", ".claude/projects", ".claude/agents/.lsh-native-agent-ownership.json"} {
			if set[filepath.Join(w.home, rel)] {
				t.Errorf("backup paths include %s", rel)
			}
		}
		rules := 0
		for p := range set {
			if strings.HasPrefix(p, filepath.Join(w.home, ".claude", "rules")+string(filepath.Separator)) {
				rules++
			}
		}
		if rules == 0 {
			t.Error("backup paths lack the Claude rule module files")
		}
		if got := diag.String(); got != "backup: using configured state.json agent scope (1 agents)\n" {
			t.Fatalf("diagnostics = %q", got)
		}
		// The same list, order aside, comes from the package function tests call directly.
		direct := configPathsForBackup(w.home)
		sort.Strings(direct)
		if !reflect.DeepEqual(direct, paths) {
			t.Fatal("configPathsForBackup disagrees with what the executor snapshots")
		}
	})
	t.Run("configured empty selection", func(t *testing.T) {
		w := newContractWorld(t)
		w.selectAgents()
		diag := &contractBuffer{}
		if paths := capture(w, diag); !reflect.DeepEqual(paths, []string{statePath(w)}) {
			t.Fatalf("paths = %v, want state.json only", paths)
		}
		if got := diag.String(); got != "backup: using configured state.json agent scope (0 agents)\n" {
			t.Fatalf("diagnostics = %q", got)
		}
	})
	t.Run("unreadable state", func(t *testing.T) {
		w := newContractWorld(t)
		if err := os.MkdirAll(filepath.Join(w.home, ".lsh"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(statePath(w), []byte("{corrupt"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(w.home, ".claude"), 0o755); err != nil {
			t.Fatal(err)
		}
		diag := &contractBuffer{}
		if paths := capture(w, diag); !reflect.DeepEqual(paths, []string{statePath(w)}) {
			t.Fatalf("paths = %v, want state.json only", paths)
		}
		if got := diag.String(); got != "backup: state.json unreadable; skipping agent-specific backup paths\n" {
			t.Fatalf("diagnostics = %q", got)
		}
	})
	t.Run("no state and no agent directory", func(t *testing.T) {
		w := newContractWorld(t)
		t.Setenv("PATH", t.TempDir()) // no agent binary to detect
		diag := &contractBuffer{}
		if paths := capture(w, diag); !reflect.DeepEqual(paths, []string{statePath(w)}) {
			t.Fatalf("paths = %v, want state.json only", paths)
		}
		if got := diag.String(); got != "backup: state.json does not define agent scope, falling back to filesystem detection (0 agents)\n" {
			t.Fatalf("diagnostics = %q", got)
		}
	})
	t.Run("silent without a diagnostics writer", func(t *testing.T) {
		w := newContractWorld(t)
		w.selectAgents("claude-code")
		progress := &contractBuffer{}
		snapshotCreator = func(string, []string) (backup.Manifest, error) { return backup.Manifest{}, errors.New("x") }
		Execute(context.Background(), []update.UpdateResult{contractResult("engram", update.UpdateAvailable, "1.0.0", "1.1.0")}, contractProfile, w.home, false, progress)
		if strings.Contains(progress.String(), "backup:") {
			t.Fatalf("diagnostics leaked into progress: %q", progress.String())
		}
	})
}

func TestContractAgentAndSkillBackupPathHelpers(t *testing.T) {
	adapter, err := agents.NewAdapter(model.AgentClaudeCode)
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	agentPaths := managedAgentBackupPaths(home, adapter, &bytes.Buffer{})
	if len(agentPaths) < 4 || agentPaths[0] != filepath.Join(home, ".claude", "CLAUDE.md") || agentPaths[1] != filepath.Join(home, ".claude", "settings.json") {
		t.Fatalf("managedAgentBackupPaths starts with %v, want the prompt file then settings", agentPaths[:2])
	}
	has := func(paths []string, want string) bool {
		for _, p := range paths {
			if p == want {
				return true
			}
		}
		return false
	}
	if !has(agentPaths, filepath.Join(home, ".claude.json")) || !has(agentPaths, filepath.Join(home, ".claude", "agents", "lsh-explore.md")) {
		t.Fatal("managedAgentBackupPaths lacks the user registry or an embedded agent file")
	}
	skillPaths := managedSkillBackupPaths(home, adapter, nil)
	if len(skillPaths) == 0 {
		t.Fatal("managedSkillBackupPaths is empty")
	}
	shared := false
	for _, p := range skillPaths {
		if !strings.HasPrefix(p, filepath.Join(home, ".claude", "skills")+string(filepath.Separator)) {
			t.Fatalf("skill path %q is outside the skills directory", p)
		}
		if !has(agentPaths, p) {
			t.Fatalf("skill path %q is missing from the agent's backup paths", p)
		}
		shared = shared || strings.HasPrefix(p, filepath.Join(home, ".claude", "skills", "_shared")+string(filepath.Separator))
	}
	if !shared {
		t.Fatal("managedSkillBackupPaths lacks the shared skill files")
	}
}

func TestContractEnumerateFilesInDir(t *testing.T) {
	root := t.TempDir()
	mk := func(rel, body string) string {
		t.Helper()
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	top := mk("a.txt", "a")
	nested := mk("keep/deep/b.txt", "b")
	mk("Projects/skipped.txt", "x")
	mk("keep/projects/skipped-too.txt", "x")
	asFile := mk("keep/cache", "a file named like an excluded directory")
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "t.txt"), []byte("t"), 0o644); err != nil {
		t.Fatal(err)
	}
	fileLink := filepath.Join(root, "link-to-file")
	for target, link := range map[string]string{
		filepath.Join(outside, "t.txt"):  fileLink,
		outside:                          filepath.Join(root, "link-to-dir"),
		filepath.Join(outside, "absent"): filepath.Join(root, "broken"),
	} {
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
	}
	diag := &bytes.Buffer{}
	files, err := enumerateFilesInDir(root+string(filepath.Separator), map[string]bool{"projects": true, "cache": true}, nil, diag)
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(files)
	want := []string{top, asFile, nested, fileLink}
	sort.Strings(want)
	if !reflect.DeepEqual(files, want) {
		t.Fatalf("files = %v\nwant    %v", files, want)
	}
	lines := strings.Split(strings.TrimSpace(diag.String()), "\n")
	sort.Strings(lines)
	wantLines := []string{
		"backup: excluding directory " + filepath.Join(root, "Projects") + " (matched exclude list)",
		"backup: excluding directory " + filepath.Join(root, "keep", "projects") + " (matched exclude list)",
	}
	if !reflect.DeepEqual(lines, wantLines) {
		t.Fatalf("diagnostics = %q", lines)
	}

	// The root is never excluded by name, and no writer means silence.
	excluded := filepath.Join(root, "Projects")
	files, err = enumerateFilesInDir(excluded, map[string]bool{"projects": true})
	if err != nil || !reflect.DeepEqual(files, []string{filepath.Join(excluded, "skipped.txt")}) {
		t.Fatalf("excluded name as root = %v, %v", files, err)
	}
	// A missing root is reported through diagnostics, not as an error.
	diag.Reset()
	missing := filepath.Join(root, "nope")
	files, err = enumerateFilesInDir(missing, nil, diag)
	if err != nil || len(files) != 0 || !strings.HasPrefix(diag.String(), "backup: skipping unreadable path "+missing+": ") {
		t.Fatalf("missing root = %v, %v, %q", files, err, diag.String())
	}
}

func TestContractSpinner(t *testing.T) {
	for _, tc := range []struct {
		name   string
		finish func(s *CLISpinner)
		tail   string
	}{
		{"success", func(s *CLISpinner) { s.Finish(true) }, "  ✓ Fetching é\n"},
		{"failure", func(s *CLISpinner) { s.Finish(false) }, "  ✗ Fetching é\n"},
		{"skipped", func(s *CLISpinner) { s.FinishSkipped() }, "  -- Fetching é\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := &contractBuffer{}
			s := NewSpinner(out, "Fetching é")
			tc.finish(s)
			got := out.String()
			// The clearing run is the message's byte length plus 20 spaces.
			clear := "\r" + strings.Repeat(" ", len("Fetching é")+20) + "\r"
			if !strings.HasPrefix(got, "  ⠋ Fetching é...") || !strings.HasSuffix(got, clear+tc.tail) {
				t.Fatalf("output = %q", got)
			}
			if strings.Count(got, "\n") != 1 {
				t.Fatalf("output holds %d newlines, want one", strings.Count(got, "\n"))
			}
		})
	}
	out := &contractBuffer{}
	s := NewSpinner(out, "m")
	time.Sleep(300 * time.Millisecond)
	s.Finish(true)
	if got := out.String(); !strings.Contains(got, "\r  ⠙ m...") || !strings.Contains(got, "\r  ⠹ m...") {
		t.Fatalf("the spinner did not advance through its frames: %q", got)
	}
}

func TestContractRenderUpgradeReport(t *testing.T) {
	results := []ToolUpgradeResult{
		{ToolName: "engram", OldVersion: "1.0.0", NewVersion: "1.1.0", Status: UpgradeSucceeded},
		{ToolName: "broken", OldVersion: "1.0.0", NewVersion: "1.1.0", Status: UpgradeFailed, Err: errors.New("boom")},
		{ToolName: "silent", Status: UpgradeFailed},
		{ToolName: "manual", OldVersion: "dev", NewVersion: "2.0.0", Status: UpgradeSkipped, ManualHint: "by hand"},
		{ToolName: "plain", OldVersion: "1.0.0", NewVersion: "2.0.0", Status: UpgradeSkipped},
		{ToolName: "a-very-long-tool-name", Status: "mystery"},
	}
	for _, tc := range []struct {
		name   string
		report UpgradeReport
		want   string
	}{
		{"empty", UpgradeReport{BackupID: "ignored", BackupWarning: "ignored"},
			"Upgrade\n=======\n\n" + contractPreamble + "  No upgrades available. All managed tools are up to date.\n"},
		{"empty dry run", UpgradeReport{DryRun: true},
			"Upgrade (dry-run)\n=======\n\n" + contractPreamble + "  No upgrades available. All managed tools are up to date.\n"},
		{"mixed", UpgradeReport{Results: results, BackupID: "upgrade-20260101T000000Z", BackupWarning: "careful"},
			"Upgrade\n=======\n\n" + contractPreamble +
				"  [ok] engram        1.0.0 → 1.1.0\n" +
				"  [!!] broken        FAILED: boom\n" +
				"  [!!] silent        FAILED: \n" +
				"  [--] manual        manual update required: by hand\n" +
				"  [--] plain         skipped\n" +
				"  [  ] a-very-long-tool-name\n" +
				"  Config backup: upgrade-20260101T000000Z\n  WARNING: careful\n  1 succeeded, 2 failed, 2 skipped.\n"},
		{"dry run with pending and manual", UpgradeReport{DryRun: true, Results: results[3:5]},
			"Upgrade (dry-run)\n=======\n\n" + contractPreamble +
				"  [--] manual        manual update required: by hand\n" +
				"  [--] plain         1.0.0 → 2.0.0  (dry-run)\n" +
				"\n  1 upgrade(s) pending. Run without --dry-run to apply.\n  1 tool(s) require manual attention (see hints above).\n"},
		{"dry run with only manual", UpgradeReport{DryRun: true, Results: results[3:4]},
			"Upgrade (dry-run)\n=======\n\n" + contractPreamble +
				"  [--] manual        manual update required: by hand\n" +
				"\n  1 tool(s) require manual attention (see hints above).\n"},
		{"dry run with nothing skipped", UpgradeReport{DryRun: true, Results: results[0:1]},
			"Upgrade (dry-run)\n=======\n\n" + contractPreamble +
				"  [ok] engram        1.0.0 → 1.1.0\n" +
				"\n  No actionable upgrades found.\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := RenderUpgradeReport(tc.report); got != tc.want {
				t.Fatalf("RenderUpgradeReport =\n%q\nwant\n%q", got, tc.want)
			}
		})
	}
}
