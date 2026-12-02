package reviewassets

import (
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// rddAgentNames are the native agents receipt-driven development owns.
var rddAgentNames = []string{"review-risk", "review-readability", "review-reliability", "review-resilience", "review-refuter", "review-validator"}

func isRDDAgentFile(name string) bool {
	base := strings.TrimSuffix(strings.TrimSuffix(name, ".md"), ".yaml")
	for _, candidate := range rddAgentNames {
		if base == candidate {
			return true
		}
	}
	return false
}

func TestNativeAgentManifestShipsReviewAgentsOnlyToRDDRuntimes(t *testing.T) {
	t.Parallel()

	for agent, names := range NativeAgentManifest {
		for _, name := range names {
			if isRDDAgentFile(name) && !model.SupportsReceiptDrivenDevelopment(agent) {
				t.Errorf("%s installs review agent %s but does not support receipt-driven development", agent, name)
			}
		}
	}
	for _, want := range []string{"lsh-fix.md", "lsh-judge-a.md", "lsh-judge-b.md"} {
		for _, agent := range []model.AgentID{model.AgentClaudeCode} {
			if !containsName(NativeAgentManifest[agent], want) {
				t.Errorf("%s lost Judgment Day agent %s", agent, want)
			}
		}
	}
	for _, want := range []string{"review-risk.md", "review-refuter.md"} {
		if !containsName(NativeAgentManifest[model.AgentClaudeCode], want) {
			t.Errorf("Claude Code lost review agent %s", want)
		}
	}
}

func containsName(names []string, want string) bool {
	for _, name := range names {
		if name == want {
			return true
		}
	}
	return false
}
