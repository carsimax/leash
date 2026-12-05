package pipeline_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/pipeline"
)

type hardeningStep struct {
	id       string
	label    string
	log      *[]string
	runErr   error
	runPanic any
}

func (s hardeningStep) ID() string { return s.id }

func (s hardeningStep) Run() error {
	if s.runPanic != nil {
		panic(s.runPanic)
	}
	*s.log = append(*s.log, "run:"+s.label)
	return s.runErr
}

func (s hardeningStep) Rollback() error {
	*s.log = append(*s.log, "rollback:"+s.label)
	return nil
}

// Two apply steps sharing an ID are each compensated by the step that ran.
func TestHardeningDuplicateStepIDsRollBackTheStepThatRan(t *testing.T) {
	var log []string
	plan := pipeline.StagePlan{Apply: []pipeline.Step{
		hardeningStep{id: "dup", label: "first", log: &log},
		hardeningStep{id: "dup", label: "second", log: &log},
		hardeningStep{id: "fail", label: "fail", log: &log, runErr: errors.New("boom")},
	}}

	result := pipeline.NewOrchestrator(pipeline.DefaultRollbackPolicy()).Execute(plan)

	want := []string{"run:first", "run:second", "run:fail", "rollback:second", "rollback:first"}
	if !reflect.DeepEqual(log, want) {
		t.Fatalf("log = %v, want %v", log, want)
	}
	if !result.Rollback.Success || len(result.Rollback.Steps) != 2 {
		t.Fatalf("rollback = %#v", result.Rollback)
	}

	log = nil
	o := pipeline.NewOrchestrator(pipeline.DefaultRollbackPolicy())
	ok := o.Execute(pipeline.StagePlan{Apply: plan.Apply[:2]})
	if ok.Err != nil {
		t.Fatalf("Execute() error = %v", ok.Err)
	}
	o.Rollback(ok)
	want = []string{"run:first", "run:second", "rollback:second", "rollback:first"}
	if !reflect.DeepEqual(log, want) {
		t.Fatalf("explicit rollback log = %v, want %v", log, want)
	}
}

// Results that do not come from the latest plan are still resolved by ID.
func TestHardeningRollbackFallsBackToStepID(t *testing.T) {
	var log []string
	o := pipeline.NewOrchestrator(pipeline.DefaultRollbackPolicy())
	result := o.Execute(pipeline.StagePlan{Apply: []pipeline.Step{
		hardeningStep{id: "a", label: "a", log: &log},
		hardeningStep{id: "b", label: "b", log: &log},
	}})

	// Reordered and longer than the plan: neither lines up by position.
	rollback := o.Rollback(pipeline.ExecutionResult{Apply: pipeline.StageResult{Steps: []pipeline.StepResult{
		result.Apply.Steps[1], result.Apply.Steps[0], result.Apply.Steps[1],
	}}})

	want := []string{"run:a", "run:b", "rollback:b", "rollback:a", "rollback:b"}
	if !reflect.DeepEqual(log, want) || !rollback.Success {
		t.Fatalf("log = %v, want %v (rollback %#v)", log, want, rollback)
	}
}

// A panicking step still propagates, but the terminal cleanup is released.
func TestHardeningPanickingStepReleasesCleanup(t *testing.T) {
	var log []string
	cleanups := 0
	o := pipeline.NewOrchestrator(pipeline.DefaultRollbackPolicy(), pipeline.WithTerminalCleanup(func() { cleanups++ }))

	func() {
		defer func() {
			if got := recover(); got != "kaboom" {
				t.Fatalf("recovered %v, want the step's panic value", got)
			}
		}()
		o.Execute(pipeline.StagePlan{Apply: []pipeline.Step{hardeningStep{id: "p", log: &log, runPanic: "kaboom"}}})
	}()

	o.Finish()
	if cleanups != 1 {
		t.Fatalf("cleanup ran %d times, want 1", cleanups)
	}
}
