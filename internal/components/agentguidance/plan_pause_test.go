package agentguidance_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// Plan check and pause handoff (guidance-discipline S2, S3): the installed
// lsh-odd-feature-tracking skill carries the pre-writer plan check, the
// structured Handoff entry, and a resume text that points to the latest
// Handoff. Breaks it: dropping either bullet, a bullet losing one of its
// slots, or the resume bullet no longer naming the latest Handoff.
func TestPlanCheckAndPauseHandoffReachInstalledGuidance(t *testing.T) {
	home := t.TempDir()
	if _, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, globalClaudeOptions()); err != nil {
		t.Fatalf("global install error = %v", err)
	}
	tracking := readFileString(t, filepath.Join(home, ".claude", "skills", "lsh-odd-feature-tracking", "SKILL.md"))

	for _, want := range []string{
		"- Plan check, for large tracked features only: before launching the first writer, verify that every `S#` is linked by at least one task, that each task names a runnable check (a test name or command), and that tasks planned in parallel declare disjoint edit surfaces and share no state (shared files, generated goldens, shared helpers). A gap is fixed in the feature document before launching, not after.",
		"- Pause handoff: when a session stops with a tracked feature unfinished (user stop, limit or end of session), append one `## Log` entry named \"Handoff\" holding done (task IDs and commits), pending (task IDs), the next action as a runnable step, and gotchas (decisions with the reason, blockers, uncommitted state), then refresh the Engram mirror. Task statuses stay as they are; no \"paused\" status exists.",
		"Start from the latest `Handoff` entry in `## Log`.",
	} {
		if !strings.Contains(tracking, want) {
			t.Errorf("lsh-odd-feature-tracking skill lacks %q", want)
		}
	}
}
