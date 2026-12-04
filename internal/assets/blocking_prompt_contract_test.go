package assets

import (
	"fmt"
	"strings"
	"testing"
)

type blockingPromptRoute struct {
	nativeTool string
}

var blockingPromptRoutes = map[string]blockingPromptRoute{
	"claude/orchestrator.md": {nativeTool: "`AskUserQuestion`"},
}

func TestCoordinatorOrchestratorsCarryLosslessBlockingPromptRule(t *testing.T) {
	allPaths := allODDOrchestratorAssetPaths(t)
	if len(allPaths) != len(blockingPromptRoutes) {
		t.Fatalf("discovered %d orchestrator variants, but %d have an explicit blocking-prompt route; classify every variant",
			len(allPaths), len(blockingPromptRoutes))
	}

	for _, path := range allPaths {
		route, classified := blockingPromptRoutes[path]
		if !classified {
			t.Fatalf("unclassified orchestrator variant %q; native/fallback routing must fail closed", path)
		}

		t.Run(path, func(t *testing.T) {
			contract := blockingPromptContractSection(t, path)
			for _, required := range []string{
				"complete user-facing choice envelope",
				"why input is required",
				"every group and question in original order",
				"including every group header",
				"every option label and description",
				"exact allowed-answer domain",
				"Never summarize, abbreviate, reorder, relabel, merge, or omit choices",
				"Never silently split an atomic business choice",
				"COMPLETE choice envelope as a plain chat or terminal response",
				"unavailable, denied, the runtime is noninteractive",
				"question-count, option-count, or text-length limits",
				"Then STOP",
				"Do not choose, default, infer, launch dependent work, or continue",
				"Accept an answer only when each response belongs to the exact allowed-answer domain",
				"free text or multi-select only when the original prompt allowed it",
				"request for information, not a candidate answer",
				"answer it directly from the envelope already held",
				"re-present the complete choice envelope and keep waiting",
				"invalid or ambiguous",
				"same blocked actor exactly once",
			} {
				if !strings.Contains(contract, required) {
					t.Errorf("lossless blocking-prompt contract missing %q", required)
				}
			}

			if route.nativeTool == "" {
				const fallbackOnly = "This variant has no classified native question UI for this contract; always use the plain chat or terminal fallback below."
				if !strings.Contains(contract, fallbackOnly) {
					t.Errorf("fallback-only variant missing explicit route %q", fallbackOnly)
				}
				return
			}

			for _, required := range []string{
				fmt.Sprintf("The classified native question UI is %s.", route.nativeTool),
				"Use it only when it is available in the current interactive runtime",
				"exactly representable in one grouped interaction",
			} {
				if !strings.Contains(contract, required) {
					t.Errorf("native route missing %q", required)
				}
			}
		})
	}
}

// TestCoordinatorOrchestratorsCarryClosedSingleSelectDomainContract guards
// issue #3070: the closed-domain rule lives inside the existing Native route
// and Answer validation clauses. The ordinal alias domain must be EXPLICIT
// (not "for example") per Matere413's review on 2026-08-14. The issue's
// reproduction (`la 1`) must be present.
func TestCoordinatorOrchestratorsCarryClosedSingleSelectDomainContract(t *testing.T) {
	for _, path := range allODDOrchestratorAssetPaths(t) {
		t.Run(path, func(t *testing.T) {
			contract := blockingPromptContractSection(t, path)
			for _, required := range []string{
				"closed domain of a single-select envelope",
				"EXACTLY ONE presented option",
				"reject zero matches and reject multiple matches",
				"canonical internal token once",
				"Accepted ordinal aliases, for each presented option index N",
				"the bare numeral `N`",
				"`la N`",
				"`opción N`",
				"`first` is additionally accepted for index 1",
			} {
				if !strings.Contains(contract, required) {
					t.Errorf("%s missing closed-domain amendment %q", path, required)
				}
			}
			// Matere413: ordinal alias domain must be explicit, not "for example".
			if strings.Contains(contract, "Ordinal aliases") && strings.Contains(contract, "for example") {
				idx := strings.Index(contract, "Ordinal aliases")
				end := strings.Index(contract[idx:], "\n")
				if end < 0 {
					end = len(contract)
				} else {
					end += idx
				}
				if strings.Contains(contract[idx:end], "for example") {
					t.Errorf("%s uses 'for example' for ordinal aliases (Matere413: must be explicit list)", path)
				}
			}
		})
	}
}

func TestNativeBlockingPromptRulesRetainInteractiveUIWithFailClosedFallback(t *testing.T) {
	tests := []struct {
		name string
		path string
		tool string
	}{
		{name: "Claude", path: "claude/orchestrator.md", tool: "`AskUserQuestion`"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			contract := blockingPromptContractSection(t, tt.path)
			if !strings.Contains(contract, "The classified native question UI is "+tt.tool+".") {
				t.Fatalf("%s does not retain its native interactive question UI", tt.path)
			}
			for _, scenario := range []string{
				"unavailable",
				"denied",
				"the runtime is noninteractive",
				"question-count, option-count, or text-length limits",
			} {
				if !strings.Contains(contract, scenario) {
					t.Errorf("%s has no complete fallback for %s", tt.path, scenario)
				}
			}
		})
	}
}

// The provider defect handoff and its shared reference were retired: the
// orchestrator relays blocking prompts and nothing else. Break: reintroducing
// the handoff heading, the reference path or its consent tokens.
func TestOrchestratorsCarryNoProviderDefectHandoff(t *testing.T) {
	for _, path := range allODDOrchestratorAssetPaths(t) {
		content := MustRead(path)
		for _, retired := range []string{
			"Provider Defect Handoff", "provider-defect-report", "report_and_continue",
			"continue_without_reporting", "stop_here", "Gentleman-Programming/gentle-ai",
		} {
			if strings.Contains(content, retired) {
				t.Errorf("%s still carries the retired provider defect handoff text %q", path, retired)
			}
		}
	}
	if _, err := Read("skills/_shared/provider-defect-report.md"); err == nil {
		t.Error("the shared provider defect report reference is still embedded")
	}
}

func blockingPromptContractSection(t *testing.T, path string) string {
	t.Helper()
	const heading = "### Lossless Blocking Prompts"
	content := MustRead(path)
	start := strings.Index(content, heading)
	if start == -1 {
		t.Fatalf("%s missing %q", path, heading)
	}
	contract := content[start:]
	if end := strings.Index(contract[len(heading):], "\n##"); end >= 0 {
		contract = contract[:len(heading)+end]
	}
	return contract
}
