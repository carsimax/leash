package agents

import (
	"errors"
	"fmt"
	"slices"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// registration is an adapter with the manifest that was validated when it
// was registered.
type registration struct {
	adapter  Adapter
	manifest AgentCapabilityManifest
}

// Registry holds one adapter and one validated capability manifest per
// agent. It is not safe for concurrent mutation: build it once, then read.
type Registry struct {
	entries map[model.AgentID]registration
}

// NewRegistry returns a registry holding adapters, registered in order. The
// first registration failure is returned unchanged with a nil registry.
func NewRegistry(adapters ...Adapter) (*Registry, error) {
	registry := &Registry{entries: make(map[model.AgentID]registration, len(adapters))}
	for _, adapter := range adapters {
		if err := registry.Register(adapter); err != nil {
			return nil, err
		}
	}
	return registry, nil
}

// Register stores adapter under its agent identifier after validating its
// capability manifest. A failed registration changes nothing; a duplicate is
// reported before the manifest is looked at.
func (r *Registry) Register(adapter Adapter) error {
	if adapter == nil {
		return errors.New("adapter is nil")
	}
	agent := adapter.Agent()
	if _, exists := r.entries[agent]; exists {
		return fmt.Errorf("%w: %s", ErrDuplicateAdapter, agent)
	}
	manifest, err := ResolveCapabilityManifest(adapter)
	if err != nil {
		return fmt.Errorf("register adapter %q: %w", agent, err)
	}
	if r.entries == nil {
		r.entries = make(map[model.AgentID]registration)
	}
	r.entries[agent] = registration{adapter: adapter, manifest: manifest}
	return nil
}

// Get returns the adapter registered for agent.
func (r *Registry) Get(agent model.AgentID) (Adapter, bool) {
	entry, ok := r.entries[agent]
	if !ok {
		return nil, false
	}
	return entry.adapter, true
}

// CapabilityManifest returns the manifest validated when agent's adapter was
// registered.
func (r *Registry) CapabilityManifest(agent model.AgentID) (AgentCapabilityManifest, bool) {
	entry, ok := r.entries[agent]
	if !ok {
		return AgentCapabilityManifest{}, false
	}
	return entry.manifest, true
}

// SupportedAgents returns a new slice of the registered identifiers in
// ascending order.
func (r *Registry) SupportedAgents() []model.AgentID {
	ids := make([]model.AgentID, 0, len(r.entries))
	for id := range r.entries {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}
