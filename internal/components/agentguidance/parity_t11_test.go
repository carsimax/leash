package agentguidance_test

import (
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/catalog"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/reviewassets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// harness-continuity S10 parity: rendered text names the thresholds and guards
// the runtime actually enforces, without changing any threshold. These are
// shipped-policy checks, not model-compliance proof.

// TestRenderRoutingKeepsApproximateExplorationGate: every runtime keeps the
// unmeasured approximate wording.
func TestRenderRoutingKeepsApproximateExplorationGate(t *testing.T) {
	t.Parallel()

	want := []string{
		"more than approximately 5 sequential lookups takes one read-only explorer",
		"needs more than approximately 5 sequential lookups, delegate one read-only explorer",
		"at approximately 150k parent-context tokens, pause and delegate the next bounded unit. This is advisory context guidance, not mechanically observed or enforced",
	}
	for _, agent := range catalog.AllAgents() {
		rendered, err := agentguidance.RenderRouting(agent.ID)
		if err != nil {
			t.Fatalf("RenderRouting(%q) error = %v", agent.ID, err)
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

// TestSmallGenericStopListIsScopedToTheAffectedWork: the small variant has no
// shared section, so its own stop list must carry the canon's scope.
func TestSmallGenericStopListIsScopedToTheAffectedWork(t *testing.T) {
	t.Parallel()

	rendered, err := agentguidance.RenderOrchestratorWithSource(model.AgentVSCodeCopilot, reviewassets.ReviewExecutionContractFor, "small")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(rendered, "Orchestrator Instructions (Small Model)") {
		t.Fatal("small capability did not select the small variant")
	}
	if strings.Contains(rendered, "Stop only for") {
		t.Error("small variant keeps the unscoped stop list")
	}
	for _, want := range []string{
		// The canon names the exhausted limit beside the other stops.
		"An open human decision, missing consent, a denial, an exhausted limit, an explicit stop, or a failure with no permitted route left halts only the work it names; independent authorized work continues.",
		// PRESERVE: the guards beside it.
		"Do not infer permission for publishing, destructive actions, unrelated scope or native consent from this continuity rule.",
		"Report a concrete blocker and the exact decision needed rather than requesting a generic \"continue\".",
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("small variant is missing %q", want)
		}
	}
}

// TestCodexOrchestratorNamesExistingDelegationGates: a Codex install has no
// "hard gate"; its delegation stops are the Delegation Triggers it carries.
func TestCodexOrchestratorNamesExistingDelegationGates(t *testing.T) {
	t.Parallel()

	rendered, err := agentguidance.RenderOrchestratorWithSource(model.AgentCodex, reviewassets.ReviewExecutionContractFor, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, missing := range []string{"hard gate", "hard-gate", "hard delegation gate", "delegation-required", "triggered the gate"} {
		if strings.Contains(strings.ToLower(rendered), missing) {
			t.Errorf("Codex orchestrator names a nonexistent %q", missing)
		}
	}
	for _, want := range []string{
		"#### Delegation Triggers",
		"stop and tell the user that a fired Delegation Trigger requires delegation before continuing.",
		"Do not present inline execution past a fired Delegation Trigger as normal behavior.",
		"It is not the default and it is not a bypass for a fired Delegation Trigger.",
		"When a Delegation Trigger fires and sub-agent tooling is unavailable:",
		"1. Stop the delegated work whose Delegation Trigger fired.",
		"narrow the task so no Delegation Trigger fires before implementation continues.",
		"Do not run triggered work inline as a fallback.",
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("Codex orchestrator is missing %q", want)
		}
	}
}
