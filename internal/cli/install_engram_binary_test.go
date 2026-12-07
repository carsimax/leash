package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
	"github.com/gentleman-programming/gentle-ai/v5/internal/verify"
)

// How `lsh install --component engram` acquires the Engram binary on macOS
// (a download on the stable channel, `go install ...@main` on beta), and
// that the acquired binary, never a PATH engram, is what the version gate,
// the protocol probe and `engram setup` run.

var k24EngramInstallArgs = []string{"--agent", "claude-code", "--component", "engram"}

// verifyReportRequiresFile reports whether the verification report checks
// path as a file, whatever the outcome of that check.
func verifyReportRequiresFile(report verify.Report, path string) bool {
	want := "verify:file:" + path
	for _, check := range report.Checks {
		if check.ID == want {
			return true
		}
	}
	return false
}

// k24SwapSeam replaces *seam with value until the test ends.
func k24SwapSeam[T any](t *testing.T, seam *T, value T) {
	t.Helper()
	saved := *seam
	*seam = value
	t.Cleanup(func() { *seam = saved })
}

// k24KeepPath restores PATH after the test, whatever the install prepends.
func k24KeepPath(t *testing.T) {
	t.Helper()
	t.Setenv("PATH", os.Getenv("PATH"))
}

// k24EngramInstallHome is the common setup: a fresh home returned by the
// home seam and no binary on the lookup path.
func k24EngramInstallHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	k24SwapSeam(t, &osUserHomeDir, func() (string, error) { return home, nil })
	k24SwapSeam(t, &cmdLookPath, missingBinaryLookPath)
	return home
}

// k24RecordCommands routes runCommand into a recorder.
func k24RecordCommands(t *testing.T) *commandRecorder {
	t.Helper()
	recorder := &commandRecorder{}
	k24SwapSeam(t, &runCommand, recorder.record)
	return recorder
}

// k24EngramProbes records the command the version gate and the protocol
// probe execute, answering both as a current engram would.
type k24EngramProbes struct {
	mu      sync.Mutex
	version string
	probe   string
}

func (p *k24EngramProbes) seenVersion() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.version
}

func (p *k24EngramProbes) seenProbe() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.probe
}

func k24RecordEngramProbes(t *testing.T) *k24EngramProbes {
	t.Helper()
	probes := &k24EngramProbes{}
	k24SwapSeam(t, &verifyEngramVersionCommand, func(command string) (string, error) {
		probes.mu.Lock()
		probes.version = command
		probes.mu.Unlock()
		return "engram 1.18.0", nil
	})
	k24SwapSeam(t, &probeEngramProtocolFlagCommand, func(_ context.Context, command string) (string, error) {
		probes.mu.Lock()
		probes.probe = command
		probes.mu.Unlock()
		return "Usage: engram setup <slug> [--protocol=slim|full]\n", nil
	})
	return probes
}

func k24AnyCommandHasPrefix(commands []string, prefix string) bool {
	for _, command := range commands {
		if strings.HasPrefix(command, prefix) {
			return true
		}
	}
	return false
}

func TestRunInstallDarwinEngramUsesDownloadNotGoInstall(t *testing.T) {
	k24KeepPath(t)
	// A Homebrew engram on the developer's machine must not bypass the
	// download.
	useMissingStandardExecutablePaths(t)
	k24EngramInstallHome(t)
	recorder := k24RecordCommands(t)
	k24SwapSeam(t, &engramDownloadFn, func(system.PlatformProfile) (string, error) {
		return "/tmp/fake-engram", nil
	})

	result, err := RunInstall(k24EngramInstallArgs, macOSDetectionResult())
	if err != nil {
		t.Fatalf("RunInstall() error = %v", err)
	}
	if !result.Verify.Ready {
		t.Fatalf("verification ready = false, report = %#v", result.Verify)
	}
	for _, command := range recorder.get() {
		if strings.Contains(command, "go install") && strings.Contains(command, "engram") {
			t.Fatalf("macOS engram install should NOT use go install, got command: %s", command)
		}
	}
}

func TestRunInstallEngramDownloadAddsBinDirToPath(t *testing.T) {
	k24KeepPath(t)
	useMissingStandardExecutablePaths(t)
	home := k24EngramInstallHome(t)
	k24RecordCommands(t)
	binDir := filepath.Join(home, "engram-bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	k24SwapSeam(t, &engramDownloadFn, func(system.PlatformProfile) (string, error) {
		return filepath.Join(binDir, "engram"), nil
	})

	if _, err := RunInstall(k24EngramInstallArgs, macOSDetectionResult()); err != nil {
		t.Fatalf("RunInstall() error = %v", err)
	}
	if path := os.Getenv("PATH"); !strings.Contains(path, binDir) {
		t.Fatalf("PATH should contain engram bin dir %q after download, got PATH=%q", binDir, path)
	}
}

func TestRunInstallFreshEngramDownloadUsesDownloadedBinaryForVersionProbeAndSetup(t *testing.T) {
	k24KeepPath(t)
	useMissingStandardExecutablePaths(t)
	home := k24EngramInstallHome(t)
	recorder := k24RecordCommands(t)
	binDir := filepath.Join(home, "engram-bin")
	binary := filepath.Join(binDir, "engram")
	k24SwapSeam(t, &addUserPath, func(dir string) error {
		if dir != binDir {
			t.Fatalf("addUserPath() dir = %q, want %q", dir, binDir)
		}
		// The install has to carry on when the user PATH cannot be changed.
		return os.ErrPermission
	})
	probes := k24RecordEngramProbes(t)
	k24SwapSeam(t, &engramDownloadFn, func(system.PlatformProfile) (string, error) {
		return binary, nil
	})

	if _, err := RunInstall(k24EngramInstallArgs, macOSDetectionResult()); err != nil {
		t.Fatalf("RunInstall() error = %v", err)
	}
	commands := recorder.get()
	if !k24AnyCommandHasPrefix(commands, binary+" setup ") {
		t.Fatalf("expected setup to use downloaded binary %q, got commands: %v", binary, commands)
	}
	if k24AnyCommandHasPrefix(commands, "engram setup ") {
		t.Fatalf("engram setup should use downloaded binary %q, got commands: %v", binary, commands)
	}
	if got := probes.seenVersion(); got != binary {
		t.Fatalf("expected version gate to use downloaded binary %q, got %q", binary, got)
	}
	if got := probes.seenProbe(); got != binary {
		t.Fatalf("expected protocol probe to use downloaded binary %q, got %q", binary, got)
	}
}

func TestRunInstallBetaEngramUsesMainGoInstallAndInstalledBinary(t *testing.T) {
	k24KeepPath(t)
	home := t.TempDir()
	gobin := filepath.Join(home, "go-bin")
	binary := filepath.Join(gobin, "engram")
	k24SwapSeam(t, &cmdLookPath, func(name string) (string, error) {
		switch name {
		case "engram":
			return "/usr/local/bin/engram", nil
		case "go":
			return "/usr/local/bin/go", nil
		}
		return missingBinaryLookPath(name)
	})
	k24SwapSeam(t, &goEnv, func(...string) (map[string]string, error) {
		return map[string]string{"GOBIN": gobin, "GOPATH": filepath.Join(home, "go")}, nil
	})
	recorder := k24RecordCommands(t)
	probes := k24RecordEngramProbes(t)

	args := append(append([]string{}, k24EngramInstallArgs...), "--channel", "beta")
	if _, err := RunInstall(args, macOSDetectionResult()); err != nil {
		t.Fatalf("RunInstall() error = %v", err)
	}
	commands := recorder.get()
	const wantGoInstall = "go install github.com/Gentleman-Programming/engram/cmd/engram@main"
	found := false
	for _, command := range commands {
		if command == wantGoInstall {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected beta engram go install from main, got commands: %v", commands)
	}
	if !k24AnyCommandHasPrefix(commands, binary+" setup ") {
		t.Fatalf("expected setup to use beta engram binary %q, got commands: %v", binary, commands)
	}
	if got := probes.seenVersion(); got != binary {
		t.Fatalf("expected version gate to use beta engram binary %q, got %q", binary, got)
	}
	if got := probes.seenProbe(); got != binary {
		t.Fatalf("expected protocol probe to use beta engram binary %q, got %q", binary, got)
	}
}

func TestRunInstallClaudeGuidanceDoesNotAutoInstallEngram(t *testing.T) {
	k24KeepPath(t)
	home := k24EngramInstallHome(t)
	k24SwapSeam(t, &runCommand, func(string, ...string) error { return nil })
	k24SwapSeam(t, &engramDownloadFn, func(system.PlatformProfile) (string, error) {
		t.Fatal("ordinary guidance must not download Engram")
		return "", nil
	})

	result, err := RunInstall([]string{"--agent", "claude-code", "--components", "persona"}, macOSDetectionResult())
	if err != nil || !result.Verify.Ready {
		t.Fatalf("install: %v, report: %#v", err, result.Verify)
	}
	rule := claude.RulePath(home, claude.RuleCommits)
	if !verifyReportRequiresFile(result.Verify, rule) {
		t.Fatalf("guidance not verified at %q: %#v", rule, result.Verify)
	}
	if _, err := os.Stat(filepath.Join(home, ".claude.json")); !os.IsNotExist(err) {
		t.Fatalf("implicit Engram MCP config: %v", err)
	}
}
