// Package pipeline runs ordered prepare and apply steps on the calling
// goroutine and compensates completed apply steps when apply fails.
package pipeline

import (
	"errors"
	"fmt"
	"time"
)

// Stage names a phase of an execution.
type Stage string

const (
	StagePrepare  Stage = "prepare"
	StageApply    Stage = "apply"
	StageRollback Stage = "rollback"
)

// Step is one unit of work. ID is expected to be constant.
type Step interface {
	ID() string
	Run() error
}

// RollbackStep is a Step that can undo its own Run.
type RollbackStep interface {
	Step
	Rollback() error
}

// FailurePolicy decides whether a stage goes on after a failed step.
type FailurePolicy int

const (
	StopOnError FailurePolicy = iota
	ContinueOnError
)

// StepStatus is the state of a step as shown to users.
type StepStatus string

const (
	StepStatusPending    StepStatus = "pending"
	StepStatusRunning    StepStatus = "running"
	StepStatusSucceeded  StepStatus = "succeeded"
	StepStatusFailed     StepStatus = "failed"
	StepStatusRolledBack StepStatus = "rolled-back"
	StepStatusSkipped    StepStatus = "skipped"
)

// ProgressEvent reports a step starting or reaching its final status.
type ProgressEvent struct {
	StepID string
	Stage  Stage
	Status StepStatus
	Err    error
}

// ProgressFunc receives progress events synchronously.
type ProgressFunc func(ProgressEvent)

// StagePlan holds the steps of one execution.
type StagePlan struct {
	Prepare []Step
	Apply   []Step
}

// StepResult records one step that ran.
type StepResult struct {
	StepID     string
	Status     StepStatus
	StartedAt  time.Time
	FinishedAt time.Time
	Err        error
}

// StageResult records one stage.
type StageResult struct {
	Stage   Stage
	Steps   []StepResult
	Success bool
	Err     error
}

// ExecutionResult records a whole execution. ManualActions is for callers.
type ExecutionResult struct {
	Prepare       StageResult
	Apply         StageResult
	Rollback      StageResult
	Err           error
	ManualActions []string
}

// Runner executes the steps of a single stage in order.
type Runner struct {
	FailurePolicy FailurePolicy
	OnProgress    ProgressFunc
}

// Run executes steps in slice order and returns one result per step that ran.
func (r Runner) Run(stage Stage, steps []Step) StageResult {
	result := StageResult{Stage: stage, Steps: make([]StepResult, 0, len(steps)), Success: true}
	var failures []error

	for _, step := range steps {
		id := step.ID()
		r.emit(ProgressEvent{StepID: id, Stage: stage, Status: StepStatusRunning})

		started := time.Now().UTC()
		err := step.Run()
		finished := time.Now().UTC()

		status := classify(err)
		result.Steps = append(result.Steps, StepResult{
			StepID: id, Status: status, StartedAt: started, FinishedAt: finished, Err: err,
		})
		r.emit(ProgressEvent{StepID: id, Stage: stage, Status: status, Err: err})

		if status != StepStatusFailed {
			continue
		}
		result.Success = false
		if r.FailurePolicy == StopOnError {
			result.Err = err
			return result
		}
		failures = append(failures, err)
	}

	result.Err = errors.Join(failures...)
	return result
}

func (r Runner) emit(event ProgressEvent) {
	if r.OnProgress != nil {
		r.OnProgress(event)
	}
}

// classify maps a step error to its final status. A skip is recognized
// structurally so that callers can use their own error types.
func classify(err error) StepStatus {
	if err == nil {
		return StepStatusSucceeded
	}
	var skip interface{ SkipReason() string }
	if errors.As(err, &skip) && skip.SkipReason() != "" {
		return StepStatusSkipped
	}
	return StepStatusFailed
}

// RollbackPolicy decides when Execute compensates on its own.
type RollbackPolicy struct {
	OnApplyFailure bool
}

// DefaultRollbackPolicy rolls back after an apply failure.
func DefaultRollbackPolicy() RollbackPolicy {
	return RollbackPolicy{OnApplyFailure: true}
}

// ShouldRollback reports whether a failure of stage calls for compensation.
func (p RollbackPolicy) ShouldRollback(stage Stage, err error) bool {
	return err != nil && stage == StageApply && p.OnApplyFailure
}

// ExecuteRollback compensates, newest first, every succeeded entry of steps
// whose step is found in stepIndex and implements RollbackStep. Every eligible
// step is attempted even after an earlier failure.
func ExecuteRollback(steps []StepResult, stepIndex map[string]Step) StageResult {
	return compensate(steps, func(i int) Step { return stepIndex[steps[i].StepID] })
}

// compensate is ExecuteRollback with the step lookup by result position.
func compensate(results []StepResult, stepAt func(int) Step) StageResult {
	result := StageResult{Stage: StageRollback, Success: true}
	var failures []error

	for i := len(results) - 1; i >= 0; i-- {
		if results[i].Status != StepStatusSucceeded {
			continue
		}
		step, ok := stepAt(i).(RollbackStep)
		if !ok {
			continue
		}
		entry := StepResult{StepID: step.ID(), Status: StepStatusRolledBack}
		if err := step.Rollback(); err != nil {
			entry.Status = StepStatusFailed
			entry.Err = err
			result.Success = false
			failures = append(failures, fmt.Errorf("rollback step %q: %w", entry.StepID, err))
		}
		result.Steps = append(result.Steps, entry)
	}

	result.Err = errors.Join(failures...)
	return result
}

// Orchestrator runs a StagePlan and owns its rollback and terminal cleanup.
// It must not be used from several goroutines at once.
type Orchestrator struct {
	rollbackPolicy RollbackPolicy
	failurePolicy  FailurePolicy
	onProgress     ProgressFunc
	cleanup        func()

	steps map[string]Step // every step seen, by ID; the later one wins
	apply []Step          // apply steps of the latest Execute, by position
}

// OrchestratorOption configures an Orchestrator.
type OrchestratorOption func(*Orchestrator)

// NewOrchestrator returns an orchestrator that stops apply on the first error
// unless an option says otherwise. Later options win.
func NewOrchestrator(policy RollbackPolicy, opts ...OrchestratorOption) *Orchestrator {
	o := &Orchestrator{rollbackPolicy: policy}
	for _, opt := range opts {
		opt(o)
	}
	return o
}

// WithFailurePolicy sets the failure policy of the apply stage only.
func WithFailurePolicy(policy FailurePolicy) OrchestratorOption {
	return func(o *Orchestrator) { o.failurePolicy = policy }
}

// WithProgressFunc sets the callback for prepare and apply events.
func WithProgressFunc(fn ProgressFunc) OrchestratorOption {
	return func(o *Orchestrator) { o.onProgress = fn }
}

// WithTerminalCleanup registers a function called at most once, on Finish.
func WithTerminalCleanup(cleanup func()) OrchestratorOption {
	return func(o *Orchestrator) { o.cleanup = cleanup }
}

// Execute runs prepare, then apply. A failed prepare gate stops everything
// without compensation; a failed apply is rolled back when the policy says so.
// The cleanup runs on every failure path, and is left to the caller on success.
func (o *Orchestrator) Execute(plan StagePlan) (result ExecutionResult) {
	o.remember(plan)

	// Also releases the cleanup when a step panics.
	succeeded := false
	defer func() {
		if !succeeded {
			o.Finish()
		}
	}()

	result.Prepare = Runner{OnProgress: o.onProgress}.Run(StagePrepare, plan.Prepare)
	if !result.Prepare.Success {
		result.Err = result.Prepare.Err
		return result
	}

	result.Apply = Runner{FailurePolicy: o.failurePolicy, OnProgress: o.onProgress}.Run(StageApply, plan.Apply)
	if result.Apply.Success {
		succeeded = true
		return result
	}

	result.Err = result.Apply.Err
	if o.rollbackPolicy.ShouldRollback(StageApply, result.Err) {
		result.Rollback = o.compensateApply(result.Apply.Steps)
		if !result.Rollback.Success {
			result.Err = errors.Join(result.Err, result.Rollback.Err)
		}
	}
	return result
}

// Rollback compensates the apply steps of a successful Execute whose caller
// failed later, whatever the rollback policy, and then runs the cleanup. It
// must not follow an Execute that already rolled back: the steps would be
// compensated twice.
func (o *Orchestrator) Rollback(result ExecutionResult) StageResult {
	defer o.Finish()
	return o.compensateApply(result.Apply.Steps)
}

// Finish runs the registered cleanup unless it already ran.
func (o *Orchestrator) Finish() {
	if o == nil || o.cleanup == nil {
		return
	}
	cleanup := o.cleanup
	o.cleanup = nil
	cleanup()
}

func (o *Orchestrator) remember(plan StagePlan) {
	if o.steps == nil {
		o.steps = make(map[string]Step, len(plan.Prepare)+len(plan.Apply))
	}
	for _, step := range plan.Prepare {
		o.steps[step.ID()] = step
	}
	for _, step := range plan.Apply {
		o.steps[step.ID()] = step
	}
	o.apply = plan.Apply
}

// compensateApply rolls back apply results. Results of the latest Execute
// line up with its apply steps by position, which picks the step that
// actually ran even when two steps share an ID; anything else is looked up
// by ID.
func (o *Orchestrator) compensateApply(results []StepResult) StageResult {
	if len(results) > len(o.apply) {
		return ExecuteRollback(results, o.steps)
	}
	return compensate(results, func(i int) Step {
		if step := o.apply[i]; step.ID() == results[i].StepID {
			return step
		}
		return o.steps[results[i].StepID]
	})
}
