package reviewtransaction

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const dispositionClosureReason = "quarantine forged recovery authorization closure"

// openAuthoritativeStore opens the authoritative store of lineage in repo.
func openAuthoritativeStore(t *testing.T, repo, lineage string) CompactStore {
	t.Helper()
	store, err := CompactAuthoritativeStore(context.Background(), repo, lineage)
	if err != nil {
		t.Fatalf("open authoritative store %s: %v", lineage, err)
	}
	return store
}

// writeRawAuthority persists state straight to its authoritative store bytes,
// bypassing graph validation, and returns the written record.
func writeRawAuthority(t *testing.T, repo string, state CompactState) CompactRecord {
	t.Helper()
	return writeCompactFixtureRecord(t, openAuthoritativeStore(t, repo, state.LineageID), state)
}

// appendDescendantHop persists a legitimate escalated recovery successor of
// parent. The target changes and the generation grows so the new edge is a
// valid one; only the forged seed edge stays anomalous.
func appendDescendantHop(t *testing.T, repo string, parent CompactRecord, suffix string) CompactRecord {
	t.Helper()
	writeSnapshotFile(t, repo, "tracked.txt", "descendant target "+suffix+"\n")
	state := newCompactTestState(t, repo, "descendant-"+suffix)
	state.Generation = parent.State.Generation + 1
	parentLineage := parent.State.LineageID
	reason := "legitimate descendant of " + parentLineage
	state.Recovery = &CompactRecoveryProvenance{
		PredecessorLineageID: parentLineage,
		PredecessorRevision:  parent.Revision,
		Disposition:          RecoveryEscalated,
		Reason:               reason,
		Actor:                dispositionTestActor,
		RecoveredAt:          time.Date(2026, time.July, 27, 11, 0, 0, 0, time.UTC),
		MaintainerAuthorization: compactRecoveryAuthorizationBinding(
			parentLineage, parent.Revision, state.InitialSnapshot.Identity, dispositionTestActor, reason),
	}
	return writeRawAuthority(t, repo, state)
}

// buildTwoNodeClosure builds forged seed -> legitimate child and returns the
// authorized plan, whose closure is [child, seed].
func buildTwoNodeClosure(t *testing.T, repo, suffix string) (AuthorityDispositionPlan, CompactRecord) {
	t.Helper()
	_, seed, _ := forgedRecoveryPair(t, repo, suffix, "two-node closure target "+suffix+"\n")
	child := appendDescendantHop(t, repo, seed, suffix+"-child")
	plan := authorizeDispositionPlan(t, repo, dispositionTestActor, dispositionClosureReason)
	if len(plan.Closure) != 2 || plan.Closure[1] != seed.State.LineageID || plan.Closure[0] != child.State.LineageID {
		t.Fatalf("two-node closure = %v, want [%s %s]", plan.Closure, child.State.LineageID, seed.State.LineageID)
	}
	return plan, child
}

// buildThreeNodeClosure builds forged seed -> child -> grandchild and returns
// the authorized plan, whose closure is [grandchild, child, seed].
func buildThreeNodeClosure(t *testing.T, repo, suffix string) (AuthorityDispositionPlan, CompactRecord, CompactRecord) {
	t.Helper()
	_, seed, _ := forgedRecoveryPair(t, repo, suffix, "three-node closure target "+suffix+"\n")
	child := appendDescendantHop(t, repo, seed, suffix+"-child")
	grandchild := appendDescendantHop(t, repo, child, suffix+"-grandchild")
	plan := authorizeDispositionPlan(t, repo, dispositionTestActor, dispositionClosureReason)
	want := []string{grandchild.State.LineageID, child.State.LineageID, seed.State.LineageID}
	if !slices.Equal(plan.Closure, want) {
		t.Fatalf("three-node closure = %v, want %v", plan.Closure, want)
	}
	return plan, child, grandchild
}

func authorityBaseOfRepo(t *testing.T, repo string) string {
	t.Helper()
	base, _, err := reviewAuthorityRoot(context.Background(), repo)
	if err != nil {
		t.Fatalf("resolve authority root: %v", err)
	}
	return base
}

func TestAuthorityDispositionExecuteOrderedTransactionFollowsClosureOrder(t *testing.T) {
	repo := initSnapshotRepo(t)
	_, seed, _ := forgedRecoveryPair(t, repo, "order", "order target\n")
	child := appendDescendantHop(t, repo, seed, "order-child")
	grandchild := appendDescendantHop(t, repo, child, "order-grandchild")
	plan := authorizeDispositionPlan(t, repo, dispositionTestActor, "quarantine forged recovery authorization order")
	want := []string{grandchild.State.LineageID, child.State.LineageID, seed.State.LineageID}
	if !slices.Equal(plan.Closure, want) {
		t.Fatalf("Closure = %v, want %v", plan.Closure, want)
	}

	var prepared []string
	swapReclaimPhaseHook(t, func(original reclaimPhaseHookFunc) reclaimPhaseHookFunc {
		return func(ctx context.Context, phase string, record CompactReclaimRecord) error {
			if phase == compactReclaimPhasePrepared {
				prepared = append(prepared, record.LineageID)
			}
			return original(ctx, phase, record)
		}
	})
	if _, err := executeAuthorityDisposition(context.Background(), repo, plan); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !slices.Equal(prepared, want) {
		t.Fatalf("prepare order = %v, want %v", prepared, want)
	}
}

func TestAuthorityDispositionExecuteCASAllNRefusesNamingDriftedMember(t *testing.T) {
	repo := initSnapshotRepo(t)
	plan, child := buildTwoNodeClosure(t, repo, "cas")
	childLineage := child.State.LineageID
	childStore := openAuthoritativeStore(t, repo, childLineage)
	before := readFileBytes(t, childStore.StatePath())

	// Neither the authorization binding nor the cached digest covers this
	// map entry once the plan is stamped, so only the per-member CAS sees it.
	plan.ExpectedRevisions[childLineage] = "sha256:stale-drifted-revision-for-the-descendant"

	_, err := executeAuthorityDisposition(context.Background(), repo, plan)
	if !errors.Is(err, ErrConcurrentUpdate) {
		t.Fatalf("execute with a drifted member: err = %v, want ErrConcurrentUpdate", err)
	}
	if !strings.Contains(err.Error(), childLineage) {
		t.Fatalf("refusal %q does not name drifted member %s", err, childLineage)
	}
	if after := readFileBytes(t, childStore.StatePath()); string(after) != string(before) {
		t.Fatal("refused execution changed the child's state bytes")
	}
	requirePathAbsent(t, filepath.Join(authorityBaseOfRepo(t, repo), "quarantine"))
}

func TestAuthorityDispositionExecuteCrashAfterNMinus1LeavesOnlySeedUnmoved(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	plan, child := buildTwoNodeClosure(t, repo, "crash")
	childLineage := child.State.LineageID
	childStore := openAuthoritativeStore(t, repo, childLineage)
	seedStore := openAuthoritativeStore(t, repo, plan.Closure[len(plan.Closure)-1])

	injected, _ := injectReclaimFault(t, compactReclaimPhaseCommitted, childLineage, false,
		"injected crash after descendant commits, before seed starts")
	if _, err := executeAuthorityDisposition(ctx, repo, plan); !errors.Is(err, injected) {
		t.Fatalf("execute: err = %v, want the injected error", err)
	}
	requirePathAbsent(t, childStore.Dir)
	requirePathPresent(t, seedStore.Dir)

	report, err := InspectCompactRecoveryEdges(ctx, repo)
	if err != nil {
		t.Fatalf("inspect recovery edges: %v", err)
	}
	if !report.Complete {
		t.Fatal("inspection is incomplete after the descendant committed")
	}
	if report.Totals.EntryDiagnostics != 0 {
		t.Fatalf("inspection reports %d entry diagnostics: %+v", report.Totals.EntryDiagnostics, report.EntryDiagnostics)
	}
	// Valid is not asserted: the seed's forged edge stays invalid until the
	// seed itself commits.
	for _, edge := range report.Edges {
		if edge.PredecessorLineageID == childLineage || edge.SuccessorLineageID == childLineage {
			t.Fatalf("edge %s -> %s still names the committed descendant", edge.PredecessorLineageID, edge.SuccessorLineageID)
		}
	}
}

func TestAuthorityDispositionExecutePartialClosureReportsNoSuccess(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	plan, child := buildTwoNodeClosure(t, repo, "partial")
	childLineage := child.State.LineageID
	seedLineage := plan.Closure[len(plan.Closure)-1]

	injected, _ := injectReclaimFault(t, compactReclaimPhaseCommitted, childLineage, false, "injected partial-closure interruption")
	record, err := executeAuthorityDisposition(ctx, repo, plan)
	if !errors.Is(err, injected) {
		t.Fatalf("execute: err = %v, want the injected error", err)
	}
	if record.Status == CompactReclaimCommitted && record.LineageID == seedLineage {
		t.Fatal("a partial closure reported a committed seed")
	}

	quarantineRoot := filepath.Join(authorityBaseOfRepo(t, repo), "quarantine")
	entries, err := os.ReadDir(quarantineRoot)
	if err != nil {
		t.Fatalf("read %s: %v", quarantineRoot, err)
	}
	childCommitted := false
	for _, entry := range entries {
		dir := filepath.Join(quarantineRoot, entry.Name())
		requirePathAbsent(t, filepath.Join(dir, "closure-manifest.json"))
		if !strings.HasPrefix(entry.Name(), childLineage+"-") {
			continue
		}
		reclaim := readFileBytes(t, filepath.Join(dir, "reclaim-record.json"))
		if strings.Contains(string(reclaim), `"status": "committed"`) {
			childCommitted = true
		}
	}
	if !childCommitted {
		t.Fatal("no quarantine entry of the child shows a committed reclaim record")
	}
}

func TestAuthorityDispositionClosureManifestWrittenInSeedQuarantineDir(t *testing.T) {
	repo := initSnapshotRepo(t)
	plan, _ := buildTwoNodeClosure(t, repo, "manifest")
	record, err := executeAuthorityDisposition(context.Background(), repo, plan)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if seed := plan.Closure[len(plan.Closure)-1]; record.LineageID != seed {
		t.Fatalf("record LineageID = %q, want seed %q", record.LineageID, seed)
	}

	var manifest AuthorityDispositionClosureManifest
	payload := readFileBytes(t, filepath.Join(record.QuarantinePath, "closure-manifest.json"))
	if err := json.Unmarshal(payload, &manifest); err != nil {
		t.Fatalf("decode closure manifest: %v", err)
	}
	if manifest.Schema != AuthorityDispositionClosureManifestSchema {
		t.Errorf("Schema = %q, want %q", manifest.Schema, AuthorityDispositionClosureManifestSchema)
	}
	if manifest.PlanDigest != plan.PlanDigest {
		t.Errorf("PlanDigest = %q, want %q", manifest.PlanDigest, plan.PlanDigest)
	}
	if manifest.AnomalyClass != plan.AnomalyClass {
		t.Errorf("AnomalyClass = %q, want %q", manifest.AnomalyClass, plan.AnomalyClass)
	}
	if !slices.Equal(manifest.OrderedClosure, plan.Closure) {
		t.Errorf("OrderedClosure = %v, want %v", manifest.OrderedClosure, plan.Closure)
	}
	if !slices.Equal(manifest.Disposed, plan.Closure) {
		t.Errorf("Disposed = %v, want %v", manifest.Disposed, plan.Closure)
	}
}

func TestReadBackAuthorityDispositionRefusesOnAnyClosureMemberReference(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	_, root, err := reviewAuthorityRoot(ctx, repo)
	if err != nil {
		t.Fatalf("resolve authority root: %v", err)
	}

	leftover := newCompactTestState(t, repo, "leftover-descendant")
	leftover.State = StateEscalated
	leftoverRecord := writeRawAuthority(t, repo, leftover)
	appendDescendantHop(t, repo, leftoverRecord, "leftover-downstream")

	record := CompactReclaimRecord{
		Schema:    CompactReclaimRecordSchema,
		Status:    CompactReclaimCommitted,
		LineageID: "seed-not-actually-present",
		AuthorityDisposition: &AuthorityDispositionProof{
			Schema:  AuthorityDispositionProofSchema,
			Closure: []string{"leftover-descendant", "seed-not-actually-present"},
		},
	}
	_, err = readBackAuthorityDisposition(ctx, root, record, nil)
	if err == nil || !strings.Contains(err.Error(), "leftover-descendant") {
		t.Fatalf("readback with a still-referenced member: err = %v, want a refusal naming leftover-descendant", err)
	}
}

func TestAuthorityDispositionExecuteUnrelatedLineageByteIdenticalAcrossClosure(t *testing.T) {
	repo := initSnapshotRepo(t)
	// Write the witness before the closure: the inventory revision covers
	// every record, so a later write would trip the staleness guard.
	witness := newCompactTestState(t, repo, "unrelated-witness-lineage")
	writeRawAuthority(t, repo, witness)
	witnessStore := openAuthoritativeStore(t, repo, witness.LineageID)
	before := readFileBytes(t, witnessStore.StatePath())

	plan, _ := buildTwoNodeClosure(t, repo, "witness")
	if _, err := executeAuthorityDisposition(context.Background(), repo, plan); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if after := readFileBytes(t, witnessStore.StatePath()); string(after) != string(before) {
		t.Fatal("closure disposition changed an unrelated lineage's bytes")
	}
}
