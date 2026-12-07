package reviewtransaction

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
)

// Legacy candidate decline records are read-only: nothing writes them any
// more and no gate consults them. The parser is kept so stored records can
// still be validated.

const (
	CandidateDeclineAuthorizationSchema = "lsh.review-candidate-decline/v1"
	candidateDeclineDigestDomain        = "lsh.review-candidate-decline-digest/v1"
)

// ErrCandidateDeclineCorrupt is declared for compatibility and never returned.
//
// refusal:by-design world-action: a corrupt legacy record can only be removed or restored by hand
var ErrCandidateDeclineCorrupt = errors.New("candidate decline authorization is corrupt")

// CandidateDeclineAuthorization is one stored legacy decline record.
type CandidateDeclineAuthorization struct {
	Schema           string   `json:"schema"`
	Snapshot         Snapshot `json:"snapshot"`
	AuthorizationRef string   `json:"authorization_ref"`
}

// candidateDeclineDigest is the domain digest of the record with an empty
// AuthorizationRef.
func candidateDeclineDigest(authorization CandidateDeclineAuthorization) (string, error) {
	authorization.AuthorizationRef = ""
	payload, err := json.Marshal(authorization)
	if err != nil {
		return "", err
	}
	preimage := make([]byte, 0, len(candidateDeclineDigestDomain)+1+len(payload))
	preimage = append(preimage, candidateDeclineDigestDomain...)
	preimage = append(preimage, 0)
	preimage = append(preimage, payload...)
	sum := sha256.Sum256(preimage)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

func (authorization CandidateDeclineAuthorization) validate() error {
	if authorization.Schema != CandidateDeclineAuthorizationSchema {
		// refusal:by-design world-action: a legacy record with another schema can only be removed by hand
		return errors.New("invalid candidate decline authorization schema")
	}
	if err := validateCompactSnapshot(authorization.Snapshot); err != nil {
		return fmt.Errorf("invalid candidate decline snapshot: %w", err)
	}
	if !validSHA256(authorization.AuthorizationRef) {
		// refusal:by-design world-action: a legacy record with a malformed ref can only be removed by hand
		return errors.New("invalid candidate decline authorization ref")
	}
	digest, err := candidateDeclineDigest(authorization)
	if err != nil {
		return err
	}
	if authorization.AuthorizationRef != digest {
		// refusal:by-design world-action: a legacy record whose ref disagrees with its content can only be removed by hand
		return errors.New("candidate decline authorization ref does not match canonical content")
	}
	return nil
}

// canonicalCandidateDeclinePayload is the compact JSON of a valid record
// followed by one LF.
func canonicalCandidateDeclinePayload(authorization CandidateDeclineAuthorization) ([]byte, error) {
	if err := authorization.validate(); err != nil {
		return nil, err
	}
	payload, err := json.Marshal(authorization)
	if err != nil {
		return nil, err
	}
	return append(payload, '\n'), nil
}

// parseCandidateDeclineAuthorization strictly decodes and validates a stored
// record and requires its bytes to be canonical.
func parseCandidateDeclineAuthorization(payload []byte) (CandidateDeclineAuthorization, error) {
	var authorization CandidateDeclineAuthorization
	if err := decodeStrictRARJSON(payload, &authorization); err != nil {
		return CandidateDeclineAuthorization{}, err
	}
	canonical, err := canonicalCandidateDeclinePayload(authorization)
	if err != nil {
		return CandidateDeclineAuthorization{}, err
	}
	if !bytes.Equal(canonical, payload) {
		// refusal:by-design world-action: a non-canonical legacy record can only be removed or rewritten by hand
		return CandidateDeclineAuthorization{}, errors.New("candidate decline authorization is not canonical")
	}
	return authorization, nil
}
