package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	rt "github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// How STATUS routes a predecessor toward a successor (or a fresh START), and
// whether the commands it renders or names actually run.

// k17RecoveryAuthorizationWithSuccessor is the recovery authorization text
// that also pins the successor lineage.
func k17RecoveryAuthorizationWithSuccessor(lineage, revision, identity, successor, actor, reason string) string {
	return strings.Join([]string{
		"lsh.review-recovery-authorization/v1",
		"predecessor_lineage=" + lineage,
		"predecessor_revision=" + revision,
		"target_identity=" + identity,
		"successor_lineage=" + successor,
		"actor=" + actor,
		"reason=" + reason,
	}, "\n")
}

func TestNegotiatedRecoverTransitionRunsVerbatimForStagedPredecessorAfterRebase(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "feature.md", "# feature\n\nstaged reviewed prose.\n", 0o644)
	runReviewCLIGit(t, repo, "add", "feature.md")

	payload, err := runLegacyFacadeStartForTestBytes(t, []string{"--cwd", repo, "--projection", "staged", "--lineage", "staged-rebase-predecessor"})
	if err != nil {
		t.Fatalf("start staged compact recovery fixture: %v", err)
	}
	var startResult ReviewFacadeStartResult
	decodeStrictReviewJSON(t, payload, &startResult)
	seedHistoricalApprovalForLineage(t, repo, startResult.LineageID)

	// Commit the reviewed candidate, then replay it on top of a disjoint
	// mainline advance.
	runReviewCLIGit(t, repo, "commit", "-qm", "reviewed feature")
	feature := strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", "HEAD"))
	base := strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", "HEAD~1"))
	runReviewCLIGit(t, repo, "checkout", "-q", base)
	writeReviewStartCandidate(t, repo, "unrelated.md", "# unrelated\n\ndisjoint mainline advance.\n", 0o644)
	runReviewCLIGit(t, repo, "add", "unrelated.md")
	runReviewCLIGit(t, repo, "commit", "-qm", "disjoint parent advance")
	runReviewCLIGit(t, repo, "cherry-pick", feature)
	runReviewCLIGit(t, repo, "checkout", "-q", "-B", "master", "HEAD")
	writeReviewStartCandidate(t, repo, "scratch-note.txt", "untracked noise\n", 0o644)

	statusArgs := []string{"status", "--cwd", repo, "--contract", ReviewIntegrationContractV2, "--next-transition", "--lineage", startResult.LineageID}
	out, err := k17RunReview(statusArgs...)
	if err != nil {
		t.Fatalf("post-rebase status: %v\n%s", err, out)
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, out, &status)
	transition := status.NextTransition
	if transition == nil {
		t.Fatal("post-rebase status rendered no next transition")
	}
	if status.Action != rt.TargetStatusActionRecover {
		t.Skipf("status routed the rebased staged candidate to %q/%q rather than recover; this leg pins only the rendered-recover contract", status.Action, transition.ReasonCode)
	}
	if transition.Kind != reviewNextTransitionExecute || transition.Execute == nil || transition.Execute.Operation != "review.recover" {
		t.Fatalf("post-rebase transition = %+v, want an executable review.recover", transition)
	}

	const (
		successor = "staged-rebase-successor"
		reason    = "rebase across disjoint parent advance"
	)
	binding := transition.Execute.Binding
	authorization := k17RecoveryAuthorizationWithSuccessor(binding.LineageID, binding.Revision, binding.TargetIdentity, successor, "maintainer", reason)
	authorizedArgs := append(append([]string{}, statusArgs...),
		"--recovery-successor-lineage", successor,
		"--recovery-reason", reason,
		"--recovery-actor", "maintainer",
		"--recovery-authorization", authorization)
	out, err = k17RunReview(authorizedArgs...)
	if err != nil {
		t.Fatalf("authorized status: %v\n%s", err, out)
	}
	var authorized ReviewTargetStatusResult
	decodeStrictReviewJSON(t, out, &authorized)
	next := authorized.NextTransition
	if next == nil || next.Kind != reviewNextTransitionExecute || next.Execute == nil ||
		next.Execute.Operation != "review.recover" || next.ReasonCode != "recovery_authorized" {
		t.Fatalf("authorized transition = %+v, want execute review.recover/recovery_authorized", next)
	}

	recoverArgs := []string{"recover", "--cwd", repo}
	for _, argument := range next.Execute.Arguments {
		if argument.Token == "" {
			t.Fatalf("recovery argument %q carried no runnable token", argument.Name)
		}
		recoverArgs = append(recoverArgs, argument.Token)
	}
	out, err = k17RunReview(recoverArgs...)
	if err != nil {
		t.Fatalf("STATUS rendered a recovery its own preflight refuses (#2645 rc.7 leg 1): %v\n%s", err, out)
	}
	var recovered ReviewRecoverResult
	decodeStrictReviewJSON(t, out, &recovered)
	if recovered.LineageID != successor || recovered.Recovery.PredecessorLineageID != startResult.LineageID {
		t.Fatalf("recover result = %+v, want %s succeeding %s", recovered, successor, startResult.LineageID)
	}
}

func TestNegotiatedStatusOffersFreshStartForByteIdenticalHistoricalApprovedCandidate(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "feature.md", "# feature\n\nworkspace reviewed prose.\n", 0o755)
	historical := seedHistoricalApprovalForRepo(t, repo, "historical-byte-identical")
	stateBefore, err := os.ReadFile(historical.Store.StatePath())
	if err != nil {
		t.Fatal(err)
	}

	const successor = "explicit-unused-successor"
	out, err := k17RunReview("status", "--cwd", repo, "--contract", ReviewIntegrationContractV2, "--next-transition", "--lineage", successor)
	if err != nil {
		t.Fatalf("status for the unused lineage: %v\n%s", err, out)
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, out, &status)
	next := status.NextTransition
	if next == nil || next.Kind != reviewNextTransitionExecute || next.Execute == nil ||
		next.Execute.Operation != "review.start" || next.ReasonCode != "fresh_target_ready" {
		t.Fatalf("status transition = %+v, want execute review.start/fresh_target_ready", next)
	}
	if next.Execute.Binding.LineageID != successor || next.Execute.Binding.TargetIdentity != status.TargetIdentity {
		t.Fatalf("START binding = %+v, want lineage %s on target %s", next.Execute.Binding, successor, status.TargetIdentity)
	}
	if lineage := startTransitionArgumentValue(t, status, "lineage"); lineage != successor {
		t.Fatalf("START lineage argument = %s, want %s", lineage, successor)
	}

	startArgs := []string{"start", "--cwd", repo}
	for _, argument := range next.Execute.Arguments {
		if argument.Name == "consent" {
			startArgs = append(startArgs, "--consent=granted")
			continue
		}
		if argument.Token == "" {
			t.Fatalf("START argument %q carried no executable token", argument.Name)
		}
		startArgs = append(startArgs, argument.Token)
	}
	out, err = k17RunReview(startArgs...)
	if err != nil {
		t.Fatalf("run fresh START verbatim: %v\n%s", err, out)
	}
	var result ReviewIntegrationStartResult
	decodeStrictReviewJSON(t, out, &result)
	if result.Action != "created" || result.LineageID != successor || negotiatedStartTarget(result) != status.TargetIdentity {
		t.Fatalf("fresh START = action %s lineage %s target %s, want created %s on %s",
			result.Action, result.LineageID, negotiatedStartTarget(result), successor, status.TargetIdentity)
	}

	stateAfter, err := os.ReadFile(historical.Store.StatePath())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(stateAfter, stateBefore) {
		t.Fatal("fresh atomic START changed historical approved authority")
	}
}

func TestReviewRecoverEscalatedBaseDiffKeepsPredecessorBase(t *testing.T) {
	selectors := []struct {
		name  string
		extra func(base string) []string
	}{
		{"base commit selector", func(base string) []string { return []string{"--base-ref", base, "--committed-only"} }},
		{"no base selector", func(string) []string { return nil }},
	}

	for _, selector := range selectors {
		t.Run(selector.name, func(t *testing.T) {
			reviewEnabledHome(t)
			repo := initReviewCLIRepo(t)
			base := strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", "HEAD"))
			k17WriteRepoFile(t, repo, "tracked.txt", "candidate\n")
			runReviewCLIGit(t, repo, "add", "--", "tracked.txt")
			runReviewCLIGit(t, repo, "commit", "-m", "candidate")

			lineage := "recover-5038-" + strings.ReplaceAll(selector.name, " ", "-")
			predecessor := escalatedBaseDiffRecoveryFixture(t, repo, lineage, base)

			// The correction lands as a commit; the base itself never moves.
			k17WriteRepoFile(t, repo, "tracked.txt", "corrected after escalation\n")
			runReviewCLIGit(t, repo, "commit", "-am", "correction")

			successor := lineage + "-successor"
			identity := reviewRecoverBaseDiffSuccessorIdentity(t, repo, base)
			authorization := reviewRecoveryAuthorization(predecessor.State.LineageID, predecessor.Revision, identity, "maintainer", "corrected candidate")
			args := []string{
				"--cwd", repo,
				"--predecessor-lineage", predecessor.State.LineageID,
				"--expected-predecessor-revision", predecessor.Revision,
				"--successor-lineage", successor,
				"--disposition", "escalated",
				"--reason", "corrected candidate",
				"--actor", "maintainer",
				"--maintainer-authorization", authorization,
			}
			args = append(args, selector.extra(base)...)
			var out bytes.Buffer
			if err := RunReviewRecover(args, &out); err != nil {
				t.Fatalf("recover over the unchanged predecessor base refused: %v\n%s", err, out.String())
			}
			var result ReviewRecoverResult
			if err := json.Unmarshal(out.Bytes(), &result); err != nil {
				t.Fatalf("decode recover result: %v", err)
			}

			store, _ := rt.CompactAuthoritativeStore(context.Background(), repo, successor)
			record, err := store.Load()
			if err != nil {
				t.Fatalf("load successor %s: %v", successor, err)
			}
			initial := record.State.InitialSnapshot
			if initial.Kind != rt.TargetBaseDiff || initial.BaseTree != predecessor.State.InitialSnapshot.BaseTree || initial.Identity != identity {
				t.Fatalf("successor snapshot = kind %s base %s identity %s; want base-diff over %s with identity %s",
					initial.Kind, initial.BaseTree, initial.Identity, predecessor.State.InitialSnapshot.BaseTree, identity)
			}
		})
	}
}

// recoveryCollectBindingFixture escalates a negotiated review that selected
// both notes files, corrects the candidate further, and reads the explicit
// recovery binding a STATUS with an exclusion selector renders. It returns
// the selectors that STATUS used, the binding by recover flag name, and the
// maintainer authorization for that binding.
func recoveryCollectBindingFixture(t *testing.T, lineage string) (string, []string, map[string]string, string) {
	t.Helper()
	repo := initReviewCLIRepo(t)
	k17WriteRepoFile(t, repo, "tracked.txt", "base\none\ntwo\nthree\nfour\n")
	writeUndeclaredWorkspaceFile(t, repo, "notes-a.txt", "untracked but explicitly selected\n", 0o644)
	writeUndeclaredWorkspaceFile(t, repo, "notes-b.txt", "untracked but explicitly selected\n", 0o644)
	digest := k17InventoryDigest(t, repo)
	selected := k17WorkspaceTarget(t, repo, []string{"notes-a.txt", "notes-b.txt"})

	out, err := k17RunReview("start", "--contract", ReviewIntegrationContractV2, "--cwd", repo, "--lineage", lineage,
		"--target", selected.Identity, "--projection", "workspace",
		"--untracked-scope=select", "--expected-untracked-inventory="+digest,
		"--intended-untracked", "notes-a.txt", "--intended-untracked", "notes-b.txt")
	if err != nil {
		t.Fatal(negotiatedReviewStartFailure(err, string(out)))
	}
	started := decodeNegotiatedReviewStart(t, out)
	escalateReviewForRecovery(t, repo, ReviewFacadeStartResult{
		LineageID:      started.LineageID,
		TargetIdentity: started.RepositoryContext.TargetIdentity,
		SelectedLenses: started.SelectedLenses,
	})

	k17WriteRepoFile(t, repo, "tracked.txt", "base\none\ntwo\nthree\nfixed\nmore\n")
	selectors := []string{"--untracked-scope=exclude", "--expected-untracked-inventory=" + digest}
	statusArgs := append([]string{"status", "--cwd", repo, "--contract", ReviewIntegrationContractV2, "--lineage", lineage, "--next-transition"}, selectors...)
	out, err = k17RunReview(statusArgs...)
	if err != nil {
		t.Fatalf("STATUS: %v\n%s", err, out)
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, out, &status)
	next := status.NextTransition
	if next == nil || next.Kind != reviewNextTransitionExecute || next.Execute == nil || next.Execute.Operation != "review.recover" {
		t.Fatalf("STATUS transition = %+v", next)
	}

	binding := next.Execute.Binding
	bound := map[string]string{
		"lineage":           binding.LineageID,
		"expected-revision": binding.Revision,
		"target":            binding.TargetIdentity,
		"disposition":       string(status.ActionDisposition),
	}
	authorization := reviewRecoveryAuthorization(bound["lineage"], bound["expected-revision"], bound["target"], "maintainer", "corrected candidate after escalation")
	return repo, selectors, bound, authorization
}

// recoverWithCollectBinding runs RECOVER with the explicit binding assembled
// from STATUS plus the given selectors and returns stdout and the error.
func recoverWithCollectBinding(repo string, bound map[string]string, successor, authorization string, selectors ...string) ([]byte, error) {
	args := []string{
		"recover", "--cwd", repo,
		"--predecessor-lineage", bound["lineage"],
		"--expected-predecessor-revision", bound["expected-revision"],
		"--successor-lineage", successor,
		"--disposition", bound["disposition"],
		"--actor", "maintainer",
		"--reason", "corrected candidate after escalation",
		"--maintainer-authorization", authorization,
	}
	return k17RunReview(append(args, selectors...)...)
}

func TestRecoveryCollectBindingRunsRecoverWithTheSelectorsStatusUsed(t *testing.T) {
	reviewEnabledHome(t)
	repo, selectors, bound, authorization := recoveryCollectBindingFixture(t, "collect-binding-converges")

	payload, err := recoverWithCollectBinding(repo, bound, "collect-bound-successor", authorization, selectors...)
	if err != nil {
		t.Fatalf("recover refused the explicit binding assembled from STATUS: %v\n%s", err, payload)
	}
	var result ReviewRecoverResult
	decodeStrictReviewJSON(t, payload, &result)
	if result.LineageID != "collect-bound-successor" || result.TargetIdentity != bound["target"] || result.State != rt.StateReviewing {
		t.Fatalf("recover result = %+v, want a reviewing collect-bound-successor on %s", result, bound["target"])
	}
}

func TestRecoveryCollectBindingRefusalNamesARunnableRecover(t *testing.T) {
	reviewEnabledHome(t)
	repo, _, bound, authorization := recoveryCollectBindingFixture(t, "collect-binding-refused")

	// Without the selectors STATUS used, the binding names a target this
	// recover does not derive.
	_, err := recoverWithCollectBinding(repo, bound, "collect-refused-successor", authorization)
	if err == nil {
		t.Fatalf("recover accepted a binding over a target it did not derive: %v", bound)
	}

	message := err.Error()
	_, continuation, named := strings.Cut(message, "re-run: ")
	if !named || !strings.HasPrefix(continuation, "lsh review recover ") || !strings.Contains(message, "key=value") {
		t.Fatalf("refusal names no runnable recover: %s", message)
	}
	if strings.Contains(message, repo) {
		t.Fatalf("refusal published the repository path: %s", message)
	}

	// The printed command is relative to the repository, so it runs from
	// there exactly as printed.
	t.Chdir(repo)
	fields := strings.Fields(continuation)
	out, err := k17RunReview(fields[2:]...)
	if err != nil {
		t.Fatalf("printed continuation %q refused: %v\n%s", continuation, err, out)
	}
	var result ReviewRecoverResult
	decodeStrictReviewJSON(t, out, &result)
	if result.LineageID != "collect-refused-successor" || result.State != rt.StateReviewing || result.Recovery.PredecessorLineageID != bound["lineage"] {
		t.Fatalf("recover result = %+v, want a reviewing collect-refused-successor succeeding %s", result, bound["lineage"])
	}
}

func TestReviewInvalidateRefusalIsIdempotentForApprovedLineage(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "approved.md", "approved\n", 0o644)
	historical := seedHistoricalCompatibilityApprovedCompactReceipt(t, repo, "invalidate-approved-replay", rt.Target{
		Kind:              rt.TargetCurrentChanges,
		Projection:        rt.ProjectionWorkspace,
		IntendedUntracked: []string{},
	})

	args := []string{
		"invalidate", "--cwd", repo,
		"--lineage", historical.Record.State.LineageID,
		"--expected-revision", historical.Record.Revision,
		"--gate", string(rt.GatePostApply),
	}
	var first, second bytes.Buffer
	firstErr := RunReview(args, &first)
	secondErr := RunReview(args, &second)
	if firstErr == nil || secondErr == nil || firstErr.Error() != secondErr.Error() {
		t.Fatalf("CLI refusal replay changed: first=%v second=%v", firstErr, secondErr)
	}
	if first.String() != second.String() {
		t.Fatalf("CLI replay output changed:\nfirst:\n%s\nsecond:\n%s", first.String(), second.String())
	}
}
