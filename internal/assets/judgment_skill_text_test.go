package assets

import (
	"strings"
	"testing"
)

const judgmentSkillPath = "skills/lsh-judgment/SKILL.md"

var judgeAgentPaths = map[string]string{
	"A": "claude/agents/lsh-judge-a.md",
	"B": "claude/agents/lsh-judge-b.md",
}

func TestJudgmentDaySkillStartsWithoutReviewTransaction(t *testing.T) {
	lower := strings.ToLower(MustRead(judgmentSkillPath))
	for _, phrase := range []string{
		"review/start",
		"mode=judgment_day",
		"persist the transaction",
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

func TestJudgmentDayProtocolPoints(t *testing.T) {
	skill := MustRead(judgmentSkillPath)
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

func TestJudgmentDayJudgeResultFormat(t *testing.T) {
	for _, letter := range []string{"A", "B"} {
		path := judgeAgentPaths[letter]
		body := MustRead(path)
		for _, phrase := range []string{
			`{"rows":[`,
			`{"rows":[]}`,
			"JD-" + letter + "-001",
			`"lens":"lsh-judgment"`,
			"no `skill_resolution`",
		} {
			if !strings.Contains(body, phrase) {
				t.Errorf("%s missing %q", path, phrase)
			}
		}
		for _, phrase := range []string{"**Skill Resolution**", `"findings"`, "judgment-day"} {
			if strings.Contains(body, phrase) {
				t.Errorf("%s still contains %q", path, phrase)
			}
		}
	}

	if !strings.Contains(MustRead("claude/agents/lsh-fix.md"), "**Skill Resolution**") {
		t.Error("claude/agents/lsh-fix.md must keep its Skill Resolution line")
	}

	for _, path := range []string{judgmentSkillPath, "skills/lsh-judgment/references/prompts-and-formats.md"} {
		body := MustRead(path)
		if !strings.Contains(body, `"lens":"lsh-judgment"`) && !strings.Contains(body, "`lsh-judgment`") {
			t.Errorf("%s does not use the lens name lsh-judgment", path)
		}
		if strings.Contains(body, `"judgment-day"`) {
			t.Errorf("%s uses the retired lens name judgment-day", path)
		}
	}
}
