package screens

import (
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/tui/styles"
)

const orchestratorModeFullDelegation = "full-delegation"

// OrchestratorModeOptions offers the toggle to the other mode, then Back.
func OrchestratorModeOptions(mode string, err error) []string {
	if mode == "" {
		return []string{"Back"}
	}
	if mode == orchestratorModeFullDelegation {
		return []string{"Switch to organic", "Back"}
	}
	return []string{"Switch to full delegation", "Back"}
}

func RenderOrchestratorMode(mode string, err error, cursor int) string {
	var b strings.Builder
	b.WriteString(styles.TitleStyle.Render("Orchestrator mode") + "\n\n")
	b.WriteString(styles.SubtextStyle.Render("Full delegation sends every repository edit to a bounded writer; organic lets the coordinator write small changes inline.") + "\n")
	b.WriteString(styles.SubtextStyle.Render("Changing the mode re-renders the installed guidance with a sync.") + "\n\n")
	if mode != "" {
		state := "Orchestrator mode is currently ORGANIC."
		if mode == orchestratorModeFullDelegation {
			state = "Orchestrator mode is currently FULL DELEGATION."
		}
		b.WriteString(styles.HeadingStyle.Render(state) + "\n\n")
	}
	if err != nil {
		b.WriteString(styles.ErrorStyle.Render("✗ Could not load or update orchestrator mode") + "\n\n")
		b.WriteString(styles.ErrorStyle.Render("  "+err.Error()) + "\n\n")
	}
	b.WriteString(renderOptions(OrchestratorModeOptions(mode, err), cursor) + "\n")
	b.WriteString(styles.HelpStyle.Render("j/k: navigate • enter: select • esc: back"))
	return b.String()
}
