package reviewtransaction

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// The targeted-validator request binds the current authority, the frozen
// policy, the causal evidence and the corrected candidate. Any drift must make
// it fail closed.

const targetedValidationFrozenPolicy = "targeted validation frozen policy\n"

// targetedValidationRequestFixture is the frozen-policy form of
// targetedValidationFixture.
func targetedValidationRequestFixture(t *testing.T, lineage string, correct bool) (string, CompactState, string, CompactStore) {
	t.Helper()
	return targetedValidationFixture(t, lineage, correct, true)
}

// targetedValidationFixture persists a correction_required authority with one
// causal finding R3-001 and a forecast of one line. When correct is true the
// working tree carries the fix. It returns the repo, the persisted state, its
// stable capture phase and the store.
func targetedValidationFixture(t *testing.T, lineage string, correct, freezePolicy bool) (string, CompactState, string, CompactStore) {
	t.Helper()
	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "tracked.txt", "base\nwrong\n")
	state := newCompactTestState(t, repo, lineage)
	if freezePolicy {
		policy := targetedValidationFrozenPolicy
		state.PolicyHash = compactPolicyContentHash(policy)
		state.FrozenPolicyContent = &policy
	}
	state, store := startReviewingCompactAuthority(t, repo, state)
	record := mustLoadTargetedRecord(t, store)
	state = record.State

	finding := Finding{
		ID:                "R3-001",
		Lens:              strings.TrimPrefix(state.SelectedLenses[0], "review-"),
		Location:          "tracked.txt:2",
		Severity:          "CRITICAL",
		Claim:             "wrong value",
		ProofRefs:         []string{"changed hunk causes failure"},
		EvidenceClass:     EvidenceDeterministic,
		CausalDisposition: CausalIntroduced,
	}
	result := captureAdmittedCorrectionFinding(t, store, state, finding)
	record = mustLoadTargetedRecord(t, store)
	state = record.State

	if err := state.CompleteReview(CompactReviewInput{
		LensResults: []LensResult{result},
		Classifications: []FindingEvidence{{
			FindingID: "R3-001",
			Class:     EvidenceDeterministic,
			Causality: CausalIntroduced,
			Proof:     "changed hunk causes failure",
		}},
		RefuterOutcomes: []EvidenceResult{},
	}); err != nil {
		t.Fatalf("complete review: %v", err)
	}
	revision, err := store.Replace(record.Revision, "review/complete-review", state)
	if err != nil {
		t.Fatalf("persist completed review: %v", err)
	}
	if err := state.BeginCorrection(1); err != nil {
		t.Fatalf("begin correction: %v", err)
	}
	if _, err := store.Replace(revision, "review/begin-fix", state); err != nil {
		t.Fatalf("persist begin fix: %v", err)
	}
	if correct {
		writeSnapshotFile(t, repo, "tracked.txt", "base\nfixed\n")
	}
	return repo, state, state.CapturePhaseRevision, store
}

func mustLoadTargetedRecord(t *testing.T, store CompactStore) CompactRecord {
	t.Helper()
	record, err := store.Load()
	if err != nil {
		t.Fatalf("load compact record: %v", err)
	}
	return record
}

// targetedFixDiff builds the fix diff of the working tree against the current
// candidate of state.
func targetedFixDiff(t *testing.T, repo string, state CompactState) Snapshot {
	t.Helper()
	fix, err := SnapshotBuilder{Repo: repo}.Build(t.Context(), Target{
		Kind:              TargetFixDiff,
		Projection:        state.InitialSnapshot.Projection,
		BaseRef:           state.CurrentSnapshot.CandidateTree,
		IntendedUntracked: state.InitialSnapshot.IntendedUntracked,
		LedgerIDs:         state.FixFindingIDs,
	})
	if err != nil {
		t.Fatalf("build fix diff: %v", err)
	}
	return fix
}

// correctedInspectionFixture prepares a corrected authority, its targeted
// request, the correction snapshot and a repository context handle. HOME is
// isolated, so callers cannot run in parallel.
func correctedInspectionFixture(t *testing.T, lineage string) (string, TargetedValidationRequest, Snapshot, string, ReviewRepositoryContextBinding, CompactStore) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	repo, state, revision, store := targetedValidationRequestFixture(t, lineage, true)
	ctx := t.Context()
	request, err := BuildTargetedValidationRequest(ctx, repo, state, revision)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	correction := targetedFixDiff(t, repo, state)
	if correction.Identity != request.CorrectionTargetIdentity {
		t.Fatalf("correction identity = %q, request binds %q", correction.Identity, request.CorrectionTargetIdentity)
	}
	binding := ReviewRepositoryContextBinding{
		LineageID:      state.LineageID,
		TargetIdentity: request.CorrectionTargetIdentity,
		Revision:       revision,
	}
	handle, err := DeriveReviewRepositoryContextHandle(ctx, repo, ReviewRepositoryContextBinding{
		LineageID:      request.LineageID,
		TargetIdentity: request.CorrectionTargetIdentity,
		Revision:       request.ExpectedRevision,
	})
	if err != nil {
		t.Fatalf("derive repository context handle: %v", err)
	}
	return repo, request, correction, handle, binding, store
}

// cloneTargetedRequest copies request with fresh slices.
func cloneTargetedRequest(request TargetedValidationRequest) TargetedValidationRequest {
	request.FixFindingIDs = slices.Clone(request.FixFindingIDs)
	request.CorrectionPaths = slices.Clone(request.CorrectionPaths)
	request.FixFindings = slices.Clone(request.FixFindings)
	request.FixClassifications = slices.Clone(request.FixClassifications)
	return request
}

func passedValidation(state CompactState, fix Snapshot, original, regression string) ScopedValidationResult {
	fixHash := FixDeltaHashForSnapshot(fix)
	return bindTargetedValidationForTest(ScopedValidationResult{
		LedgerIDs:            state.FixFindingIDs,
		FixCausedFindings:    []Finding{},
		FollowUps:            []FollowUp{},
		OriginalCriteria:     ValidationCheck{EvidenceHash: original, FixDeltaHash: fixHash, Passed: true},
		CorrectionRegression: ValidationCheck{EvidenceHash: regression, FixDeltaHash: fixHash, Passed: true},
	}, fix)
}

func TestCorrectionTargetedRequestBindsAuthorityAndCorrectedCandidate(t *testing.T) {
	repo, state, revision, _ := targetedValidationRequestFixture(t, "targeted-validation-current", true)
	ctx := t.Context()
	first, err := BuildTargetedValidationRequest(ctx, repo, state, revision)
	if err != nil {
		t.Fatalf("first build: %v", err)
	}
	second, err := BuildTargetedValidationRequest(ctx, repo, state, revision)
	if err != nil {
		t.Fatalf("second build: %v", err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatal("request build is not deterministic")
	}
	if first.Schema != "lsh.review-targeted-validation-request/v1" {
		t.Fatalf("schema = %q", first.Schema)
	}
	if first.LineageID != state.LineageID || first.ExpectedRevision != revision || first.TargetIdentity != state.InitialSnapshot.Identity {
		t.Fatalf("request binding = %q/%q/%q", first.LineageID, first.ExpectedRevision, first.TargetIdentity)
	}
	if !slices.Equal(first.FixFindingIDs, state.FixFindingIDs) {
		t.Fatalf("fix finding ids = %v, want %v", first.FixFindingIDs, state.FixFindingIDs)
	}
	if !slices.Equal(first.CorrectionPaths, []string{"tracked.txt"}) {
		t.Fatalf("correction paths = %v", first.CorrectionPaths)
	}
	if first.CorrectionPathsDigest != digestPaths(first.CorrectionPaths) {
		t.Fatal("correction path digest does not cover the paths")
	}
	if first.CorrectionCandidateTree == state.CurrentSnapshot.CandidateTree {
		t.Fatal("correction tree equals the uncorrected candidate")
	}
	if err := ValidateTargetedValidationRequest(first); err != nil {
		t.Fatalf("validate request: %v", err)
	}

	cases := []struct {
		name   string
		mutate func(*TargetedValidationRequest)
	}{
		{"hash", func(r *TargetedValidationRequest) { r.RequestHash = "sha256:" + strings.Repeat("a", 64) }},
		{"finding IDs", func(r *TargetedValidationRequest) { r.FixFindingIDs = append(r.FixFindingIDs, r.FixFindingIDs[0]) }},
		{"candidate", func(r *TargetedValidationRequest) { r.CorrectionCandidateTree = strings.Repeat("a", 40) }},
		{"projection", func(r *TargetedValidationRequest) { r.Projection = "invented" }},
		{"correction paths", func(r *TargetedValidationRequest) {
			r.CorrectionPaths = append(r.CorrectionPaths, r.CorrectionPaths[0])
		}},
		{"correction path digest", func(r *TargetedValidationRequest) { r.CorrectionPathsDigest = "sha256:" + strings.Repeat("b", 64) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mutated := cloneTargetedRequest(first)
			tc.mutate(&mutated)
			if err := ValidateTargetedValidationRequest(mutated); err == nil {
				t.Fatal("mutated request validated")
			}
		})
	}
}

func TestCorrectionTargetedRequestBindsFrozenPolicyAndCausalEvidence(t *testing.T) {
	repo, state, revision, _ := targetedValidationRequestFixture(t, "targeted-validation-frozen-semantics", true)
	request, err := BuildTargetedValidationRequest(t.Context(), repo, state, revision)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	if state.FrozenPolicyContent == nil {
		t.Fatal("fixture has no frozen policy")
	}
	view, err := state.CompactReviewView()
	if err != nil {
		t.Fatalf("review view: %v", err)
	}
	if request.PolicyContent != *state.FrozenPolicyContent {
		t.Fatalf("policy content = %q", request.PolicyContent)
	}
	if len(request.FixFindings) != len(view.FixFindingIDs) || len(request.FixClassifications) != len(view.FixFindingIDs) {
		t.Fatalf("request carries %d findings and %d classifications for %d fix ids",
			len(request.FixFindings), len(request.FixClassifications), len(view.FixFindingIDs))
	}
	for i, id := range view.FixFindingIDs {
		if request.FixFindings[i].ID != id || request.FixClassifications[i].FindingID != id {
			t.Fatalf("entry %d does not bind %q", i, id)
		}
		if !reflect.DeepEqual(request.FixFindings[i], view.Findings[i]) {
			t.Fatalf("finding %d differs from the view", i)
		}
		if !reflect.DeepEqual(request.FixClassifications[i], view.Classifications[id]) {
			t.Fatalf("classification %q differs from the view", id)
		}
	}

	drifted := cloneTargetedRequest(request)
	drifted.PolicyContent += "\ndrift"
	if targetedValidationRequestHash(drifted) == request.RequestHash {
		t.Fatal("policy drift kept the request hash")
	}
	driftedState := state
	driftedState.FrozenPolicyContent = &drifted.PolicyContent
	if _, err := driftedState.FrozenPolicyForTargetedValidation(); err == nil {
		t.Fatal("frozen policy content that no longer matches its hash was accepted")
	}
	claim := cloneTargetedRequest(request)
	claim.FixFindings[0].Claim += " drift"
	if targetedValidationRequestHash(claim) == request.RequestHash {
		t.Fatal("finding drift kept the request hash")
	}
}

func TestCorrectionTargetedRequestUsesAdmittedCapture(t *testing.T) {
	repo, state, revision, _ := targetedValidationRequestFixture(t, "targeted-validation-admitted-capture", true)
	fix := targetedFixDiff(t, repo, state)
	want, err := targetedValidationRequestForCorrection(state, revision, fix)
	if err != nil {
		t.Fatalf("first request: %v", err)
	}
	got, err := targetedValidationRequestForCorrection(state, revision, fix)
	if err != nil {
		t.Fatalf("second request: %v", err)
	}
	if !reflect.DeepEqual(got, want) || got.RequestHash != want.RequestHash {
		t.Fatal("request from admitted capture is not deterministic")
	}
}

func TestCorrectionTargetedRequestFailsClosedWhenAdmittedEvidenceMissesFinding(t *testing.T) {
	repo, state, revision, _ := targetedValidationRequestFixture(t, "targeted-validation-missing-admitted-finding", true)
	missing := state
	missing.FixFindingIDs = []string{"R3-999"}
	fix := targetedFixDiff(t, repo, missing)
	if _, err := targetedValidationRequestForCorrection(missing, revision, fix); err == nil {
		t.Fatal("request built for a finding the admitted evidence lacks")
	}
}

func TestCorrectionTargetedRequestRefusesBadCausalEvidence(t *testing.T) {
	repo, state, revision, _ := targetedValidationRequestFixture(t, "targeted-validation-refuse-semantics", true)
	request, err := BuildTargetedValidationRequest(t.Context(), repo, state, revision)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	cases := []struct {
		name   string
		mutate func(*TargetedValidationRequest)
	}{
		{"missing finding", func(r *TargetedValidationRequest) { r.FixFindings = nil }},
		{"duplicate finding", func(r *TargetedValidationRequest) { r.FixFindings = append(r.FixFindings, r.FixFindings[0]) }},
		{"missing classification", func(r *TargetedValidationRequest) { r.FixClassifications = nil }},
		{"duplicate classification", func(r *TargetedValidationRequest) {
			r.FixClassifications = append(r.FixClassifications, r.FixClassifications[0])
		}},
		{"mismatched classification", func(r *TargetedValidationRequest) {
			r.FixClassifications[0].FindingID = "R3-not-the-requested-finding"
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mutated := cloneTargetedRequest(request)
			tc.mutate(&mutated)
			mutated.RequestHash = targetedValidationRequestHash(mutated)
			if err := ValidateTargetedValidationRequest(mutated); err == nil {
				t.Fatal("rehashed request with bad causal evidence validated")
			}
		})
	}
}

func TestCorrectionTargetedRequestFailsClosedWithoutFrozenPolicy(t *testing.T) {
	repo, state, revision, _ := targetedValidationFixture(t, "targeted-validation-legacy-policy", true, false)
	if _, err := BuildTargetedValidationRequest(t.Context(), repo, state, revision); err == nil {
		t.Fatal("request built without frozen policy content")
	}
}

func TestCorrectionTargetedRequestRejectsUnchangedAndStaleAuthority(t *testing.T) {
	ctx := t.Context()
	repo, state, revision, _ := targetedValidationRequestFixture(t, "targeted-validation-unchanged", false)
	if _, err := BuildTargetedValidationRequest(ctx, repo, state, revision); err == nil {
		t.Fatal("request built without a correction")
	}

	repo, staleState, staleRevision, store := targetedValidationRequestFixture(t, "targeted-validation-stale", true)
	next := staleState
	fix := targetedFixDiff(t, repo, next)
	if err := next.CompleteCorrection(fix, 2, passedValidation(next, fix, hash("2"), hash("3"))); err != nil {
		t.Fatalf("complete correction: %v", err)
	}
	current := mustLoadTargetedRecord(t, store)
	if _, err := store.Replace(current.Revision, "review/complete-fix", next); err != nil {
		t.Fatalf("persist completed fix: %v", err)
	}
	if _, err := BuildTargetedValidationRequest(ctx, repo, staleState, staleRevision); err == nil {
		t.Fatal("request built from stale authority")
	}
}

func TestCorrectionTargetedRequestFromSnapshotIgnoresLaterWorkspaceChanges(t *testing.T) {
	repo, state, revision, _ := targetedValidationRequestFixture(t, "targeted-validation-coherent-snapshot", true)
	ctx := t.Context()
	live, err := SnapshotBuilder{Repo: repo}.Build(ctx, Target{
		Kind:              TargetCurrentChanges,
		Projection:        state.InitialSnapshot.Projection,
		IntendedUntracked: state.InitialSnapshot.IntendedUntracked,
	})
	if err != nil {
		t.Fatalf("build live snapshot: %v", err)
	}
	writeSnapshotFile(t, repo, "tracked.txt", "base\nlater\n")
	request, err := BuildTargetedValidationRequestFromSnapshot(ctx, repo, state, revision, live)
	if err != nil {
		t.Fatalf("build request from snapshot: %v", err)
	}
	if request.CorrectionCandidateTree != live.CandidateTree {
		t.Fatalf("correction tree = %q, want %q", request.CorrectionCandidateTree, live.CandidateTree)
	}
	if got := gitSnapshot(t, repo, "show", request.CorrectionCandidateTree+":tracked.txt"); got != "base\nfixed\n" {
		t.Fatalf("frozen tracked.txt = %q", got)
	}
}

func TestCorrectionTargetedInspectionUsesFrozenRequestAfterLiveDrift(t *testing.T) {
	repo, request, correction, handle, binding, store := correctedInspectionFixture(t, "corrected-inspection-immutable")
	ctx := t.Context()
	before := mustLoadTargetedRecord(t, store)
	writeSnapshotFile(t, repo, "tracked.txt", "base\ndecoy drift\n")

	if _, err := ResolveReviewRepositoryContext(ctx, repo, handle, binding); err == nil {
		t.Fatal("live resolver ignored the drift")
	}
	resolved, err := ResolveCorrectedCandidateInspection(ctx, repo, handle, request)
	if err != nil {
		t.Fatalf("resolve corrected inspection: %v", err)
	}
	if !snapshotsEqual(resolved, correction) {
		t.Fatal("resolved snapshot differs from the frozen correction")
	}
	if after := mustLoadTargetedRecord(t, store); !reflect.DeepEqual(after, before) {
		t.Fatal("inspection changed the authority record")
	}
	content, err := SnapshotBuilder{Repo: repo}.InspectCandidate(ctx, resolved, "object", 0, "candidate")
	if err != nil {
		t.Fatalf("inspect candidate: %v", err)
	}
	if string(content) != "base\nfixed\n" {
		t.Fatalf("candidate content = %q", content)
	}
}

func TestCorrectionTargetedInspectionFailsClosed(t *testing.T) {
	rehashed := func(t *testing.T, lineage string, mutate func(*TargetedValidationRequest, Snapshot)) {
		t.Helper()
		repo, request, correction, handle, _, _ := correctedInspectionFixture(t, lineage)
		mutate(&request, correction)
		request.RequestHash = targetedValidationRequestHash(request)
		if _, err := ResolveCorrectedCandidateInspection(t.Context(), repo, handle, request); err == nil {
			t.Fatal("tampered request resolved")
		}
	}

	t.Run("forged request hash", func(t *testing.T) {
		repo, request, _, handle, _, _ := correctedInspectionFixture(t, "corrected-inspection-forged-hash")
		request.RequestHash = hash("forged-request")
		if _, err := ResolveCorrectedCandidateInspection(t.Context(), repo, handle, request); err == nil {
			t.Fatal("forged request hash resolved")
		}
	})
	t.Run("locator target mismatch", func(t *testing.T) {
		rehashed(t, "corrected-inspection-target-mismatch", func(r *TargetedValidationRequest, _ Snapshot) {
			r.CorrectionTargetIdentity = hash("other-correction")
		})
	})
	t.Run("missing correction tree", func(t *testing.T) {
		rehashed(t, "corrected-inspection-missing-tree", func(r *TargetedValidationRequest, _ Snapshot) {
			r.CorrectionCandidateTree = strings.Repeat("a", 40)
		})
	})
	t.Run("altered correction evidence tree", func(t *testing.T) {
		rehashed(t, "corrected-inspection-altered-tree", func(r *TargetedValidationRequest, correction Snapshot) {
			r.CorrectionCandidateTree = correction.BaseTree
		})
	})
	t.Run("altered correction evidence path digest", func(t *testing.T) {
		rehashed(t, "corrected-inspection-altered-paths", func(r *TargetedValidationRequest, _ Snapshot) {
			r.CorrectionPathsDigest = hash("altered-paths")
		})
	})
	t.Run("propagates authority load error", func(t *testing.T) {
		repo, request, _, handle, binding, store := correctedInspectionFixture(t, "corrected-inspection-load-error")
		if err := os.Remove(store.StatePath()); err != nil {
			t.Fatalf("remove state: %v", err)
		}
		_, _, err := ResolveCorrectedCandidateInspectionBinding(t.Context(), repo, handle, binding, request.RequestHash)
		if !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("error = %v, want not-exist", err)
		}
	})
	t.Run("no verification evidence prerequisite", func(t *testing.T) {
		repo, request, correction, handle, _, _ := correctedInspectionFixture(t, "corrected-inspection-no-evidence")
		resolved, err := ResolveCorrectedCandidateInspection(t.Context(), repo, handle, request)
		if err != nil {
			t.Fatalf("resolve: %v", err)
		}
		if !snapshotsEqual(resolved, correction) {
			t.Fatal("resolved snapshot differs from the correction")
		}
	})
	t.Run("stale authority", func(t *testing.T) {
		repo, request, correction, handle, _, store := correctedInspectionFixture(t, "corrected-inspection-stale-authority")
		current := mustLoadTargetedRecord(t, store)
		next := current.State
		validation := passedValidation(next, correction, hash("1"), hash("2"))
		if err := next.CompleteCorrectionVerification(correction, 2, validation); err != nil {
			t.Fatalf("complete correction verification: %v", err)
		}
		writeCompactFixtureRecord(t, store, next)
		if _, err := ResolveCorrectedCandidateInspection(t.Context(), repo, handle, request); err == nil {
			t.Fatal("request resolved against stale authority")
		}
	})
}

func TestCorrectionTargetedRequestCountsOnlyPartialCorrectionAcrossIntendedUntracked(t *testing.T) {
	repo := initSnapshotRepo(t)
	ctx := t.Context()
	var tracked, intended strings.Builder
	for i := 0; i < 120; i++ {
		fmt.Fprintf(&tracked, "candidate tracked line %03d\n", i)
		fmt.Fprintf(&intended, "var CandidateValue%03d = %d\n", i, i)
	}
	writeSnapshotFile(t, repo, "tracked.txt", tracked.String())
	writeSnapshotFile(t, repo, "intended.go", intended.String())

	state := newCompactTestStateWithIntended(t, repo, "targeted-validation-partial-intended", []string{"intended.go"})
	policy := targetedValidationFrozenPolicy
	state.PolicyHash = compactPolicyContentHash(policy)
	state.FrozenPolicyContent = &policy
	if state.OriginalChangedLines <= 200 || state.RiskLevel != RiskMedium || len(state.SelectedLenses) != 1 {
		t.Fatalf("fixture lines=%d risk=%q lenses=%v", state.OriginalChangedLines, state.RiskLevel, state.SelectedLenses)
	}
	state, store := startReviewingCompactAuthority(t, repo, state)
	record := mustLoadTargetedRecord(t, store)
	state = record.State

	finding := Finding{
		ID:                "R3-001",
		Lens:              strings.TrimPrefix(state.SelectedLenses[0], "review-"),
		Location:          "tracked.txt:61",
		Severity:          "CRITICAL",
		Claim:             "candidate values require a paired correction",
		ProofRefs:         []string{"changed hunk"},
		EvidenceClass:     EvidenceDeterministic,
		CausalDisposition: CausalIntroduced,
	}
	result := captureAdmittedCorrectionFinding(t, store, state, finding)
	record = mustLoadTargetedRecord(t, store)
	state = record.State
	if err := state.CompleteReview(CompactReviewInput{
		LensResults:     []LensResult{result},
		Classifications: []FindingEvidence{{FindingID: "R3-001", Class: EvidenceDeterministic, Causality: CausalIntroduced, Proof: "changed hunk"}},
		RefuterOutcomes: []EvidenceResult{},
	}); err != nil {
		t.Fatalf("complete review: %v", err)
	}
	revision, err := store.Replace(record.Revision, "review/complete-review", state)
	if err != nil {
		t.Fatalf("persist completed review: %v", err)
	}
	if err := state.BeginCorrection(4); err != nil {
		t.Fatalf("begin correction: %v", err)
	}
	if _, err := store.Replace(revision, "review/begin-fix", state); err != nil {
		t.Fatalf("persist begin fix: %v", err)
	}

	writeSnapshotFile(t, repo, "tracked.txt",
		strings.Replace(tracked.String(), "candidate tracked line 060", "corrected tracked line 060", 1))
	writeSnapshotFile(t, repo, "intended.go",
		strings.Replace(intended.String(), "var CandidateValue060 = 60", "var CorrectedValue060 = 60", 1))

	live, err := SnapshotBuilder{Repo: repo}.Build(ctx, Target{
		Kind:              TargetCurrentChanges,
		Projection:        state.InitialSnapshot.Projection,
		IntendedUntracked: state.InitialSnapshot.IntendedUntracked,
	})
	if err != nil {
		t.Fatalf("build live snapshot: %v", err)
	}
	request, err := BuildTargetedValidationRequestFromSnapshot(ctx, repo, state, state.CapturePhaseRevision, live)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	nativeFix := targetedFixDiff(t, repo, state)
	nativeLines, err := SnapshotBuilder{Repo: repo}.ChangedLines(ctx, nativeFix)
	if err != nil {
		t.Fatalf("count fix lines: %v", err)
	}

	paths := []string{"intended.go", "tracked.txt"}
	if nativeLines != 4 {
		t.Fatalf("fix lines = %d, want 4", nativeLines)
	}
	if !slices.Equal(nativeFix.Paths, paths) {
		t.Fatalf("fix paths = %v, want %v", nativeFix.Paths, paths)
	}
	if request.CorrectionCandidateTree != nativeFix.CandidateTree || request.CorrectionTargetIdentity != nativeFix.Identity {
		t.Fatal("request does not bind the native fix diff")
	}
	if !slices.Equal(request.CorrectionPaths, paths) || request.CorrectionPathsDigest != nativeFix.PathsDigest {
		t.Fatalf("request paths = %v digest %q", request.CorrectionPaths, request.CorrectionPathsDigest)
	}
}
