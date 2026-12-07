package reviewtransaction

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

type reclaimPhaseHookFunc = func(ctx context.Context, phase string, record CompactReclaimRecord) error

// authorizeDispositionPlan derives a plan from repo and stamps the binding a
// maintainer would grant it.
func authorizeDispositionPlan(t *testing.T, repo, actor, reason string) AuthorityDispositionPlan {
	t.Helper()
	plan := deriveDispositionPlan(t, repo, actor, reason)
	plan.Authorization = authorityDispositionAuthorizationBinding(plan)
	return plan
}

// swapReclaimPhaseHook replaces compactReclaimPhaseHook with build(original).
// The original is restored on cleanup; the returned function restores it
// earlier, for tests that resume after an injected interruption.
func swapReclaimPhaseHook(t *testing.T, build func(original reclaimPhaseHookFunc) reclaimPhaseHookFunc) func() {
	t.Helper()
	original := compactReclaimPhaseHook
	compactReclaimPhaseHook = build(original)
	restore := func() { compactReclaimPhaseHook = original }
	t.Cleanup(restore)
	return restore
}

// injectReclaimFault makes the reclaim hook return a fresh error at phase for
// lineage (any lineage when empty). With once set, only the first match fails.
// Everything else is delegated to the original hook.
func injectReclaimFault(t *testing.T, phase, lineage string, once bool, message string) (error, func()) {
	t.Helper()
	injected := errors.New(message)
	fired := false
	restore := swapReclaimPhaseHook(t, func(original reclaimPhaseHookFunc) reclaimPhaseHookFunc {
		return func(ctx context.Context, gotPhase string, record CompactReclaimRecord) error {
			matches := gotPhase == phase && (lineage == "" || record.LineageID == lineage)
			if matches && !(once && fired) {
				fired = true
				return injected
			}
			return original(ctx, gotPhase, record)
		}
	})
	return injected, restore
}

// authorityBaseOfStore returns <base> for a store directory <base>/v2/<lineage>.
func authorityBaseOfStore(store CompactStore) string {
	return filepath.Dir(filepath.Dir(store.Dir))
}

func requirePathAbsent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("%s should not exist (Lstat err = %v)", path, err)
	}
}

func requirePathPresent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("%s should still exist: %v", path, err)
	}
}

func readFileBytes(t *testing.T, path string) []byte {
	t.Helper()
	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return payload
}

func requireRetainedGraphValid(t *testing.T, repo string) CompactRecoveryInspectionReport {
	t.Helper()
	report, err := InspectCompactRecoveryEdges(context.Background(), repo)
	if err != nil {
		t.Fatalf("inspect recovery edges: %v", err)
	}
	if !report.Complete || !report.Valid {
		t.Fatalf("retained graph not complete and valid: complete=%v valid=%v edges=%+v diagnostics=%+v",
			report.Complete, report.Valid, report.Edges, report.EntryDiagnostics)
	}
	return report
}

func TestAuthorityDispositionClosureAdmission(t *testing.T) {
	cases := []struct {
		name    string
		seeds   []string
		closure []string
		admit   bool
	}{
		{"N=1 admitted", []string{"seed"}, []string{"seed"}, true},
		{"N>=2 classified closure admitted when seed is last", []string{"seed"}, []string{"grandchild", "child", "seed"}, true},
		{"seed not last refuses (malformed/ambiguous shape)", []string{"seed"}, []string{"seed", "child", "grandchild"}, false},
		{"more than one seed refuses", []string{"seed-one", "seed-two"}, []string{"child", "seed-one"}, false},
		{"empty closure refuses", []string{"seed"}, []string{}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := admitClosureDisposition(AuthorityDispositionPlan{SeedSet: tc.seeds, Closure: tc.closure})
			if tc.admit && err != nil {
				t.Fatalf("admission refused: %v", err)
			}
			if !tc.admit && err == nil {
				t.Fatal("admission accepted a shape it must refuse")
			}
		})
	}
}

func TestAuthorityDispositionExecuteAdmitsSingleNodeClosure(t *testing.T) {
	repo := initSnapshotRepo(t)
	_, successor, successorStore := forgedRecoveryPair(t, repo, "admit", "admit target\n")
	plan := authorizeDispositionPlan(t, repo, dispositionTestActor, dispositionTestReason)

	record, err := executeAuthorityDisposition(context.Background(), repo, plan)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if record.Status != CompactReclaimCommitted {
		t.Fatalf("Status = %q, want %q", record.Status, CompactReclaimCommitted)
	}
	if record.LineageID != successor.State.LineageID {
		t.Fatalf("LineageID = %q, want %q", record.LineageID, successor.State.LineageID)
	}
	requirePathAbsent(t, successorStore.Dir)
}

func TestAuthorityDispositionClosureGitRepositorySelectionThreatMatrix(t *testing.T) {
	t.Run("relative --cwd binds and executes", func(t *testing.T) {
		repo := initSnapshotRepo(t)
		parent, base := filepath.Dir(repo), filepath.Base(repo)
		t.Chdir(parent)
		forgedRecoveryPair(t, repo, "relative-cwd", "relative cwd target\n")
		plan := authorizeDispositionPlan(t, base, dispositionTestActor, dispositionTestReason)
		if err := AdmitAuthorityDispositionClosure(plan); err != nil {
			t.Fatalf("admission: %v", err)
		}
		if _, err := executeAuthorityDisposition(context.Background(), base, plan); err != nil {
			t.Fatalf("execute with relative repo %q: %v", base, err)
		}
	})
	t.Run("absolute --cwd binds and executes", func(t *testing.T) {
		repo := initSnapshotRepo(t)
		if !filepath.IsAbs(repo) {
			t.Fatalf("initSnapshotRepo returned a relative path %q", repo)
		}
		forgedRecoveryPair(t, repo, "absolute-cwd", "absolute cwd target\n")
		plan := authorizeDispositionPlan(t, repo, dispositionTestActor, dispositionTestReason)
		if err := AdmitAuthorityDispositionClosure(plan); err != nil {
			t.Fatalf("admission: %v", err)
		}
		if _, err := executeAuthorityDisposition(context.Background(), repo, plan); err != nil {
			t.Fatalf("execute with absolute repo: %v", err)
		}
	})
	t.Run("foreign-repo --cwd refuses pre-lock without moving anything", func(t *testing.T) {
		repoA := initSnapshotRepo(t)
		_, _, successorStoreA := forgedRecoveryPair(t, repoA, "foreign-a", "foreign repo a target\n")
		plan := authorizeDispositionPlan(t, repoA, dispositionTestActor, dispositionTestReason)
		repoB := initSnapshotRepo(t)
		if err := AdmitAuthorityDispositionClosure(plan); err != nil {
			t.Fatalf("admission: %v", err)
		}
		_, err := executeAuthorityDisposition(context.Background(), repoB, plan)
		if err == nil || !strings.Contains(err.Error(), "different repository") {
			t.Fatalf("execute against a foreign repo: err = %v, want a different repository refusal", err)
		}
		requirePathPresent(t, successorStoreA.Dir)
	})
}

func TestAuthorityDispositionExecuteNoPredecessorPointerRewritten(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	predecessor, _, _ := forgedRecoveryPair(t, repo, "predecessor", "predecessor target\n")
	predecessorStore, err := CompactAuthoritativeStore(ctx, repo, predecessor.State.LineageID)
	if err != nil {
		t.Fatalf("open predecessor store: %v", err)
	}
	before := readFileBytes(t, predecessorStore.StatePath())
	plan := authorizeDispositionPlan(t, repo, dispositionTestActor, dispositionTestReason)
	if _, err := executeAuthorityDisposition(ctx, repo, plan); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if after := readFileBytes(t, predecessorStore.StatePath()); string(after) != string(before) {
		t.Fatal("disposition rewrote the predecessor's state bytes")
	}
}

func TestAuthorityDispositionExecuteLockAndCASReinspection(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	_, _, successorStore := forgedRecoveryPair(t, repo, "cas", "cas target\n")
	plan := authorizeDispositionPlan(t, repo, dispositionTestActor, dispositionTestReason)

	// Drift the inventory after derivation. The forged pair makes the graph
	// invalid, so a validating write would refuse; write the bytes directly.
	drift := newCompactTestState(t, repo, "cas-drift-unrelated")
	driftStore, err := CompactAuthoritativeStore(ctx, repo, drift.LineageID)
	if err != nil {
		t.Fatalf("open drift store: %v", err)
	}
	writeCompactFixtureRecord(t, driftStore, drift)

	before := readFileBytes(t, successorStore.StatePath())
	_, err = executeAuthorityDisposition(ctx, repo, plan)
	if !errors.Is(err, ErrConcurrentUpdate) {
		t.Fatalf("execute after drift: err = %v, want ErrConcurrentUpdate", err)
	}
	if after := readFileBytes(t, successorStore.StatePath()); string(after) != string(before) {
		t.Fatal("refused execution changed the successor's state bytes")
	}
	requirePathAbsent(t, filepath.Join(authorityBaseOfStore(successorStore), "quarantine"))
}

func TestAuthorityDispositionExecuteValidatesAuthorizationAgainstDigestBoundPlan(t *testing.T) {
	repo := initSnapshotRepo(t)
	_, _, successorStore := forgedRecoveryPair(t, repo, "authz", "authz target\n")
	plan := deriveDispositionPlan(t, repo, dispositionTestActor, dispositionTestReason)
	plan.Authorization = "sha256:forged-authorization-bound-to-a-different-plan-digest"
	if _, err := executeAuthorityDisposition(context.Background(), repo, plan); err == nil {
		t.Fatal("execution accepted a forged authorization")
	}
	requirePathPresent(t, successorStore.Dir)
}

func TestAuthorityDispositionExecuteQuarantineIsByteExact(t *testing.T) {
	repo := initSnapshotRepo(t)
	_, _, successorStore := forgedRecoveryPair(t, repo, "quarantine", "quarantine target\n")
	original := readFileBytes(t, successorStore.StatePath())
	plan := authorizeDispositionPlan(t, repo, dispositionTestActor, dispositionTestReason)

	record, err := executeAuthorityDisposition(context.Background(), repo, plan)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	residue := readFileBytes(t, filepath.Join(record.QuarantinePath, "residue", compactStateFileName))
	if string(residue) != string(original) {
		t.Fatal("quarantined residue differs from the original state bytes")
	}
	if record.SourcePath != successorStore.Dir {
		t.Fatalf("SourcePath = %q, want %q", record.SourcePath, successorStore.Dir)
	}
	if len(record.Residue) == 0 {
		t.Fatal("record lists no residue")
	}
	proof := record.AuthorityDisposition
	if proof == nil {
		t.Fatal("record carries no authority disposition proof")
	}
	if proof.PlanDigest != plan.PlanDigest {
		t.Fatalf("proof PlanDigest = %q, want %q", proof.PlanDigest, plan.PlanDigest)
	}
	if !slices.Equal(proof.SeedSet, plan.SeedSet) {
		t.Fatalf("proof SeedSet = %v, want %v", proof.SeedSet, plan.SeedSet)
	}
}

func TestAuthorityDispositionExecuteRetainedGraphRevalidationBeforeSuccess(t *testing.T) {
	repo := initSnapshotRepo(t)
	forgedRecoveryPair(t, repo, "revalidate", "revalidate target\n")
	plan := authorizeDispositionPlan(t, repo, dispositionTestActor, dispositionTestReason)
	record, err := executeAuthorityDisposition(context.Background(), repo, plan)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	report := requireRetainedGraphValid(t, repo)
	for _, edge := range report.Edges {
		if edge.PredecessorLineageID == record.LineageID || edge.SuccessorLineageID == record.LineageID {
			t.Fatalf("retained edge %s -> %s still names the disposed lineage", edge.PredecessorLineageID, edge.SuccessorLineageID)
		}
	}
}

func TestAuthorityDispositionExecuteReplayConvergesWithoutDoubleMove(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	forgedRecoveryPair(t, repo, "replay", "replay target\n")
	plan := authorizeDispositionPlan(t, repo, dispositionTestActor, dispositionTestReason)

	first, err := executeAuthorityDisposition(ctx, repo, plan)
	if err != nil {
		t.Fatalf("first execute: %v", err)
	}
	quarantineRoot := filepath.Dir(first.QuarantinePath)
	countEntries := func() int {
		t.Helper()
		entries, err := os.ReadDir(quarantineRoot)
		if err != nil {
			t.Fatalf("read %s: %v", quarantineRoot, err)
		}
		return len(entries)
	}
	beforeReplay := countEntries()

	replayed, err := executeAuthorityDisposition(ctx, repo, plan)
	if err != nil {
		t.Fatalf("replay: %v", err)
	}
	if replayed.QuarantinePath != first.QuarantinePath {
		t.Fatalf("replay QuarantinePath = %q, want %q", replayed.QuarantinePath, first.QuarantinePath)
	}
	if replayed.Status != CompactReclaimCommitted {
		t.Fatalf("replay Status = %q, want %q", replayed.Status, CompactReclaimCommitted)
	}
	if after := countEntries(); after != beforeReplay {
		t.Fatalf("replay changed quarantine entry count from %d to %d", beforeReplay, after)
	}
}

func TestAuthorityDispositionExecuteCrashMidExecutionLeavesValidGraph(t *testing.T) {
	for _, phase := range []string{compactReclaimPhasePrepared, compactReclaimPhaseRenamed, compactReclaimPhaseCommitted} {
		t.Run(phase, func(t *testing.T) {
			ctx := context.Background()
			repo := initSnapshotRepo(t)
			forgedRecoveryPair(t, repo, "crash-"+phase, "crash target "+phase+"\n")
			plan := authorizeDispositionPlan(t, repo, dispositionTestActor, dispositionTestReason)

			injected, restore := injectReclaimFault(t, phase, "", true, "injected "+phase+" interruption")
			if _, err := executeAuthorityDisposition(ctx, repo, plan); !errors.Is(err, injected) {
				t.Fatalf("interrupted execute: err = %v, want the injected error", err)
			}
			if _, err := InventoryAuthority(ctx, repo); err != nil {
				t.Fatalf("inventory after interruption: %v", err)
			}

			restore()
			record, err := executeAuthorityDisposition(ctx, repo, plan)
			if err != nil {
				t.Fatalf("resumed execute: %v", err)
			}
			if record.Status != CompactReclaimCommitted {
				t.Fatalf("resumed Status = %q, want %q", record.Status, CompactReclaimCommitted)
			}
			requireRetainedGraphValid(t, repo)
		})
	}
}

func TestAuthorityDispositionExecuteConcurrentRefusesDuplicateMutation(t *testing.T) {
	repo := initSnapshotRepo(t)
	forgedRecoveryPair(t, repo, "concurrent", "concurrent target\n")
	plan := authorizeDispositionPlan(t, repo, dispositionTestActor, dispositionTestReason)

	release := make(chan struct{})
	holderEntered := make(chan struct{})
	var enterOnce sync.Once
	swapReclaimPhaseHook(t, func(original reclaimPhaseHookFunc) reclaimPhaseHookFunc {
		return func(ctx context.Context, phase string, record CompactReclaimRecord) error {
			if phase == compactReclaimPhasePrepared {
				enterOnce.Do(func() { close(holderEntered) })
				select {
				case <-release:
				case <-ctx.Done():
					return ctx.Err()
				}
			}
			return original(ctx, phase, record)
		}
	})
	releaseOnce := sync.OnceFunc(func() { close(release) })
	t.Cleanup(releaseOnce)

	holderResult := make(chan error, 1)
	go func() {
		_, err := executeAuthorityDisposition(context.Background(), repo, plan)
		holderResult <- err
	}()
	select {
	case <-holderEntered:
	case <-time.After(60 * time.Second):
		t.Fatal("holder never reached the prepared phase")
	}

	contenderCtx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	if _, err := executeAuthorityDisposition(contenderCtx, repo, plan); err == nil {
		t.Fatal("a concurrent duplicate execution succeeded while the holder ran")
	}

	releaseOnce()
	if err := <-holderResult; err != nil {
		t.Fatalf("holder execute: %v", err)
	}
}

func TestAuthorityDispositionExecuteUnknownMixedAmbiguousBlocksNoFallback(t *testing.T) {
	repo := initSnapshotRepo(t)
	_, _, alphaStore := forgedRecoveryPair(t, repo, "ambiguous-alpha", "ambiguous alpha target\n")
	plan := authorizeDispositionPlan(t, repo, dispositionTestActor, dispositionTestReason)
	forgedRecoveryPair(t, repo, "ambiguous-bravo", "ambiguous bravo target\n")

	_, err := executeAuthorityDisposition(context.Background(), repo, plan)
	if !errors.Is(err, errAuthorityDispositionPlanNotDerivable) && !errors.Is(err, ErrConcurrentUpdate) {
		t.Fatalf("execute over a reclassified graph: err = %v, want not-derivable or ErrConcurrentUpdate", err)
	}
	requirePathPresent(t, alphaStore.Dir)
	requirePathAbsent(t, filepath.Join(authorityBaseOfStore(alphaStore), "quarantine"))
}

func TestAuthorityDispositionExecuteRefusalNamesDiagnosisAndEscalationArtifact(t *testing.T) {
	plan := AuthorityDispositionPlan{
		Schema:                     AuthorityDispositionPlanSchema,
		RepositoryBinding:          "binding",
		AuthorityInventoryRevision: "rev",
		AnomalyClass:               compactContentMismatchedRecoveryAuthorizationClass,
		SeedSet:                    []string{"seed"},
		Closure:                    []string{"seed", "descendant-one", "descendant-two"},
		ExpectedRevisions:          map[string]string{"seed": "rev-seed", "descendant-one": "rev-one", "descendant-two": "rev-two"},
		Actor:                      dispositionTestActor,
		Reason:                     "multi-lineage escalation",
	}
	digest, err := authorityDispositionPlanDigest(plan)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	plan.PlanDigest = digest
	plan.Authorization = authorityDispositionAuthorizationBinding(plan)

	_, err = executeAuthorityDisposition(context.Background(), "/nonexistent-repo-never-touched", plan)
	if err == nil {
		t.Fatal("a seed-first multi-node closure was admitted")
	}
	message := err.Error()
	if !strings.Contains(message, "#1656") {
		t.Fatalf("refusal %q does not name #1656", message)
	}
	for _, promise := range []string{"will ship", "will land", "scheduled for", "delivery date", "committed for"} {
		if strings.Contains(message, promise) {
			t.Fatalf("refusal %q commits to a date with %q", message, promise)
		}
	}
}

func TestAuthorityDispositionExecuteRefusalNeverBlocksElsewhere(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	forgedRecoveryPair(t, repo, "unauthorized", "unauthorized target\n")
	plan := deriveDispositionPlan(t, repo, dispositionTestActor, dispositionTestReason)
	if _, err := executeAuthorityDisposition(ctx, repo, plan); err == nil {
		t.Fatal("an unauthorized plan executed")
	}

	unrelatedRepo := initSnapshotRepo(t)
	state := newCompactTestState(t, unrelatedRepo, "unrelated-candidate")
	if _, err := createAtomicCompactAuthority(t, ctx, unrelatedRepo, state); err != nil {
		t.Fatalf("atomic start in an unrelated repo after a refusal: %v", err)
	}
}
