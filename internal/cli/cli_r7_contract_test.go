package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewerprovider"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

const contractR7RefreshCommand = "lsh review status --cwd <repo> --contract lsh.review-integration/v2 --next-transition"

func contractR7ErrorText(err error) string {
	if err == nil {
		return "<nil>"
	}
	return err.Error()
}

// contractR7Code returns the classification code a refusal carries, or "" when
// the error is not a preflight refusal.
func contractR7Code(err error) string {
	var preflight *reviewIntegrationPreflightError
	if !errors.As(err, &preflight) {
		return ""
	}
	return preflight.classification().Code
}

// contractR7LensCode returns the typed lens-context code inside err, or "".
func contractR7LensCode(err error) string {
	var refusal *reviewLensContextError
	if !errors.As(err, &refusal) {
		return ""
	}
	return refusal.Code
}

func contractR7LensText(code, action string) string {
	return code + ": provider-owned reviewer lens context was not produced; " + action
}

// contractR7Keys returns the top-level keys of one JSON object in order.
func contractR7Keys(t *testing.T, payload []byte) []string {
	t.Helper()
	decoder := json.NewDecoder(bytes.NewReader(payload))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		t.Fatalf("not an object: %s", payload)
	}
	var keys []string
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, token.(string))
		var skip json.RawMessage
		if err := decoder.Decode(&skip); err != nil {
			t.Fatal(err)
		}
	}
	return keys
}

func contractR7Marshal(t *testing.T, value any) []byte {
	t.Helper()
	payload, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return payload
}

// contractR7Inspector is a scripted candidate inspector: it answers each
// operation from payloads keyed by "operation index" and records every call.
type contractR7Inspector struct {
	frozen   reviewtransaction.FrozenCandidateContext
	payloads map[string][]byte
	failures map[string]error
	calls    *[]string
	closed   *int
	closeErr error
}

func (inspector contractR7Inspector) FrozenCandidateContext() reviewtransaction.FrozenCandidateContext {
	return inspector.frozen
}

func (inspector contractR7Inspector) Inspect(_ context.Context, operation string, index int, side string) ([]byte, error) {
	key := fmt.Sprintf("%s %d", operation, index)
	if inspector.calls != nil {
		*inspector.calls = append(*inspector.calls, fmt.Sprintf("%s %d %q", operation, index, side))
	}
	if err := inspector.failures[key]; err != nil {
		return nil, err
	}
	return inspector.payloads[key], nil
}

func (inspector contractR7Inspector) Close() error {
	if inspector.closed != nil {
		*inspector.closed++
	}
	return inspector.closeErr
}

// contractR7InstructionTemplate is the reviewer charge; its verbs are, in
// order: lens title, lens focus, patch marker, path count, context marker,
// severity rules, request instruction (may be empty), result-schema marker.
const contractR7InstructionTemplate = `You are the %s lens of one bounded lsh review. %s

Scope. The %s sections below are the complete and only view of this candidate: all %d changed paths are represented in the canonical manifest order carried by %s. Authored paths and dependency lockfiles carry full immutable patches; other generated paths carry immutable metadata summaries without content hunks. Do not read the working tree, the index, HEAD, or any other file, and do not run any command. Nothing outside these sections is part of this candidate, and anything you cannot see here is not evidence.

Causality. Report only what this candidate caused. Give every BLOCKER or CRITICAL finding an evidence_class and a causal_disposition, and mark what the base already contained as pre-existing or base-only rather than as a blocker.

%s%s

Return. Emit exactly one JSON object and nothing else: no prose before or after it, no markdown fence, no task envelope. It must validate against the schema in %s. When you inspected the complete candidate, set inspection.status to "completed" and inspection.paths to the complete unique unordered set of every manifest path. When you could not inspect the candidate, set inspection.status to "unavailable", leave inspection.paths empty, and set inspection.reason to a non-empty explanation -- inspection.status and inspection.reason are the typed signal admission reads for this decision; evidence prose is not a substitute for them. Each finding location is one path:line or path:start-end inclusive span. findings and evidence must both be present, and evidence must be non-empty.

Citations. Every finding location, and every path cited inside an evidence string or a proof_refs entry, must be a repository-relative path exactly as it appears in the changed-path manifest, optionally with :line or :start-end. Never cite absolute paths, bare file basenames without their directory, or non-path colon-number shapes such as host:port. Any token shaped like path:line is validated against the frozen repository, and one unknown path rejects the entire result. A finding whose causal_disposition is introduced, behavior-activated, or worsened must anchor its location entirely within lines this candidate changed: every line of a path:start-end span is validated as candidate-changed, one unchanged context line in the span rejects the entire result, and observations about unchanged code belong under pre-existing or base-only instead. When the candidate's own content contains a path-shaped literal that is not a real repository path (for example a traversal or fixture token inside a test), never reproduce that token in evidence or proof_refs: describe it in words and cite the manifest file and line that contain it.

Honesty. If you could not inspect the candidate, set inspection.status to "unavailable" with a non-empty inspection.reason explaining why, and do not return a clean result: an access failure is not a completed inspection. Describing the failure only in evidence while leaving inspection.status as "completed" is a false completion: admission refuses it when the prose reports an inaccessible candidate, and otherwise cannot recover from it.`

func contractR7Binding() reviewLensContextBinding {
	return reviewLensContextBinding{
		Lineage: "lin", Target: "tgt", Lens: "review-risk", Order: 0, Revision: "rev",
		RepositoryContext: "ctx", SubjectHash: "sub",
	}
}

func contractR7Block(inspector contractR7Inspector, binding reviewLensContextBinding, runtime string) ([]byte, error) {
	return reviewLensContextBlock(context.Background(), reviewLensContextDependencies(), inspector, binding,
		reviewtransaction.ArtifactSubject{}, inspector.frozen, runtime)
}

const contractR7LensContextUsage = "Usage: lsh review lens-context [flags]\n\n" +
	"Emit the finished reviewer lens context for one selected lens.\n\n" +
	"Form: --cwd <repo> --repository-context <handle> --lineage <id> --target <sha256> --expected-revision <sha256> --lens <lens>\n\n" +
	"Every token is carried verbatim by the collect transition; nothing else is accepted, and nothing is left for the caller to assemble.\n\n" +
	"Flags:\n" +
	"  --cwd <value>\n      repository path the provider-issued context is verified against (default \".\")\n" +
	"  --expected-revision <value>\n      exact reviewing authority revision\n" +
	"  --lens <value>\n      exact selected lens\n" +
	"  --lineage <value>\n      exact review lineage identifier\n" +
	"  --repository-context <value>\n      opaque provider-issued repository context\n" +
	"  --target <value>\n      exact frozen target identity\n" +
	"  -h, --help\n      show this help\n"

const contractR7CorrectionPlanUsage = "Usage: lsh review capture-correction-plan [flags]\n\n" +
	"Capture the exact bounded correction forecast for one correction-required review.\n\n" +
	"Flags:\n" +
	"  --correction-lines <value>\n      positive pre-edit correction line forecast (default \"0\")\n" +
	"  --cwd <value>\n      repository path (default \".\")\n" +
	"  --expected-revision <value>\n      exact compact authority revision\n" +
	"  --lineage <value>\n      exact review lineage identifier\n" +
	"  --repository-context <value>\n      opaque provider-issued repository context; supplied by the collect transition and verified against --cwd\n" +
	"  --request-hash <value>\n      provider-issued correction plan request hash\n" +
	"  --target <value>\n      exact provider-issued review target identity\n" +
	"  -h, --help\n      show this help\n"

const contractR7UnachievableUsage = "Usage: lsh review capture-unachievable [flags]\n\n" +
	"Declare one selected lens slot unachievable under current conditions, or retract that declaration with --withdraw=true, bound to the exact frozen request the collect transition offered for it.\n\n" +
	"Flags:\n" +
	"  --cwd <value>\n      repository path (default \".\")\n" +
	"  --detail <value>\n      optional bounded evidence, e.g. elapsed and limit; refused together with --withdraw\n" +
	"  --expected-revision <value>\n      exact reviewing authority revision\n" +
	"  --lineage <value>\n      exact review lineage identifier\n" +
	"  --reason <value>\n      short machine-readable cause, e.g. relay_transport_bound_exceeded; required unless --withdraw is set\n" +
	"  --repository-context <value>\n      opaque provider-issued repository context; supplied by the collect transition and verified against --cwd\n" +
	"  --request-hash <value>\n      exact subject-hash the collect transition offered for the declared or withdrawn slot\n" +
	"  --target <value>\n      exact frozen target identity\n" +
	"  --withdraw\n      retract a previously recorded unachievable declaration for the exact --request-hash instead of recording a new one (default \"false\")\n" +
	"  -h, --help\n      show this help\n"

func TestContractR7CommandHelpAndParser(t *testing.T) {
	commands := []struct {
		name  string
		run   func([]string, io.Writer) error
		usage string
	}{
		{"lens-context", RunReviewLensContext, contractR7LensContextUsage},
		{"capture-correction-plan", RunReviewCaptureCorrectionPlan, contractR7CorrectionPlanUsage},
		{"capture-unachievable", RunReviewCaptureUnachievable, contractR7UnachievableUsage},
		// acknowledge-approved parses into io.Discard: help and flag errors print nothing.
		{"acknowledge-approved", RunReviewAcknowledgeApproved, ""},
	}
	for _, command := range commands {
		for _, help := range [][]string{{"--help"}, {"-h"}, {"--lineage", "x", "--help"}} {
			var out bytes.Buffer
			if err := command.run(help, &out); err != nil || out.String() != command.usage {
				t.Errorf("%s %v: err %v\n%q", command.name, help, err, out.String())
			}
		}
		var out bytes.Buffer
		err := command.run([]string{"--bogus"}, &out)
		wantOut := ""
		if command.usage != "" {
			wantOut = "flag provided but not defined: -bogus\n" + command.usage
		}
		if contractR7ErrorText(err) != "flag provided but not defined: -bogus" || out.String() != wantOut {
			t.Errorf("%s unknown flag: %v\n%q", command.name, err, out.String())
		}
	}
	var out bytes.Buffer
	if err := RunReviewCaptureCorrectionPlan([]string{"--correction-lines", "abc"}, &out); contractR7ErrorText(err) != `invalid value "abc" for flag -correction-lines: parse error` {
		t.Fatalf("capture-correction-plan --correction-lines abc = %v", err)
	}
}

func TestContractR7ArgumentRefusals(t *testing.T) {
	repo := contractR6Repo(t)
	before := contractR6Snapshot(t, repo)
	sha := contractR6SHA("1")
	const lensMissing = "review lens-context requires the exact provider-issued repository context, lineage, target, expected revision, and lens carried by the collect transition; run `lsh review lens-context --help` for the closed command form"
	const planMissing = "review capture-correction-plan requires --lineage, --target, --expected-revision, --request-hash, and positive --correction-lines"
	const unachMissing = "review capture-unachievable requires --lineage, --target, --expected-revision, and --request-hash; `lsh review status --contract lsh.review-integration/v2 --next-transition` prints the exact bindings"
	const unachReason = "review capture-unachievable requires --reason unless --withdraw=true is set; `lsh review status --contract lsh.review-integration/v2 --next-transition` prints the exact bindings"
	const unachWithdraw = "review capture-unachievable --withdraw=true cannot be combined with --reason or --detail: a withdrawal retracts the exact recorded declaration and carries no new evidence"
	const binding = "rctx2_binding_unusable: provider-issued review repository context operation failed; cause: invalid rctx2 repository context; the handle is structurally invalid or does not match the supplied repository and binding; verify --cwd, then refresh the exact native next_transition without reconstructing its tokens"
	missingLineage := `no compact facade review lineage "review-x" was found; run lsh review start --lineage review-x to begin a fresh compact review`

	lensBase := []string{"--cwd", repo, "--repository-context", "handle", "--lineage", "review-x", "--target", sha, "--expected-revision", sha, "--lens", "review-risk"}
	planBase := []string{"--cwd", repo, "--lineage", "review-x", "--target", sha, "--expected-revision", sha, "--request-hash", sha, "--correction-lines", "3"}
	unachBase := []string{"--cwd", repo, "--lineage", "review-x", "--target", sha, "--expected-revision", sha, "--request-hash", sha}
	with := func(base []string, extra ...string) []string { return append(append([]string{}, base...), extra...) }
	without := func(base []string, flag string) []string {
		var out []string
		for i := 0; i < len(base); i++ {
			if base[i] == flag {
				i++
				continue
			}
			out = append(out, base[i])
		}
		return out
	}
	blank := func(base []string, flag string) []string { return with(without(base, flag), flag, "  ") }

	cases := []struct {
		name string
		run  func([]string, io.Writer) error
		args []string
		want string
		code string
	}{
		{"lens positional", RunReviewLensContext, with(lensBase, "extra"), lensMissing, "invalid_request"},
		{"lens no context", RunReviewLensContext, blank(lensBase, "--repository-context"), lensMissing, "invalid_request"},
		{"lens no lens", RunReviewLensContext, blank(lensBase, "--lens"), lensMissing, "invalid_request"},
		{"lens no lineage", RunReviewLensContext, blank(lensBase, "--lineage"), lensMissing, "invalid_request"},
		{"lens no target", RunReviewLensContext, without(lensBase, "--target"), lensMissing, "invalid_request"},
		{"lens no revision", RunReviewLensContext, without(lensBase, "--expected-revision"), lensMissing, "invalid_request"},
		{"lens bogus handle", RunReviewLensContext, lensBase, binding, "invalid_request"},
		{"plan positional", RunReviewCaptureCorrectionPlan, with(planBase, "extra"), planMissing, "invalid_request"},
		{"plan no lineage", RunReviewCaptureCorrectionPlan, blank(planBase, "--lineage"), planMissing, "invalid_request"},
		{"plan no target", RunReviewCaptureCorrectionPlan, without(planBase, "--target"), planMissing, "invalid_request"},
		{"plan no revision", RunReviewCaptureCorrectionPlan, without(planBase, "--expected-revision"), planMissing, "invalid_request"},
		{"plan no request hash", RunReviewCaptureCorrectionPlan, without(planBase, "--request-hash"), planMissing, "invalid_request"},
		{"plan zero lines", RunReviewCaptureCorrectionPlan, with(without(planBase, "--correction-lines"), "--correction-lines", "0"), planMissing, "invalid_request"},
		{"plan negative lines", RunReviewCaptureCorrectionPlan, with(without(planBase, "--correction-lines"), "--correction-lines", "-2"), planMissing, "invalid_request"},
		{"plan missing lineage", RunReviewCaptureCorrectionPlan, planBase, missingLineage, "invalid_request"},
		{"plan bogus handle", RunReviewCaptureCorrectionPlan, with(planBase, "--repository-context", "handle"), binding, "invalid_request"},
		{"unach positional", RunReviewCaptureUnachievable, with(unachBase, "--reason", "r", "extra"), unachMissing, "invalid_request"},
		{"unach no request hash", RunReviewCaptureUnachievable, with(without(unachBase, "--request-hash"), "--reason", "r"), unachMissing, "invalid_request"},
		{"unach no revision", RunReviewCaptureUnachievable, with(blank(unachBase, "--expected-revision"), "--reason", "r"), unachMissing, "invalid_request"},
		{"unach no reason", RunReviewCaptureUnachievable, unachBase, unachReason, "invalid_request"},
		{"unach blank reason", RunReviewCaptureUnachievable, with(unachBase, "--reason", " "), unachReason, "invalid_request"},
		{"unach withdraw reason", RunReviewCaptureUnachievable, with(unachBase, "--withdraw", "--reason", "r"), unachWithdraw, "invalid_request"},
		{"unach withdraw detail", RunReviewCaptureUnachievable, with(unachBase, "--withdraw=true", "--detail", "d"), unachWithdraw, "invalid_request"},
		{"unach detail over", RunReviewCaptureUnachievable, with(unachBase, "--reason", "r", "--detail", strings.Repeat("d", 513)), "review capture-unachievable --detail exceeds 512 bytes", "invalid_request"},
		{"unach detail trimmed fits", RunReviewCaptureUnachievable, with(unachBase, "--reason", "r", "--detail", " "+strings.Repeat("d", 512)+" "),
			`resolve reviewing authority for lineage "review-x" under repository "` + repo + `": ` + missingLineage, "invalid_request"},
		{"unach missing lineage", RunReviewCaptureUnachievable, with(unachBase, "--reason", "r"),
			`resolve reviewing authority for lineage "review-x" under repository "` + repo + `": ` + missingLineage, "invalid_request"},
		{"unach withdraw missing lineage", RunReviewCaptureUnachievable, with(unachBase, "--withdraw"),
			`resolve reviewing authority for lineage "review-x" under repository "` + repo + `": ` + missingLineage, "invalid_request"},
		{"unach bogus handle", RunReviewCaptureUnachievable, with(unachBase, "--reason", "r", "--repository-context", "handle"), binding, "invalid_request"},
		{"ack positional", RunReviewAcknowledgeApproved, []string{"x"}, `unexpected review acknowledge-approved argument "x"`, ""},
		{"ack missing", RunReviewAcknowledgeApproved, []string{"--lineage", "l", "--target", "t", "--expected-revision", "r"}, "review acknowledge-approved requires --lineage, --target, --expected-revision, and --token", ""},
		{"ack malformed token", RunReviewAcknowledgeApproved, []string{"--cwd", repo, "--lineage", "l", "--target", sha, "--expected-revision", sha, "--token", "k"}, "approved acknowledgement token is malformed", ""},
	}
	for _, tc := range cases {
		var out bytes.Buffer
		err := tc.run(tc.args, &out)
		if contractR7ErrorText(err) != tc.want || contractR7Code(err) != tc.code || out.Len() != 0 {
			t.Errorf("%s:\n got %q (code %q, stdout %q)\nwant %q (code %q)", tc.name, contractR7ErrorText(err), contractR7Code(err), out.String(), tc.want, tc.code)
		}
	}
	// Outside a Git repository the plain root resolution error is wrapped, not classified.
	var out bytes.Buffer
	err := RunReviewCaptureUnachievable(with(without(unachBase, "--cwd"), "--cwd", t.TempDir(), "--reason", "r"), &out)
	if !strings.HasPrefix(contractR7ErrorText(err), "resolve review repository root: ") || contractR7Code(err) != "" {
		t.Fatalf("unachievable outside git = %v", err)
	}
	if after := contractR6Snapshot(t, repo); after != before {
		t.Fatalf("refusals changed the repository:\n%s\n---\n%s", before, after)
	}
}

func TestContractR7LensContextFrozenValues(t *testing.T) {
	if reviewLensContextTimeout != 120*time.Second || reviewLensContextByteBudget != 4<<20 {
		t.Fatalf("timeout %v budget %d", reviewLensContextTimeout, reviewLensContextByteBudget)
	}
	for _, runtime := range []string{"claude-code", "", "unknown-runtime"} {
		if got := reviewLensContextRuntimeBudget(runtime); got != 200<<10 {
			t.Errorf("runtime budget %q = %d", runtime, got)
		}
	}
	if reviewEffectiveRuntime("claude-code", "other") != "claude-code" || reviewEffectiveRuntime("", "frozen") != "frozen" || reviewEffectiveRuntime("", "") != "" {
		t.Fatal("reviewEffectiveRuntime precedence")
	}
	markers := map[string]string{
		reviewLensContextBindingHeader: "LSH_REVIEW_BINDING", reviewLensContextContextHeader: "LSH_REVIEW_CONTEXT",
		reviewLensContextTerminator: "LSH_REVIEW_CONTEXT_END", reviewLensContextNameStatus: "LSH_REVIEW_NAME_STATUS",
		reviewLensContextNumstat: "LSH_REVIEW_NUMSTAT", reviewLensContextInstruction: "LSH_REVIEW_INSTRUCTION",
		reviewLensContextResultSchema: "LSH_REVIEW_RESULT_SCHEMA", reviewLensContextPatch: "LSH_REVIEW_PATCH",
		reviewLensContextGenerated: "LSH_REVIEW_GENERATED",
	}
	for got, want := range markers {
		if got != want {
			t.Errorf("marker %q, want %q", got, want)
		}
	}
	actions := map[string]string{
		reviewLensContextRefreshAction: "ask the parent orchestrator to refresh the exact native next transition by running " + contractR7RefreshCommand + ", then run this operation again with the tokens it returns",
		reviewLensContextBudgetAction: "immutable candidate evidence is never truncated and retrying this candidate cannot succeed; split the candidate into a chained sequence of smaller reviewable commits, each under the budget, then refresh the exact native next transition by running " +
			contractR7RefreshCommand + " and execute the returned transition for the reduced scope",
		reviewLensContextStartBudgetRefreshCommand: "lsh review status --contract lsh.review-integration/v2 --next-transition --base-ref HEAD~1 --committed-only",
		reviewLensContextStartBudgetAction: "no review authority was created, so nothing has to be abandoned or repaired; immutable candidate evidence is never truncated and retrying this exact candidate cannot succeed, so split it into a chained sequence of smaller reviewable commits, each under the budget; " +
			"from the repository with a smaller commit checked out, refresh the exact native next transition by running `lsh review status --contract lsh.review-integration/v2 --next-transition --base-ref HEAD~1 --committed-only` and execute the returned transition for the reduced scope",
		reviewLensContextStartRequestBudgetAction: "no review authority was created, so nothing has to be abandoned or repaired; the candidate alone fits the budget and the --request-context file is the oversized part, and it is never truncated, so shorten the request file or omit --request-context, then run this same review start again",
		reviewLensContextStartRequestShareAction:  "; the --request-context file counts against the same budget, so also shorten it or omit the flag",
		reviewLensContextEmptyPatchAction: "one content-changing path produced no patch bytes at all, which no legitimate candidate does; refresh the exact native next transition by running " + contractR7RefreshCommand +
			" and run this operation again, and if the same path keeps producing no patch treat it as a native inspection defect and stop retrying",
		reviewLensContextDeadlineAction: "refresh the exact native next transition by running " + contractR7RefreshCommand +
			", then execute the returned transition once; if the same lens slot reaches the same deadline again, an identical retry cannot change its frozen scope or deadline, so split the candidate into a chained sequence of smaller reviewable commits, then refresh the exact native next transition by running " +
			contractR7RefreshCommand + " and execute the returned transition for the reduced scope",
		reviewLensContextConflictAction: "this frozen lens slot already recorded a reviewer context produced by a different mechanism, and audit history is never rewritten; produce this lens context by the same mechanism that already recorded one, or start a review for a fresh candidate by running " + contractR7RefreshCommand,
		reviewLensContextCollectionClosedAction: "reviewer lens context is produced only while its capture is still open; a capture already closed to correction, validation, escalation, or approval has no lens-context tokens to refresh -- run " +
			contractR7RefreshCommand + " and read the admitted findings from its next_transition.correction_request.findings instead of retrying lens-context",
	}
	for got, want := range actions {
		if got != want {
			t.Errorf("action drifted:\n got %q\nwant %q", got, want)
		}
	}
	reasons := []struct {
		got  reviewPreflightReason
		want reviewPreflightReason
	}{
		{reviewLensContextStartBudgetReason, reviewPreflightReason{Code: "lens_context_budget_exceeded", NextAction: "stop",
			Message: "The candidate's complete reviewer evidence exceeds the native context budget, so no review authority was created; review this change as smaller candidates that each fit under it."}},
		{reviewLensContextStartRequestBudgetReason, reviewPreflightReason{Code: "lens_context_budget_exceeded", NextAction: "stop",
			Message: "The candidate fits the native context budget, but with the --request-context file it does not, so no review authority was created; shorten the request file or omit --request-context."}},
		{reviewCorrectionContextBudgetReason, reviewPreflightReason{Code: "correction_context_budget_exceeded", NextAction: "stop",
			Message: "The correction evidence and its recorded findings exceed the native context budget, so the targeted validation run cannot be assembled; this review authority has to be released instead of retried."}},
		{reviewProviderCaptureBudgetReason, reviewPreflightReason{Code: "lens_context_budget_exceeded", NextAction: "stop",
			Message: "The provider role request exceeds the native context budget and is never truncated, so retrying this candidate cannot succeed."}},
	}
	for _, reason := range reasons {
		if !reflect.DeepEqual(reason.got, reason.want) {
			t.Errorf("reason drifted:\n got %+v\nwant %+v", reason.got, reason.want)
		}
	}
	// No lens selected: the START budget guard has nothing to measure.
	if err := reviewLensContextCompactAtomicStartBudgetRefusal(context.Background(), t.TempDir(), reviewtransaction.CompactAtomicStartRequest{}); err != nil {
		t.Fatalf("zero-lens START budget refusal = %v", err)
	}
}

func TestContractR7LensContextRefusalShapes(t *testing.T) {
	err := reviewLensContextRefusal("code_x", "do y")
	if contractR7ErrorText(err) != contractR7LensText("code_x", "do y") || contractR7Code(err) != "invalid_request" || contractR7LensCode(err) != "code_x" {
		t.Fatalf("refusal = %v code %q", err, contractR7Code(err))
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	expired, cancelExpired := context.WithDeadline(context.Background(), time.Unix(1, 0))
	defer cancelExpired()
	cases := []struct {
		ctx  context.Context
		err  error
		want string
	}{
		{context.Background(), errors.New("x"), contractR7LensText("lens_context_inspection_failed", reviewLensContextRefreshAction)},
		{context.Background(), fmt.Errorf("w: %w", context.DeadlineExceeded), contractR7LensText("lens_context_deadline_exceeded", reviewLensContextDeadlineAction)},
		{context.Background(), fmt.Errorf("w: %w", context.Canceled), contractR7LensText("lens_context_canceled", reviewLensContextRefreshAction)},
		{canceled, errors.New("x"), contractR7LensText("lens_context_canceled", reviewLensContextRefreshAction)},
		// Deadline wins over cancellation.
		{expired, context.Canceled, contractR7LensText("lens_context_deadline_exceeded", reviewLensContextDeadlineAction)},
	}
	for i, tc := range cases {
		if got := contractR7ErrorText(reviewLensContextInspectionFailure(tc.ctx, tc.err)); got != tc.want {
			t.Errorf("case %d: %q", i, got)
		}
	}
	if reviewLensContextDeadline(context.Background(), errors.New("x")) != nil || reviewLensContextDeadline(context.Background(), nil) != nil {
		t.Fatal("deadline classification invented a cancellation")
	}

	// Cleanup: a clean close keeps the result; a failed close discards it.
	opErr := errors.New("op")
	closeErr := errors.New("close")
	if value, err := reviewLensContextCleanup(context.Background(), "v", nil, func() error { return nil }); value != "v" || err != nil {
		t.Fatal("clean close")
	}
	if value, err := reviewLensContextCleanup(context.Background(), "v", opErr, func() error { return nil }); value != "v" || err != opErr {
		t.Fatal("operation error with clean close keeps the value")
	}
	if value, err := reviewLensContextCleanup(context.Background(), "v", opErr, func() error { return closeErr }); value != "" || !errors.Is(err, opErr) || !errors.Is(err, closeErr) || contractR7ErrorText(err) != "op\nclose" {
		t.Fatalf("joined = %q %v", value, err)
	}
	value, err := reviewLensContextCleanup(canceled, []byte("v"), nil, func() error { return closeErr })
	if value != nil || !errors.Is(err, closeErr) || contractR7LensCode(err) != "lens_context_inspection_failed" ||
		contractR7ErrorText(err) != contractR7LensText("lens_context_inspection_failed", reviewLensContextRefreshAction)+"\nclose" {
		t.Fatalf("cleanup-only failure = %q %v", value, err)
	}

	// Selected order is recovered from the lens alone.
	if order, err := reviewLensContextSelectedOrder([]string{"a", "b", "c"}, "c"); order != 2 || err != nil {
		t.Fatal("order")
	}
	if _, err := reviewLensContextSelectedOrder([]string{"a"}, "b"); contractR7ErrorText(err) != contractR7LensText("lens_context_lens_not_selected", reviewLensContextRefreshAction) {
		t.Fatalf("not selected = %v", err)
	}
	if _, err := reviewLensContextSelectedOrder([]string{"a", "b", "a"}, "a"); contractR7ErrorText(err) != contractR7LensText("lens_context_lens_ambiguous", reviewLensContextRefreshAction) {
		t.Fatalf("ambiguous = %v", err)
	}
}

func TestContractR7NumstatAndGeneratedPolicy(t *testing.T) {
	manifest := []reviewtransaction.ChangedPathManifestEntry{{Path: "a.txt"}, {Path: "b\tc"}}
	stats, err := reviewLensContextParseNumstat([]byte("3\t1\ta.txt\n\n-\t-\t\"b\\tc\"\n"), manifest)
	if err != nil || !reflect.DeepEqual(stats, map[string]reviewLensContextNumstatEntry{
		"a.txt": {additions: 3, deletions: 1}, "b\tc": {binary: true},
	}) {
		t.Fatalf("stats = %+v %v", stats, err)
	}
	one := []reviewtransaction.ChangedPathManifestEntry{{Path: "a"}}
	cases := map[string]string{
		"x\n":              `immutable numstat metadata is malformed: "x"`,
		"1\t1\t\"a\n":      `decode immutable numstat path "\"a": invalid syntax`,
		"1\t1\tz\n":        `immutable numstat metadata names unexpected path "z"`,
		"1\t1\ta\n1\t1\ta": `immutable numstat metadata repeats path "a"`,
		"-\t1\ta\n":        `immutable numstat metadata has incomplete binary counts for "a"`,
		"x\t1\ta\n":        `immutable numstat additions for "a" are invalid`,
		"-1\t1\ta\n":       `immutable numstat additions for "a" are invalid`,
		"1\t-2\ta\n":       `immutable numstat deletions for "a" are invalid`,
		"":                 `immutable numstat metadata covers 0 paths, want 1`,
	}
	for payload, want := range cases {
		if _, err := reviewLensContextParseNumstat([]byte(payload), one); contractR7ErrorText(err) != want {
			t.Errorf("%q: %v", payload, err)
		}
	}
	omits := map[reviewtransaction.ChangedPathManifestEntry]bool{
		{Path: "gen.pb.go", Generated: true}:   true,
		{Path: "x/go.sum", Generated: true}:    false,
		{Path: "yarn.lock", Generated: true}:   false,
		{Path: "handwritten.go"}:               false,
		{Path: "Cargo.lock", Generated: false}: false,
	}
	for entry, want := range omits {
		if reviewLensContextOmitsContent(entry) != want {
			t.Errorf("omits %+v != %v", entry, want)
		}
	}
	entry := reviewtransaction.ChangedPathManifestEntry{Path: "gen.pb.go", Generated: true}
	frozen := reviewtransaction.FrozenCandidateContext{ChangedPathManifest: []reviewtransaction.ChangedPathManifestEntry{entry}}
	if _, err := reviewLensContextGeneratedSummaryFor(0, entry, frozen, nil); contractR7ErrorText(err) != "generated path has no immutable blob identities" {
		t.Fatalf("summary without ids = %v", err)
	}
	summary := reviewLensContextGeneratedSummary{}
	wantKeys := []string{"path", "status", "additions", "deletions", "old_mode", "new_mode", "deleted", "type_changed", "mode_only",
		"intended_untracked", "binary", "old_object_id", "new_object_id", "generated", "content_omitted", "content_disclosure"}
	if keys := contractR7Keys(t, contractR7Marshal(t, summary)); !reflect.DeepEqual(keys, wantKeys) {
		t.Fatalf("summary keys = %v", keys)
	}
}

func TestContractR7LensContextBlockLayout(t *testing.T) {
	entry := reviewtransaction.ChangedPathManifestEntry{Path: "a.txt", Status: "M"}
	var calls []string
	inspector := contractR7Inspector{
		frozen: reviewtransaction.FrozenCandidateContext{BaseTree: "base", CandidateTree: "cand", ChangedPathManifest: []reviewtransaction.ChangedPathManifestEntry{entry}},
		payloads: map[string][]byte{
			"name-status -1": []byte("M\ta.txt\n"), "numstat -1": []byte("1\t0\ta.txt\n"), "patch 0": []byte("\n diff --git a/a.txt b/a.txt\n+x\n\n"),
		},
		calls: &calls,
	}
	binding := contractR7Binding()
	binding.requestContext = "please fix\n"
	block, err := contractR7Block(inspector, binding, "claude-code")
	if err != nil {
		t.Fatal(err)
	}
	text := string(block)
	bindingLine := `LSH_REVIEW_BINDING {"lineage":"lin","target":"tgt","lens":"review-risk","order":0,"revision":"rev","repository_context":"ctx","subject_hash":"sub"}` + "\n"
	if !strings.HasPrefix(text, bindingLine+`LSH_REVIEW_CONTEXT {"schema":"lsh.review-capture-preflight/v1","capability":"review.native_capture_preflight","lineage_id":"lin","target_identity":"tgt","lens":"review-risk","selected_order":0,"artifact_subject":`) {
		t.Fatalf("header lines:\n%s", text[:min(len(text), 600)])
	}
	contextLine := strings.SplitN(text, "\n", 3)[1]
	var preflight map[string]any
	if err := json.Unmarshal([]byte(strings.TrimPrefix(contextLine, "LSH_REVIEW_CONTEXT ")), &preflight); err != nil || preflight["base_tree"] != "base" || preflight["candidate_tree"] != "cand" {
		t.Fatalf("context line = %s", contextLine)
	}
	if _, present := preflight["repository_root"]; present {
		t.Fatal("lens block leaked a repository root")
	}
	title, focus, _ := reviewtransaction.LensMandate("review-risk")
	instruction, err := reviewLensContextInstructionText(binding, 1)
	wantInstruction := fmt.Sprintf(contractR7InstructionTemplate, title, focus, "LSH_REVIEW_PATCH", 1, "LSH_REVIEW_CONTEXT",
		reviewerprovider.SeverityRules, reviewRequestContextInstruction("please fix\n"), "LSH_REVIEW_RESULT_SCHEMA")
	if err != nil || instruction != wantInstruction {
		t.Fatalf("instruction:\n%s", instruction)
	}
	if plain, _ := reviewLensContextInstructionText(contractR7Binding(), 7); plain != fmt.Sprintf(contractR7InstructionTemplate, title, focus,
		"LSH_REVIEW_PATCH", 7, "LSH_REVIEW_CONTEXT", reviewerprovider.SeverityRules, "", "LSH_REVIEW_RESULT_SCHEMA") {
		t.Fatalf("instruction without request:\n%s", plain)
	}
	wantTail := "LSH_REVIEW_INSTRUCTION\n" + strings.TrimSpace(instruction) + "\nLSH_REVIEW_INSTRUCTION_END\n" +
		"LSH_REVIEW_REQUEST_CONTEXT\nplease fix\nLSH_REVIEW_REQUEST_CONTEXT_END\n" +
		"LSH_REVIEW_RESULT_SCHEMA\n" + strings.TrimSpace(reviewtransaction.ReviewerResultSchema) + "\nLSH_REVIEW_RESULT_SCHEMA_END\n" +
		"LSH_REVIEW_NAME_STATUS\nM\ta.txt\nLSH_REVIEW_NAME_STATUS_END\n" +
		"LSH_REVIEW_NUMSTAT\n1\t0\ta.txt\nLSH_REVIEW_NUMSTAT_END\n" +
		"LSH_REVIEW_PATCH 0 a.txt\ndiff --git a/a.txt b/a.txt\n+x\nLSH_REVIEW_PATCH_END\n" +
		"LSH_REVIEW_CONTEXT_END\n"
	if lines := strings.SplitN(text, "\n", 3); lines[2] != wantTail {
		t.Fatalf("block body:\n%q\nwant\n%q", lines[2], wantTail)
	}
	if want := []string{`name-status -1 ""`, `numstat -1 ""`, `patch 0 ""`}; !reflect.DeepEqual(calls, want) {
		t.Fatalf("inspect calls = %v", calls)
	}

	// No request context: no request section; an empty discovery body renders a blank line.
	empty := contractR7Inspector{payloads: map[string][]byte{}}
	block, err = contractR7Block(empty, contractR7Binding(), "")
	if err != nil || strings.Contains(string(block), "LSH_REVIEW_REQUEST_CONTEXT") ||
		!strings.HasSuffix(string(block), "LSH_REVIEW_NAME_STATUS\n\nLSH_REVIEW_NAME_STATUS_END\nLSH_REVIEW_NUMSTAT\n\nLSH_REVIEW_NUMSTAT_END\nLSH_REVIEW_CONTEXT_END\n") {
		t.Fatalf("empty block = %q %v", block, err)
	}
	// Unknown lens: no mandate, typed not-selected refusal.
	unknown := contractR7Binding()
	unknown.Lens = "review-unknown"
	if _, err := contractR7Block(empty, unknown, ""); contractR7ErrorText(err) != contractR7LensText("lens_context_lens_not_selected", reviewLensContextRefreshAction) {
		t.Fatalf("unknown lens = %v", err)
	}
}

func TestContractR7LensContextBlockRefusals(t *testing.T) {
	manifest := func(entries ...reviewtransaction.ChangedPathManifestEntry) reviewtransaction.FrozenCandidateContext {
		return reviewtransaction.FrozenCandidateContext{ChangedPathManifest: entries}
	}
	numstat := func(paths ...string) []byte {
		var out strings.Builder
		for _, path := range paths {
			out.WriteString("1\t1\t" + path + "\n")
		}
		return []byte(out.String())
	}
	cases := []struct {
		name      string
		inspector contractR7Inspector
		want      string
	}{
		{"empty patch", contractR7Inspector{frozen: manifest(reviewtransaction.ChangedPathManifestEntry{Path: "a"}),
			payloads: map[string][]byte{"numstat -1": numstat("a"), "patch 0": []byte(" \n\t")}},
			contractR7LensText("lens_context_empty_patch", reviewLensContextEmptyPatchAction)},
		{"mode-only empty patch", contractR7Inspector{frozen: manifest(reviewtransaction.ChangedPathManifestEntry{Path: "a", ModeOnly: true}),
			payloads: map[string][]byte{"numstat -1": numstat("a")}}, "<nil>"},
		{"deleted empty patch", contractR7Inspector{frozen: manifest(reviewtransaction.ChangedPathManifestEntry{Path: "a", Deleted: true}),
			payloads: map[string][]byte{"numstat -1": numstat("a")}}, "<nil>"},
		{"generated without ids", contractR7Inspector{frozen: manifest(reviewtransaction.ChangedPathManifestEntry{Path: "gen.go", Generated: true}),
			payloads: map[string][]byte{"numstat -1": numstat("gen.go")}},
			contractR7LensText("lens_context_inspection_failed", reviewLensContextRefreshAction)},
		{"lockfile keeps its patch", contractR7Inspector{frozen: manifest(reviewtransaction.ChangedPathManifestEntry{Path: "go.sum", Generated: true}),
			payloads: map[string][]byte{"numstat -1": numstat("go.sum"), "patch 0": []byte("+h1")}}, "<nil>"},
		{"numstat mismatch", contractR7Inspector{frozen: manifest(reviewtransaction.ChangedPathManifestEntry{Path: "a"}),
			payloads: map[string][]byte{"numstat -1": numstat("b")}},
			contractR7LensText("lens_context_inspection_failed", reviewLensContextRefreshAction)},
		{"inspect failure", contractR7Inspector{failures: map[string]error{"name-status -1": errors.New("git broke")}},
			contractR7LensText("lens_context_inspection_failed", reviewLensContextRefreshAction)},
		{"inspect canceled", contractR7Inspector{failures: map[string]error{"numstat -1": fmt.Errorf("x: %w", context.Canceled)}},
			contractR7LensText("lens_context_canceled", reviewLensContextRefreshAction)},
		{"inspect deadline", contractR7Inspector{failures: map[string]error{"name-status -1": context.DeadlineExceeded}},
			contractR7LensText("lens_context_deadline_exceeded", reviewLensContextDeadlineAction)},
		{"over budget", contractR7Inspector{frozen: manifest(reviewtransaction.ChangedPathManifestEntry{Path: "a"}),
			payloads: map[string][]byte{"numstat -1": numstat("a"), "patch 0": bytes.Repeat([]byte("x"), 200<<10)}},
			contractR7LensText("lens_context_budget_exceeded", reviewLensContextBudgetAction)},
	}
	for _, tc := range cases {
		block, err := contractR7Block(tc.inspector, contractR7Binding(), "claude-code")
		if contractR7ErrorText(err) != tc.want || (err != nil) != (block == nil) {
			t.Errorf("%s: %v", tc.name, err)
		}
		if err != nil && !reviewIsLensContextBudgetRefusal(err) == strings.HasPrefix(tc.want, "lens_context_budget_exceeded") {
			t.Errorf("%s: budget predicate disagrees", tc.name)
		}
	}
}

func TestContractR7ResolveLensAuthority(t *testing.T) {
	sha := contractR6SHA("2")
	reviewing := reviewtransaction.CompactState{
		LineageID: "lin", State: reviewtransaction.StateReviewing, CapturePhaseRevision: "rev",
		InitialSnapshot: reviewtransaction.Snapshot{Identity: sha}, SelectedLenses: []string{"review-risk", "review-readability"},
	}
	type outcome struct {
		resolveErr  error
		discoverErr error
		state       reviewtransaction.CompactState
		prepareErr  error
	}
	var prepared []string
	closed := 0
	deps := func(o outcome) reviewLensContextDeps {
		d := reviewLensContextDependencies()
		d.resolve = func(_ context.Context, repo, handle string, requested reviewtransaction.ReviewRepositoryContextBinding) (string, reviewtransaction.ReviewRepositoryContextBinding, error) {
			if o.resolveErr != nil {
				return "", reviewtransaction.ReviewRepositoryContextBinding{}, o.resolveErr
			}
			return "/root", reviewtransaction.ReviewRepositoryContextBinding{LineageID: "lin", TargetIdentity: sha, Revision: "rev"}, nil
		}
		d.discover = func(_ context.Context, root, lineage string, _ bool) (reviewtransaction.CompactStore, reviewtransaction.CompactRecord, error) {
			if o.discoverErr != nil {
				return reviewtransaction.CompactStore{}, reviewtransaction.CompactRecord{}, o.discoverErr
			}
			return reviewtransaction.CompactStore{Dir: "/store"}, reviewtransaction.CompactRecord{State: o.state}, nil
		}
		d.prepare = func(builder reviewtransaction.SnapshotBuilder, _ context.Context, snapshot reviewtransaction.Snapshot) (reviewLensCandidateInspector, error) {
			prepared = append(prepared, builder.Repo+" "+snapshot.Identity)
			if o.prepareErr != nil {
				return nil, o.prepareErr
			}
			return contractR7Inspector{closed: &closed}, nil
		}
		return d
	}
	with := func(edit func(*reviewtransaction.CompactState)) reviewtransaction.CompactState {
		state := reviewing
		state.SelectedLenses = append([]string(nil), reviewing.SelectedLenses...)
		edit(&state)
		return state
	}
	refresh := reviewLensContextRefreshAction
	cases := []struct {
		name string
		o    outcome
		lens string
		want string
	}{
		{"resolve failure", outcome{resolveErr: errors.New("nope")}, "review-risk",
			"repository_context_unavailable: provider-issued review repository context operation failed; cause: nope; refresh the exact native next_transition before retrying"},
		{"resolve deadline", outcome{resolveErr: context.DeadlineExceeded}, "review-risk", contractR7LensText("lens_context_deadline_exceeded", reviewLensContextDeadlineAction)},
		{"discover failure", outcome{discoverErr: errors.New("gone")}, "review-risk", contractR7LensText("lens_context_authority_unavailable", refresh)},
		{"discover canceled", outcome{discoverErr: context.Canceled}, "review-risk", contractR7LensText("lens_context_canceled", refresh)},
		{"target drift before state", outcome{state: with(func(s *reviewtransaction.CompactState) {
			s.InitialSnapshot.Identity = "other"
			s.State = reviewtransaction.StateApproved
		})}, "review-risk", contractR7LensText("lens_context_binding_stale", refresh)},
		{"collection closed", outcome{state: with(func(s *reviewtransaction.CompactState) { s.State = reviewtransaction.StateCorrectionRequired })}, "review-risk",
			contractR7LensText("lens_context_unavailable_after_collection", reviewLensContextCollectionClosedAction)},
		{"revision drift", outcome{state: with(func(s *reviewtransaction.CompactState) { s.CapturePhaseRevision = "older" })}, "review-risk",
			contractR7LensText("lens_context_binding_stale", refresh)},
		{"lens not selected", outcome{state: reviewing}, "review-resilience", contractR7LensText("lens_context_lens_not_selected", refresh)},
		{"lens ambiguous", outcome{state: with(func(s *reviewtransaction.CompactState) { s.SelectedLenses = []string{"review-risk", "review-risk"} })}, "review-risk",
			contractR7LensText("lens_context_lens_ambiguous", refresh)},
		{"prepare failure", outcome{state: reviewing, prepareErr: errors.New("tree")}, "review-risk", contractR7LensText("lens_context_inspection_failed", refresh)},
		// An unusable authority cannot derive its artifact subject; the prepared
		// inspector is closed directly before the refusal returns.
		{"subject failure", outcome{state: reviewing}, "review-readability", contractR7LensText("lens_context_inspection_failed", refresh)},
	}
	for _, tc := range cases {
		prepared, closed = nil, 0
		_, err := resolveReviewLensAuthority(context.Background(), deps(tc.o), "/cwd", "handle", tc.lens, reviewtransaction.ReviewRepositoryContextBinding{})
		if contractR7ErrorText(err) != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", tc.name, contractR7ErrorText(err), tc.want)
		}
		if tc.name == "prepare failure" && !reflect.DeepEqual(prepared, []string{"/root " + sha}) {
			t.Errorf("prepare called with %v", prepared)
		}
		if tc.name == "subject failure" && closed != 1 {
			t.Errorf("subject failure closed the inspector %d times", closed)
		}
	}

	// The command trims every token except --cwd before resolving.
	var seen []string
	d := reviewLensContextDependencies()
	d.resolve = func(_ context.Context, repo, handle string, requested reviewtransaction.ReviewRepositoryContextBinding) (string, reviewtransaction.ReviewRepositoryContextBinding, error) {
		seen = []string{repo, handle, requested.LineageID, requested.TargetIdentity, requested.Revision}
		return "", reviewtransaction.ReviewRepositoryContextBinding{}, errors.New("stop")
	}
	payload, err := runReviewLensContext([]string{"--cwd", " /c ", "--repository-context", " h ", "--lineage", " l ", "--target", " t ", "--expected-revision", " r ", "--lens", " review-risk "}, io.Discard, d)
	if payload != nil || !reflect.DeepEqual(seen, []string{" /c ", "h", "l", "t", "r"}) || contractR7Code(err) != "invalid_request" {
		t.Fatalf("seen %q err %v", seen, err)
	}
}

func TestContractR7OpaqueContextFailures(t *testing.T) {
	plain := &reviewOpaqueContextOperationError{Code: "c", Action: "a"}
	withCause := &reviewOpaqueContextOperationError{Code: "c", Action: "a", Cause: "why"}
	if plain.Error() != "c: provider-issued review repository context operation failed; a" ||
		withCause.Error() != "c: provider-issued review repository context operation failed; cause: why; a" {
		t.Fatalf("%q / %q", plain.Error(), withCause.Error())
	}
	chain := fmt.Errorf("outer: %w", fmt.Errorf("mid: %w", errors.New("inner")))
	if got := reviewOpaqueContextCauseChain(chain); got != "outer: mid: inner" {
		t.Fatalf("chain = %q", got)
	}
	if got := reviewOpaqueContextCauseChain(&reviewtransaction.ReviewRepositoryContextV2ResolutionError{}); got != "invalid rctx2 repository context" {
		t.Fatalf("flattened chain = %q", got)
	}
	if got := reviewOpaqueContextCauseChain(nil); got != "" {
		t.Fatalf("nil chain = %q", got)
	}
	long := errors.New(strings.Repeat("é", 600))
	if got := reviewScrubOpaqueContextCause(long); got != strings.Repeat("é", 512)+" (truncated)" {
		t.Fatalf("truncation = %q", got)
	}
	if got := reviewScrubOpaqueContextCause(errors.New(strings.Repeat("é", 512))); got != strings.Repeat("é", 512) {
		t.Fatal("512 runes must not be truncated")
	}

	const hint = "hint: To add an exception for this directory, call:\nhint:\n\tgit config --global --add safe.directory /x\n"
	ownership := func(code int, output string) error {
		return fmt.Errorf("wrapped: %w", &reviewtransaction.GitCommandError{ExitCode: code, Output: output})
	}
	ownershipCases := []struct {
		err  error
		want bool
	}{
		{ownership(128, "fatal: detected dubious ownership in repository at '/x'\n"+hint), true},
		{ownership(128, "fatal: detected dubious ownership in repository at '/x'\r\n"+hint), true},
		{ownership(128, "fatal: unsafe repository ('/x' is owned by someone else)\n"+hint), true},
		{ownership(1, "fatal: detected dubious ownership in repository at '/x'\n"+hint), false},
		{ownership(128, "fatal: detected dubious ownership in repository at '/x'\n"), false},
		{ownership(128, "error: detected dubious ownership in repository at '/x'\n"+hint), false},
		{errors.New("fatal: detected dubious ownership in repository at '/x'\n" + hint), false},
	}
	for i, tc := range ownershipCases {
		if reviewGitOwnershipRefusal(tc.err) != tc.want {
			t.Errorf("ownership case %d != %v", i, tc.want)
		}
	}
	classified := []struct {
		err  error
		want string
	}{
		{ownershipCases[0].err, "git_repository_untrusted: provider-issued review repository context operation failed; Git declined to open the bound repository in this process because it is owned by a different account; lsh never provisions a safe.directory exception and never bypasses that protection. Restart the host process under a Git context that already trusts that repository, then retry the same exact binding"},
		{fmt.Errorf("load: %w", reviewtransaction.ErrCompactAuthorityFromNewerRelease), "review_authority_newer_release: provider-issued review repository context operation failed; cause: load: " +
			reviewtransaction.ErrCompactAuthorityFromNewerRelease.Error() + "; upgrade this lsh, or invoke the newer build directly; an editor plugin resolves lsh from PATH, so run `which -a lsh` and make the newer build the one it finds first"},
		{&reviewtransaction.ReviewRepositoryContextV2ResolutionError{}, "rctx2_resolution_failed: provider-issued review repository context operation failed; cause: invalid rctx2 repository context; inspect the underlying cause; verify --cwd names the intended repository and that its active authority matches the exact native binding; refreshing alone may not repair repository or authority failures"},
		{reviewtransaction.ErrReviewRepositoryContextV2BindingUnusable, "rctx2_binding_unusable: provider-issued review repository context operation failed; cause: " +
			reviewtransaction.ErrReviewRepositoryContextV2BindingUnusable.Error() + "; the handle is structurally invalid or does not match the supplied repository and binding; verify --cwd, then refresh the exact native next_transition without reconstructing its tokens"},
		{errors.New("boom"), "repository_context_unavailable: provider-issued review repository context operation failed; cause: boom; refresh the exact native next_transition before retrying"},
	}
	for _, tc := range classified {
		err := reviewRepositoryContextResolutionFailure(tc.err)
		if contractR7ErrorText(err) != tc.want || contractR7Code(err) != "invalid_request" {
			t.Errorf("classification:\n got %q\nwant %q", contractR7ErrorText(err), tc.want)
		}
	}
	if reviewGitTrustRefusalCode != "git_repository_untrusted" || reviewAuthorityNewerReleaseCode != "review_authority_newer_release" ||
		gitSafeDirectoryHint != "git config --global --add safe.directory " || gitDieExitCode != 128 || reviewOpaqueContextCauseLimit != 512 {
		t.Fatal("opaque context constants drifted")
	}
}

func TestContractR7CorrectionBudgetHelpers(t *testing.T) {
	budget := reviewLensContextRefusal("lens_context_budget_exceeded", "split")
	other := errors.New("unrelated")
	if !reviewIsLensContextBudgetRefusal(fmt.Errorf("a: %w", budget)) || reviewIsLensContextBudgetRefusal(other) ||
		reviewIsLensContextBudgetRefusal(reviewLensContextRefusal("lens_context_empty_patch", "x")) {
		t.Fatal("budget predicate")
	}
	if err := reviewProviderCaptureBudgetRefusal(other); contractR7ErrorText(err) != "unrelated" || contractR7Code(err) != "invalid_request" {
		t.Fatalf("non-budget capture refusal = %v %q", err, contractR7Code(err))
	}
	if err := reviewProviderCaptureBudgetRefusal(budget); contractR7ErrorText(err) != contractR7LensText("lens_context_budget_exceeded", "split") || contractR7Code(err) != "lens_context_budget_exceeded" {
		t.Fatalf("budget capture refusal = %v %q", err, contractR7Code(err))
	}
	if err := reviewCorrectionContextBudgetRefusal(context.Background(), t.TempDir(), "lin", other); contractR7ErrorText(err) != "unrelated" || contractR7Code(err) != "invalid_request" {
		t.Fatalf("non-budget correction refusal = %v", err)
	}
	const preamble = "This candidate's correction evidence plus its recorded findings cannot fit the runtime context budget, and that evidence is never truncated, so no retry of this targeted validation can succeed."
	ineligible := preamble + " This review's authority cannot be released automatically in its current state, so ask a maintainer to inspect it, or run `lsh review mode disable --scope clone --cwd <repo>` (omitting --scope disables it for every repository on the machine) to deliver under ordinary repository policy instead."
	eligible := preamble + " Review authority DOES exist for this work, so it has to be released rather than left in place: run `lsh review abandon --cwd \"/repo\" --lineage \"lin\" --expected-revision \"rv\" --reason operator_disposition --actor <you> --maintainer-authorization <binding>` (run `lsh review abandon` with no flags to print the exact binding template and where every value is read; the frozen candidate it binds is \"si\"). Then review this change as smaller candidates, or run `lsh review mode disable --scope clone --cwd <repo>` (omitting --scope disables it for every repository on the machine) to deliver under ordinary repository policy instead."
	if got := reviewCorrectionContextBudgetAction(reviewtransaction.CompactAbandonEligibility{Revision: "rv"}, "/repo", "lin"); got != ineligible {
		t.Fatalf("ineligible action = %q", got)
	}
	if got := reviewCorrectionContextBudgetAction(reviewtransaction.CompactAbandonEligibility{Eligible: true, Revision: "rv", SnapshotIdentity: "si"}, "/repo", "lin"); got != eligible {
		t.Fatalf("eligible action = %q", got)
	}
	// Outside an authority the eligibility probe fails and the refusal names no command.
	err := reviewCorrectionContextBudgetRefusal(context.Background(), t.TempDir(), "lin", fmt.Errorf("w: %w", budget))
	if contractR7ErrorText(err) != contractR7LensText("correction_context_budget_exceeded", ineligible) || contractR7Code(err) != "correction_context_budget_exceeded" ||
		contractR7LensCode(err) != "correction_context_budget_exceeded" {
		t.Fatalf("correction budget refusal = %v (%q)", err, contractR7Code(err))
	}
	for _, tc := range []struct {
		repo        string
		eligibility *reviewtransaction.CompactAbandonEligibility
	}{
		{" ", &reviewtransaction.CompactAbandonEligibility{Eligible: true}},
		{"/repo", nil},
		{"/repo", &reviewtransaction.CompactAbandonEligibility{}},
	} {
		if reviewCorrectionReleaseContinuation(tc.repo, "a", tc.eligibility) != nil {
			t.Errorf("continuation for %q %+v must be nil", tc.repo, tc.eligibility)
		}
	}
	continuation := reviewCorrectionReleaseContinuation(" /repo x ", " claude-code ", &reviewtransaction.CompactAbandonEligibility{Eligible: true})
	want := &ReviewStopContinuation{
		Operation: "abandon", Command: managedAssetsContinuationExecutable() + " review abandon --cwd '/repo x'", Agent: "claude-code",
		Detail: "Runs the release this stop requires. Printed flagless on purpose: it refuses with the exact binding template and names where every remaining value is read (--lineage, --expected-revision, --actor, --reason and the eight-line --maintainer-authorization), which no producer may invent on a maintainer's behalf.",
	}
	if !reflect.DeepEqual(continuation, want) {
		t.Fatalf("continuation = %+v", continuation)
	}
	if reviewCorrectionContextBudgetCode != "correction_context_budget_exceeded" {
		t.Fatal("code drifted")
	}
}

func TestContractR7ClosureAndOutputShapes(t *testing.T) {
	if reviewLastEventClosureSchema != "lsh.review-last-event-closure/v1" || reviewAcknowledgedSchema != "lsh.review-acknowledged/v1" ||
		reviewCapturePreflightSchema != "lsh.review-capture-preflight/v1" || reviewCapturePreflightCapability != "review.native_capture_preflight" ||
		reviewUnachievableLensCaptureSchema != "lsh.review-capture-unachievable/v1" || reviewUnachievableLensWithdrawalSchema != "lsh.review-capture-unachievable-withdrawal/v1" ||
		reviewCaptureUnachievableCaptureOperation != "review.capture-unachievable" || reviewCaptureCorrectionPlanOperation != "review.capture-correction-plan" ||
		reviewUnachievableLensDetailLimit != 512 || reviewRejectedValidatorCause != "targeted_validator_rejected" ||
		reviewApprovedLastEventAcknowledgementAction != "the approved review completed on the last admitted event and awaits its exact acknowledgement" {
		t.Fatal("frozen identities drifted")
	}
	results := []reviewtransaction.LensResult{}
	full := reviewLastEventClosureResult{
		TargetedValidatorEvidence: &reviewtransaction.CompactTargetedValidatorEvidence{}, Escalation: &reviewtransaction.CompactEscalationEvidence{},
		AdvisoryFindings: &reviewtransaction.AdvisoryFindingSet{}, ReviewerResults: &results,
		StatusContinuation: &ReviewTransitionExecution{}, Acknowledgement: &ReviewTransitionExecution{},
	}
	shapes := []struct {
		value any
		keys  []string
	}{
		{reviewLastEventClosureResult{}, []string{"schema", "operation", "lineage_id", "state", "action", "store_revision"}},
		{full, []string{"schema", "operation", "lineage_id", "state", "action", "targeted_validator_evidence", "escalation", "advisory_findings",
			"reviewer_results", "status_continuation", "acknowledgement", "store_revision"}},
		{reviewCorrectionPlanCaptureResult{}, []string{"schema", "operation", "lineage_id", "target_identity", "request_hash", "correction_lines", "state", "store_revision"}},
		{reviewUnachievableLensCaptureArtifact{}, []string{"schema", "lineage_id", "target_identity", "lens", "selected_order", "reason", "recorded"}},
		{reviewUnachievableLensWithdrawalArtifact{}, []string{"schema", "lineage_id", "target_identity", "withdrawn"}},
		{reviewAcknowledgedResult{}, []string{"schema", "operation", "action", "lineage_id", "target_identity", "consumed_revision", "authority"}},
		{reviewCapturePreflightResult{}, []string{"schema", "capability", "lineage_id", "target_identity", "lens", "selected_order", "artifact_subject", "base_tree", "candidate_tree", "changed_path_manifest"}},
		{reviewCapturePreflightResult{RepositoryRoot: "/r"}, []string{"schema", "capability", "repository_root", "lineage_id", "target_identity", "lens", "selected_order", "artifact_subject", "base_tree", "candidate_tree", "changed_path_manifest"}},
		{contractR7Binding(), []string{"lineage", "target", "lens", "order", "revision", "repository_context", "subject_hash"}},
	}
	for _, shape := range shapes {
		if keys := contractR7Keys(t, contractR7Marshal(t, shape.value)); !reflect.DeepEqual(keys, shape.keys) {
			t.Errorf("%T keys = %v", shape.value, keys)
		}
	}
	// An empty reviewer-results slice is still emitted when the pointer is set.
	if !bytes.Contains(contractR7Marshal(t, full), []byte(`"reviewer_results":[]`)) {
		t.Fatal("empty reviewer results must render as []")
	}

	if got := reviewRejectedValidatorClosureAction("/repo", nil); got != "the targeted validator rejected the correction; maintainer action is informational" {
		t.Fatalf("nil escalation = %q", got)
	}
	if got := reviewRejectedValidatorClosureAction("/repo", &reviewtransaction.CompactEscalationEvidence{Cause: "unknown_causality"}); got != "the targeted validator rejected the correction; maintainer action is informational" {
		t.Fatalf("other cause = %q", got)
	}
	want := "the targeted validator rejected the correction; the lineage is stopped. For read-only maintainer inspection, run ```lsh review repair '--cwd=/r e/`x``y`' --contract=lsh.review-integration/v2 --preflight=true```. Compare a successor-only disposition selector's successor_lineage_id and successor_expected_revision to this closure's lineage_id and store_revision. Only on an exact match, consult `lsh review repair --help`. Preflight neither authorizes nor performs release."
	if got := reviewRejectedValidatorClosureAction("/r e/`x``y`", &reviewtransaction.CompactEscalationEvidence{Cause: "targeted_validator_rejected"}); got != want {
		t.Fatalf("rejected action = %q", got)
	}
	if got := reviewRejectedValidatorPreflightGuidance("/repo", "B"); got != "For read-only maintainer inspection, run `lsh review repair --cwd=/repo --contract=lsh.review-integration/v2 --preflight=true`. Compare a successor-only disposition selector's successor_lineage_id and successor_expected_revision to B. Only on an exact match, consult `lsh review repair --help`. Preflight neither authorizes nor performs release." {
		t.Fatalf("guidance = %q", got)
	}

	ack := reviewApprovedAcknowledgementTransition("/repo", reviewtransaction.ApprovedCompactAcknowledgement{LineageID: "l", TargetIdentity: "t", ExpectedRevision: "r", Token: "k"})
	if string(contractR7Marshal(t, ack)) != `{"operation":"review.acknowledge-approved","command":"lsh review acknowledge-approved --cwd=/repo --lineage=l --target=t --expected-revision=r --token=k","arguments":[{"name":"cwd","value":"/repo","token":"--cwd=/repo"},{"name":"lineage","value":"l","token":"--lineage=l"},{"name":"target","value":"t","token":"--target=t"},{"name":"expected-revision","value":"r","token":"--expected-revision=r"},{"name":"token","value":"k","token":"--token=k"}],"preconditions":[{"name":"state","value":"approved"}],"binding":{"lineage_id":"l","revision":"r","target_identity":"t"}}` {
		t.Fatalf("acknowledgement = %s", contractR7Marshal(t, ack))
	}
	continuations := []struct {
		kind       reviewtransaction.TargetKind
		projection reviewtransaction.Projection
		runtime    model.AgentID
		command    string
	}{
		{reviewtransaction.TargetBaseDiff, reviewtransaction.ProjectionStaged, "claude-code", "lsh review status --cwd=/repo --contract=lsh.review-integration/v2 --next-transition=true --lineage=lin --agent=claude-code --base-ref=bt --committed-only=true"},
		{reviewtransaction.TargetCurrentChanges, reviewtransaction.ProjectionStaged, "", "lsh review status --cwd=/repo --contract=lsh.review-integration/v2 --next-transition=true --lineage=lin --projection=staged"},
		{reviewtransaction.TargetCurrentChanges, "", "claude-code", "lsh review status --cwd=/repo --contract=lsh.review-integration/v2 --next-transition=true --lineage=lin --agent=claude-code"},
		{reviewtransaction.TargetBaseWorkspaceOverlay, reviewtransaction.ProjectionStaged, "claude-code", "lsh review status --cwd=/repo --contract=lsh.review-integration/v2 --next-transition=true --lineage=lin --agent=claude-code --base-ref=bt --workspace-overlay=true --projection=staged"},
		{reviewtransaction.TargetBaseWorkspaceOverlay, "", "", "lsh review status --cwd=/repo --contract=lsh.review-integration/v2 --next-transition=true --lineage=lin --base-ref=bt --workspace-overlay=true"},
	}
	for _, tc := range continuations {
		state := reviewtransaction.CompactState{LineageID: "lin", InitialSnapshot: reviewtransaction.Snapshot{Kind: tc.kind, BaseTree: "bt", Identity: "id", Projection: tc.projection}}
		execution := reviewCorrectionStatusContinuation("/repo", state, "rev", tc.runtime)
		if execution == nil || execution.Operation != "review.status" || execution.Command != tc.command ||
			!reflect.DeepEqual(execution.Preconditions, []ReviewTransitionArgument{{Name: "state", Value: "correction_required"}}) ||
			execution.Binding != (ReviewTransitionBinding{LineageID: "lin", Revision: "rev", TargetIdentity: "id"}) {
			t.Errorf("%s/%s: %+v", tc.kind, tc.projection, execution)
		}
	}
	if reviewCorrectionStatusContinuation("/repo", reviewtransaction.CompactState{InitialSnapshot: reviewtransaction.Snapshot{Kind: "fix_diff"}}, "rev", "") != nil {
		t.Fatal("unknown kind must yield no continuation")
	}
}

func TestContractR7ClosureRefusals(t *testing.T) {
	missing := reviewtransaction.CompactStore{Dir: filepath.Join(t.TempDir(), "absent")}
	if !reviewLastCapturedLensClosureSuperseded(missing, reviewtransaction.CompactRecord{Revision: "r"}) {
		t.Fatal("a removed store means a sibling closed the review")
	}
	_, err := closeCorrectionOnCapturedValidator(context.Background(), t.TempDir(), missing, reviewtransaction.CompactRecord{},
		reviewtransaction.Snapshot{}, reviewtransaction.TargetedValidationRequest{}, reviewtransaction.ScopedValidationResult{})
	if contractR7ErrorText(err) != "targeted validator result does not bind the correction request" {
		t.Fatalf("unbound validator = %v", err)
	}
	_, err = newCorrectionCapturedValidatorClosure("/repo", reviewtransaction.CompactState{State: reviewtransaction.StateEscalated}, "r", reviewtransaction.TargetedValidationRequest{})
	if contractR7ErrorText(err) != "targeted validator closure does not bind an escalated correction" {
		t.Fatalf("unbound closure = %v", err)
	}
}

func TestContractR7GeneratedSummaryLine(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeGeneratedSummaryCandidateFixture(t, repo)
	block := runGeneratedSummaryLensContext(t, repo, "contract-r7-generated")
	const path = "internal/render/testdata/golden/rendered.golden"
	index := lensContextManifestIndex(t, block, path)
	header := fmt.Sprintf("\nLSH_REVIEW_GENERATED %d %s\n", index, path)
	_, after, found := strings.Cut(block, header)
	if !found {
		t.Fatalf("no generated section header %q", header)
	}
	line, rest, _ := strings.Cut(after, "\n")
	if !strings.HasPrefix(rest, "LSH_REVIEW_GENERATED_END\n") {
		t.Fatalf("generated section is not one line: %q", after[:min(len(after), 400)])
	}
	var summary reviewLensContextGeneratedSummary
	if err := json.Unmarshal([]byte(line), &summary); err != nil {
		t.Fatal(err)
	}
	oldID, newID := summary.OldObjectID, summary.NewObjectID
	want := reviewLensContextGeneratedSummary{
		Path: path, Status: "A", Additions: 1, Deletions: 0, OldMode: summary.OldMode, NewMode: "100644",
		OldObjectID: oldID, NewObjectID: newID, Generated: true, ContentOmitted: true,
		Disclosure: "the reviewer did not receive and did not examine content hunks; blob IDs identify bytes, not their correctness",
	}
	if summary != want || len(newID) < 40 || string(contractR7Marshal(t, want)) != line {
		t.Fatalf("generated summary = %s", line)
	}
	if strings.Contains(block, fmt.Sprintf("LSH_REVIEW_PATCH %d %s\n", index, path)) {
		t.Fatal("generated path also carried its patch")
	}
}
