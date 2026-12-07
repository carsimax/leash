package reviewtransaction

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// targetStatusCompactAuthorityReadHook lets tests interleave writes between
// the bounded authority reads of one status assessment.
var targetStatusCompactAuthorityReadHook = func(lineage string, point string, attempt int) {}

const targetStatusCompactAuthorityReadAttempts = 3

// targetStatusAuthorityView maps each selected lineage to its stable candidate.
type targetStatusAuthorityView struct {
	candidates map[string]targetStatusCandidate
}

// loadTargetStatusAuthorityView loads the compact authority candidates status
// may classify, optionally scoped to one requested lineage.
func loadTargetStatusAuthorityView(ctx context.Context, repo, lineage string) (targetStatusAuthorityView, error) {
	candidates, err := loadCompactTargetStatusCandidates(ctx, repo, lineage)
	if err != nil {
		return targetStatusAuthorityView{}, fmt.Errorf("load compact target status authority: %w", err)
	}
	return targetStatusAuthorityView{candidates: candidates}, nil
}

func loadCompactTargetStatusCandidates(ctx context.Context, repo, lineage string) (map[string]targetStatusCandidate, error) {
	stores, err := DiscoverCompactStores(ctx, repo)
	if err != nil {
		return nil, err
	}
	storeByLineage := make(map[string]CompactStore, len(stores))
	for _, store := range stores {
		if _, duplicate := storeByLineage[store.lineageID]; duplicate {
			return nil, fmt.Errorf("multiple compact authority locations for lineage %q", store.lineageID) // refusal:by-design world-action: two authority directories claim one lineage; the exit is removing the stray copy, not a command
		}
		storeByLineage[store.lineageID] = store
	}

	var selected []CompactStore
	var records map[string]CompactRecord
	switch _, present := storeByLineage[lineage]; {
	case lineage == "":
		selected, records, err = tsSelectAllCompactStores(ctx, stores)
	case present:
		selected, records, err = tsSelectRequestedCompactStore(ctx, storeByLineage, lineage)
	}
	if err != nil {
		return nil, err
	}

	candidates := make(map[string]targetStatusCandidate, len(selected))
	for _, store := range selected {
		candidate, err := loadStableCompactTargetStatusCandidate(ctx, store, records[store.lineageID])
		if err != nil {
			return nil, err
		}
		candidates[store.lineageID] = candidate
	}
	return candidates, nil
}

// tsSelectAllCompactStores loads every store, quarantines unreadable ones
// silently, and selects the leaves of the healthy authority graph.
func tsSelectAllCompactStores(ctx context.Context, stores []CompactStore) ([]CompactStore, map[string]CompactRecord, error) {
	records := make(map[string]CompactRecord, len(stores))
	healthy := make(map[string]CompactStore, len(stores))
	for _, store := range stores {
		record, err := store.LoadContext(ctx)
		if err != nil {
			if IsCompactAuthorityOperationalFailure(err) {
				return nil, nil, err
			}
			continue
		}
		records[store.lineageID] = record
		healthy[store.lineageID] = store
	}
	return compactAuthorityLeaves(records, healthy), records, nil
}

// tsSelectRequestedCompactStore walks the requested lineage's recovery
// ancestry and refuses it when the lineage or an ancestor cannot govern.
func tsSelectRequestedCompactStore(ctx context.Context, storeByLineage map[string]CompactStore, lineage string) ([]CompactStore, map[string]CompactRecord, error) {
	records := make(map[string]CompactRecord)
	priorSchema := make(map[string]bool)
	visited := make(map[string]bool)
	for cursor := lineage; ; {
		if visited[cursor] {
			return nil, nil, errors.New("invalid compact authority graph: recovery cycle")
		}
		visited[cursor] = true
		var predecessor string
		record, err := storeByLineage[cursor].LoadContext(ctx)
		if err != nil {
			prior, tolerated := compactPriorSchemaLoadFailure(err)
			if !tolerated {
				return nil, nil, err
			}
			priorSchema[cursor] = true
			predecessor = prior.PriorSchemaPredecessorLineageID
			if predecessor == "" {
				break
			}
		} else {
			records[cursor] = record
			if record.State.Recovery == nil {
				break
			}
			predecessor = record.State.Recovery.PredecessorLineageID
		}
		if _, known := storeByLineage[predecessor]; !known {
			return nil, nil, fmt.Errorf("invalid compact authority graph: dangling predecessor for %q", cursor)
		}
		cursor = predecessor
	}

	violations, _ := compactAuthorityGraphViolations(records)
	for violating, violation := range violations {
		if compactPriorSchemaToleratedViolation(records, priorSchema, violating, violation) {
			delete(violations, violating)
		}
	}
	if carrier, cause := compactAuthorityBlockingCause(records, violations, lineage); cause != nil {
		if carrier == lineage {
			return nil, nil, fmt.Errorf("compact authority lineage %q cannot govern: %w. Every other lineage is unaffected; see this entry's own diagnosis and sanctioned exits with `lsh review inspect-authority`", lineage, cause)
		}
		return nil, nil, fmt.Errorf("compact authority lineage %q cannot govern because the entry %q it recovers from carries: %w. Every lineage that does not recover through %q is unaffected; see that entry's own diagnosis and sanctioned exits with `lsh review inspect-authority`", lineage, carrier, cause, carrier)
	}
	if priorSchema[lineage] {
		return nil, records, nil
	}
	return []CompactStore{storeByLineage[lineage]}, records, nil
}

// compactPriorSchemaLoadFailure recognizes a record frozen under a retired
// snapshot-identity formula: inert history, not damage.
func compactPriorSchemaLoadFailure(err error) (*CompactSemanticStateError, bool) {
	var semantic *CompactSemanticStateError
	if errors.As(err, &semantic) && semantic.OutdatedIdentity {
		return semantic, true
	}
	return nil, false
}

// compactPriorSchemaToleratedViolation drops the dangling-predecessor
// violation of a lineage whose predecessor is prior-schema history.
func compactPriorSchemaToleratedViolation(records map[string]CompactRecord, priorSchema map[string]bool, lineage string, violation error) bool {
	record, known := records[lineage]
	if !known || record.State.Recovery == nil || !priorSchema[record.State.Recovery.PredecessorLineageID] {
		return false
	}
	return violation.Error() == fmt.Sprintf("dangling predecessor for %q", lineage)
}

// loadStableCompactTargetStatusCandidate re-reads one store until two
// consecutive reads agree, so status never classifies a torn observation.
func loadStableCompactTargetStatusCandidate(ctx context.Context, store CompactStore, previous CompactRecord) (targetStatusCandidate, error) {
	for attempt := 0; attempt < targetStatusCompactAuthorityReadAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return targetStatusCandidate{}, err
		}
		targetStatusCompactAuthorityReadHook(store.lineageID, "after-state", attempt)
		record, err := store.LoadContext(ctx)
		if err != nil {
			return targetStatusCandidate{}, err
		}
		if record.Revision == previous.Revision && compactStateEqual(record.State, previous.State) {
			copied := record
			return targetStatusCandidate{version: AuthorityVersionCompact, lineage: store.lineageID, compact: &copied}, nil
		}
		previous = record
	}
	return targetStatusCandidate{}, fmt.Errorf("%w: compact target status authority %q did not stabilize after %d reads", ErrConcurrentUpdate, store.lineageID, targetStatusCompactAuthorityReadAttempts)
}

// targetStatusForCandidate turns the single governing candidate into a result.
func targetStatusForCandidate(result TargetStatusResult, candidate targetStatusCandidate) TargetStatusResult {
	state := candidate.compact.State
	result.Applicability = TargetApplicabilityCurrent
	result.AuthorityVersion = candidate.version
	result.LineageID = candidate.lineage
	result.State = state.State
	result.Generation = state.Generation
	result.Revision = candidate.compact.Revision
	result.AuthorityTargetIdentity = state.CurrentSnapshot.Identity
	result.authorityTargetKind = state.InitialSnapshot.Kind
	result.authorityProjection = state.InitialSnapshot.Projection
	result.OriginalChangedLines = state.OriginalChangedLines
	result.Tier = state.RiskLevel
	result.CorrectionBudget = state.CorrectionBudget
	result.CorrectionBudgetPolicy = state.CorrectionBudgetPolicy
	result.SelectedLenses = append([]string{}, state.SelectedLenses...)
	if candidate.frozenReviewing {
		result.TargetIdentity = state.InitialSnapshot.Identity
		result.Projection = targetProjectionFromSnapshot(state.InitialSnapshot)
		result.frozenReviewing = true
	}
	result.Projection = targetProjectionFromCompact(state, result.Projection)
	if state.State == StateEscalated {
		result.Escalation = state.EscalationEvidence()
	}

	switch {
	case candidate.frozenReviewing && !candidate.frozenReviewingPendingSlots && candidate.frozenReviewingDrifted:
		result.Action, result.Replayability = TargetStatusActionStop, ReplayabilityManualActionRequired
	case candidate.correctionRecovery:
		result.Action, result.Replayability = TargetStatusActionRecover, ReplayabilityManualActionRequired
		result.ActionDisposition = candidate.recoveryDisposition
		result.selectorFreeAccountingOnlyRecovery = candidate.selectorFreeAccountingOnlyRecovery
	case state.State == StateEscalated,
		state.State == StateCorrectionRequired && state.CorrectionAttemptConsumed():
		result.Action, result.Replayability = TargetStatusActionStop, ReplayabilityManualActionRequired
	default:
		result.Action, result.Replayability, result.ActionDisposition = targetStatusAction(state.State)
	}
	return result
}

// targetStatusAction is the per-state action table.
func targetStatusAction(state State) (TargetStatusAction, Replayability, RecoveryDisposition) {
	switch state {
	case StateInvalidated:
		return TargetStatusActionRecover, ReplayabilityManualActionRequired, RecoveryInvalidated
	case StateEscalated:
		return TargetStatusActionMaintainer, ReplayabilityManualActionRequired, ""
	default:
		return TargetStatusActionStop, ReplayabilityManualActionRequired, ""
	}
}

// corruptedTargetStatus keeps the base result and asks for authority repair.
func corruptedTargetStatus(result TargetStatusResult) TargetStatusResult {
	result.Applicability = TargetApplicabilityCorrupted
	result.Action = TargetStatusActionRepairAuthority
	result.Replayability = ReplayabilityManualActionRequired
	return result
}

// targetStatusFailure returns operational failures and reports any other
// failure as corrupted authority.
func targetStatusFailure(base TargetStatusResult, err error) (TargetStatusResult, error) {
	if IsCompactAuthorityOperationalFailure(err) {
		return TargetStatusResult{}, err
	}
	return corruptedTargetStatus(base), nil
}

// targetProjectionFromSnapshot projects one snapshot; slices are copied.
func targetProjectionFromSnapshot(snapshot Snapshot) TargetProjectionStatus {
	return TargetProjectionStatus{
		Kind:                    snapshot.Kind,
		Projection:              snapshot.Projection,
		BaseTree:                snapshot.BaseTree,
		InitialReviewTree:       snapshot.CandidateTree,
		CurrentCandidateTree:    snapshot.CandidateTree,
		PathsDigest:             snapshot.PathsDigest,
		Paths:                   append([]string(nil), snapshot.Paths...),
		IntendedUntracked:       append([]string(nil), snapshot.IntendedUntracked...),
		IntendedUntrackedProof:  snapshot.IntendedUntrackedProof,
		InitialSnapshotIdentity: snapshot.Identity,
		CurrentSnapshotIdentity: snapshot.Identity,
	}
}

// targetProjectionFromCompact binds the initial review tree and identity to
// the lineage's frozen initial snapshot.
func targetProjectionFromCompact(state CompactState, projection TargetProjectionStatus) TargetProjectionStatus {
	projection.InitialReviewTree = state.InitialSnapshot.CandidateTree
	projection.InitialSnapshotIdentity = state.InitialSnapshot.Identity
	return projection
}

// projectTargetStatusDecision derives the executable selector, and for a
// representable recovery the recovery selector, from a result.
func projectTargetStatusDecision(result TargetStatusResult) TargetStatusResult {
	projection := result.Projection
	selector := Target{
		Kind:              projection.Kind,
		Projection:        projection.Projection,
		IntendedUntracked: append([]string{}, projection.IntendedUntracked...),
	}
	if selector.Projection == "" {
		selector.Projection = ProjectionWorkspace
	}
	if tsTargetKindHasBase(selector.Kind) {
		selector.BaseRef = projection.BaseTree
	}
	decision := TargetStatusDecision{
		CandidateRelation:  result.Applicability,
		SemanticTransition: result.Action,
		TargetIdentity:     result.TargetIdentity,
		Selector:           selector,
		FrozenReviewing:    result.frozenReviewing,
	}
	if result.Action == TargetStatusActionRecover {
		if result.selectorFreeAccountingOnlyRecovery {
			decision.SelectorFreeAccountingOnlyRecovery = true
		} else {
			decision.RecoverySelector = tsRecoverySelector(result, selector)
		}
	}
	result.Decision = decision
	return result
}

// tsRecoverySelector returns the recovery selector, or nil when the recovery
// cannot be expressed through the live selector.
func tsRecoverySelector(result TargetStatusResult, selector Target) *Target {
	authorityKind, authorityProjection := result.authorityTargetKind, result.authorityProjection
	if authorityKind == "" {
		authorityKind = TargetCurrentChanges
	}
	if authorityProjection == "" {
		authorityProjection = ProjectionWorkspace
	}
	disposition := result.ActionDisposition
	stagedOverlay := selector.Kind == TargetBaseWorkspaceOverlay && selector.Projection == ProjectionStaged
	stagedScopeRecovery := authorityKind == TargetBaseDiff && stagedOverlay &&
		(disposition == RecoveryScopeChanged && (result.State == StateApproved || result.State == StateCorrectionRequired) ||
			disposition == RecoveryEscalated)
	approvedRebasedRecovery := disposition == RecoveryScopeChanged && result.State == StateApproved && selector.Kind == TargetBaseDiff
	if authorityKind != selector.Kind && !stagedScopeRecovery && !approvedRebasedRecovery {
		return nil
	}
	recovery := selector
	recovery.IntendedUntracked = append([]string{}, selector.IntendedUntracked...)
	switch {
	case stagedScopeRecovery, disposition == RecoveryInvalidated && stagedOverlay:
		recovery.Projection = ProjectionStaged
	case authorityProjection != selector.Projection && !approvedRebasedRecovery && disposition != RecoveryEscalated:
		return nil
	}
	return &recovery
}

// bindTargetStatusDecisionBaseRef replaces the resolved base tree with the
// base ref the caller named, for the kinds that carry one.
func bindTargetStatusDecisionBaseRef(result TargetStatusResult, requested Target, prePR *PrePRRequest) TargetStatusResult {
	baseRef := strings.TrimSpace(requested.BaseRef)
	if prePR != nil && prePR.Boundary != nil {
		baseRef = strings.TrimSpace(prePR.Boundary.Selector)
	}
	if baseRef == "" {
		return result
	}
	if tsTargetKindHasBase(result.Decision.Selector.Kind) {
		result.Decision.Selector.BaseRef = baseRef
	}
	if recovery := result.Decision.RecoverySelector; recovery != nil && tsTargetKindHasBase(recovery.Kind) {
		bound := *recovery
		bound.BaseRef = baseRef
		result.Decision.RecoverySelector = &bound
	}
	return result
}
