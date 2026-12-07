package reviewtransaction

import (
	"encoding/json"
	"errors"
)

// LedgerSchema names the canonical v1 findings ledger.
const LedgerSchema = "lsh.review-ledger/v1"

// CanonicalEmptyLedger is the canonical ledger of an empty findings array.
const CanonicalEmptyLedger = `{"schema":"lsh.review-ledger/v1","findings":[]}`

// ledgerFinding is the part of a finding the v1 ledger keeps.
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

// ledgerEnvelope has the ledger keys over full findings.
type ledgerEnvelope struct {
	Schema   string    `json:"schema"`
	Findings []Finding `json:"findings"`
}

// CanonicalLedger returns the canonical v1 ledger bytes of findings.
func CanonicalLedger(findings []Finding) ([]byte, error) {
	if findings == nil {
		return nil, errors.New("ledger requires an explicit findings array")
	}
	return json.Marshal(strictLedgerEnvelope{Schema: LedgerSchema, Findings: ledgerProjection(findings)})
}

// ledgerProjection drops the evidence class and causal disposition, keeping
// values and order as given; nil stays nil.
func ledgerProjection(findings []Finding) []ledgerFinding {
	if findings == nil {
		return nil
	}
	projected := make([]ledgerFinding, len(findings))
	for index, finding := range findings {
		projected[index] = ledgerFinding{
			ID:        finding.ID,
			Lens:      finding.Lens,
			Location:  finding.Location,
			Severity:  finding.Severity,
			Claim:     finding.Claim,
			ProofRefs: finding.ProofRefs,
		}
	}
	return projected
}
