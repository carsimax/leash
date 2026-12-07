package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// k18AckMode selects which checks an acknowledgement performs before and
// after it runs the offered acknowledge-approved transition.
type k18AckMode int

const (
	// k18AckMatrix checks the reason, the status target, and that the
	// acknowledged target becomes terminal afterwards.
	k18AckMatrix k18AckMode = iota
	// k18AckOverlap checks only the reason.
	k18AckOverlap
	// k18AckWindow checks nothing beyond an execute transition.
	k18AckWindow
)

// k18JSON renders a value for failure messages.
func k18JSON(value any) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprintf("%+v", value)
	}
	return string(encoded)
}

// k18OriginTrackingRepo returns a fresh repository whose origin/main and
// origin/HEAD both name the initial commit.
func k18OriginTrackingRepo(t *testing.T) string {
	t.Helper()
	repo := initReviewCLIRepo(t)
	runReviewCLIGit(t, repo, "update-ref", "refs/remotes/origin/main", "HEAD")
	runReviewCLIGit(t, repo, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	return repo
}

// k18BoundaryRepo enables review for the test and returns an origin-tracking
// repository.
func k18BoundaryRepo(t *testing.T) string {
	t.Helper()
	reviewEnabledHome(t)
	return k18OriginTrackingRepo(t)
}

// k18HeadSHA returns the commit HEAD names in repo.
func k18HeadSHA(t *testing.T, repo string) string {
	t.Helper()
	return strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", "HEAD"))
}

// k18BoundaryStatus runs a next-transition STATUS with the given selectors and
// strictly decodes it.
func k18BoundaryStatus(t *testing.T, repo string, selectors ...string) ReviewTargetStatusResult {
	t.Helper()
	args := append([]string{"status", "--cwd", repo, "--contract", ReviewIntegrationContractV2, "--next-transition"}, selectors...)
	var out bytes.Buffer
	if err := RunReview(args, &out); err != nil {
		t.Fatalf("STATUS %v: %v\n%s", selectors, err, out.String())
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, out.Bytes(), &status)
	return status
}

// k18BoundaryStartScope reports the START base-ref of result and whether it
// matches base with exactly the given projected paths.
func k18BoundaryStartScope(t *testing.T, result ReviewTargetStatusResult, base string, paths ...string) (string, bool) {
	t.Helper()
	if result.NextTransition == nil || result.NextTransition.Execute == nil {
		return "", false
	}
	actual := startTransitionArgumentValue(t, result, "base-ref")
	return actual, actual == base && slices.Equal(result.Projection.Paths, paths)
}

// k18AssertFreshBoundaryStart requires an authority-free START offer whose
// scope is base over paths, committed-only.
func k18AssertFreshBoundaryStart(t *testing.T, result ReviewTargetStatusResult, base string, paths ...string) {
	t.Helper()
	next := result.NextTransition
	if result.Authority != nil || next == nil || next.ReasonCode != "fresh_target_ready" || next.Execute == nil || next.Execute.Operation != "review.start" {
		t.Fatalf("expected a fresh START without authority for %v; got action %s, transition %s, authority %s",
			paths, result.Action, k18JSON(next), k18JSON(result.Authority))
	}
	if actual, ok := k18BoundaryStartScope(t, result, base, paths...); !ok {
		t.Errorf("START base-ref=%s paths=%v; want base-ref=%s paths=%v", actual, result.Projection.Paths, base, paths)
	}
	if value := startTransitionArgumentValue(t, result, "committed-only"); value != "true" {
		t.Errorf("START committed-only=%s; want true", value)
	}
}

// k18AcknowledgeBoundary acknowledges the approved lineage through the
// transition its lineage-bound STATUS offers.
func k18AcknowledgeBoundary(t *testing.T, repo, lineage, target string, mode k18AckMode, base string) {
	t.Helper()
	status := k18BoundaryStatus(t, repo, "--lineage", lineage)
	next := status.NextTransition
	offered := next != nil && next.Execute != nil
	if offered && mode != k18AckWindow && next.ReasonCode != "approved_acknowledgement_required" {
		offered = false
	}
	if offered && mode == k18AckMatrix && status.TargetIdentity != target {
		offered = false
	}
	if !offered {
		switch mode {
		case k18AckMatrix:
			t.Fatalf("no acknowledgement for %s: %s", target, k18JSON(next))
		case k18AckOverlap:
			t.Fatalf("no acknowledgement for %s..HEAD: %s", base, k18JSON(next))
		default:
			t.Fatalf("no acknowledgement offered: %s", k18JSON(next))
		}
	}
	runTransitionTokens(t, "acknowledge-approved", next.Execute.Arguments)
	if mode != k18AckMatrix {
		return
	}
	after := k18BoundaryStatus(t, repo)
	if after.TargetIdentity != target || after.Authority != nil || after.NextTransition == nil || after.NextTransition.ReasonCode != "target_already_acknowledged" {
		t.Fatalf("acknowledged target %s not terminal: target %s authority %s transition %s",
			target, after.TargetIdentity, k18JSON(after.Authority), k18JSON(after.NextTransition))
	}
}

// k18AcknowledgeBoundaryRange starts the offered range, captures a clean
// result for its first lens and acknowledges the approval.
func k18AcknowledgeBoundaryRange(t *testing.T, repo string, offered ReviewTargetStatusResult, mode k18AckMode, base string) {
	t.Helper()
	started := grantedDerivedRangeStart(t, repo, offered)
	started.TargetIdentity = offered.TargetIdentity
	var discarded bytes.Buffer
	captureCleanCLIReviewerResult(t, repo, started, 0, &discarded)
	k18AcknowledgeBoundary(t, repo, started.LineageID, offered.TargetIdentity, mode, base)
}

// k18CommitBoundaryFile adds path with contents as a new file, commits it as
// "update <path>" and returns the new HEAD commit.
func k18CommitBoundaryFile(t *testing.T, repo, path, contents string) string {
	t.Helper()
	writeReviewStartCandidate(t, repo, path, contents, 0o644)
	runReviewCLIGit(t, repo, "add", "--", path)
	runReviewCLIGit(t, repo, "commit", "-qm", "update "+path)
	return k18HeadSHA(t, repo)
}

// TestReviewCommittedRangeBoundaryMatrix walks successive acknowledgements and
// checks that explicit ranges stay independent of the selectorless boundary,
// which advances through every acknowledged range but not an escalation.
func TestReviewCommittedRangeBoundaryMatrix(t *testing.T) {
	rows := []struct {
		name     string
		escalate bool
	}{
		{name: "successive acknowledgements"},
		{name: "unresolved escalation", escalate: true},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			repo := k18BoundaryRepo(t)
			origin := k18HeadSHA(t, repo)

			a := k18CommitBoundaryFile(t, repo, "README.md", "# Fixture\n\nA sample project.\n")
			first := k18BoundaryStatus(t, repo)
			k18AssertFreshBoundaryStart(t, first, origin, "README.md")
			firstStarted := grantedDerivedRangeStart(t, repo, first)
			k18AcknowledgeBoundary(t, repo, firstStarted.LineageID, first.TargetIdentity, k18AckMatrix, "")

			b := k18CommitBoundaryFile(t, repo, "runtime/README.md", "# Example runtime\n\nThe sample uses mode A.\n")
			second := k18BoundaryStatus(t, repo)
			k18AssertFreshBoundaryStart(t, second, a, "runtime/README.md")
			if row.escalate {
				started := grantedDerivedRangeStart(t, repo, second)
				started.TargetIdentity = second.TargetIdentity
				findings := []facadeFinding{{
					Location:          "runtime/README.md:3",
					Severity:          "CRITICAL",
					Claim:             "Sample mode could be documented incorrectly; attribution is unresolved",
					ProofRefs:         []string{"runtime/README.md:3 does not establish which revision changed the mode"},
					EvidenceClass:     reviewtransaction.EvidenceInsufficient,
					CausalDisposition: reviewtransaction.CausalUnknown,
				}}
				var out bytes.Buffer
				captureCLIReviewerResultWithFindings(t, repo, started, 0, findings, &out)
				var closure reviewLastEventClosureResult
				decodeStrictReviewJSON(t, out.Bytes(), &closure)
				if closure.State != reviewtransaction.StateEscalated || closure.Acknowledgement != nil {
					t.Fatalf("unresolved reviewer verdict = %s, want escalated without acknowledgement: %s", closure.State, out.String())
				}
			} else {
				k18AcknowledgeBoundaryRange(t, repo, second, k18AckMatrix, a)
			}

			c := k18CommitBoundaryFile(t, repo, "prompts/README.md", "# Example prompts\n\nA greeting example.\n")
			t.Run("explicit branch point", func(t *testing.T) {
				explicit := k18BoundaryStatus(t, repo, "--base-ref", origin, "--committed-only")
				k18AssertFreshBoundaryStart(t, explicit, origin, "README.md", "prompts/README.md", "runtime/README.md")
				assessed := derivedRangeAssess(t, repo, origin)
				if assessed.Candidate.BaseRef != origin || assessed.ChangedPaths != 3 || assessed.Candidate.Consumed ||
					assessed.ReviewDue || assessed.ReviewDueReason != "under_budget" || assessed.NextTransition != nil {
					t.Fatalf("explicit ASSESS did not classify the full unconsumed range: %s", k18JSON(assessed))
				}
			})
			t.Run("selectorless", func(t *testing.T) {
				selectorless := k18BoundaryStatus(t, repo)
				if row.escalate {
					k18AssertFreshBoundaryStart(t, selectorless, a, "prompts/README.md", "runtime/README.md")
				} else {
					k18AssertFreshBoundaryStart(t, selectorless, b, "prompts/README.md")
				}
			})
			if row.escalate {
				return
			}

			fromA := k18BoundaryStatus(t, repo, "--base-ref", a, "--committed-only")
			k18AssertFreshBoundaryStart(t, fromA, a, "prompts/README.md", "runtime/README.md")
			k18AcknowledgeBoundaryRange(t, repo, fromA, k18AckMatrix, a)

			d := k18CommitBoundaryFile(t, repo, "runtime/example/README.md", "# Another sample\n")
			k18AssertFreshBoundaryStart(t, k18BoundaryStatus(t, repo), c, "runtime/example/README.md")

			fromB := k18BoundaryStatus(t, repo, "--base-ref", b, "--committed-only")
			k18AssertFreshBoundaryStart(t, fromB, b, "prompts/README.md", "runtime/example/README.md")
			k18AcknowledgeBoundaryRange(t, repo, fromB, k18AckMatrix, b)

			e := k18CommitBoundaryFile(t, repo, "runtime/follow-up.md", "# Follow-up\n")
			k18AssertFreshBoundaryStart(t, k18BoundaryStatus(t, repo), d, "runtime/follow-up.md")

			wide := k18BoundaryStatus(t, repo, "--base-ref", a, "--committed-only")
			k18AssertFreshBoundaryStart(t, wide, a, "prompts/README.md", "runtime/README.md", "runtime/example/README.md", "runtime/follow-up.md")
			k18AcknowledgeBoundaryRange(t, repo, wide, k18AckMatrix, a)

			k18CommitBoundaryFile(t, repo, "runtime/later.md", "# Later\n")
			k18AssertFreshBoundaryStart(t, k18BoundaryStatus(t, repo), e, "runtime/later.md")
		})
	}
}

// k18CommitZeroLensUnitAndStart commits the zero-lens documentation candidate
// and runs the START the derived STATUS offers for it. It returns that STATUS.
func k18CommitZeroLensUnitAndStart(t *testing.T, repo, missingStartMessage string) ReviewTargetStatusResult {
	t.Helper()
	writeZeroLensDocumentationCandidate(t, repo)
	runReviewCLIGit(t, repo, "add", "docs/ordinary-guide.md")
	runReviewCLIGit(t, repo, "commit", "-qm", "documentation candidate")
	offered := derivedRangeTerminalStatus(t, repo)
	if offered.NextTransition == nil || offered.NextTransition.Execute == nil {
		t.Fatalf("%s: %s", missingStartMessage, k18JSON(offered.NextTransition))
	}
	return offered
}

// k18RunExecuteTokens runs verb with the tokens of execution and fails with
// label when the command errors.
func k18RunExecuteTokens(t *testing.T, label, verb string, execution *ReviewTransitionExecution) []byte {
	t.Helper()
	args := []string{verb}
	for _, argument := range execution.Arguments {
		args = append(args, argument.Token)
	}
	var out bytes.Buffer
	if err := RunReview(args, &out); err != nil {
		t.Fatalf("%s: %v\n%s", label, err, out.String())
	}
	return out.Bytes()
}

// TestNextTransitionDerivedRangeAdvancesAcknowledgedBoundary checks that a
// follow-up after an acknowledged unit is offered from the acknowledged
// commit, not from the original branch point (#4815, #5638).
func TestNextTransitionDerivedRangeAdvancesAcknowledgedBoundary(t *testing.T) {
	reviewEnabledHome(t)
	repo := k18OriginTrackingRepo(t)
	originalBase := strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", "refs/remotes/origin/main"))

	first := k18CommitZeroLensUnitAndStart(t, repo, "no committed-range START for the first work unit")
	if got := startTransitionArgumentValue(t, first, "base-ref"); got != originalBase {
		t.Fatalf("first work unit base-ref = %s, want the branch point %s", got, originalBase)
	}
	k18RunExecuteTokens(t, "execute offered START", "start", first.NextTransition.Execute)

	pending := derivedRangeTerminalStatus(t, repo)
	if pending.NextTransition == nil || pending.NextTransition.ReasonCode != "approved_acknowledgement_required" || pending.NextTransition.Execute == nil {
		t.Fatalf("first work unit did not reach pending acknowledgement: %s", k18JSON(pending.NextTransition))
	}
	k18RunExecuteTokens(t, "acknowledge-approved", "acknowledge-approved", pending.NextTransition.Execute)

	consumed, err := reviewtransaction.CompactTargetConsumed(t.Context(), repo, first.TargetIdentity)
	if err != nil || !consumed {
		t.Fatalf("first work unit consumption = %v, %v; want true", consumed, err)
	}
	boundary := k18HeadSHA(t, repo)

	writeReviewStartCandidate(t, repo, "cmd/app/main.go", "package main\n\nfunc main() {}\n", 0o644)
	runReviewCLIGit(t, repo, "add", "cmd/app/main.go")
	runReviewCLIGit(t, repo, "commit", "-qm", "code follow-up")

	followUp := derivedRangeTerminalStatus(t, repo)
	if followUp.NextTransition == nil || followUp.NextTransition.Execute == nil || followUp.NextTransition.Execute.Operation != "review.start" {
		t.Fatalf("non-passive follow-up after the boundary not offered: %s", k18JSON(followUp.NextTransition))
	}
	if got := startTransitionArgumentValue(t, followUp, "base-ref"); got != boundary {
		t.Fatalf("follow-up base-ref = %s, want the acknowledged boundary commit %s; re-reviewing the acknowledged range is the #4815 boundary drift (issue #5638)", got, boundary)
	}
}

// TestNextTransitionAcknowledgedBoundaryReachesHead checks that only empty
// commits after an acknowledged boundary make STATUS stop without authority
// or continuation, and that the Stop hook stays quiet (#4628).
func TestNextTransitionAcknowledgedBoundaryReachesHead(t *testing.T) {
	reviewEnabledHome(t)
	repo := k18OriginTrackingRepo(t)

	first := k18CommitZeroLensUnitAndStart(t, repo, "no committed-range START")
	k18RunExecuteTokens(t, "execute offered START", "start", first.NextTransition.Execute)
	pending := derivedRangeTerminalStatus(t, repo)
	if pending.NextTransition == nil || pending.NextTransition.Execute == nil {
		t.Fatalf("no pending acknowledgement: %s", k18JSON(pending.NextTransition))
	}
	k18RunExecuteTokens(t, "acknowledge-approved", "acknowledge-approved", pending.NextTransition.Execute)

	runReviewCLIGit(t, repo, "commit", "--allow-empty", "-qm", "empty follow-up")

	status := derivedRangeTerminalStatus(t, repo)
	next := status.NextTransition
	if next == nil || next.Kind != reviewNextTransitionStop || next.ReasonCode != "acknowledged_boundary_reaches_head" {
		t.Fatalf("empty commits after the acknowledgement did not stop at the boundary: %s", k18JSON(next))
	}
	if next.Continuation != nil || status.Authority != nil {
		t.Fatalf("boundary stop carries authority or continuation: authority %s transition %s", k18JSON(status.Authority), k18JSON(next))
	}

	event := reviewStopHookTestPayload(t, "reaches-head-session", repo, false, nil)
	var out, errOut bytes.Buffer
	if err := runReviewStopHook([]string{"--agent", "claude-code"}, strings.NewReader(event), &out, &errOut); err != nil {
		t.Fatalf("stop hook: %v\nstdout: %s\nstderr: %s", err, out.String(), errOut.String())
	}
	if reminder := strings.TrimSpace(out.String()); reminder != "" {
		t.Fatalf("stop hook reminded for a boundary that reaches HEAD: %s", reminder)
	}
}

// TestReviewCommittedRangeBoundaryOverlapsFromBranchPoint acknowledges
// overlapping ranges from the branch point plus one from an intermediate
// boundary, and expects the selectorless offer to begin at the latest end.
func TestReviewCommittedRangeBoundaryOverlapsFromBranchPoint(t *testing.T) {
	repo := k18BoundaryRepo(t)
	origin := k18HeadSHA(t, repo)
	commit := func(path string) string {
		return k18CommitBoundaryFile(t, repo, path, "# "+path+"\n")
	}

	a := commit("runtime/README.md")
	k18AcknowledgeBoundaryRange(t, repo, k18BoundaryStatus(t, repo, "--base-ref", origin, "--committed-only"), k18AckOverlap, origin)
	commit("prompts/README.md")
	k18AcknowledgeBoundaryRange(t, repo, k18BoundaryStatus(t, repo, "--base-ref", origin, "--committed-only"), k18AckOverlap, origin)
	c := commit("runtime/example/README.md")
	k18AcknowledgeBoundaryRange(t, repo, k18BoundaryStatus(t, repo, "--base-ref", a, "--committed-only"), k18AckOverlap, a)
	commit("runtime/follow-up.md")

	status := k18BoundaryStatus(t, repo)
	if status.NextTransition == nil || status.NextTransition.Execute == nil || status.NextTransition.ReasonCode != "fresh_target_ready" {
		t.Fatalf("expected a fresh START: %s", k18JSON(status.NextTransition))
	}
	if actual, ok := k18BoundaryStartScope(t, status, c, "runtime/follow-up.md"); !ok {
		t.Fatalf("START base-ref=%s paths=%v; want base-ref=%s paths=[runtime/follow-up.md]", actual, status.Projection.Paths, c)
	}
}

// TestReviewStatusAncestryDoesNotRepeatGitIdentityResolution counts how often
// selectorless STATUS asks Git for the common directory while it walks a
// 63-commit unacknowledged slice.
func TestReviewStatusAncestryDoesNotRepeatGitIdentityResolution(t *testing.T) {
	repo := k18BoundaryRepo(t)
	writeReviewStartCandidate(t, repo, "runtime/README.md", "# Runtime\n", 0o644)
	runReviewCLIGit(t, repo, "commit", "-qm", "acknowledged slice")
	k18AcknowledgeBoundaryRange(t, repo, k18BoundaryStatus(t, repo), k18AckOverlap, "")
	boundary := k18HeadSHA(t, repo)

	writeReviewStartCandidate(t, repo, "runtime/impl.go", "package runtime\n", 0o644)
	runReviewCLIGit(t, repo, "commit", "-qm", "start next slice")
	for i := range 62 {
		writeReviewStartCandidate(t, repo, "runtime/impl.go", fmt.Sprintf("package runtime\nconst Value = %d\n", i), 0o644)
		runReviewCLIGit(t, repo, "commit", "-qam", "advance next slice")
	}

	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("find git: %v", err)
	}
	shimDir := t.TempDir()
	trace := filepath.Join(shimDir, "identity-trace")
	script := "#!/bin/sh\n" +
		"for argument in \"$@\"; do\n" +
		"  if [ \"$argument\" = \"--git-common-dir\" ]; then\n" +
		"    printf '.\\n' >> " + k18ShellQuote(trace) + "\n" +
		"    sleep 0.45\n" +
		"    break\n" +
		"  fi\n" +
		"done\n" +
		"exec " + k18ShellQuote(realGit) + " \"$@\"\n"
	if err := os.WriteFile(filepath.Join(shimDir, "git"), []byte(script), 0o700); err != nil {
		t.Fatalf("write git shim: %v", err)
	}
	t.Setenv("PATH", shimDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	var timings bytes.Buffer
	previousWriter := reviewStatusPhaseTimingsWriter
	reviewStatusPhaseTimingsWriter = &timings
	t.Cleanup(func() { reviewStatusPhaseTimingsWriter = previousWriter })

	var out bytes.Buffer
	began := time.Now()
	runErr := RunReview([]string{"status", "--cwd", repo, "--contract", ReviewIntegrationContractV2, "--next-transition", "--phase-timings"}, &out)
	elapsed := time.Since(began)

	traced, err := os.ReadFile(trace)
	if err != nil {
		t.Fatalf("read identity trace: %v", err)
	}
	resolutions := bytes.Count(traced, []byte("\n"))
	t.Logf("STATUS took %s with %d Git identity resolutions; phase timings:\n%s", elapsed, resolutions, timings.String())
	if runErr != nil {
		t.Fatalf("STATUS did not offer the unacknowledged slice within its unchanged budget: %v\n%s", runErr, out.String())
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, out.Bytes(), &status)
	k18AssertFreshBoundaryStart(t, status, boundary, "runtime/impl.go")
	if resolutions < 1 || resolutions >= 30 {
		t.Fatalf("Git identity resolutions = %d; want a fixed number well below the 63-commit slice", resolutions)
	}
}

// k18ShellQuote single-quotes value for /bin/sh.
func k18ShellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

// TestReviewCommittedRangeBoundaryBranchPointOutsideWindow acknowledges a
// range whose branch point lies beyond the first-parent window and expects
// the boundary to advance anyway.
func TestReviewCommittedRangeBoundaryBranchPointOutsideWindow(t *testing.T) {
	repo := k18BoundaryRepo(t)
	for i := range 65 {
		writeReviewStartCandidate(t, repo, fmt.Sprintf("runtime/part-%02d.md", i), "# part\n", 0o644)
		runReviewCLIGit(t, repo, "add", "--", ".")
		runReviewCLIGit(t, repo, "commit", "-qm", fmt.Sprintf("part %d", i))
	}
	reviewed := k18HeadSHA(t, repo)
	k18AcknowledgeBoundaryRange(t, repo, k18BoundaryStatus(t, repo), k18AckWindow, "")

	writeReviewStartCandidate(t, repo, "runtime/after.md", "# after\n", 0o644)
	runReviewCLIGit(t, repo, "add", "--", ".")
	runReviewCLIGit(t, repo, "commit", "-qm", "after")

	status := k18BoundaryStatus(t, repo)
	if _, ok := k18BoundaryStartScope(t, status, reviewed, "runtime/after.md"); !ok {
		t.Fatalf("want START from %s with only runtime/after.md; got %s paths=%v", reviewed, k18JSON(status.NextTransition), status.Projection.Paths)
	}
}
