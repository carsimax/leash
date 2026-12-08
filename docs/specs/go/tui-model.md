# Package `internal/tui` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/tui`

Source files today: `model.go`, `progress.go`, `router.go`. Package name
`tui`. The subpackages `internal/tui/screens` and `internal/tui/styles` are
specified separately (`docs/specs/go/tui-screens-s1.md`,
`docs/specs/go/tui-screens-s2.md`, `docs/specs/go/tui-styles.md`); this
document cites them as "S1 3.x" and "S2 3.x" instead of repeating what a
screen function returns.

## 1. Purpose

The Bubble Tea model behind `lsh` with no arguments. It owns:

1. `Model`, its constructor `NewModel`, and the `tea.Model` methods `Init`,
   `Update`, `View`.
2. A screen state machine (section 3) over 26 screen values: the install
   flow (detection, plan, review, progress, completion), the upgrade, sync
   and upgrade+sync operations, Claude model configuration, backup
   management (restore, delete, rename, pin), managed uninstall, review mode,
   review store reset, and the pre-welcome update prompt.
3. The asynchronous commands that call the operations `internal/app` injects
   as function fields, and the messages they return.
4. A lossless install progress stream between the pipeline goroutine and the
   model (section 4.3).
5. `ProgressState` (section 4.1) and the static back/forward route table
   (section 4.2).

All side effects go through injected function fields or package variables
that tests replace (section 5). The model itself never writes files; the
one direct process effect is opening a browser and the binary removal of the
full-remove uninstall, both behind replaceable variables.

Dependencies:

| Package | Used for |
|---|---|
| `github.com/charmbracelet/bubbletea` (`tea`) | `Model`, `Msg`, `Cmd`, `KeyMsg`, `KeyType` values (`KeyEnter`, `KeyEsc`, `KeyBackspace`, `KeyLeft`, `KeyRight`, `KeyRunes`), `WindowSizeMsg`, `Quit`, `Batch`, `Sequence`, `Tick` |
| `internal/tui/screens` | every renderer and option list named in section 3 and 3.12; `ClaudeModelPickerState`, `ClaudeModePhaseList`, `NewClaudeModelPickerStateFromPhaseAssignments`, `HandleClaudeModelPickerNav`, `ClaudeModelPickerOptionCount`, `BackupMaxVisible`, `CompletePayload`, `FailedStep`, `MissingDep`, `UpdateInfo`, `InstallProgress`, `ProgressItem`, `SpinnerChar`, `ReviewStoreResetConfirmDefaultCursor`, `ReviewStoreResetConfirmOptions`, `ReviewStoreResetConfirmOptionCount`, `ReviewModeOptions`, `UpdatePromptOptions`, `UninstallModeOptions`, `UninstallAgentOptions`, `UninstallComponentOptions`, `WelcomeOptions`, `DetectionOptions`, `DependencyTreeOptions`, `ReviewOptions` |
| `internal/update` | `UpdateResult`, `CheckState` (`CheckCompleted`, `CheckSkipped`, `CheckUnsuccessful`), `CheckFailed`, `UpdateAvailable`, `UpdateCheckTTL` (6 h), `CheckAll` (default of `updateCheckFn`), `CheckAllWithCooldownReport`, `HasUpdates`, `UpdateSummaryLine` |
| `internal/update/upgrade` | `UpgradeReport` (`ExitRequested` read) |
| `internal/pipeline` | `ExecutionResult`, `StageResult`, `StepResult`, `StepStatus` and its six values, `ProgressEvent`, `ProgressFunc` |
| `internal/planner` | `ResolvedPlan`, `ReviewPayload`, `BuildReviewPayload`, `NewResolver(MVPGraph()).Resolve` |
| `internal/model` | `Selection`, `SyncOverrides`, `AgentID`, `AgentClaudeCode`, `ComponentID`, `ComponentEngram`, `DefaultComponents`, `PersonaNeutral`, `PresetFullGentleman`, `CommunityToolID`, `CommunityToolCodeGraph`, `ClaudeModelAlias`, `ClaudeEffort`, `ClaudePhaseAssignment` (`Valid`), `ClaudePhaseAssignmentsFromLegacy`, `UninstallMode` and its four values, `EngramUninstallScope` (`EngramUninstallScopeGlobal`, `EngramUninstallScopeProject`) |
| `internal/state` | `InstallState` (`ClaudeModelAssignments`, `ClaudePhaseAssignments`), `ClaudePhaseAssignmentState` |
| `internal/agents` | `SelectionScopeFromInstallState`, `SelectionScopeConfigured` |
| `internal/catalog` | `AllAgents` |
| `internal/system` | `DetectionResult` (`Configs`, `Dependencies`, `System.Profile`), `PlatformProfile` |
| `internal/backup` | `Manifest` |
| `internal/components/uninstall` (imported as `componentuninstall`) | `Result` |
| `internal/reviewtransaction` | `StoreResetReport` (`Schema` read), `RDDModeStatus` (`Global` read), `RDDModeOn` |
| `internal/cli` | `ReviewModeStatus`, `SetGlobalReviewMode` (defaults of two function fields) |
| standard library | `os.Getwd`, `os.Stat`, `os.Executable`, `os.Remove`, `os.UserHomeDir`, `os.Getenv`, `exec.Command`, `context`, `time`, `sync.Mutex`, `fmt.Println` |

### Importers and the identifiers they use

| Importer | Identifiers |
|---|---|
| `internal/app/tui.go` | `NewModel`; assigns the fields `ExecuteFn`, `RestoreFn`, `DeleteBackupFn`, `RenameBackupFn`, `TogglePinFn`, `ListBackupsFn`, `UpgradeFn`, `SyncFn`, `SyncDetailedFn`, `UninstallFn`, `UninstallWithEngramScopeFn`, `ReviewStoreResetSurveyFn`, `ReviewStoreResetFn`; names the types `UpgradeFunc`, `SyncFunc`, `SyncDetailedFunc`, `UninstallFunc`, `UninstallWithEngramScopeFunc`, `ReviewStoreResetFunc`; runs the model in a `tea.Program` |
| `internal/app/parity_test.go` | `NewModel(detection, "dev")` and `Model.Selection`, which must deep-equal the selection the CLI install builds from no flags |

`internal/app` leaves `ReviewModeCwdFn`, `ReviewModeStatusFn` and
`ReviewModeSetGlobalFn` at the defaults `NewModel` sets.

## 2. Exported API

### 2.1 Screens

```go
type Screen int

const (
	ScreenUnknown Screen = iota          // 0
	ScreenWelcome                        // 1
	ScreenDetection                      // 2
	ScreenClaudeModelPicker              // 3
	ScreenDependencyTree                 // 4
	ScreenReview                         // 5
	ScreenInstalling                     // 6
	ScreenComplete                       // 7
	ScreenBackups                        // 8
	ScreenRestoreConfirm                 // 9
	ScreenRestoreResult                  // 10
	ScreenDeleteConfirm                  // 11
	ScreenDeleteResult                   // 12
	ScreenRenameBackup                   // 13
	ScreenUpgrade                        // 14
	ScreenSync                           // 15
	ScreenUpgradeSync                    // 16
	ScreenUninstallMode                  // 17
	ScreenUninstall                      // 18
	ScreenUninstallComponents            // 19
	ScreenUninstallEngramScope           // 20
	ScreenUninstallConfirm               // 21
	ScreenUninstallResult                // 22
	ScreenUpdatePrompt                   // 23
	ScreenReviewStoreResetConfirm        // 24
	ScreenReviewStoreResetResult         // 25
	ScreenReviewMode                     // 26
)
```

The numeric values and order are part of the contract (tests iterate
`ScreenWelcome..ScreenReviewMode`).

### 2.2 Messages

```go
type TickMsg time.Time

type StepProgressMsg struct {
	RunID  uint64
	StepID string
	Status pipeline.StepStatus
	Err    error
}
type PipelineDoneMsg struct {
	RunID  uint64
	Result pipeline.ExecutionResult
}
type BackupRestoreMsg struct{ Err error }
type UpdateCheckResultMsg struct {
	Results []update.UpdateResult
	State   update.CheckState
	Forced  bool // true when produced by a zero-TTL (forced) check
}
type UpgradeDoneMsg struct {
	Report upgrade.UpgradeReport
	Err    error
}
type SyncDoneMsg struct {
	Files         []string
	ManualActions []string
	Err           error
}
type UninstallDoneMsg struct {
	Result    componentuninstall.Result
	Err       error
	SyncFiles []string // set only by the clean-install mode
	SyncErr   error    // set only by the clean-install mode
}
type UpgradePhaseCompletedMsg struct {
	Report upgrade.UpgradeReport
	Err    error
}
type ReviewStoreResetSurveyedMsg struct {
	Report reviewtransaction.StoreResetReport
	Err    error
}
type ReviewStoreResetDoneMsg struct {
	Report reviewtransaction.StoreResetReport // filled even when Err != nil
	Err    error
}
type ReviewModeLoadedMsg struct {
	Status reviewtransaction.RDDModeStatus
	Err    error
}
type ReviewModeUpdatedMsg struct {
	Status reviewtransaction.RDDModeStatus
	Err    error
}
type InstallReviewModePersistedMsg struct {
	Status reviewtransaction.RDDModeStatus
	Err    error
}
```

### 2.3 Function types

```go
type UpgradeFunc func(ctx context.Context, results []update.UpdateResult) upgrade.UpgradeReport
type SyncFunc func(overrides *model.SyncOverrides) ([]string, error)
type SyncDetailedFunc func(overrides *model.SyncOverrides) ([]string, []string, error)
type UninstallFunc func(agentIDs []model.AgentID, componentIDs []model.ComponentID) (componentuninstall.Result, error)
type UninstallWithEngramScopeFunc func(agentIDs []model.AgentID, componentIDs []model.ComponentID, engramScope model.EngramUninstallScope) (componentuninstall.Result, error)
type ExecuteFunc func(selection model.Selection, resolved planner.ResolvedPlan, detection system.DetectionResult, onProgress pipeline.ProgressFunc) pipeline.ExecutionResult
type RestoreFunc func(manifest backup.Manifest) error
type ReviewStoreResetFunc func() (reviewtransaction.StoreResetReport, error)
type DeleteBackupFunc func(manifest backup.Manifest) error
type RenameBackupFunc func(manifest backup.Manifest, newDescription string) error
type ListBackupsFn func() []backup.Manifest
```

Contracts the model relies on:

| Type | Called from | Contract |
|---|---|---|
| `UpgradeFunc` | upgrade command, upgrade phase of upgrade+sync | Receives `context.Background()` and the model's `UpdateResults` captured when the command was built. Its report is wrapped as is; `ExitRequested` quits the program. |
| `SyncFunc` | sync command (when no detailed function), upgrade+sync sync phase, clean-install uninstall | Returns changed file paths and an error. `overrides` is the queued model assignment set or nil. |
| `SyncDetailedFunc` | sync command and upgrade+sync sync phase; preferred over `SyncFunc` whenever non-nil | Also returns manual actions (shown on the sync screens). Never used by the clean-install uninstall. |
| `UninstallFunc`, `UninstallWithEngramScopeFunc` | uninstall command | Receive copies of the selected agent and component slices. |
| `ExecuteFunc` | install command, in a goroutine | Calls `onProgress` for each step event, any number of times, from any goroutine, then returns the final result. |
| `RestoreFunc`, `DeleteBackupFunc`, `RenameBackupFunc`, `TogglePinFn` | restore runs in a command; delete, rename and pin run synchronously inside `Update` | Return an error or nil. |
| `ListBackupsFn` | synchronously inside `Update` after pin, rename, restore/delete result | Returns the fresh list. |
| `ReviewStoreResetFunc` | survey and reset commands | Survey is read-only; reset is destructive. |

### 2.4 Model

```go
type Model struct {
	Screen         Screen
	PreviousScreen Screen
	Width          int
	Height         int
	Cursor         int
	Version        string
	SpinnerFrame   int

	Selection         model.Selection
	Detection         system.DetectionResult
	DependencyPlan    planner.ResolvedPlan
	Review            planner.ReviewPayload
	Progress          ProgressState
	Execution         pipeline.ExecutionResult
	Backups           []backup.Manifest
	ClaudeModelPicker screens.ClaudeModelPickerState
	Err               error

	SelectedBackup   backup.Manifest
	RestoreErr       error
	DeleteErr        error
	PinErr           error
	BackupScroll     int
	BackupRenameText string
	BackupRenamePos  int // rune index into BackupRenameText

	ExecuteFn      ExecuteFunc
	RestoreFn      RestoreFunc
	DeleteBackupFn DeleteBackupFunc
	RenameBackupFn RenameBackupFunc
	TogglePinFn    func(manifest backup.Manifest) error
	ListBackupsFn  ListBackupsFn

	UpdateResults    []update.UpdateResult
	UpdateCheckDone  bool
	UpdateCheckState update.CheckState

	// unexported: pipelineRunning bool, installRunID uint64,
	// progressRun *installProgressRun (section 5)

	UpgradeReport     *upgrade.UpgradeReport // nil: not run yet or running
	SyncFiles         []string
	SyncManualActions []string
	SyncErr           error
	UpgradeFn         UpgradeFunc
	SyncFn            SyncFunc
	SyncDetailedFn    SyncDetailedFunc

	ModelConfigMode      bool
	PendingSyncOverrides *model.SyncOverrides
	OperationRunning     bool
	OperationMode        string // "", "upgrade", "sync", "upgrade-sync", "uninstall"
	HasSyncRun           bool
	UpgradeErr           error

	UninstallMode                        model.UninstallMode
	UninstallAgents                      []model.AgentID
	UninstallComponents                  []model.ComponentID
	UninstallEngramScopeSelected         bool
	UninstallEngramProjectScopeAvailable bool
	UninstallEngramScope                 model.EngramUninstallScope
	UninstallResult                      componentuninstall.Result
	UninstallErr                         error
	SyncCleanInstallFiles                []string
	SyncCleanInstallErr                  error
	UninstallFn                          UninstallFunc
	UninstallWithEngramScopeFn           UninstallWithEngramScopeFunc

	ReviewStoreResetSurveyFn  ReviewStoreResetFunc
	ReviewStoreResetFn        ReviewStoreResetFunc
	ReviewStoreResetReport    reviewtransaction.StoreResetReport
	ReviewStoreResetSurveyErr error
	ReviewStoreResetErr       error

	ReviewModeCwdFn       func() (string, error)
	ReviewModeStatusFn    func(context.Context, string) (reviewtransaction.RDDModeStatus, error)
	ReviewModeSetGlobalFn func(context.Context, string, bool) (reviewtransaction.RDDModeStatus, error)
	ReviewModeStatus      reviewtransaction.RDDModeStatus
	ReviewModeErr         error

	InstallReviewModePersisting bool
	InstallReviewModePersistErr error
}

func NewModel(detection system.DetectionResult, version string, installState ...state.InstallState) Model
func (m Model) Init() tea.Cmd
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) // the returned tea.Model is always a Model value
func (m Model) View() string
```

Field order above is the current order; tests use field names only. The
model is a value type: every handler works on a copy and returns it.

**`NewModel(detection, version, installState...)`**. Only the first
`installState` is read; absent means the zero state. Result, every other
field zero:

| Field | Value |
|---|---|
| `Screen` | `ScreenWelcome` |
| `Version` | `version` |
| `Selection` | `Agents: [AgentClaudeCode]`, `Persona: PersonaNeutral`, `Preset: PresetFullGentleman`, `Components: model.DefaultComponents()`, `CommunityTools: [CommunityToolCodeGraph]`, `ClaudeModelAssignments`, `ClaudePhaseAssignments` as below; all other selection fields zero |
| `Detection` | `detection` |
| `UninstallAgents` | preselected agents (below) |
| `UninstallComponents` | the IDs of `screens.UninstallComponentOptions()` in order |
| `UninstallEngramScope` | `EngramUninstallScopeGlobal` |
| `ReviewModeCwdFn` | `os.Getwd` |
| `ReviewModeStatusFn` | `cli.ReviewModeStatus` |
| `ReviewModeSetGlobalFn` | `cli.SetGlobalReviewMode` |
| `Progress` | `NewProgressState(["Install dependencies", "Configure selected agents", "Inject ecosystem components"])` |

`ClaudeModelAssignments`: nil when the state's map is empty; otherwise each
entry converted to `model.ClaudeModelAlias` unchanged (no validation).
`ClaudePhaseAssignments`: nil when the state's map is empty; otherwise each
entry converted to `ClaudePhaseAssignment{Model, Effort}` and kept only when
`Valid()` (a non-empty map can therefore become an empty, non-nil map).

Preselected agents: let `scope = agents.SelectionScopeFromInstallState(state)`.
If `scope.Mode == agents.SelectionScopeConfigured` the result is
`scope.AgentIDs` as is (an empty configured list stays empty). Otherwise the
detected agents (below) when there is at least one; otherwise the IDs of
`catalog.AllAgents()` in order.

Detected agents: for each `detection.Configs` entry with `Exists`, in order,
whose `Agent` trimmed of spaces equals `"claude-code"`, one
`AgentClaudeCode`. The result is a non-nil, possibly empty slice; other agent
names are ignored.

**`Init()`** returns the update-check command with TTL `update.UpdateCheckTTL`
(section 3.3).

## 3. State machine

### 3.1 Conventions

- `setScreen(next)`: `PreviousScreen = Screen`, `Screen = next`,
  `Cursor = 0`; then: `next == ScreenUpdatePrompt` → `Cursor = 2`;
  `next == ScreenBackups` → `BackupScroll = 0`, `PinErr = nil`;
  `next == ScreenUninstallMode` → refresh Engram scope (3.10). Every screen
  change in this document goes through `setScreen` unless it says
  otherwise.
- "tick": the spinner command. When the environment variable
  `LSH_NO_ANIMATION` equals exactly `"1"` the tick is a nil command;
  otherwise `tea.Tick(100ms)` producing `TickMsg(time)`. `tea.Batch` drops
  nil commands, so with animations off a batch of tick and X behaves as X.
- "quit": the command is `tea.Quit`.
- Key strings are `tea.KeyMsg.String()`: `"enter"`, `"esc"`, `"up"`,
  `"down"`, `" "` (the space key), `"ctrl+c"`, and runes such as `"q"`,
  `"j"`, `"k"`, `"r"`, `"d"`, `"p"`, `"u"`, `"v"`, `"c"`.
- Reset helpers (all return the model; all set `Cursor = 0` and
  `OperationRunning = false`, `OperationMode = ""` where listed):

| Helper | Clears |
|---|---|
| reset-operation | `UpgradeReport = nil`, `UpgradeErr`, `SyncFiles`, `SyncManualActions`, `SyncErr` (nil), `HasSyncRun = false`, `OperationRunning = false`, `OperationMode = ""`, `PendingSyncOverrides = nil`, `Cursor = 0` |
| reset-sync | the same except `UpgradeReport`, `UpgradeErr` and `PendingSyncOverrides` are kept |
| reset-uninstall | `UninstallMode = UninstallModePartial`, `UninstallAgents = detected agents` (section 2.4; not the preselection), `UninstallComponents` = default list, `UninstallEngramScopeSelected = false`, `UninstallEngramProjectScopeAvailable = false`, `UninstallEngramScope = Global`, `UninstallResult = {}`, `UninstallErr`, `SyncCleanInstallFiles`, `SyncCleanInstallErr` (nil), `OperationRunning = false`, `OperationMode = ""`, `Cursor = 0` |
| reset-review-store | `OperationRunning = false`, `ReviewStoreResetReport = {}`, `ReviewStoreResetSurveyErr`, `ReviewStoreResetErr` (nil), `Cursor = 0` |

- "finish backup result(clearDelete)": when `ListBackupsFn` is non-nil
  `Backups = ListBackupsFn()`; when `clearDelete`, `DeleteErr = nil`; then
  `setScreen(ScreenBackups)`. `RestoreErr` is never cleared.

### 3.2 `Update` dispatch

Messages not listed here return the model unchanged and a nil command.

| Message | Guard | Effect | Command |
|---|---|---|---|
| `tea.WindowSizeMsg` | none | `Width`, `Height` from the message; nothing else (cursor, screen kept) | nil |
| `TickMsg` | see 3.4 | | |
| `ReviewStoreResetSurveyedMsg` | `Screen == ScreenReviewStoreResetConfirm`, else dropped | `OperationRunning = false`, `ReviewStoreResetReport = Report`, `ReviewStoreResetSurveyErr = Err`, `Cursor = screens.ReviewStoreResetConfirmDefaultCursor(Report, Err)` (1 when the list is Delete/Cancel, else 0) | nil |
| `ReviewModeLoadedMsg` | `Screen == ScreenReviewMode` | `OperationRunning = false`, `ReviewModeStatus = Status`, `ReviewModeErr = Err`; when `Err != nil`, `ReviewModeStatus` becomes the zero value | nil |
| `ReviewModeUpdatedMsg` | `Screen == ScreenReviewMode` | `OperationRunning = false`, `ReviewModeErr = Err`. On error: stay, status kept. On success: `ReviewModeStatus = Status`, go to `ScreenWelcome` | nil |
| `InstallReviewModePersistedMsg` | `Screen == ScreenInstalling` | `InstallReviewModePersisting = false`, `InstallReviewModePersistErr = Err`. On error also: progress log `FAILED: save global review mode — <err>` and append to `Execution.ManualActions` the line ``review mode was not saved. Retry with `lsh review mode enable --scope global`.`` | nil |
| `ReviewStoreResetDoneMsg` | **none** (handled on every screen) | `OperationRunning = false`, `ReviewStoreResetReport = Report`, `ReviewStoreResetErr = Err`, go to `ScreenReviewStoreResetResult` | nil |
| `StepProgressMsg` | 3.6 | | |
| `PipelineDoneMsg` | 3.6 | | |
| `BackupRestoreMsg` | `Screen == ScreenRestoreConfirm` | `OperationRunning = false`, `RestoreErr = Err`, go to `ScreenRestoreResult` (success or failure) | nil |
| `UpdateCheckResultMsg` | none | 3.3 | |
| `UpgradeDoneMsg` | `Screen` is `ScreenUpgrade` or `ScreenUpdatePrompt` | 3.5 | |
| `SyncDoneMsg` | `Screen` is `ScreenSync` or `ScreenUpgradeSync` | `OperationRunning = false`, `SyncFiles = Files`, `SyncManualActions = ManualActions`, `SyncErr = Err`, `HasSyncRun = true`, `PendingSyncOverrides = nil`; screen kept | nil |
| `UninstallDoneMsg` | `Screen == ScreenUninstallConfirm` | `OperationRunning = false`, `UninstallResult`, `UninstallErr`, `SyncCleanInstallFiles = SyncFiles`, `SyncCleanInstallErr = SyncErr`, go to `ScreenUninstallResult` | nil |
| `UpgradePhaseCompletedMsg` | `Screen == ScreenUpgradeSync` | 3.5 (`OperationRunning` stays true) | |
| `tea.KeyMsg` | | `ScreenRenameBackup` → rename input (3.9); every other screen → key handling (3.7) | |

A dropped message leaves the model entirely unchanged and returns nil.

### 3.3 Update check

The update-check command with a TTL captures `Version`,
`Detection.System.Profile` and the home directory (`os.UserHomeDir()`; if
that fails or is empty, `$HOME`; else `""`). When run it calls
`update.CheckAllWithCooldownReport(ctx, version, profile, home, ttl, tuiNowFn, updateCheckFn)`
with a 10-second timeout context and returns
`UpdateCheckResultMsg{Results, State, Forced: ttl == 0}`. TTL 0 is the
"forced" check.

`UpdateCheckResultMsg` handling, on any screen:

1. `UpdateResults = Results`, `UpdateCheckDone = true`,
   `UpdateCheckState = State`; if any result has status `update.CheckFailed`,
   `UpdateCheckState = CheckUnsuccessful`.
2. If `!Forced`, the state is `CheckSkipped` or `CheckUnsuccessful`, and the
   screen is `ScreenUpgrade` or `ScreenUpgradeSync`: `UpdateCheckDone = false`
   and the command is batch(tick, forced check). Stop.
3. If `update.HasUpdates(UpdateResults)` and the screen is `ScreenWelcome`:
   go to `ScreenUpdatePrompt` (cursor 2).
4. Command nil.

A forced result never re-triggers a check.

### 3.4 `TickMsg`

First match wins; "advance" means `SpinnerFrame = (SpinnerFrame + 1) % 10`
and the command is the next tick.

| Condition | Result |
|---|---|
| `LSH_NO_ANIMATION == "1"` | unchanged, nil |
| `Screen == ScreenInstalling` and not `Progress.Done()` | advance |
| `OperationRunning`, or (`Screen` is `ScreenUpgrade` or `ScreenUpgradeSync`) and not `UpdateCheckDone` | advance |
| `Screen == ScreenUpdatePrompt` and not `UpdateCheckDone` | advance |
| otherwise | unchanged, nil |

### 3.5 Upgrade, sync and upgrade+sync results

`UpgradeDoneMsg` (on `ScreenUpgrade` or `ScreenUpdatePrompt`):
`OperationRunning = false`, `UpgradeErr = Err`. When `Err == nil`:
`UpgradeReport` = pointer to a copy of `Report`; if `Report.ExitRequested`
the command is quit and nothing else changes (results are kept). Otherwise
(success without exit, or error): `UpdateResults = nil`,
`UpdateCheckDone = false`, command = `Init()` (the non-forced check). On
error `UpgradeReport` is left as it was. The screen does not change.

`UpgradePhaseCompletedMsg` (on `ScreenUpgradeSync`): identical to the above
except `OperationRunning` is not touched (stays true until the sync phase's
`SyncDoneMsg`).

Commands that produce them:

- Upgrade command: `UpgradeFn` and `UpdateResults` captured when built.
  Nil function → `UpgradeDoneMsg{Err: "upgrade function not configured"}`;
  otherwise `UpgradeDoneMsg{Report: UpgradeFn(context.Background(), results)}`.
- Sync command (with overrides `o`): `SyncDetailedFn` non-nil →
  `SyncDoneMsg{Files, ManualActions, Err}` from it; else `SyncFn` nil →
  `SyncDoneMsg{Err: "sync function not configured"}`; else
  `SyncDoneMsg{Files, Err}` from `SyncFn(o)`.
- Upgrade+sync command: `tea.Sequence(upgradePhase, syncPhase)`. The upgrade
  phase behaves like the upgrade command but returns
  `UpgradePhaseCompletedMsg` (same error text). The sync phase is the sync
  command with nil overrides. The sync phase runs whatever the upgrade
  outcome.

### 3.6 Install pipeline messages

**Starting** (Enter on `ScreenReview` cursor 0, 3.8): `Err = nil`, go to
`ScreenInstalling`, `SpinnerFrame = 0`. Labels, in order:
`prepare:check-dependencies`, `prepare:backup-snapshot`,
`apply:rollback-restore`, then `agent:<id>` for each `DependencyPlan.Agents`,
`community-tool:<id>` for each `Selection.CommunityTools`,
`component:<id>` for each `DependencyPlan.OrderedComponents`.
`Progress = NewProgressState(labels)`, `Progress.Start(0)`, log
`starting installation`.

- `ExecuteFn == nil`: command = tick. Manual step-through mode (3.8).
- Otherwise: `pipelineRunning = true`, `installRunID++`, a new progress run
  is stored in `progressRun`. Command = batch(pipeline, tick, read-next),
  where *pipeline* calls `ExecuteFn(Selection, DependencyPlan, Detection,
  onProgress)` with values captured at start, publishes each progress event
  into the run, completes the run with the result and yields no message;
  *read-next* returns the next message of the run for the current run ID
  (4.3).

**`StepProgressMsg`**:

1. Dropped unless `Screen == ScreenInstalling`.
2. When `RunID != 0`, dropped unless `progressRun != nil`,
   `RunID == installRunID` and `pipelineRunning`.
3. Find the first progress item whose label equals `StepID`. Not found and
   `StepID != ""`: append `ProgressItem{Label: StepID, Status: "pending",
   Nested: true}` and use it. Not found and empty: no change, command =
   read-next.
4. By status: running → `Start(idx)`, log `running: <id>`; succeeded →
   `Mark(idx, "succeeded")`, log `done: <id>`; skipped → `Mark(idx,
   "skipped")`, log `skipped: <id> — <reason>` (reason = `Err.Error()` or
   `unsupported`); failed → `Mark(idx, "failed")`, log
   `FAILED: <id> — <msg>` (msg = `Err.Error()` or `unknown error`); pending
   and rolled-back → no change (a new nested item is still added).
5. Command = read-next for the stored run and run ID, or nil when
   `progressRun` is nil.

**`PipelineDoneMsg`** (no screen guard):

1. When `RunID != 0`, dropped unless `progressRun != nil`,
   `RunID == installRunID` and `pipelineRunning`.
2. `Execution = Result`, `pipelineRunning = false`, `progressRun = nil`.
3. `Progress = ProgressFromExecution(Result)`; its logs are replaced by a
   copy of the previous logs; then every previous item with `Nested == true`
   whose label is not already in the new list is appended (in order, as it
   was).
4. For each failed step with a non-nil error in `Result.Prepare.Steps` then
   `Result.Apply.Steps` (not rollback): log `FAILED: <id> — <err>`.
5. `Result.Err != nil`: log `pipeline completed with errors`; command nil.
6. Otherwise: log `pipeline completed successfully`,
   `InstallReviewModePersisting = true`, `InstallReviewModePersistErr = nil`,
   log `enabling global review mode`; command = persist-review-mode:
   `ReviewModeCwdFn()`; its error → `InstallReviewModePersistedMsg{Err}`;
   nil `ReviewModeSetGlobalFn` → `Err: "review mode update is not available
   in this build"`; else `InstallReviewModePersistedMsg{Status, Err}` from
   `ReviewModeSetGlobalFn(context.Background(), cwd, true)`.

### 3.7 Key handling (every screen except `ScreenRenameBackup`)

Order:

1. **Model picker** (`Screen == ScreenClaudeModelPicker`): call
   `screens.HandleClaudeModelPickerNav(key, &ClaudeModelPicker, Cursor)`
   (S1 3.9). If handled: `Cursor = 0` when the picker's mode changed. If it
   returned assignments `a` (Confirm): `Selection.ClaudePhaseAssignments = a`,
   `Selection.ClaudeModelAssignments` = legacy view of `a` (each entry whose
   model is valid, mapped to its model; nil for an empty map). Then, if
   `ModelConfigMode`: `ModelConfigMode = false`, `PendingSyncOverrides =
   &SyncOverrides{TargetAgents: [AgentClaudeCode], ClaudeModelAssignments:
   legacy(a), ClaudePhaseAssignments: a}`, reset-sync, go to `ScreenSync`
   (command nil; the user confirms the sync with Enter). Otherwise, if the
   picker has a next screen in the picker chain (3.8), advance to it; it
   never does outside configure mode, so the screen stays. Return; command
   nil. If not handled: continue below. This step runs before the
   operation guard.
2. **Update prompt** (`Screen == ScreenUpdatePrompt`): 3.11. Runs before the
   operation guard.
3. **Operation guard**: when `OperationRunning` and the key is neither `q`
   nor `ctrl+c`: no change, nil.
4. Generic keys:

| Key | Effect |
|---|---|
| `ctrl+c`, `q` | quit (any screen, also while running) |
| `up`, `k` | `count = optionCount()`. If `count > 0`: `Cursor > 0` → `Cursor--`; else, unless the screen is `ScreenBackups`, `Cursor = count - 1`. Then on `ScreenBackups`, if `Cursor < BackupScroll`, `BackupScroll = Cursor`. |
| `down`, `j` | If `Cursor + 1 < count` → `Cursor++`; else if `count > 0` and the screen is not `ScreenBackups` → `Cursor = 0`. Then on `ScreenBackups`, if `Cursor >= BackupScroll + 10` (`screens.BackupMaxVisible`), `BackupScroll = Cursor - 9`. |
| `esc` | On `ScreenInstalling` while `pipelineRunning` or `InstallReviewModePersisting`: nothing. Otherwise go back (3.8, "Esc" rows). |
| `" "` (space) | `ScreenUninstall`: toggle agent; `ScreenUninstallComponents`: toggle component; `ScreenUninstallEngramScope`: choose scope (3.10). Elsewhere nothing. |
| `r` | `ScreenBackups` with `Cursor < len(Backups)`: `SelectedBackup = Backups[Cursor]`, `BackupRenameText = its Description`, `BackupRenamePos` = rune length of it, go to `ScreenRenameBackup`. Else nothing. |
| `d` | `ScreenBackups` with `Cursor < len(Backups)`: `SelectedBackup = Backups[Cursor]`, go to `ScreenDeleteConfirm`. Else nothing. |
| `p` | `ScreenBackups` with `Cursor < len(Backups)`: `PinErr = nil`; if `TogglePinFn` non-nil call it with `Backups[Cursor]`; on error `PinErr = err` and stop (list untouched); else if `ListBackupsFn` non-nil `Backups = ListBackupsFn()`. Cursor and scroll unchanged. Else nothing. |
| `enter` | confirm (3.8, "Enter" rows) |
| anything else | nothing |

All rows return a nil command except quit and the confirm/esc rows that say
otherwise. With a cursor past the end (`Cursor >= count`), `down` wraps to
0 and `up` decrements by one.

**`optionCount()`**: 0 whenever `OperationRunning`. Otherwise:

| Screen | Count |
|---|---|
| Welcome | `len(screens.WelcomeOptions(UpdateResults, UpdateCheckDone))` (10) |
| Upgrade | 0 when `UpgradeReport != nil` or `UpgradeErr != nil` or not `UpdateCheckDone`; else 1 |
| Sync | 0 after a run (`HasSyncRun`), else 1 |
| UpgradeSync | 0 when `HasSyncRun` or `UpgradeReport != nil` or `UpgradeErr != nil`, else 1 |
| UninstallMode | `len(UninstallModeOptions()) + 1` (5) |
| Uninstall | agents + 2 |
| UninstallComponents | components + 2 |
| UninstallEngramScope | 4 when the scope choice is shown (3.10), else 2 |
| UninstallConfirm, RestoreConfirm, DeleteConfirm | 2 |
| Detection, DependencyTree, Review | 2 (their option lists) |
| ClaudeModelPicker | `screens.ClaudeModelPickerOptionCount(ClaudeModelPicker)` |
| Backups | `len(Backups) + 1` |
| ReviewStoreResetConfirm | `screens.ReviewStoreResetConfirmOptionCount(report, surveyErr)` |
| ReviewMode | `len(screens.ReviewModeOptions(status, err))` |
| UpdatePrompt | 3 |
| everything else (Installing, Complete, results, Rename, Unknown) | 0 |

### 3.8 Per-screen Enter and Esc

"Go back by route" means `PreviousScreen(Screen)` from 4.2; when there is no
route the model is unchanged. Esc never acts while `OperationRunning` (the
guard returns first). Every Esc returns a nil command.

The picker chain is `[ScreenDetection, ScreenClaudeModelPicker (only when
ModelConfigMode), ScreenDependencyTree]`. "Enter screen X of the chain":
for `ScreenDependencyTree` first build the plan (`planner.NewResolver(
planner.MVPGraph()).Resolve(Selection)`; on error `Err = err` and
`DependencyPlan = {}`, on success `DependencyPlan = plan`, `Err` untouched);
for `ScreenClaudeModelPicker` set `ClaudeModelPicker =
screens.NewClaudeModelPickerStateFromPhaseAssignments(assignments)` where
assignments are `Selection.ClaudePhaseAssignments` when non-empty, else
`model.ClaudePhaseAssignmentsFromLegacy(Selection.ClaudeModelAssignments)`;
then `setScreen(X)`. Going back along the chain does not rebuild the plan.

| Screen | Enter | Esc |
|---|---|---|
| Welcome | Cursor outside the option list → nothing. Otherwise dispatch on the label (a label starting with `Upgrade tools` counts as `Upgrade tools`): **Start installation** → `ScreenDetection`. **Upgrade tools** → reset-operation, `ScreenUpgrade`; then if `UpdateCheckDone` and `UpdateCheckState != CheckCompleted`: `UpdateCheckDone = false`, command batch(tick, forced check); else if not `UpdateCheckDone`: command tick; else nil. **Sync configs** → reset-operation, `ScreenSync`. **Upgrade + Sync** → like Upgrade tools but `ScreenUpgradeSync`. **Configure models** → `ModelConfigMode = true`, picker state from the selection (as above), `ScreenClaudeModelPicker`. **Manage backups** → `ScreenBackups`. **Reset review store** → 3.10. **Receipt-Driven Development** → 3.10. **Managed uninstall** → `ScreenUninstallMode`. **Quit** → quit. | no route: unchanged |
| Detection | Cursor 0 → enter the next chain screen (DependencyTree, or the picker in configure mode). Any other cursor → `ScreenWelcome`. | `ScreenWelcome` |
| ClaudeModelPicker | Reached only when the picker did not handle Enter, i.e. the role list's Back row (cursor = count − 1): in configure mode `ModelConfigMode = false`, `ScreenWelcome`; else the chain's previous screen, which does not exist outside configure mode, so nothing. | Picker handles `esc` in its sub-lists (step 1). On the role list: configure mode → `ModelConfigMode = false`, `ScreenWelcome`; otherwise by route → `ScreenDetection`. |
| DependencyTree | Cursor 0 → `Review = planner.BuildReviewPayload(Selection, DependencyPlan)`, `ScreenReview`. Else the chain's previous screen (Detection; the picker in configure mode, freshly initialised). | same as Enter on Back |
| Review | Cursor 0 → start installing (3.6). Else `ScreenDependencyTree`. | `ScreenDependencyTree` |
| Installing | If `Progress.Done()`, not `pipelineRunning`, not `InstallReviewModePersisting` → `ScreenComplete`. Else, when `ExecuteFn == nil` and not `pipelineRunning`: `Progress.Mark(Progress.Current, "succeeded")`; then if `Progress.Done()` and not persisting → `ScreenComplete`. Else nothing. Command nil. | blocked while the pipeline runs or review mode is being saved; else by route → `ScreenReview` |
| Complete | quit | by route → `ScreenInstalling` |
| Upgrade | Running → nothing. `UpgradeReport != nil` or `UpgradeErr != nil` → reset-operation, `ScreenWelcome`. Not `UpdateCheckDone` → nothing. No updates (`!HasUpdates`) → `ScreenWelcome` (no reset). Else `OperationRunning = true`, `OperationMode = "upgrade"`, command batch(tick, upgrade). | by route → `ScreenWelcome` (results kept) |
| Sync | Running → nothing. `HasSyncRun` → reset-operation, `ScreenWelcome`. Else `OperationRunning = true`, `OperationMode = "sync"`, command batch(tick, sync with `PendingSyncOverrides`). | `PendingSyncOverrides = nil`, then `ScreenWelcome` (other results kept) |
| UpgradeSync | Running → nothing. `HasSyncRun` or `UpgradeReport != nil` or `UpgradeErr != nil` → reset-operation, `ScreenWelcome`. Not `UpdateCheckDone` → nothing. Else (even with no updates) `OperationRunning = true`, `OperationMode = "upgrade-sync"`, command batch(tick, upgrade+sync). | `ScreenWelcome` |
| Backups | `Cursor < len(Backups)` → `SelectedBackup = Backups[Cursor]`, `ScreenRestoreConfirm`. Else `ScreenWelcome`. | `ScreenWelcome` |
| RestoreConfirm | Cursor 0 → `OperationRunning = true`; if `RestoreFn == nil`: `OperationRunning = false`, `Err = "restore not available"`, screen kept, nil; else command = restore (`BackupRestoreMsg{Err: RestoreFn(SelectedBackup)}`). Other cursor → `ScreenBackups`. | `ScreenBackups` |
| RestoreResult | finish backup result(false) | same |
| DeleteConfirm | Cursor 0 → if `DeleteBackupFn != nil`, `DeleteErr = DeleteBackupFn(SelectedBackup)` (synchronous); `ScreenDeleteResult`. Other cursor → `ScreenBackups`. | `ScreenBackups` |
| DeleteResult | finish backup result(true) | same |
| ReviewStoreResetConfirm | `options = ReviewStoreResetConfirmOptions(report, surveyErr)`. Cursor 0 and two options → `OperationRunning = true`, command batch(reset, tick). Otherwise reset-review-store, `ScreenWelcome`. | `ScreenWelcome` without clearing the survey |
| ReviewStoreResetResult | reset-review-store, `ScreenWelcome` | `ScreenWelcome` without clearing |
| ReviewMode | `options = ReviewModeOptions(status, err)`. Cursor ≠ 0 or one option → `ScreenWelcome`. Else `OperationRunning = true`, `ReviewModeErr = nil`, command batch(update(enabled = `ReviewModeStatus.Global != RDDModeOn`), tick). | `ScreenWelcome` |
| UninstallMode … UninstallResult | 3.10 | 3.10 |
| UpdatePrompt | 3.11 | 3.11 |
| Unknown | nothing | nothing |

### 3.9 Rename input (`ScreenRenameBackup`)

Every key message goes here, dispatched on `KeyMsg.Type` (not the string):

| Key type | Effect |
|---|---|
| `KeyEnter` | if `RenameBackupFn` non-nil call it with `(SelectedBackup, BackupRenameText)` and ignore its error; if `ListBackupsFn` non-nil refresh `Backups`; `ScreenBackups` |
| `KeyEsc` | `ScreenBackups` (no rename, no refresh) |
| `KeyBackspace` | when `BackupRenamePos > 0`, delete the rune before the position and decrement it |
| `KeyLeft` | decrement the position when > 0 |
| `KeyRight` | increment the position when below the rune length |
| `KeyRunes` | insert all runes of the message at the position (rune indexing) and advance the position by their count |
| anything else | nothing (this includes `ctrl+c`, the space key, up/down) |

Command always nil. `q`, `j` and the other letters are typed as text.

### 3.10 Uninstall, review mode and review store reset

**Engram scope refresh** (on `setScreen(ScreenUninstallMode)`, on Enter on
UninstallMode, and on Continue from UninstallComponents):
`UninstallEngramProjectScopeAvailable` = the Engram component is among
`UninstallComponents`, `osGetwdFn()` succeeds with a non-blank path, and
`osStatPathFn(<cwd>/.engram)` succeeds and is a directory;
`UninstallEngramScope = Global`, `UninstallEngramScopeSelected = false`.
"Scope choice shown" = Engram is selected and project scope is available.

Toggles (space or Enter on a list row): agent / component — the option at
`Cursor` of `UninstallAgentOptions()` / `UninstallComponentOptions()` is
removed from the selection when present (first match), else appended at the
end; a cursor past the list does nothing. Scope — only when the choice is
shown: cursor 0 → `Project`, cursor 1 → `Global`.

| Screen | Enter | Esc |
|---|---|---|
| UninstallMode | refresh scope; cursor `i` < 4 → `UninstallMode = UninstallModeOptions()[i].Mode`; Partial → `ScreenUninstall`; Full, FullRemove, CleanInstall → `UninstallAgents` = all agent option IDs, `UninstallComponents` = all component option IDs, `UninstallEngramScopeSelected = false`, `ScreenUninstallConfirm`. Cursor 4 → `ScreenWelcome`. | `ScreenWelcome` |
| Uninstall | cursor < agents → toggle; = agents and at least one agent selected → `ScreenUninstallComponents`; = agents + 1 → `ScreenUninstallMode` | `ScreenUninstallMode` |
| UninstallComponents | cursor < components → toggle; = components and at least one selected → refresh scope, then `ScreenUninstallEngramScope` when the choice is shown, else `ScreenUninstallConfirm`; = components + 1 → `ScreenUninstall` | `ScreenUninstall` |
| UninstallEngramScope | `c` = 2 when the choice is shown, else 0. Cursor < `c` → choose scope; = `c` → `UninstallEngramScopeSelected = true`, `ScreenUninstallConfirm`; = `c + 1` → Partial ? `ScreenUninstallComponents` : `ScreenUninstallMode` | Partial ? `ScreenUninstallComponents` : `ScreenUninstallMode` |
| UninstallConfirm | Running → nothing. Cursor 0 → `OperationRunning = true`, `OperationMode = "uninstall"`, command batch(tick, uninstall). Otherwise as Esc. | `UninstallEngramScopeSelected` → `ScreenUninstallEngramScope`; else Partial → `ScreenUninstallComponents`; else `ScreenUninstallMode` |
| UninstallResult | reset-uninstall, `ScreenWelcome` | same |

Uninstall command (selection, scope, flag and mode captured at Enter, slices
copied):

1. Both functions nil → `UninstallDoneMsg{Err: "uninstall function not configured"}`.
2. `UninstallWithEngramScopeFn` non-nil and scope selected → call it with the
   scope; otherwise call `UninstallFn` (pinned as-is: a nil `UninstallFn`
   here panics).
3. Error → `UninstallDoneMsg{Result, Err}`.
4. Mode FullRemove: `osExecutableFn()`; error →
   `Err: "uninstall succeeded but failed to locate binary: <err>"` (wrapped);
   then `osRemoveFn(path)`; error →
   `Err: "uninstall succeeded but failed to remove binary at \"<path>\": <err>"`
   (Go `%q` quoting, wrapped). Result kept in both.
5. Mode CleanInstall: `SyncFn` nil → `SyncErr: "sync function not configured"`;
   else `SyncFiles, SyncErr = SyncFn(nil)`. `Err` stays nil.
6. Otherwise `UninstallDoneMsg{Result}`.

**Review store reset**. Welcome entry: reset-review-store,
`OperationRunning = true`, `ScreenReviewStoreResetConfirm`, command
batch(survey, tick). Survey: nil `ReviewStoreResetSurveyFn` →
`ReviewStoreResetSurveyedMsg{Err: "review store survey is not available in this build"}`;
else its report and error. Reset (from Enter, 3.8): nil
`ReviewStoreResetFn` → `ReviewStoreResetDoneMsg{Err: "review store reset is not available in this build"}`;
else its report and error.

**Review mode**. Welcome entry: `OperationRunning = true`,
`ReviewModeStatus = {}`, `ReviewModeErr = nil`, `ScreenReviewMode`; command
(not batched with a tick): `ReviewModeCwdFn()` error →
`ReviewModeLoadedMsg{Err}`; nil `ReviewModeStatusFn` →
`Err: "review mode status is not available in this build"`; else
`ReviewModeLoadedMsg{Status, Err}` from `ReviewModeStatusFn(context.Background(), cwd)`.
Update command (from Enter): same shape with `ReviewModeSetGlobalFn(ctx,
cwd, enabled)` → `ReviewModeUpdatedMsg`; nil setter →
`Err: "review mode update is not available in this build"`.

### 3.11 Update prompt keys (`ScreenUpdatePrompt`)

Handled before the operation guard; options are `Update now`,
`View changes`, `Keep current version`.

| Key | Effect |
|---|---|
| `ctrl+c`, `q` | quit |
| `esc`, `c` | `ScreenWelcome` (also while running) |
| `up` | `Cursor--`, from 0 wrap to 2 (only arrows; `j`/`k` do nothing) |
| `down` | `Cursor++`, from 2 wrap to 0 |
| `u`, or `enter` at cursor 0 | when `OperationRunning`: nothing. Else `OperationRunning = true`, `OperationMode = "upgrade"`, `ScreenUpgrade`, command batch(tick, upgrade) |
| `v`, or `enter` at cursor 1 | the first result with status `UpdateAvailable` and a non-empty `ReleaseURL`: call `tuiOpenBrowserFn(url)`; on error print `Release notes: <url>` plus a newline to standard output. Nothing when there is no such result. Screen, cursor unchanged, command nil |
| `enter` at any other cursor | `ScreenWelcome` |
| anything else | nothing |

### 3.12 Quit rules

The program quits on: `ctrl+c` or `q` on every screen except
`ScreenRenameBackup` (also while an operation runs); Enter on the Welcome
`Quit` row; Enter on `ScreenComplete`; an upgrade report with
`ExitRequested` (`UpgradeDoneMsg` or `UpgradePhaseCompletedMsg`).

## 4. View, progress and router

### 4.1 `View()`

| Screen | Output |
|---|---|
| Welcome | `screens.RenderWelcomeWithViewport(Cursor, Version, banner, UpdateResults, UpdateCheckDone && UpdateCheckState == CheckCompleted, Width, Height)`; `banner` = `"Updates available: " + update.UpdateSummaryLine(UpdateResults)` when `UpdateCheckDone` and `HasUpdates`, else `""` |
| Upgrade | `RenderUpgradeWithWidth(UpdateResults, UpgradeReport, UpgradeErr, OperationRunning, UpdateCheckDone, Cursor, SpinnerFrame, Width)` |
| Sync | `RenderSync(SyncFiles, SyncErr, OperationRunning, HasSyncRun, SpinnerFrame, SyncManualActions)` |
| UpgradeSync | `RenderUpgradeSyncWithWidth(UpdateResults, UpgradeReport, SyncFiles, UpgradeErr, SyncErr, OperationRunning, UpdateCheckDone, Cursor, SpinnerFrame, Width)`, followed, when not running, `SyncErr == nil` and manual actions exist, by `"\n\nManual actions required:\n- "` and the actions joined with `"\n- "` |
| UninstallMode | `RenderUninstallMode(Cursor)` |
| Uninstall | `RenderUninstall(UninstallAgents, Cursor)` |
| UninstallComponents | `RenderUninstallComponents(UninstallComponents, Cursor)` |
| UninstallEngramScope | `RenderUninstallEngramScope(UninstallEngramProjectScopeAvailable, UninstallEngramScope, Cursor)` |
| UninstallConfirm | `RenderUninstallConfirm(UninstallMode, UninstallAgents, UninstallComponents, UninstallEngramScope, UninstallEngramProjectScopeAvailable, Cursor, OperationRunning, SpinnerFrame)` |
| UninstallResult | `RenderUninstallResult(UninstallResult, UninstallErr, UninstallMode, UninstallEngramScope, UninstallEngramProjectScopeAvailable, SyncCleanInstallFiles, SyncCleanInstallErr)` |
| Detection | `RenderDetection(Detection, Cursor)` |
| ClaudeModelPicker | `RenderClaudeModelPicker(ClaudeModelPicker, Cursor, Height)` |
| DependencyTree | `RenderDependencyTree(DependencyPlan, Selection, Cursor)` |
| Review | `RenderReview(Review, Cursor, "review ON (global setting after successful installation)")`, plus `"\n\nError: " + Err.Error()` when `Err != nil` |
| Installing | `RenderInstalling(Progress.ViewModel(), screens.SpinnerChar(SpinnerFrame))` |
| Complete | `RenderComplete(CompletePayload{...})`, below |
| Backups | `RenderBackups(Backups, Cursor, BackupScroll, PinErr)` |
| RestoreConfirm | running: `RenderOperationRunning("Restoring Backup", "Applying backup...", SpinnerFrame)`; else `RenderRestoreConfirm(SelectedBackup, Cursor)` |
| RestoreResult | `RenderRestoreResult(SelectedBackup, RestoreErr)` |
| ReviewStoreResetConfirm | running: `RenderOperationRunning("Reset Review Store", detail, SpinnerFrame)` with detail `"Removing review store state..."` when `ReviewStoreResetReport.Schema != ""`, else `"Surveying the review store..."`; else `RenderReviewStoreResetConfirm(ReviewStoreResetReport, ReviewStoreResetSurveyErr, Cursor)` |
| ReviewStoreResetResult | `RenderReviewStoreResetResult(ReviewStoreResetReport, ReviewStoreResetErr)` |
| ReviewMode | running: `RenderOperationRunning("Receipt-Driven Development", "Loading review mode...", SpinnerFrame)` (also while an update runs); else `RenderReviewMode(ReviewModeStatus, ReviewModeErr, Cursor)` |
| DeleteConfirm | `RenderDeleteConfirm(SelectedBackup, Cursor)` |
| DeleteResult | `RenderDeleteResult(SelectedBackup, DeleteErr)` |
| RenameBackup | `RenderRenameBackup(SelectedBackup, BackupRenameText, BackupRenamePos)` |
| UpdatePrompt | `RenderUpdatePrompt(UpdateResults, Cursor, SpinnerFrame, UpdateCheckDone)` |
| Unknown / other | `""` |

Complete payload: `ConfiguredAgents = len(Selection.Agents)`,
`InstalledComponents = len(Selection.Components)`, `FailedSteps` = every
failed step of `Execution.Prepare` then `Execution.Apply` as
`FailedStep{ID, Error}` (error text or `unknown error`), and when there are
none but `Execution.Err != nil`, one `FailedStep{ID: "install", Error:
Execution.Err.Error()}` (nil slice when nothing failed);
`RollbackPerformed = len(Execution.Rollback.Steps) > 0`;
`RollbackComplete = Execution.Rollback.Success`; `MissingDeps` = nil when
`Detection.Dependencies.AllPresent`, else each dependency that is not
installed and required, as `MissingDep{Name, InstallHint}`;
`AvailableUpdates` = each result with status `UpdateAvailable` as
`UpdateInfo{Name: Tool.Name, InstalledVersion, LatestVersion, UpdateHint}`;
`ManualActions = Execution.ManualActions`.

### 4.2 Progress (`progress.go`)

```go
type ProgressItem struct {
	Label  string
	Status string
	Nested bool
}
const (
	ProgressStatusPending = "pending" // untyped string constants
	ProgressStatusRunning = "running"
)
type ProgressState struct {
	Items   []ProgressItem
	Current int
	Logs    []string
}
func NewProgressState(labels []string) ProgressState
func (p *ProgressState) Start(index int)
func (p *ProgressState) Mark(index int, status string)
func (p *ProgressState) AppendLog(format string, args ...any)
func (p ProgressState) Done() bool
func (p ProgressState) Percent() int
func ProgressFromExecution(result pipeline.ExecutionResult) ProgressState
func (p ProgressState) HasFailures() bool
func (p ProgressState) ViewModel() screens.InstallProgress
```

- `NewProgressState`: one pending item per label (non-nil empty slice for
  no labels), `Current = -1`, `Logs` nil.
- `Start(i)`: out of range → nothing; else `Current = i`, item status
  `running`.
- `Mark(i, s)`: out of range → nothing; else status `s`, `Current = i + 1`
  (which is `len(Items)` for the last item).
- `AppendLog`: appends `fmt.Sprintf(format, args...)`.
- `Percent`: 100 for no items; else (items whose status is `succeeded`,
  `failed`, `skipped` or `rolled-back`) × 100 / items, integer division.
- `Done`: `Percent() >= 100`.
- `ProgressFromExecution`: labels are the step IDs of `Prepare`, `Apply`,
  `Rollback` in that order; each is then marked with its step's status.
- `HasFailures`: some item has status `failed`.
- `ViewModel`: `InstallProgress{Percent, CurrentStep: label at Current when
  in range else "", Items: label/status pairs, Logs: a copy (nil stays nil),
  Done: Percent >= 100, Failed: HasFailures()}`.

### 4.3 Install progress stream

`installProgressRun` holds a mutex, an ordered event queue, the final
result, a `done` flag and a one-slot notification channel.

- publish(event): ignored once done; else append and signal (non-blocking).
- complete(result): only the first call stores the result and sets done;
  always signals (non-blocking).
- next message for run ID `r`: blocks until there is an event or the run is
  done; returns queued events first, in order, as
  `StepProgressMsg{RunID: r, StepID, Status, Err}` (the event's `Stage` is
  dropped), and only when the queue is empty and done,
  `PipelineDoneMsg{RunID: r, Result}`. Each call returns one message; the
  model re-issues read-next after each `StepProgressMsg` (3.6), so no event
  is lost and the done message comes last.

### 4.4 Router (`router.go`)

```go
type Route struct {
	Forward  Screen
	Backward Screen
}
func NextScreen(screen Screen) (Screen, bool)
func PreviousScreen(screen Screen) (Screen, bool)
```

Both return `(ScreenUnknown, false)` when the screen has no table entry or
the requested direction is `ScreenUnknown`.

| Screen | Forward | Backward |
|---|---|---|
| Welcome | Detection | — |
| Detection | DependencyTree | Welcome |
| ClaudeModelPicker | DependencyTree | Detection |
| DependencyTree | Review | Detection |
| Review | Installing | DependencyTree |
| Installing | Complete | Review |
| Complete | — | Installing |
| Backups, RestoreConfirm, RestoreResult, DeleteConfirm, DeleteResult, RenameBackup | — | Backups for all except Backups → Welcome |
| ReviewStoreResetConfirm, ReviewStoreResetResult, ReviewMode | — | Welcome |
| Upgrade, Sync, UpgradeSync | — | Welcome |
| UninstallMode | — | Welcome |
| Uninstall | — | UninstallMode |
| UninstallComponents | — | Uninstall |
| UninstallEngramScope | — | UninstallComponents |
| UninstallResult | — | Welcome |
| UpdatePrompt | — | Welcome |
| UninstallConfirm, Unknown | no entry | no entry |

The model only uses `PreviousScreen`; `NextScreen` has no caller outside
tests.

## 5. Seam

### 5.1 Unexported identifiers the test files of `internal/tui` use

Built by scanning every `*_test.go` of the package for each identifier
declared in `model.go`, `progress.go`, `router.go`. These must exist with
these signatures and contracts.

| Identifier | Type or signature | Used by | Contract |
|---|---|---|---|
| `Model.pipelineRunning` | `bool` field | `model_test.go`, `installer_failure_reproduction_test.go` (read and set) | true from install start with an executor until `PipelineDoneMsg` is accepted (3.6) |
| `Model.installRunID` | `uint64` field | same (read and set) | incremented at each executor start; the first run is 1 |
| `Model.progressRun` | `*installProgressRun` field | same (read, set, nil-checked) | the active stream; nil when no run or after done |
| `installProgressRun` | struct type | same | 4.3 |
| `newInstallProgressRun` | `func() *installProgressRun` | `model_test.go` | an empty, not-done run |
| `(*installProgressRun).complete` | `func(pipeline.ExecutionResult)` | `model_test.go`, `installer_failure_reproduction_test.go` | 4.3 |
| `(Model).nextProgressCommand` | `func() tea.Cmd` | same | read-next for `progressRun`/`installRunID`; nil when `progressRun` is nil |
| `(Model).findProgressItem` | `func(stepID string) int` | `model_test.go` | index of the first item with that label, or -1 |
| `(Model).optionCount` | `func() int` | `model_test.go`, `navigation_safety_test.go`, `review_store_reset_test.go` | 3.7 |
| `(*Model).setScreen` | `func(next Screen)` | `model_test.go` | 3.1 |
| `(Model).confirmSelection` | `func() (tea.Model, tea.Cmd)` | `model_test.go` | Enter of 3.8 / 3.10 / 3.11 without the key-level guards |
| `(*Model).applyPickerEntry` | `func(next Screen) tea.Cmd` | `model_test.go` | "enter screen X of the chain" without the plan build (3.8); returns nil |
| `(Model).pickerFlowSlice` | `func() []Screen` | `model_test.go` | `[Detection, DependencyTree]`, or `[Detection, ClaudeModelPicker, DependencyTree]` when `ModelConfigMode` |
| `(Model).pickerNextScreen` | `func() (Screen, bool)` | `model_test.go` | the element after `Screen` in the slice; false when not a member or last |
| `(Model).pickerPreviousScreen` | `func() (Screen, bool)` | `model_test.go` | the element before; false when not a member or first |
| `(Model).shouldShowClaudeModelPickerScreen` | `func() bool` | `model_test.go` | equals `ModelConfigMode` |
| `(Model).startInstalling` | `func() (tea.Model, tea.Cmd)` | `model_test.go` | 3.6 "Starting" (does not clear `Err`; the Enter handler does) |
| `(Model).startSync` | `func(overrides *model.SyncOverrides) tea.Cmd` | `model_test.go` | sync command (3.5) |
| `(Model).startUninstall` | `func() tea.Cmd` | `model_test.go` | uninstall command (3.10) |
| `(Model).startUpgradeSync` | `func() tea.Cmd` | `model_test.go` | upgrade+sync sequence (3.5) |
| `preselectedAgents` | `func(system.DetectionResult, state.InstallState) []model.AgentID` | `model_test.go` | 2.4 |
| `agentsToManage` | `func(state.InstallState, []model.AgentID) []model.AgentID` | `model_test.go` | 2.4 with the detected list given |
| `buildProgressLabels` | `func(planner.ResolvedPlan, []model.CommunityToolID) []string` | `model_test.go` | 3.6 label list |
| `tuiNowFn` | `var func() time.Time` (default `time.Now`) | `cooldown_release_test.go`, contract tests | clock passed to the cooldown check |
| `updateCheckFn` | `var func(context.Context, string, system.PlatformProfile) []update.UpdateResult` (default `update.CheckAll`) | `cooldown_release_test.go`, contract tests | remote check passed to the cooldown check |
| `tuiOpenBrowserFn` | `var func(url string) error` | `model_test.go`, contract tests | default starts `open <url>` through `execCommandFn` without waiting |
| `setOSExecutableForTest` | `func(path string, err error) func()` | `model_test.go`, contract tests | replaces `osExecutableFn` with a stub returning `(path, err)`; the returned func restores it |
| `setOSGetwdForTest` | `func(path string, err error) func()` | same | same for `osGetwdFn` |
| `setOSRemoveForTest` | `func(fn func(string) error) func()` | same | replaces `osRemoveFn` |

Comments in `model_test.go` also name `handleKeyPress`, `tickCmd` and
`startUpgrade`; no test calls them. The tests also rely on the environment
variable name `LSH_NO_ANIMATION` (value `"1"` turns ticks off).

Unexported identifiers not used by any test (free to change): `containsString`,
`tuiAnimationsDisabled`, `noAnimationEnv`, `tickCmd`, `osStatPathFn`,
`osGetwdFn`, `osExecutableFn`, `osRemoveFn`, `execCommandFn`, the run's
`publish` and `nextMessage` and its fields, `progressEventCommand`,
`handleStepProgress`, `handlePipelineDone`, `handleBackupRestore`,
`handleKeyPress`, `handleUpdatePromptKey`, `handleRenameInput`,
`openUpdateReleaseURL`, `startUpgrade`, `persistInstallReviewMode`,
`startReviewModeLoad`, `startReviewModeUpdate`,
`startReviewStoreResetSurvey`, `startReviewStoreReset`,
`withResetSyncState`, `withResetOperationState`, `withResetUninstallState`,
`withResetReviewStoreResetState`, `refreshUninstallEngramScope`,
`detectProjectEngramData`, `restoreBackup`, `finishBackupResult`, `goBack`,
`isScrollableScreen`, `toggleCurrentUninstallAgent`,
`toggleCurrentUninstallComponent`, `toggleCurrentUninstallEngramScope`,
`buildDependencyPlan`, `advanceToNextPickerScreen`, `detectedAgentIDs`,
`defaultUninstallComponents`, `defaultCommunityTools`,
`hasSelectedComponent`, `shouldShowUninstallEngramScopeSelection`,
`extractMissingDeps`, `extractFailedSteps`, `extractAvailableUpdates`,
`installStateClaudeAssignments`, `installStateClaudePhaseAssignments`,
`claudePickerAssignments`, `claudePhaseAssignmentsToLegacy`,
`updateCheckCommand`, `homeDir`, `linearRoutes`. The three `setOS…ForTest`
helpers must keep stubbing whatever variables the Engram-scope refresh and
the full-remove uninstall actually call.

### 5.2 Dead-code baseline

`.deadcode-baseline.txt` lists `internal/tui/model.go containsString`,
`setOSExecutableForTest`, `setOSGetwdForTest`, `setOSRemoveForTest` and
`internal/tui/router.go NextScreen`. Keep these functions in those files or
the ratchet reports a change.

### 5.3 Names declared by test files (do not reuse in non-test code)

- `model_test.go`: `updateModel`, `installingModel`, `succeededExecution`,
  `contains`, `searchSubstring`, `welcomeCursor`, `makeDetectionWithAgents`,
  `makeBackupList`, `findUninstallDoneMsgInBatch`, `findSyncDoneMsgInBatch`,
  `installReviewModeTestModel`, `executeUpgradeSyncSequence`,
  `makeUpdateResult`, `setNoAnimationEnv`, `executeSingleNoAnimationCommand`.
- `install_flow_test.go`: `flowAction`, `applyFlowAction`,
  `assertViewSections`, plus a `var (...)` block.
- `installer_failure_reproduction_test.go`: `installerFailureStep`,
  `installerFailureRollbackStep` (with methods `ID`, `Run`, `Rollback`).
- `navigation_safety_test.go`: `screenName`.
- `restore_test.go`: `makeTestBackup`.
- `review_mode_test.go`: `settleReviewMode`.
- `review_store_reset_test.go`: `reviewStoreResetModel`,
  `settledStoreResetReport`, `drainReviewStoreResetCmd`.
- `tui_model_contract_test.go`: every top-level name starts with
  `contractModel` (`contractModelUnknownMsg`, `contractModelErr`,
  `contractModelNew`, `contractModelOn`, `contractModelKey`,
  `contractModelSend`, `contractModelPress`, `contractModelKeys`,
  `contractModelDrain`, `contractModelOne`, `contractModelIsQuit`,
  `contractModelWelcomeAt`, `contractModelAvailable`,
  `contractModelBackups`, `contractModelRemovableReport`,
  `contractModelStubUpdateCheck`, `contractModelWantScreen`) or
  `TestContractModel`.
- Every other declaration is a `Test...` function.

## 6. Tests

Characterization tests: `internal/tui/tui_model_contract_test.go` (package
`tui`, 48 test functions named `TestContractModel...`). They drive the model
through `Update` (keys and async messages), `Init` and `View`, run the
returned commands with every external effect injected (fake functions, a
temporary `HOME`, a fixed clock, a counted update checker, stubbed
`getwd`/`executable`/`remove`/browser), and never reach the network or the
real home directory. `LSH_NO_ANIMATION=1` is set for each test except the
ones that check tick scheduling. View assertions compare against the
`screens` renderer called with the arguments in 4.1.

Existing tests that stay untouched: `model_test.go`, `progress_test.go`,
`install_flow_test.go`, `installer_failure_reproduction_test.go`,
`navigation_safety_test.go`, `restore_test.go`, `review_mode_test.go`,
`review_store_reset_test.go`, `cooldown_release_test.go`, and
`internal/app/parity_test.go`.

### Not pinned by a test

- Real concurrency of the progress stream (a slow executor publishing while
  the model reads); the tests drain it sequentially.
- The default `tuiOpenBrowserFn` (it would start a process) and the default
  review-mode functions from `internal/cli`.
- The 10-second timeout of the update check.
- That model copies share the `Progress.Items` backing array, so a handler
  marking a step also changes the caller's copy (the tests avoid relying on
  it; a rewrite may copy).
- A nil `ReviewModeCwdFn` (the commands would panic; `NewModel` always sets
  it).

## 7. Defects and oddities (pinned as-is)

1. `ScreenRenameBackup` swallows `ctrl+c`: the program cannot be quit from
   the rename field, and the space key cannot be typed (only `KeyRunes`
   inserts text).
2. The rename result is ignored: a failing `RenameBackupFn` still returns to
   the list with no message.
3. `PipelineDoneMsg` with run ID 0 is accepted on any screen and starts the
   review-mode save there; the save result is then dropped outside
   `ScreenInstalling`, leaving `InstallReviewModePersisting` true.
4. `ReviewStoreResetDoneMsg` is handled on every screen (deliberate: an
   irreversible removal must always be reported).
5. Esc on Complete goes back to the finished Installing screen, and Esc on
   an idle Installing screen goes back to Review.
6. Restore with no `RestoreFn` sets `Err = "restore not available"` and stays
   on the confirm screen, which does not show `Err`; it appears later on the
   Review screen.
7. Delete with no `DeleteBackupFn` keeps whatever `DeleteErr` held.
8. Esc on the upgrade, sync and upgrade+sync screens keeps their results;
   only Enter resets them. Esc on the review-store screens keeps the survey
   or result fields.
9. The model picker and the update prompt handle their keys before the
   running-operation guard (the update prompt's `esc`/`c` leave while an
   upgrade runs).
10. With only `UninstallWithEngramScopeFn` injected and no scope chosen, the
    uninstall command calls the nil `UninstallFn` and panics.
11. Reset-uninstall restores the agent list from detection only, not from the
    install state that `NewModel` used.
12. After an upgrade the re-check uses the cooldown TTL, so it usually comes
    back skipped and, on the upgrade screen, triggers one forced check.
13. `UpgradeDoneMsg` on `ScreenUpdatePrompt` is handled but leaves the
    screen on the prompt.
14. The fallback labels `Install dependencies`, `Configure selected agents`,
    `Inject ecosystem components` are only ever used by `NewModel`: the
    install label list always has at least three entries.
15. Confirming the picker outside configure mode updates the selection and
    stays on the picker (there is no next chain screen for it).

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/app/parity_test.go` | deleted; rewritten as `internal/app/install_post_detection_test.go`, `internal/app/platform_guard_dispatch_test.go` (`tests-k26.md`) |
| `internal/backup/restore_test.go` | deleted; rewritten as `internal/backup/restore_regression_test.go` (`tests-k1.md`) |
| `internal/cli/restore_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_mode_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_store_reset_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/tui/cooldown_release_test.go` | deleted; covered by `internal/tui/tui_model_contract_test.go` |
| `internal/tui/install_flow_test.go` | deleted; covered by `internal/tui/tui_model_contract_test.go` |
| `internal/tui/installer_failure_reproduction_test.go` | deleted; rewritten as `internal/tui/installer_rollback_regression_test.go` (`tests-k1.md`) |
| `internal/tui/model_test.go` | deleted; covered by `internal/tui/tui_model_contract_test.go` |
| `internal/tui/navigation_safety_test.go` | deleted; covered by `internal/tui/tui_model_contract_test.go` |
| `internal/tui/progress_test.go` | deleted; covered by `internal/tui/tui_model_contract_test.go` |
| `internal/tui/restore_test.go` | deleted; covered by `internal/tui/tui_model_contract_test.go` |
| `internal/tui/review_mode_test.go` | deleted; covered by `internal/tui/tui_model_contract_test.go` |
| `internal/tui/review_store_reset_test.go` | deleted; covered by `internal/tui/tui_model_contract_test.go` |
