package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/cli"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
	"github.com/gentleman-programming/gentle-ai/v5/internal/update"
	"github.com/gentleman-programming/gentle-ai/v5/internal/update/upgrade"
)

// Seams that tests replace.
var (
	updateCheckAll            = update.CheckAll
	updateCheckFiltered       = update.CheckFiltered
	upgradeExecute            = upgrade.Execute
	upgradeExecuteWithOptions = upgrade.ExecuteWithOptions
)

// runUpdate checks every managed tool and prints the result table.
func runUpdate(ctx context.Context, currentVersion string, profile system.PlatformProfile, stdout io.Writer) error {
	results := updateCheckAll(ctx, currentVersion, profile)
	fmt.Fprint(stdout, update.RenderCLI(results))
	return checkError(results)
}

// runUpgrade checks the selected tools once, then applies the upgrades once.
func runUpgrade(ctx context.Context, args upgradeArgs, detection system.DetectionResult, stdout io.Writer) error {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("resolve home directory: %w", err)
	}
	profile := cli.ResolveInstallProfile(detection)

	spinner := upgrade.NewSpinner(stdout, "Checking for updates")
	results := updateCheckFiltered(ctx, Version, profile, args.toolFilter)
	checksFailed := update.HasCheckFailures(results)
	spinner.Finish(!checksFailed)

	if checksFailed {
		fmt.Fprint(stdout, update.RenderCLI(results))
	}
	if err := checkError(results); err != nil {
		return err
	}

	report := upgradeExecuteWithOptions(ctx, results, profile, homeDir, args.dryRun, upgrade.ExecuteOptions{
		Progress:          stdout,
		BackupDiagnostics: stdout,
		SkipBackup:        args.noBackup,
	})
	fmt.Fprint(stdout, upgrade.RenderUpgradeReport(report))
	return upgradeFailures(report)
}

// checkError is an error only when every check failed: one failed tool does
// not invalidate the others.
func checkError(results []update.UpdateResult) error {
	failed := update.CheckFailures(results)
	if len(failed) == 0 || len(failed) < len(results) {
		return nil
	}
	return fmt.Errorf("update check failed for: %s", strings.Join(failed, ", "))
}

// upgradeFailures joins one error per tool whose upgrade failed.
func upgradeFailures(report upgrade.UpgradeReport) error {
	var failures []error
	for _, result := range report.Results {
		if result.Status == upgrade.UpgradeFailed && result.Err != nil {
			failures = append(failures, fmt.Errorf("upgrade failed for %q: %w", result.ToolName, result.Err))
		}
	}
	return errors.Join(failures...)
}
