package cli

// The review command facade: routing of every `lsh review <verb>` call, the
// negotiated runner goroutine, the START and VALIDATE verbs, the provider wire
// shapes of reviewer, validator and refuter results, the payload hashes and the
// input readers. STATUS, RECOVER and INVALIDATE live in review_facade_exec.go.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// ---------------------------------------------------------------------------
// Constants and seam variables
// ---------------------------------------------------------------------------

// ReviewReceiptDiscoveryKind names why receipt discovery could not produce a
// governing receipt. Unit R4 classifies each kind into a failure code.
type ReviewReceiptDiscoveryKind string

const (
	ReviewReceiptMissing            ReviewReceiptDiscoveryKind = "receipt_missing"
	ReviewReceiptUnrelated          ReviewReceiptDiscoveryKind = "receipt_unrelated"
	ReviewReceiptScopeChanged       ReviewReceiptDiscoveryKind = "receipt_scope_changed"
	ReviewReceiptAmbiguous          ReviewReceiptDiscoveryKind = "receipt_ambiguous"
	ReviewAuthorityCorrupted        ReviewReceiptDiscoveryKind = "authority_corrupted"
	ReviewReceiptTargetUnresolvable ReviewReceiptDiscoveryKind = "target_unresolvable"
	ReviewGateRemoteFetchRequired   ReviewReceiptDiscoveryKind = "remote_fetch_required"
	ReviewAuthorityInventoryBusy    ReviewReceiptDiscoveryKind = "inventory_busy"
	ReviewAuthorityLockUnverifiable ReviewReceiptDiscoveryKind = "lock_holder_unverifiable"
)

// ReviewStartConsentDeclinedThisCandidate is the consent value of a START the
// operator declined for the exact frozen candidate.
const ReviewStartConsentDeclinedThisCandidate = "declined_this_candidate"

const reviewStartEmptyCandidateHint = "the candidate has no pending changes; already-committed work can be reviewed by rerunning review start with --base-ref <commit> naming the base to compare against"

const reviewStartTargetRequiresContractReason = "review start --target requires --contract " + ReviewIntegrationContractV2

const reviewStartConsentRequiresContractReason = "review start --consent requires the negotiated form; rerun as lsh review start --contract " + ReviewIntegrationContractV2 + " with the bound --target and --projection"

const reviewStartConsentValueReason = "review start --consent accepts exactly relay, granted, or declined (or granted-session when a Claude Code session is resolved); rerun lsh review start with one of those values"

const reviewTraceRetryGuidance = "rerun the same command with a writable --trace path; the authority is already committed and an identical retry is idempotent"

// reviewUndeclaredRuntimeIdentitySlot is the placeholder narration binds to
// the caller's runtime or removes; it is never a literal runtime identity.
const reviewUndeclaredRuntimeIdentitySlot = "<your-runtime-identity>"

const reviewDisabledUnmanagedReason = "receipt-driven development is disabled and no receipt governs this candidate, so delivery follows ordinary repository policy"

const reviewEnabledUnmanagedReason = "review enforcement is enabled but no review authority governs this candidate, so delivery follows ordinary repository policy"

// facadeReviewPolicy is the native bounded policy frozen when START is given
// no --policy file. Its hash is pinned by other units.
const facadeReviewPolicy = "lsh native bounded review policy.\n" +
	"\n" +
	"Only candidate-caused BLOCKER or CRITICAL findings may require correction. Pre-existing and base-only findings are follow-ups. One correction is bounded by the frozen original scope. Gates are informational and unmanaged; ordinary repository policy decides delivery.\n"

// reviewFacadeStartOperationTimeout bounds a negotiated START, which freezes
// and renders the whole candidate.
const reviewFacadeStartOperationTimeout = 120 * time.Second

// reviewFacadeOperationTimeout bounds every other negotiated operation. Tests
// reassign it.
var reviewFacadeOperationTimeout = 25 * time.Second

// reviewFacadeCommandRunner runs one negotiated verb. Tests reassign it.
var reviewFacadeCommandRunner = runReviewCommandContext

// reviewFacadeBuildStartSnapshot freezes the START candidate.
var reviewFacadeBuildStartSnapshot = func(ctx context.Context, builder reviewtransaction.SnapshotBuilder, target reviewtransaction.Target) (reviewtransaction.Snapshot, error) {
	return builder.Build(ctx, target)
}

// renderReviewStartFrozenCandidateContext renders the reviewer context a
// negotiated START publishes with its lenses.
var renderReviewStartFrozenCandidateContext = func(ctx context.Context, builder reviewtransaction.SnapshotBuilder, snapshot reviewtransaction.Snapshot) (reviewtransaction.FrozenCandidateContext, error) {
	return builder.FrozenCandidateContext(ctx, snapshot)
}

var (
	// errFacadeArtifactManifestInputNotRegular has no caller; its text stays
	// pinned by the refusal baseline.
	errFacadeArtifactManifestInputNotRegular = errors.New("artifact manifest input must be a regular file")

	// refusal:by-design world-action: the exit is restoring validator access to the frozen trees, not a command
	errReviewTargetedValidationInconclusive = errors.New("targeted validation is inconclusive")
)

// ---------------------------------------------------------------------------
// Result types
// ---------------------------------------------------------------------------

// ReviewFacadeStartResult is the plain START document.
type ReviewFacadeStartResult struct {
	Operation        string                       `json:"operation"`
	Action           string                       `json:"action"`
	LensesRequired   bool                         `json:"lenses_required"`
	LineageID        string                       `json:"lineage_id"`
	State            reviewtransaction.State      `json:"state"`
	RiskLevel        reviewtransaction.RiskLevel  `json:"risk_level"`
	SelectedLenses   []string                     `json:"selected_lenses"`
	LensBindings     []ReviewFacadeLensBinding    `json:"lens_bindings"`
	Projection       reviewtransaction.Projection `json:"projection"`
	TargetMode       reviewtransaction.TargetKind `json:"target_mode,omitempty"`
	TargetIdentity   string                       `json:"target_identity,omitempty"`
	BaseTree         string                       `json:"base_tree,omitempty"`
	CandidateTree    string                       `json:"candidate_tree,omitempty"`
	ChangedFiles     int                          `json:"changed_files"`
	ChangedLines     int                          `json:"changed_lines"`
	CorrectionBudget int                          `json:"correction_budget"`
	RiskEvidence     []string                     `json:"risk_evidence,omitempty"`
	Hint             string                       `json:"hint,omitempty"`
	Consent          string                       `json:"consent,omitempty"`
	Acknowledgement  *ReviewTransitionExecution   `json:"acknowledgement,omitempty"`
	Trace            *ReviewTraceOutcome          `json:"trace,omitempty"`
}

// ReviewFacadeLensBinding binds one selected lens to its order and the prefix
// its finding identifiers carry.
type ReviewFacadeLensBinding struct {
	Lens            string `json:"lens"`
	Order           int    `json:"order"`
	FindingIDPrefix string `json:"finding_id_prefix"`
}

// ReviewTraceOutcome reports what happened to the optional trace entry. The
// requested path is published only as a hash.
type ReviewTraceOutcome struct {
	RequestedPath     string `json:"requested_path,omitempty"`
	Persisted         bool   `json:"persisted"`
	ErrorClass        string `json:"error_class,omitempty"`
	CommittedRevision string `json:"committed_revision,omitempty"`
	EventIdentity     string `json:"event_identity,omitempty"`
	Retry             string `json:"retry,omitempty"`
}

type reviewUnmanagedGateContext struct {
	Gate reviewtransaction.GateKind `json:"gate"`
}

// reviewUnmanagedGateResult is the non-deciding VALIDATE document.
type reviewUnmanagedGateResult struct {
	Schema   string                        `json:"schema"`
	Result   reviewtransaction.GateResult  `json:"result"`
	Allowed  bool                          `json:"allowed"`
	Action   string                        `json:"action"`
	Reason   string                        `json:"reason"`
	Context  reviewUnmanagedGateContext    `json:"context"`
	Delivery reviewtransaction.RDDDelivery `json:"delivery"`
}

// ---------------------------------------------------------------------------
// Typed errors
// ---------------------------------------------------------------------------

// ReviewReceiptDiscoveryError carries a receipt discovery failure to the
// failure classifier.
type ReviewReceiptDiscoveryError struct {
	Kind                       ReviewReceiptDiscoveryKind
	Category                   string
	Candidates                 []string
	Context                    *reviewtransaction.GateContext
	Detail                     string
	DeterministicallyStaleOnly bool
}

func (err *ReviewReceiptDiscoveryError) Error() string {
	var text string
	switch err.Kind {
	case ReviewReceiptMissing:
		text = "no terminal review receipt exists for gate validation"
	case ReviewReceiptUnrelated:
		text = "no approved review receipt covers this candidate; review it with lsh review start"
	case ReviewReceiptScopeChanged:
		text = "terminal review receipts do not exactly match the live gate target"
	case ReviewReceiptAmbiguous:
		if err.DeterministicallyStaleOnly {
			text = "no terminal review receipt governs this candidate"
			if len(err.Candidates) > 0 {
				text += "; review it directly with lsh review start, or optionally recover a prior lineage instead: " + strings.Join(err.Candidates, ", ")
			}
		} else {
			text = "multiple terminal review receipts require explicit target selection"
			if len(err.Candidates) > 0 {
				text += "; select one with lsh review validate --lineage <id>, from: " + strings.Join(err.Candidates, ", ")
			}
		}
	case ReviewAuthorityCorrupted:
		text = "complete review authority inventory is unavailable or corrupted"
	case ReviewReceiptTargetUnresolvable:
		text = "review gate target could not be resolved"
	case ReviewGateRemoteFetchRequired:
		text = "advertised publication base commit is not available locally"
	case ReviewAuthorityInventoryBusy:
		text = "review authority store is busy"
	case ReviewAuthorityLockUnverifiable:
		text = "review authority store lock records a holder this host cannot verify"
	default:
		text = "review receipt discovery failed"
	}
	if err.Detail != "" {
		text += ": " + err.Detail
	}
	return text
}

// reviewStartContextError reports that START could not render the frozen
// reviewer context, before or after its authority was selected.
type reviewStartContextError struct {
	AuthoritySelected bool
	LineageID         string
	StoreRevision     string
	Cause             error
}

func (err *reviewStartContextError) Error() string {
	var text string
	if err.AuthoritySelected {
		text = fmt.Sprintf("render frozen context for selected durable START authority %q at revision %s: %v", err.LineageID, err.StoreRevision, err.Cause)
	} else {
		text = fmt.Sprintf("render frozen context before START authority creation for %q: %v", err.LineageID, err.Cause)
	}
	if remedy := reviewStartContextBoundRemedy(err.Cause); remedy != "" {
		text += ". " + remedy
	}
	return text
}

func (err *reviewStartContextError) Unwrap() error {
	return err.Cause
}

// reviewStartContextBoundRemedy explains a reviewer-context size overflow, or
// returns "" for any other cause.
func reviewStartContextBoundRemedy(cause error) string {
	var limit *reviewtransaction.GitOutputLimitError
	if !errors.As(cause, &limit) {
		return ""
	}
	var lead string
	if limit.Actual <= 0 {
		lead = fmt.Sprintf("It exceeds the %d-byte", limit.Limit)
	} else {
		lead = fmt.Sprintf("It renders %d bytes against a %d-byte", limit.Actual, limit.Limit)
	}
	return lead + " reviewer-context bound; review this change as smaller candidates that each render under it."
}

// reviewStartContextFailureMessage joins a headline and an optional remedy.
func reviewStartContextFailureMessage(headline, remedy string) string {
	if remedy == "" {
		return headline
	}
	return headline + " " + remedy
}

// reviewCompactFacadeLineageAbsentError reports that no compact lineage could
// be found for a capture command.
type reviewCompactFacadeLineageAbsentError struct {
	LineageID string
}

func (err *reviewCompactFacadeLineageAbsentError) Error() string {
	if err.LineageID == "" {
		return "no discoverable compact facade review lineage found; run lsh review start to begin one"
	}
	return fmt.Sprintf("no compact facade review lineage %q was found; run lsh review start --lineage %s to begin a fresh compact review", err.LineageID, err.LineageID)
}

func reviewCompactFacadeLineageAbsent(lineageID string) error {
	return &reviewCompactFacadeLineageAbsentError{LineageID: strings.TrimSpace(lineageID)}
}

// ---------------------------------------------------------------------------
// Routing
// ---------------------------------------------------------------------------

const r1RootUsage = "Usage: lsh review <acknowledge-approved|capture-result|capture-correction-plan|capture-refuter|capture-unachievable|capture-validation|lens-context|capabilities|assess|start|validate|status|run|repair|invalidate|abandon|recover|reclaim|store-reset|inspect-authority|inspect-candidate|reopen-results|schema> [flags]\n\n" +
	"Ordinary review facade; repository scope, authority, canonical artifacts, and lifecycle transitions are derived by Go. Provider transports relay opaque bytes only; Go materializes, admits, captures, and closes review on its final causal event. Generic review recover remains unchanged. Use review repair --preflight to inspect damaged authority and its leaf disposition plan. Manage the remembered 'Review and allow this session' consent answer with review consent <status|revoke>."

// RunReview is the entry point of every `lsh review <verb>` invocation that
// internal/app hands over.
func RunReview(args []string, stdout io.Writer) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		_, err := fmt.Fprintln(stdout, r1RootUsage)
		return err
	}

	operation, negotiated, failure := reviewIntegrationFailureRoute(args)
	if failure != nil {
		if err := emitReviewIntegrationFailure(stdout, *failure); err != nil {
			return err
		}
		return newReviewIntegrationFailureError(*failure, nil)
	}

	if !negotiated {
		if row, ok := reviewCollectCaptureOperationByCommand(args[0]); ok {
			return runReviewCollectCaptureCommand(row.Operation, args, stdout)
		}
		err := runReviewCommandContext(reviewtransaction.WithGitIdentityMemo(context.Background()), args, stdout)
		if err == nil {
			return nil
		}
		return reviewAppendUnexpectedFaultDefectClause(context.Background(), operation, args[1:], err)
	}

	return r1RunNegotiated(operation, args, stdout)
}

// r1RunNegotiated runs a negotiated verb in its own goroutine under the
// operation deadline. The verb writes into a private buffer that reaches
// stdout only on success; any failure becomes exactly one failure envelope.
func r1RunNegotiated(operation string, args []string, stdout io.Writer) error {
	ctx, cancel := context.WithTimeout(context.Background(), reviewFacadeOperationDeadline(operation, args[1:]))
	defer cancel()
	ctx = reviewtransaction.WithGitIdentityMemo(ctx)

	var timings *reviewtransaction.StatusPhaseTimings
	if operation == "review.status" && reviewStatusPhaseTimingsEnabled(args[1:]) {
		timings = reviewtransaction.NewStatusPhaseTimings()
		ctx = reviewtransaction.WithStatusPhaseTimings(ctx, timings)
	}

	row, _ := reviewIntegrationOperationByName(operation)
	joinOnTimeout := row.JoinOnTimeout && reviewIntegrationOperationMutates(row, args[1:])

	var buffer bytes.Buffer
	// Capacity 1: the single send never blocks, so a runner abandoned at the
	// deadline still finishes on its own and nothing has to wait for it.
	results := make(chan error, 1)
	runner := reviewFacadeCommandRunner
	go func() {
		results <- runner(ctx, args, &buffer)
	}()

	var runErr error
	select {
	case runErr = <-results:
		if runErr == nil {
			runErr = ctx.Err()
		}
	case <-ctx.Done():
		if joinOnTimeout {
			runErr = <-results
			if runErr == nil {
				runErr = ctx.Err()
			}
		} else {
			runErr = ctx.Err()
		}
	}

	if timings != nil {
		emitReviewStatusPhaseTimings(timings)
	}

	if runErr == nil {
		_, err := io.Copy(stdout, &buffer)
		return err
	}

	if timings != nil {
		runErr = fmt.Errorf("%w (%s)", runErr, timings.Snapshot().FormatSummary())
	}
	failure := newReviewIntegrationFailure(operation, args[1:], runErr)
	clause := reviewUnexpectedFaultDefectReportClause(ctx, operation, args[1:], failure)
	if err := emitReviewIntegrationFailure(stdout, failure); err != nil {
		return err
	}
	typed := newReviewIntegrationFailureError(failure, runErr)
	typed.defectReportClause = clause
	return typed
}

// reviewFacadeOperationDeadline picks the deadline of a negotiated operation.
// The argument list does not influence it.
func reviewFacadeOperationDeadline(operation string, _ []string) time.Duration {
	if operation == "review.start" {
		return reviewFacadeStartOperationTimeout
	}
	return reviewFacadeOperationTimeout
}

// runReviewCollectCaptureCommand runs one collect-capture verb and answers
// every refusal with a failure envelope, keeping the native text on the
// returned error.
func runReviewCollectCaptureCommand(operation string, args []string, stdout io.Writer) error {
	var buffer bytes.Buffer
	runErr := runReviewCommand(args, &buffer)
	if runErr == nil {
		_, err := io.Copy(stdout, &buffer)
		return err
	}

	failure := newReviewIntegrationFailure(operation, args[1:], runErr)
	clause := reviewUnexpectedFaultDefectReportClause(context.Background(), operation, args[1:], failure)
	emitErr := emitReviewIntegrationFailure(stdout, failure)
	typed := newReviewIntegrationFailureError(failure, runErr)
	typed.defectReportClause = clause
	typed.operatorMessage = runErr.Error()
	if emitErr != nil {
		return errors.Join(typed, emitErr)
	}
	return typed
}

// runReviewCommandContext dispatches the verbs that need a context and falls
// back to runReviewCommand for the rest.
func runReviewCommandContext(ctx context.Context, args []string, stdout io.Writer) error {
	switch args[0] {
	case "start":
		return runReviewFacadeStart(ctx, args[1:], stdout)
	case "status":
		return runReviewStatus(ctx, args[1:], stdout)
	case "repair":
		return runReviewRepair(ctx, args[1:], stdout)
	case "validate":
		return runReviewFacadeValidateNonDeciding(ctx, args[1:], stdout)
	}
	return runReviewCommand(args, stdout)
}

// runReviewCommand dispatches the verbs that run without a context.
func runReviewCommand(args []string, stdout io.Writer) error {
	switch args[0] {
	case "assess":
		return RunReviewAssess(args[1:], stdout)
	case "capture-result":
		return RunReviewCaptureResult(args[1:], stdout)
	case "capture-correction-plan":
		return RunReviewCaptureCorrectionPlan(args[1:], stdout)
	case "capture-refuter":
		return RunReviewCaptureRefuter(args[1:], stdout)
	case "capture-validation":
		return RunReviewCaptureValidation(args[1:], stdout)
	case "capture-unachievable":
		return RunReviewCaptureUnachievable(args[1:], stdout)
	case "acknowledge-approved":
		return RunReviewAcknowledgeApproved(args[1:], stdout)
	case "run":
		return RunReviewRun(args[1:], stdout)
	case "inspect-candidate":
		return RunReviewInspectCandidate(args[1:], stdout)
	case "lens-context":
		return RunReviewLensContext(args[1:], stdout)
	case "capabilities":
		return RunReviewCapabilities(args[1:], stdout)
	case "invalidate":
		return RunReviewInvalidate(args[1:], stdout)
	case "abandon":
		return RunReviewAbandon(args[1:], stdout)
	case "recover":
		return RunReviewRecover(args[1:], stdout)
	case "reclaim":
		return RunReviewReclaim(args[1:], stdout)
	case "store-reset":
		return RunReviewStoreReset(args[1:], stdout)
	case "inspect-authority":
		return RunReviewInspectAuthority(args[1:], stdout)
	case "reopen-results":
		return RunReviewReopenResults(args[1:], stdout)
	case "schema":
		return RunReviewSchema(args[1:], stdout)
	case "stop-hook":
		return RunReviewStopHook(args[1:], stdout)
	}
	return fmt.Errorf("unknown review command %q", args[0])
}

// ---------------------------------------------------------------------------
// review start
// ---------------------------------------------------------------------------

// runReviewFacadeStart freezes the candidate, asks for consent when needed,
// and creates or replays its compact authority.
func runReviewFacadeStart(ctx context.Context, args []string, stdout io.Writer) error {
	flags := newReviewFlagSet("review start", stdout, "Freeze live Git scope and derive the bounded review tier, lenses, and correction budget.")
	cwd := flags.String("cwd", ".", "repository path")
	contract := flags.String("contract", "", "optional negotiated review integration contract")
	agent := flags.String("agent", "", "generated active runtime identity for negotiated lifecycle routing")
	targetFlag := flags.String("target", "", "exact frozen target identity for negotiated START")
	targetEvidence := flags.String("target-evidence", "", "self-describing negotiated candidate evidence (v1:kind:projection:base_tree:candidate_tree:paths_digest) bound to --target, so a stale refusal names the truthful cause (#4494)")
	lineage := flags.String("lineage", "", "optional explicit review lineage identifier")
	policy := flags.String("policy", "", "optional review policy file; the native bounded policy is used by default")
	requestContext := flags.String("request-context", "", "optional file with the verbatim request or feature specs this candidate was built for, plus an optional `## Verify` section with per-spec verdicts and probes; frozen with the review and shown to every lens")
	escalateItem := flags.String("escalate-item", "", "raise the risk to high by citing one high-risk item (1-6), exactly like review assess; never lowers a tier and is frozen with the review")
	escalateReason := flags.String("escalate-reason", "", "one-line reason for --escalate-item")
	lensesFlag := flags.String("lenses", "", "comma-separated 4R lenses the agent selected for what it touched and how (risk, resilience, readability, reliability); replaces --focus and is frozen with the authority")
	lensesReason := flags.String("lenses-reason", "", "one-line reason for --lenses")
	focus := flags.String("focus", "reliability", "dominant standard-risk focus: risk, resilience, readability, or reliability; large pure documentation always uses readability")
	baseRef := flags.String("base-ref", "", "optional base revision for immutable base-to-HEAD review")
	projectionFlag := flags.String("projection", "workspace", "candidate projection: workspace or staged; staged base-diff records post-commit delivery provenance")
	committedOnly := flags.Bool("committed-only", false, "acknowledge that --base-ref excludes dirty tracked changes")
	workspaceOverlay := flags.Bool("workspace-overlay", false, "include branch commits and the live workspace over --base-ref")
	trace := flags.String("trace", "", "optional diagnostic operation metadata trace path")
	consent := flags.String("consent", "", "negotiated consent declaration: relay to receive the typed blocking consent question, granted, granted-session (review and allow this Claude Code session) or declined to answer it for the exact frozen candidate")
	locale := flags.String("locale", "", "optional consent-envelope locale: en or es")
	var untrackedScope reviewSingleValueFlag
	flags.Var(&untrackedScope, "untracked-scope", "explicit untracked scope: exclude or select")
	var intendedUntracked reviewRepeatedPathFlag
	flags.Var(&intendedUntracked, "intended-untracked", "repo-relative untracked path to include; repeat for each path")
	var expectedInventory reviewSingleValueFlag
	flags.Var(&expectedInventory, "expected-untracked-inventory", "sha256 inventory digest from review status")

	if err := parseReviewFlags(flags, args); err != nil {
		return err
	}
	if reviewHelpRequested(args) {
		return nil
	}
	if flags.NArg() > 0 {
		return reviewPreflightError(fmt.Errorf("unexpected review start argument %q", flags.Arg(0)))
	}

	negotiated, err := reviewIntegrationNegotiation(flags, *contract)
	if err != nil {
		return err
	}

	// Transport admission runs before the route check (a pinned oddity): a
	// single unknown runtime is refused here even on the plain route.
	agentCount := reviewRuntimeAgentCount(args)
	if agentCount == 1 {
		if err := authorizeReviewTransportCapability(*agent); err != nil {
			return reviewPreflightRefusal(reviewTransportCapabilityUnsupportedReason, err)
		}
	}
	var startRuntime model.AgentID
	if negotiated && agentCount > 0 {
		if agentCount != 1 {
			// refusal:by-design world-action: an ambiguous runtime identity cannot safely select a review transport
			return reviewPreflightRefusal(reviewImmutableTransportUnsupportedReason, errors.New("negotiated START requires exactly one generated runtime identity"))
		}
		runtime, err := reviewRuntimeWithImmutableTransport(*agent)
		if err != nil {
			return reviewPreflightRefusal(reviewImmutableTransportUnsupportedReason, err)
		}
		startRuntime = runtime
	}

	evidenceToken := strings.TrimSpace(*targetEvidence)
	if err := validateReviewStartBinding(args, negotiated, *targetFlag, *projectionFlag, *baseRef, *lineage, *committedOnly, *workspaceOverlay, *consent, *locale, evidenceToken); err != nil {
		return reviewPreflightError(err)
	}

	requestContextSource := strings.TrimSpace(*requestContext)
	requestContextContent, err := reviewRequestContextContent(*requestContext)
	if err != nil {
		return reviewPreflightError(err)
	}
	escalation, err := parseReviewStartEscalation(args, *escalateItem, *escalateReason)
	if err != nil {
		return reviewPreflightError(err)
	}
	selection, err := parseReviewStartLensSelection(args, *lensesFlag, *lensesReason)
	if err != nil {
		return reviewPreflightError(err)
	}

	consentMode := reviewStartConsentMode(strings.TrimSpace(*consent))
	consentLocale, err := normalizeReviewConsentLocale(*locale)
	if err != nil {
		return reviewPreflightError(err)
	}

	root, err := reviewtransaction.PrepareReviewRepositoryRoot(ctx, *cwd)
	if err != nil {
		return fmt.Errorf("resolve review repository root: %w", err)
	}
	builder := reviewtransaction.SnapshotBuilder{Repo: root}

	projection := reviewtransaction.Projection(strings.TrimSpace(*projectionFlag))
	if projection != reviewtransaction.ProjectionWorkspace && projection != reviewtransaction.ProjectionStaged {
		return fmt.Errorf("unsupported review projection %q", *projectionFlag)
	}

	trimmedBaseRef := strings.TrimSpace(*baseRef)
	if *workspaceOverlay && (trimmedBaseRef == "" || *committedOnly || projection != reviewtransaction.ProjectionWorkspace) {
		return errors.New("--workspace-overlay requires --base-ref with workspace projection and is incompatible with --committed-only")
	}
	if trimmedBaseRef != "" && !*workspaceOverlay {
		dirty, err := builder.HasDirtyTrackedChanges(ctx)
		if err != nil {
			return fmt.Errorf("detect dirty tracked changes for committed review: %w", err)
		}
		if dirty && !*committedOnly {
			return errors.New("review start with --base-ref omits dirty tracked changes; rerun with --committed-only to acknowledge committed-only review scope")
		}
	}

	var scope reviewIntendedUntrackedScope
	intended := []string{}
	if projection == reviewtransaction.ProjectionStaged {
		if reviewIntendedUntrackedDeclared(untrackedScope, intendedUntracked, expectedInventory) {
			return reviewPreflightError(errors.New("staged projection does not accept intended-untracked selection; remove those flags and rerun `lsh review start --projection staged`"))
		}
	} else {
		scope, err = reviewIntendedUntrackedScopeForTarget(ctx, builder, untrackedScope, intendedUntracked, expectedInventory)
		if err != nil {
			return reviewPreflightError(err)
		}
		if scope.NeedsSelection {
			return reviewPreflightError(reviewIntendedUntrackedSelectionRequired(scope))
		}
		intended = scope.Intended
	}

	target := reviewtransaction.Target{Kind: reviewtransaction.TargetCurrentChanges, Projection: projection, IntendedUntracked: intended}
	if trimmedBaseRef != "" {
		target.Kind = reviewtransaction.TargetBaseDiff
		target.BaseRef = trimmedBaseRef
		if *workspaceOverlay {
			target.Kind = reviewtransaction.TargetBaseWorkspaceOverlay
		}
	}

	snapshot, err := reviewFacadeBuildStartSnapshot(ctx, builder, target)
	if err != nil {
		return &reviewStartContextError{Cause: err}
	}
	if negotiated && snapshot.Identity != *targetFlag {
		return reviewNegotiatedStaleTargetRefusal(*targetFlag, evidenceToken, snapshot, consentMode, root)
	}
	if reviewStartEmptyCandidateScope(snapshot) {
		return reviewPreflightRefusal(reviewPreflightEmptyCandidateReason, errors.New(reviewStartEmptyCandidateHint))
	}

	assessment, err := builder.AssessSnapshotRisk(ctx, snapshot)
	if err != nil {
		return fmt.Errorf("classify facade review target: %w", err)
	}
	assessment = escalateReviewStartAssessment(assessment, escalation)

	lenses, focusErr := facadeSelectedLenses(assessment, *focus)
	if selection != nil {
		lenses, err = reviewtransaction.SelectAgentReviewLenses(assessment, selection.Lenses)
		if err != nil {
			return reviewPreflightError(fmt.Errorf("%w; omit --lenses for a candidate without review lenses, or %s", err, reviewLensSelectionRerun))
		}
	} else if focusErr != nil {
		return focusErr
	}

	if !negotiated && target.Kind != reviewtransaction.TargetCurrentChanges && len(lenses) > 0 {
		rest := strings.TrimPrefix(reviewNegotiatedStartCommand(snapshot, *agent), "lsh review start ")
		return reviewPreflightRefusal(reviewPreflightDirectRouteUncompletableReason, fmt.Errorf("review start without --contract cannot produce a completable review because its %d selected lens(es) require repository_context, which only the negotiated contract form publishes; rerun with `lsh review start %s` instead", len(lenses), rest))
	}

	trimmedLineage := strings.TrimSpace(*lineage)
	trimmedPolicy := strings.TrimSpace(*policy)
	trimmedTrace := strings.TrimSpace(*trace)
	prepare := func() (reviewtransaction.CompactAtomicStartRequest, error) {
		request, err := prepareReviewFacadeCompactAtomicStartFor(ctx, root, trimmedLineage, trimmedPolicy, target, snapshot, assessment, assessment.ChangedLines, lenses, reviewLensSelectionReason(selection), startRuntime)
		if err != nil {
			return reviewtransaction.CompactAtomicStartRequest{}, reviewPreflightError(fmt.Errorf("prepare compact atomic facade review: %w", err))
		}
		if requestContextContent != "" {
			if err := request.State.FreezeRequestContext(requestContextContent); err != nil {
				return reviewtransaction.CompactAtomicStartRequest{}, reviewPreflightError(fmt.Errorf("freeze review request context: %w", err))
			}
			request.Binding.RequestContextHash = request.State.RequestContextHash
		}
		if escalation != nil {
			if err := request.State.FreezeAgentEscalation(*escalation); err != nil {
				return reviewtransaction.CompactAtomicStartRequest{}, reviewPreflightError(fmt.Errorf("freeze review agent escalation: %w", err))
			}
			frozen := *escalation
			request.Binding.AgentEscalation = &frozen
		}
		request.Binding.LensSelectionReason = request.State.LensSelectionReason
		if trimmedLineage != "" {
			if _, record, err := discoverCompactFacadeReview(ctx, root, trimmedLineage, false); err == nil {
				request.AdoptFrozenLensSelection(record)
			}
		}
		request.TracePath = trimmedTrace
		if err := reviewLensContextCompactAtomicStartBudgetRefusal(ctx, root, request); err != nil {
			return reviewtransaction.CompactAtomicStartRequest{}, err
		}
		return request, nil
	}

	request, err := authorizeReviewStart(ctx, root, assessment, consentMode, negotiated, *agent, prepare)
	if err != nil {
		switch {
		case errors.Is(err, errReviewConsentQuestionRequired):
			followUp := reviewConsentFollowUpBase(*cwd, snapshot.Identity, formatReviewTargetEvidence(snapshot), projection, trimmedLineage, trimmedBaseRef, trimmedPolicy, strings.TrimSpace(*focus), trimmedTrace, *committedOnly, *workspaceOverlay, *contract, *agent, strings.TrimSpace(*locale), scope) +
				reviewRequestContextFollowUpArgument(requestContextSource) +
				reviewEscalationFollowUpArguments(escalation) +
				reviewLensSelectionFollowUpArguments(selection)
			question, err := newReviewIntegrationConsentResult(snapshot, assessment, followUp, *agent, consentLocale)
			if err != nil {
				return err
			}
			return encodeReviewJSON(stdout, question)
		case errors.Is(err, errReviewDeclinedForCandidate):
			if negotiated && consentMode != reviewConsentModeDeclined {
				return err
			}
			return encodeReviewJSON(stdout, reviewFacadeStartDeclinedResult(snapshot, assessment))
		}
		return err
	}

	var frozenContext *reviewtransaction.FrozenCandidateContext
	if negotiated && len(request.Binding.SelectedLenses) > 0 {
		rendered, err := renderReviewStartFrozenCandidateContext(ctx, builder, snapshot)
		if err != nil {
			return &reviewStartContextError{LineageID: request.Binding.LineageID, Cause: err}
		}
		frozenContext = &rendered
	}

	if err := builder.ValidateLiveSnapshot(ctx, snapshot); err != nil {
		return reviewPreflightRefusal(reviewPreflightStaleTargetReason, fmt.Errorf("frozen review target changed before authority creation; refresh it with `lsh review status --cwd <repo> --contract lsh.review-integration/v2 --next-transition`: %w", err))
	}

	started, err := runReviewFacadeCompactAtomicStart(ctx, root, request)
	if err != nil {
		return fmt.Errorf("start compact atomic facade review: %w", err)
	}

	if len(started.Record.State.SelectedLenses) == 0 {
		return r1CloseZeroLensStart(ctx, root, started, trimmedTrace, assessment, snapshot, negotiated, stdout)
	}

	state := started.Record.State
	result := reviewFacadeStartResultFor("created", len(lenses) > 0, state)
	if started.Replayed {
		result.Action = "replayed"
	}
	result.RiskEvidence = reviewConsentRiskEvidence(assessment)
	result.Trace = reviewTraceOutcomeResult(request.TracePath, started.TraceOutcome)
	if !negotiated {
		return encodeReviewJSON(stdout, result)
	}

	selectedFailure := func(cause error) error {
		return &reviewStartContextError{AuthoritySelected: true, LineageID: state.LineageID, StoreRevision: started.Record.Revision, Cause: cause}
	}
	handle, err := reviewtransaction.DeriveReviewRepositoryContextHandle(ctx, root, reviewtransaction.ReviewRepositoryContextBinding{
		LineageID:      state.LineageID,
		TargetIdentity: snapshot.Identity,
		Revision:       state.CapturePhaseRevision,
	})
	if err != nil {
		return selectedFailure(err)
	}
	reference := &ReviewRepositoryContextReference{
		Capability:     reviewtransaction.ReviewRepositoryContextCapability,
		Handle:         handle,
		Revision:       state.CapturePhaseRevision,
		TargetIdentity: snapshot.Identity,
	}
	continuation := reviewStartStatusContinuation(state, state.CapturePhaseRevision, model.AgentID(strings.TrimSpace(*agent)), handle)
	document, err := newReviewIntegrationStartResult(result, assessment, snapshot.Kind, frozenContext, reference, continuation)
	if err != nil {
		return selectedFailure(err)
	}
	return encodeReviewJSON(stdout, document)
}

// r1CloseZeroLensStart approves and acknowledges a START whose record froze no
// lens: there is nothing to review, so the authority closes at once.
func r1CloseZeroLensStart(ctx context.Context, root string, started reviewtransaction.CompactAtomicStartResult, tracePath string,
	assessment reviewtransaction.RiskAssessment, snapshot reviewtransaction.Snapshot, negotiated bool, stdout io.Writer) error {
	state := started.Record.State
	if err := state.CompleteReview(reviewtransaction.CompactReviewInput{}); err != nil {
		return fmt.Errorf("close zero-lens review: %w", err)
	}
	if err := state.CloseCleanReviewOnLastEvent(); err != nil {
		return fmt.Errorf("approve zero-lens review: %w", err)
	}
	store, err := reviewtransaction.CompactAuthoritativeStore(ctx, root, state.LineageID)
	if err != nil {
		return fmt.Errorf("resolve zero-lens review authority: %w", err)
	}
	store.TracePath = tracePath
	ack, err := reviewtransaction.CommitApprovedCompactAcknowledgement(ctx, store, started.Record.Revision, "review/complete-review", state)
	if err != nil {
		return fmt.Errorf("commit zero-lens review acknowledgement: %w", err)
	}
	result := reviewFacadeStartResultFor("closed", false, state)
	result.Acknowledgement = reviewApprovedAcknowledgementTransition(root, ack)
	result.RiskEvidence = reviewConsentRiskEvidence(assessment)
	result.Trace = reviewTraceOutcomeResult(store.TracePath, ack.TraceOutcome)
	if !negotiated {
		return encodeReviewJSON(stdout, result)
	}
	document, err := newReviewIntegrationStartResult(result, assessment, snapshot.Kind, nil, nil, nil)
	if err != nil {
		return err
	}
	return encodeReviewJSON(stdout, document)
}

// ---------------------------------------------------------------------------
// START binding validation and argument counting
// ---------------------------------------------------------------------------

// r1StartCountedFlags are the START flags whose repetitions the binding check
// counts. --target-evidence is deliberately absent (a pinned oddity).
var r1StartCountedFlags = map[string]bool{
	"contract": true, "agent": true, "target": true, "projection": true, "lineage": true,
	"base-ref": true, "committed-only": true, "workspace-overlay": true, "consent": true, "locale": true,
	"request-context": true, "escalate-item": true, "escalate-reason": true, "lenses": true, "lenses-reason": true,
}

// r1WalkFlagNames walks args the way the flag package would see them against
// shape, calling visit for each known flag name. It stops at `--`, an empty
// word, `-` or the first non-flag word. Unknown names consume no value.
func r1WalkFlagNames(args []string, shape map[string]reviewIntegrationFlagKind, visit func(name string)) {
	for index := 0; index < len(args); index++ {
		word := args[index]
		if word == "" || word == "-" || word == "--" || !strings.HasPrefix(word, "-") {
			return
		}
		name := strings.TrimPrefix(strings.TrimPrefix(word, "-"), "-")
		hasValue := false
		if at := strings.Index(name, "="); at >= 0 {
			name, hasValue = name[:at], true
		}
		kind, known := shape[name]
		if !known {
			continue
		}
		visit(name)
		if kind != reviewIntegrationBoolFlag && !hasValue {
			index++
		}
	}
}

// reviewStartBindingFlagCounts counts how often each binding-relevant START
// flag appears.
func reviewStartBindingFlagCounts(args []string) map[string]int {
	counts := map[string]int{}
	r1WalkFlagNames(args, reviewIntegrationOperationFlagShape("review.start"), func(name string) {
		if r1StartCountedFlags[name] {
			counts[name]++
		}
	})
	return counts
}

// validateReviewStartBinding checks the START selectors before the repository
// is touched. The first failure wins.
func validateReviewStartBinding(args []string, negotiated bool, target, projection, baseRef, lineage string, committedOnly, workspaceOverlay bool, consent, locale, targetEvidence string) error {
	counts := reviewStartBindingFlagCounts(args)

	if counts["request-context"] > 1 {
		// refusal:by-design operator-knowledge: only the operator knows which single request file this candidate was built for
		return errors.New("review start repeats --request-context")
	}
	if counts["escalate-item"] > 1 {
		// refusal:by-design operator-knowledge: only the operator knows which single high-risk item applies
		return errors.New("review start repeats --escalate-item")
	}
	if counts["escalate-reason"] > 1 {
		// refusal:by-design operator-knowledge: only the operator knows the one reason for the escalation
		return errors.New("review start repeats --escalate-reason")
	}
	if counts["lenses"] > 1 {
		// refusal:by-design operator-knowledge: only the operator knows which single lens selection was meant
		return errors.New("review start repeats --lenses")
	}
	if counts["lenses-reason"] > 1 {
		// refusal:by-design operator-knowledge: only the operator knows the one reason for the lens selection
		return errors.New("review start repeats --lenses-reason")
	}

	switch reviewStartConsentMode(strings.TrimSpace(consent)) {
	case reviewConsentModeNone, reviewConsentModeRelay, reviewConsentModeGranted, reviewConsentModeGrantedSession, reviewConsentModeDeclined:
	default:
		return errors.New(reviewStartConsentValueReason)
	}

	if !negotiated {
		if counts["agent"] > 0 {
			// refusal:by-design operator-knowledge: only the operator can choose to negotiate a contract for a runtime-bound START
			return errors.New("review start --agent requires a negotiated --contract")
		}
		if counts["target"] > 0 {
			return errors.New(reviewStartTargetRequiresContractReason)
		}
		if counts["consent"] > 0 {
			return errors.New(reviewStartConsentRequiresContractReason)
		}
		if counts["locale"] > 0 {
			// refusal:by-design operator-knowledge: only the operator can choose to negotiate a contract for a localized consent envelope
			return errors.New("review start --locale requires a negotiated --contract")
		}
		if counts["target-evidence"] > 0 {
			return errors.New("review start --target-evidence requires a negotiated --contract and --target")
		}
		return nil
	}

	for _, name := range []string{"contract", "agent", "target", "target-evidence", "projection", "lineage", "base-ref", "committed-only", "workspace-overlay", "consent", "locale"} {
		if counts[name] > 1 {
			return fmt.Errorf("review start repeats --%s", name)
		}
	}

	trimmedTarget := strings.TrimSpace(target)
	if targetEvidence != "" {
		if trimmedTarget == "" {
			return errors.New("review start --target-evidence requires --target")
		}
		token, err := parseReviewTargetEvidenceToken(targetEvidence)
		if err != nil {
			return err
		}
		if token.identity() != trimmedTarget {
			return errors.New("review start --target-evidence does not hash to --target; the token and the identity come from different negotiations")
		}
	}

	if _, err := normalizeReviewConsentLocale(locale); err != nil {
		return err
	}
	if counts["contract"] != 1 || counts["target"] != 1 || counts["projection"] != 1 {
		return errors.New("negotiated review start requires exactly one --contract, --target, and --projection")
	}
	if !validReviewCapabilitySHA256(target) {
		return errors.New("negotiated review start requires an exact sha256 --target")
	}
	if projection != string(reviewtransaction.ProjectionWorkspace) && projection != string(reviewtransaction.ProjectionStaged) {
		return errors.New("negotiated review start requires an exact supported --projection")
	}
	if counts["lineage"] == 1 && !validReviewIntegrationLineage(lineage) {
		return errors.New("negotiated review start lineage is not canonical")
	}

	base := strings.TrimSpace(baseRef)
	switch {
	case workspaceOverlay:
		if counts["workspace-overlay"] != 1 || counts["base-ref"] != 1 || base == "" || counts["committed-only"] != 0 {
			return errors.New("negotiated workspace-overlay START requires exactly --base-ref and --workspace-overlay")
		}
	case base != "":
		if counts["base-ref"] != 1 || counts["committed-only"] != 1 || !committedOnly || counts["workspace-overlay"] != 0 {
			return errors.New("negotiated base-diff START requires exactly --base-ref and --committed-only")
		}
	default:
		if counts["base-ref"] > 0 || counts["committed-only"] > 0 || counts["workspace-overlay"] > 0 {
			return errors.New("negotiated current-changes START contains a partial base selector")
		}
	}
	return nil
}

// r1RecoverSelectorShape is the fixed flag shape the RECOVER selector check
// walks.
var r1RecoverSelectorShape = func() map[string]reviewIntegrationFlagKind {
	shape := map[string]reviewIntegrationFlagKind{}
	for _, name := range []string{"cwd", "predecessor-lineage", "expected-predecessor-revision", "successor-lineage", "disposition", "reason", "actor", "projection", "maintainer-authorization", "policy", "focus", "base-ref", "untracked-scope", "intended-untracked", "intended-untracked-selection", "expected-untracked-inventory"} {
		shape[name] = reviewIntegrationValueFlag
	}
	for _, name := range []string{"committed-only", "workspace-overlay", "release-scope", "h", "help"} {
		shape[name] = reviewIntegrationBoolFlag
	}
	return shape
}()

// validateReviewTransitionSelectorFlagCounts refuses a repeated target
// selector before the verb's flag set parses anything.
func validateReviewTransitionSelectorFlagCounts(args []string, operation string) error {
	shape := reviewIntegrationOperationFlagShape(operation)
	selectors := []string{"base-ref"}
	if operation == "review.recover" {
		shape = r1RecoverSelectorShape
		selectors = []string{"base-ref", "committed-only", "projection", "workspace-overlay"}
	}
	counts := map[string]int{}
	r1WalkFlagNames(args, shape, func(name string) { counts[name]++ })
	for _, name := range selectors {
		if counts[name] > 1 {
			return fmt.Errorf("review %s repeats --%s", strings.TrimPrefix(operation, "review."), name)
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Printed START commands
// ---------------------------------------------------------------------------

// reviewNegotiatedStartCommand prints the negotiated START that freezes the
// given snapshot for the caller's own runtime.
func reviewNegotiatedStartCommand(snapshot reviewtransaction.Snapshot, runtimeAgent string) string {
	var command strings.Builder
	command.WriteString("lsh review start --contract " + ReviewIntegrationContractV2)
	if runtime := strings.TrimSpace(runtimeAgent); runtime != "" {
		command.WriteString(" --agent " + runtime)
	}
	command.WriteString(" --target " + snapshot.Identity)
	command.WriteString(" --target-evidence " + formatReviewTargetEvidence(snapshot))
	command.WriteString(" --projection " + string(facadeProjection(snapshot.Projection)))
	switch snapshot.Kind {
	case reviewtransaction.TargetBaseDiff:
		command.WriteString(" --base-ref " + snapshot.BaseTree + " --committed-only")
	case reviewtransaction.TargetBaseWorkspaceOverlay:
		command.WriteString(" --base-ref " + snapshot.BaseTree + " --workspace-overlay")
	}
	command.WriteString(" --consent relay")
	return command.String()
}

// reviewConsentFollowUpBase prints the START that answers a relayed consent
// question for the exact frozen candidate.
func reviewConsentFollowUpBase(cwd, target, evidence string, projection reviewtransaction.Projection, lineage, baseRef, policy, focus, trace string, committedOnly, workspaceOverlay bool, contract, runtimeAgent string, locale string, intendedScope reviewIntendedUntrackedScope) string {
	words := []string{"lsh review start", "--contract " + contract, "--cwd " + reviewTransitionShellWord(cwd), "--target " + target}
	if evidence != "" {
		words = append(words, "--target-evidence "+evidence)
	}
	words = append(words, "--projection "+string(projection))
	if runtime := strings.TrimSpace(runtimeAgent); runtime != "" {
		words = append(words, "--agent "+runtime)
	}
	if lineage != "" {
		words = append(words, "--lineage "+lineage)
	}
	if baseRef != "" {
		words = append(words, "--base-ref "+baseRef)
	}
	if committedOnly {
		words = append(words, "--committed-only")
	}
	if workspaceOverlay {
		words = append(words, "--workspace-overlay")
	}
	if policy != "" {
		words = append(words, "--policy "+reviewTransitionShellWord(policy))
	}
	if focus != "" && focus != "reliability" {
		words = append(words, "--focus "+focus)
	}
	if trace != "" {
		words = append(words, "--trace "+reviewTransitionShellWord(trace))
	}
	if locale != "" {
		words = append(words, "--locale "+locale)
	}
	for _, argument := range reviewStartIntendedUntrackedArguments(intendedScope) {
		words = append(words, reviewTransitionShellWord("--"+argument.Name+"="+argument.Value))
	}
	return strings.Join(words, " ")
}

// ---------------------------------------------------------------------------
// START result helpers
// ---------------------------------------------------------------------------

// facadeProjection defaults an empty projection to the workspace.
func facadeProjection(projection reviewtransaction.Projection) reviewtransaction.Projection {
	if projection == "" {
		return reviewtransaction.ProjectionWorkspace
	}
	return projection
}

// facadeLensBindings numbers the selected lenses from zero.
func facadeLensBindings(lenses []string) []ReviewFacadeLensBinding {
	bindings := make([]ReviewFacadeLensBinding, 0, len(lenses))
	for order, lens := range lenses {
		bindings = append(bindings, ReviewFacadeLensBinding{Lens: lens, Order: order, FindingIDPrefix: reviewtransaction.FindingIDPrefixForLens(lens)})
	}
	return bindings
}

// reviewFacadeStartResultFor projects a compact authority into the plain
// START document.
func reviewFacadeStartResultFor(action string, lensesRequired bool, authority reviewtransaction.CompactState) ReviewFacadeStartResult {
	budget, _ := reviewtransaction.CorrectionBudget(authority.OriginalChangedLines)
	lenses := append([]string{}, authority.SelectedLenses...)
	result := ReviewFacadeStartResult{
		Operation:        "review/start",
		Action:           action,
		LensesRequired:   lensesRequired,
		LineageID:        authority.LineageID,
		State:            authority.State,
		RiskLevel:        authority.RiskLevel,
		SelectedLenses:   lenses,
		LensBindings:     facadeLensBindings(lenses),
		Projection:       facadeProjection(authority.InitialSnapshot.Projection),
		TargetIdentity:   authority.InitialSnapshot.Identity,
		ChangedFiles:     len(authority.InitialSnapshot.Paths),
		ChangedLines:     authority.OriginalChangedLines,
		CorrectionBudget: budget,
	}
	if authority.InitialSnapshot.Kind == reviewtransaction.TargetBaseWorkspaceOverlay {
		result.TargetMode = authority.InitialSnapshot.Kind
		result.BaseTree = authority.InitialSnapshot.BaseTree
		result.CandidateTree = authority.InitialSnapshot.CandidateTree
	}
	return result
}

// reviewFacadeStartDeclinedResult is the plain document of a START the
// operator declined; nothing was persisted.
func reviewFacadeStartDeclinedResult(snapshot reviewtransaction.Snapshot, assessment reviewtransaction.RiskAssessment) ReviewFacadeStartResult {
	return ReviewFacadeStartResult{
		Operation:      "review/start",
		Action:         "declined",
		RiskLevel:      assessment.Level,
		SelectedLenses: []string{},
		LensBindings:   []ReviewFacadeLensBinding{},
		Projection:     facadeProjection(snapshot.Projection),
		TargetIdentity: snapshot.Identity,
		ChangedFiles:   len(snapshot.Paths),
		ChangedLines:   assessment.ChangedLines,
		RiskEvidence:   reviewConsentRiskEvidence(assessment),
		Consent:        ReviewStartConsentDeclinedThisCandidate,
	}
}

// reviewTraceOutcomeResult publishes a trace outcome; the requested path is
// replaced by its hash.
func reviewTraceOutcomeResult(tracePath string, outcome *reviewtransaction.CompactTraceOutcome) *ReviewTraceOutcome {
	if outcome == nil {
		return nil
	}
	result := &ReviewTraceOutcome{
		RequestedPath:     facadePayloadHash([]byte(tracePath)),
		Persisted:         outcome.Persisted,
		ErrorClass:        outcome.ErrorClass,
		CommittedRevision: outcome.Revision,
		EventIdentity:     outcome.Identity(),
	}
	if !outcome.Persisted {
		result.Retry = reviewTraceRetryGuidance
	}
	return result
}

// reviewStartEmptyCandidateScope reports a current-changes or base-diff
// candidate without any path.
func reviewStartEmptyCandidateScope(snapshot reviewtransaction.Snapshot) bool {
	if len(snapshot.Paths) != 0 {
		return false
	}
	return snapshot.Kind == reviewtransaction.TargetCurrentChanges || snapshot.Kind == reviewtransaction.TargetBaseDiff
}

// facadeSelectedLenses applies the native lens policy.
func facadeSelectedLenses(assessment reviewtransaction.RiskAssessment, focus string) ([]string, error) {
	return reviewtransaction.SelectReviewLenses(assessment, focus)
}

// ---------------------------------------------------------------------------
// review validate
// ---------------------------------------------------------------------------

// runReviewFacadeValidateNonDeciding checks gate syntax and reports the
// repository-policy disposition; it never reads authority and never vetoes.
func runReviewFacadeValidateNonDeciding(ctx context.Context, args []string, stdout io.Writer) error {
	if err := validateReviewTransitionSelectorFlagCounts(args, "review.validate"); err != nil {
		return err
	}
	flags := newReviewFlagSet("review validate", stdout, "Validate delivery-gate syntax and report the repository policy that governs delivery.")
	cwd := flags.String("cwd", ".", "repository path")
	contract := flags.String("contract", "", "optional negotiated review integration contract")
	flags.String("lineage", "", "accepted historical lineage selector; gates do not read authority")
	gateFlag := flags.String("gate", "", "lifecycle gate: post-apply, pre-commit, pre-push, pre-pr, or release")
	flags.String("base-ref", "", "accepted historical pre-pr publication base")
	flags.String("pre-pr-ci-attestation", "", "accepted historical pre-pr CI attestation")
	flags.String("policy", "", "accepted historical policy artifact")
	flags.String("release-configuration", "", "accepted historical release configuration artifact")
	flags.String("release-generated", "", "accepted historical generated artifact manifest")
	flags.String("release-provenance", "", "accepted historical release provenance artifact")
	flags.String("release-publication-boundary", "", "accepted historical sealed publication boundary artifact")
	flags.String("release-evidence-freshness", "", "accepted historical current release evidence artifact")

	if err := parseReviewFlags(flags, args); err != nil {
		return err
	}
	if reviewHelpRequested(args) {
		return nil
	}
	if flags.NArg() > 0 {
		return reviewPreflightError(fmt.Errorf("unexpected review validate argument %q", flags.Arg(0)))
	}

	negotiated, err := reviewIntegrationNegotiation(flags, *contract)
	if err != nil {
		return err
	}
	gate := reviewtransaction.GateKind(*gateFlag)
	if strings.TrimSpace(*gateFlag) == "" || !validReviewIntegrationGate(gate) {
		return reviewPreflightError(fmt.Errorf("review validate requires --gate: one of %s", strings.Join(reviewIntegrationGateNames(), ", ")))
	}
	return runNonDecidingReviewGate(ctx, *cwd, gate, negotiated, stdout)
}

// runNonDecidingReviewGate resolves the repository, reads only the review mode
// and emits the matching unmanaged disposition.
func runNonDecidingReviewGate(ctx context.Context, cwd string, gate reviewtransaction.GateKind, negotiated bool, stdout io.Writer) error {
	root, err := reviewtransaction.SnapshotBuilder{Repo: cwd}.ResolveRepositoryRoot(ctx)
	if err != nil {
		return fmt.Errorf("resolve review repository root: %w", err)
	}
	disabled, err := reviewDrivenDevelopmentDisabled(ctx, root)
	if err != nil {
		return err
	}
	if disabled {
		return emitDisabledUnmanagedDelivery(stdout, gate, negotiated)
	}
	return emitEnabledUnmanagedDelivery(stdout, gate, negotiated)
}

func emitDisabledUnmanagedDelivery(stdout io.Writer, gate reviewtransaction.GateKind, negotiated bool) error {
	return r1EmitUnmanagedGate(stdout, gate, negotiated, reviewDisabledUnmanagedReason, reviewtransaction.RDDDeliveryDisabledUnmanaged)
}

func emitEnabledUnmanagedDelivery(stdout io.Writer, gate reviewtransaction.GateKind, negotiated bool) error {
	return r1EmitUnmanagedGate(stdout, gate, negotiated, reviewEnabledUnmanagedReason, reviewtransaction.RDDDeliveryUnmanaged)
}

// r1EmitUnmanagedGate writes the non-deciding gate document. The plain and the
// negotiated forms carry the same result value.
func r1EmitUnmanagedGate(stdout io.Writer, gate reviewtransaction.GateKind, negotiated bool, why string, delivery reviewtransaction.RDDDelivery) error {
	result := reviewUnmanagedGateResult{
		Schema:   ReviewValidateSchema,
		Result:   reviewtransaction.GateInvalidated,
		Allowed:  false,
		Action:   reviewDeliveryPolicyAction,
		Reason:   why,
		Context:  reviewUnmanagedGateContext{Gate: gate},
		Delivery: delivery,
	}
	return encodeReviewIntegrationOperation(stdout, negotiated, ReviewIntegrationOperationValidate, result, result)
}

// ---------------------------------------------------------------------------
// Reviewer, validator and refuter results (provider wire shapes)
// ---------------------------------------------------------------------------

type facadeFinding struct {
	ID                string                              `json:"id,omitempty"`
	Lens              string                              `json:"lens,omitempty"`
	Location          string                              `json:"location,omitempty"`
	Severity          string                              `json:"severity,omitempty"`
	Claim             string                              `json:"claim,omitempty"`
	ProofRefs         []string                            `json:"proof_refs,omitempty"`
	EvidenceClass     reviewtransaction.EvidenceClass     `json:"evidence_class,omitempty"`
	CausalDisposition reviewtransaction.CausalDisposition `json:"causal_disposition,omitempty"`
}

type facadeReviewerResult struct {
	SubjectHash string                               `json:"subject_hash"`
	Inspection  reviewtransaction.ArtifactInspection `json:"inspection"`
	Lens        string                               `json:"lens,omitempty"`
	Findings    []facadeFinding                      `json:"findings"`
	Evidence    []string                             `json:"evidence"`
}

// nativeLensResult converts the wire result; proof references are copied so
// the native result never aliases the wire one.
func (result facadeReviewerResult) nativeLensResult() reviewtransaction.LensResult {
	var findings []reviewtransaction.Finding
	if result.Findings != nil {
		findings = make([]reviewtransaction.Finding, 0, len(result.Findings))
	}
	for _, finding := range result.Findings {
		findings = append(findings, reviewtransaction.Finding{
			ID:                finding.ID,
			Lens:              finding.Lens,
			Location:          finding.Location,
			Severity:          finding.Severity,
			Claim:             finding.Claim,
			ProofRefs:         slices.Clone(finding.ProofRefs),
			EvidenceClass:     finding.EvidenceClass,
			CausalDisposition: finding.CausalDisposition,
		})
	}
	return reviewtransaction.LensResult{Lens: result.Lens, Findings: findings, Evidence: result.Evidence}
}

type facadeValidationCheck struct {
	Passed      bool                                    `json:"passed"`
	Evidence    []string                                `json:"evidence"`
	Regressions []reviewtransaction.Regression          `json:"regressions,omitempty"`
	Inspection  *reviewtransaction.ValidationInspection `json:"inspection,omitempty"`
}

type facadeValidationResult struct {
	TargetedValidationRequestHash string                       `json:"targeted_validation_request_hash"`
	CorrectionTargetIdentity      string                       `json:"correction_target_identity"`
	OriginalCriteria              facadeValidationCheck        `json:"original_criteria"`
	CorrectionRegression          facadeValidationCheck        `json:"correction_regression"`
	FollowUps                     []reviewtransaction.FollowUp `json:"follow_ups"`
}

// r1ValidationChecks lists both checks under their wire names, in order.
func r1ValidationChecks(result facadeValidationResult) []struct {
	name  string
	check facadeValidationCheck
} {
	return []struct {
		name  string
		check facadeValidationCheck
	}{
		{"original_criteria", result.OriginalCriteria},
		{"correction_regression", result.CorrectionRegression},
	}
}

func r1RequireValidationEvidence(result facadeValidationResult) error {
	if len(result.OriginalCriteria.Evidence) == 0 || len(result.CorrectionRegression.Evidence) == 0 {
		return errors.New("targeted validation requires original_criteria and correction_regression evidence")
	}
	return nil
}

// conclusive refuses a validation whose checks report that the immutable
// candidate could not be inspected.
func (result facadeValidationResult) conclusive() error {
	for _, entry := range r1ValidationChecks(result) {
		inconclusive, err := reviewtransaction.ValidationCheckInconclusive(entry.check.Inspection, entry.check.Evidence)
		if err != nil {
			return fmt.Errorf("%s %w", entry.name, err)
		}
		if !inconclusive {
			continue
		}
		if entry.check.Inspection != nil {
			return fmt.Errorf("%w: %s inspection.status reports the immutable candidate could not be inspected (%s), so no verdict was produced and the correction attempt was not consumed; restore validator access to the frozen trees and run the same targeted validation again", errReviewTargetedValidationInconclusive, entry.name, entry.check.Inspection.Reason)
		}
		return fmt.Errorf("%w: %s evidence reports the immutable candidate could not be inspected and this check omits the typed inspection field, so no verdict was produced and the correction attempt was not consumed; restore validator access to the frozen trees, run the same targeted validation again, and emit inspection.status on this check", errReviewTargetedValidationInconclusive, entry.name)
	}
	return nil
}

// native converts the result against a legacy transaction.
func (result facadeValidationResult) native(tx reviewtransaction.Transaction) (reviewtransaction.ScopedValidationResult, error) {
	if err := r1RequireValidationEvidence(result); err != nil {
		return reviewtransaction.ScopedValidationResult{}, err
	}
	if err := result.conclusive(); err != nil {
		return reviewtransaction.ScopedValidationResult{}, err
	}
	followUps := result.FollowUps
	if followUps == nil {
		followUps = []reviewtransaction.FollowUp{}
	}
	return reviewtransaction.ScopedValidationResult{
		LedgerIDs:         tx.FixFindingIDs,
		FixCausedFindings: []reviewtransaction.Finding{},
		FollowUps:         followUps,
		OriginalCriteria: reviewtransaction.ValidationCheck{
			EvidenceHash: facadeValueHash("original-criteria", result.OriginalCriteria),
			FixDeltaHash: tx.FixDeltaHash,
			Passed:       result.OriginalCriteria.Passed,
		},
		CorrectionRegression: reviewtransaction.ValidationCheck{
			EvidenceHash: facadeValueHash("correction-regression", result.CorrectionRegression),
			FixDeltaHash: tx.FixDeltaHash,
			Passed:       result.CorrectionRegression.Passed,
		},
	}, nil
}

// compact converts the result against the provider-owned correction request
// it must bind.
func (result facadeValidationResult) compact(fixDeltaHash string, findingIDs []string, request reviewtransaction.TargetedValidationRequest) (reviewtransaction.ScopedValidationResult, error) {
	if err := r1RequireValidationEvidence(result); err != nil {
		return reviewtransaction.ScopedValidationResult{}, err
	}
	if err := result.conclusive(); err != nil {
		return reviewtransaction.ScopedValidationResult{}, err
	}
	if !result.CorrectionRegression.Passed {
		if err := reviewProviderValidateFailedRegression(result.CorrectionRegression.Regressions); err != nil {
			return reviewtransaction.ScopedValidationResult{}, err
		}
	}
	if result.TargetedValidationRequestHash != request.RequestHash || result.CorrectionTargetIdentity != request.CorrectionTargetIdentity {
		// refusal:by-design operator-knowledge: only the validator can re-emit a result bound to the request it was given
		return reviewtransaction.ScopedValidationResult{}, errors.New("targeted validation result does not bind the provider-owned correction request")
	}
	evidence := reviewProviderTargetedValidatorEvidence(result)
	originalDigest, regressionDigest := evidence.CheckDigests()
	return reviewtransaction.ScopedValidationResult{
		LedgerIDs:                     slices.Clone(findingIDs),
		FixCausedFindings:             []reviewtransaction.Finding{},
		FollowUps:                     evidence.FollowUps,
		TargetedValidationRequestHash: request.RequestHash,
		CorrectionTargetIdentity:      request.CorrectionTargetIdentity,
		OriginalCriteria: reviewtransaction.ValidationCheck{
			EvidenceHash: originalDigest,
			FixDeltaHash: fixDeltaHash,
			Passed:       evidence.OriginalCriteria.Passed,
		},
		CorrectionRegression: reviewtransaction.ValidationCheck{
			EvidenceHash: regressionDigest,
			FixDeltaHash: fixDeltaHash,
			Passed:       evidence.CorrectionRegression.Passed,
		},
	}, nil
}

type facadeRefuterResult struct {
	RequestHash string                 `json:"refuter_request_hash,omitempty"`
	Results     []facadeRefuterOutcome `json:"results"`
}

type facadeRefuterOutcome struct {
	FindingID string                            `json:"finding_id"`
	Outcome   reviewtransaction.EvidenceOutcome `json:"outcome"`
	ProofRefs []string                          `json:"proof_refs"`
}

// native converts the refuter outcomes; the result is never nil.
func (result facadeRefuterResult) native() []reviewtransaction.EvidenceResult {
	outcomes := make([]reviewtransaction.EvidenceResult, 0, len(result.Results))
	for _, outcome := range result.Results {
		outcomes = append(outcomes, reviewtransaction.EvidenceResult{
			FindingID: outcome.FindingID,
			Outcome:   outcome.Outcome,
			Proof:     strings.Join(outcome.ProofRefs, "; "),
		})
	}
	return outcomes
}

// facadeRepositoryEvidence lets reviewer admission check causality claims
// against the repository.
type facadeRepositoryEvidence struct {
	ctx  context.Context
	repo string
}

// nativeFacadeReviewerLens maps a short or native lens name to the native one.
func nativeFacadeReviewerLens(lens string) (string, error) {
	switch lens {
	case "risk", reviewtransaction.LensRisk:
		return reviewtransaction.LensRisk, nil
	case "resilience", reviewtransaction.LensResilience:
		return reviewtransaction.LensResilience, nil
	case "readability", reviewtransaction.LensReadability:
		return reviewtransaction.LensReadability, nil
	case "reliability", reviewtransaction.LensReliability:
		return reviewtransaction.LensReliability, nil
	}
	return "", fmt.Errorf("unsupported reviewer lens %q", lens)
}

// facadeSevere reports a BLOCKER or CRITICAL severity, ignoring case and
// surrounding space.
func facadeSevere(severity string) bool {
	normalized := strings.ToUpper(strings.TrimSpace(severity))
	return normalized == "BLOCKER" || normalized == "CRITICAL"
}

// compactReviewInputFromView rebuilds the closure input from a review view,
// keeping classifications in lens-result and finding order.
func compactReviewInputFromView(view reviewtransaction.CompactReviewView) reviewtransaction.CompactReviewInput {
	classifications := make([]reviewtransaction.FindingEvidence, 0, len(view.Classifications))
	for _, lensResult := range view.LensResults {
		for _, finding := range lensResult.Findings {
			if classification, ok := view.Classifications[finding.ID]; ok {
				classifications = append(classifications, classification)
			}
		}
	}
	return reviewtransaction.CompactReviewInput{
		LensResults:     slices.Clone(view.LensResults),
		Classifications: classifications,
		RefuterOutcomes: slices.Clone(view.RefuterOutcomes),
	}
}

// prepareCompactReviewerResults admits one reviewer result per selected lens,
// in order, and builds the last-event closure input.
func prepareCompactReviewerResults(state reviewtransaction.CompactState, results []facadeReviewerResult, refuter facadeRefuterResult, repository ...facadeRepositoryEvidence) (reviewtransaction.CompactReviewInput, error) {
	if len(results) != len(state.SelectedLenses) {
		return reviewtransaction.CompactReviewInput{}, fmt.Errorf("last-event closure requires all %d original reviewer result(s); capture each missing one with `%s` (see `%s` for the exact lineage/target/lens/order bindings)", len(state.SelectedLenses), reviewCaptureResultCommandName(), reviewNextTransitionRefreshCommand)
	}
	canonical := make([]reviewtransaction.LensResult, 0, len(results))
	for index, result := range results {
		position := index + 1
		selected := state.SelectedLenses[index]
		if result.Lens != "" {
			native, err := nativeFacadeReviewerLens(result.Lens)
			if err != nil {
				return reviewtransaction.CompactReviewInput{}, fmt.Errorf("reviewer result %d: %w", position, err)
			}
			if native != selected {
				return reviewtransaction.CompactReviewInput{}, fmt.Errorf("reviewer result %d lens %q does not match selected lens %q", position, result.Lens, selected)
			}
		}
		lensResult := result.nativeLensResult()
		lensResult.Lens = selected
		admitted, err := reviewtransaction.CanonicalCompactLensResult(lensResult)
		if err != nil {
			return reviewtransaction.CompactReviewInput{}, fmt.Errorf("canonicalize reviewer result %d: %w", position, err)
		}
		if len(repository) == 1 {
			admitted, err = r1AdmitCausality(state, admitted, repository[0], position)
			if err != nil {
				return reviewtransaction.CompactReviewInput{}, err
			}
		}
		canonical = append(canonical, admitted)
	}

	classifications := []reviewtransaction.FindingEvidence{}
	for _, lensResult := range canonical {
		for _, finding := range lensResult.Findings {
			if !facadeSevere(finding.Severity) {
				continue
			}
			classifications = append(classifications, reviewtransaction.FindingEvidence{
				FindingID: finding.ID,
				Class:     finding.EvidenceClass,
				Causality: finding.CausalDisposition,
				Proof:     strings.Join(finding.ProofRefs, "; "),
			})
		}
	}
	return reviewtransaction.CompactReviewInput{
		LensResults:     canonical,
		Classifications: classifications,
		RefuterOutcomes: refuter.native(),
	}, nil
}

// r1AdmitCausality downgrades every severe candidate-causality claim the
// repository does not support to unknown, re-canonicalizing when it changed
// anything.
func r1AdmitCausality(state reviewtransaction.CompactState, result reviewtransaction.LensResult, evidence facadeRepositoryEvidence, position int) (reviewtransaction.LensResult, error) {
	builder := reviewtransaction.SnapshotBuilder{Repo: evidence.repo}
	downgraded := false
	for index := range result.Findings {
		finding := &result.Findings[index]
		if !facadeSevere(finding.Severity) {
			continue
		}
		switch finding.CausalDisposition {
		case reviewtransaction.CausalIntroduced, reviewtransaction.CausalBehaviorActivated, reviewtransaction.CausalWorsened:
		default:
			continue
		}
		supported, _, err := builder.CandidateLocationSupportsCausality(evidence.ctx, state.InitialSnapshot, finding.Location, finding.CausalDisposition)
		if err != nil {
			return reviewtransaction.LensResult{}, fmt.Errorf("verify candidate causality for finding %q: %w", finding.ID, err)
		}
		if !supported {
			finding.CausalDisposition = reviewtransaction.CausalUnknown
			downgraded = true
		}
	}
	if !downgraded {
		return result, nil
	}
	result.ResultHash = ""
	recanonical, err := reviewtransaction.CanonicalCompactLensResult(result)
	if err != nil {
		return reviewtransaction.LensResult{}, fmt.Errorf("canonicalize reviewer result %d after causal admission: %w", position, err)
	}
	return recanonical, nil
}

// ---------------------------------------------------------------------------
// Authority lookup
// ---------------------------------------------------------------------------

// discoverCompactFacadeReview finds the one compact lineage a capture command
// acts on. The boolean parameter is ignored.
func discoverCompactFacadeReview(ctx context.Context, repo, lineage string, _ bool) (reviewtransaction.CompactStore, reviewtransaction.CompactRecord, error) {
	if explicit := strings.TrimSpace(lineage); explicit != "" {
		store, err := reviewtransaction.CompactAuthoritativeStore(ctx, repo, explicit)
		if err != nil {
			return reviewtransaction.CompactStore{}, reviewtransaction.CompactRecord{}, err
		}
		record, err := store.Load()
		if errors.Is(err, os.ErrNotExist) {
			return reviewtransaction.CompactStore{}, reviewtransaction.CompactRecord{}, reviewCompactFacadeLineageAbsent(explicit)
		}
		if err != nil {
			return reviewtransaction.CompactStore{}, reviewtransaction.CompactRecord{}, fmt.Errorf("load compact facade review lineage: %w", err)
		}
		return store, record, nil
	}

	stores, err := reviewtransaction.CompactAuthorityLeaves(ctx, repo)
	if err != nil {
		return reviewtransaction.CompactStore{}, reviewtransaction.CompactRecord{}, err
	}
	type candidate struct {
		store  reviewtransaction.CompactStore
		record reviewtransaction.CompactRecord
	}
	var candidates []candidate
	for _, store := range stores {
		record, err := store.Load()
		if err != nil {
			continue
		}
		candidates = append(candidates, candidate{store: store, record: record})
	}

	if len(candidates) > 1 {
		var active []candidate
		for _, entry := range candidates {
			if entry.record.State.State != reviewtransaction.StateApproved && entry.record.State.State != reviewtransaction.StateEscalated {
				active = append(active, entry)
			}
		}
		if len(active) > 0 {
			candidates = active
		}
	}
	if len(candidates) > 1 {
		builder := reviewtransaction.SnapshotBuilder{Repo: repo}
		var matching []candidate
		for _, entry := range candidates {
			initial := entry.record.State.InitialSnapshot
			live, err := builder.Build(ctx, reviewtransaction.Target{
				Kind:              reviewtransaction.TargetCurrentChanges,
				Projection:        initial.Projection,
				IntendedUntracked: initial.IntendedUntracked,
			})
			if err == nil && live.CandidateTree == entry.record.State.CurrentSnapshot.CandidateTree {
				matching = append(matching, entry)
			}
		}
		if len(matching) > 0 {
			candidates = matching
		}
	}

	switch len(candidates) {
	case 0:
		return reviewtransaction.CompactStore{}, reviewtransaction.CompactRecord{}, reviewCompactFacadeLineageAbsent("")
	case 1:
		return candidates[0].store, candidates[0].record, nil
	}
	return reviewtransaction.CompactStore{}, reviewtransaction.CompactRecord{}, errors.New("multiple compact facade review lineages found; specify --lineage")
}

// ---------------------------------------------------------------------------
// Hashing and input
// ---------------------------------------------------------------------------

// facadePayloadHash is "sha256:" plus the lower-case hex SHA-256 of payload,
// with no domain prefix.
func facadePayloadHash(payload []byte) string {
	sum := sha256.Sum256(payload)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// facadeValueHash hashes "lsh.facade-<domain>/v1", a NUL byte and the compact
// JSON of value. A value JSON cannot encode contributes no bytes.
func facadeValueHash(domain string, value any) string {
	encoded, _ := json.Marshal(value)
	preimage := make([]byte, 0, len(domain)+16+len(encoded))
	preimage = append(preimage, "lsh.facade-"+domain+"/v1"...)
	preimage = append(preimage, 0)
	preimage = append(preimage, encoded...)
	return facadePayloadHash(preimage)
}

// readFacadeBytes reads a file, or standard input for "-".
func readFacadeBytes(path string) ([]byte, error) {
	if path == "-" {
		return io.ReadAll(os.Stdin)
	}
	return os.ReadFile(path)
}

// facadePolicyBytes returns the policy file's bytes, or the native policy for
// a blank path.
func facadePolicyBytes(path string) ([]byte, error) {
	if strings.TrimSpace(path) == "" {
		return []byte(facadeReviewPolicy), nil
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read facade review policy: %w", err)
	}
	return content, nil
}
