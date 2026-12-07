package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewerprovider"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// k15OpenStore opens the compact authority of one lineage.
func k15OpenStore(t *testing.T, repo, lineage string) reviewtransaction.CompactStore {
	t.Helper()
	store, err := reviewtransaction.CompactAuthoritativeStore(context.Background(), repo, lineage)
	if err != nil {
		t.Fatalf("open compact store for %q: %v", lineage, err)
	}
	return store
}

// k15LoadRecord loads the current compact record.
func k15LoadRecord(t *testing.T, store reviewtransaction.CompactStore) reviewtransaction.CompactRecord {
	t.Helper()
	record, err := store.Load()
	if err != nil {
		t.Fatalf("load compact authority: %v", err)
	}
	return record
}

// k15StatusByLineage runs negotiated STATUS for one lineage and decodes it.
func k15StatusByLineage(t *testing.T, repo, lineage, failure string) ReviewTargetStatusResult {
	t.Helper()
	var output bytes.Buffer
	args := []string{"status", "--cwd", repo, "--lineage", lineage, "--contract", ReviewIntegrationContractV2, "--next-transition"}
	if err := RunReview(args, &output); err != nil {
		t.Fatalf("%s: %v\n%s", failure, err, output.String())
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, output.Bytes(), &status)
	return status
}

// k15Acknowledge runs acknowledge-approved for one revision and token.
func k15Acknowledge(repo, lineage, target, revision, token string, stdout io.Writer) error {
	return RunReview([]string{
		"acknowledge-approved", "--cwd", repo,
		"--lineage", lineage,
		"--target", target,
		"--expected-revision", revision,
		"--token", token,
	}, stdout)
}

// k15SevereFinding is the introduced, deterministic finding that sends the
// high-risk review into correction.
func k15SevereFinding() facadeFinding {
	return facadeFinding{
		ID:                "R3-001",
		Location:          "internal/auth/session.go:4",
		Severity:          "CRITICAL",
		Claim:             "the candidate introduces an observable authentication failure",
		ProofRefs:         []string{"the changed line deterministically causes the reproduced failure"},
		EvidenceClass:     reviewtransaction.EvidenceDeterministic,
		CausalDisposition: reviewtransaction.CausalIntroduced,
	}
}

// k15CaptureCleanLeadingLenses captures clean results for every lens but the
// last one.
func k15CaptureCleanLeadingLenses(t *testing.T, repo string, started ReviewFacadeStartResult) {
	t.Helper()
	for order := 0; order < len(started.SelectedLenses)-1; order++ {
		var discard bytes.Buffer
		captureCleanCLIReviewerResult(t, repo, started, order, &discard)
	}
}

func assertAcknowledgedEnvelope(t *testing.T, output []byte, lineage, target, revision string) {
	t.Helper()
	var got reviewAcknowledgedResult
	if err := json.Unmarshal(output, &got); err != nil {
		t.Fatalf("acknowledgement output is not one JSON envelope: %v\n%s", err, output)
	}
	want := reviewAcknowledgedResult{
		Schema:           reviewAcknowledgedSchema,
		Operation:        "review/acknowledge-approved",
		Action:           "acknowledged",
		LineageID:        lineage,
		TargetIdentity:   target,
		ConsumedRevision: revision,
		Authority:        "burned",
	}
	if got != want {
		t.Fatalf("acknowledgement envelope = %+v, want %+v", got, want)
	}
}

func runSelectorlessNegotiatedStatus(t *testing.T, repo string) ReviewTargetStatusResult {
	t.Helper()
	var output bytes.Buffer
	args := []string{"status", "--cwd", repo, "--contract", ReviewIntegrationContractV2, "--agent", "claude-code", "--next-transition"}
	if err := RunReview(args, &output); err != nil {
		t.Fatalf("selectorless negotiated STATUS: %v\n%s", err, output.String())
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, output.Bytes(), &status)
	if err := status.Validate(); err != nil {
		t.Fatalf("selectorless negotiated STATUS is invalid: %v\n%s", err, output.String())
	}
	return status
}

func startZeroLensPendingAcknowledgement(t *testing.T) (string, ReviewIntegrationStartResult, reviewtransaction.CompactStore, reviewtransaction.ApprovedCompactAcknowledgement) {
	t.Helper()
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeZeroLensDocumentationCandidate(t, repo)
	offered := runSelectorlessNegotiatedStatus(t, repo)
	started := runNegotiatedReviewStart(t, repo, startTransitionArgumentValue(t, offered, "lineage"))
	if started.State != reviewtransaction.StateApproved || len(started.SelectedLenses) != 0 {
		t.Fatalf("zero-lens START = state %q lenses %v, want approved with no lenses", started.State, started.SelectedLenses)
	}
	store := k15OpenStore(t, repo, started.LineageID)
	record := k15LoadRecord(t, store)
	pending, present := reviewtransaction.PendingApprovedCompactAcknowledgement(record)
	if !present {
		t.Fatal("zero-lens START left no pending acknowledgement")
	}
	return repo, started, store, pending
}

func correctionRequiredForPlanCapture(t *testing.T) (string, ReviewFacadeStartResult, reviewtransaction.CompactStore, reviewtransaction.CompactRecord, reviewtransaction.CorrectionPlanRequest) {
	t.Helper()
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	started := startHighRiskCLIReview(t, repo)
	k15CaptureCleanLeadingLenses(t, repo, started)
	var severe bytes.Buffer
	captureCLIReviewerResultWithFindings(t, repo, started, 3, []facadeFinding{k15SevereFinding()}, &severe)
	corroborateRefuterClaimsForTest(t, repo, started.LineageID)
	store := k15OpenStore(t, repo, started.LineageID)
	record := k15LoadRecord(t, store)
	request, err := reviewtransaction.BuildCorrectionPlanRequest(record.State, record.State.CapturePhaseRevision)
	if err != nil {
		t.Fatalf("build correction plan request: %v", err)
	}
	return repo, started, store, record, request
}

// k15AssertSelectorlessAcknowledgementOffer checks that selectorless STATUS
// replays the pending acknowledgement of the current target.
func k15AssertSelectorlessAcknowledgementOffer(t *testing.T, status ReviewTargetStatusResult, repo, lineage string, pending reviewtransaction.ApprovedCompactAcknowledgement) {
	t.Helper()
	if status.Applicability != reviewtransaction.TargetApplicabilityCurrent {
		t.Fatalf("selectorless applicability = %q, want %q", status.Applicability, reviewtransaction.TargetApplicabilityCurrent)
	}
	if status.NextTransition == nil || status.NextTransition.Kind != reviewNextTransitionExecute || status.NextTransition.ReasonCode != "approved_acknowledgement_required" {
		t.Fatalf("selectorless next transition = %+v", status.NextTransition)
	}
	assertApprovedAcknowledgementTransition(t, status.NextTransition.Execute, repo, lineage, pending.TargetIdentity, pending.ExpectedRevision)
}

func TestLastReviewerCaptureIssuesReplayableAcknowledgementThenBurns(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	started := startHighRiskCLIReview(t, repo)
	store := k15OpenStore(t, repo, started.LineageID)
	last := len(started.SelectedLenses) - 1

	for order := 0; order < last; order++ {
		var discard bytes.Buffer
		captureCleanCLIReviewerResult(t, repo, started, order, &discard)
		if _, err := store.Load(); err != nil {
			t.Fatalf("authority disappeared before the final lens: %v", err)
		}
	}

	var terminalOutput bytes.Buffer
	captureCleanCLIReviewerResult(t, repo, started, last, &terminalOutput)
	var terminal reviewLastEventClosureResult
	if err := json.Unmarshal(terminalOutput.Bytes(), &terminal); err != nil {
		t.Fatalf("decode terminal capture: %v\n%s", err, terminalOutput.String())
	}
	if terminal.Operation != "review/capture-result" || terminal.LineageID != started.LineageID ||
		terminal.State != reviewtransaction.StateApproved || !strings.Contains(terminal.Action, "acknowledgement") ||
		terminal.StatusContinuation != nil {
		t.Fatalf("terminal capture = %+v", terminal)
	}
	assertApprovedAcknowledgementTransition(t, terminal.Acknowledgement, repo, started.LineageID, started.TargetIdentity, terminal.StoreRevision)
	if _, err := store.Load(); err != nil {
		t.Fatalf("terminal capture burned pending authority: %v", err)
	}

	var restartOutput bytes.Buffer
	if err := RunReview([]string{"status", "--cwd", repo, "--lineage", started.LineageID, "--contract", ReviewIntegrationContractV2, "--next-transition"}, &restartOutput); err != nil {
		t.Fatalf("restart status: %v\n%s", err, restartOutput.String())
	}
	var restart ReviewTargetStatusResult
	decodeStrictReviewJSON(t, restartOutput.Bytes(), &restart)
	if restart.NextTransition == nil || restart.NextTransition.Kind != reviewNextTransitionExecute || restart.NextTransition.ReasonCode != "approved_acknowledgement_required" {
		t.Fatalf("restart next transition = %+v", restart.NextTransition)
	}
	assertApprovedAcknowledgementTransition(t, restart.NextTransition.Execute, repo, started.LineageID, started.TargetIdentity, terminal.StoreRevision)
	if restart.NextTransition.Execute.Command != terminal.Acknowledgement.Command {
		t.Fatalf("restart command %q, want %q", restart.NextTransition.Execute.Command, terminal.Acknowledgement.Command)
	}

	token := terminal.Acknowledgement.Arguments[4].Value
	wrong := strings.Repeat("0", 64)
	if wrong == token {
		wrong = strings.Repeat("1", 64)
	}
	if err := k15Acknowledge(repo, started.LineageID, started.TargetIdentity, terminal.StoreRevision, wrong, io.Discard); err == nil {
		t.Fatal("acknowledgement with a wrong token succeeded")
	}
	if _, err := store.Load(); err != nil {
		t.Fatalf("wrong-token acknowledgement burned authority: %v", err)
	}

	var acknowledged bytes.Buffer
	if err := k15Acknowledge(repo, started.LineageID, started.TargetIdentity, terminal.StoreRevision, token, &acknowledged); err != nil {
		t.Fatalf("acknowledge approved review: %v\n%s", err, acknowledged.String())
	}
	assertApprovedCompactAuthorityBurned(t, store, started.LineageID)
	assertAcknowledgedEnvelope(t, acknowledged.Bytes(), started.LineageID, started.TargetIdentity, terminal.StoreRevision)

	if err := k15Acknowledge(repo, started.LineageID, started.TargetIdentity, terminal.StoreRevision, token, io.Discard); err == nil {
		t.Fatal("replayed acknowledgement recreated or burned authority")
	}
	assertApprovedCompactAuthorityBurned(t, store, started.LineageID)
}

func TestLastReviewerCaptureReturnsAdvisoriesBeforeBurn(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	started := startHighRiskCLIReview(t, repo)
	store := k15OpenStore(t, repo, started.LineageID)
	k15CaptureCleanLeadingLenses(t, repo, started)

	warning := facadeFinding{
		ID:        "R3-W01",
		Location:  "internal/auth/session.go:4",
		Severity:  "WARNING",
		Claim:     "the token check could be easier to read",
		ProofRefs: []string{"the exact changed line was inspected"},
	}
	var output bytes.Buffer
	captureCLIReviewerResultWithFindings(t, repo, started, 3, []facadeFinding{warning}, &output)

	var terminal struct {
		State            reviewtransaction.State               `json:"state"`
		ReviewerResults  []reviewtransaction.LensResult        `json:"reviewer_results"`
		AdvisoryFindings *reviewtransaction.AdvisoryFindingSet `json:"advisory_findings"`
	}
	if err := json.Unmarshal(output.Bytes(), &terminal); err != nil {
		t.Fatalf("decode terminal capture: %v\n%s", err, output.String())
	}
	if terminal.State != reviewtransaction.StateApproved || len(terminal.ReviewerResults) != 4 {
		t.Fatalf("terminal capture state %q with %d reviewer results", terminal.State, len(terminal.ReviewerResults))
	}
	for order, result := range terminal.ReviewerResults {
		if result.Lens != started.SelectedLenses[order] {
			t.Fatalf("reviewer result %d lens = %q, want %q", order, result.Lens, started.SelectedLenses[order])
		}
		if len(result.Evidence) != 1 || result.Evidence[0] != k15CLICaptureEvidence {
			t.Fatalf("reviewer result %d evidence = %v", order, result.Evidence)
		}
		if !strings.HasPrefix(result.ResultHash, "sha256:") || len(result.ResultHash) != 7+64 {
			t.Fatalf("reviewer result %d hash = %q", order, result.ResultHash)
		}
	}
	lastFindings := terminal.ReviewerResults[len(terminal.ReviewerResults)-1].Findings
	wantFinding := reviewtransaction.Finding{
		ID:        "R3-W01",
		Lens:      "reliability",
		Location:  "internal/auth/session.go:4",
		Severity:  "WARNING",
		Claim:     "the token check could be easier to read",
		ProofRefs: []string{"the exact changed line was inspected"},
	}
	if len(lastFindings) != 1 || !reflect.DeepEqual(lastFindings[0], wantFinding) {
		t.Fatalf("last reviewer findings = %+v, want [%+v]", lastFindings, wantFinding)
	}
	if terminal.AdvisoryFindings == nil || len(terminal.AdvisoryFindings.Findings) != 1 || terminal.AdvisoryFindings.Findings[0].ID != "R3-W01" {
		t.Fatalf("advisory findings = %+v", terminal.AdvisoryFindings)
	}
	assertApprovedCompactAuthorityBurned(t, store, started.LineageID)
}

func TestLastReviewerCaptureOpensBoundedCorrectionForSevereFinding(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	started := startHighRiskCLIReview(t, repo)
	store := k15OpenStore(t, repo, started.LineageID)
	k15CaptureCleanLeadingLenses(t, repo, started)

	var output bytes.Buffer
	captureCLIReviewerResultWithFindings(t, repo, started, 3, []facadeFinding{k15SevereFinding()}, &output)
	var terminal struct {
		Operation       string                  `json:"operation"`
		State           reviewtransaction.State `json:"state"`
		Action          string                  `json:"action"`
		ReviewerResults json.RawMessage         `json:"reviewer_results"`
	}
	if err := json.Unmarshal(output.Bytes(), &terminal); err != nil {
		t.Fatalf("decode terminal capture: %v\n%s", err, output.String())
	}
	if terminal.Operation != "review/capture-result" || terminal.State != reviewtransaction.StateCorrectionRequired ||
		len(terminal.ReviewerResults) != 0 || !strings.Contains(terminal.Action, "bounded correction") {
		t.Fatalf("severe terminal capture = %s", output.String())
	}
	record, err := store.Load()
	if err != nil {
		t.Fatalf("correction authority was burned: %v", err)
	}
	if record.State.State != reviewtransaction.StateCorrectionRequired || !reflect.DeepEqual(record.State.FixFindingIDs, []string{"R3-001"}) {
		t.Fatalf("correction authority = state %q fix findings %v", record.State.State, record.State.FixFindingIDs)
	}
}

func TestConcurrentFinalLensCaptureElectsOneCloserAndLeavesNoAuthority(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	started := startHighRiskCLIReview(t, repo)
	store := k15OpenStore(t, repo, started.LineageID)
	k15CaptureCleanLeadingLenses(t, repo, started)
	args := k15CLIReviewerCaptureArgs(t, repo, started, 3, []facadeFinding{})

	const attempts = 8
	outputs := make([]bytes.Buffer, attempts)
	errs := make([]error, attempts)
	var ready, done sync.WaitGroup
	ready.Add(1)
	done.Add(attempts)
	for index := 0; index < attempts; index++ {
		go func(index int) {
			defer done.Done()
			ready.Wait()
			errs[index] = RunReviewCaptureResult(args, &outputs[index])
		}(index)
	}
	ready.Done()
	done.Wait()

	terminals := 0
	for index := range outputs {
		if errs[index] != nil {
			continue
		}
		var envelope struct {
			Schema string                  `json:"schema"`
			State  reviewtransaction.State `json:"state"`
		}
		if err := json.Unmarshal(outputs[index].Bytes(), &envelope); err != nil {
			t.Fatalf("decode attempt %d: %v\n%s", index, err, outputs[index].String())
		}
		if envelope.Schema == reviewLastEventClosureSchema {
			if envelope.State != reviewtransaction.StateApproved {
				t.Fatalf("terminal attempt %d state = %q", index, envelope.State)
			}
			terminals++
		}
	}
	if terminals != 1 {
		t.Fatalf("terminal responses = %d, want 1; errors: %v", terminals, errs)
	}
	assertApprovedCompactAuthorityBurned(t, store, started.LineageID)
}

func TestStatusRoutesCompiledValidatorToTerminalCapture(t *testing.T) {
	reviewEnabledHome(t)
	repo, lineage, _ := providerCorrectionReadyWithoutVerificationEvidence(t)

	var output bytes.Buffer
	args := []string{"status", "--cwd", repo, "--lineage", lineage, "--contract", ReviewIntegrationContractV2, "--agent", "claude-code", "--next-transition"}
	if err := RunReview(args, &output); err != nil {
		t.Fatalf("compiled validator status: %v\n%s", err, output.String())
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, output.Bytes(), &status)
	if err := status.Validate(); err != nil {
		t.Fatalf("compiled validator status is invalid: %v", err)
	}
	if status.NextTransition == nil || status.NextTransition.ReasonCode != "targeted_validation_required" {
		t.Fatalf("next transition = %+v", status.NextTransition)
	}
	if status.NextTransition.Collect == nil || len(status.NextTransition.Collect.Inputs) != 1 ||
		status.NextTransition.Collect.Inputs[0].CaptureOperation != reviewCaptureValidationCaptureOperation {
		t.Fatalf("collect = %+v", status.NextTransition.Collect)
	}
}

func TestCompiledTargetedValidatorCaptureClosesOnItsTerminalEvent(t *testing.T) {
	reviewEnabledHome(t)
	repo, lineage, request := providerCorrectionReadyWithoutVerificationEvidence(t)
	store := k15OpenStore(t, repo, lineage)
	record := k15LoadRecord(t, store)

	previous := reviewProviderAdapterFor
	t.Cleanup(func() { reviewProviderAdapterFor = previous })
	reviewProviderAdapterFor = func(_ reviewerprovider.Contract, agent model.AgentID) (reviewerprovider.Adapter, error) {
		if agent != model.AgentClaudeCode {
			return nil, errors.New("unexpected runtime")
		}
		return providerTestAdapter{raw: providerTargetedValidationPayload(t, request)}, nil
	}

	var output bytes.Buffer
	if err := RunReviewCaptureValidation([]string{
		"--cwd", repo,
		"--lineage", lineage,
		"--target", request.CorrectionTargetIdentity,
		"--expected-revision", record.State.CapturePhaseRevision,
		"--request-hash", request.RequestHash,
		"--agent", "claude-code",
		"--execute=true",
	}, &output); err != nil {
		t.Fatalf("compiled capture-validation: %v\n%s", err, output.String())
	}
	var closure reviewLastEventClosureResult
	decodeStrictReviewJSON(t, output.Bytes(), &closure)
	if closure.Operation != "review/capture-validation" || closure.State != reviewtransaction.StateApproved ||
		closure.Action != reviewApprovedLastEventAcknowledgementAction || closure.Acknowledgement == nil ||
		closure.ReviewerResults == nil || len(*closure.ReviewerResults) != 1 {
		t.Fatalf("validator closure = %s", output.String())
	}
	assertApprovedCompactAuthorityBurned(t, store, lineage)
}

func TestReviewStartWithZeroLensesIssuesAcknowledgement(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	lineage := startLowRiskFacadeReview(t, repo)
	store := k15OpenStore(t, repo, lineage)
	record, err := store.Load()
	if err != nil || record.State.State != reviewtransaction.StateApproved {
		t.Fatalf("zero-lens START did not retain its approved authority: %v", err)
	}
	if _, pending := reviewtransaction.PendingApprovedCompactAcknowledgement(record); !pending {
		t.Fatal("zero-lens START left no pending acknowledgement")
	}
	assertApprovedCompactAuthorityBurned(t, store, lineage)
}

func TestCaptureCorrectionPlanBindsExactRequestAndRefusesBudgetOverrun(t *testing.T) {
	planArgs := func(repo, lineage string, record reviewtransaction.CompactRecord, request reviewtransaction.CorrectionPlanRequest, lines string) []string {
		return []string{
			"capture-correction-plan", "--cwd", repo,
			"--lineage", lineage,
			"--target", request.TargetIdentity,
			"--expected-revision", record.State.CapturePhaseRevision,
			"--request-hash", request.RequestHash,
			"--correction-lines", lines,
		}
	}

	repo, started, store, record, request := correctionRequiredForPlanCapture(t)
	var output bytes.Buffer
	if err := RunReview(planArgs(repo, started.LineageID, record, request, "1"), &output); err != nil {
		t.Fatalf("capture correction plan: %v\n%s", err, output.String())
	}
	planned, err := store.Load()
	if err != nil {
		t.Fatalf("load planned authority: %v", err)
	}
	if planned.State.ProposedCorrectionLines == nil || *planned.State.ProposedCorrectionLines != 1 {
		t.Fatalf("proposed correction lines = %v, want 1", planned.State.ProposedCorrectionLines)
	}

	repo, started, store, record, request = correctionRequiredForPlanCapture(t)
	overrun := strconv.Itoa(request.CorrectionBudget + 1)
	err = RunReview(planArgs(repo, started.LineageID, record, request, overrun), io.Discard)
	if !reviewtransaction.IsCorrectionBudgetExceeded(err) {
		t.Fatalf("budget overrun error = %v, want a correction budget refusal", err)
	}
	refused, err := store.Load()
	if err != nil {
		t.Fatalf("load refused authority: %v", err)
	}
	if refused.Revision != record.Revision || refused.State.ProposedCorrectionLines != nil {
		t.Fatalf("budget overrun mutated authority: revision %q (want %q), proposed lines %v", refused.Revision, record.Revision, refused.State.ProposedCorrectionLines)
	}
}

func TestPublicReviewFinalizeIsUnknown(t *testing.T) {
	for _, args := range [][]string{
		{"finalize"},
		{"finalize", "--contract", ReviewIntegrationContractV2, "--lineage", "retired-finalize"},
	} {
		err := RunReview(args, io.Discard)
		if err == nil || !strings.Contains(err.Error(), "unknown review command") {
			t.Fatalf("review %q error = %v, want unknown review command", args, err)
		}
	}
}

func TestStatusNeverEmitsFinalizeOrFinalEvidenceRoutes(t *testing.T) {
	repo, started, _, _, _ := correctionRequiredForPlanCapture(t)
	var output bytes.Buffer
	if err := RunReview([]string{"status", "--cwd", repo, "--lineage", started.LineageID, "--contract", ReviewIntegrationContractV2, "--next-transition"}, &output); err != nil {
		t.Fatalf("status for correction plan: %v\n%s", err, output.String())
	}
	for _, retired := range []string{"review.finalize", "final_evidence", "verification_evidence", "retry-final-verification"} {
		if strings.Contains(output.String(), retired) {
			t.Fatalf("status emitted retired route %q:\n%s", retired, output.String())
		}
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, output.Bytes(), &status)
	if status.NextTransition == nil || status.NextTransition.ReasonCode != "correction_plan_required" {
		t.Fatalf("next transition = %+v", status.NextTransition)
	}
	if status.NextTransition.Collect == nil || len(status.NextTransition.Collect.Inputs) != 1 ||
		status.NextTransition.Collect.Inputs[0].CaptureOperation != reviewCaptureCorrectionPlanOperation {
		t.Fatalf("collect = %+v", status.NextTransition.Collect)
	}
}

func TestCompiledRefuterClosesOnTheFinalLensCapture(t *testing.T) {
	reviewEnabledHome(t)
	repo, binding, record, _ := newCandidateInspectionReview(t, "candidate\n", false)
	providerResult := admittedReviewerResultForTest(t, repo, record, record.State.SelectedLenses[0], 0)
	providerResult.Findings = []facadeFinding{{
		ID:                "R3-001",
		Location:          "tracked.txt:1",
		Severity:          "CRITICAL",
		Claim:             "candidate failure",
		ProofRefs:         []string{"tracked.txt:1 candidate-specific proof"},
		EvidenceClass:     reviewtransaction.EvidenceInferential,
		CausalDisposition: reviewtransaction.CausalBehaviorActivated,
	}}
	payload, err := json.Marshal(providerResult)
	if err != nil {
		t.Fatalf("marshal provider result: %v", err)
	}

	previous := reviewProviderAdapterFor
	t.Cleanup(func() { reviewProviderAdapterFor = previous })
	reviewProviderAdapterFor = func(_ reviewerprovider.Contract, agent model.AgentID) (reviewerprovider.Adapter, error) {
		if agent != model.AgentClaudeCode {
			return nil, errors.New("unexpected runtime")
		}
		return providerTestAdapterFunc(func(_ context.Context, invocation reviewerprovider.Invocation) ([]byte, error) {
			prompt := invocation.Prompt()
			if bytes.Contains(prompt, []byte(`"claims"`)) {
				return []byte(`{"refuter_request_hash":"` + reviewProviderRequestHashForTest(t, prompt) +
					`","results":[{"finding_id":"R3-001","outcome":"corroborated","proof_refs":["independent reproduction"]}]}`), nil
			}
			return payload, nil
		}), nil
	}

	var output bytes.Buffer
	args := append(append([]string{}, binding...), "--agent", "claude-code")
	if err := RunReviewCaptureResult(args, &output); err != nil {
		t.Fatalf("compiled final lens capture: %v\n%s", err, output.String())
	}
	var closure reviewLastEventClosureResult
	if err := json.Unmarshal(output.Bytes(), &closure); err != nil {
		t.Fatalf("decode final lens capture: %v\n%s", err, output.String())
	}
	if closure.Operation != "review/capture-result" || closure.State != reviewtransaction.StateCorrectionRequired || closure.StatusContinuation == nil {
		t.Fatalf("final lens closure = %s", output.String())
	}
	arguments, err := reviewTransitionArgumentMap(closure.StatusContinuation.Arguments)
	if err != nil {
		t.Fatalf("status continuation arguments: %v", err)
	}
	if arguments["agent"] != "claude-code" {
		t.Fatalf("status continuation agent = %q, want claude-code", arguments["agent"])
	}
}

func TestTargetedValidatorCaptureRetriesInconsistentRegressionVerdictWithoutEscalating(t *testing.T) {
	reviewEnabledHome(t)
	repo, lineage, request := providerCorrectionReadyWithoutVerificationEvidence(t)
	store := k15OpenStore(t, repo, lineage)
	record := k15LoadRecord(t, store)

	inconsistent, err := json.Marshal(facadeValidationResult{
		TargetedValidationRequestHash: request.RequestHash,
		CorrectionTargetIdentity:      request.CorrectionTargetIdentity,
		OriginalCriteria: facadeValidationCheck{
			Passed:   true,
			Evidence: []string{"original acceptance criteria re-ran and passed"},
		},
		CorrectionRegression: facadeValidationCheck{
			Passed:   false,
			Evidence: []string{"there was no regression in the corrected candidate"},
		},
		FollowUps: []reviewtransaction.FollowUp{},
	})
	if err != nil {
		t.Fatalf("marshal inconsistent verdict: %v", err)
	}
	consistent := providerTargetedValidationPayload(t, request)
	prompts := recordingProviderAdapter(t,
		func() ([]byte, error) { return inconsistent, nil },
		func() ([]byte, error) { return consistent, nil },
	)

	var output bytes.Buffer
	if err := RunReviewCaptureValidation([]string{
		"--cwd", repo,
		"--lineage", lineage,
		"--target", request.CorrectionTargetIdentity,
		"--expected-revision", record.State.CapturePhaseRevision,
		"--request-hash", request.RequestHash,
		"--agent", "claude-code",
		"--execute=true",
	}, &output); err != nil {
		t.Fatalf("capture retried targeted validator: %v\n%s", err, output.String())
	}
	if len(*prompts) != 2 {
		t.Fatalf("provider prompts = %d, want 2", len(*prompts))
	}
	var closure reviewLastEventClosureResult
	decodeStrictReviewJSON(t, output.Bytes(), &closure)
	if closure.State == reviewtransaction.StateEscalated {
		t.Fatalf("inconsistent verdict escalated: %s", output.String())
	}
	after, err := store.Load()
	if err != nil {
		t.Fatalf("load after validation: %v", err)
	}
	if after.State.State == reviewtransaction.StateEscalated {
		t.Fatal("stored authority escalated after an inconsistent verdict")
	}
}

func TestNegotiatedStatusReplaysPendingAcknowledgementWithoutLineageSelector(t *testing.T) {
	repo, started, store, pending := startZeroLensPendingAcknowledgement(t)

	selectorless := runSelectorlessNegotiatedStatus(t, repo)
	k15AssertSelectorlessAcknowledgementOffer(t, selectorless, repo, started.LineageID, pending)

	byLineage := k15StatusByLineage(t, repo, started.LineageID, "lineage STATUS")
	if byLineage.NextTransition == nil || byLineage.NextTransition.Execute == nil ||
		byLineage.NextTransition.Execute.Command != selectorless.NextTransition.Execute.Command {
		t.Fatalf("lineage STATUS next transition = %+v", byLineage.NextTransition)
	}

	execute := selectorless.NextTransition.Execute
	verb, found := reviewTransitionCommandVerb(execute.Operation)
	if !found {
		t.Fatalf("no command verb for %q", execute.Operation)
	}
	args := []string{verb}
	for _, argument := range execute.Arguments {
		args = append(args, argument.Token)
	}
	var acknowledged bytes.Buffer
	if err := RunReview(args, &acknowledged); err != nil {
		t.Fatalf("selectorless-issued acknowledgement: %v\n%s", err, acknowledged.String())
	}
	assertApprovedCompactAuthorityBurned(t, store, started.LineageID)
	assertAcknowledgedEnvelope(t, acknowledged.Bytes(), started.LineageID, pending.TargetIdentity, pending.ExpectedRevision)

	after := runSelectorlessNegotiatedStatus(t, repo)
	if after.NextTransition == nil || after.NextTransition.Kind != reviewNextTransitionStop ||
		after.NextTransition.ReasonCode != "target_already_acknowledged" || after.NextTransition.Execute != nil {
		t.Fatalf("post-acknowledgement next transition = %+v", after.NextTransition)
	}
	if after.Authority != nil || after.TargetIdentity != pending.TargetIdentity {
		t.Fatalf("post-acknowledgement authority %+v target %q", after.Authority, after.TargetIdentity)
	}

	writeReviewStartCandidate(t, repo, "docs/ordinary-guide.md", "a changed candidate after acknowledgement\n", 0o644)
	changed := runSelectorlessNegotiatedStatus(t, repo)
	if changed.NextTransition == nil || changed.NextTransition.Execute == nil || changed.NextTransition.Execute.Operation != "review.start" {
		t.Fatalf("changed candidate next transition = %+v", changed.NextTransition)
	}
}

func TestNegotiatedStatusKeepsFreshStartForApprovedRecordOfDifferentTarget(t *testing.T) {
	repo, _, store, _ := startZeroLensPendingAcknowledgement(t)
	writeReviewStartCandidate(t, repo, "docs/ordinary-guide.md", "a different documentation candidate\n", 0o644)

	status := runSelectorlessNegotiatedStatus(t, repo)
	if status.Applicability == reviewtransaction.TargetApplicabilityCurrent {
		t.Fatalf("applicability = %q for a different target", status.Applicability)
	}
	if status.NextTransition == nil || status.NextTransition.ReasonCode != "fresh_target_ready" ||
		status.NextTransition.Execute == nil || status.NextTransition.Execute.Operation != "review.start" {
		t.Fatalf("next transition = %+v", status.NextTransition)
	}
	record, err := store.Load()
	if err != nil || record.State.State != reviewtransaction.StateApproved {
		t.Fatalf("earlier approved authority changed: %v", err)
	}
}

func TestNegotiatedStatusAfterInBudgetCorrectionWithoutRecordedRuntimeStaysManual(t *testing.T) {
	reviewEnabledHome(t)
	repo, lineage, _ := providerCorrectionReadyWithoutVerificationEvidence(t)
	status := k15StatusByLineage(t, repo, lineage, "status without a recorded runtime")
	if status.NextTransition == nil || status.NextTransition.Kind != reviewNextTransitionStop ||
		status.NextTransition.ReasonCode != "manual_intervention_required" {
		t.Fatalf("next transition = %+v", status.NextTransition)
	}
}

func TestNegotiatedStatusReplaysPendingAcknowledgementDespiteUnreadableSiblingStore(t *testing.T) {
	repo, started, store, pending := startZeroLensPendingAcknowledgement(t)
	sibling := filepath.Join(filepath.Dir(store.Dir), "review-unreadable-sibling", filepath.Base(store.StatePath()))
	if err := os.MkdirAll(sibling, 0o755); err != nil {
		t.Fatalf("create unreadable sibling store: %v", err)
	}
	selectorless := runSelectorlessNegotiatedStatus(t, repo)
	k15AssertSelectorlessAcknowledgementOffer(t, selectorless, repo, started.LineageID, pending)
}
