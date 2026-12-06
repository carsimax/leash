package screens

import (
	"fmt"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
	"github.com/gentleman-programming/gentle-ai/v5/internal/tui/styles"
)

const resetBackKeys = "enter: back • esc: back"

// ReviewStoreResetConfirmOptions returns the actions of the reset
// confirmation: only Back when nothing can be deleted from this screen.
func ReviewStoreResetConfirmOptions(report reviewtransaction.StoreResetReport, surveyErr error) []string {
	if surveyErr != nil || len(report.InFlight) > 0 || len(presentEntries(report.Removable)) == 0 {
		return []string{"Back"}
	}
	return []string{"Delete permanently", "Cancel"}
}

// ReviewStoreResetConfirmOptionCount returns the number of those actions.
func ReviewStoreResetConfirmOptionCount(report reviewtransaction.StoreResetReport, surveyErr error) int {
	return len(ReviewStoreResetConfirmOptions(report, surveyErr))
}

// ReviewStoreResetConfirmDefaultCursor returns where the cursor starts: on
// Cancel when deleting is offered.
func ReviewStoreResetConfirmDefaultCursor(report reviewtransaction.StoreResetReport, surveyErr error) int {
	if ReviewStoreResetConfirmOptionCount(report, surveyErr) == 2 {
		return 1
	}
	return 0
}

// ReviewStoreResetBytes formats a size with a binary unit up to TB.
func ReviewStoreResetBytes(bytes int64) string {
	if bytes < 1024 {
		return fmt.Sprintf("%d B", bytes)
	}
	units := [...]string{"KB", "MB", "GB", "TB"}
	value, unit := float64(bytes)/1024, 0
	for value >= 1024 && unit < len(units)-1 {
		value /= 1024
		unit++
	}
	return fmt.Sprintf("%.1f %s", value, units[unit])
}

func presentEntries(entries []reviewtransaction.StoreResetEntry) []reviewtransaction.StoreResetEntry {
	var present []reviewtransaction.StoreResetEntry
	for _, entry := range entries {
		if entry.Present {
			present = append(present, entry)
		}
	}
	return present
}

// RenderReviewStoreResetConfirm renders the survey of the review store and
// asks before deleting it.
func RenderReviewStoreResetConfirm(report reviewtransaction.StoreResetReport, surveyErr error, cursor int) string {
	options := optionRows(ReviewStoreResetConfirmOptions(report, surveyErr), cursor)
	backKeys := styles.HelpStyle.Render(resetBackKeys)

	var view rows
	view.add(styles.TitleStyle.Render("Reset Review Store"), "")
	if surveyErr != nil {
		view.add(
			styles.ErrorStyle.Render("✗ Could not read the review store"),
			"",
			styles.ErrorStyle.Render("  "+surveyErr.Error()),
			"",
		)
		view.add(options...)
		view.add("", backKeys)
		return view.String()
	}

	view.add(styles.HeadingStyle.Render("Store: ")+styles.SelectedStyle.Render(report.StoreRoot), "")
	removable := presentEntries(report.Removable)
	if len(removable) == 0 {
		view.add(styles.SuccessStyle.Render("This clone holds no review lineage state. Nothing to remove."), "")
		view.add(options...)
		view.add("", backKeys)
		return view.String()
	}

	var total int64
	view.add(styles.HeadingStyle.Render("Would remove:"))
	for _, entry := range removable {
		total += entry.Bytes
		view.add(styles.UnselectedStyle.Render(
			fmt.Sprintf("  %-32s %6d files  %10s", entry.Name, entry.Files, ReviewStoreResetBytes(entry.Bytes))))
	}
	view.add(styles.SubtextStyle.Render(fmt.Sprintf("  %-32s %19s", "total", ReviewStoreResetBytes(total))), "")

	if preserved := presentEntries(report.Preserved); len(preserved) > 0 {
		view.add(styles.HeadingStyle.Render("Preserved:"))
		for _, entry := range preserved {
			view.add(styles.SubtextStyle.Render(
				fmt.Sprintf("  %-32s %10s  %s", entry.Name, ReviewStoreResetBytes(entry.Bytes), entry.Reason)))
		}
		view.add("")
	}

	if len(report.InFlight) > 0 {
		view.add(resetInFlightRows(report)...)
		view.add(options...)
		view.add("", backKeys)
		return view.String()
	}
	view.add(
		styles.WarningStyle.Render("Permanently delete "+ReviewStoreResetBytes(total)+" of review state for this clone?"),
		styles.WarningStyle.Render("This action cannot be undone. Nothing is copied aside."),
		"",
	)
	view.add(options...)
	view.add("", styles.HelpStyle.Render(listKeys))
	return view.String()
}

// resetInFlightRows names the open reviews that block the reset and the
// command that removes them anyway.
func resetInFlightRows(report reviewtransaction.StoreResetReport) []string {
	out := []string{styles.WarningStyle.Render(
		fmt.Sprintf("%d review(s) have not reached a terminal state:", len(report.InFlight)))}
	for _, lineage := range report.InFlight {
		label := string(lineage.State)
		if lineage.Unreadable != "" {
			label = "unreadable: " + lineage.Unreadable
		}
		out = append(out, styles.WarningStyle.Render("  "+lineage.LineageID+" ("+label+")"))
	}
	return append(out,
		"",
		styles.UnselectedStyle.Render("Finish or abandon them first. To remove them anyway, run:"),
		styles.SelectedStyle.Render("  lsh review store-reset --cwd "+report.Repository+" --confirm --include-in-flight"),
		"",
	)
}

// RenderReviewStoreResetResult renders the outcome of a reset: nothing
// removed, partially removed, or done.
func RenderReviewStoreResetResult(report reviewtransaction.StoreResetReport, err error) string {
	freed := styles.UnselectedStyle.Render(fmt.Sprintf("Freed %s across %d file(s).",
		ReviewStoreResetBytes(report.RemovedBytes), report.RemovedFiles))

	var view rows
	view.add(styles.TitleStyle.Render("Reset Review Store"), "")
	switch {
	case err == nil:
		view.add(
			styles.SuccessStyle.Render("✓ Review store reset"),
			"",
			freed,
			styles.SubtextStyle.Render("The receipt-driven-development kill switch was not changed."),
		)
	case report.RemovedFiles == 0 && len(report.UnrestoredAdminDirs) == 0:
		view.add(
			styles.ErrorStyle.Render("✗ Nothing was removed"),
			"",
			styles.ErrorStyle.Render("  "+err.Error()),
		)
	default:
		view.add(styles.WarningStyle.Render("⚠ Partially removed"), "", freed, "")
		view.add(resetNotRemovedRows(report)...)
		if len(report.UnrestoredAdminDirs) == 0 {
			// The screen has always left one more blank row in this case.
			view.add("")
		}
	}
	view.add("", styles.HelpStyle.Render("enter: back to menu • esc: back"))
	return view.String()
}

// resetNotRemovedRows lists what a partial reset left behind.
func resetNotRemovedRows(report reviewtransaction.StoreResetReport) []string {
	out := []string{styles.HeadingStyle.Render("Not removed:")}
	for _, entry := range report.Removable {
		if entry.Skipped != "" {
			out = append(out, styles.ErrorStyle.Render("  "+entry.Name+": "+entry.Skipped))
		}
	}
	if report.Residue != "" {
		out = append(out,
			"",
			styles.WarningStyle.Render("Staging directory left behind: "+report.Residue),
			styles.SubtextStyle.Render("Those bytes are not reclaimed until it is deleted."),
		)
	}
	if len(report.UnrestoredAdminDirs) > 0 {
		out = append(out, "", styles.ErrorStyle.Render("Worktree registrations moved aside and not put back:"))
		for _, dir := range report.UnrestoredAdminDirs {
			out = append(out,
				styles.ErrorStyle.Render("  "+dir.Original),
				styles.SubtextStyle.Render("    now at "+dir.Staged),
			)
		}
		out = append(out, styles.SubtextStyle.Render("Move each one back before using those candidate views again."))
	}
	return out
}
