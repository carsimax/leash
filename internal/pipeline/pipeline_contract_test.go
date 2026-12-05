package pipeline_test

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/pipeline"
)

// contractStep is a step without compensation.
type contractStep struct {
	id     string
	log    *[]string
	runErr error
}

func (s *contractStep) ID() string { return s.id }
func (s *contractStep) Run() error {
	*s.log = append(*s.log, "run:"+s.id)
	return s.runErr
}

// contractUndoStep is a step with compensation.
type contractUndoStep struct {
	contractStep
	undoErr error
}

func (s *contractUndoStep) Rollback() error {
	*s.log = append(*s.log, "rollback:"+s.id)
	return s.undoErr
}

type contractSkip struct{ reason string }

func (s contractSkip) Error() string      { return "skip:" + s.reason }
func (s contractSkip) SkipReason() string { return s.reason }

func plain(id string, log *[]string, runErr error) *contractStep {
	return &contractStep{id: id, log: log, runErr: runErr}
}

func undoable(id string, log *[]string, runErr, undoErr error) *contractUndoStep {
	return &contractUndoStep{contractStep: contractStep{id: id, log: log, runErr: runErr}, undoErr: undoErr}
}

func statuses(steps []pipeline.StepResult) []string {
	out := make([]string, 0, len(steps))
	for _, step := range steps {
		out = append(out, step.StepID+"="+string(step.Status))
	}
	return out
}

func TestContractConstantValues(t *testing.T) {
	stringsWant := map[string]string{
		string(pipeline.StagePrepare):         "prepare",
		string(pipeline.StageApply):           "apply",
		string(pipeline.StageRollback):        "rollback",
		string(pipeline.StepStatusPending):    "pending",
		string(pipeline.StepStatusRunning):    "running",
		string(pipeline.StepStatusSucceeded):  "succeeded",
		string(pipeline.StepStatusFailed):     "failed",
		string(pipeline.StepStatusRolledBack): "rolled-back",
		string(pipeline.StepStatusSkipped):    "skipped",
	}
	for got, want := range stringsWant {
		if got != want {
			t.Errorf("constant = %q, want %q", got, want)
		}
	}
	if pipeline.StopOnError != 0 || pipeline.ContinueOnError != 1 {
		t.Errorf("failure policies = %d/%d, want 0/1", pipeline.StopOnError, pipeline.ContinueOnError)
	}
	var zero pipeline.Runner
	if zero.FailurePolicy != pipeline.StopOnError {
		t.Errorf("zero Runner policy = %d, want StopOnError", zero.FailurePolicy)
	}
}

func TestContractShouldRollback(t *testing.T) {
	boom := errors.New("boom")
	tests := []struct {
		name   string
		policy pipeline.RollbackPolicy
		stage  pipeline.Stage
		err    error
		want   bool
	}{
		{"default apply error", pipeline.DefaultRollbackPolicy(), pipeline.StageApply, boom, true},
		{"default apply nil error", pipeline.DefaultRollbackPolicy(), pipeline.StageApply, nil, false},
		{"default prepare error", pipeline.DefaultRollbackPolicy(), pipeline.StagePrepare, boom, false},
		{"default rollback error", pipeline.DefaultRollbackPolicy(), pipeline.StageRollback, boom, false},
		{"default unknown stage", pipeline.DefaultRollbackPolicy(), pipeline.Stage("other"), boom, false},
		{"disabled apply error", pipeline.RollbackPolicy{}, pipeline.StageApply, boom, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.policy.ShouldRollback(tt.stage, tt.err); got != tt.want {
				t.Fatalf("ShouldRollback = %v, want %v", got, tt.want)
			}
		})
	}
	if !pipeline.DefaultRollbackPolicy().OnApplyFailure {
		t.Fatalf("default policy must roll back on apply failure")
	}
}

func TestContractRunnerEmptyStepList(t *testing.T) {
	for _, steps := range [][]pipeline.Step{nil, {}} {
		result := (pipeline.Runner{}).Run(pipeline.StageApply, steps)
		if result.Stage != pipeline.StageApply || !result.Success || result.Err != nil {
			t.Fatalf("result = %#v", result)
		}
		if result.Steps == nil || len(result.Steps) != 0 {
			t.Fatalf("Steps = %#v, want non-nil empty", result.Steps)
		}
	}
}

func TestContractRunnerStepResultFields(t *testing.T) {
	var log []string
	boom := errors.New("boom")
	before := time.Now().UTC()
	result := (pipeline.Runner{}).Run(pipeline.Stage("custom"), []pipeline.Step{plain("ok", &log, nil), plain("bad", &log, boom)})
	after := time.Now().UTC()

	if result.Stage != pipeline.Stage("custom") {
		t.Fatalf("Stage = %q, want the stage passed in", result.Stage)
	}
	if result.Success || result.Err != boom {
		t.Fatalf("stop-on-error result must carry the step error itself, got success=%v err=%#v", result.Success, result.Err)
	}
	if got, want := statuses(result.Steps), []string{"ok=succeeded", "bad=failed"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("statuses = %v, want %v", got, want)
	}
	if result.Steps[0].Err != nil || result.Steps[1].Err != boom {
		t.Fatalf("step errors = %v / %v", result.Steps[0].Err, result.Steps[1].Err)
	}
	for _, step := range result.Steps {
		if step.StartedAt.Location() != time.UTC || step.FinishedAt.Location() != time.UTC {
			t.Fatalf("%s timestamps are not UTC", step.StepID)
		}
		if step.StartedAt.Before(before) || step.FinishedAt.After(after) || step.FinishedAt.Before(step.StartedAt) {
			t.Fatalf("%s timestamps out of range: %v..%v", step.StepID, step.StartedAt, step.FinishedAt)
		}
	}
}

func TestContractRunnerContinueOnErrorJoinsInStepOrder(t *testing.T) {
	var log []string
	first, second := errors.New("first failure"), errors.New("second failure")
	runner := pipeline.Runner{FailurePolicy: pipeline.ContinueOnError}
	result := runner.Run(pipeline.StageApply, []pipeline.Step{plain("a", &log, first), plain("b", &log, nil), plain("c", &log, second)})

	if result.Success || result.Err == nil {
		t.Fatalf("result = %#v", result)
	}
	if !errors.Is(result.Err, first) || !errors.Is(result.Err, second) {
		t.Fatalf("Err = %v, want both failures wrapped", result.Err)
	}
	if got, want := result.Err.Error(), "first failure\nsecond failure"; got != want {
		t.Fatalf("Err text = %q, want %q", got, want)
	}
	if got, want := statuses(result.Steps), []string{"a=failed", "b=succeeded", "c=failed"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("statuses = %v, want %v", got, want)
	}
}

func TestContractRunnerSkipOutcomes(t *testing.T) {
	tests := []struct {
		name        string
		err         error
		wantStatus  pipeline.StepStatus
		wantSuccess bool
	}{
		{"direct skip", contractSkip{"unsupported"}, pipeline.StepStatusSkipped, true},
		{"wrapped skip", fmt.Errorf("outer: %w", contractSkip{"unsupported"}), pipeline.StepStatusSkipped, true},
		{"joined skip", errors.Join(errors.New("plain"), contractSkip{"unsupported"}), pipeline.StepStatusSkipped, true},
		{"empty reason is a failure", contractSkip{""}, pipeline.StepStatusFailed, false},
		{"ordinary error", errors.New("plain"), pipeline.StepStatusFailed, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var log []string
			var events []pipeline.ProgressEvent
			runner := pipeline.Runner{OnProgress: func(e pipeline.ProgressEvent) { events = append(events, e) }}
			result := runner.Run(pipeline.StageApply, []pipeline.Step{plain("s", &log, tt.err), plain("next", &log, nil)})

			if result.Success != tt.wantSuccess {
				t.Fatalf("Success = %v, want %v", result.Success, tt.wantSuccess)
			}
			if result.Steps[0].Status != tt.wantStatus || result.Steps[0].Err != tt.err {
				t.Fatalf("step = %#v", result.Steps[0])
			}
			if events[1].Status != tt.wantStatus || events[1].Err != tt.err || events[1].StepID != "s" || events[1].Stage != pipeline.StageApply {
				t.Fatalf("completion event = %#v", events[1])
			}
			if tt.wantSuccess {
				if result.Err != nil {
					t.Fatalf("a skipped step must not set the stage error, got %v", result.Err)
				}
				if want := []string{"run:s", "run:next"}; !reflect.DeepEqual(log, want) {
					t.Fatalf("log = %v, want %v", log, want)
				}
			} else if want := []string{"run:s"}; !reflect.DeepEqual(log, want) {
				t.Fatalf("log = %v, want %v", log, want)
			}
		})
	}
}

func TestContractProgressEventSequence(t *testing.T) {
	var log []string
	var events []string
	boom := errors.New("boom")
	runner := pipeline.Runner{
		FailurePolicy: pipeline.ContinueOnError,
		OnProgress: func(e pipeline.ProgressEvent) {
			// Recording into the same log proves the running event precedes Run.
			log = append(log, "event:"+e.StepID+":"+string(e.Status))
			text := string(e.Stage) + "/" + e.StepID + "/" + string(e.Status)
			if e.Err != nil {
				text += "/" + e.Err.Error()
			}
			events = append(events, text)
		},
	}
	runner.Run(pipeline.StagePrepare, []pipeline.Step{plain("a", &log, nil), plain("b", &log, boom)})

	wantEvents := []string{"prepare/a/running", "prepare/a/succeeded", "prepare/b/running", "prepare/b/failed/boom"}
	if !reflect.DeepEqual(events, wantEvents) {
		t.Fatalf("events = %v, want %v", events, wantEvents)
	}
	wantLog := []string{"event:a:running", "run:a", "event:a:succeeded", "event:b:running", "run:b", "event:b:failed"}
	if !reflect.DeepEqual(log, wantLog) {
		t.Fatalf("log = %v, want %v", log, wantLog)
	}
}

func TestContractExecuteRollbackSelection(t *testing.T) {
	var log []string
	index := map[string]pipeline.Step{
		"ok":      undoable("ok", &log, nil, nil),
		"no-undo": plain("no-undo", &log, nil),
		"failed":  undoable("failed", &log, nil, nil),
		"skipped": undoable("skipped", &log, nil, nil),
		"pending": undoable("pending", &log, nil, nil),
		"alias":   undoable("real-id", &log, nil, nil),
	}
	result := pipeline.ExecuteRollback([]pipeline.StepResult{
		{StepID: "ok", Status: pipeline.StepStatusSucceeded},
		{StepID: "no-undo", Status: pipeline.StepStatusSucceeded},
		{StepID: "failed", Status: pipeline.StepStatusFailed},
		{StepID: "skipped", Status: pipeline.StepStatusSkipped},
		{StepID: "pending", Status: pipeline.StepStatusPending},
		{StepID: "not-indexed", Status: pipeline.StepStatusSucceeded},
		{StepID: "alias", Status: pipeline.StepStatusSucceeded},
		{StepID: "ok", Status: pipeline.StepStatusSucceeded},
	}, index)

	if want := []string{"rollback:ok", "rollback:real-id", "rollback:ok"}; !reflect.DeepEqual(log, want) {
		t.Fatalf("log = %v, want %v", log, want)
	}
	if result.Stage != pipeline.StageRollback || !result.Success || result.Err != nil {
		t.Fatalf("result = %#v", result)
	}
	if got, want := statuses(result.Steps), []string{"ok=rolled-back", "real-id=rolled-back", "ok=rolled-back"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("statuses = %v, want %v", got, want)
	}
	for _, step := range result.Steps {
		if !step.StartedAt.IsZero() || !step.FinishedAt.IsZero() || step.Err != nil {
			t.Fatalf("rollback step result carries extra data: %#v", step)
		}
	}
}

func TestContractExecuteRollbackNothingToDo(t *testing.T) {
	tests := []struct {
		name  string
		steps []pipeline.StepResult
		index map[string]pipeline.Step
	}{
		{"nil inputs", nil, nil},
		{"succeeded step with nil index", []pipeline.StepResult{{StepID: "a", Status: pipeline.StepStatusSucceeded}}, nil},
		{"only failed steps", []pipeline.StepResult{{StepID: "a", Status: pipeline.StepStatusFailed}}, map[string]pipeline.Step{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := pipeline.ExecuteRollback(tt.steps, tt.index)
			if result.Stage != pipeline.StageRollback || !result.Success || result.Err != nil || len(result.Steps) != 0 {
				t.Fatalf("result = %#v", result)
			}
		})
	}
}

func TestContractExecuteRollbackErrorText(t *testing.T) {
	var log []string
	errA, errC := errors.New("restore a"), errors.New("restore c")
	index := map[string]pipeline.Step{
		"a": undoable("a", &log, nil, errA),
		"b": undoable("b", &log, nil, nil),
		"c": undoable("c", &log, nil, errC),
	}
	result := pipeline.ExecuteRollback([]pipeline.StepResult{
		{StepID: "a", Status: pipeline.StepStatusSucceeded},
		{StepID: "b", Status: pipeline.StepStatusSucceeded},
		{StepID: "c", Status: pipeline.StepStatusSucceeded},
	}, index)

	if result.Success {
		t.Fatalf("Success = true, want false")
	}
	if got, want := result.Err.Error(), "rollback step \"c\": restore c\nrollback step \"a\": restore a"; got != want {
		t.Fatalf("Err = %q, want %q", got, want)
	}
	if !errors.Is(result.Err, errA) || !errors.Is(result.Err, errC) {
		t.Fatalf("Err does not wrap the causes: %v", result.Err)
	}
	if got, want := statuses(result.Steps), []string{"c=failed", "b=rolled-back", "a=failed"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("statuses = %v, want %v", got, want)
	}
	if result.Steps[0].Err != errC || result.Steps[2].Err != errA {
		t.Fatalf("step errors must be the unwrapped causes: %#v", result.Steps)
	}
}

func TestContractExecuteSuccessLeavesCleanupToFinish(t *testing.T) {
	var log []string
	cleanups := 0
	o := pipeline.NewOrchestrator(pipeline.DefaultRollbackPolicy(), pipeline.WithTerminalCleanup(func() { cleanups++ }))
	result := o.Execute(pipeline.StagePlan{Prepare: []pipeline.Step{plain("p", &log, nil)}, Apply: []pipeline.Step{plain("a", &log, nil)}})

	if result.Err != nil || cleanups != 0 {
		t.Fatalf("err = %v, cleanups = %d; success must not run cleanup", result.Err, cleanups)
	}
	if result.Prepare.Stage != pipeline.StagePrepare || result.Apply.Stage != pipeline.StageApply {
		t.Fatalf("stages = %q/%q", result.Prepare.Stage, result.Apply.Stage)
	}
	if !reflect.DeepEqual(result.Rollback, pipeline.StageResult{}) {
		t.Fatalf("Rollback = %#v, want zero value", result.Rollback)
	}
	if result.ManualActions != nil {
		t.Fatalf("ManualActions = %#v, want nil", result.ManualActions)
	}
	o.Finish()
	o.Finish()
	if cleanups != 1 {
		t.Fatalf("cleanups = %d after two Finish calls, want 1", cleanups)
	}
}

func TestContractExecuteEmptyPlan(t *testing.T) {
	result := pipeline.NewOrchestrator(pipeline.DefaultRollbackPolicy()).Execute(pipeline.StagePlan{})
	if result.Err != nil || !result.Prepare.Success || !result.Apply.Success {
		t.Fatalf("result = %#v", result)
	}
	if result.Prepare.Steps == nil || result.Apply.Steps == nil || len(result.Prepare.Steps)+len(result.Apply.Steps) != 0 {
		t.Fatalf("step lists = %#v / %#v, want non-nil empty", result.Prepare.Steps, result.Apply.Steps)
	}
}

func TestContractPrepareFailure(t *testing.T) {
	var log []string
	cleanups := 0
	refusal := errors.New("refused")
	o := pipeline.NewOrchestrator(pipeline.DefaultRollbackPolicy(), pipeline.WithTerminalCleanup(func() { cleanups++ }))
	result := o.Execute(pipeline.StagePlan{
		Prepare: []pipeline.Step{undoable("p1", &log, nil, nil), undoable("p2", &log, refusal, nil)},
		Apply:   []pipeline.Step{plain("a", &log, nil)},
	})

	if result.Err != refusal || result.Prepare.Err != refusal {
		t.Fatalf("errors = %v / %v, want the refusal itself", result.Err, result.Prepare.Err)
	}
	if want := []string{"run:p1", "run:p2"}; !reflect.DeepEqual(log, want) {
		t.Fatalf("log = %v, want %v (no apply, no rollback of prepare steps)", log, want)
	}
	if !reflect.DeepEqual(result.Apply, pipeline.StageResult{}) || !reflect.DeepEqual(result.Rollback, pipeline.StageResult{}) {
		t.Fatalf("Apply/Rollback = %#v / %#v, want zero values", result.Apply, result.Rollback)
	}
	if cleanups != 1 {
		t.Fatalf("cleanups = %d, want 1", cleanups)
	}
	o.Finish()
	if cleanups != 1 {
		t.Fatalf("cleanups = %d after Finish, want 1", cleanups)
	}
}

func TestContractPrepareSkipDoesNotBlockApply(t *testing.T) {
	var log []string
	o := pipeline.NewOrchestrator(pipeline.DefaultRollbackPolicy())
	result := o.Execute(pipeline.StagePlan{
		Prepare: []pipeline.Step{plain("p", &log, contractSkip{"n/a"})},
		Apply:   []pipeline.Step{plain("a", &log, nil)},
	})
	if result.Err != nil || !result.Prepare.Success || result.Prepare.Steps[0].Status != pipeline.StepStatusSkipped {
		t.Fatalf("result = %#v", result)
	}
	if want := []string{"run:p", "run:a"}; !reflect.DeepEqual(log, want) {
		t.Fatalf("log = %v, want %v", log, want)
	}
}

func TestContractApplyFailureRollback(t *testing.T) {
	boom := errors.New("boom")
	tests := []struct {
		name         string
		policy       pipeline.RollbackPolicy
		failure      pipeline.FailurePolicy
		wantLog      []string
		wantRollback []string
		wantStage    pipeline.Stage
	}{
		{
			name:    "stop on error rolls back completed steps in reverse",
			policy:  pipeline.DefaultRollbackPolicy(),
			failure: pipeline.StopOnError,
			wantLog: []string{"run:prep", "run:a1", "run:a2", "run:skip", "run:bad", "cleanup-sees:rollback:a2,rollback:a1"},
			// a1 and a2 are compensated; prepare, skipped and failed steps are not.
			wantRollback: []string{"a2=rolled-back", "a1=rolled-back"},
			wantStage:    pipeline.StageRollback,
		},
		{
			name:         "continue on error also rolls back steps that ran after the failure",
			policy:       pipeline.DefaultRollbackPolicy(),
			failure:      pipeline.ContinueOnError,
			wantLog:      []string{"run:prep", "run:a1", "run:a2", "run:skip", "run:bad", "run:late", "cleanup-sees:rollback:late,rollback:a2,rollback:a1"},
			wantRollback: []string{"late=rolled-back", "a2=rolled-back", "a1=rolled-back"},
			wantStage:    pipeline.StageRollback,
		},
		{
			name:      "disabled policy leaves the rollback result zero but still cleans up",
			policy:    pipeline.RollbackPolicy{},
			failure:   pipeline.StopOnError,
			wantLog:   []string{"run:prep", "run:a1", "run:a2", "run:skip", "run:bad", "cleanup-sees:"},
			wantStage: "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var runs, undos, log []string
			o := pipeline.NewOrchestrator(tt.policy,
				pipeline.WithFailurePolicy(tt.failure),
				pipeline.WithTerminalCleanup(func() {
					text := "cleanup-sees:"
					for i, undo := range undos {
						if i > 0 {
							text += ","
						}
						text += undo
					}
					log = append(append([]string{}, runs...), text)
				}),
			)
			result := o.Execute(pipeline.StagePlan{
				Prepare: []pipeline.Step{&contractUndoStep{contractStep: contractStep{id: "prep", log: &runs}}},
				Apply: []pipeline.Step{
					&splitLogStep{id: "a1", runs: &runs, undos: &undos},
					&splitLogStep{id: "a2", runs: &runs, undos: &undos},
					&splitLogStep{id: "skip", runs: &runs, undos: &undos, runErr: contractSkip{"n/a"}},
					&splitLogStep{id: "bad", runs: &runs, undos: &undos, runErr: boom},
					&splitLogStep{id: "late", runs: &runs, undos: &undos},
				},
			})

			if !errors.Is(result.Err, boom) {
				t.Fatalf("Err = %v, want the apply failure", result.Err)
			}
			if !reflect.DeepEqual(log, tt.wantLog) {
				t.Fatalf("log = %v, want %v", log, tt.wantLog)
			}
			if result.Rollback.Stage != tt.wantStage {
				t.Fatalf("Rollback.Stage = %q, want %q", result.Rollback.Stage, tt.wantStage)
			}
			if got := statuses(result.Rollback.Steps); len(got)+len(tt.wantRollback) != 0 && !reflect.DeepEqual(got, tt.wantRollback) {
				t.Fatalf("rollback statuses = %v, want %v", got, tt.wantRollback)
			}
			if tt.wantStage == "" && !reflect.DeepEqual(result.Rollback, pipeline.StageResult{}) {
				t.Fatalf("Rollback = %#v, want zero value", result.Rollback)
			}
		})
	}
}

// splitLogStep records runs and rollbacks in separate logs.
type splitLogStep struct {
	id     string
	runs   *[]string
	undos  *[]string
	runErr error
}

func (s *splitLogStep) ID() string { return s.id }
func (s *splitLogStep) Run() error {
	*s.runs = append(*s.runs, "run:"+s.id)
	return s.runErr
}
func (s *splitLogStep) Rollback() error {
	*s.undos = append(*s.undos, "rollback:"+s.id)
	return nil
}

func TestContractApplyFailureErrorIdentity(t *testing.T) {
	var log []string
	boom := errors.New("apply boom")
	undoErr := errors.New("restore failed")

	clean := pipeline.NewOrchestrator(pipeline.DefaultRollbackPolicy()).Execute(pipeline.StagePlan{
		Apply: []pipeline.Step{undoable("a", &log, nil, nil), plain("b", &log, boom)},
	})
	if clean.Err != boom || clean.Apply.Err != boom {
		t.Fatalf("with a clean rollback Err must be the apply error itself, got %#v", clean.Err)
	}

	dirty := pipeline.NewOrchestrator(pipeline.DefaultRollbackPolicy()).Execute(pipeline.StagePlan{
		Apply: []pipeline.Step{undoable("a", &log, nil, undoErr), plain("b", &log, boom)},
	})
	if got, want := dirty.Err.Error(), "apply boom\nrollback step \"a\": restore failed"; got != want {
		t.Fatalf("Err = %q, want %q", got, want)
	}
	if dirty.Apply.Err != boom {
		t.Fatalf("Apply.Err = %v, want the apply error itself", dirty.Apply.Err)
	}
}

func TestContractExplicitRollback(t *testing.T) {
	var log []string
	o := pipeline.NewOrchestrator(pipeline.RollbackPolicy{}, pipeline.WithTerminalCleanup(func() { log = append(log, "cleanup") }))
	result := o.Execute(pipeline.StagePlan{
		Prepare: []pipeline.Step{undoable("prep", &log, nil, nil)},
		Apply:   []pipeline.Step{undoable("a1", &log, nil, nil), plain("a2", &log, nil), undoable("a3", &log, nil, nil)},
	})
	if result.Err != nil {
		t.Fatalf("Execute error = %v", result.Err)
	}

	rollback := o.Rollback(result)
	want := []string{"run:prep", "run:a1", "run:a2", "run:a3", "rollback:a3", "rollback:a1", "cleanup"}
	if !reflect.DeepEqual(log, want) {
		t.Fatalf("log = %v, want %v (policy is ignored, prepare untouched, cleanup last)", log, want)
	}
	if rollback.Stage != pipeline.StageRollback || !rollback.Success {
		t.Fatalf("rollback = %#v", rollback)
	}
	if got, wantSteps := statuses(rollback.Steps), []string{"a3=rolled-back", "a1=rolled-back"}; !reflect.DeepEqual(got, wantSteps) {
		t.Fatalf("statuses = %v, want %v", got, wantSteps)
	}
	o.Finish()
	if len(log) != len(want) {
		t.Fatalf("cleanup ran again: %v", log)
	}
}

func TestContractFinishIsNilSafe(t *testing.T) {
	var none *pipeline.Orchestrator
	none.Finish()
	pipeline.NewOrchestrator(pipeline.DefaultRollbackPolicy()).Finish()
	pipeline.NewOrchestrator(pipeline.DefaultRollbackPolicy(), pipeline.WithTerminalCleanup(nil), pipeline.WithProgressFunc(nil)).Finish()
}

func TestContractOptionsApplyInOrder(t *testing.T) {
	var log []string
	boom := errors.New("boom")
	o := pipeline.NewOrchestrator(pipeline.RollbackPolicy{},
		pipeline.WithFailurePolicy(pipeline.ContinueOnError),
		pipeline.WithFailurePolicy(pipeline.StopOnError),
	)
	o.Execute(pipeline.StagePlan{Apply: []pipeline.Step{plain("a", &log, boom), plain("b", &log, nil)}})
	if want := []string{"run:a"}; !reflect.DeepEqual(log, want) {
		t.Fatalf("log = %v, want %v (last option wins)", log, want)
	}
}

func TestContractOrchestratorNoProgressDuringRollback(t *testing.T) {
	var log []string
	var events []string
	o := pipeline.NewOrchestrator(pipeline.DefaultRollbackPolicy(), pipeline.WithProgressFunc(func(e pipeline.ProgressEvent) {
		events = append(events, string(e.Stage)+"/"+e.StepID+"/"+string(e.Status))
	}))
	o.Execute(pipeline.StagePlan{Apply: []pipeline.Step{undoable("a", &log, nil, nil), plain("b", &log, errors.New("boom"))}})
	want := []string{"apply/a/running", "apply/a/succeeded", "apply/b/running", "apply/b/failed"}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %v, want %v", events, want)
	}
}
