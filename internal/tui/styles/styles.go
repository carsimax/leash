package styles

import "github.com/charmbracelet/lipgloss"

// Claude palette, adaptive to light and dark terminal backgrounds.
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

// Cursor is the prefix used for the currently focused item.
const Cursor = "▸ "

// Tagline returns the welcome screen title: the version, prefixed with "v"
// when it is a bare number (e.g. "1.2.3" -> "v1.2.3"; "dev" stays "dev").
func Tagline(version string) string {
	if version != "" && version[0] >= '0' && version[0] <= '9' {
		return "v" + version
	}
	return version
}

// Pre-built reusable styles.
var (
	TitleStyle = lipgloss.NewStyle().
			Foreground(ColorLavender).
			Bold(true)

	HeadingStyle = lipgloss.NewStyle().
			Foreground(ColorMauve).
			Bold(true)

	HelpStyle = lipgloss.NewStyle().
			Foreground(ColorSubtext)

	SubtextStyle = lipgloss.NewStyle().
			Foreground(ColorSubtext)

	SelectedStyle = lipgloss.NewStyle().
			Foreground(ColorLavender).
			Bold(true)

	UnselectedStyle = lipgloss.NewStyle().
			Foreground(ColorText)

	SuccessStyle = lipgloss.NewStyle().
			Foreground(ColorGreen)

	ErrorStyle = lipgloss.NewStyle().
			Foreground(ColorRed)

	WarningStyle = lipgloss.NewStyle().
			Foreground(ColorYellow)

	FrameStyle = lipgloss.NewStyle().
			Border(lipgloss.DoubleBorder()).
			BorderForeground(ColorLavender).
			Padding(1, 2)

	PanelStyle = lipgloss.NewStyle().
			Border(lipgloss.NormalBorder()).
			BorderForeground(ColorOverlay).
			Padding(0, 1)

	ProgressFilled = lipgloss.NewStyle().
			Foreground(ColorGreen)

	ProgressEmpty = lipgloss.NewStyle().
			Foreground(ColorOverlay)

	PercentStyle = lipgloss.NewStyle().
			Foreground(ColorPeach).
			Bold(true)
)
