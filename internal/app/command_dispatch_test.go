package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
	"github.com/gentleman-programming/gentle-ai/v5/internal/update"
	"github.com/gentleman-programming/gentle-ai/v5/internal/update/upgrade"
)

// k9GuardUpgradeEffects points the home at home and arms every seam an
// upgrade could touch so that reaching one fails the test (or makes the
// command fail loudly), proving the invocation had no effect.
func k9GuardUpgradeEffects(t *testing.T, home string) {
	t.Helper()
	setupMockHome(t, home)
	forbidden := func(seam string) string { return seam + " must not run for this upgrade invocation" }

	k9Swap(t, &ensureCurrentOSSupported, func() error {
		return errors.New(forbidden("ensureCurrentOSSupported"))
	})
	k9Swap(t, &detectSystem, func(context.Context) (system.DetectionResult, error) {
		return system.DetectionResult{}, errors.New(forbidden("detectSystem"))
	})
	k9Swap(t, &updateCheckFiltered, func(context.Context, string, system.PlatformProfile, []string) []update.UpdateResult {
		t.Fatal(forbidden("updateCheckFiltered"))
		return nil
	})
	k9Swap(t, &updateCheckAll, func(context.Context, string, system.PlatformProfile) []update.UpdateResult {
		t.Fatal(forbidden("updateCheckAll"))
		return nil
	})
	k9Swap(t, &upgradeExecute, func(context.Context, []update.UpdateResult, system.PlatformProfile, string, bool, ...io.Writer) upgrade.UpgradeReport {
		t.Fatal(forbidden("upgradeExecute"))
		return upgrade.UpgradeReport{}
	})
	k9Swap(t, &upgradeExecuteWithOptions, func(context.Context, []update.UpdateResult, system.PlatformProfile, string, bool, upgrade.ExecuteOptions) upgrade.UpgradeReport {
		t.Fatal(forbidden("upgradeExecuteWithOptions"))
		return upgrade.UpgradeReport{}
	})
}

// k9HelpSpellings are the four spellings the flag package treats as help.
var k9HelpSpellings = []string{"--help", "-help", "-h", "--h"}

func TestRunArgsUninstallIsDispatched(t *testing.T) {
	// Usage help without flags may return an error; only a panic would fail.
	_, _ = k9Run("uninstall")
}

func TestRunArgsUninstallBypassesPlatformValidation(t *testing.T) {
	k9PlatformFails(t, "unsupported platform")
	_, _ = k9Run("uninstall")
}

func TestRunArgsUninstallReportsBackupOnFailure(t *testing.T) {
	home := t.TempDir()
	setupMockHome(t, home)
	t.Chdir(t.TempDir())

	statePath := state.Path(home)
	if err := os.MkdirAll(filepath.Dir(statePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statePath, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := k9Run("uninstall", "--agent", "claude-code", "--yes")
	if err == nil || !strings.Contains(err.Error(), "read install state") {
		t.Fatalf("RunArgs(uninstall) error = %v, want install state read failure", err)
	}
	for _, want := range []string{"Backup:", "Backup path:"} {
		if !strings.Contains(out, want) {
			t.Fatalf("RunArgs(uninstall) output missing %s:\n%s", want, out)
		}
	}
}

func TestRunArgsInstallHelpPrintsInstallSpecificHelp(t *testing.T) {
	k9PlatformFails(t, "platform validation should not run for install help")

	out, err := k9Run("install", "--help")
	if err != nil {
		t.Fatalf("RunArgs(install --help) error = %v", err)
	}
	for _, want := range []string{"--channel", "beta", "nightly", "LSH_CHANNEL"} {
		if !strings.Contains(out, want) {
			t.Fatalf("install help missing %q; output:\n%s", want, out)
		}
	}
}

func TestRunArgsRestoreHelpBypassesSystemDetection(t *testing.T) {
	k9PlatformOK(t)
	k9Detection(t, system.DetectionResult{}, errors.New("$HOME is not defined"))

	usage := []string{
		"lsh restore [--list | latest | <id>] [--yes]",
		"list available backups without restoring",
		"skip confirmation prompt",
	}
	for _, flag := range k9HelpSpellings {
		t.Run(flag, func(t *testing.T) {
			out, err := k9Run("restore", flag)
			if err != nil {
				t.Fatalf("RunArgs(restore %s) error = %v", flag, err)
			}
			for _, want := range usage {
				if !strings.Contains(out, want) {
					t.Fatalf("restore help missing %q; output:\n%s", want, out)
				}
			}
		})
	}

	if _, err := k9Run("restore", "--list"); err == nil || !strings.Contains(err.Error(), "$HOME is not defined") {
		t.Fatalf("RunArgs(restore --list) error = %v, want detection failure", err)
	}
}

func TestHelpFlagSpellings(t *testing.T) {
	for _, arg := range k9HelpSpellings {
		if !hasHelpFlag([]string{arg}) {
			t.Errorf("hasHelpFlag(%s) = false, want true", arg)
		}
	}
	for _, arg := range []string{"--list", "latest", "--helpx"} {
		if hasHelpFlag([]string{arg}) {
			t.Errorf("hasHelpFlag(%s) = true, want false", arg)
		}
	}
	if hasHelpFlag(nil) {
		t.Error("hasHelpFlag(empty) = true, want false")
	}
}

func TestRunArgsNativeSDDCommandsNoLongerDispatch(t *testing.T) {
	for _, command := range []string{"sdd-status", "sdd-continue", "sdd-attempt"} {
		t.Run(command, func(t *testing.T) {
			out, err := k9Run(command, "--help")
			want := fmt.Sprintf("unknown command %q", command)
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("RunArgs(%s --help) error = %v, want unknown command; output = %s", command, err, out)
			}
		})
	}
}

func TestRunArgsShellCommandIsRetired(t *testing.T) {
	invocations := [][]string{
		{"shell"},
		{"shell", "install"},
		{"shell", "--help"},
	}
	for _, args := range invocations {
		name := strings.Join(args, " ")
		t.Run(name, func(t *testing.T) {
			out, err := k9Run(args...)
			if err == nil || !strings.Contains(err.Error(), `unknown command "shell"`) {
				t.Fatalf("RunArgs(%s) error = %v, want unknown command \"shell\"; output = %s", name, err, out)
			}
		})
	}
}

func TestRunArgsDispatchesCompactReviewFacadeBeforePlatformValidation(t *testing.T) {
	k9PlatformFails(t, "unsupported platform")

	out, err := k9Run("review", "--help")
	if err != nil {
		t.Fatalf("RunArgs(review --help) error = %v", err)
	}
	const verbs = "review <acknowledge-approved|capture-result|capture-correction-plan|capture-refuter|capture-unachievable|capture-validation|lens-context|capabilities|assess|start|validate|status|run|repair|invalidate|abandon|recover|reclaim|store-reset|inspect-authority|inspect-candidate|reopen-results|schema>"
	if !strings.Contains(out, verbs) {
		t.Fatalf("compact review help missing:\n%s", out)
	}
	for _, retired := range []string{"preserve-result", "dispose-result"} {
		if strings.Contains(out, retired) {
			t.Fatalf("compact review help still advertises retired %s:\n%s", retired, out)
		}
	}

	out, err = k9Run("review", "repair", "--help")
	if err != nil || !strings.Contains(out, "provider-owned") {
		t.Fatalf("RunArgs(review repair --help) = %v\n%s", err, out)
	}
}

func TestRunArgsDispatchesReviewModeBeforePlatformValidation(t *testing.T) {
	k9PlatformFails(t, "unsupported platform")

	out, err := k9Run("review", "mode", "--help")
	if err != nil {
		t.Fatalf("RunArgs(review mode --help) error = %v", err)
	}
	if !strings.Contains(out, "lsh review mode <enable|disable|status>") {
		t.Fatalf("review mode help missing:\n%s", out)
	}

	if _, err := k9Run("review", "mode", "toggle"); err == nil || !strings.Contains(err.Error(), "unknown review mode command") {
		t.Fatalf("RunArgs(review mode toggle) error = %v", err)
	}
}

func TestVersionBeforeSystemGuards(t *testing.T) {
	out, err := k9Run("version")
	if err != nil {
		t.Fatalf("version should not fail: %v", err)
	}
	if !strings.Contains(out, "lsh") {
		t.Error("version output should contain 'lsh'")
	}
}

func TestHelpCommand(t *testing.T) {
	for _, arg := range []string{"help", "--help", "-h"} {
		t.Run(arg, func(t *testing.T) {
			out, err := k9Run(arg)
			if err != nil {
				t.Fatalf("help should not fail: %v", err)
			}
			for _, section := range []string{"USAGE", "COMMANDS"} {
				if !strings.Contains(out, section) {
					t.Errorf("help output for %s should contain %s", arg, section)
				}
			}
		})
	}
}

func TestUnknownCommandSuggestsHelp(t *testing.T) {
	_, err := k9Run("notacommand")
	if err == nil {
		t.Fatal("unknown command should return error")
	}
	if !strings.Contains(err.Error(), "lsh help") {
		t.Error("unknown command error should suggest 'lsh help'")
	}
}

func TestRunArgsRetiredWorkCommandsNoLongerDispatch(t *testing.T) {
	k9PlatformOK(t)
	k9Detection(t, k9SupportedDetection(), nil)

	retired := []string{
		"work-capabilities",
		"work-start",
		"work-route",
		"work-advance",
		"work-verification-decide",
		"work-reconcile",
		"work-status",
		"work-transition",
	}
	for _, command := range retired {
		t.Run(command, func(t *testing.T) {
			_, err := k9Run(command)
			if err == nil {
				t.Fatalf("RunArgs(%s) error = nil, want unknown command", command)
			}
			if !strings.Contains(err.Error(), fmt.Sprintf("unknown command %q", command)) {
				t.Fatalf("RunArgs(%s) error = %v, want unknown command", command, err)
			}
		})
	}
}

// Regression for #535: unsupported dash arguments are refused before any
// upgrade effect.
func TestRunArgs_UpgradeUnsupportedOptionStopsBeforeAnyEffect(t *testing.T) {
	for _, token := range []string{"--verbose", "--help", "-h"} {
		t.Run(token, func(t *testing.T) {
			k9GuardUpgradeEffects(t, t.TempDir())

			_, err := k9Run("upgrade", token)
			if err == nil {
				t.Fatalf("RunArgs(upgrade %s) error = nil, want error", token)
			}
			want := fmt.Sprintf(`unsupported upgrade argument: %q`, token)
			if !strings.Contains(err.Error(), want) {
				t.Fatalf("RunArgs(upgrade %s) error = %v, want %s", token, err, want)
			}
			if !errors.Is(err, errUnsupportedUpgradeArgument) {
				t.Fatalf("RunArgs(upgrade %s) error not identifiable: %v", token, err)
			}
		})
	}
}
