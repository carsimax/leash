package reviewtransaction

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// ReceiptSchema names the published v1 receipt record.
const ReceiptSchema = "lsh.review-receipt/v1"

// TerminalState is the final state a receipt records.
type TerminalState string

const (
	TerminalApproved  TerminalState = "approved"
	TerminalEscalated TerminalState = "escalated"
)

// PublicationState describes a release publication boundary.
type PublicationState string

const PublicationStateSealed PublicationState = "sealed"

// EvidenceFreshnessState describes release evidence freshness.
type EvidenceFreshnessState string

const EvidenceFreshnessCurrent EvidenceFreshnessState = "current"

// GateResult is a gate verdict.
type GateResult string

const (
	GateAllow        GateResult = "allow"
	GateScopeChanged GateResult = "scope-changed"
	GateInvalidated  GateResult = "invalidated"
	GateEscalated    GateResult = "escalated"
)

// GateKind names the delivery step a gate guards.
type GateKind string

const (
	GatePostApply GateKind = "post-apply"
	GatePreCommit GateKind = "pre-commit"
	GatePrePush   GateKind = "pre-push"
	GatePrePR     GateKind = "pre-pr"
	GateRelease   GateKind = "release"
)

// ExternalEvidenceDisposition records how outside evidence affects a gate.
type ExternalEvidenceDisposition string

const (
	ExternalEvidenceNone         ExternalEvidenceDisposition = ""
	ExternalEvidenceInvalidating ExternalEvidenceDisposition = "invalidating"
	ExternalEvidenceEscalating   ExternalEvidenceDisposition = "escalating"
)

// RecoveryScopeCommittedBaseDiff is the recovery scope of a committed base
// diff.
const RecoveryScopeCommittedBaseDiff = "committed-base-diff"

// gitTreePattern matches a SHA-1 or SHA-256 object name in lowercase hex.
var gitTreePattern = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)

// EmptyFixDeltaHash is the plain digest of zero bytes.
var EmptyFixDeltaHash = txPlainDigest(nil)

// Receipt is the published v1 receipt shape.
type Receipt struct {
	Schema             string           `json:"schema"`
	LineageID          string           `json:"lineage_id"`
	Mode               Mode             `json:"mode"`
	Generation         int              `json:"generation"`
	BaseTree           string           `json:"base_tree"`
	InitialReviewTree  string           `json:"initial_review_tree"`
	FinalCandidateTree string           `json:"final_candidate_tree"`
	PathsDigest        string           `json:"paths_digest"`
	FixDeltaHash       string           `json:"fix_delta_hash"`
	PolicyHash         string           `json:"policy_hash"`
	LedgerHash         string           `json:"ledger_hash"`
	EvidenceHash       string           `json:"evidence_hash"`
	Release            *ReleaseEvidence `json:"release,omitempty"`
	Counters           Counters         `json:"counters"`
	RiskLevel          RiskLevel        `json:"risk_level,omitempty"`
	SelectedLenses     []string         `json:"selected_lenses,omitempty"`
	LensResults        []LensResult     `json:"lens_results,omitempty"`
	TerminalState      TerminalState    `json:"terminal_state"`
}

// ReleaseEvidence binds a release to its sealed and current evidence.
type ReleaseEvidence struct {
	ReleaseTree             string                 `json:"release_tree"`
	ConfigurationHash       string                 `json:"configuration_hash"`
	GeneratedArtifactHash   string                 `json:"generated_artifact_hash"`
	ProvenanceHash          string                 `json:"provenance_hash"`
	PublicationBoundaryHash string                 `json:"publication_boundary_hash"`
	PublicationState        PublicationState       `json:"publication_state"`
	EvidenceFreshnessHash   string                 `json:"evidence_freshness_hash"`
	EvidenceFreshnessState  EvidenceFreshnessState `json:"evidence_freshness_state"`
}

// GateContext is the evidence a gate decision was made on. Its encoding and
// ParseGateContext together form an on-disk round trip.
type GateContext struct {
	Gate                  GateKind                     `json:"gate"`
	LineageID             string                       `json:"lineage_id"`
	Generation            int                          `json:"generation"`
	StoreRevision         string                       `json:"store_revision,omitempty"`
	GenesisRevision       string                       `json:"genesis_revision,omitempty"`
	ChainIdentity         string                       `json:"chain_identity,omitempty"`
	BundleDigest          string                       `json:"bundle_digest,omitempty"`
	BaseTree              string                       `json:"base_tree"`
	CandidateTree         string                       `json:"candidate_tree"`
	PathsDigest           string                       `json:"paths_digest"`
	FixDeltaHash          string                       `json:"fix_delta_hash"`
	PolicyHash            string                       `json:"policy_hash"`
	LedgerHash            string                       `json:"ledger_hash"`
	EvidenceHash          string                       `json:"evidence_hash"`
	BaseRelationshipValid bool                         `json:"base_relationship_valid"`
	ExternalEvidence      ExternalEvidenceDisposition  `json:"external_evidence,omitempty"`
	ReceiptBaseTree       string                       `json:"receipt_base_tree,omitempty"`
	BaseAdvance           *BaseAdvanceCompatibility    `json:"base_advanced_compatible,omitempty"`
	Release               *ReleaseEvidence             `json:"release,omitempty"`
	PrePRBoundary         *PrePRBoundarySelection      `json:"pre_pr_boundary,omitempty"`
	Denial                *GateDenial                  `json:"denial,omitempty"`
	ScopeChange           *GateScopeChangeDiagnostics  `json:"scope_change,omitempty"`
	BaseMismatch          *GateBaseMismatchDiagnostics `json:"base_mismatch,omitempty"`
}

// GateBaseMismatchDiagnostics names the base the gate required and the one
// it found.
type GateBaseMismatchDiagnostics struct {
	Expected string `json:"expected"`
	Actual   string `json:"actual"`
}

// GateDenial names the stage and reason code of a denied gate.
type GateDenial struct {
	Stage string `json:"stage"`
	Code  string `json:"code"`
}

// GateTargetEvidence is one side of a scope-change comparison.
type GateTargetEvidence struct {
	BaseTree      string   `json:"base_tree"`
	CandidateTree string   `json:"candidate_tree"`
	PathsDigest   string   `json:"paths_digest"`
	Paths         []string `json:"paths"`
}

// GateScopeChangeDiagnostics explains a scope change and how to recover.
type GateScopeChangeDiagnostics struct {
	Expected               GateTargetEvidence `json:"expected"`
	Actual                 GateTargetEvidence `json:"actual"`
	DifferingPaths         []string           `json:"differing_paths"`
	DifferingPathCount     int                `json:"differing_path_count"`
	DifferingPathsDigest   string             `json:"differing_paths_digest"`
	PredecessorLineageID   string             `json:"predecessor_lineage_id"`
	PredecessorRevision    string             `json:"predecessor_revision"`
	RecoveryOperation      string             `json:"recovery_operation"`
	RecoveryRequiredInputs []string           `json:"recovery_required_inputs"`
	RecoveryScope          string             `json:"recovery_scope,omitempty"`
	RecoveryBaseRef        string             `json:"recovery_base_ref,omitempty"`
	RecoveryDerivedInputs  []string           `json:"recovery_derived_inputs,omitempty"`
}

// RecoverySelfDerivedInputs lists the recovery inputs the operator supplies
// directly for a predecessor in the given state, or nil when none apply.
func RecoverySelfDerivedInputs(predecessor State) []string {
	switch predecessor {
	case StateInvalidated, StateCorrectionRequired, StateApproved, StateEscalated:
		return []string{"reason", "actor"}
	}
	return nil
}

// FixDeltaHashForSnapshot digests the parts of a snapshot that identify a
// fix delta under the lsh.fix-delta/v1 domain.
func FixDeltaHashForSnapshot(snapshot Snapshot) string {
	digest := sha256.New()
	digest.Write([]byte("lsh.fix-delta/v1\x00"))
	for _, value := range []string{snapshot.BaseTree, snapshot.CandidateTree, snapshot.PathsDigest, snapshot.IntendedUntrackedProof} {
		writeLengthPrefixed(digest, []byte(value))
	}
	for _, id := range snapshot.LedgerIDs {
		writeLengthPrefixed(digest, []byte(id))
	}
	return "sha256:" + hex.EncodeToString(digest.Sum(nil))
}

// validSHA256 accepts "sha256:" followed by exactly 64 lowercase hex digits.
func validSHA256(value string) bool {
	const prefix = "sha256:"
	if !strings.HasPrefix(value, prefix) || len(value) != len(prefix)+64 || value != strings.ToLower(value) {
		return false
	}
	_, err := hex.DecodeString(value[len(prefix):])
	return err == nil
}

// validGitTree accepts a lowercase object name that is not all zeros.
func validGitTree(value string) bool {
	return gitTreePattern.MatchString(value) && strings.Trim(value, "0") != ""
}

func validateReleaseEvidence(release ReleaseEvidence) error {
	if !validGitTree(release.ReleaseTree) {
		return errors.New("release evidence requires an immutable release tree")
	}
	for _, hash := range []string{release.ConfigurationHash, release.GeneratedArtifactHash, release.ProvenanceHash, release.PublicationBoundaryHash, release.EvidenceFreshnessHash} {
		if !validSHA256(hash) {
			return errors.New("release evidence hashes must be lowercase SHA-256 identities")
		}
	}
	if release.PublicationState != PublicationStateSealed {
		return errors.New("release publication boundary must be sealed")
	}
	if release.EvidenceFreshnessState != EvidenceFreshnessCurrent {
		return errors.New("release evidence must be current")
	}
	return nil
}

// ParseGateContext strictly decodes one gate context and validates it. Any
// failure returns the zero context.
func ParseGateContext(payload []byte) (GateContext, error) {
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	var context GateContext
	if err := decoder.Decode(&context); err != nil {
		return GateContext{}, err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return GateContext{}, errors.New("multiple JSON values in review gate context")
	}
	if err := txValidateGateContext(context); err != nil {
		return GateContext{}, err
	}
	return context, nil
}

// txValidateGateContext applies the gate context rules in their fixed order.
func txValidateGateContext(context GateContext) error {
	if validateLineageID(context.LineageID) != nil || context.Generation < 1 || !validGitTree(context.BaseTree) || !validGitTree(context.CandidateTree) {
		return errors.New("gate context requires lineage, generation, base tree, and candidate tree")
	}
	for _, hash := range []string{
		context.StoreRevision, context.GenesisRevision, context.ChainIdentity, context.BundleDigest,
		context.PathsDigest, context.FixDeltaHash, context.PolicyHash, context.LedgerHash, context.EvidenceHash,
	} {
		if !validSHA256(hash) {
			return errors.New("gate context hashes must be lowercase SHA-256 identities")
		}
	}
	if context.Release != nil {
		if err := validateReleaseEvidence(*context.Release); err != nil {
			return err
		}
	}
	if advance := context.BaseAdvance; advance != nil && (!advance.valid() || !baseAdvanceStatusAllowedForGate(context.Gate, advance.Status)) {
		return errors.New("gate context contains invalid compatible base advance evidence")
	}
	if boundary := context.PrePRBoundary; boundary != nil && !txGateBoundaryAdmissible(context, *boundary) {
		return errors.New("gate context contains invalid pre-PR boundary evidence")
	}
	if denial := context.Denial; denial != nil && (strings.TrimSpace(denial.Stage) == "" || strings.TrimSpace(denial.Code) == "") {
		return errors.New("gate context denial requires stage and code")
	}
	if context.ReceiptBaseTree != "" && (!validGitTree(context.ReceiptBaseTree) || context.ReceiptBaseTree == context.BaseTree) {
		return errors.New("gate context reviewed base tree must be a distinct tree identity")
	}
	if mismatch := context.BaseMismatch; mismatch != nil {
		if context.Denial == nil || context.Denial.Code != "base-mismatch" || !validGitTree(mismatch.Expected) ||
			mismatch.Actual != context.BaseTree || mismatch.Expected == mismatch.Actual {
			return errors.New("gate context contains invalid base mismatch evidence")
		}
	}
	switch context.ExternalEvidence {
	case ExternalEvidenceNone, ExternalEvidenceInvalidating, ExternalEvidenceEscalating:
	default:
		return fmt.Errorf("invalid external evidence disposition %q", context.ExternalEvidence)
	}
	return nil
}

// txGateBoundaryAdmissible reports whether a recorded pre-PR boundary is
// acceptable. A boundary whose selection was denied as unavailable carries
// no commit and no merge base.
func txGateBoundaryAdmissible(context GateContext, boundary PrePRBoundarySelection) bool {
	if context.Gate != GatePrePR {
		return false
	}
	unavailable := boundary.Commit == "" && context.Denial != nil &&
		context.Denial.Stage == "boundary-selection" && context.Denial.Code == "unavailable"
	if unavailable {
		if boundary.MergeBase != "" {
			return false
		}
	} else if !validGitTree(boundary.Commit) || !validGitTree(boundary.MergeBase) {
		return false
	}
	if strings.TrimSpace(boundary.Selector) == "" {
		return false
	}
	return boundary.Source == PrePRBoundaryExplicit || boundary.Source == PrePRBoundaryPublicationDefault
}
