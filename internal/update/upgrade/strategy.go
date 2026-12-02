package upgrade

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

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
// engramDownloadFn.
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

	// Add install dir to PATH.
	binDir := filepath.Dir(binaryPath)
	if err := system.AddToUserPath(binDir); err != nil {
		// Non-fatal: the binary was downloaded or installed successfully. Warn and continue.
		fmt.Fprintf(os.Stderr, "WARNING: could not add %s to PATH: %v\n", binDir, err)
	}
	return nil
}
