package reviewtransaction

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Abandon cascades to successors, can be rerun after a failure in the middle
// of the cascade, and never touches ancestors.

func TestRecoveryAbandonMidCascadeFailureThenRerunCompletes(t *testing.T) {
	repo := initSnapshotRepo(t)
	ctx := t.Context()
	chain := recoveryChainFixture(t, repo, "abandon-midcascade", 3)
	request := abandonFixtureRequest(chain[1])

	original := persistReclaimRecord
	t.Cleanup(func() { persistReclaimRecord = original })
	failing := chain[2].State.LineageID
	persistReclaimRecord = func(record CompactReclaimRecord) error {
		if record.Status == CompactReclaimCommitted && record.LineageID == failing {
			return errors.New("simulated mid-cascade commit failure")
		}
		return original(record)
	}
	if _, err := abandonAuthorized(t, ctx, repo, request); err == nil {
		t.Fatal("abandon succeeded despite the injected commit failure")
	}
	persistReclaimRecord = original

	result, err := abandonAuthorized(t, ctx, repo, request)
	if err != nil {
		t.Fatalf("rerun abandon: %v", err)
	}
	if result.Status != CompactReclaimCommitted || result.LineageID != chain[1].State.LineageID {
		t.Fatalf("rerun result = %s/%s", result.Status, result.LineageID)
	}
	if !abandonEntryAbsent(t, repo, chain[1].State.LineageID) || !abandonEntryAbsent(t, repo, chain[2].State.LineageID) {
		t.Fatal("abandoned lineages are still present")
	}
	if abandonEntryAbsent(t, repo, chain[0].State.LineageID) {
		t.Fatal("abandon removed the ancestor")
	}
}

func TestRecoveryAbandonLeafLeavesAncestorsByteIdentical(t *testing.T) {
	repo := initSnapshotRepo(t)
	ctx := t.Context()
	chain := recoveryChainFixture(t, repo, "abandon-leaf", 3)
	read := func(record CompactRecord) []byte {
		t.Helper()
		store, err := CompactAuthoritativeStore(ctx, repo, record.State.LineageID)
		if err != nil {
			t.Fatalf("open store: %v", err)
		}
		data, err := os.ReadFile(store.StatePath())
		if err != nil {
			t.Fatalf("read %s: %v", store.StatePath(), err)
		}
		return data
	}
	root, middle := read(chain[0]), read(chain[1])

	result, err := abandonAuthorized(t, ctx, repo, abandonFixtureRequest(chain[2]))
	if err != nil {
		t.Fatalf("abandon leaf: %v", err)
	}
	if len(result.Cascaded) != 0 || result.LineageID != chain[2].State.LineageID {
		t.Fatalf("leaf abandon cascaded %d, lineage %q", len(result.Cascaded), result.LineageID)
	}
	if !bytes.Equal(read(chain[0]), root) || !bytes.Equal(read(chain[1]), middle) {
		t.Fatal("abandoning the leaf changed an ancestor")
	}
}

func TestRecoveryInventoryIncompleteEntryNamesRunnableAbandonCommand(t *testing.T) {
	repo := initSnapshotRepo(t)
	ctx := t.Context()
	root, _, err := reviewAuthorityRoot(ctx, repo)
	if err != nil {
		t.Fatalf("authority root: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(root, "v2", "lost-entry"), 0o755); err != nil {
		t.Fatalf("create empty entry: %v", err)
	}
	report, err := InventoryAuthority(ctx, repo)
	if err != nil {
		t.Fatalf("inventory: %v", err)
	}
	for _, entry := range report.Entries {
		if entry.LineageID != "lost-entry" {
			continue
		}
		if len(entry.Problems) != 1 {
			t.Fatalf("problems = %v, want one", entry.Problems)
		}
		problem := entry.Problems[0]
		if !strings.Contains(problem, "lsh review abandon --cwd ") || !strings.Contains(problem, " --lineage lost-entry") {
			t.Fatalf("problem does not name a runnable abandon command: %q", problem)
		}
		return
	}
	t.Fatal("entry missing")
}
