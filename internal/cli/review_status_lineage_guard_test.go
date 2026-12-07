package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// k23LineageContinuation starts a negotiated review of candidate.go in a fresh
// owner repository and returns the owner path, the START result and the
// STATUS continuation arguments (without the leading "lsh review").
func k23LineageContinuation(t *testing.T, candidate, lineage string) (string, ReviewIntegrationStartResult, []string) {
	t.Helper()
	reviewEnabledHome(t)
	owner := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, owner, "candidate.go", candidate, 0o644)
	started := runNegotiatedReviewStart(t, owner, lineage)
	execution := startStatusContinuationExecution(t, started, []ReviewTransitionArgument{
		{Name: "projection", Value: string(reviewtransaction.ProjectionWorkspace)},
	})
	if len(execution.Arguments) < 4 || execution.Arguments[3].Name != "repository-context" ||
		started.RepositoryContext == nil || execution.Arguments[3].Value != started.RepositoryContext.Handle {
		t.Fatalf("START continuation binding row = %#v, want the published repository context handle", execution.Arguments)
	}
	fields := strings.Fields(execution.Command)
	if len(fields) < 3 {
		t.Fatalf("continuation command too short: %q", execution.Command)
	}
	return owner, started, fields[2:]
}

// k23Chdir switches the process working directory, failing the test on error.
func k23Chdir(t *testing.T, dir string) {
	t.Helper()
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("chdir %s: %v", dir, err)
	}
}

// k23AssertContinuationReviewing runs the continuation from the current
// directory and requires a reviewing authority for the lineage.
func k23AssertContinuationReviewing(t *testing.T, args []string, lineage string) {
	t.Helper()
	var stdout bytes.Buffer
	if err := RunReview(args, &stdout); err != nil {
		t.Fatalf("continuation from the owner failed: %v\n%s", err, stdout.String())
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, stdout.Bytes(), &status)
	if status.Authority == nil || status.Authority.LineageID != lineage || status.Authority.State != reviewtransaction.StateReviewing {
		t.Fatalf("owner continuation authority = %#v, want reviewing %q", status.Authority, lineage)
	}
}

func TestNegotiatedStatusWithUnknownLineageFailsClosedFromForeignRepository(t *testing.T) {
	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(previous)

	owner, started, args := k23LineageContinuation(t, "package candidate\n\nfunc Candidate() int { return 6 }\n", "continuation-foreign-cwd")

	foreign := initReviewCLIRepo(t)
	k23Chdir(t, foreign)
	var stdout bytes.Buffer
	runErr := RunReview(args, &stdout)
	if runErr == nil {
		t.Fatalf("continuation from a foreign repository succeeded instead of failing closed:\n%s", stdout.String())
	}
	failure := decodeReviewIntegrationFailure(t, stdout.Bytes())
	if failure.Operation != "review.status" || failure.Code != "invalid_request" || failure.NextAction != "correct_request" ||
		!strings.Contains(failure.Cause, started.LineageID) || !strings.Contains(failure.Cause, "lsh review status --cwd") {
		t.Fatalf("foreign-repository refusal = %#v", failure)
	}
	var preflight *reviewIntegrationPreflightError
	if !errors.As(runErr, &preflight) || !strings.Contains(preflight.Error(), foreign) {
		t.Fatalf("foreign-repository refusal does not name the searched repository: %v", runErr)
	}
	occupied, err := reviewtransaction.ExactReviewLineageOccupied(context.Background(), foreign, started.LineageID)
	if occupied || err != nil {
		t.Fatalf("foreign repository lineage occupancy = %v, %v; want false, nil", occupied, err)
	}

	k23Chdir(t, owner)
	k23AssertContinuationReviewing(t, args, started.LineageID)
}

func TestNegotiatedStatusWithOccupiedLineageFailsClosedFromSiblingWorktree(t *testing.T) {
	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(previous)

	owner, started, args := k23LineageContinuation(t, "package candidate\n\nfunc Candidate() int { return 7 }\n", "continuation-sibling-worktree")

	sibling := canonicalReviewCLITempDir(t)
	runReviewCLIGit(t, owner, "worktree", "add", sibling, "-b", "sibling-branch")
	k23Chdir(t, sibling)
	var stdout bytes.Buffer
	if err := RunReview(args, &stdout); err == nil {
		t.Fatalf("continuation from a sibling worktree succeeded instead of failing closed:\n%s", stdout.String())
	}
	failure := decodeReviewIntegrationFailure(t, stdout.Bytes())
	if failure.Operation != "review.status" || failure.Code != "invalid_request" || failure.NextAction != "correct_request" ||
		!strings.Contains(failure.Cause, started.LineageID) || !strings.Contains(failure.Cause, "worktree") {
		t.Fatalf("sibling-worktree refusal = %#v", failure)
	}
	if strings.Contains(failure.Cause, sibling) || strings.Contains(failure.Cause, owner) {
		t.Fatalf("sibling-worktree continuation cause leaked an absolute worktree path: %q", failure.Cause)
	}

	k23Chdir(t, owner)
	k23AssertContinuationReviewing(t, args, started.LineageID)
}
