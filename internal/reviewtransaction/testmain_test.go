package reviewtransaction

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// Process-wide state for the committed repository that every
// initSnapshotRepo call copies. It is built at most once per test binary.
var (
	snapshotTemplateOnce sync.Once
	snapshotTemplateDir  string
	snapshotTemplateErr  error
)

// TestMain points HOME (and USERPROFILE) at an empty temporary directory for
// the whole package, so git never reads the developer's global config and
// production code that resolves the home directory never touches the real one.
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "lsh-reviewtransaction-test-home-*")
	if err != nil {
		panic(err)
	}
	if err := os.Setenv("HOME", home); err != nil {
		panic(err)
	}
	if err := os.Setenv("USERPROFILE", home); err != nil {
		panic(err)
	}

	code := m.Run()

	if snapshotTemplateDir != "" {
		_ = os.RemoveAll(snapshotTemplateDir)
	}
	_ = os.RemoveAll(home)
	os.Exit(code)
}

// snapshotRepoTemplate returns a committed repository holding tracked.txt and
// deleted.txt. The first call builds it; later calls return the cached result.
func snapshotRepoTemplate() (string, error) {
	snapshotTemplateOnce.Do(func() {
		dir, err := os.MkdirTemp("", "lsh-snapshot-repo-*")
		if err != nil {
			snapshotTemplateErr = fmt.Errorf("create template directory: %w", err)
			return
		}
		if err := populateSnapshotTemplate(dir); err != nil {
			_ = os.RemoveAll(dir)
			snapshotTemplateErr = err
			return
		}
		snapshotTemplateDir = dir
	})
	return snapshotTemplateDir, snapshotTemplateErr
}

func populateSnapshotTemplate(dir string) error {
	setup := [][]string{
		{"init"},
		{"config", "--local", "maintenance.auto", "false"},
		{"config", "user.email", "snapshot@example.com"},
		{"config", "user.name", "Snapshot Test"},
		{"config", "core.autocrlf", "false"},
	}
	for _, args := range setup {
		if err := runSnapshotGit(dir, args...); err != nil {
			return err
		}
	}
	fixtures := []struct{ name, content string }{
		{"tracked.txt", "base\n"},
		{"deleted.txt", "delete me\n"},
	}
	for _, fixture := range fixtures {
		if err := os.WriteFile(filepath.Join(dir, fixture.name), []byte(fixture.content), 0o644); err != nil {
			return fmt.Errorf("write %s fixture: %w", fixture.name, err)
		}
	}
	if err := runSnapshotGit(dir, "add", "--", "tracked.txt", "deleted.txt"); err != nil {
		return err
	}
	return runSnapshotGit(dir, "commit", "-m", "base")
}

// initSnapshotRepo copies the template repository, .git included, into a
// fresh symlink-resolved temp directory and returns that path.
func initSnapshotRepo(t *testing.T) string {
	t.Helper()
	template, err := snapshotRepoTemplate()
	if err != nil {
		t.Fatalf("snapshot repo template: %v", err)
	}
	repo := canonicalTempDir(t)
	if err := os.CopyFS(repo, os.DirFS(template)); err != nil {
		t.Fatalf("copy snapshot repo template: %v", err)
	}
	return repo
}

// runSnapshotGit runs git in repo without a testing.T and discards its output
// on success.
func runSnapshotGit(repo string, args ...string) error {
	cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git %v: %w\n%s", args, err, output)
	}
	return nil
}

// gitSnapshot runs git in repo and returns its combined output untrimmed.
func gitSnapshot(t *testing.T, repo string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, output)
	}
	return string(output)
}

// gitSnapshotEmptyTree writes the empty tree object and returns its id.
func gitSnapshotEmptyTree(t *testing.T, repo string) string {
	t.Helper()
	cmd := exec.Command("git", "-C", repo, "mktree")
	cmd.Stdin = strings.NewReader("")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git mktree: %v\n%s", err, output)
	}
	return strings.TrimSpace(string(output))
}

// requireSnapshotGit skips tests that shell out to git in -short mode.
func requireSnapshotGit(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("uses real git commands")
	}
}

// writeSnapshotFile writes content to repo/name, creating parent directories.
func writeSnapshotFile(t *testing.T, repo, name, content string) {
	t.Helper()
	path := filepath.Join(repo, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll(%s): %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile(%s): %v", path, err)
	}
}

// commitSnapshotFile writes name and commits it alone.
func commitSnapshotFile(t *testing.T, repo, name, content string) {
	t.Helper()
	writeSnapshotFile(t, repo, name, content)
	gitSnapshot(t, repo, "add", name)
	gitSnapshot(t, repo, "commit", "-qm", "update "+name)
}

// initRepositoryIdentityLeaseWorktree returns a snapshot repository and a
// linked worktree of it on branch identity-lease-linked.
func initRepositoryIdentityLeaseWorktree(t *testing.T) (primary, linked string) {
	t.Helper()
	requireSnapshotGit(t)
	primary = initSnapshotRepo(t)
	linked = filepath.Join(t.TempDir(), "linked")
	if err := runSnapshotGit(primary, "worktree", "add", "-b", "identity-lease-linked", linked, "HEAD"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = runSnapshotGit(primary, "worktree", "remove", "--force", linked)
	})
	return primary, linked
}
