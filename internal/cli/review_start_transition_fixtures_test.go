package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// Shared START fixtures. Several kept test files outside this unit call the
// helpers below, so their names and signatures are part of the package's
// test surface.

// Synthetic, credential-shaped workspace content that the user never
// declared as review scope. The values are placeholders, never real secrets.
const (
	unrelatedCredentialPath     = "unrelated-credentials.env"
	unrelatedCredentialContents = "EXAMPLE_API_TOKEN=synthetic-placeholder-value-0000\n" +
		"EXAMPLE_SECRET_KEY=synthetic-placeholder-value-1111\n"
	unrelatedCredentialMarker = "synthetic-placeholder-value-0000"
)

// atomicStartV2 runs a bound negotiated v2 START. An empty lineage lets START
// derive one.
func atomicStartV2(t *testing.T, repo, lineage string) ReviewIntegrationStartResult {
	t.Helper()
	args := []string{"start", "--contract", ReviewIntegrationContractV2, "--cwd", repo}
	if lineage != "" {
		args = append(args, "--lineage", lineage)
	}
	var output bytes.Buffer
	if err := RunReview(boundNegotiatedStartArgs(t, args), &output); err != nil {
		t.Fatalf("atomic START: %v\n%s", err, output.String())
	}
	return decodeNegotiatedReviewStart(t, output.Bytes())
}

// atomicCompactStartStore opens (without loading) the compact store of
// lineage.
func atomicCompactStartStore(t *testing.T, repo, lineage string) reviewtransaction.CompactStore {
	t.Helper()
	store, err := reviewtransaction.CompactAuthoritativeStore(context.Background(), repo, lineage)
	if err != nil {
		t.Fatalf("open compact store %q: %v", lineage, err)
	}
	return store
}

// writeAtomicStartCorruptSibling plants an unreadable review-state.json for
// lineage under the given authority version directory.
func writeAtomicStartCorruptSibling(t *testing.T, repo, version, lineage string) {
	t.Helper()
	dir := filepath.Join(reviewCLIAuthorityRoot(t, repo), version, lineage)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("create corrupt sibling dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "review-state.json"), []byte("{\n"), 0o644); err != nil {
		t.Fatalf("write corrupt sibling: %v", err)
	}
}

// negotiatedStartStatusForContract asks STATUS for the next transition and
// requires it to be a single allowed review.start.
func negotiatedStartStatusForContract(t *testing.T, repo, contract string, selectors ...string) ReviewTargetStatusResult {
	t.Helper()
	args := append([]string{
		"status", "--contract", contract, "--next-transition", "--action-eligibility", "--cwd", repo,
	}, selectors...)
	var output bytes.Buffer
	if err := RunReview(args, &output); err != nil {
		t.Fatalf("negotiated STATUS: %v\n%s", err, output.String())
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, output.Bytes(), &status)
	if status.NextTransition == nil || status.NextTransition.Execute == nil ||
		status.NextTransition.Execute.Operation != "review.start" {
		t.Fatalf("STATUS did not publish a review.start transition: %s", output.String())
	}
	if status.Eligibility == nil || len(status.Eligibility.AllowedActions) != 1 ||
		status.Eligibility.AllowedActions[0].Action != "review.start" {
		t.Fatalf("STATUS eligibility is not exactly review.start: %#v", status.Eligibility)
	}
	return status
}

// transitionStartArgs turns a published START transition into router
// arguments, answering a relayed consent question with a grant.
func transitionStartArgs(repo string, status ReviewTargetStatusResult) []string {
	args := []string{"start", "--cwd=" + repo}
	for _, argument := range status.NextTransition.Execute.Arguments {
		value := argument.Value
		if argument.Name == "consent" {
			value = "granted"
		}
		args = append(args, "--"+argument.Name+"="+value)
	}
	return args
}

// executeStartTransition runs the START transition published by status.
func executeStartTransition(t *testing.T, repo string, status ReviewTargetStatusResult) ReviewIntegrationStartResult {
	t.Helper()
	var output bytes.Buffer
	if err := RunReview(transitionStartArgs(repo, status), &output); err != nil {
		t.Fatalf("execute START transition: %v\n%s", err, output.String())
	}
	return decodeNegotiatedReviewStart(t, output.Bytes())
}

// startTransitionArgumentValue returns the value of the first transition
// argument called name.
func startTransitionArgumentValue(t *testing.T, status ReviewTargetStatusResult, name string) string {
	t.Helper()
	for _, argument := range status.NextTransition.Execute.Arguments {
		if argument.Name == name {
			return argument.Value
		}
	}
	t.Fatalf("START transition lacks %q", name)
	return ""
}

// negotiatedStartTarget returns the target identity a START result carries,
// preferring the top-level field over the repository context.
func negotiatedStartTarget(started ReviewIntegrationStartResult) string {
	if started.TargetIdentity != "" {
		return started.TargetIdentity
	}
	if started.RepositoryContext != nil {
		return started.RepositoryContext.TargetIdentity
	}
	return ""
}

// testTargetEvidenceFromInvocation extracts the --target-evidence token from a
// printed START invocation.
func testTargetEvidenceFromInvocation(t *testing.T, invocation string) string {
	t.Helper()
	const flag = " --target-evidence "
	index := strings.Index(invocation, flag)
	if index < 0 {
		t.Fatalf("invocation has no --target-evidence: %q", invocation)
	}
	token := invocation[index+len(flag):]
	if end := strings.Index(token, " "); end >= 0 {
		token = token[:end]
	}
	if token == "" {
		t.Fatalf("invocation has an empty --target-evidence: %q", invocation)
	}
	return token
}

// startedChangedPathManifest returns the changed path manifest a START
// published.
func startedChangedPathManifest(t *testing.T, started ReviewIntegrationStartResult) []reviewtransaction.ChangedPathManifestEntry {
	t.Helper()
	if started.ChangedPathManifest == nil {
		t.Fatal("negotiated start published no changed path manifest")
	}
	return *started.ChangedPathManifest
}

// startStatusContinuationExecution checks the review.status continuation that
// every reviewing start/v4 result publishes and returns its execution.
func startStatusContinuationExecution(t *testing.T, started ReviewIntegrationStartResult, wantSelectors []ReviewTransitionArgument) *ReviewTransitionExecution {
	t.Helper()
	if started.Schema != ReviewIntegrationStartSchemaV4 || started.State != reviewtransaction.StateReviewing {
		t.Fatalf("start result schema/state = %q/%q", started.Schema, started.State)
	}
	next := started.NextTransition
	if next == nil || next.Kind != "execute" || next.ReasonCode != "review_status_required" ||
		next.Execute == nil || next.Execute.Operation != "review.status" {
		t.Fatalf("start published no review.status continuation: %#v", next)
	}
	execution := next.Execute
	tokens := make([]string, 0, len(execution.Arguments))
	for _, argument := range execution.Arguments {
		if argument.Name == "cwd" {
			t.Fatalf("continuation carries a filesystem path: %#v", argument)
		}
		if argument.Token != "--"+argument.Name+"="+argument.Value {
			t.Fatalf("continuation token %q does not render %s=%s", argument.Token, argument.Name, argument.Value)
		}
		tokens = append(tokens, argument.Token)
	}
	if want := "lsh review status " + strings.Join(tokens, " "); execution.Command != want {
		t.Fatalf("continuation command = %q, want %q", execution.Command, want)
	}
	leading := []string{"contract", "next-transition", "lineage", "repository-context"}
	if len(execution.Arguments) < len(leading) {
		t.Fatalf("continuation has %d arguments, want at least %d", len(execution.Arguments), len(leading))
	}
	for index, name := range leading {
		if execution.Arguments[index].Name != name {
			t.Fatalf("continuation argument %d = %q, want %q", index, execution.Arguments[index].Name, name)
		}
	}
	if started.RepositoryContext == nil {
		t.Fatal("start result has no repository context")
	}
	wantValues := []string{ReviewIntegrationContractV2, "true", started.LineageID, started.RepositoryContext.Handle}
	for index, want := range wantValues {
		if execution.Arguments[index].Value != want {
			t.Fatalf("continuation argument %q = %q, want %q", leading[index], execution.Arguments[index].Value, want)
		}
	}
	tokenized := reviewTokenizedTransitionArguments(wantSelectors)
	if len(execution.Arguments) < len(tokenized) {
		t.Fatalf("continuation has fewer arguments than its selectors: %#v", execution.Arguments)
	}
	if tail := execution.Arguments[len(execution.Arguments)-len(tokenized):]; !reflect.DeepEqual(tail, tokenized) {
		t.Fatalf("continuation selector tail = %#v, want %#v", tail, tokenized)
	}
	if execution.SelectorArguments == nil || !reflect.DeepEqual(*execution.SelectorArguments, tokenized) {
		t.Fatalf("continuation selector arguments = %#v, want %#v", execution.SelectorArguments, tokenized)
	}
	repoContext := started.RepositoryContext
	if execution.Binding.LineageID != started.LineageID ||
		execution.Binding.TargetIdentity != repoContext.TargetIdentity ||
		execution.Binding.Revision != repoContext.Revision {
		t.Fatalf("continuation binding = %#v, repository context = %#v", execution.Binding, repoContext)
	}
	wantPreconditions := []ReviewTransitionArgument{{Name: "state", Value: string(reviewtransaction.StateReviewing)}}
	if !reflect.DeepEqual(execution.Preconditions, wantPreconditions) {
		t.Fatalf("continuation preconditions = %#v, want %#v", execution.Preconditions, wantPreconditions)
	}
	return execution
}

// runNegotiatedReviewStartExcludingUntracked runs a bound negotiated START
// that freezes the untracked inventory as excluded from review scope.
func runNegotiatedReviewStartExcludingUntracked(t *testing.T, repo, lineage string) ReviewIntegrationStartResult {
	t.Helper()
	_, digest, err := (reviewtransaction.SnapshotBuilder{Repo: repo}).IntendedUntrackedInventory(context.Background())
	if err != nil {
		t.Fatalf("untracked inventory: %v", err)
	}
	var output bytes.Buffer
	if err := RunReview(boundNegotiatedStartArgs(t, []string{
		"start", "--contract", ReviewIntegrationContractV2, "--cwd", repo, "--lineage", lineage,
		"--untracked-scope=exclude", "--expected-untracked-inventory=" + digest,
	}), &output); err != nil {
		t.Fatalf("negotiated START excluding untracked: %v\n%s", err, output.String())
	}
	return decodeNegotiatedReviewStart(t, output.Bytes())
}

// workspaceCurrentChangesSnapshot builds the live current-changes snapshot of
// the workspace projection.
func workspaceCurrentChangesSnapshot(t *testing.T, repo string) reviewtransaction.Snapshot {
	t.Helper()
	snapshot, err := (reviewtransaction.SnapshotBuilder{Repo: repo}).Build(context.Background(), reviewtransaction.Target{
		Kind:              reviewtransaction.TargetCurrentChanges,
		Projection:        reviewtransaction.ProjectionWorkspace,
		IntendedUntracked: []string{},
	})
	if err != nil {
		t.Fatalf("build workspace snapshot: %v", err)
	}
	return snapshot
}

// assertNoReviewAuthority requires that no compact authority exists in repo.
func assertNoReviewAuthority(t *testing.T, repo string) {
	t.Helper()
	stores, err := reviewtransaction.DiscoverCompactStores(context.Background(), repo)
	if err != nil {
		t.Fatalf("discover compact stores: %v", err)
	}
	if len(stores) != 0 {
		t.Fatalf("expected no authority, found %d compact stores", len(stores))
	}
}
