# Package `internal/pipeline` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/pipeline`

## 1. Purpose

A small, generic step executor used by install and sync. A caller hands it two
ordered lists of steps ("prepare" gates, then "apply" mutations). The package
runs them one after another on the calling goroutine, records one result per
step, reports progress through an optional callback, and, when apply fails,
undoes the apply steps that completed, newest first. It knows nothing about
what a step does: no file, network, environment or process access of its own.

Imports: standard library only (`errors`, `fmt`, `time`). Keep it that way.

### Importers

| Importer | Identifiers used |
|---|---|
| `internal/cli/run.go` | `NewOrchestrator`, `Orchestrator`, `DefaultRollbackPolicy`, `WithFailurePolicy`, `ContinueOnError`, `WithProgressFunc`, `WithTerminalCleanup`, `ProgressFunc`, `StagePlan`, `Step`, `ExecutionResult`; methods `Execute`, `Rollback`, `Finish` |
| `internal/cli/sync.go` | `NewOrchestrator`, `DefaultRollbackPolicy`, `StagePlan`, `Step`, `ExecutionResult` |
| `internal/cli/retired_cleanup.go` | `StagePlan` |
| `internal/app/app.go` | `ExecutionResult`, `ProgressFunc` |
| `internal/tui/model.go` | `ExecutionResult`, `ProgressEvent`, `ProgressFunc`, `StepResult`, `StepStatus`, `StepStatusRunning`, `StepStatusSucceeded`, `StepStatusFailed`, `StepStatusSkipped` |
| `internal/tui/progress.go` | `ExecutionResult`, `StageResult`, `StepStatus`, `StepStatusSucceeded`, `StepStatusFailed`, `StepStatusRolledBack`, `StepStatusSkipped` |
| tests in `internal/cli`, `internal/app`, `internal/tui` | the above plus `StepStatusPending`; they build `ExecutionResult`, `StageResult`, `StepResult`, `ProgressEvent` as composite literals with field names, and define their own `Step` implementations |

Importers read and write every exported field listed in section 2, so all of
them must keep their names and types. Steps defined in `internal/cli` signal a
skip with their own error types that have a `SkipReason() string` method; the
package must recognize them structurally (3.2), not by a named type.

`Runner`, `Runner.Run`, `ExecuteRollback`, `RollbackPolicy.ShouldRollback`,
`Stage*` constants and `StopOnError` are used only inside the package and by
its own tests, but they are exported API and tested, so they stay.

## 2. Exported API

```go
type Stage string
const (
	StagePrepare  Stage = "prepare"
	StageApply    Stage = "apply"
	StageRollback Stage = "rollback"
)

type Step interface {
	ID() string
	Run() error
}

type RollbackStep interface {
	Step
	Rollback() error
}

type FailurePolicy int
const (
	StopOnError     FailurePolicy = 0 // the zero value
	ContinueOnError FailurePolicy = 1
)

type StepStatus string
const (
	StepStatusPending    StepStatus = "pending"
	StepStatusRunning    StepStatus = "running"
	StepStatusSucceeded  StepStatus = "succeeded"
	StepStatusFailed     StepStatus = "failed"
	StepStatusRolledBack StepStatus = "rolled-back"
	StepStatusSkipped    StepStatus = "skipped"
)

type ProgressEvent struct {
	StepID string
	Stage  Stage
	Status StepStatus
	Err    error
}
type ProgressFunc func(ProgressEvent)

type StagePlan struct {
	Prepare []Step
	Apply   []Step
}

type StepResult struct {
	StepID     string
	Status     StepStatus
	StartedAt  time.Time
	FinishedAt time.Time
	Err        error
}

type StageResult struct {
	Stage   Stage
	Steps   []StepResult
	Success bool
	Err     error
}

type ExecutionResult struct {
	Prepare       StageResult
	Apply         StageResult
	Rollback      StageResult
	Err           error
	ManualActions []string
}

type Runner struct {
	FailurePolicy FailurePolicy
	OnProgress    ProgressFunc
}
func (r Runner) Run(stage Stage, steps []Step) StageResult

type RollbackPolicy struct {
	OnApplyFailure bool
}
func DefaultRollbackPolicy() RollbackPolicy
func (p RollbackPolicy) ShouldRollback(stage Stage, err error) bool
func ExecuteRollback(steps []StepResult, stepIndex map[string]Step) StageResult

type Orchestrator struct { /* no exported fields */ }
type OrchestratorOption func(*Orchestrator)
func NewOrchestrator(policy RollbackPolicy, opts ...OrchestratorOption) *Orchestrator
func WithFailurePolicy(policy FailurePolicy) OrchestratorOption
func WithProgressFunc(fn ProgressFunc) OrchestratorOption
func WithTerminalCleanup(cleanup func()) OrchestratorOption
func (o *Orchestrator) Execute(plan StagePlan) ExecutionResult
func (o *Orchestrator) Rollback(result ExecutionResult) StageResult
func (o *Orchestrator) Finish()
```

Field order of the structs is not observable (all literals in the repository
are keyed) but keep it as shown. `Runner` has a value receiver and is used as
a composite literal. `OrchestratorOption` must stay a function type taking
`*Orchestrator`.

Existing internal tests (`package pipeline`) use no unexported identifier of
the implementation. They declare these package-level names, which new
non-test code must not define: `testStep`, `newTestStep`, `newRollbackStep`,
`fixtureSkip`. The contract tests are in `package pipeline_test`.

`StepStatusPending` is never produced by this package; the TUI uses it for
steps that have not started. `ExecutionResult.ManualActions` is never set by
this package; callers fill it.

## 3. Behavior

### 3.1 Step outcome classification

After a step's `Run` returns error `e`:

| `e` | Step status | Counts as failure |
|---|---|---|
| `nil` | `succeeded` | no |
| somewhere in its error tree (standard `errors.As` traversal, so wrapped with `%w` or joined both count) there is an error value with a method `SkipReason() string`, and that method returns a non-empty string | `skipped` | no |
| the same, but the reason is the empty string | `failed` | yes |
| anything else | `failed` | yes |

### 3.2 `Runner.Run(stage, steps)`

Runs `steps` in slice order, synchronously, one at a time. For each step:

1. If `OnProgress` is non-nil, call it with `{StepID, stage, running, nil}`
   before the step runs.
2. Take the current time in UTC, call `Run`, take the current time in UTC.
3. Append a `StepResult` with the step's ID, the two timestamps, the status
   from 3.1 and `Err` set to exactly the error `Run` returned (`nil` on
   success; the original, still-wrapped error for skipped and failed).
4. If `OnProgress` is non-nil, call it with the final status; `Err` is the
   step's error for `skipped` and `failed`, `nil` for `succeeded`.
5. A failed step under `StopOnError` ends the run immediately: later steps
   are neither run nor reported. Under `ContinueOnError` the run goes on.
   Skipped steps never stop the run.

Returned `StageResult`:

| Field | Value |
|---|---|
| `Stage` | the `stage` argument verbatim (any string) |
| `Steps` | one entry per step that ran, in order; **non-nil and empty** when nothing ran |
| `Success` | `true` unless at least one step failed |
| `Err`, no failure | `nil` (also when steps were skipped) |
| `Err`, `StopOnError` | the failing step's error itself (same value, `==` holds) |
| `Err`, `ContinueOnError` | `errors.Join` of all failures in step order, even when there is only one; text is the messages separated by `\n`; `errors.Is` finds each cause |

The zero `Runner` is usable: stop-on-error, no progress callback. Any
`FailurePolicy` value other than `StopOnError` behaves as continue.
A panic in a step or in the callback is not recovered (not pinned by a test).

Progress example, steps `a` (ok) and `b` (fails with "boom"), stage
`prepare`, continue-on-error: `prepare/a/running`, *a runs*,
`prepare/a/succeeded`, `prepare/b/running`, *b runs*, `prepare/b/failed`
with `Err = boom`.

### 3.3 `RollbackPolicy`

`DefaultRollbackPolicy()` returns `{OnApplyFailure: true}`.

`ShouldRollback(stage, err)` is true only when `err != nil`, `stage ==
StageApply` and `OnApplyFailure` is true.

| policy | stage | err | result |
|---|---|---|---|
| default | apply | non-nil | true |
| default | apply | nil | false |
| default | prepare / rollback / other | non-nil | false |
| `{false}` | apply | non-nil | false |

### 3.4 `ExecuteRollback(steps, stepIndex)`

Walks `steps` from last to first. An entry is compensated only when all hold:
its `Status` is `succeeded`; `stepIndex` has a step under its `StepID`; that
step implements `RollbackStep`. Other entries (failed, skipped, pending,
unknown ID, step without `Rollback`) are silently ignored and leave no trace
in the result. The same ID appearing twice is compensated twice.

Every eligible step's `Rollback` is called even after an earlier one failed.

Returned `StageResult`:

| Field | Value |
|---|---|
| `Stage` | `rollback` |
| `Steps` | one entry per `Rollback` call, in call order (reverse of input); **nil** when no call was made |
| each entry | `StepID` = what the step's own `ID()` returns (not the map key); `Status` = `rolled-back`, or `failed` with `Err` = the raw error from `Rollback`; timestamps are the zero time |
| `Success` | `true` unless at least one `Rollback` returned an error |
| `Err` | `nil`, or `errors.Join` of one error per failure, in call order, each formatted `rollback step "<id>": <cause>` (ID quoted with `%q`, cause wrapped) |

Example: results `a, b, c` all succeeded, `a` and `c` fail to roll back →
calls `c, b, a`; statuses `c=failed, b=rolled-back, a=failed`; error text
`rollback step "c": restore c\nrollback step "a": restore a`.

`nil` slice and `nil` map are fine. No progress events are emitted.

### 3.5 `NewOrchestrator` and options

Creates an orchestrator with the given rollback policy, stop-on-error for
apply, no progress callback and no cleanup. Options are applied in argument
order, so a later option of the same kind wins. `WithProgressFunc(nil)` and
`WithTerminalCleanup(nil)` are valid and mean "none".

- `WithFailurePolicy` affects the **apply** stage only.
- `WithProgressFunc` receives events from both prepare and apply.
- `WithTerminalCleanup` registers a function that the orchestrator calls at
  most once in its lifetime (see `Finish`).

### 3.6 `Execute(plan)`

1. Remember every step of `plan.Prepare` and `plan.Apply` by ID, for later
   rollback. The memory persists for the orchestrator's lifetime and across
   `Execute` calls. If two steps share an ID the one registered later
   (apply after prepare, later index after earlier) replaces the earlier one
   (hazard, not pinned; see section 6).
2. Run prepare with the rules of 3.2, **always stop-on-error** regardless of
   the configured failure policy, with the configured progress callback.
3. If prepare failed: run the cleanup (as `Finish`), return
   `{Prepare: <result>, Err: <prepare error itself>}`. `Apply` and `Rollback`
   are zero values (empty `Stage`, nil `Steps`, `Success == false`). Apply
   steps do not run and prepare steps are **never** rolled back, including
   the ones that succeeded before the gate refused.
4. Otherwise run apply with the configured failure policy.
5. If apply succeeded: return `{Prepare, Apply}` with `Err == nil` and a zero
   `Rollback`. The cleanup is **not** run; the caller owns calling `Finish`
   (or `Rollback`) later.
6. If apply failed: `Err` starts as the apply stage error (3.2). If
   `ShouldRollback(StageApply, err)` holds, `Rollback` = `ExecuteRollback`
   over the apply step results (prepare steps are not included); if that
   rollback is not successful, `Err` becomes `errors.Join(applyErr,
   rollbackErr)` (text: apply message, newline, rollback message). If the
   policy says no, `Rollback` stays the zero value. In both cases the cleanup
   then runs (after all compensation), and the result is returned.

| Situation | `Err` | `Rollback` | cleanup run by `Execute` |
|---|---|---|---|
| all good (also empty plan, also skipped steps only) | nil | zero value | no |
| prepare fails | the step error itself | zero value | yes |
| apply fails, policy on, rollback clean | apply error (stop: the step error itself; continue: the join) | stage `rollback`, success | yes |
| apply fails, policy on, a rollback fails | join of apply error and rollback error | stage `rollback`, not success, `Err` set | yes |
| apply fails, policy off | apply error | zero value | yes |

What gets compensated after an apply failure: every apply step whose status is
`succeeded` and that has a `Rollback` method, in reverse run order. With
continue-on-error this includes steps that ran after the failing one. Skipped
and failed steps are not compensated.

An empty plan yields two successful stage results with non-nil empty `Steps`.
A skipped prepare step does not block apply.

### 3.7 `Rollback(result)`

For a caller whose own later work failed after a successful `Execute`.
Performs `ExecuteRollback` over `result.Apply.Steps` using the remembered
steps, ignoring the rollback policy, then runs the cleanup (after the
compensation, and also if compensation panics), and returns the rollback
stage result. Prepare steps are untouched. Calling it after an `Execute`
that already rolled back would compensate the same steps again; callers must
not do that.

### 3.8 `Finish()`

Runs the registered cleanup if it has not run yet, and forgets it first, so
the cleanup is called at most once no matter how many times `Finish`,
`Execute` failure paths and `Rollback` are combined. No-op without a cleanup.
Safe on a nil `*Orchestrator`.

### 3.9 Concurrency and effects

No goroutines, no locks, no global state. An orchestrator must not be used
from several goroutines at once. The only environment access is the wall
clock. Step IDs are requested from the step several times per run today;
steps are expected to return a constant ID.

## 4. Data formats

None are read or written. The string constants in section 2 are shown to
users by the TUI and compared in importer tests, so their values are fixed.
Example of a result for apply steps `a` (ok, undoable) and `b` (fails with
"boom"), default policy:

```text
ExecutionResult{
  Prepare:  {Stage: "prepare", Steps: [], Success: true},
  Apply:    {Stage: "apply", Steps: [{a succeeded t0 t1}, {b failed t2 t3 Err: boom}], Success: false, Err: boom},
  Rollback: {Stage: "rollback", Steps: [{a rolled-back}], Success: true},
  Err:      boom,
}
```

## 5. Test inventory

`orchestrator_test.go` (`package pipeline`): prepare-then-apply order;
rollback of completed apply steps on failure; explicit `Rollback` after
success; disabled policy; `Runner` continue vs stop; progress events for
success and failure; continue-on-error with rollback; `ExecuteRollback`
attempts every step after a failure; apply and rollback errors both reachable
with `errors.Is`; orchestrator progress stages; prepare stops at the first
failed gate even under continue-on-error. Defines `testStep` and helpers.

`skip_test.go` (`package pipeline`): a wrapped skip error continues, is
reported as skipped with its error in the event, and a later ordinary failure
still stops.

`pipeline_contract_test.go` (`package pipeline_test`, added with this spec, 20
tests): constant values; `ShouldRollback` table; empty step lists; step result
fields and UTC timestamps; error identity under stop and join text under
continue; skip classification table; exact event sequence relative to `Run`;
`ExecuteRollback` selection, empty cases and error text; cleanup timing for
success, prepare failure, apply failure, explicit rollback; zero-value
`Apply`/`Rollback` results; nil-safe `Finish`; option order; no progress
during rollback.

File placement: no file of this package is named in `.deadcode-baseline.txt`
and no test names a source file. `scripts/deadcode-ratchet.sh` fails on new
unreachable functions, so `Runner.Run`, `ExecuteRollback` and
`ShouldRollback` must stay reachable from `Execute` (as today) or the ratchet
will flag them. `internal/gofmtcheck` requires gofmt-clean files.

Not pinned by any test (documented from reading and safe to change only as
section 6 says): panic propagation; duplicate step IDs; reuse of one
orchestrator for several `Execute` calls.

Untestable today: nothing in this package needs a missing seam. The clock is
read directly, so timestamps can only be bounded, not compared exactly.

## 6. Improvement notes

- Duplicate step IDs make rollback call the wrong step (the last one
  registered) once per succeeded result. Goal: compensate the step that
  actually ran, for example by remembering steps per stage position instead
  of by ID alone, while keeping `ExecuteRollback`'s map-based signature.
- A panic in an apply step skips both rollback and cleanup. Goal: decide
  explicitly; at minimum release the cleanup. Any change here is new
  behavior and needs its own test.
- `Rollback` after an `Execute` that already rolled back compensates twice.
  Goal: make the second call a no-op or document it at the call site.
- Ask each step for its ID once per run and reuse it for events and the
  result.
- Under continue-on-error a single failure is still wrapped in a join; this
  is observable only through `==`. Keep it unless importers are checked.
- The rollback result has no timestamps and emits no progress; adding them
  would be visible to the TUI, so treat it as a feature, not a refactor.
- Avoid rebuilding the step memory on every `Execute` when the same plan is
  executed once, which is the only pattern in the repository.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/pipeline/orchestrator_test.go` | deleted; covered by `internal/pipeline/pipeline_contract_test.go` |
| `internal/pipeline/skip_test.go` | deleted; covered by `internal/pipeline/pipeline_contract_test.go` |
