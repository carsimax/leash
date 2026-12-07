package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewerprovider"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// reviewContractRequiredForActionEligibilityReason is the single wording
// source for the refusal when --action-eligibility or --next-transition is
// requested without --contract. runReviewStatus emits it and names every
// accepted contract value rather than only describing the requirement.
const reviewContractRequiredForActionEligibilityReason = "--action-eligibility and --next-transition require --contract " + ReviewIntegrationContractV2

// reviewNonBlockingFindingsRequiresContractReason refuses the
// --non-blocking-findings opt-in outside the contract whose STATUS schema
// (status/v9) declares non_blocking_findings.
const reviewNonBlockingFindingsRequiresContractReason = "--non-blocking-findings requires --contract " + ReviewIntegrationContractV2

// reviewStatusTargetSelectorsRequireContractReason is the sibling of
// reviewContractRequiredForActionEligibilityReason above: it names the same
// exact contract value for the other set of --contract-gated review status
// flags (target selectors such as --lineage, --base-ref, --base-tree,
// --workspace-overlay, --projection, --gate, and the recovery selectors).
const reviewStatusTargetSelectorsRequireContractReason = "review status target selectors require --contract " + ReviewIntegrationContractV2

var reviewRecoverBeforePersist = func() {}

type ReviewInvalidateResult struct {
	Operation     string                  `json:"operation"`
	LineageID     string                  `json:"lineage_id"`
	State         reviewtransaction.State `json:"state"`
	StoreRevision string                  `json:"store_revision"`
}

type ReviewRecoverResult struct {
	Operation      string                                      `json:"operation"`
	LineageID      string                                      `json:"lineage_id"`
	State          reviewtransaction.State                     `json:"state"`
	StoreRevision  string                                      `json:"store_revision"`
	Projection     reviewtransaction.Projection                `json:"projection"`
	TargetIdentity string                                      `json:"target_identity"`
	Recovery       reviewtransaction.CompactRecoveryProvenance `json:"recovery"`
}

func runReviewStatus(ctx context.Context, args []string, stdout io.Writer) error {
	flags := newReviewFlagSet("review status", stdout, "Read every compact-v2 authority from the shared Git common directory; initialize local Git only for a genuinely unversioned workspace.")
	cwd := flags.String("cwd", ".", "repository path")
	contract := flags.String("contract", "", "optional negotiated review integration contract")
	runtimeAgent := flags.String("agent", "", "generated active runtime identity for negotiated lifecycle routing")
	actionEligibility := flags.Bool("action-eligibility", false, "include optional machine-readable review action eligibility in negotiated output")
	nextTransition := flags.Bool("next-transition", false, "include the optional canonical native next transition in negotiated output")
	lineage := flags.String("lineage", "", "optional explicit lineage selector for negotiated target status")
	repositoryContextHandle := flags.String("repository-context", "", "opaque repository context START published for the lineage being resumed")
	projection := flags.String("projection", string(reviewtransaction.ProjectionWorkspace), "negotiated target projection: workspace or staged")
	baseRef := flags.String("base-ref", "", "optional negotiated immutable base-to-HEAD target")
	baseTree := flags.String("base-tree", "", "optional negotiated resolved immutable overlay base tree")
	committedOnly := flags.Bool("committed-only", false, "acknowledge that --base-ref selects committed-only review scope")
	workspaceOverlay := flags.Bool("workspace-overlay", false, "select a negotiated base-ref workspace overlay target")
	gate := flags.String("gate", string(reviewtransaction.GatePreCommit), "lifecycle gate for an approved receipt transition")
	recoverySuccessor := flags.String("recovery-successor-lineage", "", "authorized successor lineage for a recovery transition")
	recoveryReason := flags.String("recovery-reason", "", "authorized recovery reason")
	recoveryActor := flags.String("recovery-actor", "", "authorized recovery actor")
	recoveryAuthorization := flags.String("recovery-authorization", "", "exact authorized recovery binding")
	repairActor := flags.String("repair-actor", "", "authorized leaf authority disposition actor")
	repairReason := flags.String("repair-reason", "", "authorized leaf authority disposition reason")
	repairAuthorization := flags.String("repair-authorization", "", "exact leaf authority disposition authorization binding")
	untrackedScope := reviewSingleValueFlag{}
	intendedUntracked := reviewRepeatedPathFlag{}
	expectedUntrackedInventory := reviewSingleValueFlag{}
	intendedUntrackedSelection := flags.String("intended-untracked-selection", "", "provider-bound intended-untracked selection JSON; replay the submission's target and lineage selectors unchanged")
	flags.Var(&untrackedScope, "untracked-scope", "explicit untracked scope: exclude or select")
	flags.Var(&intendedUntracked, "intended-untracked", "repo-relative untracked path to include; repeat for each path")
	flags.Var(&expectedUntrackedInventory, "expected-untracked-inventory", "sha256 inventory digest from review status")
	requestContextSource := flags.String("request-context", "", "preflight review start --request-context: validate the request file without creating authority and render it into the fresh START next transition")
	escalateItem := flags.String("escalate-item", "", "preflight review start --escalate-item (1-6) and render it into the fresh START next transition")
	escalateReason := flags.String("escalate-reason", "", "preflight review start --escalate-reason and render it into the fresh START next transition")
	lensSelection := flags.String("lenses", "", "preflight review start --lenses; an exact reviewing recovery may resume its matching frozen selection")
	lensSelectionReason := flags.String("lenses-reason", "", "preflight review start --lenses-reason; a resumed recovery keeps its matching frozen reason")
	phaseTimings := flags.Bool("phase-timings", false, "emit opt-in native STATUS phase timing diagnostics")
	nonBlockingFindings := flags.Bool("non-blocking-findings", false, "include the optional non_blocking_findings (with claims) of a correction_required or escalated authority in negotiated output; requires --contract "+ReviewIntegrationContractV2)
	if err := parseReviewFlags(flags, args); err != nil {
		return err
	}
	if reviewtransaction.StatusPhaseTimingsFromContext(ctx) == nil && (*phaseTimings || reviewStatusPhaseTimingsEnvEnabled()) {
		timings := reviewtransaction.NewStatusPhaseTimings()
		ctx = reviewtransaction.WithStatusPhaseTimings(ctx, timings)
		defer emitReviewStatusPhaseTimings(timings)
	}
	if reviewHelpRequested(args) {
		return nil
	}
	if flags.NArg() != 0 {
		return reviewPreflightError(fmt.Errorf("unexpected review status argument %q", flags.Arg(0)))
	}
	if reviewFlagWasProvided(flags, "intended-untracked-selection") {
		if reviewIntendedUntrackedDeclared(untrackedScope, intendedUntracked, expectedUntrackedInventory) {
			// refusal:by-design operator-knowledge: only the caller can supply one intended-untracked selection representation.
			return reviewPreflightError(errors.New("--intended-untracked-selection is mutually exclusive with legacy untracked selection flags"))
		}
		var err error
		untrackedScope, intendedUntracked, expectedUntrackedInventory, err = decodeReviewIntendedUntrackedSelection(*intendedUntrackedSelection)
		if err != nil {
			return reviewPreflightError(err)
		}
	}
	committedOnlyProvided := reviewFlagWasProvided(flags, "committed-only")
	if *contract != "" {
		if err := validateReviewIntegrationContract(*contract); err != nil {
			return err
		}
		// rdd-risk-gated S17: the START options are validated before the
		// repository is touched, so a refused preflight writes nothing.
		startOptions, err := parseReviewStatusStartOptions(args, *nextTransition, *contract, *requestContextSource, *escalateItem, *escalateReason, *lensSelection, *lensSelectionReason)
		if err != nil {
			return reviewPreflightError(err)
		}
		var runtime model.AgentID
		// A declared runtime identity is validated exactly as before, so an
		// unsupported transport still stops here. An undeclared one is the
		// manual/non-agent compatibility path runReviewFacadeStart already
		// names: a read-only STATUS creates no authority, tier, budget, or
		// collection state, so it has no state to fail closed over, and the
		// documented route never declares an identity.
		if reviewRuntimeAgentCount(args) != 0 {
			if reviewRuntimeAgentCount(args) != 1 {
				// refusal:by-design world-action: an ambiguous runtime identity cannot safely select a review transport
				return reviewPreflightRefusal(reviewImmutableTransportUnsupportedReason, errors.New("negotiated lifecycle STATUS requires exactly one generated runtime identity"))
			}
			var runtimeErr error
			runtime, runtimeErr = reviewRuntimeWithImmutableTransport(*runtimeAgent)
			if runtimeErr != nil {
				return reviewPreflightRefusal(reviewImmutableTransportUnsupportedReason, runtimeErr)
			}
		}
		if !validReviewIntegrationGate(reviewtransaction.GateKind(*gate)) {
			return fmt.Errorf("unsupported review lifecycle gate %q", *gate)
		}
		selectedProjection := reviewtransaction.Projection(strings.TrimSpace(*projection))
		if selectedProjection != reviewtransaction.ProjectionWorkspace && selectedProjection != reviewtransaction.ProjectionStaged {
			return fmt.Errorf("unsupported review projection %q", *projection)
		}
		selectedBaseRef := strings.TrimSpace(*baseRef)
		selectedBaseTree := strings.TrimSpace(*baseTree)
		// Issue #3935: a selector combination STATUS cannot honor is the
		// caller's request to correct, so each refusal is typed invalid_request
		// with its cause; a bare error collapsed into the read-only catch-all
		// whose "retry" could never succeed.
		if *committedOnly && (selectedBaseRef == "" || *workspaceOverlay) {
			return reviewPreflightError(errors.New("review status --committed-only requires --base-ref without --workspace-overlay; rerun `lsh review status --base-ref <ref> --committed-only`"))
		}
		if selectedBaseRef != "" && committedOnlyProvided && !*committedOnly && !*workspaceOverlay {
			return reviewPreflightError(errors.New("review status --base-ref requires --committed-only; rerun `lsh review status --base-ref <ref> --committed-only`"))
		}
		stagedRecoveryOverlay := *workspaceOverlay && selectedProjection == reviewtransaction.ProjectionStaged
		if *workspaceOverlay && stagedRecoveryOverlay && (selectedBaseRef == "" || selectedBaseTree != "") {
			return reviewPreflightError(errors.New("review status --workspace-overlay --projection staged requires exactly --base-ref and no --base-tree; rerun `lsh review status --base-ref <ref> --workspace-overlay --projection staged`"))
		}
		if *workspaceOverlay && !stagedRecoveryOverlay &&
			((selectedBaseRef == "") == (selectedBaseTree == "") || selectedProjection != reviewtransaction.ProjectionWorkspace) {
			return reviewPreflightError(errors.New("review status --workspace-overlay requires exactly one of --base-ref or --base-tree with --projection workspace; rerun `lsh review status --base-ref <ref> --workspace-overlay`"))
		}
		if !*workspaceOverlay && selectedBaseTree != "" {
			return reviewPreflightError(errors.New("review status --base-tree requires --workspace-overlay; rerun `lsh review status --base-tree <tree> --workspace-overlay`"))
		}
		if selectedBaseTree != "" && !validReviewGitTree(selectedBaseTree) {
			return reviewPreflightError(errors.New("review status --base-tree requires an exact Git tree object ID; rerun `lsh review status --base-tree <tree> --workspace-overlay` with the frozen tree ID"))
		}
		root, err := reviewtransaction.PrepareReviewRepositoryRoot(ctx, *cwd)
		if err != nil {
			return fmt.Errorf("resolve negotiated review repository root: %w", err)
		}
		// STATUS accepts a nested selector, but every subsequent snapshot
		// operation must use the canonical worktree root it resolved. Leaving
		// the nested selector here would make fresh target freezing reject a
		// valid foreign repository before START can bind its lifecycle root.
		builder := reviewtransaction.SnapshotBuilder{Repo: root}
		requestedLineage := strings.TrimSpace(*lineage)
		requestedLineageOccupied := false
		if requestedLineage != "" {
			requestedLineageOccupied, err = reviewtransaction.ExactReviewLineageOccupied(ctx, root, requestedLineage)
			if err != nil {
				return fmt.Errorf("inspect negotiated START lineage occupancy: %w", err)
			}
			// #1997 residual: outside the negotiated START/continuation flow
			// (--next-transition), a plain contracted status query naming a
			// lineage that does not exist must fail closed, instead of
			// silently falling through to report the unrelated live current
			// target at exit 0. --next-transition legitimately names an
			// unoccupied lineage to start it fresh, so this check is scoped
			// to the plain query.
			//
			// R3 correction: existence is decided by the exact same
			// inventory predicate the uncontracted path uses
			// (InventoryAuthorityForLineage), not by occupancy.
			// requestedLineageOccupied only reports a live store directory;
			// occupancy and inventory presence can diverge (a lineage that
			// is approved-and-burned, abandoned, or invalidated may still
			// hold auditable inventory state after its live directory is
			// gone), and refusing those as nonexistent on this path while
			// the uncontracted path admits them would be two independently
			// maintained existence checks that can silently drift apart.
			if !*nextTransition && !requestedLineageOccupied {
				if _, inventoryErr := reviewtransaction.InventoryAuthorityForLineage(ctx, root, requestedLineage); inventoryErr != nil {
					return fmt.Errorf("inventory review authority: %w", inventoryErr)
				}
			}
		}
		intendedScope := reviewIntendedUntrackedScope{Intended: []string{}}
		hydratedIntendedScope := false
		// pendingApprovedTerminalTarget carries the exact frozen target kind
		// and base ref an approved-pending or correction-required lineage
		// resumed below, so a selectorless refresh can rebuild the same
		// committed-range projection instead of silently defaulting to
		// current-changes (gentle-pi#569, gentle-shell#2379).
		var pendingApprovedTerminalTarget *reviewtransaction.Snapshot
		// An empty selection is already frozen for the correction. Wait for
		// native STATUS to confirm that re-entry names that same target.
		var frozenEmptyCorrectionTarget *reviewtransaction.Snapshot
		var frozenCommittedEscalation *reviewtransaction.CompactRecord
		untrackedDeclared := reviewIntendedUntrackedDeclared(untrackedScope, intendedUntracked, expectedUntrackedInventory)
		committedRange := *committedOnly
		if selectedProjection == reviewtransaction.ProjectionStaged {
			if untrackedDeclared {
				return reviewPreflightError(errors.New("staged projection does not accept intended-untracked selection; remove those flags and rerun `lsh review status --projection staged`"))
			}
		} else {
			selectorless := !committedOnlyProvided && !reviewFlagWasProvided(flags, "base-ref") &&
				!reviewFlagWasProvided(flags, "workspace-overlay") && !reviewFlagWasProvided(flags, "projection")
			if requestedLineageOccupied && (!untrackedDeclared || selectorless) {
				store, storeErr := reviewtransaction.CompactAuthoritativeStore(ctx, root, requestedLineage)
				if storeErr != nil {
					return fmt.Errorf("open explicit review lineage: %w", storeErr)
				}
				record, loadErr := store.LoadContext(ctx)
				if loadErr == nil && selectorless && record.State.InitialSnapshot.Kind == reviewtransaction.TargetBaseDiff {
					if escalation := record.State.EscalationEvidence(); escalation != nil && escalation.Cause == reviewRejectedValidatorCause {
						// Re-enter the original committed range, not the validator's fix diff.
						// STATUS still assesses live HEAD against the rejected candidate.
						selectedBaseRef, committedRange = record.State.InitialSnapshot.BaseTree, true
					}
				}
				if loadErr == nil && !untrackedDeclared {
					_, pendingApproval := reviewtransaction.PendingApprovedCompactAcknowledgement(record)
					resumeCorrectionUntracked := false
					declaredUntracked := record.State.InitialSnapshot.IntendedUntracked
					if record.State.State == reviewtransaction.StateCorrectionRequired && len(declaredUntracked) == 0 {
						frozenEmptyCorrectionTarget = &record.State.CurrentSnapshot
						// A selectorless committed-range re-entry first needs its
						// frozen base tree to rebuild the correct projection.
						resumeCorrectionUntracked = frozenEmptyCorrectionTarget.Kind == reviewtransaction.TargetBaseDiff &&
							selectedBaseRef == "" && !*workspaceOverlay
					} else if record.State.State == reviewtransaction.StateCorrectionRequired && len(declaredUntracked) != 0 {
						// Nonempty selections still require every frozen path to remain eligible.
						inventory, _, inventoryErr := builder.IntendedUntrackedInventory(ctx)
						if inventoryErr != nil {
							return reviewPreflightError(inventoryErr)
						}
						resumeCorrectionUntracked = reviewUntrackedInventoryContainsSelection(inventory, declaredUntracked)
					} else if record.State.State == reviewtransaction.StateEscalated && committedRange &&
						record.State.InitialSnapshot.Kind == reviewtransaction.TargetBaseDiff && len(declaredUntracked) == 0 {
						// Wait for native STATUS to confirm that this selector still
						// reaches the rejected candidate's terminal stop.
						frozenCommittedEscalation = &record
					}
					if pendingApproval || resumeCorrectionUntracked {
						intendedScope = reviewIntendedUntrackedScope{
							Intended: append([]string{}, declaredUntracked...), Declared: true,
						}
						hydratedIntendedScope = true
						terminal := record.State.CurrentSnapshot
						pendingApprovedTerminalTarget = &terminal
					}
				} else if reviewtransaction.IsCompactAuthorityOperationalFailure(loadErr) {
					return fmt.Errorf("load explicit review lineage: %w", loadErr)
				}
			}
			if !intendedScope.Declared {
				intendedScope, err = reviewIntendedUntrackedScopeForTarget(ctx, builder, untrackedScope, intendedUntracked, expectedUntrackedInventory)
				if err != nil {
					return reviewPreflightError(err)
				}
			}
		}
		target := reviewtransaction.Target{Kind: reviewtransaction.TargetCurrentChanges, Projection: selectedProjection, IntendedUntracked: []string{}}
		if selectedBaseRef != "" {
			target.Kind, target.BaseRef = reviewtransaction.TargetBaseDiff, selectedBaseRef
		}
		if *workspaceOverlay {
			target.Kind = reviewtransaction.TargetBaseWorkspaceOverlay
			if selectedBaseTree != "" {
				target.BaseRef = selectedBaseTree
			}
		}
		// Issue gentle-pi#569: a caller-authorized committed-range approval
		// (base-diff, committed-only) must survive a selectorless STATUS
		// refresh performed only to reach `review.acknowledge-approved`; the
		// same holds for a committed-range correction_required lineage
		// re-entered without a selector (gentle-shell#2379). The
		// caller supplied no --base-ref/--committed-only/--workspace-overlay
		// of its own, so nothing above already claimed this target; without
		// this, the default current-changes target above projects an empty
		// diff on the clean approved worktree and the acknowledgement
		// continuation is never offered. The subsequent status assessment
		// re-derives the live snapshot from this exact target and compares
		// its identity against the frozen one, so a worktree that actually
		// drifted since approval still fails closed instead of being forced
		// current.
		if pendingApprovedTerminalTarget != nil && selectedBaseRef == "" && !*workspaceOverlay &&
			pendingApprovedTerminalTarget.Kind == reviewtransaction.TargetBaseDiff {
			target.Kind, target.BaseRef = reviewtransaction.TargetBaseDiff, pendingApprovedTerminalTarget.BaseTree
		}
		target.IntendedUntracked = intendedScope.Intended
		var prePR *reviewtransaction.PrePRRequest
		prePRRepresentable := true
		if reviewtransaction.GateKind(*gate) == reviewtransaction.GatePrePR {
			prePRTarget := target
			target, prePR, err = reviewtransaction.BuildPrePRTarget(ctx, root, selectedBaseRef, "", intendedScope.Intended)
			if err != nil {
				var resolutionErr *reviewtransaction.GateTargetResolutionError
				if !errors.As(err, &resolutionErr) {
					return fmt.Errorf("resolve negotiated pre-PR target: %w", err)
				}
				target = prePRTarget
				prePRRepresentable = false
			}
		}
		selector := &reviewTransitionSelector{
			Kind: target.Kind, Projection: selectedProjection, BaseRef: selectedBaseRef,
			BaseTree: selectedBaseTree, WorkspaceOverlay: *workspaceOverlay, PrePRRepresentable: prePRRepresentable,
		}
		var native reviewtransaction.TargetStatusResult
		var liveSnapshot reviewtransaction.Snapshot
		derivedBaseRef := ""
		// passiveDeltaIdentity names the fresh target whose START was withheld
		// because it only adds passive content to an acknowledged candidate.
		passiveDeltaIdentity := ""
		// boundaryReachesHead marks the #5638 outcome where every commit since
		// the acknowledged boundary was empty: nothing unreviewed remains, and
		// the fresh offer becomes the acknowledged_boundary_reaches_head stop.
		boundaryReachesHead := false
		// Issue #3932: a continuation START issued carries the opaque
		// repository context, so it is a resume of an existing lineage, never
		// a pre-named fresh START. A process cwd that does not hold that
		// lineage fails closed instead of preflighting a fresh target there.
		if requestedContext := strings.TrimSpace(*repositoryContextHandle); requestedContext != "" {
			if requestedLineage == "" || !*nextTransition || reviewtransaction.ValidateReviewRepositoryContextHandle(requestedContext) != nil {
				return reviewPreflightError(errors.New("review status --repository-context is only valid with --next-transition and the --lineage START issued it for; rerun the exact continuation `lsh review status --contract lsh.review-integration/v2 --next-transition --lineage <lineage> --repository-context <handle>` START returned"))
			}
			if !requestedLineageOccupied {
				return reviewPreflightError(fmt.Errorf("review lineage %q is not held by repository %s; rerun the same command from the repository that owns the lineage, or name it: `lsh review status --cwd <repository> --contract %s --next-transition --lineage %s --repository-context %s`", requestedLineage, root, *contract, requestedLineage, requestedContext))
			}
			// Issue #4023: the authority store above is scoped to the Git
			// common dir, so a linked worktree of the same repository also
			// reports the lineage occupied. Occupancy alone is not proof this
			// process cwd is the worktree that froze it, so a mismatch must
			// fail closed the same way the #3932 guard above does instead of
			// letting the occupied branch evaluate the wrong working tree as
			// a fresh target for someone else's lineage.
			foreignWorktree, err := reviewtransaction.ExactReviewLineageForeignWorktree(ctx, root, requestedLineage)
			if err != nil {
				return fmt.Errorf("inspect negotiated START lineage worktree binding: %w", err)
			}
			if foreignWorktree {
				return reviewPreflightError(fmt.Errorf("review lineage %q is held by a different worktree of repository %s (expected worktree %s); rerun the same command from the worktree that started the lineage, or name it: `lsh review status --cwd <repository> --contract %s --next-transition --lineage %s --repository-context %s`", requestedLineage, root, reviewDefectReportRedactionMarker, *contract, requestedLineage, requestedContext))
			}
		}
		if *nextTransition && (requestedLineage == "" || !requestedLineageOccupied) {
			// A free exact selector starts independently. Freeze its target without
			// consulting sibling authority; START then creates or replays only this
			// explicitly rendered lineage.
			liveSnapshot, err = builder.BuildStoredSnapshot(ctx, target)
			if err != nil {
				return fmt.Errorf("freeze negotiated fresh review target: %w", err)
			}
			// Resolve the effective candidate before acknowledgement discovery or
			// consumption lookup, so STATUS and START share one identity.
			if requestedLineage == "" && selectedBaseRef == "" && !*workspaceOverlay {
				if derived, derivedTarget, outcome := reviewDerivedCommittedRangeSnapshot(ctx, root, builder, liveSnapshot, target); outcome != derivedRangeNone {
					if outcome == derivedRangeCandidate {
						liveSnapshot, target = derived, derivedTarget
						derivedBaseRef = derivedTarget.BaseRef
						selector = &reviewTransitionSelector{Kind: target.Kind, Projection: liveSnapshot.Projection, BaseRef: derivedBaseRef, PrePRRepresentable: true}
					}
					if outcome == derivedRangeBoundaryReachesHead {
						// Issue #5638: nothing unreviewed remains between the
						// acknowledged boundary and HEAD. The guards below still
						// evaluate the full-range candidate truthfully; only the
						// final fresh offer becomes the boundary stop.
						boundaryReachesHead = true
					}
				}
			}
			// An existing continuation in the exact derived START slot takes
			// precedence over a fresh START. Do not look at unrelated lineages.
			var continuing reviewtransaction.CompactRecord
			if requestedLineage == "" {
				continuing, err = reviewStatusContinuationAuthority(ctx, root, liveSnapshot.Identity, *contract)
				if err != nil {
					return fmt.Errorf("load pending acknowledgement for negotiated review target: %w", err)
				}
			}
			if continuing.State.LineageID != "" {
				native, liveSnapshot, err = reviewtransaction.AssessTargetStatusWithSnapshot(ctx, root, reviewtransaction.TargetStatusRequest{
					Target: target, LineageID: continuing.State.LineageID, PrePR: prePR,
				})
				if err != nil {
					return fmt.Errorf("assess negotiated review target: %w", err)
				}
				// Replaying the selector STATUS can carry exactly the lens
				// options recovery inherited. They are already frozen, not new
				// START options to apply. Leave nonmatching options to the guard.
				if selection := startOptions.LensSelection; selection != nil && continuing.State.Recovery != nil &&
					native.State == reviewtransaction.StateReviewing && native.Revision == continuing.Revision &&
					liveSnapshot.Identity == continuing.State.InitialSnapshot.Identity &&
					selection.Reason == continuing.State.LensSelectionReason && slices.Equal(selection.Lenses, continuing.State.SelectedLenses) {
					startOptions.LensSelection = nil
				}
			} else {
				native = reviewFreshAtomicTargetStatus(target, liveSnapshot)
				// A lineage already holding this exact START is live authority.
				startOccupied := false
				if requestedLineage == "" {
					// Only the lineage derived for this exact frozen START can block
					// it. Avoid selectorless authority scans (and HEAD ancestry reads)
					// for unrelated fresh targets, including unborn repositories.
					startLineage, lineageErr := reviewAtomicStartLineage(ctx, root, liveSnapshot.Identity)
					if lineageErr != nil {
						return fmt.Errorf("derive negotiated START lineage: %w", lineageErr)
					}
					occupied, occupancyErr := reviewtransaction.ExactReviewLineageOccupied(ctx, root, startLineage)
					if occupancyErr != nil {
						return fmt.Errorf("inspect negotiated START lineage occupancy: %w", occupancyErr)
					}
					startOccupied = occupied
					if occupied {
						assessed, _, assessErr := reviewtransaction.AssessTargetStatusWithSnapshot(ctx, root, reviewtransaction.TargetStatusRequest{Target: target, LineageID: startLineage, PrePR: prePR})
						if assessErr != nil {
							return fmt.Errorf("assess terminal review target: %w", assessErr)
						}
						if assessed.Applicability == reviewtransaction.TargetApplicabilityCurrent &&
							assessed.State == reviewtransaction.StateEscalated && assessed.Action == reviewtransaction.TargetStatusActionStop {
							native = assessed
						}
					}
				}
				consumed, consumptionErr := reviewtransaction.CompactTargetConsumed(ctx, root, liveSnapshot.Identity)
				if consumptionErr != nil {
					return fmt.Errorf("read terminal consumption evidence: %w", consumptionErr)
				}
				if consumed {
					native.Action, native.Replayability = reviewtransaction.TargetStatusActionStop, reviewtransaction.ReplayabilityNotReplayable
				} else if requestedLineage == "" && !startOccupied && native.Action == reviewtransaction.TargetStatusActionStart {
					// #4739: a committed range that only adds passive content to
					// an approved, acknowledged candidate has nothing new to
					// review. This only withholds a fresh offer: it grants no
					// authority, never hides a lineage already holding this
					// START, and any lookup failure keeps the offer.
					if passive, passiveErr := reviewtransaction.AcknowledgedPassivePredecessor(ctx, root, liveSnapshot); passiveErr == nil && passive {
						native.Action, native.Replayability = reviewtransaction.TargetStatusActionStop, reviewtransaction.ReplayabilityNotReplayable
						passiveDeltaIdentity = liveSnapshot.Identity
					} else if passiveErr == nil && boundaryReachesHead {
						// Issue #5638: the acknowledged boundary reaches HEAD --
						// every commit since it was empty, so nothing unreviewed
						// remains. Same withholding contract as the passive
						// sibling: no authority, live lineages stay visible, and
						// any earlier failure kept the offer.
						native.Action, native.Replayability = reviewtransaction.TargetStatusActionStop, reviewtransaction.ReplayabilityNotReplayable
					}
				}
			}
		} else {
			native, liveSnapshot, err = reviewtransaction.AssessTargetStatusWithSnapshot(ctx, root, reviewtransaction.TargetStatusRequest{
				Target: target, LineageID: *lineage, PrePR: prePR,
			})
			if err != nil {
				return fmt.Errorf("assess negotiated review target: %w", err)
			}
		}
		if selectedBaseTree != "" && native.Projection.BaseTree != selectedBaseTree {
			return errors.New("--base-tree does not identify an exact Git tree object")
		}
		if hydratedIntendedScope && (native.Applicability != reviewtransaction.TargetApplicabilityCurrent || native.LineageID != requestedLineage) {
			intendedScope, err = reviewIntendedUntrackedScopeForTarget(ctx, builder, untrackedScope, intendedUntracked, expectedUntrackedInventory)
			if err != nil {
				return reviewPreflightError(err)
			}
			target.IntendedUntracked = intendedScope.Intended
			native, liveSnapshot, err = reviewtransaction.AssessTargetStatusWithSnapshot(ctx, root, reviewtransaction.TargetStatusRequest{
				Target: target, LineageID: *lineage, PrePR: prePR,
			})
			if err != nil {
				return fmt.Errorf("reassess negotiated review target: %w", err)
			}
		}
		// For the same bound correction, the frozen empty selection is the
		// decision, not a missing live declaration (#6058, #6225).
		var frozenEmptyTarget *reviewtransaction.Snapshot
		if native.State == reviewtransaction.StateCorrectionRequired {
			frozenEmptyTarget = frozenEmptyCorrectionTarget
		} else if frozenCommittedEscalation != nil && intendedScope.NeedsSelection &&
			native.State == reviewtransaction.StateEscalated && native.Revision == frozenCommittedEscalation.Revision &&
			native.Escalation != nil && native.Escalation.Cause == reviewRejectedValidatorCause &&
			liveSnapshot.CandidateTree == frozenCommittedEscalation.State.CurrentSnapshot.CandidateTree {
			// The rejected snapshot is the fix diff: its tree identifies the
			// rejected candidate, but only the initial snapshot names the range.
			frozenEmptyTarget = &frozenCommittedEscalation.State.InitialSnapshot
		}
		// guard:population committed-correction-frozen-exclusion too-loose: only a current, stop-routed target of the bound lineage with the same kind, base, projection, and empty selection can reuse the exclusion. Validator rejection still requires the exact committed candidate above; recovery does not inherit the exclusion.
		if frozenEmptyTarget != nil && !intendedScope.Declared &&
			native.Applicability == reviewtransaction.TargetApplicabilityCurrent &&
			native.LineageID == requestedLineage && native.Action == reviewtransaction.TargetStatusActionStop &&
			native.Projection.Kind == frozenEmptyTarget.Kind &&
			native.Projection.BaseTree == frozenEmptyTarget.BaseTree &&
			native.Projection.Projection == frozenEmptyTarget.Projection &&
			len(native.Projection.IntendedUntracked) == 0 {
			intendedScope.Declared = true
			intendedScope.NeedsSelection = false
		}
		result := newReviewTargetStatusResultForContract(native, *contract)
		if *nonBlockingFindings {
			if result.NonBlockingFindings, err = reviewStatusNonBlockingFindings(ctx, root, native); err != nil {
				return err
			}
		}
		result.intendedUntracked = intendedScope
		result.committedRangeBaseRef = derivedBaseRef
		result.startOptions = startOptions
		result.passiveDeltaAfterAcknowledgement = passiveDeltaIdentity != "" && native.TargetIdentity == passiveDeltaIdentity &&
			native.Action == reviewtransaction.TargetStatusActionStop
		result.acknowledgedBoundaryReachesHead = boundaryReachesHead &&
			native.Action == reviewtransaction.TargetStatusActionStop
		// Issue #4040: publish the digest once, here, before every path that
		// could suppress it — the compact-reviewing replacement immediately
		// below (which deliberately zeros Digest for the #1972 fail-closed
		// recover read; do NOT touch that), newReviewNextTransition, and the
		// review_disabled guard. Ordering does the work, not a new condition.
		// `intendedUntrackedInventoryDigest` hashes a domain tag even for an
		// empty population, so this is always non-empty for a projection
		// that inspects untracked files; the staged branch above never
		// resolves intendedScope through intendedUntrackedScopeForTarget, so
		// its Digest stays the zero value and `omitempty` drops the key.
		result.EligibleUntrackedInventory = intendedScope.Digest
		// Explicit reviewing resume keeps the immutable scope that the reviewer
		// artifacts bind, rather than asking live workspace drift to select one.
		// The same holds when the live target still equals the frozen one: an
		// exclude declaration froze no intended path, so it is indistinguishable
		// from an undeclared scope and STATUS used to ask for it again on every
		// re-entry (#3120). The reviewing authority already holds that decision.
		if native.Decision.FrozenReviewing ||
			native.Applicability == reviewtransaction.TargetApplicabilityCurrent && native.State == reviewtransaction.StateReviewing &&
				native.AuthorityVersion == reviewtransaction.AuthorityVersionCompact && !intendedScope.Declared {
			intendedScope = reviewIntendedUntrackedScope{
				Intended: append([]string{}, native.Projection.IntendedUntracked...), Declared: true,
			}
			result.intendedUntracked = intendedScope
		}
		// STATUS renders the core's executable decision, never the raw spelling
		// the CLI parsed.
		selector.Kind, selector.Projection = result.decision.Selector.Kind, result.decision.Selector.Projection
		if result.decision.Selector.BaseRef != "" {
			selector.BaseRef = result.decision.Selector.BaseRef
		} else if native.Projection.Kind == reviewtransaction.TargetBaseDiff {
			selector.BaseRef = native.Projection.BaseTree
		}
		selector.WorkspaceOverlay = result.decision.Selector.Kind == reviewtransaction.TargetBaseWorkspaceOverlay
		selector.Recovery = result.decision.RecoverySelector
		selector.SelectorFreeAccountingOnlyRecovery = result.decision.SelectorFreeAccountingOnlyRecovery
		if *actionEligibility || *nextTransition {
			mode, modeErr := reviewModeStatus(ctx, root)
			if modeErr != nil {
				return modeErr
			}
			result.repositoryRoot, result.rddMode, result.rddModeResolved = root, mode, true
		}
		if native.Applicability == reviewtransaction.TargetApplicabilityCorrupted &&
			native.Action == reviewtransaction.TargetStatusActionRepairAuthority {
			repair, repairErr := reviewtransaction.AssessAuthorityRepairAtRepositoryRoot(ctx, root)
			if repairErr != nil {
				return fmt.Errorf("assess classified authority repair: %w", repairErr)
			}
			result.Repair = repair
			// Wave 6 (rdd-closure-disposition-execution / "Reachable Through
			// the Negotiated Transition Route"): mirrors `review repair
			// --preflight`'s own read-only prediction (review_repair.go) —
			// actor/reason stay empty so nothing maintainer-specific is ever
			// derived here, and a derivation refusal is never propagated (no
			// eligible edge this round is not a status-assembly error).
			if plan, planErr := reviewtransaction.DeriveAuthorityDispositionPlanAtRepo(ctx, root, "", ""); planErr == nil && reviewtransaction.AdmitAuthorityDispositionClosure(plan) == nil {
				result.Disposition = &ReviewRepairDispositionProviderInputs{
					PlanDigest: plan.PlanDigest, AuthorityInventoryRevision: plan.AuthorityInventoryRevision,
					SeedLineageID: plan.SeedSet[0], SeedExpectedRevision: plan.ExpectedRevisions[plan.SeedSet[0]],
				}
			}
		}
		if *actionEligibility {
			result.Eligibility = newReviewActionEligibility(result)
		}
		var compactAuthority *reviewStatusCompactAuthority
		if *nextTransition {
			artifacts := []ReviewTransitionArtifact{}
			repositoryContext := ""
			var captureContext *reviewCaptureContext
			var acknowledgement *reviewtransaction.ApprovedCompactAcknowledgement
			var validationRequest *reviewtransaction.TargetedValidationRequest
			var correctionRequest *reviewtransaction.CorrectionPlanRequest
			providerRole := reviewProviderRole("")
			capturedProviderTargetedValidator := false
			capturedProviderTargetedValidatorInconclusive := false
			correctionForecasted := false
			lensContextBudgetExceeded := false
			correctionContextBudgetExceeded := false
			var correctionReleaseEligibility *reviewtransaction.CompactAbandonEligibility
			var unachievableLensAttempts []reviewtransaction.CompactUnachievableLensAttempt
			var artifactErr error
			if native.Applicability == reviewtransaction.TargetApplicabilityCurrent && native.AuthorityVersion == reviewtransaction.AuthorityVersionCompact {
				store, storeErr := reviewtransaction.CompactAuthoritativeStore(ctx, root, native.LineageID)
				if storeErr != nil {
					artifactErr = storeErr
				} else {
					record, loadErr := store.LoadContext(ctx)
					if loadErr != nil {
						artifactErr = loadErr
					} else {
						compactAuthority = &reviewStatusCompactAuthority{
							OriginalChangedLines:   record.State.OriginalChangedLines,
							CorrectionBudget:       record.State.CorrectionBudget,
							CorrectionBudgetPolicy: record.State.CorrectionBudgetPolicy,
						}
						if selector.SelectorFreeAccountingOnlyRecovery && record.State.FrozenPolicyContent == nil {
							return reviewRecoveryStatusRefusal("accounting-only recovery has no frozen policy content")
						}
						if result.Authority != nil {
							result.Authority.CapturePhaseRevision = record.State.CapturePhaseRevision
						}
						if _, viewErr := record.State.CompactReviewView(); viewErr != nil {
							artifactErr = fmt.Errorf("derive compact STATUS semantics from admitted authority: %w", viewErr)
						}
						if pending, present := reviewtransaction.PendingApprovedCompactAcknowledgement(record); present {
							acknowledgement = &pending
						}
						correctionForecasted = record.State.State == reviewtransaction.StateCorrectionRequired && record.State.ProposedCorrectionLines != nil
						if artifactErr == nil && record.State.State == reviewtransaction.StateCorrectionRequired && !record.State.CorrectionAttemptConsumed() {
							request, requestErr := reviewtransaction.BuildCorrectionPlanRequest(record.State, record.State.CapturePhaseRevision)
							if requestErr != nil {
								artifactErr = requestErr
								if errors.Is(requestErr, reviewtransaction.ErrCorrectionPlanRequestUnbuildable) {
									if eligibility, err := reviewtransaction.InspectCompactPristineAbandonment(ctx, root, native.LineageID); err == nil {
										correctionReleaseEligibility = &eligibility
									}
								}
							} else {
								correctionRequest = &request
							}
						}
						// Native already routed a recovery-bound target away from
						// validation, so no validation request is built for it: the
						// envelope binds its repository context to the one transition
						// it emits, never to a validation it does not offer (#3961).
						if artifactErr == nil && correctionForecasted && native.Action != reviewtransaction.TargetStatusActionRecover {
							request, requestErr := reviewtransaction.BuildTargetedValidationRequestFromSnapshot(ctx, root, record.State, record.State.CapturePhaseRevision, liveSnapshot)
							if requestErr != nil {
								artifactErr = requestErr
							} else {
								validationRequest = &request
								result.ValidationRequest = validationRequest
								// The correction-stage sibling of the lens probe
								// below (:1287): the validator request STATUS just
								// built is not what the validator is finally handed
								// -- that assembly adds the corrected snapshot's
								// materialized evidence and the unbounded finding
								// text -- so only assembling it for real answers
								// whether this offer can be satisfied (#4680).
								correctionContextBudgetExceeded = reviewCorrectionContextBudgetExhausted(ctx, root, record.State, record.State.CapturePhaseRevision)
								if correctionContextBudgetExceeded {
									// Read-only, lock-free and written nowhere:
									// the same prediction the capture-time
									// narration renders, taken here so the stop
									// can carry the concrete release (#4680).
									if eligibility, inspectErr := reviewtransaction.InspectCompactPristineAbandonment(ctx, root, record.State.LineageID); inspectErr == nil {
										correctionReleaseEligibility = &eligibility
									}
								}
							}
						}
						if artifactErr == nil && (record.State.State == reviewtransaction.StateCorrectionRequired || record.State.State == reviewtransaction.StateValidating) {
							contextTarget := record.State.CurrentSnapshot.Identity
							if validationRequest != nil {
								contextTarget = validationRequest.CorrectionTargetIdentity
								repositoryContext, artifactErr = reviewtransaction.DeriveReviewRepositoryContextHandle(ctx, root, reviewtransaction.ReviewRepositoryContextBinding{
									LineageID: record.State.LineageID, TargetIdentity: contextTarget, Revision: record.State.CapturePhaseRevision,
								})
							} else {
								repositoryContext, artifactErr = reviewtransaction.DeriveReviewRepositoryContextHandle(ctx, root, reviewtransaction.ReviewRepositoryContextBinding{
									LineageID: record.State.LineageID, TargetIdentity: contextTarget, Revision: record.State.CapturePhaseRevision,
								})
							}
							if artifactErr == nil {
								result.RepositoryContext = &ReviewRepositoryContextReference{
									Capability: reviewtransaction.ReviewRepositoryContextCapability, Handle: repositoryContext,
									Revision: record.State.CapturePhaseRevision, TargetIdentity: contextTarget,
								}
							}
						}
						if artifactErr == nil && record.State.State == reviewtransaction.StateReviewing {
							unachievableLensAttempts = record.State.UnachievableLensAttempts
							artifacts, artifactErr = discoverCapturedReviewerArtifacts(ctx, root, store.Dir, record.State, record.State.CapturePhaseRevision)
							if artifactErr == nil && len(artifacts) != len(record.State.SelectedLenses) {
								// Only the probe's deterministic verdict stops STATUS: an unproven
								// probe says nothing about artifacts that just verified, so it must
								// never become a terminal captured-artifact failure (issue #3367).
								lensContextBudgetExceeded = reviewLensContextStatusBudgetExhausted(ctx, root, record.State, record.State.CapturePhaseRevision, runtime)
							}
							if artifactErr == nil && !lensContextBudgetExceeded {
								repositoryContext, artifactErr = reviewtransaction.DeriveReviewRepositoryContextHandle(ctx, root, reviewtransaction.ReviewRepositoryContextBinding{
									LineageID: record.State.LineageID, TargetIdentity: record.State.InitialSnapshot.Identity, Revision: record.State.CapturePhaseRevision,
								})
								if artifactErr == nil {
									result.RepositoryContext = &ReviewRepositoryContextReference{
										Capability: reviewtransaction.ReviewRepositoryContextCapability, Handle: repositoryContext,
										Revision: record.State.CapturePhaseRevision, TargetIdentity: record.State.InitialSnapshot.Identity,
									}
								}
							}
							if artifactErr == nil && !lensContextBudgetExceeded {
								contextBuilder := reviewtransaction.SnapshotBuilder{Repo: root}
								frozen, frozenErr := contextBuilder.FrozenCandidateContext(ctx, record.State.InitialSnapshot)
								if frozenErr != nil {
									artifactErr = frozenErr
								} else {
									captureContext, artifactErr = newReviewCaptureContext(record.State, record.State.CapturePhaseRevision, frozen)
									if artifactErr == nil && result.Frozen != nil {
										digest, digestErr := frozenManifestDigestForProjection(frozen.ChangedPathManifest, result.Projection.Paths)
										artifactErr = digestErr
										result.Frozen.ChangedPathManifestSHA256 = digest
									}
								}
							}
						}
						if artifactErr == nil && record.State.State != reviewtransaction.StateReviewing {
							artifacts, artifactErr = discoverCapturedReviewerArtifacts(ctx, root, store.Dir, record.State, record.State.CapturePhaseRevision)
						}
						if artifactErr == nil {
							if runtime == "" && record.State.RuntimeAgent != "" {
								// The lineage froze its runtime at START, so a STATUS
								// that omits --agent still binds every lens, refuter,
								// and validator slot to the runtime driving it: the
								// frozen one (#3805, #4808). A record without the field keeps
								// the manual route.
								recorded, recordedErr := reviewRuntimeWithImmutableTransport(string(reviewEffectiveRuntime("", record.State.RuntimeAgent)))
								if recordedErr == nil {
									runtime = recorded
								}
							}
							providerRoleHost := reviewProviderCaptureRuntime(runtime)
							if providerRoleHost && record.State.State == reviewtransaction.StateReviewing && len(artifacts) == len(record.State.SelectedLenses) {
								_, readErr := readCapturedProviderRefuterResult(ctx, root, store.Dir, record.State, record.State.CapturePhaseRevision)
								switch {
								case readErr == nil:
								case errors.Is(readErr, errReviewProviderRefuterResultNotCaptured):
									providerRole = reviewerprovider.RoleRefuter
								case errors.Is(readErr, errReviewProviderRefuterNotRequired):
								default:
									artifactErr = readErr
								}
							}
							if validationRequest != nil {
								_, readErr := readCapturedProviderTargetedValidatorResult(ctx, root, store.Dir, record.State, record.State.CapturePhaseRevision)
								switch {
								case readErr == nil:
									capturedProviderTargetedValidator = true
								case errors.Is(readErr, errReviewProviderTargetedValidatorResultNotCaptured):
									// When no current slot exists, a compiled provider
									// runtime receives the Go-issued task that can fill
									// one; a readable occupied slot is provider-generic.
									if providerRoleHost {
										providerRole = reviewerprovider.RoleTargetedValidator
									}
								case errors.Is(readErr, errReviewTargetedValidationInconclusive):
									// A host-mediated runtime must never be handed the
									// generic "author the validation yourself" form: only
									// Go may run its validator. It gets the same Go-issued
									// role task an unoccupied slot gets, and the capture
									// vacates the non-verdict occupant before publishing.
									if providerRoleHost {
										providerRole = reviewerprovider.RoleTargetedValidator
									}
									// A captured result whose evidence reports the
									// frozen trees could not be inspected is not a
									// verdict and not corruption: the bytes are exactly
									// what the provider produced, no state transitioned,
									// and the correction attempt was never consumed.
									// Its continuation is the opposite of an
									// unverifiable slot's -- restore validator access
									// and run the same validation again -- so it must
									// not be routed as unverifiable evidence (#3378).
									capturedProviderTargetedValidatorInconclusive = true
								default:
									// An unreadable or inadmissible captured slot is
									// unverifiable evidence, never silent continuation.
									artifactErr = readErr
								}
							}
						}
					}
				}
			}
			startLineage := strings.TrimSpace(*lineage)
			startTargetIdentity := native.TargetIdentity
			if native.Action == reviewtransaction.TargetStatusActionStart {
				startLineage, err = reviewStatusStartLineage(ctx, root, startTargetIdentity, *lineage, *recoverySuccessor)
				if err != nil {
					return fmt.Errorf("select STATUS atomic START lineage: %w", err)
				}
			}
			if lensContextBudgetExceeded || correctionContextBudgetExceeded {
				result.Action = reviewtransaction.TargetStatusActionStop
				result.Replayability = reviewtransaction.ReplayabilityManualActionRequired
				if *actionEligibility {
					result.Eligibility = newReviewActionEligibility(result)
				}
			}
			input := reviewNextTransitionInput{Gate: reviewtransaction.GateKind(*gate), Successor: *recoverySuccessor, Reason: *recoveryReason, Actor: *recoveryActor, Authorization: *recoveryAuthorization, RepairActor: *repairActor, RepairReason: *repairReason, RepairAuthorization: *repairAuthorization, StartLineage: startLineage, RuntimeAgent: runtime, ProviderRole: providerRole, CapturedProviderTargetedValidator: capturedProviderTargetedValidator, CapturedProviderTargetedValidatorInconclusive: capturedProviderTargetedValidatorInconclusive, Contract: *contract, RepositoryContext: repositoryContext, Acknowledgement: acknowledgement, ValidationRequest: validationRequest, CorrectionRequest: correctionRequest, CorrectionForecasted: correctionForecasted, CaptureContext: captureContext, Selector: selector, IntendedUntracked: intendedScope, RDDMode: result.rddMode, RDDModeResolved: result.rddModeResolved, LensContextBudgetExceeded: lensContextBudgetExceeded, CorrectionContextBudgetExceeded: correctionContextBudgetExceeded, CorrectionReleaseEligibility: correctionReleaseEligibility, UnachievableLensAttempts: unachievableLensAttempts}
			var transition ReviewNextTransition
			input.RecoveryInputsProvided = reviewFlagWasProvided(flags, "recovery-authorization") || reviewFlagWasProvided(flags, "recovery-actor") || reviewFlagWasProvided(flags, "recovery-reason")
			transition = newReviewNextTransition(result, native.SelectedLenses, artifacts, artifactErr, input)
			// Resolve only a natively legal, representable recovery. Collection
			// and stop routes for missing target selectors keep their precedence.
			if native.Action == reviewtransaction.TargetStatusActionRecover &&
				(transition.ReasonCode == "recovery_authorization_required" || transition.Execute != nil && transition.Execute.Operation == "review.recover") {
				binding := ReviewTransitionBinding{LineageID: native.LineageID, Revision: native.Revision, TargetIdentity: result.TargetIdentity}
				if input.RecoveryInputsProvided && !input.recoveryAuthorized(binding) {
					return reviewRecoveryStatusRefusal("explicit recovery authorization requires the complete exact successor, actor, reason, and authorization binding")
				}
				input.Successor, err = reviewStatusRecoverySuccessor(ctx, root, binding, input.Successor)
				if err != nil {
					return err
				}
				transition = newReviewNextTransition(result, native.SelectedLenses, artifacts, artifactErr, input)
			}
			result.NextTransition = &transition
			if reviewTransitionValidationRequest(&transition) == nil {
				result.ValidationRequest = nil
			}
			// A negotiated invocation is the machine surface end to end: the
			// stdout JSON envelope carries every routing fact (kind,
			// reason_code, forecast), and a successful operation writes zero
			// bytes to stderr. gentle-pi fails closed (UNEXPECTED_STDERR) on
			// any stderr a successful native process writes, so the Tier C
			// stop narration that used to print here was removed rather than
			// allowlisted downstream. The registered Tier C statements remain
			// in review_narration.go as the human-surface vocabulary source.
		}
		// The current status schema is emitted unconditionally for contract v2:
		// newReviewTargetStatusResultForContract already resolved
		// result.Schema from the ReviewIntegrationStatusSchema alias, so no
		// per-request bump is needed here anymore.
		if intendedScope.NeedsSelection &&
			(result.NextTransition == nil || result.NextTransition.Kind != reviewNextTransitionStop || result.NextTransition.ReasonCode != "review_disabled") {
			transition := reviewIntendedUntrackedCollection(result, intendedScope, runtime, requestedLineage)
			result.NextTransition = &transition
		}
		result.Action = reviewRootActionForTransition(result.Action, result.NextTransition)
		if err := reviewStatusStartOptionsUnapplied(startOptions, result.NextTransition, *contract); err != nil {
			return reviewPreflightError(err)
		}
		if result.NextTransition != nil {
			// The forecast is structural only: it rides the v2 envelope's
			// `forecast` field and is never narrated to stderr, because a
			// successful negotiated operation must stay byte-silent there.
			forecast := newReviewForecast(*result.NextTransition)
			if result.NextTransition.Kind == reviewNextTransitionStop && result.NextTransition.ReasonCode == "native_stop_required" &&
				result.rddMode.Enabled() && native.Action == reviewtransaction.TargetStatusActionStop &&
				result.Applicability == reviewtransaction.TargetApplicabilityCurrent &&
				requestedLineage != "" && result.Authority != nil && requestedLineage == result.Authority.LineageID &&
				result.Escalation != nil && result.Escalation.Cause == reviewRejectedValidatorCause {
				forecast.Steps[0].Description += ". " + reviewRejectedValidatorPreflightGuidance(root, "this STATUS's authority.lineage_id and authority.revision")
			}
			result.Forecast = &forecast
		}
		var validationErr error
		if compactAuthority != nil {
			validationErr = result.validateWithCompactAuthority(compactAuthority)
		} else {
			validationErr = result.Validate()
		}
		if validationErr != nil {
			return fmt.Errorf("validate negotiated review status: %w", validationErr)
		}
		return encodeReviewJSON(stdout, result)
	}
	if reviewStatusStartOptionsDeclared(args) {
		return reviewPreflightError(errors.New("review status --request-context, --escalate-item, and --escalate-reason preflight a negotiated START, so they require --contract and --next-transition; rerun `lsh review status --contract " + ReviewIntegrationContractV2 + " --next-transition` with them"))
	}
	if *actionEligibility || *nextTransition {
		return errors.New(reviewContractRequiredForActionEligibilityReason)
	}
	if *nonBlockingFindings {
		return errors.New(reviewNonBlockingFindingsRequiresContractReason)
	}
	if strings.TrimSpace(*runtimeAgent) != "" || strings.TrimSpace(*repositoryContextHandle) != "" || strings.TrimSpace(*baseRef) != "" || strings.TrimSpace(*baseTree) != "" || committedOnlyProvided || *workspaceOverlay || *projection != string(reviewtransaction.ProjectionWorkspace) || *gate != string(reviewtransaction.GatePreCommit) || *recoverySuccessor != "" || *recoveryReason != "" || *recoveryActor != "" || *recoveryAuthorization != "" || *repairActor != "" || *repairReason != "" || *repairAuthorization != "" || reviewIntendedUntrackedDeclared(untrackedScope, intendedUntracked, expectedUntrackedInventory) {
		return errors.New(reviewStatusTargetSelectorsRequireContractReason)
	}
	root, err := reviewtransaction.PrepareReviewRepositoryRoot(ctx, *cwd)
	if err != nil {
		return fmt.Errorf("resolve review repository root: %w", err)
	}
	var report reviewtransaction.AuthorityStatusReport
	if trimmedLineage := strings.TrimSpace(*lineage); trimmedLineage != "" {
		report, err = reviewtransaction.InventoryAuthorityForLineage(ctx, root, trimmedLineage)
	} else {
		report, err = reviewtransaction.InventoryAuthority(ctx, root)
	}
	if err != nil {
		return fmt.Errorf("inventory review authority: %w", err)
	}
	return encodeReviewJSON(stdout, report)
}

// reviewFreshAtomicTargetStatus projects a frozen target into the only status
// decision a selector-free fresh compact START needs. It deliberately has no
// authority view: CreateOrReplayAtomicStart owns the exact-lineage decision.
func reviewFreshAtomicTargetStatus(target reviewtransaction.Target, snapshot reviewtransaction.Snapshot) reviewtransaction.TargetStatusResult {
	action, replayability := reviewFreshStatusPreflight(snapshot)
	projection := reviewtransaction.TargetProjectionStatus{
		Kind: snapshot.Kind, Projection: facadeProjection(snapshot.Projection), BaseTree: snapshot.BaseTree,
		InitialReviewTree: snapshot.CandidateTree, CurrentCandidateTree: snapshot.CandidateTree,
		PathsDigest: snapshot.PathsDigest, Paths: append([]string{}, snapshot.Paths...),
		IntendedUntracked: append([]string{}, snapshot.IntendedUntracked...), IntendedUntrackedProof: snapshot.IntendedUntrackedProof,
		InitialSnapshotIdentity: snapshot.Identity, CurrentSnapshotIdentity: snapshot.Identity,
	}
	return reviewtransaction.TargetStatusResult{
		Applicability: reviewtransaction.TargetApplicabilityUnrelated,
		Action:        action, Replayability: replayability,
		TargetIdentity: snapshot.Identity, Projection: projection, CandidateLineageIDs: []string{},
		Decision: reviewtransaction.TargetStatusDecision{
			CandidateRelation:  reviewtransaction.TargetApplicabilityUnrelated,
			SemanticTransition: action,
			TargetIdentity:     snapshot.Identity, Selector: target,
		},
	}
}

// reviewDerivedRangeOutcome says what the selectorless committed-range
// derivation resolved for this fresh workspace.
type reviewDerivedRangeOutcome int

const (
	// derivedRangeNone: no derivation happened; the caller keeps the live
	// current-changes candidate and its base-selection fallback.
	derivedRangeNone reviewDerivedRangeOutcome = iota
	// derivedRangeCandidate: snapshot/target hold the effective candidate --
	// the full committed range, or the delta since the acknowledged boundary
	// when the boundary walk found one with a non-passive delta (issue #5638).
	derivedRangeCandidate
	// derivedRangeBoundaryReachesHead: every commit since the acknowledged
	// boundary was empty, so nothing unreviewed remains between the boundary
	// and HEAD. snapshot/target still hold the full-range candidate so the
	// pending-lineage and occupancy guards keep evaluating truthfully; the
	// caller turns the fresh offer into the acknowledged_boundary_reaches_head
	// stop and never hides a live lineage.
	derivedRangeBoundaryReachesHead
)

// reviewDerivedCommittedRangeSnapshot resolves an empty selectorless workspace
// to the unique committed range before classification. The result is the
// effective STATUS candidate, not a second transition-only identity. Ambiguous
// or empty ranges retain the existing base-selection fallback. When the
// acknowledged-boundary walk (issue #5638) finds a consumed first-parent
// ancestor with a non-passive delta, the effective candidate is the delta
// since that boundary -- its --base-ref names the boundary commit -- and every
// walk failure, passive delta, or beyond-window boundary keeps the full-range
// candidate exactly as before.
func reviewDerivedCommittedRangeSnapshot(ctx context.Context, root string, builder reviewtransaction.SnapshotBuilder, live reviewtransaction.Snapshot, target reviewtransaction.Target) (reviewtransaction.Snapshot, reviewtransaction.Target, reviewDerivedRangeOutcome) {
	if live.Kind != reviewtransaction.TargetCurrentChanges || len(live.Paths) != 0 {
		return reviewtransaction.Snapshot{}, reviewtransaction.Target{}, derivedRangeNone
	}
	base, err := reviewtransaction.ResolveCommittedRangeBase(ctx, root)
	if err != nil || base == "" {
		return reviewtransaction.Snapshot{}, reviewtransaction.Target{}, derivedRangeNone
	}
	derivedTarget := reviewtransaction.Target{
		Kind: reviewtransaction.TargetBaseDiff, BaseRef: base,
		IntendedUntracked: append([]string{}, target.IntendedUntracked...),
	}
	snapshot, err := builder.BuildStoredSnapshot(ctx, derivedTarget)
	if err != nil || len(snapshot.Paths) == 0 {
		// Empty commits and ambiguous ranges retain the base-selection fallback.
		return reviewtransaction.Snapshot{}, reviewtransaction.Target{}, derivedRangeNone
	}
	// Issue #5638: the reviewed boundary advances on acknowledgement. A
	// non-passive delta from the nearest acknowledged ancestor is the whole
	// change actually attributable to the session; everything else -- walk
	// failure, no boundary, passive delta, or beyond-window -- keeps the
	// full-range candidate and its existing suppression paths.
	if boundary, ok, boundaryErr := reviewtransaction.AcknowledgedBoundaryCommit(ctx, root, snapshot); boundaryErr == nil && ok {
		if len(boundary.DeltaPaths) == 0 {
			return snapshot, derivedTarget, derivedRangeBoundaryReachesHead
		}
		if !boundary.Passive {
			deltaTarget := reviewtransaction.Target{
				Kind: reviewtransaction.TargetBaseDiff, BaseRef: boundary.Commit,
				IntendedUntracked: append([]string{}, target.IntendedUntracked...),
			}
			deltaSnapshot, deltaErr := builder.BuildStoredSnapshot(ctx, deltaTarget)
			if deltaErr == nil && len(deltaSnapshot.Paths) > 0 {
				return deltaSnapshot, deltaTarget, derivedRangeCandidate
			}
			// A delta rebuild failure keeps the full-range offer; START's own
			// gates still decide on it.
		}
	}
	return snapshot, derivedTarget, derivedRangeCandidate
}

// reviewFreshStatusPreflight makes the fresh, store-free STATUS classification
// agree with START before a review.start transition is emitted. The transition
// builder continues to own the published stop reason codes.
func reviewFreshStatusPreflight(snapshot reviewtransaction.Snapshot) (reviewtransaction.TargetStatusAction, reviewtransaction.Replayability) {
	if snapshot.Kind == reviewtransaction.TargetBaseWorkspaceOverlay && snapshot.Projection == reviewtransaction.ProjectionStaged ||
		snapshot.Kind == reviewtransaction.TargetBaseDiff && reviewStartEmptyCandidateScope(snapshot) {
		return reviewtransaction.TargetStatusActionStop, reviewtransaction.ReplayabilityManualActionRequired
	}
	return reviewtransaction.TargetStatusActionStart, reviewtransaction.ReplayabilityNotReplayable
}

// reviewStatusRecoverySuccessor selects one exact name, never an available
// suffix. The core's compact discovery scope diagnoses ownership; only it decides retry equality
// and commits the edge under its lock. A conflict is not permission to fork.
func reviewStatusRecoverySuccessor(ctx context.Context, root string, binding ReviewTransitionBinding, requested string) (string, error) {
	successor := strings.TrimSpace(requested)
	if successor == "" {
		var err error
		successor, err = reviewAtomicStartLineage(ctx, root, binding.TargetIdentity)
		if err != nil {
			return "", err
		}
	}
	if !validReviewIntegrationLineage(successor) || successor == binding.LineageID {
		return "", reviewRecoveryStatusRefusal("recovery successor must be a distinct canonical lineage")
	}
	stores, err := reviewtransaction.DiscoverCompactStores(ctx, root)
	if err != nil {
		return "", err
	}
	for _, store := range stores {
		record, loadErr := store.LoadContext(ctx)
		if loadErr != nil {
			// Match scanCompactAuthority: unreadable content on an unrelated
			// branch is absent, but inability to observe authority propagates.
			if reviewtransaction.IsCompactAuthorityOperationalFailure(loadErr) {
				return "", loadErr
			}
			continue
		}
		if record.State.Recovery != nil && record.State.Recovery.PredecessorLineageID == binding.LineageID {
			return "", reviewRecoveryStatusRefusal(fmt.Sprintf("recovery predecessor already has successor %s", record.State.LineageID))
		}
	}
	occupied, err := reviewtransaction.ExactReviewLineageOccupied(ctx, root, successor)
	if err != nil {
		return "", err
	}
	if occupied {
		return "", reviewRecoveryStatusRefusal(fmt.Sprintf("recovery successor %s is occupied", successor))
	}
	return successor, nil
}

func reviewRecoveryStatusRefusal(detail string) error {
	return reviewPreflightError(fmt.Errorf("%s; inspect the existing authority with the requested repository as the working directory; re-run: lsh review inspect-authority", detail))
}

func RunReviewRecover(args []string, stdout io.Writer) error {
	if err := validateReviewTransitionSelectorFlagCounts(args, "review.recover"); err != nil {
		return err
	}
	flags := newReviewFlagSet("review recover", stdout, "Create an auditable successor authority without changing its predecessor.")
	cwd := flags.String("cwd", ".", "repository path")
	predecessor := flags.String("predecessor-lineage", "", "explicit predecessor lineage")
	expected := flags.String("expected-predecessor-revision", "", "exact predecessor revision")
	successor := flags.String("successor-lineage", "", "identifier for the successor authority this creates; you choose a new one, it only has to differ from every existing lineage")
	disposition := flags.String("disposition", "", "scope_changed, invalidated, or escalated")
	reason := flags.String("reason", "", "recovery reason")
	actor := flags.String("actor", "", "recovery actor")
	projectionFlag := flags.String("projection", "", "successor projection: workspace or staged (default: predecessor projection)")
	authorization := flags.String("maintainer-authorization", "", "exact LF-only lsh.review-recovery-authorization/v1 binding: predecessor_lineage, predecessor_revision, target_identity, optional native successor_lineage, actor, reason")
	policySource := flags.String("policy", "", "optional review policy file")
	focus := flags.String("focus", "reliability", "dominant standard-risk focus; large pure documentation always uses readability")
	baseRef := flags.String("base-ref", "", "optional base revision for immutable base-to-HEAD review")
	committedOnly := flags.Bool("committed-only", false, "acknowledge that --base-ref excludes dirty tracked changes")
	workspaceOverlay := flags.Bool("workspace-overlay", false, "recover an approved base-diff into the exact staged index over --base-ref")
	releaseScope := flags.Bool("release-scope", false, "recover an approved current-changes review into the immutable HEAD first-parent release scope")
	var untrackedScope, expectedUntrackedInventory reviewSingleValueFlag
	var intendedUntracked reviewRepeatedPathFlag
	flags.Var(&untrackedScope, "untracked-scope", "explicit untracked scope for a current-changes successor: exclude or select (default: inherit the predecessor's frozen declaration)")
	flags.Var(&intendedUntracked, "intended-untracked", "repo-relative untracked path to include; repeat for each path")
	flags.Var(&expectedUntrackedInventory, "expected-untracked-inventory", "sha256 inventory digest from review status")
	if err := parseReviewFlags(flags, args); err != nil {
		return err
	}
	if reviewHelpRequested(args) {
		return nil
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected review recover argument %q", flags.Arg(0))
	}
	if strings.TrimSpace(*predecessor) == "" || strings.TrimSpace(*expected) == "" || strings.TrimSpace(*successor) == "" || strings.TrimSpace(*disposition) == "" {
		return errors.New("review recover requires --predecessor-lineage, --expected-predecessor-revision, --successor-lineage, and --disposition")
	}
	// Self-derived recovery (organic-dx Duty 2): absence of
	// --maintainer-authorization, not its value, is what triggers
	// derivation, so an explicitly-supplied wrong binding never reaches
	// this branch and still refuses downstream exactly as before
	// self-derivation existed (reviewFlagWasProvided is a flags.Visit
	// presence check, not an empty-value check).
	authorizationProvided := reviewFlagWasProvided(flags, "maintainer-authorization")
	if authorizationProvided && (strings.TrimSpace(*reason) == "" || strings.TrimSpace(*actor) == "") {
		return errors.New("review recover requires --reason and --actor when --maintainer-authorization is supplied")
	}
	builder := reviewtransaction.SnapshotBuilder{Repo: *cwd}
	ctx := reviewtransaction.WithGitIdentityMemo(context.Background())
	root, err := resolveReviewMutationRoot(ctx, *cwd)
	if err != nil {
		return err
	}
	predecessorStore, err := reviewtransaction.CompactAuthoritativeStore(ctx, root, *predecessor)
	if err != nil {
		return err
	}
	predecessorRecord, err := predecessorStore.Load()
	if err != nil {
		return fmt.Errorf("load recovery predecessor: %w", err)
	}
	base := strings.TrimSpace(*baseRef)
	baseDiff := predecessorRecord.State.InitialSnapshot.Kind == reviewtransaction.TargetBaseDiff
	overlay := predecessorRecord.State.InitialSnapshot.Kind == reviewtransaction.TargetBaseWorkspaceOverlay
	explicitOverlayBase := overlay && base != "" && !*committedOnly
	stagedScopeOverlay := *workspaceOverlay
	if *releaseScope && (base != "" || *committedOnly || stagedScopeOverlay) {
		return errors.New("--release-scope cannot be combined with --base-ref, --committed-only, or --workspace-overlay")
	}
	if *releaseScope && reviewtransaction.RecoveryDisposition(*disposition) != reviewtransaction.RecoveryScopeChanged {
		return errors.New("--release-scope requires --disposition scope_changed")
	}
	if *releaseScope && predecessorRecord.State.InitialSnapshot.Kind != reviewtransaction.TargetCurrentChanges {
		return errors.New("--release-scope requires a current-changes predecessor")
	}
	if stagedScopeOverlay && (!(baseDiff || overlay && predecessorRecord.State.State == reviewtransaction.StateInvalidated && predecessorRecord.State.InitialSnapshot.Projection == reviewtransaction.ProjectionStaged) || base == "" || *committedOnly || strings.TrimSpace(*projectionFlag) != string(reviewtransaction.ProjectionStaged)) {
		return errors.New("--workspace-overlay recovery requires a base-diff predecessor, --base-ref, and --projection staged without --committed-only")
	}
	if !*releaseScope && !stagedScopeOverlay &&
		(*committedOnly != (base != "")) && !explicitOverlayBase {
		return errors.New("base-diff recovery requires matching --base-ref and --committed-only")
	}
	projection := predecessorRecord.State.InitialSnapshot.Projection
	if selected := strings.TrimSpace(*projectionFlag); selected != "" {
		projection = reviewtransaction.Projection(selected)
		if projection != reviewtransaction.ProjectionWorkspace && projection != reviewtransaction.ProjectionStaged {
			return fmt.Errorf("unsupported review recovery projection %q", selected)
		}
	}
	// Issue #2394: a recovery successor declares scope exactly the way a fresh
	// START does, so it never re-sweeps the worktree either. Issue #3159:
	// inheriting the predecessor's frozen, explicitly authorized declaration
	// is not a sweep — those exact paths were human-selected and frozen into
	// the authority being recovered, and dropping them silently rebinds the
	// successor to a partial candidate. Only the current-changes successor
	// carries the declaration forward; base-diff, overlay, and release
	// scopes never hold intended-untracked paths. Issue #1972: an explicit
	// recovery-time declaration (the same flags START and STATUS accept)
	// overrides inheritance, so the successor target derives from the exact
	// selection STATUS authorized rather than from the predecessor alone.
	declaredSelection := reviewIntendedUntrackedDeclared(untrackedScope, intendedUntracked, expectedUntrackedInventory)
	currentChangesSuccessor := !*releaseScope && !*committedOnly && !stagedScopeOverlay && !overlay && !baseDiff
	if declaredSelection && !currentChangesSuccessor {
		return errors.New("intended-untracked selection requires a current-changes recovery; rerun `lsh review recover` without --untracked-scope, --intended-untracked, and --expected-untracked-inventory")
	}
	if declaredSelection && projection == reviewtransaction.ProjectionStaged {
		return errors.New("staged projection does not accept intended-untracked selection; remove those flags and rerun `lsh review recover --projection staged`")
	}
	intended := []string{}
	switch {
	case declaredSelection:
		scope, scopeErr := reviewIntendedUntrackedScopeForTarget(ctx, reviewtransaction.SnapshotBuilder{Repo: root}, untrackedScope, intendedUntracked, expectedUntrackedInventory)
		if scopeErr != nil {
			return scopeErr
		}
		intended = append(intended, scope.Intended...)
	case currentChangesSuccessor && predecessorRecord.State.InitialSnapshot.Kind == reviewtransaction.TargetCurrentChanges:
		// Issue #3759: a declared path committed since the predecessor froze
		// is tracked now and already inside the current-changes target, so
		// replaying it would only refuse as "already tracked".
		remaining, inheritErr := builder.StillUntracked(ctx, predecessorRecord.State.InitialSnapshot.IntendedUntracked)
		if inheritErr != nil {
			return inheritErr
		}
		intended = append(intended, remaining...)
	}
	target := reviewtransaction.Target{Kind: reviewtransaction.TargetCurrentChanges, Projection: projection, IntendedUntracked: intended}
	if *committedOnly {
		target.Kind, target.BaseRef = reviewtransaction.TargetBaseDiff, base
	} else if stagedScopeOverlay {
		target.Kind, target.BaseRef = reviewtransaction.TargetBaseWorkspaceOverlay, base
	} else if overlay {
		target.Kind, target.BaseRef = reviewtransaction.TargetBaseWorkspaceOverlay, base
		if target.BaseRef == "" {
			target.BaseRef = predecessorRecord.State.InitialSnapshot.BaseTree
		}
	} else if baseDiff {
		// Issues #5038/#5420: a base-diff predecessor recovered without a base
		// selector keeps its frozen base tree, as an overlay predecessor does.
		target.Kind, target.BaseRef = reviewtransaction.TargetBaseDiff, predecessorRecord.State.InitialSnapshot.BaseTree
	}
	var snapshot reviewtransaction.Snapshot
	if *releaseScope {
		snapshot, err = reviewtransaction.BuildReleaseScopeSnapshot(ctx, root)
	} else if stagedScopeOverlay {
		snapshot, err = builder.BuildStagedWorkspaceOverlayRecovery(ctx, target)
	} else {
		snapshot, err = builder.Build(ctx, target)
	}
	if err != nil {
		return err
	}
	if !*releaseScope && (baseDiff || overlay && base == "" || stagedScopeOverlay) &&
		snapshot.BaseTree != predecessorRecord.State.InitialSnapshot.BaseTree {
		return errors.New("recovery base-ref does not match predecessor base")
	}
	if !*releaseScope && (baseDiff || overlay) && snapshot.Identity == predecessorRecord.State.InitialSnapshot.Identity {
		return errors.New("recovery scope has not changed")
	}
	assessment, err := (reviewtransaction.SnapshotBuilder{Repo: root}).AssessSnapshotRisk(ctx, snapshot)
	if err != nil {
		return err
	}
	// A recovered successor keeps the agent escalation its predecessor froze,
	// so re-assessing the repository never drops it below high.
	assessment = escalateReviewStartAssessment(assessment, predecessorRecord.State.AgentEscalation)
	risk, changedLines := assessment.Level, assessment.ChangedLines
	// Prepare the frozen review shape for possible evidence reuse, not its
	// eligibility. The core still proves every accounting-only predicate.
	// CURRENT carries the corrected candidate as fix-diff; this successor is
	// current-changes, so compare candidate trees, not kind-bound identities.
	prior := predecessorRecord.State
	prepareFrozenShape := reviewtransaction.RecoveryDisposition(*disposition) == reviewtransaction.RecoveryEscalated &&
		prior.State == reviewtransaction.StateEscalated && snapshot.CandidateTree == prior.CurrentSnapshot.CandidateTree
	lenses, err := facadeSelectedLenses(assessment, *focus)
	if prior.LensSelectionReason != "" {
		// A recovered successor keeps the lenses the agent selected for its
		// predecessor instead of falling back to the tier default.
		lenses, err = reviewtransaction.SelectAgentReviewLenses(assessment, prior.SelectedLenses)
	}
	if err != nil {
		if prepareFrozenShape && reviewFlagWasProvided(flags, "focus") {
			return reviewFrozenShapeConflictRefusal(flags, "--focus", *cwd, *predecessor, *expected, *successor, *disposition)
		}
		return err
	}
	policy, err := facadePolicyBytes(*policySource)
	if err != nil {
		return err
	}
	policyContent := string(policy)
	policyHash, frozenPolicy := facadePayloadHash(policy), &policyContent
	if prepareFrozenShape {
		if reviewFlagWasProvided(flags, "policy") && (policyHash != prior.PolicyHash ||
			prior.FrozenPolicyContent != nil && policyContent != *prior.FrozenPolicyContent) {
			return reviewFrozenShapeConflictRefusal(flags, "--policy", *cwd, *predecessor, *expected, *successor, *disposition)
		}
		if reviewFlagWasProvided(flags, "focus") && !slices.Equal(lenses, prior.SelectedLenses) {
			return reviewFrozenShapeConflictRefusal(flags, "--focus", *cwd, *predecessor, *expected, *successor, *disposition)
		}
		frozenFocus := "reliability"
		if len(prior.SelectedLenses) == 1 {
			frozenFocus = strings.TrimPrefix(prior.SelectedLenses[0], "review-")
		}
		liveLenses, lensErr := facadeSelectedLenses(assessment, frozenFocus)
		if prior.LensSelectionReason != "" {
			liveLenses, lensErr = reviewtransaction.SelectAgentReviewLenses(assessment, prior.SelectedLenses)
		}
		if lensErr != nil || risk != prior.RiskLevel || !slices.Equal(liveLenses, prior.SelectedLenses) {
			return errors.New("frozen recovery review shape is incompatible with current repository risk; evidence reuse cannot preserve that shape, and changing --focus or --policy cannot make it compatible") // refusal:by-design world-action: repository risk classification drift requires a provider code fix before frozen-shape evidence reuse can be safe
		}
		policyHash, frozenPolicy = prior.PolicyHash, prior.FrozenPolicyContent
		lenses = append([]string{}, prior.SelectedLenses...)
	}
	state, err := reviewtransaction.NewCompactState(reviewtransaction.Start{
		LineageID: *successor, Mode: reviewtransaction.ModeOrdinaryBounded, Generation: prior.Generation + 1,
		Snapshot: snapshot, PolicyHash: policyHash, PolicyContent: frozenPolicy,
		RiskLevel: risk, SelectedLenses: lenses, LensSelectionReason: prior.LensSelectionReason, OriginalChangedLines: &changedLines,
	})
	if err != nil {
		return err
	}
	// A recovered successor reviews the same request its predecessor froze;
	// recovery never drops or replaces the request a lineage judges against.
	if prior.FrozenRequestContext != nil {
		if err := state.FreezeRequestContext(*prior.FrozenRequestContext); err != nil {
			return err
		}
	}
	if prior.AgentEscalation != nil {
		if err := state.FreezeAgentEscalation(*prior.AgentEscalation); err != nil {
			return err
		}
	}
	// Self-derived recovery (organic-dx Duty 2): for one of the deterministic
	// recovery shapes already proven legal, derive actor (from repository
	// Git identity), reason (a closed machine-generated constant naming the
	// triggering state), and the maintainer-authorization binding itself, so
	// no operator argv is required. This mechanism does not widen authority:
	// reviewtransaction.RecoverCompactAuthority still performs every existing
	// legality check on the derived values exactly as it does on operator-
	// supplied ones, so an illegal recovery (an ACTIVE predecessor, a
	// non-accounting-only escalation over an unchanged target, a no-drift
	// scope-changed reset, and so on) still refuses.
	if !authorizationProvided {
		shape, derivable := reviewSelfRecoveryShapeForRecover(predecessorRecord.State.State, snapshot.Identity != predecessorRecord.State.InitialSnapshot.Identity)
		if !derivable {
			return errors.New("review recover requires --reason, --actor, and --maintainer-authorization for this predecessor state")
		}
		*actor = reviewAuditActor(ctx, root)
		*reason = reviewSelfRecoveryReason(shape)
		successorForBinding := ""
		if stagedScopeOverlay && (predecessorRecord.State.State == reviewtransaction.StateApproved || predecessorRecord.State.State == reviewtransaction.StateCorrectionRequired) {
			successorForBinding = *successor
		}
		*authorization = reviewTransitionRecoveryAuthorization(ReviewTransitionBinding{LineageID: *predecessor, Revision: *expected, TargetIdentity: snapshot.Identity}, successorForBinding, *actor, *reason)
	}
	if *releaseScope {
		*authorization = reviewtransaction.ReleaseScopeRecoveryAuthorization
	} else if (!stagedScopeOverlay || reviewtransaction.RecoveryDisposition(*disposition) == reviewtransaction.RecoveryEscalated) && *authorization == reviewTransitionRecoveryAuthorization(ReviewTransitionBinding{LineageID: *predecessor, Revision: *expected, TargetIdentity: snapshot.Identity}, *successor, *actor, *reason) {
		*authorization = reviewTransitionRecoveryAuthorization(ReviewTransitionBinding{LineageID: *predecessor, Revision: *expected, TargetIdentity: snapshot.Identity}, "", *actor, *reason)
	}
	reviewRecoverBeforePersist()
	record, err := reviewtransaction.RecoverCompactAuthority(ctx, root, reviewtransaction.CompactRecoveryRequest{
		PredecessorLineageID: *predecessor, ExpectedPredecessorRevision: *expected, Successor: state,
		Disposition: reviewtransaction.RecoveryDisposition(*disposition), Reason: *reason, Actor: *actor, MaintainerAuthorization: *authorization,
	})
	if err != nil {
		explicitCwd := ""
		if reviewFlagWasProvided(flags, "cwd") {
			explicitCwd = strings.TrimSpace(*cwd)
		}
		switch {
		case reviewtransaction.RecoveryTargetUnchanged(err):
			return reviewUnchangedRecoveryRefusal(err, explicitCwd, *predecessor, *expected, *successor, *disposition)
		case reviewtransaction.ApprovedRecoveryScopeUnchanged(err):
			return reviewUnchangedApprovedScopeRefusal(err, explicitCwd, *predecessor, *expected, *successor)
		case reviewtransaction.RecoveryPredecessorNotInvalidated(err):
			return reviewNotInvalidatedPredecessorRefusal(err, explicitCwd, *predecessor, *expected, *successor, predecessorRecord.State.State)
		case errors.Is(err, reviewtransaction.ErrCompactRecoveryAuthorizationInexact) && authorizationProvided:
			if _, derivable := reviewSelfRecoveryShapeForRecover(predecessorRecord.State.State, snapshot.Identity != predecessorRecord.State.InitialSnapshot.Identity); derivable {
				return reviewInexactRecoveryAuthorizationRefusal(err, *predecessor, *expected, *successor, *disposition, reviewRecoverSelectorTokens(flags))
			}
		}
		return err
	}
	return encodeReviewJSON(stdout, ReviewRecoverResult{Operation: "review/recover", LineageID: record.State.LineageID, State: record.State.State,
		StoreRevision: record.Revision, Projection: facadeProjection(snapshot.Projection), TargetIdentity: snapshot.Identity, Recovery: *record.State.Recovery})
}

// reviewFrozenShapeConflictRefusal retains the exact recovery target while
// dropping review-shape overrides and the explicit authorization tuple. Native
// recovery derives that tuple; the core still decides whether reuse is legal.
func reviewFrozenShapeConflictRefusal(flags *flag.FlagSet, conflict, cwd, predecessor, expected, successor, disposition string) error {
	explicitCwd := ""
	if reviewFlagWasProvided(flags, "cwd") {
		explicitCwd = strings.TrimSpace(cwd)
	}
	command := []string{reviewRecoverCommand(explicitCwd, predecessor, expected, successor, disposition)}
	for _, selector := range reviewRecoverSelectorTokens(flags) {
		command = append(command, reviewTransitionShellWord(selector))
	}
	return fmt.Errorf("%s conflicts with the frozen recovery review shape; omit --focus and --policy and use the bound lsh review recover command in the same repository context; re-run: %s", conflict, strings.Join(command, " "))
}

// reviewUnchangedRecoveryRefusal explains the unchanged-target escalated
// recovery refusal and names what to run once it stops applying.
//
// The refusal itself is correct and stays exactly as strict: a successor whose
// target is byte-identical to the escalated predecessor's would mint fresh
// authority over the very content whose verification failed, which is the
// forgery this authority model exists to prevent. What it never said is that
// the operator has to change the candidate first -- and once they do, the exact
// invocation they just ran becomes the one that works, because a refused
// recovery leaves the predecessor record (and therefore its revision)
// untouched. So the continuation is not a different command, it is this one,
// printed back with the selectors already in hand and nothing left to guess.
func reviewUnchangedRecoveryRefusal(cause error, cwd, predecessor, expected, successor, disposition string) error {
	return fmt.Errorf("%w: the candidate is byte-identical to the escalated predecessor, so this successor would carry the exact content whose verification failed and there is nothing to re-review; change the candidate first (apply the fix that verification asked for, and stage it if you review the staged projection), then re-run: %s",
		cause, reviewRecoverCommand(cwd, predecessor, expected, successor, disposition))
}

// reviewInexactRecoveryAuthorizationRefusal explains why a supplied
// maintainer authorization did not bind and names what runs (#3099, #2910).
//
// The refusal stays exactly as strict: a binding is accepted only when it names
// the successor target this command derived, and that target follows the
// selectors given to this command, not the ones a status query was given. What
// it never said is the shape a binding has, or that this recovery shape does
// not need one: the command derives actor, reason, and binding itself, so the
// continuation is the same invocation without the three flags. This refusal is
// relayed verbatim into machine envelopes, so it stays path-free and the
// continuation runs with the repository as the working directory.
func reviewInexactRecoveryAuthorizationRefusal(cause error, predecessor, expected, successor, disposition string, selectors []string) error {
	return fmt.Errorf("%w: an accepted binding is the LF-joined text `lsh.review-recovery-authorization/v1` followed by one key=value line each for predecessor_lineage, predecessor_revision, target_identity (the successor target this command derived, echoed above), actor, and reason; a target derived by a status query with different selectors never binds here. This recovery shape derives its own binding, so omit --maintainer-authorization, --actor, and --reason and, with the repository as the working directory, re-run: %s",
		cause, strings.Join(append([]string{reviewRecoverCommand("", predecessor, expected, successor, disposition)}, selectors...), " "))
}

// reviewRecoverSelectorTokens re-renders the target selectors this recover was
// given, so a printed re-run derives the same successor target.
func reviewRecoverSelectorTokens(flags *flag.FlagSet) []string {
	tokens := []string{}
	flags.Visit(func(value *flag.Flag) {
		switch value.Name {
		case "projection", "base-ref", "committed-only", "workspace-overlay", "release-scope", "untracked-scope", "expected-untracked-inventory":
			tokens = append(tokens, "--"+value.Name+"="+value.Value.String())
		case "intended-untracked":
			for _, path := range *value.Value.(*reviewRepeatedPathFlag) {
				tokens = append(tokens, "--intended-untracked="+path)
			}
		}
	})
	return tokens
}

// reviewRecoverCommand renders one literal `lsh review recover`
// invocation. Every value is one the caller already holds, so nothing here is
// ever a guess printed at the operator.
func reviewRecoverCommand(cwd, predecessor, expected, successor, disposition string) string {
	command := fmt.Sprintf("%s --predecessor-lineage %s --expected-predecessor-revision %s --successor-lineage %s --disposition %s",
		reviewRunnableCommand("review.recover"), predecessor, expected, successor, disposition)
	if cwd != "" {
		command += " --cwd " + reviewTransitionShellWord(cwd)
	}
	return command
}

// reviewChangeTheCandidate is the world action all three healthy-approved
// guard rails ask for, worded once so they cannot drift apart.
const reviewChangeTheCandidate = "change the candidate first (edit the files you want reviewed, and stage them if you review the staged projection)"

// reviewUnchangedApprovedScopeRefusal explains why a scope-changed recovery of
// an approved predecessor whose scope did not move is refused, and names what
// runs once it has.
//
// The refusal stays exactly as strict. A successor here would freeze the very
// bytes the predecessor already approved, minting a second, fresher authority
// over content that was already reviewed — which is the forgery the recovery
// edge exists to prevent, and no flag may buy past it.
//
// What it never said is that this is not a command problem at all: with the
// candidate unchanged there is nothing to review, so the exit is an edit to the
// working tree. Once that edit lands, the invocation the operator just ran is
// the one that works — a refused recovery leaves the predecessor record, and
// therefore its revision, untouched — so the continuation is printed back with
// every selector already in hand.
func reviewUnchangedApprovedScopeRefusal(cause error, cwd, predecessor, expected, successor string) error {
	return fmt.Errorf("%w: lineage %s already approved exactly the candidate in your working tree, so this successor would re-freeze bytes that are already approved and there is nothing to re-review; %s, then re-run: %s",
		cause, predecessor, reviewChangeTheCandidate,
		reviewRecoverCommand(cwd, predecessor, expected, successor, string(reviewtransaction.RecoveryScopeChanged)))
}

// reviewNotInvalidatedPredecessorRefusal explains the invalidated-disposition
// refusal in terms of the predecessor's real state.
//
// This is the leg that closed the reported deadlock (community decode2 report):
// told that recovery needs an invalidated predecessor, the reader reasonably
// went to invalidate the predecessor, and `review invalidate` correctly refused
// a healthy approved authority. Both refusals were right and neither said that
// invalidation was never the way round — so the message must name the state the
// lineage is actually in and route to the disposition that state accepts, and
// it must never point back at `review invalidate`.
//
// Only an approved predecessor gets a printed continuation, because that is the
// state whose exit is proven end to end. Every other state is named honestly
// and nothing is invented for it: naming a command that does not clear the
// block is worse than naming none.
func reviewNotInvalidatedPredecessorRefusal(cause error, cwd, predecessor, expected, successor string, state reviewtransaction.State) error {
	if state != reviewtransaction.StateApproved {
		return fmt.Errorf("%w: --disposition invalidated is only for a lineage that is already invalidated, and lineage %s is %s",
			cause, predecessor, state)
	}
	return fmt.Errorf("%w: --disposition invalidated is only for a lineage that is already invalidated, and lineage %s is %s; it cannot be invalidated on the way either, because its approval still covers the candidate in your working tree, so %s, then re-run with the disposition an approved predecessor accepts: %s",
		cause, predecessor, state, reviewChangeTheCandidate,
		reviewRecoverCommand(cwd, predecessor, expected, successor, string(reviewtransaction.RecoveryScopeChanged)))
}

func RunReviewInvalidate(args []string, stdout io.Writer) error {
	flags := newReviewFlagSet("review invalidate", stdout, "Terminally invalidate one explicit pristine reviewing authority. An approved compact authority is no longer invalidated by this verb -- invalidated is a derived verdict `review validate --gate <gate>` reports directly, never a write.")
	cwd := flags.String("cwd", "", "repository path")
	lineage := flags.String("lineage", "", "explicit review lineage identifier")
	expected := flags.String("expected-revision", "", "exact current authority revision")
	reason := flags.String("reason", "", "non-empty terminal invalidation reason for a pristine reviewing authority")
	gate := flags.String("gate", "", "retained only to name the runnable `review validate --gate <gate>` alternative for an approved compact authority; performs no gate-derived invalidation")
	if err := parseReviewFlags(flags, args); err != nil {
		return err
	}
	if reviewHelpRequested(args) {
		return nil
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected review invalidate argument %q", flags.Arg(0))
	}
	if strings.TrimSpace(*cwd) == "" || strings.TrimSpace(*lineage) == "" || strings.TrimSpace(*expected) == "" {
		return errors.New("review invalidate requires --cwd, --lineage, and --expected-revision")
	}
	ctx := reviewtransaction.WithGitIdentityMemo(context.Background())
	root, err := resolveReviewMutationRoot(ctx, *cwd)
	if err != nil {
		return err
	}
	compact, err := reviewtransaction.CompactAuthoritativeStore(ctx, root, *lineage)
	if err != nil {
		return err
	}
	record, loadErr := compact.Load()
	if loadErr == nil {
		approvedInvalidation := record.State.State == reviewtransaction.StateApproved ||
			record.State.State == reviewtransaction.StateInvalidated && record.State.InvalidationEvidence != nil
		if approvedInvalidation {
			// Wave 5 (Gate Cutover) Slice 7, design decision 2: `invalidated`
			// is now a derived verdict (relation in {changed, unrelated} =>
			// GateInvalidated), not a write this verb performs.
			// InvalidateApprovedCompactAuthority is deleted
			// (TestNoGateWritesAuthority_CallAbsenceGuard,
			// internal/reviewtransaction, proves it by call-absence): a
			// drifted approved candidate already denies at `review validate
			// --gate <gate>` through the SAME gate evaluation this verb used
			// to re-derive and then persist, and the receipt is never
			// removed.
			gateName := strings.TrimSpace(*gate)
			if gateName == "" {
				gateName = "<gate>"
			}
			return fmt.Errorf("review invalidate no longer performs gate-derived invalidation for lineage %q; invalidated is now a derived verdict, never a write; see it instead: lsh review validate --cwd %s --lineage %s --gate %s", *lineage, strings.TrimSpace(*cwd), *lineage, gateName)
		}
		if strings.TrimSpace(*reason) == "" {
			return errors.New("pristine review invalidation requires --reason")
		}
		state := record.State
		if state.State != reviewtransaction.StateInvalidated || state.InvalidationReason != strings.TrimSpace(*reason) {
			if err := state.Invalidate(*reason); err != nil {
				return err
			}
		}
		revision, err := compact.Replace(*expected, "review/invalidate", state)
		if err != nil {
			return err
		}
		return encodeReviewJSON(stdout, ReviewInvalidateResult{Operation: "review/invalidate", LineageID: state.LineageID, State: state.State, StoreRevision: revision})
	}
	return fmt.Errorf("load explicit compact review lineage: %w", loadErr)
}
