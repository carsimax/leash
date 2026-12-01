package system

import "fmt"

// InstallHintForDep returns the human-readable macOS install hint for the named
// dependency. gentle-ai never installs system dependencies on macOS: hints only.
// Returns an empty string for unknown dependency names.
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

// FormatMissingDepsMessage creates a human-readable message about missing dependencies.
func FormatMissingDepsMessage(report DependencyReport) string {
	if report.AllPresent {
		return "All required dependencies are present."
	}

	msg := fmt.Sprintf("Missing %d required dependency(ies): %s\n",
		len(report.MissingRequired),
		joinStrings(report.MissingRequired))

	msg += "\nInstall hints:\n"
	for _, dep := range report.Dependencies {
		if !dep.Installed && dep.Required {
			msg += fmt.Sprintf("  %s: %s\n", dep.Name, dep.InstallHint)
		}
	}

	return msg
}

func joinStrings(values []string) string {
	if len(values) == 0 {
		return "none"
	}

	result := values[0]
	for i := 1; i < len(values); i++ {
		result += ", " + values[i]
	}

	return result
}
