package upgrade

import (
	"context"
	"errors"
	"os"
	"os/exec"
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

	os.Exit(m.Run())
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
	profile := system.PlatformProfile{OS: "linux", PackageManager: "apt"}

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

// --- TestRunStrategy_ScriptUpgradeWindowsManualFallback ---

// --- TestGGAScriptUpgradeUsesGitClone ---

// TestGGAScriptUpgradeUsesGitClone verifies that ggaScriptUpgrade:
// 1. First calls `git clone --depth=1 --branch v<version> <repo-url> <tmpDir>`
// 2. Then calls `bash <path-to-install.sh>`
// — not `bash -c <script-content>` like the generic scriptUpgrade.
// The clone is pinned to the target release tag so that install.sh matches the
// version being upgraded to, not whatever is on main at upgrade time.
func TestGGAScriptUpgradeUsesGitClone(t *testing.T) {
	origExecCommand := execCommand
	origDetectOS := detectOS
	t.Cleanup(func() {
		execCommand = origExecCommand
		detectOS = origDetectOS
	})
	detectOS = func() string { return "linux" }

	type call struct {
		name string
		args []string
	}
	var calls []call

	execCommand = func(name string, args ...string) *exec.Cmd {
		calls = append(calls, call{name: name, args: args})
		return mockCmd("echo", "ok")
	}

	r := update.UpdateResult{
		Tool: update.ToolInfo{
			Name:          "gga",
			Owner:         "Gentleman-Programming",
			Repo:          "gentleman-guardian-angel",
			InstallMethod: update.InstallScript,
		},
		LatestVersion: "2.8.0",
	}

	err := ggaScriptUpgrade(context.Background(), r)
	if err != nil {
		t.Fatalf("ggaScriptUpgrade: unexpected error: %v", err)
	}

	// Must have at least 4 exec calls (git init, git fetch, git checkout, bash install.sh).
	if len(calls) < 4 {
		t.Fatalf("expected at least 4 exec calls (git init + fetch + checkout + bash install.sh), got %d: %v", len(calls), calls)
	}

	// First call: git init
	if calls[0].name != "git" || len(calls[0].args) == 0 || calls[0].args[0] != "init" {
		t.Errorf("first exec call = %v, want git init", calls[0])
	}

	// Second call: git -C <dir> fetch --depth=1 <repoURL> refs/tags/v2.8.0:refs/tags/v2.8.0
	fetchArgs := calls[1].args
	foundRepoURL := false
	foundTagRef := false
	for _, a := range fetchArgs {
		if containsAny(a, "gentleman-guardian-angel") {
			foundRepoURL = true
		}
		if a == "refs/tags/v2.8.0:refs/tags/v2.8.0" {
			foundTagRef = true
		}
	}
	if !foundRepoURL {
		t.Errorf("git fetch args %v should include the repo URL (gentleman-guardian-angel)", fetchArgs)
	}
	if !foundTagRef {
		t.Errorf("git fetch args %v should include refs/tags/v2.8.0:refs/tags/v2.8.0 to pin to the release tag", fetchArgs)
	}

	// Third call: git -C <dir> checkout -f refs/tags/v2.8.0
	checkoutArgs := calls[2].args
	foundCheckoutTag := false
	for _, a := range checkoutArgs {
		if a == "refs/tags/v2.8.0" {
			foundCheckoutTag = true
		}
	}
	if !foundCheckoutTag {
		t.Errorf("git checkout args %v should include refs/tags/v2.8.0", checkoutArgs)
	}

	// Fourth call must be `bash <path-to-install.sh>` (not bash -c <content>).
	if calls[3].name != "bash" {
		t.Errorf("fourth exec call name = %q, want %q", calls[3].name, "bash")
	}
	if len(calls[3].args) == 0 {
		t.Fatalf("fourth exec call has no args")
	}
	installScriptArg := calls[3].args[0]
	if !containsAny(installScriptArg, "install.sh") {
		t.Errorf("bash arg = %q, want path containing install.sh", installScriptArg)
	}
	// Must NOT be bash -c (inline script content) — must be a file path.
	if installScriptArg == "-c" {
		t.Errorf("bash was called with -c (inline script), expected a file path to install.sh")
	}
}

// --- TestGGAScriptUpgradeWindowsManualFallback ---

// TestGGAScriptUpgradeWindowsManualFallback verifies that on Windows,
// ggaScriptUpgrade returns a ManualFallbackError without calling exec.
func TestGGAScriptUpgradeWindowsManualFallback(t *testing.T) {
	origExecCommand := execCommand
	t.Cleanup(func() { execCommand = origExecCommand })

	execCalled := false
	execCommand = func(name string, args ...string) *exec.Cmd {
		execCalled = true
		return mockCmd("echo", "should not run")
	}

	r := update.UpdateResult{
		Tool: update.ToolInfo{
			Name:          "gga",
			Owner:         "Gentleman-Programming",
			Repo:          "gentleman-guardian-angel",
			InstallMethod: update.InstallScript,
		},
		LatestVersion: "2.8.0",
	}

	err := ggaScriptUpgradeForOS(context.Background(), r, "windows")
	if err == nil {
		t.Errorf("expected ManualFallbackError for Windows, got nil")
	}
	var mfe *ManualFallbackError
	if !errors.As(err, &mfe) {
		t.Errorf("expected *ManualFallbackError, got %T: %v", err, err)
	}
	if execCalled {
		t.Errorf("exec should NOT be called on Windows for ggaScriptUpgrade")
	}
}

// --- TestRunStrategy_GGAUsesGitClone ---

// TestRunStrategy_GGAUsesGitClone verifies that when runStrategy is called with
// a GGA tool (InstallScript), it routes to ggaScriptUpgrade (git clone approach)
// rather than the generic scriptUpgrade (bash -c <content>).
func TestRunStrategy_GGAUsesGitClone(t *testing.T) {
	origExecCommand := execCommand
	origDetectOS := detectOS
	t.Cleanup(func() {
		execCommand = origExecCommand
		detectOS = origDetectOS
	})
	detectOS = func() string { return "linux" }

	type call struct {
		name string
		args []string
	}
	var calls []call

	execCommand = func(name string, args ...string) *exec.Cmd {
		calls = append(calls, call{name: name, args: args})
		return mockCmd("echo", "ok")
	}

	r := update.UpdateResult{
		Tool: update.ToolInfo{
			Name:          "gga",
			Owner:         "Gentleman-Programming",
			Repo:          "gentleman-guardian-angel",
			InstallMethod: update.InstallScript,
		},
		LatestVersion: "2.8.0",
	}
	profile := system.PlatformProfile{OS: "linux", PackageManager: "apt"}

	_, err := runStrategy(context.Background(), r, profile)
	if err != nil {
		t.Fatalf("runStrategy GGA: unexpected error: %v", err)
	}

	// Must have used git init + fetch (not bash -c).
	if len(calls) < 4 {
		t.Fatalf("expected at least 4 calls (git init + fetch + checkout + bash), got %d: %v", len(calls), calls)
	}
	if calls[0].name != "git" || (len(calls[0].args) > 0 && calls[0].args[0] != "init") {
		t.Errorf("expected first call to be `git init`, got: %q %v", calls[0].name, calls[0].args)
	}
}

// --- TestInstallScriptURL ---

// --- TestEngramUpgradeUsesDownloadNotGoInstall ---

// TestEngramUpgradeUsesDownloadNotGoInstall verifies that on Windows (non-brew),
// engram upgrade calls the binary download function, NOT go install.
// This is the regression test for issue #160.
func TestEngramUpgradeUsesDownloadNotGoInstall(t *testing.T) {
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
		return "/fake/path/engram.exe", nil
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
	profile := system.PlatformProfile{OS: "windows", PackageManager: "winget"}

	_, err := runStrategy(context.Background(), r, profile)
	if err != nil {
		t.Fatalf("runStrategy engram windows: unexpected error: %v", err)
	}

	// Must call binary download, NOT go install.
	if !downloadCalled {
		t.Errorf("expected engramDownloadFn to be called, but it was not")
	}
	if execCalled {
		t.Errorf("exec (go install) should NOT be called for engram on Windows — use binary download")
	}
}

// --- TestEngramUpgradeLinuxUsesDownload ---

// TestEngramUpgradeLinuxUsesDownload verifies that on Linux (non-brew),
// engram upgrade uses the binary download function, not go install.
func TestEngramUpgradeLinuxUsesDownload(t *testing.T) {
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
	profile := system.PlatformProfile{OS: "linux", PackageManager: "apt"}

	_, err := runStrategy(context.Background(), r, profile)
	if err != nil {
		t.Fatalf("runStrategy engram linux: unexpected error: %v", err)
	}

	if !downloadCalled {
		t.Errorf("expected engramDownloadFn to be called for engram on Linux, but it was not")
	}
	if execCalled {
		t.Errorf("exec (go install) should NOT be called for engram on Linux — use binary download")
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

			profile := system.PlatformProfile{OS: "linux", PackageManager: "apt"}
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

	profile := system.PlatformProfile{OS: "linux", PackageManager: "apt"}
	err := engramBinaryUpgrade(profile)
	if err != nil {
		t.Fatalf("engramBinaryUpgrade beta: unexpected error: %v", err)
	}
	if !betaCalled {
		t.Fatal("expected engramBetaInstallFn (beta path) to be called, but it was not")
	}
}
