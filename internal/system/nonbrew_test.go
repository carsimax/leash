package system

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDarwinProfileHasNoPackageManager(t *testing.T) {
	profile := resolvePlatformProfile("darwin", "", map[string]ToolStatus{"brew": {Name: "brew", Installed: true}})
	if !profile.Supported || profile.OS != "darwin" {
		t.Fatalf("darwin profile = %+v, want supported darwin", profile)
	}
	if profile.PackageManager != "" {
		t.Fatalf("darwin PackageManager = %q, want none (no Homebrew)", profile.PackageManager)
	}
}

func TestLinuxWithOnlyBrewIsUnsupported(t *testing.T) {
	profile := resolvePlatformProfile("linux", "ID=debian\n", map[string]ToolStatus{"brew": {Name: "brew", Installed: true}})
	if profile.Supported || profile.PackageManager != "" {
		t.Fatalf("linux with only brew = %+v, want unsupported with no manager", profile)
	}
	for _, m := range linuxPackageManagers {
		if m == "brew" {
			t.Fatal("linuxPackageManagers still lists brew")
		}
	}
}

func TestDarwinDependencyHintsNeverMentionBrew(t *testing.T) {
	profile := PlatformProfile{OS: "darwin", Supported: true}
	want := map[string]string{
		"git":  "xcode-select --install",
		"node": "nodejs.org",
		"go":   "https://go.dev/dl",
	}
	for dep, sub := range want {
		hint := InstallHintForDep(dep, profile)
		if !strings.Contains(hint, sub) {
			t.Errorf("InstallHintForDep(%q) = %q, want it to contain %q", dep, hint, sub)
		}
		if strings.Contains(strings.ToLower(hint), "brew") {
			t.Errorf("InstallHintForDep(%q) = %q mentions brew", dep, hint)
		}
		if cmds := InstallCommandsForDep(dep, profile); cmds != nil {
			t.Errorf("InstallCommandsForDep(%q) = %v on darwin, want hint only", dep, cmds)
		}
	}
	if hint := InstallHintForDep("curl", profile); strings.Contains(strings.ToLower(hint), "brew") {
		t.Errorf("curl hint = %q mentions brew", hint)
	}
	for _, dep := range defineDependencies(profile) {
		if dep.Name == "brew" || strings.Contains(strings.ToLower(dep.InstallHint), "brew") {
			t.Errorf("darwin dependency %+v mentions brew", dep)
		}
	}
}

func TestIsHomebrewManagedPath(t *testing.T) {
	root := t.TempDir()
	cellarBin := filepath.Join(root, "Cellar", "engram", "1.0.0", "bin")
	if err := os.MkdirAll(cellarBin, 0o755); err != nil {
		t.Fatal(err)
	}
	real := filepath.Join(cellarBin, "engram")
	if err := os.WriteFile(real, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "bin", "engram")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	plain := filepath.Join(root, "bin", "gga")
	if err := os.WriteFile(plain, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		path string
		want bool
	}{
		{"/opt/homebrew/bin/engram", true},
		{"/usr/local/Cellar/gga/1.2.3/bin/gga", true},
		{"/usr/local/Homebrew/bin/gga", true},
		{"/home/linuxbrew/.linuxbrew/bin/gga", true},
		{link, true},
		{plain, false},
		{"/usr/local/bin/gga", false},
		{"/home/me/.local/bin/engram", false},
		{"", false},
	}
	for _, tt := range tests {
		if got := IsHomebrewManagedPath(tt.path); got != tt.want {
			t.Errorf("IsHomebrewManagedPath(%q) = %v, want %v", tt.path, got, tt.want)
		}
	}
}

func TestHomebrewManagedWarningNamesTools(t *testing.T) {
	both := HomebrewManagedWarning("engram", "gga")
	if !strings.Contains(both, "brew uninstall engram gga") {
		t.Fatalf("warning = %q, want `brew uninstall engram gga`", both)
	}
	one := HomebrewManagedWarning("gga")
	if !strings.Contains(one, "brew uninstall gga") || strings.Contains(one, "engram") {
		t.Fatalf("warning = %q, want only gga", one)
	}
}
