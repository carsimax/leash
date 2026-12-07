package reviewtransaction

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ArtifactAdmissionSchema names the only accepted admission record layout.
const ArtifactAdmissionSchema = "lsh.review-artifact-admission/v1"

// ArtifactAdmissionDecision is the outcome of one admission attempt.
type ArtifactAdmissionDecision string

const (
	ArtifactAdmissionCompleted       ArtifactAdmissionDecision = "completed"
	ArtifactAdmissionIncomplete      ArtifactAdmissionDecision = "incomplete"
	ArtifactAdmissionAmbiguous       ArtifactAdmissionDecision = "ambiguous"
	ArtifactAdmissionOutOfScope      ArtifactAdmissionDecision = "out_of_scope"
	ArtifactAdmissionBindingMismatch ArtifactAdmissionDecision = "binding_mismatch"
)

// ArtifactInspectionStatus is the reviewer's typed claim about whether it
// could read the frozen candidate.
type ArtifactInspectionStatus string

const (
	ArtifactInspectionCompleted   ArtifactInspectionStatus = "completed"
	ArtifactInspectionUnavailable ArtifactInspectionStatus = "unavailable"
)

// ArtifactInspection is what a lens reviewer reports it inspected.
type ArtifactInspection struct {
	Status ArtifactInspectionStatus `json:"status"`
	Paths  []string                 `json:"paths"`
	Reason string                   `json:"reason,omitempty"`
}

// ValidationInspectionStatus is the targeted validator's typed inspection
// claim.
type ValidationInspectionStatus string

const (
	ValidationInspectionCompleted   ValidationInspectionStatus = "completed"
	ValidationInspectionUnavailable ValidationInspectionStatus = "unavailable"
)

// ValidationInspection is what a targeted validator reports about its own
// inspection.
type ValidationInspection struct {
	Status ValidationInspectionStatus `json:"status"`
	Reason string                     `json:"reason,omitempty"`
}

// ArtifactAdmissionCausalDowngrade names a self-claimed candidate-causal
// finding whose causality was not verified and was therefore admitted as
// unknown.
type ArtifactAdmissionCausalDowngrade struct {
	FindingID string `json:"finding_id"`
	Reason    string `json:"reason"`
}

// ArtifactAdmission is the admission record bound into an admitted result.
type ArtifactAdmission struct {
	Schema                    string                             `json:"schema"`
	Decision                  ArtifactAdmissionDecision          `json:"decision"`
	SubjectHash               string                             `json:"subject_hash"`
	RawSHA256                 string                             `json:"raw_sha256"`
	CanonicalSHA256           string                             `json:"canonical_sha256"`
	ResultHash                string                             `json:"result_hash,omitempty"`
	CandidateCausalFindingIDs []string                           `json:"candidate_causal_finding_ids"`
	DowngradedCausalFindings  []ArtifactAdmissionCausalDowngrade `json:"downgraded_causal_findings,omitempty"`
	Diagnostic                string                             `json:"diagnostic,omitempty"`
}

// EvidenceDerivationStatus tells admission whether the caller's changed-line
// evidence was fully derived. The zero value behaves as complete.
type EvidenceDerivationStatus string

const (
	EvidenceDerivationComplete EvidenceDerivationStatus = "complete"
	EvidenceDerivationDegraded EvidenceDerivationStatus = "degraded"
)

// ArtifactAdmissionRequest carries everything one admission decision needs.
type ArtifactAdmissionRequest struct {
	ExpectedSubject           ArtifactSubject
	FrozenContext             FrozenCandidateContext
	CanonicalSubjectHash      string
	Inspection                ArtifactInspection
	Result                    LensResult
	CandidateCausalFindingIDs []string
	EvidenceDerivation        EvidenceDerivationStatus
	EvidenceDerivationReason  string
	RawPayload                []byte
	CanonicalPayload          []byte
}

// ArtifactAdmissionDiagnostic is the structured, leak-safe detail of a
// refused admission.
type ArtifactAdmissionDiagnostic struct {
	Code             string `json:"code"`
	FindingID        string `json:"finding_id,omitempty"`
	Location         string `json:"location,omitempty"`
	Reason           string `json:"reason"`
	MissingPathCount int    `json:"missing_path_count,omitempty"`
	ForeignPathCount int    `json:"foreign_path_count,omitempty"`
}

// ArtifactAdmissionError reports a refused admission.
type ArtifactAdmissionError struct {
	Admission  ArtifactAdmission
	Diagnostic *ArtifactAdmissionDiagnostic
	cause      error
}

func (err *ArtifactAdmissionError) Error() string {
	text := fmt.Sprintf("reviewer artifact admission %s: %s", err.Admission.Decision, err.Admission.Diagnostic)
	if err.Diagnostic != nil {
		encoded, _ := json.Marshal(err.Diagnostic)
		text = fmt.Sprintf("%s; admission_diagnostic=%s", text, encoded)
	}
	return text
}

func (err *ArtifactAdmissionError) Unwrap() error { return err.cause }

// InspectionCoverageError counts how a reviewer's inspected paths differ
// from the frozen changed-path manifest.
type InspectionCoverageError struct {
	MissingPathCount int
	ForeignPathCount int
}

func (err *InspectionCoverageError) reason() string {
	switch {
	case err.MissingPathCount > 0 && err.ForeignPathCount > 0:
		return "missing_and_foreign_inspection_paths"
	case err.MissingPathCount > 0:
		return "missing_frozen_manifest_paths"
	default:
		return "foreign_inspection_paths"
	}
}

func (err *InspectionCoverageError) Error() string {
	count := err.ForeignPathCount
	if err.MissingPathCount > 0 {
		count = err.MissingPathCount
	}
	return fmt.Sprintf("reviewer inspection coverage: %s=%d", err.reason(), count)
}

// compactProviderReviewerResult is the canonical reviewer result payload.
type compactProviderReviewerResult struct {
	SubjectHash string             `json:"subject_hash"`
	Inspection  ArtifactInspection `json:"inspection"`
	Lens        string             `json:"lens,omitempty"`
	Findings    []Finding          `json:"findings"`
	Evidence    []string           `json:"evidence"`
}

var (
	artifactFindingID               = regexp.MustCompile(`^R[1-4]-[A-Za-z0-9][A-Za-z0-9._-]*$`)
	artifactAdmissionLocationSuffix = regexp.MustCompile(`^[A-Za-z0-9+,.-]*$`)
)

const artifactRecaptureContinuation = "the rejected admission did not consume the lens slot, so re-run the lens and invoke lsh review capture-result again on the same lineage"

const (
	aaCandidateCausalLabel         = "candidate-causal finding id"
	aaUnverifiedLocationReason     = "unverified_location"
	aaUnknownRepositoryPathReason  = "unknown_or_malformed_repository_path"
	aaDegradedDerivationFallback   = "repository-derived changed-line evidence could not be fully resolved for this candidate"
	aaMaxDiagnosticFindingIDLength = 128
	aaMaxDiagnosticLocationLength  = 256
)

// payloadSHA256 is the plain, undomained digest of a payload.
func payloadSHA256(payload []byte) string {
	sum := sha256.Sum256(payload)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// CanonicalReviewerResultPayload renders the canonical reviewer result bytes
// (with a trailing LF) for a subject hash, inspection and result. The
// inspection reason is never part of these bytes.
func CanonicalReviewerResultPayload(subjectHash string, inspection ArtifactInspection, result LensResult) ([]byte, error) {
	paths, err := canonicalPaths(inspection.Paths)
	if err != nil {
		return nil, err
	}
	payload, err := json.Marshal(compactProviderReviewerResult{
		SubjectHash: subjectHash,
		Inspection:  ArtifactInspection{Status: inspection.Status, Paths: paths},
		Lens:        result.Lens,
		Findings:    result.Findings,
		Evidence:    result.Evidence,
	})
	if err != nil {
		return nil, fmt.Errorf("encode canonical reviewer result: %w", err)
	}
	return append(payload, '\n'), nil
}

// aaRefusal builds the refusal triple AdmitArtifact returns.
func aaRefusal(admission ArtifactAdmission, decision ArtifactAdmissionDecision, message string, diagnostic *ArtifactAdmissionDiagnostic, cause error) (LensResult, ArtifactAdmission, error) {
	admission.Decision = decision
	admission.Diagnostic = message
	admission.ResultHash = ""
	admission.CandidateCausalFindingIDs = nil
	admission.DowngradedCausalFindings = nil
	return LensResult{}, admission, &ArtifactAdmissionError{Admission: admission, Diagnostic: diagnostic, cause: cause}
}

func aaFindingLocationReason(err error) string {
	var locationErr *FindingLocationError
	if errors.As(err, &locationErr) {
		return string(locationErr.Reason)
	}
	return "invalid_location"
}

// AdmitArtifact is the single admission decision for one reviewer result.
func AdmitArtifact(ctx context.Context, request ArtifactAdmissionRequest) (LensResult, ArtifactAdmission, error) {
	expected := request.ExpectedSubject
	admission := ArtifactAdmission{
		Schema:          ArtifactAdmissionSchema,
		SubjectHash:     expected.SubjectHash,
		RawSHA256:       payloadSHA256(request.RawPayload),
		CanonicalSHA256: payloadSHA256(request.CanonicalPayload),
	}
	if err := ValidateArtifactSubject(expected); err != nil {
		return aaRefusal(admission, ArtifactAdmissionBindingMismatch, err.Error(), nil, nil)
	}
	if len(request.RawPayload) == 0 || len(request.CanonicalPayload) == 0 {
		return aaRefusal(admission, ArtifactAdmissionIncomplete, "raw and canonical reviewer payloads are required", nil, nil)
	}
	if request.CanonicalSubjectHash == "" {
		return aaRefusal(admission, ArtifactAdmissionIncomplete, "canonical reviewer result omitted the provider-owned artifact subject", nil, nil)
	}
	if request.CanonicalSubjectHash != expected.SubjectHash {
		return aaRefusal(admission, ArtifactAdmissionBindingMismatch, "canonical reviewer result carries a different artifact subject: expected "+expected.SubjectHash, nil, nil)
	}
	frozen := request.FrozenContext
	if frozen.BaseTree != expected.BaseTree || frozen.CandidateTree != expected.CandidateTree {
		return aaRefusal(admission, ArtifactAdmissionBindingMismatch, "frozen candidate trees do not match the artifact subject", nil, nil)
	}
	if digest, err := ChangedPathManifestDigest(frozen.ChangedPathManifest); err != nil || digest != expected.ChangedPathManifestSHA256 {
		return aaRefusal(admission, ArtifactAdmissionBindingMismatch, "frozen changed-path manifest does not match the artifact subject", nil, nil)
	}
	switch request.Inspection.Status {
	case ArtifactInspectionUnavailable:
		reason := strings.TrimSpace(request.Inspection.Reason)
		if reason == "" {
			reason = "no reason given"
		}
		return aaRefusal(admission, ArtifactAdmissionIncomplete, "reviewer declared inspection unavailable: "+reason+"; "+artifactRecaptureContinuation, nil, nil)
	case ArtifactInspectionCompleted:
	default:
		return aaRefusal(admission, ArtifactAdmissionIncomplete, "reviewer did not report completed candidate inspection", nil, nil)
	}
	if coverage, err := validateCompleteInspectionCoverage(request.Inspection.Paths, frozen.ChangedPathManifest); err != nil {
		if coverage == nil {
			return aaRefusal(admission, ArtifactAdmissionOutOfScope, "reviewer inspection paths are not canonical candidate paths", nil, nil)
		}
		if coverage.ForeignPathCount > 0 {
			return aaRefusal(admission, ArtifactAdmissionOutOfScope, "reviewer inspection includes paths outside the frozen candidate", inspectionCoverageDiagnostic(coverage), coverage)
		}
		return aaRefusal(admission, ArtifactAdmissionIncomplete, "reviewer inspection did not cover the complete frozen path manifest", inspectionCoverageDiagnostic(coverage), coverage)
	}
	canonical, err := canonicalReviewerResult(request.Result, expected.Lens)
	if err != nil {
		var shapeErr *reviewerResultShapeError
		if errors.As(err, &shapeErr) {
			return aaRefusal(admission, shapeErr.decision, shapeErr.message, nil, nil)
		}
		return aaRefusal(admission, ArtifactAdmissionIncomplete, err.Error(), nil, nil)
	}
	lookup, cleanup, err := newFrozenRepositoryPathLookup(ctx, frozen)
	if err != nil {
		return aaRefusal(admission, ArtifactAdmissionBindingMismatch, "frozen repository path lookup is unavailable", nil, nil)
	}
	defer cleanup()

	for _, line := range canonical.Evidence {
		if evidenceReportsUnavailableInspection(line) {
			return aaRefusal(admission, ArtifactAdmissionIncomplete,
				`reviewer evidence reports the candidate could not be inspected even though inspection.status is "completed"; declare inspection.status: "unavailable" with a non-empty inspection.reason instead of describing the failure only in evidence: `+artifactRecaptureContinuation,
				nil, nil)
		}
	}

	manifestPaths := make(map[string]struct{}, len(frozen.ChangedPathManifest))
	for _, entry := range frozen.ChangedPathManifest {
		manifestPaths[entry.Path] = struct{}{}
	}
	resolve := candidateBasenameResolver(frozen.ChangedPathManifest)
	seen := map[string]struct{}{}
	selfClaimed := []string{}
	for _, finding := range canonical.Findings {
		if _, repeated := seen[finding.ID]; repeated {
			return aaRefusal(admission, ArtifactAdmissionAmbiguous, "reviewer result repeats a finding ID", nil, nil)
		}
		seen[finding.ID] = struct{}{}
		location, parseErr := parseFindingLocation(finding.Location)
		if parseErr != nil {
			diagnostic := findingAdmissionDiagnostic("invalid_finding_location", finding.ID, finding.Location, aaFindingLocationReason(parseErr))
			return aaRefusal(admission, ArtifactAdmissionOutOfScope, "reviewer finding location is invalid", diagnostic, parseErr)
		}
		if _, inManifest := manifestPaths[location.Path]; !inManifest {
			resolved, unique, resolveErr := resolve(location.Path)
			if resolveErr != nil {
				return aaRefusal(admission, ArtifactAdmissionBindingMismatch, "frozen repository path lookup failed", nil, nil)
			}
			if _, resolvedInManifest := manifestPaths[resolved]; !unique || !resolvedInManifest {
				return aaRefusal(admission, ArtifactAdmissionOutOfScope, "reviewer finding location is outside the frozen candidate", nil, nil)
			}
		}
		for _, proof := range finding.ProofRefs {
			outside, offender, lookupErr := referenceOutsideRepository(proof, lookup.contains, resolve)
			if lookupErr != nil {
				return aaRefusal(admission, ArtifactAdmissionBindingMismatch, "frozen repository path lookup failed", nil, nil)
			}
			if outside {
				diagnostic := findingAdmissionDiagnostic("proof_path_out_of_scope", finding.ID, offender, aaUnknownRepositoryPathReason)
				return aaRefusal(admission, ArtifactAdmissionOutOfScope, "reviewer proof references a path outside the frozen repository", diagnostic, outOfScopeCitationCause(diagnostic.Location))
			}
		}
		if isSevereSeverity(finding.Severity) {
			switch finding.CausalDisposition {
			case CausalIntroduced, CausalBehaviorActivated, CausalWorsened:
				selfClaimed = append(selfClaimed, finding.ID)
			}
		}
	}

	claimed, err := canonicalStrings(selfClaimed, aaCandidateCausalLabel)
	if err != nil {
		return aaRefusal(admission, ArtifactAdmissionIncomplete, err.Error(), nil, nil)
	}
	verified, err := canonicalStrings(request.CandidateCausalFindingIDs, aaCandidateCausalLabel)
	if err != nil {
		return aaRefusal(admission, ArtifactAdmissionIncomplete, err.Error(), nil, nil)
	}
	claimedSet := stringSet(claimed)
	for _, id := range verified {
		if _, ok := claimedSet[id]; !ok {
			diagnostic := findingAdmissionDiagnostic("candidate_causality_unclaimed_id", id, "", "id_not_self_claimed_by_finding")
			return aaRefusal(admission, ArtifactAdmissionOutOfScope,
				"verified candidate-causal finding IDs are not a subset of the reviewer's self-claimed candidate-causal findings", diagnostic, nil)
		}
	}
	verifiedSet := stringSet(verified)
	var downgrades []ArtifactAdmissionCausalDowngrade
	for _, id := range claimed {
		if _, ok := verifiedSet[id]; ok {
			continue
		}
		downgrade := ArtifactAdmissionCausalDowngrade{FindingID: id}
		downgrade.Reason = aaUnverifiedLocationReason
		downgrades = append(downgrades, downgrade)
	}
	if len(downgrades) > 0 && request.EvidenceDerivation == EvidenceDerivationDegraded {
		reason := strings.TrimSpace(request.EvidenceDerivationReason)
		if reason == "" {
			reason = aaDegradedDerivationFallback
		}
		diagnostic := findingAdmissionDiagnostic("candidate_causality_evidence_degraded", downgrades[0].FindingID, "", "evidence_derivation_degraded")
		return aaRefusal(admission, ArtifactAdmissionOutOfScope,
			"candidate-causal findings cannot be downgraded because their changed-line evidence derivation is degraded: "+reason+"; "+artifactRecaptureContinuation,
			diagnostic, nil)
	}
	if len(downgrades) > 0 {
		downgraded := make(map[string]struct{}, len(downgrades))
		for _, downgrade := range downgrades {
			downgraded[downgrade.FindingID] = struct{}{}
		}
		findings := make([]Finding, len(canonical.Findings))
		copy(findings, canonical.Findings)
		for index := range findings {
			if _, ok := downgraded[findings[index].ID]; ok {
				findings[index].CausalDisposition = CausalUnknown
			}
		}
		canonical.Findings = findings
		canonical.ResultHash = LensResultHash(canonical)
		payload, payloadErr := CanonicalReviewerResultPayload(request.CanonicalSubjectHash, request.Inspection, canonical)
		if payloadErr != nil {
			return aaRefusal(admission, ArtifactAdmissionIncomplete, payloadErr.Error(), nil, nil)
		}
		admission.CanonicalSHA256 = payloadSHA256(payload)
	}
	admission.Decision = ArtifactAdmissionCompleted
	admission.ResultHash = canonical.ResultHash
	admission.CandidateCausalFindingIDs = verified
	admission.DowngradedCausalFindings = downgrades
	return canonical, admission, nil
}

// Validate checks that an admission is a completed binding of subject. The
// canonical payload is consulted only when findings were downgraded.
func (admission ArtifactAdmission) Validate(subject ArtifactSubject, canonicalPayload []byte) error {
	if admission.Schema != ArtifactAdmissionSchema || admission.Decision != ArtifactAdmissionCompleted ||
		admission.SubjectHash != subject.SubjectHash || !validSHA256(admission.RawSHA256) ||
		!validSHA256(admission.CanonicalSHA256) || !validSHA256(admission.ResultHash) ||
		admission.CandidateCausalFindingIDs == nil || strings.TrimSpace(admission.Diagnostic) != "" {
		return errors.New("artifact admission is not a completed binding")
	}
	canonicalIDs, err := canonicalStrings(admission.CandidateCausalFindingIDs, aaCandidateCausalLabel)
	if err != nil || !equalStrings(canonicalIDs, admission.CandidateCausalFindingIDs) {
		return errors.New("artifact admission candidate-causal finding IDs are not canonical")
	}
	for _, id := range admission.CandidateCausalFindingIDs {
		if !artifactFindingID.MatchString(id) {
			return errors.New("artifact admission candidate-causal finding ID is invalid")
		}
	}
	verified := stringSet(admission.CandidateCausalFindingIDs)
	for _, downgrade := range admission.DowngradedCausalFindings {
		_, overlaps := verified[downgrade.FindingID]
		if !artifactFindingID.MatchString(downgrade.FindingID) || downgrade.Reason != aaUnverifiedLocationReason || overlaps {
			// refusal:by-design world-action: a malformed downgrade record is a producer defect; the exit is fixing the code that wrote it
			return errors.New("artifact admission downgraded causal finding is invalid")
		}
	}
	for index := 1; index < len(admission.DowngradedCausalFindings); index++ {
		if admission.DowngradedCausalFindings[index-1].FindingID >= admission.DowngradedCausalFindings[index].FindingID {
			// refusal:by-design world-action: an unordered downgrade list is a producer defect; the exit is fixing the code that wrote it
			return errors.New("artifact admission downgraded causal finding IDs are not canonical")
		}
	}
	if len(admission.DowngradedCausalFindings) > 0 && admission.CanonicalSHA256 != payloadSHA256(canonicalPayload) {
		// refusal:by-design world-action: a digest that does not cover the rewritten payload is a producer defect fixed in code
		return errors.New("artifact admission canonical digest does not match the downgraded canonical payload")
	}
	return ValidateArtifactSubject(subject)
}

// validateCompleteInspectionCoverage compares inspected paths with the frozen
// manifest. A coverage gap is returned both as the value and as the error.
func validateCompleteInspectionCoverage(paths []string, manifest []ChangedPathManifestEntry) (*InspectionCoverageError, error) {
	inspected, err := canonicalPaths(paths)
	if err != nil {
		return nil, err
	}
	manifestPaths := make([]string, 0, len(manifest))
	for _, entry := range manifest {
		manifestPaths = append(manifestPaths, entry.Path)
	}
	frozen, err := canonicalPaths(manifestPaths)
	if err != nil {
		// refusal:by-design world-action: a non-canonical frozen manifest is a snapshot defect; the exit is fixing the code that built it
		return nil, errors.New("frozen changed-path manifest is not canonical")
	}
	inspectedSet, frozenSet := stringSet(inspected), stringSet(frozen)
	coverage := &InspectionCoverageError{}
	for _, path := range inspected {
		if _, ok := frozenSet[path]; !ok {
			coverage.ForeignPathCount++
		}
	}
	for _, path := range frozen {
		if _, ok := inspectedSet[path]; !ok {
			coverage.MissingPathCount++
		}
	}
	if coverage.MissingPathCount == 0 && coverage.ForeignPathCount == 0 {
		return nil, nil
	}
	return coverage, coverage
}

// inspectionCoverageDiagnostic renders a coverage gap as a structured
// diagnostic that carries counts but never path names.
func inspectionCoverageDiagnostic(coverage *InspectionCoverageError) *ArtifactAdmissionDiagnostic {
	return &ArtifactAdmissionDiagnostic{
		Code:             "inspection_coverage",
		Reason:           coverage.reason(),
		MissingPathCount: coverage.MissingPathCount,
		ForeignPathCount: coverage.ForeignPathCount,
	}
}

// findingAdmissionDiagnostic builds a finding-scoped diagnostic, keeping the
// finding ID and location only when they are safe to echo.
func findingAdmissionDiagnostic(code, findingID, location, reason string) *ArtifactAdmissionDiagnostic {
	id := strings.TrimSpace(findingID)
	if len(id) > aaMaxDiagnosticFindingIDLength || !artifactFindingID.MatchString(id) {
		id = ""
	}
	diagnostic := &ArtifactAdmissionDiagnostic{Code: code, FindingID: id, Location: safeAdmissionLocation(code, location, reason)}
	diagnostic.Reason = reason
	return diagnostic
}

// safeAdmissionLocation returns the trimmed location only when it is a
// bounded, single-colon repository location consistent with code and reason.
func safeAdmissionLocation(code, value, reason string) string {
	location := strings.TrimSpace(value)
	if len(location) > aaMaxDiagnosticLocationLength || !utf8.ValidString(location) || strings.Count(location, ":") != 1 {
		return ""
	}
	for _, char := range location {
		if unicode.IsControl(char) {
			return ""
		}
	}
	separator := strings.IndexByte(location, ':')
	if _, err := normalizeLogicalPath(location[:separator]); err != nil {
		return ""
	}
	if !artifactAdmissionLocationSuffix.MatchString(location[separator+1:]) {
		return ""
	}
	_, parseErr := parseFindingLocation(location)
	switch code {
	case "candidate_causality_unproven":
		if reason != "line_not_changed_by_candidate" || parseErr != nil {
			return ""
		}
	case "proof_path_out_of_scope":
		if reason != aaUnknownRepositoryPathReason || parseErr != nil {
			return ""
		}
	case "invalid_finding_location":
		var locationErr *FindingLocationError
		if parseErr == nil || !errors.As(parseErr, &locationErr) || string(locationErr.Reason) != reason {
			return ""
		}
	default:
		return ""
	}
	return location
}

// NewArtifactLocationAdmissionError reports an invalid finding location found
// outside AdmitArtifact with the same structured shape admission uses.
func NewArtifactLocationAdmissionError(findingID, location string, cause error) error {
	return &ArtifactAdmissionError{
		Admission: ArtifactAdmission{
			Decision:   ArtifactAdmissionOutOfScope,
			Diagnostic: "reviewer finding location is invalid",
		},
		Diagnostic: findingAdmissionDiagnostic("invalid_finding_location", findingID, location, aaFindingLocationReason(cause)),
		cause:      cause,
	}
}

// outOfScopeCitationCause is the cause carried by a refused proof citation;
// it names the token only when the caller already proved it safe.
func outOfScopeCitationCause(safeToken string) error {
	if safeToken == "" {
		// refusal:by-design world-action: the reviewer must cite a repository path that exists; the exit is a corrected reviewer result
		return errors.New("reviewer citation names an unknown or malformed repository path")
	}
	// refusal:by-design world-action: the reviewer must cite a repository path that exists; the exit is a corrected reviewer result
	return fmt.Errorf("reviewer citation %q names an unknown or malformed repository path", safeToken)
}

// artifactReferenceToken is one whitespace- or quote-delimited token of a
// citation.
type artifactReferenceToken struct {
	value  string
	quoted bool
}

func aaIsQuote(char rune) bool { return char == '\'' || char == '"' || char == '`' }

// artifactReferenceTokens splits a citation into bare and quoted tokens.
func artifactReferenceTokens(value string) []artifactReferenceToken {
	var tokens []artifactReferenceToken
	var bare strings.Builder
	flush := func() {
		if bare.Len() > 0 {
			tokens = append(tokens, artifactReferenceToken{value: bare.String()})
			bare.Reset()
		}
	}
	for index := 0; index < len(value); {
		char, width := utf8.DecodeRuneInString(value[index:])
		switch {
		case aaIsQuote(char):
			flush()
			rest := value[index+width:]
			closing := strings.IndexRune(rest, char)
			if closing < 0 {
				index += width
				continue
			}
			if inner := rest[:closing]; inner != "" {
				tokens = append(tokens, artifactReferenceToken{value: inner, quoted: true})
			}
			index += width + closing + utf8.RuneLen(char)
		case unicode.IsSpace(char):
			flush()
			index += width
		default:
			bare.WriteString(value[index : index+width])
			index += width
		}
	}
	flush()
	return tokens
}

func aaOnlyDigitsAndDots(value string) bool {
	for _, char := range value {
		if (char < '0' || char > '9') && char != '.' {
			return false
		}
	}
	return true
}

func aaPositiveLineSuffix(value string) bool {
	nonZero := false
	for index := 0; index < len(value); index++ {
		if value[index] < '0' || value[index] > '9' {
			return false
		}
		if value[index] != '0' {
			nonZero = true
		}
	}
	return nonZero
}

// artifactRepositoryPathReference decides whether a token cites a repository
// path with a line, and whether that citation is malformed.
func artifactRepositoryPathReference(token artifactReferenceToken) (string, bool) {
	value := token.value
	if !token.quoted {
		value = strings.TrimLeft(value, "([{<")
		value = strings.TrimRight(value, ")]}>.,;!?")
	}
	separator := strings.LastIndex(value, ":")
	if separator <= 0 || separator == len(value)-1 {
		return "", false
	}
	head, suffix := value[:separator], value[separator+1:]
	if !strings.Contains(head, "/") && aaOnlyDigitsAndDots(head) {
		return "", false
	}
	if !aaPositiveLineSuffix(suffix) {
		return "", false
	}
	if strings.Contains(head, "://") {
		return "", false
	}
	if !token.quoted && !strings.Contains(head, "/") && !strings.Contains(head, ".") {
		return "", false
	}
	normalized, err := normalizeLogicalPath(head)
	if err != nil || normalized != head {
		return "", true
	}
	return head, false
}

// candidateBasenameResolver resolves a bare file name to the one manifest
// path that carries it. Root-level paths are not indexed.
func candidateBasenameResolver(manifest []ChangedPathManifestEntry) func(string) (string, bool, error) {
	index := map[string]string{}
	ambiguous := map[string]bool{}
	for _, entry := range manifest {
		slash := strings.LastIndex(entry.Path, "/")
		if slash < 0 {
			continue
		}
		base := entry.Path[slash+1:]
		if existing, ok := index[base]; ok && existing != entry.Path {
			ambiguous[base] = true
			continue
		}
		index[base] = entry.Path
	}
	return func(name string) (string, bool, error) {
		if strings.Contains(name, "/") || ambiguous[name] {
			return "", false, nil
		}
		resolved, ok := index[name]
		if !ok {
			return "", false, nil
		}
		return resolved, true, nil
	}
}

// referenceOutsideRepository reports the first token of value that cites a
// path the frozen repository does not hold.
func referenceOutsideRepository(value string, lookup func(string) (bool, error), resolveBasename func(string) (string, bool, error)) (outside bool, offender string, err error) {
	for _, token := range artifactReferenceTokens(value) {
		path, malformed := artifactRepositoryPathReference(token)
		if malformed {
			return true, token.value, nil
		}
		if path == "" {
			continue
		}
		found, lookupErr := lookup(path)
		if lookupErr != nil {
			return false, "", lookupErr
		}
		if found {
			continue
		}
		resolved, unique, resolveErr := resolveBasename(path)
		if resolveErr != nil {
			return false, "", resolveErr
		}
		if !unique {
			return true, token.value, nil
		}
		found, lookupErr = lookup(resolved)
		if lookupErr != nil {
			return false, "", lookupErr
		}
		if !found {
			return true, token.value, nil
		}
	}
	return false, "", nil
}

// frozenRepositoryPathLookup answers whether a logical path names a file in
// the frozen base or candidate tree.
type frozenRepositoryPathLookup struct {
	ctx   context.Context
	root  string
	env   []string
	trees []string
	cache map[string]bool
}

// newFrozenRepositoryPathLookup prepares an isolated Git environment over the
// frozen trees. The returned cleanup is always safe to call.
func newFrozenRepositoryPathLookup(ctx context.Context, frozen FrozenCandidateContext) (*frozenRepositoryPathLookup, func(), error) {
	noop := func() {}
	if ctx == nil || frozen.repositoryRoot == "" || !validGitTree(frozen.BaseTree) || !validGitTree(frozen.CandidateTree) {
		// refusal:by-design world-action: a frozen context without repository identity is a caller defect fixed in code
		return nil, noop, errors.New("frozen repository identity is incomplete")
	}
	if err := ctx.Err(); err != nil {
		return nil, noop, err
	}
	env, release, err := isolatedImmutableTreeGit(ctx, frozen.repositoryRoot)
	if err != nil {
		return nil, noop, err
	}
	trees := []string{frozen.BaseTree}
	if frozen.CandidateTree != frozen.BaseTree {
		trees = append(trees, frozen.CandidateTree)
	}
	lookup := &frozenRepositoryPathLookup{ctx: ctx, root: frozen.repositoryRoot, env: env, trees: trees, cache: map[string]bool{}}
	cleanup := func() {
		if release != nil {
			_ = release()
		}
	}
	return lookup, cleanup, nil
}

// contains reports whether path is a file entry of any frozen tree.
func (lookup *frozenRepositoryPathLookup) contains(path string) (bool, error) {
	if known, ok := lookup.cache[path]; ok {
		return known, nil
	}
	limit := len(path) + len("160000 commit ") + 64 + 2
	for _, tree := range lookup.trees {
		output, err := runGitLimited(lookup.ctx, lookup.root, lookup.env, nil, limit,
			"ls-tree", "-z", "--full-tree", tree, "--", ":(literal)"+path)
		if err != nil {
			return false, err
		}
		if len(output) == 0 {
			continue
		}
		mode, kind, ok := aaParseLiteralTreeEntry(output, path)
		if !ok {
			// refusal:by-design world-action: Git answered a literal lookup with another entry; the exit is repairing the repository or Git
			return false, errors.New("literal repository path lookup returned a non-exact result")
		}
		switch mode + " " + kind {
		case "040000 tree":
			continue
		case "100644 blob", "100755 blob", "120000 blob", "160000 commit":
			lookup.cache[path] = true
			return true, nil
		default:
			// refusal:by-design world-action: Git reported an entry type no repository file can have; the exit is repairing the repository
			return false, errors.New("literal repository path lookup returned an invalid file entry")
		}
	}
	lookup.cache[path] = false
	return false, nil
}

// aaParseLiteralTreeEntry parses exactly one `<mode> <type> <oid>\t<path>\x00`
// record naming path.
func aaParseLiteralTreeEntry(output []byte, path string) (mode, kind string, ok bool) {
	record, found := bytes.CutSuffix(output, []byte{0})
	if !found || bytes.IndexByte(record, 0) >= 0 {
		return "", "", false
	}
	meta, name, found := bytes.Cut(record, []byte{'\t'})
	if !found || string(name) != path {
		return "", "", false
	}
	fields := strings.Split(string(meta), " ")
	if len(fields) != 3 || !validGitTree(fields[2]) {
		return "", "", false
	}
	return fields[0], fields[1], true
}

// jsonStructuralCensus counts the structural bytes seen while scanning a
// reviewer payload for an object.
type jsonStructuralCensus struct {
	objectsOpened     int
	objectsClosed     int
	arraysOpened      int
	arraysClosed      int
	lastStructuralEnd int
}

func (census *jsonStructuralCensus) mark(index int) { census.lastStructuralEnd = index + 1 }

func (census jsonStructuralCensus) describe(payloadLength int) string {
	if census.objectsOpened == 0 {
		return "no object start was found in " + strconv.Itoa(payloadLength) + " bytes"
	}
	return fmt.Sprintf("%s opened, %d closed; %s opened, %d closed; scan ended at byte %d",
		pluralCount(census.objectsOpened, "object"), census.objectsClosed,
		pluralCount(census.arraysOpened, "array"), census.arraysClosed, census.lastStructuralEnd)
}

func pluralCount(count int, noun string) string {
	if count == 1 {
		return fmt.Sprintf("%d %s", count, noun)
	}
	return fmt.Sprintf("%d %ss", count, noun)
}

// ExtractBoundedSingleJSONObject finds the single JSON object in a bounded
// reviewer transport payload.
func ExtractBoundedSingleJSONObject(payload []byte, limit int) ([]byte, ArtifactAdmissionDecision, error) {
	if limit <= 0 || len(payload) == 0 || len(payload) > limit {
		return nil, ArtifactAdmissionIncomplete, errors.New("reviewer payload is empty or exceeds the native bound")
	}
	var census jsonStructuralCensus
	var candidates [][]byte
	depth, start, openBrace := 0, -1, -1
	inString, escaped := false, false
	for index := 0; index < len(payload); index++ {
		char := payload[index]
		if depth == 0 {
			if char == '{' {
				depth, start, openBrace = 1, index, index
				inString, escaped = false, false
				census.objectsOpened++
				census.mark(index)
			}
			continue
		}
		if inString {
			switch {
			case escaped:
				escaped = false
			case char == '\\':
				escaped = true
			case char == '"':
				inString = false
			}
			continue
		}
		switch char {
		case '"':
			inString = true
		case '[':
			census.arraysOpened++
			census.mark(index)
		case ']':
			census.arraysClosed++
			census.mark(index)
		case '{':
			depth++
			census.objectsOpened++
			census.mark(index)
		case '}':
			depth--
			census.objectsClosed++
			census.mark(index)
			if depth == 0 {
				fragment := payload[start : index+1]
				var object map[string]any
				if json.Unmarshal(fragment, &object) == nil && object != nil {
					candidates = append(candidates, fragment)
				}
			}
		}
	}
	if depth > 0 && len(candidates) == 0 {
		if object := objectAfterTaggedProse(payload, openBrace); object != nil {
			return bytes.Clone(object), ArtifactAdmissionCompleted, nil
		}
	}
	if depth > 0 || len(candidates) == 0 {
		// refusal:by-design operator-knowledge: only the operator can tell why the reviewer emitted no complete object; the census says where the scan stopped
		return nil, ArtifactAdmissionIncomplete, fmt.Errorf("reviewer payload contains no complete JSON object: %s", census.describe(len(payload)))
	}
	if len(candidates) > 1 {
		return nil, ArtifactAdmissionAmbiguous, errors.New("reviewer payload contains multiple JSON objects")
	}
	return bytes.Clone(bytes.TrimSpace(candidates[0])), ArtifactAdmissionCompleted, nil
}

// objectAfterTaggedProse admits the object that follows one leading
// lowercase reasoning tag when an unmatched brace inside that tag kept the
// structural scan open.
func objectAfterTaggedProse(payload []byte, openBrace int) []byte {
	trimmed := bytes.TrimLeft(payload, " \t\r\n")
	offset := len(payload) - len(trimmed)
	if len(trimmed) == 0 || trimmed[0] != '<' {
		return nil
	}
	end := bytes.IndexByte(trimmed, '>')
	if end <= 1 {
		return nil
	}
	tag := trimmed[1:end]
	for _, char := range tag {
		if char < 'a' || char > 'z' {
			return nil
		}
	}
	rest := trimmed[end+1:]
	closing := []byte("</" + string(tag) + ">")
	closingAt := bytes.Index(rest, closing)
	if closingAt < 0 {
		return nil
	}
	if openBrace < 0 || openBrace >= offset+end+1+closingAt {
		return nil
	}
	after := bytes.TrimSpace(rest[closingAt+len(closing):])
	if len(after) == 0 || after[0] != '{' || !json.Valid(after) {
		return nil
	}
	return after
}

// aaUnavailableInspectionPhrases are the read and access failure phrases a
// reviewer writes when it could not inspect the candidate.
var aaUnavailableInspectionPhrases = []string{
	"inspection blocked", "inspection was blocked", "access denied", "permission denied",
	"candidate unavailable", "candidate was unavailable", "immutable candidate unavailable",
	"could not inspect", "unable to inspect", "was not inspected", "not inspected",
	"could not be inspected", "cannot be inspected", "can not be inspected",
	"was not able to be inspected", "were not able to be inspected",
	"no candidate contents were available", "no candidate content was available",
	"read denied", "denied by filesystem", "cannot read diff", "cannot read manifest",
	"could not read the candidate", "unable to read the candidate",
}

// evidenceReportsUnavailableInspection reports whether free-text evidence
// describes a failed inspection.
func evidenceReportsUnavailableInspection(value string) bool {
	normalized := strings.Join(strings.Fields(strings.ToLower(value)), " ")
	for _, phrase := range aaUnavailableInspectionPhrases {
		if strings.Contains(normalized, phrase) {
			return true
		}
	}
	return false
}

// ValidationCheckInconclusive decides whether a targeted validator check is
// inconclusive. A typed inspection decides alone; without one, the evidence
// lines are scanned for inspection failure wording.
func ValidationCheckInconclusive(inspection *ValidationInspection, evidence []string) (bool, error) {
	if inspection != nil {
		switch inspection.Status {
		case ValidationInspectionCompleted:
			return false, nil
		case ValidationInspectionUnavailable:
			return true, nil
		default:
			return false, fmt.Errorf("targeted validator inspection.status %q is invalid; the only admitted values are \"completed\" and \"unavailable\"; rerun lsh review capture-validation --execute=true with a corrected result", inspection.Status)
		}
	}
	for _, line := range evidence {
		if evidenceReportsUnavailableInspection(line) {
			return true, nil
		}
	}
	return false, nil
}
