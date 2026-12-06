package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/gentleman-programming/gentle-ai/v5/internal/backup"
	"github.com/gentleman-programming/gentle-ai/v5/internal/cli"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/uninstall"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/pipeline"
	"github.com/gentleman-programming/gentle-ai/v5/internal/planner"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
	"github.com/gentleman-programming/gentle-ai/v5/internal/statecoord"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
	"github.com/gentleman-programming/gentle-ai/v5/internal/tui"
	"github.com/gentleman-programming/gentle-ai/v5/internal/update"
	"github.com/gentleman-programming/gentle-ai/v5/internal/update/upgrade"
)

// Seams that tests replace.
var (
	runTUI = func(m tea.Model, opts ...tea.ProgramOption) (tea.Model, error) {
		return tea.NewProgram(m, opts...).Run()
	}
	appUserHomeDir          = os.UserHomeDir
	appStateWriteReconciled = state.WriteReconciled
)

// startTUI builds the interactive model, wires it to the same operations the
// CLI uses and runs it.
func startTUI(detection system.DetectionResult) error {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("resolve user home directory: %w", err)
	}
	installed, err := state.Read(homeDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("read install state: %w", err)
	}

	m := tui.NewModel(detection, Version, installed)
	m.ExecuteFn = tuiExecute
	m.RestoreFn = tuiRestore
	m.DeleteBackupFn = backup.DeleteBackup
	m.RenameBackupFn = backup.RenameBackup
	m.TogglePinFn = backup.TogglePin
	m.ListBackupsFn = ListBackups
	m.Backups = ListBackups()
	m.UpgradeFn = tuiUpgrade(cli.ResolveInstallProfile(detection), homeDir)
	m.SyncFn = tuiSync(homeDir)
	m.SyncDetailedFn = tuiSyncDetailed(homeDir)
	m.UninstallFn = tuiUninstall(homeDir)
	m.UninstallWithEngramScopeFn = tuiUninstallWithEngramScope(homeDir)
	m.ReviewStoreResetSurveyFn = tuiReviewStore(reviewtransaction.SurveyReviewStore)
	m.ReviewStoreResetFn = tuiReviewStore(reviewtransaction.ResetReviewStore)

	_, err = runTUI(m, tea.WithAltScreen())
	return err
}

func tuiRestore(manifest backup.Manifest) error {
	roots, err := cli.StandaloneRestoreRoots(manifest)
	if err != nil {
		return err
	}
	return backup.RestoreService{Roots: roots}.Restore(manifest)
}

func tuiUpgrade(profile system.PlatformProfile, homeDir string) tui.UpgradeFunc {
	return func(ctx context.Context, results []update.UpdateResult) upgrade.UpgradeReport {
		return upgradeExecute(ctx, results, profile, homeDir, false)
	}
}

// workspaceDir is read when a closure runs, so it follows the process.
func workspaceDir() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("resolve workspace directory: %w", err)
	}
	return dir, nil
}

func tuiUninstall(homeDir string) tui.UninstallFunc {
	return func(agentIDs []model.AgentID, componentIDs []model.ComponentID) (uninstall.Result, error) {
		workspace, err := workspaceDir()
		if err != nil {
			return uninstall.Result{}, err
		}
		return cli.RunUninstallWithSelection(homeDir, workspace, agentIDs, componentIDs)
	}
}

func tuiUninstallWithEngramScope(homeDir string) tui.UninstallWithEngramScopeFunc {
	return func(agentIDs []model.AgentID, componentIDs []model.ComponentID, scope model.EngramUninstallScope) (uninstall.Result, error) {
		workspace, err := workspaceDir()
		if err != nil {
			return uninstall.Result{}, err
		}
		return cli.RunUninstallWithSelectionAndEngramScope(homeDir, workspace, agentIDs, componentIDs, scope)
	}
}

// tuiReviewStore adapts a review store operation for the TUI. The request is
// always the zero value: the TUI never includes in-flight or adapter reviews.
func tuiReviewStore(operation func(context.Context, string, reviewtransaction.StoreResetRequest) (reviewtransaction.StoreResetReport, error)) tui.ReviewStoreResetFunc {
	return func() (reviewtransaction.StoreResetReport, error) {
		workspace, err := os.Getwd()
		if err != nil {
			return reviewtransaction.StoreResetReport{}, err
		}
		return operation(context.Background(), workspace, reviewtransaction.StoreResetRequest{})
	}
}

// tuiExecute runs the TUI install and persists the selection. When the
// selection cannot be persisted the install is rolled back.
func tuiExecute(selection model.Selection, resolved planner.ResolvedPlan, detection system.DetectionResult, onProgress pipeline.ProgressFunc) pipeline.ExecutionResult {
	restoreStreaming := cli.SetCommandOutputStreaming(false)
	defer restoreStreaming()

	homeDir, err := appUserHomeDir()
	if err != nil {
		return pipeline.ExecutionResult{Err: fmt.Errorf("resolve user home directory: %w", err)}
	}

	profile := cli.ResolveInstallProfile(detection)
	resolved.PlatformDecision = planner.PlatformDecisionFromProfile(profile)

	result, orchestrator := cli.ExecuteTUIInstall(homeDir, selection, resolved, profile, onProgress)
	if orchestrator != nil {
		defer orchestrator.Finish()
	}
	if result.Err != nil {
		return result
	}

	if err := persistInstallSelection(homeDir, selection); err != nil {
		result.Err = err
		if orchestrator != nil {
			if rollback := orchestrator.Rollback(result); rollback.Err != nil {
				result.Err = errors.Join(err, rollback.Err)
			}
		}
	}
	return result
}

// persistInstallSelection records what the TUI installed on top of the latest
// state, under the install-state lock, keeping every unrelated field.
func persistInstallSelection(homeDir string, selection model.Selection) error {
	return statecoord.WithLock(homeDir, func() error {
		installState, err := readStateOrZero(homeDir)
		if err != nil {
			return fmt.Errorf("read persisted install state: %w", err)
		}

		installState.InstalledAgents = make([]string, 0, len(selection.Agents))
		for _, agent := range selection.Agents {
			installState.InstalledAgents = append(installState.InstalledAgents, string(agent))
		}
		installState.CommunityTools = nil
		if selection.CommunityTools != nil {
			installState.CommunityTools = make([]string, 0, len(selection.CommunityTools))
			for _, tool := range selection.CommunityTools {
				installState.CommunityTools = append(installState.CommunityTools, string(tool))
			}
		}
		installState.CommunityToolsConfigured = true
		installState.ClaudePhaseAssignments = claudePhaseAssignmentsToState(selection.ClaudePhaseAssignments)
		installState.ClaudeModelAssignments = nil
		if len(selection.ClaudePhaseAssignments) == 0 {
			installState.ClaudeModelAssignments = claudeModelAssignmentsToState(selection.ClaudeModelAssignments)
		}
		installState.Persona = string(selection.Persona)
		installState.SetSelection(selection)

		if err := appStateWriteReconciled(homeDir, installState); err != nil {
			return fmt.Errorf("persist install state: %w", err)
		}
		return nil
	})
}

// readStateOrZero treats a missing state file as a zero state.
func readStateOrZero(homeDir string) (state.InstallState, error) {
	installState, err := state.Read(homeDir)
	if errors.Is(err, fs.ErrNotExist) {
		return state.InstallState{}, nil
	}
	return installState, err
}

// tuiSync reports a partial sync as an error.
func tuiSync(homeDir string) tui.SyncFunc {
	return func(overrides *model.SyncOverrides) ([]string, error) {
		files, _, err := syncFromTUI(homeDir, overrides)
		return files, err
	}
}

// tuiSyncDetailed reports a partial sync as success: each skipped agent
// becomes a manual action.
func tuiSyncDetailed(homeDir string) tui.SyncDetailedFunc {
	return func(overrides *model.SyncOverrides) ([]string, []string, error) {
		files, actions, err := syncFromTUI(homeDir, overrides)
		var partial *cli.PartialSyncError
		if !errors.As(err, &partial) {
			return files, actions, err
		}
		for _, skipped := range partial.Skipped {
			actions = append(actions, skipped.Action())
		}
		return files, actions, nil
	}
}

// syncFromTUI syncs with the persisted choices plus the TUI's overrides and
// returns the changed files, the manual actions and the sync error, which is
// nil or a *cli.PartialSyncError when files were returned.
func syncFromTUI(homeDir string, overrides *model.SyncOverrides) (files, actions []string, err error) {
	selection := cli.BuildSyncSelection(cli.SyncFlags{}, syncAgentIDs(homeDir, overrides))
	loadPersistedAssignments(homeDir, &selection)
	applyOverrides(&selection, overrides)

	result, syncErr := cli.RunSyncWithSelection(homeDir, selection)
	var partial *cli.PartialSyncError
	if syncErr != nil && !errors.As(syncErr, &partial) {
		return nil, nil, syncErr
	}
	if err := persistAssignments(homeDir, selection); err != nil {
		return nil, nil, fmt.Errorf("persist model assignments: %w", err)
	}
	return result.ChangedFiles, result.ManualActions, syncErr
}

// syncAgentIDs returns the overrides' target agents without empty ids and
// repeats, or the discovered agents when the overrides name none.
func syncAgentIDs(homeDir string, overrides *model.SyncOverrides) []model.AgentID {
	if overrides == nil || len(overrides.TargetAgents) == 0 {
		return cli.DiscoverAgents(homeDir)
	}
	seen := make(map[model.AgentID]bool, len(overrides.TargetAgents))
	agents := make([]model.AgentID, 0, len(overrides.TargetAgents))
	for _, agent := range overrides.TargetAgents {
		if agent == "" || seen[agent] {
			continue
		}
		seen[agent] = true
		agents = append(agents, agent)
	}
	return agents
}

// applyOverrides replaces the selection's values with the ones the TUI set.
// Phase assignments supersede the legacy model-only map.
func applyOverrides(selection *model.Selection, overrides *model.SyncOverrides) {
	if overrides == nil {
		return
	}
	if overrides.ClaudeModelAssignments != nil {
		selection.ClaudeModelAssignments = overrides.ClaudeModelAssignments
	}
	if overrides.ClaudePhaseAssignments != nil {
		selection.ClaudePhaseAssignments = overrides.ClaudePhaseAssignments
		selection.ClaudeModelAssignments = nil
	}
	if overrides.SDDMode != "" {
		selection.SDDMode = overrides.SDDMode
	}
	if overrides.StrictTDD != nil {
		selection.StrictTDD = *overrides.StrictTDD
	}
}

// loadPersistedAssignments fills the selection from the install state without
// replacing anything the selection already has. An unreadable state changes
// nothing.
func loadPersistedAssignments(homeDir string, selection *model.Selection) {
	persisted, err := state.Read(homeDir)
	if err != nil {
		return
	}
	cli.RestorePersistedSelection(selection, persisted, cli.SyncFlags{})

	if len(selection.ClaudePhaseAssignments) == 0 && len(persisted.ClaudePhaseAssignments) > 0 {
		selection.ClaudePhaseAssignments = claudePhaseAssignmentsFromState(persisted.ClaudePhaseAssignments)
	}
	if len(selection.ClaudePhaseAssignments) == 0 && len(selection.ClaudeModelAssignments) == 0 && len(persisted.ClaudeModelAssignments) > 0 {
		selection.ClaudeModelAssignments = make(map[string]model.ClaudeModelAlias, len(persisted.ClaudeModelAssignments))
		for role, alias := range persisted.ClaudeModelAssignments {
			selection.ClaudeModelAssignments[role] = model.ClaudeModelAlias(alias)
		}
	}
}

// persistAssignments stores the selection's model assignments on top of the
// latest state. An unreadable state file is never overwritten.
func persistAssignments(homeDir string, selection model.Selection) error {
	if selection.ClaudeModelAssignments == nil && selection.ClaudePhaseAssignments == nil {
		return nil
	}
	return statecoord.WithLock(homeDir, func() error {
		installState, err := readStateOrZero(homeDir)
		if err != nil {
			return nil
		}
		if selection.ClaudeModelAssignments != nil {
			installState.ClaudeModelAssignments = claudeModelAssignmentsToState(selection.ClaudeModelAssignments)
		}
		if selection.ClaudePhaseAssignments != nil {
			installState.ClaudePhaseAssignments = claudePhaseAssignmentsToState(selection.ClaudePhaseAssignments)
			installState.ClaudeModelAssignments = nil
		}
		return state.Write(homeDir, installState)
	})
}

// claudeModelAssignmentsToState is nil for an empty map.
func claudeModelAssignmentsToState(assignments map[string]model.ClaudeModelAlias) map[string]string {
	if len(assignments) == 0 {
		return nil
	}
	stored := make(map[string]string, len(assignments))
	for role, alias := range assignments {
		stored[role] = string(alias)
	}
	return stored
}

// claudePhaseAssignmentsToState keeps the valid assignments; it is nil for an
// empty map and can be empty when every entry is invalid.
func claudePhaseAssignmentsToState(m map[string]model.ClaudePhaseAssignment) map[string]state.ClaudePhaseAssignmentState {
	if len(m) == 0 {
		return nil
	}
	stored := make(map[string]state.ClaudePhaseAssignmentState, len(m))
	for role, assignment := range m {
		if !assignment.Valid() {
			continue
		}
		stored[role] = state.ClaudePhaseAssignmentState{
			Model:  string(assignment.Model),
			Effort: string(assignment.Effort),
		}
	}
	return stored
}

// claudePhaseAssignmentsFromState keeps the valid stored assignments.
func claudePhaseAssignmentsFromState(stored map[string]state.ClaudePhaseAssignmentState) map[string]model.ClaudePhaseAssignment {
	assignments := make(map[string]model.ClaudePhaseAssignment, len(stored))
	for role, entry := range stored {
		assignment := model.ClaudePhaseAssignment{
			Model:  model.ClaudeModelAlias(entry.Model),
			Effort: model.ClaudeEffort(entry.Effort),
		}
		if assignment.Valid() {
			assignments[role] = assignment
		}
	}
	return assignments
}
