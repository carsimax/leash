package reviewtransaction

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// Fixtures for the review store reset tests (store_reset_behavior_test.go and
// rt_t13_contract_test.go). They write straight to disk on purpose: the reset
// must work against a store the normal writers can no longer open.

// writeStoreResetFile writes contents as the exact bytes of path (mode 0644),
// creating its parents with mode 0755.
func writeStoreResetFile(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}

// storeResetLshRoot returns <git-common-dir>/lsh for repo without creating it.
func storeResetLshRoot(t *testing.T, repo string) string {
	t.Helper()
	authority, _, err := reviewAuthorityRoot(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Dir(authority)
}

// seedStoreResetLineage writes a minimal compact state record for lineage.
func seedStoreResetLineage(t *testing.T, repo, lineage string, state State) {
	t.Helper()
	seedStoreResetLineageAt(t, storeResetLshRoot(t, repo), lineage, state)
}

// seedStoreResetLineageAt is seedStoreResetLineage over an already resolved
// root, so a caller inside a timed window skips the Git call that resolves it.
func seedStoreResetLineageAt(t *testing.T, root, lineage string, state State) {
	t.Helper()
	record := `{"schema":"lsh.review-state-record/v2","revision":"sha256:00","state":{"schema":"lsh.review-state/v2","lineage_id":"` +
		lineage + `","state":"` + string(state) + `"}}` + "\n"
	writeStoreResetFile(t, filepath.Join(root, "review-transactions", "v2", lineage, "review-state.json"), record)
}

// k25SwapSeam installs replacement into *seam for the rest of the test.
func k25SwapSeam[T any](t *testing.T, seam *T, replacement T) {
	t.Helper()
	saved := *seam
	*seam = replacement
	t.Cleanup(func() { *seam = saved })
}

func stubStoreResetRename(t *testing.T, rename func(oldpath, newpath string) error) {
	t.Helper()
	k25SwapSeam(t, &storeResetRename, rename)
}

func stubStoreResetAcquireLease(t *testing.T, acquire func(ctx context.Context, repo string) (*MaintenanceLock, error)) {
	t.Helper()
	k25SwapSeam(t, &storeResetAcquireLease, acquire)
}

func stubStoreResetRemoveTree(t *testing.T, remove func(path string) error) {
	t.Helper()
	k25SwapSeam(t, &storeResetRemoveTree, remove)
}

// storeResetEntryByName returns the first entry called name.
func storeResetEntryByName(t *testing.T, entries []StoreResetEntry, name string) StoreResetEntry {
	t.Helper()
	for _, entry := range entries {
		if entry.Name == name {
			return entry
		}
	}
	t.Fatalf("no entry named %q in %#v", name, entries)
	return StoreResetEntry{}
}

// seedStoreResetKillSwitch writes the clone-scoped "off" switch both where
// current builds read it and into the pre-#2882 mirror that still-installed
// builds read, and returns the two paths.
func seedStoreResetKillSwitch(t *testing.T, repo string) (current, legacy string) {
	t.Helper()
	root := storeResetLshRoot(t, repo)
	tail := filepath.Join("rar-authority", "v1", "rdd-mode", "gen-0000000001.json")
	current = filepath.Join(root, "review-mode", tail)
	legacy = filepath.Join(root, "review-transactions", tail)
	const off = `{"schema":"lsh.review-mode-override/v1","mode":"off"}` + "\n"
	writeStoreResetFile(t, current, off)
	writeStoreResetFile(t, legacy, off)
	return current, legacy
}

// seedStoreResetCandidateView writes a candidate view checkout and its
// worktree admin directory, linked to each other as Git links a worktree.
func seedStoreResetCandidateView(t *testing.T, repo, name string) (view, admin string) {
	t.Helper()
	root := storeResetLshRoot(t, repo)
	view = filepath.Join(root, "candidate-views", name)
	admin = filepath.Join(filepath.Dir(root), "worktrees", name)
	writeStoreResetFile(t, filepath.Join(view, "README.md"), "checkout\n")
	writeStoreResetFile(t, filepath.Join(view, ".git"), "gitdir: "+admin+"\n")
	writeStoreResetFile(t, filepath.Join(admin, "gitdir"), filepath.Join(view, ".git")+"\n")
	return view, admin
}
