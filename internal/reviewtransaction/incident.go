package reviewtransaction

// IncidentTarget identifies the code, configuration and artifacts an
// incident concerns.
type IncidentTarget struct {
	CodeTree               string `json:"code_tree"`
	ConfigHash             string `json:"config_hash"`
	GeneratedArtifactsHash string `json:"generated_artifacts_hash"`
	ProvenanceHash         string `json:"provenance_hash"`
}

func validIncidentTarget(target IncidentTarget) bool {
	return validGitTree(target.CodeTree) &&
		validSHA256(target.ConfigHash) &&
		validSHA256(target.GeneratedArtifactsHash) &&
		validSHA256(target.ProvenanceHash)
}
