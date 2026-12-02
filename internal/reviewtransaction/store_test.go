package reviewtransaction

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

func TestSnapshotEqualityRejectsGeneratedPathInterpretationMutation(t *testing.T) {
	snapshot := Snapshot{GeneratedPathInterpretation: GeneratedPathInterpretationSummaryV1}
	changed := snapshot
	changed.GeneratedPathInterpretation = ""
	if SnapshotsEqualExact(snapshot, changed) {
		t.Fatal("SnapshotsEqualExact() ignored generated-path interpretation mutation")
	}
	if snapshotsEqual(snapshot, changed) {
		t.Fatal("snapshotsEqual() ignored generated-path interpretation mutation")
	}
}

func TestWriteAtomicPropagatesParentDirectorySyncFailure(t *testing.T) {
	originalSync := syncReviewDirectory
	syncReviewDirectory = func(string) error { return errors.New("disk sync failed") }
	t.Cleanup(func() {
		syncReviewDirectory = originalSync
	})

	err := writeAtomic(filepath.Join(t.TempDir(), "state.json"), []byte("{}\n"), 0o644)
	if err == nil || !strings.Contains(err.Error(), "sync parent directory") {
		t.Fatalf("writeAtomic() error = %v, want parent-directory sync failure", err)
	}
}

func TestWriteAtomicToleratesUnsupportedParentDirectorySync(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{name: "unix invalid operation", err: syscall.EINVAL},
		{name: "unsupported filesystem", err: errors.ErrUnsupported},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			originalSync := syncReviewDirectory
			syncReviewDirectory = func(string) error { return tt.err }
			t.Cleanup(func() {
				syncReviewDirectory = originalSync
			})

			if err := writeAtomic(filepath.Join(t.TempDir(), "state.json"), []byte("{}\n"), 0o644); err != nil {
				t.Fatalf("writeAtomic() unsupported directory sync error = %v", err)
			}
		})
	}
}

// TestMkdirAllSyncSyncsParentOfEveryCreatedDirectory is issue #1721: a newly
// created Unix authority directory entry must be durable (its parent synced)
// before any dependent state is published beneath it. This uses the same
// syncReviewDirectory recording seam as the writeAtomic tests above.
func TestMkdirAllSyncSyncsParentOfEveryCreatedDirectory(t *testing.T) {
	originalSync := syncReviewDirectory
	var synced []string
	syncReviewDirectory = func(path string) error {
		synced = append(synced, path)
		return nil
	}
	t.Cleanup(func() { syncReviewDirectory = originalSync })

	root := t.TempDir()
	target := filepath.Join(root, "v2", "lineage-one", "leaf")
	if err := mkdirAllSync(target, 0o755); err != nil {
		t.Fatalf("mkdirAllSync() error = %v", err)
	}
	for _, dir := range []string{target, filepath.Dir(target), filepath.Join(root, "v2")} {
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			t.Fatalf("expected directory at %s, stat = %v, %v", dir, info, err)
		}
	}
	want := map[string]bool{root: false, filepath.Join(root, "v2"): false, filepath.Join(root, "v2", "lineage-one"): false}
	for _, path := range synced {
		if _, tracked := want[path]; tracked {
			want[path] = true
		}
	}
	for parent, seen := range want {
		if !seen {
			t.Fatalf("mkdirAllSync() never synced parent %s of a newly created directory; recorded = %v", parent, synced)
		}
	}

	// A second call against the same, now fully-existing chain must not
	// re-sync anything: nothing new was created.
	synced = nil
	if err := mkdirAllSync(target, 0o755); err != nil {
		t.Fatalf("mkdirAllSync() on existing chain error = %v", err)
	}
	if len(synced) != 0 {
		t.Fatalf("mkdirAllSync() synced already-existing directories: %v", synced)
	}
}

// TestMkdirAllSyncRejectsAFileWhereADirectoryIsRequired keeps the TOCTOU-free
// Mkdir-per-component design from silently accepting a name collision.
func TestMkdirAllSyncRejectsAFileWhereADirectoryIsRequired(t *testing.T) {
	root := t.TempDir()
	blocked := filepath.Join(root, "not-a-dir")
	if err := os.WriteFile(blocked, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := mkdirAllSync(filepath.Join(blocked, "child"), 0o755); err == nil {
		t.Fatal("mkdirAllSync() accepted a file where a directory was required")
	}
}

func TestCompactStartLockAcquisitionIsBoundedAndCancellable(t *testing.T) {
	path := filepath.Join(canonicalTempDir(t), "review-store", "LOCK")
	held, err := acquireStoreLock(path)
	if err != nil {
		t.Fatal(err)
	}
	defer held.release()

	previousTimeout, previousPoll := compactStartLockTimeout, compactStartLockPollInterval
	compactStartLockTimeout, compactStartLockPollInterval = 90*time.Millisecond, 25*time.Millisecond
	defer func() {
		compactStartLockTimeout, compactStartLockPollInterval = previousTimeout, previousPoll
	}()
	started := time.Now()
	_, err = acquireCompactStartLock(context.Background(), path)
	var timeout *AuthorityLockTimeoutError
	if !errors.As(err, &timeout) || !errors.Is(err, ErrAuthorityLockTimeout) {
		t.Fatalf("bounded START lock error = %T %v, want typed timeout", err, err)
	}
	if elapsed := time.Since(started); elapsed < 75*time.Millisecond || elapsed > 500*time.Millisecond {
		t.Fatalf("bounded START lock elapsed = %s", elapsed)
	}
	if strings.Contains(err.Error(), "pid=") || strings.Contains(err.Error(), "host=") {
		t.Fatalf("bounded START timeout claimed an unproven owner: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	started = time.Now()
	_, err = acquireCompactStartLock(ctx, path)
	var cancelled *AuthorityLockCancelledError
	if !errors.As(err, &cancelled) || !errors.Is(err, ErrAuthorityLockCancelled) {
		t.Fatalf("cancelled START lock error = %T %v, want typed cancellation", err, err)
	}
	if elapsed := time.Since(started); elapsed > 100*time.Millisecond {
		t.Fatalf("cancelled START lock waited %s", elapsed)
	}
}

func TestCompactStartLockDefaultsMatchPublicBound(t *testing.T) {
	if compactStartLockTimeout != 2*time.Second || compactStartLockPollInterval != 25*time.Millisecond {
		t.Fatalf("START lock defaults = timeout %s poll %s", compactStartLockTimeout, compactStartLockPollInterval)
	}
}

func TestCancelledCompactStartDoesNotCreateLockInode(t *testing.T) {
	path := filepath.Join(canonicalTempDir(t), "review-store", "LOCK")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := acquireCompactStartLock(ctx, path); !errors.Is(err, ErrAuthorityLockCancelled) {
		t.Fatalf("cancelled free START = %v, want ErrAuthorityLockCancelled", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("cancelled START created LOCK: %v", err)
	}
}

func TestStoreLockIsReleasedWhenOwnerProcessExits(t *testing.T) {
	if os.Getenv("GENTLE_AI_LOCK_EXIT_HELPER") == "1" {
		lock, err := acquireStoreLock(os.Getenv("GENTLE_AI_LOCK_EXIT_PATH"))
		if err != nil {
			t.Fatal(err)
		}
		_ = lock
		return
	}
	path := filepath.Join(canonicalTempDir(t), "review-store", "LOCK")
	command := exec.Command(os.Args[0], "-test.run=^TestStoreLockIsReleasedWhenOwnerProcessExits$")
	command.Env = append(os.Environ(), "GENTLE_AI_LOCK_EXIT_HELPER=1", "GENTLE_AI_LOCK_EXIT_PATH="+path)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("lock owner helper: %v\n%s", err, output)
	}
	lock, err := acquireStoreLock(path)
	if err != nil {
		t.Fatalf("kernel lock remained held after process exit: %v", err)
	}
	defer lock.release()
}

func TestConcurrentStoreLockRecoverersCannotBothWin(t *testing.T) {
	path := filepath.Join(canonicalTempDir(t), "review-store", "LOCK")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("corrupt stale owner\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	type result struct {
		lock *storeLock
		err  error
	}
	start := make(chan struct{})
	release := make(chan struct{})
	results := make(chan result, 2)
	var workers sync.WaitGroup
	for range 2 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			<-start
			lock, err := acquireStoreLock(path)
			results <- result{lock: lock, err: err}
			if err == nil {
				<-release
				_ = lock.release()
			}
		}()
	}
	close(start)
	first := <-results
	second := <-results
	winners := 0
	for _, candidate := range []result{first, second} {
		if candidate.err == nil {
			winners++
		} else if !errors.Is(candidate.err, ErrConcurrentUpdate) {
			t.Fatalf("contender error = %v, want ErrConcurrentUpdate", candidate.err)
		}
	}
	if winners != 1 {
		t.Fatalf("simultaneous stale-lock recoverers = %d winners, want exactly 1", winners)
	}
	close(release)
	done := make(chan struct{})
	go func() { workers.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("store lock recovery waited without a bound")
	}
}

func gitSnapshotWithoutLocalEnv(t *testing.T, repo string, args ...string) string {
	t.Helper()
	command := exec.Command("git", append([]string{"-C", repo}, args...)...)
	command.Env = []string{"HOME=" + os.Getenv("HOME"), "PATH=" + os.Getenv("PATH"), "LC_ALL=C"}
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("sanitized git %v: %v: %s", args, err, output)
	}
	return string(output)
}

func TestRepositoryIdentityIgnoresHostileGitSelectionEnvironment(t *testing.T) {
	repo := initSnapshotRepo(t)
	hostile := initSnapshotRepo(t)
	hostileGitDir := filepath.Join(hostile, ".git")
	for name, value := range map[string]string{
		"GIT_DIR":                          hostileGitDir,
		"GIT_WORK_TREE":                    hostile,
		"GIT_COMMON_DIR":                   hostileGitDir,
		"GIT_INDEX_FILE":                   filepath.Join(hostileGitDir, "index"),
		"GIT_OBJECT_DIRECTORY":             filepath.Join(hostileGitDir, "objects"),
		"GIT_ALTERNATE_OBJECT_DIRECTORIES": filepath.Join(hostileGitDir, "objects"),
		"GIT_SHALLOW_FILE":                 filepath.Join(hostileGitDir, "shallow"),
		"GIT_GRAFT_FILE":                   filepath.Join(hostileGitDir, "info", "grafts"),
		"GIT_REPLACE_REF_BASE":             "refs/replace-hostile/",
	} {
		t.Setenv(name, value)
	}

	snapshot, err := (SnapshotBuilder{Repo: repo}).Build(context.Background(), Target{
		Kind: TargetCurrentChanges, IntendedUntracked: []string{},
	})
	if err != nil {
		t.Fatalf("Build() under hostile Git environment error = %v", err)
	}
	wantTree := strings.TrimSpace(gitSnapshotWithoutLocalEnv(t, repo, "rev-parse", "HEAD^{tree}"))
	if snapshot.BaseTree != wantTree || snapshot.CandidateTree != wantTree {
		t.Fatalf("snapshot trees = %q/%q, want repository tree %q", snapshot.BaseTree, snapshot.CandidateTree, wantTree)
	}

	store, err := CompactAuthoritativeStore(context.Background(), repo, "hostile-env-lineage")
	if err != nil {
		t.Fatalf("CompactAuthoritativeStore() under hostile Git environment error = %v", err)
	}
	wantCommonDir := strings.TrimSpace(gitSnapshotWithoutLocalEnv(t, repo, "rev-parse", "--path-format=absolute", "--git-common-dir"))
	wantStore := filepath.Join(wantCommonDir, "gentle-ai", "review-transactions", "v2", "hostile-env-lineage")
	if store.Dir != wantStore {
		t.Fatalf("authoritative store = %q, want %q", store.Dir, wantStore)
	}
}

func TestCompactAuthoritativeStorePreservesLinkedWorktreeCommonDirectory(t *testing.T) {
	repo := initSnapshotRepo(t)
	worktree := filepath.Join(t.TempDir(), "linked-worktree")
	gitSnapshot(t, repo, "worktree", "add", "--detach", worktree, "HEAD")

	store, err := CompactAuthoritativeStore(context.Background(), worktree, "worktree-lineage")
	if err != nil {
		t.Fatalf("CompactAuthoritativeStore(linked worktree) error = %v", err)
	}
	wantCommonDir := strings.TrimSpace(gitSnapshotWithoutLocalEnv(t, repo, "rev-parse", "--path-format=absolute", "--git-common-dir"))
	want := filepath.Join(wantCommonDir, "gentle-ai", "review-transactions", "v2", "worktree-lineage")
	if store.Dir != want {
		t.Fatalf("linked-worktree store = %q, want common store %q", store.Dir, want)
	}
}

func TestCompactAuthoritativeStoreUsesRepositoryCommonDirectoryAndCanonicalLineage(t *testing.T) {
	repo := initSnapshotRepo(t)
	store, err := CompactAuthoritativeStore(context.Background(), repo, "trusted-lineage-1")
	if err != nil {
		t.Fatalf("CompactAuthoritativeStore() error = %v", err)
	}
	commonDir := strings.TrimSpace(gitSnapshot(t, repo, "rev-parse", "--path-format=absolute", "--git-common-dir"))
	want := filepath.Join(commonDir, "gentle-ai", "review-transactions", "v2", "trusted-lineage-1")
	if store.Dir != want {
		t.Fatalf("authoritative store = %q, want %q", store.Dir, want)
	}

	for _, lineage := range []string{"../escape", "lineage/escape", "Lineage", "lineage--alias", "lineage_1", ".", "lineage."} {
		t.Run(lineage, func(t *testing.T) {
			if _, err := CompactAuthoritativeStore(context.Background(), repo, lineage); err == nil {
				t.Fatalf("CompactAuthoritativeStore() accepted non-canonical lineage %q", lineage)
			}
		})
	}
}
