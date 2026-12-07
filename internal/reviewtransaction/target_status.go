package reviewtransaction

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

// TargetApplicability names how the stored compact authority relates to the
// live target the caller selected.
type TargetApplicability string

const (
	TargetApplicabilityCurrent   TargetApplicability = "current_target"
	TargetApplicabilityUnrelated TargetApplicability = "unrelated"
	TargetApplicabilityAmbiguous TargetApplicability = "ambiguous"
	TargetApplicabilityCorrupted TargetApplicability = "corrupted"
)

// TargetStatusAction is the single next step status recommends.
type TargetStatusAction string

const (
	TargetStatusActionStart           TargetStatusAction = "start"
	TargetStatusActionValidate        TargetStatusAction = "validate"
	TargetStatusActionRecover         TargetStatusAction = "recover"
	TargetStatusActionMaintainer      TargetStatusAction = "maintainer_action"
	TargetStatusActionSelectLineage   TargetStatusAction = "select_lineage"
	TargetStatusActionRepairAuthority TargetStatusAction = "repair_authority"
	TargetStatusActionStop            TargetStatusAction = "stop"
	// TargetStatusActionCollect and TargetStatusActionExecute are only used by
	// the CLI envelope to name a mandated next transition.
	TargetStatusActionCollect TargetStatusAction = "collect"
	TargetStatusActionExecute TargetStatusAction = "execute"
)

// Replayability says whether the recommended step can be repeated safely.
type Replayability string

const (
	ReplayabilityNotReplayable        Replayability = "not_replayable"
	ReplayabilityExactReplaySafe      Replayability = "exact_replay_safe"
	ReplayabilityStatusRequired       Replayability = "status_required"
	ReplayabilityManualActionRequired Replayability = "manual_action_required"
)

// TargetStatusRequest selects the live target and, optionally, one lineage.
type TargetStatusRequest struct {
	Target    Target
	LineageID string
	PrePR     *PrePRRequest
}

// TargetProjectionStatus is the serialized projection of a target snapshot.
type TargetProjectionStatus struct {
	Kind                    TargetKind `json:"kind"`
	Projection              Projection `json:"projection"`
	BaseTree                string     `json:"base_tree"`
	InitialReviewTree       string     `json:"initial_review_tree"`
	CurrentCandidateTree    string     `json:"current_candidate_tree"`
	PathsDigest             string     `json:"paths_digest"`
	Paths                   []string   `json:"paths"`
	IntendedUntracked       []string   `json:"intended_untracked"`
	IntendedUntrackedProof  string     `json:"intended_untracked_proof"`
	InitialSnapshotIdentity string     `json:"initial_snapshot_identity"`
	CurrentSnapshotIdentity string     `json:"current_snapshot_identity"`
}

// TargetStatusDecision is the executable projection an adapter renders.
type TargetStatusDecision struct {
	CandidateRelation                  TargetApplicability
	SemanticTransition                 TargetStatusAction
	TargetIdentity                     string
	Selector                           Target
	RecoverySelector                   *Target
	SelectorFreeAccountingOnlyRecovery bool
	FrozenReviewing                    bool
}

// TargetStatusResult is the answer of one target status assessment.
type TargetStatusResult struct {
	Applicability           TargetApplicability        `json:"applicability"`
	AuthorityVersion        AuthorityVersion           `json:"authority_version,omitempty"`
	LineageID               string                     `json:"lineage_id,omitempty"`
	State                   State                      `json:"state,omitempty"`
	Generation              int                        `json:"generation,omitempty"`
	Revision                string                     `json:"revision,omitempty"`
	Action                  TargetStatusAction         `json:"action"`
	ActionDisposition       RecoveryDisposition        `json:"action_disposition,omitempty"`
	Replayability           Replayability              `json:"replayability"`
	OriginalChangedLines    int                        `json:"original_changed_lines,omitempty"`
	Tier                    RiskLevel                  `json:"tier,omitempty"`
	CorrectionBudget        int                        `json:"correction_budget,omitempty"`
	CorrectionBudgetPolicy  string                     `json:"correction_budget_policy,omitempty"`
	SelectedLenses          []string                   `json:"selected_lenses,omitempty"`
	TargetIdentity          string                     `json:"target_identity"`
	AuthorityTargetIdentity string                     `json:"authority_target_identity,omitempty"`
	Projection              TargetProjectionStatus     `json:"projection"`
	CandidateLineageIDs     []string                   `json:"candidate_lineage_ids"`
	Escalation              *CompactEscalationEvidence `json:"escalation,omitempty"`
	Decision                TargetStatusDecision       `json:"-"`

	authorityTargetKind                TargetKind
	authorityProjection                Projection
	selectorFreeAccountingOnlyRecovery bool
	frozenReviewing                    bool
}

// targetStatusCandidate is one lineage that governs, or may govern, the live target.
type targetStatusCandidate struct {
	version                            AuthorityVersion
	lineage                            string
	compact                            *CompactRecord
	correctionRecovery                 bool
	frozenReviewing                    bool
	frozenReviewingPendingSlots        bool
	frozenReviewingDrifted             bool
	selectorFreeAccountingOnlyRecovery bool
	recoveryDisposition                RecoveryDisposition
}

const selectorlessCommittedBaseDiffAncestorLimit = 64

// AssessTargetStatus is AssessTargetStatusWithSnapshot without the snapshot.
func AssessTargetStatus(ctx context.Context, repo string, request TargetStatusRequest) (TargetStatusResult, error) {
	result, _, err := AssessTargetStatusWithSnapshot(ctx, repo, request)
	return result, err
}

// AssessTargetStatusWithSnapshot assesses the selected live target against the
// stored compact authority and returns the result with the live snapshot used.
func AssessTargetStatusWithSnapshot(ctx context.Context, repo string, request TargetStatusRequest) (TargetStatusResult, Snapshot, error) {
	if request.LineageID != "" {
		request.LineageID = strings.TrimSpace(request.LineageID)
		if request.LineageID != "" {
			if err := validateLineageID(request.LineageID); err != nil {
				return TargetStatusResult{}, Snapshot{}, err
			}
		}
	}
	live, err := SnapshotBuilder{Repo: repo}.BuildStoredSnapshot(ctx, request.Target)
	if err != nil {
		return TargetStatusResult{}, live, err
	}
	if tsSelectorlessCorrectionApplies(request) {
		corrections, err := selectorlessCommittedBaseDiffCorrections(ctx, repo)
		if err != nil {
			return TargetStatusResult{}, live, err
		}
		switch {
		case len(corrections) == 1:
			live = corrections[0].snapshot
			request.LineageID = corrections[0].lineage
		case len(corrections) > 1:
			return projectTargetStatusDecision(tsSelectorlessAmbiguity(live, corrections)), live, nil
		}
	}
	result, err := assessTargetStatusSnapshot(ctx, repo, request, live)
	if err != nil {
		return result, live, err
	}
	result = projectTargetStatusDecision(result)
	return bindTargetStatusDecisionBaseRef(result, request.Target, request.PrePR), live, nil
}

// tsSelectorlessCorrectionApplies keeps discovery to a plain workspace
// current-changes request; an empty projection does not qualify.
func tsSelectorlessCorrectionApplies(request TargetStatusRequest) bool {
	return request.LineageID == "" && request.Target.Kind == TargetCurrentChanges && request.Target.Projection == ProjectionWorkspace
}

func tsSelectorlessAmbiguity(live Snapshot, corrections []selectorlessCommittedBaseDiffCorrection) TargetStatusResult {
	lineages := make([]string, 0, len(corrections))
	for _, correction := range corrections {
		lineages = append(lineages, correction.lineage)
	}
	return TargetStatusResult{
		Applicability:       TargetApplicabilityAmbiguous,
		Action:              TargetStatusActionSelectLineage,
		Replayability:       ReplayabilityStatusRequired,
		TargetIdentity:      live.Identity,
		Projection:          targetProjectionFromSnapshot(live),
		CandidateLineageIDs: lineages,
	}
}

// tsClaim is the outcome of classifying one lineage against the live target.
type tsClaim uint8

const (
	tsUnclaimed tsClaim = iota
	tsSkipped
	tsClaimed
	tsStaleScopeChanged
)

// assessTargetStatusSnapshot classifies every loaded lineage against one live
// snapshot and decides the single result.
func assessTargetStatusSnapshot(ctx context.Context, repo string, request TargetStatusRequest, live Snapshot) (TargetStatusResult, error) {
	base := TargetStatusResult{
		TargetIdentity:      live.Identity,
		Projection:          targetProjectionFromSnapshot(live),
		CandidateLineageIDs: []string{},
	}
	lineage := strings.TrimSpace(request.LineageID)
	view, err := loadTargetStatusAuthorityView(ctx, repo, lineage)
	if err != nil {
		return targetStatusFailure(base, err)
	}

	var candidates []targetStatusCandidate
	var stale []string
	for _, id := range tsSortedLineages(view.candidates) {
		if lineage != "" && id != lineage {
			continue
		}
		candidate, claim, err := tsClassifyCandidate(ctx, repo, request.Target, lineage, live, view.candidates[id])
		if err != nil {
			return targetStatusFailure(base, err)
		}
		switch claim {
		case tsClaimed:
			candidates = append(candidates, candidate)
		case tsStaleScopeChanged:
			stale = append(stale, candidate.lineage)
		}
	}

	if len(candidates) == 0 && lineage != "" {
		if _, known := view.candidates[lineage]; !known {
			request.LineageID = ""
			return assessTargetStatusSnapshot(ctx, repo, request, live)
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].lineage != candidates[j].lineage {
			return candidates[i].lineage < candidates[j].lineage
		}
		return candidates[i].version < candidates[j].version
	})
	sort.Strings(stale)

	switch len(candidates) {
	case 0:
		return tsUngovernedStatus(ctx, repo, base, live, stale)
	case 1:
		return targetStatusForCandidate(base, candidates[0]), nil
	}
	result := base
	result.Applicability = TargetApplicabilityAmbiguous
	result.Action = TargetStatusActionSelectLineage
	result.Replayability = ReplayabilityStatusRequired
	for _, candidate := range candidates {
		result.CandidateLineageIDs = append(result.CandidateLineageIDs, candidate.lineage)
	}
	return result, nil
}

// tsUngovernedStatus answers when no lineage governs the live target.
func tsUngovernedStatus(ctx context.Context, repo string, base TargetStatusResult, live Snapshot, stale []string) (TargetStatusResult, error) {
	consumed, err := CompactTargetConsumed(ctx, repo, live.Identity)
	if err != nil {
		return TargetStatusResult{}, err
	}
	result := base
	result.Applicability = TargetApplicabilityUnrelated
	if consumed {
		result.Action = TargetStatusActionStop
		result.Replayability = ReplayabilityNotReplayable
		return result, nil
	}
	if len(stale) >= 2 {
		result.CandidateLineageIDs = append(result.CandidateLineageIDs, stale...)
	}
	result.Action = TargetStatusActionStart
	result.Replayability = ReplayabilityNotReplayable
	stagedOverlay := live.Kind == TargetBaseWorkspaceOverlay && live.Projection == ProjectionStaged
	emptyBaseDiff := live.Kind == TargetBaseDiff && len(live.Paths) == 0
	if stagedOverlay || emptyBaseDiff {
		result.Action = TargetStatusActionStop
		result.Replayability = ReplayabilityManualActionRequired
	}
	return result, nil
}

func tsSortedLineages(candidates map[string]targetStatusCandidate) []string {
	lineages := make([]string, 0, len(candidates))
	for lineage := range candidates {
		lineages = append(lineages, lineage)
	}
	sort.Strings(lineages)
	return lineages
}

// tsClassifyCandidate applies the classification rules in order; the first
// rule that claims the lineage wins.
func tsClassifyCandidate(ctx context.Context, repo string, requested Target, lineage string, live Snapshot, candidate targetStatusCandidate) (targetStatusCandidate, tsClaim, error) {
	state := candidate.compact.State
	// Rule 0: terminal history bound to a target that has since changed.
	if lineage == "" && tsTerminalHistoryForChangedTarget(state, live) {
		return candidate, tsSkipped, nil
	}
	// Rule 1: an explicitly named reviewing lineage keeps its frozen candidate.
	if lineage != "" && (requested.Kind == TargetCurrentChanges || requested.Kind == TargetBaseDiff) &&
		requested.Projection != ProjectionStaged && !compactLiveTargetMatchesValidatedSnapshot(state, live, true) {
		eligible, pending, err := explicitReviewingCompactCandidate(ctx, repo, candidate)
		if err != nil {
			return candidate, tsUnclaimed, err
		}
		if eligible {
			candidate.frozenReviewing = true
			candidate.frozenReviewingPendingSlots = pending
			if !pending {
				candidate.frozenReviewingDrifted = frozenReviewingCandidateDrifted(ctx, repo, state)
			}
			return candidate, tsClaimed, nil
		}
	}

	claim := tsUnclaimed
	switch state.State {
	case StateCorrectionRequired:
		var err error
		candidate, claim, err = tsClassifyCorrectionRequired(ctx, repo, live, candidate)
		if err != nil {
			return candidate, tsUnclaimed, err
		}
	case StateEscalated:
		candidate, claim = tsClassifyEscalated(live, candidate)
	case StateInvalidated:
		if tsInvalidatedStagedOverlayRecovery(state, live) {
			return tsRecovery(candidate, RecoveryInvalidated, false), tsClaimed, nil
		}
		fallthrough
	default:
		// Rule 6: any other state governs its exact validated candidate.
		if compactLiveTargetMatchesValidatedSnapshot(state, live, true) {
			claim = tsClaimed
		}
	}
	if claim != tsUnclaimed {
		return candidate, claim, nil
	}
	// Rule 7: terminal history whose scope the live target changed.
	if lineage == "" && (state.State == StateApproved || state.State == StateEscalated) &&
		projectCompactTerminalHistory(state, live) == tsTerminalHistoryScopeChanged {
		return candidate, tsStaleScopeChanged, nil
	}
	return candidate, tsUnclaimed, nil
}

func tsRecovery(candidate targetStatusCandidate, disposition RecoveryDisposition, selectorFree bool) targetStatusCandidate {
	candidate.correctionRecovery = true
	candidate.recoveryDisposition = disposition
	candidate.selectorFreeAccountingOnlyRecovery = selectorFree
	return candidate
}

// tsTerminalHistoryForChangedTarget is rule 0: history that can no longer
// govern because its bound target changed is skipped entirely.
func tsTerminalHistoryForChangedTarget(state CompactState, live Snapshot) bool {
	if compactRejectedTargetedValidatorTerminalForChangedTarget(state, live) && !compactEscalatedOriginalTargetMatches(state, live) {
		return true
	}
	return compactHistoricalFailedValidator(state) && compactEscalatedRecoveryTargetChanged(state.CurrentSnapshot, live)
}

// tsInvalidatedStagedOverlayRecovery is rule 2.
func tsInvalidatedStagedOverlayRecovery(state CompactState, live Snapshot) bool {
	initial := state.InitialSnapshot
	if initial.Kind != TargetBaseWorkspaceOverlay || initial.Projection != ProjectionStaged ||
		live.Kind != TargetBaseWorkspaceOverlay || live.Projection != ProjectionStaged {
		return false
	}
	if initial.BaseTree != live.BaseTree || live.Identity == state.CurrentSnapshot.Identity {
		return false
	}
	return compactLiveTargetMatchesValidatedSnapshot(state, live, false) || compactRecoveryAddsGenesisPath(state, live)
}

// tsClassifyCorrectionRequired applies rules 3 and 5.
func tsClassifyCorrectionRequired(ctx context.Context, repo string, live Snapshot, candidate targetStatusCandidate) (targetStatusCandidate, tsClaim, error) {
	state := candidate.compact.State
	_, eligible, err := compactCorrectionRequiredStagedScopeRecovery(ctx, repo, state, live)
	if err != nil {
		return candidate, tsUnclaimed, err
	}
	if eligible {
		return tsRecovery(candidate, RecoveryScopeChanged, false), tsClaimed, nil
	}
	claim, err := classifyCompactCorrectionTargetForStatus(ctx, repo, state, live)
	if err != nil {
		return candidate, tsUnclaimed, err
	}
	switch claim {
	case compactCorrectionTargetResume, compactCorrectionTargetBlocked:
		return candidate, tsClaimed, nil
	case compactCorrectionTargetRecover:
		return tsRecovery(candidate, compactCorrectionRecoveryDisposition(state, live), false), tsClaimed, nil
	}
	return candidate, tsUnclaimed, nil
}

// classifyCompactCorrectionTargetForStatus runs the shared correction
// ownership evaluator with the live snapshot as the requested target.
func classifyCompactCorrectionTargetForStatus(ctx context.Context, repo string, state CompactState, live Snapshot) (compactCorrectionTargetClaim, error) {
	requested := state
	requested.InitialSnapshot = live
	return classifyCompactCorrectionTarget(ctx, repo, state, requested, true)
}

// tsClassifyEscalated applies rules 4a, 4b and 4c.
func tsClassifyEscalated(live Snapshot, candidate targetStatusCandidate) (targetStatusCandidate, tsClaim) {
	state := candidate.compact.State
	accountingOnly := compactAccountingOnlyEscalation(state)
	if compactEscalatedOriginalTargetMatches(state, live) && !accountingOnly {
		return candidate, tsClaimed
	}
	if compactEscalatedRecoveryTargetChanged(state.CurrentSnapshot, live) {
		return tsRecovery(candidate, RecoveryEscalated, false), tsClaimed
	}
	requested := state
	requested.InitialSnapshot = live
	if compactStartDeliveryScopeMatches(state, requested) {
		if accountingOnly {
			return tsRecovery(candidate, RecoveryEscalated, true), tsClaimed
		}
		return candidate, tsClaimed
	}
	return candidate, tsUnclaimed
}

// compactEscalatedOriginalTargetMatches reports whether the live target is the
// escalated lineage's original delivery scope and candidate.
func compactEscalatedOriginalTargetMatches(state CompactState, live Snapshot) bool {
	requested := state
	requested.InitialSnapshot = live
	return compactStartDeliveryScopeMatches(state, requested) && state.InitialSnapshot.CandidateTree == live.CandidateTree
}

// compactRejectedTargetedValidatorTerminalForChangedTarget reports a lineage
// whose admitted targeted validator rejected the correction, when the live
// target has moved away from that correction.
func compactRejectedTargetedValidatorTerminalForChangedTarget(state CompactState, live Snapshot) bool {
	if !compactEscalatedRecoveryTargetChanged(state.CurrentSnapshot, live) {
		return false
	}
	request, err := RebuildAdmittedTargetedValidationRequest(state, state.CapturePhaseRevision)
	if err != nil {
		return false
	}
	value, found := state.AdmittedRoleResult(CompactRoleTargetedValidator, state.CapturePhaseRevision, request.CorrectionTargetIdentity, request.RequestHash)
	if !found {
		return false
	}
	decoded, err := decodeCompactAdmittedTargetedValidatorValue(value)
	return err == nil && decoded.Outcome == "failed"
}

// explicitReviewingCompactCandidate reports whether an explicitly named
// reviewing lineage still owns its frozen candidate, and whether any selected
// lens slot is still pending.
func explicitReviewingCompactCandidate(ctx context.Context, repo string, candidate targetStatusCandidate) (eligible bool, pending bool, err error) {
	if candidate.compact == nil {
		return false, false, nil
	}
	state := candidate.compact.State
	if state.State != StateReviewing || len(state.SelectedLenses) == 0 {
		return false, false, nil
	}
	superseded, err := CompactLineageSuperseded(ctx, repo, state.LineageID)
	if err != nil {
		return false, false, err
	}
	if superseded {
		return false, false, nil
	}
	pending = tsLensSlotsPending(state)
	frozen, err := SnapshotBuilder{Repo: repo}.FrozenCandidateContext(ctx, state.InitialSnapshot)
	if err != nil {
		return false, false, err
	}
	for order, lens := range state.SelectedLenses {
		if _, err := NewArtifactSubject(state, state.CapturePhaseRevision, frozen, lens, order, ""); err != nil {
			return false, false, err
		}
	}
	return true, pending, nil
}

// tsLensSlotsPending reports whether some selected lens slot has no admitted,
// non-accounting-only result in the current capture phase.
func tsLensSlotsPending(state CompactState) bool {
	for order, lens := range state.SelectedLenses {
		if !tsLensSlotAdmitted(state, order, lens) {
			return true
		}
	}
	return false
}

func tsLensSlotAdmitted(state CompactState, order int, lens string) bool {
	for _, entry := range state.AdmittedRoleResults {
		if entry.Role == CompactRoleLens && entry.CapturePhaseRevision == state.CapturePhaseRevision &&
			entry.TargetIdentity == state.InitialSnapshot.Identity && entry.SelectedOrder == order && entry.Lens == lens &&
			!state.IsAccountingOnlyAdmittedRoleResult(entry) {
			return true
		}
	}
	return false
}

// frozenReviewingCandidateDrifted rebuilds the frozen initial selector and
// reports whether its candidate no longer reproduces the frozen tree.
func frozenReviewingCandidateDrifted(ctx context.Context, repo string, state CompactState) bool {
	initial := state.InitialSnapshot
	selector := Target{
		Kind:              initial.Kind,
		Projection:        initial.Projection,
		IntendedUntracked: append([]string{}, initial.IntendedUntracked...),
	}
	if tsTargetKindHasBase(initial.Kind) {
		selector.BaseRef = initial.BaseTree
	}
	rebuilt, err := SnapshotBuilder{Repo: repo}.Build(ctx, selector)
	return err != nil || rebuilt.CandidateTree != initial.CandidateTree
}

// compactTerminalHistoryProjection is how terminal history relates to a live target.
type compactTerminalHistoryProjection uint8

const (
	tsTerminalHistoryUnrelated compactTerminalHistoryProjection = iota
	tsTerminalHistoryScopeChanged
)

// projectCompactTerminalHistory decides whether approved or escalated history
// is merely unrelated to the live target or a scope-changed ancestor of it.
func projectCompactTerminalHistory(state CompactState, live Snapshot) compactTerminalHistoryProjection {
	scope := state.CorrectionScopePaths()
	if live.BaseTree == state.CurrentSnapshot.CandidateTree {
		if len(live.Paths) == 0 || !hasStringIntersection(live.Paths, scope) {
			return tsTerminalHistoryUnrelated
		}
		return tsTerminalHistoryScopeChanged
	}
	relation := classifyCompactTargetRelation(state.CurrentSnapshot, live, scope, compactTargetRelationEvidence{})
	if relation.Kind != compactTargetUnsafe {
		return tsTerminalHistoryScopeChanged
	}
	if len(live.Paths) > 0 && relation.Paths != compactPathsDisjoint && relation.Paths != compactPathsInvalid {
		return tsTerminalHistoryScopeChanged
	}
	return tsTerminalHistoryUnrelated
}

// compactLiveTargetMatchesValidatedSnapshot reports whether the live snapshot
// is the target the lineage validated, optionally requiring its exact
// current candidate tree.
func compactLiveTargetMatchesValidatedSnapshot(state CompactState, live Snapshot, requireCurrentCandidate bool) bool {
	initial := state.InitialSnapshot
	if !compactTargetProjectionsCompatible(initial.Kind, initial.Projection, live.Kind, live.Projection) ||
		!compactStartTargetKindsCompatible(initial.Kind, live.Kind) {
		return false
	}
	if live.BaseTree != initial.BaseTree {
		return false
	}
	if requireCurrentCandidate && live.CandidateTree != state.CurrentSnapshot.CandidateTree {
		return false
	}
	if correctionScopeRefused(live.Paths, state.CorrectionScopePaths()) {
		return false
	}
	if !requireCurrentCandidate && (!equalStrings(live.IntendedUntracked, initial.IntendedUntracked) ||
		live.IntendedUntrackedProof != initial.IntendedUntrackedProof) {
		return false
	}
	return len(live.LedgerIDs) == 0
}

// compactLiveTargetMatchesSnapshot is compactLiveTargetMatchesValidatedSnapshot
// for a live snapshot whose evidence still validates.
func compactLiveTargetMatchesSnapshot(ctx context.Context, repo string, state CompactState, live Snapshot, requireCurrentCandidate bool) bool {
	return compactLiveTargetMatchesValidatedSnapshot(state, live, requireCurrentCandidate) &&
		SnapshotBuilder{Repo: repo}.ValidateEvidence(ctx, live) == nil
}

func tsTargetKindHasBase(kind TargetKind) bool {
	return kind == TargetBaseDiff || kind == TargetBaseWorkspaceOverlay
}

// selectorlessCommittedBaseDiffAncestor is one first-parent ancestor of HEAD.
type selectorlessCommittedBaseDiffAncestor struct {
	commit string
	tree   string
}

// selectorlessCommittedBaseDiffCorrection binds a lineage to the committed
// correction candidate rebuilt for it.
type selectorlessCommittedBaseDiffCorrection struct {
	lineage  string
	snapshot Snapshot
}

type selectorlessCommittedBaseDiffCorrectionBinding struct {
	correction selectorlessCommittedBaseDiffCorrection
	modified   time.Time
}

// selectorlessCommittedBaseDiffCorrections finds lineages whose committed
// correction is now in HEAD's first-parent history; only the most recently
// written ones are returned, sorted by lineage.
func selectorlessCommittedBaseDiffCorrections(ctx context.Context, repo string) ([]selectorlessCommittedBaseDiffCorrection, error) {
	defer StartStatusPhase(ctx, StatusPhasePredecessorConsumptionAncestry)()
	stores, err := DiscoverCompactStores(ctx, repo)
	if err != nil {
		return nil, err
	}
	ancestors, err := selectorlessCommittedBaseDiffAncestors(ctx, repo)
	if err != nil {
		return nil, err
	}
	var bindings []selectorlessCommittedBaseDiffCorrectionBinding
	for _, store := range stores {
		binding, found, err := tsSelectorlessBinding(ctx, repo, store, ancestors)
		if err != nil {
			return nil, err
		}
		if found {
			bindings = append(bindings, binding)
		}
	}
	return tsNewestSelectorlessCorrections(bindings), nil
}

func tsSelectorlessBinding(ctx context.Context, repo string, store CompactStore, ancestors []selectorlessCommittedBaseDiffAncestor) (selectorlessCommittedBaseDiffCorrectionBinding, bool, error) {
	none := selectorlessCommittedBaseDiffCorrectionBinding{}
	record, err := store.LoadContext(ctx)
	if err != nil {
		if IsCompactAuthorityOperationalFailure(err) {
			return none, false, err
		}
		return none, false, nil
	}
	state := record.State
	snapshot, err := RebuildCommittedBaseDiffCorrectionCandidate(ctx, repo, state)
	if err != nil {
		if IsCompactAuthorityOperationalFailure(err) || IsCorrectionBudgetExceeded(err) {
			return none, false, err
		}
		return none, false, nil
	}
	predecessor := selectorlessCommittedBaseDiffMatchedPredecessor(ancestors, state)
	if predecessor == "" {
		return none, false, nil
	}
	changed, err := SnapshotBuilder{Repo: repo}.changedPaths(ctx, predecessor, snapshot.CandidateTree)
	if err != nil {
		return none, false, err
	}
	if !hasStringIntersection(changed, state.CurrentSnapshot.Paths) {
		return none, false, nil
	}
	var modified time.Time
	if info, statErr := os.Stat(store.StatePath()); statErr == nil {
		modified = info.ModTime()
	}
	return selectorlessCommittedBaseDiffCorrectionBinding{
		correction: selectorlessCommittedBaseDiffCorrection{lineage: store.lineageID, snapshot: snapshot},
		modified:   modified,
	}, true, nil
}

func tsNewestSelectorlessCorrections(bindings []selectorlessCommittedBaseDiffCorrectionBinding) []selectorlessCommittedBaseDiffCorrection {
	if len(bindings) == 0 {
		return nil
	}
	newest := bindings[0].modified
	for _, binding := range bindings[1:] {
		if binding.modified.After(newest) {
			newest = binding.modified
		}
	}
	var corrections []selectorlessCommittedBaseDiffCorrection
	for _, binding := range bindings {
		if binding.modified.Equal(newest) {
			corrections = append(corrections, binding.correction)
		}
	}
	sort.SliceStable(corrections, func(i, j int) bool { return corrections[i].lineage < corrections[j].lineage })
	return corrections
}

// selectorlessCommittedBaseDiffMatchedPredecessor walks HEAD's ancestry
// nearest first and returns the tree of the first ancestor that is the
// lineage's current candidate, stopping at its frozen base.
func selectorlessCommittedBaseDiffMatchedPredecessor(ancestors []selectorlessCommittedBaseDiffAncestor, state CompactState) string {
	for _, ancestor := range ancestors {
		if ancestor.tree == state.CurrentSnapshot.CandidateTree {
			return ancestor.tree
		}
		if ancestor.tree == state.InitialSnapshot.BaseTree {
			return ""
		}
	}
	return ""
}

// selectorlessCommittedBaseDiffHasParentCommit reports whether HEAD has a parent.
func selectorlessCommittedBaseDiffHasParentCommit(ctx context.Context, repo string) (bool, error) {
	output, err := runGit(ctx, repo, nil, nil, "rev-list", "--max-count=1", "--skip=1", "HEAD")
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(string(output)) != "", nil
}

// selectorlessCommittedBaseDiffAncestors lists HEAD's first-parent ancestors,
// nearest first and excluding HEAD itself.
func selectorlessCommittedBaseDiffAncestors(ctx context.Context, repo string) ([]selectorlessCommittedBaseDiffAncestor, error) {
	hasParent, err := selectorlessCommittedBaseDiffHasParentCommit(ctx, repo)
	if err != nil || !hasParent {
		return nil, err
	}
	output, err := runGit(ctx, repo, nil, nil, "log", "--first-parent", "--format=%H %T",
		"-n", strconv.Itoa(selectorlessCommittedBaseDiffAncestorLimit), "HEAD~1")
	if err != nil {
		return nil, err
	}
	text := strings.TrimSpace(string(output))
	if text == "" {
		return nil, nil
	}
	var ancestors []selectorlessCommittedBaseDiffAncestor
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			return nil, fmt.Errorf("unexpected HEAD ancestry log line %q", line) // refusal:by-design world-action: Git printed ancestry this parser cannot read; the exit is a Git or code fix, not a command
		}
		ancestors = append(ancestors, selectorlessCommittedBaseDiffAncestor{commit: fields[0], tree: fields[1]})
	}
	return ancestors, nil
}

// ResolveCommittedRangeBase resolves the merge-base commit a selectorless
// committed-range review starts from.
func ResolveCommittedRangeBase(ctx context.Context, repo string) (string, error) {
	defer StartStatusPhase(ctx, StatusPhaseImplicitBaseRangeDerivation)()
	if base, ok := resolveCommittedRangeBaseFromUpstream(ctx, repo); ok {
		return base, nil
	}
	output, err := runGit(ctx, repo, nil, nil, "symbolic-ref", "--quiet", "refs/remotes/origin/HEAD")
	if err != nil {
		return "", err
	}
	ref := strings.TrimSpace(string(output))
	if ref == "" {
		return "", errors.New("refs/remotes/origin/HEAD does not resolve to a remote branch") // refusal:by-design world-action: the remote default branch must be configured in Git before a committed range exists
	}
	head, err := resolveCommit(ctx, repo, "HEAD")
	if err != nil {
		return "", err
	}
	bases, err := tsMergeBases(ctx, repo, ref)
	if err != nil {
		return "", err
	}
	if len(bases) != 1 {
		return "", fmt.Errorf("remote default branch history has %d merge bases", len(bases)) // refusal:by-design world-action: a criss-cross history has no single committed range; the exit is a history change, not a command
	}
	base := bases[0]
	if base == head {
		return "", errors.New("HEAD is the remote default branch merge-base") // refusal:by-design world-action: there is no committed range until HEAD has commits beyond the remote default branch
	}
	positive, err := tsCommittedRangeNonEmpty(ctx, repo, base)
	if err != nil {
		return "", err
	}
	if !positive {
		return "", errors.New("committed range between the merge-base and HEAD is empty") // refusal:by-design world-action: there is no committed range until HEAD has commits beyond the merge-base
	}
	if name, ok := strings.CutPrefix(ref, "refs/remotes/origin/"); ok {
		return narrowCommittedRangeBase(ctx, repo, base, head, name), nil
	}
	return base, nil
}

// resolveCommittedRangeBaseFromUpstream prefers the configured upstream when
// HEAD is strictly ahead of a single merge-base with it.
func resolveCommittedRangeBaseFromUpstream(ctx context.Context, repo string) (string, bool) {
	output, err := runGit(ctx, repo, nil, nil, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}")
	if err != nil {
		return "", false
	}
	upstream := strings.TrimSpace(string(output))
	if upstream == "" {
		return "", false
	}
	head, err := resolveCommit(ctx, repo, "HEAD")
	if err != nil {
		return "", false
	}
	bases, err := tsMergeBases(ctx, repo, upstream)
	if err != nil || len(bases) != 1 || bases[0] == head {
		return "", false
	}
	positive, err := tsCommittedRangeNonEmpty(ctx, repo, bases[0])
	if err != nil || !positive {
		return "", false
	}
	return bases[0], true
}

// narrowCommittedRangeBase moves the origin base forward to the newest tip of
// the same branch on another remote that lies between the base and HEAD.
func narrowCommittedRangeBase(ctx context.Context, repo, base, head, name string) string {
	output, err := runGit(ctx, repo, nil, nil, "remote")
	if err != nil {
		return base
	}
	var tips []string
	for _, line := range strings.Split(string(output), "\n") {
		remote := strings.TrimSpace(strings.TrimRight(line, "\r"))
		if remote == "" || remote == "origin" {
			continue
		}
		if tip, ok := tsEligibleRemoteTip(ctx, repo, base, head, "refs/remotes/"+remote+"/"+name); ok {
			tips = append(tips, tip)
		}
	}
	switch len(tips) {
	case 0:
		return base
	case 1:
		return tips[0]
	}
	args := append([]string{"merge-base", "--independent"}, tips...)
	independent, err := runGit(ctx, repo, nil, nil, args...)
	if err != nil {
		return base
	}
	if fields := strings.Fields(string(independent)); len(fields) == 1 {
		return fields[0]
	}
	return base
}

func tsEligibleRemoteTip(ctx context.Context, repo, base, head, ref string) (string, bool) {
	tip, err := resolveCommit(ctx, repo, ref)
	if err != nil || tip == "" || tip == base || tip == head {
		return "", false
	}
	if !tsIsAncestor(ctx, repo, base, tip) || !tsIsAncestor(ctx, repo, tip, head) {
		return "", false
	}
	return tip, true
}

func tsIsAncestor(ctx context.Context, repo, ancestor, descendant string) bool {
	_, err := runGit(ctx, repo, nil, nil, "merge-base", "--is-ancestor", ancestor, descendant)
	return err == nil
}

func tsMergeBases(ctx context.Context, repo, ref string) ([]string, error) {
	output, err := runGit(ctx, repo, nil, nil, "merge-base", "--all", "HEAD", ref)
	if err != nil {
		return nil, err
	}
	return strings.Fields(string(output)), nil
}

func tsCommittedRangeNonEmpty(ctx context.Context, repo, base string) (bool, error) {
	output, err := runGit(ctx, repo, nil, nil, "rev-list", "--count", base+"..HEAD")
	if err != nil {
		return false, err
	}
	count, convErr := strconv.Atoi(strings.TrimSpace(string(output)))
	return convErr == nil && count > 0, nil
}
