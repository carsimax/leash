package reviewtransaction

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// abandonTestRoot returns the review authority root of repo.
func abandonTestRoot(t *testing.T, repo string) string {
	t.Helper()
	root, _, err := reviewAuthorityRoot(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// readAbandonTestFile returns the bytes at path or fails the test.
func readAbandonTestFile(t *testing.T, path string) []byte {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return content
}

// requireAbandonPathGone fails unless path no longer exists.
func requireAbandonPathGone(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("%s still exists (stat error %v)", path, err)
	}
}

// requireResidueBytes fails unless the quarantined state file equals want.
func requireResidueBytes(t *testing.T, quarantine string, want []byte) {
	t.Helper()
	got := readAbandonTestFile(t, filepath.Join(quarantine, "residue", compactStateFileName))
	if !bytes.Equal(got, want) {
		t.Fatalf("quarantined state bytes differ:\n got %q\nwant %q", got, want)
	}
}

// operatorAbandonRequest is an unsigned operator abandonment by lineage name.
func operatorAbandonRequest(lineage string) CompactAbandonRequest {
	return CompactAbandonRequest{LineageID: lineage, Reason: CompactAbandonReasonOperatorDisposition, Actor: "maintainer@example.com"}
}

func TestStalePristineReviewingLineageHasNoSanctionedExit(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "tracked.txt", "base\naccidental change\n")
	record, store := pristineReviewingFixture(t, repo, "abandon-stale-pristine")
	gitSnapshot(t, repo, "add", "-A")
	gitSnapshot(t, repo, "commit", "-m", "advance past the accidental lineage")

	invalidated := record.State
	if err := invalidated.Invalidate("obsolete accidental lineage"); err != nil {
		t.Fatal(err)
	}
	_, err := store.Replace(record.Revision, "review/invalidate", invalidated)
	if err == nil || !strings.Contains(err.Error(), "live repository snapshot no longer matches the reviewing authority") {
		t.Fatalf("invalidate error = %v, want a live snapshot mismatch", err)
	}
	_, err = ReclaimIncompleteCompactStore(ctx, repo, CompactReclaimRequest{
		LineageID: "abandon-stale-pristine", Reason: "retire accidental lineage", Actor: "maintainer@example.com",
	})
	if err == nil || !strings.Contains(err.Error(), "holds authoritative artifact") {
		t.Fatalf("reclaim error = %v, want an authoritative artifact refusal", err)
	}
}

func TestPristineInvalidatedLineageStaysAuditable(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "tracked.txt", "base\naccidental change\n")
	record, store := pristineReviewingFixture(t, repo, "abandon-pristine-invalidated")
	invalidated := record.State
	if err := invalidated.Invalidate("obsolete accidental lineage"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Replace(record.Revision, "review/invalidate", invalidated); err != nil {
		t.Fatal(err)
	}
	report, err := InventoryAuthority(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	if !report.Complete || !report.Authoritative || report.Status != AuthorityStatusInvalidated {
		t.Fatalf("report complete=%v authoritative=%v status=%q, want complete authoritative invalidated", report.Complete, report.Authoritative, report.Status)
	}
	if !hasAuthorityInventoryStatus(report.Entries, "abandon-pristine-invalidated", AuthorityStatusInvalidated) {
		t.Fatalf("no invalidated entry for the lineage: %+v", report.Entries)
	}
	_, err = ReclaimIncompleteCompactStore(ctx, repo, CompactReclaimRequest{
		LineageID: "abandon-pristine-invalidated", Reason: "retire invalidated lineage", Actor: "maintainer@example.com",
	})
	if err == nil || !strings.Contains(err.Error(), "holds authoritative artifact") {
		t.Fatalf("reclaim error = %v, want an authoritative artifact refusal", err)
	}
}

func TestAbandonStalePristineQuarantinesEntryAndRestoresInventory(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	root := abandonTestRoot(t, repo)
	approved, approvedStore := approvedCompactFixture(t, repo, "abandon-unrelated-approved")
	writeSnapshotFile(t, repo, "tracked.txt", "base\naccidental change\n")
	record, store := pristineReviewingFixture(t, repo, "abandon-stale-pristine")
	gitSnapshot(t, repo, "add", "-A")
	gitSnapshot(t, repo, "commit", "-m", "advance past the accidental lineage")
	approvedBefore := readAbandonTestFile(t, approvedStore.StatePath())
	pristinePayload := readAbandonTestFile(t, store.StatePath())

	request := authorizeAbandon(t, ctx, repo, abandonFixtureRequest(record))
	committed, err := abandonAuthorized(t, ctx, repo, request)
	if err != nil {
		t.Fatal(err)
	}
	if committed.Schema != CompactReclaimRecordSchema || committed.Status != CompactReclaimCommitted ||
		committed.LineageID != record.State.LineageID || committed.SourcePath != store.Dir ||
		committed.Reason != request.Reason || committed.Actor != request.Actor || committed.ReclaimedAt.IsZero() {
		t.Fatalf("unexpected reclaim record: %+v", committed.CompactReclaimRecord)
	}
	proof := committed.Abandonment
	if proof == nil {
		t.Fatal("committed record carries no abandonment proof")
	}
	if proof.Schema != CompactAbandonAuthorizationSchema || proof.LineageID != record.State.LineageID ||
		proof.Revision != record.Revision || proof.SnapshotIdentity != record.State.InitialSnapshot.Identity ||
		len(proof.DiscardedWork.CapturedLensResults) != 0 || proof.DiscardedWork.FindingsPresent {
		t.Fatalf("unexpected abandonment proof: %+v", *proof)
	}
	if !reflect.DeepEqual(committed.Residue, []string{compactStateFileName}) {
		t.Fatalf("residue = %v, want [%s]", committed.Residue, compactStateFileName)
	}
	if !strings.HasPrefix(committed.QuarantinePath, filepath.Join(root, "quarantine")+string(filepath.Separator)) {
		t.Fatalf("quarantine path %q is outside %s", committed.QuarantinePath, filepath.Join(root, "quarantine"))
	}
	requireAbandonPathGone(t, store.Dir)
	requireResidueBytes(t, committed.QuarantinePath, pristinePayload)

	var persisted CompactReclaimRecord
	if err := json.Unmarshal(readAbandonTestFile(t, filepath.Join(committed.QuarantinePath, "reclaim-record.json")), &persisted); err != nil {
		t.Fatal(err)
	}
	if persisted.Status != CompactReclaimCommitted || persisted.Abandonment == nil ||
		persisted.Abandonment.Schema != CompactAbandonAuthorizationSchema || persisted.Abandonment.Revision != record.Revision {
		t.Fatalf("persisted reclaim record = %+v", persisted)
	}
	if after := readAbandonTestFile(t, approvedStore.StatePath()); !bytes.Equal(after, approvedBefore) {
		t.Fatal("abandonment changed the unrelated approved lineage")
	}
	leaves, err := CompactAuthorityLeaves(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	if len(leaves) != 1 || leaves[0].lineageID != approved.State.LineageID {
		t.Fatalf("leaves = %+v, want only %s", leaves, approved.State.LineageID)
	}
	report, err := InventoryAuthority(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	if !report.Complete || !report.Authoritative {
		t.Fatalf("inventory complete=%v authoritative=%v after abandonment", report.Complete, report.Authoritative)
	}

	replayed, err := abandonAuthorized(t, ctx, repo, request)
	if err != nil {
		t.Fatalf("exact replay: %v", err)
	}
	if replayed.Status != CompactReclaimCommitted || replayed.QuarantinePath != committed.QuarantinePath {
		t.Fatalf("replay = %+v, want the committed record at %s", replayed.CompactReclaimRecord, committed.QuarantinePath)
	}
	quarantined, err := os.ReadDir(filepath.Join(root, "quarantine"))
	if err != nil {
		t.Fatal(err)
	}
	if len(quarantined) != 1 {
		t.Fatalf("quarantine holds %d entries after replay, want 1", len(quarantined))
	}

	changed := request
	changed.Reason = "different reason"
	if _, err := abandonAuthorized(t, ctx, repo, changed); err == nil || !strings.Contains(err.Error(), "no committed abandonment record matches") {
		t.Fatalf("changed-reason replay error = %v", err)
	}

	writeSnapshotFile(t, repo, "tracked.txt", "base\nfresh work\n")
	if _, err := createAtomicCompactAuthority(t, ctx, repo, newCompactTestState(t, repo, "abandon-fresh")); err != nil {
		t.Fatalf("fresh START after abandonment: %v", err)
	}
}

func TestAbandonQuarantinesTerminalInvalidatedLineage(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	_, unrelatedStore := approvedCompactFixture(t, repo, "abandon-unrelated-approved")
	writeSnapshotFile(t, repo, "tracked.txt", "base\naccidental change\n")
	record, store := pristineReviewingFixture(t, repo, "abandon-pristine-invalidated")
	invalidated := record.State
	if err := invalidated.Invalidate("obsolete accidental lineage"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Replace(record.Revision, "review/invalidate", invalidated); err != nil {
		t.Fatal(err)
	}
	record, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	unrelatedBefore := readAbandonTestFile(t, unrelatedStore.StatePath())
	payload := readAbandonTestFile(t, store.StatePath())

	committed, err := abandonAuthorized(t, ctx, repo, abandonFixtureRequest(record))
	if err != nil {
		t.Fatal(err)
	}
	if committed.Status != CompactReclaimCommitted || len(committed.Cascaded) != 0 {
		t.Fatalf("status %q with %d cascaded records, want committed and none", committed.Status, len(committed.Cascaded))
	}
	requireResidueBytes(t, committed.QuarantinePath, payload)
	requireAbandonPathGone(t, store.Dir)
	if after := readAbandonTestFile(t, unrelatedStore.StatePath()); !bytes.Equal(after, unrelatedBefore) {
		t.Fatal("abandonment changed the unrelated lineage")
	}
}

func TestAbandonAcceptsEveryStateAndRefusesOnlyInvalidRequests(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)

	t.Run("terminal approved lineage", func(t *testing.T) {
		record, store := approvedCompactFixture(t, repo, "abandon-terminal-approved")
		committed, err := abandonAuthorized(t, ctx, repo, abandonFixtureRequest(record))
		if err != nil {
			t.Fatal(err)
		}
		if committed.Status != CompactReclaimCommitted {
			t.Fatalf("status = %q", committed.Status)
		}
		requireAbandonPathGone(t, store.Dir)
		if committed.Abandonment == nil || committed.Abandonment.Revision != record.Revision {
			t.Fatalf("abandonment proof = %+v, want revision %s", committed.Abandonment, record.Revision)
		}
	})

	t.Run("terminal escalated lineage", func(t *testing.T) {
		state := correctedCompactTestState(t, repo, "abandon-terminal-escalated")
		state.State = StateEscalated
		store, err := CompactAuthoritativeStore(ctx, repo, state.LineageID)
		if err != nil {
			t.Fatal(err)
		}
		record := writeCompactFixtureRecord(t, store, state)
		committed, err := abandonAuthorized(t, ctx, repo, abandonFixtureRequest(record))
		if err != nil {
			t.Fatal(err)
		}
		if committed.Status != CompactReclaimCommitted {
			t.Fatalf("status = %q", committed.Status)
		}
	})

	t.Run("lineage with captured review data", func(t *testing.T) {
		state, _ := pendingCompactCorrection(t, repo, "abandon-corrected")
		store, err := CompactAuthoritativeStore(ctx, repo, state.LineageID)
		if err != nil {
			t.Fatal(err)
		}
		record := writeCompactFixtureRecord(t, store, state)
		summary, err := compactDiscardedWorkSummary(t.Context(), store, record)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := abandonAuthorized(t, ctx, repo, abandonFixtureRequest(record, summary)); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("finalize journal artifact", func(t *testing.T) {
		writeSnapshotFile(t, repo, "tracked.txt", "base\nfinalize journal change\n")
		record, store := pristineReviewingFixture(t, repo, "abandon-finalize-journal")
		if err := os.WriteFile(filepath.Join(store.Dir, "finalize-attempt-journal.json"), []byte("{}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := abandonAuthorized(t, ctx, repo, abandonFixtureRequest(record)); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("interrupted atomic residue", func(t *testing.T) {
		writeSnapshotFile(t, repo, "tracked.txt", "base\natomic residue change\n")
		record, store := pristineReviewingFixture(t, repo, "abandon-atomic-residue")
		if err := os.WriteFile(filepath.Join(store.Dir, ".atomic-12345"), []byte("partial\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := abandonAuthorized(t, ctx, repo, abandonFixtureRequest(record)); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("missing reason or actor", func(t *testing.T) {
		writeSnapshotFile(t, repo, "tracked.txt", "base\ncas change\n")
		record, store := pristineReviewingFixture(t, repo, "abandon-missing-reason")
		before := readAbandonTestFile(t, store.StatePath())
		request := abandonFixtureRequest(record)
		request.Reason = "  "
		_, err := abandonAuthorized(t, ctx, repo, request)
		if err == nil || !strings.Contains(err.Error(), "non-empty reason and actor") {
			t.Fatalf("error = %v, want a missing reason refusal", err)
		}
		if after := readAbandonTestFile(t, store.StatePath()); !bytes.Equal(after, before) {
			t.Fatal("refused abandonment changed the state")
		}
	})

	t.Run("absent lineage without committed record", func(t *testing.T) {
		_, err := abandonAuthorized(t, ctx, repo, CompactAbandonRequest{
			LineageID: "abandon-never-existed", ExpectedRevision: "r", Reason: "retire ghost", Actor: "maintainer@example.com",
		})
		if err == nil || !strings.Contains(err.Error(), "no committed abandonment record matches") {
			t.Fatalf("error = %v, want no committed record match", err)
		}
	})
}

// capturedReviewerFixtureRecord submits the fixture's prepared reviewer result
// and returns the reloaded record.
func capturedReviewerFixtureRecord(t *testing.T, lineage string) (compactReviewerCaptureFixture, CompactRecord) {
	t.Helper()
	fixture := newCompactReviewerCaptureFixture(t, lineage)
	if _, err := fixture.store.CaptureAdmittedReviewerResult(context.Background(), fixture.request); err != nil {
		t.Fatal(err)
	}
	record, err := fixture.store.Load()
	if err != nil {
		t.Fatal(err)
	}
	return fixture, record
}

func TestAbandonBindsActualAdmittedReviewerResult(t *testing.T) {
	ctx := context.Background()
	fixture, record := capturedReviewerFixtureRecord(t, "abandon-admitted-result")
	summary, err := compactDiscardedWorkSummary(ctx, fixture.store, record)
	if err != nil {
		t.Fatal(err)
	}
	committed, err := abandonAuthorized(t, ctx, fixture.store.repo, abandonFixtureRequest(record, summary))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"00-" + LensReliability}
	if committed.Abandonment == nil || !reflect.DeepEqual(committed.Abandonment.DiscardedWork.CapturedLensResults, want) {
		t.Fatalf("abandonment proof = %+v, want captured %v", committed.Abandonment, want)
	}
}

func TestAbandonSummaryDerivesOnlyFromAdmittedValues(t *testing.T) {
	fixture, record := capturedReviewerFixtureRecord(t, "abandon-tampered-projections")
	baseline, err := compactDiscardedWorkSummary(t.Context(), fixture.store, record)
	if err != nil {
		t.Fatal(err)
	}
	again, err := compactDiscardedWorkSummary(t.Context(), fixture.store, record)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(baseline, again) {
		t.Fatalf("summary not stable: %+v then %+v", baseline, again)
	}
}

func TestAbandonSummaryDegradesOnMalformedAdmittedEvidence(t *testing.T) {
	fixture, record := capturedReviewerFixtureRecord(t, "abandon-malformed-admitted")
	tampered := record
	tampered.State.AdmittedRoleResults = cloneCompactAdmittedRoleResults(record.State.AdmittedRoleResults)
	tampered.State.AdmittedRoleResults[0].Value = json.RawMessage(`{"malformed":`)
	if _, err := compactDiscardedWorkSummary(t.Context(), fixture.store, tampered); err == nil {
		t.Fatal("malformed admitted value produced a summary")
	}
	work, err := compactAbandonDiscardedWork(t.Context(), fixture.store, tampered)
	if err != nil {
		t.Fatal(err)
	}
	if !work.Unverifiable {
		t.Fatalf("discarded work = %+v, want unverifiable", work)
	}
}

func TestAbandonCrashBeforeResidueRenameRetries(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "tracked.txt", "base\ninterrupted change\n")
	record, store := pristineReviewingFixture(t, repo, "abandon-interrupted")
	request := abandonFixtureRequest(record)

	original := reclaimQuarantineResidue
	t.Cleanup(func() { reclaimQuarantineResidue = original })
	reclaimQuarantineResidue = func(string, string) error { return errors.New("simulated crash before residue rename") }

	prepared, err := abandonAuthorized(t, ctx, repo, request)
	if err == nil {
		t.Fatal("simulated crash did not surface")
	}
	if prepared.Status != CompactReclaimPrepared || prepared.QuarantinePath == "" || prepared.Abandonment == nil {
		t.Fatalf("interrupted result = %+v, want a prepared record with proof", prepared.CompactReclaimRecord)
	}
	if _, err := os.Stat(store.StatePath()); err != nil {
		t.Fatalf("state left the entry before the rename: %v", err)
	}

	reclaimQuarantineResidue = original
	committed, err := abandonAuthorized(t, ctx, repo, request)
	if err != nil {
		t.Fatal(err)
	}
	if committed.Status != CompactReclaimCommitted || committed.QuarantinePath == prepared.QuarantinePath {
		t.Fatalf("retry = %+v, want a new committed quarantine", committed.CompactReclaimRecord)
	}
	requireAbandonPathGone(t, store.Dir)
}

func TestAbandonCommittedRewriteFailureRefusesReplay(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	root := abandonTestRoot(t, repo)
	writeSnapshotFile(t, repo, "tracked.txt", "base\ncommit rewrite change\n")
	record, store := pristineReviewingFixture(t, repo, "abandon-commit-rewrite")
	pristine := readAbandonTestFile(t, store.StatePath())
	request := authorizeAbandon(t, ctx, repo, abandonFixtureRequest(record))

	original := persistReclaimRecord
	t.Cleanup(func() { persistReclaimRecord = original })
	persistReclaimRecord = func(reclaim CompactReclaimRecord) error {
		if reclaim.Status == CompactReclaimCommitted {
			return errors.New("simulated crash before committed rewrite")
		}
		return original(reclaim)
	}

	prepared, err := abandonAuthorized(t, ctx, repo, request)
	if err == nil {
		t.Fatal("simulated crash did not surface")
	}
	if prepared.Status != CompactReclaimPrepared || prepared.QuarantinePath == "" || prepared.Abandonment == nil {
		t.Fatalf("interrupted result = %+v, want a prepared record with proof", prepared.CompactReclaimRecord)
	}
	if !strings.Contains(err.Error(), prepared.QuarantinePath) {
		t.Fatalf("error %q does not name the quarantine %s", err, prepared.QuarantinePath)
	}
	requireAbandonPathGone(t, store.Dir)
	requireResidueBytes(t, prepared.QuarantinePath, pristine)
	var persisted CompactReclaimRecord
	if err := json.Unmarshal(readAbandonTestFile(t, filepath.Join(prepared.QuarantinePath, "reclaim-record.json")), &persisted); err != nil {
		t.Fatal(err)
	}
	if persisted.Status != CompactReclaimPrepared || persisted.Abandonment == nil {
		t.Fatalf("persisted reclaim record = %+v, want prepared with proof", persisted)
	}

	persistReclaimRecord = original
	_, err = abandonAuthorized(t, ctx, repo, request)
	if err == nil || !strings.Contains(err.Error(), "no committed abandonment record matches") ||
		!strings.Contains(err.Error(), filepath.Join(root, "quarantine")) {
		t.Fatalf("replay error = %v, want a refusal naming the quarantine", err)
	}
}

func TestAbandonQuarantinesCorruptedNonPristineInvalidatedRecord(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "tracked.txt", "base\none\ntwo\nthree\nfour\n")
	state, store := startReviewingCompactAuthority(t, repo, newCompactTestState(t, repo, "abandon-corrupted-invalidated"))
	captureCompactLens(t, store, state, 0)
	record, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	record.State.State = StateInvalidated
	record.State.InvalidationReason = "hand-crafted corruption"
	statePayload, err := json.Marshal(record.State)
	if err != nil {
		t.Fatal(err)
	}
	record.Revision = compactStateRevision(statePayload)
	payload, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	payload = append(payload, '\n')
	if err := os.WriteFile(store.StatePath(), payload, 0o644); err != nil {
		t.Fatal(err)
	}

	committed, err := abandonAuthorized(t, ctx, repo, abandonFixtureRequest(record))
	if err != nil {
		t.Fatal(err)
	}
	if committed.Status != CompactReclaimCommitted {
		t.Fatalf("status = %q", committed.Status)
	}
	proof := committed.Abandonment
	if proof == nil || !proof.DiscardedWork.Unverifiable || proof.Revision != compactAbandonUnavailable || proof.SnapshotIdentity != compactAbandonUnavailable {
		t.Fatalf("abandonment proof = %+v, want unverifiable and unavailable", proof)
	}
	requireResidueBytes(t, committed.QuarantinePath, payload)
	requireAbandonPathGone(t, store.Dir)
}

func TestAbandonCascadesToRecoverySuccessors(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	_, unrelatedStore := approvedCompactFixture(t, repo, "abandon-cascade-unrelated")
	chain := recoveryChainFixture(t, repo, "abandon-cascade", 3)
	unrelatedBefore := readAbandonTestFile(t, unrelatedStore.StatePath())

	cascadeRequest := authorizeAbandon(t, ctx, repo, abandonFixtureRequest(chain[1]))
	committed, err := AbandonCompactStore(ctx, repo, cascadeRequest)
	if err != nil {
		t.Fatal(err)
	}
	if committed.Status != CompactReclaimCommitted || committed.LineageID != chain[1].State.LineageID {
		t.Fatalf("record = %+v, want committed for %s", committed.CompactReclaimRecord, chain[1].State.LineageID)
	}
	if len(committed.Cascaded) != 1 {
		t.Fatalf("cascaded %d records, want 1", len(committed.Cascaded))
	}
	cascaded := committed.Cascaded[0]
	if cascaded.LineageID != chain[2].State.LineageID || cascaded.Status != CompactReclaimCommitted ||
		cascaded.Abandonment == nil || cascaded.Abandonment.Revision != chain[2].Revision {
		t.Fatalf("cascaded record = %+v", cascaded)
	}
	if !abandonEntryAbsent(t, repo, chain[1].State.LineageID) || !abandonEntryAbsent(t, repo, chain[2].State.LineageID) {
		t.Fatal("abandoned lineage or its successor is still present")
	}
	if abandonEntryAbsent(t, repo, chain[0].State.LineageID) {
		t.Fatal("cascade removed the predecessor")
	}
	if after := readAbandonTestFile(t, unrelatedStore.StatePath()); !bytes.Equal(after, unrelatedBefore) {
		t.Fatal("cascade changed the unrelated lineage")
	}
	scan, err := scanCompactAuthority(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	if violations, _ := compactAuthorityGraphViolations(scan.records); len(violations) != 0 {
		t.Fatalf("cascade left graph violations: %v", violations)
	}
	replayed, err := AbandonCompactStore(ctx, repo, cascadeRequest)
	if err != nil {
		t.Fatalf("replay: %v", err)
	}
	if replayed.QuarantinePath != committed.QuarantinePath {
		t.Fatalf("replay quarantine %q, want %q", replayed.QuarantinePath, committed.QuarantinePath)
	}
	root, err := abandonAuthorized(t, ctx, repo, abandonFixtureRequest(chain[0]))
	if err != nil {
		t.Fatal(err)
	}
	if len(root.Cascaded) != 0 {
		t.Fatalf("abandoning the remaining predecessor cascaded %d records", len(root.Cascaded))
	}
}

func TestAbandonQuarantinesUnreadableRecordUninterpreted(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	_, unrelatedStore := approvedCompactFixture(t, repo, "abandon-unreadable-unrelated")
	unrelatedBefore := readAbandonTestFile(t, unrelatedStore.StatePath())
	writeSnapshotFile(t, repo, "tracked.txt", "base\nunreadable change\n")
	_, store := pristineReviewingFixture(t, repo, "abandon-unreadable")
	truncated := truncateCompactStateFile(t, store)

	committed, err := abandonAuthorized(t, ctx, repo, operatorAbandonRequest("abandon-unreadable"))
	if err != nil {
		t.Fatal(err)
	}
	if committed.Status != CompactReclaimCommitted {
		t.Fatalf("status = %q", committed.Status)
	}
	proof := committed.Abandonment
	if proof == nil || !proof.DiscardedWork.Unverifiable || proof.Revision != compactAbandonUnavailable || proof.SnapshotIdentity != compactAbandonUnavailable {
		t.Fatalf("abandonment proof = %+v, want unverifiable and unavailable", proof)
	}
	requireResidueBytes(t, committed.QuarantinePath, truncated)
	if !abandonEntryAbsent(t, repo, "abandon-unreadable") {
		t.Fatal("unreadable entry is still present")
	}
	if after := readAbandonTestFile(t, unrelatedStore.StatePath()); !bytes.Equal(after, unrelatedBefore) {
		t.Fatal("abandonment changed the unrelated lineage")
	}
}

func TestAbandonAbsorbsInterruptedStartWithoutState(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	base := abandonTestRoot(t, repo)
	cases := map[string][]string{
		"abandon-start-empty":    nil,
		"abandon-start-residue":  {".atomic-9999", "review-receipt.json"},
		"abandon-start-other":    {"notes.txt"},
		"abandon-start-no-state": {"finalize-attempt-journal.json"},
	}
	for name, files := range cases {
		t.Run(name, func(t *testing.T) {
			entry := filepath.Join(base, "v2", name)
			if err := os.MkdirAll(entry, 0o755); err != nil {
				t.Fatal(err)
			}
			for _, file := range files {
				if err := os.WriteFile(filepath.Join(entry, file), []byte("partial\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			committed, err := abandonAuthorized(t, ctx, repo, operatorAbandonRequest(name))
			if err != nil {
				t.Fatal(err)
			}
			if committed.Status != CompactReclaimCommitted || len(committed.Residue) != len(files) {
				t.Fatalf("status %q residue %v, want committed with %d files", committed.Status, committed.Residue, len(files))
			}
			for _, file := range files {
				if _, err := os.Stat(filepath.Join(committed.QuarantinePath, "residue", file)); err != nil {
					t.Fatalf("residue %s missing: %v", file, err)
				}
			}
			requireAbandonPathGone(t, entry)
		})
	}
}

func TestAbandonLeavesLegacyV1TwinUntouched(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	base := abandonTestRoot(t, repo)
	writeSnapshotFile(t, repo, "tracked.txt", "base\ncollision change\n")
	_, store := pristineReviewingFixture(t, repo, "abandon-collision")
	legacy := filepath.Join(base, "v1", "abandon-collision", "HEAD")
	if err := os.MkdirAll(filepath.Dir(legacy), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy, []byte("legacy\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	committed, err := abandonAuthorized(t, ctx, repo, operatorAbandonRequest("abandon-collision"))
	if err != nil {
		t.Fatal(err)
	}
	if committed.SourcePath != store.Dir || len(committed.Cascaded) != 0 {
		t.Fatalf("source %q cascaded %d, want %q and none", committed.SourcePath, len(committed.Cascaded), store.Dir)
	}
	if got := readAbandonTestFile(t, legacy); string(got) != "legacy\n" {
		t.Fatalf("legacy v1 HEAD = %q", got)
	}
	if !abandonEntryAbsent(t, repo, "abandon-collision") {
		t.Fatal("v2 entry is still present")
	}
}

func TestAbandonFailsFastOnBusyLock(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	base := abandonTestRoot(t, repo)
	writeSnapshotFile(t, repo, "tracked.txt", "base\nlocked change\n")
	record, store := pristineReviewingFixture(t, repo, "abandon-locked")
	before := readAbandonTestFile(t, store.StatePath())

	holder, err := acquireStoreLock(filepath.Join(base, "v2", "LOCK"))
	if err != nil {
		t.Fatal(err)
	}
	_, abandonErr := abandonAuthorized(t, ctx, repo, abandonFixtureRequest(record))
	if err := holder.release(); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(abandonErr, ErrStoreLockContended) || !errors.Is(abandonErr, ErrConcurrentUpdate) {
		t.Fatalf("error = %v, want lock contention and concurrent update", abandonErr)
	}
	if after := readAbandonTestFile(t, store.StatePath()); !bytes.Equal(after, before) {
		t.Fatal("contended abandonment changed the state")
	}
	requireAbandonPathGone(t, filepath.Join(base, "quarantine"))
}

func TestAbandonResolvesSeveralStuckReviewingLineages(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	records := make([]CompactRecord, 0, 4)
	stores := make([]CompactStore, 0, 4)
	for index := 0; index < 4; index++ {
		writeSnapshotFile(t, repo, "tracked.txt", "base\nstuck change "+strings.Repeat("y", index+1)+"\n")
		record, store := pristineReviewingFixture(t, repo, "stuck-reviewing-"+string(rune('a'+index)))
		records = append(records, record)
		stores = append(stores, store)
		gitSnapshot(t, repo, "add", "-A")
		gitSnapshot(t, repo, "commit", "-m", "advance past stuck lineage")
	}
	for index, record := range records {
		later := map[int][]byte{}
		for next := index + 1; next < len(stores); next++ {
			later[next] = readAbandonTestFile(t, stores[next].StatePath())
		}
		committed, err := abandonAuthorized(t, ctx, repo, abandonFixtureRequest(record))
		if err != nil {
			t.Fatalf("%s: %v", record.State.LineageID, err)
		}
		if committed.Status != CompactReclaimCommitted || len(committed.Cascaded) != 0 {
			t.Fatalf("%s: status %q cascaded %d", record.State.LineageID, committed.Status, len(committed.Cascaded))
		}
		for next, want := range later {
			if got := readAbandonTestFile(t, stores[next].StatePath()); !bytes.Equal(got, want) {
				t.Fatalf("abandoning %s changed %s", record.State.LineageID, records[next].State.LineageID)
			}
		}
	}
	report, err := InventoryAuthority(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	if !report.Complete || !report.Authoritative || len(report.Entries) != 0 {
		t.Fatalf("inventory complete=%v authoritative=%v entries=%d, want complete authoritative and empty", report.Complete, report.Authoritative, len(report.Entries))
	}
	if _, err := createAtomicCompactAuthority(t, ctx, repo, newCompactTestState(t, repo, "stuck-fresh-start")); err != nil {
		t.Fatalf("fresh START: %v", err)
	}
}

func TestAbandonInspectionEligibleForEveryPresentEntry(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	approved, _ := approvedCompactFixture(t, repo, "abandon-eligible-approved")
	eligibility, err := InspectCompactPristineAbandonment(ctx, repo, approved.State.LineageID)
	if err != nil {
		t.Fatal(err)
	}
	if !eligibility.Eligible || eligibility.Revision != approved.Revision {
		t.Fatalf("approved eligibility = %+v, want eligible at %s", eligibility, approved.Revision)
	}
	absent, err := InspectCompactPristineAbandonment(ctx, repo, "abandon-eligible-absent")
	if err != nil {
		t.Fatal(err)
	}
	if absent.Eligible {
		t.Fatal("absent lineage reported eligible")
	}
	if err := os.MkdirAll(filepath.Join(abandonTestRoot(t, repo), "v2", "abandon-eligible-empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	empty, err := InspectCompactPristineAbandonment(ctx, repo, "abandon-eligible-empty")
	if err != nil {
		t.Fatal(err)
	}
	if !empty.Eligible {
		t.Fatal("empty entry reported ineligible")
	}
}
