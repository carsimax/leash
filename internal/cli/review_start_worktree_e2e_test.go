package cli

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// A nested, non-ignored linked worktree once made START fail with "logical
// path is not canonical" (#1881); START no longer enumerates untracked
// workspace content (#2394).

func TestReviewStartExcludesNestedWorktreeFromFrozenManifest(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	runReviewCLIGit(t, repo, "worktree", "add", "-q", "-b", "nested-1881", filepath.Join(repo, ".wt", "test"))
	writeReviewStartCandidate(t, repo, "tracked.txt", "candidate\n", 0o644)
	writeReviewStartCandidate(t, repo, "extra-notes.txt", "declared candidate file\n", 0o644)
	writeReviewStartCandidate(t, repo, ".wt/stray-note.txt", "beside the worktree, not inside it\n", 0o644)

	var output bytes.Buffer
	if err := RunReview(boundNegotiatedStartArgs(t, []string{
		"start", "--contract", ReviewIntegrationContractV2, "--cwd", repo, "--lineage", "nested-worktree-1881",
	}), &output); err != nil {
		t.Fatalf("START beside a nested worktree: %v\n%s", err, output.String())
	}
	started := decodeNegotiatedReviewStart(t, output.Bytes())
	if started.ChangedPathManifest == nil {
		t.Fatal("START published no changed path manifest")
	}
	present := map[string]bool{}
	for _, entry := range *started.ChangedPathManifest {
		if entry.Path == ".wt/test" || strings.HasPrefix(entry.Path, ".wt/test/") {
			t.Fatalf("manifest reaches into the nested worktree: %q", entry.Path)
		}
		present[entry.Path] = true
	}
	for _, want := range []string{"tracked.txt", "extra-notes.txt", ".wt/stray-note.txt"} {
		if !present[want] {
			t.Fatalf("manifest omits %q: %#v", want, *started.ChangedPathManifest)
		}
	}
}

func TestNegotiatedReviewStartRejectsEmbeddedForeignRepository(t *testing.T) {
	repo := initReviewCLIRepo(t)
	runReviewCLIGit(t, repo, "init", "-q", filepath.Join(repo, "vendor", "embedded"))
	writeReviewStartCandidate(t, repo, "tracked.txt", "candidate\n", 0o644)

	var output bytes.Buffer
	if err := RunReview(boundNegotiatedStartArgs(t, []string{
		"start", "--contract", ReviewIntegrationContractV2, "--cwd", repo, "--lineage", "embedded-repository-2394",
	}), &output); err == nil {
		t.Fatalf("START accepted an embedded foreign repository: %s", output.String())
	}
	failure := decodeReviewIntegrationFailure(t, output.Bytes())
	if failure.Code != "invalid_request" || !strings.Contains(failure.Cause, "another Git repository") {
		t.Fatalf("failure code %q cause %q", failure.Code, failure.Cause)
	}
}

func TestReviewStartKeepsSiblingLinkedWorktreeWorking(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	sibling := filepath.Join(t.TempDir(), "sibling-worktree")
	runReviewCLIGit(t, repo, "worktree", "add", "-q", "-b", "sibling-1881", sibling)
	writeReviewStartCandidate(t, repo, "tracked.txt", "candidate\n", 0o644)

	var output bytes.Buffer
	if err := RunReviewFacadeStart([]string{"--cwd", repo, "--lineage", "sibling-worktree-1881"}, &output); err != nil {
		t.Fatalf("START beside a sibling worktree: %v\n%s", err, output.String())
	}
	var started ReviewFacadeStartResult
	if err := json.Unmarshal(output.Bytes(), &started); err != nil {
		t.Fatalf("decode START: %v\n%s", err, output.String())
	}
	if started.State != reviewtransaction.StateReviewing && started.State != reviewtransaction.StateApproved {
		t.Fatalf("START state = %q", started.State)
	}
}
