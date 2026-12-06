// Package uninstall removes what lsh installed into an agent's
// configuration, keeping the user's own content next to it.
package uninstall

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/backup"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/reviewassets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/skills"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
	"github.com/gentleman-programming/gentle-ai/v5/internal/statecoord"
)

const (
	snapshotStampLayout = "20060102150405.000000000"
	executableHint      = "To completely remove lsh from your system, delete the executable (e.g., rm -f $(which lsh))"
)

// Manager is the uninstall behavior callers depend on.
type Manager interface {
	PartialUninstall(agentIDs []model.AgentID, componentIDs []model.ComponentID) (Result, error)
	CompleteUninstall() (Result, error)
}

// Snapshotter takes the backup that precedes every uninstall.
type Snapshotter interface {
	Create(snapshotDir string, paths []string) (backup.Manifest, error)
}

// Result reports what an uninstall did.
type Result struct {
	Manifest               backup.Manifest
	BackupPath             string
	RestoreRoots           []string
	ChangedFiles           []string
	RemovedFiles           []string
	RemovedDirectories     []string
	ManualActions          []string
	AgentsRemovedFromState []model.AgentID
	FailedAgents           []model.AgentID
}

// Service plans and runs uninstalls for one home and workspace.
type Service struct {
	homeDir      string
	workspaceDir string
	appVersion   string
	registry     *agents.Registry
	snapshotter  Snapshotter
	now          func() time.Time
	engramScope  model.EngramUninstallScope
}

// plan is the work of one uninstall.
type plan struct {
	backupTargets []string
	operations    []operation
}

// operation is one change to one path. report false hides a successful
// operation from the result lists; notes become manual actions when the
// operation leaves its target in place.
type operation struct {
	typeID opType
	path   string
	agents []model.AgentID
	apply  func(path string) (changed, removed bool, err error)
	report bool
	notes  []string
}

type opType int

// The operation types, in execution order.
const (
	opRewriteFile opType = iota
	opRemoveFile
	opRemoveTree
	opRemoveDirIfEmpty
)

// fullAgentRemovalComponents are the components that together make a
// removal a full one.
var fullAgentRemovalComponents = []model.ComponentID{
	model.ComponentPersona, model.ComponentEngram, model.ComponentPermission, model.ComponentSkills,
}

// NewService returns a service that snapshots into <homeDir>/.lsh/backups.
func NewService(homeDir, workspaceDir, appVersion string) (*Service, error) {
	registry, err := agents.NewDefaultRegistry()
	if err != nil {
		return nil, fmt.Errorf("create adapter registry: %w", err)
	}
	backupRoot := backupRootDir(homeDir)
	if err := os.MkdirAll(backupRoot, 0o755); err != nil {
		return nil, fmt.Errorf("create backup root %q: %w", backupRoot, err)
	}
	return &Service{
		homeDir:      homeDir,
		workspaceDir: workspaceDir,
		appVersion:   appVersion,
		registry:     registry,
		snapshotter:  backup.NewSnapshotter(),
		now:          time.Now,
		engramScope:  model.EngramUninstallScopeGlobal,
	}, nil
}

// backupRootDir is always under the home argument, whatever LSH_HOME says.
func backupRootDir(homeDir string) string {
	return filepath.Join(homeDir, ".lsh", "backups")
}

// PartialUninstall removes the components from the agents; no components
// means all of them. The Engram scope is global.
func (s *Service) PartialUninstall(agentIDs []model.AgentID, componentIDs []model.ComponentID) (Result, error) {
	return s.PartialUninstallWithEngramScope(agentIDs, componentIDs, model.EngramUninstallScopeGlobal)
}

// PartialUninstallWithEngramScope is PartialUninstall with an Engram scope
// that holds for this call only.
func (s *Service) PartialUninstallWithEngramScope(agentIDs []model.AgentID, componentIDs []model.ComponentID, engramScope model.EngramUninstallScope) (Result, error) {
	s.engramScope = engramScope
	defer s.SetEngramUninstallScope(model.EngramUninstallScopeGlobal)
	return s.uninstall(agentIDs, componentIDs)
}

// SetEngramUninstallScope sets the Engram scope the next plan uses.
func (s *Service) SetEngramUninstallScope(scope model.EngramUninstallScope) {
	s.engramScope = scope
}

// CompleteUninstall removes every component from every supported agent.
func (s *Service) CompleteUninstall() (Result, error) {
	result, err := s.PartialUninstall(s.registry.SupportedAgents(), fullAgentRemovalComponents)
	if err != nil {
		return result, err
	}
	result.ManualActions = append(result.ManualActions, executableHint)
	return result, nil
}

// PartialUninstall runs Service.PartialUninstall on a new service.
func PartialUninstall(homeDir, workspaceDir, appVersion string, agentIDs []string, componentIDs []string) (Result, error) {
	return PartialUninstallWithEngramScopeSelection(homeDir, workspaceDir, appVersion, agentIDs, componentIDs, model.EngramUninstallScopeGlobal)
}

// PartialUninstallWithEngramScopeSelection runs
// Service.PartialUninstallWithEngramScope on a new service.
func PartialUninstallWithEngramScopeSelection(homeDir, workspaceDir, appVersion string, agentIDs []string, componentIDs []string, engramScope model.EngramUninstallScope) (Result, error) {
	service, err := NewService(homeDir, workspaceDir, appVersion)
	if err != nil {
		return Result{}, err
	}
	return service.PartialUninstallWithEngramScope(typedIDs[model.AgentID](agentIDs), typedIDs[model.ComponentID](componentIDs), engramScope)
}

// CompleteUninstall runs Service.CompleteUninstall on a new service.
func CompleteUninstall(homeDir, workspaceDir, appVersion string) (Result, error) {
	service, err := NewService(homeDir, workspaceDir, appVersion)
	if err != nil {
		return Result{}, err
	}
	return service.CompleteUninstall()
}

func typedIDs[T ~string](ids []string) []T {
	typed := make([]T, 0, len(ids))
	for _, id := range ids {
		typed = append(typed, T(id))
	}
	return typed
}

func (s *Service) uninstall(agentIDs []model.AgentID, componentIDs []model.ComponentID) (Result, error) {
	built, err := s.buildPlan(agentIDs, componentIDs)
	if err != nil {
		return Result{}, err
	}
	var agentsToRemove []model.AgentID
	if isFullRemoval(componentIDs) {
		agentsToRemove = unique(agentIDs)
	}
	return s.executePlan(built, agentsToRemove)
}

// --- planning ---

func isRetiredComponent(id model.ComponentID) bool {
	return id == model.ComponentSDD || state.IsRetiredComponent(id)
}

// isFullRemoval reports whether the request covers every component; an
// empty request does.
func isFullRemoval(componentIDs []model.ComponentID) bool {
	if len(componentIDs) == 0 {
		return true
	}
	for _, id := range fullAgentRemovalComponents {
		if !slices.Contains(componentIDs, id) {
			return false
		}
	}
	return true
}

// requestedComponents returns the request in a fixed order: the four
// components first, then whatever else was asked for, each once.
func requestedComponents(componentIDs []model.ComponentID) []model.ComponentID {
	if len(componentIDs) == 0 {
		return fullAgentRemovalComponents
	}
	var ordered []model.ComponentID
	for _, id := range fullAgentRemovalComponents {
		if slices.Contains(componentIDs, id) {
			ordered = append(ordered, id)
		}
	}
	for _, id := range unique(componentIDs) {
		if !slices.Contains(fullAgentRemovalComponents, id) {
			ordered = append(ordered, id)
		}
	}
	return ordered
}

// buildPlan validates the request and lists its operations and the files a
// snapshot has to hold first.
func (s *Service) buildPlan(agentIDs []model.AgentID, componentIDs []model.ComponentID) (plan, error) {
	for _, id := range componentIDs {
		if isRetiredComponent(id) {
			return plan{}, fmt.Errorf("component %q is retired and cannot be uninstalled; existing files and settings were preserved", id)
		}
	}
	if len(agentIDs) == 0 {
		return plan{}, errors.New("partial uninstall requires at least one agent")
	}
	adapters := make([]agents.Adapter, 0, len(agentIDs))
	for _, id := range unique(agentIDs) {
		adapter, ok := s.registry.Get(id)
		if !ok {
			return plan{}, fmt.Errorf("unsupported agent %q", id)
		}
		adapters = append(adapters, adapter)
	}

	built := plan{backupTargets: []string{state.Path(s.homeDir)}}
	full := isFullRemoval(componentIDs)
	for _, adapter := range adapters {
		for _, id := range requestedComponents(componentIDs) {
			operations, targets, err := s.componentOperations(adapter, id)
			if err != nil {
				return plan{}, fmt.Errorf("plan uninstall for %q/%q: %w", adapter.Agent(), id, err)
			}
			built.add(operations, targets)
		}
		if full {
			operations, targets, err := s.fullRemovalOperations(adapter)
			if err != nil {
				return plan{}, fmt.Errorf("plan full uninstall for %q: %w", adapter.Agent(), err)
			}
			built.add(operations, targets)
		}
	}

	for i, target := range built.backupTargets {
		absolute, err := filepath.Abs(target)
		if err != nil {
			return plan{}, fmt.Errorf("expand backup target %q: %w", target, err)
		}
		built.backupTargets[i] = absolute
	}
	built.backupTargets = sortedUnique(built.backupTargets)
	return built, nil
}

func (p *plan) add(operations []operation, targets []string) {
	p.operations = append(p.operations, operations...)
	p.backupTargets = append(p.backupTargets, targets...)
}

// componentOperations returns the operations that remove one component from
// one agent, and the paths to snapshot before running them.
func (s *Service) componentOperations(adapter agents.Adapter, componentID model.ComponentID) ([]operation, []string, error) {
	var operations []operation
	var targets []string
	var err error
	switch componentID {
	case model.ComponentPersona:
		operations, targets = s.personaOperations(adapter)
	case model.ComponentEngram:
		operations, targets = s.engramOperations(adapter)
	case model.ComponentPermission:
		settings := adapter.SettingsPath(s.homeDir)
		operations = []operation{rewriteJSON(settings, true, jsonPath{"permissions"})}
		targets = []string{settings}
	case model.ComponentSkills:
		operations, targets, err = skillDirOperations(adapter.SkillsDir(s.homeDir))
	default:
		err = fmt.Errorf("unsupported component ID %q", componentID)
	}
	if err != nil {
		return nil, nil, err
	}
	return ownedBy(adapter, operations), targets, nil
}

// ownedBy records the agent that fails when one of the operations fails.
func ownedBy(adapter agents.Adapter, operations []operation) []operation {
	for i := range operations {
		operations[i].agents = []model.AgentID{adapter.Agent()}
	}
	return operations
}

func (s *Service) personaOperations(adapter agents.Adapter) ([]operation, []string) {
	prompt := adapter.SystemPromptFile(s.homeDir)
	settings := adapter.SettingsPath(s.homeDir)
	rule := claude.RulePath(s.homeDir, claude.RuleCommits)
	operations := []operation{
		rewriteMarkdown(prompt, func(content string) (string, bool) {
			withoutBlock, blockRemoved := removeMarkdownSections(content, "persona")
			withoutPreamble, preambleRemoved := removeManagedPersonaPreamble(withoutBlock)
			return withoutPreamble, blockRemoved || preambleRemoved
		}),
		rewriteJSON(settings, true, jsonPath{"outputStyle"}),
		removeFile(rule),
		// Pinned: the installed style file itself stays.
		removeDirIfEmpty(adapter.OutputStyleDir(s.homeDir)),
		removeDirIfEmpty(claude.RulesDir(s.homeDir)),
	}
	return operations, []string{prompt, settings, rule}
}

func (s *Service) engramOperations(adapter agents.Adapter) ([]operation, []string) {
	if s.engramScope == model.EngramUninstallScopeProject {
		if strings.TrimSpace(s.workspaceDir) == "" {
			return nil, nil
		}
		data := filepath.Join(s.workspaceDir, ".engram")
		return []operation{removeTree(data)}, treeTargets(data)
	}
	registry := claude.UserConfigPath(s.homeDir)
	prompt := adapter.SystemPromptFile(s.homeDir)
	rule := claude.RulePath(s.homeDir, claude.RuleEngram)
	operations := []operation{
		rewriteJSON(registry, false, jsonPath{"mcpServers", "engram"}),
		removeSections(prompt, "engram-protocol"),
		removeFile(rule),
		removeDirIfEmpty(claude.RulesDir(s.homeDir)),
	}
	return operations, []string{registry, prompt, rule}
}

func removeSections(prompt string, ids ...string) operation {
	return rewriteMarkdown(prompt, func(content string) (string, bool) {
		return removeMarkdownSections(content, ids...)
	})
}

// skillDirOperations returns the operations that remove the embedded skills
// and the shared references from a skills directory.
func skillDirOperations(skillDir string) ([]operation, []string, error) {
	entries, err := fs.ReadDir(assets.FS, "skills")
	if err != nil {
		return nil, nil, fmt.Errorf("read embedded skills: %w", err)
	}
	shared := filepath.Join(skillDir, "_shared")
	var operations []operation
	var targets []string
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() || name == "_shared" || strings.HasPrefix(name, "sdd-") {
			continue
		}
		dir := filepath.Join(skillDir, name)
		operations = append(operations, removeTree(dir))
		targets = append(targets, treeTargets(dir)...)
	}
	references, err := skills.SharedReferencePaths(skillDir)
	if err != nil {
		return nil, nil, err
	}
	for _, reference := range append(references, skills.RetiredSharedReferencePaths(skillDir)...) {
		operations = append(operations, removeFile(reference))
		targets = append(targets, reference)
	}
	operations = append(operations, removeDirIfEmpty(shared), removeDirIfEmpty(skillDir))
	return operations, targets, nil
}

// fullRemovalOperations returns what only a removal of every component
// takes away: hooks, status line, themes, CodeGraph guidance and the
// orchestrator rules and skills.
func (s *Service) fullRemovalOperations(adapter agents.Adapter) ([]operation, []string, error) {
	prompt := adapter.SystemPromptFile(s.homeDir)
	script := reviewassets.StatusLineScriptPath(adapter, s.homeDir)
	themes := reviewassets.ThemesDir(adapter, s.homeDir)

	operations := []operation{removeFile(script), removeSections(prompt, "codegraph-guidance")}
	targets := []string{prompt, script}
	// The hook and status line cleaners edit JSON text. The status line
	// rewrite stays last: it never deletes the settings file.
	if settings := agents.JSONSettingsPath(s.homeDir, adapter); settings != "" {
		operations = append(operations, rewriteManagedHooks(settings), rewriteStatusLine(settings))
		targets = append(targets, settings)
	}

	for _, name := range reviewassets.ThemeFileNames(adapter.Agent()) {
		theme := filepath.Join(themes, name)
		operations = append(operations, removeFile(theme))
		targets = append(targets, theme)
	}
	for _, name := range append([]string{claude.RuleCodeGraph}, agentguidance.ClaudeGlobalRuleNames()...) {
		rule := claude.RulePath(s.homeDir, name)
		operations = append(operations, removeFile(rule))
		targets = append(targets, rule)
	}
	for _, name := range agentguidance.ClaudeGlobalSkillNames() {
		dir := filepath.Join(adapter.SkillsDir(s.homeDir), name)
		operations = append(operations, removeTree(dir))
		targets = append(targets, treeTargets(dir)...)
	}
	operations = append(operations, removeDirIfEmpty(themes), removeDirIfEmpty(claude.RulesDir(s.homeDir)))

	modules, err := agentguidance.ClaudeGlobalModulePaths(s.homeDir)
	if err != nil {
		return nil, nil, err
	}
	return ownedBy(adapter, operations), append(targets, modules...), nil
}

// treeTargets lists a directory tree for the snapshot: the root, which need
// not exist, and every entry below it, because a snapshot records a
// directory without its content.
func treeTargets(root string) []string {
	targets := []string{root}
	_ = filepath.WalkDir(root, func(path string, _ fs.DirEntry, err error) error {
		if err == nil && path != root {
			targets = append(targets, path)
		}
		return nil
	})
	return targets
}

// --- execution ---

// executePlan snapshots the plan's targets, applies its operations and, for
// a full removal, drops agentsToRemove from the install state.
func (s *Service) executePlan(p plan, agentsToRemove []model.AgentID) (Result, error) {
	var result Result
	if err := s.snapshot(&result, p.backupTargets); err != nil {
		return Result{}, err
	}
	result.RestoreRoots = restoreRootsForPlan(s.homeDir, s.workspaceDir, p.backupTargets)

	run := &planRun{service: s, result: &result}
	for _, op := range executionOrder(p.operations) {
		run.apply(op)
	}
	if slices.Contains(agentsToRemove, model.AgentClaudeCode) {
		run.retireClaudeModules()
	}

	result.FailedAgents = sortedUnique(run.failedAgents)
	var recordable []model.AgentID
	for _, agent := range agentsToRemove {
		if !slices.Contains(result.FailedAgents, agent) {
			recordable = append(recordable, agent)
		}
	}
	if len(recordable) > 0 {
		removed, err := updateStateAfterUninstall(s.homeDir, recordable)
		if err != nil {
			run.errs = append(run.errs, err)
		}
		if len(removed) > 0 {
			result.AgentsRemovedFromState = removed
		}
	}

	result.ChangedFiles = sortedUnique(result.ChangedFiles)
	result.RemovedFiles = sortedUnique(result.RemovedFiles)
	result.RemovedDirectories = unique(result.RemovedDirectories)
	result.ManualActions = sortedUnique(result.ManualActions)
	return result, errors.Join(run.errs...)
}

// snapshot backs the targets up and records the snapshot in the result.
func (s *Service) snapshot(result *Result, targets []string) error {
	dir := filepath.Join(backupRootDir(s.homeDir), s.now().UTC().Format(snapshotStampLayout))
	manifest, err := s.snapshotter.Create(dir, targets)
	if err != nil {
		return fmt.Errorf("create uninstall snapshot: %w", err)
	}
	manifest.Source = backup.BackupSourceUninstall
	manifest.Description = "pre-uninstall snapshot"
	manifest.CreatedByVersion = s.appVersion
	if err := backup.WriteManifest(filepath.Join(dir, backup.ManifestFilename), manifest); err != nil {
		return fmt.Errorf("write uninstall manifest metadata: %w", err)
	}
	result.Manifest = manifest
	result.BackupPath = dir
	return nil
}

// executionOrder sorts operations by type, and by path within a type:
// ascending, except that directories to remove when empty go children
// first. Rewrites of one file keep their plan order; a repeated removal is
// dropped.
func executionOrder(operations []operation) []operation {
	ordered := slices.Clone(operations)
	sort.SliceStable(ordered, func(i, j int) bool {
		a, b := ordered[i], ordered[j]
		if a.typeID != b.typeID {
			return a.typeID < b.typeID
		}
		if a.typeID == opRemoveDirIfEmpty {
			return a.path > b.path
		}
		return a.path < b.path
	})
	return slices.CompactFunc(ordered, func(a, b operation) bool {
		return a.typeID != opRewriteFile && a.typeID == b.typeID && a.path == b.path
	})
}

// planRun collects the outcome of the operations of one uninstall.
type planRun struct {
	service      *Service
	result       *Result
	failedAgents []model.AgentID
	errs         []error
}

func (r *planRun) apply(op operation) {
	changed, removed, err := op.apply(op.path)
	if err != nil {
		r.fail(op.agents, op.path, err)
		return
	}
	if op.report {
		switch {
		case op.typeID == opRewriteFile && (changed || removed):
			// Pinned: a file a rewrite deleted is listed as changed.
			r.result.ChangedFiles = append(r.result.ChangedFiles, op.path)
		case op.typeID == opRemoveFile && removed:
			r.result.RemovedFiles = append(r.result.RemovedFiles, op.path)
		case removed:
			r.result.RemovedDirectories = append(r.result.RemovedDirectories, op.path)
		}
	}
	if len(op.notes) > 0 && !removed {
		if _, err := os.Lstat(op.path); err == nil {
			r.result.ManualActions = append(r.result.ManualActions, op.notes...)
		}
	}
}

// fail records a failed step: its agents stay in the install state and the
// user is told what to resolve.
func (r *planRun) fail(failed []model.AgentID, path string, err error) {
	names := make([]string, 0, len(failed))
	flags := make([]string, 0, len(failed))
	for _, agent := range failed {
		names = append(names, string(agent))
		flags = append(flags, "--agent "+string(agent))
	}
	r.errs = append(r.errs, err)
	r.failedAgents = append(r.failedAgents, failed...)
	r.result.ManualActions = append(r.result.ManualActions, fmt.Sprintf(
		"Uninstall did not complete for %s at %s: %v. Those agents are still recorded in %s. Resolve the file, then rerun `lsh uninstall %s --yes`.",
		strings.Join(names, ", "), path, err, state.Path(r.service.homeDir), strings.Join(flags, " ")))
}

// retireClaudeModules returns an install made by the module pilot to the
// monolithic orchestrator. Without a pilot ledger it does nothing.
func (r *planRun) retireClaudeModules() {
	home := r.service.homeDir
	paths, err := agentguidance.ClaudeGlobalModulePaths(home)
	var retired agentguidance.Result
	if err == nil {
		retired, err = agentguidance.RetireClaudeGlobalModules(home, reviewassets.ReviewContractFor)
	}
	if err := reportClaudeModuleRetirement(r.result, paths, retired, err); err != nil {
		r.fail([]model.AgentID{model.AgentClaudeCode}, claude.NewAdapter().SystemPromptFile(home), err)
	}
}

// reportClaudeModuleRetirement folds the outcome of a module retirement
// into the result. paths are the core file, the module files and the
// ledger, in that order. It returns err unchanged.
func reportClaudeModuleRetirement(result *Result, paths []string, retired agentguidance.Result, err error) error {
	if err != nil {
		if retired.Changed && len(paths) > 0 {
			result.ManualActions = append(result.ManualActions, fmt.Sprintf(
				"Inspect %s and %s before rerunning the uninstall: the failed Claude orchestrator module retirement did not finish its rollback, so they may be partially changed",
				paths[0], filepath.Dir(paths[len(paths)-1])))
		}
		return err
	}
	if len(paths) < 2 {
		return nil
	}
	for _, path := range paths[1:] {
		_, statErr := os.Lstat(path)
		switch {
		case statErr == nil:
			result.ManualActions = append(result.ManualActions,
				"Remove manually if no longer needed: "+path+" (orchestrator module modified or not owned by lsh, kept)")
		case errors.Is(statErr, fs.ErrNotExist) && slices.Contains(retired.Files, path):
			result.RemovedFiles = append(result.RemovedFiles, path)
		}
	}
	return nil
}

// restoreRootsForPlan returns the directories a restore of the snapshot may
// write under: the home, and the workspace when a target lies inside it.
func restoreRootsForPlan(homeDir, workspaceDir string, targets []string) []string {
	roots := []string{homeDir}
	if strings.TrimSpace(workspaceDir) == "" {
		return roots
	}
	workspace := filepath.Clean(workspaceDir)
	if workspace == filepath.Clean(homeDir) {
		return roots
	}
	inside := workspace + string(filepath.Separator)
	for _, target := range targets {
		target = filepath.Clean(target)
		if target == workspace || strings.HasPrefix(target, inside) {
			return append(roots, workspace)
		}
	}
	return roots
}

// updateStateAfterUninstall drops the agents from the install state and
// returns the ones it dropped. A missing state file is left missing.
func updateStateAfterUninstall(homeDir string, toRemove []model.AgentID) ([]model.AgentID, error) {
	var removed []model.AgentID
	err := statecoord.WithLock(homeDir, func() error {
		current, err := state.Read(homeDir)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read install state: %w", err)
		}
		kept := make([]string, 0, len(current.InstalledAgents))
		for _, agent := range current.InstalledAgents {
			if slices.Contains(toRemove, model.AgentID(agent)) {
				removed = append(removed, model.AgentID(agent))
			} else {
				kept = append(kept, agent)
			}
		}
		if len(removed) == 0 {
			return nil
		}
		current.InstalledAgents = kept
		if err := state.Write(homeDir, current); err != nil {
			removed = nil
			return fmt.Errorf("write install state: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return removed, nil
}

// unique returns the values without repetitions, in their first order; nil
// when there are none.
func unique[T comparable](values []T) []T {
	var out []T
	for _, value := range values {
		if !slices.Contains(out, value) {
			out = append(out, value)
		}
	}
	return out
}

func sortedUnique[T ~string](values []T) []T {
	out := unique(values)
	slices.Sort(out)
	return out
}
