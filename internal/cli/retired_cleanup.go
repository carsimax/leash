package cli

import (
	"fmt"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/retired"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/pipeline"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
)

// retiredGGAStepID names the one-shot cleanup step in install and sync plans.
const retiredGGAStepID = "cleanup:retired:gga"

// retiredGGAListed reports whether the loaded state still lists the retired
// gga component, which is the only condition that schedules its cleanup.
func retiredGGAListed(persisted state.InstallState) bool {
	return persisted.ListsComponent(model.ComponentGGA)
}

// retiredGGACleanupStep removes the files the retired GGA component managed.
// Its paths are declared as backup targets by the plan that schedules it, so
// the pipeline's snapshot rolls the removal back on failure.
type retiredGGACleanupStep struct {
	homeDir      string
	changedFiles *[]string
}

func (s retiredGGACleanupStep) ID() string { return retiredGGAStepID }

func (s retiredGGACleanupStep) Run() error {
	removed, err := retired.RemoveGGA(s.homeDir)
	if s.changedFiles != nil {
		*s.changedFiles = append(*s.changedFiles, removed...)
	}
	return err
}

// renderRetiredCleanup tells a dry-run reader that the plan would remove the
// files of a retired component.
func renderRetiredCleanup(b *strings.Builder, plan pipeline.StagePlan) {
	for _, step := range plan.Apply {
		if step.ID() == retiredGGAStepID {
			fmt.Fprintf(b, "Retired cleanup: gga (removes the files leash managed for it, once; step %s)\n", retiredGGAStepID)
		}
	}
}
