package assets

import (
	"strings"
	"testing"
)

// S2 (rules-rewrite): the evidence budget, the mapping handoff limits, the
// output budget and the context backstop have one owner, the routing block
// rendered by the agentguidance package (its TestInstalledEvidenceBudgetGuidance
// pins every clause in the installed guidance). The orchestrator assets must
// point at that owner and never state the numbers a second time. This proves
// shipped policy text, not live model compliance or context telemetry.
func TestOrchestratorsCarryEvidenceBudgetOnlyAsAPointer(t *testing.T) {
	paths := append(allODDOrchestratorAssetPaths(t), "skills/_shared/lsh-orchestrator-sections.md")
	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			content := MustRead(path)
			for _, restated := range []string{
				"at most 3 calls", "approximately 10k tokens", "more than approximately 3 sequential lookups",
				"approximately 2k tokens", "Do not reread the entire mapped evidence", "do not reread the whole mapped evidence",
				"counts, --stat, tail, or summaries", "counts, --stat, tail or summaries", "approximately 150k", "Context backstop",
				"delegate the next bounded multi-step unit", "delegate the next multi-step unit",
			} {
				if strings.Contains(content, restated) {
					t.Errorf("restates %q, which the routing block owns", restated)
				}
			}
			for _, stale := range []string{
				"1–3 files", "4+ files", "4-file rule", "up to 3 files inline",
				"20 tool calls", "5 exploratory reads", "2 non-mechanical edits",
			} {
				if strings.Contains(content, stale) {
					t.Errorf("retains stale routing trigger %q", stale)
				}
			}
		})
	}
	orchestrator := MustRead("claude/orchestrator.md")
	if !strings.Contains(orchestrator, "the output budget and the context backstop are owned by `## Implementation Routing`") {
		t.Error("claude/orchestrator.md must point at the routing block that owns the evidence budget, output budget and context backstop")
	}
}
