package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// commitCandidateGo writes candidate.go returning value and commits it.
func commitCandidateGo(t *testing.T, repo, value string) {
	t.Helper()
	contents := "package candidate\n\nfunc Candidate() int { return " + value + " }\n"
	if err := os.WriteFile(filepath.Join(repo, "candidate.go"), []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
	runReviewCLIGit(t, repo, "add", "candidate.go")
	runReviewCLIGit(t, repo, "commit", "-qm", "candidate")
}

// startBoundBaseRef runs a bound negotiated START with extra target selectors
// and requires a valid result.
func startBoundBaseRef(t *testing.T, repo, lineage string, extra ...string) ReviewIntegrationStartResult {
	t.Helper()
	args := append([]string{"start", "--contract", ReviewIntegrationContractV2, "--cwd", repo, "--lineage", lineage}, extra...)
	var output bytes.Buffer
	if err := RunReview(boundNegotiatedStartArgs(t, args), &output); err != nil {
		t.Fatal(negotiatedReviewStartFailure(err, output.String()))
	}
	started := decodeNegotiatedReviewStart(t, output.Bytes())
	if err := started.Validate(); err != nil {
		t.Fatalf("validate start result: %v", err)
	}
	return started
}

// A reviewing start/v4 publishes one executable review.status continuation
// (#3894).
func TestReviewingStartPublishesExecutableStatusContinuation(t *testing.T) {
	reviewEnabledHome(t)

	t.Run("current projection", func(t *testing.T) {
		repo := initReviewCLIRepo(t)
		writeReviewStartCandidate(t, repo, "candidate.go", "package candidate\n\nfunc Candidate() int { return 1 }\n", 0o644)
		started := runNegotiatedReviewStart(t, repo, "continuation-current")
		startStatusContinuationExecution(t, started, []ReviewTransitionArgument{{Name: "projection", Value: "workspace"}})
	})

	t.Run("committed base-ref", func(t *testing.T) {
		repo := initReviewCLIRepo(t)
		commitCandidateGo(t, repo, "2")
		started := startBoundBaseRef(t, repo, "continuation-committed", "--base-ref", "HEAD~1")
		execution := startStatusContinuationExecution(t, started, []ReviewTransitionArgument{
			{Name: "base-ref", Value: started.BaseTree},
			{Name: "committed-only", Value: "true"},
		})
		if baseRef := execution.Arguments[len(execution.Arguments)-2].Value; !validReviewGitTree(baseRef) {
			t.Fatalf("base-ref continuation value %q is not a frozen tree", baseRef)
		}
	})

	t.Run("workspace overlay", func(t *testing.T) {
		repo := initReviewCLIRepo(t)
		commitCandidateGo(t, repo, "3")
		if err := os.WriteFile(filepath.Join(repo, "tracked.txt"), []byte("base\noverlay\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		started := startBoundBaseRef(t, repo, "continuation-overlay", "--base-ref", "HEAD~1", "--workspace-overlay")
		startStatusContinuationExecution(t, started, []ReviewTransitionArgument{
			{Name: "base-ref", Value: started.BaseTree},
			{Name: "workspace-overlay", Value: "true"},
		})
	})
}
