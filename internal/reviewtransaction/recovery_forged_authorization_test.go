package reviewtransaction

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A recovery successor whose recorded authorization carries the schema prefix
// but binds other content is corruption (#2014). The product must still name
// a runnable abandon exit for it.

// forgedRecoveryPair writes an escalated predecessor and a started successor
// whose recovery authorization binds a reason other than the recorded one.
// The bytes are written directly because review recover and transport import
// both refuse this shape. mutate runs on the successor state before the
// final write. It returns the predecessor record, the successor record and
// the successor store.
func forgedRecoveryPair(t *testing.T, repo, suffix, target string, mutate ...func(*CompactState)) (CompactRecord, CompactRecord, CompactStore) {
	t.Helper()
	state := correctedCompactTestState(t, repo, "forged-predecessor-"+suffix)
	state.State = StateEscalated
	predecessorStore, err := CompactAuthoritativeStore(t.Context(), repo, state.LineageID)
	if err != nil {
		t.Fatalf("open predecessor store: %v", err)
	}
	predecessor := writeCompactFixtureRecord(t, predecessorStore, state)

	writeSnapshotFile(t, repo, "tracked.txt", target)
	successorState := newCompactTestState(t, repo, "forged-successor-"+suffix)
	successorState.Generation = state.Generation + 1
	successorStore, err := CompactAuthoritativeStore(t.Context(), repo, successorState.LineageID)
	if err != nil {
		t.Fatalf("open successor store: %v", err)
	}
	successorState, _ = startReviewingCompactFixture(t, repo, successorState)

	const actor = "maintainer@example.com"
	successorState.Recovery = &CompactRecoveryProvenance{
		PredecessorLineageID: state.LineageID,
		PredecessorRevision:  predecessor.Revision,
		Disposition:          RecoveryEscalated,
		Reason:               "retry terminal validator",
		Actor:                actor,
		RecoveredAt:          time.Date(2026, 7, 24, 12, 0, 0, 0, time.UTC),
		// The binding names a different reason than the one recorded above.
		MaintainerAuthorization: compactRecoveryAuthorizationBinding(state.LineageID, predecessor.Revision,
			successorState.InitialSnapshot.Identity, actor, "retry terminal validator after the incident review"),
	}
	for _, change := range mutate {
		change(&successorState)
	}
	successor := writeCompactFixtureRecord(t, successorStore, successorState)
	return predecessor, successor, successorStore
}

func readForgedState(t *testing.T, store CompactStore) []byte {
	t.Helper()
	data, err := os.ReadFile(store.StatePath())
	if err != nil {
		t.Fatalf("read %s: %v", store.StatePath(), err)
	}
	return data
}

func TestRecoveryForgedAuthorizationOnNonTerminalSuccessorHasAbandonExit(t *testing.T) {
	repo := initSnapshotRepo(t)
	ctx := t.Context()
	captureAndComplete := func(state *CompactState) {
		store, err := CompactAuthoritativeStore(t.Context(), repo, state.LineageID)
		if err != nil {
			t.Fatalf("open successor store: %v", err)
		}
		for order := range state.SelectedLenses {
			captureCompactLens(t, store, *state, order)
		}
		loaded, err := store.Load()
		if err != nil {
			t.Fatalf("load captured successor: %v", err)
		}
		recovery := state.Recovery
		*state = loaded.State
		state.Recovery = recovery
		view, err := state.CompactReviewView()
		if err != nil {
			t.Fatalf("review view: %v", err)
		}
		if err := state.CompleteReview(CompactReviewInput{LensResults: view.LensResults, RefuterOutcomes: view.RefuterOutcomes}); err != nil {
			t.Fatalf("complete review: %v", err)
		}
	}
	_, successor, successorStore := forgedRecoveryPair(t, repo, "captured", "forged captured target\n", captureAndComplete)
	persisted := readForgedState(t, successorStore)

	report, err := InspectCompactRecoveryEdges(ctx, repo)
	if err != nil {
		t.Fatalf("inspect: %v", err)
	}
	if len(report.Edges) != 1 || !strings.Contains(report.Edges[0].NonReconcilableReason, "corruption") {
		t.Fatalf("edges = %#v", report.Edges)
	}
	exits, err := SanctionedCompactRecoveryExits(ctx, repo, report)
	if err != nil {
		t.Fatalf("sanctioned exits: %v", err)
	}
	if len(exits) != 1 || exits[0].Operation != CompactRecoveryEdgeExitAbandon || exits[0].Blocked != "" {
		t.Fatalf("exits = %#v", exits)
	}
	eligibility, err := InspectCompactPristineAbandonment(ctx, repo, successor.State.LineageID)
	if err != nil {
		t.Fatalf("inspect abandonment: %v", err)
	}
	if !eligibility.Eligible {
		t.Fatal("forged successor is not eligible for abandonment")
	}
	if !bytes.Equal(readForgedState(t, successorStore), persisted) {
		t.Fatal("inspection changed the successor bytes")
	}
}

func TestRecoveryForgedAuthorityRemovalRegressionStillRefuses(t *testing.T) {
	repo := initSnapshotRepo(t)
	predecessor, successor, _ := forgedRecoveryPair(t, repo, "regression", "forged regression target\n")
	records := map[string]CompactRecord{
		predecessor.State.LineageID: predecessor,
		successor.State.LineageID:   successor,
	}
	if violations, _ := compactAuthorityGraphViolations(records); len(violations) == 0 {
		t.Fatal("forged graph reports no violation")
	}
	if err := compactAuthorityRemovalRegression(records, compactRecordsWithout(records, successor.State.LineageID)); err != nil {
		t.Fatalf("dropping the defective successor was refused: %v", err)
	}
	err := compactAuthorityRemovalRegression(records, compactRecordsWithout(records, predecessor.State.LineageID))
	if err == nil {
		t.Fatal("dropping the predecessor was allowed")
	}
	for _, want := range []string{"would introduce a new authority graph defect", "dangling predecessor"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q does not mention %q", err, want)
		}
	}
}

func TestRecoveryForgedAuthorizationDeadEndHasRunnableExit(t *testing.T) {
	repo := initSnapshotRepo(t)
	ctx := t.Context()
	type forgedPair struct {
		predecessor, successor CompactRecord
		store                  CompactStore
		bytes                  []byte
	}
	var pairs []forgedPair
	for _, name := range []string{"alpha", "bravo"} {
		predecessor, successor, store := forgedRecoveryPair(t, repo, name, "forged "+name+" target\n")
		pairs = append(pairs, forgedPair{predecessor, successor, store, nil})
	}
	for i := range pairs {
		pairs[i].bytes = readForgedState(t, pairs[i].store)
	}

	inventory, err := InventoryAuthority(ctx, repo)
	if err != nil {
		t.Fatalf("inventory: %v", err)
	}
	for _, pair := range pairs {
		if !hasAuthorityInventoryStatus(inventory.Entries, pair.successor.State.LineageID, AuthorityStatusInvalid) {
			t.Fatalf("%s is not inventoried as invalid", pair.successor.State.LineageID)
		}
	}

	report, err := InspectCompactRecoveryEdges(ctx, repo)
	if err != nil {
		t.Fatalf("inspect: %v", err)
	}
	if report.Valid || report.Totals.InvalidEdges != 2 {
		t.Fatalf("report valid=%v invalid edges=%d", report.Valid, report.Totals.InvalidEdges)
	}
	for _, edge := range report.Edges {
		if !strings.Contains(edge.NonReconcilableReason, "corruption") {
			t.Fatalf("edge %s reason = %q", edge.SuccessorLineageID, edge.NonReconcilableReason)
		}
	}
	exits, err := SanctionedCompactRecoveryExits(ctx, repo, report)
	if err != nil {
		t.Fatalf("sanctioned exits: %v", err)
	}
	if len(exits) != 2 {
		t.Fatalf("exits = %#v", exits)
	}
	for _, exit := range exits {
		if exit.Operation != "review abandon" || exit.Blocked != "" {
			t.Fatalf("exit = %#v", exit)
		}
	}

	for _, pair := range pairs {
		lineage := pair.successor.State.LineageID
		eligibility, err := InspectCompactPristineAbandonment(ctx, repo, lineage)
		if err != nil || !eligibility.Eligible {
			t.Fatalf("%s eligibility = %+v, err %v", lineage, eligibility, err)
		}
		result, err := abandonAuthorized(t, ctx, repo, CompactAbandonRequest{
			LineageID: lineage,
			Reason:    CompactAbandonReasonOperatorDisposition,
			Actor:     "maintainer@example.com",
		})
		if err != nil {
			t.Fatalf("abandon %s: %v", lineage, err)
		}
		if result.Status != CompactReclaimCommitted {
			t.Fatalf("abandon %s status = %q", lineage, result.Status)
		}
		residue, err := os.ReadFile(filepath.Join(result.QuarantinePath, "residue", compactStateFileName))
		if err != nil {
			t.Fatalf("read residue of %s: %v", lineage, err)
		}
		if !bytes.Equal(residue, pair.bytes) {
			t.Fatalf("residue of %s differs from the original bytes", lineage)
		}
	}

	inventory, err = InventoryAuthority(ctx, repo)
	if err != nil {
		t.Fatalf("inventory after abandon: %v", err)
	}
	if !inventory.Complete || !inventory.Authoritative {
		t.Fatalf("inventory complete=%v authoritative=%v", inventory.Complete, inventory.Authoritative)
	}
	leaves, err := CompactAuthorityLeaves(ctx, repo)
	if err != nil {
		t.Fatalf("authority leaves: %v", err)
	}
	if len(leaves) != 2 {
		t.Fatalf("leaves = %d, want 2", len(leaves))
	}
	root := filepath.Dir(pairs[0].store.Dir)
	for _, pair := range pairs {
		if _, err := os.Stat(filepath.Join(root, pair.predecessor.State.LineageID)); err != nil {
			t.Fatalf("predecessor %s directory: %v", pair.predecessor.State.LineageID, err)
		}
	}
}
