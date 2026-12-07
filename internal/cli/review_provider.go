package cli

import (
	"bytes"
	"context"
	"errors"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewerprovider"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// reviewProviderEvidence is one changed path of a role request: its complete
// patch, or a metadata summary for generated content.
type reviewProviderEvidence struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

// reviewProviderRequest is one materialized lens invocation bound to its
// compact authority slot.
type reviewProviderRequest struct {
	Store      reviewtransaction.CompactStore
	Binding    reviewLensContextBinding
	Subject    reviewtransaction.ArtifactSubject
	Invocation reviewerprovider.Invocation
}

// reviewProviderMaterialize resolves the lens slot named by the repository
// context and renders its lens context block as the provider invocation.
func reviewProviderMaterialize(
	ctx context.Context, deps reviewLensContextDeps, repo, handle, lens string, binding reviewtransaction.ReviewRepositoryContextBinding,
) (reviewProviderRequest, error) {
	if deps.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, deps.timeout)
		defer cancel()
	}
	authority, err := resolveReviewLensAuthority(ctx, deps, repo, handle, lens, binding)
	if err != nil {
		return reviewProviderRequest{}, err
	}
	block, err := reviewLensContextBlock(ctx, deps, authority.Inspector, authority.Binding, authority.Subject, authority.Frozen, authority.RuntimeAgent)
	var request reviewProviderRequest
	if err == nil {
		request = reviewProviderRequest{
			Store: authority.Store, Binding: authority.Binding, Subject: authority.Subject,
			Invocation: reviewerprovider.NewInvocation(block),
		}
	}
	return reviewLensContextCleanup(ctx, request, err, func() error { return deps.close(authority.Inspector) })
}

// reviewProviderMaterializeEvidence renders the evidence of every changed path
// of snapshot with the lens evidence policy.
func reviewProviderMaterializeEvidence(ctx context.Context, repo, runtime string, snapshot reviewtransaction.Snapshot) ([]reviewProviderEvidence, error) {
	inspector, err := (reviewtransaction.SnapshotBuilder{Repo: repo}).PrepareCandidateInspector(ctx, snapshot)
	if err != nil {
		return nil, reviewLensContextInspectionFailure(ctx, err)
	}
	evidence, err := r6InspectEvidence(ctx, inspector)
	return reviewLensContextCleanup(ctx, evidence, err, inspector.Close)
}

func r6InspectEvidence(ctx context.Context, inspector *reviewtransaction.PreparedCandidateInspector) ([]reviewProviderEvidence, error) {
	frozen := inspector.FrozenCandidateContext()
	var stats map[string]reviewLensContextNumstatEntry
	for _, entry := range frozen.ChangedPathManifest {
		if !reviewLensContextOmitsContent(entry) {
			continue
		}
		payload, err := inspector.Inspect(ctx, "numstat", -1, "")
		if err != nil {
			return nil, reviewLensContextInspectionFailure(ctx, err)
		}
		if stats, err = reviewLensContextParseNumstat(payload, frozen.ChangedPathManifest); err != nil {
			return nil, reviewLensContextInspectionFailure(ctx, err)
		}
		break
	}
	evidence := make([]reviewProviderEvidence, 0, len(frozen.ChangedPathManifest))
	for index, entry := range frozen.ChangedPathManifest {
		content, err := r6PathEvidence(ctx, inspector, index, entry, frozen, stats)
		if err != nil {
			return nil, err
		}
		evidence = append(evidence, reviewProviderEvidence{Path: entry.Path, Content: string(content)})
	}
	return evidence, nil
}

func r6PathEvidence(
	ctx context.Context, inspector *reviewtransaction.PreparedCandidateInspector, index int, entry reviewtransaction.ChangedPathManifestEntry,
	frozen reviewtransaction.FrozenCandidateContext, stats map[string]reviewLensContextNumstatEntry,
) ([]byte, error) {
	if reviewLensContextOmitsContent(entry) {
		summary, err := reviewLensContextGeneratedSummaryFor(index, entry, frozen, stats)
		if err != nil {
			return nil, reviewLensContextInspectionFailure(ctx, err)
		}
		return summary, nil
	}
	patch, err := inspector.Inspect(ctx, "patch", index, "")
	if err != nil {
		return nil, reviewLensContextInspectionFailure(ctx, err)
	}
	if len(bytes.TrimSpace(patch)) == 0 && !entry.ModeOnly && !entry.Deleted {
		return nil, reviewLensContextRefusal("lens_context_empty_patch", reviewLensContextEmptyPatchAction)
	}
	return patch, nil
}

// reviewProviderNewRefuterRequest builds the refuter request of the current
// capture phase, its evidence, and proves its complete prompt fits.
func reviewProviderNewRefuterRequest(ctx context.Context, repo, storeDir string, state reviewtransaction.CompactState, revision string) (reviewProviderRefuterRequest, error) {
	if revision != state.CapturePhaseRevision {
		// refusal:by-design world-action: the refuter batch binds only the current capture phase; STATUS reissues it
		return reviewProviderRefuterRequest{}, errors.New("provider refuter request requires the current compact capture phase")
	}
	view, _, err := capturedCompactReviewView(ctx, repo, storeDir, state, revision)
	if err != nil {
		return reviewProviderRefuterRequest{}, err
	}
	claims, err := reviewProviderRefuterClaims(state.InitialSnapshot.Identity, compactReviewInputFromView(view), state.RuntimeAgent)
	if err != nil {
		return reviewProviderRefuterRequest{}, err
	}
	evidence, err := reviewProviderMaterializeEvidence(ctx, repo, state.RuntimeAgent, state.InitialSnapshot)
	if err != nil {
		return reviewProviderRefuterRequest{}, err
	}
	contract, err := reviewProviderRoleContractFor(reviewProviderRoleRefuter)
	if err != nil {
		return reviewProviderRefuterRequest{}, err
	}
	request := reviewProviderRefuterRequest{
		Schema: contract.RequestSchemaID, LineageID: state.LineageID, AuthorityVersion: revision,
		TargetIdentity: state.InitialSnapshot.Identity, SnapshotIdentity: state.InitialSnapshot.Identity,
		Claims: claims, Evidence: evidence, Runtime: state.RuntimeAgent, RequestContext: reviewFrozenRequestContext(state),
	}
	request.RequestHash = r6RefuterRequestHash(request)
	if _, err := reviewProviderRolePrompt(contract, request, state.RuntimeAgent); err != nil {
		return reviewProviderRefuterRequest{}, err
	}
	return request, nil
}

// reviewProviderRoleEnvelopeFloor proves that the evidence of snapshot fits a
// refuter and a targeted validator prompt for runtime once serialized.
func reviewProviderRoleEnvelopeFloor(ctx context.Context, repo, runtime, frozenPolicy, requestContext string, snapshot reviewtransaction.Snapshot) error {
	evidence, err := reviewProviderMaterializeEvidence(ctx, repo, runtime, snapshot)
	if err != nil {
		return err
	}
	refuter, err := reviewProviderRoleContractFor(reviewProviderRoleRefuter)
	if err != nil {
		return err
	}
	if _, err := reviewProviderRolePrompt(refuter, reviewProviderRefuterRequest{
		Claims: []reviewtransaction.RefuterClaim{}, Evidence: evidence, RequestContext: requestContext,
	}, runtime); err != nil {
		return err
	}
	validator, err := reviewProviderRoleContractFor(reviewProviderRoleTargetedValidator)
	if err != nil {
		return err
	}
	_, err = reviewProviderRolePrompt(validator, reviewProviderTargetedValidatorRequest{
		ValidationRequest: reviewtransaction.TargetedValidationRequest{PolicyContent: frozenPolicy}, Evidence: evidence,
	}, runtime)
	return err
}
