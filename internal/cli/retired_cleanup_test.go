package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/backup"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/pipeline"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

type retiredGGAFiles struct{ config, agents, prMode, upstreamBin, userNote string }

// seedRetiredGGAHome writes a state that still lists the retired gga component
// plus the files the old gga component managed, a file the upstream gga
// installer owns, and a file the user authored in the managed directory.
func seedRetiredGGAHome(t *testing.T, home string) retiredGGAFiles {
	t.Helper()
	if err := state.Write(home, state.InstallState{
		InstalledAgents:     []string{"claude-code"},
		SelectionConfigured: true,
		Components:          []model.ComponentID{model.ComponentPersona, model.ComponentGGA},
		Persona:             "neutral",
	}); err != nil {
		t.Fatal(err)
	}
	f := retiredGGAFiles{
		config:      filepath.Join(home, ".config", "gga", "config"),
		agents:      filepath.Join(home, ".config", "gga", "AGENTS.md"),
		prMode:      filepath.Join(home, ".local", "share", "gga", "lib", "pr_mode.sh"),
		upstreamBin: filepath.Join(home, ".local", "share", "gga", "bin", "gga"),
		userNote:    filepath.Join(home, ".config", "gga", "my-rules.md"),
	}
	for _, p := range []string{f.config, f.agents, f.prMode, f.upstreamBin, f.userNote} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func retiredCleanupHome(t *testing.T) string {
	t.Helper()
	t.Chdir(t.TempDir())
	home := t.TempDir()
	setSyncTestHome(t, home)
	return home
}

func pathExists(p string) bool { _, err := os.Stat(p); return err == nil }

func TestSyncCleansRetiredGGAOnceAndDropsItFromState(t *testing.T) {
	home := retiredCleanupHome(t)
	f := seedRetiredGGAHome(t, home)

	first, err := RunSync([]string{"--agents", "claude-code"})
	if err != nil {
		t.Fatalf("first sync: %v", err)
	}
	for _, p := range []string{f.config, f.agents, f.prMode} {
		if pathExists(p) {
			t.Errorf("managed GGA file %s survived the cleanup", p)
		}
		if !containsPath(first.ChangedFiles, p) {
			t.Errorf("removed file %s not reported in ChangedFiles %v", p, first.ChangedFiles)
		}
	}
	if pathExists(filepath.Dir(f.prMode)) {
		t.Errorf("empty managed dir %s survived", filepath.Dir(f.prMode))
	}
	for _, p := range []string{f.userNote, f.upstreamBin} {
		if !pathExists(p) {
			t.Errorf("file the cleanup does not own was deleted: %s", p)
		}
	}
	persisted, err := state.Read(home)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range persisted.Components {
		if c == model.ComponentGGA {
			t.Fatalf("gga still in persisted state: %v", persisted.Components)
		}
	}

	// Files recreated after the one-shot cleanup must be left alone.
	if err := os.WriteFile(f.config, []byte("PROVIDER=claude\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	second, err := RunSync([]string{"--agents", "claude-code"})
	if err != nil {
		t.Fatalf("second sync: %v", err)
	}
	if !second.NoOp || second.FilesChanged != 0 {
		t.Fatalf("second sync = NoOp %v FilesChanged %d %v; want idempotent no-op", second.NoOp, second.FilesChanged, second.ChangedFiles)
	}
	if !pathExists(f.config) {
		t.Fatal("second sync deleted a GGA config although state no longer lists gga")
	}
}

func TestSyncDryRunShowsRetiredGGACleanupWithoutWriting(t *testing.T) {
	home := retiredCleanupHome(t)
	f := seedRetiredGGAHome(t, home)

	result, err := RunSync([]string{"--agents", "claude-code", "--dry-run"})
	if err != nil {
		t.Fatal(err)
	}
	if !planHasStep(result.Plan.Apply, retiredGGAStepID) {
		t.Fatalf("dry-run plan lacks %s", retiredGGAStepID)
	}
	if !pathExists(f.config) || !pathExists(f.agents) || !pathExists(f.prMode) {
		t.Fatal("dry-run removed files")
	}
	if out := RenderSyncReport(result); !strings.Contains(out, "Retired cleanup: gga") {
		t.Fatalf("sync dry-run report omits the cleanup:\n%s", out)
	}
}

func TestSyncWithoutGGAInStateLeavesExistingGGADirAlone(t *testing.T) {
	home := retiredCleanupHome(t)
	f := seedRetiredGGAHome(t, home)
	if err := state.Write(home, state.InstallState{InstalledAgents: []string{"claude-code"}, SelectionConfigured: true, Persona: "neutral"}); err != nil {
		t.Fatal(err)
	}
	result, err := RunSync([]string{"--agents", "claude-code"})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{f.config, f.agents, f.prMode} {
		if !pathExists(p) {
			t.Errorf("%s deleted although state does not list gga", p)
		}
	}
	if planHasStep(result.Plan.Apply, retiredGGAStepID) {
		t.Fatal("cleanup step planned without gga in state")
	}
}

func TestSyncCleanupFailureRollsBackAndKeepsGGAInState(t *testing.T) {
	home := retiredCleanupHome(t)
	f := seedRetiredGGAHome(t, home)
	// A directory where the pr_mode.sh file should be makes its removal fail.
	if err := os.Remove(f.prMode); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(f.prMode, "keep"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := RunSync([]string{"--agents", "claude-code"}); err == nil {
		t.Fatal("sync succeeded although a managed path could not be removed")
	}
	if !pathExists(f.config) || !pathExists(f.agents) {
		t.Fatal("failed cleanup was not rolled back")
	}
	persisted, err := state.Read(home)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range persisted.Components {
		found = found || c == model.ComponentGGA
	}
	if !found {
		t.Fatal("state dropped gga although the cleanup failed")
	}
}

func TestInstallCleansRetiredGGA(t *testing.T) {
	home := installTestHome(t)
	backup.UserHomeDirFn = func() (string, error) { return home, nil }
	f := seedRetiredGGAHome(t, home)

	if _, err := RunInstall(claudeInstallArgs(), system.DetectionResult{}); err != nil {
		t.Fatalf("install: %v", err)
	}
	for _, p := range []string{f.config, f.agents, f.prMode} {
		if pathExists(p) {
			t.Errorf("install left managed GGA file %s", p)
		}
	}
	if !pathExists(f.userNote) || !pathExists(f.upstreamBin) {
		t.Error("install deleted a file the cleanup does not own")
	}
	persisted, err := state.Read(home)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range persisted.Components {
		if c == model.ComponentGGA {
			t.Fatalf("gga still in state after install: %v", persisted.Components)
		}
	}
}

func TestInstallDryRunShowsRetiredGGACleanup(t *testing.T) {
	home := installTestHome(t)
	f := seedRetiredGGAHome(t, home)
	result, err := RunInstall(claudeInstallArgs("--dry-run"), system.DetectionResult{})
	if err != nil {
		t.Fatal(err)
	}
	if !planHasStep(result.Plan.Apply, retiredGGAStepID) {
		t.Fatalf("install dry-run plan lacks %s", retiredGGAStepID)
	}
	if !pathExists(f.config) {
		t.Fatal("dry-run removed a file")
	}
	if out := RenderDryRun(result); !strings.Contains(out, "Retired cleanup: gga") {
		t.Fatalf("install dry-run report omits the cleanup:\n%s", out)
	}
}

func TestGGAIsAnUnknownComponent(t *testing.T) {
	_, err := normalizeComponents([]string{"gga"})
	if err == nil || !strings.Contains(err.Error(), `unsupported component "gga"`) {
		t.Fatalf("normalizeComponents(gga) error = %v, want unsupported component", err)
	}
}

func TestStateListingGGALoadsWithoutError(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(state.Dir(home), 0o755); err != nil {
		t.Fatal(err)
	}
	raw := `{"installed_agents":["claude-code"],"selection_configured":true,"components":["engram","gga"]}`
	if err := os.WriteFile(state.Path(home), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := state.Read(home); err != nil {
		t.Fatal(err)
	}
}

func planHasStep(steps []pipeline.Step, id string) bool {
	for _, step := range steps {
		if step.ID() == id {
			return true
		}
	}
	return false
}
