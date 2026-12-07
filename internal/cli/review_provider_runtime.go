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

// reviewProviderAdapterFor builds the compiled adapter of one runtime. Tests
// replace it so no real reviewer client ever runs.
var reviewProviderAdapterFor = func(contract reviewerprovider.Contract, agent model.AgentID) (reviewerprovider.Adapter, error) {
	if !reviewProviderCaptureRuntime(agent) {
		// refusal:by-design world-action: only a runtime compiled into this binary has an adapter; adding one is a code change
		return nil, fmt.Errorf("reviewer provider runtime %q has no registered adapter", agent)
	}
	return reviewerprovider.NewClaudeAdapter(), nil
}

// reviewProviderAdapter resolves the adapter of one role for agent. For the
// Claude runtime it applies the saved model and effort of the role, or of the
// lens named by the optional lens argument.
func reviewProviderAdapter(role string, agent model.AgentID, lens ...string) (reviewerprovider.Adapter, error) {
	contract, err := reviewProviderRoleContractFor(role)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(contract.RequiredCapabilities, reviewProviderTransportCapability) {
		// refusal:by-design world-action: a role contract without the compiled transport is a code defect, not an operator condition
		return nil, fmt.Errorf("provider role %q does not require the compiled transport capability", role)
	}
	adapter, err := reviewProviderAdapterFor(contract, agent)
	if err != nil {
		return nil, err
	}
	if claude, ok := adapter.(*reviewerprovider.ClaudeAdapter); ok {
		assignment := savedClaudeReviewAssignment(r6AssignmentKey(role, lens))
		claude.Model, claude.Effort = assignment.Model, assignment.Effort
	}
	return adapter, nil
}

// r6AssignmentKey names the saved assignment of a role: refuter, validator, or
// one of the four lens names without the review- prefix.
func r6AssignmentKey(role string, lens []string) string {
	switch role {
	case reviewProviderRoleRefuter:
		return "refuter"
	case reviewProviderRoleTargetedValidator:
		return "validator"
	}
	if len(lens) == 0 {
		return ""
	}
	name := strings.TrimPrefix(lens[0], "review-")
	if slices.Contains([]string{"risk", "readability", "reliability", "resilience"}, name) {
		return name
	}
	return ""
}

// savedClaudeReviewAssignment returns the model and effort saved for role in
// the install state, falling back to the built-in default of the role. An
// unreadable state counts as empty, and an empty role resolves nothing.
func savedClaudeReviewAssignment(role string) model.ClaudePhaseAssignment {
	if role == "" {
		return model.ClaudePhaseAssignment{}
	}
	var installed state.InstallState
	if home, err := os.UserHomeDir(); err == nil {
		if read, readErr := state.Read(home); readErr == nil {
			installed = read
		}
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

// reviewProviderCaptureRuntime reports whether the capture command itself runs
// the reviewer for agent.
func reviewProviderCaptureRuntime(agent model.AgentID) bool {
	return reviewerprovider.CapturesInProcess(agent)
}

// reviewProviderRefutesDeterministic reports whether deterministic findings
// reach the refuter on this runtime.
func reviewProviderRefutesDeterministic(runtime string) bool {
	return reviewProviderCaptureRuntime(model.AgentID(runtime))
}
