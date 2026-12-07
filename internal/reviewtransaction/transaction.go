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

// TransactionSchema names the published v1 transaction record.
const TransactionSchema = "lsh.review-transaction/v1"

// EscalationAccountingReasonTemplate is formatted by the CLI narration with,
// in order: the escalation cause, the spent, remaining and total correction
// line counts.
const EscalationAccountingReasonTemplate = "compact review authority is escalated (%s): spent %d, remaining %d, total %d correction lines"

// Mode selects how many lenses a review runs.
type Mode string

const (
	ModeOrdinary4R      Mode = "ordinary_4r"
	ModeOrdinaryBounded Mode = "ordinary_bounded"
)

// Long lens names. The short form drops the "review-" prefix.
const (
	LensRisk        = "review-risk"
	LensResilience  = "review-resilience"
	LensReadability = "review-readability"
	LensReliability = "review-reliability"
)

// supportedLenses is the canonical 4R order used for lens sets. It differs
// from the R-number order of finding ID prefixes on purpose.
var supportedLenses = []string{LensRisk, LensResilience, LensReadability, LensReliability}

// State is a review transaction state.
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

// EvidenceClass grades how a finding is supported.
type EvidenceClass string

const (
	EvidenceDeterministic EvidenceClass = "deterministic"
	EvidenceInferential   EvidenceClass = "inferential"
	EvidenceInsufficient  EvidenceClass = "insufficient"
)

// CausalDisposition relates a finding to the reviewed change.
type CausalDisposition string

const (
	CausalIntroduced        CausalDisposition = "introduced"
	CausalBehaviorActivated CausalDisposition = "behavior-activated"
	CausalWorsened          CausalDisposition = "worsened"
	CausalPreExisting       CausalDisposition = "pre-existing"
	CausalBaseOnly          CausalDisposition = "base-only"
	CausalUnknown           CausalDisposition = "unknown"
)

// EvidenceOutcome is the result of checking one finding's evidence.
type EvidenceOutcome string

const (
	OutcomeCorroborated EvidenceOutcome = "corroborated"
	OutcomeRefuted      EvidenceOutcome = "refuted"
	OutcomeInconclusive EvidenceOutcome = "inconclusive"
	OutcomeInfo         EvidenceOutcome = "info"
)

// Finding is one structured reviewer finding.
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

// LensResult is the outcome of one lens over one snapshot.
type LensResult struct {
	Lens       string    `json:"lens"`
	Findings   []Finding `json:"findings"`
	Evidence   []string  `json:"evidence"`
	ResultHash string    `json:"result_hash"`
}

// Counters tracks how many review steps a transaction has spent.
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

// ScopedValidationResult is the targeted validator's verdict on a fix.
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

// ValidationCheck binds one validation check to its evidence and fix delta.
type ValidationCheck struct {
	EvidenceHash string `json:"evidence_hash"`
	FixDeltaHash string `json:"fix_delta_hash"`
	Passed       bool   `json:"passed"`
}

// FollowUp is a non-blocking observation with its proof.
type FollowUp struct {
	Observation string   `json:"observation"`
	ProofRefs   []string `json:"proof_refs"`
}

// Regression is a defect a correction introduced.
type Regression struct {
	ID        string   `json:"id,omitempty"`
	Location  string   `json:"location"`
	Claim     string   `json:"claim"`
	ProofRefs []string `json:"proof_refs"`
}

// FindingEvidence classifies one finding.
type FindingEvidence struct {
	FindingID string            `json:"finding_id"`
	Severity  string            `json:"severity,omitempty"`
	Class     EvidenceClass     `json:"class"`
	Causality CausalDisposition `json:"causal_disposition,omitempty"`
	Proof     string            `json:"proof"`
}

// RefuterClaim asks a refuter to check one finding against a snapshot.
type RefuterClaim struct {
	FindingID        string `json:"finding_id"`
	SnapshotIdentity string `json:"snapshot_identity"`
	Proof            string `json:"proof"`
	Claim            string `json:"claim,omitempty"`
}

// EvidenceRoute splits findings between refutation and automatic fixing.
type EvidenceRoute struct {
	RefuterClaims     []RefuterClaim `json:"refuter_claims"`
	AutoFixFindingIDs []string       `json:"auto_fix_finding_ids"`
}

// EvidenceResult is a refuter's outcome for one finding.
type EvidenceResult struct {
	FindingID string          `json:"finding_id"`
	Outcome   EvidenceOutcome `json:"outcome"`
	Proof     string          `json:"proof"`
}

// Start carries a START request into compact authority. It is never encoded.
type Start struct {
	LineageID  string
	Mode       Mode
	Generation int
	Snapshot   Snapshot
	PolicyHash string
	// PolicyContent holds the exact policy bytes START hashed; it is nil only
	// for historical authority.
	PolicyContent *string
	RiskLevel     RiskLevel
	// SelectedLenses and LensSelectionReason: the reason is set when the
	// agent chose the lenses itself.
	SelectedLenses       []string
	LensSelectionReason  string
	OriginalChangedLines *int
	// RuntimeAgent is the validated runtime identity, or empty on the manual
	// route.
	RuntimeAgent string
}

// Transaction is the published v1 transaction shape.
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
	// Two historical flags; nothing sets them and they are never encoded.
	legacyCausality        bool
	legacyCorrectionBudget bool
}

// addFixFinding records id once and keeps FixFindingIDs sorted.
func (transaction *Transaction) addFixFinding(id string) {
	if stringIndex(transaction.FixFindingIDs, id) < 0 {
		transaction.FixFindingIDs = append(transaction.FixFindingIDs, id)
	}
	sort.Strings(transaction.FixFindingIDs)
}

// LensResultHash digests the lens, findings and evidence of a result under
// the lsh.lens-result/v1 domain. ResultHash itself is not covered.
func LensResultHash(result LensResult) string {
	content := struct {
		Lens     string    `json:"lens"`
		Findings []Finding `json:"findings"`
		Evidence []string  `json:"evidence"`
	}{Lens: result.Lens, Findings: result.Findings, Evidence: result.Evidence}
	// These field types always marshal, so the error is impossible.
	payload, _ := json.Marshal(content)
	return txPlainDigest(append([]byte("lsh.lens-result/v1\x00"), payload...))
}

// txPlainDigest is "sha256:" plus the lowercase hex SHA-256 of payload.
func txPlainDigest(payload []byte) string {
	sum := sha256.Sum256(payload)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// CanonicalCompactLensResult canonicalizes a lens result for compact
// authority, which tolerates a severe finding without a location.
func CanonicalCompactLensResult(result LensResult) (LensResult, error) {
	return canonicalLensResult(result, true)
}

func canonicalLensResult(result LensResult, allowMissingSevereLocation bool) (LensResult, error) {
	lens := strings.TrimSpace(result.Lens)
	if !isSupportedLens(lens) {
		return LensResult{}, fmt.Errorf("unknown review lens %q", lens)
	}
	if result.Findings == nil || len(result.Evidence) == 0 {
		return LensResult{}, errors.New("lens result requires explicit findings and concrete evidence")
	}
	short := txShortLens(lens)
	prefix := strings.TrimSuffix(FindingIDPrefixForLens(lens), "-")

	findings := make([]Finding, len(result.Findings))
	for index, finding := range result.Findings {
		finding.ID = strings.TrimSpace(finding.ID)
		if finding.ID == "" {
			finding.ID = fmt.Sprintf("%s-%03d", prefix, index+1)
		}
		finding.Lens = strings.TrimSpace(finding.Lens)
		switch {
		case isSupportedLens(finding.Lens):
			finding.Lens = txShortLens(finding.Lens)
		case finding.Lens == "":
			finding.Lens = short
		}
		finding.Location = strings.TrimSpace(finding.Location)
		finding.Claim = strings.TrimSpace(finding.Claim)
		finding.Severity = strings.ToUpper(strings.TrimSpace(finding.Severity))
		if finding.EvidenceClass != "" && !isSupportedEvidenceClass(finding.EvidenceClass) {
			return LensResult{}, fmt.Errorf("lens result finding[%d] has unsupported evidence class %q", index, finding.EvidenceClass)
		}
		if finding.CausalDisposition != "" && !isSupportedCausalDisposition(finding.CausalDisposition) {
			return LensResult{}, fmt.Errorf("lens result finding[%d] has unsupported causal disposition %q", index, finding.CausalDisposition)
		}
		if finding.ProofRefs != nil {
			refs := make([]string, len(finding.ProofRefs))
			for refIndex, ref := range finding.ProofRefs {
				refs[refIndex] = strings.TrimSpace(ref)
			}
			finding.ProofRefs = refs
		}
		if err := validateLensFinding(finding, allowMissingSevereLocation); err != nil {
			return LensResult{}, fmt.Errorf("lens result finding[%d]: %w", index, err)
		}
		if finding.Lens != short {
			return LensResult{}, fmt.Errorf("lens result finding[%d] is not bound to %q", index, lens)
		}
		findings[index] = finding
	}

	evidence := make([]string, len(result.Evidence))
	for index, entry := range result.Evidence {
		entry = strings.TrimSpace(entry)
		if !isConcreteEvidence(entry) {
			return LensResult{}, fmt.Errorf("lens result evidence[%d] must be concrete", index)
		}
		evidence[index] = entry
	}

	canonical := LensResult{Lens: lens, Findings: findings, Evidence: evidence}
	hash := LensResultHash(canonical)
	if result.ResultHash != "" && result.ResultHash != hash {
		return LensResult{}, errors.New("lens result_hash does not match canonical structured result content")
	}
	canonical.ResultHash = hash
	return canonical, nil
}

// txShortLens drops the "review-" prefix of a long lens name.
func txShortLens(lens string) string {
	return strings.TrimPrefix(lens, "review-")
}

// validateLensFinding runs the structured finding rules. When the caller
// tolerates it, a severe finding without a location is checked as if it had
// one; the finding itself is not changed.
func validateLensFinding(finding Finding, allowMissingSevereLocation bool) error {
	if allowMissingSevereLocation && isSevereSeverity(finding.Severity) && finding.Location == "" {
		finding.Location = "<missing>"
	}
	return validateStructuredFinding(finding)
}

func validateStructuredFinding(finding Finding) error {
	for _, value := range []string{finding.ID, finding.Lens, finding.Location, finding.Severity, finding.Claim} {
		if strings.TrimSpace(value) == "" {
			return errors.New("id, lens, location, severity, and neutral claim are required")
		}
	}
	if len(finding.ProofRefs) == 0 {
		return errors.New("at least one proof reference is required")
	}
	if !isSupportedSeverity(finding.Severity) {
		return errors.New("severity must be BLOCKER, CRITICAL, WARNING, or SUGGESTION")
	}
	for _, ref := range finding.ProofRefs {
		if !isConcreteEvidence(ref) {
			return errors.New("proof references must be concrete")
		}
	}
	return nil
}

func isSupportedSeverity(severity string) bool {
	switch severity {
	case "BLOCKER", "CRITICAL", "WARNING", "SUGGESTION":
		return true
	}
	return false
}

func isSevereSeverity(severity string) bool {
	return severity == "BLOCKER" || severity == "CRITICAL"
}

func isSupportedLens(lens string) bool {
	return stringIndex(supportedLenses, lens) >= 0
}

func isSupportedEvidenceClass(class EvidenceClass) bool {
	switch class {
	case EvidenceDeterministic, EvidenceInferential, EvidenceInsufficient:
		return true
	}
	return false
}

func isSupportedCausalDisposition(disposition CausalDisposition) bool {
	switch disposition {
	case CausalIntroduced, CausalBehaviorActivated, CausalWorsened, CausalPreExisting, CausalBaseOnly, CausalUnknown:
		return true
	}
	return false
}

// isConcreteEvidence refuses blank values and the usual placeholders.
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

// validateTargetedValidation checks that both validation checks bind to the
// immutable fix delta and that the request binding is complete. The checks
// are visited in map order, so with two failures either may be reported.
func validateTargetedValidation(result ScopedValidationResult, fixDeltaHash string) error {
	checks := map[string]ValidationCheck{
		"original criteria":     result.OriginalCriteria,
		"correction regression": result.CorrectionRegression,
	}
	for name, check := range checks {
		if !validSHA256(check.EvidenceHash) || !validSHA256(check.FixDeltaHash) {
			return fmt.Errorf("%s check requires SHA-256 evidence and fix-delta identities", name)
		}
		if check.FixDeltaHash != fixDeltaHash {
			return fmt.Errorf("%s check is stale for the immutable fix delta", name)
		}
	}
	hasRequest := result.TargetedValidationRequestHash != ""
	hasTarget := result.CorrectionTargetIdentity != ""
	if hasRequest != hasTarget {
		return errors.New("targeted validation request binding is partial")
	}
	if hasRequest && (!validSHA256(result.TargetedValidationRequestHash) || !validSHA256(result.CorrectionTargetIdentity)) {
		return errors.New("targeted validation request binding is invalid")
	}
	return nil
}

func validateCompactSnapshot(snapshot Snapshot) error {
	return validateSnapshotKinds(snapshot, true)
}

func validateSnapshotKinds(snapshot Snapshot, allowStagedOverlay bool) error {
	if projection, err := canonicalProjection(snapshot.Projection); err != nil || projection != snapshot.Projection {
		return errors.New("snapshot projection is unsupported or non-canonical")
	}
	if snapshot.Projection == ProjectionStaged {
		switch {
		case snapshot.Kind == TargetCurrentChanges, snapshot.Kind == TargetBaseDiff, snapshot.Kind == TargetFixDiff:
		case allowStagedOverlay && snapshot.Kind == TargetBaseWorkspaceOverlay:
		default:
			return errors.New("staged snapshot projection kind is unsupported")
		}
		if len(snapshot.IntendedUntracked) != 0 {
			return errors.New("staged snapshot projection cannot contain intended-untracked paths")
		}
	}
	if snapshot.Kind == "" || !validGitTree(snapshot.BaseTree) || !validGitTree(snapshot.CandidateTree) {
		return errors.New("snapshot requires kind, base_tree, and candidate_tree")
	}
	if !validSHA256(snapshot.PathsDigest) || !validSHA256(snapshot.IntendedUntrackedProof) || !validSHA256(snapshot.Identity) {
		return errors.New("snapshot digests must be lowercase SHA-256 identities")
	}
	if snapshot.IntendedUntracked == nil || snapshot.Paths == nil {
		return errors.New("snapshot path lists must be explicit arrays")
	}
	return nil
}

// validateSelectedLenses checks a bounded review's lens set against its risk
// level and returns a copy of it.
func validateSelectedLenses(mode Mode, riskLevel RiskLevel, lenses []string) ([]string, error) {
	if mode != ModeOrdinaryBounded {
		if riskLevel == "" && len(lenses) == 0 {
			return nil, nil
		}
		return nil, errors.New("selected lenses require ordinary_bounded mode")
	}
	var want int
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
	if len(lenses) != want {
		return nil, fmt.Errorf("ordinary_bounded %s risk requires exactly %d selected lenses", riskLevel, want)
	}
	for _, lens := range lenses {
		if lens != strings.TrimSpace(lens) || !isSupportedLens(lens) {
			return nil, fmt.Errorf("unknown review lens %q", lens)
		}
	}
	if len(lenses) == len(supportedLenses) && !equalStrings(lenses, supportedLenses) {
		return nil, errors.New("the full selected lens set must use canonical 4R order")
	}
	return append([]string{}, lenses...), nil
}

// ValidateAgentSelectedLenses reports whether an agent's own lens choice is
// acceptable for the given risk level.
func ValidateAgentSelectedLenses(riskLevel RiskLevel, lenses []string) error {
	_, err := validateAgentSelectedLenses(riskLevel, lenses)
	return err
}

func validateAgentSelectedLenses(riskLevel RiskLevel, lenses []string) ([]string, error) {
	if riskLevel != RiskMedium && riskLevel != RiskHigh {
		return nil, fmt.Errorf("an agent lens selection needs a medium or high risk review, not %q", riskLevel) // refusal:by-design world-action: the agent has to pick a different risk level or lens set, which is an edit to its own request
	}
	if len(lenses) == 0 || len(lenses) > len(supportedLenses) {
		return nil, errors.New("an agent lens selection names one to four lenses") // refusal:by-design world-action: the agent has to resend a lens list of a valid size
	}
	previous := -1
	for _, lens := range lenses {
		position := -1
		for index := previous + 1; index < len(supportedLenses); index++ {
			if supportedLenses[index] == lens {
				position = index
				break
			}
		}
		if position < 0 {
			return nil, fmt.Errorf("agent-selected lens %q is unknown, repeated, or out of canonical 4R order", lens) // refusal:by-design world-action: the agent has to resend the lenses spelled and ordered as published
		}
		previous = position
	}
	return append([]string{}, lenses...), nil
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

// hasStringIntersection reports whether any element of right is in left.
func hasStringIntersection(left []string, right []string) bool {
	set := stringSet(left)
	for _, value := range right {
		if _, ok := set[value]; ok {
			return true
		}
	}
	return false
}

// equalStrings compares element by element; nil and empty are equal.
func equalStrings(left []string, right []string) bool {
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

// causalFollowUp turns a finding into a follow-up that cites proof.
func causalFollowUp(finding Finding, proof string) FollowUp {
	observation := strings.TrimSpace(finding.Claim)
	if observation == "" {
		observation = finding.ID
	}
	refs := append([]string{}, finding.ProofRefs...)
	if stringIndex(refs, proof) < 0 {
		refs = append(refs, proof)
	}
	return FollowUp{Observation: observation, ProofRefs: refs}
}
