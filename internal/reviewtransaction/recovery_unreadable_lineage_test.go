package reviewtransaction

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// A record written under the retired snapshot-identity formula cannot be
// read. Walks for other lineages (recovery, status, abandonment) must skip it,
// recovery of that lineage itself must still refuse, and any other semantic
// damage stays malformed (#2743, #2741, #2495).

// retiredSnapshotIdentityOracle recomputes the retired identity formula
// independently of production code.
func retiredSnapshotIdentityOracle(snapshot Snapshot) string {
	digest := sha256.New()
	field := func(value string) {
		digest.Write([]byte(strconv.Itoa(len(value))))
		digest.Write([]byte{0})
		digest.Write([]byte(value))
		digest.Write([]byte{0})
	}
	staged := snapshot.Projection == ProjectionStaged
	switch {
	case snapshot.Kind == TargetBaseWorkspaceOverlay:
		digest.Write([]byte("lsh.review-snapshot/base-workspace-overlay/v1\x00"))
	case staged:
		digest.Write([]byte("lsh.review-snapshot/v2\x00"))
	default:
		digest.Write([]byte("lsh.review-snapshot/v1\x00"))
	}
	field(string(snapshot.Kind))
	if staged {
		field(string(snapshot.Projection))
	}
	field(snapshot.BaseTree)
	field(snapshot.CandidateTree)
	field(snapshot.PathsDigest)
	field(snapshot.IntendedUntrackedProof)
	for _, path := range snapshot.IntendedUntracked {
		field(path)
	}
	for _, id := range snapshot.LedgerIDs {
		field(id)
	}
	return "sha256:" + hex.EncodeToString(digest.Sum(nil))
}

func mustLoadUnreadableFixture(t *testing.T, store CompactStore) CompactRecord {
	t.Helper()
	record, err := store.Load()
	if err != nil {
		t.Fatalf("load %s: %v", store.StatePath(), err)
	}
	return record
}

// outdateStoredSnapshotIdentities rewrites the record so both snapshots carry
// the retired identity under a checksum that is valid for the current record
// format, then requires the store to report an outdated identity.
func outdateStoredSnapshotIdentities(t *testing.T, store CompactStore) {
	t.Helper()
	record := mustLoadUnreadableFixture(t, store)
	original, err := os.ReadFile(store.StatePath())
	if err != nil {
		t.Fatalf("read state: %v", err)
	}
	working := string(original)
	for _, snapshot := range []*Snapshot{&record.State.InitialSnapshot, &record.State.CurrentSnapshot} {
		retired := retiredSnapshotIdentityOracle(*snapshot)
		if retired == snapshot.Identity {
			t.Fatal("retired identity equals the current one; the fixture would prove nothing")
		}
		working = strings.ReplaceAll(working, `"identity": "`+snapshot.Identity+`"`, `"identity": "`+retired+`"`)
		snapshot.Identity = retired
	}
	if working == string(original) {
		t.Fatal("fixture did not contain the expected snapshot identity markers")
	}
	_, payload, err := makeCompactRecord(record.State)
	if err != nil {
		t.Fatalf("make outdated record: %v", err)
	}
	if err := os.WriteFile(store.StatePath(), payload, 0o644); err != nil {
		t.Fatalf("write outdated record: %v", err)
	}

	_, err = store.Load()
	var semantic *CompactSemanticStateError
	if !errors.As(err, &semantic) {
		t.Fatalf("load error = %v, want *CompactSemanticStateError", err)
	}
	if !semantic.OutdatedIdentity || !strings.Contains(semantic.Problem, "identity does not match its metadata") {
		t.Fatalf("semantic error = %+v", semantic)
	}
}

// outdatedForeignLineage starts lineage over its own untracked file, removes
// that file so other snapshots do not see it, and outdates the record.
func outdatedForeignLineage(t *testing.T, repo, lineage string) {
	t.Helper()
	startReviewingFixtureLineage(t, repo, lineage, "foreign historical candidate\n")
	if err := os.Remove(filepath.Join(repo, lineage+".txt")); err != nil {
		t.Fatalf("remove foreign candidate: %v", err)
	}
	store, err := CompactAuthoritativeStore(t.Context(), repo, lineage)
	if err != nil {
		t.Fatalf("open foreign store: %v", err)
	}
	outdateStoredSnapshotIdentities(t, store)
}

// escalatedLowRiskPredecessor writes an escalated clean-repository state.
func escalatedLowRiskPredecessor(t *testing.T, repo, lineage string) (CompactState, CompactStore, CompactRecord) {
	t.Helper()
	predecessor := newCompactTestState(t, repo, lineage)
	predecessor.State = StateEscalated
	if err := predecessor.Validate(); err != nil {
		t.Fatalf("validate predecessor: %v", err)
	}
	store, err := CompactAuthoritativeStore(t.Context(), repo, lineage)
	if err != nil {
		t.Fatalf("open predecessor store: %v", err)
	}
	return predecessor, store, writeCompactFixtureRecord(t, store, predecessor)
}

func escalatedRecoveryRequest(t *testing.T, repo string, predecessor CompactState, record CompactRecord, successorLineage string) CompactRecoveryRequest {
	t.Helper()
	writeSnapshotFile(t, repo, "process_helper.go", "package processhelper\n")
	successor := newCompactTestStateWithIntended(t, repo, successorLineage, []string{"process_helper.go"})
	successor.Generation = predecessor.Generation + 1
	request := CompactRecoveryRequest{
		PredecessorLineageID:        predecessor.LineageID,
		ExpectedPredecessorRevision: record.Revision,
		Successor:                   successor,
		Disposition:                 RecoveryEscalated,
		Reason:                      "recover the escalated candidate with a process helper",
		Actor:                       "maintainer",
		RecoveredAt:                 time.Date(2026, 8, 8, 12, 0, 0, 0, time.UTC),
	}
	request.MaintainerAuthorization = recoveryAuthorizationFixture(request)
	return request
}

func TestRecoveryIgnoresUnreadableForeignLineage(t *testing.T) {
	repo := initSnapshotRepo(t)
	predecessor, _, record := escalatedLowRiskPredecessor(t, repo, "recover-scoped-predecessor")
	outdatedForeignLineage(t, repo, "recover-scoped-foreign")
	request := escalatedRecoveryRequest(t, repo, predecessor, record, "recover-scoped-successor")

	recovered, err := RecoverCompactAuthority(t.Context(), repo, request)
	if err != nil {
		t.Fatalf("recover: %v", err)
	}
	if recovered.State.Recovery == nil || recovered.State.Recovery.PredecessorLineageID != predecessor.LineageID {
		t.Fatalf("recovery provenance = %#v", recovered.State.Recovery)
	}
}

func TestRecoveryStillRefusesTheOutdatedLineageItself(t *testing.T) {
	repo := initSnapshotRepo(t)
	predecessor, store, record := escalatedLowRiskPredecessor(t, repo, "recover-outdated-predecessor")
	outdateStoredSnapshotIdentities(t, store)
	before, err := os.ReadFile(store.StatePath())
	if err != nil {
		t.Fatalf("read predecessor: %v", err)
	}
	request := escalatedRecoveryRequest(t, repo, predecessor, record, "recover-outdated-successor")

	if _, err := RecoverCompactAuthority(t.Context(), repo, request); err == nil {
		t.Fatal("recovery of an outdated predecessor was accepted")
	}
	after, err := os.ReadFile(store.StatePath())
	if err != nil {
		t.Fatalf("reread predecessor: %v", err)
	}
	if !bytes.Equal(after, before) {
		t.Fatal("refused recovery changed the predecessor bytes")
	}
	successorStore, err := CompactAuthoritativeStore(t.Context(), repo, request.Successor.LineageID)
	if err != nil {
		t.Fatalf("open successor store: %v", err)
	}
	if _, err := os.Stat(successorStore.StatePath()); !os.IsNotExist(err) {
		t.Fatalf("successor state exists or is unreadable: %v", err)
	}
}

func TestRecoveryTargetStatusStaysHealthyWithOutdatedHistoricalAuthority(t *testing.T) {
	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "tracked.txt", "base\nstatus target\n")
	record, _ := pristineReviewingFixture(t, repo, "status-scoped-reviewing")
	if record.State.State != StateReviewing {
		t.Fatalf("fixture state = %q", record.State.State)
	}
	outdatedForeignLineage(t, repo, "status-scoped-historical")

	status, err := AssessTargetStatus(t.Context(), repo, TargetStatusRequest{
		Target: Target{Kind: TargetCurrentChanges, IntendedUntracked: []string{}},
	})
	if err != nil {
		t.Fatalf("assess status: %v", err)
	}
	if status.Applicability == TargetApplicabilityCorrupted || status.Action == TargetStatusActionRepairAuthority {
		t.Fatalf("status = %q/%q", status.Applicability, status.Action)
	}
}

func TestRecoveryPristineAbandonmentIgnoresUnreadableForeignLineage(t *testing.T) {
	repo := initSnapshotRepo(t)
	ctx := t.Context()
	outdatedForeignLineage(t, repo, "abandon-scoped-foreign")
	writeSnapshotFile(t, repo, "tracked.txt", "base\naccidental change\n")
	record, _ := pristineReviewingFixture(t, repo, "abandon-scoped-pristine")
	lineage := record.State.LineageID

	eligibility, err := InspectCompactPristineAbandonment(ctx, repo, lineage)
	if err != nil {
		t.Fatalf("inspect abandonment: %v", err)
	}
	if !eligibility.Eligible || eligibility.Revision != record.Revision {
		t.Fatalf("eligibility = %+v", eligibility)
	}
	result, err := abandonAuthorized(t, ctx, repo, abandonFixtureRequest(record))
	if err != nil {
		t.Fatalf("abandon: %v", err)
	}
	if result.Status != CompactReclaimCommitted || result.LineageID != lineage {
		t.Fatalf("abandon result = %s/%s", result.Status, result.LineageID)
	}
}

func TestRecoveryInspectionKeepsGenuineSemanticDamageMalformed(t *testing.T) {
	repo := initSnapshotRepo(t)
	ctx := t.Context()
	startReviewingFixtureLineage(t, repo, "inspect-semantic-target", "target candidate\n")
	foreign := startReviewingFixtureLineage(t, repo, "inspect-semantic-damage", "damaged candidate\n")
	store, err := CompactAuthoritativeStore(ctx, repo, foreign)
	if err != nil {
		t.Fatalf("open damaged store: %v", err)
	}
	persistSemanticallyInvalidCompactState(t, store)

	report, err := InspectCompactRecoveryEdges(ctx, repo)
	if err != nil {
		t.Fatalf("inspect: %v", err)
	}
	if report.Totals.LoadedEntries != 1 {
		t.Fatalf("loaded entries = %d, want 1", report.Totals.LoadedEntries)
	}
	if len(report.EntryDiagnostics) != 1 {
		t.Fatalf("diagnostics = %#v", report.EntryDiagnostics)
	}
	if diagnostic := report.EntryDiagnostics[0]; diagnostic.LineageID != "inspect-semantic-damage" || diagnostic.Problem != "malformed_compact_state" {
		t.Fatalf("diagnostic = %#v", diagnostic)
	}
}
