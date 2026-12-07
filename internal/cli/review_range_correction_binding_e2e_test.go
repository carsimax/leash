package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewerprovider"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// k18WrongBehaviorFinding is the blocking finding the committed base-diff
// fixtures report on their first lens.
func k18WrongBehaviorFinding() facadeFinding {
	return facadeFinding{
		Location:          "candidate.go:1",
		Severity:          "CRITICAL",
		Claim:             "candidate exposes the wrong behavior",
		ProofRefs:         []string{"exact changed hunk", "reproduced candidate failure"},
		EvidenceClass:     reviewtransaction.EvidenceDeterministic,
		CausalDisposition: reviewtransaction.CausalIntroduced,
	}
}

// k18CloseCommittedBaseDiffIntoCorrectionRequired commits a one-line
// candidate over the frozen-base branch, reviews it committed-only with a
// blocking finding, corroborates the refuter claims and then moves
// frozen-base to HEAD. No plan is captured. It returns the closure of the
// last reviewer capture.
func k18CloseCommittedBaseDiffIntoCorrectionRequired(t *testing.T, repo, lineage string) *reviewLastEventClosureResult {
	t.Helper()
	runReviewCLIGit(t, repo, "branch", "frozen-base", "HEAD")
	writeReviewStartCandidate(t, repo, "candidate.go", k18OneLineCandidateV1, 0o644)
	runReviewCLIGit(t, repo, "add", "candidate.go")
	runReviewCLIGit(t, repo, "commit", "-qm", "candidate")

	started := k18LegacyStart(t, "--cwd", repo, "--lineage", lineage, "--base-ref", "frozen-base", "--committed-only")
	if len(started.SelectedLenses) == 0 {
		t.Fatalf("committed base-diff START selected no lenses: %s", k18JSON(started))
	}
	closure := &reviewLastEventClosureResult{}
	for order := range started.SelectedLenses {
		findings := []facadeFinding{}
		if order == 0 {
			findings = []facadeFinding{k18WrongBehaviorFinding()}
		}
		var out bytes.Buffer
		captureCLIReviewerResultWithFindings(t, repo, started, order, findings, &out)
		if order == len(started.SelectedLenses)-1 {
			decodeStrictReviewJSON(t, out.Bytes(), closure)
		}
	}
	corroborateRefuterClaimsForTest(t, repo, lineage)
	runReviewCLIGit(t, repo, "branch", "-f", "frozen-base", "HEAD")
	return closure
}

// k18CaptureOfferedPlan captures a correction plan through the first collect
// input of status with the given extra arguments and returns its output.
func k18CaptureOfferedPlan(t *testing.T, repo string, status ReviewTargetStatusResult, failure string, extra ...string) []byte {
	t.Helper()
	if status.NextTransition == nil || status.NextTransition.Collect == nil || len(status.NextTransition.Collect.Inputs) == 0 {
		t.Fatalf("%s: STATUS offers no collect input: %s", failure, k18JSON(status.NextTransition))
	}
	args := append(reviewTransitionInputTokens(t, repo, status.NextTransition.Collect.Inputs[0]), extra...)
	var out bytes.Buffer
	if err := RunReviewCaptureCorrectionPlan(args, &out); err != nil {
		t.Fatalf("%s: %v\n%s", failure, err, out.String())
	}
	return out.Bytes()
}

// k18PinnedBaseRow describes one row of the pinned-base correction matrix.
type k18PinnedBaseRow struct {
	name        string
	evidence    reviewtransaction.EvidenceClass
	causal      reviewtransaction.CausalDisposition
	pinned      bool
	companion   bool
	contraction bool
	dirty       bool
	amend       bool
}

// TestCommittedCorrectionStatusAfterCommitAnswersTheTransitionItBinds drives a
// committed-only claude-code lineage pinned to a base commit through its last
// capture, the correction plan and a committed correction, and checks that
// its lineage-bound STATUS keeps answering with the transition its context
// binds: targeted validation, or RECOVER for an over-budget contraction
// (#3961, #3375).
func TestCommittedCorrectionStatusAfterCommitAnswersTheTransitionItBinds(t *testing.T) {
	deterministic, introduced := reviewtransaction.EvidenceDeterministic, reviewtransaction.CausalIntroduced
	rows := []k18PinnedBaseRow{
		{name: "deterministic/continuation-tokens", evidence: deterministic, causal: introduced},
		{name: "deterministic/pinned-commit-sha", evidence: deterministic, causal: introduced, pinned: true},
		{name: "deterministic/companion-test-added", evidence: deterministic, causal: introduced, companion: true},
		{name: "inferential/companion-test-added/pinned-commit-sha", evidence: reviewtransaction.EvidenceInferential,
			causal: reviewtransaction.CausalBehaviorActivated, pinned: true, companion: true},
		{name: "deterministic/over-budget-contraction", evidence: deterministic, causal: introduced, contraction: true},
		{name: "dirty-tracked/commit", evidence: deterministic, causal: introduced, pinned: true, dirty: true},
		{name: "dirty-tracked/amend", evidence: deterministic, causal: introduced, pinned: true, dirty: true, amend: true},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			k18RunPinnedBaseCorrection(t, row)
		})
	}
}

// k18RunPinnedBaseCorrection runs one row of the pinned-base matrix.
func k18RunPinnedBaseCorrection(t *testing.T, row k18PinnedBaseRow) {
	t.Helper()
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	if row.dirty {
		writeReviewStartCandidate(t, repo, "unrelated.md", "base note\n", 0o644)
		runReviewCLIGit(t, repo, "add", "unrelated.md")
		runReviewCLIGit(t, repo, "commit", "-qm", "base note")
	}
	baseCommit := k18HeadSHA(t, repo)
	writeReviewStartCandidate(t, repo, "candidate.go", k18CandidateV1, 0o644)
	if row.contraction {
		writeReviewStartCandidate(t, repo, "helper.go", "package candidate\nvar one = 1\nvar two = 2\nvar three = 3\n", 0o644)
	}
	runReviewCLIGit(t, repo, "add", ".")
	runReviewCLIGit(t, repo, "commit", "-qm", "wrong candidate")

	const lineage = "committed-pinned-base-correction"
	started := runNegotiatedReviewStartWith(t, repo, lineage, "--agent", "claude-code", "--base-ref", baseCommit)
	record := k18LoadRecord(t, repo, lineage)
	if record.State.InitialSnapshot.Kind != reviewtransaction.TargetBaseDiff || started.RepositoryContext == nil {
		t.Fatalf("pinned-base START = kind=%s context=%s, want a committed base diff with a repository context",
			record.State.InitialSnapshot.Kind, k18JSON(started.RepositoryContext))
	}
	repositoryContext := started.RepositoryContext

	// The provider answers the refuter itself and otherwise returns whatever
	// reviewer or validator payload the test set last.
	var payload []byte
	previous := reviewProviderAdapterFor
	reviewProviderAdapterFor = func(_ reviewerprovider.Contract, agent model.AgentID) (reviewerprovider.Adapter, error) {
		if agent != model.AgentClaudeCode {
			return nil, errors.New("unexpected runtime")
		}
		return providerTestAdapterFunc(func(_ context.Context, invocation reviewerprovider.Invocation) ([]byte, error) {
			prompt := invocation.Prompt()
			if bytes.Contains(prompt, []byte(`"claims"`)) {
				refuter := `{"refuter_request_hash":"` + reviewProviderRequestHashForTest(t, prompt) +
					`","results":[{"finding_id":"R3-001","outcome":"corroborated","proof_refs":["independent reproduction"]}]}`
				return []byte(refuter), nil
			}
			return payload, nil
		}), nil
	}
	t.Cleanup(func() { reviewProviderAdapterFor = previous })

	last := len(started.SelectedLenses) - 1
	var finalCapture bytes.Buffer
	for order, lens := range started.SelectedLenses {
		result := admittedReviewerResultForTest(t, repo, record, lens, order)
		if order == last {
			result.Findings = []facadeFinding{{
				ID: "R3-001", Location: "candidate.go:3", Severity: "CRITICAL", Claim: "candidate is wrong",
				ProofRefs: []string{"candidate.go:3 changed hunk"}, EvidenceClass: row.evidence, CausalDisposition: row.causal,
			}}
		}
		encoded, err := json.Marshal(result)
		if err != nil {
			t.Fatalf("marshal reviewer result for %q: %v", lens, err)
		}
		payload = encoded
		finalCapture.Reset()
		args := []string{
			"--cwd", repo, "--repository-context", repositoryContext.Handle, "--lineage", lineage,
			"--target", repositoryContext.TargetIdentity, "--expected-revision", repositoryContext.Revision,
			"--lens", lens, "--order", strconv.Itoa(order), "--agent", "claude-code",
		}
		if err := RunReviewCaptureResult(args, &finalCapture); err != nil {
			t.Fatalf("capture lens %q: %v\n%s", lens, err, finalCapture.String())
		}
	}
	var closure reviewLastEventClosureResult
	decodeStrictReviewJSON(t, finalCapture.Bytes(), &closure)
	if closure.State != reviewtransaction.StateCorrectionRequired || closure.StatusContinuation == nil {
		t.Fatalf("final capture closure = %s, want correction_required with a status continuation", finalCapture.String())
	}

	verb, ok := reviewTransitionCommandVerb(closure.StatusContinuation.Operation)
	if !ok {
		t.Fatalf("status continuation operation %s has no dispatched verb", closure.StatusContinuation.Operation)
	}
	boundArgs := []string{verb}
	for _, argument := range closure.StatusContinuation.Arguments {
		token := argument.Token
		if row.pinned && argument.Name == "base-ref" {
			token = "--base-ref=" + baseCommit
		}
		boundArgs = append(boundArgs, token)
	}
	boundStatus := func(label string) ReviewTargetStatusResult {
		t.Helper()
		var out bytes.Buffer
		if err := RunReview(boundArgs, &out); err != nil {
			t.Fatalf("bound STATUS %s: %v (cause: %v)\n%s", label, err, errors.Unwrap(err), out.String())
		}
		var status ReviewTargetStatusResult
		decodeStrictReviewJSON(t, out.Bytes(), &status)
		if err := status.Validate(); err != nil {
			t.Fatalf("bound STATUS %s validate: %v", label, err)
		}
		return status
	}

	// 1. The correction plan is offered and accepted.
	beforePlan := boundStatus("before the correction plan")
	if next := beforePlan.NextTransition; next == nil || next.Kind != reviewNextTransitionCollect ||
		next.ReasonCode != "correction_plan_required" || next.Collect == nil || len(next.Collect.Inputs) != 1 {
		t.Fatalf("bound STATUS before the correction plan = %s, want correction_plan_required", k18JSON(beforePlan.NextTransition))
	}
	planArgs := append(reviewTransitionInputTokens(t, repo, beforePlan.NextTransition.Collect.Inputs[0]), "--correction-lines", "2")
	var planOut bytes.Buffer
	if err := RunReviewCaptureCorrectionPlan(planArgs, &planOut); err != nil {
		t.Fatalf("capture correction plan: %v\n%s", err, planOut.String())
	}

	// 2. An accepted forecast is neither re-offered nor re-captured.
	if row.dirty {
		unchanged := boundStatus("after the accepted forecast without a correction")
		if next := unchanged.NextTransition; next == nil || next.Kind != reviewNextTransitionStop ||
			next.ReasonCode != "corrected_candidate_unavailable" || next.Collect != nil {
			t.Fatalf("unchanged correction must not reoffer its accepted forecast: %s", k18JSON(unchanged.NextTransition))
		}
		var replayOut bytes.Buffer
		if err := RunReviewCaptureCorrectionPlan(planArgs, &replayOut); err == nil {
			t.Fatalf("the already accepted forecast was captured again")
		}
		replayed := boundStatus("after rejected forecast replay")
		if unchanged.Authority == nil || replayed.Authority == nil || replayed.Authority.Revision != unchanged.Authority.Revision {
			t.Fatalf("rejected forecast replay changed authority")
		}
	}

	// 3. An uncommitted correction is not a committed candidate yet.
	writeReviewStartCandidate(t, repo, "candidate.go", k18CandidateV2, 0o644)
	uncommitted := boundStatus("with the uncommitted correction")
	if next := uncommitted.NextTransition; next == nil || next.Kind != reviewNextTransitionStop || next.ReasonCode != "corrected_candidate_unavailable" {
		t.Fatalf("bound STATUS with the uncommitted correction = %s, want stop corrected_candidate_unavailable", k18JSON(uncommitted.NextTransition))
	}

	// 4. Commit the correction (with its companion or contraction).
	if row.companion {
		writeReviewStartCandidate(t, repo, "candidate_test.go", "package candidate\n", 0o644)
	}
	if row.contraction {
		runReviewCLIGit(t, repo, "rm", "-q", "helper.go")
	}
	runReviewCLIGit(t, repo, "add", ".")
	if row.amend {
		runReviewCLIGit(t, repo, "commit", "--amend", "--no-edit", "-q")
	} else {
		runReviewCLIGit(t, repo, "commit", "-qm", "correct candidate")
	}
	if row.dirty {
		writeReviewStartCandidate(t, repo, "unrelated.md", "dirty note outside review scope\n", 0o644)
	}

	// 5. The committed correction routes to the transition its context binds.
	committed := boundStatus("after the committed correction")
	if row.contraction {
		next := committed.NextTransition
		bound := committed.Action == reviewtransaction.TargetStatusActionRecover && committed.ValidationRequest == nil &&
			committed.RepositoryContext != nil && committed.RepositoryContext.TargetIdentity == reviewAuthorityTargetIdentity(committed) &&
			next != nil && next.Kind == reviewNextTransitionExecute && next.Execute != nil &&
			next.Execute.Operation == "review.recover" && next.Execute.Binding.LineageID == lineage &&
			next.Execute.Binding.TargetIdentity == committed.TargetIdentity
		if !bound || committed.Authority == nil {
			t.Fatalf("bound STATUS after the over-budget contraction = %s, want native recovery with the selected target and unchanged authority context", k18JSON(committed))
		}
		var recovered ReviewRecoverResult
		decodeStrictReviewJSON(t, executeSelectorTransition(t, repo, committed), &recovered)
		predecessor := k18LoadRecord(t, repo, lineage)
		successor := selectorTransitionArguments(t, committed)["successor-lineage"]
		if predecessor.Revision != committed.Authority.Revision || recovered.TargetIdentity != committed.TargetIdentity || recovered.LineageID != successor {
			t.Fatalf("printed contraction recovery lost its binding or changed predecessor: recovered=%s predecessor revision=%s status revision=%s successor=%s",
				k18JSON(recovered), predecessor.Revision, committed.Authority.Revision, successor)
		}
		return
	}
	next := committed.NextTransition
	if committed.ValidationRequest == nil || next == nil || next.Kind != reviewNextTransitionCollect ||
		next.ReasonCode != "targeted_validation_required" || next.Collect == nil || len(next.Collect.Inputs) != 1 ||
		next.Collect.Inputs[0].CaptureOperation != reviewCaptureValidationCaptureOperation {
		t.Fatalf("bound STATUS after the committed correction = %s, want the review.capture-validation collect", k18JSON(next))
	}
	validationInput := next.Collect.Inputs[0]
	inputArgs, err := reviewTransitionArgumentMap(validationInput.Arguments)
	if err != nil || inputArgs["agent"] != "claude-code" || inputArgs["target"] != committed.ValidationRequest.CorrectionTargetIdentity {
		t.Fatalf("targeted validation input = %v (err %v), want agent claude-code and target %s",
			inputArgs, err, committed.ValidationRequest.CorrectionTargetIdentity)
	}
	if !row.dirty {
		return
	}

	// 6. Unrelated dirt keeps the subject stable and the validator approves.
	repeated := boundStatus("with the same committed correction and unrelated dirt")
	first, again := committed.ValidationRequest, repeated.ValidationRequest
	if again == nil || again.RequestHash != first.RequestHash || again.CorrectionCandidateTree != first.CorrectionCandidateTree ||
		strings.Join(again.CorrectionPaths, ",") != "candidate.go" {
		t.Fatalf("repeated STATUS changed the committed correction subject or admitted unrelated dirt")
	}
	payload = providerTargetedValidationPayload(t, *first)
	var validationOut bytes.Buffer
	if err := RunReviewCaptureValidation(reviewTransitionInputTokens(t, repo, validationInput), &validationOut); err != nil {
		t.Fatalf("exact offered validator: %v\n%s", err, validationOut.String())
	}
	var validated reviewLastEventClosureResult
	decodeStrictReviewJSON(t, validationOut.Bytes(), &validated)
	if validated.State != reviewtransaction.StateApproved {
		t.Fatalf("validator state = %s, want approved", validated.State)
	}
	store, err := reviewtransaction.CompactAuthoritativeStore(t.Context(), repo, lineage)
	if err != nil {
		t.Fatalf("open compact store: %v", err)
	}
	assertApprovedCompactAuthorityBurned(t, store, lineage)
	if diff := runReviewCLIGit(t, repo, "diff", "--", "unrelated.md"); !strings.Contains(diff, "dirty note outside review scope") {
		t.Fatalf("unrelated dirt changed: %s", diff)
	}
}

// TestSelectorlessStatusResumesCommittedRangeCorrectionRequired checks that a
// committed-range lineage in correction_required keeps offering its own plan
// on a lineage-bound STATUS, that drift outside the frozen manifest routes to
// recovery, that drift inside it routes like the explicit selector, and that a
// current-changes companion joins only once tracked (#2379, #1596, #4094).
func TestSelectorlessStatusResumesCommittedRangeCorrectionRequired(t *testing.T) {
	reviewEnabledHome(t)

	t.Run("clean committed range resumes its frozen correction target", func(t *testing.T) {
		repo := initReviewCLIRepo(t)
		const lineage = "committed-range-correction-selectorless"
		k18CloseCommittedBaseDiffIntoCorrectionRequired(t, repo, lineage)
		writeUndeclaredWorkspaceFile(t, repo, "scratch.txt", "local-only notes\n", 0o644)
		record := k18LoadRecord(t, repo, lineage)
		if record.State.State != reviewtransaction.StateCorrectionRequired || record.State.CurrentSnapshot.Kind != reviewtransaction.TargetBaseDiff ||
			len(record.State.InitialSnapshot.IntendedUntracked) != 0 {
			t.Fatalf("fixture authority = state %s kind %s untracked %v, want correction_required base-diff with no untracked",
				record.State.State, record.State.CurrentSnapshot.Kind, record.State.InitialSnapshot.IntendedUntracked)
		}
		frozen := record.State.CurrentSnapshot.Identity

		status := negotiatedReviewStatusForLineage(t, repo, lineage)
		if status.Applicability != reviewtransaction.TargetApplicabilityCurrent || status.Authority == nil ||
			status.Authority.LineageID != lineage || status.Authority.State != reviewtransaction.StateCorrectionRequired {
			t.Fatalf("selectorless committed-range correction status = applicability %s authority %s", status.Applicability, k18JSON(status.Authority))
		}
		next := status.NextTransition
		if next == nil || next.Kind != reviewNextTransitionCollect || next.ReasonCode != "correction_plan_required" || next.CorrectionRequest == nil {
			t.Fatalf("selectorless committed-range correction transition = %s", k18JSON(next))
		}
		if status.TargetIdentity != frozen || next.CorrectionRequest.TargetIdentity != frozen {
			t.Fatalf("selectorless committed-range bindings = status %s request %s, want %s", status.TargetIdentity, next.CorrectionRequest.TargetIdentity, frozen)
		}
		k18CaptureOfferedPlan(t, repo, status, "capture status-offered correction plan", "--correction-lines", "1")
	})

	t.Run("committed drift outside the frozen manifest routes to recovery", func(t *testing.T) {
		repo := initReviewCLIRepo(t)
		const lineage = "committed-range-correction-drift"
		k18CloseCommittedBaseDiffIntoCorrectionRequired(t, repo, lineage)
		frozen := k18LoadRecord(t, repo, lineage).State.CurrentSnapshot.Identity
		k18PlainCommit(t, repo, "unrelated.go", "package unrelated\n", "drift outside the reviewed range")

		status := negotiatedReviewStatusForLineage(t, repo, lineage)
		if status.TargetIdentity == frozen {
			t.Fatalf("drifted committed range kept the frozen identity %s", frozen)
		}
		next := status.NextTransition
		if next != nil && next.ReasonCode == "correction_plan_required" {
			t.Fatalf("drifted committed range was offered the frozen correction plan: %s", k18JSON(next))
		}
		if status.Action != reviewtransaction.TargetStatusActionRecover || status.ActionDisposition != reviewtransaction.RecoveryScopeChanged ||
			status.Authority == nil || status.Authority.LineageID != lineage ||
			next == nil || next.Kind != reviewNextTransitionExecute || next.Execute == nil || next.Execute.Operation != "review.recover" {
			t.Fatalf("drifted committed range status = action %s disposition %s authority %s transition %s, want review.recover for scope_changed",
				status.Action, status.ActionDisposition, k18JSON(status.Authority), k18JSON(next))
		}
	})

	t.Run("committed drift inside the frozen manifest matches the explicit selector", func(t *testing.T) {
		repo := initReviewCLIRepo(t)
		const lineage = "committed-range-correction-in-manifest"
		k18CloseCommittedBaseDiffIntoCorrectionRequired(t, repo, lineage)
		record := k18LoadRecord(t, repo, lineage)
		writeReviewStartCandidate(t, repo, "candidate.go", k18OneLineCandidateV2, 0o644)
		runReviewCLIGit(t, repo, "commit", "-qam", "edit the reviewed path")

		selectorless := negotiatedReviewStatusForLineage(t, repo, lineage)
		var out bytes.Buffer
		if err := RunReview([]string{
			"status", "--cwd", repo, "--contract", ReviewIntegrationContractV2, "--next-transition", "--lineage", lineage,
			"--base-ref", record.State.CurrentSnapshot.BaseTree, "--committed-only",
		}, &out); err != nil {
			t.Fatalf("explicit committed-range status: %v\n%s", err, out.String())
		}
		var explicit ReviewTargetStatusResult
		decodeStrictReviewJSON(t, out.Bytes(), &explicit)
		if selectorless.TargetIdentity == record.State.CurrentSnapshot.Identity ||
			selectorless.TargetIdentity != explicit.TargetIdentity || selectorless.Applicability != explicit.Applicability ||
			selectorless.Action != explicit.Action || selectorless.NextTransition == nil || explicit.NextTransition == nil ||
			selectorless.NextTransition.ReasonCode != explicit.NextTransition.ReasonCode {
			t.Fatalf("selectorless status = %s, explicit = %s, want identical routing", k18JSON(selectorless), k18JSON(explicit))
		}
	})

	t.Run("current-changes correction admits a new companion only once tracked", func(t *testing.T) {
		repo := initReviewCLIRepo(t)
		lineage := closeReviewLineageIntoCorrectionRequired(t, repo, "current-changes-correction-selectorless")
		writeUndeclaredWorkspaceFile(t, repo, "candidate_test.go", "package candidate\n", 0o644)

		status := negotiatedReviewStatusForLineage(t, repo, lineage)
		next := status.NextTransition
		if status.Authority == nil || status.Authority.LineageID != lineage || status.Authority.State != reviewtransaction.StateCorrectionRequired ||
			next == nil || next.Kind != reviewNextTransitionCollect || next.ReasonCode != "correction_plan_required" ||
			next.Collect == nil || len(next.Collect.Inputs) != 1 {
			t.Fatalf("STATUS with the untracked companion = authority %s transition %s; want the same correction plan", k18JSON(status.Authority), k18JSON(next))
		}
		if !slices.Equal(status.Projection.Paths, []string{"candidate.go"}) || len(status.Projection.IntendedUntracked) != 0 {
			t.Fatalf("untracked companion entered the frozen scope: %s", k18JSON(status.Projection))
		}
		k18CaptureOfferedPlan(t, repo, status, "capture correction plan", "--correction-lines=1")

		runReviewCLIGit(t, repo, "add", "--", "candidate_test.go")
		tracked := intendedUntrackedStatus(t, repo, "--lineage="+lineage, "--agent=claude-code")
		request := tracked.ValidationRequest
		if tracked.Authority == nil || tracked.Authority.LineageID != lineage || tracked.Authority.State != reviewtransaction.StateCorrectionRequired ||
			tracked.NextTransition == nil || tracked.NextTransition.ReasonCode != "targeted_validation_required" ||
			request == nil || request.LineageID != lineage || !slices.Equal(request.CorrectionPaths, []string{"candidate_test.go"}) ||
			len(tracked.Projection.IntendedUntracked) != 0 {
			t.Fatalf("tracking the companion did not bring it into this correction: %s", k18JSON(tracked))
		}
	})
}

// k18ReplaceBaseRef returns a copy of args whose first --base-ref= token names
// baseRef; without one it appends that token and --committed-only.
func k18ReplaceBaseRef(args []string, baseRef string) []string {
	replaced := slices.Clone(args)
	for index, token := range replaced {
		if strings.HasPrefix(token, "--base-ref=") {
			replaced[index] = "--base-ref=" + baseRef
			return replaced
		}
	}
	return append(replaced, "--base-ref="+baseRef, "--committed-only")
}

// TestExplicitCommittedRangeStatusPreservesFrozenUntrackedExclusion checks
// that a committed-range correction keeps its frozen empty untracked selection
// when STATUS names the same committed base, while a different base inherits
// nothing and changes nothing (#6058).
func TestExplicitCommittedRangeStatusPreservesFrozenUntrackedExclusion(t *testing.T) {
	const (
		modeContinuation = "continuation"
		modePinned       = "pinned commit"
		modeSelectorless = "selectorless"
		modeLiteralBase  = "literal base"
	)
	rows := []struct {
		name   string
		mode   string
		wanted bool
	}{
		{name: "exact-returned-continuation", mode: modeContinuation, wanted: true},
		{name: "pinned-starting-commit", mode: modePinned, wanted: true},
		{name: "selectorless-re-entry", mode: modeSelectorless, wanted: true},
		{name: "conflicting-base-does-not-inherit", mode: modeLiteralBase},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			reviewEnabledHome(t)
			repo := initReviewCLIRepo(t)
			const lineage = "committed-range-correction-explicit-bound-6058"
			closure := k18CloseCommittedBaseDiffIntoCorrectionRequired(t, repo, lineage)
			record := k18LoadRecord(t, repo, lineage)
			if record.State.State != reviewtransaction.StateCorrectionRequired || record.State.CurrentSnapshot.Kind != reviewtransaction.TargetBaseDiff ||
				len(record.State.InitialSnapshot.IntendedUntracked) != 0 {
				t.Fatalf("fixture authority = state %s kind %s untracked %v, want correction_required base-diff with a frozen empty selection",
					record.State.State, record.State.CurrentSnapshot.Kind, record.State.InitialSnapshot.IntendedUntracked)
			}
			if closure == nil || closure.StatusContinuation == nil || closure.StatusContinuation.Operation != "review.status" {
				t.Fatalf("final reviewer capture closure = %s, want the bound review.status continuation", k18JSON(closure))
			}
			frozen := record.State.CurrentSnapshot.Identity
			continuationArgs := k18StatusTokens(closure.StatusContinuation)

			var args []string
			switch row.mode {
			case modeContinuation:
				args = continuationArgs
				if !slices.Contains(args, "--base-ref="+record.State.CurrentSnapshot.BaseTree) || !slices.Contains(args, "--committed-only=true") {
					t.Fatalf("provider-issued continuation = %v, want the frozen committed selector", args)
				}
			case modePinned:
				args = k18ReplaceBaseRef(continuationArgs, k18TrimmedGit(t, repo, "rev-parse", "HEAD~1"))
			case modeSelectorless:
				args = []string{"status", "--cwd", repo, "--contract", ReviewIntegrationContractV2, "--next-transition", "--lineage", lineage}
			case modeLiteralBase:
				args = k18ReplaceBaseRef(continuationArgs, "HEAD")
			}

			writeUndeclaredWorkspaceFile(t, repo, "unrelated-scratch.txt", "local-only notes\n", 0o644)
			var out bytes.Buffer
			runErr := RunReview(args, &out)

			if !row.wanted {
				if runErr == nil {
					var status ReviewTargetStatusResult
					decodeStrictReviewJSON(t, out.Bytes(), &status)
					if status.NextTransition != nil && status.NextTransition.ReasonCode == "correction_plan_required" {
						t.Fatalf("conflicting base inherited the frozen correction decision: %s", k18JSON(status.NextTransition))
					}
					if status.TargetIdentity == frozen {
						t.Fatalf("conflicting base resolved to the frozen target identity %s", frozen)
					}
				}
				if after := k18LoadRecord(t, repo, lineage); after.Revision != record.Revision {
					t.Fatalf("rejected conflicting base changed authority revision %s -> %s", record.Revision, after.Revision)
				}
				return
			}

			if runErr != nil {
				t.Fatalf("bound committed-range STATUS: %v\n%s", runErr, out.String())
			}
			var status ReviewTargetStatusResult
			decodeStrictReviewJSON(t, out.Bytes(), &status)
			if err := status.Validate(); err != nil {
				t.Fatalf("bound committed-range STATUS validate: %v", err)
			}
			if status.Authority == nil || status.Authority.LineageID != lineage ||
				status.Authority.State != reviewtransaction.StateCorrectionRequired || status.Authority.Revision != record.Revision {
				t.Fatalf("bound committed-range STATUS authority = %s", k18JSON(status.Authority))
			}
			next := status.NextTransition
			if next == nil || next.Kind != reviewNextTransitionCollect || next.ReasonCode != "correction_plan_required" || next.CorrectionRequest == nil {
				t.Fatalf("bound committed-range STATUS transition = %s, want the correction plan collect", k18JSON(next))
			}
			if status.TargetIdentity != frozen || next.CorrectionRequest.TargetIdentity != frozen {
				t.Fatalf("bound committed-range bindings = status %s request %s, want %s", status.TargetIdentity, next.CorrectionRequest.TargetIdentity, frozen)
			}
			planned := k18CaptureOfferedPlan(t, repo, status, "capture the offered correction plan", "--correction-lines", "1")
			var accepted reviewCorrectionPlanCaptureResult
			decodeStrictReviewJSON(t, planned, &accepted)
			if accepted.LineageID != lineage || accepted.TargetIdentity != frozen || accepted.State != reviewtransaction.StateCorrectionRequired {
				t.Fatalf("accepted correction plan = %s", fmt.Sprintf("%+v", accepted))
			}
		})
	}
}
