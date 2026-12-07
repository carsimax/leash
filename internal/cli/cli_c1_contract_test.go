package cli

import (
	"bytes"
	"context"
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
	"github.com/gentleman-programming/gentle-ai/v5/internal/planner"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
	"github.com/gentleman-programming/gentle-ai/v5/internal/verify"
)

const contractC1InstallHelp = `USAGE
  lsh install [flags]

FLAGS
  --agent, --agents <list>           Agents to install
  --component, --components <list>   Components to install
  --skill, --skills <list>           Skills to install (requires skills in the resolved plan)
  --scope global|workspace           Install scope (env: LSH_INSTALL_SCOPE)
  --channel stable|beta|nightly      Release channel; nightly is an alias for beta (env: LSH_CHANNEL)
  --force-community-tools            Reinstall the selected community tools at @latest and re-run their reconcile
                                     even when the installed CLI is already current and reconciled; nothing is uninstalled first
  --claude-orchestrator-modules      Global Claude only: redundant, lsh guidance already installs as ~/.claude/rules/lsh-*.md (always
                                     loaded) plus ~/.claude/skills/lsh-*/ (on demand); CLAUDE.md is left to you (see docs/rollback.md)
  --dry-run                          Preview plan without executing
  --help, -h                         Show this help

ISOLATED INSTALLS (absolute paths; all unset by default)
  LSH_HOME=<dir>               lsh state and backups instead of ~/.lsh
  LSH_ENGRAM_BIN=<file>        Use this Engram executable: no download, go install or PATH change,
                                     and dependency detection runs no git, curl, node, npm or go command

ORPHAN MODIFIERS
  Rerun lsh install with the required consumer added to your existing
  component list, or remove the modifier. Components are not added automatically.
`

const contractC1GlobalWarning = "WARNING: installing with --scope=global (default). Agent config files (system prompts, skills/, agents/, etc.)\n" +
	"will be written to each selected agent's global config directory and will affect ALL workspaces for those agents on this machine.\n" +
	"To install only into the current workspace, rerun with --scope=workspace.\n\n"

// contractC1Env is a hermetic install environment: HOME is a fresh
// directory, no tool resolves on PATH or in the Homebrew directories, every
// command is recorded instead of run, and the Engram probes are stubbed.
type contractC1Env struct {
	home     string
	commands []string
}

func contractC1Setup(t *testing.T) *contractC1Env {
	t.Helper()
	env := &contractC1Env{home: t.TempDir()}
	t.Setenv("HOME", env.home)
	t.Setenv("LSH_INSTALL_SCOPE", "")
	t.Setenv("LSH_CHANNEL", "")
	t.Setenv("LSH_ENGRAM_BIN", "")
	// The go-install bin directory is on PATH, so no PATH note is appended.
	gobin := t.TempDir()
	t.Setenv("GOBIN", gobin)
	t.Setenv("PATH", gobin)
	look, stat, run, version, probe, download, addPath := cmdLookPath, osStat, runCommand, verifyEngramVersionCommand, probeEngramProtocolFlagCommand, engramDownloadFn, addUserPath
	t.Cleanup(func() {
		cmdLookPath, osStat, runCommand, verifyEngramVersionCommand, probeEngramProtocolFlagCommand, engramDownloadFn, addUserPath = look, stat, run, version, probe, download, addPath
	})
	cmdLookPath = func(string) (string, error) { return "", exec.ErrNotFound }
	osStat = func(string) (os.FileInfo, error) { return nil, os.ErrNotExist }
	runCommand = func(name string, args ...string) error {
		env.commands = append(env.commands, strings.Join(append([]string{name}, args...), " "))
		return nil
	}
	verifyEngramVersionCommand = func(string) (string, error) { return "engram 1.15.0", nil }
	probeEngramProtocolFlagCommand = func(context.Context, string) (string, error) { return "usage: engram setup --protocol <mode>", nil }
	engramDownloadFn = func(system.PlatformProfile) (string, error) {
		return "", errors.New("contract download refused")
	}
	addUserPath = func(string) error { return errors.New("contract PATH refused") }
	return env
}

// callerEngram supplies an executable Engram through LSH_ENGRAM_BIN, which
// the install uses as is: no download and no PATH change.
func (env *contractC1Env) callerEngram(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "engram")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LSH_ENGRAM_BIN", bin)
	return bin
}

func contractC1Detection() system.DetectionResult {
	return system.DetectionResult{Dependencies: system.DependencyReport{AllPresent: true}}
}

// contractC1Stderr runs fn with os.Stderr redirected to a file and returns
// what was written.
func contractC1Stderr(t *testing.T, fn func()) string {
	t.Helper()
	file, err := os.Create(filepath.Join(t.TempDir(), "stderr"))
	if err != nil {
		t.Fatal(err)
	}
	previous := os.Stderr
	os.Stderr = file
	defer func() { os.Stderr = previous }()
	fn()
	_ = file.Close()
	data, err := os.ReadFile(file.Name())
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func contractC1Tree(t *testing.T, root string) map[string]string {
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

func contractC1Install(t *testing.T, args []string, detection system.DetectionResult) (InstallResult, error, string) {
	t.Helper()
	var result InstallResult
	var err error
	stderr := contractC1Stderr(t, func() {
		var prepared PreparedInstall
		prepared, err = PrepareInstall(args, detection)
		if err != nil {
			return
		}
		result, err = RunPreparedInstall(prepared, detection)
	})
	return result, err, stderr
}

func contractC1Backups(t *testing.T, home string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(home, ".lsh", "backups"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func TestContractC1InstallHelpText(t *testing.T) {
	var out bytes.Buffer
	PrintInstallHelp(&out)
	if out.String() != contractC1InstallHelp {
		t.Fatalf("install help =\n%q\nwant\n%q", out.String(), contractC1InstallHelp)
	}
	if installChannelHelp != "lsh channel: stable (default), beta, or nightly (alias for beta) — env: LSH_CHANNEL" {
		t.Fatalf("channel flag usage = %q", installChannelHelp)
	}
}

func TestContractC1ParseInstallFlags(t *testing.T) {
	flags, err := ParseInstallFlags([]string{"--agents", " claude-code, ,", "--agent", "x", "--components=engram,skills", "--component", "persona", "--skill", "a,b", "--skills", "c", "--scope", "workspace", "--channel", "beta", "--force-community-tools", "--claude-orchestrator-modules", "--dry-run"})
	if err != nil {
		t.Fatal(err)
	}
	want := InstallFlags{
		Agents:                    []string{"claude-code", "x"},
		Components:                []string{"engram", "skills", "persona"},
		Skills:                    []string{"a", "b", "c"},
		Scope:                     "workspace",
		Channel:                   "beta",
		DryRun:                    true,
		ForceCommunityTools:       true,
		ClaudeOrchestratorModules: true,
	}
	if !reflect.DeepEqual(flags, want) {
		t.Fatalf("flags = %#v\nwant %#v", flags, want)
	}
	if empty, err := ParseInstallFlags(nil); err != nil || !reflect.DeepEqual(empty, InstallFlags{}) {
		t.Fatalf("no flags = %#v, %v", empty, err)
	}
	for args, wantErr := range map[string]string{
		"claude-code":     `unexpected install argument "claude-code"`,
		"--bogus":         "flag provided but not defined: -bogus",
		"-h":              "flag: help requested",
		"--dry-run=maybe": `invalid boolean value "maybe" for -dry-run: parse error`,
	} {
		flags, err := ParseInstallFlags([]string{args})
		if err == nil || err.Error() != wantErr || !reflect.DeepEqual(flags, InstallFlags{}) {
			t.Errorf("ParseInstallFlags(%q) = %#v, %v; want %s", args, flags, err, wantErr)
		}
	}
}

func TestContractC1ResolveInstallChannel(t *testing.T) {
	t.Setenv("LSH_CHANNEL", "")
	cases := []struct {
		flag, env string
		want      InstallChannel
		wantErr   string
	}{
		{"", "", ChannelStable, ""},
		{" Stable ", "", ChannelStable, ""},
		{"BETA", "", ChannelBeta, ""},
		{"nightly", "", ChannelBeta, ""},
		{"", " Nightly ", ChannelBeta, ""},
		{"stable", "beta", ChannelStable, ""},
		{"", "edge", "", `unsupported channel "edge" (use stable, beta, or nightly)`},
		{" Edge ", "", "", `unsupported channel "Edge" (use stable, beta, or nightly)`},
	}
	for _, tc := range cases {
		t.Setenv("LSH_CHANNEL", tc.env)
		got, err := ResolveInstallChannel(tc.flag)
		if got != tc.want || (tc.wantErr == "") != (err == nil) || err != nil && err.Error() != tc.wantErr {
			t.Errorf("ResolveInstallChannel(%q) with env %q = %q, %v", tc.flag, tc.env, got, err)
		}
	}
	if !ChannelBeta.IsBeta() || ChannelStable.IsBeta() || InstallChannel("nightly").IsBeta() {
		t.Fatal("IsBeta is true only for the beta channel value")
	}
	if channelEnvVar != "LSH_CHANNEL" {
		t.Fatalf("channel env var = %q", channelEnvVar)
	}
}

func TestContractC1PrepareInstallRefusals(t *testing.T) {
	env := contractC1Setup(t)
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"--component", "engram", "--skill", "go-testing"}, "--skill/--skills requires component skills in the resolved install plan; rerun lsh install with --component skills added to your existing component list, or remove --skill/--skills"},
		{[]string{"--component", "context7"}, `unsupported component "context7"`},
		{[]string{"--agent", "opencode"}, `unsupported agent "opencode" (valid: claude-code)`},
		{[]string{"--scope", "workspace", "--claude-orchestrator-modules"}, `--claude-orchestrator-modules requires --scope global, got "workspace"; rerun lsh install --agent claude-code --scope global --claude-orchestrator-modules`},
		{[]string{"extra"}, `unexpected install argument "extra"`},
	}
	for _, tc := range cases {
		_, err := PrepareInstall(tc.args, contractC1Detection())
		if err == nil || err.Error() != tc.want {
			t.Errorf("PrepareInstall(%q) error = %v, want %s", tc.args, err, tc.want)
		}
	}
	if tree := contractC1Tree(t, env.home); len(tree) != 0 {
		t.Fatalf("refused installs wrote files: %v", tree)
	}
}

func TestContractC1DryRunReport(t *testing.T) {
	env := contractC1Setup(t)
	result, err, stderr := contractC1Install(t, []string{"--dry-run"}, contractC1Detection())
	if err != nil {
		t.Fatal(err)
	}
	want := "AI Gentle Stack dry-run\n=====================\nAgents: claude-code\nUnsupported agents: none\nPersona: neutral\nPreset: full-gentleman\n" +
		"Components order: persona,engram,permissions,skills\nAuto-added dependencies: none\n" +
		"Platform decision: os=darwin distro=n/a package-manager=n/a status=supported\nPrepare steps: 2\nApply steps: 5"
	if got := RenderDryRun(result); got != want || !result.DryRun || stderr != "" {
		t.Fatalf("dry-run report =\n%s\nwant\n%s\nstderr %q", got, want, stderr)
	}
	ids := append(contractC1StepIDs(result.Plan.Prepare), contractC1StepIDs(result.Plan.Apply)...)
	wantIDs := []string{"prepare:system-check", "prepare:check-dependencies", "agent:claude-code", "component:persona", "component:engram", "component:permissions", "component:skills"}
	if !reflect.DeepEqual(ids, wantIDs) {
		t.Fatalf("dry-run plan = %q", ids)
	}
	if len(env.commands) != 0 {
		t.Fatalf("dry-run ran commands: %q", env.commands)
	}
	if tree := contractC1Tree(t, env.home); len(tree) != 0 {
		t.Fatalf("dry-run wrote files: %v", tree)
	}

	body := `{"installed_agents":["claude-code"],"selection_configured":true,"components":["gga","context7"]}`
	if err := os.MkdirAll(filepath.Join(env.home, ".lsh"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(state.Path(env.home), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err, _ = contractC1Install(t, []string{"--dry-run"}, contractC1Detection())
	if err != nil {
		t.Fatal(err)
	}
	want = strings.Replace(want, "Apply steps: 5", "Apply steps: 7", 1) +
		"\nRetired cleanup: gga (removes the files leash managed for it, once; step cleanup:retired:gga)" +
		"\nRetired cleanup: context7 (removes the MCP entry leash installed in ~/.claude.json, once; step cleanup:retired:context7)"
	if got := RenderDryRun(result); got != want {
		t.Fatalf("dry-run report with retired state =\n%s\nwant\n%s", got, want)
	}
	if tree := contractC1Tree(t, env.home); !reflect.DeepEqual(tree, map[string]string{".lsh/state.json": body}) {
		t.Fatalf("dry-run wrote files: %v", tree)
	}
}

func contractC1StepIDs(steps []pipeline.Step) []string {
	ids := make([]string, 0, len(steps))
	for _, step := range steps {
		ids = append(ids, step.ID())
	}
	return ids
}

func TestContractC1RenderDryRunFormatting(t *testing.T) {
	empty := RenderDryRun(InstallResult{})
	want := "AI Gentle Stack dry-run\n=====================\nAgents: none\nUnsupported agents: none\nPersona: \nPreset: \nComponents order: none\nAuto-added dependencies: none\nPlatform decision: os=unknown distro=n/a package-manager=n/a status=unsupported\nPrepare steps: 0\nApply steps: 0"
	if empty != want {
		t.Fatalf("empty dry-run =\n%q\nwant\n%q", empty, want)
	}
	deps := system.DependencyReport{Dependencies: []system.Dependency{{Name: "git", Installed: true, Required: true, Version: "2.0"}}}
	result := InstallResult{
		Resolved:     planner.ResolvedPlan{Agents: []model.AgentID{"a", "b"}, UnsupportedAgents: []model.AgentID{"c"}, OrderedComponents: []model.ComponentID{"x", "y"}, AddedDependencies: []model.ComponentID{"y"}, PlatformDecision: planner.PlatformDecision{OS: "linux"}},
		Review:       planner.ReviewPayload{PlatformDecision: planner.PlatformDecision{OS: "darwin", Supported: true}},
		Dependencies: deps,
	}
	got := RenderDryRun(result)
	want = "AI Gentle Stack dry-run\n=====================\nAgents: a,b\nUnsupported agents: c\nPersona: \nPreset: \nComponents order: x,y\nAuto-added dependencies: y\nPlatform decision: os=darwin distro=n/a package-manager=n/a status=supported\nPrepare steps: 0\nApply steps: 0\n\n" + system.RenderDependencyReport(deps)
	if got != want {
		t.Fatalf("dry-run =\n%q\nwant\n%q", got, want)
	}
}

func TestContractC1InstallSucceedsAndPersistsState(t *testing.T) {
	env := contractC1Setup(t)
	bin := env.callerEngram(t)
	result, err, stderr := contractC1Install(t, nil, contractC1Detection())
	if err != nil {
		t.Fatal(err)
	}
	if stderr != contractC1GlobalWarning {
		t.Fatalf("stderr =\n%q\nwant\n%q", stderr, contractC1GlobalWarning)
	}
	if !result.Verify.Ready || result.Verify.FinalNote != "You're ready. Run `claude` and start building." || result.DryRun {
		t.Fatalf("verify = %#v", result.Verify)
	}
	if result.Execution.Err != nil {
		t.Fatal(result.Execution.Err)
	}
	if !reflect.DeepEqual(env.commands, []string{bin + " setup claude-code --protocol=slim"}) {
		t.Fatalf("commands = %q", env.commands)
	}
	if got := RenderInstallManualActions(result); got != "" {
		t.Fatalf("manual actions = %q", got)
	}
	applyIDs := contractC1StepIDs(result.Plan.Apply)
	wantApply := []string{"apply:rollback-restore", "agent:claude-code", "component:persona", "component:engram", "component:permissions", "component:skills", "agent:native-review:claude-code", "agent-guidance:claude-code", "community-tool:codegraph", "component:compatibility-skills-refresh"}
	if !reflect.DeepEqual(applyIDs, wantApply) || len(result.Plan.Prepare) != 2 || result.Plan.Prepare[0].ID() != "prepare:check-dependencies" || result.Plan.Prepare[1].ID() != "prepare:backup-snapshot" {
		t.Fatalf("install plan apply = %q", applyIDs)
	}
	for _, rel := range []string{".claude/rules/lsh-engram.md", ".claude/rules/lsh-commits.md", ".claude/rules/lsh-orchestrator.md", ".claude/settings.json", ".claude.json", ".claude/agents/lsh-work.md", ".claude/skills/go-testing/SKILL.md"} {
		if _, err := os.Stat(filepath.Join(env.home, rel)); err != nil {
			t.Errorf("managed file %s: %v", rel, err)
		}
	}
	data, err := os.ReadFile(state.Path(env.home))
	if err != nil {
		t.Fatal(err)
	}
	var persisted map[string]any
	if err := json.Unmarshal(data, &persisted); err != nil {
		t.Fatal(err)
	}
	digest, _ := persisted["managed_asset_digest"].(string)
	delete(persisted, "managed_asset_digest")
	wantState := map[string]any{
		"installed_agents":           []any{"claude-code"},
		"selection_configured":       true,
		"components":                 []any{"engram", "skills", "permissions", "persona"},
		"preset":                     "full-gentleman",
		"community_tools":            []any{"codegraph"},
		"community_tools_configured": true,
		"persona":                    "neutral",
	}
	// installed_binary_version is absent: a full install does not carry it
	// into the persisted state (pinned as-is).
	if !strings.HasPrefix(digest, "sha256:") || !reflect.DeepEqual(persisted, wantState) {
		t.Fatalf("state = %v (digest %q)", persisted, digest)
	}
	if backups := contractC1Backups(t, env.home); len(backups) != 1 {
		t.Fatalf("backups = %v", backups)
	}
}

func TestContractC1InstallMergesExistingState(t *testing.T) {
	env := contractC1Setup(t)
	env.callerEngram(t)
	if err := os.MkdirAll(filepath.Join(env.home, ".lsh"), 0o755); err != nil {
		t.Fatal(err)
	}
	existing := `{"installed_agents":["claude-code"],"installed_binary_version":"0.9.0","selection_configured":true,"components":["skills"],"orchestrator_mode":"full-delegation"}`
	if err := os.WriteFile(state.Path(env.home), []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err, _ := contractC1Install(t, nil, contractC1Detection()); err != nil {
		t.Fatal(err)
	}
	full, err := state.Read(env.home)
	if err != nil {
		t.Fatal(err)
	}
	if full.InstalledBinaryVersion != "0.9.0" || full.OrchestratorMode != "full-delegation" || !reflect.DeepEqual(full.Components, []model.ComponentID{"engram", "skills", "permissions", "persona"}) {
		t.Fatalf("full install state = %#v", full)
	}

	if err := os.WriteFile(state.Path(env.home), []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err, _ := contractC1Install(t, []string{"--agent", "claude-code"}, contractC1Detection()); err != nil {
		t.Fatal(err)
	}
	explicit, err := state.Read(env.home)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(explicit.Components, []model.ComponentID{"skills"}) || !reflect.DeepEqual(explicit.InstalledAgents, []string{"claude-code"}) || explicit.Persona != "neutral" || !strings.HasPrefix(explicit.ManagedAssetDigest, "sha256:") {
		t.Fatalf("explicit-agent install state = %#v", explicit)
	}
}

func TestContractC1InstallFailureRestoresFiles(t *testing.T) {
	env := contractC1Setup(t)
	settings := filepath.Join(env.home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settings), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings, []byte("{\"user\":1}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err, stderr := contractC1Install(t, nil, contractC1Detection())
	if err == nil || err.Error() != "execute install pipeline: download engram binary: contract download refused" {
		t.Fatalf("error = %v", err)
	}
	if stderr != contractC1GlobalWarning || result.Execution.Err == nil {
		t.Fatalf("stderr = %q, execution = %#v", stderr, result.Execution.Err)
	}
	tree := contractC1Tree(t, env.home)
	backups := contractC1Backups(t, env.home)
	if len(backups) != 1 {
		t.Fatalf("backups = %v", backups)
	}
	for path := range tree {
		if path == ".claude/settings.json" || strings.HasPrefix(path, ".lsh/backups/"+backups[0]+"/") {
			continue
		}
		t.Errorf("a failed install left %s behind", path)
	}
	if tree[".claude/settings.json"] != "{\"user\":1}\n" {
		t.Fatalf("settings after failed install = %q", tree[".claude/settings.json"])
	}
}

func TestContractC1InstallRefusesCorruptState(t *testing.T) {
	env := contractC1Setup(t)
	if err := os.MkdirAll(filepath.Join(env.home, ".lsh"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(state.Path(env.home), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{nil, {"--dry-run"}} {
		_, err, stderr := contractC1Install(t, args, contractC1Detection())
		if err == nil || err.Error() != "persist install state preflight: unexpected end of JSON input" || stderr != "" {
			t.Fatalf("%q: error = %v, stderr %q", args, err, stderr)
		}
	}
	if tree := contractC1Tree(t, env.home); !reflect.DeepEqual(tree, map[string]string{".lsh/state.json": "{"}) {
		t.Fatalf("files after refusal = %v", tree)
	}
}

func TestContractC1BetaChannelWithoutGoStopsBeforeBackup(t *testing.T) {
	env := contractC1Setup(t)
	_, err, stderr := contractC1Install(t, []string{"--channel", "nightly"}, contractC1Detection())
	want := "execute install pipeline: beta Engram requires Go; stopped before backup or component apply. Run `" + system.InstallHintForDep("go", system.PlatformProfile{OS: "darwin", Supported: true}) + "`, restart the terminal, then rerun your original `lsh install` command"
	if err == nil || err.Error() != want || stderr != contractC1GlobalWarning {
		t.Fatalf("error = %v\nwant %s\nstderr %q", err, want, stderr)
	}
	if backups := contractC1Backups(t, env.home); len(backups) != 0 {
		t.Fatalf("snapshots taken before the dependency check: %v", backups)
	}
	if tree := contractC1Tree(t, env.home); len(tree) != 0 || len(env.commands) != 0 {
		t.Fatalf("files %v, commands %q", tree, env.commands)
	}
}

func TestContractC1CallerEngramMustRun(t *testing.T) {
	env := contractC1Setup(t)
	bin := env.callerEngram(t)
	verifyEngramVersionCommand = func(string) (string, error) { return "", errors.New("exec format error") }
	_, err, stderr := contractC1Install(t, nil, contractC1Detection())
	if err == nil || err.Error() != "LSH_ENGRAM_BIN="+bin+" does not run: exec format error" || stderr != "" {
		t.Fatalf("error = %v, stderr %q", err, stderr)
	}
	if tree := contractC1Tree(t, env.home); len(tree) != 0 {
		t.Fatalf("files written before the caller binary was proven: %v", tree)
	}
}

func TestContractC1MissingDependencyWarning(t *testing.T) {
	env := contractC1Setup(t)
	env.callerEngram(t)
	detection := system.DetectionResult{Dependencies: system.DependencyReport{MissingRequired: []string{"git", "curl"}}}
	_, err, stderr := contractC1Install(t, nil, detection)
	if err != nil {
		t.Fatal(err)
	}
	want := contractC1GlobalWarning + "WARNING: missing dependencies: git, curl\n\n" + system.FormatMissingDepsMessage(detection.Dependencies) + "\n"
	if stderr != want {
		t.Fatalf("stderr =\n%q\nwant\n%q", stderr, want)
	}
}

func TestContractC1TUIInstallLeavesStateToCaller(t *testing.T) {
	env := contractC1Setup(t)
	env.callerEngram(t)
	prepared, err := PrepareInstall(nil, contractC1Detection())
	if err != nil {
		t.Fatal(err)
	}
	var events int
	result, orchestrator := ExecuteTUIInstall(env.home, prepared.input.Selection, prepared.resolved, ResolveInstallProfile(contractC1Detection()), func(pipeline.ProgressEvent) { events++ })
	if result.Err != nil || orchestrator == nil || events == 0 {
		t.Fatalf("TUI install err = %v, orchestrator %v, events %d", result.Err, orchestrator != nil, events)
	}
	orchestrator.Finish()
	if _, err := os.Stat(state.Path(env.home)); !os.IsNotExist(err) {
		t.Fatalf("TUI install wrote the state file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(env.home, ".claude", "rules", "lsh-engram.md")); err != nil {
		t.Fatal(err)
	}
}

func TestContractC1SmallHelpers(t *testing.T) {
	if got := RenderInstallManualActions(InstallResult{}); got != "" {
		t.Fatalf("empty = %q", got)
	}
	got := RenderInstallManualActions(InstallResult{Warnings: []string{"w1", "w2"}, ManualActions: []string{"a1", "a2"}})
	if got != "\nWarnings:\n- w1\n- w2\n\nManual actions required:\n- a1\n- a2\n" {
		t.Fatalf("rendered = %q", got)
	}
	if got := RenderInstallManualActions(InstallResult{ManualActions: []string{"a"}}); got != "\nManual actions required:\n- a\n" {
		t.Fatalf("actions only = %q", got)
	}
	if profile := ResolveInstallProfile(system.DetectionResult{}); profile != (system.PlatformProfile{OS: "darwin", Supported: true}) {
		t.Fatalf("default profile = %#v", profile)
	}
	custom := system.PlatformProfile{OS: "linux"}
	if profile := ResolveInstallProfile(system.DetectionResult{System: system.SystemInfo{Profile: custom}}); profile != custom {
		t.Fatalf("detected profile = %#v", profile)
	}
	original := streamCommandOutput
	restore := SetCommandOutputStreaming(!original)
	if streamCommandOutput == original {
		t.Fatal("streaming not toggled")
	}
	restore()
	if streamCommandOutput != original {
		t.Fatal("streaming not restored")
	}
	if AppVersion == "" {
		t.Fatal("AppVersion is empty")
	}
	failed := verify.Report{FinalNote: verify.VerificationIssuesMessage}
	if note := withPostInstallNotes(failed, planner.ResolvedPlan{Agents: []model.AgentID{model.AgentClaudeCode, "x"}}).FinalNote; note != "Installation completed with verification issues. Run `lsh install --agent claude-code,x` to retry the failed checks." {
		t.Fatalf("failed note = %q", note)
	}
	t.Setenv("GOBIN", "/contract/bin")
	t.Setenv("PATH", "/usr/bin")
	engramPlan := planner.ResolvedPlan{OrderedComponents: []model.ComponentID{model.ComponentEngram}}
	for shell, guidance := range map[string]string{
		"/bin/zsh":            `echo 'export PATH="/contract/bin:$PATH"' >> ~/.zshrc && source ~/.zshrc`,
		"/usr/local/bin/bash": `echo 'export PATH="/contract/bin:$PATH"' >> ~/.bashrc && source ~/.bashrc`,
		"/opt/fish":           "set -Ux fish_user_paths /contract/bin $fish_user_paths",
		"":                    "Add /contract/bin to your shell PATH and restart the terminal.",
	} {
		t.Setenv("SHELL", shell)
		note := withGoInstallPathNote(verify.Report{FinalNote: "X"}, engramPlan).FinalNote
		if want := "X\n\nThe engram binary was installed to /contract/bin via `go install`.\nAdd it to your PATH: " + guidance; note != want {
			t.Errorf("shell %q note = %q, want %q", shell, note, want)
		}
	}
	t.Setenv("PATH", "/usr/bin:/contract/bin")
	if note := withGoInstallPathNote(verify.Report{FinalNote: "X"}, engramPlan).FinalNote; note != "X" {
		t.Errorf("note with the bin dir on PATH = %q", note)
	}
	ready := verify.Report{Ready: true, FinalNote: verify.ReadyMessage}
	if note := withPostInstallNotes(ready, planner.ResolvedPlan{}).FinalNote; note != verify.ReadyMessage {
		t.Fatalf("ready note without claude = %q", note)
	}
}
