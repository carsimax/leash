package cli

import (
	"context"
	"errors"
	"io"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

const reviewCaptureCorrectionPlanOperation = "review.capture-correction-plan"

// reviewCorrectionPlanCaptureResult reports a recorded correction forecast.
// It shares the last-event closure schema id with a different field set.
type reviewCorrectionPlanCaptureResult struct {
	Schema          string                  `json:"schema"`
	Operation       string                  `json:"operation"`
	LineageID       string                  `json:"lineage_id"`
	TargetIdentity  string                  `json:"target_identity"`
	RequestHash     string                  `json:"request_hash"`
	CorrectionLines int                     `json:"correction_lines"`
	State           reviewtransaction.State `json:"state"`
	StoreRevision   string                  `json:"store_revision"`
}

// RunReviewCaptureCorrectionPlan records the positive pre-edit correction
// forecast for a correction-required review and opens its bounded correction.
func RunReviewCaptureCorrectionPlan(args []string, stdout io.Writer) error {
	flags := newReviewFlagSet("review capture-correction-plan", stdout, "Capture the exact bounded correction forecast for one correction-required review.")
	lines := flags.Int("correction-lines", 0, "positive pre-edit correction line forecast")
	cwd := flags.String("cwd", ".", "repository path")
	revisionFlag := flags.String("expected-revision", "", "exact compact authority revision")
	lineageFlag := flags.String("lineage", "", "exact review lineage identifier")
	contextFlag := flags.String("repository-context", "", "opaque provider-issued repository context; supplied by the collect transition and verified against --cwd")
	requestFlag := flags.String("request-hash", "", "provider-issued correction plan request hash")
	targetFlag := flags.String("target", "", "exact provider-issued review target identity")
	if err := parseReviewFlags(flags, args); err != nil {
		return err
	}
	if reviewHelpRequested(args) {
		return nil
	}
	lineage := strings.TrimSpace(*lineageFlag)
	target := strings.TrimSpace(*targetFlag)
	revision := strings.TrimSpace(*revisionFlag)
	requestHash := strings.TrimSpace(*requestFlag)
	if flags.NArg() != 0 || lineage == "" || target == "" || revision == "" || requestHash == "" || *lines <= 0 {
		// refusal:by-design operator-knowledge: only the operator holds the bindings and the forecast this capture requires
		return reviewPreflightError(errors.New("review capture-correction-plan requires --lineage, --target, --expected-revision, --request-hash, and positive --correction-lines"))
	}

	ctx := reviewtransaction.WithGitIdentityMemo(context.Background())
	handle := strings.TrimSpace(*contextFlag)
	var root string
	if handle != "" {
		resolved, err := resolveOpaqueReviewRepositoryRoot(ctx, *cwd, handle, reviewtransaction.ReviewRepositoryContextBinding{
			LineageID: lineage, TargetIdentity: target, Revision: revision,
		})
		if err != nil {
			return err
		}
		if err := authorizeReviewAuthorityMutation(ctx, resolved); err != nil {
			return err
		}
		root = resolved
	} else {
		resolved, err := resolveReviewMutationRoot(ctx, *cwd)
		if err != nil {
			return err
		}
		root = resolved
	}

	store, record, err := discoverCompactFacadeReview(ctx, root, lineage, false)
	if err != nil {
		if handle != "" {
			return reviewOpaqueContextCause(r7AuthorityUnavailableCode, r7OpaqueContextRefresh, err)
		}
		return reviewPreflightError(err)
	}
	state := record.State
	if state.CapturePhaseRevision != revision || state.State != reviewtransaction.StateCorrectionRequired ||
		state.CurrentSnapshot.Identity != target {
		return reviewPreflightRefusal(reviewPreflightCaptureBindingMismatchReason,
			errors.New("correction-plan capture binding does not match the current correction authority; rerun `"+reviewNextTransitionRefreshCommand+"` before retrying"))
	}
	request, err := reviewtransaction.BuildCorrectionPlanRequest(state, revision)
	if err != nil {
		return reviewPreflightRefusal(reviewPreflightCaptureBindingMismatchReason, err)
	}
	if request.RequestHash != requestHash || request.TargetIdentity != target {
		return reviewPreflightRefusal(reviewPreflightCaptureBindingMismatchReason,
			errors.New("correction-plan capture request does not match current authority; rerun `"+reviewNextTransitionRefreshCommand+"` before retrying"))
	}
	if err := state.BeginCorrection(*lines); err != nil {
		return reviewPreflightError(err)
	}
	storeRevision, err := store.Replace(record.Revision, "review/begin-fix", state)
	if err != nil {
		return err
	}
	return encodeReviewJSON(stdout, reviewCorrectionPlanCaptureResult{
		Schema:          reviewLastEventClosureSchema,
		Operation:       reviewCaptureCorrectionPlanOperation,
		LineageID:       state.LineageID,
		TargetIdentity:  target,
		RequestHash:     requestHash,
		CorrectionLines: *lines,
		State:           state.State,
		StoreRevision:   storeRevision,
	})
}
