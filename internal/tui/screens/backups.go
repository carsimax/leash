package screens

import (
	"github.com/gentleman-programming/gentle-ai/v5/internal/backup"
	"github.com/gentleman-programming/gentle-ai/v5/internal/tui/styles"
)

// BackupMaxVisible is how many backups the list shows at once.
const BackupMaxVisible = 10

const backupResultKeys = "enter: back to backups • esc: back"

// RenderBackups renders the backup list. The caller owns scrolling: the
// window starts at scrollOffset whatever the cursor.
func RenderBackups(backups []backup.Manifest, cursor int, scrollOffset int, pinErr error) string {
	title := styles.TitleStyle.Render("Backup Management")
	if len(backups) == 0 {
		return title + "\n\n" + styles.WarningStyle.Render("No backups found yet.") + "\n\n" +
			renderOptions([]string{"Back"}, 0)
	}

	first := max(scrollOffset, 0)
	end := min(first+BackupMaxVisible, len(backups))

	var view rows
	view.add(title, "")
	if scrollOffset > 0 {
		view.add(styles.SubtextStyle.Render("  ↑ more"))
	}
	for i := first; i < end; i++ {
		view.add(optionRow(backupListEntry(backups[i]), i == cursor))
	}
	if end < len(backups) {
		view.add(styles.SubtextStyle.Render("  ↓ more"))
	}
	view.add("")
	view.add(optionRows([]string{"Back"}, cursor-len(backups))...)
	view.add("", styles.HelpStyle.Render("j/k: navigate • enter: restore • r: rename • d: delete • p: pin/unpin • esc: back"))
	if pinErr != nil {
		view.add(styles.ErrorStyle.Render("pin error: " + pinErr.Error()))
	}
	return view.String()
}

func backupListEntry(manifest backup.Manifest) string {
	detail := manifest.DisplayLabel()
	if manifest.CreatedByVersion != "" {
		detail += "  [v" + manifest.CreatedByVersion + "]"
	}
	if manifest.Description != "" {
		detail += "  — " + manifest.Description
	}
	return manifest.ID + "  (" + detail + ")"
}

// backupIdentity is the two rows naming the backup an action applies to.
func backupIdentity(manifest backup.Manifest) []string {
	return []string{
		styles.HeadingStyle.Render("Backup: ") + styles.SelectedStyle.Render(manifest.ID),
		styles.SubtextStyle.Render(manifest.DisplayLabel()),
	}
}

// RenderRestoreConfirm asks before restoring a backup.
func RenderRestoreConfirm(manifest backup.Manifest, cursor int) string {
	var view rows
	view.add(styles.TitleStyle.Render("Restore Backup"), "")
	view.add(backupIdentity(manifest)...)
	view.add("", styles.WarningStyle.Render("This will overwrite your current configuration."), "")
	view.add(optionRows([]string{"Restore", "Cancel"}, cursor)...)
	view.add("", styles.HelpStyle.Render(listKeys))
	return view.String()
}

// RenderDeleteConfirm asks before deleting a backup.
func RenderDeleteConfirm(manifest backup.Manifest, cursor int) string {
	var view rows
	view.add(styles.TitleStyle.Render("Delete Backup"), "")
	view.add(backupIdentity(manifest)...)
	view.add(
		"",
		styles.WarningStyle.Render("Are you sure you want to permanently delete this backup?"),
		styles.WarningStyle.Render("This action cannot be undone."),
		"",
	)
	view.add(optionRows([]string{"Delete", "Cancel"}, cursor)...)
	view.add("", styles.HelpStyle.Render(listKeys))
	return view.String()
}

// backupResultText holds the wording of one backup action's result screen.
type backupResultText struct {
	title, done, doneLabel, doneNote, failed, failedNote string
}

// RenderRestoreResult renders the outcome of a restore.
func RenderRestoreResult(manifest backup.Manifest, err error) string {
	return backupResult(manifest, err, backupResultText{
		title:      "Restore Result",
		done:       "✓ Restore complete",
		doneLabel:  "Restored: ",
		doneNote:   "Your configuration has been restored from this backup.",
		failed:     "✗ Restore failed",
		failedNote: "Your files were not modified.",
	})
}

// RenderDeleteResult renders the outcome of a delete.
func RenderDeleteResult(manifest backup.Manifest, err error) string {
	return backupResult(manifest, err, backupResultText{
		title:      "Delete Result",
		done:       "✓ Backup deleted",
		doneLabel:  "Deleted: ",
		doneNote:   "The backup has been permanently removed.",
		failed:     "✗ Delete failed",
		failedNote: "The backup directory may still exist.",
	})
}

func backupResult(manifest backup.Manifest, err error, text backupResultText) string {
	var view rows
	view.add(styles.TitleStyle.Render(text.title), "")
	if err != nil {
		view.add(
			styles.ErrorStyle.Render(text.failed),
			"",
			styles.SubtextStyle.Render("Backup: ")+styles.SelectedStyle.Render(manifest.ID),
			"",
			styles.HeadingStyle.Render("Error:"),
			styles.ErrorStyle.Render("  "+err.Error()),
			"",
			styles.SubtextStyle.Render(text.failedNote),
		)
	} else {
		view.add(
			styles.SuccessStyle.Render(text.done),
			"",
			styles.SubtextStyle.Render(text.doneLabel)+styles.SelectedStyle.Render(manifest.ID),
			styles.SubtextStyle.Render(manifest.DisplayLabel()),
			"",
			styles.UnselectedStyle.Render(text.doneNote),
		)
	}
	view.add("", styles.HelpStyle.Render(backupResultKeys))
	return view.String()
}

// RenderRenameBackup renders the description editor of a backup. cursorPos
// counts runes; a position outside the text draws no cursor marker.
func RenderRenameBackup(manifest backup.Manifest, inputText string, cursorPos int) string {
	var view rows
	view.add(styles.TitleStyle.Render("Rename Backup"), "")
	view.add(backupIdentity(manifest)...)
	view.add("")
	if manifest.Description != "" {
		view.add(styles.SubtextStyle.Render("Current description: ")+styles.UnselectedStyle.Render(manifest.Description), "")
	}
	view.add(
		styles.HeadingStyle.Render("New description:"),
		styles.UnselectedStyle.Render("  > ")+inputWithCursor(inputText, cursorPos),
		"",
		styles.HelpStyle.Render("enter: save • esc: cancel • ←/→: move cursor • backspace: delete"),
	)
	return view.String()
}

func inputWithCursor(text string, cursorPos int) string {
	runes := []rune(text)
	if cursorPos < 0 || cursorPos > len(runes) {
		return text
	}
	return string(runes[:cursorPos]) + styles.SelectedStyle.Render("|") + string(runes[cursorPos:])
}
