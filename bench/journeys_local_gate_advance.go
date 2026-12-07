package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

// Journey j86: a reviewed B0-to-C0 base-diff receipt must survive a disjoint
// parent advance B0-to-B1 that is merged locally into C0 through a bare
// origin under the sandbox home.

const (
	approvedBaseDiffLocalMergeJourneyID = "j86-approved-base-diff-local-parent-merge-preserves-approved-receipt"
	approvedBaseDiffLocalMergeLineage   = "approved-base-diff-local-merge"
	approvedBaseDiffLocalMergePath      = "internal/auth/session.go"
	approvedBaseDiffLocalMergeAdvance   = "docs/parent-advance.md"
)

// b8LocalMergeKey names a Scratch slot of the j86 fixtures.
func b8LocalMergeKey(name string) string {
	return "approved-base-diff-local-merge-" + name
}

func localGateBaseAdvanceJourneys() []Journey {
	finalize := func(extra ...string) func(*Sandbox) ([]string, error) {
		parts := append([]string{"review", "finalize", "--lineage", approvedBaseDiffLocalMergeLineage}, extra...)
		return productArgs(parts...)
	}
	return []Journey{{
		ID:     approvedBaseDiffLocalMergeJourneyID,
		Title:  "An approved base-diff receipt survives a disjoint local parent merge",
		Source: "issue #2388: explicit base-ref preserves the approved B0-to-C0 receipt when a disjoint B0-to-B1 parent advance is merged into C0",
		Review: reviewOptedIn,
		Steps: []Step{
			{Name: "fixture: local bare origin, B0, and committed high-risk child C0 on P", Fixture: approvedBaseDiffLocalMergeFixture},
			{Name: "negotiate and execute committed base-diff START against B0", Requires: statusCapability, Composite: startApprovedBaseDiffLocalMerge},
			{Name: "capture every selected high-risk lens", Requires: captureResultCapability, Composite: captureApprovedBaseDiffLocalMergeLenses},
			{Name: "finalize captured lens results", Requires: finalizeResultsCapability, Args: finalize("--captured-results=true")},
			{Name: "finalize requests evidence", Requires: finalizeCapability, Args: finalize()},
			{Name: "capture final evidence", Requires: captureEvidenceCapability, Composite: captureApprovedBaseDiffLocalMergeEvidence},
			{Name: "finalize the approved receipt", Requires: finalizeEvidenceCapability, Args: finalize("--captured-evidence=true")},
			{Name: "prove the approved receipt is bound to B0, C0, and P", Requires: statusCapability, Composite: proveApprovedBaseDiffLocalMergeReceipt},
			{Name: "fixture: sibling advances origin/main to B1 and local no-commit merge proves B1-to-M", Fixture: advanceParentDisjointlyAndStageMerge},
			{Name: "pre-commit allows the explicit B1 staged target", Requires: validateCapability, Args: approvedBaseDiffLocalMergeGateArgs("pre-commit"), After: requireReviewedSupersetPrePushAllow},
			{Name: "fixture: commit the proven merge tree M", Fixture: commitStaged("merge disjoint parent advance")},
			{Name: "STATUS keeps the approved receipt and prints pre-push validation", Requires: statusCapability, Composite: executeApprovedBaseDiffLocalMergePrePush},
		},
	}}
}

// approvedBaseDiffLocalMergeFixture builds B0 on a repository with a bare
// origin and commits the high-risk child C0 on top of it, leaving origin's
// main at B0.
func approvedBaseDiffLocalMergeFixture(sandbox *Sandbox) error {
	if err := baseRepoWithRemote(sandbox); err != nil {
		return err
	}
	if err := b8RecordRefs(sandbox, map[string]string{"b0": "HEAD", "b0-tree": "HEAD^{tree}"}); err != nil {
		return err
	}
	if err := stageAuthCode(sandbox); err != nil {
		return err
	}
	if err := sandbox.git(sandbox.Repo, "commit", "-qm", "reviewed high-risk delivery"); err != nil {
		return err
	}
	return b8RecordRefs(sandbox, map[string]string{"c0": "HEAD", "c0-tree": "HEAD^{tree}"})
}

// b8RecordRefs resolves each revision in Repo and stores it under its j86
// Scratch key. Map iteration makes the rev-parse order vary.
func b8RecordRefs(sandbox *Sandbox, refs map[string]string) error {
	if sandbox.Scratch == nil {
		sandbox.Scratch = map[string]string{}
	}
	for key, rev := range refs {
		value, err := gitOut(sandbox, sandbox.Repo, "rev-parse", rev)
		if err != nil {
			return err
		}
		sandbox.Scratch[b8LocalMergeKey(key)] = value
	}
	return nil
}

// advanceParentDisjointlyAndStageMerge advances origin's main to B1 from a
// sibling clone, then merges it into C0 without committing and proves that the
// staged tree M carries exactly the reviewed B0-to-C0 change on top of B1.
func advanceParentDisjointlyAndStageMerge(sandbox *Sandbox) error {
	sibling := filepath.Join(sandbox.Root, "parent-advance")
	if err := sandbox.git(sandbox.Root, "clone", "-q", sandbox.Remote, sibling); err != nil {
		return err
	}
	for _, args := range [][]string{
		{"checkout", "-q", "-B", "main", "origin/main"},
		{"config", "user.email", "bench@example.invalid"},
		{"config", "user.name", "Bench"},
	} {
		if err := sandbox.git(sibling, args...); err != nil {
			return err
		}
	}
	if err := sandbox.write(filepath.Join(sibling, approvedBaseDiffLocalMergeAdvance), "# parent advance\n"); err != nil {
		return err
	}
	if err := sandbox.git(sibling, "add", "--", approvedBaseDiffLocalMergeAdvance); err != nil {
		return err
	}
	if err := sandbox.git(sibling, "commit", "-qm", "advance parent"); err != nil {
		return err
	}
	b1, err := gitOut(sandbox, sibling, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	if err := sandbox.git(sibling, "push", "-q", "origin", "HEAD:main"); err != nil {
		return err
	}

	repo := sandbox.Repo
	if err := sandbox.git(repo, "fetch", "-q", "origin", "main"); err != nil {
		return err
	}
	c0 := sandbox.Scratch[b8LocalMergeKey("c0")]
	b0 := sandbox.Scratch[b8LocalMergeKey("b0")]
	head, err := gitOut(sandbox, repo, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	if head != c0 {
		return fmt.Errorf("HEAD before merge = %q, want C0 %q", head, c0)
	}
	if err := sandbox.git(repo, "merge", "-q", "--no-commit", "--no-ff", "origin/main"); err != nil {
		return err
	}
	mergeHead, err := gitOut(sandbox, repo, "rev-parse", "MERGE_HEAD")
	if err != nil {
		return err
	}
	if mergeHead != b1 {
		return fmt.Errorf("MERGE_HEAD = %q, want B1 %q", mergeHead, b1)
	}
	m, err := gitOut(sandbox, repo, "write-tree")
	if err != nil {
		return err
	}
	clean, err := gitOut(sandbox, repo, "merge-tree", "--write-tree", b1, c0)
	if err != nil {
		return err
	}
	if m != clean {
		return fmt.Errorf("staged merge tree M = %q, want conflict-free merge-tree %q", m, clean)
	}

	patches := []string{}
	for _, pair := range [][2]string{{b0, c0}, {b1, m}} {
		names, err := gitOut(sandbox, repo, "diff", "--name-only", pair[0], pair[1])
		if err != nil {
			return err
		}
		if names != approvedBaseDiffLocalMergePath {
			return fmt.Errorf("reviewed path identity %s..%s = %q", pair[0], pair[1], names)
		}
		patch, err := gitOut(sandbox, repo, "diff", "--binary", "--full-index", "--no-ext-diff", pair[0], pair[1], "--")
		if err != nil {
			return err
		}
		if len(patches) == 0 {
			sandbox.Scratch[b8LocalMergeKey("patch")] = patch
		}
		patches = append(patches, patch)
	}
	if patches[0] != patches[1] {
		return fmt.Errorf("B0-to-C0 patch does not equal B1-to-M")
	}
	advanced, err := gitOut(sandbox, repo, "diff", "--name-only", b0, b1)
	if err != nil {
		return err
	}
	if advanced != approvedBaseDiffLocalMergeAdvance {
		return fmt.Errorf("parent advance paths = %q, want %q", advanced, approvedBaseDiffLocalMergeAdvance)
	}
	sandbox.Scratch[b8LocalMergeKey("b1")] = b1
	sandbox.Scratch[b8LocalMergeKey("m")] = m
	return nil
}

// approvedBaseDiffLocalMergeSelectors binds a STATUS read to the j86 lineage
// and the recorded B0.
func approvedBaseDiffLocalMergeSelectors(r *journeyRun, extra ...string) []string {
	selectors := []string{"--lineage", approvedBaseDiffLocalMergeLineage, "--base-ref", r.sandbox.Scratch[b8LocalMergeKey("b0")]}
	return append(selectors, extra...)
}

// approvedBaseDiffLocalMergeGateArgs validates gate against the recorded B1,
// read from Scratch when the step runs.
func approvedBaseDiffLocalMergeGateArgs(gate string) func(*Sandbox) ([]string, error) {
	return func(sandbox *Sandbox) ([]string, error) {
		return productArgs("review", "validate", "--gate", gate, "--lineage", approvedBaseDiffLocalMergeLineage,
			"--base-ref", sandbox.Scratch[b8LocalMergeKey("b1")])(sandbox)
	}
}

func startApprovedBaseDiffLocalMerge(r *journeyRun) error {
	status, err := readStatusFor(r, approvedBaseDiffLocalMergeSelectors(r)...)
	if err != nil {
		return err
	}
	if status.NextTransition.Kind != "execute" || status.NextTransition.Execute.Operation != "review.start" {
		return fmt.Errorf("committed base-diff START transition = %+v", status.NextTransition)
	}
	observation, err := runPrintedTransition(r, status)
	if err != nil {
		return err
	}
	if observation.ExitCode != 0 {
		return fmt.Errorf("committed base-diff START exited %d: %s", observation.ExitCode, firstLine(observation.Stderr))
	}
	if err := rememberLineage(r.sandbox, observation); err != nil {
		return err
	}
	if r.sandbox.Lineage != approvedBaseDiffLocalMergeLineage {
		return fmt.Errorf("START lineage = %q, want %q", r.sandbox.Lineage, approvedBaseDiffLocalMergeLineage)
	}
	return nil
}

func captureApprovedBaseDiffLocalMergeLenses(r *journeyRun) error {
	return captureAllLensesFor(r, approvedBaseDiffLocalMergeSelectors(r)...)
}

func captureApprovedBaseDiffLocalMergeEvidence(r *journeyRun) error {
	return captureFinalEvidenceFor(r, approvedBaseDiffLocalMergeSelectors(r)...)
}

// proveApprovedBaseDiffLocalMergeReceipt reads the receipt projection and
// requires it to bind the approved lineage to B0's tree, C0's tree and the one
// reviewed path.
func proveApprovedBaseDiffLocalMergeReceipt(r *journeyRun) error {
	scratch := r.sandbox.Scratch
	observation := r.run(productArgsFor(r, "review", "status", "--contract", reviewContractV2, "--next-transition",
		"--lineage", approvedBaseDiffLocalMergeLineage, "--base-ref", scratch[b8LocalMergeKey("b0")]), false)
	var status reviewedSupersetStatus
	decodeErr := json.Unmarshal([]byte(strings.TrimSpace(observation.Stdout)), &status)
	proven := observation.ExitCode == 0 && decodeErr == nil &&
		status.Authority != nil &&
		status.Authority.LineageID == approvedBaseDiffLocalMergeLineage &&
		status.Authority.State == "approved" &&
		status.Receipt.Status == "present" && status.Receipt.Identity != "" &&
		status.Projection.BaseTree == scratch[b8LocalMergeKey("b0-tree")] &&
		status.Projection.CurrentCandidateTree == scratch[b8LocalMergeKey("c0-tree")] &&
		len(status.Projection.Paths) == 1 && status.Projection.Paths[0] == approvedBaseDiffLocalMergePath
	if !proven {
		return fmt.Errorf("approved B0/C0/P receipt was not proven: exit=%d status=%+v stderr=%s",
			observation.ExitCode, status, firstLine(observation.Stderr))
	}
	return nil
}

// executeApprovedBaseDiffLocalMergePrePush asks STATUS for pre-push against B1
// after the merge commit and runs the validation it prints.
func executeApprovedBaseDiffLocalMergePrePush(r *journeyRun) error {
	status, err := readStatusFor(r, "--lineage", approvedBaseDiffLocalMergeLineage, "--gate", "pre-push",
		"--base-ref", r.sandbox.Scratch[b8LocalMergeKey("b1")])
	if err != nil {
		return err
	}
	next := status.NextTransition
	if next.Kind != "execute" || next.Execute.Operation != "review.validate" || status.executeArgument("gate") != "pre-push" {
		return fmt.Errorf("post-merge STATUS transition = %+v, want approved pre-push validation", next)
	}
	observation, err := runPrintedTransition(r, status)
	if err != nil {
		return err
	}
	return requireReviewedSupersetPrePushAllow(r.sandbox, observation)
}
