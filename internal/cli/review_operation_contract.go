package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// Schema identities of the negotiated review integration documents. These
// literals must live in production source: the documented schema ids are
// checked against it.
const (
	ReviewIntegrationOperationSchemaV2   = "lsh.review-integration.operation/v2"
	ReviewIntegrationOperationSchemaIDV2 = "https://lsh.dev/contracts/review-integration/v2/schemas/operation.schema.json"
	ReviewIntegrationFailureSchemaV2     = "lsh.review-integration.failure/v2"
	ReviewIntegrationFailureSchemaIDV2   = "https://lsh.dev/contracts/review-integration/v2/schemas/failure.schema.json"
	ReviewIntegrationOperationValidate   = "review.validate"
)

// ReviewMutationOutcome states what a failed operation is known to have
// written to review authority.
type ReviewMutationOutcome string

const (
	ReviewMutationNotStarted ReviewMutationOutcome = "not_started"
	ReviewMutationUnknown    ReviewMutationOutcome = "unknown"
	ReviewMutationCommitted  ReviewMutationOutcome = "committed"
)

const (
	reviewIntegrationInvalidRequestCode      = "invalid_request"
	reviewIntegrationGenericPreflightMessage = "The negotiated review request is invalid."
	reviewPreflightStaleTargetCode           = "stale_target_identity"
	reviewPreflightStaleTargetMessage        = "The negotiated review request no longer matches the live workspace snapshot; re-derive the exact next transition before retrying."
	reviewIntegrationFailureCauseLimit       = 4000
)

// Internal vocabulary of the failure classifier.
const (
	r4PhasePreflight        = "preflight"
	r4PhasePreNative        = "pre_native"
	r4PhaseNativeRunning    = "native_running"
	r4PhaseNativeCommitted  = "native_committed"
	r4PhaseReconciliation   = "reconciliation"
	r4ApplicabilityCurrent  = "current_target"
	r4ApplicabilityUnrelate = "unrelated"
	r4ApplicabilityAmbig    = "ambiguous"
	r4ApplicabilityCorrupt  = "corrupted"
	r4ApplicabilityNotEval  = "not_evaluated"
	r4NextCorrectRequest    = "correct_request"
	r4NextStop              = "stop"
	r4NextRetry             = "retry"
	r4NextBackoff           = "retry_with_bounded_backoff"
	r4NextMaintainer        = "explicit-maintainer-action"
	r4NextStatus            = "review.status"
	r4NextStart             = "review.start"
	r4NextRepair            = "review.repair"
	r4OperationRepair       = "review.repair"
	r4OperationStart        = "review.start"
	r4CodeOutcomeUnknown    = "operation_outcome_unknown"
	r4CodeManagedAssets     = "managed_assets_outdated"
	r4InputLineage          = "lineage_id"
	r4InputBaseRef          = "base_ref"
	r4ContinuationSync      = "sync"
	r4ContinuationAbandon   = "abandon"
)

// reviewIntegrationOperationMetadata is one row of the review verb registry.
type reviewIntegrationOperationMetadata struct {
	Command          string
	Operation        string
	Label            string
	Negotiated       bool
	CollectCapture   bool
	ValueFlags       []string
	BoolFlags        []string
	IntFlags         []string
	MutatesAuthority bool
	JoinOnTimeout    bool
	TimeoutRetryable bool
	ReadOnlyFlag     string
}

// reviewIntegrationOperationRegistry lists every review verb in a fixed order.
var reviewIntegrationOperationRegistry = []reviewIntegrationOperationMetadata{
	{Command: "capabilities", Operation: "review.capabilities", Label: "Review CAPABILITIES", Negotiated: true},
	{Command: "assess", Operation: "review.assess", Label: "Review ASSESS"},
	{
		Command: "capture-correction-plan", Operation: reviewCaptureCorrectionPlanOperation, Label: "Review CAPTURE-CORRECTION-PLAN", CollectCapture: true,
		ValueFlags:       []string{"cwd", "repository-context", "lineage", "target", "expected-revision", "request-hash"},
		IntFlags:         []string{"correction-lines"},
		MutatesAuthority: true,
	},
	{
		Command: "capture-refuter", Operation: reviewCaptureRefuterCaptureOperation, Label: "Review CAPTURE-REFUTER", CollectCapture: true,
		ValueFlags:       []string{"cwd", "repository-context", "lineage", "target", "expected-revision", "agent"},
		BoolFlags:        []string{"execute"},
		MutatesAuthority: true,
	},
	{
		Command: "capture-result", Operation: reviewCaptureResultCaptureOperation, Label: "Review CAPTURE-RESULT", CollectCapture: true,
		ValueFlags:       []string{"cwd", "repository-context", "lineage", "target", "lens", "expected-revision", "subject-hash", "agent", "input"},
		BoolFlags:        []string{"preflight"},
		IntFlags:         []string{"order"},
		MutatesAuthority: true,
		ReadOnlyFlag:     "preflight",
	},
	{
		Command: "capture-unachievable", Operation: reviewCaptureUnachievableCaptureOperation, Label: "Review CAPTURE-UNACHIEVABLE", CollectCapture: true,
		ValueFlags:       []string{"cwd", "repository-context", "lineage", "target", "expected-revision", "request-hash", "reason", "detail"},
		BoolFlags:        []string{"withdraw"},
		MutatesAuthority: true,
	},
	{
		Command: "capture-validation", Operation: reviewCaptureValidationCaptureOperation, Label: "Review CAPTURE-VALIDATION", CollectCapture: true,
		ValueFlags:       []string{"cwd", "repository-context", "lineage", "target", "expected-revision", "request-hash", "agent"},
		BoolFlags:        []string{"execute"},
		MutatesAuthority: true,
	},
	{Command: "acknowledge-approved", Operation: "review.acknowledge-approved", Label: "Review ACKNOWLEDGE-APPROVED"},
	{Command: "recover", Operation: "review.recover", Label: "Review RECOVER"},
	{
		Command: "repair", Operation: r4OperationRepair, Label: "Review REPAIR", Negotiated: true,
		ValueFlags:       []string{"cwd", "lineage", "actor", "reason"},
		BoolFlags:        []string{"preflight"},
		MutatesAuthority: true,
		JoinOnTimeout:    true,
		ReadOnlyFlag:     "preflight",
	},
	{
		Command: "start", Operation: r4OperationStart, Label: "Review START", Negotiated: true,
		ValueFlags: []string{"cwd", "agent", "target", "target-evidence", "lineage", "policy", "request-context", "escalate-item", "escalate-reason",
			"lenses", "lenses-reason", "focus", "base-ref", "projection", "trace", "consent", "locale", "untracked-scope", "intended-untracked",
			"expected-untracked-inventory"},
		BoolFlags:        []string{"committed-only", "workspace-overlay"},
		MutatesAuthority: true,
	},
	{
		Command: "status", Operation: "review.status", Label: "Review STATUS", Negotiated: true,
		ValueFlags: []string{"cwd", "agent", "lineage", "projection", "base-ref", "base-tree", "gate", "recovery-successor-lineage", "recovery-reason",
			"recovery-actor", "recovery-authorization", "repair-actor", "repair-reason", "repair-authorization", "untracked-scope", "intended-untracked",
			"expected-untracked-inventory", "request-context", "escalate-item", "escalate-reason", "lenses", "lenses-reason"},
		BoolFlags:        []string{"committed-only", "workspace-overlay", "action-eligibility", "next-transition", "phase-timings"},
		TimeoutRetryable: true,
	},
	{
		Command: "validate", Operation: ReviewIntegrationOperationValidate, Label: "Review VALIDATE", Negotiated: true,
		ValueFlags: []string{"cwd", "lineage", "gate", "base-ref", "pre-pr-ci-attestation", "policy", "release-configuration", "release-generated",
			"release-provenance", "release-publication-boundary", "release-evidence-freshness"},
	},
}

// reviewIntegrationOperationByCommand finds the negotiated row of a verb.
func reviewIntegrationOperationByCommand(command string) (reviewIntegrationOperationMetadata, bool) {
	for _, row := range reviewIntegrationOperationRegistry {
		if row.Command == command && row.Negotiated {
			return row, true
		}
	}
	return reviewIntegrationOperationMetadata{}, false
}

// reviewIntegrationOperationByName finds any row by its operation name.
func reviewIntegrationOperationByName(operation string) (reviewIntegrationOperationMetadata, bool) {
	for _, row := range reviewIntegrationOperationRegistry {
		if row.Operation == operation {
			return row, true
		}
	}
	return reviewIntegrationOperationMetadata{}, false
}

// reviewCollectCaptureOperationByCommand finds a collect-capture row of a verb.
func reviewCollectCaptureOperationByCommand(command string) (reviewIntegrationOperationMetadata, bool) {
	for _, row := range reviewIntegrationOperationRegistry {
		if row.Command == command && row.CollectCapture {
			return row, true
		}
	}
	return reviewIntegrationOperationMetadata{}, false
}

// reviewIntegrationOperationNames lists the negotiated operations in order.
func reviewIntegrationOperationNames() []string {
	names := []string{}
	for _, row := range reviewIntegrationOperationRegistry {
		if row.Negotiated {
			names = append(names, row.Operation)
		}
	}
	return names
}

// validReviewIntegrationFailureOperation admits negotiated and collect rows.
func validReviewIntegrationFailureOperation(operation string) bool {
	row, ok := reviewIntegrationOperationByName(operation)
	return ok && (row.Negotiated || row.CollectCapture)
}

// reviewLockOperationLabel names an operation in lock prose.
func reviewLockOperationLabel(operation string) string {
	if row, ok := reviewIntegrationOperationByName(operation); ok {
		return row.Label
	}
	return "Review operation"
}

// reviewIntegrationGatesInOrder is the delivery gate vocabulary in order.
var reviewIntegrationGatesInOrder = []reviewtransaction.GateKind{
	reviewtransaction.GatePostApply,
	reviewtransaction.GatePreCommit,
	reviewtransaction.GatePrePush,
	reviewtransaction.GatePrePR,
	reviewtransaction.GateRelease,
}

func validReviewIntegrationGate(gate reviewtransaction.GateKind) bool {
	return slices.Contains(reviewIntegrationGatesInOrder, gate)
}

func reviewIntegrationGateNames() []string {
	names := make([]string, 0, len(reviewIntegrationGatesInOrder))
	for _, gate := range reviewIntegrationGatesInOrder {
		names = append(names, string(gate))
	}
	return names
}

// reviewIntegrationFlagKind is the parse shape of one flag.
type reviewIntegrationFlagKind uint8

const (
	reviewIntegrationValueFlag reviewIntegrationFlagKind = iota
	reviewIntegrationBoolFlag
	reviewIntegrationIntFlag
)

// reviewIntegrationOperationFlagShape maps every accepted flag of an
// operation to its kind, including contract and the help flags.
func reviewIntegrationOperationFlagShape(operation string) map[string]reviewIntegrationFlagKind {
	shape := map[string]reviewIntegrationFlagKind{"contract": reviewIntegrationValueFlag}
	if row, ok := reviewIntegrationOperationByName(operation); ok {
		for _, name := range row.ValueFlags {
			shape[name] = reviewIntegrationValueFlag
		}
		for _, name := range row.BoolFlags {
			shape[name] = reviewIntegrationBoolFlag
		}
		for _, name := range row.IntFlags {
			shape[name] = reviewIntegrationIntFlag
		}
	}
	shape["h"] = reviewIntegrationBoolFlag
	shape["help"] = reviewIntegrationBoolFlag
	return shape
}

// safeReviewIntegrationArguments parses the leading flags of args against the
// operation's flag shape without ever failing loudly. Values parsed before a
// problem stay in the map.
func safeReviewIntegrationArguments(operation string, args []string) (map[string]string, bool) {
	shape := reviewIntegrationOperationFlagShape(operation)
	values := map[string]string{}
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" || arg == "" || arg == "-" || !strings.HasPrefix(arg, "-") {
			return values, true
		}
		name := strings.TrimPrefix(arg, "-")
		name = strings.TrimPrefix(name, "-")
		name, inline, hasInline := strings.Cut(name, "=")
		kind, known := shape[name]
		if !known {
			return values, false
		}
		if kind == reviewIntegrationBoolFlag {
			if !hasInline {
				values[name] = "true"
				continue
			}
			values[name] = inline
			if _, err := strconv.ParseBool(inline); err != nil {
				return values, false
			}
			continue
		}
		value := inline
		if !hasInline {
			if index+1 >= len(args) {
				return values, false
			}
			index++
			value = args[index]
		}
		values[name] = value
		if kind == reviewIntegrationIntFlag {
			if _, err := strconv.Atoi(value); err != nil {
				return values, false
			}
		}
	}
	return values, true
}

// safeReviewIntegrationLineage returns the lineage of a fully valid argument
// list, or nothing.
func safeReviewIntegrationLineage(operation string, args []string) string {
	values, valid := safeReviewIntegrationArguments(operation, args)
	if !valid {
		return ""
	}
	lineage := values["lineage"]
	if !validReviewIntegrationLineage(lineage) {
		return ""
	}
	return lineage
}

// validReviewIntegrationLineage accepts 1..128 bytes of lower-case letters,
// digits and single inner dashes.
func validReviewIntegrationLineage(value string) bool {
	if value == "" || len(value) > 128 {
		return false
	}
	if strings.HasPrefix(value, "-") || strings.HasSuffix(value, "-") || strings.Contains(value, "--") {
		return false
	}
	for index := 0; index < len(value); index++ {
		char := value[index]
		if (char < 'a' || char > 'z') && (char < '0' || char > '9') && char != '-' {
			return false
		}
	}
	return true
}

// reviewIntegrationContractArgument scans every argument for --contract.
func reviewIntegrationContractArgument(args []string) (provided bool, value string, missing bool) {
	return r4ScanNamedArgument(args, "contract")
}

// reviewNamedArgument scans every argument for --<name>.
func reviewNamedArgument(args []string, name string) (provided bool, value string, missing bool) {
	return r4ScanNamedArgument(args, name)
}

// r4ScanNamedArgument applies the whole-list scan both argument helpers
// share: the last occurrence wins, a bare flag takes the next argument, and a
// bare flag in last position reports a missing value at once.
func r4ScanNamedArgument(args []string, name string) (provided bool, value string, missing bool) {
	bare := "--" + name
	inline := bare + "="
	for index := 0; index < len(args); index++ {
		arg := args[index]
		switch {
		case arg == bare:
			if index+1 >= len(args) {
				return true, "", true
			}
			index++
			provided, value = true, args[index]
		case strings.HasPrefix(arg, inline):
			provided, value = true, strings.TrimPrefix(arg, inline)
		}
	}
	return provided, value, false
}

// reviewIntegrationOperationMutates reports whether these arguments may
// mutate review authority.
func reviewIntegrationOperationMutates(metadata reviewIntegrationOperationMetadata, args []string) bool {
	if !metadata.MutatesAuthority {
		return false
	}
	if metadata.ReadOnlyFlag == "" {
		return true
	}
	values, valid := safeReviewIntegrationArguments(metadata.Operation, args)
	if !valid {
		return true
	}
	raw, present := values[metadata.ReadOnlyFlag]
	if !present {
		return true
	}
	readOnly, err := strconv.ParseBool(raw)
	return err != nil || !readOnly
}

// reviewIntegrationTimeoutRetryable reports whether a timeout of these
// arguments may simply be retried.
func reviewIntegrationTimeoutRetryable(metadata reviewIntegrationOperationMetadata, args []string) bool {
	if !metadata.TimeoutRetryable || reviewIntegrationOperationMutates(metadata, args) {
		return false
	}
	values, valid := safeReviewIntegrationArguments(metadata.Operation, args)
	if !valid {
		return false
	}
	for name := range values {
		if strings.HasPrefix(name, "repair-") || strings.HasPrefix(name, "recovery-") {
			return false
		}
	}
	return true
}

// reviewIntegrationFailureRoute decides whether an invocation is negotiated
// and refuses an unusable --contract before anything runs.
func reviewIntegrationFailureRoute(args []string) (string, bool, *ReviewIntegrationFailure) {
	if len(args) == 0 {
		return "", false, nil
	}
	row, ok := reviewIntegrationOperationByCommand(args[0])
	if !ok {
		return "", false, nil
	}
	rest := args[1:]
	provided, value, missing := reviewIntegrationContractArgument(rest)
	if !provided {
		return row.Operation, row.Command == "capabilities", nil
	}
	refuse := func(code, text string) (string, bool, *ReviewIntegrationFailure) {
		failure := newReviewIntegrationPreflightFailure(row.Operation, code, text)
		failure.LineageID = safeReviewIntegrationLineage(row.Operation, rest)
		return row.Operation, true, &failure
	}
	switch {
	case missing:
		return refuse(reviewIntegrationInvalidRequestCode, reviewIntegrationGenericPreflightMessage)
	case value == "":
		return refuse("empty_contract", "The review integration contract cannot be empty.")
	case value != ReviewIntegrationContractV2:
		return refuse("unsupported_contract", "The requested review integration contract is not supported.")
	}
	return row.Operation, true, nil
}

// reviewIntegrationNegotiation reports whether a parsed flag set asked for
// the negotiated contract, refusing an unsupported one.
func reviewIntegrationNegotiation(flags *flag.FlagSet, contract string) (bool, error) {
	if !reviewFlagWasProvided(flags, "contract") {
		return false, nil
	}
	if err := validateReviewIntegrationContract(contract); err != nil {
		return false, err
	}
	return true, nil
}

// reviewFlagWasProvided reports whether the flag was set on the command line.
func reviewFlagWasProvided(flags *flag.FlagSet, name string) bool {
	seen := false
	flags.Visit(func(entry *flag.Flag) {
		if entry.Name == name {
			seen = true
		}
	})
	return seen
}

// ReviewIntegrationFailure is the lsh.review-integration.failure/v2 document.
type ReviewIntegrationFailure struct {
	Schema                 string                           `json:"schema"`
	Contract               string                           `json:"contract"`
	Operation              string                           `json:"operation"`
	Phase                  string                           `json:"phase"`
	Code                   string                           `json:"code"`
	Message                string                           `json:"message"`
	MutationOutcome        ReviewMutationOutcome            `json:"mutation_outcome"`
	AuthorityApplicability string                           `json:"authority_applicability"`
	RetrySafe              bool                             `json:"retry_safe"`
	Replayability          reviewtransaction.Replayability  `json:"replayability"`
	LineageID              string                           `json:"lineage_id,omitempty"`
	TargetIdentity         string                           `json:"target_identity,omitempty"`
	RequestDigest          string                           `json:"request_digest,omitempty"`
	ProgressIdentity       string                           `json:"progress_identity,omitempty"`
	RequiredInputs         []string                         `json:"required_inputs"`
	NextAction             string                           `json:"next_action"`
	CauseCategory          string                           `json:"cause_category,omitempty"`
	Cause                  string                           `json:"cause,omitempty"`
	Context                *ReviewIntegrationFailureContext `json:"context,omitempty"`
	Continuation           *ReviewStopContinuation          `json:"continuation,omitempty"`
}

// ReviewIntegrationFailureContext carries exactly one diagnostic variant.
type ReviewIntegrationFailureContext struct {
	ScopeChange *ReviewIntegrationScopeChange `json:"scope_change,omitempty"`
	TargetDrift *ReviewIntegrationTargetDrift `json:"target_drift,omitempty"`
}

// ReviewIntegrationTargetDrift explains a stale negotiated START target.
type ReviewIntegrationTargetDrift struct {
	Expected            ReviewIntegrationNegotiatedComponents `json:"expected"`
	Actual              ReviewIntegrationNegotiatedComponents `json:"actual"`
	DifferingComponents []string                              `json:"differing_components"`
}

// ReviewIntegrationNegotiatedComponents are the identity parts of a target.
type ReviewIntegrationNegotiatedComponents struct {
	Kind          string `json:"kind"`
	Projection    string `json:"projection"`
	BaseTree      string `json:"base_tree,omitempty"`
	CandidateTree string `json:"candidate_tree"`
	PathsDigest   string `json:"paths_digest"`
}

// ReviewIntegrationScopeChange is the public projection of gate scope
// diagnostics; path lists never leave the process.
type ReviewIntegrationScopeChange struct {
	Expected               ReviewIntegrationScopeTarget `json:"expected"`
	Actual                 ReviewIntegrationScopeTarget `json:"actual"`
	DifferingPathCount     int                          `json:"differing_path_count"`
	DifferingPathsDigest   string                       `json:"differing_paths_digest"`
	PredecessorLineageID   string                       `json:"predecessor_lineage_id"`
	PredecessorRevision    string                       `json:"predecessor_revision"`
	RecoveryOperation      string                       `json:"recovery_operation"`
	RecoveryRequiredInputs []string                     `json:"recovery_required_inputs"`
}

// ReviewIntegrationScopeTarget is one side of a scope change.
type ReviewIntegrationScopeTarget struct {
	CandidateTree string `json:"candidate_tree"`
	PathsDigest   string `json:"paths_digest"`
}

// ReviewStopContinuation is the single runnable follow-up a stop may carry.
type ReviewStopContinuation struct {
	Operation   string   `json:"operation"`
	Command     string   `json:"command"`
	Agent       string   `json:"agent,omitempty"`
	StaleAssets []string `json:"stale_assets,omitempty"`
	Detail      string   `json:"detail,omitempty"`
}

// ReviewIntegrationFailureError pairs a failure envelope with its native
// cause for the caller's error channel.
type ReviewIntegrationFailureError struct {
	Failure            ReviewIntegrationFailure
	cause              error
	defectReportClause string
	operatorMessage    string
}

func newReviewIntegrationFailureError(failure ReviewIntegrationFailure, cause error) *ReviewIntegrationFailureError {
	return &ReviewIntegrationFailureError{Failure: failure, cause: cause}
}

func (err *ReviewIntegrationFailureError) Error() string {
	headline := err.operatorMessage
	if headline == "" {
		headline = err.Failure.Message
	}
	return headline + " [" + err.Failure.Code + "]" + err.defectReportClause
}

func (err *ReviewIntegrationFailureError) Unwrap() error {
	return err.cause
}

// reviewPreflightReason is the closed classification of a "nothing started"
// refusal.
type reviewPreflightReason struct {
	Code           string
	Message        string
	RequiredInputs []string
	NextAction     string
	Context        *ReviewIntegrationFailureContext
	RetrySafeFalse bool
}

var (
	reviewPreflightStaleTargetReason = reviewPreflightReason{
		Code:       reviewPreflightStaleTargetCode,
		Message:    reviewPreflightStaleTargetMessage,
		NextAction: r4NextStatus,
	}
	reviewPreflightUntrackedScopeReason = reviewPreflightReason{
		Code:       "untracked_scope_undiscoverable",
		Message:    "The untracked review scope could not be discovered from the repository working tree; the cause names the blocking path and the way out.",
		NextAction: r4NextStop,
	}
	reviewPreflightManagedAssetsReason = reviewPreflightReason{
		Code:       r4CodeManagedAssets,
		Message:    "Managed reviewer assets are outdated; synchronize them before starting review.",
		NextAction: r4NextStop,
	}
	reviewPreflightDirectRouteUncompletableReason = reviewPreflightReason{
		Code:       "direct_start_uncompletable",
		Message:    "The direct (non-negotiated) review start route cannot host a completable review: no reviewer lens can capture a result against the lineage it would create. Rerun with the negotiated contract form.",
		NextAction: r4NextStart,
	}
	reviewPreflightEmptyCandidateReason = reviewPreflightReason{
		Code:           "empty_candidate_scope",
		Message:        "The review candidate has no pending changes to freeze; name the base to compare against before retrying.",
		RequiredInputs: []string{r4InputBaseRef},
		NextAction:     r4NextCorrectRequest,
	}
	reviewPreflightCaptureBindingMismatchReason = reviewPreflightReason{
		Code:       "capture_binding_mismatch",
		Message:    "The capture binding does not match the current review authority; re-derive the exact next transition before retrying.",
		NextAction: r4NextStatus,
	}
	reviewPreflightSlotOccupiedReason = reviewPreflightReason{
		Code:       reviewerResultSlotOccupiedCode,
		Message:    "A different reviewer result already occupies this immutable slot; re-derive the exact next transition before retrying.",
		NextAction: r4NextStatus,
	}
	reviewPreflightProviderCaptureRefusedReason = reviewPreflightReason{
		Code:       "provider_capture_result_refused",
		Message:    "The provider role capture result was refused on both admission attempts; the provider, not the request, produced a malformed result.",
		NextAction: r4NextStatus,
	}
)

// reviewIntegrationPreflightError marks a refusal raised before anything
// started, optionally with its classification and continuation.
type reviewIntegrationPreflightError struct {
	cause        error
	reason       *reviewPreflightReason
	continuation *ReviewStopContinuation
}

func (err *reviewIntegrationPreflightError) Error() string {
	return err.cause.Error()
}

func (err *reviewIntegrationPreflightError) Unwrap() error {
	return err.cause
}

func (err *reviewIntegrationPreflightError) classification() reviewPreflightReason {
	if err.reason != nil {
		return *err.reason
	}
	return reviewPreflightReason{
		Code:       reviewIntegrationInvalidRequestCode,
		Message:    reviewIntegrationGenericPreflightMessage,
		NextAction: r4NextCorrectRequest,
	}
}

func reviewPreflightError(err error) error {
	if err == nil {
		return nil
	}
	return &reviewIntegrationPreflightError{cause: err}
}

func reviewPreflightRefusal(reason reviewPreflightReason, err error) error {
	if err == nil {
		return nil
	}
	copied := reason
	return &reviewIntegrationPreflightError{cause: err, reason: &copied}
}

func reviewPreflightRefusalWithContinuation(reason reviewPreflightReason, err error, continuation *ReviewStopContinuation) error {
	if err == nil {
		return nil
	}
	copied := reason
	return &reviewIntegrationPreflightError{cause: err, reason: &copied, continuation: continuation}
}

// newReviewIntegrationPreflightFailure builds a "nothing started" failure.
func newReviewIntegrationPreflightFailure(operation, code, message string) ReviewIntegrationFailure {
	failure := ReviewIntegrationFailure{
		Schema:                 ReviewIntegrationFailureSchemaV2,
		Contract:               ReviewIntegrationContractV2,
		Operation:              operation,
		Phase:                  r4PhasePreflight,
		Code:                   code,
		MutationOutcome:        ReviewMutationNotStarted,
		AuthorityApplicability: r4ApplicabilityNotEval,
		RetrySafe:              true,
		Replayability:          reviewtransaction.ReplayabilityNotReplayable,
		RequiredInputs:         []string{},
		NextAction:             r4NextCorrectRequest,
	}
	failure.Message = message
	return failure
}

// r4Dimensions rewrites the classification dimensions of a failure in one
// call; fields it does not take keep their value.
func (failure *ReviewIntegrationFailure) r4Dimensions(phase string, outcome ReviewMutationOutcome, applicability string, retry bool, replay reviewtransaction.Replayability, next string) {
	failure.Phase = phase
	failure.MutationOutcome = outcome
	failure.AuthorityApplicability = applicability
	failure.RetrySafe = retry
	failure.Replayability = replay
	failure.NextAction = next
}

// newReviewIntegrationFailure classifies a native error into the negotiated
// failure envelope. The first matching branch wins; anything unanticipated
// keeps the unknown-outcome residue.
func newReviewIntegrationFailure(operation string, args []string, runErr error) ReviewIntegrationFailure {
	failure := ReviewIntegrationFailure{
		Schema:                 ReviewIntegrationFailureSchemaV2,
		Contract:               ReviewIntegrationContractV2,
		Operation:              operation,
		Phase:                  r4PhaseNativeRunning,
		Code:                   r4CodeOutcomeUnknown,
		Message:                "The negotiated review operation failed without authoritative mutation evidence.",
		MutationOutcome:        ReviewMutationUnknown,
		AuthorityApplicability: r4ApplicabilityNotEval,
		RetrySafe:              false,
		Replayability:          reviewtransaction.ReplayabilityStatusRequired,
		RequiredInputs:         []string{},
		NextAction:             r4NextStatus,
		LineageID:              safeReviewIntegrationLineage(operation, args),
		Cause:                  reviewIntegrationFailureCause(runErr),
	}
	label := reviewLockOperationLabel(operation)
	notStarted := ReviewMutationNotStarted
	manual := reviewtransaction.ReplayabilityManualActionRequired
	notReplayable := reviewtransaction.ReplayabilityNotReplayable

	var (
		disabled        *reviewtransaction.RDDDisabledError
		inexact         *reviewtransaction.CompactRecoveryAuthorizationInexactError
		atomicConflict  *reviewtransaction.CompactAtomicStartConflictError
		startContext    *reviewStartContextError
		revisionClash   *reviewtransaction.CompactRevisionConflictError
		preLock         *reviewtransaction.StoreLockPreAcquisitionError
		gitTimeout      *reviewtransaction.GitCommandTimeoutError
		gitFailure      *reviewtransaction.GitCommandError
		gitControl      *reviewtransaction.GitProcessControlError
		preflight       *reviewIntegrationPreflightError
		lockTimeout     *reviewtransaction.AuthorityLockTimeoutError
		lockCancelled   *reviewtransaction.AuthorityLockCancelledError
		targetResolve   *reviewtransaction.GateTargetResolutionError
		gateDenied      ReviewGateDeniedError
		receiptDiscover *ReviewReceiptDiscoveryError
	)

	switch {
	case errors.Is(runErr, errReviewDeclinedForCandidate):
		failure.Code = "review_declined"
		failure.r4Dimensions(r4PhasePreNative, notStarted, r4ApplicabilityNotEval, true, notReplayable, r4NextStart)
		failure.Message = "The operator declined the one-time review consent for this candidate; nothing was persisted."
	case errors.As(runErr, &disabled):
		failure.Code = "review_disabled"
		failure.r4Dimensions(r4PhasePreNative, notStarted, r4ApplicabilityNotEval, false, notReplayable, r4NextStop)
		failure.Message = "Receipt-driven development is disabled; this operation never started."
		failure.Cause = reviewIntegrationFailureCause(disabled)
	case errors.As(runErr, &inexact):
		failure.Code = "escalated_recovery_authorization_inexact"
		next := r4NextStop
		failure.Message = "The escalated recovery authority carries an authorization that does not match the exact binding; no advertised repair operation admits this shape."
		if inexact.Repairable {
			next = r4NextRepair
			failure.Message = "The escalated recovery authority carries a schema-prefixed authorization that does not match the exact binding; run review repair to derive the provider-owned disposition."
		}
		failure.r4Dimensions(r4PhasePreNative, notStarted, r4ApplicabilityCurrent, false, manual, next)
	case errors.As(runErr, &atomicConflict):
		failure.Code = "atomic_start_conflict"
		failure.r4Dimensions(r4PhasePreNative, notStarted, r4ApplicabilityCurrent, true, notReplayable, r4NextCorrectRequest)
		failure.Message = "The exact START binding conflicts with the active authority at this lineage; no authority was changed."
		if validReviewIntegrationLineage(atomicConflict.LineageID) {
			failure.LineageID = atomicConflict.LineageID
		}
		failure.Cause = reviewIntegrationFailureCause(atomicConflict)
	case errors.As(runErr, &startContext):
		failure.Code = "candidate_context_unavailable"
		failure.LineageID = startContext.LineageID
		headline := "Frozen candidate context could not be rendered before START authority creation."
		if startContext.AuthoritySelected {
			headline = "Frozen candidate context could not be rendered for the selected durable START authority."
			failure.r4Dimensions(r4PhaseNativeCommitted, ReviewMutationUnknown, r4ApplicabilityCurrent, false, reviewtransaction.ReplayabilityStatusRequired, r4NextStatus)
			failure.RequiredInputs = []string{r4InputLineage}
		} else {
			failure.r4Dimensions(r4PhasePreNative, notStarted, r4ApplicabilityNotEval, false, manual, r4NextStop)
		}
		failure.Message = reviewStartContextFailureMessage(headline, reviewStartContextBoundRemedy(startContext.Cause))
	case errors.Is(runErr, reviewtransaction.ErrStoreLockContended):
		failure.Code = "authority_lock_contention"
		failure.r4Dimensions(r4PhasePreNative, notStarted, r4ApplicabilityNotEval, true, notReplayable, r4NextBackoff)
		failure.Message = label + " lost a transient race for the authority lock; nothing was evaluated or written, so retry."
	case errors.As(runErr, &revisionClash):
		failure.Code = "authority_revision_conflict"
		failure.r4Dimensions(r4PhasePreNative, notStarted, r4ApplicabilityCurrent, true, notReplayable, r4NextBackoff)
		failure.Message = label + " lost the authority revision to a concurrent writer; this operation published nothing, so retry."
		if failure.LineageID == "" && validReviewIntegrationLineage(revisionClash.LineageID) {
			failure.LineageID = revisionClash.LineageID
		}
		failure.Cause = reviewIntegrationFailureCause(revisionClash)
	case errors.As(runErr, &preLock):
		failure.Code = "store_lock_unavailable"
		failure.r4Dimensions(r4PhasePreNative, notStarted, r4ApplicabilityNotEval, true, manual, r4NextBackoff)
		failure.Message = "The authoritative review store lock could not be acquired before review authority mutation: " + preLock.Error()
	case errors.As(runErr, &gitTimeout) && gitTimeout.Aggregate:
		return reviewOperationTimeoutFailure(failure, operation, args)
	case gitTimeout != nil:
		failure.Code = "git_command_timeout"
		failure.r4Dimensions(r4PhasePreNative, notStarted, r4ApplicabilityNotEval, false, manual, r4NextStop)
		failure.Message = "A bounded Git subprocess timed out before review authority mutation."
		failure.Cause = reviewIntegrationFailureCause(gitTimeout)
	case errors.As(runErr, &gitFailure):
		failure.r4Dimensions(r4PhasePreNative, notStarted, r4ApplicabilityNotEval, false, manual, r4NextStop)
		if reviewGitOwnershipRefusal(gitFailure) {
			failure.Code = reviewGitTrustRefusalCode
			failure.Message = reviewGitTrustRefusalAction
		} else {
			failure.Code = "git_command_failed"
			failure.Message = "A Git subprocess failed before review authority mutation."
		}
		failure.Cause = reviewIntegrationFailureCause(gitFailure)
	case errors.As(runErr, &gitControl):
		failure.Code = "git_command_failed"
		failure.r4Dimensions(r4PhasePreNative, notStarted, r4ApplicabilityNotEval, false, manual, r4NextStop)
		failure.Message = "A Git subprocess could not be started or controlled before review authority mutation: " + gitControl.Error()
		failure.Cause = reviewIntegrationFailureCause(gitControl)
	case errors.Is(runErr, context.DeadlineExceeded):
		return reviewOperationTimeoutFailure(failure, operation, args)
	case errors.As(runErr, &preflight):
		reason := preflight.classification()
		fresh := newReviewIntegrationPreflightFailure(operation, reason.Code, reason.Message)
		fresh.Schema, fresh.Contract, fresh.LineageID = failure.Schema, failure.Contract, failure.LineageID
		fresh.RequiredInputs = append([]string{}, reason.RequiredInputs...)
		fresh.NextAction = reason.NextAction
		if reason.RetrySafeFalse || reason.Code == reviewTransportCapabilityUnsupportedCode || reason.Code == reviewImmutableTransportUnsupportedCode {
			fresh.RetrySafe = false
		}
		if reason.Context != nil {
			fresh.Context = reason.Context
		}
		fresh.Cause = reviewIntegrationFailureCause(preflight)
		fresh.Continuation = preflight.continuation
		return fresh
	case errors.As(runErr, &lockTimeout):
		failure.Code = "authority_lock_timeout"
		failure.r4Dimensions(r4PhasePreNative, notStarted, r4ApplicabilityNotEval, true, manual, r4NextBackoff)
		failure.Message = label + " could not acquire the authority lock within the bounded wait."
	case errors.As(runErr, &lockCancelled):
		failure.Code = "authority_lock_cancelled"
		failure.r4Dimensions(r4PhasePreNative, notStarted, r4ApplicabilityNotEval, false, manual, r4NextStop)
		failure.Message = label + " authority lock acquisition was cancelled."
	case errors.As(runErr, &targetResolve):
		failure.Code = "target_resolution_failed"
		failure.r4Dimensions(r4PhasePreNative, notStarted, r4ApplicabilityNotEval, true, notReplayable, r4NextCorrectRequest)
		failure.RequiredInputs = []string{r4InputBaseRef}
		failure.Message = "The publication target cannot be resolved; configure an upstream or pass --base-ref <remote>/<branch>."
	case errors.As(runErr, &gateDenied):
		r4ClassifyGateDenial(&failure, gateDenied)
	case errors.As(runErr, &receiptDiscover):
		r4ClassifyReceiptDiscovery(&failure, receiptDiscover)
	case operation == "review.capabilities" || operation == "review.status" || operation == ReviewIntegrationOperationValidate:
		failure.Code = "operation_failed"
		failure.r4Dimensions(r4PhasePreNative, notStarted, failure.AuthorityApplicability, true, notReplayable, r4NextRetry)
		failure.Message = "The negotiated read-only review operation failed safely."
	default:
		failure.Cause = reviewIntegrationFailureCause(runErr)
	}
	return failure
}

// r4ClassifyGateDenial rewrites a failure for a delivery gate denial.
func r4ClassifyGateDenial(failure *ReviewIntegrationFailure, denied ReviewGateDeniedError) {
	failure.Code = "gate_" + strings.ReplaceAll(string(denied.Result), "-", "_")
	failure.r4Dimensions(r4PhasePreflight, ReviewMutationNotStarted, r4ApplicabilityCurrent, true,
		reviewtransaction.ReplayabilityManualActionRequired, reviewGateAction(denied.Result))
	failure.Message = "The review delivery gate denied the current target."
	scope := denied.Context.ScopeChange
	if denied.Context.Gate != "" && scope != nil {
		failure.Context = publicReviewScopeChangeContext(scope)
	}
	if denied.Result == reviewtransaction.GateScopeChanged && scope != nil {
		failure.RetrySafe = false
		failure.RequiredInputs = append([]string{}, scope.RecoveryRequiredInputs...)
	}
}

// r4ClassifyReceiptDiscovery rewrites a failure for a receipt discovery
// refusal, starting from the row defaults and adjusting per kind.
func r4ClassifyReceiptDiscovery(failure *ReviewIntegrationFailure, discovery *ReviewReceiptDiscoveryError) {
	failure.Code = string(discovery.Kind)
	failure.r4Dimensions(r4PhasePreNative, ReviewMutationNotStarted, r4ApplicabilityUnrelate, false,
		reviewtransaction.ReplayabilityManualActionRequired, r4NextStop)
	failure.Message = "No unique exact review receipt applies to the live gate target."
	switch discovery.Kind {
	case ReviewReceiptMissing:
		failure.AuthorityApplicability = r4ApplicabilityNotEval
		failure.NextAction = r4NextStart
	case ReviewReceiptUnrelated:
		failure.Message = "No approved review receipt covers this candidate; review it with lsh review start."
		failure.NextAction = r4NextStatus
	case ReviewReceiptScopeChanged:
		if discovery.Context != nil {
			failure.Context = publicReviewScopeChangeContext(discovery.Context.ScopeChange)
			failure.AuthorityApplicability = r4ApplicabilityCurrent
			if failure.Context != nil {
				failure.RequiredInputs = append([]string{}, failure.Context.ScopeChange.RecoveryRequiredInputs...)
			}
		}
		failure.NextAction = r4NextMaintainer
	case ReviewReceiptAmbiguous:
		if discovery.DeterministicallyStaleOnly {
			failure.AuthorityApplicability = r4ApplicabilityNotEval
			failure.Message = "No terminal review receipt governs this candidate."
			if len(discovery.Candidates) > 0 {
				failure.Message += " A prior lineage is available for optional recovery instead of a fresh review: " + strings.Join(discovery.Candidates, ", ") + "."
			}
			failure.NextAction = r4NextStart
			failure.RequiredInputs = []string{}
		} else {
			failure.AuthorityApplicability = r4ApplicabilityAmbig
			failure.RequiredInputs = []string{r4InputLineage}
			failure.NextAction = r4NextStatus
		}
	case ReviewAuthorityCorrupted:
		failure.AuthorityApplicability = r4ApplicabilityCorrupt
		failure.CauseCategory = discovery.Category
	case ReviewGateRemoteFetchRequired:
		failure.Message = "The advertised publication base commit is not available locally; fetch the publication remote, then retry the same gate."
		failure.AuthorityApplicability = r4ApplicabilityNotEval
		failure.RetrySafe = true
		failure.NextAction = r4NextRetry
	case ReviewAuthorityInventoryBusy:
		failure.Message = "The review authority store is busy with a concurrent review operation; retry the same gate."
		failure.AuthorityApplicability = r4ApplicabilityNotEval
		failure.RetrySafe = true
		failure.NextAction = r4NextRetry
	case ReviewAuthorityLockUnverifiable:
		failure.Message = "The review authority store lock records a holder this host cannot verify; verify it on the recorded host, or remove the lock only if that machine is known idle."
		failure.AuthorityApplicability = r4ApplicabilityNotEval
		failure.NextAction = r4NextMaintainer
	}
}

// publicReviewScopeChangeContext projects gate scope diagnostics into the
// public envelope, leaving every path list behind.
func publicReviewScopeChangeContext(scope *reviewtransaction.GateScopeChangeDiagnostics) *ReviewIntegrationFailureContext {
	if scope == nil {
		return nil
	}
	return &ReviewIntegrationFailureContext{ScopeChange: &ReviewIntegrationScopeChange{
		Expected:               ReviewIntegrationScopeTarget{CandidateTree: scope.Expected.CandidateTree, PathsDigest: scope.Expected.PathsDigest},
		Actual:                 ReviewIntegrationScopeTarget{CandidateTree: scope.Actual.CandidateTree, PathsDigest: scope.Actual.PathsDigest},
		DifferingPathCount:     scope.DifferingPathCount,
		DifferingPathsDigest:   scope.DifferingPathsDigest,
		PredecessorLineageID:   scope.PredecessorLineageID,
		PredecessorRevision:    scope.PredecessorRevision,
		RecoveryOperation:      scope.RecoveryOperation,
		RecoveryRequiredInputs: append([]string{}, scope.RecoveryRequiredInputs...),
	}}
}

// reviewOperationTimeoutFailure turns a failure into an aggregate-timeout
// failure whose route depends on the operation's mutation truth.
func reviewOperationTimeoutFailure(failure ReviewIntegrationFailure, operation string, args []string) ReviewIntegrationFailure {
	failure.Code = "operation_timeout"
	failure.Message = "The negotiated review operation exceeded its aggregate time budget."
	row, known := reviewIntegrationOperationByName(operation)
	switch {
	case known && reviewIntegrationTimeoutRetryable(row, args):
		failure.r4Dimensions(r4PhasePreNative, ReviewMutationNotStarted, r4ApplicabilityNotEval, true, reviewtransaction.ReplayabilityNotReplayable, r4NextRetry)
	case known && reviewIntegrationOperationMutates(row, args):
		failure.r4Dimensions(r4PhaseNativeRunning, ReviewMutationUnknown, r4ApplicabilityNotEval, false, reviewtransaction.ReplayabilityStatusRequired, r4NextStatus)
	default:
		failure.r4Dimensions(r4PhasePreNative, ReviewMutationNotStarted, r4ApplicabilityNotEval, false, reviewtransaction.ReplayabilityManualActionRequired, r4NextStop)
	}
	return failure
}

// reviewIntegrationFailureCause renders the scrubbed, bounded first line of
// a native error.
func reviewIntegrationFailureCause(err error) string {
	if err == nil {
		return ""
	}
	text := reviewScrubDefectReportField(strings.ReplaceAll(err.Error(), "\r", "\n"))
	if utf8.RuneCountInString(text) > reviewIntegrationFailureCauseLimit {
		text = strings.TrimSpace(string([]rune(text)[:reviewIntegrationFailureCauseLimit]))
	}
	return text
}

var (
	r4FailurePhases          = []string{r4PhasePreflight, r4PhasePreNative, r4PhaseNativeRunning, r4PhaseNativeCommitted, r4PhaseReconciliation}
	r4FailureOutcomes        = []ReviewMutationOutcome{ReviewMutationNotStarted, ReviewMutationUnknown, ReviewMutationCommitted}
	r4FailureApplicabilities = []string{r4ApplicabilityCurrent, r4ApplicabilityUnrelate, r4ApplicabilityAmbig, r4ApplicabilityCorrupt, r4ApplicabilityNotEval}
	r4FailureReplayabilities = []reviewtransaction.Replayability{
		reviewtransaction.ReplayabilityNotReplayable,
		reviewtransaction.ReplayabilityExactReplaySafe,
		reviewtransaction.ReplayabilityStatusRequired,
		reviewtransaction.ReplayabilityManualActionRequired,
	}
	r4FailureInputs = []string{r4InputLineage, "predecessor_lineage_id", "expected_predecessor_revision", "successor_lineage_id",
		"disposition", "reason", "actor", "incident", "maintainer_authorization", r4InputBaseRef}
	r4ScopeRecoveryInputs = []string{"predecessor_lineage_id", "expected_predecessor_revision", "successor_lineage_id", "disposition", "reason", "actor"}
)

func supportedReviewIntegrationFailureInput(input string) bool {
	return slices.Contains(r4FailureInputs, input)
}

func validReviewIntegrationFailureCode(code string) bool {
	if code == "" {
		return false
	}
	for index := 0; index < len(code); index++ {
		char := code[index]
		if (char < 'a' || char > 'z') && (char < '0' || char > '9') && char != '_' {
			return false
		}
	}
	return true
}

// Validate checks the failure document against the published contract; the
// first broken rule wins.
func (failure ReviewIntegrationFailure) Validate() error {
	if failure.Schema != ReviewIntegrationFailureSchemaV2 || failure.Contract != ReviewIntegrationContractV2 || !validReviewIntegrationFailureOperation(failure.Operation) {
		return errors.New("invalid negotiated review failure identity")
	}
	message := failure.Message
	if !validReviewIntegrationFailureCode(failure.Code) || message == "" || message != strings.TrimSpace(message) || len(message) > 240 || strings.ContainsAny(message, "\r\n") {
		return errors.New("invalid negotiated review failure message")
	}
	if !slices.Contains(r4FailurePhases, failure.Phase) {
		return errors.New("invalid negotiated review failure phase")
	}
	if !slices.Contains(r4FailureOutcomes, failure.MutationOutcome) {
		return errors.New("invalid negotiated review mutation outcome")
	}
	if !slices.Contains(r4FailureApplicabilities, failure.AuthorityApplicability) {
		return errors.New("invalid negotiated review authority applicability")
	}
	if !slices.Contains(r4FailureReplayabilities, failure.Replayability) {
		return errors.New("invalid negotiated review failure replayability")
	}
	if failure.RequiredInputs == nil || strings.TrimSpace(failure.NextAction) == "" {
		return errors.New("negotiated review failure action is incomplete")
	}
	if failure.Cause != "" && (strings.ContainsAny(failure.Cause, "\r\n") || utf8.RuneCountInString(failure.Cause) > reviewIntegrationFailureCauseLimit) {
		return errors.New("invalid negotiated review failure cause")
	}
	for _, input := range failure.RequiredInputs {
		if !supportedReviewIntegrationFailureInput(input) {
			return errors.New("unsupported negotiated review failure input")
		}
	}
	if failure.Context != nil {
		if err := r4ValidateFailureContext(failure); err != nil {
			return err
		}
	}
	if err := r4ValidateReplayIdentity(failure); err != nil {
		return err
	}
	if (failure.Code == r4CodeManagedAssets) != (failure.Continuation != nil) {
		// refusal:by-design world-action: an envelope that breaks this pairing is a producer defect; the exit is a code fix
		return errors.New("managed_assets_outdated failures must carry exactly the sync continuation")
	}
	if failure.Continuation != nil && validateManagedAssetsContinuation(failure.Continuation) != nil {
		// refusal:by-design world-action: a malformed continuation is a producer defect; the exit is a code fix
		return errors.New("invalid negotiated review failure continuation")
	}
	return nil
}

// r4ValidateFailureContext checks the single diagnostic variant a failure
// context may carry.
func r4ValidateFailureContext(failure ReviewIntegrationFailure) error {
	scope, drift := failure.Context.ScopeChange, failure.Context.TargetDrift
	if (scope == nil) == (drift == nil) {
		return errors.New("negotiated review failure context carries exactly one variant")
	}
	if scope != nil {
		if failure.Operation != ReviewIntegrationOperationValidate {
			return errors.New("negotiated review scope context is not a gate denial")
		}
		complete := (failure.Code == "gate_scope_changed" || failure.Code == string(ReviewReceiptScopeChanged)) &&
			scope.DifferingPathCount >= 0 && scope.DifferingPathCount <= 1000000 &&
			validReviewGitTree(scope.Expected.CandidateTree) && validReviewGitTree(scope.Actual.CandidateTree) &&
			validReviewCapabilitySHA256(scope.Expected.PathsDigest) && validReviewCapabilitySHA256(scope.Actual.PathsDigest) &&
			validReviewCapabilitySHA256(scope.DifferingPathsDigest) && validReviewCapabilitySHA256(scope.PredecessorRevision) &&
			validReviewIntegrationLineage(scope.PredecessorLineageID) &&
			scope.RecoveryOperation == "review.recover" &&
			slices.Equal(failure.RequiredInputs, scope.RecoveryRequiredInputs) &&
			slices.Equal(scope.RecoveryRequiredInputs, r4ScopeRecoveryInputs)
		if !complete {
			return errors.New("negotiated review scope-change diagnostics are incomplete")
		}
		return nil
	}
	if failure.Operation != r4OperationStart || failure.Code != reviewPreflightStaleTargetCode {
		return errors.New("negotiated review target-drift context is stale-target scoped")
	}
	names := drift.DifferingComponents
	if !validReviewTargetDriftComponents(drift.Expected) || !validReviewTargetDriftComponents(drift.Actual) ||
		len(names) == 0 || len(names) > 5 || drift.Expected == drift.Actual {
		return errors.New("negotiated review target-drift diagnostics are incomplete")
	}
	seen := map[string]bool{}
	for _, name := range names {
		if !reviewTargetDriftComponentNames[name] || seen[name] {
			return errors.New("negotiated review target-drift names an unknown component")
		}
		seen[name] = true
	}
	return nil
}

// r4ValidateReplayIdentity checks lineage, digests and the replay routes of
// an unknown or exactly replayable outcome.
func r4ValidateReplayIdentity(failure ReviewIntegrationFailure) error {
	lineage, target, request, progress := failure.LineageID, failure.TargetIdentity, failure.RequestDigest, failure.ProgressIdentity
	repair := failure.Operation == r4OperationRepair
	if (lineage != "" && !validReviewIntegrationLineage(lineage)) ||
		(target != "" && !validReviewCapabilitySHA256(target)) ||
		(request != "" && !validReviewCapabilitySHA256(request)) ||
		(progress != "" && !validReviewCapabilitySHA256(progress)) ||
		(request != "" && lineage == "") ||
		(progress != "" && (request == "" || !repair)) ||
		(repair && request != "" && progress == "") {
		return errors.New("invalid negotiated review failure replay identity")
	}
	if failure.MutationOutcome == ReviewMutationUnknown {
		statusRequired := !failure.RetrySafe && failure.Replayability == reviewtransaction.ReplayabilityStatusRequired && failure.NextAction == r4NextStatus
		repairReplay := repair && failure.RetrySafe && failure.Replayability == reviewtransaction.ReplayabilityExactReplaySafe &&
			failure.NextAction == r4NextRepair && request != "" && progress != ""
		if !statusRequired && !repairReplay {
			return errors.New("unknown negotiated review mutation must require status or one bound repair replay")
		}
	}
	if failure.Replayability == reviewtransaction.ReplayabilityExactReplaySafe {
		outcomeOK := failure.MutationOutcome == ReviewMutationCommitted || (failure.MutationOutcome == ReviewMutationUnknown && repair)
		if !outcomeOK || lineage == "" || request == "" || !repair || !slices.Equal(failure.RequiredInputs, []string{r4InputLineage}) ||
			failure.NextAction != r4NextRepair || progress == "" {
			return errors.New("exact negotiated review repair replay is incomplete")
		}
	}
	return nil
}

// emitReviewIntegrationFailure writes a validated failure document.
func emitReviewIntegrationFailure(stdout io.Writer, failure ReviewIntegrationFailure) error {
	if err := failure.Validate(); err != nil {
		return fmt.Errorf("validate negotiated review failure: %w", err)
	}
	return encodeReviewJSON(stdout, failure)
}

// Stop continuation command grammar.
const (
	managedAssetsBareExecutableClass = `[A-Za-z0-9/._+=@:,-]+`
	r4ExecutableAlternatives         = `(?:` + managedAssetsBareExecutableClass + `|"(?:[^"\\\r\n]|\\.)*"|'(?:[^'\r\n]|'\\'')*')`

	managedAssetsContinuationCommandPattern     = `^` + r4ExecutableAlternatives + ` sync(?: --agent \S+)?$`
	correctionReleaseContinuationCommandPattern = `^` + r4ExecutableAlternatives + ` review abandon --cwd ` + r4ExecutableAlternatives + `$`
)

var (
	managedAssetsBareExecutable       = regexp.MustCompile(`^` + managedAssetsBareExecutableClass + `$`)
	r4ManagedAssetsCommandRegexp      = regexp.MustCompile(managedAssetsContinuationCommandPattern)
	r4CorrectionReleaseCommandRegexp  = regexp.MustCompile(correctionReleaseContinuationCommandPattern)
	reviewManagedAssetsExecutablePath = os.Executable
)

// managedAssetsExecutableToken renders an executable path as one shell word.
func managedAssetsExecutableToken(path string) string {
	if managedAssetsBareExecutable.MatchString(path) {
		return path
	}
	return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
}

func managedAssetsExecutableIdentity(path string) bool {
	return path != "" && !strings.ContainsAny(path, "\r\n")
}

func managedAssetsArgvZeroIdentity(path string) bool {
	return managedAssetsExecutableIdentity(path) && filepath.IsAbs(path)
}

// managedAssetsContinuationExecutable picks the executable word a printed
// sync command starts with.
func managedAssetsContinuationExecutable() string {
	if path, err := reviewManagedAssetsExecutablePath(); err == nil && managedAssetsExecutableIdentity(path) {
		return managedAssetsExecutableToken(path)
	}
	if argv := os.Args; len(argv) > 0 && managedAssetsArgvZeroIdentity(argv[0]) {
		return managedAssetsExecutableToken(argv[0])
	}
	return "lsh"
}

// managedAssetsContinuation builds the sync continuation of a stale-asset
// stop.
func managedAssetsContinuation(agent string, staleAssets []string) *ReviewStopContinuation {
	agent = strings.TrimSpace(agent)
	command := managedAssetsContinuationExecutable() + " " + r4ContinuationSync
	if agent != "" {
		command += " --agent " + agent
	}
	continuation := &ReviewStopContinuation{Operation: r4ContinuationSync, Command: command, Agent: agent}
	if len(staleAssets) > 0 {
		continuation.StaleAssets = append([]string(nil), staleAssets...)
	}
	return continuation
}

func validManagedAssetsContinuationCommand(command string) bool {
	return !strings.ContainsAny(command, "\r\n") && r4ManagedAssetsCommandRegexp.MatchString(command)
}

func validateManagedAssetsContinuation(continuation *ReviewStopContinuation) error {
	if continuation == nil || continuation.Operation != r4ContinuationSync || !validManagedAssetsContinuationCommand(continuation.Command) {
		// refusal:by-design world-action: a malformed continuation is a producer defect; the exit is a code fix
		return errors.New("invalid managed-assets continuation command")
	}
	suffix := " " + r4ContinuationSync
	if continuation.Agent != "" {
		suffix += " --agent " + continuation.Agent
	}
	if !strings.HasSuffix(continuation.Command, suffix) {
		// refusal:by-design world-action: a command that disagrees with its agent is a producer defect; the exit is a code fix
		return errors.New("managed-assets continuation command and agent differ")
	}
	return nil
}

func validateCorrectionReleaseContinuation(continuation *ReviewStopContinuation) error {
	if continuation == nil || continuation.Operation != r4ContinuationAbandon || strings.TrimSpace(continuation.Detail) == "" {
		// refusal:by-design world-action: a malformed continuation is a producer defect; the exit is a code fix
		return errors.New("invalid correction release continuation")
	}
	if strings.ContainsAny(continuation.Command, "\r\n") {
		// refusal:by-design world-action: a multi-line command is a producer defect; the exit is a code fix
		return errors.New("correction release continuation command is not a single line")
	}
	if !r4CorrectionReleaseCommandRegexp.MatchString(continuation.Command) {
		// refusal:by-design world-action: a command outside the grammar is a producer defect; the exit is a code fix
		return errors.New("invalid correction release continuation command")
	}
	if len(continuation.StaleAssets) > 0 {
		// refusal:by-design world-action: asset evidence on a release continuation is a producer defect; the exit is a code fix
		return errors.New("correction release continuation carries managed-asset evidence")
	}
	return nil
}

// ReviewIntegrationOperationResult is the lsh.review-integration.operation/v2
// success document.
type ReviewIntegrationOperationResult struct {
	Schema    string          `json:"schema"`
	Contract  string          `json:"contract"`
	Operation string          `json:"operation"`
	Result    json.RawMessage `json:"result"`
}

// Validate checks the operation envelope and its per-operation result.
func (result ReviewIntegrationOperationResult) Validate() error {
	if result.Schema != ReviewIntegrationOperationSchemaV2 || result.Contract != ReviewIntegrationContractV2 || len(result.Result) == 0 {
		return errors.New("invalid negotiated review operation identity")
	}
	var decoded any
	if err := json.Unmarshal(result.Result, &decoded); err != nil {
		return fmt.Errorf("parse negotiated review operation result: %w", err)
	}
	if _, isObject := decoded.(map[string]any); !isObject {
		return errors.New("negotiated review operation result must be an object")
	}
	if field := forbiddenReviewIntegrationResultField(decoded); field != "" {
		return fmt.Errorf("negotiated review operation result contains private field %q", field)
	}
	if result.Operation != ReviewIntegrationOperationValidate {
		return fmt.Errorf("unsupported negotiated review operation %q", result.Operation)
	}
	var typed ReviewValidateResult
	if err := decodeStrictReviewIntegrationResult(result.Result, &typed); err != nil {
		return err
	}
	consistent := typed.Schema == ReviewValidateSchema &&
		typed.Allowed == (typed.Result == reviewtransaction.GateAllow) &&
		strings.TrimSpace(typed.Action) != "" && strings.TrimSpace(typed.Reason) != "" &&
		(typed.Context.Gate == "" || validReviewIntegrationGate(typed.Context.Gate)) &&
		(!typed.Allowed || validReviewIntegrationGate(typed.Context.Gate))
	if !consistent {
		return errors.New("negotiated validate result is inconsistent")
	}
	return nil
}

// encodeReviewIntegrationOperation writes either the legacy result or the
// validated negotiated envelope; nothing is written on failure.
func encodeReviewIntegrationOperation(stdout io.Writer, negotiated bool, operation string, legacyResult, publicResult any) error {
	if !negotiated {
		return encodeReviewJSON(stdout, legacyResult)
	}
	payload, err := json.Marshal(publicResult)
	if err != nil {
		return fmt.Errorf("encode negotiated %s result: %w", operation, err)
	}
	envelope := ReviewIntegrationOperationResult{
		Schema:    ReviewIntegrationOperationSchemaV2,
		Contract:  ReviewIntegrationContractV2,
		Operation: operation,
		Result:    payload,
	}
	if err := envelope.Validate(); err != nil {
		return fmt.Errorf("validate negotiated %s result: %w", operation, err)
	}
	return encodeReviewJSON(stdout, envelope)
}

// decodeStrictReviewIntegrationResult decodes exactly one JSON value with no
// unknown fields.
func decodeStrictReviewIntegrationResult(payload []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("decode negotiated review operation result: %w", err)
	}
	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return errors.New("negotiated review operation result contains multiple JSON values")
	}
	return nil
}

// forbiddenReviewIntegrationResultField finds a private key at any depth.
func forbiddenReviewIntegrationResultField(value any) string {
	switch typed := value.(type) {
	case map[string]any:
		for key, nested := range typed {
			lower := strings.ToLower(key)
			switch {
			case lower == "model", lower == "provider", lower == "profile", lower == "cwd", lower == "repository", lower == "path",
				strings.HasSuffix(lower, "_path"):
				return key
			}
			if found := forbiddenReviewIntegrationResultField(nested); found != "" {
				return found
			}
		}
	case []any:
		for _, nested := range typed {
			if found := forbiddenReviewIntegrationResultField(nested); found != "" {
				return found
			}
		}
	}
	return ""
}
