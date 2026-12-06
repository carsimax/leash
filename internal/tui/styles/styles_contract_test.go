package styles_test

import (
	"reflect"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/gentleman-programming/gentle-ai/v5/internal/tui/styles"
)

func TestContractPalette(t *testing.T) {
	for _, tc := range []struct {
		name        string
		color       lipgloss.AdaptiveColor
		dark, light string
	}{
		{"ColorBase", styles.ColorBase, "#6B675E", "#B1ADA1"},
		{"ColorSurface", styles.ColorSurface, "#6B675E", "#B1ADA1"},
		{"ColorOverlay", styles.ColorOverlay, "#6B675E", "#B1ADA1"},
		{"ColorText", styles.ColorText, "#F4F3EE", "#1F1E1D"},
		{"ColorSubtext", styles.ColorSubtext, "#B1ADA1", "#6B675E"},
		{"ColorLavender", styles.ColorLavender, "#C15F3C", "#C15F3C"},
		{"ColorGreen", styles.ColorGreen, "#8FB573", "#4E7A3A"},
		{"ColorPeach", styles.ColorPeach, "#D97757", "#A84F31"},
		{"ColorRed", styles.ColorRed, "#E07A5F", "#B23A2E"},
		{"ColorBlue", styles.ColorBlue, "#8FA8C8", "#3E5F8A"},
		{"ColorMauve", styles.ColorMauve, "#D97757", "#A84F31"},
		{"ColorYellow", styles.ColorYellow, "#E9B872", "#9A6A12"},
		{"ColorTeal", styles.ColorTeal, "#8FB573", "#4E7A3A"},
	} {
		if tc.color.Dark != tc.dark || tc.color.Light != tc.light {
			t.Errorf("%s = dark %s light %s, want dark %s light %s", tc.name, tc.color.Dark, tc.color.Light, tc.dark, tc.light)
		}
	}
}

func TestContractCursor(t *testing.T) {
	if styles.Cursor != "▸ " {
		t.Fatalf("Cursor = %q, want a small right-pointing triangle and one space", styles.Cursor)
	}
}

func TestContractTagline(t *testing.T) {
	for version, want := range map[string]string{
		"1.2.3":   "v1.2.3",
		"0":       "v0",
		"9-rc1":   "v9-rc1",
		"dev":     "dev",
		"":        "",
		"v1.2.3":  "v1.2.3",
		" 1.2.3":  " 1.2.3",
		"(devel)": "(devel)",
		"١":       "١",
		"1":       "v1",
		"-1":      "-1",
		":":       ":",
		"/":       "/",
	} {
		if got := styles.Tagline(version); got != want {
			t.Errorf("Tagline(%q) = %q, want %q", version, got, want)
		}
	}
}

func TestContractTextStyles(t *testing.T) {
	for _, tc := range []struct {
		name       string
		style      lipgloss.Style
		foreground lipgloss.AdaptiveColor
		bold       bool
	}{
		{"TitleStyle", styles.TitleStyle, styles.ColorLavender, true},
		{"HeadingStyle", styles.HeadingStyle, styles.ColorMauve, true},
		{"HelpStyle", styles.HelpStyle, styles.ColorSubtext, false},
		{"SubtextStyle", styles.SubtextStyle, styles.ColorSubtext, false},
		{"SelectedStyle", styles.SelectedStyle, styles.ColorLavender, true},
		{"UnselectedStyle", styles.UnselectedStyle, styles.ColorText, false},
		{"SuccessStyle", styles.SuccessStyle, styles.ColorGreen, false},
		{"ErrorStyle", styles.ErrorStyle, styles.ColorRed, false},
		{"WarningStyle", styles.WarningStyle, styles.ColorYellow, false},
		{"ProgressFilled", styles.ProgressFilled, styles.ColorGreen, false},
		{"ProgressEmpty", styles.ProgressEmpty, styles.ColorOverlay, false},
		{"PercentStyle", styles.PercentStyle, styles.ColorPeach, true},
	} {
		if got := tc.style.GetForeground(); !reflect.DeepEqual(got, lipgloss.TerminalColor(tc.foreground)) {
			t.Errorf("%s foreground = %v, want %v", tc.name, got, tc.foreground)
		}
		if got := tc.style.GetBold(); got != tc.bold {
			t.Errorf("%s bold = %v, want %v", tc.name, got, tc.bold)
		}
		if _, set := tc.style.GetBackground().(lipgloss.NoColor); !set {
			t.Errorf("%s sets a background", tc.name)
		}
		if tc.style.GetItalic() || tc.style.GetUnderline() || tc.style.GetBorderTopSize() != 0 ||
			tc.style.GetHorizontalPadding() != 0 || tc.style.GetVerticalPadding() != 0 {
			t.Errorf("%s carries decoration beyond colour and weight", tc.name)
		}
	}
}

func TestContractBoxStyles(t *testing.T) {
	for _, tc := range []struct {
		name                     string
		style                    lipgloss.Style
		border                   lipgloss.Border
		color                    lipgloss.AdaptiveColor
		top, right, bottom, left int
	}{
		{"FrameStyle", styles.FrameStyle, lipgloss.DoubleBorder(), styles.ColorLavender, 1, 2, 1, 2},
		{"PanelStyle", styles.PanelStyle, lipgloss.NormalBorder(), styles.ColorOverlay, 0, 1, 0, 1},
	} {
		border, top, right, bottom, left := tc.style.GetBorder()
		if border != tc.border || !top || !right || !bottom || !left {
			t.Errorf("%s border = %+v sides %v %v %v %v", tc.name, border, top, right, bottom, left)
		}
		for side, got := range map[string]lipgloss.TerminalColor{
			"top": tc.style.GetBorderTopForeground(), "right": tc.style.GetBorderRightForeground(),
			"bottom": tc.style.GetBorderBottomForeground(), "left": tc.style.GetBorderLeftForeground(),
		} {
			if !reflect.DeepEqual(got, lipgloss.TerminalColor(tc.color)) {
				t.Errorf("%s %s border colour = %v, want %v", tc.name, side, got, tc.color)
			}
		}
		pt, pr, pb, pl := tc.style.GetPadding()
		if pt != tc.top || pr != tc.right || pb != tc.bottom || pl != tc.left {
			t.Errorf("%s padding = %d %d %d %d, want %d %d %d %d", tc.name, pt, pr, pb, pl, tc.top, tc.right, tc.bottom, tc.left)
		}
		if _, unset := tc.style.GetForeground().(lipgloss.NoColor); !unset || tc.style.GetBold() {
			t.Errorf("%s sets a text colour or weight", tc.name)
		}
	}
}
