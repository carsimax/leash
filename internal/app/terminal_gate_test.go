package app

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

// k9TerminalGuidance is what the no-argument refusal must point users to.
var k9TerminalGuidance = []string{"--version", "lsh update", "--help"}

// k9RecordDownstream replaces the platform check, detection and the Bubble
// Tea runner with stubs that only note they were reached, and returns the
// running list of notes.
func k9RecordDownstream(t *testing.T) *[]string {
	t.Helper()
	calls := &[]string{}
	k9Swap(t, &ensureCurrentOSSupported, func() error {
		*calls = append(*calls, "platform validation")
		return nil
	})
	k9Swap(t, &detectSystem, func(context.Context) (system.DetectionResult, error) {
		*calls = append(*calls, "system detection")
		return system.DetectionResult{System: system.SystemInfo{
			Supported: true,
			Profile:   system.PlatformProfile{OS: "linux", Supported: true},
		}}, nil
	})
	k9Swap(t, &runTUI, func(tea.Model, ...tea.ProgramOption) (tea.Model, error) {
		*calls = append(*calls, "Bubble Tea")
		return nil, nil
	})
	return calls
}

func TestRunArgsNoArgumentRequiresInteractiveStdinAndStdout(t *testing.T) {
	stdinFD, stdoutFD := os.Stdin.Fd(), os.Stdout.Fd()
	rows := []struct {
		name     string
		terminal uintptr
		missing  string
	}{
		{name: "missing stdin", terminal: stdoutFD, missing: "stdin"},
		{name: "missing stdout", terminal: stdinFD, missing: "stdout"},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			setupMockHome(t, t.TempDir())
			k9Swap(t, &isattyFn, func(fd uintptr) bool { return fd == row.terminal })
			calls := k9RecordDownstream(t)

			_, err := k9Run()
			if err == nil {
				t.Fatal("RunArgs(nil) error = nil, want non-nil terminal guidance")
			}
			for _, want := range k9TerminalGuidance {
				if !strings.Contains(err.Error(), want) {
					t.Fatalf("RunArgs(nil) error = %v, want actionable guidance containing %q", err, want)
				}
			}
			if !strings.Contains(strings.ToLower(err.Error()), row.missing) {
				t.Fatalf("RunArgs(nil) error = %v, want missing %s guidance", err, row.missing)
			}
			if len(*calls) != 0 {
				t.Fatalf("RunArgs(nil) reached downstream seams: %v", *calls)
			}
		})
	}
}

func TestRunArgsNoArgumentAllowsInteractiveStdinAndStdout(t *testing.T) {
	setupMockHome(t, t.TempDir())
	checks := 0
	k9Swap(t, &isattyFn, func(uintptr) bool {
		checks++
		return true
	})
	calls := k9RecordDownstream(t)

	if _, err := k9Run(); err != nil {
		t.Fatalf("RunArgs(nil) error = %v, want nil", err)
	}
	if checks != 2 {
		t.Fatalf("terminal predicate called %d times, want once for stdin and once for stdout", checks)
	}
	for _, want := range []string{"platform validation", "system detection", "Bubble Tea"} {
		if !slices.Contains(*calls, want) {
			t.Fatalf("RunArgs(nil) did not reach %s; calls = %v", want, *calls)
		}
	}
}

func TestRunArgsExplicitCommandsBypassTTYBoundary(t *testing.T) {
	rows := []struct {
		name string
		args []string
	}{
		{name: "version", args: []string{"--version"}},
		{name: "help", args: []string{"--help"}},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			k9Swap(t, &isattyFn, func(uintptr) bool {
				t.Fatal("explicit command evaluated the no-argument terminal boundary")
				return false
			})
			k9Swap(t, &ensureCurrentOSSupported, func() error {
				t.Fatal("explicit command reached platform validation")
				return nil
			})
			k9Swap(t, &detectSystem, func(context.Context) (system.DetectionResult, error) {
				t.Fatal("explicit command reached system detection")
				return system.DetectionResult{}, nil
			})

			out, err := k9Run(row.args...)
			if err != nil {
				t.Fatalf("RunArgs(%v) error = %v, want nil", row.args, err)
			}
			if out == "" {
				t.Fatalf("RunArgs(%v) produced no output", row.args)
			}
		})
	}
}

func TestBuiltBinaryClosedStdinRefusesBeforeBubbleTea(t *testing.T) {
	if testing.Short() {
		t.Skip("built-binary process coverage is not run in short mode")
	}
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	repoRoot := filepath.Join(filepath.Dir(source), "..", "..")

	binary := filepath.Join(t.TempDir(), "lsh")
	build := exec.Command("go", "build", "-o", binary, "./cmd/lsh")
	build.Dir = repoRoot
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/lsh: %v\n%s", err, out)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// Stdin stays nil, so the child reads from the null device. Its stdout
	// is a pipe, so the refusal holds even when the suite runs in a terminal.
	var stdout, stderr bytes.Buffer
	run := exec.CommandContext(ctx, binary)
	run.Stdout, run.Stderr = &stdout, &stderr
	err := run.Run()

	if ctx.Err() != nil {
		t.Fatalf("built binary did not terminate promptly: %v", ctx.Err())
	}
	if err == nil {
		t.Fatalf("built binary exited successfully; stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() == 0 {
		t.Fatalf("built binary error = %v, want a non-zero process exit", err)
	}
	combined := stdout.String() + stderr.String()
	for _, want := range k9TerminalGuidance {
		if !strings.Contains(combined, want) {
			t.Fatalf("built binary output = %q, want actionable guidance containing %q", combined, want)
		}
	}
	if strings.Contains(strings.ToLower(combined), "/dev/tty") {
		t.Fatalf("built binary reached Bubble Tea /dev/tty error: %q", combined)
	}
}

func TestRunArgs_TUIFailsClosedOnUnreadableState(t *testing.T) {
	k9AssumeInteractiveTTY(t)
	home := t.TempDir()
	setupMockHome(t, home)
	path := state.Path(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	k9PlatformOK(t)
	k9Detection(t, k9SupportedDetection(), nil)
	k9Swap(t, &runTUI, func(tea.Model, ...tea.ProgramOption) (tea.Model, error) {
		t.Fatal("runTUI called with unreadable state")
		return nil, nil
	})

	if _, err := k9Run(); err == nil || !strings.Contains(err.Error(), "read install state") {
		t.Fatalf("RunArgs(TUI) error = %v, want unreadable state error", err)
	}
}
