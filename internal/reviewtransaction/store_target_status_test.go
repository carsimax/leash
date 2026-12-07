package reviewtransaction

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// targetStatusCurrentChangesRequest asks about current changes with no
// intended untracked paths and no selected lineage.
func targetStatusCurrentChangesRequest() TargetStatusRequest {
	return TargetStatusRequest{Target: Target{Kind: TargetCurrentChanges, IntendedUntracked: []string{}}}
}

// targetStatusSelectedRequest is the current-changes request with a lineage.
func targetStatusSelectedRequest(lineage string) TargetStatusRequest {
	request := targetStatusCurrentChangesRequest()
	request.LineageID = lineage
	return request
}

// persistEscalatedRecoveryFixture writes an escalated state raw and reloads it.
func persistEscalatedRecoveryFixture(t *testing.T, repo string, state CompactState) (CompactStore, CompactRecord) {
	t.Helper()
	if state.State != StateEscalated || state.LineageID == "" {
		t.Fatalf("escalated fixture needs an escalated state with a lineage, got %q/%q", state.State, state.LineageID)
	}
	store := writeTerminalTargetStatusAuthority(t, repo, state)
	record, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	return store, record
}

// recoveredEvidenceSuccessor is a fresh state one generation after predecessor.
func recoveredEvidenceSuccessor(t *testing.T, repo string, predecessor CompactState, lineage string) CompactState {
	t.Helper()
	successor := newCompactTestState(t, repo, lineage)
	successor.Generation = predecessor.Generation + 1
	return successor
}

// writeTerminalTargetStatusAuthority writes the state's record bytes straight
// to its state file, without a lock or START binding.
func writeTerminalTargetStatusAuthority(t *testing.T, repo string, state CompactState) CompactStore {
	t.Helper()
	store, err := CompactAuthoritativeStore(context.Background(), repo, state.LineageID)
	if err != nil {
		t.Fatal(err)
	}
	_, payload, err := makeCompactRecord(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(store.StatePath()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.StatePath(), payload, 0o644); err != nil {
		t.Fatal(err)
	}
	return store
}

// writeApprovedTargetStatusHistory approves count lineages over the current
// worktree, each with empty lens results.
func writeApprovedTargetStatusHistory(t *testing.T, repo string, count int) {
	t.Helper()
	for index := 0; index < count; index++ {
		lineage := fmt.Sprintf("status-history-%03d", index)
		state, store := startReviewingCompactAuthority(t, repo, newCompactTestState(t, repo, lineage))
		results := make([]LensResult, 0, len(state.SelectedLenses))
		for _, lens := range state.SelectedLenses {
			results = append(results, LensResult{Lens: lens, Findings: []Finding{}, Evidence: []string{"reviewed"}})
		}
		state, started := captureAndCompleteCompactReview(t, store, state, CompactReviewInput{
			LensResults: results, Classifications: []FindingEvidence{}, RefuterOutcomes: []EvidenceResult{},
		})
		if err := state.CloseCleanReviewOnLastEvent(); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Replace(started.Revision, "review/complete-review", state); err != nil {
			t.Fatal(err)
		}
	}
}

// targetStatusOperationalFailureFixture starts one reviewing lineage over a
// fresh repository and returns the repository.
func targetStatusOperationalFailureFixture(t *testing.T, lineage string) string {
	t.Helper()
	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "tracked.txt", "candidate\n")
	startReviewingCompactAuthority(t, repo, newCompactTestState(t, repo, lineage))
	return repo
}

// gitInvocationContains reports whether sequence occurs contiguously in args.
func gitInvocationContains(args []string, sequence ...string) bool {
	if len(sequence) == 0 {
		return false
	}
	for start := 0; start+len(sequence) <= len(args); start++ {
		if reflect.DeepEqual(args[start:start+len(sequence)], sequence) {
			return true
		}
	}
	return false
}

// persistCanonicalRejectedValidatorAuthority admits a targeted validator that
// rejects the correction on its original criterion, which escalates the lineage.
func persistCanonicalRejectedValidatorAuthority(t *testing.T, lineage string) (string, CompactState) {
	t.Helper()
	ctx := context.Background()
	repo, state, revision, store := targetedValidationRequestFixture(t, lineage, true)
	request, err := BuildTargetedValidationRequest(ctx, repo, state, revision)
	if err != nil {
		t.Fatal(err)
	}
	fix, err := SnapshotBuilder{Repo: repo}.Build(ctx, Target{
		Kind:              TargetFixDiff,
		Projection:        state.InitialSnapshot.Projection,
		BaseRef:           state.CurrentSnapshot.CandidateTree,
		IntendedUntracked: state.InitialSnapshot.IntendedUntracked,
		LedgerIDs:         state.FixFindingIDs,
	})
	if err != nil {
		t.Fatal(err)
	}
	evidence := CompactTargetedValidatorEvidence{
		TargetedValidationRequestHash: request.RequestHash,
		CorrectionTargetIdentity:      request.CorrectionTargetIdentity,
		OriginalCriteria: CompactTargetedValidatorCheckEvidence{
			Passed: false, Evidence: []string{"the corrected candidate still fails the original criterion"},
		},
		CorrectionRegression: CompactTargetedValidatorCheckEvidence{
			Passed: true, Evidence: []string{"the correction introduced no unrelated regression"},
		},
		FollowUps: []FollowUp{},
	}
	fixHash := FixDeltaHashForSnapshot(fix)
	validation := ScopedValidationResult{
		LedgerIDs:         state.FixFindingIDs,
		FixCausedFindings: []Finding{},
		FollowUps:         evidence.FollowUps,
		OriginalCriteria: ValidationCheck{
			EvidenceHash: compactTargetedValidatorEvidenceHashForDomain("original-criteria", evidence.OriginalCriteria),
			FixDeltaHash: fixHash,
		},
		CorrectionRegression: ValidationCheck{
			EvidenceHash: compactTargetedValidatorEvidenceHashForDomain("correction-regression", evidence.CorrectionRegression),
			FixDeltaHash: fixHash,
			Passed:       true,
		},
		TargetedValidationRequestHash: request.RequestHash,
		CorrectionTargetIdentity:      request.CorrectionTargetIdentity,
	}
	payload, err := json.Marshal(compactAdmittedTargetedValidatorValue{Outcome: "failed", Evidence: &evidence})
	if err != nil {
		t.Fatal(err)
	}
	err = store.CaptureAdmittedTargetedValidatorResult(ctx, CompactAdmittedTargetedValidatorResultRequest{
		ExpectedRequest: request,
		Payload:         payload,
		Evidence:        &evidence,
		Validation:      &validation,
		Complete: func(next *CompactState) error {
			return next.CompleteCorrectionVerification(fix, 1, validation)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	record, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	return repo, record.State
}

// requireNotCorrupted fails when an operational failure was reported as a
// corrupted authority.
func requireNotCorrupted(t *testing.T, result TargetStatusResult) {
	t.Helper()
	if result.Applicability == TargetApplicabilityCorrupted {
		t.Fatal("operational failure was classified as corrupted authority")
	}
}

// targetStatusRoot returns the review authority root of repo.
func targetStatusRoot(t *testing.T, repo string) string {
	t.Helper()
	root, _, err := reviewAuthorityRoot(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// deliverReviewedHistory approves count lineages over a reviewed candidate,
// commits it, and leaves a related follow-up edit in the worktree.
func deliverReviewedHistory(t *testing.T, repo string, count int) {
	t.Helper()
	writeSnapshotFile(t, repo, "tracked.txt", "reviewed candidate\n")
	writeApprovedTargetStatusHistory(t, repo, count)
	gitSnapshot(t, repo, "add", "-A")
	gitSnapshot(t, repo, "commit", "-m", "deliver reviewed candidate")
	writeSnapshotFile(t, repo, "tracked.txt", "related follow-up\n")
}

func TestTargetStatusDecisionFailsClosedOnCrossKindRecovery(t *testing.T) {
	base := TargetStatusResult{
		Applicability:     TargetApplicabilityCurrent,
		Action:            TargetStatusActionRecover,
		ActionDisposition: RecoveryScopeChanged,
		TargetIdentity:    "sha256:target",
		Projection: TargetProjectionStatus{
			Kind: TargetBaseDiff, Projection: ProjectionWorkspace, BaseTree: "next-base",
		},
		authorityTargetKind: TargetCurrentChanges,
		authorityProjection: ProjectionWorkspace,
	}
	decision := projectTargetStatusDecision(base)
	if decision.Decision.RecoverySelector != nil {
		t.Fatalf("cross-kind recovery produced a selector: %+v", *decision.Decision.RecoverySelector)
	}
	if decision.Decision.CandidateRelation != TargetApplicabilityCurrent ||
		decision.Decision.SemanticTransition != TargetStatusActionRecover ||
		decision.Decision.TargetIdentity != "sha256:target" {
		t.Fatalf("decision = %+v", decision.Decision)
	}
}

func TestTargetStatusClassifiesEveryApplicability(t *testing.T) {
	requireSnapshotGit(t)
	ctx := context.Background()
	request := targetStatusCurrentChangesRequest()

	t.Run("current target fresh start", func(t *testing.T) {
		repo := initSnapshotRepo(t)
		writeSnapshotFile(t, repo, "tracked.txt", "candidate\n")
		state, store := startReviewingCompactAuthority(t, repo, newCompactTestState(t, repo, "review-current"))
		record, err := store.Load()
		if err != nil {
			t.Fatal(err)
		}
		result, err := AssessTargetStatus(ctx, repo, request)
		if err != nil {
			t.Fatal(err)
		}
		if result.Applicability != TargetApplicabilityCurrent || result.State != StateReviewing ||
			result.LineageID != state.LineageID || result.Generation != state.Generation ||
			result.Revision != record.Revision || result.OriginalChangedLines != state.OriginalChangedLines ||
			result.Tier != state.RiskLevel || result.CorrectionBudget != state.CorrectionBudget ||
			result.TargetIdentity != state.InitialSnapshot.Identity ||
			result.Projection.CurrentCandidateTree != state.CurrentSnapshot.CandidateTree {
			t.Fatalf("result = %+v", result)
		}
	})

	t.Run("unrelated", func(t *testing.T) {
		repo := initSnapshotRepo(t)
		writeSnapshotFile(t, repo, "tracked.txt", "first candidate\n")
		startReviewingCompactAuthority(t, repo, newCompactTestState(t, repo, "review-old"))
		writeSnapshotFile(t, repo, "tracked.txt", "different candidate\n")
		result, err := AssessTargetStatus(ctx, repo, request)
		if err != nil {
			t.Fatal(err)
		}
		if result.Applicability != TargetApplicabilityUnrelated || result.Action != TargetStatusActionStart || result.LineageID != "" {
			t.Fatalf("result = %+v", result)
		}
	})

	t.Run("ambiguous", func(t *testing.T) {
		repo := initSnapshotRepo(t)
		writeSnapshotFile(t, repo, "tracked.txt", "candidate\n")
		_, unrelated := startReviewingCompactAuthority(t, repo, newCompactTestState(t, repo, "review-b"))
		startReviewingCompactAuthority(t, repo, newCompactTestState(t, repo, "review-a"))
		result, err := AssessTargetStatus(ctx, repo, request)
		if err != nil {
			t.Fatal(err)
		}
		if result.Applicability != TargetApplicabilityAmbiguous || result.Action != TargetStatusActionSelectLineage ||
			!equalStrings(result.CandidateLineageIDs, []string{"review-a", "review-b"}) {
			t.Fatalf("unselected result = %+v", result)
		}
		requireSelected := func(label string) {
			t.Helper()
			selected, err := AssessTargetStatus(ctx, repo, targetStatusSelectedRequest("review-a"))
			if err != nil {
				t.Fatalf("%s: %v", label, err)
			}
			if selected.Applicability != TargetApplicabilityCurrent || selected.LineageID != "review-a" {
				t.Fatalf("%s: result = %+v", label, selected)
			}
		}
		requireSelected("selected")
		if err := os.WriteFile(unrelated.StatePath(), []byte("{\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		requireSelected("selected beside a corrupt sibling")
		corrupt, err := AssessTargetStatus(ctx, repo, targetStatusSelectedRequest("review-b"))
		if err != nil {
			t.Fatal(err)
		}
		if corrupt.Applicability != TargetApplicabilityCorrupted {
			t.Fatalf("corrupt selection = %+v", corrupt)
		}
	})

	t.Run("corrupted", func(t *testing.T) {
		repo := initSnapshotRepo(t)
		writeSnapshotFile(t, repo, "tracked.txt", "candidate\n")
		_, store := startReviewingCompactAuthority(t, repo, newCompactTestState(t, repo, "review-corrupt"))
		if err := os.WriteFile(store.StatePath(), []byte("{\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		unselected, err := AssessTargetStatus(ctx, repo, request)
		if err != nil {
			t.Fatal(err)
		}
		if unselected.Applicability == TargetApplicabilityCorrupted {
			t.Fatal("an unselected corrupt entry made the live target corrupted")
		}
		result, err := AssessTargetStatus(ctx, repo, targetStatusSelectedRequest("review-corrupt"))
		if err != nil {
			t.Fatal(err)
		}
		if result.Applicability != TargetApplicabilityCorrupted || result.Action != TargetStatusActionRepairAuthority ||
			result.Replayability != ReplayabilityManualActionRequired {
			t.Fatalf("result = %+v", result)
		}
		encoded, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(encoded), repo) || strings.Contains(string(encoded), compactStateFileName) {
			t.Fatalf("corrupted status leaks an authority path: %s", encoded)
		}
	})
}

func TestTargetStatusEscalatedChangedScopeRecovers(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	state := accountingOnlyEscalatedState(t, repo, "escalated-changed-scope-status")
	_, record := persistEscalatedRecoveryFixture(t, repo, state)
	writeSnapshotFile(t, repo, "tracked.txt", "changed recovery target\n")
	writeSnapshotFile(t, repo, "added.txt", "added recovery scope\n")
	result, err := AssessTargetStatus(ctx, repo, TargetStatusRequest{
		Target:    Target{Kind: TargetCurrentChanges, IntendedUntracked: []string{"added.txt"}},
		LineageID: state.LineageID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Applicability != TargetApplicabilityCurrent || result.State != StateEscalated ||
		result.Action != TargetStatusActionRecover || result.ActionDisposition != RecoveryEscalated ||
		result.LineageID != state.LineageID || result.Revision != record.Revision {
		t.Fatalf("result = %+v", result)
	}
}

func TestTargetStatusAccountingOnlyEscalationOffersRecovery(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	state := accountingOnlyEscalatedState(t, repo, "accounting-only-status-dead-end")
	persistEscalatedRecoveryFixture(t, repo, state)
	result, err := AssessTargetStatus(ctx, repo, targetStatusSelectedRequest(state.LineageID))
	if err != nil {
		t.Fatal(err)
	}
	if result.Action != TargetStatusActionRecover || result.ActionDisposition != RecoveryEscalated {
		t.Fatalf("result = %+v", result)
	}
	if result.Decision.RecoverySelector != nil || !result.Decision.SelectorFreeAccountingOnlyRecovery {
		t.Fatalf("decision = %+v, want selector-free accounting-only recovery", result.Decision)
	}
}

func TestTargetStatusFailedCriteriaEscalationStopsOnUnchangedTarget(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "tracked.txt", "base\none\ntwo\nthree\nfour\n")
	state, store := startReviewingCompactAuthority(t, repo, newCompactTestState(t, repo, "failed-criteria-status-dead-end"))
	if state.CorrectionBudget < 2 || len(state.SelectedLenses) != 1 {
		t.Fatalf("fixture budget %d lenses %v, want budget >= 2 and one lens", state.CorrectionBudget, state.SelectedLenses)
	}
	finding := Finding{
		ID: "R3-001", Lens: "reliability", Location: "tracked.txt:5", Severity: "CRITICAL",
		Claim: "candidate retains the wrong value", ProofRefs: []string{"candidate-only differential failure"},
		EvidenceClass: EvidenceDeterministic, CausalDisposition: CausalIntroduced,
	}
	state, _ = captureAndCompleteCompactReview(t, store, state, CompactReviewInput{
		LensResults: []LensResult{{Lens: state.SelectedLenses[0], Findings: []Finding{finding}, Evidence: []string{"reviewed exact candidate tree"}}},
		Classifications: []FindingEvidence{{
			FindingID: "R3-001", Class: EvidenceDeterministic, Causality: CausalIntroduced, Proof: "changed hunk",
		}},
		RefuterOutcomes: []EvidenceResult{},
	})
	if err := state.BeginCorrection(1); err != nil {
		t.Fatal(err)
	}
	writeSnapshotFile(t, repo, "tracked.txt", "base\none\ntwo\nthree\nfixed\n")
	fix, err := SnapshotBuilder{Repo: repo}.Build(ctx, Target{
		Kind:              TargetFixDiff,
		Projection:        state.InitialSnapshot.Projection,
		BaseRef:           state.CurrentSnapshot.CandidateTree,
		IntendedUntracked: state.InitialSnapshot.IntendedUntracked,
		LedgerIDs:         state.FixFindingIDs,
	})
	if err != nil {
		t.Fatal(err)
	}
	fixHash := FixDeltaHashForSnapshot(fix)
	validation := bindTargetedValidationForTest(ScopedValidationResult{
		LedgerIDs: state.FixFindingIDs, FixCausedFindings: []Finding{}, FollowUps: []FollowUp{},
		OriginalCriteria:     ValidationCheck{EvidenceHash: hash("2"), FixDeltaHash: fixHash, Passed: true},
		CorrectionRegression: ValidationCheck{EvidenceHash: hash("3"), FixDeltaHash: fixHash, Passed: false},
	}, fix)
	if err := state.CompleteCorrection(fix, 1, validation); err != nil {
		t.Fatal(err)
	}
	if state.State != StateEscalated || compactAccountingOnlyEscalation(state) {
		t.Fatalf("state %q accounting-only=%v, want a failed-criteria escalation", state.State, compactAccountingOnlyEscalation(state))
	}
	_, record := persistEscalatedRecoveryFixture(t, repo, state)

	result, err := AssessTargetStatus(ctx, repo, targetStatusSelectedRequest(state.LineageID))
	if err != nil {
		t.Fatal(err)
	}
	if result.Action != TargetStatusActionStop || result.ActionDisposition != "" || result.Revision != record.Revision {
		t.Fatalf("selected result = %+v", result)
	}

	writeSnapshotFile(t, repo, "tracked.txt", "base\none\ntwo\nthree\nfour\n")
	result, err = AssessTargetStatus(ctx, repo, targetStatusCurrentChangesRequest())
	if err != nil {
		t.Fatal(err)
	}
	if result.Applicability != TargetApplicabilityCurrent || result.LineageID != state.LineageID ||
		result.Action != TargetStatusActionStop || result.Decision.SemanticTransition != TargetStatusActionStop ||
		result.TargetIdentity != state.InitialSnapshot.Identity {
		t.Fatalf("unselected result = %+v", result)
	}
}

func TestTargetStatusAccountingOnlyRecoveryNeedsMaintainerAuthorization(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	state := accountingOnlyEscalatedState(t, repo, "accounting-only-auth-required")
	_, record := persistEscalatedRecoveryFixture(t, repo, state)
	successor := recoveredEvidenceSuccessor(t, repo, state, "accounting-only-auth-required-successor")
	_, err := RecoverCompactAuthority(ctx, repo, CompactRecoveryRequest{
		PredecessorLineageID:        state.LineageID,
		ExpectedPredecessorRevision: record.Revision,
		Successor:                   successor,
		Disposition:                 RecoveryEscalated,
		Reason:                      "recover accounting-only escalation",
		Actor:                       "maintainer@example.com",
		MaintainerAuthorization:     "wrong-authorization",
	})
	if !errors.Is(err, ErrCompactRecoveryAuthorizationInexact) {
		t.Fatalf("error = %v, want ErrCompactRecoveryAuthorizationInexact", err)
	}
}

func TestTargetStatusUsesExactCurrentCandidateAndLiveProjection(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "tracked.txt", "candidate\n")
	writeSnapshotFile(t, repo, "new.txt", "initial\n")
	builder := SnapshotBuilder{Repo: repo}
	current := Target{Kind: TargetCurrentChanges, IntendedUntracked: []string{"new.txt"}}
	initial, err := builder.Build(ctx, current)
	if err != nil {
		t.Fatal(err)
	}
	writeSnapshotFile(t, repo, "new.txt", "corrected\n")
	live, err := builder.Build(ctx, current)
	if err != nil {
		t.Fatal(err)
	}
	fix, err := builder.Build(ctx, Target{
		Kind: TargetFixDiff, BaseRef: initial.CandidateTree, IntendedUntracked: []string{"new.txt"}, LedgerIDs: []string{"R1-001"},
	})
	if err != nil {
		t.Fatal(err)
	}
	state := CompactState{InitialSnapshot: initial, CurrentSnapshot: fix, GenesisPaths: initial.Paths}
	if !compactLiveTargetMatchesSnapshot(ctx, repo, state, live, true) {
		t.Fatal("live target does not match the corrected candidate")
	}
	withInitialProof := state
	withInitialProof.CurrentSnapshot.IntendedUntrackedProof = initial.IntendedUntrackedProof
	if !compactLiveTargetMatchesSnapshot(ctx, repo, withInitialProof, live, true) {
		t.Fatal("live target match depends on the stored intended-untracked proof")
	}
	projection := targetProjectionFromCompact(state, targetProjectionFromSnapshot(live))
	if projection.Kind != live.Kind || projection.PathsDigest != live.PathsDigest ||
		projection.IntendedUntrackedProof != live.IntendedUntrackedProof ||
		projection.CurrentSnapshotIdentity != live.Identity || projection.InitialSnapshotIdentity != initial.Identity {
		t.Fatalf("projection = %+v", projection)
	}
}

func TestTargetStatusReconstructsAfterRestartReadOnly(t *testing.T) {
	requireSnapshotGit(t)
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "tracked.txt", "candidate\n")
	state, _ := startReviewingCompactAuthority(t, repo, newCompactTestState(t, repo, "review-restart"))
	root := targetStatusRoot(t, repo)
	before := authorityBytes(t, root)
	first, err := AssessTargetStatus(ctx, repo, targetStatusCurrentChangesRequest())
	if err != nil {
		t.Fatal(err)
	}
	second, err := AssessTargetStatus(ctx, repo, targetStatusCurrentChangesRequest())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("repeated assessment differs:\n%+v\n%+v", first, second)
	}
	if first.Projection.InitialSnapshotIdentity != state.InitialSnapshot.Identity ||
		first.Projection.CurrentSnapshotIdentity != state.CurrentSnapshot.Identity {
		t.Fatalf("projection = %+v", first.Projection)
	}
	if after := authorityBytes(t, root); !reflect.DeepEqual(after, before) {
		t.Fatal("assessment changed authority bytes")
	}
}

func TestTargetStatusPluralStaleLineagesAreUnrelated(t *testing.T) {
	requireSnapshotGit(t)
	repo := initSnapshotRepo(t)
	deliverReviewedHistory(t, repo, 2)
	result, err := AssessTargetStatus(context.Background(), repo, targetStatusCurrentChangesRequest())
	if err != nil {
		t.Fatal(err)
	}
	if result.Applicability != TargetApplicabilityUnrelated || result.Action != TargetStatusActionStart ||
		result.Replayability != ReplayabilityNotReplayable || result.LineageID != "" ||
		!equalStrings(result.CandidateLineageIDs, []string{"status-history-000", "status-history-001"}) {
		t.Fatalf("result = %+v", result)
	}
}

func TestTargetStatusSingleStaleLineageListsNoCandidates(t *testing.T) {
	requireSnapshotGit(t)
	repo := initSnapshotRepo(t)
	deliverReviewedHistory(t, repo, 1)
	result, err := AssessTargetStatus(context.Background(), repo, targetStatusCurrentChangesRequest())
	if err != nil {
		t.Fatal(err)
	}
	if result.Applicability != TargetApplicabilityUnrelated || result.Action != TargetStatusActionStart ||
		result.Replayability != ReplayabilityNotReplayable || result.LineageID != "" ||
		len(result.CandidateLineageIDs) != 0 {
		t.Fatalf("result = %+v", result)
	}
}

func TestTargetStatusExactAmbiguitySurvivesStaleLineages(t *testing.T) {
	requireSnapshotGit(t)
	repo := initSnapshotRepo(t)
	deliverReviewedHistory(t, repo, 2)
	writeSnapshotFile(t, repo, "tracked.txt", "different candidate\n")
	startReviewingCompactAuthority(t, repo, newCompactTestState(t, repo, "review-exact-b"))
	startReviewingCompactAuthority(t, repo, newCompactTestState(t, repo, "review-exact-a"))
	result, err := AssessTargetStatus(context.Background(), repo, targetStatusCurrentChangesRequest())
	if err != nil {
		t.Fatal(err)
	}
	if result.Applicability != TargetApplicabilityAmbiguous || result.Action != TargetStatusActionSelectLineage ||
		!equalStrings(result.CandidateLineageIDs, []string{"review-exact-a", "review-exact-b"}) {
		t.Fatalf("result = %+v", result)
	}
}

func TestTargetStatusReopenedLensesAdvertiseQuarantinedRecapture(t *testing.T) {
	repo, store, state := highRiskCaptureAuthority(t, "status-reopen-recapture")
	for order := 0; order < 4; order++ {
		captureCompactLens(t, store, state, order)
	}
	record := requireCompactRoleCount(t, store, 4)
	if err := store.CaptureAdmittedRefuterResult(t.Context(), CompactAdmittedRefuterResultRequest{
		ExpectedRevision: record.State.CapturePhaseRevision,
		TargetIdentity:   record.State.InitialSnapshot.Identity,
		RequestHash:      hash("d"),
		Payload:          []byte(`{"results":[]}`),
	}); err != nil {
		t.Fatal(err)
	}
	beforeReopen := requireCompactRoleCount(t, store, 5)
	record = reopenOneCapturedLens(t, repo, store, beforeReopen, LensRisk)
	for order, lens := range record.State.SelectedLenses {
		entry, captured, err := record.State.ActiveAdmittedLensResult(order)
		if err != nil {
			t.Fatalf("lens %s: %v", lens, err)
		}
		if captured != (lens != LensRisk) {
			t.Fatalf("lens %s captured=%v after reopening %s", lens, captured, LensRisk)
		}
		if captured && entry.CapturePhaseRevision != beforeReopen.State.CapturePhaseRevision {
			t.Fatalf("lens %s capture phase %q, want %q", lens, entry.CapturePhaseRevision, beforeReopen.State.CapturePhaseRevision)
		}
	}
	result, err := AssessTargetStatus(t.Context(), repo, targetStatusSelectedRequest(record.State.LineageID))
	if err != nil {
		t.Fatal(err)
	}
	if result.Applicability != TargetApplicabilityCurrent || result.State != StateReviewing {
		t.Fatalf("result = %+v", result)
	}
}

func TestTargetStatusResultCarriesNoAuthorityPath(t *testing.T) {
	resultType := reflect.TypeOf(TargetStatusResult{})
	for index := 0; index < resultType.NumField(); index++ {
		name := strings.ToLower(resultType.Field(index).Name)
		if strings.Contains(name, "path") || strings.Contains(name, "dir") {
			t.Errorf("TargetStatusResult field %s names a filesystem location", resultType.Field(index).Name)
		}
	}
}

func TestTargetStatusLockFailuresAreOperational(t *testing.T) {
	for _, err := range []error{
		&AuthorityLockTimeoutError{Timeout: 2 * time.Second},
		&AuthorityLockCancelledError{Cause: context.Canceled},
	} {
		if !IsCompactAuthorityOperationalFailure(err) {
			t.Errorf("%T is not an operational failure", err)
		}
	}
}

func TestTargetStatusChangedCanonicalRejectedValidatorIsUnrelated(t *testing.T) {
	ctx := context.Background()
	repo, state := persistCanonicalRejectedValidatorAuthority(t, "status-canonical-rejection")
	result, err := AssessTargetStatus(ctx, repo, targetStatusCurrentChangesRequest())
	if err != nil {
		t.Fatal(err)
	}
	if result.Applicability != TargetApplicabilityCurrent || result.Action != TargetStatusActionStop {
		t.Fatalf("unchanged result = %+v", result)
	}
	writeSnapshotFile(t, repo, "tracked.txt", "normal candidate after rejection\n")
	result, err = AssessTargetStatus(ctx, repo, targetStatusCurrentChangesRequest())
	if err != nil {
		t.Fatal(err)
	}
	if result.Applicability != TargetApplicabilityUnrelated || result.Action != TargetStatusActionStart ||
		result.ActionDisposition != "" || result.LineageID != "" {
		t.Fatalf("changed result = %+v", result)
	}
	if state.State != StateEscalated {
		t.Fatalf("rejected validator left state %q, want escalated", state.State)
	}
}

func TestTargetStatusRecoveryNamesAcceptedDisposition(t *testing.T) {
	requireSnapshotGit(t)
	ctx := context.Background()

	requireRecover := func(t *testing.T, result TargetStatusResult, state State, disposition RecoveryDisposition) {
		t.Helper()
		if result.State != state || result.Action != TargetStatusActionRecover || result.ActionDisposition != disposition {
			t.Fatalf("result = %+v, want %s recover as %s", result, state, disposition)
		}
	}

	t.Run("correction-required genesis expansion recovers as scope_changed", func(t *testing.T) {
		repo, predecessor, _, _ := correctionScopeRecoveryFixture(t, "disposition-expansion")
		writeSnapshotFile(t, repo, "process_helper.go", "package processhelper\n")
		result, err := AssessTargetStatus(ctx, repo, TargetStatusRequest{
			Target:    Target{Kind: TargetCurrentChanges, IntendedUntracked: []string{"process_helper.go"}},
			LineageID: predecessor.LineageID,
		})
		if err != nil {
			t.Fatal(err)
		}
		requireRecover(t, result, StateCorrectionRequired, RecoveryScopeChanged)
	})

	t.Run("correction-required pure contraction recovers as scope_changed", func(t *testing.T) {
		repo, predecessor, _, _ := correctionContractionRecoveryFixture(t, "disposition-contraction")
		writeSnapshotFile(t, repo, "deleted.txt", "delete me\n")
		result, err := AssessTargetStatus(ctx, repo, targetStatusSelectedRequest(predecessor.LineageID))
		if err != nil {
			t.Fatal(err)
		}
		requireRecover(t, result, StateCorrectionRequired, RecoveryScopeChanged)
	})

	t.Run("changed historical failed validator starts unrelated review", func(t *testing.T) {
		repo, _, _ := persistHistoricalFailedValidatorAuthority(t, "disposition-historical")
		writeSnapshotFile(t, repo, "tracked.txt", "changed normal candidate\n")
		result, err := AssessTargetStatus(ctx, repo, targetStatusCurrentChangesRequest())
		if err != nil {
			t.Fatal(err)
		}
		if result.Applicability != TargetApplicabilityUnrelated || result.Action != TargetStatusActionStart ||
			result.ActionDisposition != "" || result.LineageID != "" {
			t.Fatalf("result = %+v", result)
		}
	})

	t.Run("invalidated authority recovers as invalidated", func(t *testing.T) {
		repo := initSnapshotRepo(t)
		writeSnapshotFile(t, repo, "tracked.txt", "candidate\n")
		_, store := startReviewingCompactAuthority(t, repo, newCompactTestState(t, repo, "disposition-invalidated"))
		record, err := store.Load()
		if err != nil {
			t.Fatal(err)
		}
		invalidated := record.State
		if err := invalidated.Invalidate("scope drift"); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Replace(record.Revision, "review/invalidate", invalidated); err != nil {
			t.Fatal(err)
		}
		result, err := AssessTargetStatus(ctx, repo, targetStatusSelectedRequest("disposition-invalidated"))
		if err != nil {
			t.Fatal(err)
		}
		requireRecover(t, result, StateInvalidated, RecoveryInvalidated)
	})
}

func TestTargetStatusCorrectionDispositionMirrorsRecoveryRules(t *testing.T) {
	requireSnapshotGit(t)
	ctx := context.Background()
	rows := []struct {
		name     string
		fixture  func(*testing.T, string) (string, CompactState, CompactStore, CompactRecord)
		path     string
		content  string
		intended []string
		want     RecoveryDisposition
	}{
		{
			name: "expansion", fixture: correctionScopeRecoveryFixture,
			path: "process_helper.go", content: "package processhelper\n",
			intended: []string{"process_helper.go"}, want: RecoveryScopeChanged,
		},
		{
			name: "contraction", fixture: correctionContractionRecoveryFixture,
			path: "deleted.txt", content: "delete me\n",
			intended: []string{}, want: RecoveryScopeChanged,
		},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			repo, predecessor, _, _ := row.fixture(t, "mirror-"+row.name)
			writeSnapshotFile(t, repo, row.path, row.content)
			live, err := SnapshotBuilder{Repo: repo}.Build(ctx, Target{Kind: TargetCurrentChanges, IntendedUntracked: row.intended})
			if err != nil {
				t.Fatal(err)
			}
			requested := predecessor
			requested.InitialSnapshot = live
			claim, err := classifyCompactCorrectionTarget(ctx, repo, predecessor, requested, false)
			if err != nil {
				t.Fatal(err)
			}
			if claim != compactCorrectionTargetRecover {
				t.Fatalf("claim = %v, want recover", claim)
			}
			if got := compactCorrectionRecoveryDisposition(predecessor, live); got != row.want {
				t.Fatalf("disposition = %q, want %q", got, row.want)
			}
		})
	}
}

func TestTargetStatusCommittedCorrectedIntendedHistoryIsUnrelated(t *testing.T) {
	requireSnapshotGit(t)
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	state := correctedCompactTestStateWithIntended(t, repo, "status-committed-correction", []string{"new.txt"})
	store := writeTerminalTargetStatusAuthority(t, repo, state)
	gitSnapshot(t, repo, "add", "-A")
	gitSnapshot(t, repo, "commit", "-m", "deliver corrected candidate")
	if tree := strings.TrimSpace(gitSnapshot(t, repo, "rev-parse", "HEAD^{tree}")); tree != state.CurrentSnapshot.CandidateTree {
		t.Fatalf("committed tree %s, want corrected candidate %s", tree, state.CurrentSnapshot.CandidateTree)
	}
	root := targetStatusRoot(t, repo)
	beforeAuthority := authorityBytes(t, root)
	beforeState, err := os.ReadFile(store.StatePath())
	if err != nil {
		t.Fatal(err)
	}
	result, err := AssessTargetStatus(ctx, repo, targetStatusCurrentChangesRequest())
	if err != nil {
		t.Fatal(err)
	}
	if result.Applicability != TargetApplicabilityUnrelated || result.Action != TargetStatusActionStart || result.LineageID != "" {
		t.Fatalf("result = %+v", result)
	}
	afterState, err := os.ReadFile(store.StatePath())
	if err != nil {
		t.Fatal(err)
	}
	if string(afterState) != string(beforeState) || !reflect.DeepEqual(authorityBytes(t, root), beforeAuthority) {
		t.Fatal("assessment changed authority bytes")
	}
}

func TestTargetStatusMissingHistoricalIntendedPathIsNonApplicable(t *testing.T) {
	requireSnapshotGit(t)
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "historical.txt", "reviewed historical content\n")
	state := receiptFreeLastEventClosedCompactState(t, repo, "status-missing-intended", []string{"historical.txt"})
	writeTerminalTargetStatusAuthority(t, repo, state)
	gitSnapshot(t, repo, "add", "-A")
	gitSnapshot(t, repo, "commit", "-m", "deliver reviewed candidate")
	if tree := strings.TrimSpace(gitSnapshot(t, repo, "rev-parse", "HEAD^{tree}")); tree != state.CurrentSnapshot.CandidateTree {
		t.Fatalf("committed tree %s, want reviewed candidate %s", tree, state.CurrentSnapshot.CandidateTree)
	}
	gitSnapshot(t, repo, "rm", "historical.txt")
	gitSnapshot(t, repo, "commit", "-m", "remove delivered historical path")
	root := targetStatusRoot(t, repo)
	before := authorityBytes(t, root)

	rows := []struct {
		name     string
		intended []string
		setup    func(*testing.T)
	}{
		{name: "clean follow-up", intended: []string{}},
		{name: "disjoint follow-up", intended: []string{"next.txt"}, setup: func(t *testing.T) {
			writeSnapshotFile(t, repo, "next.txt", "next slice\n")
		}},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			if row.setup != nil {
				row.setup(t)
			}
			result, err := AssessTargetStatus(ctx, repo, TargetStatusRequest{
				Target: Target{Kind: TargetCurrentChanges, IntendedUntracked: row.intended},
			})
			if err != nil {
				t.Fatal(err)
			}
			if result.Applicability != TargetApplicabilityUnrelated || result.Action != TargetStatusActionStart || result.LineageID != "" {
				t.Fatalf("result = %+v", result)
			}
		})
	}
	if after := authorityBytes(t, root); !reflect.DeepEqual(after, before) {
		t.Fatal("assessment changed authority bytes")
	}
}

func TestTargetStatusGitSubprocessCountIsHistoryIndependent(t *testing.T) {
	requireSnapshotGit(t)
	original := gitCommandContext
	t.Cleanup(func() { gitCommandContext = original })
	var counts []int
	for _, size := range []int{1, 10, 100} {
		repo := initSnapshotRepo(t)
		deliverReviewedHistory(t, repo, size)
		count := 0
		gitCommandContext = func(ctx context.Context, name string, args ...string) *exec.Cmd {
			count++
			return original(ctx, name, args...)
		}
		_, err := AssessTargetStatus(context.Background(), repo, targetStatusCurrentChangesRequest())
		gitCommandContext = original
		if err != nil {
			t.Fatalf("history %d: %v", size, err)
		}
		counts = append(counts, count)
	}
	t.Logf("git subprocesses for history 1, 10, 100: %v", counts)
	if counts[0] != counts[1] || counts[1] != counts[2] || counts[0] > 20 {
		t.Fatalf("git subprocess counts %v, want equal and at most 20", counts)
	}
}

// redirectCommonDirToHelper swaps the Git command factory so the
// --git-common-dir probe re-executes this test binary as the helper process.
func redirectCommonDirToHelper(t *testing.T) {
	t.Helper()
	original := gitCommandContext
	t.Cleanup(func() { gitCommandContext = original })
	gitCommandContext = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		if gitInvocationContains(args, "--git-common-dir") {
			return exec.CommandContext(ctx, os.Args[0], "-test.run=^TestTargetStatusGitHelperProcess$", "--")
		}
		return original(ctx, name, args...)
	}
}

func TestTargetStatusPropagatesOperationalAuthorityFailures(t *testing.T) {
	requireSnapshotGit(t)

	t.Run("git exit 73", func(t *testing.T) {
		repo := targetStatusOperationalFailureFixture(t, "status-git-exit")
		writeSnapshotFile(t, repo, "tracked.txt", "drifted candidate\n")
		t.Setenv("LSH_TARGET_STATUS_GIT_HELPER", "exit73")
		redirectCommonDirToHelper(t)
		result, err := AssessTargetStatus(context.Background(), repo, targetStatusSelectedRequest("status-git-exit"))
		var gitErr *GitCommandError
		if !errors.As(err, &gitErr) || gitErr.ExitCode != 73 {
			t.Fatalf("error = %v, want a Git command error with exit code 73", err)
		}
		requireNotCorrupted(t, result)
	})

	t.Run("git timeout", func(t *testing.T) {
		repo := targetStatusOperationalFailureFixture(t, "status-git-timeout")
		originalTimeout, originalDelay := LocalGitCommandTimeout, gitCommandWaitDelay
		t.Cleanup(func() { LocalGitCommandTimeout, gitCommandWaitDelay = originalTimeout, originalDelay })
		t.Setenv("LSH_TARGET_STATUS_GIT_HELPER", "sleep")
		LocalGitCommandTimeout, gitCommandWaitDelay = 25*time.Millisecond, 10*time.Millisecond
		redirectCommonDirToHelper(t)
		result, err := AssessTargetStatus(context.Background(), repo, targetStatusCurrentChangesRequest())
		var timeoutErr *GitCommandTimeoutError
		if !errors.As(err, &timeoutErr) {
			t.Fatalf("error = %v, want a Git command timeout", err)
		}
		requireNotCorrupted(t, result)
	})

	t.Run("git process control", func(t *testing.T) {
		repo := targetStatusOperationalFailureFixture(t, "status-git-control")
		original := gitProcessTreeStarter
		t.Cleanup(func() { gitProcessTreeStarter = original })
		cause := errors.New("job object assignment denied")
		gitProcessTreeStarter = func(command *exec.Cmd) (func() error, error) {
			if !gitInvocationContains(command.Args, "--git-common-dir") {
				return original(command)
			}
			if err := command.Start(); err != nil {
				return nil, err
			}
			return func() error { return command.Process.Kill() }, cause
		}
		result, err := AssessTargetStatus(context.Background(), repo, targetStatusCurrentChangesRequest())
		var controlErr *GitProcessControlError
		if !errors.As(err, &controlErr) || !errors.Is(err, cause) {
			t.Fatalf("error = %v, want a process control error wrapping the cause", err)
		}
		requireNotCorrupted(t, result)
	})

	t.Run("context cancellation", func(t *testing.T) {
		repo := targetStatusOperationalFailureFixture(t, "status-context-cancel")
		request := targetStatusCurrentChangesRequest()
		live, err := SnapshotBuilder{Repo: repo}.Build(context.Background(), request.Target)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		result, err := assessTargetStatusSnapshot(ctx, repo, request, live)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("error = %v, want context.Canceled", err)
		}
		requireNotCorrupted(t, result)
	})

	t.Run("context deadline", func(t *testing.T) {
		repo := targetStatusOperationalFailureFixture(t, "status-context-deadline")
		request := targetStatusCurrentChangesRequest()
		live, err := SnapshotBuilder{Repo: repo}.Build(context.Background(), request.Target)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
		defer cancel()
		result, err := assessTargetStatusSnapshot(ctx, repo, request, live)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("error = %v, want context.DeadlineExceeded", err)
		}
		requireNotCorrupted(t, result)
	})

	t.Run("non-not-exist filesystem failure", func(t *testing.T) {
		repo := initSnapshotRepo(t)
		writeSnapshotFile(t, repo, "tracked.txt", "candidate\n")
		_, store := startReviewingCompactAuthority(t, repo, newCompactTestState(t, repo, "status-filesystem-error"))
		if err := os.Remove(store.StatePath()); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(store.StatePath(), 0o755); err != nil {
			t.Fatal(err)
		}
		result, err := AssessTargetStatus(context.Background(), repo, targetStatusCurrentChangesRequest())
		var pathErr *os.PathError
		if !errors.As(err, &pathErr) || errors.Is(err, os.ErrNotExist) {
			t.Fatalf("error = %v, want a path error other than not-exist", err)
		}
		requireNotCorrupted(t, result)
	})
}

func TestTargetStatusExplicitReviewingRejectsSemanticAndIneligibleCandidates(t *testing.T) {
	ctx := context.Background()

	t.Run("fully occupied drifted candidate stops", func(t *testing.T) {
		fixture := newCompactReviewerCaptureFixture(t, "frozen-complete")
		if _, err := fixture.store.CaptureAdmittedReviewerResult(ctx, fixture.request); err != nil {
			t.Fatal(err)
		}
		repo := fixture.store.repo
		if err := os.WriteFile(filepath.Join(repo, "internal", "a.go"), []byte("package internal\n\nfunc Value() int { return 3 }\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		result, err := AssessTargetStatus(ctx, repo, targetStatusSelectedRequest(fixture.state.LineageID))
		if err != nil {
			t.Fatal(err)
		}
		if result.Applicability != TargetApplicabilityCurrent || result.LineageID != fixture.state.LineageID ||
			result.Action != TargetStatusActionStop || result.Replayability != ReplayabilityManualActionRequired {
			t.Fatalf("result = %+v", result)
		}
	})

	t.Run("semantic frozen evidence", func(t *testing.T) {
		repo := initSnapshotRepo(t)
		writeSnapshotFile(t, repo, "tracked.txt", "candidate\n")
		_, store := startReviewingCompactAuthority(t, repo, newCompactTestState(t, repo, "frozen-semantic"))
		record, err := store.Load()
		if err != nil {
			t.Fatal(err)
		}
		record.State.InitialSnapshot.Paths = []string{"missing.txt"}
		eligible, _, err := explicitReviewingCompactCandidate(ctx, repo, targetStatusCandidate{compact: &record})
		status, statusErr := targetStatusFailure(TargetStatusResult{}, err)
		if eligible || statusErr != nil || status.Applicability != TargetApplicabilityCorrupted ||
			status.Action != TargetStatusActionRepairAuthority {
			t.Fatalf("eligible=%v status=%+v statusErr=%v, want a corrupted repair", eligible, status, statusErr)
		}
	})

	t.Run("non-reviewing selected lineage", func(t *testing.T) {
		repo := initSnapshotRepo(t)
		writeSnapshotFile(t, repo, "tracked.txt", "candidate\n")
		_, store := startReviewingCompactAuthority(t, repo, newCompactTestState(t, repo, "frozen-not-reviewing"))
		record, err := store.Load()
		if err != nil {
			t.Fatal(err)
		}
		record.State.State = StateInvalidated
		eligible, _, err := explicitReviewingCompactCandidate(ctx, repo, targetStatusCandidate{compact: &record})
		if eligible || err != nil {
			t.Fatalf("eligible=%v err=%v, want ineligible without error", eligible, err)
		}
	})
}

// swapTargetStatusReadHook installs hook for the duration of the test.
func swapTargetStatusReadHook(t *testing.T, hook func(lineage, phase string, attempt int)) {
	t.Helper()
	original := targetStatusCompactAuthorityReadHook
	t.Cleanup(func() { targetStatusCompactAuthorityReadHook = original })
	targetStatusCompactAuthorityReadHook = hook
}

func TestTargetStatusBoundsUnstableAuthorityReads(t *testing.T) {
	requireSnapshotGit(t)
	const lineage = "status-authority-churn"
	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "tracked.txt", "candidate\n")
	state, store := startReviewingCompactAuthority(t, repo, newCompactTestState(t, repo, lineage))
	_, originalPayload, err := makeCompactRecord(state)
	if err != nil {
		t.Fatal(err)
	}
	alternate := state
	alternate.ReviewerContextLevel = ReviewerContextLevelProviderCommand
	_, alternatePayload, err := makeCompactRecord(alternate)
	if err != nil {
		t.Fatal(err)
	}
	writes := 0
	var writeErr error
	swapTargetStatusReadHook(t, func(hookLineage, phase string, _ int) {
		if hookLineage != lineage || phase != "after-state" || writeErr != nil {
			return
		}
		writes++
		payload := originalPayload
		if writes%2 == 1 {
			payload = alternatePayload
		}
		writeErr = os.WriteFile(store.StatePath(), payload, 0o644)
	})

	result, err := AssessTargetStatus(context.Background(), repo, targetStatusSelectedRequest(lineage))
	if writeErr != nil {
		t.Fatal(writeErr)
	}
	if !errors.Is(err, ErrConcurrentUpdate) {
		t.Fatalf("error = %v, want ErrConcurrentUpdate", err)
	}
	requireNotCorrupted(t, result)
	if writes != 3 {
		t.Fatalf("hook rewrote the state %d times, want 3 bounded attempts", writes)
	}
}

func TestTargetStatusStableReadStopsOnCancellation(t *testing.T) {
	requireSnapshotGit(t)
	const lineage = "status-authority-cancel"
	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "tracked.txt", "candidate\n")
	startReviewingCompactAuthority(t, repo, newCompactTestState(t, repo, lineage))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	swapTargetStatusReadHook(t, func(hookLineage, phase string, _ int) {
		if hookLineage == lineage && phase == "after-state" {
			calls++
			cancel()
		}
	})
	result, err := AssessTargetStatus(ctx, repo, targetStatusSelectedRequest(lineage))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	requireNotCorrupted(t, result)
	if calls != 1 {
		t.Fatalf("hook observed %d reads, want 1", calls)
	}
}

func TestTargetStatusStableReadStopsOnDeadline(t *testing.T) {
	requireSnapshotGit(t)
	const lineage = "status-authority-deadline"
	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "tracked.txt", "candidate\n")
	startReviewingCompactAuthority(t, repo, newCompactTestState(t, repo, lineage))
	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()
	calls := 0
	swapTargetStatusReadHook(t, func(hookLineage, phase string, _ int) {
		if hookLineage == lineage && phase == "after-state" {
			calls++
			<-ctx.Done()
		}
	})
	result, err := AssessTargetStatus(ctx, repo, targetStatusSelectedRequest(lineage))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want context.DeadlineExceeded", err)
	}
	requireNotCorrupted(t, result)
	// A slow runner may spend the whole deadline before the first read.
	if calls > 1 {
		t.Fatalf("hook observed %d reads, want at most 1", calls)
	}
}

// TestTargetStatusGitHelperProcess is not a real test. The Git failure
// subtests above re-execute the test binary with
// -test.run=^TestTargetStatusGitHelperProcess$ in place of a Git child; the
// LSH_TARGET_STATUS_GIT_HELPER variable picks the behavior. Keep the name, the
// variable and that pattern in sync. In a normal run it returns at once.
func TestTargetStatusGitHelperProcess(t *testing.T) {
	switch os.Getenv("LSH_TARGET_STATUS_GIT_HELPER") {
	case "exit73":
		os.Exit(73)
	case "sleep":
		time.Sleep(10 * time.Second)
	}
}
