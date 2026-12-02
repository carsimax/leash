package reviewassets_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/reviewassets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// The named ODD agents install with the model and effort of their own role.
func TestInstallNativeAgentsShipsNamedODDAgents(t *testing.T) {
	adapter, err := agents.NewAdapter(model.AgentClaudeCode)
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	if _, err := reviewassets.InstallNativeAgents(home, adapter, reviewassets.InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	resolver := adapter.(interface {
		ClaudeModelID(model.ClaudeModelAlias) string
	})
	for role, alias := range map[string]model.ClaudeModelAlias{
		"lsh-explore": model.ClaudeModelHaiku,
		"lsh-work":    model.ClaudeModelSonnet,
		"lsh-verify":  model.ClaudeModelOpus,
	} {
		data, err := os.ReadFile(filepath.Join(adapter.SubAgentsDir(home), role+".md"))
		if err != nil {
			t.Fatalf("%s not installed: %v", role, err)
		}
		body := string(data)
		for _, want := range []string{"name: " + role + "\n", "model: " + resolver.ClaudeModelID(alias) + "\n", "effort: medium\n"} {
			if !strings.Contains(body, want) {
				t.Errorf("%s missing %q", role, want)
			}
		}
		for _, forbidden := range []string{"{{", "gentle", "codemode", "subagent_"} {
			if strings.Contains(body, forbidden) {
				t.Errorf("%s still carries %q", role, forbidden)
			}
		}
	}
}
