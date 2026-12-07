package cli

import (
	"fmt"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/capabilitymanifest"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

const reviewTransportCapabilityUnsupportedCode = "review_transport_capability_unsupported"

// reviewTransportCapabilityUnsupportedReason classifies a START refused
// because the runtime does not advertise review transport.
var reviewTransportCapabilityUnsupportedReason = reviewPreflightReason{
	Code:       reviewTransportCapabilityUnsupportedCode,
	Message:    "The active runtime does not advertise review transport capability; to keep working without receipt review here, run `lsh review mode disable --scope clone --cwd <repo>`.",
	NextAction: r4NextStop,
}

// reviewTransportCapabilityForAgent resolves a runtime's compiled capability
// manifest; tests replace it.
var reviewTransportCapabilityForAgent = capabilitymanifest.ForAgent

// authorizeReviewTransportCapability is the START admission gate: a named
// runtime must have a canonical manifest that advertises review transport.
func authorizeReviewTransportCapability(agent string) error {
	runtimeID := strings.TrimSpace(agent)
	if runtimeID == "" {
		return nil
	}
	manifest, err := reviewTransportCapabilityForAgent(model.AgentID(runtimeID))
	if err != nil {
		return fmt.Errorf("unrecognised review runtime capability claim for %q: %w%s", runtimeID, err, reviewTransportRefusalExitGuidance())
	}
	if !manifest.Advertises(capabilitymanifest.ContractReviewTransportV1) {
		// refusal:by-design world-action: a runtime only gains review transport through its compiled manifest, which is a code change
		return fmt.Errorf("runtime %q does not advertise review transport capability%s", runtimeID, reviewTransportRefusalExitGuidance())
	}
	if err := manifest.Validate(); err != nil {
		return fmt.Errorf("review transport capability manifest for %q is invalid: %w%s", runtimeID, err, reviewTransportRefusalExitGuidance())
	}
	return nil
}
