package screens

import (
	"regexp"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// TestScreensShowNoRetiredWorkflowText guards S2 of the SDD retirement: no
// screen offers SDD or OpenSpec as a current feature.
func TestScreensShowNoRetiredWorkflowText(t *testing.T) {
	retired := regexp.MustCompile(`(?i)sdd|openspec`)
	for name, view := range map[string]string{
		"complete":               RenderComplete(CompletePayload{ConfiguredAgents: 1, InstalledComponents: 1}),
		"uninstall engram scope": RenderUninstallEngramScope(false, model.EngramUninstallScopeGlobal, 0),
		"uninstall confirm":      RenderUninstallConfirm(model.UninstallModeFull, []model.AgentID{model.AgentClaudeCode}, []model.ComponentID{model.ComponentSkills}, model.EngramUninstallScopeGlobal, false, 0, false, 0),
	} {
		if match := retired.FindString(view); match != "" {
			t.Errorf("%s screen shows retired workflow text %q:\n%s", name, match, view)
		}
	}
}
