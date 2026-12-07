package app

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

// These tests keep the real platform gate and detection, so they run against
// the macOS host under the throwaway HOME of the package TestMain.

func TestGuardRejectsNonMacOS(t *testing.T) {
	for _, goos := range []string{"linux", "windows", "freebsd"} {
		err := system.EnsureSupportedOS(goos)
		if err == nil {
			t.Fatalf("expected error for %s", goos)
		}
		if !errors.Is(err, system.ErrUnsupportedOS) {
			t.Fatalf("expected ErrUnsupportedOS, got %v", err)
		}
	}
}

func TestGuardAcceptsDarwin(t *testing.T) {
	if err := system.EnsureSupportedOS("darwin"); err != nil {
		t.Fatalf("expected darwin to be accepted, got %v", err)
	}
}

func TestGuardFlowMacOSProfileExplicitlyPasses(t *testing.T) {
	profile := system.PlatformProfile{OS: "darwin", Supported: true}
	if err := system.EnsureSupportedPlatform(profile); err != nil {
		t.Fatalf("macOS profile should pass guard, got %v", err)
	}
}

func TestRunArgsNoCommandLaunchesTUI(t *testing.T) {
	// Under go test the terminal gate refuses first. The stub matters when
	// the suite runs from a real terminal: it keeps a Bubbletea program from
	// taking over that terminal.
	k9Swap(t, &runTUI, func(tea.Model, ...tea.ProgramOption) (tea.Model, error) {
		return nil, errors.New("mock TUI error: no TTY")
	})

	var out bytes.Buffer
	err := RunArgs(nil, &out)
	if err == nil {
		return
	}
	msg := err.Error()
	if !strings.Contains(msg, "TTY") && !strings.Contains(msg, "tty") && !strings.Contains(msg, "mock TUI") {
		t.Fatalf("RunArgs(nil) unexpected error = %v; want TTY-related error or nil", err)
	}
}

func TestRunArgsUnknownCommandReturnsError(t *testing.T) {
	var out bytes.Buffer
	err := RunArgs([]string{"bogus"}, &out)
	if err == nil {
		t.Fatalf("RunArgs(bogus) expected error")
	}
	if !strings.Contains(err.Error(), `unknown command "bogus"`) {
		t.Fatalf("RunArgs(bogus) error = %v", err)
	}
}

func TestRunArgsSyncDryRunIsDispatchedAndPrintsReport(t *testing.T) {
	var out bytes.Buffer
	if err := RunArgs([]string{"sync", "--agents", "claude-code", "--dry-run"}, &out); err != nil {
		t.Fatalf("RunArgs(sync --dry-run) error = %v", err)
	}
	text := out.String()
	if text == "" {
		t.Fatalf("RunArgs(sync --dry-run) produced no output")
	}
	if !k26ContainsAny(text, "sync", "Sync", "agent", "Agent") {
		t.Errorf("sync --dry-run output should mention sync or agents; got:\n%s", text)
	}
}

func TestRunArgsSyncUnknownFlagReturnsError(t *testing.T) {
	var out bytes.Buffer
	err := RunArgs([]string{"sync", "--this-flag-does-not-exist"}, &out)
	if err == nil {
		t.Fatalf("RunArgs(sync --unknown) expected error")
	}
	if err.Error() == `unknown command "sync"` {
		t.Fatalf("sync command is not registered in app.go dispatch")
	}
}

// Kept under its inherited name; it runs the same command as the dry-run
// dispatch test above and adds no coverage of its own.
func TestRunArgsSyncNoAgentsIsNoOp(t *testing.T) {
	var out bytes.Buffer
	if err := RunArgs([]string{"sync", "--agents", "claude-code", "--dry-run"}, &out); err != nil {
		t.Fatalf("RunArgs(sync --dry-run): %v", err)
	}
	if out.Len() == 0 {
		t.Fatalf("sync --dry-run should produce output, got empty string")
	}
}

// k26ContainsAny reports whether text holds at least one of the fragments.
func k26ContainsAny(text string, fragments ...string) bool {
	for _, fragment := range fragments {
		if strings.Contains(text, fragment) {
			return true
		}
	}
	return false
}
