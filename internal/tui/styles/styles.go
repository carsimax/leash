// Package styles holds the colour palette and the shared text and box styles
// of the TUI screens.
package styles

import "github.com/charmbracelet/lipgloss"

// Palette. The names are historical slots, not colour descriptions.
var (
	ColorBase     = lipgloss.AdaptiveColor{Dark: "#6B675E", Light: "#B1ADA1"}
	ColorSurface  = lipgloss.AdaptiveColor{Dark: "#6B675E", Light: "#B1ADA1"}
	ColorOverlay  = lipgloss.AdaptiveColor{Dark: "#6B675E", Light: "#B1ADA1"}
	ColorText     = lipgloss.AdaptiveColor{Dark: "#F4F3EE", Light: "#1F1E1D"}
	ColorSubtext  = lipgloss.AdaptiveColor{Dark: "#B1ADA1", Light: "#6B675E"}
	ColorLavender = lipgloss.AdaptiveColor{Dark: "#C15F3C", Light: "#C15F3C"}
	ColorGreen    = lipgloss.AdaptiveColor{Dark: "#8FB573", Light: "#4E7A3A"}
	ColorPeach    = lipgloss.AdaptiveColor{Dark: "#D97757", Light: "#A84F31"}
	ColorRed      = lipgloss.AdaptiveColor{Dark: "#E07A5F", Light: "#B23A2E"}
	ColorBlue     = lipgloss.AdaptiveColor{Dark: "#8FA8C8", Light: "#3E5F8A"}
	ColorMauve    = lipgloss.AdaptiveColor{Dark: "#D97757", Light: "#A84F31"}
	ColorYellow   = lipgloss.AdaptiveColor{Dark: "#E9B872", Light: "#9A6A12"}
	ColorTeal     = lipgloss.AdaptiveColor{Dark: "#8FB573", Light: "#4E7A3A"}
)

// Cursor prefixes the focused list item.
const Cursor = "▸ "

// Tagline returns the welcome title for a version: numeric versions get a
// "v" prefix, anything else is shown as given.
func Tagline(version string) string {
	if version != "" && version[0] >= '0' && version[0] <= '9' {
		return "v" + version
	}
	return version
}

// Text styles.
var (
	TitleStyle      = bold(ColorLavender)
	HeadingStyle    = bold(ColorMauve)
	HelpStyle       = plain(ColorSubtext)
	SubtextStyle    = plain(ColorSubtext)
	SelectedStyle   = bold(ColorLavender)
	UnselectedStyle = plain(ColorText)
	SuccessStyle    = plain(ColorGreen)
	ErrorStyle      = plain(ColorRed)
	WarningStyle    = plain(ColorYellow)
	ProgressFilled  = plain(ColorGreen)
	ProgressEmpty   = plain(ColorOverlay)
	PercentStyle    = bold(ColorPeach)
)

// Box styles.
var (
	FrameStyle = lipgloss.NewStyle().
			Border(lipgloss.DoubleBorder()).
			BorderForeground(ColorLavender).
			Padding(1, 2)
	PanelStyle = lipgloss.NewStyle().
			Border(lipgloss.NormalBorder()).
			BorderForeground(ColorOverlay).
			Padding(0, 1)
)

func plain(color lipgloss.AdaptiveColor) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(color)
}

func bold(color lipgloss.AdaptiveColor) lipgloss.Style {
	return plain(color).Bold(true)
}
