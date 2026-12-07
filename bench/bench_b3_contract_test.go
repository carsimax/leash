package main

// Contract tests for bench unit B3 (spec: docs/specs/go/bench-b3.md):
// the corpus assembly, the core, transition and compatibility journeys,
// the axis seam and the shared status, capture and printed-command helpers.
// Product invocations run against a scripted shell stand-in, so no lsh
// binary is needed; fixtures run real git in a fresh sandbox.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// ---------------------------------------------------------------------------
// Scripted product stand-in
// ---------------------------------------------------------------------------

type contractB3Reply struct {
	stdout, stderr string
	code           int
}

type contractB3Harness struct {
	run *journeyRun
	bin string
}

// contractB3NewHarness builds a journeyRun whose binary is a shell script that
// answers the n-th invocation with replies[n-1] and records its working
// directory. An unscripted invocation exits 97 with "unscripted" on stderr.
func contractB3NewHarness(t *testing.T, replies ...contractB3Reply) *contractB3Harness {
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
		"cat \"$d/out-$n\"\ncat \"$d/err-$n\" >&2\nexit $(cat \"$d/code-$n\")\n"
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
	return &contractB3Harness{run: &journeyRun{sandbox: sandbox, accumulator: newAccumulator()}, bin: bin}
}

// calls returns the argv of every counted invocation, in order.
func (h *contractB3Harness) calls() [][]string {
	out := [][]string{}
	for _, record := range h.run.accumulator.records {
		out = append(out, record.Args)
	}
	return out
}

func (h *contractB3Harness) modelRuns() []bool {
	out := []bool{}
	for _, record := range h.run.accumulator.records {
		out = append(out, record.ModelRun)
	}
	return out
}

// invocations counts every process start, counted or not.
func (h *contractB3Harness) invocations(t *testing.T) int {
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

func (h *contractB3Harness) cwd(t *testing.T, n int) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(h.bin, "cwd-"+strconv.Itoa(n)))
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(raw))
}

func contractB3RealPath(t *testing.T, path string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

func contractB3Argv(parts ...string) []string { return parts }

func contractB3EqualCalls(t *testing.T, h *contractB3Harness, want ...[]string) {
	t.Helper()
	got := h.calls()
	if len(want) == 0 {
		want = [][]string{}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("invocations:\n got %q\nwant %q", got, want)
	}
}

func contractB3ErrText(err error) string {
	if err == nil {
		return "<nil>"
	}
	return err.Error()
}

func contractB3WantErr(t *testing.T, err error, want string) {
	t.Helper()
	if got := contractB3ErrText(err); got != want {
		t.Fatalf("error:\n got %q\nwant %q", got, want)
	}
}

func contractB3ReadFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// Status envelopes used by the drive loops.
func contractB3CollectStatus(name, hash string, args map[string]string, paths []string) string {
	arguments := []map[string]string{}
	for _, key := range []string{"lineage", "target", "expected-revision", "lens", "order"} {
		if value, ok := args[key]; ok {
			arguments = append(arguments, map[string]string{"name": key, "value": value, "token": "--" + key + "=" + value})
		}
	}
	envelope := map[string]any{
		"schema":     "lsh.review-integration/v2",
		"authority":  map[string]string{"lineage_id": args["lineage"], "state": "reviewing", "revision": args["expected-revision"]},
		"projection": map[string]any{"paths": paths},
		"next_transition": map[string]any{
			"kind": "collect", "reason_code": "reviewer_results_required",
			"collect": map[string]any{"inputs": []any{map[string]any{
				"name": name, "capture_operation": "review.capture-result", "arguments": arguments,
				"artifact_subject": map[string]string{"subject_hash": hash},
			}}},
		},
	}
	raw, _ := json.Marshal(envelope)
	return string(raw) + "\n"
}

func contractB3Slot(lens, order string) map[string]string {
	return map[string]string{"lineage": "lin-1", "target": "tgt-1", "expected-revision": "rev-1", "lens": lens, "order": order}
}

const contractB3ExecuteStatus = `{"next_transition":{"kind":"execute","execute":{"operation":"review.finalize","command":"lsh review finalize --lineage='lin 1' --captured-results=true"}}}`
const contractB3DoneStatus = `{"next_transition":{"kind":"execute","execute":{"operation":"review.validate","command":"lsh review validate --gate pre-commit"}}}`

// ---------------------------------------------------------------------------
// Constants and capability declarations
// ---------------------------------------------------------------------------

func TestContractB3Constants(t *testing.T) {
	if rejectedRecaptureLineage != "rejected-capture-recapture" ||
		correctionPlanStatusContinuationKeyPrefix != "last-event-correction-plan-status:" ||
		compatibilityAxis != "compatibility" || transitionAxis != "transition" {
		t.Fatal("B3 constants changed")
	}
}

func TestContractB3Capabilities(t *testing.T) {
	cases := []struct {
		name string
		got  *Capability
		verb string
		flag string
	}{
		{"statusCapability", statusCapability, "review status", "--next-transition --contract --cwd"},
		{"captureResultCapability", captureResultCapability, "review capture-result", "--lineage --target --expected-revision --lens --order --input"},
		{"captureEvidenceCapability", captureEvidenceCapability, "review capture-evidence", "--lineage --target --expected-revision --input"},
		{"startCapability", startCapability, "review start", "--cwd"},
		{"startParseRefusalCapability", startParseRefusalCapability, "review start", "--cwd --contract --committed-only"},
		{"finalizeParseRefusalCapability", finalizeParseRefusalCapability, "review finalize", "--cwd --contract --captured-results"},
		{"finalizeCapability", finalizeCapability, "review finalize", "--cwd"},
		{"finalizeResultsCapability", finalizeResultsCapability, "review finalize", "--cwd --captured-results"},
		{"finalizeEvidenceCapability", finalizeEvidenceCapability, "review finalize", "--cwd --captured-evidence"},
		{"validateCapability", validateCapability, "review validate", "--cwd --gate"},
		{"validateBaseRefCapability", validateBaseRefCapability, "review validate", "--cwd --gate --base-ref --lineage"},
		{"modeCapability", modeCapability, "review mode", "--cwd --json"},
		{"abandonCapability", abandonCapability, "review abandon", "--lineage --expected-revision --reason --actor --maintainer-authorization"},
	}
	for _, c := range cases {
		if c.got == nil || strings.Join(c.got.Verb, " ") != c.verb || strings.Join(c.got.Flags, " ") != c.flag || c.got.Probe != nil {
			t.Errorf("%s = %+v, want verb %q flags %q", c.name, c.got, c.verb, c.flag)
		}
	}
}

// ---------------------------------------------------------------------------
// Corpus assembly and review declarations
// ---------------------------------------------------------------------------

var contractB3LiveCorpus = []string{
	"j05-gate-without-any-review opted-in",
	"j10-invalid-flag-combination opted-in",
	"j12-rejected-capture-then-recapture opted-in",
	"j13-next-transition-runs-verbatim opted-in",
	"j14-abandon-needs-a-hand-built-token opted-in",
	"j17-bare-repository opted-in",
	"j31-nonsense-mode-value untouched",
	"j34-abandon-then-start-again opted-in",
	"j36-contract-right-name-wrong-version opted-in",
	"j59-current-status-and-start-ignore-sibling-worktree-transaction opted-in",
	"j111-approved-transaction-burns-and-shipped-gates-are-unmanaged opted-in",
	"j72-direct-review-start-refuses-empty-candidate opted-in",
	"j101-zero-path-base-diff-stops-before-start opted-in",
	"j102-status-stops-oversized-lens-context opted-in",
	"j77-capture-result-input-preflight-is-read-only opted-in",
	"j78-lens-finding-id-prefix-discovery opted-in",
	"j89-staged-validation-is-informational-and-unmanaged opted-in",
	"j92-released-compact-history-quarantines-without-compatibility opted-in",
	"j3565-skill-registry-dot-cwd untouched",
	"j104-repository-context-survives-fresh-process opted-in",
	"j105-compiled-provider-capture-retries-same-binding opted-in",
	"j114-last-reviewer-capture-closes-and-burns opted-in",
	"j119-global-review-mode-status-reports-persisted-source untouched",
	"j120-welcome-tui-runs-under-a-real-tty untouched",
	"j122-global-review-mode-from-non-git-cwd untouched",
	"j125-claude-code-stop-hook-reminds-once-per-candidate opted-in",
	"j2995-selector-scoped-historical-disposition-quarantine opted-in",
}

// TestContractB3JourneysOrderAndReviewModes pins Journeys(): the exact order
// (core first, then each contributing file in its fixed sequence, retired
// journeys removed) and the review mode stamped from the declaration map.
func TestContractB3JourneysOrderAndReviewModes(t *testing.T) {
	got := []string{}
	for _, journey := range Journeys() {
		got = append(got, journey.ID+" "+string(journey.Review))
	}
	if !reflect.DeepEqual(got, contractB3LiveCorpus) {
		t.Fatalf("Journeys():\n got %q\nwant %q", got, contractB3LiveCorpus)
	}
	if err := validateCorpus(Journeys()); err != nil {
		t.Fatalf("validateCorpus(Journeys()) = %v", err)
	}
	// Each call builds a fresh corpus.
	first := Journeys()
	first[0].ID = "mutated"
	if Journeys()[0].ID != "j05-gate-without-any-review" {
		t.Fatal("Journeys() shares state between calls")
	}
	// The manifest is the sorted ID list, one per line.
	ids := []string{}
	for _, line := range contractB3LiveCorpus {
		ids = append(ids, strings.Fields(line)[0])
	}
	sort.Strings(ids)
	if manifest := contractB3ReadFile(t, "testdata/journeys.manifest"); manifest != strings.Join(ids, "\n")+"\n" {
		t.Fatalf("testdata/journeys.manifest does not list the sorted live corpus:\n%s", manifest)
	}
}

var contractB3CoreReviewModes = map[string]ReviewPrecondition{
	"j3565-skill-registry-dot-cwd":                                         reviewUntouched,
	"j01-docs-happy-path":                                                  reviewOptedIn,
	"j03-kill-switch":                                                      reviewUntouched,
	"j04-size-does-not-escalate":                                           reviewOptedIn,
	"j05-gate-without-any-review":                                          reviewOptedIn,
	"j06-pre-push-after-publication":                                       reviewOptedIn,
	"j07-disabled-with-stale-receipts":                                     reviewOptedIn,
	"j08-finalize-without-reviewer-results":                                reviewOptedIn,
	"j09-finalize-without-evidence":                                        reviewOptedIn,
	"j10-invalid-flag-combination":                                         reviewOptedIn,
	"j100-pre-push-unqualified-selector-ignores-unreachable-remote":        reviewOptedIn,
	"j101-zero-path-base-diff-stops-before-start":                          reviewOptedIn,
	"j102-status-stops-oversized-lens-context":                             reviewOptedIn,
	"j104-repository-context-survives-fresh-process":                       reviewOptedIn,
	"j105-compiled-provider-capture-retries-same-binding":                  reviewOptedIn,
	"j11-unborn-head":                                                      reviewOptedIn,
	"j111-approved-transaction-burns-and-shipped-gates-are-unmanaged":      reviewOptedIn,
	"j114-last-reviewer-capture-closes-and-burns":                          reviewOptedIn,
	"j12-rejected-capture-then-recapture":                                  reviewOptedIn,
	"j13-next-transition-runs-verbatim":                                    reviewOptedIn,
	"j14-abandon-needs-a-hand-built-token":                                 reviewOptedIn,
	"j15-linked-worktree":                                                  reviewOptedIn,
	"j16-detached-head":                                                    reviewOptedIn,
	"j17-bare-repository":                                                  reviewOptedIn,
	"j18-space-and-non-ascii-path":                                         reviewOptedIn,
	"j19-submodule-gitlink":                                                reviewOptedIn,
	"j20-symlink-candidate":                                                reviewOptedIn,
	"j21-mode-only-change":                                                 reviewOptedIn,
	"j22-pure-rename":                                                      reviewOptedIn,
	"j23-deletion-only":                                                    reviewOptedIn,
	"j24-empty-file":                                                       reviewOptedIn,
	"j25-no-trailing-newline":                                              reviewOptedIn,
	"j26-crlf-content":                                                     reviewOptedIn,
	"j27-merge-in-progress":                                                reviewOptedIn,
	"j28-rebase-in-progress":                                               reviewOptedIn,
	"j29-cherry-pick-in-progress":                                          reviewOptedIn,
	"j30-kill-switch-flipped-mid-review":                                   reviewOptedIn,
	"j31-nonsense-mode-value":                                              reviewUntouched,
	"j32-recovery-of-a-recovery":                                           reviewOptedIn,
	"j33-escalate-then-recover":                                            reviewOptedIn,
	"j34-abandon-then-start-again":                                         reviewOptedIn,
	"j35-correction-budget-exactly-zero":                                   reviewOptedIn,
	"j36-contract-right-name-wrong-version":                                reviewOptedIn,
	"j43-recovery-guard-rails-as-an-operator-meets-them":                   reviewOptedIn,
	"j44-corrected-current-changes-delivery":                               reviewOptedIn,
	"j45-completed-final-verification-retry":                               reviewOptedIn,
	"j46-correction-required-staged-recovery":                              reviewOptedIn,
	"j48-recovered-workspace-preserves-full-candidate-scope":               reviewOptedIn,
	"j50-candidate-decline-denies-generically-then-disabled":               reviewUntouched,
	"j59-current-status-and-start-ignore-sibling-worktree-transaction":     reviewOptedIn,
	"j61-pre-pr-multi-segment-delivery-denies-without-composition":         reviewOptedIn,
	"j65-selectorless-committed-correction-continuation":                   reviewOptedIn,
	"j66-v5-capture-evidence-descriptors-execute":                          reviewOptedIn,
	"j67-v5-capture-evidence-correction-descriptor-executes":               reviewOptedIn,
	"j72-direct-review-start-refuses-empty-candidate":                      reviewOptedIn,
	"j76-scope-changed-four-lens-successor":                                reviewOptedIn,
	"j77-capture-result-input-preflight-is-read-only":                      reviewOptedIn,
	"j78-lens-finding-id-prefix-discovery":                                 reviewOptedIn,
	"j82-reviewed-superset-pre-push-allows-unpublished-subset":             reviewOptedIn,
	"j83-pre-pr-moving-advertised-base-binds-merge-base":                   reviewOptedIn,
	"j85-review-parse-refusals-are-preflight":                              reviewOptedIn,
	"j86-approved-base-diff-local-parent-merge-preserves-approved-receipt": reviewOptedIn,
	"j89-staged-validation-is-informational-and-unmanaged":                 reviewOptedIn,
	"j90-explicit-frozen-reviewing-lineage-resumes-after-drift":            reviewOptedIn,
	"j91-audited-abandon-preplan-over-budget-correction":                   reviewOptedIn,
	"j92-released-compact-history-quarantines-without-compatibility":       reviewOptedIn,
	"j94-escalated-changed-scope-negotiates-recovery":                      reviewOptedIn,
	"j95-targeted-validator-inspects-provider-bound-corrected-tree":        reviewOptedIn,
	"j97-pre-push-preserves-ls-remote-failure":                             reviewOptedIn,
	"j99-issue-2906-finalize-missing-contract":                             reviewOptedIn,
	"j119-global-review-mode-status-reports-persisted-source":              reviewUntouched,
	"j120-welcome-tui-runs-under-a-real-tty":                               reviewUntouched,
	"j122-global-review-mode-from-non-git-cwd":                             reviewUntouched,
	"j125-claude-code-stop-hook-reminds-once-per-candidate":                reviewOptedIn,
	"j2995-selector-scoped-historical-disposition-quarantine":              reviewOptedIn,
}

func TestContractB3ReviewDeclarations(t *testing.T) {
	if !reflect.DeepEqual(coreJourneyReviewModes, contractB3CoreReviewModes) {
		t.Fatalf("coreJourneyReviewModes changed: %d entries", len(coreJourneyReviewModes))
	}
	// The map decides, overriding any inline value; an unlisted ID becomes undeclared.
	stamped := declareCoreJourneyReviewModes([]Journey{
		{ID: "j31-nonsense-mode-value", Review: reviewOptedIn},
		{ID: "j05-gate-without-any-review", Review: reviewUntouched},
		{ID: "unlisted", Review: reviewOptedIn},
	})
	if stamped[0].Review != reviewUntouched || stamped[1].Review != reviewOptedIn || stamped[2].Review != reviewPreconditionUndeclared {
		t.Fatalf("declareCoreJourneyReviewModes = %+v", stamped)
	}
	input := []Journey{{ID: "a", Review: reviewOptedIn}, {ID: "b"}}
	out := declareAxisJourneyReviewMode(input, reviewUntouched)
	if out[0].Review != reviewUntouched || out[1].Review != reviewUntouched || input[0].Review != reviewUntouched {
		t.Fatalf("declareAxisJourneyReviewMode must stamp every journey in place: %+v", out)
	}
}

// ---------------------------------------------------------------------------
// Journey declarations of the unit's own files
// ---------------------------------------------------------------------------

type contractB3JourneyDecl struct {
	ID, Review, Title, Source string
	Steps                     []string
}

// contractB3DescribeSteps renders each step as
// "name | requires verb [flags] | argv for Repo /R, Lineage L | markers".
func contractB3DescribeSteps(journey Journey) []string {
	sandbox := &Sandbox{Repo: "/R", Lineage: "L", Scratch: map[string]string{"compat-base": "B"}}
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
			markers += " fixture"
		}
		if step.After != nil {
			markers += " after"
		}
		if step.Composite != nil {
			markers += " composite"
		}
		if step.AbortOnBlock {
			markers += " abort"
		}
		if step.Skip != nil || step.DeadEnd || step.ByDesign != nil || step.ModelRun || step.Stdin != "" {
			markers += " OTHER"
		}
		out = append(out, fmt.Sprintf("%s | %s | %s |%s", step.Name, requires, args, markers))
	}
	return out
}

var contractB3Declarations = []contractB3JourneyDecl{
	{ID: "j01-docs-happy-path", Review: "opted-in",
		Title:  "Documentation change: review, approve, commit, push gate",
		Source: "guide flow 3 + flow 9 step 2",
		Steps: []string{
			"fixture: repo with remote | - | - | fixture",
			"fixture: stage docs | - | - | fixture",
			"review start | review start [--cwd] | review start --cwd /R | after",
			"review finalize | review finalize [--cwd] | review finalize --cwd /R | after",
			"gate post-apply | review validate [--cwd --gate] | review validate --gate post-apply --cwd /R |",
			"gate pre-commit | review validate [--cwd --gate] | review validate --gate pre-commit --cwd /R |",
			"fixture: commit | - | - | fixture",
			"gate pre-push | review validate [--cwd --gate] | review validate --gate pre-push --cwd /R |",
		}},
	{ID: "j03-kill-switch", Review: "untouched",
		Title:  "Kill switch: disable, start refused, re-enable, review",
		Source: "guide flow 2",
		Steps: []string{
			"fixture: repo | - | - | fixture",
			"mode status | review mode [--cwd --json] | review mode status --json --cwd /R |",
			"mode disable | review mode [--cwd --json] | review mode disable --json --cwd /R |",
			"mode status after disable | review mode [--cwd --json] | review mode status --json --cwd /R |",
			"fixture: stage docs | - | - | fixture",
			"review start while disabled | review start [--cwd] | review start --cwd /R |",
			"mode enable | review mode [--cwd --json] | review mode enable --json --cwd /R |",
			"review start after enable | review start [--cwd] | review start --cwd /R | after",
			"review finalize | review finalize [--cwd] | review finalize --cwd /R |",
		}},
	{ID: "j04-size-does-not-escalate", Review: "opted-in",
		Title:  "#3417: 1200 lines of prose remain low risk and burn their terminal transaction",
		Source: "#3417 atomic review keeps risk selection separate from durable delivery authorization",
		Steps: []string{
			"fixture: repo | - | - | fixture",
			"fixture: stage 1200 lines of docs | - | - | fixture",
			"review start | review start [--cwd] | review start --cwd /R | after",
			"low-risk finalization burns the transaction | review finalize [--cwd] | review finalize --cwd /R | after",
		}},
	{ID: "j05-gate-without-any-review", Review: "opted-in",
		Title:  "#3417: lifecycle validation before review is informational and unmanaged",
		Source: "#3417 removes ordinary-path receipt gates; delivery remains under repository policy",
		Steps: []string{
			"fixture: repo | - | - | fixture",
			"fixture: stage docs | - | - | fixture",
			"pre-commit validation is informational without a review | review validate [--cwd --gate] | review validate --gate pre-commit --cwd /R | after",
		}},
	{ID: "j06-pre-push-after-publication", Review: "opted-in",
		Title:  "Failure path: pre-push after the reviewed commit was already pushed",
		Source: "guide flow 9",
		Steps: []string{
			"fixture: repo with remote | - | - | fixture",
			"fixture: stage docs | - | - | fixture",
			"review start | review start [--cwd] | review start --cwd /R | after",
			"review finalize | review finalize [--cwd] | review finalize --cwd /R |",
			"gate pre-commit | review validate [--cwd --gate] | review validate --gate pre-commit --cwd /R |",
			"fixture: commit | - | - | fixture",
			"gate pre-push before publishing | review validate [--cwd --gate] | review validate --gate pre-push --cwd /R |",
			"fixture: push | - | - | fixture",
			"gate pre-push after publishing | review validate [--cwd --gate] | review validate --gate pre-push --cwd /R | abort",
		}},
	{ID: "j97-pre-push-preserves-ls-remote-failure", Review: "opted-in",
		Title:  "Failure path: pre-push preserves an advertised remote query failure",
		Source: "issue #1890: advertised remote identity and ls-remote failures must not become semantic selector errors",
		Steps: []string{
			"fixture: repo with remote | - | - | fixture",
			"fixture: stage docs | - | - | fixture",
			"review start | review start [--cwd] | review start --cwd /R | after",
			"review finalize | review finalize [--cwd] | review finalize --cwd /R |",
			"gate pre-commit | review validate [--cwd --gate] | review validate --gate pre-commit --cwd /R |",
			"fixture: commit | - | - | fixture",
			"fixture: make origin unavailable | - | - | fixture",
			"gate pre-push preserves ls-remote failure | review validate [--cwd --gate --base-ref --lineage] | review validate --lineage L --gate pre-push --base-ref origin/main --cwd /R | after abort",
		}},
	{ID: "j100-pre-push-unqualified-selector-ignores-unreachable-remote", Review: "opted-in",
		Title:  "Failure path: pre-push selects the valid remote for an unqualified selector",
		Source: "issue #1890: an unqualified advertised branch ignores unrelated remote identity or query failures when exactly one valid match remains",
		Steps: []string{
			"fixture: repo with remote | - | - | fixture",
			"fixture: stage docs | - | - | fixture",
			"review start | review start [--cwd] | review start --cwd /R | after",
			"review finalize | review finalize [--cwd] | review finalize --cwd /R |",
			"gate pre-commit | review validate [--cwd --gate] | review validate --gate pre-commit --cwd /R |",
			"fixture: commit | - | - | fixture",
			"fixture: add unrelated unreachable remote | - | - | fixture",
			"gate pre-push selects valid advertised remote | review validate [--cwd --gate --base-ref --lineage] | review validate --lineage L --gate pre-push --base-ref main --cwd /R | after abort",
		}},
	{ID: "j07-disabled-with-stale-receipts", Review: "opted-in",
		Title:  "Failure path: reviews disabled with two stale receipts present",
		Source: "guide flow 6 + flow 9 step 5",
		Steps: []string{
			"fixture: repo with remote | - | - | fixture",
			"fixture: stage first docs | - | - | fixture",
			"review start (first) | review start [--cwd] | review start --cwd /R |",
			"review finalize (first) | review finalize [--cwd] | review finalize --cwd /R |",
			"fixture: commit first | - | - | fixture",
			"fixture: stage second docs | - | - | fixture",
			"review start (second) | review start [--cwd] | review start --cwd /R |",
			"review finalize (second) | review finalize [--cwd] | review finalize --cwd /R |",
			"fixture: commit second | - | - | fixture",
			"mode disable | review mode [--cwd --json] | review mode disable --json --cwd /R |",
			"fixture: stage third docs | - | - | fixture",
			"fixture: commit third | - | - | fixture",
			"gate pre-push while disabled | review validate [--cwd --gate] | review validate --gate pre-push --cwd /R | abort",
		}},
	{ID: "j08-finalize-without-reviewer-results", Review: "opted-in",
		Title:  "Failure path: finalize a high-risk review with no reviewer results",
		Source: "community failure path",
		Steps: []string{
			"fixture: repo | - | - | fixture",
			"fixture: stage auth code | - | - | fixture",
			"review start | review start [--cwd] | review start --cwd /R | after",
			"finalize with no results | review finalize [--cwd] | review finalize --cwd /R | abort",
		}},
	{ID: "j09-finalize-without-evidence", Review: "opted-in",
		Title:  "Failure path: finalize with results but no captured evidence",
		Source: "guide flow 12",
		Steps: []string{
			"fixture: repo | - | - | fixture",
			"fixture: stage auth code | - | - | fixture",
			"review start | review start [--cwd] | review start --cwd /R | after",
			"capture every lens | review capture-result [--lineage --target --expected-revision --lens --order --input] | - | composite",
			"finalize with captured results | review finalize [--cwd --captured-results] | review finalize --captured-results=true --cwd /R |",
			"finalize without evidence | review finalize [--cwd] | review finalize --cwd /R | abort",
		}},
	{ID: "j10-invalid-flag-combination", Review: "opted-in",
		Title:  "Failure path: staged projection combined with a base ref",
		Source: "guide flow 13",
		Steps: []string{
			"fixture: repo | - | - | fixture",
			"fixture: stage docs | - | - | fixture",
			"start with staged projection and base ref | review start [--projection --base-ref] | review start --projection staged --base-ref HEAD --cwd /R | abort",
		}},
	{ID: "j11-unborn-head", Review: "opted-in",
		Title:  "Failure path: first commit in a repository with no history",
		Source: "guide flow 10",
		Steps: []string{
			"fixture: unborn repo with staged code | - | - | fixture",
			"review start on unborn HEAD | review start [--cwd] | review start --cwd /R | after",
			"capture every lens | review capture-result [--lineage --target --expected-revision --lens --order --input] | - | composite",
			"finalize with captured results | review finalize [--cwd --captured-results] | review finalize --captured-results=true --cwd /R |",
			"capture final evidence | review capture-evidence [--lineage --target --expected-revision --input] | - | composite",
			"finalize with captured evidence | review finalize [--cwd --captured-evidence] | review finalize --captured-evidence=true --cwd /R |",
		}},
	{ID: "j12-rejected-capture-then-recapture", Review: "opted-in",
		Title:  "#3587: an exact active-lineage reviewer result is rejected, then the full selected set recaptures",
		Source: "#2614 under #3587: incomplete inspection coverage refuses on its exact active lineage, then an unordered complete manifest recaptures",
		Steps: []string{
			"fixture: repo | - | - | fixture",
			"fixture: stage ordinary code | - | - | fixture",
			"review start with an exact active lineage | review start [--cwd --lineage] | review start --lineage rejected-capture-recapture --cwd /R | after",
			"exact active-lineage rejected capture then full selected-set recapture | review capture-result [--lineage --target --expected-revision --lens --order --input] | - | composite",
			"the final accepted capture exposes acknowledgement before the exact active-lineage transaction burns | review status [--next-transition --contract --cwd] | - | composite",
		}},
	{ID: "j13-next-transition-runs-verbatim", Review: "opted-in",
		Title:  "Agent path: the printed transition executes exactly as printed",
		Source: "guide flow 11",
		Steps: []string{
			"fixture: repo | - | - | fixture",
			"fixture: stage auth code | - | - | fixture",
			"review start | review start [--cwd] | review start --cwd /R | after",
			"capture every lens | review capture-result [--lineage --target --expected-revision --lens --order --input] | - | composite",
			"run the printed transition verbatim | review status [--next-transition --contract --cwd] | - | composite",
		}},
	{ID: "j14-abandon-needs-a-hand-built-token", Review: "opted-in",
		Title:  "Maintainer path: abandoning a non-terminal lineage binds its discarded work",
		Source: "review abandon contract",
		Steps: []string{
			"fixture: repo | - | - | fixture",
			"fixture: stage high-risk code | - | - | fixture",
			"review start | review start [--cwd] | review start --cwd /R | after",
			"abandon a non-terminal lineage with its V2 binding | review abandon [--lineage --expected-revision --reason --actor --maintainer-authorization] | - | composite",
		}},
	{ID: "j85-review-parse-refusals-are-preflight", Review: "opted-in",
		Title:  "Historical parser/refusal compatibility: START and FINALIZE remain preflight and non-mutating",
		Source: "#1956 historical parser/refusal compatibility: argv parsing happens before review authority can mutate",
		Steps: []string{
			"fixture: repo | - | - | fixture",
			"START parser refusals preserve their preflight contract | review start [--cwd --contract --committed-only] | - | composite",
			"FINALIZE parser refusals preserve their preflight contract | review finalize [--cwd --contract --captured-results] | - | composite",
		}},
	{ID: "tr09-mode-flip-while-a-review-lineage-is-open", Review: "opted-in",
		Title:  "Turn review off while a review lineage is open",
		Source: "Standalone review mode changes preserve ordinary delivery",
		Steps: []string{
			"fixture: repo with remote | - | - | fixture",
			"fixture: stage docs | - | - | fixture",
			"start a review and leave it open | review start [--cwd] | review start --cwd /R | after",
			"turn review off with the lineage still open | review mode [--cwd --json] | review mode disable --scope clone --cwd /R |",
			"review status still answers | review status [--next-transition --contract --cwd] | review status --cwd /R |",
			"and the delivery gate answers under ordinary policy | review validate [--cwd --gate] | review validate --gate pre-commit --cwd /R |",
		}},
	{ID: "cw01-direct-start-refuses-uncompletable-base-diff", Review: "opted-in",
		Title:  "Direct `review start --base-ref ... --committed-only` over a real candidate refuses up front and names the negotiated exit",
		Source: "issue #2447: the direct route created a lineage no reviewer lens could ever capture a result against, because its own response type never carries repository_context and the negotiated facade never rediscovers a lineage it did not create",
		Steps: []string{
			"fixture: base commit, feature branch, committed candidate | - | - | fixture",
			"direct base-diff start refuses twice, identically, naming the negotiated form | review start [--cwd] | - | composite",
		}},
	{ID: "cw03-negotiated-start-then-direct-cwd-capture-completes", Review: "opted-in",
		Title:  "#3587: a negotiated-started review closes on the final direct --cwd capture, never touching a repository-context handle",
		Source: "review-ledger-contract.md: \"Capture follows the native transition; opaque handles are cwd-independent and legacy bindings need --cwd\"; #3587 makes that final capture the terminal event for direct/manual callers",
		Steps: []string{
			"fixture: repo | - | - | fixture",
			"fixture: stage auth code | - | - | fixture",
			"negotiated review start, run verbatim from next-transition | review status [--next-transition --contract --cwd] | - | composite",
			"capture every lens directly via --cwd, never --repository-context; the last capture closes | review capture-result [--lineage --target --expected-revision --lens --order --input] | - | composite",
			"the direct final capture exposes acknowledgement before the negotiated lineage burns | review status [--next-transition --contract --cwd] | - | composite",
		}},
	{ID: "cw04-unbound-recovery-executes-without-agent-guess", Review: "opted-in",
		Title:  "An unbound direct-route refusal emits and executes a negotiated recovery without an agent guess",
		Source: "https://github.com/Gentleman-Programming/gentle-ai/issues/2885",
		Steps: []string{
			"fixture: base commit, feature branch, committed candidate | - | - | fixture",
			"extract and execute the exact unbound recovery without transport admission | review start [--cwd] | - | composite",
		}},
}

// TestContractB3JourneyDeclarations pins coreJourneys() (all sixteen, retired
// ones included), transitionJourneys() and compatibilityJourneys() field by
// field, with every Args builder evaluated.
func TestContractB3JourneyDeclarations(t *testing.T) {
	all := append(coreJourneys(), transitionJourneys()...)
	all = append(all, compatibilityJourneys()...)
	got := []contractB3JourneyDecl{}
	for _, journey := range all {
		got = append(got, contractB3JourneyDecl{ID: journey.ID, Review: string(journey.Review), Title: journey.Title, Source: journey.Source, Steps: contractB3DescribeSteps(journey)})
	}
	if len(got) != len(contractB3Declarations) {
		t.Fatalf("got %d journeys, want %d", len(got), len(contractB3Declarations))
	}
	for index := range got {
		if !reflect.DeepEqual(got[index], contractB3Declarations[index]) {
			t.Errorf("journey %d:\n got %#v\nwant %#v", index, got[index], contractB3Declarations[index])
		}
	}
}

// ---------------------------------------------------------------------------
// Fixtures
// ---------------------------------------------------------------------------

func contractB3Git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}

func contractB3RepoState(t *testing.T, sandbox *Sandbox) string {
	t.Helper()
	rel, _ := filepath.Rel(sandbox.Home, sandbox.Repo)
	files := []string{}
	_ = filepath.Walk(sandbox.Repo, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() && info.Name() == ".git" {
			return filepath.SkipDir
		}
		if !info.IsDir() {
			name, _ := filepath.Rel(sandbox.Repo, path)
			files = append(files, name)
		}
		return nil
	})
	sort.Strings(files)
	log, _ := exec.Command("git", "-C", sandbox.Repo, "log", "--format=%s").Output()
	remotes := strings.ReplaceAll(contractB3Git(t, sandbox.Repo, "remote", "-v"), sandbox.Root, "<root>")
	return fmt.Sprintf("repo=%s branch=%s log=%q status=%q files=%v remotes=%q", rel,
		contractB3Git(t, sandbox.Repo, "branch", "--show-current"), strings.TrimSpace(string(log)),
		contractB3Git(t, sandbox.Repo, "status", "--porcelain"), files, remotes)
}

func contractB3Sandbox(t *testing.T) *Sandbox {
	t.Helper()
	sandbox, err := newSandbox("/nonexistent/lsh", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return sandbox
}

var contractB3FixtureStates = map[string]string{
	"j01-docs-happy-path":                                           "repo=demo branch=main log=\"docs: intro\\ninitial\" status=\"\" files=[.gitignore README.md docs/intro.md] remotes=\"origin\\t<root>/home/demo-remote.git (fetch)\\norigin\\t<root>/home/demo-remote.git (push)\"",
	"j03-kill-switch":                                               "repo=demo branch=main log=\"initial\" status=\"A  docs/switch.md\" files=[.gitignore README.md docs/switch.md] remotes=\"\"",
	"j04-size-does-not-escalate":                                    "repo=demo branch=main log=\"initial\" status=\"A  docs/chapter-0.md\\nA  docs/chapter-1.md\\nA  docs/chapter-2.md\\nA  docs/chapter-3.md\" files=[.gitignore README.md docs/chapter-0.md docs/chapter-1.md docs/chapter-2.md docs/chapter-3.md] remotes=\"\"",
	"j05-gate-without-any-review":                                   "repo=demo branch=main log=\"initial\" status=\"A  docs/ungated.md\" files=[.gitignore README.md docs/ungated.md] remotes=\"\"",
	"j06-pre-push-after-publication":                                "repo=demo branch=main log=\"docs: published\\ninitial\" status=\"\" files=[.gitignore README.md docs/published.md] remotes=\"origin\\t<root>/home/demo-remote.git (fetch)\\norigin\\t<root>/home/demo-remote.git (push)\"",
	"j97-pre-push-preserves-ls-remote-failure":                      "repo=demo branch=main log=\"docs: remote failure\\ninitial\" status=\"\" files=[.gitignore README.md docs/remote-failure.md] remotes=\"origin\\t<root>/missing-remote.git (fetch)\\norigin\\t<root>/missing-remote.git (push)\"",
	"j100-pre-push-unqualified-selector-ignores-unreachable-remote": "repo=demo branch=main log=\"docs: unqualified remote failure\\ninitial\" status=\"\" files=[.gitignore README.md docs/unqualified-remote-failure.md] remotes=\"backup\\t<root>/missing-remote.git (fetch)\\nbackup\\t<root>/missing-remote.git (push)\\norigin\\t<root>/home/demo-remote.git (fetch)\\norigin\\t<root>/home/demo-remote.git (push)\"",
	"j07-disabled-with-stale-receipts":                              "repo=demo branch=main log=\"docs: third\\ndocs: second\\ndocs: first\\ninitial\" status=\"\" files=[.gitignore README.md docs/first.md docs/second.md docs/third.md] remotes=\"origin\\t<root>/home/demo-remote.git (fetch)\\norigin\\t<root>/home/demo-remote.git (push)\"",
	"j08-finalize-without-reviewer-results":                         "repo=demo branch=main log=\"initial\" status=\"A  internal/auth/session.go\" files=[.gitignore README.md internal/auth/session.go] remotes=\"\"",
	"j09-finalize-without-evidence":                                 "repo=demo branch=main log=\"initial\" status=\"A  internal/auth/session.go\" files=[.gitignore README.md internal/auth/session.go] remotes=\"\"",
	"j10-invalid-flag-combination":                                  "repo=demo branch=main log=\"initial\" status=\"A  docs/ambiguous.md\" files=[.gitignore README.md docs/ambiguous.md] remotes=\"\"",
	"j11-unborn-head":                                               "repo=unborn branch=main log=\"\" status=\"A  .gitignore\\nA  main.go\" files=[.gitignore main.go] remotes=\"\"",
	"j12-rejected-capture-then-recapture":                           "repo=demo branch=main log=\"initial\" status=\"A  internal/format/text.go\\nA  internal/format/whitespace.go\" files=[.gitignore README.md internal/format/text.go internal/format/whitespace.go] remotes=\"\"",
	"j13-next-transition-runs-verbatim":                             "repo=demo branch=main log=\"initial\" status=\"A  internal/auth/session.go\" files=[.gitignore README.md internal/auth/session.go] remotes=\"\"",
	"j14-abandon-needs-a-hand-built-token":                          "repo=demo branch=main log=\"initial\" status=\"A  internal/auth/session.go\" files=[.gitignore README.md internal/auth/session.go] remotes=\"\"",
	"j85-review-parse-refusals-are-preflight":                       "repo=demo branch=main log=\"initial\" status=\"\" files=[.gitignore README.md] remotes=\"\"",
	"tr09-mode-flip-while-a-review-lineage-is-open":                 "repo=demo branch=main log=\"initial\" status=\"A  docs/transition.md\" files=[.gitignore README.md docs/transition.md] remotes=\"origin\\t<root>/home/demo-remote.git (fetch)\\norigin\\t<root>/home/demo-remote.git (push)\"",
	"cw01-direct-start-refuses-uncompletable-base-diff":             "repo=demo branch=feature/change log=\"add a method\\ninitial\" status=\"\" files=[.gitignore README.md feature.go] remotes=\"\"",
	"cw03-negotiated-start-then-direct-cwd-capture-completes":       "repo=demo branch=main log=\"initial\" status=\"A  internal/auth/session.go\" files=[.gitignore README.md internal/auth/session.go] remotes=\"\"",
	"cw04-unbound-recovery-executes-without-agent-guess":            "repo=demo branch=feature/change log=\"add a method\\ninitial\" status=\"\" files=[.gitignore README.md feature.go] remotes=\"\"",
}

// TestContractB3JourneyFixtureState runs every fixture step of each journey
// in a fresh sandbox and pins the resulting repository.
func TestContractB3JourneyFixtureState(t *testing.T) {
	all := append(coreJourneys(), transitionJourneys()...)
	all = append(all, compatibilityJourneys()...)
	for _, journey := range all {
		sandbox := contractB3Sandbox(t)
		for _, step := range journey.Steps {
			if step.Fixture != nil {
				if err := step.Fixture(sandbox); err != nil {
					t.Fatalf("%s / %s: %v", journey.ID, step.Name, err)
				}
			}
		}
		if got := contractB3RepoState(t, sandbox); got != contractB3FixtureStates[journey.ID] {
			t.Errorf("%s fixture state:\n got %s\nwant %s", journey.ID, got, contractB3FixtureStates[journey.ID])
		}
	}
}

func TestContractB3FixtureContents(t *testing.T) {
	sandbox := contractB3Sandbox(t)
	if err := baseRepoWithRemote(sandbox); err != nil {
		t.Fatal(err)
	}
	if sandbox.Remote != filepath.Join(sandbox.Home, "demo-remote.git") {
		t.Fatalf("Remote = %q", sandbox.Remote)
	}
	if contractB3Git(t, sandbox.Remote, "rev-parse", "main") != contractB3Git(t, sandbox.Repo, "rev-parse", "HEAD") {
		t.Fatal("withRemote did not push HEAD to the bare remote")
	}
	if contractB3Git(t, sandbox.Repo, "rev-parse", "--abbrev-ref", "main@{upstream}") != "origin/main" {
		t.Fatal("withRemote did not set the upstream")
	}
	for _, fixture := range []func(*Sandbox) error{stageDocs("m"), stageAuthCode, stageOrdinaryCode, stageLargeDocs} {
		if err := fixture(sandbox); err != nil {
			t.Fatal(err)
		}
	}
	want := map[string]string{
		"README.md":                     "# demo\n\nhello\n",
		"docs/m.md":                     "# m\n\nplain prose, no executable content.\n",
		"internal/auth/session.go":      "package auth\n\n// CheckToken reports whether a session token is present.\nfunc CheckToken(token string) bool {\n\treturn token != \"\"\n}\n",
		"internal/format/text.go":       "package format\n\n// Title upper-cases the first rune of a label.\nfunc Title(label string) string {\n\tif label == \"\" {\n\t\treturn label\n\t}\n\treturn strings.ToUpper(label[:1]) + label[1:]\n}\n",
		"internal/format/whitespace.go": "package format\n\n// IsBlank reports whether a label contains no characters.\nfunc IsBlank(label string) bool {\n\treturn label == \"\"\n}\n",
	}
	for name, content := range want {
		if got := contractB3ReadFile(t, filepath.Join(sandbox.Repo, name)); got != content {
			t.Errorf("%s = %q, want %q", name, got, content)
		}
	}
	for chapter := 0; chapter < 4; chapter++ {
		var builder strings.Builder
		fmt.Fprintf(&builder, "# chapter %d\n\n", chapter)
		for line := 0; line < 300; line++ {
			fmt.Fprintf(&builder, "Paragraph %d of chapter %d, ordinary prose with no executable content.\n", line, chapter)
		}
		if got := contractB3ReadFile(t, filepath.Join(sandbox.Repo, "docs", fmt.Sprintf("chapter-%d.md", chapter))); got != builder.String() {
			t.Errorf("chapter %d differs", chapter)
		}
	}
	if err := commitStaged("msg: x")(sandbox); err != nil {
		t.Fatal(err)
	}
	if err := pushHead(sandbox); err != nil {
		t.Fatal(err)
	}
	if contractB3Git(t, sandbox.Remote, "log", "-1", "--format=%s", "main") != "msg: x" {
		t.Fatal("pushHead did not publish the commit")
	}

	unborn := contractB3Sandbox(t)
	if err := unbornRepo(unborn); err != nil {
		t.Fatal(err)
	}
	if unborn.Repo != filepath.Join(unborn.Home, "unborn") ||
		contractB3ReadFile(t, filepath.Join(unborn.Repo, "main.go")) != "package main\n\nfunc main() {\n\tprintln(\"hello\")\n}\n" {
		t.Fatalf("unbornRepo: Repo %q", unborn.Repo)
	}

	compat := contractB3Sandbox(t)
	if err := compatBaseDiffCandidate(compat); err != nil {
		t.Fatal(err)
	}
	if compat.Scratch["compat-base"] != contractB3Git(t, compat.Repo, "rev-parse", "HEAD~1") {
		t.Fatalf("compat-base = %q, want the base commit", compat.Scratch["compat-base"])
	}
	if got := contractB3ReadFile(t, filepath.Join(compat.Repo, "feature.go")); got != "package feature\n\nfunc Compute(x int) int {\n\tif x > 10 {\n\t\treturn x * 2\n\t}\n\treturn x + 1\n}\n" {
		t.Fatalf("feature.go = %q", got)
	}
	if got := compatDirectBaseDiffStartArgs(compat); !reflect.DeepEqual(got, []string{"review", "start", "--cwd", compat.Repo, "--base-ref", compat.Scratch["compat-base"], "--committed-only=true"}) {
		t.Fatalf("compatDirectBaseDiffStartArgs = %q", got)
	}
}

// ---------------------------------------------------------------------------
// Argument builders and After checks
// ---------------------------------------------------------------------------

func TestContractB3ProductArgsAndRememberLineage(t *testing.T) {
	sandbox := &Sandbox{Repo: "/repo"}
	build := productArgs("review", "start")
	first, err := build(sandbox)
	if err != nil || !reflect.DeepEqual(first, []string{"review", "start", "--cwd", "/repo"}) {
		t.Fatalf("productArgs = %q, %v", first, err)
	}
	first[0] = "mutated"
	if second, _ := build(sandbox); second[0] != "review" {
		t.Fatal("productArgs shares its slice between calls")
	}
	if got, _ := productArgs()(sandbox); !reflect.DeepEqual(got, []string{"--cwd", "/repo"}) {
		t.Fatalf("productArgs() = %q", got)
	}

	sandbox = &Sandbox{Lineage: "old-l", Target: "old-t", Revision: "old-r"}
	if err := rememberLineage(sandbox, Observation{Stdout: "  {\"lineage_id\":\"l1\",\"store_revision\":\"r1\",\"target_identity\":7}\n"}); err != nil {
		t.Fatal(err)
	}
	if sandbox.Lineage != "l1" || sandbox.Target != "old-t" || sandbox.Revision != "r1" {
		t.Fatalf("rememberLineage = %+v", sandbox)
	}
	if err := rememberLineage(sandbox, Observation{Stdout: "not json", ExitCode: 3}); err != nil || sandbox.Lineage != "l1" {
		t.Fatalf("rememberLineage on non-JSON = %v, %+v", err, sandbox)
	}
	_ = rememberLineage(sandbox, Observation{Stdout: `{"lineage_id":"","target_identity":"t2","nested":{"lineage_id":"x"}}`})
	if sandbox.Lineage != "" || sandbox.Target != "t2" {
		t.Fatalf("rememberLineage reads only top-level strings: %+v", sandbox)
	}
}

func TestContractB3Issue1890Helpers(t *testing.T) {
	for _, lineage := range []string{"", "  \t"} {
		_, err := issue1890PrePushArgs("main")(&Sandbox{Lineage: lineage, Repo: "/r"})
		contractB3WantErr(t, err, "review start did not leave a lineage for the pre-push gate")
	}
	got, err := issue1890PrePushArgs("origin/main")(&Sandbox{Lineage: "L", Repo: "/r"})
	if err != nil || !reflect.DeepEqual(got, []string{"review", "validate", "--lineage", "L", "--gate", "pre-push", "--base-ref", "origin/main", "--cwd", "/r"}) {
		t.Fatalf("issue1890PrePushArgs = %q, %v", got, err)
	}
	failure := "Error: git ls-remote --heads origin main failed: exit 128"
	if err := assertIssue1890RemoteFailure(nil, Observation{ExitCode: 1, Stderr: failure}); err != nil {
		t.Fatal(err)
	}
	contractB3WantErr(t, assertIssue1890RemoteFailure(nil, Observation{ExitCode: 0, Stderr: failure}),
		"pre-push did not preserve the qualified ls-remote failure: "+failure)
	contractB3WantErr(t, assertIssue1890RemoteFailure(nil, Observation{ExitCode: 2, Stderr: "other"}),
		"pre-push did not preserve the qualified ls-remote failure: other")
	if err := assertIssue1890ValidRemoteWins(nil, Observation{}); err != nil {
		t.Fatal(err)
	}
	contractB3WantErr(t, assertIssue1890ValidRemoteWins(nil, Observation{ExitCode: 1, Stderr: "boom"}),
		"pre-push did not use the valid advertised remote: boom")
}

func contractB3Journey(t *testing.T, journeys []Journey, id string) Journey {
	t.Helper()
	for _, journey := range journeys {
		if journey.ID == id {
			return journey
		}
	}
	t.Fatalf("journey %s not found", id)
	return Journey{}
}

// TestContractB3StepAfterChecks pins which After check each step runs: the
// lineage memo, or the named cross-unit assertion.
func TestContractB3StepAfterChecks(t *testing.T) {
	observation := Observation{ExitCode: 0, Stdout: `{"lineage_id":"l9","target_identity":"t9","store_revision":"r9"}`}
	all := append(coreJourneys(), transitionJourneys()...)
	all = append(all, compatibilityJourneys()...)
	remembers := []string{}
	for _, journey := range all {
		for index, step := range journey.Steps {
			if step.After == nil {
				continue
			}
			sandbox := &Sandbox{Lineage: "L"}
			err := step.After(sandbox, observation)
			if err == nil && sandbox.Lineage == "l9" && sandbox.Target == "t9" && sandbox.Revision == "r9" {
				remembers = append(remembers, fmt.Sprintf("%s#%d", journey.ID, index))
			}
		}
	}
	want := []string{"j01-docs-happy-path#2", "j01-docs-happy-path#3", "j03-kill-switch#7", "j04-size-does-not-escalate#2",
		"j06-pre-push-after-publication#2", "j97-pre-push-preserves-ls-remote-failure#2",
		"j100-pre-push-unqualified-selector-ignores-unreachable-remote#2", "j08-finalize-without-reviewer-results#2",
		"j09-finalize-without-evidence#2", "j11-unborn-head#1", "j12-rejected-capture-then-recapture#2",
		"j13-next-transition-runs-verbatim#2", "j14-abandon-needs-a-hand-built-token#2", "tr09-mode-flip-while-a-review-lineage-is-open#2"}
	if !reflect.DeepEqual(remembers, want) {
		t.Fatalf("rememberLineage steps:\n got %q\nwant %q", remembers, want)
	}

	core := coreJourneys()
	for _, obs := range []Observation{observation, {ExitCode: 1, Stderr: "x"}, {ExitCode: 0, Stdout: `{"result":"allow"}`}} {
		j05 := contractB3Journey(t, core, "j05-gate-without-any-review").Steps[2].After
		if got, want := contractB3ErrText(j05(&Sandbox{}, obs)), contractB3ErrText(requireUnmanagedShippedGate(obs, "pre-commit")); got != want {
			t.Errorf("j05 After = %q, want requireUnmanagedShippedGate(pre-commit) = %q", got, want)
		}
		j04 := contractB3Journey(t, core, "j04-size-does-not-escalate").Steps[3].After
		if got, want := contractB3ErrText(j04(&Sandbox{Lineage: "L"}, obs)), contractB3ErrText(requirePendingApproval("L")(&Sandbox{Lineage: "L"}, obs)); got != want {
			t.Errorf("j04 After = %q, want requirePendingApproval(Lineage) = %q", got, want)
		}
		j97 := contractB3Journey(t, core, "j97-pre-push-preserves-ls-remote-failure").Steps[7].After
		if got, want := contractB3ErrText(j97(nil, obs)), contractB3ErrText(assertIssue1890RemoteFailure(nil, obs)); got != want {
			t.Errorf("j97 After = %q, want %q", got, want)
		}
		j100 := contractB3Journey(t, core, "j100-pre-push-unqualified-selector-ignores-unreachable-remote").Steps[7].After
		if got, want := contractB3ErrText(j100(nil, obs)), contractB3ErrText(assertIssue1890ValidRemoteWins(nil, obs)); got != want {
			t.Errorf("j100 After = %q, want %q", got, want)
		}
	}
}

// ---------------------------------------------------------------------------
// Axis seam
// ---------------------------------------------------------------------------

func contractB3WithAxes(t *testing.T, axes []Axis) {
	t.Helper()
	saved := registeredAxes
	registeredAxes = axes
	t.Cleanup(func() { registeredAxes = saved })
}

func contractB3Axis(name string) Axis {
	return Axis{Name: name, Title: name + " title", Properties: []string{"p"}, Review: reviewOptedIn,
		Journeys: func() []Journey { return []Journey{{ID: name + "-1"}} }}
}

func TestContractB3RegisteredAxes(t *testing.T) {
	axes := Axes()
	if len(axes) != 2 || axes[0].Name != "compatibility" || axes[1].Name != "transition" {
		t.Fatalf("registered axes = %+v", axes)
	}
	if !reflect.DeepEqual(axisNames(), []string{"compatibility", "transition"}) {
		t.Fatalf("axisNames() = %q", axisNames())
	}
	compat, transition := axes[0], axes[1]
	wantCompat := []string{
		"Black-box: every journey drives the product's own CLI only, exactly like the core corpus; nothing product-owned is read or written.",
		"Opt-in anyway: the core and every prior axis measure the NEGOTIATED lifecycle exclusively. This axis measures the DIRECT/manual compatibility surfaces the execution contract explicitly keeps alongside it. \"N core journeys\" and \"N plus compatibility\" must never look alike, because the whole point of #2447 is that the two populations are not interchangeable.",
		"cw01 pins the issue #2447 fix: a direct `review start --base-ref ... --committed-only` over a candidate large enough to select a reviewer lens now refuses before creating any lineage, naming the negotiated form. Before the fix (verified by running this exact journey against a pre-fix binary) it exited 0, created a lineage, and no reviewer lens could ever complete it -- the trap the issue reports. The journey also proves the refusal is idempotent (repeating the identical call produces byte-identical output), which is this benchmark's only black-box way to show nothing was persisted on the first attempt.",
		"cw03 proves the surface #2447's fix deliberately leaves open still completes a review end to end: `review capture-result --cwd` (review-ledger-contract.md: \"Capture follows the native transition; opaque handles are cwd-independent and legacy bindings need --cwd\") drives a negotiated-started review through the terminal capture WITHOUT ever supplying --repository-context. This is the direct/manual capture path the execution contract still names as supported, and #3797 makes its final capture expose an exact acknowledgement before burn.",
		"cw04 reproduces issue #2885 at the public direct-route boundary, extracts the exact unbound recovery command from the refusal, and executes it without an agent guess or transport-admission failure.",
		"Surveyed from internal/app/app.go: no hyphenated review verbs remain (`review-resume`, the bundle verbs and `review-validate` were removed with legacy v1). The hyphenated `review-start` and `review-step` verbs no longer exist (legacy v1 is unsupported). The retired `--result` finalize flag no longer exists in the flag set at all (internal/cli/review_facade.go), so it is not a surface a caller can reach and is not a corpus member.",
	}
	if compat.Title != "Non-negotiated, legacy-facing surfaces a real user (or a script, or an old integration) can still reach directly" ||
		!compat.BlackBox || compat.Review != reviewOptedIn || !reflect.DeepEqual(compat.Properties, wantCompat) {
		t.Fatalf("compatibility axis = %+v", compat)
	}
	if transition.Title != "Mode changes during a live review" || !transition.BlackBox || transition.Review != reviewOptedIn ||
		!reflect.DeepEqual(transition.Properties, []string{"The sequence is produced through the CLI; disabling review leaves ordinary delivery available."}) {
		t.Fatalf("transition axis = %+v", transition)
	}
	ids := func(axis Axis) []string {
		out := []string{}
		for _, journey := range axis.Journeys() {
			out = append(out, journey.ID+" "+string(journey.Review))
		}
		return out
	}
	if got := ids(compat); !reflect.DeepEqual(got, []string{
		"cw01-direct-start-refuses-uncompletable-base-diff opted-in",
		"cw03-negotiated-start-then-direct-cwd-capture-completes opted-in",
		"cw04-unbound-recovery-executes-without-agent-guess opted-in"}) {
		t.Fatalf("compatibility journeys = %q", got)
	}
	if got := ids(transition); !reflect.DeepEqual(got, []string{"tr09-mode-flip-while-a-review-lineage-is-open opted-in"}) {
		t.Fatalf("transition journeys = %q", got)
	}
	for _, axis := range axes {
		if err := validateAxes([]Axis{axis}, Journeys()); err != nil {
			t.Fatal(err)
		}
		if err := validateCorpus(axis.Journeys()); err != nil {
			t.Fatal(err)
		}
	}
}

func TestContractB3RegisterAxisStampsReviewMode(t *testing.T) {
	contractB3WithAxes(t, nil)
	RegisterAxis(Axis{Name: "zeta", Review: reviewUntouched, Journeys: func() []Journey {
		return []Journey{{ID: "z-1", Review: reviewOptedIn}, {ID: "z-2"}}
	}})
	RegisterAxis(Axis{Name: "alpha"})
	axes := Axes()
	if len(axes) != 2 || axes[0].Name != "alpha" || axes[1].Name != "zeta" || axes[0].Journeys != nil {
		t.Fatalf("Axes() = %+v", axes)
	}
	for _, journey := range axes[1].Journeys() {
		if journey.Review != reviewUntouched {
			t.Fatalf("RegisterAxis did not stamp the axis review mode: %+v", journey)
		}
	}
	axes[0].Name = "mutated"
	if Axes()[0].Name != "alpha" || registeredAxes[0].Name != "zeta" {
		t.Fatal("Axes() must return a sorted copy and keep registration order in the registry")
	}
}

func TestContractB3SelectAxes(t *testing.T) {
	contractB3WithAxes(t, []Axis{contractB3Axis("beta"), contractB3Axis("alpha")})
	names := func(axes []Axis) []string {
		out := []string{}
		for _, axis := range axes {
			out = append(out, axis.Name)
		}
		return out
	}
	for _, value := range []string{"", " , ,", "  "} {
		if selected, err := selectAxes(value); selected != nil || err != nil {
			t.Fatalf("selectAxes(%q) = %+v, %v", value, selected, err)
		}
	}
	cases := []struct{ value, want string }{
		{"all", "alpha beta"},
		{" all ,", "alpha beta"},
		{"beta, alpha", "beta alpha"},
		{"alpha,alpha", "alpha alpha"},
	}
	for _, c := range cases {
		selected, err := selectAxes(c.value)
		if err != nil || strings.Join(names(selected), " ") != c.want {
			t.Fatalf("selectAxes(%q) = %q, %v", c.value, names(selected), err)
		}
	}
	_, err := selectAxes("alpha,all")
	contractB3WantErr(t, err, "unknown axis \"all\" (registered: alpha, beta, or `all`)")
	_, err = selectAxes("alhpa")
	contractB3WantErr(t, err, "unknown axis \"alhpa\" (registered: alpha, beta, or `all`)")

	contractB3WithAxes(t, nil)
	_, err = selectAxes("x")
	contractB3WantErr(t, err, "unknown axis \"x\" (none are registered in this build, or `all`)")
	if selected, err := selectAxes("all"); err != nil || selected == nil || len(selected) != 0 {
		t.Fatalf("selectAxes(all) on an empty registry = %#v, %v", selected, err)
	}
}

func TestContractB3ValidateAxes(t *testing.T) {
	if err := validateAxes(nil, nil); err != nil {
		t.Fatal(err)
	}
	bare := Axis{Name: "bare", Title: " \t"}
	other := contractB3Axis("other")
	other.Journeys = func() []Journey { return []Journey{{ID: "core-1"}, {ID: "dup"}, {ID: "dup"}} }
	late := contractB3Axis("late")
	late.Review = "sometimes"
	late.Journeys = func() []Journey { return []Journey{{ID: "dup"}, {ID: "late-1"}} }
	err := validateAxes([]Axis{bare, other, late}, []Journey{{ID: "core-1"}})
	contractB3WantErr(t, err, "axis declaration errors:\n"+
		"  bare: declares no title\n"+
		"  bare: declares no properties; an axis exists because it differs from the black-box core, and one that will not say how differs silently\n"+
		"  bare: declares no review mode; set Review to reviewOptedIn or reviewUntouched\n"+
		"  bare: contributes no journeys\n"+
		"  other: journey id core-1 is already used by the core corpus\n"+
		"  other: journey id dup is already used by axis other\n"+
		"  late: declares no review mode; set Review to reviewOptedIn or reviewUntouched\n"+
		"  late: journey id dup is already used by axis other")
	untouched := contractB3Axis("u")
	untouched.Review = reviewUntouched
	if err := validateAxes([]Axis{untouched}, nil); err != nil {
		t.Fatal(err)
	}
}

func TestContractB3AxisRecord(t *testing.T) {
	axis := Axis{Name: "n", Title: "T", BlackBox: true, Properties: []string{"p1", "p2"}}
	record := axisRecord(axis, []Journey{{ID: "a"}, {ID: "b"}})
	if !reflect.DeepEqual(record, AxisRecord{Name: "n", Title: "T", BlackBox: true, Properties: []string{"p1", "p2"}, JourneyIDs: []string{"a", "b"}}) {
		t.Fatalf("axisRecord = %+v", record)
	}
	raw, _ := json.Marshal(axisRecord(Axis{Name: "e"}, nil))
	if string(raw) != `{"name":"e","title":"","black_box":false,"properties":null,"journey_ids":null}` {
		t.Fatalf("AxisRecord JSON = %s", raw)
	}
}

// ---------------------------------------------------------------------------
// Printed commands
// ---------------------------------------------------------------------------

// TestContractB3SplitPrintedCommandWords pins the splitter. The first group is
// the grammar it shares with cli.SplitPrintedCommandWords (outputs checked
// against that function); the second is where the bench copy diverges
// (double quotes, backslash-newline), pinned as-is.
func TestContractB3SplitPrintedCommandWords(t *testing.T) {
	cases := []struct {
		line string
		want []string
		err  string
	}{
		// Shared with cli.SplitPrintedCommandWords.
		{line: "lsh a b", want: []string{"lsh", "a", "b"}},
		{line: "  lsh \t a\r\nb  ", want: []string{"lsh", "a", "b"}},
		{line: "", want: []string{}},
		{line: "   ", want: []string{}},
		{line: "'a b'", want: []string{"a b"}},
		{line: "a''b", want: []string{"ab"}},
		{line: "''", want: []string{""}},
		{line: `'it'\''s'`, want: []string{"it's"}},
		{line: `a\ b`, want: []string{"a b"}},
		{line: "'a\nb'", want: []string{"a\nb"}},
		{line: `'\'`, want: []string{`\`}},
		{line: `'"'`, want: []string{`"`}},
		{line: `\'`, want: []string{"'"}},
		{line: "é 'ü'", want: []string{"é", "ü"}},
		{line: "'x", err: `printed a command with an unterminated quote: "'x"`},
		{line: `x\`, err: `printed a command with a trailing escape: "x\\"`},
		// Bench-only grammar.
		{line: `"a b"`, want: []string{"a b"}},
		{line: `"x\q \$ \" \\ \` + "`" + `"`, want: []string{`x\q $ " \ ` + "`"}},
		{line: `"'"`, want: []string{"'"}},
		{line: "a\\\nb", want: []string{"ab"}},
		{line: "\"a\\\nb\"", want: []string{"ab"}},
		{line: `x"y`, err: `printed a command with an unterminated quote: "x\"y"`},
		{line: `"open`, err: `printed a command with an unterminated quote: "\"open"`},
	}
	for _, c := range cases {
		got, err := splitPrintedCommandWords(c.line)
		if c.err != "" {
			if got != nil || contractB3ErrText(err) != c.err {
				t.Errorf("split(%q) = %q, %v; want error %q", c.line, got, err, c.err)
			}
			continue
		}
		if err != nil || got == nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("split(%q) = %#v, %v; want %#v", c.line, got, err, c.want)
		}
	}
}

func TestContractB3PrintedCommandArguments(t *testing.T) {
	got, err := printedCommandArguments("lsh review finalize --lineage='a b' --captured-results=true")
	if err != nil || !reflect.DeepEqual(got, []string{"review", "finalize", "--lineage=a b", "--captured-results=true"}) {
		t.Fatalf("printedCommandArguments = %q, %v", got, err)
	}
	errorsWanted := map[string]string{
		"":                                  "carried no command to run",
		"  ":                                "carried no command to run",
		"lsh":                               `printed a command that names no arguments: "lsh"`,
		" lsh ":                             `printed a command that names no arguments: " lsh "`,
		"git status":                        `printed a command that starts with "git", not "lsh"`,
		"lsh review validate --gate <gate>": `printed a command that is not runnable as printed: "lsh review validate --gate <gate>"`,
		"lsh review repair --reason='open":  `printed a command with an unterminated quote: "lsh review repair --reason='open"`,
		`lsh review repair --reason=x\`:     `printed a command with a trailing escape: "lsh review repair --reason=x\\"`,
	}
	for command, want := range errorsWanted {
		got, err := printedCommandArguments(command)
		if got != nil || contractB3ErrText(err) != want {
			t.Errorf("printedCommandArguments(%q) = %q, %v; want %q", command, got, err, want)
		}
	}
}

func TestContractB3PrintedTransitionArguments(t *testing.T) {
	envelope := func(kind, operation, command string) statusEnvelope {
		var e statusEnvelope
		e.NextTransition.Kind, e.NextTransition.Execute.Operation, e.NextTransition.Execute.Command = kind, operation, command
		return e
	}
	_, err := runPrintedTransition(nil, envelope("collect", "", ""))
	contractB3WantErr(t, err, `expected an execute transition, got "collect"`)
	_, err = runPrintedTransitionAt(nil, "/x", envelope("", "", "lsh a"))
	contractB3WantErr(t, err, `expected an execute transition, got ""`)
	_, err = runPrintedTransition(nil, envelope("execute", "review.recover", ""))
	contractB3WantErr(t, err, `execute transition for "review.recover" carried no command to run`)
	_, err = runPrintedTransition(nil, envelope("execute", "review.validate", "lsh review validate --gate <gate>"))
	contractB3WantErr(t, err, `execute transition for "review.validate" printed a command that is not runnable as printed: "lsh review validate --gate <gate>"`)

	h := contractB3NewHarness(t, contractB3Reply{stdout: "ok", code: 4}, contractB3Reply{})
	observation, err := runPrintedTransition(h.run, envelope("execute", "review.finalize", "lsh review finalize --lineage='a b'"))
	if err != nil || observation.ExitCode != 4 || observation.Stdout != "ok" {
		t.Fatalf("runPrintedTransition = %+v, %v", observation, err)
	}
	other := filepath.Join(h.run.sandbox.Root, "other")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := runPrintedTransitionAt(h.run, other, envelope("execute", "review.status", "lsh review status")); err != nil {
		t.Fatal(err)
	}
	contractB3EqualCalls(t, h, contractB3Argv("review", "finalize", "--lineage=a b"), contractB3Argv("review", "status"))
	if h.cwd(t, 1) != contractB3RealPath(t, h.run.sandbox.Repo) || h.cwd(t, 2) != contractB3RealPath(t, other) {
		t.Fatalf("printed transitions ran in %q and %q", h.cwd(t, 1), h.cwd(t, 2))
	}
	if !reflect.DeepEqual(h.modelRuns(), []bool{false, false}) {
		t.Fatalf("printed transitions are not model runs: %v", h.modelRuns())
	}
}

// ---------------------------------------------------------------------------
// Status envelope and reviewer-result helpers
// ---------------------------------------------------------------------------

func TestContractB3StatusEnvelope(t *testing.T) {
	const raw = `{"schema":"s","eligible_untracked_inventory":"inv","unknown":{"x":1},
	"authority":{"lineage_id":"L","state":"reviewing","revision":"R"},"target_identity":"T",
	"projection":{"base_tree":"b","current_candidate_tree":"c","paths_digest":"d","paths":["p1","p2"]},
	"next_transition":{"kind":"collect","reason_code":"rc",
	 "collect":{"inputs":[
	  {"name":"reviewer_result","capture_operation":"review.capture-result",
	   "arguments":[{"name":"lens","value":"v1","token":"--lens=v1"},{"name":"lens","value":"v2"}],
	   "artifact_subject":{"subject_hash":"h"},"changed_path_manifest":[{"path":"m1"}]},
	  {"name":"second","arguments":[{"name":"only-second","value":"s"}]}]},
	 "execute":{"operation":"op","command":"cmd","arguments":[{"name":"a","value":"1","token":"--a=1"},{"name":"a","value":"2"}]},
	 "continuation":{"operation":"lsh.sync","command":"lsh sync","agent":"claude-code","stale_assets":["x"]}}}`
	var e statusEnvelope
	if err := json.Unmarshal([]byte(raw), &e); err != nil {
		t.Fatal(err)
	}
	input := e.NextTransition.Collect.Inputs[0]
	if e.Schema != "s" || e.EligibleUntrackedInventory != "inv" || e.Authority.LineageID != "L" || e.Authority.State != "reviewing" ||
		e.Authority.Revision != "R" || e.TargetIdentity != "T" || e.Projection.BaseTree != "b" || e.Projection.CurrentCandidateTree != "c" ||
		e.Projection.PathsDigest != "d" || e.NextTransition.Kind != "collect" || e.NextTransition.ReasonCode != "rc" ||
		input.Name != "reviewer_result" || input.CaptureOperation != "review.capture-result" || input.Arguments[0].Token != "--lens=v1" ||
		input.ArtifactSubject.SubjectHash != "h" || input.ChangedPathManifest[0].Path != "m1" ||
		e.NextTransition.Execute.Operation != "op" || e.NextTransition.Execute.Command != "cmd" || e.NextTransition.Execute.Arguments[0].Token != "--a=1" ||
		e.NextTransition.Continuation == nil || e.NextTransition.Continuation.Operation != "lsh.sync" || e.NextTransition.Continuation.Command != "lsh sync" ||
		e.NextTransition.Continuation.Agent != "claude-code" || !reflect.DeepEqual(e.NextTransition.Continuation.StaleAssets, []string{"x"}) {
		t.Fatalf("statusEnvelope decode = %+v", e)
	}
	if e.argument("lens") != "v1" || e.argument("only-second") != "" || e.argument("missing") != "" {
		t.Fatal("argument reads the first input, first match only")
	}
	if e.executeArgument("a") != "1" || e.executeArgument("missing") != "" {
		t.Fatal("executeArgument reads the first match")
	}
	paths := e.paths()
	if !reflect.DeepEqual(paths, []string{"p1", "p2"}) {
		t.Fatalf("paths() = %q", paths)
	}
	paths[0] = "mutated"
	if e.Projection.Paths[0] != "p1" {
		t.Fatal("paths() must return a copy")
	}
	e.Projection.Paths = nil
	if !reflect.DeepEqual(e.paths(), []string{"m1"}) {
		t.Fatalf("paths() fallback = %q", e.paths())
	}
	e.NextTransition.Collect.Inputs[0].ChangedPathManifest = nil
	if got := e.paths(); got == nil || len(got) != 0 {
		t.Fatalf("paths() with an empty manifest = %#v, want empty non-nil", got)
	}
	var empty statusEnvelope
	if empty.paths() != nil || empty.argument("x") != "" || empty.executeArgument("x") != "" || empty.NextTransition.Continuation != nil {
		t.Fatal("zero envelope helpers")
	}
}

func TestContractB3SynthesizeReviewerResult(t *testing.T) {
	in := []string{"a&b", "c<d>"}
	got, err := synthesizeReviewerResult("sha256:h", in)
	want := `{"evidence":["inspected the complete frozen candidate scope named by the capture binding"],"findings":[],` +
		`"inspection":{"paths":["c\u003cd\u003e","a\u0026b"],"status":"completed"},"subject_hash":"sha256:h"}`
	if err != nil || string(got) != want {
		t.Fatalf("synthesizeReviewerResult = %s, %v", got, err)
	}
	if in[0] != "a&b" {
		t.Fatal("synthesizeReviewerResult reversed its caller's slice")
	}
	got, _ = synthesizeReviewerResult("h", nil)
	if !strings.Contains(string(got), `"paths":[]`) {
		t.Fatalf("nil paths = %s", got)
	}
	got, err = synthesizeReviewerResult("", []string{"x"})
	if got != nil {
		t.Fatal("no result on error")
	}
	contractB3WantErr(t, err, "collect envelope carried no subject hash")
}

func TestContractB3WriteScratch(t *testing.T) {
	sandbox := &Sandbox{Root: t.TempDir()}
	path, err := writeScratch(sandbox, "x.json", []byte("one"))
	if err != nil || path != filepath.Join(sandbox.Root, "x.json") || contractB3ReadFile(t, path) != "one" {
		t.Fatalf("writeScratch = %q, %v", path, err)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o644 {
		t.Fatalf("mode = %v", info.Mode())
	}
	if _, err := writeScratch(sandbox, "x.json", []byte("2")); err != nil || contractB3ReadFile(t, path) != "2" {
		t.Fatal("writeScratch must overwrite")
	}
	path, err = writeScratch(&Sandbox{Root: filepath.Join(sandbox.Root, "missing")}, "y", nil)
	if path != "" || err == nil {
		t.Fatalf("writeScratch into a missing root = %q, %v", path, err)
	}
}

func TestContractB3ProveJSON(t *testing.T) {
	h := contractB3NewHarness(t, contractB3Reply{stdout: "  {\"a\":1}\n", code: 5}, contractB3Reply{stdout: "nope", stderr: "\n\nfirst\nsecond", code: 1})
	var target struct{ A int }
	if err := proveJSON(h.run.sandbox, &target, "review", "status"); err != nil || target.A != 1 {
		t.Fatalf("proveJSON = %v, %+v", err, target)
	}
	err := proveJSON(h.run.sandbox, &target, "review", "mode", "status")
	contractB3WantErr(t, err, "review mode status: invalid character 'o' in literal null (expecting 'u') (stderr: first)")
	if len(h.calls()) != 0 || h.invocations(t) != 2 {
		t.Fatal("proveJSON reads back: it runs the product but records nothing")
	}
}

func TestContractB3ReadStatus(t *testing.T) {
	h := contractB3NewHarness(t,
		contractB3Reply{stdout: "\n" + contractB3DoneStatus + "\n", code: 3},
		contractB3Reply{stdout: contractB3DoneStatus},
		contractB3Reply{stdout: contractB3DoneStatus},
		contractB3Reply{stdout: "", stderr: "boom\nmore", code: 1},
	)
	repo := h.run.sandbox.Repo
	status, err := readStatus(h.run)
	if err != nil || status.NextTransition.Execute.Operation != "review.validate" {
		t.Fatalf("readStatus = %+v, %v (a nonzero exit with valid JSON still parses)", status, err)
	}
	if _, err := readStatusFor(h.run, "--lineage", "L"); err != nil {
		t.Fatal(err)
	}
	if _, err := readStatusForContract(h.run, "lsh.review-integration/v1", "--x"); err != nil {
		t.Fatal(err)
	}
	_, err = readStatus(h.run)
	contractB3WantErr(t, err, "parse review status: unexpected end of JSON input (stderr: boom)")
	base := []string{"review", "status", "--cwd", repo, "--contract", "lsh.review-integration/v2", "--next-transition"}
	contractB3EqualCalls(t, h, base, append(append([]string{}, base...), "--lineage", "L"),
		contractB3Argv("review", "status", "--cwd", repo, "--contract", "lsh.review-integration/v1", "--next-transition", "--x"), base)
	if !reflect.DeepEqual(h.modelRuns(), []bool{false, false, false, false}) {
		t.Fatal("status reads are not model runs")
	}
}

// ---------------------------------------------------------------------------
// Drive loops
// ---------------------------------------------------------------------------

func contractB3CaptureArgv(repo string, slot map[string]string, input string) []string {
	return []string{"review", "capture-result", "--cwd", repo, "--lineage", slot["lineage"], "--target", slot["target"],
		"--expected-revision", slot["expected-revision"], "--lens", slot["lens"], "--order", slot["order"], "--input", input}
}

func TestContractB3CaptureAllLenses(t *testing.T) {
	s0, s1 := contractB3Slot("risk", "0"), contractB3Slot("tests", "1")
	h := contractB3NewHarness(t,
		contractB3Reply{stdout: contractB3CollectStatus("reviewer_result", "h0", s0, []string{"a", "b"})},
		contractB3Reply{stdout: `{"state":"reviewing"}`},
		contractB3Reply{stdout: contractB3CollectStatus("reviewer_result", "h1", s1, nil)},
		contractB3Reply{stdout: `not json`},
		contractB3Reply{stdout: contractB3CollectStatus("verification_evidence", "h", s1, nil)},
	)
	repo, root := h.run.sandbox.Repo, h.run.sandbox.Root
	if err := captureAllLensesFor(h.run, "--lineage", "lin-1"); err != nil {
		t.Fatal(err)
	}
	status := []string{"review", "status", "--cwd", repo, "--contract", "lsh.review-integration/v2", "--next-transition", "--lineage", "lin-1"}
	contractB3EqualCalls(t, h, status, contractB3CaptureArgv(repo, s0, filepath.Join(root, "reviewer-0.json")),
		status, contractB3CaptureArgv(repo, s1, filepath.Join(root, "reviewer-1.json")), status)
	if !reflect.DeepEqual(h.modelRuns(), []bool{false, true, false, true, false}) {
		t.Fatalf("model runs = %v", h.modelRuns())
	}
	if got := contractB3ReadFile(t, filepath.Join(root, "reviewer-0.json")); !strings.Contains(got, `"paths":["b","a"]`) || !strings.Contains(got, `"subject_hash":"h0"`) {
		t.Fatalf("reviewer-0.json = %s", got)
	}

	// A correction_required closure ends the loop and is returned.
	closure := `{"lineage_id":"lin-1","state":"correction_required"}`
	h = contractB3NewHarness(t,
		contractB3Reply{stdout: contractB3CollectStatus("reviewer_result", "h0", s0, []string{"a"})},
		contractB3Reply{stdout: "\n" + closure + "\n"},
	)
	last, err := captureAllLensesWithLastCaptureFor(h.run)
	if err != nil || last.Stdout != "\n"+closure+"\n" || len(h.calls()) != 2 {
		t.Fatalf("closure capture = %+v, %v, %d calls", last, err, len(h.calls()))
	}
	// Ending on a non-collect transition returns the last capture.
	h = contractB3NewHarness(t,
		contractB3Reply{stdout: contractB3CollectStatus("reviewer_result", "h0", s0, []string{"a"})},
		contractB3Reply{stdout: "captured"},
		contractB3Reply{stdout: contractB3DoneStatus},
	)
	last, err = captureAllLensesWithLastCaptureFor(h.run)
	if err != nil || last.Stdout != "captured" {
		t.Fatalf("last capture = %+v, %v", last, err)
	}
	h = contractB3NewHarness(t, contractB3Reply{stdout: contractB3DoneStatus})
	if last, err := captureAllLensesWithLastCaptureFor(h.run); err != nil || last.Args != nil {
		t.Fatalf("no capture = %+v, %v", last, err)
	}
	if err := captureAllLenses(contractB3NewHarness(t, contractB3Reply{stdout: contractB3DoneStatus}).run); err != nil {
		t.Fatal(err)
	}

	// Failures.
	h = contractB3NewHarness(t,
		contractB3Reply{stdout: contractB3CollectStatus("reviewer_result", "h0", s0, []string{"a"})},
		contractB3Reply{stderr: "\nrefused\nmore", code: 2},
	)
	last, err = captureAllLensesWithLastCaptureFor(h.run)
	contractB3WantErr(t, err, "capture reviewer result: refused")
	if last.Args != nil {
		t.Fatal("a failed capture returns an empty observation")
	}
	h = contractB3NewHarness(t, contractB3Reply{stdout: contractB3CollectStatus("reviewer_result", "", s0, []string{"a"})})
	_, err = captureAllLensesWithLastCaptureFor(h.run)
	contractB3WantErr(t, err, "collect envelope carried no subject hash")
	h = contractB3NewHarness(t, contractB3Reply{stdout: "x", stderr: "bad"})
	err = captureAllLenses(h.run)
	contractB3WantErr(t, err, "parse review status: invalid character 'x' looking for beginning of value (stderr: bad)")
	replies := []contractB3Reply{}
	for round := 0; round < 8; round++ {
		replies = append(replies, contractB3Reply{stdout: contractB3CollectStatus("reviewer_result", "h", s0, []string{"a"})}, contractB3Reply{stdout: "{}"})
	}
	h = contractB3NewHarness(t, replies...)
	_, err = captureAllLensesWithLastCaptureFor(h.run)
	contractB3WantErr(t, err, "lens capture loop did not converge")
	if len(h.calls()) != 16 {
		t.Fatalf("calls = %d, want 16", len(h.calls()))
	}
}

func TestContractB3CaptureFinalEvidence(t *testing.T) {
	slot := contractB3Slot("x", "0")
	h := contractB3NewHarness(t,
		contractB3Reply{stdout: contractB3CollectStatus("verification_evidence", "h", slot, nil)},
		contractB3Reply{stderr: "ignored", code: 9},
	)
	if err := captureFinalEvidenceFor(h.run, "--lineage", "lin-1"); err != nil {
		t.Fatal(err)
	}
	repo, root := h.run.sandbox.Repo, h.run.sandbox.Root
	contractB3EqualCalls(t, h,
		contractB3Argv("review", "status", "--cwd", repo, "--contract", "lsh.review-integration/v2", "--next-transition", "--lineage", "lin-1"),
		contractB3Argv("review", "capture-evidence", "--cwd", repo, "--lineage", "lin-1", "--target", "tgt-1", "--expected-revision", "rev-1",
			"--outcome", "passed", "--input", filepath.Join(root, "final-evidence.txt")))
	if !reflect.DeepEqual(h.modelRuns(), []bool{false, false}) {
		t.Fatal("evidence capture is not a model run")
	}
	if got := contractB3ReadFile(t, filepath.Join(root, "final-evidence.txt")); got != "go build ./... ok\ngo test ./... ok\nall packages passed\n" {
		t.Fatalf("final-evidence.txt = %q", got)
	}
	h = contractB3NewHarness(t, contractB3Reply{stdout: contractB3DoneStatus})
	if err := captureFinalEvidence(h.run); err != nil || len(h.calls()) != 1 {
		t.Fatalf("a non-collect transition captures nothing: %v", err)
	}
	h = contractB3NewHarness(t, contractB3Reply{})
	contractB3WantErr(t, captureFinalEvidence(h.run), "parse review status: unexpected end of JSON input (stderr: )")
}

// ---------------------------------------------------------------------------
// Correction-plan continuation
// ---------------------------------------------------------------------------

const contractB3CorrectionStatus = `{"authority":{"lineage_id":"L","state":"correction_required"},"next_transition":{"kind":"collect","reason_code":"correction_plan_required"}}
`

func contractB3Closure(tokens ...string) string {
	arguments := []map[string]string{}
	for _, token := range tokens {
		arguments = append(arguments, map[string]string{"token": token})
	}
	raw, _ := json.Marshal(map[string]any{"lineage_id": "L", "state": "correction_required",
		"status_continuation": map[string]any{"operation": "review.status", "arguments": arguments}})
	return string(raw)
}

func TestContractB3CorrectionStatusContinuation(t *testing.T) {
	h := contractB3NewHarness(t, contractB3Reply{stdout: contractB3CorrectionStatus})
	status, continued, err := correctionStatusFromLastEventCapture(h.run, Observation{Stdout: " " + contractB3Closure("--lineage=L", "--contract=v2")})
	if err != nil || !continued || status.Authority.LineageID != "L" {
		t.Fatalf("continuation = %+v, %t, %v", status, continued, err)
	}
	contractB3EqualCalls(t, h, contractB3Argv("review", "status", "--lineage=L", "--contract=v2"))
	if h.modelRuns()[0] {
		t.Fatal("the continuation is not a model run")
	}
	if payload, found, err := readCorrectionPlanStatusContinuation(h.run, "L"); payload != "" || found || err != nil {
		t.Fatal("nothing remembered yet")
	}
	if err := rememberCorrectionStatusContinuation(h.run, "L", status); err != nil {
		t.Fatal(err)
	}
	if h.run.sandbox.Scratch["last-event-correction-plan-status:L"] != contractB3CorrectionStatus {
		t.Fatalf("remembered bytes = %q", h.run.sandbox.Scratch["last-event-correction-plan-status:L"])
	}
	if payload, found, err := readCorrectionPlanStatusContinuation(h.run, "L"); payload != contractB3CorrectionStatus || !found || err != nil {
		t.Fatal("readCorrectionPlanStatusContinuation must return the exact bytes")
	}
	contractB3WantErr(t, rememberCorrectionStatusContinuation(h.run, "M", statusEnvelope{}), "correction status continuation omitted raw STATUS JSON")

	// Not a correction: nothing runs.
	h = contractB3NewHarness(t)
	for _, stdout := range []string{`{"state":"approved"}`, `{}`} {
		if _, continued, err := correctionStatusFromLastEventCapture(h.run, Observation{Stdout: stdout}); continued || err != nil {
			t.Fatalf("%s: continued %t, %v", stdout, continued, err)
		}
	}
	_, _, err = correctionStatusFromLastEventCapture(h.run, Observation{ExitCode: 1, Stderr: "\ncapture died\nx"})
	contractB3WantErr(t, err, "terminal reviewer capture failed: capture died")
	_, _, err = correctionStatusFromLastEventCapture(h.run, Observation{Stdout: "nope"})
	contractB3WantErr(t, err, "decode last-event closure: invalid character 'o' in literal null (expecting 'u')")
	_, _, err = correctionStatusFromLastEventCapture(h.run, Observation{Stdout: `{"lineage_id":"L","state":"correction_required"}`})
	contractB3WantErr(t, err, "correction closure omitted its status continuation: {LineageID:L State:correction_required StatusContinuation:<nil>}")
	for _, stdout := range []string{`{"state":"correction_required","status_continuation":{"operation":"review.status"}}`,
		`{"lineage_id":"L","state":"correction_required","status_continuation":{"operation":"review.start"}}`} {
		_, _, err = correctionStatusFromLastEventCapture(h.run, Observation{Stdout: stdout})
		if !strings.HasPrefix(contractB3ErrText(err), "correction closure omitted its status continuation: ") {
			t.Fatalf("%s: %v", stdout, err)
		}
	}
	_, _, err = correctionStatusFromLastEventCapture(h.run, Observation{Stdout: contractB3Closure("--a", "")})
	contractB3WantErr(t, err, "correction status continuation omitted an argument token")
	if len(h.calls()) != 0 {
		t.Fatal("refused closures must not run the product")
	}

	h = contractB3NewHarness(t, contractB3Reply{stderr: "\nnot found", code: 1}, contractB3Reply{stdout: "x"},
		contractB3Reply{stdout: `{"authority":{"lineage_id":"other","state":"correction_required"},"next_transition":{"reason_code":"correction_plan_required"}}`})
	_, _, err = correctionStatusFromLastEventCapture(h.run, Observation{Stdout: contractB3Closure()})
	contractB3WantErr(t, err, "execute correction status continuation: not found")
	_, _, err = correctionStatusFromLastEventCapture(h.run, Observation{Stdout: contractB3Closure()})
	contractB3WantErr(t, err, "decode correction status continuation: invalid character 'x' looking for beginning of value")
	_, continued, err = correctionStatusFromLastEventCapture(h.run, Observation{Stdout: contractB3Closure()})
	if continued || !strings.HasPrefix(contractB3ErrText(err), "correction status continuation = authority={LineageID:other State:correction_required Revision:} transition=") ||
		!strings.HasSuffix(err.Error(), `, want lineage "L" and correction_plan_required`) {
		t.Fatalf("mismatch = %t, %v", continued, err)
	}
	contractB3EqualCalls(t, h, contractB3Argv("review", "status"), contractB3Argv("review", "status"), contractB3Argv("review", "status"))
}

// ---------------------------------------------------------------------------
// Journey composites
// ---------------------------------------------------------------------------

func TestContractB3NextTransitionVerbatim(t *testing.T) {
	h := contractB3NewHarness(t, contractB3Reply{stdout: contractB3ExecuteStatus}, contractB3Reply{stdout: "done", code: 6})
	observation, err := runNextTransitionVerbatim(h.run)
	if err != nil || observation.Stdout != "done" || observation.ExitCode != 6 {
		t.Fatalf("runNextTransitionVerbatim = %+v, %v", observation, err)
	}
	repo := h.run.sandbox.Repo
	status := []string{"review", "status", "--cwd", repo, "--contract", "lsh.review-integration/v2", "--next-transition"}
	contractB3EqualCalls(t, h, status, contractB3Argv("review", "finalize", "--lineage=lin 1", "--captured-results=true"))

	// j13's last step and cw03's first step are this drive.
	for _, step := range []Step{
		contractB3Journey(t, coreJourneys(), "j13-next-transition-runs-verbatim").Steps[4],
		contractB3Journey(t, compatibilityJourneys(), "cw03-negotiated-start-then-direct-cwd-capture-completes").Steps[2],
	} {
		h = contractB3NewHarness(t, contractB3Reply{stdout: contractB3ExecuteStatus}, contractB3Reply{code: 1})
		if err := step.Composite(h.run); err != nil {
			t.Fatal(err)
		}
		contractB3EqualCalls(t, h, []string{"review", "status", "--cwd", h.run.sandbox.Repo, "--contract", "lsh.review-integration/v2", "--next-transition"},
			contractB3Argv("review", "finalize", "--lineage=lin 1", "--captured-results=true"))
	}
	h = contractB3NewHarness(t, contractB3Reply{stdout: contractB3CollectStatus("reviewer_result", "h", contractB3Slot("x", "0"), nil)})
	contractB3WantErr(t, executeNextTransitionVerbatim(h.run), `expected an execute transition, got "collect"`)
	h = contractB3NewHarness(t, contractB3Reply{stdout: "{"})
	contractB3WantErr(t, executeNextTransitionVerbatim(h.run), "parse review status: unexpected end of JSON input (stderr: )")
}

func contractB3AtomicStatusArgv(repo, lineage string) []string {
	return []string{"review", "status", "--contract", "lsh.review-integration/v2", "--next-transition", "--cwd", repo, "--lineage", lineage}
}

func TestContractB3RejectedThenRecapture(t *testing.T) {
	slot := contractB3Slot("risk", "0")
	slot["lineage"] = "rejected-capture-recapture"
	collect := contractB3CollectStatus("reviewer_result", "hash-r", slot, []string{"a"})

	// j12's capture step is rejectedThenRecaptureFor on the fixed lineage.
	step := contractB3Journey(t, coreJourneys(), "j12-rejected-capture-then-recapture").Steps[3]
	h := contractB3NewHarness(t, contractB3Reply{stdout: collect}, contractB3Reply{code: 0})
	contractB3WantErr(t, step.Composite(h.run), "incomplete exact active-lineage reviewer inspection was accepted")
	repo, root := h.run.sandbox.Repo, h.run.sandbox.Root
	contractB3EqualCalls(t, h, contractB3AtomicStatusArgv(repo, "rejected-capture-recapture"),
		contractB3CaptureArgv(repo, slot, filepath.Join(root, "reviewer-rejected.json")))
	if got := contractB3ReadFile(t, filepath.Join(root, "reviewer-rejected.json")); !strings.Contains(got, `"paths":[]`) || !strings.Contains(got, `"subject_hash":"hash-r"`) {
		t.Fatalf("reviewer-rejected.json = %s", got)
	}
	if !reflect.DeepEqual(h.modelRuns(), []bool{false, true}) {
		t.Fatalf("model runs = %v", h.modelRuns())
	}

	// After the refusal the selected slots are captured by the B5 helper,
	// starting with another exact STATUS read.
	h = contractB3NewHarness(t, contractB3Reply{stdout: collect}, contractB3Reply{code: 1, stderr: "incomplete"}, contractB3Reply{stdout: "{}"})
	if err := rejectedThenRecaptureFor(h.run, "rejected-capture-recapture"); err == nil {
		t.Fatal("the slot capture must fail on an empty STATUS")
	}
	if calls := h.calls(); len(calls) != 3 || !reflect.DeepEqual(calls[2], contractB3AtomicStatusArgv(h.run.sandbox.Repo, "rejected-capture-recapture")) {
		t.Fatalf("calls = %q", calls)
	}

	for _, stdout := range []string{
		contractB3CollectStatus("reviewer_result", "h", contractB3Slot("x", "0"), nil), // other lineage
		strings.Replace(collect, `"kind":"collect"`, `"kind":"execute"`, 1),
		strings.Replace(collect, `"name":"reviewer_result"`, `"name":"other"`, 1),
		`{"authority":{"lineage_id":"rejected-capture-recapture"},"next_transition":{"kind":"collect"}}`,
	} {
		h = contractB3NewHarness(t, contractB3Reply{stdout: stdout})
		contractB3WantErr(t, rejectedThenRecaptureFor(h.run, "rejected-capture-recapture"), "expected an exact active-lineage reviewer-result collect transition")
	}

	// j12's last step and cw03's last step check acknowledgement on their lineage.
	for _, c := range []struct {
		step    Step
		lineage string
	}{
		{contractB3Journey(t, coreJourneys(), "j12-rejected-capture-then-recapture").Steps[4], "rejected-capture-recapture"},
		{contractB3Journey(t, compatibilityJourneys(), "cw03-negotiated-start-then-direct-cwd-capture-completes").Steps[4], "sandbox-lineage"},
	} {
		h = contractB3NewHarness(t, contractB3Reply{stdout: "{}"})
		h.run.sandbox.Lineage = "sandbox-lineage"
		if err := c.step.Composite(h.run); err == nil {
			t.Fatal("an empty STATUS is not an acknowledgement")
		}
		if calls := h.calls(); len(calls) != 1 || !reflect.DeepEqual(calls[0], contractB3AtomicStatusArgv(h.run.sandbox.Repo, c.lineage)) {
			t.Fatalf("acknowledgement read = %q", calls)
		}
	}
}

func TestContractB3AbandonNonTerminalLineage(t *testing.T) {
	const head = `{"status":"ok","entries":[{"lineage_id":"L1","state":"reviewing","revision":"R1","snapshot_identity":"S1",
	"discarded_work":{"captured_lens_results":["a","b"],"findings_present":true,"evidence_records_present":false}}]}`
	step := contractB3Journey(t, coreJourneys(), "j14-abandon-needs-a-hand-built-token").Steps[3]
	h := contractB3NewHarness(t, contractB3Reply{stdout: "\n" + head + "\n", code: 2}, contractB3Reply{code: 1}, contractB3Reply{code: 1})
	if err := step.Composite(h.run); err != nil {
		t.Fatal(err)
	}
	var parsed authorityHead
	_ = json.Unmarshal([]byte(head), &parsed)
	repo := h.run.sandbox.Repo
	first := []string{"review", "abandon", "--cwd", repo, "--lineage", "L1", "--expected-revision", "R1", "--reason", "operator_disposition", "--actor", "bench"}
	contractB3EqualCalls(t, h, contractB3Argv("review", "status", "--cwd", repo), first,
		append(append([]string{}, first...), "--maintainer-authorization", renderAbandonAuthorization(parsed.Entries[0], "bench", "operator_disposition")))

	h = contractB3NewHarness(t, contractB3Reply{stdout: `{"entries":[]}`})
	contractB3WantErr(t, abandonNonTerminalLineage(h.run), "review status listed 0 authorities, want exactly one")
	h = contractB3NewHarness(t, contractB3Reply{stdout: `{"entries":[{},{}]}`})
	contractB3WantErr(t, abandonNonTerminalLineage(h.run), "review status listed 2 authorities, want exactly one")
	h = contractB3NewHarness(t, contractB3Reply{stderr: "\nno store"})
	contractB3WantErr(t, abandonNonTerminalLineage(h.run), "parse review status: unexpected end of JSON input (stderr: no store)")
	if len(h.calls()) != 1 {
		t.Fatal("a failed status read stops the drive")
	}
}

func contractB3RefusalReplies(operation, booleanFlag string) []contractB3Reply {
	envelope := func(cause string) string {
		raw, _ := json.Marshal(map[string]any{"code": "invalid_request", "phase": "preflight", "mutation_outcome": "not_started",
			"retry_safe": true, "replayability": "not_replayable", "next_action": "correct_request", "cause": cause})
		return string(raw)
	}
	unknown := "flag provided but not defined: -unknown-" + operation + "-flag"
	detached := "boolean flag --" + booleanFlag + " takes --" + booleanFlag + " or --" + booleanFlag + "=true, not a separate value; got \"true\""
	return []contractB3Reply{
		{stdout: envelope(unknown), code: 2},
		{stdout: "Usage: lsh review " + operation + " [flags]\n", stderr: "Error: " + unknown + "\n", code: 2},
		{stdout: envelope(detached), code: 2},
		{stderr: "Error: " + detached, code: 2},
	}
}

func TestContractB3ReviewParseRefusalsPreflight(t *testing.T) {
	j85 := contractB3Journey(t, coreJourneys(), "j85-review-parse-refusals-are-preflight")
	for index, c := range []struct{ operation, flag string }{{"start", "committed-only"}, {"finalize", "captured-results"}} {
		h := contractB3NewHarness(t, contractB3RefusalReplies(c.operation, c.flag)...)
		if err := j85.Steps[index+1].Composite(h.run); err != nil {
			t.Fatalf("%s: %v", c.operation, err)
		}
		repo := h.run.sandbox.Repo
		contractB3EqualCalls(t, h,
			contractB3Argv("review", c.operation, "--contract", "lsh.review-integration/v2", "--unknown-"+c.operation+"-flag", "--cwd", repo),
			contractB3Argv("review", c.operation, "--unknown-"+c.operation+"-flag", "--cwd", repo),
			contractB3Argv("review", c.operation, "--contract", "lsh.review-integration/v2", "--"+c.flag, "true", "--cwd", repo),
			contractB3Argv("review", c.operation, "--"+c.flag, "true", "--cwd", repo))
	}

	failing := func(index int, reply contractB3Reply) *contractB3Harness {
		replies := contractB3RefusalReplies("start", "committed-only")
		replies[index] = reply
		return contractB3NewHarness(t, replies...)
	}
	h := failing(0, contractB3Reply{code: 0})
	contractB3WantErr(t, assertReviewParseRefusalsPreflight(h.run, "start", "committed-only"), "start unknown flag negotiated accepted a parser refusal")
	h = failing(0, contractB3Reply{stdout: "x", stderr: "\nE", code: 2})
	contractB3WantErr(t, assertReviewParseRefusalsPreflight(h.run, "start", "committed-only"),
		"decode start unknown flag negotiated envelope: invalid character 'x' looking for beginning of value (stderr: E)")
	h = failing(2, contractB3Reply{stdout: `{"code":"other","retry_safe":false}`, code: 2})
	contractB3WantErr(t, assertReviewParseRefusalsPreflight(h.run, "start", "committed-only"),
		`start detached boolean negotiated failure = code="other" phase="" mutation_outcome="" retry_safe=false replayability="" next_action="" cause=""`)
	h = failing(1, contractB3Reply{stderr: "Error: else", code: 2})
	contractB3WantErr(t, assertReviewParseRefusalsPreflight(h.run, "start", "committed-only"),
		`start unknown flag plain diagnostic = "Error: else", want "Error: flag provided but not defined: -unknown-start-flag"`)
	h = failing(1, contractB3Reply{stderr: "Error: flag provided but not defined: -unknown-start-flag", code: 2})
	contractB3WantErr(t, assertReviewParseRefusalsPreflight(h.run, "start", "committed-only"), "start unknown flag plain usage false, want true")
	h = failing(3, contractB3Reply{stdout: "Usage: lsh review start [flags]", stderr: "Error: boolean flag --committed-only takes --committed-only or --committed-only=true, not a separate value; got \"true\"", code: 2})
	contractB3WantErr(t, assertReviewParseRefusalsPreflight(h.run, "start", "committed-only"), "start detached boolean plain usage true, want false")

	h = contractB3NewHarness(t, contractB3RefusalReplies("start", "committed-only")...)
	if err := os.MkdirAll(filepath.Join(h.run.sandbox.Repo, ".git", "lsh", "defect-reports"), 0o755); err != nil {
		t.Fatal(err)
	}
	contractB3WantErr(t, assertReviewParseRefusalsPreflight(h.run, "start", "committed-only"), "start unknown flag negotiated refusal wrote a defect report")
	if len(h.calls()) != 1 {
		t.Fatal("the defect-report check runs after every attempt")
	}
}

// ---------------------------------------------------------------------------
// Compatibility axis composites
// ---------------------------------------------------------------------------

func TestContractB3CompatAssertions(t *testing.T) {
	if err := compatAssertNamedRefusal(Observation{ExitCode: 1, Stderr: "rerun `lsh review start --contract x`"}, "w"); err != nil {
		t.Fatal(err)
	}
	contractB3WantErr(t, compatAssertNamedRefusal(Observation{ExitCode: 0, Stdout: "{}"}, "w"), "w succeeded, want an up-front refusal: {}")
	contractB3WantErr(t, compatAssertNamedRefusal(Observation{ExitCode: 3, Stdout: "a", Stderr: "b"}, "w"),
		"w refused but named no runnable `lsh` continuation: stdout=\"a\" stderr=\"b\"")
	if err := compatAssertNoRepositoryContext(nil, Observation{Args: []string{"--cwd", "--repository-contexts"}}); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"--repository-context", "x"}, {"a", "--repository-context="}} {
		contractB3WantErr(t, compatAssertNoRepositoryContext(nil, Observation{Args: args}),
			fmt.Sprintf("capture used --repository-context (args %v); this journey must complete on --cwd alone", args))
	}
}

func TestContractB3CompatDirectBaseDiffRefusesTwice(t *testing.T) {
	refusal := contractB3Reply{stdout: "out", stderr: "Error: use `lsh review start --contract lsh.review-integration/v2`", code: 2}
	step := contractB3Journey(t, compatibilityJourneys(), "cw01-direct-start-refuses-uncompletable-base-diff").Steps[1]
	h := contractB3NewHarness(t, refusal, refusal)
	h.run.sandbox.Scratch["compat-base"] = "BASE"
	if err := step.Composite(h.run); err != nil {
		t.Fatal(err)
	}
	start := []string{"review", "start", "--cwd", h.run.sandbox.Repo, "--base-ref", "BASE", "--committed-only=true"}
	contractB3EqualCalls(t, h, start, start)

	h = contractB3NewHarness(t, contractB3Reply{stdout: "ok"})
	contractB3WantErr(t, compatDirectBaseDiffRefusesTwice(h.run), "direct base-diff start with a real candidate succeeded, want an up-front refusal: ok")
	h = contractB3NewHarness(t, refusal, contractB3Reply{stdout: "out2", stderr: refusal.stderr, code: 2})
	contractB3WantErr(t, compatDirectBaseDiffRefusesTwice(h.run),
		"repeating the identical refused start changed the result, which means the first attempt left something behind:\n"+
			"first:  exit=2 stdout=\"out\" stderr=\"Error: use `lsh review start --contract lsh.review-integration/v2`\"\n"+
			"second: exit=2 stdout=\"out2\" stderr=\"Error: use `lsh review start --contract lsh.review-integration/v2`\"")
}

func TestContractB3CompatCaptureAllLensesDirectCwd(t *testing.T) {
	s0, s1 := contractB3Slot("risk", "0"), contractB3Slot("tests", "1")
	step := contractB3Journey(t, compatibilityJourneys(), "cw03-negotiated-start-then-direct-cwd-capture-completes").Steps[3]
	h := contractB3NewHarness(t,
		contractB3Reply{stdout: contractB3CollectStatus("reviewer_result", "h0", s0, []string{"a", "b"})},
		contractB3Reply{stdout: `{"lineage_id":"lin-1","state":"correction_required"}`},
		contractB3Reply{stdout: contractB3CollectStatus("reviewer_result", "h1", s1, nil)},
		contractB3Reply{},
		contractB3Reply{stdout: `{"authority":{},"next_transition":{"kind":"collect","collect":{"inputs":[]}}}`},
	)
	if err := step.Composite(h.run); err != nil {
		t.Fatal(err)
	}
	repo, root := h.run.sandbox.Repo, h.run.sandbox.Root
	status := []string{"review", "status", "--cwd", repo, "--contract", "lsh.review-integration/v2", "--next-transition"}
	contractB3EqualCalls(t, h, status, contractB3CaptureArgv(repo, s0, filepath.Join(root, "compat-reviewer-0.json")),
		status, contractB3CaptureArgv(repo, s1, filepath.Join(root, "compat-reviewer-1.json")), status)
	if got := contractB3ReadFile(t, filepath.Join(root, "compat-reviewer-0.json")); !strings.Contains(got, `"paths":["b","a"]`) {
		t.Fatalf("compat-reviewer-0.json = %s", got)
	}

	h = contractB3NewHarness(t,
		contractB3Reply{stdout: contractB3CollectStatus("reviewer_result", "h0", s0, nil)},
		contractB3Reply{stderr: "line1\nline2", code: 1})
	contractB3WantErr(t, compatCaptureAllLensesDirectCwd(h.run), "direct --cwd capture-result failed: line1\nline2")
	h = contractB3NewHarness(t, contractB3Reply{stdout: contractB3CollectStatus("reviewer_result", "", s0, nil)})
	contractB3WantErr(t, compatCaptureAllLensesDirectCwd(h.run), "collect envelope carried no subject hash")
	replies := []contractB3Reply{}
	for round := 0; round < 8; round++ {
		replies = append(replies, contractB3Reply{stdout: contractB3CollectStatus("reviewer_result", "h", s0, nil)}, contractB3Reply{})
	}
	h = contractB3NewHarness(t, replies...)
	contractB3WantErr(t, compatCaptureAllLensesDirectCwd(h.run), "direct --cwd capture loop did not converge")
}

func TestContractB3CompatExecuteUnboundRecovery(t *testing.T) {
	step := contractB3Journey(t, compatibilityJourneys(), "cw04-unbound-recovery-executes-without-agent-guess").Steps[1]
	refusal := contractB3Reply{stdout: "x", stderr: "Error: run `lsh review start --contract 'lsh.review-integration/v2' --consent=relay` instead", code: 2}
	h := contractB3NewHarness(t, refusal, contractB3Reply{stdout: "{}"})
	h.run.sandbox.Scratch["compat-base"] = "BASE"
	if err := step.Composite(h.run); err != nil {
		t.Fatal(err)
	}
	contractB3EqualCalls(t, h, contractB3Argv("review", "start", "--cwd", h.run.sandbox.Repo, "--base-ref", "BASE", "--committed-only=true"),
		contractB3Argv("review", "start", "--contract", "lsh.review-integration/v2", "--consent=relay"))

	cases := []struct {
		replies []contractB3Reply
		want    string
	}{
		{[]contractB3Reply{{stdout: "fine"}}, "unbound direct base-diff start succeeded, want an up-front refusal: fine"},
		{[]contractB3Reply{{stderr: "lsh review start --contract x", code: 2}},
			"direct refusal named no backtick-delimited review start command: \"\\nlsh review start --contract x\""},
		{[]contractB3Reply{{stderr: "`lsh review start --contract x", code: 2}},
			"direct refusal did not close its recovery command: \"\\n`lsh review start --contract x\""},
		{[]contractB3Reply{{stderr: "`lsh review start --agent claude-code`", code: 2}},
			"unbound recovery guessed a runtime identity: \"lsh review start --agent claude-code\""},
		{[]contractB3Reply{{stderr: "`lsh review start --runtime <your-runtime-identity>` or `lsh review start --x`", code: 2}},
			"unbound recovery guessed a runtime identity: \"lsh review start --runtime <your-runtime-identity>\""},
		{[]contractB3Reply{{stderr: "`lsh review start --x 'open` and `lsh review status`", code: 2}},
			"printed a command with an unterminated quote: \"lsh review start --x 'open\""},
		{[]contractB3Reply{refusal, {stdout: "o", stderr: "e", code: 4}},
			"exact printed recovery command failed: exit=4 stdout=\"o\" stderr=\"e\""},
		{[]contractB3Reply{refusal, {stderr: "code review_transport_capability_unsupported"}},
			"unbound recovery reached transport admission: stdout=\"\" stderr=\"code review_transport_capability_unsupported\""},
	}
	for _, c := range cases {
		h := contractB3NewHarness(t, c.replies...)
		contractB3WantErr(t, compatExecuteUnboundRecovery(h.run), c.want)
	}
}
