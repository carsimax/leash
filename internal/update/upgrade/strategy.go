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

// Seams for the outside world; tests replace them. Each install function
// returns the path of the binary it installed.
var (
	toolLookPath     = exec.LookPath
	engramDownloadFn = func(profile system.PlatformProfile) (string, error) {
		return engram.DownloadLatestBinary(profile, false)
	}
	engramBetaInstallFn = func(profile system.PlatformProfile) (string, error) {
		return engram.DownloadLatestBinary(profile, true)
	}
	// execCommand is never called: no strategy runs a command. Tests replace
	// it to prove that.
	execCommand = exec.Command
)

// runStrategy upgrades one tool by its install method. A tool lsh will not
// touch comes back as a ManualFallbackError. The boolean asks the caller to
// exit after the upgrade; no strategy asks for it today.
func runStrategy(_ context.Context, r update.UpdateResult, profile system.PlatformProfile) (bool, error) {
	tool := r.Tool
	if path, err := toolLookPath(tool.Name); err == nil && system.IsHomebrewManagedPath(path) {
		return false, &ManualFallbackError{Hint: system.HomebrewManagedWarning(tool.Name)}
	}
	if tool.InstallMethod == update.InstallBinary {
		return false, engramBinaryUpgrade(profile)
	}
	return false, &ManualFallbackError{Hint: fmt.Sprintf(
		"upgrade %q: unsupported install method %q — please update manually. See: https://github.com/Gentleman-Programming/%s",
		tool.Name, tool.InstallMethod, tool.Repo)}
}

// engramBinaryUpgrade installs engram from the channel LSH_CHANNEL selects
// and puts its directory on this process's PATH.
func engramBinaryUpgrade(profile system.PlatformProfile) error {
	channel, err := cli.ResolveInstallChannel("")
	if err != nil {
		fmt.Fprintf(os.Stderr, "WARNING: unrecognized LSH_CHANNEL value (%v); defaulting to stable\n", err)
		channel = cli.ChannelStable
	}

	var binaryPath string
	if channel.IsBeta() {
		if binaryPath, err = engramBetaInstallFn(profile); err != nil {
			return fmt.Errorf("install engram from main (beta): %w", err)
		}
	} else {
		if binaryPath, err = engramDownloadFn(profile); err != nil {
			return fmt.Errorf("download engram binary: %w", err)
		}
	}

	dir := filepath.Dir(binaryPath)
	if err := system.AddToUserPath(dir); err != nil {
		fmt.Fprintf(os.Stderr, "WARNING: could not add %s to PATH: %v\n", dir, err)
	}
	return nil
}
