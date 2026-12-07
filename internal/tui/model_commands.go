package tui

import (
	"context"
	"errors"
	"os"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/pipeline"
	"github.com/gentleman-programming/gentle-ai/v5/internal/planner"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
	"github.com/gentleman-programming/gentle-ai/v5/internal/tui/screens"
	"github.com/gentleman-programming/gentle-ai/v5/internal/update"
	"github.com/gentleman-programming/gentle-ai/v5/internal/update/upgrade"
)

const (
	noAnimationEnv     = "LSH_NO_ANIMATION"
	tickInterval       = 100 * time.Millisecond
	spinnerFrames      = 10
	updateCheckTimeout = 10 * time.Second
)

func tuiAnimationsDisabled() bool {
	return os.Getenv(noAnimationEnv) == "1"
}

// tickCmd schedules the next spinner frame; nil with animations off.
func tickCmd() tea.Cmd {
	if tuiAnimationsDisabled() {
		return nil
	}
	return tea.Tick(tickInterval, func(t time.Time) tea.Msg { return TickMsg(t) })
}

func (m Model) handleTick() (tea.Model, tea.Cmd) {
	if tuiAnimationsDisabled() {
		return m, nil
	}
	upgradeScreen := m.Screen == ScreenUpgrade || m.Screen == ScreenUpgradeSync
	animate := (m.Screen == ScreenInstalling && !m.Progress.Done()) ||
		m.OperationRunning || (upgradeScreen && !m.UpdateCheckDone) ||
		(m.Screen == ScreenUpdatePrompt && !m.UpdateCheckDone)
	if !animate {
		return m, nil
	}
	m.SpinnerFrame = (m.SpinnerFrame + 1) % spinnerFrames
	return m, tickCmd()
}

// ─── update check ───────────────────────────────────────────────────────────

func homeDir() string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return home
	}
	return os.Getenv("HOME")
}

// updateCheckCommand runs the cooldown-gated update check; a zero ttl is the
// forced check.
func (m Model) updateCheckCommand(ttl time.Duration) tea.Cmd {
	version, profile, home := m.Version, m.Detection.System.Profile, homeDir()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), updateCheckTimeout)
		defer cancel()
		report := update.CheckAllWithCooldownReport(ctx, version, profile, home, ttl, tuiNowFn, updateCheckFn)
		return UpdateCheckResultMsg{Results: report.Results, State: report.State, Forced: ttl == 0}
	}
}

func (m Model) handleUpdateCheckResult(msg UpdateCheckResultMsg) (tea.Model, tea.Cmd) {
	m.UpdateResults = msg.Results
	m.UpdateCheckDone = true
	m.UpdateCheckState = msg.State
	for _, result := range msg.Results {
		if result.Status == update.CheckFailed {
			m.UpdateCheckState = update.CheckUnsuccessful
			break
		}
	}
	incomplete := m.UpdateCheckState == update.CheckSkipped || m.UpdateCheckState == update.CheckUnsuccessful
	if !msg.Forced && incomplete && (m.Screen == ScreenUpgrade || m.Screen == ScreenUpgradeSync) {
		m.UpdateCheckDone = false
		return m, tea.Batch(tickCmd(), m.updateCheckCommand(0))
	}
	if update.HasUpdates(m.UpdateResults) && m.Screen == ScreenWelcome {
		m.setScreen(ScreenUpdatePrompt)
	}
	return m, nil
}

// ─── upgrade and sync ───────────────────────────────────────────────────────

// applyUpgradeOutcome records an upgrade report or error and re-runs the
// update check, unless the upgrade asked the program to exit.
func (m Model) applyUpgradeOutcome(report upgrade.UpgradeReport, err error) (tea.Model, tea.Cmd) {
	m.UpgradeErr = err
	if err == nil {
		m.UpgradeReport = &report
		if report.ExitRequested {
			return m, tea.Quit
		}
	}
	m.UpdateResults = nil
	m.UpdateCheckDone = false
	return m, m.Init()
}

func (m Model) handleSyncDone(msg SyncDoneMsg) (tea.Model, tea.Cmd) {
	if m.Screen != ScreenSync && m.Screen != ScreenUpgradeSync {
		return m, nil
	}
	m.OperationRunning = false
	m.SyncFiles = msg.Files
	m.SyncManualActions = msg.ManualActions
	m.SyncErr = msg.Err
	m.HasSyncRun = true
	m.PendingSyncOverrides = nil
	return m, nil
}

func errUpgradeNotConfigured() error { return errors.New("upgrade function not configured") }

// runUpgrade calls the upgrade function captured with its inputs.
func (m Model) runUpgrade() func() (upgrade.UpgradeReport, error) {
	upgradeFn, results := m.UpgradeFn, m.UpdateResults
	return func() (upgrade.UpgradeReport, error) {
		if upgradeFn == nil {
			return upgrade.UpgradeReport{}, errUpgradeNotConfigured()
		}
		return upgradeFn(context.Background(), results), nil
	}
}

func (m Model) startUpgrade() tea.Cmd {
	run := m.runUpgrade()
	return func() tea.Msg {
		report, err := run()
		return UpgradeDoneMsg{Report: report, Err: err}
	}
}

func (m Model) startSync(overrides *model.SyncOverrides) tea.Cmd {
	syncFn, detailedFn := m.SyncFn, m.SyncDetailedFn
	return func() tea.Msg {
		if detailedFn != nil {
			files, actions, err := detailedFn(overrides)
			return SyncDoneMsg{Files: files, ManualActions: actions, Err: err}
		}
		if syncFn == nil {
			return SyncDoneMsg{Err: errors.New("sync function not configured")}
		}
		files, err := syncFn(overrides)
		return SyncDoneMsg{Files: files, Err: err}
	}
}

// startUpgradeSync runs the upgrade phase, then the sync phase whatever the
// upgrade outcome.
func (m Model) startUpgradeSync() tea.Cmd {
	run := m.runUpgrade()
	upgradePhase := func() tea.Msg {
		report, err := run()
		return UpgradePhaseCompletedMsg{Report: report, Err: err}
	}
	return tea.Sequence(upgradePhase, m.startSync(nil))
}

// ─── uninstall, backups ─────────────────────────────────────────────────────

func (m Model) handleUninstallDone(msg UninstallDoneMsg) (tea.Model, tea.Cmd) {
	if m.Screen != ScreenUninstallConfirm {
		return m, nil
	}
	m.OperationRunning = false
	m.UninstallResult = msg.Result
	m.UninstallErr = msg.Err
	m.SyncCleanInstallFiles = msg.SyncFiles
	m.SyncCleanInstallErr = msg.SyncErr
	m.setScreen(ScreenUninstallResult)
	return m, nil
}

func (m Model) restoreBackup() tea.Cmd {
	restoreFn, manifest := m.RestoreFn, m.SelectedBackup
	return func() tea.Msg {
		return BackupRestoreMsg{Err: restoreFn(manifest)}
	}
}

func (m Model) handleBackupRestore(msg BackupRestoreMsg) (tea.Model, tea.Cmd) {
	if m.Screen != ScreenRestoreConfirm {
		return m, nil
	}
	m.OperationRunning = false
	m.RestoreErr = msg.Err
	m.setScreen(ScreenRestoreResult)
	return m, nil
}

// ─── review store reset ─────────────────────────────────────────────────────

func (m Model) startReviewStoreResetSurvey() tea.Cmd {
	surveyFn := m.ReviewStoreResetSurveyFn
	return func() tea.Msg {
		if surveyFn == nil {
			return ReviewStoreResetSurveyedMsg{Err: errors.New("review store survey is not available in this build")}
		}
		report, err := surveyFn()
		return ReviewStoreResetSurveyedMsg{Report: report, Err: err}
	}
}

func (m Model) startReviewStoreReset() tea.Cmd {
	resetFn := m.ReviewStoreResetFn
	return func() tea.Msg {
		if resetFn == nil {
			return ReviewStoreResetDoneMsg{Err: errors.New("review store reset is not available in this build")}
		}
		report, err := resetFn()
		return ReviewStoreResetDoneMsg{Report: report, Err: err}
	}
}

func (m Model) handleReviewStoreResetSurveyed(msg ReviewStoreResetSurveyedMsg) (tea.Model, tea.Cmd) {
	if m.Screen != ScreenReviewStoreResetConfirm {
		return m, nil
	}
	m.OperationRunning = false
	m.ReviewStoreResetReport = msg.Report
	m.ReviewStoreResetSurveyErr = msg.Err
	m.Cursor = screens.ReviewStoreResetConfirmDefaultCursor(msg.Report, msg.Err)
	return m, nil
}

// ─── review mode ────────────────────────────────────────────────────────────

const errReviewModeUpdateUnavailable = "review mode update is not available in this build"

func (m Model) startReviewModeLoad() tea.Cmd {
	cwdFn, statusFn := m.ReviewModeCwdFn, m.ReviewModeStatusFn
	return func() tea.Msg {
		cwd, err := cwdFn()
		if err != nil {
			return ReviewModeLoadedMsg{Err: err}
		}
		if statusFn == nil {
			return ReviewModeLoadedMsg{Err: errors.New("review mode status is not available in this build")}
		}
		status, err := statusFn(context.Background(), cwd)
		return ReviewModeLoadedMsg{Status: status, Err: err}
	}
}

// setGlobalReviewMode is the shared body of the review mode update and the
// post-install save.
func (m Model) setGlobalReviewMode(enabled bool) func() (reviewtransaction.RDDModeStatus, error) {
	cwdFn, setFn := m.ReviewModeCwdFn, m.ReviewModeSetGlobalFn
	return func() (reviewtransaction.RDDModeStatus, error) {
		cwd, err := cwdFn()
		if err != nil {
			return reviewtransaction.RDDModeStatus{}, err
		}
		if setFn == nil {
			return reviewtransaction.RDDModeStatus{}, errors.New(errReviewModeUpdateUnavailable)
		}
		return setFn(context.Background(), cwd, enabled)
	}
}

func (m Model) startReviewModeUpdate(enabled bool) tea.Cmd {
	set := m.setGlobalReviewMode(enabled)
	return func() tea.Msg {
		status, err := set()
		return ReviewModeUpdatedMsg{Status: status, Err: err}
	}
}

func (m Model) persistInstallReviewMode() tea.Cmd {
	set := m.setGlobalReviewMode(true)
	return func() tea.Msg {
		status, err := set()
		return InstallReviewModePersistedMsg{Status: status, Err: err}
	}
}

func (m Model) handleReviewModeLoaded(msg ReviewModeLoadedMsg) (tea.Model, tea.Cmd) {
	if m.Screen != ScreenReviewMode {
		return m, nil
	}
	m.OperationRunning = false
	m.ReviewModeStatus = msg.Status
	m.ReviewModeErr = msg.Err
	if msg.Err != nil {
		m.ReviewModeStatus = reviewtransaction.RDDModeStatus{}
	}
	return m, nil
}

func (m Model) handleReviewModeUpdated(msg ReviewModeUpdatedMsg) (tea.Model, tea.Cmd) {
	if m.Screen != ScreenReviewMode {
		return m, nil
	}
	m.OperationRunning = false
	m.ReviewModeErr = msg.Err
	if msg.Err != nil {
		return m, nil
	}
	m.ReviewModeStatus = msg.Status
	m.setScreen(ScreenWelcome)
	return m, nil
}

func (m Model) handleInstallReviewModePersisted(msg InstallReviewModePersistedMsg) (tea.Model, tea.Cmd) {
	if m.Screen != ScreenInstalling {
		return m, nil
	}
	m.InstallReviewModePersisting = false
	m.InstallReviewModePersistErr = msg.Err
	if msg.Err != nil {
		m.Progress.AppendLog("FAILED: save global review mode — %v", msg.Err)
		m.Execution.ManualActions = append(m.Execution.ManualActions,
			"review mode was not saved. Retry with `lsh review mode enable --scope global`.")
	}
	return m, nil
}

// ─── install pipeline ───────────────────────────────────────────────────────

// buildProgressLabels lists the install steps in the order the pipeline runs
// them.
func buildProgressLabels(plan planner.ResolvedPlan, communityTools []model.CommunityToolID) []string {
	labels := []string{"prepare:check-dependencies", "prepare:backup-snapshot", "apply:rollback-restore"}
	for _, agent := range plan.Agents {
		labels = append(labels, "agent:"+string(agent))
	}
	for _, tool := range communityTools {
		labels = append(labels, "community-tool:"+string(tool))
	}
	for _, component := range plan.OrderedComponents {
		labels = append(labels, "component:"+string(component))
	}
	return labels
}

// startInstalling opens the progress screen and, with an executor, starts
// the pipeline and the progress stream. It does not clear Err.
func (m Model) startInstalling() (tea.Model, tea.Cmd) {
	m.setScreen(ScreenInstalling)
	m.SpinnerFrame = 0
	m.Progress = NewProgressState(buildProgressLabels(m.DependencyPlan, m.Selection.CommunityTools))
	m.Progress.Start(0)
	m.Progress.AppendLog("starting installation")
	if m.ExecuteFn == nil {
		return m, tickCmd()
	}

	m.pipelineRunning = true
	m.installRunID++
	run := newInstallProgressRun()
	m.progressRun = run
	execute, selection, plan, detection := m.ExecuteFn, m.Selection, m.DependencyPlan, m.Detection
	pipelineCmd := func() tea.Msg {
		run.complete(execute(selection, plan, detection, run.publish))
		return nil
	}
	return m, tea.Batch(pipelineCmd, tickCmd(), m.nextProgressCommand())
}

func (m Model) nextProgressCommand() tea.Cmd {
	if m.progressRun == nil {
		return nil
	}
	return progressEventCommand(m.progressRun, m.installRunID)
}

func (m Model) findProgressItem(stepID string) int {
	for i, item := range m.Progress.Items {
		if item.Label == stepID {
			return i
		}
	}
	return -1
}

// acceptsRun reports whether a message of runID belongs to the active run.
// Run ID 0 is always accepted.
func (m Model) acceptsRun(runID uint64) bool {
	return runID == 0 || (m.progressRun != nil && runID == m.installRunID && m.pipelineRunning)
}

func (m Model) handleStepProgress(msg StepProgressMsg) (tea.Model, tea.Cmd) {
	if m.Screen != ScreenInstalling || !m.acceptsRun(msg.RunID) {
		return m, nil
	}
	index := m.findProgressItem(msg.StepID)
	if index < 0 {
		if msg.StepID == "" {
			return m, m.nextProgressCommand()
		}
		m.Progress.Items = append(m.Progress.Items, ProgressItem{Label: msg.StepID, Status: ProgressStatusPending, Nested: true})
		index = len(m.Progress.Items) - 1
	}
	switch msg.Status {
	case pipeline.StepStatusRunning:
		m.Progress.Start(index)
		m.Progress.AppendLog("running: %s", msg.StepID)
	case pipeline.StepStatusSucceeded:
		m.Progress.Mark(index, string(pipeline.StepStatusSucceeded))
		m.Progress.AppendLog("done: %s", msg.StepID)
	case pipeline.StepStatusSkipped:
		m.Progress.Mark(index, string(pipeline.StepStatusSkipped))
		m.Progress.AppendLog("skipped: %s — %s", msg.StepID, errorText(msg.Err, "unsupported"))
	case pipeline.StepStatusFailed:
		m.Progress.Mark(index, string(pipeline.StepStatusFailed))
		m.Progress.AppendLog("FAILED: %s — %s", msg.StepID, errorText(msg.Err, "unknown error"))
	}
	return m, m.nextProgressCommand()
}

func errorText(err error, fallback string) string {
	if err == nil {
		return fallback
	}
	return err.Error()
}

func (m Model) handlePipelineDone(msg PipelineDoneMsg) (tea.Model, tea.Cmd) {
	if !m.acceptsRun(msg.RunID) {
		return m, nil
	}
	result := msg.Result
	m.Execution = result
	m.pipelineRunning = false
	m.progressRun = nil

	previous := m.Progress
	m.Progress = ProgressFromExecution(result)
	if previous.Logs != nil {
		m.Progress.Logs = append([]string{}, previous.Logs...)
	}
	for _, item := range previous.Items {
		if item.Nested && m.findProgressItem(item.Label) < 0 {
			m.Progress.Items = append(m.Progress.Items, item)
		}
	}
	for _, stage := range []pipeline.StageResult{result.Prepare, result.Apply} {
		for _, step := range stage.Steps {
			if step.Status == pipeline.StepStatusFailed && step.Err != nil {
				m.Progress.AppendLog("FAILED: %s — %v", step.StepID, step.Err)
			}
		}
	}

	if result.Err != nil {
		m.Progress.AppendLog("pipeline completed with errors")
		return m, nil
	}
	m.Progress.AppendLog("pipeline completed successfully")
	m.InstallReviewModePersisting = true
	m.InstallReviewModePersistErr = nil
	m.Progress.AppendLog("enabling global review mode")
	return m, m.persistInstallReviewMode()
}
