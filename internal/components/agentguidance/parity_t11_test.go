package agentguidance_test

import (
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/catalog"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance"
)

// harness-continuity S10 parity: rendered text names the thresholds and guards
// the runtime actually enforces, without changing any threshold. These are
// shipped-policy checks, not model-compliance proof.

// TestRenderRoutingKeepsApproximateExplorationGate: every runtime keeps the
// unmeasured approximate wording.
func TestRenderRoutingKeepsApproximateExplorationGate(t *testing.T) {
	t.Parallel()

	want := []string{
		"more than approximately 3 sequential lookups takes one read-only explorer",
		"needs more than approximately 3 sequential lookups, delegate one read-only explorer",
		"emits a \"Context backstop\" notice when it crosses approximately 150k parent-context tokens; when you see that notice, delegate the next bounded multi-step unit",
	}
	for _, agent := range catalog.AllAgents() {
		rendered, err := agentguidance.RenderRoutingMode(agent.ID, false)
		if err != nil {
			t.Fatalf("RenderRoutingMode(%q, false) error = %v", agent.ID, err)
		}
		for _, clause := range want {
			if !strings.Contains(rendered, clause) {
				t.Errorf("%s routing is missing %q", agent.ID, clause)
			}
		}
	}
}

// TestResearchLifecycleBatchesIndependentProductQuestions: S4 lets
// independent decisions batch when the interface supports it.
func TestResearchLifecycleBatchesIndependentProductQuestions(t *testing.T) {
	t.Parallel()

	lifecycle, err := assets.Read("skills/_shared/research-lifecycle.md")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(lifecycle, "one focused product question at a time") {
		t.Error("research lifecycle still serializes independent product questions")
	}
	for _, want := range []string{
		"Ask focused product questions, batching independent ones when the interface supports it, and wait for the answers;",
		"do not choose for the user or repeat settled decisions",
	} {
		if !strings.Contains(lifecycle, want) {
			t.Errorf("research lifecycle is missing %q", want)
		}
	}
}
