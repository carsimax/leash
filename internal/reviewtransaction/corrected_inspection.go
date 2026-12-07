package reviewtransaction

import (
	"context"
	"errors"
	"reflect"
	"strings"
)

// CorrectedCandidateInspectionRepositoryContextError reports that the
// repository-context handle of a corrected candidate inspection could not be
// resolved. Callers recognize it with errors.As.
type CorrectedCandidateInspectionRepositoryContextError struct{ cause error }

func (err *CorrectedCandidateInspectionRepositoryContextError) Error() string {
	return err.cause.Error()
}

func (err *CorrectedCandidateInspectionRepositoryContextError) Unwrap() error { return err.cause }

// ResolveCorrectedCandidateInspection resolves the immutable corrected
// candidate a targeted validation request names, from current compact
// authority and without reading the worktree.
func ResolveCorrectedCandidateInspection(ctx context.Context, repo string, repositoryContextHandle string, request TargetedValidationRequest) (Snapshot, error) {
	if err := ValidateTargetedValidationRequest(request); err != nil {
		return Snapshot{}, errors.New("corrected candidate inspection request is invalid") // refusal:by-design operator-knowledge: only the operator knows where the malformed validator request came from
	}
	requested := ReviewRepositoryContextBinding{LineageID: request.LineageID, TargetIdentity: request.CorrectionTargetIdentity, Revision: request.ExpectedRevision}
	root, binding, err := tvResolveInspectionContext(ctx, repo, repositoryContextHandle, requested)
	if err != nil {
		return Snapshot{}, err
	}
	if binding != requested {
		return Snapshot{}, errors.New("corrected candidate inspection context does not match request") // refusal:by-design operator-knowledge: only the operator knows which repository context belongs to this request
	}
	state, err := tvLoadCorrectionAuthority(ctx, root, request.LineageID, request.ExpectedRevision)
	if err != nil {
		return Snapshot{}, err
	}
	builder := SnapshotBuilder{Repo: root}
	correction, err := tvCorrectionSnapshot(ctx, builder, state, request.CorrectionCandidateTree, request.CorrectionPaths, request.CorrectionPathsDigest)
	if err != nil {
		return Snapshot{}, err
	}
	correction.GeneratedPathInterpretation = state.CurrentSnapshot.GeneratedPathInterpretation
	if builder.ValidateEvidence(ctx, correction) != nil || correction.Identity != request.CorrectionTargetIdentity {
		return Snapshot{}, errors.New("corrected candidate inspection tree evidence does not match request") // refusal:by-design world-action: the request names candidate evidence the repository does not hold; no review command can produce it
	}
	derived, err := targetedValidationRequestForCorrection(state, state.CapturePhaseRevision, correction)
	if err != nil || !reflect.DeepEqual(derived, request) {
		return Snapshot{}, errors.New("corrected candidate inspection request does not match authority") // refusal:by-design operator-knowledge: only the operator knows where a request that authority does not derive came from
	}
	return correction, nil
}

// ResolveCorrectedCandidateInspectionBinding resolves the corrected candidate
// frozen in a repository context for binding, after re-deriving its validator
// request from current authority and checking it against requestHash.
func ResolveCorrectedCandidateInspectionBinding(ctx context.Context, repo string, repositoryContextHandle string, binding ReviewRepositoryContextBinding, requestHash string) (SnapshotBuilder, Snapshot, error) {
	root, contextBinding, frozen, err := resolveTargetedValidationReviewRepositoryContext(ctx, repo, repositoryContextHandle, binding)
	if err != nil {
		return SnapshotBuilder{}, Snapshot{}, &CorrectedCandidateInspectionRepositoryContextError{cause: err}
	}
	if contextBinding != binding {
		return SnapshotBuilder{}, Snapshot{}, errors.New("corrected candidate inspection context does not match binding") // refusal:by-design operator-knowledge: only the operator knows which repository context belongs to this binding
	}
	if frozen.RequestHash != requestHash {
		return SnapshotBuilder{}, Snapshot{}, errors.New("corrected candidate inspection request hash does not match authority") // refusal:by-design operator-knowledge: only the operator knows where a request hash that authority did not freeze came from
	}
	state, err := tvLoadCorrectionAuthority(ctx, root, binding.LineageID, binding.Revision)
	if err != nil {
		return SnapshotBuilder{}, Snapshot{}, err
	}
	request, err := frozenCorrectedCandidateInspectionRequest(ctx, SnapshotBuilder{Repo: root}, state, frozen.CorrectionCandidateTree)
	if err != nil || request.CorrectionTargetIdentity != binding.TargetIdentity || request.RequestHash != requestHash {
		return SnapshotBuilder{}, Snapshot{}, errors.New("corrected candidate inspection request hash does not match authority") // refusal:by-design operator-knowledge: only the operator knows where a request hash that authority does not derive came from
	}
	correction, err := ResolveCorrectedCandidateInspection(ctx, repo, repositoryContextHandle, request)
	if err != nil {
		return SnapshotBuilder{}, Snapshot{}, err
	}
	return SnapshotBuilder{Repo: root}, correction, nil
}

// frozenCorrectedCandidateInspectionRequest re-derives the validator request
// for a frozen corrected candidate tree from current authority.
func frozenCorrectedCandidateInspectionRequest(ctx context.Context, builder SnapshotBuilder, state CompactState, candidateTree string) (TargetedValidationRequest, error) {
	paths, err := builder.changedPaths(ctx, state.CurrentSnapshot.CandidateTree, candidateTree)
	if err != nil {
		return TargetedValidationRequest{}, err
	}
	correction, err := tvCorrectionSnapshot(ctx, builder, state, candidateTree, paths, digestPaths(paths))
	if err != nil {
		return TargetedValidationRequest{}, err
	}
	if err := builder.ValidateEvidence(ctx, correction); err != nil {
		return TargetedValidationRequest{}, err
	}
	return targetedValidationRequestForCorrection(state, state.CapturePhaseRevision, correction)
}

// tvResolveInspectionContext resolves a repository-context handle to the
// repository and binding it names.
func tvResolveInspectionContext(ctx context.Context, repo, handle string, requested ReviewRepositoryContextBinding) (string, ReviewRepositoryContextBinding, error) {
	var (
		root    string
		binding ReviewRepositoryContextBinding
		err     error
	)
	// guard:population corrected-inspection-handle-format too-tight: legitimate handles are either v2 tokens with the rctx2_ prefix or opaque v1 handles
	switch {
	case strings.HasPrefix(handle, reviewRepositoryContextV2HandlePrefix):
		root, binding, err = resolveReviewRepositoryContextV2TokenForCorrectedInspection(ctx, repo, handle, requested)
	default:
		root, binding, err = resolveOpaqueReviewRepositoryContext(ctx, handle)
	}
	if err != nil {
		return "", ReviewRepositoryContextBinding{}, &CorrectedCandidateInspectionRepositoryContextError{cause: err}
	}
	return root, binding, nil
}

// tvLoadCorrectionAuthority loads the authoritative state of lineageID and
// requires it to be the unconsumed correction phase at revision.
func tvLoadCorrectionAuthority(ctx context.Context, root, lineageID, revision string) (CompactState, error) {
	store, err := CompactAuthoritativeStore(ctx, root, lineageID)
	if err != nil {
		return CompactState{}, err
	}
	record, err := store.Load()
	if err != nil {
		return CompactState{}, err
	}
	state := record.State
	if state.CapturePhaseRevision != revision || state.LineageID != lineageID || state.State != StateCorrectionRequired ||
		state.ProposedCorrectionLines == nil || state.CorrectionAttemptConsumed() {
		return CompactState{}, errors.New("corrected candidate inspection requires current unconsumed correction authority") // refusal:by-design operator-knowledge: only the operator knows whether a newer correction phase superseded this request
	}
	return state, nil
}

// tvCorrectionSnapshot rebuilds the fix-diff snapshot of a corrected candidate
// tree from authority, without reading the worktree. The generated-path
// interpretation is left empty.
func tvCorrectionSnapshot(ctx context.Context, builder SnapshotBuilder, state CompactState, candidateTree string, paths []string, pathsDigest string) (Snapshot, error) {
	projection, err := canonicalProjection(state.InitialSnapshot.Projection)
	if err != nil {
		return Snapshot{}, err
	}
	intended := state.InitialSnapshot.IntendedUntracked
	proof, err := builder.untrackedProof(ctx, candidateTree, intended)
	if err != nil {
		return Snapshot{}, err
	}
	correction := Snapshot{
		Kind: TargetFixDiff, Projection: projection, UnbornHead: state.CurrentSnapshot.UnbornHead,
		BaseTree: state.CurrentSnapshot.CandidateTree, CandidateTree: candidateTree,
		PathsDigest: pathsDigest, Paths: paths,
		IntendedUntracked: intended, IntendedUntrackedProof: proof,
		LedgerIDs: state.FixFindingIDs,
	}
	correction.Identity = snapshotIdentityForProjection(correction.Kind, correction.Projection, correction.BaseTree, correction.CandidateTree, correction.PathsDigest, correction.IntendedUntrackedProof, correction.IntendedUntracked, correction.LedgerIDs)
	return correction, nil
}
