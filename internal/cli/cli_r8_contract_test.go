package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// --- helpers ---------------------------------------------------------------

// contractR8Home points HOME at a fresh directory and clears LSH_HOME, so
// nothing below can read or write the real home directory.
func contractR8Home(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("LSH_HOME", "")
	return home
}

// contractR8Repo creates a git repository with one commit and returns its
// path with symlinks resolved.
func contractR8Repo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q"},
		{"-c", "user.name=contract", "-c", "user.email=contract@example.invalid", "commit", "-q", "--allow-empty", "-m", "init"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

// contractR8NotARepo returns a directory that is not inside any repository.
func contractR8NotARepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

func contractR8WriteState(t *testing.T, home, body string) {
	t.Helper()
	dir := filepath.Join(home, ".lsh")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "state.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func contractR8UseHome(t *testing.T, home string) {
	t.Helper()
	previous := osUserHomeDir
	osUserHomeDir = func() (string, error) { return home, nil }
	t.Cleanup(func() { osUserHomeDir = previous })
}

func contractR8Snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			// Git refreshes its own index when a refused verb reads repository
			// status; only the working tree and lsh state are under test.
			if info.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		data, readErr := os.ReadFile(path)
		if readErr == nil {
			files[path] = string(data)
		}
		return nil
	})
	return files
}

const contractR8StaleDigest = "sha256:0000000000000000000000000000000000000000000000000000000000000000"

// --- review.go: flag set, help, parse ---------------------------------------

func TestContractR8FlagSetUsageLayout(t *testing.T) {
	var out bytes.Buffer
	flags := newReviewFlagSet("review demo", &out, "Demo details.")
	flags.String("cwd", ".", "repository path")
	flags.Bool("confirm", false, "apply it")
	flags.Int("order", -1, "zero-based order")
	flags.String("lineage", "", "lineage id")
	if err := parseReviewFlags(flags, []string{"--help"}); err != nil {
		t.Fatalf("help must parse to nil, got %v", err)
	}
	want := "Usage: lsh review demo [flags]\n\nDemo details.\n\nFlags:\n" +
		"  --confirm\n      apply it (default \"false\")\n" +
		"  --cwd <value>\n      repository path (default \".\")\n" +
		"  --lineage <value>\n      lineage id\n" +
		"  --order <value>\n      zero-based order (default \"-1\")\n" +
		"  -h, --help\n      show this help\n"
	if out.String() != want {
		t.Fatalf("usage:\n%q\nwant:\n%q", out.String(), want)
	}
	if flags.ErrorHandling() != flag.ContinueOnError || flags.Name() != "review demo" {
		t.Fatalf("flag set identity: %v %q", flags.ErrorHandling(), flags.Name())
	}
}

func TestContractR8ParseReviewFlagsRefusals(t *testing.T) {
	newFlags := func(out io.Writer) *flag.FlagSet {
		flags := newReviewFlagSet("review demo", out, "Demo.")
		flags.Bool("confirm", false, "apply it")
		flags.String("cwd", ".", "repository path")
		return flags
	}

	var out bytes.Buffer
	err := parseReviewFlags(newFlags(&out), []string{"--bogus"})
	if err == nil || err.Error() != "flag provided but not defined: -bogus" {
		t.Fatalf("unknown flag error = %v", err)
	}
	var preflight *reviewIntegrationPreflightError
	if !errors.As(err, &preflight) {
		t.Fatalf("unknown flag must be a typed preflight refusal: %T", err)
	}
	if !strings.HasPrefix(out.String(), "flag provided but not defined: -bogus\nUsage: lsh review demo [flags]\n") {
		t.Fatalf("flag error output must be the error line then the usage: %q", out.String())
	}

	out.Reset()
	err = parseReviewFlags(newFlags(&out), []string{"--confirm=maybe"})
	if err == nil || err.Error() != `invalid boolean value "maybe" for -confirm: parse error` {
		t.Fatalf("bad bool error = %v", err)
	}

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--confirm", "true"}, `boolean flag --confirm takes --confirm or --confirm=true, not a separate value; got "true"`},
		{[]string{"--cwd", "x", "-confirm", "false"}, `boolean flag --confirm takes --confirm or --confirm=false, not a separate value; got "false"`},
	} {
		out.Reset()
		err = parseReviewFlags(newFlags(&out), tc.args)
		if err == nil || err.Error() != tc.want {
			t.Fatalf("%v: error = %v, want %q", tc.args, err, tc.want)
		}
		if !errors.As(err, &preflight) {
			t.Fatalf("%v: hint must be a typed preflight refusal", tc.args)
		}
		if out.Len() != 0 {
			t.Fatalf("%v: the hint prints nothing, got %q", tc.args, out.String())
		}
	}

	// Shapes that are not the detached boolean value: no hint, the leftover
	// stays for the verb's own positional check.
	for _, args := range [][]string{
		{"--confirm=true", "true"},
		{"--cwd", "x", "yes"},
		{"--", "true"},
		{"extra"},
	} {
		flags := newFlags(io.Discard)
		if err := parseReviewFlags(flags, args); err != nil {
			t.Fatalf("%v: unexpected error %v", args, err)
		}
		if flags.NArg() == 0 {
			t.Fatalf("%v: leftover expected", args)
		}
	}
}

func TestContractR8ReviewHelpRequestedExactTokens(t *testing.T) {
	for args, want := range map[string]bool{
		"-h":           true,
		"--help":       true,
		"x --help":     true,
		"-help":        false,
		"--help=true":  false,
		"--hel":        false,
		"--cwd -h":     true,
		"--cwd=--help": false,
	} {
		if got := reviewHelpRequested(strings.Fields(args)); got != want {
			t.Fatalf("reviewHelpRequested(%q) = %v, want %v", args, got, want)
		}
	}
	if reviewHelpRequested(nil) {
		t.Fatal("no arguments is not a help request")
	}
}

func TestContractR8HelpQuirksOfReviewVerbs(t *testing.T) {
	contractR8Home(t)
	// A help token after a positional stops parsing early: nothing is printed
	// and the verb returns nil.
	var out bytes.Buffer
	if err := RunReviewReclaim([]string{"extra", "--help"}, &out); err != nil {
		t.Fatalf("positional then --help: %v", err)
	}
	if out.Len() != 0 {
		t.Fatalf("positional then --help prints nothing, got %q", out.String())
	}
	// -help (single dash, long name) prints usage but is not recognized as a
	// help request afterwards, so the verb keeps running.
	out.Reset()
	err := RunReviewReclaim([]string{"-help"}, &out)
	if err == nil || err.Error() != "review reclaim requires --lineage, --reason, and --actor" {
		t.Fatalf("-help keeps running the verb: %v", err)
	}
	if !strings.HasPrefix(out.String(), "Usage: lsh review reclaim [flags]\n") {
		t.Fatalf("-help still prints usage: %q", out.String())
	}
}

// --- review.go: JSON encoding ----------------------------------------------

func TestContractR8EncodeReviewJSONCompactsChangedPathManifests(t *testing.T) {
	value := map[string]any{
		"a": "<x>&",
		"changed_path_manifest": []any{
			map[string]any{"path": "a]b.go", "status": "M", "lines": []any{1, 2}},
			map[string]any{"path": "c.go", "status": "A"},
		},
		"nested": map[string]any{
			"changed_path_manifest": []any{},
			"deeper": map[string]any{
				"changed_path_manifest": []any{"one"},
			},
		},
		"other_manifest": []any{map[string]any{"k": "v"}},
		"z":              nil,
	}
	var out bytes.Buffer
	if err := encodeReviewJSON(&out, value); err != nil {
		t.Fatal(err)
	}
	want := `{
  "a": "\u003cx\u003e\u0026",
  "changed_path_manifest": [
    {"lines":[1,2],"path":"a]b.go","status":"M"},
    {"path":"c.go","status":"A"}
  ],
  "nested": {
    "changed_path_manifest": [],
    "deeper": {
      "changed_path_manifest": [
        "one"
      ]
    }
  },
  "other_manifest": [
    {
      "k": "v"
    }
  ],
  "z": null
}
`
	if out.String() != want {
		t.Fatalf("encoded:\n%s\nwant:\n%s", out.String(), want)
	}
	var back map[string]any
	if err := json.Unmarshal(out.Bytes(), &back); err != nil {
		t.Fatalf("output must stay valid JSON: %v", err)
	}
}

func TestContractR8EncodeReviewJSONErrorsAndPlainValues(t *testing.T) {
	var out bytes.Buffer
	if err := encodeReviewJSON(&out, map[string]any{"bad": make(chan int)}); err == nil {
		t.Fatal("an unencodable value must be an error")
	}
	if out.Len() != 0 {
		t.Fatalf("nothing is written on an encoding error, got %q", out.String())
	}
	out.Reset()
	if err := encodeReviewJSON(&out, []string{}); err != nil || out.String() != "[]\n" {
		t.Fatalf("empty array: %q %v", out.String(), err)
	}
	out.Reset()
	if err := encodeReviewJSON(&out, "s"); err != nil || out.String() != "\"s\"\n" {
		t.Fatalf("string: %q %v", out.String(), err)
	}
}

func TestContractR8ReviewJSONArrayEnd(t *testing.T) {
	for _, tc := range []struct {
		input string
		open  int
		want  int
	}{
		{`[1,2]`, 0, 4},
		{`x[1,[2]]`, 1, 7},
		{`["]",{"a":"\"]"}]`, 0, 16},
		{`[1,2`, 0, -1},
		{`{1]`, 0, -1},
		{`[}`, 0, -1},
		{`[1]`, 5, -1},
	} {
		if got := reviewJSONArrayEnd([]byte(tc.input), tc.open); got != tc.want {
			t.Fatalf("reviewJSONArrayEnd(%q, %d) = %d, want %d", tc.input, tc.open, got, tc.want)
		}
	}
	if reviewManifestArrayKey != `"changed_path_manifest": [` {
		t.Fatalf("manifest key = %q", reviewManifestArrayKey)
	}
}

// --- review.go: gate denial -------------------------------------------------

func TestContractR8GateDeniedErrorMessages(t *testing.T) {
	cause := errors.New("underlying")
	scope := func(diagnostics reviewtransaction.GateScopeChangeDiagnostics) reviewtransaction.GateContext {
		return reviewtransaction.GateContext{ScopeChange: &diagnostics}
	}
	for name, tc := range map[string]struct {
		err  ReviewGateDeniedError
		want string
	}{
		"escalated without binding": {
			ReviewGateDeniedError{Result: reviewtransaction.GateEscalated},
			"review lifecycle gate denied: escalated: this authority is terminally escalated; this lineage is terminal, so change the candidate and review the fix as a successor, reading the predecessor lineage and revision from lsh review status: lsh review recover --predecessor-lineage <lineage-id> --expected-predecessor-revision <store-revision> --successor-lineage <new-lineage-name> --disposition escalated",
		},
		"escalated with binding": {
			ReviewGateDeniedError{Result: reviewtransaction.GateEscalated, Reason: "  stuck  ",
				Context: reviewtransaction.GateContext{LineageID: " lin-a ", StoreRevision: "rev1"}},
			"review lifecycle gate denied: escalated: stuck; this lineage is terminal, so change the candidate and review the fix as a successor: lsh review recover --predecessor-lineage lin-a --expected-predecessor-revision rev1 --successor-lineage <new-lineage-name> --disposition escalated",
		},
		"escalated with lineage only": {
			ReviewGateDeniedError{Result: reviewtransaction.GateEscalated, Context: reviewtransaction.GateContext{LineageID: "lin-a"}},
			"review lifecycle gate denied: escalated: this authority is terminally escalated; this lineage is terminal, so change the candidate and review the fix as a successor, reading the predecessor lineage and revision from lsh review status: lsh review recover --predecessor-lineage <lineage-id> --expected-predecessor-revision <store-revision> --successor-lineage <new-lineage-name> --disposition escalated",
		},
		"scope changed committed base diff": {
			ReviewGateDeniedError{Result: reviewtransaction.GateScopeChanged, Reason: "ignored", Context: scope(reviewtransaction.GateScopeChangeDiagnostics{
				RecoveryOperation: " review.recover ", DifferingPathCount: 1,
				RecoveryScope: reviewtransaction.RecoveryScopeCommittedBaseDiff, RecoveryBaseRef: "main",
				RecoveryRequiredInputs: []string{"predecessor_lineage_id", "reason", "successor_lineage_id"},
				RecoveryDerivedInputs:  []string{"reason"},
			})},
			"review lifecycle gate denied: scope-changed: 1 path in this candidate that no terminal receipt covers: recover via lsh review recover --base-ref main --committed-only (requires: predecessor_lineage_id, successor_lineage_id)",
		},
		"scope changed plural, all derived": {
			ReviewGateDeniedError{Result: reviewtransaction.GateScopeChanged, Context: scope(reviewtransaction.GateScopeChangeDiagnostics{
				RecoveryOperation: "review.acknowledge_approved", DifferingPathCount: 3,
				RecoveryRequiredInputs: []string{"a"}, RecoveryDerivedInputs: []string{"a"},
			})},
			"review lifecycle gate denied: scope-changed: 3 paths in this candidate that no terminal receipt covers: recover via lsh review acknowledge-approved",
		},
		"scope changed base ref without committed scope": {
			ReviewGateDeniedError{Result: reviewtransaction.GateScopeChanged, Context: scope(reviewtransaction.GateScopeChangeDiagnostics{
				RecoveryOperation: "custom.op", RecoveryBaseRef: "main", RecoveryRequiredInputs: []string{"x", "y"},
			})},
			"review lifecycle gate denied: scope-changed: recover via custom.op (requires: x, y)",
		},
		"scope changed without recovery operation": {
			ReviewGateDeniedError{Result: reviewtransaction.GateScopeChanged, Context: scope(reviewtransaction.GateScopeChangeDiagnostics{DifferingPathCount: 2})},
			"review lifecycle gate denied: scope-changed: requires explicit maintainer action",
		},
		"receipt missing": {
			ReviewGateDeniedError{Result: reviewtransaction.GateInvalidated, Reason: "no terminal review receipt exists",
				Context: reviewtransaction.GateContext{Denial: &reviewtransaction.GateDenial{Stage: "receipt-discovery", Code: "receipt_missing"}}},
			"review lifecycle gate denied: invalidated: no terminal review receipt governs this candidate; review it with lsh review start",
		},
		"receipt unrelated": {
			ReviewGateDeniedError{Result: reviewtransaction.GateInvalidated,
				Context: reviewtransaction.GateContext{Denial: &reviewtransaction.GateDenial{Stage: "receipt-discovery", Code: "receipt_unrelated"}}},
			"review lifecycle gate denied: invalidated: no terminal review receipt governs this candidate; review it with lsh review start",
		},
		"receipt ambiguous keeps reason": {
			ReviewGateDeniedError{Result: reviewtransaction.GateInvalidated, Reason: " pick a lineage ",
				Context: reviewtransaction.GateContext{Denial: &reviewtransaction.GateDenial{Stage: "receipt-discovery", Code: "receipt_ambiguous"}}},
			"review lifecycle gate denied: invalidated: pick a lineage",
		},
		"other stage": {
			ReviewGateDeniedError{Result: reviewtransaction.GateInvalidated,
				Context: reviewtransaction.GateContext{Denial: &reviewtransaction.GateDenial{Stage: "receipt-binding", Code: "receipt_missing"}}},
			"review lifecycle gate denied: invalidated: requires explicit maintainer action",
		},
		"allow": {
			ReviewGateDeniedError{Result: reviewtransaction.GateAllow, Reason: "ignored"},
			"review lifecycle gate denied: allow",
		},
		"base mismatch": {
			ReviewGateDeniedError{Result: reviewtransaction.GateInvalidated, Reason: " base moved ",
				Context: reviewtransaction.GateContext{BaseMismatch: &reviewtransaction.GateBaseMismatchDiagnostics{Expected: "aaa", Actual: "bbb"}}},
			"review lifecycle gate denied: invalidated: base moved: the reviewed base is aaa, but this target was derived from bbb",
		},
		"base mismatch without reason": {
			ReviewGateDeniedError{Result: reviewtransaction.GateInvalidated,
				Context: reviewtransaction.GateContext{BaseMismatch: &reviewtransaction.GateBaseMismatchDiagnostics{Expected: "aaa", Actual: "bbb"}}},
			"review lifecycle gate denied: invalidated: requires explicit maintainer action",
		},
		"unknown result": {
			ReviewGateDeniedError{Result: "weird", Cause: cause},
			"review lifecycle gate denied: weird: requires explicit maintainer action",
		},
	} {
		if got := tc.err.Error(); got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", name, got, tc.want)
		}
	}
	wrapped := error(ReviewGateDeniedError{Result: reviewtransaction.GateInvalidated, Cause: cause})
	if !errors.Is(wrapped, cause) {
		t.Fatal("the denial unwraps to its Cause")
	}
}

func TestContractR8GateActionAndRunnableCommand(t *testing.T) {
	for result, want := range map[reviewtransaction.GateResult]string{
		reviewtransaction.GateAllow:        "continue",
		reviewtransaction.GateScopeChanged: "explicit-maintainer-action",
		reviewtransaction.GateEscalated:    "review.status",
		reviewtransaction.GateInvalidated:  "explicit-maintainer-action",
		"anything":                         "explicit-maintainer-action",
	} {
		if got := reviewGateAction(result); got != want {
			t.Fatalf("reviewGateAction(%q) = %q, want %q", result, got, want)
		}
	}
	for input, want := range map[string]string{
		"review.recover":                  "lsh review recover",
		" review.capture_result ":         "lsh review capture-result",
		"review.":                         "lsh review ",
		"sync":                            "sync",
		"  other.thing ":                  "other.thing",
		"Review.status":                   "Review.status",
		"review.acknowledge-approved":     "lsh review acknowledge-approved",
		"review.start_x_y":                "lsh review start-x-y",
		"":                                "",
		"review.status --next-transition": "lsh review status --next-transition",
	} {
		if got := reviewRunnableCommand(input); got != want {
			t.Fatalf("reviewRunnableCommand(%q) = %q, want %q", input, got, want)
		}
	}
	if reviewDeliveryPolicyAction != "repository-policy" || ReviewValidateSchema != "lsh.review-gate-result/v1" {
		t.Fatalf("constants: %q %q", reviewDeliveryPolicyAction, ReviewValidateSchema)
	}
}

func TestContractR8ValidateResultJSONShape(t *testing.T) {
	payload, err := json.Marshal(ReviewValidateResult{Schema: ReviewValidateSchema, Result: reviewtransaction.GateAllow, Allowed: true, Action: "continue", Reason: "r"})
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	decoder := json.NewDecoder(bytes.NewReader(payload))
	if _, err := decoder.Token(); err != nil {
		t.Fatal(err)
	}
	for decoder.More() {
		key, _ := decoder.Token()
		order = append(order, key.(string))
		var skip json.RawMessage
		if err := decoder.Decode(&skip); err != nil {
			t.Fatal(err)
		}
	}
	if want := []string{"schema", "result", "allowed", "action", "reason", "context"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("field order %v, want %v", order, want)
	}
	next := &reviewtransaction.GateNextStep{}
	payload, _ = json.Marshal(ReviewValidateResult{Delivery: "x", Relation: "changed", Next: next})
	for _, key := range []string{`"delivery":"x"`, `"relation":"changed"`, `"next":{`} {
		if !strings.Contains(string(payload), key) {
			t.Fatalf("optional field %s missing from %s", key, payload)
		}
	}
}

// --- review_abandon.go ------------------------------------------------------

const contractR8AbandonRefusalTail = `.
Read every value you cannot invent from the persisted authority, in the entries[] row for the lineage you are abandoning, with:
lsh review status --cwd %s
--lineage = entries[].lineage_id
--expected-revision = entries[].revision
snapshot_identity = entries[].snapshot_identity
discarded_work = entries[].discarded_work; use captured_lens_results comma-joined with "," in listed order
--reason = "operator_disposition" or "retired_schema"
You choose --actor; the binding uses it with surrounding whitespace trimmed.
For an entry whose record cannot be read (unreadable or missing review-state.json) revision and snapshot_identity are "unavailable".
If abandoning the lineage also moves recovery successors, or its discarded work cannot be verified, the binding gains extra lines after actor= (discarded_work=unverifiable, one cascade=<lineage>@<revision> ... line per successor); a refusal for a wrong binding prints the exact one, so the human reads and approves exactly what moves.
--maintainer-authorization is exactly these final eight lines, joined by LF, with no trailing newline:
lsh.review-abandon-authorization/v2
lineage=<--lineage>
revision=<--expected-revision>
snapshot_identity=<entries[].snapshot_identity>
reason=<--reason>
captured_lens_results=<entries[].discarded_work.captured_lens_results comma-joined with "," in listed order>
findings_present=<entries[].discarded_work.findings_present>
actor=<--actor>`

func TestContractR8AbandonInputsRefusal(t *testing.T) {
	contractR8Home(t)
	head := "review abandon requires --lineage, --expected-revision, --reason, --actor, and --maintainer-authorization"
	for _, tc := range []struct {
		args []string
		cwd  string
	}{
		{nil, "."},
		{[]string{"--cwd", "/some/repo"}, "/some/repo"},
		{[]string{"--cwd", "/r", "--lineage", "l", "--expected-revision", "e", "--reason", "operator_disposition", "--actor", "a", "--maintainer-authorization", "   "}, "/r"},
	} {
		var out bytes.Buffer
		err := RunReviewAbandon(tc.args, &out)
		want := head + fmt.Sprintf(contractR8AbandonRefusalTail, tc.cwd)
		if err == nil || err.Error() != want {
			t.Fatalf("%v:\n got %v\nwant %q", tc.args, err, want)
		}
		if out.Len() != 0 {
			t.Fatalf("%v: nothing is printed, got %q", tc.args, out.String())
		}
	}
	err := RunReviewAbandon([]string{"stray"}, io.Discard)
	if err == nil || err.Error() != `unexpected review abandon argument "stray"` {
		t.Fatalf("positional: %v", err)
	}
}

func TestContractR8AbandonResolvesRootBeforeAnything(t *testing.T) {
	contractR8Home(t)
	dir := contractR8NotARepo(t)
	var out bytes.Buffer
	err := RunReviewAbandon([]string{"--cwd", dir, "--lineage", "l", "--expected-revision", "e", "--reason", "operator_disposition", "--actor", "a", "--maintainer-authorization", "x"}, &out)
	if err == nil || !strings.HasPrefix(err.Error(), "resolve review repository root: ") {
		t.Fatalf("non-repository: %v", err)
	}
	if out.Len() != 0 {
		t.Fatalf("nothing printed: %q", out.String())
	}
	if (ReviewAbandonResult{}).Operation != "" {
		t.Fatal("zero result")
	}
	payload, _ := json.Marshal(ReviewAbandonResult{Operation: "review/abandon"})
	if strings.Contains(string(payload), "cascaded") || !strings.HasPrefix(string(payload), `{"operation":"review/abandon","record":{`) {
		t.Fatalf("abandon result shape: %s", payload)
	}
}

// --- review_reclaim.go ------------------------------------------------------

func TestContractR8ReclaimRefusals(t *testing.T) {
	contractR8Home(t)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"x"}, `unexpected review reclaim argument "x"`},
		{nil, "review reclaim requires --lineage, --reason, and --actor"},
		{[]string{"--lineage", "l", "--reason", " ", "--actor", "a"}, "review reclaim requires --lineage, --reason, and --actor"},
	} {
		var out bytes.Buffer
		err := RunReviewReclaim(tc.args, &out)
		if err == nil || err.Error() != tc.want {
			t.Fatalf("%v: %v, want %q", tc.args, err, tc.want)
		}
		if out.Len() != 0 {
			t.Fatalf("%v: nothing printed, got %q", tc.args, out.String())
		}
	}
	err := RunReviewReclaim([]string{"--cwd", contractR8NotARepo(t), "--lineage", "l", "--reason", "r", "--actor", "a"}, io.Discard)
	if err == nil || !strings.HasPrefix(err.Error(), "resolve review repository root: ") {
		t.Fatalf("non-repository: %v", err)
	}
	payload, _ := json.Marshal(ReviewReclaimResult{Operation: "review/reclaim"})
	if !strings.HasPrefix(string(payload), `{"operation":"review/reclaim","record":{"schema":`) {
		t.Fatalf("reclaim result shape: %s", payload)
	}
}

// --- review_reopen_results.go -----------------------------------------------

func TestContractR8ReopenResultsRefusals(t *testing.T) {
	contractR8Home(t)
	full := []string{"--lineage", "l", "--expected-revision", "e", "--target", "t", "--reason", "r", "--actor", "a"}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"x"}, `unexpected review reopen-results argument "x"`},
		{nil, "review reopen-results requires --cwd, --lineage, --expected-revision, --target, --reason, and --actor"},
		{[]string{"--prepare", "--maintainer-authorization", "z"}, "review reopen-results requires --cwd, --lineage, --expected-revision, --target, --reason, and --actor"},
		{append(append([]string{}, full...), "--prepare", "--maintainer-authorization", "z"), "review reopen-results --prepare derives maintainer authorization and does not accept --maintainer-authorization"},
	} {
		var out bytes.Buffer
		err := RunReviewReopenResults(tc.args, &out)
		if err == nil || err.Error() != tc.want {
			t.Fatalf("%v: %v, want %q", tc.args, err, tc.want)
		}
		if out.Len() != 0 {
			t.Fatalf("%v: nothing printed, got %q", tc.args, out.String())
		}
	}
	// The mutation root is resolved before --prepare: a non-repository fails
	// with the resolver's own error, not wrapped.
	err := RunReviewReopenResults(append([]string{"--cwd", contractR8NotARepo(t), "--prepare"}, full...), io.Discard)
	if err == nil || strings.HasPrefix(err.Error(), "prepare reviewer result reopen") || strings.HasPrefix(err.Error(), "resolve review repository root") {
		t.Fatalf("non-repository: %v", err)
	}
	if ReviewResultReopenSchema != "lsh.review-result-reopen-result/v1" {
		t.Fatal(ReviewResultReopenSchema)
	}
	payload, _ := json.Marshal(ReviewResultReopenResult{Schema: ReviewResultReopenSchema, Operation: "review/reopen-results"})
	if string(payload) != `{"schema":"lsh.review-result-reopen-result/v1","operation":"review/reopen-results","prepared":false}` {
		t.Fatalf("reopen result shape: %s", payload)
	}
}

// --- review_inspect_authority.go ---------------------------------------------

func TestContractR8InspectAuthorityEmptyRepository(t *testing.T) {
	contractR8Home(t)
	repo := contractR8Repo(t)
	var out bytes.Buffer
	if err := RunReviewInspectAuthority([]string{"--cwd", repo}, &out); err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf(`{
  "schema": "lsh.review-authority-inspection/v1",
  "operation": "review/inspect-authority",
  "repository_root": %q,
  "complete": true,
  "valid": true,
  "totals": {
    "compact_entries": 0,
    "loaded_entries": 0,
    "edges": 0,
    "valid_edges": 0,
    "invalid_edges": 0,
    "entry_diagnostics": 0
  },
  "edges": [],
  "entry_diagnostics": [],
  "sanctioned_exits": []
}
`, repo)
	if out.String() != want {
		t.Fatalf("inspect-authority:\n%s\nwant:\n%s", out.String(), want)
	}
	before := contractR8Snapshot(t, filepath.Join(repo, ".git"))
	if err := RunReviewInspectAuthority([]string{"--cwd", repo}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if after := contractR8Snapshot(t, filepath.Join(repo, ".git")); !reflect.DeepEqual(before, after) {
		t.Fatal("inspect-authority must not write to the repository")
	}
}

func TestContractR8InspectAuthorityRefusals(t *testing.T) {
	contractR8Home(t)
	if err := RunReviewInspectAuthority([]string{"x"}, io.Discard); err == nil || err.Error() != `unexpected review inspect-authority argument "x"` {
		t.Fatalf("positional: %v", err)
	}
	if err := RunReviewInspectAuthority([]string{"--cwd", contractR8NotARepo(t)}, io.Discard); err == nil || !strings.HasPrefix(err.Error(), "resolve review repository root: ") {
		t.Fatalf("non-repository: %v", err)
	}
	repo := contractR8Repo(t)
	previous := inspectCompactRecoveryEdges
	t.Cleanup(func() { inspectCompactRecoveryEdges = previous })
	var seenRoot string
	inspectCompactRecoveryEdges = func(_ context.Context, root string) (reviewtransaction.CompactRecoveryInspectionReport, error) {
		seenRoot = root
		return reviewtransaction.CompactRecoveryInspectionReport{}, errors.New("boom")
	}
	var out bytes.Buffer
	err := runReviewInspectAuthority(context.Background(), []string{"--cwd", repo}, &out)
	if err == nil || err.Error() != "inspect review authority: boom" {
		t.Fatalf("inspection failure: %v", err)
	}
	if seenRoot != repo || out.Len() != 0 {
		t.Fatalf("root %q output %q", seenRoot, out.String())
	}
	if ReviewInspectAuthoritySchema != "lsh.review-authority-inspection/v1" {
		t.Fatal(ReviewInspectAuthoritySchema)
	}
}

// --- review_inspect_candidate.go ---------------------------------------------

type contractR8InspectCalls struct {
	resolved, discovered, corrected, inspected int
	operation, side                            string
	pathIndex                                  int
}

func contractR8InspectDeps(calls *contractR8InspectCalls, state reviewtransaction.CompactState) reviewInspectCandidateDeps {
	return reviewInspectCandidateDeps{
		timeout:          time.Minute,
		operationContext: context.WithTimeout,
		resolve: func(_ context.Context, cwd, handle string, binding reviewtransaction.ReviewRepositoryContextBinding) (string, error) {
			calls.resolved++
			return "/root", nil
		},
		resolveCorrected: func(context.Context, string, string, reviewtransaction.ReviewRepositoryContextBinding, string) (reviewtransaction.SnapshotBuilder, reviewtransaction.Snapshot, error) {
			calls.corrected++
			return reviewtransaction.SnapshotBuilder{Repo: "/root"}, reviewtransaction.Snapshot{}, nil
		},
		discover: func(context.Context, string, string, bool) (reviewtransaction.CompactStore, reviewtransaction.CompactRecord, error) {
			calls.discovered++
			return reviewtransaction.CompactStore{}, reviewtransaction.CompactRecord{State: state}, nil
		},
		inspect: func(_ reviewtransaction.SnapshotBuilder, _ context.Context, _ reviewtransaction.Snapshot, operation string, pathIndex int, side string) ([]byte, error) {
			calls.inspected++
			calls.operation, calls.pathIndex, calls.side = operation, pathIndex, side
			return []byte("PAYLOAD"), nil
		},
	}
}

func contractR8ReviewingState() reviewtransaction.CompactState {
	var state reviewtransaction.CompactState
	state.State = reviewtransaction.StateReviewing
	state.InitialSnapshot.Identity = "target-1"
	state.CapturePhaseRevision = "rev-1"
	state.SelectedLenses = []string{"risk", "resilience"}
	return state
}

func TestContractR8InspectCandidateValidation(t *testing.T) {
	lens := []string{"--repository-context", "ctx", "--expected-revision", "rev-1", "--lineage", "lin", "--target", "target-1", "--lens", "resilience", "--order", "1"}
	targeted := []string{"--purpose", "targeted-validation", "--repository-context", "ctx", "--expected-revision", "rev-1", "--lineage", "lin", "--target", "target-1", "--request-hash", "h"}
	with := func(base []string, extra ...string) []string { return append(append([]string{}, base...), extra...) }
	const forms = "; run `lsh review inspect-candidate --help` for the closed command forms"
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--purpose", "other"}, "review inspect-candidate purpose must be reviewing-lens or targeted-validation"},
		{with(lens, "--request-hash", "h"), "review inspect-candidate request hash is valid only for targeted validation"},
		{[]string{"--operation", "name-status"}, "review inspect-candidate requires the exact provider-issued repository context, revision, lineage, target, lens, and order" + forms},
		{with(lens[:len(lens)-2], "--operation", "name-status"), "review inspect-candidate requires the exact provider-issued repository context, revision, lineage, target, lens, and order" + forms},
		{with(lens, "--operation", "name-status", "extra"), "review inspect-candidate requires the exact provider-issued repository context, revision, lineage, target, lens, and order" + forms},
		{with(lens, "--operation", "numstat", "--side", "base"), "global candidate inspection does not accept a path index or side" + forms},
		{with(lens, "--operation", "stat"), "path candidate inspection requires only a non-negative --path-index" + forms},
		{with(lens, "--operation", "patch", "--path-index", "-1"), "path candidate inspection requires only a non-negative --path-index" + forms},
		{with(lens, "--operation", "object", "--path-index", "0", "--side", "head"), "object candidate inspection requires --path-index and --side base|candidate" + forms},
		{with(lens, "--operation", "tree"), `unknown candidate inspection operation "tree"` + forms},
		{with(lens), `unknown candidate inspection operation ""` + forms},
		{[]string{"--purpose", "targeted-validation", "--operation", "bogus"}, `unknown candidate inspection operation "bogus"` + forms},
		{[]string{"--purpose", "targeted-validation", "--operation", "name-status"}, "review inspect-candidate targeted validation requires the exact provider-issued repository context, revision, lineage, target, and request hash" + forms},
		{with(targeted, "--operation", "name-status", "--lens", "risk"), "review inspect-candidate targeted validation does not accept --lens or --order"},
		{with(targeted, "--operation", "name-status", "--order", "0"), "review inspect-candidate targeted validation does not accept --lens or --order"},
		{with(lens[:len(lens)-2], "--order", "2", "--operation", "name-status"), "candidate inspection binding does not match the current reviewing authority; refresh the exact native next_transition before retrying `lsh review inspect-candidate`"},
		{with(lens[:len(lens)-2], "--order", "0", "--operation", "name-status"), "candidate inspection binding does not match the current reviewing authority; refresh the exact native next_transition before retrying `lsh review inspect-candidate`"},
	} {
		calls := &contractR8InspectCalls{}
		payload, err := runReviewInspectCandidate(tc.args, io.Discard, contractR8InspectDeps(calls, contractR8ReviewingState()))
		if err == nil || err.Error() != tc.want {
			t.Fatalf("%v:\n got %v\nwant %q", tc.args, err, tc.want)
		}
		var preflight *reviewIntegrationPreflightError
		if !errors.As(err, &preflight) {
			t.Fatalf("%v: refusal must be a typed preflight error", tc.args)
		}
		if payload != nil || calls.inspected != 0 {
			t.Fatalf("%v: nothing inspected", tc.args)
		}
	}
}

func TestContractR8InspectCandidateSuccessAndFailures(t *testing.T) {
	lens := []string{"--repository-context", "ctx", "--expected-revision", "rev-1", "--lineage", "lin", "--target", "target-1", "--lens", "resilience", "--order", "1"}
	calls := &contractR8InspectCalls{}
	payload, err := runReviewInspectCandidate(append(append([]string{}, lens...), "--operation", "object", "--path-index", "3", "--side", "candidate"), io.Discard, contractR8InspectDeps(calls, contractR8ReviewingState()))
	if err != nil || string(payload) != "PAYLOAD" {
		t.Fatalf("success: %q %v", payload, err)
	}
	if calls.resolved != 1 || calls.discovered != 1 || calls.corrected != 0 || calls.operation != "object" || calls.pathIndex != 3 || calls.side != "candidate" {
		t.Fatalf("calls %+v", calls)
	}

	calls = &contractR8InspectCalls{}
	targeted := []string{"--purpose", "targeted-validation", "--repository-context", "ctx", "--expected-revision", "rev-1", "--lineage", "lin", "--target", "target-1", "--request-hash", "h", "--operation", "numstat"}
	if payload, err = runReviewInspectCandidate(targeted, io.Discard, contractR8InspectDeps(calls, contractR8ReviewingState())); err != nil || string(payload) != "PAYLOAD" {
		t.Fatalf("targeted: %q %v", payload, err)
	}
	if calls.corrected != 1 || calls.resolved != 0 || calls.discovered != 0 || calls.pathIndex != -1 || calls.side != "" {
		t.Fatalf("targeted calls %+v", calls)
	}

	deps := contractR8InspectDeps(&contractR8InspectCalls{}, contractR8ReviewingState())
	deps.discover = func(context.Context, string, string, bool) (reviewtransaction.CompactStore, reviewtransaction.CompactRecord, error) {
		return reviewtransaction.CompactStore{}, reviewtransaction.CompactRecord{}, errors.New("store gone")
	}
	_, err = runReviewInspectCandidate(append(append([]string{}, lens...), "--operation", "name-status"), io.Discard, deps)
	if err == nil || err.Error() != "repository_context_authority_unavailable: provider-issued review repository context operation failed; refresh the exact native next_transition before retrying `lsh review inspect-candidate`" {
		t.Fatalf("discover failure: %v", err)
	}
	if errors.Unwrap(errors.Unwrap(err)) == nil || !strings.Contains(errors.Unwrap(errors.Unwrap(err)).Error(), "store gone") {
		t.Fatalf("the authority error keeps its cause: %v", err)
	}

	deps = contractR8InspectDeps(&contractR8InspectCalls{}, contractR8ReviewingState())
	deps.inspect = func(reviewtransaction.SnapshotBuilder, context.Context, reviewtransaction.Snapshot, string, int, string) ([]byte, error) {
		return nil, errors.New("bad index")
	}
	_, err = runReviewInspectCandidate(append(append([]string{}, lens...), "--operation", "name-status"), io.Discard, deps)
	if err == nil || err.Error() != "inspect frozen candidate: bad index" {
		t.Fatalf("inspect failure: %v", err)
	}

	deps = contractR8InspectDeps(&contractR8InspectCalls{}, contractR8ReviewingState())
	deps.inspect = func(reviewtransaction.SnapshotBuilder, context.Context, reviewtransaction.Snapshot, string, int, string) ([]byte, error) {
		return nil, context.DeadlineExceeded
	}
	_, err = runReviewInspectCandidate(append(append([]string{}, lens...), "--operation", "name-status"), io.Discard, deps)
	if err == nil || err.Error() != "review inspect-candidate operation deadline exceeded: context deadline exceeded" || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("deadline: %v", err)
	}

	deps = contractR8InspectDeps(&contractR8InspectCalls{}, contractR8ReviewingState())
	deps.resolve = func(context.Context, string, string, reviewtransaction.ReviewRepositoryContextBinding) (string, error) {
		return "", fmt.Errorf("wrapped: %w", context.Canceled)
	}
	_, err = runReviewInspectCandidate(append(append([]string{}, lens...), "--operation", "name-status"), io.Discard, deps)
	if err == nil || err.Error() != "review inspect-candidate operation canceled: context canceled" {
		t.Fatalf("canceled: %v", err)
	}

	defaults := reviewInspectCandidateDependencies()
	if defaults.timeout != 25*time.Second || defaults.resolve == nil || defaults.discover == nil || defaults.inspect == nil || defaults.operationContext == nil {
		t.Fatalf("default deps %+v", defaults)
	}
	var help bytes.Buffer
	if payload, err := runReviewInspectCandidate([]string{"--help"}, &help, defaults); err != nil || payload != nil {
		t.Fatalf("help: %q %v", payload, err)
	}
	if !strings.HasPrefix(help.String(), "Usage: lsh review inspect-candidate [flags]\n\nInspect a provider-bound frozen candidate without reading mutable repository state.\n\nGlobal form: --operation name-status|numstat\nPath form: --operation stat|patch --path-index <n>\nObject form: --operation object --path-index <n> --side base|candidate\n\nFlags:\n") ||
		!strings.Contains(help.String(), "  --order <value>\n      zero-based selected lens order (default \"-1\")\n") ||
		!strings.Contains(help.String(), "  --purpose <value>\n      reviewing-lens or targeted-validation (default \"reviewing-lens\")\n") {
		t.Fatalf("inspect-candidate help:\n%s", help.String())
	}
}

// --- review_store_reset.go --------------------------------------------------

func TestContractR8StoreResetEmptyRepository(t *testing.T) {
	contractR8Home(t)
	repo := contractR8Repo(t)
	store := filepath.Join(repo, ".git", "lsh")

	var out bytes.Buffer
	if err := RunReviewStoreReset([]string{"--cwd", repo}, &out); err != nil {
		t.Fatal(err)
	}
	if want := "review store: " + store + "\n\nnothing to remove: this clone holds no review lineage state.\n\n0 settled review(s)\n"; out.String() != want {
		t.Fatalf("preview:\n%q\nwant\n%q", out.String(), want)
	}

	out.Reset()
	if err := RunReviewStoreReset([]string{"--cwd", repo, "--confirm"}, &out); err != nil {
		t.Fatal(err)
	}
	// --confirm takes the maintenance lease, whose lock file then shows up as
	// preserved in the same report.
	lease := fmt.Sprintf("  %-34s %10s  %s\n", "REVIEW-MAINTENANCE.lock", "0 B", "the advisory maintenance lease this operation itself holds; it carries no lineage state and is recreated on demand")
	if want := "review store: " + store + "\n\nnothing to remove: this clone holds no review lineage state.\n\npreserved:\n" + lease + "\n0 settled review(s)\nfreed 0 B across 0 file(s).\n"; out.String() != want {
		t.Fatalf("confirm:\n%q\nwant\n%q", out.String(), want)
	}

	out.Reset()
	if err := RunReviewStoreReset([]string{"--cwd", repo, "--json"}, &out); err != nil {
		t.Fatal(err)
	}
	var result struct {
		Schema    string          `json:"schema"`
		Operation string          `json:"operation"`
		Report    json.RawMessage `json:"report"`
	}
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatalf("json: %v\n%s", err, out.String())
	}
	if result.Schema != "lsh.review-store-reset-result/v1" || result.Operation != "review/store-reset" ||
		!strings.HasPrefix(out.String(), "{\n  \"schema\": \"lsh.review-store-reset-result/v1\",\n  \"operation\": \"review/store-reset\",\n  \"report\": {\n    \"schema\": \"lsh.review-store-reset/v1\",\n    \"operation\": \"preview\",\n") ||
		!strings.HasSuffix(out.String(), "}\n") {
		t.Fatalf("json envelope:\n%s", out.String())
	}

	if err := RunReviewStoreReset([]string{"x"}, io.Discard); err == nil || err.Error() != `unexpected review store-reset argument "x"` {
		t.Fatalf("positional: %v", err)
	}
	out.Reset()
	if err := RunReviewStoreReset([]string{"--confirm", "true"}, &out); err == nil || err.Error() != `boolean flag --confirm takes --confirm or --confirm=true, not a separate value; got "true"` {
		t.Fatalf("detached boolean: %v", err)
	}
}

func TestContractR8StoreResetRendering(t *testing.T) {
	removable := []reviewtransaction.StoreResetEntry{
		{Name: "candidate-views", Present: true, Files: 3, Bytes: 2048, Removed: true},
		{Name: "review-transactions/v1", Present: false},
		{Name: "review-transactions/v2", Present: true, Files: 12, Bytes: 5 * 1024 * 1024, Skipped: "locked"},
		{Name: "review-transactions/quarantine", Present: true, Files: 1, Bytes: 10},
	}
	report := reviewtransaction.StoreResetReport{
		Schema: "lsh.review-store-reset/v1", StoreRoot: "/r/.git/lsh",
		Removable: removable,
		Preserved: []reviewtransaction.StoreResetEntry{
			{Name: "review-mode", Present: true, Bytes: 1536, Reason: "a user preference"},
			{Name: "defect-reports", Present: false, Reason: "hidden"},
		},
		Unrecognized: []reviewtransaction.StoreResetEntry{{Name: "stray", Bytes: 3 * 1024 * 1024 * 1024}},
		InFlight: []reviewtransaction.StoreResetLineage{
			{LineageID: "zeta", State: reviewtransaction.StateReviewing},
			{LineageID: "alpha", Unreadable: "bad json"},
		},
		Settled: 2, RemovedFiles: 3, RemovedBytes: 2048, Complete: true,
	}

	var out bytes.Buffer
	if err := renderReviewStoreReset(&out, report, false, false); err != nil {
		t.Fatal(err)
	}
	preview := "review store: /r/.git/lsh\n\nwould remove:\n" +
		fmt.Sprintf("  %-34s %6d file(s)  %10s%s\n", "candidate-views", 3, "2.0 KB", "") +
		fmt.Sprintf("  %-34s %6d file(s)  %10s%s\n", "review-transactions/v2", 12, "5.0 MB", "  SKIPPED: locked") +
		fmt.Sprintf("  %-34s %6d file(s)  %10s%s\n", "review-transactions/quarantine", 1, "10 B", "") +
		"\npreserved:\n" + fmt.Sprintf("  %-34s %10s  %s\n", "review-mode", "1.5 KB", "a user preference") +
		"\nleft in place, not recognized by this command:\n" + fmt.Sprintf("  %-34s %10s\n", "stray", "3.0 GB") +
		"\n2 settled review(s), 2 still open: alpha (unreadable), zeta (reviewing)\n" +
		"nothing was removed. Re-run with --confirm to apply this. Removal is irreversible: nothing is copied aside.\n"
	if out.String() != preview {
		t.Fatalf("preview:\n%s\nwant:\n%s", out.String(), preview)
	}

	out.Reset()
	if err := renderReviewStoreReset(&out, report, false, true); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(out.String(), "2 still open: alpha (unreadable), zeta (reviewing)\nnothing was removed.\n") || !strings.Contains(out.String(), "\nwould remove:\n") {
		t.Fatalf("refused confirm:\n%s", out.String())
	}

	attempted := report
	attempted.Residue = "/r/.git/lsh/.staging"
	attempted.Complete = false
	out.Reset()
	if err := renderReviewStoreReset(&out, attempted, true, true); err != nil {
		t.Fatal(err)
	}
	want := "review store: /r/.git/lsh\n\nremoved:\n" +
		fmt.Sprintf("  %-34s %6d file(s)  %10s%s\n", "candidate-views", 3, "2.0 KB", "") +
		fmt.Sprintf("  %-34s %6d file(s)  %10s%s\n", "review-transactions/v2", 12, "5.0 MB", "  SKIPPED: locked") +
		fmt.Sprintf("  %-34s %6d file(s)  %10s%s\n", "review-transactions/quarantine", 1, "10 B", "  SKIPPED") +
		"\npreserved:\n" + fmt.Sprintf("  %-34s %10s  %s\n", "review-mode", "1.5 KB", "a user preference") +
		"\nleft in place, not recognized by this command:\n" + fmt.Sprintf("  %-34s %10s\n", "stray", "3.0 GB") +
		"\n2 settled review(s), 2 removed while still open: alpha (unreadable), zeta (reviewing)\n" +
		"freed 2.0 KB across 3 file(s).\n" +
		"staging directory /r/.git/lsh/.staging still exists; the bytes it holds are not reclaimed.\n" +
		"this reset was incomplete; nothing above marked SKIPPED was removed.\n"
	if out.String() != want {
		t.Fatalf("attempted:\n%s\nwant:\n%s", out.String(), want)
	}

	attempted.UnrestoredAdminDirs = []reviewtransaction.StoreResetUnrestoredAdminDir{{Original: "/r/.git/worktrees/a", Staged: "/r/.git/lsh/.staging/a"}}
	out.Reset()
	if err := renderReviewStoreReset(&out, attempted, true, true); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(out.String(), "not reclaimed.\n"+
		"this reset was incomplete, and it did not leave everything it skipped untouched.\n"+
		"these worktree administrative directories were moved aside for a SKIPPED category and could not be put back:\n"+
		"  /r/.git/worktrees/a\n    now at /r/.git/lsh/.staging/a\n"+
		"move each one back to its original path before using those candidate views again.\n") {
		t.Fatalf("unrestored admin dirs:\n%s", out.String())
	}

	// Size rendering boundaries.
	for size, want := range map[int64]string{0: "0 B", 1023: "1023 B", 1024: "1.0 KB", 1024*1024 - 1: "1024.0 KB", 1 << 40: "1.0 TB", 1 << 50: "1024.0 TB"} {
		got := &bytes.Buffer{}
		_ = renderReviewStoreReset(got, reviewtransaction.StoreResetReport{Unrecognized: []reviewtransaction.StoreResetEntry{{Name: "n", Bytes: size}}}, false, false)
		if !strings.Contains(got.String(), fmt.Sprintf("  %-34s %10s\n", "n", want)) {
			t.Fatalf("size %d: %q, want %q", size, got.String(), want)
		}
	}
}

// --- review_repair.go -------------------------------------------------------

func TestContractR8RepairPreflightEmptyRepository(t *testing.T) {
	contractR8Home(t)
	repo := contractR8Repo(t)
	before := contractR8Snapshot(t, repo)
	var out bytes.Buffer
	if err := runReviewRepair(context.Background(), []string{"--preflight", "--cwd", repo}, &out); err != nil {
		t.Fatal(err)
	}
	want := `{
  "schema": "lsh.review-integration.repair/v2",
  "contract": "lsh.review-integration/v2",
  "operation": "review.repair",
  "mode": "preflight",
  "assessment": {
    "schema": "lsh.review-authority-repair-assessment/v1",
    "status": "unsupported",
    "counts": {
      "lineages": 0,
      "compact_lineages": 0,
      "legacy_lineages": 0,
      "events": 0,
      "bytes": 0,
      "eligible_candidates": 0,
      "unsupported_lineages": 0,
      "conflicts": 0
    },
    "supported_operations": [
      "review/complete-fix",
      "review/validate-fix"
    ],
    "authorization_schema": "lsh.review-repair-authorization/v1"
  },
  "required_inputs": []
}
`
	if out.String() != want {
		t.Fatalf("preflight:\n%s\nwant:\n%s", out.String(), want)
	}
	if after := contractR8Snapshot(t, repo); !reflect.DeepEqual(before, after) {
		t.Fatal("preflight must not write to the repository")
	}
}

func TestContractR8RepairRefusals(t *testing.T) {
	contractR8Home(t)
	repo := contractR8Repo(t)
	const preflightHint = "run `lsh review repair --preflight`"
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"x"}, "review repair received an unexpected positional argument"},
		{[]string{"--contract", "v9"}, `unsupported review integration contract "v9"; retry with lsh review capabilities --contract lsh.review-integration/v2`},
		{[]string{"--lineage", "Bad"}, "review repair lineage is invalid"},
		{[]string{"--predecessor-lineage", "a"}, "review repair exact selector requires --predecessor-lineage --predecessor-revision --successor-lineage --successor-revision; " + preflightHint + " to obtain one"},
		{[]string{"--successor-lineage", "a"}, "review repair historical selector requires --successor-lineage --successor-revision; " + preflightHint + " to obtain one"},
		{[]string{"--successor-revision", " "}, "review repair historical selector requires --successor-lineage --successor-revision; " + preflightHint + " to obtain one"},
		{[]string{"--cwd", repo}, "review repair executes only a leaf authority disposition plan; " + preflightHint + " and re-run with the --plan-digest and --inventory-revision it returns"},
		{[]string{"--cwd", repo, "--actor", "a", "--reason", "r"}, "review repair executes only a leaf authority disposition plan; " + preflightHint + " and re-run with the --plan-digest and --inventory-revision it returns"},
		{[]string{"--cwd", repo, "--plan-digest", "d"}, "review repair leaf authority disposition execution requires --plan-digest --inventory-revision --actor --reason --authorization; " + preflightHint + " first to obtain --plan-digest and --inventory-revision"},
		{[]string{"--cwd", repo, "--successor-lineage", "a", "--successor-revision", "b"}, "review repair exact selector requires --plan-digest --inventory-revision --actor --reason --authorization; " + preflightHint + " with the selector first"},
		{[]string{"--cwd", repo, "--preflight", "--actor", "a"}, "review repair --preflight does not accept execution inputs"},
		{[]string{"--cwd", repo, "--preflight", "--authorization", "z"}, "review repair --preflight does not accept execution inputs"},
	} {
		var out bytes.Buffer
		err := runReviewRepair(context.Background(), tc.args, &out)
		if err == nil || err.Error() != tc.want {
			t.Fatalf("%v:\n got %v\nwant %q", tc.args, err, tc.want)
		}
		var preflight *reviewIntegrationPreflightError
		if !errors.As(err, &preflight) {
			t.Fatalf("%v: refusal must be a typed preflight error (%T)", tc.args, err)
		}
		if out.Len() != 0 {
			t.Fatalf("%v: nothing printed, got %q", tc.args, out.String())
		}
	}
	err := runReviewRepair(context.Background(), []string{"--preflight", "--cwd", contractR8NotARepo(t)}, io.Discard)
	if err == nil || !strings.HasPrefix(err.Error(), "review repair could not resolve repository authority: ") {
		t.Fatalf("non-repository: %v", err)
	}
	var preflight *reviewIntegrationPreflightError
	if errors.As(err, &preflight) {
		t.Fatal("a root failure is not a preflight refusal")
	}
}

func TestContractR8RepairResultValidate(t *testing.T) {
	assessment := reviewtransaction.AuthorityRepairAssessment{}
	base := newReviewRepairPreflightResult(assessment)
	if base.Schema != "lsh.review-integration.repair/v2" || base.Contract != "lsh.review-integration/v2" || base.Operation != "review.repair" ||
		base.Mode != ReviewRepairModePreflight || base.Continuation != "" || base.RequiredInputs == nil || len(base.RequiredInputs) != 0 {
		t.Fatalf("preflight result %+v", base)
	}
	truncated := newReviewRepairPreflightResult(reviewtransaction.AuthorityRepairAssessment{Status: "truncated"})
	if truncated.Continuation != "this authority store exceeds the bounded repair assessment, so nothing was classified here; classify every entry with `lsh review inspect-authority`" ||
		reviewRepairTruncatedContinuation != truncated.Continuation+"" {
		t.Fatalf("truncated continuation %q", truncated.Continuation)
	}
	if ReviewIntegrationRepairSchemaIDV2 != "https://lsh.dev/contracts/review-integration/v2/schemas/repair.schema.json" ||
		string(ReviewRepairModeExecute) != "execute" || string(ReviewRepairModePreflight) != "preflight" {
		t.Fatal("repair constants")
	}

	bad := base
	bad.Operation = "review/repair"
	if err := bad.Validate(); err == nil || err.Error() != "review repair result identity is invalid" {
		t.Fatalf("identity: %v", err)
	}
	bad = base
	bad.Continuation = "x"
	if err := bad.Validate(); err == nil || !strings.HasPrefix(err.Error(), "review repair assessment: ") {
		// The empty assessment does not validate; that is checked first.
		t.Fatalf("assessment first: %v", err)
	}

	sha := "sha256:" + strings.Repeat("a", 64)
	execution := ReviewRepairResult{Schema: base.Schema, Contract: base.Contract, Operation: base.Operation, Mode: "sideways"}
	if err := execution.Validate(); err == nil || !strings.HasPrefix(err.Error(), "review repair assessment: ") {
		t.Fatalf("assessment validated before mode: %v", err)
	}
	payload, _ := json.Marshal(ReviewRepairResult{Mode: ReviewRepairModeExecute, DispositionExecution: &ReviewRepairDispositionExecution{Schema: "s", Status: "committed", LineageID: "l", PlanDigest: sha, AuthorityInventoryRevision: sha, AnomalyClass: "c", AuthorizationSHA256: sha}})
	for _, fragment := range []string{
		`{"schema":"","contract":"","operation":"","mode":"execute","assessment":{`,
		`"required_inputs":null,"disposition_execution":{"schema":"s","status":"committed","lineage_id":"l","plan_digest":"` + sha,
		`"anomaly_class":"c","authorization_sha256":"` + sha + `"}}`,
	} {
		if !strings.Contains(string(payload), fragment) {
			t.Fatalf("repair result JSON missing %s:\n%s", fragment, payload)
		}
	}
	inputs, _ := json.Marshal(ReviewRepairDispositionProviderInputs{PlanDigest: "p", AuthorityInventoryRevision: "r"})
	if string(inputs) != `{"plan_digest":"p","authority_inventory_revision":"r"}` {
		t.Fatalf("provider inputs: %s", inputs)
	}
}

// --- review_schema.go -------------------------------------------------------

func TestContractR8SchemaCommand(t *testing.T) {
	names := "capture-result-dry-run, intended-untracked-selection, refuter, reviewer, validator"
	for _, args := range [][]string{nil, {"a", "b"}, {"--help", "x"}} {
		err := RunReviewSchema(args, io.Discard)
		if err == nil || err.Error() != "review schema requires exactly one of: "+names {
			t.Fatalf("%v: %v", args, err)
		}
	}
	if err := RunReviewSchema([]string{"bogus"}, io.Discard); err == nil || err.Error() != `unknown review schema "bogus"; accepted names are: `+names {
		t.Fatalf("unknown: %v", err)
	}
	for _, flagName := range []string{"--help", "-h"} {
		var out bytes.Buffer
		if err := RunReviewSchema([]string{flagName}, &out); err != nil {
			t.Fatal(err)
		}
		if want := "Usage: lsh review schema <name>\n\nEmit one input schema, with a working example where the schema carries one.\n\nAccepted names: " + names + "\n"; out.String() != want {
			t.Fatalf("help %q", out.String())
		}
	}

	var out bytes.Buffer
	if err := RunReviewSchema([]string{"capture-result-dry-run"}, &out); err != nil {
		t.Fatal(err)
	}
	published, err := os.ReadFile(filepath.Join("..", "..", "contracts", "review-integration", "v2", "schemas", "capture-result-dry-run.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var got, want any
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(published, &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("dry-run schema differs from the published file:\n%s", out.String())
	}
	if !strings.HasPrefix(out.String(), "{\n  \"$defs\": {\n    \"sha256\": {\n      \"pattern\": \"^sha256:[0-9a-f]{64}$\",\n      \"type\": \"string\"\n    }\n  },\n  \"$id\": ") || !strings.HasSuffix(out.String(), "}\n") {
		t.Fatalf("schema output is re-encoded with sorted keys and two-space indent:\n%s", out.String())
	}

	for name, id := range map[string]string{
		"reviewer":                     "",
		"refuter":                      "https://lsh.dev/schema/review/refuter/v1",
		"validator":                    "https://lsh.dev/schema/review/validator/v1",
		"intended-untracked-selection": "",
	} {
		out.Reset()
		if err := RunReviewSchema([]string{name}, &out); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var document map[string]any
		if err := json.Unmarshal(out.Bytes(), &document); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if id != "" && document["$id"] != id {
			t.Fatalf("%s: $id %v", name, document["$id"])
		}
		if strings.ContainsAny(out.String(), "<>&") {
			t.Fatalf("%s: <, > and & are escaped by the encoder", name)
		}
	}
}

// --- review_asset_provenance.go ---------------------------------------------

func TestContractR8ManagedAssetProvenance(t *testing.T) {
	home := contractR8Home(t)
	contractR8UseHome(t, home)
	embedded, err := managedAssetDigest()
	if err != nil || !validReviewCapabilitySHA256(embedded) || embedded != strings.ToLower(embedded) {
		t.Fatalf("embedded digest %q %v", embedded, err)
	}

	// No state, empty digest, unreadable state and a matching digest all pass.
	for name, body := range map[string]string{
		"no state":        "",
		"no digest":       `{"installed_agents":["claude-code"]}`,
		"corrupt state":   `{not json`,
		"matching digest": fmt.Sprintf(`{"managed_asset_digest":%q}`, embedded),
	} {
		if body != "" {
			contractR8WriteState(t, home, body)
		} else {
			_ = os.RemoveAll(filepath.Join(home, ".lsh"))
		}
		provenance := checkManagedReviewerAssets()
		if provenance.stale() || provenance.staleAssetIdentities() != nil {
			t.Fatalf("%s: unexpectedly stale %+v", name, provenance)
		}
		if err := authorizeManagedReviewerAssets(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	contractR8WriteState(t, home, fmt.Sprintf(`{"managed_asset_digest":%q}`, embedded))
	if provenance := checkManagedReviewerAssets(); !provenance.diagnosed || provenance.installedDigest != embedded || provenance.expectedDigest != embedded {
		t.Fatalf("matching provenance %+v", provenance)
	}

	// A recorded digest that differs in any byte, letter case included, is stale.
	for _, recorded := range []string{contractR8StaleDigest, strings.ToUpper(embedded), "not-a-digest"} {
		contractR8WriteState(t, home, fmt.Sprintf(`{"managed_asset_digest":%q}`, recorded))
		provenance := checkManagedReviewerAssets()
		if !provenance.stale() || !reflect.DeepEqual(provenance.staleAssetIdentities(), []string{recorded}) {
			t.Fatalf("%q: provenance %+v", recorded, provenance)
		}
		err := authorizeManagedReviewerAssets()
		want := fmt.Sprintf("managed reviewer assets are outdated; run `lsh sync` (recorded digest %s, this binary embeds %s)", recorded, embedded)
		if err == nil || err.Error() != want {
			t.Fatalf("%q: %v\nwant %q", recorded, err, want)
		}
		var preflight *reviewIntegrationPreflightError
		if !errors.As(err, &preflight) || preflight.reason == nil || preflight.reason.Code != "managed_assets_outdated" ||
			preflight.continuation == nil || preflight.continuation.Operation != "sync" || preflight.continuation.Agent != "" ||
			!strings.HasSuffix(preflight.continuation.Command, " sync") || !reflect.DeepEqual(preflight.continuation.StaleAssets, []string{recorded}) {
			t.Fatalf("%q: typed refusal %+v", recorded, preflight)
		}
		plain := withPlainReviewContinuation(fmt.Errorf("resolve review repository root: %w", err))
		if plain.Error() != "resolve review repository root: "+want+"; continue with: "+preflight.continuation.Command || !errors.As(plain, &preflight) {
			t.Fatalf("plain continuation: %v", plain)
		}
	}
	if managedAssetProvenanceRefusal != "managed reviewer assets are outdated; run `lsh sync`" {
		t.Fatal(managedAssetProvenanceRefusal)
	}

	// The refusal wording for unknown digests.
	if got := (managedAssetProvenance{diagnosed: true}).refusal().Error(); got != "managed reviewer assets are outdated; run `lsh sync` (recorded digest unknown, this binary embeds an underivable digest)" {
		t.Fatalf("unknown digests: %q", got)
	}
	if (managedAssetProvenance{diagnosed: true, installedDigest: "x"}).stale() != true || (managedAssetProvenance{installedDigest: "x"}).stale() {
		t.Fatal("stale requires a diagnosis and an underivable expected digest counts as stale")
	}
	if ids := (managedAssetProvenance{diagnosed: true, expectedDigest: "e"}).staleAssetIdentities(); ids != nil {
		t.Fatalf("an unknown installed digest names no identity: %v", ids)
	}

	// An unresolvable home is not diagnosed.
	osUserHomeDir = func() (string, error) { return "", errors.New("no home") }
	if provenance := checkManagedReviewerAssets(); provenance.diagnosed || authorizeManagedReviewerAssets() != nil {
		t.Fatalf("no home: %+v", provenance)
	}

	// withPlainReviewContinuation leaves other errors untouched.
	other := errors.New("other")
	if withPlainReviewContinuation(other) != other {
		t.Fatal("a non-preflight error is returned unchanged")
	}
	bare := reviewPreflightError(errors.New("bare"))
	if withPlainReviewContinuation(bare) != bare {
		t.Fatal("a preflight error without a continuation is returned unchanged")
	}
}

func TestContractR8ManagedAssetStateFollowsLSHHome(t *testing.T) {
	home := contractR8Home(t)
	contractR8UseHome(t, home)
	relocated := t.TempDir()
	t.Setenv("LSH_HOME", relocated)
	if err := os.WriteFile(filepath.Join(relocated, "state.json"), []byte(fmt.Sprintf(`{"managed_asset_digest":%q}`, contractR8StaleDigest)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := authorizeManagedReviewerAssets(); err == nil || !strings.HasPrefix(err.Error(), "managed reviewer assets are outdated") {
		t.Fatalf("state under LSH_HOME must be read: %v", err)
	}
}

func TestContractR8StaleAssetsRefuseAuthorityVerbsWithoutWriting(t *testing.T) {
	home := contractR8Home(t)
	contractR8UseHome(t, home)
	contractR8WriteState(t, home, fmt.Sprintf(`{"managed_asset_digest":%q}`, contractR8StaleDigest))
	repo := contractR8Repo(t)
	before := contractR8Snapshot(t, repo)

	var out bytes.Buffer
	err := RunReviewAbandon([]string{"--cwd", repo, "--lineage", "l", "--expected-revision", "e", "--reason", "operator_disposition", "--actor", "a", "--maintainer-authorization", "x"}, &out)
	if err == nil || !strings.HasPrefix(err.Error(), "resolve review repository root: managed reviewer assets are outdated; run `lsh sync` (recorded digest "+contractR8StaleDigest+", this binary embeds sha256:") ||
		!strings.Contains(err.Error(), "); continue with: ") || !strings.HasSuffix(err.Error(), " sync") {
		t.Fatalf("abandon: %v", err)
	}
	if out.Len() != 0 {
		t.Fatalf("abandon printed %q", out.String())
	}

	err = RunReviewReclaim([]string{"--cwd", repo, "--lineage", "l", "--reason", "r", "--actor", "a"}, &out)
	if err == nil || !strings.HasPrefix(err.Error(), "resolve review repository root: managed reviewer assets are outdated") || strings.Contains(err.Error(), "continue with") {
		t.Fatalf("reclaim: %v", err)
	}
	err = runReviewRepair(context.Background(), []string{"--cwd", repo}, &out)
	if err == nil || !strings.HasPrefix(err.Error(), "managed reviewer assets are outdated") {
		t.Fatalf("repair execution: %v", err)
	}
	if err := runReviewRepair(context.Background(), []string{"--cwd", repo, "--preflight"}, io.Discard); err != nil {
		t.Fatalf("repair preflight is not gated by managed assets: %v", err)
	}
	if out.Len() != 0 {
		t.Fatalf("refusals print nothing: %q", out.String())
	}
	if after := contractR8Snapshot(t, repo); !reflect.DeepEqual(before, after) {
		t.Fatal("refused verbs must leave the repository unchanged")
	}
}
