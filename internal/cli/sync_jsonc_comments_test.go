package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/backup"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
)

func TestRunSyncKeepsEveryCommentInClaudeSettingsAndIsIdempotent(t *testing.T) {
	home := installTestHome(t)
	restoreBackupHome := backup.UserHomeDirFn
	backup.UserHomeDirFn = func() (string, error) { return home, nil }
	t.Cleanup(func() { backup.UserHomeDirFn = restoreBackupHome })
	if err := state.Write(home, state.InstallState{
		InstalledAgents:     []string{string(model.AgentClaudeCode)},
		SelectionConfigured: true,
		Persona:             "neutral",
	}); err != nil {
		t.Fatalf("state.Write() error = %v", err)
	}
	comments := []string{"// Personal settings.", "/* chosen by hand */", "// zeta stays first"}
	settings := filepath.Join(home, ".claude", "settings.json")
	mustWriteFile(t, settings, []byte("{\n  // Personal settings.\n  \"zeta\": 1, // zeta stays first\n  \"model\": \"opus\", /* chosen by hand */\n  \"alpha\": true\n}\n"))

	args := []string{"--agents", "claude-code", "--include-permissions"}
	if _, err := RunSync(args); err != nil {
		t.Fatalf("first RunSync() error = %v", err)
	}
	first, err := os.ReadFile(settings)
	if err != nil {
		t.Fatal(err)
	}
	for _, comment := range comments {
		if !strings.Contains(string(first), comment) {
			t.Fatalf("sync dropped comment %q:\n%s", comment, first)
		}
	}
	if !strings.Contains(string(first), `"defaultMode": "auto"`) {
		t.Fatalf("sync did not apply permissions:\n%s", first)
	}
	if strings.Index(string(first), `"zeta"`) > strings.Index(string(first), `"model"`) || strings.Index(string(first), `"model"`) > strings.Index(string(first), `"alpha"`) {
		t.Fatalf("sync re-sorted keys:\n%s", first)
	}

	if _, err := RunSync(args); err != nil {
		t.Fatalf("second RunSync() error = %v", err)
	}
	second, _ := os.ReadFile(settings)
	if string(second) != string(first) {
		t.Fatalf("second sync not byte-identical:\n%s\n---\n%s", first, second)
	}
}

func syncWithSettings(t *testing.T, settingsBody string) SyncResult {
	t.Helper()
	home := installTestHome(t)
	restoreBackupHome := backup.UserHomeDirFn
	backup.UserHomeDirFn = func() (string, error) { return home, nil }
	t.Cleanup(func() { backup.UserHomeDirFn = restoreBackupHome })
	if err := state.Write(home, state.InstallState{
		InstalledAgents:     []string{string(model.AgentClaudeCode)},
		SelectionConfigured: true,
		Persona:             "neutral",
	}); err != nil {
		t.Fatalf("state.Write() error = %v", err)
	}
	mustWriteFile(t, filepath.Join(home, ".claude", "settings.json"), []byte(settingsBody))
	result, err := RunSync([]string{"--agents", "claude-code", "--include-permissions"})
	if err != nil {
		t.Fatalf("RunSync() error = %v", err)
	}
	return result
}

func TestRunSyncReportsCommentWarningExactlyOnce(t *testing.T) {
	// A comment nested inside "permissions" forces the strict-JSON fallback.
	result := syncWithSettings(t, "{\n  \"permissions\": {\n    // mine\n    \"allow\": [\"Bash(ls)\"]\n  }\n}\n")
	report := RenderSyncReport(result)
	if got := strings.Count(report, "could not be preserved"); got != 1 {
		t.Fatalf("warning count = %d, want 1:\n%s", got, report)
	}
	if !strings.Contains(report, "WARNING: comments in ") || len(result.Warnings) != 1 {
		t.Fatalf("report missing the warning (Warnings=%q):\n%s", result.Warnings, report)
	}
}

func TestRunSyncPrintsNoCommentWarningForPreservableComments(t *testing.T) {
	result := syncWithSettings(t, "{\n  // Personal settings.\n  \"model\": \"opus\"\n}\n")
	if len(result.Warnings) != 0 || strings.Contains(RenderSyncReport(result), "could not be preserved") {
		t.Fatalf("unexpected warning: %q\n%s", result.Warnings, RenderSyncReport(result))
	}
}

func TestRunSyncKeepsTrailingCommentAfterLastPermissionsKey(t *testing.T) {
	result := syncWithSettings(t, "{\n  \"model\": \"opus\", // keep model\n  \"permissions\": {\"allow\": [\"Bash(ls)\"]}\n  // keep trailing\n}\n")
	report := RenderSyncReport(result)
	if len(result.Warnings) != 0 || strings.Contains(report, "could not be preserved") || strings.Contains(report, "WARNING") {
		t.Fatalf("unexpected warning: %q\n%s", result.Warnings, report)
	}
	home, err := osUserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(home, ".claude", "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, comment := range []string{"// keep model", "// keep trailing"} {
		if !strings.Contains(string(got), comment) {
			t.Fatalf("sync dropped comment %q:\n%s", comment, got)
		}
	}
	if !strings.Contains(string(got), `"defaultMode": "auto"`) || !strings.Contains(string(got), "Bash(ls)") {
		t.Fatalf("sync did not merge permissions:\n%s", got)
	}
}

func TestRuntimeStateAddWarningsDeduplicates(t *testing.T) {
	var nilState *runtimeState
	nilState.addWarnings("x") // must not panic
	s := &runtimeState{}
	s.addWarnings("a", "", "a")
	s.addWarnings("a", "b")
	if strings.Join(s.warnings, "|") != "a|b" {
		t.Fatalf("warnings = %q, want [a b]", s.warnings)
	}
	out := RenderInstallManualActions(InstallResult{Warnings: s.warnings, ManualActions: []string{"do"}})
	if out != "\nWarnings:\n- a\n- b\n\nManual actions required:\n- do\n" {
		t.Fatalf("install render = %q", out)
	}
	if RenderInstallManualActions(InstallResult{}) != "" {
		t.Fatal("empty result must render nothing")
	}
}
