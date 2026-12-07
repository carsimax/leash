package cli

import (
	"errors"
	"fmt"
	"path"
	"reflect"
	"sort"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// Negotiated STATUS schema identities. Production always emits the V9 alias;
// the older identities exist so Validate can still judge an older envelope.
const (
	ReviewIntegrationStatusSchemaV3 = "lsh.review-integration.status/v3"
	ReviewIntegrationStatusSchemaV4 = "lsh.review-integration.status/v4"
	ReviewIntegrationStatusSchemaV5 = "lsh.review-integration.status/v5"
	ReviewIntegrationStatusSchemaV6 = "lsh.review-integration.status/v6"
	ReviewIntegrationStatusSchemaV7 = "lsh.review-integration.status/v7"
	ReviewIntegrationStatusSchemaV8 = "lsh.review-integration.status/v8"
	ReviewIntegrationStatusSchemaV9 = "lsh.review-integration.status/v9"
	ReviewIntegrationStatusSchema   = ReviewIntegrationStatusSchemaV9

	ReviewIntegrationProjectionSchema = "lsh.review-integration.projection/v1"

	r2ContractSchemaBase = "https://lsh.dev/contracts/review-integration/"

	ReviewIntegrationStatusSchemaIDV3   = r2ContractSchemaBase + "v2/schemas/status.schema.json"
	ReviewIntegrationStatusSchemaIDV4   = r2ContractSchemaBase + "v2/schemas/status-v4.schema.json"
	ReviewIntegrationStatusSchemaIDV5   = r2ContractSchemaBase + "v2/schemas/status-v5.schema.json"
	ReviewIntegrationStatusSchemaIDV6   = r2ContractSchemaBase + "v2/schemas/status-v6.schema.json"
	ReviewIntegrationStatusSchemaIDV7   = r2ContractSchemaBase + "v2/schemas/status-v7.schema.json"
	ReviewIntegrationStatusSchemaIDV8   = r2ContractSchemaBase + "v2/schemas/status-v8.schema.json"
	ReviewIntegrationStatusSchemaIDV9   = r2ContractSchemaBase + "v2/schemas/status-v9.schema.json"
	ReviewIntegrationStatusSchemaID     = ReviewIntegrationStatusSchemaIDV9
	ReviewIntegrationProjectionSchemaID = r2ContractSchemaBase + "v1/schemas/projection.schema.json"
)

// r2StatusSchemaVersions maps every accepted STATUS schema to its version
// number, so version-dependent rules compare integers.
var r2StatusSchemaVersions = map[string]int{
	ReviewIntegrationStatusSchemaV3: 3, ReviewIntegrationStatusSchemaV4: 4, ReviewIntegrationStatusSchemaV5: 5,
	ReviewIntegrationStatusSchemaV6: 6, ReviewIntegrationStatusSchemaV7: 7, ReviewIntegrationStatusSchemaV8: 8,
	ReviewIntegrationStatusSchemaV9: 9,
}

// ReviewForecastHorizon says whether a forecast ends the route (terminal) or
// only names its next step (partial).
type ReviewForecastHorizon string

const (
	ForecastHorizonPartial  ReviewForecastHorizon = "partial"
	ForecastHorizonTerminal ReviewForecastHorizon = "terminal"
)

type ReviewForecast struct {
	Horizon ReviewForecastHorizon `json:"horizon"`
	Steps   []ReviewForecastItem  `json:"steps"`
}

type ReviewForecastItem struct {
	Step        int    `json:"step"`
	Kind        string `json:"kind"`
	ReasonCode  string `json:"reason_code"`
	Description string `json:"description"`
}

type ReviewTargetStatusAuthority struct {
	Version    reviewtransaction.AuthorityVersion `json:"version"`
	LineageID  string                             `json:"lineage_id"`
	State      reviewtransaction.State            `json:"state"`
	Generation int                                `json:"generation"`
	Revision   string                             `json:"revision"`
	// CapturePhaseRevision is carried in memory only; the envelope never
	// publishes it.
	CapturePhaseRevision string `json:"-"`
}

type ReviewTargetStatusFrozen struct {
	Tier                      reviewtransaction.RiskLevel `json:"tier"`
	OriginalChangedLines      int                         `json:"original_changed_lines"`
	CorrectionBudget          int                         `json:"correction_budget"`
	ChangedPathManifestSHA256 string                      `json:"changed_path_manifest_sha256,omitempty"`
}

type ReviewTargetStatusProjection struct {
	Schema                  string                       `json:"schema"`
	Kind                    reviewtransaction.TargetKind `json:"kind"`
	Projection              reviewtransaction.Projection `json:"projection"`
	BaseTree                string                       `json:"base_tree"`
	InitialReviewTree       string                       `json:"initial_review_tree"`
	CurrentCandidateTree    string                       `json:"current_candidate_tree"`
	PathsDigest             string                       `json:"paths_digest"`
	Paths                   []string                     `json:"paths"`
	IntendedUntracked       []string                     `json:"intended_untracked"`
	IntendedUntrackedProof  string                       `json:"intended_untracked_proof"`
	InitialSnapshotIdentity string                       `json:"initial_snapshot_identity"`
	CurrentSnapshotIdentity string                       `json:"current_snapshot_identity"`
}

// ReviewRepositoryContextReference names the opaque repository context
// published beside an active authority (STATUS and START).
type ReviewRepositoryContextReference struct {
	Capability     string `json:"capability"`
	Handle         string `json:"handle"`
	Revision       string `json:"revision"`
	TargetIdentity string `json:"target_identity"`
}

type ReviewActionBinding struct {
	LineageID      string `json:"lineage_id"`
	Revision       string `json:"revision"`
	TargetIdentity string `json:"target_identity"`
}

type ReviewEligibleAction struct {
	Action         string                                `json:"action"`
	ReasonCode     string                                `json:"reason_code"`
	RequiredInputs []string                              `json:"required_inputs"`
	Disposition    reviewtransaction.RecoveryDisposition `json:"disposition,omitempty"`
	Binding        *ReviewActionBinding                  `json:"binding,omitempty"`
}

type ReviewForbiddenAction struct {
	Action     string `json:"action"`
	ReasonCode string `json:"reason_code"`
}

type ReviewActionEligibility struct {
	AllowedActions   []ReviewEligibleAction  `json:"allowed_actions"`
	ForbiddenActions []ReviewForbiddenAction `json:"forbidden_actions"`
}

// reviewStatusCompactAuthority carries the compact budget facts the facade
// read beside the native status.
type reviewStatusCompactAuthority struct {
	OriginalChangedLines   int
	CorrectionBudget       int
	CorrectionBudgetPolicy string
}

// ReviewTargetStatusResult is the negotiated STATUS envelope.
type ReviewTargetStatusResult struct {
	Schema                     string                                       `json:"schema"`
	Contract                   string                                       `json:"contract"`
	Operation                  string                                       `json:"operation"`
	Applicability              reviewtransaction.TargetApplicability        `json:"applicability"`
	Authority                  *ReviewTargetStatusAuthority                 `json:"authority,omitempty"`
	Action                     reviewtransaction.TargetStatusAction         `json:"action"`
	ActionDisposition          reviewtransaction.RecoveryDisposition        `json:"action_disposition,omitempty"`
	Replayability              reviewtransaction.Replayability              `json:"replayability"`
	Frozen                     *ReviewTargetStatusFrozen                    `json:"frozen,omitempty"`
	TargetIdentity             string                                       `json:"target_identity"`
	AuthorityTargetIdentity    string                                       `json:"authority_target_identity,omitempty"`
	Projection                 ReviewTargetStatusProjection                 `json:"projection"`
	EligibleUntrackedInventory string                                       `json:"eligible_untracked_inventory,omitempty"`
	Repair                     reviewtransaction.AuthorityRepairAssessment  `json:"repair"`
	Disposition                *ReviewRepairDispositionProviderInputs       `json:"disposition,omitempty"`
	Candidates                 []string                                     `json:"candidates"`
	Eligibility                *ReviewActionEligibility                     `json:"eligibility,omitempty"`
	Forecast                   *ReviewForecast                              `json:"forecast,omitempty"`
	NextTransition             *ReviewNextTransition                        `json:"next_transition,omitempty"`
	Escalation                 *reviewtransaction.CompactEscalationEvidence `json:"escalation,omitempty"`
	RepositoryContext          *ReviewRepositoryContextReference            `json:"repository_context,omitempty"`
	ValidationRequest          *reviewtransaction.TargetedValidationRequest `json:"validation_request,omitempty"`
	NonBlockingFindings        *reviewtransaction.NonBlockingFindingSet     `json:"non_blocking_findings,omitempty"`

	decision                         reviewtransaction.TargetStatusDecision
	intendedUntracked                reviewIntendedUntrackedScope
	repositoryRoot                   string
	rddMode                          reviewtransaction.RDDModeStatus
	rddModeResolved                  bool
	committedRangeBaseRef            string
	startOptions                     reviewStartPreflightOptions
	passiveDeltaAfterAcknowledgement bool
	acknowledgedBoundaryReachesHead  bool
}

// ---------------------------------------------------------------------------
// Builder

// newReviewTargetStatusResultForContract projects the native status. The
// schema is always the current alias; the contract argument is only copied.
func newReviewTargetStatusResultForContract(native reviewtransaction.TargetStatusResult, contract string) ReviewTargetStatusResult {
	result := ReviewTargetStatusResult{
		Schema: ReviewIntegrationStatusSchema, Contract: contract, Operation: "review.status",
		Applicability: native.Applicability, Action: native.Action, ActionDisposition: native.ActionDisposition,
		Replayability: native.Replayability, TargetIdentity: native.TargetIdentity,
		Projection: r2StatusProjection(native.Projection), Repair: reviewtransaction.UnsupportedAuthorityRepairAssessment(),
		Candidates: append([]string{}, native.CandidateLineageIDs...), Escalation: native.Escalation,
		decision: native.Decision,
	}
	if native.AuthorityTargetIdentity != "" && native.AuthorityTargetIdentity != native.TargetIdentity {
		result.AuthorityTargetIdentity = native.AuthorityTargetIdentity
	}
	if native.Applicability == reviewtransaction.TargetApplicabilityCurrent && native.AuthorityVersion == reviewtransaction.AuthorityVersionCompact {
		result.Authority = &ReviewTargetStatusAuthority{
			Version: native.AuthorityVersion, LineageID: native.LineageID, State: native.State,
			Generation: native.Generation, Revision: native.Revision,
		}
		budget := native.CorrectionBudget
		if budget == 0 {
			budget = r2HalfRoundedUp(native.OriginalChangedLines)
		}
		result.Frozen = &ReviewTargetStatusFrozen{
			Tier: native.Tier, OriginalChangedLines: native.OriginalChangedLines, CorrectionBudget: budget,
		}
	}
	return result
}

func r2StatusProjection(native reviewtransaction.TargetProjectionStatus) ReviewTargetStatusProjection {
	projection := native.Projection
	if projection == "" {
		projection = reviewtransaction.ProjectionWorkspace
	}
	return ReviewTargetStatusProjection{
		Schema: ReviewIntegrationProjectionSchema, Kind: native.Kind, Projection: projection,
		BaseTree: native.BaseTree, InitialReviewTree: native.InitialReviewTree, CurrentCandidateTree: native.CurrentCandidateTree,
		PathsDigest: native.PathsDigest, Paths: append([]string{}, native.Paths...),
		IntendedUntracked: append([]string{}, native.IntendedUntracked...), IntendedUntrackedProof: native.IntendedUntrackedProof,
		InitialSnapshotIdentity: native.InitialSnapshotIdentity, CurrentSnapshotIdentity: native.CurrentSnapshotIdentity,
	}
}

// r2HalfRoundedUp is the legacy correction budget formula: half the original
// changed lines, rounded up.
func r2HalfRoundedUp(lines int) int {
	return lines/2 + lines%2
}

// reviewAuthorityTargetIdentity is the identity the authority froze, which is
// the live target unless the envelope publishes a different one.
func reviewAuthorityTargetIdentity(status ReviewTargetStatusResult) string {
	if status.AuthorityTargetIdentity != "" {
		return status.AuthorityTargetIdentity
	}
	return status.TargetIdentity
}

// ---------------------------------------------------------------------------
// Action eligibility

// r2ManagedActions is the closed list of actions eligibility classifies, in
// publication order.
var r2ManagedActions = []string{
	"review.abandon", "review.invalidate", "review.quarantine-legacy", "review.reclaim", "review.reconcile-authority",
	"review.reconcile-authority-batch", "review.recover", "review.repair", "review.start", "review.validate",
}

func r2RecoverRequiredInputs() []string {
	return []string{"predecessor_lineage", "expected_predecessor_revision", "successor_lineage", "disposition"}
}

func (status ReviewTargetStatusResult) r2RDDDisabled() bool {
	return status.rddModeResolved && !status.rddMode.Enabled()
}

func (status ReviewTargetStatusResult) r2FreshStart() bool {
	return status.Applicability == reviewtransaction.TargetApplicabilityUnrelated && status.Action == reviewtransaction.TargetStatusActionStart
}

func newReviewActionEligibility(status ReviewTargetStatusResult) *ReviewActionEligibility {
	allowed := r2AllowedAction(status)
	reason := r2ForbiddenReason(status)
	eligibility := &ReviewActionEligibility{AllowedActions: []ReviewEligibleAction{allowed}, ForbiddenActions: []ReviewForbiddenAction{}}
	for _, action := range r2ManagedActions {
		if action == allowed.Action {
			continue
		}
		eligibility.ForbiddenActions = append(eligibility.ForbiddenActions, ReviewForbiddenAction{Action: action, ReasonCode: reason})
	}
	return eligibility
}

func r2AllowedAction(status ReviewTargetStatusResult) ReviewEligibleAction {
	stop := func(reason string) ReviewEligibleAction {
		return ReviewEligibleAction{Action: "stop", ReasonCode: reason, RequiredInputs: []string{}}
	}
	switch status.Action {
	case reviewtransaction.TargetStatusActionStart:
		if status.r2RDDDisabled() {
			return stop("forbidden_rdd_disabled")
		}
		return ReviewEligibleAction{Action: "review.start", ReasonCode: "eligible_current_target", RequiredInputs: []string{}}
	case reviewtransaction.TargetStatusActionRecover:
		reason := "eligible_recovery"
		if status.ActionDisposition == reviewtransaction.RecoveryEscalated {
			reason = "eligible_recovery_escalated"
		}
		allowed := ReviewEligibleAction{Action: "review.recover", ReasonCode: reason, RequiredInputs: r2RecoverRequiredInputs(), Disposition: status.ActionDisposition}
		if status.Authority != nil {
			allowed.Binding = &ReviewActionBinding{LineageID: status.Authority.LineageID, Revision: status.Authority.Revision, TargetIdentity: status.TargetIdentity}
		}
		return allowed
	case reviewtransaction.TargetStatusActionValidate:
		return stop("forbidden_required_inputs_unavailable")
	default:
		return stop("forbidden_manual_intervention_required")
	}
}

// r2ForbiddenReason is the decision table for the one reason every forbidden
// action shares; the first matching row wins.
func r2ForbiddenReason(status ReviewTargetStatusResult) string {
	authorityState := reviewtransaction.State("")
	if status.Authority != nil {
		authorityState = status.Authority.State
	}
	stopping := status.Action == reviewtransaction.TargetStatusActionStop
	switch {
	case status.Applicability == reviewtransaction.TargetApplicabilityAmbiguous:
		return "forbidden_ambiguous_authority"
	case status.Applicability == reviewtransaction.TargetApplicabilityCorrupted:
		return "forbidden_corrupted_authority"
	case status.Applicability == reviewtransaction.TargetApplicabilityUnrelated:
		return "forbidden_unrelated_target"
	case stopping && authorityState == reviewtransaction.StateEscalated:
		return "forbidden_terminal_escalated_authority"
	case stopping && authorityState == reviewtransaction.StateCorrectionRequired:
		return "forbidden_unchanged_escalated_candidate"
	case status.Applicability == reviewtransaction.TargetApplicabilityCurrent && status.Action == reviewtransaction.TargetStatusActionStart && status.r2RDDDisabled():
		return "forbidden_rdd_disabled"
	case status.Action == reviewtransaction.TargetStatusActionValidate:
		return "forbidden_required_inputs_unavailable"
	default:
		return "forbidden_not_selected_by_native_status"
	}
}

func (eligibility ReviewActionEligibility) Validate(status ReviewTargetStatusResult) error {
	if eligibility.AllowedActions == nil || eligibility.ForbiddenActions == nil {
		return errors.New("review action eligibility is incomplete")
	}
	if len(eligibility.AllowedActions) != 1 {
		return errors.New("review action eligibility has an invalid allowed action")
	}
	allowed := eligibility.AllowedActions[0]
	if strings.TrimSpace(allowed.Action) == "" || strings.TrimSpace(allowed.ReasonCode) == "" || allowed.RequiredInputs == nil {
		return errors.New("review action eligibility has an invalid allowed action")
	}
	if status.r2FreshStart() && !status.r2RDDDisabled() && allowed.Action != "review.start" {
		return errors.New("fresh target eligibility does not allow START")
	}
	if status.r2RDDDisabled() && allowed.Action == "review.start" {
		// refusal:by-design world-action: eligibility is derived from native status by this producer; only corrected producer code can stop START in disabled mode
		return errors.New("disabled fresh target eligibility does not stop START")
	}
	if allowed.Action != "review.recover" && (allowed.Disposition != "" || allowed.Binding != nil) {
		return errors.New("only provider recovery eligibility may contain a binding or disposition")
	}
	if allowed.Action == "review.recover" {
		if status.Authority == nil || allowed.Binding == nil || allowed.Disposition != status.ActionDisposition ||
			*allowed.Binding != (ReviewActionBinding{LineageID: status.Authority.LineageID, Revision: status.Authority.Revision, TargetIdentity: status.TargetIdentity}) {
			return errors.New("recovery eligibility lacks a current native binding")
		}
	}
	managed := map[string]bool{}
	for _, action := range r2ManagedActions {
		managed[action] = true
	}
	classified := map[string]bool{}
	if managed[allowed.Action] {
		classified[allowed.Action] = true
	}
	for _, forbidden := range eligibility.ForbiddenActions {
		if !managed[forbidden.Action] || classified[forbidden.Action] || strings.TrimSpace(forbidden.ReasonCode) == "" {
			return errors.New("review action eligibility has overlapping or invalid actions")
		}
		classified[forbidden.Action] = true
	}
	if len(classified) != len(r2ManagedActions) {
		return errors.New("review action eligibility does not classify every managed action")
	}
	return nil
}

// ---------------------------------------------------------------------------
// STATUS validation

// validateWithCompactAuthority is Validate; the compact authority the facade
// read is not consulted (pinned as-is).
func (result ReviewTargetStatusResult) validateWithCompactAuthority(_ *reviewStatusCompactAuthority) error {
	return result.Validate()
}

// Validate decides whether the envelope, and the next transition inside it,
// is publishable. The first failing check is returned.
func (result ReviewTargetStatusResult) Validate() error {
	checks := []func() error{
		result.r2ValidateIdentity,
		result.r2ValidateProjection,
		result.r2ValidateApplicability,
		result.r2ValidateActionDisposition,
		result.r2ValidateFrozen,
		result.r2ValidateEscalation,
		result.r2ValidateValidationRequest,
		result.r2ValidateForecast,
		result.r2ValidateNextTransition,
		result.r2ValidateRepositoryContext,
		result.r2ValidateEligibility,
	}
	for _, check := range checks {
		if err := check(); err != nil {
			return err
		}
	}
	return nil
}

func (result ReviewTargetStatusResult) r2Version() int {
	return r2StatusSchemaVersions[result.Schema]
}

func (result ReviewTargetStatusResult) r2ValidateIdentity() error {
	if result.r2Version() == 0 || result.Contract != ReviewIntegrationContractV2 || result.Operation != "review.status" {
		return errors.New("invalid negotiated review status identity")
	}
	if !validReviewCapabilitySHA256(result.TargetIdentity) || result.Candidates == nil {
		return errors.New("invalid negotiated review target identity")
	}
	return nil
}

func (result ReviewTargetStatusResult) r2ValidateProjection() error {
	projection := result.Projection
	if projection.Schema != ReviewIntegrationProjectionSchema ||
		projection.Paths == nil || projection.IntendedUntracked == nil {
		return errors.New("restart projection is incomplete")
	}
	for _, identity := range []string{projection.PathsDigest, projection.IntendedUntrackedProof, projection.InitialSnapshotIdentity, projection.CurrentSnapshotIdentity} {
		if !validReviewCapabilitySHA256(identity) {
			return errors.New("restart projection contains an invalid content identity")
		}
	}
	for _, tree := range []string{projection.BaseTree, projection.InitialReviewTree, projection.CurrentCandidateTree} {
		if !validReviewGitTree(tree) {
			return errors.New("restart projection contains an invalid Git tree")
		}
	}
	for _, list := range [][]string{projection.Paths, projection.IntendedUntracked} {
		for _, candidate := range list {
			if !r2RepositoryRelativePath(candidate) {
				return fmt.Errorf("restart projection path %q is not repository-relative", candidate)
			}
		}
	}
	if projection.Projection != reviewtransaction.ProjectionWorkspace && projection.Projection != reviewtransaction.ProjectionStaged {
		return errors.New("restart projection kind is invalid")
	}
	for _, list := range [][]string{projection.Paths, projection.IntendedUntracked} {
		if !reflect.DeepEqual(sortedReviewStatusStrings(list), list) {
			return errors.New("restart projection paths are not canonical")
		}
	}
	if result.TargetIdentity != projection.CurrentSnapshotIdentity {
		return errors.New("negotiated review target identity differs from its current projection")
	}
	return nil
}

// r2RepositoryRelativePath accepts clean, relative, slash-separated paths with
// no parent step, backslash or drive prefix.
func r2RepositoryRelativePath(candidate string) bool {
	if candidate == "" || strings.HasPrefix(candidate, "/") || strings.Contains(candidate, `\`) || path.Clean(candidate) != candidate {
		return false
	}
	if len(candidate) >= 2 && candidate[1] == ':' {
		return false
	}
	for _, segment := range strings.Split(candidate, "/") {
		if segment == ".." {
			return false
		}
	}
	return true
}

// sortedReviewStatusStrings returns a bytewise-sorted copy that keeps
// duplicates.
func sortedReviewStatusStrings(values []string) []string {
	sorted := append([]string{}, values...)
	sort.Strings(sorted)
	return sorted
}

func (result ReviewTargetStatusResult) r2ValidateApplicability() error {
	switch result.Applicability {
	case reviewtransaction.TargetApplicabilityUnrelated:
		switch result.Action {
		case reviewtransaction.TargetStatusActionStart, reviewtransaction.TargetStatusActionStop,
			reviewtransaction.TargetStatusActionCollect, reviewtransaction.TargetStatusActionExecute:
		default:
			return errors.New("unrelated target status is inconsistent")
		}
		if result.Authority != nil {
			return errors.New("unrelated target status is inconsistent")
		}
	case reviewtransaction.TargetApplicabilityAmbiguous:
		if (result.Action != reviewtransaction.TargetStatusActionSelectLineage && result.Action != reviewtransaction.TargetStatusActionCollect) ||
			len(result.Candidates) < 2 {
			return errors.New("ambiguous target status is inconsistent")
		}
	case reviewtransaction.TargetApplicabilityCorrupted:
		switch result.Action {
		case reviewtransaction.TargetStatusActionRepairAuthority, reviewtransaction.TargetStatusActionStop,
			reviewtransaction.TargetStatusActionCollect, reviewtransaction.TargetStatusActionExecute:
		default:
			return errors.New("corrupted target status is inconsistent")
		}
	case reviewtransaction.TargetApplicabilityCurrent:
		authority := result.Authority
		if authority == nil || strings.TrimSpace(string(authority.Version)) == "" || strings.TrimSpace(authority.LineageID) == "" ||
			authority.Generation < 1 || !validReviewCapabilitySHA256(authority.Revision) || len(result.Candidates) != 0 {
			return errors.New("current-target status authority is incomplete")
		}
	default:
		return errors.New("unsupported target applicability")
	}
	return nil
}

func (result ReviewTargetStatusResult) r2ValidateActionDisposition() error {
	switch result.Replayability {
	case reviewtransaction.ReplayabilityNotReplayable, reviewtransaction.ReplayabilityExactReplaySafe,
		reviewtransaction.ReplayabilityStatusRequired, reviewtransaction.ReplayabilityManualActionRequired:
	default:
		return errors.New("unsupported review status replayability")
	}
	if result.ActionDisposition != "" {
		switch result.ActionDisposition {
		case reviewtransaction.RecoveryScopeChanged, reviewtransaction.RecoveryInvalidated, reviewtransaction.RecoveryEscalated:
		default:
			return errors.New("unsupported review status recovery disposition")
		}
		if !r2RecoverAction(result) {
			return errors.New("only recover status may carry a recovery disposition")
		}
	}
	if result.Action == reviewtransaction.TargetStatusActionRecover && result.ActionDisposition == "" {
		return errors.New("recover status requires the recovery disposition recovery accepts")
	}
	if strings.TrimSpace(string(result.Action)) == "" {
		return errors.New("negotiated review status requires exactly one action")
	}
	return nil
}

// r2RecoverAction reports a recover status, including one whose root action
// was rewritten to the mandated recovery execution.
func r2RecoverAction(result ReviewTargetStatusResult) bool {
	if result.Action == reviewtransaction.TargetStatusActionRecover {
		return true
	}
	transition := result.NextTransition
	return transition != nil && transition.Execute != nil && transition.Execute.Operation == "review.recover"
}

func (result ReviewTargetStatusResult) r2ValidateFrozen() error {
	if result.Applicability != reviewtransaction.TargetApplicabilityCurrent || result.Authority == nil {
		return nil
	}
	frozen := result.Frozen
	if frozen == nil || (result.AuthorityTargetIdentity != "" && !validReviewCapabilitySHA256(result.AuthorityTargetIdentity)) {
		return errors.New("compact current-target status requires frozen inputs")
	}
	switch frozen.Tier {
	case reviewtransaction.RiskLow, reviewtransaction.RiskMedium, reviewtransaction.RiskHigh:
	default:
		return errors.New("current-target frozen tier is invalid")
	}
	if !reviewContractCorrectionBudgetValid(frozen.OriginalChangedLines, frozen.CorrectionBudget) {
		return errors.New("current-target frozen budget is invalid")
	}
	if result.Authority.Version != reviewtransaction.AuthorityVersionCompact {
		return errors.New("current-target authority version is unsupported")
	}
	return nil
}

func (result ReviewTargetStatusResult) r2CompactEscalated() bool {
	return result.Applicability == reviewtransaction.TargetApplicabilityCurrent && result.Authority != nil &&
		result.Authority.Version == reviewtransaction.AuthorityVersionCompact && result.Authority.State == reviewtransaction.StateEscalated
}

func (result ReviewTargetStatusResult) r2ValidateEscalation() error {
	if result.r2Version() < 7 {
		if result.Escalation != nil {
			// refusal:by-design world-action: an older envelope cannot carry escalation evidence; only producer code that emits status v7 or later can publish it
			return errors.New("status escalation requires review status schema v7")
		}
		return nil
	}
	if (result.Escalation != nil) != result.r2CompactEscalated() {
		// refusal:by-design world-action: escalation evidence is copied from native authority by this producer; only corrected producer code can align it
		return errors.New("status escalation must match escalated authority")
	}
	return nil
}

func (result ReviewTargetStatusResult) r2ValidateValidationRequest() error {
	if result.ValidationRequest == nil {
		return nil
	}
	if result.NextTransition == nil {
		// refusal:by-design world-action: the validation request is provider-built from frozen authority; only corrected producer code can publish a valid one
		return errors.New("negotiated status validation request is invalid")
	}
	transition := result.NextTransition
	collectsElse := transition.Kind == reviewNextTransitionCollect && reviewTransitionValidationRequest(transition) == nil
	if !reviewValidationRequestCopiesAgree(reviewTransitionValidationRequest(transition), result.ValidationRequest, collectsElse) {
		return errors.New("negotiated status validation request copies differ")
	}
	if reviewtransaction.ValidateTargetedValidationRequest(*result.ValidationRequest) != nil {
		// refusal:by-design world-action: the validation request is provider-built from frozen authority; only corrected producer code can publish a valid one
		return errors.New("negotiated status validation request is invalid")
	}
	return nil
}

// reviewValidationRequestCopiesAgree compares the request a transition
// carries with the envelope's copy. A transition that collects something else
// may leave its copy out.
func reviewValidationRequestCopiesAgree(transition, status *reviewtransaction.TargetedValidationRequest, collectsElse bool) bool {
	if transition == nil {
		return status == nil || collectsElse
	}
	return status != nil && reflect.DeepEqual(*transition, *status)
}

// reviewTransitionValidationRequest returns the validation request of a
// single-input collect, and nil otherwise.
func reviewTransitionValidationRequest(transition *ReviewNextTransition) *reviewtransaction.TargetedValidationRequest {
	if transition == nil || transition.Collect == nil || len(transition.Collect.Inputs) != 1 {
		return nil
	}
	return transition.Collect.Inputs[0].ValidationRequest
}

func (result ReviewTargetStatusResult) r2ValidateForecast() error {
	forecast := result.Forecast
	if forecast == nil {
		return nil
	}
	transition := result.NextTransition
	if transition == nil {
		// refusal:by-design world-action: the forecast is derived from the next transition by this producer; only corrected producer code can pair them
		return errors.New("forecast without next_transition is invalid")
	}
	if forecast.Horizon != ForecastHorizonPartial && forecast.Horizon != ForecastHorizonTerminal {
		// refusal:by-design world-action: the forecast horizon is a closed producer vocabulary; only corrected producer code can emit another one
		return fmt.Errorf("invalid forecast horizon %q", forecast.Horizon)
	}
	if len(forecast.Steps) != 1 {
		// refusal:by-design world-action: the forecast is derived from the next transition by this producer; only corrected producer code can shape it
		return errors.New("forecast must contain exactly one step")
	}
	step := forecast.Steps[0]
	if step.Step != 1 {
		// refusal:by-design world-action: the forecast is derived from the next transition by this producer; only corrected producer code can number it
		return fmt.Errorf("forecast step must be 1, got %d", step.Step)
	}
	if !r2TransitionKind(step.Kind) {
		// refusal:by-design world-action: forecast kinds are the closed transition kinds; only corrected producer code can emit another one
		return fmt.Errorf("forecast step 1 has invalid kind %q", step.Kind)
	}
	if strings.TrimSpace(step.ReasonCode) == "" {
		// refusal:by-design world-action: the forecast is derived from the next transition by this producer; only corrected producer code can name its reason
		return errors.New("forecast step 1 has empty reason_code")
	}
	if strings.TrimSpace(step.Description) == "" {
		// refusal:by-design world-action: the forecast is derived from the next transition by this producer; only corrected producer code can describe it
		return errors.New("forecast step 1 has empty description")
	}
	if step.Kind != transition.Kind || step.ReasonCode != transition.ReasonCode {
		// refusal:by-design world-action: the forecast is derived from the next transition by this producer; only corrected producer code can align them
		return fmt.Errorf("forecast head (%s/%s) diverges from next_transition (%s/%s)", step.Kind, step.ReasonCode, transition.Kind, transition.ReasonCode)
	}
	if transition.Kind == reviewNextTransitionStop && forecast.Horizon != ForecastHorizonTerminal {
		// refusal:by-design world-action: the forecast is derived from the next transition by this producer; only corrected producer code can end a stop route
		return errors.New("stop transition requires a terminal forecast")
	}
	return nil
}

func r2TransitionKind(kind string) bool {
	return kind == reviewNextTransitionStop || kind == reviewNextTransitionCollect || kind == reviewNextTransitionExecute
}

func (result ReviewTargetStatusResult) r2ValidateNextTransition() error {
	transition := result.NextTransition
	if transition == nil {
		return nil
	}
	if err := transition.Validate(); err != nil {
		return err
	}
	if err := r2ValidateStopContinuation(*transition); err != nil {
		return err
	}
	if err := result.r2ValidateCollectVersions(); err != nil {
		return err
	}
	return result.validateNextTransitionTargets()
}

// r2ContinuationStops are the only stops that may carry a continuation.
var r2ContinuationStops = map[string]bool{
	"managed_assets_outdated":         true,
	reviewCorrectionContextBudgetCode: true,
	"correction_request_unavailable":  true,
}

func r2ValidateStopContinuation(transition ReviewNextTransition) error {
	if transition.Kind == reviewNextTransitionStop && transition.ReasonCode == "managed_assets_outdated" {
		return validateManagedAssetsContinuation(transition.Continuation)
	}
	if transition.Continuation == nil {
		return nil
	}
	if transition.Kind != reviewNextTransitionStop || !r2ContinuationStops[transition.ReasonCode] {
		// refusal:by-design world-action: a continuation belongs to one producer-chosen stop; only corrected producer code can attach it elsewhere
		return errors.New("next_transition.continuation is valid only on a managed_assets_outdated, correction_context_budget_exceeded or correction_request_unavailable stop")
	}
	return validateCorrectionReleaseContinuation(transition.Continuation)
}

func (result ReviewTargetStatusResult) r2ValidateRepositoryContext() error {
	reference := result.RepositoryContext
	if reference == nil {
		return nil
	}
	authority := result.Authority
	valid := authority != nil && result.Applicability == reviewtransaction.TargetApplicabilityCurrent &&
		reference.Capability == reviewtransaction.ReviewRepositoryContextCapability &&
		reviewtransaction.ValidateReviewRepositoryContextHandle(reference.Handle) == nil &&
		validReviewCapabilitySHA256(reference.Revision) && validReviewCapabilitySHA256(reference.TargetIdentity)
	if valid && authority.CapturePhaseRevision != "" && reference.Revision != authority.CapturePhaseRevision {
		valid = false
	}
	// A pending validation binds the context to the correction target; a
	// reviewing authority binds it to a frozen target. A correction awaiting its
	// plan binds it to the correction candidate, which STATUS does not publish,
	// so only its handle and revision are checked there.
	switch {
	case !valid:
	case result.ValidationRequest != nil:
		valid = reference.TargetIdentity == result.ValidationRequest.CorrectionTargetIdentity
	case authority.State == reviewtransaction.StateReviewing:
		valid = result.r2AuthorityTargets()[reference.TargetIdentity]
	}
	if valid && result.NextTransition != nil && result.NextTransition.Collect != nil {
		for _, input := range result.NextTransition.Collect.Inputs {
			if input.Submission == nil || input.Submission.OperationToken != "capture-correction-plan" {
				continue
			}
			if handle, err := input.submissionRepositoryContext(); err == nil && handle != reference.Handle {
				valid = false
			}
		}
	}
	if !valid {
		// refusal:by-design world-action: the repository context is derived from the active authority by this producer; only corrected producer code can bind it
		return errors.New("negotiated STATUS repository context is invalid")
	}
	return nil
}

func (result ReviewTargetStatusResult) r2ValidateEligibility() error {
	if result.Eligibility == nil {
		return nil
	}
	return result.Eligibility.Validate(result)
}

// ---------------------------------------------------------------------------
// Version-dependent collect rules

func (result ReviewTargetStatusResult) r2ValidateCollectVersions() error {
	transition := result.NextTransition
	if transition.Kind != reviewNextTransitionCollect || transition.Collect == nil {
		return nil
	}
	version := result.r2Version()
	for _, input := range transition.Collect.Inputs {
		if input.Submission != nil && version < 4 {
			// refusal:by-design world-action: submission descriptors are published from status v4 on; only producer code that emits a newer schema can carry them
			return errors.New("status submission descriptors require review status schema v4")
		}
		if input.Schema != reviewIntendedUntrackedSelectionSchema {
			continue
		}
		if err := result.r2ValidateIntendedUntrackedInput(input, version); err != nil {
			return err
		}
	}
	return nil
}

func (result ReviewTargetStatusResult) r2ValidateIntendedUntrackedInput(input ReviewTransitionInput, version int) error {
	switch {
	case version == 5 && input.Submission != nil:
		// refusal:by-design world-action: status v5 publishes intended-untracked selection without a descriptor; only corrected producer code can emit one
		return errors.New("status v5 intended-untracked selection cannot carry a submission descriptor")
	case input.Submission == nil:
		return nil
	}
	lineage, selector, valid := reviewIntendedUntrackedSubmissionSelectors(input.Submission.ArgumentTokens)
	if lineage != "" && (version < 9 || result.Authority == nil || lineage != result.Authority.LineageID) {
		// refusal:by-design world-action: only a status v9 descriptor may bind the authority lineage; only corrected producer code can emit another binding
		return errors.New("intended-untracked submission lineage does not match the authority")
	}
	if version < 9 {
		return nil
	}
	canonical := reviewIntendedUntrackedSelectorTokens(result.Projection.Kind, result.Projection.BaseTree)
	if input.Submission.OperationToken != "status" || !valid || strings.Join(selector, "\x00") != strings.Join(canonical, "\x00") {
		// refusal:by-design world-action: the intended-untracked descriptor is rendered from the selected target by this producer; only corrected producer code can align it
		return errors.New("intended-untracked submission selector does not match the selected target")
	}
	return nil
}

// ---------------------------------------------------------------------------
// Transition agreement with the target

// validateNextTransitionTargets checks that the next transition routes the
// target this envelope describes.
func (result ReviewTargetStatusResult) validateNextTransitionTargets() error {
	transition := result.NextTransition
	if transition == nil {
		return nil
	}
	if result.Applicability == reviewtransaction.TargetApplicabilityUnrelated && result.Authority == nil {
		if result.Action == reviewtransaction.TargetStatusActionStop {
			return result.r2ValidateConsumedStop()
		}
		return result.r2ValidateFreshTransition()
	}
	if err := r2ValidateNormalizedSelector(transition); err != nil {
		return err
	}
	switch transition.Kind {
	case reviewNextTransitionExecute:
		return result.r2ValidateExecutionTarget(*transition.Execute)
	case reviewNextTransitionCollect:
		for _, input := range transition.Collect.Inputs {
			if err := result.r2ValidateCaptureInput(input); err != nil {
				return err
			}
		}
	}
	return nil
}

// r2ConsumedStopReasons names the stops a consumed fresh target publishes.
var r2ConsumedStopReasons = map[string]bool{
	"acknowledged_predecessor_passive_delta": true,
	"acknowledged_boundary_reaches_head":     true,
	"target_already_acknowledged":            true,
}

func (result ReviewTargetStatusResult) r2ValidateConsumedStop() error {
	transition := result.NextTransition
	if transition.Kind != reviewNextTransitionStop || !r2ConsumedStopReasons[transition.ReasonCode] || result.repositoryRoot == "" {
		return nil
	}
	if transition.ReasonCode != reviewConsumedStopReason(result) {
		// refusal:by-design world-action: the consumed-target stop is derived from native acknowledgement facts by this producer; only corrected producer code can name it
		return errors.New("consumed target stop does not match its acknowledgement")
	}
	return nil
}

// reviewConsumedStopReason names why a fresh target that was already
// acknowledged stops.
func reviewConsumedStopReason(status ReviewTargetStatusResult) string {
	switch {
	case status.passiveDeltaAfterAcknowledgement:
		return "acknowledged_predecessor_passive_delta"
	case status.acknowledgedBoundaryReachesHead:
		return "acknowledged_boundary_reaches_head"
	default:
		return "target_already_acknowledged"
	}
}

func (result ReviewTargetStatusResult) r2ValidateFreshTransition() error {
	transition := result.NextTransition
	stagedOverlay := result.Projection.Kind == reviewtransaction.TargetBaseWorkspaceOverlay && result.Projection.Projection == reviewtransaction.ProjectionStaged
	if stagedOverlay && transition.Kind != reviewNextTransitionStop {
		return errors.New("fresh staged workspace-overlay target lacks a STOP transition")
	}
	switch transition.Kind {
	case reviewNextTransitionStop:
		return nil
	case reviewNextTransitionCollect:
		if result.r2FreshCollectAccepted() {
			return nil
		}
		return errors.New("fresh target lacks an executable START transition")
	default:
		return result.validateStartNextTransition()
	}
}

// r2FreshCollectAccepted accepts the two collects a fresh target may route
// through: the intended-untracked selection and the empty-candidate base
// selection.
func (result ReviewTargetStatusResult) r2FreshCollectAccepted() bool {
	collect := result.NextTransition.Collect
	if collect == nil || len(collect.Inputs) == 0 {
		return false
	}
	if len(collect.Inputs) == 1 && collect.Inputs[0].Schema == reviewIntendedUntrackedSelectionSchema {
		return true
	}
	if len(collect.Inputs) != 1 {
		return false
	}
	input := collect.Inputs[0]
	return input.Name == "base_ref" && input.CaptureOperation == "external.select_base_ref" && input.Submission == nil &&
		r2SameArgumentValues(input.Arguments, reviewTargetArguments(result))
}

// r2SameArgumentValues compares names and values in order, ignoring tokens.
func r2SameArgumentValues(got, want []ReviewTransitionArgument) bool {
	if len(got) != len(want) {
		return false
	}
	for index := range got {
		if got[index].Name != want[index].Name || got[index].Value != want[index].Value {
			return false
		}
	}
	return true
}

// validateStartNextTransition requires an executable START bound exactly to
// this fresh target and to the options STATUS preflighted.
func (result ReviewTargetStatusResult) validateStartNextTransition() error {
	transition := result.NextTransition
	if transition == nil || transition.Kind != reviewNextTransitionExecute || transition.Execute == nil || transition.Execute.Operation != "review.start" {
		return errors.New("fresh target lacks an executable START transition")
	}
	switch result.Projection.Kind {
	case "", reviewtransaction.TargetCurrentChanges, reviewtransaction.TargetBaseDiff, reviewtransaction.TargetBaseWorkspaceOverlay:
	default:
		return errors.New("fresh target START projection kind is unsupported")
	}
	execute := transition.Execute
	arguments, err := reviewTransitionArgumentMap(execute.Arguments, execute.Operation)
	if err != nil {
		return errors.New("fresh target START transition is not exactly bound")
	}
	lineage := arguments["lineage"]
	if lineage != "" && !validReviewIntegrationLineage(lineage) {
		return errors.New("fresh target START lineage is not canonical")
	}
	if execute.Binding.TargetIdentity != result.TargetIdentity || arguments["target"] != result.TargetIdentity || execute.Binding.LineageID != lineage {
		return errors.New("fresh target START transition is not exactly bound")
	}
	if !result.r2StartArgumentsBound(execute.Arguments, arguments) || !result.r2StartPreconditionsBound(execute.Preconditions) {
		return errors.New("fresh target START transition is not exactly bound")
	}
	return nil
}

// r2StartPreconditionsBound requires the START preconditions to pin the
// target this status published.
func (result ReviewTargetStatusResult) r2StartPreconditionsBound(preconditions []ReviewTransitionArgument) bool {
	pinned := false
	for _, precondition := range preconditions {
		if precondition.Name == "target_identity" {
			if precondition.Value != result.TargetIdentity {
				return false
			}
			pinned = true
		}
	}
	return pinned
}

// r2StartArgumentsBound compares the START vector with the one this status
// renders. A decoded envelope has lost the in-memory facts the vector was
// rendered from, so it is held to the target-defining arguments only.
func (result ReviewTargetStatusResult) r2StartArgumentsBound(vector []ReviewTransitionArgument, arguments map[string]string) bool {
	decoded := result.repositoryRoot == "" && arguments["cwd"] != ""
	if !decoded {
		want := reviewStartArguments(result, arguments["lineage"], model.AgentID(arguments["agent"]), result.intendedUntracked)
		return r2SameArgumentValues(vector, want)
	}
	if arguments["projection"] != string(result.Projection.Projection) {
		return false
	}
	shape := reviewIntegrationOperationFlagShape("review.start")
	for _, argument := range vector {
		if _, known := shape[argument.Name]; !known {
			return false
		}
	}
	baseRef, committedOnly, overlay := arguments["base-ref"], arguments["committed-only"], arguments["workspace-overlay"]
	switch result.Projection.Kind {
	case reviewtransaction.TargetBaseDiff:
		return validReviewTransitionSelector(baseRef) && committedOnly == "true" && overlay == ""
	case reviewtransaction.TargetBaseWorkspaceOverlay:
		return baseRef == result.Projection.BaseTree && overlay == "true" && committedOnly == ""
	default:
		return baseRef == "" && committedOnly == "" && overlay == ""
	}
}

// r2ValidateNormalizedSelector requires every normalized selector echo to be
// present, unchanged, in the executable arguments.
func r2ValidateNormalizedSelector(transition *ReviewNextTransition) error {
	if transition.Execute == nil || transition.Execute.SelectorArguments == nil {
		return nil
	}
	values := map[string]map[string]bool{}
	for _, argument := range transition.Execute.Arguments {
		if values[argument.Name] == nil {
			values[argument.Name] = map[string]bool{}
		}
		values[argument.Name][argument.Value] = true
	}
	for _, selector := range *transition.Execute.SelectorArguments {
		present, ok := values[selector.Name]
		if !ok {
			return errors.New("negotiated transition omitted its normalized selector")
		}
		if !present[selector.Value] {
			return errors.New("negotiated transition changed its normalized selector")
		}
	}
	return nil
}

// r2AuthorityTargets are the identities the authority itself froze or
// corrects: the live target, the frozen authority target, the projected
// snapshots and the correction target.
func (result ReviewTargetStatusResult) r2AuthorityTargets() map[string]bool {
	targets := map[string]bool{
		result.TargetIdentity: true, reviewAuthorityTargetIdentity(result): true,
		result.Projection.InitialSnapshotIdentity: true, result.Projection.CurrentSnapshotIdentity: true,
	}
	if result.ValidationRequest != nil {
		targets[result.ValidationRequest.CorrectionTargetIdentity] = true
	}
	delete(targets, "")
	return targets
}

// r2StatusTargets are the identities an execution or capture may bind on a
// current target: the authority targets and the published repository context.
func (result ReviewTargetStatusResult) r2StatusTargets() map[string]bool {
	targets := result.r2AuthorityTargets()
	if result.RepositoryContext != nil && result.RepositoryContext.TargetIdentity != "" {
		targets[result.RepositoryContext.TargetIdentity] = true
	}
	return targets
}

func (result ReviewTargetStatusResult) r2ValidateExecutionTarget(execute ReviewTransitionExecution) error {
	if !result.r2StatusTargets()[execute.Binding.TargetIdentity] {
		return errors.New("negotiated status execution target differs from the current target identity")
	}
	switch execute.Operation {
	case "review.recover":
		return result.r2ValidateRecoverSelectors(execute)
	case "review.validate":
		return result.r2ValidateValidateSelectors(execute)
	}
	return nil
}

func (result ReviewTargetStatusResult) r2ValidateCaptureInput(input ReviewTransitionInput) error {
	subject := input.ArtifactSubject
	if subject == nil {
		return nil
	}
	if result.Authority == nil || subject.LineageID != result.Authority.LineageID {
		return errors.New("review capture transition lacks an exact repository and authority binding")
	}
	if !result.r2StatusTargets()[subject.TargetIdentity] {
		return errors.New("negotiated status capture target differs from the frozen target identity")
	}
	if reviewtransaction.ValidateArtifactSubject(*subject) != nil ||
		(input.BaseTree != "" && input.BaseTree != subject.BaseTree) || (input.CandidateTree != "" && input.CandidateTree != subject.CandidateTree) {
		return errors.New("review capture transition frozen subject or candidate context is invalid")
	}
	if input.ChangedPathManifest == nil {
		if result.Frozen == nil || result.Frozen.ChangedPathManifestSHA256 == "" {
			// refusal:by-design world-action: the frozen manifest digest is published by this producer from frozen authority; only corrected producer code can bind it
			return errors.New("manifest-less review capture transition is published without the frozen candidate manifest digest")
		}
		if subject.ChangedPathManifestSHA256 != result.Frozen.ChangedPathManifestSHA256 {
			// refusal:by-design world-action: capture subjects are rendered from frozen authority by this producer; only corrected producer code can rebind them
			return errors.New("review capture subject manifest digest differs from the frozen candidate manifest")
		}
	}
	for _, argument := range input.Arguments {
		if argument.Token != "" && argument.Token != "--"+argument.Name+"="+argument.Value {
			// refusal:by-design world-action: capture arguments are rendered from frozen authority by this producer; only corrected producer code can realign them
			return errors.New("review capture transition argument token differs from its value")
		}
		bound := map[string]string{"lineage": subject.LineageID, "target": subject.TargetIdentity}
		if want, ok := bound[argument.Name]; ok && argument.Value != want && !(argument.Name == "target" && result.r2StatusTargets()[argument.Value]) {
			// refusal:by-design world-action: capture arguments are rendered from frozen authority by this producer; only corrected producer code can realign them
			return errors.New("review capture transition binding differs from its frozen subject")
		}
	}
	return nil
}

// r2SelectorShape is the target selector a transition renders.
type r2SelectorShape struct {
	baseRef, committedOnly, overlay, projection string
	present                                     bool
}

func r2TransitionSelectorShape(arguments []ReviewTransitionArgument) r2SelectorShape {
	var shape r2SelectorShape
	for _, argument := range arguments {
		switch argument.Name {
		case "base-ref":
			shape.baseRef = argument.Value
		case "committed-only":
			shape.committedOnly = argument.Value
		case "workspace-overlay":
			shape.overlay = argument.Value
		case "projection":
			shape.projection = argument.Value
		default:
			continue
		}
		shape.present = true
	}
	return shape
}

func (result ReviewTargetStatusResult) r2ValidateRecoverSelectors(execute ReviewTransitionExecution) error {
	shape := r2TransitionSelectorShape(execute.Arguments)
	if !shape.present {
		return nil
	}
	if (shape.baseRef != "" && !validReviewTransitionSelector(shape.baseRef)) ||
		(shape.projection != "" && shape.projection != string(reviewtransaction.ProjectionWorkspace) && shape.projection != string(reviewtransaction.ProjectionStaged)) {
		return errors.New("review recover transition selectors are invalid")
	}
	projection := result.Projection
	switch projection.Kind {
	case "", reviewtransaction.TargetCurrentChanges:
		if shape.baseRef != "" || shape.committedOnly != "" || shape.overlay != "" {
			return errors.New("current-changes RECOVER transition invented target selectors")
		}
	case reviewtransaction.TargetBaseDiff:
		if shape.baseRef == "" || shape.committedOnly != "true" {
			return errors.New("base-diff RECOVER transition lacks exact target selectors")
		}
		if shape.overlay != "" {
			return errors.New("RECOVER transition selectors do not match the selected target")
		}
	case reviewtransaction.TargetBaseWorkspaceOverlay:
		if shape.committedOnly != "" {
			return errors.New("workspace-overlay RECOVER transition has incompatible target selectors")
		}
		if shape.baseRef == "" || shape.overlay != "true" {
			return errors.New("RECOVER transition workspace-overlay selector is invalid")
		}
		if projection.Projection == reviewtransaction.ProjectionStaged && shape.projection != string(reviewtransaction.ProjectionStaged) {
			return errors.New("staged workspace-overlay RECOVER transition lacks exact target selectors")
		}
		if projection.Projection != reviewtransaction.ProjectionStaged && shape.projection == string(reviewtransaction.ProjectionStaged) {
			return errors.New("workspace-overlay RECOVER transition invented a staged selector")
		}
	default:
		return errors.New("RECOVER transition target kind is unsupported")
	}
	if selected := result.decision.Selector.BaseRef; selected != "" && shape.baseRef != "" && shape.baseRef != selected && shape.baseRef != projection.BaseTree {
		return errors.New("RECOVER transition selectors do not match the selected target")
	}
	return nil
}

func (result ReviewTargetStatusResult) r2ValidateValidateSelectors(execute ReviewTransitionExecution) error {
	shape := r2TransitionSelectorShape(execute.Arguments)
	if !shape.present {
		return nil
	}
	if shape.baseRef != "" && !validReviewTransitionSelector(shape.baseRef) {
		return errors.New("review validate transition selectors are invalid")
	}
	reproduces := true
	switch result.Projection.Kind {
	case "", reviewtransaction.TargetCurrentChanges:
		reproduces = shape.baseRef == "" && shape.committedOnly == "" && shape.overlay == ""
	case reviewtransaction.TargetBaseDiff:
		reproduces = shape.baseRef != "" && shape.committedOnly == "true" && shape.overlay == ""
	case reviewtransaction.TargetBaseWorkspaceOverlay:
		reproduces = shape.baseRef != "" && shape.overlay == "true" && shape.committedOnly == ""
	}
	if shape.projection != "" && shape.projection != string(result.Projection.Projection) {
		reproduces = false
	}
	if !reproduces {
		return errors.New("negotiated VALIDATE transition does not reproduce the selected target")
	}
	return nil
}

// ---------------------------------------------------------------------------
// Next transition shape

var r2CorrectionReasons = map[string]bool{"correction_plan_required": true, "corrected_candidate_unavailable": true}

// Validate checks the shape of one next transition on its own.
func (transition ReviewNextTransition) Validate() error {
	if strings.TrimSpace(transition.ReasonCode) == "" {
		return errors.New("review next transition requires a reason code")
	}
	if err := r2ValidateCorrectionRequest(transition); err != nil {
		return err
	}
	if err := r2ValidateUnachievableLensSlots(transition); err != nil {
		return err
	}
	switch transition.Kind {
	case reviewNextTransitionStop:
		if transition.Execute != nil || transition.Collect != nil {
			return errors.New("stop transition contains routing data")
		}
		return nil
	case reviewNextTransitionCollect:
		return r2ValidateCollection(transition.Collect)
	case reviewNextTransitionExecute:
		return r2ValidateExecution(transition.Execute)
	default:
		return errors.New("unsupported review next transition kind")
	}
}

func r2ValidateCorrectionRequest(transition ReviewNextTransition) error {
	required := r2CorrectionReasons[transition.ReasonCode]
	if required != (transition.CorrectionRequest != nil) {
		// refusal:by-design world-action: the correction request is provider-built from frozen authority; only corrected producer code can attach it to the right transition
		return errors.New("correction transition must carry exactly one provider-owned request")
	}
	if required && reviewtransaction.ValidateCorrectionPlanRequest(*transition.CorrectionRequest) != nil {
		// refusal:by-design world-action: the correction request is provider-built from frozen authority; only corrected producer code can publish a valid one
		return errors.New("correction transition request is invalid")
	}
	return nil
}

func r2ValidateUnachievableLensSlots(transition ReviewNextTransition) error {
	declared := transition.ReasonCode == "unachievable_lens_slot"
	if declared != (transition.UnachievableLensSlots != nil) {
		// refusal:by-design world-action: withdraw bindings are rendered from stored declarations by this producer; only corrected producer code can attach them
		return errors.New("unachievable lens slot transition must carry exactly one recoverable withdraw binding per declared slot")
	}
	if !declared {
		return nil
	}
	slots := *transition.UnachievableLensSlots
	if len(slots) == 0 {
		// refusal:by-design world-action: withdraw bindings are rendered from stored declarations by this producer; only corrected producer code can list them
		return errors.New("unachievable lens slot transition carries an empty slot list")
	}
	for _, slot := range slots {
		withdraw := slot.Withdraw
		if strings.TrimSpace(slot.Lens) == "" || !validReviewCapabilitySHA256(slot.SubjectHash) || strings.TrimSpace(slot.Reason) == "" ||
			strings.TrimSpace(withdraw.Operation) == "" || strings.TrimSpace(withdraw.Command) == "" || len(withdraw.Arguments) == 0 {
			// refusal:by-design world-action: withdraw bindings are rendered from stored declarations by this producer; only corrected producer code can complete them
			return errors.New("unachievable lens slot entry is incomplete")
		}
	}
	return nil
}

func r2CompleteArgument(argument ReviewTransitionArgument) bool {
	return strings.TrimSpace(argument.Name) != "" && strings.TrimSpace(argument.Value) != ""
}

func r2ValidateCollection(collect *ReviewTransitionCollection) error {
	if collect == nil || len(collect.Inputs) == 0 {
		return errors.New("collection transition is incomplete")
	}
	for _, input := range collect.Inputs {
		if strings.TrimSpace(input.Name) == "" || strings.TrimSpace(input.Schema) == "" || strings.TrimSpace(input.CaptureOperation) == "" {
			return errors.New("collection transition has an incomplete input")
		}
		for _, argument := range input.Arguments {
			if !r2CompleteArgument(argument) {
				return errors.New("collection transition has an incomplete argument")
			}
		}
		if _, err := reviewTransitionArgumentMap(input.Arguments); err != nil {
			return err
		}
		if err := r2ValidateInputContext(input); err != nil {
			return err
		}
		if err := r2ValidateInputSubmission(input); err != nil {
			return err
		}
	}
	return nil
}

func r2TargetedValidationInput(input ReviewTransitionInput) bool {
	return input.CaptureOperation == "external.run_targeted_validation" || input.CaptureOperation == reviewCaptureValidationCaptureOperation
}

func r2ValidateInputContext(input ReviewTransitionInput) error {
	frozenContext := input.BaseTree != "" || input.CandidateTree != "" || input.ChangedPathManifest != nil
	if input.ArtifactSubject == nil && frozenContext {
		return errors.New("non-reviewer collection transition contains frozen reviewer context")
	}
	if !r2TargetedValidationInput(input) {
		return nil
	}
	if input.ValidationRequest == nil {
		return errors.New("targeted validation transition lacks its provider-owned request")
	}
	if reviewtransaction.ValidateTargetedValidationRequest(*input.ValidationRequest) != nil {
		return errors.New("targeted validation transition request is invalid")
	}
	return nil
}

// r2ProviderRoleInputs maps each provider-role capture to the schema and
// submission operation token it is collected through.
var r2ProviderRoleInputs = map[string]struct{ schema, token string }{
	reviewCaptureRefuterCaptureOperation:    {reviewRefuterSchemaID, "capture-refuter"},
	reviewCaptureValidationCaptureOperation: {reviewValidatorSchemaID, "capture-validation"},
}

func r2ValidateInputSubmission(input ReviewTransitionInput) error {
	if role, provider := r2ProviderRoleInputs[input.CaptureOperation]; provider {
		submission := input.Submission
		if submission == nil {
			return nil
		}
		if submission.OperationToken != role.token || submission.Value == nil ||
			submission.Value.Schema != role.schema || submission.Value.SubstitutionLocation != len(submission.ArgumentTokens)-1 {
			// refusal:by-design world-action: provider-role inputs are rendered from frozen authority by this producer; only corrected producer code can describe them
			return errors.New("provider role collection input is invalid")
		}
		return nil
	}
	if input.Submission == nil {
		return nil
	}
	return input.Submission.Validate()
}

// r2SupportedExecutions is the closed set of operations an execute
// transition may name.
var r2SupportedExecutions = map[string]bool{
	"review.start": true, "review.status": true, "review.recover": true, "review.repair": true,
	"review.validate": true, "review.acknowledge-approved": true,
}

func r2ValidateExecution(execute *ReviewTransitionExecution) error {
	if execute == nil || strings.TrimSpace(execute.Operation) == "" || execute.Arguments == nil || len(execute.Preconditions) == 0 ||
		strings.TrimSpace(execute.Binding.TargetIdentity) == "" {
		return errors.New("execution transition is incomplete")
	}
	binding := execute.Binding
	lineageValid := validReviewIntegrationLineage(binding.LineageID) || (binding.LineageID == "" && execute.Operation == "review.start")
	if !r2SupportedExecutions[execute.Operation] || !lineageValid || !validReviewCapabilitySHA256(binding.TargetIdentity) ||
		(binding.Revision != "" && !validReviewCapabilitySHA256(binding.Revision)) {
		return errors.New("execution transition operation or binding is invalid")
	}
	if binding.RepositoryContext != "" && reviewtransaction.ValidateReviewRepositoryContextHandle(binding.RepositoryContext) != nil {
		return errors.New("execution transition repository context is invalid")
	}
	for _, argument := range execute.Arguments {
		if !r2CompleteArgument(argument) || (argument.Token != "" && argument.Token != reviewTransitionArgumentToken(argument)) {
			return errors.New("execution transition has an incomplete argument")
		}
	}
	arguments, err := reviewTransitionArgumentMap(execute.Arguments, execute.Operation)
	if err != nil {
		return err
	}
	for _, precondition := range execute.Preconditions {
		if !r2CompleteArgument(precondition) {
			return errors.New("execution transition has an incomplete precondition")
		}
	}
	if execute.Command != "" && execute.Command != reviewTransitionCommandLine(execute.Operation, execute.Arguments) {
		// refusal:by-design world-action: the command line is rendered from the same arguments by this producer; only corrected producer code can realign them
		return errors.New("execution transition command does not match its arguments")
	}
	if execute.Operation == "review.recover" {
		return r2ValidateRecoverArguments(binding, arguments)
	}
	return nil
}

// r2RecoverArgumentNames is the closed vocabulary of a RECOVER execution.
var r2RecoverArgumentNames = map[string]bool{
	"cwd": true, "contract": true, "predecessor-lineage": true, "expected-predecessor-revision": true, "successor-lineage": true,
	"disposition": true, "actor": true, "reason": true, "maintainer-authorization": true, "base-ref": true,
	"committed-only": true, "workspace-overlay": true, "projection": true, "intended-untracked": true, "agent": true,
	"repository-context": true, "untracked-scope": true, "expected-untracked-inventory": true, "release-scope": true,
}

func r2ValidateRecoverArguments(binding ReviewTransitionBinding, arguments map[string]string) error {
	for name, value := range arguments {
		if !r2RecoverArgumentNames[name] {
			return errors.New("review recover transition selectors are invalid")
		}
		if name == "intended-untracked" && !validReviewIntendedUntrackedPath(value) {
			return errors.New("review recover transition selectors are invalid")
		}
	}
	successor := arguments["successor-lineage"]
	if arguments["predecessor-lineage"] != binding.LineageID || arguments["expected-predecessor-revision"] != binding.Revision ||
		!validReviewIntegrationLineage(successor) || successor == binding.LineageID {
		return errors.New("review recover transition binding is invalid")
	}
	switch reviewtransaction.RecoveryDisposition(arguments["disposition"]) {
	case reviewtransaction.RecoveryScopeChanged, reviewtransaction.RecoveryInvalidated, reviewtransaction.RecoveryEscalated:
	default:
		return errors.New("review recover transition disposition is invalid")
	}
	actor, actorSet := arguments["actor"]
	reason, reasonSet := arguments["reason"]
	authorization, authorizationSet := arguments["maintainer-authorization"]
	if !actorSet && !reasonSet && !authorizationSet {
		return nil
	}
	if !actorSet || !reasonSet || !authorizationSet ||
		(authorization != reviewTransitionRecoveryAuthorization(binding, successor, actor, reason) &&
			authorization != reviewTransitionRecoveryAuthorization(binding, "", actor, reason)) {
		return errors.New("review recover transition binding is invalid")
	}
	return nil
}

// reviewTransitionArgumentMap indexes arguments by name and refuses a
// repeat, except distinct intended-untracked values on exactly one START or
// RECOVER operation (the last value is kept).
func reviewTransitionArgumentMap(arguments []ReviewTransitionArgument, operation ...string) (map[string]string, error) {
	repeatable := len(operation) == 1 && (operation[0] == "review.start" || operation[0] == "review.recover")
	values := make(map[string]string, len(arguments))
	seenUntracked := map[string]bool{}
	for _, argument := range arguments {
		if argument.Name == "intended-untracked" && repeatable {
			if seenUntracked[argument.Value] {
				return nil, errors.New("review transition repeats an argument")
			}
			seenUntracked[argument.Value] = true
			values[argument.Name] = argument.Value
			continue
		}
		if _, repeated := values[argument.Name]; repeated {
			return nil, errors.New("review transition repeats an argument")
		}
		values[argument.Name] = argument.Value
	}
	return values, nil
}

// ---------------------------------------------------------------------------
// Submission descriptors

func (submission ReviewTransitionSubmission) Validate() error {
	switch submission.OperationToken {
	case "capture-correction-plan":
		return submission.validateCorrectionPlan()
	case "status":
		return submission.r2ValidateIntendedUntracked()
	default:
		// refusal:by-design world-action: submission descriptors are rendered by this producer from a closed operation list; only corrected producer code can name another
		return errors.New("submission descriptor operation is unsupported")
	}
}

func (submission ReviewTransitionSubmission) validateCorrectionPlan() error {
	if len(submission.ArgumentTokens) == 0 || submission.Value == nil {
		// refusal:by-design world-action: the correction-plan descriptor is provider-built from frozen authority; only corrected producer code can complete it
		return errors.New("correction-plan submission descriptor is invalid")
	}
	values := map[string]string{}
	for _, token := range submission.ArgumentTokens {
		if token == "--cwd" || strings.HasPrefix(token, "--cwd=") {
			// refusal:by-design world-action: a descriptor runs in the caller's repository; only corrected producer code can drop a cwd token
			return errors.New("correction-plan submission descriptor contains an unsafe argument token")
		}
		name, value, _ := strings.Cut(strings.TrimPrefix(token, "--"), "=")
		values[name] = value
	}
	binding := ReviewTransitionBinding{
		LineageID: values["lineage"], Revision: values["expected-revision"], TargetIdentity: values["target"],
		RepositoryContext: values["repository-context"],
	}
	request := reviewtransaction.CorrectionPlanRequest{
		LineageID: binding.LineageID, ExpectedRevision: binding.Revision, TargetIdentity: binding.TargetIdentity,
		RequestHash: values["request-hash"], CorrectionBudget: submission.Value.Maximum,
	}
	rebuilt := reviewCorrectionPlanSubmission(ReviewIntegrationContractV2, binding, request)
	if rebuilt == nil || !reflect.DeepEqual(*rebuilt, submission) {
		// refusal:by-design world-action: the correction-plan descriptor is provider-built from frozen authority; only corrected producer code can bind it
		return errors.New("correction-plan submission descriptor bindings are invalid")
	}
	return nil
}

func (submission ReviewTransitionSubmission) r2ValidateIntendedUntracked() error {
	tokens := submission.ArgumentTokens
	value := submission.Value
	valid := len(tokens) >= 5 && value != nil && len(submission.Values) == 0 &&
		tokens[0] == "--contract="+ReviewIntegrationContractV2 && tokens[1] == "--next-transition=true" &&
		strings.HasPrefix(tokens[2], "--agent=") && len(tokens[2]) > len("--agent=") && !strings.ContainsAny(tokens[2], " \t\r\n") &&
		tokens[len(tokens)-1] == "--intended-untracked-selection="+reviewSubmissionValuePlaceholder &&
		value.Slot == "intended_untracked_selection" && value.Domain == "schema_bound_json" &&
		value.Schema == reviewIntendedUntrackedSelectionSchema && value.SubstitutionLocation == len(tokens)-1
	if valid {
		_, _, valid = reviewIntendedUntrackedSubmissionSelectors(tokens)
	}
	if !valid {
		// refusal:by-design world-action: the intended-untracked descriptor is rendered from the selected target by this producer; only corrected producer code can complete it
		return errors.New("intended-untracked submission descriptor is invalid")
	}
	return nil
}

// reviewIntendedUntrackedSubmissionSelectors reads the selector tokens of an
// intended-untracked descriptor: the tokens after --contract, --next-transition
// and --agent, up to the final substituted token.
func reviewIntendedUntrackedSubmissionSelectors(tokens []string) (string, []string, bool) {
	if len(tokens) < 4 {
		return "", nil, false
	}
	rest := tokens[3 : len(tokens)-1]
	lineage := ""
	if len(rest) > 0 && strings.HasPrefix(rest[0], "--lineage=") {
		lineage = strings.TrimPrefix(rest[0], "--lineage=")
		if !validReviewIntegrationLineage(lineage) {
			return "", nil, false
		}
		rest = rest[1:]
	}
	selector := append([]string(nil), rest...)
	switch len(rest) {
	case 1:
		return lineage, selector, rest[0] == "--projection=workspace"
	case 2:
		base, scoped := strings.CutPrefix(rest[0], "--base-ref=")
		valid := scoped && reviewTargetEvidenceTreePattern.MatchString(base) &&
			(rest[1] == "--committed-only=true" || rest[1] == "--workspace-overlay=true")
		return lineage, selector, valid
	default:
		return lineage, selector, false
	}
}

// submissionRepositoryContext returns the first repository-context token of
// the input's descriptor.
func (input ReviewTransitionInput) submissionRepositoryContext() (string, error) {
	if input.Submission == nil {
		// refusal:by-design world-action: the descriptor is rendered by this producer; only corrected producer code can attach it
		return "", errors.New("submission descriptor is missing")
	}
	for _, token := range input.Submission.ArgumentTokens {
		if value, found := strings.CutPrefix(token, "--repository-context="); found {
			return value, nil
		}
	}
	// refusal:by-design world-action: the descriptor is rendered by this producer; only corrected producer code can bind its repository context
	return "", errors.New("submission descriptor has no repository context")
}

// ---------------------------------------------------------------------------
// Shared value rules

// validReviewGitTree accepts a 40- or 64-character lowercase hex tree id.
func validReviewGitTree(value string) bool {
	if len(value) != 40 && len(value) != 64 {
		return false
	}
	return r2LowerHex(value)
}

func r2LowerHex(value string) bool {
	for _, character := range value {
		if (character < '0' || character > '9') && (character < 'a' || character > 'f') {
			return false
		}
	}
	return true
}

// validReviewAcknowledgementToken accepts exactly 64 lowercase hex digits.
func validReviewAcknowledgementToken(value string) bool {
	return len(value) == 64 && r2LowerHex(value)
}

// validReviewTransitionSelector accepts a relative, single-word selector.
func validReviewTransitionSelector(value string) bool {
	return value != "" && strings.TrimSpace(value) == value && !strings.ContainsAny(value, " \t\r\n\x00") &&
		!strings.HasPrefix(value, "/") && !strings.HasPrefix(value, "-")
}

// validReviewIntendedUntrackedPath accepts a relative path without control
// characters; spaces are allowed.
func validReviewIntendedUntrackedPath(value string) bool {
	if value == "" || strings.TrimSpace(value) != value || strings.HasPrefix(value, "/") || strings.HasPrefix(value, "-") {
		return false
	}
	for _, character := range value {
		if character < 0x20 || character == 0x7f {
			return false
		}
	}
	return true
}

// frozenManifestDigestForProjection digests the frozen manifest after
// checking that it names exactly the published projection paths.
func frozenManifestDigestForProjection(manifest []reviewtransaction.ChangedPathManifestEntry, paths []string) (string, error) {
	manifestPaths := make([]string, len(manifest))
	for index, entry := range manifest {
		manifestPaths[index] = entry.Path
	}
	if !reflect.DeepEqual(sortedReviewStatusStrings(manifestPaths), sortedReviewStatusStrings(paths)) {
		// refusal:by-design world-action: the manifest and projection are read from the same frozen authority; a disagreement needs a code fix, not a command
		return "", errors.New("frozen candidate manifest paths differ from the published projection paths")
	}
	return reviewtransaction.ChangedPathManifestDigest(manifest)
}
