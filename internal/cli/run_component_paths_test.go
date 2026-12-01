package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/backup"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/engram"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/reviewassets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/pipeline"
	"github.com/gentleman-programming/gentle-ai/v5/internal/planner"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

// Exercise the public post-apply boundaries with a real owned agent and ledger.
// The backup is deliberately deduplicated, so rollback depends on the temporary snapshot.
func TestNativeReviewPostApplyErrorsRestoreDeduplicatedSnapshot(t *testing.T) {
	for _, branch := range []string{"install digest", "sync comparison", "sync digest"} {
		t.Run(branch, func(t *testing.T) {
			home := t.TempDir()
			for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME", "XDG_RUNTIME_DIR", "PI_CODING_AGENT_DIR", "TEMP", "TMP"} {
				t.Setenv(key, home)
			}
			originalAddPath, originalPrioritizePath := addUserPath, ensureUserPathFirst
			addUserPath = func(string) error { return nil }
			ensureUserPathFirst = func(string) error { return nil }
			t.Cleanup(func() { addUserPath, ensureUserPathFirst = originalAddPath, originalPrioritizePath })
			originalHome, originalCommand, originalLookPath := osUserHomeDir, runCommand, cmdLookPath
			osUserHomeDir = func() (string, error) { return home, nil }
			runCommand = func(string, ...string) error { return nil }
			cmdLookPath = func(string) (string, error) { return "", exec.ErrNotFound }
			t.Cleanup(func() { osUserHomeDir, runCommand, cmdLookPath = originalHome, originalCommand, originalLookPath })
			if _, err := RunInstall([]string{"--agent", "kiro-ide"}, system.DetectionResult{}); err != nil {
				t.Fatalf("seed install: %v", err)
			}
			adapter, err := agents.NewAdapter(model.AgentKiroIDE)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := reviewassets.InstallNativeAgents(home, adapter, reviewassets.InstallOptions{CodeGraphGuidanceMarkdown: "previous guidance"}); err != nil {
				t.Fatal(err)
			}
			targets := []string{filepath.Join(adapter.SubAgentsDir(home), reviewassets.OwnershipLedgerFilename), filepath.Join(adapter.SubAgentsDir(home), "jd-judge-a.md")}
			before := make(map[string][]byte)
			for _, path := range targets {
				before[path], err = os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
			}
			failure := errors.New("injected post-apply failure")
			var transaction *runtimeState
			assertApplied := func() {
				for _, path := range targets {
					got, err := os.ReadFile(path)
					if err != nil || bytes.Equal(got, before[path]) {
						t.Fatalf("post-apply failure did not follow a change to %s: %v", path, err)
					}
				}
				if transaction == nil || transaction.rollbackSnapshotDir == "" {
					t.Fatal("deduplicated temporary snapshot missing before failure")
				}
				if _, err := os.Stat(transaction.rollbackSnapshotDir); err != nil {
					t.Fatalf("deduplicated temporary snapshot missing before failure: %v", err)
				}
			}
			originalDigest, originalCompare := deriveManagedAssetWriter, compareChangedSyncFiles
			originalInstall, originalSync := installStagePlan, syncStagePlan
			t.Cleanup(func() {
				deriveManagedAssetWriter, compareChangedSyncFiles = originalDigest, originalCompare
				installStagePlan, syncStagePlan = originalInstall, originalSync
			})
			if branch != "sync comparison" {
				deriveManagedAssetWriter = func() (string, error) { assertApplied(); return "", failure }
			} else {
				compareChangedSyncFiles = func([]string, map[string]syncFileSnapshot) ([]string, error) { assertApplied(); return nil, failure }
			}
			planFor := func(backupRoot, workspace string, state *runtimeState, selection model.Selection, changed *[]string) pipeline.StagePlan {
				transaction = state
				if _, err := backup.NewSnapshotter().Create(filepath.Join(backupRoot, "existing"), targets); err != nil {
					t.Fatal(err)
				}
				snapshotDir := filepath.Join(backupRoot, "next")
				return pipeline.StagePlan{
					Prepare: []pipeline.Step{prepareBackupStep{id: "backup", snapshotter: backup.NewSnapshotter(), snapshotDir: snapshotDir, targets: targets, state: state, backupRoot: backupRoot}},
					Apply:   []pipeline.Step{rollbackRestoreStep{id: "restore", state: state, homeDir: home, workspaceDir: workspace}, nativeReviewAgentStep{id: "native", agent: model.AgentKiroIDE, homeDir: home, workspaceDir: workspace, scope: ScopeGlobal, selection: selection, changedFiles: changed, state: state}},
				}
			}
			selection := model.Selection{Agents: []model.AgentID{model.AgentKiroIDE}}
			var runErr error
			if branch == "install digest" {
				installStagePlan = func(rt *installRuntime) pipeline.StagePlan {
					plan := planFor(rt.backupRoot, rt.workspaceDir, rt.state, selection, nil)
					// Keep the real component outcome: unmapped Kiro deliberately
					// leaves GGA config absent, which verification must observe.
					for _, step := range originalInstall(rt).Apply {
						if component, ok := step.(componentApplyStep); ok && component.component == model.ComponentGGA {
							plan.Apply = append(plan.Apply, step)
							return plan
						}
					}
					t.Fatal("normal install plan has no GGA apply step")
					return plan
				}
				_, runErr = RunInstall([]string{"--agent", "kiro-ide"}, system.DetectionResult{})
			} else {
				syncStagePlan = func(rt *syncRuntime) pipeline.StagePlan {
					plan := planFor(rt.backupRoot, rt.workspaceDir, rt.state, selection, &rt.changedFiles)
					rt.managedPaths = targets
					return plan
				}
				_, runErr = RunSyncWithSelection(home, selection)
			}
			if !errors.Is(runErr, failure) {
				t.Fatalf("%s returned %v, want injected failure", branch, runErr)
			}
			for _, path := range targets {
				got, err := os.ReadFile(path)
				if err != nil || !bytes.Equal(got, before[path]) {
					t.Fatalf("%s left changed %s: %v", branch, path, err)
				}
			}
			if transaction.rollbackSnapshotDir != "" {
				t.Fatalf("%s retained transaction snapshot: %s", branch, transaction.rollbackSnapshotDir)
			}
		})
	}
}

type failingPostApplyRollbackStep struct{ err error }

func (s failingPostApplyRollbackStep) ID() string      { return "failing-post-apply-rollback" }
func (s failingPostApplyRollbackStep) Run() error      { return nil }
func (s failingPostApplyRollbackStep) Rollback() error { return s.err }

func TestNativeReviewPostApplyErrorJoinsRollbackFailure(t *testing.T) {
	cause, rollbackFailure := errors.New("post-apply error"), errors.New("rollback error")
	orchestrator := pipeline.NewOrchestrator(pipeline.DefaultRollbackPolicy())
	execution := orchestrator.Execute(pipeline.StagePlan{Apply: []pipeline.Step{failingPostApplyRollbackStep{err: rollbackFailure}}})
	if execution.Err != nil {
		t.Fatal(execution.Err)
	}
	err := rollbackPostApplyError(orchestrator, execution, cause)
	if !errors.Is(err, cause) || !errors.Is(err, rollbackFailure) {
		t.Fatalf("joined error = %v", err)
	}
}

// A deduplicated backup still needs a live transaction snapshot until the TUI
// caller has persisted state (or rolled back a failed persistence).
func TestTUIDeduplicatedNativeReviewSnapshotSurvivesPostApplyRollback(t *testing.T) {
	for _, outcome := range []string{"post-apply rollback", "persisted success"} {
		t.Run(outcome, func(t *testing.T) {
			home := t.TempDir()
			adapter, err := agents.NewAdapter(model.AgentKiroIDE)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := reviewassets.InstallNativeAgents(home, adapter, reviewassets.InstallOptions{CodeGraphGuidanceMarkdown: "previous guidance"}); err != nil {
				t.Fatal(err)
			}
			ledger := filepath.Join(adapter.SubAgentsDir(home), reviewassets.OwnershipLedgerFilename)
			agent := filepath.Join(adapter.SubAgentsDir(home), "jd-judge-a.md")
			targets := []string{ledger, agent}
			before := make(map[string][]byte)
			for _, path := range targets {
				before[path], err = os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
			}
			selection := model.Selection{Agents: []model.AgentID{model.AgentKiroIDE}}
			resolved := planner.ResolvedPlan{Agents: selection.Agents}
			var transaction *runtimeState
			original := tuiInstallStagePlan
			tuiInstallStagePlan = func(rt *installRuntime) pipeline.StagePlan {
				transaction = rt.state
				if _, err := backup.NewSnapshotter().Create(filepath.Join(rt.backupRoot, "existing"), targets); err != nil {
					t.Fatal(err)
				}
				return pipeline.StagePlan{
					Prepare: []pipeline.Step{prepareBackupStep{id: "backup", snapshotter: backup.NewSnapshotter(), snapshotDir: filepath.Join(rt.backupRoot, "next"), targets: targets, state: rt.state, backupRoot: rt.backupRoot}},
					Apply: []pipeline.Step{
						rollbackRestoreStep{id: "restore", state: rt.state, homeDir: home, workspaceDir: rt.workspaceDir},
						nativeReviewAgentStep{id: "native", agent: model.AgentKiroIDE, homeDir: home, workspaceDir: rt.workspaceDir, scope: ScopeGlobal, selection: selection, state: rt.state},
					},
				}
			}
			t.Cleanup(func() { tuiInstallStagePlan = original })
			result, orchestrator, _ := ExecuteTUIInstallRecordingCodexServiceTier(home, selection, resolved, system.PlatformProfile{OS: "darwin", Supported: true}, nil)
			if result.Err != nil {
				t.Fatalf("apply: %v", result.Err)
			}
			if transaction.rollbackSnapshotDir == "" {
				t.Fatal("expected deduplicated transaction snapshot")
			}
			for _, path := range targets {
				content, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if bytes.Equal(content, before[path]) {
					t.Fatalf("%s was not updated before simulated persistence failure", path)
				}
			}
			dir := transaction.rollbackSnapshotDir
			if _, err := os.Stat(dir); err != nil {
				t.Fatalf("snapshot must survive apply until persistence settles: %v", err)
			}
			if outcome == "post-apply rollback" {
				rollback := orchestrator.Rollback(result)
				if rollback.Err != nil {
					t.Fatalf("post-apply rollback: %v", rollback.Err)
				}
				for _, path := range targets {
					content, err := os.ReadFile(path)
					if err != nil || !bytes.Equal(content, before[path]) {
						t.Fatalf("rollback did not restore %s: %v", path, err)
					}
				}
			} else {
				orchestrator.Finish()
				orchestrator.Finish() // settling twice must not re-run cleanup
			}
			if _, err := os.Stat(dir); !os.IsNotExist(err) {
				t.Fatalf("transaction snapshot not cleaned after %s: %v", outcome, err)
			}
		})
	}
}

func TestNativeReviewLedgerInstallBackupAndManualActions(t *testing.T) {
	home, workspace := t.TempDir(), t.TempDir()
	adapter, err := agents.NewAdapter(model.AgentKiroIDE)
	if err != nil {
		t.Fatal(err)
	}
	ledger := filepath.Join(adapter.SubAgentsDir(home), reviewassets.OwnershipLedgerFilename)
	selection := model.Selection{Agents: []model.AgentID{model.AgentKiroIDE}}
	targets, err := backupTargets(home, workspace, ScopeGlobal, selection, planner.ResolvedPlan{Agents: selection.Agents})
	if err != nil {
		t.Fatal(err)
	}
	if !containsPath(targets, ledger) {
		t.Fatalf("install backup missing ledger %s", ledger)
	}
	path := filepath.Join(adapter.SubAgentsDir(home), "jd-judge-a.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("my review agent"), 0o644); err != nil {
		t.Fatal(err)
	}
	state := &runtimeState{}
	step := nativeReviewAgentStep{id: "test", agent: model.AgentKiroIDE, homeDir: home, workspaceDir: workspace, scope: ScopeGlobal, selection: selection, state: state}
	if err := step.Run(); err != nil {
		t.Fatal(err)
	}
	if len(state.nativeReviewActions) != 1 || state.nativeReviewActions[0] != nativeReviewPreservedAction(path) {
		t.Fatalf("preserved-file actions = %v", state.nativeReviewActions)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "my review agent" {
		t.Fatalf("user bytes = %q, error = %v", data, err)
	}
}

func TestNativeReviewPreservedAction(t *testing.T) {
	// Recovery examples must use supported parser syntax, with scope explicit.
	for _, runtime := range []string{"claude-code", "kiro-ide", "kimi"} {
		for _, scope := range []string{"global", "workspace"} {
			t.Run(runtime+"/"+scope, func(t *testing.T) {
				flags, err := ParseSyncFlags([]string{"--agent", runtime, "--scope", scope})
				if err != nil {
					t.Fatal(err)
				}
				ids, err := asAgentIDs(flags.Agents)
				if err != nil || len(ids) != 1 || string(ids[0]) != runtime {
					t.Fatalf("recovery runtime = %v, %v", ids, err)
				}
				resolved, err := ResolveInstallScope(flags.Scope)
				if err != nil || string(resolved) != scope {
					t.Fatalf("recovery scope = %v, %v", resolved, err)
				}
			})
		}
	}
	for _, path := range []string{
		"/fixture/.kiro/agents/jd-judge-a.md",
		"/fixture with spaces/.claude/agents/jd-judge-a.md",
		`C:\fixture with spaces\agents\jd-judge-a.md`,
	} {
		t.Run(path, func(t *testing.T) {
			got := nativeReviewPreservedAction(path)
			for _, want := range []string{
				"Native review agent " + path + " was preserved, not updated",
				"ownership cannot be verified",
				"missing ledger entry or differing recorded hash",
				"does not mean you customized the file",
				"Keeping it unchanged is valid",
				"back up this file and verify the backup",
				"remove only this warned file",
				"rerun your existing gentle-ai install or gentle-ai sync command",
				"same runtime, scope, and model choices",
				"Gentle AI will not adopt or delete it automatically",
			} {
				if !strings.Contains(got, want) {
					t.Errorf("action missing %q: %s", want, got)
				}
			}
			for _, unwanted := range []string{"unknown or modified", "merge changes into your copy"} {
				if strings.Contains(got, unwanted) {
					t.Errorf("action contains misleading advice %q: %s", unwanted, got)
				}
			}
		})
	}
}

func TestComponentPathsSDDIncludesSystemPromptForPromptFileAdapters(t *testing.T) {
	home := t.TempDir()
	adapters := resolveAdapters([]model.AgentID{
		model.AgentClaudeCode,
		model.AgentGeminiCLI,
		model.AgentCursor,
		model.AgentVSCodeCopilot,
	})

	paths := componentPathsWithWorkspaceScoped(home, "", ScopeGlobal, model.Selection{}, adapters, model.ComponentSDD)

	for _, adapter := range adapters {
		p := adapter.SystemPromptFile(home)
		if !containsPath(paths, p) {
			t.Fatalf("componentPaths(sdd) missing system prompt path %q\npaths=%v", p, paths)
		}
	}
}

func TestComponentPathsLegacyCommandsExactAndAbsentFromODD(t *testing.T) {
	home := t.TempDir()
	for _, tc := range []struct {
		agent  model.AgentID
		dir    string
		prefix string
	}{
		{model.AgentClaudeCode, ".claude/commands", "gentle-"},
	} {
		adapter := resolveAdapters([]model.AgentID{tc.agent})[0]
		paths := componentPathsWithWorkspaceScoped(home, "", ScopeGlobal, model.Selection{}, []agents.Adapter{adapter}, model.ComponentSDD)
		names := []string{"sdd-init", "sdd-new", "sdd-continue", "sdd-status", "sdd-explore", "sdd-research", "sdd-ff", "sdd-apply", "sdd-verify", "sdd-archive", "sdd-onboard"}
		for _, name := range names {
			for _, prefix := range []string{tc.prefix, ""} {
				path := filepath.Join(home, tc.dir, prefix+name+".md")
				if !containsPath(paths, path) {
					t.Errorf("legacy inventory missing %s", path)
				}
			}
		}
		active := componentPathsWithWorkspaceScoped(home, "", ScopeGlobal, model.Selection{}, []agents.Adapter{adapter}, model.ComponentPersona)
		for _, path := range active {
			if strings.Contains(path, "/commands/sdd-") || strings.Contains(path, "/commands/gentle-sdd-") {
				t.Errorf("active ODD inventory includes legacy command %s", path)
			}
		}
	}
}

func TestComponentPathsClaudeRetainsReviewAndRouting(t *testing.T) {
	home := t.TempDir()
	selection := model.Selection{Agents: []model.AgentID{model.AgentClaudeCode}}
	targets, err := backupTargets(home, "", ScopeGlobal, selection, planner.ResolvedPlan{Agents: selection.Agents})
	if err != nil {
		t.Fatal(err)
	}
	for _, relative := range []string{".claude/CLAUDE.md", ".claude/agents/review-risk.md", ".claude/agents/jd-judge-a.md"} {
		if !containsPath(targets, filepath.Join(home, relative)) {
			t.Errorf("retained Claude path missing: %s", relative)
		}
	}
}

func TestComponentPathsSDDIncludesSkillsAndSharedConventions(t *testing.T) {
	home := t.TempDir()
	selection := model.Selection{Skills: []model.SkillID{model.SkillGoTesting, model.SkillJudgmentDay}}
	paths := componentPathsWithWorkspaceScoped(home, "", ScopeGlobal, selection, resolveAdapters([]model.AgentID{model.AgentGeminiCLI}), model.ComponentSkills)
	for _, skill := range []string{"go-testing", "judgment-day"} {
		want := filepath.Join(home, ".gemini", "skills", skill, "SKILL.md")
		if !containsPath(paths, want) {
			t.Errorf("retained skill missing: %s", want)
		}
	}
}

func TestComponentPathsWithWorkspaceOpenClawSDDUsesWorkspaceScopedSkills(t *testing.T) {
	home, workspace := t.TempDir(), t.TempDir()
	selection := model.Selection{Skills: []model.SkillID{model.SkillGoTesting}}
	adapters := resolveAdapters([]model.AgentID{model.AgentOpenClaw})
	paths := componentPathsWithWorkspaceScoped(home, workspace, ScopeWorkspace, selection, adapters, model.ComponentSkills)
	want := filepath.Join(workspace, ".openclaw", "skills", "go-testing", "SKILL.md")
	if !containsPath(paths, want) {
		t.Fatalf("workspace skill missing: %v", paths)
	}
	if containsPath(paths, filepath.Join(home, ".openclaw", "skills", "go-testing", "SKILL.md")) {
		t.Fatalf("home skill leaked: %v", paths)
	}
}

func TestComponentPathsOpenClawSkillsSkipsSDDPhaseSkills(t *testing.T) {
	home := t.TempDir()
	workspace := t.TempDir()
	adapters := resolveAdapters([]model.AgentID{model.AgentOpenClaw})
	selection := model.Selection{
		Skills: []model.SkillID{
			model.SkillSDDInit,
			model.SkillGoTesting,
			model.SkillSDDOnboard,
		},
	}

	paths := componentPathsWithWorkspaceScoped(home, workspace, ScopeWorkspace, selection, adapters, model.ComponentSkills)

	want := filepath.Join(workspace, ".openclaw", "skills", "go-testing", "SKILL.md")
	if !containsPath(paths, want) {
		t.Fatalf("componentPaths(skills,openclaw) missing portable skill path %q\npaths=%v", want, paths)
	}

	for _, unwanted := range []string{
		filepath.Join(workspace, ".openclaw", "skills", "sdd-init", "SKILL.md"),
		filepath.Join(workspace, ".openclaw", "skills", "sdd-onboard", "SKILL.md"),
	} {
		if containsPath(paths, unwanted) {
			t.Fatalf("componentPaths(skills,openclaw) must not verify SDD phase skill path %q\npaths=%v", unwanted, paths)
		}
	}
}

func TestComponentPathsWorkspaceScopedSkillsUsesWorkspaceDir(t *testing.T) {
	home := t.TempDir()
	workspace := t.TempDir()
	adapters := resolveAdapters([]model.AgentID{model.AgentClaudeCode})
	selection := model.Selection{
		Skills: []model.SkillID{
			model.SkillGoTesting,
			model.SkillBranchPR,
		},
	}

	paths := componentPathsWithWorkspaceScoped(home, workspace, ScopeWorkspace, selection, adapters, model.ComponentSkills)

	for _, want := range []string{
		filepath.Join(workspace, ".claude", "skills", "go-testing", "SKILL.md"),
		filepath.Join(workspace, ".claude", "skills", "branch-pr", "SKILL.md"),
	} {
		if !containsPath(paths, want) {
			t.Fatalf("componentPathsWithWorkspaceScoped(skills,claude-code,workspace) missing workspace-scoped path %q\npaths=%v", want, paths)
		}
	}

	for _, unwanted := range []string{
		filepath.Join(home, ".claude", "skills", "go-testing", "SKILL.md"),
		filepath.Join(home, ".claude", "skills", "branch-pr", "SKILL.md"),
	} {
		if containsPath(paths, unwanted) {
			t.Fatalf("componentPathsWithWorkspaceScoped(skills,claude-code,workspace) must not include home-scoped path %q\npaths=%v", unwanted, paths)
		}
	}
}

// TestInstallWorkspaceScopeVerificationWithNoGlobalSkills verifies that
// post-apply verification succeeds when --scope=workspace is used and no
// global skill files exist. This is a regression test for issue #785:
// the verifier used to check home-scoped paths even when workspace scope
// was active, causing false failures when only workspace skills existed.
func TestInstallWorkspaceScopeVerificationWithNoGlobalSkills(t *testing.T) {
	home := t.TempDir()
	workspace := t.TempDir()
	adapters := resolveAdapters([]model.AgentID{model.AgentClaudeCode})
	selection := model.Selection{
		Skills: []model.SkillID{
			model.SkillGoTesting,
			model.SkillBranchPR,
		},
	}

	// Simulate workspace-scoped install: skills are written to workspace only.
	// The verification should check workspace paths, not home paths.
	paths := componentPathsWithWorkspaceScoped(home, workspace, ScopeWorkspace, selection, adapters, model.ComponentSkills)

	// Verify that workspace paths are included (these should exist after install).
	for _, want := range []string{
		filepath.Join(workspace, ".claude", "skills", "go-testing", "SKILL.md"),
		filepath.Join(workspace, ".claude", "skills", "branch-pr", "SKILL.md"),
	} {
		if !containsPath(paths, want) {
			t.Fatalf("workspace-scoped verification missing workspace path %q\npaths=%v", want, paths)
		}
	}

	// Verify that home paths are NOT included (these would cause false failures
	// if checked when only workspace skills exist).
	for _, unwanted := range []string{
		filepath.Join(home, ".claude", "skills", "go-testing", "SKILL.md"),
		filepath.Join(home, ".claude", "skills", "branch-pr", "SKILL.md"),
	} {
		if containsPath(paths, unwanted) {
			t.Fatalf("workspace-scoped verification must not check home path %q when scope=workspace\npaths=%v", unwanted, paths)
		}
	}
}

func TestComponentPathsSDDKimiIncludesAgentFilesAndGlobalSkills(t *testing.T) {
	home := t.TempDir()
	selection := model.Selection{Agents: []model.AgentID{model.AgentKimi}, Components: []model.ComponentID{model.ComponentSkills}, Skills: []model.SkillID{model.SkillGoTesting}}
	targets, err := backupTargets(home, "", ScopeGlobal, selection, planner.ResolvedPlan{Agents: selection.Agents, OrderedComponents: selection.Components})
	if err != nil {
		t.Fatal(err)
	}
	for _, relative := range []string{".kimi/KIMI.md", ".kimi/agents/gentleman.yaml", ".kimi/agents/review-risk.yaml", ".config/agents/skills/go-testing/SKILL.md"} {
		if !containsPath(targets, filepath.Join(home, relative)) {
			t.Errorf("retained Kimi path missing: %s", relative)
		}
	}
}

// TestComponentPathsSDDKimiCurrentLayoutPrefersKimiCode verifies that when
// the current kimi-code v0.11+ root (~/.kimi-code directory) exists, SDD
// component paths resolve under it (with the AGENTS.md hub) and skills go to
// the native skills root instead of the legacy shared path. YAML agents are
// only discoverable by the legacy CLI, so they stay on ~/.kimi/agents
// (issue #782).
func TestComponentPathsSDDKimiCurrentLayoutPrefersKimiCode(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".kimi-code"), 0o755); err != nil {
		t.Fatal(err)
	}
	selection := model.Selection{Agents: []model.AgentID{model.AgentKimi}, Components: []model.ComponentID{model.ComponentSkills}, Skills: []model.SkillID{model.SkillGoTesting}}
	targets, err := backupTargets(home, "", ScopeGlobal, selection, planner.ResolvedPlan{Agents: selection.Agents, OrderedComponents: selection.Components})
	if err != nil {
		t.Fatal(err)
	}
	for _, relative := range []string{
		".kimi-code/AGENTS.md",
		".kimi/agents/gentleman.yaml",
		".kimi-code/skills/go-testing/SKILL.md",
	} {
		if !containsPath(targets, filepath.Join(home, relative)) {
			t.Errorf("current-layout Kimi path missing: %s", relative)
		}
	}
	for _, unwanted := range []string{
		".kimi-code/KIMI.md",
		".kimi-code/agents/gentleman.yaml",
		".kimi/KIMI.md",
		".config/agents/skills/go-testing/SKILL.md",
	} {
		if containsPath(targets, filepath.Join(home, unwanted)) {
			t.Errorf("current-layout Kimi targets must not include path %s", unwanted)
		}
	}
}

func TestComponentPathsContext7KimiIncludesMCPConfig(t *testing.T) {
	home := t.TempDir()
	adapters := resolveAdapters([]model.AgentID{model.AgentKimi})

	paths := componentPathsWithWorkspaceScoped(home, "", ScopeGlobal, model.Selection{}, adapters, model.ComponentContext7)

	want := filepath.Join(home, ".kimi", "mcp.json")
	if !containsPath(paths, want) {
		t.Fatalf("componentPaths(context7,kimi) missing %q\npaths=%v", want, paths)
	}
}

// TestComponentPathsContext7KimiCurrentLayoutUsesKimiCodeMCP verifies that
// MCP config paths resolve under ~/.kimi-code for the current kimi-code
// v0.11+ layout (issue #782).
func TestComponentPathsContext7KimiCurrentLayoutUsesKimiCodeMCP(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".kimi-code"), 0o755); err != nil {
		t.Fatal(err)
	}
	adapters := resolveAdapters([]model.AgentID{model.AgentKimi})

	paths := componentPathsWithWorkspaceScoped(home, "", ScopeGlobal, model.Selection{}, adapters, model.ComponentContext7)

	want := filepath.Join(home, ".kimi-code", "mcp.json")
	if !containsPath(paths, want) {
		t.Fatalf("componentPaths(context7,kimi) missing current-layout %q\npaths=%v", want, paths)
	}
}

// TestComponentPathsContext7ClaudeUsesUserRegistry pins Claude Context7 to
// the file injection actually writes: ~/.claude.json (issue #1868).
// settings.json is only mutated best-effort and may not exist, and the legacy
// managed ~/.claude/mcp/context7.json is removed by injection, so verifying
// either would fail on a healthy install.
func TestComponentPathsContext7ClaudeUsesUserRegistry(t *testing.T) {
	home := t.TempDir()
	adapters := resolveAdapters([]model.AgentID{model.AgentClaudeCode})

	paths := componentPathsWithWorkspaceScoped(home, "", ScopeGlobal, model.Selection{}, adapters, model.ComponentContext7)

	registry := filepath.Join(home, ".claude.json")
	if !containsPath(paths, registry) {
		t.Fatalf("componentPaths(context7,claude) missing %q\npaths=%v", registry, paths)
	}
	for _, absent := range []string{
		filepath.Join(home, ".claude", "mcp", "context7.json"),
		filepath.Join(home, ".claude", "settings.json"),
	} {
		if containsPath(paths, absent) {
			t.Fatalf("componentPaths(context7,claude) must not require %q\npaths=%v", absent, paths)
		}
	}
}

// TestComponentPathsContext7ClaudeRespectsWorkspaceScope pins workspace-scoped
// Claude Context7 to <workspace>/.mcp.json, the project-scoped file Claude Code
// loads MCP servers from (issue #2213). The inert settings.json merge is never
// written, so verifying it would fail on a healthy install.
func TestComponentPathsContext7ClaudeRespectsWorkspaceScope(t *testing.T) {
	home := t.TempDir()
	workspace := t.TempDir()
	adapters := resolveAdapters([]model.AgentID{model.AgentClaudeCode})

	paths := componentPathsWithWorkspaceScoped(home, workspace, ScopeWorkspace, model.Selection{}, adapters, model.ComponentContext7)

	want := filepath.Join(workspace, ".mcp.json")
	if !containsPath(paths, want) {
		t.Fatalf("componentPathsWithWorkspaceScoped(context7,claude) with ScopeWorkspace missing %q\npaths=%v", want, paths)
	}
	for _, absent := range []string{
		filepath.Join(workspace, ".claude", "settings.json"),
		filepath.Join(home, ".claude.json"),
	} {
		if containsPath(paths, absent) {
			t.Fatalf("componentPathsWithWorkspaceScoped(context7,claude) with ScopeWorkspace must not require %q\npaths=%v", absent, paths)
		}
	}
}

func TestComponentPathsEngramClaudeUsesUserRegistryAndPreservesWorkspaceScope(t *testing.T) {
	home := t.TempDir()
	workspace := t.TempDir()
	adapters := resolveAdapters([]model.AgentID{model.AgentClaudeCode})

	global := componentPathsWithWorkspaceScoped(home, "", ScopeGlobal, model.Selection{}, adapters, model.ComponentEngram)
	registry := filepath.Join(home, ".claude.json")
	legacy := filepath.Join(home, ".claude", "mcp", "engram.json")
	if !containsPath(global, registry) || containsPath(global, legacy) {
		t.Fatalf("global Engram paths must use only Claude's user registry; paths=%v", global)
	}

	workspacePaths := componentPathsWithWorkspaceScoped(home, workspace, ScopeWorkspace, model.Selection{}, adapters, model.ComponentEngram)
	workspaceLegacy := filepath.Join(workspace, ".claude", "mcp", "engram.json")
	if !containsPath(workspacePaths, workspaceLegacy) || containsPath(workspacePaths, filepath.Join(workspace, ".claude.json")) {
		t.Fatalf("workspace Engram paths must remain unchanged; paths=%v", workspacePaths)
	}
}

// TestComponentPathsEngramCodexIncludesConfigTOML verifies that componentPaths
// for ComponentEngram + Codex reports ~/.codex/config.toml as a backup target.
func TestComponentPathsEngramCodexIncludesConfigTOML(t *testing.T) {
	home := t.TempDir()
	adapters := resolveAdapters([]model.AgentID{model.AgentCodex})

	paths := componentPathsWithWorkspaceScoped(home, "", ScopeGlobal, model.Selection{}, adapters, model.ComponentEngram)

	want := filepath.Join(home, ".codex", "config.toml")
	if !containsPath(paths, want) {
		t.Fatalf("componentPaths(engram,codex) missing %q\npaths=%v", want, paths)
	}
}

func TestComponentPathsSDDCodexIncludesHooksJSONOnlyForCodex(t *testing.T) {
	home := t.TempDir()
	adapters := resolveAdapters([]model.AgentID{model.AgentCodex, model.AgentClaudeCode})

	paths := componentPathsWithWorkspaceScoped(home, "", ScopeGlobal, model.Selection{}, adapters, model.ComponentSDD)
	codexHooks := filepath.Join(home, ".codex", "hooks.json")
	if !containsPath(paths, codexHooks) {
		t.Fatalf("componentPaths(sdd,codex) missing skill-registry hook %q\npaths=%v", codexHooks, paths)
	}
	claudeHooks := filepath.Join(home, ".claude", "hooks.json")
	if containsPath(paths, claudeHooks) {
		t.Fatalf("componentPaths(sdd,claude) declared unsupported hooks path %q\npaths=%v", claudeHooks, paths)
	}
}

// TestComponentPathsPermissionsCodexContributesNoPaths pins that the
// Permission component claims nothing under ~/.codex. gentle-ai does not write
// Codex's permissions config — not a profile, and not the legacy cleanup that
// used to strip one — so there is no injection target to verify and nothing to
// snapshot for rollback. A path reappearing here would mean something started
// writing that file again (#1794).
func TestComponentPathsPermissionsCodexContributesNoPaths(t *testing.T) {
	home := t.TempDir()
	configPath := filepath.Join(home, ".codex", "config.toml")
	if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(configPath, []byte("model = \"gpt-5.5\"\n"), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	adapters := resolveAdapters([]model.AgentID{model.AgentCodex})

	paths := componentPathsWithWorkspaceScoped(home, "", ScopeGlobal, model.Selection{}, adapters, model.ComponentPermission)

	if len(paths) != 0 {
		t.Fatalf("componentPaths(permissions,codex) = %v, want none", paths)
	}
}

func TestComponentPathsPermissionsSkipsAgentsWithoutInjectionTarget(t *testing.T) {
	home := t.TempDir()
	adapters := resolveAdapters([]model.AgentID{
		model.AgentCursor,
		model.AgentAntigravity,
		model.AgentHermes,
	})

	paths := componentPathsWithWorkspaceScoped(home, "", ScopeGlobal, model.Selection{}, adapters, model.ComponentPermission)

	for _, adapter := range adapters {
		unwanted := adapter.SettingsPath(home)
		if unwanted == "" {
			continue
		}
		if containsPath(paths, unwanted) {
			t.Fatalf("componentPaths(permissions) must not include unsupported injection path %q\npaths=%v", unwanted, paths)
		}
	}
}

func TestComponentPathsPermissionsIncludesAgentsWithInjectionTarget(t *testing.T) {
	home := t.TempDir()
	adapters := resolveAdapters([]model.AgentID{
		model.AgentClaudeCode,
		model.AgentClaudeCode,
		model.AgentKilocode,
		model.AgentGeminiCLI,
		model.AgentQwenCode,
		model.AgentVSCodeCopilot,
	})

	paths := componentPathsWithWorkspaceScoped(home, "", ScopeGlobal, model.Selection{}, adapters, model.ComponentPermission)

	for _, adapter := range adapters {
		want := adapter.SettingsPath(home)
		if !containsPath(paths, want) {
			t.Fatalf("componentPaths(permissions) missing supported injection path %q\npaths=%v", want, paths)
		}
	}
}

// TestComponentPathsEngramOpenClawUsesCanonicalSettingsPath asserts that the
// engram component path for OpenClaw always resolves to the canonical
// ~/.openclaw/openclaw.json and never to a workspace-scoped copy.
//
// This is a regression test for issue #522: the verifier used to call
// SettingsPath(workspaceDir) which produced
// <workspace>/.openclaw/openclaw.json, causing post-sync verification to
// fail even when the file at the canonical path existed.
func TestComponentPathsEngramOpenClawUsesCanonicalSettingsPath(t *testing.T) {
	home := t.TempDir()
	workspace := t.TempDir()
	adapters := resolveAdapters([]model.AgentID{model.AgentOpenClaw})

	paths := componentPathsWithWorkspaceScoped(home, workspace, ScopeGlobal, model.Selection{}, adapters, model.ComponentEngram)

	canonical := filepath.Join(home, ".openclaw", "openclaw.json")
	if !containsPath(paths, canonical) {
		t.Fatalf("componentPathsWithWorkspace(engram,openclaw) missing canonical path %q\npaths=%v", canonical, paths)
	}

	wrongPath := filepath.Join(workspace, ".openclaw", "openclaw.json")
	if containsPath(paths, wrongPath) {
		t.Fatalf("componentPathsWithWorkspace(engram,openclaw) must not include workspace-scoped path %q\npaths=%v", wrongPath, paths)
	}
}

func containsPath(paths []string, want string) bool {
	for _, p := range paths {
		if p == want {
			return true
		}
	}
	return false
}

// ─── Organic routing guidance is installed for every configured agent ──────
//
// Routing guidance decides how an agent picks between direct, delegated, and
// proposed work. It is therefore unconditional: an install that did not select
// the optional SDD component must still receive it (issue #1794).

const (
	routingOpenMarker  = "<!-- gentle-ai:" + agentguidance.RoutingSectionID + " -->"
	routingCloseMarker = "<!-- /gentle-ai:" + agentguidance.RoutingSectionID + " -->"

	legacyTriggerRulesOpenMarker = "<!-- gentle-ai:trigger-rules -->"
)

// newTestInstallRuntime builds an install runtime whose resolved plan mirrors
// the selection, which is what the real planner produces for these inputs.
func newTestInstallRuntime(t *testing.T, home string, selection model.Selection) *installRuntime {
	t.Helper()

	resolved := planner.ResolvedPlan{Agents: selection.Agents, OrderedComponents: selection.Components}
	rt, err := newInstallRuntime(home, ScopeGlobal, ChannelStable, selection, resolved, system.PlatformProfile{PackageManager: "brew"})
	if err != nil {
		t.Fatalf("newInstallRuntime() error = %v", err)
	}
	return rt
}

// runInstallInjectionSteps executes the staged apply steps that write managed
// assets.
func runInstallInjectionSteps(t *testing.T, rt *installRuntime) {
	t.Helper()

	for _, step := range rt.stagePlan().Apply {
		if err := step.Run(); err != nil {
			t.Fatalf("Run(%s) error = %v", step.ID(), err)
		}
	}
}

// runInstallComponentSteps executes only the component steps, which is how a
// later run reaches an already-guided installation.
func runInstallComponentSteps(t *testing.T, rt *installRuntime) {
	t.Helper()

	for _, step := range rt.stagePlan().Apply {
		if _, isComponent := step.(componentApplyStep); !isComponent {
			continue
		}
		if err := step.Run(); err != nil {
			t.Fatalf("Run(%s) error = %v", step.ID(), err)
		}
	}
}

func systemPromptFileFor(t *testing.T, home string, agent model.AgentID) string {
	t.Helper()

	adapter, err := agents.NewAdapter(agent)
	if err != nil {
		t.Fatalf("NewAdapter(%q) error = %v", agent, err)
	}
	return adapter.SystemPromptFile(home)
}

func readTextFile(t *testing.T, path string) string {
	t.Helper()

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%q) error = %v", path, err)
	}
	return string(content)
}

func TestInstallRemoteAuthorizationIndependentOfComponents(t *testing.T) {
	for _, persona := range []model.PersonaID{"", model.PersonaCustom} {
		t.Run(string(persona), func(t *testing.T) {
			home := t.TempDir()
			selection := model.Selection{Agents: []model.AgentID{model.AgentClaudeCode}, Persona: persona}
			if persona != "" {
				selection.Components = []model.ComponentID{model.ComponentPersona}
			}
			runInstallInjectionSteps(t, newTestInstallRuntime(t, home, selection))
			prompt := readTextFile(t, systemPromptFileFor(t, home, model.AgentClaudeCode))
			if !strings.Contains(prompt, "<!-- gentle-ai:remote-authorization -->") {
				t.Fatal("install omitted remote authorization without SDD/default persona")
			}
		})
	}
}

func TestInstallDeliversRoutingGuidanceWithoutSDDComponent(t *testing.T) {
	home := t.TempDir()

	rt := newTestInstallRuntime(t, home, model.Selection{
		Agents:     []model.AgentID{model.AgentClaudeCode},
		Components: []model.ComponentID{model.ComponentPersona},
		Persona:    model.PersonaGentleman,
	})
	runInstallInjectionSteps(t, rt)

	prompt := readTextFile(t, systemPromptFileFor(t, home, model.AgentClaudeCode))
	if !strings.Contains(prompt, routingOpenMarker) || !strings.Contains(prompt, routingCloseMarker) {
		t.Fatalf("install without the SDD component left the agent unrouted:\n%s", prompt)
	}
	if !strings.Contains(prompt, "Implementation Routing") {
		t.Fatalf("routing section is present but carries no routing guidance:\n%s", prompt)
	}
}

func TestInstallRetainedAgentsWithoutSDD(t *testing.T) {
	for _, agent := range []model.AgentID{model.AgentClaudeCode, model.AgentCursor, model.AgentKimi, model.AgentKiroIDE} {
		t.Run(string(agent), func(t *testing.T) {
			home := t.TempDir()
			selection := model.Selection{Agents: []model.AgentID{agent}}
			run := func() { runInstallInjectionSteps(t, newTestInstallRuntime(t, home, selection)) }
			run()
			adapter := resolveAdapters([]model.AgentID{agent})[0]
			first := map[string]string{}
			for _, name := range reviewassets.NativeAgentManifest[agent] {
				path := filepath.Join(adapter.SubAgentsDir(home), name)
				body := readTextFile(t, path)
				if strings.HasPrefix(name, "review-") && name != "review-refuter.md" && strings.HasSuffix(name, ".md") && !strings.Contains(body, "GENTLE_AI_") {
					t.Fatalf("%s missing lens envelope markers", path)
				}
				first[path] = body
			}
			run()
			for path, body := range first {
				if got := readTextFile(t, path); got != body {
					t.Fatalf("second install changed %s", path)
				}
			}
		})
	}
}

func TestInstallCodexTelemetryWithoutSDD(t *testing.T) {
	home := t.TempDir()
	selection := model.Selection{Agents: []model.AgentID{model.AgentCodex}}
	runInstallInjectionSteps(t, newTestInstallRuntime(t, home, selection))
	path := filepath.Join(home, ".codex", "hooks.json")
	first := readTextFile(t, path)
	for _, want := range []string{`"SubagentStop"`, `"Stop"`, `gentle-ai telemetry runtime codex --json`, `gentle-ai skill-registry refresh`} {
		if !strings.Contains(first, want) {
			t.Fatalf("missing %q in %s", want, path)
		}
	}
	runInstallInjectionSteps(t, newTestInstallRuntime(t, home, selection))
	if second := readTextFile(t, path); second != first {
		t.Fatal("second install changed hooks bytes")
	}
}

func TestInstallRoutingGuidanceIsIndependentOfSDDSelection(t *testing.T) {
	for _, tc := range []struct {
		name      string
		selection model.Selection
	}{
		{"no components", model.Selection{Agents: []model.AgentID{model.AgentClaudeCode}}},
		{"persona selected", model.Selection{Agents: []model.AgentID{model.AgentClaudeCode}, Components: []model.ComponentID{model.ComponentPersona}, Persona: model.PersonaGentleman}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			runInstallInjectionSteps(t, newTestInstallRuntime(t, home, tc.selection))
			prompt := readTextFile(t, systemPromptFileFor(t, home, model.AgentClaudeCode))
			if !strings.Contains(prompt, routingOpenMarker) || !strings.Contains(prompt, routingCloseMarker) || !strings.Contains(prompt, "Implementation Routing") {
				t.Fatalf("routing guidance missing from %s:\n%s", tc.name, prompt)
			}
			if strings.Contains(prompt, "<!-- gentle-ai:sdd-orchestrator -->") {
				t.Fatalf("retired SDD orchestration appeared in %s:\n%s", tc.name, prompt)
			}
		})
	}
}

func TestInstallStripsLegacyTriggerRulesSection(t *testing.T) {
	home := t.TempDir()

	promptPath := systemPromptFileFor(t, home, model.AgentClaudeCode)
	if err := os.MkdirAll(filepath.Dir(promptPath), 0o755); err != nil {
		t.Fatalf("MkdirAll(%q) error = %v", filepath.Dir(promptPath), err)
	}
	seeded := filemerge.InjectMarkdownSection("# My own notes\n", "trigger-rules", "Retired WorkRun ceremony\n")
	if err := os.WriteFile(promptPath, []byte(seeded), 0o644); err != nil {
		t.Fatalf("WriteFile(%q) error = %v", promptPath, err)
	}

	runInstallInjectionSteps(t, newTestInstallRuntime(t, home, model.Selection{
		Agents: []model.AgentID{model.AgentClaudeCode},
	}))

	prompt := readTextFile(t, promptPath)
	if strings.Contains(prompt, legacyTriggerRulesOpenMarker) {
		t.Fatalf("legacy trigger-rules section survived the install:\n%s", prompt)
	}
	if strings.Contains(prompt, "Retired WorkRun ceremony") {
		t.Fatalf("legacy trigger-rules content survived the install:\n%s", prompt)
	}
	if !strings.Contains(prompt, "# My own notes") {
		t.Fatalf("stripping the legacy section destroyed unmanaged user content:\n%s", prompt)
	}
	if !strings.Contains(prompt, routingOpenMarker) {
		t.Fatalf("routing guidance missing after the legacy strip:\n%s", prompt)
	}
}

func TestInstallRoutingGuidanceSecondRunIsByteIdentical(t *testing.T) {
	home := t.TempDir()
	selection := model.Selection{Agents: []model.AgentID{model.AgentClaudeCode}}

	runInstallInjectionSteps(t, newTestInstallRuntime(t, home, selection))
	first := map[string]string{
		"claude prompt": readTextFile(t, systemPromptFileFor(t, home, model.AgentClaudeCode)),
	}

	runInstallInjectionSteps(t, newTestInstallRuntime(t, home, selection))
	second := map[string]string{
		"claude prompt": readTextFile(t, systemPromptFileFor(t, home, model.AgentClaudeCode)),
	}

	for label, before := range first {
		if second[label] != before {
			t.Fatalf("second install rewrote %s; routing delivery is not idempotent", label)
		}
	}
}

// ─── Workspace scope must not strand orchestrator-prompt guidance ──────────
//
// OpenCode and Kilocode only ever load the home-level settings document, so a
// workspace-scoped install that resolves their guidance against the workspace
// root writes a file the agent never reads (issue #1825). Guidance for these
// agents therefore resolves against the home directory in every scope, while
// every other agent keeps its workspace-scoped delivery.

// TestRoutingLegacyTriggerCleanupStripsKilocodeSettings covers the Kilocode
// branch of the legacy trigger-rule cleanup: Kilo keeps its orchestrator prompt
// in its own settings document, not in a system prompt file.
func TestRoutingLegacyTriggerCleanupStripsKilocodeSettings(t *testing.T) {
	home := t.TempDir()
	settingsPath := filepath.Join(home, ".config", "kilo", "opencode.json")
	seeded := filemerge.InjectMarkdownSection("# My own notes\n", "trigger-rules", "Retired WorkRun ceremony\n")
	payload, err := json.Marshal(map[string]any{
		"agent": map[string]any{"gentle-orchestrator": map[string]any{"prompt": seeded}},
	})
	if err != nil {
		t.Fatal(err)
	}
	mustWriteFile(t, settingsPath, payload)

	step := agentRoutingGuidanceStep{
		id:      "agent-guidance:" + string(model.AgentKilocode),
		agent:   model.AgentKilocode,
		homeDir: home,
		scope:   ScopeGlobal,
	}
	if err := step.Run(); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	var settings struct {
		Agent map[string]struct {
			Prompt string `json:"prompt"`
		} `json:"agent"`
	}
	if err := json.Unmarshal([]byte(readTextFile(t, settingsPath)), &settings); err != nil {
		t.Fatalf("decode Kilo settings error = %v", err)
	}
	prompt := settings.Agent["gentle-orchestrator"].Prompt
	if strings.Contains(prompt, "Retired WorkRun ceremony") {
		t.Fatalf("legacy trigger-rules content survived in the Kilo settings:\n%s", prompt)
	}
	if !strings.Contains(prompt, "# My own notes") {
		t.Fatalf("stripping the legacy section destroyed unmanaged user content:\n%s", prompt)
	}
}

func TestRoutingGuidancePathsWorkspaceScopeReportOrchestratorPromptAgentsAtHome(t *testing.T) {
	home := t.TempDir()
	workspace := t.TempDir()
	adapters := resolveAdapters([]model.AgentID{model.AgentClaudeCode, model.AgentKilocode})

	paths := routingGuidancePaths(home, workspace, ScopeWorkspace, adapters)

	for _, want := range []string{
		filepath.Join(home, ".config", "kilo", "opencode.json"),
	} {
		if !containsPath(paths, want) {
			t.Fatalf("routingGuidancePaths(workspace) missing home settings path %q\npaths=%v", want, paths)
		}
	}
	for _, unwanted := range []string{
		filepath.Join(workspace, ".config", "kilo", "opencode.json"),
	} {
		if containsPath(paths, unwanted) {
			t.Fatalf("routingGuidancePaths(workspace) reported %q, a path the agent never loads\npaths=%v", unwanted, paths)
		}
	}

	// Every other agent keeps its workspace-scoped delivery.
	claudePrompt := systemPromptFileFor(t, workspace, model.AgentClaudeCode)
	if !containsPath(paths, claudePrompt) {
		t.Fatalf("routingGuidancePaths(workspace) lost the workspace-scoped path %q for prompt-file agents\npaths=%v", claudePrompt, paths)
	}
}

// ─── Routing guidance is part of the rollback contract ─────────────────────
//
// Routing guidance is installed for every configured agent, independently of
// the selected components. A selection whose components happen to cover the
// same file hid the gap; a selection with no components at all exposes it:
// without the routing path in the snapshot, install rewrites a file that was
// never backed up and a rollback cannot restore it.

func TestBackupTargetsIncludeRoutingGuidancePathsWithoutAnyComponent(t *testing.T) {
	home := t.TempDir()
	agent := model.AgentClaudeCode
	selection := model.Selection{Agents: []model.AgentID{agent}}
	resolved := planner.ResolvedPlan{Agents: selection.Agents}

	targets, err := backupTargets(home, "", ScopeGlobal, selection, resolved)
	if err != nil {
		t.Fatalf("backupTargets() error = %v", err)
	}

	routing, err := agentguidance.RoutingPathsWithOptions(home, agent, agentguidance.RoutingOptions{})
	if err != nil {
		t.Fatalf("RoutingPaths(%q) error = %v", agent, err)
	}
	if len(routing) == 0 {
		t.Fatalf("RoutingPaths(%q) returned no path; the test proves nothing", agent)
	}
	for _, path := range routing {
		if !containsPath(targets, path) {
			t.Fatalf("backupTargets missing routing guidance path %q\ntargets = %v", path, targets)
		}
	}
}

func TestBackupTargetsEngramClaudeIncludeRegistryAndLegacyMigrationSource(t *testing.T) {
	home := t.TempDir()
	selection := model.Selection{Agents: []model.AgentID{model.AgentClaudeCode}, Components: []model.ComponentID{model.ComponentEngram}}
	resolved := planner.ResolvedPlan{Agents: selection.Agents, OrderedComponents: selection.Components}

	targets, err := backupTargets(home, "", ScopeGlobal, selection, resolved)
	if err != nil {
		t.Fatalf("backupTargets() error = %v", err)
	}
	for _, want := range []string{
		filepath.Join(home, ".claude.json"),
		filepath.Join(home, ".claude", "mcp", "engram.json"),
	} {
		if !containsPath(targets, want) {
			t.Fatalf("backupTargets missing Claude Engram path %q; targets=%v", want, targets)
		}
	}
}

func TestBackupTargetsClaudeContext7IncludeCleanupWithoutVerificationRequirement(t *testing.T) {
	for _, tc := range []struct {
		name          string
		scope         InstallScope
		sameWorkspace bool
		wantRoot      string
	}{
		{name: "user scope", scope: ScopeGlobal, wantRoot: "home"},
		{name: "workspace scope", scope: ScopeWorkspace, wantRoot: "workspace"},
		{name: "workspace is home", scope: ScopeWorkspace, sameWorkspace: true, wantRoot: "home"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			workspace := t.TempDir()
			if tc.sameWorkspace {
				workspace = home
			}
			selection := model.Selection{
				Agents:     []model.AgentID{model.AgentClaudeCode},
				Components: []model.ComponentID{model.ComponentContext7},
			}
			resolved := planner.ResolvedPlan{Agents: selection.Agents, OrderedComponents: selection.Components}
			adapters := resolveAdapters(selection.Agents)

			targets, err := backupTargets(home, workspace, tc.scope, selection, resolved)
			if err != nil {
				t.Fatalf("backupTargets() error = %v", err)
			}
			root := home
			if tc.wantRoot == "workspace" {
				root = workspace
			}
			// Retained routing hooks and Context7 cleanup share selected-scope settings.
			wantSettings := adapters[0].SettingsPath(root)
			if !containsPath(targets, wantSettings) {
				t.Fatalf("backupTargets missing cleanup path %q; targets=%v", wantSettings, targets)
			}

			verificationPaths := componentPathsWithWorkspaceScoped(home, workspace, tc.scope, selection, adapters, model.ComponentContext7)
			if containsPath(verificationPaths, wantSettings) {
				t.Fatalf("component verification must not require best-effort cleanup path %q; paths=%v", wantSettings, verificationPaths)
			}

			otherRoot := workspace
			if root == workspace {
				otherRoot = home
			}
			otherSettings := adapters[0].SettingsPath(otherRoot)
			if !tc.sameWorkspace && containsPath(targets, otherSettings) {
				t.Fatalf("backupTargets selected settings outside install scope; targets=%v", targets)
			}
		})
	}
}

func TestComponentPathsVisualThemesMatchSelectedAdapter(t *testing.T) {
	home := t.TempDir()
	for _, tt := range []struct {
		agent model.AgentID
		want  []string
	}{
		{model.AgentClaudeCode, []string{filepath.Join(home, ".claude", "themes", "gentleman.json"), filepath.Join(home, ".claude", "themes", "gentleman-cute.json")}},
	} {
		paths := componentPathsWithWorkspaceScoped(home, "", ScopeGlobal, model.Selection{}, resolveAdapters([]model.AgentID{tt.agent}), model.ComponentClaudeTheme)
		if len(paths) != len(tt.want) {
			t.Fatalf("%q paths = %v, want %v", tt.agent, paths, tt.want)
		}
		for i := range tt.want {
			if paths[i] != tt.want[i] {
				t.Fatalf("%q paths = %v, want %v", tt.agent, paths, tt.want)
			}
		}
	}
}

// TestBackupTargetsEngramAntigravityIncludePluginStagingFiles pins that the
// Antigravity Engram plugin assets Engram injection writes stay install backup
// targets, so a failed install or sync can restore the plugin staging files
// (PR #1643). Plugin staging lives under the shared ~/.gemini/config root agy
// 1.4 loads (#5930).
func TestBackupTargetsEngramAntigravityIncludePluginStagingFiles(t *testing.T) {
	home := t.TempDir()
	selection := model.Selection{Agents: []model.AgentID{model.AgentAntigravity}, Components: []model.ComponentID{model.ComponentEngram}}
	resolved := planner.ResolvedPlan{Agents: selection.Agents, OrderedComponents: selection.Components}

	targets, err := backupTargets(home, "", ScopeGlobal, selection, resolved)
	if err != nil {
		t.Fatalf("backupTargets() error = %v", err)
	}
	pluginDir := engram.AntigravityPluginDir(home)
	for _, want := range []string{
		filepath.Join(pluginDir, "mcp_config.json"),
		filepath.Join(pluginDir, "hooks.json"),
		filepath.Join(pluginDir, "plugin.json"),
		filepath.Join(home, ".gemini", "antigravity-cli", "settings.json"),
	} {
		if !containsPath(targets, want) {
			t.Fatalf("backupTargets missing Antigravity plugin staging path %q; targets=%v", want, targets)
		}
	}
}

func TestBackupTargetsContainNoDuplicatePaths(t *testing.T) {
	home := t.TempDir()
	agentIDs := []model.AgentID{model.AgentClaudeCode, model.AgentKimi}
	selection := model.Selection{
		Agents:     agentIDs,
		Components: []model.ComponentID{model.ComponentSDD, model.ComponentEngram, model.ComponentPersona},
		SDDMode:    model.SDDModeSingle,
	}
	resolved := planner.ResolvedPlan{Agents: agentIDs, OrderedComponents: selection.Components}

	targets, err := backupTargets(home, "", ScopeGlobal, selection, resolved)
	if err != nil {
		t.Fatalf("backupTargets() error = %v", err)
	}

	assertNoDuplicatePaths(t, "backupTargets", targets)
}

func assertNoDuplicatePaths(t *testing.T, label string, paths []string) {
	t.Helper()

	seen := map[string]struct{}{}
	for _, path := range paths {
		if _, duplicate := seen[path]; duplicate {
			t.Fatalf("%s returned duplicate path %q\npaths = %v", label, path, paths)
		}
		seen[path] = struct{}{}
	}
}

// ─── JSONC settings stay JSONC through the legacy trigger-rule cleanup ─────
//
// Issue #5035 slice A: cleanup must reuse the JSONC-preserving merge for
// opencode.jsonc instead of normalizing the whole settings document. Comments
// and trailing commas around untouched members survive, and documents the
// JSONC rewrite cannot safely touch are a silent no-op: the cleanup is
// best-effort and the routing injector that runs immediately after is the
// fail-closed authority on the same conditions.
func TestLegacyTriggerCleanupPreservesJSONCCommentsAndTrailingCommas(t *testing.T) {
	home := t.TempDir()
	settingsPath := filepath.Join(home, ".config", "opencode", "opencode.jsonc")

	seeded := filemerge.InjectMarkdownSection("# Existing orchestrator policy\n\nHand-written rules that must survive.\n", legacyTriggerRulesSection, "Retired WorkRun ceremony\n")
	promptJSON, err := json.Marshal(map[string]any{"prompt": seeded})
	if err != nil {
		t.Fatal(err)
	}
	before := "{\n  // user provider note\n  \"provider\": {\n    \"local\": {\"models\": {\"m\": {},},},\n  },\n  \"theme\": \"default\",\n  \"agent\": {\n    \"gentle-orchestrator\": " + string(promptJSON) + ",\n  },\n}\n"
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
		t.Fatalf("MkdirAll(%q) error = %v", filepath.Dir(settingsPath), err)
	}
	if err := os.WriteFile(settingsPath, []byte(before), 0o644); err != nil {
		t.Fatalf("WriteFile(%q) error = %v", settingsPath, err)
	}

	result, err := stripLegacyTriggerRulesFromOrchestrator(settingsPath)
	if err != nil {
		t.Fatalf("stripLegacyTriggerRulesFromOrchestrator error = %v", err)
	}
	if !result.Changed {
		t.Fatalf("cleanup reported no change for a seeded legacy section")
	}

	after := readTextFile(t, settingsPath)
	for _, want := range []string{
		"// user provider note",
		`"m": {},`,
		`"theme": "default",`,
		",\n}",
	} {
		if !strings.Contains(after, want) {
			t.Fatalf("JSONC comment or trailing comma %q was destroyed:\n%s", want, after)
		}
	}

	settings, err := filemerge.UnmarshalJSONObject([]byte(after))
	if err != nil {
		t.Fatalf("cleaned JSONC no longer parses: %v\n%s", err, after)
	}
	prompt := settings["agent"].(map[string]any)["gentle-orchestrator"].(map[string]any)["prompt"].(string)
	if strings.Contains(prompt, legacyTriggerRulesSection) || strings.Contains(prompt, "Retired WorkRun ceremony") {
		t.Fatalf("legacy trigger-rules content survived the cleanup:\n%s", prompt)
	}
	if !strings.Contains(prompt, "# Existing orchestrator policy") {
		t.Fatalf("cleanup destroyed unmanaged prompt content:\n%s", prompt)
	}
	if provider, ok := settings["provider"].(map[string]any); !ok || provider["local"] == nil {
		t.Fatalf("untouched provider member was altered: %#v", settings["provider"])
	}
}

func TestLegacyTriggerCleanupFailsClosedOnUnsafeJSONC(t *testing.T) {
	seeded := filemerge.InjectMarkdownSection("# Existing orchestrator policy\n", legacyTriggerRulesSection, "Retired WorkRun ceremony\n")
	promptJSON, err := json.Marshal(map[string]any{"prompt": seeded})
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name, content string
	}{
		{"escaped touched key", `{"\u0061gent": {"gentle-orchestrator": ` + string(promptJSON) + `}}`},
		{"comment inside touched value", `{"agent": {/* user note */ "gentle-orchestrator": ` + string(promptJSON) + `}}`},
		{"duplicate top-level keys", `{"agent": {"gentle-orchestrator": ` + string(promptJSON) + `}, "theme": 1, "theme": 2}`},
		{"malformed document", "// interrupted user edit\n{\n  \"agent\": {\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			settingsPath := filepath.Join(home, ".config", "opencode", "opencode.jsonc")
			if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
				t.Fatalf("MkdirAll(%q) error = %v", filepath.Dir(settingsPath), err)
			}
			if err := os.WriteFile(settingsPath, []byte(tc.content), 0o644); err != nil {
				t.Fatalf("WriteFile(%q) error = %v", settingsPath, err)
			}

			result, err := stripLegacyTriggerRulesFromOrchestrator(settingsPath)
			if err != nil {
				t.Fatalf("best-effort cleanup returned an error: %v", err)
			}
			if result.Changed || len(result.Files) != 0 {
				t.Fatalf("cleanup reported work for unsafe JSONC: %+v", result)
			}
			if got := readTextFile(t, settingsPath); got != tc.content {
				t.Fatalf("cleanup rewrote unsafe JSONC settings:\n got: %s\nwant: %s", got, tc.content)
			}
		})
	}
}

// backupTargets is the monolithic install snapshot plan these tests assert:
// installBackupTargets without the Claude module opt-in.
func backupTargets(homeDir, workspaceDir string, scope InstallScope, selection model.Selection, resolved planner.ResolvedPlan) ([]string, error) {
	return installBackupTargets(homeDir, workspaceDir, scope, selection, resolved, false)
}

// TestComponentPathsAntigravityUsesSharedConfigRoot pins agy 1.4's shared
// ~/.gemini/config root for backup and verification paths, and proves the
// Gemini CLI and Claude Code paths that share these helpers are unchanged.
func TestComponentPathsAntigravityUsesSharedConfigRoot(t *testing.T) {
	home := t.TempDir()
	adapters := resolveAdapters([]model.AgentID{model.AgentAntigravity, model.AgentGeminiCLI, model.AgentClaudeCode})
	selection := model.Selection{Skills: []model.SkillID{model.SkillGoTesting}}

	context7 := componentPathsWithWorkspaceScoped(home, "", ScopeGlobal, selection, adapters, model.ComponentContext7)
	skills := componentPathsWithWorkspaceScoped(home, "", ScopeGlobal, selection, adapters, model.ComponentSkills)

	for _, tc := range []struct {
		paths []string
		want  string
	}{
		{context7, filepath.Join(home, ".gemini", "config", "mcp_config.json")},
		{context7, filepath.Join(home, ".gemini", "settings.json")},
		{skills, filepath.Join(home, ".gemini", "config", "skills", "go-testing", "SKILL.md")},
		{skills, filepath.Join(home, ".gemini", "skills", "go-testing", "SKILL.md")},
		{skills, filepath.Join(home, ".claude", "skills", "go-testing", "SKILL.md")},
	} {
		if !containsPath(tc.paths, tc.want) {
			t.Errorf("component paths missing %q\npaths=%v", tc.want, tc.paths)
		}
	}
	for _, unwanted := range []string{
		filepath.Join(home, ".gemini", "antigravity-cli", "mcp_config.json"),
		filepath.Join(home, ".gemini", "antigravity-cli", "skills", "go-testing", "SKILL.md"),
	} {
		if containsPath(context7, unwanted) || containsPath(skills, unwanted) {
			t.Errorf("component paths must not target the variant directory %q", unwanted)
		}
	}
}
