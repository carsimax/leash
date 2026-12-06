package screens

import (
	"fmt"

	"github.com/gentleman-programming/gentle-ai/v5/internal/tui/styles"
)

// maxFilesToShow is the most rows a changed-file list shows.
const maxFilesToShow = 15

// RenderSync renders the sync screen: progress, the result of a finished run
// or the confirmation. Only the first manualActions list is read.
func RenderSync(files []string, syncErr error, operationRunning bool, hasSyncRun bool, spinnerFrame int,
	manualActions ...[]string) string {
	var view rows
	view.add(styles.TitleStyle.Render("Sync Configurations"), "")
	switch {
	case operationRunning:
		view.add(spinnerRow(spinnerFrame, "Syncing configurations..."), "", styles.HelpStyle.Render("Please wait..."))
	case hasSyncRun:
		view.add(syncResultRows(files, syncErr)...)
		if syncErr == nil && len(manualActions) > 0 {
			view.add(syncManualActionRows(manualActions[0])...)
		}
	default:
		view.add(
			styles.UnselectedStyle.Render("Sync will re-apply your dotfile configurations"),
			styles.UnselectedStyle.Render("to all detected AI agents on this machine."),
			"",
			styles.SubtextStyle.Render("This operation:"),
			styles.SubtextStyle.Render("  • Reads your current agent selections"),
			styles.SubtextStyle.Render("  • Re-writes agent config files from templates"),
			styles.SubtextStyle.Render("  • Does not modify your global dotfiles"),
			"",
			styles.HeadingStyle.Render("Press enter to sync"),
			"",
			styles.HelpStyle.Render("enter: confirm • esc: back • q: quit"),
		)
	}
	return view.String()
}

func syncResultRows(files []string, syncErr error) []string {
	keys := styles.HelpStyle.Render(returnKeys)
	switch {
	case syncErr != nil:
		return []string{
			styles.ErrorStyle.Render("✗ Sync failed"),
			"",
			styles.SubtextStyle.Render(syncErr.Error()),
			"",
			styles.HelpStyle.Render("Check your configuration and try again."),
			"",
			keys,
		}
	case len(files) == 0:
		return []string{
			styles.SuccessStyle.Render("✓ Sync complete"),
			"",
			styles.SubtextStyle.Render("No agents detected or no files needed updating."),
			"",
			keys,
		}
	}
	out := []string{
		styles.SuccessStyle.Render("✓ Sync complete"),
		"",
		styles.HeadingStyle.Render(fileCount(files)) + " " + styles.UnselectedStyle.Render("synchronized"),
	}
	out = append(out, changedFileRows(files)...)
	return append(out, "", "", keys)
}

// syncManualActionRows follows the key hints, which is where the screen has
// always put them.
func syncManualActionRows(actions []string) []string {
	if len(actions) == 0 {
		return nil
	}
	out := []string{"", styles.WarningStyle.Render("Manual actions required:")}
	for _, action := range actions {
		out = append(out, "- "+action)
	}
	return out
}

// changedFileRows lists up to maxFilesToShow files and then how many were
// left out.
func changedFileRows(files []string) []string {
	shown := files[:min(len(files), maxFilesToShow)]
	out := make([]string, 0, len(shown)+1)
	for _, file := range shown {
		out = append(out, styles.SubtextStyle.Render("  - "+file))
	}
	if hidden := len(files) - len(shown); hidden > 0 {
		out = append(out, styles.SubtextStyle.Render(fmt.Sprintf("  ...and %d more", hidden)))
	}
	return out
}
