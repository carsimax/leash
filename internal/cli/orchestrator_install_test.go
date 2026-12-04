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
			if agent != model.AgentClaudeCode {
				if got := strings.Count(prompt, orchestratorOpenMarker); got != 1 {
					t.Fatalf("orchestrator marker count = %d, want 1", got)
				}
				if strings.Index(prompt, orchestratorOpenMarker) > strings.Index(prompt, routingOpenMarker) {
					t.Fatal("orchestrator block must precede the routing block")
				}
			}
			if strings.Count("\n"+prompt, "\n### ODD protocol") != 1 {
				t.Fatal("installed prompt must carry the ODD protocol exactly once")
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
				"Receipt-driven development is user-owned",
				"lsh review mode enable|disable|status",
				"The native review refuter owns native review claims",
			} {
				if got := strings.Contains(prompt, marker); got != rdd {
					t.Errorf("installed prompt carries %q = %v, want %v", marker, got, rdd)
				}
			}
			if strings.Contains(prompt, "Provider Defect Handoff") {
				t.Error("installed prompt carries the retired provider defect handoff")
			}
			if !rdd {
				for _, forbidden := range []string{"lsh review", "review", "receipt", "refuter", "native review"} {
					if strings.Contains(prompt, forbidden) {
						t.Errorf("non-review runtime prompt carries %q", forbidden)
					}
				}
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

func TestRoutingGuidanceOptionsFollowTheOrchestratorMode(t *testing.T) {
	adapter, err := agents.NewAdapter(model.AgentClaudeCode)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name  string
		mode  string
		write bool
		want  bool
	}{
		{name: "no state file defaults to full delegation", want: true},
		{name: "empty mode defaults to full delegation", write: true, want: true},
		{name: "full delegation", mode: state.OrchestratorModeFullDelegation, write: true, want: true},
		{name: "organic", mode: state.OrchestratorModeOrganic, write: true, want: false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			if tt.write {
				if err := state.Write(home, state.InstallState{OrchestratorMode: tt.mode}); err != nil {
					t.Fatal(err)
				}
			}
			if got := routingGuidanceOptions(home, "", adapter).FullDelegation; got != tt.want {
				t.Fatalf("FullDelegation = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSyncReRendersWhenTheOrchestratorModeChanges(t *testing.T) {
	home := installTestHome(t)
	selection := model.Selection{
		Agents:     []model.AgentID{model.AgentClaudeCode},
		Components: []model.ComponentID{model.ComponentPersona},
		Persona:    model.PersonaNeutral,
	}
	setMode := func(mode string) {
		t.Helper()
		if err := state.Write(home, state.InstallState{OrchestratorMode: mode}); err != nil {
			t.Fatal(err)
		}
	}
	guidance := func() string {
		t.Helper()
		return claudeGlobalGuidance(t, home)
	}

	setMode(state.OrchestratorModeOrganic)
	runSyncInjectionSteps(t, home, selection)
	organic := guidance()
	// The orchestrator text is authored as full delegation in both modes; only the routing block differs.
	if !strings.Contains(organic, "Small path: work inline") {
		t.Fatal("organic sync did not install the organic guidance")
	}

	setMode(state.OrchestratorModeFullDelegation)
	runSyncInjectionSteps(t, home, selection)
	full := guidance()
	if got := strings.Count(full, "you never implement"); got != 1 {
		t.Fatalf("full delegation block count = %d, want 1", got)
	}
	if strings.Contains(full, "Small path: work inline") || strings.Contains(full, "**Direct inline:**") {
		t.Fatal("full delegation sync left the organic inline rules in place")
	}

	if changed := runSyncInjectionSteps(t, home, selection); guidance() != full {
		t.Fatalf("repeat sync changed the guidance (changed files %v)", changed)
	}

	setMode(state.OrchestratorModeOrganic)
	runSyncInjectionSteps(t, home, selection)
	if guidance() != organic {
		t.Fatal("switching back to organic did not restore the organic guidance byte for byte")
	}
}
