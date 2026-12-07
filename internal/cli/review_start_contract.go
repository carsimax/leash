package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// Negotiated START schema identities. Production always emits start/v4.
const (
	ReviewIntegrationStartSchemaV3   = "lsh.review-integration.start/v3"
	ReviewIntegrationStartSchemaV4   = "lsh.review-integration.start/v4"
	ReviewIntegrationStartSchema     = ReviewIntegrationStartSchemaV4
	ReviewIntegrationStartSchemaIDV3 = r2ContractSchemaBase + "v2/schemas/start.schema.json"
	ReviewIntegrationStartSchemaIDV4 = r2ContractSchemaBase + "v2/schemas/start-v4.schema.json"
	ReviewIntegrationStartSchemaID   = ReviewIntegrationStartSchemaIDV4
)

// ReviewIntegrationStartResult is the negotiated START envelope.
type ReviewIntegrationStartResult struct {
	Schema              string                                        `json:"schema"`
	Contract            string                                        `json:"contract"`
	Operation           string                                        `json:"operation"`
	Action              string                                        `json:"action"`
	LensesRequired      bool                                          `json:"lenses_required"`
	LineageID           string                                        `json:"lineage_id"`
	State               reviewtransaction.State                       `json:"state"`
	RiskLevel           reviewtransaction.RiskLevel                   `json:"risk_level"`
	SelectedLenses      []string                                      `json:"selected_lenses"`
	Projection          reviewtransaction.Projection                  `json:"projection"`
	TargetMode          reviewtransaction.TargetKind                  `json:"target_mode,omitempty"`
	TargetIdentity      string                                        `json:"target_identity,omitempty"`
	BaseTree            string                                        `json:"base_tree,omitempty"`
	CandidateTree       string                                        `json:"candidate_tree,omitempty"`
	ChangedFiles        int                                           `json:"changed_files"`
	ChangedLines        int                                           `json:"changed_lines"`
	CorrectionBudget    int                                           `json:"correction_budget"`
	RiskReasons         []reviewtransaction.RiskReason                `json:"risk_reasons"`
	ArtifactSubjects    []reviewtransaction.ArtifactSubject           `json:"artifact_subjects"`
	ChangedPathManifest *[]reviewtransaction.ChangedPathManifestEntry `json:"changed_path_manifest,omitempty"`
	RepositoryContext   *ReviewRepositoryContextReference             `json:"repository_context,omitempty"`
	Acknowledgement     *ReviewTransitionExecution                    `json:"acknowledgement,omitempty"`
	NextTransition      *ReviewNextTransition                         `json:"next_transition,omitempty"`
	Trace               *ReviewTraceOutcome                           `json:"trace,omitempty"`
}

// r2CanonicalLenses is the canonical 4R order.
var r2CanonicalLenses = []string{
	reviewtransaction.LensRisk, reviewtransaction.LensResilience, reviewtransaction.LensReadability, reviewtransaction.LensReliability,
}

// ---------------------------------------------------------------------------
// Projection from the facade START result

// newReviewIntegrationStartResult projects the facade's START result onto
// the negotiated envelope and validates it.
func newReviewIntegrationStartResult(legacy ReviewFacadeStartResult, assessment reviewtransaction.RiskAssessment, targetMode reviewtransaction.TargetKind,
	frozenContext *reviewtransaction.FrozenCandidateContext, repositoryContext *ReviewRepositoryContextReference, nextTransition *ReviewNextTransition) (ReviewIntegrationStartResult, error) {
	frozen, err := reviewStartAssessmentForFrozenAuthority(legacy, assessment)
	if err != nil {
		return ReviewIntegrationStartResult{}, err
	}
	result := ReviewIntegrationStartResult{
		Schema: ReviewIntegrationStartSchema, Contract: ReviewIntegrationContractV2, Operation: "review.start",
		Action: legacy.Action, LensesRequired: legacy.LensesRequired, LineageID: legacy.LineageID, State: legacy.State,
		RiskLevel: frozen.Level, SelectedLenses: append([]string{}, legacy.SelectedLenses...), Projection: facadeProjection(legacy.Projection),
		ChangedFiles: legacy.ChangedFiles, ChangedLines: legacy.ChangedLines, CorrectionBudget: legacy.CorrectionBudget,
		RiskReasons: append([]reviewtransaction.RiskReason{}, frozen.Reasons...), ArtifactSubjects: []reviewtransaction.ArtifactSubject{},
		RepositoryContext: repositoryContext, Acknowledgement: legacy.Acknowledgement, NextTransition: nextTransition, Trace: legacy.Trace,
	}
	if targetMode == reviewtransaction.TargetBaseWorkspaceOverlay {
		result.TargetMode, result.TargetIdentity = targetMode, legacy.TargetIdentity
		result.BaseTree, result.CandidateTree = legacy.BaseTree, legacy.CandidateTree
	}
	if frozenContext != nil {
		manifest := append([]reviewtransaction.ChangedPathManifestEntry{}, frozenContext.ChangedPathManifest...)
		result.BaseTree, result.CandidateTree, result.ChangedPathManifest = frozenContext.BaseTree, frozenContext.CandidateTree, &manifest
		if result.State == reviewtransaction.StateReviewing && repositoryContext != nil {
			if result.ArtifactSubjects, err = r2StartArtifactSubjects(result, *frozenContext); err != nil {
				return ReviewIntegrationStartResult{}, err
			}
		}
	}
	if err := result.Validate(); err != nil {
		return ReviewIntegrationStartResult{}, fmt.Errorf("validate negotiated START response: %w", err)
	}
	return result, nil
}

// r2StartArtifactSubjects derives one provider artifact subject per selected
// lens from the frozen authority facts the envelope already carries.
func r2StartArtifactSubjects(result ReviewIntegrationStartResult, frozen reviewtransaction.FrozenCandidateContext) ([]reviewtransaction.ArtifactSubject, error) {
	paths := make([]string, len(frozen.ChangedPathManifest))
	for index, entry := range frozen.ChangedPathManifest {
		paths[index] = entry.Path
	}
	authority := reviewtransaction.CompactState{
		LineageID: result.LineageID, SelectedLenses: result.SelectedLenses,
		InitialSnapshot: reviewtransaction.Snapshot{
			Identity: result.RepositoryContext.TargetIdentity, BaseTree: frozen.BaseTree, CandidateTree: frozen.CandidateTree, Paths: paths,
		},
	}
	subjects := make([]reviewtransaction.ArtifactSubject, 0, len(result.SelectedLenses))
	for order, lens := range result.SelectedLenses {
		subject, err := reviewtransaction.NewArtifactSubject(authority, result.RepositoryContext.Revision, frozen, lens, order, "")
		if err != nil {
			return nil, fmt.Errorf("derive negotiated START artifact subject: %w", err)
		}
		subjects = append(subjects, subject)
	}
	return subjects, nil
}

// reviewStartAssessmentForFrozenAuthority reconciles a fresh classification
// with the tier the authority already froze.
func reviewStartAssessmentForFrozenAuthority(legacy ReviewFacadeStartResult, assessment reviewtransaction.RiskAssessment) (reviewtransaction.RiskAssessment, error) {
	if legacy.ChangedLines != assessment.ChangedLines {
		return reviewtransaction.RiskAssessment{}, errors.New("negotiated START changed lines do not match frozen authority")
	}
	if assessment.Level == legacy.RiskLevel {
		return assessment, nil
	}
	replayed := legacy.Action == "replayed" || legacy.Action == "resumed"
	switch {
	case legacy.RiskLevel == reviewtransaction.RiskMedium && assessment.Level == reviewtransaction.RiskHigh && replayed:
		reason := reviewtransaction.RiskReason{Code: reviewtransaction.RiskReasonExecutableChange}
		if len(assessment.Reasons) > 0 {
			reason.Path = assessment.Reasons[0].Path
		}
		return reviewtransaction.RiskAssessment{Level: reviewtransaction.RiskMedium, ChangedLines: assessment.ChangedLines, Reasons: []reviewtransaction.RiskReason{reason}}, nil
	case legacy.RiskLevel == reviewtransaction.RiskHigh && assessment.Level == reviewtransaction.RiskMedium && r2HasRiskReason(assessment.Reasons, reviewtransaction.RiskReasonLargeChange):
		return reviewtransaction.RiskAssessment{
			Level: reviewtransaction.RiskHigh, ChangedLines: assessment.ChangedLines,
			Reasons: []reviewtransaction.RiskReason{{Code: reviewtransaction.RiskReasonLargeChange}},
		}, nil
	default:
		return reviewtransaction.RiskAssessment{}, errors.New("negotiated START risk assessment does not match frozen authority")
	}
}

func r2HasRiskReason(reasons []reviewtransaction.RiskReason, code reviewtransaction.RiskReasonCode) bool {
	for _, reason := range reasons {
		if reason.Code == code {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// Risk rules

// reviewStartRiskLevel derives the tier the published reasons justify.
func reviewStartRiskLevel(reasons []reviewtransaction.RiskReason) reviewtransaction.RiskLevel {
	for _, reason := range reasons {
		if reason.Signal != "" {
			return reviewtransaction.RiskHigh
		}
	}
	if len(reasons) == 1 {
		switch reasons[0].Code {
		case reviewtransaction.RiskReasonNonExecutableOnly:
			return reviewtransaction.RiskLow
		case reviewtransaction.RiskReasonLargeChange:
			return reviewtransaction.RiskHigh
		}
	}
	return reviewtransaction.RiskMedium
}

// r2RiskReasonShape is the fixed signal and path shape of one reason code.
type r2RiskReasonShape struct {
	family  string
	signals map[reviewtransaction.RiskSignal]bool // nil: no signal allowed
	path    bool
	modes   bool
}

func r2Signals(signals ...reviewtransaction.RiskSignal) map[reviewtransaction.RiskSignal]bool {
	set := map[reviewtransaction.RiskSignal]bool{}
	for _, signal := range signals {
		set[signal] = true
	}
	return set
}

var r2RiskReasonShapes = map[reviewtransaction.RiskReasonCode]r2RiskReasonShape{
	reviewtransaction.RiskReasonHotPath: {family: "hot-path", path: true, signals: r2Signals(
		reviewtransaction.SignalAuth, reviewtransaction.SignalUpdate, reviewtransaction.SignalSecurity, reviewtransaction.SignalPayments,
		reviewtransaction.SignalDataExposure, reviewtransaction.SignalDataLoss)},
	reviewtransaction.RiskReasonServiceToken:        {family: "service-token", path: true, signals: r2Signals(reviewtransaction.SignalAuth)},
	reviewtransaction.RiskReasonShellSource:         {family: "shell/process", path: true, signals: r2Signals(reviewtransaction.SignalShellProcess)},
	reviewtransaction.RiskReasonProcessBoundary:     {family: "shell/process", path: true, signals: r2Signals(reviewtransaction.SignalShellProcess)},
	reviewtransaction.RiskReasonProcessScanLimit:    {family: "shell/process", path: true, signals: r2Signals(reviewtransaction.SignalShellProcess)},
	reviewtransaction.RiskReasonDangerousSink:       {family: "dangerous-sink", path: true, signals: r2Signals(reviewtransaction.SignalDangerousSink)},
	reviewtransaction.RiskReasonAgentEscalation:     {family: "agent-escalation", signals: r2Signals(reviewtransaction.SignalAgentEscalation)},
	reviewtransaction.RiskReasonExecutableMode:      {family: "executable-mode", path: true, modes: true, signals: r2Signals(reviewtransaction.SignalPermissions)},
	reviewtransaction.RiskReasonLargeChange:         {family: "large-change"},
	reviewtransaction.RiskReasonNonExecutableOnly:   {family: "non-executable-only"},
	reviewtransaction.RiskReasonConfigurationChange: {family: "fallback", path: true},
	reviewtransaction.RiskReasonExecutableChange:    {family: "fallback", path: true},
	reviewtransaction.RiskReasonEmptyContent:        {family: "fallback", path: true},
}

// validateReviewStartRiskReasons requires at least one reason, strict
// canonical order, and the fixed shape of each code.
func validateReviewStartRiskReasons(reasons []reviewtransaction.RiskReason) error {
	if len(reasons) == 0 {
		return errors.New("negotiated START requires at least one risk reason")
	}
	for index := 1; index < len(reasons); index++ {
		if !r2RiskReasonBefore(reasons[index-1], reasons[index]) {
			return errors.New("negotiated START risk reasons are not canonical")
		}
	}
	for _, reason := range reasons {
		if err := r2ValidateRiskReasonShape(reason); err != nil {
			return err
		}
	}
	return nil
}

func r2RiskReasonBefore(left, right reviewtransaction.RiskReason) bool {
	if left.Code != right.Code {
		return left.Code < right.Code
	}
	if left.Signal != right.Signal {
		return left.Signal < right.Signal
	}
	return left.Path < right.Path
}

func r2ValidateRiskReasonShape(reason reviewtransaction.RiskReason) error {
	shape, known := r2RiskReasonShapes[reason.Code]
	if !known {
		return fmt.Errorf("unsupported negotiated START risk reason %q", reason.Code)
	}
	signalValid := (shape.signals == nil && reason.Signal == "") || (shape.signals != nil && shape.signals[reason.Signal])
	pathValid := (reason.Path != "") == shape.path
	modesValid := reason.OldMode == "" && reason.NewMode == ""
	if shape.modes {
		modesValid = reason.OldMode != "" && reason.NewMode != "" && reason.OldMode != reason.NewMode
	}
	if signalValid && pathValid && modesValid {
		return nil
	}
	switch shape.family {
	case "hot-path":
		return fmt.Errorf("invalid hot-path risk reason %#v", reason)
	case "service-token":
		return fmt.Errorf("invalid service-token risk reason %#v", reason)
	case "shell/process":
		return fmt.Errorf("invalid shell/process risk reason %#v", reason)
	case "dangerous-sink":
		// refusal:by-design world-action: risk reasons are derived from the frozen snapshot by this producer; only corrected producer code can shape them
		return fmt.Errorf("invalid dangerous-sink risk reason %#v", reason)
	case "agent-escalation":
		// refusal:by-design world-action: risk reasons are derived from the frozen snapshot by this producer; only corrected producer code can shape them
		return fmt.Errorf("invalid agent-escalation risk reason %#v", reason)
	case "executable-mode":
		return fmt.Errorf("invalid executable-mode risk reason %#v", reason)
	case "large-change":
		return fmt.Errorf("invalid large-change risk reason %#v", reason)
	case "non-executable-only":
		return fmt.Errorf("invalid non-executable-only risk reason %#v", reason)
	default:
		return fmt.Errorf("invalid fallback risk reason %#v", reason)
	}
}

// reviewStartSupportedLens reports one of the four 4R lenses.
func reviewStartSupportedLens(lens string) bool {
	for _, supported := range r2CanonicalLenses {
		if lens == supported {
			return true
		}
	}
	return false
}

// validateReviewStartLenses requires no lens on low risk and one to four
// supported lenses in canonical order otherwise.
func validateReviewStartLenses(risk reviewtransaction.RiskLevel, lenses []string) error {
	switch risk {
	case reviewtransaction.RiskLow:
		if len(lenses) != 0 {
			return errors.New("low-risk negotiated START cannot select lenses")
		}
		return nil
	case reviewtransaction.RiskMedium, reviewtransaction.RiskHigh:
		if !r2CanonicalLensSelection(risk, lenses) {
			// refusal:by-design world-action: lenses are frozen from the authority by this producer; only corrected producer code can order them
			return fmt.Errorf("%s-risk negotiated START requires one to four supported lenses in canonical 4R order: %q", risk, lenses)
		}
		return nil
	default:
		return fmt.Errorf("unsupported negotiated START risk %q", risk)
	}
}

func r2CanonicalLensSelection(risk reviewtransaction.RiskLevel, lenses []string) bool {
	for _, lens := range lenses {
		if !reviewStartSupportedLens(lens) {
			return false
		}
	}
	return reviewtransaction.ValidateAgentSelectedLenses(risk, lenses) == nil
}

// reviewContractCorrectionBudgetValid checks the frozen budget against the
// half-rounded-up formula: the legacy (capped) one historical authority froze,
// or the floor-two one new compact authority freezes.
func reviewContractCorrectionBudgetValid(originalChangedLines, correctionBudget int) bool {
	if originalChangedLines < 0 {
		return false
	}
	legacy, _ := reviewtransaction.CorrectionBudget(originalChangedLines)
	compact, _ := reviewtransaction.CompactCorrectionBudget(originalChangedLines)
	return correctionBudget == legacy || correctionBudget == compact || correctionBudget == r2HalfRoundedUp(originalChangedLines)
}

// ---------------------------------------------------------------------------
// Validation

// Validate decides whether the START envelope is publishable; the first
// failing rule is returned.
func (result ReviewIntegrationStartResult) Validate() error {
	checks := []func() error{
		result.r2ValidateIdentity,
		result.r2ValidateTarget,
		result.r2ValidateRisk,
		result.r2ValidateCandidateContext,
		result.r2ValidateReviewingRoute,
		result.r2ValidateAcknowledgement,
		result.r2ValidateArtifactSubjects,
	}
	for _, check := range checks {
		if err := check(); err != nil {
			return err
		}
	}
	return nil
}

func (result ReviewIntegrationStartResult) r2ValidateIdentity() error {
	if (result.Schema != ReviewIntegrationStartSchemaV3 && result.Schema != ReviewIntegrationStartSchemaV4) ||
		result.Contract != ReviewIntegrationContractV2 || result.Operation != "review.start" {
		return errors.New("invalid negotiated START identity")
	}
	if strings.TrimSpace(result.LineageID) == "" || result.Action == "" ||
		result.SelectedLenses == nil || result.RiskReasons == nil || result.ArtifactSubjects == nil {
		return errors.New("negotiated START response is incomplete")
	}
	switch result.Action {
	case "created", "replayed", "closed":
	default:
		// refusal:by-design world-action: the START action is chosen by this producer from a closed list; only corrected producer code can emit another
		return fmt.Errorf("unsupported negotiated v2 START action %q", result.Action)
	}
	return nil
}

func (result ReviewIntegrationStartResult) r2ValidateTarget() error {
	if result.Projection != reviewtransaction.ProjectionWorkspace && result.Projection != reviewtransaction.ProjectionStaged {
		return fmt.Errorf("unsupported negotiated START projection %q", result.Projection)
	}
	switch result.TargetMode {
	case "", reviewtransaction.TargetCurrentChanges:
		if result.TargetIdentity != "" {
			// refusal:by-design world-action: only the overlay START publishes a target identity; only corrected producer code can drop it
			return errors.New("negotiated non-overlay START cannot contain overlay target identity")
		}
	case reviewtransaction.TargetBaseWorkspaceOverlay:
		if !validReviewCapabilitySHA256(result.TargetIdentity) || !validReviewGitTree(result.BaseTree) || !validReviewGitTree(result.CandidateTree) {
			return errors.New("negotiated overlay START target identity is incomplete")
		}
	default:
		return fmt.Errorf("unsupported negotiated START target mode %q", result.TargetMode)
	}
	if result.ChangedFiles < 0 || result.ChangedLines < 0 {
		return errors.New("negotiated START change counts cannot be negative")
	}
	if !reviewContractCorrectionBudgetValid(result.ChangedLines, result.CorrectionBudget) {
		return errors.New("negotiated START correction budget is inconsistent")
	}
	return nil
}

func (result ReviewIntegrationStartResult) r2ValidateRisk() error {
	if err := validateReviewStartRiskReasons(result.RiskReasons); err != nil {
		return err
	}
	if reviewStartRiskLevel(result.RiskReasons) != result.RiskLevel {
		return errors.New("negotiated START risk reasons do not match the frozen tier")
	}
	return validateReviewStartLenses(result.RiskLevel, result.SelectedLenses)
}

func (result ReviewIntegrationStartResult) r2ValidateCandidateContext() error {
	trees := result.BaseTree != "" || result.CandidateTree != ""
	if trees && (!validReviewGitTree(result.BaseTree) || !validReviewGitTree(result.CandidateTree)) {
		// refusal:by-design world-action: candidate trees are frozen from the authority by this producer; only corrected producer code can publish both
		return errors.New("negotiated START candidate tree context is incomplete")
	}
	if trees != (result.ChangedPathManifest != nil) {
		return errors.New("negotiated START candidate context is incomplete")
	}
	if result.ChangedPathManifest != nil && reviewtransaction.ValidateChangedPathManifest(*result.ChangedPathManifest) != nil {
		return errors.New("negotiated START candidate context is incomplete")
	}
	if len(result.SelectedLenses) > 0 && !trees {
		return errors.New("negotiated START selected lenses require frozen candidate context")
	}
	if result.ChangedPathManifest != nil && len(*result.ChangedPathManifest) != result.ChangedFiles {
		return errors.New("negotiated START changed-path manifest does not match changed_files")
	}
	return nil
}

func (result ReviewIntegrationStartResult) r2Reviewing() bool {
	return result.State == reviewtransaction.StateReviewing
}

func (result ReviewIntegrationStartResult) r2ValidateReviewingRoute() error {
	if result.r2Reviewing() != (result.RepositoryContext != nil) {
		return errors.New("negotiated START repository context does not match the active reviewing authority")
	}
	if reference := result.RepositoryContext; reference != nil {
		if reference.Capability != reviewtransaction.ReviewRepositoryContextCapability ||
			reviewtransaction.ValidateReviewRepositoryContextHandle(reference.Handle) != nil ||
			!validReviewCapabilitySHA256(reference.Revision) || !validReviewCapabilitySHA256(reference.TargetIdentity) {
			return errors.New("negotiated START repository context is invalid")
		}
	}
	wantContinuation := false
	if result.Schema == ReviewIntegrationStartSchemaV4 && result.r2Reviewing() {
		switch result.Action {
		case "created", "resumed", "replayed":
			wantContinuation = true
		}
	}
	if wantContinuation != (result.NextTransition != nil) || (wantContinuation && !result.r2StatusContinuationValid()) {
		// refusal:by-design world-action: the re-entry STATUS is rendered from the reviewing authority by this producer; only corrected producer code can bind it
		return errors.New("negotiated START status continuation does not match the active reviewing authority")
	}
	return nil
}

func (result ReviewIntegrationStartResult) r2StatusContinuationValid() bool {
	transition := result.NextTransition
	return transition.Kind == reviewNextTransitionExecute && transition.Execute != nil &&
		transition.Execute.Operation == "review.status" && transition.Execute.Binding.LineageID == result.LineageID &&
		transition.Validate() == nil
}

func (result ReviewIntegrationStartResult) r2ValidateAcknowledgement() error {
	wantAcknowledgement := result.Action == "closed" && result.State == reviewtransaction.StateApproved && len(result.SelectedLenses) == 0
	if wantAcknowledgement != (result.Acknowledgement != nil) || (wantAcknowledgement && !result.r2AcknowledgementValid()) {
		// refusal:by-design world-action: the acknowledgement is issued with the approved zero-lens authority by this producer; only corrected producer code can attach it
		return errors.New("negotiated START acknowledgement does not match the approved zero-lens authority")
	}
	return nil
}

func (result ReviewIntegrationStartResult) r2AcknowledgementValid() bool {
	acknowledgement := result.Acknowledgement
	if acknowledgement.Operation != "review.acknowledge-approved" {
		return false
	}
	arguments, err := reviewTransitionArgumentMap(acknowledgement.Arguments)
	return err == nil && arguments["lineage"] == result.LineageID && validReviewAcknowledgementToken(arguments["token"])
}

func (result ReviewIntegrationStartResult) r2ValidateArtifactSubjects() error {
	if !result.r2Reviewing() {
		if len(result.ArtifactSubjects) != 0 {
			return errors.New("negotiated START cannot expose artifact subjects outside an active reviewing authority")
		}
		return nil
	}
	if len(result.ArtifactSubjects) != len(result.SelectedLenses) {
		return errors.New("negotiated START requires one provider artifact subject per selected lens")
	}
	if len(result.ArtifactSubjects) == 0 {
		return nil
	}
	manifestDigest, err := reviewtransaction.ChangedPathManifestDigest(*result.ChangedPathManifest)
	if err != nil {
		return errors.New("negotiated START candidate context is incomplete")
	}
	for index, subject := range result.ArtifactSubjects {
		if reviewtransaction.ValidateArtifactSubject(subject) != nil || subject.LineageID != result.LineageID ||
			subject.AuthorityRevision != result.RepositoryContext.Revision || subject.TargetIdentity != result.RepositoryContext.TargetIdentity ||
			subject.BaseTree != result.BaseTree || subject.CandidateTree != result.CandidateTree ||
			subject.Lens != result.SelectedLenses[index] || subject.SelectedOrder != index || subject.CorrectionTargetIdentity != "" {
			return fmt.Errorf("negotiated START artifact subject %d does not match frozen authority", index)
		}
		if subject.ChangedPathManifestSHA256 != manifestDigest {
			return fmt.Errorf("negotiated START artifact subject %d does not match changed-path manifest", index)
		}
	}
	return nil
}
