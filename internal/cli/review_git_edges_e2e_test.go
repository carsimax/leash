package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/pathidentity"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// initUnbornReviewCLIRepo creates a repository with a local identity and no
// commit, so HEAD is unborn. The path is the raw temp dir, not symlink-resolved.
func initUnbornReviewCLIRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	runReviewCLIGit(t, repo, "init", "-q")
	runReviewCLIGit(t, repo, "config", "user.email", "test@example.com")
	runReviewCLIGit(t, repo, "config", "user.name", "Test")
	return repo
}

// gitEmptyTree returns the repository's own empty tree object id.
func gitEmptyTree(t *testing.T, repo string) string {
	t.Helper()
	cmd := exec.Command("git", "-C", repo, "mktree")
	cmd.Stdin = strings.NewReader("")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git mktree: %v: %s", err, output)
	}
	return strings.TrimSpace(string(output))
}

func writeUnbornCandidate(t *testing.T, repo string) {
	t.Helper()
	files := map[string]string{
		"candidate.go": "package candidate\n\n// Reviewed reports the initial reviewed value.\nfunc Reviewed() int {\n\treturn 1\n}\n",
		"candidate.md": "reviewed\n",
	}
	for name, contents := range files {
		if err := os.WriteFile(filepath.Join(repo, name), []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func closeReviewOnEveryLens(t *testing.T, repo string, started ReviewFacadeStartResult) {
	t.Helper()
	for order := range started.SelectedLenses {
		captureCleanCLIReviewerResult(t, repo, started, order, &bytes.Buffer{})
	}
}

func startLegacyFacadeReview(t *testing.T, args []string) ReviewFacadeStartResult {
	t.Helper()
	var out bytes.Buffer
	if err := runLegacyFacadeStartForTest(t, args, &out); err != nil {
		t.Fatalf("review start %v: %v\n%s", args, err, out.String())
	}
	var started ReviewFacadeStartResult
	if err := json.Unmarshal(out.Bytes(), &started); err != nil {
		t.Fatalf("decode start result: %v\n%s", err, out.String())
	}
	return started
}

func enableGlobalReviewMode(t *testing.T, repo string) {
	t.Helper()
	if err := RunReviewMode([]string{"enable", "--scope", "global", "--cwd", repo}, io.Discard); err != nil {
		t.Fatalf("enable review mode: %v", err)
	}
}

func runReviewGate(t *testing.T, repo string, gate reviewtransaction.GateKind, extra ...string) {
	t.Helper()
	var out bytes.Buffer
	args := append([]string{"validate", "--cwd", repo, "--gate", string(gate)}, extra...)
	if err := RunReview(args, &out); err != nil {
		t.Fatalf("validate %s: %v\n%s", gate, err, out.String())
	}
	assertEnabledUnmanagedGatePayload(t, out.Bytes(), gate)
}

// backtickedFragment matches one `quoted` fragment of a message.
var backtickedFragment = regexp.MustCompile("`([^`]+)`")

// assertLocalGitBootstrapPreserved requires a fresh local repository that
// kept the workspace untouched: no remote, no commit, the candidate untracked.
func assertLocalGitBootstrapPreserved(t *testing.T, repo, candidate string) {
	t.Helper()
	if info, err := os.Stat(filepath.Join(repo, ".git")); err != nil || !info.IsDir() {
		t.Fatalf("bootstrap left no .git directory: %v", err)
	}
	if got := string(readBytes(t, candidate)); got != "candidate\n" {
		t.Fatalf("candidate = %q, want %q", got, "candidate\n")
	}
	git := func(args ...string) (string, error) {
		output, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput()
		return string(output), err
	}
	remotes, err := git("remote")
	if err != nil || strings.TrimSpace(remotes) != "" {
		t.Fatalf("git remote = %q, %v; want no remote", remotes, err)
	}
	status, err := git("status", "--short")
	if err != nil || status != "?? candidate.txt\n" {
		t.Fatalf("git status --short = %q, %v; want the untracked candidate only", status, err)
	}
	if head, err := git("rev-parse", "--verify", "HEAD"); err == nil {
		t.Fatalf("bootstrap created HEAD %s", strings.TrimSpace(head))
	}
}

func TestReviewFacadeUnbornHeadDefaultProjectionStart(t *testing.T) {
	repo := initUnbornReviewCLIRepo(t)
	writeUnbornCandidate(t, repo)
	runReviewCLIGit(t, repo, "add", "--", "candidate.go", "candidate.md")

	started := startLegacyFacadeReview(t, []string{"--cwd", repo})
	if started.Projection != reviewtransaction.ProjectionWorkspace || started.ChangedFiles != 2 {
		t.Fatalf("start = projection %s, %d files; want workspace, 2", started.Projection, started.ChangedFiles)
	}
	record := requireCompactRecord(t, requireCompactStore(t, repo, started.LineageID))
	initial := record.State.InitialSnapshot
	if initial.BaseTree != gitEmptyTree(t, repo) || !initial.UnbornHead {
		t.Fatalf("initial snapshot base %s unborn=%v, want the empty tree on an unborn HEAD", initial.BaseTree, initial.UnbornHead)
	}
}

func TestReviewFacadeUnbornHeadStagedLifecycle(t *testing.T) {
	reviewEnabledHome(t)
	repo := initUnbornReviewCLIRepo(t)
	enableGlobalReviewMode(t, repo)
	writeUnbornCandidate(t, repo)
	runReviewCLIGit(t, repo, "add", "--", "candidate.go", "candidate.md")

	started := startLegacyFacadeReview(t, []string{"--cwd", repo, "--projection", "staged"})
	if started.Projection != reviewtransaction.ProjectionStaged || started.ChangedFiles != 2 {
		t.Fatalf("start = projection %s, %d files; want staged, 2", started.Projection, started.ChangedFiles)
	}
	store := requireCompactStore(t, repo, started.LineageID)
	record := requireCompactRecord(t, store)
	initial := record.State.InitialSnapshot
	if initial.BaseTree != gitEmptyTree(t, repo) || !initial.UnbornHead {
		t.Fatalf("initial snapshot base %s unborn=%v, want the empty tree on an unborn HEAD", initial.BaseTree, initial.UnbornHead)
	}
	if want := []string{"candidate.go", "candidate.md"}; !slices.Equal(record.State.GenesisPaths, want) {
		t.Fatalf("genesis paths = %v, want %v", record.State.GenesisPaths, want)
	}

	closeReviewOnEveryLens(t, repo, started)
	assertApprovedCompactAuthorityBurned(t, store, started.LineageID)

	runReviewCLIGit(t, repo, "commit", "-qm", "first commit")
	if tree := strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", "HEAD^{tree}")); tree != record.State.CurrentSnapshot.CandidateTree {
		t.Fatalf("committed tree %s differs from the reviewed tree %s", tree, record.State.CurrentSnapshot.CandidateTree)
	}
	runReviewGate(t, repo, reviewtransaction.GatePreCommit)
}

func TestReviewFacadeUnbornHeadStagedWithNothingStagedRefusesActionably(t *testing.T) {
	reviewModeHome(t)
	repo := initUnbornReviewCLIRepo(t)
	writeUnbornCandidate(t, repo)

	err := RunReviewFacadeStart([]string{"--cwd", repo, "--projection", "staged"}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "git add") {
		t.Fatalf("staged start with nothing staged = %v, want a refusal naming git add", err)
	}
}

func TestReviewFacadeExistingRemoteEmptyCommitAllowsPublicationGates(t *testing.T) {
	reviewModeHome(t)
	repo := initUnbornReviewCLIRepo(t)
	enableGlobalReviewMode(t, repo)
	runReviewCLIGit(t, repo, "commit", "--allow-empty", "-qm", "empty base")
	branch := strings.TrimSpace(runReviewCLIGit(t, repo, "symbolic-ref", "--short", "HEAD"))
	configureCLIReviewPublicationRemote(t, repo, branch)

	writeUnbornCandidate(t, repo)
	runReviewCLIGit(t, repo, "add", "--", "candidate.go", "candidate.md")
	started := startLegacyFacadeReview(t, []string{"--cwd", repo, "--projection", "staged"})
	store := requireCompactStore(t, repo, started.LineageID)
	closeReviewOnEveryLens(t, repo, started)
	assertApprovedCompactAuthorityBurned(t, store, started.LineageID)

	runReviewCLIGit(t, repo, "commit", "-qm", "deliver reviewed candidate")
	for _, gate := range []reviewtransaction.GateKind{reviewtransaction.GatePrePush, reviewtransaction.GatePrePR} {
		runReviewGate(t, repo, gate, "--base-ref", "origin/"+branch)
	}
}

func TestReviewStartInABareRepositoryNamesAWorkingTreeThatActuallyWorks(t *testing.T) {
	reviewEnabledHome(t)
	checkout := initReviewCLIRepo(t)
	if err := os.WriteFile(filepath.Join(checkout, "tracked.txt"), []byte("candidate\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	bare := filepath.Join(t.TempDir(), "server.git")
	runReviewCLIGit(t, checkout, "clone", "--bare", "-q", checkout, bare)

	err := RunReview([]string{"start", "--cwd", bare}, io.Discard)
	if err == nil {
		t.Fatal("review start succeeded in a bare repository")
	}
	message := err.Error()
	for _, leaked := range []string{"rev-parse", "exit code", "must be run in a work tree", "fatal:"} {
		if strings.Contains(message, leaked) {
			t.Fatalf("refusal leaks git plumbing %q: %s", leaked, message)
		}
	}
	if !strings.Contains(message, "bare") {
		t.Fatalf("refusal does not say the repository is bare: %s", message)
	}

	var continuation string
	for _, match := range backtickedFragment.FindAllStringSubmatch(message, -1) {
		if strings.HasPrefix(match[1], "--cwd") {
			continuation = match[1]
		}
	}
	if continuation == "" {
		t.Fatalf("refusal names no --cwd continuation: %s", message)
	}
	fields := strings.Fields(continuation)
	if len(fields) != 2 || fields[0] != "--cwd" || !strings.HasPrefix(fields[1], "<") {
		t.Fatalf("continuation %q is not `--cwd <placeholder>`", continuation)
	}

	var out bytes.Buffer
	if err := RunReview([]string{"start", "--cwd", checkout}, &out); err != nil {
		t.Fatalf("following the continuation failed: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), `"lineage_id"`) {
		t.Fatalf("start from the checkout returned no lineage:\n%s", out.String())
	}
}

func TestReviewStartOutsideAnyRepositoryBootstrapsLocalGitAndContinuesToEmptyCandidateRefusal(t *testing.T) {
	reviewModeHome(t)
	workspace := t.TempDir()

	err := RunReview([]string{"start", "--cwd", workspace}, io.Discard)
	if err == nil {
		t.Fatal("review start succeeded on an empty workspace")
	}
	if strings.Contains(err.Error(), "bare") || !strings.Contains(err.Error(), "candidate has no pending changes") {
		t.Fatalf("error = %v, want the empty-candidate refusal", err)
	}
	if info, statErr := os.Stat(filepath.Join(workspace, ".git")); statErr != nil || !info.IsDir() {
		t.Fatalf("no local git bootstrapped: %v", statErr)
	}
	if remotes := strings.TrimSpace(runReviewCLIGit(t, workspace, "remote")); remotes != "" {
		t.Fatalf("bootstrap added remotes: %q", remotes)
	}
}

func TestReviewStartInALinkedWorktreeIsNotTreatedAsBare(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	linked := filepath.Join(t.TempDir(), "linked")
	runReviewCLIGit(t, repo, "worktree", "add", "-q", linked, "-b", "linked-branch")
	if err := os.WriteFile(filepath.Join(linked, "tracked.txt"), []byte("candidate\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := RunReview([]string{"start", "--cwd", linked}, &out); err != nil {
		t.Fatalf("start in a linked worktree: %v\n%s", err, out.String())
	}
}

func TestReviewLifecycleBootstrapsGenuinelyUnversionedWorkspace(t *testing.T) {
	reviewEnabledHome(t)
	operations := map[string]func(t *testing.T, repo string) error{
		"negotiated status": func(t *testing.T, repo string) error {
			var out bytes.Buffer
			if err := RunReview([]string{"status", "--cwd", repo, "--contract", ReviewIntegrationContractV2, "--next-transition"}, &out); err != nil {
				return fmt.Errorf("%w\n%s", err, out.String())
			}
			var status ReviewTargetStatusResult
			decodeStrictReviewJSON(t, out.Bytes(), &status)
			if status.NextTransition == nil || status.NextTransition.ReasonCode != "intended_untracked_selection_required" {
				return fmt.Errorf("next transition does not ask for an untracked selection:\n%s", out.String())
			}
			return nil
		},
		"direct start": func(t *testing.T, repo string) error {
			err := RunReview([]string{"start", "--cwd", repo}, io.Discard)
			if err == nil {
				return fmt.Errorf("start succeeded without an untracked selection")
			}
			if !strings.Contains(err.Error(), "--untracked-scope=exclude") {
				return fmt.Errorf("start refusal does not offer --untracked-scope=exclude: %w", err)
			}
			return nil
		},
	}
	for name, operation := range operations {
		t.Run(name, func(t *testing.T) {
			repo := t.TempDir()
			candidate := filepath.Join(repo, "candidate.txt")
			if err := os.WriteFile(candidate, []byte("candidate\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := operation(t, repo); err != nil {
				t.Fatalf("review operation: %v", err)
			}
			assertLocalGitBootstrapPreserved(t, repo, candidate)
		})
	}
}

func TestReviewStatusHelpDescribesLocalGitInitialization(t *testing.T) {
	var out bytes.Buffer
	if err := RunReview([]string{"status", "--help"}, &out); err != nil {
		t.Fatalf("status --help: %v", err)
	}
	help := out.String()
	if strings.Contains(help, "without mutation") || !strings.Contains(help, "initialize local Git") {
		t.Fatalf("status help does not describe local Git initialization:\n%s", help)
	}
}

func TestReviewStatusReusesContainingWorktreeWithoutNestedMetadata(t *testing.T) {
	repo := initUnbornReviewCLIRepo(t)
	nested := filepath.Join(repo, "nested", "workspace")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "candidate.txt"), []byte("candidate\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := RunReview([]string{"status", "--cwd", nested, "--contract", ReviewIntegrationContractV2, "--next-transition"}, &out); err != nil {
		t.Fatalf("status in a nested workspace: %v\n%s", err, out.String())
	}
	if _, err := os.Lstat(filepath.Join(nested, ".git")); !os.IsNotExist(err) {
		t.Fatalf("status created nested git metadata, lstat err = %v", err)
	}
	top := strings.TrimSpace(runReviewCLIGit(t, nested, "rev-parse", "--show-toplevel"))
	if !pathidentity.SameDirectory(top, repo) {
		t.Fatalf("nested workspace belongs to %s, want %s", top, repo)
	}
}

func TestReviewStatusLeavesUnusableGitMetadataUnchanged(t *testing.T) {
	repo := t.TempDir()
	gitFile := filepath.Join(repo, ".git")
	const contents = "not a git directory\n"
	if err := os.WriteFile(gitFile, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := RunReview([]string{"status", "--cwd", repo, "--contract", ReviewIntegrationContractV2, "--next-transition"}, io.Discard); err == nil {
		t.Fatal("status accepted an unusable .git file")
	}
	if got := string(readBytes(t, gitFile)); got != contents {
		t.Fatalf(".git file = %q, want %q", got, contents)
	}
}
