package agentguidance_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// Review discipline (guidance-discipline S1): findings are verified before a
// fix is routed, the verifier handoff never carries the parent's conclusion,
// and a suggested addition needs shown need. Breaks it: dropping any of these
// sentences from the review lifecycle source or the Delegated Verification
// Gate source, so the installed skill or rule no longer carries them.
func TestReviewDisciplineReachesInstalledGuidance(t *testing.T) {
	home := t.TempDir()
	if _, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, globalClaudeOptions()); err != nil {
		t.Fatalf("global install error = %v", err)
	}
	lifecycle := readFileString(t, filepath.Join(home, ".claude", "skills", "lsh-review-lifecycle", "SKILL.md"))
	// The gate moved into lsh-verification; the rule keeps only its decisive facts.
	verification := readFileString(t, filepath.Join(home, ".claude", "skills", "lsh-verification", "SKILL.md"))

	for name, tc := range map[string]struct {
		text  string
		wants []string
	}{
		"lsh-review-lifecycle skill": {lifecycle, []string{
			"Check each finding against the code or a run before routing a fix, and answer a wrong finding with that evidence.",
			"Route a suggested addition only when you show it is needed (a spec item, a failing probe, or a real caller); otherwise log it declined with its reason.",
		}},
		"Delegated Verification Gate in the lsh-verification skill": {verification, []string{
			"Check each finding against the code or a run before routing a fix; route a suggested addition only when it is shown needed (a spec item, a failing probe, or a real caller), else log it declined.",
			"never the parent's conclusion or hypothesis about whether the change is right",
		}},
	} {
		for _, want := range tc.wants {
			if !strings.Contains(tc.text, want) {
				t.Errorf("%s lacks %q", name, want)
			}
		}
	}
}
