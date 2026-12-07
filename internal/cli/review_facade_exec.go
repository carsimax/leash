package cli

// This file executes three review verbs that only the facade dispatch reaches:
// `review status` (the authority inventory or the negotiated target status),
// `review recover` (a successor compact authority built from a predecessor)
// and `review invalidate` (a terminal write on one pristine reviewing
// authority). It orders calls into the shared helpers of the package and the
// reviewtransaction core; it never writes a file itself.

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

// Plain-route refusals of the contract-gated status flags.
const (
	reviewContractRequiredForActionEligibilityReason = "--action-eligibility and --next-transition require --contract " + ReviewIntegrationContractV2
	reviewNonBlockingFindingsRequiresContractReason  = "--non-blocking-findings requires --contract " + ReviewIntegrationContractV2
	reviewStatusTargetSelectorsRequireContractReason = "review status target selectors require --contract " + ReviewIntegrationContractV2
)

// reviewChangeTheCandidate is the shared remedy of the recovery refusals whose
// cause is an unchanged candidate.
const reviewChangeTheCandidate = "change the candidate first (edit the files you want reviewed, and stage them if you review the staged projection)"

// reviewDerivedRangeOutcome classifies the committed range a fresh STATUS can
// derive when the working tree holds no pending changes.
type reviewDerivedRangeOutcome int

const (
	derivedRangeNone reviewDerivedRangeOutcome = iota
	derivedRangeCandidate
	derivedRangeBoundaryReachesHead
)

// reviewRecoverBeforePersist runs right before the recovery reaches the core.
// Tests replace it; production leaves it inert.
var reviewRecoverBeforePersist = func() {}

// ReviewInvalidateResult is the document `review invalidate` prints.
type ReviewInvalidateResult struct {
	Operation     string                  `json:"operation"`
	LineageID     string                  `json:"lineage_id"`
	State         reviewtransaction.State `json:"state"`
	StoreRevision string                  `json:"store_revision"`
}

// ReviewRecoverResult is the document `review recover` prints.
type ReviewRecoverResult struct {
	Operation      string                                      `json:"operation"`
	LineageID      string                                      `json:"lineage_id"`
	State          reviewtransaction.State                     `json:"state"`
	StoreRevision  string                                      `json:"store_revision"`
	Projection     reviewtransaction.Projection                `json:"projection"`
	TargetIdentity string                                      `json:"target_identity"`
	Recovery       reviewtransaction.CompactRecoveryProvenance `json:"recovery"`
}

const (
	rxStatusDetails     = "Read every compact-v2 authority from the shared Git common directory; initialize local Git only for a genuinely unversioned workspace."
	rxRecoverDetails    = "Create an auditable successor authority without changing its predecessor."
	rxInvalidateDetails = "Terminally invalidate one explicit pristine reviewing authority. An approved compact authority is no longer invalidated by this verb -- invalidated is a derived verdict `review validate --gate <gate>` reports directly, never a write."

	rxRejectedValidatorBindingFields = "this STATUS's authority.lineage_id and authority.revision"
	rxNativeStopRequired             = "native_stop_required"
	rxReviewDisabled                 = "review_disabled"
	rxRecoveryAuthorizationRequired  = "recovery_authorization_required"
	rxRecoverOperation               = "review.recover"
)

// rxStatusFlags holds the parsed `review status` flag values.
type rxStatusFlags struct {
	set *flag.FlagSet

	cwd, contract, agent                                    string
	actionEligibility, nextTransition                       bool
	lineage, repositoryContext, projection                  string
	baseRef, baseTree                                       string
	committedOnly, workspaceOverlay                         bool
	gate                                                    string
	recoverySuccessor, recoveryReason, recoveryActor        string
	recoveryAuthorization                                   string
	repairActor, repairReason, repairAuthorization          string
	intendedSelection                                       string
	untrackedScope                                          reviewSingleValueFlag
	intendedUntracked                                       reviewRepeatedPathFlag
	expectedInventory                                       reviewSingleValueFlag
	requestContext, escalateItem, escalateReason            string
	lenses, lensesReason                                    string
	phaseTimings, nonBlockingFindings, committedOnlyPresent bool
}

func rxNewStatusFlagSet(stdout io.Writer, values *rxStatusFlags) *flag.FlagSet {
	flags := newReviewFlagSet("review status", stdout, rxStatusDetails)
	flags.StringVar(&values.cwd, "cwd", ".", "repository path")
	flags.StringVar(&values.contract, "contract", "", "optional negotiated review integration contract")
	flags.StringVar(&values.agent, "agent", "", "generated active runtime identity for negotiated lifecycle routing")
	flags.BoolVar(&values.actionEligibility, "action-eligibility", false, "include optional machine-readable review action eligibility in negotiated output")
	flags.BoolVar(&values.nextTransition, "next-transition", false, "include the optional canonical native next transition in negotiated output")
	flags.StringVar(&values.lineage, "lineage", "", "optional explicit lineage selector for negotiated target status")
	flags.StringVar(&values.repositoryContext, "repository-context", "", "opaque repository context START published for the lineage being resumed")
	flags.StringVar(&values.projection, "projection", string(reviewtransaction.ProjectionWorkspace), "negotiated target projection: workspace or staged")
	flags.StringVar(&values.baseRef, "base-ref", "", "optional negotiated immutable base-to-HEAD target")
	flags.StringVar(&values.baseTree, "base-tree", "", "optional negotiated resolved immutable overlay base tree")
	flags.BoolVar(&values.committedOnly, "committed-only", false, "acknowledge that --base-ref selects committed-only review scope")
	flags.BoolVar(&values.workspaceOverlay, "workspace-overlay", false, "select a negotiated base-ref workspace overlay target")
	flags.StringVar(&values.gate, "gate", string(reviewtransaction.GatePreCommit), "lifecycle gate for an approved receipt transition")
	flags.StringVar(&values.recoverySuccessor, "recovery-successor-lineage", "", "authorized successor lineage for a recovery transition")
	flags.StringVar(&values.recoveryReason, "recovery-reason", "", "authorized recovery reason")
	flags.StringVar(&values.recoveryActor, "recovery-actor", "", "authorized recovery actor")
	flags.StringVar(&values.recoveryAuthorization, "recovery-authorization", "", "exact authorized recovery binding")
	flags.StringVar(&values.repairActor, "repair-actor", "", "authorized leaf authority disposition actor")
	flags.StringVar(&values.repairReason, "repair-reason", "", "authorized leaf authority disposition reason")
	flags.StringVar(&values.repairAuthorization, "repair-authorization", "", "exact leaf authority disposition authorization binding")
	flags.StringVar(&values.intendedSelection, "intended-untracked-selection", "", "provider-bound intended-untracked selection JSON; replay the submission's target and lineage selectors unchanged")
	flags.Var(&values.untrackedScope, "untracked-scope", "explicit untracked scope: exclude or select")
	flags.Var(&values.intendedUntracked, "intended-untracked", "repo-relative untracked path to include; repeat for each path")
	flags.Var(&values.expectedInventory, "expected-untracked-inventory", "sha256 inventory digest from review status")
	flags.StringVar(&values.requestContext, "request-context", "", "preflight review start --request-context: validate the request file without creating authority and render it into the fresh START next transition")
	flags.StringVar(&values.escalateItem, "escalate-item", "", "preflight review start --escalate-item (1-6) and render it into the fresh START next transition")
	flags.StringVar(&values.escalateReason, "escalate-reason", "", "preflight review start --escalate-reason and render it into the fresh START next transition")
	flags.StringVar(&values.lenses, "lenses", "", "preflight review start --lenses; an exact reviewing recovery may resume its matching frozen selection")
	flags.StringVar(&values.lensesReason, "lenses-reason", "", "preflight review start --lenses-reason; a resumed recovery keeps its matching frozen reason")
	flags.BoolVar(&values.phaseTimings, "phase-timings", false, "emit opt-in native STATUS phase timing diagnostics")
	flags.BoolVar(&values.nonBlockingFindings, "non-blocking-findings", false, "include the optional non_blocking_findings (with claims) of a correction_required or escalated authority in negotiated output; requires --contract "+ReviewIntegrationContractV2)
	values.set = flags
	return flags
}

func (values *rxStatusFlags) rxProvided(name string) bool {
	return reviewFlagWasProvided(values.set, name)
}

func (values *rxStatusFlags) rxUntrackedDeclared() bool {
	return reviewIntendedUntrackedDeclared(values.untrackedScope, values.intendedUntracked, values.expectedInventory)
}

// runReviewStatus executes `review status`: the plain authority inventory, or
// with --contract the negotiated target status.
func runReviewStatus(ctx context.Context, args []string, stdout io.Writer) error {
	values := &rxStatusFlags{}
	flags := rxNewStatusFlagSet(stdout, values)
	if err := parseReviewFlags(flags, args); err != nil {
		return err
	}
	if reviewtransaction.StatusPhaseTimingsFromContext(ctx) == nil && (values.phaseTimings || reviewStatusPhaseTimingsEnvEnabled()) {
		timings := reviewtransaction.NewStatusPhaseTimings()
		ctx = reviewtransaction.WithStatusPhaseTimings(ctx, timings)
		defer emitReviewStatusPhaseTimings(timings)
	}
	if reviewHelpRequested(args) {
		return nil
	}
	if flags.NArg() > 0 {
		return reviewPreflightError(fmt.Errorf("unexpected review status argument %q", flags.Arg(0)))
	}
	if values.rxProvided("intended-untracked-selection") {
		if values.rxUntrackedDeclared() {
			// refusal:by-design operator-knowledge: only the caller can supply one intended-untracked selection representation.
			return reviewPreflightError(errors.New("--intended-untracked-selection is mutually exclusive with legacy untracked selection flags"))
		}
		mode, selected, digest, err := decodeReviewIntendedUntrackedSelection(values.intendedSelection)
		if err != nil {
			return reviewPreflightError(err)
		}
		values.untrackedScope, values.intendedUntracked, values.expectedInventory = mode, selected, digest
	}
	values.committedOnlyPresent = values.rxProvided("committed-only")
	if values.contract != "" {
		return rxRunNegotiatedStatus(ctx, args, values, stdout)
	}
	return rxRunPlainStatus(ctx, args, values, stdout)
}

// rxRunPlainStatus prints the authority inventory after refusing every flag
// that only the negotiated route understands.
func rxRunPlainStatus(ctx context.Context, args []string, values *rxStatusFlags, stdout io.Writer) error {
	if reviewStatusStartOptionsDeclared(args) {
		return reviewPreflightError(fmt.Errorf("review status --request-context, --escalate-item, and --escalate-reason preflight a negotiated START, so they require --contract and --next-transition; rerun `lsh review status --contract %s --next-transition` with them", ReviewIntegrationContractV2))
	}
	if values.actionEligibility || values.nextTransition {
		return errors.New(reviewContractRequiredForActionEligibilityReason)
	}
	if values.nonBlockingFindings {
		return errors.New(reviewNonBlockingFindingsRequiresContractReason)
	}
	selectorSeen := strings.TrimSpace(values.agent) != "" ||
		strings.TrimSpace(values.repositoryContext) != "" ||
		strings.TrimSpace(values.baseRef) != "" ||
		strings.TrimSpace(values.baseTree) != "" ||
		values.committedOnlyPresent ||
		values.workspaceOverlay ||
		values.projection != string(reviewtransaction.ProjectionWorkspace) ||
		values.gate != string(reviewtransaction.GatePreCommit) ||
		values.recoverySuccessor != "" || values.recoveryReason != "" || values.recoveryActor != "" || values.recoveryAuthorization != "" ||
		values.repairActor != "" || values.repairReason != "" || values.repairAuthorization != "" ||
		values.rxUntrackedDeclared()
	if selectorSeen {
		return errors.New(reviewStatusTargetSelectorsRequireContractReason)
	}
	root, err := reviewtransaction.PrepareReviewRepositoryRoot(ctx, values.cwd)
	if err != nil {
		return fmt.Errorf("resolve review repository root: %w", err)
	}
	var report reviewtransaction.AuthorityStatusReport
	if lineage := strings.TrimSpace(values.lineage); lineage != "" {
		report, err = reviewtransaction.InventoryAuthorityForLineage(ctx, root, lineage)
	} else {
		report, err = reviewtransaction.InventoryAuthority(ctx, root)
	}
	if err != nil {
		return fmt.Errorf("inventory review authority: %w", err)
	}
	return encodeReviewJSON(stdout, report)
}

// rxNegotiatedStatus carries the state one negotiated STATUS accumulates
// between its steps.
type rxNegotiatedStatus struct {
	values           *rxStatusFlags
	root             string
	builder          reviewtransaction.SnapshotBuilder
	gate             reviewtransaction.GateKind
	projection       reviewtransaction.Projection
	base, tree       string
	runtime          model.AgentID
	startOptions     reviewStartPreflightOptions
	requestedLineage string
	occupied         bool
	scope            reviewIntendedUntrackedScope
	target           reviewtransaction.Target
	prePR            *reviewtransaction.PrePRRequest
	selector         reviewTransitionSelector
	native           reviewtransaction.TargetStatusResult
	liveSnapshot     reviewtransaction.Snapshot
}

// rxRunNegotiatedStatus is the --contract route of `review status`.
func rxRunNegotiatedStatus(ctx context.Context, args []string, values *rxStatusFlags, stdout io.Writer) error {
	run := &rxNegotiatedStatus{values: values}
	if err := validateReviewIntegrationContract(values.contract); err != nil {
		return err
	}
	startOptions, err := parseReviewStatusStartOptions(args, values.nextTransition, values.contract, values.requestContext, values.escalateItem, values.escalateReason, values.lenses, values.lensesReason)
	if err != nil {
		return reviewPreflightError(err)
	}
	run.startOptions = startOptions
	if count := reviewRuntimeAgentCount(args); count != 0 {
		if count != 1 {
			// refusal:by-design world-action: an ambiguous runtime identity cannot safely select a review transport
			return reviewPreflightRefusal(reviewImmutableTransportUnsupportedReason, errors.New("negotiated lifecycle STATUS requires exactly one generated runtime identity"))
		}
		runtime, err := reviewRuntimeWithImmutableTransport(values.agent)
		if err != nil {
			return reviewPreflightRefusal(reviewImmutableTransportUnsupportedReason, err)
		}
		run.runtime = runtime
	}
	run.gate = reviewtransaction.GateKind(values.gate)
	if !validReviewIntegrationGate(run.gate) {
		return fmt.Errorf("unsupported review lifecycle gate %q", values.gate)
	}
	switch projection := reviewtransaction.Projection(strings.TrimSpace(values.projection)); projection {
	case reviewtransaction.ProjectionWorkspace, reviewtransaction.ProjectionStaged:
		run.projection = projection
	default:
		return fmt.Errorf("unsupported review projection %q", values.projection)
	}
	run.base = strings.TrimSpace(values.baseRef)
	run.tree = strings.TrimSpace(values.baseTree)
	if err := rxStatusSelectorRefusal(run, values); err != nil {
		return reviewPreflightError(err)
	}

	root, err := reviewtransaction.PrepareReviewRepositoryRoot(ctx, values.cwd)
	if err != nil {
		return fmt.Errorf("resolve negotiated review repository root: %w", err)
	}
	run.root = root
	run.builder = reviewtransaction.SnapshotBuilder{Repo: root}

	run.requestedLineage = strings.TrimSpace(values.lineage)
	if run.requestedLineage != "" {
		run.occupied, err = reviewtransaction.ExactReviewLineageOccupied(ctx, root, run.requestedLineage)
		if err != nil {
			return fmt.Errorf("inspect negotiated START lineage occupancy: %w", err)
		}
		if !values.nextTransition && !run.occupied {
			if _, err := reviewtransaction.InventoryAuthorityForLineage(ctx, root, run.requestedLineage); err != nil {
				return fmt.Errorf("inventory review authority: %w", err)
			}
		}
	}

	hydration, err := rxStatusUntrackedScope(ctx, run)
	if err != nil {
		return err
	}
	rxStatusTarget(run, hydration.pendingTerminal)
	if run.gate == reviewtransaction.GatePrePR {
		prTarget, request, err := reviewtransaction.BuildPrePRTarget(ctx, root, run.base, "", run.scope.Intended)
		var unresolved *reviewtransaction.GateTargetResolutionError
		switch {
		case err == nil:
			run.target, run.prePR = prTarget, request
		case errors.As(err, &unresolved):
			run.selector.PrePRRepresentable = false
		default:
			return fmt.Errorf("resolve negotiated pre-PR target: %w", err)
		}
	}
	run.selector.Kind = run.target.Kind

	if err := rxStatusRepositoryContextGuard(ctx, run); err != nil {
		return err
	}

	fresh, err := rxStatusAssess(ctx, run)
	if err != nil {
		return err
	}
	if run.tree != "" && run.native.Projection.BaseTree != run.tree {
		return errors.New("--base-tree does not identify an exact Git tree object")
	}
	if hydration.hydrated && (run.native.Applicability != reviewtransaction.TargetApplicabilityCurrent || run.native.LineageID != run.requestedLineage) {
		scope, err := reviewIntendedUntrackedScopeForTarget(ctx, run.builder, values.untrackedScope, values.intendedUntracked, values.expectedInventory)
		if err != nil {
			return reviewPreflightError(err)
		}
		run.scope = scope
		run.target.IntendedUntracked = append([]string{}, scope.Intended...)
		run.native, run.liveSnapshot, err = reviewtransaction.AssessTargetStatusWithSnapshot(ctx, root, reviewtransaction.TargetStatusRequest{Target: run.target, LineageID: values.lineage, PrePR: run.prePR})
		if err != nil {
			return fmt.Errorf("reassess negotiated review target: %w", err)
		}
	}
	rxStatusFrozenEmptyExclusion(run, hydration)

	native := run.native
	result := newReviewTargetStatusResultForContract(native, values.contract)
	if values.nonBlockingFindings {
		findings, err := reviewStatusNonBlockingFindings(ctx, root, native)
		if err != nil {
			return err
		}
		result.NonBlockingFindings = findings
	}
	result.intendedUntracked = run.scope
	result.committedRangeBaseRef = fresh.derivedBaseRef
	result.startOptions = run.startOptions
	result.passiveDeltaAfterAcknowledgement = fresh.passiveIdentity != "" && fresh.passiveIdentity == result.TargetIdentity && result.Action == reviewtransaction.TargetStatusActionStop
	result.acknowledgedBoundaryReachesHead = fresh.boundaryReachesHead && result.Action == reviewtransaction.TargetStatusActionStop
	result.EligibleUntrackedInventory = run.scope.Digest
	if native.Decision.FrozenReviewing || (native.Applicability == reviewtransaction.TargetApplicabilityCurrent &&
		native.State == reviewtransaction.StateReviewing &&
		native.AuthorityVersion == reviewtransaction.AuthorityVersionCompact && !run.scope.Declared) {
		run.scope.Intended = append([]string{}, result.Projection.IntendedUntracked...)
		run.scope.Declared = true
		run.scope.NeedsSelection = false
		result.intendedUntracked = run.scope
	}

	decision := result.decision
	run.selector.Kind = decision.Selector.Kind
	run.selector.Projection = decision.Selector.Projection
	run.selector.BaseRef = decision.Selector.BaseRef
	if run.selector.BaseRef == "" && decision.Selector.Kind == reviewtransaction.TargetBaseDiff {
		run.selector.BaseRef = native.Projection.BaseTree
	}
	run.selector.WorkspaceOverlay = decision.Selector.Kind == reviewtransaction.TargetBaseWorkspaceOverlay
	run.selector.Recovery = decision.RecoverySelector
	run.selector.SelectorFreeAccountingOnlyRecovery = decision.SelectorFreeAccountingOnlyRecovery

	if values.actionEligibility || values.nextTransition {
		mode, err := reviewModeStatus(ctx, root)
		if err != nil {
			return err
		}
		result.repositoryRoot = root
		result.rddMode = mode
		result.rddModeResolved = true
	}
	if native.Applicability == reviewtransaction.TargetApplicabilityCorrupted && native.Action == reviewtransaction.TargetStatusActionRepairAuthority {
		repair, err := reviewtransaction.AssessAuthorityRepairAtRepositoryRoot(ctx, root)
		if err != nil {
			return fmt.Errorf("assess classified authority repair: %w", err)
		}
		result.Repair = repair
		if plan, planErr := reviewtransaction.DeriveAuthorityDispositionPlanAtRepo(ctx, root, "", ""); planErr == nil && reviewtransaction.AdmitAuthorityDispositionClosure(plan) == nil {
			inputs := &ReviewRepairDispositionProviderInputs{PlanDigest: plan.PlanDigest, AuthorityInventoryRevision: plan.AuthorityInventoryRevision}
			if len(plan.SeedSet) > 0 {
				inputs.SeedLineageID = plan.SeedSet[0]
				inputs.SeedExpectedRevision = plan.ExpectedRevisions[plan.SeedSet[0]]
			}
			result.Disposition = inputs
		}
	}
	if values.actionEligibility {
		result.Eligibility = newReviewActionEligibility(result)
	}

	var compactAuthority *reviewStatusCompactAuthority
	if values.nextTransition {
		compactAuthority, err = rxStatusNextTransition(ctx, run, &result)
		if err != nil {
			return err
		}
		next := result.NextTransition
		reviewDisabledStop := next != nil && next.Kind == reviewNextTransitionStop && next.ReasonCode == rxReviewDisabled
		if run.scope.NeedsSelection && !reviewDisabledStop {
			collection := reviewIntendedUntrackedCollection(result, run.scope, run.runtime, run.requestedLineage)
			result.NextTransition = &collection
		}
		result.Action = reviewRootActionForTransition(result.Action, result.NextTransition)
	}
	if err := reviewStatusStartOptionsUnapplied(run.startOptions, result.NextTransition, values.contract); err != nil {
		return reviewPreflightError(err)
	}
	if next := result.NextTransition; next != nil {
		forecast := newReviewForecast(*next)
		if next.Kind == reviewNextTransitionStop && next.ReasonCode == rxNativeStopRequired &&
			result.rddMode.Enabled() &&
			native.Action == reviewtransaction.TargetStatusActionStop &&
			native.Applicability == reviewtransaction.TargetApplicabilityCurrent &&
			run.requestedLineage == native.LineageID &&
			native.Escalation != nil && native.Escalation.Cause == reviewRejectedValidatorCause &&
			len(forecast.Steps) > 0 {
			forecast.Steps[0].Description += ". " + reviewRejectedValidatorPreflightGuidance(root, rxRejectedValidatorBindingFields)
		}
		result.Forecast = &forecast
	}
	var validateErr error
	if compactAuthority != nil {
		validateErr = result.validateWithCompactAuthority(compactAuthority)
	} else {
		validateErr = result.Validate()
	}
	if validateErr != nil {
		return fmt.Errorf("validate negotiated review status: %w", validateErr)
	}
	return encodeReviewJSON(stdout, result)
}

// rxStatusSelectorRefusal checks the base, tree, overlay and committed-only
// combination of a negotiated STATUS before the repository is touched.
func rxStatusSelectorRefusal(run *rxNegotiatedStatus, values *rxStatusFlags) error {
	base, tree, overlay := run.base, run.tree, values.workspaceOverlay
	switch {
	case values.committedOnly && (base == "" || overlay):
		return errors.New("review status --committed-only requires --base-ref without --workspace-overlay; rerun `lsh review status --base-ref <ref> --committed-only`")
	case base != "" && values.committedOnlyPresent && !values.committedOnly && !overlay:
		return errors.New("review status --base-ref requires --committed-only; rerun `lsh review status --base-ref <ref> --committed-only`")
	case overlay && run.projection == reviewtransaction.ProjectionStaged && (base == "" || tree != ""):
		return errors.New("review status --workspace-overlay --projection staged requires exactly --base-ref and no --base-tree; rerun `lsh review status --base-ref <ref> --workspace-overlay --projection staged`")
	case overlay && run.projection == reviewtransaction.ProjectionWorkspace && (base != "") == (tree != ""):
		return errors.New("review status --workspace-overlay requires exactly one of --base-ref or --base-tree with --projection workspace; rerun `lsh review status --base-ref <ref> --workspace-overlay`")
	case !overlay && tree != "":
		return errors.New("review status --base-tree requires --workspace-overlay; rerun `lsh review status --base-tree <tree> --workspace-overlay`")
	case tree != "" && !validReviewGitTree(tree):
		return errors.New("review status --base-tree requires an exact Git tree object ID; rerun `lsh review status --base-tree <tree> --workspace-overlay` with the frozen tree ID")
	}
	return nil
}

// rxStatusHydration records what the explicit lineage's frozen authority
// contributed to the untracked scope and the target.
type rxStatusHydration struct {
	hydrated                  bool
	pendingTerminal           *reviewtransaction.Snapshot
	frozenEmptyCorrection     *reviewtransaction.Snapshot
	frozenCommittedEscalation *reviewtransaction.CompactRecord
	committedRange            bool
}

// rxStatusUntrackedScope resolves the intended-untracked scope, hydrating it
// from the explicit lineage's frozen authority when that lineage is resumed.
func rxStatusUntrackedScope(ctx context.Context, run *rxNegotiatedStatus) (rxStatusHydration, error) {
	values := run.values
	hydration := rxStatusHydration{committedRange: values.committedOnly}
	declared := values.rxUntrackedDeclared()
	if run.projection == reviewtransaction.ProjectionStaged {
		if declared {
			return hydration, reviewPreflightError(errors.New("staged projection does not accept intended-untracked selection; remove those flags and rerun `lsh review status --projection staged`"))
		}
		return hydration, nil
	}
	selectorless := !values.rxProvided("committed-only") && !values.rxProvided("base-ref") &&
		!values.rxProvided("workspace-overlay") && !values.rxProvided("projection")
	if run.occupied && (!declared || selectorless) {
		store, err := reviewtransaction.CompactAuthoritativeStore(ctx, run.root, run.requestedLineage)
		if err != nil {
			return hydration, fmt.Errorf("open explicit review lineage: %w", err)
		}
		record, loadErr := store.LoadContext(ctx)
		switch {
		case loadErr != nil && reviewtransaction.IsCompactAuthorityOperationalFailure(loadErr):
			return hydration, fmt.Errorf("load explicit review lineage: %w", loadErr)
		case loadErr == nil:
			if err := rxHydrateFromRecord(ctx, run, record, declared, selectorless, &hydration); err != nil {
				return hydration, err
			}
		}
	}
	if !hydration.hydrated {
		scope, err := reviewIntendedUntrackedScopeForTarget(ctx, run.builder, values.untrackedScope, values.intendedUntracked, values.expectedInventory)
		if err != nil {
			return hydration, reviewPreflightError(err)
		}
		run.scope = scope
	}
	return hydration, nil
}

// rxHydrateFromRecord applies one loaded explicit-lineage record to the
// STATUS selection: the rejected-validator committed range, the frozen
// intended-untracked list and the pending terminal target.
func rxHydrateFromRecord(ctx context.Context, run *rxNegotiatedStatus, record reviewtransaction.CompactRecord, declared, selectorless bool, hydration *rxStatusHydration) error {
	state := record.State
	if selectorless && state.InitialSnapshot.Kind == reviewtransaction.TargetBaseDiff {
		if evidence := state.EscalationEvidence(); evidence != nil && evidence.Cause == reviewRejectedValidatorCause {
			run.base = state.InitialSnapshot.BaseTree
			hydration.committedRange = true
		}
	}
	if declared {
		return nil
	}
	_, pendingApproval := reviewtransaction.PendingApprovedCompactAcknowledgement(record)
	frozen := state.CurrentSnapshot.IntendedUntracked
	resume := false
	switch {
	case state.State == reviewtransaction.StateCorrectionRequired && len(frozen) == 0:
		current := state.CurrentSnapshot
		hydration.frozenEmptyCorrection = &current
		resume = current.Kind == reviewtransaction.TargetBaseDiff && run.base == "" && !run.values.workspaceOverlay
	case state.State == reviewtransaction.StateCorrectionRequired:
		inventory, _, err := run.builder.IntendedUntrackedInventory(ctx)
		if err != nil {
			return reviewPreflightError(err)
		}
		resume = reviewUntrackedInventoryContainsSelection(inventory, frozen)
	case state.State == reviewtransaction.StateEscalated && hydration.committedRange &&
		state.InitialSnapshot.Kind == reviewtransaction.TargetBaseDiff && len(frozen) == 0:
		escalation := record
		hydration.frozenCommittedEscalation = &escalation
	}
	if pendingApproval || resume {
		run.scope = reviewIntendedUntrackedScope{Intended: append([]string{}, frozen...), Declared: true}
		current := state.CurrentSnapshot
		hydration.pendingTerminal = &current
		hydration.hydrated = true
	}
	return nil
}

// rxStatusTarget builds the requested target and the selector it starts
// from.
func rxStatusTarget(run *rxNegotiatedStatus, pendingTerminal *reviewtransaction.Snapshot) {
	overlay := run.values.workspaceOverlay
	target := reviewtransaction.Target{Kind: reviewtransaction.TargetCurrentChanges, Projection: run.projection, IntendedUntracked: append([]string{}, run.scope.Intended...)}
	if run.base != "" {
		target.Kind = reviewtransaction.TargetBaseDiff
		target.BaseRef = run.base
	}
	switch {
	case overlay:
		target.Kind = reviewtransaction.TargetBaseWorkspaceOverlay
		if run.tree != "" {
			target.BaseRef = run.tree
		}
	case pendingTerminal != nil && pendingTerminal.Kind == reviewtransaction.TargetBaseDiff && run.base == "":
		target.Kind = reviewtransaction.TargetBaseDiff
		target.BaseRef = pendingTerminal.BaseTree
	}
	run.target = target
	run.selector = reviewTransitionSelector{
		Kind:               target.Kind,
		Projection:         run.projection,
		BaseRef:            run.base,
		BaseTree:           run.tree,
		WorkspaceOverlay:   overlay,
		PrePRRepresentable: true,
	}
}

// rxStatusRepositoryContextGuard checks an explicit --repository-context
// against the lineage and repository it must belong to.
func rxStatusRepositoryContextGuard(ctx context.Context, run *rxNegotiatedStatus) error {
	handle := strings.TrimSpace(run.values.repositoryContext)
	if handle == "" {
		return nil
	}
	lineage, contract := run.requestedLineage, run.values.contract
	if lineage == "" || !run.values.nextTransition || reviewtransaction.ValidateReviewRepositoryContextHandle(handle) != nil {
		return reviewPreflightError(errors.New("review status --repository-context is only valid with --next-transition and the --lineage START issued it for; rerun the exact continuation `lsh review status --contract lsh.review-integration/v2 --next-transition --lineage <lineage> --repository-context <handle>` START returned"))
	}
	if !run.occupied {
		return reviewPreflightError(fmt.Errorf("review lineage %q is not held by repository %s; rerun the same command from the repository that owns the lineage, or name it: `lsh review status --cwd <repository> --contract %s --next-transition --lineage %s --repository-context %s`", lineage, run.root, contract, lineage, handle))
	}
	foreign, err := reviewtransaction.ExactReviewLineageForeignWorktree(ctx, run.root, lineage)
	if err != nil {
		return fmt.Errorf("inspect negotiated START lineage worktree binding: %w", err)
	}
	if foreign {
		return reviewPreflightError(fmt.Errorf("review lineage %q is held by a different worktree of repository %s (expected worktree %s); rerun the same command from the worktree that started the lineage, or name it: `lsh review status --cwd <repository> --contract %s --next-transition --lineage %s --repository-context %s`", lineage, run.root, reviewDefectReportRedactionMarker, contract, lineage, handle))
	}
	return nil
}

// rxStatusFreshFacts are the fresh-path observations the result keeps.
type rxStatusFreshFacts struct {
	derivedBaseRef      string
	passiveIdentity     string
	boundaryReachesHead bool
}

// rxStatusAssess produces the native assessment: the fresh classification
// for a target no lineage holds yet, or the held lineage's assessment.
func rxStatusAssess(ctx context.Context, run *rxNegotiatedStatus) (rxStatusFreshFacts, error) {
	var facts rxStatusFreshFacts
	root := run.root
	if !run.values.nextTransition || (run.requestedLineage != "" && run.occupied) {
		native, live, err := reviewtransaction.AssessTargetStatusWithSnapshot(ctx, root, reviewtransaction.TargetStatusRequest{Target: run.target, LineageID: run.values.lineage, PrePR: run.prePR})
		if err != nil {
			return facts, fmt.Errorf("assess negotiated review target: %w", err)
		}
		run.native, run.liveSnapshot = native, live
		return facts, nil
	}

	live, err := run.builder.BuildStoredSnapshot(ctx, run.target)
	if err != nil {
		return facts, fmt.Errorf("freeze negotiated fresh review target: %w", err)
	}
	run.liveSnapshot = live
	withoutLineage := run.requestedLineage == ""
	if withoutLineage && run.base == "" && !run.values.workspaceOverlay {
		derived, derivedTarget, outcome := reviewDerivedCommittedRangeSnapshot(ctx, root, run.builder, live, run.target)
		switch outcome {
		case derivedRangeCandidate:
			run.liveSnapshot, run.target = derived, derivedTarget
			facts.derivedBaseRef = derivedTarget.BaseRef
			run.selector = reviewTransitionSelector{
				Kind:               derivedTarget.Kind,
				Projection:         derived.Projection,
				BaseRef:            facts.derivedBaseRef,
				PrePRRepresentable: run.selector.PrePRRepresentable,
			}
		case derivedRangeBoundaryReachesHead:
			facts.boundaryReachesHead = true
		}
	}
	identity := run.liveSnapshot.Identity

	var continuation reviewtransaction.CompactRecord
	if withoutLineage {
		continuation, err = reviewStatusContinuationAuthority(ctx, root, identity, run.values.contract)
		if err != nil {
			return facts, fmt.Errorf("load pending acknowledgement for negotiated review target: %w", err)
		}
	}
	startLineageUnoccupied := false
	if continuation.State.LineageID != "" {
		native, _, err := reviewtransaction.AssessTargetStatusWithSnapshot(ctx, root, reviewtransaction.TargetStatusRequest{Target: run.target, LineageID: continuation.State.LineageID, PrePR: run.prePR})
		if err != nil {
			return facts, fmt.Errorf("assess negotiated review target: %w", err)
		}
		run.native = native
		if rxLensSelectionAlreadyFrozen(run.startOptions, continuation, native) {
			run.startOptions.LensSelection = nil
		}
	} else {
		run.native = reviewFreshAtomicTargetStatus(run.target, run.liveSnapshot)
		if withoutLineage {
			startLineage, err := reviewAtomicStartLineage(ctx, root, identity)
			if err != nil {
				return facts, fmt.Errorf("derive negotiated START lineage: %w", err)
			}
			startOccupied, err := reviewtransaction.ExactReviewLineageOccupied(ctx, root, startLineage)
			if err != nil {
				return facts, fmt.Errorf("inspect negotiated START lineage occupancy: %w", err)
			}
			startLineageUnoccupied = !startOccupied
			if startOccupied {
				terminal, _, err := reviewtransaction.AssessTargetStatusWithSnapshot(ctx, root, reviewtransaction.TargetStatusRequest{Target: run.target, LineageID: startLineage, PrePR: run.prePR})
				if err != nil {
					return facts, fmt.Errorf("assess terminal review target: %w", err)
				}
				if terminal.Applicability == reviewtransaction.TargetApplicabilityCurrent &&
					terminal.State == reviewtransaction.StateEscalated &&
					terminal.Action == reviewtransaction.TargetStatusActionStop {
					run.native = terminal
				}
			}
		}
	}

	consumed, err := reviewtransaction.CompactTargetConsumed(ctx, root, identity)
	if err != nil {
		return facts, fmt.Errorf("read terminal consumption evidence: %w", err)
	}
	switch {
	case consumed:
		rxStopNotReplayable(&run.native)
	case withoutLineage && startLineageUnoccupied && run.native.Action == reviewtransaction.TargetStatusActionStart:
		passive, lookupErr := reviewtransaction.AcknowledgedPassivePredecessor(ctx, root, run.liveSnapshot)
		switch {
		case lookupErr == nil && passive:
			rxStopNotReplayable(&run.native)
			facts.passiveIdentity = identity
		case lookupErr == nil && facts.boundaryReachesHead:
			rxStopNotReplayable(&run.native)
		}
	}
	return facts, nil
}

func rxStopNotReplayable(native *reviewtransaction.TargetStatusResult) {
	native.Action = reviewtransaction.TargetStatusActionStop
	native.Replayability = reviewtransaction.ReplayabilityNotReplayable
}

// rxLensSelectionAlreadyFrozen reports whether the declared START lens options
// are exactly the selection a reviewing recovery successor already froze.
func rxLensSelectionAlreadyFrozen(options reviewStartPreflightOptions, continuation reviewtransaction.CompactRecord, native reviewtransaction.TargetStatusResult) bool {
	selection := options.LensSelection
	state := continuation.State
	if selection == nil || state.Recovery == nil || state.State != reviewtransaction.StateReviewing {
		return false
	}
	return native.Revision == continuation.Revision &&
		native.Projection.InitialSnapshotIdentity == state.InitialSnapshot.Identity &&
		selection.Reason == state.LensSelectionReason &&
		slices.Equal(selection.Lenses, state.SelectedLenses)
}

// rxStatusFrozenEmptyExclusion lets a resumed correction, or a rejected
// committed escalation, reuse its frozen empty untracked declaration.
func rxStatusFrozenEmptyExclusion(run *rxNegotiatedStatus, hydration rxStatusHydration) {
	native := run.native
	var frozenTarget *reviewtransaction.Snapshot
	switch {
	case hydration.frozenEmptyCorrection != nil && native.State == reviewtransaction.StateCorrectionRequired:
		frozenTarget = hydration.frozenEmptyCorrection
	case hydration.frozenCommittedEscalation != nil && run.scope.NeedsSelection &&
		native.State == reviewtransaction.StateEscalated &&
		native.Revision == hydration.frozenCommittedEscalation.Revision &&
		native.Escalation != nil && native.Escalation.Cause == reviewRejectedValidatorCause &&
		run.liveSnapshot.CandidateTree == hydration.frozenCommittedEscalation.State.CurrentSnapshot.CandidateTree:
		initial := hydration.frozenCommittedEscalation.State.InitialSnapshot
		frozenTarget = &initial
	}
	// guard:population committed-correction-frozen-exclusion too-loose: only a current, stop-routed target of the bound lineage with the same kind, base, projection, and empty selection can reuse the exclusion. Validator rejection still requires the exact committed candidate above; recovery does not inherit the exclusion.
	if frozenTarget != nil && !run.scope.Declared &&
		native.Applicability == reviewtransaction.TargetApplicabilityCurrent &&
		native.LineageID == run.requestedLineage &&
		native.Action == reviewtransaction.TargetStatusActionStop &&
		native.Projection.Kind == frozenTarget.Kind &&
		native.Projection.BaseTree == frozenTarget.BaseTree &&
		facadeProjection(native.Projection.Projection) == facadeProjection(frozenTarget.Projection) &&
		len(native.Projection.IntendedUntracked) == 0 {
		run.scope.Declared = true
		run.scope.NeedsSelection = false
	}
}

// rxStatusNextTransition builds the canonical native next transition into
// result and returns the compact authority figures validation needs.
func rxStatusNextTransition(ctx context.Context, run *rxNegotiatedStatus, result *ReviewTargetStatusResult) (*reviewStatusCompactAuthority, error) {
	values, root, native := run.values, run.root, run.native
	input := reviewNextTransitionInput{
		Gate:                   run.gate,
		Successor:              values.recoverySuccessor,
		Reason:                 values.recoveryReason,
		Actor:                  values.recoveryActor,
		Authorization:          values.recoveryAuthorization,
		RecoveryInputsProvided: values.rxProvided("recovery-authorization") || values.rxProvided("recovery-actor") || values.rxProvided("recovery-reason"),
		RepairActor:            values.repairActor,
		RepairReason:           values.repairReason,
		RepairAuthorization:    values.repairAuthorization,
		Contract:               values.contract,
	}
	artifacts := []ReviewTransitionArtifact{}
	var artifactErr error
	keepFirst := func(err error) {
		if artifactErr == nil {
			artifactErr = err
		}
	}
	var compactAuthority *reviewStatusCompactAuthority

	if native.Applicability == reviewtransaction.TargetApplicabilityCurrent && native.AuthorityVersion == reviewtransaction.AuthorityVersionCompact {
		store, err := reviewtransaction.CompactAuthoritativeStore(ctx, root, native.LineageID)
		var record reviewtransaction.CompactRecord
		loaded := false
		if err != nil {
			keepFirst(err)
		} else if record, err = store.LoadContext(ctx); err != nil {
			keepFirst(err)
		} else {
			loaded = true
		}
		if loaded {
			state := record.State
			compactAuthority = &reviewStatusCompactAuthority{
				OriginalChangedLines:   state.OriginalChangedLines,
				CorrectionBudget:       state.CorrectionBudget,
				CorrectionBudgetPolicy: state.CorrectionBudgetPolicy,
			}
			if run.selector.SelectorFreeAccountingOnlyRecovery && (state.FrozenPolicyContent == nil || *state.FrozenPolicyContent == "") {
				return nil, reviewRecoveryStatusRefusal("accounting-only recovery has no frozen policy content")
			}
			phase := record.Revision
			if state.CapturePhaseRevision != "" {
				phase = state.CapturePhaseRevision
				if result.Authority != nil {
					result.Authority.CapturePhaseRevision = state.CapturePhaseRevision
				}
			}
			if _, err := state.CompactReviewView(); err != nil {
				keepFirst(fmt.Errorf("derive compact STATUS semantics from admitted authority: %w", err))
			}
			if acknowledgement, ok := reviewtransaction.PendingApprovedCompactAcknowledgement(record); ok {
				input.Acknowledgement = &acknowledgement
			}
			input.CorrectionForecasted = state.State == reviewtransaction.StateCorrectionRequired && state.ProposedCorrectionLines != nil
			releaseEligibility := func() {
				if eligibility, err := reviewtransaction.InspectCompactPristineAbandonment(ctx, root, native.LineageID); err == nil {
					input.CorrectionReleaseEligibility = &eligibility
				}
			}
			if state.State == reviewtransaction.StateCorrectionRequired && !state.CorrectionAttemptConsumed() {
				request, err := reviewtransaction.BuildCorrectionPlanRequest(state, phase)
				if err != nil {
					keepFirst(err)
					if errors.Is(err, reviewtransaction.ErrCorrectionPlanRequestUnbuildable) {
						releaseEligibility()
					}
				} else {
					input.CorrectionRequest = &request
				}
			}
			if input.CorrectionForecasted && native.Action != reviewtransaction.TargetStatusActionRecover {
				if request, err := reviewtransaction.BuildTargetedValidationRequestFromSnapshot(ctx, root, state, phase, run.liveSnapshot); err == nil {
					input.ValidationRequest = &request
					result.ValidationRequest = &request
					input.CorrectionContextBudgetExceeded = reviewCorrectionContextBudgetExhausted(ctx, root, state, phase)
					if input.CorrectionContextBudgetExceeded {
						releaseEligibility()
					}
				}
			}
			deriveContext := func(target string) {
				binding := reviewtransaction.ReviewRepositoryContextBinding{LineageID: state.LineageID, TargetIdentity: target, Revision: phase}
				handle, err := reviewtransaction.DeriveReviewRepositoryContextHandle(ctx, root, binding)
				if err != nil {
					return
				}
				input.RepositoryContext = handle
				result.RepositoryContext = &ReviewRepositoryContextReference{
					Capability:     reviewtransaction.ReviewRepositoryContextCapability,
					Handle:         handle,
					Revision:       phase,
					TargetIdentity: target,
				}
			}
			if state.State == reviewtransaction.StateCorrectionRequired || state.State == reviewtransaction.StateValidating {
				target := state.CurrentSnapshot.Identity
				if input.ValidationRequest != nil && input.ValidationRequest.CorrectionTargetIdentity != "" {
					target = input.ValidationRequest.CorrectionTargetIdentity
				}
				deriveContext(target)
			}
			discover := func() {
				discovered, err := discoverCapturedReviewerArtifacts(ctx, root, store.Dir, state, phase)
				if err != nil {
					keepFirst(err)
					return
				}
				if discovered != nil {
					artifacts = discovered
				}
				if state.State == reviewtransaction.StateReviewing && len(discovered) < len(state.SelectedLenses) {
					input.LensContextBudgetExceeded = reviewLensContextStatusBudgetExhausted(ctx, root, state, phase, run.runtime)
				}
			}
			if state.State == reviewtransaction.StateReviewing {
				input.UnachievableLensAttempts = state.UnachievableLensAttempts
				discover()
				if !input.LensContextBudgetExceeded {
					deriveContext(state.InitialSnapshot.Identity)
					rxStatusCaptureContext(ctx, root, state, phase, result, &input, keepFirst)
				}
			} else {
				discover()
			}
			if artifactErr == nil {
				rxStatusProviderRoles(ctx, run, store, state, phase, artifacts, &input, keepFirst)
			}
		}
	}

	startLineage := strings.TrimSpace(values.lineage)
	if native.Action == reviewtransaction.TargetStatusActionStart {
		lineage, err := reviewStatusStartLineage(ctx, root, result.TargetIdentity, startLineage, values.recoverySuccessor)
		if err != nil {
			return nil, fmt.Errorf("select STATUS atomic START lineage: %w", err)
		}
		startLineage = lineage
	}
	if input.LensContextBudgetExceeded || input.CorrectionContextBudgetExceeded {
		result.Action = reviewtransaction.TargetStatusActionStop
		result.Replayability = reviewtransaction.ReplayabilityManualActionRequired
		if values.actionEligibility {
			result.Eligibility = newReviewActionEligibility(*result)
		}
	}
	input.StartLineage = startLineage
	input.RuntimeAgent = run.runtime
	input.Selector = &run.selector
	input.IntendedUntracked = run.scope
	input.RDDMode = result.rddMode
	input.RDDModeResolved = result.rddModeResolved

	next := newReviewNextTransition(*result, native.SelectedLenses, artifacts, artifactErr, input)
	recoveryRendered := next.ReasonCode == rxRecoveryAuthorizationRequired || (next.Execute != nil && next.Execute.Operation == rxRecoverOperation)
	if native.Action == reviewtransaction.TargetStatusActionRecover && recoveryRendered {
		binding := ReviewTransitionBinding{LineageID: native.LineageID, Revision: native.Revision, TargetIdentity: result.TargetIdentity}
		if input.RecoveryInputsProvided && !input.recoveryAuthorized(binding) {
			return nil, reviewRecoveryStatusRefusal("explicit recovery authorization requires the complete exact successor, actor, reason, and authorization binding")
		}
		successor, err := reviewStatusRecoverySuccessor(ctx, root, binding, input.Successor)
		if err != nil {
			return nil, err
		}
		input.Successor = successor
		next = newReviewNextTransition(*result, native.SelectedLenses, artifacts, artifactErr, input)
	}
	result.NextTransition = &next
	if reviewTransitionValidationRequest(&next) == nil {
		result.ValidationRequest = nil
	}
	return compactAuthority, nil
}

// rxStatusCaptureContext freezes the reviewing authority's candidate context
// for the capture transition and stamps the frozen manifest digest.
func rxStatusCaptureContext(ctx context.Context, root string, state reviewtransaction.CompactState, phase string, result *ReviewTargetStatusResult, input *reviewNextTransitionInput, fail func(error)) {
	frozen, err := reviewtransaction.SnapshotBuilder{Repo: root}.FrozenCandidateContext(ctx, state.InitialSnapshot)
	if err != nil {
		fail(err)
		return
	}
	capture, err := newReviewCaptureContext(state, phase, frozen)
	if err != nil {
		fail(err)
		return
	}
	input.CaptureContext = capture
	if result.Frozen != nil {
		digest, err := frozenManifestDigestForProjection(frozen.ChangedPathManifest, result.Projection.Paths)
		if err != nil {
			fail(err)
			return
		}
		result.Frozen.ChangedPathManifestSHA256 = digest
	}
}

// rxStatusProviderRoles adopts the frozen runtime when none was declared and
// decides which provider role, if any, the host still has to capture.
func rxStatusProviderRoles(ctx context.Context, run *rxNegotiatedStatus, store reviewtransaction.CompactStore, state reviewtransaction.CompactState, phase string, artifacts []ReviewTransitionArtifact, input *reviewNextTransitionInput, fail func(error)) {
	root := run.root
	if run.runtime == "" {
		if adopted, err := reviewRuntimeWithImmutableTransport(string(reviewEffectiveRuntime("", state.RuntimeAgent))); err == nil {
			run.runtime = adopted
		}
	}
	host := reviewProviderCaptureRuntime(run.runtime)
	if host && state.State == reviewtransaction.StateReviewing && len(artifacts) >= len(state.SelectedLenses) {
		_, err := readCapturedProviderRefuterResult(ctx, root, store.Dir, state, phase)
		switch {
		case err == nil, errors.Is(err, errReviewProviderRefuterNotRequired):
		case errors.Is(err, errReviewProviderRefuterResultNotCaptured):
			input.ProviderRole = reviewerprovider.RoleRefuter
		default:
			fail(err)
		}
	}
	if input.ValidationRequest != nil {
		_, err := readCapturedProviderTargetedValidatorResult(ctx, root, store.Dir, state, phase)
		switch {
		case err == nil:
			input.CapturedProviderTargetedValidator = true
		case errors.Is(err, errReviewProviderTargetedValidatorResultNotCaptured):
			if host {
				input.ProviderRole = reviewerprovider.RoleTargetedValidator
			}
		case errors.Is(err, errReviewTargetedValidationInconclusive):
			if host {
				input.ProviderRole = reviewerprovider.RoleTargetedValidator
			}
			input.CapturedProviderTargetedValidatorInconclusive = true
		default:
			fail(err)
		}
	}
}

// reviewDerivedCommittedRangeSnapshot derives the committed range a clean
// working tree still has to review, optionally narrowed to the delta after an
// acknowledged boundary commit.
func reviewDerivedCommittedRangeSnapshot(ctx context.Context, root string, builder reviewtransaction.SnapshotBuilder, live reviewtransaction.Snapshot, target reviewtransaction.Target) (reviewtransaction.Snapshot, reviewtransaction.Target, reviewDerivedRangeOutcome) {
	none := func() (reviewtransaction.Snapshot, reviewtransaction.Target, reviewDerivedRangeOutcome) {
		return reviewtransaction.Snapshot{}, reviewtransaction.Target{}, derivedRangeNone
	}
	if live.Kind != reviewtransaction.TargetCurrentChanges || len(live.Paths) != 0 {
		return none()
	}
	base, err := reviewtransaction.ResolveCommittedRangeBase(ctx, root)
	if err != nil || base == "" {
		return none()
	}
	rangeTarget := reviewtransaction.Target{Kind: reviewtransaction.TargetBaseDiff, BaseRef: base, IntendedUntracked: slices.Clone(target.IntendedUntracked)}
	full, err := builder.BuildStoredSnapshot(ctx, rangeTarget)
	if err != nil || len(full.Paths) == 0 {
		return none()
	}
	boundary, found, err := reviewtransaction.AcknowledgedBoundaryCommit(ctx, root, full)
	if err == nil && found {
		if len(boundary.DeltaPaths) == 0 {
			return full, rangeTarget, derivedRangeBoundaryReachesHead
		}
		if !boundary.Passive {
			deltaTarget := reviewtransaction.Target{Kind: reviewtransaction.TargetBaseDiff, BaseRef: boundary.Commit, IntendedUntracked: slices.Clone(target.IntendedUntracked)}
			if delta, err := builder.BuildStoredSnapshot(ctx, deltaTarget); err == nil && len(delta.Paths) > 0 {
				return delta, deltaTarget, derivedRangeCandidate
			}
		}
	}
	return full, rangeTarget, derivedRangeCandidate
}

// reviewFreshStatusPreflight classifies a fresh snapshot the way START would:
// an empty base-diff or a staged overlay cannot start.
func reviewFreshStatusPreflight(snapshot reviewtransaction.Snapshot) (reviewtransaction.TargetStatusAction, reviewtransaction.Replayability) {
	stagedOverlay := snapshot.Kind == reviewtransaction.TargetBaseWorkspaceOverlay && snapshot.Projection == reviewtransaction.ProjectionStaged
	emptyBaseDiff := snapshot.Kind == reviewtransaction.TargetBaseDiff && reviewStartEmptyCandidateScope(snapshot)
	if stagedOverlay || emptyBaseDiff {
		return reviewtransaction.TargetStatusActionStop, reviewtransaction.ReplayabilityManualActionRequired
	}
	return reviewtransaction.TargetStatusActionStart, reviewtransaction.ReplayabilityNotReplayable
}

// reviewFreshAtomicTargetStatus is the status of a target no authority holds
// yet, shaped like a native assessment.
func reviewFreshAtomicTargetStatus(target reviewtransaction.Target, snapshot reviewtransaction.Snapshot) reviewtransaction.TargetStatusResult {
	action, replay := reviewFreshStatusPreflight(snapshot)
	return reviewtransaction.TargetStatusResult{
		Applicability:       reviewtransaction.TargetApplicabilityUnrelated,
		Action:              action,
		Replayability:       replay,
		TargetIdentity:      snapshot.Identity,
		CandidateLineageIDs: []string{},
		Projection: reviewtransaction.TargetProjectionStatus{
			Kind:                    snapshot.Kind,
			Projection:              facadeProjection(snapshot.Projection),
			BaseTree:                snapshot.BaseTree,
			InitialReviewTree:       snapshot.CandidateTree,
			CurrentCandidateTree:    snapshot.CandidateTree,
			PathsDigest:             snapshot.PathsDigest,
			Paths:                   append([]string{}, snapshot.Paths...),
			IntendedUntracked:       append([]string{}, snapshot.IntendedUntracked...),
			IntendedUntrackedProof:  snapshot.IntendedUntrackedProof,
			InitialSnapshotIdentity: snapshot.Identity,
			CurrentSnapshotIdentity: snapshot.Identity,
		},
		Decision: reviewtransaction.TargetStatusDecision{
			CandidateRelation:  reviewtransaction.TargetApplicabilityUnrelated,
			SemanticTransition: action,
			TargetIdentity:     snapshot.Identity,
			Selector:           target,
		},
	}
}

// reviewRecoveryStatusRefusal refuses a recovery STATUS cannot render and
// points at the authority inspection command.
func reviewRecoveryStatusRefusal(detail string) error {
	return reviewPreflightError(fmt.Errorf("%s; inspect the existing authority with the requested repository as the working directory; re-run: lsh review inspect-authority", detail))
}

// reviewStatusRecoverySuccessor picks the successor lineage a rendered
// recovery transition names and checks that it is free.
func reviewStatusRecoverySuccessor(ctx context.Context, root string, binding ReviewTransitionBinding, requested string) (string, error) {
	successor := strings.TrimSpace(requested)
	if successor == "" {
		derived, err := reviewAtomicStartLineage(ctx, root, binding.TargetIdentity)
		if err != nil {
			return "", err
		}
		successor = derived
	}
	if !validReviewIntegrationLineage(successor) || successor == binding.LineageID {
		return "", reviewRecoveryStatusRefusal("recovery successor must be a distinct canonical lineage")
	}
	stores, err := reviewtransaction.DiscoverCompactStores(ctx, root)
	if err != nil {
		return "", err
	}
	for _, store := range stores {
		record, err := store.LoadContext(ctx)
		if err != nil {
			if reviewtransaction.IsCompactAuthorityOperationalFailure(err) {
				return "", err
			}
			continue
		}
		if recovery := record.State.Recovery; recovery != nil && recovery.PredecessorLineageID == binding.LineageID {
			return "", reviewRecoveryStatusRefusal("recovery predecessor already has successor " + record.State.LineageID)
		}
	}
	occupied, err := reviewtransaction.ExactReviewLineageOccupied(ctx, root, successor)
	if err != nil {
		return "", err
	}
	if occupied {
		return "", reviewRecoveryStatusRefusal("recovery successor " + successor + " is occupied")
	}
	return successor, nil
}

// RunReviewRecover executes `review recover`: it builds a successor compact
// authority from an explicit predecessor and hands it to the core.
func RunReviewRecover(args []string, stdout io.Writer) error {
	if err := validateReviewTransitionSelectorFlagCounts(args, rxRecoverOperation); err != nil {
		return err
	}
	flags := newReviewFlagSet("review recover", stdout, rxRecoverDetails)
	cwd := flags.String("cwd", ".", "repository path")
	predecessorLineage := flags.String("predecessor-lineage", "", "explicit predecessor lineage")
	expectedRevision := flags.String("expected-predecessor-revision", "", "exact predecessor revision")
	successorLineage := flags.String("successor-lineage", "", "identifier for the successor authority this creates; you choose a new one, it only has to differ from every existing lineage")
	disposition := flags.String("disposition", "", "scope_changed, invalidated, or escalated")
	reason := flags.String("reason", "", "recovery reason")
	actor := flags.String("actor", "", "recovery actor")
	projectionFlag := flags.String("projection", "", "successor projection: workspace or staged (default: predecessor projection)")
	authorization := flags.String("maintainer-authorization", "", "exact LF-only lsh.review-recovery-authorization/v1 binding: predecessor_lineage, predecessor_revision, target_identity, optional native successor_lineage, actor, reason")
	policy := flags.String("policy", "", "optional review policy file")
	focus := flags.String("focus", "reliability", "dominant standard-risk focus; large pure documentation always uses readability")
	baseRef := flags.String("base-ref", "", "optional base revision for immutable base-to-HEAD review")
	committedOnly := flags.Bool("committed-only", false, "acknowledge that --base-ref excludes dirty tracked changes")
	workspaceOverlay := flags.Bool("workspace-overlay", false, "recover an approved base-diff into the exact staged index over --base-ref")
	releaseScope := flags.Bool("release-scope", false, "recover an approved current-changes review into the immutable HEAD first-parent release scope")
	var untrackedScope, expectedInventory reviewSingleValueFlag
	var intended reviewRepeatedPathFlag
	flags.Var(&untrackedScope, "untracked-scope", "explicit untracked scope for a current-changes successor: exclude or select (default: inherit the predecessor's frozen declaration)")
	flags.Var(&intended, "intended-untracked", "repo-relative untracked path to include; repeat for each path")
	flags.Var(&expectedInventory, "expected-untracked-inventory", "sha256 inventory digest from review status")
	if err := parseReviewFlags(flags, args); err != nil {
		return err
	}
	if reviewHelpRequested(args) {
		return nil
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected review recover argument %q", flags.Arg(0))
	}
	for _, value := range []string{*predecessorLineage, *expectedRevision, *successorLineage, *disposition} {
		if strings.TrimSpace(value) == "" {
			return errors.New("review recover requires --predecessor-lineage, --expected-predecessor-revision, --successor-lineage, and --disposition")
		}
	}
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
	rootBuilder := reviewtransaction.SnapshotBuilder{Repo: root}
	store, err := reviewtransaction.CompactAuthoritativeStore(ctx, root, *predecessorLineage)
	if err != nil {
		return err
	}
	predecessorRecord, err := store.Load()
	if err != nil {
		return fmt.Errorf("load recovery predecessor: %w", err)
	}
	predecessor := predecessorRecord.State
	initial := predecessor.InitialSnapshot
	requestedDisposition := reviewtransaction.RecoveryDisposition(*disposition)

	base := strings.TrimSpace(*baseRef)
	baseDiff := initial.Kind == reviewtransaction.TargetBaseDiff
	overlay := initial.Kind == reviewtransaction.TargetBaseWorkspaceOverlay
	explicitOverlayBase := overlay && base != "" && !*committedOnly
	staged := *workspaceOverlay
	if *releaseScope {
		if base != "" || *committedOnly || staged {
			return errors.New("--release-scope cannot be combined with --base-ref, --committed-only, or --workspace-overlay")
		}
		if requestedDisposition != reviewtransaction.RecoveryScopeChanged {
			return errors.New("--release-scope requires --disposition scope_changed")
		}
		if initial.Kind != reviewtransaction.TargetCurrentChanges {
			return errors.New("--release-scope requires a current-changes predecessor")
		}
	}
	if staged {
		invalidatedStagedOverlay := overlay && predecessor.State == reviewtransaction.StateInvalidated && initial.Projection == reviewtransaction.ProjectionStaged
		if !(baseDiff || invalidatedStagedOverlay) || base == "" || *committedOnly || strings.TrimSpace(*projectionFlag) != string(reviewtransaction.ProjectionStaged) {
			return errors.New("--workspace-overlay recovery requires a base-diff predecessor, --base-ref, and --projection staged without --committed-only")
		}
	}
	if !*releaseScope && !staged && *committedOnly != (base != "") && !explicitOverlayBase {
		return errors.New("base-diff recovery requires matching --base-ref and --committed-only")
	}

	projection := initial.Projection
	if requested := strings.TrimSpace(*projectionFlag); requested != "" {
		switch reviewtransaction.Projection(requested) {
		case reviewtransaction.ProjectionWorkspace, reviewtransaction.ProjectionStaged:
			projection = reviewtransaction.Projection(requested)
		default:
			return fmt.Errorf("unsupported review recovery projection %q", requested)
		}
	}

	currentChangesSuccessor := !*releaseScope && !*committedOnly && !staged && !overlay && !baseDiff
	intendedPaths := []string{}
	if reviewIntendedUntrackedDeclared(untrackedScope, intended, expectedInventory) {
		if !currentChangesSuccessor {
			return errors.New("intended-untracked selection requires a current-changes recovery; rerun `lsh review recover` without --untracked-scope, --intended-untracked, and --expected-untracked-inventory")
		}
		if projection == reviewtransaction.ProjectionStaged {
			return errors.New("staged projection does not accept intended-untracked selection; remove those flags and rerun `lsh review recover --projection staged`")
		}
		scope, err := reviewIntendedUntrackedScopeForTarget(ctx, rootBuilder, untrackedScope, intended, expectedInventory)
		if err != nil {
			return err
		}
		intendedPaths = scope.Intended
	} else if currentChangesSuccessor && initial.Kind == reviewtransaction.TargetCurrentChanges {
		intendedPaths, err = builder.StillUntracked(ctx, initial.IntendedUntracked)
		if err != nil {
			return err
		}
	}

	target := reviewtransaction.Target{Kind: reviewtransaction.TargetCurrentChanges, Projection: projection, IntendedUntracked: intendedPaths}
	switch {
	case *committedOnly:
		target.Kind, target.BaseRef = reviewtransaction.TargetBaseDiff, base
	case staged:
		target.Kind, target.BaseRef = reviewtransaction.TargetBaseWorkspaceOverlay, base
	case overlay:
		target.Kind, target.BaseRef = reviewtransaction.TargetBaseWorkspaceOverlay, base
		if base == "" {
			target.BaseRef = initial.BaseTree
		}
	case baseDiff:
		target.Kind, target.BaseRef = reviewtransaction.TargetBaseDiff, initial.BaseTree
	}

	var snapshot reviewtransaction.Snapshot
	switch {
	case *releaseScope:
		snapshot, err = reviewtransaction.BuildReleaseScopeSnapshot(ctx, root)
	case staged:
		snapshot, err = builder.BuildStagedWorkspaceOverlayRecovery(ctx, target)
	default:
		snapshot, err = builder.Build(ctx, target)
	}
	if err != nil {
		return err
	}
	if !*releaseScope {
		if (baseDiff || (overlay && base == "") || staged) && snapshot.BaseTree != initial.BaseTree {
			return errors.New("recovery base-ref does not match predecessor base")
		}
		if (baseDiff || overlay) && snapshot.Identity == initial.Identity {
			return errors.New("recovery scope has not changed")
		}
	}

	assessment, err := rootBuilder.AssessSnapshotRisk(ctx, snapshot)
	if err != nil {
		return err
	}
	assessment = escalateReviewStartAssessment(assessment, predecessor.AgentEscalation)
	prepareFrozenShape := requestedDisposition == reviewtransaction.RecoveryEscalated &&
		predecessor.State == reviewtransaction.StateEscalated &&
		snapshot.CandidateTree == predecessor.CurrentSnapshot.CandidateTree
	conflict := func(name string) error {
		return reviewFrozenShapeConflictRefusal(flags, name, *cwd, *predecessorLineage, *expectedRevision, *successorLineage, *disposition)
	}
	selectLenses := func(focusValue string) ([]string, error) {
		if predecessor.LensSelectionReason != "" {
			return reviewtransaction.SelectAgentReviewLenses(assessment, predecessor.SelectedLenses)
		}
		return facadeSelectedLenses(assessment, focusValue)
	}
	focusProvided := reviewFlagWasProvided(flags, "focus")
	lenses, err := selectLenses(*focus)
	if err != nil {
		if prepareFrozenShape && focusProvided {
			return conflict("--focus")
		}
		return err
	}
	policyBytes, err := facadePolicyBytes(*policy)
	if err != nil {
		return err
	}
	policyHash := facadePayloadHash(policyBytes)
	policyText := string(policyBytes)
	policyContent := &policyText
	if prepareFrozenShape {
		frozenContent := predecessor.FrozenPolicyContent
		if reviewFlagWasProvided(flags, "policy") && (policyHash != predecessor.PolicyHash || (frozenContent != nil && *frozenContent != policyText)) {
			return conflict("--policy")
		}
		if focusProvided && !slices.Equal(lenses, predecessor.SelectedLenses) {
			return conflict("--focus")
		}
		frozenFocus := "reliability"
		if len(predecessor.SelectedLenses) == 1 {
			frozenFocus = strings.TrimPrefix(predecessor.SelectedLenses[0], "review-")
		}
		live, liveErr := selectLenses(frozenFocus)
		if liveErr != nil || assessment.Level != predecessor.RiskLevel || !slices.Equal(live, predecessor.SelectedLenses) {
			// refusal:by-design world-action: repository risk classification drift requires a provider code fix before frozen-shape evidence reuse can be safe
			return errors.New("frozen recovery review shape is incompatible with current repository risk; evidence reuse cannot preserve that shape, and changing --focus or --policy cannot make it compatible")
		}
		policyHash = predecessor.PolicyHash
		policyContent = frozenContent
		lenses = slices.Clone(predecessor.SelectedLenses)
	}

	changedLines := assessment.ChangedLines
	successor, err := reviewtransaction.NewCompactState(reviewtransaction.Start{
		LineageID:            *successorLineage,
		Mode:                 reviewtransaction.ModeOrdinaryBounded,
		Generation:           predecessor.Generation + 1,
		Snapshot:             snapshot,
		PolicyHash:           policyHash,
		PolicyContent:        policyContent,
		RiskLevel:            assessment.Level,
		SelectedLenses:       lenses,
		LensSelectionReason:  predecessor.LensSelectionReason,
		OriginalChangedLines: &changedLines,
	})
	if err != nil {
		return err
	}
	if predecessor.FrozenRequestContext != nil {
		if err := successor.FreezeRequestContext(*predecessor.FrozenRequestContext); err != nil {
			return err
		}
	}
	if predecessor.AgentEscalation != nil {
		if err := successor.FreezeAgentEscalation(*predecessor.AgentEscalation); err != nil {
			return err
		}
	}

	recoveryReason, recoveryActor, recoveryAuthorization := *reason, *actor, *authorization
	shape, shapeDerivable := reviewSelfRecoveryShapeForRecover(predecessor.State, snapshot.Identity != initial.Identity)
	binding := ReviewTransitionBinding{LineageID: *predecessorLineage, Revision: *expectedRevision, TargetIdentity: snapshot.Identity}
	if !authorizationProvided {
		if !shapeDerivable {
			return errors.New("review recover requires --reason, --actor, and --maintainer-authorization for this predecessor state")
		}
		recoveryActor = reviewAuditActor(ctx, root)
		recoveryReason = reviewSelfRecoveryReason(shape)
		successorForBinding := ""
		if staged && (predecessor.State == reviewtransaction.StateApproved || predecessor.State == reviewtransaction.StateCorrectionRequired) {
			successorForBinding = *successorLineage
		}
		recoveryAuthorization = reviewTransitionRecoveryAuthorization(binding, successorForBinding, recoveryActor, recoveryReason)
	}
	if *releaseScope {
		recoveryAuthorization = reviewtransaction.ReleaseScopeRecoveryAuthorization
	} else if !staged || requestedDisposition == reviewtransaction.RecoveryEscalated {
		if recoveryAuthorization == reviewTransitionRecoveryAuthorization(binding, *successorLineage, recoveryActor, recoveryReason) {
			recoveryAuthorization = reviewTransitionRecoveryAuthorization(binding, "", recoveryActor, recoveryReason)
		}
	}

	reviewRecoverBeforePersist()
	record, err := reviewtransaction.RecoverCompactAuthority(ctx, root, reviewtransaction.CompactRecoveryRequest{
		PredecessorLineageID:        *predecessorLineage,
		ExpectedPredecessorRevision: *expectedRevision,
		Successor:                   successor,
		Disposition:                 requestedDisposition,
		Reason:                      recoveryReason,
		Actor:                       recoveryActor,
		MaintainerAuthorization:     recoveryAuthorization,
	})
	if err != nil {
		explicitCwd := ""
		if reviewFlagWasProvided(flags, "cwd") {
			explicitCwd = strings.TrimSpace(*cwd)
		}
		switch {
		case reviewtransaction.RecoveryTargetUnchanged(err):
			return reviewUnchangedRecoveryRefusal(err, explicitCwd, *predecessorLineage, *expectedRevision, *successorLineage, *disposition)
		case reviewtransaction.ApprovedRecoveryScopeUnchanged(err):
			return reviewUnchangedApprovedScopeRefusal(err, explicitCwd, *predecessorLineage, *expectedRevision, *successorLineage)
		case reviewtransaction.RecoveryPredecessorNotInvalidated(err):
			return reviewNotInvalidatedPredecessorRefusal(err, explicitCwd, *predecessorLineage, *expectedRevision, *successorLineage, predecessor.State)
		case errors.Is(err, reviewtransaction.ErrCompactRecoveryAuthorizationInexact) && authorizationProvided && shapeDerivable:
			return reviewInexactRecoveryAuthorizationRefusal(err, *predecessorLineage, *expectedRevision, *successorLineage, *disposition, reviewRecoverSelectorTokens(flags))
		}
		return err
	}
	var provenance reviewtransaction.CompactRecoveryProvenance
	if record.State.Recovery != nil {
		provenance = *record.State.Recovery
	}
	return encodeReviewJSON(stdout, ReviewRecoverResult{
		Operation:      "review/recover",
		LineageID:      record.State.LineageID,
		State:          record.State.State,
		StoreRevision:  record.Revision,
		Projection:     facadeProjection(snapshot.Projection),
		TargetIdentity: snapshot.Identity,
		Recovery:       provenance,
	})
}

// reviewRecoverCommand prints the recover command line a refusal offers.
func reviewRecoverCommand(cwd, predecessor, expected, successor, disposition string) string {
	command := reviewRunnableCommand(rxRecoverOperation) +
		" --predecessor-lineage " + predecessor +
		" --expected-predecessor-revision " + expected +
		" --successor-lineage " + successor +
		" --disposition " + disposition
	if cwd != "" {
		command += " --cwd " + reviewTransitionShellWord(cwd)
	}
	return command
}

// reviewRecoverSelectorTokens renders the target selectors that were set on
// a recover invocation, in the flag package's sorted order.
func reviewRecoverSelectorTokens(flags *flag.FlagSet) []string {
	tokens := []string{}
	flags.Visit(func(set *flag.Flag) {
		switch set.Name {
		case "projection", "base-ref", "committed-only", "workspace-overlay", "release-scope", "untracked-scope", "expected-untracked-inventory":
			tokens = append(tokens, "--"+set.Name+"="+set.Value.String())
		case "intended-untracked":
			if paths, ok := set.Value.(*reviewRepeatedPathFlag); ok {
				for _, path := range *paths {
					tokens = append(tokens, "--intended-untracked="+path)
				}
			}
		}
	})
	return tokens
}

// reviewFrozenShapeConflictRefusal refuses a --focus or --policy that
// contradicts the frozen recovery review shape.
func reviewFrozenShapeConflictRefusal(flags *flag.FlagSet, conflict, cwd, predecessor, expected, successor, disposition string) error {
	explicitCwd := ""
	if reviewFlagWasProvided(flags, "cwd") {
		explicitCwd = strings.TrimSpace(cwd)
	}
	command := reviewRecoverCommand(explicitCwd, predecessor, expected, successor, disposition)
	for _, token := range reviewRecoverSelectorTokens(flags) {
		command += " " + reviewTransitionShellWord(token)
	}
	return fmt.Errorf("%s conflicts with the frozen recovery review shape; omit --focus and --policy and use the bound lsh review recover command in the same repository context; re-run: %s", conflict, command)
}

// reviewUnchangedRecoveryRefusal explains a successor that would freeze the
// escalated predecessor's exact candidate again.
func reviewUnchangedRecoveryRefusal(cause error, cwd, predecessor, expected, successor, disposition string) error {
	return fmt.Errorf("%w: the candidate is byte-identical to the escalated predecessor, so this successor would carry the exact content whose verification failed and there is nothing to re-review; change the candidate first (apply the fix that verification asked for, and stage it if you review the staged projection), then re-run: %s",
		cause, reviewRecoverCommand(cwd, predecessor, expected, successor, disposition))
}

// reviewUnchangedApprovedScopeRefusal explains a successor that would freeze
// bytes the predecessor already approved.
func reviewUnchangedApprovedScopeRefusal(cause error, cwd, predecessor, expected, successor string) error {
	return fmt.Errorf("%w: lineage %s already approved exactly the candidate in your working tree, so this successor would re-freeze bytes that are already approved and there is nothing to re-review; %s, then re-run: %s",
		cause, predecessor, reviewChangeTheCandidate, reviewRecoverCommand(cwd, predecessor, expected, successor, string(reviewtransaction.RecoveryScopeChanged)))
}

// reviewNotInvalidatedPredecessorRefusal explains --disposition invalidated
// on a predecessor that is not invalidated.
func reviewNotInvalidatedPredecessorRefusal(cause error, cwd, predecessor, expected, successor string, state reviewtransaction.State) error {
	if state != reviewtransaction.StateApproved {
		return fmt.Errorf("%w: --disposition invalidated is only for a lineage that is already invalidated, and lineage %s is %s", cause, predecessor, state)
	}
	return fmt.Errorf("%w: --disposition invalidated is only for a lineage that is already invalidated, and lineage %s is %s; it cannot be invalidated on the way either, because its approval still covers the candidate in your working tree, so %s, then re-run with the disposition an approved predecessor accepts: %s",
		cause, predecessor, state, reviewChangeTheCandidate, reviewRecoverCommand(cwd, predecessor, expected, successor, string(reviewtransaction.RecoveryScopeChanged)))
}

// reviewInexactRecoveryAuthorizationRefusal explains a maintainer
// authorization that does not bind the derived recovery and prints the
// self-binding command with the invocation's selectors.
func reviewInexactRecoveryAuthorizationRefusal(cause error, predecessor, expected, successor, disposition string, selectors []string) error {
	command := strings.Join(append([]string{reviewRecoverCommand("", predecessor, expected, successor, disposition)}, selectors...), " ")
	return fmt.Errorf("%w: an accepted binding is the LF-joined text `lsh.review-recovery-authorization/v1` followed by one key=value line each for predecessor_lineage, predecessor_revision, target_identity (the successor target this command derived, echoed above), actor, and reason; a target derived by a status query with different selectors never binds here. This recovery shape derives its own binding, so omit --maintainer-authorization, --actor, and --reason and, with the repository as the working directory, re-run: %s",
		cause, command)
}

// RunReviewInvalidate executes `review invalidate`: a terminal invalidation of
// one pristine reviewing compact authority.
func RunReviewInvalidate(args []string, stdout io.Writer) error {
	flags := newReviewFlagSet("review invalidate", stdout, rxInvalidateDetails)
	cwd := flags.String("cwd", "", "repository path")
	lineage := flags.String("lineage", "", "explicit review lineage identifier")
	expectedRevision := flags.String("expected-revision", "", "exact current authority revision")
	reason := flags.String("reason", "", "non-empty terminal invalidation reason for a pristine reviewing authority")
	gate := flags.String("gate", "", "retained only to name the runnable `review validate --gate <gate>` alternative for an approved compact authority; performs no gate-derived invalidation")
	if err := parseReviewFlags(flags, args); err != nil {
		return err
	}
	if reviewHelpRequested(args) {
		return nil
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected review invalidate argument %q", flags.Arg(0))
	}
	if strings.TrimSpace(*cwd) == "" || strings.TrimSpace(*lineage) == "" || strings.TrimSpace(*expectedRevision) == "" {
		return errors.New("review invalidate requires --cwd, --lineage, and --expected-revision")
	}
	ctx := reviewtransaction.WithGitIdentityMemo(context.Background())
	root, err := resolveReviewMutationRoot(ctx, *cwd)
	if err != nil {
		return err
	}
	store, err := reviewtransaction.CompactAuthoritativeStore(ctx, root, *lineage)
	if err != nil {
		return err
	}
	record, err := store.Load()
	if err != nil {
		return fmt.Errorf("load explicit compact review lineage: %w", err)
	}
	state := record.State
	if state.State == reviewtransaction.StateApproved || (state.State == reviewtransaction.StateInvalidated && state.InvalidationEvidence != nil) {
		gateName := strings.TrimSpace(*gate)
		if gateName == "" {
			gateName = "<gate>"
		}
		return fmt.Errorf("review invalidate no longer performs gate-derived invalidation for lineage %q; invalidated is now a derived verdict, never a write; see it instead: lsh review validate --cwd %s --lineage %s --gate %s",
			*lineage, strings.TrimSpace(*cwd), *lineage, gateName)
	}
	trimmedReason := strings.TrimSpace(*reason)
	if trimmedReason == "" {
		return errors.New("pristine review invalidation requires --reason")
	}
	if !(state.State == reviewtransaction.StateInvalidated && state.InvalidationReason == trimmedReason) {
		if err := state.Invalidate(*reason); err != nil {
			return err
		}
	}
	revision, err := store.Replace(*expectedRevision, "review/invalidate", state)
	if err != nil {
		return err
	}
	return encodeReviewJSON(stdout, ReviewInvalidateResult{
		Operation:     "review/invalidate",
		LineageID:     state.LineageID,
		State:         state.State,
		StoreRevision: revision,
	})
}
