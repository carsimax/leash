package reviewtransaction

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Fixtures in this file are shared across the package: several other test
// files, the compact fixture file and the compatibility tests build on them.
// Record revisions and capture-phase revisions hash the fields set here, so
// every value is part of the contract and must stay stable.

// newCompactTestState builds an unpersisted current-changes compact state with
// no intended untracked paths.
func newCompactTestState(t *testing.T, repo, lineage string) CompactState {
	t.Helper()
	return newCompactTestStateWithIntended(t, repo, lineage, []string{})
}

// newCompactTestStateWithIntended builds an unpersisted current-changes compact
// state whose lenses follow the classified risk of the live snapshot.
func newCompactTestStateWithIntended(t *testing.T, repo, lineage string, intended []string) CompactState {
	t.Helper()
	ctx := context.Background()
	builder := SnapshotBuilder{Repo: repo}
	snapshot, err := builder.Build(ctx, Target{Kind: TargetCurrentChanges, IntendedUntracked: intended})
	if err != nil {
		t.Fatal(err)
	}
	risk, lines, err := builder.ClassifySnapshotRisk(ctx, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	lenses := []string{}
	switch risk {
	case RiskMedium:
		lenses = []string{LensReliability}
	case RiskHigh:
		lenses = append([]string{}, supportedLenses...)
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
		t.Fatal(err)
	}
	return state
}

// pendingCompactCorrection persists a plain START, completes a review with one
// critical finding and begins a one-line correction. The returned state is in
// memory only; the returned snapshot is the corrected fix diff.
func pendingCompactCorrection(t *testing.T, repo, lineage string) (CompactState, Snapshot) {
	t.Helper()
	ctx := context.Background()
	writeSnapshotFile(t, repo, "tracked.txt", "base\none\ntwo\nthree\nfour\n")
	state := newCompactTestState(t, repo, lineage)
	store, err := CompactAuthoritativeStore(ctx, repo, state.LineageID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Replace("", "review/start", state); err != nil {
		t.Fatal(err)
	}
	finding := Finding{
		ID:                "R3-001",
		Lens:              strings.TrimPrefix(state.SelectedLenses[0], "review-"),
		Location:          "tracked.txt:5",
		Severity:          "CRITICAL",
		Claim:             "wrong value",
		ProofRefs:         []string{"candidate-only failure"},
		EvidenceClass:     EvidenceDeterministic,
		CausalDisposition: CausalIntroduced,
	}
	state, _ = captureAndCompleteCompactReview(t, store, state, CompactReviewInput{
		LensResults: []LensResult{{Lens: state.SelectedLenses[0], Findings: []Finding{finding}, Evidence: []string{"reviewed once"}}},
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
		BaseRef:           state.CurrentSnapshot.CandidateTree,
		IntendedUntracked: state.InitialSnapshot.IntendedUntracked,
		LedgerIDs:         state.FixFindingIDs,
	})
	if err != nil {
		t.Fatal(err)
	}
	return state, fix
}

// correctedCompactTestState is a state whose correction was verified, with no
// intended untracked paths.
func correctedCompactTestState(t *testing.T, repo, lineage string) CompactState {
	t.Helper()
	return correctedCompactTestStateWithIntended(t, repo, lineage, []string{})
}

// correctedCompactTestStateWithIntended persists a plain START, completes a
// review with one critical finding, then corrects and verifies it. Only the
// START record is on disk; the returned state is in memory.
func correctedCompactTestStateWithIntended(t *testing.T, repo, lineage string, intended []string) CompactState {
	t.Helper()
	ctx := context.Background()
	writeSnapshotFile(t, repo, "tracked.txt", "base\none\ntwo\nthree\nfour\n")
	for _, path := range intended {
		writeSnapshotFile(t, repo, path, "initial intended content\n")
	}
	state := newCompactTestStateWithIntended(t, repo, lineage, intended)
	store, err := CompactAuthoritativeStore(ctx, repo, state.LineageID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Replace("", "review/start", state); err != nil {
		t.Fatal(err)
	}
	finding := Finding{
		ID:                "R3-001",
		Lens:              "reliability",
		Location:          "tracked.txt:5",
		Severity:          "CRITICAL",
		Claim:             "candidate returns the wrong terminal value",
		ProofRefs:         []string{"differential test fails only on candidate"},
		EvidenceClass:     EvidenceDeterministic,
		CausalDisposition: CausalIntroduced,
	}
	state, _ = captureAndCompleteCompactReview(t, store, state, CompactReviewInput{
		LensResults: []LensResult{{Lens: LensReliability, Findings: []Finding{finding}, Evidence: []string{"focused differential test failed"}}},
		Classifications: []FindingEvidence{{
			FindingID: "R3-001", Class: EvidenceDeterministic, Causality: CausalIntroduced, Proof: "changed hunk causes the failure",
		}},
		RefuterOutcomes: []EvidenceResult{},
	})
	if err := state.BeginCorrection(2); err != nil {
		t.Fatal(err)
	}
	writeSnapshotFile(t, repo, "tracked.txt", "base\none\ntwo\nthree\nfixed\n")
	fix, err := SnapshotBuilder{Repo: repo}.Build(ctx, Target{
		Kind:              TargetFixDiff,
		BaseRef:           state.InitialSnapshot.CandidateTree,
		IntendedUntracked: state.InitialSnapshot.IntendedUntracked,
		LedgerIDs:         state.FixFindingIDs,
	})
	if err != nil {
		t.Fatal(err)
	}
	fixHash := FixDeltaHashForSnapshot(fix)
	validation := ScopedValidationResult{
		LedgerIDs:            state.FixFindingIDs,
		FixCausedFindings:    []Finding{},
		FollowUps:            []FollowUp{},
		OriginalCriteria:     ValidationCheck{EvidenceHash: hash("2"), FixDeltaHash: fixHash, Passed: true},
		CorrectionRegression: ValidationCheck{EvidenceHash: hash("3"), FixDeltaHash: fixHash, Passed: true},
	}
	if err := state.CompleteCorrectionVerification(fix, 2, bindTargetedValidationForTest(validation, fix)); err != nil {
		t.Fatal(err)
	}
	return state
}

// bindTargetedValidationForTest attaches a fixed request hash and the fix
// identity to a scoped validation result.
func bindTargetedValidationForTest(validation ScopedValidationResult, fix Snapshot) ScopedValidationResult {
	validation.TargetedValidationRequestHash = hash("9")
	validation.CorrectionTargetIdentity = fix.Identity
	return validation
}

// pristineReviewingFixture starts a reviewing lineage over the current
// worktree through the atomic START and returns its loaded record.
func pristineReviewingFixture(t *testing.T, repo, lineage string) (CompactRecord, CompactStore) {
	t.Helper()
	_, store := startReviewingCompactAuthority(t, repo, newCompactTestState(t, repo, lineage))
	record, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	return record, store
}

// approvedCompactFixture starts a lineage, captures an empty result for every
// selected lens and closes the review clean.
func approvedCompactFixture(t *testing.T, repo, lineage string) (CompactRecord, CompactStore) {
	t.Helper()
	state, store := startReviewingCompactAuthority(t, repo, newCompactTestState(t, repo, lineage))
	results := make([]LensResult, 0, len(state.SelectedLenses))
	for _, lens := range state.SelectedLenses {
		results = append(results, LensResult{Lens: lens, Findings: []Finding{}, Evidence: []string{"reviewed"}})
	}
	state, started := captureAndCompleteCompactReview(t, store, state, CompactReviewInput{
		LensResults:     results,
		Classifications: []FindingEvidence{},
		RefuterOutcomes: []EvidenceResult{},
	})
	if err := state.CloseCleanReviewOnLastEvent(); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Replace(started.Revision, "review/complete-review", state); err != nil {
		t.Fatal(err)
	}
	record, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	return record, store
}

// abandonAuthorized signs the request when possible and abandons the lineage.
func abandonAuthorized(t *testing.T, ctx context.Context, repo string, request CompactAbandonRequest) (CompactAbandonResult, error) {
	t.Helper()
	return AbandonCompactStore(ctx, repo, authorizeAbandon(t, ctx, repo, request))
}

// authorizeAbandon fills in the expected revision and the maintainer binding
// from the read-only eligibility probe. It leaves the request alone when it is
// already signed, lacks a reason or actor, or the lineage is not eligible.
func authorizeAbandon(t *testing.T, ctx context.Context, repo string, request CompactAbandonRequest) CompactAbandonRequest {
	t.Helper()
	if request.MaintainerAuthorization != "" {
		return request
	}
	if strings.TrimSpace(request.Reason) == "" || strings.TrimSpace(request.Actor) == "" {
		return request
	}
	eligibility, err := InspectCompactPristineAbandonment(ctx, repo, request.LineageID)
	if err != nil || !eligibility.Eligible {
		return request
	}
	request.ExpectedRevision = eligibility.Revision
	request.MaintainerAuthorization = eligibility.Authorization(request.LineageID, request.Actor, request.Reason)
	return request
}

// abandonFixtureRequest is an unsigned operator abandonment of the record's
// lineage. The optional summary is accepted for call-site symmetry and unused.
func abandonFixtureRequest(record CompactRecord, _ ...CompactDiscardedWorkSummary) CompactAbandonRequest {
	return CompactAbandonRequest{
		LineageID: record.State.LineageID,
		Reason:    CompactAbandonReasonOperatorDisposition,
		Actor:     "maintainer@example.com",
	}
}

// recoveryChainFixture writes n raw records linked by recovery provenance. All
// members but the last are invalidated; the last is the live leaf.
func recoveryChainFixture(t *testing.T, repo, prefix string, n int) []CompactRecord {
	t.Helper()
	ctx := context.Background()
	const (
		actor  = "maintainer@example.com"
		reason = "superseded by explicit recovery"
	)
	chain := make([]CompactRecord, 0, n)
	for index := 0; index < n; index++ {
		writeSnapshotFile(t, repo, "tracked.txt", "base\n"+prefix+" chain change "+strings.Repeat("x", index+1)+"\n")
		state := newCompactTestState(t, repo, prefix+"-g"+string(rune('1'+index)))
		if index > 0 {
			predecessor := chain[index-1]
			state.Generation = predecessor.State.Generation + 1
			state.Recovery = &CompactRecoveryProvenance{
				PredecessorLineageID: predecessor.State.LineageID,
				PredecessorRevision:  predecessor.Revision,
				Disposition:          RecoveryInvalidated,
				Reason:               reason,
				Actor:                actor,
				RecoveredAt:          time.Date(2026, 7, 18, 12, 0, 0, 0, time.UTC),
				MaintainerAuthorization: compactRecoveryAuthorizationBinding(
					predecessor.State.LineageID, predecessor.Revision, state.InitialSnapshot.Identity, actor, reason),
			}
		}
		if index < n-1 {
			if err := state.Invalidate(reason); err != nil {
				t.Fatal(err)
			}
		}
		store, err := CompactAuthoritativeStore(ctx, repo, state.LineageID)
		if err != nil {
			t.Fatal(err)
		}
		chain = append(chain, writeCompactFixtureRecord(t, store, state))
	}
	return chain
}

// abandonEntryAbsent reports whether the lineage has no v2 store entry.
func abandonEntryAbsent(t *testing.T, repo, lineage string) bool {
	t.Helper()
	base, _, err := reviewAuthorityRoot(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	_, err = os.Stat(filepath.Join(base, "v2", lineage))
	return os.IsNotExist(err)
}

// hasAuthorityInventoryStatus reports whether an entry for lineage carries status.
func hasAuthorityInventoryStatus(entries []AuthorityInventoryEntry, lineage string, status AuthorityStatus) bool {
	for _, entry := range entries {
		if entry.LineageID == lineage && entry.Status == status {
			return true
		}
	}
	return false
}

// authorityBytes reads every regular file under root, keyed by relative path.
func authorityBytes(t *testing.T, root string) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files[relative] = content
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}
