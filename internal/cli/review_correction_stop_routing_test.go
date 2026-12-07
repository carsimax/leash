package cli

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	rt "github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// Package-seam tests of the stop that a correction_required authority takes
// when STATUS has no correction request to offer.

// k17CorrectionRequiredStatus is a minimal current-target STATUS whose
// authority sits in correction_required under the given repository root.
func k17CorrectionRequiredStatus(lineage, root string) ReviewTargetStatusResult {
	status := ReviewTargetStatusResult{
		Applicability:  rt.TargetApplicabilityCurrent,
		TargetIdentity: "sha256:" + strings.Repeat("b", 64),
		Authority: &ReviewTargetStatusAuthority{
			LineageID: lineage,
			Revision:  "sha256:" + strings.Repeat("a", 64),
			State:     rt.StateCorrectionRequired,
		},
	}
	status.repositoryRoot = root
	return status
}

func TestCorrectionRequiredStopNamesOnlyAnUnbuildableRequest(t *testing.T) {
	t.Parallel()

	unbuildable := fmt.Errorf("build: %w", rt.ErrCorrectionPlanRequestUnbuildable)
	causes := []struct {
		name string
		err  error
		want string
	}{
		{"unbuildable request", unbuildable, "correction_request_unavailable"},
		{"authority refusal", errors.New("correction plan request findings are not satisfied by admitted compact authority"), "corrupted_or_unverifiable_authority"},
		{"no recorded cause", nil, "corrupted_or_unverifiable_authority"},
	}

	for _, forecasted := range []bool{false, true} {
		for _, cause := range causes {
			t.Run(fmt.Sprintf("%s forecasted=%v", cause.name, forecasted), func(t *testing.T) {
				status := k17CorrectionRequiredStatus("correction-request-split", "/review-next-transition-repo")
				got := newReviewNextTransition(status, nil, nil, cause.err, reviewNextTransitionInput{CorrectionForecasted: forecasted})
				if want := reviewStopTransition(cause.want); got != want {
					t.Fatalf("transition = %+v, want exactly %+v", got, want)
				}
				if horizon := newReviewForecast(got).Horizon; horizon != ForecastHorizonTerminal {
					t.Fatalf("forecast horizon = %s, want terminal", horizon)
				}
			})
		}
	}
}

func TestUnavailableCorrectionReleaseRequiresEligibility(t *testing.T) {
	probes := []struct {
		name        string
		eligibility *rt.CompactAbandonEligibility
		want        bool
	}{
		{"unprobed or failed probe", nil, false},
		{"ineligible", &rt.CompactAbandonEligibility{}, false},
		{"eligible", &rt.CompactAbandonEligibility{Eligible: true}, true},
	}

	for _, probe := range probes {
		t.Run(probe.name, func(t *testing.T) {
			status := k17CorrectionRequiredStatus("release-prediction", "/review-release-repo")
			got := newReviewNextTransition(status, nil, nil, rt.ErrCorrectionPlanRequestUnbuildable,
				reviewNextTransitionInput{CorrectionReleaseEligibility: probe.eligibility})
			if got.Kind != reviewNextTransitionStop || got.ReasonCode != "correction_request_unavailable" {
				t.Fatalf("transition = %s/%s, want stop/correction_request_unavailable", got.Kind, got.ReasonCode)
			}
			if offered := got.Continuation != nil; offered != probe.want {
				t.Fatalf("release continuation offered = %v, want %v: %+v", offered, probe.want, got.Continuation)
			}
			if newReviewForecast(got).Horizon != ForecastHorizonTerminal {
				t.Fatal("release must not make the frozen lineage resumable")
			}
			if !probe.want {
				return
			}
			if got.Continuation.Operation != "abandon" || strings.Contains(got.Continuation.Command, "--maintainer-authorization") {
				t.Fatalf("release continuation = %+v, want an abandon that invents no authorization", got.Continuation)
			}
		})
	}
}
