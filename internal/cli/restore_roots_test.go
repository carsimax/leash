package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/backup"
)

// isolatedCLIHome isolates home-related state and restores the CLI home resolver.
func isolatedCLIHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", filepath.Join(home, "appdata"))
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "localappdata"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "xdg-config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "xdg-data"))
	original := osUserHomeDir
	osUserHomeDir = func() (string, error) { return home, nil }
	t.Cleanup(func() { osUserHomeDir = original })
	return home
}

// redirectedAppDataCLIHome isolates the restore home and points %APPDATA% and
// %LOCALAPPDATA% outside it; neither may ever extend the restore roots.
func redirectedAppDataCLIHome(t *testing.T) (home, appData string) {
	t.Helper()
	home = isolatedCLIHome(t)
	originalHome := backup.UserHomeDirFn
	backup.UserHomeDirFn = func() (string, error) { return home, nil }
	t.Cleanup(func() { backup.UserHomeDirFn = originalHome })
	redirected := t.TempDir()
	appData = filepath.Join(redirected, "Roaming")
	t.Setenv("APPDATA", appData)
	t.Setenv("LOCALAPPDATA", filepath.Join(redirected, "Local"))
	return home, appData
}

func writeCLIRestoreFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readCLIRestoreFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestRestoreManagedBackupRefusesEntryOutsideEveryRoot: a manifest entry in the
// redirected %APPDATA% but outside %APPDATA%\gga is still refused, and nothing
// is written.
func TestRestoreManagedBackupRefusesEntryOutsideEveryRoot(t *testing.T) {
	_, appData := redirectedAppDataCLIHome(t)
	sibling := filepath.Join(appData, "Other", "file.txt")
	ggaAgents := filepath.Join(appData, "gga", "AGENTS.md")
	writeCLIRestoreFile(t, sibling, "sibling original")
	writeCLIRestoreFile(t, ggaAgents, "gga original")
	manifest, err := backup.NewSnapshotter().Create(filepath.Join(t.TempDir(), "snapshot"), []string{sibling, ggaAgents})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	writeCLIRestoreFile(t, sibling, "sibling changed")
	writeCLIRestoreFile(t, ggaAgents, "gga changed")

	err = RestoreManagedBackup(manifest)
	if err == nil || !strings.Contains(err.Error(), "invalid OriginalPath") || !strings.Contains(err.Error(), "Other") {
		t.Fatalf("RestoreManagedBackup() error = %v, want an invalid OriginalPath refusal for the sibling", err)
	}
	if got := readCLIRestoreFile(t, sibling); got != "sibling changed" {
		t.Fatalf("refused sibling = %q, want it untouched", got)
	}
	if got := readCLIRestoreFile(t, ggaAgents); got != "gga changed" {
		t.Fatalf("gga AGENTS.md = %q, want it untouched by the refused restore", got)
	}
}

// TestStandaloneRestoreRootsMatchBase: a stray
// %APPDATA% outside the home never extends the standalone roots.
func TestStandaloneRestoreRootsMatchBase(t *testing.T) {
	home, appData := redirectedAppDataCLIHome(t)
	manifest := backup.Manifest{Entries: []backup.ManifestEntry{
		{OriginalPath: filepath.Join(home, ".config", "gga", "AGENTS.md")},
		{OriginalPath: filepath.Join(appData, "gga", "AGENTS.md")},
	}}
	roots, err := StandaloneRestoreRoots(manifest)
	if err != nil {
		t.Fatalf("StandaloneRestoreRoots() error = %v", err)
	}
	if want := []string{home}; !slices.Equal(roots, want) {
		t.Fatalf("StandaloneRestoreRoots() = %v, want %v", roots, want)
	}
}

// TestRestoreManagedBackupRefusesConfigSymlinkedOutsideHome: off Windows a
// ~/.config symlinked outside the home stays refused, as before #6024, and
// nothing is written through the link.
func TestRestoreManagedBackupRefusesConfigSymlinkedOutsideHome(t *testing.T) {
	_, _ = redirectedAppDataCLIHome(t)
	base := t.TempDir()
	home := filepath.Join(base, "home")
	outside := filepath.Join(base, "outside", "config")
	for _, dir := range []string{home, outside} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(home, ".config")); err != nil {
		t.Skipf("directory symlinks unavailable: %v", err)
	}
	backup.UserHomeDirFn = func() (string, error) { return home, nil }
	t.Chdir(home)
	target := filepath.Join(home, ".config", "kilo", "opencode.json")
	writeCLIRestoreFile(t, target, "original")
	manifest, err := backup.NewSnapshotter().Create(filepath.Join(t.TempDir(), "snapshot"), []string{target})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	writeCLIRestoreFile(t, target, "changed")

	roots, err := StandaloneRestoreRoots(manifest)
	if err != nil {
		t.Fatalf("StandaloneRestoreRoots() error = %v", err)
	}
	if want := []string{home}; !slices.Equal(roots, want) {
		t.Fatalf("StandaloneRestoreRoots() = %v, want %v", roots, want)
	}
	err = RestoreManagedBackup(manifest)
	if err == nil || !strings.Contains(err.Error(), "invalid OriginalPath") {
		t.Fatalf("RestoreManagedBackup() error = %v, want an invalid OriginalPath refusal", err)
	}
	if got := readCLIRestoreFile(t, filepath.Join(outside, "kilo", "opencode.json")); got != "changed" {
		t.Fatalf("file behind the link = %q, want it untouched", got)
	}
}
