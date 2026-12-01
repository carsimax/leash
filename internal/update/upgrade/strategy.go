package upgrade

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/cli"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/engram"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
	"github.com/gentleman-programming/gentle-ai/v5/internal/update"
)

// toolLookPath resolves a managed tool on PATH to detect a Homebrew-managed
// copy. Package-level var for testability.
var toolLookPath = exec.LookPath

// engramDownloadFn is the function used to download the engram binary on the stable channel.
// Package-level var for testability — swapped in tests to avoid real network calls.
var engramDownloadFn = func(profile system.PlatformProfile) (string, error) {
	return engram.DownloadLatestBinary(profile, false)
}

// engramBetaInstallFn installs engram from HEAD via `go install @main` (beta channel).
// It delegates to engram.DownloadLatestBinary(profile, true), which is the single
// canonical beta path shared with the install-time flow. Package-level var for
// testability — swapped in tests to avoid real go install/network calls.
var engramBetaInstallFn = func(profile system.PlatformProfile) (string, error) {
	return engram.DownloadLatestBinary(profile, true)
}

type strategyOutcome struct {
	exitRequested bool
}

// runStrategy executes the upgrade for a single tool using the appropriate strategy
// for the given platform profile.
//
// Strategy routing (gentle-ai is never routed here; it is updated by hand):
//   - Homebrew-managed binary → manual fallback with a `brew uninstall` warning
//   - binary → engramBinaryUpgrade
//   - script → ggaScriptUpgrade (git clone approach)
//   - anything else → manualFallback with explicit message
func runStrategy(ctx context.Context, r update.UpdateResult, profile system.PlatformProfile) (bool, error) {
	// A Homebrew-managed copy is never upgraded over: warn and let the user
	// decide. gentle-ai does not run brew.
	if path, err := toolLookPath(r.Tool.Name); err == nil && system.IsHomebrewManagedPath(path) {
		return false, &ManualFallbackError{Hint: system.HomebrewManagedWarning(r.Tool.Name)}
	}

	switch r.Tool.InstallMethod {
	case update.InstallBinary:
		// engram is the only managed tool distributed as a release binary.
		return false, engramBinaryUpgrade(profile)
	case update.InstallScript:
		return false, ggaScriptUpgrade(ctx, r)
	default:
		return false, &ManualFallbackError{
			Hint: fmt.Sprintf("upgrade %q: unsupported install method %q — please update manually. See: https://github.com/Gentleman-Programming/%s",
				r.Tool.Name, r.Tool.InstallMethod, r.Tool.Repo),
		}
	}
}

func runStrategyWithOutcome(ctx context.Context, r update.UpdateResult, profile system.PlatformProfile) (strategyOutcome, error) {
	exitRequested, err := runStrategy(ctx, r, profile)
	return strategyOutcome{exitRequested: exitRequested}, err
}

// engramBinaryUpgrade downloads or installs the latest engram binary.
// It honors GENTLE_AI_CHANNEL: when the channel is beta, engram is installed
// from source via `go install @main`. For stable (the default when the env var
// is unset or unknown), the pre-built release binary is downloaded via
// engramDownloadFn. On Windows, PATH changes are persisted to the user registry
// via PowerShell.
func engramBinaryUpgrade(profile system.PlatformProfile) error {
	// Resolve the install channel from the environment. Unknown values fall back
	// to stable (ResolveInstallChannel returns an error for truly unrecognized
	// values; we treat those as stable and emit a warning so users are not silently
	// misrouted).
	channel, err := cli.ResolveInstallChannel("")
	if err != nil {
		fmt.Fprintf(os.Stderr, "WARNING: unrecognized GENTLE_AI_CHANNEL value (%v); defaulting to stable\n", err)
		channel = cli.ChannelStable
	}

	var binaryPath string
	if channel.IsBeta() {
		// Beta channel: install engram from HEAD via engramBetaInstallFn, which
		// delegates to engram.DownloadLatestBinary(profile, true). This is the
		// single canonical beta path shared with the install-time flow in
		// internal/cli/run.go (installBetaEngramFromMain). The previous inline
		// `go install` block is removed — all beta logic lives in download.go.
		binaryPath, err = engramBetaInstallFn(profile)
		if err != nil {
			return fmt.Errorf("install engram from main (beta): %w", err)
		}
	} else {
		// Stable channel (default): download the latest release binary.
		binaryPath, err = engramDownloadFn(profile)
		if err != nil {
			return fmt.Errorf("download engram binary: %w", err)
		}
	}

	// Add install dir to PATH. On Windows this also persists via PowerShell (user registry).
	binDir := filepath.Dir(binaryPath)
	if err := system.AddToUserPath(binDir); err != nil {
		// Non-fatal: the binary was downloaded or installed successfully. Warn and continue.
		fmt.Fprintf(os.Stderr, "WARNING: could not add %s to PATH: %v\n", binDir, err)
	}
	return nil
}

// ggaMkdirTemp is the function used to create a temporary directory for GGA git clone.
// Package-level var for testability — swapped in tests to control the temp dir path.
var ggaMkdirTemp = func() (string, error) {
	return os.MkdirTemp("", "gentle-ai-gga-*")
}

// ggaScriptUpgrade upgrades GGA by cloning its repository and running install.sh
// from within the cloned repo — the same approach used by the initial install resolver.
//
// This is required because GGA's install.sh references $SCRIPT_DIR/bin/gga and
// $SCRIPT_DIR/lib/*.sh (relative to the cloned repo).
//
// On Windows, bash is not available — returns ManualFallbackError.
func ggaScriptUpgrade(ctx context.Context, r update.UpdateResult) error {
	return ggaScriptUpgradeForOS(ctx, r, detectOS())
}

// detectOS returns the current runtime OS name. Package-level var for testability.
var detectOS = func() string {
	return runtime.GOOS
}

// ggaScriptUpgradeForOS is the testable version of ggaScriptUpgrade that accepts
// an explicit OS string so tests can simulate Windows without actually running on it.
func ggaScriptUpgradeForOS(ctx context.Context, r update.UpdateResult, osName string) error {
	if osName == "windows" {
		hint := r.UpdateHint
		if hint == "" {
			hint = fmt.Sprintf("Download manually from https://github.com/%s/%s/releases", r.Tool.Owner, r.Tool.Repo)
		}
		return &ManualFallbackError{
			Hint: fmt.Sprintf("upgrade %q on Windows requires manual update: %s", r.Tool.Name, hint),
		}
	}

	// Use an unpredictable temp directory to avoid TOCTOU races on the fixed path.
	tmpDir, err := ggaMkdirTemp()
	if err != nil {
		return fmt.Errorf("create temp dir for gga clone: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	// Fetch and check out the exact release tag so the install.sh
	// executed here matches the version the user is upgrading TO, not whatever
	// is on main at the moment of the upgrade or a homonymous branch ref.
	targetTagRef := "refs/tags/v" + r.LatestVersion
	repoURL := fmt.Sprintf("https://github.com/%s/%s.git", r.Tool.Owner, r.Tool.Repo)

	initCmd := execCommand("git", "init", tmpDir)
	initCmd.Stdin = nil
	if out, err := initCmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git init %s: %w (output: %s)", r.Tool.Repo, err, strings.TrimSpace(string(out)))
	}

	fetchCmd := execCommand("git", "-C", tmpDir, "fetch", "--depth=1", repoURL, targetTagRef+":"+targetTagRef)
	fetchCmd.Stdin = nil
	if out, err := fetchCmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git fetch %s: %w (output: %s)", r.Tool.Repo, err, strings.TrimSpace(string(out)))
	}

	checkoutCmd := execCommand("git", "-C", tmpDir, "checkout", "-f", targetTagRef)
	checkoutCmd.Stdin = nil
	if out, err := checkoutCmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git checkout %s: %w (output: %s)", r.Tool.Repo, err, strings.TrimSpace(string(out)))
	}

	// Execute install.sh from within the cloned repo (non-interactive).
	installScript := filepath.Join(tmpDir, "install.sh")
	installCmd := execCommand("bash", installScript)
	installCmd.Stdin = nil
	if out, err := installCmd.CombinedOutput(); err != nil {
		return fmt.Errorf("install.sh failed for %q: %w\nOutput: %s", r.Tool.Name, err, strings.TrimSpace(string(out)))
	}

	return nil
}
