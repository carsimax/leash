package agentguidance

import (
	"errors"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/capabilitymanifest"
	"github.com/gentleman-programming/gentle-ai/v5/internal/catalog"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

const (
	orchestratorOpenMarker       = "<!-- gentle-ai:" + OrchestratorSectionID + " -->"
	orchestratorCloseMarker      = "<!-- /gentle-ai:" + OrchestratorSectionID + " -->"
	legacyOrchestratorOpenMarker = "<!-- gentle-ai:sdd-orchestrator -->"
	routingOpenMarkerForTest     = "<!-- gentle-ai:" + RoutingSectionID + " -->"
)

// orchestratorRuntimes lists every agent whose installed prompt carries the
// orchestrator.
func orchestratorRuntimes(t *testing.T) []model.AgentID {
	t.Helper()

	var selected []model.AgentID
	for _, agent := range catalog.AllAgents() {
		adapter, err := agents.NewAdapter(agent.ID)
		if err != nil {
			t.Fatalf("NewAdapter(%q) error = %v", agent.ID, err)
		}
		if !adapter.SupportsSystemPrompt() {
			continue
		}
		selected = append(selected, agent.ID)
	}
	if len(selected) != supportedAgentCount {
		t.Fatalf("selected %d orchestrator runtimes, want %d", len(selected), supportedAgentCount)
	}
	return selected
}

// headingCount counts markdown heading lines whose title contains name, so a
// prose reference to a section never counts as a second copy of it.
func headingCount(content, name string) int {
	count := 0
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") && strings.Contains(trimmed, name) {
			count++
		}
	}
	return count
}

func advertisesReviewTransport(t *testing.T, agent model.AgentID) bool {
	t.Helper()

	manifest, err := capabilitymanifest.ForAgent(agent)
	if err != nil {
		t.Fatalf("capabilitymanifest.ForAgent(%q) error = %v", agent, err)
	}
	return manifest.Advertises(capabilitymanifest.ContractReviewTransportV1)
}

func TestRenderExplicitOrchestratorsIgnoreModelCapability(t *testing.T) {
	for _, agent := range orchestratorRuntimes(t) {
		t.Run(string(agent), func(t *testing.T) {
			want, err := RenderOrchestratorWithSource(agent, nil)
			if err != nil {
				t.Fatal(err)
			}
			got, err := RenderOrchestratorWithSource(agent, nil)
			if err != nil || got != want {
				t.Fatal("generic capability changed explicit runtime output", err)
			}
		})
	}
}

func TestInjectRoutingInstallsOrchestratorForEveryRuntime(t *testing.T) {
	t.Parallel()

	for _, agent := range orchestratorRuntimes(t) {
		t.Run(string(agent), func(t *testing.T) {
			t.Parallel()

			result, err := InjectRoutingWithOptions(t.TempDir(), agent, RoutingOptions{})
			if err != nil {
				t.Fatalf("InjectRouting(%q) error = %v", agent, err)
			}
			prompt := deliveredGuidance(t, result.Files[0])

			rendered, err := RenderOrchestrator(agent)
			if err != nil {
				t.Fatalf("RenderOrchestrator(%q) error = %v", agent, err)
			}
			if got := strings.Count(prompt, strings.TrimSpace(rendered)); got != 1 {
				t.Fatalf("installed prompt carries the rendered orchestrator %d times, want 1:\n%s", got, prompt)
			}
			if got := strings.Count(prompt, orchestratorOpenMarker); got != 1 {
				t.Fatalf("orchestrator marker count = %d, want 1", got)
			}
			if strings.Contains(prompt, legacyOrchestratorOpenMarker) {
				t.Fatal("installed prompt carries the retired sdd-orchestrator marker")
			}
			if strings.Index(prompt, orchestratorOpenMarker) > strings.Index(prompt, routingOpenMarkerForTest) {
				t.Fatal("orchestrator block must precede the routing block it points to")
			}
			if strings.Contains(prompt, "{{GENTLE_AI_") {
				t.Fatalf("installed prompt carries an unresolved placeholder:\n%s", prompt)
			}

			for _, heading := range []string{
				"Implementation Routing",
				"ODD protocol",
				"Organic Driven Development Is The Default Workflow",
				"Lossless Blocking Prompts",
				"Delegation Rules",
				"Delegated Verification Gate",
				"Native Checking Contract",
				"Language Domain Contract",
				"Cost and Context Balance",
			} {
				if got := headingCount(prompt, heading); got != 1 {
					t.Errorf("heading %q appears %d times, want 1", heading, got)
				}
			}

			// Receipt-driven development ships only to its runtimes: the
			// provider defect handoff, the user-owned switch, and the native
			// review lifecycle, whose placeholder section every other runtime
			// loses.
			wantReview := 0
			if model.SupportsReceiptDrivenDevelopment(agent) {
				wantReview = 1
			}
			for _, heading := range []string{
				"Gentle AI Provider Defect Handoff",
				"Receipt-driven development is user-owned",
				"Native Compact Review Orchestration",
			} {
				if got := headingCount(prompt, heading); got != wantReview {
					t.Errorf("heading %q appears %d times, want %d", heading, got, wantReview)
				}
			}
			if wantReview == 1 && !strings.Contains(prompt, "--agent "+string(agent)) && !strings.Contains(prompt, "`"+string(agent)+"`") {
				t.Errorf("review contract is not bound to runtime %q", agent)
			}
			if wantReview == 0 && headingCount(prompt, "Review Execution Contract") != 0 {
				t.Error("runtime without review transport kept the review execution placeholder section")
			}

			for _, forbidden := range []string{"SDD Workflow", "SDD Init Guard", "Native SDD Dispatcher Guard", "Artifact Store Mode", "sdd-integration.consent"} {
				if strings.Contains(prompt, forbidden) {
					t.Errorf("installed prompt carries SDD-only content %q", forbidden)
				}
			}
		})
	}
}

func TestInjectRoutingOrchestratorIsIdempotentForEveryRuntime(t *testing.T) {
	t.Parallel()

	for _, agent := range orchestratorRuntimes(t) {
		t.Run(string(agent), func(t *testing.T) {
			t.Parallel()

			targetDir := t.TempDir()
			first, err := InjectRoutingWithOptions(targetDir, agent, RoutingOptions{})
			if err != nil {
				t.Fatal(err)
			}
			afterFirst := readFile(t, first.Files[0])

			second, err := InjectRoutingWithOptions(targetDir, agent, RoutingOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if second.Changed {
				t.Fatal("second identical injection reported a change")
			}
			if got := readFile(t, first.Files[0]); got != afterFirst {
				t.Fatalf("second injection rewrote the prompt:\n%s", got)
			}
		})
	}
}

// Not parallel: it swaps the package-level contract source and restores it
// before any parallel test resumes.
func TestRenderOrchestratorFailsClosedWithoutReviewContractSource(t *testing.T) {
	reviewContractMu.RLock()
	original := reviewContractSource
	reviewContractMu.RUnlock()
	t.Cleanup(func() { SetReviewContractSource(original) })

	SetReviewContractSource(nil)
	if _, err := RenderOrchestrator(model.AgentClaudeCode); !errors.Is(err, ErrMissingReviewContract) {
		t.Fatalf("RenderOrchestrator(claude) error = %v, want ErrMissingReviewContract", err)
	}
}
