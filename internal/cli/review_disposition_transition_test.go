package cli

import (
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// These tests drive newReviewNextTransition directly with a damaged-authority
// status. The real CLI execution of a disposition is pinned in
// review_damaged_store_repair_test.go, and replaying identical plan bytes is
// covered by TestAuthorityDispositionExecuteReplayConvergesWithoutDoubleMove
// in internal/reviewtransaction.

const (
	k19TransitionRepairActor  = "maintainer@example.com"
	k19TransitionRepairReason = "quarantine forged recovery authorization"
)

// k19CorruptedAuthorityStatus is a corrupted, manually repairable status. It
// is fed straight to the router and never validated as an envelope.
func k19CorruptedAuthorityStatus() ReviewTargetStatusResult {
	return ReviewTargetStatusResult{
		Applicability:  reviewtransaction.TargetApplicabilityCorrupted,
		Action:         reviewtransaction.TargetStatusActionRepairAuthority,
		Replayability:  reviewtransaction.ReplayabilityManualActionRequired,
		TargetIdentity: k19SHA("b"),
	}
}

func k19CorruptedDispositionStatus() ReviewTargetStatusResult {
	status := k19CorruptedAuthorityStatus()
	status.Repair = reviewtransaction.UnsupportedAuthorityRepairAssessment()
	status.Disposition = &ReviewRepairDispositionProviderInputs{
		PlanDigest:                 k19SHA("d"),
		AuthorityInventoryRevision: k19SHA("e"),
		SeedLineageID:              "review-damaged-closure-seed",
		SeedExpectedRevision:       k19SHA("f"),
	}
	return status
}

func k19DispositionInput(authorization string) reviewNextTransitionInput {
	return reviewNextTransitionInput{
		RepairActor:         k19TransitionRepairActor,
		RepairReason:        k19TransitionRepairReason,
		RepairAuthorization: authorization,
	}
}

func k19ArgumentValue(arguments []ReviewTransitionArgument, name string) (string, bool) {
	for _, argument := range arguments {
		if argument.Name == name {
			return argument.Value, true
		}
	}
	return "", false
}

func TestReviewNextTransitionDispositionCollectThenExecute(t *testing.T) {
	t.Parallel()

	t.Run("collect when authorization inputs are missing", func(t *testing.T) {
		next := newReviewNextTransition(k19CorruptedDispositionStatus(), nil, nil, nil, reviewNextTransitionInput{})
		if next.Kind != reviewNextTransitionCollect {
			t.Fatalf("next transition kind = %q, want collect: %+v", next.Kind, next)
		}
		if next.Collect == nil || len(next.Collect.Inputs) != 1 || next.Collect.Inputs[0].Name != "disposition_authorization" {
			t.Fatalf("collect inputs = %+v, want a single disposition_authorization input", next.Collect)
		}
		arguments := next.Collect.Inputs[0].Arguments
		digest, _ := k19ArgumentValue(arguments, "plan-digest")
		inventory, _ := k19ArgumentValue(arguments, "inventory-revision")
		if digest != k19SHA("d") || inventory != k19SHA("e") {
			t.Fatalf("collect arguments do not carry the plan_digest/inventory_revision preview: %+v", arguments)
		}
	})

	t.Run("execute once actor/reason/authorization are supplied", func(t *testing.T) {
		input := k19DispositionInput("sha256:real-disposition-authorization-bytes-never-emitted")
		next := newReviewNextTransition(k19CorruptedDispositionStatus(), nil, nil, nil, input)
		if next.Kind != reviewNextTransitionExecute || next.Execute == nil || next.Execute.Operation != "review.repair" {
			t.Fatalf("execute operation = %+v, want review.repair", next)
		}
		arguments := next.Execute.Arguments
		for _, want := range []struct{ name, value string }{
			{"plan-digest", k19SHA("d")},
			{"inventory-revision", k19SHA("e")},
			{"actor", k19TransitionRepairActor},
			{"reason", k19TransitionRepairReason},
		} {
			got, ok := k19ArgumentValue(arguments, want.name)
			if !ok {
				t.Fatalf("execute arguments are missing %s: %+v", want.name, arguments)
			}
			if got != want.value {
				t.Fatalf("execute argument %s = %q, want %q", want.name, got, want.value)
			}
		}
		if value, ok := k19ArgumentValue(arguments, "authorization"); ok && value != "provided" {
			t.Fatalf("execute authorization argument leaks bytes: %q, want the \"provided\" sentinel", value)
		}
		for _, flag := range []string{"--plan-digest", "--inventory-revision", "--actor", "--reason", "--authorization"} {
			if !strings.Contains(next.Execute.Command, flag) {
				t.Fatalf("rendered command line is missing a required flag: %s in %q", flag, next.Execute.Command)
			}
		}
	})
}

func TestReviewNextTransitionCorruptedWithNeitherRepairNorDispositionStops(t *testing.T) {
	t.Parallel()
	next := newReviewNextTransition(k19CorruptedAuthorityStatus(), nil, nil, nil, reviewNextTransitionInput{})
	if next.Kind != reviewNextTransitionStop || next.ReasonCode != "corrupted_or_unverifiable_authority" {
		t.Fatalf("next transition = %+v, want stop/corrupted_or_unverifiable_authority (unchanged pre-Wave-6 behavior)", next)
	}
}

func TestReviewDispositionTransitionTokensCarryNoAuthorizationBytes(t *testing.T) {
	t.Parallel()
	const secret = "sha256:top-secret-disposition-authorization-must-never-appear-in-output"
	next := newReviewNextTransition(k19CorruptedDispositionStatus(), nil, nil, nil, k19DispositionInput(secret))
	if next.Execute == nil {
		t.Fatalf("expected an execute transition, got %+v", next)
	}
	for _, argument := range next.Execute.Arguments {
		if strings.Contains(argument.Token, secret) || strings.Contains(argument.Value, secret) {
			t.Fatalf("emitted argument leaks the real authorization bytes: %+v", argument)
		}
	}
	if strings.Contains(next.Execute.Command, secret) {
		t.Fatalf("rendered command line leaks the real authorization bytes: %s", next.Execute.Command)
	}
	for _, argument := range next.Execute.Arguments {
		if argument.Token == "" {
			t.Fatalf("argument %s has no token — did not run through reviewTokenizedTransitionArguments: %+v", argument.Name, argument)
		}
	}
}
