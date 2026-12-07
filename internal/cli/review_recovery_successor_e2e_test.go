package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewerprovider"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// The probe helpers below drive the review CLI the way a hosted agent does:
// from the repository as working directory, following only the tokens each
// transition publishes.

func k15ProbeSelectors() []string {
	return []string{
		"status",
		"--contract=lsh.review-integration/v2",
		"--agent=claude-code",
		"--next-transition=true",
		"--lenses=review-risk,review-reliability",
		"--lenses-reason=exercise correction lifecycle for a behavioral candidate",
	}
}

func k15ProbeRun(t *testing.T, args []string) ([]byte, error) {
	t.Helper()
	stop := captureReviewProcessStderr(t)
	var stdout bytes.Buffer
	err := RunReview(args, &stdout)
	stderr := stop()
	if stderr != "" {
		t.Fatalf("review %q wrote unexpected stderr %q\nstdout=%s", args, stderr, stdout.String())
	}
	exit := 0
	if err != nil {
		exit = 1
	}
	t.Logf("lsh review %q: CLI exit %d", args, exit)
	return stdout.Bytes(), err
}

func k15ProbeMustRun(t *testing.T, args []string) []byte {
	t.Helper()
	output, err := k15ProbeRun(t, args)
	if err != nil {
		t.Fatalf("review %q: %v\n%s", args, err, output)
	}
	return output
}

func k15ProbeStatus(t *testing.T, args []string) ReviewTargetStatusResult {
	t.Helper()
	output := k15ProbeMustRun(t, args)
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, output, &status)
	freshStart := status.NextTransition != nil && status.NextTransition.ReasonCode == "fresh_target_ready"
	if !freshStart {
		if err := status.Validate(); err != nil {
			t.Fatalf("status %q is invalid: %v\n%s", args, err, output)
		}
	}
	return status
}

func k15ProbeArgs(t *testing.T, verb string, arguments []ReviewTransitionArgument) []string {
	t.Helper()
	args := []string{verb}
	for _, argument := range arguments {
		if argument.Token == "" {
			t.Fatalf("missing exact token for %s argument %q", verb, argument.Name)
		}
		args = append(args, argument.Token)
	}
	return args
}

func k15ProbeExecutionArgs(t *testing.T, execution *ReviewTransitionExecution, operation string) []string {
	t.Helper()
	if execution == nil || execution.Operation != operation {
		t.Fatalf("expected %s execution, got %+v", operation, execution)
	}
	return k15ProbeArgs(t, strings.TrimPrefix(operation, "review."), execution.Arguments)
}

func k15ProbeGrantArgs(t *testing.T, output []byte) []string {
	t.Helper()
	question := decodeConsentQuestion(t, output)
	if question.Schema != ReviewIntegrationConsentSchemaV3 {
		t.Fatalf("consent schema = %q, want %q", question.Schema, ReviewIntegrationConsentSchemaV3)
	}
	for _, choice := range question.Choices {
		if choice.Answer == "granted" {
			return invocationArgs(t, choice.Invocation)
		}
	}
	t.Fatal("consent relay did not offer a grant")
	return nil
}

func k15ProbeStart(t *testing.T, selectors []string) ReviewIntegrationStartResult {
	t.Helper()
	status := k15ProbeStatus(t, selectors)
	if status.NextTransition == nil || status.NextTransition.ReasonCode != "fresh_target_ready" {
		t.Fatalf("expected a fresh START offer, got %+v", status.NextTransition)
	}
	question := k15ProbeMustRun(t, k15ProbeExecutionArgs(t, status.NextTransition.Execute, "review.start"))
	started := decodeNegotiatedReviewStart(t, k15ProbeMustRun(t, k15ProbeGrantArgs(t, question)))
	if started.State != reviewtransaction.StateReviewing ||
		!reflect.DeepEqual(started.SelectedLenses, []string{reviewtransaction.LensRisk, reviewtransaction.LensReliability}) ||
		started.RepositoryContext == nil {
		t.Fatalf("probe START = state %q lenses %v context %+v", started.State, started.SelectedLenses, started.RepositoryContext)
	}
	return started
}

func k15ProbeCapture(t *testing.T, input ReviewTransitionInput, paths []string, findings []facadeFinding) []byte {
	t.Helper()
	if input.CaptureOperation != "review.capture-result" || input.ArtifactSubject == nil {
		t.Fatalf("probe capture input = %+v", input)
	}
	raw, err := json.Marshal(facadeReviewerResult{
		SubjectHash: input.ArtifactSubject.SubjectHash,
		Inspection: reviewtransaction.ArtifactInspection{
			Status: reviewtransaction.ArtifactInspectionCompleted,
			Paths:  paths,
		},
		Findings: findings,
		Evidence: []string{"inspected the complete frozen candidate"},
	})
	if err != nil {
		t.Fatalf("marshal probe reviewer result: %v", err)
	}
	previous := reviewProviderAdapterFor
	defer func() { reviewProviderAdapterFor = previous }()
	reviewProviderAdapterFor = func(_ reviewerprovider.Contract, agent model.AgentID) (reviewerprovider.Adapter, error) {
		if agent != model.AgentClaudeCode {
			return nil, fmt.Errorf("unexpected reviewer runtime %q", agent)
		}
		return providerTestAdapterFunc(func(_ context.Context, invocation reviewerprovider.Invocation) ([]byte, error) {
			prompt := invocation.Prompt()
			if bytes.Contains(prompt, []byte(`"claims"`)) {
				return json.Marshal(facadeRefuterResult{
					RequestHash: reviewProviderRequestHashForTest(t, prompt),
					Results: []facadeRefuterOutcome{{
						FindingID: "R1-001",
						Outcome:   reviewtransaction.OutcomeCorroborated,
						ProofRefs: []string{"independent reproduction"},
					}},
				})
			}
			return raw, nil
		}), nil
	}
	return k15ProbeMustRun(t, k15ProbeArgs(t, "capture-result", input.Arguments))
}

func k15ProbeReviewerCaptures(t *testing.T, started ReviewIntegrationStartResult, location string) reviewLastEventClosureResult {
	t.Helper()
	status := k15ProbeStatus(t, k15ProbeExecutionArgs(t, started.NextTransition.Execute, "review.status"))
	if status.NextTransition == nil || status.NextTransition.Collect == nil || len(status.NextTransition.Collect.Inputs) != 2 {
		t.Fatalf("expected two reviewer inputs, got %+v", status.NextTransition)
	}
	if started.ChangedPathManifest == nil {
		t.Fatal("START published no changed-path manifest")
	}
	paths := make([]string, 0, len(*started.ChangedPathManifest))
	for _, entry := range *started.ChangedPathManifest {
		paths = append(paths, entry.Path)
	}
	inputs := status.NextTransition.Collect.Inputs
	if inputs[0].ArtifactSubject == nil || inputs[0].ArtifactSubject.Lens != reviewtransaction.LensRisk {
		t.Fatalf("first reviewer input subject = %+v", inputs[0].ArtifactSubject)
	}
	k15ProbeCapture(t, inputs[0], paths, []facadeFinding{{
		ID:                "R1-001",
		Location:          location,
		Severity:          "CRITICAL",
		Claim:             "candidate introduces a deterministic failure",
		ProofRefs:         []string{location + " changed hunk"},
		EvidenceClass:     reviewtransaction.EvidenceDeterministic,
		CausalDisposition: reviewtransaction.CausalIntroduced,
	}})
	var closure reviewLastEventClosureResult
	decodeStrictReviewJSON(t, k15ProbeCapture(t, inputs[1], paths, []facadeFinding{}), &closure)
	if closure.LineageID != started.LineageID || closure.State != reviewtransaction.StateCorrectionRequired ||
		closure.StatusContinuation == nil ||
		closure.StatusContinuation.Binding.LineageID != started.LineageID ||
		closure.StatusContinuation.Binding.TargetIdentity != started.RepositoryContext.TargetIdentity {
		t.Fatalf("reviewer closure = %+v", closure)
	}
	return closure
}

func k15ProbeCorrectionPlan(t *testing.T, closure reviewLastEventClosureResult, lines int) {
	t.Helper()
	status := k15ProbeStatus(t, k15ProbeExecutionArgs(t, closure.StatusContinuation, "review.status"))
	if status.NextTransition == nil || status.NextTransition.ReasonCode != "correction_plan_required" ||
		status.NextTransition.Collect == nil || len(status.NextTransition.Collect.Inputs) != 1 {
		t.Fatalf("expected one correction plan input, got %+v", status.NextTransition)
	}
	submission := status.NextTransition.Collect.Inputs[0].Submission
	if submission == nil || submission.OperationToken != "capture-correction-plan" || submission.Value == nil {
		t.Fatalf("correction plan submission = %+v", submission)
	}
	args := append([]string{submission.OperationToken}, submission.ArgumentTokens...)
	index := submission.Value.SubstitutionLocation + 1
	if index >= len(args) || args[index] != "--correction-lines="+reviewSubmissionValuePlaceholder {
		t.Fatalf("submission slot %d of %q is not the correction-lines placeholder", index, args)
	}
	args[index] = strings.Replace(args[index], reviewSubmissionValuePlaceholder, strconv.Itoa(lines), 1)
	k15ProbeMustRun(t, args)
}

// k15ReplaceSelector clones selectors with the one token that starts with
// prefix replaced by prefix+value.
func k15ReplaceSelector(t *testing.T, selectors []string, prefix, value string) []string {
	t.Helper()
	cloned := append([]string{}, selectors...)
	for index, token := range cloned {
		if strings.HasPrefix(token, prefix) {
			cloned[index] = prefix + value
			return cloned
		}
	}
	t.Fatalf("selector fixture is missing %s", prefix)
	return nil
}

func TestRecoverySuccessorContinuation(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	t.Chdir(repo)
	base := strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", "HEAD"))

	const candidate = "package candidate\n\nfunc Value() int { return 1 }\n\nfunc Name() string { return \"candidate\" }\n\nfunc Enabled() bool { return true }\n"
	writeReviewStartCandidate(t, repo, "candidate.go", candidate, 0o644)
	runReviewCLIGit(t, repo, "commit", "-qm", "reviewed candidate")

	selectors := append(k15ProbeSelectors(), "--base-ref="+base, "--committed-only=true")
	started := k15ProbeStart(t, selectors)
	closure := k15ProbeReviewerCaptures(t, started, "candidate.go:3")
	k15ProbeCorrectionPlan(t, closure, 4)

	writeReviewStartCandidate(t, repo, "candidate.go", strings.Replace(candidate, "return 1", "return 2", 1), 0o644)
	writeReviewStartCandidate(t, repo, "correction.go", "package candidate\n", 0o644)
	runReviewCLIGit(t, repo, "add", "candidate.go")
	runReviewCLIGit(t, repo, "commit", "-qm", "bounded correction expands the committed review scope")

	predecessorArgs := k15ProbeExecutionArgs(t, closure.StatusContinuation, "review.status")
	recovery := k15ProbeStatus(t, predecessorArgs)
	if recovery.ActionDisposition != reviewtransaction.RecoveryScopeChanged || recovery.NextTransition == nil ||
		recovery.NextTransition.ReasonCode != "recovery_authorized" {
		t.Fatalf("recovery status = disposition %q next %+v", recovery.ActionDisposition, recovery.NextTransition)
	}

	var recovered ReviewRecoverResult
	decodeStrictReviewJSON(t, k15ProbeMustRun(t, k15ProbeExecutionArgs(t, recovery.NextTransition.Execute, "review.recover")), &recovered)
	if recovered.State != reviewtransaction.StateReviewing || recovered.LineageID == started.LineageID ||
		recovered.Recovery.PredecessorLineageID != started.LineageID {
		t.Fatalf("recovered = %+v", recovered)
	}

	before := k15ProbeMustRun(t, []string{"inspect-authority"})
	var inspection ReviewInspectAuthorityResult
	decodeStrictReviewJSON(t, before, &inspection)
	if !inspection.Complete || !inspection.Valid || inspection.Totals.CompactEntries != 2 || len(inspection.Edges) != 1 ||
		!inspection.Edges[0].Valid || inspection.Edges[0].SuccessorLineageID != recovered.LineageID ||
		len(inspection.SanctionedExits) != 0 {
		t.Fatalf("inspect-authority = %s", before)
	}
	assertInspectionUnchanged := func(t *testing.T) {
		t.Helper()
		if after := k15ProbeMustRun(t, []string{"inspect-authority"}); !bytes.Equal(after, before) {
			t.Fatalf("inspect-authority changed:\nbefore=%s\nafter=%s", before, after)
		}
	}

	forkOutput, forkErr := k15ProbeRun(t, predecessorArgs)
	var fork ReviewIntegrationFailure
	decodeStrictReviewJSON(t, forkOutput, &fork)
	wantForkCause := "recovery predecessor already has successor " + recovered.LineageID +
		"; inspect the existing authority with the requested repository as the working directory; re-run: lsh review inspect-authority"
	if forkErr == nil || fork.Code != "invalid_request" || fork.Phase != "preflight" ||
		fork.MutationOutcome != ReviewMutationNotStarted || fork.Cause != wantForkCause {
		t.Fatalf("predecessor status after recovery = err %v failure %+v", forkErr, fork)
	}

	const wantSelectorCause = "review status --request-context, --escalate-item, and --escalate-reason only preflight a fresh START, but the next transition is collect \"reviewer_results_required\"; rerun `lsh review status --contract lsh.review-integration/v2 --next-transition` without them and follow its transition, then pass them again to the STATUS that offers review.start"
	for _, tc := range []struct {
		name        string
		prefix      string
		replacement string
	}{
		{name: "different lens set", prefix: "--lenses=", replacement: "review-risk"},
		{name: "different lens reason", prefix: "--lenses-reason=", replacement: "a different reason for the same lenses"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := k15ReplaceSelector(t, selectors, tc.prefix, tc.replacement)
			output, err := k15ProbeRun(t, args)
			assertInspectionUnchanged(t)
			if err == nil || !json.Valid(output) {
				t.Fatalf("changed START selectors = err %v output %s", err, output)
			}
			failure := decodeReviewIntegrationFailure(t, output)
			if failure.Operation != "review.status" || failure.Phase != "preflight" || failure.Code != "invalid_request" ||
				failure.MutationOutcome != ReviewMutationNotStarted || failure.NextAction != "correct_request" ||
				failure.Continuation != nil || failure.Cause != wantSelectorCause {
				t.Fatalf("changed START selectors failure = %+v", failure)
			}
		})
	}

	status := k15ProbeStatus(t, selectors)
	if status.Authority == nil || status.Authority.LineageID != recovered.LineageID || status.Authority.State != reviewtransaction.StateReviewing ||
		status.TargetIdentity != recovered.TargetIdentity || status.NextTransition == nil || status.NextTransition.Collect == nil ||
		len(status.NextTransition.Collect.Inputs) != 2 {
		t.Fatalf("successor status = authority %+v target %q next %+v", status.Authority, status.TargetIdentity, status.NextTransition)
	}
	assertInspectionUnchanged(t)

	t.Run("without START lens flags", func(t *testing.T) {
		args := make([]string, 0, len(selectors))
		for _, token := range selectors {
			if strings.HasPrefix(token, "--lenses=") || strings.HasPrefix(token, "--lenses-reason=") {
				continue
			}
			args = append(args, token)
		}
		withoutLenses := k15ProbeStatus(t, args)
		if withoutLenses.TargetIdentity != status.TargetIdentity ||
			!reflect.DeepEqual(withoutLenses.Authority, status.Authority) ||
			!reflect.DeepEqual(withoutLenses.NextTransition, status.NextTransition) {
			t.Fatalf("status without lens flags diverged:\n%+v\n%+v", withoutLenses.NextTransition, status.NextTransition)
		}
		assertInspectionUnchanged(t)
		var artifact reviewResultArtifact
		decodeStrictReviewJSON(t, k15ProbeCapture(t, withoutLenses.NextTransition.Collect.Inputs[0], []string{"candidate.go", "correction.go"}, []facadeFinding{}), &artifact)
		if artifact.LineageID != recovered.LineageID || artifact.TargetIdentity != recovered.TargetIdentity || artifact.Lens != reviewtransaction.LensRisk {
			t.Fatalf("successor capture artifact = %+v", artifact)
		}
	})
}
