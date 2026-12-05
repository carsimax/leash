package agentguidance_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/reviewassets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// The user-global Claude delivery installs rules and skills and migrates the
// marker blocks an earlier install left in CLAUDE.md. These tests cover the
// migration and the planned paths; the shape of the installed files is in
// installed_contract_test.go.

func globalClaudeOptions() agentguidance.RoutingOptions { return installedGlobalOptions() }

const legacyUserText = "# My rules\n\nkeep this user text\n"

// legacyClaudeHome returns a home whose CLAUDE.md holds the two managed
// sections around user text, as an install made before the rules and skills
// delivery left it.
func legacyClaudeHome(t *testing.T) (home, claudeMD string) {
	t.Helper()
	home = t.TempDir()
	claudeMD = filepath.Join(home, ".claude", "CLAUDE.md")
	if err := os.MkdirAll(filepath.Dir(claudeMD), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(claudeMD, []byte(legacyUserText), 0o644); err != nil {
		t.Fatal(err)
	}
	sections := agentguidance.RoutingOptions{ReviewContract: reviewassets.ReviewContractFor}
	if _, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, sections); err != nil {
		t.Fatal(err)
	}
	return home, claudeMD
}

func TestClaudeGlobalDeliveryMovesBlocksOutOfClaudeMD(t *testing.T) {
	home, claudeMD := legacyClaudeHome(t)
	if before := mustReadFile(t, claudeMD); !strings.Contains(before, "<!-- lsh:orchestrator -->") || !strings.Contains(before, "<!-- lsh:agent-routing -->") {
		t.Fatalf("setup: CLAUDE.md lacks the managed sections")
	}

	result, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, globalClaudeOptions())
	if err != nil || !result.Changed {
		t.Fatalf("inject = %+v, %v; want changed", result, err)
	}
	if got := mustReadFile(t, claudeMD); got != legacyUserText {
		t.Errorf("CLAUDE.md = %q, want only the user text", got)
	}
	files := readTree(t, filepath.Join(home, ".claude"))
	if len(files) != 1+len(installedRuleNames)+len(installedSkillNames) {
		t.Errorf("migrated home holds %v, want CLAUDE.md, the rules and the skills", sortedKeys(files))
	}

	again, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, globalClaudeOptions())
	if err != nil || again.Changed || len(again.Files) != 0 {
		t.Fatalf("second inject = %+v, %v; want unchanged", again, err)
	}
	if got := mustReadFile(t, claudeMD); got != legacyUserText {
		t.Errorf("second inject changed CLAUDE.md to %q", got)
	}
}

func TestClaudeGlobalDeliveryMissingClaudeMDIsNeverCreated(t *testing.T) {
	home, files := installGlobalClaude(t)
	if _, ok := files["CLAUDE.md"]; ok {
		t.Fatalf("CLAUDE.md exists after a fresh install under %s", home)
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", "lsh")); !os.IsNotExist(err) {
		t.Fatalf("a fresh install created legacy module storage: %v", err)
	}
}

func TestClaudeGlobalDeliveryPlansEveryPathBeforeWriting(t *testing.T) {
	home := t.TempDir()
	paths, err := agentguidance.RoutingPathsWithOptions(home, model.AgentClaudeCode, globalClaudeOptions())
	if err != nil {
		t.Fatal(err)
	}
	planned := map[string]bool{}
	for _, path := range paths {
		planned[path] = true
	}
	want := []string{filepath.Join(home, ".claude", "CLAUDE.md")}
	for _, name := range installedRuleNames {
		want = append(want, filepath.Join(home, ".claude", "rules", name))
	}
	for _, name := range installedSkillNames {
		want = append(want, filepath.Join(home, ".claude", "skills", name, "SKILL.md"))
	}
	for _, path := range want {
		if !planned[path] {
			t.Errorf("planned paths lack %s", path)
		}
	}
	if entries, err := os.ReadDir(home); err != nil || len(entries) != 0 {
		t.Fatalf("planning touched the disk: %d entries, %v", len(entries), err)
	}

	result, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, globalClaudeOptions())
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range result.Files {
		if !planned[path] {
			t.Errorf("the delivery wrote %s, which was not planned", path)
		}
	}
}

// Workspace scope and every non-global delivery write the managed sections
// into the prompt file and no rules or skills.
func TestClaudeSingleFileDeliveryWritesNoRulesOrSkills(t *testing.T) {
	prompt := installWorkspaceClaude(t)
	for _, want := range []string{"<!-- lsh:orchestrator -->", "<!-- lsh:agent-routing -->", "<!-- lsh:remote-authorization -->"} {
		if strings.Count(prompt, want) != 1 {
			t.Errorf("the prompt file carries %q %d times, want 1", want, strings.Count(prompt, want))
		}
	}
}

// A module directory without a ledger is not ours: nothing is retired, so
// nothing is removed either.
func TestClaudeGlobalDeliveryKeepsModuleDirWithoutLedger(t *testing.T) {
	home := t.TempDir()
	moduleDir := filepath.Join(home, ".claude", "lsh", "orchestrator")
	if err := os.MkdirAll(moduleDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, globalClaudeOptions()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(moduleDir); err != nil {
		t.Fatalf("directory without a ledger must stay: %v", err)
	}
}
