package reviewtransaction

import "strings"

// Statuses a base-advance proof may carry.
const (
	baseAdvanceCompatibleStatus            = "base-advanced-compatible"
	baseAdvanceCompatibleLocalStatus       = "base-advanced-compatible-local"
	currentChangesBoundaryCompatibleStatus = "current-changes-boundary-compatible"
	currentChangesBoundaryCIStatus         = "not-required"
)

// BaseAdvanceCompatibility proves that a reviewed patch still applies
// unchanged after its base moved.
type BaseAdvanceCompatibility struct {
	Status                    string `json:"status"`
	Compatible                bool   `json:"compatible"`
	OriginalMergeBaseTree     string `json:"old_base_tree"`
	NewBaseTree               string `json:"new_base_tree"`
	OriginalPatchIdentity     string `json:"original_patch_identity"`
	DeliveredPatchIdentity    string `json:"delivered_patch_identity"`
	DeliveredPathsDigest      string `json:"delivered_paths_digest"`
	BaseAdvancePathsDigest    string `json:"base_advance_paths_digest"`
	PathsDisjoint             bool   `json:"paths_disjoint"`
	MergedResultTree          string `json:"merged_result_tree"`
	CIAttestationArtifactHash string `json:"ci_attestation_artifact_hash"`
	CIAttestationIssuer       string `json:"ci_attestation_issuer"`
	CIStatus                  string `json:"ci_status"`
}

// valid checks the common proof and then the CI rules of its status.
func (proof BaseAdvanceCompatibility) valid() bool {
	core := proof.Compatible &&
		validGitTree(proof.OriginalMergeBaseTree) && validGitTree(proof.NewBaseTree) && validGitTree(proof.MergedResultTree) &&
		validSHA256(proof.OriginalPatchIdentity) && proof.OriginalPatchIdentity == proof.DeliveredPatchIdentity &&
		validSHA256(proof.DeliveredPathsDigest) && validSHA256(proof.BaseAdvancePathsDigest) &&
		proof.PathsDisjoint
	if !core {
		return false
	}
	switch proof.Status {
	case baseAdvanceCompatibleStatus:
		return validSHA256(proof.CIAttestationArtifactHash) && strings.TrimSpace(proof.CIAttestationIssuer) != "" && proof.CIStatus == "success"
	case baseAdvanceCompatibleLocalStatus, currentChangesBoundaryCompatibleStatus:
		return proof.CIAttestationArtifactHash == "" && proof.CIAttestationIssuer == "" && proof.CIStatus == currentChangesBoundaryCIStatus
	}
	return false
}

// baseAdvanceStatusAllowedForGate reports which proof statuses each gate
// accepts.
func baseAdvanceStatusAllowedForGate(gate GateKind, status string) bool {
	switch gate {
	case GatePrePR:
		return status == baseAdvanceCompatibleStatus || status == baseAdvanceCompatibleLocalStatus || status == currentChangesBoundaryCompatibleStatus
	case GatePreCommit, GatePrePush:
		return status == baseAdvanceCompatibleLocalStatus
	}
	return false
}
