package agentguidance

import (
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

var organicInlinePhrases = []string{
	"Small path: work inline",
	"Direct inline:",
	"when in doubt work inline",
	"the parent works inline",
	"work inline by default",
	"writes stay inline",
	"parent writes inline",
	"before writing inline",
	"Delegated direct:",
	"fix inline",
}

func TestFullDelegationOrganicRenderIsUnchanged(t *testing.T) {
	organic, err := RenderRoutingMode(model.AgentClaudeCode, false)
	if err != nil {
		t.Fatal(err)
	}
	zero, err := RenderRoutingMode(model.AgentClaudeCode, false)
	if err != nil || zero != organic {
		t.Fatalf("RenderRoutingMode(false) differs from RenderRouting: err=%v", err)
	}
	for _, phrase := range []string{"Small path: work inline", "**Direct inline:**", "when in doubt work inline"} {
		if !strings.Contains(organic, phrase) {
			t.Errorf("organic routing lost %q", phrase)
		}
	}
	orch, err := RenderOrchestratorMode(model.AgentClaudeCode, fakeModuleContract, false)
	if err != nil {
		t.Fatal(err)
	}
	base, err := RenderOrchestratorWithSource(model.AgentClaudeCode, fakeModuleContract)
	if err != nil || orch != base {
		t.Fatalf("RenderOrchestratorMode(false) differs from the organic render: err=%v", err)
	}
	if strings.Contains(orch, "you never implement") {
		t.Fatal("organic orchestrator carries the full delegation block")
	}
}

func TestFullDelegationReplacesTheInlineRules(t *testing.T) {
	routing, err := RenderRoutingMode(model.AgentClaudeCode, true)
	if err != nil {
		t.Fatal(err)
	}
	orch, err := RenderOrchestratorMode(model.AgentClaudeCode, fakeModuleContract, true)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(orch, "you never implement"); got != 1 {
		t.Fatalf("never-implement block count = %d, want 1", got)
	}
	if got := strings.Count(orch, "Never change the orchestrator mode yourself (`lsh orchestrator mode`); only the user does."); got != 1 {
		t.Fatalf("mode rule count = %d, want 1", got)
	}
	if strings.Contains(routing, "small path") {
		t.Fatal("routing still mentions a small path")
	}
	if strings.Contains(routing, "you never implement") {
		t.Fatal("routing repeats the never-implement block")
	}
	for name, text := range map[string]string{"routing": routing, "orchestrator": orch} {
		for _, phrase := range organicInlinePhrases {
			if strings.Contains(text, phrase) {
				t.Errorf("%s still carries the organic phrase %q", name, phrase)
			}
		}
		if strings.Contains(text, "{{") || strings.Contains(text, orchestratorFragmentMarkerToken) {
			t.Errorf("%s carries an unresolved token or fragment marker", name)
		}
	}
	for _, kept := range []string{"## Allowed edit surfaces", "never edit a file yourself", "Task Size decides tracking and risk, never who writes"} {
		if !strings.Contains(orch+routing, kept) {
			t.Errorf("full delegation lost %q", kept)
		}
	}
	for _, kept := range []string{"1. **Authorize.**", "### Task Size", "**Verification trigger:**", "**Parallel writers:**"} {
		if !strings.Contains(routing, kept) {
			t.Errorf("routing lost shared rule %q", kept)
		}
	}
	if !strings.Contains(routing, "bounded `lsh-work` writer") {
		t.Error("routing does not send every change to a bounded writer")
	}
}

func TestFullDelegationCoreIsNotLargerThanOrganic(t *testing.T) {
	organic, err := buildOrchestratorModulesMode(model.AgentClaudeCode, fakeModuleContract, testModuleDir, false)
	if err != nil {
		t.Fatal(err)
	}
	full, err := buildOrchestratorModulesMode(model.AgentClaudeCode, fakeModuleContract, testModuleDir, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(full.core) > len(organic.core) {
		t.Fatalf("full delegation core = %d bytes, organic = %d", len(full.core), len(organic.core))
	}
	var card bool
	for _, module := range full.modules {
		if module.name == "writer" && strings.Contains(module.content, "Writer handoff and launch") && strings.Contains(module.content, "Handoff: pass the task by reference") {
			card = true
		}
	}
	if !card {
		t.Fatal("writer module does not carry the on-demand handoff card")
	}
	if strings.Contains(full.core, "Handoff: pass the task by reference") {
		t.Fatal("the handoff card stayed in the core")
	}
	organicRouting, _ := RenderRoutingMode(model.AgentClaudeCode, false)
	fullRouting, _ := RenderRoutingMode(model.AgentClaudeCode, true)
	if len(fullRouting) > len(organicRouting) {
		t.Fatalf("full delegation routing = %d bytes, organic = %d", len(fullRouting), len(organicRouting))
	}
}

func TestFullDelegationFailsClosedOnDriftedAnchor(t *testing.T) {
	if _, err := projectFullDelegationRouting("## Implementation Routing\n"); err == nil {
		t.Fatal("projection of drifted routing text succeeded")
	}
	if _, err := projectFullDelegationOrchestrator("### Core Role\n", false); err == nil {
		t.Fatal("projection of a drifted orchestrator succeeded")
	}
}
