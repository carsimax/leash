package reviewtransaction

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
)

const (
	CorrectionPlanRequestSchema   = "lsh.review-correction-plan-request/v1"
	CorrectionPlanRequestSchemaID = "https://lsh.dev/contracts/review-integration/v1/schemas/correction-plan-request.schema.json"
)

// ErrCorrectionPlanRequestUnbuildable marks admitted authority whose findings
// cannot form an actionable correction plan request.
var ErrCorrectionPlanRequestUnbuildable = errors.New("correction plan request cannot be built from admitted authority") // refusal:by-design world-action: admitted authority that cannot form a plan request needs a new review, not a command

var (
	errCorrectionPlanRequestBudgetInvalid        = errors.New("correction plan request budget is invalid")                 // refusal:by-design world-action: the budget comes from frozen authority; no command changes it
	errCorrectionPlanRequestNonActionableFinding = errors.New("correction plan request contains a non-actionable finding") // refusal:by-design world-action: a finding without concrete evidence needs a new review, not a command
)

// correctionPlanRequestUnbuildableError keeps the validation message while
// classifying it as ErrCorrectionPlanRequestUnbuildable.
type correctionPlanRequestUnbuildableError struct{ cause error }

func (err correctionPlanRequestUnbuildableError) Error() string { return err.cause.Error() }

func (err correctionPlanRequestUnbuildableError) Unwrap() []error {
	return []error{err.cause, ErrCorrectionPlanRequestUnbuildable}
}

// CorrectionPlanRequest is the provider-owned input for planning one bounded
// correction, built from compact authority.
type CorrectionPlanRequest struct {
	Schema           string                  `json:"schema"`
	RequestHash      string                  `json:"request_hash"`
	LineageID        string                  `json:"lineage_id"`
	ExpectedRevision string                  `json:"expected_revision"`
	TargetIdentity   string                  `json:"target_identity"`
	CorrectionBudget int                     `json:"correction_budget"`
	FixFindingIDs    []string                `json:"fix_finding_ids"`
	Findings         []CorrectionPlanFinding `json:"findings"`
}

// CorrectionPlanFinding is one fix finding projected with its admitted
// classification.
type CorrectionPlanFinding struct {
	ID                string            `json:"id"`
	Lens              string            `json:"lens"`
	Location          string            `json:"location"`
	Severity          string            `json:"severity"`
	Claim             string            `json:"claim"`
	ProofRefs         []string          `json:"proof_refs"`
	Evidence          string            `json:"evidence"`
	EvidenceClass     EvidenceClass     `json:"evidence_class"`
	CausalDisposition CausalDisposition `json:"causal_disposition"`
}

type tvCorrectionPlanPreimage struct {
	Schema           string                  `json:"schema"`
	LineageID        string                  `json:"lineage_id"`
	ExpectedRevision string                  `json:"expected_revision"`
	TargetIdentity   string                  `json:"target_identity"`
	CorrectionBudget int                     `json:"correction_budget"`
	FixFindingIDs    []string                `json:"fix_finding_ids"`
	Findings         []CorrectionPlanFinding `json:"findings"`
}

func correctionPlanRequestHash(request CorrectionPlanRequest) string {
	payload, _ := json.Marshal(tvCorrectionPlanPreimage{
		Schema:           request.Schema,
		LineageID:        request.LineageID,
		ExpectedRevision: request.ExpectedRevision,
		TargetIdentity:   request.TargetIdentity,
		CorrectionBudget: request.CorrectionBudget,
		FixFindingIDs:    request.FixFindingIDs,
		Findings:         request.Findings,
	})
	sum := sha256.Sum256(append([]byte(CorrectionPlanRequestSchema+"\x00"), payload...))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// ValidateCorrectionPlanRequest checks a request on its own. The first
// failing check wins.
func ValidateCorrectionPlanRequest(request CorrectionPlanRequest) error {
	if request.Schema != CorrectionPlanRequestSchema || validateLineageID(request.LineageID) != nil ||
		!validSHA256(request.RequestHash) || !validSHA256(request.ExpectedRevision) || !validSHA256(request.TargetIdentity) {
		return errors.New("correction plan request identity is incomplete") // refusal:by-design world-action: a malformed plan request is corrupt provider input no command can repair
	}
	if request.CorrectionBudget < 1 || request.CorrectionBudget > MaxCorrectionChangedLines {
		return errCorrectionPlanRequestBudgetInvalid
	}
	if !tvCanonicalNonEmpty(request.FixFindingIDs) || len(request.FixFindingIDs) != len(request.Findings) {
		return errors.New("correction plan request finding IDs are not canonical") // refusal:by-design world-action: a malformed plan request is corrupt provider input no command can repair
	}
	for index, finding := range request.Findings {
		if finding.ID != request.FixFindingIDs[index] || !tvActionablePlanFinding(finding) {
			return errCorrectionPlanRequestNonActionableFinding
		}
	}
	if correctionPlanRequestHash(request) != request.RequestHash {
		return errors.New("correction plan request hash does not match its binding") // refusal:by-design world-action: a tampered plan request is corrupt provider input no command can repair
	}
	return nil
}

func tvActionablePlanFinding(finding CorrectionPlanFinding) bool {
	structured := Finding{
		ID: finding.ID, Lens: finding.Lens, Location: finding.Location,
		Severity: finding.Severity, Claim: finding.Claim, ProofRefs: finding.ProofRefs,
	}
	if validateStructuredFinding(structured) != nil || !isConcreteEvidence(finding.Evidence) || !isSupportedEvidenceClass(finding.EvidenceClass) {
		return false
	}
	switch finding.CausalDisposition {
	case CausalIntroduced, CausalBehaviorActivated, CausalWorsened:
		return true
	default:
		return false
	}
}

// BuildCorrectionPlanRequest projects the admitted fix findings of an
// available compact correction into a plan request.
func BuildCorrectionPlanRequest(state CompactState, revision string) (CorrectionPlanRequest, error) {
	if revision != state.CapturePhaseRevision {
		return CorrectionPlanRequest{}, errors.New("correction plan request requires the exact compact capture phase") // refusal:by-design world-action: the caller holds a stale capture binding; it must reread the current authority instead of running a command
	}
	if state.State != StateCorrectionRequired || state.CorrectionAttemptConsumed() || len(state.FixFindingIDs) == 0 {
		return CorrectionPlanRequest{}, errors.New("correction plan request requires an available compact correction") // refusal:by-design world-action: the authority has no correction left to plan; the next step comes from the lifecycle, not a command
	}
	if !tvCanonicalNonEmpty(state.FixFindingIDs) {
		return CorrectionPlanRequest{}, errors.New("correction plan request finding IDs are not canonical") // refusal:by-design world-action: non-canonical frozen fix findings are corrupt stored authority no command can repair
	}
	findings, err := tvCorrectionPlanFindings(state)
	if err != nil {
		return CorrectionPlanRequest{}, err
	}
	request := CorrectionPlanRequest{
		Schema:           CorrectionPlanRequestSchema,
		LineageID:        state.LineageID,
		ExpectedRevision: revision,
		TargetIdentity:   state.CurrentSnapshot.Identity,
		CorrectionBudget: state.CorrectionBudget,
		FixFindingIDs:    append([]string(nil), state.FixFindingIDs...),
		Findings:         findings,
	}
	request.RequestHash = correctionPlanRequestHash(request)
	if err := ValidateCorrectionPlanRequest(request); err != nil {
		if errors.Is(err, errCorrectionPlanRequestBudgetInvalid) || errors.Is(err, errCorrectionPlanRequestNonActionableFinding) {
			return CorrectionPlanRequest{}, correctionPlanRequestUnbuildableError{cause: err}
		}
		return CorrectionPlanRequest{}, err
	}
	return request, nil
}

// tvCorrectionPlanFindings projects every fix finding with its admitted
// classification, in fix-ID order.
func tvCorrectionPlanFindings(state CompactState) ([]CorrectionPlanFinding, error) {
	view, err := state.CompactReviewView()
	if err != nil {
		return nil, err
	}
	if !tvCanonicalNonEmpty(view.FixFindingIDs) || !equalStrings(view.FixFindingIDs, state.FixFindingIDs) {
		return nil, errors.New("correction plan request findings are not satisfied by admitted compact authority") // refusal:by-design world-action: frozen fix findings that disagree with admitted evidence are corrupt stored authority no command can repair
	}
	if err := validateCompactReviewConsumerState(state, view); err != nil {
		return nil, err
	}
	byID := make(map[string]Finding, len(view.Findings))
	for _, finding := range view.Findings {
		byID[finding.ID] = finding
	}
	findings := make([]CorrectionPlanFinding, 0, len(state.FixFindingIDs))
	for _, id := range state.FixFindingIDs {
		finding, found := byID[id]
		classification, classified := view.Classifications[id]
		outcome := view.Outcomes[id]
		if !found || !classified || (outcome != OutcomeCorroborated && outcome != OutcomeInconclusive) {
			return nil, errors.New("correction plan request finding is not accepted by compact authority") // refusal:by-design world-action: a fix finding without accepted admitted evidence needs a new review, not a command
		}
		findings = append(findings, CorrectionPlanFinding{
			ID: id, Lens: finding.Lens, Location: finding.Location, Severity: finding.Severity, Claim: finding.Claim,
			ProofRefs: append([]string(nil), finding.ProofRefs...), Evidence: classification.Proof,
			EvidenceClass: classification.Class, CausalDisposition: classification.Causality,
		})
	}
	return findings, nil
}

// validateCompactReviewConsumerState checks that a review view is consistent
// with the lifecycle of the state it was derived from, before a request
// consumes it.
func validateCompactReviewConsumerState(state CompactState, view CompactReviewView) error {
	return validateCompactReviewLifecycle(state, view)
}
