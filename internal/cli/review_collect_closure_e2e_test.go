package cli

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

func TestCurrentCaptureResultClosesApprovedLineage(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	started := startHighRiskCLIReview(t, repo)
	store, err := reviewtransaction.CompactAuthoritativeStore(context.Background(), repo, started.LineageID)
	if err != nil {
		t.Fatal(err)
	}

	for order := 0; order < 4; order++ {
		var out bytes.Buffer
		args := []string{"status", "--cwd", repo, "--lineage", started.LineageID, "--contract", ReviewIntegrationContractV2, "--next-transition"}
		if err := RunReview(args, &out); err != nil {
			t.Fatalf("STATUS before lens %d capture: %v", order, err)
		}
		var status ReviewTargetStatusResult
		decodeStrictReviewJSON(t, out.Bytes(), &status)
		if status.Authority == nil || status.Authority.LineageID != started.LineageID {
			t.Fatalf("STATUS before lens %d authority = %+v, want lineage %q", order, status.Authority, started.LineageID)
		}
		next := status.NextTransition
		if next == nil || next.Kind != reviewNextTransitionCollect || next.ReasonCode != "reviewer_results_required" {
			t.Fatalf("STATUS before lens %d next transition = %+v, want the reviewer result collect", order, next)
		}
		if next.Collect == nil || len(next.Collect.Inputs) != 4-order || next.Collect.Inputs[0].CaptureOperation != reviewCaptureResultCaptureOperation {
			t.Fatalf("STATUS before lens %d collect = %+v, want %d capture-result inputs", order, next.Collect, 4-order)
		}
		captureCLIReviewerResult(t, repo, started, order)
	}

	assertApprovedCompactAuthorityBurned(t, store, started.LineageID)
}

func TestLastCleanReviewerCaptureNeverStrandsARefuterSlot(t *testing.T) {
	reviewEnabledHome(t)
	repo, started, store, record := newArtifactReview(t, false)
	lens := record.State.SelectedLenses[0]
	path := filepath.Join(t.TempDir(), "result.json")
	if err := os.WriteFile(path, admittedReviewerPayloadForTest(t, repo, record, lens, 0), 0o600); err != nil {
		t.Fatal(err)
	}

	var output bytes.Buffer
	args := []string{"--cwd", repo, "--lineage", started.LineageID, "--target", record.State.InitialSnapshot.Identity, "--lens", lens, "--order", "0", "--input", path}
	if err := RunReviewCaptureResult(args, &output); err != nil {
		t.Fatal(err)
	}
	var closure reviewLastEventClosureResult
	decodeStrictReviewJSON(t, output.Bytes(), &closure)
	if closure.Operation != "review/capture-result" || closure.State != reviewtransaction.StateApproved {
		t.Fatalf("closure = %+v, want an approved capture-result closure", closure)
	}
	assertApprovedCompactAuthorityBurned(t, store, started.LineageID)
}

func TestLastRecapturedLensDrivesTheCurrentCorrectionPlan(t *testing.T) {
	reviewEnabledHome(t)
	repo, started, store, record := newArtifactReview(t, true)
	lenses := record.State.SelectedLenses

	for order, lens := range lenses {
		findings := []facadeFinding{}
		if order == len(lenses)-1 {
			findings = []facadeFinding{{
				ID:                reviewtransaction.FindingIDPrefixForLens(lens) + "001",
				Lens:              lens,
				Location:          record.State.InitialSnapshot.Paths[0] + ":1",
				Severity:          "CRITICAL",
				Claim:             "the final reviewed line is incorrect",
				ProofRefs:         []string{"the changed line was inspected"},
				EvidenceClass:     reviewtransaction.EvidenceDeterministic,
				CausalDisposition: reviewtransaction.CausalIntroduced,
			}}
		}
		var buf bytes.Buffer
		captureCLIReviewerResultWithFindings(t, repo, started, order, findings, &buf)
	}
	corroborateRefuterClaimsForTest(t, repo, started.LineageID)

	current, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if current.State.State != reviewtransaction.StateCorrectionRequired {
		t.Fatalf("state = %q, want correction_required", current.State.State)
	}
	request, err := reviewtransaction.BuildCorrectionPlanRequest(current.State, current.State.CapturePhaseRevision)
	if err != nil {
		t.Fatal(err)
	}
	var discard bytes.Buffer
	args := []string{
		"--cwd", repo, "--lineage", started.LineageID, "--target", request.TargetIdentity,
		"--expected-revision", current.State.CapturePhaseRevision, "--request-hash", request.RequestHash,
		"--correction-lines", "1",
	}
	if err := RunReviewCaptureCorrectionPlan(args, &discard); err != nil {
		t.Fatalf("capture current correction plan: %v", err)
	}

	planned, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if planned.State.ProposedCorrectionLines == nil || *planned.State.ProposedCorrectionLines != 1 {
		t.Fatalf("proposed correction lines = %v, want 1", planned.State.ProposedCorrectionLines)
	}
}

func TestPartialCaptureCollectTransitionNeverTerminates(t *testing.T) {
	reviewEnabledHome(t)
	repo, lineage, _, _, missing := partiallyCapturedReview(t)

	var out bytes.Buffer
	if err := RunReview([]string{"status", "--contract", ReviewIntegrationContractV2, "--next-transition", "--cwd", repo, "--lineage", lineage}, &out); err != nil {
		t.Fatal(err)
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, out.Bytes(), &status)
	next := status.NextTransition
	if next == nil || next.Kind != reviewNextTransitionCollect || next.ReasonCode != "reviewer_results_required" {
		t.Fatalf("next transition = %+v, want the reviewer result collect", next)
	}
	if next.Collect == nil || len(next.Collect.Inputs) != 1 {
		t.Fatalf("collect = %+v, want exactly one input", next.Collect)
	}
	if arguments := fmt.Sprint(next.Collect.Inputs[0].Arguments); !strings.Contains(arguments, missing) {
		t.Fatalf("collect input arguments %s do not name the missing lens %q", arguments, missing)
	}
}

// k16AbandonPartialReview runs abandon for the partial review with an
// authorization rendered from discarded.
func k16AbandonPartialReview(t *testing.T, repo, lineage, snapshotIdentity, revision string, discarded reviewtransaction.CompactDiscardedWorkSummary, out *bytes.Buffer) error {
	t.Helper()
	actor, reason := "maintainer@example.com", "operator_disposition"
	authorization := reviewtransaction.RenderCompactAbandonAuthorization(lineage, revision, snapshotIdentity, actor, reason, discarded)
	return RunReview([]string{
		"abandon", "--cwd", repo, "--lineage", lineage, "--expected-revision", revision,
		"--reason", reason, "--actor", actor, "--maintainer-authorization", authorization,
	}, out)
}

func TestAbandonQuarantinesPartialReviewWithV2Binding(t *testing.T) {
	reviewEnabledHome(t)
	repo, lineage, snapshotIdentity, _, _ := partiallyCapturedReview(t)
	eligibility, err := reviewtransaction.InspectCompactPristineAbandonment(context.Background(), repo, lineage)
	if err != nil || !eligibility.Eligible {
		t.Fatalf("abandon eligibility = %+v, %v; want eligible", eligibility, err)
	}

	var out bytes.Buffer
	if err := k16AbandonPartialReview(t, repo, lineage, snapshotIdentity, eligibility.Revision, eligibility.DiscardedWork, &out); err != nil {
		t.Fatalf("review abandon with v2 binding: %v", err)
	}
	var result ReviewAbandonResult
	decodeStrictReviewJSON(t, out.Bytes(), &result)

	proof := result.Record.Abandonment
	if proof == nil {
		t.Fatal("abandon record carries no abandonment proof")
	}
	if proof.Schema != "lsh.review-abandon-authorization/v2" {
		t.Fatalf("abandonment schema = %q", proof.Schema)
	}
	if got, want := strings.Join(proof.DiscardedWork.CapturedLensResults, ","), strings.Join(eligibility.DiscardedWork.CapturedLensResults, ","); got != want {
		t.Fatalf("discarded lens results = %q, want %q", got, want)
	}
	if proof.DiscardedWork.FindingsPresent != eligibility.DiscardedWork.FindingsPresent {
		t.Fatalf("discarded findings present = %t, want %t", proof.DiscardedWork.FindingsPresent, eligibility.DiscardedWork.FindingsPresent)
	}
	if _, err := os.Stat(filepath.Join(reviewCLIAuthorityRoot(t, repo), "v2", lineage)); !os.IsNotExist(err) {
		t.Fatalf("abandoned lineage authority still exists: %v", err)
	}
}

func TestAbandonRefusesBindingWithChangedDiscardedWork(t *testing.T) {
	reviewEnabledHome(t)
	repo, lineage, snapshotIdentity, _, _ := partiallyCapturedReview(t)
	eligibility, err := reviewtransaction.InspectCompactPristineAbandonment(context.Background(), repo, lineage)
	if err != nil || !eligibility.Eligible || len(eligibility.DiscardedWork.CapturedLensResults) == 0 {
		t.Fatalf("abandon eligibility = %+v, %v; want eligible with captured lens results", eligibility, err)
	}

	understated := eligibility.DiscardedWork
	understated.CapturedLensResults = nil
	var discard bytes.Buffer
	err = k16AbandonPartialReview(t, repo, lineage, snapshotIdentity, eligibility.Revision, understated, &discard)
	if err == nil || !strings.Contains(err.Error(), "exact maintainer authorization binding") {
		t.Fatalf("abandon with understated work = %v, want an exact binding refusal", err)
	}
	if _, err := os.Stat(filepath.Join(reviewCLIAuthorityRoot(t, repo), "v2", lineage)); err != nil {
		t.Fatalf("refused abandon removed the lineage authority: %v", err)
	}
}
