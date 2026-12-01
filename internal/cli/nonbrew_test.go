package cli

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/installcmd"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

func stubEngramProbes(t *testing.T) {
	t.Helper()
	restoreVersion, restoreProbe := verifyEngramVersionCommand, probeEngramProtocolFlagCommand
	t.Cleanup(func() { verifyEngramVersionCommand, probeEngramProtocolFlagCommand = restoreVersion, restoreProbe })
	verifyEngramVersionCommand = func(string) (string, error) { return "engram 1.20.0", nil }
	probeEngramProtocolFlagCommand = func(context.Context, string) (string, error) { return "--protocol=full", nil }
}

func captureStderr(t *testing.T) func() string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	prev := os.Stderr
	os.Stderr = w
	return func() string {
		os.Stderr = prev
		_ = w.Close()
		data, _ := io.ReadAll(r)
		_ = r.Close()
		return string(data)
	}
}

func TestResolveInstallProfileDefaultHasNoBrew(t *testing.T) {
	p := ResolveInstallProfile(system.DetectionResult{})
	if p.PackageManager == "brew" {
		t.Fatalf("default profile = %+v, must not default to brew", p)
	}
}

func TestDarwinEngramInstallUsesReleaseDownloadNotBrew(t *testing.T) {
	home := t.TempDir()
	restoreHome, restoreCmd, restoreLook, restoreStat, restoreDL, restorePath := osUserHomeDir, runCommand, cmdLookPath, osStat, engramDownloadFn, addUserPath
	t.Cleanup(func() {
		osUserHomeDir, runCommand, cmdLookPath, osStat, engramDownloadFn, addUserPath = restoreHome, restoreCmd, restoreLook, restoreStat, restoreDL, restorePath
	})
	osUserHomeDir = func() (string, error) { return home, nil }
	cmdLookPath = missingBinaryLookPath
	useMissingStandardExecutablePaths(t)
	addUserPath = func(string) error { return nil }
	stubEngramProbes(t)
	downloads := 0
	engramDownloadFn = func(p system.PlatformProfile) (string, error) {
		downloads++
		if p.OS != "darwin" {
			t.Errorf("download profile OS = %q, want darwin", p.OS)
		}
		return filepath.Join(home, ".local", "bin", "engram"), nil
	}
	rec := &commandRecorder{}
	runCommand = rec.record

	if _, err := RunInstall([]string{"--agent", "claude-code", "--component", "engram"}, macOSDetectionResult()); err != nil {
		t.Fatalf("RunInstall() error = %v", err)
	}
	if downloads != 1 {
		t.Fatalf("engram release downloads = %d, want 1", downloads)
	}
	for _, c := range rec.get() {
		if strings.Contains(c, "brew") {
			t.Fatalf("RunInstall() ran a brew command: %q", c)
		}
	}
}

func TestDarwinGGAInstallUsesGitCloneAndInstallScript(t *testing.T) {
	var commands []string
	home := stubGGAEnv(t, func(name string, args ...string) error {
		commands = append(commands, strings.Join(append([]string{name}, args...), " "))
		return nil
	})
	step := componentApplyStep{
		id: "component:gga", component: model.ComponentGGA, homeDir: home, workspaceDir: home,
		agents: []model.AgentID{model.AgentClaudeCode}, selection: model.Selection{},
		profile: system.PlatformProfile{OS: "darwin", Supported: true}, state: &runtimeState{},
	}
	if err := step.Run(); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	joined := strings.Join(commands, "\n")
	if strings.Contains(joined, "brew") {
		t.Fatalf("gga install ran brew: %q", commands)
	}
	if !strings.Contains(joined, "gentleman-guardian-angel") || !slices.ContainsFunc(commands, func(c string) bool {
		return strings.HasPrefix(c, "bash ") && strings.HasSuffix(c, "install.sh")
	}) {
		t.Fatalf("gga install commands = %q, want git fetch plus `bash .../install.sh`", commands)
	}
}

// stubGGAEnv isolates the gga step: gga is not installed anywhere and every
// command goes to run.
func stubGGAEnv(t *testing.T, run func(name string, args ...string) error) string {
	t.Helper()
	home := t.TempDir()
	origHome, origLook, origStat, origRun, origAvail, origClean := osUserHomeDir, cmdLookPath, osStat, runCommand, ggaAvailableCheck, cleanupGGAInstallDir
	t.Cleanup(func() {
		osUserHomeDir, cmdLookPath, osStat, runCommand, ggaAvailableCheck, cleanupGGAInstallDir = origHome, origLook, origStat, origRun, origAvail, origClean
	})
	osUserHomeDir = func() (string, error) { return home, nil }
	cmdLookPath = missingBinaryLookPath
	useMissingStandardExecutablePaths(t)
	t.Cleanup(installcmd.OverrideLookPath(missingBinaryLookPath))
	ggaAvailableCheck = nil
	cleanupGGAInstallDir = func() error { return nil }
	runCommand = run
	return home
}

func TestHomebrewManagedEngramWarnsAndSkipsInstall(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Homebrew prefixes are POSIX paths")
	}
	home := t.TempDir()
	restoreHome, restoreCmd, restoreLook, restoreDL := osUserHomeDir, runCommand, cmdLookPath, engramDownloadFn
	t.Cleanup(func() {
		osUserHomeDir, runCommand, cmdLookPath, engramDownloadFn = restoreHome, restoreCmd, restoreLook, restoreDL
	})
	osUserHomeDir = func() (string, error) { return home, nil }
	cmdLookPath = missingBinaryLookPath
	useStandardPathFixture(t, "/opt/homebrew/bin/engram", writeFakeExecutable(t, 0o755))
	stubEngramProbes(t)
	downloads := 0
	engramDownloadFn = func(system.PlatformProfile) (string, error) { downloads++; return "", nil }
	rec := &commandRecorder{}
	runCommand = rec.record

	stop := captureStderr(t)
	_, err := RunInstall([]string{"--agent", "claude-code", "--component", "engram"}, macOSDetectionResult())
	stderr := stop()
	if err != nil {
		t.Fatalf("RunInstall() error = %v", err)
	}
	if !strings.Contains(stderr, "brew uninstall engram") {
		t.Fatalf("stderr = %q, want the `brew uninstall engram` warning", stderr)
	}
	if downloads != 0 {
		t.Fatalf("engram was downloaded over a Homebrew-managed binary")
	}
	for _, c := range rec.get() {
		if strings.Contains(c, "brew ") && !strings.Contains(c, "setup") {
			t.Fatalf("a brew command ran: %q", c)
		}
	}
}

func TestHomebrewManagedGGAWarnsAndSkipsInstall(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Homebrew prefixes are POSIX paths")
	}
	var commands []string
	home := stubGGAEnv(t, func(name string, args ...string) error {
		commands = append(commands, strings.Join(append([]string{name}, args...), " "))
		return nil
	})
	useStandardPathFixture(t, "/opt/homebrew/bin/gga", writeFakeExecutable(t, 0o755))
	step := componentApplyStep{
		id: "component:gga", component: model.ComponentGGA, homeDir: home, workspaceDir: home,
		agents: []model.AgentID{model.AgentClaudeCode}, selection: model.Selection{},
		profile: system.PlatformProfile{OS: "darwin", Supported: true}, state: &runtimeState{},
	}
	stop := captureStderr(t)
	err := step.Run()
	stderr := stop()
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if !strings.Contains(stderr, "brew uninstall gga") {
		t.Fatalf("stderr = %q, want the `brew uninstall gga` warning", stderr)
	}
	if len(commands) != 0 {
		t.Fatalf("gga install ran commands over a Homebrew-managed binary: %q", commands)
	}
}
