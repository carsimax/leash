package screens

import (
	"fmt"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/tui/styles"
)

const (
	progressBarCells = 30
	visibleLogs      = 5
)

// ProgressItem is one install step and its status.
type ProgressItem struct {
	Label  string
	Status string
}

// InstallProgress is the state of a running or finished install.
type InstallProgress struct {
	Percent     int
	CurrentStep string
	Items       []ProgressItem
	Logs        []string
	Done        bool
	Failed      bool
}

// RenderInstalling renders install progress. The screen ends with a line
// feed.
func RenderInstalling(progress InstallProgress, spinner string) string {
	var view rows
	view.add(
		styles.TitleStyle.Render("Installing"),
		"",
		progressBar(progress.Percent)+" "+styles.PercentStyle.Render(fmt.Sprintf("%d%%", progress.Percent)),
	)
	if progress.CurrentStep != "" {
		view.add(styles.SubtextStyle.Render("Current: " + progress.CurrentStep))
	}
	view.add("")
	for _, item := range progress.Items {
		view.add(progressItemRow(item, spinner))
	}
	if len(progress.Logs) > 0 {
		view.add("", styles.HeadingStyle.Render("Logs"))
		view.add(progressLogRows(progress.Logs)...)
	}
	if progress.Done {
		view.add("", progressSummary(progress)+styles.HelpStyle.Render("Press Enter to continue."))
	}
	return view.String() + "\n"
}

func progressBar(percent int) string {
	filled := min(max(percent, 0), 100) * progressBarCells / 100
	return styles.ProgressFilled.Render(strings.Repeat("█", filled)) +
		styles.ProgressEmpty.Render(strings.Repeat("░", progressBarCells-filled))
}

func progressItemRow(item ProgressItem, spinner string) string {
	icon, label := styles.SubtextStyle.Render("·"), item.Label
	switch item.Status {
	case "succeeded":
		icon = styles.SuccessStyle.Render("✓")
	case "skipped":
		icon, label = styles.SubtextStyle.Render("−"), label+" (skipped)"
	case "rolled-back":
		icon, label = styles.SubtextStyle.Render("↶"), label+" (rolled back)"
	case "failed":
		icon = styles.ErrorStyle.Render("✗")
	case "running":
		icon = styles.WarningStyle.Render(spinner)
	}
	return "  " + icon + " " + styles.UnselectedStyle.Render(label)
}

func progressLogRows(logs []string) []string {
	var out []string
	for _, entry := range logs[max(0, len(logs)-visibleLogs):] {
		for _, line := range strings.Split(entry, "\n") {
			out = append(out, styles.SubtextStyle.Render("  "+line))
		}
	}
	return out
}

// progressSummary returns the closing summary including the row break before
// the key hint. With skipped steps the line feed is inside the style call,
// which is the layout the screen has always had.
func progressSummary(progress InstallProgress) string {
	count := map[string]int{}
	for _, item := range progress.Items {
		count[item.Status]++
	}
	succeeded, failed, skipped := count["succeeded"], count["failed"], count["skipped"]
	switch {
	case progress.Failed:
		return styles.WarningStyle.Render(fmt.Sprintf("Completed with errors: %d succeeded, %d failed", succeeded, failed)) + "\n"
	case skipped > 0:
		return styles.SubtextStyle.Render(fmt.Sprintf("Completed: %d succeeded, %d skipped\n", succeeded, skipped))
	default:
		return styles.SuccessStyle.Render(fmt.Sprintf("All %d steps completed successfully.", succeeded)) + "\n"
	}
}
