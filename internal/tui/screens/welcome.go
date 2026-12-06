package screens

import (
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/gentleman-programming/gentle-ai/v5/internal/tui/styles"
	"github.com/gentleman-programming/gentle-ai/v5/internal/update"
)

const (
	welcomeKeys = "j/k: navigate • enter: select • q: quit"
	// welcomeFrameColumns is what the frame adds to its text area: two border
	// columns and four padding columns.
	welcomeFrameColumns = 6
)

// WelcomeOptions returns the labels of the welcome menu.
func WelcomeOptions(updateResults []update.UpdateResult, updateCheckDone bool) []string {
	upgrade := "Upgrade tools"
	switch {
	case !updateCheckDone:
	case update.HasUpdates(updateResults):
		upgrade += " ★"
	default:
		upgrade += " (up to date)"
	}
	return []string{
		"Start installation",
		upgrade,
		"Sync configs",
		"Upgrade + Sync",
		"Configure models",
		"Manage backups",
		"Reset review store",
		"Receipt-Driven Development",
		"Managed uninstall",
		"Quit",
	}
}

// RenderWelcome renders the welcome screen without a size limit.
func RenderWelcome(cursor int, version string, updateBanner string,
	updateResults []update.UpdateResult, updateCheckDone bool) string {
	return RenderWelcomeWithWidth(cursor, version, updateBanner, updateResults, updateCheckDone, 0)
}

// RenderWelcomeWithWidth renders the welcome screen for a terminal width.
func RenderWelcomeWithWidth(cursor int, version string, updateBanner string,
	updateResults []update.UpdateResult, updateCheckDone bool, width int) string {
	return RenderWelcomeWithViewport(cursor, version, updateBanner, updateResults, updateCheckDone, width, 0)
}

// RenderWelcomeWithViewport renders the richest welcome view that fits the
// terminal: framed menu, bare menu, or a single action with key hints. A
// width or height of zero or less is unknown and limits nothing.
func RenderWelcomeWithViewport(cursor int, version string, updateBanner string,
	updateResults []update.UpdateResult, updateCheckDone bool, width int, height int) string {
	if width == 1 || width == 2 {
		return welcomeMinimum(cursor, width, height)
	}
	options := WelcomeOptions(updateResults, updateCheckDone)
	if full := welcomeFull(options, cursor, version, updateBanner, width); welcomeFits(full, width, height) {
		return full
	}
	if compact := welcomeCompact(options, cursor, width); welcomeFits(compact, width, height) {
		return compact
	}
	return welcomeMinimum(cursor, width, height)
}

func welcomeFits(view string, width, height int) bool {
	if width > 0 && lipgloss.Width(view) > width {
		return false
	}
	return height <= 0 || lipgloss.Height(view) <= height
}

func welcomeFull(options []string, cursor int, version, updateBanner string, width int) string {
	var content rows
	content.add(styles.SubtextStyle.Render(styles.Tagline(version)))
	if updateBanner != "" {
		banner := updateBanner
		if width > welcomeFrameColumns {
			banner = wrapWelcomeBanner(banner, width-welcomeFrameColumns)
		}
		content.add(styles.WarningStyle.Render(banner))
	}
	content.add(styles.HeadingStyle.Render("Menu"))
	content.add(optionRows(options, cursor)...)
	content.add(styles.HelpStyle.Render(welcomeKeys))

	if width <= 0 {
		return styles.FrameStyle.Render(content.String())
	}
	return styles.FrameStyle.Width(width - 2).Render(content.String())
}

func welcomeCompact(options []string, cursor int, width int) string {
	var view rows
	if width <= 0 {
		view.add(styles.HeadingStyle.Render("Menu"))
		view.add(optionRows(options, cursor)...)
		view.add(styles.HelpStyle.Render(welcomeKeys))
		return view.String()
	}
	view.add(styles.HeadingStyle.Render(welcomeWrapped("Menu", width)))
	for i, option := range options {
		prefix, style := "  ", styles.UnselectedStyle
		if i == cursor {
			prefix, style = styles.Cursor, styles.SelectedStyle
		}
		for _, line := range wrapPlainLine(prefix+option, width) {
			view.add(style.Render(line))
		}
	}
	view.add(styles.HelpStyle.Render(welcomeWrapped(welcomeKeys, width)))
	return view.String()
}

func welcomeMinimum(cursor, width, height int) string {
	fitsWidth := func(text string) bool { return width <= 0 || lipgloss.Width(text) <= width }
	wrap := func(text string) []string {
		if width <= 0 {
			return []string{text}
		}
		return wrapPlainLine(text, width)
	}

	label := "Start installation"
	if !fitsWidth(label) {
		label = "Go"
	}
	if !fitsWidth(label) {
		label = ">"
	}
	primary, hints := wrap(label), wrap(welcomeKeys)
	if height > 0 && len(primary)+len(hints) > height {
		short := "j/k, enter, q"
		if !fitsWidth(short) {
			short = "q"
		}
		hints = wrap(short)
	}
	if height > 0 {
		primary = primary[:min(len(primary), height)]
		hints = hints[:min(len(hints), height-len(primary))]
	}

	style := styles.UnselectedStyle
	if cursor == 0 {
		style = styles.SelectedStyle
	}
	view := style.Render(strings.Join(primary, "\n"))
	if len(hints) > 0 {
		view += "\n" + styles.HelpStyle.Render(strings.Join(hints, "\n"))
	}
	return view
}

// welcomeWrapped wraps one line to width and joins the rows again.
func welcomeWrapped(text string, width int) string {
	return strings.Join(wrapPlainLine(text, width), "\n")
}

// wrapWelcomeBanner wraps every line of text to width. A width of zero or
// less leaves the text as it is.
func wrapWelcomeBanner(text string, width int) string {
	if width <= 0 {
		return text
	}
	var wrapped []string
	for _, line := range strings.Split(text, "\n") {
		wrapped = append(wrapped, wrapPlainLine(line, width)...)
	}
	return strings.Join(wrapped, "\n")
}
