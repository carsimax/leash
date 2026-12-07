package cli

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// Issue #4739: after an acknowledged committed range, a later commit that only
// adds passive content stops without authority, but a live review on that
// range is never hidden.

// k13RunStopHook runs the claude-code stop hook for session in repo.
func k13RunStopHook(t *testing.T, repo, session string, out *bytes.Buffer, diag io.Writer) error {
	t.Helper()
	out.Reset()
	payload := reviewStopHookTestPayload(t, session, repo, false, nil)
	return runReviewStopHook([]string{"--agent", "claude-code"}, strings.NewReader(payload), out, diag)
}

// k13ExecuteTokens runs a review verb followed by every token of execute.
func k13ExecuteTokens(t *testing.T, verb string, execute *ReviewTransitionExecution) {
	t.Helper()
	args := []string{verb}
	for _, argument := range execute.Arguments {
		args = append(args, argument.Token)
	}
	var output bytes.Buffer
	if err := RunReview(args, &output); err != nil {
		t.Fatalf("%s: %v\n%s", verb, err, output.String())
	}
}

// k13RequireConsumed checks whether target is recorded as consumed.
func k13RequireConsumed(t *testing.T, repo, target string, want bool) {
	t.Helper()
	consumed, err := reviewtransaction.CompactTargetConsumed(context.Background(), repo, target)
	if err != nil || consumed != want {
		t.Fatalf("CompactTargetConsumed(%s) = %v, %v; want %v, nil", target, consumed, err, want)
	}
}

func TestNextTransitionDerivedRangeAcknowledgementStaysTerminal(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	k13FakeOrigin(t, repo)
	writeZeroLensDocumentationCandidate(t, repo)
	runReviewCLIGit(t, repo, "add", "docs/ordinary-guide.md")
	runReviewCLIGit(t, repo, "commit", "-qm", "documentation candidate")

	offered := derivedRangeTerminalStatus(t, repo)
	if offered.NextTransition == nil || offered.NextTransition.Execute == nil {
		t.Fatalf("committed range offers no START: %#v", offered.NextTransition)
	}
	k13ExecuteTokens(t, "start", offered.NextTransition.Execute)

	pending := derivedRangeTerminalStatus(t, repo)
	if pending.TargetIdentity != offered.TargetIdentity {
		t.Fatalf("pending target = %q, want %q", pending.TargetIdentity, offered.TargetIdentity)
	}
	if pending.NextTransition == nil || pending.NextTransition.ReasonCode != "approved_acknowledgement_required" {
		t.Fatalf("pending transition = %#v, want approved_acknowledgement_required", pending.NextTransition)
	}
	if pending.NextTransition.Execute == nil {
		t.Fatal("acknowledgement transition has no command")
	}
	k13ExecuteTokens(t, "acknowledge-approved", pending.NextTransition.Execute)

	var out, diag bytes.Buffer
	if err := k13RunStopHook(t, repo, "derived-range-session", &out, &diag); err != nil || out.Len() != 0 {
		t.Fatalf("stop hook after acknowledgement: err=%v stdout=%q stderr=%q", err, out.String(), diag.String())
	}

	after := derivedRangeTerminalStatus(t, repo)
	if after.TargetIdentity != offered.TargetIdentity {
		t.Fatalf("acknowledged target = %q, want %q", after.TargetIdentity, offered.TargetIdentity)
	}
	if after.NextTransition == nil || after.NextTransition.ReasonCode != "target_already_acknowledged" {
		t.Fatalf("acknowledged transition = %#v, want target_already_acknowledged", after.NextTransition)
	}
	if after.Authority != nil {
		t.Fatalf("acknowledged range still reports authority %#v", after.Authority)
	}
	k13RequireConsumed(t, repo, offered.TargetIdentity, true)

	writeReviewStartCandidate(t, repo, "docs/ordinary-guide.md", "new committed range\n", 0o644)
	runReviewCLIGit(t, repo, "add", "docs/ordinary-guide.md")
	runReviewCLIGit(t, repo, "commit", "-qm", "passive follow-up")
	passive := derivedRangeTerminalStatus(t, repo)
	if passive.TargetIdentity == offered.TargetIdentity {
		t.Fatal("passive follow-up kept the acknowledged target")
	}
	if passive.NextTransition == nil || passive.NextTransition.Execute != nil || passive.NextTransition.ReasonCode != "acknowledged_predecessor_passive_delta" {
		t.Fatalf("passive transition = %#v, want a bare acknowledged_predecessor_passive_delta stop", passive.NextTransition)
	}
	if passive.Authority != nil {
		t.Fatalf("passive delta reports authority %#v", passive.Authority)
	}

	if err := k13RunStopHook(t, repo, "derived-range-passive-session", &out, &diag); err != nil || out.Len() != 0 {
		t.Fatalf("stop hook after passive delta: err=%v stdout=%q stderr=%q", err, out.String(), diag.String())
	}
	k13RequireConsumed(t, repo, passive.TargetIdentity, false)

	base := k13Git(t, repo, "rev-parse", "refs/remotes/origin/main")
	assessment := derivedRangeAssess(t, repo, base)
	if assessment.ReviewDue || assessment.ReviewDueReason != "already_reviewed" || assessment.Candidate.Consumed {
		t.Fatalf("passive assessment = due %v reason %q consumed %v, want false/already_reviewed/false",
			assessment.ReviewDue, assessment.ReviewDueReason, assessment.Candidate.Consumed)
	}

	writeReviewStartCandidate(t, repo, "cmd/app/main.go", "package main\n\nfunc main() {}\n", 0o644)
	runReviewCLIGit(t, repo, "add", "cmd/app/main.go")
	runReviewCLIGit(t, repo, "commit", "-qm", "code follow-up")
	changed := derivedRangeTerminalStatus(t, repo)
	if changed.TargetIdentity == passive.TargetIdentity {
		t.Fatal("code follow-up kept the passive target")
	}
	if changed.NextTransition == nil || changed.NextTransition.Execute == nil || changed.NextTransition.Execute.Operation != "review.start" {
		t.Fatalf("code follow-up transition = %#v, want review.start", changed.NextTransition)
	}
	if reason := derivedRangeAssess(t, repo, base).ReviewDueReason; reason == "already_reviewed" {
		t.Fatal("code follow-up is still reported as already reviewed")
	}
}

func TestNextTransitionPassiveDeltaNeverHidesALiveReview(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	k13FakeOrigin(t, repo)
	writeReviewStartCandidate(t, repo, "tracked.txt", "candidate\n", 0o644)
	runReviewCLIGit(t, repo, "commit", "-qam", "medium candidate")

	started := grantedDerivedRangeStart(t, repo, derivedRangeTerminalStatus(t, repo))
	record := k13Load(t, k13Store(t, repo, started.LineageID))
	lens := record.State.SelectedLenses[0]

	input := filepath.Join(t.TempDir(), "result.json")
	if err := os.WriteFile(input, admittedReviewerPayloadForTest(t, repo, record, lens, 0), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := RunReviewCaptureResult([]string{
		"--cwd", repo, "--lineage", started.LineageID, "--target", record.State.InitialSnapshot.Identity,
		"--lens", lens, "--order", "0", "--input", input,
	}, &out); err != nil {
		t.Fatalf("capture-result: %v\n%s", err, out.String())
	}
	var terminal reviewLastEventClosureResult
	decodeStrictReviewJSON(t, out.Bytes(), &terminal)
	if terminal.Acknowledgement == nil || len(terminal.Acknowledgement.Arguments) < 5 {
		t.Fatalf("closure offers no acknowledgement token: %#v", terminal.Acknowledgement)
	}
	if err := RunReview([]string{
		"acknowledge-approved", "--cwd", repo, "--lineage", started.LineageID,
		"--target", record.State.InitialSnapshot.Identity, "--expected-revision", terminal.StoreRevision,
		"--token", terminal.Acknowledgement.Arguments[4].Value,
	}, io.Discard); err != nil {
		t.Fatalf("acknowledge-approved: %v", err)
	}

	writeReviewStartCandidate(t, repo, "docs/notes.md", "Tracking note.\n", 0o644)
	runReviewCLIGit(t, repo, "add", "docs/notes.md")
	runReviewCLIGit(t, repo, "commit", "-qm", "passive follow-up")
	passive := derivedRangeTerminalStatus(t, repo)
	if passive.NextTransition == nil || passive.NextTransition.ReasonCode != "acknowledged_predecessor_passive_delta" {
		t.Fatalf("passive transition = %#v, want acknowledged_predecessor_passive_delta", passive.NextTransition)
	}

	// The deliberate review is the exact command the ledger row documents for
	// this stop: a committed-range START of the full passive range.
	deliberate := passive
	tokens := []string{
		"--cwd=" + repo,
		"--contract=lsh.review-integration/v2",
		"--agent=claude-code",
		"--target=" + passive.TargetIdentity,
		"--projection=" + string(passive.Projection.Projection),
		"--base-ref=" + passive.Projection.BaseTree,
		"--committed-only",
		"--consent=relay",
	}
	execute := &ReviewTransitionExecution{}
	for _, token := range tokens {
		execute.Arguments = append(execute.Arguments, ReviewTransitionArgument{Token: token})
	}
	deliberate.NextTransition = &ReviewNextTransition{Kind: reviewNextTransitionExecute, Execute: execute}
	grantedDerivedRangeStart(t, repo, deliberate)

	status := derivedRangeTerminalStatus(t, repo)
	if status.NextTransition == nil || status.NextTransition.ReasonCode == "acknowledged_predecessor_passive_delta" {
		t.Fatalf("live review is hidden behind the passive delta stop: %#v", status.NextTransition)
	}

	if err := k13RunStopHook(t, repo, "live-review-session", &out, io.Discard); err != nil || out.Len() == 0 {
		t.Fatalf("stop hook with a live review: err=%v stdout=%q", err, out.String())
	}
}
