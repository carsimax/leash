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
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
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
	// The user-global Claude install leaves no CLAUDE.md of its own.
	raw := readOptionalFile(t, paths[0])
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
			var installed string
			current := func() string { return readTextFile(t, path) }
			if agent == model.AgentClaudeCode {
				// The user-global Claude install delivers rules and skills and
				// leaves CLAUDE.md out; read what Claude Code loads from them.
				prompt = claudeGlobalGuidance(t, home)
				installed = prompt
				current = func() string { return claudeGlobalGuidance(t, home) }
				if claudeMD := readOptionalFile(t, path); strings.Contains(claudeMD, "<!-- lsh:") {
					t.Fatalf("CLAUDE.md still carries lsh blocks:\n%s", claudeMD)
				}
			} else {
				installed = readTextFile(t, path)
			}

			rendered, err := agentguidance.RenderOrchestratorWithSource(agent, reviewassets.ReviewContractFor)
			if err != nil {
				t.Fatalf("RenderOrchestrator(%q) error = %v", agent, err)
			}
			// The user-global Claude install delivers rules plus on-demand skills
			// instead of the monolith; every other runtime carries the render whole.
			if agent == model.AgentClaudeCode {
				requireClaudeRulesDelivered(t, home)
				for _, name := range agentguidance.ClaudeGlobalSkillNames() {
					if !strings.Contains(claudeRulesGuidance(t, home), "`"+name+"`") {
						t.Errorf("no rule points at the on-demand skill %s", name)
					}
				}
			} else {
				if got := strings.Count(prompt, strings.TrimSpace(rendered)); got != 1 {
					t.Fatalf("installed prompt carries the orchestrator %d times, want 1:\n%s", got, prompt)
				}
				if got := strings.Count(prompt, orchestratorOpenMarker); got != 1 {
					t.Fatalf("orchestrator marker count = %d, want 1", got)
				}
				if strings.Index(prompt, orchestratorOpenMarker) > strings.Index(prompt, routingOpenMarker) {
					t.Fatal("orchestrator block must precede the routing block")
				}
			}
			if strings.Contains(prompt, legacyOrchestratorOpenMarker) {
				t.Fatal("install wrote the retired sdd-orchestrator marker")
			}

			runInstallInjectionSteps(t, newTestInstallRuntime(t, home, selection))
			if got := current(); got != installed {
				t.Fatalf("second install changed %s:\n%s", path, got)
			}
			runSyncInjectionSteps(t, home, selection)
			if got := current(); got != installed {
				t.Fatalf("sync after install changed %s:\n%s", path, got)
			}
			runSyncInjectionSteps(t, home, selection)
			if got := current(); got != installed {
				t.Fatalf("second sync changed %s:\n%s", path, got)
			}
		})
	}
}

// A state file written by an older release may still hold the retired organic
// mode. Break: a sync that fails on it, or that installs anything other than the
// full-delegation guidance.
func TestSyncRendersFullDelegationForEveryStoredOrchestratorMode(t *testing.T) {
	selection := model.Selection{
		Agents:     []model.AgentID{model.AgentClaudeCode},
		Components: []model.ComponentID{model.ComponentPersona},
		Persona:    model.PersonaNeutral,
	}
	render := func(stored string) string {
		t.Helper()
		home := installTestHome(t)
		if err := state.Write(home, state.InstallState{OrchestratorMode: stored}); err != nil {
			t.Fatal(err)
		}
		runSyncInjectionSteps(t, home, selection)
		return claudeGlobalGuidance(t, home)
	}

	full := render(state.OrchestratorModeFullDelegation)
	if strings.TrimSpace(full) == "" {
		t.Fatal("full delegation rendered no guidance")
	}
	for _, stored := range []string{"", "organic", "bogus"} {
		if got := render(stored); got != full {
			t.Errorf("stored mode %q rendered different guidance than full delegation", stored)
		}
	}
}
