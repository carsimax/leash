package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/catalog"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/reviewassets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

const (
	orchestratorOpenMarker       = "<!-- lsh:orchestrator -->"
	legacyOrchestratorOpenMarker = "<!-- lsh:sdd-orchestrator -->"
)

// orchestratorRuntimesForInstall lists every runtime whose installed prompt
// carries the orchestrator.
func orchestratorRuntimesForInstall(t *testing.T) []model.AgentID {
	t.Helper()

	var selected []model.AgentID
	for _, agent := range catalog.AllAgents() {
		adapter, err := agents.NewAdapter(agent.ID)
		if err != nil {
			t.Fatalf("NewAdapter(%q) error = %v", agent.ID, err)
		}
		if adapter.SupportsSystemPrompt() {
			selected = append(selected, agent.ID)
		}
	}
	return selected
}

// installedGuidance returns the path the agent loads guidance from and the
// decoded guidance text inside it.
func installedGuidance(t *testing.T, home string, agent model.AgentID) (string, string) {
	t.Helper()

	adapter, err := agents.NewAdapter(agent)
	if err != nil {
		t.Fatalf("NewAdapter(%q) error = %v", agent, err)
	}
	paths, err := agentguidance.RoutingPathsWithOptions(home, agent, routingGuidanceOptions(home, "", adapter))
	if err != nil || len(paths) == 0 {
		t.Fatalf("RoutingPathsWithOptions(%q) = %v, %v", agent, paths, err)
	}
	raw := readTextFile(t, paths[0])
	if !strings.HasSuffix(paths[0], ".json") {
		return paths[0], raw
	}
	var settings struct {
		Agent map[string]struct {
			Prompt string `json:"prompt"`
		} `json:"agent"`
	}
	if err := json.Unmarshal([]byte(raw), &settings); err != nil {
		t.Fatalf("decode %q error = %v", paths[0], err)
	}
	return paths[0], settings.Agent["gentle-orchestrator"].Prompt
}

func TestInstallAndSyncDeliverOrchestratorOnceForEveryRuntime(t *testing.T) {
	for _, agent := range orchestratorRuntimesForInstall(t) {
		t.Run(string(agent), func(t *testing.T) {
			home := t.TempDir()
			selection := model.Selection{
				Agents:     []model.AgentID{agent},
				Components: []model.ComponentID{model.ComponentPersona},
				Persona:    model.PersonaNeutral,
			}

			runInstallInjectionSteps(t, newTestInstallRuntime(t, home, selection))
			path, prompt := installedGuidance(t, home, agent)
			installed := readTextFile(t, path)

			rendered, err := agentguidance.RenderOrchestratorWithSource(agent, reviewassets.ReviewExecutionContractFor)
			if err != nil {
				t.Fatalf("RenderOrchestrator(%q) error = %v", agent, err)
			}
			// The user-global Claude install delivers a core plus on-demand modules
			// instead of the monolith; every other runtime carries the render whole.
			if agent == model.AgentClaudeCode {
				if got := strings.Count(prompt, "On demand: when "); got == 0 {
					t.Fatalf("Claude core carries no on-demand pointer:\n%s", prompt)
				}
			} else if got := strings.Count(prompt, strings.TrimSpace(rendered)); got != 1 {
				t.Fatalf("installed prompt carries the orchestrator %d times, want 1:\n%s", got, prompt)
			}
			if got := strings.Count(prompt, orchestratorOpenMarker); got != 1 {
				t.Fatalf("orchestrator marker count = %d, want 1", got)
			}
			if strings.Count("\n"+prompt, "\n### ODD protocol") != 1 {
				t.Fatal("installed prompt must carry the ODD protocol exactly once")
			}
			if strings.Index(prompt, orchestratorOpenMarker) > strings.Index(prompt, routingOpenMarker) {
				t.Fatal("orchestrator block must precede the routing block")
			}
			if strings.Contains(prompt, legacyOrchestratorOpenMarker) {
				t.Fatal("install wrote the retired sdd-orchestrator marker")
			}
			if !strings.Contains(prompt, "Use at most one scoped independent read-only assumption challenge") {
				t.Fatal("installed prompt lost the ODD assumption challenge")
			}
			// Receipt-driven development reaches only its runtimes.
			rdd := model.SupportsReceiptDrivenDevelopment(agent)
			for _, marker := range []string{
				"Native Compact Review Orchestration",
				"lsh Provider Defect Handoff",
				"Receipt-driven development is user-owned",
				"lsh review mode enable|disable|status",
				"The native review refuter owns native review claims",
			} {
				if got := strings.Contains(prompt, marker); got != rdd {
					t.Errorf("installed prompt carries %q = %v, want %v", marker, got, rdd)
				}
			}
			if !rdd {
				for _, forbidden := range []string{"lsh review", "review", "receipt", "refuter", "native review"} {
					if strings.Contains(prompt, forbidden) {
						t.Errorf("non-review runtime prompt carries %q", forbidden)
					}
				}
			}

			runInstallInjectionSteps(t, newTestInstallRuntime(t, home, selection))
			if got := readTextFile(t, path); got != installed {
				t.Fatalf("second install changed %s:\n%s", path, got)
			}
			runSyncInjectionSteps(t, home, selection)
			if got := readTextFile(t, path); got != installed {
				t.Fatalf("sync after install changed %s:\n%s", path, got)
			}
			runSyncInjectionSteps(t, home, selection)
			if got := readTextFile(t, path); got != installed {
				t.Fatalf("second sync changed %s:\n%s", path, got)
			}
		})
	}
}
