package reviewerprovider

import (
	"slices"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// ApprovedRuntimeContextBudget is the largest prompt, in bytes, a runtime is
// handed for one reviewer invocation.
const ApprovedRuntimeContextBudget = 200 << 10

// registeredRuntimes is the closed list of runtime identities the review
// boundary admits.
var registeredRuntimes = []string{string(model.AgentClaudeCode)}

// RuntimeContextBudget returns the context budget of a runtime. Every
// identity, registered or not, gets the approved budget, so an unknown
// runtime never receives more than a registered one.
func RuntimeContextBudget(model.AgentID) int {
	return ApprovedRuntimeContextBudget
}

// CapturesInProcess reports whether the capture command itself runs the
// reviewer for this runtime.
func CapturesInProcess(agent model.AgentID) bool {
	return agent == model.AgentClaudeCode
}

// RegisteredRuntimeIdentities returns a sorted copy of the registered
// runtime identities.
func RegisteredRuntimeIdentities() []string {
	identities := slices.Clone(registeredRuntimes)
	slices.Sort(identities)
	return identities
}

// RegisteredRuntime reports whether agent is a registered runtime identity,
// compared byte for byte.
func RegisteredRuntime(agent model.AgentID) bool {
	return slices.Contains(registeredRuntimes, string(agent))
}
