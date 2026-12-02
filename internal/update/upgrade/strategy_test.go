package upgrade

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
	"github.com/gentleman-programming/gentle-ai/v5/internal/testenv"
	"github.com/gentleman-programming/gentle-ai/v5/internal/update"
)

func TestMain(m *testing.M) {
	// Neutralize ambient agent runtime-dir overrides (PI_CODING_AGENT_DIR,
	// up front: this package's executor tests resolve agent config paths
	// through the real adapters, which honor these overrides directly from the
	// environment. Individual tests keep their own explicit t.Setenv("", "")
	// resets, which still work fine on top of this baseline.
	testenv.Isolate()
	if err := os.Unsetenv("GENTLE_AI_CHANNEL"); err != nil {
		panic(err)
	}
	// Hermetic: never resolve a managed tool from the developer's PATH.
	toolLookPath = func(string) (string, error) { return "", exec.ErrNotFound }
	// Hermetic: an engram upgrade must never download and install the live
	// release over the developer's real ~/.local/bin/engram.
	scratch, err := os.MkdirTemp("", "upgrade-test-engram-*")
	if err != nil {
		panic(err)
	}
	engramDownloadFn = func(system.PlatformProfile) (string, error) {
		return filepath.Join(scratch, "engram"), nil
	}
	code := m.Run()
	_ = os.RemoveAll(scratch)
	os.Exit(code)
}

// --- TestRunStrategy_GoInstallUpgrade ---

// --- TestRunStrategy_GoInstallMissingImportPath ---

// --- TestRunStrategy_UnsupportedMethodManualFallback ---

func TestRunStrategy_UnsupportedMethodManualFallback(t *testing.T) {
	r := update.UpdateResult{
		Tool: update.ToolInfo{
			Name:          "some-tool",
			InstallMethod: update.InstallMethod("unsupported-method"),
		},
		LatestVersion: "1.0.0",
	}
	profile := system.PlatformProfile{OS: "darwin"}

	_, err := runStrategy(context.Background(), r, profile)
	// Unsupported method → manual fallback error.
	if err == nil {
		t.Errorf("expected error for unsupported install method, got nil")
	}
}

// --- TestRunStrategy_GoInstallFailure ---

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if len(sub) > 0 {
			for i := 0; i <= len(s)-len(sub); i++ {
				if s[i:i+len(sub)] == sub {
					return true
				}
			}
		}
	}
	return false
}

// --- TestBrewUpgrade_RunsUpdateBeforeUpgrade ---

// --- TestBrewUpgrade_UpdateFailureIsNonFatal ---

// --- TestBrewUpgrade_TapsBeforeUpdateAndUpgrade ---

// --- TestRunStrategy_ScriptUpgradeSuccess ---

// --- TestRunStrategy_ScriptUpgradeDownloadFailure ---

// --- TestInstallScriptURL ---

// --- TestEngramUpgradeDarwinUsesDownload ---

// TestEngramUpgradeDarwinUsesDownload verifies that on macOS (non-brew),
// engram upgrade uses the binary download function, not go install.
func TestEngramUpgradeDarwinUsesDownload(t *testing.T) {
	origExecCommand := execCommand
	origEngramDownloadFn := engramDownloadFn
	t.Cleanup(func() {
		execCommand = origExecCommand
		engramDownloadFn = origEngramDownloadFn
	})

	execCalled := false
	execCommand = func(name string, args ...string) *exec.Cmd {
		execCalled = true
		return mockCmd("echo", "should not be called")
	}

	downloadCalled := false
	engramDownloadFn = func(profile system.PlatformProfile) (string, error) {
		downloadCalled = true
		return "/home/user/.local/bin/engram", nil
	}

	r := update.UpdateResult{
		Tool: update.ToolInfo{
			Name:          "engram",
			Owner:         "Gentleman-Programming",
			Repo:          "engram",
			InstallMethod: update.InstallBinary, // should be InstallBinary after fix
		},
		LatestVersion: "0.5.0",
	}
	profile := system.PlatformProfile{OS: "darwin"}

	_, err := runStrategy(context.Background(), r, profile)
	if err != nil {
		t.Fatalf("runStrategy engram darwin: unexpected error: %v", err)
	}

	if !downloadCalled {
		t.Errorf("expected engramDownloadFn to be called for engram on macOS, but it was not")
	}
	if execCalled {
		t.Errorf("exec (go install) should NOT be called for engram on macOS — use binary download")
	}
}

// --- TestRunStrategy_ScriptUpgradeExecFailure ---

// --- TestEngramBinaryUpgrade_ChannelRouting (Slice 3) ---

// TestEngramBinaryUpgrade_StableChannelCallsDownloadFn verifies that when
// GENTLE_AI_CHANNEL is unset or "stable", engramBinaryUpgrade delegates to
// engramDownloadFn (the release-download path) and NOT go install @main.
func TestEngramBinaryUpgrade_StableChannelCallsDownloadFn(t *testing.T) {
	tests := []struct {
		name   string
		envVal string
	}{
		{name: "channel unset", envVal: ""},
		{name: "channel explicit stable", envVal: "stable"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("GENTLE_AI_CHANNEL", tt.envVal)

			origDownloadFn := engramDownloadFn
			origExecCommand := execCommand
			t.Cleanup(func() {
				engramDownloadFn = origDownloadFn
				execCommand = origExecCommand
			})

			downloadCalled := false
			engramDownloadFn = func(profile system.PlatformProfile) (string, error) {
				downloadCalled = true
				return "/tmp/engram", nil
			}

			// go install must NOT be called for stable channel.
			execCommand = func(name string, args ...string) *exec.Cmd {
				t.Errorf("execCommand called unexpectedly for stable channel: %s %v", name, args)
				return mockCmd("echo", "unexpected")
			}

			profile := system.PlatformProfile{OS: "darwin"}
			err := engramBinaryUpgrade(profile)
			if err != nil {
				t.Fatalf("engramBinaryUpgrade stable: unexpected error: %v", err)
			}
			if !downloadCalled {
				t.Error("expected engramDownloadFn to be called for stable channel, but it was not")
			}
		})
	}
}

// TestEngramBinaryUpgrade_BetaChannelUsesGoInstallMain verifies that when
// GENTLE_AI_CHANNEL=beta, engramBinaryUpgrade delegates to
// engramBetaInstallFn (the consolidated beta path, backed by
// engram.DownloadLatestBinary(profile, true) in production). The stable
// engramDownloadFn must NOT be called.
func TestEngramBinaryUpgrade_BetaChannelUsesGoInstallMain(t *testing.T) {
	t.Setenv("GENTLE_AI_CHANNEL", "beta")

	origDownloadFn := engramDownloadFn
	origBetaFn := engramBetaInstallFn
	t.Cleanup(func() {
		engramDownloadFn = origDownloadFn
		engramBetaInstallFn = origBetaFn
	})

	engramDownloadFn = func(profile system.PlatformProfile) (string, error) {
		t.Error("engramDownloadFn (stable path) must NOT be called for beta channel")
		return "", nil
	}

	var betaCalled bool
	engramBetaInstallFn = func(profile system.PlatformProfile) (string, error) {
		betaCalled = true
		return "/tmp/engram-beta", nil
	}

	profile := system.PlatformProfile{OS: "darwin"}
	err := engramBinaryUpgrade(profile)
	if err != nil {
		t.Fatalf("engramBinaryUpgrade beta: unexpected error: %v", err)
	}
	if !betaCalled {
		t.Fatal("expected engramBetaInstallFn (beta path) to be called, but it was not")
	}
}
