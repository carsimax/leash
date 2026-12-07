package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/pipeline"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
	"github.com/gentleman-programming/gentle-ai/v5/internal/statecoord"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
	"github.com/gentleman-programming/gentle-ai/v5/internal/verify"
)

// contractC2Home points HOME at a fresh directory, keeps the scope and
// channel environment empty and makes every tool lookup fail, so a sync runs
// no external program.
func contractC2Home(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("LSH_INSTALL_SCOPE", "")
	t.Setenv("LSH_CHANNEL", "")
	previous := cmdLookPath
	cmdLookPath = func(string) (string, error) { return "", exec.ErrNotFound }
	t.Cleanup(func() { cmdLookPath = previous })
	return home
}

// contractC2Tree returns every regular file under root with its content.
func contractC2Tree(t *testing.T, root string) map[string]string {
	t.Helper()
	tree := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		tree[filepath.ToSlash(rel)] = string(data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

// contractC2WithoutVolatile drops the backup store and the state file, which
// change on every run, from a tree.
func contractC2WithoutVolatile(tree map[string]string) map[string]string {
	out := map[string]string{}
	for path, data := range tree {
		if strings.HasPrefix(path, ".lsh/") {
			continue
		}
		out[path] = data
	}
	return out
}

func contractC2BackupDirs(t *testing.T, home string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(home, ".lsh", "backups"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	return names
}

func contractC2WriteState(t *testing.T, home, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(home, ".lsh"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".lsh", "state.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

type contractC2FailingStep struct{}

func (contractC2FailingStep) ID() string { return "contract:c2:failing" }
func (contractC2FailingStep) Run() error { return errors.New("contract c2 boom") }

const contractC2SyncHelp = `USAGE
  lsh sync [flags]

FLAGS
  --agent, --agents <list>           Agents to sync
  --skill, --skills <list>           Skills to sync
  --strict-tdd                       Retired (rejected); applicable test-first ODD is default
  --include-permissions              Include permissions component
  --scope global|workspace           Sync scope (env: LSH_INSTALL_SCOPE)
                                     workspace refreshes only workspace-scoped files and never mutates global state, backups, plugins, or routing guidance; components managed only globally are skipped
  --dry-run                          Preview plan without executing
  --help, -h                         Show this help
`

const contractC2SyncUsage = "Usage of sync:\n" +
	"  -agent value\n    \tcomma-separated list\n" +
	"  -agents value\n    \tcomma-separated list\n" +
	"  -dry-run\n    \tpreview plan without executing\n" +
	"  -include-permissions\n    \tinclude permissions component in sync\n" +
	"  -scope string\n    \tsync scope: global (default) or workspace — env: LSH_INSTALL_SCOPE\n" +
	"  -skill value\n    \tcomma-separated list\n" +
	"  -skills value\n    \tcomma-separated list\n" +
	"  -strict-tdd\n    \tretired: ODD uses applicable test-first development by default"

func TestContractC2SyncHelpText(t *testing.T) {
	var out bytes.Buffer
	PrintSyncHelp(&out)
	if out.String() != contractC2SyncHelp {
		t.Fatalf("sync help =\n%q\nwant\n%q", out.String(), contractC2SyncHelp)
	}
}

func TestContractC2ParseSyncFlagsErrors(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"claude-code"}, `unexpected sync argument "claude-code" — pass agents with the --agent claude-code flag, not a positional argument`},
		{[]string{"--strict-tdd"}, "--strict-tdd is retired: ODD uses applicable test-first development by default; rerun `lsh sync` without --strict-tdd (retain any other flags)"},
		{[]string{"--strict-tdd=false", "--dry-run"}, "--strict-tdd is retired: ODD uses applicable test-first development by default; rerun `lsh sync` without --strict-tdd (retain any other flags)"},
		{[]string{"--bogus"}, "flag provided but not defined: -bogus — run `lsh sync --help` for the supported flags:\n" + contractC2SyncUsage},
		{[]string{"-h"}, "flag: help requested — run `lsh sync --help` for the supported flags:\n" + contractC2SyncUsage},
		{[]string{"--dry-run=maybe"}, "invalid boolean value \"maybe\" for -dry-run: parse error — run `lsh sync --help` for the supported flags:\n" + contractC2SyncUsage},
	}
	for _, tc := range cases {
		flags, err := ParseSyncFlags(tc.args)
		if err == nil || err.Error() != tc.want {
			t.Errorf("ParseSyncFlags(%q) error =\n%v\nwant\n%s", tc.args, err, tc.want)
		}
		if !reflect.DeepEqual(flags, SyncFlags{}) {
			t.Errorf("ParseSyncFlags(%q) flags = %#v, want zero value", tc.args, flags)
		}
	}
}

func TestContractC2ParseSyncFlagsValues(t *testing.T) {
	flags, err := ParseSyncFlags([]string{"--agents", " a, ,b", "--agent", "c", "--skills", "x,y", "--include-permissions", "--scope", "anything", "--dry-run"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(flags.Agents, []string{"a", "b", "c"}) || !reflect.DeepEqual(flags.Skills, []string{"x", "y"}) {
		t.Fatalf("lists = %q %q", flags.Agents, flags.Skills)
	}
	if !flags.IncludePermissions || !flags.DryRun || flags.Scope != "anything" || flags.StrictTDD || flags.SDDMode != "" {
		t.Fatalf("flags = %#v", flags)
	}
}

func TestContractC2BuildSyncSelection(t *testing.T) {
	selection := BuildSyncSelection(SyncFlags{Skills: []string{"go-testing"}, SDDMode: "multi"}, []model.AgentID{model.AgentClaudeCode})
	want := model.Selection{
		Agents:     []model.AgentID{model.AgentClaudeCode},
		Components: []model.ComponentID{model.ComponentPersona, model.ComponentEngram, model.ComponentSkills},
		SDDMode:    model.SDDModeMulti,
		Skills:     []model.SkillID{"go-testing"},
		Preset:     model.PresetFullGentleman,
	}
	if !reflect.DeepEqual(selection, want) {
		t.Fatalf("selection = %#v, want %#v", selection, want)
	}
	withPermissions := BuildSyncSelection(SyncFlags{IncludePermissions: true}, nil)
	if !reflect.DeepEqual(withPermissions.Components, []model.ComponentID{model.ComponentPersona, model.ComponentEngram, model.ComponentSkills, model.ComponentPermission}) {
		t.Fatalf("components with permissions = %q", withPermissions.Components)
	}
}

func TestContractC2RestorePersistedSelection(t *testing.T) {
	persisted := state.InstallState{}
	persisted.SetSelection(model.Selection{Components: []model.ComponentID{model.ComponentEngram, model.ComponentPermission}, Skills: []model.SkillID{"go-testing"}, Preset: model.PresetFullGentleman})

	plain := BuildSyncSelection(SyncFlags{}, []model.AgentID{model.AgentClaudeCode})
	RestorePersistedSelection(&plain, persisted, SyncFlags{})
	if !reflect.DeepEqual(plain.Components, []model.ComponentID{model.ComponentEngram, model.ComponentPermission}) || !reflect.DeepEqual(plain.Skills, []model.SkillID{"go-testing"}) {
		t.Fatalf("restored selection = %#v", plain)
	}

	flags, err := ParseSyncFlags([]string{"--include-permissions=false", "--skill", "skill-creator"})
	if err != nil {
		t.Fatal(err)
	}
	explicit := BuildSyncSelection(flags, []model.AgentID{model.AgentClaudeCode})
	RestorePersistedSelection(&explicit, persisted, flags)
	if !reflect.DeepEqual(explicit.Components, []model.ComponentID{model.ComponentEngram, model.ComponentSkills}) || !reflect.DeepEqual(explicit.Skills, []model.SkillID{"skill-creator"}) {
		t.Fatalf("restored selection with explicit flags = %#v", explicit)
	}

	unconfigured := BuildSyncSelection(SyncFlags{}, nil)
	before := unconfigured
	RestorePersistedSelection(&unconfigured, state.InstallState{}, SyncFlags{})
	if !reflect.DeepEqual(unconfigured, before) {
		t.Fatalf("an unconfigured state changed the selection: %#v", unconfigured)
	}
}

func TestContractC2ScopeResolution(t *testing.T) {
	t.Setenv("LSH_INSTALL_SCOPE", "")
	if scope, err := ResolveInstallScope(""); scope != ScopeGlobal || err != nil {
		t.Fatalf("default scope = %q, %v", scope, err)
	}
	if scope, err := ResolveInstallScope(" workspace "); scope != ScopeWorkspace || err != nil {
		t.Fatalf("flag scope = %q, %v", scope, err)
	}
	t.Setenv("LSH_INSTALL_SCOPE", " workspace ")
	if scope, err := ResolveInstallScope(""); scope != ScopeWorkspace || err != nil {
		t.Fatalf("env scope = %q, %v", scope, err)
	}
	if scope, err := ResolveInstallScope("global"); scope != ScopeGlobal || err != nil {
		t.Fatalf("flag over env = %q, %v", scope, err)
	}
	t.Setenv("LSH_INSTALL_SCOPE", "Global")
	if _, err := ResolveInstallScope(""); err == nil || err.Error() != `unsupported scope "Global" (valid: global, workspace)` {
		t.Fatalf("case-sensitive env scope error = %v", err)
	}
	if _, err := ResolveInstallScope("local"); err == nil || err.Error() != `unsupported scope "local" (valid: global, workspace)` {
		t.Fatalf("bad flag scope error = %v", err)
	}
	if got := ResolveAgentConfigDir(ScopeWorkspace, "/h", "/w"); got != "/w" {
		t.Fatalf("workspace dir = %q", got)
	}
	if got := ResolveAgentConfigDir(ScopeWorkspace, "/h", "  "); got != "/h" {
		t.Fatalf("blank workspace dir = %q", got)
	}
	if got := ResolveAgentConfigDir(ScopeGlobal, "/h", "/w"); got != "/h" {
		t.Fatalf("global dir = %q", got)
	}
	if scopeEnvVar != "LSH_INSTALL_SCOPE" || string(ScopeGlobal) != "global" || string(ScopeWorkspace) != "workspace" {
		t.Fatal("scope constants changed")
	}
}

func TestContractC2SyncEmptyHomeIsNoOp(t *testing.T) {
	home := contractC2Home(t)
	result, err := RunSync(nil)
	if err != nil {
		t.Fatal(err)
	}
	if !result.NoOp || len(result.Agents) != 0 || result.FilesChanged != 0 || result.ChangedFiles != nil {
		t.Fatalf("result = %#v", result)
	}
	want := "lsh sync — no managed sync actions needed\nNo agents were discovered or specified. Nothing to sync."
	if got := RenderSyncReport(result); got != want {
		t.Fatalf("report =\n%s\nwant\n%s", got, want)
	}
	if tree := contractC2Tree(t, home); len(tree) != 0 {
		t.Fatalf("an agentless sync wrote files: %v", tree)
	}
}

func TestContractC2SyncTwiceSecondIsNoOp(t *testing.T) {
	home := contractC2Home(t)
	first, err := RunSync([]string{"--agent", "claude-code"})
	if err != nil {
		t.Fatal(err)
	}
	if first.NoOp || first.DryRun || first.FilesChanged == 0 || first.FilesChanged != len(first.ChangedFiles) {
		t.Fatalf("first sync result: noop=%v dry=%v changed=%d files=%d", first.NoOp, first.DryRun, first.FilesChanged, len(first.ChangedFiles))
	}
	if !reflect.DeepEqual(first.Agents, []model.AgentID{model.AgentClaudeCode}) || !reflect.DeepEqual(first.Selection.Components, []model.ComponentID{model.ComponentPersona, model.ComponentEngram, model.ComponentSkills}) || first.Selection.Persona != model.PersonaNeutral {
		t.Fatalf("first sync selection = %#v", first.Selection)
	}
	for _, rel := range []string{".claude/rules/lsh-commits.md", ".claude/rules/lsh-engram.md", ".claude/rules/lsh-orchestrator.md", ".claude/settings.json", ".claude.json", ".claude/agents/lsh-work.md"} {
		path := filepath.Join(home, rel)
		if _, err := os.Stat(path); err != nil {
			t.Errorf("managed file %s missing: %v", rel, err)
		}
		found := false
		for _, changed := range first.ChangedFiles {
			found = found || changed == path
		}
		if !found {
			t.Errorf("ChangedFiles does not list %s", rel)
		}
	}
	report := RenderSyncReport(first)
	header := "lsh sync — managed sync executed\nAgents synced: claude-code\nManaged components synced: persona, engram, skills\nSync actions executed: "
	if !strings.HasPrefix(report, header) || !strings.Contains(report, "  - "+filepath.Join(home, ".claude", "rules", "lsh-commits.md")+"\n") {
		t.Fatalf("first report =\n%s", report)
	}
	persisted, err := state.Read(home)
	if err != nil {
		t.Fatal(err)
	}
	if persisted.InstalledBinaryVersion != AppVersion || !strings.HasPrefix(persisted.ManagedAssetDigest, "sha256:") || persisted.LastSyncedAt == nil || persisted.CommunityToolsConfigured || persisted.InstalledAgents != nil {
		t.Fatalf("state after sync = %#v", persisted)
	}
	if dirs := contractC2BackupDirs(t, home); len(dirs) != 1 {
		t.Fatalf("backups after first sync = %v, want one", dirs)
	}
	before := contractC2WithoutVolatile(contractC2Tree(t, home))

	second, err := RunSync([]string{"--agent", "claude-code"})
	if err != nil {
		t.Fatal(err)
	}
	if !second.NoOp || second.FilesChanged != 0 || second.ChangedFiles != nil {
		t.Fatalf("second sync: noop=%v changed=%d files=%v", second.NoOp, second.FilesChanged, second.ChangedFiles)
	}
	want := "lsh sync — no managed sync actions needed\nAgents: claude-code\nAll managed assets are already up to date. No files changed."
	if got := RenderSyncReport(second); got != want {
		t.Fatalf("second report =\n%s\nwant\n%s", got, want)
	}
	if after := contractC2WithoutVolatile(contractC2Tree(t, home)); !reflect.DeepEqual(before, after) {
		t.Fatal("the second sync changed managed files")
	}
	if dirs := contractC2BackupDirs(t, home); len(dirs) != 1 {
		t.Fatalf("backups after no-op sync = %v, want the no-op snapshot discarded", dirs)
	}

	discovered, err := RunSync(nil)
	if err != nil || !discovered.NoOp || !reflect.DeepEqual(discovered.Agents, []model.AgentID{model.AgentClaudeCode}) {
		t.Fatalf("discovered sync = %#v, %v", discovered.Agents, err)
	}
}

func TestContractC2SyncUnknownAgentWritesNothing(t *testing.T) {
	home := contractC2Home(t)
	result, err := RunSync([]string{"--agent", "claude-code,cluade"})
	if err == nil || err.Error() != `unsupported agent "cluade" (valid: claude-code)` {
		t.Fatalf("error = %v", err)
	}
	if !reflect.DeepEqual(result, SyncResult{}) {
		t.Fatalf("result = %#v", result)
	}
	if tree := contractC2Tree(t, home); len(tree) != 0 {
		t.Fatalf("files written: %v", tree)
	}
	if _, err := RunSync([]string{"--scope", "bad"}); err == nil || err.Error() != `unsupported scope "bad" (valid: global, workspace)` {
		t.Fatalf("scope error = %v", err)
	}
}

func TestContractC2SyncRejectsUnusableState(t *testing.T) {
	cases := []struct {
		body string
		want string
	}{
		{`{`, "read persisted installation state: unexpected end of JSON input"},
		{`{"persona":"wizard"}`, `validate persisted persona: unsupported persona "wizard"`},
		{`{"persona":"  "}`, "validate persisted persona: whitespace-only persona is not valid"},
		{`{"persona":""}`, "validate persisted persona: explicitly empty persona is not valid"},
	}
	for _, tc := range cases {
		for _, args := range [][]string{{"--agent", "claude-code"}, {"--agent", "claude-code", "--dry-run"}} {
			home := contractC2Home(t)
			contractC2WriteState(t, home, tc.body)
			result, err := RunSync(args)
			if err == nil || err.Error() != tc.want {
				t.Errorf("state %s args %q: error = %v, want %s", tc.body, args, err, tc.want)
			}
			if !reflect.DeepEqual(result.Agents, []model.AgentID{model.AgentClaudeCode}) {
				t.Errorf("state %s: result agents = %v", tc.body, result.Agents)
			}
			if tree := contractC2Tree(t, home); !reflect.DeepEqual(tree, map[string]string{".lsh/state.json": tc.body}) {
				t.Errorf("state %s: files after refusal = %v", tc.body, tree)
			}
		}
	}
}

func TestContractC2SyncReadsRetiredPersonaAsNeutral(t *testing.T) {
	home := contractC2Home(t)
	contractC2WriteState(t, home, `{"persona":"gentleman"}`)
	result, err := RunSync([]string{"--agent", "claude-code", "--dry-run"})
	if err != nil || result.Selection.Persona != model.PersonaNeutral {
		t.Fatalf("persona = %q, %v", result.Selection.Persona, err)
	}
}

func TestContractC2SyncDryRunWritesNothing(t *testing.T) {
	home := contractC2Home(t)
	result, err := RunSync([]string{"--agent", "claude-code", "--dry-run"})
	if err != nil {
		t.Fatal(err)
	}
	want := "lsh sync — dry-run\nAgents: claude-code\nManaged components: persona, engram, skills\nPrepare steps: 1\nApply steps: 8"
	if got := RenderSyncReport(result); got != want || !result.DryRun || result.NoOp {
		t.Fatalf("dry-run report =\n%s\nwant\n%s", got, want)
	}
	var ids []string
	for _, step := range result.Plan.Prepare {
		ids = append(ids, step.ID())
	}
	for _, step := range result.Plan.Apply {
		ids = append(ids, step.ID())
	}
	wantIDs := []string{
		"prepare:backup-snapshot",
		"apply:rollback-restore",
		"sync:component:persona",
		"sync:component:engram",
		"sync:component:skills",
		"sync:compatibility-skills-refresh",
		"sync:agent:native-review:claude-code",
		"sync:agent-guidance:claude-code",
		"sync:community-tool:codegraph-rule-cleanup",
	}
	if !reflect.DeepEqual(ids, wantIDs) {
		t.Fatalf("plan = %q", ids)
	}
	if tree := contractC2Tree(t, home); len(tree) != 0 {
		t.Fatalf("dry-run wrote files: %v", tree)
	}
}

func TestContractC2SyncDryRunNamesRetiredCleanup(t *testing.T) {
	home := contractC2Home(t)
	body := `{"installed_agents":["claude-code"],"selection_configured":true,"components":["gga","context7","skills"]}`
	contractC2WriteState(t, home, body)
	result, err := RunSync([]string{"--dry-run"})
	if err != nil {
		t.Fatal(err)
	}
	want := "lsh sync — dry-run\nAgents: claude-code\nManaged components: skills\nPrepare steps: 1\nApply steps: 8\n" +
		"Retired cleanup: gga (removes the files leash managed for it, once; step cleanup:retired:gga)\n" +
		"Retired cleanup: context7 (removes the MCP entry leash installed in ~/.claude.json, once; step cleanup:retired:context7)"
	if got := RenderSyncReport(result); got != want {
		t.Fatalf("report =\n%s\nwant\n%s", got, want)
	}
	if result.Plan.Apply[1].ID() != retiredGGAStepID || result.Plan.Apply[2].ID() != retiredContext7StepID || retiredGGAStepID != "cleanup:retired:gga" || retiredContext7StepID != "cleanup:retired:context7" {
		t.Fatalf("cleanup steps are not right after the rollback step: %q %q", result.Plan.Apply[1].ID(), result.Plan.Apply[2].ID())
	}
	if tree := contractC2Tree(t, home); !reflect.DeepEqual(tree, map[string]string{".lsh/state.json": body}) {
		t.Fatalf("dry-run wrote files: %v", tree)
	}
}

func TestContractC2SyncFailureRestoresFiles(t *testing.T) {
	home := contractC2Home(t)
	if _, err := RunSync([]string{"--agent", "claude-code"}); err != nil {
		t.Fatal(err)
	}
	commits := filepath.Join(home, ".claude", "rules", "lsh-commits.md")
	if err := os.WriteFile(commits, []byte("user edit\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := contractC2Tree(t, home)

	previous := syncStagePlan
	syncStagePlan = func(runtime *syncRuntime) pipeline.StagePlan {
		plan := runtime.stagePlan()
		plan.Apply = append(plan.Apply, contractC2FailingStep{})
		return plan
	}
	t.Cleanup(func() { syncStagePlan = previous })

	result, err := RunSync([]string{"--agent", "claude-code"})
	if err == nil || err.Error() != "execute sync pipeline: contract c2 boom" {
		t.Fatalf("error = %v", err)
	}
	if result.ChangedFiles != nil || result.NoOp {
		t.Fatalf("failed sync result: changed=%v noop=%v", result.ChangedFiles, result.NoOp)
	}
	after := contractC2Tree(t, home)
	if !reflect.DeepEqual(contractC2WithoutVolatile(before), contractC2WithoutVolatile(after)) {
		t.Fatal("a failed sync left managed files changed")
	}
	if before[".lsh/state.json"] != after[".lsh/state.json"] {
		t.Fatal("a failed sync rewrote the state file")
	}
}

func TestContractC2SyncWithSelectionScopeValidation(t *testing.T) {
	home := contractC2Home(t)
	if result, err := RunSyncWithSelectionScope(home, model.Selection{Agents: []model.AgentID{model.AgentClaudeCode}}, InstallScope("project")); err == nil || err.Error() != `unsupported scope "project" (valid: global, workspace)` || !reflect.DeepEqual(result, SyncResult{}) {
		t.Fatalf("bad scope: %#v, %v", result, err)
	}
	selection := model.Selection{Agents: []model.AgentID{model.AgentClaudeCode}, Persona: " "}
	if result, err := RunSyncWithSelection(home, selection); err == nil || err.Error() != "validate selected persona: whitespace-only persona is not valid" || !reflect.DeepEqual(result.Agents, selection.Agents) {
		t.Fatalf("blank persona: %v", err)
	}
	selection.Persona = "pirate"
	if _, err := RunSyncWithSelection(home, selection); err == nil || err.Error() != `validate selected persona: unsupported persona "pirate"` {
		t.Fatalf("unknown persona: %v", err)
	}
	if tree := contractC2Tree(t, home); len(tree) != 0 {
		t.Fatalf("refused syncs wrote files: %v", tree)
	}
	for _, scope := range []InstallScope{ScopeGlobal, ScopeWorkspace} {
		result, err := RunSyncWithSelectionScope(home, model.Selection{}, scope)
		if err != nil || !result.NoOp || result.Selection.Persona != model.PersonaNeutral {
			t.Fatalf("agentless %s sync = %#v, %v", scope, result, err)
		}
	}
	if tree := contractC2Tree(t, home); len(tree) != 0 {
		t.Fatalf("agentless syncs wrote files: %v", tree)
	}
}

func TestContractC2SyncReportRendering(t *testing.T) {
	skipped := []SyncSkippedAgent{
		{Agent: model.AgentClaudeCode, Reason: "its settings are unreadable"},
		{Agent: "other", Part: "hooks", Reason: "fix the file"},
	}
	if got := skipped[0].Action(); got != "claude-code was skipped: its settings are unreadable; then re-run `lsh sync`" {
		t.Fatalf("action = %q", got)
	}
	if got := skipped[1].Action(); got != "other hooks were skipped: fix the file; then re-run `lsh sync`" {
		t.Fatalf("part action = %q", got)
	}
	partial := &PartialSyncError{Skipped: skipped}
	if got := partial.Error(); got != "partial sync: the other selected agents were synced; claude-code was skipped: its settings are unreadable; then re-run `lsh sync`; other hooks were skipped: fix the file; then re-run `lsh sync`" {
		t.Fatalf("partial error = %q", got)
	}

	failed := verify.BuildReport([]verify.CheckResult{{ID: "verify:sync:file:/x", Description: "synced file exists", Status: verify.CheckStatusFailed, Error: "missing"}, {ID: "w", Status: verify.CheckStatusWarning, Error: "soft problem"}})
	executed := SyncResult{
		Agents:        []model.AgentID{model.AgentClaudeCode},
		Selection:     model.Selection{Components: []model.ComponentID{model.ComponentSkills}},
		FilesChanged:  2,
		ChangedFiles:  []string{"/a", "/b"},
		Verify:        failed,
		Warnings:      []string{"injector notice"},
		ManualActions: []string{"do this"},
		SkippedAgents: skipped,
	}
	want := "lsh sync — managed sync executed\nAgents synced: claude-code\n" +
		"Agents skipped: claude-code, other (hooks)\n" +
		"- claude-code was skipped: its settings are unreadable; then re-run `lsh sync`\n" +
		"- other hooks were skipped: fix the file; then re-run `lsh sync`\n" +
		"Managed components synced: skills\nSync actions executed: 2 files changed\n  - /a\n  - /b\n\nPost-sync verification:\n" +
		verify.RenderReport(failed) +
		"WARNING: injector notice\nWARNING: soft problem\nManual actions required:\n- do this"
	if got := RenderSyncReport(executed); got != want {
		t.Fatalf("executed report =\n%s\nwant\n%s", got, want)
	}

	noop := SyncResult{NoOp: true, Agents: []model.AgentID{model.AgentClaudeCode}, ManualActions: []string{"keep it"}, Warnings: []string{"w1"}}
	want = "lsh sync — no managed sync actions needed\nAgents: claude-code\nNo managed files changed; review the manual actions below.\nWARNING: w1\nManual actions required:\n- keep it"
	if got := RenderSyncReport(noop); got != want {
		t.Fatalf("no-op report =\n%s\nwant\n%s", got, want)
	}

	dry := SyncResult{DryRun: true, DryRunStops: []string{"stop reason"}, Warnings: []string{"w2"}}
	want = "lsh sync — dry-run\nAgents: none\nPrepare steps: 0\nApply steps: 0\nWould stop: stop reason\nWARNING: w2"
	if got := RenderSyncReport(dry); got != want {
		t.Fatalf("dry-run report =\n%s\nwant\n%s", got, want)
	}

	if got := withFailedSyncVerificationNote(failed).FinalNote; got != "Installation completed with verification issues. Run `lsh sync` to retry the failed checks." {
		t.Fatalf("failed note = %q", got)
	}
}

func TestContractC2OrchestratorModeCommand(t *testing.T) {
	home := contractC2Home(t)
	calls := 0
	previous := orchestratorModeSync
	orchestratorModeSync = func() error { calls++; return nil }
	t.Cleanup(func() { orchestratorModeSync = previous })

	help := "Usage: lsh orchestrator mode <full-delegation|status> [--json]\nShows or confirms the Claude orchestrator workflow. Full delegation is the only mode: the parent session never implements and every repository edit goes to an lsh-work writer. A mode the state holds from an older release is read as full delegation. Setting the mode replaces any such stored value and runs 'lsh sync' so the installed guidance is re-rendered; status is read-only.\n"
	cases := []struct {
		args    []string
		out     string
		wantErr string
	}{
		{nil, help, ""},
		{[]string{"help", "extra"}, help, ""},
		{[]string{"-h"}, help, ""},
		{[]string{"--help"}, help, ""},
		{[]string{"status"}, "orchestrator mode: full-delegation (default)\n", ""},
		{[]string{"status", "--json", "--json"}, "{\n  \"schema\": \"lsh.orchestrator-mode/v1\",\n  \"operation\": \"status\",\n  \"mode\": \"full-delegation\",\n  \"stored\": \"\",\n  \"default\": true,\n  \"changed\": false\n}\n", ""},
		{[]string{"full-delegation"}, "orchestrator mode already full-delegation; nothing to do\n", ""},
		{[]string{"organic"}, "", "orchestrator mode \"organic\" was removed: full delegation is the only mode; use full-delegation or status (run `lsh orchestrator mode status` to see the current one)"},
		{[]string{"Status"}, "", "unknown orchestrator mode \"Status\"; use full-delegation or status (run `lsh orchestrator mode status` to see the current one)"},
		{[]string{"status", "-v"}, "", "unexpected orchestrator mode argument \"-v\"; run `lsh orchestrator mode status` to see the current mode"},
	}
	for _, tc := range cases {
		var out bytes.Buffer
		err := RunOrchestratorMode(tc.args, &out)
		if tc.wantErr == "" && err != nil || tc.wantErr != "" && (err == nil || err.Error() != tc.wantErr) {
			t.Errorf("%q: error = %v, want %q", tc.args, err, tc.wantErr)
		}
		if out.String() != tc.out {
			t.Errorf("%q: output =\n%q\nwant\n%q", tc.args, out.String(), tc.out)
		}
	}
	if calls != 0 {
		t.Fatalf("sync ran %d times without a change", calls)
	}
	// Only the (empty) install-state lock file is left behind; no state is written.
	if tree := contractC2Tree(t, home); !reflect.DeepEqual(tree, map[string]string{".lsh/state.json.lock": ""}) {
		t.Fatalf("mode commands without a stored mode wrote files: %v", tree)
	}

	contractC2WriteState(t, home, `{"orchestrator_mode":"organic"}`)
	if stored, effective, err := ReadOrchestratorMode(home); stored != "" || effective != "full-delegation" || err != nil {
		t.Fatalf("legacy mode reads as %q/%q, %v", stored, effective, err)
	}
	var out bytes.Buffer
	if err := RunOrchestratorMode([]string{"full-delegation", "--json"}, &out); err != nil {
		t.Fatal(err)
	}
	var result OrchestratorModeResult
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result != (OrchestratorModeResult{Schema: OrchestratorModeSchema, Operation: "full-delegation", Mode: "full-delegation", Stored: "full-delegation", Default: false, Changed: true}) || calls != 1 {
		t.Fatalf("change result = %#v, sync calls %d", result, calls)
	}
	out.Reset()
	if err := RunOrchestratorMode([]string{"status"}, &out); err != nil || out.String() != "orchestrator mode: full-delegation (set)\n" {
		t.Fatalf("status after change = %q, %v", out.String(), err)
	}

	contractC2WriteState(t, home, `{"orchestrator_mode":"organic"}`)
	orchestratorModeSync = func() error { return errors.New("sync down") }
	out.Reset()
	err := RunOrchestratorMode([]string{"full-delegation"}, &out)
	if err == nil || err.Error() != "orchestrator mode saved but the sync failed; run 'lsh sync' to re-render: sync down" || out.Len() != 0 {
		t.Fatalf("sync failure = %v, output %q", err, out.String())
	}
	if persisted, err := state.Read(home); err != nil || persisted.OrchestratorMode != "full-delegation" {
		t.Fatalf("mode not persisted before the failed sync: %#v, %v", persisted, err)
	}
	contractC2WriteState(t, home, `{"orchestrator_mode":"organic"}`)
	out.Reset()
	orchestratorModeSync = func() error { calls++; return nil }
	if err := RunOrchestratorMode([]string{"full-delegation"}, &out); err != nil || out.String() != "orchestrator mode: full-delegation; guidance re-rendered\n" {
		t.Fatalf("text change output = %q, %v", out.String(), err)
	}

	contractC2WriteState(t, home, `{`)
	if err := RunOrchestratorMode([]string{"status"}, &out); err == nil || err.Error() != "read orchestrator mode: unexpected end of JSON input" {
		t.Fatalf("corrupt state status error = %v", err)
	}
}

func TestContractC2OrchestratorModeLockContended(t *testing.T) {
	home := contractC2Home(t)
	body := `{"orchestrator_mode":"organic"}`
	contractC2WriteState(t, home, body)
	lockPath, err := statecoord.LockPath(home)
	if err != nil {
		t.Fatal(err)
	}
	held, err := reviewtransaction.AcquireAuthorityFileLock(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = held.Release() }()
	changed, err := SetOrchestratorMode(home, "full-delegation")
	if err == nil || !strings.HasPrefix(err.Error(), "acquire install state lock: ") || changed {
		t.Fatalf("contended set = %v, %v", changed, err)
	}
	data, err := os.ReadFile(state.Path(home))
	if err != nil || string(data) != body {
		t.Fatalf("state changed under a held lock: %q, %v", data, err)
	}
}

func TestContractC2NormalizeInstallFlags(t *testing.T) {
	t.Setenv("LSH_INSTALL_SCOPE", "")
	t.Setenv("LSH_CHANNEL", "")
	input, err := NormalizeInstallFlags(InstallFlags{DryRun: true}, system.DetectionResult{})
	if err != nil {
		t.Fatal(err)
	}
	want := InstallInput{
		Selection: model.Selection{
			Agents:         []model.AgentID{model.AgentClaudeCode},
			Persona:        model.PersonaNeutral,
			Preset:         model.PresetFullGentleman,
			CommunityTools: []model.CommunityToolID{model.CommunityToolCodeGraph},
			Components:     []model.ComponentID{model.ComponentEngram, model.ComponentSkills, model.ComponentPermission, model.ComponentPersona},
		},
		Scope:   ScopeGlobal,
		Channel: ChannelStable,
		DryRun:  true,
	}
	if !reflect.DeepEqual(input, want) {
		t.Fatalf("input = %#v\nwant %#v", input, want)
	}
	explicit, err := NormalizeInstallFlags(InstallFlags{Agents: []string{"claude-code", "claude-code"}, Components: []string{"skills", "engram", "skills"}, Skills: []string{"go-testing", "go-testing"}, Scope: "workspace", Channel: "Nightly", SDDMode: "single"}, system.DetectionResult{})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(explicit.Selection.Agents, []model.AgentID{model.AgentClaudeCode}) || !reflect.DeepEqual(explicit.Selection.Components, []model.ComponentID{model.ComponentSkills, model.ComponentEngram}) || !reflect.DeepEqual(explicit.Selection.Skills, []model.SkillID{"go-testing"}) || explicit.Scope != ScopeWorkspace || explicit.Channel != ChannelBeta || explicit.Selection.SDDMode != model.SDDModeSingle {
		t.Fatalf("explicit input = %#v", explicit)
	}
	errorsWanted := []struct {
		flags InstallFlags
		want  string
	}{
		{InstallFlags{Agents: []string{"codex"}}, `unsupported agent "codex" (valid: claude-code)`},
		{InstallFlags{Components: []string{"gga"}}, `unsupported component "gga"`},
		{InstallFlags{Skills: []string{"nope"}}, `unsupported skill "nope"`},
		{InstallFlags{SDDMode: "triple"}, `unsupported sdd-mode "triple" (valid: single, multi)`},
		{InstallFlags{Scope: "team"}, `unsupported scope "team" (valid: global, workspace)`},
		{InstallFlags{Channel: "edge"}, `unsupported channel "edge" (use stable, beta, or nightly)`},
		{InstallFlags{ClaudeOrchestratorModules: true, Scope: "workspace"}, `--claude-orchestrator-modules requires --scope global, got "workspace"; rerun lsh install --agent claude-code --scope global --claude-orchestrator-modules`},
	}
	for _, tc := range errorsWanted {
		if _, err := NormalizeInstallFlags(tc.flags, system.DetectionResult{}); err == nil || err.Error() != tc.want {
			t.Errorf("%#v: error = %v, want %s", tc.flags, err, tc.want)
		}
	}
	if err := validateInstallModifierConsumers(InstallFlags{Skills: []string{"go-testing"}}, model.Selection{}, []model.ComponentID{model.ComponentEngram}); err == nil || err.Error() != "--skill/--skills requires component skills in the resolved install plan; rerun lsh install with --component skills added to your existing component list, or remove --skill/--skills" {
		t.Fatalf("orphan modifier error = %v", err)
	}
	for _, value := range []string{"", " neutral ", "gentleman", "custom"} {
		if got, err := normalizePersona(value); got != model.PersonaNeutral || err != nil {
			t.Errorf("normalizePersona(%q) = %q, %v", value, got, err)
		}
	}
}

func TestContractC2WorkspaceSyncNeverTouchesHome(t *testing.T) {
	home := contractC2Home(t)
	workspace := t.TempDir()
	t.Chdir(workspace)
	t.Setenv("LSH_INSTALL_SCOPE", "workspace")
	first, err := RunSync([]string{"--agent", "claude-code"})
	if err != nil || first.NoOp || first.FilesChanged == 0 {
		t.Fatalf("workspace sync = noop %v changed %d, %v", first.NoOp, first.FilesChanged, err)
	}
	if tree := contractC2Tree(t, home); len(tree) != 0 {
		t.Fatalf("workspace sync wrote into the home: %v", tree)
	}
	tree := contractC2Tree(t, workspace)
	for _, rel := range []string{".claude/CLAUDE.md", ".claude/mcp/engram.json", ".claude/settings.json", ".claude/agents/lsh-work.md", ".claude/output-styles/neutral.md"} {
		if _, ok := tree[rel]; !ok {
			t.Errorf("workspace file %s missing", rel)
		}
	}
	for rel := range tree {
		if strings.HasPrefix(rel, ".claude/rules/") || strings.HasPrefix(rel, ".claude/themes/") || strings.HasPrefix(rel, ".lsh/") {
			t.Errorf("workspace sync wrote a global-only file %s", rel)
		}
	}
	second, err := RunSync([]string{"--agent", "claude-code"})
	if err != nil || !second.NoOp {
		t.Fatalf("second workspace sync = noop %v, %v", second.NoOp, err)
	}
	withPermissions, err := RunSync([]string{"--agent", "claude-code", "--include-permissions"})
	if err != nil {
		t.Fatal(err)
	}
	want := "lsh sync — no managed sync actions needed\nAgents: claude-code\nNo managed files changed; review the manual actions below.\nManual actions required:\n- workspace scope skipped permissions for claude-code: managed only in the global scope"
	if got := RenderSyncReport(withPermissions); got != want {
		t.Fatalf("report =\n%s\nwant\n%s", got, want)
	}
	if tree := contractC2Tree(t, home); len(tree) != 0 {
		t.Fatalf("workspace syncs wrote into the home: %v", tree)
	}
}
