package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewerprovider"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// reviewProviderRoleCaptureTimeout bounds one whole role capture command.
var reviewProviderRoleCaptureTimeout = 600 * time.Second

const reviewProviderRoleCaptureSchema = "lsh.review-provider-role-capture/v1"

// reviewProviderRoleCaptureArtifact reports a role capture that did not
// close the review.
type reviewProviderRoleCaptureArtifact struct {
	Schema         string `json:"schema"`
	LineageID      string `json:"lineage_id"`
	TargetIdentity string `json:"target_identity"`
	Role           string `json:"role"`
	Captured       bool   `json:"captured"`
}

// r6RoleCapture is the parsed and resolved binding of one role capture.
type r6RoleCapture struct {
	lineage, target, revision, requestHash string
	runtime                                model.AgentID
	root                                   string
	opaque                                 bool
	store                                  reviewtransaction.CompactStore
	record                                 reviewtransaction.CompactRecord
}

// RunReviewCaptureRefuter runs the compiled refuter on the Go-built refuter
// request and captures its admitted result.
func RunReviewCaptureRefuter(args []string, stdout io.Writer) error {
	ctx, cancel := context.WithTimeout(reviewtransaction.WithGitIdentityMemo(context.Background()), reviewProviderRoleCaptureTimeout)
	defer cancel()
	capture, done, err := r6ResolveRoleCapture(ctx, "capture-refuter", false, args, stdout)
	if err != nil || done {
		return err
	}
	state := capture.record.State
	if state.State != reviewtransaction.StateReviewing || state.InitialSnapshot.Identity != capture.target {
		return r6CaptureBindingMismatch(capture.root, capture.opaque)
	}
	_, captured, err := reviewProviderCaptureRefuter(ctx, capture.root, capture.store, state, state.CapturePhaseRevision, capture.runtime)
	if err != nil {
		return err
	}
	if !captured {
		return reviewPreflightError(errReviewProviderRefuterNotRequired)
	}
	current, err := capture.store.LoadContext(ctx)
	if err != nil {
		return err
	}
	closure, err := closeReviewOnLastCapturedLens(ctx, capture.root, capture.store, current, capture.runtime)
	if err != nil {
		return err
	}
	if closure != nil {
		closure.Operation = reviewCaptureRefuterCaptureOperation
		return encodeReviewJSON(stdout, closure)
	}
	return encodeReviewJSON(stdout, reviewProviderRoleCaptureArtifact{
		Schema: reviewProviderRoleCaptureSchema, LineageID: state.LineageID, TargetIdentity: state.InitialSnapshot.Identity,
		Role: reviewProviderRoleRefuter, Captured: true,
	})
}

// reviewProviderCaptureRefuter runs the compiled refuter for phase and
// captures its admitted result. captured is false when no refuter is required.
func reviewProviderCaptureRefuter(
	ctx context.Context, repo string, store reviewtransaction.CompactStore, state reviewtransaction.CompactState, phase string, runtime model.AgentID,
) (facadeRefuterResult, bool, error) {
	request, err := reviewProviderNewRefuterRequest(ctx, repo, store.Dir, state, phase)
	if errors.Is(err, errReviewProviderRefuterNotRequired) {
		return facadeRefuterResult{}, false, nil
	}
	if err != nil {
		return facadeRefuterResult{}, false, reviewProviderCaptureBudgetRefusal(err)
	}
	request.Runtime = string(runtime)
	contract, err := reviewProviderRoleContractFor(reviewProviderRoleRefuter)
	if err != nil {
		return facadeRefuterResult{}, false, err
	}
	prompt, err := reviewProviderRolePrompt(contract, request, string(runtime))
	if err != nil {
		return facadeRefuterResult{}, false, reviewProviderCaptureBudgetRefusal(err)
	}
	adapter, err := reviewProviderAdapter(reviewProviderRoleRefuter, runtime)
	if err != nil {
		return facadeRefuterResult{}, false, err
	}
	result, raw, err := reviewProviderCaptureRetry(ctx, adapter, reviewerprovider.NewInvocation(prompt), string(runtime),
		func(_ context.Context, raw []byte) (facadeRefuterResult, error) {
			return reviewProviderAdmitRefuterRaw(request, raw)
		},
		r6RejectedResultPreserver(repo, state.LineageID, reviewProviderRoleRefuter),
		func() string { return reviewProviderCaptureContinuation(string(runtime), state.LineageID) }, nil)
	if err != nil {
		return facadeRefuterResult{}, false, r6RoleRetryFailure(err)
	}
	captured, err := reviewProviderCaptureAdmittedRefuterResult(ctx, repo, store, state, phase, request, result, raw)
	if err != nil {
		return facadeRefuterResult{}, false, err
	}
	return captured, true, nil
}

// RunReviewCaptureValidation runs the compiled targeted validator on the
// frozen targeted validation request and captures its admitted result.
func RunReviewCaptureValidation(args []string, stdout io.Writer) error {
	ctx, cancel := context.WithTimeout(reviewtransaction.WithGitIdentityMemo(context.Background()), reviewProviderRoleCaptureTimeout)
	defer cancel()
	capture, done, err := r6ResolveRoleCapture(ctx, "capture-validation", true, args, stdout)
	if err != nil || done {
		return err
	}
	if capture.record.State.State == reviewtransaction.StateEscalated {
		return r6ReplayRejectedValidation(capture, stdout)
	}
	state := capture.record.State
	correction, err := reviewProviderTargetedValidatorCorrection(ctx, capture.root, state)
	if err != nil {
		return reviewPreflightError(err)
	}
	request, err := reviewProviderNewTargetedValidatorRequest(ctx, capture.root, state, capture.revision, correction)
	if err != nil {
		return reviewCorrectionContextBudgetRefusal(ctx, capture.root, capture.lineage, err)
	}
	if err := r6CheckValidationBinding(capture, request.ValidationRequest); err != nil {
		return err
	}
	adapter, err := reviewProviderAdapter(reviewProviderRoleTargetedValidator, capture.runtime)
	if err != nil {
		return err
	}
	type admitted struct {
		result     facadeValidationResult
		validation reviewtransaction.ScopedValidationResult
	}
	value, _, err := reviewProviderCaptureRetry(ctx, adapter, request.Invocation, string(capture.runtime),
		func(_ context.Context, raw []byte) (admitted, error) {
			result, validation, err := reviewProviderAdmitTargetedValidatorRaw(request, raw)
			return admitted{result, validation}, err
		},
		r6RejectedResultPreserver(capture.root, state.LineageID, reviewProviderRoleTargetedValidator),
		func() string { return reviewProviderCaptureContinuation(string(capture.runtime), state.LineageID) },
		func(err error) bool { return !errors.Is(err, errReviewTargetedValidationInconclusive) })
	if err != nil {
		return r6RoleRetryFailure(err)
	}
	closure, err := reviewProviderCaptureAdmittedTargetedValidatorResult(ctx, capture.root, capture.store, state, correction, request.ValidationRequest, value.result, value.validation)
	if err != nil {
		return err
	}
	return encodeReviewJSON(stdout, closure)
}

// r6ReplayRejectedValidation prints the closure of a targeted validator
// result already admitted with a rejection.
func r6ReplayRejectedValidation(capture r6RoleCapture, stdout io.Writer) error {
	request, err := reviewtransaction.RebuildAdmittedTargetedValidationRequest(capture.record.State, capture.revision)
	if err != nil {
		return reviewPreflightRefusal(reviewPreflightCaptureBindingMismatchReason, err)
	}
	if err := r6CheckValidationBinding(capture, request); err != nil {
		return err
	}
	closure, err := newCorrectionCapturedValidatorClosure(capture.root, capture.record.State, capture.record.Revision, request)
	if err != nil {
		return err
	}
	return encodeReviewJSON(stdout, closure)
}

func r6CheckValidationBinding(capture r6RoleCapture, request reviewtransaction.TargetedValidationRequest) error {
	if request.CorrectionTargetIdentity != capture.target || request.RequestHash != capture.requestHash {
		return r6CaptureBindingMismatch(capture.root, capture.opaque)
	}
	return nil
}

// r6RoleRetryFailure classifies a failed role capture: a refusal after a
// model output is provider-side, an inconclusive validation is a preflight
// refusal, and a transport failure keeps its own error.
func r6RoleRetryFailure(err error) error {
	var refused *reviewProviderCaptureRefusedError
	switch {
	case errors.As(err, &refused):
		return reviewPreflightRefusal(reviewPreflightProviderCaptureRefusedReason, err)
	case errors.Is(err, errReviewTargetedValidationInconclusive):
		return reviewPreflightError(err)
	}
	return err
}

// r6ResolveRoleCapture parses the role flags, checks them in the documented
// order, and resolves the root and the compact authority. done reports a
// printed help.
func r6ResolveRoleCapture(ctx context.Context, command string, withRequestHash bool, args []string, stdout io.Writer) (r6RoleCapture, bool, error) {
	flags := newReviewFlagSet("review "+command, stdout, "Capture one Go-issued non-lens provider role result bound to compact review authority.")
	agent := flags.String("agent", "", "runtime identity, required for --execute")
	cwd := flags.String("cwd", ".", "repository path")
	execute := flags.Bool("execute", false, "run the Go-owned locked-down compiled adapter on the Go-materialized role request and capture its raw result")
	revision := flags.String("expected-revision", "", "exact compact authority revision")
	lineage := flags.String("lineage", "", "exact review lineage identifier")
	handle := flags.String("repository-context", "", "opaque provider-issued repository context; supplied by the collect transition and verified against --cwd")
	requestHash := new(string)
	if withRequestHash {
		requestHash = flags.String("request-hash", "", "provider-issued frozen targeted validation request hash")
	}
	target := flags.String("target", "", "exact provider-issued target identity for this role")
	if err := parseReviewFlags(flags, args); err != nil {
		return r6RoleCapture{}, false, err
	}
	if reviewHelpRequested(args) {
		return r6RoleCapture{}, true, nil
	}
	runtime, err := r6CheckRoleArguments(command, flags, *lineage, *target, *revision, *agent, *requestHash, *execute, withRequestHash)
	if err != nil {
		return r6RoleCapture{}, false, err
	}
	capture := r6RoleCapture{lineage: *lineage, target: *target, revision: *revision, requestHash: *requestHash, runtime: runtime}
	capture.opaque = strings.TrimSpace(*handle) != ""
	capture.root, err = r6RoleRoot(ctx, *cwd, *handle, capture)
	if err != nil {
		return r6RoleCapture{}, false, err
	}
	capture.store, capture.record, err = discoverCompactFacadeReview(ctx, capture.root, capture.lineage, false)
	if err != nil {
		return r6RoleCapture{}, false, reviewPreflightError(fmt.Errorf("resolve review authority for lineage %q under repository %q: %w", capture.lineage, capture.root, err))
	}
	if err := authorizeReviewAuthorityMutation(ctx, capture.root); err != nil {
		return r6RoleCapture{}, false, err
	}
	return capture, false, nil
}

func r6CheckRoleArguments(command string, flags *flag.FlagSet, lineage, target, revision, agent, requestHash string, execute, withRequestHash bool) (model.AgentID, error) {
	if strings.TrimSpace(lineage) == "" || strings.TrimSpace(target) == "" || strings.TrimSpace(revision) == "" || !execute || flags.NArg() > 0 {
		return "", reviewPreflightError(fmt.Errorf("review %s requires --lineage, --target, --expected-revision, --agent, and --execute; `lsh review status --contract %s --next-transition` prints the exact bindings", command, ReviewIntegrationContractV2))
	}
	if strings.TrimSpace(agent) == "" {
		// refusal:by-design operator-knowledge: the caller must name the runtime the compiled adapter runs on
		return "", reviewPreflightError(fmt.Errorf("review %s requires --agent naming the runtime", command))
	}
	if withRequestHash && strings.TrimSpace(requestHash) == "" {
		// refusal:by-design operator-knowledge: the caller must pass the request hash STATUS issued for the frozen validation request
		return "", reviewPreflightError(errors.New("review capture-validation requires --request-hash binding the frozen targeted validation request"))
	}
	runtime, err := reviewRuntimeWithImmutableTransport(strings.TrimSpace(agent))
	if err != nil {
		return "", reviewPreflightError(err)
	}
	return runtime, nil
}

func r6RoleRoot(ctx context.Context, cwd, handle string, capture r6RoleCapture) (string, error) {
	if strings.TrimSpace(handle) != "" {
		return resolveOpaqueReviewRepositoryRoot(ctx, cwd, handle, reviewtransaction.ReviewRepositoryContextBinding{
			LineageID: capture.lineage, TargetIdentity: capture.target, Revision: capture.revision,
		})
	}
	root, err := (reviewtransaction.SnapshotBuilder{Repo: cwd}).ResolveRepositoryRoot(ctx)
	if err != nil {
		return "", reviewPreflightError(fmt.Errorf("resolve review repository root: %w", err))
	}
	return root, nil
}
