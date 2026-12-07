package screens

import (
	"regexp"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// The TUI screens must not present the retired SDD or OpenSpec workflows.
func TestScreensShowNoRetiredWorkflowText(t *testing.T) {
	retired := regexp.MustCompile(`(?i)sdd|openspec`)
	views := []struct {
		name string
		view string
	}{
		{name: "complete", view: RenderComplete(CompletePayload{ConfiguredAgents: 1, InstalledComponents: 1})},
		{name: "uninstall engram scope", view: RenderUninstallEngramScope(false, model.EngramUninstallScopeGlobal, 0)},
		{name: "uninstall confirm", view: RenderUninstallConfirm(model.UninstallModeFull, []model.AgentID{model.AgentClaudeCode}, []model.ComponentID{model.ComponentSkills}, model.EngramUninstallScopeGlobal, false, 0, false, 0)},
	}
	for _, v := range views {
		if match := retired.FindString(v.view); match != "" {
			t.Errorf("%s screen shows retired workflow text %q:\n%s", v.name, match, v.view)
		}
	}
}
