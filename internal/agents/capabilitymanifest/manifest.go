// Package capabilitymanifest holds the canonical, immutable description of
// what each supported agent integration can do, together with its stable
// serialized form and digests.
//
// The serialized form is the encoding/json output for the struct layout
// below: field order, field types and JSON tags are a wire format, and both
// digests depend on them.
package capabilitymanifest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// SchemaVersion names the manifest schema.
type SchemaVersion string

// SchemaV1 is the only manifest schema.
const SchemaV1 SchemaVersion = "lsh.agent-capability-manifest/v1"

// ContractID names a contract an agent may advertise.
type ContractID string

const (
	ContractWorkRoutingV1             ContractID = "lsh.work-routing/v1"
	ContractReviewTransportV1         ContractID = "lsh.review-transport/v1"
	ContractImmutableReviewExecutorV1 ContractID = "lsh.immutable-review-executor/v1"
)

// ContractExposure says whether a contract is offered to consumers.
type ContractExposure string

const (
	ContractExposureDormant    ContractExposure = "dormant"
	ContractExposureAdvertised ContractExposure = "advertised"
)

// SDDSelectionPolicy names the rule that selects the proposal workflow.
type SDDSelectionPolicy string

// SDDSelectionExplicitRequestOrAcceptedProposal is the only selection policy.
const SDDSelectionExplicitRequestOrAcceptedProposal SDDSelectionPolicy = "explicit_request_or_accepted_proposal"

// ErrUnsupportedAgent is matched by the error returned for an agent that has
// no canonical manifest.
var ErrUnsupportedAgent = errors.New("unsupported agent capability manifest")

// Domain texts that prefix the digest input, separated from the payload by
// one zero byte.
const (
	manifestDigestDomain = string(SchemaV1)
	routingDigestDomain  = "lsh.implementation-routing/v1"
	digestPrefix         = "sha256:"
)

// AgentCapabilityManifest is the complete, comparable description of one
// agent integration.
type AgentCapabilityManifest struct {
	SchemaVersion         SchemaVersion              `json:"schemaVersion"`
	AgentID               model.AgentID              `json:"agentId"`
	Features              AgentFeatureClaims         `json:"features"`
	ImplementationRouting ImplementationRoutingFacts `json:"implementationRouting"`
	Contracts             ContractClaims             `json:"contracts"`
}

// AgentFeatureClaims lists the integration features an adapter has.
type AgentFeatureClaims struct {
	OutputStyles  bool `json:"outputStyles"`
	SlashCommands bool `json:"slashCommands"`
	FileSubAgents bool `json:"fileSubAgents"`
	Skills        bool `json:"skills"`
	SystemPrompt  bool `json:"systemPrompt"`
	MCP           bool `json:"mcp"`
	Workflows     bool `json:"workflows"`
}

// ImplementationRoutingFacts are the shared facts of the orchestrator's
// delegation rules.
type ImplementationRoutingFacts struct {
	DirectInline    DirectInlineFacts    `json:"directInline"`
	DelegatedDirect DelegatedDirectFacts `json:"delegatedDirect"`
	SDD             SDDProposalFacts     `json:"sdd"`
}

// DirectInlineFacts bound the work the parent may do itself. The two
// understanding-file counters are retired: they decode and serialize when
// non-zero, but only zero is canonical.
type DirectInlineFacts struct {
	MinUnderstandingFiles                    uint8  `json:"minUnderstandingFiles,omitempty"`
	MaxUnderstandingFiles                    uint8  `json:"maxUnderstandingFiles,omitempty"`
	MaxEvidenceBatches                       uint8  `json:"maxEvidenceBatches"`
	MaxEvidenceCalls                         uint8  `json:"maxEvidenceCalls"`
	ApproxEvidenceTokens                     uint32 `json:"approxEvidenceTokens"`
	EvidenceMustUseBoundedRanges             bool   `json:"evidenceMustUseBoundedRanges"`
	MaxMechanicalWriteFiles                  uint8  `json:"maxMechanicalWriteFiles"`
	MechanicalWriteMustBeAlreadyUnderstood   bool   `json:"mechanicalWriteMustBeAlreadyUnderstood"`
	MechanicalWriteMustNotRequireResearch    bool   `json:"mechanicalWriteMustNotRequireResearch"`
	MechanicalWriteMustNotHaveOpenDesignWork bool   `json:"mechanicalWriteMustNotHaveOpenDesignWork"`
}

// DelegatedDirectFacts bound delegated work. The mapping counter is retired
// in the same way as the ones in DirectInlineFacts.
type DelegatedDirectFacts struct {
	MappingMinUnderstandingFiles   uint8  `json:"mappingMinUnderstandingFiles,omitempty"`
	ApproxSequentialLookupLimit    uint8  `json:"approxSequentialLookupLimit"`
	DelegateWhenLongSessionMapping bool   `json:"delegateWhenLongSessionMapping"`
	ApproxHandoffTokens            uint32 `json:"approxHandoffTokens"`
	MaxParentSpotChecks            uint8  `json:"maxParentSpotChecks"`
	ApproxParentContextTokens      uint32 `json:"approxParentContextTokens"`
	ContextBackstopIsAdvisory      bool   `json:"contextBackstopIsAdvisory"`
	WriterMinNonTrivialFiles       uint8  `json:"writerMinNonTrivialFiles"`
	DelegateWhenReadPreparesWrite  bool   `json:"delegateWhenReadPreparesWrite"`
	DelegateWhenBroadResearch      bool   `json:"delegateWhenBroadResearch"`
}

// SDDProposalFacts describe when the proposal workflow is offered.
type SDDProposalFacts struct {
	ProposeWhenSubstantialOrAmbiguous     bool               `json:"proposeWhenSubstantialOrAmbiguous"`
	DurableArtifactsMustReduceUncertainty bool               `json:"durableArtifactsMustReduceUncertainty"`
	SelectionPolicy                       SDDSelectionPolicy `json:"selectionPolicy"`
}

// ContractClaims holds one claim per known contract.
type ContractClaims struct {
	WorkRoutingV1             ContractClaim `json:"workRoutingV1"`
	ReviewTransportV1         ContractClaim `json:"reviewTransportV1"`
	ImmutableReviewExecutorV1 ContractClaim `json:"immutableReviewExecutorV1"`
}

// ContractClaim is one contract and how it is exposed.
type ContractClaim struct {
	ID       ContractID       `json:"id"`
	Exposure ContractExposure `json:"exposure"`
}

// agentProfile is the per-agent part of a manifest; everything else is shared.
type agentProfile struct {
	features AgentFeatureClaims
	// advertisesReview says whether the review transport and the immutable
	// review executor are advertised. Work routing is dormant for every agent.
	advertisesReview bool
}

// profileFor is the closed table of supported agents. An identifier that is
// not listed has no manifest: unknown agents fail closed.
func profileFor(agent model.AgentID) (agentProfile, bool) {
	switch agent {
	case model.AgentClaudeCode:
		return agentProfile{
			features: AgentFeatureClaims{
				OutputStyles:  true,
				SlashCommands: true,
				FileSubAgents: true,
				Skills:        true,
				SystemPrompt:  true,
				MCP:           true,
			},
			advertisesReview: true,
		}, true
	default:
		return agentProfile{}, false
	}
}

// ForAgent returns the canonical manifest for agent, or the zero manifest and
// an error matching ErrUnsupportedAgent.
func ForAgent(agent model.AgentID) (AgentCapabilityManifest, error) {
	profile, ok := profileFor(agent)
	if !ok {
		return AgentCapabilityManifest{}, fmt.Errorf("%w: %q", ErrUnsupportedAgent, agent)
	}
	review := ContractExposureDormant
	if profile.advertisesReview {
		review = ContractExposureAdvertised
	}
	return AgentCapabilityManifest{
		SchemaVersion:         SchemaV1,
		AgentID:               agent,
		Features:              profile.features,
		ImplementationRouting: CanonicalImplementationRouting(),
		Contracts: ContractClaims{
			WorkRoutingV1:             ContractClaim{ID: ContractWorkRoutingV1, Exposure: ContractExposureDormant},
			ReviewTransportV1:         ContractClaim{ID: ContractReviewTransportV1, Exposure: review},
			ImmutableReviewExecutorV1: ContractClaim{ID: ContractImmutableReviewExecutorV1, Exposure: review},
		},
	}, nil
}

// MustForAgent is ForAgent for callers that know the agent is supported; it
// panics with the ForAgent error otherwise.
func MustForAgent(agent model.AgentID) AgentCapabilityManifest {
	manifest, err := ForAgent(agent)
	if err != nil {
		panic(err)
	}
	return manifest
}

// CanonicalImplementationRouting returns the routing facts shared by every
// agent. The numbers mirror the installed orchestrator guidance.
func CanonicalImplementationRouting() ImplementationRoutingFacts {
	return ImplementationRoutingFacts{
		DirectInline: DirectInlineFacts{
			MaxEvidenceBatches:                       1,
			MaxEvidenceCalls:                         3,
			ApproxEvidenceTokens:                     10000,
			EvidenceMustUseBoundedRanges:             true,
			MaxMechanicalWriteFiles:                  1,
			MechanicalWriteMustBeAlreadyUnderstood:   true,
			MechanicalWriteMustNotRequireResearch:    true,
			MechanicalWriteMustNotHaveOpenDesignWork: true,
		},
		DelegatedDirect: DelegatedDirectFacts{
			ApproxSequentialLookupLimit:    3,
			DelegateWhenLongSessionMapping: true,
			ApproxHandoffTokens:            2000,
			MaxParentSpotChecks:            1,
			ApproxParentContextTokens:      150000,
			ContextBackstopIsAdvisory:      true,
			WriterMinNonTrivialFiles:       2,
			DelegateWhenReadPreparesWrite:  true,
			DelegateWhenBroadResearch:      true,
		},
		SDD: SDDProposalFacts{
			ProposeWhenSubstantialOrAmbiguous:     true,
			DurableArtifactsMustReduceUncertainty: true,
			SelectionPolicy:                       SDDSelectionExplicitRequestOrAcceptedProposal,
		},
	}
}

// Validate reports whether m is exactly the canonical manifest of its agent.
// A difference in either direction is rejected.
func (m AgentCapabilityManifest) Validate() error {
	canonical, err := ForAgent(m.AgentID)
	if err != nil {
		return err
	}
	if m != canonical {
		return fmt.Errorf("agent capability manifest for %q is not canonical", m.AgentID)
	}
	return nil
}

// Advertises answers from the receiver's own claims, without validating it:
// the slot for contract must carry that identifier and be advertised.
func (m AgentCapabilityManifest) Advertises(contract ContractID) bool {
	var claim ContractClaim
	switch contract {
	case ContractWorkRoutingV1:
		claim = m.Contracts.WorkRoutingV1
	case ContractReviewTransportV1:
		claim = m.Contracts.ReviewTransportV1
	case ContractImmutableReviewExecutorV1:
		claim = m.Contracts.ImmutableReviewExecutorV1
	default:
		return false
	}
	return claim.ID == contract && claim.Exposure == ContractExposureAdvertised
}

// CanonicalJSON returns the compact serialized form of a canonical manifest.
func (m AgentCapabilityManifest) CanonicalJSON() ([]byte, error) {
	if err := m.Validate(); err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(m)
	if err != nil {
		return nil, fmt.Errorf("marshal agent capability manifest: %w", err)
	}
	return encoded, nil
}

// Digest returns the domain-separated SHA-256 of the canonical form.
func (m AgentCapabilityManifest) Digest() (string, error) {
	payload, err := m.CanonicalJSON()
	if err != nil {
		return "", err
	}
	return domainDigest(manifestDigestDomain, payload), nil
}

// RoutingDigest returns the domain-separated SHA-256 of the routing facts of
// a canonical manifest.
func (m AgentCapabilityManifest) RoutingDigest() (string, error) {
	if err := m.Validate(); err != nil {
		return "", err
	}
	payload, err := json.Marshal(m.ImplementationRouting)
	if err != nil {
		return "", fmt.Errorf("marshal implementation routing facts: %w", err)
	}
	return domainDigest(routingDigestDomain, payload), nil
}

// domainDigest hashes domain, one zero byte, then payload.
func domainDigest(domain string, payload []byte) string {
	hash := sha256.New()
	hash.Write([]byte(domain))
	hash.Write([]byte{0})
	hash.Write(payload)
	return digestPrefix + hex.EncodeToString(hash.Sum(nil))
}
