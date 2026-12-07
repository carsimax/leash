package reviewtransaction

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// inventoryTestRoot returns the review authority root of repo.
func inventoryTestRoot(t *testing.T, repo string) string {
	t.Helper()
	root, _, err := reviewAuthorityRoot(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// writeInventoryTestFile creates path's directory (0755) and writes content.
func writeInventoryTestFile(t *testing.T, path string, content []byte, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, content, mode); err != nil {
		t.Fatal(err)
	}
}

// startPlainInventoryLineage persists a plain START for lineage over the
// current worktree.
func startPlainInventoryLineage(t *testing.T, repo, lineage string) {
	t.Helper()
	state := newCompactTestState(t, repo, lineage)
	store, err := CompactAuthoritativeStore(context.Background(), repo, state.LineageID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Replace("", "review/start", state); err != nil {
		t.Fatal(err)
	}
}

func TestInventoryReportsActiveAndMalformedEntriesReadOnly(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	startPlainInventoryLineage(t, repo, "active-lineage")
	root := inventoryTestRoot(t, repo)
	writeInventoryTestFile(t, filepath.Join(root, "v2", "broken-lineage", compactStateFileName), []byte("{broken\n"), 0o644)
	before := authorityBytes(t, root)

	report, err := InventoryAuthority(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	if report.Schema != ReviewAuthorityStatusSchema {
		t.Fatalf("schema = %q", report.Schema)
	}
	if !hasAuthorityInventoryStatus(report.Entries, "active-lineage", AuthorityStatusActive) ||
		!hasAuthorityInventoryStatus(report.Entries, "broken-lineage", AuthorityStatusInvalid) {
		t.Fatalf("entries = %+v, want active-lineage active and broken-lineage invalid", report.Entries)
	}
	if after := authorityBytes(t, root); !reflect.DeepEqual(after, before) {
		t.Fatal("inventory changed authority bytes")
	}
}

func TestInventoryReportsResetResidueAndOwnedLock(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	root := inventoryTestRoot(t, repo)
	writeInventoryTestFile(t, filepath.Join(root, "v2", "reset-lineage", ".atomic-interrupted"), []byte("partial"), 0o600)
	lock, err := acquireStoreLock(filepath.Join(root, "v2", "LOCK"))
	if err != nil {
		t.Fatal(err)
	}
	defer lock.release()

	report, err := InventoryAuthority(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	if !hasAuthorityInventoryStatus(report.Entries, "reset-lineage", AuthorityStatusReset) {
		t.Fatalf("entries = %+v, want reset-lineage reset-in-progress", report.Entries)
	}
	if len(report.Locks) != 1 || report.Locks[0].Status != AuthorityLockOwned || report.Locks[0].Owner != nil {
		t.Fatalf("locks = %+v, want one owned lock without owner", report.Locks)
	}
}

func TestInventoryDistinguishesLockTruth(t *testing.T) {
	rows := []struct {
		name         string
		content      string
		hold         bool
		want         AuthorityLockStatus
		wantComplete bool
		wantProblem  bool
	}{
		{
			name:         "released metadata",
			content:      `{"schema":"lsh.review-store-lock/v1","owner_id":"released","pid":42,"host":"old-host","acquired_at":"2026-07-14T00:00:00Z"}` + "\n",
			want:         AuthorityLockReleased,
			wantComplete: true,
		},
		{name: "busy advisory lock", hold: true, want: AuthorityLockOwned, wantComplete: true},
		{name: "malformed metadata", content: "not-json\n", want: AuthorityLockAmbiguous, wantProblem: true},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			ctx := context.Background()
			repo := initSnapshotRepo(t)
			lockPath := filepath.Join(inventoryTestRoot(t, repo), "v2", "LOCK")
			if err := os.MkdirAll(filepath.Dir(lockPath), 0o755); err != nil {
				t.Fatal(err)
			}
			if row.content != "" || row.hold {
				if err := os.WriteFile(lockPath, []byte(row.content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			before, err := os.ReadFile(lockPath)
			if err != nil {
				t.Fatal(err)
			}
			var holder *storeLock
			if row.hold {
				holder, err = acquireStoreLock(lockPath)
				if err != nil {
					t.Fatal(err)
				}
				defer func() {
					if holder != nil {
						_ = holder.release()
					}
				}()
				if before, err = os.ReadFile(lockPath); err != nil {
					t.Fatal(err)
				}
			}

			report, err := InventoryAuthority(ctx, repo)
			if err != nil {
				t.Fatal(err)
			}
			if len(report.Locks) != 1 {
				t.Fatalf("locks = %+v, want one", report.Locks)
			}
			lock := report.Locks[0]
			if lock.Status != row.want || lock.Owner != nil || report.Complete != row.wantComplete || (lock.Problem != "") != row.wantProblem {
				t.Fatalf("lock %+v complete=%v, want status %q complete=%v problem=%v", lock, report.Complete, row.want, row.wantComplete, row.wantProblem)
			}
			// Read before releasing: release clears the owner payload.
			after, err := os.ReadFile(lockPath)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(after, before) {
				t.Fatalf("inventory changed the lock file: %q -> %q", before, after)
			}
			if holder != nil {
				if err := holder.release(); err != nil {
					t.Fatal(err)
				}
				holder = nil
			}
		})
	}
}

func TestInventoryLockProbeFailureIsAmbiguousAndReadOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "LOCK")
	content := []byte(`{"schema":"lsh.review-store-lock/v1","owner_id":"old","pid":42,"host":"old-host","acquired_at":"2026-07-14T00:00:00Z"}` + "\n")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	original := probeExistingStoreLock
	t.Cleanup(func() { probeExistingStoreLock = original })
	probeExistingStoreLock = func(*os.File) (bool, error) { return false, errors.New("probe unavailable") }

	evidence, exists := inventoryLock(AuthorityVersionCompact, "", path)
	if !exists || evidence.Status != AuthorityLockAmbiguous || evidence.Owner != nil ||
		!strings.Contains(evidence.Problem, "probe existing lock inode") {
		t.Fatalf("evidence = %+v exists=%v, want an ambiguous probe failure", evidence, exists)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after, content) {
		t.Fatal("probe failure changed the lock file")
	}
}

func TestInventoryRejectsAmbiguousLockEvidence(t *testing.T) {
	repo := initSnapshotRepo(t)
	writeInventoryTestFile(t, filepath.Join(inventoryTestRoot(t, repo), "v2", "LOCK"), []byte("not-json\n"), 0o600)
	report, err := InventoryAuthority(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	if report.Complete || report.Authoritative || report.Status != AuthorityStatusInvalid {
		t.Fatalf("report complete=%v authoritative=%v status=%q, want incomplete non-authoritative invalid", report.Complete, report.Authoritative, report.Status)
	}
	if len(report.Locks) != 1 || report.Locks[0].Status != AuthorityLockAmbiguous {
		t.Fatalf("locks = %+v, want one ambiguous lock", report.Locks)
	}
}

func TestInventoryReportsRecoveredSuccessorAndSupersededPredecessor(t *testing.T) {
	ctx := context.Background()
	repo, predecessor, store, record := correctionScopeRecoveryFixture(t, "recovery-predecessor")
	writeSnapshotFile(t, repo, "process_helper.go", "package processhelper\n")
	successor := newCompactTestStateWithIntended(t, repo, "recovery-successor", []string{"process_helper.go"})
	successor.Generation = predecessor.Generation + 1
	request := CompactRecoveryRequest{
		PredecessorLineageID:        predecessor.LineageID,
		ExpectedPredecessorRevision: record.Revision,
		Successor:                   successor,
		Disposition:                 RecoveryScopeChanged,
		Reason:                      "scope changed",
		Actor:                       "maintainer",
	}
	request.MaintainerAuthorization = recoveryAuthorizationFixture(request)
	recovered, err := RecoverCompactAuthority(ctx, repo, request)
	if err != nil {
		t.Fatal(err)
	}
	report, err := InventoryAuthority(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	if !report.Complete ||
		!hasAuthorityInventoryStatus(report.Entries, predecessor.LineageID, AuthorityStatusSuperseded) ||
		!hasAuthorityInventoryStatus(report.Entries, "recovery-successor", AuthorityStatusRecovered) {
		t.Fatalf("report complete=%v entries=%+v, want superseded predecessor and recovered successor", report.Complete, report.Entries)
	}

	// A generation gap breaks the edge without poisoning leaf enumeration.
	recovered.State.Generation++
	_, payload, err := makeCompactRecord(recovered.State)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(store.Dir), "recovery-successor", compactStateFileName), payload, 0o644); err != nil {
		t.Fatal(err)
	}
	leaves, err := CompactAuthorityLeaves(ctx, repo)
	if err != nil {
		t.Fatalf("leaf enumeration failed on a generation gap: %v", err)
	}
	leafLineages := map[string]bool{}
	for _, leaf := range leaves {
		leafLineages[leaf.lineageID] = true
	}
	if leafLineages["recovery-successor"] || !leafLineages[predecessor.LineageID] {
		t.Fatalf("leaves = %v, want the predecessor and not the gapped successor", leafLineages)
	}
	report, err = InventoryAuthority(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	if !hasAuthorityInventoryStatus(report.Entries, "recovery-successor", AuthorityStatusInvalid) ||
		hasAuthorityInventoryStatus(report.Entries, predecessor.LineageID, AuthorityStatusSuperseded) {
		t.Fatalf("entries = %+v, want an invalid successor and a predecessor no longer superseded", report.Entries)
	}
}

func TestInventoryReportsRecoveredEscalatedSuccessor(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	predecessor, _, record := escalatedCompactAuthorityFixture(t, repo, "escalated-recovery-predecessor")
	writeSnapshotFile(t, repo, "tracked.txt", "changed recovery target\n")
	successor := recoveredEvidenceSuccessor(t, repo, predecessor, "escalated-recovery-successor")
	const (
		actor  = "maintainer@example.com"
		reason = "recover escalated review"
	)
	_, err := RecoverCompactAuthority(ctx, repo, CompactRecoveryRequest{
		PredecessorLineageID:        predecessor.LineageID,
		ExpectedPredecessorRevision: record.Revision,
		Successor:                   successor,
		Disposition:                 RecoveryEscalated,
		Reason:                      reason,
		Actor:                       actor,
		MaintainerAuthorization: compactRecoveryAuthorizationBinding(
			predecessor.LineageID, record.Revision, successor.InitialSnapshot.Identity, actor, reason),
	})
	if err != nil {
		t.Fatal(err)
	}
	report, err := InventoryAuthority(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	if !report.Complete || !report.Authoritative ||
		!hasAuthorityInventoryStatus(report.Entries, predecessor.LineageID, AuthorityStatusSuperseded) ||
		!hasAuthorityInventoryStatus(report.Entries, successor.LineageID, AuthorityStatusRecovered) {
		t.Fatalf("report complete=%v authoritative=%v entries=%+v", report.Complete, report.Authoritative, report.Entries)
	}
}

func TestInventoryForLineageScopesAndRejectsSelectors(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	startPlainInventoryLineage(t, repo, "lineage-alpha")
	startPlainInventoryLineage(t, repo, "lineage-beta")

	report, err := InventoryAuthorityForLineage(ctx, repo, "lineage-alpha")
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Entries) != 1 || report.Entries[0].LineageID != "lineage-alpha" || report.Status != AuthorityStatusActive {
		t.Fatalf("scoped report status=%q entries=%+v", report.Status, report.Entries)
	}
	if _, err := InventoryAuthorityForLineage(ctx, repo, "lineage-nonexistent"); err == nil ||
		!strings.Contains(err.Error(), `contains no entries for lineage "lineage-nonexistent"`) {
		t.Fatalf("unknown lineage error = %v", err)
	}
	if _, err := InventoryAuthorityForLineage(ctx, repo, "invalid/lineage"); err == nil ||
		!strings.Contains(err.Error(), "canonical lowercase kebab-case identifier") {
		t.Fatalf("malformed selector error = %v", err)
	}
}
