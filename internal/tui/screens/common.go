// Package screens renders the text of each TUI screen from plain state.
package screens

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/rivo/uniseg"

	"github.com/gentleman-programming/gentle-ai/v5/internal/tui/styles"
)

// Key-hint texts shared by several screens.
const (
	listKeys   = "j/k: navigate • enter: select • esc: back"
	returnKeys = "enter: return • esc: back • q: quit"
)

// rows collects the rows of a screen in display order.
type rows []string

func (r *rows) add(lines ...string) { *r = append(*r, lines...) }

// addBlock adds text that ends its own last row with a line feed, the form
// renderCheckbox returns.
func (r *rows) addBlock(block string) { r.add(strings.TrimSuffix(block, "\n")) }

// String joins the rows with line feeds, without a trailing one.
func (r rows) String() string { return strings.Join(r, "\n") }

// optionRow renders one list entry, marked when it is focused.
func optionRow(label string, focused bool) string {
	if focused {
		return styles.SelectedStyle.Render(styles.Cursor + label)
	}
	return styles.UnselectedStyle.Render("  " + label)
}

// optionRows renders one row per option and marks the one under the cursor.
func optionRows(options []string, cursor int) []string {
	out := make([]string, 0, len(options))
	for i, option := range options {
		out = append(out, optionRow(option, i == cursor))
	}
	return out
}

// renderOptions is optionRows with a line feed after every row.
func renderOptions(options []string, cursor int) string {
	var b strings.Builder
	for _, row := range optionRows(options, cursor) {
		b.WriteString(row)
		b.WriteByte('\n')
	}
	return b.String()
}

// renderCheckbox renders a ticked or empty box followed by its label, as one
// row that ends with a line feed.
func renderCheckbox(label string, checked bool, focused bool) string {
	marker := styles.UnselectedStyle.Render("[ ]")
	if checked {
		marker = styles.SuccessStyle.Render("[x]")
	}
	return optionRow(marker+" "+label, focused) + "\n"
}

// spinnerRow is the "work in progress" row of the waiting screens.
func spinnerRow(spinnerFrame int, detail string) string {
	return styles.WarningStyle.Render(SpinnerChar(spinnerFrame) + "  " + detail)
}

// RenderOperationRunning renders the generic screen shown while an operation
// runs.
func RenderOperationRunning(title, detail string, spinnerFrame int) string {
	return rows{
		styles.TitleStyle.Render(title),
		"",
		spinnerRow(spinnerFrame, detail),
		"",
		styles.HelpStyle.Render("Please wait..."),
	}.String()
}

// wrapPlainLine breaks one line of text into rows of at most width display
// columns. A line that already fits is returned as it is.
func wrapPlainLine(line string, width int) []string {
	if lipgloss.Width(line) <= width {
		return []string{line}
	}
	var out []string
	current := ""
	flush := func() {
		if current != "" {
			out = append(out, current)
			current = ""
		}
	}
	for _, word := range strings.Fields(line) {
		switch {
		case lipgloss.Width(word) > width:
			flush()
			out = append(out, cutWord(word, width)...)
		case current == "":
			current = word
		case lipgloss.Width(current)+1+lipgloss.Width(word) <= width:
			current += " " + word
		default:
			flush()
			current = word
		}
	}
	flush()
	if len(out) == 0 {
		return []string{""}
	}
	return out
}

// cutWord cuts a word into pieces of at most width display columns without
// splitting a grapheme cluster.
func cutWord(word string, width int) []string {
	var pieces []string
	piece, pieceWidth := "", 0
	graphemes := uniseg.NewGraphemes(word)
	for graphemes.Next() {
		cluster := graphemes.Str()
		clusterWidth := lipgloss.Width(cluster)
		if piece != "" && pieceWidth+clusterWidth > width {
			pieces = append(pieces, piece)
			piece, pieceWidth = "", 0
		}
		piece += cluster
		pieceWidth += clusterWidth
	}
	if piece != "" {
		pieces = append(pieces, piece)
	}
	return pieces
}
