package screens

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/gentleman-programming/gentle-ai/v5/internal/tui/styles"
	"github.com/gentleman-programming/gentle-ai/v5/internal/update"
	"github.com/gentleman-programming/gentle-ai/v5/internal/update/upgrade"
)

const (
	allUpToDate = "✓ All tools are up to date"
	// Indents of a manual hint: its text, and the command after its colon.
	hintIndent        = 5
	hintCommandIndent = 7
)

var spinnerGlyphs = [...]string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// SpinnerChar returns the spinner glyph of an animation frame.
func SpinnerChar(frame int) string {
	n := len(spinnerGlyphs)
	return spinnerGlyphs[(frame%n+n)%n]
}

// RenderUpgrade renders the upgrade screen without a width limit.
func RenderUpgrade(results []update.UpdateResult, report *upgrade.UpgradeReport, upgradeErr error,
	operationRunning bool, updateCheckDone bool, cursor int, spinnerFrame int) string {
	return RenderUpgradeWithWidth(results, report, upgradeErr, operationRunning, updateCheckDone, cursor, spinnerFrame, 0)
}

// RenderUpgradeWithWidth renders the upgrade screen: progress, the upgrade
// report, an error, or the list of tools. The cursor is not used.
func RenderUpgradeWithWidth(results []update.UpdateResult, report *upgrade.UpgradeReport, upgradeErr error,
	operationRunning bool, updateCheckDone bool, _ int, spinnerFrame int, width int) string {
	var view rows
	view.add(styles.TitleStyle.Render("Upgrade Tools"), "")
	switch {
	case operationRunning && report == nil:
		view.add(spinnerRow(spinnerFrame, "Upgrading tools..."), "", styles.HelpStyle.Render("Please wait..."))
	case !updateCheckDone:
		view.add(spinnerRow(spinnerFrame, "Checking for updates..."), "", styles.HelpStyle.Render("Fetching latest version info..."))
	case report != nil:
		view.add(upgradeReportRows(*report, width)...)
	case upgradeErr != nil:
		view.add(
			styles.ErrorStyle.Render("✗ Upgrade failed: "+upgradeErr.Error()),
			"",
			styles.HelpStyle.Render(returnKeys),
		)
	default:
		view.add(upgradeToolRows(results)...)
	}
	return view.String()
}

func upgradeToolRows(results []update.UpdateResult) []string {
	var out []string
	for _, result := range results {
		out = append(out, upgradeToolRow(result))
	}
	if update.HasUpdates(results) {
		return append(out,
			"",
			styles.HeadingStyle.Render("Press enter to upgrade all"),
			"",
			styles.HelpStyle.Render("enter: upgrade • esc: back • q: quit"),
		)
	}
	return append(out,
		"",
		styles.SuccessStyle.Render(allUpToDate),
		"",
		styles.HelpStyle.Render("esc: back • q: quit"),
	)
}

func upgradeToolRow(result update.UpdateResult) string {
	name := result.Tool.Name
	switch result.Status {
	case update.UpdateAvailable:
		return availableUpdateRow(result)
	case update.UpToDate:
		row := "  " + styles.SelectedStyle.Render(name) + "  " + styles.SuccessStyle.Render("✓ up to date")
		if result.InstalledVersion != "" {
			row += "  " + styles.SubtextStyle.Render(result.InstalledVersion)
		}
		return row
	case update.NotInstalled:
		return mutedToolRow(name, "(not installed)")
	case update.DevBuild:
		return mutedToolRow(name, "(dev build — skip)")
	default:
		return mutedToolRow(name, "(unknown)")
	}
}

// availableUpdateRow renders a tool with its installed and latest versions.
func availableUpdateRow(result update.UpdateResult) string {
	return "  " + styles.WarningStyle.Render("↑") + "  " + result.Tool.Name + "  " +
		styles.SubtextStyle.Render(result.InstalledVersion) + " → " + styles.SuccessStyle.Render(result.LatestVersion)
}

func mutedToolRow(name, note string) string {
	return "  " + styles.SubtextStyle.Render(name+"  "+styles.SubtextStyle.Render(note))
}

func upgradeReportRows(report upgrade.UpgradeReport, width int) []string {
	if len(report.Results) == 0 {
		return []string{
			"  " + styles.SuccessStyle.Render(allUpToDate),
			"",
			styles.HelpStyle.Render(returnKeys),
		}
	}
	out, tally := upgradeResultRows(report.Results, width, func(name string) string {
		return styles.SubtextStyle.Render(name + "  " + styles.SubtextStyle.Render("(skipped)"))
	})
	// The summary row is kept, empty, when no result was counted.
	summary := ""
	if tally.any() {
		summary = styles.HeadingStyle.Render("Summary: ") + tally.summary()
	}
	out = append(out, "", summary)
	if report.BackupWarning != "" {
		out = append(out, styles.WarningStyle.Render("⚠ Backup warning: "+report.BackupWarning))
	}
	return append(out, "", styles.HelpStyle.Render(returnKeys))
}

// upgradeTally counts the results of an upgrade by outcome.
type upgradeTally struct {
	upgraded, failed, skipped int
}

func (t upgradeTally) any() bool { return t.upgraded+t.failed+t.skipped > 0 }

// summary lists the outcomes that occurred, separated by two spaces.
func (t upgradeTally) summary() string {
	var parts []string
	if t.upgraded > 0 {
		parts = append(parts, styles.SuccessStyle.Render(fmt.Sprintf("%d upgraded", t.upgraded)))
	}
	if t.failed > 0 {
		parts = append(parts, styles.ErrorStyle.Render(fmt.Sprintf("%d failed", t.failed)))
	}
	if t.skipped > 0 {
		parts = append(parts, styles.SubtextStyle.Render(fmt.Sprintf("%d skipped", t.skipped)))
	}
	return strings.Join(parts, "  ")
}

// upgradeResultRows renders one block per upgrade result and counts the
// outcomes. A result with an unknown status is an empty row and is not
// counted. skippedLabel renders the name part of a skipped tool's row.
func upgradeResultRows(results []upgrade.ToolUpgradeResult, width int, skippedLabel func(name string) string) ([]string, upgradeTally) {
	var out []string
	var tally upgradeTally
	for _, result := range results {
		switch result.Status {
		case upgrade.UpgradeSucceeded:
			tally.upgraded++
			out = append(out, "  "+styles.SuccessStyle.Render("✓")+"  "+result.ToolName+"  "+
				styles.SubtextStyle.Render(result.OldVersion)+" → "+styles.SuccessStyle.Render(result.NewVersion))
		case upgrade.UpgradeFailed:
			tally.failed++
			out = append(out, "  "+styles.ErrorStyle.Render("✗")+"  "+styles.ErrorStyle.Render(result.ToolName))
			if result.Err != nil {
				out = append(out, "     "+styles.SubtextStyle.Render(result.Err.Error()))
			}
		case upgrade.UpgradeSkipped:
			tally.skipped++
			out = append(out, "  "+styles.SubtextStyle.Render("-")+"  "+skippedLabel(result.ToolName))
			if result.ManualHint != "" {
				out = append(out, manualHintRows(result.ManualHint, width)...)
			}
		default:
			out = append(out, "")
		}
	}
	return out, tally
}

// manualHintRows lays a manual hint out under its tool. A hint too long for
// the width is split after its first ": " so the command starts its own,
// deeper indented rows.
func manualHintRows(hint string, width int) []string {
	room := width - hintIndent
	label, command, hasCommand := strings.Cut(hint, ": ")
	if !hasCommand || room <= 0 || utf8.RuneCountInString(hint) <= room {
		return indentedHintRows(hint, hintIndent, width)
	}
	return append(indentedHintRows(label+":", hintIndent, width), indentedHintRows(command, hintCommandIndent, width)...)
}

func indentedHintRows(text string, indent, width int) []string {
	prefix := strings.Repeat(" ", indent)
	if width <= 0 || width-indent <= 0 {
		return []string{prefix + styles.SubtextStyle.Render(text)}
	}
	var out []string
	for _, line := range wrapPlainLine(text, width-indent) {
		out = append(out, prefix+styles.SubtextStyle.Render(line))
	}
	return out
}
