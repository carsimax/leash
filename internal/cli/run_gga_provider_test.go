package cli

import (
	"fmt"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/pipeline"
)

func ggaNoticeSharedPlan(t *testing.T, rt *installRuntime) pipeline.StagePlan {
	t.Helper()
	for _, step := range rt.stagePlan().Apply {
		if step.ID() == "component:gga" {
			return pipeline.StagePlan{Apply: []pipeline.Step{step}}
		}
	}
	t.Fatal("real GGA apply step missing")
	return pipeline.StagePlan{}
}

type ggaNoticeLaterFailureStep struct{}

func (ggaNoticeLaterFailureStep) ID() string { return "test:later-failure" }
func (ggaNoticeLaterFailureStep) Run() error { return fmt.Errorf("intentional later failure") }
