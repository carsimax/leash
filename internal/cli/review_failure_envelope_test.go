package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// assertNoPrivateReviewOperationFields fails when any object key in the JSON
// payload, compared case-insensitively, names a private operation detail.
func assertNoPrivateReviewOperationFields(t *testing.T, payload []byte) {
	t.Helper()
	var document any
	if err := json.Unmarshal(payload, &document); err != nil {
		t.Fatalf("decode negotiated operation payload: %v: %s", err, payload)
	}
	private := map[string]struct{}{}
	for _, key := range []string{"model", "provider", "profile", "cwd", "repository", "store_path", "receipt_path", "binding_path"} {
		private[key] = struct{}{}
	}
	if key := findCapabilityForbiddenField(document, private); key != "" {
		t.Fatalf("negotiated operation exposed private field %q: %s", key, payload)
	}
}

// k23FailureShape is the subset of envelope fields a row of these tests pins.
type k23FailureShape struct {
	phase         string
	code          string
	mutation      ReviewMutationOutcome
	applicability string
	retrySafe     bool
	replayability reviewtransaction.Replayability
	next          string
}

// k23AssertFailureShape compares each non-empty field of want with failure;
// retry-safe is always compared.
func k23AssertFailureShape(t *testing.T, label string, failure ReviewIntegrationFailure, want k23FailureShape) {
	t.Helper()
	mismatch := failure.RetrySafe != want.retrySafe ||
		(want.phase != "" && failure.Phase != want.phase) ||
		(want.code != "" && failure.Code != want.code) ||
		(want.mutation != "" && failure.MutationOutcome != want.mutation) ||
		(want.applicability != "" && failure.AuthorityApplicability != want.applicability) ||
		(want.replayability != "" && failure.Replayability != want.replayability) ||
		(want.next != "" && failure.NextAction != want.next)
	if mismatch {
		t.Fatalf("%s = %#v", label, failure)
	}
}

func TestNegotiatedReviewFailuresUseOneEnvelopeAcrossRoutes(t *testing.T) {
	routes := []struct {
		name      string
		args      []string
		operation string
	}{
		{"capabilities", []string{"capabilities", "unexpected"}, "review.capabilities"},
		{"start", []string{"start", "--contract", ReviewIntegrationContractV2, "unexpected"}, "review.start"},
		{"status", []string{"status", "--contract", ReviewIntegrationContractV2, "unexpected"}, "review.status"},
		{"validate", []string{"validate", "--contract", ReviewIntegrationContractV2, "unexpected"}, "review.validate"},
	}
	for _, route := range routes {
		t.Run(route.name, func(t *testing.T) {
			var stdout bytes.Buffer
			err := RunReview(route.args, &stdout)
			if err == nil {
				t.Fatal("negotiated invalid request succeeded")
			}
			failure := decodeReviewIntegrationFailure(t, stdout.Bytes())
			if failure.Operation != route.operation || failure.Code != "invalid_request" ||
				failure.MutationOutcome != ReviewMutationNotStarted || !failure.RetrySafe ||
				failure.Replayability != reviewtransaction.ReplayabilityNotReplayable {
				t.Fatalf("failure = %#v", failure)
			}
			var typed *ReviewIntegrationFailureError
			if !errors.As(err, &typed) {
				t.Fatalf("error = %T, want *ReviewIntegrationFailureError", err)
			}
			assertNoPrivateReviewOperationFields(t, stdout.Bytes())
		})
	}
}

func TestNegotiatedReviewContractFailuresArePreMutationAndLegacyErrorsStayCompatible(t *testing.T) {
	for _, row := range []struct {
		name string
		args []string
		code string
	}{
		{"capabilities unsupported", []string{"capabilities", "--contract", "lsh.review-integration/v3"}, "unsupported_contract"},
		{"start empty", []string{"start", "--contract="}, "empty_contract"},
	} {
		t.Run(row.name, func(t *testing.T) {
			var stdout bytes.Buffer
			if err := RunReview(row.args, &stdout); err == nil {
				t.Fatal("invalid contract request succeeded")
			}
			failure := decodeReviewIntegrationFailure(t, stdout.Bytes())
			if failure.Code != row.code || failure.MutationOutcome != ReviewMutationNotStarted {
				t.Fatalf("failure = %#v", failure)
			}
		})
	}

	// Without --contract the plain route answers with its own error and no
	// envelope.
	var stdout bytes.Buffer
	err := RunReview([]string{"start", "unexpected"}, &stdout)
	if err == nil || stdout.Len() != 0 {
		t.Fatalf("legacy invalid request = output %q, error %v", stdout.String(), err)
	}
	var typed *ReviewIntegrationFailureError
	if errors.As(err, &typed) {
		t.Fatalf("unnegotiated error became negotiated: %v", err)
	}
}

func TestRetiredBindSDDDoesNotProduceANegotiatedFailure(t *testing.T) {
	var stdout bytes.Buffer
	err := RunReview([]string{"bind-sdd", "--contract", ReviewIntegrationContractV2, "--cwd", t.TempDir()}, &stdout)
	if err == nil || !strings.Contains(err.Error(), "unknown review command") {
		t.Fatalf("retired bind-sdd error = %v", err)
	}
	if stdout.Len() != 0 {
		t.Fatalf("retired bind-sdd emitted a negotiated envelope: %q", stdout.String())
	}
}

func TestNegotiatedFailureLineageUsesCanonicalFlagParsing(t *testing.T) {
	tooLong := "r" + strings.Repeat("a", 128)
	rows := []struct {
		name      string
		operation string
		args      string
		lineage   string
	}{
		{"equals", "review.start", "--lineage=review-equals", "review-equals"},
		{"split", "review.start", "--lineage review-split", "review-split"},
		{"boolean before lineage", "review.start", "--committed-only --lineage review-after-boolean", "review-after-boolean"},
		{"other flag owns lineage-shaped value", "review.start", "--cwd --lineage=not-a-lineage", ""},
		{"double dash stops parsing", "review.start", "-- --lineage=review-after-stop", ""},
		{"positional stops parsing", "review.start", "unexpected --lineage=review-after-positional", ""},
		{"duplicate last wins", "review.start", "--lineage review-first --lineage=review-second", "review-second"},
		{"duplicate malformed last clears", "review.start", "--lineage review-first --lineage=-invalid", ""},
		{"unknown flag fails closed", "review.start", "--unknown value --lineage review-hidden", ""},
		{"unknown flag after lineage fails closed", "review.start", "--lineage review-hidden --unknown value", ""},
		{"over maximum length", "review.start", "--lineage " + tooLong, ""},
		{"start boolean before lineage", "review.start", "--committed-only --lineage review-start", "review-start"},
		{"repair boolean before lineage", "review.repair", "--preflight=false --lineage review-repair", "review-repair"},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			failure := newReviewIntegrationFailure(row.operation, strings.Fields(row.args), errors.New("transport interrupted"))
			if failure.LineageID != row.lineage {
				t.Fatalf("lineage_id = %q, want %q", failure.LineageID, row.lineage)
			}
		})
	}
}

func TestNegotiatedStatusLockFailuresAreTypedOperationSpecificAndPathFree(t *testing.T) {
	privatePath := filepath.Join(t.TempDir(), "REVIEW-MAINTENANCE.lock")
	rows := []struct {
		name      string
		err       error
		code      string
		message   string
		retrySafe bool
		next      string
	}{
		{
			name:      "timeout",
			err:       fmt.Errorf("acquire %s: %w", privatePath, &reviewtransaction.AuthorityLockTimeoutError{Timeout: 2 * time.Second}),
			code:      "authority_lock_timeout",
			message:   "Review STATUS could not acquire the authority lock within the bounded wait.",
			retrySafe: true,
			next:      "retry_with_bounded_backoff",
		},
		{
			name:      "cancelled",
			err:       fmt.Errorf("acquire %s: %w", privatePath, &reviewtransaction.AuthorityLockCancelledError{Cause: context.Canceled}),
			code:      "authority_lock_cancelled",
			message:   "Review STATUS authority lock acquisition was cancelled.",
			retrySafe: false,
			next:      "stop",
		},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			failure := newReviewIntegrationFailure("review.status", nil, row.err)
			if failure.Message != row.message {
				t.Fatalf("STATUS lock failure = %#v", failure)
			}
			k23AssertFailureShape(t, "STATUS lock failure", failure, k23FailureShape{
				phase:         "pre_native",
				code:          row.code,
				mutation:      ReviewMutationNotStarted,
				retrySafe:     row.retrySafe,
				replayability: reviewtransaction.ReplayabilityManualActionRequired,
				next:          row.next,
			})
			encoded, err := json.Marshal(failure)
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(encoded, []byte(privatePath)) || bytes.Contains(encoded, []byte("Review START")) {
				t.Fatalf("STATUS lock failure leaked private or wrong-operation detail: %s", encoded)
			}
			if err := failure.Validate(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNegotiatedGitOwnershipRefusalMapsToTypedTrustCode(t *testing.T) {
	repo := filepath.Join(t.TempDir(), "unc-style-repo")
	exception := "\nTo add an exception for this directory, call:\n\n\tgit config --global --add safe.directory " + repo
	rows := []struct {
		name   string
		output string
		code   string
		trust  bool
	}{
		{"current git wording", "fatal: detected dubious ownership in repository at '" + repo + "'" + exception, reviewGitTrustRefusalCode, true},
		{"git 2.35.2 wording", "fatal: unsafe repository ('" + repo + "' is owned by someone else)" + exception, reviewGitTrustRefusalCode, true},
		{"unrelated exit-128 failure stays generic", "fatal: not a git repository (or any of the parent directories): .git", "git_command_failed", false},
	}
	if reviewGitTrustRefusalCode != "git_repository_untrusted" || gitDieExitCode != 128 {
		t.Fatalf("trust vocabulary moved: %q / %d", reviewGitTrustRefusalCode, gitDieExitCode)
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			gitErr := &reviewtransaction.GitCommandError{
				Args:     []string{"rev-parse", "--show-toplevel"},
				ExitCode: gitDieExitCode,
				Output:   row.output,
			}
			failure := newReviewIntegrationFailure("review.status", []string{"--lineage", "git-ownership-mapper"}, gitErr)
			if failure.Code != row.code {
				t.Fatalf("code = %q, want %q (failure = %#v)", failure.Code, row.code, failure)
			}
			k23AssertFailureShape(t, "git ownership mapper failure", failure, k23FailureShape{
				phase:         "pre_native",
				mutation:      ReviewMutationNotStarted,
				applicability: "not_evaluated",
				retrySafe:     false,
				replayability: reviewtransaction.ReplayabilityManualActionRequired,
				next:          "stop",
			})
			if !row.trust {
				return
			}
			switch {
			case strings.Contains(failure.Message, gitSafeDirectoryHint):
				t.Fatalf("trust refusal prints the safe.directory remediation: %q", failure.Message)
			case !strings.Contains(failure.Message, "Restart the host process"):
				t.Fatalf("trust refusal does not tell the host to restart: %q", failure.Message)
			case strings.Contains(failure.Message, repo):
				t.Fatalf("trust refusal names the repository path: %q", failure.Message)
			}
		})
	}
}

func TestNegotiatedStoreLockPreAcquisitionFailureIsNotStarted(t *testing.T) {
	failure := newReviewIntegrationFailure("review.start", []string{"--lineage", "review-lock-boundary"},
		&reviewtransaction.StoreLockPreAcquisitionError{Err: errors.New("permission denied")})
	k23AssertFailureShape(t, "pre-lock-acquisition failure", failure, k23FailureShape{
		phase:         "pre_native",
		code:          "store_lock_unavailable",
		mutation:      ReviewMutationNotStarted,
		retrySafe:     true,
		replayability: reviewtransaction.ReplayabilityManualActionRequired,
		next:          "retry_with_bounded_backoff",
	})
	if !strings.Contains(failure.Message, "permission denied") {
		t.Fatalf("pre-lock-acquisition failure message masks cause: %q", failure.Message)
	}
}

// k23ProcessControlError is a process-control failure while inventorying
// review authority.
func k23ProcessControlError() error {
	return fmt.Errorf("inventory review authority: %w", &reviewtransaction.GitProcessControlError{
		Args:  []string{"status", "--porcelain=v2"},
		Cause: errors.New("NtResumeProcess status 0xC0000022"),
	})
}

func TestNegotiatedStatusProcessControlFailureIsTypedAndDiagnosable(t *testing.T) {
	original := reviewFacadeCommandRunner
	t.Cleanup(func() { reviewFacadeCommandRunner = original })
	reviewFacadeCommandRunner = func(context.Context, []string, io.Writer) error { return k23ProcessControlError() }

	var stdout bytes.Buffer
	if err := RunReview([]string{"status", "--contract", ReviewIntegrationContractV2}, &stdout); err == nil {
		t.Fatal("STATUS succeeded although its runner failed")
	}
	failure := decodeReviewIntegrationFailure(t, stdout.Bytes())
	if failure.Operation != "review.status" {
		t.Fatalf("process-control envelope = %#v", failure)
	}
	k23AssertFailureShape(t, "process-control envelope", failure, k23FailureShape{
		phase:         "pre_native",
		code:          "git_command_failed",
		mutation:      ReviewMutationNotStarted,
		retrySafe:     false,
		replayability: reviewtransaction.ReplayabilityManualActionRequired,
		next:          "stop",
	})
	if !strings.Contains(failure.Message, "NtResumeProcess status 0xC0000022") {
		t.Fatalf("process-control envelope masks cause: %q", failure.Message)
	}
}

func TestNegotiatedReadOnlyCatchAllScrubsItsCauseAndNeverAbsorbsProcessControl(t *testing.T) {
	catchAll := newReviewIntegrationFailure("review.status", nil, fmt.Errorf("assess negotiated review target: %w",
		errors.New("open /home/user/.git/review-authority/receipt.json: permission denied")))
	k23AssertFailureShape(t, "read-only catch-all", catchAll, k23FailureShape{
		phase:         "pre_native",
		code:          "operation_failed",
		mutation:      ReviewMutationNotStarted,
		retrySafe:     true,
		replayability: reviewtransaction.ReplayabilityNotReplayable,
		next:          "retry",
	})
	if catchAll.Message != "The negotiated read-only review operation failed safely." {
		t.Fatalf("catch-all message = %q", catchAll.Message)
	}
	if strings.Contains(catchAll.Cause, "/home/user") || !strings.Contains(catchAll.Cause, "permission denied") {
		t.Fatalf("catch-all cause = %q, want the scrubbed native cause", catchAll.Cause)
	}

	control := newReviewIntegrationFailure("review.status", nil, k23ProcessControlError())
	k23AssertFailureShape(t, "process-control failure reached the catch-all: failure", control, k23FailureShape{
		phase:         "pre_native",
		code:          "git_command_failed",
		retrySafe:     false,
		replayability: reviewtransaction.ReplayabilityManualActionRequired,
		next:          "stop",
	})
}

func TestReviewIntegrationFailureMapsTargetResolutionBeforeGateDenial(t *testing.T) {
	targetErr := &reviewtransaction.GateTargetResolutionError{
		RequiredInput: "base_ref",
		Err:           errors.New("configured upstream is missing; pass --base-ref <remote>/<branch>"),
	}
	failure := newReviewIntegrationFailure(ReviewIntegrationOperationValidate, nil, ReviewGateDeniedError{
		Result: reviewtransaction.GateInvalidated,
		Cause:  targetErr,
	})
	k23AssertFailureShape(t, "target-resolution failure mapping", failure, k23FailureShape{
		phase:         "pre_native",
		code:          "target_resolution_failed",
		mutation:      ReviewMutationNotStarted,
		applicability: "not_evaluated",
		retrySafe:     true,
		replayability: reviewtransaction.ReplayabilityNotReplayable,
		next:          "correct_request",
	})
	if len(failure.RequiredInputs) != 1 || failure.RequiredInputs[0] != "base_ref" ||
		!strings.Contains(failure.Message, "--base-ref") {
		t.Fatalf("target-resolution failure mapping = %#v", failure)
	}
	if err := failure.Validate(); err != nil {
		t.Fatal(err)
	}
}
