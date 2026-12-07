package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// reviewInspectCandidateTimeout bounds the whole operational phase of one
// candidate inspection.
const reviewInspectCandidateTimeout = 25 * time.Second

const (
	r8InspectReviewingLensPurpose = "reviewing-lens"
	r8InspectForms                = "; run `lsh review inspect-candidate --help` for the closed command forms"
)

const r8ReviewInspectCandidateDetails = "Inspect a provider-bound frozen candidate without reading mutable repository state.\n\n" +
	"Global form: --operation name-status|numstat\n" +
	"Path form: --operation stat|patch --path-index <n>\n" +
	"Object form: --operation object --path-index <n> --side base|candidate"

// reviewInspectCandidateDeps are the seams of one candidate inspection.
type reviewInspectCandidateDeps struct {
	timeout          time.Duration
	operationContext func(context.Context, time.Duration) (context.Context, context.CancelFunc)
	resolve          func(context.Context, string, string, reviewtransaction.ReviewRepositoryContextBinding) (string, error)
	resolveCorrected func(context.Context, string, string, reviewtransaction.ReviewRepositoryContextBinding, string) (reviewtransaction.SnapshotBuilder, reviewtransaction.Snapshot, error)
	discover         func(context.Context, string, string, bool) (reviewtransaction.CompactStore, reviewtransaction.CompactRecord, error)
	inspect          func(reviewtransaction.SnapshotBuilder, context.Context, reviewtransaction.Snapshot, string, int, string) ([]byte, error)
}

func reviewInspectCandidateDependencies() reviewInspectCandidateDeps {
	return reviewInspectCandidateDeps{
		timeout:          reviewInspectCandidateTimeout,
		operationContext: context.WithTimeout,
		resolve:          resolveOpaqueReviewRepositoryRoot,
		resolveCorrected: reviewtransaction.ResolveCorrectedCandidateInspectionBinding,
		discover:         discoverCompactFacadeReview,
		inspect:          reviewtransaction.SnapshotBuilder.InspectCandidate,
	}
}

// reviewInspectCandidateAuthorityError reports that the compact authority
// named by a provider-issued context could not be read.
type reviewInspectCandidateAuthorityError struct {
	cause error
}

func (err *reviewInspectCandidateAuthorityError) Error() string {
	return "repository_context_authority_unavailable: provider-issued review repository context operation failed; refresh the exact native next_transition before retrying `lsh review inspect-candidate`"
}

func (err *reviewInspectCandidateAuthorityError) Unwrap() error { return err.cause }

// RunReviewInspectCandidate prints the bytes of one frozen candidate read.
func RunReviewInspectCandidate(args []string, stdout io.Writer) error {
	payload, err := runReviewInspectCandidate(args, stdout, reviewInspectCandidateDependencies())
	if err != nil || payload == nil {
		return err
	}
	_, err = stdout.Write(payload)
	return err
}

type r8InspectRequest struct {
	cwd, repositoryContext, revision, lineage, target string
	purpose, requestHash, lens, operation, side       string
	order, pathIndex                                  int
	positional                                        bool
}

func runReviewInspectCandidate(args []string, help io.Writer, deps reviewInspectCandidateDeps) ([]byte, error) {
	ctx, cancel := deps.operationContext(context.Background(), deps.timeout)
	defer cancel()

	flags := newReviewFlagSet("review inspect-candidate", help, r8ReviewInspectCandidateDetails)
	var request r8InspectRequest
	flags.StringVar(&request.cwd, "cwd", ".", "repository path the provider-issued context is verified against")
	flags.StringVar(&request.repositoryContext, "repository-context", "", "opaque provider-issued repository context")
	flags.StringVar(&request.revision, "expected-revision", "", "exact reviewing authority revision")
	flags.StringVar(&request.lineage, "lineage", "", "exact review lineage identifier")
	flags.StringVar(&request.target, "target", "", "exact frozen target identity")
	flags.StringVar(&request.purpose, "purpose", r8InspectReviewingLensPurpose, "reviewing-lens or targeted-validation")
	flags.StringVar(&request.requestHash, "request-hash", "", "exact targeted-validation request hash")
	flags.StringVar(&request.lens, "lens", "", "exact selected lens")
	flags.IntVar(&request.order, "order", -1, "zero-based selected lens order")
	flags.StringVar(&request.operation, "operation", "", "name-status, numstat, stat, patch, or object")
	flags.IntVar(&request.pathIndex, "path-index", -1, "zero-based canonical changed-path manifest index")
	flags.StringVar(&request.side, "side", "", "object side: base or candidate")
	if err := parseReviewFlags(flags, args); err != nil {
		return nil, err
	}
	if reviewHelpRequested(args) {
		return nil, nil
	}
	request.positional = flags.NArg() > 0

	targeted := request.purpose == reviewTargetedValidationPurpose
	if !targeted {
		if err := r8CheckReviewingLensRequest(flags, request); err != nil {
			return nil, err
		}
	}
	if err := r8CheckInspectOperation(flags, request); err != nil {
		return nil, err
	}

	var builder reviewtransaction.SnapshotBuilder
	var snapshot reviewtransaction.Snapshot
	var err error
	if targeted {
		builder, snapshot, err = r8ResolveTargetedInspection(ctx, flags, request, deps)
	} else {
		builder, snapshot, err = r8ResolveReviewingLensInspection(ctx, request, deps)
	}
	if err != nil {
		return nil, err
	}
	payload, err := deps.inspect(builder, ctx, snapshot, request.operation, request.pathIndex, request.side)
	if err != nil {
		return nil, reviewInspectCandidateError(reviewPreflightError(fmt.Errorf("inspect frozen candidate: %w", err)))
	}
	if err := ctx.Err(); err != nil {
		return nil, reviewInspectCandidateError(err)
	}
	return payload, nil
}

// r8CheckReviewingLensRequest validates the purpose and the reviewing-lens
// binding inputs.
func r8CheckReviewingLensRequest(flags *flag.FlagSet, request r8InspectRequest) error {
	if request.purpose != r8InspectReviewingLensPurpose {
		// refusal:by-design operator-knowledge: the purpose is chosen by the provider-issued transition, which this refusal cannot name
		return reviewPreflightError(errors.New("review inspect-candidate purpose must be reviewing-lens or targeted-validation"))
	}
	if reviewFlagWasProvided(flags, "request-hash") {
		// refusal:by-design operator-knowledge: a request hash belongs only to the targeted-validation transition the provider issued
		return reviewPreflightError(errors.New("review inspect-candidate request hash is valid only for targeted validation"))
	}
	if request.positional || r8AnyBlank(request.repositoryContext, request.revision, request.lineage, request.target, request.lens) || request.order < 0 {
		return reviewPreflightError(errors.New("review inspect-candidate requires the exact provider-issued repository context, revision, lineage, target, lens, and order" + r8InspectForms))
	}
	return nil
}

// r8CheckInspectOperation validates the closed operation forms.
func r8CheckInspectOperation(flags *flag.FlagSet, request r8InspectRequest) error {
	pathIndexGiven := reviewFlagWasProvided(flags, "path-index")
	sideGiven := reviewFlagWasProvided(flags, "side")
	switch request.operation {
	case "name-status", "numstat":
		if pathIndexGiven || sideGiven {
			return reviewPreflightError(errors.New("global candidate inspection does not accept a path index or side" + r8InspectForms))
		}
	case "stat", "patch":
		if !pathIndexGiven || request.pathIndex < 0 || sideGiven {
			return reviewPreflightError(errors.New("path candidate inspection requires only a non-negative --path-index" + r8InspectForms))
		}
	case "object":
		if !pathIndexGiven || request.pathIndex < 0 || !sideGiven || (request.side != "base" && request.side != "candidate") {
			return reviewPreflightError(errors.New("object candidate inspection requires --path-index and --side base|candidate" + r8InspectForms))
		}
	default:
		return reviewPreflightError(fmt.Errorf("unknown candidate inspection operation %q"+r8InspectForms, request.operation))
	}
	return nil
}

// r8ResolveTargetedInspection binds a targeted-validation read to the
// corrected candidate the provider issued.
func r8ResolveTargetedInspection(ctx context.Context, flags *flag.FlagSet, request r8InspectRequest, deps reviewInspectCandidateDeps) (reviewtransaction.SnapshotBuilder, reviewtransaction.Snapshot, error) {
	if request.positional || r8AnyBlank(request.repositoryContext, request.revision, request.lineage, request.target, request.requestHash) {
		return reviewtransaction.SnapshotBuilder{}, reviewtransaction.Snapshot{}, reviewPreflightError(errors.New("review inspect-candidate targeted validation requires the exact provider-issued repository context, revision, lineage, target, and request hash" + r8InspectForms))
	}
	if reviewFlagWasProvided(flags, "lens") || reviewFlagWasProvided(flags, "order") {
		// refusal:by-design operator-knowledge: a targeted validation reads the corrected candidate, which has no lens slot to name
		return reviewtransaction.SnapshotBuilder{}, reviewtransaction.Snapshot{}, reviewPreflightError(errors.New("review inspect-candidate targeted validation does not accept --lens or --order"))
	}
	binding := reviewtransaction.ReviewRepositoryContextBinding{LineageID: request.lineage, TargetIdentity: request.target, Revision: request.revision}
	builder, snapshot, err := deps.resolveCorrected(ctx, request.cwd, request.repositoryContext, binding, request.requestHash)
	if err != nil {
		var contextErr *reviewtransaction.CorrectedCandidateInspectionRepositoryContextError
		if errors.As(err, &contextErr) {
			err = reviewRepositoryContextResolutionFailure(err)
		}
		return reviewtransaction.SnapshotBuilder{}, reviewtransaction.Snapshot{}, reviewInspectCandidateError(err)
	}
	return builder, snapshot, nil
}

// r8ResolveReviewingLensInspection binds a lens read to the current
// reviewing authority's frozen initial snapshot.
func r8ResolveReviewingLensInspection(ctx context.Context, request r8InspectRequest, deps reviewInspectCandidateDeps) (reviewtransaction.SnapshotBuilder, reviewtransaction.Snapshot, error) {
	binding := reviewtransaction.ReviewRepositoryContextBinding{LineageID: request.lineage, TargetIdentity: request.target, Revision: request.revision}
	root, err := deps.resolve(ctx, request.cwd, request.repositoryContext, binding)
	if err != nil {
		return reviewtransaction.SnapshotBuilder{}, reviewtransaction.Snapshot{}, reviewInspectCandidateError(err)
	}
	_, record, err := deps.discover(ctx, root, request.lineage, false)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return reviewtransaction.SnapshotBuilder{}, reviewtransaction.Snapshot{}, reviewInspectCandidateError(err)
		}
		return reviewtransaction.SnapshotBuilder{}, reviewtransaction.Snapshot{}, reviewPreflightError(&reviewInspectCandidateAuthorityError{cause: err})
	}
	state := record.State
	if state.State != reviewtransaction.StateReviewing || state.InitialSnapshot.Identity != request.target ||
		state.CapturePhaseRevision != request.revision || request.order >= len(state.SelectedLenses) ||
		state.SelectedLenses[request.order] != request.lens {
		return reviewtransaction.SnapshotBuilder{}, reviewtransaction.Snapshot{}, reviewPreflightError(errors.New("candidate inspection binding does not match the current reviewing authority; refresh the exact native next_transition before retrying `lsh review inspect-candidate`"))
	}
	return reviewtransaction.SnapshotBuilder{Repo: root}, state.InitialSnapshot, nil
}

// reviewInspectCandidateError maps an expired or canceled operation context
// to its typed refusal and returns every other error unchanged.
func reviewInspectCandidateError(err error) error {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return reviewPreflightError(fmt.Errorf("review inspect-candidate operation deadline exceeded: %w", context.DeadlineExceeded))
	case errors.Is(err, context.Canceled):
		return reviewPreflightError(fmt.Errorf("review inspect-candidate operation canceled: %w", context.Canceled))
	default:
		return err
	}
}

func r8AnyBlank(values ...string) bool {
	for _, value := range values {
		if strings.TrimSpace(value) == "" {
			return true
		}
	}
	return false
}
