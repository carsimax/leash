package agentguidance

import (
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/catalog"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// rddOnlyHeadings are the sections receipt-driven development owns. They reach
// the prompt of a review runtime exactly once and never any other runtime.
var rddOnlyHeadings = []string{
	"Native Compact Review Orchestration",
	"Receipt-driven development is user-owned",
}

// rddVocabulary is every phrase that would hand a non-review runtime a piece of
// the review lifecycle: its commands, consent envelope, receipts, lenses, the
// refuter, or a review on/off branch. Matching is case-insensitive, except for
// the acronyms, which are matched exactly so ordinary words never collide.
var rddVocabulary = []string{
	"Native Compact Review Orchestration",
	"Review Execution Contract",
	"Provider Defect Handoff",
	"receipt-driven development",
	"Receipt-driven development is user-owned",
	"lsh review",
	"review assess",
	"review_due",
	"review-integration",
	"consent/v3",
	"receipt",
	"refuter",
	"lens",
	"native review",
}

var rddAcronyms = []string{"review", "RAR"}

// assertNoRDDContent fails for every review phrase content carries.
func assertNoRDDContent(t *testing.T, content string) {
	t.Helper()

	lower := strings.ToLower(content)
	for _, forbidden := range rddVocabulary {
		if strings.Contains(lower, strings.ToLower(forbidden)) {
			t.Errorf("non-review runtime carries review content %q", forbidden)
		}
	}
	for _, forbidden := range rddAcronyms {
		if strings.Contains(content, forbidden) {
			t.Errorf("non-review runtime carries review content %q", forbidden)
		}
	}
}

// oddContractClauses are ODD instructions every runtime keeps, review or not.
var oddContractClauses = []string{
	"### ODD protocol (in this order, on every request)",
	"Run at most one scoped, independent, read-only challenge of a high-consequence premise that is unproven",
	"deterministic failures need fixes, not model debate.",
	"Organic Driven Development Is The Default Workflow",
	"Delegated Verification Gate",
	"Native Checking Contract",
	"Lossless Blocking Prompts",
	"Delegation Rules",
	"### Delegation Triggers", // pain-point-iteration S9 C4 dropped "Mandatory" from the heading; S2 (rules-rewrite) moved the one owner to the routing block
	"Language Domain Contract",
	"Cost and Context Balance",
	"Delivery follows work units",
	"The parent spot check",
	"independent verifier",
}

func TestRDDRuntimeSetMatchesReviewTransportManifest(t *testing.T) {
	t.Parallel()

	for _, agent := range catalog.AllAgents() {
		if got, want := model.SupportsReceiptDrivenDevelopment(agent.ID), advertisesReviewTransport(t, agent.ID); got != want {
			t.Errorf("SupportsReceiptDrivenDevelopment(%q) = %v, but the capability manifest advertises review transport = %v", agent.ID, got, want)
		}
	}
}

func TestInstalledPromptCarriesRDDOnlyOnRDDRuntimes(t *testing.T) {
	t.Parallel()

	for _, agent := range orchestratorRuntimes(t) {
		t.Run(string(agent), func(t *testing.T) {
			t.Parallel()

			result, err := InjectRoutingWithOptions(t.TempDir(), agent, RoutingOptions{})
			if err != nil {
				t.Fatalf("InjectRouting(%q) error = %v", agent, err)
			}
			prompt := deliveredGuidance(t, result.Files[0])

			for _, clause := range oddContractClauses {
				if !strings.Contains(prompt, clause) {
					t.Errorf("installed prompt is missing ODD clause %q", clause)
				}
			}

			if model.SupportsReceiptDrivenDevelopment(agent) {
				for _, heading := range rddOnlyHeadings {
					if got := headingCount(prompt, heading); got != 1 {
						t.Errorf("review heading %q appears %d times, want 1", heading, got)
					}
				}
				for _, want := range []string{
					"The native review refuter owns native review claims, so the challenge neither duplicates nor bypasses it.",
					"lsh review mode enable|disable|status",
					"lsh review assess --cwd <repo> --agent " + string(agent) + " --json",
					"**Review on**",
				} {
					if !strings.Contains(prompt, want) {
						t.Errorf("review runtime prompt is missing %q", want)
					}
				}
				return
			}

			assertNoRDDContent(t, prompt)
		})
	}
}

func TestRenderRoutingGatesRDDByRuntime(t *testing.T) {
	t.Parallel()

	for _, agent := range catalog.AllAgents() {
		t.Run(string(agent.ID), func(t *testing.T) {
			t.Parallel()

			rendered, err := RenderRouting(agent.ID)
			if err != nil {
				t.Fatalf("RenderRouting(%q) error = %v", agent.ID, err)
			}
			for _, want := range []string{
				"### ODD protocol (in this order, on every request)",
				"Run at most one scoped, independent, read-only challenge of a high-consequence premise that is unproven, even in a small security-critical change. Name the premise, the evidence and the consequence, and start no debate loop; deterministic failures need fixes, not model debate.",
				"Run applicable functional checks per task",
				"no existing delivery gate is skipped",
			} {
				if !strings.Contains(rendered, want) {
					t.Errorf("routing is missing ODD clause %q", want)
				}
			}

			hasRDD := strings.Contains(rendered, "Receipt-driven development is user-owned")
			if want := model.SupportsReceiptDrivenDevelopment(agent.ID); hasRDD != want {
				t.Fatalf("routing carries the review switch = %v, want %v", hasRDD, want)
			}
			if model.SupportsReceiptDrivenDevelopment(agent.ID) {
				return
			}
			assertNoRDDContent(t, rendered)
		})
	}
}

// The provider defect handoff was retired with its shared reference: no
// runtime receives it, review runtime or not.
func TestInstalledPromptCarriesNoProviderDefectHandoff(t *testing.T) {
	t.Parallel()

	for _, agent := range orchestratorRuntimes(t) {
		t.Run(string(agent), func(t *testing.T) {
			t.Parallel()

			result, err := InjectRoutingWithOptions(t.TempDir(), agent, RoutingOptions{})
			if err != nil {
				t.Fatalf("InjectRouting(%q) error = %v", agent, err)
			}
			prompt := deliveredGuidance(t, result.Files[0])
			for _, retired := range []string{"Provider Defect Handoff", "provider-defect-report", "report_and_continue"} {
				if strings.Contains(prompt, retired) {
					t.Errorf("installed prompt for %q still carries the retired %q", agent, retired)
				}
			}
		})
	}
}
