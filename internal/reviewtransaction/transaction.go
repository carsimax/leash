package reviewtransaction

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

const TransactionSchema = "gentle-ai.review-transaction/v1"

type Mode string

const (
	ModeOrdinary4R      Mode = "ordinary_4r"
	ModeOrdinaryBounded Mode = "ordinary_bounded"
)

const (
	LensRisk        = "review-risk"
	LensResilience  = "review-resilience"
	LensReadability = "review-readability"
	LensReliability = "review-reliability"
)

var supportedLenses = []string{LensRisk, LensResilience, LensReadability, LensReliability}

type State string

const (
	StateUnreviewed             State = "unreviewed"
	StateReviewing              State = "reviewing"
	StateFindingsFrozen         State = "findings_frozen"
	StateEvidenceClassified     State = "evidence_classified"
	StateFixRequired            State = "fix_required"
	StateFixing                 State = "fixing"
	StateFixValidating          State = "fix_validating"
	StateReadyFinalVerification State = "ready_final_verification"
	StateFinalVerifying         State = "final_verifying"
	StateApproved               State = "approved"
	StateEscalated              State = "escalated"
	StateInvalidated            State = "invalidated"
)

type EvidenceClass string

const (
	EvidenceDeterministic EvidenceClass = "deterministic"
	EvidenceInferential   EvidenceClass = "inferential"
	EvidenceInsufficient  EvidenceClass = "insufficient"
)

type CausalDisposition string

const (
	CausalIntroduced        CausalDisposition = "introduced"
	CausalBehaviorActivated CausalDisposition = "behavior-activated"
	CausalWorsened          CausalDisposition = "worsened"
	CausalPreExisting       CausalDisposition = "pre-existing"
	CausalBaseOnly          CausalDisposition = "base-only"
	CausalUnknown           CausalDisposition = "unknown"
)

type EvidenceOutcome string

const (
	OutcomeCorroborated EvidenceOutcome = "corroborated"
	OutcomeRefuted      EvidenceOutcome = "refuted"
	OutcomeInconclusive EvidenceOutcome = "inconclusive"
	OutcomeInfo         EvidenceOutcome = "info"
)

type Counters struct {
	FullReviews           int `json:"full_reviews"`
	RefuterBatches        int `json:"refuter_batches"`
	FixBatches            int `json:"fix_batches"`
	ScopedFixValidations  int `json:"scoped_fix_validations"`
	FinalVerifications    int `json:"final_verifications"`
	RiskExecutions        int `json:"risk_executions,omitempty"`
	ResilienceExecutions  int `json:"resilience_executions,omitempty"`
	ReadabilityExecutions int `json:"readability_executions,omitempty"`
	ReliabilityExecutions int `json:"reliability_executions,omitempty"`
}

type Start struct {
	LineageID  string
	Mode       Mode
	Generation int
	Snapshot   Snapshot
	PolicyHash string
	// PolicyContent preserves the exact bytes START already read and hashed when
	// creating compact authority. Nil is retained only for historical authority.
	PolicyContent  *string
	RiskLevel      RiskLevel
	SelectedLenses []string
	// LensSelectionReason, when set, marks SelectedLenses as the agent's own
	// START --lenses choice (any non-empty canonical subset on a reviewed
	// tier) and records why it chose them.
	LensSelectionReason  string
	OriginalChangedLines *int
	// RuntimeAgent is the validated runtime identity START was bound to, or
	// empty on the manual/non-agent route. It is frozen with the lineage.
	RuntimeAgent string
}

type LensResult struct {
	Lens       string    `json:"lens"`
	Findings   []Finding `json:"findings"`
	Evidence   []string  `json:"evidence"`
	ResultHash string    `json:"result_hash"`
}

type Finding struct {
	ID                string            `json:"id"`
	Lens              string            `json:"lens,omitempty"`
	Location          string            `json:"location,omitempty"`
	Severity          string            `json:"severity,omitempty"`
	Claim             string            `json:"claim,omitempty"`
	ProofRefs         []string          `json:"proof_refs,omitempty"`
	EvidenceClass     EvidenceClass     `json:"evidence_class,omitempty"`
	CausalDisposition CausalDisposition `json:"causal_disposition,omitempty"`
}

type ScopedValidationResult struct {
	LedgerIDs                     []string        `json:"ledger_ids"`
	Approved                      bool            `json:"approved"`
	FixCausedFindings             []Finding       `json:"fix_caused_findings"`
	OriginalCriteria              ValidationCheck `json:"original_criteria"`
	CorrectionRegression          ValidationCheck `json:"correction_regression"`
	FollowUps                     []FollowUp      `json:"follow_ups"`
	TargetedValidationRequestHash string          `json:"targeted_validation_request_hash,omitempty"`
	CorrectionTargetIdentity      string          `json:"correction_target_identity,omitempty"`
}

type ValidationCheck struct {
	EvidenceHash string `json:"evidence_hash"`
	FixDeltaHash string `json:"fix_delta_hash"`
	Passed       bool   `json:"passed"`
}

type FollowUp struct {
	Observation string   `json:"observation"`
	ProofRefs   []string `json:"proof_refs"`
}

// Regression names one observed regression backing a failed
// correction_regression verdict (issue #4214): a targeted validator that
// reports the check failed without naming what regressed produced no
// verdict, and admitting it anyway escalated lineages on false alarms.
// Location, Claim, and ProofRefs are mandatory; only ID may be omitted.
type Regression struct {
	ID        string   `json:"id,omitempty"`
	Location  string   `json:"location"`
	Claim     string   `json:"claim"`
	ProofRefs []string `json:"proof_refs"`
}

type FindingEvidence struct {
	FindingID string            `json:"finding_id"`
	Severity  string            `json:"severity,omitempty"`
	Class     EvidenceClass     `json:"class"`
	Causality CausalDisposition `json:"causal_disposition,omitempty"`
	Proof     string            `json:"proof"`
}

type RefuterClaim struct {
	FindingID        string `json:"finding_id"`
	SnapshotIdentity string `json:"snapshot_identity"`
	Proof            string `json:"proof"`
	// Claim is the finding's own assertion. Without it the refuter has no
	// proposition to corroborate or refute (issue #3482).
	Claim string `json:"claim,omitempty"`
}

type EvidenceRoute struct {
	RefuterClaims     []RefuterClaim `json:"refuter_claims"`
	AutoFixFindingIDs []string       `json:"auto_fix_finding_ids"`
}

type EvidenceResult struct {
	FindingID string          `json:"finding_id"`
	Outcome   EvidenceOutcome `json:"outcome"`
	Proof     string          `json:"proof"`
}

type Transaction struct {
	Schema                  string                     `json:"schema"`
	LineageID               string                     `json:"lineage_id"`
	Mode                    Mode                       `json:"mode"`
	Generation              int                        `json:"generation"`
	State                   State                      `json:"state"`
	Snapshot                Snapshot                   `json:"snapshot"`
	GenesisPaths            []string                   `json:"genesis_paths,omitempty"`
	BaseTree                string                     `json:"base_tree"`
	PathsDigest             string                     `json:"paths_digest"`
	InitialReviewTree       string                     `json:"initial_review_tree"`
	FinalCandidateTree      string                     `json:"final_candidate_tree"`
	FixDeltaHash            string                     `json:"fix_delta_hash"`
	PolicyHash              string                     `json:"policy_hash"`
	LedgerHash              string                     `json:"ledger_hash"`
	LedgerFindingsHash      string                     `json:"ledger_findings_hash"`
	EvidenceHash            string                     `json:"evidence_hash"`
	InvalidationReason      string                     `json:"invalidation_reason,omitempty"`
	Release                 *ReleaseEvidence           `json:"release,omitempty"`
	FailedEvidenceRevision  string                     `json:"failed_evidence_revision,omitempty"`
	Counters                Counters                   `json:"counters"`
	Findings                []Finding                  `json:"findings"`
	Classifications         map[string]FindingEvidence `json:"classifications"`
	Outcomes                map[string]EvidenceOutcome `json:"outcomes"`
	FixFindingIDs           []string                   `json:"fix_finding_ids"`
	PendingRefuterIDs       []string                   `json:"pending_refuter_ids"`
	FixCausedFindings       []Finding                  `json:"fix_caused_findings"`
	FollowUps               []FollowUp                 `json:"follow_ups"`
	OriginalCriteria        *ValidationCheck           `json:"original_criteria,omitempty"`
	CorrectionRegression    *ValidationCheck           `json:"correction_regression,omitempty"`
	RiskLevel               RiskLevel                  `json:"risk_level,omitempty"`
	SelectedLenses          []string                   `json:"selected_lenses,omitempty"`
	LensResults             []LensResult               `json:"lens_results,omitempty"`
	OriginalChangedLines    *int                       `json:"original_changed_lines,omitempty"`
	CorrectionBudget        *int                       `json:"correction_budget,omitempty"`
	ProposedCorrectionLines *int                       `json:"proposed_correction_lines,omitempty"`
	ActualCorrectionLines   *int                       `json:"actual_correction_lines,omitempty"`
	legacyCausality         bool
	legacyCorrectionBudget  bool
}

// LensResultHash binds a complete native lens result to its lens and content.
func LensResultHash(result LensResult) string {
	payload, _ := json.Marshal(struct {
		Lens     string    `json:"lens"`
		Findings []Finding `json:"findings"`
		Evidence []string  `json:"evidence"`
	}{Lens: result.Lens, Findings: result.Findings, Evidence: result.Evidence})
	sum := sha256.Sum256(append([]byte("gentle-ai.lens-result/v1\x00"), payload...))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func canonicalLensResult(result LensResult, allowMissingSevereLocation bool) (LensResult, error) {
	result.Lens = strings.TrimSpace(result.Lens)
	if !isSupportedLens(result.Lens) {
		return LensResult{}, fmt.Errorf("unknown review lens %q", result.Lens)
	}
	if result.Findings == nil || result.Evidence == nil || len(result.Evidence) == 0 {
		return LensResult{}, errors.New("lens result requires explicit findings and concrete evidence")
	}
	wantFindingLens := strings.TrimPrefix(result.Lens, "review-")
	idPrefix := strings.TrimSuffix(FindingIDPrefixForLens(result.Lens), "-")
	findings := make([]Finding, len(result.Findings))
	for index, finding := range result.Findings {
		finding.ID = strings.TrimSpace(finding.ID)
		if finding.ID == "" {
			finding.ID = fmt.Sprintf("%s-%03d", idPrefix, index+1)
		}
		finding.Lens = strings.TrimSpace(finding.Lens)
		if isSupportedLens(finding.Lens) {
			finding.Lens = strings.TrimPrefix(finding.Lens, "review-")
		}
		if finding.Lens == "" {
			finding.Lens = wantFindingLens
		}
		finding.Location = strings.TrimSpace(finding.Location)
		finding.Severity = strings.ToUpper(strings.TrimSpace(finding.Severity))
		finding.Claim = strings.TrimSpace(finding.Claim)
		if finding.EvidenceClass != "" && !isSupportedEvidenceClass(finding.EvidenceClass) {
			return LensResult{}, fmt.Errorf("lens result finding[%d] has unsupported evidence class %q", index, finding.EvidenceClass)
		}
		if finding.CausalDisposition != "" && !isSupportedCausalDisposition(finding.CausalDisposition) {
			return LensResult{}, fmt.Errorf("lens result finding[%d] has unsupported causal disposition %q", index, finding.CausalDisposition)
		}
		finding.ProofRefs = append([]string(nil), finding.ProofRefs...)
		for proofIndex := range finding.ProofRefs {
			finding.ProofRefs[proofIndex] = strings.TrimSpace(finding.ProofRefs[proofIndex])
		}
		if err := validateLensFinding(finding, allowMissingSevereLocation); err != nil {
			return LensResult{}, fmt.Errorf("lens result finding[%d]: %w", index, err)
		}
		if finding.Lens != wantFindingLens {
			return LensResult{}, fmt.Errorf("lens result finding[%d] is not bound to %q", index, result.Lens)
		}
		findings[index] = finding
	}
	evidence := make([]string, len(result.Evidence))
	for index, item := range result.Evidence {
		item = strings.TrimSpace(item)
		if !isConcreteEvidence(item) {
			return LensResult{}, fmt.Errorf("lens result evidence[%d] must be concrete", index)
		}
		evidence[index] = item
	}
	result.Findings = findings
	result.Evidence = evidence
	derived := LensResultHash(result)
	if result.ResultHash != "" && result.ResultHash != derived {
		return LensResult{}, errors.New("lens result_hash does not match canonical structured result content")
	}
	result.ResultHash = derived
	return result, nil
}

// CanonicalCompactLensResult preserves malformed severe findings so compact
// native routing can downgrade unsupported candidate-causality claims.
func CanonicalCompactLensResult(result LensResult) (LensResult, error) {
	return canonicalLensResult(result, true)
}

func validateLensFinding(finding Finding, allowMissingSevereLocation bool) error {
	if allowMissingSevereLocation && isSevereSeverity(finding.Severity) && finding.Location == "" {
		finding.Location = "<missing>"
	}
	return validateStructuredFinding(finding)
}

// FixDeltaHashForSnapshot is derived solely from the authoritative fix
// snapshot boundary. Narrative patches and caller-provided artifact hashes are
// not evidence of the correction that changed the candidate tree.
func FixDeltaHashForSnapshot(snapshot Snapshot) string {
	hash := sha256.New()
	hash.Write([]byte("gentle-ai.fix-delta/v1\x00"))
	for _, value := range []string{snapshot.BaseTree, snapshot.CandidateTree, snapshot.PathsDigest, snapshot.IntendedUntrackedProof} {
		writeLengthPrefixed(hash, []byte(value))
	}
	for _, value := range snapshot.LedgerIDs {
		writeLengthPrefixed(hash, []byte(value))
	}
	return "sha256:" + hex.EncodeToString(hash.Sum(nil))
}

func validateTargetedValidation(result ScopedValidationResult, fixDeltaHash string) error {
	for name, check := range map[string]ValidationCheck{"original criteria": result.OriginalCriteria, "correction regression": result.CorrectionRegression} {
		if !validSHA256(check.EvidenceHash) || !validSHA256(check.FixDeltaHash) {
			return fmt.Errorf("%s check requires SHA-256 evidence and fix-delta identities", name)
		}
		if check.FixDeltaHash != fixDeltaHash {
			return fmt.Errorf("%s check is stale for the immutable fix delta", name)
		}
	}
	if (result.TargetedValidationRequestHash == "") != (result.CorrectionTargetIdentity == "") {
		return errors.New("targeted validation request binding is partial")
	}
	if result.TargetedValidationRequestHash != "" &&
		(!validSHA256(result.TargetedValidationRequestHash) || !validSHA256(result.CorrectionTargetIdentity)) {
		return errors.New("targeted validation request binding is invalid")
	}
	return nil
}

func (transaction *Transaction) addFixFinding(id string) {
	for _, existing := range transaction.FixFindingIDs {
		if existing == id {
			return
		}
	}
	transaction.FixFindingIDs = append(transaction.FixFindingIDs, id)
	sort.Strings(transaction.FixFindingIDs)
}

func validateCompactSnapshot(snapshot Snapshot) error {
	return validateSnapshotKinds(snapshot, true)
}

func validateSnapshotKinds(snapshot Snapshot, allowStagedOverlay bool) error {
	projection, err := canonicalProjection(snapshot.Projection)
	if err != nil || projection != snapshot.Projection {
		return errors.New("snapshot projection is unsupported or non-canonical")
	}
	if projection == ProjectionStaged && snapshot.Kind != TargetCurrentChanges && snapshot.Kind != TargetBaseDiff &&
		snapshot.Kind != TargetFixDiff && (!allowStagedOverlay || snapshot.Kind != TargetBaseWorkspaceOverlay) {
		return errors.New("staged snapshot projection kind is unsupported")
	}
	if projection == ProjectionStaged && len(snapshot.IntendedUntracked) != 0 {
		return errors.New("staged snapshot projection cannot contain intended-untracked paths")
	}
	if snapshot.Kind == "" || !validGitTree(snapshot.BaseTree) || !validGitTree(snapshot.CandidateTree) {
		return errors.New("snapshot requires kind, base_tree, and candidate_tree")
	}
	for _, value := range []string{snapshot.PathsDigest, snapshot.IntendedUntrackedProof, snapshot.Identity} {
		if !validSHA256(value) {
			return errors.New("snapshot digests must be lowercase SHA-256 identities")
		}
	}
	if snapshot.IntendedUntracked == nil || snapshot.Paths == nil {
		return errors.New("snapshot path lists must be explicit arrays")
	}
	return nil
}

// validateAgentSelectedLenses admits the agent's own lens choice
// (verify-always-rdd-high S8): one to four supported lenses on a medium or
// high tier, without repeats, in canonical 4R order.
// ValidateAgentSelectedLenses is validateAgentSelectedLenses for callers
// outside the transaction that check a published lens set.
func ValidateAgentSelectedLenses(riskLevel RiskLevel, lenses []string) error {
	_, err := validateAgentSelectedLenses(riskLevel, lenses)
	return err
}

func validateAgentSelectedLenses(riskLevel RiskLevel, lenses []string) ([]string, error) {
	if riskLevel != RiskMedium && riskLevel != RiskHigh {
		return nil, fmt.Errorf("an agent lens selection needs a medium or high risk review, not %q", riskLevel) // refusal:by-design world-action: START validates the agent selection and names the rerun command before this provider-owned check can refuse
	}
	if len(lenses) == 0 || len(lenses) > len(supportedLenses) {
		return nil, errors.New("an agent lens selection names one to four lenses") // refusal:by-design world-action: START validates the agent selection and names the rerun command before this provider-owned check can refuse
	}
	next := 0
	for _, lens := range lenses {
		position := -1
		for index := next; index < len(supportedLenses); index++ {
			if supportedLenses[index] == lens {
				position = index
				break
			}
		}
		if position < 0 {
			return nil, fmt.Errorf("agent-selected lens %q is unknown, repeated, or out of canonical 4R order", lens) // refusal:by-design world-action: START validates the agent selection and names the rerun command before this provider-owned check can refuse
		}
		next = position + 1
	}
	return append([]string{}, lenses...), nil
}

func validateSelectedLenses(mode Mode, riskLevel RiskLevel, lenses []string) ([]string, error) {
	if mode != ModeOrdinaryBounded {
		if riskLevel != "" || len(lenses) != 0 {
			return nil, errors.New("selected lenses require ordinary_bounded mode")
		}
		return nil, nil
	}
	validated := append([]string{}, lenses...)
	want := -1
	switch riskLevel {
	case RiskLow:
		want = 0
	case RiskMedium:
		want = 1
	case RiskHigh:
		want = len(supportedLenses)
	default:
		return nil, errors.New("ordinary_bounded requires a native low, medium, or high risk classification")
	}
	if len(validated) != want {
		return nil, fmt.Errorf("ordinary_bounded %s risk requires exactly %d selected lenses", riskLevel, want)
	}
	for index, lens := range validated {
		if strings.TrimSpace(lens) != lens || !isSupportedLens(lens) {
			return nil, fmt.Errorf("unknown review lens %q", lens)
		}
		if len(validated) == len(supportedLenses) && lens != supportedLenses[index] {
			return nil, errors.New("the full selected lens set must use canonical 4R order")
		}
	}
	return validated, nil
}

func isSupportedLens(lens string) bool {
	return stringIndex(supportedLenses, lens) >= 0
}

func stringIndex(values []string, value string) int {
	for index, candidate := range values {
		if candidate == value {
			return index
		}
	}
	return -1
}

func stringSet(values []string) map[string]struct{} {
	set := make(map[string]struct{}, len(values))
	for _, value := range values {
		set[value] = struct{}{}
	}
	return set
}

func hasStringIntersection(left, right []string) bool {
	set := stringSet(left)
	for _, value := range right {
		if _, exists := set[value]; exists {
			return true
		}
	}
	return false
}

func isSupportedSeverity(severity string) bool {
	switch severity {
	case "BLOCKER", "CRITICAL", "WARNING", "SUGGESTION":
		return true
	default:
		return false
	}
}

func isSevereSeverity(severity string) bool {
	return severity == "BLOCKER" || severity == "CRITICAL"
}

func equalStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func isConcreteEvidence(value string) bool {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return false
	}
	switch strings.ToLower(trimmed) {
	case "n/a", "na", "none", "todo", "tbd", "pass", "passed", "success", "placeholder":
		return false
	}
	return true
}

func isSupportedCausalDisposition(disposition CausalDisposition) bool {
	switch disposition {
	case CausalIntroduced, CausalBehaviorActivated, CausalWorsened, CausalPreExisting, CausalBaseOnly, CausalUnknown:
		return true
	default:
		return false
	}
}

func isSupportedEvidenceClass(class EvidenceClass) bool {
	switch class {
	case EvidenceDeterministic, EvidenceInferential, EvidenceInsufficient:
		return true
	default:
		return false
	}
}

func causalFollowUp(finding Finding, proof string) FollowUp {
	observation := strings.TrimSpace(finding.Claim)
	if observation == "" {
		observation = finding.ID
	}
	proofRefs := append([]string{}, finding.ProofRefs...)
	if stringIndex(proofRefs, proof) < 0 {
		proofRefs = append(proofRefs, proof)
	}
	return FollowUp{Observation: observation, ProofRefs: proofRefs}
}

func validateStructuredFinding(finding Finding) error {
	if strings.TrimSpace(finding.ID) == "" || strings.TrimSpace(finding.Lens) == "" || strings.TrimSpace(finding.Location) == "" || strings.TrimSpace(finding.Severity) == "" || strings.TrimSpace(finding.Claim) == "" {
		return errors.New("id, lens, location, severity, and neutral claim are required")
	}
	if len(finding.ProofRefs) == 0 {
		return errors.New("at least one proof reference is required")
	}
	if !isSupportedSeverity(finding.Severity) {
		return errors.New("severity must be BLOCKER, CRITICAL, WARNING, or SUGGESTION")
	}
	for _, proof := range finding.ProofRefs {
		if !isConcreteEvidence(proof) {
			return errors.New("proof references must be concrete")
		}
	}
	return nil
}
