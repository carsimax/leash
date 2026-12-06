package screens

import (
	"fmt"

	"github.com/gentleman-programming/gentle-ai/v5/internal/tui/styles"
	"github.com/gentleman-programming/gentle-ai/v5/internal/update"
	"github.com/gentleman-programming/gentle-ai/v5/internal/update/upgrade"
)

// RenderUpgradeSync renders the upgrade-and-sync screen without a width
// limit.
func RenderUpgradeSync(results []update.UpdateResult, upgradeReport *upgrade.UpgradeReport, syncFiles []string,
	upgradeErr error, syncErr error, operationRunning bool, updateCheckDone bool, cursor int, spinnerFrame int) string {
	return RenderUpgradeSyncWithWidth(results, upgradeReport, syncFiles, upgradeErr, syncErr,
		operationRunning, updateCheckDone, cursor, spinnerFrame, 0)
}

// RenderUpgradeSyncWithWidth renders the upgrade-and-sync screen: progress of
// either phase, the combined result, or the confirmation. The cursor is not
// used.
func RenderUpgradeSyncWithWidth(results []update.UpdateResult, upgradeReport *upgrade.UpgradeReport, syncFiles []string,
	upgradeErr error, syncErr error, operationRunning bool, updateCheckDone bool, _ int, spinnerFrame int, width int) string {
	upgradeEnded := upgradeReport != nil || upgradeErr != nil
	wait := styles.HelpStyle.Render("Please wait...")

	var view rows
	view.add(styles.TitleStyle.Render("Upgrade + Sync"), "")
	switch {
	case operationRunning && !upgradeEnded:
		detail := "Upgrading tools..."
		if !updateCheckDone {
			detail = "Checking for updates..."
		}
		view.add(spinnerRow(spinnerFrame, detail), "", wait)
	case operationRunning:
		outcome := styles.SuccessStyle.Render("✓ Upgrade complete")
		if upgradeErr != nil {
			outcome = styles.ErrorStyle.Render("✗ Upgrade failed")
		}
		view.add(outcome, "", spinnerRow(spinnerFrame, "Syncing configurations..."), "", wait)
	case upgradeEnded:
		view.add(styles.HeadingStyle.Render("Upgrade Results"), "")
		view.add(combinedUpgradeRows(upgradeReport, upgradeErr, width)...)
		view.add("", styles.HeadingStyle.Render("Sync Results"), "")
		view.add(combinedSyncRows(syncFiles, syncErr)...)
		view.add("", styles.HelpStyle.Render(returnKeys))
	case !updateCheckDone:
		view.add(
			spinnerRow(spinnerFrame, "Checking for updates..."),
			"",
			styles.HelpStyle.Render("Waiting for version check to complete..."),
		)
	default:
		view.add(upgradeSyncConfirmRows(results)...)
	}
	return view.String()
}

func upgradeSyncConfirmRows(results []update.UpdateResult) []string {
	step := func(number, name, detail string) []string {
		return []string{
			"  " + styles.WarningStyle.Render(number) + " " + styles.HeadingStyle.Render(name),
			"     " + styles.SubtextStyle.Render(detail),
			"",
		}
	}
	out := []string{styles.UnselectedStyle.Render("This will perform two operations in sequence:"), ""}
	out = append(out, step("1.", "Upgrade tools", "Updates lsh and engram to latest versions")...)
	out = append(out, step("2.", "Sync configurations", "Re-applies dotfile configs to all detected agents")...)
	if len(results) > 0 {
		note := styles.SubtextStyle.Render("All tools are already up to date (sync will still run)")
		if update.HasUpdates(results) {
			note = styles.WarningStyle.Render("Updates available — tools will be upgraded")
		}
		out = append(out, note, "")
	}
	return append(out,
		styles.HeadingStyle.Render("Press enter to begin"),
		"",
		styles.HelpStyle.Render("enter: confirm • esc: back • q: quit"),
	)
}

// combinedUpgradeRows is the upgrade half of the combined result. An error
// hides the report.
func combinedUpgradeRows(report *upgrade.UpgradeReport, upgradeErr error, width int) []string {
	if upgradeErr != nil {
		return []string{styles.ErrorStyle.Render("✗ Upgrade failed: " + upgradeErr.Error())}
	}
	var out []string
	if len(report.Results) == 0 {
		out = append(out, "  "+styles.SuccessStyle.Render(allUpToDate))
	}
	blocks, tally := upgradeResultRows(report.Results, width, func(name string) string {
		return styles.SubtextStyle.Render(name + " (skipped)")
	})
	out = append(out, blocks...)
	if tally.any() {
		out = append(out, "  "+tally.summary())
	}
	if report.BackupWarning != "" {
		out = append(out, "  "+styles.WarningStyle.Render("⚠ "+report.BackupWarning))
	}
	return out
}

// combinedSyncRows is the sync half of the combined result.
func combinedSyncRows(files []string, syncErr error) []string {
	switch {
	case syncErr != nil:
		return []string{"  " + styles.ErrorStyle.Render("✗ Sync failed: "+syncErr.Error())}
	case len(files) == 0:
		return []string{"  " + styles.SubtextStyle.Render("No files needed updating")}
	}
	out := []string{"  " + styles.SuccessStyle.Render("✓") + "  " + styles.HeadingStyle.Render(fileCount(files)) + " synchronized"}
	out = append(out, changedFileRows(files)...)
	return append(out, "")
}

func fileCount(files []string) string {
	return fmt.Sprintf("%d file(s)", len(files))
}
