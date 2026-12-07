package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/communitytool"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/engram"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/permissions"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/persona"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/reviewassets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/skills"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/pipeline"
	"github.com/gentleman-programming/gentle-ai/v5/internal/planner"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
	"github.com/gentleman-programming/gentle-ai/v5/internal/verify"
)

// AppVersion is the running lsh version; internal/app sets it before any
// command runs.
var AppVersion = "dev"

// Seams over the process and the outside world. Tests replace them; only
// these defaults touch real programs, the network or the environment.
var (
	osUserHomeDir = os.UserHomeDir
	cmdLookPath   = exec.LookPath
	osStat        = os.Stat
	osSetenv      = os.Setenv

	runCommand          = executeCommand
	streamCommandOutput = true
	goEnv               = defaultGoEnv
	addUserPath         = system.AddToUserPath

	engramDownloadFn = func(profile system.PlatformProfile) (string, error) {
		return engram.DownloadLatestBinary(profile, false)
	}
	verifyEngramVersion            = engram.VerifyVersion
	verifyEngramVersionCommand     = engram.VerifyVersionCommand
	probeEngramProtocolFlag        = engram.ProbeProtocolFlag
	probeEngramProtocolFlagCommand = engram.ProbeProtocolFlagCommand

	installCommunityTool            = communitytool.Install
	installCommunityToolWithHome    = communitytool.InstallWithHome
	installCommunityToolWithOptions = communitytool.InstallWithOptions

	injectInstallPersona          = persona.Inject
	injectInstallPersonaWorkspace = persona.InjectWorkspace
	injectSyncPersona             = persona.InjectForSync
	injectSyncPersonaWorkspace    = persona.InjectForSyncWorkspace

	deriveManagedAssetWriter = managedAssetDigest

	routingReviewContract agentguidance.ReviewContractSource = reviewassets.ReviewContractFor

	installStagePlan    = func(runtime *installRuntime) pipeline.StagePlan { return runtime.stagePlan() }
	tuiInstallStagePlan = func(runtime *installRuntime) pipeline.StagePlan { return runtime.stagePlan() }
)

const globalScopeWarning = "WARNING: installing with --scope=global (default). Agent config files (system prompts, skills/, agents/, etc.)\n" +
	"will be written to each selected agent's global config directory and will affect ALL workspaces for those agents on this machine.\n" +
	"To install only into the current workspace, rerun with --scope=workspace.\n\n"

// InstallResult is what `lsh install` planned, ran and verified.
type InstallResult struct {
	Selection     model.Selection
	Resolved      planner.ResolvedPlan
	Review        planner.ReviewPayload
	Plan          pipeline.StagePlan
	Execution     pipeline.ExecutionResult
	Verify        verify.Report
	Dependencies  system.DependencyReport
	ManualActions []string
	Warnings      []string
	DryRun        bool
}

// PreparedInstall is a validated install request; RunPreparedInstall runs
// exactly what was validated.
type PreparedInstall struct {
	flags    InstallFlags
	input    InstallInput
	resolved planner.ResolvedPlan
}

// PrepareInstall parses, normalizes, resolves and validates an install
// request. It reads and writes nothing.
func PrepareInstall(args []string, detection system.DetectionResult) (PreparedInstall, error) {
	flags, err := ParseInstallFlags(args)
	if err != nil {
		return PreparedInstall{}, err
	}
	input, err := NormalizeInstallFlags(flags, detection)
	if err != nil {
		return PreparedInstall{}, err
	}
	resolved, err := planner.NewResolver(planner.MVPGraph()).Resolve(input.Selection)
	if err != nil {
		return PreparedInstall{}, err
	}
	if err := validateInstallModifierConsumers(flags, input.Selection, resolved.OrderedComponents); err != nil {
		return PreparedInstall{}, err
	}
	return PreparedInstall{flags: flags, input: input, resolved: resolved}, nil
}

// ResolveInstallProfile returns the detected platform profile, or a
// supported macOS profile when detection reported none.
func ResolveInstallProfile(detection system.DetectionResult) system.PlatformProfile {
	profile := detection.System.Profile
	if profile.OS == "" {
		return system.PlatformProfile{OS: "darwin", Supported: true}
	}
	return profile
}

// RunPreparedInstall previews or performs a prepared install.
func RunPreparedInstall(prepared PreparedInstall, detection system.DetectionResult) (InstallResult, error) {
	input := prepared.input
	selection := input.Selection
	resolved := prepared.resolved
	profile := ResolveInstallProfile(detection)
	resolved.PlatformDecision = planner.PlatformDecisionFromProfile(profile)

	homeDir, err := osUserHomeDir()
	if err != nil {
		return InstallResult{}, fmt.Errorf("resolve user home directory: %w", err)
	}
	persisted, err := readPersistedInstallState(homeDir)
	if err != nil {
		return InstallResult{}, fmt.Errorf("persist install state preflight: %w", err)
	}
	global := input.Scope == ScopeGlobal
	cleanupGGA := global && retiredGGAListed(persisted)
	cleanupContext7 := global && retiredContext7Listed(persisted)

	result := InstallResult{
		Selection:    selection,
		Resolved:     resolved,
		Review:       planner.BuildReviewPayload(selection, resolved),
		Plan:         buildStagePlan(selection, resolved),
		Dependencies: detection.Dependencies,
		DryRun:       input.DryRun,
	}
	if input.DryRun {
		if cleanupGGA {
			result.Plan.Apply = append(result.Plan.Apply, retiredGGACleanupStep{homeDir: homeDir})
		}
		if cleanupContext7 {
			result.Plan.Apply = append(result.Plan.Apply, retiredContext7CleanupStep{homeDir: homeDir})
		}
		return result, nil
	}

	if err := validateCallerEngramRuns(resolved.OrderedComponents); err != nil {
		return result, err
	}
	if global {
		fmt.Fprint(os.Stderr, globalScopeWarning)
	}

	runtime, err := newInstallRuntime(homeDir, input.Scope, input.Channel, selection, resolved, profile)
	if err != nil {
		return result, err
	}
	defer runtime.state.cleanupCompatibilityTransaction()
	defer runtime.state.cleanupRollbackSnapshot()
	runtime.forceCommunityTools = prepared.flags.ForceCommunityTools
	runtime.cleanupRetiredGGA = cleanupGGA
	runtime.cleanupRetiredContext7 = cleanupContext7
	runtime.claudeOrchestratorModules = input.ClaudeOrchestratorModules

	warnMissingDependencies(detection.Dependencies)

	result.Plan = installStagePlan(runtime)
	orchestrator := pipeline.NewOrchestrator(pipeline.DefaultRollbackPolicy())
	result.Execution = orchestrator.Execute(result.Plan)
	if result.Execution.Err != nil {
		return result, fmt.Errorf("execute install pipeline: %w", result.Execution.Err)
	}
	result.ManualActions = append(result.ManualActions, runtime.state.nativeReviewActions...)
	result.Warnings = append(result.Warnings, runtime.state.warnings...)

	report := runPostApplyVerification(postApplyVerificationInput{
		HomeDir:      homeDir,
		WorkspaceDir: runtime.workspaceDir,
		Scope:        input.Scope,
		Selection:    selection,
		Resolved:     resolved,
		State:        runtime.state,
	})
	result.Verify = withPostInstallNotes(report, resolved)
	var verificationErr error
	if !result.Verify.Ready {
		verificationErr = fmt.Errorf("post-apply verification failed:\n%s", verify.RenderReport(result.Verify))
		if result.Verify.RollbackRequired {
			return result, rollbackPostApplyError(orchestrator, result.Execution, verificationErr)
		}
	}

	writer, err := deriveManagedAssetWriter()
	if err != nil {
		return result, rollbackPostApplyError(orchestrator, result.Execution, fmt.Errorf("derive managed asset writer identity: %w", err))
	}
	newState := installStateFor(selection)
	if err := persistInstallState(homeDir, newState, agentIDsToStrings(selection.Agents), prepared.flags, writer); err != nil {
		return result, rollbackPostApplyError(orchestrator, result.Execution, fmt.Errorf("persist install state: %w", err))
	}
	return result, verificationErr
}

// readPersistedInstallState reads the install state; a missing file is an
// empty state.
func readPersistedInstallState(homeDir string) (state.InstallState, error) {
	persisted, err := state.Read(homeDir)
	if errors.Is(err, fs.ErrNotExist) {
		return state.InstallState{}, nil
	}
	return persisted, err
}

// warnMissingDependencies prints the dependency warning whenever detection
// says not everything is present, even with an empty missing list.
func warnMissingDependencies(deps system.DependencyReport) {
	if deps.AllPresent {
		return
	}
	fmt.Fprintf(os.Stderr, "WARNING: missing dependencies: %s\n\n%s\n", strings.Join(deps.MissingRequired, ", "), system.FormatMissingDepsMessage(deps))
}

// validateCallerEngramRuns proves an Engram supplied through LSH_ENGRAM_BIN
// runs before anything is written, when Engram is in the plan.
func validateCallerEngramRuns(components []model.ComponentID) error {
	bin, ok := engram.CallerBinary()
	if !ok || !containsComponent(components, model.ComponentEngram) {
		return nil
	}
	if err := engram.ValidateCallerBinary(); err != nil {
		return err
	}
	if _, err := verifyEngramVersionCommand(bin); err != nil {
		return fmt.Errorf("%s=%s does not run: %w", system.EngramBinEnv, bin, err)
	}
	return nil
}

// rollbackPostApplyError compensates the applied steps after a failure that
// followed a successful pipeline run, and joins any rollback failure to cause.
func rollbackPostApplyError(orchestrator *pipeline.Orchestrator, execution pipeline.ExecutionResult, cause error) error {
	rollback := orchestrator.Rollback(execution)
	if rollback.Err != nil {
		return errors.Join(cause, rollback.Err)
	}
	return cause
}

// ExecuteTUIInstall runs the install pipeline for the TUI: global scope,
// stable channel, progress events and no verification or state. The caller
// persists the selection, and settles the returned orchestrator with Finish
// or Rollback.
func ExecuteTUIInstall(homeDir string, selection model.Selection, resolved planner.ResolvedPlan, profile system.PlatformProfile, onProgress pipeline.ProgressFunc) (pipeline.ExecutionResult, *pipeline.Orchestrator) {
	runtime, err := newInstallRuntime(homeDir, ScopeGlobal, ChannelStable, selection, resolved, profile)
	if err != nil {
		return pipeline.ExecutionResult{Err: err}, nil
	}
	runtime.progress = onProgress
	if persisted, err := state.Read(homeDir); err == nil {
		runtime.cleanupRetiredGGA = retiredGGAListed(persisted)
		runtime.cleanupRetiredContext7 = retiredContext7Listed(persisted)
	}
	orchestrator := pipeline.NewOrchestrator(
		pipeline.DefaultRollbackPolicy(),
		pipeline.WithFailurePolicy(pipeline.ContinueOnError),
		pipeline.WithProgressFunc(onProgress),
		pipeline.WithTerminalCleanup(func() {
			runtime.state.cleanupRollbackSnapshot()
			runtime.state.cleanupCompatibilityTransaction()
		}),
	)
	result := orchestrator.Execute(tuiInstallStagePlan(runtime))
	result.ManualActions = append(result.ManualActions, runtime.state.nativeReviewActions...)
	return result, orchestrator
}

// componentApplyStep installs one component for every adapter of the run.
type componentApplyStep struct {
	id           string
	component    model.ComponentID
	homeDir      string
	workspaceDir string
	scope        InstallScope
	agents       []model.AgentID
	selection    model.Selection
	profile      system.PlatformProfile
	channel      InstallChannel
	state        *runtimeState
}

func (s componentApplyStep) ID() string { return s.id }

func (s componentApplyStep) Run() error {
	adapters := resolveAdapters(s.agents)
	switch s.component {
	case model.ComponentEngram:
		return s.applyEngram(adapters)
	case model.ComponentPersona:
		return s.applyPersona(adapters)
	case model.ComponentPermission:
		return s.applyPermissions(adapters)
	case model.ComponentSkills:
		return s.applySkills(adapters)
	case model.ComponentSDD:
		return nil
	default:
		return fmt.Errorf("component %q is not supported in install runtime", s.component)
	}
}

func (s componentApplyStep) targetDir(adapter agents.Adapter) string {
	return componentInjectionDirScoped(s.homeDir, s.workspaceDir, s.scope, adapter)
}

func (s componentApplyStep) applyPersona(adapters []agents.Adapter) error {
	inject := injectInstallPersona
	if s.scope == ScopeWorkspace {
		inject = injectInstallPersonaWorkspace
	}
	for _, adapter := range adapters {
		res, err := inject(s.targetDir(adapter), adapter, s.selection.Persona)
		if err != nil {
			return fmt.Errorf("inject persona for %q: %w", adapter.Agent(), err)
		}
		s.state.addWarnings(res.Warnings...)
	}
	return nil
}

func (s componentApplyStep) applyPermissions(adapters []agents.Adapter) error {
	for _, adapter := range adapters {
		res, err := permissions.Inject(s.homeDir, adapter)
		if err != nil {
			return fmt.Errorf("inject permissions for %q: %w", adapter.Agent(), err)
		}
		s.state.addWarnings(res.Warnings...)
	}
	return nil
}

func (s componentApplyStep) applySkills(adapters []agents.Adapter) error {
	skillIDs := selectedSkillIDs(s.selection)
	if len(skillIDs) == 0 {
		return nil
	}
	for _, adapter := range adapters {
		if _, err := skills.Inject(s.targetDir(adapter), adapter, skillIDs); err != nil {
			return fmt.Errorf("inject skills for %q: %w", adapter.Agent(), err)
		}
	}
	return nil
}

// installBetaEngramFromMain builds Engram from its main branch with
// `go install`, puts the Go bin directory on PATH and returns the binary.
func installBetaEngramFromMain() (string, error) {
	if err := runCommand("go", "install", "github.com/Gentleman-Programming/engram/cmd/engram@main"); err != nil {
		return "", err
	}
	binDir, err := goEnvBinDir()
	if err != nil {
		return "", fmt.Errorf("resolve go install bin dir: %w", err)
	}
	if !isInPATH(binDir) {
		if err := osSetenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH")); err != nil {
			return "", err
		}
	}
	return filepath.Join(binDir, "engram"), nil
}

// goEnvBinDir asks the Go toolchain where `go install` puts binaries.
func goEnvBinDir() (string, error) {
	values, err := goEnv("GOBIN", "GOPATH")
	if err != nil {
		return "", err
	}
	if gobin := strings.TrimSpace(values["GOBIN"]); gobin != "" {
		return gobin, nil
	}
	if entries := filepath.SplitList(strings.TrimSpace(values["GOPATH"])); len(entries) > 0 && entries[0] != "" {
		return filepath.Join(entries[0], "bin"), nil
	}
	return "", errors.New("go env returned empty GOBIN and GOPATH")
}

// componentPathDir is the global-scope variant of componentPathDirScoped.
// Nothing calls it (it is frozen in the deadcode baseline).
func componentPathDir(homeDir string, adapter agents.Adapter, component model.ComponentID) string {
	return componentPathDirScoped(homeDir, "", ScopeGlobal, adapter, component)
}

// installStateFor builds the state a successful install records.
func installStateFor(selection model.Selection) state.InstallState {
	next := state.InstallState{
		InstalledAgents:          agentIDsToStrings(selection.Agents),
		InstalledBinaryVersion:   AppVersion,
		CommunityTools:           communityToolIDsToStrings(selection.CommunityTools),
		CommunityToolsConfigured: true,
		ClaudeModelAssignments:   claudeLegacyAssignmentsForState(selection),
		ClaudePhaseAssignments:   claudePhaseAssignmentsToState(selection.ClaudePhaseAssignments),
		Persona:                  string(selection.Persona),
	}
	next.SetSelection(selection)
	return next
}
