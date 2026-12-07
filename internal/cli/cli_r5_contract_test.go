package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
)

func contractR5ErrorText(err error) string {
	if err == nil {
		return "<nil>"
	}
	return err.Error()
}

func contractR5Git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	command := exec.Command("git", append([]string{"-c", "user.name=Contract", "-c", "user.email=contract@example.invalid", "-c", "commit.gpgsign=false"}, args...)...)
	command.Dir = dir
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, output)
	}
	return strings.TrimSpace(string(output))
}

// contractR5Home isolates HOME and the variables that would otherwise make the
// console, the session resolution or the audit actor depend on the machine.
func contractR5Home(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("LSH_HOME", "")
	t.Setenv("CI", "")
	t.Setenv("GIT_AUTHOR_EMAIL", "")
	t.Setenv("GIT_COMMITTER_EMAIL", "")
	return home
}

// contractR5Repo creates a one-commit repository under a private HOME and
// returns its resolved top level.
func contractR5Repo(t *testing.T) string {
	t.Helper()
	contractR5Home(t)
	repo := t.TempDir()
	contractR5Git(t, repo, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	contractR5Git(t, repo, "add", "a.txt")
	contractR5Git(t, repo, "commit", "-q", "-m", "init")
	return contractR5Git(t, repo, "rev-parse", "--show-toplevel")
}

func contractR5Mode(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := RunReviewMode(args, &out)
	return out.String(), err
}

func contractR5Human(effective, source, global, clone string) string {
	return "receipt-driven development: " + effective + " (decided by " + source + ")\n" +
		"  global:      " + global + "\n" +
		"  clone-local: " + clone + "\n"
}

func contractR5ModeJSON(operation, scope, global, clone, effective, source, revision string) string {
	text := "{\n  \"schema\": \"lsh.review-mode/v1\",\n  \"operation\": \"" + operation + "\",\n  \"scope\": \"" + scope + "\",\n" +
		"  \"status\": {\n    \"schema\": \"lsh.review-mode-status/v1\",\n    \"global\": \"" + global + "\",\n    \"clone_local\": \"" + clone + "\",\n" +
		"    \"effective\": \"" + effective + "\",\n    \"source\": \"" + source + "\""
	if revision != "" {
		text += ",\n    \"revision\": \"" + revision + "\""
	}
	return text + "\n  }\n}\n"
}

const contractR5ModeUsageLines = "Usage: lsh review mode <enable|disable|status> [--cwd <repo>] [--scope <global|clone>] [--expected-revision <revision>] [--global-only] [--json]\n" +
	"User-owned switch. Receipt-driven development is on by default: run 'lsh review mode disable' to opt out. Any off wins: a repository may disable it for this clone but can never require it, and no other clone inherits the override. status is read-only and reports both sources plus the effective mode. Enabling applies to future candidates only.\n" +
	"--global-only reads or writes only the global HOME source, without repository resolution; it requires global scope and no --expected-revision. This is a global-source view, not a project override: clone-local off still wins in ordinary status and later review operations.\n"

func contractR5ModeFlagUsage(operation string) string {
	return "Usage: lsh review mode " + operation + " [flags]\n\n" +
		"Read or set the user-controlled receipt-driven-development kill switch.\n\n" +
		"Flags:\n" +
		"  --cwd <value>\n      repository path (default \".\")\n" +
		"  --expected-revision <value>\n      exact clone-local revision this write replaces\n" +
		"  --global-only\n      read/write only the global HOME source; no repository resolution or project override (global scope only) (default \"false\")\n" +
		"  --json\n      emit the machine-readable review mode result (default \"false\")\n" +
		"  --scope <value>\n      mode source to write: global or clone (default \"global\")\n" +
		"  -h, --help\n      show this help\n"
}

func TestContractR5ReviewModeUsageAndParser(t *testing.T) {
	home := contractR5Home(t)
	for _, args := range [][]string{nil, {"help"}, {"-h"}, {"--help"}, {"help", "--json"}} {
		if out, err := contractR5Mode(t, args...); err != nil || out != contractR5ModeUsageLines {
			t.Errorf("%v: err %v\n%q", args, err, out)
		}
	}
	for _, operation := range []string{"enable", "disable", "status"} {
		if out, err := contractR5Mode(t, operation, "--help"); err != nil || out != contractR5ModeFlagUsage(operation) {
			t.Errorf("%s --help: err %v\n%q", operation, err, out)
		}
	}
	refusals := []struct {
		args    []string
		message string
		output  string
	}{
		{[]string{"toggle"}, `unknown review mode command "toggle"`, ""},
		{[]string{"Status"}, `unknown review mode command "Status"`, ""},
		{[]string{"status", "--bogus"}, "flag provided but not defined: -bogus", "flag provided but not defined: -bogus\n" + contractR5ModeFlagUsage("status")},
		{[]string{"status", "extra"}, `unexpected review mode argument "extra"`, ""},
		{[]string{"disable", "--scope", "both"}, `unknown review mode scope "both"`, ""},
		{[]string{"disable", "--scope", " x "}, `unknown review mode scope " x "`, ""},
		{[]string{"status", "--global-only", "--scope", "clone"}, "--global-only requires --scope global (the default) and cannot be combined with --expected-revision; run `lsh review mode help` for supported combinations", ""},
		{[]string{"enable", "--global-only", "--expected-revision="}, "--global-only requires --scope global (the default) and cannot be combined with --expected-revision; run `lsh review mode help` for supported combinations", ""},
	}
	for _, refusal := range refusals {
		out, err := contractR5Mode(t, refusal.args...)
		if contractR5ErrorText(err) != refusal.message || out != refusal.output {
			t.Errorf("%v: err %q\nout %q", refusal.args, contractR5ErrorText(err), out)
		}
	}
	if _, err := os.Stat(state.Path(home)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("refused review mode commands must not create the global state: %v", err)
	}
}

func TestContractR5ReviewModeOutputs(t *testing.T) {
	repo := contractR5Repo(t)
	home, _ := os.UserHomeDir()
	revision := regexp.MustCompile(`"revision": "sha256:[0-9a-f]{64}"`)

	out, err := contractR5Mode(t, "status", "--cwd", repo)
	if err != nil || out != contractR5Human("on", "default", "unset", "unset") {
		t.Fatalf("default status: %v\n%q", err, out)
	}
	out, err = contractR5Mode(t, "status", "--cwd", repo, "--json")
	if err != nil || out != contractR5ModeJSON("status", "both", "", "", "on", "default", "") {
		t.Fatalf("default status json: %v\n%s", err, out)
	}
	if _, err := os.Stat(state.Path(home)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("status must not create the global state: %v", err)
	}

	out, err = contractR5Mode(t, "disable", "--cwd", repo, "--scope", "clone", "--json")
	if err != nil || !revision.MatchString(out) {
		t.Fatalf("clone disable json: %v\n%s", err, out)
	}
	if normalized := revision.ReplaceAllString(out, `"revision": "R"`); normalized != contractR5ModeJSON("disable", "clone", "", "off", "off", "clone_local", "R") {
		t.Fatalf("clone disable json shape:\n%s", normalized)
	}
	if out, err = contractR5Mode(t, "status", "--cwd", repo); err != nil || out != contractR5Human("off", "clone_local", "unset", "off") {
		t.Fatalf("status after clone disable: %v\n%q", err, out)
	}
	// Enabling the clone scope clears the clone opinion rather than asserting on.
	if out, err = contractR5Mode(t, "enable", "--cwd", repo, "--scope", " clone "); err != nil || out != contractR5Human("on", "default", "unset", "unset") {
		t.Fatalf("clone enable: %v\n%q", err, out)
	}

	if out, err = contractR5Mode(t, "disable", "--cwd", repo); err != nil || out != contractR5Human("off", "global", "off", "unset") {
		t.Fatalf("global disable: %v\n%q", err, out)
	}
	persisted, err := state.Read(home)
	if err != nil || persisted.RDDMode != "off" || persisted.RDDModeRecordedAt == nil {
		t.Fatalf("global disable persisted %+v (%v)", persisted, err)
	}

	out, err = contractR5Mode(t, "enable", "--cwd", repo, "--scope", "clone")
	if !errors.Is(err, reviewtransaction.ErrRDDDisabled) {
		t.Fatalf("clone enable under global off = %v", err)
	}
	wantNote := contractR5Human("off", "global", "off", "unset") +
		"  note:        a clone-local override can only disable, so this cleared the clone's off opinion and the global switch still decides; run `lsh review mode enable --scope global` to turn receipt-driven development on\n"
	if out != wantNote {
		t.Fatalf("clone enable under global off printed\n%q", out)
	}

	nonRepo := t.TempDir()
	if out, err = contractR5Mode(t, "status", "--cwd", nonRepo, "--json"); err != nil || out != contractR5ModeJSON("status", "both", "off", "", "off", "global", "") {
		t.Fatalf("status outside a repository: %v\n%s", err, out)
	}
	out, err = contractR5Mode(t, "disable", "--scope", "clone", "--cwd", nonRepo)
	if contractR5ErrorText(err) != "clone-local review mode requires a Git repository; rerun the original command with --cwd pointing at the intended repository, or use `lsh review mode enable --scope global` or `lsh review mode disable --scope global` for machine-wide state" ||
		out != "receipt-driven development: unavailable (the review mode could not be resolved)\n" {
		t.Fatalf("clone disable outside a repository: %v\n%q", err, out)
	}
	// A global write outside any repository succeeds; there is no clone to clear.
	if out, err = contractR5Mode(t, "enable", "--cwd", nonRepo); err != nil || out != contractR5Human("on", "global", "on", "unset") {
		t.Fatalf("global enable outside a repository: %v\n%q", err, out)
	}
	if out, err = contractR5Mode(t, "status", "--global-only", "--json"); err != nil || out != contractR5ModeJSON("status", "global", "on", "", "on", "global", "") {
		t.Fatalf("global-only status: %v\n%s", err, out)
	}
}

func TestContractR5ReviewModeUnreadableGlobalValue(t *testing.T) {
	repo := contractR5Repo(t)
	home, _ := os.UserHomeDir()
	statePath := state.Path(home)
	if err := os.MkdirAll(filepath.Dir(statePath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statePath, []byte(`{"rdd_mode":"maybe"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	message := func(suffix string) string {
		return "the global value in " + statePath + " is not a mode this product can read; an unreadable switch is not a disabled switch, so receipt-driven development stays managed until the value is overwritten: run `lsh review mode enable --scope=global" + suffix + "` to turn reviews on, or `lsh review mode disable --scope=global" + suffix + "` to turn them off"
	}
	const unavailable = "receipt-driven development: unavailable (the review mode could not be resolved)\n"

	out, err := contractR5Mode(t, "status", "--cwd", repo)
	var unreadable *ReviewModeUnreadableError
	if !errors.As(err, &unreadable) || err.Error() != message("") || out != unavailable {
		t.Fatalf("status with unreadable global: %v\n%q", err, out)
	}
	if !errors.Is(err, reviewtransaction.ErrRDDModeUnknown) {
		t.Fatalf("the unreadable refusal must wrap the resolver cause: %v", err)
	}
	out, _ = contractR5Mode(t, "status", "--cwd", repo, "--json")
	if out != contractR5ModeJSON("status", "both", "", "", "off", "global", "") {
		t.Fatalf("fail-closed json projection:\n%s", out)
	}
	out, err = contractR5Mode(t, "status", "--global-only")
	if contractR5ErrorText(err) != message(" --global-only") || out != unavailable {
		t.Fatalf("global-only status with unreadable global: %v\n%q", err, out)
	}
	if !errors.Is(err, reviewtransaction.ErrRDDModeUnknown) {
		t.Fatalf("global-only refusal must wrap ErrRDDModeUnknown: %v", err)
	}
	// An unreadable switch is not a disabled switch.
	if disabled, err := reviewDrivenDevelopmentDisabled(context.Background(), repo); disabled || err != nil {
		t.Fatalf("unreadable switch read as disabled=%v err=%v", disabled, err)
	}
	// Following the named repair overwrites the value.
	before := time.Now().UTC().Add(-time.Second)
	out, err = contractR5Mode(t, "enable", "--global-only", "--json")
	if err != nil || out != contractR5ModeJSON("enable", "global", "on", "", "on", "global", "") {
		t.Fatalf("global-only enable: %v\n%s", err, out)
	}
	persisted, err := state.Read(home)
	if err != nil || persisted.RDDMode != "on" || persisted.RDDModeRecordedAt == nil || persisted.RDDModeRecordedAt.Before(before) {
		t.Fatalf("global-only enable persisted %+v (%v)", persisted, err)
	}
}

func TestContractR5ReviewModeErrorTexts(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{&ReviewModeUnreadableError{Scopes: []ReviewModeUnreadableScope{{Scope: "global", Path: "/h/state.json", Repo: "/r"}}},
			"the global value in /h/state.json is not a mode this product can read; an unreadable switch is not a disabled switch, so receipt-driven development stays managed until the value is overwritten: run `lsh review mode enable --scope=global` to turn reviews on, or `lsh review mode disable --scope=global` to turn them off"},
		{&ReviewModeUnreadableError{Scopes: []ReviewModeUnreadableScope{{Scope: "clone", Path: "/r/.git/lsh/m", Repo: "/r"}}},
			"the clone-local value in /r/.git/lsh/m is not a mode this product can read; an unreadable switch is not a disabled switch, so receipt-driven development stays managed until the value is overwritten: run `lsh review mode enable --scope=clone --cwd /r` to turn reviews on, or `lsh review mode disable --scope=clone --cwd /r` to turn them off"},
		{&ReviewModeUnreadableError{Scopes: []ReviewModeUnreadableScope{{Scope: "global", Path: "/h/state.json", Repo: "/r"}, {Scope: "clone", Path: "/r/.git/lsh/m", Repo: "/r"}}},
			"both review mode sources hold a value this product cannot read as a mode: the global value in /h/state.json and the clone-local value in /r/.git/lsh/m; an unreadable switch is not a disabled switch, so receipt-driven development stays managed until the value is overwritten: run `lsh review mode enable --scope=global` and `lsh review mode enable --scope=clone --cwd /r` to turn reviews on, or `lsh review mode disable --scope=global` and `lsh review mode disable --scope=clone --cwd /r` to turn them off"},
		{&ReviewModeUnreadableError{Scopes: []ReviewModeUnreadableScope{{Scope: "global", Path: "/h/state.json", GlobalOnly: true}}},
			"the global value in /h/state.json is not a mode this product can read; an unreadable switch is not a disabled switch, so receipt-driven development stays managed until the value is overwritten: run `lsh review mode enable --scope=global --global-only` to turn reviews on, or `lsh review mode disable --scope=global --global-only` to turn them off"},
		{&reviewModeUnsafePathError{Path: "/a b/it's"},
			"the clone-local review mode path \"/a b/it's\" is unsafe; run `chmod 600 '/a b/it'\"'\"'s'`, then rerun the original command"},
		{&reviewModeUnsafePathError{Path: "/a", Directory: true},
			"the clone-local review mode path \"/a\" is unsafe; run `chmod 700 '/a'`, then rerun the original command"},
		{&reviewModePrivateModeIneffectiveError{Path: "/a b"},
			"the clone-local review mode path \"/a b\" cannot be made private: the filesystem hosting it does not persist POSIX permission modes (WSL DrvFS without the metadata option, exFAT, and SMB without POSIX extensions all behave this way), so chmod cannot repair it; remount the drive with POSIX metadata enabled or move the repository to a filesystem that does, then rerun the original command"},
		{&reviewModeRepositoryRequiredError{},
			"clone-local review mode requires a Git repository; rerun the original command with --cwd pointing at the intended repository, or use `lsh review mode enable --scope global` or `lsh review mode disable --scope global` for machine-wide state"},
	}
	for _, c := range cases {
		if got := c.err.Error(); got != c.want {
			t.Errorf("error text\n got %q\nwant %q", got, c.want)
		}
	}
	unsupported := &reviewtransaction.UnsupportedAuthorityFilesystemError{Path: "/x", Filesystem: "smbfs", Remote: true}
	if got := (&reviewModeUnsupportedFilesystemError{Refusal: unsupported}).Error(); got != "the clone-local review mode is unavailable: "+unsupported.Error() {
		t.Errorf("unsupported filesystem text %q", got)
	}
	if got := quotePOSIXShellToken("a'b"); got != `'a'"'"'b'` {
		t.Errorf("quotePOSIXShellToken = %s", got)
	}

	// Classification of resolver failures, in priority order.
	plain := errors.New("plain")
	if reviewModeUnsupportedFilesystemRefusal(plain) != nil || reviewModeUnsafePathRefusal(plain) != nil || reviewModeRepositoryRequiredRefusal(plain) != nil {
		t.Fatal("an unclassified failure must map to no typed refusal")
	}
	if err := reviewModeUnreadable(context.Background(), t.TempDir(), reviewtransaction.RDDGlobalMode{}, nil); err != nil {
		t.Fatalf("no failure stays nil: %v", err)
	}
	wrappedUnsafe := &reviewtransaction.UnsafeRARPathError{Path: "/p", Directory: true, Cause: plain}
	var unsafe *reviewModeUnsafePathError
	if err := reviewModeUnsafePathRefusal(wrappedUnsafe); !errors.As(err, &unsafe) || unsafe.Path != "/p" || !unsafe.Directory || !errors.Is(err, plain) {
		t.Fatalf("unsafe path refusal = %#v", err)
	}
	ineffectiveCause := &reviewtransaction.UnsafeRARPathError{Path: "/q", Cause: &reviewtransaction.PrivateModeIneffectiveError{Path: "/other"}}
	var ineffective *reviewModePrivateModeIneffectiveError
	if err := reviewModeUnsafePathRefusal(ineffectiveCause); !errors.As(err, &ineffective) || ineffective.Path != "/q" {
		t.Fatalf("private-mode-ineffective refusal = %#v", err)
	}
	var unsupportedRefusal *reviewModeUnsupportedFilesystemError
	if err := reviewModeUnreadable(context.Background(), t.TempDir(), reviewtransaction.RDDGlobalMode{}, unsupported); !errors.As(err, &unsupportedRefusal) || !errors.Is(err, unsupported) {
		t.Fatalf("unsupported filesystem refusal = %#v", err)
	}
}

func TestContractR5ReviewModeStatusProjections(t *testing.T) {
	on, off, unset := reviewtransaction.RDDModeOn, reviewtransaction.RDDModeOff, reviewtransaction.RDDModeUnset
	status := func(global, clone, effective reviewtransaction.RDDMode, source reviewtransaction.RDDModeSource) reviewtransaction.RDDModeStatus {
		return reviewtransaction.RDDModeStatus{Schema: reviewtransaction.RDDModeStatusSchema, Global: global, CloneLocal: clone, Effective: effective, Source: source}
	}
	resolved := []struct {
		status reviewtransaction.RDDModeStatus
		want   bool
	}{
		{status(unset, unset, on, reviewtransaction.RDDModeSourceDefault), true},
		{status(unset, unset, off, reviewtransaction.RDDModeSourceDefault), false},
		{status(on, unset, on, reviewtransaction.RDDModeSourceDefault), false},
		{status(off, unset, off, reviewtransaction.RDDModeSourceGlobal), true},
		{status(unset, unset, off, reviewtransaction.RDDModeSourceGlobal), false},
		{status(unset, off, off, reviewtransaction.RDDModeSourceCloneLocal), true},
		{status(off, unset, off, reviewtransaction.RDDModeSourceCloneLocal), false},
		{status(on, off, off, ""), false},
	}
	for _, c := range resolved {
		if got := reviewModeStatusResolved(c.status); got != c.want {
			t.Errorf("reviewModeStatusResolved(%+v) = %v", c.status, got)
		}
	}
	globalOnly := []struct {
		value string
		want  reviewtransaction.RDDModeStatus
	}{
		{"", status(unset, unset, on, reviewtransaction.RDDModeSourceDefault)},
		{"  ", status(unset, unset, on, reviewtransaction.RDDModeSourceDefault)},
		{"on", status(on, unset, on, reviewtransaction.RDDModeSourceGlobal)},
		{" off ", status(off, unset, off, reviewtransaction.RDDModeSourceGlobal)},
		{"maybe", status(unset, unset, off, reviewtransaction.RDDModeSourceDefault)},
		{"ON", status(unset, unset, off, reviewtransaction.RDDModeSourceDefault)},
	}
	for _, c := range globalOnly {
		if got := globalOnlyReviewModeStatus(reviewtransaction.RDDGlobalMode{Value: c.value}); got != c.want {
			t.Errorf("globalOnlyReviewModeStatus(%q) = %+v", c.value, got)
		}
	}
	if reviewModeLabel(unset) != "unset" || reviewModeLabel(on) != "on" || reviewModeLabel("weird") != "weird" {
		t.Fatal("reviewModeLabel")
	}
	scope := ReviewModeUnreadableScope{Scope: "clone", Repo: "/r", GlobalOnly: true}
	if got := strings.Join(scope.commands(), "|"); got != "`lsh review mode enable --scope=clone --global-only --cwd /r`|`lsh review mode disable --scope=clone --global-only --cwd /r`" {
		t.Fatalf("commands = %s", got)
	}
}

func TestContractR5KillSwitchGates(t *testing.T) {
	repo := contractR5Repo(t)
	ctx := context.Background()
	if root, err := resolveReviewMutationRoot(ctx, repo); err != nil || root != repo {
		t.Fatalf("mutation root while on = %q, %v", root, err)
	}
	if disabled, err := reviewDrivenDevelopmentDisabled(ctx, repo); disabled || err != nil {
		t.Fatalf("disabled while on = %v, %v", disabled, err)
	}
	if _, err := contractR5Mode(t, "disable", "--cwd", repo); err != nil {
		t.Fatal(err)
	}
	const mutate = "receipt-driven development is disabled: advancing an existing review is rejected because the global mode source keeps it off; the review is frozen, not discarded; turn reviews on with lsh review mode enable --scope=global to continue it from where it stopped"
	const start = "receipt-driven development is disabled: start is rejected because the global mode source keeps it off; turn reviews on with lsh review mode enable --scope=global"
	root, err := resolveReviewMutationRoot(ctx, repo)
	if root != "" || contractR5ErrorText(err) != mutate || !errors.Is(err, reviewtransaction.ErrRDDDisabled) {
		t.Fatalf("mutation root while off = %q, %v", root, err)
	}
	if err := authorizeReviewAuthorityMutation(ctx, repo); contractR5ErrorText(err) != mutate {
		t.Fatalf("authorizeReviewAuthorityMutation while off = %v", err)
	}
	if _, err := resolveReviewOperationRoot(ctx, repo, reviewtransaction.RDDOperationStart); contractR5ErrorText(err) != start {
		t.Fatalf("start root while off = %v", err)
	}
	for _, operation := range []reviewtransaction.RDDOperation{reviewtransaction.RDDOperationAbandon, reviewtransaction.RDDOperationRead} {
		if root, err := resolveReviewOperationRoot(ctx, repo, operation); err != nil || root != repo {
			t.Fatalf("%s root while off = %q, %v", operation, root, err)
		}
	}
	if disabled, err := reviewDrivenDevelopmentDisabled(ctx, repo); !disabled || err != nil {
		t.Fatalf("disabled while off = %v, %v", disabled, err)
	}
	// Root resolution precedes the switch: outside a repository the resolver error wins.
	if _, err := resolveReviewMutationRoot(ctx, t.TempDir()); err == nil || errors.Is(err, reviewtransaction.ErrRDDDisabled) {
		t.Fatalf("mutation root outside a repository = %v", err)
	}
}

func contractR5Drive(t *testing.T, repo string, interactive, negotiated bool, input string) (string, error) {
	t.Helper()
	var console bytes.Buffer
	previous := reviewConsole
	reviewConsole = func() reviewConsentSession {
		return reviewConsentSession{Interactive: interactive, Input: strings.NewReader(input), Output: &console}
	}
	defer func() { reviewConsole = previous }()
	err := authorizeReviewStartConsent(context.Background(), repo, reviewtransaction.RiskAssessment{Level: reviewtransaction.RiskMedium}, reviewConsentModeNone, negotiated)
	return console.String(), err
}

func TestContractR5ConsentConsoleCeremony(t *testing.T) {
	repo := contractR5Repo(t)
	ctx := context.Background()
	const prompt = "lsh can review this change before you call it done.\n" +
		"Why: Review can help detect regressions in these changes.\n" +
		"Reviewing takes a little longer and makes the result safer.\n" +
		"  1) Review this change\n  2) Skip this time\n" +
		"To turn reviews off for good, run 'lsh review mode disable'.\n" +
		"Choose 1 or 2 [1]: "
	asked := func() bool {
		value, err := reviewtransaction.RDDConsentAsked(ctx, repo)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	steps := []struct {
		interactive, negotiated bool
		input, console, err     string
		asked                   bool
	}{
		{true, false, "x\n", prompt + "lsh did not recognize that answer, so it reviewed this change and will ask again next time.\n", "<nil>", false},
		{true, false, "", prompt + "lsh could not read an answer, so it reviewed this change and will ask again next time.\n", "<nil>", false},
		// Without a resolvable session, answer 3 is not an offered answer.
		{true, false, "3\n", prompt + "lsh did not recognize that answer, so it reviewed this change and will ask again next time.\n", "<nil>", false},
		{true, false, "2\n", prompt + "Review skipped for this candidate at your request. It will be offered again on the next change.\n", "review declined for this candidate: the next candidate is asked again", false},
		// A negotiated non-interactive run is silent and consumes nothing.
		{false, true, "", "", "<nil>", false},
		{false, false, "", "lsh reviewed this change without asking, because this session has no terminal to answer on. Run 'lsh review mode disable' to turn reviews off, or 'lsh review mode status' to see the current setting.\n", "<nil>", false},
		{false, false, "", "", "<nil>", false},
		{true, false, "\n", prompt, "<nil>", true},
		{true, false, "2\n", "", "<nil>", true},
	}
	for i, step := range steps {
		if i == 5 {
			if shown, err := reviewConsentNoticeAlreadyShown(ctx, repo); shown || err != nil {
				t.Fatalf("notice marker present before the first non-interactive run: %v %v", shown, err)
			}
		}
		console, err := contractR5Drive(t, repo, step.interactive, step.negotiated, step.input)
		if console != step.console || contractR5ErrorText(err) != step.err || asked() != step.asked {
			t.Fatalf("step %d: err %v asked %v\nconsole %q", i, err, asked(), console)
		}
		if step.err != "<nil>" && !errors.Is(err, errReviewDeclinedForCandidate) {
			t.Fatalf("step %d: decline must wrap errReviewDeclinedForCandidate", i)
		}
	}
	lease, err := reviewtransaction.OpenRepositoryIdentityLease(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(lease.Identity().GitCommonDir, "lsh", "review-mode", "non-interactive-notice-shown")
	info, err := os.Stat(marker)
	if err != nil || info.Mode().Perm() != 0o644 {
		t.Fatalf("notice marker %v %v", info, err)
	}
	payload, _ := os.ReadFile(marker)
	if _, err := time.Parse(time.RFC3339Nano, strings.TrimSuffix(string(payload), "\n")); err != nil || !strings.HasSuffix(string(payload), "\n") {
		t.Fatalf("notice marker content %q", payload)
	}
	// Low risk never asks, whatever the console says; the declared modes never
	// touch the console.
	var console bytes.Buffer
	previous := reviewConsole
	reviewConsole = func() reviewConsentSession {
		return reviewConsentSession{Interactive: true, Input: strings.NewReader("2\n"), Output: &console}
	}
	defer func() { reviewConsole = previous }()
	if err := authorizeReviewStartConsent(ctx, repo, reviewtransaction.RiskAssessment{Level: reviewtransaction.RiskLow}, reviewConsentModeNone, false); err != nil || console.Len() != 0 {
		t.Fatalf("low risk consent = %v %q", err, console.String())
	}
	declared := map[reviewStartConsentMode]string{
		reviewConsentModeGranted:        "<nil>",
		reviewConsentModeRelay:          "the review consent question awaits a relayed answer; rerun lsh review start with --consent granted or --consent declined for the exact frozen candidate",
		reviewConsentModeGrantedSession: "review session permission is unavailable: no Claude Code session could be resolved",
	}
	for mode, want := range declared {
		err := authorizeReviewStartConsent(ctx, repo, reviewtransaction.RiskAssessment{Level: reviewtransaction.RiskHigh}, mode, true)
		if contractR5ErrorText(err) != want || console.Len() != 0 {
			t.Fatalf("%q consent = %v (console %q)", mode, err, console.String())
		}
	}
}

func TestContractR5AuthorizeReviewStartOrder(t *testing.T) {
	repo := contractR5Repo(t)
	ctx := context.Background()
	medium := reviewtransaction.RiskAssessment{Level: reviewtransaction.RiskMedium}
	low := reviewtransaction.RiskAssessment{Level: reviewtransaction.RiskLow}
	prepared := 0
	counting := func() (reviewtransaction.CompactAtomicStartRequest, error) {
		prepared++
		return reviewtransaction.CompactAtomicStartRequest{}, nil
	}
	if _, err := contractR5Mode(t, "disable", "--cwd", repo); err != nil {
		t.Fatal(err)
	}
	_, err := authorizeReviewStart(ctx, repo, medium, reviewConsentModeGranted, true, "claude-code", counting)
	if contractR5ErrorText(err) != "receipt-driven development is disabled: start is rejected because the global mode source keeps it off; turn reviews on with lsh review mode enable --scope=global" || prepared != 0 {
		t.Fatalf("start while off = %v (prepared %d)", err, prepared)
	}
	if _, err := contractR5Mode(t, "enable", "--cwd", repo); err != nil {
		t.Fatal(err)
	}
	_, err = authorizeReviewStart(ctx, repo, low, reviewConsentModeDeclined, true, "claude-code", counting)
	if err != errReviewConsentDeclineWithoutQuestion || err.Error() != "this low-risk candidate asks no consent question, so there is nothing to decline; rerun lsh review start without --consent" || prepared != 0 {
		t.Fatalf("low declined = %v", err)
	}
	_, err = authorizeReviewStart(ctx, repo, medium, reviewConsentModeDeclined, true, "claude-code", counting)
	if contractR5ErrorText(err) != "review declined for this candidate: the next candidate is asked again" || !errors.Is(err, errReviewDeclinedForCandidate) || prepared != 0 {
		t.Fatalf("medium declined = %v", err)
	}
	prepareErr := errors.New("prepare failed")
	_, err = authorizeReviewStart(ctx, repo, medium, reviewConsentModeRelay, true, "claude-code", func() (reviewtransaction.CompactAtomicStartRequest, error) {
		return reviewtransaction.CompactAtomicStartRequest{}, prepareErr
	})
	if err != prepareErr {
		t.Fatalf("prepare failure = %v", err)
	}
	_, err = authorizeReviewStart(ctx, repo, medium, reviewConsentModeRelay, true, "claude-code", counting)
	if err != errReviewConsentQuestionRequired || prepared != 1 {
		t.Fatalf("relay = %v (prepared %d)", err, prepared)
	}
	_, err = authorizeReviewStart(ctx, repo, medium, reviewConsentModeGrantedSession, true, "claude-code", counting)
	var preflight *reviewIntegrationPreflightError
	if !errors.As(err, &preflight) || !errors.Is(err, errReviewSessionUnavailable) {
		t.Fatalf("granted-session without a session = %v", err)
	}
	reason := preflight.classification()
	if reason.Code != "session_permission_unavailable" || reason.NextAction != "review.start" ||
		reason.Message != "The review session permission cannot be remembered because no Claude Code session could be resolved; answer this candidate with the granted or declined choice instead." {
		t.Fatalf("granted-session classification = %+v", reason)
	}
	got, err := authorizeReviewStart(ctx, repo, medium, reviewConsentModeGranted, true, "claude-code", func() (reviewtransaction.CompactAtomicStartRequest, error) {
		return reviewtransaction.CompactAtomicStartRequest{TracePath: "trace-x"}, nil
	})
	if err != nil || got.TracePath != "trace-x" {
		t.Fatalf("granted = %+v, %v", got, err)
	}
}

func contractR5Reasons() []reviewtransaction.RiskReason {
	return []reviewtransaction.RiskReason{
		{Code: reviewtransaction.RiskReasonServiceToken, Path: "a"},
		{Code: reviewtransaction.RiskReasonShellSource, Path: "b"},
		{Code: reviewtransaction.RiskReasonProcessBoundary, Path: "c"},
		{Code: reviewtransaction.RiskReasonProcessScanLimit},
		{Code: reviewtransaction.RiskReasonDangerousSink, Path: " "},
		{Code: reviewtransaction.RiskReasonAgentEscalation},
		{Code: reviewtransaction.RiskReasonExecutableMode, Path: "d"},
		{Code: reviewtransaction.RiskReasonExecutableChange, Path: "e"},
		{Code: reviewtransaction.RiskReasonConfigurationChange, Path: "f"},
		{Code: reviewtransaction.RiskReasonHotPath, Signal: reviewtransaction.SignalAuth, Path: "g"},
		{Code: reviewtransaction.RiskReasonHotPath, Signal: reviewtransaction.SignalSecurity},
		{Code: reviewtransaction.RiskReasonHotPath, Signal: reviewtransaction.SignalPayments},
		{Code: reviewtransaction.RiskReasonHotPath, Signal: reviewtransaction.SignalDataExposure},
		{Code: reviewtransaction.RiskReasonHotPath, Signal: reviewtransaction.SignalDataLoss},
		{Code: reviewtransaction.RiskReasonHotPath, Signal: reviewtransaction.SignalPermissions},
		{Code: reviewtransaction.RiskReasonHotPath, Signal: reviewtransaction.SignalUpdate},
		{Code: reviewtransaction.RiskReasonHotPath, Signal: reviewtransaction.SignalShellProcess},
		{Code: reviewtransaction.RiskReasonHotPath, Signal: reviewtransaction.SignalDangerousSink},
		{Code: reviewtransaction.RiskReasonHotPath},
		{Code: reviewtransaction.RiskReasonEmptyContent, Path: "h.bin"},
		{Code: reviewtransaction.RiskReasonEmptyContent},
		{Code: reviewtransaction.RiskReasonLargeChange, Path: "i"},
		{Code: reviewtransaction.RiskReasonNonExecutableOnly},
	}
}

type contractR5Category struct {
	reasons []reviewtransaction.RiskReason
	en, es  string
}

func TestContractR5ConsentWordingSources(t *testing.T) {
	english := []string{
		"service credentials in a", "shell scripting in b", "code that starts other processes in c", "code that starts other processes",
		"a dangerous code pattern", "the agent that made this change flagged it as high risk", "an executable permission change in d",
		"an executable change in e", "a configuration change in f", "authentication in g", "security", "payments", "data exposure",
		"data loss", "permissions", "the update path", "shell or process execution", "a sensitive area", "a sensitive area",
		"h.bin, an empty file whose type cannot be determined from its content",
	}
	spanish := []string{
		"credenciales de servicio en a", "scripts de shell en b", "código que inicia otros procesos en c", "código que inicia otros procesos",
		"un patrón de código peligroso", "el agente que hizo este cambio lo marcó como de alto riesgo", "un cambio de permiso ejecutable en d",
		"un cambio ejecutable en e", "un cambio de configuración en f", "autenticación en g", "seguridad", "pagos", "exposición de datos",
		"pérdida de datos", "permisos", "la ruta de actualización", "ejecución de shell o procesos", "un área sensible", "un área sensible",
		"h.bin, un archivo vacío cuyo tipo no puede determinarse por su contenido",
	}
	if got := reviewConsentEvidencePhrases(contractR5Reasons()); strings.Join(got, "|") != strings.Join(english, "|") {
		t.Fatalf("english phrases\n%q", got)
	}
	if got := reviewConsentSpanishEvidencePhrases(contractR5Reasons()); strings.Join(got, "|") != strings.Join(spanish, "|") {
		t.Fatalf("spanish phrases\n%q", got)
	}
	if reviewConsentEvidencePhrases([]reviewtransaction.RiskReason{{Code: reviewtransaction.RiskReasonLargeChange}}) != nil {
		t.Fatal("no speakable reason must yield nil")
	}

	signals := func(values ...reviewtransaction.RiskSignal) []reviewtransaction.RiskReason {
		var reasons []reviewtransaction.RiskReason
		for _, value := range values {
			reasons = append(reasons, reviewtransaction.RiskReason{Code: reviewtransaction.RiskReasonLargeChange, Signal: value})
		}
		return reasons
	}
	const (
		securityEN  = "Review can help identify potential security issues."
		securityES  = "La revisión puede ayudar a identificar posibles problemas de seguridad."
		behaviorEN  = "Review can help detect regressions in these changes."
		behaviorES  = "La revisión puede ayudar a detectar regresiones en estos cambios."
		executionEN = "Review can help detect execution issues in these changes."
		executionES = "La revisión puede ayudar a detectar problemas de ejecución en estos cambios."
		updatesEN   = "Review can help detect update-related issues."
		updatesES   = "La revisión puede ayudar a detectar problemas relacionados con las actualizaciones."
	)
	categories := []contractR5Category{
		{signals(reviewtransaction.SignalUpdate, reviewtransaction.SignalShellProcess, reviewtransaction.SignalPermissions), securityEN, securityES},
		{signals(reviewtransaction.SignalUpdate, reviewtransaction.SignalShellProcess), executionEN, executionES},
		{signals(reviewtransaction.SignalDangerousSink, reviewtransaction.SignalUpdate), updatesEN, updatesES},
		{signals(reviewtransaction.SignalDangerousSink, reviewtransaction.SignalAgentEscalation), behaviorEN, behaviorES},
		{nil, behaviorEN, behaviorES},
	}
	for _, signal := range []reviewtransaction.RiskSignal{reviewtransaction.SignalAuth, reviewtransaction.SignalSecurity, reviewtransaction.SignalPayments, reviewtransaction.SignalDataExposure, reviewtransaction.SignalDataLoss, reviewtransaction.SignalPermissions} {
		categories = append(categories, contractR5Category{signals(signal), securityEN, securityES})
	}
	for _, c := range categories {
		assessment := reviewtransaction.RiskAssessment{Level: reviewtransaction.RiskHigh, Reasons: c.reasons}
		if reviewConsentReason(assessment) != c.en || reviewConsentSpanishReason(assessment) != c.es {
			t.Errorf("category for %+v = %q / %q", c.reasons, reviewConsentReason(assessment), reviewConsentSpanishReason(assessment))
		}
	}

	pathReasons := []reviewtransaction.RiskReason{{Code: reviewtransaction.RiskReasonShellSource, Path: "x.sh"}}
	if got := reviewConsentRiskEvidence(reviewtransaction.RiskAssessment{Level: reviewtransaction.RiskMedium, Reasons: pathReasons}); strings.Join(got, "|") != "this change is not purely passive documentation, so it gets one consolidated review.|shell scripting in x.sh" {
		t.Fatalf("medium evidence %q", got)
	}
	if got := reviewConsentSpanishRiskEvidence(reviewtransaction.RiskAssessment{Level: reviewtransaction.RiskMedium}); strings.Join(got, "|") != "este cambio no es documentación puramente pasiva, por lo que recibe una revisión consolidada." {
		t.Fatalf("spanish medium evidence %q", got)
	}
	if got := reviewConsentRiskEvidence(reviewtransaction.RiskAssessment{Level: reviewtransaction.RiskHigh, Reasons: pathReasons}); strings.Join(got, "|") != "shell scripting in x.sh" {
		t.Fatalf("high evidence %q", got)
	}
	if reviewConsentRiskEvidence(reviewtransaction.RiskAssessment{Level: reviewtransaction.RiskLow, Reasons: pathReasons}) != nil ||
		reviewConsentSpanishRiskEvidence(reviewtransaction.RiskAssessment{Level: reviewtransaction.RiskLow, Reasons: pathReasons}) != nil {
		t.Fatal("low evidence must be nil")
	}

	security := reviewtransaction.RiskAssessment{Level: reviewtransaction.RiskHigh, Reasons: signals(reviewtransaction.SignalAuth)}
	const head = "lsh can review this change before you call it done.\nWhy: Review can help identify potential security issues.\nReviewing takes a little longer and makes the result safer.\n  1) Review this change\n  2) Skip this time\n"
	if got := reviewConsentPrompt(security); got != head+"To turn reviews off for good, run 'lsh review mode disable'.\nChoose 1 or 2 [1]: " {
		t.Fatalf("prompt %q", got)
	}
	if got := reviewConsentPromptWithSession(security); got != head+"  3) Review and allow this session\nTo turn reviews off for good, run 'lsh review mode disable'.\nChoose 1, 2, or 3 [1]: " {
		t.Fatalf("session prompt %q", got)
	}

	answers := []struct{ input, answer, err string }{
		{"", "", "EOF"}, {"\n", "1", "<nil>"}, {"  2  \n", "2", "<nil>"}, {"3", "3", "<nil>"}, {"a\nb\n", "a", "<nil>"}, {" \t", "", "EOF"},
	}
	for _, c := range answers {
		answer, err := readReviewConsentAnswer(strings.NewReader(c.input))
		if answer != c.answer || contractR5ErrorText(err) != c.err {
			t.Errorf("readReviewConsentAnswer(%q) = %q, %v", c.input, answer, err)
		}
	}
	if _, err := readReviewConsentAnswer(nil); contractR5ErrorText(err) != "review consent console has no input" {
		t.Fatalf("nil console input = %v", err)
	}
	locales := []struct{ value, want, err string }{
		{"", "en", "<nil>"}, {" en ", "en", "<nil>"}, {"es", "es", "<nil>"}, {"ES", "", "review consent locale must be en or es"}, {"fr", "", "review consent locale must be en or es"},
	}
	for _, c := range locales {
		got, err := normalizeReviewConsentLocale(c.value)
		if string(got) != c.want || contractR5ErrorText(err) != c.err {
			t.Errorf("normalizeReviewConsentLocale(%q) = %q, %v", c.value, got, err)
		}
	}
}

const contractR5EnvelopeEnglish = `{
  "schema": "lsh.review-integration.consent/v3",
  "contract": "lsh.review-integration/v2",
  "operation": "review.start",
  "action": "consent_required",
  "agent": "claude-code",
  "blocking": true,
  "target_identity": "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
  "projection": "workspace",
  "risk_level": "high",
  "changed_files": 2,
  "changed_lines": 7,
  "headline": "lsh can review this change before you call it done.",
  "reason": "Review can help identify potential security issues.",
  "value": "Reviewing takes a little longer and makes the result safer.",
  "risk_evidence": [
    "authentication in auth/login.go",
    "shell scripting in run.sh",
    "empty.bin, an empty file whose type cannot be determined from its content"
  ],
  "choices": [
    {
      "answer": "granted",
      "label": "Review this change",
      "effect": "Reviews only this change; later medium- or high-risk changes ask again, and delivery needs separate approval.",
      "invocation": "lsh review start --contract lsh.review-integration/v2 --cwd /r --target sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa --consent granted"
    },
    {
      "answer": "declined",
      "label": "Skip this time",
      "effect": "Skips only this change; no review record is created, and future reviews stay enabled.",
      "invocation": "lsh review start --contract lsh.review-integration/v2 --cwd /r --target sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa --consent declined"
    },
    {
      "answer": "granted-session",
      "label": "Review and allow this session",
      "effect": "Reviews this change and skips this question for the rest of this Claude Code session in this repository; every other review gate still applies. Revoke with 'lsh review consent revoke'.",
      "invocation": "lsh review start --contract lsh.review-integration/v2 --cwd /r --target sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa --consent granted-session"
    }
  ],
  "off_path": {
    "note": "To turn reviews off for good, run 'lsh review mode disable'.",
    "command": "lsh review mode disable"
  }
}`

const contractR5EnvelopeSpanish = `{
  "schema": "lsh.review-integration.consent/v3",
  "contract": "lsh.review-integration/v2",
  "operation": "review.start",
  "action": "consent_required",
  "agent": "claude-code",
  "blocking": true,
  "target_identity": "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
  "projection": "workspace",
  "risk_level": "high",
  "changed_files": 2,
  "changed_lines": 7,
  "headline": "lsh puede revisar este cambio antes de que lo des por terminado.",
  "reason": "La revisión puede ayudar a identificar posibles problemas de seguridad.",
  "value": "La revisión lleva un poco más de tiempo y hace que el resultado sea considerablemente más seguro.",
  "risk_evidence": [
    "autenticación en auth/login.go",
    "scripts de shell en run.sh",
    "empty.bin, un archivo vacío cuyo tipo no puede determinarse por su contenido"
  ],
  "choices": [
    {
      "answer": "granted",
      "label": "Revisar este cambio",
      "effect": "Revisa solo este cambio; los cambios posteriores de riesgo medio o alto vuelven a pedir confirmación y la entrega requiere otra aprobación.",
      "invocation": "lsh review start --contract lsh.review-integration/v2 --cwd /r --target sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa --consent granted"
    },
    {
      "answer": "declined",
      "label": "Omitir esta vez",
      "effect": "Omite solo este cambio; no crea un registro de revisión y las revisiones futuras siguen activas.",
      "invocation": "lsh review start --contract lsh.review-integration/v2 --cwd /r --target sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa --consent declined"
    },
    {
      "answer": "granted-session",
      "label": "Revisar y permitir esta sesión",
      "effect": "Revisa este cambio y no vuelve a preguntar durante el resto de esta sesión de Claude Code en este repositorio; el resto de las comprobaciones de revisión siguen aplicando. Se revoca con 'lsh review consent revoke'.",
      "invocation": "lsh review start --contract lsh.review-integration/v2 --cwd /r --target sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa --consent granted-session"
    }
  ],
  "off_path": {
    "note": "Para desactivar las revisiones de forma permanente, ejecuta 'lsh review mode disable'.",
    "command": "lsh review mode disable"
  }
}`

func TestContractR5ConsentEnvelope(t *testing.T) {
	target := "sha256:" + strings.Repeat("a", 64)
	snapshot := reviewtransaction.Snapshot{Kind: "workspace", Identity: target, Paths: []string{"a", "b"}}
	base := "lsh review start --contract lsh.review-integration/v2 --cwd /r --target " + target
	high := reviewtransaction.RiskAssessment{Level: reviewtransaction.RiskHigh, ChangedLines: 7, Reasons: []reviewtransaction.RiskReason{
		{Code: reviewtransaction.RiskReasonHotPath, Signal: reviewtransaction.SignalAuth, Path: "auth/login.go"},
		{Code: reviewtransaction.RiskReasonShellSource, Path: "run.sh"},
		{Code: reviewtransaction.RiskReasonEmptyContent, Path: "empty.bin"},
		{Code: reviewtransaction.RiskReasonLargeChange},
	}}
	for locale, want := range map[reviewConsentLocale]string{reviewConsentLocaleEnglish: contractR5EnvelopeEnglish, reviewConsentLocaleSpanish: contractR5EnvelopeSpanish} {
		result, err := newReviewIntegrationConsentResultOffering(snapshot, high, base, "", locale, true)
		if err != nil {
			t.Fatal(err)
		}
		encoded, _ := json.MarshalIndent(result, "", "  ")
		if string(encoded) != want {
			t.Fatalf("%s envelope:\n%s", locale, encoded)
		}
	}
	medium, err := newReviewIntegrationConsentResultOffering(reviewtransaction.Snapshot{Identity: target, Projection: reviewtransaction.ProjectionStaged}, reviewtransaction.RiskAssessment{Level: reviewtransaction.RiskMedium}, base, " claude-code ", reviewConsentLocaleEnglish, false)
	if err != nil || medium.Agent != "claude-code" || len(medium.Choices) != 2 || medium.Projection != reviewtransaction.ProjectionStaged || medium.ChangedFiles != 0 ||
		strings.Join(medium.RiskEvidence, "|") != "this change is not purely passive documentation, so it gets one consolidated review." {
		t.Fatalf("medium envelope %+v (%v)", medium, err)
	}
	noEvidence, err := newReviewIntegrationConsentResultOffering(snapshot, reviewtransaction.RiskAssessment{Level: reviewtransaction.RiskHigh}, base, "", reviewConsentLocaleEnglish, false)
	if encoded, _ := json.Marshal(noEvidence.RiskEvidence); err != nil || string(encoded) != "[]" {
		t.Fatalf("empty high evidence must encode as []: %s (%v)", encoded, err)
	}
	// Without a resolvable session the public constructor offers two choices.
	contractR5Home(t)
	if result, err := newReviewIntegrationConsentResult(snapshot, high, base, "", reviewConsentLocaleEnglish); err != nil || len(result.Choices) != 2 {
		t.Fatalf("constructor without a session: %d choices (%v)", len(result.Choices), err)
	}
	refusals := []struct {
		assessment reviewtransaction.RiskAssessment
		base       string
		agent      string
		want       string
	}{
		{reviewtransaction.RiskAssessment{Level: reviewtransaction.RiskLow}, base, "", `validate consent question: consent question tier "low" asks no question`},
		{high, "lsh review start --cwd /r", "", `validate consent question: consent choice "granted" does not name a runnable candidate-scoped invocation`},
		{high, base, "opencode", "validate consent question: invalid consent question identity"},
	}
	for _, refusal := range refusals {
		_, err := newReviewIntegrationConsentResultOffering(snapshot, refusal.assessment, refusal.base, refusal.agent, reviewConsentLocaleEnglish, false)
		if contractR5ErrorText(err) != refusal.want {
			t.Errorf("constructor refusal = %v, want %s", err, refusal.want)
		}
	}

	valid := func() ReviewIntegrationConsentResult {
		result, err := newReviewIntegrationConsentResultOffering(snapshot, high, base, "", reviewConsentLocaleEnglish, true)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	if err := validateReviewConsentInvocations(valid(), base+" "); contractR5ErrorText(err) != `consent choice "granted" invocation does not match the provider-owned request` {
		t.Fatalf("invocation binding = %v", err)
	}
	historical := valid()
	historical.Schema, historical.Agent, historical.Choices = ReviewIntegrationConsentSchemaV2, "", historical.Choices[:2]
	if err := historical.Validate(); err != nil {
		t.Fatalf("historical v2 shape = %v", err)
	}
	mutations := []struct {
		name   string
		mutate func(*ReviewIntegrationConsentResult)
		want   string
	}{
		{"v2 with agent", func(r *ReviewIntegrationConsentResult) { r.Schema = ReviewIntegrationConsentSchemaV2 }, "invalid consent question identity"},
		{"v3 without agent", func(r *ReviewIntegrationConsentResult) { r.Agent = "" }, "invalid consent question identity"},
		{"contract", func(r *ReviewIntegrationConsentResult) { r.Contract = "lsh.review-integration/v1" }, "invalid consent question identity"},
		{"operation", func(r *ReviewIntegrationConsentResult) { r.Operation = "review.status" }, "invalid consent question identity"},
		{"action", func(r *ReviewIntegrationConsentResult) { r.Action = "x" }, "invalid consent question identity"},
		{"blocking", func(r *ReviewIntegrationConsentResult) { r.Blocking = false }, "invalid consent question identity"},
		{"target", func(r *ReviewIntegrationConsentResult) { r.TargetIdentity = "sha256:abc" }, "consent question requires the exact frozen target identity"},
		{"projection", func(r *ReviewIntegrationConsentResult) { r.Projection = "overlay" }, `unsupported consent question projection "overlay"`},
		{"tier", func(r *ReviewIntegrationConsentResult) { r.RiskLevel = reviewtransaction.RiskLow }, `consent question tier "low" asks no question`},
		{"files", func(r *ReviewIntegrationConsentResult) { r.ChangedFiles = -1 }, "consent question change counts cannot be negative"},
		{"lines", func(r *ReviewIntegrationConsentResult) { r.ChangedLines = -1 }, "consent question change counts cannot be negative"},
		{"third answer", func(r *ReviewIntegrationConsentResult) { r.Choices[2].Answer = "granted" }, "consent question allows only a complete granted-session third choice on the current schema"},
		{"third label", func(r *ReviewIntegrationConsentResult) { r.Choices[2].Label = "" }, "consent question allows only a complete granted-session third choice on the current schema"},
		{"headline", func(r *ReviewIntegrationConsentResult) { r.Headline = "" }, "consent question must state why input is required"},
		{"nil evidence", func(r *ReviewIntegrationConsentResult) { r.RiskEvidence = nil }, "consent question must state why input is required"},
		{"order", func(r *ReviewIntegrationConsentResult) { r.Choices[0], r.Choices[1] = r.Choices[1], r.Choices[0] }, "consent question requires exactly the granted and declined choices"},
		{"four choices", func(r *ReviewIntegrationConsentResult) { r.Choices = append(r.Choices, r.Choices[0]) }, "consent question requires exactly the granted and declined choices"},
		{"label", func(r *ReviewIntegrationConsentResult) { r.Choices[1].Label = "" }, `consent choice "declined" is incomplete`},
		{"invocation", func(r *ReviewIntegrationConsentResult) { r.Choices[0].Invocation = "" }, `consent choice "granted" does not name a runnable invocation`},
		{"session invocation", func(r *ReviewIntegrationConsentResult) {
			r.Choices[2].Invocation = strings.Replace(r.Choices[2].Invocation, "lsh review start ", "lsh review status ", 1)
		}, `consent choice "granted-session" does not name a runnable candidate-scoped invocation`},
		{"off path note", func(r *ReviewIntegrationConsentResult) { r.OffPath.Note = "" }, "consent question must document the deliberate off path"},
		{"off path command", func(r *ReviewIntegrationConsentResult) { r.OffPath.Command = "lsh review mode disable --scope clone" }, "consent question must document the deliberate off path"},
	}
	for _, mutation := range mutations {
		result := valid()
		mutation.mutate(&result)
		if err := result.Validate(); contractR5ErrorText(err) != mutation.want {
			t.Errorf("%s: %v", mutation.name, err)
		}
	}
	staged := valid()
	staged.Projection = reviewtransaction.ProjectionStaged
	if err := staged.Validate(); err != nil {
		t.Fatalf("staged projection = %v", err)
	}
	historicalSession := valid()
	historicalSession.Schema, historicalSession.Agent = ReviewIntegrationConsentSchemaV2, ""
	if err := historicalSession.Validate(); contractR5ErrorText(err) != "consent question allows only a complete granted-session third choice on the current schema" {
		t.Fatalf("v2 with a third choice = %v", err)
	}
}

// contractR5Session writes a session ledger named id (whose session_id is
// ledgerID) under HOME and points TMPDIR at its scratch directory.
func contractR5Session(t *testing.T, home, id, scratchName, ledgerID string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	scratch := filepath.Join(root, scratchName)
	if err := os.MkdirAll(scratch, 0o700); err != nil {
		t.Fatal(err)
	}
	ledgers := filepath.Join(home, ".lsh", "scratch")
	if err := os.MkdirAll(ledgers, 0o700); err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]any{"session_id": ledgerID, "pid": 1, "temp_root": root, "scratch_dir": scratch})
	if err := os.WriteFile(filepath.Join(ledgers, id+".json"), payload, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", scratch)
}

func TestContractR5ReviewConsentCommandAndSession(t *testing.T) {
	repo := contractR5Repo(t)
	home, _ := os.UserHomeDir()
	consent := func(args ...string) (string, error) {
		var out bytes.Buffer
		err := RunReviewConsent(args, &out)
		return out.String(), err
	}
	const usage = "Usage: lsh review consent <status|revoke>\n" +
		"Flag: --cwd <repo> selects the repository (default: the current directory).\n" +
		"Manages the 'Review and allow this session' answer to the review consent question. status is read-only and reports whether the current Claude Code session holds the permission in this repository. revoke removes the permission for every session in this repository. 'lsh review mode disable' also clears it.\n"
	for _, args := range [][]string{nil, {"help"}, {"-h"}, {"--help"}} {
		if out, err := consent(args...); err != nil || out != usage {
			t.Errorf("%v: %v\n%q", args, err, out)
		}
	}
	flagUsage := func(operation string) string {
		return "Usage: lsh review consent " + operation + " [flags]\n\nInspect or revoke the review session permission.\n\nFlags:\n  --cwd <value>\n      repository path (default \".\")\n  -h, --help\n      show this help\n"
	}
	for _, operation := range []string{"status", "revoke"} {
		if out, err := consent(operation, "--help"); err != nil || out != flagUsage(operation) {
			t.Errorf("%s --help: %v\n%q", operation, err, out)
		}
	}
	refusals := map[string][]string{
		"unknown review consent command \"grant\"; run `lsh review consent help` for the supported commands": {"grant"},
		"unexpected review consent argument \"x\"; run `lsh review consent help` for usage":                  {"status", "x"},
	}
	for want, args := range refusals {
		if out, err := consent(args...); contractR5ErrorText(err) != want || out != "" {
			t.Errorf("%v: %v %q", args, err, out)
		}
	}
	if out, err := consent("status", "--cwd", repo); err != nil || out != "review session permission: unavailable, no Claude Code session could be resolved\n" {
		t.Fatalf("status without a session: %v %q", err, out)
	}
	if out, err := consent("revoke", "--cwd", repo); err != nil || out != "review session permission: nothing to revoke for this repository\n" {
		t.Fatalf("revoke with nothing stored: %v %q", err, out)
	}
	if _, err := consent("revoke", "--cwd", t.TempDir()); err == nil || !strings.HasPrefix(err.Error(), "revoke the review session permission: ") {
		t.Fatalf("revoke outside a repository: %v", err)
	}

	// Session resolution: anything short of an exact ledger match fails closed.
	contractR5Session(t, home, "sess-1", "lshAAAAAA", "sess-1")
	if got := resolveReviewSessionID(); got != "sess-1" {
		t.Fatalf("resolved session = %q", got)
	}
	if out, err := consent("status", "--cwd", repo); err != nil || out != "review session permission: not granted for this session\n" {
		t.Fatalf("status before granting: %v %q", err, out)
	}
	ctx := context.Background()
	if err := rememberReviewSessionPermission(ctx, repo); err != nil || !reviewSessionPermissionHeld(ctx, repo) {
		t.Fatalf("remember = %v", err)
	}
	if out, err := consent("status", "--cwd", repo); err != nil || out != "review session permission: granted for this session\n" {
		t.Fatalf("status after granting: %v %q", err, out)
	}
	// A held permission skips the question entirely, even on an interactive console.
	if console, err := contractR5Drive(t, repo, true, false, "2\n"); err != nil || console != "" {
		t.Fatalf("held permission still asked: %v %q", err, console)
	}
	if out, err := consent("revoke", "--cwd", repo); err != nil || out != "review session permission: revoked for this repository (1 removed)\n" {
		t.Fatalf("revoke: %v %q", err, out)
	}
	// Disabling the switch also forgets the permission.
	if err := rememberReviewSessionPermission(ctx, repo); err != nil {
		t.Fatal(err)
	}
	if _, err := contractR5Mode(t, "disable", "--cwd", repo, "--scope", "clone"); err != nil || reviewSessionPermissionHeld(ctx, repo) {
		t.Fatalf("disable must clear the session permission: %v", err)
	}

	contractR5Session(t, home, "sess-2", "lshAAAAAA", "other")
	if got := resolveReviewSessionID(); got != "" {
		t.Fatalf("ledger naming a different session resolved %q", got)
	}
	contractR5Session(t, home, "sess-3", "notlsh", "sess-3")
	if got := resolveReviewSessionID(); got != "" {
		t.Fatalf("scratch directory with a foreign name resolved %q", got)
	}
	contractR5Session(t, home, "-bad", "lshBBBBBB", "-bad")
	if got := resolveReviewSessionID(); got != "" {
		t.Fatalf("unsafe ledger id resolved %q", got)
	}
	t.Setenv("TMPDIR", "relative/lshAAAAAA")
	if got := resolveReviewSessionID(); got != "" {
		t.Fatalf("relative TMPDIR resolved %q", got)
	}
}

func contractR5Classify(t *testing.T, err error) reviewPreflightReason {
	t.Helper()
	var preflight *reviewIntegrationPreflightError
	if !errors.As(err, &preflight) {
		t.Fatalf("not a preflight refusal: %v", err)
	}
	return preflight.classification()
}

func TestContractR5TargetEvidence(t *testing.T) {
	repo := contractR5Repo(t)
	home, _ := os.UserHomeDir()
	tree := func(digit string) string { return strings.Repeat(digit, 40) }
	digest := "sha256:" + strings.Repeat("3", 64)
	negotiated := reviewtransaction.Snapshot{Kind: "workspace", BaseTree: tree("1"), CandidateTree: tree("2"), PathsDigest: digest}
	token := formatReviewTargetEvidence(negotiated)
	if token != "v1:workspace:workspace:"+tree("1")+":"+tree("2")+":"+digest {
		t.Fatalf("token %q", token)
	}
	staged := negotiated
	staged.Projection = reviewtransaction.ProjectionStaged
	staged.BaseTree = ""
	if got := formatReviewTargetEvidence(staged); got != "v1:workspace:staged::"+tree("2")+":"+digest {
		t.Fatalf("staged token %q", got)
	}
	parsed, err := parseReviewTargetEvidenceToken("  " + token + "\n")
	if err != nil || parsed != (reviewTargetEvidence{Kind: "workspace", Projection: "workspace", BaseTree: tree("1"), CandidateTree: tree("2"), PathsDigest: digest}) {
		t.Fatalf("parsed %+v (%v)", parsed, err)
	}
	identity := parsed.identity()
	if identity != "sha256:86f67a42aee0473802d59691eacdd6a86646ef60a141a96539d3b6d83eb22539" ||
		identity != reviewtransaction.IdentityForComponents("workspace", "workspace", tree("1"), tree("2"), digest) {
		t.Fatalf("identity %q", identity)
	}
	sha256Tree := strings.Repeat("a", 64)
	if _, err := parseReviewTargetEvidenceToken("v1:k:p:" + sha256Tree + ":" + sha256Tree + ":" + digest); err != nil {
		t.Fatalf("64-hex trees must parse: %v", err)
	}
	const shape = "--target-evidence must be v1:kind:projection:base_tree:candidate_tree:paths_digest"
	bad := []struct{ token, want string }{
		{"", shape},
		{"v1:a:b:c:d", shape},
		{"v2:k:p::" + tree("2") + ":" + digest, shape},
		{"v1::p::" + tree("2") + ":" + digest, "--target-evidence carries an empty kind or projection"},
		{"v1:k:::" + tree("2") + ":" + digest, "--target-evidence carries an empty kind or projection"},
		{"v1:k:p:ABCDEF0123" + tree("1")[10:] + ":" + tree("2") + ":" + digest, "--target-evidence base_tree is not a Git tree hash"},
		{"v1:k:p::" + tree("2")[1:] + ":" + digest, "--target-evidence candidate_tree is not a Git tree hash"},
		{"v1:k:p::" + strings.Repeat("2", 50) + ":" + digest, "--target-evidence candidate_tree is not a Git tree hash"},
		{"v1:k:p::" + tree("2") + ":sha256:" + strings.Repeat("A", 64), "--target-evidence paths_digest is not a sha256 digest"},
		{"v1:k:p::" + tree("2") + ":" + digest + ":extra", "--target-evidence paths_digest is not a sha256 digest"},
	}
	for _, c := range bad {
		if _, err := parseReviewTargetEvidenceToken(c.token); contractR5ErrorText(err) != c.want {
			t.Errorf("parse %q = %v", c.token, err)
		}
	}
	all := reviewTargetEvidence{Kind: "a", Projection: "b", BaseTree: "c", CandidateTree: "d", PathsDigest: "e"}
	if got := reviewTargetEvidenceDifferences(all, reviewTargetEvidence{}); strings.Join(got, ",") != "kind,projection,base_tree,candidate_tree,paths_digest" {
		t.Fatalf("differences %q", got)
	}
	if got := reviewTargetEvidenceDifferences(all, all); got != nil {
		t.Fatalf("equal evidence differences %q", got)
	}
	components := []struct {
		value ReviewIntegrationNegotiatedComponents
		want  bool
	}{
		{ReviewIntegrationNegotiatedComponents{Kind: "k", Projection: "p", CandidateTree: tree("2"), PathsDigest: digest}, true},
		{ReviewIntegrationNegotiatedComponents{Kind: "k", Projection: "p", BaseTree: tree("1"), CandidateTree: tree("2"), PathsDigest: digest}, true},
		{ReviewIntegrationNegotiatedComponents{Projection: "p", CandidateTree: tree("2"), PathsDigest: digest}, false},
		{ReviewIntegrationNegotiatedComponents{Kind: "k", Projection: "p", BaseTree: "x", CandidateTree: tree("2"), PathsDigest: digest}, false},
		{ReviewIntegrationNegotiatedComponents{Kind: "k", Projection: "p", PathsDigest: digest}, false},
		{ReviewIntegrationNegotiatedComponents{Kind: "k", Projection: "p", CandidateTree: tree("2"), PathsDigest: "sha256:x"}, false},
	}
	for _, c := range components {
		if validReviewTargetDriftComponents(c.value) != c.want {
			t.Errorf("validReviewTargetDriftComponents(%+v) != %v", c.value, c.want)
		}
	}
	if len(reviewTargetDriftComponentNames) != 5 || !reviewTargetDriftComponentNames["paths_digest"] || reviewTargetDriftComponentNames["identity"] {
		t.Fatalf("component names %v", reviewTargetDriftComponentNames)
	}

	moved := negotiated
	moved.CandidateTree = tree("4")
	for _, unusable := range []string{"", "   ", "garbage", formatReviewTargetEvidence(moved)} {
		err := reviewNegotiatedStaleTargetRefusal(identity, unusable, moved, reviewConsentModeGranted, repo)
		reason := contractR5Classify(t, err)
		if contractR5ErrorText(err) != "review start target does not match the freshly built snapshot" || reason.Code != "stale_target_identity" || reason.NextAction != "review.status" || reason.RetrySafeFalse || reason.Context != nil {
			t.Fatalf("legacy refusal for token %q: %v %+v", unusable, err, reason)
		}
	}
	if _, ok, err := readReviewConsentStaleMarker(repo); ok || err != nil {
		t.Fatalf("legacy refusals must not record a marker: %v %v", ok, err)
	}
	err = reviewNegotiatedStaleTargetRefusal(identity, token, negotiated, reviewConsentModeGranted, repo)
	reason := contractR5Classify(t, err)
	if contractR5ErrorText(err) != "the negotiated identity hash drifted while every evidence component matches the live workspace; this is a review derivation defect, do not retry the same request; report it" ||
		reason.NextAction != "stop" || !reason.RetrySafeFalse || reason.Code != "stale_target_identity" {
		t.Fatalf("derivation defect: %v %+v", err, reason)
	}
	if _, ok, _ := readReviewConsentStaleMarker(repo); ok {
		t.Fatal("a derivation defect must not record a marker")
	}
	err = reviewNegotiatedStaleTargetRefusal(identity, token, moved, reviewConsentModeNone, repo)
	reason = contractR5Classify(t, err)
	encoded, _ := json.Marshal(reason.Context)
	wantContext := `{"target_drift":{"expected":{"kind":"workspace","projection":"workspace","base_tree":"` + tree("1") + `","candidate_tree":"` + tree("2") + `","paths_digest":"` + digest + `"},` +
		`"actual":{"kind":"workspace","projection":"workspace","base_tree":"` + tree("1") + `","candidate_tree":"` + tree("4") + `","paths_digest":"` + digest + `"},"differing_components":["candidate_tree"]}}`
	if contractR5ErrorText(err) != "the negotiated candidate moved between negotiation and answer: candidate_tree changed; wait for concurrent writes to settle, then re-derive the next transition with review.status before spending another consent answer" ||
		reason.NextAction != "review.status" || reason.RetrySafeFalse || string(encoded) != wantContext {
		t.Fatalf("moved candidate: %v %+v\n%s", err, reason, encoded)
	}
	if _, ok, _ := readReviewConsentStaleMarker(repo); ok {
		t.Fatal("an undeclared consent mode must not record a marker")
	}

	resolved, _ := filepath.EvalSymlinks(repo)
	sum := sha256.Sum256([]byte(filepath.Clean(resolved)))
	wantPath := filepath.Join(home, ".lsh", "review-stop-hook", "v1", "consent-stale", hex.EncodeToString(sum[:])+".json")
	if got := reviewConsentStaleMarkerPath(home, repo+string(filepath.Separator)+"."); got != wantPath {
		t.Fatalf("marker path %s, want %s", got, wantPath)
	}
	if err := reviewNegotiatedStaleTargetRefusal(identity, token, moved, reviewConsentModeDeclined, repo); err == nil {
		t.Fatal("moved refusal vanished")
	}
	first, ok, err := readReviewConsentStaleMarker(repo)
	if !ok || err != nil || first.Schema != "lsh.review-consent-stale-marker/v1" || first.RefusedTargetIdentity != identity || !first.FirstRefusedAt.Equal(first.LastRefusedAt) {
		t.Fatalf("first marker %+v %v %v", first, ok, err)
	}
	info, _ := os.Stat(wantPath)
	dirInfo, _ := os.Stat(filepath.Dir(wantPath))
	if info == nil || dirInfo == nil || info.Mode().Perm() != 0o600 || dirInfo.Mode().Perm() != 0o700 {
		t.Fatalf("marker modes %v %v", info, dirInfo)
	}
	payload, _ := os.ReadFile(wantPath)
	var keys map[string]json.RawMessage
	if json.Unmarshal(payload, &keys) != nil || len(keys) != 4 ||
		!strings.HasPrefix(string(payload), `{"schema":"lsh.review-consent-stale-marker/v1","refused_target_identity":"`+identity+`","first_refused_at":"`) ||
		!strings.Contains(string(payload), `","last_refused_at":"`) || strings.HasSuffix(string(payload), "\n") {
		t.Fatalf("marker payload %s", payload)
	}
	time.Sleep(5 * time.Millisecond)
	if err := recordReviewConsentStaleRefusal(repo, "sha256:other"); err != nil {
		t.Fatal(err)
	}
	second, _, _ := readReviewConsentStaleMarker(repo)
	if !second.FirstRefusedAt.Equal(first.FirstRefusedAt) || !second.LastRefusedAt.After(first.LastRefusedAt) || second.RefusedTargetIdentity != "sha256:other" {
		t.Fatalf("second marker %+v", second)
	}
	for _, corrupt := range []string{"{", `{"schema":"lsh.review-consent-stale-marker/v2"}`} {
		if err := os.WriteFile(wantPath, []byte(corrupt), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, ok, err := readReviewConsentStaleMarker(repo); ok || err != nil {
			t.Fatalf("corrupt marker %q read as %v %v", corrupt, ok, err)
		}
	}
	if reviewConsentStaleMarkerWindow != 15*time.Minute {
		t.Fatalf("window %v", reviewConsentStaleMarkerWindow)
	}
}

func TestContractR5NarrationRegistry(t *testing.T) {
	if len(reviewNarrationRegistry) != 31 || len(reviewStopReasonNarration) != 19 || len(reviewConsentPromptNarration) != 10 {
		t.Fatalf("registry sizes %d/%d/%d", len(reviewNarrationRegistry), len(reviewStopReasonNarration), len(reviewConsentPromptNarration))
	}
	var keys []string
	for key := range reviewStopReasonNarration {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var canonical strings.Builder
	for _, key := range keys {
		canonical.WriteString(key + "\n" + reviewStopReasonNarration[key] + "\n\n")
		entry := reviewNarrationRegistry["stop:"+key]
		if entry.ID != "stop:"+key || entry.Tier != reviewNarrationTierC || entry.Statement != reviewStopReasonNarration[key] {
			t.Errorf("registry entry for %s = %+v", key, entry)
		}
	}
	// SHA-256 of every stop statement as "<code>\n<statement>\n\n", codes
	// sorted; docs/specs/go/cli-r5.md section 2.8 lists the statements.
	sum := sha256.Sum256([]byte(canonical.String()))
	if got := hex.EncodeToString(sum[:]); got != "967a9c2fbeb376d7ae4efa1e30d6ea0a56346d059adb1c6795f3485071e3c742" {
		t.Errorf("stop narration digest %s", got)
	}
	consent := map[string]string{
		"headline":          "lsh can review this change before you call it done.",
		"value":             "Reviewing takes a little longer and makes the result safer.",
		"answers":           "  1) Review this change\n  2) Skip this time\n",
		"off_path":          "To turn reviews off for good, run 'lsh review mode disable'.\n",
		"question":          "Choose 1 or 2 [1]: ",
		"medium_reason":     "this change is not purely passive documentation, so it gets one consolidated review.",
		"skipped_notice":    "lsh reviewed this change without asking, because this session has no terminal to answer on. Run 'lsh review mode disable' to turn reviews off, or 'lsh review mode status' to see the current setting.",
		"unreadable_notice": "lsh could not read an answer, so it reviewed this change and will ask again next time.",
		"unknown_notice":    "lsh did not recognize that answer, so it reviewed this change and will ask again next time.",
		"declined_notice":   "Review skipped for this candidate at your request. It will be offered again on the next change.",
	}
	for name, statement := range consent {
		entry := reviewNarrationRegistry["consent:"+name]
		if entry.ID != "consent:"+name || entry.Tier != reviewNarrationTierA || entry.Statement != statement {
			t.Errorf("consent entry %s = %+v", name, entry)
		}
	}
	if entry := reviewNarrationRegistry["escalation:accounting"]; entry.Tier != reviewNarrationTierA ||
		entry.Statement != "compact review authority is escalated (budget_exceeded): spent 10, remaining 0, total 10 correction lines" {
		t.Errorf("escalation entry %+v", entry)
	}
	if entry := reviewNarrationRegistry["defect_report:tool_fault"]; entry.Tier != reviewNarrationTierC ||
		entry.Statement != "This is a tool-internal fault, not something you did. A defect report was saved at <path>." {
		t.Errorf("defect entry %+v", entry)
	}
	if reviewModeDisableCloneCommand != "lsh review mode disable --scope clone --cwd <repo>" ||
		reviewModeDisableCloneCaveat != "(omitting --scope disables it for every repository on the machine)" {
		t.Fatal("clone-scoped disable wording")
	}
	if strings.Join(reviewNarrationBannedVocabulary, ",") != "lineage,ordinal,cas,facade,receipt,revision,digest" ||
		strings.Join(reviewNarrationBannedUncertaintyPhrases, ",") != "i'll figure,i don't know,look into,not sure,try to" {
		t.Fatal("banned vocabulary lists")
	}
	if got := reviewNarrationStripCodeSpans("run `lsh review --lineage x` now `y`"); got != "run   now  " {
		t.Fatalf("strip code spans %q", got)
	}
	if !reviewNarrationContainsWord("the lineage id", "lineage") || reviewNarrationContainsWord("lineages", "lineage") || !reviewNarrationContainsWord("a cas.", "cas") {
		t.Fatal("whole-word match")
	}
}

func TestContractR5SelfRecoveryAndAuditActor(t *testing.T) {
	reasons := map[reviewSelfRecoveryShape]string{
		"recover_invalidated":               "self-recovery: invalidated authority, fresh successor lineage required",
		"recover_correction_required":       "self-recovery: correction-required authority, recover action available",
		"recover_approved":                  "self-recovery: approved authority, recover action available",
		"recover_escalated_changed_target":  "self-recovery: escalated authority, target changed",
		"recover_escalated_accounting_only": "self-recovery: escalated authority, accounting-only budget crossing",
		"":                                  "",
		"RECOVER_APPROVED":                  "",
	}
	for shape, want := range reasons {
		if got := reviewSelfRecoveryReason(shape); got != want {
			t.Errorf("reason(%q) = %q", shape, got)
		}
	}
	for _, predecessor := range []reviewtransaction.State{reviewtransaction.StateReviewing, reviewtransaction.StateValidating, reviewtransaction.StateUnreviewed, ""} {
		if shape, ok := reviewSelfRecoveryShapeForRecover(predecessor, true); ok || shape != "" {
			t.Errorf("state %q derived %q", predecessor, shape)
		}
	}
	if shape, ok := reviewSelfRecoveryShapeForRecover(reviewtransaction.StateApproved, true); !ok || shape != "recover_approved" {
		t.Errorf("approved with a changed target = %q %v", shape, ok)
	}

	contractR5Home(t)
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "none"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	nonRepo := t.TempDir()
	if got := reviewAuditActor(context.Background(), nonRepo); got != "lsh-self-recovery@localhost" {
		t.Fatalf("fallback actor = %q", got)
	}
	t.Setenv("GIT_COMMITTER_EMAIL", " committer@example.invalid ")
	if got := reviewAuditActor(context.Background(), nonRepo); got != "committer@example.invalid" {
		t.Fatalf("committer actor = %q", got)
	}
	// Surrounding whitespace, a trailing newline included, is trimmed first.
	t.Setenv("GIT_AUTHOR_EMAIL", "author@example.invalid\n")
	if got := reviewAuditActor(context.Background(), nonRepo); got != "author@example.invalid" {
		t.Fatalf("author actor = %q", got)
	}
	t.Setenv("GIT_AUTHOR_EMAIL", "a@x\nforged")
	if got := reviewAuditActor(context.Background(), nonRepo); got != "committer@example.invalid" {
		t.Fatalf("injected author actor = %q", got)
	}
}
