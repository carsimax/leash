package main

// Contract tests for bench unit B5 (spec: docs/specs/go/bench-b5.md): the
// wave-one correction, retry and decline journeys, the wave-three sibling
// worktree journey, and the result types, atomic STATUS, START, capture and
// acknowledgement helpers that other journey files reuse. Product invocations
// run against a scripted shell stand-in, so no lsh binary is needed; fixtures
// run real git in a fresh sandbox.

import (
	"crypto/sha256"
	"encoding/hex"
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

type contractB5Reply struct {
	stdout, stderr string
	code           int
}

type contractB5Harness struct {
	run *journeyRun
	bin string
}

// contractB5NewHarness builds a journeyRun whose binary is a shell script that
// answers the n-th process start (counted or not) with replies[n-1], and
// records its working directory and argv (NUL-separated). An unscripted start
// exits 97.
func contractB5NewHarness(t *testing.T, replies ...contractB5Reply) *contractB5Harness {
	t.Helper()
	root := contractB5RealPath(t, t.TempDir())
	bin := filepath.Join(root, "bin")
	repo := filepath.Join(root, "repo")
	for _, dir := range []string{bin, repo} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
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
	sandbox := &Sandbox{
		Binary:    filepath.Join(bin, "lsh"),
		Root:      root,
		Home:      root,
		Repo:      repo,
		TracePath: filepath.Join(root, "git-trace.log"),
		Scratch:   map[string]string{},
	}
	return &contractB5Harness{run: &journeyRun{sandbox: sandbox, accumulator: newAccumulator()}, bin: bin}
}

func (h *contractB5Harness) repo() string { return h.run.sandbox.Repo }
func (h *contractB5Harness) root() string { return h.run.sandbox.Root }

// calls returns the argv of every counted invocation, in order.
func (h *contractB5Harness) calls() [][]string {
	out := [][]string{}
	for _, record := range h.run.accumulator.records {
		out = append(out, record.Args)
	}
	return out
}

func (h *contractB5Harness) modelRuns() []bool {
	out := []bool{}
	for _, record := range h.run.accumulator.records {
		out = append(out, record.ModelRun)
	}
	return out
}

// starts counts every process start, counted or not.
func (h *contractB5Harness) starts(t *testing.T) int {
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

func (h *contractB5Harness) cwdOf(t *testing.T, n int) string {
	t.Helper()
	return strings.TrimSpace(contractB5ReadFile(t, filepath.Join(h.bin, "cwd-"+strconv.Itoa(n))))
}

// argvOf is the argv the n-th process start received (counted or not).
func (h *contractB5Harness) argvOf(t *testing.T, n int) []string {
	t.Helper()
	raw := contractB5ReadFile(t, filepath.Join(h.bin, "argv-"+strconv.Itoa(n)))
	return strings.Split(strings.TrimSuffix(raw, "\x00"), "\x00")
}

func contractB5RealPath(t *testing.T, path string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

func contractB5Argv(parts ...string) []string { return parts }

func contractB5EqualCalls(t *testing.T, h *contractB5Harness, want ...[]string) {
	t.Helper()
	got := h.calls()
	if len(want) == 0 {
		want = [][]string{}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("invocations:\n got %q\nwant %q", got, want)
	}
}

func contractB5ErrText(err error) string {
	if err == nil {
		return "<nil>"
	}
	return err.Error()
}

func contractB5WantErr(t *testing.T, err error, want string) {
	t.Helper()
	if got := contractB5ErrText(err); got != want {
		t.Fatalf("error:\n got %q\nwant %q", got, want)
	}
}

func contractB5WantErrPrefix(t *testing.T, err error, prefix string) {
	t.Helper()
	if got := contractB5ErrText(err); !strings.HasPrefix(got, prefix) {
		t.Fatalf("error:\n got %q\nwant prefix %q", got, prefix)
	}
}

func contractB5ReadFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func contractB5JSON(t *testing.T, value any) string {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func contractB5OK(stdout string) contractB5Reply { return contractB5Reply{stdout: stdout} }

// contractB5Arg is one transition argument with its printed token.
func contractB5Arg(name, value string) map[string]any {
	return map[string]any{"name": name, "value": value, "token": "--" + name + "=" + value}
}

// contractB5ReviewerInput is one reviewer-result collect slot.
func contractB5ReviewerInput(lineage, lens, order string) map[string]any {
	return map[string]any{
		"name": "reviewer_result", "capture_operation": "review.capture-result",
		"arguments": []any{contractB5Arg("lineage", lineage), contractB5Arg("target", "sha256:target"),
			contractB5Arg("expected-revision", "rev-1"), contractB5Arg("lens", lens), contractB5Arg("order", order)},
		"artifact_subject": map[string]any{"subject_hash": "sha256:subject-" + order},
	}
}

// contractB5CollectStatus is a STATUS envelope waiting on reviewer results.
func contractB5CollectStatus(t *testing.T, lineage, state, reason string, inputs ...map[string]any) string {
	t.Helper()
	return contractB5JSON(t, map[string]any{
		"authority":       map[string]any{"lineage_id": lineage, "state": state, "revision": "rev-1"},
		"target_identity": "sha256:target",
		"projection":      map[string]any{"paths": []string{"candidate.go"}},
		"next_transition": map[string]any{"kind": "collect", "reason_code": reason, "collect": map[string]any{"inputs": inputs}},
	})
}

func contractB5Journey(t *testing.T, journeys []Journey, id string) Journey {
	t.Helper()
	for _, journey := range journeys {
		if journey.ID == id {
			return journey
		}
	}
	t.Fatalf("journey %s not found", id)
	return Journey{}
}

func contractB5Step(t *testing.T, journey Journey, name string, occurrence int) Step {
	t.Helper()
	seen := 0
	for _, step := range journey.Steps {
		if step.Name == name {
			seen++
			if seen == occurrence {
				return step
			}
		}
	}
	t.Fatalf("step %q #%d not found in %s", name, occurrence, journey.ID)
	return Step{}
}

// contractB5Sandbox is a real sandbox laid out by B2's newSandbox, with a
// resolved root.
func contractB5Sandbox(t *testing.T) *Sandbox {
	t.Helper()
	sandbox, err := newSandbox("/nonexistent/lsh", contractB5RealPath(t, t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	return sandbox
}

// contractB5Git runs git for the test itself, isolated from the user's and the
// system's configuration.
func contractB5Git(t *testing.T, sandbox *Sandbox, dir string, args ...string) string {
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

func contractB5Fixtures(t *testing.T, sandbox *Sandbox, fixtures ...func(*Sandbox) error) {
	t.Helper()
	for index, fixture := range fixtures {
		if err := fixture(sandbox); err != nil {
			t.Fatalf("fixture %d: %v", index, err)
		}
	}
}

// contractB5FuncName names a top-level function value, or "closure".
func contractB5FuncName(f any) string {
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

func TestContractB5Constants(t *testing.T) {
	got := map[string]string{
		"correctedDeliveryLineage":   correctedDeliveryLineage,
		"retrySourceLineage":         retrySourceLineage,
		"retrySuccessorLineage":      retrySuccessorLineage,
		"stagedRecoveryLineage":      stagedRecoveryLineage,
		"stagedSuccessorLineage":     stagedSuccessorLineage,
		"fullScopeLineage":           fullScopeLineage,
		"fullScopeSuccessor":         fullScopeSuccessor,
		"committedCorrectionLineage": committedCorrectionLineage,
		"declineCandidateLineage":    declineCandidateLineage,
		"declineCandidatePath":       declineCandidatePath,
		"declineCandidateContents":   declineCandidateContents,
		"reviewContractV2":           reviewContractV2,
		"atomicSiblingBindingKey":    atomicSiblingBindingKey,
		"atomicBurnInitialKey":       atomicBurnInitialKey,
	}
	want := map[string]string{
		"correctedDeliveryLineage":   "wave-one-corrected-delivery",
		"retrySourceLineage":         "wave-one-final-verification-source",
		"retrySuccessorLineage":      "wave-one-final-verification-successor",
		"stagedRecoveryLineage":      "wave-one-staged-recovery-source",
		"stagedSuccessorLineage":     "wave-one-staged-recovery-successor",
		"fullScopeLineage":           "wave-one-full-scope-source",
		"fullScopeSuccessor":         "wave-one-full-scope-successor",
		"committedCorrectionLineage": "wave-one-committed-correction",
		"declineCandidateLineage":    "wave-one-candidate-decline",
		"declineCandidatePath":       "scripts/deploy.sh",
		"declineCandidateContents":   "#!/bin/sh\necho deploy\n",
		"reviewContractV2":           "lsh.review-integration/v2",
		"atomicSiblingBindingKey":    "atomic-sibling-binding",
		"atomicBurnInitialKey":       "atomic-burn-initial-binding",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("constants:\n got %q\nwant %q", got, want)
	}
}

func TestContractB5Capabilities(t *testing.T) {
	cases := []struct {
		name string
		got  *Capability
		verb string
		flag []string
	}{
		{"startNamedCapability", startNamedCapability, "review start", []string{"--cwd", "--lineage"}},
		{"captureOutcomeEvidenceCapability", captureOutcomeEvidenceCapability, "review capture-evidence", []string{"--cwd", "--lineage", "--target", "--expected-revision", "--outcome", "--input"}},
		{"finalizeValidationCapability", finalizeValidationCapability, "review finalize", []string{"--cwd", "--lineage", "--validation", "--captured-evidence"}},
		{"finalizeProceduralFailureCapability", finalizeProceduralFailureCapability, "review finalize", []string{"--cwd", "--lineage", "--captured-evidence", "--failed"}},
		{"retryFinalVerificationCapability", retryFinalVerificationCapability, "review retry-final-verification", []string{"--cwd", "--contract", "--predecessor-lineage", "--expected-predecessor-revision", "--successor-lineage", "--incident", "--actor", "--reason", "--maintainer-authorization"}},
		{"atomicReviewStatusCapability", atomicReviewStatusCapability, "review status", []string{"--cwd", "--contract", "--lineage", "--next-transition"}},
	}
	for _, c := range cases {
		if c.got == nil || strings.Join(c.got.Verb, " ") != c.verb || !reflect.DeepEqual(c.got.Flags, c.flag) || c.got.Probe != nil {
			t.Errorf("%s = %+v, want verb %q flags %q and no probe", c.name, c.got, c.verb, c.flag)
		}
	}
}

// TestContractB5LiveJourneys pins that only j59 survives B6's retirement map
// into Journeys(); the six wave-one journeys exist only as declarations.
func TestContractB5LiveJourneys(t *testing.T) {
	live := map[string]bool{}
	for _, journey := range Journeys() {
		live[journey.ID] = true
	}
	got := []string{}
	for _, journey := range append(waveOneJourneys(), waveThreeJourneys()...) {
		if live[journey.ID] {
			got = append(got, journey.ID)
		}
		if _, retired := retiredAtomicJourneyReplacements[journey.ID]; retired == live[journey.ID] {
			t.Errorf("%s: retired=%t live=%t", journey.ID, retired, live[journey.ID])
		}
	}
	if want := []string{"j59-current-status-and-start-ignore-sibling-worktree-transaction"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("live B5 journeys = %q, want %q", got, want)
	}
}

// ---------------------------------------------------------------------------
// Journey declarations
// ---------------------------------------------------------------------------

type contractB5JourneyDecl struct {
	ID, Review, Title, Source string
	Steps                     []string
}

// contractB5DescribeSteps renders each step as
// "name | requires verb [flags] | argv | markers", evaluating Args for Repo /R
// and Scratch staged-recovery-base=/B. Markers name the top-level function a
// Fixture, Composite or After references ("closure" when built inline or by a
// factory).
func contractB5DescribeSteps(journey Journey) []string {
	sandbox := &Sandbox{Repo: "/R", Lineage: "L", Revision: "V", Scratch: map[string]string{"staged-recovery-base": "/B"}}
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
			markers += " fixture=" + contractB5FuncName(step.Fixture)
		}
		if step.Composite != nil {
			markers += " composite=" + contractB5FuncName(step.Composite)
		}
		if step.After != nil {
			markers += " after=" + contractB5FuncName(step.After)
		}
		if step.AbortOnBlock || step.ByDesign != nil || step.Stdin != "" || step.Skip != nil || step.DeadEnd || step.ModelRun {
			markers += " OTHER"
		}
		out = append(out, fmt.Sprintf("%s | %s | %s |%s", step.Name, requires, args, markers))
	}
	return out
}

const (
	contractB5CapResult   = "review capture-result [--lineage --target --expected-revision --lens --order --input]"
	contractB5CapEvidence = "review capture-evidence [--cwd --lineage --target --expected-revision --outcome --input]"
	contractB5CapStatus   = "review status [--next-transition --contract --cwd]"
	contractB5CapValidate = "review validate [--cwd --gate]"
	contractB5CapResults  = "review finalize [--cwd --captured-results]"
	contractB5CapCorrect  = "review finalize [--cwd --correction-lines]"
	contractB5CapValid    = "review finalize [--cwd --lineage --validation --captured-evidence]"
	contractB5CapEvidd    = "review finalize [--cwd --captured-evidence]"
	contractB5CapRecover  = "review recover [--cwd --predecessor-lineage --expected-predecessor-revision --successor-lineage --disposition]"
	contractB5CapStart    = "review start [--cwd --lineage]"
)

var contractB5Declarations = []contractB5JourneyDecl{
	{"j44-corrected-current-changes-delivery", "opted-in",
		"Corrected current-changes receipt: one exact linked-worktree delivery is discovered selector-free",
		"issue #1819 + shape 3 (the squashed-delivery proof was hidden behind the wrong binding condition)",
		[]string{
			"fixture: linked worktree and local remote topology proven | - | - | fixture=linkedWorktreeWithRemote",
			"fixture: one exact code candidate proven staged | - | - | fixture=stageWaveCandidate",
			"review start in the linked worktree | " + contractB5CapStart + " | review start --lineage wave-one-corrected-delivery --cwd /R | after=rememberLineage",
			"capture one blocking finding and finish the lens set | " + contractB5CapResult + " | - | composite=captureCorrectableFinding",
			"finalize reviewer results into correction-required | " + contractB5CapResults + " | review finalize --lineage wave-one-corrected-delivery --captured-results=true --cwd /R | after=closure",
			"derive and execute the correction submission descriptor | " + contractB5CapCorrect + " | - | composite=submitCorrectionPlan",
			"fixture: corrected candidate proven to change only the reviewed path | - | - | fixture=writeCorrectedCandidate",
			"capture passed repository evidence for the provider correction target | " + contractB5CapEvidence + " | - | composite=capturePassedCorrectionEvidence",
			"execute the targeted validation submission descriptor and approve the corrected receipt | " + contractB5CapValid + " | - | composite=completeCorrectedReview",
			"corrected receipt and advanced current snapshot are proven | " + contractB5CapStatus + " | review status --contract lsh.review-integration/v2 --lineage wave-one-corrected-delivery --cwd /R | after=proveCorrectedReceipt",
			"fixture: corrected candidate staged tree matches the receipt | - | - | fixture=stageCorrectedTree",
			"gate pre-commit on the corrected receipt | " + contractB5CapValidate + " | review validate --gate pre-commit --cwd /R | after=closure",
			"fixture: exactly one clean delivery commit proven against upstream | - | - | fixture=commitExactCorrectedDelivery",
			"selector-free pre-push discovers the corrected receipt without recovery or another review | " + contractB5CapValidate + " | review validate --gate pre-push --cwd /R | after=proveCorrectedPrePush",
		}},
	{"j45-completed-final-verification-retry", "opted-in",
		"Completed final-verification retry: provider successor remains authoritative in inventory and post-apply",
		"issue #1915 + shape 3 (retry edge validation was gated on a validating-only successor)",
		[]string{
			"fixture: repo | - | - | fixture=baseRepo",
			"fixture: one exact code candidate proven staged | - | - | fixture=stageWaveCandidate",
			"review start | " + contractB5CapStart + " | review start --lineage wave-one-final-verification-source --cwd /R | after=rememberLineage",
			"capture every lens | " + contractB5CapResult + " | - | composite=captureAllLenses",
			"finalize reviewer results into final verification | " + contractB5CapResults + " | review finalize --lineage wave-one-final-verification-source --captured-results=true --cwd /R | after=closure",
			"capture procedural final-verification failure | " + contractB5CapEvidence + " | - | composite=captureProceduralFinalVerification",
			"complete failed final verification | review finalize [--cwd --lineage --captured-evidence --failed] | review finalize --lineage wave-one-final-verification-source --captured-evidence=true --failed=true --cwd /R | after=closure",
			"derive provider retry binding and create its validating successor | review retry-final-verification [--cwd --contract --predecessor-lineage --expected-predecessor-revision --successor-lineage --incident --actor --reason --maintainer-authorization] | - | composite=retryFinalVerification",
			"capture successful evidence against the frozen retry target | " + contractB5CapEvidence + " | - | composite=captureSuccessfulRetryEvidence",
			"complete the retry successor | " + contractB5CapValid + " | review finalize --lineage wave-one-final-verification-successor --captured-evidence=true --cwd /R | after=closure",
			"whole inventory remains complete and authoritative | review status [--cwd] | review status --cwd /R | after=proveCompletedRetryInventory",
			"selector-free post-apply remains owned by the completed retry successor | " + contractB5CapValidate + " | review validate --gate post-apply --cwd /R | after=closure",
		}},
	{"j46-correction-required-staged-recovery", "opted-in",
		"Correction-required base diff: negotiated staged recovery receives a fresh review and delivers",
		"issue #1921",
		[]string{
			"fixture: linked worktree and remote | - | - | fixture=linkedWorktreeWithRemote",
			"fixture: commit base-diff candidate | - | - | fixture=commitStagedRecoveryCandidate",
			"start workspace-projected base-diff review | " + contractB5CapStatus + " | - | composite=closure",
			"capture blocker on predecessor | " + contractB5CapResult + " | - | composite=closure",
			"enter correction-required | " + contractB5CapResults + " | review finalize --lineage wave-one-staged-recovery-source --captured-results=true --cwd /R |",
			"forecast correction | " + contractB5CapCorrect + " | review finalize --lineage wave-one-staged-recovery-source --correction-lines 3 --cwd /R |",
			"fixture: exact correction and migration staged with noise outside index | - | - | fixture=stageExpandedCorrection",
			"negotiate and execute staged recovery | " + contractB5CapRecover + " | - | composite=recoverStagedCorrection",
			"fresh successor reviewer pass | " + contractB5CapResult + " | - | composite=closure",
			"finish successor review | " + contractB5CapResults + " | review finalize --lineage wave-one-staged-recovery-successor --captured-results=true --cwd /R |",
			"capture successor verification | " + contractB5CapEvidence + " | - | composite=closure",
			"approve fresh successor | " + contractB5CapEvidd + " | review finalize --lineage wave-one-staged-recovery-successor --captured-evidence=true --cwd /R |",
			"gate exact staged candidate at pre-commit | " + contractB5CapValidate + " | review validate --lineage wave-one-staged-recovery-successor --gate pre-commit --cwd /R | after=requireStagedSuccessorGate",
			"fixture: commit reviewed overlay and remove unstaged noise | - | - | fixture=commitRecoveredStagedOverlay",
			"gate recovered delivery at pre-push | " + contractB5CapValidate + " | review validate --lineage wave-one-staged-recovery-successor --gate pre-push --cwd /R | after=requireStagedSuccessorGate",
			"gate recovered delivery at pre-pr | " + contractB5CapValidate + " | review validate --lineage wave-one-staged-recovery-successor --gate pre-pr --base-ref origin/feature --cwd /R | after=requireStagedSuccessorGate",
		}},
	{"j48-recovered-workspace-preserves-full-candidate-scope", "opted-in",
		"Recovered workspace correction: terminal authorities preserve the complete candidate scope",
		"issue #2090",
		[]string{
			"fixture: repository | - | - | fixture=baseRepo",
			"fixture: two-path candidate staged | - | - | fixture=stageFullScopeCandidate",
			"start two-path review | " + contractB5CapStart + " | review start --lineage wave-one-full-scope-source --cwd /R |",
			"capture blocker and complete lenses | " + contractB5CapResult + " | - | composite=captureCorrectableFinding",
			"enter correction-required | " + contractB5CapResults + " | review finalize --lineage wave-one-full-scope-source --captured-results=true --cwd /R |",
			"forecast strict-subset correction | " + contractB5CapCorrect + " | review finalize --lineage wave-one-full-scope-source --correction-lines 2 --cwd /R |",
			"fixture: correction touches only candidate.go | - | - | fixture=writeCorrectedCandidate",
			"capture correction-local repository evidence | " + contractB5CapEvidence + " | - | composite=closure",
			"approve corrected full candidate | " + contractB5CapValid + " | - | composite=closure",
			"fixture: stage exact corrected candidate | - | - | fixture=stageFullCorrectedTree",
			"corrected authority preserves full tree and paths | " + contractB5CapStatus + " | review status --contract lsh.review-integration/v2 --lineage wave-one-full-scope-source --cwd /R | after=closure",
			"immediate corrected pre-commit allows | " + contractB5CapValidate + " | review validate --lineage wave-one-full-scope-source --gate pre-commit --cwd /R | after=closure",
			"fixture: reviewed companion bytes drift | - | - | fixture=driftFullScopeCandidate",
			"follow scope denial into recovered successor | " + contractB5CapRecover + " | - | composite=recoverFullScopeCandidate",
			"complete successor lenses | " + contractB5CapResult + " | - | composite=closure",
			"finish successor review | " + contractB5CapResults + " | review finalize --lineage wave-one-full-scope-successor --captured-results=true --cwd /R |",
			"capture successor verification | " + contractB5CapEvidence + " | - | composite=closure",
			"approve recovered successor | " + contractB5CapEvidd + " | review finalize --lineage wave-one-full-scope-successor --captured-evidence=true --cwd /R |",
			"successor preserves full tree and paths | " + contractB5CapStatus + " | review status --contract lsh.review-integration/v2 --lineage wave-one-full-scope-successor --cwd /R | after=closure",
			"immediate successor pre-commit allows | " + contractB5CapValidate + " | review validate --lineage wave-one-full-scope-successor --gate pre-commit --cwd /R | after=closure",
			"fixture: add path outside recovered scope | - | - | fixture=addFullScopePathDrift",
			"path drift still fails closed | " + contractB5CapValidate + " | review validate --lineage wave-one-full-scope-successor --gate pre-commit --cwd /R | after=requireFullScopeDrift",
		}},
	{"j50-candidate-decline-denies-generically-then-disabled", "opted-in",
		"Candidate decline creates no review authority; a later gate denies generically, or reaches ordinary unmanaged delivery once reviews are disabled",
		"issue #2045 (Wave 5 Slice 6 downgrade)",
		[]string{
			"fixture: repository | - | - | fixture=baseRepo",
			"fixture: high-risk candidate declared in the index | - | - | fixture=prepareDeclinedCandidate",
			"derive v2 START and execute emitted relay and decline | " + contractB5CapStatus + " | - | composite=declineCandidateFromStatus",
			"fixture: exact declared candidate remains unchanged | - | - | fixture=proveDeclinedCandidateStaged",
			"reviews still on: the declined candidate denies exactly like any never-reviewed candidate | " + contractB5CapValidate + " | review validate --gate pre-commit --cwd /R | after=requireCandidateDeclineGateDeniesGenerically",
			"disable reviews for the clone | review mode [--cwd --json] | review mode disable --scope clone --json --cwd /R |",
			"reviews off: the identical declined candidate reaches ordinary unmanaged delivery | " + contractB5CapValidate + " | review validate --gate pre-commit --cwd /R | after=requireDisabledUnmanagedGate",
		}},
	{"j65-selectorless-committed-correction-continuation", "opted-in",
		"Committed-only correction: selector-less status and finalize rebuild the frozen base boundary",
		"issue #1925",
		[]string{
			"fixture: repository | - | - | fixture=baseRepo",
			"fixture: committed four-line base-diff candidate | - | - | fixture=commitSelectorlessCorrectionCandidate",
			"start committed-only review | " + contractB5CapStatus + " | - | composite=startCommittedCorrection",
			"capture one blocking finding and finish the lens set | " + contractB5CapResult + " | - | composite=closure",
			"enter correction-required | " + contractB5CapResults + " | review finalize --lineage wave-one-committed-correction --captured-results=true --cwd /R |",
			"forecast the bounded correction | " + contractB5CapCorrect + " | review finalize --lineage wave-one-committed-correction --correction-lines 2 --cwd /R |",
			"fixture: commit the two-line in-budget correction | - | - | fixture=commitSelectorlessCorrectedCandidate",
			"selector-less status requests and captures repository evidence | " + contractB5CapEvidence + " | - | composite=closure",
			"selector-less status submits targeted validation and mints receipt | " + contractB5CapValid + " | - | composite=closure",
		}},
	{"j59-current-status-and-start-ignore-sibling-worktree-transaction", "opted-in",
		"#3587: selectorless current STATUS and START ignore an unrelated sibling worktree transaction",
		"#3587: compact atomic review is bound to the selected worktree and candidate, never ambient sibling authority",
		[]string{
			"fixture: repository | - | - | fixture=baseRepo",
			"fixture: sibling worktree stages the same candidate independently | - | - | fixture=stageAtomicSiblingWorktrees",
			"selectorless STATUS and current-worktree START ignore the sibling worktree transaction | review status [--cwd --contract --lineage --next-transition] | - | composite=proveCurrentStatusAndStartIgnoreSiblingWorktree",
		}},
}

func TestContractB5JourneyDeclarations(t *testing.T) {
	journeys := append(waveOneJourneys(), waveThreeJourneys()...)
	if len(waveOneJourneys()) != 6 || len(waveThreeJourneys()) != 1 {
		t.Fatalf("wave one has %d journeys, wave three %d; want 6 and 1", len(waveOneJourneys()), len(waveThreeJourneys()))
	}
	if len(journeys) != len(contractB5Declarations) {
		t.Fatalf("%d journeys, want %d", len(journeys), len(contractB5Declarations))
	}
	for index, journey := range journeys {
		want := contractB5Declarations[index]
		if journey.ID != want.ID || string(journey.Review) != want.Review || journey.Title != want.Title || journey.Source != want.Source {
			t.Errorf("journey %d = %q %q %q %q, want %q %q %q %q", index, journey.ID, journey.Review, journey.Title, journey.Source, want.ID, want.Review, want.Title, want.Source)
		}
		if got := contractB5DescribeSteps(journey); !reflect.DeepEqual(got, want.Steps) {
			t.Errorf("%s steps:\n got %q\nwant %q", journey.ID, got, want.Steps)
		}
	}
	// Each constructor builds a fresh slice.
	first, second := waveOneJourneys(), waveOneJourneys()
	first[0].ID = "mutated"
	if second[0].ID == "mutated" || waveOneJourneys()[0].ID == "mutated" {
		t.Fatal("waveOneJourneys shares its slice between calls")
	}
	if err := validateCorpus(journeys); err != nil {
		t.Fatalf("validateCorpus: %v", err)
	}
}

// TestContractB5InlineSteps pins which helper and which arguments each inline
// closure of the wave-one journeys uses, by driving it into a known first
// failure against the stand-in.
func TestContractB5InlineSteps(t *testing.T) {
	stop := contractB5OK(`{"next_transition":{"kind":"stop"}}`)
	empty := contractB5OK(`{}`)
	status := func(selectors ...string) []string {
		return append([]string{"review", "status", "--cwd", "/REPO", "--contract", reviewContractV2, "--next-transition"}, selectors...)
	}
	correction := func(lineage string) []string {
		argv := []string{"review", "status", "--contract", reviewContractV2, "--next-transition"}
		if lineage != "" {
			argv = append(argv, "--lineage", lineage)
		}
		return append(argv, "--cwd", "/REPO")
	}
	staged := []string{"--lineage", stagedRecoveryLineage, "--base-ref", "B"}
	successor := []string{"--lineage", stagedSuccessorLineage, "--base-ref", "B", "--projection", "staged", "--workspace-overlay"}
	cases := []struct {
		journey, step string
		occurrence    int
		reply         contractB5Reply
		first         []string
		err           string // prefix
	}{
		{"j46-correction-required-staged-recovery", "start workspace-projected base-diff review", 1, stop, status(staged...),
			`expected an execute review.start transition for the staged recovery base-diff candidate, got "stop"`},
		{"j46-correction-required-staged-recovery", "capture blocker on predecessor", 1, stop, status(staged...), "expected one reviewer-result transition, got "},
		{"j46-correction-required-staged-recovery", "fresh successor reviewer pass", 1, stop, status(successor...), "<nil>"},
		{"j46-correction-required-staged-recovery", "capture successor verification", 1, stop, status(successor...), "<nil>"},
		{"j48-recovered-workspace-preserves-full-candidate-scope", "capture correction-local repository evidence", 1, empty, correction(fullScopeLineage), "correction is not waiting on repository verification: "},
		{"j48-recovered-workspace-preserves-full-candidate-scope", "approve corrected full candidate", 1, empty, correction(fullScopeLineage), "provider validation request changed after evidence capture: "},
		{"j48-recovered-workspace-preserves-full-candidate-scope", "complete successor lenses", 1, stop, status("--lineage", fullScopeSuccessor), "<nil>"},
		{"j48-recovered-workspace-preserves-full-candidate-scope", "capture successor verification", 1, stop, status("--lineage", fullScopeSuccessor), "<nil>"},
		{"j65-selectorless-committed-correction-continuation", "capture one blocking finding and finish the lens set", 1, stop, status("--lineage", committedCorrectionLineage, "--base-ref", "B"), "expected one reviewer-result transition, got "},
		{"j65-selectorless-committed-correction-continuation", "selector-less status requests and captures repository evidence", 1, empty, correction(""), "correction is not waiting on repository verification: "},
		{"j65-selectorless-committed-correction-continuation", "selector-less status submits targeted validation and mints receipt", 1, empty, correction(""), "provider validation request changed after evidence capture: "},
	}
	for _, c := range cases {
		t.Run(c.journey+"/"+c.step, func(t *testing.T) {
			h := contractB5NewHarness(t, c.reply)
			h.run.sandbox.Scratch["staged-recovery-base"] = "B"
			step := contractB5Step(t, contractB5Journey(t, waveOneJourneys(), c.journey), c.step, c.occurrence)
			err := step.Composite(h.run)
			contractB5WantErrPrefix(t, err, c.err)
			want := []string{}
			for _, word := range c.first {
				want = append(want, strings.ReplaceAll(word, "/REPO", h.repo()))
			}
			if calls := h.calls(); len(calls) != 1 || !reflect.DeepEqual(calls[0], want) {
				t.Fatalf("invocations = %q, want only %q", calls, want)
			}
		})
	}

	// The two collect-loop closures differ in the verb they run next.
	for _, c := range []struct{ step, verb string }{
		{"fresh successor reviewer pass", "capture-result"},
		{"capture successor verification", "capture-evidence"},
	} {
		h := contractB5NewHarness(t, contractB5OK(contractB5CollectStatus(t, stagedSuccessorLineage, "reviewing", "reviewer_results_required",
			contractB5ReviewerInput(stagedSuccessorLineage, "review-risk", "0"))), contractB5Reply{stderr: "refused\n", code: 1})
		h.run.sandbox.Scratch["staged-recovery-base"] = "B"
		step := contractB5Step(t, contractB5Journey(t, waveOneJourneys(), "j46-correction-required-staged-recovery"), c.step, 1)
		_ = step.Composite(h.run)
		if calls := h.calls(); len(calls) != 2 || calls[1][1] != c.verb {
			t.Fatalf("%s invocations = %q, want a second %s", c.step, calls, c.verb)
		}
	}

	// After closures: review-state factories and gate-for-lineage checks.
	operation := func(lineage, state string) Observation {
		return Observation{Stdout: `{"lineage_id":"` + lineage + `","state":"` + state + `"}`}
	}
	gate := func(lineage string) Observation {
		return Observation{Stdout: `{"result":"allow","allowed":true,"context":{"lineage_id":"` + lineage + `","base_relationship_valid":false}}`}
	}
	afters := []struct {
		journey, step string
		occurrence    int
		pass          Observation
	}{
		{"j44-corrected-current-changes-delivery", "finalize reviewer results into correction-required", 1, operation(correctedDeliveryLineage, "correction_required")},
		{"j44-corrected-current-changes-delivery", "gate pre-commit on the corrected receipt", 1, gate(correctedDeliveryLineage)},
		{"j45-completed-final-verification-retry", "finalize reviewer results into final verification", 1, operation(retrySourceLineage, "validating")},
		{"j45-completed-final-verification-retry", "complete failed final verification", 1, operation(retrySourceLineage, "escalated")},
		{"j45-completed-final-verification-retry", "complete the retry successor", 1, operation(retrySuccessorLineage, "approved")},
		{"j45-completed-final-verification-retry", "selector-free post-apply remains owned by the completed retry successor", 1, gate(retrySuccessorLineage)},
		{"j48-recovered-workspace-preserves-full-candidate-scope", "immediate corrected pre-commit allows", 1, gate(fullScopeLineage)},
		{"j48-recovered-workspace-preserves-full-candidate-scope", "immediate successor pre-commit allows", 1, gate(fullScopeSuccessor)},
	}
	for _, c := range afters {
		step := contractB5Step(t, contractB5Journey(t, waveOneJourneys(), c.journey), c.step, c.occurrence)
		if err := step.After(&Sandbox{Scratch: map[string]string{}}, c.pass); err != nil {
			t.Errorf("%s / %s rejected its expected result: %v", c.journey, c.step, err)
		}
		if err := step.After(&Sandbox{Scratch: map[string]string{}}, operation("other", "other")); err == nil {
			t.Errorf("%s / %s accepted another lineage", c.journey, c.step)
		}
	}

	// proveFullScopeStatus factories: lineage and the Scratch tree key.
	fullScope := func(lineage, tree string) Observation {
		return Observation{Stdout: `{"authority":{"lineage_id":"` + lineage + `","state":"approved"},"receipt":{"status":"present"},` +
			`"projection":{"current_candidate_tree":"` + tree + `","paths_digest":"pd","paths":["candidate.go","companion.txt"]}}`}
	}
	scratch := map[string]string{"full-scope-tree": "T1", "recovered-tree": "T2"}
	for _, c := range []struct {
		step, lineage, tree string
	}{
		{"corrected authority preserves full tree and paths", fullScopeLineage, "T1"},
		{"successor preserves full tree and paths", fullScopeSuccessor, "T2"},
	} {
		step := contractB5Step(t, contractB5Journey(t, waveOneJourneys(), "j48-recovered-workspace-preserves-full-candidate-scope"), c.step, 1)
		if err := step.After(&Sandbox{Scratch: scratch}, fullScope(c.lineage, c.tree)); err != nil {
			t.Errorf("%s: %v", c.step, err)
		}
		other := "T1"
		if c.tree == "T1" {
			other = "T2"
		}
		if err := step.After(&Sandbox{Scratch: scratch}, fullScope(c.lineage, other)); err == nil {
			t.Errorf("%s accepted the other tree key", c.step)
		}
	}
}

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

func contractB5Shape(t reflect.Type, top bool) string {
	switch t.Kind() {
	case reflect.Pointer:
		return "*" + contractB5Shape(t.Elem(), false)
	case reflect.Slice:
		return "[]" + contractB5Shape(t.Elem(), false)
	case reflect.Struct:
		if t.Name() != "" && !top {
			return t.Name()
		}
		parts := []string{}
		for i := 0; i < t.NumField(); i++ {
			field := t.Field(i)
			parts = append(parts, field.Name+" "+contractB5Shape(field.Type, false)+" "+string(field.Tag))
		}
		return "{" + strings.Join(parts, "; ") + "}"
	}
	return t.Kind().String()
}

// TestContractB5ResultTypes pins every result type's field names, order, types
// and JSON tags (field names are used by other units; order shows in %+v).
func TestContractB5ResultTypes(t *testing.T) {
	want := map[string]string{
		"waveOperationResult":           `{Operation string json:"operation"; LineageID string json:"lineage_id"; State string json:"state"; StoreRevision string json:"store_revision"; PredecessorLineageID string json:"predecessor_lineage_id"; TargetIdentity string json:"target_identity"}`,
		"waveTransitionArgument":        `{Name string json:"name"; Value string json:"value"; Token string json:"token"}`,
		"waveCorrectionStatus":          `{Schema string json:"schema"; TargetIdentity string json:"target_identity"; Authority *{LineageID string json:"lineage_id"; State string json:"state"; Revision string json:"revision"} json:"authority"; Receipt {Status string json:"status"; Identity string json:"identity"} json:"receipt"; Action string json:"action"; ActionDisposition string json:"action_disposition"; Projection {Kind string json:"kind"; InitialSnapshotIdentity string json:"initial_snapshot_identity"; CurrentSnapshotIdentity string json:"current_snapshot_identity"; CurrentCandidateTree string json:"current_candidate_tree"; PathsDigest string json:"paths_digest"; Paths []string json:"paths"} json:"projection"; ValidationRequest *{RequestHash string json:"request_hash"; CorrectionTargetIdentity string json:"correction_target_identity"; CorrectionPathsDigest string json:"correction_paths_digest"} json:"validation_request"; NextTransition *{Kind string json:"kind"; ReasonCode string json:"reason_code"; Collect *{Inputs []{Name string json:"name"; CaptureOperation string json:"capture_operation"; Arguments []{Name string ; Value string } json:"arguments"; Submission *waveSubmissionDescriptor json:"submission"; ProviderTask *{Prompt string json:"prompt"; Role string json:"role"} json:"provider_task"} json:"inputs"} json:"collect"; Execute *{Operation string json:"operation"; Arguments []waveTransitionArgument json:"arguments"} json:"execute"} json:"next_transition"}`,
		"waveSubmissionDescriptor":      `{OperationToken string json:"operation_token"; ArgumentTokens []string json:"argument_tokens"; Value *waveSubmissionValue json:"value,omitempty"; Values []waveSubmissionValue json:"values,omitempty"}`,
		"waveSubmissionValue":           `{Slot string json:"slot"; Domain string json:"domain"; Schema string json:"schema,omitempty"; AllowedValues []string json:"allowed_values,omitempty"; SubstitutionLocation int json:"substitution_location"}`,
		"waveRetryStatus":               `{Authority *{LineageID string json:"lineage_id"; State string json:"state"; Revision string json:"revision"} json:"authority"; Action string json:"action"; ActionDisposition string json:"action_disposition"; FinalVerificationRetry *{IncidentSchema string json:"incident_schema"; IncidentClass string json:"incident_class"; ValidatingRevision string json:"validating_revision"; TargetIdentity string json:"target_identity"; FailedEvidenceHash string json:"failed_evidence_hash"; FinalizeRequestDigest string json:"finalize_request_digest"} json:"final_verification_retry"; NextTransition *{Kind string json:"kind"; ReasonCode string json:"reason_code"; Collect *{Inputs []{Name string json:"name"; CaptureOperation string json:"capture_operation"} json:"inputs"} json:"collect"} json:"next_transition"}`,
		"waveFinalVerificationIncident": `{Schema string json:"schema"; Class string json:"class"; LineageID string json:"lineage_id"; TerminalRevision string json:"terminal_revision"; ValidatingRevision string json:"validating_revision"; TargetIdentity string json:"target_identity"; FailedEvidenceHash string json:"failed_evidence_hash"; FinalizeRequestDigest string json:"finalize_request_digest"}`,
		"waveGateResult":                `{Result string json:"result"; Allowed bool json:"allowed"; Action string json:"action"; Reason string json:"reason"; Delivery string json:"delivery"; Context {LineageID string json:"lineage_id"; Generation int json:"generation"; StoreRevision string json:"store_revision"; GenesisRevision string json:"genesis_revision"; ChainIdentity string json:"chain_identity"; BundleDigest string json:"bundle_digest"; BaseTree string json:"base_tree"; CandidateTree string json:"candidate_tree"; PathsDigest string json:"paths_digest"; FixDeltaHash string json:"fix_delta_hash"; PolicyHash string json:"policy_hash"; LedgerHash string json:"ledger_hash"; EvidenceHash string json:"evidence_hash"; ReceiptBaseTree string json:"receipt_base_tree"; BaseRelationshipValid bool json:"base_relationship_valid"; Denial *{Stage string json:"stage"; Code string json:"code"} json:"denial"} json:"context"}`,
		"waveInventory":                 `{Complete bool json:"complete"; Authoritative bool json:"authoritative"; Entries []{LineageID string json:"lineage_id"; Status string json:"status"; State string json:"state"} json:"entries"}`,
		"waveConsentResult":             `{Action string json:"action"; TargetIdentity string json:"target_identity"; Choices []{Answer string json:"answer"; Invocation string json:"invocation"} json:"choices"}`,
		"waveDeclinedStart":             `{Action string json:"action"; Consent string json:"consent"; LineageID string json:"lineage_id"; TargetIdentity string json:"target_identity"}`,
		"atomicReviewStartResult":       `{Action string json:"action"; LineageID string json:"lineage_id"; State string json:"state"; SelectedLenses []string json:"selected_lenses"}`,
	}
	for _, value := range []any{waveOperationResult{}, waveTransitionArgument{}, waveCorrectionStatus{}, waveSubmissionDescriptor{},
		waveSubmissionValue{}, waveRetryStatus{}, waveFinalVerificationIncident{}, waveGateResult{}, waveInventory{},
		waveConsentResult{}, waveDeclinedStart{}, atomicReviewStartResult{}} {
		typ := reflect.TypeOf(value)
		if got := contractB5Shape(typ, true); got != want[typ.Name()] {
			t.Errorf("%s:\n got %s\nwant %s", typ.Name(), got, want[typ.Name()])
		}
	}
	// The untagged collect-input arguments of waveCorrectionStatus match
	// "name" and "value" case-insensitively.
	var status waveCorrectionStatus
	if err := json.Unmarshal([]byte(`{"next_transition":{"collect":{"inputs":[{"arguments":[{"name":"lineage","value":"L"}]}]}}}`), &status); err != nil {
		t.Fatal(err)
	}
	if argument := status.NextTransition.Collect.Inputs[0].Arguments[0]; argument.Name != "lineage" || argument.Value != "L" {
		t.Fatalf("untagged argument = %+v", argument)
	}
	// omitempty on the submission descriptor and value.
	descriptor := waveSubmissionDescriptor{OperationToken: "finalize", Value: &waveSubmissionValue{Slot: "s"}}
	if got := contractB5JSON(t, descriptor); got != `{"operation_token":"finalize","argument_tokens":null,"value":{"slot":"s","domain":"","substitution_location":0}}` {
		t.Fatalf("descriptor JSON = %s", got)
	}
}

// ---------------------------------------------------------------------------
// Decoders and invocation parsing
// ---------------------------------------------------------------------------

func TestContractB5DecodeWaveObservation(t *testing.T) {
	var target struct {
		A string `json:"a"`
	}
	contractB5WantErr(t, decodeWaveObservation(Observation{ExitCode: 3, Stdout: `{"a":"x"}`, Stderr: "\nfirst\nsecond"}, &target, "thing"), "thing exited 3: first")
	if target.A != "" {
		t.Fatal("decoded despite a nonzero exit")
	}
	contractB5WantErr(t, decodeWaveObservation(Observation{Stdout: "not json", Stderr: "why"}, &target, "thing"),
		"parse thing: invalid character 'o' in literal null (expecting 'u') (stderr: why)")
	if err := decodeWaveObservation(Observation{Stdout: "  {\"a\":\"x\"}\n"}, &target, "thing"); err != nil || target.A != "x" {
		t.Fatalf("decode = %v, %+v", err, target)
	}
}

func TestContractB5DecodeWaveOperation(t *testing.T) {
	result, err := decodeWaveOperation(Observation{Stdout: `{"operation":"o","lineage_id":"l","state":"s","store_revision":"r","predecessor_lineage_id":"p","target_identity":"t"}`}, "op")
	if err != nil || result != (waveOperationResult{Operation: "o", LineageID: "l", State: "s", StoreRevision: "r", PredecessorLineageID: "p", TargetIdentity: "t"}) {
		t.Fatalf("top-level result = %+v, %v", result, err)
	}
	// An object under "result" is unwrapped; anything else is not.
	result, err = decodeWaveOperation(Observation{Stdout: `{"state":"outer","result":{"lineage_id":"inner","state":"approved"}}`}, "op")
	if err != nil || result.LineageID != "inner" || result.State != "approved" {
		t.Fatalf("enveloped result = %+v, %v", result, err)
	}
	result, err = decodeWaveOperation(Observation{Stdout: `{"state":"outer","result":"allow"}`}, "op")
	if err != nil || result.State != "outer" {
		t.Fatalf("string result = %+v, %v", result, err)
	}
	_, err = decodeWaveOperation(Observation{ExitCode: 2, Stderr: "denied\n"}, "op")
	contractB5WantErr(t, err, "op exited 2: denied")
	_, err = decodeWaveOperation(Observation{Stdout: "[1]", Stderr: "ignored"}, "op")
	contractB5WantErrPrefix(t, err, "parse op: json: cannot unmarshal array into Go value of type struct")
	result, err = decodeWaveOperation(Observation{Stdout: `{"lineage_id":"l","state":5}`}, "op")
	contractB5WantErr(t, err, "parse op result: json: cannot unmarshal number into Go struct field waveOperationResult.state of type string")
	if result.LineageID != "l" {
		t.Fatalf("partial result = %+v", result)
	}
}

func TestContractB5WaveReviewInvocationArgs(t *testing.T) {
	got, err := waveReviewInvocationArgs("lsh review start --contract=lsh.review-integration/v2 --consent=relay")
	if err != nil || !reflect.DeepEqual(got, contractB5Argv("review", "start", "--contract=lsh.review-integration/v2", "--consent=relay")) {
		t.Fatalf("args = %q, %v", got, err)
	}
	// Single-quoted values keep their spaces and newlines.
	got, err = waveReviewInvocationArgs("lsh review recover --recovery-authorization 'line one\nline two'")
	if err != nil || !reflect.DeepEqual(got, contractB5Argv("review", "recover", "--recovery-authorization", "line one\nline two")) {
		t.Fatalf("quoted args = %q, %v", got, err)
	}
	for invocation, want := range map[string]string{
		"":                   "invalid emitted review invocation: carried no command to run",
		"other review start": `invalid emitted review invocation: printed a command that starts with "other", not "lsh"`,
		"lsh status":         `invalid emitted review invocation "lsh status"`,
		"lsh review":         `invalid emitted review invocation "lsh review"`,
		"lsh mode review":    `invalid emitted review invocation "lsh mode review"`,
	} {
		_, err := waveReviewInvocationArgs(invocation)
		contractB5WantErr(t, err, want)
	}
}

// ---------------------------------------------------------------------------
// After checks
// ---------------------------------------------------------------------------

func TestContractB5GateChecks(t *testing.T) {
	generic := `{"result":"invalidated","allowed":false,"context":{"denial":{"stage":"receipt-discovery","code":"receipt_missing"}}}`
	if err := requireCandidateDeclineGateDeniesGenerically(nil, Observation{ExitCode: 1, Stdout: generic}); err != nil {
		t.Fatal(err)
	}
	contractB5WantErrPrefix(t, requireCandidateDeclineGateDeniesGenerically(nil, Observation{ExitCode: 0, Stdout: generic}),
		"candidate-declined gate = exit=0 gate={Result:invalidated ")
	contractB5WantErrPrefix(t, requireCandidateDeclineGateDeniesGenerically(nil, Observation{ExitCode: 1, Stdout: `{"result":"invalidated","delivery":"candidate_declined/unmanaged"}`}),
		"candidate-declined gate = exit=1 gate={Result:invalidated Allowed:false Action: Reason: Delivery:candidate_declined/unmanaged ")
	contractB5WantErr(t, requireCandidateDeclineGateDeniesGenerically(nil, Observation{ExitCode: 1, Stdout: `{"result":"invalidated"}`}),
		"candidate-declined gate denial = <nil>, want the generic receipt-discovery/receipt_missing denial any never-reviewed candidate reaches")
	contractB5WantErr(t, requireCandidateDeclineGateDeniesGenerically(nil, Observation{ExitCode: 1, Stdout: `{"result":"invalidated","context":{"denial":{"stage":"receipt-discovery","code":"other"}}}`}),
		"candidate-declined gate denial = &{Stage:receipt-discovery Code:other}, want the generic receipt-discovery/receipt_missing denial any never-reviewed candidate reaches")
	contractB5WantErr(t, requireCandidateDeclineGateDeniesGenerically(nil, Observation{ExitCode: 1, Stdout: "x", Stderr: "e"}),
		"parse candidate-declined gate denial: invalid character 'x' looking for beginning of value (stderr: e)")

	if err := requireDisabledUnmanagedGate(nil, Observation{Stdout: `{"result":"invalidated","delivery":"disabled/unmanaged"}`}); err != nil {
		t.Fatal(err)
	}
	contractB5WantErr(t, requireDisabledUnmanagedGate(nil, Observation{ExitCode: 1, Stdout: `{"delivery":"disabled/unmanaged"}`, Stderr: "e"}), "disabled-unmanaged gate exited 1: e")
	contractB5WantErr(t, requireDisabledUnmanagedGate(nil, Observation{Stdout: `{"result":"allow","delivery":"disabled/unmanaged"}`}),
		"disabled-unmanaged gate = {Result:allow Allowed:false Action: Reason: Delivery:disabled/unmanaged Context:{LineageID: Generation:0 StoreRevision: GenesisRevision: ChainIdentity: BundleDigest: BaseTree: CandidateTree: PathsDigest: FixDeltaHash: PolicyHash: LedgerHash: EvidenceHash: ReceiptBaseTree: BaseRelationshipValid:false Denial:<nil>}}, want Delivery disabled/unmanaged, never an allow")

	allow := func(lineage string, base bool) Observation {
		return Observation{Stdout: fmt.Sprintf(`{"result":"allow","allowed":true,"context":{"lineage_id":%q,"base_relationship_valid":%t}}`, lineage, base)}
	}
	if err := requireGateForLineage(allow("L", false), "L", false); err != nil {
		t.Fatal(err)
	}
	if err := requireGateForLineage(allow("L", true), "L", true); err != nil {
		t.Fatal(err)
	}
	contractB5WantErr(t, requireGateForLineage(allow("L", false), "L", true),
		`gate did not allow lineage "L" with the required binding: {Result:allow Allowed:true Action: Reason: Delivery: Context:{LineageID:L Generation:0 StoreRevision: GenesisRevision: ChainIdentity: BundleDigest: BaseTree: CandidateTree: PathsDigest: FixDeltaHash: PolicyHash: LedgerHash: EvidenceHash: ReceiptBaseTree: BaseRelationshipValid:false Denial:<nil>}}`)
	contractB5WantErr(t, requireGateForLineage(Observation{ExitCode: 1, Stderr: "no"}, "L", false), "review gate exited 1: no")
	contractB5WantErrPrefix(t, requireGateForLineage(Observation{Stdout: `{"result":"allow","allowed":false,"context":{"lineage_id":"L"}}`}, "L", false), `gate did not allow lineage "L"`)
	if err := requireStagedSuccessorGate(nil, allow(stagedSuccessorLineage, false)); err != nil {
		t.Fatal(err)
	}
	contractB5WantErrPrefix(t, requireStagedSuccessorGate(nil, allow(stagedRecoveryLineage, true)), `gate did not allow lineage "wave-one-staged-recovery-successor"`)

	drift := `{"result":"scope-changed","context":{"denial":{"stage":"receipt-binding","code":"candidate-or-paths-mismatch"}}}`
	if err := requireFullScopeDrift(nil, Observation{ExitCode: 1, Stdout: drift}); err != nil {
		t.Fatal(err)
	}
	if err := requireFullScopeDrift(nil, Observation{ExitCode: 0, Stdout: drift}); err != nil {
		t.Fatalf("the exit code is not checked: %v", err)
	}
	contractB5WantErr(t, requireFullScopeDrift(nil, Observation{Stdout: "", Stderr: "e"}), "parse full-scope path drift: unexpected end of JSON input")
	contractB5WantErr(t, requireFullScopeDrift(nil, Observation{Stdout: `{"result":"scope-changed"}`}),
		"path drift did not fail closed: {Result:scope-changed Allowed:false Action: Reason: Delivery: Context:{LineageID: Generation:0 StoreRevision: GenesisRevision: ChainIdentity: BundleDigest: BaseTree: CandidateTree: PathsDigest: FixDeltaHash: PolicyHash: LedgerHash: EvidenceHash: ReceiptBaseTree: BaseRelationshipValid:false Denial:<nil>}}")
}

func TestContractB5OperationAndInventoryChecks(t *testing.T) {
	check := requireReviewState("approved", "L")
	if err := check(nil, Observation{Stdout: `{"result":{"lineage_id":"L","state":"approved"}}`}); err != nil {
		t.Fatal(err)
	}
	contractB5WantErr(t, check(nil, Observation{Stdout: `{"operation":"op","lineage_id":"L","state":"reviewing"}`}),
		`review operation = {Operation:op LineageID:L State:reviewing StoreRevision: PredecessorLineageID: TargetIdentity:}, want lineage "L" state "approved"`)
	contractB5WantErr(t, check(nil, Observation{ExitCode: 2, Stderr: "e"}), "review operation exited 2: e")

	good := `{"complete":true,"authoritative":true,"entries":[` +
		`{"lineage_id":"wave-one-final-verification-successor","status":"recovered","state":"approved"},` +
		`{"lineage_id":"wave-one-final-verification-source","status":"superseded","state":"escalated"}]}`
	if err := proveCompletedRetryInventory(nil, Observation{Stdout: good}); err != nil {
		t.Fatal(err)
	}
	contractB5WantErr(t, proveCompletedRetryInventory(nil, Observation{Stdout: `{"complete":true,"authoritative":true,"entries":[{"lineage_id":"a","status":"b","state":"c"}]}`}),
		"completed retry inventory is not authoritative: {Complete:true Authoritative:true Entries:[{LineageID:a Status:b State:c}]}")
	contractB5WantErr(t, proveCompletedRetryInventory(nil, Observation{Stdout: strings.Replace(good, `"recovered"`, `"approved"`, 1)}),
		"completed retry inventory statuses = map[wave-one-final-verification-source:superseded wave-one-final-verification-successor:approved], states = map[wave-one-final-verification-source:escalated wave-one-final-verification-successor:approved]")
	contractB5WantErr(t, proveCompletedRetryInventory(nil, Observation{ExitCode: 1, Stderr: "e"}), "completed retry inventory exited 1: e")

	receipt := `{"authority":{"lineage_id":"wave-one-corrected-delivery","state":"approved"},"receipt":{"status":"present","identity":"rid"},` +
		`"projection":{"kind":"current-changes","initial_snapshot_identity":"s1","current_snapshot_identity":"s2","current_candidate_tree":"tree-c"}}`
	sandbox := &Sandbox{Scratch: map[string]string{}}
	if err := proveCorrectedReceipt(sandbox, Observation{Stdout: receipt}); err != nil || sandbox.Scratch["corrected-tree"] != "tree-c" {
		t.Fatalf("proveCorrectedReceipt = %v, scratch %q", err, sandbox.Scratch)
	}
	for _, broken := range []string{
		strings.Replace(receipt, `"s2"`, `"s1"`, 1),
		strings.Replace(receipt, `"current-changes"`, `"staged"`, 1),
		strings.Replace(receipt, `"rid"`, `""`, 1),
		strings.Replace(receipt, `"present"`, `"absent"`, 1),
		strings.Replace(receipt, `"tree-c"`, `""`, 1),
	} {
		sandbox := &Sandbox{Scratch: map[string]string{}}
		contractB5WantErrPrefix(t, proveCorrectedReceipt(sandbox, Observation{Stdout: broken}), "corrected receipt was not proven: ")
		if len(sandbox.Scratch) != 0 {
			t.Fatal("a refused receipt proof wrote Scratch")
		}
	}
	contractB5WantErr(t, proveCorrectedReceipt(sandbox, Observation{ExitCode: 4, Stderr: "e"}), "corrected receipt status exited 4: e")

	fullScope := `{"authority":{"lineage_id":"L","state":"approved"},"receipt":{"status":"present"},` +
		`"projection":{"current_candidate_tree":"T","paths_digest":"pd","paths":["candidate.go","companion.txt"]}}`
	prove := proveFullScopeStatus("L", "tree-key")
	scope := &Sandbox{Scratch: map[string]string{"tree-key": "T", "correction-paths": "narrow"}}
	if err := prove(scope, Observation{Stdout: fullScope}); err != nil {
		t.Fatal(err)
	}
	for _, broken := range []string{
		strings.Replace(fullScope, `"pd"`, `"narrow"`, 1),
		strings.Replace(fullScope, `"pd"`, `""`, 1),
		strings.Replace(fullScope, `,"companion.txt"`, ``, 1),
		strings.Replace(fullScope, `"T"`, `"U"`, 1),
	} {
		contractB5WantErrPrefix(t, prove(scope, Observation{Stdout: broken}), "full-scope authority was narrowed: ")
	}
	contractB5WantErr(t, prove(scope, Observation{ExitCode: 1, Stderr: "e"}), "full-scope status exited 1: e")
}

func TestContractB5ProveCorrectedPrePush(t *testing.T) {
	gate := Observation{Stdout: `{"result":"allow","allowed":true,"context":{"lineage_id":"wave-one-corrected-delivery","base_relationship_valid":true}}`}
	inventory := `{"complete":true,"authoritative":true,"entries":[{"lineage_id":"wave-one-corrected-delivery","status":"approved","state":"approved"}]}`
	h := contractB5NewHarness(t, contractB5OK(inventory))
	if err := proveCorrectedPrePush(h.run.sandbox, gate); err != nil {
		t.Fatal(err)
	}
	// The inventory read is an uncounted read-back in Repo.
	contractB5EqualCalls(t, h)
	if h.starts(t) != 1 || !reflect.DeepEqual(h.argvOf(t, 1), contractB5Argv("review", "status", "--cwd", h.repo())) || h.cwdOf(t, 1) != h.repo() {
		t.Fatalf("read-back = %d starts, argv %q in %s", h.starts(t), h.argvOf(t, 1), h.cwdOf(t, 1))
	}

	h = contractB5NewHarness(t)
	contractB5WantErrPrefix(t, proveCorrectedPrePush(h.run.sandbox, Observation{Stdout: strings.Replace(gate.Stdout, "true}", "false}", 1)}),
		`gate did not allow lineage "wave-one-corrected-delivery" with the required binding: `)
	if h.starts(t) != 0 {
		t.Fatal("a refused gate still read the inventory")
	}

	h = contractB5NewHarness(t, contractB5OK(`{"complete":true,"authoritative":true,"entries":[]}`))
	contractB5WantErr(t, proveCorrectedPrePush(h.run.sandbox, gate), "pre-push required another review or recovery: {Complete:true Authoritative:true Entries:[]}")
	h = contractB5NewHarness(t, contractB5Reply{code: 1, stderr: "e"})
	contractB5WantErr(t, proveCorrectedPrePush(h.run.sandbox, gate), "post-delivery inventory exited 1: e")
}

// ---------------------------------------------------------------------------
// Fixtures against real git
// ---------------------------------------------------------------------------

func TestContractB5WaveCandidateFixtures(t *testing.T) {
	sandbox := contractB5Sandbox(t)
	contractB5Fixtures(t, sandbox, baseRepo, stageWaveCandidate)
	if got := contractB5Git(t, sandbox, sandbox.Repo, "status", "--porcelain"); got != "A  candidate.go" {
		t.Fatalf("status = %q", got)
	}
	if got := contractB5ReadFile(t, filepath.Join(sandbox.Repo, "candidate.go")); got != "package candidate\n\nfunc value() int { return 1 }\n" {
		t.Fatalf("candidate = %q", got)
	}
	// writeCorrectedCandidate changes only the unstaged copy.
	contractB5Fixtures(t, sandbox, writeCorrectedCandidate)
	if got := contractB5ReadFile(t, filepath.Join(sandbox.Repo, "candidate.go")); got != "package candidate\n\nfunc value() int { return 2 }\n" {
		t.Fatalf("corrected candidate = %q", got)
	}
	if got := contractB5Git(t, sandbox, sandbox.Repo, "status", "--porcelain"); got != "AM candidate.go" {
		t.Fatalf("status after correction = %q", got)
	}
	// A second staged path breaks stageWaveCandidate's proof.
	other := contractB5Sandbox(t)
	contractB5Fixtures(t, other, baseRepo)
	if err := other.write(filepath.Join(other.Repo, "extra.txt"), "x\n"); err != nil {
		t.Fatal(err)
	}
	contractB5Git(t, other, other.Repo, "add", "extra.txt")
	contractB5WantErr(t, stageWaveCandidate(other),
		`fixture did not stage only the exact candidate: paths "candidate.go\nextra.txt", content "package candidate\n\nfunc value() int { return 1 }"`)
	// writeCorrectedCandidate requires an unstaged change to candidate.go only.
	clean := contractB5Sandbox(t)
	contractB5Fixtures(t, clean, baseRepo)
	if err := clean.write(filepath.Join(clean.Repo, "README.md"), "changed\n"); err != nil {
		t.Fatal(err)
	}
	if err := clean.write(filepath.Join(clean.Repo, "candidate.go"), "x"); err != nil {
		t.Fatal(err)
	}
	contractB5Git(t, clean, clean.Repo, "add", "candidate.go")
	contractB5WantErr(t, writeCorrectedCandidate(clean), `correction fixture changed "README.md\ncandidate.go", want candidate.go`)
}

func TestContractB5FullScopeFixtures(t *testing.T) {
	sandbox := contractB5Sandbox(t)
	contractB5Fixtures(t, sandbox, baseRepo, stageFullScopeCandidate)
	if got := contractB5Git(t, sandbox, sandbox.Repo, "status", "--porcelain"); got != "A  candidate.go\nA  companion.txt" {
		t.Fatalf("status = %q", got)
	}
	if got := contractB5ReadFile(t, filepath.Join(sandbox.Repo, "companion.txt")); got != "reviewed companion\n" {
		t.Fatalf("companion = %q", got)
	}
	contractB5Fixtures(t, sandbox, writeCorrectedCandidate, stageFullCorrectedTree)
	if tree := contractB5Git(t, sandbox, sandbox.Repo, "write-tree"); sandbox.Scratch["full-scope-tree"] != tree {
		t.Fatalf("full-scope-tree = %q, want %q", sandbox.Scratch["full-scope-tree"], tree)
	}
	contractB5Fixtures(t, sandbox, driftFullScopeCandidate)
	if got := contractB5ReadFile(t, filepath.Join(sandbox.Repo, "companion.txt")); got != "reviewed companion after recovery\n" {
		t.Fatalf("drifted companion = %q", got)
	}
	if tree := contractB5Git(t, sandbox, sandbox.Repo, "write-tree"); sandbox.Scratch["recovered-tree"] != tree || tree == sandbox.Scratch["full-scope-tree"] {
		t.Fatalf("recovered-tree = %q, want %q", sandbox.Scratch["recovered-tree"], tree)
	}
	contractB5Fixtures(t, sandbox, addFullScopePathDrift)
	if got := contractB5Git(t, sandbox, sandbox.Repo, "status", "--porcelain"); got != "A  candidate.go\nA  companion.txt\nA  outside.txt" {
		t.Fatalf("status after drift = %q", got)
	}
	if got := contractB5ReadFile(t, filepath.Join(sandbox.Repo, "outside.txt")); got != "outside reviewed scope\n" {
		t.Fatalf("outside = %q", got)
	}
	// The full-scope proof prints the paths and a nil error.
	other := contractB5Sandbox(t)
	contractB5Fixtures(t, other, baseRepo)
	if err := other.write(filepath.Join(other.Repo, "zzz.txt"), "z\n"); err != nil {
		t.Fatal(err)
	}
	contractB5Git(t, other, other.Repo, "add", "zzz.txt")
	contractB5WantErr(t, stageFullScopeCandidate(other), `fixture did not stage only the exact candidate: paths "candidate.go\nzzz.txt", content "package candidate\n\nfunc value() int { return 1 }"`)
}

func TestContractB5StagedRecoveryFixtures(t *testing.T) {
	sandbox := contractB5Sandbox(t)
	contractB5Fixtures(t, sandbox, baseRepo)
	initial := contractB5Git(t, sandbox, sandbox.Repo, "rev-parse", "HEAD")
	contractB5Fixtures(t, sandbox, commitStagedRecoveryCandidate)
	if sandbox.Scratch["staged-recovery-base"] != initial {
		t.Fatalf("staged-recovery-base = %q, want %q", sandbox.Scratch["staged-recovery-base"], initial)
	}
	if got := contractB5Git(t, sandbox, sandbox.Repo, "log", "--format=%s"); got != "feat: add reviewed candidate\ninitial" {
		t.Fatalf("log = %q", got)
	}
	if got := contractB5Git(t, sandbox, sandbox.Repo, "show", "HEAD:candidate.go"); got != "package candidate\n\nfunc value() int {\n\treturn 1\n}" {
		t.Fatalf("committed candidate = %q", got)
	}
	if got := stagedPredecessorSelectors(sandbox); !reflect.DeepEqual(got, contractB5Argv("--lineage", stagedRecoveryLineage, "--base-ref", initial)) {
		t.Fatalf("predecessor selectors = %q", got)
	}
	if got := stagedRecoverySelectors(sandbox); !reflect.DeepEqual(got, contractB5Argv("--lineage", stagedSuccessorLineage, "--base-ref", initial, "--projection", "staged", "--workspace-overlay")) {
		t.Fatalf("recovery selectors = %q", got)
	}
	contractB5Fixtures(t, sandbox, stageExpandedCorrection)
	if got := contractB5Git(t, sandbox, sandbox.Repo, "status", "--porcelain"); got != " M README.md\nM  candidate.go\nA  migration.sql\n?? scratch.txt" {
		t.Fatalf("status = %q", got)
	}
	if tree := contractB5Git(t, sandbox, sandbox.Repo, "write-tree"); sandbox.Scratch["staged-recovery-tree"] != tree {
		t.Fatalf("staged-recovery-tree = %q, want %q", sandbox.Scratch["staged-recovery-tree"], tree)
	}
	for path, want := range map[string]string{
		"candidate.go":  "package candidate\n\nfunc value() int {\n\treturn 2\n}\n",
		"migration.sql": "CREATE TABLE recovered (id INTEGER);\n",
		"README.md":     "# unstaged noise\n",
		"scratch.txt":   "untracked noise\n",
	} {
		if got := contractB5ReadFile(t, filepath.Join(sandbox.Repo, path)); got != want {
			t.Errorf("%s = %q, want %q", path, got, want)
		}
	}
	contractB5Fixtures(t, sandbox, commitRecoveredStagedOverlay)
	if got := contractB5Git(t, sandbox, sandbox.Repo, "status", "--porcelain"); got != "" {
		t.Fatalf("status after overlay commit = %q", got)
	}
	if got := contractB5Git(t, sandbox, sandbox.Repo, "log", "--format=%s"); got != "fix: deliver staged recovery\nfeat: add reviewed candidate\ninitial" {
		t.Fatalf("log = %q", got)
	}
	if got := contractB5Git(t, sandbox, sandbox.Repo, "rev-parse", "HEAD^{tree}"); got != sandbox.Scratch["staged-recovery-tree"] {
		t.Fatalf("committed tree %q is not the staged tree %q", got, sandbox.Scratch["staged-recovery-tree"])
	}
}

func TestContractB5SelectorlessCorrectionFixtures(t *testing.T) {
	sandbox := contractB5Sandbox(t)
	contractB5Fixtures(t, sandbox, baseRepo)
	initial := contractB5Git(t, sandbox, sandbox.Repo, "rev-parse", "HEAD")
	contractB5Fixtures(t, sandbox, commitSelectorlessCorrectionCandidate)
	if sandbox.Scratch["staged-recovery-base"] != initial {
		t.Fatalf("staged-recovery-base = %q", sandbox.Scratch["staged-recovery-base"])
	}
	if got := contractB5Git(t, sandbox, sandbox.Repo, "show", "HEAD:candidate.go"); got != "package candidate\nfunc value() int {\n\treturn 1\n}" {
		t.Fatalf("candidate = %q", got)
	}
	contractB5Fixtures(t, sandbox, commitSelectorlessCorrectedCandidate)
	if got := contractB5Git(t, sandbox, sandbox.Repo, "show", "HEAD:candidate.go"); got != "package candidate\nfunc value() int {\n\treturn 2\n}" {
		t.Fatalf("corrected = %q", got)
	}
	if got := contractB5Git(t, sandbox, sandbox.Repo, "log", "--format=%s"); got != "fix: correct selectorless candidate\nfeat: add selectorless candidate\ninitial" {
		t.Fatalf("log = %q", got)
	}
	if got := contractB5Git(t, sandbox, sandbox.Repo, "status", "--porcelain"); got != "" {
		t.Fatalf("status = %q", got)
	}
}

// TestContractB5CorrectedDeliveryTopology runs j44's fixtures in order, with
// the receipt tree the proveCorrectedReceipt step would have recorded.
func TestContractB5CorrectedDeliveryTopology(t *testing.T) {
	sandbox := contractB5Sandbox(t)
	contractB5Fixtures(t, sandbox, linkedWorktreeWithRemote)
	if sandbox.Repo != filepath.Join(sandbox.Home, "demo-worktree") || sandbox.Remote != filepath.Join(sandbox.Home, "demo-remote.git") {
		t.Fatalf("Repo %q Remote %q", sandbox.Repo, sandbox.Remote)
	}
	head := contractB5Git(t, sandbox, sandbox.Repo, "rev-parse", "HEAD")
	if sandbox.Scratch["delivery-base"] != head || contractB5Git(t, sandbox, sandbox.Repo, "rev-parse", "--abbrev-ref", "@{upstream}") != "origin/feature" {
		t.Fatalf("delivery-base %q, HEAD %q", sandbox.Scratch["delivery-base"], head)
	}
	if sandbox.Scratch["main"] != filepath.Join(sandbox.Home, "demo") || sandbox.Scratch["worktree"] != sandbox.Repo {
		t.Fatalf("scratch = %q", sandbox.Scratch)
	}
	contractB5Fixtures(t, sandbox, stageWaveCandidate, writeCorrectedCandidate)

	sandbox.Scratch["corrected-tree"] = "not-the-tree"
	err := stageCorrectedTree(sandbox)
	tree := contractB5Git(t, sandbox, sandbox.Repo, "write-tree")
	contractB5WantErr(t, err, "staged corrected tree "+tree+" does not match receipt tree not-the-tree")
	sandbox.Scratch["corrected-tree"] = tree
	contractB5Fixtures(t, sandbox, stageCorrectedTree, commitExactCorrectedDelivery)
	if got := contractB5Git(t, sandbox, sandbox.Repo, "log", "--format=%s"); got != "fix: correct candidate\ninitial" {
		t.Fatalf("log = %q", got)
	}
	if got := contractB5Git(t, sandbox, sandbox.Repo, "show", "HEAD:candidate.go"); got != "package candidate\n\nfunc value() int { return 2 }" {
		t.Fatalf("delivered candidate = %q", got)
	}
	// A second commit breaks the one-commit delivery proof.
	if err := sandbox.write(filepath.Join(sandbox.Repo, "candidate.go"), "x\n"); err != nil {
		t.Fatal(err)
	}
	contractB5Git(t, sandbox, sandbox.Repo, "add", "candidate.go")
	err = commitExactCorrectedDelivery(sandbox)
	parent := contractB5Git(t, sandbox, sandbox.Repo, "rev-parse", "HEAD^")
	newTree := contractB5Git(t, sandbox, sandbox.Repo, "rev-parse", "HEAD^{tree}")
	contractB5WantErr(t, err, fmt.Sprintf(`delivery proof failed: upstream=%s parent=%s tree=%s commits=2 status=""`, head, parent, newTree))
}

func TestContractB5DeclineFixtures(t *testing.T) {
	sandbox := contractB5Sandbox(t)
	contractB5Fixtures(t, sandbox, baseRepo, prepareDeclinedCandidate)
	if got := contractB5Git(t, sandbox, sandbox.Repo, "ls-files", "-s", "scripts/deploy.sh"); !strings.HasPrefix(got, "100644 ") {
		t.Fatalf("index entry = %q", got)
	}
	if got := contractB5ReadFile(t, filepath.Join(sandbox.Repo, "scripts", "deploy.sh")); got != "#!/bin/sh\necho deploy\n" {
		t.Fatalf("deploy.sh = %q", got)
	}
	tree := contractB5Git(t, sandbox, sandbox.Repo, "write-tree")
	sandbox.Scratch["decline-tree"] = tree
	contractB5Fixtures(t, sandbox, proveDeclinedCandidateStaged)
	sandbox.Scratch["decline-tree"] = "frozen"
	contractB5WantErr(t, proveDeclinedCandidateStaged(sandbox), fmt.Sprintf(`staged decline tree = %q, want "frozen": <nil>`, tree))

	other := contractB5Sandbox(t)
	contractB5Fixtures(t, other, baseRepo)
	if err := other.write(filepath.Join(other.Repo, "a.txt"), "a\n"); err != nil {
		t.Fatal(err)
	}
	contractB5Git(t, other, other.Repo, "add", "a.txt")
	contractB5WantErr(t, prepareDeclinedCandidate(other), `decline fixture declared paths = "a.txt\nscripts/deploy.sh", <nil>`)
}

func TestContractB5AtomicFixtures(t *testing.T) {
	sandbox := contractB5Sandbox(t)
	contractB5Fixtures(t, sandbox, baseRepo, stageAtomicSiblingWorktrees)
	linked := filepath.Join(sandbox.Root, "atomic-sibling-worktree")
	if sandbox.Scratch["atomic-sibling-worktree"] != linked || sandbox.Repo != filepath.Join(sandbox.Home, "demo") {
		t.Fatalf("scratch %q repo %q", sandbox.Scratch, sandbox.Repo)
	}
	if got := contractB5Git(t, sandbox, linked, "rev-parse", "--abbrev-ref", "HEAD"); got != "HEAD" {
		t.Fatalf("sibling worktree HEAD = %q, want detached", got)
	}
	if contractB5Git(t, sandbox, linked, "rev-parse", "HEAD") != contractB5Git(t, sandbox, sandbox.Repo, "rev-parse", "HEAD") {
		t.Fatal("sibling worktree is not at the repository HEAD")
	}
	for _, root := range []string{sandbox.Repo, linked} {
		if got := contractB5Git(t, sandbox, root, "status", "--porcelain"); got != "A  internal/auth/session.go" {
			t.Errorf("%s status = %q", root, got)
		}
		if got := contractB5ReadFile(t, filepath.Join(root, "internal", "auth", "session.go")); got != "package auth\n\nfunc CheckToken(token string) bool { return token != \"\" }\n" {
			t.Errorf("%s session.go = %q", root, got)
		}
	}

	high := contractB5Sandbox(t)
	contractB5Fixtures(t, high, baseRepo, stageAtomicHighRiskCorrectionCandidate)
	if got := contractB5Git(t, high, high.Repo, "status", "--porcelain"); got != "A  candidate.go\nA  scripts/atomic-review.sh" {
		t.Fatalf("status = %q", got)
	}
	if got := contractB5ReadFile(t, filepath.Join(high.Repo, "scripts", "atomic-review.sh")); got != "#!/bin/sh\nprintf '%s\\n' atomic-review\n" {
		t.Fatalf("atomic-review.sh = %q", got)
	}
	if got := contractB5ReadFile(t, filepath.Join(high.Repo, "candidate.go")); got != "package candidate\n\nfunc value() int { return 3 }\n" {
		t.Fatalf("candidate.go = %q", got)
	}
}

// ---------------------------------------------------------------------------
// Wave-one composites
// ---------------------------------------------------------------------------

const contractB5FindingPayload = `{"evidence":["focused differential check failed on the frozen candidate"],"findings":[{"causal_disposition":"introduced","claim":"candidate returns the wrong value","evidence_class":"deterministic","location":"candidate.go:3","proof_refs":["candidate.go:3 changed hunk fails the focused check"],"severity":"CRITICAL"}],"inspection":{"paths":["candidate.go"],"status":"completed"},"subject_hash":"sha256:subject-0"}`

func contractB5CaptureArgv(h *contractB5Harness, lineage, lens, order, file string) []string {
	return contractB5Argv("review", "capture-result", "--cwd", h.repo(), "--lineage", lineage, "--target", "sha256:target",
		"--expected-revision", "rev-1", "--lens", lens, "--order", order, "--input", filepath.Join(h.root(), file))
}

func contractB5Closure(lineage, state string) string {
	return `{"lineage_id":"` + lineage + `","state":"` + state + `","status_continuation":{"operation":"review.status","arguments":[{"token":"--lineage=` + lineage + `"},{"token":"--cwd=/elsewhere"}]}}`
}

func contractB5PlanStatus(lineage string) string {
	return "{\n  \"authority\": {\"lineage_id\": \"" + lineage + "\", \"state\": \"correction_required\", \"revision\": \"rev-2\"},\n" +
		"  \"next_transition\": {\"kind\": \"collect\", \"reason_code\": \"correction_plan_required\", \"collect\": {\"inputs\": [{\"name\": \"correction_lines\", \"capture_operation\": \"review.capture-correction-plan\"}]}}\n}\n"
}

func TestContractB5CaptureCorrectableFinding(t *testing.T) {
	// The blocking capture itself closes into correction-required.
	plan := contractB5PlanStatus(correctedDeliveryLineage)
	h := contractB5NewHarness(t,
		contractB5OK(contractB5CollectStatus(t, correctedDeliveryLineage, "reviewing", "reviewer_results_required", contractB5ReviewerInput(correctedDeliveryLineage, "review-risk", "0"))),
		contractB5OK(contractB5Closure(correctedDeliveryLineage, "correction_required")),
		contractB5OK(plan))
	if err := captureCorrectableFinding(h.run); err != nil {
		t.Fatal(err)
	}
	contractB5EqualCalls(t, h,
		contractB5Argv("review", "status", "--cwd", h.repo(), "--contract", reviewContractV2, "--next-transition"),
		contractB5CaptureArgv(h, correctedDeliveryLineage, "review-risk", "0", "blocking-reviewer.json"),
		contractB5Argv("review", "status", "--lineage="+correctedDeliveryLineage, "--cwd=/elsewhere"))
	if !reflect.DeepEqual(h.modelRuns(), []bool{false, true, false}) {
		t.Fatalf("model runs = %v", h.modelRuns())
	}
	if got := contractB5ReadFile(t, filepath.Join(h.root(), "blocking-reviewer.json")); got != contractB5FindingPayload {
		t.Fatalf("blocking payload:\n got %s\nwant %s", got, contractB5FindingPayload)
	}
	// The continuation's exact STATUS bytes are carried for the lineage.
	if got := h.run.sandbox.Scratch[correctionPlanStatusContinuationKeyPrefix+correctedDeliveryLineage]; got != plan {
		t.Fatalf("carried STATUS = %q, want %q", got, plan)
	}

	// Otherwise the remaining lenses are captured (selectors on STATUS only).
	selectors := []string{"--lineage", committedCorrectionLineage, "--base-ref", "B"}
	plan = contractB5PlanStatus(committedCorrectionLineage)
	h = contractB5NewHarness(t,
		contractB5OK(contractB5CollectStatus(t, committedCorrectionLineage, "reviewing", "reviewer_results_required", contractB5ReviewerInput(committedCorrectionLineage, "review-risk", "0"))),
		contractB5OK(`{"lineage_id":"wave-one-committed-correction","state":"reviewing"}`),
		contractB5OK(contractB5CollectStatus(t, committedCorrectionLineage, "reviewing", "reviewer_results_required", contractB5ReviewerInput(committedCorrectionLineage, "review-resilience", "1"))),
		contractB5OK(contractB5Closure(committedCorrectionLineage, "correction_required")),
		contractB5OK(plan))
	if err := captureCorrectableFindingFor(h.run, selectors...); err != nil {
		t.Fatal(err)
	}
	status := append(contractB5Argv("review", "status", "--cwd", h.repo(), "--contract", reviewContractV2, "--next-transition"), selectors...)
	contractB5EqualCalls(t, h, status,
		contractB5CaptureArgv(h, committedCorrectionLineage, "review-risk", "0", "blocking-reviewer.json"),
		status,
		contractB5CaptureArgv(h, committedCorrectionLineage, "review-resilience", "1", "reviewer-0.json"),
		contractB5Argv("review", "status", "--lineage="+committedCorrectionLineage, "--cwd=/elsewhere"))
	if h.run.sandbox.Scratch[correctionPlanStatusContinuationKeyPrefix+committedCorrectionLineage] != plan {
		t.Fatal("loop path did not carry the continuation STATUS")
	}

	// The loop ending without a capture leaves an empty observation.
	h = contractB5NewHarness(t,
		contractB5OK(contractB5CollectStatus(t, "L", "reviewing", "reviewer_results_required", contractB5ReviewerInput("L", "review-risk", "0"))),
		contractB5OK(`{"lineage_id":"L","state":"reviewing"}`),
		contractB5OK(`{"next_transition":{"kind":"stop"}}`))
	contractB5WantErr(t, captureCorrectableFinding(h.run), "decode last-event closure: unexpected end of JSON input")

	// Not exactly one reviewer-result slot.
	h = contractB5NewHarness(t, contractB5OK(contractB5CollectStatus(t, "L", "reviewing", "reviewer_results_required",
		contractB5ReviewerInput("L", "a", "0"), contractB5ReviewerInput("L", "b", "1"))))
	contractB5WantErrPrefix(t, captureCorrectableFinding(h.run), "expected one reviewer-result transition, got ")
	// A refused blocking capture.
	h = contractB5NewHarness(t,
		contractB5OK(contractB5CollectStatus(t, "L", "reviewing", "reviewer_results_required", contractB5ReviewerInput("L", "a", "0"))),
		contractB5Reply{code: 1, stderr: "refused"})
	contractB5WantErr(t, captureCorrectableFinding(h.run), "terminal reviewer capture failed: refused")
}

func TestContractB5ReadCorrectionStatusForContract(t *testing.T) {
	// A carried STATUS for the lineage is decoded without any invocation and
	// stays carried.
	h := contractB5NewHarness(t)
	key := correctionPlanStatusContinuationKeyPrefix + "L"
	h.run.sandbox.Scratch[key] = contractB5PlanStatus("L")
	status, err := readCorrectionStatusForContract(h.run, "L", reviewContractV2)
	if err != nil || status.Authority == nil || status.Authority.Revision != "rev-2" || status.NextTransition.ReasonCode != "correction_plan_required" {
		t.Fatalf("carried status = %+v, %v", status, err)
	}
	if h.starts(t) != 0 || h.run.sandbox.Scratch[key] != contractB5PlanStatus("L") {
		t.Fatal("reading the carried STATUS invoked the product or consumed it")
	}
	h.run.sandbox.Scratch[key] = "{"
	_, err = readCorrectionStatusForContract(h.run, "L", reviewContractV2)
	contractB5WantErr(t, err, "decode carried correction-plan STATUS: unexpected end of JSON input")

	for _, c := range []struct {
		lineage, contract string
		tail              []string
	}{
		{"L", "lsh.review-integration/v1", []string{"--lineage", "L"}},
		{"", reviewContractV2, nil},
	} {
		h := contractB5NewHarness(t, contractB5OK(`{"schema":"s"}`))
		status, err := readCorrectionStatusForContract(h.run, c.lineage, c.contract)
		if err != nil || status.Schema != "s" {
			t.Fatalf("fresh status = %+v, %v", status, err)
		}
		contractB5EqualCalls(t, h, append(append(contractB5Argv("review", "status", "--contract", c.contract, "--next-transition"), c.tail...), "--cwd", h.repo()))
	}
	h = contractB5NewHarness(t, contractB5Reply{code: 3, stderr: "x"})
	_, err = readCorrectionStatusForContract(h.run, "", reviewContractV2)
	contractB5WantErr(t, err, "corrected review status exited 3: x")
}

// contractB5Descriptor is a correction STATUS whose single collect input
// carries a submission descriptor.
func contractB5Descriptor(t *testing.T, reason, slot string, location int, tokens ...string) waveCorrectionStatus {
	t.Helper()
	raw := contractB5DescriptorJSON(t, reason, slot, location, tokens...)
	var status waveCorrectionStatus
	if err := json.Unmarshal([]byte(raw), &status); err != nil {
		t.Fatal(err)
	}
	return status
}

func contractB5DescriptorJSON(t *testing.T, reason, slot string, location int, tokens ...string) string {
	t.Helper()
	return contractB5JSON(t, map[string]any{
		"authority":          map[string]any{"lineage_id": "L", "state": "correction_required", "revision": "rev-2"},
		"validation_request": map[string]any{"request_hash": "sha256:request", "correction_target_identity": "sha256:ctarget", "correction_paths_digest": "sha256:cpaths"},
		"next_transition": map[string]any{"kind": "collect", "reason_code": reason, "collect": map[string]any{"inputs": []any{map[string]any{
			"name": slot,
			"submission": map[string]any{"operation_token": "finalize", "argument_tokens": tokens,
				"value": map[string]any{"slot": slot, "substitution_location": location}},
		}}}},
	})
}

func TestContractB5CorrectionSubmissionArguments(t *testing.T) {
	tokens := []string{"--contract=lsh.review-integration/v2", "--lineage=L", "--expected-revision=rev-2", "--target=t", "--request-hash=sha256:request", "--correction-lines={{value}}"}
	run := &journeyRun{sandbox: &Sandbox{Root: "/sandbox-root"}}
	status := contractB5Descriptor(t, "correction_plan_required", "correction_lines", 5, tokens...)
	got, err := correctionSubmissionArguments(run, status, "correction_plan_required", "correction_lines", "2")
	if err != nil || !reflect.DeepEqual(got, append(append(contractB5Argv("review", "finalize"), tokens[:5]...), "--correction-lines=2")) {
		t.Fatalf("arguments = %q, %v", got, err)
	}
	if status.NextTransition.Collect.Inputs[0].Submission.ArgumentTokens[5] != "--correction-lines={{value}}" {
		t.Fatal("the descriptor's own tokens were rewritten")
	}

	with := func(index int, token string) []string {
		out := append([]string{}, tokens...)
		out[index] = token
		return out
	}
	cases := []struct {
		name     string
		status   waveCorrectionStatus
		reason   string
		slot     string
		value    string
		root     string
		want     string
		isPrefix bool
	}{
		{"reason", status, "targeted_validation_required", "correction_lines", "2", "/sandbox-root", "submission descriptor transition = ", true},
		{"no transition", waveCorrectionStatus{}, "x", "x", "2", "/sandbox-root", "submission descriptor transition = <nil>", false},
		{"slot", status, "correction_plan_required", "validation", "2", "/sandbox-root", "submission descriptor = &{OperationToken:finalize ", true},
		{"location out of range", contractB5Descriptor(t, "r", "s", 6, tokens...), "r", "s", "2", "/sandbox-root", "submission descriptor = ", true},
		{"no dashes", contractB5Descriptor(t, "r", "s", 5, with(0, "contract")...), "r", "s", "2", "/sandbox-root", `submission descriptor leaked a path or shell token: "contract"`, false},
		{"whitespace", contractB5Descriptor(t, "r", "s", 5, with(1, "--lineage=a b")...), "r", "s", "2", "/sandbox-root", `submission descriptor leaked a path or shell token: "--lineage=a b"`, false},
		{"cwd", contractB5Descriptor(t, "r", "s", 5, with(1, "--cwd=x")...), "r", "s", "2", "/sandbox-root", `submission descriptor leaked a path or shell token: "--cwd=x"`, false},
		{"root path", contractB5Descriptor(t, "r", "s", 5, with(1, "--input=/sandbox-root/f")...), "r", "s", "2", "/sandbox-root", `submission descriptor leaked a path or shell token: "--input=/sandbox-root/f"`, false},
		{"empty root leaks everything", contractB5Descriptor(t, "r", "s", 5, tokens...), "r", "s", "2", "", `submission descriptor leaked a path or shell token: "--contract=lsh.review-integration/v2"`, false},
		{"placeholder elsewhere", contractB5Descriptor(t, "r", "s", 5, with(3, "--target={{value}}")...), "r", "s", "2", "/sandbox-root", `submission descriptor slot = "--target={{value}}" at 3`, false},
		{"two placeholders", contractB5Descriptor(t, "r", "s", 5, with(5, "--x={{value}}{{value}}")...), "r", "s", "2", "/sandbox-root", `submission descriptor slot = "--x={{value}}{{value}}" at 5`, false},
		{"short", contractB5Descriptor(t, "r", "s", 3, tokens[0], tokens[1], tokens[2], "--x={{value}}"), "r", "s", "2", "/sandbox-root",
			"submission descriptor argv has 4 tokens, need at least 5: [--contract=lsh.review-integration/v2 --lineage=L --expected-revision=rev-2 --x={{value}}]", false},
		{"no request hash at 4", contractB5Descriptor(t, "r", "s", 5, with(4, "--other=x")...), "r", "s", "2", "/sandbox-root",
			"submission descriptor argv = [--contract=lsh.review-integration/v2 --lineage=L --expected-revision=rev-2 --target=t --other=x --correction-lines={{value}}]", false},
		{"no placeholder", contractB5Descriptor(t, "r", "s", 5, with(5, "--correction-lines=1")...), "r", "s", "2", "/sandbox-root", "submission descriptor argv = ", true},
		{"value keeps a placeholder", status, "correction_plan_required", "correction_lines", "{{value}}", "/sandbox-root", "submission descriptor did not replace its only value slot", false},
	}
	for _, c := range cases {
		run := &journeyRun{sandbox: &Sandbox{Root: c.root}}
		_, err := correctionSubmissionArguments(run, c.status, c.reason, c.slot, c.value)
		if c.isPrefix {
			contractB5WantErrPrefix(t, err, c.want)
		} else {
			contractB5WantErr(t, err, c.want)
		}
	}
}

func TestContractB5SubmitCorrectionPlan(t *testing.T) {
	tokens := []string{"--contract=lsh.review-integration/v2", "--lineage=wave-one-corrected-delivery", "--expected-revision=rev-2", "--target=t", "--request-hash=sha256:request", "--correction-lines={{value}}"}
	h := contractB5NewHarness(t, contractB5OK(`{"lineage_id":"wave-one-corrected-delivery","state":"correction_required"}`))
	h.run.sandbox.Scratch[correctionPlanStatusContinuationKeyPrefix+correctedDeliveryLineage] = contractB5DescriptorJSON(t, "correction_plan_required", "correction_lines", 5, tokens...)
	if err := submitCorrectionPlan(h.run); err != nil {
		t.Fatal(err)
	}
	contractB5EqualCalls(t, h, append(append(contractB5Argv("review", "finalize"), tokens[:5]...), "--correction-lines=2"))
	if h.cwdOf(t, 1) != h.root() {
		t.Fatalf("descriptor ran in %s, want the sandbox root", h.cwdOf(t, 1))
	}

	// Fresh STATUS, then a wrong result state.
	h = contractB5NewHarness(t, contractB5OK(contractB5DescriptorJSON(t, "correction_plan_required", "correction_lines", 5, tokens...)),
		contractB5OK(`{"lineage_id":"wave-one-corrected-delivery","state":"reviewing"}`))
	contractB5WantErr(t, submitCorrectionPlan(h.run),
		"correction submission descriptor result = {Operation: LineageID:wave-one-corrected-delivery State:reviewing StoreRevision: PredecessorLineageID: TargetIdentity:}, <nil>")
	if calls := h.calls(); len(calls) != 2 || !reflect.DeepEqual(calls[0], contractB5Argv("review", "status", "--contract", reviewContractV2, "--next-transition", "--lineage", correctedDeliveryLineage, "--cwd", h.repo())) {
		t.Fatalf("invocations = %q", calls)
	}
}

func contractB5VerificationStatus(t *testing.T, lineage, reason string) string {
	t.Helper()
	return contractB5JSON(t, map[string]any{
		"authority":          map[string]any{"lineage_id": lineage, "state": "correction_required", "revision": "rev-3"},
		"validation_request": map[string]any{"request_hash": "sha256:request", "correction_target_identity": "sha256:ctarget", "correction_paths_digest": "sha256:cpaths"},
		"next_transition":    map[string]any{"kind": "collect", "reason_code": reason},
	})
}

func TestContractB5CapturePassedCorrectionEvidence(t *testing.T) {
	h := contractB5NewHarness(t, contractB5OK(contractB5VerificationStatus(t, correctedDeliveryLineage, "correction_repository_verification_required")), contractB5OK(""))
	if err := capturePassedCorrectionEvidence(h.run); err != nil {
		t.Fatal(err)
	}
	contractB5EqualCalls(t, h,
		contractB5Argv("review", "status", "--contract", reviewContractV2, "--next-transition", "--lineage", correctedDeliveryLineage, "--cwd", h.repo()),
		contractB5Argv("review", "capture-evidence", "--lineage", correctedDeliveryLineage, "--target", "sha256:ctarget", "--expected-revision", "rev-3",
			"--outcome", "passed", "--input", filepath.Join(h.root(), "correction-evidence.txt"), "--cwd", h.repo()))
	if got := contractB5ReadFile(t, filepath.Join(h.root(), "correction-evidence.txt")); got != "focused and full repository verification passed\n" {
		t.Fatalf("evidence = %q", got)
	}
	if want := map[string]string{"validation-request": "sha256:request", "correction-target": "sha256:ctarget", "correction-paths": "sha256:cpaths"}; !reflect.DeepEqual(h.run.sandbox.Scratch, want) {
		t.Fatalf("scratch = %q", h.run.sandbox.Scratch)
	}

	// The contract reaches the STATUS read; the lineage comes from authority.
	h = contractB5NewHarness(t, contractB5OK(contractB5VerificationStatus(t, "actual", "correction_repository_verification_required")), contractB5Reply{code: 1, stderr: "refused"})
	contractB5WantErr(t, capturePassedCorrectionEvidenceForContract(h.run, "", "lsh.review-integration/v1"), "capture correction evidence: refused")
	if calls := h.calls(); calls[0][3] != "lsh.review-integration/v1" || calls[1][3] != "actual" {
		t.Fatalf("invocations = %q", calls)
	}
	if len(h.run.sandbox.Scratch) != 0 {
		t.Fatal("a refused capture wrote Scratch")
	}
	h = contractB5NewHarness(t, contractB5OK(contractB5VerificationStatus(t, "L", "correction_plan_required")))
	contractB5WantErrPrefix(t, capturePassedCorrectionEvidenceFor(h.run, "L"), "correction is not waiting on repository verification: ")

	// A carried plan STATUS is never consumed, so it answers this read too.
	h = contractB5NewHarness(t)
	h.run.sandbox.Scratch[correctionPlanStatusContinuationKeyPrefix+correctedDeliveryLineage] = contractB5PlanStatus(correctedDeliveryLineage)
	contractB5WantErrPrefix(t, capturePassedCorrectionEvidence(h.run), "correction is not waiting on repository verification: ")
	if h.starts(t) != 0 {
		t.Fatal("the carried STATUS did not answer the read")
	}
}

const contractB5TargetedValidation = `{
  "correction_regression": {
    "evidence": [
      "targeted regression check passed"
    ],
    "passed": true
  },
  "correction_target_identity": "sha256:ctarget",
  "follow_ups": [],
  "original_criteria": {
    "evidence": [
      "original acceptance check passed"
    ],
    "passed": true
  },
  "targeted_validation_request_hash": "sha256:request"
}
`

func TestContractB5CompleteCorrectedReview(t *testing.T) {
	scratch := func(h *contractB5Harness) {
		h.run.sandbox.Scratch["validation-request"] = "sha256:request"
		h.run.sandbox.Scratch["correction-target"] = "sha256:ctarget"
	}
	tokens := []string{"--contract=lsh.review-integration/v2", "--lineage=wave-one-corrected-delivery", "--expected-revision=rev-2", "--target=t", "--request-hash=sha256:request", "--validation={{value}}"}
	h := contractB5NewHarness(t, contractB5OK(contractB5DescriptorJSON(t, "targeted_validation_required", "validation", 5, tokens...)),
		contractB5OK(`{"lineage_id":"wave-one-corrected-delivery","state":"approved"}`))
	scratch(h)
	if err := completeCorrectedReview(h.run); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(h.root(), "targeted-validation.json")
	contractB5EqualCalls(t, h,
		contractB5Argv("review", "status", "--contract", reviewContractV2, "--next-transition", "--lineage", correctedDeliveryLineage, "--cwd", h.repo()),
		append(append(contractB5Argv("review", "finalize"), tokens[:5]...), "--validation="+path))
	if h.cwdOf(t, 2) != h.root() {
		t.Fatalf("descriptor ran in %s", h.cwdOf(t, 2))
	}
	if got := contractB5ReadFile(t, path); got != contractB5TargetedValidation {
		t.Fatalf("validation file:\n%s", got)
	}

	// v2 with no lineage demands an empty result lineage.
	h = contractB5NewHarness(t, contractB5OK(contractB5DescriptorJSON(t, "targeted_validation_required", "validation", 5, tokens...)),
		contractB5OK(`{"lineage_id":"wave-one-committed-correction","state":"approved"}`))
	scratch(h)
	contractB5WantErr(t, completeCorrectedReviewFor(h.run, ""),
		"corrected review finalized as {Operation: LineageID:wave-one-committed-correction State:approved StoreRevision: PredecessorLineageID: TargetIdentity:}")

	// Another contract finalizes with flags.
	for _, c := range []struct {
		lineage, result string
		tail            []string
		err             string
	}{
		{"L", "L", []string{"--lineage", "L"}, "<nil>"},
		{"L", "M", []string{"--lineage", "L"}, "corrected review finalized as {Operation: LineageID:M State:approved StoreRevision: PredecessorLineageID: TargetIdentity:}"},
		{"", "anything", nil, "<nil>"},
	} {
		h := contractB5NewHarness(t, contractB5OK(contractB5DescriptorJSON(t, "targeted_validation_required", "validation", 5, tokens...)),
			contractB5OK(`{"lineage_id":"`+c.result+`","state":"approved"}`))
		scratch(h)
		contractB5WantErr(t, completeCorrectedReviewForContract(h.run, c.lineage, "lsh.review-integration/v1"), c.err)
		finalize := append(append(contractB5Argv("review", "finalize"), c.tail...), "--validation", filepath.Join(h.root(), "targeted-validation.json"), "--captured-evidence=true", "--cwd", h.repo())
		if calls := h.calls(); len(calls) != 2 || !reflect.DeepEqual(calls[1], finalize) {
			t.Fatalf("invocations = %q, want finalize %q", calls, finalize)
		}
	}

	// The validation request must match what evidence capture recorded.
	h = contractB5NewHarness(t, contractB5OK(contractB5DescriptorJSON(t, "targeted_validation_required", "validation", 5, tokens...)))
	h.run.sandbox.Scratch["validation-request"] = "sha256:other"
	h.run.sandbox.Scratch["correction-target"] = "sha256:ctarget"
	contractB5WantErrPrefix(t, completeCorrectedReview(h.run), "provider validation request changed after evidence capture: ")
	h = contractB5NewHarness(t, contractB5OK(contractB5DescriptorJSON(t, "targeted_validation_required", "validation", 5, tokens...)), contractB5Reply{code: 2, stderr: "no"})
	scratch(h)
	contractB5WantErr(t, completeCorrectedReview(h.run), "corrected review finalize exited 2: no")
}

func contractB5ExecuteStatus(t *testing.T, operation, command string, extra map[string]any, arguments ...map[string]any) string {
	t.Helper()
	status := map[string]any{"next_transition": map[string]any{"kind": "execute", "execute": map[string]any{"operation": operation, "command": command, "arguments": arguments}}}
	for key, value := range extra {
		status[key] = value
	}
	return contractB5JSON(t, status)
}

func TestContractB5RecoverStagedCorrection(t *testing.T) {
	probe := `{"authority":{"lineage_id":"wave-one-staged-recovery-source","state":"correction_required","revision":"rev-p"},"target_identity":"sha256:t","action":"recover","action_disposition":"scope_changed","next_transition":{"kind":"collect"}}`
	fresh := `{"authority":{"lineage_id":"wave-one-staged-recovery-successor","state":"reviewing"},"projection":{"paths":["candidate.go","migration.sql"]},"next_transition":{"kind":"collect"}}`
	h := contractB5NewHarness(t, contractB5OK(probe),
		contractB5OK(contractB5ExecuteStatus(t, "review.recover", "lsh review recover --successor-lineage wave-one-staged-recovery-successor", nil)),
		contractB5OK(`{"result":{"lineage_id":"wave-one-staged-recovery-successor","state":"reviewing"}}`),
		contractB5OK(fresh))
	h.run.sandbox.Scratch["staged-recovery-base"] = "B"
	if err := recoverStagedCorrection(h.run); err != nil {
		t.Fatal(err)
	}
	authorization := "lsh.review-recovery-authorization/v1\npredecessor_lineage=wave-one-staged-recovery-source\npredecessor_revision=rev-p\n" +
		"target_identity=sha256:t\nsuccessor_lineage=wave-one-staged-recovery-successor\nactor=bench-maintainer\nreason=authorize staged correction scope expansion"
	source := []string{"--lineage", stagedRecoveryLineage, "--base-ref", "B", "--projection", "staged", "--workspace-overlay"}
	successor := []string{"--lineage", stagedSuccessorLineage, "--base-ref", "B", "--projection", "staged", "--workspace-overlay"}
	contractB5EqualCalls(t, h,
		append(append(contractB5Argv("review", "status", "--contract", reviewContractV2, "--next-transition", "--action-eligibility"), source...), "--cwd", h.repo()),
		append(append(contractB5Argv("review", "status", "--cwd", h.repo(), "--contract", reviewContractV2, "--next-transition"), source...),
			"--recovery-successor-lineage", stagedSuccessorLineage, "--recovery-reason", "authorize staged correction scope expansion",
			"--recovery-actor", "bench-maintainer", "--recovery-authorization", authorization),
		contractB5Argv("review", "recover", "--successor-lineage", stagedSuccessorLineage),
		append(contractB5Argv("review", "status", "--cwd", h.repo(), "--contract", reviewContractV2, "--next-transition"), successor...))

	h = contractB5NewHarness(t, contractB5OK(strings.Replace(probe, `"recover"`, `"review"`, 1)))
	contractB5WantErrPrefix(t, recoverStagedCorrection(h.run), "staged recovery was not negotiated: ")
	h = contractB5NewHarness(t, contractB5Reply{code: 2, stderr: "no"})
	contractB5WantErr(t, recoverStagedCorrection(h.run), "staged recovery probe exited 2: no")
	h = contractB5NewHarness(t, contractB5OK(probe), contractB5OK(`{"next_transition":{"kind":"collect"}}`))
	contractB5WantErrPrefix(t, recoverStagedCorrection(h.run), "authorized staged recovery is not executable: {Kind:collect ")
	h = contractB5NewHarness(t, contractB5OK(probe),
		contractB5OK(contractB5ExecuteStatus(t, "review.recover", "lsh review recover --x y", nil)),
		contractB5OK(`{"lineage_id":"wave-one-staged-recovery-successor","state":"approved"}`))
	contractB5WantErr(t, recoverStagedCorrection(h.run),
		"staged correction successor = {Operation: LineageID:wave-one-staged-recovery-successor State:approved StoreRevision: PredecessorLineageID: TargetIdentity:}, <nil>")
	h = contractB5NewHarness(t, contractB5OK(probe),
		contractB5OK(contractB5ExecuteStatus(t, "review.recover", "lsh review recover --x y", nil)),
		contractB5OK(`{"lineage_id":"wave-one-staged-recovery-successor","state":"reviewing"}`),
		contractB5OK(strings.Replace(fresh, `,"migration.sql"`, ``, 1)))
	contractB5WantErrPrefix(t, recoverStagedCorrection(h.run), "successor did not start a fresh exact-overlay review: ")
}

func TestContractB5StagedBaseDiffStart(t *testing.T) {
	step := contractB5Step(t, contractB5Journey(t, waveOneJourneys(), "j46-correction-required-staged-recovery"), "start workspace-projected base-diff review", 1)
	h := contractB5NewHarness(t, contractB5OK(contractB5ExecuteStatus(t, "anything", "lsh review start --lineage wave-one-staged-recovery-source", nil)),
		contractB5Reply{code: 1, stdout: "out", stderr: "line one\nline two"})
	h.run.sandbox.Scratch["staged-recovery-base"] = "B"
	contractB5WantErr(t, step.Composite(h.run), "negotiated staged base-diff start failed: exit=1 stderr=line one\nline two")
	contractB5EqualCalls(t, h,
		contractB5Argv("review", "status", "--cwd", h.repo(), "--contract", reviewContractV2, "--next-transition", "--lineage", stagedRecoveryLineage, "--base-ref", "B"),
		contractB5Argv("review", "start", "--lineage", stagedRecoveryLineage))
	h = contractB5NewHarness(t, contractB5OK(contractB5ExecuteStatus(t, "anything", "lsh review start --lineage x", nil)), contractB5OK("not json"))
	if err := step.Composite(h.run); err != nil {
		t.Fatalf("the started result is not decoded: %v", err)
	}
}

func TestContractB5StartCommittedCorrection(t *testing.T) {
	h := contractB5NewHarness(t, contractB5OK(contractB5ExecuteStatus(t, "review.start", "lsh review start --lineage wave-one-committed-correction", nil)),
		contractB5OK(`{"lineage_id":"wave-one-committed-correction","state":"reviewing"}`))
	h.run.sandbox.Scratch["staged-recovery-base"] = "B"
	if err := startCommittedCorrection(h.run); err != nil {
		t.Fatal(err)
	}
	contractB5EqualCalls(t, h,
		contractB5Argv("review", "status", "--cwd", h.repo(), "--contract", reviewContractV2, "--next-transition", "--lineage", committedCorrectionLineage, "--base-ref", "B"),
		contractB5Argv("review", "start", "--lineage", committedCorrectionLineage))
	h = contractB5NewHarness(t, contractB5OK(`{"next_transition":{"kind":"stop"}}`))
	contractB5WantErrPrefix(t, startCommittedCorrection(h.run), "committed correction start = {Kind:stop ")
	h = contractB5NewHarness(t, contractB5OK(contractB5ExecuteStatus(t, "review.start", "lsh review start --x", nil)), contractB5OK(`{"lineage_id":"x","state":"reviewing"}`))
	contractB5WantErr(t, startCommittedCorrection(h.run),
		"committed correction start result = {Operation: LineageID:x State:reviewing StoreRevision: PredecessorLineageID: TargetIdentity:}, <nil>")
}

func TestContractB5RecoverFullScopeCandidate(t *testing.T) {
	denial := `{"result":"scope-changed","context":{"scope_change":{"predecessor_lineage_id":"wave-one-full-scope-source","predecessor_revision":"rev-f"}}}`
	h := contractB5NewHarness(t, contractB5Reply{code: 1, stdout: denial}, contractB5OK(`{"lineage_id":"wave-one-full-scope-successor","state":"reviewing"}`))
	if err := recoverFullScopeCandidate(h.run); err != nil {
		t.Fatal(err)
	}
	contractB5EqualCalls(t, h,
		contractB5Argv("review", "validate", "--lineage", fullScopeLineage, "--gate", "pre-commit", "--cwd", h.repo()),
		contractB5Argv("review", "recover", "--predecessor-lineage", fullScopeLineage, "--expected-predecessor-revision", "rev-f",
			"--successor-lineage", fullScopeSuccessor, "--disposition", "scope_changed", "--cwd", h.repo()))

	h = contractB5NewHarness(t, contractB5OK(`{"result":"invalidated"}`))
	contractB5WantErr(t, recoverFullScopeCandidate(h.run),
		"full-scope drift did not negotiate recovery: {Result:invalidated Context:{ScopeChange:{PredecessorLineageID: PredecessorRevision: RecoveryOperation: RecoveryRequiredInput:[]}}}")
	h = contractB5NewHarness(t, contractB5Reply{code: 1, stdout: "", stderr: "e"})
	contractB5WantErr(t, recoverFullScopeCandidate(h.run), "parse full-scope denial: unexpected end of JSON input")
	h = contractB5NewHarness(t, contractB5OK(denial), contractB5Reply{code: 1, stderr: "refused"})
	contractB5WantErr(t, recoverFullScopeCandidate(h.run), "full-scope successor = {Operation: LineageID: State: StoreRevision: PredecessorLineageID: TargetIdentity:}, full-scope recovery exited 1: refused")
}

func TestContractB5CaptureProceduralFinalVerification(t *testing.T) {
	ready := contractB5JSON(t, map[string]any{
		"authority": map[string]any{"lineage_id": retrySourceLineage, "state": "validating", "revision": "rev-v"},
		"next_transition": map[string]any{"kind": "collect", "collect": map[string]any{"inputs": []any{map[string]any{
			"name": "verification", "capture_operation": "review.capture-evidence",
			"arguments": []any{contractB5Arg("target", "sha256:vt"), contractB5Arg("expected-revision", "rev-v")},
		}}}},
	})
	h := contractB5NewHarness(t, contractB5OK(ready), contractB5OK(""))
	if err := captureProceduralFinalVerification(h.run); err != nil {
		t.Fatal(err)
	}
	contractB5EqualCalls(t, h,
		contractB5Argv("review", "status", "--cwd", h.repo(), "--contract", reviewContractV2, "--next-transition"),
		contractB5Argv("review", "capture-evidence", "--lineage", retrySourceLineage, "--target", "sha256:vt", "--expected-revision", "rev-v",
			"--outcome", "procedural_tooling_failed", "--input", filepath.Join(h.root(), "procedural-failure.txt"), "--cwd", h.repo()))
	if got := contractB5ReadFile(t, filepath.Join(h.root(), "procedural-failure.txt")); got != "provider verification runner failed before it could execute tests\n" {
		t.Fatalf("evidence = %q", got)
	}
	h = contractB5NewHarness(t, contractB5OK(strings.Replace(ready, `"validating"`, `"reviewing"`, 1)))
	contractB5WantErrPrefix(t, captureProceduralFinalVerification(h.run), "source is not waiting on final verification evidence: ")
	h = contractB5NewHarness(t, contractB5OK(ready), contractB5Reply{code: 1, stderr: "refused"})
	contractB5WantErr(t, captureProceduralFinalVerification(h.run), "capture procedural evidence: refused")
}

func contractB5RetryStatus(t *testing.T) string {
	t.Helper()
	return contractB5JSON(t, map[string]any{
		"authority":          map[string]any{"lineage_id": retrySourceLineage, "state": "escalated", "revision": "rev-term"},
		"action":             "retry_final_verification",
		"action_disposition": "final_verification_retry",
		"final_verification_retry": map[string]any{"incident_schema": "lsh.final-verification-incident/v1", "incident_class": "procedural_tooling_failed",
			"validating_revision": "rev-val", "target_identity": "sha256:rt", "failed_evidence_hash": "sha256:feh", "finalize_request_digest": "sha256:frd"},
		"next_transition": map[string]any{"kind": "collect", "reason_code": "final_verification_retry_authorization_required",
			"collect": map[string]any{"inputs": []any{map[string]any{"name": "authorization", "capture_operation": "external.authorize_final_verification_retry"}}}},
	})
}

func TestContractB5RetryFinalVerification(t *testing.T) {
	result := `{"operation":"review.retry_final_verification","lineage_id":"wave-one-final-verification-successor","state":"validating","predecessor_lineage_id":"wave-one-final-verification-source","target_identity":"sha256:rt"}`
	h := contractB5NewHarness(t, contractB5OK(contractB5RetryStatus(t)), contractB5OK(result))
	if err := retryFinalVerification(h.run); err != nil {
		t.Fatal(err)
	}
	incident := `{"schema":"lsh.final-verification-incident/v1","class":"procedural_tooling_failed","lineage_id":"wave-one-final-verification-source",` +
		`"terminal_revision":"rev-term","validating_revision":"rev-val","target_identity":"sha256:rt","failed_evidence_hash":"sha256:feh","finalize_request_digest":"sha256:frd"}` + "\n"
	path := filepath.Join(h.root(), "final-verification-incident.json")
	if got := contractB5ReadFile(t, path); got != incident {
		t.Fatalf("incident:\n got %q\nwant %q", got, incident)
	}
	digest := sha256.Sum256([]byte(incident))
	authorization := strings.Join([]string{
		"lsh.review-final-verification-retry-authorization/v1",
		"predecessor_lineage=wave-one-final-verification-source",
		"predecessor_revision=rev-term",
		"successor_lineage=wave-one-final-verification-successor",
		"validating_revision=rev-val",
		"target_identity=sha256:rt",
		"failed_evidence_hash=sha256:feh",
		"finalize_request_digest=sha256:frd",
		"incident_class=procedural_tooling_failed",
		"incident_digest=sha256:" + hex.EncodeToString(digest[:]),
		"actor=bench-maintainer",
		"reason=retry after provider tooling failure",
	}, "\n")
	contractB5EqualCalls(t, h,
		contractB5Argv("review", "status", "--contract", reviewContractV2, "--action-eligibility", "--next-transition", "--lineage", retrySourceLineage, "--cwd", h.repo()),
		contractB5Argv("review", "retry-final-verification", "--contract", reviewContractV2, "--predecessor-lineage", retrySourceLineage,
			"--expected-predecessor-revision", "rev-term", "--successor-lineage", retrySuccessorLineage, "--incident", path,
			"--actor", "bench-maintainer", "--reason", "retry after provider tooling failure", "--maintainer-authorization", authorization, "--cwd", h.repo()))
	if h.run.sandbox.Scratch["retry-target"] != "sha256:rt" {
		t.Fatalf("scratch = %q", h.run.sandbox.Scratch)
	}

	h = contractB5NewHarness(t, contractB5OK(strings.Replace(contractB5RetryStatus(t), `"escalated"`, `"approved"`, 1)))
	contractB5WantErrPrefix(t, retryFinalVerification(h.run), "status did not publish the provider retry boundary: ")
	h = contractB5NewHarness(t, contractB5Reply{code: 5, stderr: "e"})
	contractB5WantErr(t, retryFinalVerification(h.run), "failed final-verification status exited 5: e")
	h = contractB5NewHarness(t, contractB5OK(contractB5RetryStatus(t)), contractB5OK(strings.Replace(result, `"validating"`, `"reviewing"`, 1)))
	contractB5WantErr(t, retryFinalVerification(h.run),
		"provider-derived retry result = {Operation:review.retry_final_verification LineageID:wave-one-final-verification-successor State:reviewing StoreRevision: PredecessorLineageID:wave-one-final-verification-source TargetIdentity:sha256:rt}")
	if _, set := h.run.sandbox.Scratch["retry-target"]; set {
		t.Fatal("a refused retry recorded its target")
	}
	h = contractB5NewHarness(t, contractB5OK(contractB5RetryStatus(t)), contractB5Reply{code: 1, stderr: "denied"})
	contractB5WantErr(t, retryFinalVerification(h.run), "retry final verification exited 1: denied")
}

func TestContractB5CaptureSuccessfulRetryEvidence(t *testing.T) {
	status := contractB5JSON(t, map[string]any{
		"authority": map[string]any{"lineage_id": retrySuccessorLineage, "state": "validating"},
		"next_transition": map[string]any{"kind": "collect", "collect": map[string]any{"inputs": []any{map[string]any{
			"arguments": []any{contractB5Arg("target", "sha256:rt"), contractB5Arg("expected-revision", "rev-s")}}}}},
	})
	h := contractB5NewHarness(t, contractB5OK(status), contractB5OK(""))
	h.run.sandbox.Scratch["retry-target"] = "sha256:rt"
	if err := captureSuccessfulRetryEvidence(h.run); err != nil {
		t.Fatal(err)
	}
	contractB5EqualCalls(t, h,
		contractB5Argv("review", "status", "--contract", reviewContractV2, "--next-transition", "--lineage", retrySuccessorLineage, "--cwd", h.repo()),
		contractB5Argv("review", "capture-evidence", "--lineage", retrySuccessorLineage, "--target", "sha256:rt", "--expected-revision", "rev-s",
			"--outcome", "passed", "--input", filepath.Join(h.root(), "retry-passed.txt"), "--cwd", h.repo()))
	if got := contractB5ReadFile(t, filepath.Join(h.root(), "retry-passed.txt")); got != "retry verification completed successfully\n" {
		t.Fatalf("evidence = %q", got)
	}
	h = contractB5NewHarness(t, contractB5OK(status))
	h.run.sandbox.Scratch["retry-target"] = "sha256:other"
	contractB5WantErrPrefix(t, captureSuccessfulRetryEvidence(h.run), "retry successor changed the provider target: ")
	h = contractB5NewHarness(t, contractB5OK(status), contractB5Reply{code: 1, stderr: "refused"})
	h.run.sandbox.Scratch["retry-target"] = "sha256:rt"
	contractB5WantErr(t, captureSuccessfulRetryEvidence(h.run), "capture retry evidence: refused")
	h = contractB5NewHarness(t, contractB5Reply{code: 1, stderr: "e"})
	contractB5WantErr(t, captureSuccessfulRetryEvidence(h.run), "retry successor status exited 1: e")
}

func TestContractB5DeclineCandidateFromStatus(t *testing.T) {
	status := contractB5ExecuteStatus(t, "review.start", "lsh review start --lineage wave-one-candidate-decline --consent=relay", map[string]any{
		"target_identity": "sha256:dt",
		"projection":      map[string]any{"base_tree": "bt", "current_candidate_tree": "ct", "paths_digest": "pd", "paths": []string{"scripts/deploy.sh"}},
	})
	relay := `{"action":"consent_required","target_identity":"sha256:dt","choices":[` +
		`{"answer":"declined","invocation":"lsh review start --consent=declined --first"},` +
		`{"answer":"granted","invocation":"lsh review start --consent=granted"},` +
		`{"answer":"declined","invocation":"lsh review start --consent=declined --last"}]}`
	declined := `{"action":"declined","consent":"declined_this_candidate","lineage_id":"","target_identity":"sha256:dt"}`
	inventory := `{"complete":true,"authoritative":true,"entries":[]}`
	h := contractB5NewHarness(t, contractB5OK(status), contractB5OK(relay), contractB5OK(declined), contractB5OK(inventory))
	if err := declineCandidateFromStatus(h.run); err != nil {
		t.Fatal(err)
	}
	// The last declined choice wins.
	contractB5EqualCalls(t, h,
		contractB5Argv("review", "status", "--contract", reviewContractV2, "--next-transition", "--lineage", declineCandidateLineage, "--cwd", h.repo()),
		contractB5Argv("review", "start", "--lineage", declineCandidateLineage, "--consent=relay"),
		contractB5Argv("review", "start", "--consent=declined", "--last"),
		contractB5Argv("review", "status", "--cwd", h.repo()))
	if want := map[string]string{"decline-target": "sha256:dt", "decline-base": "bt", "decline-tree": "ct", "decline-paths": "pd"}; !reflect.DeepEqual(h.run.sandbox.Scratch, want) {
		t.Fatalf("scratch = %q", h.run.sandbox.Scratch)
	}

	h = contractB5NewHarness(t, contractB5OK(strings.Replace(status, `"pd"`, `""`, 1)))
	contractB5WantErrPrefix(t, declineCandidateFromStatus(h.run), "status did not derive an exact v2 START: ")
	if len(h.run.sandbox.Scratch) != 0 {
		t.Fatal("a refused STATUS wrote Scratch")
	}
	h = contractB5NewHarness(t, contractB5OK(contractB5ExecuteStatus(t, "review.start", "lsh mode start", map[string]any{
		"target_identity": "sha256:dt",
		"projection":      map[string]any{"base_tree": "bt", "current_candidate_tree": "ct", "paths_digest": "pd", "paths": []string{"scripts/deploy.sh"}},
	})))
	contractB5WantErr(t, declineCandidateFromStatus(h.run), `invalid emitted review invocation "lsh mode start"`)
	h = contractB5NewHarness(t, contractB5OK(status), contractB5OK(strings.Replace(relay, `"sha256:dt"`, `"sha256:other"`, 1)))
	contractB5WantErr(t, declineCandidateFromStatus(h.run),
		"consent relay did not preserve the status target: {Action:consent_required TargetIdentity:sha256:other Choices:[{Answer:declined Invocation:lsh review start --consent=declined --first} {Answer:granted Invocation:lsh review start --consent=granted} {Answer:declined Invocation:lsh review start --consent=declined --last}]}")
	h = contractB5NewHarness(t, contractB5OK(status), contractB5OK(relay), contractB5OK(`{"action":"declined","consent":"declined_this_candidate","lineage_id":"made","target_identity":"sha256:dt"}`))
	contractB5WantErr(t, declineCandidateFromStatus(h.run), "decline result created or changed authority: {Action:declined Consent:declined_this_candidate LineageID:made TargetIdentity:sha256:dt}")
	h = contractB5NewHarness(t, contractB5OK(status), contractB5OK(relay), contractB5OK(declined), contractB5OK(`{"complete":true,"authoritative":true,"entries":[{"lineage_id":"x","status":"s","state":"t"}]}`))
	contractB5WantErr(t, declineCandidateFromStatus(h.run), "decline created review authority: {Complete:true Authoritative:true Entries:[{LineageID:x Status:s State:t}]}")
	h = contractB5NewHarness(t, contractB5OK(status), contractB5Reply{code: 1, stderr: "relay refused"})
	contractB5WantErr(t, declineCandidateFromStatus(h.run), "candidate consent relay exited 1: relay refused")
}

// ---------------------------------------------------------------------------
// Wave-three atomic helpers
// ---------------------------------------------------------------------------

func TestContractB5ReadAtomicReviewStatus(t *testing.T) {
	h := contractB5NewHarness(t, contractB5OK(`{"authority":{"lineage_id":"L"}}`+"\n"))
	other := filepath.Join(h.root(), "bin")
	status, err := readAtomicReviewStatusAt(h.run, other, "L", "--base-ref", "B")
	if err != nil || status.Authority.LineageID != "L" {
		t.Fatalf("status = %+v, %v", status, err)
	}
	contractB5EqualCalls(t, h, contractB5Argv("review", "status", "--contract", reviewContractV2, "--next-transition", "--cwd", other, "--lineage", "L", "--base-ref", "B"))
	if h.cwdOf(t, 1) != other || !reflect.DeepEqual(h.modelRuns(), []bool{false}) {
		t.Fatalf("ran in %s, model runs %v", h.cwdOf(t, 1), h.modelRuns())
	}
	h = contractB5NewHarness(t, contractB5OK(`{}`))
	if _, err := readAtomicReviewStatus(h.run, ""); err != nil {
		t.Fatal(err)
	}
	contractB5EqualCalls(t, h, contractB5Argv("review", "status", "--contract", reviewContractV2, "--next-transition", "--cwd", h.repo()))
	h = contractB5NewHarness(t, contractB5Reply{code: 4, stdout: "{}", stderr: "boom"})
	_, err = readAtomicReviewStatus(h.run, "L")
	contractB5WantErr(t, err, "atomic STATUS exited 4: boom")
	h = contractB5NewHarness(t, contractB5OK("nope"))
	_, err = readAtomicReviewStatus(h.run, "L")
	contractB5WantErr(t, err, "parse atomic STATUS: invalid character 'o' in literal null (expecting 'u')")
}

func TestContractB5DecodeAtomicReviewStart(t *testing.T) {
	started, err := decodeAtomicReviewStart(Observation{Stdout: `{"action":"created","lineage_id":"L","state":"reviewing","selected_lenses":["a","b"]}`}, "L")
	if err != nil || !reflect.DeepEqual(started.SelectedLenses, []string{"a", "b"}) {
		t.Fatalf("started = %+v, %v", started, err)
	}
	_, err = decodeAtomicReviewStart(Observation{Stdout: `{"action":"created","lineage_id":"M","state":"reviewing","selected_lenses":["a"]}`}, "L")
	contractB5WantErr(t, err, `atomic START = {Action:created LineageID:M State:reviewing SelectedLenses:[a]}, want created reviewing lineage "L"`)
	_, err = decodeAtomicReviewStart(Observation{ExitCode: 1, Stdout: `{"action":"created","lineage_id":"L","state":"reviewing"}`}, "L")
	if err != nil {
		t.Fatalf("the exit code is not checked: %v", err)
	}
	_, err = decodeAtomicReviewStart(Observation{}, "L")
	contractB5WantErr(t, err, "parse atomic START: unexpected end of JSON input")
}

func TestContractB5ResolveAtomicStartConsent(t *testing.T) {
	status := statusEnvelope{TargetIdentity: "sha256:t"}
	created := Observation{Stdout: `{"action":"created"}`}
	h := contractB5NewHarness(t)
	got, err := resolveAtomicStartConsentAt(h.run, h.repo(), status, created)
	if err != nil || !reflect.DeepEqual(got, created) || h.starts(t) != 0 {
		t.Fatalf("created = %+v, %v", got, err)
	}
	relay := Observation{Stdout: `{"action":"consent_required","target_identity":"sha256:t","choices":[{"answer":"declined","invocation":"lsh review start --consent=declined"},` +
		`{"answer":"granted","invocation":"lsh review start --consent=granted --first"},{"answer":"granted","invocation":"lsh review start --consent=granted --second"}]}`}
	other := filepath.Join(h.root(), "bin")
	h = contractB5NewHarness(t, contractB5OK(`{"action":"created","lineage_id":"L","state":"reviewing"}`))
	got, err = resolveAtomicStartConsentAt(h.run, other, status, relay)
	if err != nil || got.Stdout != `{"action":"created","lineage_id":"L","state":"reviewing"}` {
		t.Fatalf("granted = %+v, %v", got, err)
	}
	// The first granted choice wins, run as printed in cwd.
	contractB5EqualCalls(t, h, contractB5Argv("review", "start", "--consent=granted", "--first"))
	if h.cwdOf(t, 1) != other {
		t.Fatalf("grant ran in %s", h.cwdOf(t, 1))
	}
	h = contractB5NewHarness(t, contractB5Reply{code: 3, stderr: "no"})
	_, err = resolveAtomicStartConsentAt(h.run, h.repo(), status, relay)
	contractB5WantErr(t, err, "emitted START consent grant exited 3: no")

	_, err = resolveAtomicStartConsentAt(h.run, h.repo(), status, Observation{Stdout: `{"action":"declined"}`})
	contractB5WantErr(t, err, `printed START action = "declined", want created or consent_required`)
	_, err = resolveAtomicStartConsentAt(h.run, h.repo(), status, Observation{Stdout: "x"})
	contractB5WantErr(t, err, "parse printed START response: invalid character 'x' looking for beginning of value")
	_, err = resolveAtomicStartConsentAt(h.run, h.repo(), statusEnvelope{TargetIdentity: "sha256:other"}, relay)
	contractB5WantErrPrefix(t, err, "START consent did not bind the selectorless target: {Action:consent_required TargetIdentity:sha256:t ")
	_, err = resolveAtomicStartConsentAt(h.run, h.repo(), status, Observation{Stdout: `{"action":"consent_required","target_identity":"sha256:t","choices":[{"answer":"granted","invocation":"lsh status"}]}`})
	contractB5WantErr(t, err, `invalid emitted review invocation "lsh status"`)
}

// contractB5StartStatus is a selectorless STATUS offering a runnable START.
func contractB5StartStatus(t *testing.T, lineage string, extra ...map[string]any) string {
	t.Helper()
	arguments := append([]map[string]any{contractB5Arg("lineage", lineage)}, extra...)
	return contractB5ExecuteStatus(t, "review.start", "lsh review start --lineage "+lineage+" --consent=relay", map[string]any{"target_identity": "sha256:t"}, arguments...)
}

func contractB5Created(lineage string) contractB5Reply {
	return contractB5OK(`{"action":"created","lineage_id":"` + lineage + `","state":"reviewing"}`)
}

func TestContractB5StartAtomicTransactionFromSelectorlessStatus(t *testing.T) {
	consent := `{"action":"consent_required","target_identity":"sha256:t","choices":[{"answer":"granted","invocation":"lsh review start --lineage atomic-1 --consent=granted"}]}`
	h := contractB5NewHarness(t, contractB5OK(contractB5StartStatus(t, "atomic-1")), contractB5OK(consent), contractB5Created("atomic-1"))
	other := filepath.Join(h.root(), "bin")
	lineage, err := startAtomicTransactionFromSelectorlessStatusAt(h.run, other, "", "unrelated")
	if err != nil || lineage != "atomic-1" {
		t.Fatalf("lineage = %q, %v", lineage, err)
	}
	contractB5EqualCalls(t, h,
		contractB5Argv("review", "status", "--contract", reviewContractV2, "--next-transition", "--cwd", other),
		contractB5Argv("review", "start", "--lineage", "atomic-1", "--consent=relay"),
		contractB5Argv("review", "start", "--lineage", "atomic-1", "--consent=granted"))
	for n := 1; n <= 3; n++ {
		if h.cwdOf(t, n) != other {
			t.Fatalf("start %d ran in %s", n, h.cwdOf(t, n))
		}
	}
	h = contractB5NewHarness(t, contractB5OK(contractB5StartStatus(t, "atomic-2")), contractB5Created("atomic-2"))
	if lineage, err := startAtomicTransactionFromSelectorlessStatus(h.run); err != nil || lineage != "atomic-2" || len(h.calls()) != 2 || h.cwdOf(t, 1) != h.repo() {
		t.Fatalf("direct create = %q, %v, %q", lineage, err, h.calls())
	}

	cases := []struct {
		name    string
		replies []contractB5Reply
		want    string
		prefix  bool
	}{
		{"not execute", []contractB5Reply{contractB5OK(`{"next_transition":{"kind":"stop"}}`)}, "selectorless STATUS = {Kind:stop ", true},
		{"no lineage", []contractB5Reply{contractB5OK(contractB5ExecuteStatus(t, "review.start", "lsh review start", nil))}, "selectorless STATUS = {Kind:execute ", true},
		{"active authority", []contractB5Reply{contractB5OK(strings.Replace(contractB5StartStatus(t, "atomic-1"), `"target_identity"`, `"authority":{"lineage_id":"x","state":"reviewing","revision":"r"},"target_identity"`, 1))},
			"selectorless STATUS reused active authority instead of deriving a fresh compact transaction: {LineageID:x State:reviewing Revision:r}", false},
		{"forbidden", []contractB5Reply{contractB5OK(contractB5StartStatus(t, "sibling"))}, `selectorless STATUS reused forbidden lineage "sibling": authority={LineageID: State: Revision:} transition={Kind:execute `, true},
		{"untracked inventory", []contractB5Reply{contractB5OK(contractB5StartStatus(t, "atomic-1", contractB5Arg("intended-untracked", "x")))}, "selectorless STATUS unexpectedly reused untracked selection inventory: [", true},
		{"start refused", []contractB5Reply{contractB5OK(contractB5StartStatus(t, "atomic-1")), {code: 2, stderr: "no"}}, "printed selectorless START exited 2: no", false},
		{"wrong lineage", []contractB5Reply{contractB5OK(contractB5StartStatus(t, "atomic-1")), contractB5Created("atomic-9")}, "atomic START = {Action:created LineageID:atomic-9 ", true},
		{"status refused", []contractB5Reply{{code: 1, stderr: "x"}}, "atomic STATUS exited 1: x", false},
	}
	for _, c := range cases {
		h := contractB5NewHarness(t, c.replies...)
		_, err := startAtomicTransactionFromSelectorlessStatus(h.run, "sibling")
		if c.prefix {
			contractB5WantErrPrefix(t, err, c.want)
		} else {
			contractB5WantErr(t, err, c.want)
		}
	}
}

func TestContractB5ProveCurrentStatusAndStartIgnoreSiblingWorktree(t *testing.T) {
	h := contractB5NewHarness(t)
	contractB5WantErr(t, proveCurrentStatusAndStartIgnoreSiblingWorktree(h.run), "atomic sibling worktree fixture did not record its path")

	h = contractB5NewHarness(t,
		contractB5OK(contractB5StartStatus(t, "sibling-1")), contractB5Created("sibling-1"),
		contractB5OK(contractB5StartStatus(t, "current-1")), contractB5Created("current-1"),
		contractB5OK(`{"authority":{"lineage_id":"current-1","state":"reviewing"}}`))
	linked := filepath.Join(h.root(), "bin")
	h.run.sandbox.Scratch["atomic-sibling-worktree"] = linked
	if err := proveCurrentStatusAndStartIgnoreSiblingWorktree(h.run); err != nil {
		t.Fatal(err)
	}
	contractB5EqualCalls(t, h,
		contractB5Argv("review", "status", "--contract", reviewContractV2, "--next-transition", "--cwd", linked),
		contractB5Argv("review", "start", "--lineage", "sibling-1", "--consent=relay"),
		contractB5Argv("review", "status", "--contract", reviewContractV2, "--next-transition", "--cwd", h.repo()),
		contractB5Argv("review", "start", "--lineage", "current-1", "--consent=relay"),
		contractB5Argv("review", "status", "--contract", reviewContractV2, "--next-transition", "--cwd", h.repo(), "--lineage", "current-1"))
	if h.cwdOf(t, 2) != linked || h.cwdOf(t, 4) != h.repo() || h.run.sandbox.Scratch[atomicSiblingBindingKey] != "sibling-1" {
		t.Fatalf("cwds %s %s, scratch %q", h.cwdOf(t, 2), h.cwdOf(t, 4), h.run.sandbox.Scratch)
	}

	h = contractB5NewHarness(t, contractB5Reply{code: 1, stderr: "x"})
	h.run.sandbox.Scratch["atomic-sibling-worktree"] = linked
	contractB5WantErr(t, proveCurrentStatusAndStartIgnoreSiblingWorktree(h.run), "start sibling transaction from its selectorless STATUS: atomic STATUS exited 1: x")
	h = contractB5NewHarness(t, contractB5OK(contractB5StartStatus(t, "same")), contractB5Created("same"), contractB5OK(contractB5StartStatus(t, "same")))
	h.run.sandbox.Scratch["atomic-sibling-worktree"] = linked
	contractB5WantErrPrefix(t, proveCurrentStatusAndStartIgnoreSiblingWorktree(h.run), `start current worktree from its selectorless STATUS: selectorless STATUS reused forbidden lineage "same": `)
	h = contractB5NewHarness(t,
		contractB5OK(contractB5StartStatus(t, "sibling-1")), contractB5Created("sibling-1"),
		contractB5OK(contractB5StartStatus(t, "current-1")), contractB5Created("current-1"),
		contractB5OK(`{"authority":{"lineage_id":"sibling-1","state":"reviewing","revision":"r"}}`))
	h.run.sandbox.Scratch["atomic-sibling-worktree"] = linked
	contractB5WantErr(t, proveCurrentStatusAndStartIgnoreSiblingWorktree(h.run),
		"explicit current-worktree STATUS = authority={LineageID:sibling-1 State:reviewing Revision:r}, want independent current reviewing transaction")
}

var contractB5Lenses = []string{"review-risk", "review-resilience", "review-readability", "review-reliability"}

func TestContractB5CaptureAtomicReviewerSlots(t *testing.T) {
	replies := []contractB5Reply{}
	for index, lens := range contractB5Lenses {
		order := strconv.Itoa(index)
		replies = append(replies,
			contractB5OK(contractB5CollectStatus(t, "L", "reviewing", "reviewer_results_required", contractB5ReviewerInput("L", lens, order))),
			contractB5OK(`{"capture":`+order+`}`))
	}
	h := contractB5NewHarness(t, replies...)
	var terminal Observation
	var lenses []string
	err := captureAtomicReviewerSlotsWithTerminalVerifier(h.run, "L", true, func(observation Observation, captured []string) error {
		terminal, lenses = observation, captured
		return errors.New("verifier verdict")
	})
	contractB5WantErr(t, err, "verifier verdict")
	if terminal.Stdout != `{"capture":3}` || !reflect.DeepEqual(lenses, contractB5Lenses) {
		t.Fatalf("verifier got %q and %q", terminal.Stdout, lenses)
	}
	want := [][]string{}
	for index, lens := range contractB5Lenses {
		order := strconv.Itoa(index)
		want = append(want, contractB5Argv("review", "status", "--contract", reviewContractV2, "--next-transition", "--cwd", h.repo(), "--lineage", "L"),
			contractB5CaptureArgv(h, "L", lens, order, "atomic-reviewer-"+order+".json"))
	}
	contractB5EqualCalls(t, h, want...)
	if !reflect.DeepEqual(h.modelRuns(), []bool{false, true, false, true, false, true, false, true}) {
		t.Fatalf("model runs = %v", h.modelRuns())
	}
	if got := contractB5ReadFile(t, filepath.Join(h.root(), "atomic-reviewer-0.json")); got != contractB5FindingPayload {
		t.Fatalf("first payload = %s", got)
	}
	synthesized, err := synthesizeReviewerResult("sha256:subject-1", []string{"candidate.go"})
	if err != nil {
		t.Fatal(err)
	}
	if got := contractB5ReadFile(t, filepath.Join(h.root(), "atomic-reviewer-1.json")); got != string(synthesized) {
		t.Fatalf("second payload = %s", got)
	}
	// Without a finding and without a verifier: synthesized only, nil.
	h = contractB5NewHarness(t, replies...)
	if err := captureAtomicReviewerSlotsWithTerminalVerifier(h.run, "L", false, nil); err != nil {
		t.Fatal(err)
	}
	if got := contractB5ReadFile(t, filepath.Join(h.root(), "atomic-reviewer-0.json")); !strings.Contains(got, `"findings":[]`) {
		t.Fatalf("first payload without a finding = %s", got)
	}

	h = contractB5NewHarness(t, contractB5OK(`{"next_transition":{"kind":"collect","reason_code":"other"}}`))
	contractB5WantErrPrefix(t, captureAtomicReviewerSlotsWithTerminalVerifier(h.run, "L", false, nil), "atomic capture 0 STATUS = {Kind:collect ReasonCode:other ")
	h = contractB5NewHarness(t, contractB5OK(contractB5CollectStatus(t, "M", "reviewing", "reviewer_results_required", contractB5ReviewerInput("M", "a", "0"))))
	contractB5WantErrPrefix(t, captureAtomicReviewerSlotsWithTerminalVerifier(h.run, "L", false, nil), "atomic capture 0 binding = {Name:reviewer_result ")
	h = contractB5NewHarness(t, replies[0], contractB5Reply{code: 1, stderr: "refused"})
	contractB5WantErr(t, captureAtomicReviewerSlotsWithTerminalVerifier(h.run, "L", false, nil), "capture atomic reviewer slot 0: refused")
}

func contractB5LastCaptureClosure(t *testing.T, lenses ...string) string {
	t.Helper()
	results := []any{}
	for _, lens := range lenses {
		results = append(results, map[string]any{"lens": lens, "findings": []any{},
			"evidence": []string{"inspected the complete frozen candidate scope named by the capture binding"}, "result_hash": "sha256:" + strings.Repeat("a", 64)})
	}
	return contractB5JSON(t, map[string]any{"schema": "lsh.review-last-event-closure/v1", "state": "approved", "acknowledgement": map[string]any{"token": "t"}, "reviewer_results": results})
}

func TestContractB5RequireAtomicLastCaptureReviewerResults(t *testing.T) {
	good := contractB5LastCaptureClosure(t, contractB5Lenses...)
	if err := requireAtomicLastCaptureReviewerResults(Observation{Stdout: good}, contractB5Lenses); err != nil {
		t.Fatal(err)
	}
	// A null acknowledgement still counts as present.
	if err := requireAtomicLastCaptureReviewerResults(Observation{Stdout: strings.Replace(good, `{"token":"t"}`, `null`, 1)}, contractB5Lenses); err != nil {
		t.Fatalf("null acknowledgement: %v", err)
	}
	for _, broken := range []string{
		strings.Replace(good, `"approved"`, `"reviewing"`, 1),
		strings.Replace(good, `"lsh.review-last-event-closure/v1"`, `"other"`, 1),
		strings.Replace(good, `"acknowledgement":{"token":"t"},`, ``, 1),
		contractB5LastCaptureClosure(t, contractB5Lenses[:3]...),
	} {
		contractB5WantErrPrefix(t, requireAtomicLastCaptureReviewerResults(Observation{Stdout: broken}, contractB5Lenses), "final reviewer capture closure = ")
	}
	contractB5WantErrPrefix(t, requireAtomicLastCaptureReviewerResults(Observation{Stdout: good}, contractB5Lenses[:3]), "final reviewer capture closure = ")
	swapped := []string{contractB5Lenses[0], contractB5Lenses[2], contractB5Lenses[1], contractB5Lenses[3]}
	contractB5WantErrPrefix(t, requireAtomicLastCaptureReviewerResults(Observation{Stdout: good}, swapped), "final reviewer result 1 = {Lens:review-resilience ")
	contractB5WantErrPrefix(t, requireAtomicLastCaptureReviewerResults(Observation{Stdout: contractB5LastCaptureClosure(t, swapped...)}, contractB5Lenses), "final reviewer result 1 = ")
	contractB5WantErrPrefix(t, requireAtomicLastCaptureReviewerResults(Observation{Stdout: strings.Replace(good, strings.Repeat("a", 64), strings.Repeat("a", 63), 1)}, contractB5Lenses), "final reviewer result 0 = ")
	contractB5WantErrPrefix(t, requireAtomicLastCaptureReviewerResults(Observation{Stdout: strings.Replace(good, `"findings":[]`, `"findings":[{}]`, 1)}, contractB5Lenses), "final reviewer result 0 = ")
	contractB5WantErr(t, requireAtomicLastCaptureReviewerResults(Observation{Stdout: ""}, nil), "decode final reviewer capture closure: unexpected end of JSON input")
}

// contractB5AckStatus is a pending-acknowledgement STATUS for lineage L.
func contractB5AckStatus(t *testing.T, token string) string {
	t.Helper()
	return contractB5ExecuteStatus(t, "review.acknowledge-approved",
		"lsh review acknowledge-approved --cwd=/R --lineage=L --target=sha256:t --expected-revision=rev-a --token="+token,
		map[string]any{"authority": map[string]any{"lineage_id": "L", "state": "approved", "revision": "rev-a"}, "target_identity": "sha256:t",
			"next_transition": map[string]any{"kind": "execute", "reason_code": "approved_acknowledgement_required", "execute": map[string]any{
				"operation": "review.acknowledge-approved",
				"command":   "lsh review acknowledge-approved --cwd=/R --lineage=L --target=sha256:t --expected-revision=rev-a --token=" + token,
				"arguments": []any{contractB5Arg("cwd", "/R"), contractB5Arg("lineage", "L"), contractB5Arg("target", "sha256:t"),
					contractB5Arg("expected-revision", "rev-a"), contractB5Arg("token", token)},
			}}})
}

func TestContractB5CaptureExactSelectedReviewerSlots(t *testing.T) {
	slot := contractB5CollectStatus(t, "L", "reviewing", "reviewer_results_required", contractB5ReviewerInput("L", "review-risk", "0"))
	token := strings.Repeat("a", 64)
	h := contractB5NewHarness(t, contractB5OK(slot), contractB5OK(slot), contractB5OK(`{"state":"approved"}`), contractB5OK(contractB5AckStatus(t, token)))
	if err := captureExactSelectedReviewerSlots(h.run, "L", false); err != nil {
		t.Fatal(err)
	}
	status := contractB5Argv("review", "status", "--contract", reviewContractV2, "--next-transition", "--cwd", h.repo(), "--lineage", "L")
	contractB5EqualCalls(t, h, status, status, contractB5CaptureArgv(h, "L", "review-risk", "0", "exact-selected-reviewer-0.json"), status)
	if !reflect.DeepEqual(h.modelRuns(), []bool{false, false, true, false}) {
		t.Fatalf("model runs = %v", h.modelRuns())
	}

	// With a finding, the last capture must continue into the correction plan.
	plan := contractB5PlanStatus("L")
	h = contractB5NewHarness(t, contractB5OK(slot), contractB5OK(slot), contractB5OK(contractB5Closure("L", "correction_required")), contractB5OK(plan))
	if err := captureExactSelectedReviewerSlots(h.run, "L", true); err != nil {
		t.Fatal(err)
	}
	if got := contractB5ReadFile(t, filepath.Join(h.root(), "exact-selected-reviewer-0.json")); got != contractB5FindingPayload {
		t.Fatalf("finding payload = %s", got)
	}
	if h.run.sandbox.Scratch[correctionPlanStatusContinuationKeyPrefix+"L"] != plan {
		t.Fatal("correction STATUS was not carried")
	}
	h = contractB5NewHarness(t, contractB5OK(slot), contractB5OK(slot), contractB5OK(`{"state":"approved"}`))
	contractB5WantErr(t, captureExactSelectedReviewerSlots(h.run, "L", true), "final selected reviewer capture did not carry correction status continuation")
	h = contractB5NewHarness(t, contractB5OK(slot), contractB5OK(slot), contractB5OK(contractB5Closure("L", "correction_required")),
		contractB5OK(strings.Replace(plan, `"review.capture-correction-plan"`, `"other"`, 1)))
	contractB5WantErrPrefix(t, captureExactSelectedReviewerSlots(h.run, "L", true), "full selected lens set did not advance to its correction-plan capture: authority=")

	// Two selected slots: the remaining slot can never match both its index
	// and its original order.
	two := contractB5CollectStatus(t, "L", "reviewing", "reviewer_results_required", contractB5ReviewerInput("L", "review-risk", "0"), contractB5ReviewerInput("L", "review-resilience", "1"))
	for _, c := range []struct {
		remaining string
		want      string
	}{
		{contractB5CollectStatus(t, "L", "reviewing", "reviewer_results_required", contractB5ReviewerInput("L", "review-resilience", "1")), "selected reviewer slots after 1 captures = "},
		{contractB5CollectStatus(t, "L", "reviewing", "reviewer_results_required", contractB5ReviewerInput("L", "review-resilience", "0")), "selected reviewer slot order changed after 1 captures: "},
	} {
		h = contractB5NewHarness(t, contractB5OK(two), contractB5OK(two), contractB5OK(`{"state":"reviewing"}`), contractB5OK(c.remaining))
		contractB5WantErrPrefix(t, captureExactSelectedReviewerSlots(h.run, "L", false), c.want)
	}

	// Initial and per-slot validation.
	h = contractB5NewHarness(t, contractB5OK(strings.Replace(slot, `"reviewing"`, `"approved"`, 1)))
	contractB5WantErrPrefix(t, captureExactSelectedReviewerSlots(h.run, "L", false), "exact active STATUS = authority={LineageID:L State:approved Revision:rev-1} transition=")
	h = contractB5NewHarness(t, contractB5OK(strings.Replace(slot, `"review.capture-result"`, `"review.other"`, 1)))
	contractB5WantErrPrefix(t, captureExactSelectedReviewerSlots(h.run, "L", false), "selected reviewer slot 0 = {Name:reviewer_result CaptureOperation:review.other ")
	h = contractB5NewHarness(t, contractB5OK(slot), contractB5OK(slot), contractB5Reply{code: 1, stderr: "refused"})
	contractB5WantErr(t, captureExactSelectedReviewerSlots(h.run, "L", false), "capture selected reviewer slot 0: refused")
	h = contractB5NewHarness(t, contractB5OK(slot), contractB5OK(slot), contractB5OK(`{}`), contractB5OK(`{"authority":{"lineage_id":"L","state":"approved"},"next_transition":{"kind":"stop"}}`))
	contractB5WantErrPrefix(t, captureExactSelectedReviewerSlots(h.run, "L", false), "clean full selected lens set did not expose pending acknowledgement: authority=")
}

func TestContractB5RequireAtomicLineageAcknowledged(t *testing.T) {
	ones := strings.Repeat("1", 64)
	zeros := strings.Repeat("0", 64)
	inventory := `{"entries":[{"lineage_id":"other"}]}`
	for _, c := range []struct{ token, wrong string }{{ones, zeros}, {zeros, ones}} {
		pending := contractB5AckStatus(t, c.token)
		h := contractB5NewHarness(t, contractB5OK(pending), contractB5OK(pending), contractB5Reply{code: 1},
			contractB5OK(pending), contractB5OK("{}"), contractB5Reply{code: 1}, contractB5OK(inventory))
		if err := requireAtomicLineageAcknowledged(h.run, "L", "--base-ref", "B"); err != nil {
			t.Fatal(err)
		}
		status := contractB5Argv("review", "status", "--contract", reviewContractV2, "--next-transition", "--cwd", h.repo(), "--lineage", "L", "--base-ref", "B")
		ack := contractB5Argv("review", "acknowledge-approved", "--cwd=/R", "--lineage=L", "--target=sha256:t", "--expected-revision=rev-a", "--token="+c.token)
		contractB5EqualCalls(t, h, status, status,
			contractB5Argv("review", "acknowledge-approved", "--cwd=/R", "--lineage=L", "--target=sha256:t", "--expected-revision=rev-a", "--token="+c.wrong),
			status, ack, ack, contractB5Argv("review", "status", "--cwd", h.repo()))
	}

	pending := contractB5AckStatus(t, ones)
	run := func(replies ...contractB5Reply) error {
		h := contractB5NewHarness(t, replies...)
		return requireAtomicLineageAcknowledged(h.run, "L")
	}
	contractB5WantErr(t, run(contractB5OK(pending), contractB5OK(pending), contractB5OK("accepted")), "wrong acknowledgement binding unexpectedly succeeded: accepted")
	contractB5WantErrPrefix(t, run(contractB5OK(pending), contractB5OK(pending), contractB5Reply{code: 1}, contractB5OK(contractB5AckStatus(t, zeros))),
		"wrong acknowledgement mutated the pending continuation: restarted acknowledgement = authority=")
	contractB5WantErr(t, run(contractB5OK(pending), contractB5OK(pending), contractB5Reply{code: 1}, contractB5OK(pending), contractB5Reply{code: 1, stderr: "denied"}), "exact acknowledgement failed: denied")
	contractB5WantErr(t, run(contractB5OK(pending), contractB5OK(pending), contractB5Reply{code: 1}, contractB5OK(pending), contractB5OK(""), contractB5OK("again")),
		"replayed acknowledgement unexpectedly succeeded: again")
	contractB5WantErr(t, run(contractB5OK(pending), contractB5OK(pending), contractB5Reply{code: 1}, contractB5OK(pending), contractB5OK(""), contractB5Reply{code: 1},
		contractB5Reply{code: 1, stdout: `{"entries":[{"lineage_id":"L","state":"approved"}]}`}),
		`acknowledged lineage "L" remained durable: {LineageID:L State:approved Revision: SnapshotIdentity: DiscardedWork:{CapturedLensResults:[] FindingsPresent:false EvidenceRecordsPresent:false}}`)
	contractB5WantErr(t, run(contractB5OK(pending), contractB5OK(pending), contractB5Reply{code: 1}, contractB5OK(pending), contractB5OK(""), contractB5Reply{code: 1}, contractB5OK("")),
		"parse acknowledged lineage inventory: unexpected end of JSON input")
	contractB5WantErrPrefix(t, run(contractB5OK(strings.Replace(pending, `"approved_acknowledgement_required"`, `"other"`, 1))), "pending approved STATUS = authority={LineageID:L State:approved Revision:rev-a} transition=")
	contractB5WantErrPrefix(t, run(contractB5OK(pending), contractB5OK(strings.Replace(pending, `"rev-a"`, `"rev-b"`, 1))), "restarted acknowledgement = authority={LineageID:L State:approved Revision:rev-b} ")
}

func TestContractB5AcknowledgementTokens(t *testing.T) {
	var status statusEnvelope
	if err := json.Unmarshal([]byte(contractB5AckStatus(t, strings.Repeat("a", 64))), &status); err != nil {
		t.Fatal(err)
	}
	tokens, err := atomicAcknowledgementTokens(status, "L")
	if err != nil || !reflect.DeepEqual(tokens, contractB5Argv("--cwd=/R", "--lineage=L", "--target=sha256:t", "--expected-revision=rev-a", "--token="+strings.Repeat("a", 64))) {
		t.Fatalf("tokens = %q, %v", tokens, err)
	}
	_, err = atomicAcknowledgementTokens(status, "M")
	contractB5WantErrPrefix(t, err, "acknowledgement binding does not match pending authority: authority={LineageID:L State:approved Revision:rev-a} target=\"sha256:t\" execute=")

	short := status
	short.NextTransition.Execute.Arguments = status.NextTransition.Execute.Arguments[:4]
	_, err = atomicAcknowledgementTokens(short, "L")
	contractB5WantErr(t, err, "acknowledgement arguments = [{cwd /R --cwd=/R} {lineage L --lineage=L} {target sha256:t --target=sha256:t} {expected-revision rev-a --expected-revision=rev-a}], want five ordered values")

	var swapped statusEnvelope
	if err := json.Unmarshal([]byte(contractB5AckStatus(t, strings.Repeat("a", 64))), &swapped); err != nil {
		t.Fatal(err)
	}
	arguments := swapped.NextTransition.Execute.Arguments
	arguments[1], arguments[2] = arguments[2], arguments[1]
	_, err = atomicAcknowledgementTokens(swapped, "L")
	contractB5WantErr(t, err, `acknowledgement argument 1 = {Name:target Value:sha256:t Token:--target=sha256:t}, want "lineage"`)

	var shortToken statusEnvelope
	if err := json.Unmarshal([]byte(contractB5AckStatus(t, strings.Repeat("a", 63))), &shortToken); err != nil {
		t.Fatal(err)
	}
	_, err = atomicAcknowledgementTokens(shortToken, "L")
	contractB5WantErrPrefix(t, err, "acknowledgement binding does not match pending authority: ")

	// sameAtomicAcknowledgement compares authority, transition and each argument.
	if err := sameAtomicAcknowledgement(status, status); err != nil {
		t.Fatal(err)
	}
	changed := status
	changed.NextTransition.Execute.Arguments = append([]struct {
		Name  string `json:"name"`
		Value string `json:"value"`
		Token string `json:"token"`
	}{}, status.NextTransition.Execute.Arguments...)
	changed.NextTransition.Execute.Arguments[2].Value = "x"
	contractB5WantErr(t, sameAtomicAcknowledgement(status, changed),
		"restarted acknowledgement argument 2 = {Name:target Value:x Token:--target=sha256:t}, want {Name:target Value:sha256:t Token:--target=sha256:t}")
	command := status
	command.NextTransition.Execute.Command = "lsh review other"
	contractB5WantErrPrefix(t, sameAtomicAcknowledgement(status, command), "restarted acknowledgement = authority={LineageID:L State:approved Revision:rev-a} transition={Kind:execute ")
}
