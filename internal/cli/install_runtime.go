package cli

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/backup"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/retired"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/pipeline"
	"github.com/gentleman-programming/gentle-ai/v5/internal/planner"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

// runtimeState is what the steps of one install or sync run share. Every
// method is safe on a nil receiver.
type runtimeState struct {
	// manifest is the snapshot a rollback restores.
	manifest backup.Manifest
	// createdSnapshot is the persistent snapshot this run created under the
	// backup root, if any.
	createdSnapshot *backup.Manifest
	// pendingPruneRoot is the backup root whose retention runs when the run
	// settles (sync defers it).
	pendingPruneRoot string
	// rollbackSnapshotDir is a temporary snapshot taken instead of a
	// duplicate persistent one.
	rollbackSnapshotDir string

	nativeReviewActions []string
	warnings            []string

	compatibilityTransaction compatibilityRefreshTransaction

	engramVersionResolved bool
	engramVersion         string
	engramVersionErr      error
	// engramInstallErr is set when Engram was only a dependency and could not
	// be installed.
	engramInstallErr error
}

// addWarnings appends each non-blank warning not already recorded.
func (s *runtimeState) addWarnings(warnings ...string) {
	if s == nil {
		return
	}
	for _, warning := range warnings {
		if strings.TrimSpace(warning) == "" || slices.Contains(s.warnings, warning) {
			continue
		}
		s.warnings = append(s.warnings, warning)
	}
}

func (s *runtimeState) addNativeReviewAction(action string) {
	if s == nil || slices.Contains(s.nativeReviewActions, action) {
		return
	}
	s.nativeReviewActions = append(s.nativeReviewActions, action)
}

// cleanupRollbackSnapshot removes the temporary rollback snapshot. On failure
// the path is kept so a later call can retry.
func (s *runtimeState) cleanupRollbackSnapshot() {
	if s == nil || s.rollbackSnapshotDir == "" {
		return
	}
	if err := os.RemoveAll(s.rollbackSnapshotDir); err != nil {
		log.Printf("backup: remove transaction snapshot: %v", err)
		return
	}
	s.rollbackSnapshotDir = ""
}

// finalizeSnapshot settles the persistent snapshot of the run: with discard
// an unpinned snapshot it created is deleted; otherwise a deferred retention
// prune runs.
func (s *runtimeState) finalizeSnapshot(discard bool) {
	if s == nil {
		return
	}
	created, pruneRoot := s.createdSnapshot, s.pendingPruneRoot
	s.createdSnapshot, s.pendingPruneRoot = nil, ""
	if discard && created != nil && !snapshotPinnedOnDisk(*created) {
		err := backup.DeleteBackup(*created)
		if err == nil {
			return
		}
		log.Printf("backup: delete unused snapshot %s: %v", created.RootDir, err)
	}
	if pruneRoot != "" {
		if _, err := backup.Prune(pruneRoot, backup.DefaultRetentionCount); err != nil {
			log.Printf("backup: prune %s: %v", pruneRoot, err)
		}
	}
}

// snapshotPinnedOnDisk re-reads the stored manifest; one that cannot be read
// counts as pinned so it is never deleted.
func snapshotPinnedOnDisk(manifest backup.Manifest) bool {
	stored, err := backup.ReadManifest(filepath.Join(manifest.RootDir, backup.ManifestFilename))
	if err != nil {
		log.Printf("backup: read snapshot manifest %s: %v", manifest.RootDir, err)
		return true
	}
	return stored.Pinned
}

// cleanupCompatibilityTransaction closes and forgets the compatibility
// transaction.
func (s *runtimeState) cleanupCompatibilityTransaction() {
	if s == nil || s.compatibilityTransaction == nil {
		return
	}
	if err := s.compatibilityTransaction.Close(); err != nil {
		log.Printf("compatibility: close transaction: %v", err)
	}
	s.compatibilityTransaction = nil
}

// compatibilityChangedFiles returns the files the compatibility transaction
// changed, or nil without one.
func (s *runtimeState) compatibilityChangedFiles() []string {
	if s == nil || s.compatibilityTransaction == nil {
		return nil
	}
	return s.compatibilityTransaction.ChangedFiles()
}

func (s *runtimeState) transaction() compatibilityRefreshTransaction {
	if s == nil {
		return nil
	}
	return s.compatibilityTransaction
}

// engramVersionFor resolves the Engram version once per run and caches it
// with its error; an error only means the full protocol applies.
func (s *runtimeState) engramVersionFor(command string) string {
	if s == nil {
		version, err := resolveEngramVersion(command)
		if err != nil {
			return ""
		}
		return version
	}
	if !s.engramVersionResolved {
		s.engramVersion, s.engramVersionErr = resolveEngramVersion(command)
		s.engramVersionResolved = true
	}
	if s.engramVersionErr != nil {
		return ""
	}
	return s.engramVersion
}

func (s *runtimeState) recordEngramInstallFailure(err error) {
	if s != nil {
		s.engramInstallErr = err
	}
}

func (s *runtimeState) engramInstallFailed() bool {
	return s != nil && s.engramInstallErr != nil
}

// installRuntime is one install run: where it writes and what it installs.
type installRuntime struct {
	homeDir      string
	workspaceDir string
	scope        InstallScope
	selection    model.Selection
	resolved     planner.ResolvedPlan
	profile      system.PlatformProfile
	channel      InstallChannel
	backupRoot   string
	state        *runtimeState
	progress     pipeline.ProgressFunc

	forceCommunityTools       bool
	claudeOrchestratorModules bool
	cleanupRetiredGGA         bool
	cleanupRetiredContext7    bool
}

// newInstallRuntime prepares a run: the compatibility transaction, the
// backup root directory and the working directory as the workspace.
func newInstallRuntime(homeDir string, scope InstallScope, channel InstallChannel, selection model.Selection, resolved planner.ResolvedPlan, profile system.PlatformProfile) (*installRuntime, error) {
	transaction, err := newCompatibilityRefreshTransaction(homeDir, resolved.OrderedComponents, selection)
	if err != nil {
		return nil, err
	}
	runState := &runtimeState{compatibilityTransaction: transaction}
	backupRoot := state.BackupsDir(homeDir)
	if err := os.MkdirAll(backupRoot, 0o755); err != nil {
		runState.cleanupCompatibilityTransaction()
		return nil, fmt.Errorf("create backup root directory %q: %w", backupRoot, err)
	}
	workspaceDir, _ := os.Getwd()
	return &installRuntime{
		homeDir:      homeDir,
		workspaceDir: workspaceDir,
		scope:        scope,
		selection:    selection,
		resolved:     resolved,
		profile:      profile,
		channel:      channel,
		backupRoot:   backupRoot,
		state:        runState,
	}, nil
}

// stagePlan is the install pipeline: a dependency check and the backup
// snapshot, then the restore anchor, the retired cleanups, the components,
// native review, routing guidance, community tools and the compatibility
// skills refresh.
func (r *installRuntime) stagePlan() pipeline.StagePlan {
	staleRule := staleEngramRule(r.homeDir, r.scope, r.resolved.OrderedComponents, r.resolved.Agents)
	targets, targetErr := installBackupTargets(r.homeDir, r.workspaceDir, r.scope, r.selection, r.resolved, r.claudeOrchestratorModules)
	if targetErr == nil {
		targets = appendMissingPaths(targets, r.retiredCleanupTargets(staleRule)...)
	}

	prepare := []pipeline.Step{
		checkDependenciesStep{
			id:        "prepare:check-dependencies",
			profile:   r.profile,
			homeDir:   r.homeDir,
			selection: r.selection,
			resolved:  r.resolved,
			channel:   r.channel,
		},
		prepareBackupStep{
			id:          "prepare:backup-snapshot",
			snapshotter: backup.NewSnapshotter(),
			snapshotDir: filepath.Join(r.backupRoot, time.Now().UTC().Format("20060102150405.000000000")),
			targets:     targets,
			targetErr:   targetErr,
			state:       r.state,
			backupRoot:  r.backupRoot,
			source:      backup.BackupSourceInstall,
			description: "pre-install snapshot",
			appVersion:  AppVersion,
		},
	}

	apply := []pipeline.Step{
		rollbackRestoreStep{id: "apply:rollback-restore", state: r.state, homeDir: r.homeDir, workspaceDir: r.workspaceDir},
	}
	apply = append(apply, r.retiredCleanupSteps(staleRule)...)
	for _, agent := range r.resolved.Agents {
		apply = append(apply, noopStep{id: "agent:" + string(agent)})
	}
	for _, component := range r.resolved.OrderedComponents {
		if component == model.ComponentSDD {
			continue
		}
		apply = append(apply, componentApplyStep{
			id:           "component:" + string(component),
			component:    component,
			homeDir:      r.homeDir,
			workspaceDir: r.workspaceDir,
			scope:        r.scope,
			agents:       r.resolved.Agents,
			selection:    r.selection,
			profile:      r.profile,
			channel:      r.channel,
			state:        r.state,
		})
	}
	for _, agent := range r.resolved.Agents {
		if nativeReviewAgentSupported(agent) {
			apply = append(apply, nativeReviewAgentStep{
				id:           "agent:native-review:" + string(agent),
				homeDir:      r.homeDir,
				workspaceDir: r.workspaceDir,
				agent:        agent,
				scope:        r.scope,
				selection:    r.selection,
				state:        r.state,
			})
		}
	}
	for _, agent := range r.resolved.Agents {
		apply = append(apply, agentRoutingGuidanceStep{
			claudeModels:  r.selection.ClaudeModelAssignments,
			claudePhases:  r.selection.ClaudePhaseAssignments,
			id:            "agent-guidance:" + string(agent),
			agent:         agent,
			homeDir:       r.homeDir,
			workspaceDir:  r.workspaceDir,
			scope:         r.scope,
			claudeModules: r.claudeOrchestratorModules,
		})
	}
	for _, tool := range r.selection.CommunityTools {
		apply = append(apply, communityToolInstallStep{
			id:                  "community-tool:" + string(tool),
			tool:                tool,
			workspaceDir:        r.workspaceDir,
			homeDir:             r.homeDir,
			agents:              r.resolved.Agents,
			state:               r.state,
			forceCommunityTools: r.forceCommunityTools,
		})
	}
	if containsComponent(r.resolved.OrderedComponents, model.ComponentSkills) {
		apply = append(apply, compatibilitySkillsRefreshStep{
			id:          "component:compatibility-skills-refresh",
			homeDir:     r.homeDir,
			components:  r.resolved.OrderedComponents,
			selection:   r.selection,
			transaction: r.state.transaction(),
			anchored:    usesAnchoredCompatibilityTransaction(),
		})
	}
	return pipeline.StagePlan{Prepare: prepare, Apply: apply}
}

// retiredCleanupTargets are the paths the scheduled retired cleanups may
// change.
func (r *installRuntime) retiredCleanupTargets(staleRule bool) []string {
	var paths []string
	if r.cleanupRetiredGGA {
		paths = append(paths, retired.GGAPaths(r.homeDir)...)
	}
	if r.cleanupRetiredContext7 {
		paths = append(paths, retired.Context7ConfigPath(r.homeDir))
	}
	if staleRule {
		paths = append(paths, claude.RulePath(r.homeDir, claude.RuleEngram))
	}
	return paths
}

func (r *installRuntime) retiredCleanupSteps(staleRule bool) []pipeline.Step {
	var steps []pipeline.Step
	if r.cleanupRetiredGGA {
		steps = append(steps, retiredGGACleanupStep{homeDir: r.homeDir})
	}
	if r.cleanupRetiredContext7 {
		steps = append(steps, retiredContext7CleanupStep{homeDir: r.homeDir})
	}
	if staleRule {
		steps = append(steps, retiredEngramRuleCleanupStep{homeDir: r.homeDir})
	}
	return steps
}

// appendMissingPaths appends the paths not already listed, keeping order.
func appendMissingPaths(paths []string, extra ...string) []string {
	for _, path := range extra {
		if path != "" && !slices.Contains(paths, path) {
			paths = append(paths, path)
		}
	}
	return paths
}

// checkDependenciesStep stops a beta install that must build Engram from
// source when Go is missing, before any backup or write.
type checkDependenciesStep struct {
	id        string
	profile   system.PlatformProfile
	homeDir   string
	selection model.Selection
	resolved  planner.ResolvedPlan
	channel   InstallChannel
}

func (s checkDependenciesStep) ID() string { return s.id }

func (s checkDependenciesStep) Run() error {
	if !betaEngramRequiresGo(s.channel, s.resolved.OrderedComponents) {
		return nil
	}
	if _, err := cmdLookPath("go"); err == nil {
		return nil
	}
	return fmt.Errorf("beta Engram requires Go; stopped before backup or component apply. Run `%s`, restart the terminal, then rerun your original `lsh install` command", system.InstallHintForDep("go", s.profile))
}
