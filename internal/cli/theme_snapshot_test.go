package cli

import (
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
