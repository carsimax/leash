package system

import (
	"strings"
	"testing"
)

func TestInstallHintForDepDarwin(t *testing.T) {
	profile := PlatformProfile{OS: "darwin", Supported: true}
	want := map[string]string{
		"git":     "xcode-select --install",
		"curl":    "curl ships with macOS; no install needed",
		"node":    "install node from https://nodejs.org/ or with nvm",
		"npm":     "npm is included with node — install node first",
		"go":      "install go from https://go.dev/dl/",
		"unknown": "",
	}
	for dep, hint := range want {
		if got := InstallHintForDep(dep, profile); got != hint {
			t.Errorf("InstallHintForDep(%q) = %q, want %q", dep, got, hint)
		}
	}
}

func TestFormatMissingDepsMessageAllPresent(t *testing.T) {
	report := DependencyReport{AllPresent: true}
	msg := FormatMissingDepsMessage(report)
	if !strings.Contains(msg, "All required dependencies are present") {
		t.Fatalf("unexpected message for all present: %q", msg)
	}
}

func TestFormatMissingDepsMessageWithMissing(t *testing.T) {
	report := DependencyReport{
		Dependencies: []Dependency{
			{Name: "node", Required: true, Installed: false, InstallHint: "install node from https://nodejs.org/"},
		},
		AllPresent:      false,
		MissingRequired: []string{"node"},
	}

	msg := FormatMissingDepsMessage(report)
	if !strings.Contains(msg, "node") || !strings.Contains(msg, "https://nodejs.org/") {
		t.Fatalf("missing deps message = %q", msg)
	}
}
