package cli

import (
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
	"strings"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/capabilitymanifest"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

const (
	contractR4SHA     = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	contractR4SHA2    = "sha256:2222222222222222222222222222222222222222222222222222222222222222"
	contractR4Tree    = "1111111111111111111111111111111111111111"
	contractR4Tree2   = "2222222222222222222222222222222222222222"
	contractR4Unknown = "The negotiated review operation failed without authoritative mutation evidence."
	contractR4Exit    = "; exit receipt-driven review with `lsh review mode disable --scope clone --cwd <repo>`; supported immutable review runtimes: claude-code"
)

func contractR4ErrorText(err error) string {
	if err == nil {
		return "<nil>"
	}
	return err.Error()
}

// contractR4Shape renders the classification dimensions of one failure as a
// single comparable line.
func contractR4Shape(failure ReviewIntegrationFailure) string {
	return fmt.Sprintf("%s|%s|%s|%s|%s|%t|%s|%v|%s|%s", failure.Operation, failure.Phase, failure.Code,
		failure.MutationOutcome, failure.AuthorityApplicability, failure.RetrySafe, failure.Replayability,
		failure.RequiredInputs, failure.NextAction, failure.LineageID)
}

func contractR4Git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	command := exec.Command("git", append([]string{"-c", "user.name=Contract", "-c", "user.email=contract@example.invalid", "-c", "commit.gpgsign=false"}, args...)...)
	command.Dir = dir
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, output)
	}
	return strings.TrimSpace(string(output))
}

// contractR4Repo creates a one-commit repository under a private HOME and
// returns its resolved top level and its resolved defect-report directory.
func contractR4Repo(t *testing.T) (string, string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("LSH_HOME", "")
	repo := t.TempDir()
	contractR4Git(t, repo, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	contractR4Git(t, repo, "add", "a.txt")
	contractR4Git(t, repo, "commit", "-q", "-m", "init")
	root := contractR4Git(t, repo, "rev-parse", "--show-toplevel")
	common := contractR4Git(t, root, "rev-parse", "--git-common-dir")
	if !filepath.IsAbs(common) {
		common = filepath.Join(root, common)
	}
	resolved, err := filepath.EvalSymlinks(common)
	if err != nil {
		t.Fatal(err)
	}
	return root, filepath.Join(resolved, "lsh", "defect-reports")
}

func contractR4Resolved(t *testing.T, path string) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, filepath.Base(path))
}

func contractR4ValidFailure() ReviewIntegrationFailure {
	return newReviewIntegrationPreflightFailure("review.start", "invalid_request", "The negotiated review request is invalid.")
}

func contractR4Keys(t *testing.T, payload []byte) []string {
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

func TestContractR4SchemaIdentifiersAndRegistry(t *testing.T) {
	constants := map[string]string{
		ReviewIntegrationOperationSchemaV2:   "lsh.review-integration.operation/v2",
		ReviewIntegrationOperationSchemaIDV2: "https://lsh.dev/contracts/review-integration/v2/schemas/operation.schema.json",
		ReviewIntegrationFailureSchemaV2:     "lsh.review-integration.failure/v2",
		ReviewIntegrationFailureSchemaIDV2:   "https://lsh.dev/contracts/review-integration/v2/schemas/failure.schema.json",
		ReviewIntegrationOperationValidate:   "review.validate",
		string(ReviewMutationNotStarted):     "not_started",
		string(ReviewMutationUnknown):        "unknown",
		string(ReviewMutationCommitted):      "committed",
		reviewDefectReportDirName:            "defect-reports",
		reviewDefectReportRedactionMarker:    "<redacted>",
		reviewToolFaultDefectClausePrefix:    " A defect report was saved at ",
		managedAssetsBareExecutableClass:     `[A-Za-z0-9/._+=@:,-]+`,
	}
	for got, want := range constants {
		if got != want {
			t.Errorf("constant = %q, want %q", got, want)
		}
	}
	if reviewIntegrationFailureCauseLimit != 4000 {
		t.Errorf("cause limit = %d", reviewIntegrationFailureCauseLimit)
	}

	var rows []string
	for _, row := range reviewIntegrationOperationRegistry {
		rows = append(rows, fmt.Sprintf("%s|%s|%s|n=%t|c=%t|v=%s|b=%s|i=%s|m=%t|j=%t|t=%t|r=%s", row.Command, row.Operation, row.Label,
			row.Negotiated, row.CollectCapture, strings.Join(row.ValueFlags, ","), strings.Join(row.BoolFlags, ","), strings.Join(row.IntFlags, ","),
			row.MutatesAuthority, row.JoinOnTimeout, row.TimeoutRetryable, row.ReadOnlyFlag))
	}
	want := []string{
		"capabilities|review.capabilities|Review CAPABILITIES|n=true|c=false|v=|b=|i=|m=false|j=false|t=false|r=",
		"assess|review.assess|Review ASSESS|n=false|c=false|v=|b=|i=|m=false|j=false|t=false|r=",
		"capture-correction-plan|review.capture-correction-plan|Review CAPTURE-CORRECTION-PLAN|n=false|c=true|v=cwd,repository-context,lineage,target,expected-revision,request-hash|b=|i=correction-lines|m=true|j=false|t=false|r=",
		"capture-refuter|review.capture-refuter|Review CAPTURE-REFUTER|n=false|c=true|v=cwd,repository-context,lineage,target,expected-revision,agent|b=execute|i=|m=true|j=false|t=false|r=",
		"capture-result|review.capture-result|Review CAPTURE-RESULT|n=false|c=true|v=cwd,repository-context,lineage,target,lens,expected-revision,subject-hash,agent,input|b=preflight|i=order|m=true|j=false|t=false|r=preflight",
		"capture-unachievable|review.capture-unachievable|Review CAPTURE-UNACHIEVABLE|n=false|c=true|v=cwd,repository-context,lineage,target,expected-revision,request-hash,reason,detail|b=withdraw|i=|m=true|j=false|t=false|r=",
		"capture-validation|review.capture-validation|Review CAPTURE-VALIDATION|n=false|c=true|v=cwd,repository-context,lineage,target,expected-revision,request-hash,agent|b=execute|i=|m=true|j=false|t=false|r=",
		"acknowledge-approved|review.acknowledge-approved|Review ACKNOWLEDGE-APPROVED|n=false|c=false|v=|b=|i=|m=false|j=false|t=false|r=",
		"recover|review.recover|Review RECOVER|n=false|c=false|v=|b=|i=|m=false|j=false|t=false|r=",
		"repair|review.repair|Review REPAIR|n=true|c=false|v=cwd,lineage,actor,reason|b=preflight|i=|m=true|j=true|t=false|r=preflight",
		"start|review.start|Review START|n=true|c=false|v=cwd,agent,target,target-evidence,lineage,policy,request-context,escalate-item,escalate-reason,lenses,lenses-reason,focus,base-ref,projection,trace,consent,locale,untracked-scope,intended-untracked,expected-untracked-inventory|b=committed-only,workspace-overlay|i=|m=true|j=false|t=false|r=",
		"status|review.status|Review STATUS|n=true|c=false|v=cwd,agent,lineage,projection,base-ref,base-tree,gate,recovery-successor-lineage,recovery-reason,recovery-actor,recovery-authorization,repair-actor,repair-reason,repair-authorization,untracked-scope,intended-untracked,expected-untracked-inventory,request-context,escalate-item,escalate-reason,lenses,lenses-reason|b=committed-only,workspace-overlay,action-eligibility,next-transition,phase-timings|i=|m=false|j=false|t=true|r=",
		"validate|review.validate|Review VALIDATE|n=true|c=false|v=cwd,lineage,gate,base-ref,pre-pr-ci-attestation,policy,release-configuration,release-generated,release-provenance,release-publication-boundary,release-evidence-freshness|b=|i=|m=false|j=false|t=false|r=",
	}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("registry rows:\n%s\nwant:\n%s", strings.Join(rows, "\n"), strings.Join(want, "\n"))
	}

	if got := reviewIntegrationOperationNames(); !reflect.DeepEqual(got, []string{"review.capabilities", "review.repair", "review.start", "review.status", "review.validate"}) {
		t.Errorf("operation names = %q", got)
	}
	for command, negotiated := range map[string]bool{"capabilities": true, "repair": true, "start": true, "status": true, "validate": true, "assess": false, "recover": false, "capture-result": false, "acknowledge-approved": false, "nope": false} {
		if _, ok := reviewIntegrationOperationByCommand(command); ok != negotiated {
			t.Errorf("ByCommand(%q) = %t", command, ok)
		}
	}
	for command, collect := range map[string]bool{"capture-result": true, "capture-refuter": true, "capture-validation": true, "capture-unachievable": true, "capture-correction-plan": true, "start": false, "assess": false} {
		if _, ok := reviewCollectCaptureOperationByCommand(command); ok != collect {
			t.Errorf("CollectCaptureByCommand(%q) = %t", command, ok)
		}
	}
	for operation, ok := range map[string]bool{"review.assess": true, "review.recover": true, "review.start": true, "start": false, "": false} {
		if _, found := reviewIntegrationOperationByName(operation); found != ok {
			t.Errorf("ByName(%q) = %t", operation, found)
		}
	}
	for operation, ok := range map[string]bool{
		"review.capabilities": true, "review.repair": true, "review.start": true, "review.status": true, "review.validate": true,
		"review.capture-result": true, "review.capture-refuter": true, "review.capture-validation": true,
		"review.capture-unachievable": true, "review.capture-correction-plan": true,
		"review.assess": false, "review.recover": false, "review.acknowledge-approved": false, "review.nope": false,
	} {
		if got := validReviewIntegrationFailureOperation(operation); got != ok {
			t.Errorf("validReviewIntegrationFailureOperation(%q) = %t", operation, got)
		}
	}
	if got := reviewLockOperationLabel("review.start"); got != "Review START" {
		t.Errorf("label = %q", got)
	}
	if got := reviewLockOperationLabel("review.unknown"); got != "Review operation" {
		t.Errorf("fallback label = %q", got)
	}
	if got := reviewIntegrationGateNames(); !reflect.DeepEqual(got, []string{"post-apply", "pre-commit", "pre-push", "pre-pr", "release"}) {
		t.Errorf("gate names = %q", got)
	}
	if validReviewIntegrationGate("") || validReviewIntegrationGate("PRE-PUSH") || !validReviewIntegrationGate("release") {
		t.Error("gate validity drifted")
	}
	for code, ok := range map[string]bool{"a_b_9": true, "": false, "A": false, "a-b": false, "a b": false} {
		if got := validReviewIntegrationFailureCode(code); got != ok {
			t.Errorf("validReviewIntegrationFailureCode(%q) = %t", code, got)
		}
	}
	for _, input := range []string{"lineage_id", "predecessor_lineage_id", "expected_predecessor_revision", "successor_lineage_id", "disposition", "reason", "actor", "incident", "maintainer_authorization", "base_ref"} {
		if !supportedReviewIntegrationFailureInput(input) {
			t.Errorf("input %q unsupported", input)
		}
	}
	if supportedReviewIntegrationFailureInput("target") {
		t.Error("target accepted as a required input")
	}
}

func TestContractR4PreflightReasonsAndErrors(t *testing.T) {
	reasons := map[string]reviewPreflightReason{
		"stale":     reviewPreflightStaleTargetReason,
		"untracked": reviewPreflightUntrackedScopeReason,
		"assets":    reviewPreflightManagedAssetsReason,
		"direct":    reviewPreflightDirectRouteUncompletableReason,
		"empty":     reviewPreflightEmptyCandidateReason,
		"binding":   reviewPreflightCaptureBindingMismatchReason,
		"slot":      reviewPreflightSlotOccupiedReason,
		"provider":  reviewPreflightProviderCaptureRefusedReason,
		"transport": reviewTransportCapabilityUnsupportedReason,
		"immutable": reviewImmutableTransportUnsupportedReason,
	}
	want := map[string]string{
		"stale":     "stale_target_identity|The negotiated review request no longer matches the live workspace snapshot; re-derive the exact next transition before retrying.|[]|review.status",
		"untracked": "untracked_scope_undiscoverable|The untracked review scope could not be discovered from the repository working tree; the cause names the blocking path and the way out.|[]|stop",
		"assets":    "managed_assets_outdated|Managed reviewer assets are outdated; synchronize them before starting review.|[]|stop",
		"direct":    "direct_start_uncompletable|The direct (non-negotiated) review start route cannot host a completable review: no reviewer lens can capture a result against the lineage it would create. Rerun with the negotiated contract form.|[]|review.start",
		"empty":     "empty_candidate_scope|The review candidate has no pending changes to freeze; name the base to compare against before retrying.|[base_ref]|correct_request",
		"binding":   "capture_binding_mismatch|The capture binding does not match the current review authority; re-derive the exact next transition before retrying.|[]|review.status",
		"slot":      "reviewer_result_slot_occupied|A different reviewer result already occupies this immutable slot; re-derive the exact next transition before retrying.|[]|review.status",
		"provider":  "provider_capture_result_refused|The provider role capture result was refused on both admission attempts; the provider, not the request, produced a malformed result.|[]|review.status",
		"transport": "review_transport_capability_unsupported|The active runtime does not advertise review transport capability; to keep working without receipt review here, run `lsh review mode disable --scope clone --cwd <repo>`.|[]|stop",
		"immutable": "immutable_review_transport_unsupported|The active runtime cannot provide immutable receipt-review transport; to keep working without receipt review here, run `lsh review mode disable --scope clone --cwd <repo>`.|[]|stop",
	}
	for name, reason := range reasons {
		got := fmt.Sprintf("%s|%s|%v|%s", reason.Code, reason.Message, reason.RequiredInputs, reason.NextAction)
		if got != want[name] {
			t.Errorf("%s reason = %q\nwant %q", name, got, want[name])
		}
		if reason.Context != nil || reason.RetrySafeFalse {
			t.Errorf("%s reason carries instance data", name)
		}
	}
	if reviewIntegrationInvalidRequestCode != "invalid_request" || reviewIntegrationGenericPreflightMessage != "The negotiated review request is invalid." {
		t.Error("generic preflight constants drifted")
	}

	if reviewPreflightError(nil) != nil || reviewPreflightRefusal(reviewPreflightStaleTargetReason, nil) != nil ||
		reviewPreflightRefusalWithContinuation(reviewPreflightManagedAssetsReason, nil, &ReviewStopContinuation{}) != nil {
		t.Fatal("a nil cause must produce a nil refusal")
	}
	cause := errors.New("inner cause")
	plain := reviewPreflightError(cause)
	var preflight *reviewIntegrationPreflightError
	if !errors.As(plain, &preflight) || plain.Error() != "inner cause" || !errors.Is(plain, cause) {
		t.Fatalf("plain refusal = %v", plain)
	}
	if got := preflight.classification(); !reflect.DeepEqual(got, reviewPreflightReason{Code: "invalid_request", Message: "The negotiated review request is invalid.", NextAction: "correct_request"}) {
		t.Fatalf("default classification = %#v", got)
	}
	reason := reviewPreflightEmptyCandidateReason
	classified := reviewPreflightRefusal(reason, cause)
	reason.Code = "mutated_after_call"
	if !errors.As(classified, &preflight) || preflight.classification().Code != "empty_candidate_scope" {
		t.Fatal("the reason must be copied at construction")
	}
	continuation := &ReviewStopContinuation{Operation: "sync", Command: "lsh sync"}
	withContinuation := reviewPreflightRefusalWithContinuation(reviewPreflightManagedAssetsReason, cause, continuation)
	if !errors.As(withContinuation, &preflight) || preflight.continuation != continuation {
		t.Fatal("continuation not carried")
	}

	failureError := newReviewIntegrationFailureError(ReviewIntegrationFailure{Message: "Bounded message.", Code: "some_code"}, cause)
	if got := failureError.Error(); got != "Bounded message. [some_code]" {
		t.Errorf("failure error = %q", got)
	}
	failureError.defectReportClause = reviewToolFaultDefectClause("/r/x.md")
	failureError.operatorMessage = "native refusal text"
	if got := failureError.Error(); got != "native refusal text [some_code] A defect report was saved at /r/x.md." {
		t.Errorf("decorated failure error = %q", got)
	}
	if !errors.Is(failureError, cause) {
		t.Error("failure error must unwrap to its cause")
	}
}

func TestContractR4FailureRouteAndArgumentParsing(t *testing.T) {
	type route struct {
		operation  string
		negotiated bool
		failure    string
	}
	shape := func(args ...string) route {
		operation, negotiated, failure := reviewIntegrationFailureRoute(args)
		got := route{operation: operation, negotiated: negotiated}
		if failure != nil {
			got.failure = contractR4Shape(*failure) + "|" + failure.Message
			if failure.Schema != ReviewIntegrationFailureSchemaV2 || failure.Contract != "lsh.review-integration/v2" || failure.Cause != "" {
				t.Errorf("route failure identity = %#v", failure)
			}
		}
		return got
	}
	pre := func(operation, code, message, lineage string) string {
		return operation + "|preflight|" + code + "|not_started|not_evaluated|true|not_replayable|[]|correct_request|" + lineage + "|" + message
	}
	cases := []struct {
		args []string
		want route
	}{
		{nil, route{}},
		{[]string{"nope", "--contract", "x"}, route{}},
		{[]string{"assess", "--contract", "x"}, route{}},
		{[]string{"recover"}, route{}},
		{[]string{"start"}, route{operation: "review.start"}},
		{[]string{"capabilities"}, route{operation: "review.capabilities", negotiated: true}},
		{[]string{"start", "--contract", "lsh.review-integration/v2"}, route{operation: "review.start", negotiated: true}},
		{[]string{"status", "--contract=lsh.review-integration/v2"}, route{operation: "review.status", negotiated: true}},
		{[]string{"start", "--lineage", "abc", "--contract"}, route{"review.start", true, pre("review.start", "invalid_request", "The negotiated review request is invalid.", "")}},
		{[]string{"start", "--lineage", "abc", "--contract="}, route{"review.start", true, pre("review.start", "empty_contract", "The review integration contract cannot be empty.", "abc")}},
		{[]string{"repair", "--contract", "lsh.review-integration/v1"}, route{"review.repair", true, pre("review.repair", "unsupported_contract", "The requested review integration contract is not supported.", "")}},
		{[]string{"start", "--contract", "x", "--contract=lsh.review-integration/v2"}, route{operation: "review.start", negotiated: true}},
		{[]string{"start", "--lineage", "BAD", "--contract", "x"}, route{"review.start", true, pre("review.start", "unsupported_contract", "The requested review integration contract is not supported.", "")}},
	}
	for _, tc := range cases {
		if got := shape(tc.args...); got != tc.want {
			t.Errorf("route(%q)\n got %#v\nwant %#v", tc.args, got, tc.want)
		}
	}

	for _, tc := range []struct {
		args              []string
		provided, missing bool
		value             string
	}{
		{nil, false, false, ""},
		{[]string{"--contract", "a"}, true, false, "a"},
		{[]string{"--contract=a", "--contract", "b"}, true, false, "b"},
		{[]string{"--contract", "a", "--contract"}, true, true, ""},
		{[]string{"-contract", "a"}, false, false, ""},
		{[]string{"--contract", "--contract=x"}, true, false, "--contract=x"},
	} {
		provided, value, missing := reviewIntegrationContractArgument(tc.args)
		if provided != tc.provided || value != tc.value || missing != tc.missing {
			t.Errorf("contract argument %q = %t %q %t", tc.args, provided, value, missing)
		}
		namedProvided, namedValue, namedMissing := reviewNamedArgument(tc.args, "contract")
		if namedProvided != provided || namedValue != value || namedMissing != missing {
			t.Errorf("named argument %q disagrees", tc.args)
		}
	}

	type parsed struct {
		values map[string]string
		valid  bool
	}
	parse := func(operation string, args ...string) parsed {
		values, valid := safeReviewIntegrationArguments(operation, args)
		return parsed{values, valid}
	}
	parseCases := []struct {
		operation string
		args      []string
		want      parsed
	}{
		{"review.start", []string{"--cwd", "/r", "-lineage=abc", "--committed-only", "--workspace-overlay=false"}, parsed{map[string]string{"cwd": "/r", "lineage": "abc", "committed-only": "true", "workspace-overlay": "false"}, true}},
		{"review.start", []string{"--contract", "c", "positional", "--lineage", "x"}, parsed{map[string]string{"contract": "c"}, true}},
		{"review.start", []string{"--lineage", "x", "--", "--cwd", "y"}, parsed{map[string]string{"lineage": "x"}, true}},
		{"review.start", []string{"--lineage", "x", "-", "--cwd", "y"}, parsed{map[string]string{"lineage": "x"}, true}},
		{"review.start", []string{"--lineage", "x", "--unknown", "--cwd", "y"}, parsed{map[string]string{"lineage": "x"}, false}},
		{"review.start", []string{"--cwd"}, parsed{map[string]string{}, false}},
		{"review.start", []string{"--committed-only=maybe", "--cwd", "y"}, parsed{map[string]string{"committed-only": "maybe"}, false}},
		{"review.start", []string{"-h", "--help=false"}, parsed{map[string]string{"h": "true", "help": "false"}, true}},
		{"review.capture-result", []string{"--order", "x", "--cwd", "y"}, parsed{map[string]string{"order": "x"}, false}},
		{"review.capture-result", []string{"--order=3", "--preflight"}, parsed{map[string]string{"order": "3", "preflight": "true"}, true}},
		{"review.nope", []string{"--contract", "c", "--cwd", "y"}, parsed{map[string]string{"contract": "c"}, false}},
		{"review.start", []string{"--lineage", "a", "--lineage=b"}, parsed{map[string]string{"lineage": "b"}, true}},
	}
	for _, tc := range parseCases {
		if got := parse(tc.operation, tc.args...); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("safe arguments %s %q = %#v, want %#v", tc.operation, tc.args, got, tc.want)
		}
	}
	shapeOf := reviewIntegrationOperationFlagShape("review.capture-result")
	if shapeOf["contract"] != reviewIntegrationValueFlag || shapeOf["preflight"] != reviewIntegrationBoolFlag ||
		shapeOf["order"] != reviewIntegrationIntFlag || shapeOf["h"] != reviewIntegrationBoolFlag || shapeOf["help"] != reviewIntegrationBoolFlag || len(shapeOf) != 14 {
		t.Errorf("capture-result flag shape = %v", shapeOf)
	}
	if unknown := reviewIntegrationOperationFlagShape("review.nope"); len(unknown) != 3 {
		t.Errorf("unknown operation flag shape = %v", unknown)
	}

	for value, ok := range map[string]bool{
		"abc": true, "a-b-1": true, strings.Repeat("a", 128): true, strings.Repeat("a", 129): false, "": false,
		"-a": false, "a-": false, "a--b": false, "A": false, "a_b": false, "a.b": false, "é": false,
	} {
		if got := validReviewIntegrationLineage(value); got != ok {
			t.Errorf("validReviewIntegrationLineage(%q) = %t", value, got)
		}
	}
	if got := safeReviewIntegrationLineage("review.start", []string{"--lineage", "abc"}); got != "abc" {
		t.Errorf("lineage = %q", got)
	}
	if got := safeReviewIntegrationLineage("review.start", []string{"--lineage", "abc", "--bogus"}); got != "" {
		t.Errorf("lineage from invalid arguments = %q", got)
	}
	if got := safeReviewIntegrationLineage("review.capabilities", []string{"--lineage", "abc"}); got != "" {
		t.Errorf("lineage of a flagless operation = %q", got)
	}
}

func TestContractR4MutationAndTimeoutTruth(t *testing.T) {
	metadata := func(operation string) reviewIntegrationOperationMetadata {
		row, ok := reviewIntegrationOperationByName(operation)
		if !ok {
			t.Fatalf("no row %s", operation)
		}
		return row
	}
	for _, tc := range []struct {
		operation string
		args      []string
		mutates   bool
	}{
		{"review.start", nil, true},
		{"review.status", nil, false},
		{"review.capture-result", nil, true},
		{"review.capture-result", []string{"--preflight"}, false},
		{"review.capture-result", []string{"--preflight=false"}, true},
		{"review.capture-result", []string{"--preflight", "--bogus"}, true},
		{"review.repair", []string{"--preflight=true"}, false},
		{"review.repair", []string{"--lineage", "x"}, true},
	} {
		if got := reviewIntegrationOperationMutates(metadata(tc.operation), tc.args); got != tc.mutates {
			t.Errorf("mutates %s %q = %t", tc.operation, tc.args, got)
		}
	}
	for _, tc := range []struct {
		args      []string
		retryable bool
	}{
		{nil, true},
		{[]string{"--lineage", "x", "--next-transition"}, true},
		{[]string{"--repair-actor", "me"}, false},
		{[]string{"--recovery-reason", "r"}, false},
		{[]string{"--bogus"}, false},
	} {
		if got := reviewIntegrationTimeoutRetryable(metadata("review.status"), tc.args); got != tc.retryable {
			t.Errorf("status timeout retryable %q = %t", tc.args, got)
		}
	}
	if reviewIntegrationTimeoutRetryable(metadata("review.validate"), nil) {
		t.Error("validate timeouts are not retryable")
	}

	base := newReviewIntegrationFailure("review.start", nil, errors.New("x"))
	for _, tc := range []struct {
		operation string
		args      []string
		want      string
	}{
		{"review.status", nil, "review.status|pre_native|operation_timeout|not_started|not_evaluated|true|not_replayable|[]|retry|"},
		{"review.start", nil, "review.start|native_running|operation_timeout|unknown|not_evaluated|false|status_required|[]|review.status|"},
		{"review.validate", nil, "review.validate|pre_native|operation_timeout|not_started|not_evaluated|false|manual_action_required|[]|stop|"},
		{"review.nope", nil, "review.nope|pre_native|operation_timeout|not_started|not_evaluated|false|manual_action_required|[]|stop|"},
	} {
		input := base
		input.Operation = tc.operation
		got := reviewOperationTimeoutFailure(input, tc.operation, tc.args)
		if contractR4Shape(got) != tc.want || got.Message != "The negotiated review operation exceeded its aggregate time budget." || got.Cause != "x" {
			t.Errorf("timeout %s = %s / %q / %q", tc.operation, contractR4Shape(got), got.Message, got.Cause)
		}
	}
}

func TestContractR4FailureClassification(t *testing.T) {
	lineageArgs := []string{"--lineage", "abc"}
	gitArgs := []string{"rev-parse", "HEAD"}
	scope := &reviewtransaction.GateScopeChangeDiagnostics{
		Expected:             reviewtransaction.GateTargetEvidence{CandidateTree: contractR4Tree, PathsDigest: contractR4SHA, Paths: []string{"secret.txt"}},
		Actual:               reviewtransaction.GateTargetEvidence{CandidateTree: contractR4Tree2, PathsDigest: contractR4SHA2},
		DifferingPaths:       []string{"secret.txt"},
		DifferingPathCount:   1,
		DifferingPathsDigest: contractR4SHA,
		PredecessorLineageID: "old", PredecessorRevision: contractR4SHA2,
		RecoveryOperation:      "review.recover",
		RecoveryRequiredInputs: []string{"predecessor_lineage_id", "actor"},
	}
	type expect struct {
		shape, message, cause string
	}
	cases := []struct {
		name      string
		operation string
		args      []string
		err       error
		want      expect
	}{
		{"declined", "review.start", lineageArgs, fmt.Errorf("%w: again", errReviewDeclinedForCandidate),
			expect{"review.start|pre_native|review_declined|not_started|not_evaluated|true|not_replayable|[]|review.start|abc",
				"The operator declined the one-time review consent for this candidate; nothing was persisted.", "review declined for this candidate: again"}},
		{"disabled", "review.start", nil, &reviewtransaction.RDDDisabledError{Operation: reviewtransaction.RDDOperationStart, Source: reviewtransaction.RDDModeSourceGlobal},
			expect{"review.start|pre_native|review_disabled|not_started|not_evaluated|false|not_replayable|[]|stop|",
				"Receipt-driven development is disabled; this operation never started.",
				"receipt-driven development is disabled: start is rejected because the global mode source keeps it off; turn reviews on with lsh review mode enable --scope=global"}},
		{"inexact repairable", "review.status", nil, &reviewtransaction.CompactRecoveryAuthorizationInexactError{Repairable: true},
			expect{"review.status|pre_native|escalated_recovery_authorization_inexact|not_started|current_target|false|manual_action_required|[]|review.repair|",
				"The escalated recovery authority carries a schema-prefixed authorization that does not match the exact binding; run review repair to derive the provider-owned disposition.", "*"}},
		{"inexact other", "review.status", nil, &reviewtransaction.CompactRecoveryAuthorizationInexactError{},
			expect{"review.status|pre_native|escalated_recovery_authorization_inexact|not_started|current_target|false|manual_action_required|[]|stop|",
				"The escalated recovery authority carries an authorization that does not match the exact binding; no advertised repair operation admits this shape.", "*"}},
		{"atomic conflict", "review.start", nil, &reviewtransaction.CompactAtomicStartConflictError{LineageID: "held", Field: "policy"},
			expect{"review.start|pre_native|atomic_start_conflict|not_started|current_target|true|not_replayable|[]|correct_request|held",
				"The exact START binding conflicts with the active authority at this lineage; no authority was changed.",
				`compact atomic START conflicts with active lineage "held" on immutable field "policy"`}},
		{"atomic conflict invalid lineage", "review.start", lineageArgs, &reviewtransaction.CompactAtomicStartConflictError{LineageID: "BAD", Field: "policy"},
			expect{"review.start|pre_native|atomic_start_conflict|not_started|current_target|true|not_replayable|[]|correct_request|abc",
				"The exact START binding conflicts with the active authority at this lineage; no authority was changed.", "*"}},
		{"start context before authority", "review.start", nil, &reviewStartContextError{LineageID: "ANY value", Cause: errors.New("boom")},
			expect{"review.start|pre_native|candidate_context_unavailable|not_started|not_evaluated|false|manual_action_required|[]|stop|ANY value",
				"Frozen candidate context could not be rendered before START authority creation.", "*"}},
		{"start context after authority", "review.start", nil, &reviewStartContextError{AuthoritySelected: true, LineageID: "abc", Cause: &reviewtransaction.GitOutputLimitError{Limit: 10, Actual: 20}},
			expect{"review.start|native_committed|candidate_context_unavailable|unknown|current_target|false|status_required|[lineage_id]|review.status|abc",
				"Frozen candidate context could not be rendered for the selected durable START authority. It renders 20 bytes against a 10-byte reviewer-context bound; review this change as smaller candidates that each render under it.", "*"}},
		{"lock contended", "review.repair", nil, fmt.Errorf("wrapped: %w", reviewtransaction.ErrStoreLockContended),
			expect{"review.repair|pre_native|authority_lock_contention|not_started|not_evaluated|true|not_replayable|[]|retry_with_bounded_backoff|",
				"Review REPAIR lost a transient race for the authority lock; nothing was evaluated or written, so retry.",
				"wrapped: authoritative review store advisory lock is held"}},
		{"revision conflict", "review.capture-result", nil, &reviewtransaction.CompactRevisionConflictError{LineageID: "lin", Expected: "a", Current: "b"},
			expect{"review.capture-result|pre_native|authority_revision_conflict|not_started|current_target|true|not_replayable|[]|retry_with_bounded_backoff|lin",
				"Review CAPTURE-RESULT lost the authority revision to a concurrent writer; this operation published nothing, so retry.", "*"}},
		{"revision conflict keeps argument lineage", "review.capture-result", lineageArgs, &reviewtransaction.CompactRevisionConflictError{LineageID: "lin"},
			expect{"review.capture-result|pre_native|authority_revision_conflict|not_started|current_target|true|not_replayable|[]|retry_with_bounded_backoff|abc", "*", "*"}},
		{"pre-lock", "review.start", nil, &reviewtransaction.StoreLockPreAcquisitionError{Err: errors.New("no lock dir")},
			expect{"review.start|pre_native|store_lock_unavailable|not_started|not_evaluated|true|manual_action_required|[]|retry_with_bounded_backoff|", "*", "*"}},
		{"git timeout", "review.start", nil, &reviewtransaction.GitCommandTimeoutError{Args: gitArgs, Timeout: time.Second},
			expect{"review.start|pre_native|git_command_timeout|not_started|not_evaluated|false|manual_action_required|[]|stop|",
				"A bounded Git subprocess timed out before review authority mutation.", "*"}},
		{"git aggregate timeout", "review.status", nil, &reviewtransaction.GitCommandTimeoutError{Args: gitArgs, Timeout: time.Second, Aggregate: true},
			expect{"review.status|pre_native|operation_timeout|not_started|not_evaluated|true|not_replayable|[]|retry|",
				"The negotiated review operation exceeded its aggregate time budget.", "*"}},
		{"git failure", "review.start", nil, &reviewtransaction.GitCommandError{Args: gitArgs, ExitCode: 2},
			expect{"review.start|pre_native|git_command_failed|not_started|not_evaluated|false|manual_action_required|[]|stop|",
				"A Git subprocess failed before review authority mutation.", "git rev-parse HEAD failed with exit code 2"}},
		{"git control", "review.start", nil, &reviewtransaction.GitProcessControlError{Args: gitArgs, Cause: errors.New("fork")},
			expect{"review.start|pre_native|git_command_failed|not_started|not_evaluated|false|manual_action_required|[]|stop|",
				"A Git subprocess could not be started or controlled before review authority mutation: git rev-parse HEAD subprocess start or process-tree control failed: fork", "*"}},
		{"deadline start", "review.start", nil, fmt.Errorf("slow: %w", context.DeadlineExceeded),
			expect{"review.start|native_running|operation_timeout|unknown|not_evaluated|false|status_required|[]|review.status|", "*", "slow: context deadline exceeded"}},
		{"preflight default", "review.start", lineageArgs, reviewPreflightError(errors.New("bad flag at /Users/me/x")),
			expect{"review.start|preflight|invalid_request|not_started|not_evaluated|true|not_replayable|[]|correct_request|abc",
				"The negotiated review request is invalid.", "bad flag at <redacted>"}},
		{"preflight classified", "review.start", nil, reviewPreflightRefusal(reviewPreflightEmptyCandidateReason, errors.New("empty")),
			expect{"review.start|preflight|empty_candidate_scope|not_started|not_evaluated|true|not_replayable|[base_ref]|correct_request|",
				reviewPreflightEmptyCandidateReason.Message, "empty"}},
		{"preflight retry-safe false", "review.start", nil, reviewPreflightRefusal(reviewPreflightReason{Code: "x_y", Message: "M.", NextAction: "stop", RetrySafeFalse: true}, errors.New("e")),
			expect{"review.start|preflight|x_y|not_started|not_evaluated|false|not_replayable|[]|stop|", "M.", "e"}},
		{"preflight transport", "review.start", nil, reviewPreflightRefusal(reviewTransportCapabilityUnsupportedReason, errors.New("e")),
			expect{"review.start|preflight|review_transport_capability_unsupported|not_started|not_evaluated|false|not_replayable|[]|stop|", "*", "e"}},
		{"preflight immutable", "review.start", nil, reviewPreflightRefusal(reviewImmutableTransportUnsupportedReason, errors.New("e")),
			expect{"review.start|preflight|immutable_review_transport_unsupported|not_started|not_evaluated|false|not_replayable|[]|stop|", "*", "e"}},
		{"lock timeout", "review.start", nil, &reviewtransaction.AuthorityLockTimeoutError{Timeout: time.Second},
			expect{"review.start|pre_native|authority_lock_timeout|not_started|not_evaluated|true|manual_action_required|[]|retry_with_bounded_backoff|",
				"Review START could not acquire the authority lock within the bounded wait.", "*"}},
		{"lock cancelled", "review.start", nil, &reviewtransaction.AuthorityLockCancelledError{},
			expect{"review.start|pre_native|authority_lock_cancelled|not_started|not_evaluated|false|manual_action_required|[]|stop|",
				"Review START authority lock acquisition was cancelled.", "*"}},
		{"target resolution", "review.validate", nil, &reviewtransaction.GateTargetResolutionError{Err: errors.New("no upstream")},
			expect{"review.validate|pre_native|target_resolution_failed|not_started|not_evaluated|true|not_replayable|[base_ref]|correct_request|",
				"The publication target cannot be resolved; configure an upstream or pass --base-ref <remote>/<branch>.", "*"}},
		{"gate denied", "review.validate", lineageArgs, ReviewGateDeniedError{Result: reviewtransaction.GateInvalidated},
			expect{"review.validate|preflight|gate_invalidated|not_started|current_target|true|manual_action_required|[]|explicit-maintainer-action|abc",
				"The review delivery gate denied the current target.", "*"}},
		{"gate escalated", "review.validate", nil, ReviewGateDeniedError{Result: reviewtransaction.GateEscalated},
			expect{"review.validate|preflight|gate_escalated|not_started|current_target|true|manual_action_required|[]|review.status|", "*", "*"}},
		{"gate scope changed", "review.validate", nil, ReviewGateDeniedError{Result: reviewtransaction.GateScopeChanged, Context: reviewtransaction.GateContext{Gate: reviewtransaction.GatePrePush, ScopeChange: scope}},
			expect{"review.validate|preflight|gate_scope_changed|not_started|current_target|false|manual_action_required|[predecessor_lineage_id actor]|explicit-maintainer-action|", "*", "*"}},
		{"receipt missing", "review.validate", nil, &ReviewReceiptDiscoveryError{Kind: ReviewReceiptMissing},
			expect{"review.validate|pre_native|receipt_missing|not_started|not_evaluated|false|manual_action_required|[]|review.start|",
				"No unique exact review receipt applies to the live gate target.", "*"}},
		{"receipt unrelated", "review.validate", nil, &ReviewReceiptDiscoveryError{Kind: ReviewReceiptUnrelated},
			expect{"review.validate|pre_native|receipt_unrelated|not_started|unrelated|false|manual_action_required|[]|review.status|",
				"No approved review receipt covers this candidate; review it with lsh review start.", "*"}},
		{"receipt scope changed", "review.validate", nil, &ReviewReceiptDiscoveryError{Kind: ReviewReceiptScopeChanged, Context: &reviewtransaction.GateContext{ScopeChange: scope}},
			expect{"review.validate|pre_native|receipt_scope_changed|not_started|current_target|false|manual_action_required|[predecessor_lineage_id actor]|explicit-maintainer-action|", "*", "*"}},
		{"receipt scope changed without context", "review.validate", nil, &ReviewReceiptDiscoveryError{Kind: ReviewReceiptScopeChanged},
			expect{"review.validate|pre_native|receipt_scope_changed|not_started|unrelated|false|manual_action_required|[]|explicit-maintainer-action|", "*", "*"}},
		{"receipt ambiguous stale", "review.validate", nil, &ReviewReceiptDiscoveryError{Kind: ReviewReceiptAmbiguous, DeterministicallyStaleOnly: true, Candidates: []string{"a", "b"}},
			expect{"review.validate|pre_native|receipt_ambiguous|not_started|not_evaluated|false|manual_action_required|[]|review.start|",
				"No terminal review receipt governs this candidate. A prior lineage is available for optional recovery instead of a fresh review: a, b.", "*"}},
		{"receipt ambiguous stale bare", "review.validate", nil, &ReviewReceiptDiscoveryError{Kind: ReviewReceiptAmbiguous, DeterministicallyStaleOnly: true},
			expect{"review.validate|pre_native|receipt_ambiguous|not_started|not_evaluated|false|manual_action_required|[]|review.start|",
				"No terminal review receipt governs this candidate.", "*"}},
		{"receipt ambiguous", "review.validate", nil, &ReviewReceiptDiscoveryError{Kind: ReviewReceiptAmbiguous},
			expect{"review.validate|pre_native|receipt_ambiguous|not_started|ambiguous|false|manual_action_required|[lineage_id]|review.status|",
				"No unique exact review receipt applies to the live gate target.", "*"}},
		{"authority corrupted", "review.validate", nil, &ReviewReceiptDiscoveryError{Kind: ReviewAuthorityCorrupted, Category: "digest"},
			expect{"review.validate|pre_native|authority_corrupted|not_started|corrupted|false|manual_action_required|[]|stop|", "*", "*"}},
		{"remote fetch", "review.validate", nil, &ReviewReceiptDiscoveryError{Kind: ReviewGateRemoteFetchRequired},
			expect{"review.validate|pre_native|remote_fetch_required|not_started|not_evaluated|true|manual_action_required|[]|retry|",
				"The advertised publication base commit is not available locally; fetch the publication remote, then retry the same gate.", "*"}},
		{"inventory busy", "review.validate", nil, &ReviewReceiptDiscoveryError{Kind: ReviewAuthorityInventoryBusy},
			expect{"review.validate|pre_native|inventory_busy|not_started|not_evaluated|true|manual_action_required|[]|retry|",
				"The review authority store is busy with a concurrent review operation; retry the same gate.", "*"}},
		{"lock unverifiable", "review.validate", nil, &ReviewReceiptDiscoveryError{Kind: ReviewAuthorityLockUnverifiable},
			expect{"review.validate|pre_native|lock_holder_unverifiable|not_started|not_evaluated|false|manual_action_required|[]|explicit-maintainer-action|",
				"The review authority store lock records a holder this host cannot verify; verify it on the recorded host, or remove the lock only if that machine is known idle.", "*"}},
		{"read-only catch-all", "review.capabilities", nil, errors.New("read failed for alice@example.com"),
			expect{"review.capabilities|pre_native|operation_failed|not_started|not_evaluated|true|not_replayable|[]|retry|",
				"The negotiated read-only review operation failed safely.", "read failed for <redacted>"}},
		{"residue", "review.repair", lineageArgs, errors.New("TOKEN=abc exploded\nsecond line"),
			expect{"review.repair|native_running|operation_outcome_unknown|unknown|not_evaluated|false|status_required|[]|review.status|abc",
				contractR4Unknown, "<redacted> exploded"}},
		{"residue of a verb-only operation", "review.assess", lineageArgs, errors.New("x"),
			expect{"review.assess|native_running|operation_outcome_unknown|unknown|not_evaluated|false|status_required|[]|review.status|", contractR4Unknown, "x"}},
	}
	for _, tc := range cases {
		got := newReviewIntegrationFailure(tc.operation, tc.args, tc.err)
		if shape := contractR4Shape(got); shape != tc.want.shape {
			t.Errorf("%s shape\n got %s\nwant %s", tc.name, shape, tc.want.shape)
		}
		if tc.want.message != "*" && got.Message != tc.want.message {
			t.Errorf("%s message\n got %q\nwant %q", tc.name, got.Message, tc.want.message)
		}
		if tc.want.cause != "*" && got.Cause != tc.want.cause {
			t.Errorf("%s cause\n got %q\nwant %q", tc.name, got.Cause, tc.want.cause)
		}
		if got.Schema != ReviewIntegrationFailureSchemaV2 || got.Contract != "lsh.review-integration/v2" || got.RequiredInputs == nil {
			t.Errorf("%s identity = %#v", tc.name, got)
		}
	}

	// Typed branches that set their own cause render only the typed error, not
	// the wrapping chain around it.
	wrapped := newReviewIntegrationFailure("review.start", nil, fmt.Errorf("outer /x: %w", &reviewtransaction.CompactAtomicStartConflictError{LineageID: "l", Field: "f"}))
	if wrapped.Cause != `compact atomic START conflicts with active lineage "l" on immutable field "f"` {
		t.Errorf("typed cause = %q", wrapped.Cause)
	}
	declinedWrapped := newReviewIntegrationFailure("review.start", nil, fmt.Errorf("outer: %w", errReviewDeclinedForCandidate))
	if declinedWrapped.Cause != "outer: review declined for this candidate" {
		t.Errorf("declined cause = %q", declinedWrapped.Cause)
	}
	// The pre-lock and process-control messages embed the native text verbatim.
	preLock := newReviewIntegrationFailure("review.start", nil, &reviewtransaction.StoreLockPreAcquisitionError{Err: errors.New("x")})
	if !strings.HasPrefix(preLock.Message, "The authoritative review store lock could not be acquired before review authority mutation: ") {
		t.Errorf("pre-lock message = %q", preLock.Message)
	}
	// The corrupted category travels in cause_category.
	if got := newReviewIntegrationFailure("review.validate", nil, &ReviewReceiptDiscoveryError{Kind: ReviewAuthorityCorrupted, Category: "digest"}); got.CauseCategory != "digest" {
		t.Errorf("cause category = %q", got.CauseCategory)
	}
	// A gate denial carries the public scope context only when the gate is named.
	denied := newReviewIntegrationFailure("review.validate", nil, ReviewGateDeniedError{Result: reviewtransaction.GateScopeChanged, Context: reviewtransaction.GateContext{Gate: reviewtransaction.GatePrePush, ScopeChange: scope}})
	if denied.Context == nil || denied.Context.ScopeChange == nil || denied.Context.TargetDrift != nil {
		t.Fatalf("denied context = %#v", denied.Context)
	}
	payload, err := json.Marshal(denied.Context)
	if err != nil {
		t.Fatal(err)
	}
	wantContext := `{"scope_change":{"expected":{"candidate_tree":"` + contractR4Tree + `","paths_digest":"` + contractR4SHA + `"},"actual":{"candidate_tree":"` + contractR4Tree2 + `","paths_digest":"` + contractR4SHA2 + `"},"differing_path_count":1,"differing_paths_digest":"` + contractR4SHA + `","predecessor_lineage_id":"old","predecessor_revision":"` + contractR4SHA2 + `","recovery_operation":"review.recover","recovery_required_inputs":["predecessor_lineage_id","actor"]}}`
	if string(payload) != wantContext {
		t.Errorf("public scope context\n got %s\nwant %s", payload, wantContext)
	}
	unnamed := newReviewIntegrationFailure("review.validate", nil, ReviewGateDeniedError{Result: reviewtransaction.GateScopeChanged, Context: reviewtransaction.GateContext{ScopeChange: scope}})
	if unnamed.Context != nil || unnamed.RetrySafe || !reflect.DeepEqual(unnamed.RequiredInputs, []string{"predecessor_lineage_id", "actor"}) {
		t.Errorf("unnamed gate denial = %#v", unnamed)
	}
	if publicReviewScopeChangeContext(nil) != nil {
		t.Error("nil diagnostics must project to nil")
	}
	// The preflight refusal carries its typed context and continuation.
	drift := &ReviewIntegrationFailureContext{TargetDrift: &ReviewIntegrationTargetDrift{DifferingComponents: []string{"kind"}}}
	continuation := &ReviewStopContinuation{Operation: "sync", Command: "lsh sync"}
	carried := newReviewIntegrationFailure("review.start", nil, reviewPreflightRefusalWithContinuation(reviewPreflightReason{Code: "c", Message: "M.", NextAction: "stop", Context: drift}, errors.New("e"), continuation))
	if carried.Context != drift || carried.Continuation != continuation {
		t.Errorf("preflight instance data not carried: %#v", carried)
	}
	// A timeout in the chain short-circuits the cancel lookup, so it wins.
	both := newReviewIntegrationFailure("review.start", nil, errors.Join(&reviewtransaction.AuthorityLockCancelledError{}, &reviewtransaction.AuthorityLockTimeoutError{}))
	if both.Code != "authority_lock_timeout" || !both.RetrySafe || both.NextAction != "retry_with_bounded_backoff" {
		t.Errorf("timeout plus cancel = %s", contractR4Shape(both))
	}
}

func TestContractR4FailureCauseScrubbing(t *testing.T) {
	if got := reviewIntegrationFailureCause(nil); got != "" {
		t.Errorf("nil cause = %q", got)
	}
	if got := reviewIntegrationFailureCause(errors.New("first\rsecond")); got != "first" {
		t.Errorf("CR cause = %q", got)
	}
	long := reviewIntegrationFailureCause(errors.New(strings.Repeat("é", 4100)))
	if len([]rune(long)) != 4000 {
		t.Errorf("long cause has %d runes", len([]rune(long)))
	}
	trimmed := reviewIntegrationFailureCause(errors.New(strings.Repeat("a", 3999) + " b"))
	if trimmed != strings.Repeat("a", 3999) {
		t.Errorf("truncated cause keeps trailing space: %d", len(trimmed))
	}
}

func TestContractR4FailureValidate(t *testing.T) {
	validScope := &ReviewIntegrationScopeChange{
		Expected:           ReviewIntegrationScopeTarget{CandidateTree: contractR4Tree, PathsDigest: contractR4SHA},
		Actual:             ReviewIntegrationScopeTarget{CandidateTree: contractR4Tree2, PathsDigest: contractR4SHA2},
		DifferingPathCount: 1, DifferingPathsDigest: contractR4SHA, PredecessorLineageID: "old", PredecessorRevision: contractR4SHA2,
		RecoveryOperation:      "review.recover",
		RecoveryRequiredInputs: []string{"predecessor_lineage_id", "expected_predecessor_revision", "successor_lineage_id", "disposition", "reason", "actor"},
	}
	scopeFailure := func() ReviewIntegrationFailure {
		failure := contractR4ValidFailure()
		failure.Operation, failure.Code = "review.validate", "gate_scope_changed"
		scope := *validScope
		scope.RecoveryRequiredInputs = append([]string{}, validScope.RecoveryRequiredInputs...)
		failure.Context = &ReviewIntegrationFailureContext{ScopeChange: &scope}
		failure.RequiredInputs = append([]string{}, validScope.RecoveryRequiredInputs...)
		return failure
	}
	components := ReviewIntegrationNegotiatedComponents{Kind: "workspace", Projection: "workspace", CandidateTree: contractR4Tree, PathsDigest: contractR4SHA}
	moved := components
	moved.CandidateTree = contractR4Tree2
	driftFailure := func() ReviewIntegrationFailure {
		failure := contractR4ValidFailure()
		failure.Code = "stale_target_identity"
		failure.Context = &ReviewIntegrationFailureContext{TargetDrift: &ReviewIntegrationTargetDrift{Expected: components, Actual: moved, DifferingComponents: []string{"candidate_tree"}}}
		return failure
	}
	repairReplay := func() ReviewIntegrationFailure {
		return ReviewIntegrationFailure{
			Schema: ReviewIntegrationFailureSchemaV2, Contract: "lsh.review-integration/v2", Operation: "review.repair", Phase: "native_committed",
			Code: "repair_progress", Message: "M.", MutationOutcome: ReviewMutationCommitted, AuthorityApplicability: "current_target", RetrySafe: true,
			Replayability: reviewtransaction.ReplayabilityExactReplaySafe, LineageID: "abc", RequestDigest: contractR4SHA, ProgressIdentity: contractR4SHA2,
			RequiredInputs: []string{"lineage_id"}, NextAction: "review.repair",
		}
	}
	syncContinuation := &ReviewStopContinuation{Operation: "sync", Command: "lsh sync --agent claude-code", Agent: "claude-code"}

	valid := []ReviewIntegrationFailure{contractR4ValidFailure(), scopeFailure(), driftFailure(), repairReplay()}
	unknownRepair := repairReplay()
	unknownRepair.MutationOutcome = ReviewMutationUnknown
	valid = append(valid, unknownRepair)
	collect := contractR4ValidFailure()
	collect.Operation = "review.capture-unachievable"
	valid = append(valid, collect)
	assets := contractR4ValidFailure()
	assets.Code, assets.Continuation = "managed_assets_outdated", syncContinuation
	valid = append(valid, assets)
	edge := contractR4ValidFailure()
	edge.Message = strings.Repeat("m", 240)
	edge.Cause = strings.Repeat("é", 4000)
	valid = append(valid, edge)
	for index, failure := range valid {
		if err := failure.Validate(); err != nil {
			t.Errorf("valid failure %d refused: %v", index, err)
		}
	}

	mutate := func(change func(*ReviewIntegrationFailure)) ReviewIntegrationFailure {
		failure := contractR4ValidFailure()
		change(&failure)
		return failure
	}
	refusals := []struct {
		failure ReviewIntegrationFailure
		want    string
	}{
		{mutate(func(f *ReviewIntegrationFailure) { f.Schema = "lsh.review-integration.failure/v1" }), "invalid negotiated review failure identity"},
		{mutate(func(f *ReviewIntegrationFailure) { f.Contract = "lsh.review-integration/v1" }), "invalid negotiated review failure identity"},
		{mutate(func(f *ReviewIntegrationFailure) { f.Operation = "review.assess" }), "invalid negotiated review failure identity"},
		{mutate(func(f *ReviewIntegrationFailure) { f.Code = "Bad" }), "invalid negotiated review failure message"},
		{mutate(func(f *ReviewIntegrationFailure) { f.Message = "" }), "invalid negotiated review failure message"},
		{mutate(func(f *ReviewIntegrationFailure) { f.Message = " M." }), "invalid negotiated review failure message"},
		{mutate(func(f *ReviewIntegrationFailure) { f.Message = "a\nb" }), "invalid negotiated review failure message"},
		{mutate(func(f *ReviewIntegrationFailure) { f.Message = strings.Repeat("m", 241) }), "invalid negotiated review failure message"},
		{mutate(func(f *ReviewIntegrationFailure) { f.Phase = "done" }), "invalid negotiated review failure phase"},
		{mutate(func(f *ReviewIntegrationFailure) { f.MutationOutcome = "maybe" }), "invalid negotiated review mutation outcome"},
		{mutate(func(f *ReviewIntegrationFailure) { f.AuthorityApplicability = "some" }), "invalid negotiated review authority applicability"},
		{mutate(func(f *ReviewIntegrationFailure) { f.Replayability = "never" }), "invalid negotiated review failure replayability"},
		{mutate(func(f *ReviewIntegrationFailure) { f.RequiredInputs = nil }), "negotiated review failure action is incomplete"},
		{mutate(func(f *ReviewIntegrationFailure) { f.NextAction = " " }), "negotiated review failure action is incomplete"},
		{mutate(func(f *ReviewIntegrationFailure) { f.Cause = "a\rb" }), "invalid negotiated review failure cause"},
		{mutate(func(f *ReviewIntegrationFailure) { f.Cause = strings.Repeat("c", 4001) }), "invalid negotiated review failure cause"},
		{mutate(func(f *ReviewIntegrationFailure) { f.RequiredInputs = []string{"target"} }), "unsupported negotiated review failure input"},
		{mutate(func(f *ReviewIntegrationFailure) { f.Context = &ReviewIntegrationFailureContext{} }), "negotiated review failure context carries exactly one variant"},
		{mutate(func(f *ReviewIntegrationFailure) {
			f.Context = &ReviewIntegrationFailureContext{ScopeChange: validScope, TargetDrift: &ReviewIntegrationTargetDrift{}}
		}), "negotiated review failure context carries exactly one variant"},
		{mutate(func(f *ReviewIntegrationFailure) {
			f.Context = &ReviewIntegrationFailureContext{ScopeChange: validScope}
		}), "negotiated review scope context is not a gate denial"},
		{func() ReviewIntegrationFailure { f := scopeFailure(); f.Code = "gate_invalidated"; return f }(), "negotiated review scope-change diagnostics are incomplete"},
		{func() ReviewIntegrationFailure {
			f := scopeFailure()
			f.Context.ScopeChange.DifferingPathCount = 1000001
			return f
		}(), "negotiated review scope-change diagnostics are incomplete"},
		{func() ReviewIntegrationFailure { f := scopeFailure(); f.RequiredInputs = []string{"actor"}; return f }(), "negotiated review scope-change diagnostics are incomplete"},
		{func() ReviewIntegrationFailure {
			f := scopeFailure()
			f.Context.ScopeChange.RecoveryOperation = "review.start"
			return f
		}(), "negotiated review scope-change diagnostics are incomplete"},
		{func() ReviewIntegrationFailure { f := driftFailure(); f.Operation = "review.status"; return f }(), "negotiated review target-drift context is stale-target scoped"},
		{func() ReviewIntegrationFailure { f := driftFailure(); f.Code = "invalid_request"; return f }(), "negotiated review target-drift context is stale-target scoped"},
		{func() ReviewIntegrationFailure {
			f := driftFailure()
			f.Context.TargetDrift.DifferingComponents = nil
			return f
		}(), "negotiated review target-drift diagnostics are incomplete"},
		{func() ReviewIntegrationFailure {
			f := driftFailure()
			f.Context.TargetDrift.Actual = components
			return f
		}(), "negotiated review target-drift diagnostics are incomplete"},
		{func() ReviewIntegrationFailure {
			f := driftFailure()
			f.Context.TargetDrift.DifferingComponents = []string{"kind", "projection", "base_tree", "candidate_tree", "paths_digest", "kind"}
			return f
		}(), "negotiated review target-drift diagnostics are incomplete"},
		{func() ReviewIntegrationFailure {
			f := driftFailure()
			f.Context.TargetDrift.DifferingComponents = []string{"tree"}
			return f
		}(), "negotiated review target-drift names an unknown component"},
		{func() ReviewIntegrationFailure {
			f := driftFailure()
			f.Context.TargetDrift.DifferingComponents = []string{"kind", "kind"}
			return f
		}(), "negotiated review target-drift names an unknown component"},
		{mutate(func(f *ReviewIntegrationFailure) { f.LineageID = "Bad" }), "invalid negotiated review failure replay identity"},
		{mutate(func(f *ReviewIntegrationFailure) { f.TargetIdentity = "sha256:x" }), "invalid negotiated review failure replay identity"},
		{mutate(func(f *ReviewIntegrationFailure) { f.RequestDigest = contractR4SHA }), "invalid negotiated review failure replay identity"},
		{mutate(func(f *ReviewIntegrationFailure) {
			f.LineageID, f.RequestDigest, f.ProgressIdentity = "abc", contractR4SHA, contractR4SHA
		}), "invalid negotiated review failure replay identity"},
		{func() ReviewIntegrationFailure { f := repairReplay(); f.ProgressIdentity = ""; return f }(), "invalid negotiated review failure replay identity"},
		{mutate(func(f *ReviewIntegrationFailure) { f.MutationOutcome = ReviewMutationUnknown }), "unknown negotiated review mutation must require status or one bound repair replay"},
		{func() ReviewIntegrationFailure { f := repairReplay(); f.RequiredInputs = []string{}; return f }(), "exact negotiated review repair replay is incomplete"},
		{mutate(func(f *ReviewIntegrationFailure) { f.Code = "managed_assets_outdated" }), "managed_assets_outdated failures must carry exactly the sync continuation"},
		{mutate(func(f *ReviewIntegrationFailure) { f.Continuation = syncContinuation }), "managed_assets_outdated failures must carry exactly the sync continuation"},
		{mutate(func(f *ReviewIntegrationFailure) {
			f.Code, f.Continuation = "managed_assets_outdated", &ReviewStopContinuation{Operation: "sync", Command: "lsh sync"}
			f.Continuation.Agent = "pi"
		}), "invalid negotiated review failure continuation"},
	}
	for index, tc := range refusals {
		if got := contractR4ErrorText(tc.failure.Validate()); got != tc.want {
			t.Errorf("refusal %d = %q, want %q", index, got, tc.want)
		}
	}

	// JSON layout of a fully populated envelope.
	full := driftFailure()
	full.LineageID, full.TargetIdentity, full.CauseCategory, full.Cause = "abc", contractR4SHA, "cat", "why"
	full.RequestDigest, full.ProgressIdentity = contractR4SHA, contractR4SHA2
	full.Continuation = syncContinuation
	payload, err := json.Marshal(full)
	if err != nil {
		t.Fatal(err)
	}
	wantKeys := []string{"schema", "contract", "operation", "phase", "code", "message", "mutation_outcome", "authority_applicability", "retry_safe", "replayability",
		"lineage_id", "target_identity", "request_digest", "progress_identity", "required_inputs", "next_action", "cause_category", "cause", "context", "continuation"}
	if got := contractR4Keys(t, payload); !reflect.DeepEqual(got, wantKeys) {
		t.Errorf("failure keys = %q", got)
	}
	minimal, _ := json.Marshal(contractR4ValidFailure())
	wantMinimal := `{"schema":"lsh.review-integration.failure/v2","contract":"lsh.review-integration/v2","operation":"review.start","phase":"preflight","code":"invalid_request","message":"The negotiated review request is invalid.","mutation_outcome":"not_started","authority_applicability":"not_evaluated","retry_safe":true,"replayability":"not_replayable","required_inputs":[],"next_action":"correct_request"}`
	if string(minimal) != wantMinimal {
		t.Errorf("minimal failure\n got %s\nwant %s", minimal, wantMinimal)
	}
	driftJSON, _ := json.Marshal(ReviewIntegrationTargetDrift{Expected: components, Actual: ReviewIntegrationNegotiatedComponents{BaseTree: "b"}, DifferingComponents: []string{"kind"}})
	wantDrift := `{"expected":{"kind":"workspace","projection":"workspace","candidate_tree":"` + contractR4Tree + `","paths_digest":"` + contractR4SHA + `"},"actual":{"kind":"","projection":"","base_tree":"b","candidate_tree":"","paths_digest":""},"differing_components":["kind"]}`
	if string(driftJSON) != wantDrift {
		t.Errorf("drift JSON\n got %s\nwant %s", driftJSON, wantDrift)
	}
	continuationJSON, _ := json.Marshal(ReviewStopContinuation{Operation: "abandon", Command: "lsh review abandon --cwd /r", Detail: "d", StaleAssets: []string{"x"}, Agent: "a"})
	if string(continuationJSON) != `{"operation":"abandon","command":"lsh review abandon --cwd /r","agent":"a","stale_assets":["x"],"detail":"d"}` {
		t.Errorf("continuation JSON = %s", continuationJSON)
	}

	var out bytes.Buffer
	if err := emitReviewIntegrationFailure(&out, contractR4ValidFailure()); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.String(), "{\n  \"schema\": \"lsh.review-integration.failure/v2\",\n") || !strings.HasSuffix(out.String(), "\n}\n") {
		t.Errorf("emitted failure = %q", out.String())
	}
	out.Reset()
	bad := contractR4ValidFailure()
	bad.Phase = "x"
	if got := contractR4ErrorText(emitReviewIntegrationFailure(&out, bad)); got != "validate negotiated review failure: invalid negotiated review failure phase" || out.Len() != 0 {
		t.Errorf("emit refusal = %q, wrote %q", got, out.String())
	}
}

func TestContractR4ManagedAssetsContinuation(t *testing.T) {
	for path, want := range map[string]string{
		"/usr/local/bin/lsh":   "/usr/local/bin/lsh",
		"C:/x/lsh.exe":         "C:/x/lsh.exe",
		"/a b/lsh":             "'/a b/lsh'",
		"/it's/lsh":            `'/it'\''s/lsh'`,
		`C:\Program Files\lsh`: `'C:\Program Files\lsh'`,
		"":                     "''",
		"/x/$HOME":             "'/x/$HOME'",
	} {
		if got := managedAssetsExecutableToken(path); got != want {
			t.Errorf("token(%q) = %q, want %q", path, got, want)
		}
	}
	for path, ok := range map[string]bool{"/x": true, "x": true, "": false, "/x\ny": false, "/x\r": false} {
		if got := managedAssetsExecutableIdentity(path); got != ok {
			t.Errorf("identity(%q) = %t", path, got)
		}
	}
	for path, ok := range map[string]bool{"/x": true, "x": false, "./x": false, "": false, "/x\n": false} {
		if got := managedAssetsArgvZeroIdentity(path); got != ok {
			t.Errorf("argv0 identity(%q) = %t", path, got)
		}
	}

	previousPath, previousArgs := reviewManagedAssetsExecutablePath, os.Args
	t.Cleanup(func() { reviewManagedAssetsExecutablePath, os.Args = previousPath, previousArgs })
	setExecutable := func(path string, err error) {
		reviewManagedAssetsExecutablePath = func() (string, error) { return path, err }
	}
	setExecutable("/opt/my lsh/lsh", nil)
	os.Args = []string{"/argv/lsh"}
	if got := managedAssetsContinuationExecutable(); got != "'/opt/my lsh/lsh'" {
		t.Errorf("executable = %q", got)
	}
	setExecutable("", errors.New("no"))
	if got := managedAssetsContinuationExecutable(); got != "/argv/lsh" {
		t.Errorf("argv fallback = %q", got)
	}
	setExecutable("/x\n", nil)
	os.Args = []string{"lsh"}
	if got := managedAssetsContinuationExecutable(); got != "lsh" {
		t.Errorf("bare fallback = %q", got)
	}
	os.Args = nil
	if got := managedAssetsContinuationExecutable(); got != "lsh" {
		t.Errorf("empty argv fallback = %q", got)
	}

	setExecutable("/bin/lsh", nil)
	stale := []string{"sha256:old"}
	continuation := managedAssetsContinuation("  claude-code ", stale)
	stale[0] = "changed"
	if !reflect.DeepEqual(*continuation, ReviewStopContinuation{Operation: "sync", Command: "/bin/lsh sync --agent claude-code", Agent: "claude-code", StaleAssets: []string{"sha256:old"}}) {
		t.Errorf("continuation = %#v", continuation)
	}
	if bare := managedAssetsContinuation(" ", []string{}); !reflect.DeepEqual(*bare, ReviewStopContinuation{Operation: "sync", Command: "/bin/lsh sync"}) {
		t.Errorf("agentless continuation = %#v", bare)
	}

	for command, ok := range map[string]bool{
		"lsh sync": true, "lsh sync --agent claude-code": true, "'/a b/lsh' sync": true, `'/it'\''s' sync`: true,
		`"C:\Program Files\lsh.exe" sync`: true, "/usr/bin/lsh sync --agent x": true,
		"lsh  sync": false, "lsh sync --agent": false, "/a b/lsh sync": false, "lsh sync\n": false, "lsh sync --agent a b": false, "lsh review": false,
	} {
		if got := validManagedAssetsContinuationCommand(command); got != ok {
			t.Errorf("valid sync command %q = %t", command, got)
		}
	}
	for _, tc := range []struct {
		continuation *ReviewStopContinuation
		want         string
	}{
		{nil, "invalid managed-assets continuation command"},
		{&ReviewStopContinuation{Operation: "abandon", Command: "lsh sync"}, "invalid managed-assets continuation command"},
		{&ReviewStopContinuation{Operation: "sync", Command: "lsh  sync"}, "invalid managed-assets continuation command"},
		{&ReviewStopContinuation{Operation: "sync", Command: "lsh sync --agent x"}, "managed-assets continuation command and agent differ"},
		{&ReviewStopContinuation{Operation: "sync", Command: "lsh sync", Agent: "x"}, "managed-assets continuation command and agent differ"},
		{&ReviewStopContinuation{Operation: "sync", Command: "lsh sync --agent x", Agent: "x", StaleAssets: []string{"s"}, Detail: "ignored"}, "<nil>"},
	} {
		if got := contractR4ErrorText(validateManagedAssetsContinuation(tc.continuation)); got != tc.want {
			t.Errorf("sync continuation %#v = %q, want %q", tc.continuation, got, tc.want)
		}
	}
	for _, tc := range []struct {
		continuation *ReviewStopContinuation
		want         string
	}{
		{nil, "invalid correction release continuation"},
		{&ReviewStopContinuation{Operation: "sync", Command: "lsh review abandon --cwd /r", Detail: "d"}, "invalid correction release continuation"},
		{&ReviewStopContinuation{Operation: "abandon", Command: "lsh review abandon --cwd /r", Detail: " "}, "invalid correction release continuation"},
		{&ReviewStopContinuation{Operation: "abandon", Command: "lsh review abandon --cwd /r\n", Detail: "d"}, "correction release continuation command is not a single line"},
		{&ReviewStopContinuation{Operation: "abandon", Command: "lsh review abandon --cwd /r --actor me", Detail: "d"}, "invalid correction release continuation command"},
		{&ReviewStopContinuation{Operation: "abandon", Command: "lsh review abandon --cwd /my repo", Detail: "d"}, "invalid correction release continuation command"},
		{&ReviewStopContinuation{Operation: "abandon", Command: "lsh review abandon --cwd /r", Detail: "d", StaleAssets: []string{"s"}}, "correction release continuation carries managed-asset evidence"},
		{&ReviewStopContinuation{Operation: "abandon", Command: "'/x y/lsh' review abandon --cwd '/my repo'", Detail: "d", Agent: "anything"}, "<nil>"},
		{&ReviewStopContinuation{Operation: "abandon", Command: `lsh review abandon --cwd "C:\r p"`, Detail: "d"}, "<nil>"},
	} {
		if got := contractR4ErrorText(validateCorrectionReleaseContinuation(tc.continuation)); got != tc.want {
			t.Errorf("release continuation %#v = %q, want %q", tc.continuation, got, tc.want)
		}
	}
}

func TestContractR4OperationResultEnvelope(t *testing.T) {
	validResult := map[string]any{"schema": "lsh.review-gate-result/v1", "result": "allow", "allowed": true, "action": "continue", "reason": "ok",
		"context": map[string]any{"gate": "pre-push", "lineage_id": "", "generation": 0, "base_tree": "", "candidate_tree": "", "paths_digest": "", "fix_delta_hash": "", "policy_hash": ""}}
	var out bytes.Buffer
	if err := encodeReviewIntegrationOperation(&out, true, ReviewIntegrationOperationValidate, map[string]string{"legacy": "x"}, validResult); err != nil {
		t.Fatalf("negotiated encode: %v", err)
	}
	var envelope ReviewIntegrationOperationResult
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.Schema != "lsh.review-integration.operation/v2" || envelope.Contract != "lsh.review-integration/v2" || envelope.Operation != "review.validate" {
		t.Errorf("envelope = %#v", envelope)
	}
	if got := contractR4Keys(t, out.Bytes()); !reflect.DeepEqual(got, []string{"schema", "contract", "operation", "result"}) {
		t.Errorf("envelope keys = %q", got)
	}
	if !strings.HasPrefix(out.String(), "{\n  \"schema\"") || !strings.HasSuffix(out.String(), "}\n") {
		t.Errorf("envelope layout = %q", out.String())
	}
	out.Reset()
	if err := encodeReviewIntegrationOperation(&out, false, "review.validate", map[string]string{"legacy": "x"}, nil); err != nil || out.String() != "{\n  \"legacy\": \"x\"\n}\n" {
		t.Errorf("legacy encode = %q, %v", out.String(), err)
	}
	out.Reset()
	if got := contractR4ErrorText(encodeReviewIntegrationOperation(&out, true, "review.validate", nil, func() {})); !strings.HasPrefix(got, "encode negotiated review.validate result: json: unsupported type") || out.Len() != 0 {
		t.Errorf("marshal failure = %q", got)
	}
	if got := contractR4ErrorText(encodeReviewIntegrationOperation(&out, true, "review.status", nil, map[string]any{})); got != `validate negotiated review.status result: unsupported negotiated review operation "review.status"` || out.Len() != 0 {
		t.Errorf("validate failure = %q", got)
	}

	raw := func(operation, payload string) ReviewIntegrationOperationResult {
		return ReviewIntegrationOperationResult{Schema: ReviewIntegrationOperationSchemaV2, Contract: "lsh.review-integration/v2", Operation: operation, Result: json.RawMessage(payload)}
	}
	encodedValid, _ := json.Marshal(validResult)
	withExtra := strings.Replace(string(encodedValid), `"action"`, `"extra":1,"action"`, 1)
	denied := strings.Replace(string(encodedValid), `"allowed":true`, `"allowed":false`, 1)
	noGate := strings.Replace(string(encodedValid), `"gate":"pre-push"`, `"gate":""`, 1)
	badGate := strings.Replace(string(encodedValid), `"gate":"pre-push"`, `"gate":"main"`, 1)
	for _, tc := range []struct {
		result ReviewIntegrationOperationResult
		want   string
	}{
		{raw("review.validate", string(encodedValid)), "<nil>"},
		{func() ReviewIntegrationOperationResult { r := raw("review.validate", "{}"); r.Schema = "x"; return r }(), "invalid negotiated review operation identity"},
		{func() ReviewIntegrationOperationResult { r := raw("review.validate", "{}"); r.Contract = "x"; return r }(), "invalid negotiated review operation identity"},
		{raw("review.validate", ""), "invalid negotiated review operation identity"},
		{raw("review.validate", "{"), "parse negotiated review operation result: unexpected end of JSON input"},
		{raw("review.validate", "[]"), "negotiated review operation result must be an object"},
		{raw("review.validate", `{"a":{"Repo_Path":"x"}}`), `negotiated review operation result contains private field "Repo_Path"`},
		{raw("review.validate", `{"a":[{"MODEL":"x"}]}`), `negotiated review operation result contains private field "MODEL"`},
		{raw("review.status", `{"path_digest":"x"}`), `unsupported negotiated review operation "review.status"`},
		{raw("review.validate", withExtra), `decode negotiated review operation result: json: unknown field "extra"`},
		{raw("review.validate", denied), "negotiated validate result is inconsistent"},
		{raw("review.validate", noGate), "negotiated validate result is inconsistent"},
		{raw("review.validate", badGate), "negotiated validate result is inconsistent"},
	} {
		if got := contractR4ErrorText(tc.result.Validate()); got != tc.want {
			t.Errorf("Validate(%s %s) = %q, want %q", tc.result.Operation, tc.result.Result, got, tc.want)
		}
	}
	for _, key := range []string{"model", "provider", "profile", "cwd", "repository", "path", "x_path", "Cwd"} {
		if got := forbiddenReviewIntegrationResultField(map[string]any{key: 1}); got != key {
			t.Errorf("forbidden(%q) = %q", key, got)
		}
	}
	for _, key := range []string{"paths", "path_digest", "repository_context", "models"} {
		if got := forbiddenReviewIntegrationResultField(map[string]any{key: 1}); got != "" {
			t.Errorf("allowed key %q reported as %q", key, got)
		}
	}
	var target map[string]any
	if got := contractR4ErrorText(decodeStrictReviewIntegrationResult([]byte(`{} {}`), &target)); got != "negotiated review operation result contains multiple JSON values" {
		t.Errorf("trailing value = %q", got)
	}

	flags := flag.NewFlagSet("x", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	contract := flags.String("contract", "lsh.review-integration/v1", "")
	other := flags.String("other", "", "")
	_ = other
	if negotiated, err := reviewIntegrationNegotiation(flags, *contract); negotiated || err != nil || reviewFlagWasProvided(flags, "contract") {
		t.Errorf("unprovided contract = %t, %v", negotiated, err)
	}
	if err := flags.Parse([]string{"--other", "y", "--contract", "lsh.review-integration/v1"}); err != nil {
		t.Fatal(err)
	}
	if !reviewFlagWasProvided(flags, "other") || reviewFlagWasProvided(flags, "missing") {
		t.Error("provided flags misreported")
	}
	if negotiated, err := reviewIntegrationNegotiation(flags, *contract); negotiated || contractR4ErrorText(err) != `unsupported review integration contract "lsh.review-integration/v1"; retry with lsh review capabilities --contract lsh.review-integration/v2` {
		t.Errorf("bad contract = %t, %v", negotiated, err)
	}
	if negotiated, err := reviewIntegrationNegotiation(flags, "lsh.review-integration/v2"); !negotiated || err != nil {
		t.Errorf("good contract = %t, %v", negotiated, err)
	}
}

func TestContractR4PrintedCommandWords(t *testing.T) {
	for _, tc := range []struct {
		line string
		want []string
	}{
		{"", []string{}},
		{"   \t\r\n", []string{}},
		{"lsh review  status\t--cwd\n/r", []string{"lsh", "review", "status", "--cwd", "/r"}},
		{"'a b' c", []string{"a b", "c"}},
		{`'it'\''s'`, []string{"it's"}},
		{"''", []string{""}},
		{"a '' b", []string{"a", "", "b"}},
		{`a\ b`, []string{"a b"}},
		{"a'b c'd", []string{"ab cd"}},
		{`"a b"`, []string{`"a`, `b"`}},
		{`'a\b'`, []string{`a\b`}},
		{`\'`, []string{"'"}},
		{"'x\ny'", []string{"x\ny"}},
	} {
		got, err := SplitPrintedCommandWords(tc.line)
		if err != nil || !reflect.DeepEqual(got, tc.want) || got == nil {
			t.Errorf("split(%q) = %q, %v; want %q", tc.line, got, err, tc.want)
		}
	}
	for line, want := range map[string]string{
		"lsh 'open": `printed a command with an unterminated quote: "lsh 'open"`,
		`lsh end\`:  `printed a command with a trailing escape: "lsh end\\"`,
		`'a' 'b`:    `printed a command with an unterminated quote: "'a' 'b"`,
	} {
		got, err := SplitPrintedCommandWords(line)
		if got != nil || contractR4ErrorText(err) != want {
			t.Errorf("split(%q) = %q, %q; want %q", line, got, contractR4ErrorText(err), want)
		}
	}

	if surface, ok := ReviewOperationFlagSurface("repair"); !ok || !reflect.DeepEqual(surface, map[string]bool{"cwd": true, "lineage": true, "actor": true, "reason": true, "preflight": true}) {
		t.Errorf("repair surface = %v, %t", surface, ok)
	}
	if surface, ok := ReviewOperationFlagSurface("validate"); !ok || len(surface) != 11 || surface["contract"] {
		t.Errorf("validate surface = %v, %t", surface, ok)
	}
	if surface, ok := ReviewOperationFlagSurface("start"); !ok || len(surface) != 22 {
		t.Errorf("start surface has %d flags", len(surface))
	}
	if surface, ok := ReviewOperationFlagSurface("status"); !ok || len(surface) != 27 {
		t.Errorf("status surface has %d flags", len(surface))
	}
	for _, verb := range []string{"capabilities", "assess", "recover", "capture-result", "acknowledge-approved", "nope", ""} {
		if surface, ok := ReviewOperationFlagSurface(verb); ok || surface != nil {
			t.Errorf("surface(%q) = %v, %t", verb, surface, ok)
		}
	}
}

func TestContractR4TransportCapability(t *testing.T) {
	if reviewImmutableTransportUnsupported != "unsupported" || reviewImmutableTransportClaudePromptCarried != "claude_prompt_carried" {
		t.Error("transport constants drifted")
	}
	if got := reviewImmutableRuntimeCapability(model.AgentClaudeCode); !reflect.DeepEqual(got, reviewImmutableRuntimePolicy{Eligible: true, Transport: reviewImmutableTransportClaudePromptCarried}) || !got.supportsImmutableReceiptReview() {
		t.Errorf("claude-code policy = %#v", got)
	}
	for _, agent := range []model.AgentID{"", "pi", "Claude-Code", "unknown"} {
		if got := reviewImmutableRuntimeCapability(agent); !reflect.DeepEqual(got, reviewImmutableRuntimePolicy{Transport: reviewImmutableTransportUnsupported}) || got.supportsImmutableReceiptReview() {
			t.Errorf("%q policy = %#v", agent, got)
		}
	}
	if (reviewImmutableRuntimePolicy{Eligible: true}).supportsImmutableReceiptReview() {
		t.Error("eligibility alone must not support immutable review")
	}
	if got := reviewTransportSupportedRuntimeIDs(); !reflect.DeepEqual(got, []string{"claude-code"}) {
		t.Errorf("supported runtimes = %q", got)
	}
	if got := reviewTransportRefusalExitGuidance(); got != contractR4Exit {
		t.Errorf("exit guidance = %q", got)
	}

	for _, tc := range []struct {
		agent string
		want  string
	}{
		{"", "the active review runtime is unknown"},
		{"  ", "the active review runtime is unknown"},
		{" claude-code", "the active review runtime is unknown"},
		{"pi", "the active runtime is not eligible for immutable receipt review" + contractR4Exit},
		{"claude-code", "<nil>"},
	} {
		identity, err := reviewRuntimeWithImmutableTransport(tc.agent)
		if contractR4ErrorText(err) != tc.want {
			t.Errorf("runtime(%q) = %q, want %q", tc.agent, contractR4ErrorText(err), tc.want)
		}
		if (err == nil) != (identity == model.AgentClaudeCode) {
			t.Errorf("runtime(%q) identity = %q", tc.agent, identity)
		}
	}

	for _, tc := range []struct {
		args []string
		want int
	}{
		{nil, 0},
		{[]string{"--agent", "x"}, 1},
		{[]string{"--agent=x", "-agent", "y"}, 2},
		{[]string{"--agent", "--agent"}, 1},
		{[]string{"--agent"}, 1},
		{[]string{"--", "--agent", "x"}, 0},
		{[]string{"agent", "---agent", "x"}, 0},
		{[]string{"--lineage", "--agent"}, 1},
		{[]string{"--agent=", "--agent="}, 2},
	} {
		if got := reviewRuntimeAgentCount(tc.args); got != tc.want {
			t.Errorf("agent count %q = %d, want %d", tc.args, got, tc.want)
		}
	}

	previous := reviewTransportCapabilityForAgent
	t.Cleanup(func() { reviewTransportCapabilityForAgent = previous })
	if err := authorizeReviewTransportCapability("  "); err != nil {
		t.Errorf("blank agent = %v", err)
	}
	if err := authorizeReviewTransportCapability(" claude-code "); err != nil {
		t.Errorf("padded claude-code = %v", err)
	}
	if got := contractR4ErrorText(authorizeReviewTransportCapability("nope")); got != `unrecognised review runtime capability claim for "nope": unsupported agent capability manifest: "nope"`+contractR4Exit {
		t.Errorf("unknown agent = %q", got)
	}
	err := authorizeReviewTransportCapability("nope")
	if !errors.Is(err, capabilitymanifest.ErrUnsupportedAgent) {
		t.Error("unknown agent refusal must wrap ErrUnsupportedAgent")
	}
	reviewTransportCapabilityForAgent = func(agent model.AgentID) (capabilitymanifest.AgentCapabilityManifest, error) {
		manifest, err := previous(agent)
		manifest.Contracts.ReviewTransportV1.Exposure = capabilitymanifest.ContractExposureDormant
		return manifest, err
	}
	if got := contractR4ErrorText(authorizeReviewTransportCapability("claude-code")); got != `runtime "claude-code" does not advertise review transport capability`+contractR4Exit {
		t.Errorf("dormant claim = %q", got)
	}
	reviewTransportCapabilityForAgent = func(agent model.AgentID) (capabilitymanifest.AgentCapabilityManifest, error) {
		manifest, err := previous(agent)
		manifest.Contracts.ImmutableReviewExecutorV1.Exposure = capabilitymanifest.ContractExposureDormant
		return manifest, err
	}
	if got := contractR4ErrorText(authorizeReviewTransportCapability("claude-code")); got != `review transport capability manifest for "claude-code" is invalid: agent capability manifest for "claude-code" is not canonical`+contractR4Exit {
		t.Errorf("non-canonical manifest = %q", got)
	}
}

func TestContractR4DefectReportScrubbing(t *testing.T) {
	for in, want := range map[string]string{
		"":                                    "",
		"  plain text  ":                      "plain text",
		"first line\nsecond /secret":          "first line",
		"\nonly second":                       "",
		"keep\rcarriage":                      "keep\rcarriage",
		"see src/main.go and and/or":          "see src<redacted> and and<redacted>",
		`quoted "/x/y" path`:                  `quoted "<redacted>" path`,
		"PATH=/usr/bin:/bin next":             "<redacted> next",
		"AB=1 Key=VALUE abc=DEF":              "AB=1 Key=VALUE abc=DEF",
		"USER=me@example.com":                 "<redacted>",
		"mail me@example.com.":                "mail <redacted>.",
		"user@localhost stays":                "user@localhost stays",
		"lsh.review-integration/v2/extra":     "lsh.review-integration/v2<redacted>",
		"X_LSH=lsh.review-integration/v2":     "<redacted>",
		"lsh.a/v1 and lsh.b/v22":              "lsh.a/v1 and lsh.b/v22",
		"\x000\x00 then lsh.a/v1":             "lsh.a/v1 then lsh.a/v1",
		"D:relative and C:\\abs\\x and \\\\h": "D:relative and <redacted> and <redacted>",
	} {
		if got := reviewScrubDefectReportField(in); got != want {
			t.Errorf("scrub(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{
		"abc123":              "abc123",
		"review.start":        "review.start",
		"two words":           "<redacted>",
		"/abs/path":           "<redacted>",
		"x /abs":              "<redacted>",
		"tab\tseparated":      "tab\tseparated",
		" padded ":            "padded",
		"one\nsecond has gap": "one",
	} {
		if got := reviewScrubDefectReportIdentifierValue(in); got != want {
			t.Errorf("identifier scrub(%q) = %q, want %q", in, got, want)
		}
	}
	scrubbed := reviewScrubDefectReportInput(reviewDefectReportInput{
		Operation: "review start --cwd /x", ReasonCode: "code\nmore", ErrorMessage: "e@x.io", TerminalPrecondition: " t ",
		StateIdentifiers: map[string]string{"/key": "v w", "k": "/v"},
	})
	if !reflect.DeepEqual(scrubbed, reviewDefectReportInput{
		Operation: "review start --cwd <redacted>", ReasonCode: "code", ErrorMessage: "<redacted>", TerminalPrecondition: "t",
		StateIdentifiers: map[string]string{"<redacted>": "<redacted>", "k": "<redacted>"},
	}) {
		t.Errorf("scrubbed input = %#v", scrubbed)
	}
	if empty := reviewScrubDefectReportInput(reviewDefectReportInput{StateIdentifiers: map[string]string{}}); empty.StateIdentifiers != nil {
		t.Errorf("empty identifiers = %#v", empty.StateIdentifiers)
	}
	if reviewDefectReportPlaceholder(12) != "\x0012\x00" {
		t.Error("placeholder shape drifted")
	}
}

func TestContractR4DefectReportRenderAndName(t *testing.T) {
	report := reviewDefectReport{
		Version: "1.2.3", Commit: "abc", OS: "darwin", Arch: "arm64",
		Generated: time.Date(2026, 1, 2, 3, 4, 5, 600, time.UTC),
		Input: reviewDefectReportInput{
			Operation: "review start --cwd --lineage", ReasonCode: "operation_outcome_unknown", ErrorMessage: "boom",
			TerminalPrecondition: "it broke", StateIdentifiers: map[string]string{"phase": "native_running", "lineage": "abc"},
		},
	}
	want := "# Bug Description\n\n" +
		"lsh reached a tool-internal fault state (`operation_outcome_unknown`) that should never happen. it broke\n\n" +
		"## Steps to Reproduce\n\n" +
		"Not automatically captured. Re-run the operation that surfaced this:\n\n```\nreview start --cwd --lineage\n```\n\n" +
		"## Expected Behavior\n\nThe operation completes, or reports a caller-actionable stop.\n\n" +
		"## Actual Behavior\n\nboom\n\n" +
		"## lsh Version\n\n1.2.3 (abc)\n\n" +
		"## Operating System\n\ndarwin/arm64\n\n" +
		"## AI Agent / Client\n\nUnspecified (filled automatically; edit if known)\n\n" +
		"## Affected Area\n\nCLI (commands, flags)\n\n" +
		"## Logs / Error Output\n\n```\n" +
		"reason_code: operation_outcome_unknown\n" +
		"lineage: abc\n" +
		"phase: native_running\n" +
		"generated_at: 2026-01-02T03:04:05Z\n```\n"
	if got := report.render(); got != want {
		t.Errorf("render\n got %q\nwant %q", got, want)
	}

	digest := func(content string) string {
		sum := sha256.Sum256([]byte(content))
		return hex.EncodeToString(sum[:])[:12]
	}
	for reason, slug := range map[string]string{
		"operation_outcome_unknown": "operation-outcome-unknown",
		"Code-9":                    "code-9",
		"":                          "tool-fault",
		"a é/b":                     "a---b",
	} {
		if got := reviewDefectReportFileName(reason, "body"); got != slug+"-"+digest("body")+".md" {
			t.Errorf("file name(%q) = %q", reason, got)
		}
	}
	if got := reviewToolFaultDefectClause("/r/x.md"); got != " A defect report was saved at /r/x.md." {
		t.Errorf("clause = %q", got)
	}

	previous := AppVersion
	t.Cleanup(func() { AppVersion = previous })
	AppVersion = " 9.8.7 "
	if version, _ := reviewLshVersionAndCommit(); version != "9.8.7" {
		t.Errorf("stamped version = %q", version)
	}
	built := newReviewDefectReport(reviewDefectReportInput{ReasonCode: "r", ErrorMessage: "at /x"})
	if built.Version != "9.8.7" || built.Input.ErrorMessage != "at <redacted>" || built.Generated.Location() != time.UTC || built.OS == "" || built.Arch == "" || built.Commit == "" {
		t.Errorf("new report = %#v", built)
	}
}

func TestContractR4DefectReportPersistence(t *testing.T) {
	repo, reports := contractR4Repo(t)
	report := reviewDefectReport{Version: "v", Commit: "c", OS: "o", Arch: "a", Generated: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		Input: reviewDefectReportInput{ReasonCode: "Some Code", ErrorMessage: "e"}}
	path, err := writeReviewDefectReport(context.Background(), repo, report)
	if err != nil {
		t.Fatal(err)
	}
	content := report.render()
	if contractR4Resolved(t, path) != filepath.Join(reports, reviewDefectReportFileName("Some Code", content)) || !filepath.IsAbs(path) {
		t.Errorf("report path = %q (reports %q)", path, reports)
	}
	written, err := os.ReadFile(path)
	if err != nil || string(written) != content {
		t.Fatalf("written report = %q, %v", written, err)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("report mode = %v", info.Mode().Perm())
	}
	if info, _ := os.Stat(reports); info.Mode().Perm() != 0o700 {
		t.Errorf("report directory mode = %v", info.Mode().Perm())
	}
	if again, err := writeReviewDefectReport(context.Background(), repo, report); err != nil || again != path {
		t.Errorf("identical report must collapse onto one file: %q, %v", again, err)
	}

	outside := t.TempDir()
	if _, err := writeReviewDefectReport(context.Background(), outside, report); !strings.HasPrefix(contractR4ErrorText(err), "resolve repository identity for defect report: ") {
		t.Errorf("outside a repository = %v", err)
	}
	if clause := reviewGenerateToolFaultDefectReport(context.Background(), outside, reviewDefectReportInput{ReasonCode: "x"}); clause != "" {
		t.Errorf("failed save clause = %q", clause)
	}

	residue := newReviewIntegrationFailure("review.start", []string{"--cwd", repo, "--lineage", "abc"}, errors.New("TOKEN=secret internal fault"))
	clause := reviewUnexpectedFaultDefectReportClause(context.Background(), "review.start", []string{"--cwd", repo, "--lineage", "abc", "--committed-only"}, residue)
	if !strings.HasPrefix(clause, " A defect report was saved at ") || !strings.HasSuffix(clause, ".") {
		t.Fatalf("residue clause = %q", clause)
	}
	saved := strings.TrimSuffix(strings.TrimPrefix(clause, " A defect report was saved at "), ".")
	body, err := os.ReadFile(saved)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(contractR4Resolved(t, saved)) != reports || !strings.HasPrefix(filepath.Base(saved), "operation-outcome-unknown-") {
		t.Errorf("residue report path = %q", saved)
	}
	for _, fragment := range []string{
		"(`operation_outcome_unknown`) that should never happen. a mutating review operation failed in a way no typed classification anticipated, so its true outcome is unknown to the tool\n",
		"```\nreview start --committed-only --cwd --lineage\n```",
		"## Actual Behavior\n\n<redacted> internal fault\n\n",
		"reason_code: operation_outcome_unknown\nlineage: abc\noperation: review.start\nphase: native_running\ngenerated_at: ",
	} {
		if !strings.Contains(string(body), fragment) {
			t.Errorf("residue report lacks %q:\n%s", fragment, body)
		}
	}
	if strings.Contains(string(body), "secret") || strings.Contains(string(body), repo) {
		t.Errorf("residue report leaks input:\n%s", body)
	}

	fenced := []struct {
		name      string
		operation string
		args      []string
		failure   ReviewIntegrationFailure
	}{
		{"typed refusal", "review.start", []string{"--cwd", repo}, newReviewIntegrationFailure("review.start", nil, reviewPreflightError(errors.New("x")))},
		{"read-only", "review.status", []string{"--cwd", repo}, newReviewIntegrationFailure("review.status", nil, errors.New("x"))},
		{"read-only preflight capture", "review.capture-result", []string{"--cwd", repo, "--preflight"}, newReviewIntegrationFailure("review.capture-result", nil, errors.New("x"))},
		{"verb-only", "review.assess", []string{"--cwd", repo}, newReviewIntegrationFailure("review.assess", nil, errors.New("x"))},
		{"unknown operation", "review.nope", []string{"--cwd", repo}, newReviewIntegrationFailure("review.nope", nil, errors.New("x"))},
	}
	before, _ := os.ReadDir(reports)
	for _, tc := range fenced {
		if clause := reviewUnexpectedFaultDefectReportClause(context.Background(), tc.operation, tc.args, tc.failure); clause != "" {
			t.Errorf("%s wrote a report: %q", tc.name, clause)
		}
	}
	if after, _ := os.ReadDir(reports); len(after) != len(before) {
		t.Errorf("fenced failures changed the report directory: %d -> %d", len(before), len(after))
	}

	if got := reviewDefectReportOperationShape("start", "review.start", []string{"--trace=1", "--cwd", "/x", "--contract", "c", "-lineage", "l"}); got != "review start --contract --cwd --lineage --trace" {
		t.Errorf("operation shape = %q", got)
	}
	if got := reviewDefectReportOperationShape("start", "review.start", []string{"--cwd", "/x", "--bogus"}); got != "review start" {
		t.Errorf("invalid argument shape = %q", got)
	}

	if reviewAppendUnexpectedFaultDefectClause(context.Background(), "review.start", nil, nil) != nil {
		t.Error("nil error must stay nil")
	}
	plain := errors.New("plain")
	if got := reviewAppendUnexpectedFaultDefectClause(context.Background(), "", nil, plain); got != plain {
		t.Errorf("empty operation = %v", got)
	}
	declined := fmt.Errorf("%w: x", errReviewDeclinedForCandidate)
	if got := reviewAppendUnexpectedFaultDefectClause(context.Background(), "review.start", []string{"--cwd", repo}, declined); got != declined {
		t.Errorf("typed refusal decorated: %v", got)
	}
	decorated := reviewAppendUnexpectedFaultDefectClause(context.Background(), "review.start", []string{"--cwd", repo}, plain)
	if !errors.Is(decorated, plain) || !strings.HasPrefix(decorated.Error(), "plain A defect report was saved at ") {
		t.Errorf("residue decoration = %v", decorated)
	}
	if got := reviewAppendUnexpectedFaultDefectClause(context.Background(), "review.start", []string{"--cwd", outside}, plain); got != plain {
		t.Errorf("failed save must return the original error: %v", got)
	}
}
