package main

// Contract tests for bench unit B4 (spec: docs/specs/go/bench-b4.md): the edge
// journeys and their git fixtures, the recovery, zero-delta, lens-budget,
// wave-five, stop-hook and issue 3772/3776/3813 journeys, and the shared git
// helpers, authority types and capabilities later units reuse. Product
// invocations run against a scripted shell stand-in, so no lsh binary is
// needed; fixtures run real git in a fresh sandbox, and the TTY journeys run
// the stand-in on a real pty through B2's runner.

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// ---------------------------------------------------------------------------
// Scripted product stand-in
// ---------------------------------------------------------------------------

type contractB4Reply struct {
	stdout, stderr string
	code           int
	// readOne makes the stand-in read one byte of terminal input after its
	// output (used to observe what a TTY exchange typed).
	readOne bool
}

type contractB4Harness struct {
	run *journeyRun
	bin string
}

// contractB4NewHarness builds a journeyRun whose binary is a shell script that
// answers the n-th process start (counted or not) with replies[n-1] and
// records its working directory. An unscripted start exits 97.
func contractB4NewHarness(t *testing.T, replies ...contractB4Reply) *contractB4Harness {
	t.Helper()
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	repo := filepath.Join(root, "repo")
	for _, dir := range []string{bin, repo} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	script := "#!/bin/sh\nd='" + bin + "'\n" +
		"n=$(( $(cat \"$d/count\" 2>/dev/null || echo 0) + 1 ))\necho \"$n\" > \"$d/count\"\n" +
		"pwd > \"$d/cwd-$n\"\n" +
		"[ -f \"$d/code-$n\" ] || { echo unscripted >&2; exit 97; }\n" +
		"cat \"$d/out-$n\"\ncat \"$d/err-$n\" >&2\n" +
		"if [ -f \"$d/read-$n\" ]; then stty -icanon min 1 2>/dev/null; dd bs=1 count=1 of=\"$d/in-$n\" 2>/dev/null; fi\n" +
		"exit $(cat \"$d/code-$n\")\n"
	if err := os.WriteFile(filepath.Join(bin, "lsh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	for index, reply := range replies {
		n := strconv.Itoa(index + 1)
		files := map[string]string{"out-" + n: reply.stdout, "err-" + n: reply.stderr, "code-" + n: strconv.Itoa(reply.code)}
		if reply.readOne {
			files["read-"+n] = ""
		}
		for name, content := range files {
			if err := os.WriteFile(filepath.Join(bin, name), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	sandbox := &Sandbox{
		Binary:    filepath.Join(bin, "lsh"),
		Root:      root,
		Home:      root,
		Repo:      repo,
		TracePath: filepath.Join(root, "git-trace.log"),
		Scratch:   map[string]string{},
	}
	return &contractB4Harness{run: &journeyRun{sandbox: sandbox, accumulator: newAccumulator()}, bin: bin}
}

// calls returns the argv of every counted invocation, in order.
func (h *contractB4Harness) calls() [][]string {
	out := [][]string{}
	for _, record := range h.run.accumulator.records {
		out = append(out, record.Args)
	}
	return out
}

func (h *contractB4Harness) modelRuns() []bool {
	out := []bool{}
	for _, record := range h.run.accumulator.records {
		out = append(out, record.ModelRun)
	}
	return out
}

// starts counts every process start, counted or not.
func (h *contractB4Harness) starts(t *testing.T) int {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(h.bin, "count"))
	if errors.Is(err, os.ErrNotExist) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func (h *contractB4Harness) binFile(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(h.bin, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func contractB4RealPath(t *testing.T, path string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

func contractB4Argv(parts ...string) []string { return parts }

func contractB4EqualCalls(t *testing.T, h *contractB4Harness, want ...[]string) {
	t.Helper()
	got := h.calls()
	if len(want) == 0 {
		want = [][]string{}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("invocations:\n got %q\nwant %q", got, want)
	}
}

func contractB4ErrText(err error) string {
	if err == nil {
		return "<nil>"
	}
	return err.Error()
}

func contractB4WantErr(t *testing.T, err error, want string) {
	t.Helper()
	if got := contractB4ErrText(err); got != want {
		t.Fatalf("error:\n got %q\nwant %q", got, want)
	}
}

func contractB4WantErrPrefix(t *testing.T, err error, prefix string) {
	t.Helper()
	if got := contractB4ErrText(err); !strings.HasPrefix(got, prefix) {
		t.Fatalf("error:\n got %q\nwant prefix %q", got, prefix)
	}
}

func contractB4ReadFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func contractB4Journey(t *testing.T, journeys []Journey, id string) Journey {
	t.Helper()
	for _, journey := range journeys {
		if journey.ID == id {
			return journey
		}
	}
	t.Fatalf("journey %s not found", id)
	return Journey{}
}

// contractB4Sandbox is a real sandbox laid out by B2's newSandbox. Its root
// is resolved, because git reports resolved paths and some fixtures compare
// them (see TestContractB4AwkwardPathNeedsAResolvedRoot).
func contractB4Sandbox(t *testing.T) *Sandbox {
	t.Helper()
	sandbox, err := newSandbox("/nonexistent/lsh", contractB4RealPath(t, t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	return sandbox
}

// contractB4Git runs git for the test itself, isolated from the user's and the
// system's configuration.
func contractB4Git(t *testing.T, sandbox *Sandbox, dir string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "core.quotepath=false"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "HOME="+sandbox.Home, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_TRACE=")
	out, err := cmd.Output()
	return strings.TrimRight(string(out), "\n"), err
}

func contractB4MustGit(t *testing.T, sandbox *Sandbox, dir string, args ...string) string {
	t.Helper()
	out, err := contractB4Git(t, sandbox, dir, args...)
	if err != nil {
		t.Fatalf("git %v in %s: %v", args, dir, err)
	}
	return out
}

// contractB4FuncName names a top-level function value, or "closure".
func contractB4FuncName(f any) string {
	value := reflect.ValueOf(f)
	if value.IsNil() {
		return ""
	}
	name := runtime.FuncForPC(value.Pointer()).Name()
	name = name[strings.LastIndex(name, "/")+1:]
	name = name[strings.Index(name, ".")+1:]
	if strings.Contains(name, ".func") {
		return "closure"
	}
	return name
}

// ---------------------------------------------------------------------------
// Constants, capabilities and the live corpus
// ---------------------------------------------------------------------------

func TestContractB4Constants(t *testing.T) {
	if prePRMultiSegmentFirst != "wave-five-pre-pr-multi-segment-first" ||
		prePRMultiSegmentSecond != "wave-five-pre-pr-multi-segment-second" ||
		prePRMultiSegmentThird != "wave-five-pre-pr-multi-segment-third" {
		t.Fatal("pre-PR multi-segment lineage names changed")
	}
	if lensContextBudgetCandidatePaths != 2 {
		t.Fatalf("lensContextBudgetCandidatePaths = %d", lensContextBudgetCandidatePaths)
	}
}

func TestContractB4Capabilities(t *testing.T) {
	cases := []struct {
		name string
		got  *Capability
		verb string
		flag []string
	}{
		{"startContractCapability", startContractCapability, "review start", []string{"--cwd", "--contract"}},
		{"recoverCapability", recoverCapability, "review recover", []string{"--cwd", "--predecessor-lineage", "--expected-predecessor-revision", "--successor-lineage", "--disposition"}},
		{"finalizeFailedCapability", finalizeFailedCapability, "review finalize", []string{"--cwd", "--evidence", "--failed"}},
		{"finalizeCorrectionCapability", finalizeCorrectionCapability, "review finalize", []string{"--cwd", "--correction-lines"}},
		{"statusOnlyCapability", statusOnlyCapability, "review status", []string{"--cwd"}},
		{"recoveryInvalidateCapability", recoveryInvalidateCapability, "review invalidate", []string{"--cwd", "--lineage", "--expected-revision", "--gate"}},
	}
	for _, c := range cases {
		if c.got == nil || strings.Join(c.got.Verb, " ") != c.verb || !reflect.DeepEqual(c.got.Flags, c.flag) || c.got.Probe != nil {
			t.Errorf("%s = %+v, want verb %q flags %q and no probe", c.name, c.got, c.verb, c.flag)
		}
	}
}

// TestContractB4LiveJourneys pins which of the unit's journeys survive B6's
// retirement map into Journeys(); the rest exist only as declarations.
func TestContractB4LiveJourneys(t *testing.T) {
	live := map[string]bool{}
	for _, journey := range Journeys() {
		live[journey.ID] = true
	}
	got := []string{}
	for _, constructor := range contractB4Constructors() {
		for _, journey := range constructor.journeys {
			if live[journey.ID] {
				got = append(got, journey.ID)
			}
		}
	}
	want := []string{"j17-bare-repository", "j31-nonsense-mode-value", "j34-abandon-then-start-again",
		"j36-contract-right-name-wrong-version", "j72-direct-review-start-refuses-empty-candidate",
		"j101-zero-path-base-diff-stops-before-start", "j102-status-stops-oversized-lens-context",
		"j119-global-review-mode-status-reports-persisted-source", "j120-welcome-tui-runs-under-a-real-tty",
		"j122-global-review-mode-from-non-git-cwd", "j125-claude-code-stop-hook-reminds-once-per-candidate"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("live B4 journeys:\n got %q\nwant %q", got, want)
	}
}

// ---------------------------------------------------------------------------
// Journey declarations
// ---------------------------------------------------------------------------

type contractB4Constructor struct {
	name     string
	journeys []Journey
}

func contractB4Constructors() []contractB4Constructor {
	return []contractB4Constructor{
		{"edgeJourneys", edgeJourneys()},
		{"reviewRecoveryJourneys", reviewRecoveryJourneys()},
		{"zeroDeltaJourneys", zeroDeltaJourneys()},
		{"lensContextBudgetJourneys", lensContextBudgetJourneys()},
		{"waveFiveJourneys", waveFiveJourneys()},
		{"issue3772Journeys", issue3772Journeys()},
		{"issue3776Journeys", issue3776Journeys()},
		{"issue3813Journeys", issue3813Journeys()},
		{"stopHookJourneys", stopHookJourneys()},
	}
}

type contractB4JourneyDecl struct {
	Constructor, ID, Review, Title, Source string
	Steps                                  []string
}

// contractB4DescribeSteps renders each step as
// "name | requires verb [flags] | argv | markers", evaluating Args for Repo
// /R, Lineage L, Revision V and Scratch main=/M, worktree=/W. Markers name the
// top-level function a Fixture, Composite or After references ("closure"
// when it is built inline or by a factory).
func contractB4DescribeSteps(journey Journey) []string {
	sandbox := &Sandbox{Repo: "/R", Lineage: "L", Revision: "V", Scratch: map[string]string{"main": "/M", "worktree": "/W"}}
	out := []string{}
	for _, step := range journey.Steps {
		requires := "-"
		if step.Requires != nil {
			requires = strings.Join(step.Requires.Verb, " ") + " [" + strings.Join(step.Requires.Flags, " ") + "]"
		}
		args := "-"
		if step.Args != nil {
			if argv, err := step.Args(sandbox); err != nil {
				args = "ERR:" + err.Error()
			} else {
				args = strings.Join(argv, " ")
			}
		}
		markers := ""
		if step.Fixture != nil {
			markers += " fixture=" + contractB4FuncName(step.Fixture)
		}
		if step.Composite != nil {
			markers += " composite=" + contractB4FuncName(step.Composite)
		}
		if step.After != nil {
			markers += " after=" + contractB4FuncName(step.After)
		}
		if step.AbortOnBlock {
			markers += " abort"
		}
		if step.ByDesign != nil {
			markers += " bydesign=" + step.ByDesign.Shape + "/" + step.ByDesign.NextAction
		}
		if step.Stdin != "" {
			markers += " stdin=" + step.Stdin
		}
		if step.Skip != nil || step.DeadEnd || step.ModelRun {
			markers += " OTHER"
		}
		out = append(out, fmt.Sprintf("%s | %s | %s |%s", step.Name, requires, args, markers))
	}
	return out
}

const (
	contractB4Capture   = "capture every lens | review capture-result [--lineage --target --expected-revision --lens --order --input] | - | composite=captureAllLenses"
	contractB4Results   = "finalize with captured results | review finalize [--cwd --captured-results] | review finalize --captured-results=true --cwd /R |"
	contractB4Evidence  = "capture final evidence | review capture-evidence [--lineage --target --expected-revision --input] | - | composite=captureFinalEvidence"
	contractB4Evidenced = "finalize with captured evidence | review finalize [--cwd --captured-evidence] | review finalize --captured-evidence=true --cwd /R |"
	contractB4Start     = "review start | review start [--cwd] | review start --cwd /R | after=rememberLineage"
	contractB4Finalize  = "review finalize | review finalize [--cwd] | review finalize --cwd /R | after=rememberLineage"
	contractB4PreCommit = "gate pre-commit | review validate [--cwd --gate] | review validate --gate pre-commit --cwd /R |"
	contractB4PostApply = "gate post-apply | review validate [--cwd --gate] | review validate --gate post-apply --cwd /R |"
	contractB4Recover   = "review recover [--cwd --predecessor-lineage --expected-predecessor-revision --successor-lineage --disposition]"
	contractB4ModeCap   = "review mode [--cwd --json]"
	contractB4StopHook  = "review stop-hook --agent claude-code --cwd /R"
	contractB4StopStdin = `{"session_id":"bench-stop-hook","cwd":"","hook_event_name":"Stop","stop_hook_active":false}`
)

func contractB4FullCycle(fixture string) []string {
	return []string{fixture, contractB4Start, contractB4Capture, contractB4Results, contractB4Evidence, contractB4Evidenced, contractB4PostApply}
}

func contractB4ShortCycle(fixture string) []string {
	return []string{fixture, contractB4Start, contractB4Finalize, contractB4PreCommit}
}

var contractB4Declarations = []contractB4JourneyDecl{
	{"edgeJourneys", "j15-linked-worktree", "opted-in",
		"Linked worktree shares the review store: both trees review, approve and gate independently",
		"shape 1 (asymmetric comparison) + shape 5 (two sources of truth about repository identity)",
		[]string{
			"fixture: linked worktree proven linked | - | - | fixture=linkedWorktree",
			"fixture: stage docs in the linked worktree | - | - | fixture=closure",
			"review start in the linked worktree | review start [--cwd] | review start --cwd /R | after=rememberLineage",
			"review finalize in the linked worktree | review finalize [--cwd] | review finalize --cwd /R | after=rememberLineage",
			"gate post-apply in the linked worktree | review validate [--cwd --gate] | review validate --gate post-apply --cwd /R |",
			"fixture: stage docs in the main worktree | - | - | fixture=closure",
			"review start in the main worktree | review start [--cwd] | review start --cwd /M |",
			"review finalize in the main worktree | review finalize [--cwd] | review finalize --cwd /M |",
			"gate pre-commit in the main worktree | review validate [--cwd --gate] | review validate --gate pre-commit --cwd /M |",
			"gate pre-commit in the linked worktree again | review validate [--cwd --gate] | review validate --gate pre-commit --cwd /R |",
		}},
	{"edgeJourneys", "j16-detached-head", "opted-in",
		"Detached HEAD: the whole cycle works with no branch at all",
		"shape 3 (a guard gated on HEAD being a branch, which is not its own precondition)",
		contractB4ShortCycle("fixture: detached HEAD with staged docs | - | - | fixture=detachedHead")},
	{"edgeJourneys", "j17-bare-repository", "opted-in",
		"Bare repository: a refusal that must name what to do instead",
		"shape 4 (a refusal naming nothing runnable) + shape 2 (a shape error read as a state error)",
		[]string{
			"fixture: bare repository proven bare | - | - | fixture=bareRepository",
			"review start in a bare repository | review start [--cwd] | review start --cwd /R | abort bydesign=operator-knowledge/run the same command again from a checkout",
		}},
	{"edgeJourneys", "j18-space-and-non-ascii-path", "opted-in",
		"Repository path with spaces and non-ASCII: the whole cycle works",
		"shape 1 (one operand path-canonicalized, the other not)",
		contractB4ShortCycle("fixture: repository behind a space/non-ASCII path | - | - | fixture=awkwardPath")},
	{"edgeJourneys", "j19-submodule-gitlink", "opted-in",
		"Gitlink in the candidate: a tree entry with no blob behind it",
		"shape 1 (comparing a 160000 entry as if it had content)",
		contractB4FullCycle("fixture: submodule staged as a gitlink | - | - | fixture=submoduleCandidate")},
	{"edgeJourneys", "j20-symlink-candidate", "opted-in",
		"Symlink in the candidate: mode 120000 whose blob is a path",
		"shape 1 (link target read as file content on one side only)",
		contractB4FullCycle("fixture: symlink proven recorded as a symlink | - | - | fixture=symlinkCandidate")},
	{"edgeJourneys", "j21-mode-only-change", "opted-in",
		"Mode-only change 100644 to 100755: identical blob on both sides",
		"shape 1 (a content-only comparison sees no change at all)",
		contractB4FullCycle("fixture: mode bit proven flipped, zero lines changed | - | - | fixture=modeOnlyChange")},
	{"edgeJourneys", "j22-pure-rename", "opted-in",
		"Pure rename: every byte identical, only the path moved",
		"shape 1 (a rename read as one deletion plus one creation)",
		contractB4ShortCycle("fixture: rename proven detected by git | - | - | fixture=pureRename")},
	{"edgeJourneys", "j23-deletion-only", "opted-in",
		"Deletion-only candidate: nothing added anywhere",
		"shape 1 (a candidate whose new side is empty)",
		contractB4ShortCycle("fixture: deletion proven to be the whole staged diff | - | - | fixture=deletionOnly")},
	{"edgeJourneys", "j24-empty-file", "opted-in",
		"Empty file: zero bytes, zero changed lines",
		"shape 4 (a message describing content that is not there)",
		contractB4FullCycle("fixture: empty blob proven empty | - | - | fixture=emptyFile")},
	{"edgeJourneys", "j25-no-trailing-newline", "opted-in",
		"File with no trailing newline: the last line has no terminator",
		"shape 1 (one side line-terminated, the other not)",
		contractB4ShortCycle("fixture: missing terminator proven by git's own marker | - | - | fixture=noTrailingNewline")},
	{"edgeJourneys", "j26-crlf-content", "opted-in",
		"CRLF content: carriage returns survive into the staged blob",
		"shape 1 (line endings normalized on one operand only)",
		contractB4ShortCycle("fixture: CRLF proven present in the staged blob | - | - | fixture=crlfContent")},
	{"edgeJourneys", "j27-merge-in-progress", "opted-in",
		"Merge in progress: review a conflict resolution before the merge commit exists",
		"shape 3 (a guard gated on a clean git state rather than on its own precondition)",
		contractB4ShortCycle("fixture: MERGE_HEAD proven present after resolving | - | - | fixture=mergeInProgress")},
	{"edgeJourneys", "j28-rebase-in-progress", "opted-in",
		"Rebase in progress: detached HEAD plus a rebase state directory",
		"shape 3 (a guard gated on a clean git state)",
		contractB4ShortCycle("fixture: rebase state directory proven present | - | - | fixture=rebaseInProgress")},
	{"edgeJourneys", "j29-cherry-pick-in-progress", "opted-in",
		"Cherry-pick in progress: CHERRY_PICK_HEAD present throughout",
		"shape 3 (a guard gated on a clean git state)",
		contractB4ShortCycle("fixture: CHERRY_PICK_HEAD proven present after resolving | - | - | fixture=cherryPickInProgress")},
	{"edgeJourneys", "j30-kill-switch-flipped-mid-review", "opted-in",
		"Kill switch flipped between START and FINALIZE: the documented answer is that FINALIZE is refused",
		"shape 3 (the mutate guard sits behind the start path) + shape 5 (rdd_mode.go documents a rejection the code never issues)",
		[]string{
			"fixture: repo | - | - | fixture=baseRepo",
			"fixture: stage docs | - | - | fixture=closure",
			"review start with reviews on | review start [--cwd] | review start --cwd /R | after=rememberLineage",
			"mode disable mid-review | " + contractB4ModeCap + " | review mode disable --json --cwd /R |",
			"mode status confirms off | " + contractB4ModeCap + " | review mode status --json --cwd /R |",
			"review finalize while reviews are off | review finalize [--cwd] | review finalize --cwd /R | after=rememberLineage",
			"review status while reviews are off | review status [--cwd] | review status --cwd /R |",
			"gate pre-commit while reviews are off | review validate [--cwd --gate] | review validate --gate pre-commit --cwd /R |",
		}},
	{"edgeJourneys", "j31-nonsense-mode-value", "untouched",
		"Kill-switch record readable but holding a value that is not on/off",
		"shape 2 (a correctable input read as terminal) + shape 4 (a refusal naming nothing runnable)",
		[]string{
			"fixture: readable record holding \"sometimes\" | - | - | fixture=nonsenseGlobalMode",
			"mode status with a nonsense value | " + contractB4ModeCap + " | review mode status --json --cwd /R |",
			"review start with a nonsense value | review start [--cwd] | review start --cwd /R | abort",
		}},
	{"edgeJourneys", "j32-recovery-of-a-recovery", "opted-in",
		"Recovery of a recovery: the named continuation has to work twice",
		"shape 4 (guide flow 9 step 7 — the message named a recovery that landed you back at the same denial)",
		[]string{
			"fixture: repo | - | - | fixture=baseRepo",
			"fixture: stage first docs | - | - | fixture=closure",
			contractB4Start,
			contractB4Finalize,
			"fixture: widen the candidate scope | - | - | fixture=closure",
			"first recovery, following exactly what the gate named | " + contractB4Recover + " | - | composite=closure",
			"fixture: widen the candidate scope again | - | - | fixture=closure",
			"second recovery, of the successor the first one created | " + contractB4Recover + " | - | composite=closure",
		}},
	{"edgeJourneys", "j33-escalate-then-recover", "opted-in",
		"Escalate on a failed verification, then recover once the candidate is fixed",
		"shape 2 (an escalation is recoverable, not terminal) + shape 4 (the refusal must say the candidate has to change)",
		[]string{
			"fixture: repo | - | - | fixture=baseRepo",
			"fixture: stage docs | - | - | fixture=closure",
			contractB4Start,
			"finalize binding a FAILED verification | review finalize [--cwd --evidence --failed] | - | composite=finalizeAsFailedVerification",
			"gate pre-commit on an escalated lineage | review validate [--cwd --gate] | review validate --gate pre-commit --cwd /R | bydesign=operator-knowledge/change the candidate and review the fix as a successor",
			"recover before and after fixing the candidate | " + contractB4Recover + " | - | composite=recoverEscalated",
		}},
	{"edgeJourneys", "j34-abandon-then-start-again", "opted-in",
		"Abandon a non-terminal lineage, then start a fresh review of the same candidate",
		"shape 2 (an abandoned lineage must not poison the repository permanently)",
		[]string{
			"fixture: repo | - | - | fixture=baseRepo",
			"fixture: stage high-risk code | - | - | fixture=stageAuthCode",
			contractB4Start,
			"abandon a non-terminal lineage with its V2 discarded-work binding | review abandon [--lineage --expected-revision --reason --actor --maintainer-authorization] | - | composite=abandonNonTerminalLineage",
			"review start again after the abandonment | review start [--cwd] | review start --cwd /R | after=rememberLineage",
			"fresh active lineage remains abandonable instead of reusing the quarantined authority | review abandon [--lineage --expected-revision --reason --actor --maintainer-authorization] | - | composite=abandonNonTerminalLineage",
		}},
	{"edgeJourneys", "j35-correction-budget-exactly-zero", "opted-in",
		"Correction budget of exactly zero: forecasting a correction against it",
		"shape 3 (the budget check sitting behind a different precondition) + shape 4 (guide flow 17 promises spent/remaining/total)",
		[]string{
			"fixture: mode-only change, zero changed lines | - | - | fixture=modeOnlyChange",
			"review start reporting correction_budget 0 | review start [--cwd] | review start --cwd /R | after=rememberLineage",
			contractB4Capture,
			contractB4Results,
			"forecast one correction line against a budget of zero | review finalize [--cwd --correction-lines] | review finalize --correction-lines 1 --cwd /R |",
			contractB4Evidence,
			contractB4Evidenced,
		}},
	{"edgeJourneys", "j36-contract-right-name-wrong-version", "opted-in",
		"Negotiated contract with the right name and a version this build does not have",
		"shape 2 (a correctable request read as terminal) + shape 4 (the continuation must be runnable, not a category)",
		[]string{
			"fixture: repo | - | - | fixture=baseRepo",
			"fixture: stage docs | - | - | fixture=closure",
			"review start with contract version v2 | review start [--cwd --contract] | review start --contract lsh.review-integration/v2 --cwd /R | abort",
		}},
	{"reviewRecoveryJourneys", "j43-recovery-guard-rails-as-an-operator-meets-them", "opted-in",
		"Three correct refusals around healthy approved authority, and the one exit that works",
		"shape 4 (a correct refusal that names nothing runnable) + community deadlock report",
		[]string{
			"fixture: repo | - | - | fixture=baseRepo",
			"fixture: stage docs | - | - | fixture=closure",
			contractB4Start,
			contractB4Finalize,
			"walk into the recovery guard rails | " + contractB4Recover + " | - | composite=recoveryWalkIntoGuardRails",
			"invalidate the healthy approved authority | review invalidate [--cwd --lineage --expected-revision --gate] | review invalidate --lineage L --expected-revision V --gate post-apply --cwd /R |",
			"the refused invalidation changed nothing | - | - | composite=recoveryProveApprovalSurvived",
			"fixture: change the candidate, which is what all three asked for | - | - | fixture=closure",
			"recover, following exactly what the gate then names | " + contractB4Recover + " | - | composite=closure",
		}},
	{"zeroDeltaJourneys", "j72-direct-review-start-refuses-empty-candidate", "opted-in",
		"Direct (non-negotiated) `review start` on a clean, fully-committed worktree refuses instead of minting a zero-delta receipt",
		"issue #2586: a plain `review start` (no --contract) on a clean worktree used to create a lineage and finalize an approved receipt that inspected nothing; the empty-candidate refusal was previously negotiated-route-only",
		[]string{
			"fixture: repo | - | - | fixture=baseRepo",
			"direct review start on a clean worktree refuses, naming --base-ref | review start [--cwd] | review start --cwd /R | after=closure abort",
		}},
	{"zeroDeltaJourneys", "j101-zero-path-base-diff-stops-before-start", "opted-in",
		"Committed-only STATUS stops an empty base-diff instead of offering a START that preflight rejects",
		"issue #3102: #1641's authorized empty-root bootstrap reaches a base-diff whose selected base can equal the candidate; STATUS must return typed STOP, not fresh_target_ready",
		[]string{
			"fixture: root-commit repository | - | - | fixture=baseRepo",
			"committed-only STATUS with the root as base returns the empty-root bootstrap STOP | review status [--next-transition --contract --cwd] | - | composite=requireZeroPathBaseDiffStop",
		}},
	{"lensContextBudgetJourneys", "j102-status-stops-oversized-lens-context", "opted-in",
		"An unrepresentable immutable reviewer context is refused by START instead of becoming a dead lineage",
		"issues #2773 and #3367: a frozen candidate whose complete reviewer evidence exceeds the native budget must be refused before any authority is created",
		[]string{
			"fixture: repository | - | - | fixture=baseRepo",
			"fixture: staged reviewer evidence beyond the byte budget | - | - | fixture=oversizedLensContextCandidate",
			"clear any clone-local review override (a clone may only ever assert off) | " + contractB4ModeCap + " | review mode enable --scope clone --json --cwd /R |",
			"negotiated START refuses the oversized frozen reviewer context without persisting authority | review status [--cwd --contract --agent --lineage --next-transition --untracked-scope --expected-untracked-inventory --intended-untracked] | - | composite=stopOversizedLensContextReview",
		}},
	{"waveFiveJourneys", "j61-pre-pr-multi-segment-delivery-denies-without-composition", "opted-in",
		"Pre-PR multi-segment delivery composition used to rescue now denies, naming a runnable next step",
		"Wave 5 Slice 5 (design decision 1: DELETED edges: EvaluateCompactPrePRChain)",
		[]string{
			"fixture: repo with remote | - | - | fixture=baseRepoWithRemote",
			"fixture: stage first segment | - | - | fixture=closure",
			"review first segment | review start [--cwd --lineage] | review start --lineage wave-five-pre-pr-multi-segment-first --cwd /R |",
			"approve first segment | review finalize [--cwd] | review finalize --lineage wave-five-pre-pr-multi-segment-first --cwd /R |",
			"fixture: commit first segment | - | - | fixture=closure",
			"fixture: stage second segment | - | - | fixture=closure",
			"review second segment | review start [--cwd --lineage] | review start --lineage wave-five-pre-pr-multi-segment-second --cwd /R |",
			"approve second segment | review finalize [--cwd] | review finalize --lineage wave-five-pre-pr-multi-segment-second --cwd /R |",
			"fixture: commit second segment | - | - | fixture=closure",
			"fixture: stage third segment | - | - | fixture=closure",
			"review third segment | review start [--cwd --lineage] | review start --lineage wave-five-pre-pr-multi-segment-third --cwd /R |",
			"approve third segment | review finalize [--cwd] | review finalize --lineage wave-five-pre-pr-multi-segment-third --cwd /R |",
			"fixture: commit third segment | - | - | fixture=closure",
			"three delivered segments deny without composition | review validate [--cwd --gate] | review validate --gate pre-pr --base-ref origin/main --cwd /R | after=requirePrePRMultiSegmentDenialNamesRunnableNextStep",
		}},
	{"issue3772Journeys", "j119-global-review-mode-status-reports-persisted-source", "untouched",
		"#3772: global review mode status reports persisted source across fresh processes",
		"#3772: status must truthfully expose the persisted global source after enable and disable",
		[]string{
			"fixture: repository | - | - | fixture=baseRepo",
			"enable global review mode | " + contractB4ModeCap + " | review mode enable --scope global --json --cwd /R | after=closure",
			"fresh status reports enabled global source | " + contractB4ModeCap + " | review mode status --json --cwd /R | after=closure",
			"disable global review mode | " + contractB4ModeCap + " | review mode disable --scope global --json --cwd /R | after=closure",
			"fresh status reports disabled global source | " + contractB4ModeCap + " | review mode status --json --cwd /R | after=closure",
		}},
	{"issue3776Journeys", "j120-welcome-tui-runs-under-a-real-tty", "untouched",
		"#3776: Welcome TUI renders its stable menu under a real TTY and q exits",
		"#3776: PTY-backed benchmark smoke journey",
		[]string{
			"fixture: repository | - | - | fixture=baseRepo",
			"Welcome TUI renders its menu and quits | - | - | composite=closure",
		}},
	{"issue3813Journeys", "j122-global-review-mode-from-non-git-cwd", "untouched",
		"#3813: global review mode works from a non-Git cwd",
		"#3813: global scope has no repository dimension and must not fail after writing isolated HOME state",
		[]string{
			"fixture: non-Git working directory | - | - | fixture=nonGitReviewModeCWD",
			"enable global review mode outside Git through a PTY | - | - | composite=closure",
			"fresh status reports enabled global source outside Git through a PTY | - | - | composite=closure",
			"disable global review mode outside Git through a PTY | - | - | composite=closure",
		}},
	{"stopHookJourneys", "j125-claude-code-stop-hook-reminds-once-per-candidate", "opted-in",
		"Claude Code Stop hook reminds once per session and candidate",
		"#4064: the hook hands the agent the STATUS preflight route instead of letting it report completion silently",
		[]string{
			"fixture: repo | - | - | fixture=baseRepo",
			"SessionStart baselines the clean repository silently | - | " + contractB4StopHook + " | after=closure stdin=" + `{"session_id":"bench-stop-hook","hook_event_name":"SessionStart","source":"startup"}`,
			"fixture: stage high-risk code | - | - | fixture=stageAuthCode",
			"an unreviewed candidate blocks with the STATUS preflight route | - | " + contractB4StopHook + " | after=closure stdin=" + contractB4StopStdin,
			"the same session and candidate is reminded only once | - | " + contractB4StopHook + " | after=closure stdin=" + contractB4StopStdin,
			"an active Stop hook never reminds | - | " + contractB4StopHook + " | after=closure stdin=" + `{"session_id":"bench-stop-hook","cwd":"","hook_event_name":"Stop","stop_hook_active":true}`,
		}},
}

// TestContractB4JourneyDeclarations pins every journey of the unit's nine
// constructors (retired ones included) field by field, in constructor order,
// with every Args builder evaluated.
func TestContractB4JourneyDeclarations(t *testing.T) {
	got := []contractB4JourneyDecl{}
	for _, constructor := range contractB4Constructors() {
		for _, journey := range constructor.journeys {
			got = append(got, contractB4JourneyDecl{constructor.name, journey.ID, string(journey.Review), journey.Title, journey.Source, contractB4DescribeSteps(journey)})
		}
	}
	if len(got) != len(contractB4Declarations) {
		t.Fatalf("got %d journeys, want %d", len(got), len(contractB4Declarations))
	}
	for index := range got {
		if !reflect.DeepEqual(got[index], contractB4Declarations[index]) {
			t.Errorf("journey %d:\n got %#v\nwant %#v", index, got[index], contractB4Declarations[index])
		}
	}
	// Each constructor builds fresh values: mutating one result leaves the next intact.
	first := edgeJourneys()
	first[0].ID = "mutated"
	if edgeJourneys()[0].ID != "j15-linked-worktree" {
		t.Fatal("edgeJourneys shares its slice between calls")
	}
}

// TestContractB4RememberLineageSteps pins which steps record the lineage memo.
func TestContractB4RememberLineageSteps(t *testing.T) {
	observation := Observation{Stdout: `{"lineage_id":"l9","target_identity":"t9","store_revision":"r9"}`}
	remembers := []string{}
	for _, constructor := range contractB4Constructors() {
		for _, journey := range constructor.journeys {
			for index, step := range journey.Steps {
				if step.After == nil {
					continue
				}
				sandbox := &Sandbox{}
				if err := step.After(sandbox, observation); err == nil && sandbox.Lineage == "l9" && sandbox.Revision == "r9" && sandbox.Target == "t9" {
					remembers = append(remembers, fmt.Sprintf("%s#%d", strings.SplitN(journey.ID, "-", 2)[0], index))
				}
			}
		}
	}
	want := []string{"j15#2", "j15#3", "j16#1", "j16#2", "j18#1", "j18#2", "j19#1", "j20#1", "j21#1", "j22#1", "j22#2", "j23#1", "j23#2",
		"j24#1", "j25#1", "j25#2", "j26#1", "j26#2", "j27#1", "j27#2", "j28#1", "j28#2", "j29#1", "j29#2", "j30#2", "j30#5",
		"j32#2", "j32#3", "j33#2", "j34#2", "j34#4", "j35#1", "j43#2", "j43#3"}
	if !reflect.DeepEqual(remembers, want) {
		t.Fatalf("rememberLineage steps:\n got %q\nwant %q", remembers, want)
	}
}

// ---------------------------------------------------------------------------
// Git helpers
// ---------------------------------------------------------------------------

func TestContractB4GitHelpers(t *testing.T) {
	sandbox := contractB4Sandbox(t)
	if err := baseRepo(sandbox); err != nil {
		t.Fatal(err)
	}
	repo := sandbox.Repo

	// stdout is returned with trailing newlines (only) removed.
	got, err := gitOut(sandbox, repo, "-c", "alias.zz=!printf ' a\\r\\n\\n\\n'", "zz")
	if err != nil || got != " a\r" {
		t.Fatalf("gitOut trim = %q, %v", got, err)
	}
	// It runs with the sandbox environment and tracing switched off.
	got, err = gitOut(sandbox, repo, "-c", "alias.zz=!printf '%s|[%s]' \"$HOME\" \"$GIT_TRACE\"", "zz")
	if err != nil || got != sandbox.Home+"|[]" {
		t.Fatalf("gitOut env = %q, %v", got, err)
	}
	if _, err := os.Stat(sandbox.TracePath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("gitOut wrote the git trace: %v", err)
	}
	// A failure returns the raw stdout and "git <args>: <err>: <stderr>".
	got, err = gitOut(sandbox, repo, "-c", "alias.zz=!printf 'a\\n\\n'; echo oops >&2; exit 3", "zz")
	if got != "a\n\n" {
		t.Fatalf("gitOut failure stdout = %q", got)
	}
	contractB4WantErr(t, err, "git -c alias.zz=!printf 'a\\n\\n'; echo oops >&2; exit 3 zz: exit status 3: oops\n")
	if _, err := gitOut(sandbox, filepath.Join(sandbox.Root, "absent"), "status"); err == nil {
		t.Fatal("gitOut in a missing directory succeeded")
	}

	gitDirPath, err := gitDir(sandbox, repo)
	if err != nil || gitDirPath != filepath.Join(repo, ".git") {
		t.Fatalf("gitDir = %q, %v", gitDirPath, err)
	}
	common, err := gitCommonDir(sandbox, repo)
	if err != nil || common != filepath.Join(repo, ".git") {
		t.Fatalf("gitCommonDir = %q, %v", common, err)
	}

	contractB4WantErr(t, gitExpectFailure(sandbox, repo, "status", "--short"), "git status --short succeeded but the fixture needs it to conflict")
	if err := gitExpectFailure(sandbox, repo, "merge", "no-such-branch"); err != nil {
		t.Fatalf("gitExpectFailure on a failing command = %v", err)
	}

	contractB4WantErr(t, requireMidOperationMarker(sandbox, "MERGE_HEAD", "merge"),
		"fixture claims a merge in progress but MERGE_HEAD is absent: stat "+filepath.Join(repo, ".git", "MERGE_HEAD")+": no such file or directory")
}

func TestContractB4ArgumentBuilders(t *testing.T) {
	run := &journeyRun{sandbox: &Sandbox{Repo: "/repo"}}
	parts := []string{"review", "status"}
	got := productArgsFor(run, parts...)
	if !reflect.DeepEqual(got, []string{"review", "status", "--cwd", "/repo"}) {
		t.Fatalf("productArgsFor = %q", got)
	}
	got[0] = "mutated"
	if parts[0] != "review" {
		t.Fatal("productArgsFor writes into the caller's slice")
	}
	if got := productArgsFor(run); !reflect.DeepEqual(got, []string{"--cwd", "/repo"}) {
		t.Fatalf("productArgsFor() = %q", got)
	}

	build := scratchArgs("main", "review", "start")
	_, err := build(&Sandbox{Scratch: map[string]string{}})
	contractB4WantErr(t, err, `no scratch repository named "main"`)
	first, err := build(&Sandbox{Repo: "/ignored", Scratch: map[string]string{"main": "/m"}})
	if err != nil || !reflect.DeepEqual(first, []string{"review", "start", "--cwd", "/m"}) {
		t.Fatalf("scratchArgs = %q, %v", first, err)
	}
	first[0] = "mutated"
	if again, _ := build(&Sandbox{Scratch: map[string]string{"main": "/m"}}); again[0] != "review" {
		t.Fatal("scratchArgs shares its slice between calls")
	}

	invalidate := contractB4Journey(t, reviewRecoveryJourneys(), "j43-recovery-guard-rails-as-an-operator-meets-them").Steps[5].Args
	for _, sandbox := range []*Sandbox{{Lineage: " ", Revision: "V"}, {Lineage: "L", Revision: "\t"}} {
		_, err := invalidate(sandbox)
		contractB4WantErr(t, err, fmt.Sprintf("no lineage recorded to invalidate: lineage %q revision %q", sandbox.Lineage, sandbox.Revision))
	}
}

// ---------------------------------------------------------------------------
// Fixtures
// ---------------------------------------------------------------------------

// contractB4State renders the sandbox's current repository: its path under
// Root, then (for a working tree) branch, log subjects, porcelain status,
// index modes, mid-operation markers and every file with its content (a
// symlink as "->target", a file over 200 bytes as its size), plus the
// Scratch entries. Root is replaced by <root>.
func contractB4State(t *testing.T, sandbox *Sandbox) string {
	t.Helper()
	rel, _ := filepath.Rel(sandbox.Root, sandbox.Repo)
	scrub := func(text string) string { return strings.ReplaceAll(text, sandbox.Root, "<root>") }
	scratch := []string{}
	for key, value := range sandbox.Scratch {
		scratch = append(scratch, key+"="+scrub(value))
	}
	sort.Strings(scratch)
	bare, err := contractB4Git(t, sandbox, sandbox.Repo, "rev-parse", "--is-bare-repository")
	if err != nil {
		entries, _ := os.ReadDir(sandbox.Repo)
		return fmt.Sprintf("repo=%s nongit entries=%d scratch=%v", rel, len(entries), scratch)
	}
	if bare == "true" {
		return fmt.Sprintf("repo=%s bare refs=%q scratch=%v", rel, contractB4MustGit(t, sandbox, sandbox.Repo, "for-each-ref"), scratch)
	}
	files := []string{}
	_ = filepath.Walk(sandbox.Repo, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() && info.Name() == ".git" {
			return filepath.SkipDir
		}
		if info.IsDir() {
			return nil
		}
		name, _ := filepath.Rel(sandbox.Repo, path)
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			target, _ := os.Readlink(path)
			files = append(files, name+"->"+target)
		default:
			raw, _ := os.ReadFile(path)
			if content := scrub(string(raw)); len(content) > 200 {
				files = append(files, fmt.Sprintf("%s:<%d bytes>", name, len(raw)))
			} else {
				files = append(files, fmt.Sprintf("%s:%q", name, content))
			}
		}
		return nil
	})
	modes := []string{}
	if index, _ := contractB4Git(t, sandbox, sandbox.Repo, "ls-files", "-s"); index != "" {
		for _, line := range strings.Split(index, "\n") {
			fields := strings.Fields(line)
			modes = append(modes, fields[0]+" "+line[strings.Index(line, "\t")+1:])
		}
	}
	gitDirPath := contractB4MustGit(t, sandbox, sandbox.Repo, "rev-parse", "--absolute-git-dir")
	markers := []string{}
	for _, marker := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "rebase-merge", "rebase-apply"} {
		if _, err := os.Stat(filepath.Join(gitDirPath, marker)); err == nil {
			markers = append(markers, marker)
		}
	}
	log, _ := contractB4Git(t, sandbox, sandbox.Repo, "log", "--format=%s")
	return fmt.Sprintf("repo=%s branch=%q log=%q status=%q modes=%q markers=%v files=%q scratch=%v", rel,
		contractB4MustGit(t, sandbox, sandbox.Repo, "branch", "--show-current"), log,
		contractB4MustGit(t, sandbox, sandbox.Repo, "status", "--porcelain"), modes, markers, files, scratch)
}

var contractB4FixtureStates = map[string]string{
	"j15-linked-worktree":                                          "repo=home/demo-worktree branch=\"feature\" log=\"initial\" status=\"A  docs/worktree.md\" modes=[\"100644 .gitignore\" \"100644 README.md\" \"100644 docs/worktree.md\"] markers=[] files=[\".git:\\\"gitdir: <root>/home/demo/.git/worktrees/demo-worktree\\\\n\\\"\" \".gitignore:\\\".claude/\\\\n.lsh/\\\\n\\\"\" \"README.md:\\\"# demo\\\\n\\\\nhello\\\\n\\\"\" \"docs/worktree.md:\\\"# worktree\\\\n\\\\nplain prose, no executable content.\\\\n\\\"\"] scratch=[main=<root>/home/demo worktree=<root>/home/demo-worktree]",
	"j16-detached-head":                                            "repo=home/demo branch=\"\" log=\"second\\ninitial\" status=\"A  docs/detached.md\" modes=[\"100644 .gitignore\" \"100644 README.md\" \"100644 docs/detached.md\"] markers=[] files=[\".gitignore:\\\".claude/\\\\n.lsh/\\\\n\\\"\" \"README.md:\\\"# demo\\\\n\\\\nhello\\\\n\\\\nsecond\\\\n\\\"\" \"docs/detached.md:\\\"# detached\\\\n\\\\nplain prose, no executable content.\\\\n\\\"\"] scratch=[]",
	"j17-bare-repository":                                          "repo=home/bare.git bare refs=\"\" scratch=[]",
	"j18-space-and-non-ascii-path":                                 "repo=home/demo repo ñ 日本 dir branch=\"main\" log=\"initial\" status=\"A  docs/ünïcödé.md\" modes=[\"100644 .gitignore\" \"100644 README.md\" \"100644 docs/ünïcödé.md\"] markers=[] files=[\".gitignore:\\\".claude/\\\\n.lsh/\\\\n\\\"\" \"README.md:\\\"# demo\\\\n\\\\nhello\\\\n\\\"\" \"docs/ünïcödé.md:\\\"# unicode\\\\n\\\\nplain prose, no executable content.\\\\n\\\"\"] scratch=[]",
	"j19-submodule-gitlink":                                        "repo=home/demo branch=\"main\" log=\"initial\" status=\"A  .gitmodules\\nA  vendor/sub\" modes=[\"100644 .gitignore\" \"100644 .gitmodules\" \"100644 README.md\" \"160000 vendor/sub\"] markers=[] files=[\".gitignore:\\\".claude/\\\\n.lsh/\\\\n\\\"\" \".gitmodules:\\\"[submodule \\\\\\\"vendor/sub\\\\\\\"]\\\\n\\\\tpath = vendor/sub\\\\n\\\\turl = <root>/home/sub\\\\n\\\"\" \"README.md:\\\"# demo\\\\n\\\\nhello\\\\n\\\"\" \"vendor/sub/.git:\\\"gitdir: ../../.git/modules/vendor/sub\\\\n\\\"\" \"vendor/sub/.gitignore:\\\".claude/\\\\n.lsh/\\\\n\\\"\" \"vendor/sub/sub.txt:\\\"sub\\\\n\\\"\"] scratch=[]",
	"j20-symlink-candidate":                                        "repo=home/demo branch=\"main\" log=\"initial\" status=\"A  LINK.md\" modes=[\"100644 .gitignore\" \"120000 LINK.md\" \"100644 README.md\"] markers=[] files=[\".gitignore:\\\".claude/\\\\n.lsh/\\\\n\\\"\" \"LINK.md->README.md\" \"README.md:\\\"# demo\\\\n\\\\nhello\\\\n\\\"\"] scratch=[]",
	"j21-mode-only-change":                                         "repo=home/demo branch=\"main\" log=\"add tool\\ninitial\" status=\"M  tool.sh\" modes=[\"100644 .gitignore\" \"100644 README.md\" \"100755 tool.sh\"] markers=[] files=[\".gitignore:\\\".claude/\\\\n.lsh/\\\\n\\\"\" \"README.md:\\\"# demo\\\\n\\\\nhello\\\\n\\\"\" \"tool.sh:\\\"#!/bin/sh\\\\necho hi\\\\n\\\"\"] scratch=[]",
	"j22-pure-rename":                                              "repo=home/demo branch=\"main\" log=\"add guide\\ninitial\" status=\"R  docs/guide.md -> docs/handbook.md\" modes=[\"100644 .gitignore\" \"100644 README.md\" \"100644 docs/handbook.md\"] markers=[] files=[\".gitignore:\\\".claude/\\\\n.lsh/\\\\n\\\"\" \"README.md:\\\"# demo\\\\n\\\\nhello\\\\n\\\"\" \"docs/handbook.md:\\\"# guide\\\\n\\\\nprose line one.\\\\nprose line two.\\\\n\\\"\"] scratch=[]",
	"j23-deletion-only":                                            "repo=home/demo branch=\"main\" log=\"add old\\ninitial\" status=\"D  docs/old.md\" modes=[\"100644 .gitignore\" \"100644 README.md\"] markers=[] files=[\".gitignore:\\\".claude/\\\\n.lsh/\\\\n\\\"\" \"README.md:\\\"# demo\\\\n\\\\nhello\\\\n\\\"\"] scratch=[]",
	"j24-empty-file":                                               "repo=home/demo branch=\"main\" log=\"initial\" status=\"A  EMPTY\" modes=[\"100644 .gitignore\" \"100644 EMPTY\" \"100644 README.md\"] markers=[] files=[\".gitignore:\\\".claude/\\\\n.lsh/\\\\n\\\"\" \"EMPTY:\\\"\\\"\" \"README.md:\\\"# demo\\\\n\\\\nhello\\\\n\\\"\"] scratch=[]",
	"j25-no-trailing-newline":                                      "repo=home/demo branch=\"main\" log=\"initial\" status=\"A  docs/nonewline.md\" modes=[\"100644 .gitignore\" \"100644 README.md\" \"100644 docs/nonewline.md\"] markers=[] files=[\".gitignore:\\\".claude/\\\\n.lsh/\\\\n\\\"\" \"README.md:\\\"# demo\\\\n\\\\nhello\\\\n\\\"\" \"docs/nonewline.md:\\\"# nonewline\\\\n\\\\nlast line without a terminator\\\"\"] scratch=[]",
	"j26-crlf-content":                                             "repo=home/demo branch=\"main\" log=\"initial\" status=\"A  docs/crlf.md\" modes=[\"100644 .gitignore\" \"100644 README.md\" \"100644 docs/crlf.md\"] markers=[] files=[\".gitignore:\\\".claude/\\\\n.lsh/\\\\n\\\"\" \"README.md:\\\"# demo\\\\n\\\\nhello\\\\n\\\"\" \"docs/crlf.md:\\\"# crlf\\\\r\\\\n\\\\r\\\\nplain prose with carriage returns.\\\\r\\\\n\\\"\"] scratch=[]",
	"j27-merge-in-progress":                                        "repo=home/demo branch=\"main\" log=\"main side\\nshared base\\ninitial\" status=\"M  docs/shared.md\" modes=[\"100644 .gitignore\" \"100644 README.md\" \"100644 docs/shared.md\"] markers=[MERGE_HEAD] files=[\".gitignore:\\\".claude/\\\\n.lsh/\\\\n\\\"\" \"README.md:\\\"# demo\\\\n\\\\nhello\\\\n\\\"\" \"docs/shared.md:\\\"# shared\\\\n\\\\nresolved prose combining both sides.\\\\n\\\"\"] scratch=[]",
	"j28-rebase-in-progress":                                       "repo=home/demo branch=\"\" log=\"other side\\nshared base\\ninitial\" status=\"M  docs/shared.md\" modes=[\"100644 .gitignore\" \"100644 README.md\" \"100644 docs/shared.md\"] markers=[rebase-merge] files=[\".gitignore:\\\".claude/\\\\n.lsh/\\\\n\\\"\" \"README.md:\\\"# demo\\\\n\\\\nhello\\\\n\\\"\" \"docs/shared.md:\\\"# shared\\\\n\\\\nresolved prose combining both sides.\\\\n\\\"\"] scratch=[]",
	"j29-cherry-pick-in-progress":                                  "repo=home/demo branch=\"main\" log=\"main side\\nshared base\\ninitial\" status=\"M  docs/shared.md\" modes=[\"100644 .gitignore\" \"100644 README.md\" \"100644 docs/shared.md\"] markers=[CHERRY_PICK_HEAD] files=[\".gitignore:\\\".claude/\\\\n.lsh/\\\\n\\\"\" \"README.md:\\\"# demo\\\\n\\\\nhello\\\\n\\\"\" \"docs/shared.md:\\\"# shared\\\\n\\\\nresolved prose combining both sides.\\\\n\\\"\"] scratch=[]",
	"j30-kill-switch-flipped-mid-review":                           "repo=home/demo branch=\"main\" log=\"initial\" status=\"A  docs/flipped.md\" modes=[\"100644 .gitignore\" \"100644 README.md\" \"100644 docs/flipped.md\"] markers=[] files=[\".gitignore:\\\".claude/\\\\n.lsh/\\\\n\\\"\" \"README.md:\\\"# demo\\\\n\\\\nhello\\\\n\\\"\" \"docs/flipped.md:\\\"# flipped\\\\n\\\\nplain prose, no executable content.\\\\n\\\"\"] scratch=[]",
	"j31-nonsense-mode-value":                                      "repo=home/demo branch=\"main\" log=\"initial\" status=\"A  docs/nonsense.md\" modes=[\"100644 .gitignore\" \"100644 README.md\" \"100644 docs/nonsense.md\"] markers=[] files=[\".gitignore:\\\".claude/\\\\n.lsh/\\\\n\\\"\" \"README.md:\\\"# demo\\\\n\\\\nhello\\\\n\\\"\" \"docs/nonsense.md:\\\"# nonsense\\\\n\\\\nplain prose, no executable content.\\\\n\\\"\"] scratch=[]",
	"j32-recovery-of-a-recovery":                                   "repo=home/demo branch=\"main\" log=\"initial\" status=\"A  docs/one.md\\nA  docs/three.md\\nA  docs/two.md\" modes=[\"100644 .gitignore\" \"100644 README.md\" \"100644 docs/one.md\" \"100644 docs/three.md\" \"100644 docs/two.md\"] markers=[] files=[\".gitignore:\\\".claude/\\\\n.lsh/\\\\n\\\"\" \"README.md:\\\"# demo\\\\n\\\\nhello\\\\n\\\"\" \"docs/one.md:\\\"# one\\\\n\\\\nplain prose, no executable content.\\\\n\\\"\" \"docs/three.md:\\\"# three\\\\n\\\\nplain prose, no executable content.\\\\n\\\"\" \"docs/two.md:\\\"# two\\\\n\\\\nplain prose, no executable content.\\\\n\\\"\"] scratch=[]",
	"j33-escalate-then-recover":                                    "repo=home/demo branch=\"main\" log=\"initial\" status=\"A  docs/escalated.md\" modes=[\"100644 .gitignore\" \"100644 README.md\" \"100644 docs/escalated.md\"] markers=[] files=[\".gitignore:\\\".claude/\\\\n.lsh/\\\\n\\\"\" \"README.md:\\\"# demo\\\\n\\\\nhello\\\\n\\\"\" \"docs/escalated.md:\\\"# escalated\\\\n\\\\nplain prose, no executable content.\\\\n\\\"\"] scratch=[]",
	"j34-abandon-then-start-again":                                 "repo=home/demo branch=\"main\" log=\"initial\" status=\"A  internal/auth/session.go\" modes=[\"100644 .gitignore\" \"100644 README.md\" \"100644 internal/auth/session.go\"] markers=[] files=[\".gitignore:\\\".claude/\\\\n.lsh/\\\\n\\\"\" \"README.md:\\\"# demo\\\\n\\\\nhello\\\\n\\\"\" \"internal/auth/session.go:\\\"package auth\\\\n\\\\n// CheckToken reports whether a session token is present.\\\\nfunc CheckToken(token string) bool {\\\\n\\\\treturn token != \\\\\\\"\\\\\\\"\\\\n}\\\\n\\\"\"] scratch=[]",
	"j35-correction-budget-exactly-zero":                           "repo=home/demo branch=\"main\" log=\"add tool\\ninitial\" status=\"M  tool.sh\" modes=[\"100644 .gitignore\" \"100644 README.md\" \"100755 tool.sh\"] markers=[] files=[\".gitignore:\\\".claude/\\\\n.lsh/\\\\n\\\"\" \"README.md:\\\"# demo\\\\n\\\\nhello\\\\n\\\"\" \"tool.sh:\\\"#!/bin/sh\\\\necho hi\\\\n\\\"\"] scratch=[]",
	"j36-contract-right-name-wrong-version":                        "repo=home/demo branch=\"main\" log=\"initial\" status=\"A  docs/contract.md\" modes=[\"100644 .gitignore\" \"100644 README.md\" \"100644 docs/contract.md\"] markers=[] files=[\".gitignore:\\\".claude/\\\\n.lsh/\\\\n\\\"\" \"README.md:\\\"# demo\\\\n\\\\nhello\\\\n\\\"\" \"docs/contract.md:\\\"# contract\\\\n\\\\nplain prose, no executable content.\\\\n\\\"\"] scratch=[]",
	"j43-recovery-guard-rails-as-an-operator-meets-them":           "repo=home/demo branch=\"main\" log=\"initial\" status=\"A  docs/changed.md\\nA  docs/healthy.md\" modes=[\"100644 .gitignore\" \"100644 README.md\" \"100644 docs/changed.md\" \"100644 docs/healthy.md\"] markers=[] files=[\".gitignore:\\\".claude/\\\\n.lsh/\\\\n\\\"\" \"README.md:\\\"# demo\\\\n\\\\nhello\\\\n\\\"\" \"docs/changed.md:\\\"# changed\\\\n\\\\nplain prose, no executable content.\\\\n\\\"\" \"docs/healthy.md:\\\"# healthy\\\\n\\\\nplain prose, no executable content.\\\\n\\\"\"] scratch=[]",
	"j72-direct-review-start-refuses-empty-candidate":              "repo=home/demo branch=\"main\" log=\"initial\" status=\"\" modes=[\"100644 .gitignore\" \"100644 README.md\"] markers=[] files=[\".gitignore:\\\".claude/\\\\n.lsh/\\\\n\\\"\" \"README.md:\\\"# demo\\\\n\\\\nhello\\\\n\\\"\"] scratch=[]",
	"j101-zero-path-base-diff-stops-before-start":                  "repo=home/demo branch=\"main\" log=\"initial\" status=\"\" modes=[\"100644 .gitignore\" \"100644 README.md\"] markers=[] files=[\".gitignore:\\\".claude/\\\\n.lsh/\\\\n\\\"\" \"README.md:\\\"# demo\\\\n\\\\nhello\\\\n\\\"\"] scratch=[]",
	"j102-status-stops-oversized-lens-context":                     "repo=home/demo branch=\"main\" log=\"initial\" status=\"A  candidate/bulk-00.txt\\nA  candidate/bulk-01.txt\" modes=[\"100644 .gitignore\" \"100644 README.md\" \"100644 candidate/bulk-00.txt\" \"100644 candidate/bulk-01.txt\"] markers=[] files=[\".gitignore:\\\".claude/\\\\n.lsh/\\\\n\\\"\" \"README.md:\\\"# demo\\\\n\\\\nhello\\\\n\\\"\" \"candidate/bulk-00.txt:<2400000 bytes>\" \"candidate/bulk-01.txt:<2400000 bytes>\"] scratch=[]",
	"j61-pre-pr-multi-segment-delivery-denies-without-composition": "repo=home/demo branch=\"main\" log=\"docs: wave five segment three\\ndocs: wave five segment two\\ndocs: wave five segment one\\ninitial\" status=\"\" modes=[\"100644 .gitignore\" \"100644 README.md\" \"100644 docs/wave-five-segment-one.md\" \"100644 docs/wave-five-segment-three.md\" \"100644 docs/wave-five-segment-two.md\"] markers=[] files=[\".gitignore:\\\".claude/\\\\n.lsh/\\\\n\\\"\" \"README.md:\\\"# demo\\\\n\\\\nhello\\\\n\\\"\" \"docs/wave-five-segment-one.md:\\\"# wave-five-segment-one\\\\n\\\\nplain prose, no executable content.\\\\n\\\"\" \"docs/wave-five-segment-three.md:\\\"# wave-five-segment-three\\\\n\\\\nplain prose, no executable content.\\\\n\\\"\" \"docs/wave-five-segment-two.md:\\\"# wave-five-segment-two\\\\n\\\\nplain prose, no executable content.\\\\n\\\"\"] scratch=[]",
	"j119-global-review-mode-status-reports-persisted-source":      "repo=home/demo branch=\"main\" log=\"initial\" status=\"\" modes=[\"100644 .gitignore\" \"100644 README.md\"] markers=[] files=[\".gitignore:\\\".claude/\\\\n.lsh/\\\\n\\\"\" \"README.md:\\\"# demo\\\\n\\\\nhello\\\\n\\\"\"] scratch=[]",
	"j120-welcome-tui-runs-under-a-real-tty":                       "repo=home/demo branch=\"main\" log=\"initial\" status=\"\" modes=[\"100644 .gitignore\" \"100644 README.md\"] markers=[] files=[\".gitignore:\\\".claude/\\\\n.lsh/\\\\n\\\"\" \"README.md:\\\"# demo\\\\n\\\\nhello\\\\n\\\"\"] scratch=[]",
	"j122-global-review-mode-from-non-git-cwd":                     "repo=not-a-git-repo nongit entries=0 scratch=[]",
	"j125-claude-code-stop-hook-reminds-once-per-candidate":        "repo=home/demo branch=\"main\" log=\"initial\" status=\"A  internal/auth/session.go\" modes=[\"100644 .gitignore\" \"100644 README.md\" \"100644 internal/auth/session.go\"] markers=[] files=[\".gitignore:\\\".claude/\\\\n.lsh/\\\\n\\\"\" \"README.md:\\\"# demo\\\\n\\\\nhello\\\\n\\\"\" \"internal/auth/session.go:\\\"package auth\\\\n\\\\n// CheckToken reports whether a session token is present.\\\\nfunc CheckToken(token string) bool {\\\\n\\\\treturn token != \\\\\\\"\\\\\\\"\\\\n}\\\\n\\\"\"] scratch=[]",
}

// TestContractB4JourneyFixtureState runs every fixture step of each journey
// of the unit in a fresh sandbox and pins the resulting repository.
func TestContractB4JourneyFixtureState(t *testing.T) {
	for _, constructor := range contractB4Constructors() {
		for _, journey := range constructor.journeys {
			sandbox := contractB4Sandbox(t)
			for _, step := range journey.Steps {
				if step.Fixture != nil {
					if err := step.Fixture(sandbox); err != nil {
						t.Fatalf("%s / %s: %v", journey.ID, step.Name, err)
					}
				}
			}
			if got := contractB4State(t, sandbox); got != contractB4FixtureStates[journey.ID] {
				t.Errorf("%s fixture state:\n got %s\nwant %s", journey.ID, got, contractB4FixtureStates[journey.ID])
			}
		}
	}
}

// TestContractB4FixtureProofs pins what the fixtures leave beyond the
// repository itself and the fixture behavior a state snapshot cannot show.
func TestContractB4FixtureProofs(t *testing.T) {
	sandbox := contractB4Sandbox(t)
	if err := linkedWorktree(sandbox); err != nil {
		t.Fatal(err)
	}
	main, worktree := filepath.Join(sandbox.Home, "demo"), filepath.Join(sandbox.Home, "demo-worktree")
	if sandbox.Repo != worktree || sandbox.Scratch["main"] != main || sandbox.Scratch["worktree"] != worktree || len(sandbox.Scratch) != 2 {
		t.Fatalf("linkedWorktree Repo %q Scratch %v", sandbox.Repo, sandbox.Scratch)
	}
	if info, err := os.Lstat(filepath.Join(worktree, ".git")); err != nil || info.IsDir() {
		t.Fatalf("worktree .git is not a file: %v", err)
	}
	if common, err := gitCommonDir(sandbox, worktree); err != nil || common != filepath.Join(main, ".git") {
		t.Fatalf("gitCommonDir(worktree) = %q, %v", common, err)
	}
	if own, err := gitDir(sandbox, worktree); err != nil || own != filepath.Join(main, ".git", "worktrees", "demo-worktree") {
		t.Fatalf("gitDir(worktree) = %q, %v", own, err)
	}
	if branch := contractB4MustGit(t, sandbox, main, "branch", "--show-current"); branch != "main" {
		t.Fatalf("main worktree branch = %q", branch)
	}
	// j15's second fixture stages into the main tree by its Scratch path.
	j15 := contractB4Journey(t, edgeJourneys(), "j15-linked-worktree")
	if err := j15.Steps[5].Fixture(sandbox); err != nil {
		t.Fatal(err)
	}
	if status := contractB4MustGit(t, sandbox, main, "status", "--porcelain"); status != "A  docs/main.md" {
		t.Fatalf("main worktree status = %q", status)
	}

	// nonsenseGlobalMode writes a readable global record into HOME.
	mode := contractB4Sandbox(t)
	if err := nonsenseGlobalMode(mode); err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"installed_agents\": null,\n  \"rdd_mode\": \"sometimes\",\n  \"rdd_mode_recorded_at\": \"2026-01-01T00:00:00Z\"\n}\n"
	if got := contractB4ReadFile(t, filepath.Join(mode.Home, ".lsh", "state.json")); got != want {
		t.Fatalf("state.json = %q, want %q", got, want)
	}

	// The oversized candidate: two staged files of 100000 identical lines.
	big := contractB4Sandbox(t)
	if err := baseRepo(big); err != nil {
		t.Fatal(err)
	}
	if err := oversizedLensContextCandidate(big); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"bulk-00.txt", "bulk-01.txt"} {
		if contractB4ReadFile(t, filepath.Join(big.Repo, "candidate", name)) != strings.Repeat("oversized evidence line\n", 100_000) {
			t.Fatalf("%s content differs", name)
		}
	}

	// nonGitReviewModeCWD moves Repo to an empty directory under Root.
	nonGit := contractB4Sandbox(t)
	if err := nonGitReviewModeCWD(nonGit); err != nil || nonGit.Repo != filepath.Join(nonGit.Root, "not-a-git-repo") {
		t.Fatalf("nonGitReviewModeCWD = %q, %v", nonGit.Repo, err)
	}
	if err := nonGitReviewModeCWD(nonGit); err != nil {
		t.Fatalf("nonGitReviewModeCWD is not repeatable: %v", err)
	}
}

// TestContractB4StageProseBindsItsFirstRepository pins an oddity: a builder
// made with an empty repository resolves it on its first call and keeps that
// repository for every later call, whatever sandbox it is given.
func TestContractB4StageProseBindsItsFirstRepository(t *testing.T) {
	first, second := contractB4Sandbox(t), contractB4Sandbox(t)
	for _, sandbox := range []*Sandbox{first, second} {
		if err := baseRepo(sandbox); err != nil {
			t.Fatal(err)
		}
	}
	build := stageProse("", "x")
	if err := build(first); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(first.Repo, "docs", "x.md")); err != nil {
		t.Fatal(err)
	}
	if err := build(second); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(second.Repo, "docs", "x.md")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("second call wrote into its own sandbox: %v", err)
	}
	if contractB4ReadFile(t, filepath.Join(first.Repo, "docs", "x.md")) != "# x\n\nplain prose, no executable content.\n" {
		t.Fatal("second call did not rewrite the first repository")
	}
	// A named repository is used as given, never the sandbox's.
	if err := stageProse(second.Repo, "named")(first); err != nil {
		t.Fatal(err)
	}
	if status := contractB4MustGit(t, second, second.Repo, "status", "--porcelain"); status != "A  docs/named.md" {
		t.Fatalf("named stageProse status = %q", status)
	}
}

// TestContractB4AwkwardPathNeedsAResolvedRoot pins that the awkward-path
// proof compares the unresolved path with git's resolved toplevel, so it
// fails when the sandbox root sits under a symlink (macOS /var).
func TestContractB4AwkwardPathNeedsAResolvedRoot(t *testing.T) {
	link := filepath.Join(contractB4RealPath(t, t.TempDir()), "link")
	target := contractB4RealPath(t, t.TempDir())
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	sandbox, err := newSandbox("/nonexistent/lsh", link)
	if err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(link, "home", "demo repo ñ 日本 dir")
	contractB4WantErr(t, awkwardPath(sandbox), fmt.Sprintf("fixture claims path %q but git reports %q", repo, filepath.Join(target, "home", "demo repo ñ 日本 dir")))
	if sandbox.Repo != filepath.Join(link, "home", "demo") {
		t.Fatalf("a failed proof still moved Repo to %q", sandbox.Repo)
	}
}

// ---------------------------------------------------------------------------
// Shared types
// ---------------------------------------------------------------------------

func TestContractB4AuthorityTypes(t *testing.T) {
	const head = `{"status":"ok","entries":[{"lineage_id":"L1","state":"escalated","revision":"R1","snapshot_identity":"S1",
	"discarded_work":{"captured_lens_results":["risk","tests"],"findings_present":true,"evidence_records_present":false}},{"lineage_id":"L2"}]}`
	var parsed authorityHead
	if err := json.Unmarshal([]byte(head), &parsed); err != nil {
		t.Fatal(err)
	}
	want := authorityHead{Status: "ok", Entries: []authorityEntry{
		{LineageID: "L1", State: "escalated", Revision: "R1", SnapshotIdentity: "S1",
			DiscardedWork: authorityDiscardedWork{CapturedLensResults: []string{"risk", "tests"}, FindingsPresent: true}},
		{LineageID: "L2"},
	}}
	if !reflect.DeepEqual(parsed, want) {
		t.Fatalf("authorityHead = %+v", parsed)
	}
	if got := renderAbandonAuthorization(parsed.Entries[0], "bench", "operator_disposition"); got != "lsh.review-abandon-authorization/v2\nlineage=L1\nrevision=R1\nsnapshot_identity=S1\nreason=operator_disposition\ncaptured_lens_results=risk,tests\nfindings_present=true\nevidence_records_present=false\nactor=bench" {
		t.Fatalf("renderAbandonAuthorization = %q", got)
	}
	if got := renderAbandonAuthorization(authorityEntry{}, "", ""); got != "lsh.review-abandon-authorization/v2\nlineage=\nrevision=\nsnapshot_identity=\nreason=\ncaptured_lens_results=\nfindings_present=false\nevidence_records_present=false\nactor=" {
		t.Fatalf("renderAbandonAuthorization(zero) = %q", got)
	}
	encoded, _ := json.Marshal(parsed.Entries[1])
	if string(encoded) != `{"lineage_id":"L2","state":"","revision":"","snapshot_identity":"","discarded_work":{"captured_lens_results":null,"findings_present":false,"evidence_records_present":false}}` {
		t.Fatalf("authorityEntry JSON = %s", encoded)
	}

	var denial gateDenial
	if err := json.Unmarshal([]byte(`{"result":"invalidated","context":{"scope_change":{"predecessor_lineage_id":"P","predecessor_revision":"PR","recovery_operation":"review.recover","recovery_required_inputs":["successor_lineage"]}}}`), &denial); err != nil {
		t.Fatal(err)
	}
	change := denial.Context.ScopeChange
	if denial.Result != "invalidated" || change.PredecessorLineageID != "P" || change.PredecessorRevision != "PR" ||
		change.RecoveryOperation != "review.recover" || !reflect.DeepEqual(change.RecoveryRequiredInput, []string{"successor_lineage"}) {
		t.Fatalf("gateDenial = %+v", denial)
	}

	record, _ := json.Marshal(globalModeRecord{InstalledAgents: []string{"a"}, RDDMode: "on", RDDModeRecorded: "t"})
	if string(record) != `{"installed_agents":["a"],"rdd_mode":"on","rdd_mode_recorded_at":"t"}` {
		t.Fatalf("globalModeRecord JSON = %s", record)
	}
}

// ---------------------------------------------------------------------------
// Composite drives
// ---------------------------------------------------------------------------

func contractB4Denial(lineage, revision string) string {
	return "\n" + `{"result":"invalidated","context":{"scope_change":{"predecessor_lineage_id":"` + lineage + `","predecessor_revision":"` + revision + `"}}}` + "\n"
}

func TestContractB4RecoverScopeChangeRoundTrip(t *testing.T) {
	h := contractB4NewHarness(t, contractB4Reply{stdout: contractB4Denial("P1", "R1"), code: 1})
	repo := h.run.sandbox.Repo
	if err := recoverScopeChangeRoundTrip("succ")(h.run); err != nil {
		t.Fatal(err)
	}
	gate := []string{"review", "validate", "--gate", "pre-commit", "--cwd", repo}
	contractB4EqualCalls(t, h, gate,
		contractB4Argv("review", "recover", "--predecessor-lineage", "P1", "--expected-predecessor-revision", "R1", "--successor-lineage", "succ", "--disposition", "scope_changed", "--cwd", repo),
		contractB4Argv("review", "finalize", "--cwd", repo), gate)
	if !reflect.DeepEqual(h.modelRuns(), []bool{false, false, false, false}) {
		t.Fatal("recovery invocations are not model runs")
	}

	h = contractB4NewHarness(t, contractB4Reply{stdout: "denied", stderr: "\nfirst\nsecond"})
	contractB4WantErr(t, recoverScopeChangeRoundTrip("s")(h.run), "parse gate denial: invalid character 'd' looking for beginning of value (stderr: first)")
	for _, missing := range []string{contractB4Denial("", "R"), contractB4Denial("P", "")} {
		h = contractB4NewHarness(t, contractB4Reply{stdout: missing})
		contractB4WantErr(t, recoverScopeChangeRoundTrip("s")(h.run), `gate result "invalidated" named no recoverable predecessor`)
		if len(h.calls()) != 1 {
			t.Fatal("an unrecoverable denial stops after the gate")
		}
	}

	// The journeys pass their own successor names.
	for _, c := range []struct {
		journeys []Journey
		id       string
		step     int
		name     string
	}{
		{edgeJourneys(), "j32-recovery-of-a-recovery", 5, "review-successor-one"},
		{edgeJourneys(), "j32-recovery-of-a-recovery", 7, "review-successor-two"},
		{reviewRecoveryJourneys(), "j43-recovery-guard-rails-as-an-operator-meets-them", 8, "review-guardrail-successor"},
	} {
		h = contractB4NewHarness(t, contractB4Reply{stdout: contractB4Denial("P", "R")})
		if err := contractB4Journey(t, c.journeys, c.id).Steps[c.step].Composite(h.run); err != nil {
			t.Fatal(err)
		}
		if got := h.calls()[1][7]; got != c.name {
			t.Errorf("%s step %d successor = %q, want %q", c.id, c.step, got, c.name)
		}
	}
}

func TestContractB4FinalizeAsFailedVerification(t *testing.T) {
	h := contractB4NewHarness(t, contractB4Reply{code: 4})
	if err := finalizeAsFailedVerification(h.run); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(h.run.sandbox.Root, "failed-verification.txt")
	if contractB4ReadFile(t, path) != "go build ./... ok\ngo test ./... FAIL\n2 packages failed\n" {
		t.Fatal("failed-verification.txt content differs")
	}
	contractB4EqualCalls(t, h, contractB4Argv("review", "finalize", "--evidence", path, "--failed=true", "--cwd", h.run.sandbox.Repo))
	h.run.sandbox.Root = filepath.Join(h.run.sandbox.Root, "missing", "dir")
	if err := finalizeAsFailedVerification(h.run); err == nil || len(h.calls()) != 1 {
		t.Fatalf("a scratch write failure = %v, calls %d", err, len(h.calls()))
	}
}

func TestContractB4RecoverEscalated(t *testing.T) {
	const head = `{"entries":[{"lineage_id":"E1","state":"escalated","revision":"ER"},{"lineage_id":"X","state":"approved"}]}`
	h := contractB4NewHarness(t, contractB4Reply{stdout: " " + head + "\n", code: 1})
	sandbox := h.run.sandbox
	if err := sandbox.initRepo(sandbox.Repo); err != nil {
		t.Fatal(err)
	}
	if err := recoverEscalated(h.run); err != nil {
		t.Fatal(err)
	}
	repo := sandbox.Repo
	recovery := contractB4Argv("review", "recover", "--predecessor-lineage", "E1", "--expected-predecessor-revision", "ER", "--successor-lineage", "review-after-escalation", "--disposition", "escalated", "--cwd", repo)
	contractB4EqualCalls(t, h, contractB4Argv("review", "status", "--cwd", repo), recovery, recovery,
		contractB4Argv("review", "finalize", "--cwd", repo), contractB4Argv("review", "validate", "--gate", "pre-commit", "--cwd", repo))
	if contractB4ReadFile(t, filepath.Join(repo, "docs", "escalated.md")) != "# escalated\n\nplain prose, no executable content.\nthe failure the verification named is fixed.\n" {
		t.Fatal("escalated.md content differs")
	}
	if status := contractB4MustGit(t, sandbox, repo, "status", "--porcelain"); status != "A  .gitignore\nA  docs/escalated.md" {
		t.Fatalf("recoverEscalated did not stage everything: %q", status)
	}

	h = contractB4NewHarness(t, contractB4Reply{stdout: "{", stderr: "nope"})
	contractB4WantErr(t, recoverEscalated(h.run), "parse review status: unexpected end of JSON input (stderr: nope)")
	h = contractB4NewHarness(t, contractB4Reply{stdout: `{"entries":[]}`})
	contractB4WantErr(t, recoverEscalated(h.run), "review status listed no authority to recover")
	h = contractB4NewHarness(t, contractB4Reply{stdout: `{"entries":[{"state":"approved"},{"state":"escalated"}]}`})
	contractB4WantErr(t, recoverEscalated(h.run), `expected an escalated lineage, got state "approved"`)
	// Outside a repository the git add fails after the first recovery.
	h = contractB4NewHarness(t, contractB4Reply{stdout: head})
	contractB4WantErrPrefix(t, recoverEscalated(h.run), "git add -A: exit status 128: ")
	if len(h.calls()) != 2 {
		t.Fatalf("calls after a git failure = %q", h.calls())
	}
}

func contractB4Gate(allowed bool, result string) contractB4Reply {
	raw, _ := json.Marshal(map[string]any{"result": result, "allowed": allowed})
	return contractB4Reply{stdout: "\n" + string(raw) + "\n"}
}

func TestContractB4RecoveryGuardRails(t *testing.T) {
	const approved = `{"entries":[{"lineage_id":"A1","state":"approved","revision":"AR"}]}`
	h := contractB4NewHarness(t, contractB4Reply{stdout: approved}, contractB4Gate(true, "allow"),
		contractB4Reply{code: 1}, contractB4Reply{code: 1}, contractB4Gate(true, "allow"))
	if err := recoveryWalkIntoGuardRails(h.run); err != nil {
		t.Fatal(err)
	}
	repo := h.run.sandbox.Repo
	recover := func(disposition string) []string {
		return contractB4Argv("review", "recover", "--predecessor-lineage", "A1", "--expected-predecessor-revision", "AR",
			"--successor-lineage", "review-unwanted-successor", "--disposition", disposition, "--cwd", repo)
	}
	// The two gate reads are uncounted read-backs, so only three invocations count.
	contractB4EqualCalls(t, h, contractB4Argv("review", "status", "--cwd", repo), recover("scope_changed"), recover("invalidated"))
	if h.starts(t) != 5 {
		t.Fatalf("process starts = %d, want 5 (two uncounted gate reads)", h.starts(t))
	}

	entries := `{"entries":[{"lineage_id":"A1","state":"reviewing"}]}`
	var head authorityHead
	_ = json.Unmarshal([]byte(entries), &head)
	h = contractB4NewHarness(t, contractB4Reply{stdout: entries})
	contractB4WantErr(t, recoveryWalkIntoGuardRails(h.run), fmt.Sprintf("expected exactly one approved lineage, got %+v", head.Entries))
	h = contractB4NewHarness(t, contractB4Reply{stdout: `{"entries":[]}`})
	contractB4WantErr(t, recoveryWalkIntoGuardRails(h.run), "expected exactly one approved lineage, got []")
	h = contractB4NewHarness(t, contractB4Reply{stdout: "x", stderr: "e"})
	contractB4WantErr(t, recoveryWalkIntoGuardRails(h.run), "parse review status: invalid character 'x' looking for beginning of value (stderr: e)")
	h = contractB4NewHarness(t, contractB4Reply{stdout: approved}, contractB4Gate(false, "allow"))
	contractB4WantErr(t, recoveryWalkIntoGuardRails(h.run), "fixture claims healthy approved authority but its post-apply gate does not allow")
	h = contractB4NewHarness(t, contractB4Reply{stdout: approved}, contractB4Gate(true, "allow"), contractB4Reply{}, contractB4Reply{}, contractB4Gate(true, "deny"))
	contractB4WantErr(t, recoveryWalkIntoGuardRails(h.run), "two refused operations left the approved authority no longer allowing")

	// recoveryPostApplyAllows: allowed and "allow" both, from a read-back of
	// `review validate --cwd <Repo> --gate post-apply`.
	for _, c := range []struct {
		reply contractB4Reply
		want  bool
	}{
		{contractB4Gate(true, "allow"), true},
		{contractB4Gate(false, "allow"), false},
		{contractB4Gate(true, "allowed"), false},
		{contractB4Reply{stdout: "not json"}, false},
	} {
		h = contractB4NewHarness(t, c.reply)
		if got := recoveryPostApplyAllows(h.run.sandbox); got != c.want {
			t.Errorf("recoveryPostApplyAllows(%q) = %v", c.reply.stdout, got)
		}
		if len(h.calls()) != 0 || h.starts(t) != 1 {
			t.Fatal("recoveryPostApplyAllows is one uncounted read-back")
		}
	}
	h = contractB4NewHarness(t, contractB4Gate(true, "allow"))
	if err := recoveryProveApprovalSurvived(h.run); err != nil {
		t.Fatal(err)
	}
	h = contractB4NewHarness(t, contractB4Gate(false, "deny"))
	contractB4WantErr(t, recoveryProveApprovalSurvived(h.run), "a refused invalidation left the approved authority no longer allowing")
}

func TestContractB4RecoveryReadBackArgv(t *testing.T) {
	// The stand-in echoes its arguments so the read-back argv is visible.
	root := t.TempDir()
	script := filepath.Join(root, "lsh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$0.args\"\necho '{\"result\":\"allow\",\"allowed\":true}'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	sandbox := &Sandbox{Binary: script, Root: root, Home: root, Repo: root, TracePath: filepath.Join(root, "trace"), Scratch: map[string]string{}}
	if !recoveryPostApplyAllows(sandbox) {
		t.Fatal("recoveryPostApplyAllows = false")
	}
	if got := contractB4ReadFile(t, script+".args"); got != "review\nvalidate\n--cwd\n"+root+"\n--gate\npost-apply\n" {
		t.Fatalf("read-back argv = %q", got)
	}
}

func TestContractB4RequireZeroPathBaseDiffStop(t *testing.T) {
	const stop = `{"projection":{"base_tree":"T","current_candidate_tree":"T","paths":[]},"next_transition":{"kind":"stop","reason_code":"empty_base_diff_bootstrap_required"}}`
	h := contractB4NewHarness(t, contractB4Reply{stdout: stop, code: 2})
	if err := baseRepo(h.run.sandbox); err != nil {
		t.Fatal(err)
	}
	repo := h.run.sandbox.Repo
	head := contractB4MustGit(t, h.run.sandbox, repo, "rev-parse", "HEAD")
	if err := requireZeroPathBaseDiffStop(h.run); err != nil {
		t.Fatal(err)
	}
	contractB4EqualCalls(t, h, contractB4Argv("review", "status", "--cwd", repo, "--contract", "lsh.review-integration/v2", "--next-transition", "--base-ref", head, "--committed-only"))

	for _, bad := range []string{
		`{"projection":{"base_tree":"T","current_candidate_tree":"U"},"next_transition":{"kind":"stop","reason_code":"empty_base_diff_bootstrap_required"}}`,
		`{"projection":{"paths":["a"]},"next_transition":{"kind":"stop","reason_code":"empty_base_diff_bootstrap_required"}}`,
		`{"next_transition":{"kind":"execute","reason_code":"empty_base_diff_bootstrap_required"}}`,
		`{"next_transition":{"kind":"stop","reason_code":"fresh_target_ready"}}`,
		`{"next_transition":{"kind":"stop","reason_code":"empty_base_diff_bootstrap_required","execute":{"operation":"review.start"}}}`,
		`{"next_transition":{"kind":"stop","reason_code":"empty_base_diff_bootstrap_required","execute":{"command":"lsh review start"}}}`,
		`{"next_transition":{"kind":"stop","reason_code":"empty_base_diff_bootstrap_required","collect":{"inputs":[{"name":"x"}]}}}`,
		`{"authority":{"lineage_id":"L"},"next_transition":{"kind":"stop","reason_code":"empty_base_diff_bootstrap_required"}}`,
	} {
		h = contractB4NewHarness(t, contractB4Reply{stdout: bad})
		if err := baseRepo(h.run.sandbox); err != nil {
			t.Fatal(err)
		}
		var status statusEnvelope
		_ = json.Unmarshal([]byte(bad), &status)
		contractB4WantErr(t, requireZeroPathBaseDiffStop(h.run), fmt.Sprintf("zero-path committed base-diff status = %#v", status))
	}
	h = contractB4NewHarness(t)
	contractB4WantErrPrefix(t, requireZeroPathBaseDiffStop(h.run), "git rev-parse HEAD: exit status 128: ")
	if h.starts(t) != 0 {
		t.Fatal("a failed base lookup still read status")
	}
}

func TestContractB4StopOversizedLensContextReview(t *testing.T) {
	const start = `{"next_transition":{"kind":"execute","execute":{"operation":"review.start","command":"lsh review start --contract lsh.review-integration/v2 --consent=relay --agent claude-code --consent=relay"}}}`
	const ready = `{"authority":{"lineage_id":""},"next_transition":{"kind":"execute","execute":{"operation":"review.start"}}}`
	h := contractB4NewHarness(t, contractB4Reply{stdout: start}, contractB4Reply{stderr: "lens_context_budget_exceeded", code: 1}, contractB4Reply{stdout: ready, code: 3})
	repo := h.run.sandbox.Repo
	if err := stopOversizedLensContextReview(h.run); err != nil {
		t.Fatal(err)
	}
	status := contractB4Argv("review", "status", "--cwd", repo, "--contract", "lsh.review-integration/v2", "--next-transition")
	contractB4EqualCalls(t, h, status,
		contractB4Argv("review", "start", "--contract", "lsh.review-integration/v2", "--consent=granted", "--agent", "claude-code", "--consent=granted"), status)
	if h.cwdOf(t, 2) != contractB4RealPath(t, repo) || !reflect.DeepEqual(h.modelRuns(), []bool{false, false, false}) {
		t.Fatal("the printed START runs in Repo as a non-model invocation")
	}
	// The budget name may come from stdout too.
	h = contractB4NewHarness(t, contractB4Reply{stdout: start}, contractB4Reply{stdout: "x lens_context_budget_exceeded", code: 1}, contractB4Reply{stdout: ready})
	if err := stopOversizedLensContextReview(h.run); err != nil {
		t.Fatal(err)
	}

	decode := func(raw string) statusEnvelope {
		var envelope statusEnvelope
		_ = json.Unmarshal([]byte(raw), &envelope)
		return envelope
	}
	collect := `{"next_transition":{"kind":"collect","execute":{"operation":"review.start"}}}`
	h = contractB4NewHarness(t, contractB4Reply{stdout: collect})
	contractB4WantErr(t, stopOversizedLensContextReview(h.run), fmt.Sprintf("oversized candidate START transition = %+v", decode(collect).NextTransition))
	other := `{"next_transition":{"kind":"execute","execute":{"operation":"review.finalize","command":"lsh review finalize"}}}`
	h = contractB4NewHarness(t, contractB4Reply{stdout: other})
	contractB4WantErr(t, stopOversizedLensContextReview(h.run), fmt.Sprintf("oversized candidate START transition = %+v", decode(other).NextTransition))
	noConsent := `{"next_transition":{"kind":"execute","execute":{"operation":"review.start","command":"lsh review start --consent relay"}}}`
	h = contractB4NewHarness(t, contractB4Reply{stdout: noConsent})
	contractB4WantErr(t, stopOversizedLensContextReview(h.run), `oversized candidate START did not request consent: "lsh review start --consent relay"`)
	unprinted := `{"next_transition":{"kind":"execute","execute":{"operation":"review.start","command":"git status"}}}`
	h = contractB4NewHarness(t, contractB4Reply{stdout: unprinted})
	contractB4WantErr(t, stopOversizedLensContextReview(h.run), `printed a command that starts with "git", not "lsh"`)
	h = contractB4NewHarness(t, contractB4Reply{stdout: start}, contractB4Reply{stdout: "\nstarted L1\n"})
	contractB4WantErr(t, stopOversizedLensContextReview(h.run), "oversized candidate START succeeded and left authority STATUS could only refuse: started L1")
	h = contractB4NewHarness(t, contractB4Reply{stdout: start}, contractB4Reply{stderr: "\nother refusal\n", code: 1})
	contractB4WantErr(t, stopOversizedLensContextReview(h.run), "oversized candidate START refused without naming its budget: other refusal")
	for _, after := range []string{
		`{"authority":{"lineage_id":"L"},"next_transition":{"kind":"execute","execute":{"operation":"review.start"}}}`,
		`{"next_transition":{"kind":"stop","execute":{"operation":"review.start"}}}`,
		`{"next_transition":{"kind":"execute","execute":{"operation":"review.status"}}}`,
	} {
		h = contractB4NewHarness(t, contractB4Reply{stdout: start}, contractB4Reply{stderr: "lens_context_budget_exceeded", code: 1}, contractB4Reply{stdout: after})
		envelope := decode(after)
		contractB4WantErr(t, stopOversizedLensContextReview(h.run), fmt.Sprintf("refused oversized candidate STATUS = authority=%+v transition=%+v", envelope.Authority, envelope.NextTransition))
	}
}

func (h *contractB4Harness) cwdOf(t *testing.T, n int) string {
	t.Helper()
	return strings.TrimSpace(h.binFile(t, "cwd-"+strconv.Itoa(n)))
}

// ---------------------------------------------------------------------------
// After checks
// ---------------------------------------------------------------------------

func TestContractB4AssertStderrContains(t *testing.T) {
	check := assertStderrContains("--base-ref")
	if err := check(nil, Observation{Stderr: "use --base-ref <ref>"}); err != nil {
		t.Fatal(err)
	}
	contractB4WantErr(t, check(nil, Observation{Stdout: "--base-ref", Stderr: "line1\nline2"}), "expected stderr to contain \"--base-ref\", got: line1\nline2")
	j72 := contractB4Journey(t, zeroDeltaJourneys(), "j72-direct-review-start-refuses-empty-candidate").Steps[1].After
	contractB4WantErr(t, j72(nil, Observation{ExitCode: 1, Stderr: "x"}), "expected stderr to contain \"--base-ref\", got: x")
}

func TestContractB4PrePRMultiSegmentDenial(t *testing.T) {
	const good = `{"result":"invalidated","allowed":false,"reason":"run lsh review start --base-ref origin/main","context":{"denial":{"stage":"discovery","code":"receipt_ambiguous"}}}`
	if err := requirePrePRMultiSegmentDenialNamesRunnableNextStep(nil, Observation{ExitCode: 1, Stdout: "\n" + good + "\n"}); err != nil {
		t.Fatal(err)
	}
	contractB4WantErr(t, requirePrePRMultiSegmentDenialNamesRunnableNextStep(nil, Observation{Stdout: "ok"}),
		"multi-segment pre-PR delivery unexpectedly allowed without composition:\nok")
	contractB4WantErr(t, requirePrePRMultiSegmentDenialNamesRunnableNextStep(nil, Observation{ExitCode: 1, Stdout: "?", Stderr: "\nwhy"}),
		"parse multi-segment pre-PR denial: invalid character '?' looking for beginning of value (stderr: why)")
	decode := func(raw string) waveGateResult {
		var gate waveGateResult
		_ = json.Unmarshal([]byte(raw), &gate)
		return gate
	}
	for _, raw := range []string{
		`{"result":"invalidated","allowed":true}`,
		`{"result":"deny"}`,
	} {
		contractB4WantErr(t, requirePrePRMultiSegmentDenialNamesRunnableNextStep(nil, Observation{ExitCode: 1, Stdout: raw}),
			fmt.Sprintf("multi-segment pre-PR delivery = %+v, want a denied (invalidated) result", decode(raw)))
	}
	for _, raw := range []string{`{"result":"invalidated"}`, `{"result":"invalidated","context":{"denial":{"code":"x"}}}`} {
		contractB4WantErr(t, requirePrePRMultiSegmentDenialNamesRunnableNextStep(nil, Observation{ExitCode: 1, Stdout: raw}),
			fmt.Sprintf("multi-segment pre-PR denial code = %+v, want receipt_ambiguous", decode(raw).Context.Denial))
	}
	contractB4WantErr(t, requirePrePRMultiSegmentDenialNamesRunnableNextStep(nil, Observation{ExitCode: 1, Stdout: `{"result":"invalidated","reason":"see lsh review status","context":{"denial":{"code":"receipt_ambiguous"}}}`}),
		`multi-segment pre-PR denial reason = "see lsh review status", want it to name the runnable next step (lsh review start)`)
}

func contractB4ModeJSON(operation, scope, effective, source, global, clone string) string {
	status := map[string]string{"effective": effective, "source": source, "global": global}
	if clone != "" {
		status["clone_local"] = clone
	}
	raw, _ := json.Marshal(map[string]any{"operation": operation, "scope": scope, "status": status})
	return "\n" + string(raw) + "\n"
}

func TestContractB4Issue3772ModeStatus(t *testing.T) {
	ok := []struct{ operation, scope, effective string }{
		{"enable", "global", "on"}, {"enable", "clone", "on"}, {"status", "both", "on"}, {"disable", "", "off"},
	}
	for _, c := range ok {
		if err := issue3772ModeStatus(c.operation, "global", c.effective)(nil, Observation{Stdout: contractB4ModeJSON(c.operation, c.scope, c.effective, "global", c.effective, "on")}); err != nil {
			t.Errorf("%+v: %v", c, err)
		}
	}
	check := issue3772ModeStatus("status", "global", "on")
	contractB4WantErr(t, check(nil, Observation{Stdout: contractB4ModeJSON("status", "global", "on", "global", "on", "")}),
		`review mode status = operation="status" scope="global" effective="on" source="global" global="on", want operation="status" source="global" global/effective="on"`)
	contractB4WantErr(t, check(nil, Observation{Stdout: contractB4ModeJSON("enable", "both", "off", "clone", "on", "")}),
		`review mode status = operation="enable" scope="both" effective="off" source="clone" global="on", want operation="status" source="global" global/effective="on"`)
	contractB4WantErr(t, check(nil, Observation{ExitCode: 2, Stdout: "\nout\n"}), "review mode status exited 2: out")
	contractB4WantErr(t, check(nil, Observation{ExitCode: 2, Stderr: "err", Stdout: "out"}), "review mode status exited 2: err")
	contractB4WantErr(t, check(nil, Observation{Stdout: "x"}), "parse review mode status JSON: invalid character 'x' looking for beginning of value")

	j119 := contractB4Journey(t, issue3772Journeys(), "j119-global-review-mode-status-reports-persisted-source")
	for index, want := range []string{"enable/on", "status/on", "disable/off", "status/off"} {
		parts := strings.Split(want, "/")
		scope := "global"
		if parts[0] == "status" {
			scope = "both"
		}
		after := j119.Steps[index+1].After
		if err := after(nil, Observation{Stdout: contractB4ModeJSON(parts[0], scope, parts[1], "global", parts[1], "")}); err != nil {
			t.Errorf("j119 step %d: %v", index+1, err)
		}
		if err := after(nil, Observation{Stdout: contractB4ModeJSON(parts[0], scope, parts[1], "default", parts[1], "")}); err == nil {
			t.Errorf("j119 step %d accepted a non-global source", index+1)
		}
	}
}

func TestContractB4StopHookChecks(t *testing.T) {
	steps := contractB4Journey(t, stopHookJourneys(), "j125-claude-code-stop-hook-reminds-once-per-candidate").Steps
	silent := map[int]string{1: "on SessionStart", 4: "on the repeat reminder", 5: "while stop_hook_active is true"}
	for index, label := range silent {
		after := steps[index].After
		if err := after(nil, Observation{Stdout: " \n"}); err != nil {
			t.Errorf("step %d: %v", index, err)
		}
		contractB4WantErr(t, after(nil, Observation{ExitCode: 2, Stderr: "boom\nmore"}), "stop-hook exited 2, want 0: boom\nmore")
		contractB4WantErr(t, after(nil, Observation{Stdout: "{}\n"}), "expected empty stdout "+label+", got: {}\n")
	}
	block := steps[3].After
	if err := block(nil, Observation{Stdout: `{"decision":"block","reason":"run lsh review start"}`}); err != nil {
		t.Fatal(err)
	}
	contractB4WantErr(t, block(nil, Observation{ExitCode: 1}), "stop-hook exited 1, want 0: ")
	contractB4WantErr(t, block(nil, Observation{Stdout: `{"decision": "block", "reason":"lsh review start"}`}),
		`stdout missing "\"decision\":\"block\"": {"decision": "block", "reason":"lsh review start"}`)
	contractB4WantErr(t, block(nil, Observation{Stdout: `{"decision":"block","reason":"lsh review status"}`}),
		`stdout missing "lsh review start": {"decision":"block","reason":"lsh review status"}`)
}

// ---------------------------------------------------------------------------
// TTY journeys
// ---------------------------------------------------------------------------

type contractB4Writer struct {
	bytes.Buffer
	closed bool
}

func (w *contractB4Writer) Close() error { w.closed = true; return nil }

func TestContractB4WelcomeTTYExchange(t *testing.T) {
	writer := &contractB4Writer{}
	reader := bufio.NewReader(strings.NewReader("\x1b[2Jq: quit ... Start installation|rest"))
	if err := welcomeTTYExchange(reader, writer); err != nil {
		t.Fatal(err)
	}
	if writer.String() != "q" || writer.closed {
		t.Fatalf("exchange wrote %q (closed %v), want q", writer.String(), writer.closed)
	}
	if rest, _ := io.ReadAll(reader); string(rest) != "|rest" {
		t.Fatalf("exchange read past the completing byte: rest %q", rest)
	}
	writer = &contractB4Writer{}
	contractB4WantErr(t, welcomeTTYExchange(bufio.NewReader(strings.NewReader("Start installation\r\n")), writer),
		`read Welcome TUI before its stable menu: EOF; output: "Start installation\r\n"`)
	if writer.Len() != 0 {
		t.Fatal("exchange typed before the menu was complete")
	}
	if err := issue3813NoTTYInput(nil, nil); err != nil {
		t.Fatal(err)
	}
}

func TestContractB4WelcomeTUIComposite(t *testing.T) {
	composite := contractB4Journey(t, issue3776Journeys(), "j120-welcome-tui-runs-under-a-real-tty").Steps[1].Composite
	h := contractB4NewHarness(t, contractB4Reply{stdout: "Start installation\nq: quit\n", readOne: true})
	if err := composite(h.run); err != nil {
		t.Fatal(err)
	}
	if got := h.binFile(t, "in-1"); got != "q" {
		t.Fatalf("the TUI received %q, want q", got)
	}
	if h.cwdOf(t, 1) != contractB4RealPath(t, h.run.sandbox.Repo) {
		t.Fatal("the TUI does not run in Repo")
	}
	records := h.run.accumulator.records
	if len(records) != 1 || len(records[0].Args) != 0 || records[0].ModelRun {
		t.Fatalf("the TUI run is one counted non-model invocation with no arguments: %+v", records)
	}
	h = contractB4NewHarness(t, contractB4Reply{stdout: "Start installation\nq: quit\n", readOne: true, code: 3})
	// B2's runTTY already reports the nonzero exit as its error, so the
	// composite's own exit-code message is not reached.
	contractB4WantErr(t, composite(h.run), "exit status 3")
}

func TestContractB4Issue3813(t *testing.T) {
	steps := contractB4Journey(t, issue3813Journeys(), "j122-global-review-mode-from-non-git-cwd").Steps
	h := contractB4NewHarness(t,
		contractB4Reply{stdout: contractB4ModeJSON("enable", "global", "on", "global", "on", "")},
		contractB4Reply{stdout: contractB4ModeJSON("status", "both", "on", "global", "on", "")},
		contractB4Reply{stdout: contractB4ModeJSON("disable", "global", "off", "global", "off", "")})
	h.run.sandbox.Root = filepath.Dir(h.run.sandbox.Root)
	for _, step := range steps[1:] {
		if err := step.Composite(h.run); err != nil {
			t.Fatalf("%s: %v", step.Name, err)
		}
	}
	contractB4EqualCalls(t, h, contractB4Argv("review", "mode", "enable", "--scope", "global", "--json"),
		contractB4Argv("review", "mode", "status", "--json"), contractB4Argv("review", "mode", "disable", "--scope", "global", "--json"))
	if h.cwdOf(t, 1) != contractB4RealPath(t, h.run.sandbox.Repo) || !reflect.DeepEqual(h.modelRuns(), []bool{false, false, false}) {
		t.Fatal("the PTY runs are counted non-model invocations in Repo")
	}
	h = contractB4NewHarness(t, contractB4Reply{stdout: "oops\n", code: 4})
	contractB4WantErr(t, steps[1].Composite(h.run), "exit status 4")

	check := issue3813ModeStatus("status", "global", "on")
	dir := t.TempDir()
	sandbox := &Sandbox{Repo: dir, Root: "/a/root", Home: "/a/root/home"}
	good := Observation{Stdout: contractB4ModeJSON("status", "anything", "on", "global", "on", "")}
	if err := check(sandbox, good); err != nil {
		t.Fatal(err)
	}
	contractB4WantErr(t, check(sandbox, Observation{Stdout: contractB4ModeJSON("status", "both", "on", "global", "on", "off")}),
		`review mode status outside Git = operation="status" effective="on" source="global" global="on" clone="off", want operation="status" source="global" global/effective="on" and unset clone`)
	contractB4WantErr(t, check(sandbox, Observation{ExitCode: 1, Stderr: "e"}), "review mode status outside Git exited 1: e")
	contractB4WantErr(t, check(sandbox, Observation{Stdout: "["}), "parse review mode status JSON: unexpected end of JSON input")
	contractB4WantErr(t, check(&Sandbox{Repo: dir, Root: "/a/root", Home: "/elsewhere"}, good), "journey HOME /elsewhere is outside sandbox root /a/root")
	// The HOME check is a string prefix test.
	if err := check(&Sandbox{Repo: dir, Root: "/a/root", Home: "/a/rootless"}, good); err != nil {
		t.Fatalf("prefix check = %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	contractB4WantErr(t, check(sandbox, good), "review mode status created Git metadata in non-Git cwd: <nil>")
}
