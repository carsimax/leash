package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// writeAtomicStartDocumentationCandidate stages a long documentation file
// (marked executable) as the review candidate.
func writeAtomicStartDocumentationCandidate(t *testing.T, repo string) {
	t.Helper()
	writeReviewStartCandidate(t, repo, "docs/atomic-start.md", strings.Repeat("ordinary documentation line\n", 129), 0o755)
}

// assertAtomicStartRepositoryContext requires that the published repository
// context resolves to wantRoot even beside a corrupt v3 sibling.
func assertAtomicStartRepositoryContext(t *testing.T, wantRoot string, started ReviewIntegrationStartResult) {
	t.Helper()
	if started.Schema != ReviewIntegrationStartSchema || started.RepositoryContext == nil {
		t.Fatalf("start result schema %q, repository context %#v", started.Schema, started.RepositoryContext)
	}
	writeAtomicStartCorruptSibling(t, wantRoot, "v3", started.LineageID)
	repoContext := started.RepositoryContext
	resolved, err := reviewtransaction.ResolveReviewRepositoryContext(context.Background(), wantRoot, repoContext.Handle,
		reviewtransaction.ReviewRepositoryContextBinding{
			LineageID:      started.LineageID,
			TargetIdentity: repoContext.TargetIdentity,
			Revision:       repoContext.Revision,
		})
	if err != nil {
		t.Fatalf("resolve repository context: %v", err)
	}
	if filepath.Clean(resolved) != filepath.Clean(wantRoot) {
		t.Fatalf("repository context resolved to %q, want %q", resolved, wantRoot)
	}
}

// atomicStatusStartLineage asks STATUS for the START transition and returns the
// lineage it binds together with the raw STATUS output.
func atomicStatusStartLineage(t *testing.T, repo string) (string, []byte) {
	t.Helper()
	var output bytes.Buffer
	if err := RunReview([]string{"status", "--contract", ReviewIntegrationContractV2, "--next-transition", "--cwd", repo}, &output); err != nil {
		t.Fatalf("STATUS: %v\n%s", err, output.String())
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, output.Bytes(), &status)
	if status.NextTransition == nil || status.NextTransition.Execute == nil ||
		status.NextTransition.Execute.Operation != "review.start" {
		t.Fatalf("STATUS did not publish a review.start transition: %s", output.String())
	}
	return status.NextTransition.Execute.Binding.LineageID, output.Bytes()
}

func explicitLineageStatus(t *testing.T, repo, lineage string) ReviewTargetStatusResult {
	t.Helper()
	var output bytes.Buffer
	if err := RunReview([]string{
		"status", "--contract", ReviewIntegrationContractV2, "--next-transition", "--cwd", repo, "--lineage", lineage,
	}, &output); err != nil {
		t.Fatalf("STATUS --lineage %s: %v\n%s", lineage, err, output.String())
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, output.Bytes(), &status)
	return status
}

func assertApprovedClosure(t *testing.T, payload []byte, lineage string) {
	t.Helper()
	var closure reviewLastEventClosureResult
	decodeStrictReviewJSON(t, payload, &closure)
	if closure.Schema != "lsh.review-last-event-closure/v1" || closure.Operation != "review/capture-result" ||
		closure.LineageID != lineage || closure.State != reviewtransaction.StateApproved {
		t.Fatalf("last capture closure = %#v", closure)
	}
}

func captureAllLensesClean(t *testing.T, repo string, started ReviewFacadeStartResult) {
	t.Helper()
	last := len(started.SelectedLenses) - 1
	for order := 0; order < last; order++ {
		captureCLIReviewerResult(t, repo, started, order)
	}
	var closure bytes.Buffer
	captureCleanCLIReviewerResult(t, repo, started, last, &closure)
	assertApprovedClosure(t, closure.Bytes(), started.LineageID)
}

func addDetachedLinkedWorktree(t *testing.T, repo string) string {
	t.Helper()
	linked := filepath.Join(canonicalReviewCLITempDir(t), "linked")
	runReviewCLIGit(t, repo, "worktree", "add", "--detach", linked, "HEAD")
	return linked
}

func readStoreStateBytes(t *testing.T, store reviewtransaction.CompactStore) []byte {
	t.Helper()
	data, err := os.ReadFile(store.StatePath())
	if err != nil {
		t.Fatalf("read store state: %v", err)
	}
	return data
}

func TestAtomicStartIgnoresSiblingAuthorityAcrossVersions(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeAtomicStartDocumentationCandidate(t, repo)
	writeAtomicStartCorruptSibling(t, repo, "v1", "shared-lineage")
	writeAtomicStartCorruptSibling(t, repo, "v3", "shared-lineage")

	started := atomicStartV2(t, repo, "shared-lineage")
	record, err := atomicCompactStartStore(t, repo, started.LineageID).Load()
	if err != nil {
		t.Fatalf("load shared-lineage: %v", err)
	}
	if record.State.InitialAtomicStart == nil || record.State.InitialAtomicStart.WorktreeIdentity == "" {
		t.Fatalf("atomic start binding missing: %#v", record.State.InitialAtomicStart)
	}

	writeAtomicStartCorruptSibling(t, repo, "v1", "corrupt-v1")
	writeAtomicStartCorruptSibling(t, repo, "v2", "corrupt-v2")
	writeAtomicStartCorruptSibling(t, repo, "v3", "corrupt-v3")
	unrelated := atomicStartV2(t, repo, "atomic-target")
	if _, err := atomicCompactStartStore(t, repo, unrelated.LineageID).Load(); err != nil {
		t.Fatalf("load atomic-target: %v", err)
	}
}

func TestOrdinaryCompactLifecycleIgnoresHistoricalSiblings(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	started := startHighRiskCLIReview(t, repo)
	writeAtomicStartCorruptSibling(t, repo, "v1", started.LineageID)
	writeAtomicStartCorruptSibling(t, repo, "v3", started.LineageID)

	status := explicitLineageStatus(t, repo, started.LineageID)
	if status.Authority == nil || status.Authority.Version != reviewtransaction.AuthorityVersionCompact ||
		status.Authority.State != reviewtransaction.StateReviewing {
		t.Fatalf("status authority = %#v", status.Authority)
	}
	if status.NextTransition == nil || status.NextTransition.Kind != "collect" ||
		status.NextTransition.ReasonCode != "reviewer_results_required" {
		t.Fatalf("status next transition = %#v", status.NextTransition)
	}

	captureAllLensesClean(t, repo, started)
	assertApprovedCompactAuthorityBurned(t, atomicCompactStartStore(t, repo, started.LineageID), started.LineageID)
}

func TestAtomicStartPlainRouteAlwaysCreatesCompact(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeAtomicStartDocumentationCandidate(t, repo)

	var output bytes.Buffer
	if err := RunReviewFacadeStart([]string{"--cwd", repo, "--lineage", "plain-compact"}, &output); err != nil {
		t.Fatalf("plain START: %v\n%s", err, output.String())
	}
	var started ReviewFacadeStartResult
	decodeStrictReviewJSON(t, output.Bytes(), &started)
	if started.Operation != "review/start" || started.Action != "created" ||
		started.LineageID != "plain-compact" || started.State != reviewtransaction.StateReviewing {
		t.Fatalf("plain START result = %#v", started)
	}
	if _, err := atomicCompactStartStore(t, repo, "plain-compact").Load(); err != nil {
		t.Fatalf("load plain-compact: %v", err)
	}
	if _, err := os.Stat(filepath.Join(repo, ".git", "lsh", "review-transactions", "v1")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("legacy v1 authority stat = %v, want not exist", err)
	}
}

func TestAtomicStartLinkedWorktreesAreIndependentAndReplayExactly(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	linked := addDetachedLinkedWorktree(t, repo)
	for _, root := range []string{repo, linked} {
		if err := os.WriteFile(filepath.Join(root, "tracked.txt"), []byte("same overlapping candidate\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	first := atomicStartV2(t, repo, "")
	second := atomicStartV2(t, linked, "")
	if first.Action != "created" || second.Action != "created" {
		t.Fatalf("actions = %q, %q", first.Action, second.Action)
	}
	if first.LineageID == second.LineageID {
		t.Fatalf("linked worktrees share lineage %q", first.LineageID)
	}
	if first.RepositoryContext == nil || second.RepositoryContext == nil {
		t.Fatal("start results lack repository context")
	}

	firstStore := atomicCompactStartStore(t, repo, first.LineageID)
	firstRecord, err := firstStore.Load()
	if err != nil {
		t.Fatal(err)
	}
	secondRecord, err := atomicCompactStartStore(t, linked, second.LineageID).Load()
	if err != nil {
		t.Fatal(err)
	}
	if firstRecord.State.InitialAtomicStart == nil || secondRecord.State.InitialAtomicStart == nil {
		t.Fatal("atomic start bindings missing")
	}
	if firstRecord.State.InitialAtomicStart.WorktreeIdentity == secondRecord.State.InitialAtomicStart.WorktreeIdentity {
		t.Fatalf("worktree identities equal: %q", firstRecord.State.InitialAtomicStart.WorktreeIdentity)
	}

	assertAtomicStartRepositoryContext(t, repo, first)
	assertAtomicStartRepositoryContext(t, linked, second)

	before := readStoreStateBytes(t, firstStore)
	replayed := atomicStartV2(t, repo, "")
	after := readStoreStateBytes(t, firstStore)
	if replayed.Action != "replayed" || replayed.LineageID != first.LineageID {
		t.Fatalf("replay = %q/%q, want replayed/%q", replayed.Action, replayed.LineageID, first.LineageID)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("replay rewrote the authority state")
	}
}

func TestAtomicStartBurnRecreateAndCrossWorktreeConflictStayScoped(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	linked := addDetachedLinkedWorktree(t, repo)
	writeAtomicStartDocumentationCandidate(t, repo)
	writeAtomicStartDocumentationCandidate(t, linked)

	first := atomicStartV2(t, repo, "")
	second := atomicStartV2(t, linked, "")
	firstStore := atomicCompactStartStore(t, repo, first.LineageID)
	secondStore := atomicCompactStartStore(t, linked, second.LineageID)
	if first.RepositoryContext == nil {
		t.Fatal("first start lacks repository context")
	}

	firstCapture := ReviewFacadeStartResult{
		LineageID:      first.LineageID,
		TargetIdentity: first.RepositoryContext.TargetIdentity,
		SelectedLenses: first.SelectedLenses,
	}
	if len(firstCapture.SelectedLenses) > 0 {
		captureAllLensesClean(t, repo, firstCapture)
	}
	assertApprovedCompactAuthorityBurned(t, firstStore, first.LineageID)

	secondRecord, err := secondStore.Load()
	if err != nil {
		t.Fatalf("load sibling authority: %v", err)
	}
	if secondRecord.State.State != reviewtransaction.StateReviewing {
		t.Fatalf("sibling authority state = %q", secondRecord.State.State)
	}

	recreated := atomicStartV2(t, repo, first.LineageID)
	if recreated.Action != "created" || recreated.LineageID != first.LineageID {
		t.Fatalf("recreate = %q/%q", recreated.Action, recreated.LineageID)
	}
	if _, err := firstStore.Load(); err != nil {
		t.Fatalf("load recreated authority: %v", err)
	}

	before := readStoreStateBytes(t, secondStore)
	var output bytes.Buffer
	err = RunReview(boundNegotiatedStartArgs(t, []string{
		"start", "--contract", ReviewIntegrationContractV2, "--cwd", repo, "--lineage", second.LineageID,
	}), &output)
	if err == nil {
		t.Fatalf("START claimed the sibling worktree's lineage: %s", output.String())
	}
	if after := readStoreStateBytes(t, secondStore); !bytes.Equal(before, after) {
		t.Fatal("cross-worktree START changed the sibling authority")
	}
}

func TestAtomicStartStatusLineageIsPureAndStableBeforeExecution(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeAtomicStartDocumentationCandidate(t, repo)
	writeAtomicStartCorruptSibling(t, repo, "v1", "unrelated-corrupt-v1")
	writeAtomicStartCorruptSibling(t, repo, "v2", "unrelated-corrupt-v2")
	writeAtomicStartCorruptSibling(t, repo, "v3", "unrelated-corrupt-v3")

	root := reviewCLIAuthorityRoot(t, repo)
	before := snapshotAuthorityTree(t, root)
	first, firstOut := atomicStatusStartLineage(t, repo)
	second, secondOut := atomicStatusStartLineage(t, repo)
	after := snapshotAuthorityTree(t, root)

	if first == "" || first != second {
		t.Fatalf("status lineages = %q, %q", first, second)
	}
	if !bytes.Equal(firstOut, secondOut) {
		t.Fatalf("status output changed:\n%s\n%s", firstOut, secondOut)
	}
	if before != after {
		t.Fatal("STATUS mutated authority storage")
	}
}

func TestAtomicStatusSelectorlessIgnoresCorruptAuthorityButExplicitLineageReportsIt(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeAtomicStartDocumentationCandidate(t, repo)
	_, fresh := atomicStatusStartLineage(t, repo)

	const corrupt = "selectorless-status-corrupt"
	writeAtomicStartCorruptSibling(t, repo, "v2", corrupt)
	corruptPath := filepath.Join(reviewCLIAuthorityRoot(t, repo), "v2", corrupt, "review-state.json")
	before, err := os.ReadFile(corruptPath)
	if err != nil {
		t.Fatal(err)
	}

	_, selectorless := atomicStatusStartLineage(t, repo)
	if !bytes.Equal(fresh, selectorless) {
		t.Fatalf("selectorless STATUS changed beside corrupt authority:\n%s\n%s", fresh, selectorless)
	}
	after, err := os.ReadFile(corruptPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("selectorless STATUS touched the corrupt authority")
	}

	status := explicitLineageStatus(t, repo, corrupt)
	if status.Applicability != reviewtransaction.TargetApplicabilityCorrupted {
		t.Fatalf("applicability = %q", status.Applicability)
	}
	if status.NextTransition == nil || status.NextTransition.Kind != "stop" ||
		status.NextTransition.ReasonCode != "corrupted_or_unverifiable_authority" {
		t.Fatalf("next transition = %#v", status.NextTransition)
	}
}

func TestAtomicStartExplicitStatusCollectsCompactMediumAndHighLenses(t *testing.T) {
	cases := []struct {
		name       string
		path       string
		contents   string
		wantLenses int
	}{
		{name: "medium", path: "internal/atomic.go", contents: "package atomic\n", wantLenses: 1},
		{name: "high", path: "scripts/atomic.sh", contents: "#!/bin/sh\necho atomic\n", wantLenses: 4},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reviewEnabledHome(t)
			repo := initReviewCLIRepo(t)
			writeReviewStartCandidate(t, repo, tc.path, tc.contents, 0o644)
			started := atomicStartV2(t, repo, "compact-status-"+tc.name)
			if len(started.SelectedLenses) != tc.wantLenses {
				t.Fatalf("selected lenses = %v, want %d", started.SelectedLenses, tc.wantLenses)
			}
			status := explicitLineageStatus(t, repo, started.LineageID)
			if status.Authority == nil || status.Authority.State != reviewtransaction.StateReviewing {
				t.Fatalf("status authority = %#v", status.Authority)
			}
			next := status.NextTransition
			if next == nil || next.Kind != "collect" || next.ReasonCode != "reviewer_results_required" {
				t.Fatalf("next transition = %#v", next)
			}
			if next.Collect == nil || len(next.Collect.Inputs) != tc.wantLenses {
				t.Fatalf("collect = %#v, want %d inputs", next.Collect, tc.wantLenses)
			}
		})
	}
}

func TestAtomicStartDisabledPersistsNothing(t *testing.T) {
	reviewModeHome(t)
	repo := initReviewCLIRepo(t)
	writeAtomicStartDocumentationCandidate(t, repo)
	if err := RunReviewMode([]string{"disable", "--scope", "global", "--cwd", repo}, &bytes.Buffer{}); err != nil {
		t.Fatalf("disable review mode: %v", err)
	}
	if err := RunReviewFacadeStart([]string{"--cwd", repo, "--lineage", "disabled-compact-start"}, &bytes.Buffer{}); err == nil {
		t.Fatal("START succeeded with review mode disabled")
	}
	if _, err := atomicCompactStartStore(t, repo, "disabled-compact-start").Load(); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("load disabled lineage = %v, want not exist", err)
	}
}
