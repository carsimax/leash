package tui

import (
	"errors"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/planner"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
	"github.com/gentleman-programming/gentle-ai/v5/internal/tui/screens"
	"github.com/gentleman-programming/gentle-ai/v5/internal/update"
)

// handleKeyPress handles a key on every screen except the rename field.
func (m Model) handleKeyPress(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if m.Screen == ScreenClaudeModelPicker {
		if next, handled := m.handlePickerKey(key); handled {
			return next, nil
		}
	}
	if m.Screen == ScreenUpdatePrompt {
		return m.handleUpdatePromptKey(key)
	}
	if m.OperationRunning && key != "q" && key != "ctrl+c" {
		return m, nil
	}

	switch key {
	case "ctrl+c", "q":
		return m, tea.Quit
	case "up", "k":
		m.moveCursorUp()
	case "down", "j":
		m.moveCursorDown()
	case "esc":
		if m.Screen == ScreenInstalling && (m.pipelineRunning || m.InstallReviewModePersisting) {
			return m, nil
		}
		return m.goBack(), nil
	case " ":
		m.toggleCurrentOption()
	case "r":
		m.startBackupRename()
	case "d":
		m.selectBackupForDelete()
	case "p":
		m.toggleBackupPin()
	case "enter":
		return m.confirmSelection()
	}
	return m, nil
}

// optionCount is the number of cursor positions on the current screen.
func (m Model) optionCount() int {
	if m.OperationRunning {
		return 0
	}
	switch m.Screen {
	case ScreenWelcome:
		return len(screens.WelcomeOptions(m.UpdateResults, m.UpdateCheckDone))
	case ScreenUpgrade:
		if m.UpgradeReport != nil || m.UpgradeErr != nil || !m.UpdateCheckDone {
			return 0
		}
		return 1
	case ScreenSync:
		if m.HasSyncRun {
			return 0
		}
		return 1
	case ScreenUpgradeSync:
		if m.HasSyncRun || m.UpgradeReport != nil || m.UpgradeErr != nil {
			return 0
		}
		return 1
	case ScreenUninstallMode:
		return len(screens.UninstallModeOptions()) + 1
	case ScreenUninstall:
		return len(screens.UninstallAgentOptions()) + 2
	case ScreenUninstallComponents:
		return len(screens.UninstallComponentOptions()) + 2
	case ScreenUninstallEngramScope:
		if m.shouldShowUninstallEngramScopeSelection() {
			return 4
		}
		return 2
	case ScreenUninstallConfirm, ScreenRestoreConfirm, ScreenDeleteConfirm:
		return 2
	case ScreenDetection:
		return len(screens.DetectionOptions())
	case ScreenDependencyTree:
		return len(screens.DependencyTreeOptions())
	case ScreenReview:
		return len(screens.ReviewOptions())
	case ScreenClaudeModelPicker:
		return screens.ClaudeModelPickerOptionCount(m.ClaudeModelPicker)
	case ScreenBackups:
		return len(m.Backups) + 1
	case ScreenReviewStoreResetConfirm:
		return screens.ReviewStoreResetConfirmOptionCount(m.ReviewStoreResetReport, m.ReviewStoreResetSurveyErr)
	case ScreenReviewMode:
		return len(screens.ReviewModeOptions(m.ReviewModeStatus, m.ReviewModeErr))
	case ScreenUpdatePrompt:
		return len(screens.UpdatePromptOptions())
	}
	return 0
}

func (m Model) isScrollableScreen() bool {
	return m.Screen == ScreenBackups
}

func (m *Model) moveCursorUp() {
	count := m.optionCount()
	if count > 0 {
		if m.Cursor > 0 {
			m.Cursor--
		} else if !m.isScrollableScreen() {
			m.Cursor = count - 1
		}
	}
	if m.isScrollableScreen() && m.Cursor < m.BackupScroll {
		m.BackupScroll = m.Cursor
	}
}

func (m *Model) moveCursorDown() {
	count := m.optionCount()
	if m.Cursor+1 < count {
		m.Cursor++
	} else if count > 0 && !m.isScrollableScreen() {
		m.Cursor = 0
	}
	if m.isScrollableScreen() && m.Cursor >= m.BackupScroll+screens.BackupMaxVisible {
		m.BackupScroll = m.Cursor - (screens.BackupMaxVisible - 1)
	}
}

// goBack applies Esc on the current screen.
func (m Model) goBack() Model {
	switch m.Screen {
	case ScreenClaudeModelPicker:
		if m.ModelConfigMode {
			m.ModelConfigMode = false
			m.setScreen(ScreenWelcome)
			return m
		}
	case ScreenDependencyTree:
		return m.enterPreviousPickerScreen()
	case ScreenSync:
		m.PendingSyncOverrides = nil
	case ScreenRestoreResult:
		return m.finishBackupResult(false)
	case ScreenDeleteResult:
		return m.finishBackupResult(true)
	case ScreenUninstallEngramScope:
		m.setScreen(m.uninstallScopeBackScreen())
		return m
	case ScreenUninstallConfirm:
		return m.leaveUninstallConfirm()
	case ScreenUninstallResult:
		m = m.withResetUninstallState()
		m.setScreen(ScreenWelcome)
		return m
	}
	if previous, ok := PreviousScreen(m.Screen); ok {
		m.setScreen(previous)
	}
	return m
}

// confirmSelection applies Enter on the current screen.
func (m Model) confirmSelection() (tea.Model, tea.Cmd) {
	switch m.Screen {
	case ScreenWelcome:
		return m.confirmWelcome()
	case ScreenDetection:
		if m.Cursor == 0 {
			return m.advanceToNextPickerScreen(), nil
		}
		m.setScreen(ScreenWelcome)
	case ScreenClaudeModelPicker:
		if m.ModelConfigMode {
			m.ModelConfigMode = false
			m.setScreen(ScreenWelcome)
			return m, nil
		}
		return m.enterPreviousPickerScreen(), nil
	case ScreenDependencyTree:
		if m.Cursor == 0 {
			m.Review = planner.BuildReviewPayload(m.Selection, m.DependencyPlan)
			m.setScreen(ScreenReview)
			return m, nil
		}
		return m.enterPreviousPickerScreen(), nil
	case ScreenReview:
		if m.Cursor == 0 {
			m.Err = nil
			return m.startInstalling()
		}
		m.setScreen(ScreenDependencyTree)
	case ScreenInstalling:
		return m.confirmInstalling(), nil
	case ScreenComplete:
		return m, tea.Quit
	case ScreenUpgrade:
		return m.confirmUpgrade()
	case ScreenSync:
		return m.confirmSync()
	case ScreenUpgradeSync:
		return m.confirmUpgradeSync()
	case ScreenBackups, ScreenRestoreConfirm, ScreenRestoreResult, ScreenDeleteConfirm, ScreenDeleteResult:
		return m.confirmBackupScreen()
	case ScreenReviewStoreResetConfirm:
		return m.confirmReviewStoreReset()
	case ScreenReviewStoreResetResult:
		m = m.withResetReviewStoreResetState()
		m.setScreen(ScreenWelcome)
	case ScreenReviewMode:
		return m.confirmReviewMode()
	case ScreenUninstallMode, ScreenUninstall, ScreenUninstallComponents,
		ScreenUninstallEngramScope, ScreenUninstallConfirm, ScreenUninstallResult:
		return m.confirmUninstallScreen()
	case ScreenUpdatePrompt:
		return m.confirmUpdatePrompt()
	}
	return m, nil
}

// ─── welcome ────────────────────────────────────────────────────────────────

func (m Model) confirmWelcome() (tea.Model, tea.Cmd) {
	options := screens.WelcomeOptions(m.UpdateResults, m.UpdateCheckDone)
	if m.Cursor < 0 || m.Cursor >= len(options) {
		return m, nil
	}
	label := options[m.Cursor]
	if strings.HasPrefix(label, "Upgrade tools") {
		label = "Upgrade tools"
	}
	switch label {
	case "Start installation":
		m.setScreen(ScreenDetection)
	case "Upgrade tools":
		return m.enterUpgradeScreen(ScreenUpgrade)
	case "Sync configs":
		m = m.withResetOperationState()
		m.setScreen(ScreenSync)
	case "Upgrade + Sync":
		return m.enterUpgradeScreen(ScreenUpgradeSync)
	case "Configure models":
		m.ModelConfigMode = true
		m.applyPickerEntry(ScreenClaudeModelPicker)
	case "Manage backups":
		m.setScreen(ScreenBackups)
	case "Reset review store":
		m = m.withResetReviewStoreResetState()
		m.OperationRunning = true
		m.setScreen(ScreenReviewStoreResetConfirm)
		return m, tea.Batch(m.startReviewStoreResetSurvey(), tickCmd())
	case "Receipt-Driven Development":
		m.OperationRunning = true
		m.ReviewModeStatus = reviewtransaction.RDDModeStatus{}
		m.ReviewModeErr = nil
		m.setScreen(ScreenReviewMode)
		return m, m.startReviewModeLoad()
	case "Managed uninstall":
		m.setScreen(ScreenUninstallMode)
	case "Quit":
		return m, tea.Quit
	}
	return m, nil
}

// enterUpgradeScreen opens the upgrade or upgrade+sync screen and makes sure
// an update check is running or done.
func (m Model) enterUpgradeScreen(screen Screen) (tea.Model, tea.Cmd) {
	m = m.withResetOperationState()
	m.setScreen(screen)
	switch {
	case m.UpdateCheckDone && m.UpdateCheckState != update.CheckCompleted:
		m.UpdateCheckDone = false
		return m, tea.Batch(tickCmd(), m.updateCheckCommand(0))
	case !m.UpdateCheckDone:
		return m, tickCmd()
	}
	return m, nil
}

// ─── install flow and picker chain ──────────────────────────────────────────

func (m Model) shouldShowClaudeModelPickerScreen() bool {
	return m.ModelConfigMode
}

func (m Model) pickerFlowSlice() []Screen {
	if m.shouldShowClaudeModelPickerScreen() {
		return []Screen{ScreenDetection, ScreenClaudeModelPicker, ScreenDependencyTree}
	}
	return []Screen{ScreenDetection, ScreenDependencyTree}
}

func (m Model) pickerIndex() int {
	for i, screen := range m.pickerFlowSlice() {
		if screen == m.Screen {
			return i
		}
	}
	return -1
}

func (m Model) pickerNextScreen() (Screen, bool) {
	flow := m.pickerFlowSlice()
	index := m.pickerIndex()
	if index < 0 || index+1 >= len(flow) {
		return ScreenUnknown, false
	}
	return flow[index+1], true
}

func (m Model) pickerPreviousScreen() (Screen, bool) {
	index := m.pickerIndex()
	if index <= 0 {
		return ScreenUnknown, false
	}
	return m.pickerFlowSlice()[index-1], true
}

// applyPickerEntry enters a chain screen, initialising the picker when it is
// the target. It does not build the dependency plan.
func (m *Model) applyPickerEntry(next Screen) tea.Cmd {
	if next == ScreenClaudeModelPicker {
		m.ClaudeModelPicker = screens.NewClaudeModelPickerStateFromPhaseAssignments(m.claudePickerAssignments())
	}
	m.setScreen(next)
	return nil
}

func (m Model) claudePickerAssignments() map[string]model.ClaudePhaseAssignment {
	if len(m.Selection.ClaudePhaseAssignments) > 0 {
		return m.Selection.ClaudePhaseAssignments
	}
	return model.ClaudePhaseAssignmentsFromLegacy(m.Selection.ClaudeModelAssignments)
}

// advanceToNextPickerScreen enters the next chain screen, building the plan
// first when that is the dependency tree.
func (m Model) advanceToNextPickerScreen() Model {
	next, ok := m.pickerNextScreen()
	if !ok {
		return m
	}
	if next == ScreenDependencyTree {
		m.buildDependencyPlan()
	}
	m.applyPickerEntry(next)
	return m
}

func (m Model) enterPreviousPickerScreen() Model {
	if previous, ok := m.pickerPreviousScreen(); ok {
		m.applyPickerEntry(previous)
	}
	return m
}

func (m *Model) buildDependencyPlan() {
	plan, err := planner.NewResolver(planner.MVPGraph()).Resolve(m.Selection)
	if err != nil {
		m.Err = err
		m.DependencyPlan = planner.ResolvedPlan{}
		return
	}
	m.DependencyPlan = plan
}

// handlePickerKey lets the model picker consume a key first.
func (m Model) handlePickerKey(key string) (Model, bool) {
	modeBefore := m.ClaudeModelPicker.Mode
	handled, assignments := screens.HandleClaudeModelPickerNav(key, &m.ClaudeModelPicker, m.Cursor)
	if !handled {
		return m, false
	}
	if m.ClaudeModelPicker.Mode != modeBefore {
		m.Cursor = 0
	}
	if assignments == nil {
		return m, true
	}
	legacy := claudePhaseAssignmentsToLegacy(assignments)
	m.Selection.ClaudePhaseAssignments = assignments
	m.Selection.ClaudeModelAssignments = legacy
	if m.ModelConfigMode {
		m.ModelConfigMode = false
		m.PendingSyncOverrides = &model.SyncOverrides{
			TargetAgents:           []model.AgentID{model.AgentClaudeCode},
			ClaudeModelAssignments: claudePhaseAssignmentsToLegacy(assignments),
			ClaudePhaseAssignments: assignments,
		}
		m = m.withResetSyncState()
		m.setScreen(ScreenSync)
		return m, true
	}
	return m.advanceToNextPickerScreen(), true
}

// claudePhaseAssignmentsToLegacy keeps the model of every entry whose model
// is valid; nil for an empty map.
func claudePhaseAssignmentsToLegacy(assignments map[string]model.ClaudePhaseAssignment) map[string]model.ClaudeModelAlias {
	if len(assignments) == 0 {
		return nil
	}
	legacy := make(map[string]model.ClaudeModelAlias, len(assignments))
	for role, assignment := range assignments {
		if assignment.Model.Valid() {
			legacy[role] = assignment.Model
		}
	}
	return legacy
}

func (m Model) confirmInstalling() Model {
	if m.Progress.Done() && !m.pipelineRunning && !m.InstallReviewModePersisting {
		m.setScreen(ScreenComplete)
		return m
	}
	if m.ExecuteFn == nil && !m.pipelineRunning {
		m.Progress.Mark(m.Progress.Current, "succeeded")
		if m.Progress.Done() && !m.InstallReviewModePersisting {
			m.setScreen(ScreenComplete)
		}
	}
	return m
}

// ─── upgrade and sync ───────────────────────────────────────────────────────

func (m Model) confirmUpgrade() (tea.Model, tea.Cmd) {
	switch {
	case m.OperationRunning:
		return m, nil
	case m.UpgradeReport != nil || m.UpgradeErr != nil:
		m = m.withResetOperationState()
		m.setScreen(ScreenWelcome)
		return m, nil
	case !m.UpdateCheckDone:
		return m, nil
	case !update.HasUpdates(m.UpdateResults):
		m.setScreen(ScreenWelcome)
		return m, nil
	}
	m.OperationRunning = true
	m.OperationMode = "upgrade"
	return m, tea.Batch(tickCmd(), m.startUpgrade())
}

func (m Model) confirmSync() (tea.Model, tea.Cmd) {
	switch {
	case m.OperationRunning:
		return m, nil
	case m.HasSyncRun:
		m = m.withResetOperationState()
		m.setScreen(ScreenWelcome)
		return m, nil
	}
	m.OperationRunning = true
	m.OperationMode = "sync"
	return m, tea.Batch(tickCmd(), m.startSync(m.PendingSyncOverrides))
}

func (m Model) confirmUpgradeSync() (tea.Model, tea.Cmd) {
	switch {
	case m.OperationRunning:
		return m, nil
	case m.HasSyncRun || m.UpgradeReport != nil || m.UpgradeErr != nil:
		m = m.withResetOperationState()
		m.setScreen(ScreenWelcome)
		return m, nil
	case !m.UpdateCheckDone:
		return m, nil
	}
	m.OperationRunning = true
	m.OperationMode = "upgrade-sync"
	return m, tea.Batch(tickCmd(), m.startUpgradeSync())
}

// ─── backups ────────────────────────────────────────────────────────────────

func (m Model) hasBackupAtCursor() bool {
	return m.Screen == ScreenBackups && m.Cursor >= 0 && m.Cursor < len(m.Backups)
}

func (m Model) confirmBackupScreen() (tea.Model, tea.Cmd) {
	switch m.Screen {
	case ScreenBackups:
		if m.hasBackupAtCursor() {
			m.SelectedBackup = m.Backups[m.Cursor]
			m.setScreen(ScreenRestoreConfirm)
		} else {
			m.setScreen(ScreenWelcome)
		}
	case ScreenRestoreConfirm:
		if m.Cursor != 0 {
			m.setScreen(ScreenBackups)
			return m, nil
		}
		m.OperationRunning = true
		if m.RestoreFn == nil {
			m.OperationRunning = false
			m.Err = errors.New("restore not available")
			return m, nil
		}
		return m, m.restoreBackup()
	case ScreenRestoreResult:
		return m.finishBackupResult(false), nil
	case ScreenDeleteConfirm:
		if m.Cursor != 0 {
			m.setScreen(ScreenBackups)
			return m, nil
		}
		if m.DeleteBackupFn != nil {
			m.DeleteErr = m.DeleteBackupFn(m.SelectedBackup)
		}
		m.setScreen(ScreenDeleteResult)
	case ScreenDeleteResult:
		return m.finishBackupResult(true), nil
	}
	return m, nil
}

func (m Model) finishBackupResult(clearDelete bool) Model {
	if m.ListBackupsFn != nil {
		m.Backups = m.ListBackupsFn()
	}
	if clearDelete {
		m.DeleteErr = nil
	}
	m.setScreen(ScreenBackups)
	return m
}

func (m *Model) startBackupRename() {
	if !m.hasBackupAtCursor() {
		return
	}
	m.SelectedBackup = m.Backups[m.Cursor]
	m.BackupRenameText = m.SelectedBackup.Description
	m.BackupRenamePos = len([]rune(m.BackupRenameText))
	m.setScreen(ScreenRenameBackup)
}

func (m *Model) selectBackupForDelete() {
	if !m.hasBackupAtCursor() {
		return
	}
	m.SelectedBackup = m.Backups[m.Cursor]
	m.setScreen(ScreenDeleteConfirm)
}

func (m *Model) toggleBackupPin() {
	if !m.hasBackupAtCursor() {
		return
	}
	m.PinErr = nil
	if m.TogglePinFn != nil {
		if err := m.TogglePinFn(m.Backups[m.Cursor]); err != nil {
			m.PinErr = err
			return
		}
	}
	if m.ListBackupsFn != nil {
		m.Backups = m.ListBackupsFn()
	}
}

// handleRenameInput edits the backup description. Every key lands here,
// including ctrl+c, which the field swallows.
func (m Model) handleRenameInput(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	text := []rune(m.BackupRenameText)
	switch msg.Type {
	case tea.KeyEnter:
		if m.RenameBackupFn != nil {
			_ = m.RenameBackupFn(m.SelectedBackup, m.BackupRenameText)
		}
		if m.ListBackupsFn != nil {
			m.Backups = m.ListBackupsFn()
		}
		m.setScreen(ScreenBackups)
	case tea.KeyEsc:
		m.setScreen(ScreenBackups)
	case tea.KeyBackspace:
		if m.BackupRenamePos > 0 {
			pos := m.BackupRenamePos
			m.BackupRenameText = string(append(text[:pos-1:pos-1], text[pos:]...))
			m.BackupRenamePos--
		}
	case tea.KeyLeft:
		if m.BackupRenamePos > 0 {
			m.BackupRenamePos--
		}
	case tea.KeyRight:
		if m.BackupRenamePos < len(text) {
			m.BackupRenamePos++
		}
	case tea.KeyRunes:
		pos := m.BackupRenamePos
		edited := make([]rune, 0, len(text)+len(msg.Runes))
		edited = append(edited, text[:pos]...)
		edited = append(edited, msg.Runes...)
		edited = append(edited, text[pos:]...)
		m.BackupRenameText = string(edited)
		m.BackupRenamePos += len(msg.Runes)
	}
	return m, nil
}

// ─── review store reset and review mode ─────────────────────────────────────

func (m Model) confirmReviewStoreReset() (tea.Model, tea.Cmd) {
	options := screens.ReviewStoreResetConfirmOptions(m.ReviewStoreResetReport, m.ReviewStoreResetSurveyErr)
	if m.Cursor == 0 && len(options) == 2 {
		m.OperationRunning = true
		return m, tea.Batch(m.startReviewStoreReset(), tickCmd())
	}
	m = m.withResetReviewStoreResetState()
	m.setScreen(ScreenWelcome)
	return m, nil
}

func (m Model) confirmReviewMode() (tea.Model, tea.Cmd) {
	options := screens.ReviewModeOptions(m.ReviewModeStatus, m.ReviewModeErr)
	if m.Cursor != 0 || len(options) == 1 {
		m.setScreen(ScreenWelcome)
		return m, nil
	}
	m.OperationRunning = true
	m.ReviewModeErr = nil
	enabled := m.ReviewModeStatus.Global != reviewtransaction.RDDModeOn
	return m, tea.Batch(m.startReviewModeUpdate(enabled), tickCmd())
}

// ─── update prompt ──────────────────────────────────────────────────────────

func (m Model) handleUpdatePromptKey(key string) (tea.Model, tea.Cmd) {
	last := len(screens.UpdatePromptOptions()) - 1
	switch key {
	case "ctrl+c", "q":
		return m, tea.Quit
	case "esc", "c":
		m.setScreen(ScreenWelcome)
	case "up":
		if m.Cursor <= 0 {
			m.Cursor = last
		} else {
			m.Cursor--
		}
	case "down":
		if m.Cursor >= last {
			m.Cursor = 0
		} else {
			m.Cursor++
		}
	case "u":
		return m.startPromptUpgrade()
	case "v":
		m.openUpdateReleaseURL()
	case "enter":
		return m.confirmUpdatePrompt()
	}
	return m, nil
}

func (m Model) confirmUpdatePrompt() (tea.Model, tea.Cmd) {
	switch m.Cursor {
	case 0:
		return m.startPromptUpgrade()
	case 1:
		m.openUpdateReleaseURL()
		return m, nil
	}
	m.setScreen(ScreenWelcome)
	return m, nil
}

func (m Model) startPromptUpgrade() (tea.Model, tea.Cmd) {
	if m.OperationRunning {
		return m, nil
	}
	m.OperationRunning = true
	m.OperationMode = "upgrade"
	m.setScreen(ScreenUpgrade)
	return m, tea.Batch(tickCmd(), m.startUpgrade())
}

// openUpdateReleaseURL opens the release notes of the first available update,
// printing the URL when no browser can be started.
func (m Model) openUpdateReleaseURL() {
	for _, result := range m.UpdateResults {
		if result.Status != update.UpdateAvailable || result.ReleaseURL == "" {
			continue
		}
		if err := tuiOpenBrowserFn(result.ReleaseURL); err != nil {
			fmt.Println("Release notes: " + result.ReleaseURL)
		}
		return
	}
}
