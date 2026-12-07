package reviewtransaction

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// ---------------------------------------------------------------------------
// Atomic start
// ---------------------------------------------------------------------------

// compactAtomicRequestForState binds state to the repository worktree and to a
// selector derived from its initial snapshot.
func compactAtomicRequestForState(t *testing.T, ctx context.Context, repo string, state CompactState) CompactAtomicStartRequest {
	t.Helper()
	lease, err := OpenRepositoryIdentityLease(ctx, repo)
	if err != nil {
		t.Fatalf("open repository identity lease: %v", err)
	}
	initial := state.InitialSnapshot
	selector := Target{
		Kind:              initial.Kind,
		Projection:        initial.Projection,
		IntendedUntracked: k0NilIfEmpty(initial.IntendedUntracked),
		LedgerIDs:         k0NilIfEmpty(initial.LedgerIDs),
	}
	switch initial.Kind {
	case TargetBaseDiff, TargetBaseWorkspaceOverlay, TargetFixDiff:
		selector.BaseRef = initial.BaseTree
	}
	return CompactAtomicStartRequest{
		State: state,
		Binding: CompactAtomicStartBinding{
			LineageID:              state.LineageID,
			WorktreeIdentity:       lease.Identity().RepositoryRef,
			TargetIdentity:         initial.Identity,
			Selector:               selector,
			PolicyHash:             state.PolicyHash,
			Tier:                   state.RiskLevel,
			SelectedLenses:         k0NilIfEmpty(state.SelectedLenses),
			OriginalChangedLines:   state.OriginalChangedLines,
			CorrectionBudget:       state.CorrectionBudget,
			CorrectionBudgetPolicy: state.CorrectionBudgetPolicy,
		},
	}
}

// compactAtomicStartFixture builds a fresh test state for lineage and returns
// its atomic start request without submitting it.
func compactAtomicStartFixture(t *testing.T, repo, lineage string) CompactAtomicStartRequest {
	t.Helper()
	state := newCompactTestState(t, repo, lineage)
	return compactAtomicRequestForState(t, context.Background(), repo, state)
}

// createAtomicCompactAuthority submits the atomic start for state. Store
// errors are returned so callers can assert on them.
func createAtomicCompactAuthority(t *testing.T, ctx context.Context, repo string, state CompactState) (CompactAtomicStartResult, error) {
	t.Helper()
	store, err := CompactAuthoritativeStore(ctx, repo, state.LineageID)
	if err != nil {
		return CompactAtomicStartResult{}, err
	}
	return store.CreateOrReplayAtomicStart(ctx, compactAtomicRequestForState(t, ctx, repo, state))
}

// compactAtomicStartStore opens the authoritative store for lineage.
func compactAtomicStartStore(t *testing.T, repo, lineage string) CompactStore {
	t.Helper()
	store, err := CompactAuthoritativeStore(context.Background(), repo, lineage)
	if err != nil {
		t.Fatalf("open compact store for %q: %v", lineage, err)
	}
	return store
}

// ---------------------------------------------------------------------------
// Reviewing authorities
// ---------------------------------------------------------------------------

// startReviewingCompactAuthority starts state through the atomic start path
// and returns the persisted state together with its store.
func startReviewingCompactAuthority(t *testing.T, repo string, state CompactState) (CompactState, CompactStore) {
	t.Helper()
	ctx := context.Background()
	started, err := createAtomicCompactAuthority(t, ctx, repo, state)
	if err != nil {
		t.Fatalf("atomic start for lineage %q: %v", state.LineageID, err)
	}
	if started.Replayed {
		t.Fatalf("fresh fixture start for lineage %q replayed existing authority", state.LineageID)
	}
	store, err := CompactAuthoritativeStore(ctx, repo, state.LineageID)
	if err != nil {
		t.Fatalf("open compact store for %q: %v", state.LineageID, err)
	}
	return started.Record.State, store
}

// startReviewingCompactFixture writes state as the first record directly,
// without an atomic worktree binding.
func startReviewingCompactFixture(t *testing.T, repo string, state CompactState) (CompactState, CompactStore) {
	t.Helper()
	revision, err := deriveCompactCapturePhaseRevision(state)
	if err != nil {
		t.Fatalf("derive capture phase revision: %v", err)
	}
	state.CapturePhaseRevision = revision
	store, err := CompactAuthoritativeStore(t.Context(), repo, state.LineageID)
	if err != nil {
		t.Fatalf("open compact store for %q: %v", state.LineageID, err)
	}
	if _, err := store.Replace("", "review/start", state); err != nil {
		t.Fatalf("write first compact record for %q: %v", state.LineageID, err)
	}
	return state, store
}

// newCompactFixtureStateForTarget builds a reviewing state for target with
// lenses chosen from the classified risk.
func newCompactFixtureStateForTarget(t *testing.T, repo, lineage string, target Target) CompactState {
	t.Helper()
	ctx := context.Background()
	builder := SnapshotBuilder{Repo: repo}
	snapshot, err := builder.Build(ctx, target)
	if err != nil {
		t.Fatalf("build snapshot for %q: %v", lineage, err)
	}
	risk, lines, err := builder.ClassifySnapshotRisk(ctx, snapshot)
	if err != nil {
		t.Fatalf("classify snapshot risk for %q: %v", lineage, err)
	}
	var lenses []string
	switch risk {
	case RiskMedium:
		lenses = []string{LensReliability}
	case RiskHigh:
		lenses = slices.Clone(supportedLenses)
	default:
		lenses = []string{}
	}
	state, err := NewCompactState(Start{
		LineageID:            lineage,
		Mode:                 ModeOrdinaryBounded,
		Generation:           1,
		Snapshot:             snapshot,
		PolicyHash:           hash("1"),
		RiskLevel:            risk,
		SelectedLenses:       lenses,
		OriginalChangedLines: &lines,
	})
	if err != nil {
		t.Fatalf("new compact state for %q: %v", lineage, err)
	}
	return state
}

// startReviewingFixtureLineage writes <lineage>.txt as an intended untracked
// file and starts a reviewing authority over it.
func startReviewingFixtureLineage(t *testing.T, repo, lineage, content string) string {
	t.Helper()
	name := lineage + ".txt"
	writeSnapshotFile(t, repo, name, content)
	state := newCompactFixtureStateForTarget(t, repo, lineage, Target{
		Kind:              TargetCurrentChanges,
		IntendedUntracked: []string{name},
	})
	startReviewingCompactAuthority(t, repo, state)
	return lineage
}

// newUnachievableLensFixtureState builds a high-risk state that selects every
// supported lens over the current changes.
func newUnachievableLensFixtureState(t *testing.T, repo, lineage string) CompactState {
	t.Helper()
	ctx := context.Background()
	builder := SnapshotBuilder{Repo: repo}
	snapshot, err := builder.Build(ctx, Target{Kind: TargetCurrentChanges, IntendedUntracked: []string{}})
	if err != nil {
		t.Fatalf("build snapshot for %q: %v", lineage, err)
	}
	_, lines, err := builder.ClassifySnapshotRisk(ctx, snapshot)
	if err != nil {
		t.Fatalf("classify snapshot risk for %q: %v", lineage, err)
	}
	state, err := NewCompactState(Start{
		LineageID:            lineage,
		Mode:                 ModeOrdinaryBounded,
		Generation:           1,
		Snapshot:             snapshot,
		PolicyHash:           hash("1"),
		RiskLevel:            RiskHigh,
		SelectedLenses:       slices.Clone(supportedLenses),
		OriginalChangedLines: &lines,
	})
	if err != nil {
		t.Fatalf("new compact state for %q: %v", lineage, err)
	}
	return state
}

// ---------------------------------------------------------------------------
// Capture and completion
// ---------------------------------------------------------------------------

// compactReviewViewClassifications lists the view's classifications in
// finding order, skipping findings that have none.
func compactReviewViewClassifications(view CompactReviewView) []FindingEvidence {
	classifications := []FindingEvidence{}
	for _, finding := range view.Findings {
		if classification, ok := view.Classifications[finding.ID]; ok {
			classifications = append(classifications, classification)
		}
	}
	return classifications
}

// captureAndCompleteCompactReview captures every lens result (and optional
// refuter outcomes) through the store, then completes the review in memory.
// The returned state is not persisted; the returned record is the last one
// loaded, whose revision callers Replace against.
func captureAndCompleteCompactReview(t *testing.T, store CompactStore, state CompactState, input CompactReviewInput) (CompactState, CompactRecord) {
	t.Helper()
	if state.State != StateReviewing {
		t.Fatalf("capture fixture state = %q, want %q", state.State, StateReviewing)
	}
	if len(input.LensResults) != len(state.SelectedLenses) {
		t.Fatalf("capture fixture has %d lens results for %d selected lenses", len(input.LensResults), len(state.SelectedLenses))
	}
	classifications := make(map[string]FindingEvidence, len(input.Classifications))
	for _, classification := range input.Classifications {
		if _, duplicate := classifications[classification.FindingID]; duplicate {
			t.Fatalf("duplicate classification for finding %q", classification.FindingID)
		}
		classifications[classification.FindingID] = classification
	}
	for order, result := range input.LensResults {
		if result.Lens != state.SelectedLenses[order] {
			t.Fatalf("lens result %d = %q, want selected lens %q", order, result.Lens, state.SelectedLenses[order])
		}
		findings := make([]Finding, 0, len(result.Findings))
		for _, finding := range result.Findings {
			if isSevereSeverity(finding.Severity) {
				classification, ok := classifications[finding.ID]
				if !ok {
					t.Fatalf("severe finding %q has no classification", finding.ID)
				}
				finding.EvidenceClass = classification.Class
				finding.CausalDisposition = classification.Causality
			}
			findings = append(findings, finding)
		}
		captureCompactLens(t, store, state, order, findings...)
	}
	record := loadCompactFixtureRecord(t, store)
	state = record.State

	if len(input.RefuterOutcomes) > 0 {
		payload, err := json.Marshal(compactAdmittedRefuterValue{Results: input.RefuterOutcomes})
		if err != nil {
			t.Fatalf("encode refuter outcomes: %v", err)
		}
		if err := store.CaptureAdmittedRefuterResult(t.Context(), CompactAdmittedRefuterResultRequest{
			ExpectedRevision: state.CapturePhaseRevision,
			TargetIdentity:   state.InitialSnapshot.Identity,
			RequestHash:      hash("f"),
			Payload:          payload,
		}); err != nil {
			t.Fatalf("capture refuter outcomes: %v", err)
		}
		record = loadCompactFixtureRecord(t, store)
		state = record.State
	}

	view, err := state.CompactReviewView()
	if err != nil {
		t.Fatalf("compact review view: %v", err)
	}
	if err := state.CompleteReview(CompactReviewInput{
		LensResults:     view.LensResults,
		Classifications: compactReviewViewClassifications(view),
		RefuterOutcomes: view.RefuterOutcomes,
	}); err != nil {
		t.Fatalf("complete review: %v", err)
	}
	return state, record
}

func loadCompactFixtureRecord(t *testing.T, store CompactStore) CompactRecord {
	t.Helper()
	record, err := store.Load()
	if err != nil {
		t.Fatalf("load compact record: %v", err)
	}
	return record
}

// compactReviewerRequest assembles an admitted reviewer request for the lens
// at order. It does not submit anything.
func compactReviewerRequest(t *testing.T, repo string, state CompactState, order int, findings []Finding, evidence []string, causal []string) CompactAdmittedReviewerResultRequest {
	t.Helper()
	frozen, err := SnapshotBuilder{Repo: repo}.FrozenCandidateContext(t.Context(), state.InitialSnapshot)
	if err != nil {
		t.Fatalf("frozen candidate context: %v", err)
	}
	if order < 0 || order >= len(state.SelectedLenses) {
		t.Fatalf("lens order %d outside %d selected lenses", order, len(state.SelectedLenses))
	}
	lens := state.SelectedLenses[order]
	subject, err := NewArtifactSubject(state, state.CapturePhaseRevision, frozen, lens, order, "")
	if err != nil {
		t.Fatalf("artifact subject: %v", err)
	}
	copied := append([]Finding{}, findings...)
	result := LensResult{Lens: lens, Findings: copied, Evidence: evidence}
	inspection := ArtifactInspection{
		Status: ArtifactInspectionCompleted,
		Paths:  slices.Clone(state.InitialSnapshot.Paths),
	}
	raw, err := json.Marshal(compactProviderReviewerResult{
		SubjectHash: subject.SubjectHash,
		Inspection:  inspection,
		Lens:        lens,
		Findings:    copied,
		Evidence:    evidence,
	})
	if err != nil {
		t.Fatalf("encode reviewer result: %v", err)
	}
	return CompactAdmittedReviewerResultRequest{
		ExpectedRevision:          state.CapturePhaseRevision,
		TargetIdentity:            state.InitialSnapshot.Identity,
		FrozenContext:             frozen,
		ArtifactSubject:           subject,
		Inspection:                inspection,
		Result:                    result,
		CandidateCausalFindingIDs: causal,
		RawPayload:                append(raw, '\n'),
	}
}

// compactLensCaptureRequest prepares the reviewer capture for the lens at
// order with findings; severe causal findings become candidate-causal ids.
func compactLensCaptureRequest(t *testing.T, store CompactStore, state CompactState, order int, findings ...Finding) CompactAdmittedReviewerResultRequest {
	t.Helper()
	causal := []string{}
	for _, finding := range findings {
		if !isSevereSeverity(finding.Severity) {
			continue
		}
		switch finding.CausalDisposition {
		case CausalIntroduced, CausalBehaviorActivated, CausalWorsened:
			causal = append(causal, finding.ID)
		}
	}
	return compactReviewerRequest(t, store.repo, state, order, findings,
		[]string{"inspected the complete frozen candidate scope"}, causal)
}

// captureAdmittedCorrectionFinding admits exactly one causal finding for the
// first lens and returns the captured lens result.
func captureAdmittedCorrectionFinding(t *testing.T, store CompactStore, state CompactState, finding Finding) LensResult {
	t.Helper()
	request := compactReviewerRequest(t, store.repo, state, 0, []Finding{finding},
		[]string{"inspected the complete frozen candidate scope"}, []string{finding.ID})
	capture, err := store.CaptureAdmittedReviewerResult(t.Context(), request)
	if err != nil {
		t.Fatalf("capture admitted correction finding: %v", err)
	}
	return capture.LensResult
}

// compactReviewerCaptureFixture is a persisted reviewing authority plus a
// prepared, unsubmitted reviewer capture for its only lens.
type compactReviewerCaptureFixture struct {
	store   CompactStore
	state   CompactState
	request CompactAdmittedReviewerResultRequest
}

func newCompactReviewerCaptureFixture(t *testing.T, lineage string) compactReviewerCaptureFixture {
	t.Helper()
	repo := initSnapshotRepo(t)
	committed := "package internal\n\nfunc Value() int { return 1 }\n"
	writeSnapshotFile(t, repo, "internal/a.go", committed)
	writeSnapshotFile(t, repo, "internal/b.go", committed)
	gitSnapshot(t, repo, "add", "--", "internal/a.go", "internal/b.go")
	gitSnapshot(t, repo, "commit", "-m", "add go fixture")
	changed := "package internal\n\nfunc Value() int { return 2 }\n"
	writeSnapshotFile(t, repo, "internal/a.go", changed)
	writeSnapshotFile(t, repo, "internal/b.go", changed)

	state := newCompactTestState(t, repo, lineage)
	if len(state.SelectedLenses) != 1 || state.SelectedLenses[0] != LensReliability {
		t.Fatalf("fixture lenses = %v", state.SelectedLenses)
	}
	store, err := CompactAuthoritativeStore(t.Context(), repo, lineage)
	if err != nil {
		t.Fatalf("open compact store for %q: %v", lineage, err)
	}
	if _, err := store.Replace("", "review/start", state); err != nil {
		t.Fatalf("persist reviewer capture fixture: %v", err)
	}
	request := compactReviewerRequest(t, repo, state, 0, []Finding{},
		[]string{"inspected internal/a.go:1 against the complete frozen candidate"}, []string{})
	return compactReviewerCaptureFixture{store: store, state: state, request: request}
}

// ---------------------------------------------------------------------------
// Lifecycle fixtures
// ---------------------------------------------------------------------------

// completedSingleFindingAuthority starts a direct-write authority over
// tracked.txt, reports one severe finding on the first lens, and persists the
// completed review. It requires the completed state to be want.
func completedSingleFindingAuthority(t *testing.T, repo, lineage, content string, finding Finding, classification FindingEvidence, want State) (CompactState, CompactStore, CompactRecord) {
	t.Helper()
	writeSnapshotFile(t, repo, "tracked.txt", content)
	state := newCompactTestState(t, repo, lineage)
	if len(state.SelectedLenses) == 0 {
		t.Fatalf("fixture %q selected no lens", lineage)
	}
	state, store := startReviewingCompactFixture(t, repo, state)
	results := make([]LensResult, len(state.SelectedLenses))
	for index, lens := range state.SelectedLenses {
		results[index] = LensResult{Lens: lens, Findings: []Finding{}, Evidence: []string{"reviewed"}}
	}
	finding.Lens = state.SelectedLenses[0]
	results[0].Findings = []Finding{finding}
	state, record := captureAndCompleteCompactReview(t, store, state, CompactReviewInput{
		LensResults:     results,
		Classifications: []FindingEvidence{classification},
	})
	if state.State != want {
		t.Fatalf("completed fixture state = %q, want %q", state.State, want)
	}
	if _, err := store.Replace(record.Revision, "review/complete-review", state); err != nil {
		t.Fatalf("persist completed review: %v", err)
	}
	record = loadCompactFixtureRecord(t, store)
	return record.State, store, record
}

func correctionRequiredCompactAuthority(t *testing.T, repo, lineage string) (CompactState, CompactStore, CompactRecord) {
	t.Helper()
	return completedSingleFindingAuthority(t, repo, lineage, "base\none\ntwo\nthree\nwrong\n",
		Finding{
			ID:        "R3-001",
			Location:  "tracked.txt:5",
			Severity:  "CRITICAL",
			Claim:     "wrong value",
			ProofRefs: []string{"candidate-only failure"},
		},
		FindingEvidence{FindingID: "R3-001", Class: EvidenceDeterministic, Causality: CausalIntroduced, Proof: "changed hunk"},
		StateCorrectionRequired)
}

func escalatedCompactAuthorityFixture(t *testing.T, repo, lineage string) (CompactState, CompactStore, CompactRecord) {
	t.Helper()
	return completedSingleFindingAuthority(t, repo, lineage, "base\none\ntwo\nthree\nfour\n",
		Finding{
			ID:        "R3-001",
			Location:  "tracked.txt:5",
			Severity:  "CRITICAL",
			Claim:     "reviewer evidence remains inconclusive",
			ProofRefs: []string{"candidate inspection was inconclusive"},
		},
		FindingEvidence{FindingID: "R3-001", Class: EvidenceInsufficient, Causality: CausalUnknown, Proof: "insufficient evidence"},
		StateEscalated)
}

// fixDiffSnapshot builds the fix-diff snapshot of the working tree against the
// state's current candidate.
func fixDiffSnapshot(t *testing.T, repo string, state CompactState) Snapshot {
	t.Helper()
	fix, err := SnapshotBuilder{Repo: repo}.Build(context.Background(), Target{
		Kind:              TargetFixDiff,
		Projection:        state.InitialSnapshot.Projection,
		BaseRef:           state.CurrentSnapshot.CandidateTree,
		IntendedUntracked: slices.Clone(state.InitialSnapshot.IntendedUntracked),
		LedgerIDs:         slices.Clone(state.FixFindingIDs),
	})
	if err != nil {
		t.Fatalf("build fix snapshot: %v", err)
	}
	return fix
}

// persistHistoricalFailedValidatorAuthority writes a correction-required
// record whose single attempt failed its regression check, a shape the
// current code no longer produces.
func persistHistoricalFailedValidatorAuthority(t *testing.T, lineage string) (string, CompactState, CompactRecord) {
	t.Helper()
	repo := initSnapshotRepo(t)
	state, store, _ := correctionRequiredCompactAuthority(t, repo, lineage)
	if err := state.BeginCorrection(1); err != nil {
		t.Fatalf("begin correction: %v", err)
	}
	writeSnapshotFile(t, repo, "tracked.txt", "base\none\ntwo\nthree\nfixed\n")
	fix := fixDiffSnapshot(t, repo, state)
	delta := FixDeltaHashForSnapshot(fix)
	state.CorrectionAttempts = []CompactCorrectionAttempt{{
		Snapshot:             fix,
		ProposedLines:        1,
		ActualLines:          1,
		FixDeltaHash:         delta,
		OriginalCriteria:     ValidationCheck{EvidenceHash: hash("6"), FixDeltaHash: delta, Passed: true},
		CorrectionRegression: ValidationCheck{EvidenceHash: hash("7"), FixDeltaHash: delta, Passed: false},
	}}
	state.State = StateCorrectionRequired
	state.CurrentSnapshot = fix
	state.CumulativeCorrectionLines = 1
	state.ProposedCorrectionLines = nil
	state.ActualCorrectionLines = nil
	state.FixDeltaHash = EmptyFixDeltaHash
	state.OriginalCriteria = nil
	state.CorrectionRegression = nil
	if err := state.Validate(); err != nil {
		t.Fatalf("historical failed validator state: %v", err)
	}
	record, payload, err := makeCompactRecord(state)
	if err != nil {
		t.Fatalf("make compact record: %v", err)
	}
	if err := os.WriteFile(store.StatePath(), payload, 0o644); err != nil {
		t.Fatalf("write historical record: %v", err)
	}
	return repo, state, record
}

// receiptFreeLastEventClosedCompactState returns a clean review closed on its
// last event, in memory only and without a receipt.
func receiptFreeLastEventClosedCompactState(t *testing.T, repo, lineage string, intended []string) CompactState {
	t.Helper()
	state := newCompactTestStateWithIntended(t, repo, lineage, intended)
	state, store := startReviewingCompactAuthority(t, repo, state)
	state, _ = captureAndCompleteCompactReview(t, store, state, CompactReviewInput{LensResults: emptyLensResults(state)})
	if err := state.CloseCleanReviewOnLastEvent(); err != nil {
		t.Fatalf("close clean review: %v", err)
	}
	return state
}

func emptyLensResults(state CompactState) []LensResult {
	results := make([]LensResult, len(state.SelectedLenses))
	for index, lens := range state.SelectedLenses {
		results[index] = LensResult{Lens: lens, Findings: []Finding{}, Evidence: []string{}}
	}
	return results
}

// approvedCompactAcknowledgementFixture commits an approved acknowledgement for
// a clean review started through the atomic path.
func approvedCompactAcknowledgementFixture(t *testing.T, lineage string) (string, string, CompactStore, ApprovedCompactAcknowledgement) {
	t.Helper()
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	base, _, err := reviewAuthorityRoot(ctx, repo)
	if err != nil {
		t.Fatalf("review authority root: %v", err)
	}
	state, store := startReviewingCompactAuthority(t, repo, newCompactTestState(t, repo, lineage))
	state, record := captureAndCompleteCompactReview(t, store, state, CompactReviewInput{LensResults: emptyLensResults(state)})
	if err := state.CloseCleanReviewOnLastEvent(); err != nil {
		t.Fatalf("close clean review: %v", err)
	}
	ack, err := CommitApprovedCompactAcknowledgement(ctx, store, record.Revision, "review/complete-review", state)
	if err != nil {
		t.Fatalf("commit approved acknowledgement: %v", err)
	}
	return repo, base, store, ack
}

// acknowledgedPredecessorFixture records a consumed committed range whose
// authority directory is already gone.
func acknowledgedPredecessorFixture(t *testing.T) (string, string) {
	t.Helper()
	requireSnapshotGit(t)
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	baseCommit := strings.TrimSpace(gitSnapshot(t, repo, "rev-parse", "HEAD"))
	writeSnapshotFile(t, repo, "feature.go", "package feature\n\nfunc Run() {}\n")
	gitSnapshot(t, repo, "add", "feature.go")
	gitSnapshot(t, repo, "commit", "-m", "feature")
	acknowledged := buildCommittedRange(t, repo, baseCommit)

	base, root, err := reviewAuthorityRoot(ctx, repo)
	if err != nil {
		t.Fatalf("review authority root: %v", err)
	}
	record := CompactRecord{State: CompactState{LineageID: "review-0123456789abcdef", CurrentSnapshot: acknowledged}}
	if err := prepareCompactTerminalConsumption(base, root, record); err != nil {
		t.Fatalf("write terminal consumption: %v", err)
	}
	consumed, err := CompactTargetConsumed(ctx, repo, acknowledged.Identity)
	if err != nil || !consumed {
		t.Fatalf("acknowledged target consumed = %v, %v; want true", consumed, err)
	}
	return repo, baseCommit
}

// buildCommittedRange snapshots the committed range from baseCommit to HEAD.
func buildCommittedRange(t *testing.T, repo, baseCommit string) Snapshot {
	t.Helper()
	snapshot, err := SnapshotBuilder{Repo: repo}.BuildStoredSnapshot(context.Background(), Target{Kind: TargetBaseDiff, BaseRef: baseCommit})
	if err != nil {
		t.Fatalf("build committed range from %s: %v", baseCommit, err)
	}
	return snapshot
}

// admittedArtifactFixture returns an admissible artifact request for the
// reliability lens over a two-commit candidate.
func admittedArtifactFixture(t *testing.T) (ArtifactSubject, FrozenCandidateContext, ArtifactAdmissionRequest) {
	t.Helper()
	requireSnapshotGit(t)
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "internal/a.go", "package internal\n\nconst value = 1\n")
	writeSnapshotFile(t, repo, "internal/secret.go", "package internal\n")
	writeSnapshotFile(t, repo, "secret.go", "package secret\n")
	gitSnapshot(t, repo, "add", "-A", "--")
	gitSnapshot(t, repo, "commit", "-m", "add admission fixtures")
	writeSnapshotFile(t, repo, "internal/a.go", "package internal\n\nconst value = 2\n")
	writeSnapshotFile(t, repo, "internal/b.go", "package internal\n")
	gitSnapshot(t, repo, "add", "-A", "--")
	gitSnapshot(t, repo, "commit", "-m", "candidate")

	builder := SnapshotBuilder{Repo: repo}
	head := strings.TrimSpace(gitSnapshot(t, repo, "rev-parse", "HEAD"))
	snapshot, err := builder.Build(ctx, Target{Kind: TargetExactRevision, Revision: head})
	if err != nil {
		t.Fatalf("build exact revision snapshot: %v", err)
	}
	frozen, err := builder.FrozenCandidateContext(ctx, snapshot)
	if err != nil {
		t.Fatalf("frozen candidate context: %v", err)
	}
	state := CompactState{
		LineageID:       "review-artifact-subject",
		SelectedLenses:  []string{LensReliability, LensReadability},
		InitialSnapshot: snapshot,
	}
	subject, err := NewArtifactSubject(state, "sha256:"+strings.Repeat("2", 64), frozen, LensReliability, 0, "")
	if err != nil {
		t.Fatalf("artifact subject: %v", err)
	}
	request := ArtifactAdmissionRequest{
		ExpectedSubject:      subject,
		FrozenContext:        frozen,
		CanonicalSubjectHash: subject.SubjectHash,
		Inspection: ArtifactInspection{
			Status: ArtifactInspectionCompleted,
			Paths:  []string{"internal/a.go", "internal/b.go"},
		},
		Result: LensResult{
			Lens: LensReliability,
			Findings: []Finding{{
				ID:        "R3-001",
				Lens:      LensReliability,
				Location:  "internal/a.go:7",
				Severity:  "WARNING",
				Claim:     "the candidate loses the retry error",
				ProofRefs: []string{"diff: internal/a.go:7"},
			}},
			Evidence: []string{
				"inspection: internal/a.go:7 and internal/b.go:1",
				"test: go test ./internal/reviewtransaction",
			},
		},
		RawPayload:       []byte("review complete\n{\"subject_hash\":\"" + subject.SubjectHash + "\"}"),
		CanonicalPayload: []byte("{\"findings\":[],\"evidence\":[\"inspection\"]}\n"),
	}
	return subject, frozen, request
}

// accountingRecoveryReferenceFixture builds an escalated predecessor whose
// actual correction lines (2) exceed the native count (1), together with the
// recovered evidence that references it and its targeted validation request.
func accountingRecoveryReferenceFixture(t *testing.T) (CompactState, CompactRecoveredEvidence, TargetedValidationRequest) {
	t.Helper()
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "tracked.txt", "base\nwrong\n")
	state := newCompactTestState(t, repo, "accounting-reference-predecessor")
	policy := "frozen accounting recovery policy"
	state.FrozenPolicyContent = &policy
	state.PolicyHash = compactPolicyContentHash(policy)
	state.CorrectionBudget = 1
	state.CorrectionBudgetPolicy = ""
	revision, err := deriveCompactCapturePhaseRevision(state)
	if err != nil {
		t.Fatalf("derive capture phase revision: %v", err)
	}
	state.CapturePhaseRevision = revision
	store, err := CompactAuthoritativeStore(ctx, repo, state.LineageID)
	if err != nil {
		t.Fatalf("open compact store: %v", err)
	}
	writeCompactFixtureRecord(t, store, state)

	finding := Finding{
		ID:                "R3-001",
		Lens:              LensReliability,
		Location:          "tracked.txt:2",
		Severity:          "CRITICAL",
		Claim:             "wrong value",
		ProofRefs:         []string{"changed hunk causes failure"},
		EvidenceClass:     EvidenceDeterministic,
		CausalDisposition: CausalIntroduced,
	}
	captureAdmittedCorrectionFinding(t, store, state, finding)
	record := loadCompactFixtureRecord(t, store)
	state = record.State

	view, err := state.CompactReviewView()
	if err != nil {
		t.Fatalf("compact review view: %v", err)
	}
	if err := state.CompleteReview(CompactReviewInput{
		LensResults: view.LensResults,
		Classifications: []FindingEvidence{{
			FindingID: finding.ID, Class: EvidenceDeterministic, Causality: CausalIntroduced, Proof: "changed hunk causes failure",
		}},
	}); err != nil {
		t.Fatalf("complete review: %v", err)
	}
	current, err := store.Replace(record.Revision, "review/complete-review", state)
	if err != nil {
		t.Fatalf("persist completed review: %v", err)
	}
	if err := state.BeginCorrection(1); err != nil {
		t.Fatalf("begin correction: %v", err)
	}
	if _, err := store.Replace(current, "review/begin-fix", state); err != nil {
		t.Fatalf("persist begin-fix: %v", err)
	}

	writeSnapshotFile(t, repo, "tracked.txt", "base\nfixed\n")
	fix := fixDiffSnapshot(t, repo, state)
	request, err := BuildTargetedValidationRequestFromSnapshot(ctx, repo, state, state.CapturePhaseRevision, fix)
	if err != nil {
		t.Fatalf("build targeted validation request: %v", err)
	}
	if err := store.CaptureAdmittedTargetedValidatorResult(ctx, CompactAdmittedTargetedValidatorResultRequest{
		ExpectedRequest: request,
		Payload:         []byte(`{"outcome":"passed"}`),
	}); err != nil {
		t.Fatalf("capture targeted validator result: %v", err)
	}
	state = loadCompactFixtureRecord(t, store).State

	delta := FixDeltaHashForSnapshot(fix)
	if err := state.CompleteCorrection(fix, 1, ScopedValidationResult{
		LedgerIDs:                     slices.Clone(state.FixFindingIDs),
		FixCausedFindings:             []Finding{},
		OriginalCriteria:              ValidationCheck{EvidenceHash: hash("2"), FixDeltaHash: delta, Passed: true},
		CorrectionRegression:          ValidationCheck{EvidenceHash: hash("3"), FixDeltaHash: delta, Passed: true},
		FollowUps:                     []FollowUp{},
		TargetedValidationRequestHash: request.RequestHash,
		CorrectionTargetIdentity:      fix.Identity,
	}); err != nil {
		t.Fatalf("complete correction: %v", err)
	}

	state.State = StateEscalated
	state.CorrectionAttempts[0].ActualLines = 2
	state.CumulativeCorrectionLines = 2
	actual := 2
	state.ActualCorrectionLines = &actual
	if err := state.Validate(); err != nil {
		t.Fatalf("accounting predecessor state: %v", err)
	}

	evidence := CompactRecoveredEvidence{
		Schema:                    CompactRecoveredEvidenceSchema,
		Relation:                  string(compactTargetChangedScope),
		PathRelation:              string(compactPathsSame),
		PredecessorTargetIdentity: state.InitialSnapshot.Identity,
		NativeCorrectionLines:     1,
		AdmittedRoleReferences:    compactRecoveredEvidenceReferences(state),
	}
	return state, evidence, request
}

// cloneCompactRecoveredEvidence copies value with its own reference slice.
func cloneCompactRecoveredEvidence(value CompactRecoveredEvidence) CompactRecoveredEvidence {
	if value.AdmittedRoleReferences != nil {
		value.AdmittedRoleReferences = append([]CompactRecoveredEvidenceReference{}, value.AdmittedRoleReferences...)
	}
	return value
}

// ---------------------------------------------------------------------------
// Raw record writes (bypass the store's locking)
// ---------------------------------------------------------------------------

func writeCompactFixtureRecord(t *testing.T, store CompactStore, state CompactState) CompactRecord {
	t.Helper()
	record, payload, err := makeCompactRecord(state)
	if err != nil {
		t.Fatalf("make compact record: %v", err)
	}
	if err := os.MkdirAll(store.Dir, 0o755); err != nil {
		t.Fatalf("MkdirAll(%s): %v", store.Dir, err)
	}
	if err := os.WriteFile(store.StatePath(), payload, 0o644); err != nil {
		t.Fatalf("write compact record: %v", err)
	}
	return record
}

// persistSemanticallyInvalidCompactState rewrites the stored state name to one
// that does not match the rest of the record.
func persistSemanticallyInvalidCompactState(t *testing.T, store CompactStore) {
	t.Helper()
	path := store.StatePath()
	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read compact record: %v", err)
	}
	changed := bytes.Replace(payload, []byte(`"state": "reviewing",`), []byte(`"state": "invalidated",`), 1)
	if bytes.Equal(changed, payload) {
		t.Fatalf("compact record %s has no reviewing state to replace", filepath.Base(path))
	}
	if err := os.WriteFile(path, changed, 0o644); err != nil {
		t.Fatalf("write compact record: %v", err)
	}
}

// truncateCompactStateFile cuts the stored record in half and returns the
// bytes left on disk.
func truncateCompactStateFile(t *testing.T, store CompactStore) []byte {
	t.Helper()
	path := store.StatePath()
	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read compact record: %v", err)
	}
	truncated := payload[:len(payload)/2]
	if err := os.WriteFile(path, truncated, 0o644); err != nil {
		t.Fatalf("write truncated compact record: %v", err)
	}
	return truncated
}

// k0NilIfEmpty copies values, returning nil for an empty slice so that the
// request binding never distinguishes an empty list from an absent one.
func k0NilIfEmpty(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	return slices.Clone(values)
}
