package screens

import (
	"fmt"
	"slices"

	"github.com/gentleman-programming/gentle-ai/v5/internal/catalog"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/planner"
	"github.com/gentleman-programming/gentle-ai/v5/internal/tui/styles"
)

// DependencyTreeOptions returns the actions of the install plan screen.
func DependencyTreeOptions() []string {
	return []string{"Continue", "Back"}
}

// RenderDependencyTree renders the ordered install plan. The selection is
// part of the signature only.
func RenderDependencyTree(plan planner.ResolvedPlan, _ model.Selection, cursor int) string {
	var view rows
	view.add(styles.TitleStyle.Render("Install Plan"), "")
	if len(plan.OrderedComponents) == 0 {
		view.add(styles.WarningStyle.Render("No components selected yet."), "", "")
	} else {
		view.add(styles.HeadingStyle.Render("Components to install"))
		view.add(planComponentRows(plan)...)
		view.add("")
	}
	view.add(optionRows(DependencyTreeOptions(), cursor)...)
	view.add("", styles.HelpStyle.Render(listKeys))
	return view.String()
}

func planComponentRows(plan planner.ResolvedPlan) []string {
	descriptions := map[model.ComponentID]string{}
	for _, component := range catalog.MVPComponents() {
		descriptions[component.ID] = component.Description
	}

	var out []string
	for i, id := range plan.OrderedComponents {
		note := styles.SuccessStyle.Render("included")
		if slices.Contains(plan.AddedDependencies, id) {
			note = styles.WarningStyle.Render("auto-dependency")
		}
		number := styles.SubtextStyle.Render(fmt.Sprintf("%d.", i+1))
		out = append(out, "  "+number+" "+styles.UnselectedStyle.Render(string(id))+" "+note)
		if description, known := descriptions[id]; known {
			out = append(out, styles.SubtextStyle.Render("     "+description))
		}
	}
	return out
}
