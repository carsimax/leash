package cli

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// TestBaseRefWithoutCommittedOnlyCannotFreezeTrackedWorkspace drives the real
// binary to show that a base-diff target means HEAD plus selected untracked
// paths, never the tracked workspace: STATUS ignores a missing
// --committed-only, a negotiated START without it is invalid, a plain START
// without it is refused on a dirty worktree, only --workspace-overlay projects
// workspace content, and a clean worktree still freezes a base-diff at HEAD.
func TestBaseRefWithoutCommittedOnlyCannotFreezeTrackedWorkspace(t *testing.T) {
	reviewEnabledHome(t)
	binary := buildReviewProbeBinary(t)
	probe := func(repo string, args ...string) []byte {
		t.Helper()
		stdout, stderr, exit := invokeReviewProbe(t, binary, repo, args...)
		if exit != 0 || stderr != "" {
			t.Fatalf("review %q: exit=%d stderr=%q\n%s", args, exit, stderr, stdout)
		}
		return stdout
	}

	repo := initReviewCLIRepo(t)
	base := k18HeadSHA(t, repo)
	writeReviewStartCandidate(t, repo, "docs/committed.md", "# Committed\n", 0o644)
	runReviewCLIGit(t, repo, "commit", "-qm", "committed range")
	head := k18TrimmedGit(t, repo, "rev-parse", "HEAD^{tree}")
	writeReviewStartCandidate(t, repo, "tracked.txt", "staged workspace content\n", 0o644)
	runReviewCLIGit(t, repo, "add", "tracked.txt")
	writeReviewStartCandidate(t, repo, "tracked.txt", "unstaged workspace content\n", 0o644)

	// 1. Inventory before any scope probe.
	before := probe(repo, "status")

	// 2. --committed-only is implied by --base-ref on STATUS.
	args := []string{"status", "--contract=" + ReviewIntegrationContractV2, "--next-transition=true", "--agent=claude-code", "--base-ref=" + base}
	without := probe(repo, args...)
	with := probe(repo, append(slices.Clone(args), "--committed-only=true")...)
	if !bytes.Equal(without, with) {
		t.Fatalf("omitting --committed-only changed the response:\nwithout: %s\nwith: %s", without, with)
	}

	// 3. The offer is a committed-only START over the committed path.
	var offered ReviewTargetStatusResult
	decodeStrictReviewJSON(t, without, &offered)
	next := offered.NextTransition
	if offered.Authority != nil || offered.Projection.Kind != reviewtransaction.TargetBaseDiff ||
		offered.Projection.CurrentCandidateTree != head || !slices.Equal(offered.Projection.Paths, []string{"docs/committed.md"}) ||
		next == nil || next.ReasonCode != "fresh_target_ready" || next.Execute == nil || next.Execute.Operation != "review.start" {
		t.Fatalf("base-ref STATUS did not offer a committed-only START: %s", without)
	}
	t.Logf("base-ref STATUS offered %s", next.Execute.Command)

	// 4. The negotiated START without --committed-only is an invalid request.
	words := invocationArgs(t, next.Execute.Command)
	reduced := []string{words[0]}
	dropped := 0
	for _, word := range words[1:] {
		if word == "--committed-only" || word == "--committed-only=true" {
			dropped++
			continue
		}
		reduced = append(reduced, word)
	}
	if dropped != 1 {
		t.Fatalf("base-ref STATUS did not render exactly one --committed-only option: %v", words)
	}
	stdout, stderr, exit := invokeReviewProbe(t, binary, repo, reduced...)
	failure := decodeReviewIntegrationFailure(t, stdout)
	if failure.Code != "invalid_request" || failure.MutationOutcome != ReviewMutationNotStarted ||
		failure.Cause != "negotiated base-diff START requires exactly --base-ref and --committed-only" ||
		exit != 1 || stderr != "Error: The negotiated review request is invalid. [invalid_request]\n" {
		t.Fatalf("negotiated START without --committed-only: exit=%d stderr=%q\n%s", exit, stderr, stdout)
	}
	t.Logf("negotiated START without --committed-only refused: %s", failure.Cause)

	// 5. A plain START without --committed-only refuses the dirty worktree.
	stdout, stderr, exit = invokeReviewProbe(t, binary, repo, "start", "--base-ref="+base)
	message, _, _ := strings.Cut(strings.TrimSuffix(stderr, "\n"), " A defect report was saved at ")
	if message != "Error: review start with --base-ref omits dirty tracked changes; rerun with --committed-only to acknowledge committed-only review scope" ||
		exit != 1 || len(stdout) != 0 {
		t.Fatalf("plain START without --committed-only: exit=%d stderr=%q\n%s", exit, stderr, stdout)
	}
	t.Logf("plain START without --committed-only refused: %s", message)

	// 6. Only the explicit overlay projects tracked workspace content.
	overlayOut := probe(repo, append(slices.Clone(args), "--workspace-overlay=true")...)
	var overlay ReviewTargetStatusResult
	decodeStrictReviewJSON(t, overlayOut, &overlay)
	if overlay.Authority != nil || overlay.Projection.Kind != reviewtransaction.TargetBaseWorkspaceOverlay ||
		overlay.Projection.CurrentCandidateTree == head ||
		!slices.Equal(overlay.Projection.Paths, []string{"docs/committed.md", "tracked.txt"}) {
		t.Fatalf("explicit overlay did not project tracked workspace content: %s", overlayOut)
	}
	t.Logf("explicit overlay projected %v", overlay.Projection.Paths)

	// 7. None of the probes changed the authority inventory.
	if after := probe(repo, "status"); !bytes.Equal(before, after) {
		t.Errorf("scope probes changed the authority inventory:\nbefore: %s\nafter: %s", before, after)
	}

	clean := initReviewCLIRepo(t)
	cleanBase := k18HeadSHA(t, clean)
	writeReviewStartCandidate(t, clean, "docs/committed.md", "# Committed\n", 0o644)
	runReviewCLIGit(t, clean, "commit", "-qm", "clean committed range")
	cleanHead := k18TrimmedGit(t, clean, "rev-parse", "HEAD^{tree}")

	// 8. On a clean worktree a plain START approves the committed range.
	stdout, stderr, exit = invokeReviewProbe(t, binary, clean, "start", "--base-ref="+cleanBase)
	if exit != 0 || stderr != "" {
		t.Fatalf("plain START on a clean worktree: exit=%d stderr=%q\n%s", exit, stderr, stdout)
	}
	var started ReviewFacadeStartResult
	decodeStrictReviewJSON(t, stdout, &started)
	if started.LineageID == "" || started.State != reviewtransaction.StateApproved {
		t.Fatalf("plain START without --committed-only did not approve the clean committed range: %s", stdout)
	}

	// 9. Its bound STATUS shows a base-diff frozen at HEAD.
	stdout, stderr, exit = invokeReviewProbe(t, binary, clean, "status", "--contract="+ReviewIntegrationContractV2,
		"--next-transition=true", "--agent=claude-code", "--base-ref="+cleanBase, "--lineage="+started.LineageID)
	if exit != 0 || stderr != "" {
		t.Fatalf("bound STATUS after plain START: exit=%d stderr=%q\n%s", exit, stderr, stdout)
	}
	var bound ReviewTargetStatusResult
	decodeStrictReviewJSON(t, stdout, &bound)
	if bound.Authority == nil || bound.Authority.LineageID != started.LineageID || bound.Authority.State != reviewtransaction.StateApproved ||
		bound.TargetIdentity != started.TargetIdentity || bound.Projection.InitialSnapshotIdentity != started.TargetIdentity ||
		bound.Projection.Kind != reviewtransaction.TargetBaseDiff || bound.Projection.CurrentCandidateTree != cleanHead {
		t.Fatalf("plain START without --committed-only did not freeze a base-diff at HEAD: %s", stdout)
	}
	t.Logf("plain START froze %s at %s", bound.Projection.Kind, cleanHead)
}

// TestSelectorlessStatusResumesCommittedRangeApprovedAcknowledgement checks
// that an approved committed-range lineage keeps offering its exact
// acknowledgement on a lineage-bound STATUS after the named base moved, and
// that running it burns the authority (#569).
func TestSelectorlessStatusResumesCommittedRangeApprovedAcknowledgement(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	runReviewCLIGit(t, repo, "branch", "frozen-base", "HEAD")
	writeReviewStartCandidate(t, repo, "candidate.go", k18CandidateV1, 0o644)
	runReviewCLIGit(t, repo, "add", "candidate.go")
	runReviewCLIGit(t, repo, "commit", "-qm", "candidate")

	const lineage = "committed-range-approved-acknowledgement"
	started := k18LegacyStart(t, "--cwd", repo, "--lineage", lineage, "--base-ref", "frozen-base", "--committed-only")
	if len(started.SelectedLenses) == 0 {
		t.Fatalf("committed base-diff START selected no lenses: %s", k18JSON(started))
	}
	var lastOut bytes.Buffer
	for order := range started.SelectedLenses {
		lastOut.Reset()
		captureCleanCLIReviewerResult(t, repo, started, order, &lastOut)
	}

	var closure reviewLastEventClosureResult
	decodeStrictReviewJSON(t, lastOut.Bytes(), &closure)
	if closure.State != reviewtransaction.StateApproved || closure.Acknowledgement == nil {
		t.Fatalf("committed base-diff final capture closure = %s, want approved with a pending acknowledgement", lastOut.String())
	}
	expected, err := reviewTransitionArgumentMap(closure.Acknowledgement.Arguments, closure.Acknowledgement.Operation)
	if err != nil {
		t.Fatalf("closure acknowledgement arguments: %v", err)
	}

	runReviewCLIGit(t, repo, "branch", "-f", "frozen-base", "HEAD")
	var out bytes.Buffer
	if err := RunReview([]string{"status", "--cwd", repo, "--contract", ReviewIntegrationContractV2, "--next-transition", "--lineage", lineage}, &out); err != nil {
		t.Fatalf("selectorless committed-range approved status: %v\n%s", err, out.String())
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, out.Bytes(), &status)
	if status.Authority == nil || status.Authority.LineageID != lineage || status.Authority.State != reviewtransaction.StateApproved {
		t.Fatalf("selectorless committed-range status authority = %s", k18JSON(status.Authority))
	}
	next := status.NextTransition
	if next == nil || next.Kind != reviewNextTransitionExecute || next.Execute == nil || next.Execute.Operation != "review.acknowledge-approved" {
		t.Fatalf("selectorless committed-range status next transition = %s", k18JSON(next))
	}
	offered, err := reviewTransitionArgumentMap(next.Execute.Arguments, next.Execute.Operation)
	if err != nil {
		t.Fatalf("status acknowledgement arguments: %v", err)
	}
	for _, name := range []string{"lineage", "target", "expected-revision", "token"} {
		if offered[name] != expected[name] {
			t.Fatalf("selectorless status acknowledge-approved argument %q = %s, want %s (from the terminal capture closure)", name, offered[name], expected[name])
		}
	}

	var ackOut bytes.Buffer
	if err := RunReview(k18StatusTokens(next.Execute), &ackOut); err != nil {
		t.Fatalf("run status-offered acknowledge-approved: %v\n%s", err, ackOut.String())
	}
	store, err := reviewtransaction.CompactAuthoritativeStore(t.Context(), repo, lineage)
	if err != nil {
		t.Fatalf("open compact store: %v", err)
	}
	assertApprovedCompactAuthorityBurned(t, store, lineage)
}
