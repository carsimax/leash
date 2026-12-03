package cli

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance/legacypilot"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/planner"
)

// #5256 U2b-1 made install and sync continue an installed user-global Claude
// module pilot. The pilot is gone: the global Claude install delivers rules and
// skills, and install and sync migrate an old pilot (CLAUDE.md blocks out, module
// files and ledger retired). Only the global Claude scope looks for its ledger.

// seedClaudeModulePilot lays down the layout an install made before the rules
// and skills delivery left, and returns the ten paths it plans: core, modules,
// ledger.
func seedClaudeModulePilot(t *testing.T, home string) []string {
	t.Helper()

	if err := legacypilot.Install(home); err != nil {
		t.Fatalf("seed Claude module pilot: %v", err)
	}
	paths, err := agentguidance.ClaudeGlobalModulePaths(home)
	if err != nil || len(paths) != 10 {
		t.Fatalf("ClaudeGlobalModulePaths() = %v, %v; want the ten pilot paths", paths, err)
	}
	return paths
}

// changedPilotFile reports the first of paths whose snapshot entry differs,
// including a file that appeared or disappeared.
func changedPilotFile(t *testing.T, home string, paths []string, before, after map[string]string) string {
	t.Helper()

	for _, path := range paths {
		rel, err := filepath.Rel(home, path)
		if err != nil {
			t.Fatal(err)
		}
		if before[rel] != after[rel] {
			return path
		}
	}
	return ""
}

func claudeRoutingStep(home, workspace string, scope InstallScope, changed *[]string) agentRoutingGuidanceStep {
	return agentRoutingGuidanceStep{
		id:           "agent-guidance:" + string(model.AgentClaudeCode),
		agent:        model.AgentClaudeCode,
		homeDir:      home,
		workspaceDir: workspace,
		scope:        scope,
		changedFiles: changed,
	}
}

func TestClaudeInstalledModulePilotPlansEveryMigrationPathWithoutWriting(t *testing.T) {
	home := t.TempDir()
	pilot := seedClaudeModulePilot(t, home)
	want := slices.Clone(pilot)
	for _, name := range agentguidance.ClaudeGlobalRuleNames() {
		want = append(want, claude.RulePath(home, name))
	}
	for _, name := range agentguidance.ClaudeGlobalSkillNames() {
		want = append(want, filepath.Join(home, ".claude", "skills", name, "SKILL.md"))
	}
	before := snapshotTree(t, home)

	paths := routingGuidancePaths(home, "", ScopeGlobal, resolveAdapters([]model.AgentID{model.AgentClaudeCode}))

	if !slices.Equal(paths, want) {
		t.Fatalf("routingGuidancePaths(global Claude) = %v, want the pilot paths, rules and skills %v", paths, want)
	}

	// Install and sync both snapshot through this planner before any write.
	selection := model.Selection{Agents: []model.AgentID{model.AgentClaudeCode}}
	install, err := backupTargets(home, "", ScopeGlobal, selection, planner.ResolvedPlan{Agents: selection.Agents})
	if err != nil {
		t.Fatalf("backupTargets() error = %v", err)
	}
	sync, err := syncBackupTargetsScoped(home, "", ScopeGlobal, selection, resolveAdapters(selection.Agents))
	if err != nil {
		t.Fatalf("syncBackupTargetsScoped() error = %v", err)
	}
	for _, path := range want {
		if !containsPath(install, path) || !containsPath(sync, path) {
			t.Fatalf("migration path %q missing from backup targets\ninstall = %v\nsync = %v", path, install, sync)
		}
	}
	if after := snapshotTree(t, home); !maps.Equal(after, before) {
		t.Fatalf("planning the migration paths changed the home tree")
	}
}

func TestClaudeInstalledModulePilotLeavesOtherRoutingUnchanged(t *testing.T) {
	prompt := func(t *testing.T, root string, agent model.AgentID) []string {
		return []string{systemPromptFileFor(t, root, agent)}
	}
	for _, tc := range []struct {
		name   string
		pilot  bool
		agents []model.AgentID
		scope  InstallScope
		seed   func(t *testing.T, home string)
		want   func(t *testing.T, home, workspace string) []string
	}{
		{
			name:   "workspace Claude beside an installed pilot",
			pilot:  true,
			agents: []model.AgentID{model.AgentClaudeCode},
			scope:  ScopeWorkspace,
			want:   func(t *testing.T, _, workspace string) []string { return prompt(t, workspace, model.AgentClaudeCode) },
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			workspace := t.TempDir()
			if tc.pilot {
				seedClaudeModulePilot(t, home)
			}
			if tc.seed != nil {
				tc.seed(t, home)
			}
			homeBefore := snapshotTree(t, home)

			paths := routingGuidancePaths(home, workspace, tc.scope, resolveAdapters(tc.agents))
			if want := tc.want(t, home, workspace); !slices.Equal(paths, want) {
				t.Fatalf("routingGuidancePaths() = %v, want unchanged default delivery %v", paths, want)
			}
			if !slices.Contains(tc.agents, model.AgentClaudeCode) {
				return
			}

			if err := claudeRoutingStep(home, workspace, tc.scope, nil).Run(); err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			homeAfter := snapshotTree(t, home)
			for rel, entry := range homeBefore {
				if homeAfter[rel] != entry {
					t.Fatalf("routing step changed pre-existing %q: %q -> %q", rel, entry, homeAfter[rel])
				}
			}
			// The step continues a pilot but never creates one.
			moduleDir := filepath.Join(".claude", "lsh", "orchestrator")
			if _, created := homeAfter[moduleDir]; created && !tc.pilot {
				t.Fatalf("routing step created module directory %q under home", moduleDir)
			}
			if _, err := os.Stat(filepath.Join(workspace, moduleDir)); !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("routing step created module directory %q under the workspace (stat err = %v)", moduleDir, err)
			}
		})
	}
}

func TestClaudeInstalledModulePilotIsMigratedByGlobalRoutingStep(t *testing.T) {
	home := t.TempDir()
	seedClaudeModulePilot(t, home)

	var changed []string
	if err := claudeRoutingStep(home, "", ScopeGlobal, &changed).Run(); err != nil {
		t.Fatalf("migration: Run() error = %v", err)
	}
	if len(changed) == 0 {
		t.Fatal("migration reported no changed files")
	}
	if claudeMD := readTextFile(t, systemPromptFileFor(t, home, model.AgentClaudeCode)); strings.Contains(claudeMD, "<!-- lsh:") {
		t.Fatalf("migration left lsh blocks in CLAUDE.md:\n%s", claudeMD)
	}
	if paths, err := agentguidance.ClaudeGlobalModulePaths(home); err != nil || len(paths) != 0 {
		t.Fatalf("migration left the module ledger: %v, %v", paths, err)
	}
	if guidance := claudeRulesGuidance(t, home); !strings.Contains(guidance, "## Implementation Routing") {
		t.Fatal("migration did not deliver the routing rule")
	}

	after := snapshotTree(t, home)
	changed = nil
	if err := claudeRoutingStep(home, "", ScopeGlobal, &changed).Run(); err != nil {
		t.Fatalf("identical second run: Run() error = %v", err)
	}
	if len(changed) != 0 || !maps.Equal(snapshotTree(t, home), after) {
		t.Fatalf("identical second run changed the home tree: %v", changed)
	}
}

func TestClaudeInstalledModulePilotFailsClosedBeforeAnyWrite(t *testing.T) {
	t.Run("modified module is kept", func(t *testing.T) {
		home := t.TempDir()
		paths := seedClaudeModulePilot(t, home)
		var module string
		for _, path := range paths[1 : len(paths)-1] {
			if _, err := os.Stat(path); err == nil {
				module = path
				break
			}
		}
		if module == "" {
			t.Fatal("seeded pilot wrote no module; the test proves nothing")
		}
		edited := readTextFile(t, module) + "user edit\n"
		mustWriteFile(t, module, []byte(edited))

		// The module is no longer referenced by anything, so an edited one is
		// user content: it is kept and the rest of the pilot is retired.
		if err := claudeRoutingStep(home, "", ScopeGlobal, nil).Run(); err != nil {
			t.Fatalf("Run() over a modified pilot module error = %v", err)
		}
		if got := readTextFile(t, module); got != edited {
			t.Fatalf("modified module changed: %q", got)
		}
	})

	t.Run("uninspectable ledger", func(t *testing.T) {
		if runtime.GOOS == "windows" || os.Geteuid() == 0 {
			t.Skip("needs POSIX permissions enforced for the current user")
		}
		home := t.TempDir()
		paths := seedClaudeModulePilot(t, home)
		before := snapshotTree(t, home)
		dir := filepath.Dir(paths[len(paths)-1])
		info, err := os.Stat(dir)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(dir, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, info.Mode().Perm()) })

		err = claudeRoutingStep(home, "", ScopeGlobal, nil).Run()
		planned := routingGuidancePaths(home, "", ScopeGlobal, resolveAdapters([]model.AgentID{model.AgentClaudeCode}))
		if chmodErr := os.Chmod(dir, info.Mode().Perm()); chmodErr != nil {
			t.Fatal(chmodErr)
		}
		if !errors.Is(err, fs.ErrPermission) {
			t.Fatalf("Run() with an uninspectable ledger error = %v, want permission failure", err)
		}
		if len(planned) != 0 {
			t.Fatalf("routingGuidancePaths() planned %v for a delivery the step refuses", planned)
		}
		if after := snapshotTree(t, home); !maps.Equal(after, before) {
			t.Fatal("failed routing step changed the home tree")
		}
	})

	t.Run("relative home", func(t *testing.T) {
		cwd := t.TempDir()
		t.Chdir(cwd)

		err := claudeRoutingStep("relative-home", "", ScopeGlobal, nil).Run()
		if !errors.Is(err, agentguidance.ErrInvalidTarget) {
			t.Fatalf("Run() with a relative home error = %v, want ErrInvalidTarget", err)
		}
		if entries, _ := os.ReadDir(cwd); len(entries) != 0 {
			t.Fatalf("failed routing step wrote relative to the working directory: %v", entries)
		}
	})
}

// An old install whose CLAUDE.md holds user paragraphs before, between and
// after the lsh blocks keeps every user line, in order, once sync migrates it.
func TestClaudeInstalledModulePilotKeepsUserParagraphsInOrder(t *testing.T) {
	home := t.TempDir()
	seedClaudeModulePilot(t, home)
	claudeMD := systemPromptFileFor(t, home, model.AgentClaudeCode)

	var out []string
	userLines := []string{"user before the blocks"}
	out = append(out, userLines[0], "")
	depth, between := 0, 0
	for _, line := range strings.Split(strings.TrimRight(readTextFile(t, claudeMD), "\n"), "\n") {
		out = append(out, line)
		switch {
		case strings.HasPrefix(line, "<!-- lsh:"):
			depth++
		case strings.HasPrefix(line, "<!-- /lsh:"):
			depth--
			if depth == 0 {
				between++
				user := "user paragraph " + string(rune('A'+between-1))
				userLines = append(userLines, user)
				out = append(out, "", user, "")
			}
		}
	}
	if between < 2 {
		t.Fatalf("seeded CLAUDE.md has %d top-level blocks; the test needs at least two", between)
	}
	mustWriteFile(t, claudeMD, []byte(strings.Join(out, "\n")+"\n"))

	var changed []string
	if err := claudeRoutingStep(home, "", ScopeGlobal, &changed).Run(); err != nil {
		t.Fatalf("migration: Run() error = %v", err)
	}
	got := readTextFile(t, claudeMD)
	if strings.Contains(got, "<!-- lsh:") || strings.Contains(got, "<!-- /lsh:") {
		t.Fatalf("migration left lsh markers in CLAUDE.md:\n%s", got)
	}
	at := 0
	for _, user := range userLines {
		next := strings.Index(got[at:], user)
		if next < 0 {
			t.Fatalf("user line %q missing or out of order in CLAUDE.md:\n%s", user, got)
		}
		at += next + len(user)
	}

	after := snapshotTree(t, home)
	changed = nil
	if err := claudeRoutingStep(home, "", ScopeGlobal, &changed).Run(); err != nil {
		t.Fatalf("second run error = %v", err)
	}
	if len(changed) != 0 || !maps.Equal(snapshotTree(t, home), after) {
		t.Fatalf("second run changed the home tree: %v", changed)
	}
}

func TestClaudeInstalledModulePilotMalformedLedgerRefusesBeforeAnyWrite(t *testing.T) {
	home := t.TempDir()
	paths := seedClaudeModulePilot(t, home)
	ledger := paths[len(paths)-1]
	mustWriteFile(t, ledger, []byte("{bad"))
	before := snapshotTree(t, home)

	err := claudeRoutingStep(home, "", ScopeGlobal, nil).Run()
	if err == nil || !strings.Contains(err.Error(), "decode ownership ledger") {
		t.Fatalf("Run() with a malformed ledger error = %v, want decode ownership ledger", err)
	}
	// The routing step merges its hooks into settings.json before it delivers
	// guidance; the pipeline rollback undoes that write. Everything the
	// delivery owns stays untouched.
	after := snapshotTree(t, home)
	for path, want := range before {
		if path != filepath.Join(".claude", "settings.json") && after[path] != want {
			t.Errorf("refused migration changed %s", path)
		}
	}
	for path := range after {
		if _, existed := before[path]; !existed && path != filepath.Join(".claude", "settings.json") {
			t.Errorf("refused migration created %s", path)
		}
	}
}

func TestClaudeInstalledModulePilotKeepsEditedModuleAndRetiresTheRest(t *testing.T) {
	home := t.TempDir()
	paths := seedClaudeModulePilot(t, home)
	var edited string
	for _, path := range paths {
		if filepath.Base(path) == "orchestrator-writer.md" {
			edited = path
		}
	}
	if edited == "" {
		t.Fatalf("seeded pilot has no orchestrator-writer.md: %v", paths)
	}
	content := readTextFile(t, edited) + "my own notes\n"
	mustWriteFile(t, edited, []byte(content))

	if err := claudeRoutingStep(home, "", ScopeGlobal, nil).Run(); err != nil {
		t.Fatalf("migration: Run() error = %v", err)
	}
	if got := readTextFile(t, edited); got != content {
		t.Fatalf("edited module changed: %q", got)
	}
	for _, path := range paths[1:] {
		if path == edited {
			continue
		}
		if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s survived the retirement (stat err = %v)", path, err)
		}
	}

	after := snapshotTree(t, home)
	var changed []string
	if err := claudeRoutingStep(home, "", ScopeGlobal, &changed).Run(); err != nil {
		t.Fatalf("second run error = %v", err)
	}
	if len(changed) != 0 || !maps.Equal(snapshotTree(t, home), after) {
		t.Fatalf("second run changed the home tree: %v", changed)
	}
}

// Retiring every module leaves no empty lsh/orchestrator or lsh directory.
func TestClaudeInstalledModulePilotRetirementLeavesNoEmptyModuleDirs(t *testing.T) {
	home := t.TempDir()
	seedClaudeModulePilot(t, home)

	if err := claudeRoutingStep(home, "", ScopeGlobal, nil).Run(); err != nil {
		t.Fatalf("migration: Run() error = %v", err)
	}
	for _, dir := range []string{
		filepath.Join(home, ".claude", "lsh", "orchestrator"),
		filepath.Join(home, ".claude", "lsh"),
	} {
		if _, err := os.Stat(dir); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("empty legacy directory %s remains (stat err = %v)", dir, err)
		}
	}
}
