package main

// Contract tests for bench unit B6 (spec: docs/specs/go/bench-b6.md): the
// retired-journey replacement map, the atomic burn journey (j111), the v5
// capture-evidence descriptor journeys (j66, j67, j95), the capture-result
// dry run (j77), the finding-ID prefix journey (j78), the frozen-lineage
// resume journey (j90) and the scope-changed fixture journey (j76), plus the
// helpers other units call. Product invocations run against a scripted shell
// stand-in, so no lsh binary is needed; fixtures run real git in a fresh
// sandbox.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// ---------------------------------------------------------------------------
// Scripted product stand-in
// ---------------------------------------------------------------------------

type contractB6Reply struct {
	stdout, stderr string
	code           int
}

type contractB6Harness struct {
	run *journeyRun
	bin string
}

// contractB6NewHarness builds a journeyRun over a B2 sandbox whose binary is a
// shell script that answers the n-th process start (counted or not) with
// replies[n-1] and records its working directory and argv (NUL-separated). An
// unscripted start exits 97. The repository directory exists but is not a git
// repository; contractB6GitHarness adds B3's baseRepo.
func contractB6NewHarness(t *testing.T, replies ...contractB6Reply) *contractB6Harness {
	t.Helper()
	root := contractB6RealPath(t, t.TempDir())
	bin := filepath.Join(root, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\nd='" + bin + "'\n" +
		"n=$(( $(cat \"$d/count\" 2>/dev/null || echo 0) + 1 ))\necho \"$n\" > \"$d/count\"\n" +
		"pwd -P > \"$d/cwd-$n\"\n" +
		"for a in \"$@\"; do printf '%s\\000' \"$a\"; done > \"$d/argv-$n\"\n" +
		"[ -f \"$d/code-$n\" ] || { echo unscripted >&2; exit 97; }\n" +
		"cat \"$d/out-$n\"\ncat \"$d/err-$n\" >&2\n" +
		"exit $(cat \"$d/code-$n\")\n"
	if err := os.WriteFile(filepath.Join(bin, "lsh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	for index, reply := range replies {
		n := strconv.Itoa(index + 1)
		for name, content := range map[string]string{"out-" + n: reply.stdout, "err-" + n: reply.stderr, "code-" + n: strconv.Itoa(reply.code)} {
			if err := os.WriteFile(filepath.Join(bin, name), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	sandbox, err := newSandbox(filepath.Join(bin, "lsh"), root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(sandbox.Repo, 0o755); err != nil {
		t.Fatal(err)
	}
	return &contractB6Harness{run: &journeyRun{sandbox: sandbox, accumulator: newAccumulator()}, bin: bin}
}

// contractB6GitHarness is contractB6NewHarness with the repository laid out by
// the given fixtures (B3's baseRepo first).
func contractB6GitHarness(t *testing.T, fixtures []func(*Sandbox) error, replies ...contractB6Reply) *contractB6Harness {
	t.Helper()
	h := contractB6NewHarness(t, replies...)
	contractB6Fixtures(t, h.run.sandbox, append([]func(*Sandbox) error{baseRepo}, fixtures...)...)
	return h
}

func (h *contractB6Harness) repo() string { return h.run.sandbox.Repo }
func (h *contractB6Harness) root() string { return h.run.sandbox.Root }

// calls returns the argv of every counted invocation, in order.
func (h *contractB6Harness) calls() [][]string {
	out := [][]string{}
	for _, record := range h.run.accumulator.records {
		out = append(out, record.Args)
	}
	return out
}

func (h *contractB6Harness) modelRuns() []bool {
	out := []bool{}
	for _, record := range h.run.accumulator.records {
		out = append(out, record.ModelRun)
	}
	return out
}

// starts counts every process start, counted or not.
func (h *contractB6Harness) starts(t *testing.T) int {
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

func (h *contractB6Harness) cwdOf(t *testing.T, n int) string {
	t.Helper()
	return strings.TrimSpace(contractB6ReadFile(t, filepath.Join(h.bin, "cwd-"+strconv.Itoa(n))))
}

func contractB6RealPath(t *testing.T, path string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

func contractB6Argv(parts ...string) []string { return parts }

func contractB6EqualCalls(t *testing.T, h *contractB6Harness, want ...[]string) {
	t.Helper()
	got := h.calls()
	if len(want) == 0 {
		want = [][]string{}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("invocations:\n got %q\nwant %q", got, want)
	}
}

func contractB6ModelRuns(t *testing.T, h *contractB6Harness, want ...bool) {
	t.Helper()
	if got := h.modelRuns(); !reflect.DeepEqual(got, want) {
		t.Fatalf("model runs = %v, want %v", got, want)
	}
}

func contractB6ErrText(err error) string {
	if err == nil {
		return "<nil>"
	}
	return err.Error()
}

func contractB6WantErr(t *testing.T, err error, want string) {
	t.Helper()
	if got := contractB6ErrText(err); got != want {
		t.Fatalf("error:\n got %q\nwant %q", got, want)
	}
}

func contractB6WantErrPrefix(t *testing.T, err error, prefix string) {
	t.Helper()
	if got := contractB6ErrText(err); !strings.HasPrefix(got, prefix) {
		t.Fatalf("error:\n got %q\nwant prefix %q", got, prefix)
	}
}

func contractB6ReadFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func contractB6JSON(t *testing.T, value any) string {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func contractB6OK(stdout string) contractB6Reply { return contractB6Reply{stdout: stdout} }

// contractB6Arg is one transition argument with its printed token.
func contractB6Arg(name, value string) map[string]any {
	return map[string]any{"name": name, "value": value, "token": "--" + name + "=" + value}
}

// contractB6ReviewerInput is one reviewer-result collect slot bound to target
// sha256:target and revision rev-1, with extra arguments appended.
func contractB6ReviewerInput(lineage, lens, order, subject string, extra ...map[string]any) map[string]any {
	arguments := []any{contractB6Arg("lineage", lineage), contractB6Arg("target", "sha256:target"),
		contractB6Arg("expected-revision", "rev-1"), contractB6Arg("lens", lens), contractB6Arg("order", order)}
	for _, argument := range extra {
		arguments = append(arguments, argument)
	}
	return map[string]any{
		"name": "reviewer_result", "capture_operation": "review.capture-result",
		"arguments":        arguments,
		"artifact_subject": map[string]any{"subject_hash": subject},
	}
}

// contractB6CollectStatus is a STATUS envelope collecting the given inputs.
func contractB6CollectStatus(t *testing.T, lineage, state, reason string, paths []string, inputs ...map[string]any) string {
	t.Helper()
	return contractB6JSON(t, map[string]any{
		"authority":       map[string]any{"lineage_id": lineage, "state": state, "revision": "rev-1"},
		"target_identity": "sha256:target",
		"projection":      map[string]any{"paths": paths},
		"next_transition": map[string]any{"kind": "collect", "reason_code": reason, "collect": map[string]any{"inputs": inputs}},
	})
}

// contractB6AckStatus is a pending-acknowledgement STATUS for lineage.
func contractB6AckStatus(t *testing.T, lineage string) string {
	t.Helper()
	token := strings.Repeat("a", 64)
	command := "lsh review acknowledge-approved --cwd=/R --lineage=" + lineage + " --target=sha256:t --expected-revision=rev-a --token=" + token
	return contractB6JSON(t, map[string]any{
		"authority": map[string]any{"lineage_id": lineage, "state": "approved", "revision": "rev-a"}, "target_identity": "sha256:t",
		"next_transition": map[string]any{"kind": "execute", "reason_code": "approved_acknowledgement_required", "execute": map[string]any{
			"operation": "review.acknowledge-approved", "command": command,
			"arguments": []any{contractB6Arg("cwd", "/R"), contractB6Arg("lineage", lineage), contractB6Arg("target", "sha256:t"),
				contractB6Arg("expected-revision", "rev-a"), contractB6Arg("token", token)},
		}},
	})
}

// contractB6AckReplies are the seven replies B5's requireAtomicLineageAcknowledged
// needs to succeed for lineage.
func contractB6AckReplies(t *testing.T, lineage string) []contractB6Reply {
	t.Helper()
	pending := contractB6OK(contractB6AckStatus(t, lineage))
	return []contractB6Reply{pending, pending, {code: 1}, pending, contractB6OK(""), {code: 1}, contractB6OK(`{"entries":[]}`)}
}

// contractB6AckCalls are the argv of those seven invocations.
func contractB6AckCalls(h *contractB6Harness, lineage string) [][]string {
	status := contractB6Argv("review", "status", "--contract", reviewContractV2, "--next-transition", "--cwd", h.repo(), "--lineage", lineage)
	ack := func(token string) []string {
		return contractB6Argv("review", "acknowledge-approved", "--cwd=/R", "--lineage="+lineage, "--target=sha256:t", "--expected-revision=rev-a", "--token="+token)
	}
	real := ack(strings.Repeat("a", 64))
	return [][]string{status, status, ack(strings.Repeat("0", 64)), status, real, real, contractB6Argv("review", "status", "--cwd", h.repo())}
}

func contractB6Journey(t *testing.T, journeys []Journey, id string) Journey {
	t.Helper()
	for _, journey := range journeys {
		if journey.ID == id {
			return journey
		}
	}
	t.Fatalf("journey %s not found", id)
	return Journey{}
}

func contractB6Step(t *testing.T, journey Journey, name string) Step {
	t.Helper()
	for _, step := range journey.Steps {
		if step.Name == name {
			return step
		}
	}
	t.Fatalf("step %q not found in %s", name, journey.ID)
	return Step{}
}

// contractB6Sandbox is a real sandbox laid out by B2's newSandbox, with a
// resolved root.
func contractB6Sandbox(t *testing.T) *Sandbox {
	t.Helper()
	sandbox, err := newSandbox("/nonexistent/lsh", contractB6RealPath(t, t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	return sandbox
}

// contractB6Git runs git for the test itself, isolated from the user's and the
// system's configuration.
func contractB6Git(t *testing.T, sandbox *Sandbox, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "core.quotepath=false"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "HOME="+sandbox.Home, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_TRACE=")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v in %s: %v", args, dir, err)
	}
	return strings.TrimRight(string(out), "\n")
}

func contractB6Fixtures(t *testing.T, sandbox *Sandbox, fixtures ...func(*Sandbox) error) {
	t.Helper()
	for index, fixture := range fixtures {
		if err := fixture(sandbox); err != nil {
			t.Fatalf("fixture %d: %v", index, err)
		}
	}
}

// contractB6FuncName names a top-level function value, or "closure".
func contractB6FuncName(f any) string {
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
// Constants, capabilities, the retirement map and the live corpus
// ---------------------------------------------------------------------------

func TestContractB6Constants(t *testing.T) {
	got := map[string]string{
		"captureEvidenceDescriptorNormalLineage":     captureEvidenceDescriptorNormalLineage,
		"captureEvidenceDescriptorCorrectionLineage": captureEvidenceDescriptorCorrectionLineage,
		"targetedInspectionLineage":                  targetedInspectionLineage,
		"statusSchemaV6":                             statusSchemaV6,
		"statusSchemaV9":                             statusSchemaV9,
		"verificationEvidenceSchemaV1":               verificationEvidenceSchemaV1,
		"verificationEvidenceRecordSchemaV2":         verificationEvidenceRecordSchemaV2,
		"captureResultDryRunLineage":                 captureResultDryRunLineage,
		"findingIDPrefixScratchKey":                  findingIDPrefixScratchKey,
		"findingIDPrefixLineage":                     findingIDPrefixLineage,
		"frozenLineageTracked":                       frozenLineageTracked,
		"frozenLineageUntracked":                     frozenLineageUntracked,
		"frozenLineageDrift":                         frozenLineageDrift,
		"frozenLineageSource":                        frozenLineageSource,
		"frozenLineageChanged":                       frozenLineageChanged,
		"scopeChangedFixturePredecessor":             scopeChangedFixturePredecessor,
		"scopeChangedFixtureSuccessor":               scopeChangedFixtureSuccessor,
	}
	want := map[string]string{
		"captureEvidenceDescriptorNormalLineage":     "capture-evidence-v5-normal",
		"captureEvidenceDescriptorCorrectionLineage": "capture-evidence-v5-correction",
		"targetedInspectionLineage":                  "targeted-validator-inspection",
		"statusSchemaV6":                             "lsh.review-integration.status/v6",
		"statusSchemaV9":                             "lsh.review-integration.status/v9",
		"verificationEvidenceSchemaV1":               "https://lsh.dev/schema/review/verification-evidence/v1",
		"verificationEvidenceRecordSchemaV2":         "lsh.review-verification-evidence/v2",
		"captureResultDryRunLineage":                 "capture-result-dry-run",
		"findingIDPrefixScratchKey":                  "finding-id-prefix:",
		"findingIDPrefixLineage":                     "finding-id-prefix-discovery",
		"frozenLineageTracked":                       "internal/frozen.go",
		"frozenLineageUntracked":                     "docs/frozen-input.txt",
		"frozenLineageDrift":                         "docs/live-drift.txt",
		"frozenLineageSource":                        "package frozen\n\nfunc Value() int { return 1 }\n",
		"frozenLineageChanged":                       "package frozen\n\nfunc Value() int { return 2 }\n",
		"scopeChangedFixturePredecessor":             "issue-2618-high-risk-predecessor",
		"scopeChangedFixtureSuccessor":               "issue-2618-scope-changed-successor",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("constants:\n got %q\nwant %q", got, want)
	}
	if want := []string{"review-risk", "review-resilience", "review-readability", "review-reliability"}; !reflect.DeepEqual(scopeChangedFixtureLenses, want) {
		t.Fatalf("scopeChangedFixtureLenses = %q, want %q", scopeChangedFixtureLenses, want)
	}
}

func TestContractB6Capabilities(t *testing.T) {
	cases := []struct {
		name string
		got  *Capability
		verb string
		flag []string
	}{
		{"captureEvidenceDescriptorCapability", captureEvidenceDescriptorCapability, "review capture-evidence",
			[]string{"--repository-context", "--lineage", "--target", "--expected-revision", "--outcome", "--input"}},
		{"targetedInspectionCapability", targetedInspectionCapability, "review inspect-candidate",
			[]string{"--repository-context", "--lineage", "--target", "--expected-revision", "--purpose", "--request-hash", "--operation", "--path-index", "--side"}},
		{"frozenLineageStatusCapability", frozenLineageStatusCapability, "review status",
			[]string{"--cwd", "--contract", "--agent", "--lineage", "--next-transition", "--untracked-scope", "--expected-untracked-inventory", "--intended-untracked"}},
		{"scopeChangedFixtureCaptureCapability", scopeChangedFixtureCaptureCapability, "review capture-result",
			[]string{"--repository-context", "--lineage", "--target", "--expected-revision", "--lens", "--order", "--input"}},
	}
	for _, c := range cases {
		if c.got == nil || strings.Join(c.got.Verb, " ") != c.verb || !reflect.DeepEqual(c.got.Flags, c.flag) || c.got.Probe != nil {
			t.Errorf("%s = %+v, want verb %q flags %q and no probe", c.name, c.got, c.verb, c.flag)
		}
	}
}

const (
	contractB6J111 = "j111-approved-transaction-burns-and-shipped-gates-are-unmanaged"
	contractB6J114 = "j114-last-reviewer-capture-closes-and-burns"
	contractB6J110 = "j110-untracked-terminal-burn-and-unmanaged-staged-validation"
	contractB6J59  = "j59-current-status-and-start-ignore-sibling-worktree-transaction"
)

func TestContractB6RetirementMap(t *testing.T) {
	want := map[string]string{}
	for _, id := range []string{
		"j01-docs-happy-path", "j06-pre-push-after-publication", "j07-disabled-with-stale-receipts",
		"j32-recovery-of-a-recovery", "j33-escalate-then-recover", "j43-recovery-guard-rails-as-an-operator-meets-them",
		"j44-corrected-current-changes-delivery", "j45-completed-final-verification-retry", "j46-correction-required-staged-recovery",
		"j48-recovered-workspace-preserves-full-candidate-scope", "j50-candidate-decline-denies-generically-then-disabled",
		"j61-pre-pr-multi-segment-delivery-denies-without-composition", "j65-selectorless-committed-correction-continuation",
		"j76-scope-changed-four-lens-successor", "j82-reviewed-superset-pre-push-allows-unpublished-subset",
		"j83-pre-pr-moving-advertised-base-binds-merge-base", "j86-approved-base-diff-local-parent-merge-preserves-approved-receipt",
		"j90-explicit-frozen-reviewing-lineage-resumes-after-drift", "j94-escalated-changed-scope-negotiates-recovery",
		"j97-pre-push-preserves-ls-remote-failure", "j100-pre-push-unqualified-selector-ignores-unreachable-remote",
		"j03-kill-switch", "j04-size-does-not-escalate", "j30-kill-switch-flipped-mid-review", "j35-correction-budget-exactly-zero",
		"j67-v5-capture-evidence-correction-descriptor-executes", "j91-audited-abandon-preplan-over-budget-correction",
		"j95-targeted-validator-inspects-provider-bound-corrected-tree", "j47-disabled-mode-archives-discovered-scope-changed-authority",
		"j49-status-without-cwd-honors-kill-switch", "j96-sdd-same-parent-repository-edit-authority",
		"j107-sdd-approved-active-change-allows-shared-openspec-scaffolding", "j128-historical-verification-does-not-block-apply",
		"j108-sdd-post-review-verify-report-is-natively-bound", "j109-sdd-legacy-post-review-report-requires-current-attestation",
	} {
		want[id] = contractB6J111
	}
	for _, id := range []string{
		"j08-finalize-without-reviewer-results", "j09-finalize-without-evidence", "j16-detached-head",
		"j18-space-and-non-ascii-path", "j19-submodule-gitlink", "j20-symlink-candidate", "j21-mode-only-change",
		"j22-pure-rename", "j23-deletion-only", "j24-empty-file", "j25-no-trailing-newline", "j26-crlf-content",
		"j27-merge-in-progress", "j28-rebase-in-progress", "j29-cherry-pick-in-progress",
		"j66-v5-capture-evidence-descriptors-execute", "j85-review-parse-refusals-are-preflight", "j99-issue-2906-finalize-missing-contract",
	} {
		want[id] = contractB6J114
	}
	want["j15-linked-worktree"] = contractB6J59
	want["j98-sdd-flat-root-spec-is-discovered"] = contractB6J59
	want["j11-unborn-head"] = contractB6J110
	if len(want) != 56 {
		t.Fatalf("test table has %d entries, want 56", len(want))
	}
	if !reflect.DeepEqual(retiredAtomicJourneyReplacements, want) {
		t.Fatalf("retiredAtomicJourneyReplacements:\n got %q\nwant %q", retiredAtomicJourneyReplacements, want)
	}
	// Every replacement but j110 is a live journey; j110 exists nowhere.
	live := map[string]bool{}
	for _, journey := range Journeys() {
		live[journey.ID] = true
	}
	for _, id := range []string{contractB6J111, contractB6J114, contractB6J59} {
		if !live[id] {
			t.Errorf("replacement %s is not live", id)
		}
	}
	if live[contractB6J110] {
		t.Errorf("replacement %s unexpectedly live", contractB6J110)
	}
}

func TestContractB6RemoveRetiredAtomicJourneys(t *testing.T) {
	input := []Journey{{ID: "a"}, {ID: "j01-docs-happy-path"}, {ID: "b"}, {ID: "j111-approved-transaction-burns-and-shipped-gates-are-unmanaged"}, {ID: "j99-issue-2906-finalize-missing-contract"}, {ID: "a"}}
	before := append([]Journey{}, input...)
	got := removeRetiredAtomicJourneys(input)
	ids := []string{}
	for _, journey := range got {
		ids = append(ids, journey.ID)
	}
	if want := []string{"a", "b", contractB6J111, "a"}; !reflect.DeepEqual(ids, want) {
		t.Fatalf("kept %q, want %q", ids, want)
	}
	if !reflect.DeepEqual(input, before) {
		t.Fatal("the input slice was modified")
	}
	got[0].ID = "mutated"
	if input[0].ID != "a" {
		t.Fatal("result shares the input's backing array")
	}
	if empty := removeRetiredAtomicJourneys(nil); empty == nil || len(empty) != 0 {
		t.Fatalf("nil input = %#v, want an empty non-nil slice", empty)
	}
}

func contractB6AllJourneys() []Journey {
	var all []Journey
	for _, constructor := range []func() []Journey{atomicReviewJourneys, captureEvidenceDescriptorJourneys, captureResultDryRunJourneys,
		findingIDPrefixJourneys, frozenLineageResumeJourneys, scopeChangedFixtureJourneys} {
		all = append(all, constructor()...)
	}
	return all
}

func TestContractB6LiveJourneys(t *testing.T) {
	live := map[string]Journey{}
	for _, journey := range Journeys() {
		live[journey.ID] = journey
	}
	got := []string{}
	for _, journey := range contractB6AllJourneys() {
		_, isLive := live[journey.ID]
		if isLive {
			got = append(got, journey.ID)
		}
		if _, retired := retiredAtomicJourneyReplacements[journey.ID]; retired == isLive {
			t.Errorf("%s: retired=%t live=%t", journey.ID, retired, isLive)
		}
	}
	want := []string{contractB6J111, "j77-capture-result-input-preflight-is-read-only", "j78-lens-finding-id-prefix-discovery"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("live B6 journeys = %q, want %q", got, want)
	}
	// j111 declares no review mode itself; Journeys() gives it opted-in.
	if atomicReviewJourneys()[0].Review != reviewPreconditionUndeclared || live[contractB6J111].Review != reviewOptedIn {
		t.Fatalf("j111 review = %q raw, %q live", atomicReviewJourneys()[0].Review, live[contractB6J111].Review)
	}
}

// ---------------------------------------------------------------------------
// Journey declarations
// ---------------------------------------------------------------------------

type contractB6JourneyDecl struct {
	ID, Review, Title, Source string
	Steps                     []string
}

// contractB6DescribeSteps renders each step as
// "name | requires verb [flags] | argv | markers", evaluating Args for Repo /R.
// Markers name the top-level function a Fixture, Composite or After references
// ("closure" when built inline or by a factory).
func contractB6DescribeSteps(journey Journey) []string {
	sandbox := &Sandbox{Repo: "/R", Lineage: "L", Scratch: map[string]string{}}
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
			markers += " fixture=" + contractB6FuncName(step.Fixture)
		}
		if step.Composite != nil {
			markers += " composite=" + contractB6FuncName(step.Composite)
		}
		if step.After != nil {
			markers += " after=" + contractB6FuncName(step.After)
		}
		if step.AbortOnBlock || step.ByDesign != nil || step.Stdin != "" || step.Skip != nil || step.DeadEnd || step.ModelRun {
			markers += " OTHER"
		}
		out = append(out, fmt.Sprintf("%s | %s | %s |%s", step.Name, requires, args, markers))
	}
	return out
}

const (
	contractB6CapResult    = "review capture-result [--lineage --target --expected-revision --lens --order --input]"
	contractB6CapScope     = "review capture-result [--repository-context --lineage --target --expected-revision --lens --order --input]"
	contractB6CapDesc      = "review capture-evidence [--repository-context --lineage --target --expected-revision --outcome --input]"
	contractB6CapEvidence  = "review capture-evidence [--lineage --target --expected-revision --input]"
	contractB6CapStatus    = "review status [--next-transition --contract --cwd]"
	contractB6CapAtomic    = "review status [--cwd --contract --lineage --next-transition]"
	contractB6CapFrozen    = "review status [--cwd --contract --agent --lineage --next-transition --untracked-scope --expected-untracked-inventory --intended-untracked]"
	contractB6CapValidate  = "review validate [--cwd --gate]"
	contractB6CapResults   = "review finalize [--cwd --captured-results]"
	contractB6CapEvidd     = "review finalize [--cwd --captured-evidence]"
	contractB6CapCorrect   = "review finalize [--cwd --correction-lines]"
	contractB6CapValid     = "review finalize [--cwd --lineage --validation --captured-evidence]"
	contractB6CapRecover   = "review recover [--cwd --predecessor-lineage --expected-predecessor-revision --successor-lineage --disposition]"
	contractB6CapStart     = "review start [--cwd --lineage]"
	contractB6CapInspect   = "review inspect-candidate [--repository-context --lineage --target --expected-revision --purpose --request-hash --operation --path-index --side]"
	contractB6CapMode      = "review mode [--cwd --json]"
	contractB6NormalLin    = "capture-evidence-v5-normal"
	contractB6CorrectLin   = "capture-evidence-v5-correction"
	contractB6InspectLin   = "targeted-validator-inspection"
	contractB6PredLin      = "issue-2618-high-risk-predecessor"
	contractB6SuccLin      = "issue-2618-scope-changed-successor"
	contractB6FrozenAnchor = "j90-explicit-frozen-reviewing-lineage-resumes-after-drift"
)

var contractB6Declarations = []contractB6JourneyDecl{
	{contractB6J111, "",
		"#3797/#4453/#4405: initial printed START and canonical reviewer results end in acknowledgement; unchanged selectorless STATUS is terminal",
		"#3797 compact binding and #4453 terminal readback preserve canonical results before acknowledgement; #4405 replaces automatic post-burn START with target_already_acknowledged for the exact unchanged target. Explicit START is only for an intentionally independent review; delivery gates remain informational and unmanaged",
		[]string{
			"fixture: repository | - | - | fixture=baseRepo",
			"fixture: high-risk candidate | - | - | fixture=stageAtomicHighRiskCorrectionCandidate",
			"selectorless STATUS renders and executes the initial printed START | " + contractB6CapAtomic + " | - | composite=startAtomicBurnFromSelectorlessStatus",
			"capture every exact four-lens result; the last response exposes canonical results before acknowledgement | " + contractB6CapResult + " | - | composite=captureAtomicBurnReviewerSlots",
			"the exact acknowledgement leaves no reusable authority, receipt, or evidence | " + contractB6CapStatus + " | - | composite=closure",
			"all shipped gates are informational, non-deciding, and unmanaged | " + contractB6CapValidate + " | - | composite=requireAllUnmanagedShippedGates",
			"repeat selectorless STATUS for the exact unchanged target: terminal STOP target_already_acknowledged without START | " + contractB6CapAtomic + " | - | composite=requireAtomicBurnSelectorlessStatusTerminal",
		}},
	{"j66-v5-capture-evidence-descriptors-execute", "opted-in",
		"#3417: a normal STATUS v5 evidence descriptor captures the full selected lens set for its exact active lineage",
		"issue #2248 under #3417: provider-owned capture-evidence advances normal verification, then finalization burns the exact transaction",
		[]string{
			"fixture: repo | - | - | fixture=baseRepo",
			"fixture: stage normal code candidate | - | - | fixture=stageWaveCandidate",
			"start normal review with an exact active lineage | " + contractB6CapStart + " | review start --lineage " + contractB6NormalLin + " --cwd /R |",
			"capture the full selected lens set in STATUS order for the exact active lineage | " + contractB6CapResult + " | - | composite=closure",
			"finalize exact active-lineage reviewer results into validation | " + contractB6CapResults + " | review finalize --lineage " + contractB6NormalLin + " --captured-results=true --cwd /R | after=closure",
			"execute the exact active-lineage normal STATUS v5 capture-evidence descriptor | " + contractB6CapDesc + " | - | composite=captureV5NormalEvidenceDescriptor",
			"final evidence burns the advanced normal transaction | " + contractB6CapEvidd + " | - | composite=finalizeV5NormalReview",
		}},
	{"j67-v5-capture-evidence-correction-descriptor-executes", "opted-in",
		"#3417: a STATUS v5 correction evidence descriptor continues only the exact active lineage",
		"issue #2248 under #3417: provider-owned capture-evidence advances correction verification without selectorless authority reuse",
		[]string{
			"fixture: repo | - | - | fixture=baseRepo",
			"fixture: stage correction candidate | - | - | fixture=stageCaptureEvidenceDescriptorCorrection",
			"start correction review with an exact active lineage | " + contractB6CapStart + " | review start --lineage " + contractB6CorrectLin + " --cwd /R |",
			"capture correction finding and the full selected lens set for the exact active lineage | " + contractB6CapResult + " | - | composite=closure",
			"finalize reviewer results into correction-required | " + contractB6CapResults + " | review finalize --lineage " + contractB6CorrectLin + " --captured-results=true --cwd /R | after=closure",
			"forecast the bounded correction | " + contractB6CapCorrect + " | review finalize --lineage " + contractB6CorrectLin + " --correction-lines 2 --cwd /R |",
			"fixture: correct the reviewed candidate | - | - | fixture=writeCorrectedCandidate",
			"execute the correction STATUS v5 capture-evidence descriptor | " + contractB6CapDesc + " | - | composite=captureV5CorrectionEvidenceDescriptor",
			"execute the advanced targeted-validation finalize descriptor | " + contractB6CapValid + " | - | composite=completeV5DescriptorCorrection",
		}},
	{"j95-targeted-validator-inspects-provider-bound-corrected-tree", "opted-in",
		"#3417: a targeted validator inspects an exact active-lineage corrected tree through live worktree drift",
		"issue #2945 under #3417: corrected targeted validation inspects only the provider-bound immutable candidate of its exact active lineage",
		[]string{
			"fixture: repo | - | - | fixture=baseRepo",
			"fixture: stage correction candidate | - | - | fixture=stageCaptureEvidenceDescriptorCorrection",
			"start correction review with an exact active lineage | " + contractB6CapStart + " | review start --lineage " + contractB6InspectLin + " --cwd /R |",
			"capture correction finding and the full selected lens set for the exact active lineage | " + contractB6CapResult + " | - | composite=closure",
			"finalize reviewer results into correction-required | " + contractB6CapResults + " | review finalize --lineage " + contractB6InspectLin + " --captured-results=true --cwd /R |",
			"forecast the bounded correction | " + contractB6CapCorrect + " | review finalize --lineage " + contractB6InspectLin + " --correction-lines 2 --cwd /R |",
			"fixture: correct the reviewed candidate | - | - | fixture=writeCorrectedCandidate",
			"execute the correction STATUS v5 capture-evidence descriptor | " + contractB6CapDesc + " | - | composite=captureJ95Evidence",
			"inspect frozen correction after live drift and refuse drifted FINALIZE | " + contractB6CapInspect + " | - | composite=inspectJ95CorrectedCandidate",
			"finalize after restoring the corrected candidate | " + contractB6CapValid + " | - | composite=completeJ95Correction",
		}},
	{"j77-capture-result-input-preflight-is-read-only", "opted-in",
		"#3417: capture-result preflight validates an exact active-lineage admission without persistence",
		"issue #2630 under #3417: preflight validates the exact active lineage, revision, target, and reviewer input without persistence",
		[]string{
			"fixture: repo | - | - | fixture=baseRepo",
			"fixture: stage ordinary code | - | - | fixture=stageOrdinaryCode",
			"review start with an exact active lineage | " + contractB6CapStart + " | review start --lineage capture-result-dry-run --cwd /R | after=rememberLineage",
			"exact active-lineage dry-run admission then real capture | " + contractB6CapResult + " | - | composite=exerciseCaptureResultDryRun",
		}},
	{"j78-lens-finding-id-prefix-discovery", "opted-in",
		"#3587: an exact active-lineage reviewer discovers lens finding-ID prefixes before native admission",
		"issue #1844 under #3587: exact active-lineage STATUS binds every discovered finding-ID prefix before native admission",
		[]string{
			"fixture: repo | - | - | fixture=baseRepo",
			"fixture: stage high-risk code | - | - | fixture=stageAuthCode",
			"review start with an exact active lineage discloses canonical prefixes | " + contractB6CapStart + " | review start --lineage finding-id-prefix-discovery --cwd /R | after=rememberFindingIDPrefixes",
			"capture explicit IDs from the exact active-lineage STATUS prefixes | " + contractB6CapResult + " | - | composite=closure",
		}},
	{contractB6FrozenAnchor, "opted-in",
		"Explicit frozen reviewing lineage resumes its pending slot after live workspace drift",
		"issue #2016: explicit compact-v2 selection resumes only immutable pending review input, never live workspace drift",
		[]string{
			"fixture: repository | - | - | fixture=baseRepo",
			"clear any clone-local review override (a clone may only ever assert off) | " + contractB6CapMode + " | review mode enable --scope clone --json --cwd /R |",
			"v2 Claude Code frozen review resumes after tracked and intended-untracked drift | " + contractB6CapFrozen + " | - | composite=exerciseFrozenLineageResume",
		}},
	{"j76-scope-changed-four-lens-successor", "opted-in",
		"Scope-changed high-risk successor: all four exact lens slots admit and reach approval",
		"issue #2618: a bounded correction recovery must not strand resilience or readability capture slots",
		[]string{
			"fixture: repository | - | - | fixture=baseRepo",
			"fixture: stage high-risk auth candidate | - | - | fixture=stageAuthCode",
			"start original high-risk four-lens review | " + contractB6CapStart + " | review start --lineage " + contractB6PredLin + " --cwd /R |",
			"capture three critical findings and the fourth original lens | " + contractB6CapScope + " | - | composite=captureScopeChangedFixturePredecessor",
			"finalize original review into correction-required | " + contractB6CapResults + " | review finalize --lineage " + contractB6PredLin + " --captured-results=true --cwd /R | after=closure",
			"forecast one bounded correction | " + contractB6CapCorrect + " | review finalize --lineage " + contractB6PredLin + " --correction-lines 2 --cwd /R | after=closure",
			"fixture: apply bounded correction and expand its scope | - | - | fixture=applyScopeChangedFixtureCorrection",
			"recover scope-changed successor | " + contractB6CapRecover + " | - | composite=recoverScopeChangedFixtureSuccessor",
			"reject malformed and unbound successor output without consuming its slot | " + contractB6CapScope + " | - | composite=rejectScopeChangedFixtureNegativeControls",
			"capture all four exact successor slots | " + contractB6CapScope + " | - | composite=captureScopeChangedFixtureSuccessor",
			"finalize successor reviewer results | " + contractB6CapResults + " | review finalize --lineage " + contractB6SuccLin + " --captured-results=true --cwd /R | after=closure",
			"capture successor verification evidence | " + contractB6CapEvidence + " | - | composite=closure",
			"approve the recovered successor | " + contractB6CapEvidd + " | review finalize --lineage " + contractB6SuccLin + " --captured-evidence=true --cwd /R | after=closure",
			"terminal post-apply gate allows successor | " + contractB6CapValidate + " | review validate --lineage " + contractB6SuccLin + " --gate post-apply --cwd /R |",
		}},
}

func TestContractB6JourneyDeclarations(t *testing.T) {
	counts := map[string]int{
		"atomicReviewJourneys": len(atomicReviewJourneys()), "captureEvidenceDescriptorJourneys": len(captureEvidenceDescriptorJourneys()),
		"captureResultDryRunJourneys": len(captureResultDryRunJourneys()), "findingIDPrefixJourneys": len(findingIDPrefixJourneys()),
		"frozenLineageResumeJourneys": len(frozenLineageResumeJourneys()), "scopeChangedFixtureJourneys": len(scopeChangedFixtureJourneys()),
	}
	if want := map[string]int{"atomicReviewJourneys": 1, "captureEvidenceDescriptorJourneys": 3, "captureResultDryRunJourneys": 1,
		"findingIDPrefixJourneys": 1, "frozenLineageResumeJourneys": 1, "scopeChangedFixtureJourneys": 1}; !reflect.DeepEqual(counts, want) {
		t.Fatalf("constructor sizes = %v, want %v", counts, want)
	}
	journeys := contractB6AllJourneys()
	if len(journeys) != len(contractB6Declarations) {
		t.Fatalf("%d journeys, want %d", len(journeys), len(contractB6Declarations))
	}
	for index, journey := range journeys {
		want := contractB6Declarations[index]
		if journey.ID != want.ID || string(journey.Review) != want.Review || journey.Title != want.Title || journey.Source != want.Source {
			t.Errorf("journey %d = %q %q %q %q, want %q %q %q %q", index, journey.ID, journey.Review, journey.Title, journey.Source, want.ID, want.Review, want.Title, want.Source)
		}
		if got := contractB6DescribeSteps(journey); !reflect.DeepEqual(got, want.Steps) {
			t.Errorf("%s steps:\n got %q\nwant %q", journey.ID, got, want.Steps)
		}
	}
	// Each constructor builds a fresh slice.
	first := captureEvidenceDescriptorJourneys()
	first[0].ID = "mutated"
	if captureEvidenceDescriptorJourneys()[0].ID == "mutated" {
		t.Fatal("captureEvidenceDescriptorJourneys shares its slice between calls")
	}
	// The capability pointers are the shared vars, so other units' declarations
	// of the same var stay comparable.
	j111 := atomicReviewJourneys()[0]
	if j111.Steps[2].Requires != atomicReviewStatusCapability || j111.Steps[6].Requires != atomicReviewStatusCapability ||
		frozenLineageResumeJourneys()[0].Steps[2].Requires != frozenLineageStatusCapability {
		t.Fatal("steps do not reference the shared capability vars")
	}
	if err := validateCorpus(declareCoreJourneyReviewModes(journeys)); err != nil {
		t.Fatalf("validateCorpus: %v", err)
	}
}

// TestContractB6InlineSteps pins which helper and which arguments each inline
// closure uses, by driving it into a known first invocation and failure
// against the stand-in.
func TestContractB6InlineSteps(t *testing.T) {
	refused := contractB6Reply{code: 1, stderr: "refused"}
	atomicStatus := func(h *contractB6Harness, lineage string) []string {
		return contractB6Argv("review", "status", "--contract", reviewContractV2, "--next-transition", "--cwd", h.repo(), "--lineage", lineage)
	}

	// j111: the acknowledgement step uses the remembered sandbox lineage.
	h := contractB6NewHarness(t, refused)
	h.run.sandbox.Lineage = "remembered"
	step := contractB6Step(t, atomicReviewJourneys()[0], "the exact acknowledgement leaves no reusable authority, receipt, or evidence")
	contractB6WantErr(t, step.Composite(h.run), "atomic STATUS exited 1: refused")
	contractB6EqualCalls(t, h, atomicStatus(h, "remembered"))

	// j66, j67, j95, j78: exact selected-slot and finding-prefix captures for
	// their constant lineages.
	for _, c := range []struct {
		journey, step, lineage string
	}{
		{"j66-v5-capture-evidence-descriptors-execute", "capture the full selected lens set in STATUS order for the exact active lineage", contractB6NormalLin},
		{"j67-v5-capture-evidence-correction-descriptor-executes", "capture correction finding and the full selected lens set for the exact active lineage", contractB6CorrectLin},
		{"j95-targeted-validator-inspects-provider-bound-corrected-tree", "capture correction finding and the full selected lens set for the exact active lineage", contractB6InspectLin},
		{"j78-lens-finding-id-prefix-discovery", "capture explicit IDs from the exact active-lineage STATUS prefixes", findingIDPrefixLineage},
	} {
		h := contractB6NewHarness(t, refused)
		step := contractB6Step(t, contractB6Journey(t, contractB6AllJourneys(), c.journey), c.step)
		contractB6WantErr(t, step.Composite(h.run), "atomic STATUS exited 1: refused")
		contractB6EqualCalls(t, h, atomicStatus(h, c.lineage))
	}
	// The j67 and j95 captures ask for the blocking finding, j66 does not:
	// the first payload differs.
	slot := contractB6CollectStatus(t, contractB6CorrectLin, "reviewing", "reviewer_results_required", []string{"candidate.go"},
		contractB6ReviewerInput(contractB6CorrectLin, "review-risk", "0", "sha256:subject-0"))
	h = contractB6NewHarness(t, contractB6OK(slot), contractB6OK(slot), refused)
	step = contractB6Step(t, contractB6Journey(t, contractB6AllJourneys(), "j67-v5-capture-evidence-correction-descriptor-executes"), "capture correction finding and the full selected lens set for the exact active lineage")
	contractB6WantErr(t, step.Composite(h.run), "capture selected reviewer slot 0: refused")
	if got := contractB6ReadFile(t, filepath.Join(h.root(), "exact-selected-reviewer-0.json")); !strings.Contains(got, `"severity":"CRITICAL"`) {
		t.Fatalf("j67 first payload = %s", got)
	}

	// j76: the evidence step reads the successor's v2 STATUS first.
	h = contractB6NewHarness(t, contractB6OK(`{"next_transition":{"kind":"stop"}}`))
	step = contractB6Step(t, scopeChangedFixtureJourneys()[0], "capture successor verification evidence")
	if err := step.Composite(h.run); err != nil {
		t.Fatal(err)
	}
	contractB6EqualCalls(t, h, contractB6Argv("review", "status", "--cwd", h.repo(), "--contract", reviewContractV2, "--next-transition", "--lineage", contractB6SuccLin))

	// The After closures are B5's requireReviewState with these arguments.
	for _, c := range []struct {
		journey, step, lineage, state string
	}{
		{"j66-v5-capture-evidence-descriptors-execute", "finalize exact active-lineage reviewer results into validation", contractB6NormalLin, "validating"},
		{"j67-v5-capture-evidence-correction-descriptor-executes", "finalize reviewer results into correction-required", contractB6CorrectLin, "correction_required"},
		{"j76-scope-changed-four-lens-successor", "finalize original review into correction-required", contractB6PredLin, "correction_required"},
		{"j76-scope-changed-four-lens-successor", "forecast one bounded correction", contractB6PredLin, "correction_required"},
		{"j76-scope-changed-four-lens-successor", "finalize successor reviewer results", contractB6SuccLin, "validating"},
		{"j76-scope-changed-four-lens-successor", "approve the recovered successor", contractB6SuccLin, "approved"},
	} {
		step := contractB6Step(t, contractB6Journey(t, contractB6AllJourneys(), c.journey), c.step)
		if err := step.After(nil, Observation{Stdout: `{"lineage_id":"` + c.lineage + `","state":"` + c.state + `"}`}); err != nil {
			t.Errorf("%s / %s: %v", c.journey, c.step, err)
		}
		contractB6WantErr(t, step.After(nil, Observation{Stdout: `{"lineage_id":"x","state":"y"}`}),
			fmt.Sprintf("review operation = %+v, want lineage %q state %q", waveOperationResult{LineageID: "x", State: "y"}, c.lineage, c.state))
	}
}

// ---------------------------------------------------------------------------
// j111 and the shared atomic checks
// ---------------------------------------------------------------------------

func TestContractB6RequirePendingApproval(t *testing.T) {
	check := requirePendingApproval("L")
	for _, stdout := range []string{
		`{"action":"burned","lineage_id":"L","state":"approved"}`,
		`{"action":"Approved and BURNT","lineage_id":"L","state":"approved","receipt_path":""}`,
	} {
		// The exit code is not read.
		if err := check(nil, Observation{ExitCode: 3, Stdout: stdout}); err != nil {
			t.Fatalf("%s: %v", stdout, err)
		}
	}
	for _, c := range []struct{ stdout, want string }{
		{`{"action":"burned","lineage_id":"M","state":"approved"}`, "burned approval = {Action:burned LineageID:M State:approved ReceiptPath:}, want approved #3417 terminal action without a receipt path"},
		{`{"action":"burned","lineage_id":"L","state":"validating"}`, "burned approval = {Action:burned LineageID:L State:validating ReceiptPath:}, want approved #3417 terminal action without a receipt path"},
		{`{"action":"approved","lineage_id":"L","state":"approved"}`, "burned approval = {Action:approved LineageID:L State:approved ReceiptPath:}, want approved #3417 terminal action without a receipt path"},
		{`{"action":"burned","lineage_id":"L","state":"approved","receipt_path":"/r"}`, "burned approval = {Action:burned LineageID:L State:approved ReceiptPath:/r}, want approved #3417 terminal action without a receipt path"},
		{``, "parse burned approval: unexpected end of JSON input"},
	} {
		contractB6WantErr(t, check(nil, Observation{Stdout: c.stdout}), c.want)
	}
}

func TestContractB6RequireUnmanagedShippedGate(t *testing.T) {
	good := `{"result":"invalidated","allowed":false,"delivery":"unmanaged","context":{"gate":"pre-push"}}`
	if err := requireUnmanagedShippedGate(Observation{Stdout: good}, "pre-push"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		observation Observation
		want        string
	}{
		{Observation{ExitCode: 1, Stdout: good}, "shipped gate = exit 1 payload={Result:invalidated Allowed:false Delivery:unmanaged Context:map[gate:pre-push]}, want informational unmanaged pre-push"},
		{Observation{Stdout: strings.Replace(good, `"invalidated"`, `"valid"`, 1)}, "shipped gate = exit 0 payload={Result:valid Allowed:false Delivery:unmanaged Context:map[gate:pre-push]}, want informational unmanaged pre-push"},
		{Observation{Stdout: strings.Replace(good, `false`, `true`, 1)}, "shipped gate = exit 0 payload={Result:invalidated Allowed:true Delivery:unmanaged Context:map[gate:pre-push]}, want informational unmanaged pre-push"},
		{Observation{Stdout: strings.Replace(good, `"unmanaged"`, `"managed"`, 1)}, "shipped gate = exit 0 payload={Result:invalidated Allowed:false Delivery:managed Context:map[gate:pre-push]}, want informational unmanaged pre-push"},
		{Observation{Stdout: strings.Replace(good, `{"gate":"pre-push"}`, `{"gate":"pre-push","x":1}`, 1)}, "shipped gate = exit 0 payload={Result:invalidated Allowed:false Delivery:unmanaged Context:map[gate:pre-push x:1]}, want informational unmanaged pre-push"},
		{Observation{Stdout: strings.Replace(good, `"pre-push"`, `"pre-pr"`, 1)}, "shipped gate = exit 0 payload={Result:invalidated Allowed:false Delivery:unmanaged Context:map[gate:pre-pr]}, want informational unmanaged pre-push"},
		{Observation{Stdout: strings.Replace(good, `}}`, `},"note":"No Receipt"}`, 1)}, `shipped unmanaged gate retained deciding "receipt": ` + strings.Replace(good, `}}`, `},"note":"No Receipt"}`, 1)},
		{Observation{Stdout: strings.Replace(good, `}}`, `},"lineage_id":""}`, 1)}, `shipped unmanaged gate retained deciding "lineage": ` + strings.Replace(good, `}}`, `},"lineage_id":""}`, 1)},
		{Observation{Stdout: strings.Replace(good, `}}`, `},"APPROVAL":null}`, 1)}, `shipped unmanaged gate retained deciding "approval": ` + strings.Replace(good, `}}`, `},"APPROVAL":null}`, 1)},
		{Observation{Stdout: "nope"}, "parse informational shipped gate: invalid character 'o' in literal null (expecting 'u')"},
	} {
		contractB6WantErr(t, requireUnmanagedShippedGate(c.observation, "pre-push"), c.want)
	}
}

func contractB6Gate(gate string) contractB6Reply {
	return contractB6OK(`{"result":"invalidated","allowed":false,"delivery":"unmanaged","context":{"gate":"` + gate + `"}}`)
}

func TestContractB6RequireAllUnmanagedShippedGates(t *testing.T) {
	gates := []string{"post-apply", "pre-commit", "pre-push", "pre-pr", "release"}
	replies := []contractB6Reply{}
	for _, gate := range gates {
		replies = append(replies, contractB6Gate(gate))
	}
	h := contractB6NewHarness(t, replies...)
	if err := requireAllUnmanagedShippedGates(h.run); err != nil {
		t.Fatal(err)
	}
	want := [][]string{}
	for _, gate := range gates {
		want = append(want, contractB6Argv("review", "validate", "--gate", gate, "--cwd", h.repo()))
	}
	contractB6EqualCalls(t, h, want...)
	contractB6ModelRuns(t, h, false, false, false, false, false)
	// The first failing gate stops the walk.
	h = contractB6NewHarness(t, replies[0], contractB6Gate("post-apply"))
	contractB6WantErrPrefix(t, requireAllUnmanagedShippedGates(h.run), "shipped gate = exit 0 payload=")
	if len(h.calls()) != 2 {
		t.Fatalf("calls = %q", h.calls())
	}
}

// contractB6StartStatus is a selectorless STATUS offering a runnable START.
func contractB6StartStatus(t *testing.T, lineage string) string {
	t.Helper()
	return contractB6JSON(t, map[string]any{"target_identity": "sha256:t", "next_transition": map[string]any{"kind": "execute", "execute": map[string]any{
		"operation": "review.start", "command": "lsh review start --lineage " + lineage + " --consent=relay",
		"arguments": []any{contractB6Arg("lineage", lineage)}}}})
}

func contractB6FourLensStatus(t *testing.T, lineage string) string {
	t.Helper()
	inputs := []map[string]any{}
	for index, lens := range contractB6Lenses {
		inputs = append(inputs, contractB6ReviewerInput(lineage, lens, strconv.Itoa(index), "sha256:subject-"+strconv.Itoa(index)))
	}
	return contractB6CollectStatus(t, lineage, "reviewing", "reviewer_results_required", []string{"candidate.go"}, inputs...)
}

var contractB6Lenses = []string{"review-risk", "review-resilience", "review-readability", "review-reliability"}

func TestContractB6StartAtomicBurnFromSelectorlessStatus(t *testing.T) {
	created := contractB6OK(`{"action":"created","lineage_id":"burn-1","state":"reviewing"}`)
	four := contractB6OK(contractB6FourLensStatus(t, "burn-1"))
	h := contractB6NewHarness(t, contractB6OK(contractB6StartStatus(t, "burn-1")), created, four, four)
	if err := startAtomicBurnFromSelectorlessStatus(h.run); err != nil {
		t.Fatal(err)
	}
	status := contractB6Argv("review", "status", "--contract", reviewContractV2, "--next-transition", "--cwd", h.repo())
	contractB6EqualCalls(t, h, status, contractB6Argv("review", "start", "--lineage", "burn-1", "--consent=relay"),
		append(append([]string{}, status...), "--lineage", "burn-1"), append(append([]string{}, status...), "--lineage", "burn-1"))
	if h.run.sandbox.Lineage != "burn-1" || !reflect.DeepEqual(h.run.sandbox.Scratch, map[string]string{
		"atomic-burn-initial-binding": "burn-1", "atomic-burn-target-identity": "sha256:target"}) {
		t.Fatalf("lineage %q scratch %q", h.run.sandbox.Lineage, h.run.sandbox.Scratch)
	}

	h = contractB6NewHarness(t, contractB6OK(`{"next_transition":{"kind":"stop"}}`))
	contractB6WantErrPrefix(t, startAtomicBurnFromSelectorlessStatus(h.run), "initial selectorless START: selectorless STATUS = {Kind:stop ")
	if h.run.sandbox.Lineage != "" || len(h.run.sandbox.Scratch) != 0 {
		t.Fatal("a failed START recorded a lineage")
	}
	// The lineage and initial binding are recorded before the target is read.
	h = contractB6NewHarness(t, contractB6OK(contractB6StartStatus(t, "burn-1")), created, contractB6OK(`{}`))
	contractB6WantErr(t, startAtomicBurnFromSelectorlessStatus(h.run), "initial transaction has no target identity")
	if h.run.sandbox.Lineage != "burn-1" || h.run.sandbox.Scratch["atomic-burn-initial-binding"] != "burn-1" || h.run.sandbox.Scratch["atomic-burn-target-identity"] != "" {
		t.Fatalf("lineage %q scratch %q", h.run.sandbox.Lineage, h.run.sandbox.Scratch)
	}
	h = contractB6NewHarness(t, contractB6OK(contractB6StartStatus(t, "burn-1")), created, contractB6Reply{code: 2, stderr: "gone"})
	contractB6WantErr(t, startAtomicBurnFromSelectorlessStatus(h.run), "atomic STATUS exited 2: gone")
	three := contractB6CollectStatus(t, "burn-1", "reviewing", "reviewer_results_required", nil,
		contractB6ReviewerInput("burn-1", "a", "0", "s"), contractB6ReviewerInput("burn-1", "b", "1", "s"), contractB6ReviewerInput("burn-1", "c", "2", "s"))
	h = contractB6NewHarness(t, contractB6OK(contractB6StartStatus(t, "burn-1")), created, four, contractB6OK(three))
	contractB6WantErrPrefix(t, startAtomicBurnFromSelectorlessStatus(h.run), "post-burn STATUS = authority={LineageID:burn-1 State:reviewing Revision:rev-1} transition={Kind:collect ReasonCode:reviewer_results_required ")
}

func TestContractB6RequireExplicitAtomicFourLensStatusFor(t *testing.T) {
	h := contractB6NewHarness(t, contractB6OK(contractB6FourLensStatus(t, "L")))
	if err := requireExplicitAtomicFourLensStatusFor(h.run, "L"); err != nil {
		t.Fatal(err)
	}
	for _, status := range []string{
		strings.Replace(contractB6FourLensStatus(t, "L"), `"reviewing"`, `"approved"`, 1),
		strings.Replace(contractB6FourLensStatus(t, "L"), `"reviewer_results_required"`, `"other"`, 1),
		strings.Replace(contractB6FourLensStatus(t, "L"), `"kind":"collect"`, `"kind":"stop"`, 1),
		strings.Replace(contractB6FourLensStatus(t, "L"), `"lineage_id":"L"`, `"lineage_id":"M"`, 1),
	} {
		h := contractB6NewHarness(t, contractB6OK(status))
		contractB6WantErrPrefix(t, requireExplicitAtomicFourLensStatusFor(h.run, "L"), "post-burn STATUS = authority=")
	}
}

func contractB6LastCaptureClosure(t *testing.T) string {
	t.Helper()
	results := []any{}
	for _, lens := range contractB6Lenses {
		results = append(results, map[string]any{"lens": lens, "findings": []any{},
			"evidence": []string{"inspected the complete frozen candidate scope named by the capture binding"}, "result_hash": "sha256:" + strings.Repeat("a", 64)})
	}
	return contractB6JSON(t, map[string]any{"schema": "lsh.review-last-event-closure/v1", "state": "approved", "acknowledgement": map[string]any{"token": "t"}, "reviewer_results": results})
}

func TestContractB6CaptureAtomicBurnReviewerSlots(t *testing.T) {
	h := contractB6NewHarness(t)
	contractB6WantErr(t, captureAtomicBurnReviewerSlots(h.run), "atomic burn journey has no selectorless START lineage")
	if lineage, err := atomicBurnLineageFor(h.run); lineage != "" || contractB6ErrText(err) != "atomic burn journey has no selectorless START lineage" {
		t.Fatalf("atomicBurnLineageFor = %q, %v", lineage, err)
	}

	replies := []contractB6Reply{}
	for index, lens := range contractB6Lenses {
		order := strconv.Itoa(index)
		replies = append(replies, contractB6OK(contractB6CollectStatus(t, "L", "reviewing", "reviewer_results_required", []string{"candidate.go"},
			contractB6ReviewerInput("L", lens, order, "sha256:subject-"+order))))
		if index < 3 {
			replies = append(replies, contractB6OK(`{"admission_decision":"completed"}`))
		}
	}
	h = contractB6NewHarness(t, append(replies, contractB6OK(contractB6LastCaptureClosure(t)))...)
	h.run.sandbox.Lineage = "L"
	if err := captureAtomicBurnReviewerSlots(h.run); err != nil {
		t.Fatal(err)
	}
	contractB6ModelRuns(t, h, false, true, false, true, false, true, false, true)
	if got := contractB6ReadFile(t, filepath.Join(h.root(), "atomic-reviewer-0.json")); !strings.Contains(got, `"findings":[]`) {
		t.Fatalf("j111 captures carry no finding, got %s", got)
	}
	// The last capture is judged by B5's canonical-result readback.
	h = contractB6NewHarness(t, append(replies, contractB6OK(`{"schema":"other"}`))...)
	h.run.sandbox.Lineage = "L"
	contractB6WantErrPrefix(t, captureAtomicBurnReviewerSlots(h.run), "final reviewer capture closure = ")
}

func TestContractB6RequireAtomicBurnSelectorlessStatusTerminal(t *testing.T) {
	h := contractB6NewHarness(t)
	contractB6WantErr(t, requireAtomicBurnSelectorlessStatusTerminal(h.run), "atomic burn journey did not record the burned selectorless binding and target")
	h.run.sandbox.Scratch["atomic-burn-initial-binding"] = "L"
	contractB6WantErr(t, requireAtomicBurnSelectorlessStatusTerminal(h.run), "atomic burn journey did not record the burned selectorless binding and target")
	if len(h.calls()) != 0 {
		t.Fatal("STATUS ran without a recorded binding")
	}

	terminal := `{"target_identity":"T","next_transition":{"kind":"stop","reason_code":"target_already_acknowledged"}}`
	run := func(stdout string) (*contractB6Harness, error) {
		h := contractB6NewHarness(t, contractB6OK(stdout))
		h.run.sandbox.Scratch["atomic-burn-initial-binding"] = "L"
		h.run.sandbox.Scratch["atomic-burn-target-identity"] = "T"
		return h, requireAtomicBurnSelectorlessStatusTerminal(h.run)
	}
	h, err := run(terminal)
	if err != nil {
		t.Fatal(err)
	}
	contractB6EqualCalls(t, h, contractB6Argv("review", "status", "--contract", reviewContractV2, "--next-transition", "--cwd", h.repo()))
	for _, broken := range []string{
		strings.Replace(terminal, `"T"`, `"U"`, 1),
		strings.Replace(terminal, `"stop"`, `"execute"`, 1),
		strings.Replace(terminal, `"target_already_acknowledged"`, `"other"`, 1),
		strings.Replace(terminal, `{"target_identity"`, `{"authority":{"lineage_id":"L"},"target_identity"`, 1),
		strings.Replace(terminal, `{"target_identity"`, `{"authority":{"state":"approved"},"target_identity"`, 1),
		strings.Replace(terminal, `{"target_identity"`, `{"authority":{"revision":"r"},"target_identity"`, 1),
		strings.Replace(terminal, `"reason_code"`, `"execute":{"operation":"review.start"},"reason_code"`, 1),
		strings.Replace(terminal, `"reason_code"`, `"execute":{"command":"lsh review start"},"reason_code"`, 1),
		strings.Replace(terminal, `"reason_code"`, `"execute":{"arguments":[{}]},"reason_code"`, 1),
		strings.Replace(terminal, `"reason_code"`, `"collect":{"inputs":[{}]},"reason_code"`, 1),
		strings.Replace(terminal, `"reason_code"`, `"continuation":{},"reason_code"`, 1),
	} {
		_, err := run(broken)
		contractB6WantErrPrefix(t, err, "selectorless STATUS after burn = ")
		if !strings.HasSuffix(contractB6ErrText(err), `, want authority-free terminal target_already_acknowledged for "T" without START`) {
			t.Fatalf("error = %v", err)
		}
	}
	_, err = run("")
	contractB6WantErr(t, err, "parse atomic STATUS: unexpected end of JSON input")
}

// ---------------------------------------------------------------------------
// Capture-evidence descriptor journeys (j66, j67, j95)
// ---------------------------------------------------------------------------

func TestContractB6StageCaptureEvidenceDescriptorCorrection(t *testing.T) {
	sandbox := contractB6Sandbox(t)
	contractB6Fixtures(t, sandbox, baseRepo, stageCaptureEvidenceDescriptorCorrection)
	if got := contractB6Git(t, sandbox, sandbox.Repo, "status", "--porcelain"); got != "A  candidate.go" {
		t.Fatalf("status = %q", got)
	}
	if got := contractB6ReadFile(t, filepath.Join(sandbox.Repo, "candidate.go")); got != "package candidate\n\nfunc value() int { return 3 }\n" {
		t.Fatalf("candidate.go = %q", got)
	}
	other := contractB6Sandbox(t)
	contractB6Fixtures(t, other, baseRepo)
	if err := other.write(filepath.Join(other.Repo, "a.txt"), "a\n"); err != nil {
		t.Fatal(err)
	}
	contractB6Git(t, other, other.Repo, "add", "a.txt")
	contractB6WantErr(t, stageCaptureEvidenceDescriptorCorrection(other), `v5 correction fixture paths = "a.txt\ncandidate.go", <nil>`)
}

var contractB6DescriptorTokens = []string{"--lineage=L", "--expected-revision=rev-1", "--target=sha256:t", "--repository-context=ctx", "--outcome={{outcome}}", "--input={{input}}"}

// contractB6EvidenceStatus is a v9 STATUS publishing a capture-evidence
// descriptor for lineage L.
func contractB6EvidenceStatus(t *testing.T, tokens []string, values ...map[string]any) string {
	t.Helper()
	if values == nil {
		values = []map[string]any{
			{"slot": "outcome", "domain": "verification_outcome", "allowed_values": []string{"passed", "verification_failed", "procedural_tooling_failed"}, "substitution_location": 4},
			{"slot": "input", "domain": "artifact_path_or_stdin", "schema": verificationEvidenceSchemaV1, "substitution_location": 5},
		}
	}
	return contractB6JSON(t, map[string]any{
		"schema":    "lsh.review-integration.status/v9",
		"authority": map[string]any{"lineage_id": "L", "state": "validating", "revision": "rev-1"},
		"next_transition": map[string]any{"kind": "collect", "reason_code": "verification_evidence_required", "collect": map[string]any{"inputs": []any{map[string]any{
			"name": "verification_evidence", "capture_operation": "review.capture-evidence",
			"submission": map[string]any{"operation_token": "capture-evidence", "argument_tokens": tokens, "values": values},
		}}}},
	})
}

func contractB6DecodeCorrection(t *testing.T, raw string) waveCorrectionStatus {
	t.Helper()
	var status waveCorrectionStatus
	if err := json.Unmarshal([]byte(raw), &status); err != nil {
		t.Fatal(err)
	}
	return status
}

func TestContractB6CaptureEvidenceDescriptorArguments(t *testing.T) {
	status := contractB6DecodeCorrection(t, contractB6EvidenceStatus(t, contractB6DescriptorTokens))
	arguments, err := captureEvidenceDescriptorArguments(status, "passed", "/tmp/e.txt")
	if err != nil {
		t.Fatal(err)
	}
	if want := contractB6Argv("review", "capture-evidence", "--lineage=L", "--expected-revision=rev-1", "--target=sha256:t", "--repository-context=ctx",
		"--outcome=passed", "--input=/tmp/e.txt"); !reflect.DeepEqual(arguments, want) {
		t.Fatalf("arguments = %q, want %q", arguments, want)
	}
	if status.NextTransition.Collect.Inputs[0].Submission.ArgumentTokens[4] != "--outcome={{outcome}}" {
		t.Fatal("the descriptor's own tokens were modified")
	}

	tokens := func(index int, value string) []string {
		out := append([]string{}, contractB6DescriptorTokens...)
		out[index] = value
		return out
	}
	notBound := "capture-evidence descriptor is not provider-bound: "
	for _, c := range []struct {
		raw  string
		want string
	}{
		{strings.Replace(contractB6EvidenceStatus(t, contractB6DescriptorTokens), `"capture-evidence"`, `"finalize"`, 1), notBound},
		{strings.Replace(contractB6EvidenceStatus(t, contractB6DescriptorTokens), `"values"`, `"value":{"slot":"x"},"values"`, 1), notBound},
		{contractB6EvidenceStatus(t, contractB6DescriptorTokens[:5]), notBound},
		{contractB6EvidenceStatus(t, contractB6DescriptorTokens, map[string]any{"slot": "outcome"}), notBound},
		{contractB6EvidenceStatus(t, tokens(0, "--lineage=M")), notBound},
		{contractB6EvidenceStatus(t, tokens(1, "--expected-revision=rev-2")), notBound},
		{contractB6EvidenceStatus(t, tokens(2, "--targets=x")), notBound},
		{contractB6EvidenceStatus(t, tokens(3, "--context=ctx")), notBound},
		{contractB6EvidenceStatus(t, tokens(4, "--outcome=passed")), notBound},
		{contractB6EvidenceStatus(t, tokens(5, "--input=-")), notBound},
		{contractB6EvidenceStatus(t, tokens(2, "--target=")), "capture-evidence descriptor omitted target or repository context: [--lineage=L --expected-revision=rev-1 --target= --repository-context=ctx --outcome={{outcome}} --input={{input}}]"},
		{contractB6EvidenceStatus(t, tokens(3, "--repository-context=")), "capture-evidence descriptor omitted target or repository context: "},
		{contractB6EvidenceStatus(t, tokens(3, "--repository-context=a b")), `capture-evidence descriptor leaked a caller-owned token: "--repository-context=a b"`},
		{contractB6EvidenceStatus(t, tokens(3, "--repository-context=a\tb")), `capture-evidence descriptor leaked a caller-owned token: "--repository-context=a\tb"`},
		{contractB6EvidenceStatus(t, append(append([]string{}, contractB6DescriptorTokens[:5]...), "--cwd=/x")), notBound},
		{contractB6EvidenceStatus(t, contractB6DescriptorTokens,
			map[string]any{"slot": "outcome", "domain": "verification_outcome", "allowed_values": []string{"passed", "verification_failed"}, "substitution_location": 4},
			map[string]any{"slot": "input", "domain": "artifact_path_or_stdin", "schema": verificationEvidenceSchemaV1, "substitution_location": 5}),
			"capture-evidence descriptor values are invalid: "},
		{contractB6EvidenceStatus(t, contractB6DescriptorTokens,
			map[string]any{"slot": "outcome", "domain": "verification_outcome", "schema": "s", "allowed_values": []string{"passed", "verification_failed", "procedural_tooling_failed"}, "substitution_location": 4},
			map[string]any{"slot": "input", "domain": "artifact_path_or_stdin", "schema": verificationEvidenceSchemaV1, "substitution_location": 5}),
			"capture-evidence descriptor values are invalid: "},
		{contractB6EvidenceStatus(t, contractB6DescriptorTokens,
			map[string]any{"slot": "outcome", "domain": "verification_outcome", "allowed_values": []string{"passed", "verification_failed", "procedural_tooling_failed"}, "substitution_location": 4},
			map[string]any{"slot": "input", "domain": "artifact_path", "schema": verificationEvidenceSchemaV1, "substitution_location": 5}),
			"capture-evidence descriptor values are invalid: "},
		{contractB6EvidenceStatus(t, contractB6DescriptorTokens,
			map[string]any{"slot": "input", "domain": "artifact_path_or_stdin", "schema": verificationEvidenceSchemaV1, "substitution_location": 5},
			map[string]any{"slot": "outcome", "domain": "verification_outcome", "allowed_values": []string{"passed", "verification_failed", "procedural_tooling_failed"}, "substitution_location": 4}),
			"capture-evidence descriptor values are invalid: "},
	} {
		_, err := captureEvidenceDescriptorArguments(contractB6DecodeCorrection(t, c.raw), "passed", "/in")
		contractB6WantErrPrefix(t, err, c.want)
	}
	// An outcome that itself carries the placeholder is refused after
	// substitution.
	_, err = captureEvidenceDescriptorArguments(status, "{{outcome}}", "/in")
	contractB6WantErr(t, err, `capture-evidence descriptor did not substitute outcome and input: [review capture-evidence --lineage=L --expected-revision=rev-1 --target=sha256:t --repository-context=ctx --outcome={{outcome}} --input=/in]`)
}

func contractB6EvidenceRecord(t *testing.T, mutate func(map[string]any)) string {
	t.Helper()
	record := map[string]any{"schema": "lsh.review-verification-evidence/v2", "version": 2, "lineage_id": "L", "authority_revision": "rev-1",
		"target_identity": "sha256:t", "outcome": "passed", "raw_payload_sha256": "abc", "raw_payload_bytes": 10, "record_digest": "d"}
	if mutate != nil {
		mutate(record)
	}
	return contractB6JSON(t, record)
}

const (
	contractB6AfterNormal     = `{"next_transition":{"kind":"execute","execute":{"operation":"review.finalize"}}}`
	contractB6AfterCorrection = `{"next_transition":{"kind":"collect","reason_code":"targeted_validation_required","collect":{"inputs":[{"submission":{"operation_token":"finalize"}}]}}}`
)

func TestContractB6CaptureV5EvidenceDescriptors(t *testing.T) {
	evidence := contractB6OK(contractB6EvidenceStatus(t, contractB6DescriptorTokens))
	record := contractB6OK(contractB6EvidenceRecord(t, nil))
	statusArgv := func(h *contractB6Harness, lineage string) []string {
		return contractB6Argv("review", "status", "--contract", reviewContractV2, "--next-transition", "--lineage", lineage, "--cwd", h.repo())
	}
	captureArgv := func(h *contractB6Harness, file string) []string {
		return contractB6Argv("review", "capture-evidence", "--lineage=L", "--expected-revision=rev-1", "--target=sha256:t", "--repository-context=ctx",
			"--outcome=passed", "--input="+filepath.Join(h.root(), file))
	}

	h := contractB6NewHarness(t, evidence, record, contractB6OK(contractB6AfterNormal))
	if err := captureV5NormalEvidenceDescriptor(h.run); err != nil {
		t.Fatal(err)
	}
	contractB6EqualCalls(t, h, statusArgv(h, contractB6NormalLin), captureArgv(h, "normal-v5-evidence.txt"), statusArgv(h, contractB6NormalLin))
	contractB6ModelRuns(t, h, false, false, false)
	if h.cwdOf(t, 1) != h.repo() || h.cwdOf(t, 2) != h.root() || h.cwdOf(t, 3) != h.repo() {
		t.Fatalf("cwds = %s %s %s", h.cwdOf(t, 1), h.cwdOf(t, 2), h.cwdOf(t, 3))
	}
	if got := contractB6ReadFile(t, filepath.Join(h.root(), "normal-v5-evidence.txt")); got != "go test ./... passed\nraw verification evidence\n" {
		t.Fatalf("evidence = %q", got)
	}
	for _, c := range []struct {
		run     func(*journeyRun) error
		after   string
		want    string
		lineage string
		file    string
	}{
		{captureV5CorrectionEvidenceDescriptor, contractB6AfterCorrection, "", contractB6CorrectLin, "correction-v5-evidence.txt"},
		{captureJ95Evidence, contractB6AfterCorrection, "", contractB6InspectLin, "correction-v5-evidence.txt"},
		{captureV5NormalEvidenceDescriptor, contractB6AfterCorrection, "normal capture evidence did not advance to review.finalize: ", contractB6NormalLin, ""},
		{captureV5NormalEvidenceDescriptor, `{}`, "normal capture evidence did not advance to review.finalize: <nil>", contractB6NormalLin, ""},
		{captureV5NormalEvidenceDescriptor, `{"next_transition":{"kind":"execute","execute":{"operation":"review.start"}}}`, "normal capture evidence did not advance to review.finalize: ", contractB6NormalLin, ""},
		{captureV5CorrectionEvidenceDescriptor, contractB6AfterNormal, "correction capture evidence did not advance to a review.finalize descriptor: ", contractB6CorrectLin, ""},
		{captureV5CorrectionEvidenceDescriptor, strings.Replace(contractB6AfterCorrection, `"finalize"`, `"capture-evidence"`, 1), "correction capture evidence did not advance to a review.finalize descriptor: ", contractB6CorrectLin, ""},
		{captureV5CorrectionEvidenceDescriptor, strings.Replace(contractB6AfterCorrection, `"targeted_validation_required"`, `"other"`, 1), "correction capture evidence did not advance to a review.finalize descriptor: ", contractB6CorrectLin, ""},
		{captureV5CorrectionEvidenceDescriptor, strings.Replace(contractB6AfterCorrection, `{"submission":{"operation_token":"finalize"}}`, `{}`, 1), "correction capture evidence did not advance to a review.finalize descriptor: ", contractB6CorrectLin, ""},
	} {
		h := contractB6NewHarness(t, evidence, record, contractB6OK(c.after))
		err := c.run(h.run)
		if c.want == "" {
			if err != nil {
				t.Fatal(err)
			}
			contractB6EqualCalls(t, h, statusArgv(h, c.lineage), captureArgv(h, c.file), statusArgv(h, c.lineage))
			continue
		}
		contractB6WantErrPrefix(t, err, c.want)
	}

	// Failures of the shared descriptor drive.
	for _, c := range []struct {
		replies []contractB6Reply
		want    string
		exact   bool
	}{
		{[]contractB6Reply{contractB6OK(strings.Replace(contractB6EvidenceStatus(t, contractB6DescriptorTokens), "status/v9", "status/v6", 1))}, "v5 status did not publish capture-evidence: ", false},
		{[]contractB6Reply{contractB6OK(strings.Replace(contractB6EvidenceStatus(t, contractB6DescriptorTokens), `"review.capture-evidence"`, `"review.other"`, 1))}, "v5 status did not publish capture-evidence: ", false},
		{[]contractB6Reply{contractB6OK(`{"schema":"lsh.review-integration.status/v9"}`)}, "v5 status did not publish capture-evidence: ", false},
		{[]contractB6Reply{{code: 4, stderr: "down"}}, "corrected review status exited 4: down", true},
		{[]contractB6Reply{evidence, {code: 2, stderr: "refused\nmore"}}, "execute v5 capture-evidence descriptor: refused", true},
		{[]contractB6Reply{evidence, contractB6OK("not json")}, "decode captured verification-evidence record: invalid character 'o' in literal null (expecting 'u')", true},
		{[]contractB6Reply{evidence, contractB6OK(contractB6EvidenceRecord(t, func(m map[string]any) { m["version"] = 1 }))}, "capture-evidence did not publish a bound v2 record: {Schema:lsh.review-verification-evidence/v2 Version:1 LineageID:L AuthorityRevision:rev-1 TargetIdentity:sha256:t Outcome:passed RawPayloadSHA256:abc RawPayloadBytes:10 RecordDigest:d}", true},
		{[]contractB6Reply{evidence, contractB6OK(contractB6EvidenceRecord(t, func(m map[string]any) { m["schema"] = "v1" }))}, "capture-evidence did not publish a bound v2 record: ", false},
		{[]contractB6Reply{evidence, contractB6OK(contractB6EvidenceRecord(t, func(m map[string]any) { m["lineage_id"] = "M" }))}, "capture-evidence did not publish a bound v2 record: ", false},
		{[]contractB6Reply{evidence, contractB6OK(contractB6EvidenceRecord(t, func(m map[string]any) { m["authority_revision"] = "rev-2" }))}, "capture-evidence did not publish a bound v2 record: ", false},
		{[]contractB6Reply{evidence, contractB6OK(contractB6EvidenceRecord(t, func(m map[string]any) { m["target_identity"] = "sha256:u" }))}, "capture-evidence did not publish a bound v2 record: ", false},
		{[]contractB6Reply{evidence, contractB6OK(contractB6EvidenceRecord(t, func(m map[string]any) { m["outcome"] = "verification_failed" }))}, "capture-evidence did not publish a bound v2 record: ", false},
		{[]contractB6Reply{evidence, contractB6OK(contractB6EvidenceRecord(t, func(m map[string]any) { m["raw_payload_sha256"] = "" }))}, "capture-evidence did not publish a bound v2 record: ", false},
		{[]contractB6Reply{evidence, contractB6OK(contractB6EvidenceRecord(t, func(m map[string]any) { m["raw_payload_bytes"] = 0 }))}, "capture-evidence did not publish a bound v2 record: ", false},
		{[]contractB6Reply{evidence, contractB6OK(contractB6EvidenceRecord(t, func(m map[string]any) { m["record_digest"] = "" }))}, "capture-evidence did not publish a bound v2 record: ", false},
		{[]contractB6Reply{evidence, record, {code: 5, stderr: "gone"}}, "corrected review status exited 5: gone", true},
	} {
		h := contractB6NewHarness(t, c.replies...)
		_, err := executeV5CaptureEvidenceDescriptor(h.run, "L", "e.txt")
		if c.exact {
			contractB6WantErr(t, err, c.want)
		} else {
			contractB6WantErrPrefix(t, err, c.want)
		}
	}
	// The record's target is compared with the descriptor's --target token.
	h = contractB6NewHarness(t, evidence, record, contractB6OK(`{"schema":"x"}`))
	after, err := executeV5CaptureEvidenceDescriptor(h.run, "L", "e.txt")
	if err != nil || after.Schema != "x" {
		t.Fatalf("after = %+v, %v", after, err)
	}
}

func TestContractB6FinalizeV5NormalReview(t *testing.T) {
	burned := contractB6OK(`{"action":"burned","lineage_id":"` + contractB6NormalLin + `","state":"approved"}`)
	h := contractB6NewHarness(t, append([]contractB6Reply{burned}, contractB6AckReplies(t, contractB6NormalLin)...)...)
	if err := finalizeV5NormalReview(h.run); err != nil {
		t.Fatal(err)
	}
	contractB6EqualCalls(t, h, append([][]string{contractB6Argv("review", "finalize", "--lineage", contractB6NormalLin, "--captured-evidence=true", "--cwd", h.repo())},
		contractB6AckCalls(h, contractB6NormalLin)...)...)
	h = contractB6NewHarness(t, contractB6Reply{code: 1, stderr: "denied\nsecond"})
	contractB6WantErr(t, finalizeV5NormalReview(h.run), "finalize normal v5 evidence: denied")
	h = contractB6NewHarness(t, contractB6OK(`{"action":"burned","lineage_id":"x","state":"approved"}`))
	contractB6WantErrPrefix(t, finalizeV5NormalReview(h.run), "burned approval = {Action:burned LineageID:x ")
}

// contractB6ValidationStatus is a correction STATUS collecting targeted
// validation through a finalize descriptor; extra fields are merged into the
// collect input.
func contractB6ValidationStatus(t *testing.T, lineage string, input map[string]any) string {
	t.Helper()
	collect := map[string]any{
		"name": "targeted_validation", "capture_operation": "review.finalize",
		"submission": map[string]any{"operation_token": "finalize",
			"argument_tokens": []string{"--lineage=" + lineage, "--expected-revision=rev-2", "--target=sha256:t", "--validation={{value}}", "--request-hash=RH"},
			"value":           map[string]any{"slot": "validation", "domain": "artifact_path", "substitution_location": 3}},
	}
	for key, value := range input {
		collect[key] = value
	}
	return contractB6JSON(t, map[string]any{
		"authority":          map[string]any{"lineage_id": lineage, "state": "validating", "revision": "rev-2"},
		"validation_request": map[string]any{"request_hash": "RH", "correction_target_identity": "CT"},
		"next_transition": map[string]any{"kind": "collect", "reason_code": "targeted_validation_required",
			"collect": map[string]any{"inputs": []any{collect}}},
	})
}

func TestContractB6CompleteV5DescriptorCorrection(t *testing.T) {
	status := contractB6OK(contractB6ValidationStatus(t, contractB6CorrectLin, nil))
	approved := contractB6OK(`{"lineage_id":"` + contractB6CorrectLin + `","state":"approved"}`)
	h := contractB6NewHarness(t, append([]contractB6Reply{status, approved}, contractB6AckReplies(t, contractB6CorrectLin)...)...)
	if err := completeV5DescriptorCorrection(h.run); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(h.root(), "v5-targeted-validation.json")
	contractB6EqualCalls(t, h, append([][]string{
		contractB6Argv("review", "status", "--contract", reviewContractV2, "--next-transition", "--lineage", contractB6CorrectLin, "--cwd", h.repo()),
		contractB6Argv("review", "finalize", "--lineage="+contractB6CorrectLin, "--expected-revision=rev-2", "--target=sha256:t", "--validation="+path, "--request-hash=RH"),
	}, contractB6AckCalls(h, contractB6CorrectLin)...)...)
	if h.cwdOf(t, 2) != h.root() {
		t.Fatalf("finalize descriptor ran in %s", h.cwdOf(t, 2))
	}
	want := `{"correction_regression":{"evidence":["targeted regression check passed"],"passed":true},"correction_target_identity":"CT","follow_ups":[],"original_criteria":{"evidence":["original acceptance check passed"],"passed":true},"targeted_validation_request_hash":"RH"}` + "\n"
	if got := contractB6ReadFile(t, path); got != want {
		t.Fatalf("validation file = %q", got)
	}

	// j95's completion is the same drive for its own lineage.
	h = contractB6NewHarness(t, contractB6Reply{code: 3, stderr: "x"})
	contractB6WantErr(t, completeJ95Correction(h.run), "corrected review status exited 3: x")
	contractB6EqualCalls(t, h, contractB6Argv("review", "status", "--contract", reviewContractV2, "--next-transition", "--lineage", contractB6InspectLin, "--cwd", h.repo()))

}

func TestContractB6CompleteV5DescriptorCorrectionFailures(t *testing.T) {
	status := contractB6OK(contractB6ValidationStatus(t, "L", nil))
	h := contractB6NewHarness(t, contractB6OK(`{"authority":{"lineage_id":"L"}}`))
	contractB6WantErrPrefix(t, completeV5DescriptorCorrectionFor(h.run, "L"), "v5 correction has no targeted validation request: {Schema: TargetIdentity: Authority:")
	h = contractB6NewHarness(t, contractB6OK(strings.Replace(contractB6ValidationStatus(t, "L", nil), `"targeted_validation_required"`, `"other"`, 1)))
	contractB6WantErrPrefix(t, completeV5DescriptorCorrectionFor(h.run, "L"), "submission descriptor transition = ")
	for _, c := range []struct {
		reply contractB6Reply
		want  string
	}{
		{contractB6OK(`{"lineage_id":"L","state":"validating"}`), "v5 correction finalize descriptor result = {Operation: LineageID:L State:validating StoreRevision: PredecessorLineageID: TargetIdentity:}, <nil>"},
		{contractB6OK(`{"lineage_id":"M","state":"approved"}`), "v5 correction finalize descriptor result = {Operation: LineageID:M State:approved StoreRevision: PredecessorLineageID: TargetIdentity:}, <nil>"},
		{contractB6Reply{code: 2, stderr: "no"}, "v5 correction finalize descriptor result = {Operation: LineageID: State: StoreRevision: PredecessorLineageID: TargetIdentity:}, v5 correction finalize descriptor exited 2: no"},
	} {
		h := contractB6NewHarness(t, status, c.reply)
		contractB6WantErr(t, completeV5DescriptorCorrectionFor(h.run, "L"), c.want)
	}
	// The burned variant stops before acknowledgement when the drive fails.
	h = contractB6NewHarness(t, status, contractB6OK(`{"lineage_id":"L","state":"approved"}`), contractB6Reply{code: 1, stderr: "ack"})
	contractB6WantErr(t, completeBurnedV5DescriptorCorrectionFor(h.run, "L"), "atomic STATUS exited 1: ack")
}

// contractB6InspectionStatus is j95's correction STATUS: one collect input
// carrying both the external validation binding and the finalize descriptor.
func contractB6InspectionStatus(t *testing.T) string {
	t.Helper()
	arguments := []any{}
	for _, pair := range [][2]string{{"repository-context", "ctx"}, {"lineage", contractB6InspectLin}, {"target", "sha256:t"},
		{"expected-revision", "rev-2"}, {"purpose", "targeted_validation"}, {"request-hash", "RH"}} {
		arguments = append(arguments, map[string]any{"name": pair[0], "value": pair[1]})
	}
	return contractB6ValidationStatus(t, contractB6InspectLin, map[string]any{"capture_operation": "external.run_targeted_validation", "arguments": arguments})
}

func TestContractB6InspectJ95CorrectedCandidate(t *testing.T) {
	fixtures := []func(*Sandbox) error{stageCaptureEvidenceDescriptorCorrection, writeCorrectedCandidate}
	status := contractB6OK(contractB6InspectionStatus(t))
	inspected := contractB6OK("package candidate\n\nfunc value() int { return 2 }\n")
	h := contractB6GitHarness(t, fixtures, status, inspected, contractB6Reply{code: 1, stderr: "drifted"})
	if err := inspectJ95CorrectedCandidate(h.run); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(h.root(), "j95-validation.json")
	contractB6EqualCalls(t, h,
		contractB6Argv("review", "status", "--contract", reviewContractV2, "--next-transition", "--lineage", contractB6InspectLin, "--cwd", h.repo()),
		contractB6Argv("review", "inspect-candidate", "--repository-context", "ctx", "--lineage", contractB6InspectLin, "--target", "sha256:t",
			"--expected-revision", "rev-2", "--purpose", "targeted_validation", "--request-hash", "RH", "--operation", "object", "--path-index", "0", "--side", "candidate"),
		contractB6Argv("review", "finalize", "--lineage="+contractB6InspectLin, "--expected-revision=rev-2", "--target=sha256:t", "--validation="+path, "--request-hash=RH"))
	if h.cwdOf(t, 2) != h.root() || h.cwdOf(t, 3) != h.root() {
		t.Fatal("inspection and drifted finalize must run in the sandbox root")
	}
	want := `{"correction_regression":{"evidence":["regression passed"],"passed":true},"correction_target_identity":"CT","follow_ups":[],"original_criteria":{"evidence":["acceptance passed"],"passed":true},"targeted_validation_request_hash":"RH"}`
	if got := contractB6ReadFile(t, path); got != want {
		t.Fatalf("validation file = %q", got)
	}
	// The worktree ends corrected again: staged return 3, worktree return 2.
	if got := contractB6ReadFile(t, filepath.Join(h.repo(), "candidate.go")); got != "package candidate\n\nfunc value() int { return 2 }\n" {
		t.Fatalf("candidate.go = %q", got)
	}
	if got := contractB6Git(t, h.run.sandbox, h.repo(), "status", "--porcelain"); got != "AM candidate.go" {
		t.Fatalf("status = %q", got)
	}

	for _, c := range []struct {
		replies []contractB6Reply
		want    string
	}{
		{[]contractB6Reply{contractB6OK(`{}`)}, "targeted inspection status = {Schema: "},
		{[]contractB6Reply{contractB6OK(strings.Replace(contractB6InspectionStatus(t), `"external.run_targeted_validation"`, `"review.finalize"`, 1))}, "targeted inspection binding = {Name:targeted_validation CaptureOperation:review.finalize "},
		{[]contractB6Reply{status, contractB6OK("func value() int { return 3 }")}, "provider-bound corrected inspection = \"func value() int { return 3 }\": "},
		{[]contractB6Reply{status, contractB6Reply{code: 1, stdout: "func value() int { return 2 }", stderr: "bad\nx"}}, "provider-bound corrected inspection = \"func value() int { return 2 }\": bad"},
		{[]contractB6Reply{status, inspected, contractB6OK(`{"state":"approved"}`)}, `drifted FINALIZE consumed the correction: {"state":"approved"}`},
	} {
		h := contractB6GitHarness(t, fixtures, c.replies...)
		contractB6WantErrPrefix(t, inspectJ95CorrectedCandidate(h.run), c.want)
	}
	// The drift itself is the reviewed bytes written back before inspecting.
	h = contractB6GitHarness(t, fixtures, status, contractB6OK("nothing"))
	_ = inspectJ95CorrectedCandidate(h.run)
	if got := contractB6ReadFile(t, filepath.Join(h.repo(), "candidate.go")); got != "package candidate\n\nfunc value() int { return 3 }\n" {
		t.Fatalf("drifted candidate.go = %q", got)
	}
}

// ---------------------------------------------------------------------------
// Capture-result dry run (j77)
// ---------------------------------------------------------------------------

func contractB6DryRunStatus(t *testing.T) string {
	t.Helper()
	return contractB6CollectStatus(t, captureResultDryRunLineage, "reviewing", "reviewer_results_required", []string{"a.go", "b.go"},
		contractB6ReviewerInput(captureResultDryRunLineage, "review-risk", "0", "sha256:subject"))
}

func contractB6DryRunResponse(t *testing.T, mutate func(map[string]any)) string {
	t.Helper()
	response := map[string]any{"schema": "lsh.review-capture-result-dry-run/v1", "operation": "review/capture-result", "validation": "accepted",
		"lineage_id": captureResultDryRunLineage, "lens": "review-risk", "selected_order": 0, "subject_hash": "sha256:subject", "admission_decision": "completed"}
	if mutate != nil {
		mutate(response)
	}
	return contractB6JSON(t, response)
}

func TestContractB6ExerciseCaptureResultDryRun(t *testing.T) {
	fixtures := []func(*Sandbox) error{stageOrdinaryCode}
	status := contractB6OK(contractB6DryRunStatus(t))
	rejected := contractB6Reply{code: 1, stderr: "invalid"}
	response := contractB6OK(contractB6DryRunResponse(t, nil))
	advanced := contractB6OK(`{"next_transition":{"kind":"stop"}}`)
	h := contractB6GitHarness(t, fixtures, status, rejected, response, status, contractB6OK(`{"state":"reviewing"}`), advanced)
	if err := exerciseCaptureResultDryRun(h.run); err != nil {
		t.Fatal(err)
	}
	statusArgv := contractB6Argv("review", "status", "--cwd", h.repo(), "--contract", reviewContractV2, "--next-transition", "--lineage", captureResultDryRunLineage)
	capture := func(extra ...string) []string {
		return append(contractB6Argv("review", "capture-result", "--cwd", h.repo(), "--lineage", captureResultDryRunLineage, "--target", "sha256:target",
			"--expected-revision", "rev-1", "--lens", "review-risk", "--order", "0"), extra...)
	}
	invalid, valid := filepath.Join(h.root(), "dry-run-invalid.json"), filepath.Join(h.root(), "dry-run-valid.json")
	contractB6EqualCalls(t, h, statusArgv, capture("--preflight", "--input", invalid), capture("--preflight", "--input", valid), statusArgv,
		capture("--input", valid),
		contractB6Argv("review", "status", "--contract", reviewContractV2, "--next-transition", "--cwd", h.repo(), "--lineage", captureResultDryRunLineage))
	contractB6ModelRuns(t, h, false, false, false, false, true, false)
	if got := contractB6ReadFile(t, invalid); got != `{"evidence":["inspected the complete frozen candidate scope named by the capture binding"],"findings":[],"inspection":{"paths":[],"status":"completed"},"subject_hash":"sha256:subject"}` {
		t.Fatalf("invalid payload = %s", got)
	}
	if got := contractB6ReadFile(t, valid); got != `{"evidence":["inspected the complete frozen candidate scope named by the capture binding"],"findings":[],"inspection":{"paths":["b.go","a.go"],"status":"completed"},"subject_hash":"sha256:subject"}` {
		t.Fatalf("valid payload = %s", got)
	}

	// A different lens or order after the real capture also counts as advanced.
	for _, after := range []string{
		strings.Replace(contractB6DryRunStatus(t), `"review-risk"`, `"review-resilience"`, 1),
		strings.Replace(contractB6DryRunStatus(t), `"value":"0"`, `"value":"1"`, 1),
	} {
		h := contractB6GitHarness(t, fixtures, status, rejected, response, status, contractB6OK(`{}`), contractB6OK(after))
		if err := exerciseCaptureResultDryRun(h.run); err != nil {
			t.Fatal(err)
		}
	}

	for _, c := range []struct {
		name    string
		replies []contractB6Reply
		want    string
	}{
		{"not collect", []contractB6Reply{contractB6OK(strings.Replace(contractB6DryRunStatus(t), `"kind":"collect"`, `"kind":"stop"`, 1))}, "expected a reviewer-result collect transition"},
		{"other input", []contractB6Reply{contractB6OK(strings.Replace(contractB6DryRunStatus(t), `"reviewer_result"`, `"other"`, 1))}, "expected a reviewer-result collect transition"},
		{"invalid accepted", []contractB6Reply{status, contractB6OK("{}")}, "invalid dry-run reviewer result was accepted"},
		{"valid refused", []contractB6Reply{status, rejected, {code: 2, stderr: "no\nmore"}}, "valid dry run failed: no"},
		{"not json", []contractB6Reply{status, rejected, contractB6OK("x")}, "decode dry-run response: invalid character 'x' looking for beginning of value"},
		{"schema", []contractB6Reply{status, rejected, contractB6OK(contractB6DryRunResponse(t, func(m map[string]any) { m["schema"] = "v2" }))}, "unexpected dry-run response: "},
		{"operation", []contractB6Reply{status, rejected, contractB6OK(contractB6DryRunResponse(t, func(m map[string]any) { m["operation"] = "x" }))}, "unexpected dry-run response: "},
		{"validation", []contractB6Reply{status, rejected, contractB6OK(contractB6DryRunResponse(t, func(m map[string]any) { m["validation"] = "rejected" }))}, "unexpected dry-run response: "},
		{"lineage", []contractB6Reply{status, rejected, contractB6OK(contractB6DryRunResponse(t, func(m map[string]any) { m["lineage_id"] = "x" }))}, "unexpected dry-run response: "},
		{"lens", []contractB6Reply{status, rejected, contractB6OK(contractB6DryRunResponse(t, func(m map[string]any) { m["lens"] = "x" }))}, "unexpected dry-run response: "},
		{"order", []contractB6Reply{status, rejected, contractB6OK(contractB6DryRunResponse(t, func(m map[string]any) { m["selected_order"] = "0" }))}, "unexpected dry-run response: "},
		{"subject", []contractB6Reply{status, rejected, contractB6OK(contractB6DryRunResponse(t, func(m map[string]any) { m["subject_hash"] = "x" }))}, "unexpected dry-run response: "},
		{"admission", []contractB6Reply{status, rejected, contractB6OK(contractB6DryRunResponse(t, func(m map[string]any) { m["admission_decision"] = "pending" }))}, "unexpected dry-run response: "},
		{"extra field", []contractB6Reply{status, rejected, contractB6OK(contractB6DryRunResponse(t, func(m map[string]any) { m["receipt"] = "x" }))}, "unexpected dry-run response: "},
		{"status changed", []contractB6Reply{status, rejected, response, contractB6OK(strings.Replace(contractB6DryRunStatus(t), `"rev-1"`, `"rev-2"`, 1))}, "dry run changed the public status envelope"},
		{"status reformatted", []contractB6Reply{status, rejected, response, contractB6OK(strings.Replace(contractB6DryRunStatus(t), `{"authority"`, `{"extra":1,"authority"`, 1))}, "dry run changed the public status envelope"},
		{"real refused", []contractB6Reply{status, rejected, response, status, {code: 3, stderr: "busy"}}, "real capture after dry run failed: busy"},
		{"not advanced", []contractB6Reply{status, rejected, response, status, contractB6OK("{}"), status}, "real capture did not persist and advance the collect binding"},
		{"advanced read fails", []contractB6Reply{status, rejected, response, status, contractB6OK("{}"), {code: 6, stderr: "z"}}, "atomic STATUS exited 6: z"},
		{"status unparsable", []contractB6Reply{{code: 1, stdout: "", stderr: "first\nsecond"}}, "parse review status: unexpected end of JSON input (stderr: first)"},
	} {
		h := contractB6GitHarness(t, fixtures, c.replies...)
		contractB6WantErrPrefix(t, exerciseCaptureResultDryRun(h.run), c.want)
	}
	// A dry run that changes the porcelain status is caught: the stand-in
	// leaves an untracked file behind on its third start.
	h = contractB6GitHarness(t, fixtures, status, rejected, response)
	script := filepath.Join(h.bin, "lsh")
	body := strings.Replace(contractB6ReadFile(t, script), "cat \"$d/out-$n\"", "[ \"$n\" = 3 ] && : > '"+filepath.Join(h.repo(), "dirty.txt")+"'\ncat \"$d/out-$n\"", 1)
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	contractB6WantErr(t, exerciseCaptureResultDryRun(h.run), `dry run changed Git state: before "A  internal/format/text.go\nA  internal/format/whitespace.go", after "A  internal/format/text.go\nA  internal/format/whitespace.go\n?? dirty.txt"`)
}

func TestContractB6ReadCaptureResultDryRunStatus(t *testing.T) {
	h := contractB6NewHarness(t, contractB6Reply{code: 9, stdout: "  {\"target_identity\":\"T\"}\n"})
	envelope, document, err := readCaptureResultDryRunStatus(h.run, "L")
	if err != nil || envelope.TargetIdentity != "T" || !reflect.DeepEqual(document, map[string]any{"target_identity": "T"}) {
		t.Fatalf("envelope %+v document %#v err %v", envelope, document, err)
	}
	contractB6EqualCalls(t, h, contractB6Argv("review", "status", "--cwd", h.repo(), "--contract", reviewContractV2, "--next-transition", "--lineage", "L"))
	h = contractB6NewHarness(t, contractB6Reply{stdout: "[]", stderr: "why"})
	_, document, err = readCaptureResultDryRunStatus(h.run, "L")
	contractB6WantErr(t, err, "parse review status: json: cannot unmarshal array into Go value of type main.statusEnvelope (stderr: why)")
	if document != nil {
		t.Fatal("document returned with an error")
	}
}

// ---------------------------------------------------------------------------
// Finding-ID prefixes (j78)
// ---------------------------------------------------------------------------

func contractB6StartBindings(t *testing.T, lineage string, bindings ...[2]string) string {
	t.Helper()
	list := []any{}
	for _, binding := range bindings {
		list = append(list, map[string]any{"lens": binding[0], "finding_id_prefix": binding[1]})
	}
	return contractB6JSON(t, map[string]any{"lineage_id": lineage, "lens_bindings": list})
}

var contractB6Prefixes = [][2]string{{"review-risk", "R1-"}, {"review-readability", "R2-"}, {"review-reliability", "R3-"}, {"review-resilience", "R4-"}}

func TestContractB6RememberFindingIDPrefixes(t *testing.T) {
	sandbox := &Sandbox{Scratch: map[string]string{}}
	if err := rememberFindingIDPrefixes(sandbox, Observation{Stdout: "\n" + contractB6StartBindings(t, findingIDPrefixLineage, contractB6Prefixes...) + "\n"}); err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{"finding-id-prefix:review-risk": "R1-", "finding-id-prefix:review-readability": "R2-",
		"finding-id-prefix:review-reliability": "R3-", "finding-id-prefix:review-resilience": "R4-"}; sandbox.Lineage != findingIDPrefixLineage || !reflect.DeepEqual(sandbox.Scratch, want) {
		t.Fatalf("lineage %q scratch %q", sandbox.Lineage, sandbox.Scratch)
	}
	for _, c := range []struct {
		observation Observation
		want        string
	}{
		{Observation{ExitCode: 2, Stderr: "no\nmore"}, "review start exited 2: no"},
		{Observation{Stdout: contractB6StartBindings(t, "other", contractB6Prefixes...)}, `review start lineage = "other", want exact active lineage "finding-id-prefix-discovery"`},
		{Observation{Stdout: contractB6StartBindings(t, findingIDPrefixLineage, contractB6Prefixes[:3]...)}, "review start lens bindings = []struct { Lens string \"json:\\\"lens\\\"\"; FindingIDPrefix string \"json:\\\"finding_id_prefix\\\"\" }{struct { Lens string \"json:\\\"lens\\\"\"; FindingIDPrefix string \"json:\\\"finding_id_prefix\\\"\" }{Lens:\"review-risk\", FindingIDPrefix:\"R1-\"}, struct { Lens string \"json:\\\"lens\\\"\"; FindingIDPrefix string \"json:\\\"finding_id_prefix\\\"\" }{Lens:\"review-readability\", FindingIDPrefix:\"R2-\"}, struct { Lens string \"json:\\\"lens\\\"\"; FindingIDPrefix string \"json:\\\"finding_id_prefix\\\"\" }{Lens:\"review-reliability\", FindingIDPrefix:\"R3-\"}}, want all four canonical mappings"},
		{Observation{Stdout: contractB6StartBindings(t, findingIDPrefixLineage, [2]string{"review-risk", "R1-"}, [2]string{"review-readability", "R2-"}, [2]string{"review-reliability", "R3-"}, [2]string{"review-resilience", "R9-"})},
			"review start lens binding = struct { Lens string \"json:\\\"lens\\\"\"; FindingIDPrefix string \"json:\\\"finding_id_prefix\\\"\" }{Lens:\"review-resilience\", FindingIDPrefix:\"R9-\"}, want unique canonical mapping"},
		{Observation{Stdout: contractB6StartBindings(t, findingIDPrefixLineage, [2]string{"review-risk", "R1-"}, [2]string{"review-risk", "R1-"}, [2]string{"review-reliability", "R3-"}, [2]string{"review-resilience", "R4-"})},
			"review start lens binding = struct { Lens string \"json:\\\"lens\\\"\"; FindingIDPrefix string \"json:\\\"finding_id_prefix\\\"\" }{Lens:\"review-risk\", FindingIDPrefix:\"R1-\"}, want unique canonical mapping"},
		{Observation{Stdout: contractB6StartBindings(t, findingIDPrefixLineage, [2]string{"review-other", "R1-"}, [2]string{"review-risk", "R1-"}, [2]string{"review-reliability", "R3-"}, [2]string{"review-resilience", "R4-"})},
			"review start lens binding = struct { Lens string \"json:\\\"lens\\\"\"; FindingIDPrefix string \"json:\\\"finding_id_prefix\\\"\" }{Lens:\"review-other\", FindingIDPrefix:\"R1-\"}, want unique canonical mapping"},
		{Observation{Stdout: `{"lineage_id":"finding-id-prefix-discovery","lens_bindings":{}}`}, "parse review start: json: cannot unmarshal object into Go struct field .lens_bindings of type []struct { Lens string \"json:\\\"lens\\\"\"; FindingIDPrefix string \"json:\\\"finding_id_prefix\\\"\" }"},
	} {
		contractB6WantErr(t, rememberFindingIDPrefixes(&Sandbox{Scratch: map[string]string{}}, c.observation), c.want)
	}
	// Prefixes seen before a bad binding are already stored.
	partial := &Sandbox{Scratch: map[string]string{}}
	_ = rememberFindingIDPrefixes(partial, Observation{Stdout: contractB6StartBindings(t, findingIDPrefixLineage, [2]string{"review-risk", "R1-"}, [2]string{"review-risk", "R1-"}, [2]string{"a", "b"}, [2]string{"c", "d"})})
	if !reflect.DeepEqual(partial.Scratch, map[string]string{"finding-id-prefix:review-risk": "R1-"}) {
		t.Fatalf("partial scratch = %q", partial.Scratch)
	}
}

func contractB6FindingStatus(t *testing.T, lineage, lens, order string) contractB6Reply {
	t.Helper()
	return contractB6OK(contractB6CollectStatus(t, lineage, "reviewing", "reviewer_results_required", []string{"internal/auth/session.go"},
		contractB6ReviewerInput(lineage, lens, order, "sha256:subject-"+order)))
}

func TestContractB6CaptureDisclosedFindingIDPrefixes(t *testing.T) {
	const lineage = "finding-id-prefix-discovery"
	lenses := []string{"review-risk", "review-resilience", "review-readability", "review-reliability"}
	scratch := func(h *contractB6Harness) {
		for _, binding := range contractB6Prefixes {
			h.run.sandbox.Scratch[findingIDPrefixScratchKey+binding[0]] = binding[1]
		}
	}
	closure := contractB6OK(`{"schema":"lsh.review-last-event-closure/v1","operation":"review/capture-result","lineage_id":"` + lineage + `","state":"approved"}`)
	replies := []contractB6Reply{}
	for index, lens := range lenses {
		replies = append(replies, contractB6FindingStatus(t, lineage, lens, strconv.Itoa(index)))
		if index < 3 {
			replies = append(replies, contractB6OK(`{"admission_decision":"completed"}`))
		}
	}
	h := contractB6NewHarness(t, append(append(append([]contractB6Reply{}, replies...), closure), contractB6AckReplies(t, lineage)...)...)
	scratch(h)
	if err := captureDisclosedFindingIDPrefixes(h.run, lineage); err != nil {
		t.Fatal(err)
	}
	want := [][]string{}
	for index, lens := range lenses {
		order := strconv.Itoa(index)
		want = append(want, contractB6Argv("review", "status", "--contract", reviewContractV2, "--next-transition", "--cwd", h.repo(), "--lineage", lineage),
			contractB6Argv("review", "capture-result", "--cwd", h.repo(), "--lineage", lineage, "--target", "sha256:target", "--expected-revision", "rev-1",
				"--lens", lens, "--order", order, "--input", filepath.Join(h.root(), "mapped-reviewer-"+order+".json")))
	}
	contractB6EqualCalls(t, h, append(want, contractB6AckCalls(h, lineage)...)...)
	contractB6ModelRuns(t, h, false, true, false, true, false, true, false, true, false, false, false, false, false, false, false)
	if got := contractB6ReadFile(t, filepath.Join(h.root(), "mapped-reviewer-1.json")); got != `{"evidence":["inspected the complete frozen candidate scope named by the capture binding"],"findings":[{"claim":"the mapped finding ID reaches native admission","id":"R4-bench-2","location":"internal/auth/session.go:1","proof_refs":["internal/auth/session.go:1"],"severity":"WARNING"}],"inspection":{"paths":["internal/auth/session.go"],"status":"completed"},"subject_hash":"sha256:subject-1"}` {
		t.Fatalf("mapped payload = %s", got)
	}

	run := func(replies ...contractB6Reply) error {
		h := contractB6NewHarness(t, replies...)
		scratch(h)
		return captureDisclosedFindingIDPrefixes(h.run, lineage)
	}
	completed := contractB6OK(`{"admission_decision":"completed"}`)
	contractB6WantErr(t, run(contractB6OK(`{"authority":{"lineage_id":"other"},"next_transition":{"kind":"collect","collect":{"inputs":[{"name":"reviewer_result"}]}}}`)),
		"capture round 1 did not publish a reviewer-result collection")
	contractB6WantErr(t, run(contractB6OK(strings.Replace(contractB6CollectStatus(t, lineage, "reviewing", "x", nil), `"inputs":null`, `"inputs":[]`, 1))), "capture round 1 did not publish a reviewer-result collection")
	contractB6WantErr(t, run(replies[0], completed, contractB6OK(`{"authority":{"lineage_id":"`+lineage+`"},"next_transition":{"kind":"stop"}}`)), "capture round 2 did not publish a reviewer-result collection")
	contractB6WantErr(t, run(contractB6FindingStatus(t, lineage, "review-unknown", "0")), `capture lens "review-unknown" has no prefix disclosed by review start`)
	contractB6WantErr(t, run(contractB6OK(contractB6CollectStatus(t, lineage, "reviewing", "x", nil, contractB6ReviewerInput(lineage, "review-risk", "0", "s")))), `capture lens "review-risk" has no frozen inspection paths`)
	contractB6WantErr(t, run(replies[0], contractB6Reply{code: 4, stderr: "nope\nx"}), `capture mapped ID for "review-risk" exited 4: nope`)
	contractB6WantErr(t, run(replies[0], contractB6OK("x")), `decode mapped-ID capture for "review-risk": invalid character 'x' looking for beginning of value`)
	contractB6WantErr(t, run(replies[0], contractB6OK(`{"admission_decision":"pending"}`)), `capture mapped ID for "review-risk" = "{\"admission_decision\":\"pending\"}"; want an admitted result or terminal closure`)
	contractB6WantErr(t, run(replies[0], closure), `terminal mapped-ID acknowledgement capture for "review-risk" = {Schema:lsh.review-last-event-closure/v1 Operation:review/capture-result LineageID:finding-id-prefix-discovery State:approved AdmissionDecision:}`)
	for _, broken := range []string{`"review/capture-result"`, `"approved"`} {
		last := contractB6OK(strings.Replace(closure.stdout, broken, `"x"`, 1))
		contractB6WantErrPrefix(t, run(append(append([]contractB6Reply{}, replies...), last)...), `terminal mapped-ID acknowledgement capture for "review-reliability" = `)
	}
	contractB6WantErr(t, run(append(append([]contractB6Reply{}, replies...), completed)...), "mapped finding-ID captures never produced terminal last-event closure")
}

// ---------------------------------------------------------------------------
// Frozen-lineage resume (j90)
// ---------------------------------------------------------------------------

func contractB6FrozenArgv(h *contractB6Harness, lineage string, selectors ...string) []string {
	argv := contractB6Argv("review", "status", "--cwd", h.repo(), "--contract", reviewContractV2, "--agent", "claude-code", "--next-transition")
	if lineage != "" {
		argv = append(argv, "--lineage", lineage)
	}
	return append(argv, selectors...)
}

func TestContractB6FrozenLineageStatus(t *testing.T) {
	h := contractB6NewHarness(t, contractB6OK(" {\"target_identity\":\"T\",\"frozen\":{\"tier\":\"medium\"}}\n"), contractB6OK(`{}`))
	status, document, err := frozenLineageStatus(h.run, "", "--x=1", "--y")
	if err != nil || status.TargetIdentity != "T" || string(document["frozen"]) != `{"tier":"medium"}` || len(document) != 2 {
		t.Fatalf("status %+v document %q err %v", status, document, err)
	}
	if _, _, err := frozenLineageStatus(h.run, "L"); err != nil {
		t.Fatal(err)
	}
	contractB6EqualCalls(t, h, contractB6FrozenArgv(h, "", "--x=1", "--y"), contractB6FrozenArgv(h, "L"))
	h = contractB6NewHarness(t, contractB6Reply{code: 3, stdout: "{}", stderr: "denied\nmore"})
	_, _, err = frozenLineageStatus(h.run, "L")
	contractB6WantErr(t, err, "STATUS exited 3: denied")
	h = contractB6NewHarness(t, contractB6OK("[]"))
	_, _, err = frozenLineageStatus(h.run, "L")
	contractB6WantErr(t, err, "parse STATUS: json: cannot unmarshal array into Go value of type main.statusEnvelope")

	intended := contractB6OK(contractB6JSON(t, map[string]any{"next_transition": map[string]any{"kind": "collect", "reason_code": "intended_untracked_selection_required",
		"collect": map[string]any{"inputs": []any{map[string]any{"name": "intended_untracked", "arguments": []any{contractB6Arg("expected_untracked_inventory", "INV")}}}}}}))
	h = contractB6NewHarness(t, intended, contractB6OK(`{"target_identity":"S"}`))
	selected, _, err := frozenLineageSelectedStatus(h.run, "L", "a.txt", "b c.txt")
	if err != nil || selected.TargetIdentity != "S" {
		t.Fatalf("selected = %+v, %v", selected, err)
	}
	contractB6EqualCalls(t, h, contractB6FrozenArgv(h, "L"),
		contractB6FrozenArgv(h, "L", "--untracked-scope=select", "--expected-untracked-inventory=INV", "--intended-untracked=a.txt", "--intended-untracked=b c.txt"))
	h = contractB6NewHarness(t, contractB6OK(`{"next_transition":{"kind":"collect","reason_code":"other"}}`))
	_, _, err = frozenLineageSelectedStatus(h.run, "")
	contractB6WantErrPrefix(t, err, "STATUS did not collect intended untracked selection: {Kind:collect ReasonCode:other ")
	h = contractB6NewHarness(t, contractB6Reply{code: 1, stderr: "x"})
	_, _, err = frozenLineageSelectedStatus(h.run, "")
	contractB6WantErr(t, err, "STATUS exited 1: x")
}

func TestContractB6FrozenAuthorityInventory(t *testing.T) {
	sandbox := contractB6Sandbox(t)
	contractB6Fixtures(t, sandbox, baseRepo)
	run := &journeyRun{sandbox: sandbox, accumulator: newAccumulator()}
	_, _, err := frozenAuthorityInventory(run)
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing store = %v, want not-exist", err)
	}
	root := filepath.Join(sandbox.Repo, ".git", "lsh", "review-transactions", "v2")
	for name, content := range map[string]string{"b.json": "{\"b\":1}\n", "LOCK": "held", "a/c.json": "c", "a/LOCK": "x", "a/d/e": ""} {
		if err := sandbox.write(filepath.Join(root, name), content); err != nil {
			t.Fatal(err)
		}
	}
	snapshot, count, err := frozenAuthorityInventory(run)
	if err != nil {
		t.Fatal(err)
	}
	if want := "a/c.json\n1\nc" + "a/d/e\n0\n" + "b.json\n8\n{\"b\":1}\n"; string(snapshot) != want || count != 3 {
		t.Fatalf("snapshot %q count %d, want %q 3", snapshot, count, want)
	}
	if len(run.accumulator.records) != 0 {
		t.Fatal("the inventory counted an invocation")
	}
	// A linked worktree reads its common directory's store.
	linked := filepath.Join(sandbox.Root, "linked")
	contractB6Git(t, sandbox, sandbox.Repo, "worktree", "add", "-q", "--detach", linked)
	run.sandbox.Repo = linked
	again, count, err := frozenAuthorityInventory(run)
	if err != nil || !reflect.DeepEqual(again, snapshot) || count != 3 {
		t.Fatalf("linked snapshot %q %d %v", again, count, err)
	}
	if err := os.Symlink("b.json", filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	_, _, err = frozenAuthorityInventory(run)
	contractB6WantErr(t, err, fmt.Sprintf("authority inventory contains symlink %q", filepath.Join(root, "link")))
}

// contractB6FrozenDocument is a reviewing STATUS for lineage F with one
// reviewer slot and the frozen and projection blocks j90 requires.
func contractB6FrozenDocument(t *testing.T, mutate func(map[string]any)) string {
	t.Helper()
	input := contractB6ReviewerInput("F", "review-risk", "0", "sha256:subject", contractB6Arg("repository-context", "ctx"))
	document := map[string]any{
		"authority":       map[string]any{"lineage_id": "F", "state": "reviewing", "revision": "rev-1"},
		"target_identity": "sha256:target",
		"frozen":          map[string]any{"tier": "medium", "original_changed_lines": 3, "correction_budget": 1},
		"projection": map[string]any{"base_tree": "b", "initial_review_tree": "i", "current_candidate_tree": "c",
			"paths": []string{"docs/frozen-input.txt", "internal/frozen.go"}, "intended_untracked": []string{"docs/frozen-input.txt"}, "intended_untracked_proof": "p"},
		"next_transition": map[string]any{"kind": "collect", "reason_code": "reviewer_results_required", "collect": map[string]any{"inputs": []any{input}}},
	}
	if mutate != nil {
		mutate(document)
	}
	return contractB6JSON(t, document)
}

func contractB6DecodeFrozen(t *testing.T, raw string) (statusEnvelope, map[string]json.RawMessage) {
	t.Helper()
	var status statusEnvelope
	var document map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &status); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(raw), &document); err != nil {
		t.Fatal(err)
	}
	return status, document
}

func TestContractB6RequireFrozenReviewerBinding(t *testing.T) {
	status, document := contractB6DecodeFrozen(t, contractB6FrozenDocument(t, nil))
	if err := requireFrozenReviewerBinding(status, document, "F"); err != nil {
		t.Fatal(err)
	}
	projection := func(key string, value any) func(map[string]any) {
		return func(m map[string]any) { m["projection"].(map[string]any)[key] = value }
	}
	frozen := func(key string, value any) func(map[string]any) {
		return func(m map[string]any) { m["frozen"].(map[string]any)[key] = value }
	}
	argument := func(name, value string) func(map[string]any) {
		return func(m map[string]any) {
			input := m["next_transition"].(map[string]any)["collect"].(map[string]any)["inputs"].([]any)[0].(map[string]any)
			for _, raw := range input["arguments"].([]any) {
				if raw.(map[string]any)["name"] == name {
					raw.(map[string]any)["value"] = value
				}
			}
		}
	}
	input := func(key string, value any) func(map[string]any) {
		return func(m map[string]any) {
			m["next_transition"].(map[string]any)["collect"].(map[string]any)["inputs"].([]any)[0].(map[string]any)[key] = value
		}
	}
	for _, c := range []struct {
		mutate func(map[string]any)
		want   string
	}{
		{func(m map[string]any) { m["authority"].(map[string]any)["state"] = "approved" }, "frozen reviewer STATUS = authority={LineageID:F State:approved Revision:rev-1} target=\"sha256:target\" transition="},
		{func(m map[string]any) { m["authority"].(map[string]any)["revision"] = "" }, "frozen reviewer STATUS = "},
		{func(m map[string]any) { m["target_identity"] = "" }, "frozen reviewer STATUS = "},
		{func(m map[string]any) { m["next_transition"].(map[string]any)["reason_code"] = "x" }, "frozen reviewer STATUS = "},
		{func(m map[string]any) {
			c := m["next_transition"].(map[string]any)["collect"].(map[string]any)
			c["inputs"] = append(c["inputs"].([]any), map[string]any{})
		}, "frozen reviewer STATUS = "},
		{input("name", "x"), "frozen reviewer collect binding = {Name:x "},
		{input("capture_operation", "x"), "frozen reviewer collect binding = "},
		{input("artifact_subject", map[string]any{}), "frozen reviewer collect binding = "},
		{projection("paths", []string{"a"}), "frozen reviewer collect binding = "},
		{argument("lineage", "G"), "frozen reviewer collect binding = "},
		{argument("target", "x"), "frozen reviewer collect binding = "},
		{argument("expected-revision", "x"), "frozen reviewer collect binding = "},
		{argument("lens", ""), "frozen reviewer collect binding = "},
		{argument("order", "1"), "frozen reviewer collect binding = "},
		{argument("repository-context", ""), "frozen reviewer collect binding = "},
		{func(m map[string]any) { delete(m, "frozen") }, "frozen reviewer STATUS omitted frozen"},
		{func(m map[string]any) { m["frozen"] = nil }, "frozen authority/projection binding = "},
		{frozen("tier", "high"), "frozen authority/projection binding = frozen={Tier:high OriginalChangedLines:3 CorrectionBudget:1} projection="},
		{frozen("original_changed_lines", 0), "frozen authority/projection binding = "},
		{frozen("correction_budget", 0), "frozen authority/projection binding = "},
		// A frozen decode error short-circuits: the projection stays undecoded.
		{frozen("tier", 1), "frozen authority/projection binding = frozen={Tier: OriginalChangedLines:3 CorrectionBudget:1} projection={BaseTree: InitialReviewTree: CurrentCandidateTree: Paths:[] IntendedUntracked:[] IntendedUntrackedProof:}"},
		{projection("base_tree", ""), "frozen authority/projection binding = "},
		{projection("initial_review_tree", ""), "frozen authority/projection binding = "},
		{projection("current_candidate_tree", ""), "frozen authority/projection binding = "},
		{projection("intended_untracked_proof", ""), "frozen authority/projection binding = "},
		{projection("intended_untracked", []string{}), "frozen authority/projection binding = "},
		{projection("intended_untracked", []string{"docs/other.txt"}), "frozen authority/projection binding = "},
	} {
		status, document := contractB6DecodeFrozen(t, contractB6FrozenDocument(t, c.mutate))
		contractB6WantErrPrefix(t, requireFrozenReviewerBinding(status, document, "F"), c.want)
	}
	// Each required top-level field must be present.
	for _, field := range []string{"authority", "frozen", "target_identity", "projection", "next_transition"} {
		status, document := contractB6DecodeFrozen(t, contractB6FrozenDocument(t, nil))
		delete(document, field)
		contractB6WantErr(t, requireFrozenReviewerBinding(status, document, "F"), "frozen reviewer STATUS omitted "+field)
	}
}

func TestContractB6RequireSameFrozenBinding(t *testing.T) {
	_, before := contractB6DecodeFrozen(t, contractB6FrozenDocument(t, nil))
	_, same := contractB6DecodeFrozen(t, contractB6FrozenDocument(t, func(m map[string]any) { m["receipt"] = "ignored" }))
	if err := requireSameFrozenBinding(before, same); err != nil {
		t.Fatal(err)
	}
	for field, want := range map[string]string{"authority": "authority", "frozen": "frozen", "target_identity": "target_identity",
		"projection": "projection", "next_transition": "next_transition"} {
		_, after := contractB6DecodeFrozen(t, contractB6FrozenDocument(t, nil))
		after[field] = json.RawMessage(`"changed"`)
		contractB6WantErr(t, requireSameFrozenBinding(before, after), "live drift changed frozen "+want+" binding")
	}
	// The raw bytes are compared: an equivalent but re-spaced value differs.
	_, after := contractB6DecodeFrozen(t, contractB6FrozenDocument(t, nil))
	after["target_identity"] = json.RawMessage(` "sha256:target"`)
	contractB6WantErr(t, requireSameFrozenBinding(before, after), "live drift changed frozen target_identity binding")
}

func TestContractB6CaptureFrozenReviewerResultAndConsent(t *testing.T) {
	status, _ := contractB6DecodeFrozen(t, contractB6FrozenDocument(t, nil))
	h := contractB6NewHarness(t, contractB6OK("{}"), contractB6Reply{code: 5, stderr: "no\nx"})
	if err := captureFrozenReviewerResult(h.run, status); err != nil {
		t.Fatal(err)
	}
	contractB6WantErr(t, captureFrozenReviewerResult(h.run, status), "capture frozen result exited 5: no")
	capture := contractB6Argv("review", "capture-result", "--cwd", h.repo(), "--lineage", "F", "--target", "sha256:target", "--expected-revision", "rev-1",
		"--lens", "review-risk", "--order", "0", "--input", filepath.Join(h.root(), "frozen-reviewer.json"))
	contractB6EqualCalls(t, h, capture, capture)
	contractB6ModelRuns(t, h, true, true)
	if got := contractB6ReadFile(t, filepath.Join(h.root(), "frozen-reviewer.json")); got != `{"evidence":["inspected the complete frozen candidate scope named by the capture binding"],"findings":[],"inspection":{"paths":["internal/frozen.go","docs/frozen-input.txt"],"status":"completed"},"subject_hash":"sha256:subject"}` {
		t.Fatalf("payload = %s", got)
	}

	start := func(command string) statusEnvelope {
		var envelope statusEnvelope
		envelope.NextTransition.Kind = "execute"
		envelope.NextTransition.Execute.Command = command
		return envelope
	}
	h = contractB6NewHarness(t, contractB6OK(`{"lineage_id":"F2","target_identity":"T","store_revision":"R"}`))
	if err := startFrozenLineageWithConsent(h.run, start("lsh review start --cwd /x --consent=relay --lineage F2 --consent=relay")); err != nil {
		t.Fatal(err)
	}
	contractB6EqualCalls(t, h, contractB6Argv("review", "start", "--cwd", "/x", "--consent=granted", "--lineage", "F2", "--consent=granted"))
	if h.cwdOf(t, 1) != h.repo() || h.run.sandbox.Lineage != "F2" || h.run.sandbox.Target != "T" || h.run.sandbox.Revision != "R" {
		t.Fatalf("sandbox = %+v", h.run.sandbox)
	}
	h = contractB6NewHarness(t)
	contractB6WantErr(t, startFrozenLineageWithConsent(h.run, start("lsh review start --consent relay")), `printed START did not request consent: "lsh review start --consent relay"`)
	contractB6WantErr(t, startFrozenLineageWithConsent(h.run, start("")), "carried no command to run")
	if h.starts(t) != 0 {
		t.Fatal("a refused START ran")
	}
	for _, c := range []struct {
		reply contractB6Reply
		want  string
	}{
		// A failing START is not remembered, so the message names no lineage.
		{contractB6Reply{code: 2, stdout: `{"lineage_id":"F2"}`, stderr: "denied\nx"}, `granted printed START = exit 2 lineage "": denied`},
		{contractB6OK(`{"state":"created"}`), `granted printed START = exit 0 lineage "": `},
	} {
		h := contractB6NewHarness(t, c.reply)
		contractB6WantErr(t, startFrozenLineageWithConsent(h.run, start("lsh review start --consent=relay")), c.want)
	}
}

// contractB6FrozenScript is the stand-in conversation of a successful j90
// drive: the selectorless and explicit reads, the granted START, the capture,
// the refused drifted finalize, two printed finalizes around the evidence
// capture and the refused drifted delivery.
func contractB6FrozenScript(t *testing.T) []contractB6Reply {
	t.Helper()
	intended := func(inventory string) contractB6Reply {
		return contractB6OK(contractB6JSON(t, map[string]any{"next_transition": map[string]any{"kind": "collect", "reason_code": "intended_untracked_selection_required",
			"collect": map[string]any{"inputs": []any{map[string]any{"name": "intended_untracked", "arguments": []any{contractB6Arg("expected_untracked_inventory", inventory)}}}}}}))
	}
	execute := func(operation, command string, extra map[string]any, arguments ...map[string]any) contractB6Reply {
		status := map[string]any{"next_transition": map[string]any{"kind": "execute", "execute": map[string]any{"operation": operation, "command": command, "arguments": arguments}}}
		for key, value := range extra {
			status[key] = value
		}
		return contractB6OK(contractB6JSON(t, status))
	}
	binding := contractB6OK(contractB6FrozenDocument(t, nil))
	return []contractB6Reply{
		intended("INV-1"), // 1 selectorless STATUS
		intended("INV-1"), // 2 selectorless STATUS (selection read)
		execute("review.start", "lsh review start --cwd /R --lineage F --consent=relay", nil), // 3 selected STATUS
		contractB6OK(`{"lineage_id":"F","state":"reviewing"}`),                                // 4 granted START
		binding,            // 5 explicit STATUS
		intended("INV-2"),  // 6 drifted selectorless STATUS
		binding,            // 7 explicit STATUS after drift
		contractB6OK("{}"), // 8 capture-result
		contractB6OK(`{"next_transition":{"kind":"stop","reason_code":"native_stop_required"}}`), // 9 occupied STATUS
		{code: 1, stderr: "drifted"}, // 10 drifted finalize
		execute("review.finalize", "lsh review finalize --cwd /R --lineage F --captured-results=true", nil), // 11 restored STATUS
		contractB6OK("{}"), // 12 printed finalize
		intended("INV-3"),  // 13 selection read
		contractB6OK(contractB6CollectStatus(t, "F", "validating", "verification_evidence_required", nil, map[string]any{"name": "verification_evidence",
			"arguments": []any{contractB6Arg("lineage", "F"), contractB6Arg("target", "sha256:target"), contractB6Arg("expected-revision", "rev-2")}})), // 14 evidence STATUS
		contractB6OK("{}"), // 15 capture-evidence
		intended("INV-4"),  // 16 selection read
		execute("review.finalize", "lsh review finalize --cwd /R --lineage F --captured-evidence=true", nil), // 17 approval STATUS
		contractB6OK("{}"), // 18 printed finalize
		intended("INV-5"),  // 19 selection read
		execute("review.start", "lsh review start --cwd /R --lineage F2", map[string]any{"receipt": map[string]any{"status": "not_applicable"}}, contractB6Arg("lineage", "F2")), // 20 drifted STATUS
		{code: 1, stdout: `{"allowed":false}`}, // 21 post-apply
	}
}

func contractB6FrozenHarness(t *testing.T, replies ...contractB6Reply) *contractB6Harness {
	t.Helper()
	h := contractB6GitHarness(t, nil, replies...)
	if err := h.run.sandbox.write(filepath.Join(h.repo(), ".git", "lsh", "review-transactions", "v2", "F", "state.json"), "{}\n"); err != nil {
		t.Fatal(err)
	}
	return h
}

func TestContractB6ExerciseFrozenLineageResume(t *testing.T) {
	h := contractB6FrozenHarness(t, contractB6FrozenScript(t)...)
	if err := exerciseFrozenLineageResume(h.run); err != nil {
		t.Fatal(err)
	}
	selected := func(inventory string, paths ...string) []string {
		out := []string{"--untracked-scope=select", "--expected-untracked-inventory=" + inventory}
		for _, path := range paths {
			out = append(out, "--intended-untracked="+path)
		}
		return out
	}
	contractB6EqualCalls(t, h,
		contractB6FrozenArgv(h, ""),
		contractB6FrozenArgv(h, ""),
		contractB6FrozenArgv(h, "", selected("INV-1", "docs/frozen-input.txt")...),
		contractB6Argv("review", "start", "--cwd", "/R", "--lineage", "F", "--consent=granted"),
		contractB6FrozenArgv(h, "F"),
		contractB6FrozenArgv(h, ""),
		contractB6FrozenArgv(h, "F"),
		contractB6Argv("review", "capture-result", "--cwd", h.repo(), "--lineage", "F", "--target", "sha256:target", "--expected-revision", "rev-1",
			"--lens", "review-risk", "--order", "0", "--input", filepath.Join(h.root(), "frozen-reviewer.json")),
		contractB6FrozenArgv(h, "F"),
		contractB6Argv("review", "finalize", "--cwd", h.repo(), "--lineage", "F", "--captured-results=true"),
		contractB6FrozenArgv(h, "F", selected("INV-1", "docs/frozen-input.txt")...),
		contractB6Argv("review", "finalize", "--cwd", "/R", "--lineage", "F", "--captured-results=true"),
		contractB6FrozenArgv(h, "F"),
		contractB6FrozenArgv(h, "F", selected("INV-3", "docs/frozen-input.txt")...),
		contractB6Argv("review", "capture-evidence", "--cwd", h.repo(), "--lineage", "F", "--target", "sha256:target", "--expected-revision", "rev-2",
			"--outcome", "passed", "--input", filepath.Join(h.root(), "frozen-evidence.txt")),
		contractB6FrozenArgv(h, "F"),
		contractB6FrozenArgv(h, "F", selected("INV-4", "docs/frozen-input.txt")...),
		contractB6Argv("review", "finalize", "--cwd", "/R", "--lineage", "F", "--captured-evidence=true"),
		contractB6FrozenArgv(h, "F"),
		contractB6FrozenArgv(h, "F", selected("INV-5", "docs/frozen-input.txt", "docs/live-drift.txt")...),
		contractB6Argv("review", "validate", "--cwd", h.repo(), "--lineage", "F", "--gate", "post-apply"),
	)
	runs := make([]bool, 21)
	runs[7] = true
	contractB6ModelRuns(t, h, runs...)
	if got := contractB6ReadFile(t, filepath.Join(h.root(), "frozen-evidence.txt")); got != "focused verification passed\n" {
		t.Fatalf("evidence = %q", got)
	}
	if h.run.sandbox.Lineage != "F" {
		t.Fatalf("lineage = %q", h.run.sandbox.Lineage)
	}
	// The workspace ends drifted again: changed tracked file staged, both
	// untracked files present.
	if got := contractB6Git(t, h.run.sandbox, h.repo(), "status", "--porcelain", "--untracked-files=all"); got != "A  internal/frozen.go\n?? docs/frozen-input.txt\n?? docs/live-drift.txt" {
		t.Fatalf("status = %q", got)
	}
	if got := contractB6Git(t, h.run.sandbox, h.repo(), "show", ":internal/frozen.go"); got+"\n" != frozenLineageChanged {
		t.Fatalf("staged frozen.go = %q", got)
	}
	if got := contractB6ReadFile(t, filepath.Join(h.repo(), "docs", "frozen-input.txt")); got != "frozen\n" {
		t.Fatalf("frozen-input.txt = %q", got)
	}
	if got := contractB6ReadFile(t, filepath.Join(h.repo(), "docs", "live-drift.txt")); got != "live drift\n" {
		t.Fatalf("live-drift.txt = %q", got)
	}
}

func TestContractB6ExerciseFrozenLineageResumeFailures(t *testing.T) {
	script := contractB6FrozenScript(t)
	replace := func(index int, reply contractB6Reply) []contractB6Reply {
		out := append([]contractB6Reply{}, script[:index]...)
		return append(out, reply)
	}
	stop := contractB6OK(`{"next_transition":{"kind":"stop"}}`)
	for _, c := range []struct {
		replies []contractB6Reply
		want    string
		exact   bool
	}{
		{replace(0, stop), "initial selectorless STATUS = {Kind:stop ", false},
		{replace(0, contractB6Reply{code: 1, stderr: "x"}), "initial selectorless STATUS = {Kind: ReasonCode: ", false},
		{replace(2, stop), "selected v2 Claude Code START = {Kind:stop ", false},
		{replace(3, contractB6Reply{code: 1, stderr: "no"}), `granted printed START = exit 1 lineage "": no`, true},
		{replace(4, contractB6Reply{code: 2, stderr: "gone"}), "STATUS exited 2: gone", true},
		{replace(4, contractB6OK(contractB6FrozenDocument(t, func(m map[string]any) { m["frozen"].(map[string]any)["tier"] = "high" }))), "frozen authority/projection binding = frozen={Tier:high ", false},
		{replace(5, stop), "drifted selectorless STATUS = {Kind:stop ", false},
		{replace(6, contractB6OK(contractB6FrozenDocument(t, func(m map[string]any) { m["projection"].(map[string]any)["base_tree"] = "b2" }))), "live drift changed frozen projection binding", true},
		{replace(7, contractB6Reply{code: 3, stderr: "busy"}), "capture frozen result exited 3: busy", true},
		{replace(8, stop), "drifted occupied frozen status = {Kind:stop ReasonCode: ", false},
		{replace(9, contractB6OK("{}")), "drifted frozen finalize must refuse, got exit 0", true},
		{replace(10, stop), "restored frozen finalize = {Kind:stop ", false},
		{replace(11, contractB6Reply{code: 1}), "finalize captured result = {", false},
		{replace(13, stop), "frozen verification evidence = {Kind:stop ", false},
		{replace(14, contractB6Reply{code: 4, stderr: "no"}), "capture frozen evidence exited 4: no", true},
		{replace(16, stop), "frozen approval finalize = {Kind:stop ", false},
		{replace(17, contractB6Reply{code: 1}), "finalize frozen evidence = {", false},
		{replace(19, contractB6OK(`{"next_transition":{"kind":"execute","execute":{"operation":"review.start","arguments":[{"name":"lineage","value":"F2"}]}}}`)), "drifted receipt applicability = {Kind:execute ", false},
		{replace(19, contractB6OK(`{"receipt":{"status":"not_applicable"},"next_transition":{"kind":"execute","execute":{"operation":"review.start","arguments":[{"name":"lineage","value":"F"}]}}}`)), "drifted receipt applicability = ", false},
		{replace(19, contractB6OK(`{"receipt":{"status":"not_applicable"},"next_transition":{"kind":"execute","execute":{"operation":"review.finalize"}}}`)), "drifted receipt applicability = ", false},
		{replace(20, contractB6OK(" {\"allowed\":true}\n")), `drifted delivery was authorized: {"allowed":true}`, true},
	} {
		h := contractB6FrozenHarness(t, c.replies...)
		err := exerciseFrozenLineageResume(h.run)
		if c.exact {
			contractB6WantErr(t, err, c.want)
		} else {
			contractB6WantErrPrefix(t, err, c.want)
		}
	}
	// A STATUS read that writes into the authority store is caught: the
	// stand-in adds a record on its sixth start (the drifted selectorless read).
	h := contractB6FrozenHarness(t, script...)
	path := filepath.Join(h.bin, "lsh")
	body := strings.Replace(contractB6ReadFile(t, path), "cat \"$d/out-$n\"",
		"[ \"$n\" = 6 ] && : > '"+filepath.Join(h.repo(), ".git", "lsh", "review-transactions", "v2", "F", "new.json")+"'\ncat \"$d/out-$n\"", 1)
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	contractB6WantErr(t, exerciseFrozenLineageResume(h.run), "read-only frozen STATUS mutated authority inventory: count 1/1 err=<nil>")
	// Without a store the first inventory read fails with the file-system error.
	h = contractB6GitHarness(t, nil, script...)
	if err := exerciseFrozenLineageResume(h.run); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing store = %v", err)
	}
}

// ---------------------------------------------------------------------------
// Scope-changed fixture (j76)
// ---------------------------------------------------------------------------

// contractB6ScopeStatus is a reviewing STATUS publishing one capture slot per
// remaining lens, bound to the given subject prefix and repository context.
func contractB6ScopeStatus(t *testing.T, lineage, tag string, lenses ...string) string {
	t.Helper()
	inputs := []map[string]any{}
	for index, lens := range lenses {
		inputs = append(inputs, contractB6ReviewerInput(lineage, lens, strconv.Itoa(index), "sha256:"+tag+"-"+lens, contractB6Arg("repository-context", "ctx-"+tag)))
	}
	return contractB6CollectStatus(t, lineage, "reviewing", "reviewer_results_required", []string{"internal/auth/session.go"}, inputs...)
}

func contractB6ScopeBinding(lineage, tag, lens, order string) scopeChangedFixtureBinding {
	return scopeChangedFixtureBinding{lens: lens, subject: "sha256:" + tag + "-" + lens, context: "ctx-" + tag, lineage: lineage,
		target: "sha256:target", revision: "rev-1", order: order, paths: []string{"internal/auth/session.go"}}
}

func TestContractB6ScopeChangedBindings(t *testing.T) {
	if got := scopeChangedFixtureBindingKey("predecessor-subject", "review-risk"); got != "scope-changed-fixture-predecessor-subject-review-risk" {
		t.Fatalf("binding key = %q", got)
	}
	status := contractB6ScopeStatus(t, "P", "pred", contractB6Lenses...)
	h := contractB6NewHarness(t, contractB6OK(status), contractB6OK(status))
	binding, err := scopeChangedFixtureNextBinding(h.run, "P", "review-readability")
	if err != nil || !reflect.DeepEqual(binding, contractB6ScopeBinding("P", "pred", "review-readability", "2")) {
		t.Fatalf("binding = %+v, %v", binding, err)
	}
	envelope, err := scopeChangedFixtureStatus(h.run, "P")
	if err != nil || requireScopeChangedFixtureFourLensSlots(envelope) != nil {
		t.Fatalf("four slots: %v", err)
	}
	argv := contractB6Argv("review", "status", "--cwd", h.repo(), "--contract", reviewContractV2, "--next-transition", "--lineage", "P")
	contractB6EqualCalls(t, h, argv, argv)

	for _, c := range []struct {
		stdout string
		want   string
	}{
		{strings.Replace(status, `"reviewing"`, `"approved"`, 1), "P does not offer reviewing capture slots: "},
		{contractB6CollectStatus(t, "P", "reviewing", "x", nil), "P does not offer reviewing capture slots: "},
		{contractB6ScopeStatus(t, "P", "pred", "review-risk"), `P does not offer exact "review-readability" capture slot`},
		{strings.Replace(status, `"review.capture-result"`, `"review.other"`, 3), `P does not offer exact "review-readability" capture slot`},
		{contractB6ScopeStatus(t, "Q", "pred", contractB6Lenses...), "P does not offer reviewing capture slots: "},
		{strings.Replace(contractB6ScopeStatus(t, "P", "pred", "review-readability"), `"value":"ctx-pred"`, `"value":""`, 1), `P capture binding = {Name:reviewer_result `},
	} {
		h := contractB6NewHarness(t, contractB6OK(c.stdout))
		_, err := scopeChangedFixtureNextBinding(h.run, "P", "review-readability")
		contractB6WantErrPrefix(t, err, c.want)
	}
	// An input lineage other than the requested one is incomplete.
	mixed := strings.Replace(contractB6ScopeStatus(t, "P", "pred", "review-readability"), `"--lineage=P","value":"P"`, `"--lineage=P","value":"Z"`, 1)
	h = contractB6NewHarness(t, contractB6OK(mixed))
	_, err = scopeChangedFixtureNextBinding(h.run, "P", "review-readability")
	if !strings.HasSuffix(contractB6ErrText(err), `, want complete exact "review-readability" slot`) {
		t.Fatalf("error = %v", err)
	}

	decode := func(raw string) statusEnvelope {
		var envelope statusEnvelope
		if err := json.Unmarshal([]byte(raw), &envelope); err != nil {
			t.Fatal(err)
		}
		return envelope
	}
	contractB6WantErr(t, requireScopeChangedFixtureFourLensSlots(decode(contractB6ScopeStatus(t, "P", "pred", contractB6Lenses[:3]...))), "high-risk status publishes 3 reviewer slots, want 4")
	contractB6WantErrPrefix(t, requireScopeChangedFixtureFourLensSlots(decode(contractB6ScopeStatus(t, "P", "pred", "review-risk", "review-risk", "review-readability", "review-reliability"))),
		"high-risk capture slot = {Name:reviewer_result ")
	contractB6WantErrPrefix(t, requireScopeChangedFixtureFourLensSlots(decode(contractB6ScopeStatus(t, "P", "pred", "review-risk", "review-other", "review-readability", "review-reliability"))),
		"high-risk capture slot = ")
	if err := requireScopeChangedFixtureFourLensSlots(decode(contractB6ScopeStatus(t, "P", "pred", "review-reliability", "review-readability", "review-resilience", "review-risk"))); err != nil {
		t.Fatalf("any order of the four lenses passes: %v", err)
	}

	// equals compares every field, paths included.
	a := contractB6ScopeBinding("P", "pred", "review-risk", "0")
	if !a.equals(contractB6ScopeBinding("P", "pred", "review-risk", "0")) {
		t.Fatal("equal bindings differ")
	}
	for _, change := range []func(*scopeChangedFixtureBinding){
		func(b *scopeChangedFixtureBinding) { b.lens = "x" }, func(b *scopeChangedFixtureBinding) { b.subject = "x" },
		func(b *scopeChangedFixtureBinding) { b.context = "x" }, func(b *scopeChangedFixtureBinding) { b.lineage = "x" },
		func(b *scopeChangedFixtureBinding) { b.target = "x" }, func(b *scopeChangedFixtureBinding) { b.revision = "x" },
		func(b *scopeChangedFixtureBinding) { b.order = "x" }, func(b *scopeChangedFixtureBinding) { b.paths = append(b.paths, "x") },
	} {
		b := contractB6ScopeBinding("P", "pred", "review-risk", "0")
		change(&b)
		if a.equals(b) {
			t.Errorf("binding %+v equals %+v", b, a)
		}
	}
}

func TestContractB6ScopeChangedPayloadAndCapture(t *testing.T) {
	binding := contractB6ScopeBinding("P", "pred", "review-risk", "0")
	critical, err := scopeChangedFixturePayload(binding, "risk", []string{"b", "a"}, true)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"evidence":["inspected the complete frozen candidate scope named by the capture binding"],"findings":[{"causal_disposition":"introduced","claim":"the reviewed authentication path accepts an unsafe token","evidence_class":"deterministic","location":"internal/auth/session.go:5","proof_refs":["internal/auth/session.go:5"],"severity":"CRITICAL"}],"inspection":{"paths":["b","a"],"status":"completed"},"lens":"risk","subject_hash":"sha256:pred-review-risk"}`; string(critical) != want {
		t.Fatalf("critical payload = %s", critical)
	}
	clean, err := scopeChangedFixturePayload(binding, "review-risk", nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"evidence":["inspected the complete frozen candidate scope named by the capture binding"],"findings":[],"inspection":{"paths":null,"status":"completed"},"lens":"review-risk","subject_hash":"sha256:pred-review-risk"}`; string(clean) != want {
		t.Fatalf("clean payload = %s", clean)
	}

	h := contractB6NewHarness(t, contractB6OK("out"))
	observation, err := captureScopeChangedFixtureResult(h.run, binding, []byte("payload"), "x.json")
	if err != nil || observation.Stdout != "out" {
		t.Fatalf("observation %+v, %v", observation, err)
	}
	contractB6EqualCalls(t, h, contractB6Argv("review", "capture-result", "--repository-context", "ctx-pred", "--lineage", "P", "--target", "sha256:target",
		"--expected-revision", "rev-1", "--lens", "review-risk", "--order", "0", "--input", filepath.Join(h.root(), "x.json")))
	contractB6ModelRuns(t, h, true)
	if contractB6ReadFile(t, filepath.Join(h.root(), "x.json")) != "payload" || h.cwdOf(t, 1) != h.repo() {
		t.Fatal("payload file or cwd")
	}
	h.run.sandbox.Root = filepath.Join(h.root(), "missing")
	if _, err := captureScopeChangedFixtureResult(h.run, binding, nil, "x.json"); !errors.Is(err, os.ErrNotExist) || len(h.calls()) != 1 {
		t.Fatalf("unwritable scratch = %v", err)
	}

	if err := requireScopeChangedFixtureCapture(Observation{Stdout: " {\"admission_decision\":\"completed\"}\n"}); err != nil {
		t.Fatal(err)
	}
	contractB6WantErr(t, requireScopeChangedFixtureCapture(Observation{ExitCode: 1, Stderr: "no\nx"}), "capture successor slot: no")
	contractB6WantErr(t, requireScopeChangedFixtureCapture(Observation{Stdout: `{"admission_decision":"pending"}`}), `capture successor slot result = "{\"admission_decision\":\"pending\"}", <nil>; want completed`)
	contractB6WantErr(t, requireScopeChangedFixtureCapture(Observation{Stdout: `x`}), `capture successor slot result = "x", invalid character 'x' looking for beginning of value; want completed`)
}

func TestContractB6CaptureScopeChangedFixturePredecessorAndSuccessor(t *testing.T) {
	completed := contractB6OK(`{"admission_decision":"completed"}`)
	order := scopeChangedFixtureLenses
	script := func(lineage, tag string) []contractB6Reply {
		status := contractB6OK(contractB6ScopeStatus(t, lineage, tag, order...))
		return []contractB6Reply{status, status, completed, status, completed, status, completed, status, completed}
	}
	calls := func(h *contractB6Harness, lineage, tag, prefix string, forms ...string) [][]string {
		status := contractB6Argv("review", "status", "--cwd", h.repo(), "--contract", reviewContractV2, "--next-transition", "--lineage", lineage)
		out := [][]string{}
		for index, lens := range order {
			out = append(out, status)
			if index == 0 {
				out = append(out, status)
			}
			out = append(out, contractB6Argv("review", "capture-result", "--repository-context", "ctx-"+tag, "--lineage", lineage, "--target", "sha256:target",
				"--expected-revision", "rev-1", "--lens", lens, "--order", strconv.Itoa(index), "--input", filepath.Join(h.root(), prefix+"-"+strconv.Itoa(index)+".json")))
		}
		return out
	}
	h := contractB6NewHarness(t, script(contractB6PredLin, "pred")...)
	if err := captureScopeChangedFixturePredecessor(h.run); err != nil {
		t.Fatal(err)
	}
	contractB6EqualCalls(t, h, calls(h, contractB6PredLin, "pred", "predecessor")...)
	contractB6ModelRuns(t, h, false, false, true, false, true, false, true, false, true)
	wantScratch := map[string]string{"scope-changed-fixture-predecessor-target": "sha256:target"}
	for _, lens := range order {
		wantScratch["scope-changed-fixture-predecessor-subject-"+lens] = "sha256:pred-" + lens
		wantScratch["scope-changed-fixture-predecessor-context-"+lens] = "ctx-pred"
	}
	if !reflect.DeepEqual(h.run.sandbox.Scratch, wantScratch) {
		t.Fatalf("scratch = %q", h.run.sandbox.Scratch)
	}
	for index, lens := range order {
		got := contractB6ReadFile(t, filepath.Join(h.root(), "predecessor-"+strconv.Itoa(index)+".json"))
		if strings.Contains(got, `"severity":"CRITICAL"`) != (index < 3) || !strings.Contains(got, `"lens":"`+lens+`"`) {
			t.Errorf("predecessor payload %d = %s", index, got)
		}
	}

	// The successor reuses the predecessor scratch to demand fresh bindings,
	// and sends the short forms of the resilience and readability lenses.
	successor := contractB6NewHarness(t, script(contractB6SuccLin, "succ")...)
	for key, value := range wantScratch {
		successor.run.sandbox.Scratch[key] = value
	}
	if err := captureScopeChangedFixtureSuccessor(successor.run); err != nil {
		t.Fatal(err)
	}
	contractB6EqualCalls(t, successor, calls(successor, contractB6SuccLin, "succ", "successor")...)
	for index, form := range []string{"review-risk", "resilience", "readability", "review-reliability"} {
		got := contractB6ReadFile(t, filepath.Join(successor.root(), "successor-"+strconv.Itoa(index)+".json"))
		if strings.Contains(got, "CRITICAL") || !strings.Contains(got, `"lens":"`+form+`"`) {
			t.Errorf("successor payload %d = %s", index, got)
		}
	}
	// A successor binding that keeps the predecessor's subject or context fails.
	for _, tag := range []string{"pred"} {
		h := contractB6NewHarness(t, script(contractB6SuccLin, tag)...)
		for key, value := range wantScratch {
			h.run.sandbox.Scratch[key] = value
		}
		contractB6WantErr(t, captureScopeChangedFixtureSuccessor(h.run), "successor review-risk binding did not receive new subject and repository context")
	}
	h = contractB6NewHarness(t, contractB6OK(contractB6ScopeStatus(t, contractB6SuccLin, "succ", order...)), contractB6OK(contractB6ScopeStatus(t, contractB6SuccLin, "succ", order[:3]...)))
	contractB6WantErr(t, captureScopeChangedFixtureSuccessor(h.run), "high-risk status publishes 3 reviewer slots, want 4")
	h = contractB6NewHarness(t, contractB6OK(contractB6ScopeStatus(t, contractB6PredLin, "pred", order...)), contractB6OK(contractB6ScopeStatus(t, contractB6PredLin, "pred", order...)),
		contractB6Reply{code: 2, stderr: "refused"})
	contractB6WantErr(t, captureScopeChangedFixturePredecessor(h.run), "capture successor slot: refused")
	h = contractB6NewHarness(t, contractB6OK(contractB6ScopeStatus(t, contractB6PredLin, "pred", "review-risk")), contractB6OK(contractB6ScopeStatus(t, contractB6PredLin, "pred", "review-risk")))
	contractB6WantErr(t, captureScopeChangedFixturePredecessor(h.run), "high-risk status publishes 1 reviewer slots, want 4")
}

func TestContractB6ApplyScopeChangedFixtureCorrection(t *testing.T) {
	sandbox := contractB6Sandbox(t)
	contractB6Fixtures(t, sandbox, baseRepo, stageAuthCode, applyScopeChangedFixtureCorrection)
	if got := contractB6Git(t, sandbox, sandbox.Repo, "status", "--porcelain"); got != "A  internal/auth/policy.go\nA  internal/auth/session.go" {
		t.Fatalf("status = %q", got)
	}
	if got := contractB6ReadFile(t, filepath.Join(sandbox.Repo, "internal", "auth", "session.go")); got != "package auth\n\n// CheckToken reports whether a session token is long enough.\nfunc CheckToken(token string) bool {\n\treturn len(token) >= 16\n}\n" {
		t.Fatalf("session.go = %q", got)
	}
	if got := contractB6ReadFile(t, filepath.Join(sandbox.Repo, "internal", "auth", "policy.go")); got != "package auth\n\nconst minimumTokenLength = 16\n" {
		t.Fatalf("policy.go = %q", got)
	}
	other := contractB6Sandbox(t)
	contractB6Fixtures(t, other, baseRepo, stageAuthCode)
	if err := other.write(filepath.Join(other.Repo, "z.txt"), "z\n"); err != nil {
		t.Fatal(err)
	}
	contractB6Git(t, other, other.Repo, "add", "z.txt")
	contractB6WantErr(t, applyScopeChangedFixtureCorrection(other), `scope-changed correction paths = "internal/auth/policy.go\ninternal/auth/session.go\nz.txt", <nil>`)
}

func TestContractB6RecoverScopeChangedFixtureSuccessor(t *testing.T) {
	predecessor := contractB6OK(`{"authority":{"lineage_id":"` + contractB6PredLin + `","state":"correction_required","revision":"rev-3"}}`)
	recovered := contractB6OK(`{"lineage_id":"` + contractB6SuccLin + `","state":"reviewing","target_identity":"sha256:new"}`)
	h := contractB6NewHarness(t, predecessor, recovered)
	h.run.sandbox.Scratch["scope-changed-fixture-predecessor-target"] = "sha256:old"
	if err := recoverScopeChangedFixtureSuccessor(h.run); err != nil {
		t.Fatal(err)
	}
	contractB6EqualCalls(t, h,
		contractB6Argv("review", "status", "--cwd", h.repo(), "--contract", reviewContractV2, "--next-transition", "--lineage", contractB6PredLin),
		contractB6Argv("review", "recover", "--predecessor-lineage", contractB6PredLin, "--expected-predecessor-revision", "rev-3",
			"--successor-lineage", contractB6SuccLin, "--disposition", "scope_changed", "--cwd", h.repo()))
	for _, c := range []struct {
		replies []contractB6Reply
		want    string
	}{
		{[]contractB6Reply{contractB6OK(`{"authority":{"lineage_id":"` + contractB6PredLin + `","state":"reviewing","revision":"rev-3"}}`)},
			"scope-changed recovery predecessor = {LineageID:issue-2618-high-risk-predecessor State:reviewing Revision:rev-3}"},
		{[]contractB6Reply{predecessor, contractB6OK(`{"lineage_id":"x","state":"reviewing","target_identity":"sha256:new"}`)},
			"scope-changed fixture successor = {Operation: LineageID:x State:reviewing StoreRevision: PredecessorLineageID: TargetIdentity:sha256:new}, <nil>"},
		{[]contractB6Reply{predecessor, contractB6OK(`{"lineage_id":"` + contractB6SuccLin + `","state":"approved","target_identity":"sha256:new"}`)},
			"scope-changed fixture successor = {Operation: LineageID:issue-2618-scope-changed-successor State:approved "},
		{[]contractB6Reply{predecessor, contractB6OK(`{"lineage_id":"` + contractB6SuccLin + `","state":"reviewing","target_identity":"sha256:old"}`)},
			"scope-changed fixture successor = {Operation: LineageID:issue-2618-scope-changed-successor State:reviewing StoreRevision: PredecessorLineageID: TargetIdentity:sha256:old}, <nil>"},
		{[]contractB6Reply{predecessor, {code: 2, stderr: "refused"}},
			"scope-changed fixture successor = {Operation: LineageID: State: StoreRevision: PredecessorLineageID: TargetIdentity:}, scope-changed fixture recovery exited 2: refused"},
	} {
		h := contractB6NewHarness(t, c.replies...)
		h.run.sandbox.Scratch["scope-changed-fixture-predecessor-target"] = "sha256:old"
		contractB6WantErrPrefix(t, recoverScopeChangedFixtureSuccessor(h.run), c.want)
	}
}

func TestContractB6RejectScopeChangedFixtureNegativeControls(t *testing.T) {
	status := contractB6OK(contractB6ScopeStatus(t, contractB6SuccLin, "succ", scopeChangedFixtureLenses...))
	malformed := contractB6Reply{code: 1, stderr: "reviewer result incomplete: unexpected EOF"}
	unbound := contractB6Reply{code: 1, stderr: "binding_mismatch: subject"}
	h := contractB6NewHarness(t, status, malformed, status, unbound, status)
	if err := rejectScopeChangedFixtureNegativeControls(h.run); err != nil {
		t.Fatal(err)
	}
	statusArgv := contractB6Argv("review", "status", "--cwd", h.repo(), "--contract", reviewContractV2, "--next-transition", "--lineage", contractB6SuccLin)
	capture := func(file string) []string {
		return contractB6Argv("review", "capture-result", "--repository-context", "ctx-succ", "--lineage", contractB6SuccLin, "--target", "sha256:target",
			"--expected-revision", "rev-1", "--lens", "review-risk", "--order", "0", "--input", filepath.Join(h.root(), file))
	}
	contractB6EqualCalls(t, h, statusArgv, capture("malformed-successor.json"), statusArgv, capture("unbound-successor.json"), statusArgv)
	contractB6ModelRuns(t, h, false, true, false, true, false)
	if got := contractB6ReadFile(t, filepath.Join(h.root(), "malformed-successor.json")); got != "{" {
		t.Fatalf("malformed = %q", got)
	}
	if got := contractB6ReadFile(t, filepath.Join(h.root(), "unbound-successor.json")); got != `{"evidence":["inspected the complete frozen candidate scope named by the capture binding"],"findings":[],"inspection":{"paths":["internal/auth/session.go"],"status":"completed"},"lens":"review-risk","subject_hash":"sha256:`+strings.Repeat("0", 64)+`"}` {
		t.Fatalf("unbound = %s", got)
	}

	moved := contractB6OK(contractB6ScopeStatus(t, contractB6SuccLin, "moved", scopeChangedFixtureLenses...))
	for _, c := range []struct {
		replies []contractB6Reply
		want    string
	}{
		{[]contractB6Reply{status, {code: 0}}, `malformed successor output = exit 0 stderr ""; want incomplete, not out_of_scope`},
		{[]contractB6Reply{status, {code: 1, stderr: "out_of_scope incomplete"}}, `malformed successor output = exit 1 stderr "out_of_scope incomplete"; want incomplete, not out_of_scope`},
		{[]contractB6Reply{status, {code: 1, stderr: "bad"}}, `malformed successor output = exit 1 stderr "bad"; want incomplete, not out_of_scope`},
		{[]contractB6Reply{status, malformed, moved}, "rejected issue-2618-scope-changed-successor capture consumed or changed its slot: got "},
		{[]contractB6Reply{status, malformed, status, {code: 1, stderr: "incomplete"}}, `unbound successor output = exit 1 stderr "incomplete"; want binding_mismatch, not out_of_scope`},
		{[]contractB6Reply{status, malformed, status, {code: 1, stderr: "binding_mismatch out_of_scope"}}, `unbound successor output = exit 1 stderr "binding_mismatch out_of_scope"; want binding_mismatch, not out_of_scope`},
		{[]contractB6Reply{status, malformed, status, unbound, moved}, "rejected issue-2618-scope-changed-successor capture consumed or changed its slot: got "},
	} {
		h := contractB6NewHarness(t, c.replies...)
		contractB6WantErrPrefix(t, rejectScopeChangedFixtureNegativeControls(h.run), c.want)
	}
}
