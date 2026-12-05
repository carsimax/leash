// Package planner turns a selection of agents and components into an
// ordered install plan and the summary shown for review.
package planner

import (
	"errors"
	"fmt"
	"slices"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// ErrDependencyCycle is wrapped by the error TopologicalSort returns for a
// graph that cannot be ordered.
var ErrDependencyCycle = errors.New("dependency cycle detected")

// Graph maps each known component to the components it requires. The zero
// value is an empty graph.
type Graph struct {
	dependencies map[model.ComponentID][]model.ComponentID
}

// NewGraph snapshots dependencies; later changes to the argument do not
// reach the graph.
func NewGraph(dependencies map[model.ComponentID][]model.ComponentID) Graph {
	snapshot := make(map[model.ComponentID][]model.ComponentID, len(dependencies))
	for component, requires := range dependencies {
		snapshot[component] = slices.Clone(requires)
	}
	return Graph{dependencies: snapshot}
}

// Has reports whether component is a key of the graph. A component that is
// only named as a dependency is not known.
func (g Graph) Has(component model.ComponentID) bool {
	_, ok := g.dependencies[component]
	return ok
}

// DependenciesOf returns a copy of what component requires: nil for an
// unknown component, non-nil for a known one.
func (g Graph) DependenciesOf(component model.ComponentID) []model.ComponentID {
	requires, ok := g.dependencies[component]
	if !ok {
		return nil
	}
	return append([]model.ComponentID{}, requires...)
}

// MVPGraph returns the built-in component graph.
func MVPGraph() Graph {
	return NewGraph(map[model.ComponentID][]model.ComponentID{
		model.ComponentEngram:     nil,
		model.ComponentSDD:        {model.ComponentEngram},
		model.ComponentSkills:     nil,
		model.ComponentPersona:    nil,
		model.ComponentPermission: nil,
	})
}

// SoftOrderingConstraints returns (first, second) pairs: when both are in a
// plan, first is installed before second, and neither pulls the other in.
// Persona writes the base prompt file that engram and sdd append to.
func SoftOrderingConstraints() [][2]model.ComponentID {
	return [][2]model.ComponentID{
		{model.ComponentPersona, model.ComponentEngram},
		{model.ComponentPersona, model.ComponentSDD},
	}
}

// TopologicalSort orders every component named in dependencies (as a key or
// as a requirement) after all of its requirements. Among the components that
// are ready, the smallest ID goes first, so the result is deterministic.
func TopologicalSort(dependencies map[model.ComponentID][]model.ComponentID) ([]model.ComponentID, error) {
	// pending counts the distinct unplaced requirements of each node.
	pending := make(map[model.ComponentID]int, len(dependencies))
	dependents := make(map[model.ComponentID][]model.ComponentID, len(dependencies))
	for component, requires := range dependencies {
		pending[component] += 0
		for i, required := range requires {
			if slices.Contains(requires[:i], required) {
				continue
			}
			pending[component]++
			pending[required] += 0
			dependents[required] = append(dependents[required], component)
		}
	}

	// ready is kept sorted; its head is always the next component.
	ready := make([]model.ComponentID, 0, len(pending))
	for component, count := range pending {
		if count == 0 {
			ready = append(ready, component)
		}
	}
	slices.Sort(ready)

	ordered := make([]model.ComponentID, 0, len(pending))
	for len(ready) > 0 {
		next := ready[0]
		ready = ready[1:]
		ordered = append(ordered, next)
		for _, dependent := range dependents[next] {
			pending[dependent]--
			if pending[dependent] == 0 {
				at, _ := slices.BinarySearch(ready, dependent)
				ready = slices.Insert(ready, at, dependent)
			}
		}
	}

	if len(ordered) != len(pending) {
		return nil, fmt.Errorf("%w: unresolved graph", ErrDependencyCycle)
	}
	return ordered, nil
}

// applySoftOrdering returns a copy of ordered in which, for each (first,
// second) pair present in the wrong order, first is moved to just before
// second. It does not re-check hard dependencies.
func applySoftOrdering(ordered []model.ComponentID, pairs [][2]model.ComponentID) []model.ComponentID {
	result := slices.Clone(ordered)
	for _, pair := range pairs {
		first := slices.Index(result, pair[0])
		second := slices.Index(result, pair[1])
		if first < 0 || second < 0 || first < second {
			continue
		}
		// Shift second..first-1 one place right and drop first into the gap.
		copy(result[second+1:first+1], result[second:first])
		result[second] = pair[0]
	}
	return result
}
