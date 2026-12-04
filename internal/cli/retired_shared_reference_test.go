package cli

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// Break: omitting the retired shared references from the skill support backup
// targets lets sync delete provider-defect-report.md without a snapshot, so a
// failed run could not roll the removal back.
func TestSkillSupportBackupTargetsCoverRetiredSharedReferences(t *testing.T) {
	adapter, err := agents.NewAdapter(model.AgentClaudeCode)
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	targets, err := skillSupportBackupTargets(home, adapter, model.Selection{Components: []model.ComponentID{model.ComponentSkills}})
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(adapter.SkillsDir(home), "_shared", "provider-defect-report.md")
	if !slices.Contains(targets, want) {
		t.Fatalf("backup targets omit %s", want)
	}
}
