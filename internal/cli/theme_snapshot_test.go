package cli

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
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
