package screens

import (
	"path/filepath"
	"sort"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
	"github.com/gentleman-programming/gentle-ai/v5/internal/tui/styles"
)

// DetectionOptions returns the actions of the detection screen.
func DetectionOptions() []string {
	return []string{"Continue", "Back"}
}

// RenderDetection renders what system detection found.
func RenderDetection(result system.DetectionResult, cursor int) string {
	info := result.System
	supported := styles.ErrorStyle.Render("No")
	if info.Supported {
		supported = styles.SuccessStyle.Render("Yes")
	}

	var view rows
	view.add(
		styles.TitleStyle.Render("System Detection"),
		"",
		detectionFact("OS", styles.UnselectedStyle.Render(info.OS+" ("+info.Arch+")")),
		detectionFact("Shell", styles.UnselectedStyle.Render(filepath.Base(info.Shell))),
		detectionFact("Supported", supported),
		"",
	)
	view.add(detectionTools(result.Tools)...)
	view.add(detectionDependencies(result.Dependencies)...)
	view.add(detectionConfigs(result.Configs)...)
	view.add(optionRows(DetectionOptions(), cursor)...)
	view.add("", styles.HelpStyle.Render(listKeys))
	return view.String()
}

func detectionFact(name, value string) string {
	return "  " + styles.HeadingStyle.Render(name) + "  " + value
}

// detectionState renders "name: state", green when ok and red otherwise.
func detectionState(name string, ok bool, good, bad string) string {
	state := styles.ErrorStyle.Render(bad)
	if ok {
		state = styles.SuccessStyle.Render(good)
	}
	return "  " + styles.UnselectedStyle.Render(name) + ": " + state
}

func detectionTools(tools map[string]system.ToolStatus) []string {
	if len(tools) == 0 {
		return nil
	}
	names := make([]string, 0, len(tools))
	for name := range tools {
		names = append(names, name)
	}
	sort.Strings(names)

	section := []string{styles.HeadingStyle.Render("Tools")}
	for _, name := range names {
		section = append(section, detectionState(name, tools[name].Installed, "found", "not found"))
	}
	return append(section, "")
}

func detectionDependencies(report system.DependencyReport) []string {
	if len(report.Dependencies) == 0 {
		return nil
	}
	section := []string{styles.HeadingStyle.Render("Dependencies")}
	for _, dep := range report.Dependencies {
		section = append(section, detectionDependency(dep))
	}
	if len(report.MissingRequired) > 0 {
		missing := "Missing required: " + strings.Join(report.MissingRequired, ", ")
		section = append(section, "", styles.WarningStyle.Render(missing))
	}
	return append(section, "")
}

func detectionDependency(dep system.Dependency) string {
	var indicator string
	switch {
	case dep.Installed && dep.Version != "":
		indicator = styles.SuccessStyle.Render(dep.Version)
	case dep.Installed:
		indicator = styles.SuccessStyle.Render("found")
	case dep.Required:
		indicator = styles.ErrorStyle.Render("NOT FOUND (required)")
	default:
		indicator = styles.ErrorStyle.Render("not found")
	}
	row := "  " + styles.UnselectedStyle.Render(dep.Name) + ": " + indicator
	if !dep.Required {
		row += styles.SubtextStyle.Render(" (optional)")
	}
	return row
}

func detectionConfigs(configs []system.ConfigState) []string {
	if len(configs) == 0 {
		return nil
	}
	section := []string{styles.HeadingStyle.Render("Detected Configs")}
	for _, config := range configs {
		section = append(section, detectionState(config.Agent, config.Exists, "present", "missing"))
	}
	return append(section, "")
}
