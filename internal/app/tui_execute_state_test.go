package app

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/pipeline"
	"github.com/gentleman-programming/gentle-ai/v5/internal/planner"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

// k9BuildCandidate compiles cmd/lsh into a temporary directory and returns
// the binary path. The timeout only guards against a hung toolchain: a cold
// build on a busy machine can take well over half a minute. -buildvcs=false
// keeps the build from inspecting repository history, which a linked
// worktree may not expose the usual way.
func k9BuildCandidate(t *testing.T) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "lsh")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, "go", "build", "-buildvcs=false", "-o", binary, "../../cmd/lsh").CombinedOutput()
	if err != nil {
		t.Fatalf("build candidate binary: %v\n%s", err, out)
	}
	return binary
}

// k9TUIExecute runs the TUI install with an empty detection result and no
// progress callback.
func k9TUIExecute(selection model.Selection, resolved planner.ResolvedPlan) pipeline.ExecutionResult {
	return tuiExecute(selection, resolved, system.DetectionResult{}, nil)
}

// k9ClaudeOnlySelection is a custom selection of Claude Code with no
// components.
func k9ClaudeOnlySelection() model.Selection {
	return model.Selection{
		Agents:     []model.AgentID{model.AgentClaudeCode},
		Components: []model.ComponentID{},
		Preset:     model.PresetID("custom"),
	}
}

func TestTUIExecutePersistsConfiguredSelection(t *testing.T) {
	home := t.TempDir()
	setupMockHome(t, home)
	if err := state.Write(home, state.InstallState{RDDMode: "off"}); err != nil {
		t.Fatal(err)
	}

	result := k9TUIExecute(model.Selection{
		Agents:     []model.AgentID{model.AgentClaudeCode},
		Preset:     model.PresetID("custom"),
		Components: []model.ComponentID{},
		Skills:     []model.SkillID{},
		StrictTDD:  true,
	}, planner.ResolvedPlan{})
	got, readErr := state.Read(home)

	persisted := result.Err == nil && readErr == nil &&
		got.SelectionConfigured &&
		got.Preset == model.PresetID("custom") &&
		!got.StrictTDD &&
		got.RDDMode == "off" &&
		reflect.DeepEqual(got.InstalledAgents, []string{"claude-code"}) &&
		len(got.Components) == 0 &&
		len(got.Skills) == 0
	if !persisted {
		t.Fatalf("persisted selection = %#v, execute err = %v, read err = %v", got, result.Err, readErr)
	}

	raw, err := os.ReadFile(state.Path(home))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte(`"strict_tdd"`)) {
		t.Fatalf("retired strict_tdd persisted: %s", raw)
	}
}

func TestTUIExecutePreservesUnrelatedState(t *testing.T) {
	home := t.TempDir()
	setupMockHome(t, home)
	lastCheck := time.Now().UTC().Add(-time.Hour)
	if err := state.Write(home, state.InstallState{
		InstalledAgents:    []string{"claude-code"},
		ManagedAssetDigest: "existing-writer",
		LastUpdateCheck:    &lastCheck,
		PendingSync:        true,
		RDDMode:            "off",
	}); err != nil {
		t.Fatal(err)
	}

	if result := k9TUIExecute(k9ClaudeOnlySelection(), planner.ResolvedPlan{}); result.Err != nil {
		t.Fatalf("tuiExecute() error = %v", result.Err)
	}

	got, err := state.Read(home)
	if err != nil {
		t.Fatal(err)
	}
	preserved := got.ManagedAssetDigest == "existing-writer" &&
		got.LastUpdateCheck != nil && got.LastUpdateCheck.Equal(lastCheck) &&
		got.PendingSync &&
		got.RDDMode == "off"
	if !preserved {
		t.Fatalf("unrelated state was not preserved: %#v", got)
	}
}

func TestTUIExecutePreservesConcurrentCLIStateMutation(t *testing.T) {
	home := t.TempDir()
	// Build before redirecting HOME so the toolchain keeps its own caches.
	candidate := k9BuildCandidate(t)
	setupMockHome(t, home)

	initialRecordedAt := time.Now().UTC().Add(-time.Hour)
	if err := state.Write(home, state.InstallState{RDDMode: "off", RDDModeRecordedAt: &initialRecordedAt}); err != nil {
		t.Fatalf("state.Write: %v", err)
	}

	// Hold the TUI at its final state publication until the contended CLI
	// run has been observed.
	reached := make(chan struct{})
	release := make(chan struct{})
	var reachedOnce, releaseOnce sync.Once
	releasePublication := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(releasePublication)
	k9Swap(t, &appStateWriteReconciled, func(homeDir string, installState state.InstallState) error {
		reachedOnce.Do(func() { close(reached) })
		<-release
		return state.WriteReconciled(homeDir, installState)
	})

	finished := make(chan pipeline.ExecutionResult, 1)
	go func() {
		finished <- k9TUIExecute(k9ClaudeOnlySelection(), planner.ResolvedPlan{})
	}()

	select {
	case <-reached:
	case <-time.After(10 * time.Second):
		t.Fatal("TUI did not reach final state publication")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	enableReviewMode := func() ([]byte, error) {
		cmd := exec.CommandContext(ctx, candidate, "review", "mode", "enable", "--scope", "global")
		cmd.Env = append(os.Environ(), "HOME="+home, "USERPROFILE="+home)
		return cmd.CombinedOutput()
	}

	if out, err := enableReviewMode(); err == nil {
		t.Fatalf("candidate review mode enable succeeded while TUI owned the install-state transaction:\n%s", out)
	}

	contended, err := state.Read(home)
	if err != nil {
		t.Fatalf("read state after contended candidate review mode enable: %v", err)
	}
	if contended.RDDMode != "off" || contended.RDDModeRecordedAt == nil || !contended.RDDModeRecordedAt.Equal(initialRecordedAt) {
		t.Fatalf("contended candidate review mode enable changed persisted state: %#v", contended)
	}

	releasePublication()
	select {
	case result := <-finished:
		if result.Err != nil {
			t.Fatalf("tuiExecute() error = %v", result.Err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("TUI did not finish final state publication")
	}

	if out, err := enableReviewMode(); err != nil {
		t.Fatalf("candidate review mode enable retry failed: %v\n%s", err, out)
	}

	final, err := state.Read(home)
	if err != nil {
		t.Fatalf("read final install state: %v", err)
	}
	merged := final.RDDMode == "on" &&
		final.RDDModeRecordedAt != nil && final.RDDModeRecordedAt.After(initialRecordedAt) &&
		final.SelectionConfigured &&
		final.Preset == model.PresetID("custom") &&
		reflect.DeepEqual(final.InstalledAgents, []string{"claude-code"})
	if !merged {
		t.Fatalf("final install state lost retried CLI review-mode mutation or TUI-owned fields: %#v", final)
	}
}

// k9ClaudeGuidance is the managed Claude guidance file under home.
func k9ClaudeGuidance(home string) string {
	return filepath.Join(home, ".claude", "CLAUDE.md")
}

// k9ClaudeInstall is a TUI install of Claude Code with no community tools.
func k9ClaudeInstall() pipeline.ExecutionResult {
	return k9TUIExecute(
		model.Selection{Agents: []model.AgentID{model.AgentClaudeCode}, CommunityTools: []model.CommunityToolID{}},
		planner.ResolvedPlan{Agents: []model.AgentID{model.AgentClaudeCode}},
	)
}

func TestTUIExecuteReturnsStatePersistenceFailure(t *testing.T) {
	home := t.TempDir()
	setupMockHome(t, home)
	if err := state.Write(home, state.InstallState{}); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(state.Path(home))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadFile(k9ClaudeGuidance(home)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("pre-install config read error = %v, want absent", err)
	}
	target := k9SymlinkState(t, home)

	result := k9ClaudeInstall()
	if result.Err == nil || !strings.Contains(result.Err.Error(), "persist install state") {
		t.Fatalf("tuiExecute() error = %v, want state persistence failure", result.Err)
	}
	if _, err := os.ReadFile(k9ClaudeGuidance(home)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("config after failed TUI install read error = %v, want absent", err)
	}
	after, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after, before) {
		t.Fatalf("state after failed TUI install changed:\n got %s\nwant %s", after, before)
	}
}

func TestTUIExecuteRollsBackOnMalformedState(t *testing.T) {
	home := t.TempDir()
	setupMockHome(t, home)
	const malformed = "{not valid json"
	path := state.Path(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(path, []byte(malformed), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	result := k9ClaudeInstall()
	if result.Err == nil || !strings.Contains(result.Err.Error(), "read persisted install state") {
		t.Fatalf("tuiExecute() error = %v, want state read failure", result.Err)
	}
	if _, err := os.Stat(k9ClaudeGuidance(home)); !os.IsNotExist(err) {
		t.Fatalf("Claude guidance after failed TUI install stat error = %v, want absent", err)
	}
	if got, _ := os.ReadFile(path); string(got) != malformed {
		t.Fatalf("state after failed TUI install = %q, want original malformed content %q", got, malformed)
	}
}
