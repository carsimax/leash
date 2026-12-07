package cli

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	rt "github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// START refusals: empty candidates and the direct route that can no longer
// complete a review.

// runRefusedNegotiatedStart runs a bound negotiated START that must fail and
// returns its failure document.
func runRefusedNegotiatedStart(t *testing.T, args []string) ReviewIntegrationFailure {
	t.Helper()
	var out bytes.Buffer
	if err := RunReview(boundNegotiatedStartArgs(t, args), &out); err == nil {
		t.Fatalf("START succeeded:\n%s", out.String())
	}
	return decodeReviewIntegrationFailure(t, out.Bytes())
}

// assertExactlyOneReviewStore requires that repo holds exactly one compact store.
func assertExactlyOneReviewStore(t *testing.T, repo string) {
	t.Helper()
	stores, err := rt.DiscoverCompactStores(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	if len(stores) != 1 {
		t.Fatalf("review stores = %d, want 1", len(stores))
	}
}

func TestNegotiatedReviewStartRefusesEmptyCandidateWithoutAuthority(t *testing.T) {
	repo := initReviewCLIRepo(t)
	failure := runRefusedNegotiatedStart(t, []string{"start", "--contract", ReviewIntegrationContractV2, "--cwd", repo, "--lineage", "empty-candidate"})
	assertReviewFailureMatchesPublishedSchema(t, failure)
	if failure.Code != "empty_candidate_scope" || failure.Phase != "preflight" || failure.MutationOutcome != ReviewMutationNotStarted ||
		!reflect.DeepEqual(failure.RequiredInputs, []string{"base_ref"}) || failure.NextAction != "correct_request" {
		t.Fatalf("empty candidate refusal = %+v", failure)
	}
	assertNoReviewAuthority(t, repo)
	if entries, err := os.ReadDir(reviewDefectReportDir(t, repo)); err == nil && len(entries) != 0 {
		t.Fatalf("empty candidate refusal filed %d defect reports", len(entries))
	}
}

func TestNegotiatedEmptyCandidateRefusalNamesBaseRefWithoutDerivingIt(t *testing.T) {
	repo := initReviewCLIRepo(t)
	failure := runRefusedNegotiatedStart(t, []string{"start", "--contract", ReviewIntegrationContractV2, "--cwd", repo, "--lineage", "empty-candidate-cause"})
	if failure.Cause != reviewStartEmptyCandidateHint || !strings.Contains(failure.Cause, "--base-ref") {
		t.Fatalf("cause = %q", failure.Cause)
	}
	for _, derived := range []string{"HEAD~1", "HEAD^"} {
		if strings.Contains(failure.Cause, derived) {
			t.Fatalf("cause derives a base %q: %q", derived, failure.Cause)
		}
	}
}

func TestNegotiatedStartWithExplicitBaseRefOverCommittedWorkStillStarts(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "tracked.txt", "second commit\n", 0o644)
	runReviewCLIGit(t, repo, "add", "tracked.txt")
	runReviewCLIGit(t, repo, "commit", "-qm", "second")
	var out bytes.Buffer
	args := boundNegotiatedStartArgs(t, []string{"start", "--contract", ReviewIntegrationContractV2, "--cwd", repo, "--lineage", "explicit-base-ref", "--base-ref", "HEAD~1"})
	if err := RunReview(args, &out); err != nil {
		t.Fatal(negotiatedReviewStartFailure(err, out.String()))
	}
	if started := decodeNegotiatedReviewStart(t, out.Bytes()); started.ChangedFiles == 0 {
		t.Fatal("explicit base START found no changed files")
	}
}

func TestNegotiatedStartWithPendingChangesIsUnaffected(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "tracked.txt", "pending change\n", 0o644)
	if started := runNegotiatedReviewStart(t, repo, "pending-changes"); started.ChangedFiles == 0 {
		t.Fatal("pending START found no changed files")
	}
}

func TestDirectReviewStartRefusesEmptyCandidateWithoutAuthority(t *testing.T) {
	repo := initReviewCLIRepo(t)
	err := RunReviewFacadeStart([]string{"--cwd", repo, "--lineage", "unnegotiated-empty"}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), reviewStartEmptyCandidateHint) || !strings.Contains(err.Error(), "--base-ref") {
		t.Fatalf("direct empty START error = %v", err)
	}
	assertNoReviewAuthority(t, repo)
}

func TestNegotiatedReviewStartRefusesEmptyBaseDiffCandidate(t *testing.T) {
	repo := initReviewCLIRepo(t)
	failure := runRefusedNegotiatedStart(t, []string{"start", "--contract", ReviewIntegrationContractV2, "--cwd", repo, "--lineage", "empty-base-diff", "--base-ref", "HEAD"})
	if failure.Code != "empty_candidate_scope" || failure.Phase != "preflight" {
		t.Fatalf("empty base diff refusal = %+v", failure)
	}
	assertNoReviewAuthority(t, repo)
}

func TestDirectReviewStartRefusesEmptyBaseDiffCandidate(t *testing.T) {
	repo := initReviewCLIRepo(t)
	err := RunReviewFacadeStart([]string{"--cwd", repo, "--lineage", "unnegotiated-empty-base-diff", "--base-ref", "HEAD"}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), reviewStartEmptyCandidateHint) {
		t.Fatalf("direct empty base diff error = %v", err)
	}
	assertNoReviewAuthority(t, repo)
}

func TestReviewFacadeStartDirectRouteRefusesUncompletableReview(t *testing.T) {
	repo := initReviewCLIRepo(t)
	base := strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", "HEAD"))
	runReviewCLIGit(t, repo, "checkout", "-qb", "feature/change")
	source := "package main\n\nfunc doSomething(x int) int {\n\tif x > 10 {\n\t\treturn x * 2\n\t}\n\treturn x + 1\n}\n"
	if err := os.WriteFile(filepath.Join(repo, "change.go"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	runReviewCLIGit(t, repo, "add", "change.go")
	runReviewCLIGit(t, repo, "commit", "-qm", "add a method")

	err := RunReviewFacadeStart([]string{"--cwd", repo, "--base-ref", base, "--committed-only=true"}, io.Discard)
	if err == nil {
		t.Fatal("direct committed START succeeded")
	}
	for _, want := range []string{"lsh review start --contract", "--base-ref", "--committed-only", "--consent relay"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("direct route refusal %q lacks %q", err, want)
		}
	}
	leaves, leafErr := rt.CompactAuthorityLeaves(context.Background(), repo)
	if leafErr != nil || len(leaves) != 0 {
		t.Fatalf("authority leaves = %d, %v; want none", len(leaves), leafErr)
	}
}

func TestReviewFacadeStartBaseDiffRefusalReplaysFrozenSelector(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "dependency.go", "package dependency\n", 0o644)
	runReviewCLIGit(t, repo, "add", "--", "dependency.go")
	runReviewCLIGit(t, repo, "commit", "-m", "feature dependency")
	runReviewCLIGit(t, repo, "branch", "feature-base")
	writeReviewStartCandidate(t, repo, "service-token.ts", "export const token = 'candidate'\n", 0o644)
	runReviewCLIGit(t, repo, "add", "service-token.ts")
	runReviewCLIGit(t, repo, "commit", "-m", "feature candidate")
	baseTree := strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", "feature-base^{tree}"))

	err := RunReviewFacadeStart([]string{"--cwd", repo, "--base-ref", "feature-base", "--committed-only"}, io.Discard)
	if err == nil {
		t.Fatal("direct base diff START succeeded")
	}
	assertNoReviewAuthority(t, repo)
	message := err.Error()
	if !strings.Contains(message, "--base-ref "+baseTree+" --committed-only") || strings.Contains(message, "--base-ref feature-base") {
		t.Fatalf("refusal does not pin the resolved base tree: %q", message)
	}

	parts := strings.SplitN(message, "`", 3)
	if len(parts) < 3 {
		t.Fatalf("refusal names no command in backticks: %q", message)
	}
	words := strings.Fields(parts[1])
	if len(words) < 3 || words[0] != "lsh" || words[1] != "review" || words[2] != "start" {
		t.Fatalf("refusal command is not lsh review start: %q", parts[1])
	}
	args := append([]string{"start", "--cwd", repo}, withoutReplayRuntimeIdentity(t, words[3:])...)

	var questionOut bytes.Buffer
	if err := RunReview(args, &questionOut); err != nil {
		t.Fatalf("named continuation: %v\n%s", err, questionOut.String())
	}
	question := decodeConsentQuestion(t, questionOut.Bytes())
	if question.Action != reviewConsentActionRequired || len(question.Choices) != 2 {
		t.Fatalf("continuation question = %q with %d choices", question.Action, len(question.Choices))
	}

	var grantOut bytes.Buffer
	if err := RunReview(invocationArgs(t, question.Choices[0].Invocation), &grantOut); err != nil {
		t.Fatalf("granted continuation: %v\n%s", err, grantOut.String())
	}
	var started ReviewIntegrationStartResult
	decodeStrictReviewJSON(t, grantOut.Bytes(), &started)
	if started.RepositoryContext == nil {
		t.Fatal("granted START published no repository context")
	}
	assertExactlyOneReviewStore(t, repo)

	writeReviewStartCandidate(t, repo, "service-token.ts", "export const token = 'mutated'\n", 0o644)
	runReviewCLIGit(t, repo, "add", "service-token.ts")
	runReviewCLIGit(t, repo, "commit", "-m", "mutate candidate")
	var staleOut bytes.Buffer
	if err := RunReview(args, &staleOut); err == nil {
		t.Fatalf("stale continuation succeeded:\n%s", staleOut.String())
	}
	if failure := decodeReviewIntegrationFailure(t, staleOut.Bytes()); failure.Code != reviewPreflightStaleTargetCode {
		t.Fatalf("stale continuation code = %q, want %q", failure.Code, reviewPreflightStaleTargetCode)
	}
	assertExactlyOneReviewStore(t, repo)
}
