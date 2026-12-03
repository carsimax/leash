package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/backup"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/communitytool"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/pipeline"
)

const rulesMigrationSeed = "# My notes\n\nkeep this exactly\n\n" +
	"<!-- lsh:persona -->\n## Rules\nold persona\n<!-- /lsh:persona -->\n\n" +
	"<!-- lsh:engram-protocol -->\nold engram\n<!-- /lsh:engram-protocol -->\n"

func isolateRulesSyncHome(t *testing.T, home string) {
	t.Helper()
	restoreHome, restoreBackupHome := osUserHomeDir, backup.UserHomeDirFn
	restoreCommand, restoreLookPath := runCommand, cmdLookPath
	t.Cleanup(func() {
		osUserHomeDir, backup.UserHomeDirFn = restoreHome, restoreBackupHome
		runCommand, cmdLookPath = restoreCommand, restoreLookPath
	})
	osUserHomeDir = func() (string, error) { return home, nil }
	backup.UserHomeDirFn = func() (string, error) { return home, nil }
	runCommand = func(string, ...string) error { return nil }
	cmdLookPath = func(name string) (string, error) { return "/usr/local/bin/" + name, nil }
}

func TestRunSyncMigratesPersonaAndEngramBlocksToRuleFilesIdempotently(t *testing.T) {
	home := t.TempDir()
	isolateRulesSyncHome(t, home)
	promptPath := filepath.Join(home, ".claude", "CLAUDE.md")
	if err := os.MkdirAll(filepath.Dir(promptPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(promptPath, []byte(rulesMigrationSeed), 0o644); err != nil {
		t.Fatal(err)
	}

	args := []string{"--agents", "claude-code"}
	first, err := RunSync(args)
	if err != nil {
		t.Fatalf("RunSync() run 1 error = %v", err)
	}
	if !first.Verify.Ready {
		t.Fatalf("run 1: Verify.Ready = false: %#v", first.Verify)
	}

	got, _ := os.ReadFile(promptPath)
	text := string(got)
	for _, gone := range []string{"lsh:persona", "lsh:engram-protocol", "old persona", "old engram"} {
		if strings.Contains(text, gone) {
			t.Fatalf("CLAUDE.md still holds %q:\n%s", gone, text)
		}
	}
	if !strings.HasPrefix(text, "# My notes\n\nkeep this exactly\n") {
		t.Fatalf("user content outside markers was not preserved:\n%s", text)
	}
	engramRule, err := os.ReadFile(claude.RulePath(home, claude.RuleEngram))
	if err != nil || !strings.Contains(string(engramRule), "mem_save") {
		t.Fatalf("lsh-engram.md missing or empty: %v", err)
	}
	commits, err := os.ReadFile(claude.RulePath(home, claude.RuleCommits))
	if err != nil || !strings.Contains(string(commits), "Co-Authored-By") {
		t.Fatalf("lsh-commits.md missing or wrong: %q, %v", commits, err)
	}
	backups, err := os.ReadDir(filepath.Join(home, ".lsh", "backups"))
	if err != nil || len(backups) == 0 {
		t.Fatalf("migration must take a backup, entries=%d err=%v", len(backups), err)
	}

	engramBefore, commitsBefore := string(engramRule), string(commits)
	second, err := RunSync(args)
	if err != nil {
		t.Fatalf("RunSync() run 2 error = %v", err)
	}
	if !second.NoOp || second.FilesChanged != 0 {
		t.Fatalf("second sync must be a no-op, got NoOp=%v FilesChanged=%d files=%v", second.NoOp, second.FilesChanged, second.ChangedFiles)
	}
	again, _ := os.ReadFile(promptPath)
	if string(again) != text {
		t.Fatalf("CLAUDE.md changed on second sync:\n%s", again)
	}
	e2, _ := os.ReadFile(claude.RulePath(home, claude.RuleEngram))
	c2, _ := os.ReadFile(claude.RulePath(home, claude.RuleCommits))
	if string(e2) != engramBefore || string(c2) != commitsBefore {
		t.Fatal("rule files changed on second sync")
	}
}

func TestRunSyncRollbackRestoresClaudeMDAndRemovesNewRuleFiles(t *testing.T) {
	home := t.TempDir()
	isolateRulesSyncHome(t, home)
	promptPath := filepath.Join(home, ".claude", "CLAUDE.md")
	if err := os.MkdirAll(filepath.Dir(promptPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(promptPath, []byte(rulesMigrationSeed), 0o644); err != nil {
		t.Fatal(err)
	}

	selection := model.Selection{
		Agents:     []model.AgentID{model.AgentClaudeCode},
		Components: []model.ComponentID{model.ComponentEngram, model.ComponentPersona},
	}
	rt, err := newSyncRuntimeWithScope(home, selection, ScopeGlobal)
	if err != nil {
		t.Fatal(err)
	}
	plan := rt.stagePlan()
	plan.Apply = append(plan.Apply, failingSyncStep{})
	result := pipeline.NewOrchestrator(pipeline.DefaultRollbackPolicy()).Execute(plan)
	if result.Err == nil || !result.Rollback.Success {
		t.Fatalf("want forced failure with successful rollback, err=%v rollback=%+v", result.Err, result.Rollback)
	}
	got, _ := os.ReadFile(promptPath)
	if string(got) != rulesMigrationSeed {
		t.Fatalf("rollback did not restore CLAUDE.md:\n%s", got)
	}
	for _, name := range []string{claude.RuleEngram, claude.RuleCommits} {
		if _, err := os.Stat(claude.RulePath(home, name)); !os.IsNotExist(err) {
			t.Fatalf("rollback left %s behind: %v", name, err)
		}
	}
}

func TestSyncBackupTargetsCoverMovedBlocksAndRuleFiles(t *testing.T) {
	home := t.TempDir()
	adapters := []agents.Adapter{claude.NewAdapter()}
	selection := model.Selection{
		Agents:     []model.AgentID{model.AgentClaudeCode},
		Components: []model.ComponentID{model.ComponentEngram, model.ComponentPersona},
	}
	targets, err := syncBackupTargetsScoped(home, "", ScopeGlobal, selection, adapters)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		filepath.Join(home, ".claude", "CLAUDE.md"),
		claude.RulePath(home, claude.RuleEngram),
		claude.RulePath(home, claude.RuleCommits),
		claude.RulePath(home, claude.RuleCodeGraph),
	} {
		if !slices.Contains(targets, want) {
			t.Fatalf("sync backup targets missing %q: %v", want, targets)
		}
	}
}

func TestRunSyncDeselectedCodeGraphRemovesRule(t *testing.T) {
	home := t.TempDir()
	isolateRulesSyncHome(t, home)
	rulePath := claude.RulePath(home, claude.RuleCodeGraph)
	if err := os.MkdirAll(filepath.Dir(rulePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rulePath, []byte("stale\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	selection := model.Selection{
		Agents:         []model.AgentID{model.AgentClaudeCode},
		Components:     []model.ComponentID{model.ComponentPersona},
		CommunityTools: []model.CommunityToolID{},
	}
	rt, err := newSyncRuntimeWithScope(home, selection, ScopeGlobal)
	if err != nil {
		t.Fatal(err)
	}
	result := pipeline.NewOrchestrator(pipeline.DefaultRollbackPolicy()).Execute(rt.stagePlan())
	if result.Err != nil {
		t.Fatalf("sync transaction error = %v", result.Err)
	}
	if _, err := os.Stat(rulePath); !os.IsNotExist(err) {
		t.Fatalf("deselected CodeGraph rule must be removed, stat err = %v", err)
	}
}

func runRulesSyncTransaction(t *testing.T, home string, tools []model.CommunityToolID) pipeline.ExecutionResult {
	t.Helper()
	selection := model.Selection{
		Agents:         []model.AgentID{model.AgentClaudeCode},
		Components:     []model.ComponentID{model.ComponentEngram, model.ComponentPersona},
		CommunityTools: tools,
	}
	rt, err := newSyncRuntimeWithScope(home, selection, ScopeGlobal)
	if err != nil {
		t.Fatal(err)
	}
	return pipeline.NewOrchestrator(pipeline.DefaultRollbackPolicy()).Execute(rt.stagePlan())
}

func snapshotHomeTree(t *testing.T, home string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(home, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(home, path)
		if d.IsDir() {
			// Directories are not compared: rollback may leave empty parents.
			// The pre-sync backup under .lsh/backups is expected new state.
			if rel == filepath.Join(".lsh", "backups") {
				return filepath.SkipDir
			}
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		out[rel] = hex.EncodeToString(sum[:])
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestRunSyncCodeGraphRuleLifecycleSelectDeselectReselect(t *testing.T) {
	home := t.TempDir()
	isolateRulesSyncHome(t, home)
	if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".claude.json"), []byte(`{"mcpServers":{"codegraph":{"command":"codegraph"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cg := claude.RulePath(home, claude.RuleCodeGraph)
	want := communitytool.CodeGraphGuidanceMarkdown() + "\n"
	selected := []model.CommunityToolID{model.CommunityToolCodeGraph}

	if res := runRulesSyncTransaction(t, home, selected); res.Err != nil {
		t.Fatalf("sync 1: %v", res.Err)
	}
	if got, err := os.ReadFile(cg); err != nil || string(got) != want {
		t.Fatalf("after select: rule err=%v identical=%v", err, string(got) == want)
	}

	if res := runRulesSyncTransaction(t, home, []model.CommunityToolID{}); res.Err != nil {
		t.Fatalf("sync 2: %v", res.Err)
	}
	if _, err := os.Stat(cg); !os.IsNotExist(err) {
		t.Fatalf("deselected: codegraph rule must be gone, err=%v", err)
	}
	for _, name := range []string{claude.RuleEngram, claude.RuleCommits} {
		if _, err := os.Stat(claude.RulePath(home, name)); err != nil {
			t.Fatalf("%s must remain after deselect: %v", name, err)
		}
	}

	if res := runRulesSyncTransaction(t, home, selected); res.Err != nil {
		t.Fatalf("sync 3: %v", res.Err)
	}
	if got, err := os.ReadFile(cg); err != nil || string(got) != want {
		t.Fatalf("after reselect: rule err=%v identical=%v", err, string(got) == want)
	}
}

func TestRunSyncRuleWriteFailureLeavesHomeUnchanged(t *testing.T) {
	home := t.TempDir()
	isolateRulesSyncHome(t, home)
	promptPath := filepath.Join(home, ".claude", "CLAUDE.md")
	if err := os.MkdirAll(filepath.Join(claude.RulesDir(home), claude.RuleCodeGraph), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(promptPath, []byte(rulesMigrationSeed), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".claude.json"), []byte(`{"mcpServers":{"codegraph":{"command":"codegraph"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	before := snapshotHomeTree(t, home)

	res := runRulesSyncTransaction(t, home, []model.CommunityToolID{model.CommunityToolCodeGraph})
	if res.Err == nil {
		t.Fatal("sync must fail when the codegraph rule path is a directory")
	}
	after := snapshotHomeTree(t, home)
	if !maps.Equal(before, after) {
		t.Fatalf("home changed after failed sync:\nbefore=%v\nafter=%v", before, after)
	}
}
