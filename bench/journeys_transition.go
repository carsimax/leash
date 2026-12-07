package main

const transitionAxis = "transition"

func init() {
	RegisterAxis(Axis{
		Name:     transitionAxis,
		Title:    "Mode changes during a live review",
		BlackBox: true,
		Properties: []string{
			"The sequence is produced through the CLI; disabling review leaves ordinary delivery available.",
		},
		Review:   reviewOptedIn,
		Journeys: transitionJourneys,
	})
}

// transitionJourneys is the transition axis: a review mode change while a
// lineage is still open.
func transitionJourneys() []Journey {
	return []Journey{
		{
			ID:     "tr09-mode-flip-while-a-review-lineage-is-open",
			Title:  "Turn review off while a review lineage is open",
			Source: "Standalone review mode changes preserve ordinary delivery",
			Review: reviewOptedIn,
			Steps: []Step{
				{Name: "fixture: repo with remote", Fixture: baseRepoWithRemote},
				{Name: "fixture: stage docs", Fixture: stageDocs("transition")},
				b3StartStep("start a review and leave it open"),
				{
					Name:     "turn review off with the lineage still open",
					Requires: modeCapability,
					Args:     productArgs("review", "mode", "disable", "--scope", "clone"),
				},
				{
					Name:     "review status still answers",
					Requires: statusCapability,
					Args:     productArgs("review", "status"),
				},
				{
					Name:     "and the delivery gate answers under ordinary policy",
					Requires: validateCapability,
					Args:     productArgs("review", "validate", "--gate", "pre-commit"),
				},
			},
		},
	}
}
