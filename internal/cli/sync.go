package cli

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/backup"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/communitytool"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/engram"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/permissions"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/persona"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/retired"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/reviewassets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/skills"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/pipeline"
	"github.com/gentleman-programming/gentle-ai/v5/internal/planner"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
	"github.com/gentleman-programming/gentle-ai/v5/internal/verify"
)

// ─── Flags and help ─────────────────────────────────────────────────────────

// SyncFlags are the parsed flags of `lsh sync`.
type SyncFlags struct {
	Agents             []string
	Skills             []string
	SDDMode            string
	StrictTDD          bool
	IncludePermissions bool
	Scope              string
	DryRun             bool

	// The explicit markers record whether a flag was given at all, whatever
	// its value.
	skillsExplicit             bool
	strictTDDExplicit          bool
	includePermissionsExplicit bool
}

const syncHelp = `USAGE
  lsh sync [flags]

FLAGS
  --agent, --agents <list>           Agents to sync
  --skill, --skills <list>           Skills to sync
  --strict-tdd                       Retired (rejected); applicable test-first ODD is default
  --include-permissions              Include permissions component
  --scope global|workspace           Sync scope (env: LSH_INSTALL_SCOPE)
                                     workspace refreshes only workspace-scoped files and never mutates global state, backups, plugins, or routing guidance; components managed only globally are skipped
  --dry-run                          Preview plan without executing
  --help, -h                         Show this help
`

// PrintSyncHelp writes the help of `lsh sync`.
func PrintSyncHelp(w io.Writer) {
	_, _ = io.WriteString(w, syncHelp)
}

// ParseSyncFlags parses the arguments of `lsh sync`. The scope is not
// validated here.
func ParseSyncFlags(args []string) (SyncFlags, error) {
	var flags SyncFlags
	var output bytes.Buffer
	fs := flag.NewFlagSet("sync", flag.ContinueOnError)
	fs.SetOutput(&output)
	registerListFlag(fs, "agent", &flags.Agents)
	registerListFlag(fs, "agents", &flags.Agents)
	registerListFlag(fs, "skill", &flags.Skills)
	registerListFlag(fs, "skills", &flags.Skills)
	fs.BoolVar(&flags.StrictTDD, "strict-tdd", false, "retired: ODD uses applicable test-first development by default")
	fs.BoolVar(&flags.IncludePermissions, "include-permissions", false, "include permissions component in sync")
	fs.StringVar(&flags.Scope, "scope", "", "sync scope: global (default) or workspace — env: LSH_INSTALL_SCOPE")
	fs.BoolVar(&flags.DryRun, "dry-run", false, "preview plan without executing")

	if err := fs.Parse(args); err != nil {
		return SyncFlags{}, syncFlagParseError(err, output.String())
	}
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "skill", "skills":
			flags.skillsExplicit = true
		case "strict-tdd":
			flags.strictTDDExplicit = true
		case "include-permissions":
			flags.includePermissionsExplicit = true
		}
	})
	if flags.strictTDDExplicit {
		return SyncFlags{}, errors.New("--strict-tdd is retired: ODD uses applicable test-first development by default; rerun `lsh sync` without --strict-tdd (retain any other flags)")
	}
	if fs.NArg() > 0 {
		arg := fs.Arg(0)
		return SyncFlags{}, fmt.Errorf("unexpected sync argument %q — pass agents with the --agent %s flag, not a positional argument", arg, arg)
	}
	return flags, nil
}

// syncFlagParseError appends the FlagSet's usage block to a parse error.
func syncFlagParseError(err error, output string) error {
	usage := ""
	if index := strings.Index(output, "Usage of sync:"); index >= 0 {
		usage = strings.TrimRight(output[index:], "\n")
	}
	if usage == "" {
		return fmt.Errorf("%w — run `lsh sync --help` for the supported flags", err)
	}
	return fmt.Errorf("%w — run `lsh sync --help` for the supported flags:\n%s", err, usage)
}

// ─── Results ────────────────────────────────────────────────────────────────

// SyncResult is the outcome of a sync.
type SyncResult struct {
	Agents        []model.AgentID
	Selection     model.Selection
	Plan          pipeline.StagePlan
	Execution     pipeline.ExecutionResult
	Verify        verify.Report
	DryRun        bool
	NoOp          bool
	FilesChanged  int
	ChangedFiles  []string
	ManualActions []string
	Warnings      []string
	DryRunStops   []string
	SkippedAgents []SyncSkippedAgent
}

// SyncSkippedAgent is an agent, or a part of one, the sync left alone.
type SyncSkippedAgent struct {
	Agent  model.AgentID
	Part   string
	Reason string
}

// Action tells the user how to finish the skipped work.
func (s SyncSkippedAgent) Action() string {
	if s.Part != "" {
		return fmt.Sprintf("%s %s were skipped: %s; then re-run `lsh sync`", s.Agent, s.Part, s.Reason)
	}
	return fmt.Sprintf("%s was skipped: %s; then re-run `lsh sync`", s.Agent, s.Reason)
}

// PartialSyncError reports a sync that left some agents out.
type PartialSyncError struct{ Skipped []SyncSkippedAgent }

func (e *PartialSyncError) Error() string {
	actions := make([]string, 0, len(e.Skipped))
	for _, skipped := range e.Skipped {
		actions = append(actions, skipped.Action())
	}
	return "partial sync: the other selected agents were synced; " + strings.Join(actions, "; ")
}

// finishPartialSync prepends skipped agents and turns a successful run with
// skipped agents into a *PartialSyncError.
func finishPartialSync(result SyncResult, err error, skipped []SyncSkippedAgent) (SyncResult, error) {
	if len(skipped) > 0 {
		result.SkippedAgents = append(slices.Clone(skipped), result.SkippedAgents...)
	}
	if err == nil && len(result.SkippedAgents) > 0 {
		err = &PartialSyncError{Skipped: result.SkippedAgents}
	}
	return result, err
}

// ─── Selection ──────────────────────────────────────────────────────────────

// BuildSyncSelection returns the selection a sync of agentIDs manages.
func BuildSyncSelection(flags SyncFlags, agentIDs []model.AgentID) model.Selection {
	components := []model.ComponentID{model.ComponentPersona, model.ComponentEngram, model.ComponentSkills}
	if flags.IncludePermissions {
		components = append(components, model.ComponentPermission)
	}
	var skillIDs []model.SkillID
	for _, value := range flags.Skills {
		skillIDs = append(skillIDs, model.SkillID(value))
	}
	return model.Selection{
		Agents:     agentIDs,
		Components: components,
		SDDMode:    model.SDDModeID(flags.SDDMode),
		Skills:     skillIDs,
		Preset:     model.PresetFullGentleman,
	}
}

// RestorePersistedSelection replaces the selection's components, skills,
// preset and mode with the stored ones, keeping explicit flag overrides.
func RestorePersistedSelection(selection *model.Selection, persisted state.InstallState, flags SyncFlags) {
	if !persisted.SelectionConfigured {
		return
	}
	requestedSkills := selection.Skills
	persisted.RestoreSelection(selection)
	if flags.skillsExplicit {
		selection.Skills = requestedSkills
		selection.Components = append(withoutComponent(selection.Components, model.ComponentSkills), model.ComponentSkills)
	}
	if flags.includePermissionsExplicit {
		selection.Components = withoutComponent(selection.Components, model.ComponentPermission)
		if flags.IncludePermissions {
			selection.Components = append(selection.Components, model.ComponentPermission)
		}
	}
}

// withoutComponent returns a copy of components without id.
func withoutComponent(components []model.ComponentID, id model.ComponentID) []model.ComponentID {
	out := make([]model.ComponentID, 0, len(components))
	for _, component := range components {
		if component != id {
			out = append(out, component)
		}
	}
	return out
}

// installOrderedComponents orders components as the install planner does and
// appends unknown ones in their original order.
func installOrderedComponents(components []model.ComponentID) []model.ComponentID {
	graph := planner.MVPGraph()
	var known, unknown []model.ComponentID
	for _, component := range components {
		if graph.Has(component) {
			known = append(known, component)
		} else {
			unknown = append(unknown, component)
		}
	}
	resolved, err := planner.NewResolver(graph).Resolve(model.Selection{Components: known})
	if err != nil {
		return components
	}
	ordered := make([]model.ComponentID, 0, len(components))
	for _, component := range resolved.OrderedComponents {
		if slices.Contains(known, component) {
			ordered = append(ordered, component)
		}
	}
	return append(ordered, unknown...)
}

// DiscoverAgents returns the agents a sync without --agent manages: the
// stored selection when there is one, else the agents found on disk.
func DiscoverAgents(homeDir string) []model.AgentID {
	scope := agents.ReadSelectionScope(homeDir)
	switch scope.Mode {
	case agents.SelectionScopeConfigured:
		return scope.AgentIDs
	case agents.SelectionScopeUnavailable:
		return nil
	}
	registry, err := agents.NewDefaultRegistry()
	if err != nil {
		return nil
	}
	var ids []model.AgentID
	for _, installed := range agents.DiscoverInstalled(registry, homeDir) {
		ids = append(ids, installed.ID)
	}
	return ids
}

// dedupAgentIDs removes repeated agents, keeping a nil or empty input as is.
func dedupAgentIDs(ids []model.AgentID) []model.AgentID {
	if len(ids) == 0 {
		return ids
	}
	return unique(ids)
}

// ─── Persisted state ────────────────────────────────────────────────────────

func isNotExist(err error) bool {
	return errors.Is(err, fs.ErrNotExist)
}

// validatePersistedSyncState refuses a state the sync cannot trust.
func validatePersistedSyncState(persisted state.InstallState, readErr error) error {
	// guard:population persisted-sync-state-integrity fail-closed: only a missing state file or a readable state whose persona is absent or normalizable may drive a sync; everything else stops it before any write.
	if readErr != nil {
		if isNotExist(readErr) {
			return nil
		}
		return fmt.Errorf("read persisted installation state: %w", readErr)
	}
	if !persisted.PersonaPresent {
		return nil
	}
	if persisted.Persona == "" {
		return errors.New("validate persisted persona: explicitly empty persona is not valid") // refusal:by-design operator-knowledge: the operator restores the persona in the state file they edited
	}
	if strings.TrimSpace(persisted.Persona) == "" {
		return errors.New("validate persisted persona: whitespace-only persona is not valid") // refusal:by-design operator-knowledge: the operator restores the persona in the state file they edited
	}
	if _, err := normalizePersona(persisted.Persona); err != nil {
		return fmt.Errorf("validate persisted persona: %w", err)
	}
	return nil
}

// applyResolvedPersona keeps a selected persona, else uses the stored one,
// else neutral.
func applyResolvedPersona(selection *model.Selection, stored string) {
	if selection.Persona != "" {
		return
	}
	resolved, err := normalizePersona(stored)
	if err != nil {
		resolved = model.PersonaNeutral
	}
	selection.Persona = resolved
}

// restorePersistedCommunityTools fills an unset community-tool list from the
// state, or from managed CodeGraph guidance left by an older release.
func restorePersistedCommunityTools(homeDir string, selection *model.Selection, persisted state.InstallState) {
	if selection.CommunityTools != nil {
		return
	}
	if persisted.CommunityToolsConfigured {
		tools := []model.CommunityToolID{}
		for _, name := range persisted.CommunityTools {
			if model.CommunityToolID(name) == model.CommunityToolCodeGraph {
				tools = append(tools, model.CommunityToolCodeGraph)
			}
		}
		selection.CommunityTools = tools
		return
	}
	if communitytool.HasManagedCodeGraphGuidance(homeDir) {
		selection.CommunityTools = []model.CommunityToolID{model.CommunityToolCodeGraph}
	}
}

// claudeOrchestratorRole is the assignment key a sync never restores.
const claudeOrchestratorRole = "orchestrator"

// restorePersistedModelAssignments copies stored model assignments into a
// selection that has none.
func restorePersistedModelAssignments(selection *model.Selection, persisted state.InstallState) {
	if len(selection.ClaudePhaseAssignments) == 0 && len(persisted.ClaudePhaseAssignments) > 0 {
		phases := map[string]model.ClaudePhaseAssignment{}
		for role, stored := range persisted.ClaudePhaseAssignments {
			assignment := model.ClaudePhaseAssignment{Model: model.ClaudeModelAlias(stored.Model), Effort: model.ClaudeEffort(stored.Effort)}
			if role == claudeOrchestratorRole || !assignment.Valid() {
				continue
			}
			phases[role] = assignment
		}
		if len(phases) > 0 {
			selection.ClaudePhaseAssignments = phases
		}
	}
	if len(selection.ClaudePhaseAssignments) == 0 && len(selection.ClaudeModelAssignments) == 0 && len(persisted.ClaudeModelAssignments) > 0 {
		models := map[string]model.ClaudeModelAlias{}
		for role, alias := range persisted.ClaudeModelAssignments {
			if role != claudeOrchestratorRole {
				models[role] = model.ClaudeModelAlias(alias)
			}
		}
		if len(models) > 0 {
			selection.ClaudeModelAssignments = models
		}
	}
}

// persistSyncManagedAssetState records which lsh wrote the managed assets.
func persistSyncManagedAssetState(homeDir string, selection model.Selection, writer string) error {
	return withInstallStateLock(homeDir, func() error {
		current, err := state.Read(homeDir)
		if err != nil {
			if !isNotExist(err) {
				return fmt.Errorf("read install state for managed asset provenance: %w; run `lsh install` to rewrite %s", err, state.Path(homeDir))
			}
			current = state.InstallState{}
		}
		current.InstalledBinaryVersion = AppVersion
		current.ManagedAssetDigest = writer
		current.DropRetiredComponents()
		if !current.CommunityToolsConfigured && selection.CommunityTools != nil {
			current.CommunityTools = communityToolIDsToStrings(selection.CommunityTools)
			current.CommunityToolsConfigured = true
		}
		now := time.Now().UTC()
		current.LastSyncedAt = &now
		if err := state.WriteReconciled(homeDir, current); err != nil {
			return fmt.Errorf("persist managed asset provenance: %w", err)
		}
		return nil
	})
}

// ─── Entry points ───────────────────────────────────────────────────────────

// RunSync runs `lsh sync` with the given arguments.
func RunSync(args []string) (SyncResult, error) {
	flags, err := ParseSyncFlags(args)
	if err != nil {
		return SyncResult{}, err
	}
	scope, err := ResolveInstallScope(flags.Scope)
	if err != nil {
		return SyncResult{}, err
	}
	homeDir, err := osUserHomeDir()
	if err != nil {
		return SyncResult{}, fmt.Errorf("resolve user home directory: %w", err)
	}
	agentIDs, err := syncAgentIDs(flags, homeDir)
	if err != nil {
		return SyncResult{}, err
	}
	selection := BuildSyncSelection(flags, agentIDs)

	persisted, readErr := state.Read(homeDir)
	if err := validatePersistedSyncState(persisted, readErr); err != nil {
		return SyncResult{Agents: agentIDs, Selection: selection}, err
	}
	RestorePersistedSelection(&selection, persisted, flags)
	restorePersistedCommunityTools(homeDir, &selection, persisted)
	restorePersistedModelAssignments(&selection, persisted)
	applyResolvedPersona(&selection, persisted.Persona)

	if flags.DryRun {
		return dryRunSync(homeDir, selection, scope, persisted)
	}
	result, err := runSyncWithSelectionScope(homeDir, selection, scope, persisted, readErr)
	result, err = finishPartialSync(result, err, nil)
	result.DryRun = false
	return result, err
}

// syncAgentIDs returns the flag agents, or the discovered ones, without
// repeats.
func syncAgentIDs(flags SyncFlags, homeDir string) ([]model.AgentID, error) {
	if len(flags.Agents) == 0 {
		return dedupAgentIDs(DiscoverAgents(homeDir)), nil
	}
	ids, err := asAgentIDs(flags.Agents)
	if err != nil {
		return nil, err
	}
	return dedupAgentIDs(ids), nil
}

// dryRunSync builds the sync plan without executing it.
func dryRunSync(homeDir string, selection model.Selection, scope InstallScope, persisted state.InstallState) (SyncResult, error) {
	result := SyncResult{Agents: selection.Agents, Selection: selection, DryRun: true}
	noOp, err := zeroAgentSyncNoOp(homeDir, selection, scope)
	if err != nil {
		return result, err
	}
	if noOp {
		result.NoOp = true
		return result, nil
	}
	runtime, err := newSyncRuntimeWithScope(homeDir, selection, scope)
	if err != nil {
		return result, err
	}
	defer runtime.state.cleanupCompatibilityTransaction()
	defer runtime.state.cleanupRollbackSnapshot()

	runtime.enableRetiredCleanups(persisted)
	result.Plan = syncStagePlan(runtime)
	if err := planBackupTargetError(result.Plan); err != nil {
		return result, fmt.Errorf("resolve backup targets: %w", err)
	}
	return result, nil
}

// planBackupTargetError returns the target-resolution error carried by the
// plan's backup step, if any.
func planBackupTargetError(plan pipeline.StagePlan) error {
	for _, step := range plan.Prepare {
		if prepare, ok := step.(prepareBackupStep); ok && prepare.targetErr != nil {
			return prepare.targetErr
		}
	}
	return nil
}

// RunSyncWithSelection syncs a ready selection in the global scope.
func RunSyncWithSelection(homeDir string, selection model.Selection) (SyncResult, error) {
	return RunSyncWithSelectionScope(homeDir, selection, ScopeGlobal)
}

// RunSyncWithSelectionScope syncs a ready selection. It does not restore the
// stored selection or model assignments.
func RunSyncWithSelectionScope(homeDir string, selection model.Selection, scope InstallScope) (SyncResult, error) {
	if _, err := parseInstallScope(string(scope)); err != nil {
		return SyncResult{}, err
	}
	refused := SyncResult{Agents: selection.Agents, Selection: selection}
	if selection.Persona != "" {
		if strings.TrimSpace(string(selection.Persona)) == "" {
			return refused, errors.New("validate selected persona: whitespace-only persona is not valid") // refusal:by-design operator-knowledge: the caller chose the persona and passes a real one
		}
		normalized, err := normalizePersona(string(selection.Persona))
		if err != nil {
			return refused, fmt.Errorf("validate selected persona: %w", err)
		}
		selection.Persona = normalized
	}
	persisted, readErr := state.Read(homeDir)
	if readErr != nil && !isNotExist(readErr) {
		return refused, fmt.Errorf("read persisted installation state: %w", readErr)
	}
	result, err := runSyncWithSelectionScope(homeDir, selection, scope, persisted, readErr)
	return finishPartialSync(result, err, nil)
}

// zeroAgentSyncNoOp reports whether a sync without agents has nothing to
// do. A global sync without agents still refreshes the shared skills
// directory when that would change something.
func zeroAgentSyncNoOp(homeDir string, selection model.Selection, scope InstallScope) (bool, error) {
	if len(selection.Agents) > 0 {
		return false, nil
	}
	if scope == ScopeWorkspace {
		return true, nil
	}
	refreshable, err := compatibilitySkillsRefreshable(homeDir, selection)
	if err != nil {
		return false, err
	}
	return !refreshable, nil
}

// runSyncWithSelectionScope runs the sync with a state read by the caller.
func runSyncWithSelectionScope(homeDir string, selection model.Selection, scope InstallScope, persistedState state.InstallState, persistedStateErr error) (SyncResult, error) {
	result := SyncResult{Agents: selection.Agents, Selection: selection}
	if err := validatePersistedSyncState(persistedState, persistedStateErr); err != nil {
		return result, err
	}
	restorePersistedCommunityTools(homeDir, &selection, persistedState)
	applyResolvedPersona(&selection, persistedState.Persona)
	result.Selection = selection

	noOp, err := zeroAgentSyncNoOp(homeDir, selection, scope)
	if err != nil {
		return result, err
	}
	if noOp {
		result.NoOp = true
		return result, nil
	}

	runtime, err := newSyncRuntimeWithScope(homeDir, selection, scope)
	if err != nil {
		return result, err
	}
	discardSnapshot := false
	defer runtime.state.cleanupCompatibilityTransaction()
	defer runtime.state.cleanupRollbackSnapshot()
	defer func() { runtime.state.finalizeSnapshot(discardSnapshot) }()

	runtime.enableRetiredCleanups(persistedState)
	plan := syncStagePlan(runtime)
	result.Plan = plan

	before, err := snapshotSyncFiles(runtime.managedPaths)
	if err != nil {
		return result, err
	}

	orchestrator := pipeline.NewOrchestrator(pipeline.DefaultRollbackPolicy())
	execution := orchestrator.Execute(plan)
	result.Execution = execution
	compatibilityChanged := runtime.state.compatibilityChangedFiles()
	if execution.Err != nil {
		return result, fmt.Errorf("execute sync pipeline: %w", execution.Err)
	}

	result.ManualActions = append(result.ManualActions, runtime.state.nativeReviewActions...)
	result.ManualActions = append(result.ManualActions, runtime.workspaceSkips...)
	result.Warnings = cleanWarnings(runtime.state.warnings)

	changed, err := compareChangedSyncFiles(runtime.changedFiles, before)
	if err != nil {
		return result, rollbackPostApplyError(orchestrator, execution, err)
	}
	changed = dedupPaths(append(changed, compatibilityChanged...))
	if len(changed) == 0 {
		changed = nil
	}
	result.ChangedFiles = changed
	result.FilesChanged = len(changed)
	result.NoOp = len(changed) == 0

	report := withFailedSyncVerificationNote(runPostSyncVerificationWithState(homeDir, runtime.workspaceDir, scope, selection, runtime.state))
	result.Verify = report
	var verifyErr error
	if !report.Ready {
		verifyErr = fmt.Errorf("post-sync verification failed:\n%s", verify.RenderReport(report))
		if report.RollbackRequired {
			return result, rollbackPostApplyError(orchestrator, execution, verifyErr)
		}
	}

	writer, err := deriveManagedAssetWriter()
	if err != nil {
		return result, rollbackPostApplyError(orchestrator, execution, fmt.Errorf("derive managed asset writer identity: %w", err))
	}
	if scope == ScopeGlobal {
		if err := persistSyncManagedAssetState(homeDir, selection, writer); err != nil {
			return result, rollbackPostApplyError(orchestrator, execution, fmt.Errorf("persist sync managed asset state: %w", err))
		}
	}
	orchestrator.Finish()
	discardSnapshot = result.NoOp && verifyErr == nil
	return result, verifyErr
}

// cleanWarnings drops blank and repeated warnings.
func cleanWarnings(warnings []string) []string {
	var out []string
	for _, warning := range warnings {
		if strings.TrimSpace(warning) == "" || slices.Contains(out, warning) {
			continue
		}
		out = append(out, warning)
	}
	return out
}

// ─── Runtime and stage plan ─────────────────────────────────────────────────

// syncRuntime holds what one sync run plans and accumulates.
type syncRuntime struct {
	homeDir      string
	workspaceDir string
	scope        InstallScope
	selection    model.Selection
	agentIDs     []model.AgentID
	backupRoot   string
	state        *runtimeState

	// managedPaths are the backup targets of the plan, set by stagePlan.
	managedPaths []string
	// changedFiles accumulates the files the steps report as changed.
	changedFiles []string
	// workspaceSkips are the manual actions of components skipped because
	// they are managed only in the global scope.
	workspaceSkips []string

	cleanupRetiredGGA      bool
	cleanupRetiredContext7 bool
}

// syncStagePlan builds the plan of a runtime. Tests replace it.
var syncStagePlan = func(runtime *syncRuntime) pipeline.StagePlan {
	return runtime.stagePlan()
}

// newSyncRuntimeWithScope prepares a sync run. A workspace run snapshots into
// a temporary directory and never touches the backup store.
func newSyncRuntimeWithScope(homeDir string, selection model.Selection, scope InstallScope) (*syncRuntime, error) {
	workspaceDir, _ := os.Getwd()
	runtime := &syncRuntime{
		homeDir:      homeDir,
		workspaceDir: workspaceDir,
		scope:        scope,
		selection:    selection,
		agentIDs:     selection.Agents,
		backupRoot:   state.BackupsDir(homeDir),
		state:        &runtimeState{},
	}
	if scope == ScopeWorkspace {
		dir, err := os.MkdirTemp("", "lsh-rollback-*")
		if err != nil {
			return nil, fmt.Errorf("create workspace sync snapshot directory: %w", err)
		}
		runtime.state.rollbackSnapshotDir = dir
		runtime.backupRoot = ""
		return runtime, nil
	}
	transaction, err := newCompatibilityRefreshTransaction(homeDir, selection.Components, selection)
	if err != nil {
		return nil, err
	}
	runtime.state.compatibilityTransaction = transaction
	return runtime, nil
}

// enableRetiredCleanups schedules the one-shot cleanups of retired
// components the state still lists (global scope only).
func (r *syncRuntime) enableRetiredCleanups(persisted state.InstallState) {
	if r.scope != ScopeGlobal {
		return
	}
	r.cleanupRetiredGGA = retiredGGAListed(persisted)
	r.cleanupRetiredContext7 = retiredContext7Listed(persisted)
}

func (r *syncRuntime) stagePlan() pipeline.StagePlan {
	adapters := resolveAdapters(r.agentIDs)
	targets, targetErr := syncBackupTargetsScoped(r.homeDir, r.workspaceDir, r.scope, r.selection, adapters)
	staleRule := staleEngramRule(r.homeDir, r.scope, r.selection.Components, r.agentIDs)
	if r.cleanupRetiredGGA {
		targets = sortedPaths(append(targets, retired.GGAPaths(r.homeDir)...))
	}
	if r.cleanupRetiredContext7 {
		targets = sortedPaths(append(targets, retired.Context7ConfigPath(r.homeDir)))
	}
	if staleRule {
		targets = sortedPaths(append(targets, claude.RulePath(r.homeDir, claude.RuleEngram)))
	}
	r.managedPaths = targets

	snapshotDir := filepath.Join(r.backupRoot, time.Now().UTC().Format("20060102150405.000000000"))
	if r.scope == ScopeWorkspace {
		snapshotDir = r.state.rollbackSnapshotDir
	}
	prepare := []pipeline.Step{prepareBackupStep{
		id:          "prepare:backup-snapshot",
		snapshotter: backup.NewSnapshotter(),
		snapshotDir: snapshotDir,
		targets:     targets,
		targetErr:   targetErr,
		state:       r.state,
		backupRoot:  r.backupRoot,
		deferPrune:  true,
		source:      backup.BackupSourceSync,
		description: "pre-sync snapshot",
		appVersion:  AppVersion,
	}}

	apply := []pipeline.Step{rollbackRestoreStep{id: "apply:rollback-restore", state: r.state, homeDir: r.homeDir, workspaceDir: r.workspaceDir}}
	apply = append(apply, r.retiredCleanupSteps(staleRule)...)
	for _, component := range installOrderedComponents(r.selection.Components) {
		apply = append(apply, componentSyncStep{
			id:           "sync:component:" + string(component),
			component:    component,
			homeDir:      r.homeDir,
			workspaceDir: r.workspaceDir,
			scope:        r.scope,
			agents:       r.agentIDs,
			selection:    r.selection,
			changedFiles: &r.changedFiles,
			skipped:      &r.workspaceSkips,
			state:        r.state,
		})
	}
	if r.scope == ScopeGlobal && needsCompatibilitySkillsRefresh(r.selection.Components) {
		apply = append(apply, compatibilitySkillsRefreshStep{
			id:           "sync:compatibility-skills-refresh",
			homeDir:      r.homeDir,
			components:   r.selection.Components,
			selection:    r.selection,
			changedFiles: &r.changedFiles,
			transaction:  r.state.compatibilityTransaction,
			anchored:     usesAnchoredCompatibilityTransaction(),
		})
	}
	for _, agent := range r.agentIDs {
		if !nativeReviewAgentSupported(agent) {
			continue
		}
		apply = append(apply, nativeReviewAgentStep{
			id:           "sync:agent:native-review:" + string(agent),
			agent:        agent,
			homeDir:      r.homeDir,
			workspaceDir: r.workspaceDir,
			scope:        r.scope,
			selection:    r.selection,
			changedFiles: &r.changedFiles,
			state:        r.state,
		})
	}
	for _, agent := range r.agentIDs {
		apply = append(apply, agentRoutingGuidanceStep{
			claudeModels: r.selection.ClaudeModelAssignments,
			claudePhases: r.selection.ClaudePhaseAssignments,
			promptOnly:   agent == model.AgentClaudeCode && r.scope == ScopeWorkspace,
			id:           "sync:agent-guidance:" + string(agent),
			agent:        agent,
			homeDir:      r.homeDir,
			workspaceDir: r.workspaceDir,
			scope:        r.scope,
			changedFiles: &r.changedFiles,
		})
	}
	if step := r.codeGraphStep(); step != nil {
		apply = append(apply, step)
	}
	return pipeline.StagePlan{Prepare: prepare, Apply: apply}
}

// retiredCleanupSteps returns the scheduled retired-component cleanups.
func (r *syncRuntime) retiredCleanupSteps(staleRule bool) []pipeline.Step {
	var steps []pipeline.Step
	if r.cleanupRetiredGGA {
		steps = append(steps, retiredGGACleanupStep{homeDir: r.homeDir, changedFiles: &r.changedFiles})
	}
	if r.cleanupRetiredContext7 {
		steps = append(steps, retiredContext7CleanupStep{homeDir: r.homeDir, changedFiles: &r.changedFiles})
	}
	if staleRule {
		steps = append(steps, retiredEngramRuleCleanupStep{homeDir: r.homeDir, changedFiles: &r.changedFiles})
	}
	return steps
}

// codeGraphStep returns the global CodeGraph step: the guidance refresh when
// CodeGraph is selected, else the removal of its Claude rule.
func (r *syncRuntime) codeGraphStep() pipeline.Step {
	if r.scope != ScopeGlobal {
		return nil
	}
	if r.selection.HasCommunityTool(model.CommunityToolCodeGraph) {
		return &codeGraphGuidanceSyncStep{
			id:                 "sync:community-tool:codegraph-guidance",
			homeDir:            r.homeDir,
			runner:             codeGraphHomeRunner{homeDir: r.homeDir},
			changedFiles:       &r.changedFiles,
			guidanceBeforeSync: communitytool.HasAnyCodeGraphGuidance(r.homeDir),
		}
	}
	return &codeGraphRuleCleanupSyncStep{
		id:           "sync:community-tool:codegraph-rule-cleanup",
		homeDir:      r.homeDir,
		changedFiles: &r.changedFiles,
	}
}

// ─── Backup targets ─────────────────────────────────────────────────────────

// globalOnlyComponent reports whether a component writes only global files.
func globalOnlyComponent(component model.ComponentID) bool {
	return component == model.ComponentPermission
}

// workspaceScopedAdapters drops the adapters whose writes for the component
// are global-only.
func workspaceScopedAdapters(component model.ComponentID, adapters []agents.Adapter) []agents.Adapter {
	if globalOnlyComponent(component) {
		return nil
	}
	return adapters
}

// syncBackupTargetsScoped lists every file a sync of selection may write,
// sorted and without repeats.
func syncBackupTargetsScoped(homeDir, workspaceDir string, scope InstallScope, selection model.Selection, adapters []agents.Adapter) ([]string, error) {
	global := scope == ScopeGlobal
	var paths []string
	for _, component := range selection.Components {
		if component == model.ComponentSDD {
			continue
		}
		scoped := adapters
		if !global {
			scoped = workspaceScopedAdapters(component, adapters)
		}
		paths = append(paths, syncComponentPathsWithWorkspaceScoped(homeDir, workspaceDir, scope, selection, scoped, component)...)
		paths = append(paths, claudePromptMigrationBackupTargets(homeDir, scope, scoped, component)...)
		if component == model.ComponentPersona {
			paths = append(paths, personaOutputStyleBackupPaths(homeDir, workspaceDir, scope, selection, scoped)...)
		}
	}
	paths = append(paths, routingGuidancePaths(homeDir, workspaceDir, scope, adapters)...)
	for _, adapter := range adapters {
		if global && adapter.Agent() == model.AgentClaudeCode {
			paths = append(paths, adapter.SettingsPath(homeDir))
		}
		paths = append(paths, syncNativeReviewBackupTargets(homeDir, workspaceDir, scope, adapter)...)
	}
	skillTargets, err := syncSkillBackupTargets(homeDir, workspaceDir, scope, selection, adapters)
	if err != nil {
		return nil, err
	}
	paths = append(paths, skillTargets...)
	if global {
		compatibility, err := compatibilityBackupTargets(homeDir, selection)
		if err != nil {
			return nil, err
		}
		paths = append(paths, compatibility...)
		if selection.HasCommunityTool(model.CommunityToolCodeGraph) {
			paths = append(paths, communitytool.CodeGraphManagedPaths(homeDir)...)
		} else {
			paths = append(paths, claude.RulePath(homeDir, claude.RuleCodeGraph))
		}
	}
	if !global {
		paths = slices.DeleteFunc(paths, func(path string) bool {
			return pathUnderHomeOnly(path, homeDir, workspaceDir)
		})
	}
	return sortedPaths(paths), nil
}

// syncComponentPathsWithWorkspaceScoped returns the files a component's sync
// writes for the adapters.
func syncComponentPathsWithWorkspaceScoped(homeDir, workspaceDir string, scope InstallScope, selection model.Selection, adapters []agents.Adapter, component model.ComponentID) []string {
	if component == model.ComponentPersona {
		return syncPersonaPathsWithWorkspaceScoped(homeDir, workspaceDir, scope, selection, adapters)
	}
	return componentPathsWithWorkspaceScoped(homeDir, workspaceDir, scope, selection, adapters, component)
}

// syncPersonaPathsWithWorkspaceScoped returns the files the persona sync
// writes: the commits rule or the system prompt, and with output styles the
// style file and the settings file.
func syncPersonaPathsWithWorkspaceScoped(homeDir, workspaceDir string, scope InstallScope, selection model.Selection, adapters []agents.Adapter) []string {
	var paths []string
	for _, adapter := range adapters {
		if !adapter.SupportsSystemPrompt() {
			continue
		}
		dir := componentInjectionDirScoped(homeDir, workspaceDir, scope, adapter)
		if claudeRulesDelivery(adapter, scope) {
			paths = append(paths, claude.RulePath(dir, claude.RuleCommits))
		} else {
			paths = append(paths, adapter.SystemPromptFile(dir))
		}
		if adapter.SupportsOutputStyles() {
			style := persona.ResourcePlanFor(selection.Persona).OutputStylePaths(adapter.OutputStyleDir(dir))
			if style.Write != "" {
				paths = append(paths, style.Write)
			}
			paths = append(paths, adapter.SettingsPath(dir))
		}
	}
	return paths
}

// personaOutputStyleBackupPaths returns every output-style path the persona
// plan backs up.
func personaOutputStyleBackupPaths(homeDir, workspaceDir string, scope InstallScope, selection model.Selection, adapters []agents.Adapter) []string {
	var paths []string
	for _, adapter := range adapters {
		if !adapter.SupportsOutputStyles() {
			continue
		}
		dir := componentInjectionDirScoped(homeDir, workspaceDir, scope, adapter)
		paths = append(paths, persona.ResourcePlanFor(selection.Persona).OutputStylePaths(adapter.OutputStyleDir(dir)).Backup...)
	}
	return paths
}

// syncNativeReviewBackupTargets returns the native review files of an agent: the
// ledger and agent files, and globally the themes and the status line.
func syncNativeReviewBackupTargets(homeDir, workspaceDir string, scope InstallScope, adapter agents.Adapter) []string {
	names := reviewassets.NativeAgentFileNames(adapter.Agent())
	if len(names) == 0 {
		return nil
	}
	subAgentsDir := adapter.SubAgentsDir(componentInjectionDirScoped(homeDir, workspaceDir, scope, adapter))
	paths := []string{filepath.Join(subAgentsDir, reviewassets.OwnershipLedgerFilename)}
	for _, name := range names {
		paths = append(paths, filepath.Join(subAgentsDir, name))
	}
	if scope != ScopeGlobal {
		return paths
	}
	themesDir := reviewassets.ThemesDir(adapter, homeDir)
	for _, name := range reviewassets.ThemeFileNames(adapter.Agent()) {
		paths = append(paths, filepath.Join(themesDir, name))
	}
	if reviewassets.StatusLineSupported(adapter.Agent()) {
		paths = append(paths, reviewassets.StatusLineScriptPath(adapter, homeDir), adapter.SettingsPath(homeDir))
	}
	return paths
}

// syncSkillBackupTargets returns the skill files of every adapter when
// skills are selected.
func syncSkillBackupTargets(homeDir, workspaceDir string, scope InstallScope, selection model.Selection, adapters []agents.Adapter) ([]string, error) {
	if !selection.HasComponent(model.ComponentSkills) {
		return nil, nil
	}
	var paths []string
	for _, adapter := range adapters {
		if !adapter.SupportsSkills() {
			continue
		}
		dir := componentInjectionDirScoped(homeDir, workspaceDir, scope, adapter)
		skillPaths, err := skills.DirectoryPaths(adapter.SkillsDir(dir), selectedSkillIDs(selection), "")
		if err != nil {
			return nil, fmt.Errorf("enumerate %s skill backup targets: %w", adapter.Agent(), err)
		}
		paths = append(paths, skillPaths...)
		support, err := skillSupportBackupTargets(dir, adapter, selection)
		if err != nil {
			return nil, err
		}
		paths = append(paths, support...)
	}
	return paths, nil
}

// compatibilityBackupTargets returns the shared compatibility skill files
// when the shared directory exists.
func compatibilityBackupTargets(homeDir string, selection model.Selection) ([]string, error) {
	dir, exists, err := compatibilitySkillsDir(homeDir)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, nil
	}
	return compatibilitySkillFiles(dir, selection.Components, selection)
}

// pathUnder reports whether path is dir or inside it.
func pathUnder(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// pathUnderHomeOnly reports whether path is under the home but not under the
// workspace.
func pathUnderHomeOnly(path, homeDir, workspaceDir string) bool {
	return !pathUnder(path, workspaceDir) && pathUnder(path, homeDir)
}

// dedupPaths drops blank and repeated paths, keeping first-seen order; nil
// for an empty input.
func dedupPaths(paths []string) []string {
	if len(paths) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(paths))
	out := make([]string, 0, len(paths))
	for _, path := range paths {
		if strings.TrimSpace(path) == "" || seen[path] {
			continue
		}
		seen[path] = true
		out = append(out, path)
	}
	return out
}

// sortedPaths returns the paths without blanks or repeats, sorted.
func sortedPaths(paths []string) []string {
	out := dedupPaths(paths)
	slices.Sort(out)
	return out
}

// ─── Component steps ────────────────────────────────────────────────────────

// componentSyncStep refreshes one component for every agent.
type componentSyncStep struct {
	id           string
	component    model.ComponentID
	homeDir      string
	workspaceDir string
	scope        InstallScope
	agents       []model.AgentID
	selection    model.Selection
	changedFiles *[]string
	skipped      *[]string
	state        *runtimeState
}

func (s componentSyncStep) ID() string { return s.id }

func (s componentSyncStep) Run() error {
	adapters := resolveAdapters(s.agents)
	if s.scope == ScopeWorkspace && globalOnlyComponent(s.component) {
		for _, adapter := range adapters {
			s.recordSkip(fmt.Sprintf("workspace scope skipped %s for %s: managed only in the global scope", s.component, adapter.Agent()))
		}
		adapters = nil
	}
	engramVersion := ""
	if s.component == model.ComponentEngram && len(adapters) > 0 {
		engramVersion, _ = resolveEngramVersion("engram")
	}
	for _, adapter := range adapters {
		if err := s.syncAdapter(adapter, engramVersion); err != nil {
			return err
		}
	}
	return nil
}

func (s componentSyncStep) syncAdapter(adapter agents.Adapter, engramVersion string) error {
	dir := componentInjectionDirScoped(s.homeDir, s.workspaceDir, s.scope, adapter)
	agent := adapter.Agent()
	switch s.component {
	case model.ComponentEngram:
		options := engram.InjectOptions{Version: engramVersion}
		var result engram.InjectionResult
		var err error
		if s.scope == ScopeWorkspace {
			result, err = engram.InjectWorkspaceWithOptions(dir, adapter, options)
		} else {
			result, err = engram.InjectWithOptions(dir, adapter, options)
		}
		if err != nil {
			return fmt.Errorf("sync engram for %q: %w", agent, err)
		}
		s.recordChanged(result.Changed, result.Files)
	case model.ComponentSDD:
		// Legacy component: nothing to refresh.
	case model.ComponentSkills:
		skillIDs := selectedSkillIDs(s.selection)
		if len(skillIDs) == 0 {
			return nil
		}
		result, err := skills.Inject(dir, adapter, skillIDs)
		if err != nil {
			return fmt.Errorf("sync skills for %q: %w", agent, err)
		}
		s.recordChanged(result.Changed, result.Files)
	case model.ComponentPermission:
		result, err := permissions.Inject(s.homeDir, adapter)
		if err != nil {
			return fmt.Errorf("sync permissions for %q: %w", agent, err)
		}
		s.state.addWarnings(result.Warnings...)
		s.recordChanged(result.Changed, result.Files)
	case model.ComponentPersona:
		inject := injectSyncPersona
		if s.scope == ScopeWorkspace {
			inject = injectSyncPersonaWorkspace
		}
		result, err := inject(dir, adapter, s.selection.Persona)
		if err != nil {
			return fmt.Errorf("sync persona for %q: %w", agent, err)
		}
		s.state.addWarnings(result.Warnings...)
		s.recordChanged(result.Changed, result.Files)
	default:
		return fmt.Errorf("component %q is not supported in sync runtime", s.component)
	}
	return nil
}

func (s componentSyncStep) recordChanged(changed bool, files []string) {
	if changed {
		syncRecordChangedFiles(s.changedFiles, files...)
	}
}

func (s componentSyncStep) recordSkip(action string) {
	if s.skipped != nil {
		*s.skipped = append(*s.skipped, action)
	}
}

// ─── CodeGraph steps and runner ─────────────────────────────────────────────

// codeGraphGuidanceSyncStep refreshes CodeGraph guidance when CodeGraph is in
// use and otherwise only removes legacy guidance.
type codeGraphGuidanceSyncStep struct {
	id                 string
	homeDir            string
	runner             communitytool.Runner
	changedFiles       *[]string
	guidanceBeforeSync bool

	snapshots map[string]syncFileSnapshot
}

func (s *codeGraphGuidanceSyncStep) ID() string { return s.id }

func (s *codeGraphGuidanceSyncStep) Run() error {
	snapshots, err := snapshotSyncFiles(communitytool.CodeGraphManagedPaths(s.homeDir))
	if err != nil {
		return err
	}
	s.snapshots = snapshots

	detector := communitytool.DetectorFunc(cmdLookPath)
	result, configured, err := communitytool.RefreshCodeGraphGuidanceIfConfigured(s.homeDir, detector)
	if err != nil {
		return s.fail(fmt.Errorf("sync CodeGraph guidance: %w", err))
	}
	if !configured && s.guidanceBeforeSync && codeGraphCLIAvailable(s.homeDir, detector) {
		result, err = communitytool.InjectCodeGraphGuidance(s.homeDir)
		if err != nil {
			return s.fail(fmt.Errorf("sync CodeGraph guidance: %w", err))
		}
		configured = true
	}
	s.record(result)
	if configured {
		return nil
	}
	cleaned, err := communitytool.CleanLegacyCodeGraphGuidance(s.homeDir)
	if err != nil {
		return s.fail(fmt.Errorf("sync legacy CodeGraph guidance cleanup: %w", err))
	}
	s.record(cleaned)
	return nil
}

func (s *codeGraphGuidanceSyncStep) Rollback() error {
	return restoreSyncFiles(s.snapshots)
}

func (s *codeGraphGuidanceSyncStep) record(result communitytool.GuidanceInjectionResult) {
	if result.Changed {
		syncRecordChangedFiles(s.changedFiles, result.Files...)
	}
}

func (s *codeGraphGuidanceSyncStep) fail(err error) error {
	return errors.Join(err, restoreSyncFiles(s.snapshots))
}

func codeGraphCLIAvailable(homeDir string, detector communitytool.Detector) bool {
	return communitytool.DetectStatus(model.CommunityToolCodeGraph, homeDir, detector).CLI == communitytool.AvailabilityAvailable
}

// codeGraphRuleCleanupSyncStep removes the Claude CodeGraph rule when
// CodeGraph is not selected.
type codeGraphRuleCleanupSyncStep struct {
	id           string
	homeDir      string
	changedFiles *[]string

	snapshots map[string]syncFileSnapshot
}

func (s *codeGraphRuleCleanupSyncStep) ID() string { return s.id }

func (s *codeGraphRuleCleanupSyncStep) Run() error {
	path := claude.RulePath(s.homeDir, claude.RuleCodeGraph)
	snapshots, err := snapshotSyncFiles([]string{path})
	if err != nil {
		return err
	}
	s.snapshots = snapshots
	removed, err := communitytool.RemoveClaudeCodeGraphRule(s.homeDir)
	if err != nil {
		return errors.Join(fmt.Errorf("sync CodeGraph rule cleanup: %w", err), restoreSyncFiles(snapshots))
	}
	if removed {
		syncRecordChangedFiles(s.changedFiles, path)
	}
	return nil
}

func (s *codeGraphRuleCleanupSyncStep) Rollback() error {
	return restoreSyncFiles(s.snapshots)
}

// codeGraphHomeRunner runs CodeGraph commands for a home directory.
type codeGraphHomeRunner struct {
	homeDir string
}

func (r codeGraphHomeRunner) Run(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	system.EnsureCommandDir(cmd)
	if env := codeGraphHomeEnv(r.homeDir); env != nil {
		cmd.Env = env
	}
	output, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}
	if text := strings.TrimSpace(string(output)); text != "" {
		return fmt.Errorf("%w: %s", err, text)
	}
	return err
}

// codeGraphHomeEnv returns the process environment pointed at homeDir, or
// nil when homeDir is the real home.
func codeGraphHomeEnv(homeDir string) []string {
	if homeDir == "" {
		return nil
	}
	if realHome, err := os.UserHomeDir(); err == nil && filepath.Clean(realHome) == filepath.Clean(homeDir) {
		return nil
	}
	overrides := map[string]string{
		"HOME":            homeDir,
		"XDG_CONFIG_HOME": filepath.Join(homeDir, ".config"),
	}
	var env []string
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if _, replaced := overrides[key]; !replaced {
			env = append(env, entry)
		}
	}
	for key, value := range overrides {
		env = append(env, key+"="+value)
	}
	return env
}

// ─── Sync file snapshots ────────────────────────────────────────────────────

// syncFileSnapshot is the recorded state of one managed path. For a symlink,
// data and mode belong to its final target.
type syncFileSnapshot struct {
	exists       bool
	data         []byte
	mode         os.FileMode
	symlink      bool
	linkTarget   string
	targetPath   string
	targetExists bool
}

// writeSyncFileAtomic writes restored content. Tests replace it.
var writeSyncFileAtomic = filemerge.WriteFileAtomicMode

// compareChangedSyncFiles lists the candidates that changed since the
// snapshot. Tests replace it.
var compareChangedSyncFiles = changedSyncFiles

// snapshotSyncFiles records the current state of every path.
func snapshotSyncFiles(paths []string) (map[string]syncFileSnapshot, error) {
	snapshots := map[string]syncFileSnapshot{}
	for _, path := range dedupPaths(paths) {
		snapshot, err := snapshotSyncFile(path)
		if err != nil {
			return nil, err
		}
		snapshots[path] = snapshot
	}
	return snapshots, nil
}

func snapshotSyncFile(path string) (syncFileSnapshot, error) {
	info, err := os.Lstat(path)
	if isNotExist(err) {
		return syncFileSnapshot{}, nil
	}
	if err != nil {
		return syncFileSnapshot{}, fmt.Errorf("inspect managed sync file %q: %w", path, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return snapshotSyncSymlink(path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return syncFileSnapshot{}, fmt.Errorf("snapshot managed sync file %q: %w", path, err)
	}
	return syncFileSnapshot{exists: true, data: data, mode: info.Mode().Perm()}, nil
}

func snapshotSyncSymlink(path string) (syncFileSnapshot, error) {
	link, err := os.Readlink(path)
	if err != nil {
		return syncFileSnapshot{}, fmt.Errorf("read managed sync symlink %q: %w", path, err)
	}
	target, err := resolveSyncSymlinkTarget(path)
	if err != nil {
		return syncFileSnapshot{}, fmt.Errorf("resolve managed sync symlink target for %q: %w", path, err)
	}
	snapshot := syncFileSnapshot{exists: true, symlink: true, linkTarget: link, targetPath: target}
	info, err := os.Stat(target)
	if isNotExist(err) {
		return snapshot, nil
	}
	if err != nil {
		return syncFileSnapshot{}, fmt.Errorf("snapshot managed sync symlink target %q: %w", target, err)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		return syncFileSnapshot{}, fmt.Errorf("snapshot managed sync symlink target %q: %w", target, err)
	}
	snapshot.data = data
	snapshot.mode = info.Mode().Perm()
	snapshot.targetExists = true
	return snapshot, nil
}

// resolveSyncSymlinkTarget follows a symlink chain to its final path.
func resolveSyncSymlinkTarget(path string) (string, error) {
	seen := map[string]bool{}
	current := path
	for {
		if seen[current] {
			return "", fmt.Errorf("symlink cycle at %q", current)
		}
		seen[current] = true
		link, err := os.Readlink(current)
		if err != nil {
			return "", err
		}
		if !filepath.IsAbs(link) {
			link = filepath.Join(filepath.Dir(current), link)
		}
		info, err := os.Lstat(link)
		if isNotExist(err) {
			return link, nil
		}
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink == 0 {
			return link, nil
		}
		current = link
	}
}

// restoreSyncFiles puts every path back as recorded, collecting all errors.
func restoreSyncFiles(snapshots map[string]syncFileSnapshot) error {
	paths := make([]string, 0, len(snapshots))
	for path := range snapshots {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	var errs []error
	for _, path := range paths {
		if err := restoreSyncFile(path, snapshots[path]); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func restoreSyncFile(path string, snapshot syncFileSnapshot) error {
	switch {
	case !snapshot.exists:
		if err := os.Remove(path); err != nil && !isNotExist(err) {
			return fmt.Errorf("remove newly created sync file %q: %w", path, err)
		}
		return nil
	case snapshot.symlink:
		return restoreSyncSymlink(path, snapshot)
	default:
		if _, err := writeSyncFileAtomic(path, snapshot.data, restoreWriteMode(snapshot.mode)); err != nil {
			return fmt.Errorf("restore sync file %q: %w", path, err)
		}
		if err := os.Chmod(path, snapshot.mode); err != nil {
			return fmt.Errorf("restore sync file mode %q: %w", path, err)
		}
		return nil
	}
}

func restoreSyncSymlink(path string, snapshot syncFileSnapshot) error {
	var errs []error
	if snapshot.targetExists {
		if _, err := writeSyncFileAtomic(snapshot.targetPath, snapshot.data, restoreWriteMode(snapshot.mode)); err != nil {
			errs = append(errs, fmt.Errorf("restore sync symlink target %q: %w", snapshot.targetPath, err))
		} else if err := os.Chmod(snapshot.targetPath, snapshot.mode); err != nil {
			errs = append(errs, fmt.Errorf("restore sync symlink target mode %q: %w", snapshot.targetPath, err))
		}
	} else if err := os.Remove(snapshot.targetPath); err != nil && !isNotExist(err) {
		errs = append(errs, fmt.Errorf("remove newly created sync symlink target %q: %w", snapshot.targetPath, err))
	}
	if current, err := os.Readlink(path); err == nil && current == snapshot.linkTarget {
		return errors.Join(errs...)
	}
	if err := os.Remove(path); err != nil && !isNotExist(err) {
		errs = append(errs, fmt.Errorf("replace managed sync symlink %q: %w", path, err))
		return errors.Join(errs...)
	}
	if err := os.Symlink(snapshot.linkTarget, path); err != nil {
		errs = append(errs, fmt.Errorf("restore managed sync symlink %q: %w", path, err))
	}
	return errors.Join(errs...)
}

// restoreWriteMode never widens a file whose recorded mode has no bits.
func restoreWriteMode(mode os.FileMode) os.FileMode {
	if mode.Perm() == 0 {
		return 0o600
	}
	return mode
}

// changedSyncFiles returns the candidates whose content differs from the
// snapshot, that are new, or that are gone.
func changedSyncFiles(candidates []string, before map[string]syncFileSnapshot) ([]string, error) {
	var changed []string
	for _, path := range dedupPaths(candidates) {
		differs, err := syncFileChanged(path, before[path])
		if err != nil {
			return nil, err
		}
		if differs {
			changed = append(changed, path)
		}
	}
	return changed, nil
}

func syncFileChanged(path string, snapshot syncFileSnapshot) (bool, error) {
	data, err := os.ReadFile(path)
	if isNotExist(err) {
		return snapshot.exists, nil
	}
	if err != nil {
		return false, fmt.Errorf("compare managed sync file %q: %w", path, err)
	}
	if !snapshot.exists || (snapshot.symlink && !snapshot.targetExists) {
		return true, nil
	}
	return !bytes.Equal(data, snapshot.data), nil
}

// ─── Verification ───────────────────────────────────────────────────────────

// runPostSyncVerificationWithState checks that every synced file exists.
func runPostSyncVerificationWithState(homeDir, workspaceDir string, scope InstallScope, selection model.Selection, _ *runtimeState) verify.Report {
	adapters := resolveAdapters(selection.Agents)
	var paths []string
	for _, component := range selection.Components {
		if component == model.ComponentSDD {
			continue
		}
		scoped := adapters
		if scope == ScopeWorkspace {
			scoped = workspaceScopedAdapters(component, adapters)
		}
		paths = append(paths, syncComponentPathsWithWorkspaceScoped(homeDir, workspaceDir, scope, selection, scoped, component)...)
	}
	var checks []verify.Check
	for _, path := range dedupPaths(paths) {
		if scope == ScopeWorkspace && pathUnderHomeOnly(path, homeDir, workspaceDir) {
			continue
		}
		checks = append(checks, syncFileCheck(path))
	}
	return verify.BuildReport(verify.RunChecks(context.Background(), checks))
}

func syncFileCheck(path string) verify.Check {
	return verify.Check{
		ID:          "verify:sync:file:" + path,
		Description: "synced file exists",
		Run: func(context.Context) error {
			_, err := os.Stat(path)
			return err
		},
	}
}

// withFailedSyncVerificationNote points a failed report at `lsh sync`.
func withFailedSyncVerificationNote(report verify.Report) verify.Report {
	if !report.Ready && report.FinalNote == verify.VerificationIssuesMessage {
		report.FinalNote = verify.VerificationIssuesMessageForCommand("lsh sync")
	}
	return report
}

// ─── Report ─────────────────────────────────────────────────────────────────

// RenderSyncReport renders a sync result, without a final newline.
func RenderSyncReport(result SyncResult) string {
	var b strings.Builder
	switch {
	case result.NoOp:
		renderNoOpSyncReport(&b, result)
	case result.DryRun:
		renderDryRunSyncReport(&b, result)
	default:
		renderExecutedSyncReport(&b, result)
	}
	return strings.TrimRight(b.String(), "\n")
}

func renderNoOpSyncReport(b *strings.Builder, result SyncResult) {
	writeLine(b, "lsh sync — no managed sync actions needed")
	if len(result.Agents) == 0 {
		writeLine(b, "No agents were discovered or specified. Nothing to sync.")
	} else {
		writeLine(b, "Agents: "+joinAgentIDs(result.Agents))
		if len(result.ManualActions) == 0 {
			writeLine(b, "All managed assets are already up to date. No files changed.")
		} else {
			writeLine(b, "No managed files changed; review the manual actions below.")
		}
	}
	renderSkippedAgents(b, result.SkippedAgents)
	renderSyncWarnings(b, result)
	renderManualActions(b, result.ManualActions)
}

func renderDryRunSyncReport(b *strings.Builder, result SyncResult) {
	writeLine(b, "lsh sync — dry-run")
	writeLine(b, "Agents: "+joinAgentIDs(result.Agents))
	if len(result.Selection.Components) > 0 {
		writeLine(b, "Managed components: "+joinComponents(result.Selection.Components))
	}
	writeLine(b, fmt.Sprintf("Prepare steps: %d", len(result.Plan.Prepare)))
	writeLine(b, fmt.Sprintf("Apply steps: %d", len(result.Plan.Apply)))
	renderRetiredCleanup(b, result.Plan)
	for _, stop := range result.DryRunStops {
		writeLine(b, "Would stop: "+stop)
	}
	renderSyncWarnings(b, result)
}

func renderExecutedSyncReport(b *strings.Builder, result SyncResult) {
	writeLine(b, "lsh sync — managed sync executed")
	writeLine(b, "Agents synced: "+joinAgentIDs(result.Agents))
	renderSkippedAgents(b, result.SkippedAgents)
	if len(result.Selection.Components) > 0 {
		writeLine(b, "Managed components synced: "+joinComponents(result.Selection.Components))
	}
	writeLine(b, fmt.Sprintf("Sync actions executed: %d files changed", result.FilesChanged))
	for _, path := range result.ChangedFiles {
		writeLine(b, "  - "+path)
	}
	if !result.Verify.Ready {
		writeLine(b, "")
		writeLine(b, "Post-sync verification:")
		b.WriteString(verify.RenderReport(result.Verify))
	}
	renderSyncWarnings(b, result)
	renderManualActions(b, result.ManualActions)
}

func renderSkippedAgents(b *strings.Builder, skipped []SyncSkippedAgent) {
	if len(skipped) == 0 {
		return
	}
	names := make([]string, 0, len(skipped))
	for _, agent := range skipped {
		name := string(agent.Agent)
		if agent.Part != "" {
			name += " (" + agent.Part + ")"
		}
		names = append(names, name)
	}
	writeLine(b, "Agents skipped: "+strings.Join(names, ", "))
	for _, agent := range skipped {
		writeLine(b, "- "+agent.Action())
	}
}

func renderSyncWarnings(b *strings.Builder, result SyncResult) {
	for _, warning := range result.Warnings {
		writeLine(b, "WARNING: "+warning)
	}
	for _, check := range result.Verify.Checks {
		if check.Status == verify.CheckStatusWarning {
			writeLine(b, "WARNING: "+check.Error)
		}
	}
}

func renderManualActions(b *strings.Builder, actions []string) {
	if len(actions) == 0 {
		return
	}
	writeLine(b, "Manual actions required:")
	for _, action := range actions {
		writeLine(b, "- "+action)
	}
}

func joinComponents(components []model.ComponentID) string {
	names := make([]string, 0, len(components))
	for _, component := range components {
		names = append(names, string(component))
	}
	return strings.Join(names, ", ")
}

func writeLine(b *strings.Builder, line string) {
	b.WriteString(line)
	b.WriteString("\n")
}
