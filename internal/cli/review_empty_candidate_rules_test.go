package cli

import (
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// Issues #2584, #4412 and #3102: an empty workspace candidate must not be
// offered a START its own preflight refuses. STATUS derives an unambiguous
// committed range instead, asks for a base when the range is ambiguous, and a
// zero-path base diff stops.

// derivedCommittedRangeBaseCommit is a commit-shaped base distinct from every
// tree used below.
const derivedCommittedRangeBaseCommit = "1111111111111111111111111111111111111111"

// emptyWorkspaceCandidateStatus is an unrelated workspace status whose base
// and candidate trees are equal, so the candidate has no paths.
func emptyWorkspaceCandidateStatus() ReviewTargetStatusResult {
	return ReviewTargetStatusResult{
		Contract:       ReviewIntegrationContractV2,
		Applicability:  reviewtransaction.TargetApplicabilityUnrelated,
		Action:         reviewtransaction.TargetStatusActionStart,
		Replayability:  reviewtransaction.ReplayabilityNotReplayable,
		TargetIdentity: k13Hash("b"),
		Projection: ReviewTargetStatusProjection{
			Kind:                 reviewtransaction.TargetCurrentChanges,
			Projection:           reviewtransaction.ProjectionWorkspace,
			BaseTree:             k13Tree("c"),
			CurrentCandidateTree: k13Tree("c"),
			Paths:                nil,
		},
	}
}

// derivedCommittedRangeStatus is the status STATUS builds after deriving a
// committed range from an empty workspace candidate.
func derivedCommittedRangeStatus() *ReviewTargetStatusResult {
	base := k13Tree("c")
	candidate := k13Tree("d")
	digest := k13Hash("e")
	return &ReviewTargetStatusResult{
		Schema:                ReviewIntegrationStatusSchema,
		Contract:              ReviewIntegrationContractV2,
		Operation:             "review.status",
		Applicability:         reviewtransaction.TargetApplicabilityUnrelated,
		Action:                reviewtransaction.TargetStatusActionStart,
		Replayability:         reviewtransaction.ReplayabilityNotReplayable,
		TargetIdentity:        reviewtransaction.IdentityForComponents(reviewtransaction.TargetBaseDiff, reviewtransaction.ProjectionWorkspace, base, candidate, digest),
		repositoryRoot:        "/review-empty-candidate-repo",
		committedRangeBaseRef: derivedCommittedRangeBaseCommit,
		Projection: ReviewTargetStatusProjection{
			Kind:                 reviewtransaction.TargetBaseDiff,
			Projection:           reviewtransaction.ProjectionWorkspace,
			BaseTree:             base,
			CurrentCandidateTree: candidate,
			PathsDigest:          digest,
			Paths:                []string{"internal/cli/review_next_transition.go"},
		},
	}
}

// k13EmptyCandidateInput is the routing input every empty-candidate test uses.
var k13EmptyCandidateInput = reviewNextTransitionInput{StartLineage: "review-empty-candidate"}

// k13AttachNextTransition stores the routed transition on result.
func k13AttachNextTransition(result *ReviewTargetStatusResult) {
	result.NextTransition = &ReviewNextTransition{}
	*result.NextTransition = newReviewNextTransition(*result, nil, nil, nil, k13EmptyCandidateInput)
}

func TestNegotiatedStatusDerivesCommittedRangeStartForEmptyWorkspaceCandidate(t *testing.T) {
	derived := derivedCommittedRangeStatus()
	got := newReviewNextTransition(*derived, nil, nil, nil, k13EmptyCandidateInput)
	if got.Kind != reviewNextTransitionExecute || got.ReasonCode != "fresh_target_ready" {
		t.Fatalf("transition = %s/%s, want execute/fresh_target_ready", got.Kind, got.ReasonCode)
	}
	if got.Execute == nil || got.Execute.Operation != "review.start" {
		t.Fatalf("execute = %#v, want review.start", got.Execute)
	}
	arguments, err := reviewTransitionArgumentMap(got.Execute.Arguments, got.Execute.Operation)
	if err != nil {
		t.Fatalf("argument map: %v", err)
	}
	if arguments["base-ref"] != derivedCommittedRangeBaseCommit {
		t.Fatalf("base-ref = %q, want the derived commit %q", arguments["base-ref"], derivedCommittedRangeBaseCommit)
	}
	if arguments["committed-only"] != "true" {
		t.Fatalf("committed-only = %q, want true", arguments["committed-only"])
	}
	if arguments["target"] != derived.TargetIdentity {
		t.Fatalf("target = %q, want %q", arguments["target"], derived.TargetIdentity)
	}
	if got.Execute.Binding.TargetIdentity != derived.TargetIdentity {
		t.Fatalf("binding target = %q, want %q", got.Execute.Binding.TargetIdentity, derived.TargetIdentity)
	}
	if err := got.Validate(); err != nil {
		t.Fatalf("transition does not validate: %v", err)
	}
}

func TestNegotiatedStatusCollectsBaseRefForAmbiguousCommittedRange(t *testing.T) {
	got := newReviewNextTransition(emptyWorkspaceCandidateStatus(), nil, nil, nil, k13EmptyCandidateInput)
	if got.Kind != reviewNextTransitionCollect || got.ReasonCode != "empty_candidate_base_ref_required" {
		t.Fatalf("transition = %s/%s, want collect/empty_candidate_base_ref_required", got.Kind, got.ReasonCode)
	}
	if got.Execute != nil {
		t.Fatalf("collection also offers a command: %#v", got.Execute)
	}
	if got.Collect == nil || len(got.Collect.Inputs) != 1 {
		t.Fatalf("collection = %#v, want one input", got.Collect)
	}
	input := got.Collect.Inputs[0]
	if input.Name != "base_ref" || input.CaptureOperation != "external.select_base_ref" || input.Submission != nil {
		t.Fatalf("input = %#v, want an external base_ref selection without submission", input)
	}
	for _, argument := range input.Arguments {
		if argument.Name == "base_ref" || argument.Name == "base-ref" {
			t.Fatalf("collection pre-selects the base: %#v", argument)
		}
	}
}

func TestNegotiatedEmptyCandidateCollectionIsRepresentable(t *testing.T) {
	got := newReviewNextTransition(emptyWorkspaceCandidateStatus(), nil, nil, nil, k13EmptyCandidateInput)
	if err := got.Validate(); err != nil {
		t.Fatalf("collection does not validate: %v", err)
	}
}

func TestNegotiatedEmptyCandidateCollectionSatisfiesStatusTargetValidation(t *testing.T) {
	result := emptyWorkspaceCandidateStatus()
	k13AttachNextTransition(&result)
	if err := result.validateNextTransitionTargets(); err != nil {
		t.Fatalf("target validation: %v", err)
	}
}

func TestNegotiatedDerivedCommittedRangeSatisfiesStatusTargetValidation(t *testing.T) {
	result := *derivedCommittedRangeStatus()
	k13AttachNextTransition(&result)
	if result.NextTransition.Kind != reviewNextTransitionExecute {
		t.Fatalf("kind = %q (%s), want execute", result.NextTransition.Kind, result.NextTransition.ReasonCode)
	}
	if err := result.validateNextTransitionTargets(); err != nil {
		t.Fatalf("target validation: %v", err)
	}
}

func TestNegotiatedEmptyCandidateCollectionRejectsMalformedStatusTarget(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*ReviewNextTransition)
	}{
		{"missing collection", func(next *ReviewNextTransition) { next.Collect = nil }},
		{"wrong input name", func(next *ReviewNextTransition) { next.Collect.Inputs[0].Name = "lineage_selection" }},
		{"wrong target arguments", func(next *ReviewNextTransition) { next.Collect.Inputs[0].Arguments[0].Value = k13Hash("a") }},
		{"missing target arguments", func(next *ReviewNextTransition) { next.Collect.Inputs[0].Arguments = nil }},
		{"multiple inputs", func(next *ReviewNextTransition) {
			next.Collect.Inputs = append(next.Collect.Inputs, next.Collect.Inputs[0])
		}},
		{"unexpected submission descriptor", func(next *ReviewNextTransition) {
			next.Collect.Inputs[0].Submission = &ReviewTransitionSubmission{}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result := emptyWorkspaceCandidateStatus()
			k13AttachNextTransition(&result)
			tc.mutate(result.NextTransition)
			if err := result.validateNextTransitionTargets(); err == nil {
				t.Fatal("malformed empty-candidate collection passed target validation")
			}
		})
	}
}

func TestNegotiatedDerivedCommittedRangeRejectsMalformedStatusTarget(t *testing.T) {
	setArgument := func(t *testing.T, transition *ReviewNextTransition, name, value string) {
		t.Helper()
		for index := range transition.Execute.Arguments {
			if transition.Execute.Arguments[index].Name == name {
				transition.Execute.Arguments[index].Value = value
				return
			}
		}
		t.Fatalf("derived execute has no %q argument to mutate", name)
	}
	cases := []struct {
		name   string
		mutate func(*testing.T, *ReviewTargetStatusResult)
	}{
		{"execute paired with the empty workspace projection", func(_ *testing.T, result *ReviewTargetStatusResult) {
			result.Projection = emptyWorkspaceCandidateStatus().Projection
		}},
		{"wrong base-ref", func(t *testing.T, result *ReviewTargetStatusResult) {
			setArgument(t, result.NextTransition, "base-ref", strings.Repeat("2", 40))
		}},
		{"wrong target", func(t *testing.T, result *ReviewTargetStatusResult) {
			setArgument(t, result.NextTransition, "target", k13Hash("a"))
		}},
		{"dropped committed-only", func(t *testing.T, result *ReviewTargetStatusResult) {
			setArgument(t, result.NextTransition, "committed-only", "false")
		}},
		{"wrong operation", func(_ *testing.T, result *ReviewTargetStatusResult) {
			result.NextTransition.Execute.Operation = "review.validate"
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result := *derivedCommittedRangeStatus()
			k13AttachNextTransition(&result)
			tc.mutate(t, &result)
			if err := result.validateNextTransitionTargets(); err == nil {
				t.Fatal("malformed derived committed range passed target validation")
			}
		})
	}
}

func TestNegotiatedStatusKeepsStartForNonEmptyWorkspaceCandidate(t *testing.T) {
	status := emptyWorkspaceCandidateStatus()
	status.Projection.Paths = []string{"internal/cli/review_next_transition.go"}
	status.Projection.CurrentCandidateTree = k13Tree("d")
	got := newReviewNextTransition(status, nil, nil, nil, k13EmptyCandidateInput)
	if got.Kind != reviewNextTransitionExecute || got.ReasonCode != "fresh_target_ready" || got.Execute == nil || got.Execute.Operation != "review.start" {
		t.Fatalf("transition = %#v, want execute review.start/fresh_target_ready", got)
	}
}

func TestNegotiatedStatusStopsZeroPathBaseDiffCandidate(t *testing.T) {
	status := emptyWorkspaceCandidateStatus()
	status.Projection.Kind = reviewtransaction.TargetBaseDiff
	status.Action = reviewtransaction.TargetStatusActionStop
	status.Replayability = reviewtransaction.ReplayabilityManualActionRequired
	got := newReviewNextTransition(status, nil, nil, nil, reviewNextTransitionInput{StartLineage: "review-empty-base-diff"})
	if got.Kind != reviewNextTransitionStop || got.ReasonCode != "empty_base_diff_bootstrap_required" {
		t.Fatalf("transition = %s/%s, want stop/empty_base_diff_bootstrap_required", got.Kind, got.ReasonCode)
	}
	if got.Execute != nil || got.Collect != nil {
		t.Fatalf("zero-path base diff stop carries a command or a collection: %#v", got)
	}
	status.NextTransition = &got
	if err := status.validateNextTransitionTargets(); err != nil {
		t.Fatalf("target validation: %v", err)
	}
}
