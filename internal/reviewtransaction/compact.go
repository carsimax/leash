package reviewtransaction

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"
)

// This file holds the in-memory compact review authority: the
// lsh.review-state/v2 document, its constructor and semantic validator, the
// lifecycle transitions, the derived review view over admitted reviewer
// values, the capture-phase binding and the immutable atomic START binding.
// Nothing here touches the file system; the store persists what these
// functions produce.

// CompactStateSchema names the persisted compact review document.
const CompactStateSchema = "lsh.review-state/v2"

// NativeLowRiskVerificationDomain is a reserved digest domain. It is kept for
// compatibility and has no reader.
const NativeLowRiskVerificationDomain = "lsh.native-low-risk-verification/v1"

// CompactRecoveredEvidenceSchema names the predecessor evidence a recovered
// successor may carry.
const CompactRecoveredEvidenceSchema = "lsh.review-recovered-evidence/v1"

const (
	StateCorrectionRequired             State = "correction_required"
	StateValidating                     State = "validating"
	MaxCompactCorrectionAttempts              = 1
	historicalCompactCorrectionAttempts       = 3
)

// CorrectionBudgetPolicyFloorTwo marks a budget derived with the two-line
// floor.
const CorrectionBudgetPolicyFloorTwo = "floor_two"

// CompactRole names the reviewer role an admitted value came from.
type CompactRole string

const (
	CompactRoleLens              CompactRole = "lens"
	CompactRoleRefuter           CompactRole = "refuter"
	CompactRoleTargetedValidator CompactRole = "targeted_validator"
)

const compactTargetedValidatorAttemptInconclusive = "inconclusive"

const maxCompactTargetedValidatorAttempts = 3

const AgentEscalationReasonMax = 500

const LensSelectionReasonMax = 500

// RecoveryDisposition says why a successor authority replaced its
// predecessor.
type RecoveryDisposition string

const (
	RecoveryScopeChanged RecoveryDisposition = "scope_changed"
	RecoveryInvalidated  RecoveryDisposition = "invalidated"
	RecoveryEscalated    RecoveryDisposition = "escalated"
)

const (
	CompactEscalationCauseBudgetExceeded             = "budget_exceeded"
	CompactEscalationCauseOriginalCriteriaFailed     = "original_criteria_failed"
	CompactEscalationCauseCorrectionRegressionFailed = "correction_regression_failed"
)

// FindingLocationErrorReason classifies why a reviewer finding location was
// refused.
type FindingLocationErrorReason string

const (
	FindingLocationExpectedPathAndLine  FindingLocationErrorReason = "expected_path_and_line"
	FindingLocationLineNotInteger       FindingLocationErrorReason = "line_suffix_not_integer"
	FindingLocationLineNotPositive      FindingLocationErrorReason = "line_must_be_positive"
	FindingLocationLineOverflowsInteger FindingLocationErrorReason = "line_overflows_integer"
	FindingLocationRangeNotAscending    FindingLocationErrorReason = "range_must_be_ascending"
	FindingLocationPathNotRelative      FindingLocationErrorReason = "path_must_be_repository_relative"
	FindingLocationPathNotCanonical     FindingLocationErrorReason = "path_must_be_canonical"
)

var (
	ErrInvalidFindingLocation                    = errors.New("invalid reviewer finding location; correct it to repository/path:<positive-line> or repository/path:<positive-start>-<positive-end> before running lsh review capture-result again")
	ErrCompactCorrectionConsumed                 = errors.New("ordinary compact correction already consumed")
	ErrCompactTargetedValidatorAttemptsExhausted = errors.New("targeted validator exhausted its three inconclusive attempts") // refusal:by-design world-action: this structural compact-authority invariant requires a provider code fix; no operator command can safely repair it

	errCompactSnapshotIdentityMismatch = errors.New("compact snapshot identity does not match its metadata")

	// The retired texts below are compared by the historical classifier of
	// the store; their wording is part of the on-disk compatibility contract.
	errCompactRetiredAdmittedLensView    = errors.New("post-review compact state requires every selected admitted lens result")
	errCompactRetiredFixFindingView      = errors.New("compact fix finding IDs must match the admitted review view")
	errCompactRetiredApprovedEvidence    = errors.New("approved clean compact state requires admitted review evidence") // refusal:by-design human-authority: only a maintainer can decide what a clean approval without matching evidence means
	errCompactRetiredReopenAudit         = errors.New("reviewer result reopen audit record is incomplete")
	errCompactRetiredRecoveryDisposition = errors.New("compact recovery disposition is invalid")
)

// CompactFrozenPolicyUnavailableError reports a historical authority that has
// a policy hash but never froze the policy text.
type CompactFrozenPolicyUnavailableError struct {
	LineageID  string
	PolicyHash string
}

func (err *CompactFrozenPolicyUnavailableError) Error() string {
	return fmt.Sprintf("compact lineage %q has policy hash %q but no frozen policy content; start a new review authority before targeted validation", err.LineageID, err.PolicyHash)
}

// CompactFrozenPolicyIntegrityError reports frozen policy text that no longer
// hashes to the recorded policy hash.
type CompactFrozenPolicyIntegrityError struct {
	LineageID  string
	PolicyHash string
}

func (err *CompactFrozenPolicyIntegrityError) Error() string {
	return fmt.Sprintf("compact lineage %q frozen policy content does not match policy hash %q", err.LineageID, err.PolicyHash)
}

// CompactSemanticStateError carries a semantic validation failure of a stored
// record, so callers can quarantine the lineage instead of failing outright.
type CompactSemanticStateError struct {
	LineageID                       string
	State                           State
	Problem                         string
	OutdatedIdentity                bool
	PriorSchemaPredecessorLineageID string
}

func (err *CompactSemanticStateError) Error() string {
	return fmt.Sprintf("compact lineage %q semantic state %q is invalid: %s", err.LineageID, err.State, err.Problem)
}

// compactLineageQuarantinable finds a semantic state error anywhere in the
// chain of err.
func compactLineageQuarantinable(err error) (*CompactSemanticStateError, bool) {
	var semantic *CompactSemanticStateError
	if errors.As(err, &semantic) {
		return semantic, true
	}
	return nil, false
}

// CorrectionBudgetExceededError reports a correction forecast larger than the
// budget left.
type CorrectionBudgetExceededError struct {
	Actual    int
	Remaining int
}

func (err *CorrectionBudgetExceededError) Error() string {
	return fmt.Sprintf("actual correction is %d changed lines, exceeding the remaining budget of %d", err.Actual, err.Remaining)
}

// IsCorrectionBudgetExceeded reports whether err carries a budget overrun.
func IsCorrectionBudgetExceeded(err error) bool {
	var exceeded *CorrectionBudgetExceededError
	return errors.As(err, &exceeded)
}

// FindingLocationError is the typed refusal of parseFindingLocation.
type FindingLocationError struct {
	Location string
	Reason   FindingLocationErrorReason
}

func (err *FindingLocationError) Error() string {
	return ErrInvalidFindingLocation.Error() + ": " + string(err.Reason)
}

func (err *FindingLocationError) Unwrap() error {
	return ErrInvalidFindingLocation
}

// CompactState is the lsh.review-state/v2 document. Its JSON layout (field
// order, tags and omitempty) is the pre-image of every stored record revision
// and must never change.
type CompactState struct {
	Schema                    string                            `json:"schema"`
	LineageID                 string                            `json:"lineage_id"`
	Generation                int                               `json:"generation"`
	State                     State                             `json:"state"`
	InitialSnapshot           Snapshot                          `json:"initial_snapshot"`
	CurrentSnapshot           Snapshot                          `json:"current_snapshot"`
	GenesisPaths              []string                          `json:"genesis_paths"`
	CorrectionAddedPaths      []string                          `json:"correction_added_paths,omitempty"`
	PolicyHash                string                            `json:"policy_hash"`
	FrozenPolicyContent       *string                           `json:"frozen_policy_content,omitempty"`
	RequestContextHash        string                            `json:"request_context_hash,omitempty"`
	FrozenRequestContext      *string                           `json:"frozen_request_context,omitempty"`
	RiskLevel                 RiskLevel                         `json:"risk_level"`
	SelectedLenses            []string                          `json:"selected_lenses"`
	OriginalChangedLines      int                               `json:"original_changed_lines"`
	CorrectionBudget          int                               `json:"correction_budget"`
	CorrectionBudgetPolicy    string                            `json:"correction_budget_policy,omitempty"`
	AgentEscalation           *CompactAgentEscalation           `json:"agent_escalation,omitempty"`
	LensSelectionReason       string                            `json:"lens_selection_reason,omitempty"`
	HistoricalLensResults     *compactHistoricalEmptyArray      `json:"lens_results,omitempty"`
	HistoricalFindings        *compactHistoricalEmptyArray      `json:"findings,omitempty"`
	HistoricalClassifications *compactHistoricalEmptyObject     `json:"classifications,omitempty"`
	HistoricalOutcomes        *compactHistoricalEmptyObject     `json:"outcomes,omitempty"`
	FixFindingIDs             []string                          `json:"fix_finding_ids"`
	HistoricalFollowUps       *compactHistoricalEmptyArray      `json:"follow_ups,omitempty"`
	ProposedCorrectionLines   *int                              `json:"proposed_correction_lines,omitempty"`
	ActualCorrectionLines     *int                              `json:"actual_correction_lines,omitempty"`
	FixDeltaHash              string                            `json:"fix_delta_hash"`
	OriginalCriteria          *ValidationCheck                  `json:"original_criteria,omitempty"`
	CorrectionRegression      *ValidationCheck                  `json:"correction_regression,omitempty"`
	EvidenceHash              string                            `json:"evidence_hash,omitempty"`
	InvalidationReason        string                            `json:"invalidation_reason,omitempty"`
	InvalidationEvidence      *CompactInvalidationEvidence      `json:"invalidation_evidence,omitempty"`
	Recovery                  *CompactRecoveryProvenance        `json:"recovery,omitempty"`
	CorrectionAttempts        []CompactCorrectionAttempt        `json:"correction_attempts,omitempty"`
	CumulativeCorrectionLines int                               `json:"cumulative_correction_lines,omitempty"`
	ResultReopens             []CompactResultReopen             `json:"result_reopens,omitempty"`
	ReviewerContextLevel      ReviewerContextLevel              `json:"reviewer_context_level,omitempty"`
	CapturePhaseRevision      string                            `json:"capture_phase_revision,omitempty"`
	CapturePhaseEpoch         int                               `json:"capture_phase_epoch,omitempty"`
	AdmittedRoleResults       []CompactAdmittedRoleResult       `json:"admitted_role_results,omitempty"`
	TargetedValidatorAttempts []CompactTargetedValidatorAttempt `json:"targeted_validator_attempts,omitempty"`
	UnachievableLensAttempts  []CompactUnachievableLensAttempt  `json:"unachievable_lens_attempts,omitempty"`
	ApprovedAckToken          string                            `json:"approved_ack_token,omitempty"`
	InitialAtomicStart        *CompactAtomicStartBinding        `json:"initial_atomic_start,omitempty"`
	RuntimeAgent              string                            `json:"runtime_agent,omitempty"`
}

// compactHistoricalEmptyArray stands in for a retired array projection. Only
// an empty array decodes; its exact bytes are kept so the record revision of
// a released record can still be proven.
type compactHistoricalEmptyArray struct {
	raw json.RawMessage
}

func (projection *compactHistoricalEmptyArray) UnmarshalJSON(data []byte) error {
	var items []json.RawMessage
	if err := json.Unmarshal(data, &items); err != nil || len(items) != 0 {
		return errors.New("json: unknown field \"lens_results\"") // refusal:by-design world-action: a retired projection with content can only be read by the historical path; the exit is that read-only path, not a command
	}
	projection.raw = append(json.RawMessage(nil), data...)
	return nil
}

func (projection compactHistoricalEmptyArray) MarshalJSON() ([]byte, error) {
	if len(projection.raw) == 0 {
		return []byte("[]"), nil
	}
	return append([]byte(nil), projection.raw...), nil
}

// compactHistoricalEmptyObject stands in for a retired object projection.
type compactHistoricalEmptyObject struct {
	raw json.RawMessage
}

func (projection *compactHistoricalEmptyObject) UnmarshalJSON(data []byte) error {
	var members map[string]json.RawMessage
	if err := json.Unmarshal(data, &members); err != nil || len(members) != 0 {
		return errors.New("json: unknown field \"classifications\"") // refusal:by-design world-action: a retired projection with content can only be read by the historical path; the exit is that read-only path, not a command
	}
	projection.raw = append(json.RawMessage(nil), data...)
	return nil
}

func (projection compactHistoricalEmptyObject) MarshalJSON() ([]byte, error) {
	if len(projection.raw) == 0 {
		return []byte("{}"), nil
	}
	return append([]byte(nil), projection.raw...), nil
}

// CompactAdmittedRoleResult is one immutable reviewer value admitted into the
// authority.
type CompactAdmittedRoleResult struct {
	Role                 CompactRole     `json:"role"`
	Lens                 string          `json:"lens,omitempty"`
	SelectedOrder        int             `json:"selected_order,omitempty"`
	TargetIdentity       string          `json:"target_identity"`
	CapturePhaseRevision string          `json:"capture_phase_revision"`
	RequestHash          string          `json:"request_hash,omitempty"`
	ArtifactDigest       string          `json:"artifact_digest"`
	ResultHash           string          `json:"result_hash,omitempty"`
	Value                json.RawMessage `json:"value"`
}

// CompactTargetedValidatorAttempt records one inconclusive targeted-validator
// answer inside the open correction phase.
type CompactTargetedValidatorAttempt struct {
	CapturePhaseRevision string `json:"capture_phase_revision"`
	TargetIdentity       string `json:"target_identity"`
	RequestHash          string `json:"request_hash"`
	AttemptDigest        string `json:"attempt_digest"`
	Outcome              string `json:"outcome"`
}

// CompactUnachievableLensAttempt records a lens that could not produce a
// result in the current reviewing phase.
type CompactUnachievableLensAttempt struct {
	CapturePhaseRevision string `json:"capture_phase_revision"`
	TargetIdentity       string `json:"target_identity"`
	Lens                 string `json:"lens"`
	SelectedOrder        int    `json:"selected_order"`
	SubjectHash          string `json:"subject_hash"`
	Reason               string `json:"reason"`
	Detail               string `json:"detail,omitempty"`
}

// CompactAtomicStartBinding freezes what an atomic START asked for, so a
// repeated START can be matched against the authority it created.
type CompactAtomicStartBinding struct {
	LineageID              string                  `json:"lineage_id"`
	WorktreeIdentity       string                  `json:"worktree_identity"`
	TargetIdentity         string                  `json:"target_identity"`
	Selector               Target                  `json:"selector"`
	PolicyHash             string                  `json:"policy_hash"`
	RequestContextHash     string                  `json:"request_context_hash,omitempty"`
	Tier                   RiskLevel               `json:"tier"`
	SelectedLenses         []string                `json:"selected_lenses"`
	OriginalChangedLines   int                     `json:"original_changed_lines"`
	CorrectionBudget       int                     `json:"correction_budget"`
	CorrectionBudgetPolicy string                  `json:"correction_budget_policy"`
	AgentEscalation        *CompactAgentEscalation `json:"agent_escalation,omitempty"`
	LensSelectionReason    string                  `json:"lens_selection_reason,omitempty"`
}

// CompactAgentEscalation is the agent's frozen request to treat the change as
// high risk.
type CompactAgentEscalation struct {
	Item   int    `json:"item"`
	Reason string `json:"reason"`
}

// CompactResultReopen is the audit entry of one reviewer-result reopen.
type CompactResultReopen struct {
	PreviousRevision        string                         `json:"previous_revision"`
	TargetIdentity          string                         `json:"target_identity"`
	SelectedLens            string                         `json:"selected_lens,omitempty"`
	QuarantineLenses        []string                       `json:"quarantine_lenses,omitempty"`
	Removed                 []CompactResultReopenReference `json:"removed"`
	Reason                  string                         `json:"reason"`
	Actor                   string                         `json:"actor"`
	ReopenedAt              time.Time                      `json:"reopened_at"`
	MaintainerAuthorization string                         `json:"maintainer_authorization"`
}

// CompactCorrectionAttempt is one completed correction with its checks.
type CompactCorrectionAttempt struct {
	Snapshot                      Snapshot        `json:"snapshot"`
	ProposedLines                 int             `json:"proposed_lines"`
	ActualLines                   int             `json:"actual_lines"`
	FixDeltaHash                  string          `json:"fix_delta_hash"`
	OriginalCriteria              ValidationCheck `json:"original_criteria"`
	CorrectionRegression          ValidationCheck `json:"correction_regression"`
	TargetedValidationRequestHash string          `json:"targeted_validation_request_hash,omitempty"`
	CorrectionTargetIdentity      string          `json:"correction_target_identity,omitempty"`
}

// CompactInvalidationEvidence binds an invalidated state to the gate context
// of the approved state it replaced.
type CompactInvalidationEvidence struct {
	Gate    GateKind    `json:"gate"`
	Reason  string      `json:"reason"`
	Context GateContext `json:"context"`
}

// CompactRecoveryProvenance names the predecessor a recovered successor
// replaced and why.
type CompactRecoveryProvenance struct {
	PredecessorLineageID       string                    `json:"predecessor_lineage_id"`
	PredecessorRevision        string                    `json:"predecessor_revision"`
	Disposition                RecoveryDisposition       `json:"disposition"`
	Reason                     string                    `json:"reason"`
	Actor                      string                    `json:"actor"`
	RecoveredAt                time.Time                 `json:"recovered_at"`
	MaintainerAuthorization    string                    `json:"maintainer_authorization,omitempty"`
	ConsumedCorrectionAttempts int                       `json:"consumed_correction_attempts,omitempty"`
	ConsumedCorrectionLines    int                       `json:"consumed_correction_lines,omitempty"`
	Evidence                   *CompactRecoveredEvidence `json:"evidence,omitempty"`
}

// CompactRecoveredEvidence carries predecessor review values into an
// escalated successor as accounting-only evidence.
type CompactRecoveredEvidence struct {
	Schema                    string                              `json:"schema"`
	Relation                  string                              `json:"relation"`
	PathRelation              string                              `json:"path_relation"`
	PredecessorTargetIdentity string                              `json:"predecessor_target_identity"`
	NativeCorrectionLines     int                                 `json:"native_correction_lines"`
	AdmittedRoleReferences    []CompactRecoveredEvidenceReference `json:"admitted_role_references"`
}

// CompactRecoveredEvidenceReference names one admitted predecessor value.
type CompactRecoveredEvidenceReference struct {
	Role                 CompactRole `json:"role"`
	Lens                 string      `json:"lens,omitempty"`
	SelectedOrder        int         `json:"selected_order,omitempty"`
	TargetIdentity       string      `json:"target_identity"`
	CapturePhaseRevision string      `json:"capture_phase_revision"`
	RequestHash          string      `json:"request_hash,omitempty"`
	ArtifactDigest       string      `json:"artifact_digest"`
}

// CompactReviewInput is what a caller asserts when completing a review. It can
// only repeat what the admitted values already say.
type CompactReviewInput struct {
	LensResults     []LensResult
	Classifications []FindingEvidence
	RefuterOutcomes []EvidenceResult
}

// CompactReviewView is the review semantics derived from admitted values.
type CompactReviewView struct {
	LensResults              []LensResult
	Findings                 []Finding
	Classifications          map[string]FindingEvidence
	Outcomes                 map[string]EvidenceOutcome
	FixFindingIDs            []string
	FollowUps                []FollowUp
	RefuterOutcomes          []EvidenceResult
	TargetedValidatorOutcome string
}

// CompactEscalationAccounting summarizes the correction budget of a state.
type CompactEscalationAccounting struct {
	Cause     string
	Spent     int
	Remaining int
	Total     int
}

type findingLocation struct {
	Path      string
	StartLine int
	EndLine   int
}

// ---------------------------------------------------------------------------
// Digests

func csPlainDigest(payload []byte) string {
	sum := sha256.Sum256(payload)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func csDomainDigest(domain string, payload []byte) string {
	hasher := sha256.New()
	hasher.Write([]byte(domain))
	hasher.Write([]byte{0})
	hasher.Write(payload)
	return "sha256:" + hex.EncodeToString(hasher.Sum(nil))
}

func compactPreservedPayloadDigest(payload []byte) string {
	return csPlainDigest(payload)
}

func compactPolicyContentHash(content string) string {
	return csPlainDigest([]byte(content))
}

// compactCapturePhaseWorktreeIdentity returns the worktree identity frozen by
// the atomic START binding, or empty without one.
func compactCapturePhaseWorktreeIdentity(state CompactState) string {
	if state.InitialAtomicStart == nil {
		return ""
	}
	return state.InitialAtomicStart.WorktreeIdentity
}

// compactCapturePhaseAdmittedDigests lists the admitted values a capture phase
// commits to. A reviewing phase commits to none, so sibling lens captures do
// not move it.
func compactCapturePhaseAdmittedDigests(state CompactState) []string {
	digests := []string{}
	if state.State == StateReviewing {
		return digests
	}
	for _, admitted := range state.AdmittedRoleResults {
		if compactAdmittedRoleResultCanSatisfyActiveCapture(state, admitted) {
			digests = append(digests, string(admitted.Role)+":"+admitted.ArtifactDigest)
		}
	}
	return digests
}

// deriveCompactCapturePhaseRevision computes the capture phase (Pn) from a
// record-free pre-image. The member order and the nil copies of empty lists
// are part of every phase ever issued.
func deriveCompactCapturePhaseRevision(state CompactState) (string, error) {
	preimage := struct {
		Schema                  string                  `json:"schema"`
		LineageID               string                  `json:"lineage_id"`
		Generation              int                     `json:"generation"`
		TargetIdentity          string                  `json:"target_identity"`
		BaseTree                string                  `json:"base_tree"`
		CandidateTree           string                  `json:"candidate_tree"`
		PathsDigest             string                  `json:"paths_digest"`
		PolicyHash              string                  `json:"policy_hash"`
		RequestContextHash      string                  `json:"request_context_hash,omitempty"`
		RiskLevel               RiskLevel               `json:"risk_level"`
		SelectedLenses          []string                `json:"selected_lenses"`
		GenesisPaths            []string                `json:"genesis_paths"`
		CorrectionBudget        int                     `json:"correction_budget"`
		CorrectionBudgetPolicy  string                  `json:"correction_budget_policy"`
		WorktreeIdentity        string                  `json:"worktree_identity,omitempty"`
		PhaseState              State                   `json:"phase_state"`
		PhaseEpoch              int                     `json:"phase_epoch"`
		CurrentTarget           string                  `json:"current_target"`
		FixFindingIDs           []string                `json:"fix_finding_ids"`
		ProposedCorrectionLines *int                    `json:"proposed_correction_lines,omitempty"`
		AdmittedDigests         []string                `json:"admitted_digests"`
		AgentEscalation         *CompactAgentEscalation `json:"agent_escalation,omitempty"`
		LensSelectionReason     string                  `json:"lens_selection_reason,omitempty"`
	}{
		Schema:                  state.Schema,
		LineageID:               state.LineageID,
		Generation:              state.Generation,
		TargetIdentity:          state.InitialSnapshot.Identity,
		BaseTree:                state.InitialSnapshot.BaseTree,
		CandidateTree:           state.InitialSnapshot.CandidateTree,
		PathsDigest:             state.InitialSnapshot.PathsDigest,
		PolicyHash:              state.PolicyHash,
		RequestContextHash:      state.RequestContextHash,
		RiskLevel:               state.RiskLevel,
		SelectedLenses:          append([]string(nil), state.SelectedLenses...),
		GenesisPaths:            append([]string(nil), state.GenesisPaths...),
		CorrectionBudget:        state.CorrectionBudget,
		CorrectionBudgetPolicy:  state.CorrectionBudgetPolicy,
		WorktreeIdentity:        compactCapturePhaseWorktreeIdentity(state),
		PhaseState:              state.State,
		PhaseEpoch:              state.CapturePhaseEpoch,
		CurrentTarget:           state.CurrentSnapshot.Identity,
		FixFindingIDs:           append([]string(nil), state.FixFindingIDs...),
		ProposedCorrectionLines: state.ProposedCorrectionLines,
		AdmittedDigests:         compactCapturePhaseAdmittedDigests(state),
		AgentEscalation:         state.AgentEscalation,
		LensSelectionReason:     state.LensSelectionReason,
	}
	payload, err := json.Marshal(preimage)
	if err != nil {
		return "", err
	}
	return csDomainDigest("lsh.review-capture-phase/v1", payload), nil
}

// advanceCapturePhase opens the next capture phase from the whole current
// state.
func (state *CompactState) advanceCapturePhase() error {
	state.CapturePhaseEpoch++
	phase, err := deriveCompactCapturePhaseRevision(*state)
	if err != nil {
		return err
	}
	state.CapturePhaseRevision = phase
	return nil
}

// compactReviewEvidenceHash binds a clean approval to the review view it
// closed.
func compactReviewEvidenceHash(view CompactReviewView) string {
	payload, _ := json.Marshal(struct {
		LensResults     []LensResult               `json:"lens_results"`
		Findings        []Finding                  `json:"findings"`
		Classifications map[string]FindingEvidence `json:"classifications"`
		Outcomes        map[string]EvidenceOutcome `json:"outcomes"`
		FixFindingIDs   []string                   `json:"fix_finding_ids"`
		FollowUps       []FollowUp                 `json:"follow_ups"`
	}{view.LensResults, view.Findings, view.Classifications, view.Outcomes, view.FixFindingIDs, view.FollowUps})
	return csDomainDigest("lsh.review-recovered-evidence/v1/review", payload)
}

// LedgerHash digests the canonical finding ledger of the review view, or
// returns the empty fix-delta hash when there is nothing to digest.
func (state CompactState) LedgerHash() string {
	view, err := state.CompactReviewView()
	if err != nil || len(view.Findings) == 0 {
		return EmptyFixDeltaHash
	}
	ledger, err := CanonicalLedger(view.Findings)
	if err != nil {
		return EmptyFixDeltaHash
	}
	return csPlainDigest(ledger)
}

// ---------------------------------------------------------------------------
// Constructor and freezes

// NewCompactState builds a reviewing authority from a START request. A state
// that fails validation is returned together with the error.
func NewCompactState(start Start) (CompactState, error) {
	if start.Mode != ModeOrdinaryBounded {
		return CompactState{}, errors.New("compact reviews require ordinary_bounded mode")
	}
	if start.OriginalChangedLines == nil {
		return CompactState{}, errors.New("compact reviews require repository-derived original changed lines")
	}
	if err := validateLineageID(start.LineageID); err != nil {
		return CompactState{}, err
	}
	if start.Generation < 1 {
		return CompactState{}, errors.New("generation must be positive")
	}
	if err := validateCompactSnapshot(start.Snapshot); err != nil {
		return CompactState{}, err
	}
	if !validSHA256(start.PolicyHash) {
		return CompactState{}, errors.New("policy_hash must be a lowercase SHA-256 identity")
	}
	var frozenPolicy *string
	if start.PolicyContent != nil {
		if compactPolicyContentHash(*start.PolicyContent) != start.PolicyHash {
			return CompactState{}, errors.New("frozen policy content does not match policy_hash") // refusal:by-design world-action: the policy text is produced by the caller; the exit is passing the text that was hashed, not a command
		}
		content := *start.PolicyContent
		frozenPolicy = &content
	}
	lenses, lensErr := validateSelectedLenses(start.Mode, start.RiskLevel, start.SelectedLenses)
	if start.LensSelectionReason != "" {
		if err := ValidateLensSelectionReason(start.LensSelectionReason); err != nil {
			return CompactState{}, err
		}
		lenses, lensErr = validateAgentSelectedLenses(start.RiskLevel, start.SelectedLenses)
	}
	if lensErr != nil {
		return CompactState{}, lensErr
	}
	budget, err := CompactCorrectionBudget(*start.OriginalChangedLines)
	if err != nil {
		return CompactState{}, err
	}
	state := CompactState{
		Schema:                 CompactStateSchema,
		LineageID:              start.LineageID,
		Generation:             start.Generation,
		State:                  StateReviewing,
		InitialSnapshot:        start.Snapshot,
		CurrentSnapshot:        start.Snapshot,
		GenesisPaths:           append([]string{}, start.Snapshot.Paths...),
		PolicyHash:             start.PolicyHash,
		FrozenPolicyContent:    frozenPolicy,
		RiskLevel:              start.RiskLevel,
		SelectedLenses:         append([]string{}, lenses...),
		OriginalChangedLines:   *start.OriginalChangedLines,
		CorrectionBudget:       budget,
		CorrectionBudgetPolicy: CorrectionBudgetPolicyFloorTwo,
		LensSelectionReason:    start.LensSelectionReason,
		FixFindingIDs:          []string{},
		FixDeltaHash:           EmptyFixDeltaHash,
		AdmittedRoleResults:    []CompactAdmittedRoleResult{},
		RuntimeAgent:           start.RuntimeAgent,
	}
	phase, err := deriveCompactCapturePhaseRevision(state)
	if err != nil {
		return CompactState{}, err
	}
	state.CapturePhaseRevision = phase
	return state, state.Validate()
}

// CompactExpectedBudget recomputes the correction budget a policy implies.
func CompactExpectedBudget(originalChangedLines int, policy string) (int, error) {
	switch policy {
	case CorrectionBudgetPolicyFloorTwo:
		return CompactCorrectionBudget(originalChangedLines)
	case "":
		return CorrectionBudget(originalChangedLines)
	default:
		// refusal:by-design world-action: the budget policy is written by the product itself; an unknown policy needs a code fix, not a command
		return 0, errors.New("compact correction budget policy is unrecognized")
	}
}

// Validate checks the bounds of an agent escalation.
func (escalation CompactAgentEscalation) Validate() error {
	if escalation.Item < 1 || escalation.Item > 6 || strings.TrimSpace(escalation.Reason) == "" || len(escalation.Reason) > AgentEscalationReasonMax {
		return errors.New("compact agent escalation requires an item from 1 to 6 and a non-empty bounded reason") // refusal:by-design world-action: the exit is supplying a valid item and reason in the request, not running a command
	}
	return nil
}

// ValidateLensSelectionReason checks the bounds of an agent's lens selection
// reason.
func ValidateLensSelectionReason(reason string) error {
	if strings.TrimSpace(reason) == "" || len(reason) > LensSelectionReasonMax {
		return errors.New("compact lens selection requires a non-empty bounded reason") // refusal:by-design world-action: the exit is supplying a bounded reason in the request, not running a command
	}
	return nil
}

func equalCompactAgentEscalation(left, right *CompactAgentEscalation) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}

// FreezeRequestContext stores the verbatim request context once and re-derives
// the capture phase without opening a new epoch.
func (state *CompactState) FreezeRequestContext(content string) error {
	if state.RequestContextHash != "" || state.FrozenRequestContext != nil {
		return errors.New("compact request context is already frozen") // refusal:by-design world-action: a frozen request context is immutable; the exit is starting a new authority, which is a deliberate act outside this call
	}
	if content == "" {
		return errors.New("compact request context must not be empty") // refusal:by-design world-action: the exit is providing the request text, not running a command
	}
	next := *state
	frozen := content
	next.RequestContextHash = compactPolicyContentHash(content)
	next.FrozenRequestContext = &frozen
	phase, err := deriveCompactCapturePhaseRevision(next)
	if err != nil {
		return err
	}
	next.CapturePhaseRevision = phase
	*state = next
	return nil
}

// FreezeAgentEscalation stores the agent escalation once on a high-risk
// authority and re-derives the capture phase without opening a new epoch.
func (state *CompactState) FreezeAgentEscalation(escalation CompactAgentEscalation) error {
	if state.AgentEscalation != nil {
		return errors.New("compact agent escalation is already frozen") // refusal:by-design world-action: a frozen escalation is immutable; the exit is starting a new authority, which is a deliberate act outside this call
	}
	if err := escalation.Validate(); err != nil {
		return err
	}
	if state.RiskLevel != RiskHigh {
		return errors.New("compact agent escalation requires a high-risk authority") // refusal:by-design world-action: the risk tier is derived from the change itself; the exit is a different change, not a command
	}
	next := *state
	frozen := escalation
	next.AgentEscalation = &frozen
	phase, err := deriveCompactCapturePhaseRevision(next)
	if err != nil {
		return err
	}
	next.CapturePhaseRevision = phase
	*state = next
	return nil
}

// FrozenPolicyForTargetedValidation returns the policy text frozen at START.
func (state CompactState) FrozenPolicyForTargetedValidation() (string, error) {
	if state.FrozenPolicyContent == nil {
		return "", &CompactFrozenPolicyUnavailableError{LineageID: state.LineageID, PolicyHash: state.PolicyHash}
	}
	if compactPolicyContentHash(*state.FrozenPolicyContent) != state.PolicyHash {
		return "", &CompactFrozenPolicyIntegrityError{LineageID: state.LineageID, PolicyHash: state.PolicyHash}
	}
	return *state.FrozenPolicyContent, nil
}

// CorrectionAttemptConsumed reports whether the ordinary correction was
// already used, here or by a recovered predecessor.
func (state CompactState) CorrectionAttemptConsumed() bool {
	consumed := len(state.CorrectionAttempts)
	if state.Recovery != nil {
		consumed += state.Recovery.ConsumedCorrectionAttempts
	}
	return consumed >= MaxCompactCorrectionAttempts
}

// ---------------------------------------------------------------------------
// Validation

// Validate checks every semantic rule of the compact document. The first
// failure is returned.
func (state CompactState) Validate() error {
	if state.Schema != CompactStateSchema {
		return errors.New("unsupported compact review state schema")
	}
	if err := validateLineageID(state.LineageID); err != nil {
		return err
	}
	if state.Generation < 1 {
		return errors.New("compact review state requires a positive generation")
	}
	if state.Recovery != nil {
		if err := csValidateRecoveryProvenance(state); err != nil {
			return err
		}
	}
	if err := validateCompactResultReopens(state); err != nil {
		return err
	}
	if state.State != StateInvalidated && state.InvalidationEvidence != nil {
		return errors.New("only an invalidated compact state may contain invalidation evidence")
	}
	if state.State == StateInvalidated && strings.TrimSpace(state.InvalidationReason) != "" && state.InvalidationEvidence != nil {
		return csValidateInvalidationEvidence(state)
	}
	if err := validateCompactSnapshot(state.InitialSnapshot); err != nil {
		return fmt.Errorf("initial snapshot: %w", err)
	}
	if err := validateCompactSnapshot(state.CurrentSnapshot); err != nil {
		return fmt.Errorf("current snapshot: %w", err)
	}
	if err := validateCompactSnapshotMetadata(state.InitialSnapshot); err != nil {
		return fmt.Errorf("initial snapshot: %w", err)
	}
	if err := validateCompactSnapshotMetadata(state.CurrentSnapshot); err != nil {
		return fmt.Errorf("current snapshot: %w", err)
	}
	if state.CurrentSnapshot.Projection != state.InitialSnapshot.Projection {
		return errors.New("compact current snapshot must retain the initial projection")
	}
	if state.CurrentSnapshot.BaseTree != state.InitialSnapshot.BaseTree && state.CurrentSnapshot.Kind != TargetFixDiff {
		return errors.New("compact current snapshot must retain the original base or be a fix diff")
	}
	genesis, err := canonicalPaths(state.GenesisPaths)
	if err != nil || !equalStrings(genesis, state.GenesisPaths) || !equalStrings(state.GenesisPaths, state.InitialSnapshot.Paths) {
		return errors.New("compact genesis paths must exactly match the canonical initial scope")
	}
	if err := validateCompactCorrectionAddedPaths(state); err != nil {
		return err
	}
	scope, err := compactCorrectionCandidateScope(state)
	if err != nil {
		return err
	}
	if err := pathsAreSubset(state.CurrentSnapshot.Paths, scope); err != nil {
		return err
	}
	if !validSHA256(state.PolicyHash) || !validSHA256(state.FixDeltaHash) {
		return errors.New("compact policy and fix delta hashes must be lowercase SHA-256 identities")
	}
	if state.FrozenPolicyContent != nil && compactPolicyContentHash(*state.FrozenPolicyContent) != state.PolicyHash {
		return errors.New("compact frozen policy content does not match policy_hash") // refusal:by-design world-action: tampered frozen policy text cannot be repaired by a command; the exit is a new authority over the intended policy
	}
	if (state.RequestContextHash == "") != (state.FrozenRequestContext == nil) ||
		(state.FrozenRequestContext != nil && compactPolicyContentHash(*state.FrozenRequestContext) != state.RequestContextHash) {
		return errors.New("compact frozen request context does not match request_context_hash") // refusal:by-design world-action: tampered frozen request text cannot be repaired by a command; the exit is a new authority over the intended request
	}
	if state.LensSelectionReason != "" {
		if err := ValidateLensSelectionReason(state.LensSelectionReason); err != nil {
			return err
		}
	}
	if state.AgentEscalation != nil {
		if err := state.AgentEscalation.Validate(); err != nil {
			return err
		}
		if state.RiskLevel != RiskHigh {
			return errors.New("compact agent escalation requires a high-risk authority") // refusal:by-design world-action: a stored escalation below the high tier is a structural defect; the exit is a code fix, not a command
		}
	}
	var lenses []string
	var lensErr error
	if state.LensSelectionReason != "" {
		lenses, lensErr = validateAgentSelectedLenses(state.RiskLevel, state.SelectedLenses)
	} else {
		lenses, lensErr = validateSelectedLenses(ModeOrdinaryBounded, state.RiskLevel, state.SelectedLenses)
	}
	if lensErr != nil || !equalStrings(lenses, state.SelectedLenses) {
		return errors.New("compact selected lenses are invalid")
	}
	expectedBudget, err := CompactExpectedBudget(state.OriginalChangedLines, state.CorrectionBudgetPolicy)
	if err != nil {
		return err
	}
	preservedAccounting := state.Recovery != nil && state.Recovery.ConsumedCorrectionAttempts > 0
	if state.CorrectionBudget != expectedBudget && !preservedAccounting {
		return errors.New("compact correction budget does not match original changed lines")
	}
	if state.CapturePhaseRevision != "" && !validSHA256(state.CapturePhaseRevision) {
		return errors.New("compact capture phase revision is invalid") // refusal:by-design world-action: this structural compact-authority invariant requires a provider code fix; no operator command can safely repair it
	}
	if state.CapturePhaseEpoch < 0 {
		return errors.New("compact capture phase epoch is invalid") // refusal:by-design world-action: this structural compact-authority invariant requires a provider code fix; no operator command can safely repair it
	}
	if err := validateCompactAdmittedRoleResults(state); err != nil {
		return err
	}
	if err := validateCompactTargetedValidatorAttempts(state); err != nil {
		return err
	}
	if err := validateCompactUnachievableLensAttempts(state); err != nil {
		return err
	}
	if state.InitialAtomicStart != nil {
		if err := state.InitialAtomicStart.Validate(); err != nil {
			return fmt.Errorf("compact initial atomic START binding: %w", err)
		}
		if field := state.InitialAtomicStart.mismatchState(state); field != "" {
			return fmt.Errorf("compact initial atomic START binding does not match state at %s", field) // refusal:by-design world-action: a stored binding that disagrees with its own authority is a structural defect; the exit is a code fix, not a command
		}
	}
	if state.FixFindingIDs == nil {
		return errors.New("compact fix finding IDs must be explicit")
	}
	view, err := state.CompactReviewView()
	if err != nil {
		return err
	}
	if err := validateCompactReviewLifecycle(state, view); err != nil {
		return err
	}
	return validateCompactPostLifecycleState(state)
}

func csValidateRecoveryProvenance(state CompactState) error {
	recovery := state.Recovery
	if validateLineageID(recovery.PredecessorLineageID) != nil || recovery.PredecessorLineageID == state.LineageID ||
		!validSHA256(recovery.PredecessorRevision) || strings.TrimSpace(recovery.Reason) == "" ||
		strings.TrimSpace(recovery.Actor) == "" || recovery.RecoveredAt.IsZero() {
		return errors.New("compact recovery provenance is incomplete or invalid")
	}
	switch recovery.Disposition {
	case RecoveryScopeChanged, RecoveryInvalidated:
	case RecoveryEscalated:
		if strings.TrimSpace(recovery.MaintainerAuthorization) == "" {
			return errors.New("escalated recovery requires maintainer authorization")
		}
	default:
		return errCompactRetiredRecoveryDisposition
	}
	if recovery.Evidence != nil && recovery.Disposition != RecoveryEscalated {
		return errors.New("only escalated recovery may carry predecessor evidence")
	}
	if recovery.ConsumedCorrectionAttempts < 0 || recovery.ConsumedCorrectionAttempts > 1 ||
		recovery.ConsumedCorrectionLines < 0 || recovery.ConsumedCorrectionLines > state.CorrectionBudget ||
		(recovery.ConsumedCorrectionAttempts == 0 && recovery.ConsumedCorrectionLines != 0) {
		return errors.New("compact recovery correction accounting is invalid") // refusal:by-design world-action: recovery accounting is written by the product; an inconsistent ledger needs a code fix, not a command
	}
	if recovery.ConsumedCorrectionAttempts > 0 && recovery.Disposition != RecoveryScopeChanged {
		return errors.New("only scope-changed recovery may preserve consumed correction accounting") // refusal:by-design world-action: recovery accounting is written by the product; an inconsistent ledger needs a code fix, not a command
	}
	return nil
}

// csValidateInvalidationEvidence checks that the stored gate context names
// the record revision of the exact approved state this state invalidated.
func csValidateInvalidationEvidence(state CompactState) error {
	evidence := state.InvalidationEvidence
	consistent := false
	if payload, err := json.Marshal(evidence.Context); err == nil {
		if parsed, err := ParseGateContext(payload); err == nil {
			consistent = reflect.DeepEqual(parsed, evidence.Context) &&
				evidence.Gate == evidence.Context.Gate &&
				evidence.Reason == state.InvalidationReason &&
				evidence.Context.LineageID == state.LineageID &&
				evidence.Context.Generation == state.Generation
		}
	}
	if !consistent {
		return errors.New("approved compact invalidation evidence is incomplete or invalid")
	}
	twin := state
	setCompactStateExit(&twin, StateApproved)
	twin.InvalidationReason = ""
	twin.InvalidationEvidence = nil
	if twin.Validate() == nil {
		if record, _, err := makeCompactRecord(twin); err == nil && record.Revision == evidence.Context.StoreRevision {
			return nil
		}
	}
	return errors.New("approved compact invalidation evidence does not bind its predecessor revision")
}

// validateCompactSnapshotMetadata checks that a snapshot's lists are canonical
// and that its identity follows from them.
func validateCompactSnapshotMetadata(snapshot Snapshot) error {
	paths, err := canonicalPaths(snapshot.Paths)
	if err != nil || !equalStrings(paths, snapshot.Paths) || snapshot.PathsDigest != digestPaths(snapshot.Paths) {
		return errors.New("compact snapshot paths and digest are inconsistent")
	}
	intended, err := canonicalPaths(snapshot.IntendedUntracked)
	if err != nil || !equalStrings(intended, snapshot.IntendedUntracked) {
		return errors.New("compact snapshot intended-untracked paths are not canonical")
	}
	ledger, err := canonicalStrings(snapshot.LedgerIDs, "ledger id")
	if err != nil || !equalStrings(ledger, snapshot.LedgerIDs) {
		return errors.New("compact snapshot ledger IDs are not canonical")
	}
	identity := snapshotIdentityForProjection(snapshot.Kind, snapshot.Projection, snapshot.BaseTree, snapshot.CandidateTree,
		snapshot.PathsDigest, snapshot.IntendedUntrackedProof, snapshot.IntendedUntracked, snapshot.LedgerIDs)
	if snapshot.Identity != identity {
		return errCompactSnapshotIdentityMismatch
	}
	return nil
}

// validateCompactPostLifecycleState checks forecast, actual lines, correction
// accounting and the acknowledgement token. The store's historical classifier
// calls it directly, so Validate must use exactly this function.
func validateCompactPostLifecycleState(state CompactState) error {
	if state.ProposedCorrectionLines != nil && *state.ProposedCorrectionLines <= 0 {
		return errors.New("compact correction forecast must be positive")
	}
	if state.ProposedCorrectionLines != nil && *state.ProposedCorrectionLines > state.CorrectionBudget &&
		!(state.State == StateEscalated && state.ActualCorrectionLines == nil) {
		return errors.New("only a terminally escalated compact state may retain an over-budget forecast")
	}
	if state.ActualCorrectionLines != nil && (*state.ActualCorrectionLines < 0 ||
		(*state.ActualCorrectionLines > state.CorrectionBudget && state.State != StateEscalated)) {
		return errors.New("compact actual correction lines must be within the frozen budget")
	}
	if err := validateCompactCorrection(state); err != nil {
		return err
	}
	if state.ApprovedAckToken != "" && state.State != StateApproved {
		return errors.New("compact acknowledgement token requires approved authority state") // refusal:by-design world-action: the token is written only by the product on approval; a stray token needs a code fix, not a command
	}
	if state.State == StateApproved && state.ApprovedAckToken != "" && !validCompactAcknowledgementToken(state.ApprovedAckToken) {
		return errors.New("approved compact acknowledgement token is malformed") // refusal:by-design world-action: the token is written only by the product on approval; a malformed token needs a code fix, not a command
	}
	return nil
}

// csReviewIncomplete reports why a post-review state does not carry a
// complete admitted review, or nil when it does.
func csReviewIncomplete(state CompactState, view CompactReviewView) error {
	if len(view.LensResults) != len(state.SelectedLenses) {
		return errCompactRetiredAdmittedLensView
	}
	for index, result := range view.LensResults {
		if result.Lens != state.SelectedLenses[index] {
			return errCompactRetiredAdmittedLensView
		}
	}
	if !equalStrings(view.FixFindingIDs, state.FixFindingIDs) {
		return errCompactRetiredFixFindingView
	}
	return nil
}

func csHasRecoveredEvidence(state CompactState) bool {
	return state.Recovery != nil && state.Recovery.Evidence != nil
}

// validateCompactReviewLifecycle checks what each lifecycle state may carry.
func validateCompactReviewLifecycle(state CompactState, view CompactReviewView) error {
	fixIDs, err := canonicalStrings(state.FixFindingIDs, "fix finding id")
	if err != nil || !equalStrings(fixIDs, state.FixFindingIDs) {
		return errors.New("compact fix finding IDs must be canonical")
	}
	switch state.State {
	case StateReviewing:
		if len(state.FixFindingIDs) != 0 || state.ProposedCorrectionLines != nil || state.ActualCorrectionLines != nil || state.EvidenceHash != "" {
			return errors.New("reviewing compact state contains post-review data")
		}
		if state.InvalidationReason != "" {
			return errors.New("reviewing compact state cannot contain an invalidation reason")
		}
	case StateInvalidated:
		pristine := state
		pristine.State = StateReviewing
		pristine.InvalidationReason = ""
		if strings.TrimSpace(state.InvalidationReason) == "" || !compactPristineReviewing(pristine) {
			return errors.New("invalidated compact state must retain only a pristine reviewing authority and reason")
		}
	case StateCorrectionRequired:
		if csReviewIncomplete(state, view) != nil || len(state.FixFindingIDs) == 0 || state.EvidenceHash != "" {
			return errors.New("correction-required compact state is incomplete")
		}
	case StateValidating:
		if !csHasRecoveredEvidence(state) && (csReviewIncomplete(state, view) != nil || state.EvidenceHash != "") {
			return errors.New("validating compact state is incomplete")
		}
	case StateApproved:
		if err := csReviewIncomplete(state, view); err != nil {
			return err
		}
		if len(state.CorrectionAttempts) == 0 {
			if state.EvidenceHash != compactReviewEvidenceHash(view) {
				return errCompactRetiredApprovedEvidence
			}
		} else if state.EvidenceHash != "" && !validSHA256(state.EvidenceHash) {
			return errors.New("approved corrected compact state has invalid historical verification evidence") // refusal:by-design human-authority: only a maintainer can judge historical verification evidence a released record carries
		}
	case StateEscalated:
		if err := csReviewIncomplete(state, view); err != nil {
			return err
		}
	default:
		return fmt.Errorf("invalid compact review state %q", state.State)
	}
	return nil
}

// compactPristineReviewing reports whether a reviewing authority has not
// gathered anything since START.
func compactPristineReviewing(state CompactState) bool {
	return state.State == StateReviewing &&
		snapshotsEqual(state.CurrentSnapshot, state.InitialSnapshot) &&
		len(state.AdmittedRoleResults) == 0 &&
		len(state.FixFindingIDs) == 0 &&
		state.ProposedCorrectionLines == nil &&
		state.ActualCorrectionLines == nil &&
		state.FixDeltaHash == EmptyFixDeltaHash &&
		state.OriginalCriteria == nil &&
		state.CorrectionRegression == nil &&
		state.EvidenceHash == "" &&
		state.InvalidationReason == "" &&
		len(state.TargetedValidatorAttempts) == 0 &&
		len(state.UnachievableLensAttempts) == 0 &&
		len(state.CorrectionAttempts) == 0 &&
		state.CumulativeCorrectionLines == 0
}

// ---------------------------------------------------------------------------
// Admitted values and ledgers

func csCompactRoleRank(role CompactRole) int {
	switch role {
	case CompactRoleLens:
		return 0
	case CompactRoleRefuter:
		return 1
	case CompactRoleTargetedValidator:
		return 2
	default:
		return -1
	}
}

func csAdmittedDigestMatches(admitted CompactAdmittedRoleResult) bool {
	canonical, err := canonicalCompactRoleValue(admitted.Value)
	if err != nil {
		return false
	}
	return admitted.ArtifactDigest == compactPreservedPayloadDigest(append(append([]byte(nil), canonical...), '\n'))
}

// validateCompactAdmittedRoleResults checks the bounds, order and role tuples
// of the admitted reviewer values.
func validateCompactAdmittedRoleResults(state CompactState) error {
	if err := validateCompactRoleResultBounds(state.AdmittedRoleResults); err != nil {
		return err
	}
	lastRank := -1
	seenLens := false
	lastLensOrder := 0
	lensOrders := map[int]bool{}
	tuples := map[string]bool{}
	for _, admitted := range state.AdmittedRoleResults {
		rank := csCompactRoleRank(admitted.Role)
		if rank < 0 {
			return errors.New("compact admitted role result has an unsupported role") // refusal:by-design world-action: this structural compact-authority invariant requires a provider code fix; no operator command can safely repair it
		}
		if rank < lastRank || (admitted.Role == CompactRoleLens && seenLens && admitted.SelectedOrder <= lastLensOrder) {
			return errors.New("compact admitted role results are not canonically ordered") // refusal:by-design world-action: this structural compact-authority invariant requires a provider code fix; no operator command can safely repair it
		}
		lastRank = rank
		if admitted.Role == CompactRoleLens {
			seenLens = true
			lastLensOrder = admitted.SelectedOrder
		}
		if !validSHA256(admitted.TargetIdentity) || !validSHA256(admitted.CapturePhaseRevision) || !validSHA256(admitted.ArtifactDigest) {
			return errors.New("compact admitted role result has an invalid authority binding") // refusal:by-design world-action: this structural compact-authority invariant requires a provider code fix; no operator command can safely repair it
		}
		if admitted.RequestHash != "" && !validSHA256(admitted.RequestHash) {
			return errors.New("compact admitted role result request hash is invalid") // refusal:by-design world-action: this structural compact-authority invariant requires a provider code fix; no operator command can safely repair it
		}
		if admitted.ResultHash != "" && !validSHA256(admitted.ResultHash) {
			return errors.New("compact admitted role result hash is invalid") // refusal:by-design world-action: this structural compact-authority invariant requires a provider code fix; no operator command can safely repair it
		}
		if !csAdmittedDigestMatches(admitted) {
			return errors.New("compact admitted role result value does not match its artifact digest") // refusal:by-design world-action: this structural compact-authority invariant requires a provider code fix; no operator command can safely repair it
		}
		if compactAdmittedRoleResultIsAccountingOnly(state, admitted) {
			continue
		}
		switch admitted.Role {
		case CompactRoleLens:
			order := admitted.SelectedOrder
			if admitted.TargetIdentity != state.InitialSnapshot.Identity || admitted.RequestHash != "" || admitted.ResultHash == "" ||
				order < 0 || order >= len(state.SelectedLenses) || state.SelectedLenses[order] != admitted.Lens || lensOrders[order] {
				return errors.New("compact admitted lens result does not match a unique selected lens") // refusal:by-design world-action: this structural compact-authority invariant requires a provider code fix; no operator command can safely repair it
			}
			lensOrders[order] = true
		case CompactRoleRefuter:
			if admitted.TargetIdentity != state.InitialSnapshot.Identity || admitted.Lens != "" || admitted.SelectedOrder != 0 || admitted.RequestHash == "" {
				return errors.New("compact admitted refuter result has an invalid role tuple") // refusal:by-design world-action: this structural compact-authority invariant requires a provider code fix; no operator command can safely repair it
			}
		case CompactRoleTargetedValidator:
			if admitted.Lens != "" || admitted.SelectedOrder != 0 || admitted.RequestHash == "" {
				return errors.New("compact admitted targeted validator result has an invalid role tuple") // refusal:by-design world-action: this structural compact-authority invariant requires a provider code fix; no operator command can safely repair it
			}
		}
		tuple := strings.Join([]string{string(admitted.Role), admitted.Lens, strconv.Itoa(admitted.SelectedOrder),
			admitted.TargetIdentity, admitted.CapturePhaseRevision, admitted.RequestHash}, "\x00")
		if tuples[tuple] {
			return errors.New("compact admitted role result repeats its role request tuple") // refusal:by-design world-action: this structural compact-authority invariant requires a provider code fix; no operator command can safely repair it
		}
		tuples[tuple] = true
	}
	return nil
}

// AdmittedRoleResult returns a copy of the first active admitted value with
// exactly this role, phase, target and request hash.
func (state CompactState) AdmittedRoleResult(role CompactRole, phase, targetIdentity, requestHash string) (json.RawMessage, bool) {
	for _, admitted := range state.AdmittedRoleResults {
		if compactAdmittedRoleResultIsAccountingOnly(state, admitted) {
			continue
		}
		if admitted.Role == role && admitted.CapturePhaseRevision == phase && admitted.TargetIdentity == targetIdentity && admitted.RequestHash == requestHash {
			return append(json.RawMessage(nil), admitted.Value...), true
		}
	}
	return nil, false
}

// validateCompactTargetedValidatorAttempts checks the inconclusive retry
// ledger of the targeted validator.
func validateCompactTargetedValidatorAttempts(state CompactState) error {
	attempts := state.TargetedValidatorAttempts
	if len(attempts) > maxCompactTargetedValidatorAttempts {
		return errors.New("compact targeted validator has more than three attempts") // refusal:by-design world-action: this structural compact-authority invariant requires a provider code fix; no operator command can safely repair it
	}
	if len(attempts) == 0 {
		return nil
	}
	if state.State != StateCorrectionRequired || state.ProposedCorrectionLines == nil {
		return errors.New("compact targeted validator attempts require an open correction phase") // refusal:by-design world-action: this structural compact-authority invariant requires a provider code fix; no operator command can safely repair it
	}
	digests := map[string]bool{}
	for _, attempt := range attempts {
		if attempt.CapturePhaseRevision != state.CapturePhaseRevision || !validSHA256(attempt.TargetIdentity) ||
			!validSHA256(attempt.RequestHash) || !validSHA256(attempt.AttemptDigest) || attempt.Outcome != compactTargetedValidatorAttemptInconclusive {
			return errors.New("compact targeted validator attempt is not bound to the current correction phase") // refusal:by-design world-action: this structural compact-authority invariant requires a provider code fix; no operator command can safely repair it
		}
		if digests[attempt.AttemptDigest] {
			return errors.New("compact targeted validator attempt digest repeats") // refusal:by-design world-action: this structural compact-authority invariant requires a provider code fix; no operator command can safely repair it
		}
		digests[attempt.AttemptDigest] = true
	}
	return nil
}

// validateCompactUnachievableLensAttempts checks the ledger of lenses that
// could not produce a result in the current reviewing phase.
func validateCompactUnachievableLensAttempts(state CompactState) error {
	attempts := state.UnachievableLensAttempts
	if len(attempts) == 0 {
		return nil
	}
	if len(attempts) > len(state.SelectedLenses) {
		return errors.New("compact unachievable lens attempts exceed the selected lens count") // refusal:by-design world-action: this structural compact-authority invariant requires a provider code fix; no operator command can safely repair it
	}
	if state.State != StateReviewing {
		return errors.New("compact unachievable lens attempts require an active reviewing phase") // refusal:by-design world-action: this structural compact-authority invariant requires a provider code fix; no operator command can safely repair it
	}
	orders := map[int]bool{}
	for _, attempt := range attempts {
		order := attempt.SelectedOrder
		if attempt.CapturePhaseRevision != state.CapturePhaseRevision || !validSHA256(attempt.TargetIdentity) ||
			attempt.TargetIdentity != state.InitialSnapshot.Identity || !validSHA256(attempt.SubjectHash) ||
			order < 0 || order >= len(state.SelectedLenses) || attempt.Lens == "" || state.SelectedLenses[order] != attempt.Lens ||
			strings.TrimSpace(attempt.Reason) == "" {
			return errors.New("compact unachievable lens attempt is not bound to the current reviewing phase") // refusal:by-design world-action: this structural compact-authority invariant requires a provider code fix; no operator command can safely repair it
		}
		if orders[order] {
			return errors.New("compact unachievable lens attempt order repeats") // refusal:by-design world-action: this structural compact-authority invariant requires a provider code fix; no operator command can safely repair it
		}
		orders[order] = true
	}
	return nil
}

// setCompactStateExit is the single place a transition assigns State. Leaving
// reviewing drops the unachievable-lens ledger.
func setCompactStateExit(state *CompactState, next State) {
	state.State = next
	if next != StateReviewing {
		state.UnachievableLensAttempts = nil
	}
}

// validateCompactResultReopens checks every reopen audit entry.
func validateCompactResultReopens(state CompactState) error {
	for _, reopen := range state.ResultReopens {
		lenses, lensErr := compactResultReopenAuditQuarantineLenses(state, reopen)
		if !validSHA256(reopen.PreviousRevision) || reopen.TargetIdentity != state.InitialSnapshot.Identity || lensErr != nil ||
			strings.TrimSpace(reopen.Reason) == "" || strings.TrimSpace(reopen.Actor) == "" ||
			strings.TrimSpace(reopen.MaintainerAuthorization) == "" || reopen.ReopenedAt.IsZero() || len(reopen.Removed) < len(lenses) {
			return errCompactRetiredReopenAudit
		}
		for index, lens := range lenses {
			reference := reopen.Removed[index]
			if reference.Role != CompactRoleLens || reference.Lens != lens || reference.SelectedOrder != stringIndex(state.SelectedLenses, lens) ||
				!validSHA256(reference.TargetIdentity) || !validSHA256(reference.CapturePhaseRevision) ||
				!validSHA256(reference.ArtifactDigest) || !validSHA256(reference.ResultHash) || reference.TargetIdentity != reopen.TargetIdentity {
				return errors.New("reviewer result reopen selected lens reference is invalid") // refusal:by-design world-action: this structural compact-authority invariant requires a provider code fix; no operator command can safely repair it
			}
		}
		dependents := reopen.Removed[len(lenses):]
		if len(dependents) == 0 {
			continue
		}
		if len(dependents) > 1 {
			return errors.New("reviewer result reopen audit has an invalid selected/dependent cardinality") // refusal:by-design world-action: this structural compact-authority invariant requires a provider code fix; no operator command can safely repair it
		}
		reference := dependents[0]
		if reference.Role != CompactRoleRefuter || reference.Lens != "" || reference.SelectedOrder != 0 ||
			!validSHA256(reference.TargetIdentity) || !validSHA256(reference.CapturePhaseRevision) ||
			!validSHA256(reference.ArtifactDigest) || !validSHA256(reference.RequestHash) || reference.TargetIdentity != reopen.TargetIdentity {
			return errors.New("reviewer result reopen refuter reference is invalid") // refusal:by-design world-action: this structural compact-authority invariant requires a provider code fix; no operator command can safely repair it
		}
	}
	return nil
}

// compactAdmittedRoleResultWasReopened reports whether a reopen audit removed
// exactly this admitted value.
func compactAdmittedRoleResultWasReopened(state CompactState, admitted CompactAdmittedRoleResult) bool {
	for _, reopen := range state.ResultReopens {
		for _, reference := range reopen.Removed {
			if reference.Role == admitted.Role && reference.Lens == admitted.Lens && reference.SelectedOrder == admitted.SelectedOrder &&
				reference.TargetIdentity == admitted.TargetIdentity && reference.CapturePhaseRevision == admitted.CapturePhaseRevision &&
				reference.RequestHash == admitted.RequestHash && reference.ArtifactDigest == admitted.ArtifactDigest &&
				reference.ResultHash == admitted.ResultHash {
				return true
			}
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// Review view

func invalidCompactReviewView(text string) error {
	return errors.New("compact review view: " + text)
}

// compactAdmittedLensCapturePhaseIsKnown reports whether phase is the
// pristine reviewing phase of any epoch up to the current one.
func compactAdmittedLensCapturePhaseIsKnown(state CompactState, phase string) bool {
	for epoch := 0; epoch <= state.CapturePhaseEpoch; epoch++ {
		candidate := state
		candidate.State = StateReviewing
		candidate.CurrentSnapshot = state.InitialSnapshot
		candidate.CapturePhaseEpoch = epoch
		candidate.FixFindingIDs = []string{}
		candidate.ProposedCorrectionLines = nil
		derived, err := deriveCompactCapturePhaseRevision(candidate)
		if err == nil && derived == phase {
			return true
		}
	}
	return false
}

func csAdmittedBindingHolds(admitted CompactAdmittedRoleResult) bool {
	return validSHA256(admitted.TargetIdentity) && validSHA256(admitted.CapturePhaseRevision) && validSHA256(admitted.ArtifactDigest) &&
		(admitted.RequestHash == "" || validSHA256(admitted.RequestHash)) &&
		(admitted.ResultHash == "" || validSHA256(admitted.ResultHash)) &&
		csAdmittedDigestMatches(admitted)
}

func csSameJSON(left, right any) bool {
	leftPayload, leftErr := json.Marshal(left)
	rightPayload, rightErr := json.Marshal(right)
	return leftErr == nil && rightErr == nil && string(leftPayload) == string(rightPayload)
}

func csCandidateCausalClaim(disposition CausalDisposition) bool {
	return disposition == CausalIntroduced || disposition == CausalBehaviorActivated || disposition == CausalWorsened
}

// CompactReviewView derives the review semantics from the admitted reviewer
// values. Every admitted lens envelope is re-verified against its tuple.
func (state CompactState) CompactReviewView() (CompactReviewView, error) {
	view := CompactReviewView{
		LensResults:     []LensResult{},
		Findings:        []Finding{},
		Classifications: map[string]FindingEvidence{},
		Outcomes:        map[string]EvidenceOutcome{},
		FixFindingIDs:   []string{},
		FollowUps:       []FollowUp{},
		RefuterOutcomes: []EvidenceResult{},
	}
	lastRank := -1
	seenLens := false
	lastLensOrder := 0
	lensSlots := map[int]bool{}
	candidateCausal := map[string]bool{}
	var refuterResults []EvidenceResult
	refuterSeen, validatorSeen := false, false
	for _, admitted := range state.AdmittedRoleResults {
		if state.IsAccountingOnlyAdmittedRoleResult(admitted) {
			continue
		}
		if !csAdmittedBindingHolds(admitted) {
			return CompactReviewView{}, invalidCompactReviewView("role value does not match its authority binding")
		}
		rank := csCompactRoleRank(admitted.Role)
		if rank < 0 || rank < lastRank || (admitted.Role == CompactRoleLens && seenLens && admitted.SelectedOrder <= lastLensOrder) {
			return CompactReviewView{}, invalidCompactReviewView("active roles are not canonically ordered")
		}
		lastRank = rank
		switch admitted.Role {
		case CompactRoleLens:
			seenLens = true
			lastLensOrder = admitted.SelectedOrder
			result, causalIDs, err := csAdmittedLensResult(state, admitted)
			if err != nil {
				return CompactReviewView{}, err
			}
			if lensSlots[admitted.SelectedOrder] {
				return CompactReviewView{}, invalidCompactReviewView("lens slot is ambiguous")
			}
			lensSlots[admitted.SelectedOrder] = true
			for _, id := range causalIDs {
				if candidateCausal[id] {
					return CompactReviewView{}, invalidCompactReviewView("candidate-causal finding ID is admitted more than once")
				}
				candidateCausal[id] = true
			}
			view.LensResults = append(view.LensResults, result)
			view.Findings = append(view.Findings, result.Findings...)
		case CompactRoleRefuter:
			if admitted.TargetIdentity != state.InitialSnapshot.Identity || admitted.Lens != "" || admitted.SelectedOrder != 0 ||
				admitted.RequestHash == "" || refuterSeen || !compactAdmittedLensCapturePhaseIsKnown(state, admitted.CapturePhaseRevision) {
				return CompactReviewView{}, invalidCompactReviewView("refuter tuple is ambiguous or mismatched")
			}
			refuterSeen = true
			results, err := decodeCompactAdmittedRefuterValue(admitted.Value)
			if err != nil {
				return CompactReviewView{}, fmt.Errorf("decode active admitted refuter: %w", err)
			}
			refuterResults = results
		case CompactRoleTargetedValidator:
			if admitted.Lens != "" || admitted.SelectedOrder != 0 || admitted.RequestHash == "" || validatorSeen ||
				admitted.CapturePhaseRevision != state.CapturePhaseRevision {
				return CompactReviewView{}, invalidCompactReviewView("targeted-validator tuple is ambiguous or mismatched")
			}
			validatorSeen = true
			value, err := decodeCompactAdmittedTargetedValidatorValue(admitted.Value)
			if err != nil {
				return CompactReviewView{}, fmt.Errorf("decode active admitted targeted validator: %w", err)
			}
			view.TargetedValidatorOutcome = value.Outcome
		}
	}

	refuterByID := map[string]EvidenceResult{}
	for _, result := range refuterResults {
		if strings.TrimSpace(result.FindingID) == "" || !isConcreteEvidence(result.Proof) {
			return CompactReviewView{}, invalidCompactReviewView("refuter results are malformed or duplicate")
		}
		if _, repeated := refuterByID[result.FindingID]; repeated {
			return CompactReviewView{}, invalidCompactReviewView("refuter results are malformed or duplicate")
		}
		refuterByID[result.FindingID] = result
	}

	findingByID := map[string]Finding{}
	fixIDs := []string{}
	for _, finding := range view.Findings {
		if _, repeated := findingByID[finding.ID]; repeated {
			return CompactReviewView{}, invalidCompactReviewView("admitted lens findings repeat an ID")
		}
		findingByID[finding.ID] = finding
		if !isSevereSeverity(finding.Severity) {
			if candidateCausal[finding.ID] {
				return CompactReviewView{}, invalidCompactReviewView("admission marks a non-severe finding candidate-causal")
			}
			view.Outcomes[finding.ID] = OutcomeInfo
			continue
		}
		if !isSupportedEvidenceClass(finding.EvidenceClass) || !isSupportedCausalDisposition(finding.CausalDisposition) {
			return CompactReviewView{}, invalidCompactReviewView("severe finding has unsupported evidence")
		}
		causality := finding.CausalDisposition
		if csCandidateCausalClaim(causality) {
			if !candidateCausal[finding.ID] {
				causality = CausalUnknown
			}
		} else if candidateCausal[finding.ID] {
			return CompactReviewView{}, invalidCompactReviewView("admission candidate-causal ID contradicts its finding")
		}
		proof := strings.Join(finding.ProofRefs, "\n")
		if !isConcreteEvidence(proof) {
			return CompactReviewView{}, invalidCompactReviewView("severe finding has no concrete proof")
		}
		view.Classifications[finding.ID] = FindingEvidence{
			FindingID: finding.ID, Severity: finding.Severity, Class: finding.EvidenceClass, Causality: causality, Proof: proof,
		}
		switch {
		case finding.EvidenceClass == EvidenceInsufficient || causality == CausalUnknown:
			view.Outcomes[finding.ID] = OutcomeInconclusive
		case causality == CausalPreExisting || causality == CausalBaseOnly:
			view.Outcomes[finding.ID] = OutcomeInfo
			view.FollowUps = append(view.FollowUps, causalFollowUp(finding, proof))
		default:
			answer, answered := refuterByID[finding.ID]
			outcome := OutcomeInconclusive
			switch {
			case !answered && finding.EvidenceClass == EvidenceDeterministic:
				outcome = OutcomeCorroborated
			case !answered:
				outcome = OutcomeInconclusive
			default:
				switch answer.Outcome {
				case OutcomeCorroborated, OutcomeRefuted, OutcomeInconclusive:
					outcome = answer.Outcome
				default:
					return CompactReviewView{}, invalidCompactReviewView("refuter outcome is unsupported")
				}
			}
			view.Outcomes[finding.ID] = outcome
			if outcome == OutcomeCorroborated || outcome == OutcomeInconclusive {
				fixIDs = append(fixIDs, finding.ID)
			}
		}
	}
	for id := range candidateCausal {
		if _, found := findingByID[id]; !found {
			return CompactReviewView{}, invalidCompactReviewView("admission names an unadmitted finding")
		}
	}
	for _, result := range refuterResults {
		finding, found := findingByID[result.FindingID]
		if !found || !isSevereSeverity(finding.Severity) ||
			(finding.EvidenceClass != EvidenceDeterministic && finding.EvidenceClass != EvidenceInferential) {
			return CompactReviewView{}, invalidCompactReviewView("refuter result does not match a severe deterministic or inferential finding")
		}
	}
	sort.Strings(fixIDs)
	view.FixFindingIDs = fixIDs
	outcomes := append([]EvidenceResult{}, refuterResults...)
	sort.SliceStable(outcomes, func(i, j int) bool { return outcomes[i].FindingID < outcomes[j].FindingID })
	view.RefuterOutcomes = outcomes
	return view, nil
}

// csAdmittedLensResult re-verifies one admitted lens envelope and returns its
// canonical result and the candidate-causal IDs its admission names.
func csAdmittedLensResult(state CompactState, admitted CompactAdmittedRoleResult) (LensResult, []string, error) {
	order := admitted.SelectedOrder
	if admitted.TargetIdentity != state.InitialSnapshot.Identity || admitted.RequestHash != "" ||
		order < 0 || order >= len(state.SelectedLenses) || state.SelectedLenses[order] != admitted.Lens ||
		admitted.ResultHash == "" || !compactAdmittedLensCapturePhaseIsKnown(state, admitted.CapturePhaseRevision) {
		return LensResult{}, nil, invalidCompactReviewView("lens tuple does not match the active authority")
	}
	envelope, err := decodeCompactAdmittedReviewerValue(admitted.Value)
	if err != nil || envelope.Schema != AdmittedReviewerResultSchema ||
		envelope.Subject.LineageID != state.LineageID ||
		envelope.Subject.AuthorityRevision != admitted.CapturePhaseRevision ||
		envelope.Subject.TargetIdentity != admitted.TargetIdentity ||
		envelope.Subject.Lens != admitted.Lens ||
		envelope.Subject.SelectedOrder != admitted.SelectedOrder ||
		envelope.Subject.CorrectionTargetIdentity != "" ||
		envelope.Admission.Validate(envelope.Subject, append(append([]byte(nil), envelope.Result...), '\n')) != nil {
		return LensResult{}, nil, invalidCompactReviewView("lens envelope does not bind its active tuple")
	}
	var provider compactProviderReviewerResult
	if err := decodeCompactAdmittedRoleValue(envelope.Result, &provider); err != nil ||
		provider.SubjectHash != envelope.Subject.SubjectHash || provider.Lens != admitted.Lens {
		return LensResult{}, nil, invalidCompactReviewView("lens provider value does not bind its admitted envelope")
	}
	encoded, err := json.Marshal(provider)
	if err != nil || payloadSHA256(append(encoded, '\n')) != envelope.Admission.CanonicalSHA256 {
		return LensResult{}, nil, invalidCompactReviewView("lens envelope canonical digest is invalid")
	}
	canonical, err := canonicalReviewerResult(LensResult{Lens: provider.Lens, Findings: provider.Findings, Evidence: provider.Evidence}, admitted.Lens)
	if err != nil || !csSameJSON(canonical.Findings, provider.Findings) || !csSameJSON(canonical.Evidence, provider.Evidence) ||
		canonical.ResultHash != envelope.Admission.ResultHash || canonical.ResultHash != admitted.ResultHash {
		return LensResult{}, nil, invalidCompactReviewView("lens result is not the canonical admitted result")
	}
	return canonical, envelope.Admission.CandidateCausalFindingIDs, nil
}

// compactReviewViewHasUnresolvedFindings reports an inconclusive outcome that
// no correction will address.
func compactReviewViewHasUnresolvedFindings(view CompactReviewView) bool {
	for id, outcome := range view.Outcomes {
		if outcome == OutcomeInconclusive && stringIndex(view.FixFindingIDs, id) < 0 {
			return true
		}
	}
	return false
}

// ActiveAdmittedLensResult returns the single active admitted lens value at a
// selected order.
func (state CompactState) ActiveAdmittedLensResult(order int) (CompactAdmittedRoleResult, bool, error) {
	if order < 0 || order >= len(state.SelectedLenses) {
		return CompactAdmittedRoleResult{}, false, nil
	}
	if err := state.Validate(); err != nil {
		return CompactAdmittedRoleResult{}, false, fmt.Errorf("validate active admitted lens result: %w", err)
	}
	lens := state.SelectedLenses[order]
	var match CompactAdmittedRoleResult
	found := false
	for _, admitted := range state.AdmittedRoleResults {
		if admitted.Role != CompactRoleLens || compactAdmittedRoleResultIsAccountingOnly(state, admitted) ||
			admitted.TargetIdentity != state.InitialSnapshot.Identity || admitted.SelectedOrder != order || admitted.Lens != lens {
			continue
		}
		if compactAdmittedRoleResultWasReopened(state, admitted) {
			return CompactAdmittedRoleResult{}, false, errors.New("active admitted lens result was removed by reopen") // refusal:by-design world-action: this structural compact-authority invariant requires a provider code fix; no operator command can safely repair it
		}
		if !compactAdmittedLensCapturePhaseIsKnown(state, admitted.CapturePhaseRevision) ||
			(state.State == StateReviewing && len(state.ResultReopens) == 0 && admitted.CapturePhaseRevision != state.CapturePhaseRevision) {
			return CompactAdmittedRoleResult{}, false, errors.New("retained admitted lens result lacks ordered reopen provenance") // refusal:by-design world-action: this structural compact-authority invariant requires a provider code fix; no operator command can safely repair it
		}
		if found {
			return CompactAdmittedRoleResult{}, false, errors.New("active admitted lens result is ambiguous") // refusal:by-design world-action: this structural compact-authority invariant requires a provider code fix; no operator command can safely repair it
		}
		match = admitted
		found = true
	}
	if !found {
		return CompactAdmittedRoleResult{}, false, nil
	}
	match.Value = append(json.RawMessage(nil), match.Value...)
	return match, true, nil
}

// ---------------------------------------------------------------------------
// Transitions

// validateCompactReviewInput checks that the caller's review assertion repeats
// the admitted values exactly.
func validateCompactReviewInput(state CompactState, input CompactReviewInput, view CompactReviewView) error {
	if len(input.LensResults) != len(state.SelectedLenses) {
		return fmt.Errorf("compact review requires all %d selected lens results", len(state.SelectedLenses))
	}
	canonical := make([]LensResult, 0, len(input.LensResults))
	for index, result := range input.LensResults {
		if result.Lens != state.SelectedLenses[index] {
			return fmt.Errorf("lens result %d does not name its selected lens", index+1)
		}
		normalized, err := CanonicalCompactLensResult(result)
		if err != nil {
			return fmt.Errorf("lens result %d: %w", index+1, err)
		}
		canonical = append(canonical, normalized)
	}
	if !reflect.DeepEqual(canonical, view.LensResults) {
		return errors.New("compact review input does not match admitted lens results")
	}
	classifications := make(map[string]FindingEvidence, len(input.Classifications))
	for _, classification := range input.Classifications {
		expected, known := view.Classifications[classification.FindingID]
		_, repeated := classifications[classification.FindingID]
		if !known || repeated {
			return fmt.Errorf("compact review input has an unknown or duplicate classification for %q", classification.FindingID)
		}
		if classification.Severity != "" && classification.Severity != expected.Severity {
			return fmt.Errorf("compact review input classification severity does not match %q", classification.FindingID)
		}
		if classification.Severity == "" {
			classification.Severity = expected.Severity
		}
		classifications[classification.FindingID] = classification
	}
	if !reflect.DeepEqual(classifications, view.Classifications) {
		return errors.New("compact review input does not match admitted classifications")
	}
	for _, result := range input.RefuterOutcomes {
		if strings.TrimSpace(result.FindingID) == "" || !isConcreteEvidence(result.Proof) {
			return fmt.Errorf("refuter result %q is invalid", result.FindingID)
		}
	}
	outcomes := append([]EvidenceResult{}, input.RefuterOutcomes...)
	sort.SliceStable(outcomes, func(i, j int) bool { return outcomes[i].FindingID < outcomes[j].FindingID })
	if !reflect.DeepEqual(outcomes, view.RefuterOutcomes) {
		return errors.New("compact review input does not match admitted refuter outcomes")
	}
	return nil
}

// CompleteReview closes the reviewing phase from the admitted values.
func (state *CompactState) CompleteReview(input CompactReviewInput) error {
	if state.State != StateReviewing {
		return fmt.Errorf("cannot complete review from compact state %q", state.State)
	}
	view, err := state.CompactReviewView()
	if err != nil {
		return err
	}
	if err := validateCompactReviewInput(*state, input, view); err != nil {
		return err
	}
	state.FixFindingIDs = append([]string{}, view.FixFindingIDs...)
	switch {
	case compactReviewViewHasUnresolvedFindings(view):
		setCompactStateExit(state, StateEscalated)
	case len(state.FixFindingIDs) != 0:
		setCompactStateExit(state, StateCorrectionRequired)
		if err := state.advanceCapturePhase(); err != nil {
			return err
		}
	default:
		setCompactStateExit(state, StateValidating)
	}
	return state.Validate()
}

// CloseCleanReviewOnLastEvent approves a clean validating review and binds
// the evidence hash of its view.
func (state *CompactState) CloseCleanReviewOnLastEvent() error {
	if state.State != StateValidating || len(state.FixFindingIDs) != 0 {
		return errors.New("last review event closure requires a clean validating review") // refusal:by-design operator-knowledge: only the operator knows which review evidence is still missing before the last event can close
	}
	view, err := state.CompactReviewView()
	if err != nil {
		return err
	}
	state.EvidenceHash = compactReviewEvidenceHash(view)
	setCompactStateExit(state, StateApproved)
	return state.Validate()
}

// Invalidate retires a pristine reviewing authority with a reason.
func (state *CompactState) Invalidate(reason string) error {
	trimmed := strings.TrimSpace(reason)
	if trimmed == "" {
		return errors.New("invalidation reason is required")
	}
	if !compactPristineReviewing(*state) {
		return errors.New("only a pristine reviewing compact authority may be invalidated")
	}
	setCompactStateExit(state, StateInvalidated)
	state.InvalidationReason = trimmed
	return nil
}

// BeginCorrection records the correction forecast and opens a new capture
// phase for the targeted validator.
func (state *CompactState) BeginCorrection(proposed int) error {
	if state.CorrectionAttemptConsumed() {
		return ErrCompactCorrectionConsumed
	}
	if state.State != StateCorrectionRequired || state.ProposedCorrectionLines != nil {
		return fmt.Errorf("cannot begin correction from compact state %q", state.State)
	}
	if proposed <= 0 {
		return errors.New("compact correction requires a positive changed-line forecast")
	}
	remaining := state.CorrectionBudget - state.CumulativeCorrectionLines
	if proposed > remaining {
		return &CorrectionBudgetExceededError{Actual: proposed, Remaining: remaining}
	}
	forecast := proposed
	state.ProposedCorrectionLines = &forecast
	state.TargetedValidatorAttempts = []CompactTargetedValidatorAttempt{}
	if err := state.advanceCapturePhase(); err != nil {
		return err
	}
	return state.Validate()
}

// CompleteCorrection records a correction and its targeted validation.
func (state *CompactState) CompleteCorrection(snapshot Snapshot, actual int, validation ScopedValidationResult) error {
	if state.CorrectionAttemptConsumed() {
		return ErrCompactCorrectionConsumed
	}
	if state.State != StateCorrectionRequired || state.ProposedCorrectionLines == nil {
		return fmt.Errorf("cannot complete correction from compact state %q", state.State)
	}
	if snapshot.Kind != TargetFixDiff || snapshot.Projection != state.CurrentSnapshot.Projection ||
		snapshot.BaseTree != state.CurrentSnapshot.CandidateTree || !equalStrings(snapshot.LedgerIDs, state.FixFindingIDs) {
		return errors.New("compact correction snapshot is not bound to the reviewed candidate, projection, and causal findings")
	}
	if snapshot.CandidateTree == snapshot.BaseTree {
		return errors.New("compact correction has an unchanged candidate tree")
	}
	added, err := admitCorrectionScope(snapshot.Paths, state.GenesisPaths)
	if err != nil {
		return err
	}
	if actual < 0 || state.CumulativeCorrectionLines+actual > state.CorrectionBudget {
		return fmt.Errorf("actual correction is %d changed lines, exceeding the frozen budget of %d", actual, state.CorrectionBudget)
	}
	if !equalStrings(validation.LedgerIDs, state.FixFindingIDs) || len(validation.FixCausedFindings) != 0 || validation.FollowUps == nil {
		return errors.New("compact targeted validation must cover the causal finding set without expanding correction scope")
	}
	fixHash := FixDeltaHashForSnapshot(snapshot)
	if err := validateTargetedValidation(validation, fixHash); err != nil {
		return err
	}
	if !validSHA256(validation.TargetedValidationRequestHash) || validation.CorrectionTargetIdentity != snapshot.Identity {
		return errors.New("compact targeted validation does not bind the provider-owned correction request")
	}
	state.CorrectionAttempts = append(state.CorrectionAttempts, CompactCorrectionAttempt{
		Snapshot:                      snapshot,
		ProposedLines:                 *state.ProposedCorrectionLines,
		ActualLines:                   actual,
		FixDeltaHash:                  fixHash,
		OriginalCriteria:              validation.OriginalCriteria,
		CorrectionRegression:          validation.CorrectionRegression,
		TargetedValidationRequestHash: validation.TargetedValidationRequestHash,
		CorrectionTargetIdentity:      validation.CorrectionTargetIdentity,
	})
	state.CumulativeCorrectionLines += actual
	state.CurrentSnapshot = snapshot
	state.FixDeltaHash = fixHash
	actualLines := actual
	state.ActualCorrectionLines = &actualLines
	originalCriteria := validation.OriginalCriteria
	correctionRegression := validation.CorrectionRegression
	state.OriginalCriteria = &originalCriteria
	state.CorrectionRegression = &correctionRegression
	if !originalCriteria.Passed || !correctionRegression.Passed {
		setCompactStateExit(state, StateEscalated)
	} else {
		setCompactStateExit(state, StateValidating)
		state.TargetedValidatorAttempts = nil
		if len(added) != 0 {
			state.CorrectionAddedPaths = added
		}
	}
	return state.Validate()
}

// CompleteCorrectionVerification completes the correction and, when both
// checks passed, approves the corrected authority. It works on a copy: on
// error the receiver is untouched.
func (state *CompactState) CompleteCorrectionVerification(snapshot Snapshot, actual int, validation ScopedValidationResult, complete ...Snapshot) error {
	if len(complete) > 1 {
		return errors.New("compact correction accepts at most one complete candidate snapshot") // refusal:by-design world-action: the caller passes the snapshots; the exit is a code fix in the caller, not a command
	}
	next, err := cloneCompactStateValue(*state)
	if err != nil {
		return err
	}
	if err := next.CompleteCorrection(snapshot, actual, validation); err != nil {
		return err
	}
	if next.State == StateEscalated {
		*state = next
		return nil
	}
	if next.State != StateValidating {
		return errors.New("compact correction checks and budget must pass before targeted validation acceptance") // refusal:by-design operator-knowledge: only the operator knows which correction check or budget still has to be satisfied
	}
	if len(complete) == 1 {
		next.CurrentSnapshot = complete[0]
	}
	setCompactStateExit(&next, StateApproved)
	if err := next.Validate(); err != nil {
		return err
	}
	*state = next
	return nil
}

// reopenCompactAdmittedRoleResults removes the active values of the chosen
// lenses and their dependent refuter, returning the reviewing successor and
// the removed tuples. The input is never mutated.
func reopenCompactAdmittedRoleResults(state CompactState, quarantineLenses []string) (CompactState, []CompactAdmittedRoleResult, error) {
	if state.State != StateValidating && state.State != StateCorrectionRequired {
		return CompactState{}, nil, errors.New("review reopen-results requires an uncorrected authority and selected lens") // refusal:by-design world-action: this structural compact-authority invariant requires a provider code fix; no operator command can safely repair it
	}
	orders := make([]int, 0, len(quarantineLenses))
	requested := map[string]bool{}
	for _, lens := range quarantineLenses {
		order := stringIndex(state.SelectedLenses, lens)
		if order < 0 || requested[lens] {
			return CompactState{}, nil, errors.New("review reopen-results requires a canonical selected lens set") // refusal:by-design world-action: this structural compact-authority invariant requires a provider code fix; no operator command can safely repair it
		}
		requested[lens] = true
		orders = append(orders, order)
	}
	if len(orders) == 0 {
		return CompactState{}, nil, errors.New("review reopen-results requires a selected lens") // refusal:by-design world-action: this structural compact-authority invariant requires a provider code fix; no operator command can safely repair it
	}
	selected := map[int]CompactAdmittedRoleResult{}
	phase := ""
	for index, order := range orders {
		entry, found, err := state.ActiveAdmittedLensResult(order)
		if err != nil || !found || entry.TargetIdentity != state.InitialSnapshot.Identity || compactAdmittedRoleResultWasReopened(state, entry) {
			return CompactState{}, nil, errors.New("review reopen-results selected lens is not admitted in the active capture batch") // refusal:by-design world-action: this structural compact-authority invariant requires a provider code fix; no operator command can safely repair it
		}
		if index > 0 && entry.CapturePhaseRevision != phase {
			return CompactState{}, nil, errors.New("review reopen-results selected lenses have ambiguous active capture history") // refusal:by-design world-action: this structural compact-authority invariant requires a provider code fix; no operator command can safely repair it
		}
		phase = entry.CapturePhaseRevision
		selected[order] = entry
	}
	next := cloneCompactStateInitialAtomicStart(state)
	remaining := make([]CompactAdmittedRoleResult, 0, len(next.AdmittedRoleResults))
	var removed []CompactAdmittedRoleResult
	refuterRemoved := false
	for _, admitted := range next.AdmittedRoleResults {
		active := !compactAdmittedRoleResultIsAccountingOnly(state, admitted) && !compactAdmittedRoleResultWasReopened(state, admitted)
		remove := false
		switch admitted.Role {
		case CompactRoleLens:
			if want, chosen := selected[admitted.SelectedOrder]; chosen && active &&
				admitted.TargetIdentity == want.TargetIdentity && admitted.CapturePhaseRevision == want.CapturePhaseRevision &&
				admitted.Lens == want.Lens && admitted.ArtifactDigest == want.ArtifactDigest && admitted.ResultHash == want.ResultHash {
				remove = true
			}
		case CompactRoleRefuter:
			if active && admitted.TargetIdentity == state.InitialSnapshot.Identity && admitted.CapturePhaseRevision == phase {
				if refuterRemoved {
					return CompactState{}, nil, errors.New("review reopen-results has more than one dependent refuter") // refusal:by-design world-action: this structural compact-authority invariant requires a provider code fix; no operator command can safely repair it
				}
				refuterRemoved = true
				remove = true
			}
		}
		if remove {
			tuple := admitted
			tuple.Value = nil
			removed = append(removed, tuple)
			continue
		}
		remaining = append(remaining, admitted)
	}
	setCompactStateExit(&next, StateReviewing)
	next.AdmittedRoleResults = remaining
	next.FixFindingIDs = []string{}
	next.ProposedCorrectionLines = nil
	next.ActualCorrectionLines = nil
	next.OriginalCriteria = nil
	next.CorrectionRegression = nil
	next.FixDeltaHash = EmptyFixDeltaHash
	next.EvidenceHash = ""
	next.TargetedValidatorAttempts = []CompactTargetedValidatorAttempt{}
	if err := next.advanceCapturePhase(); err != nil {
		return CompactState{}, nil, err
	}
	if err := next.Validate(); err != nil {
		return CompactState{}, nil, err
	}
	return next, removed, nil
}

// ---------------------------------------------------------------------------
// Correction accounting

func csCorrected(state CompactState) bool {
	return !snapshotsEqual(state.CurrentSnapshot, state.InitialSnapshot) || state.FixDeltaHash != EmptyFixDeltaHash ||
		state.ActualCorrectionLines != nil || state.OriginalCriteria != nil || state.CorrectionRegression != nil
}

// validateCompactCorrection checks the correction ledger against the frozen
// budget, the reviewed candidate and the causal findings.
func validateCompactCorrection(state CompactState) error {
	if csHasRecoveredEvidence(state) {
		return validateCompactRecoveredCorrection(state)
	}
	attempts := state.CorrectionAttempts
	if len(attempts) == 0 && state.CumulativeCorrectionLines != 0 {
		return errors.New("compact cumulative correction lines require persisted attempts")
	}
	if len(attempts) != 0 {
		done, err := csValidateCorrectionAttempts(state)
		if err != nil || done {
			return err
		}
	}
	if !csCorrected(state) {
		return csValidateUncorrected(state)
	}
	return csValidateCorrected(state)
}

// csValidateCorrectionAttempts walks the persisted attempts. It reports done
// when the state is one of the accepted shapes that need no further checks.
func csValidateCorrectionAttempts(state CompactState) (bool, error) {
	attempts := state.CorrectionAttempts
	outsideScope := errors.New("compact correction attempt is outside frozen scope")
	scope, err := compactCorrectionCandidateScope(state)
	if err != nil {
		return false, outsideScope
	}
	base := state.InitialSnapshot.CandidateTree
	sum := 0
	for _, attempt := range attempts {
		snapshot := attempt.Snapshot
		if attempt.ProposedLines <= 0 || attempt.ActualLines < 0 || snapshot.Kind != TargetFixDiff ||
			snapshot.Projection != state.InitialSnapshot.Projection || snapshot.BaseTree != base ||
			!equalStrings(snapshot.LedgerIDs, state.FixFindingIDs) || pathsAreSubset(snapshot.Paths, scope) != nil ||
			validateCompactSnapshot(snapshot) != nil || validateCompactSnapshotMetadata(snapshot) != nil ||
			attempt.FixDeltaHash != FixDeltaHashForSnapshot(snapshot) {
			return false, outsideScope
		}
		record := ScopedValidationResult{
			OriginalCriteria:              attempt.OriginalCriteria,
			CorrectionRegression:          attempt.CorrectionRegression,
			TargetedValidationRequestHash: attempt.TargetedValidationRequestHash,
			CorrectionTargetIdentity:      attempt.CorrectionTargetIdentity,
		}
		if err := validateTargetedValidation(record, attempt.FixDeltaHash); err != nil {
			return false, err
		}
		if attempt.CorrectionTargetIdentity != "" && attempt.CorrectionTargetIdentity != snapshot.Identity {
			return false, errors.New("compact correction attempt targets a different immutable correction")
		}
		base = snapshot.CandidateTree
		sum += attempt.ActualLines
	}
	last := attempts[len(attempts)-1]
	if sum != state.CumulativeCorrectionLines || (sum > state.CorrectionBudget && state.State != StateEscalated) ||
		(!snapshotsEqual(state.CurrentSnapshot, last.Snapshot) && validateCompactCorrectedCandidate(state, last.Snapshot) != nil) {
		return false, errors.New("compact cumulative correction accounting is invalid")
	}
	forecastCrossed := state.ProposedCorrectionLines != nil &&
		*state.ProposedCorrectionLines+state.CumulativeCorrectionLines > state.CorrectionBudget
	switch {
	case state.State == StateCorrectionRequired:
		if forecastCrossed {
			return false, errors.New("compact correction forecast exceeds the remaining budget")
		}
		if state.ActualCorrectionLines != nil || state.OriginalCriteria != nil || state.CorrectionRegression != nil || state.FixDeltaHash != EmptyFixDeltaHash {
			return false, errors.New("failed compact correction retained completed attempt state")
		}
		return true, nil
	case state.State == StateEscalated && forecastCrossed && state.ActualCorrectionLines == nil:
		return true, nil
	case state.State == StateEscalated && len(attempts) >= historicalCompactCorrectionAttempts &&
		state.ProposedCorrectionLines == nil && state.ActualCorrectionLines == nil && state.FixDeltaHash == EmptyFixDeltaHash &&
		state.OriginalCriteria == nil && state.CorrectionRegression == nil && state.EvidenceHash == "":
		return true, nil
	}
	return false, nil
}

func csValidateUncorrected(state CompactState) error {
	if csCorrected(state) {
		return errors.New("uncorrected compact state contains correction output")
	}
	pending := state.State == StateCorrectionRequired || state.State == StateEscalated
	if state.ProposedCorrectionLines != nil {
		if len(state.FixFindingIDs) == 0 || !pending {
			return errors.New("compact correction forecast requires pending causal correction")
		}
		if state.State == StateEscalated && *state.ProposedCorrectionLines+state.CumulativeCorrectionLines <= state.CorrectionBudget {
			return errors.New("uncorrected escalated compact forecast must exceed the frozen budget")
		}
	}
	if len(state.FixFindingIDs) != 0 && !pending {
		return errors.New("candidate-causal compact findings cannot bypass correction")
	}
	return nil
}

func csValidateCorrected(state CompactState) error {
	if len(state.FixFindingIDs) == 0 || state.State == StateReviewing || state.State == StateCorrectionRequired {
		return errors.New("completed compact correction requires causal findings and a post-correction state")
	}
	if state.ProposedCorrectionLines == nil || *state.ProposedCorrectionLines > state.CorrectionBudget || state.ActualCorrectionLines == nil {
		return errors.New("completed compact correction requires in-budget forecast and actual size")
	}
	attempts := state.CorrectionAttempts
	correction := state.CurrentSnapshot
	if len(attempts) != 0 {
		correction = attempts[len(attempts)-1].Snapshot
	}
	if correction.Kind != TargetFixDiff || (len(attempts) == 0 && correction.BaseTree != state.InitialSnapshot.CandidateTree) ||
		!equalStrings(correction.LedgerIDs, state.FixFindingIDs) ||
		!equalStrings(correction.IntendedUntracked, state.InitialSnapshot.IntendedUntracked) {
		return errors.New("completed compact correction snapshot is not bound to the original candidate and causal findings")
	}
	if state.FixDeltaHash != FixDeltaHashForSnapshot(correction) {
		return errors.New("compact fix delta hash does not match the correction snapshot")
	}
	if state.OriginalCriteria == nil || state.CorrectionRegression == nil {
		return errors.New("completed compact correction requires both targeted validation checks")
	}
	record := ScopedValidationResult{OriginalCriteria: *state.OriginalCriteria, CorrectionRegression: *state.CorrectionRegression}
	if len(attempts) != 0 {
		last := attempts[len(attempts)-1]
		if *state.ProposedCorrectionLines != last.ProposedLines || *state.ActualCorrectionLines != last.ActualLines ||
			state.FixDeltaHash != last.FixDeltaHash || *state.OriginalCriteria != last.OriginalCriteria ||
			*state.CorrectionRegression != last.CorrectionRegression {
			return errors.New("completed compact correction does not match its latest attempt")
		}
		record.TargetedValidationRequestHash = last.TargetedValidationRequestHash
		record.CorrectionTargetIdentity = last.CorrectionTargetIdentity
	}
	if err := validateTargetedValidation(record, state.FixDeltaHash); err != nil {
		return err
	}
	if (state.State == StateValidating || state.State == StateApproved) && (!state.OriginalCriteria.Passed || !state.CorrectionRegression.Passed) {
		return errors.New("compact correction checks must both pass before validation or approval")
	}
	return nil
}

// validateCompactCorrectedCandidate accepts a current snapshot that is the
// complete reviewed candidate after the correction: the initial target shape
// with the correction's candidate content, inside the frozen scope.
func validateCompactCorrectedCandidate(state CompactState, correction Snapshot) error {
	initial := state.InitialSnapshot
	current := state.CurrentSnapshot
	if current.Kind != initial.Kind || current.Projection != initial.Projection || current.BaseTree != initial.BaseTree ||
		!equalStrings(current.IntendedUntracked, initial.IntendedUntracked) || !equalStrings(current.LedgerIDs, initial.LedgerIDs) ||
		current.UnbornHead != correction.UnbornHead || current.CandidateTree != correction.CandidateTree ||
		current.IntendedUntrackedProof != correction.IntendedUntrackedProof {
		return errors.New("terminal correction authority does not preserve the complete reviewed candidate") // refusal:by-design world-action: the complete candidate is assembled by the product; a mismatch needs a code fix, not a command
	}
	scope, err := compactCorrectionCandidateScope(state)
	if err != nil || pathsAreSubset(current.Paths, scope) != nil {
		return errors.New("terminal correction authority does not preserve the complete reviewed candidate") // refusal:by-design world-action: the complete candidate is assembled by the product; a scope mismatch needs a code fix, not a command
	}
	return nil
}

// validateCompactRecoveredCorrection checks a successor that carries the
// predecessor's correction as accounting-only evidence.
func validateCompactRecoveredCorrection(state CompactState) error {
	evidence := state.Recovery.Evidence
	if evidence.Schema != CompactRecoveredEvidenceSchema || evidence.Relation != string(compactTargetChangedScope) ||
		evidence.PathRelation != string(compactPathsSame) || !validSHA256(evidence.PredecessorTargetIdentity) ||
		evidence.NativeCorrectionLines <= 0 || len(evidence.AdmittedRoleReferences) == 0 {
		return errors.New("recovered correction evidence binding is incomplete")
	}
	if err := validateCompactRecoveredEvidenceReferenceShape(state.SelectedLenses, evidence.AdmittedRoleReferences); err != nil {
		return err
	}
	if err := validateCompactRecoveredEvidenceReferencesInSuccessor(state, *evidence); err != nil {
		return err
	}
	native := evidence.NativeCorrectionLines
	if state.State != StateValidating || !snapshotsEqual(state.CurrentSnapshot, state.InitialSnapshot) ||
		len(state.CorrectionAttempts) != 0 || state.CumulativeCorrectionLines != 0 ||
		state.ProposedCorrectionLines == nil || state.ActualCorrectionLines == nil ||
		*state.ProposedCorrectionLines < native || *state.ActualCorrectionLines != native ||
		len(state.FixFindingIDs) == 0 || state.EvidenceHash != "" {
		return errors.New("recovered correction state does not preserve accounting-only evidence") // refusal:by-design world-action: this structural compact-authority invariant requires a provider code fix; no operator command can safely repair it
	}
	return nil
}

// EscalationAccounting reports how much of the correction budget was spent
// and, for an escalated state, why it escalated.
func (state CompactState) EscalationAccounting() CompactEscalationAccounting {
	spent := state.CumulativeCorrectionLines
	if state.Recovery != nil {
		spent += state.Recovery.ConsumedCorrectionLines
	}
	if state.State == StateEscalated && state.ActualCorrectionLines == nil && state.ProposedCorrectionLines != nil &&
		*state.ProposedCorrectionLines+state.CumulativeCorrectionLines > state.CorrectionBudget {
		spent = state.CumulativeCorrectionLines + *state.ProposedCorrectionLines
	}
	remaining := state.CorrectionBudget - spent
	if remaining < 0 {
		remaining = 0
	}
	cause := ""
	if state.State == StateEscalated {
		switch {
		case spent > state.CorrectionBudget:
			cause = CompactEscalationCauseBudgetExceeded
		case state.OriginalCriteria != nil && !state.OriginalCriteria.Passed:
			cause = CompactEscalationCauseOriginalCriteriaFailed
		case state.CorrectionRegression != nil && !state.CorrectionRegression.Passed:
			cause = CompactEscalationCauseCorrectionRegressionFailed
		}
	}
	return CompactEscalationAccounting{Cause: cause, Spent: spent, Remaining: remaining, Total: state.CorrectionBudget}
}

// ---------------------------------------------------------------------------
// Atomic START binding

// Validate checks the structure of an atomic START binding.
func (binding CompactAtomicStartBinding) Validate() error {
	if err := validateLineageID(binding.LineageID); err != nil {
		return err
	}
	if !validSHA256(binding.WorktreeIdentity) {
		return errors.New("compact atomic START requires a canonical worktree identity") // refusal:by-design world-action: the binding is written by the product at START; a malformed binding needs a code fix, not a command
	}
	if !validSHA256(binding.TargetIdentity) {
		return errors.New("compact atomic START requires a canonical target identity") // refusal:by-design world-action: the binding is written by the product at START; a malformed binding needs a code fix, not a command
	}
	if !validSHA256(binding.PolicyHash) {
		return errors.New("compact atomic START requires a canonical policy hash") // refusal:by-design world-action: the binding is written by the product at START; a malformed binding needs a code fix, not a command
	}
	if binding.RequestContextHash != "" && !validSHA256(binding.RequestContextHash) {
		return errors.New("compact atomic START request context hash must be canonical") // refusal:by-design world-action: the binding is written by the product at START; a malformed binding needs a code fix, not a command
	}
	if binding.AgentEscalation != nil {
		if err := binding.AgentEscalation.Validate(); err != nil {
			return err
		}
	}
	if binding.LensSelectionReason != "" {
		if err := ValidateLensSelectionReason(binding.LensSelectionReason); err != nil {
			return err
		}
	}
	canonical, err := canonicalCompactAtomicStartSelector(binding.Selector)
	if err != nil {
		return err
	}
	if !equalCompactAtomicStartSelector(binding.Selector, canonical) {
		return errors.New("compact atomic START selector must be canonical") // refusal:by-design world-action: the binding is written by the product at START; a malformed binding needs a code fix, not a command
	}
	if binding.Tier != RiskLow && binding.Tier != RiskMedium && binding.Tier != RiskHigh {
		return errors.New("compact atomic START tier must be a native risk classification") // refusal:by-design world-action: the binding is written by the product at START; a malformed binding needs a code fix, not a command
	}
	seen := map[string]bool{}
	for _, lens := range binding.SelectedLenses {
		if strings.TrimSpace(lens) != lens || !isSupportedLens(lens) || seen[lens] {
			return errors.New("compact atomic START selected lenses must be canonical and unique") // refusal:by-design world-action: the binding is written by the product at START; a malformed binding needs a code fix, not a command
		}
		seen[lens] = true
	}
	if binding.OriginalChangedLines < 0 || binding.CorrectionBudget < 0 {
		return errors.New("compact atomic START changed lines and correction budget cannot be negative") // refusal:by-design world-action: the binding is written by the product at START; a malformed binding needs a code fix, not a command
	}
	if _, err := CompactExpectedBudget(binding.OriginalChangedLines, binding.CorrectionBudgetPolicy); err != nil {
		return errors.New("compact atomic START correction budget policy is unsupported") // refusal:by-design world-action: the binding is written by the product at START; a malformed binding needs a code fix, not a command
	}
	return nil
}

// canonicalCompactAtomicStartSelector returns the canonical form of a START
// selector.
func canonicalCompactAtomicStartSelector(target Target) (Target, error) {
	switch target.Kind {
	case TargetCurrentChanges, TargetBaseDiff, TargetBaseWorkspaceOverlay, TargetExactRevision, TargetFixDiff:
	default:
		return Target{}, fmt.Errorf("unsupported compact atomic START target kind %q", target.Kind) // refusal:by-design world-action: the selector is written by the product at START; an unknown kind needs a code fix, not a command
	}
	canonical := CanonicalTarget(target)
	projection, err := canonicalProjection(canonical.Projection)
	if err != nil {
		return Target{}, err
	}
	canonical.Projection = projection
	intended, err := canonicalPaths(canonical.IntendedUntracked)
	if err != nil {
		return Target{}, err
	}
	canonical.IntendedUntracked = intended
	ledger, err := canonicalStrings(canonical.LedgerIDs, "ledger id")
	if err != nil {
		return Target{}, err
	}
	canonical.LedgerIDs = ledger
	for _, value := range []string{target.BaseRef, target.Revision} {
		if strings.TrimSpace(value) != value || strings.ContainsRune(value, 0) {
			return Target{}, errors.New("compact atomic START selector values must be canonical") // refusal:by-design world-action: the selector is written by the product at START; a padded value needs a code fix, not a command
		}
	}
	return canonical, nil
}

func equalCompactAtomicStartSelector(left, right Target) bool {
	return left.Kind == right.Kind && left.Projection == right.Projection && left.BaseRef == right.BaseRef &&
		left.Revision == right.Revision && equalStrings(left.IntendedUntracked, right.IntendedUntracked) &&
		equalStrings(left.LedgerIDs, right.LedgerIDs)
}

// compactAtomicStartMismatch names the first field in which a requested START
// differs from the stored one, or returns empty.
func compactAtomicStartMismatch(existing, requested CompactAtomicStartBinding) string {
	switch {
	case existing.LineageID != requested.LineageID:
		return "lineage_id"
	case existing.WorktreeIdentity != requested.WorktreeIdentity:
		return "worktree_identity"
	case existing.TargetIdentity != requested.TargetIdentity:
		return "target_identity"
	case !equalCompactAtomicStartSelector(existing.Selector, requested.Selector):
		return "selector"
	case existing.PolicyHash != requested.PolicyHash:
		return "policy_hash"
	case existing.RequestContextHash != requested.RequestContextHash:
		return "request_context_hash"
	case !equalCompactAgentEscalation(existing.AgentEscalation, requested.AgentEscalation):
		return "agent_escalation"
	case existing.LensSelectionReason != requested.LensSelectionReason:
		return "lens_selection_reason"
	case existing.Tier != requested.Tier:
		return "tier"
	case !equalStrings(existing.SelectedLenses, requested.SelectedLenses):
		return "selected_lenses"
	case existing.OriginalChangedLines != requested.OriginalChangedLines:
		return "original_changed_lines"
	case existing.CorrectionBudget != requested.CorrectionBudget:
		return "correction_budget"
	case existing.CorrectionBudgetPolicy != requested.CorrectionBudgetPolicy:
		return "correction_budget_policy"
	}
	return ""
}

// mismatchState names the first field in which a stored binding disagrees
// with its authority, or returns empty. The worktree and the selector's refs
// are not part of the state.
func (binding CompactAtomicStartBinding) mismatchState(state CompactState) string {
	initial := state.InitialSnapshot
	switch {
	case binding.LineageID != state.LineageID:
		return "lineage_id"
	case binding.TargetIdentity != initial.Identity:
		return "target_identity"
	case binding.Selector.Kind != initial.Kind || binding.Selector.Projection != initial.Projection ||
		!equalStrings(binding.Selector.IntendedUntracked, initial.IntendedUntracked) ||
		!equalStrings(binding.Selector.LedgerIDs, initial.LedgerIDs):
		return "selector"
	case binding.PolicyHash != state.PolicyHash:
		return "policy_hash"
	case binding.RequestContextHash != state.RequestContextHash:
		return "request_context_hash"
	case !equalCompactAgentEscalation(binding.AgentEscalation, state.AgentEscalation):
		return "agent_escalation"
	case binding.LensSelectionReason != state.LensSelectionReason:
		return "lens_selection_reason"
	case binding.Tier != state.RiskLevel:
		return "tier"
	case !equalStrings(binding.SelectedLenses, state.SelectedLenses):
		return "selected_lenses"
	case binding.OriginalChangedLines != state.OriginalChangedLines:
		return "original_changed_lines"
	case binding.CorrectionBudget != state.CorrectionBudget:
		return "correction_budget"
	case binding.CorrectionBudgetPolicy != state.CorrectionBudgetPolicy:
		return "correction_budget_policy"
	}
	return ""
}

func equalCompactAtomicStartBinding(left, right *CompactAtomicStartBinding) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return compactAtomicStartMismatch(*left, *right) == ""
}

func csCloneStrings(values []string) []string {
	if values == nil {
		return nil
	}
	return append([]string{}, values...)
}

func cloneCompactAtomicStartBinding(binding CompactAtomicStartBinding) CompactAtomicStartBinding {
	clone := binding
	clone.Selector.IntendedUntracked = csCloneStrings(binding.Selector.IntendedUntracked)
	clone.Selector.LedgerIDs = csCloneStrings(binding.Selector.LedgerIDs)
	clone.SelectedLenses = csCloneStrings(binding.SelectedLenses)
	if binding.AgentEscalation != nil {
		escalation := *binding.AgentEscalation
		clone.AgentEscalation = &escalation
	}
	return clone
}

func cloneCompactAdmittedRoleResults(values []CompactAdmittedRoleResult) []CompactAdmittedRoleResult {
	if values == nil {
		return nil
	}
	clone := make([]CompactAdmittedRoleResult, len(values))
	for index, value := range values {
		clone[index] = value
		if value.Value != nil {
			clone[index].Value = append(json.RawMessage{}, value.Value...)
		}
	}
	return clone
}

// cloneCompactStateInitialAtomicStart copies a state so that its binding and
// admitted values no longer share memory with the original.
func cloneCompactStateInitialAtomicStart(state CompactState) CompactState {
	clone := state
	if state.InitialAtomicStart != nil {
		binding := cloneCompactAtomicStartBinding(*state.InitialAtomicStart)
		clone.InitialAtomicStart = &binding
	}
	clone.AdmittedRoleResults = cloneCompactAdmittedRoleResults(state.AdmittedRoleResults)
	return clone
}

// ---------------------------------------------------------------------------
// Equality and clones

func csEmptyIfNil(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

func csNormalizeSnapshotLists(snapshot Snapshot) Snapshot {
	snapshot.IntendedUntracked = csEmptyIfNil(snapshot.IntendedUntracked)
	snapshot.LedgerIDs = csEmptyIfNil(snapshot.LedgerIDs)
	snapshot.Paths = csEmptyIfNil(snapshot.Paths)
	return snapshot
}

// normalizeCompactState replaces nil lists with empty ones so equality does
// not depend on how a state was decoded.
func normalizeCompactState(state CompactState) CompactState {
	state.InitialSnapshot = csNormalizeSnapshotLists(state.InitialSnapshot)
	state.CurrentSnapshot = csNormalizeSnapshotLists(state.CurrentSnapshot)
	state.GenesisPaths = csEmptyIfNil(state.GenesisPaths)
	state.SelectedLenses = csEmptyIfNil(state.SelectedLenses)
	state.FixFindingIDs = csEmptyIfNil(state.FixFindingIDs)
	if state.AdmittedRoleResults == nil {
		state.AdmittedRoleResults = []CompactAdmittedRoleResult{}
	}
	if state.TargetedValidatorAttempts == nil {
		state.TargetedValidatorAttempts = []CompactTargetedValidatorAttempt{}
	}
	if state.UnachievableLensAttempts == nil {
		state.UnachievableLensAttempts = []CompactUnachievableLensAttempt{}
	}
	if state.ResultReopens == nil {
		state.ResultReopens = []CompactResultReopen{}
	}
	return state
}

func compactStateEqual(left, right CompactState) bool {
	return reflect.DeepEqual(normalizeCompactState(left), normalizeCompactState(right))
}

// cloneCompactStateValue deep-copies a state through its JSON encoding.
func cloneCompactStateValue(state CompactState) (CompactState, error) {
	payload, err := json.Marshal(state)
	if err != nil {
		return CompactState{}, err
	}
	var clone CompactState
	if err := json.Unmarshal(payload, &clone); err != nil {
		return CompactState{}, err
	}
	return clone, nil
}

// ---------------------------------------------------------------------------
// Finding locations

func csFindingLocationRefusal(location string, reason FindingLocationErrorReason) error {
	return &FindingLocationError{Location: location, Reason: reason}
}

// parseFindingLocationLine parses one positive line number.
func parseFindingLocationLine(value string) (int, FindingLocationErrorReason) {
	if value == "" {
		return 0, FindingLocationLineNotInteger
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return 0, FindingLocationLineNotInteger
		}
	}
	line, err := strconv.ParseUint(value, 10, strconv.IntSize-1)
	if err != nil {
		return 0, FindingLocationLineOverflowsInteger
	}
	if line == 0 {
		return 0, FindingLocationLineNotPositive
	}
	return int(line), ""
}

// parseFindingLocation splits a reviewer location into a repository-relative
// path and a positive line or ascending line range.
func parseFindingLocation(location string) (findingLocation, error) {
	separator := strings.LastIndex(location, ":")
	if separator <= 0 || separator == len(location)-1 {
		return findingLocation{}, csFindingLocationRefusal(location, FindingLocationExpectedPathAndLine)
	}
	path, suffix := location[:separator], location[separator+1:]
	dashes := strings.Count(suffix, "-")
	if strings.HasPrefix(suffix, "-") && dashes == 1 {
		return findingLocation{}, csFindingLocationRefusal(location, FindingLocationLineNotPositive)
	}
	if dashes > 1 {
		return findingLocation{}, csFindingLocationRefusal(location, FindingLocationLineNotInteger)
	}
	startText, endText, ranged := strings.Cut(suffix, "-")
	start, reason := parseFindingLocationLine(startText)
	if reason != "" {
		return findingLocation{}, csFindingLocationRefusal(location, reason)
	}
	end := start
	if ranged {
		end, reason = parseFindingLocationLine(endText)
		if reason != "" {
			return findingLocation{}, csFindingLocationRefusal(location, reason)
		}
	}
	if start > end {
		return findingLocation{}, csFindingLocationRefusal(location, FindingLocationRangeNotAscending)
	}
	if len(path) >= 3 && csASCIILetter(path[0]) && path[1] == ':' && path[2] == '/' {
		return findingLocation{}, csFindingLocationRefusal(location, FindingLocationPathNotRelative)
	}
	if _, err := normalizeLogicalPath(strings.ReplaceAll(path, ":", "/")); err != nil {
		return findingLocation{}, csFindingLocationRefusal(location, FindingLocationPathNotCanonical)
	}
	if normalized, err := normalizeLogicalPath(path); err != nil || normalized != path {
		return findingLocation{}, csFindingLocationRefusal(location, FindingLocationPathNotCanonical)
	}
	return findingLocation{Path: path, StartLine: start, EndLine: end}, nil
}

func csASCIILetter(value byte) bool {
	return (value >= 'a' && value <= 'z') || (value >= 'A' && value <= 'Z')
}

func findingLocationHasPositiveLines(finding findingLocation) bool {
	return finding.StartLine >= 1 && finding.EndLine >= 1
}
