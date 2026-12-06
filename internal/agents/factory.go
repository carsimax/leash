package agents

import (
	"fmt"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// adapterBuilders is the closed set of agents that have an adapter. The
// identifier must match exactly.
var adapterBuilders = map[model.AgentID]func() Adapter{
	model.AgentClaudeCode: func() Adapter { return claude.NewAdapter() },
}

// defaultAgentIDs lists the agents NewDefaultRegistry builds, in order.
var defaultAgentIDs = []model.AgentID{
	model.AgentClaudeCode,
}

// hasAdapter reports whether NewAdapter accepts agent, without building one.
func hasAdapter(agent model.AgentID) bool {
	_, ok := adapterBuilders[agent]
	return ok
}

// NewAdapter returns a new adapter for agent, or a nil adapter and an
// AgentNotSupportedError.
func NewAdapter(agent model.AgentID) (Adapter, error) {
	build, ok := adapterBuilders[agent]
	if !ok {
		return nil, AgentNotSupportedError{Agent: agent}
	}
	return build(), nil
}

// NewDefaultRegistry returns a new registry holding one adapter per default
// agent.
func NewDefaultRegistry() (*Registry, error) {
	adapters := make([]Adapter, 0, len(defaultAgentIDs))
	for _, agent := range defaultAgentIDs {
		adapter, err := NewAdapter(agent)
		if err != nil {
			return nil, fmt.Errorf("create %s adapter: %w", agent, err)
		}
		adapters = append(adapters, adapter)
	}
	registry, err := NewRegistry(adapters...)
	if err != nil {
		return nil, fmt.Errorf("create registry: %w", err)
	}
	return registry, nil
}
