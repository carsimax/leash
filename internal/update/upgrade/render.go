package upgrade

import (
	"fmt"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/update"
)

// RenderUpgradeReport formats the report as the plain text of `lsh upgrade`.
func RenderUpgradeReport(report UpgradeReport) string {
	var b strings.Builder
	title := "Upgrade"
	if report.DryRun {
		title = "Upgrade (dry-run)"
	}
	b.WriteString(title + "\n=======\n\n")
	b.WriteString("  Upgrades managed tool binaries only.\n")
	b.WriteString("  Agent configs are preserved — no install or sync is performed.\n")
	b.WriteString("  lsh is updated manually: " + update.LshManualUpdateHint + "\n\n")

	if len(report.Results) == 0 {
		b.WriteString("  No upgrades available. All managed tools are up to date.\n")
		return b.String()
	}
	for _, result := range report.Results {
		b.WriteString(renderResultRow(result, report.DryRun))
	}
	b.WriteString("\n")

	if report.BackupID != "" {
		fmt.Fprintf(&b, "  Config backup: %s\n", report.BackupID)
	}
	if report.BackupWarning != "" {
		fmt.Fprintf(&b, "  WARNING: %s\n", report.BackupWarning)
	}
	if report.DryRun {
		b.WriteString(dryRunSummary(report.Results))
	} else {
		b.WriteString(appliedSummary(report.Results))
	}
	return b.String()
}

// renderResultRow formats one result. A status this package does not know
// gets no detail and, as pinned behavior, no line break.
func renderResultRow(result ToolUpgradeResult, dryRun bool) string {
	row := fmt.Sprintf("  %s %-12s", resultIcon(result.Status), result.ToolName)
	transition := fmt.Sprintf("%s → %s", result.OldVersion, result.NewVersion)
	switch result.Status {
	case UpgradeSucceeded:
		return row + "  " + transition + "\n"
	case UpgradeFailed:
		detail := ""
		if result.Err != nil {
			detail = result.Err.Error()
		}
		return row + "  FAILED: " + detail + "\n"
	case UpgradeSkipped:
		switch {
		case result.ManualHint != "":
			return row + "  manual update required: " + result.ManualHint + "\n"
		case dryRun:
			return row + "  " + transition + "  (dry-run)\n"
		default:
			return row + "  skipped\n"
		}
	default:
		return row
	}
}

func resultIcon(status ToolUpgradeStatus) string {
	switch status {
	case UpgradeSucceeded:
		return "[ok]"
	case UpgradeFailed:
		return "[!!]"
	case UpgradeSkipped:
		return "[--]"
	default:
		return "[  ]"
	}
}

func appliedSummary(results []ToolUpgradeResult) string {
	counts := map[ToolUpgradeStatus]int{}
	for _, result := range results {
		counts[result.Status]++
	}
	return fmt.Sprintf("  %d succeeded, %d failed, %d skipped.\n",
		counts[UpgradeSucceeded], counts[UpgradeFailed], counts[UpgradeSkipped])
}

// dryRunSummary separates the skipped tools a real run would upgrade from
// the ones the user has to handle.
func dryRunSummary(results []ToolUpgradeResult) string {
	pending, manual := 0, 0
	for _, result := range results {
		switch {
		case result.Status != UpgradeSkipped:
		case result.ManualHint != "":
			manual++
		default:
			pending++
		}
	}
	var b strings.Builder
	if pending > 0 {
		fmt.Fprintf(&b, "  %d upgrade(s) pending. Run without --dry-run to apply.\n", pending)
	}
	if manual > 0 {
		fmt.Fprintf(&b, "  %d tool(s) require manual attention (see hints above).\n", manual)
	}
	if pending+manual == 0 {
		b.WriteString("  No actionable upgrades found.\n")
	}
	return b.String()
}
