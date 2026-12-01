package reviewtransaction

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// countGitInvocations records every Git argv (after the fixed -C <repo>
// prefix) keyed by "<repo>|<argv>".
func countGitInvocations(t *testing.T) map[string]int {
	t.Helper()
	original := gitCommandContext
	t.Cleanup(func() { gitCommandContext = original })
	counts := map[string]int{}
	gitCommandContext = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		// args: --no-replace-objects -C <repo> <argv...>
		if len(args) > 3 {
			counts[args[2]+"|"+strings.Join(args[3:], " ")]++
		}
		return original(ctx, name, args...)
	}
	return counts
}

func probeCount(counts map[string]int, repo, argv string) int { return counts[repo+"|"+argv] }

func TestGitIdentityMemoRunsEachProbeOncePerDirectoryAndSelector(t *testing.T) {
	repo := initSnapshotRepo(t)
	counts := countGitInvocations(t)
	ctx := WithGitIdentityMemo(context.Background())
	for range 4 {
		root, err := (SnapshotBuilder{Repo: repo}).ResolveRepositoryRoot(ctx)
		if err != nil || root != repo {
			t.Fatalf("ResolveRepositoryRoot = %q, %v; want %q", root, err, repo)
		}
		if _, err := resolveReviewRepositoryDirectories(ctx, repo); err != nil {
			t.Fatal(err)
		}
		if format, err := gitObjectFormat(ctx, repo); err != nil || format != "sha1" {
			t.Fatalf("gitObjectFormat = %q, %v", format, err)
		}
	}
	for _, argv := range []string{
		"rev-parse --show-toplevel",
		"rev-parse --show-toplevel --git-common-dir --git-dir",
		"rev-parse --show-object-format",
	} {
		if got := probeCount(counts, repo, argv); got != 1 {
			t.Errorf("git %s ran %d times in one operation, want 1", argv, got)
		}
	}
}

func TestGitIdentityProbesAreNotSharedAcrossOperationsOrWithoutMemo(t *testing.T) {
	repo := initSnapshotRepo(t)
	counts := countGitInvocations(t)
	for range 2 { // two operations: each owns a fresh memo
		if _, err := (SnapshotBuilder{Repo: repo}).ResolveRepositoryRoot(WithGitIdentityMemo(context.Background())); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 { // no memo in the context: behaviour unchanged
		if _, err := (SnapshotBuilder{Repo: repo}).ResolveRepositoryRoot(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if got := probeCount(counts, repo, "rev-parse --show-toplevel"); got != 4 {
		t.Fatalf("show-toplevel ran %d times, want 4", got)
	}
}

func TestGitIdentityMemoDoesNotCacheFailureAndSeesRepositoryCreatedMidOperation(t *testing.T) {
	dir := canonicalTempDir(t)
	ctx := WithGitIdentityMemo(context.Background())
	builder := SnapshotBuilder{Repo: dir}
	if _, err := builder.ResolveRepositoryRoot(ctx); err == nil {
		t.Fatal("ResolveRepositoryRoot outside a repository = nil error")
	}
	if out, err := exec.Command("git", "-C", dir, "init", "--quiet").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	root, err := builder.ResolveRepositoryRoot(ctx)
	if err != nil || root != dir {
		t.Fatalf("after init ResolveRepositoryRoot = %q, %v; want %q", root, err, dir)
	}
}

func TestGitIdentityMemoSeesNestedRepositoryInitializedThroughRunGit(t *testing.T) {
	parent := initSnapshotRepo(t)
	nested := filepath.Join(parent, "nested")
	if err := os.Mkdir(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx := WithGitIdentityMemo(context.Background())
	root, err := (SnapshotBuilder{Repo: nested}).ResolveRepositoryRoot(ctx)
	if err != nil || root != parent {
		t.Fatalf("before init root = %q, %v; want %q", root, err, parent)
	}
	if _, err := runGitIsolated(ctx, nested, nil, nil, "init", "--quiet"); err != nil {
		t.Fatal(err)
	}
	root, err = (SnapshotBuilder{Repo: nested}).ResolveRepositoryRoot(ctx)
	if err != nil || root != nested {
		t.Fatalf("after nested init root = %q, %v; want %q", root, err, nested)
	}
	if root, err = (SnapshotBuilder{Repo: parent}).ResolveRepositoryRoot(ctx); err != nil || root != parent {
		t.Fatalf("parent root = %q, %v; want %q", root, err, parent)
	}
}

func TestGitIdentityMemoKeysByDirectoryAndEnvironment(t *testing.T) {
	first, second := initSnapshotRepo(t), initSnapshotRepo(t)
	ctx := WithGitIdentityMemo(context.Background())
	for _, repo := range []string{first, second} {
		if root, err := (SnapshotBuilder{Repo: repo}).ResolveRepositoryRoot(ctx); err != nil || root != repo {
			t.Fatalf("root = %q, %v; want %q", root, err, repo)
		}
	}
	// A different PATH is a different Git answer source: it must not reuse the entry.
	counts := countGitInvocations(t)
	t.Setenv("PATH", os.Getenv("PATH")+string(os.PathListSeparator)+t.TempDir())
	if _, err := (SnapshotBuilder{Repo: first}).ResolveRepositoryRoot(ctx); err != nil {
		t.Fatal(err)
	}
	if got := probeCount(counts, first, "rev-parse --show-toplevel"); got != 1 {
		t.Fatalf("changed environment reused cached probe (ran %d times, want 1)", got)
	}
}

func TestGitIdentityMemoSeesWorktreeAddedThroughRunGit(t *testing.T) {
	parent := initSnapshotRepo(t)
	sub := filepath.Join(parent, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	// An empty directory inside the parent is memoized as the parent's root
	// until the worktree add turns it into its own top level.
	wt := filepath.Join(parent, "wt")
	if err := os.Mkdir(wt, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx := WithGitIdentityMemo(context.Background())
	if root, err := (SnapshotBuilder{Repo: wt}).ResolveRepositoryRoot(ctx); err != nil || root != parent {
		t.Fatalf("before worktree add wt root = %q, %v; want %q", root, err, parent)
	}
	if root, err := (SnapshotBuilder{Repo: sub}).ResolveRepositoryRoot(ctx); err != nil || root != parent {
		t.Fatalf("before worktree add root = %q, %v; want %q", root, err, parent)
	}
	if _, err := runGit(ctx, parent, nil, nil, "worktree", "add", "-q", wt, "-b", "x"); err != nil {
		t.Fatal(err)
	}
	if root, err := (SnapshotBuilder{Repo: wt}).ResolveRepositoryRoot(ctx); err != nil || root != wt {
		t.Fatalf("worktree root = %q, %v; want %q", root, err, wt)
	}
	if root, err := (SnapshotBuilder{Repo: parent}).ResolveRepositoryRoot(ctx); err != nil || root != parent {
		t.Fatalf("parent root after worktree add = %q, %v; want %q", root, err, parent)
	}
}
