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

func TestFullDelegationReplacesTheInlineRules(t *testing.T) {
	routing, err := RenderRouting(model.AgentClaudeCode)
	if err != nil {
		t.Fatal(err)
	}
	orch, err := RenderOrchestratorWithSource(model.AgentClaudeCode, fakeModuleContract)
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
	for _, kept := range []string{"## Allowed edit surfaces", "never edit a file yourself", "Size decides tracking and risk, never who writes"} {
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

// The writer handoff is on-demand text: it fills the writer module and leaves
// the core.
func TestFullDelegationHandoffIsOnDemand(t *testing.T) {
	bundle, err := buildOrchestratorModules(model.AgentClaudeCode, fakeModuleContract, testModuleDir)
	if err != nil {
		t.Fatal(err)
	}
	var card bool
	for _, module := range bundle.modules {
		if module.name == "writer" && strings.Contains(module.content, "Writer handoff and launch") && strings.Contains(module.content, "Hand off by reference, not by paraphrase.") {
			card = true
		}
	}
	if !card {
		t.Fatal("writer module does not carry the on-demand handoff")
	}
	if strings.Contains(bundle.core, "Hand off by reference, not by paraphrase.") {
		t.Fatal("the handoff stayed in the core")
	}
}
