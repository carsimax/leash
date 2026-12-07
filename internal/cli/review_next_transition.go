package cli

import (
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/pathquote"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewerprovider"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// Transition kinds and the fixed vocabulary every emitted transition shares.
const (
	reviewNextTransitionExecute = "execute"
	reviewNextTransitionCollect = "collect"
	reviewNextTransitionStop    = "stop"

	reviewTargetedValidationPurpose = "targeted-validation"

	reviewCaptureResultCaptureOperation     = "review.capture-result"
	reviewCaptureRefuterCaptureOperation    = "review.capture-refuter"
	reviewCaptureValidationCaptureOperation = "review.capture-validation"

	reviewNativeCaptureOperationPrefix = "review."
	reviewSubmissionValuePlaceholder   = "{{value}}"
	reviewTransitionCommandTool        = "lsh"
	reviewBaseRefCommitIDHexLength     = 40

	reviewInconclusiveTargetedValidationReason = "targeted_validation_inconclusive_recapture_required"
)

// ReviewNextTransition is the single next step a review verb hands back to
// the agent: run a command, collect an input, or stop.
type ReviewNextTransition struct {
	Kind                  string                                   `json:"kind"`
	ReasonCode            string                                   `json:"reason_code"`
	Execute               *ReviewTransitionExecution               `json:"execute,omitempty"`
	Collect               *ReviewTransitionCollection              `json:"collect,omitempty"`
	CorrectionRequest     *reviewtransaction.CorrectionPlanRequest `json:"correction_request,omitempty"`
	Continuation          *ReviewStopContinuation                  `json:"continuation,omitempty"`
	UnachievableLensSlots *[]ReviewUnachievableLensSlot            `json:"unachievable_lens_slots,omitempty"`
}

// ReviewTransitionExecution describes one runnable review operation.
type ReviewTransitionExecution struct {
	Operation         string                      `json:"operation"`
	Command           string                      `json:"command,omitempty"`
	Arguments         []ReviewTransitionArgument  `json:"arguments"`
	SelectorArguments *[]ReviewTransitionArgument `json:"selector_arguments,omitempty"`
	Preconditions     []ReviewTransitionArgument  `json:"preconditions"`
	Binding           ReviewTransitionBinding     `json:"binding"`
	Artifacts         []ReviewTransitionArtifact  `json:"artifacts,omitempty"`
}

// ReviewTransitionCollection lists the inputs the agent must supply.
type ReviewTransitionCollection struct {
	Inputs []ReviewTransitionInput `json:"inputs"`
}

// ReviewTransitionInput is one input of a collect transition.
type ReviewTransitionInput struct {
	Name                string                                        `json:"name"`
	Schema              string                                        `json:"schema"`
	CaptureOperation    string                                        `json:"capture_operation"`
	Arguments           []ReviewTransitionArgument                    `json:"arguments"`
	Submission          *ReviewTransitionSubmission                   `json:"submission,omitempty"`
	ArtifactSubject     *reviewtransaction.ArtifactSubject            `json:"artifact_subject,omitempty"`
	BaseTree            string                                        `json:"base_tree,omitempty"`
	CandidateTree       string                                        `json:"candidate_tree,omitempty"`
	ChangedPathManifest *[]reviewtransaction.ChangedPathManifestEntry `json:"changed_path_manifest,omitempty"`
	ValidationRequest   *reviewtransaction.TargetedValidationRequest  `json:"validation_request,omitempty"`
}

// ReviewTransitionSubmission is a host-side template for submitting a
// collected value: the operation token, the argument tokens and the slots.
type ReviewTransitionSubmission struct {
	OperationToken string                            `json:"operation_token"`
	ArgumentTokens []string                          `json:"argument_tokens"`
	Value          *ReviewTransitionSubmissionValue  `json:"value,omitempty"`
	Values         []ReviewTransitionSubmissionValue `json:"values,omitempty"`
}

// ReviewTransitionSubmissionValue names one substitution slot.
type ReviewTransitionSubmissionValue struct {
	Slot                 string   `json:"slot"`
	Domain               string   `json:"domain"`
	Schema               string   `json:"schema,omitempty"`
	Minimum              int      `json:"minimum,omitempty"`
	Maximum              int      `json:"maximum,omitempty"`
	AllowedValues        []string `json:"allowed_values,omitempty"`
	SubstitutionLocation int      `json:"substitution_location"`
}

// ReviewTransitionArgument is one named argument and, once tokenized, its
// command-line token.
type ReviewTransitionArgument struct {
	Name  string `json:"name"`
	Value string `json:"value"`
	Token string `json:"token,omitempty"`
}

// ReviewTransitionBinding pins a transition to one authority revision.
type ReviewTransitionBinding struct {
	LineageID         string `json:"lineage_id,omitempty"`
	Revision          string `json:"revision,omitempty"`
	TargetIdentity    string `json:"target_identity"`
	RepositoryContext string `json:"repository_context,omitempty"`
	RepositoryRoot    string `json:"-"`
}

// ReviewTransitionArtifact is one captured artifact a transition refers to.
type ReviewTransitionArtifact struct {
	Schema            string                                      `json:"schema"`
	Capability        string                                      `json:"capability"`
	SHA256            string                                      `json:"sha256"`
	LineageID         string                                      `json:"lineage_id"`
	TargetIdentity    string                                      `json:"target_identity"`
	Lens              string                                      `json:"lens"`
	SelectedOrder     int                                         `json:"selected_order"`
	SubjectHash       string                                      `json:"subject_hash"`
	AdmissionDecision reviewtransaction.ArtifactAdmissionDecision `json:"admission_decision"`
}

// ReviewUnachievableLensSlot is a selected lens slot the reviewer reported
// as unachievable, with the command that withdraws that report.
type ReviewUnachievableLensSlot struct {
	Lens          string                         `json:"lens"`
	SelectedOrder int                            `json:"selected_order"`
	SubjectHash   string                         `json:"subject_hash"`
	Reason        string                         `json:"reason"`
	Detail        string                         `json:"detail,omitempty"`
	Withdraw      ReviewUnachievableLensWithdraw `json:"withdraw"`
}

// ReviewUnachievableLensWithdraw is the runnable withdrawal of one slot.
type ReviewUnachievableLensWithdraw struct {
	Operation string                     `json:"operation"`
	Command   string                     `json:"command"`
	Arguments []ReviewTransitionArgument `json:"arguments"`
	Binding   ReviewTransitionBinding    `json:"binding"`
}

// reviewCaptureContext carries the frozen candidate and one artifact subject
// per selected lens, so capture offers can name the exact subject.
type reviewCaptureContext struct {
	FrozenContext    reviewtransaction.FrozenCandidateContext
	ArtifactSubjects []reviewtransaction.ArtifactSubject
}

// reviewTransitionSelector describes the candidate selector STATUS was asked
// about, and the recovery target derived from it when there is one.
type reviewTransitionSelector struct {
	Kind                               reviewtransaction.TargetKind
	Projection                         reviewtransaction.Projection
	BaseRef                            string
	BaseTree                           string
	WorkspaceOverlay                   bool
	Recovery                           *reviewtransaction.Target
	SelectorFreeAccountingOnlyRecovery bool
	PrePRRepresentable                 bool
}

// reviewNextTransitionInput is everything besides the status itself that
// the routing decision reads.
type reviewNextTransitionInput struct {
	Gate                                          reviewtransaction.GateKind
	Successor                                     string
	Reason                                        string
	Actor                                         string
	Authorization                                 string
	RecoveryInputsProvided                        bool
	RepairActor                                   string
	RepairReason                                  string
	RepairAuthorization                           string
	StartLineage                                  string
	RuntimeAgent                                  model.AgentID
	ProviderRole                                  reviewProviderRole
	CapturedProviderTargetedValidator             bool
	CapturedProviderTargetedValidatorInconclusive bool
	Contract                                      string
	RepositoryContext                             string
	Acknowledgement                               *reviewtransaction.ApprovedCompactAcknowledgement
	ValidationRequest                             *reviewtransaction.TargetedValidationRequest
	CorrectionRequest                             *reviewtransaction.CorrectionPlanRequest
	CorrectionForecasted                          bool
	CaptureContext                                *reviewCaptureContext
	Selector                                      *reviewTransitionSelector
	IntendedUntracked                             reviewIntendedUntrackedScope
	RDDMode                                       reviewtransaction.RDDModeStatus
	RDDModeResolved                               bool
	LensContextBudgetExceeded                     bool
	CorrectionContextBudgetExceeded               bool
	CorrectionReleaseEligibility                  *reviewtransaction.CompactAbandonEligibility
	UnachievableLensAttempts                      []reviewtransaction.CompactUnachievableLensAttempt
}

// ---------------------------------------------------------------------------
// Primitives

func reviewTransitionArgumentToken(argument ReviewTransitionArgument) string {
	return "--" + strings.ReplaceAll(argument.Name, "_", "-") + "=" + argument.Value
}

func reviewTokenizedTransitionArguments(arguments []ReviewTransitionArgument) []ReviewTransitionArgument {
	tokenized := make([]ReviewTransitionArgument, len(arguments))
	for index, argument := range arguments {
		argument.Token = reviewTransitionArgumentToken(argument)
		tokenized[index] = argument
	}
	return tokenized
}

func reviewTransitionCommandVerb(operation string) (string, bool) {
	metadata, known := reviewIntegrationOperationByName(operation)
	if !known {
		return "", false
	}
	return metadata.Command, true
}

func reviewTransitionCommandLine(operation string, arguments []ReviewTransitionArgument) string {
	verb, known := reviewTransitionCommandVerb(operation)
	if !known {
		return ""
	}
	words := make([]string, 0, len(arguments)+3)
	words = append(words, reviewTransitionCommandTool, "review", verb)
	for _, argument := range arguments {
		if argument.Token == "" {
			return ""
		}
		words = append(words, reviewTransitionShellWord(argument.Token))
	}
	return strings.Join(words, " ")
}

func reviewTransitionShellWord(token string) string {
	return pathquote.ShellWord(token)
}

func reviewNativeCaptureVerb(captureOperation string) (string, bool) {
	verb, found := strings.CutPrefix(captureOperation, reviewNativeCaptureOperationPrefix)
	if !found || verb == "" {
		return "", false
	}
	return verb, true
}

func reviewCaptureResultCommandName() string {
	return "lsh review capture-result"
}

func reviewExecuteTransition(reason, operation string, arguments, preconditions []ReviewTransitionArgument, binding ReviewTransitionBinding, artifacts []ReviewTransitionArtifact) ReviewNextTransition {
	tokenized := reviewTokenizedTransitionArguments(arguments)
	return ReviewNextTransition{
		Kind:       reviewNextTransitionExecute,
		ReasonCode: reason,
		Execute: &ReviewTransitionExecution{
			Operation:     operation,
			Command:       reviewTransitionCommandLine(operation, tokenized),
			Arguments:     tokenized,
			Preconditions: preconditions,
			Binding:       binding,
			Artifacts:     artifacts,
		},
	}
}

func reviewCollectTransition(reason string, inputs ...ReviewTransitionInput) ReviewNextTransition {
	collected := make([]ReviewTransitionInput, 0, len(inputs))
	for _, input := range inputs {
		if _, native := reviewNativeCaptureVerb(input.CaptureOperation); native {
			input.Arguments = reviewTokenizedTransitionArguments(input.Arguments)
		}
		collected = append(collected, input)
	}
	return ReviewNextTransition{
		Kind:       reviewNextTransitionCollect,
		ReasonCode: reason,
		Collect:    &ReviewTransitionCollection{Inputs: collected},
	}
}

func reviewStopTransition(reason string) ReviewNextTransition {
	return ReviewNextTransition{Kind: reviewNextTransitionStop, ReasonCode: reason}
}

func reviewManagedAssetsStopTransition(agent model.AgentID, stale []string) ReviewNextTransition {
	transition := reviewStopTransition("managed_assets_outdated")
	transition.Continuation = managedAssetsContinuation(string(agent), stale)
	return transition
}

func reviewCorrectionContextBudgetStopTransition(repo string, agent model.AgentID, eligibility *reviewtransaction.CompactAbandonEligibility) ReviewNextTransition {
	transition := reviewStopTransition("correction_context_budget_exceeded")
	transition.Continuation = reviewCorrectionReleaseContinuation(repo, string(agent), eligibility)
	return transition
}

func reviewBindingArguments(binding ReviewTransitionBinding) []ReviewTransitionArgument {
	return []ReviewTransitionArgument{
		{Name: "lineage", Value: binding.LineageID},
		{Name: "expected-revision", Value: binding.Revision},
		{Name: "target", Value: binding.TargetIdentity},
	}
}

func reviewRepositoryContextArguments(binding ReviewTransitionBinding) []ReviewTransitionArgument {
	return []ReviewTransitionArgument{{Name: "repository-context", Value: binding.RepositoryContext}}
}

func reviewTargetArguments(status ReviewTargetStatusResult) []ReviewTransitionArgument {
	return []ReviewTransitionArgument{
		{Name: "target_identity", Value: status.TargetIdentity},
		{Name: "projection", Value: string(status.Projection.Projection)},
		{Name: "base_tree", Value: status.Projection.BaseTree},
		{Name: "candidate_tree", Value: status.Projection.CurrentCandidateTree},
	}
}

func reviewTransitionBinding(authority *ReviewTargetStatusAuthority, target, repositoryRoot string, repositoryContext ...string) ReviewTransitionBinding {
	binding := ReviewTransitionBinding{TargetIdentity: target, RepositoryRoot: repositoryRoot}
	if authority != nil {
		binding.LineageID = authority.LineageID
		binding.Revision = authority.Revision
	}
	if len(repositoryContext) > 0 {
		binding.RepositoryContext = repositoryContext[0]
	}
	return binding
}

func reviewTransitionSelectorArguments(arguments []ReviewTransitionArgument) *[]ReviewTransitionArgument {
	copied := append([]ReviewTransitionArgument{}, arguments...)
	return &copied
}

func reviewRootActionForTransition(action reviewtransaction.TargetStatusAction, transition *ReviewNextTransition) reviewtransaction.TargetStatusAction {
	if action != reviewtransaction.TargetStatusActionStop || transition == nil {
		return action
	}
	switch transition.Kind {
	case reviewNextTransitionCollect:
		return reviewtransaction.TargetStatusActionCollect
	case reviewNextTransitionExecute:
		return reviewtransaction.TargetStatusActionExecute
	}
	return action
}

// r3ReasonDescriptions holds the fixed sentence for the reasons that have one.
var r3ReasonDescriptions = map[string]string{
	"fresh_target_ready":                            "Target is unreviewed and ready for initial review start",
	"native_low_risk_verification":                  "Low risk candidate eligible for native verification",
	"lineage_selection_required":                    "Multiple lineages match target; select an explicit lineage",
	"reviewer_results_required":                     "Reviewer lens artifacts required for current revision",
	"targeted_validation_required":                  "Targeted validation run required for correction plan",
	reviewInconclusiveTargetedValidationReason:      "Captured targeted validation produced no verdict and consumed no correction attempt; restore validator access to the frozen candidate and run it again",
	"correction_plan_required":                      "Correction plan required to resolve review findings",
	"delivery_gate_required":                        "Delivery gate selection required before validation",
	"staged_workspace_overlay_recovery_unavailable": "Staged workspace overlay recovery is unavailable",
	"empty_base_diff_bootstrap_required":            "Committed base-diff has no paths; empty-root bootstrap is required",
	"lens_context_budget_exceeded":                  "Frozen reviewer context exceeds the native evidence budget",
	"acknowledged_boundary_reaches_head":            "The reviewed boundary advances on acknowledgement and reaches HEAD: every commit since the acknowledged boundary was empty, so nothing unreviewed remains between the boundary and the live candidate",
	"correction_context_budget_exceeded":            "Correction evidence and findings exceed the native context budget",
	"corrupted_or_unverifiable_authority":           "Review authority is corrupted or unverifiable",
	"correction_request_unavailable":                "Correction plan request cannot be built from the admitted review authority",
	"missing_authority_binding":                     "Target authority binding is missing",
	"unchanged_or_unverified_authority":             "Authority requires a changed or verified candidate",
	"native_stop_required":                          "Native stop transition required by authority",
	"captured_artifacts_unverifiable":               "Captured artifacts failed verification or are missing",
	"corrected_candidate_unavailable":               "Corrected candidate is unavailable for forecasted correction",
	"pre_pr_selector_unrepresentable":               "Selected base-ref cannot be represented for pre-PR gate",
	"manual_intervention_required":                  "Manual intervention is required to proceed",
}

func reviewReasonDescription(reason string) string {
	if description, fixed := r3ReasonDescriptions[reason]; fixed {
		return description
	}
	return strings.ReplaceAll(reason, "_", " ")
}

func newReviewForecast(head ReviewNextTransition) ReviewForecast {
	horizon := ForecastHorizonPartial
	if head.Kind == reviewNextTransitionStop {
		horizon = ForecastHorizonTerminal
	}
	return ReviewForecast{
		Horizon: horizon,
		Steps: []ReviewForecastItem{{
			Step:        1,
			Kind:        head.Kind,
			ReasonCode:  head.ReasonCode,
			Description: reviewReasonDescription(head.ReasonCode),
		}},
	}
}

// ---------------------------------------------------------------------------
// Routing decision

func newReviewNextTransition(status ReviewTargetStatusResult, selectedLenses []string, artifacts []ReviewTransitionArtifact, artifactErr error, input reviewNextTransitionInput) ReviewNextTransition {
	transition := resolveReviewNextTransition(status, selectedLenses, artifacts, artifactErr, input)
	if status.Applicability != reviewtransaction.TargetApplicabilityCurrent || status.Authority == nil ||
		transition.Kind != reviewNextTransitionCollect || transition.Collect == nil || !r3HasNativeCaptureInput(transition.Collect.Inputs) {
		return transition
	}
	assets := checkManagedReviewerAssets()
	if assets.stale() {
		return reviewManagedAssetsStopTransition(input.RuntimeAgent, assets.staleAssetIdentities())
	}
	return transition
}

func r3HasNativeCaptureInput(inputs []ReviewTransitionInput) bool {
	for _, input := range inputs {
		if _, native := reviewNativeCaptureVerb(input.CaptureOperation); native {
			return true
		}
	}
	return false
}

func resolveReviewNextTransition(status ReviewTargetStatusResult, selectedLenses []string, artifacts []ReviewTransitionArtifact, artifactErr error, input reviewNextTransitionInput) ReviewNextTransition {
	switch status.Applicability {
	case reviewtransaction.TargetApplicabilityCurrent:
		return r3CurrentAuthorityTransition(status, selectedLenses, artifacts, artifactErr, input)
	case reviewtransaction.TargetApplicabilityUnrelated:
		return r3UnrelatedTargetTransition(status, input)
	case reviewtransaction.TargetApplicabilityAmbiguous:
		arguments := append(reviewTargetArguments(status), ReviewTransitionArgument{Name: "candidates", Value: strings.Join(status.Candidates, ",")})
		return reviewCollectTransition("lineage_selection_required", ReviewTransitionInput{
			Name:             "lineage_selection",
			Schema:           "lsh.review-lineage-selection/v1",
			CaptureOperation: "external.select_lineage",
			Arguments:        arguments,
		})
	case reviewtransaction.TargetApplicabilityCorrupted:
		if status.Disposition != nil {
			return reviewDispositionTransition(status, input)
		}
	}
	return reviewStopTransition("corrupted_or_unverifiable_authority")
}

// r3UnrelatedTargetTransition routes a candidate no authority covers yet.
func r3UnrelatedTargetTransition(status ReviewTargetStatusResult, input reviewNextTransitionInput) ReviewNextTransition {
	if input.RDDModeResolved && !input.RDDMode.Enabled() {
		return reviewStopTransition("review_disabled")
	}
	if status.Action == reviewtransaction.TargetStatusActionStop && status.Replayability == reviewtransaction.ReplayabilityNotReplayable {
		switch {
		case status.passiveDeltaAfterAcknowledgement:
			return reviewStopTransition("acknowledged_predecessor_passive_delta")
		case status.acknowledgedBoundaryReachesHead:
			return reviewStopTransition("acknowledged_boundary_reaches_head")
		default:
			return reviewStopTransition("target_already_acknowledged")
		}
	}
	if input.Selector != nil && input.Selector.Kind == reviewtransaction.TargetBaseWorkspaceOverlay &&
		input.Selector.Projection == reviewtransaction.ProjectionStaged {
		return reviewStopTransition("staged_workspace_overlay_recovery_unavailable")
	}
	if len(status.Projection.Paths) == 0 {
		switch status.Projection.Kind {
		case reviewtransaction.TargetBaseDiff:
			return reviewStopTransition("empty_base_diff_bootstrap_required")
		case reviewtransaction.TargetCurrentChanges:
			return reviewCollectTransition("empty_candidate_base_ref_required", ReviewTransitionInput{
				Name:             "base_ref",
				Schema:           "lsh.review-base-ref-selection/v1",
				CaptureOperation: "external.select_base_ref",
				Arguments:        reviewTargetArguments(status),
			})
		}
	}
	if assets := checkManagedReviewerAssets(); assets.stale() {
		return reviewManagedAssetsStopTransition(input.RuntimeAgent, assets.staleAssetIdentities())
	}
	return reviewExecuteTransition("fresh_target_ready", "review.start",
		reviewStartArguments(status, input.StartLineage, input.RuntimeAgent, input.IntendedUntracked),
		[]ReviewTransitionArgument{{Name: "target_identity", Value: status.TargetIdentity}},
		ReviewTransitionBinding{LineageID: input.StartLineage, TargetIdentity: status.TargetIdentity},
		nil)
}

// r3CurrentAuthorityTransition routes a candidate an existing authority
// covers. Rows 3-6 apply to every state; the per-state rows follow.
func r3CurrentAuthorityTransition(status ReviewTargetStatusResult, selectedLenses []string, artifacts []ReviewTransitionArtifact, artifactErr error, input reviewNextTransitionInput) ReviewNextTransition {
	authority := status.Authority
	if authority == nil {
		return reviewStopTransition("missing_authority_binding")
	}
	state := authority.State
	root := status.repositoryRoot

	bindingTarget := status.TargetIdentity
	if state == reviewtransaction.StateValidating || state == reviewtransaction.StateCorrectionRequired ||
		(state == reviewtransaction.StateApproved && input.Acknowledgement != nil) {
		bindingTarget = reviewAuthorityTargetIdentity(status)
	}
	binding := reviewTransitionBinding(authority, bindingTarget, root, input.RepositoryContext)
	captureBinding := binding
	if authority.CapturePhaseRevision != "" {
		captureBinding.Revision = authority.CapturePhaseRevision
	}

	if state == reviewtransaction.StateApproved && input.Acknowledgement != nil {
		acknowledgement := *input.Acknowledgement
		if acknowledgement.LineageID != binding.LineageID || acknowledgement.TargetIdentity != binding.TargetIdentity ||
			acknowledgement.ExpectedRevision != binding.Revision {
			return reviewStopTransition("corrupted_or_unverifiable_authority")
		}
		return ReviewNextTransition{
			Kind:       reviewNextTransitionExecute,
			ReasonCode: "approved_acknowledgement_required",
			Execute:    reviewApprovedAcknowledgementTransition(root, acknowledgement),
		}
	}

	if input.CorrectionContextBudgetExceeded && (state == reviewtransaction.StateCorrectionRequired ||
		state == reviewtransaction.StateValidating || input.ValidationRequest != nil) {
		return reviewCorrectionContextBudgetStopTransition(root, input.RuntimeAgent, input.CorrectionReleaseEligibility)
	}
	if artifactErr != nil && (state == reviewtransaction.StateReviewing || input.ValidationRequest != nil) {
		return reviewStopTransition("captured_artifacts_unverifiable")
	}
	if state == reviewtransaction.StateReviewing && input.LensContextBudgetExceeded {
		return reviewStopTransition("lens_context_budget_exceeded")
	}
	if status.Action == reviewtransaction.TargetStatusActionStop &&
		state != reviewtransaction.StateReviewing && state != reviewtransaction.StateCorrectionRequired {
		return reviewStopTransition("native_stop_required")
	}

	switch state {
	case reviewtransaction.StateReviewing:
		if len(artifacts) != len(selectedLenses) {
			return reviewMissingCaptureTransition(captureBinding, selectedLenses, artifacts, input.CaptureContext, input.UnachievableLensAttempts, input.RuntimeAgent)
		}
		if input.ProviderRole == reviewerprovider.RoleRefuter {
			return reviewProviderRoleTransition("provider_refuter_required", captureBinding, input.ProviderRole, input.RuntimeAgent, nil)
		}
		return reviewStopTransition("manual_intervention_required")
	case reviewtransaction.StateCorrectionRequired:
		return r3CorrectionRequiredTransition(status, binding, captureBinding, artifactErr, input)
	case reviewtransaction.StateValidating:
		return reviewStopTransition("manual_intervention_required")
	case reviewtransaction.StateInvalidated:
		return reviewRecoveryCollection(status, binding, input)
	case reviewtransaction.StateApproved:
		if status.Action == reviewtransaction.TargetStatusActionRecover {
			return reviewRecoveryCollection(status, binding, input)
		}
		return reviewStopTransition("manual_intervention_required")
	case reviewtransaction.StateEscalated:
		status.ActionDisposition = reviewtransaction.RecoveryEscalated
		return reviewRecoveryCollection(status, binding, input)
	}
	return reviewStopTransition("manual_intervention_required")
}

// r3CorrectionRequiredTransition covers rows 10-17 of the current-authority
// table: recovery, targeted validation, and the correction plan.
func r3CorrectionRequiredTransition(status ReviewTargetStatusResult, binding, captureBinding ReviewTransitionBinding, artifactErr error, input reviewNextTransitionInput) ReviewNextTransition {
	root := status.repositoryRoot
	if status.Action == reviewtransaction.TargetStatusActionRecover {
		recoveryBinding := binding
		recoveryBinding.TargetIdentity = status.TargetIdentity
		return reviewRecoveryCollection(status, recoveryBinding, input)
	}
	if input.ValidationRequest != nil {
		if input.ProviderRole == reviewerprovider.RoleTargetedValidator {
			reason := "targeted_validation_required"
			if input.CapturedProviderTargetedValidatorInconclusive {
				reason = reviewInconclusiveTargetedValidationReason
			}
			validationBinding := captureBinding
			validationBinding.TargetIdentity = input.ValidationRequest.CorrectionTargetIdentity
			return reviewProviderRoleTransition(reason, validationBinding, input.ProviderRole, input.RuntimeAgent, input.ValidationRequest)
		}
		// Captured or not, a validation request without the validator role
		// has no route the agent can drive.
		return reviewStopTransition("manual_intervention_required")
	}
	request := input.CorrectionRequest
	if request == nil && artifactErr != nil && errors.Is(artifactErr, reviewtransaction.ErrCorrectionPlanRequestUnbuildable) {
		transition := reviewStopTransition("correction_request_unavailable")
		transition.Continuation = reviewCorrectionReleaseContinuation(root, string(input.RuntimeAgent), input.CorrectionReleaseEligibility)
		return transition
	}
	if input.CorrectionForecasted {
		if request == nil {
			return reviewStopTransition("corrupted_or_unverifiable_authority")
		}
		transition := reviewStopTransition("corrected_candidate_unavailable")
		transition.CorrectionRequest = request
		return transition
	}
	if request == nil {
		return reviewStopTransition("corrupted_or_unverifiable_authority")
	}
	arguments := reviewBindingArguments(captureBinding)
	arguments = append(arguments, reviewRepositoryContextArguments(captureBinding)...)
	arguments = append(arguments, ReviewTransitionArgument{Name: "request-hash", Value: request.RequestHash})
	transition := reviewCollectTransition("correction_plan_required", ReviewTransitionInput{
		Name:             "correction_lines",
		Schema:           "lsh.review-correction-plan/v1",
		CaptureOperation: reviewCaptureCorrectionPlanOperation,
		Arguments:        arguments,
		Submission:       reviewCorrectionPlanSubmission(input.Contract, captureBinding, *request),
	})
	transition.CorrectionRequest = request
	return transition
}

// ---------------------------------------------------------------------------
// START arguments and the reviewing re-entry

func reviewStartArguments(status ReviewTargetStatusResult, lineage string, runtime model.AgentID, intended reviewIntendedUntrackedScope) []ReviewTransitionArgument {
	contract := status.Contract
	if contract == "" {
		contract = ReviewIntegrationContractV2
	}
	arguments := make([]ReviewTransitionArgument, 0, 12)
	if status.repositoryRoot != "" {
		arguments = append(arguments, ReviewTransitionArgument{Name: "cwd", Value: status.repositoryRoot})
	}
	arguments = append(arguments,
		ReviewTransitionArgument{Name: "contract", Value: contract},
		ReviewTransitionArgument{Name: "target", Value: status.TargetIdentity},
	)
	if evidence := reviewStatusTargetEvidenceToken(status); evidence != "" {
		arguments = append(arguments, ReviewTransitionArgument{Name: "target-evidence", Value: evidence})
	}
	arguments = append(arguments, ReviewTransitionArgument{Name: "projection", Value: string(status.Projection.Projection)})
	switch status.Projection.Kind {
	case reviewtransaction.TargetBaseDiff:
		baseRef := status.Projection.BaseTree
		if selector := status.decision.Selector.BaseRef; r3IsCommitID(selector) {
			baseRef = selector
		}
		if status.committedRangeBaseRef != "" {
			baseRef = status.committedRangeBaseRef
		}
		arguments = append(arguments,
			ReviewTransitionArgument{Name: "base-ref", Value: baseRef},
			ReviewTransitionArgument{Name: "committed-only", Value: "true"},
		)
	case reviewtransaction.TargetBaseWorkspaceOverlay:
		arguments = append(arguments,
			ReviewTransitionArgument{Name: "base-ref", Value: status.Projection.BaseTree},
			ReviewTransitionArgument{Name: "workspace-overlay", Value: "true"},
		)
	}
	if strings.TrimSpace(lineage) != "" {
		arguments = append(arguments, ReviewTransitionArgument{Name: "lineage", Value: lineage})
	}
	if runtime != "" {
		arguments = append(arguments, ReviewTransitionArgument{Name: "agent", Value: string(runtime)})
	}
	if contract == ReviewIntegrationContractV2 {
		arguments = append(arguments, ReviewTransitionArgument{Name: "consent", Value: string(reviewConsentModeRelay)})
	}
	arguments = append(arguments, reviewStartIntendedUntrackedArguments(intended)...)
	return append(arguments, status.startOptions.arguments()...)
}

// r3IsCommitID reports whether value spells a full hexadecimal commit id.
func r3IsCommitID(value string) bool {
	if len(value) != reviewBaseRefCommitIDHexLength {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func reviewStatusTargetEvidenceToken(status ReviewTargetStatusResult) string {
	projection := status.Projection
	if projection.CurrentCandidateTree == "" || projection.PathsDigest == "" {
		return ""
	}
	token := formatReviewTargetEvidence(reviewtransaction.Snapshot{
		Kind:          projection.Kind,
		Projection:    projection.Projection,
		BaseTree:      projection.BaseTree,
		CandidateTree: projection.CurrentCandidateTree,
		PathsDigest:   projection.PathsDigest,
	})
	evidence, err := parseReviewTargetEvidenceToken(token)
	if err != nil || evidence.identity() != status.TargetIdentity {
		return ""
	}
	return token
}

func reviewStartStatusContinuation(state reviewtransaction.CompactState, revision string, runtime model.AgentID, repositoryContext string) *ReviewNextTransition {
	initial := state.InitialSnapshot
	var selectors []ReviewTransitionArgument
	switch initial.Kind {
	case reviewtransaction.TargetBaseDiff:
		selectors = []ReviewTransitionArgument{
			{Name: "base-ref", Value: initial.BaseTree},
			{Name: "committed-only", Value: "true"},
		}
	case reviewtransaction.TargetCurrentChanges:
		projection := initial.Projection
		if projection == "" {
			projection = reviewtransaction.ProjectionWorkspace
		}
		selectors = []ReviewTransitionArgument{{Name: "projection", Value: string(projection)}}
	case reviewtransaction.TargetBaseWorkspaceOverlay:
		selectors = []ReviewTransitionArgument{
			{Name: "base-ref", Value: initial.BaseTree},
			{Name: "workspace-overlay", Value: "true"},
		}
		if initial.Projection == reviewtransaction.ProjectionStaged {
			selectors = append(selectors, ReviewTransitionArgument{Name: "projection", Value: string(reviewtransaction.ProjectionStaged)})
		}
	default:
		return nil
	}
	arguments := []ReviewTransitionArgument{
		{Name: "contract", Value: ReviewIntegrationContractV2},
		{Name: "next-transition", Value: "true"},
		{Name: "lineage", Value: state.LineageID},
		{Name: "repository-context", Value: repositoryContext},
	}
	if runtime != "" {
		arguments = append(arguments, ReviewTransitionArgument{Name: "agent", Value: string(runtime)})
	}
	arguments = append(arguments, selectors...)
	transition := reviewExecuteTransition("review_status_required", "review.status", arguments,
		[]ReviewTransitionArgument{{Name: "state", Value: string(reviewtransaction.StateReviewing)}},
		ReviewTransitionBinding{LineageID: state.LineageID, Revision: revision, TargetIdentity: initial.Identity},
		nil)
	tokenized := transition.Execute.Arguments
	transition.Execute.SelectorArguments = reviewTransitionSelectorArguments(tokenized[len(tokenized)-len(selectors):])
	return &transition
}

// ---------------------------------------------------------------------------
// Disposition route

func reviewDispositionTransition(status ReviewTargetStatusResult, input reviewNextTransitionInput) ReviewNextTransition {
	disposition := status.Disposition
	provider := []ReviewTransitionArgument{
		{Name: "plan-digest", Value: disposition.PlanDigest},
		{Name: "inventory-revision", Value: disposition.AuthorityInventoryRevision},
	}
	if strings.TrimSpace(input.RepairActor) != "" && strings.TrimSpace(input.RepairReason) != "" &&
		strings.TrimSpace(input.RepairAuthorization) != "" {
		arguments := append(append([]ReviewTransitionArgument{}, provider...),
			ReviewTransitionArgument{Name: "actor", Value: input.RepairActor},
			ReviewTransitionArgument{Name: "reason", Value: input.RepairReason},
			ReviewTransitionArgument{Name: "authorization", Value: "provided"},
		)
		preconditions := []ReviewTransitionArgument{
			{Name: "plan_digest", Value: disposition.PlanDigest},
			{Name: "authority_inventory_revision", Value: disposition.AuthorityInventoryRevision},
			{Name: "disposition_authorization", Value: "provided"},
		}
		binding := ReviewTransitionBinding{
			LineageID:      disposition.SeedLineageID,
			Revision:       disposition.SeedExpectedRevision,
			TargetIdentity: status.TargetIdentity,
		}
		return reviewExecuteTransition("disposition_authorized", "review.repair", arguments, preconditions, binding, nil)
	}
	return reviewCollectTransition("disposition_authorization_required", ReviewTransitionInput{
		Name:             "disposition_authorization",
		Schema:           reviewtransaction.AuthorityDispositionAuthorizationSchema,
		CaptureOperation: "external.authorize_repair",
		Arguments:        provider,
	})
}

// ---------------------------------------------------------------------------
// Reviewer capture offers

func newReviewCaptureContext(state reviewtransaction.CompactState, revision string, frozen reviewtransaction.FrozenCandidateContext) (*reviewCaptureContext, error) {
	subjects := make([]reviewtransaction.ArtifactSubject, 0, len(state.SelectedLenses))
	for order, lens := range state.SelectedLenses {
		subject, err := reviewtransaction.NewArtifactSubject(state, revision, frozen, lens, order, "")
		if err != nil {
			return nil, fmt.Errorf("derive restart artifact subject %d: %w", order, err)
		}
		subjects = append(subjects, subject)
	}
	return &reviewCaptureContext{FrozenContext: frozen, ArtifactSubjects: subjects}, nil
}

func reviewCaptureInput(binding ReviewTransitionBinding, lens string, order int, context *reviewCaptureContext, runtime ...model.AgentID) ReviewTransitionInput {
	arguments := reviewBindingArguments(binding)
	if binding.RepositoryContext != "" {
		arguments = append(arguments, reviewRepositoryContextArguments(binding)...)
	}
	arguments = append(arguments,
		ReviewTransitionArgument{Name: "lens", Value: lens},
		ReviewTransitionArgument{Name: "order", Value: strconv.Itoa(order)},
	)
	input := ReviewTransitionInput{
		Name:             "reviewer_result",
		Schema:           reviewReviewerSchemaID,
		CaptureOperation: reviewCaptureResultCaptureOperation,
	}
	if context != nil && order >= 0 && order < len(context.ArtifactSubjects) {
		subject := context.ArtifactSubjects[order]
		input.ArtifactSubject = &subject
		arguments = append(arguments, ReviewTransitionArgument{Name: "subject-hash", Value: subject.SubjectHash})
		input.BaseTree = context.FrozenContext.BaseTree
		input.CandidateTree = context.FrozenContext.CandidateTree
	}
	if len(runtime) > 0 && reviewProviderCaptureRuntime(runtime[0]) {
		arguments = append(arguments, ReviewTransitionArgument{Name: "agent", Value: string(runtime[0])})
	}
	input.Arguments = arguments
	return input
}

func reviewMissingCaptureTransition(binding ReviewTransitionBinding, selectedLenses []string, artifacts []ReviewTransitionArtifact, context *reviewCaptureContext, unachievable []reviewtransaction.CompactUnachievableLensAttempt, runtime ...model.AgentID) ReviewNextTransition {
	var provider model.AgentID
	if len(runtime) > 0 && reviewProviderCaptureRuntime(runtime[0]) {
		provider = runtime[0]
	}
	captured := make(map[int]bool, len(artifacts))
	for _, artifact := range artifacts {
		captured[artifact.SelectedOrder] = true
	}

	var slots []ReviewUnachievableLensSlot
	for _, attempt := range unachievable {
		if attempt.SelectedOrder < 0 || attempt.SelectedOrder >= len(selectedLenses) || captured[attempt.SelectedOrder] {
			continue
		}
		slots = append(slots, reviewUnachievableLensSlotEntry(binding, attempt))
	}
	if len(slots) > 0 {
		transition := reviewStopTransition("unachievable_lens_slot")
		transition.UnachievableLensSlots = &slots
		return transition
	}

	inputs := make([]ReviewTransitionInput, 0, len(selectedLenses))
	for order, lens := range selectedLenses {
		if captured[order] {
			continue
		}
		if provider != "" {
			inputs = append(inputs, reviewCaptureInput(binding, lens, order, context, provider))
		} else {
			inputs = append(inputs, reviewCaptureInput(binding, lens, order, context))
		}
	}
	if len(inputs) == 0 {
		return reviewStopTransition("captured_result_selection_unavailable")
	}
	return reviewCollectTransition("reviewer_results_required", inputs...)
}

func reviewUnachievableLensSlotEntry(binding ReviewTransitionBinding, attempt reviewtransaction.CompactUnachievableLensAttempt) ReviewUnachievableLensSlot {
	arguments := reviewBindingArguments(binding)
	if binding.RepositoryContext != "" {
		arguments = append(arguments, reviewRepositoryContextArguments(binding)...)
	}
	arguments = append(arguments,
		ReviewTransitionArgument{Name: "request-hash", Value: attempt.SubjectHash},
		ReviewTransitionArgument{Name: "withdraw", Value: "true"},
	)
	tokenized := reviewTokenizedTransitionArguments(arguments)
	return ReviewUnachievableLensSlot{
		Lens:          attempt.Lens,
		SelectedOrder: attempt.SelectedOrder,
		SubjectHash:   attempt.SubjectHash,
		Reason:        attempt.Reason,
		Detail:        attempt.Detail,
		Withdraw: ReviewUnachievableLensWithdraw{
			Operation: reviewCaptureUnachievableCaptureOperation,
			Command:   reviewTransitionCommandLine(reviewCaptureUnachievableCaptureOperation, tokenized),
			Arguments: tokenized,
			Binding:   binding,
		},
	}
}

// ---------------------------------------------------------------------------
// Provider role offers

func reviewProviderRoleInputName(role reviewProviderRole) string {
	return "provider_" + strings.ReplaceAll(string(role), "-", "_")
}

func reviewProviderRoleBindingArguments(binding ReviewTransitionBinding, role reviewProviderRole, validation *reviewtransaction.TargetedValidationRequest) ([]ReviewTransitionArgument, ReviewTransitionInput, error) {
	if binding.LineageID == "" || !providerSHA256(binding.Revision) || !providerSHA256(binding.TargetIdentity) ||
		reviewtransaction.ValidateReviewRepositoryContextHandle(binding.RepositoryContext) != nil {
		// refusal:by-design world-action: the binding comes from the admitted authority; an incomplete one is a producer defect fixed in code
		return nil, ReviewTransitionInput{}, errors.New("provider role binding is incomplete")
	}
	arguments := append(reviewBindingArguments(binding), reviewRepositoryContextArguments(binding)...)
	switch role {
	case reviewerprovider.RoleRefuter:
		return arguments, ReviewTransitionInput{
			Name:             reviewProviderRoleInputName(role),
			Schema:           reviewRefuterSchemaID,
			CaptureOperation: reviewCaptureRefuterCaptureOperation,
		}, nil
	case reviewerprovider.RoleTargetedValidator:
		if validation == nil {
			// refusal:by-design world-action: the frozen request is read from authority before this call; its absence is a producer defect fixed in code
			return nil, ReviewTransitionInput{}, errors.New("provider targeted validator input requires the frozen validation request")
		}
		arguments = append(arguments, ReviewTransitionArgument{Name: "request-hash", Value: validation.RequestHash})
		return arguments, ReviewTransitionInput{
			Name:              reviewProviderRoleInputName(role),
			Schema:            reviewValidatorSchemaID,
			CaptureOperation:  reviewCaptureValidationCaptureOperation,
			ValidationRequest: validation,
		}, nil
	}
	// refusal:by-design world-action: only the refuter and targeted validator roles have capture inputs; another role is a caller defect fixed in code
	return nil, ReviewTransitionInput{}, fmt.Errorf("unsupported provider role %q", role)
}

func reviewProviderCompiledRoleExecuteInput(binding ReviewTransitionBinding, role reviewProviderRole, runtime model.AgentID, validation *reviewtransaction.TargetedValidationRequest) (ReviewTransitionInput, error) {
	arguments, input, err := reviewProviderRoleBindingArguments(binding, role, validation)
	if err != nil {
		return ReviewTransitionInput{}, err
	}
	input.Arguments = append(arguments,
		ReviewTransitionArgument{Name: "agent", Value: string(runtime)},
		ReviewTransitionArgument{Name: "execute", Value: "true"},
	)
	return input, nil
}

func reviewProviderRoleTransition(reason string, binding ReviewTransitionBinding, role reviewProviderRole, runtime model.AgentID, validation *reviewtransaction.TargetedValidationRequest) ReviewNextTransition {
	if !reviewProviderCaptureRuntime(runtime) {
		return reviewStopTransition("captured_artifacts_unverifiable")
	}
	input, err := reviewProviderCompiledRoleExecuteInput(binding, role, runtime, validation)
	if err != nil {
		return reviewStopTransition("captured_artifacts_unverifiable")
	}
	return reviewCollectTransition(reason, input)
}

// ---------------------------------------------------------------------------
// Correction plan submission

func reviewCorrectionPlanSubmission(contract string, binding ReviewTransitionBinding, request reviewtransaction.CorrectionPlanRequest) *ReviewTransitionSubmission {
	if contract != ReviewIntegrationContractV2 || binding.RepositoryContext == "" {
		return nil
	}
	tokens := []string{
		"--lineage=" + binding.LineageID,
		"--expected-revision=" + binding.Revision,
		"--target=" + binding.TargetIdentity,
		"--request-hash=" + request.RequestHash,
		"--repository-context=" + binding.RepositoryContext,
		"--correction-lines=" + reviewSubmissionValuePlaceholder,
	}
	return &ReviewTransitionSubmission{
		OperationToken: "capture-correction-plan",
		ArgumentTokens: tokens,
		Value: &ReviewTransitionSubmissionValue{
			Slot:                 "correction_lines",
			Domain:               "positive_correction_lines",
			Minimum:              1,
			Maximum:              request.CorrectionBudget,
			SubstitutionLocation: len(tokens) - 1,
		},
	}
}

// ---------------------------------------------------------------------------
// Recovery

func reviewRecoveryCollection(status ReviewTargetStatusResult, binding ReviewTransitionBinding, input reviewNextTransitionInput) ReviewNextTransition {
	disposition := status.ActionDisposition
	if disposition == "" {
		disposition = reviewtransaction.RecoveryInvalidated
	}

	selectorApplies := input.Selector != nil && !input.Selector.SelectorFreeAccountingOnlyRecovery
	var selectorArguments []ReviewTransitionArgument
	if selectorApplies {
		selector := input.Selector
		if selector.Recovery == nil {
			return r3RecoveryTargetUnrepresentable(status)
		}
		if status.TargetIdentity == reviewAuthorityTargetIdentity(status) &&
			(disposition != reviewtransaction.RecoveryInvalidated || selector.Recovery.Kind != reviewtransaction.TargetCurrentChanges) {
			return reviewStopTransition("recovery_scope_unchanged")
		}
		arguments, representable := selector.recoveryArguments(input.IntendedUntracked)
		if !representable {
			return r3RecoveryTargetUnrepresentable(status)
		}
		selectorArguments = arguments
	}

	explicit := input.RecoveryInputsProvided || input.Reason != "" || input.Actor != "" || input.Authorization != ""
	if input.Successor != "" && (!explicit || input.recoveryAuthorized(binding)) {
		arguments := []ReviewTransitionArgument{
			{Name: "predecessor-lineage", Value: binding.LineageID},
			{Name: "expected-predecessor-revision", Value: binding.Revision},
			{Name: "successor-lineage", Value: input.Successor},
			{Name: "disposition", Value: string(disposition)},
		}
		authorization := "native"
		if explicit {
			authorization = "provided"
			arguments = append(arguments,
				ReviewTransitionArgument{Name: "reason", Value: input.Reason},
				ReviewTransitionArgument{Name: "actor", Value: input.Actor},
				ReviewTransitionArgument{Name: "maintainer-authorization", Value: input.Authorization},
			)
		}
		arguments = append(arguments, selectorArguments...)
		var authorityState reviewtransaction.State
		if status.Authority != nil {
			authorityState = status.Authority.State
		}
		preconditions := []ReviewTransitionArgument{
			{Name: "state", Value: string(authorityState)},
			{Name: "recovery_authorization", Value: authorization},
		}
		transition := reviewExecuteTransition("recovery_authorized", "review.recover", arguments, preconditions, binding, nil)
		if selectorApplies {
			transition.Execute.SelectorArguments = reviewTransitionSelectorArguments(selectorArguments)
		}
		return transition
	}

	arguments := append(reviewBindingArguments(binding), ReviewTransitionArgument{Name: "disposition", Value: string(disposition)})
	return reviewCollectTransition("recovery_authorization_required", ReviewTransitionInput{
		Name:             "recovery_authorization",
		Schema:           "lsh.review-recovery-authorization/v1",
		CaptureOperation: "external.authorize_recovery",
		Arguments:        arguments,
	})
}

// r3RecoveryTargetUnrepresentable asks the agent to choose a recovery target
// the selector could not express.
func r3RecoveryTargetUnrepresentable(status ReviewTargetStatusResult) ReviewNextTransition {
	return reviewCollectTransition("recovery_target_unrepresentable", ReviewTransitionInput{
		Name:             "recovery_target_selector",
		Schema:           "lsh.review-recovery-target-selection/v1",
		CaptureOperation: "external.select_recovery_target",
		Arguments:        reviewTargetArguments(status),
	})
}

func (selector reviewTransitionSelector) recoveryArguments(scope reviewIntendedUntrackedScope) ([]ReviewTransitionArgument, bool) {
	target := selector.Recovery
	if target == nil {
		return nil, false
	}
	baseRef := target.BaseRef
	if baseRef == "" {
		baseRef = selector.BaseRef
	}
	switch target.Kind {
	case reviewtransaction.TargetCurrentChanges:
		if target.Projection == reviewtransaction.ProjectionStaged {
			return []ReviewTransitionArgument{{Name: "projection", Value: string(reviewtransaction.ProjectionStaged)}}, true
		}
		if !scope.Declared {
			return nil, true
		}
		if scope.Digest == "" {
			return nil, false
		}
		mode := "exclude"
		if len(target.IntendedUntracked) > 0 {
			mode = "select"
		}
		arguments := []ReviewTransitionArgument{
			{Name: "untracked-scope", Value: mode},
			{Name: "expected-untracked-inventory", Value: scope.Digest},
		}
		for _, path := range target.IntendedUntracked {
			arguments = append(arguments, ReviewTransitionArgument{Name: "intended-untracked", Value: path})
		}
		return arguments, true
	case reviewtransaction.TargetBaseDiff:
		if baseRef == "" || target.Projection != reviewtransaction.ProjectionWorkspace {
			return nil, false
		}
		return []ReviewTransitionArgument{
			{Name: "base-ref", Value: baseRef},
			{Name: "committed-only", Value: "true"},
		}, true
	case reviewtransaction.TargetBaseWorkspaceOverlay:
		if baseRef == "" || target.Projection != reviewtransaction.ProjectionStaged {
			return nil, false
		}
		return []ReviewTransitionArgument{
			{Name: "base-ref", Value: baseRef},
			{Name: "projection", Value: string(reviewtransaction.ProjectionStaged)},
			{Name: "workspace-overlay", Value: "true"},
		}, true
	}
	return nil, false
}

func reviewTransitionRecoveryAuthorization(binding ReviewTransitionBinding, successor, actor, reason string) string {
	lines := []string{
		"lsh.review-recovery-authorization/v1",
		"predecessor_lineage=" + binding.LineageID,
		"predecessor_revision=" + binding.Revision,
		"target_identity=" + binding.TargetIdentity,
	}
	if successor != "" {
		lines = append(lines, "successor_lineage="+successor)
	}
	lines = append(lines, "actor="+actor, "reason="+reason)
	return strings.Join(lines, "\n")
}

func (input reviewNextTransitionInput) recoveryAuthorized(binding ReviewTransitionBinding) bool {
	if input.Successor == "" || input.Reason == "" || input.Actor == "" {
		return false
	}
	successor := ""
	if input.Selector != nil && !input.Selector.SelectorFreeAccountingOnlyRecovery {
		successor = input.Successor
	}
	return input.Authorization == reviewTransitionRecoveryAuthorization(binding, successor, input.Actor, input.Reason)
}
