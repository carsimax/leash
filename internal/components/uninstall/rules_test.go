package uninstall

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/reviewassets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
)

func seedRules(t *testing.T, home string, names ...string) {
	t.Helper()
	for _, name := range names {
		writeBatchFile(t, claude.RulePath(home, name), "rule\n")
	}
}

func newRulesService(t *testing.T, home string) *Service {
	t.Helper()
	t.Setenv("HOME", home)
	svc, err := NewService(home, t.TempDir(), "dev")
	if err != nil {
		t.Fatal(err)
	}
	svc.snapshotter = stubSnapshotter{}
	return svc
}

func TestCompleteUninstallRemovesLshRuleFilesAndEmptyRulesDir(t *testing.T) {
	home := t.TempDir()
	seedRules(t, home, claude.RuleEngram, claude.RuleCommits, claude.RuleCodeGraph)
	writeBatchFile(t, filepath.Join(home, ".claude", "CLAUDE.md"), "keep\n\n<!-- lsh:codegraph-guidance -->\nold\n<!-- /lsh:codegraph-guidance -->\n")

	if _, err := newRulesService(t, home).CompleteUninstall(); err != nil {
		t.Fatalf("CompleteUninstall: %v", err)
	}
	if _, err := os.Stat(claude.RulesDir(home)); !os.IsNotExist(err) {
		t.Fatalf("rules dir should be removed when empty, stat err = %v", err)
	}
	got, _ := os.ReadFile(filepath.Join(home, ".claude", "CLAUDE.md"))
	if string(got) != "keep\n" {
		t.Fatalf("CLAUDE.md = %q, want user content only", got)
	}
}

func TestCompleteUninstallKeepsUserRulesAndRulesDir(t *testing.T) {
	home := t.TempDir()
	seedRules(t, home, claude.RuleEngram, claude.RuleCommits, claude.RuleCodeGraph)
	user := filepath.Join(claude.RulesDir(home), "mine.md")
	writeBatchFile(t, user, "mine\n")

	if _, err := newRulesService(t, home).CompleteUninstall(); err != nil {
		t.Fatalf("CompleteUninstall: %v", err)
	}
	if _, err := os.Stat(user); err != nil {
		t.Fatalf("user rule removed: %v", err)
	}
	for _, name := range []string{claude.RuleEngram, claude.RuleCommits, claude.RuleCodeGraph} {
		if _, err := os.Stat(claude.RulePath(home, name)); !os.IsNotExist(err) {
			t.Fatalf("%s not removed: %v", name, err)
		}
	}
}

func TestPartialUninstallRemovesOnlyTheComponentRule(t *testing.T) {
	home := t.TempDir()
	seedRules(t, home, claude.RuleEngram, claude.RuleCommits, claude.RuleCodeGraph)

	svc := newRulesService(t, home)
	if _, err := svc.PartialUninstall([]model.AgentID{model.AgentClaudeCode}, []model.ComponentID{model.ComponentPersona}); err != nil {
		t.Fatalf("PartialUninstall(persona): %v", err)
	}
	if _, err := os.Stat(claude.RulePath(home, claude.RuleCommits)); !os.IsNotExist(err) {
		t.Fatalf("lsh-commits.md not removed: %v", err)
	}
	for _, name := range []string{claude.RuleEngram, claude.RuleCodeGraph} {
		if _, err := os.Stat(claude.RulePath(home, name)); err != nil {
			t.Fatalf("%s must survive a persona-only uninstall: %v", name, err)
		}
	}
	if _, err := svc.PartialUninstall([]model.AgentID{model.AgentClaudeCode}, []model.ComponentID{model.ComponentEngram}); err != nil {
		t.Fatalf("PartialUninstall(engram): %v", err)
	}
	if _, err := os.Stat(claude.RulePath(home, claude.RuleEngram)); !os.IsNotExist(err) {
		t.Fatalf("lsh-engram.md not removed: %v", err)
	}
	if _, err := os.Stat(claude.RulePath(home, claude.RuleCodeGraph)); err != nil {
		t.Fatalf("codegraph rule must survive a partial uninstall: %v", err)
	}
}

func TestCompleteUninstallLeavesUserRuleByteIdentical(t *testing.T) {
	home := t.TempDir()
	seedRules(t, home, claude.RuleEngram, claude.RuleCommits, claude.RuleCodeGraph)
	user := filepath.Join(claude.RulesDir(home), "my-rule.md")
	writeBatchFile(t, user, "my rule\nline two\n")

	if _, err := newRulesService(t, home).CompleteUninstall(); err != nil {
		t.Fatalf("CompleteUninstall: %v", err)
	}
	if got, err := os.ReadFile(user); err != nil || string(got) != "my rule\nline two\n" {
		t.Fatalf("user rule changed: %q, %v", got, err)
	}
	for _, name := range []string{claude.RuleEngram, claude.RuleCommits, claude.RuleCodeGraph} {
		if _, err := os.Stat(claude.RulePath(home, name)); !os.IsNotExist(err) {
			t.Fatalf("%s not removed: %v", name, err)
		}
	}
	if _, err := os.Stat(claude.RulesDir(home)); err != nil {
		t.Fatalf("rules dir must remain: %v", err)
	}
}

// A complete Claude removal removes the orchestrator and routing rules and
// the lsh skills that replaced their CLAUDE.md blocks, and keeps user files in
// the same directories.
func TestCompleteClaudeUninstallRemovesOrchestratorRulesAndSkills(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if _, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, agentguidance.RoutingOptions{
		ClaudeGlobalModules: true, ReviewContract: reviewassets.ReviewExecutionContractFor,
	}); err != nil {
		t.Fatal(err)
	}
	userRule := filepath.Join(home, ".claude", "rules", "mine.md")
	userSkill := filepath.Join(home, ".claude", "skills", "my-skill", "SKILL.md")
	for _, path := range []string{userRule, userSkill} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil || os.WriteFile(path, []byte("user\n"), 0o644) != nil {
			t.Fatalf("write %s", path)
		}
	}
	if err := state.Write(home, state.InstallState{InstalledAgents: []string{string(model.AgentClaudeCode)}}); err != nil {
		t.Fatal(err)
	}
	svc, err := NewService(home, t.TempDir(), "dev")
	if err != nil {
		t.Fatal(err)
	}
	svc.snapshotter = &recordingSnapshotter{}
	if _, err := svc.PartialUninstall([]model.AgentID{model.AgentClaudeCode}, nil); err != nil {
		t.Fatal(err)
	}
	for _, name := range agentguidance.ClaudeGlobalRuleNames() {
		if _, err := os.Lstat(filepath.Join(home, ".claude", "rules", name)); !os.IsNotExist(err) {
			t.Errorf("rule %s survived: %v", name, err)
		}
	}
	for _, name := range agentguidance.ClaudeGlobalSkillNames() {
		if _, err := os.Lstat(filepath.Join(home, ".claude", "skills", name)); !os.IsNotExist(err) {
			t.Errorf("skill %s survived: %v", name, err)
		}
	}
	for _, path := range []string{userRule, userSkill} {
		if readTestFile(t, path) != "user\n" {
			t.Errorf("user file %s changed", path)
		}
	}
}
