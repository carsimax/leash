package planner

import (
	"fmt"
	"slices"

	"github.com/gentleman-programming/gentle-ai/v5/internal/catalog"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

// Resolver turns a selection into an install plan.
type Resolver interface {
	Resolve(selection model.Selection) (ResolvedPlan, error)
}

// ResolvedPlan is the outcome of resolving a selection.
type ResolvedPlan struct {
	Agents            []model.AgentID
	UnsupportedAgents []model.AgentID
	OrderedComponents []model.ComponentID
	AddedDependencies []model.ComponentID
	PlatformDecision  PlatformDecision
}

// PlatformDecision says whether the detected platform can be installed on.
type PlatformDecision struct {
	OS        string
	Supported bool
}

// PlatformDecisionFromProfile copies the fields of profile a plan needs.
func PlatformDecisionFromProfile(profile system.PlatformProfile) PlatformDecision {
	return PlatformDecision{OS: profile.OS, Supported: profile.Supported}
}

// NewResolver returns a stateless resolver bound to graph.
func NewResolver(graph Graph) Resolver {
	return graphResolver{graph: graph}
}

type graphResolver struct {
	graph Graph
}

// Resolve adds the transitive requirements of the selected components,
// orders the result and partitions the selected agents. PlatformDecision is
// left for the caller.
func (r graphResolver) Resolve(selection model.Selection) (ResolvedPlan, error) {
	selected := make(map[model.ComponentID]bool, len(selection.Components))
	closure := make(map[model.ComponentID][]model.ComponentID, len(selection.Components))
	for _, component := range selection.Components {
		if !r.graph.Has(component) {
			return ResolvedPlan{}, fmt.Errorf("unknown component %q", component)
		}
		selected[component] = true
		if err := r.collect(component, closure); err != nil {
			return ResolvedPlan{}, err
		}
	}

	sorted, err := TopologicalSort(closure)
	if err != nil {
		return ResolvedPlan{}, err
	}

	plan := ResolvedPlan{OrderedComponents: softOrder(sorted, closure)}
	for _, component := range plan.OrderedComponents {
		if !selected[component] {
			plan.AddedDependencies = append(plan.AddedDependencies, component)
		}
	}
	for _, agent := range selection.Agents {
		if catalog.IsSupportedAgent(agent) {
			plan.Agents = append(plan.Agents, agent)
		} else {
			plan.UnsupportedAgents = append(plan.UnsupportedAgents, agent)
		}
	}
	return plan, nil
}

// collect records component and, depth-first, everything it requires.
// component itself must be known to the graph.
func (r graphResolver) collect(component model.ComponentID, closure map[model.ComponentID][]model.ComponentID) error {
	if _, seen := closure[component]; seen {
		return nil
	}
	requires := r.graph.DependenciesOf(component)
	closure[component] = requires
	for _, required := range requires {
		if !r.graph.Has(required) {
			return fmt.Errorf("component %q depends on unknown dependency %q", component, required)
		}
		if err := r.collect(required, closure); err != nil {
			return err
		}
	}
	return nil
}

// softOrder applies the built-in soft pairs one at a time. A pair is skipped
// only when its move would place the moved component before one of its own
// requirements; the move shifts nothing else earlier, so that is the only
// hard dependency it can break.
func softOrder(ordered []model.ComponentID, requirements map[model.ComponentID][]model.ComponentID) []model.ComponentID {
	result := ordered
	for _, pair := range SoftOrderingConstraints() {
		moved := applySoftOrdering(result, [][2]model.ComponentID{pair})
		at := slices.Index(moved, pair[0])
		broken := slices.ContainsFunc(requirements[pair[0]], func(required model.ComponentID) bool {
			return slices.Index(moved, required) > at
		})
		if !broken {
			result = moved
		}
	}
	return result
}

// ComponentAction says why a component is part of a plan.
type ComponentAction struct {
	ID     model.ComponentID
	Action string
}

const (
	actionSelected       = "selected"
	actionAutoDependency = "auto-dependency"
)

// ReviewPayload is the plan summary shown before installing.
type ReviewPayload struct {
	Agents            []model.AgentID
	UnsupportedAgents []model.AgentID
	Persona           model.PersonaID
	Preset            model.PresetID
	Components        []ComponentAction
	AddedDependencies []model.ComponentID
	PlatformDecision  PlatformDecision
	Skills            []model.SkillID
	StrictTDD         bool
	HasSDD            bool
}

// BuildReviewPayload maps a selection and its resolved plan to the review
// summary without validating either.
func BuildReviewPayload(selection model.Selection, resolved ResolvedPlan) ReviewPayload {
	components := make([]ComponentAction, len(resolved.OrderedComponents))
	for i, id := range resolved.OrderedComponents {
		action := actionSelected
		if slices.Contains(resolved.AddedDependencies, id) {
			action = actionAutoDependency
		}
		components[i] = ComponentAction{ID: id, Action: action}
	}

	return ReviewPayload{
		Agents:            resolved.Agents,
		UnsupportedAgents: resolved.UnsupportedAgents,
		Persona:           selection.Persona,
		Preset:            selection.Preset,
		Components:        components,
		AddedDependencies: resolved.AddedDependencies,
		PlatformDecision:  resolved.PlatformDecision,
		Skills:            selection.Skills,
		StrictTDD:         selection.StrictTDD,
		HasSDD:            slices.Contains(resolved.OrderedComponents, model.ComponentSDD),
	}
}
