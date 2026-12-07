package tui

import (
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/pipeline"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
	"github.com/gentleman-programming/gentle-ai/v5/internal/tui/screens"
	"github.com/gentleman-programming/gentle-ai/v5/internal/update"
)

const installReviewModeLabel = "review ON (global setting after successful installation)"

// View renders the current screen.
func (m Model) View() string {
	switch m.Screen {
	case ScreenWelcome:
		return m.viewWelcome()
	case ScreenUpgrade:
		return screens.RenderUpgradeWithWidth(m.UpdateResults, m.UpgradeReport, m.UpgradeErr,
			m.OperationRunning, m.UpdateCheckDone, m.Cursor, m.SpinnerFrame, m.Width)
	case ScreenSync:
		return screens.RenderSync(m.SyncFiles, m.SyncErr, m.OperationRunning, m.HasSyncRun, m.SpinnerFrame, m.SyncManualActions)
	case ScreenUpgradeSync:
		return m.viewUpgradeSync()
	case ScreenUninstallMode:
		return screens.RenderUninstallMode(m.Cursor)
	case ScreenUninstall:
		return screens.RenderUninstall(m.UninstallAgents, m.Cursor)
	case ScreenUninstallComponents:
		return screens.RenderUninstallComponents(m.UninstallComponents, m.Cursor)
	case ScreenUninstallEngramScope:
		return screens.RenderUninstallEngramScope(m.UninstallEngramProjectScopeAvailable, m.UninstallEngramScope, m.Cursor)
	case ScreenUninstallConfirm:
		return screens.RenderUninstallConfirm(m.UninstallMode, m.UninstallAgents, m.UninstallComponents,
			m.UninstallEngramScope, m.UninstallEngramProjectScopeAvailable, m.Cursor, m.OperationRunning, m.SpinnerFrame)
	case ScreenUninstallResult:
		return screens.RenderUninstallResult(m.UninstallResult, m.UninstallErr, m.UninstallMode,
			m.UninstallEngramScope, m.UninstallEngramProjectScopeAvailable, m.SyncCleanInstallFiles, m.SyncCleanInstallErr)
	case ScreenDetection:
		return screens.RenderDetection(m.Detection, m.Cursor)
	case ScreenClaudeModelPicker:
		return screens.RenderClaudeModelPicker(m.ClaudeModelPicker, m.Cursor, m.Height)
	case ScreenDependencyTree:
		return screens.RenderDependencyTree(m.DependencyPlan, m.Selection, m.Cursor)
	case ScreenReview:
		view := screens.RenderReview(m.Review, m.Cursor, installReviewModeLabel)
		if m.Err != nil {
			view += "\n\nError: " + m.Err.Error()
		}
		return view
	case ScreenInstalling:
		return screens.RenderInstalling(m.Progress.ViewModel(), screens.SpinnerChar(m.SpinnerFrame))
	case ScreenComplete:
		return screens.RenderComplete(m.completePayload())
	case ScreenBackups:
		return screens.RenderBackups(m.Backups, m.Cursor, m.BackupScroll, m.PinErr)
	case ScreenRestoreConfirm:
		if m.OperationRunning {
			return screens.RenderOperationRunning("Restoring Backup", "Applying backup...", m.SpinnerFrame)
		}
		return screens.RenderRestoreConfirm(m.SelectedBackup, m.Cursor)
	case ScreenRestoreResult:
		return screens.RenderRestoreResult(m.SelectedBackup, m.RestoreErr)
	case ScreenReviewStoreResetConfirm:
		return m.viewReviewStoreResetConfirm()
	case ScreenReviewStoreResetResult:
		return screens.RenderReviewStoreResetResult(m.ReviewStoreResetReport, m.ReviewStoreResetErr)
	case ScreenReviewMode:
		if m.OperationRunning {
			return screens.RenderOperationRunning("Receipt-Driven Development", "Loading review mode...", m.SpinnerFrame)
		}
		return screens.RenderReviewMode(m.ReviewModeStatus, m.ReviewModeErr, m.Cursor)
	case ScreenDeleteConfirm:
		return screens.RenderDeleteConfirm(m.SelectedBackup, m.Cursor)
	case ScreenDeleteResult:
		return screens.RenderDeleteResult(m.SelectedBackup, m.DeleteErr)
	case ScreenRenameBackup:
		return screens.RenderRenameBackup(m.SelectedBackup, m.BackupRenameText, m.BackupRenamePos)
	case ScreenUpdatePrompt:
		return screens.RenderUpdatePrompt(m.UpdateResults, m.Cursor, m.SpinnerFrame, m.UpdateCheckDone)
	}
	return ""
}

func (m Model) viewWelcome() string {
	banner := ""
	if m.UpdateCheckDone && update.HasUpdates(m.UpdateResults) {
		banner = "Updates available: " + update.UpdateSummaryLine(m.UpdateResults)
	}
	checkCompleted := m.UpdateCheckDone && m.UpdateCheckState == update.CheckCompleted
	return screens.RenderWelcomeWithViewport(m.Cursor, m.Version, banner, m.UpdateResults, checkCompleted, m.Width, m.Height)
}

func (m Model) viewUpgradeSync() string {
	view := screens.RenderUpgradeSyncWithWidth(m.UpdateResults, m.UpgradeReport, m.SyncFiles, m.UpgradeErr, m.SyncErr,
		m.OperationRunning, m.UpdateCheckDone, m.Cursor, m.SpinnerFrame, m.Width)
	if !m.OperationRunning && m.SyncErr == nil && len(m.SyncManualActions) > 0 {
		view += "\n\nManual actions required:\n- " + strings.Join(m.SyncManualActions, "\n- ")
	}
	return view
}

func (m Model) viewReviewStoreResetConfirm() string {
	if !m.OperationRunning {
		return screens.RenderReviewStoreResetConfirm(m.ReviewStoreResetReport, m.ReviewStoreResetSurveyErr, m.Cursor)
	}
	detail := "Surveying the review store..."
	if m.ReviewStoreResetReport.Schema != "" {
		detail = "Removing review store state..."
	}
	return screens.RenderOperationRunning("Reset Review Store", detail, m.SpinnerFrame)
}

func (m Model) completePayload() screens.CompletePayload {
	return screens.CompletePayload{
		ConfiguredAgents:    len(m.Selection.Agents),
		InstalledComponents: len(m.Selection.Components),
		FailedSteps:         extractFailedSteps(m.Execution),
		RollbackPerformed:   len(m.Execution.Rollback.Steps) > 0,
		RollbackComplete:    m.Execution.Rollback.Success,
		MissingDeps:         extractMissingDeps(m.Detection),
		AvailableUpdates:    extractAvailableUpdates(m.UpdateResults),
		ManualActions:       m.Execution.ManualActions,
	}
}

func extractFailedSteps(execution pipeline.ExecutionResult) []screens.FailedStep {
	var failed []screens.FailedStep
	for _, stage := range []pipeline.StageResult{execution.Prepare, execution.Apply} {
		for _, step := range stage.Steps {
			if step.Status == pipeline.StepStatusFailed {
				failed = append(failed, screens.FailedStep{ID: step.StepID, Error: errorText(step.Err, "unknown error")})
			}
		}
	}
	if len(failed) == 0 && execution.Err != nil {
		failed = []screens.FailedStep{{ID: "install", Error: execution.Err.Error()}}
	}
	return failed
}

func extractMissingDeps(detection system.DetectionResult) []screens.MissingDep {
	if detection.Dependencies.AllPresent {
		return nil
	}
	var missing []screens.MissingDep
	for _, dep := range detection.Dependencies.Dependencies {
		if !dep.Installed && dep.Required {
			missing = append(missing, screens.MissingDep{Name: dep.Name, InstallHint: dep.InstallHint})
		}
	}
	return missing
}

func extractAvailableUpdates(results []update.UpdateResult) []screens.UpdateInfo {
	var updates []screens.UpdateInfo
	for _, result := range results {
		if result.Status == update.UpdateAvailable {
			updates = append(updates, screens.UpdateInfo{
				Name:             result.Tool.Name,
				InstalledVersion: result.InstalledVersion,
				LatestVersion:    result.LatestVersion,
				UpdateHint:       result.UpdateHint,
			})
		}
	}
	return updates
}
