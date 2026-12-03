package agentguidance_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/reviewassets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// claudeDeliveryOverheadCeiling bounds, in bytes, what the rules and skills
// delivery adds when every skill is loaded on top of the rules: frontmatter,
// pointers and section headings. It is an engineering ratchet, not a token,
// cost or latency claim; raise it only as a reviewed decision, never to make a
// failing run pass. The ceiling covers the nine skill descriptions (about 3 KB
// of frontmatter, which say when to invoke each skill) on top of the pointers.
const claudeDeliveryOverheadCeiling = 6144

// TestClaudeGlobalDeliveryBudget measures the user-global Claude delivery
// against the monolith a default install writes into another home, with the
// production review contract. What loads at launch (the rules) must be smaller
// than the monolith, every skill must stay within its body budget, and the rules
// plus every skill may exceed the monolith by at most
// claudeDeliveryOverheadCeiling. It measures bytes only and proves nothing
// about whether or when Claude invokes a skill.
func TestClaudeGlobalDeliveryBudget(t *testing.T) {
	monolithHome := t.TempDir()
	monolith, err := agentguidance.InjectRoutingWithOptions(monolithHome, model.AgentClaudeCode, agentguidance.RoutingOptions{
		ReviewContract: reviewassets.ReviewExecutionContractFor,
	})
	if err != nil || len(monolith.Files) != 1 {
		t.Fatalf("default install = %+v, %v; want only CLAUDE.md", monolith, err)
	}
	monolithBytes := len(readFileString(t, monolith.Files[0]))

	home := t.TempDir()
	if _, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, globalClaudeOptions(false)); err != nil {
		t.Fatalf("global install error = %v", err)
	}
	size := func(path string) int {
		t.Helper()
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		return int(info.Size())
	}

	alwaysOn := 0
	for _, name := range agentguidance.ClaudeGlobalRuleNames() {
		alwaysOn += size(filepath.Join(home, ".claude", "rules", name))
	}
	onDemand := 0
	for _, name := range agentguidance.ClaudeGlobalSkillNames() {
		bytes := size(filepath.Join(home, ".claude", "skills", name, "SKILL.md"))
		if bytes > 20000+1536+200 {
			t.Errorf("skill %s is %d bytes, over its body budget plus frontmatter", name, bytes)
		}
		onDemand += bytes
	}
	overhead := alwaysOn + onDemand - monolithBytes
	t.Logf("monolith %d, always-on rules %d, skills %d, overhead %d bytes", monolithBytes, alwaysOn, onDemand, overhead)
	if alwaysOn >= monolithBytes {
		t.Errorf("always-on rules are %d bytes, not smaller than the %d-byte monolith", alwaysOn, monolithBytes)
	}
	if overhead > claudeDeliveryOverheadCeiling {
		t.Errorf("rules plus skills exceed the monolith by %d bytes, ceiling %d", overhead, claudeDeliveryOverheadCeiling)
	}
}
