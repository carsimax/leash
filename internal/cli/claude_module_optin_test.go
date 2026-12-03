package cli

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/backup"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance/legacypilot"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

// #5256 T2c B: --claude-orchestrator-modules was the explicit opt-in for the
// user-global Claude module pilot. The global install now always delivers rules
// and skills, so the flag is redundant; it is still install-only and accepted
// only for a global install that selects Claude.

const claudeModulesFlag = "--claude-orchestrator-modules"

const absentPilotFile = "<absent>"

func claudeInstallArgs(extra ...string) []string {
	return append([]string{"--agent", "claude-code", "--components", "persona"}, extra...)
}

// plannedClaudeModulePaths returns the ten legacy pilot paths (core, the known
// module names and the ledger) a global Claude install still plans, so that
// retiring an old pilot is covered by the run's snapshot.
func plannedClaudeModulePaths(t *testing.T, home string) []string {
	t.Helper()

	options := agentguidance.RoutingOptions{ClaudeGlobalModules: true, ReviewContract: routingReviewContract}
	paths, err := agentguidance.RoutingPathsWithOptions(home, model.AgentClaudeCode, options)
	if err != nil || len(paths) != 10+3+9 {
		t.Fatalf("RoutingPathsWithOptions(global) = %v, %v; want the ten pilot paths, three rules and nine skills", paths, err)
	}
	return paths[:10]
}

// pilotFileBytes reads every path, recording a missing file as absent.
func pilotFileBytes(t *testing.T, paths []string) map[string]string {
	t.Helper()

	files := make(map[string]string, len(paths))
	for _, path := range paths {
		data, err := os.ReadFile(path)
		switch {
		case err == nil:
			files[path] = string(data)
		case os.IsNotExist(err):
			files[path] = absentPilotFile
		default:
			t.Fatalf("read %s: %v", path, err)
		}
	}
	return files
}

func requireEmptyHome(t *testing.T, home string) {
	t.Helper()

	if entries, err := os.ReadDir(home); err != nil || len(entries) != 0 {
		t.Fatalf("home was written: %v, %v", entries, err)
	}
}

func TestClaudeModuleOptInIsADocumentedInstallFlag(t *testing.T) {
	var help strings.Builder
	PrintInstallHelp(&help)
	if !strings.Contains(help.String(), claudeModulesFlag) {
		t.Errorf("install help omits %s:\n%s", claudeModulesFlag, help.String())
	}
	for _, args := range [][]string{{claudeModulesFlag}, {claudeModulesFlag + "=true"}, {claudeModulesFlag + "=false"}} {
		if _, err := ParseInstallFlags(args); err != nil {
			t.Errorf("ParseInstallFlags(%q) error = %v", args, err)
		}
	}
}

func TestClaudeModuleOptInRejectsWorkspaceAndNonClaudeBeforeWriting(t *testing.T) {
	for _, tt := range []struct {
		name   string
		args   []string
		want   string
		agents string
	}{
		{name: "workspace scope", args: claudeInstallArgs("--scope", "workspace", claudeModulesFlag), want: "--scope global", agents: "claude-code"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			home := installTestHome(t)

			_, err := RunInstall(tt.args, system.DetectionResult{})
			if err == nil || !strings.Contains(err.Error(), claudeModulesFlag) || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("RunInstall(%q) error = %v, want a %s rejection naming %q", tt.args, err, claudeModulesFlag, tt.want)
			}
			wantCommand := "lsh install --agent " + tt.agents + " --scope global --claude-orchestrator-modules"
			if !strings.Contains(err.Error(), wantCommand) {
				t.Errorf("rejection must preserve selected installation targets in %q: %v", wantCommand, err)
			}
			flags, parseErr := ParseInstallFlags(strings.Fields(strings.TrimPrefix(wantCommand, "lsh install ")))
			if parseErr != nil {
				t.Fatalf("parse corrected install command: %v", parseErr)
			}
			corrected, normalizeErr := NormalizeInstallFlags(flags, system.DetectionResult{})
			if normalizeErr != nil || corrected.Scope != ScopeGlobal || !corrected.ClaudeOrchestratorModules {
				t.Errorf("corrected install command is not valid: %+v, %v", corrected, normalizeErr)
			}
			requireEmptyHome(t, home)
		})
	}

	t.Run("explicit false keeps the default", func(t *testing.T) {
		home := installTestHome(t)
		args := []string{"--dry-run", "--scope", "workspace", "--agent", "claude-code", claudeModulesFlag + "=false"}
		if _, err := RunInstall(args, system.DetectionResult{}); err != nil {
			t.Fatalf("RunInstall(%q) error = %v", args, err)
		}
		requireEmptyHome(t, home)
	})
}

func TestClaudeModuleDefaultsToPilotForGlobalAndDryRunWritesNothing(t *testing.T) {
	t.Run("default install", func(t *testing.T) {
		home := installTestHome(t)
		if _, err := RunInstall(claudeInstallArgs(), system.DetectionResult{}); err != nil {
			t.Fatalf("RunInstall() error = %v", err)
		}
		for _, name := range agentguidance.ClaudeGlobalRuleNames() {
			if _, err := os.Stat(claude.RulePath(home, name)); err != nil {
				t.Errorf("default global install wrote no rule %s: %v", name, err)
			}
		}
		for _, name := range agentguidance.ClaudeGlobalSkillNames() {
			if _, err := os.Stat(filepath.Join(home, ".claude", "skills", name, "SKILL.md")); err != nil {
				t.Errorf("default global install wrote no skill %s: %v", name, err)
			}
		}
		if installed, err := agentguidance.ClaudeGlobalModulePaths(home); err != nil || len(installed) != 0 {
			t.Fatalf("default global install wrote a module ledger: %v, %v", installed, err)
		}
		if _, err := os.Stat(filepath.Join(home, ".claude", "lsh", "orchestrator")); !os.IsNotExist(err) {
			t.Fatalf("default global install wrote module storage: %v", err)
		}
	})

	t.Run("workspace install stays monolithic", func(t *testing.T) {
		home := installTestHome(t)
		workspace := t.TempDir()
		t.Chdir(workspace)
		if _, err := RunInstall(claudeInstallArgs("--scope", "workspace"), system.DetectionResult{}); err != nil {
			t.Fatalf("RunInstall(workspace) error = %v", err)
		}
		if installed, err := agentguidance.ClaudeGlobalModulePaths(home); err != nil || len(installed) != 0 {
			t.Fatalf("workspace install wrote a global pilot: %v, %v", installed, err)
		}
	})

	t.Run("dry run", func(t *testing.T) {
		home := installTestHome(t)
		result, err := RunInstall(claudeInstallArgs("--dry-run", claudeModulesFlag), system.DetectionResult{})
		if err != nil || !result.DryRun {
			t.Fatalf("RunInstall(dry run) = DryRun %v, error %v", result.DryRun, err)
		}
		requireEmptyHome(t, home)
	})
}

func TestClaudeModuleOptInMigratesPilotAndKeepsRulesOnRerun(t *testing.T) {
	home := installTestHome(t)
	paths := plannedClaudeModulePaths(t, home)
	if err := legacypilot.Install(home); err != nil {
		t.Fatal(err)
	}
	existedBefore := map[string]bool{}
	for _, path := range paths {
		_, err := os.Stat(path)
		existedBefore[path] = err == nil
	}
	rules := slices.Clone(agentguidance.ClaudeGlobalRuleNames())
	var ruleSkillPaths []string
	for _, name := range rules {
		ruleSkillPaths = append(ruleSkillPaths, claude.RulePath(home, name))
	}
	for _, name := range agentguidance.ClaudeGlobalSkillNames() {
		ruleSkillPaths = append(ruleSkillPaths, filepath.Join(home, ".claude", "skills", name, "SKILL.md"))
	}

	if _, err := RunInstall(claudeInstallArgs(claudeModulesFlag), system.DetectionResult{}); err != nil {
		t.Fatalf("opt-in RunInstall() error = %v", err)
	}
	if installed, err := agentguidance.ClaudeGlobalModulePaths(home); err != nil || len(installed) != 0 {
		t.Fatalf("install left the legacy pilot ledger: %v, %v", installed, err)
	}
	for _, path := range paths[1:] {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("legacy pilot file %s survived the install: %v", path, err)
		}
	}
	if claudeMD := readTextFile(t, paths[0]); strings.Contains(claudeMD, "<!-- lsh:") {
		t.Fatalf("install left lsh blocks in CLAUDE.md:\n%s", claudeMD)
	}

	// The pre-install snapshot planned every migration path, recording the
	// pilot files as they were, so restoring it brings the old layout back.
	manifests, err := filepath.Glob(filepath.Join(home, ".lsh", "backups", "*", backup.ManifestFilename))
	if err != nil || len(manifests) != 1 {
		t.Fatalf("install snapshots = %v, %v; want exactly one", manifests, err)
	}
	manifest, err := backup.ReadManifest(manifests[0])
	if err != nil {
		t.Fatalf("ReadManifest() error = %v", err)
	}
	for _, path := range paths {
		if !slices.ContainsFunc(manifest.Entries, func(entry backup.ManifestEntry) bool {
			return entry.OriginalPath == path && entry.Existed == existedBefore[path]
		}) {
			t.Errorf("pre-install snapshot does not record %s as it was before the install", path)
		}
	}

	// A rerun with the flag and a later install without it keep the rules and
	// skills byte for byte; backups and state may still change.
	installed := pilotFileBytes(t, ruleSkillPaths)
	for _, args := range [][]string{claudeInstallArgs(claudeModulesFlag), claudeInstallArgs()} {
		if _, err := RunInstall(args, system.DetectionResult{}); err != nil {
			t.Fatalf("RunInstall(%q) error = %v", args, err)
		}
		if got := pilotFileBytes(t, ruleSkillPaths); !maps.Equal(got, installed) {
			t.Fatalf("RunInstall(%q) changed the installed rules or skills", args)
		}
	}
}

// A ledger is detected by presence only, so a malformed one still selects the
// pilot; module preparation then rejects it before any pilot file is written.
// Earlier steps of the same run (hooks, persona) may write and are restored by
// the ordinary install rollback; this test asserts only the ten pilot paths.
func TestClaudeModuleOptInMalformedLedgerFailsWithoutWrites(t *testing.T) {
	home := installTestHome(t)
	paths := plannedClaudeModulePaths(t, home)
	mustWriteFile(t, paths[0], []byte("# My own rules\n"))
	mustWriteFile(t, paths[len(paths)-1], []byte("{not json"))
	before := pilotFileBytes(t, paths)

	_, err := RunInstall(claudeInstallArgs(claudeModulesFlag), system.DetectionResult{})
	if err == nil || !strings.Contains(err.Error(), "execute install pipeline") {
		t.Fatalf("RunInstall(malformed ledger) error = %v, want the install pipeline to fail", err)
	}
	if after := pilotFileBytes(t, paths); !maps.Equal(after, before) {
		t.Fatalf("failed opt-in install changed pilot files:\nbefore %v\nafter  %v", before, after)
	}
}
