package system

import (
	"strconv"
	"strings"
)

// InstallHintForDep returns a one-line hint for installing a prerequisite, or
// "" for an unknown name. Hints never suggest Homebrew. The profile is unused.
func InstallHintForDep(name string, _ PlatformProfile) string {
	switch name {
	case "git":
		return "xcode-select --install"
	case "curl":
		return "curl ships with macOS; no install needed"
	case "node":
		return "install node from https://nodejs.org/ or with nvm"
	case "npm":
		return "npm is included with node — install node first"
	case "go":
		return "install go from https://go.dev/dl/"
	default:
		return ""
	}
}

// RenderDependencyReport renders one line per dependency followed by the
// report's missing lists as given. There is no trailing newline.
func RenderDependencyReport(report DependencyReport) string {
	var b strings.Builder
	b.WriteString("Dependencies:")
	for _, dep := range report.Dependencies {
		b.WriteString("\n  ")
		b.WriteString(dep.Name)
		switch {
		case !dep.Installed:
			b.WriteString(": x NOT FOUND")
		case dep.Version == "":
			b.WriteString(": v found")
		default:
			b.WriteString(": v ")
			b.WriteString(dep.Version)
		}
		switch {
		case !dep.Required:
			b.WriteString(" (optional)")
		case !dep.Installed:
			b.WriteString(" (required)")
		}
	}
	writeNameList(&b, "\nMissing required: ", report.MissingRequired)
	writeNameList(&b, "\nMissing optional: ", report.MissingOptional)
	return b.String()
}

func writeNameList(b *strings.Builder, label string, names []string) {
	if len(names) == 0 {
		return
	}
	b.WriteString(label)
	for i, name := range names {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(name)
	}
}

// FormatMissingDepsMessage names the missing required dependencies and lists
// an install hint for each required entry that is not installed.
func FormatMissingDepsMessage(report DependencyReport) string {
	if report.AllPresent {
		return "All required dependencies are present."
	}

	var b strings.Builder
	b.WriteString("Missing ")
	b.WriteString(strconv.Itoa(len(report.MissingRequired)))
	b.WriteString(" required dependency(ies): ")
	if len(report.MissingRequired) == 0 {
		b.WriteString("none")
	}
	writeNameList(&b, "", report.MissingRequired)
	b.WriteString("\n\nInstall hints:\n")
	for _, dep := range report.Dependencies {
		if dep.Required && !dep.Installed {
			b.WriteString("  ")
			b.WriteString(dep.Name)
			b.WriteString(": ")
			b.WriteString(dep.InstallHint)
			b.WriteByte('\n')
		}
	}
	return b.String()
}
