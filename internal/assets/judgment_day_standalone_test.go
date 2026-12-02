package assets

import (
	"strings"
	"testing"
)

// TestJudgmentDaySkillStartsWithoutReviewTransaction guards the separation
// from issue #2487: Judgment Day is a developer tool, so its skill body must
// never route judges through the delivery-receipt machinery. The negotiated
// review lifecycle stays the only producer of delivery authority, and a
// judgment must disclaim that authority instead of impersonating it.
func TestJudgmentDaySkillStartsWithoutReviewTransaction(t *testing.T) {
	body := MustRead("skills/lsh-judgment/SKILL.md")
	lower := strings.ToLower(body)

	for _, phrase := range []string{
		// The fused step that held the tool hostage to the authority.
		"review/start",
		"mode=judgment_day",
		"persist the transaction",
		// The unconditional authority half: terminal transaction states and
		// the terminal receipt belong to the negotiated lifecycle only. The
		// shared review-ledger-contract reference may remain, but only scoped
		// to the opt-in delivery-authority route.
		"terminal transaction states",
		"terminal receipt",
	} {
		if strings.Contains(lower, phrase) {
			t.Errorf("skills/lsh-judgment/SKILL.md routes the tool into delivery-receipt machinery via %q", phrase)
		}
	}

	if !strings.Contains(lower, "issues no receipt") {
		t.Error("skills/lsh-judgment/SKILL.md must state that a judgment issues no receipt and carries no delivery authority")
	}
}

// TestJudgmentDayProtocolPoints pins the discovery/re-judgment modes, the
// closed severity vocabulary, the sweep budget and the exact fix-dispatch
// shape across the skill and the Claude agents.
func TestJudgmentDayProtocolPoints(t *testing.T) {
	skill := MustRead("skills/lsh-judgment/SKILL.md")
	for _, phrase := range []string{
		"Initial discovery and scoped re-judgment are separate modes",
		"sweep budget",
		"BLOCKER, CRITICAL, WARNING, or SUGGESTION",
		"HIGH and MAJOR are unsupported",
		"## Judgment Day correction batch",
		"## Exact frozen finding rows",
		"## Allowed edit surfaces",
		"Frozen ledger SHA-256",
		"verified | corroborated | regression",
	} {
		if !strings.Contains(skill, phrase) {
			t.Errorf("skills/lsh-judgment/SKILL.md missing protocol point %q", phrase)
		}
	}

	for _, path := range []string{
		"claude/agents/lsh-judge-a.md",
		"claude/agents/lsh-judge-b.md",
		"claude/agents/lsh-fix.md",
	} {
		body := MustRead(path)
		if !strings.Contains(body, "BLOCKER, CRITICAL, WARNING, or SUGGESTION") {
			t.Errorf("%s missing closed severity vocabulary", path)
		}
		if strings.Contains(body, "persist an empty ledger") {
			t.Errorf("%s still tells the agent to persist state", path)
		}
	}
	for _, path := range []string{"claude/agents/lsh-judge-a.md", "claude/agents/lsh-judge-b.md"} {
		body := MustRead(path)
		for _, phrase := range []string{"initial discovery", "scoped re-judgment", "verified | corroborated | regression"} {
			if !strings.Contains(body, phrase) {
				t.Errorf("%s missing %q", path, phrase)
			}
		}
	}
	fix := MustRead("claude/agents/lsh-fix.md")
	for _, phrase := range []string{"## Allowed edit surfaces", "## Exact frozen finding rows"} {
		if !strings.Contains(fix, phrase) {
			t.Errorf("claude/agents/lsh-fix.md missing dispatch heading %q", phrase)
		}
	}
}
