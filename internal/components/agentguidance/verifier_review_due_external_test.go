package agentguidance_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/catalog"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/reviewassets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// S1-S2: public renderer checks across the entire supported runtime catalog.
func TestVerifierReviewDueContract(t *testing.T) {
	for _, a := range catalog.AllAgents() {
		t.Run(string(a.ID), func(t *testing.T) {
			text, err := agentguidance.RenderRouting(a.ID)
			if err != nil {
				t.Fatal(err)
			}
			if !model.SupportsReceiptDrivenDevelopment(a.ID) {
				for _, bad := range []string{"review_due", "lsh review mode", "Medium/high relays"} {
					if strings.Contains(text, bad) {
						t.Errorf("non-review guidance carries %q", bad)
					}
				}
				return
			}
			for _, want := range []string{
				"When `review_due` is true (`high_risk`), or when the user explicitly asks for a review",
				"When `review_due` is false, record `review_due_reason` and continue",
				"`under_budget` (medium risk, not a size cap) is not auto-reviewed and stays pending until a high-risk commit or the user asks",
				"assess the open slice first. Review the pending slice only when `review_due` is true or the user explicitly asks; otherwise keep the pending boundary and proceed without starting a review",
				"A task boundary neither authorizes review nor advances a reviewed boundary",
				"report the missing assessment proof, and never infer `review_due` or construct a preflight transition",
				"A medium or high result relays the existing candidate consent only when `review_due` is true or the user explicitly asks",
				"native review runs only on grant, and a decline continues under ordinary policy",
				"Follow the native continuations and authority without bypassing a gate",
				"When review is disabled, start no review and prompt for none; ordinary checks remain",
				"candidate consent stays separate from the mode default",
				"Never toggle the mode automatically",
			} {
				if !strings.Contains(text, want) {
					t.Errorf("missing %q", want)
				}
			}
			for _, bad := range []string{"close the open slice first, assessing and reviewing", "so the high-risk commit is then reviewed alone against the new boundary", "treat the commit as due", "Medium/high relays the existing candidate consent and follows"} {
				if strings.Contains(text, bad) {
					t.Errorf("unconditional review route %q", bad)
				}
			}
		})
	}
}

// S1-S2: real public injection into markdown, JSON and module carriers;
// dump is optional scratch-only differential evidence, not a fixed-commit test.
func TestVerifierReviewDueCarriers(t *testing.T) {
	snapshots := map[string]string{}
	for _, a := range catalog.AllAgents() {
		t.Run(string(a.ID), func(t *testing.T) {
			route, err := agentguidance.RenderRouting(a.ID)
			if err != nil {
				t.Fatal(err)
			}
			snapshots["routing/"+string(a.ID)] = route
			for _, capability := range []string{"capable", "small"} {
				body, err := agentguidance.RenderOrchestratorWithSource(a.ID, reviewassets.ReviewExecutionContractFor)
				if err != nil {
					t.Fatal(err)
				}
				snapshots["orchestrator/"+string(a.ID)+"/"+capability] = body
			}
			for _, modules := range []bool{false, true} {
				if modules && a.ID != model.AgentClaudeCode {
					continue
				}
				root := t.TempDir()
				options := agentguidance.RoutingOptions{ReviewContract: reviewassets.ReviewExecutionContractFor, ClaudeGlobalModules: modules}
				result, err := agentguidance.InjectRoutingWithOptions(root, a.ID, options)
				if err != nil {
					t.Fatal(err)
				}
				carrier := ""
				for _, path := range result.Files {
					raw, err := os.ReadFile(path)
					if err != nil {
						t.Fatal(err)
					}
					body := string(raw)
					if strings.HasSuffix(path, ".json") || strings.HasSuffix(path, ".jsonc") {
						var doc map[string]any
						if json.Unmarshal(raw, &doc) == nil {
							if agents, ok := doc["agent"].(map[string]any); ok {
								if orchestrator, ok := agents["gentle-orchestrator"].(map[string]any); ok {
									if prompt, ok := orchestrator["prompt"].(string); ok {
										carrier += prompt
									}
								}
							}
						}
					} else {
						carrier += body
					}
					rel, err := filepath.Rel(root, path)
					if err != nil {
						t.Fatal(err)
					}
					variant := "default"
					if modules {
						variant = "modules"
					}
					snapshots["installed/"+string(a.ID)+"/"+variant+"/"+rel] = strings.ReplaceAll(body, root, "<ROOT>")
				}
				if modules {
					// The rules and skills delivery splits the routing block across
					// files, so it carries every public routing line, not one run.
					for _, line := range strings.Split(route, "\n") {
						if strings.TrimSpace(line) != "" && !strings.Contains(carrier, line+"\n") {
							t.Fatalf("actual carrier lost a public routing line: %.100q", line)
						}
					}
				} else if !strings.Contains(carrier, route) {
					t.Fatal("actual carrier does not contain exact public routing output")
				}
				again, err := agentguidance.InjectRoutingWithOptions(root, a.ID, options)
				if err != nil {
					t.Fatal(err)
				}
				if again.Changed {
					t.Fatal("second injection changed the carrier")
				}
			}
		})
	}
	if output := os.Getenv("VERIFIER_DUMP"); output != "" {
		data, err := json.MarshalIndent(snapshots, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(output, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
