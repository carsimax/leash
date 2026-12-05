package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance"
)

// The user-global Claude install delivers the orchestrator and routing
// guidance as rules and skills instead of marker blocks in CLAUDE.md. These
// helpers read what Claude Code would load from them.

// claudeRulesGuidance is the always-on orchestrator, ODD and safety rules.
func claudeRulesGuidance(t *testing.T, home string) string {
	t.Helper()
	var out strings.Builder
	for _, name := range agentguidance.ClaudeGlobalRuleNames() {
		out.WriteString(readTextFile(t, claude.RulePath(home, name)))
	}
	return out.String()
}

// claudeGlobalGuidance is claudeRulesGuidance plus every on-demand skill.
func claudeGlobalGuidance(t *testing.T, home string) string {
	t.Helper()
	var out strings.Builder
	out.WriteString(claudeRulesGuidance(t, home))
	for _, name := range agentguidance.ClaudeGlobalSkillNames() {
		out.WriteString(readTextFile(t, filepath.Join(home, ".claude", "skills", name, "SKILL.md")))
	}
	return out.String()
}

// isClaudeOrchestratorSkill reports whether a skills directory entry is one of
// the lsh skills the global Claude delivery writes for the orchestrator.
func isClaudeOrchestratorSkill(name string) bool {
	return slices.Contains(agentguidance.ClaudeGlobalSkillNames(), name)
}

// readOptionalFile returns the file's text, or "" when it does not exist.
func readOptionalFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// requireClaudeRulesDelivered fails unless every always-on rule file exists
// with content. It says nothing about the wording those files carry.
func requireClaudeRulesDelivered(t *testing.T, home string) {
	t.Helper()
	for _, name := range agentguidance.ClaudeGlobalRuleNames() {
		if strings.TrimSpace(readOptionalFile(t, claude.RulePath(home, name))) == "" {
			t.Fatalf("rule %s was not delivered", name)
		}
	}
}
