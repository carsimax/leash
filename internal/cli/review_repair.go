package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// ReviewIntegrationRepairSchemaV2 identifies the negotiated repair result.
const ReviewIntegrationRepairSchemaV2 = "lsh.review-integration.repair/v2"

// ReviewIntegrationRepairSchemaIDV2 is the published repair schema's $id.
const ReviewIntegrationRepairSchemaIDV2 = "https://lsh.dev/contracts/review-integration/v2/schemas/repair.schema.json"

// reviewRepairTruncatedContinuation is the continuation of a preflight whose
// bounded assessment was truncated.
const reviewRepairTruncatedContinuation = "this authority store exceeds the bounded repair assessment, so nothing was classified here; classify every entry with `lsh review inspect-authority`"

const r8ReviewRepairOperation = "review.repair"

// ReviewRepairMode is preflight or execute.
type ReviewRepairMode string

const (
	ReviewRepairModePreflight ReviewRepairMode = "preflight"
	ReviewRepairModeExecute   ReviewRepairMode = "execute"
)

// ReviewRepairProviderInputs is the legacy classified-repair provider input
// block; this command never populates it.
type ReviewRepairProviderInputs struct {
	Class               reviewtransaction.AuthorityRepairClass       `json:"class"`
	LineageID           string                                       `json:"lineage_id"`
	ExpectedRevision    string                                       `json:"expected_revision"`
	Cause               reviewtransaction.AuthorityRepairCause       `json:"cause"`
	Disposition         reviewtransaction.AuthorityRepairDisposition `json:"disposition"`
	RepositoryBinding   string                                       `json:"repository_binding"`
	AuthorizationSchema string                                       `json:"authorization_schema"`
}

// ReviewRepairDispositionProviderInputs are the provider-owned values a leaf
// authority disposition execution must echo.
type ReviewRepairDispositionProviderInputs struct {
	PlanDigest                 string `json:"plan_digest"`
	AuthorityInventoryRevision string `json:"authority_inventory_revision"`
	SeedLineageID              string `json:"seed_lineage_id,omitempty"`
	SeedExpectedRevision       string `json:"seed_expected_revision,omitempty"`
	RepositoryBinding          string `json:"repository_binding,omitempty"`
}

// ReviewRepairDispositionExecution is the public projection of a committed
// disposition audit record: no paths, actor or reason.
type ReviewRepairDispositionExecution struct {
	Schema                     string `json:"schema"`
	Status                     string `json:"status"`
	LineageID                  string `json:"lineage_id"`
	PlanDigest                 string `json:"plan_digest"`
	AuthorityInventoryRevision string `json:"authority_inventory_revision"`
	AnomalyClass               string `json:"anomaly_class"`
	AuthorizationSHA256        string `json:"authorization_sha256"`
}

// ReviewRepairResult is the output of `lsh review repair`.
type ReviewRepairResult struct {
	Schema                    string                                           `json:"schema"`
	Contract                  string                                           `json:"contract"`
	Operation                 string                                           `json:"operation"`
	Mode                      ReviewRepairMode                                 `json:"mode"`
	Assessment                reviewtransaction.AuthorityRepairAssessment      `json:"assessment"`
	Continuation              string                                           `json:"continuation,omitempty"`
	ProviderInputs            *ReviewRepairProviderInputs                      `json:"provider_inputs,omitempty"`
	RequiredInputs            []string                                         `json:"required_inputs"`
	DispositionProviderInputs *ReviewRepairDispositionProviderInputs           `json:"disposition_provider_inputs,omitempty"`
	DispositionSelectors      []reviewtransaction.AuthorityDispositionSelector `json:"disposition_selectors,omitempty"`
	DispositionExecution      *ReviewRepairDispositionExecution                `json:"disposition_execution,omitempty"`
}

// errInvalidReviewRepairDispositionSelectors rejects a malformed selector list.
// refusal:by-design human-authority: selectors come only from a provider preflight; no command repairs a forged list
var errInvalidReviewRepairDispositionSelectors = errors.New("review repair preflight disposition selectors are invalid")

// reviewRepairOperationError reports a repair step that failed after the
// request itself was accepted.
type reviewRepairOperationError struct {
	message string
	cause   error
}

func (err *reviewRepairOperationError) Error() string { return err.message + ": " + err.cause.Error() }

func (err *reviewRepairOperationError) Unwrap() error { return err.cause }

const r8ReviewRepairDetails = "Assess the review authority inventory and execute only an admitted leaf authority disposition plan. Preflight is read-only and never supplies maintainer authorization. For content-mismatched leaves or historical entries, repeat preflight with one exact selector when offered.\n\n" +
	"To release an isolated canonical rejected-validator terminal:\n" +
	"1. Run lsh review repair --preflight --contract " + ReviewIntegrationContractV2 + " --cwd <repo>.\n" +
	"2. Repeat with --successor-lineage <successor_lineage_id> and --successor-revision <successor_expected_revision> from the selected successor-only disposition_selectors entry. Copy the three values from disposition_provider_inputs, not assessment.authorization_schema (legacy classified repair). If repository_binding is absent, this recipe does not apply.\n" +
	"3. If you authorize release, re-run the same exact selection without --preflight. Pass --plan-digest and --inventory-revision from those inputs, plus --actor, --reason, and the binding as a single --authorization argument. Use the same single-line actor and reason in the binding, with surrounding whitespace trimmed.\n\n" +
	"--authorization is exactly eight LF-separated lines with no trailing newline:\n\n" +
	reviewtransaction.AuthorityDispositionAuthorizationSchema + "\n" +
	"schema=" + reviewtransaction.AuthorityDispositionPlanSchema + "\n" +
	"repository=<repository_binding>\n" +
	"class=" + reviewtransaction.RejectedValidatorDispositionClass + "\n" +
	"plan_digest=<plan_digest>\n" +
	"inventory_revision=<authority_inventory_revision>\n" +
	"actor=<actor>\n" +
	"reason=<reason>\n\n" +
	"This releases active authority without approving the candidate, changing the rejected verdict, restoring the consumed correction, or starting another review. It does not authorize delivery."

type r8RepairRequest struct {
	cwd, contract, lineage                       string
	preflight                                    bool
	actor, reason, planDigest, inventoryRevision string
	authorization                                string
	predecessorLineage, predecessorRevision      string
	successorLineage, successorRevision          string
	positional                                   bool
}

func (request r8RepairRequest) anyExecutionInput() bool {
	return request.actor != "" || request.reason != "" || request.planDigest != "" || request.inventoryRevision != "" || request.authorization != ""
}

func r8PreflightRefusal(message string) error {
	return reviewPreflightError(errors.New(message))
}

func runReviewRepair(ctx context.Context, args []string, stdout io.Writer) error {
	flags := newReviewFlagSet("review repair", stdout, r8ReviewRepairDetails)
	var request r8RepairRequest
	flags.StringVar(&request.cwd, "cwd", ".", "repository path")
	flags.StringVar(&request.contract, "contract", ReviewIntegrationContractV2, "review integration contract")
	flags.BoolVar(&request.preflight, "preflight", false, "perform deterministic read-only classification without authority mutation")
	flags.StringVar(&request.lineage, "lineage", "", "optional preflight selector or exact provider-owned lineage")
	flags.StringVar(&request.actor, "actor", "", "maintainer actor; never emitted in public output")
	flags.StringVar(&request.reason, "reason", "", "maintainer reason; never emitted in public output")
	flags.StringVar(&request.planDigest, "plan-digest", "", "exact provider-owned leaf authority disposition plan digest")
	flags.StringVar(&request.inventoryRevision, "inventory-revision", "", "exact provider-owned authority inventory revision the plan is bound to")
	flags.StringVar(&request.authorization, "authorization", "", "exact maintainer authorization binding for an eligible leaf authority disposition plan; never emitted in public output")
	flags.StringVar(&request.predecessorLineage, "predecessor-lineage", "", "exact predecessor lineage for a selected content-mismatched edge")
	flags.StringVar(&request.predecessorRevision, "predecessor-revision", "", "exact predecessor revision for a selected content-mismatched edge")
	flags.StringVar(&request.successorLineage, "successor-lineage", "", "exact successor or standalone authority lineage from a preflight selector")
	flags.StringVar(&request.successorRevision, "successor-revision", "", "exact authority revision from the selected preflight entry")
	if err := parseReviewFlags(flags, args); err != nil {
		return err
	}
	if reviewHelpRequested(args) {
		return nil
	}
	if flags.NArg() > 0 {
		return reviewPreflightError(errors.New("review repair received an unexpected positional argument"))
	}
	if err := validateReviewIntegrationContract(request.contract); err != nil {
		return reviewPreflightError(err)
	}
	if request.lineage != "" && !validReviewIntegrationLineage(request.lineage) {
		return reviewPreflightError(errors.New("review repair lineage is invalid"))
	}
	selectors, err := r8RepairSelectors(request)
	if err != nil {
		return err
	}

	root, err := (reviewtransaction.SnapshotBuilder{Repo: request.cwd}).ResolveRepositoryRoot(ctx)
	if err != nil {
		return &reviewRepairOperationError{message: "review repair could not resolve repository authority", cause: err}
	}
	if !request.preflight {
		if err := authorizeReviewAuthorityMutation(ctx, root); err != nil {
			return err
		}
	}
	assessment, err := reviewtransaction.AssessAuthorityRepairAtRepositoryRoot(ctx, root)
	if err != nil {
		return &reviewRepairOperationError{message: "review repair assessment failed safely", cause: err}
	}
	if request.preflight {
		return r8RunRepairPreflight(ctx, root, request, assessment, selectors, stdout)
	}
	return r8RunRepairExecution(ctx, root, request, assessment, selectors, stdout)
}

// r8RepairSelectors builds the optional exact or historical selector.
func r8RepairSelectors(request r8RepairRequest) ([]reviewtransaction.AuthorityDispositionSelector, error) {
	if request.predecessorLineage == "" && request.predecessorRevision == "" && request.successorLineage == "" && request.successorRevision == "" {
		return nil, nil
	}
	if request.predecessorLineage != "" || request.predecessorRevision != "" {
		if r8AnyBlank(request.predecessorLineage, request.predecessorRevision, request.successorLineage, request.successorRevision) {
			return nil, r8PreflightRefusal("review repair exact selector requires --predecessor-lineage --predecessor-revision --successor-lineage --successor-revision; run `lsh review repair --preflight` to obtain one")
		}
	} else if r8AnyBlank(request.successorLineage, request.successorRevision) {
		return nil, r8PreflightRefusal("review repair historical selector requires --successor-lineage --successor-revision; run `lsh review repair --preflight` to obtain one")
	}
	return []reviewtransaction.AuthorityDispositionSelector{{
		PredecessorLineageID:        request.predecessorLineage,
		PredecessorExpectedRevision: request.predecessorRevision,
		SuccessorLineageID:          request.successorLineage,
		SuccessorExpectedRevision:   request.successorRevision,
	}}, nil
}

func r8RunRepairPreflight(ctx context.Context, root string, request r8RepairRequest, assessment reviewtransaction.AuthorityRepairAssessment, selectors []reviewtransaction.AuthorityDispositionSelector, stdout io.Writer) error {
	if request.anyExecutionInput() {
		return reviewPreflightError(errors.New("review repair --preflight does not accept execution inputs"))
	}
	result := newReviewRepairPreflightResult(assessment)
	plan, err := reviewtransaction.DeriveAuthorityDispositionPlanAtRepo(ctx, root, "", "", selectors...)
	switch {
	case err == nil:
		if reviewtransaction.AdmitAuthorityDispositionClosure(plan) == nil {
			inputs := &ReviewRepairDispositionProviderInputs{PlanDigest: plan.PlanDigest, AuthorityInventoryRevision: plan.AuthorityInventoryRevision}
			if len(selectors) > 0 && assessment.Status == reviewtransaction.AuthorityRepairUnsupported && plan.AnomalyClass == reviewtransaction.RejectedValidatorDispositionClass {
				inputs.RepositoryBinding = plan.RepositoryBinding
			}
			result.DispositionProviderInputs = inputs
		}
	case len(selectors) > 0:
		return reviewPreflightError(err)
	default:
		result.DispositionSelectors = r8OfferedRepairSelectors(ctx, root)
	}
	if err := result.Validate(); err != nil {
		return fmt.Errorf("validate review repair preflight: %w", err)
	}
	return encodeReviewJSON(stdout, result)
}

// r8OfferedRepairSelectors lists the exact selectors a selectorless preflight
// offers: every listed selector when there are several, and a single one only
// when it selects a rejected-validator terminal.
func r8OfferedRepairSelectors(ctx context.Context, root string) []reviewtransaction.AuthorityDispositionSelector {
	listed, err := reviewtransaction.ListAuthorityDispositionSelectorsAtRepo(ctx, root)
	if err != nil {
		return nil
	}
	switch len(listed) {
	case 0:
		return nil
	case 1:
		plan, err := reviewtransaction.DeriveAuthorityDispositionPlanAtRepo(ctx, root, "", "", listed[0])
		if err != nil || plan.AnomalyClass != reviewtransaction.RejectedValidatorDispositionClass {
			return nil
		}
		return listed
	default:
		return listed
	}
}

func r8RunRepairExecution(ctx context.Context, root string, request r8RepairRequest, assessment reviewtransaction.AuthorityRepairAssessment, selectors []reviewtransaction.AuthorityDispositionSelector, stdout io.Writer) error {
	if !repairExecutionInputPresent(request) {
		if len(selectors) > 0 {
			return r8PreflightRefusal("review repair exact selector requires --plan-digest --inventory-revision --actor --reason --authorization; run `lsh review repair --preflight` with the selector first")
		}
		return r8PreflightRefusal("review repair executes only a leaf authority disposition plan; run `lsh review repair --preflight` and re-run with the --plan-digest and --inventory-revision it returns")
	}
	if r8AnyBlank(request.planDigest, request.inventoryRevision, request.actor, request.reason, request.authorization) {
		return r8PreflightRefusal("review repair leaf authority disposition execution requires --plan-digest --inventory-revision --actor --reason --authorization; run `lsh review repair --preflight` first to obtain --plan-digest and --inventory-revision")
	}
	record, err := reviewtransaction.RepairAuthorityDisposition(ctx, root, request.planDigest, request.inventoryRevision, request.actor, request.reason, request.authorization, selectors...)
	if err != nil {
		if record.LineageID == "" {
			return reviewPreflightError(err)
		}
		return &reviewRepairOperationError{message: "review repair leaf authority disposition execution did not complete", cause: err}
	}
	result, err := newReviewRepairDispositionExecutionResult(assessment, record)
	if err != nil {
		return &reviewRepairOperationError{message: "review repair leaf authority disposition execution produced an invalid audit record", cause: err}
	}
	if err := result.Validate(); err != nil {
		return fmt.Errorf("validate review repair leaf authority disposition execution: %w", err)
	}
	return encodeReviewJSON(stdout, result)
}

// repairExecutionInputPresent reports whether any disposition execution input
// was given.
func repairExecutionInputPresent(request r8RepairRequest) bool {
	return request.planDigest != "" || request.inventoryRevision != "" || request.authorization != ""
}

// newReviewRepairPreflightResult is the preflight result for one assessment.
func newReviewRepairPreflightResult(assessment reviewtransaction.AuthorityRepairAssessment) ReviewRepairResult {
	result := ReviewRepairResult{
		Schema:         ReviewIntegrationRepairSchemaV2,
		Contract:       ReviewIntegrationContractV2,
		Operation:      r8ReviewRepairOperation,
		Mode:           ReviewRepairModePreflight,
		Assessment:     assessment,
		RequiredInputs: []string{},
	}
	if assessment.Status == reviewtransaction.AuthorityRepairTruncated {
		result.Continuation = reviewRepairTruncatedContinuation
	}
	return result
}

// newReviewRepairDispositionExecutionResult projects a committed disposition
// audit record into the public execution result.
func newReviewRepairDispositionExecutionResult(assessment reviewtransaction.AuthorityRepairAssessment, record reviewtransaction.CompactReclaimRecord) (ReviewRepairResult, error) {
	proof := record.AuthorityDisposition
	if record.Status != reviewtransaction.CompactReclaimCommitted || proof == nil || strings.TrimSpace(record.LineageID) == "" {
		// refusal:by-design human-authority: the audit record was written by the executor itself; only a maintainer can judge it
		return ReviewRepairResult{}, errors.New("review repair leaf authority disposition audit record is invalid")
	}
	return ReviewRepairResult{
		Schema:         ReviewIntegrationRepairSchemaV2,
		Contract:       ReviewIntegrationContractV2,
		Operation:      r8ReviewRepairOperation,
		Mode:           ReviewRepairModeExecute,
		Assessment:     assessment,
		RequiredInputs: []string{},
		DispositionExecution: &ReviewRepairDispositionExecution{
			Schema:                     proof.Schema,
			Status:                     record.Status,
			LineageID:                  record.LineageID,
			PlanDigest:                 proof.PlanDigest,
			AuthorityInventoryRevision: proof.AuthorityInventoryRevision,
			AnomalyClass:               proof.AnomalyClass,
			AuthorizationSHA256:        proof.AuthorizationSHA256,
		},
	}, nil
}

// Validate checks that the result has a shape the published schema admits.
func (result ReviewRepairResult) Validate() error {
	if result.Schema != ReviewIntegrationRepairSchemaV2 || result.Contract != ReviewIntegrationContractV2 || result.Operation != r8ReviewRepairOperation {
		return errors.New("review repair result identity is invalid")
	}
	if err := result.Assessment.Validate(); err != nil {
		return fmt.Errorf("review repair assessment: %w", err)
	}
	wantContinuation := ""
	if result.Mode == ReviewRepairModePreflight && result.Assessment.Status == reviewtransaction.AuthorityRepairTruncated {
		wantContinuation = reviewRepairTruncatedContinuation
	}
	if result.Continuation != wantContinuation {
		// refusal:by-design world-action: the continuation follows the assessment status; a fresh preflight re-derives both
		return errors.New("review repair result continuation does not match its assessment status")
	}
	switch result.Mode {
	case ReviewRepairModePreflight:
		return result.r8ValidatePreflight()
	case ReviewRepairModeExecute:
		return result.r8ValidateExecution()
	default:
		return errors.New("review repair mode is invalid")
	}
}

func (result ReviewRepairResult) r8ValidatePreflight() error {
	if result.DispositionExecution != nil {
		return errors.New("review repair preflight contains execution output")
	}
	unsupported := result.Assessment.Status == reviewtransaction.AuthorityRepairUnsupported
	if inputs := result.DispositionProviderInputs; inputs != nil {
		if !validReviewCapabilitySHA256(inputs.PlanDigest) || !validReviewCapabilitySHA256(inputs.AuthorityInventoryRevision) {
			// refusal:by-design human-authority: the inputs are minted by the provider's own plan derivation, not by the caller
			return errors.New("review repair preflight disposition provider inputs are incomplete")
		}
		if inputs.RepositoryBinding != "" && (!unsupported || !r8LowerSHA256(inputs.RepositoryBinding) || inputs.SeedLineageID != "" || inputs.SeedExpectedRevision != "") {
			// refusal:by-design world-action: the binding is published only for an exact rejected-validator selection; a fresh preflight re-derives it
			return errors.New("review repair preflight disposition repository binding is invalid")
		}
	}
	if len(result.DispositionSelectors) > 0 {
		if !unsupported || result.ProviderInputs != nil || result.DispositionProviderInputs != nil || len(result.RequiredInputs) > 0 ||
			!r8ValidRepairSelectors(result.DispositionSelectors) {
			return errInvalidReviewRepairDispositionSelectors
		}
	}
	if result.ProviderInputs != nil || len(result.RequiredInputs) > 0 {
		return errors.New("stopped review repair preflight contains executable inputs")
	}
	return nil
}

func (result ReviewRepairResult) r8ValidateExecution() error {
	if result.ProviderInputs != nil || len(result.RequiredInputs) > 0 || result.DispositionProviderInputs != nil || len(result.DispositionSelectors) > 0 ||
		result.DispositionExecution == nil {
		return errors.New("review repair execution shape is invalid")
	}
	execution := result.DispositionExecution
	if execution.Schema != reviewtransaction.AuthorityDispositionProofSchema || execution.Status != reviewtransaction.CompactReclaimCommitted ||
		strings.TrimSpace(execution.LineageID) == "" || strings.TrimSpace(execution.AnomalyClass) == "" ||
		!validReviewCapabilitySHA256(execution.PlanDigest) || !validReviewCapabilitySHA256(execution.AuthorityInventoryRevision) ||
		!validReviewCapabilitySHA256(execution.AuthorizationSHA256) {
		// refusal:by-design human-authority: the execution block is projected from the executor's audit record; only a maintainer can judge it
		return errors.New("review repair disposition execution output is invalid")
	}
	return nil
}

// r8ValidRepairSelectors checks every selector's shape, their strict order by
// (predecessor, successor) lineage, and that no lineage carries two revisions.
func r8ValidRepairSelectors(selectors []reviewtransaction.AuthorityDispositionSelector) bool {
	revisions := map[string]string{}
	bind := func(lineage, revision string) bool {
		if known, ok := revisions[lineage]; ok && known != revision {
			return false
		}
		revisions[lineage] = revision
		return true
	}
	for index, selector := range selectors {
		if !validReviewIntegrationLineage(selector.SuccessorLineageID) || !r8LowerSHA256(selector.SuccessorExpectedRevision) {
			return false
		}
		historical := selector.PredecessorLineageID == "" && selector.PredecessorExpectedRevision == ""
		if !historical {
			if !validReviewIntegrationLineage(selector.PredecessorLineageID) || !r8LowerSHA256(selector.PredecessorExpectedRevision) ||
				selector.PredecessorLineageID == selector.SuccessorLineageID {
				return false
			}
			if !bind(selector.PredecessorLineageID, selector.PredecessorExpectedRevision) {
				return false
			}
		}
		if !bind(selector.SuccessorLineageID, selector.SuccessorExpectedRevision) {
			return false
		}
		if index > 0 {
			previous := selectors[index-1]
			if previous.PredecessorLineageID > selector.PredecessorLineageID ||
				(previous.PredecessorLineageID == selector.PredecessorLineageID && previous.SuccessorLineageID >= selector.SuccessorLineageID) {
				return false
			}
		}
	}
	return true
}

func r8LowerSHA256(value string) bool {
	return validReviewCapabilitySHA256(value) && value == strings.ToLower(value)
}
