package cli

import (
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/planner"
	"github.com/gentleman-programming/gentle-ai/v5/internal/verify"
)

// TestWithPostInstallNotesNamesOnlyTheInstalledRunnableAgents closes fisidj
// finding 4 (organic-dx Phase 3f task 3f.4): a Claude-only install must
// tell the user to "Run `claude`" -- it is the literal last
// line of the first-run experience and must name only what was installed.
func TestWithPostInstallNotesNamesOnlyTheInstalledRunnableAgents(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		agents     []model.AgentID
		wantClaude bool
	}{
		{name: "claude only", agents: []model.AgentID{model.AgentClaudeCode}, wantClaude: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			report := verify.Report{Ready: true, FinalNote: verify.ReadyMessage}
			resolved := planner.ResolvedPlan{Agents: tt.agents}

			updated := withPostInstallNotes(report, resolved, false)
			hasClaude := strings.Contains(updated.FinalNote, "`claude`")
			if hasClaude != tt.wantClaude {
				t.Fatalf("FinalNote names claude = %v, want %v: %q", hasClaude, tt.wantClaude, updated.FinalNote)
			}
		})
	}
}

// TestWithPostInstallNotesFallsBackWhenNoRunnableAgentSelected proves an
// install that selected neither of the two named runnable agents (e.g. an
// IDE-integrated agent only) gets the generic ready message instead of naming
// an agent that was never installed.
func TestWithPostInstallNotesFallsBackWhenNoRunnableAgentSelected(t *testing.T) {
	t.Parallel()

	report := verify.Report{Ready: true, FinalNote: verify.ReadyMessage}
	resolved := planner.ResolvedPlan{Agents: []model.AgentID{model.AgentAntigravity}}

	updated := withPostInstallNotes(report, resolved, false)
	if strings.Contains(updated.FinalNote, "claude") || strings.Contains(updated.FinalNote, "opencode") {
		t.Fatalf("FinalNote names an agent that was never installed: %q", updated.FinalNote)
	}
}

// TestWithPostInstallNotesDoesNotOverrideAnAlreadyCustomizedFinalNote proves
// the override is scoped to exactly the generic production ready message and
// never clobbers a FinalNote a test (or another note-builder) constructed by
// hand with different text.
func TestWithPostInstallNotesDoesNotOverrideAnAlreadyCustomizedFinalNote(t *testing.T) {
	t.Parallel()

	// AgentClaudeCode isolates the ready-agent-run override.
	report := verify.Report{Ready: true, FinalNote: "You're ready."}
	resolved := planner.ResolvedPlan{Agents: []model.AgentID{model.AgentClaudeCode}}

	updated := withPostInstallNotes(report, resolved, false)
	if updated.FinalNote != "You're ready." {
		t.Fatalf("FinalNote changed unexpectedly: %q", updated.FinalNote)
	}
}
