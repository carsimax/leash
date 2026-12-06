package screens

import (
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
	"github.com/gentleman-programming/gentle-ai/v5/internal/tui/styles"
)

// ReviewModeOptions returns the actions of the review mode screen: only Back
// when no status could be loaded, else the switch that flips the global mode.
func ReviewModeOptions(status reviewtransaction.RDDModeStatus, err error) []string {
	switch {
	case err != nil && status.Schema == "":
		return []string{"Back"}
	case status.Global == reviewtransaction.RDDModeOn:
		return []string{"Disable globally", "Back"}
	default:
		return []string{"Enable globally", "Back"}
	}
}

// RenderReviewMode renders the receipt-driven-development switch.
func RenderReviewMode(status reviewtransaction.RDDModeStatus, err error, cursor int) string {
	var view rows
	view.add(
		styles.TitleStyle.Render("Receipt-Driven Development"),
		"",
		styles.SubtextStyle.Render("review runs a bounded review before delivery and records review evidence."),
		styles.SubtextStyle.Render("Delivery remains governed by repository policy, including required checks and branch protection."),
		"",
	)
	if status.Schema != "" {
		state, question := "review is currently DISABLED globally.", "Do you want to enable review globally?"
		if status.Global == reviewtransaction.RDDModeOn {
			state, question = "review is currently ENABLED globally.", "Do you want to disable review globally?"
		}
		view.add(
			styles.HeadingStyle.Render(state),
			styles.SubtextStyle.Render("Individual clones can override this global setting."),
			"",
			"",
			styles.SubtextStyle.Render(question),
			"",
		)
	}
	if err != nil {
		view.add(
			styles.ErrorStyle.Render("✗ Could not load or update review mode"),
			"",
			styles.ErrorStyle.Render("  "+err.Error()),
			"",
		)
	}
	view.add(optionRows(ReviewModeOptions(status, err), cursor)...)
	view.add("", styles.HelpStyle.Render(listKeys))
	return view.String()
}
