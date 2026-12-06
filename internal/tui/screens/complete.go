package screens

import (
	"fmt"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/tui/styles"
)

// maxErrorLines is how many lines of one step's error are shown.
const maxErrorLines = 15

// FailedStep is an install step that failed, with its error text.
type FailedStep struct {
	ID    string
	Error string
}

// MissingDep is a dependency the user still has to install.
type MissingDep struct {
	Name        string
	InstallHint string
}

// UpdateInfo is a tool with a newer version available.
type UpdateInfo struct {
	Name             string
	InstalledVersion string
	LatestVersion    string
	UpdateHint       string
}

// CompletePayload is everything the completion screen shows.
type CompletePayload struct {
	ConfiguredAgents    int
	InstalledComponents int
	FailedSteps         []FailedStep
	RollbackPerformed   bool
	RollbackComplete    bool
	MissingDeps         []MissingDep
	AvailableUpdates    []UpdateInfo
	ManualActions       []string
}

// RenderComplete renders the install summary: the failure view when any step
// failed, the success view otherwise.
func RenderComplete(data CompletePayload) string {
	if len(data.FailedSteps) > 0 {
		return completeFailure(data)
	}
	return completeSuccess(data)
}

func completeSuccess(data CompletePayload) string {
	var view rows
	view.add(
		styles.SuccessStyle.Render("Done! Your AI agents are ready."),
		"",
		completeCount("Configured agents", data.ConfiguredAgents),
		completeCount("Installed components", data.InstalledComponents),
		"",
	)
	view.add(missingDepRows(data.MissingDeps)...)
	view.add(availableUpdateRows(data.AvailableUpdates)...)
	view.add(manualActionRows(data.ManualActions)...)
	view.add(
		styles.HeadingStyle.Render("Next steps"),
		styles.UnselectedStyle.Render("  1. Set your API keys"),
		styles.UnselectedStyle.Render("  2. Run your selected agent"),
		styles.UnselectedStyle.Render("  3. Describe a change; ODD keeps small work small"),
		"",
		styles.HelpStyle.Render("Press Enter to exit."),
	)
	return view.String()
}

func completeFailure(data CompletePayload) string {
	var view rows
	view.add(
		styles.ErrorStyle.Render("Installation completed with errors."),
		"",
		styles.HeadingStyle.Render("Failed steps"),
	)
	for _, step := range data.FailedSteps {
		view.add(failedStepRows(step)...)
	}
	view.add("")
	if data.RollbackPerformed {
		rollback := "Rollback partially completed — manual recovery may be required."
		if data.RollbackComplete {
			rollback = "Rollback completed — previous configuration restored."
		}
		view.add(styles.WarningStyle.Render(rollback), "")
	}
	view.add(manualActionRows(data.ManualActions)...)
	view.add(missingDepRows(data.MissingDeps)...)
	view.add(availableUpdateRows(data.AvailableUpdates)...)
	view.add(
		styles.HeadingStyle.Render("What to do"),
		styles.UnselectedStyle.Render("  1. Check the error messages above"),
		styles.UnselectedStyle.Render("  2. Fix the underlying issue (missing deps, permissions, etc.)"),
		styles.UnselectedStyle.Render("  3. Run lsh again to retry"),
		"",
		styles.HelpStyle.Render("Press Enter to exit."),
	)
	return view.String()
}

func completeCount(name string, count int) string {
	return "  " + styles.HeadingStyle.Render(name) + "  " + styles.SuccessStyle.Render(fmt.Sprintf("%d", count))
}

func failedStepRows(step FailedStep) []string {
	out := []string{"  " + styles.ErrorStyle.Render("✗ "+step.ID)}
	lines := strings.Split(step.Error, "\n")
	for _, line := range lines[:min(len(lines), maxErrorLines)] {
		out = append(out, "    "+styles.SubtextStyle.Render(line))
	}
	if len(lines) > maxErrorLines {
		out = append(out, "    "+styles.SubtextStyle.Render("... (truncated)"))
	}
	return out
}

func missingDepRows(deps []MissingDep) []string {
	if len(deps) == 0 {
		return nil
	}
	out := []string{styles.WarningStyle.Render(fmt.Sprintf("Missing %d dependency(ies):", len(deps)))}
	for _, dep := range deps {
		out = append(out, "  "+styles.WarningStyle.Render(dep.Name)+"  "+styles.SubtextStyle.Render(dep.InstallHint))
	}
	return append(out, "")
}

func availableUpdateRows(updates []UpdateInfo) []string {
	if len(updates) == 0 {
		return nil
	}
	out := []string{styles.HeadingStyle.Render("Available Updates")}
	for _, info := range updates {
		row := styles.WarningStyle.Render("  " + info.Name + " " + info.InstalledVersion + " -> " + info.LatestVersion)
		if info.UpdateHint != "" {
			row += "  " + styles.SubtextStyle.Render(info.UpdateHint)
		}
		out = append(out, row)
	}
	return append(out, "")
}

func manualActionRows(actions []string) []string {
	if len(actions) == 0 {
		return nil
	}
	out := []string{styles.WarningStyle.Render("Manual actions required")}
	for _, action := range actions {
		out = append(out, "  "+styles.WarningStyle.Render(action))
	}
	return append(out, "")
}
