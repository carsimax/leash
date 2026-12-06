package agents

import (
	"fmt"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/capabilitymanifest"
)

// The manifest types and constants are re-exported so importers of this
// package do not need the capabilitymanifest import.
type (
	AgentCapabilityManifest    = capabilitymanifest.AgentCapabilityManifest
	AgentFeatureClaims         = capabilitymanifest.AgentFeatureClaims
	ImplementationRoutingFacts = capabilitymanifest.ImplementationRoutingFacts
	ContractID                 = capabilitymanifest.ContractID
	ContractExposure           = capabilitymanifest.ContractExposure
)

const (
	AgentCapabilityManifestV1         = capabilitymanifest.SchemaV1
	ContractWorkRoutingV1             = capabilitymanifest.ContractWorkRoutingV1
	ContractImmutableReviewExecutorV1 = capabilitymanifest.ContractImmutableReviewExecutorV1
	ContractExposureDormant           = capabilitymanifest.ContractExposureDormant
	ContractExposureAdvertised        = capabilitymanifest.ContractExposureAdvertised
)

// workflowProjector is detected structurally: any adapter with this method
// has its answer compared to the manifest's workflow claim.
type workflowProjector interface {
	SupportsWorkflows() bool
}

// ResolveCapabilityManifest returns adapter's manifest after proving that it
// is canonical and that the adapter's yes/no capability answers agree with
// it. On failure the manifest is the zero value and the error matches
// ErrCapabilityManifestUnavailable or ErrCapabilityManifestMismatch.
func ResolveCapabilityManifest(adapter Adapter) (AgentCapabilityManifest, error) {
	if adapter == nil {
		return AgentCapabilityManifest{}, ErrCapabilityManifestUnavailable
	}
	agent := adapter.Agent()
	provider, ok := adapter.(CapabilityManifestProvider)
	if !ok {
		return AgentCapabilityManifest{}, fmt.Errorf("%w: %q", ErrCapabilityManifestUnavailable, agent)
	}
	manifest := provider.CapabilityManifest()

	// The validation error is reported as text, not wrapped: callers match
	// the mismatch sentinel only.
	if err := manifest.Validate(); err != nil {
		return AgentCapabilityManifest{}, fmt.Errorf("%w for %q: %v", ErrCapabilityManifestMismatch, agent, err)
	}
	if manifest.AgentID != agent {
		return AgentCapabilityManifest{}, fmt.Errorf("%w: adapter %q returned manifest for %q", ErrCapabilityManifestMismatch, agent, manifest.AgentID)
	}

	features := manifest.Features
	projections := []struct {
		method string
		got    bool
		want   bool
	}{
		{"SupportsOutputStyles", adapter.SupportsOutputStyles(), features.OutputStyles},
		{"SupportsSlashCommands", adapter.SupportsSlashCommands(), features.SlashCommands},
		{"SupportsSubAgents", adapter.SupportsSubAgents(), features.FileSubAgents},
		{"SupportsSkills", adapter.SupportsSkills(), features.Skills},
		{"SupportsSystemPrompt", adapter.SupportsSystemPrompt(), features.SystemPrompt},
		{"SupportsMCP", adapter.SupportsMCP(), features.MCP},
	}
	for _, projection := range projections {
		if projection.got != projection.want {
			return AgentCapabilityManifest{}, projectionMismatch(adapter, projection.method, projection.got, projection.want)
		}
	}

	if projector, ok := adapter.(workflowProjector); ok {
		if got := projector.SupportsWorkflows(); got != features.Workflows {
			return AgentCapabilityManifest{}, projectionMismatch(adapter, "SupportsWorkflows", got, features.Workflows)
		}
	} else if features.Workflows {
		return AgentCapabilityManifest{}, fmt.Errorf("%w for %q: workflows claimed without a compatibility projection", ErrCapabilityManifestMismatch, agent)
	}
	return manifest, nil
}

// projectionMismatch is the error for an adapter answer that differs from
// the manifest field it projects.
func projectionMismatch(adapter Adapter, method string, got, want bool) error {
	return fmt.Errorf("%w for %q: %s=%t, manifest=%t", ErrCapabilityManifestMismatch, adapter.Agent(), method, got, want)
}
