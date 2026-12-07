package reviewtransaction

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewerprovider"
)

// ReviewerResultSchema is the provider's published lens result schema.
const ReviewerResultSchema = reviewerprovider.LensResultSchema

// ReviewerResult is the envelope a reviewer returns for one lens.
type ReviewerResult struct {
	SubjectHash string             `json:"subject_hash"`
	Inspection  ArtifactInspection `json:"inspection"`
	Lens        string             `json:"lens,omitempty"`
	Findings    []Finding          `json:"findings"`
	Evidence    []string           `json:"evidence"`
}

// reviewerResultShapeError carries an admission decision with its message.
type reviewerResultShapeError struct {
	decision ArtifactAdmissionDecision
	message  string
}

func (err *reviewerResultShapeError) Error() string {
	return err.message
}

// findingIDPrefixByLens maps long lens names to their finding ID prefixes.
var findingIDPrefixByLens = map[string]string{
	LensRisk:        "R1-",
	LensReadability: "R2-",
	LensReliability: "R3-",
	LensResilience:  "R4-",
}

// FindingIDPrefixForLens returns the finding ID prefix of a long lens name,
// or "" for anything else.
func FindingIDPrefixForLens(lens string) string {
	return findingIDPrefixByLens[lens]
}

// CanonicalizeReviewerResult decodes a reviewer envelope and canonicalizes
// it against the lens the reviewer was asked for. The subject hash and the
// inspection pass through unchecked.
func CanonicalizeReviewerResult(payload []byte, expectedLens string) (ReviewerResult, error) {
	members, result, err := decodeReviewerResult(payload)
	if err != nil {
		return ReviewerResult{}, err
	}
	return canonicalizeReviewerResult(members, result, expectedLens)
}

func decodeReviewerResult(payload []byte) (map[string]json.RawMessage, ReviewerResult, error) {
	var members map[string]json.RawMessage
	if err := json.Unmarshal(payload, &members); err != nil {
		// refusal:by-design operator-knowledge: only the reviewer that produced the payload knows what it meant to send
		return nil, ReviewerResult{}, fmt.Errorf("reviewer result does not match the required schema fields")
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	var result ReviewerResult
	if err := decoder.Decode(&result); err != nil {
		return nil, ReviewerResult{}, fmt.Errorf("decode reviewer result: %w", err)
	}
	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); err != io.EOF {
		// refusal:by-design world-action: the reviewer has to resend a single JSON object
		return nil, ReviewerResult{}, fmt.Errorf("reviewer result must contain exactly one JSON object")
	}
	if txMissingOrNull(members, "findings") || txMissingOrNull(members, "evidence") {
		// refusal:by-design world-action: the reviewer has to resend explicit findings and evidence arrays
		return nil, ReviewerResult{}, fmt.Errorf("reviewer result requires explicit findings and evidence arrays")
	}
	return members, result, nil
}

// txMissingOrNull reports whether a top-level member is absent or null.
func txMissingOrNull(members map[string]json.RawMessage, name string) bool {
	raw, ok := members[name]
	return !ok || string(bytes.TrimSpace(raw)) == "null"
}

func canonicalizeReviewerResult(members map[string]json.RawMessage, result ReviewerResult, expectedLens string) (ReviewerResult, error) {
	lens, err := canonicalReviewerLens(members, expectedLens)
	if err != nil {
		return ReviewerResult{}, err
	}
	if err := validateExplicitReviewerFindingFields(members); err != nil {
		return ReviewerResult{}, err
	}
	canonical, err := canonicalReviewerResult(LensResult{Lens: lens, Findings: result.Findings, Evidence: result.Evidence}, expectedLens)
	if err != nil {
		return ReviewerResult{}, err
	}
	result.Lens = canonical.Lens
	result.Findings = canonical.Findings
	result.Evidence = canonical.Evidence
	return result, nil
}

// canonicalReviewerLens accepts an omitted lens, or the expected lens in its
// long or short spelling, and always answers with the expected lens.
func canonicalReviewerLens(members map[string]json.RawMessage, expectedLens string) (string, error) {
	raw, ok := members["lens"]
	if !ok {
		return expectedLens, nil
	}
	var reported string
	if err := json.Unmarshal(raw, &reported); err != nil || (reported != expectedLens && reported != txShortLens(expectedLens)) {
		// refusal:by-design world-action: the reviewer has to resend the result for the lens it was given
		return "", fmt.Errorf("reviewer result does not report the required selected-lens binding")
	}
	return expectedLens, nil
}

// validateExplicitReviewerFindingFields checks the lens a finding names
// explicitly, before canonicalization fills in defaults.
func validateExplicitReviewerFindingFields(members map[string]json.RawMessage) error {
	var findings []map[string]json.RawMessage
	if err := json.Unmarshal(members["findings"], &findings); err != nil {
		// refusal:by-design operator-knowledge: only the reviewer knows which findings it meant to report
		return fmt.Errorf("reviewer result findings do not match the required schema")
	}
	for index, finding := range findings {
		raw, ok := finding["lens"]
		if !ok {
			continue
		}
		var lens string
		if err := json.Unmarshal(raw, &lens); err != nil || !isPublishedReviewerFindingLens(lens) {
			// refusal:by-design operator-knowledge: only the reviewer knows which lens the finding belongs to
			return fmt.Errorf("reviewer result finding[%d] has an invalid explicit lens", index)
		}
	}
	return nil
}

// isPublishedReviewerFindingLens accepts a lens in its long or short form.
func isPublishedReviewerFindingLens(lens string) bool {
	return isSupportedLens(lens) || isSupportedLens("review-"+lens)
}

// canonicalReviewerResult canonicalizes a lens result and then checks that
// it is bound to the expected lens and that its findings are admissible.
func canonicalReviewerResult(result LensResult, expectedLens string) (LensResult, error) {
	canonical, err := CanonicalCompactLensResult(result)
	if err != nil {
		return LensResult{}, err
	}
	if canonical.Lens != expectedLens {
		return LensResult{}, &reviewerResultShapeError{decision: ArtifactAdmissionBindingMismatch, message: "reviewer result is not bound to the selected lens"}
	}
	prefix := FindingIDPrefixForLens(expectedLens)
	for _, finding := range canonical.Findings {
		if !artifactFindingID.MatchString(finding.ID) {
			return LensResult{}, &reviewerResultShapeError{decision: ArtifactAdmissionBindingMismatch, message: "reviewer finding ID does not match the native ASCII schema"}
		}
		if !strings.HasPrefix(finding.ID, prefix) {
			return LensResult{}, &reviewerResultShapeError{
				decision: ArtifactAdmissionBindingMismatch,
				message:  fmt.Sprintf("reviewer finding ID is not bound to the selected lens: expected_prefix=%s received_id=%s", prefix, finding.ID),
			}
		}
		if isSevereSeverity(finding.Severity) && (!isSupportedEvidenceClass(finding.EvidenceClass) || !isSupportedCausalDisposition(finding.CausalDisposition)) {
			return LensResult{}, &reviewerResultShapeError{decision: ArtifactAdmissionIncomplete, message: "severe reviewer finding requires supported evidence_class and causal_disposition"}
		}
	}
	return canonical, nil
}
