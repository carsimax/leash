package planner_test

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/catalog"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/planner"
)

var updatePlannerGolden = flag.Bool("update-planner-golden", false, "rewrite testdata/resolve_all_subsets.golden")

// TestDifferentialResolveAllSubsets resolves every subset of the catalog
// components (plus sdd and the retired IDs the built-in graph rejects), in
// catalog order and reversed, for each kind of agent selection, and compares
// the rendering with a golden file produced by a reference implementation.
func TestDifferentialResolveAllSubsets(t *testing.T) {
	var components []model.ComponentID
	for _, component := range catalog.MVPComponents() {
		components = append(components, component.ID)
	}
	// sdd is in the built-in graph but not selectable in the catalog.
	for _, extra := range []model.ComponentID{model.ComponentSDD, model.ComponentGGA, model.ComponentContext7} {
		if !slices.Contains(components, extra) {
			components = append(components, extra)
		}
	}

	agentSelections := [][]model.AgentID{
		nil,
		{model.AgentClaudeCode},
		{"unknown-agent", model.AgentClaudeCode, "unknown-agent", model.AgentClaudeCode},
	}

	resolver := planner.NewResolver(planner.MVPGraph())
	var out strings.Builder
	cases := 0
	for mask := 0; mask < 1<<len(components); mask++ {
		var subset []model.ComponentID
		for i, component := range components {
			if mask&(1<<i) != 0 {
				subset = append(subset, component)
			}
		}
		reversed := slices.Clone(subset)
		slices.Reverse(reversed)
		orders := [][]model.ComponentID{subset}
		if len(subset) > 1 {
			orders = append(orders, reversed)
		}

		for _, selected := range orders {
			for _, agents := range agentSelections {
				cases++
				selection := model.Selection{Components: selected, Agents: agents}
				fmt.Fprintf(&out, "components=%q agents=%q\n", selected, agents)
				plan, err := resolver.Resolve(selection)
				if err != nil {
					fmt.Fprintf(&out, "  error=%q zero_plan=%t\n", err.Error(), isZeroPlan(plan))
					continue
				}
				payload := planner.BuildReviewPayload(selection, plan)
				fmt.Fprintf(&out, "  ordered=%q nil=%t\n", plan.OrderedComponents, plan.OrderedComponents == nil)
				fmt.Fprintf(&out, "  added=%q nil=%t\n", plan.AddedDependencies, plan.AddedDependencies == nil)
				fmt.Fprintf(&out, "  agents=%q nil=%t unsupported=%q nil=%t\n",
					plan.Agents, plan.Agents == nil, plan.UnsupportedAgents, plan.UnsupportedAgents == nil)
				fmt.Fprintf(&out, "  platform=%+v review=%+v has_sdd=%t\n", plan.PlatformDecision, payload.Components, payload.HasSDD)
			}
		}
	}
	t.Logf("%d cases", cases)

	compareGolden(t, filepath.Join("testdata", "resolve_all_subsets.golden"), out.String(), *updatePlannerGolden, "-update-planner-golden")
}

func isZeroPlan(plan planner.ResolvedPlan) bool {
	return plan.Agents == nil && plan.UnsupportedAgents == nil && plan.OrderedComponents == nil &&
		plan.AddedDependencies == nil && plan.PlatformDecision == planner.PlatformDecision{}
}

func compareGolden(t *testing.T, path, got string, update bool, flagName string) {
	t.Helper()
	if update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("golden file %s is missing or unreadable (%v); generate it from the reference implementation with: go test ./internal/planner -run %s %s",
			path, err, t.Name(), flagName)
	}
	if got == string(want) {
		return
	}
	gotLines, wantLines := strings.Split(got, "\n"), strings.Split(string(want), "\n")
	for i := 0; i < len(gotLines) || i < len(wantLines); i++ {
		var g, w string
		if i < len(gotLines) {
			g = gotLines[i]
		}
		if i < len(wantLines) {
			w = wantLines[i]
		}
		if g != w {
			context := ""
			for j := i - 1; j >= 0 && j < len(gotLines); j-- {
				if !strings.HasPrefix(gotLines[j], "  ") {
					context = gotLines[j]
					break
				}
			}
			t.Fatalf("output differs from %s at line %d\n case: %s\n  got: %s\n want: %s", path, i+1, context, g, w)
		}
	}
}
