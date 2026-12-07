package tui

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/backup"
	"github.com/gentleman-programming/gentle-ai/v5/internal/catalog"
	"github.com/gentleman-programming/gentle-ai/v5/internal/cli"
	componentuninstall "github.com/gentleman-programming/gentle-ai/v5/internal/components/uninstall"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/pipeline"
	"github.com/gentleman-programming/gentle-ai/v5/internal/planner"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
	"github.com/gentleman-programming/gentle-ai/v5/internal/tui/screens"
	"github.com/gentleman-programming/gentle-ai/v5/internal/update"
	"github.com/gentleman-programming/gentle-ai/v5/internal/update/upgrade"
)

// Screen identifies one screen of the TUI. The numeric values are stable.
type Screen int

const (
	ScreenUnknown Screen = iota
	ScreenWelcome
	ScreenDetection
	ScreenClaudeModelPicker
	ScreenDependencyTree
	ScreenReview
	ScreenInstalling
	ScreenComplete
	ScreenBackups
	ScreenRestoreConfirm
	ScreenRestoreResult
	ScreenDeleteConfirm
	ScreenDeleteResult
	ScreenRenameBackup
	ScreenUpgrade
	ScreenSync
	ScreenUpgradeSync
	ScreenUninstallMode
	ScreenUninstall
	ScreenUninstallComponents
	ScreenUninstallEngramScope
	ScreenUninstallConfirm
	ScreenUninstallResult
	ScreenUpdatePrompt
	ScreenReviewStoreResetConfirm
	ScreenReviewStoreResetResult
	ScreenReviewMode
)

// TickMsg advances the spinner.
type TickMsg time.Time

// StepProgressMsg reports one pipeline step event of install run RunID.
type StepProgressMsg struct {
	RunID  uint64
	StepID string
	Status pipeline.StepStatus
	Err    error
}

// PipelineDoneMsg carries the final result of install run RunID.
type PipelineDoneMsg struct {
	RunID  uint64
	Result pipeline.ExecutionResult
}

// BackupRestoreMsg is the outcome of a backup restore.
type BackupRestoreMsg struct{ Err error }

// UpdateCheckResultMsg is the outcome of an update check.
type UpdateCheckResultMsg struct {
	Results []update.UpdateResult
	State   update.CheckState
	Forced  bool // true when produced by a zero-TTL (forced) check
}

// UpgradeDoneMsg is the outcome of the upgrade operation.
type UpgradeDoneMsg struct {
	Report upgrade.UpgradeReport
	Err    error
}

// SyncDoneMsg is the outcome of a sync.
type SyncDoneMsg struct {
	Files         []string
	ManualActions []string
	Err           error
}

// UninstallDoneMsg is the outcome of a managed uninstall.
type UninstallDoneMsg struct {
	Result    componentuninstall.Result
	Err       error
	SyncFiles []string // set only by the clean-install mode
	SyncErr   error    // set only by the clean-install mode
}

// UpgradePhaseCompletedMsg is the outcome of the upgrade phase of
// upgrade+sync.
type UpgradePhaseCompletedMsg struct {
	Report upgrade.UpgradeReport
	Err    error
}

// ReviewStoreResetSurveyedMsg is the outcome of the read-only store survey.
type ReviewStoreResetSurveyedMsg struct {
	Report reviewtransaction.StoreResetReport
	Err    error
}

// ReviewStoreResetDoneMsg is the outcome of the store reset.
type ReviewStoreResetDoneMsg struct {
	Report reviewtransaction.StoreResetReport // filled even when Err != nil
	Err    error
}

// ReviewModeLoadedMsg carries the review mode status read for the screen.
type ReviewModeLoadedMsg struct {
	Status reviewtransaction.RDDModeStatus
	Err    error
}

// ReviewModeUpdatedMsg carries the status after the global mode was changed.
type ReviewModeUpdatedMsg struct {
	Status reviewtransaction.RDDModeStatus
	Err    error
}

// InstallReviewModePersistedMsg is the outcome of enabling the global review
// mode after a successful install.
type InstallReviewModePersistedMsg struct {
	Status reviewtransaction.RDDModeStatus
	Err    error
}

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

// Model is the Bubble Tea model of the interactive installer. It is a value
// type: every handler works on a copy and returns it.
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

	pipelineRunning bool
	installRunID    uint64
	progressRun     *installProgressRun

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

// Process seams that tests replace.
var (
	tuiNowFn      = time.Now
	updateCheckFn = func(ctx context.Context, version string, profile system.PlatformProfile) []update.UpdateResult {
		return update.CheckAll(ctx, version, profile)
	}
	execCommandFn    = exec.Command
	tuiOpenBrowserFn = func(url string) error {
		return execCommandFn("open", url).Start()
	}
	osGetwdFn      = os.Getwd
	osStatPathFn   = os.Stat
	osExecutableFn = os.Executable
	osRemoveFn     = os.Remove
)

func setOSExecutableForTest(path string, err error) func() {
	previous := osExecutableFn
	osExecutableFn = func() (string, error) { return path, err }
	return func() { osExecutableFn = previous }
}

func setOSGetwdForTest(path string, err error) func() {
	previous := osGetwdFn
	osGetwdFn = func() (string, error) { return path, err }
	return func() { osGetwdFn = previous }
}

func setOSRemoveForTest(fn func(string) error) func() {
	previous := osRemoveFn
	osRemoveFn = fn
	return func() { osRemoveFn = previous }
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

// NewModel builds the model on the welcome screen. Only the first install
// state is read.
func NewModel(detection system.DetectionResult, version string, installState ...state.InstallState) Model {
	var installed state.InstallState
	if len(installState) > 0 {
		installed = installState[0]
	}
	return Model{
		Screen:  ScreenWelcome,
		Version: version,
		Selection: model.Selection{
			Agents:                 []model.AgentID{model.AgentClaudeCode},
			Persona:                model.PersonaNeutral,
			Preset:                 model.PresetFullGentleman,
			Components:             model.DefaultComponents(),
			CommunityTools:         defaultCommunityTools(),
			ClaudeModelAssignments: installStateClaudeAssignments(installed),
			ClaudePhaseAssignments: installStateClaudePhaseAssignments(installed),
		},
		Detection:             detection,
		UninstallAgents:       preselectedAgents(detection, installed),
		UninstallComponents:   defaultUninstallComponents(),
		UninstallEngramScope:  model.EngramUninstallScopeGlobal,
		ReviewModeCwdFn:       os.Getwd,
		ReviewModeStatusFn:    cli.ReviewModeStatus,
		ReviewModeSetGlobalFn: cli.SetGlobalReviewMode,
		Progress: NewProgressState([]string{
			"Install dependencies",
			"Configure selected agents",
			"Inject ecosystem components",
		}),
	}
}

func defaultCommunityTools() []model.CommunityToolID {
	return []model.CommunityToolID{model.CommunityToolCodeGraph}
}

func defaultUninstallComponents() []model.ComponentID {
	options := screens.UninstallComponentOptions()
	ids := make([]model.ComponentID, len(options))
	for i, option := range options {
		ids[i] = option.ID
	}
	return ids
}

func installStateClaudeAssignments(installed state.InstallState) map[string]model.ClaudeModelAlias {
	if len(installed.ClaudeModelAssignments) == 0 {
		return nil
	}
	assignments := make(map[string]model.ClaudeModelAlias, len(installed.ClaudeModelAssignments))
	for role, alias := range installed.ClaudeModelAssignments {
		assignments[role] = model.ClaudeModelAlias(alias)
	}
	return assignments
}

func installStateClaudePhaseAssignments(installed state.InstallState) map[string]model.ClaudePhaseAssignment {
	if len(installed.ClaudePhaseAssignments) == 0 {
		return nil
	}
	assignments := make(map[string]model.ClaudePhaseAssignment, len(installed.ClaudePhaseAssignments))
	for role, saved := range installed.ClaudePhaseAssignments {
		assignment := model.ClaudePhaseAssignment{
			Model:  model.ClaudeModelAlias(saved.Model),
			Effort: model.ClaudeEffort(saved.Effort),
		}
		if assignment.Valid() {
			assignments[role] = assignment
		}
	}
	return assignments
}

// detectedAgentIDs lists one Claude Code entry per existing claude-code
// config; never nil.
func detectedAgentIDs(detection system.DetectionResult) []model.AgentID {
	ids := []model.AgentID{}
	for _, config := range detection.Configs {
		if config.Exists && strings.TrimSpace(config.Agent) == string(model.AgentClaudeCode) {
			ids = append(ids, model.AgentClaudeCode)
		}
	}
	return ids
}

func preselectedAgents(detection system.DetectionResult, installed state.InstallState) []model.AgentID {
	return agentsToManage(installed, detectedAgentIDs(detection))
}

// agentsToManage prefers the configured selection, then the detected agents,
// then every known agent.
func agentsToManage(installed state.InstallState, detected []model.AgentID) []model.AgentID {
	scope := agents.SelectionScopeFromInstallState(installed)
	if scope.Mode == agents.SelectionScopeConfigured {
		return scope.AgentIDs
	}
	if len(detected) > 0 {
		return detected
	}
	all := catalog.AllAgents()
	ids := make([]model.AgentID, len(all))
	for i, agent := range all {
		ids[i] = agent.ID
	}
	return ids
}

// Init starts the cached update check.
func (m Model) Init() tea.Cmd {
	return m.updateCheckCommand(update.UpdateCheckTTL)
}

// Update applies one message and returns the new model, always a Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.Width, m.Height = msg.Width, msg.Height
		return m, nil
	case TickMsg:
		return m.handleTick()
	case UpdateCheckResultMsg:
		return m.handleUpdateCheckResult(msg)
	case StepProgressMsg:
		return m.handleStepProgress(msg)
	case PipelineDoneMsg:
		return m.handlePipelineDone(msg)
	case BackupRestoreMsg:
		return m.handleBackupRestore(msg)
	case UpgradeDoneMsg:
		if m.Screen != ScreenUpgrade && m.Screen != ScreenUpdatePrompt {
			return m, nil
		}
		m.OperationRunning = false
		return m.applyUpgradeOutcome(msg.Report, msg.Err)
	case UpgradePhaseCompletedMsg:
		if m.Screen != ScreenUpgradeSync {
			return m, nil
		}
		return m.applyUpgradeOutcome(msg.Report, msg.Err)
	case SyncDoneMsg:
		return m.handleSyncDone(msg)
	case UninstallDoneMsg:
		return m.handleUninstallDone(msg)
	case ReviewStoreResetSurveyedMsg:
		return m.handleReviewStoreResetSurveyed(msg)
	case ReviewStoreResetDoneMsg:
		m.OperationRunning = false
		m.ReviewStoreResetReport = msg.Report
		m.ReviewStoreResetErr = msg.Err
		m.setScreen(ScreenReviewStoreResetResult)
		return m, nil
	case ReviewModeLoadedMsg:
		return m.handleReviewModeLoaded(msg)
	case ReviewModeUpdatedMsg:
		return m.handleReviewModeUpdated(msg)
	case InstallReviewModePersistedMsg:
		return m.handleInstallReviewModePersisted(msg)
	case tea.KeyMsg:
		if m.Screen == ScreenRenameBackup {
			return m.handleRenameInput(msg)
		}
		return m.handleKeyPress(msg)
	}
	return m, nil
}

// setScreen moves to next and applies the per-screen entry resets.
func (m *Model) setScreen(next Screen) {
	m.PreviousScreen = m.Screen
	m.Screen = next
	m.Cursor = 0
	switch next {
	case ScreenUpdatePrompt:
		m.Cursor = 2
	case ScreenBackups:
		m.BackupScroll = 0
		m.PinErr = nil
	case ScreenUninstallMode:
		m.refreshUninstallEngramScope()
	}
}

func (m Model) withResetOperationState() Model {
	m = m.withResetSyncState()
	m.UpgradeReport = nil
	m.UpgradeErr = nil
	m.PendingSyncOverrides = nil
	return m
}

func (m Model) withResetSyncState() Model {
	m.SyncFiles = nil
	m.SyncManualActions = nil
	m.SyncErr = nil
	m.HasSyncRun = false
	m.OperationRunning = false
	m.OperationMode = ""
	m.Cursor = 0
	return m
}

func (m Model) withResetUninstallState() Model {
	m.UninstallMode = model.UninstallModePartial
	m.UninstallAgents = detectedAgentIDs(m.Detection)
	m.UninstallComponents = defaultUninstallComponents()
	m.UninstallEngramScopeSelected = false
	m.UninstallEngramProjectScopeAvailable = false
	m.UninstallEngramScope = model.EngramUninstallScopeGlobal
	m.UninstallResult = componentuninstall.Result{}
	m.UninstallErr = nil
	m.SyncCleanInstallFiles = nil
	m.SyncCleanInstallErr = nil
	m.OperationRunning = false
	m.OperationMode = ""
	m.Cursor = 0
	return m
}

func (m Model) withResetReviewStoreResetState() Model {
	m.OperationRunning = false
	m.ReviewStoreResetReport = reviewtransaction.StoreResetReport{}
	m.ReviewStoreResetSurveyErr = nil
	m.ReviewStoreResetErr = nil
	m.Cursor = 0
	return m
}
