package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

const reviewCorrectionBudgetInBudgetCorrection = "package candidate\n\nfunc Alpha() int { return 10 }\n"

// reviewCorrectionBudgetOverBudgetCorrection is a one-line correction too
// large for the runtime budget but under the absolute ceiling.
func reviewCorrectionBudgetOverBudgetCorrection(t *testing.T) string {
	t.Helper()
	correction := "package candidate\n\nfunc Alpha() int { return 10 } // " + strings.Repeat("correction evidence no runtime can be asked to hold ", 6000) + "\n"
	if len(correction) <= reviewRuntimeBudgetTestCapBytes || len(correction) >= reviewRuntimeBudgetTestCeilingBytes {
		t.Fatalf("over-budget correction is %d bytes; it must sit over %d and under %d", len(correction), reviewRuntimeBudgetTestCapBytes, reviewRuntimeBudgetTestCeilingBytes)
	}
	return correction
}

// driveReviewToOpenTargetedValidationWithCorrection drives a staged two-file
// review to correction_required with one blocking finding on alpha.go, then
// stages correctedAlpha as the correction.
func driveReviewToOpenTargetedValidationWithCorrection(t *testing.T, lineage, correctedAlpha string) (string, reviewtransaction.CompactRecord) {
	t.Helper()
	repo := initReviewCLIRepo(t)
	for name, content := range map[string]string{
		"alpha.go": "package candidate\n\nfunc Alpha() int { return 1 }\n",
		"beta.go":  "package candidate\n\nfunc Beta() int { return 2 }\n",
	} {
		if err := os.WriteFile(filepath.Join(repo, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runReviewCLIGit(t, repo, "add", "alpha.go", "beta.go")

	output, err := k16RunNegotiatedStart(t, repo, lineage, "--projection", "staged")
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	started := decodeNegotiatedReviewStart(t, output)
	captureStarted := ReviewFacadeStartResult{
		LineageID:      started.LineageID,
		TargetIdentity: started.RepositoryContext.TargetIdentity,
		SelectedLenses: started.SelectedLenses,
	}
	for index := range started.SelectedLenses {
		findings := []facadeFinding{}
		if index == 0 {
			findings = []facadeFinding{{
				Location:          "alpha.go:3",
				Severity:          "CRITICAL",
				Claim:             "candidate exposes the wrong behavior",
				ProofRefs:         []string{"exact changed hunk", "reproduced candidate failure"},
				EvidenceClass:     "deterministic",
				CausalDisposition: "introduced",
			}}
		}
		var discard bytes.Buffer
		captureCLIReviewerResultWithFindings(t, repo, captureStarted, index, findings, &discard)
	}
	captureCorrectionPlanFromCurrentStatus(t, repo, started.LineageID, 2)

	if err := os.WriteFile(filepath.Join(repo, "alpha.go"), []byte(correctedAlpha), 0o644); err != nil {
		t.Fatal(err)
	}
	runReviewCLIGit(t, repo, "add", "alpha.go")

	_, record, err := discoverCompactFacadeReview(context.Background(), repo, lineage, false)
	if err != nil {
		t.Fatalf("discover open correction authority: %v", err)
	}
	if record.State.State != reviewtransaction.StateCorrectionRequired {
		t.Fatalf("state = %q, want correction_required", record.State.State)
	}
	return repo, record
}

// k16CorrectionStatusTransition is the part of the correction STATUS the
// budget tests read.
type k16CorrectionStatusTransition struct {
	NextTransition struct {
		Kind         string `json:"kind"`
		ReasonCode   string `json:"reason_code"`
		Continuation *struct {
			Operation string `json:"operation"`
			Command   string `json:"command"`
			Agent     string `json:"agent"`
			Detail    string `json:"detail"`
		} `json:"continuation"`
	} `json:"next_transition"`
}

// k16CorrectionStatus runs the staged correction STATUS for claude-code and
// returns its raw output with the decoded transition.
func k16CorrectionStatus(t *testing.T, repo string, record reviewtransaction.CompactRecord) ([]byte, k16CorrectionStatusTransition) {
	t.Helper()
	var out bytes.Buffer
	args := []string{"status", "--contract", ReviewIntegrationContractV2, "--cwd", repo, "--lineage", record.State.LineageID, "--next-transition", "--projection", "staged", "--agent", "claude-code"}
	if err := RunReview(args, &out); err != nil {
		t.Fatalf("correction STATUS: %v", err)
	}
	var decoded k16CorrectionStatusTransition
	if err := json.Unmarshal(out.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	return out.Bytes(), decoded
}

func TestOverBudgetCorrectionStopsTypedInsteadOfReofferingTargetedValidation(t *testing.T) {
	reviewEnabledHome(t)
	repo, record := driveReviewToOpenTargetedValidationWithCorrection(t, "correction-budget-over", reviewCorrectionBudgetOverBudgetCorrection(t))
	_, status := k16CorrectionStatus(t, repo, record)
	if status.NextTransition.Kind != "stop" || status.NextTransition.ReasonCode != "correction_context_budget_exceeded" {
		t.Fatalf("next transition = %+v, want a correction_context_budget_exceeded stop", status.NextTransition)
	}
}

func TestOverBudgetCorrectionNamesAbandonAndTheLineageIsActuallyAbandonable(t *testing.T) {
	reviewEnabledHome(t)
	repo, record := driveReviewToOpenTargetedValidationWithCorrection(t, "correction-budget-abandon", reviewCorrectionBudgetOverBudgetCorrection(t))
	lineage := record.State.LineageID

	narration := reviewStopReasonNarration["correction_context_budget_exceeded"]
	for _, want := range []string{"lsh review abandon", "cannot fit the runtime context budget"} {
		if !strings.Contains(narration, want) {
			t.Fatalf("stop narration does not contain %q: %s", want, narration)
		}
	}

	eligibility, err := reviewtransaction.InspectCompactPristineAbandonment(context.Background(), repo, lineage)
	if err != nil || !eligibility.Eligible {
		t.Fatalf("abandon eligibility = %+v, %v; want eligible", eligibility, err)
	}
	action := reviewCorrectionContextBudgetAction(eligibility, repo, lineage)
	for _, want := range []string{eligibility.Revision, lineage} {
		if !strings.Contains(action, want) {
			t.Fatalf("budget action does not contain %q: %s", want, action)
		}
	}

	actor, reason := "maintainer@example.com", "operator_disposition"
	authorization := reviewtransaction.RenderCompactAbandonAuthorization(lineage, eligibility.Revision, eligibility.SnapshotIdentity, actor, reason, eligibility.DiscardedWork)
	var out bytes.Buffer
	args := []string{"abandon", "--cwd", repo, "--lineage", lineage, "--expected-revision", eligibility.Revision, "--reason", reason, "--actor", actor, "--maintainer-authorization", authorization}
	if err := RunReview(args, &out); err != nil {
		t.Fatalf("abandon over-budget correction: %v", err)
	}
}

func TestOverBudgetCorrectionKeepsInvalidateRefusing(t *testing.T) {
	reviewEnabledHome(t)
	repo, record := driveReviewToOpenTargetedValidationWithCorrection(t, "correction-budget-invalidate", reviewCorrectionBudgetOverBudgetCorrection(t))
	var out bytes.Buffer
	args := []string{"invalidate", "--cwd", repo, "--lineage", record.State.LineageID, "--expected-revision", record.Revision, "--reason", "candidate cannot fit the runtime budget"}
	if err := RunReview(args, &out); err == nil {
		t.Fatalf("invalidate of an over-budget correction succeeded:\n%s", out.String())
	}
}

func TestCorrectionWithinBudgetStillOffersTargetedValidation(t *testing.T) {
	reviewEnabledHome(t)
	repo, record := driveReviewToOpenTargetedValidationWithCorrection(t, "correction-budget-under", reviewCorrectionBudgetInBudgetCorrection)
	_, status := k16CorrectionStatus(t, repo, record)
	if status.NextTransition.ReasonCode == "correction_context_budget_exceeded" {
		t.Fatal("an in-budget correction stopped on the correction context budget")
	}
	if status.NextTransition.Kind != "collect" || status.NextTransition.ReasonCode != "targeted_validation_required" {
		t.Fatalf("next transition = %+v, want the targeted validation collect", status.NextTransition)
	}
}

func TestOverBudgetCorrectionStopCarriesTheReleaseContinuation(t *testing.T) {
	reviewEnabledHome(t)
	repo, record := driveReviewToOpenTargetedValidationWithCorrection(t, "correction-budget-continuation", reviewCorrectionBudgetOverBudgetCorrection(t))
	raw, status := k16CorrectionStatus(t, repo, record)
	validatePublishedReviewSchema(t, compileWholeNativeStatusSchema(t, "status-v9.schema.json"), raw)

	next := status.NextTransition
	if next.ReasonCode != "correction_context_budget_exceeded" {
		t.Fatalf("reason code = %q, want correction_context_budget_exceeded", next.ReasonCode)
	}
	continuation := next.Continuation
	if continuation == nil {
		t.Fatal("budget stop carries no continuation")
	}
	wantCommand := managedAssetsContinuationExecutable() + " review abandon --cwd " + reviewTransitionShellWord(repo)
	if continuation.Operation != "abandon" || continuation.Agent != "claude-code" || continuation.Command != wantCommand {
		t.Fatalf("continuation = %+v, want abandon for claude-code running %q", continuation, wantCommand)
	}
	if !strings.Contains(continuation.Detail, "binding template") {
		t.Fatalf("continuation detail does not name the binding template: %s", continuation.Detail)
	}

	var out bytes.Buffer
	err := RunReview([]string{"abandon", "--cwd", repo}, &out)
	if err == nil || !strings.Contains(err.Error(), "--maintainer-authorization") {
		t.Fatalf("bare abandon error = %v, want it to require --maintainer-authorization", err)
	}
}

func TestCorrectionBudgetStopOmitsTheContinuationWhenReleaseIsRefused(t *testing.T) {
	if got := reviewCorrectionReleaseContinuation("/repo", "pi", &reviewtransaction.CompactAbandonEligibility{}); got != nil {
		t.Fatalf("ineligible release continuation = %+v, want nil", got)
	}
	if got := reviewCorrectionReleaseContinuation("/repo", "pi", nil); got != nil {
		t.Fatalf("missing eligibility continuation = %+v, want nil", got)
	}
}
