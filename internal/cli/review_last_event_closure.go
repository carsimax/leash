package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

const (
	reviewLastEventClosureSchema = "lsh.review-last-event-closure/v1"
	reviewAcknowledgedSchema     = "lsh.review-acknowledged/v1"

	reviewApprovedLastEventAcknowledgementAction = "the approved review completed on the last admitted event and awaits its exact acknowledgement"
	reviewRejectedValidatorCause                 = "targeted_validator_rejected"

	r7CorrectionRequiredClosureAction = "candidate-caused severe findings require one bounded correction"
	r7EscalatedClosureAction          = "review completed with inconclusive severe findings; maintainer action is informational"
	r7RejectedInformationalAction     = "the targeted validator rejected the correction; maintainer action is informational"
	r7RejectedStoppedAction           = "the targeted validator rejected the correction; the lineage is stopped. "

	r7CaptureResultOperation     = "review/capture-result"
	r7CaptureValidationOperation = "review/capture-validation"
)

// reviewLastEventClosureResult is printed when an admitted capture was the
// last event of its phase and the review closed on it.
type reviewLastEventClosureResult struct {
	Schema                    string                                              `json:"schema"`
	Operation                 string                                              `json:"operation"`
	LineageID                 string                                              `json:"lineage_id"`
	State                     reviewtransaction.State                             `json:"state"`
	Action                    string                                              `json:"action"`
	TargetedValidatorEvidence *reviewtransaction.CompactTargetedValidatorEvidence `json:"targeted_validator_evidence,omitempty"`
	Escalation                *reviewtransaction.CompactEscalationEvidence        `json:"escalation,omitempty"`
	AdvisoryFindings          *reviewtransaction.AdvisoryFindingSet               `json:"advisory_findings,omitempty"`
	ReviewerResults           *[]reviewtransaction.LensResult                     `json:"reviewer_results,omitempty"`
	StatusContinuation        *ReviewTransitionExecution                          `json:"status_continuation,omitempty"`
	Acknowledgement           *ReviewTransitionExecution                          `json:"acknowledgement,omitempty"`
	StoreRevision             string                                              `json:"store_revision"`
}

// reviewAcknowledgedResult reports a burned approved authority.
type reviewAcknowledgedResult struct {
	Schema           string `json:"schema"`
	Operation        string `json:"operation"`
	Action           string `json:"action"`
	LineageID        string `json:"lineage_id"`
	TargetIdentity   string `json:"target_identity"`
	ConsumedRevision string `json:"consumed_revision"`
	Authority        string `json:"authority"`
}

// RunReviewAcknowledgeApproved burns an approved authority with its exact
// acknowledgement token. Its flag set writes nowhere.
func RunReviewAcknowledgeApproved(args []string, stdout io.Writer) error {
	flags := newReviewFlagSet("review acknowledge-approved", io.Discard, "Burn one approved review authority with its exact acknowledgement token.")
	cwd := flags.String("cwd", ".", "repository path")
	revision := flags.String("expected-revision", "", "exact approved authority revision")
	lineage := flags.String("lineage", "", "exact review lineage identifier")
	target := flags.String("target", "", "exact approved target identity")
	token := flags.String("token", "", "exact approved acknowledgement token")
	if err := parseReviewFlags(flags, args); err != nil {
		return err
	}
	if reviewHelpRequested(args) {
		return nil
	}
	if flags.NArg() != 0 {
		// refusal:by-design operator-knowledge: the operator drops the stray argument they typed
		return fmt.Errorf("unexpected review acknowledge-approved argument %q", flags.Arg(0))
	}
	if *lineage == "" || *target == "" || *revision == "" || *token == "" {
		// refusal:by-design operator-knowledge: only the operator holds the approved acknowledgement binding
		return errors.New("review acknowledge-approved requires --lineage, --target, --expected-revision, and --token")
	}
	ctx := reviewtransaction.WithGitIdentityMemo(context.Background())
	if err := reviewtransaction.AcknowledgeApprovedCompactAuthority(ctx, *cwd, *lineage, *target, *revision, *token); err != nil {
		return err
	}
	return encodeReviewJSON(stdout, reviewAcknowledgedResult{
		Schema:           reviewAcknowledgedSchema,
		Operation:        "review/acknowledge-approved",
		Action:           "acknowledged",
		LineageID:        *lineage,
		TargetIdentity:   *target,
		ConsumedRevision: *revision,
		Authority:        "burned",
	})
}

// r7PersistClosedState writes the closed state: an approved state through
// its acknowledgement commit, anything else through an ordinary replace.
func r7PersistClosedState(ctx context.Context, store reviewtransaction.CompactStore, record reviewtransaction.CompactRecord, operation, approvedWrap string, state reviewtransaction.CompactState) (string, *reviewtransaction.ApprovedCompactAcknowledgement, error) {
	if state.State == reviewtransaction.StateApproved {
		acknowledgement, err := reviewtransaction.CommitApprovedCompactAcknowledgement(ctx, store, record.Revision, operation, state)
		if err != nil {
			return "", nil, fmt.Errorf("%s: %w", approvedWrap, err)
		}
		return acknowledgement.ExpectedRevision, &acknowledgement, nil
	}
	revision, err := store.Replace(record.Revision, operation, state)
	if err != nil {
		return "", nil, err
	}
	return revision, nil, nil
}

// closeReviewOnLastCapturedLens completes the review when the admitted lens
// capture was the last one of its phase. It returns (nil, nil) when it was
// not the last event, or when a required refuter cannot run in process.
func closeReviewOnLastCapturedLens(ctx context.Context, repo string, store reviewtransaction.CompactStore, record reviewtransaction.CompactRecord, runtime model.AgentID) (*reviewLastEventClosureResult, error) {
	for {
		state := record.State
		phase := state.CapturePhaseRevision
		artifacts, err := discoverCapturedReviewerArtifacts(ctx, repo, store.Dir, state, phase)
		if err != nil {
			return nil, err
		}
		if len(artifacts) < len(state.SelectedLenses) {
			return nil, nil
		}
		view, _, err := capturedCompactReviewView(ctx, repo, store.Dir, state, phase)
		if err != nil {
			return nil, err
		}
		input := compactReviewInputFromView(view)
		claims, err := reviewProviderRefuterClaims(state.InitialSnapshot.Identity, input, state.RuntimeAgent)
		if err != nil && !errors.Is(err, errReviewProviderRefuterNotRequired) {
			return nil, err
		}
		if err == nil && len(claims) > 0 {
			_, readErr := readCapturedProviderRefuterResult(ctx, repo, store.Dir, state, phase)
			if errors.Is(readErr, errReviewProviderRefuterResultNotCaptured) {
				if !reviewProviderCaptureRuntime(runtime) {
					return nil, nil
				}
				_, captured, captureErr := reviewProviderCaptureRefuter(ctx, repo, store, state, phase, runtime)
				if captureErr != nil {
					return nil, captureErr
				}
				if !captured {
					return nil, errors.New("compiled provider refuter was required but no result was captured; rerun `" + reviewNextTransitionRefreshCommand + "` and follow its capture route")
				}
				reloaded, loadErr := store.Load()
				if loadErr != nil {
					return nil, loadErr
				}
				record = reloaded
				continue
			}
			if readErr != nil {
				return nil, readErr
			}
			view, _, err = capturedCompactReviewView(ctx, repo, store.Dir, state, phase)
			if err != nil {
				return nil, err
			}
			input = compactReviewInputFromView(view)
		}
		return r7CompleteLastCapturedLens(ctx, repo, store, record, runtime, view, input)
	}
}

func r7CompleteLastCapturedLens(ctx context.Context, repo string, store reviewtransaction.CompactStore, record reviewtransaction.CompactRecord, runtime model.AgentID, view reviewtransaction.CompactReviewView, input reviewtransaction.CompactReviewInput) (*reviewLastEventClosureResult, error) {
	state := record.State
	state.ReviewerContextLevel = ""
	if err := state.CompleteReview(input); err != nil {
		return nil, err
	}
	if state.State == reviewtransaction.StateValidating {
		if err := state.CloseCleanReviewOnLastEvent(); err != nil {
			return nil, err
		}
	}
	storeRevision, acknowledgement, err := r7PersistClosedState(ctx, store, record, "review/complete-review",
		"commit approved review acknowledgement with final lens capture", state)
	if err != nil {
		return nil, err
	}
	closure := &reviewLastEventClosureResult{
		Schema:        reviewLastEventClosureSchema,
		Operation:     r7CaptureResultOperation,
		LineageID:     state.LineageID,
		State:         state.State,
		StoreRevision: storeRevision,
	}
	switch state.State {
	case reviewtransaction.StateApproved:
		results := append([]reviewtransaction.LensResult{}, view.LensResults...)
		closure.Action = reviewApprovedLastEventAcknowledgementAction
		closure.AdvisoryFindings = reviewtransaction.AdvisoryFindingSetFor(state)
		closure.ReviewerResults = &results
		closure.Acknowledgement = reviewApprovedAcknowledgementTransition(repo, *acknowledgement)
	case reviewtransaction.StateCorrectionRequired:
		continuation := reviewCorrectionStatusContinuation(repo, state, storeRevision, runtime)
		if continuation == nil {
			// refusal:by-design human-authority: an authority with an unknown target kind needs maintainer inspection
			return nil, fmt.Errorf("correction-required review has unsupported initial target kind %q", state.InitialSnapshot.Kind)
		}
		closure.Action = r7CorrectionRequiredClosureAction
		closure.StatusContinuation = continuation
	case reviewtransaction.StateEscalated:
		closure.Action = r7EscalatedClosureAction
		closure.Escalation = state.EscalationEvidence()
	default:
		// refusal:by-design human-authority: a review closing into an unknown state needs maintainer inspection
		return nil, fmt.Errorf("last reviewer capture produced unsupported state %q", state.State)
	}
	return closure, nil
}

// closeCorrectionOnCapturedValidator completes the correction verification
// after an admitted targeted validator result.
func closeCorrectionOnCapturedValidator(ctx context.Context, repo string, store reviewtransaction.CompactStore, record reviewtransaction.CompactRecord, fix reviewtransaction.Snapshot, request reviewtransaction.TargetedValidationRequest, validation reviewtransaction.ScopedValidationResult) (*reviewLastEventClosureResult, error) {
	if reviewtransaction.ValidateTargetedValidationRequest(request) != nil ||
		validation.TargetedValidationRequestHash != request.RequestHash ||
		validation.CorrectionTargetIdentity != request.CorrectionTargetIdentity {
		// refusal:by-design operator-knowledge: the validator result must be captured against the exact issued request
		return nil, errors.New("targeted validator result does not bind the correction request")
	}
	builder := reviewtransaction.SnapshotBuilder{Repo: repo}
	actual, err := builder.ChangedLines(ctx, fix)
	if err != nil {
		return nil, err
	}
	complete, err := builder.BuildCorrectedCandidate(ctx, record.State.InitialSnapshot, fix)
	if err != nil {
		return nil, err
	}
	state := record.State
	if err := state.CompleteCorrectionVerification(fix, actual, validation, complete); err != nil {
		return nil, err
	}
	storeRevision, acknowledgement, err := r7PersistClosedState(ctx, store, record, "review/complete-correction-verification",
		"commit approved review acknowledgement with targeted validator capture", state)
	if err != nil {
		return nil, err
	}
	closure := &reviewLastEventClosureResult{
		Schema:           reviewLastEventClosureSchema,
		Operation:        r7CaptureValidationOperation,
		LineageID:        state.LineageID,
		State:            state.State,
		AdvisoryFindings: reviewtransaction.AdvisoryFindingSetFor(state),
		StoreRevision:    storeRevision,
	}
	switch state.State {
	case reviewtransaction.StateApproved:
		view, err := state.CompactReviewView()
		if err != nil {
			return nil, fmt.Errorf("derive approved reviewer results for terminal validator closure: %w", err)
		}
		results := append([]reviewtransaction.LensResult{}, view.LensResults...)
		closure.Action = reviewApprovedLastEventAcknowledgementAction
		closure.ReviewerResults = &results
		closure.Acknowledgement = reviewApprovedAcknowledgementTransition(repo, *acknowledgement)
	case reviewtransaction.StateEscalated:
		closure.Escalation = state.EscalationEvidence()
		closure.Action = reviewRejectedValidatorClosureAction(repo, closure.Escalation)
	default:
		// refusal:by-design human-authority: a correction closing into an unknown state needs maintainer inspection
		return nil, fmt.Errorf("targeted validator capture produced unsupported state %q", state.State)
	}
	return closure, nil
}

// newCorrectionCapturedValidatorClosure replays the closure of an admitted
// validator rejection without writing to the store.
func newCorrectionCapturedValidatorClosure(repo string, state reviewtransaction.CompactState, revision string, request reviewtransaction.TargetedValidationRequest) (*reviewLastEventClosureResult, error) {
	if reviewtransaction.ValidateTargetedValidationRequest(request) != nil || state.State != reviewtransaction.StateEscalated || len(state.CorrectionAttempts) == 0 {
		// refusal:by-design human-authority: only an escalated correction authority can replay its rejection
		return nil, errors.New("targeted validator closure does not bind an escalated correction")
	}
	attempt := state.CorrectionAttempts[len(state.CorrectionAttempts)-1]
	if request.RequestHash != attempt.TargetedValidationRequestHash || request.CorrectionTargetIdentity != attempt.CorrectionTargetIdentity {
		// refusal:by-design human-authority: a replay bound to another correction needs maintainer inspection
		return nil, errors.New("targeted validator closure request does not bind the terminal correction")
	}
	evidence, found, err := state.AdmittedTargetedValidatorEvidence(state.CapturePhaseRevision, request.CorrectionTargetIdentity, request.RequestHash)
	if err != nil || !found {
		// refusal:by-design human-authority: a terminal rejection without its evidence needs maintainer inspection
		return nil, errors.New("targeted validator closure has no canonical rejection evidence")
	}
	rebuilt := reviewtransaction.ScopedValidationResult{
		LedgerIDs:                     append([]string(nil), state.FixFindingIDs...),
		FollowUps:                     evidence.FollowUps,
		OriginalCriteria:              attempt.OriginalCriteria,
		CorrectionRegression:          attempt.CorrectionRegression,
		TargetedValidationRequestHash: attempt.TargetedValidationRequestHash,
		CorrectionTargetIdentity:      attempt.CorrectionTargetIdentity,
	}
	if evidence.Validate(request, rebuilt) != nil || (attempt.OriginalCriteria.Passed && attempt.CorrectionRegression.Passed) {
		// refusal:by-design human-authority: evidence inconsistent with its rejected verdict needs maintainer inspection
		return nil, errors.New("targeted validator closure evidence does not match its rejected verdict")
	}
	escalation := state.EscalationEvidence()
	return &reviewLastEventClosureResult{
		Schema:                    reviewLastEventClosureSchema,
		Operation:                 r7CaptureValidationOperation,
		LineageID:                 state.LineageID,
		State:                     state.State,
		Action:                    reviewRejectedValidatorClosureAction(repo, escalation),
		TargetedValidatorEvidence: &evidence,
		Escalation:                escalation,
		AdvisoryFindings:          reviewtransaction.AdvisoryFindingSetFor(state),
		StoreRevision:             revision,
	}, nil
}

// reviewLastCapturedLensClosureSuperseded reports whether a sibling capture
// already closed the review this record belonged to.
func reviewLastCapturedLensClosureSuperseded(store reviewtransaction.CompactStore, record reviewtransaction.CompactRecord) bool {
	current, err := store.Load()
	if errors.Is(err, os.ErrNotExist) {
		return true
	}
	if err != nil {
		return false
	}
	return current.Revision != record.Revision && current.State.State != reviewtransaction.StateReviewing
}

// reviewApprovedAcknowledgementTransition is the execute transition that
// burns an approved authority.
func reviewApprovedAcknowledgementTransition(repo string, acknowledgement reviewtransaction.ApprovedCompactAcknowledgement) *ReviewTransitionExecution {
	transition := reviewExecuteTransition("approved_acknowledgement_required", "review.acknowledge-approved",
		[]ReviewTransitionArgument{
			{Name: "cwd", Value: repo},
			{Name: "lineage", Value: acknowledgement.LineageID},
			{Name: "target", Value: acknowledgement.TargetIdentity},
			{Name: "expected-revision", Value: acknowledgement.ExpectedRevision},
			{Name: "token", Value: acknowledgement.Token},
		},
		[]ReviewTransitionArgument{{Name: "state", Value: string(reviewtransaction.StateApproved)}},
		ReviewTransitionBinding{
			LineageID:      acknowledgement.LineageID,
			Revision:       acknowledgement.ExpectedRevision,
			TargetIdentity: acknowledgement.TargetIdentity,
		}, nil)
	return transition.Execute
}

// reviewCorrectionStatusContinuation is the status transition a
// correction-required closure prints; nil for an unsupported target kind.
func reviewCorrectionStatusContinuation(repo string, state reviewtransaction.CompactState, revision string, runtime model.AgentID) *ReviewTransitionExecution {
	arguments := []ReviewTransitionArgument{
		{Name: "cwd", Value: repo},
		{Name: "contract", Value: ReviewIntegrationContractV2},
		{Name: "next-transition", Value: "true"},
		{Name: "lineage", Value: state.LineageID},
	}
	if runtime != "" {
		arguments = append(arguments, ReviewTransitionArgument{Name: "agent", Value: string(runtime)})
	}
	initial := state.InitialSnapshot
	staged := initial.Projection == reviewtransaction.ProjectionStaged
	switch initial.Kind {
	case reviewtransaction.TargetBaseDiff:
		arguments = append(arguments,
			ReviewTransitionArgument{Name: "base-ref", Value: initial.BaseTree},
			ReviewTransitionArgument{Name: "committed-only", Value: "true"})
	case reviewtransaction.TargetCurrentChanges:
		if staged {
			arguments = append(arguments, ReviewTransitionArgument{Name: "projection", Value: string(reviewtransaction.ProjectionStaged)})
		}
	case reviewtransaction.TargetBaseWorkspaceOverlay:
		arguments = append(arguments,
			ReviewTransitionArgument{Name: "base-ref", Value: initial.BaseTree},
			ReviewTransitionArgument{Name: "workspace-overlay", Value: "true"})
		if staged {
			arguments = append(arguments, ReviewTransitionArgument{Name: "projection", Value: string(reviewtransaction.ProjectionStaged)})
		}
	default:
		return nil
	}
	transition := reviewExecuteTransition("correction_status_required", "review.status", arguments,
		[]ReviewTransitionArgument{{Name: "state", Value: string(reviewtransaction.StateCorrectionRequired)}},
		ReviewTransitionBinding{LineageID: state.LineageID, Revision: revision, TargetIdentity: initial.Identity}, nil)
	return transition.Execute
}

// reviewRejectedValidatorClosureAction is the closure action of a rejected
// targeted validation.
func reviewRejectedValidatorClosureAction(repo string, escalation *reviewtransaction.CompactEscalationEvidence) string {
	if escalation == nil || escalation.Cause != reviewRejectedValidatorCause {
		return r7RejectedInformationalAction
	}
	return r7RejectedStoppedAction + reviewRejectedValidatorPreflightGuidance(repo, "this closure's lineage_id and store_revision")
}

// reviewRejectedValidatorPreflightGuidance names the read-only repair
// preflight and how to match its selector against bindingFields.
func reviewRejectedValidatorPreflightGuidance(repo, bindingFields string) string {
	command := reviewTransitionCommandLine("review.repair", reviewTokenizedTransitionArguments([]ReviewTransitionArgument{
		{Name: "cwd", Value: repo},
		{Name: "contract", Value: ReviewIntegrationContractV2},
		{Name: "preflight", Value: "true"},
	}))
	return "For read-only maintainer inspection, run " + r7CodeSpan(command) +
		". Compare a successor-only disposition selector's successor_lineage_id and successor_expected_revision to " + bindingFields +
		". Only on an exact match, consult `lsh review repair --help`. Preflight neither authorizes nor performs release."
}

// r7CodeSpan wraps text in a backtick delimiter one longer than the longest
// backtick run it contains.
func r7CodeSpan(text string) string {
	longest, run := 0, 0
	for _, char := range text {
		if char == '`' {
			run++
			longest = max(longest, run)
			continue
		}
		run = 0
	}
	fence := strings.Repeat("`", longest+1)
	return fence + text + fence
}
