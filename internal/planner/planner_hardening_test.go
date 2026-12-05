package planner_test

import (
	"reflect"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/planner"
)

// A caller that writes into the returned pairs cannot alter later planning.
func TestHardeningSoftOrderingConstraintsAreNotShared(t *testing.T) {
	pairs := planner.SoftOrderingConstraints()
	pairs[0] = [2]model.ComponentID{"x", "y"}

	want := [][2]model.ComponentID{
		{model.ComponentPersona, model.ComponentEngram},
		{model.ComponentPersona, model.ComponentSDD},
	}
	if got := planner.SoftOrderingConstraints(); !reflect.DeepEqual(got, want) {
		t.Fatalf("SoftOrderingConstraints() = %v, want %v", got, want)
	}
}

// A soft pair never moves a component ahead of its own requirements.
func TestHardeningSoftOrderingKeepsHardDependencies(t *testing.T) {
	graph := planner.NewGraph(map[model.ComponentID][]model.ComponentID{
		model.ComponentPersona: {"base"},
		"base":                 {model.ComponentEngram},
		model.ComponentEngram:  nil,
	})

	plan, err := planner.NewResolver(graph).Resolve(model.Selection{Components: []model.ComponentID{model.ComponentPersona}})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	want := []model.ComponentID{model.ComponentEngram, "base", model.ComponentPersona}
	if !reflect.DeepEqual(plan.OrderedComponents, want) {
		t.Fatalf("OrderedComponents = %v, want %v", plan.OrderedComponents, want)
	}
}

// A soft pair still applies to a component with requirements when the move
// keeps it after all of them.
func TestHardeningSoftOrderingAppliesWhenRequirementsStayFirst(t *testing.T) {
	graph := planner.NewGraph(map[model.ComponentID][]model.ComponentID{
		model.ComponentPersona: {"base"},
		"base":                 nil,
		model.ComponentEngram:  nil,
	})

	plan, err := planner.NewResolver(graph).Resolve(model.Selection{
		Components: []model.ComponentID{model.ComponentPersona, model.ComponentEngram},
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	want := []model.ComponentID{"base", model.ComponentPersona, model.ComponentEngram}
	if !reflect.DeepEqual(plan.OrderedComponents, want) {
		t.Fatalf("OrderedComponents = %v, want %v", plan.OrderedComponents, want)
	}
}
