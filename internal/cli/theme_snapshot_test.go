package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/planner"
)

// TestSyncSnapshotCoversNativeAgentsAndThemes pins that the pre-sync snapshot
// still lists the agent files and ledger, and now the leash themes too.
func TestSyncSnapshotCoversNativeAgentsAndThemes(t *testing.T) {
	home := t.TempDir()
	adapter, err := agents.NewAdapter(model.AgentClaudeCode)
	if err != nil {
		t.Fatal(err)
	}
	paths, err := syncBackupTargetsScoped(home, "", ScopeGlobal, model.Selection{Agents: []model.AgentID{model.AgentClaudeCode}}, []agents.Adapter{adapter})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		filepath.Join(home, ".claude", "agents", "lsh-work.md"),
		filepath.Join(home, ".claude", "agents", ".lsh-native-agent-ownership.json"),
		filepath.Join(home, ".claude", "themes", "leash-dark.json"),
		filepath.Join(home, ".claude", "themes", "leash-light.json"),
	} {
		if !slices.Contains(paths, want) {
			t.Fatalf("sync snapshot lacks %s", want)
		}
	}
}

// TestSnapshotsCoverStatusLineScriptAndSettings pins that install and sync
// snapshot the status line script and settings.json before changing them.
func TestSnapshotsCoverStatusLineScriptAndSettings(t *testing.T) {
	home := t.TempDir()
	adapter, err := agents.NewAdapter(model.AgentClaudeCode)
	if err != nil {
		t.Fatal(err)
	}
	selection := model.Selection{Agents: []model.AgentID{model.AgentClaudeCode}}
	syncPaths, err := syncBackupTargetsScoped(home, "", ScopeGlobal, selection, []agents.Adapter{adapter})
	if err != nil {
		t.Fatal(err)
	}
	installPaths, err := backupTargets(home, "", ScopeGlobal, selection, planner.ResolvedPlan{Agents: selection.Agents})
	if err != nil {
		t.Fatal(err)
	}
	for name, paths := range map[string][]string{"sync": syncPaths, "install": installPaths} {
		for _, want := range []string{
			filepath.Join(home, ".claude", "lsh-statusline.sh"),
			filepath.Join(home, ".claude", "settings.json"),
			filepath.Join(home, ".claude", "themes", "leash-dark.json"),
		} {
			if !slices.Contains(paths, want) {
				t.Fatalf("%s snapshot lacks %s", name, want)
			}
		}
	}
}

// TestWorkspaceScopeInstallsNoThemesAndSnapshotsNone pins that Claude Code
// themes are global-only: workspace scope neither writes nor snapshots them.
func TestWorkspaceScopeInstallsNoThemesAndSnapshotsNone(t *testing.T) {
	home, workspace := t.TempDir(), t.TempDir()
	adapter, err := agents.NewAdapter(model.AgentClaudeCode)
	if err != nil {
		t.Fatal(err)
	}
	selection := model.Selection{Agents: []model.AgentID{model.AgentClaudeCode}}
	step := nativeReviewAgentStep{id: "ws", agent: model.AgentClaudeCode, homeDir: home, workspaceDir: workspace, scope: ScopeWorkspace, selection: selection}
	if err := step.Run(); err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{home, workspace} {
		if m, _ := filepath.Glob(filepath.Join(root, ".claude", "themes", "leash-*.json")); len(m) != 0 {
			t.Fatalf("workspace scope wrote themes: %v", m)
		}
	}
	paths, err := syncBackupTargetsScoped(home, workspace, ScopeWorkspace, selection, []agents.Adapter{adapter})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range paths {
		if filepath.Base(filepath.Dir(p)) == "themes" {
			t.Fatalf("workspace snapshot lists theme %s", p)
		}
	}
}

// TestSyncReplacingForeignStatusLineIsIdempotent pins that the first sync that
// replaces a foreign statusLine writes the bytes the next sync would keep.
func TestSyncReplacingForeignStatusLineIsIdempotent(t *testing.T) {
	home := t.TempDir()
	selection := model.Selection{Agents: []model.AgentID{model.AgentClaudeCode}, Components: []model.ComponentID{model.ComponentPermission}}
	if _, err := RunSyncWithSelectionScope(home, selection, ScopeGlobal); err != nil {
		t.Skipf("baseline sync unavailable: %v", err)
	}
	settings := filepath.Join(home, ".claude", "settings.json")
	raw, err := os.ReadFile(settings)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	doc["statusLine"] = map[string]any{"type": "command", "command": "bash ~/.claude/statusline-command.sh"}
	foreign, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings, foreign, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := RunSyncWithSelectionScope(home, selection, ScopeGlobal); err != nil {
		t.Fatal(err)
	}
	first, _ := os.ReadFile(settings)
	second, err := RunSyncWithSelectionScope(home, selection, ScopeGlobal)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(settings)
	if string(first) != string(after) || second.FilesChanged != 0 {
		t.Fatalf("second sync changed settings (files changed %d)\nfirst:\n%s\nafter:\n%s", second.FilesChanged, first, after)
	}
}
