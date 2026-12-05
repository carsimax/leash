package planner_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/planner"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

type ids = []model.ComponentID

type depMap = map[model.ComponentID][]model.ComponentID

func TestContractGraphLookup(t *testing.T) {
	source := depMap{"a": {"b", "c"}, "b": nil, "c": {}}
	graph := planner.NewGraph(source)

	// The graph is a snapshot: later changes to the source are not visible.
	source["a"][0] = "changed"
	source["new"] = nil

	tests := []struct {
		id      model.ComponentID
		wantHas bool
		want    ids
	}{
		{"a", true, ids{"b", "c"}},
		{"b", true, ids{}},
		{"c", true, ids{}},
		{"new", false, nil},
		{"changed", false, nil},
		{"", false, nil},
	}
	for _, tt := range tests {
		if got := graph.Has(tt.id); got != tt.wantHas {
			t.Errorf("Has(%q) = %v, want %v", tt.id, got, tt.wantHas)
		}
		if got := graph.DependenciesOf(tt.id); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("DependenciesOf(%q) = %#v, want %#v", tt.id, got, tt.want)
		}
	}

	// The returned list is a copy: changing it does not change the graph.
	got := graph.DependenciesOf("a")
	got[0] = "mutated"
	if again := graph.DependenciesOf("a"); !reflect.DeepEqual(again, ids{"b", "c"}) {
		t.Fatalf("DependenciesOf leaked internal storage: %v", again)
	}
}

func TestContractZeroAndNilGraph(t *testing.T) {
	for name, graph := range map[string]planner.Graph{"zero": {}, "nil map": planner.NewGraph(nil)} {
		if graph.Has(model.ComponentEngram) || graph.DependenciesOf(model.ComponentEngram) != nil {
			t.Errorf("%s graph must know nothing", name)
		}
	}
}

func TestContractMVPGraphContents(t *testing.T) {
	graph := planner.MVPGraph()
	tests := []struct {
		id      model.ComponentID
		wantHas bool
		want    ids
	}{
		{model.ComponentEngram, true, ids{}},
		{model.ComponentSDD, true, ids{model.ComponentEngram}},
		{model.ComponentSkills, true, ids{}},
		{model.ComponentPersona, true, ids{}},
		{model.ComponentPermission, true, ids{}},
		{model.ComponentGGA, false, nil},
		{model.ComponentContext7, false, nil},
	}
	for _, tt := range tests {
		if got := graph.Has(tt.id); got != tt.wantHas {
			t.Errorf("Has(%q) = %v, want %v", tt.id, got, tt.wantHas)
		}
		if got := graph.DependenciesOf(tt.id); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("DependenciesOf(%q) = %#v, want %#v", tt.id, got, tt.want)
		}
	}
}

func TestContractSoftOrderingConstraints(t *testing.T) {
	want := [][2]model.ComponentID{
		{model.ComponentPersona, model.ComponentEngram},
		{model.ComponentPersona, model.ComponentSDD},
	}
	if got := planner.SoftOrderingConstraints(); !reflect.DeepEqual(got, want) {
		t.Fatalf("SoftOrderingConstraints() = %v, want %v", got, want)
	}
}

func TestContractTopologicalSort(t *testing.T) {
	tests := []struct {
		name string
		deps depMap
		want ids
	}{
		{"nil map", nil, ids{}},
		{"empty map", depMap{}, ids{}},
		{"independent nodes sort by name", depMap{"c": nil, "a": nil, "b": nil}, ids{"a", "b", "c"}},
		{"dependency that is not a key is still a node", depMap{"b": {"a"}}, ids{"a", "b"}},
		{"chain against name order", depMap{"a": {"b"}, "b": {"c"}}, ids{"c", "b", "a"}},
		{"smallest ready node always goes next", depMap{"z": nil, "a": {"z"}, "m": nil}, ids{"m", "z", "a"}},
		{"diamond", depMap{"top": {"l", "r"}, "l": {"base"}, "r": {"base"}}, ids{"base", "l", "r", "top"}},
		{"repeated dependency entry", depMap{"b": {"a", "a"}}, ids{"a", "b"}},
		{"newly ready node can overtake a waiting one", depMap{"b": {"a"}, "c": nil, "a": nil}, ids{"a", "b", "c"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for range 20 { // map iteration must not change the answer
				got, err := planner.TopologicalSort(tt.deps)
				if err != nil {
					t.Fatalf("error = %v", err)
				}
				if got == nil || !reflect.DeepEqual(got, tt.want) {
					t.Fatalf("order = %#v, want %#v", got, tt.want)
				}
			}
		})
	}
}

func TestContractTopologicalSortCycleErrors(t *testing.T) {
	tests := []struct {
		name string
		deps depMap
	}{
		{"self dependency", depMap{"a": {"a"}}},
		{"two node cycle", depMap{"a": {"b"}, "b": {"a"}}},
		{"cycle beside sortable nodes", depMap{"ok": nil, "a": {"b"}, "b": {"c"}, "c": {"a"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := planner.TopologicalSort(tt.deps)
			if got != nil {
				t.Fatalf("order = %v, want nil on a cycle", got)
			}
			if !errors.Is(err, planner.ErrDependencyCycle) {
				t.Fatalf("error = %v, want ErrDependencyCycle", err)
			}
			if want := "dependency cycle detected: unresolved graph"; err.Error() != want {
				t.Fatalf("error text = %q, want %q", err.Error(), want)
			}
		})
	}
	if got := planner.ErrDependencyCycle.Error(); got != "dependency cycle detected" {
		t.Fatalf("ErrDependencyCycle text = %q", got)
	}
}

func TestContractTopologicalSortDoesNotGrowInput(t *testing.T) {
	deps := depMap{"b": {"a"}}
	if _, err := planner.TopologicalSort(deps); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(deps, depMap{"b": {"a"}}) {
		t.Fatalf("input changed: %v", deps)
	}
}

func TestContractResolveMVPOrders(t *testing.T) {
	const (
		engram  = model.ComponentEngram
		sdd     = model.ComponentSDD
		skills  = model.ComponentSkills
		persona = model.ComponentPersona
		perms   = model.ComponentPermission
	)
	tests := []struct {
		name      string
		selected  ids
		wantOrder ids
		wantAdded ids
	}{
		{"nothing selected", nil, ids{}, nil},
		{"permissions alone", ids{perms}, ids{perms}, nil},
		{"everything", ids{skills, sdd, perms, persona, engram}, ids{persona, engram, perms, sdd, skills}, nil},
		{"everything in another order", ids{engram, persona, perms, sdd, skills}, ids{persona, engram, perms, sdd, skills}, nil},
		{"duplicates collapse", ids{sdd, sdd, engram, sdd}, ids{engram, sdd}, nil},
		{"persona moves ahead of an added engram", ids{sdd, persona, perms}, ids{persona, engram, perms, sdd}, ids{engram}},
		{"persona and permissions keep name order", ids{persona, perms}, ids{perms, persona}, nil},
		{"persona and skills keep name order", ids{skills, persona}, ids{persona, skills}, nil},
	}
	resolver := planner.NewResolver(planner.MVPGraph())
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan, err := resolver.Resolve(model.Selection{Components: tt.selected})
			if err != nil {
				t.Fatalf("error = %v", err)
			}
			if plan.OrderedComponents == nil || !reflect.DeepEqual(plan.OrderedComponents, tt.wantOrder) {
				t.Fatalf("order = %#v, want %#v", plan.OrderedComponents, tt.wantOrder)
			}
			if !reflect.DeepEqual(plan.AddedDependencies, tt.wantAdded) {
				t.Fatalf("added = %#v, want %#v", plan.AddedDependencies, tt.wantAdded)
			}
			if plan.Agents != nil || plan.UnsupportedAgents != nil {
				t.Fatalf("agent lists = %#v / %#v, want nil without agents", plan.Agents, plan.UnsupportedAgents)
			}
		})
	}
}

func TestContractResolveCustomGraph(t *testing.T) {
	graph := planner.NewGraph(depMap{
		"app":  {"lib", "util"},
		"lib":  {"base"},
		"util": {"base"},
		"base": nil,
		"solo": nil,
	})
	plan, err := planner.NewResolver(graph).Resolve(model.Selection{Components: ids{"app", "solo"}})
	if err != nil {
		t.Fatalf("error = %v", err)
	}
	if want := (ids{"base", "lib", "solo", "util", "app"}); !reflect.DeepEqual(plan.OrderedComponents, want) {
		t.Fatalf("order = %v, want %v", plan.OrderedComponents, want)
	}
	// Added dependencies are listed in plan order, transitive ones included.
	if want := (ids{"base", "lib", "util"}); !reflect.DeepEqual(plan.AddedDependencies, want) {
		t.Fatalf("added = %v, want %v", plan.AddedDependencies, want)
	}
}

func TestContractResolveSoftOrderingOnCustomGraph(t *testing.T) {
	// The soft pairs are fixed by the package and apply to any graph that
	// contains those component IDs.
	graph := planner.NewGraph(depMap{
		model.ComponentEngram:  nil,
		model.ComponentSDD:     nil,
		model.ComponentPersona: nil,
		"aaa":                  nil,
		"zzz":                  nil,
	})
	plan, err := planner.NewResolver(graph).Resolve(model.Selection{
		Components: ids{"zzz", model.ComponentSDD, model.ComponentPersona, "aaa", model.ComponentEngram},
	})
	if err != nil {
		t.Fatalf("error = %v", err)
	}
	want := ids{"aaa", model.ComponentPersona, model.ComponentEngram, model.ComponentSDD, "zzz"}
	if !reflect.DeepEqual(plan.OrderedComponents, want) {
		t.Fatalf("order = %v, want %v", plan.OrderedComponents, want)
	}
}

func TestContractResolveErrors(t *testing.T) {
	tests := []struct {
		name     string
		graph    planner.Graph
		selected ids
		wantText string
		wantIs   error
	}{
		{"component outside the MVP graph", planner.MVPGraph(), ids{model.ComponentEngram, model.ComponentGGA}, `unknown component "gga"`, nil},
		{"empty component id", planner.MVPGraph(), ids{""}, `unknown component ""`, nil},
		{"first unknown in selection order is reported", planner.MVPGraph(), ids{"x", "y"}, `unknown component "x"`, nil},
		{"zero graph", planner.Graph{}, ids{model.ComponentEngram}, `unknown component "engram"`, nil},
		{"dependency missing from graph", planner.NewGraph(depMap{"a": {"b"}}), ids{"a"}, `component "a" depends on unknown dependency "b"`, nil},
		{"transitive dependency missing", planner.NewGraph(depMap{"a": {"b"}, "b": {"c"}}), ids{"a"}, `component "b" depends on unknown dependency "c"`, nil},
		{"earlier selection's broken dependency wins over later unknown", planner.NewGraph(depMap{"a": {"b"}}), ids{"a", "zzz"}, `component "a" depends on unknown dependency "b"`, nil},
		{"cycle", planner.NewGraph(depMap{"a": {"b"}, "b": {"a"}}), ids{"a"}, "dependency cycle detected: unresolved graph", planner.ErrDependencyCycle},
		{"self cycle", planner.NewGraph(depMap{"a": {"a"}}), ids{"a"}, "dependency cycle detected: unresolved graph", planner.ErrDependencyCycle},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan, err := planner.NewResolver(tt.graph).Resolve(model.Selection{
				Agents:     []model.AgentID{model.AgentClaudeCode},
				Components: tt.selected,
			})
			if err == nil || err.Error() != tt.wantText {
				t.Fatalf("error = %v, want %q", err, tt.wantText)
			}
			if tt.wantIs != nil && !errors.Is(err, tt.wantIs) {
				t.Fatalf("error %v does not wrap %v", err, tt.wantIs)
			}
			if !reflect.DeepEqual(plan, planner.ResolvedPlan{}) {
				t.Fatalf("plan = %#v, want zero value on error", plan)
			}
		})
	}
}

func TestContractResolveAgentPartition(t *testing.T) {
	plan, err := planner.NewResolver(planner.MVPGraph()).Resolve(model.Selection{
		Agents: []model.AgentID{"nope", model.AgentClaudeCode, "", model.AgentClaudeCode, "nope"},
	})
	if err != nil {
		t.Fatalf("error = %v", err)
	}
	if want := []model.AgentID{model.AgentClaudeCode, model.AgentClaudeCode}; !reflect.DeepEqual(plan.Agents, want) {
		t.Fatalf("Agents = %#v, want %#v (order and duplicates kept)", plan.Agents, want)
	}
	if want := []model.AgentID{"nope", "", "nope"}; !reflect.DeepEqual(plan.UnsupportedAgents, want) {
		t.Fatalf("UnsupportedAgents = %#v, want %#v", plan.UnsupportedAgents, want)
	}
}

func TestContractResolveDoesNotChangeSelection(t *testing.T) {
	selection := model.Selection{
		Agents:     []model.AgentID{"nope", model.AgentClaudeCode},
		Components: ids{model.ComponentSDD, model.ComponentPersona},
	}
	if _, err := planner.NewResolver(planner.MVPGraph()).Resolve(selection); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(selection.Components, ids{model.ComponentSDD, model.ComponentPersona}) ||
		!reflect.DeepEqual(selection.Agents, []model.AgentID{"nope", model.AgentClaudeCode}) {
		t.Fatalf("selection changed: %#v", selection)
	}
}

func TestContractBuildReviewPayloadActions(t *testing.T) {
	selection := model.Selection{
		Persona:   model.PersonaID("some-persona"),
		Preset:    model.PresetID("some-preset"),
		Skills:    []model.SkillID{"skill-a"},
		StrictTDD: true,
	}
	resolved := planner.ResolvedPlan{
		Agents:            []model.AgentID{model.AgentClaudeCode},
		UnsupportedAgents: []model.AgentID{"nope"},
		OrderedComponents: ids{model.ComponentPersona, model.ComponentEngram, model.ComponentSDD},
		AddedDependencies: ids{model.ComponentEngram, "not-in-plan"},
		PlatformDecision:  planner.PlatformDecision{OS: "darwin", Supported: true},
	}
	got := planner.BuildReviewPayload(selection, resolved)
	want := planner.ReviewPayload{
		Agents:            []model.AgentID{model.AgentClaudeCode},
		UnsupportedAgents: []model.AgentID{"nope"},
		Persona:           "some-persona",
		Preset:            "some-preset",
		Components: []planner.ComponentAction{
			{ID: model.ComponentPersona, Action: "selected"},
			{ID: model.ComponentEngram, Action: "auto-dependency"},
			{ID: model.ComponentSDD, Action: "selected"},
		},
		AddedDependencies: ids{model.ComponentEngram, "not-in-plan"},
		PlatformDecision:  planner.PlatformDecision{OS: "darwin", Supported: true},
		Skills:            []model.SkillID{"skill-a"},
		StrictTDD:         true,
		HasSDD:            true,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("payload = %#v, want %#v", got, want)
	}
}

func TestContractBuildReviewPayloadEmptyPlan(t *testing.T) {
	got := planner.BuildReviewPayload(model.Selection{}, planner.ResolvedPlan{})
	if got.Components == nil || len(got.Components) != 0 {
		t.Fatalf("Components = %#v, want non-nil empty", got.Components)
	}
	got.Components = nil
	if !reflect.DeepEqual(got, planner.ReviewPayload{}) {
		t.Fatalf("payload = %#v, want zero value apart from Components", got)
	}
}

func TestContractBuildReviewPayloadIgnoresSelectionComponents(t *testing.T) {
	// HasSDD and the component list come from the resolved plan only.
	got := planner.BuildReviewPayload(
		model.Selection{Components: ids{model.ComponentSDD}, Agents: []model.AgentID{model.AgentClaudeCode}},
		planner.ResolvedPlan{OrderedComponents: ids{model.ComponentSkills}},
	)
	if got.HasSDD || got.Agents != nil {
		t.Fatalf("payload = %#v", got)
	}
	if want := []planner.ComponentAction{{ID: model.ComponentSkills, Action: "selected"}}; !reflect.DeepEqual(got.Components, want) {
		t.Fatalf("Components = %#v, want %#v", got.Components, want)
	}
}

func TestContractPlatformDecisionCopiesOnlyOSAndSupported(t *testing.T) {
	got := planner.PlatformDecisionFromProfile(system.PlatformProfile{OS: "plan9", NpmWritable: true, GoAvailable: true, Supported: false})
	if want := (planner.PlatformDecision{OS: "plan9", Supported: false}); got != want {
		t.Fatalf("decision = %#v, want %#v", got, want)
	}
	if got := planner.PlatformDecisionFromProfile(system.PlatformProfile{}); got != (planner.PlatformDecision{}) {
		t.Fatalf("zero profile = %#v", got)
	}
}
