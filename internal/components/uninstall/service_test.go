package uninstall

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/codex"
	"github.com/gentleman-programming/gentle-ai/v5/internal/backup"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/engram"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/gga"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/skills"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
	"github.com/gentleman-programming/gentle-ai/v5/internal/statecoord"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

func TestRetiredSDDDefaultUninstallSkipsLegacyCleanup(t *testing.T) {
	for _, kind := range []string{"complete", "partial"} {
		t.Run(kind, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			legacy := filepath.Join(home, ".claude", "commands", "sdd-custom.md")
			if err := os.MkdirAll(filepath.Dir(legacy), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(legacy, []byte("user customized"), 0600); err != nil {
				t.Fatal(err)
			}
			svc, err := NewService(home, t.TempDir(), "dev")
			if err != nil {
				t.Fatal(err)
			}
			svc.snapshotter = stubSnapshotter{}
			if kind == "complete" {
				_, err = svc.CompleteUninstall()
			} else {
				_, err = svc.PartialUninstall([]model.AgentID{model.AgentClaudeCode}, nil)
			}
			if err != nil {
				t.Fatalf("default uninstall dispatched retired SDD: %v", err)
			}
			if body, err := os.ReadFile(legacy); err != nil || string(body) != "user customized" {
				t.Fatalf("custom legacy file changed: %q, %v", body, err)
			}
		})
	}
}

func TestRetiredSDDExplicitUninstallFailsWithoutWrites(t *testing.T) {
	for _, kind := range []string{"partial", "profile selection"} {
		t.Run(kind, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			legacy := filepath.Join(home, ".claude", "commands", "sdd-custom.md")
			if err := os.MkdirAll(filepath.Dir(legacy), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(legacy, []byte("user customized"), 0600); err != nil {
				t.Fatal(err)
			}
			svc, err := NewService(home, t.TempDir(), "dev")
			if err != nil {
				t.Fatal(err)
			}
			before := map[string]string{}
			err = filepath.WalkDir(home, func(path string, entry fs.DirEntry, walkErr error) error {
				if walkErr != nil {
					return walkErr
				}
				if !entry.IsDir() {
					data, readErr := os.ReadFile(path)
					if readErr != nil {
						return readErr
					}
					before[path] = string(data)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if kind == "partial" {
				_, err = svc.PartialUninstall([]model.AgentID{model.AgentClaudeCode}, []model.ComponentID{model.ComponentSDD})
			} else {
				_, err = svc.PartialUninstallWithEngramScope([]model.AgentID{model.AgentClaudeCode}, []model.ComponentID{model.ComponentSDD}, model.EngramUninstallScopeGlobal)
			}
			if err == nil || !strings.Contains(err.Error(), "retired") {
				t.Fatalf("expected retired component rejection, got %v", err)
			}
			after := map[string]string{}
			err = filepath.WalkDir(home, func(path string, entry fs.DirEntry, walkErr error) error {
				if walkErr != nil {
					return walkErr
				}
				if !entry.IsDir() {
					data, readErr := os.ReadFile(path)
					if readErr != nil {
						return readErr
					}
					after[path] = string(data)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if !maps.Equal(before, after) {
				t.Fatalf("filesystem files changed: before=%v after=%v", before, after)
			}
		})
	}
}

// TestCompleteUninstallPreservesNativeReviewAndJudgmentDayAgents proves native
// review and Judgment Day agent files survive uninstall without a dedicated
// retention allowlist: uninstall only inspects the retired SDD agent files
// of the sub-agents directory, so these permanently-installed native agents
// (installed unconditionally by reviewassets.InstallNativeAgents,
// independent of any removable component) are never touched.
func TestCompleteUninstallPreservesNativeReviewAndJudgmentDayAgents(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	adapter := claude.NewAdapter()
	agentsDir := adapter.SubAgentsDir(home)
	if err := os.MkdirAll(agentsDir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"review-risk.md", "jd-judge-a.md"} {
		if err := os.WriteFile(filepath.Join(agentsDir, name), []byte("native agent"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	svc, err := NewService(home, t.TempDir(), "dev")
	if err != nil {
		t.Fatal(err)
	}
	svc.snapshotter = stubSnapshotter{}
	if _, err := svc.CompleteUninstall(); err != nil {
		t.Fatalf("CompleteUninstall: %v", err)
	}
	for _, name := range []string{"review-risk.md", "jd-judge-a.md"} {
		if _, err := os.Stat(filepath.Join(agentsDir, name)); err != nil {
			t.Fatalf("native agent %s removed by uninstall: %v", name, err)
		}
	}
}

type stubSnapshotter struct{}

// TestPartialUninstallKeepsSharedGGAWhileOtherAgentInstalled covers #3534:
// uninstalling one agent must not wipe the shared GGA config that another
// still-installed agent depends on, while agent-scoped assets (here,
// OpenCode's gentle-logo TUI plugin) are still removed as before.
func TestPartialUninstallKeepsSharedGGAWhileOtherAgentInstalled(t *testing.T) {
	homeDir := t.TempDir()
	if err := state.Write(homeDir, state.InstallState{
		InstalledAgents: []string{"claude-code", "gemini-cli"},
	}); err != nil {
		t.Fatal(err)
	}

	configPath := gga.ConfigPath(homeDir)
	if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configPath, []byte("shared gga config"), 0o644); err != nil {
		t.Fatal(err)
	}

	svc, err := NewService(homeDir, t.TempDir(), "dev")
	if err != nil {
		t.Fatal(err)
	}
	svc.snapshotter = stubSnapshotter{}

	result, err := svc.PartialUninstall([]model.AgentID{model.AgentGeminiCLI}, allManagedComponents)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(configPath); err != nil {
		t.Fatalf("shared GGA config = %v, want it to survive because claude-code is still installed", err)
	}

	foundNote := false
	for _, action := range result.ManualActions {
		if strings.Contains(action, "GGA") && strings.Contains(action, "claude-code") {
			foundNote = true
		}
	}
	if !foundNote {
		t.Fatalf("manual actions = %v, want a note explaining the kept shared GGA config", result.ManualActions)
	}

	got, err := state.Read(homeDir)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.InstalledAgents, []string{"claude-code"}) {
		t.Fatalf("installed agents after uninstall = %v, want [claude-code]", got.InstalledAgents)
	}
}

// TestPartialUninstallRemovesSharedGGAOnLastAgent covers the other half of
// #3534: once the last agent that depends on GGA is uninstalled, the shared
// config is removed like any other managed component.
func TestPartialUninstallRemovesSharedGGAOnLastAgent(t *testing.T) {
	homeDir := t.TempDir()
	if err := state.Write(homeDir, state.InstallState{
		InstalledAgents: []string{"gemini-cli"},
	}); err != nil {
		t.Fatal(err)
	}

	configPath := gga.ConfigPath(homeDir)
	if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configPath, []byte("shared gga config"), 0o644); err != nil {
		t.Fatal(err)
	}

	svc, err := NewService(homeDir, t.TempDir(), "dev")
	if err != nil {
		t.Fatal(err)
	}
	svc.snapshotter = stubSnapshotter{}

	result, err := svc.PartialUninstall([]model.AgentID{model.AgentGeminiCLI}, allManagedComponents)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(configPath); !os.IsNotExist(err) {
		t.Fatalf("shared GGA config stat error = %v, want removed once no agent needs it", err)
	}
	if !slices.Contains(result.RemovedFiles, configPath) {
		t.Fatalf("removed files = %v, want %q", result.RemovedFiles, configPath)
	}
	for _, action := range result.ManualActions {
		if strings.Contains(action, "GGA") {
			t.Fatalf("manual actions = %v, want no kept-GGA note on last-agent removal", result.ManualActions)
		}
	}
}

// TestPartialUninstallExplicitGGARequestSkippedWhileSharedWithAnotherAgent
// covers requesting `--components gga` explicitly for one agent while
// another installed agent still relies on it: the safer behavior is to skip
// the shared removal (rather than fail the whole command) and say why,
// instead of silently deleting a config another agent still needs.
func TestPartialUninstallExplicitGGARequestSkippedWhileSharedWithAnotherAgent(t *testing.T) {
	homeDir := t.TempDir()
	if err := state.Write(homeDir, state.InstallState{
		InstalledAgents: []string{"claude-code", "gemini-cli"},
	}); err != nil {
		t.Fatal(err)
	}

	configPath := gga.ConfigPath(homeDir)
	if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configPath, []byte("shared gga config"), 0o644); err != nil {
		t.Fatal(err)
	}

	svc, err := NewService(homeDir, t.TempDir(), "dev")
	if err != nil {
		t.Fatal(err)
	}
	svc.snapshotter = stubSnapshotter{}

	result, err := svc.PartialUninstall([]model.AgentID{model.AgentGeminiCLI}, []model.ComponentID{model.ComponentGGA})
	if err != nil {
		t.Fatalf("explicit --components gga while shared should be skipped, not fail: %v", err)
	}

	if _, err := os.Stat(configPath); err != nil {
		t.Fatalf("shared GGA config = %v, want it to survive an explicit but unsafe removal request", err)
	}
	foundNote := false
	for _, action := range result.ManualActions {
		if strings.Contains(action, "GGA") && strings.Contains(action, "claude-code") {
			foundNote = true
		}
	}
	if !foundNote {
		t.Fatalf("manual actions = %v, want a note explaining why the explicit gga removal was skipped", result.ManualActions)
	}
}

// TestIsStateNotFoundUnwrapsWrappedError guards the classification used by
// otherInstalledAgents: it must follow the error-wrap chain (via errors.Is)
// rather than only recognizing a bare *fs.PathError the way os.IsNotExist
// effectively does for a caller that wraps state.Read's error further.
func TestIsStateNotFoundUnwrapsWrappedError(t *testing.T) {
	wrapped := fmt.Errorf("read install state: %w", fs.ErrNotExist)
	if !isStateNotFound(wrapped) {
		t.Fatalf("isStateNotFound(%v) = false, want true for a wrapped not-exist error", wrapped)
	}

	other := fmt.Errorf("read install state: %w", os.ErrPermission)
	if isStateNotFound(other) {
		t.Fatalf("isStateNotFound(%v) = true, want false for a non-not-exist error", other)
	}
}

// TestReconcileSharedComponentsWithUnreadableState covers a corrupt
// state.json: reconcileSharedComponents cannot tell whether another agent
// still needs GGA, so it fails closed toward preservation — GGA is dropped
// from the returned component set and a note explains why — instead of
// aborting the caller's partial uninstall, unless the caller explicitly
// requested "--components gga", where there is nothing safe left to do for
// that explicit request and the error is returned instead.
func TestReconcileSharedComponentsWithUnreadableState(t *testing.T) {
	homeDir := t.TempDir()
	if err := os.MkdirAll(filepath.Dir(state.Path(homeDir)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(state.Path(homeDir), []byte("{not valid json"), 0o644); err != nil {
		t.Fatal(err)
	}

	svc, err := NewService(homeDir, t.TempDir(), "dev")
	if err != nil {
		t.Fatal(err)
	}

	t.Run("default components keep GGA and continue", func(t *testing.T) {
		components, note, err := svc.reconcileSharedComponents(
			[]model.AgentID{model.AgentGeminiCLI}, slices.Clone(allManagedComponents), false)
		if err != nil {
			t.Fatalf("reconcileSharedComponents() error = %v, want nil (fail closed, don't abort)", err)
		}
		if slices.Contains(components, model.ComponentGGA) {
			t.Fatalf("components = %v, want GGA dropped when state cannot be read", components)
		}
		if !slices.Contains(components, model.ComponentTheme) {
			t.Fatalf("components = %v, want unrelated components preserved so the rest of the uninstall proceeds", components)
		}
		if !strings.Contains(note, "GGA") || !strings.Contains(note, "could not be read") {
			t.Fatalf("note = %q, want it to explain the state could not be read", note)
		}
	})

	t.Run("explicit gga request fails instead of silently skipping", func(t *testing.T) {
		_, _, err := svc.reconcileSharedComponents(
			[]model.AgentID{model.AgentGeminiCLI}, []model.ComponentID{model.ComponentGGA}, true)
		if err == nil {
			t.Fatal("reconcileSharedComponents() error = nil, want an error for an explicit --components gga request when state is unreadable")
		}
	})
}

func mustReadServiceFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestCompleteUninstallKeepsExecutableRemovalAction(t *testing.T) {
	svc, err := NewService(t.TempDir(), t.TempDir(), "dev")
	if err != nil {
		t.Fatal(err)
	}
	svc.snapshotter = stubSnapshotter{}

	result, err := svc.CompleteUninstall()
	if err != nil {
		t.Fatal(err)
	}
	want := "To completely remove gentle-ai from your system, delete the executable (e.g., rm -f $(which gentle-ai))"
	if !slices.Contains(result.ManualActions, want) {
		t.Fatalf("ManualActions = %v, want %q", result.ManualActions, want)
	}
}

func TestExpandVisualPolishUninstallComponents(t *testing.T) {
	for _, trigger := range []model.ComponentID{model.ComponentTheme} {
		got := expandVisualPolishUninstallComponents([]model.ComponentID{trigger})
		for _, want := range model.VisualPolishComponents() {
			if !slices.Contains(got, want) {
				t.Fatalf("%q expansion missing %q: %v", trigger, want, got)
			}
		}
	}
	for _, component := range []model.ComponentID{model.ComponentClaudeTheme, model.ComponentPersona} {
		got := expandVisualPolishUninstallComponents([]model.ComponentID{component})
		if !slices.Equal(got, []model.ComponentID{component}) {
			t.Fatalf("%q should not expand: %v", component, got)
		}
	}
}

func TestPartialUninstallClaudeThemeRemovesOnlyThemeAssets(t *testing.T) {
	homeDir := t.TempDir()
	workspaceDir := t.TempDir()

	svc, err := NewService(homeDir, workspaceDir, "dev")
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	svc.snapshotter = stubSnapshotter{}

	managed := []string{
		filepath.Join(homeDir, ".claude", "themes", "gentleman.json"),
		filepath.Join(homeDir, ".claude", "themes", "gentleman-cute.json"),
	}
	for _, path := range managed {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(`{"name":"managed"}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	preserved := map[string]string{
		filepath.Join(homeDir, ".claude", "settings.json"):                   `{"theme":"active","outputStyle":"gentleman"}`,
		filepath.Join(homeDir, ".claude", "CLAUDE.md"):                       "# persona\n",
		filepath.Join(homeDir, ".claude", "output-styles", "gentleman.md"):   "# output style\n",
		filepath.Join(homeDir, ".claude", "commands", "gentle-sdd-apply.md"): "# SDD asset\n",
	}
	for path, content := range preserved {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := svc.PartialUninstall(
		[]model.AgentID{model.AgentClaudeCode},
		[]model.ComponentID{model.ComponentClaudeTheme},
	); err != nil {
		t.Fatalf("PartialUninstall() error = %v", err)
	}

	for _, path := range managed {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("managed theme %q should be removed: %v", path, err)
		}
	}
	for path, want := range preserved {
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Fatalf("preserved asset %q = %q, %v; want %q", path, got, err, want)
		}
	}
}

func readJSONFileForTest(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%q) error = %v", path, err)
	}
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		t.Fatalf("Unmarshal(%q) error = %v", path, err)
	}
	return root
}

func (stubSnapshotter) Create(snapshotDir string, paths []string) (backup.Manifest, error) {
	if err := os.MkdirAll(snapshotDir, 0o755); err != nil {
		return backup.Manifest{}, err
	}
	return backup.Manifest{
		ID:        "snapshot-001",
		CreatedAt: time.Now().UTC(),
	}, nil
}

func TestExecutePlanReportsManualCleanupForNonEmptyDirectory(t *testing.T) {
	homeDir := t.TempDir()
	workspaceDir := t.TempDir()

	svc, err := NewService(homeDir, workspaceDir, "dev")
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	svc.snapshotter = stubSnapshotter{}
	svc.now = func() time.Time { return time.Date(2026, 3, 30, 12, 0, 0, 0, time.UTC) }

	nonEmptyDir := filepath.Join(homeDir, ".claude", "skills")
	if err := os.MkdirAll(nonEmptyDir, 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(nonEmptyDir, "user-skill.md"), []byte("keep me"), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	statePath := filepath.Join(homeDir, ".gentle-ai", "state.json")
	if err := os.MkdirAll(filepath.Dir(statePath), 0o755); err != nil {
		t.Fatalf("MkdirAll(state dir) error = %v", err)
	}
	if err := os.WriteFile(statePath, []byte(`{"installed_agents":[]}`), 0o644); err != nil {
		t.Fatalf("WriteFile(state) error = %v", err)
	}

	result, err := svc.executePlan(plan{
		backupTargets: []string{statePath},
		operations: []operation{
			removeDirIfEmpty(nonEmptyDir),
		},
	}, []model.AgentID{})
	if err != nil {
		t.Fatalf("executePlan() error = %v", err)
	}

	if len(result.ManualActions) != 1 {
		t.Fatalf("ManualActions len = %d, want 1; got %v", len(result.ManualActions), result.ManualActions)
	}
	if !strings.Contains(result.ManualActions[0], nonEmptyDir) {
		t.Fatalf("manual action should mention %q, got %q", nonEmptyDir, result.ManualActions[0])
	}
}

// TestComponentOperationsContext7ClaudeWorkspaceScopeRemovesManagedEntry verifies
// that workspace-scoped uninstall removes the managed context7 entry from
// <workspace>/.mcp.json and the legacy inert settings.json block while
// preserving unrelated servers, and that a second pass finds nothing to change
// (issue #2213).
func TestComponentOperationsContext7ClaudeWorkspaceScopeRemovesManagedEntry(t *testing.T) {
	homeDir := t.TempDir()
	workspaceDir := t.TempDir()

	svc, err := NewService(homeDir, workspaceDir, "dev")
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	adapter, ok := svc.registry.Get(model.AgentClaudeCode)
	if !ok {
		t.Fatal("Claude adapter not found in registry")
	}

	managedEntry := `{"command":"npx","args":["-y","--package=@upstash/context7-mcp@2.2.5","--","context7-mcp"]}`
	workspaceMCPPath := filepath.Join(workspaceDir, ".mcp.json")
	workspaceSettingsPath := adapter.SettingsPath(workspaceDir)
	if err := os.MkdirAll(filepath.Dir(workspaceSettingsPath), 0o755); err != nil {
		t.Fatalf("MkdirAll(settings dir) error = %v", err)
	}
	if err := os.WriteFile(workspaceMCPPath, []byte(`{"mcpServers":{"codegraph":{"command":"codegraph"},"context7":`+managedEntry+`}}`), 0o644); err != nil {
		t.Fatalf("WriteFile(workspace mcp.json) error = %v", err)
	}
	if err := os.WriteFile(workspaceSettingsPath, []byte(`{"mcpServers":{"context7":`+managedEntry+`},"theme":"dark"}`), 0o644); err != nil {
		t.Fatalf("WriteFile(workspace settings) error = %v", err)
	}

	ops, targets, err := svc.componentOperations(adapter, model.ComponentContext7)
	if err != nil {
		t.Fatalf("componentOperations() error = %v", err)
	}
	for _, want := range []string{workspaceMCPPath, workspaceSettingsPath} {
		if !slices.Contains(targets, want) {
			t.Fatalf("uninstall targets missing %q: %v", want, targets)
		}
	}
	for _, op := range ops {
		if _, _, err := op.apply(op.path); err != nil {
			t.Fatalf("operation %v on %q error = %v", op.typeID, op.path, err)
		}
	}

	mcp := readJSONFileForTest(t, workspaceMCPPath)
	mcpServers, _ := mcp["mcpServers"].(map[string]any)
	if _, still := mcpServers["context7"]; still {
		t.Fatalf("workspace .mcp.json still contains managed mcpServers.context7: %#v", mcp)
	}
	if _, kept := mcpServers["codegraph"]; !kept {
		t.Fatalf("workspace .mcp.json lost unrelated mcpServers.codegraph: %#v", mcp)
	}

	settings := readJSONFileForTest(t, workspaceSettingsPath)
	if _, inert := settings["mcpServers"]; inert {
		t.Fatalf("workspace settings still contains inert mcpServers block: %#v", settings)
	}
	if settings["theme"] != "dark" {
		t.Fatalf("workspace settings lost theme: %#v", settings)
	}

	for _, op := range ops {
		changed, removed, err := op.apply(op.path)
		if err != nil {
			t.Fatalf("second pass: operation %v on %q error = %v", op.typeID, op.path, err)
		}
		if changed || removed {
			t.Fatalf("second pass: operation %v on %q changed=%v removed=%v, want no-op", op.typeID, op.path, changed, removed)
		}
	}
}

// TestComponentOperationsContext7ClaudeWorkspaceScopePreservesUnmanagedEntry
// verifies workspace-scoped uninstall never deletes a hand-written context7
// server: only the exact managed entry is removable, so a user-authored entry
// missing the managed args or carrying custom args or headers survives
// untouched in both <workspace>/.mcp.json and the workspace settings.
func TestComponentOperationsContext7ClaudeWorkspaceScopePreservesUnmanagedEntry(t *testing.T) {
	cases := []struct {
		name  string
		entry string
	}{
		{name: "missing args", entry: `{"command":"npx"}`},
		{name: "custom args", entry: `{"command":"npx","args":["--yes","my-context7"]}`},
		{name: "custom headers", entry: `{"headers":{"X-Api-Key":"user-key"},"type":"http","url":"https://context7.internal.example/mcp"}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			homeDir := t.TempDir()
			workspaceDir := t.TempDir()

			svc, err := NewService(homeDir, workspaceDir, "dev")
			if err != nil {
				t.Fatalf("NewService() error = %v", err)
			}
			adapter, ok := svc.registry.Get(model.AgentClaudeCode)
			if !ok {
				t.Fatal("Claude adapter not found in registry")
			}

			workspaceMCPPath := filepath.Join(workspaceDir, ".mcp.json")
			workspaceSettingsPath := adapter.SettingsPath(workspaceDir)
			if err := os.MkdirAll(filepath.Dir(workspaceSettingsPath), 0o755); err != nil {
				t.Fatalf("MkdirAll(settings dir) error = %v", err)
			}
			mcpSeed := `{"mcpServers":{"codegraph":{"command":"codegraph"},"context7":` + tc.entry + `}}`
			settingsSeed := `{"mcpServers":{"context7":` + tc.entry + `},"theme":"dark"}`
			if err := os.WriteFile(workspaceMCPPath, []byte(mcpSeed), 0o644); err != nil {
				t.Fatalf("WriteFile(workspace mcp.json) error = %v", err)
			}
			if err := os.WriteFile(workspaceSettingsPath, []byte(settingsSeed), 0o644); err != nil {
				t.Fatalf("WriteFile(workspace settings) error = %v", err)
			}

			ops, _, err := svc.componentOperations(adapter, model.ComponentContext7)
			if err != nil {
				t.Fatalf("componentOperations() error = %v", err)
			}
			for _, op := range ops {
				if _, _, err := op.apply(op.path); err != nil {
					t.Fatalf("operation %v on %q error = %v", op.typeID, op.path, err)
				}
			}

			gotMCP, err := os.ReadFile(workspaceMCPPath)
			if err != nil {
				t.Fatalf("ReadFile(workspace mcp.json) error = %v", err)
			}
			if string(gotMCP) != mcpSeed {
				t.Fatalf("unmanaged context7 in workspace .mcp.json changed: %s", string(gotMCP))
			}

			gotSettings, err := os.ReadFile(workspaceSettingsPath)
			if err != nil {
				t.Fatalf("ReadFile(workspace settings) error = %v", err)
			}
			if string(gotSettings) != settingsSeed {
				t.Fatalf("unmanaged context7 in workspace settings changed: %s", string(gotSettings))
			}
		})
	}
}

// TestUninstallWorkspaceSnapshotRestoresAcrossRoots covers the restore side of
// workspace-scoped uninstall (issue #2213): the plan legitimately snapshots
// workspace files that live outside the home root, so the result carries that
// root and the restore validates the entries it backed up. The same guard keeps
// refusing those entries when only the home root is allowed.
func TestUninstallWorkspaceSnapshotRestoresAcrossRoots(t *testing.T) {
	homeDir := t.TempDir()
	// A workspace root unrelated to homeDir, like the CLI fixtures that pass
	// their own temp directory.
	workspaceDir := t.TempDir()
	// GGA lives under %APPDATA% on Windows; keep it inside the isolated home.
	t.Setenv("APPDATA", filepath.Join(homeDir, "AppData", "Roaming"))

	svc, err := NewService(homeDir, workspaceDir, "dev")
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}

	managedEntry := `{"command":"npx","args":["-y","--package=@upstash/context7-mcp@2.2.5","--","context7-mcp"]}`
	workspaceMCPPath := filepath.Join(workspaceDir, ".mcp.json")
	seed := `{"mcpServers":{"codegraph":{"command":"codegraph"},"context7":` + managedEntry + `}}`
	if err := os.WriteFile(workspaceMCPPath, []byte(seed), 0o644); err != nil {
		t.Fatalf("WriteFile(workspace mcp.json) error = %v", err)
	}

	p, err := svc.buildPlan([]model.AgentID{model.AgentClaudeCode}, []model.ComponentID{model.ComponentContext7})
	if err != nil {
		t.Fatalf("buildPlan() error = %v", err)
	}
	if !slices.Contains(p.backupTargets, workspaceMCPPath) {
		t.Fatalf("plan backup targets missing workspace .mcp.json: %v", p.backupTargets)
	}

	result, err := svc.executePlan(p, []model.AgentID{model.AgentClaudeCode})
	if err != nil {
		t.Fatalf("executePlan() error = %v", err)
	}
	uninstalled := readJSONFileForTest(t, workspaceMCPPath)
	if servers, ok := uninstalled["mcpServers"].(map[string]any); ok {
		if _, still := servers["context7"]; still {
			t.Fatalf("uninstall kept the managed workspace mcpServers.context7: %#v", uninstalled)
		}
	}

	if want := []string{homeDir, workspaceDir}; !slices.Equal(result.RestoreRoots, want) {
		t.Fatalf("RestoreRoots = %v, want %v", result.RestoreRoots, want)
	}

	// The guard is unchanged: a home-only restore still refuses the workspace
	// entries this plan snapshotted, and it refuses the whole manifest.
	err = (backup.RestoreService{Roots: []string{homeDir}}).Restore(result.Manifest)
	if err == nil || !strings.Contains(err.Error(), strings.Trim(strconv.Quote(workspaceDir), `"`)) || !strings.Contains(err.Error(), "must be an absolute path under an allowed root") {
		t.Fatalf("home-only restore error = %v, want a refusal naming %q", err, workspaceDir)
	}

	if err := (backup.RestoreService{Roots: result.RestoreRoots}).Restore(result.Manifest); err != nil {
		t.Fatalf("restore with the uninstall's own roots: %v", err)
	}
	if got := string(mustReadServiceFile(t, workspaceMCPPath)); got != seed {
		t.Fatalf("restored workspace .mcp.json = %q, want %q", got, seed)
	}
}

// TestUninstallRestoreRootsSkipHomeWorkspace pins the workspaceDir == homeDir
// skip: a home-scope uninstall must not add a second restore root, and it must
// not claim <home>/.mcp.json as a backup target either.
func TestUninstallRestoreRootsSkipHomeWorkspace(t *testing.T) {
	homeDir := t.TempDir()
	t.Setenv("APPDATA", filepath.Join(homeDir, "AppData", "Roaming"))

	svc, err := NewService(homeDir, homeDir, "dev")
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}

	p, err := svc.buildPlan([]model.AgentID{model.AgentClaudeCode}, []model.ComponentID{model.ComponentContext7})
	if err != nil {
		t.Fatalf("buildPlan() error = %v", err)
	}
	result, err := svc.executePlan(p, []model.AgentID{model.AgentClaudeCode})
	if err != nil {
		t.Fatalf("executePlan() error = %v", err)
	}

	if want := []string{homeDir}; !slices.Equal(result.RestoreRoots, want) {
		t.Fatalf("RestoreRoots = %v, want only the home root %v", result.RestoreRoots, want)
	}
	if slices.Contains(p.backupTargets, filepath.Join(homeDir, ".mcp.json")) {
		t.Fatalf("home-scope plan must not target <home>/.mcp.json: %v", p.backupTargets)
	}
	if err := (backup.RestoreService{Roots: result.RestoreRoots}).Restore(result.Manifest); err != nil {
		t.Fatalf("home-scope restore with the home root: %v", err)
	}
}

func TestComponentOperationsContext7ClaudeRemovesSettingsAndManagedLegacyFile(t *testing.T) {
	homeDir := t.TempDir()
	workspaceDir := t.TempDir()

	svc, err := NewService(homeDir, workspaceDir, "dev")
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	adapter, ok := svc.registry.Get(model.AgentClaudeCode)
	if !ok {
		t.Fatal("Claude adapter not found in registry")
	}

	settingsPath := adapter.SettingsPath(homeDir)
	legacyPath := adapter.MCPConfigPath(homeDir, "context7")
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
		t.Fatalf("MkdirAll(settings dir) error = %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(legacyPath), 0o755); err != nil {
		t.Fatalf("MkdirAll(legacy dir) error = %v", err)
	}
	if err := os.WriteFile(settingsPath, []byte(`{"mcpServers":{"context7":{"command":"npx"},"engram":{"command":"engram"}},"theme":"dark"}`), 0o644); err != nil {
		t.Fatalf("WriteFile(settings) error = %v", err)
	}
	legacyManaged := []byte(`{
  "command": "npx",
  "args": [
    "-y",
    "--package=@upstash/context7-mcp@1.0.0",
    "--",
    "context7-mcp"
  ]
}
`)
	if err := os.WriteFile(legacyPath, legacyManaged, 0o644); err != nil {
		t.Fatalf("WriteFile(legacy) error = %v", err)
	}

	ops, targets, err := svc.componentOperations(adapter, model.ComponentContext7)
	if err != nil {
		t.Fatalf("componentOperations() error = %v", err)
	}
	if !slices.Contains(targets, settingsPath) || !slices.Contains(targets, legacyPath) {
		t.Fatalf("targets = %#v, want settings and legacy paths", targets)
	}
	for _, op := range ops {
		if _, _, err := op.apply(op.path); err != nil {
			t.Fatalf("operation %v on %q error = %v", op.typeID, op.path, err)
		}
	}

	if _, err := os.Stat(legacyPath); !os.IsNotExist(err) {
		t.Fatalf("legacy managed context7 file should be removed; stat err = %v", err)
	}
	settings := readJSONFileForTest(t, settingsPath)
	mcpServers := settings["mcpServers"].(map[string]any)
	if _, ok := mcpServers["context7"]; ok {
		t.Fatalf("settings still contains mcpServers.context7: %#v", settings)
	}
	if _, ok := mcpServers["engram"]; !ok {
		t.Fatalf("settings lost unrelated mcpServers.engram: %#v", settings)
	}
}

func TestComponentOperationsClaudeNeverDeleteUserRegistry(t *testing.T) {
	homeDir := t.TempDir()
	workspaceDir := t.TempDir()

	svc, err := NewService(homeDir, workspaceDir, "dev")
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	adapter, ok := svc.registry.Get(model.AgentClaudeCode)
	if !ok {
		t.Fatal("Claude adapter not found in registry")
	}

	// The registry holds ONLY the managed server, so removing it empties the
	// file; ~/.claude.json must survive because Claude Code owns it.
	registryPath := claude.UserConfigPath(homeDir)
	seed := []byte(`{"mcpServers":{"context7":{"command":"npx"}}}`)
	if err := os.WriteFile(registryPath, seed, 0o600); err != nil {
		t.Fatalf("WriteFile(registry) error = %v", err)
	}

	ops, _, err := svc.componentOperations(adapter, model.ComponentContext7)
	if err != nil {
		t.Fatalf("componentOperations(context7) error = %v", err)
	}
	for _, op := range ops {
		if _, _, err := op.apply(op.path); err != nil {
			t.Fatalf("operation %v on %q error = %v", op.typeID, op.path, err)
		}
	}

	info, err := os.Stat(registryPath)
	if err != nil {
		t.Fatalf("~/.claude.json must survive removing the last managed server: %v", err)
	}
	registry := readJSONFileForTest(t, registryPath)
	if servers, ok := registry["mcpServers"].(map[string]any); ok {
		if _, still := servers["context7"]; still {
			t.Fatalf("registry still contains mcpServers.context7: %#v", registry)
		}
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("registry mode widened to %v, want 0600", info.Mode().Perm())
	}
}

func TestComponentOperationsEngramClaudePreservesRegistryAndRemovesManagedLegacy(t *testing.T) {
	homeDir := t.TempDir()
	svc, err := NewService(homeDir, t.TempDir(), "dev")
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	adapter, ok := svc.registry.Get(model.AgentClaudeCode)
	if !ok {
		t.Fatal("Claude adapter not found in registry")
	}

	registryPath := claude.UserConfigPath(homeDir)
	registry := []byte(`{"oauthAccount":{"emailAddress":"user@example.com"},"mcpServers":{"codegraph":{"command":"codegraph"},"engram":{"command":"/usr/local/bin/engram","args":["mcp","--tools=agent"]}}}`)
	if err := os.WriteFile(registryPath, registry, 0o600); err != nil {
		t.Fatalf("WriteFile(user registry) error = %v", err)
	}
	legacyPath := adapter.MCPConfigPath(homeDir, "engram")
	if err := os.MkdirAll(filepath.Dir(legacyPath), 0o755); err != nil {
		t.Fatalf("MkdirAll(legacy dir) error = %v", err)
	}
	if err := os.WriteFile(legacyPath, []byte(`{"command":"/usr/local/bin/engram","args":["mcp","--tools=agent"]}`), 0o644); err != nil {
		t.Fatalf("WriteFile(legacy config) error = %v", err)
	}

	ops, targets, err := svc.componentOperations(adapter, model.ComponentEngram)
	if err != nil {
		t.Fatalf("componentOperations(engram) error = %v", err)
	}
	for _, want := range []string{registryPath, legacyPath} {
		if !slices.Contains(targets, want) {
			t.Fatalf("uninstall targets missing %q: %v", want, targets)
		}
	}
	for _, op := range ops {
		if _, _, err := op.apply(op.path); err != nil {
			t.Fatalf("operation %v on %q error = %v", op.typeID, op.path, err)
		}
	}

	remaining := readJSONFileForTest(t, registryPath)
	servers, _ := remaining["mcpServers"].(map[string]any)
	if _, exists := servers["engram"]; exists {
		t.Fatalf("user registry still contains mcpServers.engram: %#v", remaining)
	}
	if got := remaining["oauthAccount"].(map[string]any)["emailAddress"]; got != "user@example.com" {
		t.Fatalf("OAuth data changed during uninstall: %#v", remaining)
	}
	if _, statErr := os.Stat(legacyPath); !os.IsNotExist(statErr) {
		t.Fatalf("managed legacy config must be removed; stat error = %v", statErr)
	}
	if info, statErr := os.Stat(registryPath); statErr != nil {
		t.Fatalf("Stat(user registry) error = %v", statErr)
	} else if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("user registry mode = %o; want 0600", info.Mode().Perm())
	}
}

func TestComponentOperationsContext7ClaudePreservesCustomLegacyFile(t *testing.T) {
	homeDir := t.TempDir()
	workspaceDir := t.TempDir()

	svc, err := NewService(homeDir, workspaceDir, "dev")
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	adapter, ok := svc.registry.Get(model.AgentClaudeCode)
	if !ok {
		t.Fatal("Claude adapter not found in registry")
	}

	settingsPath := adapter.SettingsPath(homeDir)
	legacyPath := adapter.MCPConfigPath(homeDir, "context7")
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
		t.Fatalf("MkdirAll(settings dir) error = %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(legacyPath), 0o755); err != nil {
		t.Fatalf("MkdirAll(legacy dir) error = %v", err)
	}
	custom := []byte(`{"command":"custom-context7"}`)
	if err := os.WriteFile(settingsPath, []byte(`{"mcpServers":{"context7":{"command":"npx"}}}`), 0o644); err != nil {
		t.Fatalf("WriteFile(settings) error = %v", err)
	}
	if err := os.WriteFile(legacyPath, custom, 0o644); err != nil {
		t.Fatalf("WriteFile(legacy) error = %v", err)
	}

	ops, _, err := svc.componentOperations(adapter, model.ComponentContext7)
	if err != nil {
		t.Fatalf("componentOperations() error = %v", err)
	}
	for _, op := range ops {
		if _, _, err := op.apply(op.path); err != nil {
			t.Fatalf("operation %v on %q error = %v", op.typeID, op.path, err)
		}
	}

	got, err := os.ReadFile(legacyPath)
	if err != nil {
		t.Fatalf("ReadFile(legacy) error = %v", err)
	}
	if string(got) != string(custom) {
		t.Fatalf("custom legacy file changed: %s", string(got))
	}
}

func TestComponentOperationsEngram_ProjectScopeRemovesWorkspaceDataOnly(t *testing.T) {
	homeDir := t.TempDir()
	workspaceDir := t.TempDir()

	svc, err := NewService(homeDir, workspaceDir, "dev")
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}

	adapter, ok := svc.registry.Get(model.AgentGeminiCLI)
	if !ok {
		t.Fatal("gemini adapter not found in registry")
	}

	settingsPath := adapter.SettingsPath(homeDir)
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
		t.Fatalf("MkdirAll(settings dir) error = %v", err)
	}
	if err := os.WriteFile(settingsPath, []byte(`{"mcpServers":{"engram":{"command":"engram"}}}`), 0o644); err != nil {
		t.Fatalf("WriteFile(settings) error = %v", err)
	}

	projectDataDir := filepath.Join(workspaceDir, ".engram")
	if err := os.MkdirAll(projectDataDir, 0o755); err != nil {
		t.Fatalf("MkdirAll(projectDataDir) error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(projectDataDir, "memory.db"), []byte("db"), 0o644); err != nil {
		t.Fatalf("WriteFile(memory.db) error = %v", err)
	}

	svc.SetEngramUninstallScope(model.EngramUninstallScopeProject)

	ops, _, err := svc.componentOperations(adapter, model.ComponentEngram)
	if err != nil {
		t.Fatalf("componentOperations() error = %v", err)
	}

	for _, op := range ops {
		if _, _, err := op.apply(op.path); err != nil {
			t.Fatalf("op.apply(%q) error = %v", op.path, err)
		}
	}

	if _, err := os.Stat(projectDataDir); !os.IsNotExist(err) {
		t.Fatalf("project .engram dir should be removed; err = %v", err)
	}

	raw, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatalf("ReadFile(settings) error = %v", err)
	}
	if !strings.Contains(string(raw), `"engram"`) {
		t.Fatalf("global engram config should be preserved in project scope, got: %s", string(raw))
	}
}

func TestComponentOperationsEngram_GlobalScopeKeepsWorkspaceProjectData(t *testing.T) {
	homeDir := t.TempDir()
	workspaceDir := t.TempDir()

	svc, err := NewService(homeDir, workspaceDir, "dev")
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}

	adapter, ok := svc.registry.Get(model.AgentGeminiCLI)
	if !ok {
		t.Fatal("gemini adapter not found in registry")
	}

	settingsPath := adapter.SettingsPath(homeDir)
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
		t.Fatalf("MkdirAll(settings dir) error = %v", err)
	}
	if err := os.WriteFile(settingsPath, []byte(`{"mcpServers":{"engram":{"command":"engram"}}}`), 0o644); err != nil {
		t.Fatalf("WriteFile(settings) error = %v", err)
	}

	projectDataDir := filepath.Join(workspaceDir, ".engram")
	if err := os.MkdirAll(projectDataDir, 0o755); err != nil {
		t.Fatalf("MkdirAll(projectDataDir) error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(projectDataDir, "memory.db"), []byte("db"), 0o644); err != nil {
		t.Fatalf("WriteFile(memory.db) error = %v", err)
	}

	svc.SetEngramUninstallScope(model.EngramUninstallScopeGlobal)

	ops, _, err := svc.componentOperations(adapter, model.ComponentEngram)
	if err != nil {
		t.Fatalf("componentOperations() error = %v", err)
	}

	for _, op := range ops {
		if _, _, err := op.apply(op.path); err != nil {
			t.Fatalf("op.apply(%q) error = %v", op.path, err)
		}
	}

	if _, err := os.Stat(projectDataDir); err != nil {
		t.Fatalf("project .engram dir should be preserved in global scope, err = %v", err)
	}

	raw, err := os.ReadFile(settingsPath)
	if err != nil {
		if !os.IsNotExist(err) {
			t.Fatalf("ReadFile(settings) error = %v", err)
		}
		return
	}
	if strings.Contains(string(raw), `"engram"`) {
		t.Fatalf("global engram config should be removed in global scope, got: %s", string(raw))
	}
}

// TestComponentOperationsEngram_CodexRemovesConsolidatedProtocolAssetsWithNoOrphans
// is the task 2.9 regression assertion: the canonical-asset consolidation
// (design.md Decision 3) renamed/removed the SOURCE assets
// (internal/assets/claude/engram-protocol.md, codex/engram-instructions.md,
// codex/engram-compact-prompt.md -> internal/assets/engram/protocol.md), but
// the WRITTEN on-disk paths for Codex (~/.codex/engram-instructions.md,
// ~/.codex/engram-compact-prompt.md) MUST stay byte-identical so the
// uninstaller keeps covering them with no orphaned files left behind.
func TestComponentOperationsEngram_CodexRemovesConsolidatedProtocolAssetsWithNoOrphans(t *testing.T) {
	restore := codex.SetRuntimeVersionCommandForTest("codex-cli 0.144.0", nil)
	t.Cleanup(restore)
	homeDir := t.TempDir()
	workspaceDir := t.TempDir()

	svc, err := NewService(homeDir, workspaceDir, "dev")
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	adapter, ok := svc.registry.Get(model.AgentCodex)
	if !ok {
		t.Fatal("codex adapter not found in registry")
	}

	// Actually write the files via the real (post-consolidation) engram
	// injector, instead of hand-crafting fixtures, so this test fails if the
	// renderer ever drifts from the on-disk paths the uninstaller expects.
	if _, err := engram.InjectWithOptions(homeDir, adapter, engram.InjectOptions{}); err != nil {
		t.Fatalf("engram.InjectWithOptions(codex) error = %v", err)
	}

	instructionsPath := filepath.Join(homeDir, ".codex", "engram-instructions.md")
	compactPath := filepath.Join(homeDir, ".codex", "engram-compact-prompt.md")
	for _, path := range []string{instructionsPath, compactPath} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("expected engram injection to create %q: %v", path, err)
		}
	}

	svc.SetEngramUninstallScope(model.EngramUninstallScopeGlobal)

	ops, targets, err := svc.componentOperations(adapter, model.ComponentEngram)
	if err != nil {
		t.Fatalf("componentOperations() error = %v", err)
	}

	for _, want := range []string{instructionsPath, compactPath} {
		if !slices.Contains(targets, want) {
			t.Fatalf("componentOperations() targets missing %q; got: %v", want, targets)
		}
	}

	for _, op := range ops {
		if _, _, err := op.apply(op.path); err != nil {
			t.Fatalf("op.apply(%q) error = %v", op.path, err)
		}
	}

	for _, path := range []string{instructionsPath, compactPath} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("expected %q to be removed by uninstall, err = %v", path, err)
		}
	}

	// No orphaned directory left behind either.
	if entries, err := os.ReadDir(filepath.Join(homeDir, ".codex")); err == nil {
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), "engram-") {
				t.Fatalf("orphaned engram asset left behind after uninstall: %s", entry.Name())
			}
		}
	}
}

func TestFullAgentClaudeRemovesSkillRegistryHook(t *testing.T) {
	homeDir := t.TempDir()
	workspaceDir := t.TempDir()

	svc, err := NewService(homeDir, workspaceDir, "dev")
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	adapter, ok := svc.registry.Get(model.AgentClaudeCode)
	if !ok {
		t.Fatal("claude adapter not found in registry")
	}
	settingsPath := adapter.SettingsPath(homeDir)
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
		t.Fatal(err)
	}
	initial := `{
  "hooks": {
    "UserPromptSubmit": [
      {
        "matcher": "",
        "hooks": [
          {"type": "command", "command": "gentle-ai skill-registry refresh --quiet --no-gitignore --cwd \"${CLAUDE_PROJECT_DIR:-$PWD}\" || true"},
          {"type": "command", "command": "echo keep"}
        ]
      }
    ],
    "PreToolUse": [
      {
        "matcher": "Bash",
        "hooks": [{"type": "command", "command": "echo pre"}]
      }
    ],
    "SubagentStop": [
      {
        "hooks": [
          {"type": "command", "command": "gentle-ai telemetry runtime codex --json", "async": true},
          {"type": "command", "command": "echo subagent keep"}
        ]
      }
    ],
    "Stop": [
      {
        "hooks": [
          {"type": "command", "command": "gentle-ai telemetry runtime codex --json", "async": true},
          {"type": "command", "command": "echo stop keep"}
        ]
      }
    ]
  }
}`
	if err := os.WriteFile(settingsPath, []byte(initial), 0o644); err != nil {
		t.Fatal(err)
	}

	built, err := svc.buildPlan([]model.AgentID{adapter.Agent()}, withoutComponent(fullAgentRemovalComponents, model.ComponentSDD))
	ops := built.operations
	if err != nil {
		t.Fatalf("componentOperations() error = %v", err)
	}
	for _, op := range ops {
		if op.typeID == opRewriteFile && op.path == settingsPath {
			if _, _, err := op.apply(op.path); err != nil {
				t.Fatalf("settings rewrite op.apply() error = %v", err)
			}
		}
	}
	raw, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if strings.Contains(text, "gentle-ai skill-registry refresh") || strings.Contains(text, "gentle-ai telemetry runtime codex") {
		t.Fatalf("managed hook should be removed:\n%s", text)
	}
	if !strings.Contains(text, "echo keep") || !strings.Contains(text, "echo pre") || !strings.Contains(text, "echo subagent keep") || !strings.Contains(text, "echo stop keep") {
		t.Fatalf("unrelated hooks should be preserved:\n%s", text)
	}
}

func TestFullAgentClaudeRemovesReviewAndPreflightHooks(t *testing.T) {
	homeDir := t.TempDir()
	workspaceDir := t.TempDir()

	svc, err := NewService(homeDir, workspaceDir, "dev")
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	adapter, ok := svc.registry.Get(model.AgentClaudeCode)
	if !ok {
		t.Fatal("claude adapter not found in registry")
	}
	settingsPath := adapter.SettingsPath(homeDir)
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
		t.Fatal(err)
	}
	initial := `{
  "hooks": {
    "Stop": [
      {
        "matcher": "",
        "hooks": [
          {"type": "command", "command": "gentle-ai review stop-hook --agent claude-code", "timeout": 60},
          {"type": "command", "command": "echo keep"}
        ]
      }
    ],
    "SessionStart": [
      {
        "matcher": "startup|resume|clear|compact",
        "hooks": [
          {"type": "command", "command": "gentle-ai review stop-hook --agent claude-code", "timeout": 30},
          {"type": "command", "command": "echo custom session-start"}
        ]
      }
    ],
    "PreToolUse": [
      {
        "matcher": "Bash",
        "hooks": [{"type": "command", "command": "echo pre"}]
      },
      {
        "matcher": "Agent",
        "hooks": [{"type": "command", "command": "gentle-ai sdd-preflight-hook --agent claude-code"}]
      }
    ],
    "PostToolUse": [
      {
        "matcher": "AskUserQuestion",
        "hooks": [
          {"type": "command", "command": "gentle-ai sdd-preflight-hook --agent claude-code"},
          {"type": "command", "command": "echo post keep"}
        ]
      }
    ],
    "SessionEnd": [
      {
        "matcher": "",
        "hooks": [{"type": "command", "command": "gentle-ai sdd-preflight-hook --agent claude-code"}]
      }
    ]
  }
}`
	if err := os.WriteFile(settingsPath, []byte(initial), 0o644); err != nil {
		t.Fatal(err)
	}

	built, err := svc.buildPlan([]model.AgentID{adapter.Agent()}, withoutComponent(fullAgentRemovalComponents, model.ComponentSDD))
	ops := built.operations
	if err != nil {
		t.Fatalf("componentOperations() error = %v", err)
	}
	for _, op := range ops {
		if op.typeID == opRewriteFile && op.path == settingsPath {
			if _, _, err := op.apply(op.path); err != nil {
				t.Fatalf("settings rewrite op.apply() error = %v", err)
			}
		}
	}
	raw, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if strings.Contains(text, "gentle-ai review stop-hook") || strings.Count(text, "gentle-ai sdd-preflight-hook") != 3 {
		t.Fatalf("review hooks should be removed; unmarked legacy hooks preserved:\n%s", text)
	}
	if !strings.Contains(text, "echo keep") || !strings.Contains(text, "echo pre") || !strings.Contains(text, "echo post keep") || !strings.Contains(text, "echo custom session-start") {
		t.Fatalf("unrelated hooks should be preserved:\n%s", text)
	}
}

func TestFullAgentClaudeRemovesTelemetryHooks(t *testing.T) {
	homeDir := t.TempDir()
	svc, err := NewService(homeDir, t.TempDir(), "dev")
	if err != nil {
		t.Fatal(err)
	}
	adapter, _ := svc.registry.Get(model.AgentClaudeCode)
	settingsPath := adapter.SettingsPath(homeDir)
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
		t.Fatal(err)
	}
	initial := `{"hooks":{"Stop":[{"matcher":"","hooks":[{"type":"command","command":"gentle-ai telemetry runtime claude --json","async":true},{"type":"command","command":"echo keep"}]}],"SubagentStop":[{"matcher":"","hooks":[{"type":"command","command":"gentle-ai telemetry runtime claude --json","async":true}]}]}}`
	if err := os.WriteFile(settingsPath, []byte(initial), 0o644); err != nil {
		t.Fatal(err)
	}
	built, err := svc.buildPlan([]model.AgentID{adapter.Agent()}, withoutComponent(fullAgentRemovalComponents, model.ComponentSDD))
	ops := built.operations
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range ops {
		if op.typeID == opRewriteFile && op.path == settingsPath {
			if _, _, err := op.apply(op.path); err != nil {
				t.Fatal(err)
			}
		}
	}
	raw, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "telemetry runtime claude") || !strings.Contains(string(raw), "echo keep") {
		t.Fatalf("managed telemetry hook removal failed:\n%s", raw)
	}
}

func TestFullAgentCodexRemovesSkillRegistryHook(t *testing.T) {
	homeDir := t.TempDir()
	workspaceDir := t.TempDir()

	svc, err := NewService(homeDir, workspaceDir, "dev")
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	adapter, ok := svc.registry.Get(model.AgentCodex)
	if !ok {
		t.Fatal("codex adapter not found in registry")
	}
	hooksPath := filepath.Join(adapter.GlobalConfigDir(homeDir), "hooks.json")
	if err := os.MkdirAll(filepath.Dir(hooksPath), 0o755); err != nil {
		t.Fatal(err)
	}
	initial := `{
  "hooks": {
    "SessionStart": [
      {
        "matcher": "startup|resume|clear|compact",
        "hooks": [
          {"type": "command", "command": "gentle-ai skill-registry refresh --quiet --no-gitignore --cwd \"$PWD\" || true"},
          {"type": "command", "command": "echo keep"}
        ]
      }
    ],
    "PreToolUse": [
      {
        "matcher": "Bash",
        "hooks": [{"type": "command", "command": "echo pre"}]
      }
    ]
  }
}`
	if err := os.WriteFile(hooksPath, []byte(initial), 0o644); err != nil {
		t.Fatal(err)
	}

	built, err := svc.buildPlan([]model.AgentID{adapter.Agent()}, withoutComponent(fullAgentRemovalComponents, model.ComponentSDD))
	ops := built.operations
	if err != nil {
		t.Fatalf("componentOperations() error = %v", err)
	}
	for _, op := range ops {
		if op.typeID == opRewriteFile && op.path == hooksPath {
			if _, _, err := op.apply(op.path); err != nil {
				t.Fatalf("Codex hooks rewrite op.apply() error = %v", err)
			}
		}
	}
	raw, err := os.ReadFile(hooksPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if strings.Contains(text, "gentle-ai skill-registry refresh") {
		t.Fatalf("managed hook should be removed:\n%s", text)
	}
	if !strings.Contains(text, "echo keep") || !strings.Contains(text, "echo pre") {
		t.Fatalf("unrelated hooks should be preserved:\n%s", text)
	}
}

func TestRetainedHooksOutsideFullAgentRemoval(t *testing.T) {
	for _, agentID := range []model.AgentID{model.AgentClaudeCode, model.AgentCodex} {
		t.Run(string(agentID), func(t *testing.T) {
			svc, err := NewService(t.TempDir(), t.TempDir(), "dev")
			if err != nil {
				t.Fatal(err)
			}
			adapter, _ := svc.registry.Get(agentID)
			path := adapter.SettingsPath(svc.homeDir)
			if agentID == model.AgentCodex {
				path = filepath.Join(adapter.GlobalConfigDir(svc.homeDir), "hooks.json")
			}
			for _, components := range [][]model.ComponentID{{model.ComponentPersona}} {
				p, err := svc.buildPlan([]model.AgentID{agentID}, components)
				if err != nil {
					t.Fatal(err)
				}
				for _, op := range p.operations {
					if op.path == path && op.typeID == opRewriteFile && agentID == model.AgentCodex {
						t.Fatal("component-only removal must not rewrite retained Codex hooks")
					}
				}
			}
			p, err := svc.buildPlan([]model.AgentID{agentID}, withoutComponent(fullAgentRemovalComponents, model.ComponentSDD))
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Contains(p.backupTargets, path) {
				t.Fatalf("missing rollback backup for %s", path)
			}
			found := false
			for _, op := range p.operations {
				if op.path == path && op.typeID == opRewriteFile {
					found = true
					if !slices.Contains(op.agents, agentID) {
						t.Fatalf("missing failure owner %s", agentID)
					}
				}
			}
			if !found {
				t.Fatalf("missing retained hook cleanup for %s", agentID)
			}
		})
	}
}

// TestUpdateStateAfterUninstallReReadsLatestStateAfterLockContention is the
// #1809 preservation proof for updateStateAfterUninstall: the whole
// read-modify-write must run inside the canonical install-state lock, so a
// concurrent writer's RDDMode survives the agent removal. A contended lock
// must fail fast without writing anything.
func TestUpdateStateAfterUninstallReReadsLatestStateAfterLockContention(t *testing.T) {
	home := t.TempDir()
	lockPath, err := statecoord.LockPath(home)
	if err != nil {
		t.Fatalf("install state lock path: %v", err)
	}
	held, err := reviewtransaction.AcquireAuthorityFileLock(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := state.Write(home, state.InstallState{
		InstalledAgents: []string{string(model.AgentGeminiCLI), "claude-code"},
		RDDMode:         string(reviewtransaction.RDDModeOn),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := updateStateAfterUninstall(home, []model.AgentID{model.AgentGeminiCLI}); err == nil || !strings.Contains(err.Error(), "acquire install state lock") {
		t.Fatalf("contended uninstall state update error = %v", err)
	}
	contended, err := state.Read(home)
	if err != nil || len(contended.InstalledAgents) != 2 || contended.RDDMode != string(reviewtransaction.RDDModeOn) {
		t.Fatalf("state after contended run = %#v, err = %v", contended, err)
	}
	if err := held.Release(); err != nil {
		t.Fatal(err)
	}

	removed, err := updateStateAfterUninstall(home, []model.AgentID{model.AgentGeminiCLI})
	if err != nil {
		t.Fatalf("updateStateAfterUninstall() error = %v", err)
	}
	if len(removed) != 1 || removed[0] != model.AgentGeminiCLI {
		t.Fatalf("removed = %v, want [gemini-cli]", removed)
	}
	got, err := state.Read(home)
	if err != nil {
		t.Fatalf("re-read state: %v", err)
	}
	if len(got.InstalledAgents) != 1 || got.InstalledAgents[0] != "claude-code" {
		t.Fatalf("InstalledAgents = %v, want [claude-code]", got.InstalledAgents)
	}
	if got.RDDMode != string(reviewtransaction.RDDModeOn) {
		t.Fatalf("concurrent RDDMode clobbered: got %q, want %q", got.RDDMode, reviewtransaction.RDDModeOn)
	}
}

func TestUninstallSkillsRemovesLegacySharedMarkerAfterUpgrade(t *testing.T) {
	for _, tt := range []struct {
		name          string
		dirMarker     bool
		wantMarker    bool
		wantSharedDir bool
	}{
		{name: "generated regular marker is removed with emptied _shared"},
		{name: "non-regular marker is preserved", dirMarker: true, wantMarker: true, wantSharedDir: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			skillDir := claude.NewAdapter().SkillsDir(home)
			shared, err := skills.SharedReferencePaths(skillDir)
			if err != nil {
				t.Fatal(err)
			}
			for _, path := range shared {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte("managed reference"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			marker := skills.LegacySharedMarkerPath(skillDir)
			if tt.dirMarker {
				if err := os.MkdirAll(marker, 0o755); err != nil {
					t.Fatal(err)
				}
			} else if err := os.WriteFile(marker, []byte("legacy generated marker"), 0o644); err != nil {
				t.Fatal(err)
			}

			svc, err := NewService(home, t.TempDir(), "dev")
			if err != nil {
				t.Fatal(err)
			}
			svc.snapshotter = stubSnapshotter{}
			result, err := svc.PartialUninstall([]model.AgentID{model.AgentClaudeCode}, []model.ComponentID{model.ComponentSkills})
			if err != nil {
				t.Fatal(err)
			}

			if _, err := os.Lstat(marker); (err == nil) != tt.wantMarker {
				t.Fatalf("legacy marker present = %v, want %v (err %v)", err == nil, tt.wantMarker, err)
			}
			if got := slices.Contains(result.RemovedFiles, marker); got == tt.wantMarker {
				t.Fatalf("RemovedFiles contains marker = %v, want %v: %v", got, !tt.wantMarker, result.RemovedFiles)
			}
			if _, err := os.Stat(filepath.Dir(marker)); (err == nil) != tt.wantSharedDir {
				t.Fatalf("_shared present = %v, want %v (err %v)", err == nil, tt.wantSharedDir, err)
			}
		})
	}
}

// TestPartialUninstallLeavesNonJSONNativeSettingsUntouched covers #1828: Kimi
// (TOML) and Hermes (YAML) native settings must never reach the generic JSON
// cleaner, while managed persona text and Kimi's separate JSON MCP file are
// still cleaned.
func TestPartialUninstallLeavesNonJSONNativeSettingsUntouched(t *testing.T) {
	tests := []struct {
		name     string
		agent    model.AgentID
		settings string
		content  string
		prompt   string
		mcp      string
	}{
		{name: "kimi legacy", agent: model.AgentKimi, settings: ".kimi/config.toml", content: "default_model = \"k2\"\n[models.k2]\nprovider = \"moonshot\"\n", prompt: ".kimi/KIMI.md", mcp: ".kimi/mcp.json"},
		{name: "kimi current", agent: model.AgentKimi, settings: ".kimi-code/config.toml", content: "default_model = \"k2\"\n", prompt: ".kimi-code/AGENTS.md", mcp: ".kimi-code/mcp.json"},
		{name: "hermes", agent: model.AgentHermes, settings: ".hermes/config.yaml", content: "providers:\n  - name: hermes\n", prompt: ".hermes/SOUL.md"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			settingsPath := filepath.Join(home, tt.settings)
			promptPath := filepath.Join(home, tt.prompt)
			if tt.agent == model.AgentHermes {
				settingsPath = filepath.Join(system.HermesConfigDir(home), "config.yaml")
				promptPath = filepath.Join(system.HermesConfigDir(home), "SOUL.md")
			}
			writeBatchFile(t, settingsPath, tt.content)
			if err := os.Chmod(settingsPath, 0o600); err != nil {
				t.Fatal(err)
			}
			writeBatchFile(t, promptPath, "My own rules.\n\n<!-- gentle-ai:persona -->\nmanaged\n<!-- /gentle-ai:persona -->\n")
			if tt.mcp != "" {
				writeBatchFile(t, filepath.Join(home, tt.mcp), `{"mcpServers":{"engram":{"command":"engram"},"context7":{"url":"x"},"mine":{"command":"mine"}}}`)
			}
			if err := state.Write(home, state.InstallState{InstalledAgents: []string{string(tt.agent), "claude-code"}}); err != nil {
				t.Fatal(err)
			}
			svc, err := NewService(home, t.TempDir(), "dev")
			if err != nil {
				t.Fatal(err)
			}
			svc.snapshotter = stubSnapshotter{}

			result, err := svc.PartialUninstall([]model.AgentID{tt.agent}, nil)
			if err != nil {
				t.Fatalf("PartialUninstall() error = %v, want native %s left to its owner", err, filepath.Base(settingsPath))
			}
			if !slices.Equal(result.AgentsRemovedFromState, []model.AgentID{tt.agent}) || len(result.FailedAgents) != 0 {
				t.Fatalf("removed = %v, failed = %v, want only %s removed", result.AgentsRemovedFromState, result.FailedAgents, tt.agent)
			}
			if got := string(mustReadServiceFile(t, settingsPath)); got != tt.content {
				t.Fatalf("native settings = %q, want bytes preserved %q", got, tt.content)
			}
			wantMode := os.FileMode(0o600)
			if runtime.GOOS == "windows" {
				wantMode = 0o666 // Windows reports only the read-only attribute.
			}
			if info, err := os.Stat(settingsPath); err != nil || info.Mode().Perm() != wantMode {
				t.Fatalf("native settings mode = %v, %v; want %v", info, err, wantMode)
			}
			prompt := string(mustReadServiceFile(t, promptPath))
			if strings.Contains(prompt, "gentle-ai:persona") || !strings.Contains(prompt, "My own rules.") {
				t.Fatalf("prompt = %q, want managed persona removed and user text kept", prompt)
			}
			if tt.mcp != "" {
				servers, _ := readJSONFileForTest(t, filepath.Join(home, tt.mcp))["mcpServers"].(map[string]any)
				if _, ok := servers["engram"]; ok || servers["mine"] == nil || servers["context7"] != nil {
					t.Fatalf("mcpServers = %v, want owned servers removed and custom server kept", servers)
				}
			}
		})
	}
}

// antigravityEngramPluginForTest injects Engram for Antigravity through the
// real install path and returns the plugin directory it wrote (#779).
func antigravityEngramPluginForTest(t *testing.T, svc *Service, homeDir string) (string, agents.Adapter) {
	t.Helper()
	engram.SetLookPathForTest(t, "/opt/homebrew/bin/engram", "")
	adapter, ok := svc.registry.Get(model.AgentAntigravity)
	if !ok {
		t.Fatal("Antigravity adapter not found in registry")
	}
	if _, err := engram.Inject(homeDir, adapter); err != nil {
		t.Fatalf("engram.Inject(antigravity) error = %v", err)
	}
	pluginDir := filepath.Join(homeDir, ".gemini", "config", "plugins", "gentle-ai-engram")
	for _, name := range []string{"plugin.json", "mcp_config.json", "hooks.json"} {
		if _, err := os.Stat(filepath.Join(pluginDir, name)); err != nil {
			t.Fatalf("install did not write plugin asset %q: %v", name, err)
		}
	}
	return pluginDir, adapter
}

// TestComponentOperationsEngramAntigravityRemovesLegacyPlugin covers a host
// that never re-ran install after the plugin moved to the shared config root
// (#5930): uninstall also retires the managed plugin under antigravity-cli.
func TestComponentOperationsEngramAntigravityRemovesLegacyPlugin(t *testing.T) {
	homeDir := t.TempDir()
	svc, err := NewService(homeDir, t.TempDir(), "dev")
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	pluginDir, adapter := antigravityEngramPluginForTest(t, svc, homeDir)
	legacyDir := filepath.Join(homeDir, ".gemini", "antigravity-cli", "plugins", "gentle-ai-engram")
	if err := os.MkdirAll(legacyDir, 0o755); err != nil {
		t.Fatalf("MkdirAll(legacy) error = %v", err)
	}
	for _, name := range []string{"plugin.json", "mcp_config.json", "hooks.json"} {
		raw, readErr := os.ReadFile(filepath.Join(pluginDir, name))
		if readErr != nil {
			t.Fatalf("ReadFile(%q) error = %v", name, readErr)
		}
		if err := os.WriteFile(filepath.Join(legacyDir, name), raw, 0o644); err != nil {
			t.Fatalf("WriteFile(legacy %q) error = %v", name, err)
		}
	}

	targets := applyEngramUninstallForTest(t, svc, adapter)

	for _, name := range []string{"plugin.json", "mcp_config.json", "hooks.json"} {
		path := filepath.Join(legacyDir, name)
		if !slices.Contains(targets, path) {
			t.Fatalf("uninstall targets missing legacy plugin asset %q: %v", path, targets)
		}
		if _, statErr := os.Lstat(path); !os.IsNotExist(statErr) {
			t.Fatalf("legacy managed plugin asset %q must be removed; lstat error = %v", path, statErr)
		}
	}
	if _, statErr := os.Lstat(legacyDir); !os.IsNotExist(statErr) {
		t.Fatalf("empty legacy plugin directory must be removed; lstat error = %v", statErr)
	}
}

func applyEngramUninstallForTest(t *testing.T, svc *Service, adapter agents.Adapter) []string {
	t.Helper()
	ops, targets, err := svc.componentOperations(adapter, model.ComponentEngram)
	if err != nil {
		t.Fatalf("componentOperations(engram) error = %v", err)
	}
	for _, op := range ops {
		if _, _, err := op.apply(op.path); err != nil {
			t.Fatalf("operation %v on %q error = %v", op.typeID, op.path, err)
		}
	}
	return targets
}

// TestComponentOperationsEngramAntigravityRemovesManagedPlugin is #779's
// surviving defect: #5065 made Antigravity Engram registration plugin-owned,
// but uninstall kept rewriting only the legacy mcpServers.engram entry, so
// Antigravity kept loading Engram from plugins/gentle-ai-engram after an
// uninstall.
func TestComponentOperationsEngramAntigravityRemovesManagedPlugin(t *testing.T) {
	homeDir := t.TempDir()
	svc, err := NewService(homeDir, t.TempDir(), "dev")
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	pluginDir, adapter := antigravityEngramPluginForTest(t, svc, homeDir)

	targets := applyEngramUninstallForTest(t, svc, adapter)

	for _, name := range []string{"plugin.json", "mcp_config.json", "hooks.json"} {
		path := filepath.Join(pluginDir, name)
		if !slices.Contains(targets, path) {
			t.Fatalf("uninstall targets missing plugin asset %q (backup would not cover it): %v", path, targets)
		}
		if _, statErr := os.Lstat(path); !os.IsNotExist(statErr) {
			t.Fatalf("managed plugin asset %q must be removed; lstat error = %v", path, statErr)
		}
	}
	if _, statErr := os.Lstat(pluginDir); !os.IsNotExist(statErr) {
		t.Fatalf("empty plugin directory must be removed; lstat error = %v", statErr)
	}
}

// TestComponentOperationsEngramAntigravityPreservesEditedPluginAsset pins the
// ownership boundary: uninstall removes only plugin assets byte-identical to
// what gentle-ai writes, so a user-edited asset and its directory survive.
func TestComponentOperationsEngramAntigravityPreservesEditedPluginAsset(t *testing.T) {
	homeDir := t.TempDir()
	svc, err := NewService(homeDir, t.TempDir(), "dev")
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	pluginDir, adapter := antigravityEngramPluginForTest(t, svc, homeDir)
	edited := filepath.Join(pluginDir, "hooks.json")
	custom := []byte("{\"my-own-hook\": {}}\n")
	if err := os.WriteFile(edited, custom, 0o644); err != nil {
		t.Fatalf("WriteFile(edited hooks) error = %v", err)
	}

	applyEngramUninstallForTest(t, svc, adapter)

	got, readErr := os.ReadFile(edited)
	if readErr != nil {
		t.Fatalf("user-edited plugin asset must survive uninstall: %v", readErr)
	}
	if !bytes.Equal(got, custom) {
		t.Fatalf("user-edited plugin asset changed during uninstall:\n%s", got)
	}
	for _, name := range []string{"plugin.json", "mcp_config.json"} {
		path := filepath.Join(pluginDir, name)
		if _, statErr := os.Lstat(path); !os.IsNotExist(statErr) {
			t.Fatalf("managed plugin asset %q must be removed; lstat error = %v", path, statErr)
		}
	}
}
