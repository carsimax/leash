package uninstall

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/backup"
)

// redirectedAppDataFixture points %APPDATA% and %LOCALAPPDATA% outside the
// user home; neither may ever extend the restore roots.
func redirectedAppDataFixture(t *testing.T) (homeDir, appData string) {
	t.Helper()
	homeDir = t.TempDir()
	redirected := t.TempDir()
	appData = filepath.Join(redirected, "Roaming")
	t.Setenv("APPDATA", appData)
	t.Setenv("LOCALAPPDATA", filepath.Join(redirected, "Local"))
	return homeDir, appData
}

func writeRestoreRootsFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readRestoreRootsFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestRestoreRootsForPlanTempUnderLocalAppDataKeepsHomeRoot reproduces the
// runner whose temp directory lives under %LOCALAPPDATA%, outside
// a temp HOME, and an entry there neither adds a root nor restores.
func TestRestoreRootsForPlanTempUnderLocalAppDataKeepsHomeRoot(t *testing.T) {
	homeDir, _ := redirectedAppDataFixture(t)
	outside := filepath.Join(os.Getenv("LOCALAPPDATA"), "Temp", "003", "outside.json")
	writeRestoreRootsFile(t, outside, "before")
	targets := []string{outside}
	manifest, err := backup.NewSnapshotter().Create(filepath.Join(t.TempDir(), "snapshot"), targets)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	writeRestoreRootsFile(t, outside, "changed")

	roots := restoreRootsForPlan(homeDir, "", targets)
	if want := []string{homeDir}; !slices.Equal(roots, want) {
		t.Fatalf("restoreRootsForPlan() = %v, want %v", roots, want)
	}
	err = (backup.RestoreService{Roots: roots}).Restore(manifest)
	if err == nil || !strings.Contains(err.Error(), "invalid OriginalPath") {
		t.Fatalf("Restore() error = %v, want an invalid OriginalPath refusal", err)
	}
	if got := readRestoreRootsFile(t, outside); got != "changed" {
		t.Fatalf("refused entry = %q, want it untouched", got)
	}
}

// TestRestoreRootsForPlanMatchesBase: the roots stay the historical home/workspace set.
func TestRestoreRootsForPlanMatchesBase(t *testing.T) {
	homeDir, appData := redirectedAppDataFixture(t)
	workspaceDir := t.TempDir()
	targets := []string{
		filepath.Join(homeDir, ".config", "gga", "AGENTS.md"),
		filepath.Join(appData, "gga", "AGENTS.md"),
		filepath.Join(workspaceDir, ".mcp.json"),
	}
	if got, want := restoreRootsForPlan(homeDir, "", targets), []string{homeDir}; !slices.Equal(got, want) {
		t.Fatalf("restoreRootsForPlan(no workspace) = %v, want %v", got, want)
	}
	if got, want := restoreRootsForPlan(homeDir, workspaceDir, targets), []string{homeDir, workspaceDir}; !slices.Equal(got, want) {
		t.Fatalf("restoreRootsForPlan(workspace) = %v, want %v", got, want)
	}
}

// TestRestoreRootsForPlanConfigSymlinkedOutside: a ~/.config
// symlinked outside the home adds no root, matching the historical set.
func TestRestoreRootsForPlanConfigSymlinkedOutside(t *testing.T) {
	base := t.TempDir()
	homeDir := filepath.Join(base, "home")
	outside := filepath.Join(base, "outside")
	for _, dir := range []string{homeDir, outside} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(homeDir, ".config")); err != nil {
		t.Skipf("directory symlinks unavailable: %v", err)
	}
	got := restoreRootsForPlan(homeDir, "", []string{filepath.Join(homeDir, ".config", "opencode", "opencode.json")})
	if want := []string{homeDir}; !slices.Equal(got, want) {
		t.Fatalf("restoreRootsForPlan() = %v, want %v", got, want)
	}
}
