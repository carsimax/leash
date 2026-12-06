package screens

import (
	"slices"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/planner"
	"github.com/gentleman-programming/gentle-ai/v5/internal/tui/styles"
)

// ReviewOptions returns the actions of the install review screen.
func ReviewOptions() []string {
	return []string{"Install", "Back"}
}

// RenderReview renders the summary shown before installing.
func RenderReview(payload planner.ReviewPayload, cursor int, reviewMode string) string {
	fact := func(name, value string) string {
		return "  " + styles.HeadingStyle.Render(name) + "  " + styles.UnselectedStyle.Render(value)
	}

	var view rows
	view.add(
		styles.TitleStyle.Render("Review and Confirm"),
		"",
		fact("Agents", agentIDList(payload.Agents)),
		fact("Persona", string(payload.Persona)),
		fact("Preset", string(payload.Preset)),
	)
	if reviewMode != "" {
		view.add(fact("Receipt-Driven Development", reviewMode))
	}
	view.add("")
	if len(payload.Components) > 0 {
		view.add(reviewComponentRows(payload)...)
		view.add("")
	}
	if len(payload.UnsupportedAgents) > 0 {
		view.add(styles.WarningStyle.Render("Unsupported agents: "+agentIDList(payload.UnsupportedAgents)), "")
	}
	view.add(optionRows(ReviewOptions(), cursor)...)
	view.add("", styles.HelpStyle.Render("enter: install • esc: back"))
	return view.String()
}

// reviewComponentRows lists the components and, under them, the skills.
func reviewComponentRows(payload planner.ReviewPayload) []string {
	out := []string{styles.HeadingStyle.Render("Components")}
	for _, component := range payload.Components {
		badge := styles.SubtextStyle.Render("selected")
		if slices.Contains(payload.AddedDependencies, component.ID) {
			badge = styles.WarningStyle.Render("auto-dependency")
		}
		out = append(out, "  "+styles.UnselectedStyle.Render(string(component.ID))+" "+badge)
	}
	if len(payload.Skills) > 0 {
		out = append(out, styles.HeadingStyle.Render("  Skills"))
		for _, skill := range payload.Skills {
			out = append(out, "    "+styles.SubtextStyle.Render(string(skill)))
		}
	}
	return out
}

// agentIDList joins agent IDs with commas; an empty list reads "none".
func agentIDList(ids []model.AgentID) string {
	if len(ids) == 0 {
		return "none"
	}
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		names = append(names, string(id))
	}
	return strings.Join(names, ", ")
}
