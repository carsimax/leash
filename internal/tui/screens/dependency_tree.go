package screens

import (
	"fmt"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/catalog"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/planner"
	"github.com/gentleman-programming/gentle-ai/v5/internal/tui/styles"
)

func DependencyTreeOptions() []string {
	return []string{"Continue", "Back"}
}

// RenderDependencyTree shows the install plan as a read-only ordered list.
func RenderDependencyTree(plan planner.ResolvedPlan, selection model.Selection, cursor int) string {
	var b strings.Builder

	b.WriteString(styles.TitleStyle.Render("Install Plan"))
	b.WriteString("\n\n")

	if len(plan.OrderedComponents) == 0 {
		b.WriteString(styles.WarningStyle.Render("No components selected yet."))
		b.WriteString("\n")
		b.WriteString("\n\n")
	} else {
		b.WriteString(styles.HeadingStyle.Render("Components to install"))
		b.WriteString("\n")

		autoSet := make(map[model.ComponentID]struct{}, len(plan.AddedDependencies))
		for _, auto := range plan.AddedDependencies {
			autoSet[auto] = struct{}{}
		}

		descMap := componentDescriptions()

		for idx, component := range plan.OrderedComponents {
			num := styles.SubtextStyle.Render(fmt.Sprintf("%d.", idx+1))
			name := styles.UnselectedStyle.Render(string(component))
			note := styles.SuccessStyle.Render("included")
			if _, isAuto := autoSet[component]; isAuto {
				note = styles.WarningStyle.Render("auto-dependency")
			}
			b.WriteString(fmt.Sprintf("  %s %s %s\n", num, name, note))
			if desc, ok := descMap[component]; ok {
				b.WriteString(styles.SubtextStyle.Render(fmt.Sprintf("     %s", desc)) + "\n")
			}
		}
		b.WriteString("\n")
	}

	b.WriteString(renderOptions(DependencyTreeOptions(), cursor))
	b.WriteString("\n")
	b.WriteString(styles.HelpStyle.Render("j/k: navigate • enter: select • esc: back"))

	return b.String()
}

func componentDescriptions() map[model.ComponentID]string {
	comps := catalog.MVPComponents()
	m := make(map[model.ComponentID]string, len(comps))
	for _, c := range comps {
		m[c.ID] = c.Description
	}
	return m
}
