package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/backup"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/communitytool"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/planner"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
	"github.com/gentleman-programming/gentle-ai/v5/internal/statecoord"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

// missingBinaryLookPath reports every executable as absent from PATH.
func missingBinaryLookPath(name string) (string, error) {
	return "", exec.ErrNotFound
}

// macOSDetectionResult is a minimal supported darwin/arm64 host.
func macOSDetectionResult() system.DetectionResult {
	return system.DetectionResult{
		System: system.SystemInfo{
			OS:        "darwin",
			Arch:      "arm64",
			Shell:     "/bin/zsh",
			Supported: true,
			Profile:   system.PlatformProfile{OS: "darwin", Supported: true},
		},
	}
}

// commandRecorder is a runCommand stand-in that remembers each invocation as
// "<name> <args joined by spaces>". Its zero value is ready to use.
type commandRecorder struct {
	mu       sync.Mutex
	commands []string
}

func (r *commandRecorder) record(name string, args ...string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.commands = append(r.commands, fmt.Sprintf("%s %s", name, strings.Join(args, " ")))
	return nil
}

func (r *commandRecorder) get() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.commands...)
}

// presentBinaryLookPath reports every executable as installed under /usr/local/bin.
func presentBinaryLookPath(name string) (string, error) {
	return "/usr/local/bin/" + name, nil
}

func quietRunCommand(string, ...string) error { return nil }

// stubInstallSeams points the install seams at home and the given lookup and
// runner, restoring the previous values when the test ends.
func stubInstallSeams(t *testing.T, home string, lookPath func(string) (string, error), run func(string, ...string) error) {
	t.Helper()
	savedHome, savedRun, savedLook := osUserHomeDir, runCommand, cmdLookPath
	osUserHomeDir = func() (string, error) { return home, nil }
	runCommand = run
	cmdLookPath = lookPath
	t.Cleanup(func() {
		osUserHomeDir, runCommand, cmdLookPath = savedHome, savedRun, savedLook
	})
}

func writeTestFile(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}

func requireExists(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected %s to exist: %v", path, err)
	}
}

func readBytes(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return data
}

var permissionsInstallArgs = []string{"--agent", "claude-code", "--component", "permissions"}

var engramInstallArgs = []string{"--agent", "claude-code", "--component", "engram"}

func TestRunInstallAppliesFilesystemChanges(t *testing.T) {
	home := t.TempDir()
	stubInstallSeams(t, home, missingBinaryLookPath, quietRunCommand)

	result, err := RunInstall(permissionsInstallArgs, system.DetectionResult{})
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if !result.Verify.Ready {
		t.Fatalf("verification not ready: %+v", result.Verify)
	}
	requireExists(t, filepath.Join(home, ".claude", "settings.json"))
}

func TestRunInstallReturnsStatePersistenceFailure(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	stubInstallSeams(t, home, missingBinaryLookPath, quietRunCommand)

	if err := state.Write(home, state.InstallState{}); err != nil {
		t.Fatalf("seed state: %v", err)
	}
	statePath := state.Path(home)
	original := readBytes(t, statePath)

	settings := filepath.Join(home, ".claude", "settings.json")
	if _, err := os.Stat(settings); !os.IsNotExist(err) {
		t.Fatalf("settings.json must not exist before install, stat err = %v", err)
	}

	persisted := filepath.Join(home, ".lsh", "persisted-state.json")
	if err := os.Rename(statePath, persisted); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(persisted, statePath); err != nil {
		t.Skipf("state symlink unavailable: %v", err)
	}

	_, err := RunInstall(permissionsInstallArgs, system.DetectionResult{})
	if err == nil {
		t.Fatal("install succeeded although the state commit must fail")
	}
	if !strings.Contains(err.Error(), "persist install state") {
		t.Fatalf("error = %v, want a persist install state failure", err)
	}
	if _, statErr := os.Stat(settings); !os.IsNotExist(statErr) {
		t.Fatalf("settings.json was not rolled back, stat err = %v", statErr)
	}
	if got := readBytes(t, persisted); string(got) != string(original) {
		t.Fatalf("previous state changed:\n got %q\nwant %q", got, original)
	}
}

// assertComponentFailureRollsBack installs engram with a failing download and
// requires the pre-existing settings file to come back byte for byte.
func assertComponentFailureRollsBack(t *testing.T, original string, detection system.DetectionResult) {
	t.Helper()
	home := t.TempDir()
	settings := filepath.Join(home, ".claude", "settings.json")
	writeTestFile(t, settings, original)

	useMissingStandardExecutablePaths(t)
	stubInstallSeams(t, home, missingBinaryLookPath, quietRunCommand)

	_, err := RunInstall(engramInstallArgs, detection)
	if err == nil {
		t.Fatal("install succeeded although the engram download fails")
	}
	if !strings.Contains(err.Error(), "execute install pipeline") {
		t.Fatalf("error = %v, want execute install pipeline", err)
	}
	if got := string(readBytes(t, settings)); got != original {
		t.Fatalf("settings.json not restored:\n got %q\nwant %q", got, original)
	}
}

func TestRunInstallRollsBackOnComponentFailure(t *testing.T) {
	assertComponentFailureRollsBack(t, "{\n  \"existing\": true\n}\n", system.DetectionResult{})
}

func TestRunInstallWorkspaceScopeRollback_SurfacesRealError(t *testing.T) {
	useMissingStandardExecutablePaths(t)
	home := t.TempDir()
	workspace := t.TempDir()
	stubInstallSeams(t, home, missingBinaryLookPath, quietRunCommand)
	t.Chdir(workspace)

	savedDownload := engramDownloadFn
	engramDownloadFn = func(system.PlatformProfile) (string, error) { return "", os.ErrPermission }
	t.Cleanup(func() { engramDownloadFn = savedDownload })

	_, err := RunInstall([]string{"--scope", "workspace", "--agent", "claude-code", "--component", "engram"}, macOSDetectionResult())
	if err == nil {
		t.Fatal("install succeeded although the engram download fails")
	}
	if strings.Contains(err.Error(), "user home directory") {
		t.Fatalf("rollback refused workspace backups instead of reporting the real failure: %v", err)
	}
	if !strings.Contains(err.Error(), "permission") {
		t.Fatalf("error = %v, want the permission failure", err)
	}
}

func runMacOSDryRun(t *testing.T) InstallResult {
	t.Helper()
	result, err := RunInstall([]string{"--dry-run"}, macOSDetectionResult())
	if err != nil {
		t.Fatalf("dry run: %v", err)
	}
	return result
}

func TestRunInstallMacOSDryRunSkipsVerification(t *testing.T) {
	result := runMacOSDryRun(t)
	if !result.DryRun {
		t.Fatal("DryRun = false")
	}
	if result.Verify.Passed != 0 || result.Verify.Failed != 0 {
		t.Fatalf("dry run verified: passed=%d failed=%d", result.Verify.Passed, result.Verify.Failed)
	}
}

func TestRunInstallMacOSDryRunPlatformDecisionRendersCorrectly(t *testing.T) {
	result := runMacOSDryRun(t)
	rendered := RenderDryRun(result)
	want := "os=darwin distro=n/a package-manager=n/a status=supported"
	if !strings.Contains(rendered, want) {
		t.Fatalf("dry-run output lacks %q:\n%s", want, rendered)
	}
}

func TestRunInstallMacOSDryRunPlatformDecision(t *testing.T) {
	result := runMacOSDryRun(t)
	decision := result.Resolved.PlatformDecision
	if decision.OS != "darwin" || !decision.Supported {
		t.Fatalf("platform decision = %+v, want supported darwin", decision)
	}
}

func TestRunInstallMacOSVerificationReportsReadyOnSuccess(t *testing.T) {
	home := t.TempDir()
	stubInstallSeams(t, home, missingBinaryLookPath, quietRunCommand)

	result, err := RunInstall(permissionsInstallArgs, macOSDetectionResult())
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if !result.Verify.Ready || result.Verify.Failed != 0 {
		t.Fatalf("verification = %+v, want ready with no failures", result.Verify)
	}
}

func TestRunInstallMacOSRollbackStillWorks(t *testing.T) {
	assertComponentFailureRollsBack(t, "{\n  \"macos-original\": true\n}\n", macOSDetectionResult())
}

func runReadyInstall(t *testing.T, args []string, detection system.DetectionResult) InstallResult {
	t.Helper()
	result, err := RunInstall(args, detection)
	if err != nil {
		t.Fatalf("install %v: %v", args, err)
	}
	if !result.Verify.Ready {
		t.Fatalf("install %v not ready: %+v", args, result.Verify)
	}
	return result
}

func TestRunInstallEngramSkipsInstallWhenAlreadyOnPath(t *testing.T) {
	recorder := &commandRecorder{}
	stubInstallSeams(t, t.TempDir(), presentBinaryLookPath, recorder.record)

	runReadyInstall(t, engramInstallArgs, macOSDetectionResult())
	for _, command := range recorder.get() {
		if strings.Contains(command, "go install") && strings.Contains(command, "engram") {
			t.Fatalf("engram already on PATH but install ran %q", command)
		}
	}
}

// stubFailingEngramSetup makes `engram setup claude-code` fail and returns a
// flag that reports whether that command ran.
func stubFailingEngramSetup(t *testing.T, home string) *bool {
	t.Helper()
	const engramPath = "/usr/local/bin/engram"
	attempted := new(bool)
	stubInstallSeams(t, home, presentBinaryLookPath, func(name string, args ...string) error {
		if name == engramPath && len(args) == 2 && args[0] == "setup" && args[1] == "claude-code" {
			*attempted = true
			return errors.New("setup failed")
		}
		return nil
	})

	savedVerify, savedProbe := verifyEngramVersionCommand, probeEngramProtocolFlagCommand
	verifyEngramVersionCommand = func(command string) (string, error) {
		if command != engramPath {
			t.Fatalf("verify command = %q, want %q", command, engramPath)
		}
		return "engram 1.20.0", nil
	}
	probeEngramProtocolFlagCommand = func(_ context.Context, command string) (string, error) {
		if command != engramPath {
			t.Fatalf("probe command = %q, want %q", command, engramPath)
		}
		return "Usage: engram setup <slug>", nil
	}
	t.Cleanup(func() {
		verifyEngramVersionCommand, probeEngramProtocolFlagCommand = savedVerify, savedProbe
	})
	return attempted
}

func TestRunInstallEngramFallsBackToInjectWhenSetupFails(t *testing.T) {
	home := t.TempDir()
	attempted := stubFailingEngramSetup(t, home)

	result, err := RunInstall(engramInstallArgs, macOSDetectionResult())
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if !*attempted {
		t.Fatal("did not execute the controlled setup failure path")
	}
	if !result.Verify.Ready {
		t.Fatalf("verification not ready: %+v", result.Verify)
	}
	requireExists(t, filepath.Join(home, ".claude", "settings.json"))
}

func TestRunInstallEngramSetupStrictFailsWhenSetupFails(t *testing.T) {
	home := t.TempDir()
	attempted := stubFailingEngramSetup(t, home)
	t.Setenv("LSH_ENGRAM_SETUP_STRICT", "1")
	savedBackupHome := backup.UserHomeDirFn
	backup.UserHomeDirFn = func() (string, error) { return home, nil }
	t.Cleanup(func() { backup.UserHomeDirFn = savedBackupHome })

	_, err := RunInstall(engramInstallArgs, macOSDetectionResult())
	if !*attempted {
		t.Fatal("did not execute the controlled setup failure path")
	}
	if err == nil {
		t.Fatal("strict mode accepted a failing engram setup")
	}
	if !strings.Contains(err.Error(), `engram setup for "claude-code"`) {
		t.Fatalf("error = %v, want the engram setup failure", err)
	}
}

func TestRunInstallEngramDefaultModeAttemptsClaudeSetup(t *testing.T) {
	recorder := &commandRecorder{}
	stubInstallSeams(t, t.TempDir(), presentBinaryLookPath, recorder.record)

	runReadyInstall(t, engramInstallArgs, macOSDetectionResult())
	commands := recorder.get()
	for _, command := range commands {
		if strings.Contains(command, "engram setup claude-code") {
			return
		}
	}
	t.Fatalf("no engram setup claude-code command among %q", commands)
}

// assertNoGoToolchainInstall checks the recorded commands for any attempt to
// install Go or to build engram with it.
func assertNoGoToolchainInstall(t *testing.T, commands []string, forbidden ...string) {
	t.Helper()
	for _, command := range commands {
		for _, word := range forbidden {
			if strings.Contains(command, word) {
				t.Fatalf("install ran %q", command)
			}
		}
	}
}

func useFakeEngramDownload(t *testing.T) {
	t.Helper()
	saved := engramDownloadFn
	engramDownloadFn = func(system.PlatformProfile) (string, error) { return "/tmp/fake-engram", nil }
	t.Cleanup(func() { engramDownloadFn = saved })
}

func TestRunInstallEngramUsesDirectDownloadNoGoRequired(t *testing.T) {
	recorder := &commandRecorder{}
	stubInstallSeams(t, t.TempDir(), func(string) (string, error) { return "", exec.ErrNotFound }, recorder.record)
	useFakeEngramDownload(t)

	runReadyInstall(t, engramInstallArgs, macOSDetectionResult())
	commands := recorder.get()
	assertNoGoToolchainInstall(t, commands, "apt-get install -y golang")
	for _, command := range commands {
		if strings.Contains(command, "go install") && strings.Contains(command, "engram") {
			t.Fatalf("engram built with go: %q", command)
		}
	}
}

func TestRunInstallEngramNeverInstallsGo(t *testing.T) {
	recorder := &commandRecorder{}
	stubInstallSeams(t, t.TempDir(), missingBinaryLookPath, recorder.record)
	useFakeEngramDownload(t)

	runReadyInstall(t, engramInstallArgs, macOSDetectionResult())
	assertNoGoToolchainInstall(t, recorder.get(), "apt-get install -y golang", "apt-get install -y go")
}

func TestRunInstallDryRunMatchesActualInstall(t *testing.T) {
	dry, err := RunInstall(append([]string{"--dry-run"}, permissionsInstallArgs...), system.DetectionResult{})
	if err != nil {
		t.Fatalf("dry run: %v", err)
	}
	if !dry.DryRun {
		t.Fatal("dry run result has DryRun = false")
	}

	home := t.TempDir()
	adapters := resolveAdapters(dry.Resolved.Agents)
	var expected []string
	for _, component := range dry.Resolved.OrderedComponents {
		expected = append(expected, componentPathsWithWorkspaceScoped(home, "", ScopeGlobal, dry.Selection, adapters, component)...)
	}
	if len(expected) == 0 {
		t.Fatal("dry-run resolved zero file paths")
	}

	stubInstallSeams(t, home, missingBinaryLookPath, quietRunCommand)
	runReadyInstall(t, permissionsInstallArgs, system.DetectionResult{})

	var missing []string
	for _, path := range expected {
		if _, err := os.Stat(path); err != nil {
			missing = append(missing, path)
		}
	}
	if len(missing) > 0 {
		t.Errorf("%d planned path(s) were not created by the install", len(missing))
		for _, path := range missing {
			t.Errorf("missing planned path: %s", path)
		}
	}
}

func TestRunInstallUpgradeIdempotency(t *testing.T) {
	home := t.TempDir()
	stubInstallSeams(t, home, presentBinaryLookPath, quietRunCommand)
	args := []string{"--agent", "claude-code", "--component", "skills", "--skills", "go-testing", "--component", "engram", "--component", "persona"}

	capture := func() (string, string) {
		guide := readOptionalFile(t, filepath.Join(home, ".claude", "CLAUDE.md")) + claudeGlobalGuidance(t, home)
		mcp := readBytes(t, filepath.Join(home, ".claude.json"))
		return guide, string(mcp)
	}

	runReadyInstall(t, args, system.DetectionResult{})
	guide1, mcp1 := capture()
	runReadyInstall(t, args, system.DetectionResult{})
	guide2, mcp2 := capture()

	if guide1 != guide2 {
		t.Errorf("second install changed the guidance")
	}
	if mcp1 != mcp2 {
		t.Errorf("second install changed .claude.json:\nfirst:  %s\nsecond: %s", mcp1, mcp2)
	}
	if n := strings.Count(guide2, "## Agent Teams Orchestrator"); n > 1 {
		t.Errorf("orchestrator section appears %d times", n)
	}
	if n := strings.Count(guide2, "<!-- lsh:engram-protocol -->"); n != 0 {
		t.Errorf("engram protocol marker appears %d times in guidance, want 0", n)
	}
	if n := strings.Count(mcp2, `"command"`); n != 1 {
		t.Errorf(`.claude.json has %d "command" keys, want 1`, n)
	}
}

var twoSkillsInstallArgs = []string{"--agent", "claude-code", "--component", "skills", "--skills", "go-testing,work-unit-commits"}

func TestRunInstallExplicitSkillsFlagPopulatesSelection(t *testing.T) {
	home := t.TempDir()
	stubInstallSeams(t, home, presentBinaryLookPath, quietRunCommand)
	runReadyInstall(t, twoSkillsInstallArgs, system.DetectionResult{})

	skills := filepath.Join(home, ".claude", "skills")
	requireExists(t, filepath.Join(skills, "go-testing", "SKILL.md"))
	requireExists(t, filepath.Join(skills, "work-unit-commits", "SKILL.md"))
	if _, err := os.Stat(filepath.Join(skills, "sdd-init", "SKILL.md")); !os.IsNotExist(err) {
		t.Fatalf("sdd-init installed without being asked, stat err = %v", err)
	}

	entries, err := os.ReadDir(skills)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, entry := range entries {
		if !entry.IsDir() || isClaudeOrchestratorSkill(entry.Name()) {
			continue
		}
		if _, err := os.Stat(filepath.Join(skills, entry.Name(), "SKILL.md")); err == nil {
			count++
		}
	}
	if count != 2 {
		t.Fatalf("installed %d ordinary skills, want 2", count)
	}
}

func TestRunInstallRepeatedOrdinarySkillsNoDuplicateSkillFiles(t *testing.T) {
	home := t.TempDir()
	stubInstallSeams(t, home, presentBinaryLookPath, quietRunCommand)
	for i := 1; i <= 2; i++ {
		result, err := RunInstall(twoSkillsInstallArgs, system.DetectionResult{})
		if err != nil || !result.Verify.Ready {
			t.Fatalf("install %d: err=%v ready=%v", i, err, result.Verify.Ready)
		}
	}

	skills := filepath.Join(home, ".claude", "skills")
	entries, err := os.ReadDir(skills)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, entry := range entries {
		if isClaudeOrchestratorSkill(entry.Name()) {
			continue
		}
		if _, err := os.Stat(filepath.Join(skills, entry.Name(), "SKILL.md")); err == nil {
			count++
		}
	}
	if count != 2 {
		t.Fatalf("found %d ordinary skills after two installs, want 2", count)
	}
}

func TestRunInstallExplicitComponentsResolveCorrectly(t *testing.T) {
	result, err := RunInstall([]string{"--agent", "claude-code", "--component", "engram", "--component", "skills", "--component", "permissions", "--dry-run"}, system.DetectionResult{})
	if err != nil {
		t.Fatalf("dry run: %v", err)
	}
	components := result.Resolved.OrderedComponents
	if len(components) != 3 {
		t.Fatalf("resolved components = %v, want 3", components)
	}
	for _, component := range components {
		if component == model.ComponentPersona {
			t.Fatalf("persona pulled in without being asked: %v", components)
		}
	}
}

func TestRunInstallWorkspaceScopeVerification(t *testing.T) {
	home := t.TempDir()
	workspace := t.TempDir()
	stubInstallSeams(t, home, presentBinaryLookPath, quietRunCommand)
	t.Chdir(workspace)

	runReadyInstall(t, []string{"--scope", "workspace", "--agent", "claude-code", "--component", "skills", "--skill", "go-testing,work-unit-commits"}, system.DetectionResult{})

	if _, err := os.Stat(filepath.Join(workspace, ".claude", "skills", "go-testing", "SKILL.md")); err != nil {
		t.Errorf("workspace skill missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", "skills", "go-testing", "SKILL.md")); err == nil {
		t.Errorf("workspace-scoped install wrote the skill under the home")
	}
}

// convergenceHome is an isolated install home where every binary looks installed.
func convergenceHome(t *testing.T) string {
	t.Helper()
	home := installTestHome(t)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	cmdLookPath = func(name string) (string, error) { return filepath.Join(home, "bin", name), nil }
	return home
}

// snapshotManagedTree maps every file under root to its content, leaving out
// backups and the state file whose sync timestamp moves.
func snapshotManagedTree(t *testing.T, root string) map[string]string {
	t.Helper()
	backups := filepath.Join(".lsh", "backups")
	stateFile := filepath.Join(".lsh", "state.json")
	files := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if rel == backups {
				return filepath.SkipDir
			}
			return nil
		}
		if rel == stateFile {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files[rel] = string(data)
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot %s: %v", root, err)
	}
	return files
}

func assertSameManagedTree(t *testing.T, step string, before, after map[string]string) {
	t.Helper()
	for path, content := range after {
		previous, ok := before[path]
		switch {
		case !ok:
			t.Errorf("%s created %s", step, path)
		case previous != content:
			t.Errorf("%s rewrote %s\nbefore:\n%s\nafter:\n%s", step, path, previous, content)
		}
	}
	for path := range before {
		if _, ok := after[path]; !ok {
			t.Errorf("%s removed %s", step, path)
		}
	}
}

func TestInstallThenSyncConverges(t *testing.T) {
	for _, agent := range []string{"claude-code"} {
		t.Run(agent, func(t *testing.T) {
			home := convergenceHome(t)
			if _, err := RunInstall([]string{"--agent", agent}, system.DetectionResult{}); err != nil {
				t.Fatalf("install: %v", err)
			}
			installed := snapshotManagedTree(t, home)
			result, err := RunSync(nil)
			if err != nil {
				t.Fatalf("sync: %v", err)
			}
			assertSameManagedTree(t, "sync after install", installed, snapshotManagedTree(t, home))
			if result.FilesChanged != 0 {
				t.Errorf("sync after install changed %d files: %v", result.FilesChanged, result.ChangedFiles)
			}
		})
	}
}

func TestCodeGraphInstallThenSyncConverges(t *testing.T) {
	rows := []struct {
		agent        model.AgentID
		wantGuidance bool
	}{
		{agent: model.AgentClaudeCode, wantGuidance: true},
	}
	for _, row := range rows {
		t.Run(string(row.agent), func(t *testing.T) {
			home := convergenceHome(t)
			savedInstaller := installCommunityToolWithHome
			installCommunityToolWithHome = func(id model.CommunityToolID, _, homeDir string, _ communitytool.Runner, _ communitytool.Detector) (communitytool.Result, error) {
				_, err := communitytool.InjectCodeGraphGuidanceIfSelected(homeDir, []model.CommunityToolID{id})
				return communitytool.Result{Tool: id}, err
			}
			t.Cleanup(func() { installCommunityToolWithHome = savedInstaller })

			input, err := NormalizeInstallFlags(InstallFlags{Agents: []string{string(row.agent)}}, system.DetectionResult{})
			if err != nil {
				t.Fatalf("normalize flags: %v", err)
			}
			selection := input.Selection
			selection.CommunityTools = []model.CommunityToolID{model.CommunityToolCodeGraph}

			resolved, err := planner.NewResolver(planner.MVPGraph()).Resolve(selection)
			if err != nil {
				t.Fatalf("resolve: %v", err)
			}
			execution, _ := ExecuteTUIInstall(home, selection, resolved, ResolveInstallProfile(system.DetectionResult{}), nil)
			if execution.Err != nil {
				t.Fatalf("TUI install error = %v", execution.Err)
			}

			persisted := state.InstallState{
				InstalledAgents:          []string{string(row.agent)},
				CommunityTools:           []string{string(model.CommunityToolCodeGraph)},
				CommunityToolsConfigured: true,
				Persona:                  string(selection.Persona),
			}
			persisted.SetSelection(selection)
			if err := statecoord.WithLock(home, func() error { return state.WriteReconciled(home, persisted) }); err != nil {
				t.Fatalf("persist state: %v", err)
			}

			if got := communitytool.HasManagedCodeGraphGuidance(home); got != row.wantGuidance {
				t.Fatalf("managed CodeGraph guidance present = %v, want %v", got, row.wantGuidance)
			}

			installed := snapshotManagedTree(t, home)
			result, err := RunSync(nil)
			if err != nil {
				t.Fatalf("sync: %v", err)
			}
			assertSameManagedTree(t, "sync after CodeGraph install", installed, snapshotManagedTree(t, home))
			if result.FilesChanged != 0 {
				t.Errorf("sync after CodeGraph install changed %d files: %v", result.FilesChanged, result.ChangedFiles)
			}
		})
	}
}
