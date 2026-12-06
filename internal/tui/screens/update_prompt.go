package screens

import (
	"github.com/gentleman-programming/gentle-ai/v5/internal/tui/styles"
	"github.com/gentleman-programming/gentle-ai/v5/internal/update"
)

// UpdatePromptOptions returns the choices of the start-up update prompt.
func UpdatePromptOptions() []string {
	return []string{"Update now", "View changes", "Keep current version"}
}

// RenderUpdatePrompt renders the start-up update prompt. Only the view that
// offers an update is framed.
func RenderUpdatePrompt(results []update.UpdateResult, cursor int, spinnerFrame int, updateCheckDone bool) string {
	title := styles.TitleStyle.Render("Update Available")
	if !updateCheckDone {
		return rows{
			title,
			"",
			spinnerRow(spinnerFrame, "Checking for updates..."),
			"",
			styles.HelpStyle.Render("Please wait..."),
		}.String()
	}
	if !update.HasUpdates(results) {
		return rows{
			title,
			"",
			styles.SuccessStyle.Render(allUpToDate),
			"",
			styles.HelpStyle.Render("c / enter: continue • q: quit"),
		}.String()
	}

	var content rows
	content.add(title, "", styles.HeadingStyle.Render("New versions available:"), "")
	releaseURL := ""
	for _, result := range results {
		if result.Status != update.UpdateAvailable {
			continue
		}
		content.add(availableUpdateRow(result))
		if releaseURL == "" {
			releaseURL = result.ReleaseURL
		}
	}
	content.add("")
	if releaseURL != "" {
		content.add(styles.SubtextStyle.Render("Release notes: "+releaseURL), "")
	}
	content.add(optionRows(UpdatePromptOptions(), cursor)...)
	content.add("", styles.HelpStyle.Render("↑/↓: move • enter: confirm (default: keep) • u: update • v: view changes • c: keep • q: quit"))
	return styles.FrameStyle.Render(content.String())
}
