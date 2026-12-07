package reviewtransaction_test

// These tests drive `lsh review mode` through cli.RunReviewMode over a
// clone-local switch directory that cannot be made owner-only, and read the
// result the way an operator would. They live in this package rather than in
// internal/cli because the primitives that reproduce a mount ignoring the
// requested mode are unexported here. Only a test binary of this package can
// swap them (through the _test.go exports), so the production build never gains
// a way to change how this security boundary is created.
//
// Every test sets HOME with t.Setenv, so none of them may run in parallel.

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/cli"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// initReviewModeGuidanceRepo isolates the home directory and returns a fresh
// one-commit repository at its resolved path.
func initReviewModeGuidanceRepo(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	repo, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	git("init", "-q")
	git("config", "user.email", "test@example.com")
	git("config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(repo, "tracked.txt"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "tracked.txt")
	git("commit", "-qm", "base")
	return repo
}

// ignoreRequestedDirectoryMode plays a mount (WSL DrvFS, exFAT, SMB without
// POSIX extensions) whose mkdir(2) accepts a mode and then ignores it.
func ignoreRequestedDirectoryMode(name string, _ fs.FileMode) error {
	return os.Mkdir(name, 0o755)
}

// repairCommandFrom returns the first backtick-quoted span of a refusal.
func repairCommandFrom(t *testing.T, message string) string {
	t.Helper()
	_, rest, found := strings.Cut(message, "`")
	if !found {
		t.Fatalf("refusal %q prints no repair command", message)
	}
	command, _, closed := strings.Cut(rest, "`")
	if !closed {
		t.Fatalf("refusal %q prints an unterminated repair command", message)
	}
	return command
}

// precreateWorldAccessibleSwitchRoot reproduces the field trigger: the switch
// root already exists and the mount reports 0777 on it.
func precreateWorldAccessibleSwitchRoot(t *testing.T, repo string) {
	t.Helper()
	root := filepath.Join(repo, ".git", "lsh", "review-mode", "rar-authority")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(root, 0o777); err != nil {
		t.Fatal(err)
	}
}

// capabilityRefusalChecks asserts err is the capability refusal and returns
// its text.
func capabilityRefusalChecks(t *testing.T, err error) string {
	t.Helper()
	if err == nil {
		t.Fatal("command must refuse on a mount that cannot represent private modes")
	}
	text := err.Error()
	if strings.Contains(text, "chmod 700") || strings.Contains(text, "chmod 600") {
		t.Fatalf("refusal suggests a chmod the mount cannot ever honor: %s", text)
	}
	for _, word := range []string{"cannot be made private", "metadata"} {
		if !strings.Contains(text, word) {
			t.Fatalf("refusal %q does not name the capability or a real continuation (%q)", text, word)
		}
	}
	return text
}

// k25NoopChmod stands in for a chmod that reports success and changes nothing.
func k25NoopChmod(string, fs.FileMode) error { return nil }

// k25AlwaysIneffective stands in for a probe on a mount that cannot keep
// private modes.
func k25AlwaysIneffective(string) bool { return true }

// k25RunReviewMode runs `lsh review mode` with a fresh output buffer.
func k25RunReviewMode(args ...string) (string, error) {
	var out bytes.Buffer
	err := cli.RunReviewMode(args, &out)
	return out.String(), err
}

func TestReviewModeDisableCloneSucceedsWhenTheMkdirModeDoesNotStick(t *testing.T) {
	repo := initReviewModeGuidanceRepo(t)
	defer reviewtransaction.SetRARPrivateDirectoryPrimitivesForTest(ignoreRequestedDirectoryMode, nil)()

	out, err := k25RunReviewMode("disable", "--cwd", repo, "--scope", "clone", "--json")
	if err != nil {
		t.Fatalf("review mode disable --scope clone = %v\n%s", err, out)
	}
	if !strings.Contains(out, `"clone_local": "off"`) {
		t.Fatalf("review mode disable did not persist the clone-local override:\n%s", out)
	}

	out, err = k25RunReviewMode("status", "--cwd", repo, "--json")
	if err != nil {
		t.Fatalf("review mode status = %v\n%s", err, out)
	}
	if !strings.Contains(out, `"effective": "off"`) {
		t.Fatalf("review mode did not stay off after disable:\n%s", out)
	}
}

// Regression for #3285: the printed repair once named a directory the failing
// command had just removed, so following it failed with "No such file or
// directory" and the operator could never get through.
func TestReviewModeDisableCloneRefusalPrintsARunnableRepair(t *testing.T) {
	repo := initReviewModeGuidanceRepo(t)
	defer reviewtransaction.SetRARPrivateDirectoryPrimitivesForTest(ignoreRequestedDirectoryMode, k25NoopChmod)()

	const maxAttempts = 12
	for attempt := 1; ; attempt++ {
		out, err := k25RunReviewMode("disable", "--cwd", repo, "--scope", "clone", "--json")
		if err == nil {
			if !strings.Contains(out, `"clone_local": "off"`) {
				t.Fatalf("review mode disable reported success without persisting the override:\n%s", out)
			}
			return
		}
		if attempt == maxAttempts {
			t.Fatalf("the printed repair never let review mode disable through after %d attempts; last refusal: %v", attempt, err)
		}
		repair := repairCommandFrom(t, err.Error())
		if !strings.HasPrefix(repair, "chmod 700 ") {
			t.Fatalf("refusal printed %q, want a chmod 700 repair: %v", repair, err)
		}
		if combined, runErr := exec.Command("sh", "-c", repair).CombinedOutput(); runErr != nil {
			t.Fatalf("printed repair %q is not runnable: %v\n%s\nrefusal: %v", repair, runErr, combined, err)
		}
	}
}

func TestReviewModeStatusOnIneffectivePrivateModeMountPrintsCapabilityRefusal(t *testing.T) {
	repo := initReviewModeGuidanceRepo(t)
	precreateWorldAccessibleSwitchRoot(t, repo)
	defer reviewtransaction.SetRARPrivateDirectoryPrimitivesForTest(nil, k25NoopChmod)()
	defer reviewtransaction.SetRARPrivateModeProbeForTest(k25AlwaysIneffective)()

	_, err := k25RunReviewMode("status", "--cwd", repo)
	capabilityRefusalChecks(t, err)
}

func TestReviewModeDisableCloneOnIneffectivePrivateModeMountNamesTypedContinuation(t *testing.T) {
	repo := initReviewModeGuidanceRepo(t)
	precreateWorldAccessibleSwitchRoot(t, repo)
	defer reviewtransaction.SetRARPrivateDirectoryPrimitivesForTest(nil, k25NoopChmod)()
	defer reviewtransaction.SetRARPrivateModeProbeForTest(k25AlwaysIneffective)()

	_, first := k25RunReviewMode("disable", "--cwd", repo, "--scope", "clone")
	firstText := capabilityRefusalChecks(t, first)

	// A retry must neither change state nor change the answer.
	_, second := k25RunReviewMode("disable", "--cwd", repo, "--scope", "clone")
	if second == nil || second.Error() != firstText {
		t.Fatalf("repeated refusal is not stable: first %v, then %v", first, second)
	}
}

func TestReviewModeDisableCloneStillRefusesRepairablyOnCapableFilesystem(t *testing.T) {
	repo := initReviewModeGuidanceRepo(t)
	precreateWorldAccessibleSwitchRoot(t, repo)
	defer reviewtransaction.SetRARPrivateDirectoryPrimitivesForTest(nil, k25NoopChmod)()

	out, err := k25RunReviewMode("disable", "--cwd", repo, "--scope", "clone")
	if err == nil {
		t.Fatalf("review mode disable --scope clone must refuse while the switch root is world-accessible:\n%s", out)
	}
	var capability *reviewtransaction.PrivateModeIneffectiveError
	if errors.As(err, &capability) {
		t.Fatalf("capable filesystem produced a capability refusal: %v", err)
	}
	// This is the refusal the repair loop above depends on.
	if repair := repairCommandFrom(t, err.Error()); !strings.HasPrefix(repair, "chmod 700 ") {
		t.Fatalf("refusal printed %q, want the runnable chmod 700 repair: %v", repair, err)
	}
}

// The read walk repairs a repairable wrong-mode leaf (#3416).
func TestReviewModeStatusStillRepairsOnCapableFilesystem(t *testing.T) {
	repo := initReviewModeGuidanceRepo(t)
	precreateWorldAccessibleSwitchRoot(t, repo)

	out, err := k25RunReviewMode("status", "--cwd", repo)
	if err != nil {
		t.Fatalf("review mode status = %v\n%s", err, out)
	}
	if !strings.Contains(out, "clone-local: unset") {
		t.Fatalf("status did not resolve the repaired clone-local source:\n%s", out)
	}
	leaf := filepath.Join(repo, ".git", "lsh", "review-mode", "rar-authority")
	info, statErr := os.Lstat(leaf)
	if statErr != nil || info.Mode().Perm() != 0o700 {
		var mode fs.FileMode
		if info != nil {
			mode = info.Mode().Perm()
		}
		t.Fatalf("switch root leaf = %v (%v), want it repaired to 0700 by the read walk", mode, statErr)
	}
}
