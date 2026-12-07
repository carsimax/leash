package cli

import (
	"context"
	"fmt"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// prepareReviewFacadeCompactAtomicStartFor freezes one atomic START request:
// the fresh compact state and the immutable binding that names it.
func prepareReviewFacadeCompactAtomicStartFor(
	ctx context.Context, root, explicitLineage, policySource string,
	target reviewtransaction.Target, snapshot reviewtransaction.Snapshot,
	assessment reviewtransaction.RiskAssessment, changedLines int, lenses []string, lensSelectionReason string, runtimeAgent model.AgentID,
) (reviewtransaction.CompactAtomicStartRequest, error) {
	lineage := explicitLineage
	if lineage == "" {
		derived, err := reviewAtomicStartLineage(ctx, root, snapshot.Identity)
		if err != nil {
			return reviewtransaction.CompactAtomicStartRequest{}, fmt.Errorf("derive compact atomic START lineage: %w", err)
		}
		lineage = derived
	}
	policy, err := facadePolicyBytes(policySource)
	if err != nil {
		return reviewtransaction.CompactAtomicStartRequest{}, err
	}
	policyContent, policyHash := string(policy), facadePayloadHash(policy)
	originalChangedLines := changedLines
	state, err := reviewtransaction.NewCompactState(reviewtransaction.Start{
		LineageID: lineage, Mode: reviewtransaction.ModeOrdinaryBounded, Generation: 1, Snapshot: snapshot,
		PolicyHash: policyHash, PolicyContent: &policyContent, RiskLevel: assessment.Level, SelectedLenses: lenses,
		LensSelectionReason: lensSelectionReason, OriginalChangedLines: &originalChangedLines, RuntimeAgent: string(runtimeAgent),
	})
	if err != nil {
		return reviewtransaction.CompactAtomicStartRequest{}, fmt.Errorf("build compact atomic START state: %w", err)
	}
	lease, err := reviewtransaction.OpenRepositoryIdentityLease(ctx, root)
	if err != nil {
		return reviewtransaction.CompactAtomicStartRequest{}, fmt.Errorf("resolve compact atomic START worktree: %w", err)
	}
	binding := reviewtransaction.CompactAtomicStartBinding{
		LineageID: lineage, WorktreeIdentity: lease.Identity().RepositoryRef, TargetIdentity: snapshot.Identity,
		Selector: r2AtomicStartSelector(target, snapshot), PolicyHash: policyHash, Tier: state.RiskLevel,
		SelectedLenses: append([]string{}, state.SelectedLenses...), OriginalChangedLines: state.OriginalChangedLines,
		CorrectionBudget: state.CorrectionBudget, CorrectionBudgetPolicy: state.CorrectionBudgetPolicy,
		LensSelectionReason: state.LensSelectionReason,
	}
	if err := binding.Validate(); err != nil {
		return reviewtransaction.CompactAtomicStartRequest{}, fmt.Errorf("validate compact atomic START binding: %w", err)
	}
	return reviewtransaction.CompactAtomicStartRequest{State: state, Binding: binding}, nil
}

// r2AtomicStartSelector normalizes the requested selector to the frozen
// snapshot: a base ref becomes the frozen base tree and the workspace
// projection is spelled empty.
func r2AtomicStartSelector(target reviewtransaction.Target, snapshot reviewtransaction.Snapshot) reviewtransaction.Target {
	selector := reviewtransaction.CanonicalTarget(target)
	if selector.Projection == reviewtransaction.ProjectionWorkspace {
		selector.Projection = ""
	}
	if selector.Kind == reviewtransaction.TargetBaseDiff || selector.Kind == reviewtransaction.TargetBaseWorkspaceOverlay {
		selector.BaseRef = snapshot.BaseTree
	}
	selector.IntendedUntracked = append([]string{}, snapshot.IntendedUntracked...)
	selector.LedgerIDs = append([]string(nil), snapshot.LedgerIDs...)
	return selector
}

// runReviewFacadeCompactAtomicStart is the only shipped START write: it
// creates or replays the exact lineage through the compact store.
func runReviewFacadeCompactAtomicStart(ctx context.Context, root string, request reviewtransaction.CompactAtomicStartRequest) (reviewtransaction.CompactAtomicStartResult, error) {
	store, err := reviewtransaction.CompactAuthoritativeStore(ctx, root, request.Binding.LineageID)
	if err != nil {
		return reviewtransaction.CompactAtomicStartResult{}, err
	}
	return store.CreateOrReplayAtomicStart(ctx, request)
}
