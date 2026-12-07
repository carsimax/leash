package main

// Contract tests for bench unit B8 (spec: docs/specs/go/bench-b8.md): the
// leaf journeys for local gate base advance, provider capture retry,
// repository context opacity, reviewed supersets, staged delivery and issues
// 2906, 2031, 3565 and 3587. Product invocations run against a scripted shell
// stand-in, so no lsh binary is needed; fixtures run real git (with local
// bare remotes) in a fresh sandbox.

import (
	"encoding/json"
	"errors"
	"fmt"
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

type contractB8Reply struct {
	stdout, stderr string
	code           int
	// sh is shell code the stand-in runs in its working directory before it
	// prints its reply.
	sh string
}

type contractB8Harness struct {
	run *journeyRun
	bin string
}

// contractB8NewHarness builds a journeyRun whose binary is a shell script that
// answers the n-th process start with replies[n-1] and records its working
// directory. An unscripted start exits 97 with "unscripted" on stderr.
func contractB8NewHarness(t *testing.T, replies ...contractB8Reply) *contractB8Harness {
	t.Helper()
	root := contractB8RealPath(t, t.TempDir())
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
		"[ -f \"$d/sh-$n\" ] && . \"$d/sh-$n\"\n" +
		"cat \"$d/out-$n\"\ncat \"$d/err-$n\" >&2\n" +
		"exit $(cat \"$d/code-$n\")\n"
	if err := os.WriteFile(filepath.Join(bin, "lsh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	for index, reply := range replies {
		n := strconv.Itoa(index + 1)
		files := map[string]string{"out-" + n: reply.stdout, "err-" + n: reply.stderr, "code-" + n: strconv.Itoa(reply.code)}
		if reply.sh != "" {
			files["sh-"+n] = reply.sh + "\n"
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
	return &contractB8Harness{run: &journeyRun{sandbox: sandbox, accumulator: newAccumulator()}, bin: bin}
}

// calls returns the argv of every counted invocation, in order.
func (h *contractB8Harness) calls() [][]string {
	out := [][]string{}
	for _, record := range h.run.accumulator.records {
		out = append(out, record.Args)
	}
	return out
}

func (h *contractB8Harness) modelRuns() []bool {
	out := []bool{}
	for _, record := range h.run.accumulator.records {
		out = append(out, record.ModelRun)
	}
	return out
}

func (h *contractB8Harness) cwdOf(t *testing.T, n int) string {
	t.Helper()
	return strings.TrimSpace(contractB8ReadFile(t, filepath.Join(h.bin, "cwd-"+strconv.Itoa(n))))
}

func contractB8RealPath(t *testing.T, path string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

func contractB8Argv(parts ...string) []string { return parts }

func contractB8EqualCalls(t *testing.T, h *contractB8Harness, want ...[]string) {
	t.Helper()
	got := h.calls()
	if len(want) == 0 {
		want = [][]string{}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("invocations:\n got %q\nwant %q", got, want)
	}
}

func contractB8ErrText(err error) string {
	if err == nil {
		return "<nil>"
	}
	return err.Error()
}

func contractB8WantErr(t *testing.T, err error, want string) {
	t.Helper()
	if got := contractB8ErrText(err); got != want {
		t.Fatalf("error:\n got %q\nwant %q", got, want)
	}
}

func contractB8WantErrPrefix(t *testing.T, err error, prefix string) {
	t.Helper()
	if got := contractB8ErrText(err); !strings.HasPrefix(got, prefix) {
		t.Fatalf("error:\n got %q\nwant prefix %q", got, prefix)
	}
}

func contractB8ReadFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func contractB8Journey(t *testing.T, journeys []Journey, id string) Journey {
	t.Helper()
	for _, journey := range journeys {
		if journey.ID == id {
			return journey
		}
	}
	t.Fatalf("journey %s not found", id)
	return Journey{}
}

// contractB8Sandbox is a real sandbox laid out by B2's newSandbox under a
// resolved root.
func contractB8Sandbox(t *testing.T, binary string) *Sandbox {
	t.Helper()
	sandbox, err := newSandbox(binary, contractB8RealPath(t, t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	return sandbox
}

// contractB8Git runs git for the test itself, isolated from the user's and the
// system's configuration.
func contractB8Git(t *testing.T, sandbox *Sandbox, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "HOME="+sandbox.Home, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_TRACE=")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v in %s: %v", args, dir, err)
	}
	return strings.TrimRight(string(out), "\n")
}

// contractB8FuncName names a top-level function value, or "closure".
func contractB8FuncName(f any) string {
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

// contractB8JSON marshals a test document.
func contractB8JSON(t *testing.T, value any) string {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

type contractB8Obj = map[string]any

// contractB8Args renders name/value pairs as transition arguments.
func contractB8Args(pairs ...string) []any {
	out := []any{}
	for index := 0; index+1 < len(pairs); index += 2 {
		out = append(out, contractB8Obj{"name": pairs[index], "value": pairs[index+1]})
	}
	return out
}

// contractB8ExecuteStatus is a STATUS envelope whose next transition is an
// execute of operation with the printed command and arguments.
func contractB8ExecuteStatus(t *testing.T, operation, command string, extra contractB8Obj, pairs ...string) string {
	t.Helper()
	doc := contractB8Obj{"next_transition": contractB8Obj{"kind": "execute", "execute": contractB8Obj{
		"operation": operation, "command": command, "arguments": contractB8Args(pairs...)}}}
	for key, value := range extra {
		doc[key] = value
	}
	return contractB8JSON(t, doc)
}

// contractB8CollectStatus is a STATUS envelope whose next transition collects
// one reviewer_result input bound by the given argument pairs.
func contractB8CollectStatus(t *testing.T, subject string, extra contractB8Obj, pairs ...string) string {
	t.Helper()
	doc := contractB8Obj{"next_transition": contractB8Obj{"kind": "collect", "collect": contractB8Obj{"inputs": []any{
		contractB8Obj{"name": "reviewer_result", "arguments": contractB8Args(pairs...), "artifact_subject": contractB8Obj{"subject_hash": subject}},
	}}}}
	for key, value := range extra {
		doc[key] = value
	}
	return contractB8JSON(t, doc)
}

func contractB8Gate(t *testing.T, allowed bool, result, lineage string) contractB8Reply {
	t.Helper()
	return contractB8Reply{stdout: contractB8JSON(t, contractB8Obj{"result": result, "allowed": allowed, "context": contractB8Obj{"lineage_id": lineage}})}
}

// ---------------------------------------------------------------------------
// Constants, capabilities, types and the live corpus
// ---------------------------------------------------------------------------

func TestContractB8Constants(t *testing.T) {
	for _, c := range [][2]string{
		{approvedBaseDiffLocalMergeJourneyID, "j86-approved-base-diff-local-parent-merge-preserves-approved-receipt"},
		{approvedBaseDiffLocalMergeLineage, "approved-base-diff-local-merge"},
		{approvedBaseDiffLocalMergePath, "internal/auth/session.go"},
		{approvedBaseDiffLocalMergeAdvance, "docs/parent-advance.md"},
		{reviewedSupersetJourneyID, "j82-reviewed-superset-pre-push-allows-unpublished-subset"},
		{reviewedSupersetMovingBaseJourneyID, "j83-pre-pr-moving-advertised-base-binds-merge-base"},
		{reviewedSupersetLineage, "reviewed-superset-pre-push"},
		{reviewedSupersetPathA, "docs/reviewed-a.md"},
		{reviewedSupersetPathB, "docs/reviewed-b.md"},
		{reviewedSupersetBaseAdvancePath, "docs/disjoint-base-advance.md"},
		{stagedDeliveryLineage, "staged-validation-terminal-burn"},
		{providerCaptureRetryLineage, "compiled-provider-capture-retry"},
		{issue2031EscalatedPredecessor, "issue-2031-escalated-predecessor"},
		{issue3587Lineage, "issue-3587-last-event-closure"},
	} {
		if c[0] != c[1] {
			t.Errorf("constant = %q, want %q", c[0], c[1])
		}
	}
	if !reflect.DeepEqual(stagedDeliveryPaths, []string{"docs/alpha.md", "docs/bravo.md"}) {
		t.Fatalf("stagedDeliveryPaths = %q", stagedDeliveryPaths)
	}
}

func TestContractB8Capabilities(t *testing.T) {
	cases := []struct {
		name string
		got  *Capability
		verb string
		flag []string
	}{
		{"reviewedSupersetFinalizeCapability", reviewedSupersetFinalizeCapability, "review finalize", []string{"--cwd", "--lineage"}},
		{"providerCaptureRetryStatusCapability", providerCaptureRetryStatusCapability, "review status", []string{"--cwd", "--contract", "--agent", "--lineage", "--next-transition"}},
		{"providerCaptureRetryCapability", providerCaptureRetryCapability, "review capture-result", []string{"--agent", "--repository-context", "--expected-revision", "--lineage", "--target", "--lens", "--order"}},
		{"finalizeActionEligibilityPreflightCapability", finalizeActionEligibilityPreflightCapability, "review finalize", []string{"--action-eligibility", "--next-transition", "--contract", "--cwd"}},
	}
	for _, c := range cases {
		if c.got == nil || strings.Join(c.got.Verb, " ") != c.verb || !reflect.DeepEqual(c.got.Flags, c.flag) || c.got.Probe != nil {
			t.Errorf("%s = %+v, want verb %q flags %q and no probe", c.name, c.got, c.verb, c.flag)
		}
	}
}

// TestContractB8Types pins the JSON shape of the unit's decode types: field
// order, tags and nullability.
func TestContractB8Types(t *testing.T) {
	for _, c := range []struct {
		value any
		want  string
	}{
		{reviewedSupersetStatus{}, `{"authority":null,"receipt":{"status":"","identity":""},"projection":{"base_tree":"","current_candidate_tree":"","paths_digest":"","paths":null}}`},
		{repositoryContextReference{}, `{"capability":"","handle":"","revision":"","target_identity":""}`},
		{repositoryContextStart{}, `{"lineage_id":"","repository_context":{"capability":"","handle":"","revision":"","target_identity":""}}`},
		{repositoryContextStatus{}, `{"authority":{"lineage_id":"","revision":""},"target_identity":"","repository_context":null}`},
	} {
		if got := contractB8JSON(t, c.value); got != c.want {
			t.Errorf("%T JSON = %s, want %s", c.value, got, c.want)
		}
	}
	var status reviewedSupersetStatus
	if err := json.Unmarshal([]byte(`{"authority":{"lineage_id":"l","state":"approved"}}`), &status); err != nil ||
		status.Authority == nil || status.Authority.LineageID != "l" || status.Authority.State != "approved" {
		t.Fatalf("reviewedSupersetStatus authority = %+v, %v", status.Authority, err)
	}
}

// TestContractB8LiveJourneys pins which of the unit's journeys survive B6's
// retirement map into Journeys(), in Journeys() order.
func TestContractB8LiveJourneys(t *testing.T) {
	mine := map[string]bool{}
	for _, constructor := range contractB8Constructors() {
		for _, journey := range constructor.journeys {
			mine[journey.ID] = true
		}
	}
	got := []string{}
	for _, journey := range Journeys() {
		if mine[journey.ID] {
			got = append(got, journey.ID+" "+string(journey.Review))
		}
	}
	want := []string{
		"j89-staged-validation-is-informational-and-unmanaged opted-in",
		"j3565-skill-registry-dot-cwd untouched",
		"j104-repository-context-survives-fresh-process opted-in",
		"j105-compiled-provider-capture-retries-same-binding opted-in",
		"j114-last-reviewer-capture-closes-and-burns opted-in",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("live B8 journeys:\n got %q\nwant %q", got, want)
	}
	for _, retired := range []string{
		"j82-reviewed-superset-pre-push-allows-unpublished-subset",
		"j83-pre-pr-moving-advertised-base-binds-merge-base",
		"j86-approved-base-diff-local-parent-merge-preserves-approved-receipt",
		"j94-escalated-changed-scope-negotiates-recovery",
		"j99-issue-2906-finalize-missing-contract",
	} {
		if _, ok := retiredAtomicJourneyReplacements[retired]; !ok {
			t.Errorf("%s is no longer retired", retired)
		}
	}
}

// ---------------------------------------------------------------------------
// Journey declarations
// ---------------------------------------------------------------------------

type contractB8Constructor struct {
	name     string
	journeys []Journey
}

// contractB8Constructors lists the unit's constructors in Journeys() order.
func contractB8Constructors() []contractB8Constructor {
	return []contractB8Constructor{
		{"localGateBaseAdvanceJourneys", localGateBaseAdvanceJourneys()},
		{"issue2031Journeys", issue2031Journeys()},
		{"reviewedSupersetJourneys", reviewedSupersetJourneys()},
		{"stagedDeliveryJourneys", stagedDeliveryJourneys()},
		{"issue2906Journeys", issue2906Journeys()},
		{"issue3565Journeys", issue3565Journeys()},
		{"repositoryContextJourneys", repositoryContextJourneys()},
		{"providerCaptureRetryJourneys", providerCaptureRetryJourneys()},
		{"issue3587Journeys", issue3587Journeys()},
	}
}

type contractB8JourneyDecl struct {
	Constructor, ID, Review, Title, Source string
	Steps                                  []string
}

// contractB8DescribeSteps renders each step as
// "name | requires verb [flags] | argv | markers", evaluating Args for Repo
// /R and Scratch approved-base-diff-local-merge-b1=B1. Markers name the
// top-level function a Fixture, Composite or After references ("closure"
// when it is built inline or by a factory).
func contractB8DescribeSteps(journey Journey) []string {
	sandbox := &Sandbox{Repo: "/R", Lineage: "L", Scratch: map[string]string{"approved-base-diff-local-merge-b1": "B1"}}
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
			markers += " fixture=" + contractB8FuncName(step.Fixture)
		}
		if step.Composite != nil {
			markers += " composite=" + contractB8FuncName(step.Composite)
		}
		if step.After != nil {
			markers += " after=" + contractB8FuncName(step.After)
		}
		if step.AbortOnBlock || step.ByDesign != nil || step.Stdin != "" || step.Skip != nil || step.DeadEnd || step.ModelRun {
			markers += " OTHER"
		}
		out = append(out, fmt.Sprintf("%s | %s | %s |%s", step.Name, requires, args, markers))
	}
	return out
}

const (
	contractB8StatusCap   = "review status [--next-transition --contract --cwd]"
	contractB8CaptureCap  = "review capture-result [--lineage --target --expected-revision --lens --order --input]"
	contractB8ValidateCap = "review validate [--cwd --gate]"
	contractB8StartNamed  = "review start [--cwd --lineage]"
)

var contractB8Declarations = []contractB8JourneyDecl{
	{"localGateBaseAdvanceJourneys", "j86-approved-base-diff-local-parent-merge-preserves-approved-receipt", "opted-in",
		"An approved base-diff receipt survives a disjoint local parent merge",
		"issue #2388: explicit base-ref preserves the approved B0-to-C0 receipt when a disjoint B0-to-B1 parent advance is merged into C0",
		[]string{
			"fixture: local bare origin, B0, and committed high-risk child C0 on P | - | - | fixture=approvedBaseDiffLocalMergeFixture",
			"negotiate and execute committed base-diff START against B0 | " + contractB8StatusCap + " | - | composite=startApprovedBaseDiffLocalMerge",
			"capture every selected high-risk lens | " + contractB8CaptureCap + " | - | composite=captureApprovedBaseDiffLocalMergeLenses",
			"finalize captured lens results | review finalize [--cwd --captured-results] | review finalize --lineage approved-base-diff-local-merge --captured-results=true --cwd /R |",
			"finalize requests evidence | review finalize [--cwd] | review finalize --lineage approved-base-diff-local-merge --cwd /R |",
			"capture final evidence | review capture-evidence [--lineage --target --expected-revision --input] | - | composite=captureApprovedBaseDiffLocalMergeEvidence",
			"finalize the approved receipt | review finalize [--cwd --captured-evidence] | review finalize --lineage approved-base-diff-local-merge --captured-evidence=true --cwd /R |",
			"prove the approved receipt is bound to B0, C0, and P | " + contractB8StatusCap + " | - | composite=proveApprovedBaseDiffLocalMergeReceipt",
			"fixture: sibling advances origin/main to B1 and local no-commit merge proves B1-to-M | - | - | fixture=advanceParentDisjointlyAndStageMerge",
			"pre-commit allows the explicit B1 staged target | " + contractB8ValidateCap + " | review validate --gate pre-commit --lineage approved-base-diff-local-merge --base-ref B1 --cwd /R | after=requireReviewedSupersetPrePushAllow",
			"fixture: commit the proven merge tree M | - | - | fixture=closure",
			"STATUS keeps the approved receipt and prints pre-push validation | " + contractB8StatusCap + " | - | composite=executeApprovedBaseDiffLocalMergePrePush",
		}},
	{"issue2031Journeys", "j94-escalated-changed-scope-negotiates-recovery", "opted-in",
		"Escalated changed target: expanded scope negotiates recovery authorization",
		"issue #2031: changed-target recovery must precede delivery-scope matching",
		[]string{
			"fixture: repository | - | - | fixture=baseRepo",
			"fixture: stage high-risk candidate | - | - | fixture=stageAuthCode",
			"start high-risk review | " + contractB8StartNamed + " | review start --lineage issue-2031-escalated-predecessor --cwd /R |",
			"capture every review lens | " + contractB8CaptureCap + " | - | composite=captureAllLenses",
			"finalize captured review results | review finalize [--cwd --captured-results] | review finalize --lineage issue-2031-escalated-predecessor --captured-results=true --cwd /R |",
			"finalize failed verification | review finalize [--cwd --evidence --failed] | - | composite=finalizeAsFailedVerification",
			"fixture: change candidate bytes and delivery scope | - | - | fixture=stageIssue2031RecoveryTarget",
			"negotiate and execute escalated recovery authorization | " + contractB8StatusCap + " | - | composite=negotiateIssue2031Recovery",
		}},
	{"reviewedSupersetJourneys", "j82-reviewed-superset-pre-push-allows-unpublished-subset", "opted-in",
		"Approved full receipt: pre-push allows the unpublished reviewed subset",
		"#2127 ratified content-addressed authorization: an outgoing subset of the exact approved candidate remains authorized",
		[]string{
			"fixture: feature tracks origin and commits reviewed paths A and B | - | - | fixture=reviewedSupersetFixture",
			"negotiate and execute review start for the full candidate against main | " + contractB8StatusCap + " | - | composite=startReviewedSupersetBaseDiff",
			"review finalize the full candidate | review finalize [--cwd --lineage] | review finalize --lineage reviewed-superset-pre-push --cwd /R |",
			"native status proves the approved receipt covers the exact full candidate and paths A and B | " + contractB8StatusCap + " | - | composite=proveReviewedSupersetReceipt",
			"fixture: publish only reviewed prefix A and prove B remains unpublished | - | - | fixture=publishReviewedPrefix",
			"pre-push allows the one-path unpublished subset B | " + contractB8ValidateCap + " | review validate --gate pre-push --cwd /R | after=requireReviewedSupersetPrePushAllow",
		}},
	{"reviewedSupersetJourneys", "j83-pre-pr-moving-advertised-base-binds-merge-base", "opted-in",
		"Approved feature receipt: pre-PR binds the merge-base after advertised main advances",
		"#2127 R2 ratified content proof: an advertised ref is a publication boundary, while the unique merge-base binds candidate comparison",
		[]string{
			"fixture: feature tracks origin and commits reviewed paths A and B | - | - | fixture=reviewedSupersetFixture",
			"negotiate and execute review start for the full feature candidate | " + contractB8StatusCap + " | - | composite=startReviewedSupersetBaseDiff",
			"review finalize the full feature candidate | review finalize [--cwd --lineage] | review finalize --lineage reviewed-superset-pre-push --cwd /R |",
			"fixture: sibling clone advances advertised main on a disjoint path and feature fetches it | - | - | fixture=advanceReviewedSupersetAdvertisedMain",
			"negotiated pre-PR STATUS executes its exact printed validation for origin/main | " + contractB8StatusCap + " | - | composite=executeReviewedSupersetMovingBaseTransition",
			"unqualified pre-PR validation against origin/main allows the approved feature candidate | " + contractB8ValidateCap + " | review validate --gate pre-pr --base-ref origin/main --cwd /R | after=requireReviewedSupersetPrePRAllow",
		}},
	{"stagedDeliveryJourneys", "j89-staged-validation-is-informational-and-unmanaged", "opted-in",
		"#3587: staged validation is informational and unmanaged after the terminal burn",
		"#3587 replaces staged receipt reuse with a terminal event; no staged validation authorizes delivery",
		[]string{
			"fixture: repository | - | - | fixture=baseRepo",
			"fixture: add a second tracked delivery path | - | - | fixture=prepareWorkspaceDeliveryBaseline",
			"fixture: two-path workspace candidate staged | - | - | fixture=stageWorkspaceDeliveryCandidate",
			"review the staged workspace candidate; zero lenses expose acknowledgement at START before burn | " + contractB8StartNamed + " | review start --lineage staged-validation-terminal-burn --cwd /R |",
			"the zero-lens terminal event leaves no staged authority | " + contractB8StatusCap + " | - | composite=closure",
			"fixture: empty index after the terminal burn | - | - | fixture=unstageWorkspaceDeliveryCandidate",
			"empty index pre-commit validation remains informational and unmanaged | " + contractB8ValidateCap + " | review validate --gate pre-commit --cwd /R | after=closure",
			"fixture: only one formerly reviewed path staged | - | - | fixture=stageWorkspaceDeliverySubset",
			"partial index pre-commit validation remains informational and unmanaged | " + contractB8ValidateCap + " | review validate --gate pre-commit --cwd /R | after=closure",
			"fixture: a different two-path index | - | - | fixture=stageDifferentWorkspaceDeliveryCandidate",
			"different index pre-commit validation remains informational and unmanaged | " + contractB8ValidateCap + " | review validate --gate pre-commit --cwd /R | after=closure",
		}},
	{"issue2906Journeys", "j99-issue-2906-finalize-missing-contract", "opted-in",
		"FINALIZE action outputs without a contract are preflight refusals",
		"#2906: missing FINALIZE --contract is input validation, not an unknown outcome",
		[]string{
			"fixture: repo | - | - | fixture=baseRepo",
			"action eligibility and next transition require a contract | review finalize [--action-eligibility --next-transition --contract --cwd] | - | composite=assertIssue2906MissingContractPreflight",
		}},
	{"issue3565Journeys", "j3565-skill-registry-dot-cwd", "untouched",
		"#3565: skill-registry list and refresh honor literal dot cwd",
		"https://github.com/Gentleman-Programming/gentle-ai/issues/3565",
		[]string{
			"fixture: git project with a project-local skill | - | - | fixture=issue3565ProjectSkillFixture",
			"list --json --cwd . reports the project skill as project-scoped | - | skill-registry list --json --cwd . | after=issue3565VerifyListDot",
			"refresh --cwd . writes the project registry instead of filesystem-root skip | - | skill-registry refresh --cwd . | after=issue3565VerifyRefreshDot",
		}},
	{"repositoryContextJourneys", "j104-repository-context-survives-fresh-process", "opted-in",
		"#3797: opaque rctx2 digest preserves target, repository/worktree, and subject integrity across fresh START and STATUS processes",
		"issue #3797: active rctx2 is an opaque authority-derived digest across fresh processes, carrying no filesystem path; rctx1 locators remain historical read-only only",
		[]string{
			"fixture: repository | - | - | fixture=baseRepo",
			"fixture: staged ordinary-code candidate | - | - | fixture=stageOrdinaryCode",
			"drive fresh START, exact active-lineage STATUS retries, and foreign-handle refusal | review status [--cwd --contract --agent --lineage --next-transition --untracked-scope --expected-untracked-inventory --intended-untracked] | - | composite=driveRepositoryContextFreshProcesses",
		}},
	{"providerCaptureRetryJourneys", "j105-compiled-provider-capture-retries-same-binding", "opted-in",
		"Compiled provider capture retries the same pending binding after a transport failure",
		"issue #3138: Go owns provider capture binding and retry lifecycle",
		[]string{
			"fixture: isolated Claude provider fake | - | - | fixture=providerCaptureRetryFixture",
			"fixture: stage candidate | - | - | fixture=stageWaveCandidate",
			"negotiate and start the Claude provider review | review status [--cwd --contract --agent --lineage --next-transition] | - | composite=startProviderCaptureRetry",
			"failed provider capture preserves the exact pending binding and its retry closes | review capture-result [--agent --repository-context --expected-revision --lineage --target --lens --order] | - | composite=retryProviderCapture",
			"the final provider capture awaits exact acknowledgement before it burns the completed lineage | " + contractB8StatusCap + " | - | composite=closure",
		}},
	{"issue3587Journeys", "j114-last-reviewer-capture-closes-and-burns", "opted-in",
		"The last admitted reviewer capture closes a clean 4R review with pending acknowledgement",
		"issue #3797: FINALIZE is not a public phase; exact acknowledgement is the only approved terminal continuation",
		[]string{
			"fixture: repository | - | - | fixture=baseRepo",
			"fixture: staged high-risk candidate | - | - | fixture=stageAuthCode",
			"start exact high-risk lineage | " + contractB8StartNamed + " | review start --lineage issue-3587-last-event-closure --cwd /R |",
			"capture every lens; the final capture reduces and emits acknowledgement | " + contractB8CaptureCap + " | - | composite=captureIssue3587LensesAndClose",
			"no review authority survives the exact acknowledgement | " + contractB8StatusCap + " | - | composite=closure",
		}},
}

// TestContractB8JourneyDeclarations pins every journey of the unit's nine
// constructors (retired ones included) field by field, in Journeys() order,
// with every Args builder evaluated.
func TestContractB8JourneyDeclarations(t *testing.T) {
	got := []contractB8JourneyDecl{}
	for _, constructor := range contractB8Constructors() {
		for _, journey := range constructor.journeys {
			got = append(got, contractB8JourneyDecl{constructor.name, journey.ID, string(journey.Review), journey.Title, journey.Source, contractB8DescribeSteps(journey)})
		}
	}
	if len(got) != len(contractB8Declarations) {
		t.Fatalf("got %d journeys, want %d", len(got), len(contractB8Declarations))
	}
	for index := range got {
		if !reflect.DeepEqual(got[index], contractB8Declarations[index]) {
			t.Errorf("journey %d:\n got %#v\nwant %#v", index, got[index], contractB8Declarations[index])
		}
	}
	first := reviewedSupersetJourneys()
	first[0].ID = "mutated"
	if reviewedSupersetJourneys()[0].ID != reviewedSupersetJourneyID {
		t.Fatal("reviewedSupersetJourneys shares its slice between calls")
	}
	// The B1-bound gate argv reads Scratch when the step runs, not when the
	// journey is built.
	gate := contractB8Journey(t, localGateBaseAdvanceJourneys(), approvedBaseDiffLocalMergeJourneyID).Steps[9].Args
	argv, err := gate(&Sandbox{Repo: "/x", Scratch: map[string]string{}})
	if err != nil || !reflect.DeepEqual(argv, []string{"review", "validate", "--gate", "pre-commit", "--lineage", approvedBaseDiffLocalMergeLineage, "--base-ref", "", "--cwd", "/x"}) {
		t.Fatalf("gate argv without B1 = %q, %v", argv, err)
	}
	if argv, err := approvedBaseDiffLocalMergeGateArgs("pre-push")(&Sandbox{Repo: "/y", Scratch: map[string]string{"approved-base-diff-local-merge-b1": "b1"}}); err != nil ||
		!reflect.DeepEqual(argv, []string{"review", "validate", "--gate", "pre-push", "--lineage", approvedBaseDiffLocalMergeLineage, "--base-ref", "b1", "--cwd", "/y"}) {
		t.Fatalf("approvedBaseDiffLocalMergeGateArgs(pre-push) = %q, %v", argv, err)
	}
	for _, build := range []func(*Sandbox) ([]string, error){issue3565ListDotArgs, issue3565RefreshDotArgs} {
		if _, err := build(nil); err != nil {
			t.Fatalf("dot-cwd argv builder needs a sandbox: %v", err)
		}
	}
}

// ---------------------------------------------------------------------------
// Fixtures against real git and local bare remotes
// ---------------------------------------------------------------------------

func contractB8ScratchKeys(sandbox *Sandbox) []string {
	keys := []string{}
	for key := range sandbox.Scratch {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// TestContractB8LocalMergeFixtures runs j86's fixtures in order: B0 and the
// committed high-risk child C0, the sibling's disjoint advance B1 pushed to
// the bare origin, the staged no-commit merge M, and its commit.
func TestContractB8LocalMergeFixtures(t *testing.T) {
	sandbox := contractB8Sandbox(t, "/nonexistent/lsh")
	if err := approvedBaseDiffLocalMergeFixture(sandbox); err != nil {
		t.Fatal(err)
	}
	repo := sandbox.Repo
	git := func(dir string, args ...string) string { return contractB8Git(t, sandbox, dir, args...) }
	key := func(name string) string { return sandbox.Scratch["approved-base-diff-local-merge-"+name] }
	if sandbox.Remote != filepath.Join(sandbox.Home, "demo-remote.git") {
		t.Fatalf("Remote = %q", sandbox.Remote)
	}
	if got := git(repo, "log", "--format=%s"); got != "reviewed high-risk delivery\ninitial" {
		t.Fatalf("log = %q", got)
	}
	if key("b0") != git(repo, "rev-parse", "HEAD~1") || key("b0-tree") != git(repo, "rev-parse", "HEAD~1^{tree}") ||
		key("c0") != git(repo, "rev-parse", "HEAD") || key("c0-tree") != git(repo, "rev-parse", "HEAD^{tree}") {
		t.Fatalf("Scratch = %v", sandbox.Scratch)
	}
	if git(sandbox.Remote, "rev-parse", "main") != key("b0") || git(repo, "status", "--porcelain") != "" {
		t.Fatal("origin/main must stay at B0 with a clean tree")
	}
	if got := git(repo, "diff", "--name-only", "HEAD~1", "HEAD"); got != approvedBaseDiffLocalMergePath {
		t.Fatalf("C0 paths = %q", got)
	}

	if err := advanceParentDisjointlyAndStageMerge(sandbox); err != nil {
		t.Fatal(err)
	}
	sibling := filepath.Join(sandbox.Root, "parent-advance")
	if git(sibling, "log", "-1", "--format=%s|%ae|%an") != "advance parent|bench@example.invalid|Bench" ||
		contractB8ReadFile(t, filepath.Join(sibling, approvedBaseDiffLocalMergeAdvance)) != "# parent advance\n" {
		t.Fatal("sibling advance differs")
	}
	if git(sibling, "rev-parse", "--abbrev-ref", "HEAD") != "main" {
		t.Fatal("sibling is not on main")
	}
	b1 := git(sandbox.Remote, "rev-parse", "main")
	if key("b1") != b1 || git(repo, "rev-parse", "MERGE_HEAD") != b1 || git(repo, "rev-parse", "HEAD") != key("c0") {
		t.Fatalf("B1 = %q, Scratch = %v", b1, sandbox.Scratch)
	}
	if key("m") != git(repo, "write-tree") || git(repo, "status", "--porcelain") != "A  docs/parent-advance.md" {
		t.Fatal("staged merge M differs")
	}
	if key("patch") != git(repo, "diff", "--binary", "--full-index", "--no-ext-diff", key("b0"), key("c0"), "--") ||
		!strings.HasPrefix(key("patch"), "diff --git a/internal/auth/session.go b/internal/auth/session.go\n") {
		t.Fatalf("patch = %q", key("patch"))
	}
	want := []string{"approved-base-diff-local-merge-b0", "approved-base-diff-local-merge-b0-tree", "approved-base-diff-local-merge-b1",
		"approved-base-diff-local-merge-c0", "approved-base-diff-local-merge-c0-tree", "approved-base-diff-local-merge-m", "approved-base-diff-local-merge-patch"}
	if got := contractB8ScratchKeys(sandbox); !reflect.DeepEqual(got, want) {
		t.Fatalf("Scratch keys = %q", got)
	}

	commit := contractB8Journey(t, localGateBaseAdvanceJourneys(), approvedBaseDiffLocalMergeJourneyID).Steps[10].Fixture
	if err := commit(sandbox); err != nil {
		t.Fatal(err)
	}
	if git(repo, "log", "-1", "--format=%s|%P") != "merge disjoint parent advance|"+key("c0")+" "+b1 || git(repo, "rev-parse", "HEAD^{tree}") != key("m") {
		t.Fatal("committed merge differs")
	}

	// The HEAD proof runs after the sibling has already pushed.
	sandbox = contractB8Sandbox(t, "/nonexistent/lsh")
	if err := approvedBaseDiffLocalMergeFixture(sandbox); err != nil {
		t.Fatal(err)
	}
	head := sandbox.Scratch["approved-base-diff-local-merge-c0"]
	sandbox.Scratch["approved-base-diff-local-merge-c0"] = "bogus"
	contractB8WantErr(t, advanceParentDisjointlyAndStageMerge(sandbox), `HEAD before merge = "`+head+`", want C0 "bogus"`)
	if contractB8Git(t, sandbox, sandbox.Remote, "log", "-1", "--format=%s", "main") != "advance parent" {
		t.Fatal("the sibling push precedes the HEAD proof")
	}
}

// TestContractB8ReviewedSupersetFixtures runs j82's topology (feature tracks
// origin/feature, A then B committed, prefix A published) and j83's sibling
// advance of the advertised main.
func TestContractB8ReviewedSupersetFixtures(t *testing.T) {
	sandbox := contractB8Sandbox(t, "/nonexistent/lsh")
	if err := reviewedSupersetFixture(sandbox); err != nil {
		t.Fatal(err)
	}
	repo := sandbox.Repo
	git := func(dir string, args ...string) string { return contractB8Git(t, sandbox, dir, args...) }
	if git(repo, "rev-parse", "--abbrev-ref", "HEAD") != "feature" || git(repo, "rev-parse", "--abbrev-ref", "@{upstream}") != "origin/feature" {
		t.Fatal("feature does not track origin/feature")
	}
	if got := git(repo, "log", "--format=%s"); got != "docs: reviewed B\ndocs: reviewed A\ninitial" {
		t.Fatalf("log = %q", got)
	}
	if contractB8ReadFile(t, filepath.Join(repo, reviewedSupersetPathA)) != "# reviewed A\n\nFirst reviewed path.\n" ||
		contractB8ReadFile(t, filepath.Join(repo, reviewedSupersetPathB)) != "# reviewed B\n\nSecond reviewed path.\n" {
		t.Fatal("reviewed path content differs")
	}
	base := git(repo, "rev-parse", "HEAD~2")
	want := map[string]string{
		"reviewed-superset-base":      base,
		"reviewed-superset-base-tree": git(repo, "rev-parse", "HEAD~2^{tree}"),
		"reviewed-superset-prefix":    git(repo, "rev-parse", "HEAD~1"),
		"reviewed-superset-tree":      git(repo, "rev-parse", "HEAD^{tree}"),
	}
	if !reflect.DeepEqual(sandbox.Scratch, want) {
		t.Fatalf("Scratch = %v, want %v", sandbox.Scratch, want)
	}
	if git(sandbox.Remote, "rev-parse", "feature") != base || git(sandbox.Remote, "rev-parse", "main") != base {
		t.Fatal("origin feature and main must both start at the base")
	}

	if err := publishReviewedPrefix(sandbox); err != nil {
		t.Fatal(err)
	}
	if git(sandbox.Remote, "rev-parse", "feature") != want["reviewed-superset-prefix"] {
		t.Fatal("origin/feature is not the reviewed prefix")
	}
	if sandbox.Scratch["reviewed-superset-head-tree"] != want["reviewed-superset-tree"] || sandbox.Scratch["reviewed-superset-outgoing-paths"] != reviewedSupersetPathB || len(sandbox.Scratch) != 6 {
		t.Fatalf("Scratch after publication = %v", sandbox.Scratch)
	}

	sandbox = contractB8Sandbox(t, "/nonexistent/lsh")
	if err := reviewedSupersetFixture(sandbox); err != nil {
		t.Fatal(err)
	}
	head := contractB8Git(t, sandbox, sandbox.Repo, "rev-parse", "HEAD")
	if err := advanceReviewedSupersetAdvertisedMain(sandbox); err != nil {
		t.Fatal(err)
	}
	sibling := filepath.Join(sandbox.Root, "main-advance")
	if contractB8Git(t, sandbox, sibling, "log", "-1", "--format=%s|%ae|%an") != "docs: advance main|bench@example.invalid|Bench" ||
		contractB8ReadFile(t, filepath.Join(sibling, reviewedSupersetBaseAdvancePath)) != "# Disjoint base advance\n" {
		t.Fatal("sibling advance differs")
	}
	if contractB8Git(t, sandbox, sandbox.Repo, "rev-parse", "origin/main") != contractB8Git(t, sandbox, sandbox.Remote, "rev-parse", "main") ||
		contractB8Git(t, sandbox, sandbox.Repo, "rev-parse", "HEAD") != head || len(sandbox.Scratch) != 4 {
		t.Fatal("the feature candidate must stay untouched while origin/main advances")
	}

	// Proof failures.
	sandbox = contractB8Sandbox(t, "/nonexistent/lsh")
	if err := reviewedSupersetFixture(sandbox); err != nil {
		t.Fatal(err)
	}
	sandbox.Scratch["reviewed-superset-prefix"] = contractB8Git(t, sandbox, sandbox.Repo, "rev-parse", "HEAD")
	contractB8WantErrPrefix(t, publishReviewedPrefix(sandbox), "reviewed-prefix publication proof failed: head="+sandbox.Scratch["reviewed-superset-prefix"]+" prefix=")
	if _, ok := sandbox.Scratch["reviewed-superset-head-tree"]; ok {
		t.Fatal("a failed proof records no head tree")
	}
	sandbox = contractB8Sandbox(t, "/nonexistent/lsh")
	if err := reviewedSupersetFixture(sandbox); err != nil {
		t.Fatal(err)
	}
	sandbox.Scratch["reviewed-superset-base"] = sandbox.Scratch["reviewed-superset-prefix"]
	contractB8WantErr(t, advanceReviewedSupersetAdvertisedMain(sandbox),
		`advertised main paths = "docs/disjoint-base-advance.md\ndocs/reviewed-a.md", want "docs/disjoint-base-advance.md"`)
}

// TestContractB8StagedDeliveryFixtures runs j89's index sequence.
func TestContractB8StagedDeliveryFixtures(t *testing.T) {
	sandbox := contractB8Sandbox(t, "/nonexistent/lsh")
	repo := sandbox.Repo
	git := func(args ...string) string { return contractB8Git(t, sandbox, repo, args...) }
	steps := []struct {
		fixture        func(*Sandbox) error
		status, staged string
		alpha, index   string
	}{
		{baseRepo, "", "", "", ""},
		{prepareWorkspaceDeliveryBaseline, "", "", "baseline alpha\n", "baseline alpha\n"},
		{stageWorkspaceDeliveryCandidate, "M  docs/alpha.md\nM  docs/bravo.md", "docs/alpha.md\ndocs/bravo.md", "# Alpha\n", "# Alpha\n"},
		{unstageWorkspaceDeliveryCandidate, " M docs/alpha.md\n M docs/bravo.md", "", "# Alpha\n", "baseline alpha\n"},
		{stageWorkspaceDeliverySubset, "M  docs/alpha.md\n M docs/bravo.md", "docs/alpha.md", "# Alpha\n", "# Alpha\n"},
		{stageDifferentWorkspaceDeliveryCandidate, "MM docs/alpha.md\nM  docs/bravo.md", "docs/alpha.md\ndocs/bravo.md", "# Alpha\n", "# different index\n"},
	}
	for index, step := range steps {
		if err := step.fixture(sandbox); err != nil {
			t.Fatalf("step %d: %v", index, err)
		}
		if got := git("status", "--porcelain"); got != step.status {
			t.Fatalf("step %d status = %q, want %q", index, got, step.status)
		}
		if got := git("diff", "--cached", "--name-only"); got != step.staged {
			t.Fatalf("step %d staged = %q", index, got)
		}
		if index == 0 {
			continue
		}
		if contractB8ReadFile(t, filepath.Join(repo, "docs", "alpha.md")) != step.alpha || git("show", ":docs/alpha.md")+"\n" != step.index {
			t.Fatalf("step %d alpha content differs", index)
		}
	}
	if git("log", "--format=%s") != "fixture: add tracked delivery baseline\ninitial" || git("show", "HEAD:docs/bravo.md") != "baseline bravo" ||
		contractB8ReadFile(t, filepath.Join(repo, "docs", "bravo.md")) != "# Bravo\n" {
		t.Fatal("baseline commit differs")
	}

	// The staged-path proof names what it found.
	sandbox = contractB8Sandbox(t, "/nonexistent/lsh")
	if err := baseRepo(sandbox); err != nil {
		t.Fatal(err)
	}
	if err := prepareWorkspaceDeliveryBaseline(sandbox); err != nil {
		t.Fatal(err)
	}
	if err := sandbox.write(filepath.Join(sandbox.Repo, "docs", "zeta.md"), "z\n"); err != nil {
		t.Fatal(err)
	}
	contractB8Git(t, sandbox, sandbox.Repo, "add", "docs/zeta.md")
	contractB8WantErr(t, stageWorkspaceDeliveryCandidate(sandbox), `staged workspace candidate paths = "docs/alpha.md\ndocs/bravo.md\ndocs/zeta.md", <nil>`)
}

const contractB8ProviderScript = `#!/bin/sh
set -eu
prompt="$0.prompt"
attempts="$0.attempts"
cat > "$prompt"
attempt=0
if [ -f "$attempts" ]; then attempt=$(cat "$attempts"); fi
attempt=$((attempt + 1))
printf '%s\n' "$attempt" > "$attempts"
if [ "$attempt" -eq 1 ]; then exit 1; fi
subject=$(sed -n 's/.*"subject_hash":"\([^"]*\)".*/\1/p' "$prompt" | head -n 1)
test -n "$subject"
printf '{"subject_hash":"%s","inspection":{"status":"completed","paths":["candidate.go"]},"findings":[],"evidence":["inspected the complete frozen candidate"]}\n' "$subject"
`

// TestContractB8ProviderFixture pins the fake Claude launcher j105 puts first
// on PATH and runs it: the first attempt fails, later ones answer the first
// subject_hash in their prompt.
func TestContractB8ProviderFixture(t *testing.T) {
	sandbox := contractB8Sandbox(t, "/nonexistent/lsh")
	if err := providerCaptureRetryFixture(sandbox); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(sandbox.Root, "provider-bin")
	launcher := filepath.Join(bin, "claude")
	if sandbox.PathOverride != bin || !reflect.DeepEqual(sandbox.Scratch, map[string]string{"provider-capture-attempts": launcher + ".attempts"}) {
		t.Fatalf("PathOverride = %q, Scratch = %v", sandbox.PathOverride, sandbox.Scratch)
	}
	if contractB8ReadFile(t, launcher) != contractB8ProviderScript {
		t.Fatal("launcher script differs")
	}
	if info, err := os.Stat(launcher); err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("launcher mode = %v, %v", info.Mode(), err)
	}
	if contractB8Git(t, sandbox, sandbox.Repo, "log", "--format=%s") != "initial" {
		t.Fatal("the fixture starts from baseRepo")
	}
	invoke := func(stdin string) (string, error) {
		cmd := exec.Command(launcher)
		cmd.Stdin = strings.NewReader(stdin)
		out, err := cmd.Output()
		return string(out), err
	}
	if out, err := invoke(`{"subject_hash":"first"}`); err == nil || out != "" || contractB8ReadFile(t, launcher+".attempts") != "1\n" {
		t.Fatalf("attempt 1 = %q, %v", out, err)
	}
	out, err := invoke("noise\n{\"x\":1,\"subject_hash\":\"abc123\",\"y\":2}\n{\"subject_hash\":\"later\"}\n")
	if err != nil || out != `{"subject_hash":"abc123","inspection":{"status":"completed","paths":["candidate.go"]},"findings":[],"evidence":["inspected the complete frozen candidate"]}`+"\n" {
		t.Fatalf("attempt 2 = %q, %v", out, err)
	}
	if contractB8ReadFile(t, launcher+".prompt") != "noise\n{\"x\":1,\"subject_hash\":\"abc123\",\"y\":2}\n{\"subject_hash\":\"later\"}\n" {
		t.Fatal("the prompt is saved beside the launcher")
	}
	// The sed pattern is greedy: on one line the last subject_hash wins.
	if out, err := invoke(`{"subject_hash":"a","x":{"subject_hash":"b"}}`); err != nil || !strings.HasPrefix(out, `{"subject_hash":"b",`) {
		t.Fatalf("attempt 3 = %q, %v", out, err)
	}
	if out, err := invoke("no subject"); err == nil || out != "" || contractB8ReadFile(t, launcher+".attempts") != "4\n" {
		t.Fatalf("attempt without a subject = %q, %v", out, err)
	}
}

func TestContractB8SmallFixtures(t *testing.T) {
	sandbox := contractB8Sandbox(t, "/nonexistent/lsh")
	for _, fixture := range []func(*Sandbox) error{baseRepo, stageAuthCode, stageIssue2031RecoveryTarget} {
		if err := fixture(sandbox); err != nil {
			t.Fatal(err)
		}
	}
	if got := contractB8Git(t, sandbox, sandbox.Repo, "status", "--porcelain"); got != "A  docs/recovery.md\nA  internal/auth/session.go" {
		t.Fatalf("2031 index = %q", got)
	}
	if contractB8ReadFile(t, filepath.Join(sandbox.Repo, "internal", "auth", "session.go")) != "package auth\n\nfunc CheckToken(token string) bool {\n\treturn len(token) >= 16\n}\n" ||
		contractB8ReadFile(t, filepath.Join(sandbox.Repo, "docs", "recovery.md")) != "# Recovery scope\n" {
		t.Fatal("2031 recovery target content differs")
	}

	sandbox = contractB8Sandbox(t, "/nonexistent/lsh")
	if err := issue3565ProjectSkillFixture(sandbox); err != nil {
		t.Fatal(err)
	}
	if contractB8ReadFile(t, filepath.Join(sandbox.Repo, "skills", "project-local", "SKILL.md")) !=
		"---\nname: project-local\ndescription: project skill visible from literal dot cwd\n---\n\nUse the project skill.\n" {
		t.Fatal("SKILL.md content differs")
	}
	if got := contractB8Git(t, sandbox, sandbox.Repo, "status", "--porcelain"); got != "?? skills/" {
		t.Fatalf("the project skill stays untracked: %q", got)
	}
}

// ---------------------------------------------------------------------------
// j86 and j82/j83: base-diff START, receipt proofs and gate checks
// ---------------------------------------------------------------------------

func contractB8StatusArgv(repo string, selectors ...string) []string {
	return append([]string{"review", "status", "--cwd", repo, "--contract", reviewContractV2, "--next-transition"}, selectors...)
}

func TestContractB8StartApprovedBaseDiffLocalMerge(t *testing.T) {
	const command = "lsh review start --lineage approved-base-diff-local-merge --base-ref B0"
	start := func(t *testing.T, replies ...contractB8Reply) (*contractB8Harness, error) {
		h := contractB8NewHarness(t, replies...)
		h.run.sandbox.Scratch["approved-base-diff-local-merge-b0"] = "B0"
		return h, startApprovedBaseDiffLocalMerge(h.run)
	}
	execute := contractB8Reply{stdout: contractB8ExecuteStatus(t, "review.start", command, nil)}
	h, err := start(t, execute, contractB8Reply{stdout: `{"lineage_id":"approved-base-diff-local-merge","store_revision":"r1"}`})
	if err != nil {
		t.Fatal(err)
	}
	repo := h.run.sandbox.Repo
	contractB8EqualCalls(t, h, contractB8StatusArgv(repo, "--lineage", approvedBaseDiffLocalMergeLineage, "--base-ref", "B0"),
		contractB8Argv("review", "start", "--lineage", "approved-base-diff-local-merge", "--base-ref", "B0"))
	if h.run.sandbox.Lineage != approvedBaseDiffLocalMergeLineage || h.run.sandbox.Revision != "r1" || !reflect.DeepEqual(h.modelRuns(), []bool{false, false}) {
		t.Fatalf("remembered %q/%q, model runs %v", h.run.sandbox.Lineage, h.run.sandbox.Revision, h.modelRuns())
	}

	_, err = start(t, contractB8Reply{stdout: contractB8ExecuteStatus(t, "review.validate", command, nil)})
	contractB8WantErrPrefix(t, err, "committed base-diff START transition = {Kind:execute ")
	_, err = start(t, execute, contractB8Reply{stderr: "boom\nmore", code: 3})
	contractB8WantErr(t, err, "committed base-diff START exited 3: boom")
	_, err = start(t, execute, contractB8Reply{stdout: `{"lineage_id":"other"}`})
	contractB8WantErr(t, err, `START lineage = "other", want "approved-base-diff-local-merge"`)
	_, err = start(t, contractB8Reply{stdout: "{"})
	contractB8WantErr(t, err, "parse review status: unexpected end of JSON input (stderr: )")
}

func TestContractB8LocalMergeLensAndEvidenceSelectors(t *testing.T) {
	stop := contractB8Reply{stdout: `{"next_transition":{"kind":"stop"}}`}
	for _, composite := range []func(*journeyRun) error{captureApprovedBaseDiffLocalMergeLenses, captureApprovedBaseDiffLocalMergeEvidence} {
		h := contractB8NewHarness(t, stop)
		h.run.sandbox.Scratch["approved-base-diff-local-merge-b0"] = "B0"
		if err := composite(h.run); err != nil {
			t.Fatal(err)
		}
		contractB8EqualCalls(t, h, contractB8StatusArgv(h.run.sandbox.Repo, "--lineage", approvedBaseDiffLocalMergeLineage, "--base-ref", "B0"))
	}
}

func contractB8Receipt(t *testing.T, lineage, state, baseTree, candidateTree string, paths ...string) string {
	t.Helper()
	return contractB8JSON(t, contractB8Obj{
		"authority":  contractB8Obj{"lineage_id": lineage, "state": state},
		"receipt":    contractB8Obj{"status": "present", "identity": "receipt-1"},
		"projection": contractB8Obj{"base_tree": baseTree, "current_candidate_tree": candidateTree, "paths_digest": "digest", "paths": paths},
	})
}

func TestContractB8ProveApprovedBaseDiffLocalMergeReceipt(t *testing.T) {
	prove := func(t *testing.T, reply contractB8Reply) (*contractB8Harness, error) {
		h := contractB8NewHarness(t, reply)
		for key, value := range map[string]string{"b0": "B0", "b0-tree": "T0", "c0-tree": "TC"} {
			h.run.sandbox.Scratch["approved-base-diff-local-merge-"+key] = value
		}
		return h, proveApprovedBaseDiffLocalMergeReceipt(h.run)
	}
	h, err := prove(t, contractB8Reply{stdout: "\n" + contractB8Receipt(t, approvedBaseDiffLocalMergeLineage, "approved", "T0", "TC", approvedBaseDiffLocalMergePath) + "\n"})
	if err != nil {
		t.Fatal(err)
	}
	contractB8EqualCalls(t, h, contractB8Argv("review", "status", "--contract", reviewContractV2, "--next-transition",
		"--lineage", approvedBaseDiffLocalMergeLineage, "--base-ref", "B0", "--cwd", h.run.sandbox.Repo))
	for _, reply := range []contractB8Reply{
		{stdout: contractB8Receipt(t, approvedBaseDiffLocalMergeLineage, "approved", "T0", "TC", approvedBaseDiffLocalMergePath), code: 1},
		{stdout: contractB8Receipt(t, approvedBaseDiffLocalMergeLineage, "reviewing", "T0", "TC", approvedBaseDiffLocalMergePath)},
		{stdout: contractB8Receipt(t, approvedBaseDiffLocalMergeLineage, "approved", "T0", "TC", approvedBaseDiffLocalMergePath, "docs/x.md")},
		{stdout: `{"receipt":{"status":"present","identity":"i"}}`},
	} {
		_, err := prove(t, reply)
		contractB8WantErrPrefix(t, err, fmt.Sprintf("approved B0/C0/P receipt was not proven: exit=%d status=", reply.code))
	}
	_, err = prove(t, contractB8Reply{stdout: "nope", stderr: "why\nnot"})
	contractB8WantErr(t, err, "approved B0/C0/P receipt was not proven: exit=0 status={Authority:<nil> Receipt:{Status: Identity:} Projection:{BaseTree: CurrentCandidateTree: PathsDigest: Paths:[]}} stderr=why")
}

func TestContractB8ExecuteApprovedBaseDiffLocalMergePrePush(t *testing.T) {
	const command = "lsh review validate --gate pre-push --lineage approved-base-diff-local-merge"
	run := func(t *testing.T, replies ...contractB8Reply) (*contractB8Harness, error) {
		h := contractB8NewHarness(t, replies...)
		h.run.sandbox.Scratch["approved-base-diff-local-merge-b1"] = "B1"
		h.run.sandbox.Lineage = approvedBaseDiffLocalMergeLineage
		return h, executeApprovedBaseDiffLocalMergePrePush(h.run)
	}
	validate := contractB8Reply{stdout: contractB8ExecuteStatus(t, "review.validate", command, nil, "gate", "pre-push")}
	h, err := run(t, validate, contractB8Gate(t, true, "allow", approvedBaseDiffLocalMergeLineage))
	if err != nil {
		t.Fatal(err)
	}
	contractB8EqualCalls(t, h, contractB8StatusArgv(h.run.sandbox.Repo, "--lineage", approvedBaseDiffLocalMergeLineage, "--gate", "pre-push", "--base-ref", "B1"),
		contractB8Argv("review", "validate", "--gate", "pre-push", "--lineage", "approved-base-diff-local-merge"))
	_, err = run(t, contractB8Reply{stdout: contractB8ExecuteStatus(t, "review.validate", command, nil, "gate", "pre-commit")})
	contractB8WantErrPrefix(t, err, "post-merge STATUS transition = {Kind:execute ")
	if !strings.HasSuffix(contractB8ErrText(err), ", want approved pre-push validation") {
		t.Fatalf("error = %v", err)
	}
	_, err = run(t, validate, contractB8Reply{stdout: "x", stderr: "denied", code: 1})
	contractB8WantErr(t, err, "reviewed supersets pre-push exited 1: denied")
}

func TestContractB8StartReviewedSupersetBaseDiff(t *testing.T) {
	const command = "lsh review start --lineage reviewed-superset-pre-push"
	start := func(t *testing.T, replies ...contractB8Reply) (*contractB8Harness, error) {
		h := contractB8NewHarness(t, replies...)
		h.run.sandbox.Scratch["reviewed-superset-base"] = "BASE"
		return h, startReviewedSupersetBaseDiff(h.run)
	}
	execute := contractB8Reply{stdout: contractB8ExecuteStatus(t, "review.start", command, nil)}
	h, err := start(t, execute, contractB8Reply{stdout: `{"lineage_id":"reviewed-superset-pre-push"}`})
	if err != nil {
		t.Fatal(err)
	}
	contractB8EqualCalls(t, h, contractB8StatusArgv(h.run.sandbox.Repo, "--lineage", reviewedSupersetLineage, "--base-ref", "BASE"),
		contractB8Argv("review", "start", "--lineage", "reviewed-superset-pre-push"))
	_, err = start(t, contractB8Reply{stdout: `{"next_transition":{"kind":"stop"}}`})
	contractB8WantErrPrefix(t, err, "committed reviewed-superset start transition = {Kind:stop ")
	_, err = start(t, execute, contractB8Reply{stderr: "no\n", code: 2})
	contractB8WantErr(t, err, "committed reviewed-superset start exited 2: no")
	_, err = start(t, execute, contractB8Reply{stdout: `{}`})
	contractB8WantErr(t, err, `committed reviewed-superset start lineage = "", want "reviewed-superset-pre-push"`)
}

func TestContractB8ProveReviewedSupersetReceipt(t *testing.T) {
	prove := func(t *testing.T, reply contractB8Reply) (*contractB8Harness, error) {
		h := contractB8NewHarness(t, reply)
		h.run.sandbox.Lineage = "remembered"
		h.run.sandbox.Scratch["reviewed-superset-base"] = "BASE"
		h.run.sandbox.Scratch["reviewed-superset-base-tree"] = "BT"
		h.run.sandbox.Scratch["reviewed-superset-tree"] = "CT"
		return h, proveReviewedSupersetReceipt(h.run)
	}
	// The authority must match the remembered lineage, not the constant.
	h, err := prove(t, contractB8Reply{stdout: contractB8Receipt(t, "remembered", "approved", "BT", "CT", reviewedSupersetPathA, reviewedSupersetPathB)})
	if err != nil {
		t.Fatal(err)
	}
	contractB8EqualCalls(t, h, contractB8Argv("review", "status", "--contract", reviewContractV2, "--next-transition",
		"--lineage", reviewedSupersetLineage, "--base-ref", "BASE", "--cwd", h.run.sandbox.Repo))
	_, err = prove(t, contractB8Reply{stdout: contractB8Receipt(t, reviewedSupersetLineage, "approved", "BT", "CT", reviewedSupersetPathA, reviewedSupersetPathB)})
	contractB8WantErrPrefix(t, err, "approved full receipt was not proven: {Authority:")
	_, err = prove(t, contractB8Reply{stdout: `{"authority":{"lineage_id":"remembered","state":"approved"},"receipt":{"status":"present","identity":"i"},"projection":{"base_tree":"BT","current_candidate_tree":"CT","paths":["docs/reviewed-a.md","docs/reviewed-b.md"]}}`})
	contractB8WantErrPrefix(t, err, "approved full receipt was not proven: ")
	_, err = prove(t, contractB8Reply{stderr: "gone\n", code: 4})
	contractB8WantErr(t, err, "reviewed-superset receipt status exited 4: gone")
	_, err = prove(t, contractB8Reply{stdout: "?", stderr: "odd"})
	contractB8WantErr(t, err, "parse reviewed-superset receipt status: invalid character '?' looking for beginning of value (stderr: odd)")
}

// TestContractB8RequireReviewedSupersetGates pins both gate checks: allow
// needs allowed, result "allow" and the remembered lineage; a denial names
// its stage and code.
func TestContractB8RequireReviewedSupersetGates(t *testing.T) {
	sandbox := &Sandbox{Lineage: "L", Scratch: map[string]string{
		"reviewed-superset-tree": "RT", "reviewed-superset-head-tree": "HT", "reviewed-superset-outgoing-paths": "docs/reviewed-b.md"}}
	allow := Observation{Stdout: `{"result":"allow","allowed":true,"context":{"lineage_id":"L"}}`}
	if err := requireReviewedSupersetPrePushAllow(sandbox, allow); err != nil {
		t.Fatal(err)
	}
	if err := requireReviewedSupersetPrePRAllow(sandbox, allow); err != nil {
		t.Fatal(err)
	}
	// A nonzero exit with an allowing JSON body still passes.
	if err := requireReviewedSupersetPrePushAllow(sandbox, Observation{ExitCode: 5, Stdout: allow.Stdout}); err != nil {
		t.Fatal(err)
	}
	for _, stdout := range []string{
		`{"result":"allow","allowed":true,"context":{"lineage_id":"other"}}`,
		`{"result":"allowed","allowed":true,"context":{"lineage_id":"L"}}`,
		`{"result":"allow","allowed":false,"context":{"lineage_id":"L"}}`,
	} {
		err := requireReviewedSupersetPrePushAllow(sandbox, Observation{Stdout: stdout})
		contractB8WantErrPrefix(t, err, "reviewed supersets pre-push rejected: exit=0 result=")
		if !strings.HasSuffix(err.Error(), "; want allow for the monotonic unpublished subset") {
			t.Fatalf("error = %v", err)
		}
		contractB8WantErrPrefix(t, requireReviewedSupersetPrePRAllow(sandbox, Observation{Stdout: stdout}), "moving advertised base pre-PR rejected: exit=0 result=")
	}
	denied := Observation{ExitCode: 1, Stdout: `{"result":"scope-changed","allowed":false,"context":{"lineage_id":"L","denial":{"stage":"S","code":"C"}}}`}
	contractB8WantErrPrefix(t, requireReviewedSupersetPrePushAllow(sandbox, denied),
		`reviewed supersets pre-push rejected: exit=1 result="scope-changed" allowed=false receipt_tree=RT local_head_tree=HT receipt_paths={docs/reviewed-a.md,docs/reviewed-b.md} outgoing_paths={docs/reviewed-b.md} denial_stage="S" denial_code="C" gate={`)
	contractB8WantErrPrefix(t, requireReviewedSupersetPrePRAllow(sandbox, denied),
		`moving advertised base pre-PR rejected: exit=1 result="scope-changed" allowed=false denial_stage="S" denial_code="C" gate={`)
	contractB8WantErrPrefix(t, requireReviewedSupersetPrePushAllow(sandbox, Observation{Stdout: `{"result":"x"}`}),
		`reviewed supersets pre-push rejected: exit=0 result="x" allowed=false receipt_tree=RT local_head_tree=HT receipt_paths={docs/reviewed-a.md,docs/reviewed-b.md} outgoing_paths={docs/reviewed-b.md} denial_stage="" denial_code="" gate={`)

	contractB8WantErr(t, requireReviewedSupersetPrePushAllow(sandbox, Observation{ExitCode: 23, Stdout: "not-json", Stderr: "unavailable\nlater"}),
		"reviewed supersets pre-push exited 23: unavailable")
	contractB8WantErr(t, requireReviewedSupersetPrePushAllow(sandbox, Observation{ExitCode: 24, Stderr: "no envelope"}),
		"reviewed supersets pre-push exited 24: no envelope")
	contractB8WantErr(t, requireReviewedSupersetPrePushAllow(sandbox, Observation{Stdout: "not-json", Stderr: "malformed"}),
		"parse reviewed-superset pre-push result: invalid character 'o' in literal null (expecting 'u') (stderr: malformed)")
	contractB8WantErr(t, requireReviewedSupersetPrePRAllow(sandbox, Observation{ExitCode: 2, Stderr: "bad"}),
		"moving-base pre-PR exited 2: bad")
	contractB8WantErr(t, requireReviewedSupersetPrePRAllow(sandbox, Observation{Stdout: " "}),
		"parse moving-base pre-PR result: unexpected end of JSON input (stderr: )")
}

func TestContractB8ExecuteReviewedSupersetMovingBaseTransition(t *testing.T) {
	const command = "lsh review validate --gate pre-pr --base-ref origin/main"
	validate := contractB8Reply{stdout: contractB8ExecuteStatus(t, "review.validate", command, nil, "gate", "pre-pr", "base-ref", "origin/main")}
	h := contractB8NewHarness(t, validate, contractB8Gate(t, true, "allow", "L"))
	h.run.sandbox.Lineage = "L"
	if err := executeReviewedSupersetMovingBaseTransition(h.run); err != nil {
		t.Fatal(err)
	}
	contractB8EqualCalls(t, h, contractB8StatusArgv(h.run.sandbox.Repo, "--gate", "pre-pr", "--base-ref", "origin/main"),
		contractB8Argv("review", "validate", "--gate", "pre-pr", "--base-ref", "origin/main"))
	h = contractB8NewHarness(t, contractB8Reply{stdout: contractB8ExecuteStatus(t, "review.validate", command, nil, "gate", "pre-pr", "base-ref", "main")})
	err := executeReviewedSupersetMovingBaseTransition(h.run)
	contractB8WantErrPrefix(t, err, "moving-base pre-PR transition = {Kind:execute ")
	if !strings.HasSuffix(err.Error(), ", want review.validate --gate pre-pr --base-ref origin/main") {
		t.Fatalf("error = %v", err)
	}
	h = contractB8NewHarness(t, validate, contractB8Gate(t, false, "denied", "L"))
	contractB8WantErrPrefix(t, executeReviewedSupersetMovingBaseTransition(h.run), "moving advertised base pre-PR rejected: exit=0 ")
}

// ---------------------------------------------------------------------------
// j105: compiled provider capture retry
// ---------------------------------------------------------------------------

func contractB8ProviderStatusArgv(repo string) []string {
	return []string{"review", "status", "--cwd", repo, "--contract", reviewContractV2, "--agent", "claude-code", "--lineage", providerCaptureRetryLineage, "--next-transition"}
}

var contractB8ProviderBinding = []string{"repository-context", "rctx2_ctx", "expected-revision", "ER", "lineage", providerCaptureRetryLineage,
	"target", "T", "lens", "correctness", "order", "2"}

func TestContractB8StartProviderCaptureRetry(t *testing.T) {
	const command = "lsh review start --agent=claude-code --consent=relay --lineage compiled-provider-capture-retry"
	execute := contractB8Reply{stdout: contractB8ExecuteStatus(t, "review.start", command, nil)}
	h := contractB8NewHarness(t, execute, contractB8Reply{stdout: "{}"})
	if err := startProviderCaptureRetry(h.run); err != nil {
		t.Fatal(err)
	}
	contractB8EqualCalls(t, h, contractB8ProviderStatusArgv(h.run.sandbox.Repo),
		contractB8Argv("review", "start", "--agent=claude-code", "--consent=granted", "--lineage", "compiled-provider-capture-retry", "--focus", "reliability"))
	if !reflect.DeepEqual(h.modelRuns(), []bool{false, false}) {
		t.Fatal("START is not a model run")
	}

	for _, missing := range []string{"lsh review start --agent=claude-code --consent relay", "lsh review start --agent claude-code --consent=relay"} {
		h = contractB8NewHarness(t, contractB8Reply{stdout: contractB8ExecuteStatus(t, "review.start", missing, nil)})
		contractB8WantErrPrefix(t, startProviderCaptureRetry(h.run), "provider START did not carry the negotiated Claude binding: [review start ")
	}
	h = contractB8NewHarness(t, execute, contractB8Reply{stderr: "refused\n", code: 1})
	contractB8WantErr(t, startProviderCaptureRetry(h.run), "provider START failed: refused")
	h = contractB8NewHarness(t, contractB8Reply{stdout: `{"next_transition":{"kind":"collect"}}`})
	contractB8WantErrPrefix(t, startProviderCaptureRetry(h.run), "provider START transition = {Kind:collect ")
	h = contractB8NewHarness(t, contractB8Reply{stderr: "down", code: 2})
	contractB8WantErr(t, startProviderCaptureRetry(h.run), "provider STATUS exited 2: down")
	h = contractB8NewHarness(t, contractB8Reply{stdout: " {}x"})
	contractB8WantErr(t, startProviderCaptureRetry(h.run), "decode provider STATUS: invalid character 'x' after top-level value")
}

func TestContractB8ProviderCaptureRetryArguments(t *testing.T) {
	decode := func(raw string) statusEnvelope {
		var status statusEnvelope
		if err := json.Unmarshal([]byte(raw), &status); err != nil {
			t.Fatal(err)
		}
		return status
	}
	args, err := providerCaptureRetryArguments(decode(contractB8CollectStatus(t, "S", nil, contractB8ProviderBinding...)))
	if err != nil || !reflect.DeepEqual(args, []string{"review", "capture-result", "--agent", "claude-code", "--repository-context", "rctx2_ctx",
		"--expected-revision", "ER", "--lineage", providerCaptureRetryLineage, "--target", "T", "--lens", "correctness", "--order", "2"}) {
		t.Fatalf("arguments = %q, %v", args, err)
	}
	for index := 0; index < len(contractB8ProviderBinding); index += 2 {
		pairs := append([]string(nil), contractB8ProviderBinding...)
		if pairs[index] == "lineage" {
			pairs[index+1] = "other"
		} else {
			pairs[index+1] = ""
		}
		_, err := providerCaptureRetryArguments(decode(contractB8CollectStatus(t, "S", nil, pairs...)))
		contractB8WantErrPrefix(t, err, "provider capture binding = {Kind:collect ")
	}
	_, err = providerCaptureRetryArguments(decode(`{"next_transition":{"kind":"collect","collect":{"inputs":[{"name":"evidence"}]}}}`))
	contractB8WantErrPrefix(t, err, "provider capture binding = ")
}

// TestContractB8RetryProviderCapture drives the failed capture, the
// byte-identical pending binding, the retry and the acknowledgement read.
func TestContractB8RetryProviderCapture(t *testing.T) {
	collect := contractB8Reply{stdout: contractB8CollectStatus(t, "S", nil, contractB8ProviderBinding...)}
	ack := contractB8Reply{stdout: contractB8ExecuteStatus(t, "review.acknowledge-approved", "lsh review acknowledge-approved", contractB8Obj{
		"authority": contractB8Obj{"lineage_id": providerCaptureRetryLineage, "state": "approved", "revision": "R"}})}
	ack.stdout = strings.Replace(ack.stdout, `"kind":"execute"`, `"kind":"execute","reason_code":"approved_acknowledgement_required"`, 1)
	retry := func(t *testing.T, attempts func(string) []contractB8Reply) (*contractB8Harness, error) {
		path := filepath.Join(t.TempDir(), "provider.attempts")
		h := contractB8NewHarness(t, attempts(path)...)
		h.run.sandbox.Scratch["provider-capture-attempts"] = path
		return h, retryProviderCapture(h.run)
	}
	write := func(path, n string) string { return "printf '" + n + "\\n' > '" + path + "'" }
	h, err := retry(t, func(p string) []contractB8Reply {
		return []contractB8Reply{collect, {sh: write(p, "1"), stderr: "transport\n", code: 1}, collect, {sh: write(p, "2"), stdout: "{}"}, ack}
	})
	if err != nil {
		t.Fatal(err)
	}
	repo := h.run.sandbox.Repo
	capture := contractB8Argv("review", "capture-result", "--agent", "claude-code", "--repository-context", "rctx2_ctx", "--expected-revision", "ER",
		"--lineage", providerCaptureRetryLineage, "--target", "T", "--lens", "correctness", "--order", "2")
	status := contractB8ProviderStatusArgv(repo)
	contractB8EqualCalls(t, h, status, capture, status, capture, status)
	if !reflect.DeepEqual(h.modelRuns(), []bool{false, true, false, true, false}) {
		t.Fatalf("model runs = %v", h.modelRuns())
	}

	steps := func(first, second contractB8Reply, rest ...contractB8Reply) func(string) []contractB8Reply {
		return func(p string) []contractB8Reply {
			first.sh = strings.ReplaceAll(first.sh, "PATH_", p)
			second.sh = strings.ReplaceAll(second.sh, "PATH_", p)
			for index := range rest {
				rest[index].sh = strings.ReplaceAll(rest[index].sh, "PATH_", p)
			}
			return append([]contractB8Reply{first, second}, rest...)
		}
	}
	_, err = retry(t, steps(collect, contractB8Reply{stdout: "captured"}))
	contractB8WantErr(t, err, "first provider capture unexpectedly succeeded: captured")
	_, err = retry(t, steps(collect, contractB8Reply{sh: "printf '3\\n' > PATH_", code: 1}))
	contractB8WantErr(t, err, `failed provider capture attempts = "3\n", <nil>; want first invocation`)
	_, err = retry(t, steps(collect, contractB8Reply{code: 1}))
	contractB8WantErrPrefix(t, err, `failed provider capture attempts = "", open `)
	changed := contractB8Reply{stdout: contractB8CollectStatus(t, "S2", nil, contractB8ProviderBinding...)}
	_, err = retry(t, steps(collect, contractB8Reply{sh: "printf '1\\n' > PATH_", code: 1}, changed))
	contractB8WantErr(t, err, "failed provider capture changed the pending binding:\nbefore="+
		`{"arguments":[{"name":"repository-context","value":"rctx2_ctx"},{"name":"expected-revision","value":"ER"},{"name":"lineage","value":"compiled-provider-capture-retry"},{"name":"target","value":"T"},{"name":"lens","value":"correctness"},{"name":"order","value":"2"}],"artifact_subject":{"subject_hash":"S"},"name":"reviewer_result"}`+
		"\nafter="+
		`{"arguments":[{"name":"repository-context","value":"rctx2_ctx"},{"name":"expected-revision","value":"ER"},{"name":"lineage","value":"compiled-provider-capture-retry"},{"name":"target","value":"T"},{"name":"lens","value":"correctness"},{"name":"order","value":"2"}],"artifact_subject":{"subject_hash":"S2"},"name":"reviewer_result"}`)
	_, err = retry(t, steps(collect, contractB8Reply{sh: "printf '1\\n' > PATH_", code: 1}, contractB8Reply{stdout: `{"next_transition":{"kind":"stop"}}`}))
	contractB8WantErrPrefix(t, err, "provider retry has no pending binding: {Kind:stop ")
	_, err = retry(t, steps(collect, contractB8Reply{sh: "printf '1\\n' > PATH_", code: 1}, collect, contractB8Reply{sh: "printf '2\\n' > PATH_", stderr: "late\n", code: 1}))
	contractB8WantErr(t, err, "valid provider result bound to the exact pending subject failed: late")
	_, err = retry(t, steps(collect, contractB8Reply{sh: "printf '1\\n' > PATH_", code: 1}, collect, contractB8Reply{sh: "printf '1\\n' > PATH_"}))
	contractB8WantErr(t, err, `provider retry attempts = "1\n", <nil>; want two adapter invocations`)
	_, err = retry(t, steps(collect, contractB8Reply{sh: "printf '1\\n' > PATH_", code: 1}, collect, contractB8Reply{sh: "printf '2\\n' > PATH_"}, collect))
	contractB8WantErrPrefix(t, err, "provider retry did not expose pending acknowledgement after its final capture: authority={LineageID: State: Revision:} transition={Kind:collect ")
	if !strings.HasSuffix(contractB8ErrText(err), " err=<nil>") {
		t.Fatalf("error = %v", err)
	}
	_, err = retry(t, steps(collect, contractB8Reply{sh: "printf '1\\n' > PATH_", code: 1}, collect, contractB8Reply{sh: "printf '2\\n' > PATH_"}, contractB8Reply{code: 9, stderr: "x"}))
	if !strings.HasSuffix(contractB8ErrText(err), " err=provider STATUS exited 9: x") {
		t.Fatalf("error = %v", err)
	}
	// The pending binding is compared byte for byte: a reformatted but
	// equivalent input is a changed binding.
	spaced := contractB8Reply{stdout: strings.Replace(collect.stdout, `"artifact_subject":{`, `"artifact_subject": {`, 1)}
	_, err = retry(t, steps(collect, contractB8Reply{sh: "printf '1\\n' > PATH_", code: 1}, spaced))
	contractB8WantErrPrefix(t, err, "failed provider capture changed the pending binding:")
}

// ---------------------------------------------------------------------------
// j104: opaque repository context
// ---------------------------------------------------------------------------

func TestContractB8AssertOpaqueRepositoryContext(t *testing.T) {
	digest := strings.Repeat("ab", 32)
	if err := assertOpaqueRepositoryContext("rctx2_"+digest, "", "/repo", "/home"); err != nil {
		t.Fatal(err)
	}
	jsonDigest := fmt.Sprintf("%x", `"`+strings.Repeat("a", 30)+`"`)
	for _, c := range []struct {
		handle  string
		secrets []string
		want    string
	}{
		{"rctx1_" + digest, nil, `repository context is not an rctx2 handle: "rctx1_` + digest + `"`},
		{"rctx2_" + digest[:62], nil, `rctx2 handle is not a bare sha256 digest: "rctx2_` + digest[:62] + `"`},
		{"rctx2_" + digest + "ab", nil, `rctx2 handle is not a bare sha256 digest: "rctx2_` + digest + `ab"`},
		{"rctx2_" + strings.Repeat("zz", 32), nil, `rctx2 handle is not a bare sha256 digest: "rctx2_` + strings.Repeat("zz", 32) + `"`},
		{"rctx2_" + strings.Repeat("AB", 32), nil, `rctx2 handle is not canonical lowercase hex: "rctx2_` + strings.Repeat("AB", 32) + `"`},
		{"rctx2_" + jsonDigest, nil, `rctx2 handle decodes to structured data: "rctx2_` + jsonDigest + `"`},
		{"rctx2_" + digest, []string{"/repo", "bab"}, `rctx2 handle is not opaque: "rctx2_` + digest + `" leaks "bab"`},
		{"rctx2_" + digest, []string{"rctx2_"}, `rctx2 handle is not opaque: "rctx2_` + digest + `" leaks "rctx2_"`},
	} {
		contractB8WantErr(t, assertOpaqueRepositoryContext(c.handle, c.secrets...), c.want)
	}
}

func TestContractB8LeaksRepositoryPath(t *testing.T) {
	for _, c := range []struct {
		output, repo string
		want         bool
	}{
		{`{"cwd":"/a/repo"}`, "/a/repo", true},
		{`{"cwd":"/a/repository"}`, "/a/repo", true},
		{`{"cwd":"C:\\a\\repo"}`, `C:\a\repo`, true},
		{`{"cwd":"/a"}`, "/a/repo", false},
		{"", "/a/repo", false},
	} {
		if got := leaksRepositoryPath(c.output, c.repo); got != c.want {
			t.Errorf("leaksRepositoryPath(%q, %q) = %v", c.output, c.repo, got)
		}
	}
}

func contractB8ContextStatus(t *testing.T, context contractB8Obj, pairs ...string) string {
	t.Helper()
	extra := contractB8Obj{"authority": contractB8Obj{"lineage_id": "LID", "revision": "AR"}, "target_identity": "TID",
		"projection": contractB8Obj{"paths": []string{"internal/format/text.go", "internal/format/whitespace.go"}}}
	if context != nil {
		extra["repository_context"] = context
	}
	return contractB8CollectStatus(t, "SUBJ", extra, pairs...)
}

// TestContractB8DriveRepositoryContextFreshProcesses drives j104's composite:
// negotiated START with consent granted, two identical STATUS retries, the
// refused foreign handle and the unchanged STATUS after it.
func TestContractB8DriveRepositoryContextFreshProcesses(t *testing.T) {
	handle := "rctx2_" + strings.Repeat("ab", 32)
	context := contractB8Obj{"capability": "review.opaque_repository_context", "handle": handle, "revision": "REV", "target_identity": "TID"}
	binding := []string{"lineage", "LID", "target", "TID", "expected-revision", "REV", "repository-context", handle, "lens", "correctness", "order", "1"}
	negotiated := contractB8Reply{stdout: contractB8ExecuteStatus(t, "review.start", "lsh review start --consent=relay --contract lsh.review-integration/v2 --consent=relay", nil)}
	started := contractB8Reply{stdout: contractB8JSON(t, contractB8Obj{"lineage_id": "LID", "repository_context": context})}
	status := contractB8Reply{stdout: contractB8ContextStatus(t, context, binding...)}
	refused := contractB8Reply{stderr: "Error: repository context does not belong to this repository\n", code: 1}
	drive := func(t *testing.T, replies ...contractB8Reply) (*contractB8Harness, error) {
		h := contractB8NewHarness(t, replies...)
		return h, driveRepositoryContextFreshProcesses(h.run)
	}
	h, err := drive(t, negotiated, started, status, status, refused, status)
	if err != nil {
		t.Fatal(err)
	}
	repo := h.run.sandbox.Repo
	input := filepath.Join(h.run.sandbox.Root, "foreign-context-reviewer.json")
	read := contractB8Argv("review", "status", "--contract", reviewContractV2, "--lineage", "LID", "--next-transition", "--cwd", repo)
	contractB8EqualCalls(t, h, contractB8StatusArgv(repo),
		contractB8Argv("review", "start", "--consent=granted", "--contract", "lsh.review-integration/v2", "--consent=granted"),
		read, read,
		contractB8Argv("review", "capture-result", "--lineage", "LID", "--target", "TID", "--expected-revision", "REV", "--lens", "correctness",
			"--order", "1", "--repository-context", "rctx2_"+strings.Repeat("A", 64), "--input", input),
		read)
	// B1 counts every capture-result as a model run, whatever the caller says.
	if !reflect.DeepEqual(h.modelRuns(), []bool{false, false, false, false, true, false}) {
		t.Fatalf("model runs = %v", h.modelRuns())
	}
	if got := contractB8ReadFile(t, input); got != `{"evidence":["inspected the complete frozen candidate scope named by the capture binding"],"findings":[],"inspection":{"paths":["internal/format/whitespace.go","internal/format/text.go"],"status":"completed"},"subject_hash":"SUBJ"}` {
		t.Fatalf("foreign reviewer input = %s", got)
	}

	// START checks.
	_, err = drive(t, contractB8Reply{stdout: `{"next_transition":{"kind":"stop"}}`})
	contractB8WantErrPrefix(t, err, "repository-context START transition = {Kind:stop ")
	_, err = drive(t, negotiated, contractB8Reply{stderr: "no\n", code: 3})
	contractB8WantErr(t, err, "START exited 3: no")
	_, err = drive(t, negotiated, contractB8Reply{stdout: "x"})
	contractB8WantErr(t, err, "parse START: invalid character 'x' looking for beginning of value")
	for _, field := range []string{"capability", "handle", "revision", "target_identity"} {
		bad := contractB8Obj{}
		for key, value := range context {
			bad[key] = value
		}
		bad[field] = "rctx1"
		if field == "revision" || field == "target_identity" {
			bad[field] = ""
		}
		_, err = drive(t, negotiated, contractB8Reply{stdout: contractB8JSON(t, contractB8Obj{"lineage_id": "LID", "repository_context": bad})})
		contractB8WantErrPrefix(t, err, "START repository context = {Capability:")
	}
	_, err = drive(t, negotiated, contractB8Reply{stdout: contractB8JSON(t, contractB8Obj{"repository_context": context})})
	contractB8WantErr(t, err, `START repository context = {Capability:review.opaque_repository_context Handle:`+handle+` Revision:REV TargetIdentity:TID}, lineage=""`)
	short := contractB8Obj{"capability": "review.opaque_repository_context", "handle": "rctx2_abc", "revision": "REV", "target_identity": "TID"}
	_, err = drive(t, negotiated, contractB8Reply{stdout: contractB8JSON(t, contractB8Obj{"lineage_id": "LID", "repository_context": short})})
	contractB8WantErr(t, err, `rctx2 handle is not a bare sha256 digest: "rctx2_abc"`)
	leak := contractB8Reply{sh: `printf '{"lineage_id":"LID","cwd":"%s","repository_context":` + contractB8JSON(t, context) + `}' "$PWD"`}
	_, err = drive(t, negotiated, leak)
	contractB8WantErr(t, err, "START leaked repository path in its public envelope")

	// STATUS retries.
	_, err = drive(t, negotiated, started, contractB8Reply{code: 2, stderr: "gone"})
	contractB8WantErr(t, err, "STATUS retry 1 exited 2: gone")
	moved := contractB8Obj{"capability": "review.opaque_repository_context", "handle": handle, "revision": "REV2", "target_identity": "TID"}
	_, err = drive(t, negotiated, started, status, contractB8Reply{stdout: contractB8ContextStatus(t, moved, binding...)})
	contractB8WantErr(t, err, "STATUS retry 2 changed repository context: authority={LineageID:LID Revision:AR} context=&{Capability:review.opaque_repository_context Handle:"+handle+" Revision:REV2 TargetIdentity:TID}")
	_, err = drive(t, negotiated, started, contractB8Reply{stdout: contractB8ContextStatus(t, nil, binding...)})
	contractB8WantErr(t, err, "STATUS retry 1 changed repository context: authority={LineageID:LID Revision:AR} context=<nil>")
	statusLeak := contractB8Reply{sh: `printf '{"lineage_id":"%s",' "$PWD"`, stdout: strings.TrimPrefix(status.stdout, "{")}
	_, err = drive(t, negotiated, started, statusLeak)
	contractB8WantErr(t, err, "STATUS retry 1 leaked repository path in its public envelope")
	unbound := contractB8Reply{stdout: contractB8ContextStatus(t, context, append(append([]string(nil), binding[:len(binding)-2]...), "order", "1", "lens", "x")...)}
	unbound.stdout = strings.Replace(unbound.stdout, `"value":"REV"`, `"value":"OTHER"`, 1)
	_, err = drive(t, negotiated, started, status, unbound)
	contractB8WantErrPrefix(t, err, "STATUS did not preserve target, repository/worktree context, and subject binding: {rawJSON: ")

	// Refusal and the unchanged context after it.
	_, err = drive(t, negotiated, started, status, status, contractB8Reply{})
	contractB8WantErr(t, err, `foreign repository context was not rejected: exit=0 stderr=""`)
	_, err = drive(t, negotiated, started, status, status, contractB8Reply{stderr: "Error: invalid handle\nRepository context", code: 1})
	contractB8WantErr(t, err, `foreign repository context was not rejected: exit=1 stderr="Error: invalid handle"`)
	_, err = drive(t, negotiated, started, status, status, refused, contractB8Reply{stdout: contractB8ContextStatus(t, moved, binding...)})
	contractB8WantErr(t, err, "foreign-handle refusal changed repository context: &{Capability:review.opaque_repository_context Handle:"+handle+" Revision:REV2 TargetIdentity:TID}")
	_, err = drive(t, negotiated, started, status, status, refused, contractB8Reply{stdout: "{"})
	contractB8WantErr(t, err, "parse STATUS after foreign handle: unexpected end of JSON input")
}

// ---------------------------------------------------------------------------
// j99: FINALIZE without a contract (issue 2906)
// ---------------------------------------------------------------------------

func contractB8Issue2906Diagnostic() string {
	return "Error: --action-eligibility and --next-transition require --contract " + reviewContractV2 + "\n"
}

// TestContractB8Issue2906MissingContractPreflight runs the three cases, each
// in its own fresh sandbox and repository under the journey's root, and pins
// every refusal check.
func TestContractB8Issue2906MissingContractPreflight(t *testing.T) {
	refusal := contractB8Reply{stderr: contractB8Issue2906Diagnostic(), code: 2}
	h := contractB8NewHarness(t, refusal, refusal, refusal)
	if err := assertIssue2906MissingContractPreflight(h.run); err != nil {
		t.Fatal(err)
	}
	root := h.run.sandbox.Root
	cases := [][]string{{"--action-eligibility"}, {"--next-transition"}, {"--action-eligibility", "--next-transition"}}
	calls := h.calls()
	if len(calls) != 3 {
		t.Fatalf("calls = %q", calls)
	}
	seen := map[string]bool{}
	for index, flags := range cases {
		cwd := h.cwdOf(t, index+1)
		caseRoot := strings.TrimSuffix(cwd, "/home/demo")
		if !strings.HasPrefix(caseRoot, filepath.Join(root, "issue2906-missing-contract-")) || caseRoot == cwd || seen[caseRoot] {
			t.Fatalf("case %d ran in %q", index, cwd)
		}
		seen[caseRoot] = true
		want := append(append([]string{"review", "finalize"}, flags...), "--cwd", cwd)
		if !reflect.DeepEqual(calls[index], want) {
			t.Fatalf("case %d argv = %q, want %q", index, calls[index], want)
		}
		if _, err := os.Stat(caseRoot); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("case sandbox %s was not removed: %v", caseRoot, err)
		}
	}
	if !reflect.DeepEqual(h.modelRuns(), []bool{false, false, false}) {
		t.Fatal("preflight invocations are not model runs")
	}

	check := func(t *testing.T, want string, prefix bool, replies ...contractB8Reply) {
		t.Helper()
		h := contractB8NewHarness(t, replies...)
		err := assertIssue2906MissingContractPreflight(h.run)
		if prefix {
			contractB8WantErrPrefix(t, err, want)
		} else {
			contractB8WantErr(t, err, want)
		}
		entries, _ := os.ReadDir(h.run.sandbox.Root)
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), "issue2906-") {
				t.Fatalf("case sandbox %s survived a failure", entry.Name())
			}
		}
	}
	check(t, "action eligibility only accepted missing --contract", false, contractB8Reply{stderr: contractB8Issue2906Diagnostic()})
	check(t, "next transition only accepted missing --contract", false, refusal, contractB8Reply{})
	check(t, `both outputs diagnostic = "Error: other", want "`+strings.TrimSuffix(contractB8Issue2906Diagnostic(), "\n")+`"`, false,
		refusal, refusal, contractB8Reply{stderr: "\nError: other\n\n", code: 2})
	check(t, "action eligibility only emitted generic fault or defect-report text", false,
		contractB8Reply{stderr: contractB8Issue2906Diagnostic() + "operation_outcome_unknown", code: 2})
	check(t, "action eligibility only emitted generic fault or defect-report text", false,
		contractB8Reply{stdout: "see the defect report", stderr: contractB8Issue2906Diagnostic(), code: 2})
	check(t, `action eligibility only mutated repository: status "" -> "?? stray.txt", HEAD "`, true,
		contractB8Reply{sh: "echo x > stray.txt", stderr: contractB8Issue2906Diagnostic(), code: 2})
	check(t, "action eligibility only created authority state: <nil>", false,
		contractB8Reply{sh: "mkdir -p .git/lsh", stderr: contractB8Issue2906Diagnostic(), code: 2})
	check(t, "action eligibility only created authority state: <nil>", false,
		contractB8Reply{sh: "mkdir -p .git/lsh/defect-reports", stderr: contractB8Issue2906Diagnostic(), code: 2})
}

// ---------------------------------------------------------------------------
// j94: escalated changed-scope recovery (issue 2031)
// ---------------------------------------------------------------------------

const (
	contractB8Successor = "issue-2031-escalated-successor"
	contractB8Reason    = "authorize corrected escalated target with expanded delivery scope"
)

func contractB8Authorization(revision, target string) string {
	return "lsh.review-recovery-authorization/v1\npredecessor_lineage=issue-2031-escalated-predecessor\npredecessor_revision=" + revision +
		"\ntarget_identity=" + target + "\nsuccessor_lineage=issue-2031-escalated-successor\nactor=bench-maintainer\nreason=" + contractB8Reason
}

func TestContractB8NegotiateIssue2031Recovery(t *testing.T) {
	escalated := func(t *testing.T, tree, state, reason string, paths []string, pairs ...string) contractB8Reply {
		doc := contractB8Obj{
			"authority":       contractB8Obj{"lineage_id": issue2031EscalatedPredecessor, "state": state, "revision": "REV"},
			"target_identity": "T",
			"projection":      contractB8Obj{"current_candidate_tree": tree, "paths": paths},
			"next_transition": contractB8Obj{"kind": "collect", "reason_code": reason, "collect": contractB8Obj{"inputs": []any{
				contractB8Obj{"name": "maintainer_authorization", "capture_operation": "external.authorize_recovery", "arguments": contractB8Args(pairs...)}}}},
		}
		return contractB8Reply{stdout: contractB8JSON(t, doc)}
	}
	collectPairs := []string{"lineage", issue2031EscalatedPredecessor, "expected-revision", "REV", "target", "T", "disposition", "escalated"}
	paths := []string{"docs/recovery.md", "internal/auth/session.go"}
	recoverPairs := func(authorization string) []string {
		return []string{"predecessor-lineage", issue2031EscalatedPredecessor, "expected-predecessor-revision", "REV", "successor-lineage", contractB8Successor,
			"disposition", "escalated", "maintainer-authorization", authorization}
	}
	authorized := func(t *testing.T, pairs ...string) contractB8Reply {
		return contractB8Reply{stdout: contractB8ExecuteStatus(t, "review.recover", "lsh review recover --successor-lineage "+contractB8Successor, contractB8Obj{
			"authority": contractB8Obj{"lineage_id": issue2031EscalatedPredecessor, "state": "escalated", "revision": "REV"}, "target_identity": "T"}, pairs...)}
	}
	recovered := contractB8Reply{stdout: `{"result":{"lineage_id":"issue-2031-escalated-successor","state":"reviewing","target_identity":"T"}}`}
	successor := contractB8Reply{stdout: `{"authority":{"lineage_id":"issue-2031-escalated-successor","state":"reviewing"},"target_identity":"T"}`}
	harness := func(t *testing.T, git bool, build func(tree string) []contractB8Reply) (*contractB8Harness, string, error) {
		probe := contractB8NewHarness(t)
		tree := ""
		if git {
			sandbox := probe.run.sandbox
			if err := sandbox.initRepo(sandbox.Repo); err != nil {
				t.Fatal(err)
			}
			if err := stageIssue2031RecoveryTarget(sandbox); err != nil {
				t.Fatal(err)
			}
			tree = contractB8Git(t, sandbox, sandbox.Repo, "write-tree")
		}
		h := contractB8NewHarness(t, build(tree)...)
		h.run.sandbox.Repo = probe.run.sandbox.Repo
		return h, tree, negotiateIssue2031Recovery(h.run)
	}
	authorization := contractB8Authorization("REV", "T")
	h, _, err := harness(t, true, func(tree string) []contractB8Reply {
		return []contractB8Reply{escalated(t, tree, "escalated", "recovery_authorization_required", paths, collectPairs...),
			authorized(t, recoverPairs(authorization)...), recovered, successor}
	})
	if err != nil {
		t.Fatal(err)
	}
	repo := h.run.sandbox.Repo
	contractB8EqualCalls(t, h,
		contractB8StatusArgv(repo, "--lineage", issue2031EscalatedPredecessor),
		contractB8StatusArgv(repo, "--lineage", issue2031EscalatedPredecessor, "--recovery-successor-lineage", contractB8Successor,
			"--recovery-reason", contractB8Reason, "--recovery-actor", "bench-maintainer", "--recovery-authorization", authorization),
		contractB8Argv("review", "recover", "--successor-lineage", contractB8Successor),
		contractB8StatusArgv(repo, "--lineage", contractB8Successor))
	// A top-level (unwrapped) operation result is accepted too.
	_, _, err = harness(t, true, func(tree string) []contractB8Reply {
		return []contractB8Reply{escalated(t, tree, "escalated", "recovery_authorization_required", paths, collectPairs...),
			authorized(t, recoverPairs(authorization)...),
			{stdout: `{"lineage_id":"issue-2031-escalated-successor","state":"reviewing","target_identity":"T"}`}, successor}
	})
	if err != nil {
		t.Fatal(err)
	}

	_, _, err = harness(t, false, func(string) []contractB8Reply { return nil })
	contractB8WantErrPrefix(t, err, "derive staged issue #2031 recovery tree: git write-tree: exit status 128: ")
	_, tree, err := harness(t, true, func(tree string) []contractB8Reply {
		return []contractB8Reply{{stdout: `{"authority":{"revision":""},"target_identity":"T"}`}}
	})
	contractB8WantErr(t, err, `escalated changed-scope recovery anchors = tree="`+tree+`" revision="" target="T", want non-empty`)
	for _, reply := range []func(tree string) contractB8Reply{
		func(tree string) contractB8Reply {
			return escalated(t, tree, "approved", "recovery_authorization_required", paths, collectPairs...)
		},
		func(tree string) contractB8Reply {
			return escalated(t, "other", "escalated", "recovery_authorization_required", paths, collectPairs...)
		},
		func(tree string) contractB8Reply {
			return escalated(t, tree, "escalated", "recovery_authorization_required", []string{"internal/auth/session.go", "docs/recovery.md"}, collectPairs...)
		},
		func(tree string) contractB8Reply {
			return escalated(t, tree, "escalated", "other", paths, collectPairs...)
		},
	} {
		_, _, err = harness(t, true, func(tree string) []contractB8Reply { return []contractB8Reply{reply(tree)} })
		contractB8WantErrPrefix(t, err, "escalated changed-scope status = {rawJSON: ")
	}
	_, _, err = harness(t, true, func(tree string) []contractB8Reply {
		pairs := append(append([]string(nil), collectPairs[:6]...), "disposition", "scope_changed")
		return []contractB8Reply{escalated(t, tree, "escalated", "recovery_authorization_required", paths, pairs...)}
	})
	contractB8WantErrPrefix(t, err, "escalated recovery collection = {Name:maintainer_authorization CaptureOperation:external.authorize_recovery ")
	_, _, err = harness(t, true, func(tree string) []contractB8Reply {
		return []contractB8Reply{escalated(t, tree, "escalated", "recovery_authorization_required", paths, collectPairs...), {stdout: `{"next_transition":{"kind":"stop"}}`}}
	})
	contractB8WantErrPrefix(t, err, "authorized escalated recovery continuation = {Kind:stop ")
	if !strings.HasSuffix(contractB8ErrText(err), ", <nil>") {
		t.Fatalf("error = %v", err)
	}
	_, _, err = harness(t, true, func(tree string) []contractB8Reply {
		return []contractB8Reply{escalated(t, tree, "escalated", "recovery_authorization_required", paths, collectPairs...),
			authorized(t, recoverPairs(contractB8Authorization("REV", "T")+"\n")...)}
	})
	contractB8WantErrPrefix(t, err, "authorized escalated recovery binding = {Operation:review.recover Command:lsh review recover ")
	_, _, err = harness(t, true, func(tree string) []contractB8Reply {
		return []contractB8Reply{escalated(t, tree, "escalated", "recovery_authorization_required", paths, collectPairs...),
			authorized(t, recoverPairs(authorization)...), {stdout: `{"lineage_id":"issue-2031-escalated-successor","state":"approved","target_identity":"T"}`}}
	})
	contractB8WantErr(t, err, "escalated recovery successor = {Operation: LineageID:issue-2031-escalated-successor State:approved StoreRevision: PredecessorLineageID: TargetIdentity:T}, <nil>")
	_, _, err = harness(t, true, func(tree string) []contractB8Reply {
		return []contractB8Reply{escalated(t, tree, "escalated", "recovery_authorization_required", paths, collectPairs...),
			authorized(t, recoverPairs(authorization)...), {stderr: "nope\n", code: 1}}
	})
	contractB8WantErr(t, err, "escalated recovery successor = {Operation: LineageID: State: StoreRevision: PredecessorLineageID: TargetIdentity:}, escalated changed-scope recovery exited 1: nope")
	_, _, err = harness(t, true, func(tree string) []contractB8Reply {
		return []contractB8Reply{escalated(t, tree, "escalated", "recovery_authorization_required", paths, collectPairs...),
			authorized(t, recoverPairs(authorization)...), recovered, {stdout: `{"authority":{"lineage_id":"issue-2031-escalated-successor","state":"approved"},"target_identity":"T"}`}}
	})
	contractB8WantErrPrefix(t, err, "escalated recovery successor status = {rawJSON: ")
	if !strings.HasSuffix(contractB8ErrText(err), ", <nil>") {
		t.Fatalf("error = %v", err)
	}
}

// ---------------------------------------------------------------------------
// j3565: skill-registry with a literal dot cwd
// ---------------------------------------------------------------------------

func TestContractB8Issue3565Checks(t *testing.T) {
	sandbox := contractB8Sandbox(t, "/nonexistent/lsh")
	if err := issue3565ProjectSkillFixture(sandbox); err != nil {
		t.Fatal(err)
	}
	skill := filepath.Join(sandbox.Repo, "skills", "project-local", "SKILL.md")
	row := func(name, scope, path string) Observation {
		return Observation{Stdout: contractB8JSON(t, []contractB8Obj{{"name": name, "scope": scope, "path": path}})}
	}
	if err := issue3565VerifyListDot(sandbox, row("project-local", "project", skill)); err != nil {
		t.Fatal(err)
	}
	// Any spelling of the same file is accepted.
	alias := filepath.Join(sandbox.Root, "alias")
	if err := os.Symlink(sandbox.Repo, alias); err != nil {
		t.Fatal(err)
	}
	if err := issue3565VerifyListDot(sandbox, row("project-local", "project", filepath.Join(alias, "skills", "project-local", "SKILL.md"))); err != nil {
		t.Fatal(err)
	}
	contractB8WantErr(t, issue3565VerifyListDot(sandbox, Observation{ExitCode: 1, Stderr: "bad\nworse"}), "list --json --cwd . exited 1: bad")
	contractB8WantErr(t, issue3565VerifyListDot(sandbox, Observation{Stdout: "oops\nmore"}),
		"parse list --json --cwd . output: invalid character 'o' looking for beginning of value (stdout: oops)")
	contractB8WantErr(t, issue3565VerifyListDot(sandbox, Observation{Stdout: "[]"}),
		"list --json --cwd . returned []struct { Name string \"json:\\\"name\\\"\"; Scope string \"json:\\\"scope\\\"\"; Path string \"json:\\\"path\\\"\" }{}, want exactly the project skill")
	contractB8WantErr(t, issue3565VerifyListDot(sandbox, row("project-local", "user", skill)),
		`list --json --cwd . row = struct { Name string "json:\"name\""; Scope string "json:\"scope\""; Path string "json:\"path\"" }{Name:"project-local", Scope:"user", Path:"`+skill+`"}, want project-local/project/`+skill)
	contractB8WantErr(t, issue3565VerifyListDot(sandbox, row("project-local", "project", "skills/project-local/SKILL.md")),
		`list --json --cwd . path = "skills/project-local/SKILL.md", want an absolute project skill path`)
	contractB8WantErr(t, issue3565VerifyListDot(sandbox, row("project-local", "project", "/nonexistent/SKILL.md")),
		`stat listed skill path "/nonexistent/SKILL.md": stat /nonexistent/SKILL.md: no such file or directory`)
	other := filepath.Join(sandbox.Repo, "README.md")
	contractB8WantErr(t, issue3565VerifyListDot(sandbox, row("project-local", "project", other)),
		`list --json --cwd . path = "`+other+`", want same file as `+skill)
	bare := contractB8Sandbox(t, "/nonexistent/lsh")
	contractB8WantErr(t, issue3565VerifyListDot(bare, row("project-local", "project", skill)),
		`stat expected skill path "`+filepath.Join(bare.Repo, "skills", "project-local", "SKILL.md")+`": stat `+filepath.Join(bare.Repo, "skills", "project-local", "SKILL.md")+`: no such file or directory`)

	refreshed := Observation{Stdout: "Skill registry refreshed (1 skills): .atl/skill-registry.md\n"}
	contractB8WantErr(t, issue3565VerifyRefreshDot(sandbox, refreshed),
		"refresh --cwd . did not write the project registry: stat "+filepath.Join(sandbox.Repo, ".atl", "skill-registry.md")+": no such file or directory")
	if err := sandbox.write(filepath.Join(sandbox.Repo, ".atl", "skill-registry.md"), ""); err != nil {
		t.Fatal(err)
	}
	if err := issue3565VerifyRefreshDot(sandbox, refreshed); err != nil {
		t.Fatal(err)
	}
	contractB8WantErr(t, issue3565VerifyRefreshDot(sandbox, Observation{ExitCode: 2, Stderr: "x\ny"}), "refresh --cwd . exited 2: x")
	contractB8WantErr(t, issue3565VerifyRefreshDot(sandbox, Observation{Stdout: "Skill registry refreshed\nskipped: filesystem-root"}),
		"refresh --cwd . skipped instead of refreshing project registry: Skill registry refreshed")
	contractB8WantErr(t, issue3565VerifyRefreshDot(sandbox, Observation{Stdout: "Skill registry refreshed (0 skills, 1 skipped)"}),
		"refresh --cwd . skipped instead of refreshing project registry: Skill registry refreshed (0 skills, 1 skipped)")
	contractB8WantErr(t, issue3565VerifyRefreshDot(sandbox, Observation{Stdout: "\nRegistry written\n"}),
		"refresh --cwd . did not report a refreshed project registry: Registry written")
}

// TestContractB8Issue3565JourneyRuns runs the whole journey through B2's
// runJourney against a stand-in that answers from its working directory.
func TestContractB8Issue3565JourneyRuns(t *testing.T) {
	list := contractB8Reply{sh: `test "$*" = 'skill-registry list --json --cwd .' || exit 9; printf '[{"name":"project-local","scope":"project","path":"%s/skills/project-local/SKILL.md"}]' "$PWD"`}
	refresh := contractB8Reply{sh: `test "$*" = 'skill-registry refresh --cwd .' || exit 9`, stdout: "Skill registry refreshed (1 skills): .atl/skill-registry.md\n"}
	writes := refresh
	writes.sh += "; mkdir -p .atl; printf 'registry\\n' > .atl/skill-registry.md"

	h := contractB8NewHarness(t, list, writes)
	result := runJourney(h.run.sandbox.Binary, issue3565Journeys()[0])
	if result.Status != StatusCompleted || result.FailureReason != "" {
		t.Fatalf("journey = %s (%s)", result.Status, result.FailureReason)
	}
	h = contractB8NewHarness(t, list, refresh)
	result = runJourney(h.run.sandbox.Binary, issue3565Journeys()[0])
	if result.Status != StatusFailed || !strings.Contains(result.FailureReason, "refresh --cwd . did not write the project registry:") {
		t.Fatalf("journey without a registry = %s (%s)", result.Status, result.FailureReason)
	}
	// An untouched journey never opts into review mode: only the two
	// product commands ran.
	if got := strings.TrimSpace(contractB8ReadFile(t, filepath.Join(h.bin, "count"))); got != "2" {
		t.Fatalf("process starts = %s", got)
	}
}

// ---------------------------------------------------------------------------
// j114: last reviewer capture closes the review (issue 3587)
// ---------------------------------------------------------------------------

func TestContractB8CaptureIssue3587LensesAndClose(t *testing.T) {
	pairs := func(lens, order string) []string {
		return []string{"lineage", issue3587Lineage, "target", "T", "expected-revision", "ER", "lens", lens, "order", order}
	}
	extra := contractB8Obj{"projection": contractB8Obj{"paths": []string{"a.go", "b.go"}}}
	round := func(lens, order string) contractB8Reply {
		return contractB8Reply{stdout: contractB8CollectStatus(t, "S-"+lens, extra, pairs(lens, order)...)}
	}
	terminal := `{"schema":"lsh.review-last-event-closure/v1","operation":"review/capture-result","lineage_id":"issue-3587-last-event-closure","state":"approved"}`
	h := contractB8NewHarness(t, round("correctness", "1"), contractB8Reply{stdout: `{"schema":"lsh.review-capture/v1"}`},
		round("security", "2"), contractB8Reply{stdout: terminal})
	if err := captureIssue3587LensesAndClose(h.run); err != nil {
		t.Fatal(err)
	}
	repo, root := h.run.sandbox.Repo, h.run.sandbox.Root
	capture := func(lens, order string, index int) []string {
		return []string{"review", "capture-result", "--cwd", repo, "--lineage", issue3587Lineage, "--target", "T", "--expected-revision", "ER",
			"--lens", lens, "--order", order, "--input", filepath.Join(root, fmt.Sprintf("issue-3587-reviewer-%d.json", index))}
	}
	status := contractB8StatusArgv(repo, "--lineage", issue3587Lineage)
	contractB8EqualCalls(t, h, status, capture("correctness", "1", 0), status, capture("security", "2", 1))
	if !reflect.DeepEqual(h.modelRuns(), []bool{false, true, false, true}) {
		t.Fatalf("model runs = %v", h.modelRuns())
	}
	if got := contractB8ReadFile(t, filepath.Join(root, "issue-3587-reviewer-1.json")); got != `{"evidence":["inspected the complete frozen candidate scope named by the capture binding"],"findings":[],"inspection":{"paths":["b.go","a.go"],"status":"completed"},"subject_hash":"S-security"}` {
		t.Fatalf("reviewer result = %s", got)
	}

	fail := func(t *testing.T, want string, prefix bool, replies ...contractB8Reply) {
		t.Helper()
		h := contractB8NewHarness(t, replies...)
		err := captureIssue3587LensesAndClose(h.run)
		if prefix {
			contractB8WantErrPrefix(t, err, want)
		} else {
			contractB8WantErr(t, err, want)
		}
	}
	fail(t, "reviewer capture round 0 offered {Kind:stop ", true, contractB8Reply{stdout: `{"next_transition":{"kind":"stop"}}`})
	fail(t, "reviewer capture round 1 offered {Kind:collect ", true, round("a", "1"), contractB8Reply{stdout: "{}"},
		contractB8Reply{stdout: `{"next_transition":{"kind":"collect","collect":{"inputs":[{"name":"evidence"}]}}}`})
	fail(t, "parse review status: unexpected end of JSON input (stderr: )", false, contractB8Reply{})
	fail(t, "collect envelope carried no subject hash", false, contractB8Reply{stdout: contractB8CollectStatus(t, "", nil, pairs("a", "1")...)})
	fail(t, "capture reviewer round 0: refused", false, round("a", "1"), contractB8Reply{stderr: "refused\nmore", code: 1})
	fail(t, "decode reviewer capture round 0: invalid character 'o' in literal true (expecting 'r')", false, round("a", "1"), contractB8Reply{stdout: "tok"})
	fail(t, "terminal reviewer capture = {Schema:lsh.review-last-event-closure/v1 Operation:review/capture-result LineageID:issue-3587-last-event-closure State:correction_required}", false,
		round("a", "1"), contractB8Reply{stdout: strings.Replace(terminal, `"approved"`, `"correction_required"`, 1)})
	never := []contractB8Reply{}
	for index := 0; index < 8; index++ {
		never = append(never, round("a", "1"), contractB8Reply{stdout: "{}"})
	}
	fail(t, "reviewer captures never produced terminal last-event closure", false, never...)
}

// ---------------------------------------------------------------------------
// Inline closures
// ---------------------------------------------------------------------------

// TestContractB8InlineClosures pins what each inline Composite and After
// delegates to: the acknowledgement walk with its lineage and selectors, and
// the unmanaged pre-commit check.
func TestContractB8InlineClosures(t *testing.T) {
	for _, c := range []struct {
		journeys []Journey
		step     int
		lineage  string
		extra    []string
	}{
		{stagedDeliveryJourneys(), 4, stagedDeliveryLineage, nil},
		{providerCaptureRetryJourneys(), 4, providerCaptureRetryLineage, []string{"--agent", "claude-code"}},
		{issue3587Journeys(), 4, issue3587Lineage, nil},
	} {
		h := contractB8NewHarness(t, contractB8Reply{stderr: "stop\n", code: 1})
		contractB8WantErr(t, c.journeys[0].Steps[c.step].Composite(h.run), "atomic STATUS exited 1: stop")
		want := append([]string{"review", "status", "--contract", reviewContractV2, "--next-transition", "--cwd", h.run.sandbox.Repo, "--lineage", c.lineage}, c.extra...)
		contractB8EqualCalls(t, h, want)
	}
	unmanaged := Observation{Stdout: `{"result":"invalidated","allowed":false,"delivery":"unmanaged","context":{"gate":"pre-commit"}}`}
	for _, index := range []int{6, 8, 10} {
		after := stagedDeliveryJourneys()[0].Steps[index].After
		if err := after(nil, unmanaged); err != nil {
			t.Fatalf("step %d: %v", index, err)
		}
		contractB8WantErrPrefix(t, after(nil, Observation{Stdout: `{"result":"invalidated","allowed":false,"delivery":"unmanaged","context":{"gate":"pre-push"}}`}),
			"shipped gate = exit 0 payload=")
	}
}
