package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// reviewCorrectionContextBudgetCode names a correction whose targeted
// validation request cannot fit the runtime context budget.
const reviewCorrectionContextBudgetCode = "correction_context_budget_exceeded"

var reviewCorrectionContextBudgetReason = reviewPreflightReason{
	Code:       reviewCorrectionContextBudgetCode,
	Message:    "The correction evidence and its recorded findings exceed the native context budget, so the targeted validation run cannot be assembled; this review authority has to be released instead of retried.",
	NextAction: "stop",
}

const (
	r7CorrectionBudgetPreamble = "This candidate's correction evidence plus its recorded findings cannot fit the runtime context budget, and that evidence is never truncated, so no retry of this targeted validation can succeed."
	r7CorrectionDisableTail    = "run `" + reviewModeDisableCloneCommand + "` " + reviewModeDisableCloneCaveat + " to deliver under ordinary repository policy instead."
	r7CorrectionReleaseDetail  = "Runs the release this stop requires. Printed flagless on purpose: it refuses with the exact binding template and names where every remaining value is read (--lineage, --expected-revision, --actor, --reason and the eight-line --maintainer-authorization), which no producer may invent on a maintainer's behalf."
)

// r7CorrectionContextBudgetProbe builds the real targeted validator request
// for the state's correction and reports whether it fits.
func r7CorrectionContextBudgetProbe(ctx context.Context, repo string, state reviewtransaction.CompactState, revision string) (reviewLensContextProbeOutcome, error) {
	correction, err := reviewProviderTargetedValidatorCorrection(ctx, repo, state)
	if err == nil {
		_, err = reviewProviderNewTargetedValidatorRequest(ctx, repo, state, revision, correction)
	}
	switch {
	case err == nil:
		return r7LensContextRepresentable, nil
	case reviewIsLensContextBudgetRefusal(err):
		return r7LensContextOverBudget, nil
	default:
		return reviewLensContextUnproven, err
	}
}

// reviewCorrectionContextBudgetExhausted is true only when the correction
// probe proves the request over budget.
func reviewCorrectionContextBudgetExhausted(ctx context.Context, repo string, state reviewtransaction.CompactState, revision string) bool {
	outcome, _ := r7CorrectionContextBudgetProbe(ctx, repo, state, revision)
	return outcome == r7LensContextOverBudget
}

// reviewCorrectionContextBudgetRefusal classifies a failed targeted validator
// request build; a budget failure becomes a stop that names the release.
func reviewCorrectionContextBudgetRefusal(ctx context.Context, repo, lineage string, err error) error {
	if !reviewIsLensContextBudgetRefusal(err) {
		return reviewPreflightError(err)
	}
	eligibility, inspectErr := reviewtransaction.InspectCompactPristineAbandonment(ctx, repo, lineage)
	if inspectErr != nil {
		eligibility = reviewtransaction.CompactAbandonEligibility{}
	}
	return reviewPreflightRefusal(reviewCorrectionContextBudgetReason, &reviewLensContextError{
		Code:   reviewCorrectionContextBudgetCode,
		Action: reviewCorrectionContextBudgetAction(eligibility, repo, lineage),
	})
}

// reviewCorrectionContextBudgetAction tells the operator how to leave a
// correction that cannot be validated within the budget.
func reviewCorrectionContextBudgetAction(eligibility reviewtransaction.CompactAbandonEligibility, repo, lineage string) string {
	if !eligibility.Eligible {
		return r7CorrectionBudgetPreamble + " This review's authority cannot be released automatically in its current state, so ask a maintainer to inspect it, or " + r7CorrectionDisableTail
	}
	return r7CorrectionBudgetPreamble + fmt.Sprintf(
		" Review authority DOES exist for this work, so it has to be released rather than left in place: run `lsh review abandon --cwd %q --lineage %q --expected-revision %q --reason operator_disposition --actor <you> --maintainer-authorization <binding>` (run `lsh review abandon` with no flags to print the exact binding template and where every value is read; the frozen candidate it binds is %q). Then review this change as smaller candidates, or ",
		repo, lineage, eligibility.Revision, eligibility.SnapshotIdentity) + r7CorrectionDisableTail
}

// reviewCorrectionReleaseContinuation is the flagless abandon continuation
// printed beside a correction budget stop when release is possible.
func reviewCorrectionReleaseContinuation(repo, agent string, eligibility *reviewtransaction.CompactAbandonEligibility) *ReviewStopContinuation {
	repo = strings.TrimSpace(repo)
	if repo == "" || eligibility == nil || !eligibility.Eligible {
		return nil
	}
	return &ReviewStopContinuation{
		Operation: "abandon",
		Command:   managedAssetsContinuationExecutable() + " review abandon --cwd " + reviewTransitionShellWord(repo),
		Agent:     strings.TrimSpace(agent),
		Detail:    r7CorrectionReleaseDetail,
	}
}

// reviewProviderCaptureBudgetRefusal classifies a provider role request
// failure, giving budget failures their own stop reason.
func reviewProviderCaptureBudgetRefusal(err error) error {
	if !reviewIsLensContextBudgetRefusal(err) {
		return reviewPreflightError(err)
	}
	return reviewPreflightRefusal(reviewProviderCaptureBudgetReason, err)
}
