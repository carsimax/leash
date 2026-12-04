package communitytool

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

func TestInjectCodeGraphGuidanceMigratesMarkerBlockToRule(t *testing.T) {
	home := t.TempDir()
	mustWrite(t, filepath.Join(home, ".claude", "settings.json"), `{}`)
	promptPath := filepath.Join(home, ".claude", "CLAUDE.md")
	mustWrite(t, promptPath, "user notes\n\n<!-- lsh:codegraph-guidance -->\nold\n<!-- /lsh:codegraph-guidance -->\n\n<!-- lsh:orchestrator -->\nO\n<!-- /lsh:orchestrator -->\n")

	result, err := InjectCodeGraphGuidance(home)
	if err != nil || !result.Changed {
		t.Fatalf("InjectCodeGraphGuidance() = %+v, %v", result, err)
	}
	got, _ := os.ReadFile(promptPath)
	if want := "user notes\n\n<!-- lsh:orchestrator -->\nO\n<!-- /lsh:orchestrator -->\n"; string(got) != want {
		t.Fatalf("CLAUDE.md = %q, want %q", got, want)
	}
	assertClaudeCodeGraphRule(t, home)

	second, err := InjectCodeGraphGuidance(home)
	if err != nil || second.Changed {
		t.Fatalf("second InjectCodeGraphGuidance() = %+v, %v; want no-op", second, err)
	}
}

func TestInjectCodeGraphGuidanceIfSelectedWritesRuleOnlyWhenSelected(t *testing.T) {
	home := t.TempDir()
	mustWrite(t, filepath.Join(home, ".claude", "settings.json"), `{}`)
	if _, err := InjectCodeGraphGuidanceIfSelected(home, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(claude.RulePath(home, claude.RuleCodeGraph)); !os.IsNotExist(err) {
		t.Fatalf("rule must not be written when CodeGraph is not selected, stat err = %v", err)
	}
	if _, err := InjectCodeGraphGuidanceIfSelected(home, []model.CommunityToolID{model.CommunityToolCodeGraph}); err != nil {
		t.Fatal(err)
	}
	assertClaudeCodeGraphRule(t, home)
	if _, err := os.Stat(filepath.Join(home, ".claude", "CLAUDE.md")); !os.IsNotExist(err) {
		t.Fatalf("CLAUDE.md must not be created, stat err = %v", err)
	}
}

func TestRuleCountsAsManagedGuidanceAndWiring(t *testing.T) {
	home := t.TempDir()
	mustWrite(t, filepath.Join(home, ".claude.json"), `{"mcpServers":{"codegraph":{"command":"codegraph"}}}`)
	mustWrite(t, filepath.Join(home, ".claude", "settings.json"), `{}`)
	if HasManagedCodeGraphGuidance(home) {
		t.Fatal("no guidance expected before the rule exists")
	}
	if _, err := InjectCodeGraphGuidance(home); err != nil {
		t.Fatal(err)
	}
	if !HasManagedCodeGraphGuidance(home) || !HasAnyCodeGraphGuidance(home) {
		t.Fatal("rule file must count as managed guidance")
	}
	status := DetectStatus(model.CommunityToolCodeGraph, home, DetectorFunc(func(string) (string, error) { return "/bin/codegraph", nil }))
	agent := findAgentStatus(t, status, model.AgentClaudeCode)
	if !agent.Configured || agent.Status != AgentStatusConfigured {
		t.Fatalf("claude status = %#v, want configured via the rule file", agent)
	}
	paths := CodeGraphManagedPaths(home)
	if !strings.Contains(strings.Join(paths, "\n"), claude.RulePath(home, claude.RuleCodeGraph)) {
		t.Fatalf("CodeGraphManagedPaths %v must include the rule path for backup", paths)
	}
}

func TestRemoveClaudeCodeGraphRule(t *testing.T) {
	home := t.TempDir()
	mustWrite(t, filepath.Join(home, ".claude", "settings.json"), `{}`)
	if _, err := InjectCodeGraphGuidance(home); err != nil {
		t.Fatal(err)
	}
	removed, err := RemoveClaudeCodeGraphRule(home)
	if err != nil || !removed {
		t.Fatalf("RemoveClaudeCodeGraphRule() = %v, %v", removed, err)
	}
	if _, err := os.Stat(claude.RulesDir(home)); !os.IsNotExist(err) {
		t.Fatalf("empty rules dir should be removed, stat err = %v", err)
	}
	if removed, err := RemoveClaudeCodeGraphRule(home); err != nil || removed {
		t.Fatalf("second removal = %v, %v; want no-op", removed, err)
	}
}

// Break: refreshing the CodeGraph rule when the CLI exists but no agent has CodeGraph
// wired, or not refreshing it once the MCP server is configured.
func TestRefreshCodeGraphGuidanceIfConfiguredNeedsConfiguredTool(t *testing.T) {
	cliOnly := DetectorFunc(func(string) (string, error) { return "/bin/codegraph", nil })
	home := t.TempDir()
	mustWrite(t, filepath.Join(home, ".claude", "settings.json"), `{}`)
	if _, configured, err := RefreshCodeGraphGuidanceIfConfigured(home, cliOnly); err != nil || configured {
		t.Fatalf("unconfigured refresh = configured %v, %v", configured, err)
	}
	if _, err := os.Stat(claude.RulePath(home, claude.RuleCodeGraph)); !os.IsNotExist(err) {
		t.Fatalf("rule written without CodeGraph configured: %v", err)
	}
	mustWrite(t, filepath.Join(home, ".claude.json"), `{"mcpServers":{"codegraph":{"command":"codegraph"}}}`)
	if _, configured, err := RefreshCodeGraphGuidanceIfConfigured(home, cliOnly); err != nil || !configured {
		t.Fatalf("configured refresh = configured %v, %v", configured, err)
	}
	assertClaudeCodeGraphRule(t, home)
}
