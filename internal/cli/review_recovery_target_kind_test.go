package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// escalatedCurrentChangesRecoveryFixture reaches StateEscalated over a
// TargetCurrentChanges predecessor purely through the shipped product
// mechanism: an over-budget correction forecast (compact.go's BeginCorrection
// escalates when the proposed lines exceed the correction budget), the same
// mechanism TestReviewFacadePersistsOverBudgetForecastAndActual exercises.
func escalatedCurrentChangesRecoveryFixture(t *testing.T, lineage string) (string, string, reviewtransaction.CompactRecord) {
	t.Helper()
	repo := initReviewCLIRepo(t)
	baseRef := strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", "HEAD"))
	if err := os.WriteFile(filepath.Join(repo, "tracked.txt"), []byte("base\none\ntwo\nthree\nfour\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// The escalated compact predecessor is fixture setup for RECOVER admission.
	// The real events are: a severe final lens capture opens correction, a
	// STATUS-bound plan opens the bounded fix, and a failed targeted validator
	// closes it as escalated.
	startedBytes, err := runLegacyFacadeStartForTestBytes(t, []string{"--cwd", repo, "--lineage", lineage})
	if err != nil {
		t.Fatal(err)
	}
	var started ReviewFacadeStartResult
	decodeStrictReviewJSON(t, startedBytes, &started)
	for order := range started.SelectedLenses {
		findings := []facadeFinding{}
		if order == 0 {
			findings = []facadeFinding{{
				Location: "tracked.txt:5", Severity: "CRITICAL", Claim: "candidate regression",
				ProofRefs:     []string{"differential test fails only on candidate"},
				EvidenceClass: reviewtransaction.EvidenceDeterministic, CausalDisposition: reviewtransaction.CausalIntroduced,
			}}
		}
		captureCLIReviewerResultWithFindings(t, repo, started, order, findings, &bytes.Buffer{})
	}
	captureCorrectionPlanFromCurrentStatus(t, repo, lineage, 1)
	if err := os.WriteFile(filepath.Join(repo, "tracked.txt"), []byte("base\none\ntwo\nthree\nfixed\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	store, err := reviewtransaction.CompactAuthoritativeStore(context.Background(), repo, lineage)
	if err != nil {
		t.Fatal(err)
	}
	open, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	request, err := reviewtransaction.BuildTargetedValidationRequest(context.Background(), repo, open.State, open.State.CapturePhaseRevision)
	if err != nil {
		t.Fatal(err)
	}
	failedPayload, err := json.Marshal(facadeValidationResult{
		TargetedValidationRequestHash: request.RequestHash,
		CorrectionTargetIdentity:      request.CorrectionTargetIdentity,
		OriginalCriteria: facadeValidationCheck{Passed: false, Evidence: []string{
			"the exact corrected candidate still fails the original criterion",
		}},
		CorrectionRegression: facadeValidationCheck{Passed: true, Evidence: []string{
			"the bounded correction introduced no unrelated regression",
		}},
		FollowUps: []reviewtransaction.FollowUp{},
	})
	if err != nil {
		t.Fatal(err)
	}
	stubClaudeProviderResult(t, failedPayload)
	if err := RunReviewCaptureValidation([]string{
		"--cwd", repo, "--lineage", lineage, "--target", request.CorrectionTargetIdentity,
		"--expected-revision", open.State.CapturePhaseRevision, "--request-hash", request.RequestHash,
		"--agent", "claude-code", "--execute=true",
	}, io.Discard); err != nil {
		t.Fatalf("capture rejected targeted validator: %v", err)
	}
	predecessor, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if predecessor.State.State != reviewtransaction.StateEscalated || predecessor.State.InitialSnapshot.Kind != reviewtransaction.TargetCurrentChanges {
		t.Fatalf("predecessor fixture did not reach an escalated current-changes authority: %#v", predecessor.State)
	}
	return repo, baseRef, predecessor
}

func escalatedBaseDiffRecoveryFixture(t *testing.T, repo, lineage, baseRef string) reviewtransaction.CompactRecord {
	t.Helper()
	startedBytes, err := runLegacyFacadeStartForTestBytes(t, []string{
		"--cwd", repo, "--lineage", lineage, "--base-ref", baseRef, "--committed-only",
	})
	if err != nil {
		t.Fatal(err)
	}
	var started ReviewFacadeStartResult
	decodeStrictReviewJSON(t, startedBytes, &started)
	for order := range started.SelectedLenses {
		findings := []facadeFinding{}
		if order == 0 {
			findings = []facadeFinding{{
				Location: "tracked.txt:1", Severity: "CRITICAL", Claim: "candidate regression",
				ProofRefs:     []string{"differential test fails only on candidate"},
				EvidenceClass: reviewtransaction.EvidenceDeterministic, CausalDisposition: reviewtransaction.CausalIntroduced,
			}}
		}
		captureCLIReviewerResultWithFindings(t, repo, started, order, findings, &bytes.Buffer{})
	}
	captureCorrectionPlanFromCurrentStatus(t, repo, lineage, 1)
	if err := os.WriteFile(filepath.Join(repo, "tracked.txt"), []byte("corrected candidate\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	store, err := reviewtransaction.CompactAuthoritativeStore(context.Background(), repo, lineage)
	if err != nil {
		t.Fatal(err)
	}
	open, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	request, err := reviewtransaction.BuildTargetedValidationRequest(context.Background(), repo, open.State, open.State.CapturePhaseRevision)
	if err != nil {
		t.Fatal(err)
	}
	failedPayload, err := json.Marshal(facadeValidationResult{
		TargetedValidationRequestHash: request.RequestHash,
		CorrectionTargetIdentity:      request.CorrectionTargetIdentity,
		OriginalCriteria: facadeValidationCheck{Passed: false, Evidence: []string{
			"the exact corrected candidate still fails the original criterion",
		}},
		CorrectionRegression: facadeValidationCheck{Passed: true, Evidence: []string{
			"the bounded correction introduced no unrelated regression",
		}},
		FollowUps: []reviewtransaction.FollowUp{},
	})
	if err != nil {
		t.Fatal(err)
	}
	stubClaudeProviderResult(t, failedPayload)
	if err := RunReviewCaptureValidation([]string{
		"--cwd", repo, "--lineage", lineage, "--target", request.CorrectionTargetIdentity,
		"--expected-revision", open.State.CapturePhaseRevision, "--request-hash", request.RequestHash,
		"--agent", "claude-code", "--execute=true",
	}, io.Discard); err != nil {
		t.Fatalf("capture rejected targeted validator: %v", err)
	}
	record, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if record.State.State != reviewtransaction.StateEscalated || record.State.InitialSnapshot.Kind != reviewtransaction.TargetBaseDiff {
		t.Fatalf("base-diff predecessor did not reach escalated state: %#v", record.State)
	}
	return record
}

// reviewRecoverBaseDiffSuccessorIdentity mirrors the exact target the CLI
// builds internally for a --base-ref/--committed-only recovery (workspace
// projection, discovered intended-untracked), so tests can pre-compute the
// successor identity needed to construct an exact-bound maintainer
// authorization before calling RunReviewRecover.
func reviewRecoverBaseDiffSuccessorIdentity(t *testing.T, repo, baseRef string) string {
	t.Helper()
	builder := reviewtransaction.SnapshotBuilder{Repo: repo}
	intended, err := builder.DiscoverUnignoredUntracked(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := builder.Build(context.Background(), reviewtransaction.Target{
		Kind: reviewtransaction.TargetBaseDiff, BaseRef: baseRef, Projection: reviewtransaction.ProjectionWorkspace, IntendedUntracked: intended,
	})
	if err != nil {
		t.Fatal(err)
	}
	return snapshot.Identity
}
