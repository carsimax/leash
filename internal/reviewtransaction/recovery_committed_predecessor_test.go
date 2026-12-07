package reviewtransaction

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A selectorless committed base-diff candidate binds to a stale
// correction_required lineage only when that lineage's frozen current
// candidate is in HEAD's first-parent ancestry, stopping at its frozen base
// (#2345). Failures to resolve that ancestry surface as errors.

// committedCandidateSource is a small Go file whose first function returns
// value; the other functions keep the diff from being trivial.
func committedCandidateSource(value int) string {
	return "package candidate\n\nfunc value() int {\n\treturn " + string(rune('0'+value)) +
		"\n}\n\nfunc other() int {\n\treturn 2\n}\n\nfunc third() int {\n\treturn 3\n}\n\nfunc fourth() int {\n\treturn 4\n}\n"
}

func commitCandidate(t *testing.T, repo string, value int, message string) {
	t.Helper()
	writeSnapshotFile(t, repo, "candidate.go", committedCandidateSource(value))
	gitSnapshot(t, repo, "add", "candidate.go")
	gitSnapshot(t, repo, "commit", "-qm", message)
}

func cleanLensResults(lenses []string) []LensResult {
	results := make([]LensResult, len(lenses))
	for index, lens := range lenses {
		results[index] = LensResult{Lens: lens, Findings: []Finding{}, Evidence: []string{"reviewed"}}
	}
	return results
}

func TestRecoveryCommittedCorrectionsRequireMatchingPredecessor(t *testing.T) {
	requireSnapshotGit(t)
	repo := initSnapshotRepo(t)
	ctx := t.Context()
	commit0 := strings.TrimSpace(gitSnapshot(t, repo, "rev-parse", "HEAD"))
	commit0Tree := strings.TrimSpace(gitSnapshot(t, repo, "rev-parse", "HEAD^{tree}"))
	target := Target{Kind: TargetBaseDiff, BaseRef: commit0Tree, IntendedUntracked: []string{}}

	commitCandidate(t, repo, 1, "stale candidate")
	stale := newCompactFixtureStateForTarget(t, repo, "stale-correction", target)
	if len(stale.SelectedLenses) == 0 {
		t.Fatal("stale fixture selected no lens")
	}
	staleOriginalLines := stale.OriginalChangedLines
	stale, staleStore := startReviewingCompactFixture(t, repo, stale)
	results := cleanLensResults(stale.SelectedLenses)
	results[0].Findings = []Finding{{
		ID:        "R3-001",
		Lens:      stale.SelectedLenses[0],
		Location:  "candidate.go:4",
		Severity:  "CRITICAL",
		Claim:     "wrong value",
		ProofRefs: []string{"candidate.go:4 changed hunk"},
	}}
	stale, record := captureAndCompleteCompactReview(t, staleStore, stale, CompactReviewInput{
		LensResults:     results,
		Classifications: []FindingEvidence{{FindingID: "R3-001", Class: EvidenceDeterministic, Causality: CausalIntroduced, Proof: "changed hunk"}},
		RefuterOutcomes: []EvidenceResult{},
	})
	if stale.State != StateCorrectionRequired {
		t.Fatalf("stale state = %q, want %q", stale.State, StateCorrectionRequired)
	}
	revision, err := staleStore.Replace(record.Revision, "review/complete-review", stale)
	if err != nil {
		t.Fatalf("persist stale review: %v", err)
	}
	// Only a forecasted correction is eligible for predecessor binding.
	if err := stale.BeginCorrection(1); err != nil {
		t.Fatalf("begin correction: %v", err)
	}
	if _, err := staleStore.Replace(revision, "review/begin-fix", stale); err != nil {
		t.Fatalf("persist begin fix: %v", err)
	}

	gitSnapshot(t, repo, "reset", "--hard", commit0)

	commitCandidate(t, repo, 5, "approved delivery")
	approved := newCompactFixtureStateForTarget(t, repo, "approved-lineage", target)
	if len(approved.SelectedLenses) == 0 {
		t.Fatal("approved fixture selected no lens")
	}
	approved, approvedStore := startReviewingCompactFixture(t, repo, approved)
	approved, record = captureAndCompleteCompactReview(t, approvedStore, approved, CompactReviewInput{
		LensResults:     cleanLensResults(approved.SelectedLenses),
		Classifications: []FindingEvidence{},
		RefuterOutcomes: []EvidenceResult{},
	})
	if approved.State == StateValidating {
		if err := approved.CloseCleanReviewOnLastEvent(); err != nil {
			t.Fatalf("close clean review: %v", err)
		}
	}
	if approved.State != StateApproved {
		t.Fatalf("approved state = %q", approved.State)
	}
	if _, err := approvedStore.Replace(record.Revision, "review/complete-review", approved); err != nil {
		t.Fatalf("persist approved review: %v", err)
	}

	commitCandidate(t, repo, 6, "small unrelated follow-up")

	corrections, err := selectorlessCommittedBaseDiffCorrections(ctx, repo)
	if err != nil {
		t.Fatalf("selectorless corrections: %v", err)
	}
	if len(corrections) != 0 {
		bound := make([]string, 0, len(corrections))
		for _, correction := range corrections {
			bound = append(bound, correction.lineage)
		}
		t.Fatalf("unrelated history bound lineages %v", bound)
	}

	status, err := AssessTargetStatus(ctx, repo, TargetStatusRequest{
		Target: Target{Kind: TargetCurrentChanges, IntendedUntracked: []string{}},
	})
	if err != nil {
		t.Fatalf("assess status: %v", err)
	}
	if status.Applicability != TargetApplicabilityUnrelated || status.Action != TargetStatusActionStart || status.LineageID != "" {
		t.Fatalf("status = %q/%q lineage %q", status.Applicability, status.Action, status.LineageID)
	}

	builder := SnapshotBuilder{Repo: repo}
	followUp, err := builder.Build(ctx, Target{Kind: TargetBaseDiff, BaseRef: "HEAD~1", IntendedUntracked: []string{}})
	if err != nil {
		t.Fatalf("build follow-up diff: %v", err)
	}
	_, lines, err := builder.ClassifySnapshotRisk(ctx, followUp)
	if err != nil {
		t.Fatalf("classify follow-up: %v", err)
	}
	if lines != 2 || lines >= staleOriginalLines {
		t.Fatalf("follow-up lines = %d, stale original %d", lines, staleOriginalLines)
	}
}

func TestRecoveryCommittedPredecessorResolve(t *testing.T) {
	requireSnapshotGit(t)

	t.Run("root commit has no predecessor", func(t *testing.T) {
		repo := initSnapshotRepo(t)
		hasParent, err := selectorlessCommittedBaseDiffHasParentCommit(t.Context(), repo)
		if err != nil || hasParent {
			t.Fatalf("has parent = %v, err %v; want false, nil", hasParent, err)
		}
		corrections, err := selectorlessCommittedBaseDiffCorrections(t.Context(), repo)
		if err != nil || len(corrections) != 0 {
			t.Fatalf("corrections = %d, err %v", len(corrections), err)
		}
	})

	t.Run("real resolve failure fails closed", func(t *testing.T) {
		repo := initSnapshotRepo(t)
		writeSnapshotFile(t, repo, "extra.txt", "extra\n")
		gitSnapshot(t, repo, "add", "extra.txt")
		gitSnapshot(t, repo, "commit", "-qm", "second")
		head := filepath.Join(repo, ".git", "HEAD")
		original, err := os.ReadFile(head)
		if err != nil {
			t.Fatalf("read HEAD: %v", err)
		}
		t.Cleanup(func() { _ = os.WriteFile(head, original, 0o644) })
		if err := os.WriteFile(head, []byte("this is not a valid ref\n"), 0o644); err != nil {
			t.Fatalf("corrupt HEAD: %v", err)
		}
		if _, err := selectorlessCommittedBaseDiffAncestors(t.Context(), repo); err == nil {
			t.Fatal("ancestor walk ignored a broken HEAD")
		}
	})
}

func TestRecoveryCommittedMatchedPredecessorWalksAncestry(t *testing.T) {
	ancestors := []selectorlessCommittedBaseDiffAncestor{
		{commit: "c2", tree: "t2"},
		{commit: "c1", tree: "t1"},
		{commit: "c0", tree: "t0"},
	}
	var state CompactState
	state.CurrentSnapshot.CandidateTree = "t1"
	state.InitialSnapshot.BaseTree = "t0"
	if got := selectorlessCommittedBaseDiffMatchedPredecessor(ancestors, state); got != "t1" {
		t.Fatalf("matched = %q, want t1", got)
	}
	state.CurrentSnapshot.CandidateTree = "unrelated"
	if got := selectorlessCommittedBaseDiffMatchedPredecessor(ancestors, state); got != "" {
		t.Fatalf("matched = %q, want none", got)
	}
}

func TestRecoveryCommittedAncestorsWalkSeveralCommits(t *testing.T) {
	requireSnapshotGit(t)
	repo := initSnapshotRepo(t)
	trees := map[string]string{}
	for _, name := range []string{"a", "b", "c"} {
		writeSnapshotFile(t, repo, name+".txt", name+"\n")
		gitSnapshot(t, repo, "add", name+".txt")
		gitSnapshot(t, repo, "commit", "-qm", name)
		trees[name] = strings.TrimSpace(gitSnapshot(t, repo, "rev-parse", "HEAD^{tree}"))
	}
	ancestors, err := selectorlessCommittedBaseDiffAncestors(t.Context(), repo)
	if err != nil {
		t.Fatalf("ancestors: %v", err)
	}
	if len(ancestors) < 2 {
		t.Fatalf("ancestors = %d, want at least 2", len(ancestors))
	}
	if ancestors[0].tree != trees["b"] || ancestors[1].tree != trees["a"] {
		t.Fatalf("ancestor trees = %q, %q; want b then a", ancestors[0].tree, ancestors[1].tree)
	}
}
