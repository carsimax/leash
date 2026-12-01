package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/gga"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

func TestSyncGGAProviderPreserved(t *testing.T) {
	home := t.TempDir()
	setSyncTestHome(t, home)
	t.Setenv("APPDATA", filepath.Join(home, "roaming"))
	// Seed using the very same Inject implementation called by installation.
	if _, err := gga.Inject(home, []model.AgentID{model.AgentClaudeCode}); err != nil {
		t.Fatal(err)
	}
	selection := model.Selection{Agents: []model.AgentID{model.AgentClaudeCode, model.AgentClaudeCode}, Components: []model.ComponentID{model.ComponentGGA}}
	result, err := RunSyncWithSelection(home, selection)
	if err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(gga.ConfigPath(home))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), `PROVIDER="claude"`) {
		t.Fatalf("shared install/sync provider overwritten: %s", content)
	}
	for _, changed := range result.ChangedFiles {
		if changed == gga.ConfigPath(home) {
			t.Fatal("unchanged provider config counted as changed")
		}
	}
}
