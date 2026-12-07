package reviewtransaction

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Characterization tests for unit T3 (docs/specs/go/reviewtransaction-t3.md):
// snapshot.go, snapshot_temp_base_unix.go, git_identity_memo.go,
// git_process_unix.go, bench_fixture.go.

func contractT3Err(err error) string {
	if err == nil {
		return "<nil>"
	}
	return err.Error()
}

func contractT3Same(t *testing.T, label, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s:\n got: %s\nwant: %s", label, got, want)
	}
}

// contractT3LP is the length-prefixed encoding: decimal length, NUL, bytes, NUL.
func contractT3LP(value string) string {
	return strconv.Itoa(len(value)) + "\x00" + value + "\x00"
}

func contractT3SHA(payload string) string {
	sum := sha256.Sum256([]byte(payload))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// contractT3Call records one invocation that reached gitCommandContext.
type contractT3Call struct {
	name    string
	args    []string
	command *exec.Cmd
}

// contractT3StubGit replaces the git binary with this test binary running
// TestContractT3GitHelper in the given mode. Serial tests only.
func contractT3StubGit(t *testing.T, mode string) *[]contractT3Call {
	t.Helper()
	calls := &[]contractT3Call{}
	original := gitCommandContext
	t.Cleanup(func() { gitCommandContext = original })
	gitCommandContext = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		command := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestContractT3GitHelper$", "--", mode)
		*calls = append(*calls, contractT3Call{name: name, args: append([]string(nil), args...), command: command})
		return command
	}
	return calls
}

func contractT3SetDuration(t *testing.T, target *time.Duration, value time.Duration) {
	t.Helper()
	previous := *target
	*target = value
	t.Cleanup(func() { *target = previous })
}

// TestContractT3GitHelper is the stand-in git process; it does nothing in an
// ordinary run because no mode follows "--".
func TestContractT3GitHelper(t *testing.T) {
	args := flag.Args()
	if len(args) == 0 {
		return
	}
	mode := args[0]
	switch {
	case strings.HasPrefix(mode, "echo:"):
		_, _ = os.Stdout.WriteString(strings.TrimPrefix(mode, "echo:"))
	case mode == "stdin":
		_, _ = io.Copy(os.Stdout, os.Stdin)
	case mode == "fail":
		_, _ = os.Stdout.WriteString("partial stdout")
		_, _ = os.Stderr.WriteString("  boom diagnostic  \n")
		os.Exit(3)
	case mode == "big":
		_, _ = os.Stdout.WriteString(strings.Repeat("x", defaultGitOutputLimit+10))
		_, _ = os.Stderr.WriteString("warning\n")
	case mode == "sleep":
		time.Sleep(10 * time.Second)
	case mode == "orphan":
		child := exec.Command(os.Args[0], "-test.run=^TestContractT3GitHelper$", "--", "orphan-child")
		child.Stdout = os.Stdout
		child.Env = os.Environ()
		if err := child.Start(); err != nil {
			os.Exit(9)
		}
		_, _ = os.Stdout.WriteString("leader\n")
	case mode == "orphan-child":
		time.Sleep(1500 * time.Millisecond)
		_ = os.WriteFile(os.Getenv("LSH_CONTRACT_T3_MARKER"), []byte("escaped"), 0o644)
	}
	os.Exit(0)
}

func TestContractT3Constants(t *testing.T) {
	for _, tc := range [][2]string{
		{string(TargetCurrentChanges), "current-changes"},
		{string(TargetBaseDiff), "base-diff"},
		{string(TargetBaseWorkspaceOverlay), "base-workspace-overlay"},
		{string(TargetExactRevision), "commit-range"},
		{string(TargetFixDiff), "fix-diff"},
		{string(ProjectionWorkspace), "workspace"},
		{string(ProjectionStaged), "staged"},
		{GeneratedPathInterpretationSummaryV1, "generated-summary/v1"},
		{ErrGitCommandTimeout.Error(), "git command timed out"},
		{ErrGitOutputLimit.Error(), "git output exceeded deterministic byte limit"},
		{ErrGitInventoryDiagnostics.Error(), "git inventory produced diagnostics"},
		{ErrBareRepositoryHasNoWorkingTree.Error(), "review needs a working tree"},
		{errUnbornStagedCandidateEmpty.Error(), "unborn repository has no staged changes; stage the review candidate with git add"},
		{intendedUntrackedInventoryCommand, "lsh review status --cwd <repo> --contract lsh.review-integration/v2 --agent <runtime> --next-transition"},
		{exactObjectPattern.String(), `^[0-9a-fA-F]{40}(?:[0-9a-fA-F]{24})?$`},
	} {
		contractT3Same(t, "constant", tc[0], tc[1])
	}
	if defaultGitOutputLimit != 8<<20 || defaultGitInventoryLimit != 64<<20 || defaultGitStderrLimit != 64<<10 {
		t.Errorf("limits = %d/%d/%d", defaultGitOutputLimit, defaultGitInventoryLimit, defaultGitStderrLimit)
	}
	if LocalGitCommandTimeout != 120*time.Second || RemoteGitCommandTimeout != 180*time.Second || gitCommandWaitDelay != time.Second {
		t.Errorf("timeouts = %s/%s/%s", LocalGitCommandTimeout, RemoteGitCommandTimeout, gitCommandWaitDelay)
	}
	if StagingCommandTimeoutFloor != 120*time.Second || StagingCommandTimeoutPerTrackedPath != 25*time.Millisecond || StagingCommandTimeoutCeiling != 10*time.Minute {
		t.Errorf("staging = %s/%s/%s", StagingCommandTimeoutFloor, StagingCommandTimeoutPerTrackedPath, StagingCommandTimeoutCeiling)
	}
	if reflect.ValueOf(gitCommandContext).Pointer() != reflect.ValueOf(exec.CommandContext).Pointer() {
		t.Error("gitCommandContext default is not exec.CommandContext")
	}
	if reflect.ValueOf(gitProcessTreeStarter).Pointer() != reflect.ValueOf(startGitProcessTree).Pointer() {
		t.Error("gitProcessTreeStarter default is not startGitProcessTree")
	}
	for _, value := range []string{strings.Repeat("a", 40), strings.Repeat("F", 64)} {
		if !exactObjectPattern.MatchString(value) {
			t.Errorf("exact object %q refused", value)
		}
	}
	for _, value := range []string{strings.Repeat("a", 39), strings.Repeat("a", 41), strings.Repeat("a", 63), strings.Repeat("g", 40), "HEAD"} {
		if exactObjectPattern.MatchString(value) {
			t.Errorf("exact object %q accepted", value)
		}
	}
}

func TestContractT3ErrorTypes(t *testing.T) {
	cause := errors.New("root cause")
	for _, tc := range []struct {
		err  error
		want string
	}{
		{&GitCommandTimeoutError{Timeout: 2 * time.Second}, "git command timed out within 2s local budget"},
		{&GitCommandTimeoutError{Args: []string{"ls-remote", "origin"}, Timeout: time.Minute, Remote: true}, "git command timed out within 1m0s remote budget: git ls-remote origin"},
		{&GitCommandTimeoutError{Args: []string{"status"}, Timeout: time.Second, Remote: true, Aggregate: true, Elapsed: 1234567 * time.Microsecond}, "git command timed out within 1s aggregate budget: git status ran 1.235s before cancellation"},
		{&GitCommandTimeoutError{Timeout: time.Second, Elapsed: 1500 * time.Microsecond}, "git command timed out within 1s local budget ran 2ms before cancellation"},
		{&GitCommandError{Args: []string{"rev-parse", "HEAD"}, ExitCode: 128}, "git rev-parse HEAD failed with exit code 128"},
		{&GitCommandError{Args: []string{"status"}, ExitCode: -1, Output: "fatal: x"}, "git status failed with exit code -1: fatal: x"},
		{&GitOutputLimitError{Args: []string{"diff", "--raw"}, Limit: 10, Actual: 99}, "git diff --raw output exceeds deterministic 10-byte limit"},
		{&GitOutputLimitError{Args: []string{"ls-files"}, Limit: 0, Entries: 3}, "git ls-files output exceeds deterministic 0-byte limit (3 NUL-terminated entries)"},
		{&GitProcessControlError{Args: []string{"status"}, Cause: cause}, "git status subprocess start or process-tree control failed: root cause"},
		{&GitInventoryDiagnosticsError{Diagnostics: "warning: x"}, "git inventory produced diagnostics: warning: x"},
		{&BareRepositoryError{Path: "/srv/r.git"}, "review needs a working tree: /srv/r.git is a bare repository, and a review candidate is a working-tree diff; run the same command again from a checkout, or point it at one with `--cwd <path-to-a-checkout>`"},
		{&UntrackedScopeRefusalError{Cause: cause}, "root cause"},
		{&LocalGraftActiveError{Cause: cause}, "root cause"},
	} {
		contractT3Same(t, fmt.Sprintf("%T", tc.err), tc.err.Error(), tc.want)
	}

	timeout := &GitCommandTimeoutError{Cause: context.Canceled}
	if got := timeout.Unwrap(); len(got) != 2 || got[0] != ErrGitCommandTimeout || got[1] != context.Canceled {
		t.Errorf("timeout unwrap = %v", got)
	}
	if got := (&GitCommandTimeoutError{}).Unwrap(); len(got) != 1 || got[0] != ErrGitCommandTimeout {
		t.Errorf("cause-less timeout unwrap = %v", got)
	}
	if (&GitCommandError{Cause: cause}).Unwrap() != cause || (&GitProcessControlError{Cause: cause}).Unwrap() != cause {
		t.Error("command/control unwrap lost the cause")
	}
	if (&GitOutputLimitError{}).Unwrap() != ErrGitOutputLimit || (&GitInventoryDiagnosticsError{}).Unwrap() != ErrGitInventoryDiagnostics {
		t.Error("limit/diagnostics unwrap")
	}
	if (&BareRepositoryError{}).Unwrap() != ErrBareRepositoryHasNoWorkingTree {
		t.Error("bare unwrap")
	}
	if (&UntrackedScopeRefusalError{Cause: cause}).Unwrap() != cause || (&LocalGraftActiveError{Cause: cause}).Unwrap() != cause {
		t.Error("refusal unwraps")
	}
}

func TestContractT3SnapshotJSON(t *testing.T) {
	zero, err := json.Marshal(Snapshot{})
	if err != nil {
		t.Fatal(err)
	}
	contractT3Same(t, "zero snapshot", string(zero), `{"kind":"","base_tree":"","candidate_tree":"","paths_digest":"","intended_untracked":null,"intended_untracked_proof":"","paths":null,"identity":""}`)
	full := Snapshot{
		Kind: TargetFixDiff, Projection: ProjectionStaged, UnbornHead: true, GeneratedPathInterpretation: GeneratedPathInterpretationSummaryV1,
		BaseTree: "b", CandidateTree: "c", PathsDigest: "d", IntendedUntracked: []string{}, IntendedUntrackedProof: "p",
		LedgerIDs: []string{"L"}, Paths: []string{"a.txt"}, Identity: "i",
	}
	encoded, err := json.Marshal(full)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"kind":"fix-diff","projection":"staged","unborn_head":true,"generated_path_interpretation":"generated-summary/v1","base_tree":"b","candidate_tree":"c","paths_digest":"d","intended_untracked":[],"intended_untracked_proof":"p","ledger_ids":["L"],"paths":["a.txt"],"identity":"i"}`
	contractT3Same(t, "full snapshot", string(encoded), want)
	var round Snapshot
	if err := json.Unmarshal(encoded, &round); err != nil || !reflect.DeepEqual(round, full) {
		t.Errorf("round trip = %#v, %v", round, err)
	}

	target, _ := json.Marshal(Target{Kind: TargetCurrentChanges})
	contractT3Same(t, "zero target", string(target), `{"kind":"current-changes","intended_untracked":null}`)
	target, _ = json.Marshal(Target{Kind: TargetFixDiff, Projection: ProjectionStaged, BaseRef: "HEAD", Revision: "r", IntendedUntracked: []string{}, LedgerIDs: []string{"x"}})
	contractT3Same(t, "full target", string(target), `{"kind":"fix-diff","projection":"staged","base_ref":"HEAD","revision":"r","intended_untracked":[],"ledger_ids":["x"]}`)

	for _, tc := range []struct{ payload, want string }{
		{`{"kind":"base-diff","extra":1}`, `json: unknown field "extra"`},
		{`{"generated_path_interpretation":"generated-summary/v2"}`, `unsupported generated path interpretation "generated-summary/v2"`},
		// encoding/json rejects trailing data before the method runs.
		{`{"kind":"base-diff"} {"kind":"base-diff"}`, "invalid character '{' after top-level value"},
	} {
		sentinel := Snapshot{Identity: "untouched"}
		err := json.Unmarshal([]byte(tc.payload), &sentinel)
		contractT3Same(t, "unmarshal "+tc.payload, contractT3Err(err), tc.want)
		if sentinel.Identity != "untouched" {
			t.Errorf("refused payload %s modified the target", tc.payload)
		}
	}
	// Called directly, the method itself refuses trailing values.
	for _, tc := range []struct{ payload, want string }{
		{`{"kind":"base-diff"} {"kind":"base-diff"}`, "multiple JSON values in snapshot"},
		{`{"kind":"base-diff"} x`, "invalid character 'x' looking for beginning of value"},
		{`{"kind":"base-diff"}` + "\n\t ", "<nil>"},
	} {
		var direct Snapshot
		contractT3Same(t, "direct "+tc.payload, contractT3Err(direct.UnmarshalJSON([]byte(tc.payload))), tc.want)
	}
	var legacy Snapshot
	if err := json.Unmarshal([]byte(`{"kind":"base-diff","generated_path_interpretation":""}`), &legacy); err != nil || legacy.Kind != TargetBaseDiff {
		t.Errorf("legacy interpretation = %#v, %v", legacy, err)
	}
}

func TestContractT3Digests(t *testing.T) {
	var buffer bytes.Buffer
	writeLengthPrefixed(&buffer, []byte("abc"))
	writeLengthPrefixed(&buffer, nil)
	contractT3Same(t, "length prefix", buffer.String(), "3\x00abc\x00"+"0\x00\x00")

	contractT3Same(t, "hashCanonical", hashCanonical("lsh.intended-untracked/v1"), contractT3SHA("lsh.intended-untracked/v1\x00"))
	contractT3Same(t, "empty paths digest", digestPaths(nil), contractT3SHA("lsh.paths/v1\x00"))
	contractT3Same(t, "paths digest", digestPaths([]string{"a", "bc"}), contractT3SHA("lsh.paths/v1\x00"+contractT3LP("a")+contractT3LP("bc")))
	contractT3Same(t, "inventory digest", intendedUntrackedInventoryDigest([]string{"x"}), contractT3SHA(contractT3LP("lsh.intended-untracked-inventory/v1")+contractT3LP("x")))
	contractT3Same(t, "empty inventory digest", intendedUntrackedInventoryDigest(nil), contractT3SHA(contractT3LP("lsh.intended-untracked-inventory/v1")))

	base, candidate, digest := strings.Repeat("a", 40), strings.Repeat("b", 40), contractT3SHA("d")
	v3 := contractT3SHA("lsh.review-snapshot/v3\x00" + contractT3LP("current-changes") + contractT3LP(base) + contractT3LP(candidate) + contractT3LP(digest))
	contractT3Same(t, "v3 identity", snapshotIdentityForProjection(TargetCurrentChanges, "", base, candidate, digest, "ignored", []string{"ignored"}, nil), v3)
	contractT3Same(t, "snapshotIdentity", snapshotIdentity(TargetCurrentChanges, base, candidate, digest, "other", nil, nil), v3)
	contractT3Same(t, "IdentityForComponents", IdentityForComponents(TargetCurrentChanges, "", base, candidate, digest), v3)
	// A workspace spelling is not canonical; identity hashes it like v3 without the projection.
	contractT3Same(t, "workspace spelling", snapshotIdentityForProjection(TargetCurrentChanges, ProjectionWorkspace, base, candidate, digest, "", nil, nil), v3)
	contractT3Same(t, "v4 identity", snapshotIdentityForProjection(TargetFixDiff, ProjectionStaged, base, candidate, digest, "", nil, []string{"L1", "L2"}),
		contractT3SHA("lsh.review-snapshot/v4\x00"+contractT3LP("fix-diff")+contractT3LP("staged")+contractT3LP(base)+contractT3LP(candidate)+contractT3LP(digest)+contractT3LP("L1")+contractT3LP("L2")))
	contractT3Same(t, "overlay identity", snapshotIdentityForProjection(TargetBaseWorkspaceOverlay, "", base, candidate, digest, "", nil, nil),
		contractT3SHA("lsh.review-snapshot/base-workspace-overlay/v2\x00"+contractT3LP("base-workspace-overlay")+contractT3LP(base)+contractT3LP(candidate)+contractT3LP(digest)))
	contractT3Same(t, "staged overlay identity", snapshotIdentityForProjection(TargetBaseWorkspaceOverlay, ProjectionStaged, base, candidate, digest, "", nil, nil),
		contractT3SHA("lsh.review-snapshot/base-workspace-overlay/v2\x00"+contractT3LP("base-workspace-overlay")+contractT3LP("staged")+contractT3LP(base)+contractT3LP(candidate)+contractT3LP(digest)))
	// Frozen literal for a fixed input.
	contractT3Same(t, "frozen v3", v3, "sha256:"+contractT3FrozenV3)
}

const contractT3FrozenV3 = "e4e5ea113b6ff8ee4207a54180322d92e157742aa47d79d8b41d20817a4e088e"

func TestContractT3CanonicalHelpers(t *testing.T) {
	paths, err := canonicalPaths(nil)
	if err != nil || paths == nil || len(paths) != 0 {
		t.Errorf("canonicalPaths(nil) = %#v, %v", paths, err)
	}
	paths, err = canonicalPaths([]string{"b", "a/c"})
	if err != nil || !reflect.DeepEqual(paths, []string{"a/c", "b"}) {
		t.Errorf("canonicalPaths sort = %v, %v", paths, err)
	}
	_, err = canonicalPaths([]string{"z", "z"})
	contractT3Same(t, "duplicate path", contractT3Err(err), `duplicate intended-untracked path "z"`)
	_, err = canonicalPaths([]string{"./a"})
	contractT3Same(t, "non-canonical path", contractT3Err(err), `logical path is not canonical: "./a"`)

	values, err := canonicalStrings([]string{" b ", "a"}, "ledger id")
	if err != nil || !reflect.DeepEqual(values, []string{"a", "b"}) {
		t.Errorf("canonicalStrings = %v, %v", values, err)
	}
	values, err = canonicalStrings(nil, "x")
	if err != nil || values == nil || len(values) != 0 {
		t.Errorf("canonicalStrings(nil) = %#v, %v", values, err)
	}
	_, err = canonicalStrings([]string{"  "}, "ledger id")
	contractT3Same(t, "blank string", contractT3Err(err), "ledger id must be non-empty")
	_, err = canonicalStrings([]string{"a\x00"}, "ledger id")
	contractT3Same(t, "NUL string", contractT3Err(err), "ledger id must be non-empty")
	_, err = canonicalStrings([]string{"a", " a"}, "ledger id")
	contractT3Same(t, "duplicate string", contractT3Err(err), `duplicate ledger id "a"`)

	for _, tc := range []struct {
		in   Projection
		want Projection
		err  string
	}{{"", "", "<nil>"}, {ProjectionWorkspace, "", "<nil>"}, {ProjectionStaged, ProjectionStaged, "<nil>"}, {"Staged", "", `unsupported projection "Staged"`}} {
		got, err := canonicalProjection(tc.in)
		if got != tc.want || contractT3Err(err) != tc.err {
			t.Errorf("canonicalProjection(%q) = %q, %v", tc.in, got, err)
		}
	}
	if got := CanonicalTarget(Target{Kind: TargetBaseDiff, Projection: ProjectionStaged}); got.Projection != ProjectionWorkspace {
		t.Errorf("canonical staged base diff = %q", got.Projection)
	}
	if got := CanonicalTarget(Target{Kind: TargetCurrentChanges, Projection: ProjectionStaged}); got.Projection != ProjectionStaged {
		t.Errorf("canonical staged current changes = %q", got.Projection)
	}

	contractT3Same(t, "subset ok", contractT3Err(pathsAreSubset([]string{"a"}, []string{"a", "b"})), "<nil>")
	contractT3Same(t, "subset outside", contractT3Err(pathsAreSubset([]string{"c"}, []string{"a"})), `correction path "c" is outside immutable genesis scope`)
	contractT3Same(t, "subset unsorted", contractT3Err(pathsAreSubset([]string{"b", "a"}, []string{"a", "b"})), "snapshot paths must be canonical")
	contractT3Same(t, "subset genesis", contractT3Err(pathsAreSubset(nil, []string{"b", "a"})), "genesis snapshot paths must be canonical")

	contractT3Same(t, "literal pathspec", literalPathspec("a b*"), ":(literal)a b*")
	if got := literalPathspecs(nil); got == nil || len(got) != 0 {
		t.Errorf("literalPathspecs(nil) = %#v", got)
	}
	contractT3Same(t, "nul pathspecs", string(nulJoinedPathspecs([]string{"a", "b"})), ":(literal)a\x00:(literal)b")
	if got := nulJoinedPathspecs(nil); len(got) != 0 {
		t.Errorf("empty nul pathspecs = %q", got)
	}
	if got := nulSeparatedPathSet([]byte("a\x00\x00b\x00a")); !reflect.DeepEqual(got, map[string]struct{}{"a": {}, "b": {}}) {
		t.Errorf("nulSeparatedPathSet = %v", got)
	}

	entries, err := parseTreeEntries([]byte("100644 blob abc\tdir/a b\x00040000 tree def\tdir\x00"))
	if err != nil || string(entries["dir/a b"]) != "100644 blob abc\tdir/a b\x00" || string(entries["dir"]) != "040000 tree def\tdir\x00" || len(entries) != 2 {
		t.Errorf("parseTreeEntries = %q, %v", entries, err)
	}
	if entries, err := parseTreeEntries(nil); err != nil || entries == nil || len(entries) != 0 {
		t.Errorf("parseTreeEntries(nil) = %v, %v", entries, err)
	}
	_, err = parseTreeEntries([]byte("100644 blob abc\tx"))
	contractT3Same(t, "unterminated", contractT3Err(err), "unexpected unterminated tree entry")
	_, err = parseTreeEntries([]byte("no tab\x00"))
	contractT3Same(t, "no tab", contractT3Err(err), `unexpected tree entry "no tab"`)

	for _, tc := range []struct {
		mode string
		ok   bool
	}{{"100644", true}, {"000000", true}, {"777777", true}, {"10064", false}, {"1006440", false}, {"100648", false}} {
		if validRawGitMode(tc.mode) != tc.ok {
			t.Errorf("validRawGitMode(%q) != %v", tc.mode, tc.ok)
		}
	}
	for _, tc := range []struct {
		path string
		want bool
	}{{"testdata/golden/a.golden", true}, {"pkg/testdata/golden/x/y.golden", true}, {"./testdata/golden/a.golden", true}, {"testdata/golden/a.txt", false}, {"xtestdata/golden/a.golden", false}, {"testdata/goldens/a.golden", false}} {
		if isGeneratedGoldenPath(tc.path) != tc.want {
			t.Errorf("isGeneratedGoldenPath(%q) != %v", tc.path, tc.want)
		}
	}
	for _, tc := range []struct {
		output string
		want   bool
	}{{"Binary files a/x and b/x differ\n", true}, {"Binary files a/x and b/x differ\r\n", true}, {"+Binary files a and b differ\n", false}, {"Binary files differ later\n", false}, {"", false}} {
		if diffReportsBinaryContent([]byte(tc.output)) != tc.want {
			t.Errorf("diffReportsBinaryContent(%q) != %v", tc.output, tc.want)
		}
	}
}

func TestContractT3RawDiffModes(t *testing.T) {
	oldObject, newObject := strings.Repeat("1", 40), strings.Repeat("2", 40)
	payload := ":100644 100755 " + oldObject + " " + oldObject + " M\x00a.sh\x00:000000 100644 " + strings.Repeat("0", 40) + " " + newObject + " A\x00b\x00"
	modes, err := parseRawDiffModes([]byte(payload))
	if err != nil {
		t.Fatal(err)
	}
	if got := modes["a.sh"]; got.status != "M" || got.oldMode != "100644" || got.newMode != "100755" || got.oldObject != oldObject || got.newObject != oldObject {
		t.Errorf("a.sh = %#v", got)
	}
	if got := modes["b"]; got.status != "A" || got.oldMode != "000000" || got.newObject != newObject || len(modes) != 2 {
		t.Errorf("b = %#v (%d)", got, len(modes))
	}
	for _, tc := range []struct{ payload, want string }{
		{":100644 100644 a b M", `unexpected immutable raw diff record ":100644 100644 a b M"`},
		{":100644 100644 a b M\x00\x00", `unexpected immutable raw diff record ":100644 100644 a b M"`},
		{"100644x 100644 a b M\x00p\x00", `unexpected immutable raw diff record "100644x 100644 a b M"`},
		{":100644 100644 a b R100\x00p\x00", `unexpected immutable raw diff status "R100"`},
		{":100644 100644 a b X\x00p\x00", `unexpected immutable raw diff status "X"`},
		{":100648 100644 a b M\x00p\x00", `unexpected immutable raw diff modes "100648" and "100644"`},
		{":100644 100644 a b M\x00p\x00:100644 100644 a b M\x00p\x00", `duplicate immutable raw diff path "p"`},
		{":100644 100644 a b M\x00/abs\x00", `invalid logical path "/abs"`},
	} {
		_, err := parseRawDiffModes([]byte(tc.payload))
		contractT3Same(t, "raw "+strconv.Quote(tc.payload), contractT3Err(err), tc.want)
	}
}

func TestContractT3SanitizedEnvironment(t *testing.T) {
	environment := []string{
		"HOME=/h", "PATH=/bin", "GIT_DIR=/d", "git_work_tree=/w", "GIT_TRACE=1", "GIT_TRACE2_EVENT=/t", "git_trace_setup=1",
		"LC_ALL=fr_FR", "LANG=C.UTF-8", "GIT_CONFIG_GLOBAL=/g", "GIT_INDEX_FILE=/i", "NOEQUALS", "TMPDIR=/tmp", "Path=/x",
		"GIT_NO_REPLACE_OBJECTS=1", "GIT_SHALLOW_FILE=/s", "GIT_ASKPASS=/a", "SYSTEMROOT=C:\\", "TEMP=/t2",
	}
	got := sanitizedGitEnvironmentForRun(environment, []string{"GIT_INDEX_FILE=/tmp/i", "LC_ALL=en"}, false)
	want := []string{"HOME=/h", "PATH=/bin", "LANG=C.UTF-8", "GIT_CONFIG_GLOBAL=/g", "NOEQUALS", "TMPDIR=/tmp", "Path=/x", "GIT_ASKPASS=/a", "SYSTEMROOT=C:\\", "TEMP=/t2", "LC_ALL=C", "GIT_INDEX_FILE=/tmp/i", "LC_ALL=en"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ordinary environment:\n got %q\nwant %q", got, want)
	}
	got = sanitizedGitEnvironmentForRun(environment, []string{"X=1"}, true)
	want = []string{"PATH=/bin", "TMPDIR=/tmp", "Path=/x", "SYSTEMROOT=C:\\", "TEMP=/t2", "LC_ALL=C", "X=1"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("isolated environment:\n got %q\nwant %q", got, want)
	}
	if got := sanitizedGitEnvironmentForRun(nil, nil, false); !reflect.DeepEqual(got, []string{"LC_ALL=C"}) {
		t.Errorf("empty environment = %q", got)
	}
	for _, name := range []string{"GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_CEILING_DIRECTORIES", "GIT_COMMON_DIR", "GIT_DIR", "GIT_DISCOVERY_ACROSS_FILESYSTEM", "GIT_GRAFT_FILE", "GIT_IMPLICIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_INTERNAL_SUPER_PREFIX", "GIT_ICASE_PATHSPECS", "GIT_NAMESPACE", "GIT_LITERAL_PATHSPECS", "GIT_GLOB_PATHSPECS", "GIT_NOGLOB_PATHSPECS", "GIT_NO_REPLACE_OBJECTS", "GIT_OBJECT_DIRECTORY", "GIT_PREFIX", "GIT_QUARANTINE_PATH", "GIT_REPLACE_REF_BASE", "GIT_SHALLOW_FILE", "GIT_WORK_TREE", "GIT_TRACE_ANYTHING", "LC_ALL"} {
		if got := sanitizedGitEnvironmentForRun([]string{name + "=v"}, nil, false); len(got) != 1 {
			t.Errorf("%s survived: %q", name, got)
		}
	}
	for _, name := range []string{"GIT_CONFIG_COUNT", "GIT_SSH_COMMAND", "GIT_TERMINAL_PROMPT", "GIT_EDITOR", "LC_CTYPE", "XDG_CONFIG_HOME"} {
		if got := sanitizedGitEnvironmentForRun([]string{name + "=v"}, nil, false); len(got) != 2 {
			t.Errorf("%s was removed: %q", name, got)
		}
	}
}

func TestContractT3BoundedOutput(t *testing.T) {
	output := &boundedGitOutput{offset: 3, limit: 4}
	for _, chunk := range []string{"ab", "cd\x00efgh", "ij\x00"} {
		if n, err := output.Write([]byte(chunk)); n != len(chunk) || err != nil {
			t.Fatalf("Write(%q) = %d, %v", chunk, n, err)
		}
	}
	if string(output.Bytes()) != "d\x00ef" || output.total != 12 || output.entries != 2 || !output.exceeded {
		t.Errorf("bounded = %q total=%d entries=%d exceeded=%v", output.Bytes(), output.total, output.entries, output.exceeded)
	}
	exact := &boundedGitOutput{limit: 3}
	_, _ = exact.Write([]byte("abc"))
	if exact.exceeded || string(exact.Bytes()) != "abc" {
		t.Errorf("exact limit = %q exceeded=%v", exact.Bytes(), exact.exceeded)
	}
	_, _ = exact.Write(nil)
	if exact.exceeded {
		t.Error("empty write marked overflow")
	}
	_, _ = exact.Write([]byte("d"))
	if !exact.exceeded || exact.total != 4 || string(exact.Bytes()) != "abc" {
		t.Errorf("past limit = %q total=%d exceeded=%v", exact.Bytes(), exact.total, exact.exceeded)
	}
	skipped := &boundedGitOutput{offset: 10, limit: 1}
	_, _ = skipped.Write([]byte("0123456789"))
	if skipped.exceeded || len(skipped.Bytes()) != 0 || skipped.Bytes() != nil {
		t.Errorf("offset-only = %q exceeded=%v", skipped.Bytes(), skipped.exceeded)
	}

	stdout := &boundedGitOutput{limit: 5, total: 9, entries: 2, exceeded: true}
	stderr := &boundedGitOutput{limit: 7, total: 8, entries: 4, exceeded: true}
	if err := gitOutputOverflow([]string{"x"}, 5, stdout, stderr, false); err != nil {
		t.Errorf("overflow without rejection = %v", err)
	}
	if err := gitOutputOverflow([]string{"x"}, 5, &boundedGitOutput{}, &boundedGitOutput{}, true); err != nil {
		t.Errorf("no overflow = %v", err)
	}
	err := gitOutputOverflow([]string{"ls-files", "-z"}, 5, stdout, stderr, true)
	contractT3Same(t, "joined overflow", contractT3Err(err), "git ls-files -z output exceeds deterministic 5-byte limit (2 NUL-terminated entries)\ngit ls-files -z output exceeds deterministic 7-byte limit")
	joined, ok := err.(interface{ Unwrap() []error })
	if !ok || len(joined.Unwrap()) != 2 {
		t.Fatalf("joined overflow type %T", err)
	}
	first, second := joined.Unwrap()[0].(*GitOutputLimitError), joined.Unwrap()[1].(*GitOutputLimitError)
	if first.Actual != 9 || first.Entries != 2 || second.Limit != 7 || second.Actual != 8 || second.Entries != 0 {
		t.Errorf("overflow details = %#v %#v", first, second)
	}
	contractT3Same(t, "join nil overflow", contractT3Err(joinGitOutputOverflow(errors.New("e"), nil)), "e")
	contractT3Same(t, "join overflow", contractT3Err(joinGitOutputOverflow(errors.New("e"), errors.New("o"))), "e\no")
}

func TestContractT3RunGitInvocationShape(t *testing.T) {
	calls := contractT3StubGit(t, "stdin")
	repo := t.TempDir()
	t.Setenv("GIT_DIR", "/should/not/pass")
	t.Setenv("CONTRACT_T3_KEEP", "kept")

	output, err := runGit(context.Background(), repo, []string{"GIT_INDEX_FILE=/tmp/i"}, []byte("payload"), "write-tree")
	if err != nil || string(output) != "payload" {
		t.Fatalf("runGit = %q, %v", output, err)
	}
	call := (*calls)[0]
	if call.name != "git" || !reflect.DeepEqual(call.args, []string{"--no-replace-objects", "-C", repo, "write-tree"}) {
		t.Errorf("argv = %s %q", call.name, call.args)
	}
	command := call.command
	if command.Dir != "" || command.Cancel != nil || command.WaitDelay != gitCommandWaitDelay {
		t.Errorf("command dir=%q cancel=%v waitDelay=%s", command.Dir, command.Cancel != nil, command.WaitDelay)
	}
	if command.SysProcAttr == nil || !command.SysProcAttr.Setpgid {
		t.Errorf("process group not requested: %#v", command.SysProcAttr)
	}
	if !reflect.DeepEqual(command.Env, sanitizedGitEnvironmentForRun(os.Environ(), []string{"GIT_INDEX_FILE=/tmp/i"}, false)) {
		t.Errorf("env = %q", command.Env)
	}
	if strings.Contains(strings.Join(command.Env, "\n"), "/should/not/pass") || !strings.Contains(strings.Join(command.Env, "\n"), "CONTRACT_T3_KEEP=kept") {
		t.Errorf("ordinary env filtering = %q", command.Env)
	}

	// nil stdin gives the child no input; an empty non-nil stdin is an empty reader.
	output, err = runGit(context.Background(), repo, nil, nil, "mktree")
	if err != nil || len(output) != 0 || (*calls)[1].command.Stdin != nil {
		t.Errorf("nil stdin = %q, %v, %v", output, err, (*calls)[1].command.Stdin)
	}
	_, _ = runGit(context.Background(), repo, nil, []byte{}, "mktree")
	if (*calls)[2].command.Stdin == nil {
		t.Error("empty stdin was dropped")
	}

	// Isolated runners keep only process essentials.
	if _, err := runGitIsolated(context.Background(), repo, []string{"X=1"}, nil, "status"); err != nil {
		t.Fatal(err)
	}
	if got, want := (*calls)[3].command.Env, sanitizedGitEnvironmentForRun(os.Environ(), []string{"X=1"}, true); !reflect.DeepEqual(got, want) || strings.Contains(strings.Join(got, "\n"), "CONTRACT_T3_KEEP") {
		t.Errorf("isolated env = %q", got)
	}
	if _, err := runGitLimited(context.Background(), repo, nil, nil, 10, "status"); err != nil {
		t.Fatal(err)
	}
	if got := (*calls)[4].command.Env; strings.Contains(strings.Join(got, "\n"), "CONTRACT_T3_KEEP") {
		t.Errorf("runGitLimited is not isolated: %q", got)
	}
	if _, err := runGitInventoryWithEnv(context.Background(), repo, []string{"Y=2"}, "ls-files"); err != nil {
		t.Fatal(err)
	}
	if got := (*calls)[5].command; !strings.Contains(strings.Join(got.Env, "\n"), "CONTRACT_T3_KEEP") || got.Env[len(got.Env)-1] != "Y=2" || got.Stdin != nil {
		t.Errorf("inventory env = %q", got.Env)
	}
}

func TestContractT3RunGitLimitsAndFailures(t *testing.T) {
	calls := contractT3StubGit(t, "echo:123456")
	for _, limit := range []int{0, -4} {
		output, err := runGitLimited(context.Background(), t.TempDir(), nil, nil, limit, "show", "x")
		var limitErr *GitOutputLimitError
		if output != nil || !errors.As(err, &limitErr) || limitErr.Limit != limit || limitErr.Actual != 0 || len(*calls) != 0 {
			t.Errorf("limit %d = %q, %#v, calls %d", limit, output, err, len(*calls))
		}
	}
	output, err := runGitLimited(context.Background(), t.TempDir(), nil, nil, 5, "show", "x")
	contractT3Same(t, "limited overflow", contractT3Err(err), "git show x output exceeds deterministic 5-byte limit")
	var limitErr *GitOutputLimitError
	if output != nil || !errors.As(err, &limitErr) || limitErr.Actual != 6 {
		t.Errorf("limited overflow = %q, %#v", output, limitErr)
	}
	output, err = runGitLimited(context.Background(), t.TempDir(), nil, nil, 6, "show", "x")
	if err != nil || string(output) != "123456" {
		t.Errorf("exact limit = %q, %v", output, err)
	}

	contractT3StubGit(t, "fail")
	_, err = runGit(context.Background(), t.TempDir(), nil, nil, "rev-parse", "--verify", "HEAD")
	contractT3Same(t, "failure text", contractT3Err(err), "git rev-parse --verify HEAD failed with exit code 3: boom diagnostic")
	var commandErr *GitCommandError
	var exitErr *exec.ExitError
	if !errors.As(err, &commandErr) || commandErr.Remote || commandErr.ExitCode != 3 || !errors.As(err, &exitErr) {
		t.Errorf("failure = %#v", err)
	}
	err = runGitDiscardOutput(context.Background(), t.TempDir(), nil, nil, 0, "add", "-u", "--", ".")
	if !errors.As(err, &commandErr) || commandErr.Output != "boom diagnostic" {
		t.Errorf("discard failure = %v", err)
	}
	_, err = runGit(context.Background(), t.TempDir(), nil, nil, "ls-remote", "origin")
	if !errors.As(err, &commandErr) || !commandErr.Remote {
		t.Errorf("remote failure = %#v", err)
	}

	contractT3StubGit(t, "big")
	if err := runGitDiscardOutput(context.Background(), t.TempDir(), nil, nil, 0, "add", "-u", "--", "."); err != nil {
		t.Errorf("discard rejected overflow: %v", err)
	}
	_, err = runGitInventory(context.Background(), t.TempDir(), "ls-files")
	var diagnostics *GitInventoryDiagnosticsError
	if !errors.As(err, &diagnostics) || diagnostics.Diagnostics != "warning" {
		t.Errorf("inventory stderr = %v", err)
	}
	_, err = runGit(context.Background(), t.TempDir(), nil, nil, "cat-file", "-p", "x")
	if !errors.Is(err, ErrGitOutputLimit) || errors.As(err, &commandErr) {
		t.Errorf("success overflow = %v", err)
	}
}

func TestContractT3RunGitTimeouts(t *testing.T) {
	contractT3StubGit(t, "sleep")
	contractT3SetDuration(t, &LocalGitCommandTimeout, 5*time.Second)
	contractT3SetDuration(t, &RemoteGitCommandTimeout, 7*time.Second)
	contractT3SetDuration(t, &gitCommandWaitDelay, 50*time.Millisecond)

	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(100 * time.Millisecond); cancel() }()
	started := time.Now()
	_, err := runGit(ctx, t.TempDir(), nil, nil, "status")
	if time.Since(started) > 3*time.Second {
		t.Fatalf("cancelled git took %s", time.Since(started))
	}
	var timeout *GitCommandTimeoutError
	if !errors.As(err, &timeout) || !timeout.Aggregate || timeout.Timeout != 5*time.Second || timeout.Elapsed <= 0 || !errors.Is(err, context.Canceled) || !errors.Is(err, ErrGitCommandTimeout) {
		t.Fatalf("cancelled = %#v", err)
	}
	if message := err.Error(); !strings.HasPrefix(message, "git command timed out within 5s aggregate budget: git status ran ") || !strings.HasSuffix(message, " before cancellation") {
		t.Errorf("cancel message = %q", message)
	}

	err = runGitDiscardOutput(context.Background(), t.TempDir(), nil, nil, 80*time.Millisecond, "ls-remote", "origin")
	if !errors.As(err, &timeout) || timeout.Timeout != 80*time.Millisecond || !timeout.Remote || timeout.Aggregate || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("override timeout = %#v", err)
	}
	if !strings.HasPrefix(err.Error(), "git command timed out within 80ms remote budget: git ls-remote origin ran ") {
		t.Errorf("override message = %q", err.Error())
	}

	// A context already done never starts the child.
	done, stop := context.WithCancel(context.Background())
	stop()
	calls := contractT3StubGit(t, "sleep")
	_, err = runGit(done, t.TempDir(), nil, nil, "status")
	if !errors.As(err, &timeout) || !timeout.Aggregate || !errors.Is(err, context.Canceled) || len(*calls) != 1 || (*calls)[0].command.Process != nil {
		t.Errorf("done context = %#v", err)
	}
}

func TestContractT3RunGitAbandonedPipeIsSuccessAndTreeIsKilled(t *testing.T) {
	contractT3StubGit(t, "orphan")
	contractT3SetDuration(t, &gitCommandWaitDelay, 100*time.Millisecond)
	marker := filepath.Join(t.TempDir(), "escaped")
	t.Setenv("LSH_CONTRACT_T3_MARKER", marker)
	started := time.Now()
	output, err := runGit(context.Background(), t.TempDir(), nil, nil, "status")
	if err != nil || string(output) != "leader\n" {
		t.Fatalf("leader exit with held pipe = %q, %v", output, err)
	}
	if elapsed := time.Since(started); elapsed > 1200*time.Millisecond {
		t.Errorf("held pipe waited %s", elapsed)
	}
	time.Sleep(2 * time.Second)
	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("descendant survived the successful command: %v", err)
	}
}

func TestContractT3StartGitProcessTree(t *testing.T) {
	command := exec.Command("/bin/sh", "-c", "sleep 30 & echo $!; wait")
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	stdout, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	release, err := startGitProcessTree(command)
	if err != nil {
		t.Fatal(err)
	}
	if command.SysProcAttr.Setsid || !command.SysProcAttr.Setpgid {
		t.Errorf("SysProcAttr not replaced: %#v", command.SysProcAttr)
	}
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	grandchild, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil {
		t.Fatal(err)
	}
	leader := command.Process.Pid
	if group, err := syscall.Getpgid(leader); err != nil || group != leader {
		t.Errorf("leader group = %d, %v", group, err)
	}
	if group, err := syscall.Getpgid(grandchild); err != nil || group != leader {
		t.Errorf("descendant group = %d, %v", group, err)
	}
	if err := release(); err != nil {
		t.Errorf("release = %v", err)
	}
	if err := command.Wait(); err == nil {
		t.Error("leader exited cleanly after SIGKILL")
	} else if state := command.ProcessState.Sys().(syscall.WaitStatus); !state.Signaled() || state.Signal() != syscall.SIGKILL {
		t.Errorf("leader status = %v", state)
	}
	deadline := time.Now().Add(3 * time.Second)
	for syscall.Kill(grandchild, 0) == nil && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if err := syscall.Kill(grandchild, 0); !errors.Is(err, syscall.ESRCH) {
		t.Errorf("descendant still alive: %v", err)
	}
	if err := release(); !errors.Is(err, syscall.ESRCH) {
		t.Errorf("second release = %v", err)
	}

	missing := exec.Command(filepath.Join(t.TempDir(), "missing"))
	release, err = startGitProcessTree(missing)
	if release != nil || err == nil || missing.SysProcAttr == nil || !missing.SysProcAttr.Setpgid {
		t.Errorf("start failure = %v, release nil %v", err, release == nil)
	}
}

func TestContractT3IdentityMemo(t *testing.T) {
	calls := contractT3StubGit(t, "echo:/answer\n")
	background := context.Background()
	if gitIdentityMemoFrom(background) != nil {
		t.Fatal("background carries a memo")
	}
	ctx := WithGitIdentityMemo(background)
	if WithGitIdentityMemo(ctx) != ctx || gitIdentityMemoFrom(ctx) == nil {
		t.Fatal("WithGitIdentityMemo is not idempotent")
	}
	repo := t.TempDir()
	count := func() int { return len(*calls) }

	first, err := runGit(ctx, repo, nil, nil, "rev-parse", "--show-toplevel")
	if err != nil || string(first) != "/answer\n" || count() != 1 {
		t.Fatalf("first probe = %q, %v, %d", first, err, count())
	}
	first[0] = 'X'
	second, err := runGit(ctx, repo+"/.", nil, nil, "rev-parse", "--show-toplevel")
	if err != nil || string(second) != "/answer\n" || count() != 1 {
		t.Errorf("memoized probe = %q, %v, %d", second, err, count())
	}
	for _, selector := range [][]string{{"--show-toplevel", "--git-common-dir", "--git-dir"}, {"--show-object-format"}} {
		before := count()
		for range 2 {
			_, _ = runGit(ctx, repo, nil, nil, append([]string{"rev-parse"}, selector...)...)
		}
		if count() != before+1 {
			t.Errorf("selector %q ran %d times", selector, count()-before)
		}
	}
	for _, args := range [][]string{{"rev-parse", "--git-dir"}, {"rev-parse", "--git-common-dir"}, {"rev-parse", "--is-bare-repository"}, {"rev-parse"}, {"rev-parse", "--show-toplevel", "--git-dir"}} {
		before := count()
		_, _ = runGit(ctx, repo, nil, nil, args...)
		_, _ = runGit(ctx, repo, nil, nil, args...)
		if count() != before+2 {
			t.Errorf("non-probe %q was memoized", args)
		}
	}
	before := count()
	_, _ = runGit(ctx, repo, []string{}, nil, "rev-parse", "--show-toplevel")
	_, _ = runGit(ctx, repo, nil, []byte{}, "rev-parse", "--show-toplevel")
	_, _ = runGitIsolated(ctx, repo, nil, nil, "rev-parse", "--show-toplevel")
	if count() != before+3 {
		t.Errorf("non-nil env/stdin or another runner used the memo: %d", count()-before)
	}
	before = count()
	_, _ = runGit(background, repo, nil, nil, "rev-parse", "--show-toplevel")
	_, _ = runGit(WithGitIdentityMemo(background), repo, nil, nil, "rev-parse", "--show-toplevel")
	if count() != before+2 {
		t.Error("memo leaked across contexts")
	}

	// Environment that git would see is part of the key; stripped names are not.
	before = count()
	t.Setenv("GIT_DIR", "/elsewhere")
	t.Setenv("GIT_TRACE", "1")
	_, _ = runGit(ctx, repo, nil, nil, "rev-parse", "--show-toplevel")
	if count() != before {
		t.Error("stripped variables changed the key")
	}
	t.Setenv("CONTRACT_T3_KEY", "1")
	_, _ = runGit(ctx, repo, nil, nil, "rev-parse", "--show-toplevel")
	if count() != before+1 {
		t.Error("environment is not part of the key")
	}

	abs, _ := filepath.Abs(repo + "/sub/..")
	key := gitIdentityProbeKey(repo+"/sub/..", []string{"rev-parse", "--show-object-format"})
	contractT3Same(t, "probe key", key, filepath.Clean(abs)+"\x00rev-parse\x00--show-object-format\x00"+strings.Join(sanitizedGitEnvironmentForRun(os.Environ(), nil, false), "\x00"))
	if gitIdentityProbeKey(repo, []string{"status"}) != "" || gitIdentityProbeKey(repo, []string{"rev-parse"}) != "" {
		t.Error("non-probe produced a key")
	}

	// Invalidating commands clear every stored answer, through any runner.
	for _, command := range []string{"init", "clone", "worktree", "submodule", "config", "clean", "checkout", "switch", "reset", "restore", "rm", "mv"} {
		_, _ = runGit(ctx, repo, nil, nil, "rev-parse", "--show-toplevel")
		before := count()
		_, _ = runGitInventory(ctx, repo, command)
		_, _ = runGit(ctx, repo, nil, nil, "rev-parse", "--show-toplevel")
		if count() != before+2 {
			t.Errorf("%s did not invalidate", command)
		}
	}
	for _, command := range []string{"status", "add", "commit", "-c", "fetch"} {
		_, _ = runGit(ctx, repo, nil, nil, "rev-parse", "--show-toplevel")
		before := count()
		_, _ = runGit(ctx, repo, nil, nil, command)
		_, _ = runGit(ctx, repo, nil, nil, "rev-parse", "--show-toplevel")
		if count() != before+1 {
			t.Errorf("%s invalidated", command)
		}
	}

	// Failures are not stored.
	failing := WithGitIdentityMemo(background)
	calls = contractT3StubGit(t, "fail")
	for range 2 {
		if _, err := runGit(failing, repo, nil, nil, "rev-parse", "--show-toplevel"); err == nil {
			t.Fatal("failing probe succeeded")
		}
	}
	if len(*calls) != 2 {
		t.Errorf("failure was memoized: %d calls", len(*calls))
	}
}

func TestContractT3StagingTimeout(t *testing.T) {
	contractT3SetDuration(t, &StagingCommandTimeoutFloor, 10*time.Second)
	contractT3SetDuration(t, &StagingCommandTimeoutPerTrackedPath, time.Second)
	contractT3SetDuration(t, &StagingCommandTimeoutCeiling, 30*time.Second)
	for _, tc := range []struct {
		paths int
		want  time.Duration
	}{{0, 10 * time.Second}, {10, 10 * time.Second}, {11, 11 * time.Second}, {30, 30 * time.Second}, {31, 30 * time.Second}} {
		if got := stagingCommandTimeout(tc.paths); got != tc.want {
			t.Errorf("stagingCommandTimeout(%d) = %s, want %s", tc.paths, got, tc.want)
		}
	}
	StagingCommandTimeoutCeiling = 0
	if got := stagingCommandTimeout(1000); got != 1000*time.Second {
		t.Errorf("no ceiling = %s", got)
	}
	StagingCommandTimeoutCeiling = 5 * time.Second
	if got := stagingCommandTimeout(0); got != 5*time.Second {
		t.Errorf("ceiling below floor = %s", got)
	}
	// The floor is captured from LocalGitCommandTimeout at package initialization.
	contractT3SetDuration(t, &LocalGitCommandTimeout, time.Millisecond)
	StagingCommandTimeoutCeiling = 0
	if got := stagingCommandTimeout(0); got != 10*time.Second {
		t.Errorf("floor followed LocalGitCommandTimeout: %s", got)
	}
}

func TestContractT3SnapshotTempBase(t *testing.T) {
	root := canonicalTempDir(t)
	if !snapshotTempBaseSafe(root) {
		t.Fatalf("canonical private temp dir %s refused", root)
	}
	if !snapshotTempBaseSafe("/") {
		t.Error("root refused")
	}
	for _, tc := range []struct {
		name string
		mode os.FileMode
		safe bool
	}{{"private", 0o700, true}, {"readable", 0o755, true}, {"group-writable", 0o770, false}, {"world-writable", 0o777, false}, {"sticky", 0o777 | os.ModeSticky, true}} {
		dir := filepath.Join(root, tc.name)
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(dir, tc.mode); err != nil {
			t.Fatal(err)
		}
		child := filepath.Join(dir, "child")
		if err := os.Mkdir(child, 0o700); err != nil {
			t.Fatal(err)
		}
		if snapshotTempBaseSafe(dir) != tc.safe || snapshotTempBaseSafe(child) != tc.safe {
			t.Errorf("%s (%v) safe = %v/%v, want %v", tc.name, tc.mode, snapshotTempBaseSafe(dir), snapshotTempBaseSafe(child), tc.safe)
		}
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(filepath.Join(root, "private"), link); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{link, filepath.Join(link, "child"), file, filepath.Join(root, "missing")} {
		if snapshotTempBaseSafe(path) {
			t.Errorf("%s accepted", path)
		}
	}
	if raw := t.TempDir(); raw != canonicalTempDir(t) && filepath.Dir(raw) != filepath.Dir(canonicalTempDir(t)) && snapshotTempBaseSafe(raw) {
		t.Errorf("symlinked spelling %s accepted", raw)
	}
}

func TestContractT3CreateSnapshotIndex(t *testing.T) {
	gitDir := canonicalTempDir(t)
	safe := canonicalTempDir(t)
	t.Setenv("TMPDIR", safe)
	file, cleanup, err := createSnapshotIndex(gitDir)
	if err != nil {
		t.Fatal(err)
	}
	directory := filepath.Dir(file.Name())
	if filepath.Dir(directory) != safe || !strings.HasPrefix(filepath.Base(directory), ".lsh-review-index-") || !contractT3RarName(filepath.Base(file.Name())) {
		t.Errorf("private index = %s", file.Name())
	}
	dirInfo, _ := os.Lstat(directory)
	fileInfo, _ := os.Lstat(file.Name())
	if dirInfo.Mode().Perm() != 0o700 || fileInfo.Mode().Perm() != 0o600 || !fileInfo.Mode().IsRegular() {
		t.Errorf("modes = %v %v", dirInfo.Mode(), fileInfo.Mode())
	}
	_ = file.Close()
	cleanup()
	if _, err := os.Lstat(directory); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("private directory left behind: %v", err)
	}

	unsafe := filepath.Join(canonicalTempDir(t), "shared")
	if err := os.Mkdir(unsafe, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(unsafe, 0o777); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", unsafe)
	file, cleanup, err = createSnapshotIndex(gitDir)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(file.Name()) != gitDir || !strings.HasPrefix(filepath.Base(file.Name()), ".lsh-review-index-") {
		t.Errorf("fallback index = %s", file.Name())
	}
	_ = file.Close()
	cleanup()
	if entries, _ := os.ReadDir(gitDir); len(entries) != 0 {
		t.Errorf("fallback left %v", entries)
	}
	if entries, _ := os.ReadDir(unsafe); len(entries) != 0 {
		t.Errorf("unsafe temp received %v", entries)
	}

	_, _, err = createSnapshotIndex(filepath.Join(gitDir, "missing"))
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing git dir = %v", err)
	}
}

func contractT3RarName(name string) bool {
	if !strings.HasPrefix(name, ".rar-") || len(name) != len(".rar-")+32 {
		return false
	}
	_, err := hex.DecodeString(strings.TrimPrefix(name, ".rar-"))
	return err == nil
}

func TestContractT3BuildRefusals(t *testing.T) {
	requireSnapshotGit(t)
	_, err := (SnapshotBuilder{}).Build(context.Background(), Target{Kind: TargetBaseDiff, Projection: ProjectionStaged, IntendedUntracked: []string{"a"}})
	contractT3Same(t, "staged base diff before repo", contractT3Err(err), "staged projection does not accept intended-untracked paths")
	_, err = (SnapshotBuilder{Repo: "  "}).Build(context.Background(), Target{Kind: TargetCurrentChanges})
	contractT3Same(t, "blank repo", contractT3Err(err), "snapshot repository path is required")
	_, err = (SnapshotBuilder{}).BuildStagedWorkspaceOverlayRecovery(context.Background(), Target{Kind: TargetBaseWorkspaceOverlay, Projection: ProjectionStaged})
	contractT3Same(t, "recovery shape", contractT3Err(err), "staged workspace-overlay recovery requires an explicit empty intended_untracked list and no ledger IDs")
	_, err = resolveGitDirectory(context.Background(), t.TempDir(), "--absolute-git-dir")
	contractT3Same(t, "selector", contractT3Err(err), `unsupported Git directory selector "--absolute-git-dir"`)

	repo := initSnapshotRepo(t)
	builder := SnapshotBuilder{Repo: repo}
	full := strings.Repeat("a", 40)
	for _, tc := range []struct {
		name   string
		target Target
		want   string
	}{
		{"projection", Target{Kind: TargetCurrentChanges, Projection: "index", IntendedUntracked: []string{}}, `unsupported projection "index"`},
		{"staged exact", Target{Kind: TargetExactRevision, Projection: ProjectionStaged}, "staged projection is only supported for current-changes, base-diff, and fix-diff targets"},
		{"staged overlay", Target{Kind: TargetBaseWorkspaceOverlay, Projection: ProjectionStaged, BaseRef: "HEAD", IntendedUntracked: []string{}}, "staged projection is only supported for current-changes, base-diff, and fix-diff targets"},
		{"blank ledger", Target{Kind: TargetCurrentChanges, IntendedUntracked: []string{}, LedgerIDs: []string{" "}}, "ledger id must be non-empty"},
		{"duplicate ledger", Target{Kind: TargetCurrentChanges, IntendedUntracked: []string{}, LedgerIDs: []string{"x", "x"}}, `duplicate ledger id "x"`},
		{"current nil intended", Target{Kind: TargetCurrentChanges}, "current-changes requires an explicit intended_untracked list"},
		{"current staged intended", Target{Kind: TargetCurrentChanges, Projection: ProjectionStaged, IntendedUntracked: []string{"n"}}, "staged projection does not accept intended-untracked paths"},
		{"current duplicate", Target{Kind: TargetCurrentChanges, IntendedUntracked: []string{"n", "n"}}, `duplicate intended-untracked path "n"`},
		{"base missing", Target{Kind: TargetBaseDiff, BaseRef: " "}, "base-diff requires base_ref"},
		{"base range", Target{Kind: TargetBaseDiff, BaseRef: "a..b"}, "base-diff base_ref must be one revision, not a range"},
		{"overlay base", Target{Kind: TargetBaseWorkspaceOverlay, IntendedUntracked: []string{}}, "base-workspace-overlay requires one base_ref revision"},
		{"overlay intended", Target{Kind: TargetBaseWorkspaceOverlay, BaseRef: "HEAD"}, "base-workspace-overlay requires workspace projection and explicit intended_untracked"},
		{"fix ledger", Target{Kind: TargetFixDiff, BaseRef: "HEAD", IntendedUntracked: []string{}}, "fix-diff requires base_ref and ledger_ids"},
		{"fix intended", Target{Kind: TargetFixDiff, BaseRef: "HEAD", LedgerIDs: []string{"L"}}, "fix-diff requires an explicit intended_untracked list"},
		{"exact empty", Target{Kind: TargetExactRevision, Revision: " "}, "commit-range requires one exact commit or A..B range"},
		{"exact symmetric", Target{Kind: TargetExactRevision, Revision: full + "..." + full}, "commit-range requires one exact commit or A..B range"},
		{"exact short", Target{Kind: TargetExactRevision, Revision: "HEAD"}, "commit-range revision must be a full hexadecimal commit ID"},
		{"exact range", Target{Kind: TargetExactRevision, Revision: "HEAD.." + full}, "commit-range endpoints must be full hexadecimal commit IDs"},
		{"kind", Target{Kind: "weird"}, `unsupported target kind "weird"`},
	} {
		_, err := builder.Build(context.Background(), tc.target)
		contractT3Same(t, tc.name, contractT3Err(err), tc.want)
	}

	sub := filepath.Join(repo, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	_, err = (SnapshotBuilder{Repo: sub}).Build(context.Background(), Target{Kind: TargetCurrentChanges, IntendedUntracked: []string{}})
	contractT3Same(t, "subdirectory", contractT3Err(err), "snapshot repo "+sub+" is not the repository root "+repo)
	if root, err := (SnapshotBuilder{Repo: sub}).ResolveRepositoryRoot(context.Background()); err != nil || root != repo {
		t.Errorf("ResolveRepositoryRoot(sub) = %q, %v", root, err)
	}
	_, err = (SnapshotBuilder{Repo: filepath.Join(repo, "missing")}).ResolveRepositoryRoot(context.Background())
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing repo = %v", err)
	}
}

func TestContractT3BuildCleanRepository(t *testing.T) {
	requireSnapshotGit(t)
	repo := initSnapshotRepo(t)
	head := strings.TrimSpace(gitSnapshot(t, repo, "rev-parse", "HEAD^{tree}"))
	snapshot, err := (SnapshotBuilder{Repo: repo}).Build(context.Background(), Target{Kind: TargetCurrentChanges, IntendedUntracked: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	proof := hashCanonical("lsh.intended-untracked/v1")
	want := Snapshot{
		Kind: TargetCurrentChanges, GeneratedPathInterpretation: GeneratedPathInterpretationSummaryV1,
		BaseTree: head, CandidateTree: head, PathsDigest: digestPaths(nil), IntendedUntracked: []string{},
		IntendedUntrackedProof: proof, LedgerIDs: []string{}, Paths: []string{},
		Identity: snapshotIdentityForProjection(TargetCurrentChanges, "", head, head, digestPaths(nil), "", nil, nil),
	}
	if !reflect.DeepEqual(snapshot, want) {
		t.Errorf("clean snapshot:\n got %#v\nwant %#v", snapshot, want)
	}
	staged, err := (SnapshotBuilder{Repo: repo}).Build(context.Background(), Target{Kind: TargetBaseDiff, Projection: ProjectionStaged, BaseRef: "HEAD"})
	if err != nil || staged.Projection != "" || staged.Kind != TargetBaseDiff {
		t.Errorf("staged base diff = %#v, %v", staged, err)
	}

	commit := strings.TrimSpace(gitSnapshot(t, repo, "rev-parse", "HEAD"))
	exact, err := (SnapshotBuilder{Repo: repo}).Build(context.Background(), Target{Kind: TargetExactRevision, Revision: commit})
	empty := gitSnapshotEmptyTree(t, repo)
	if err != nil || exact.BaseTree != empty || exact.CandidateTree != head || exact.IntendedUntrackedProof != proof ||
		!reflect.DeepEqual(exact.Paths, []string{"deleted.txt", "tracked.txt"}) {
		t.Errorf("root exact revision = %#v, %v", exact, err)
	}
	if err := (SnapshotBuilder{Repo: repo}).ValidateEvidence(context.Background(), exact); err != nil {
		t.Errorf("ValidateEvidence = %v", err)
	}
	tampered := exact
	tampered.Identity = "sha256:" + strings.Repeat("0", 64)
	contractT3Same(t, "tampered", contractT3Err((SnapshotBuilder{Repo: repo}).ValidateEvidence(context.Background(), tampered)), "snapshot paths, digests, or identity do not match Git tree evidence")
	tampered = exact
	tampered.GeneratedPathInterpretation = "x"
	contractT3Same(t, "tampered interpretation", contractT3Err((SnapshotBuilder{Repo: repo}).ValidateEvidence(context.Background(), tampered)), `unsupported generated path interpretation "x"`)

	clean, err := (SnapshotBuilder{Repo: repo}).WorktreeClean(context.Background())
	dirty, dirtyErr := (SnapshotBuilder{Repo: repo}).HasDirtyTrackedChanges(context.Background())
	if err != nil || !clean || dirtyErr != nil || dirty {
		t.Errorf("clean=%v,%v dirty=%v,%v", clean, err, dirty, dirtyErr)
	}
	remaining, err := (SnapshotBuilder{Repo: repo}).StillUntracked(context.Background(), nil)
	if err != nil || remaining == nil || len(remaining) != 0 {
		t.Errorf("StillUntracked(nil) = %#v, %v", remaining, err)
	}
	remaining, err = (SnapshotBuilder{Repo: repo}).StillUntracked(context.Background(), []string{"tracked.txt", "new.txt"})
	if err != nil || !reflect.DeepEqual(remaining, []string{"new.txt"}) {
		t.Errorf("StillUntracked = %v, %v", remaining, err)
	}
	paths, digest, err := (SnapshotBuilder{Repo: repo}).IntendedUntrackedInventory(context.Background())
	if err != nil || len(paths) != 0 || digest != intendedUntrackedInventoryDigest(nil) {
		t.Errorf("inventory = %v %s %v", paths, digest, err)
	}
	_, err = (SnapshotBuilder{Repo: repo}).ValidateIntendedUntrackedSelection(context.Background(), "sha256:stale", nil)
	contractT3Same(t, "stale inventory", contractT3Err(err), "untracked inventory changed; rerun `lsh review status --cwd <repo> --contract lsh.review-integration/v2 --agent <runtime> --next-transition` before selecting paths")
	_, err = (SnapshotBuilder{Repo: repo}).ValidateIntendedUntrackedSelection(context.Background(), digest, []string{"new.txt"})
	contractT3Same(t, "ineligible", contractT3Err(err), "intended-untracked path \"new.txt\" is not in the current eligible inventory; rerun `lsh review status --cwd <repo> --contract lsh.review-integration/v2 --agent <runtime> --next-transition`")
}

func TestContractT3BareRepository(t *testing.T) {
	requireSnapshotGit(t)
	bare := canonicalTempDir(t)
	gitSnapshot(t, bare, "init", "--bare")
	_, err := resolveGitDirectory(context.Background(), bare, "--show-toplevel")
	var bareErr *BareRepositoryError
	if !errors.As(err, &bareErr) || bareErr.Path != bare || !errors.Is(err, ErrBareRepositoryHasNoWorkingTree) {
		t.Fatalf("bare = %#v", err)
	}
	if dir, err := resolveGitDirectory(context.Background(), bare, "--git-dir"); err != nil || dir != bare {
		t.Errorf("bare --git-dir = %q, %v", dir, err)
	}
	_, err = (SnapshotBuilder{Repo: bare}).ResolveRepositoryRoot(context.Background())
	if !errors.As(err, &bareErr) {
		t.Errorf("ResolveRepositoryRoot(bare) = %v", err)
	}
	plain := canonicalTempDir(t)
	_, err = resolveGitDirectory(context.Background(), plain, "--show-toplevel")
	var commandErr *GitCommandError
	if errors.As(err, &bareErr) || !errors.As(err, &commandErr) || commandErr.ExitCode != 128 {
		t.Errorf("non-repository = %v", err)
	}
}

func TestContractT3LocalGraftRefusal(t *testing.T) {
	requireSnapshotGit(t)
	repo := initSnapshotRepo(t)
	commit := strings.TrimSpace(gitSnapshot(t, repo, "rev-parse", "HEAD"))
	graft := filepath.Join(repo, ".git", "info", "grafts")
	if err := os.MkdirAll(filepath.Dir(graft), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(graft, []byte("# comment\n\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := (SnapshotBuilder{Repo: repo}).Build(context.Background(), Target{Kind: TargetExactRevision, Revision: commit}); err != nil {
		t.Fatalf("comment-only graft refused: %v", err)
	}
	if err := os.WriteFile(graft, []byte(commit+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := (SnapshotBuilder{Repo: repo}).Build(context.Background(), Target{Kind: TargetExactRevision, Revision: commit})
	var graftErr *LocalGraftActiveError
	if !errors.As(err, &graftErr) {
		t.Fatalf("active graft = %v", err)
	}
	contractT3Same(t, "graft text", err.Error(), "repository-local Git graft file "+graft+" is active; it can substitute an arbitrary parent for a commit's true one, so an exact-revision snapshot cannot be trusted while it exists -- remove it (`rm "+graft+"`) or delete its offending lines before deriving one")
}

// TestContractT3BenchFixtureHelper runs inside a child `go test` process.
func TestContractT3BenchFixtureHelper(t *testing.T) {
	mode := os.Getenv("LSH_CONTRACT_T3_BENCH")
	if mode == "" {
		return
	}
	ctx := context.Background()
	record := CompactReclaimRecord{LineageID: "lineage-1"}
	if mode == "untagged" {
		if err := compactReclaimPhaseHook(ctx, "prepared", record); err != nil {
			t.Fatalf("untagged hook = %v", err)
		}
		return
	}
	for _, tc := range []struct{ phase, lineage string }{{"committed", "lineage-1"}, {"prepared", "lineage-2"}} {
		if err := compactReclaimPhaseHook(ctx, tc.phase, CompactReclaimRecord{LineageID: tc.lineage}); err != nil {
			t.Fatalf("non-matching hook %v = %v", tc, err)
		}
	}
	err := compactReclaimPhaseHook(ctx, "prepared", record)
	if contractT3Err(err) != `bench_fixture: deterministic crash injected at phase "prepared" for lineage "lineage-1"` {
		t.Fatalf("matching hook = %v", err)
	}
	if err := compactReclaimPhaseHook(ctx, "prepared", record); err != nil {
		t.Fatalf("second match fired again: %v", err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := compactReclaimPhaseHook(cancelled, "prepared", record); !errors.Is(err, context.Canceled) {
		t.Fatalf("delegation to the original hook = %v", err)
	}
	fmt.Println("CONTRACT-T3-BENCH-OK")
}

func TestContractT3BenchFixtureHook(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the package twice")
	}
	goBinary, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go toolchain not on PATH")
	}
	for _, tc := range []struct {
		mode string
		tags []string
		want string
	}{{"tagged", []string{"-tags", "bench_fixture"}, "CONTRACT-T3-BENCH-OK"}, {"untagged", nil, "ok"}} {
		args := append([]string{"test"}, tc.tags...)
		args = append(args, "-count=1", "-v", "-run", "^TestContractT3BenchFixtureHelper$", ".")
		command := exec.Command(goBinary, args...)
		command.Env = append(os.Environ(), "LSH_CONTRACT_T3_BENCH="+tc.mode, "LSH_BENCH_CRASH_AT_PHASE=prepared:lineage-1")
		output, err := command.CombinedOutput()
		if err != nil || !strings.Contains(string(output), tc.want) {
			t.Errorf("%s run: %v\n%s", tc.mode, err, output)
		}
	}
}
