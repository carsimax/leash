package reviewtransaction

import (
	"encoding/json"
	"errors"
)

const (
	LedgerSchema         = "gentle-ai.review-ledger/v1"
	CanonicalEmptyLedger = `{"schema":"gentle-ai.review-ledger/v1","findings":[]}`
)

type ledgerEnvelope struct {
	Schema   string    `json:"schema"`
	Findings []Finding `json:"findings"`
}

// ledgerFinding deliberately excludes admission-only causal fields. The v1
// ledger is a stable projection of the frozen finding text; evidence routing
// remains bound by the native lens-result and compact-authority identities.
type ledgerFinding struct {
	ID        string   `json:"id"`
	Lens      string   `json:"lens,omitempty"`
	Location  string   `json:"location,omitempty"`
	Severity  string   `json:"severity,omitempty"`
	Claim     string   `json:"claim,omitempty"`
	ProofRefs []string `json:"proof_refs,omitempty"`
}

type strictLedgerEnvelope struct {
	Schema   string          `json:"schema"`
	Findings []ledgerFinding `json:"findings"`
}

func ledgerProjection(findings []Finding) []ledgerFinding {
	if findings == nil {
		return nil
	}
	projected := make([]ledgerFinding, len(findings))
	for index, finding := range findings {
		projected[index] = ledgerFinding{
			ID: finding.ID, Lens: finding.Lens, Location: finding.Location, Severity: finding.Severity,
			Claim: finding.Claim, ProofRefs: finding.ProofRefs,
		}
	}
	return projected
}

// CanonicalLedger returns the exact bytes accepted by the native freeze boundary.
func CanonicalLedger(findings []Finding) ([]byte, error) {
	if findings == nil {
		return nil, errors.New("ledger requires an explicit findings array")
	}
	return json.Marshal(strictLedgerEnvelope{Schema: LedgerSchema, Findings: ledgerProjection(findings)})
}
