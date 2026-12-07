package organicruntime_test

import "encoding/json"

// Decode-only views of what lsh prints, plus the reviewer result the tests
// feed back in. The Go names are local; the JSON tags are the wire contract.

// organicStartResult is the projection of `review start`.
type organicStartResult struct {
	Action           string   `json:"action"`
	LensesRequired   bool     `json:"lenses_required"`
	State            string   `json:"state"`
	RiskLevel        string   `json:"risk_level"`
	SelectedLenses   []string `json:"selected_lenses"`
	ChangedLines     int      `json:"changed_lines"`
	CorrectionBudget int      `json:"correction_budget"`
	Projection       string   `json:"projection"`
	TargetMode       string   `json:"target_mode"`
	TargetIdentity   string   `json:"target_identity"`
	BaseTree         string   `json:"base_tree"`
	RepositoryCtx    struct {
		TargetIdentity string `json:"target_identity"`
	} `json:"repository_context"`
	Acknowledgement *k8Execute `json:"acknowledgement"`

	// selectors are the status selectors the test passed to start, kept so
	// a later status call addresses the same target.
	selectors []string
}

// organicFinalizeResult is the projection of a terminal capture or plan.
type organicFinalizeResult struct {
	Operation       string     `json:"operation"`
	LineageID       string     `json:"lineage_id"`
	State           string     `json:"state"`
	Action          string     `json:"action"`
	ReceiptPath     string     `json:"receipt_path"`
	Acknowledgement *k8Execute `json:"acknowledgement"`

	selectors []string
}

// k8GateResult is the projection of `review validate --gate`.
type k8GateResult struct {
	Schema   string `json:"schema"`
	Result   string `json:"result"`
	Allowed  bool   `json:"allowed"`
	Action   string `json:"action"`
	Reason   string `json:"reason"`
	Delivery string `json:"delivery"`
	Context  struct {
		Gate          string    `json:"gate"`
		LineageID     string    `json:"lineage_id"`
		StoreRevision string    `json:"store_revision"`
		BundleDigest  string    `json:"bundle_digest"`
		BaseTree      string    `json:"base_tree"`
		CandidateTree string    `json:"candidate_tree"`
		Denial        *k8Denial `json:"denial"`
	} `json:"context"`
}

type k8Denial struct {
	Stage string `json:"stage"`
	Code  string `json:"code"`
}

// k8ModeResult is the projection of `review mode`.
type k8ModeResult struct {
	Schema    string `json:"schema"`
	Operation string `json:"operation"`
	Scope     string `json:"scope"`
	Status    struct {
		Schema     string          `json:"schema"`
		Global     json.RawMessage `json:"global"`
		CloneLocal json.RawMessage `json:"clone_local"`
		Effective  string          `json:"effective"`
		Source     string          `json:"source"`
		Revision   json.RawMessage `json:"revision"`
	} `json:"status"`
}

// k8ProviderStatus is the projection of `review status --contract`.
type k8ProviderStatus struct {
	TargetIdentity string          `json:"target_identity"`
	Applicability  json.RawMessage `json:"applicability"`
	NextTransition *k8Transition   `json:"next_transition"`
	Authority      struct {
		LineageID  string `json:"lineage_id"`
		State      string `json:"state"`
		Revision   string `json:"revision"`
		Projection struct {
			BaseTree string `json:"base_tree"`
		} `json:"projection"`
	} `json:"authority"`
}

type k8Transition struct {
	Kind       string     `json:"kind"`
	ReasonCode string     `json:"reason_code"`
	Execute    *k8Execute `json:"execute"`
	Collect    *k8Collect `json:"collect"`
}

type k8Execute struct {
	Operation string       `json:"operation"`
	Arguments []k8Argument `json:"arguments"`
}

// argument returns the value of the first argument with the given name.
func (e *k8Execute) argument(name string) string {
	for _, candidate := range e.Arguments {
		if candidate.Name == name {
			return candidate.Value
		}
	}
	return ""
}

type k8Argument struct {
	Name  string `json:"name"`
	Value string `json:"value"`
	Token string `json:"token"`
}

type k8Collect struct {
	Inputs []struct {
		Arguments []k8Argument `json:"arguments"`
	} `json:"inputs"`
}

// k8CorrectionStatus is the status view the correction journey reads.
type k8CorrectionStatus struct {
	NextTransition *struct {
		Kind       string `json:"kind"`
		ReasonCode string `json:"reason_code"`
		Collect    *struct {
			Inputs []struct {
				CaptureOperation string `json:"capture_operation"`
				Arguments        []struct {
					Name  string `json:"name"`
					Value string `json:"value"`
				} `json:"arguments"`
			} `json:"inputs"`
		} `json:"collect"`
	} `json:"next_transition"`
}

// k8CapturePreflight is the projection of `review capture-result --preflight`.
type k8CapturePreflight struct {
	ArtifactSubject struct {
		SubjectHash string `json:"subject_hash"`
	} `json:"artifact_subject"`
	ChangedPathManifest []struct {
		Path string `json:"path"`
	} `json:"changed_path_manifest"`
}

// k8ReviewerResult is the reviewer result written as capture input.
type k8ReviewerResult struct {
	SubjectHash string        `json:"subject_hash,omitempty"`
	Inspection  *k8Inspection `json:"inspection,omitempty"`
	Lens        string        `json:"lens"`
	Findings    []k8Finding   `json:"findings"`
	Evidence    []string      `json:"evidence"`
}

type k8Inspection struct {
	Status string   `json:"status"`
	Paths  []string `json:"paths"`
}

type k8Finding struct {
	ID                string   `json:"id,omitempty"`
	Location          string   `json:"location"`
	Severity          string   `json:"severity"`
	Claim             string   `json:"claim"`
	ProofRefs         []string `json:"proof_refs"`
	EvidenceClass     string   `json:"evidence_class"`
	CausalDisposition string   `json:"causal_disposition"`
}
