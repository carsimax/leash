package cli

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewerprovider"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
)

// reviewProviderAdapter resolves a compiled runtime only after the role's
// canonical contract has declared the shared transport capability. Execution
// can therefore never bypass the role registry that owns the schema, budget,
// prompt, and immutable storage binding.
func reviewProviderAdapter(role string, agent model.AgentID, lens ...string) (reviewerprovider.Adapter, error) {
	contract, err := reviewProviderRoleContractFor(role)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(contract.RequiredCapabilities, reviewProviderTransportCapability) {
		return nil, fmt.Errorf("reviewer provider role %q does not permit the compiled transport", contract.Role) // refusal:by-design world-action: a role must explicitly opt in to the compiled provider transport
	}
	adapter, err := reviewProviderAdapterFor(contract, agent)
	if err != nil {
		return nil, err
	}
	if agent != model.AgentClaudeCode {
		return adapter, nil
	}
	key := ""
	switch role {
	case reviewProviderRoleLens:
		if len(lens) == 1 {
			key = strings.TrimPrefix(lens[0], "review-")
			switch key {
			case "risk", "readability", "reliability", "resilience":
			default:
				key = ""
			}
		}
	case reviewProviderRoleRefuter:
		key = "refuter"
	case reviewProviderRoleTargetedValidator:
		key = "validator"
	}
	if claude, ok := adapter.(*reviewerprovider.ClaudeAdapter); ok {
		assignment := savedClaudeReviewAssignment(key)
		claude.Model = assignment.Model
		claude.Effort = assignment.Effort
	}
	return adapter, nil
}

// savedClaudeReviewAssignment resolves a review role for the claude -p reviewers
// (no review agent files exist): a valid phase assignment, then the legacy model-only value
// (default effort), then the built-in role default. An unreadable state uses
// the role default, so a reviewer never runs without --model (upstream #6085).
func savedClaudeReviewAssignment(role string) model.ClaudePhaseAssignment {
	if role == "" {
		return model.ClaudePhaseAssignment{}
	}
	var installed state.InstallState
	if home, err := os.UserHomeDir(); err == nil {
		installed, _ = state.Read(home)
	}
	legacy := make(map[string]model.ClaudeModelAlias, len(installed.ClaudeModelAssignments))
	for key, alias := range installed.ClaudeModelAssignments {
		legacy[key] = model.ClaudeModelAlias(alias)
	}
	phases := make(map[string]model.ClaudePhaseAssignment, len(installed.ClaudePhaseAssignments))
	for key, assignment := range installed.ClaudePhaseAssignments {
		phases[key] = model.ClaudePhaseAssignment{Model: model.ClaudeModelAlias(assignment.Model), Effort: model.ClaudeEffort(assignment.Effort)}
	}
	return model.ResolveClaudeAssignment(legacy, phases, role)
}

var reviewProviderAdapterFor = func(contract reviewerprovider.Contract, agent model.AgentID) (reviewerprovider.Adapter, error) {
	if !slices.Contains(contract.RequiredCapabilities, reviewerprovider.TransportCapability) {
		return nil, fmt.Errorf("reviewer provider role %q does not permit the compiled transport", contract.Role) // refusal:by-design world-action: a role must explicitly opt in to the compiled provider transport
	}
	switch agent {
	case model.AgentClaudeCode:
		return reviewerprovider.NewClaudeAdapter(), nil
	default:
		return nil, fmt.Errorf("reviewer provider runtime %q has no registered adapter", agent) // refusal:by-design world-action: immutable reviewer execution requires a compiled adapter binding
	}
}

// reviewProviderCaptureRuntime reads the one canonical answer rather than
// restating it. The installed orchestrator contract renders from the same
// predicate, so the transport this dispatcher will execute and the transport
// the contract tells a parent to use can never describe different runtimes
// (issue #3825).
func reviewProviderCaptureRuntime(agent model.AgentID) bool {
	return reviewerprovider.CapturesInProcess(agent)
}
