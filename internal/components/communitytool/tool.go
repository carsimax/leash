// Package communitytool connects third-party "community tools" to the
// supported agents. CodeGraph is the only tool: the package reports its
// status, installs it through an injected command runner with a file-level
// rollback, and delivers the lsh guidance that tells agents how to use it.
package communitytool

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/catalog"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

// Availability says whether the tool's CLI can be found.
type Availability string

const (
	AvailabilityAvailable Availability = "available"
	AvailabilityMissing   Availability = "missing"
)

// AgentStatusKind summarizes how one agent relates to the tool.
type AgentStatusKind string

const (
	AgentStatusUnavailable AgentStatusKind = "unavailable"
	AgentStatusConfigured  AgentStatusKind = "configured"
	AgentStatusMissing     AgentStatusKind = "missing"
	AgentStatusPending     AgentStatusKind = "pending"
)

// Definition describes a community tool.
type Definition struct {
	ID          model.CommunityToolID
	Name        string
	PackageName string
	CommandName string
	RepoURL     string
	Description string
}

// Result is what an install attempt did and found.
type Result struct {
	Tool          model.CommunityToolID
	CommandsRun   []string
	ManualActions []string
	StatusBefore  *Status
	StatusAfter   *Status
}

// Status is the detected state of a tool on this machine.
type Status struct {
	Tool      model.CommunityToolID
	CLI       Availability
	CLIPath   string
	Agents    []AgentStatus
	FollowUps []string
}

// AgentStatus is the detected state of the tool for one agent.
type AgentStatus struct {
	Agent      model.AgentID
	Name       string
	Status     AgentStatusKind
	Detected   bool
	Configured bool
	Path       string
	Reason     string
}

// Detector finds an executable by name.
type Detector interface {
	LookPath(name string) (string, error)
}

// DetectorFunc adapts a function to Detector.
type DetectorFunc func(name string) (string, error)

// LookPath calls fn.
func (fn DetectorFunc) LookPath(name string) (string, error) { return fn(name) }

// Runner runs an external command.
type Runner interface {
	Run(name string, args ...string) error
}

// RunnerFunc adapts a function to Runner.
type RunnerFunc func(name string, args ...string) error

// Run calls fn.
func (fn RunnerFunc) Run(name string, args ...string) error { return fn(name, args...) }

// InstallOptions parameterizes InstallWithOptions.
type InstallOptions struct {
	HomeDir string
	// ForceCommunityTools reinstalls the package even when everything is
	// already in place.
	ForceCommunityTools bool
}

const (
	codeGraphPackage = "@colbymchenry/codegraph@latest"
	codeGraphCommand = "codegraph"

	codeGraphFollowUp = "CodeGraph markers can vary by upstream version; detection currently checks conservative MCP entries and instruction markers containing codegraph."

	reasonAgentAbsent    = "agent config directory was not detected"
	reasonNoGuidance     = "detected agent but no CodeGraph guidance marker was found in the system prompt file"
	reasonNoWiring       = "found CodeGraph guidance but no effective MCP/tool wiring"
	reasonGuidanceWiring = "found CodeGraph guidance and MCP/tool wiring"
	reasonToolWiring     = "found CodeGraph tool wiring marker"
	reasonNoMarker       = "detected agent but no CodeGraph MCP or instruction marker was found"

	actionNoChange        = "CodeGraph is already available and configured for all detected supported agents. No changes were needed."
	actionGuidanceUpdated = "CodeGraph is already available and MCP-configured. Agent guidance was updated so enabled agents lazily initialize project indexes when needed."
	actionInstalled       = "CodeGraph CLI was installed and supported agents were connected. Project indexes will be created automatically when an enabled agent opens inside a project."
)

// Seams the tests replace so that no real package manager is consulted.
var (
	// codeGraphPackageLookPath is how the installer looks for npm and pnpm.
	codeGraphPackageLookPath = exec.LookPath

	// codeGraphPnpmGlobalBin returns pnpm's global binary directory.
	codeGraphPnpmGlobalBin = func() (string, error) {
		cmd := exec.Command("pnpm", "bin", "-g")
		system.EnsureCommandDir(cmd)
		output, err := cmd.CombinedOutput()
		text := strings.TrimSpace(string(output))
		if err != nil {
			if text == "" {
				text = err.Error()
			}
			return "", fmt.Errorf("pnpm global binary directory is not usable: %s", text)
		}
		return text, nil
	}

	// codeGraphCLIUsable is an extra gate on the path the detector returns.
	codeGraphCLIUsable = func(string) bool { return true }
)

var definitions = []Definition{{
	ID:          model.CommunityToolCodeGraph,
	Name:        "CodeGraph",
	PackageName: codeGraphPackage,
	CommandName: codeGraphCommand,
	RepoURL:     "https://github.com/colbymchenry/codegraph",
	Description: "Code graph indexing and MCP wiring for supported coding agents",
}}

// DefinitionFor returns the definition of a known tool.
func DefinitionFor(id model.CommunityToolID) (Definition, bool) {
	for _, definition := range definitions {
		if definition.ID == id {
			return definition, true
		}
	}
	return Definition{}, false
}

// --- command lists ---

func packageInstallCommand(manager string) []string {
	if manager == "pnpm" {
		return []string{"pnpm", "add", "-g", codeGraphPackage}
	}
	return []string{"npm", "install", "-g", codeGraphPackage}
}

func wiringCommand(targets []string) []string {
	if len(targets) == 0 {
		return []string{codeGraphCommand, "install", "--yes"}
	}
	return []string{codeGraphCommand, "install", "--target", strings.Join(targets, ","), "--location", "global", "--yes"}
}

// CodeGraphCommands returns the npm package install followed by the wiring
// command that lets CodeGraph pick the agents itself.
func CodeGraphCommands() [][]string {
	return [][]string{packageInstallCommand("npm"), wiringCommand(nil)}
}

// CodeGraphCommandsForDetector is CodeGraphCommandsForDetectorAndTargets
// without targets.
func CodeGraphCommandsForDetector(detector Detector) ([][]string, error) {
	return CodeGraphCommandsForDetectorAndTargets(detector, nil)
}

// CodeGraphCommandsForDetectorAndTargets returns the package install for the
// package manager the detector finds (npm first, then pnpm) and the wiring
// command for targets.
func CodeGraphCommandsForDetectorAndTargets(detector Detector, targets []string) ([][]string, error) {
	manager, err := packageManager(orPathDetector(detector))
	if err != nil {
		return nil, err
	}
	return [][]string{packageInstallCommand(manager), wiringCommand(targets)}, nil
}

func packageManager(detector Detector) (string, error) {
	if _, err := detector.LookPath("npm"); err == nil {
		return "npm", nil
	}
	if _, err := detector.LookPath("pnpm"); err != nil {
		return "", errors.New("CodeGraph installation requires either `npm` or `pnpm` in PATH")
	}
	dir, err := codeGraphPnpmGlobalBin()
	if err != nil {
		return "", fmt.Errorf("CodeGraph installation found pnpm, but pnpm global installs are not ready. Run `pnpm setup`, restart your shell, then rerun lsh: %w", err)
	}
	if dir == "" {
		return "", errors.New("CodeGraph installation found pnpm, but `pnpm bin -g` returned an empty global binary directory. Run `pnpm setup`, restart your shell, then rerun lsh")
	}
	return "pnpm", nil
}

func orPathDetector(detector Detector) Detector {
	if detector == nil {
		return DetectorFunc(exec.LookPath)
	}
	return detector
}

// --- status ---

// DetectStatus reports whether the tool's CLI is present and how each
// supported agent is set up for it. Nothing is executed.
func DetectStatus(id model.CommunityToolID, homeDir string, detector Detector) Status {
	if id != model.CommunityToolCodeGraph {
		return Status{
			Tool:      id,
			CLI:       AvailabilityMissing,
			FollowUps: []string{fmt.Sprintf("status detection for %q is not implemented", id)},
		}
	}
	status := Status{Tool: id, CLI: AvailabilityMissing, FollowUps: []string{codeGraphFollowUp}}
	path, err := orPathDetector(detector).LookPath(codeGraphCommand)
	if err == nil && strings.TrimSpace(path) != "" && codeGraphCLIUsable(path) {
		status.CLI = AvailabilityAvailable
		status.CLIPath = path
	}
	status.Agents = detectAgents(homeDir)
	return status
}

func detectAgents(homeDir string) []AgentStatus {
	reg, err := agents.NewDefaultRegistry()
	if err != nil {
		return nil
	}
	selected := map[model.AgentID]bool{}
	for _, agent := range selectedCompatibleAgents(reg, homeDir) {
		selected[agent.Agent()] = true
	}
	var statuses []AgentStatus
	for _, id := range reg.SupportedAgents() {
		status := AgentStatus{Agent: id, Name: agentName(id), Status: AgentStatusUnavailable, Reason: reasonAgentAbsent}
		if adapter, ok := reg.Get(id); ok && selected[id] {
			status = detectedAgentStatus(status, homeDir, adapter)
		}
		statuses = append(statuses, status)
	}
	return statuses
}

// detectedAgentStatus fills in the status of an agent that is selected.
func detectedAgentStatus(status AgentStatus, homeDir string, adapter agents.Adapter) AgentStatus {
	status.Detected = true
	status.Status = AgentStatusMissing
	wiringPath, wired := hasCodeGraphToolWiring(homeDir, adapter)

	if !adapter.SupportsSystemPrompt() {
		if wired {
			status.Status, status.Configured = AgentStatusConfigured, true
			status.Path, status.Reason = wiringPath, reasonToolWiring
			return status
		}
		status.Path, status.Reason = adapter.GlobalConfigDir(homeDir), reasonNoMarker
		return status
	}

	status.Path = adapter.SystemPromptFile(homeDir)
	switch {
	case !hasCodeGraphGuidance(homeDir, adapter):
		status.Reason = reasonNoGuidance
	case !wired:
		status.Reason = reasonNoWiring
	default:
		status.Status, status.Configured = AgentStatusConfigured, true
		status.Path, status.Reason = wiringPath, reasonGuidanceWiring
	}
	return status
}

func agentName(id model.AgentID) string {
	for _, agent := range catalog.AllAgents() {
		if agent.ID == id {
			return agent.Name
		}
	}
	return string(id)
}

// CodeGraphReconcileSatisfied reports whether nothing is left to install:
// the CLI is available and no detected agent lacks configuration.
func (s Status) CodeGraphReconcileSatisfied() bool {
	if s.Tool != model.CommunityToolCodeGraph || s.CLI != AvailabilityAvailable {
		return false
	}
	return len(unconfiguredAgents(s)) == 0
}

func unconfiguredAgents(status Status) []AgentStatus {
	var pending []AgentStatus
	for _, agent := range status.Agents {
		if agent.Detected && !agent.Configured {
			pending = append(pending, agent)
		}
	}
	return pending
}

// HasConfiguredCodeGraph reports whether the CLI is available and at least
// one selected agent is wired to it, with or without guidance.
func HasConfiguredCodeGraph(homeDir string, detector Detector) bool {
	status := DetectStatus(model.CommunityToolCodeGraph, homeDir, detector)
	if status.CLI != AvailabilityAvailable {
		return false
	}
	for _, agent := range status.Agents {
		if agent.Detected && agent.Configured {
			return true
		}
	}
	reg, err := agents.NewDefaultRegistry()
	if err != nil {
		return false
	}
	for _, adapter := range selectedCompatibleAgents(reg, homeDir) {
		if _, wired := hasCodeGraphToolWiring(homeDir, adapter); wired {
			return true
		}
	}
	return false
}

// --- install ---

// Install installs the tool for the current user's home directory.
func Install(id model.CommunityToolID, workspaceDir string, runner Runner) (Result, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		home = os.Getenv("HOME")
	}
	return InstallWithOptions(id, workspaceDir, InstallOptions{HomeDir: home}, runner, DetectorFunc(exec.LookPath))
}

// InstallWithHome installs the tool for homeDir.
func InstallWithHome(id model.CommunityToolID, workspaceDir string, homeDir string, runner Runner, detector Detector) (Result, error) {
	return InstallWithOptions(id, workspaceDir, InstallOptions{HomeDir: homeDir}, runner, detector)
}

// InstallWithOptions installs or upgrades the CodeGraph CLI, lets it wire
// itself into the selected agents and delivers the guidance. When a step
// fails after a command ran, the files the tool may have touched are put
// back. The workspace directory is not used.
func InstallWithOptions(id model.CommunityToolID, _ string, options InstallOptions, runner Runner, detector Detector) (Result, error) {
	if runner == nil {
		return Result{}, errors.New("community tool runner is not configured")
	}
	if _, ok := DefinitionFor(id); !ok {
		return Result{}, fmt.Errorf("unknown community tool %q", id)
	}
	if id != model.CommunityToolCodeGraph {
		return Result{}, fmt.Errorf("community tool %q is not supported", id)
	}
	run := &installRun{id: id, home: options.HomeDir, runner: runner, detector: detector}
	err := run.install(options.ForceCommunityTools)
	return run.result, err
}

// installRun carries one install attempt.
type installRun struct {
	id        model.CommunityToolID
	home      string
	runner    Runner
	detector  Detector
	result    Result
	snapshots []codeGraphSnapshot
	// gapHint tells the user how to close the version gap; it is reported
	// only when the attempt fails.
	gapHint string
}

func (r *installRun) detect() *Status {
	status := DetectStatus(r.id, r.home, r.detector)
	return &status
}

func (r *installRun) install(force bool) error {
	before := r.detect()
	r.result.Tool = r.id
	r.result.StatusBefore = before

	cliPresent := before.CLI == AvailabilityAvailable
	installedVersion, stale := "", false
	if cliPresent && strings.TrimSpace(before.CLIPath) != "" {
		if version, ok := codeGraphInstalledVersion(before.CLIPath); ok && codeGraphVersionLess(version, codeGraphUpstreamVersion) {
			installedVersion, stale = version, true
		}
	}

	snapshots, err := snapshotCodeGraphPaths(CodeGraphManagedPaths(r.home))
	if err != nil {
		return err
	}
	r.snapshots = snapshots

	if !stale && !force && (before.CodeGraphReconcileSatisfied() || r.onlyGuidanceMissing(*before)) {
		return r.refreshGuidanceOnly()
	}

	targets := codeGraphTargets(r.home)
	droppedTargets := stale && len(targets) > 0
	if droppedTargets {
		// An older binary may reject target names it does not know.
		targets = nil
		r.gapHint = fmt.Sprintf("CodeGraph %s is older than the %s target contract lsh is written against, so agent targets were left to CodeGraph's own detection. Run `npm install -g %s` (or `pnpm add -g %s`) and rerun lsh to get explicit target selection.",
			installedVersion, codeGraphUpstreamVersion, codeGraphPackage, codeGraphPackage)
	}

	commands, err := planCommands(!cliPresent || stale || force, stale, targets)
	if err != nil {
		r.reportGapHint()
		return err
	}
	if err := r.runCommands(commands, !cliPresent); err != nil {
		return r.rollback(err)
	}
	if _, err := InjectCodeGraphGuidanceIfSelected(r.home, []model.CommunityToolID{r.id}); err != nil {
		return r.rollback(err)
	}
	r.result.StatusAfter = r.detect()
	if err := validateCodeGraphInstallStatus(*r.result.StatusAfter); err != nil {
		return r.rollback(err)
	}

	if droppedTargets {
		r.result.ManualActions = append(r.result.ManualActions, fmt.Sprintf("CodeGraph was upgraded from %s, which is older than the %s target contract lsh is written against, so agent targets were left to CodeGraph's own detection on this run; rerun lsh to restore explicit target selection.",
			installedVersion, codeGraphUpstreamVersion))
	}
	r.result.ManualActions = append(r.result.ManualActions, actionInstalled)
	return nil
}

// onlyGuidanceMissing reports whether every detected agent that is not
// configured is already wired, so that writing the guidance is enough.
func (r *installRun) onlyGuidanceMissing(status Status) bool {
	pending := unconfiguredAgents(status)
	if status.CLI != AvailabilityAvailable || len(pending) == 0 {
		return false
	}
	reg, err := agents.NewDefaultRegistry()
	if err != nil {
		return false
	}
	for _, agent := range pending {
		adapter, ok := reg.Get(agent.Agent)
		if !ok {
			return false
		}
		if _, wired := hasCodeGraphToolWiring(r.home, adapter); !wired {
			return false
		}
	}
	return true
}

// refreshGuidanceOnly is the route that runs no command.
func (r *installRun) refreshGuidanceOnly() error {
	guidance, err := InjectCodeGraphGuidanceIfSelected(r.home, []model.CommunityToolID{r.id})
	if err != nil {
		return err
	}
	r.result.StatusAfter = r.detect()
	if err := validateCodeGraphInstallStatus(*r.result.StatusAfter); err != nil {
		return err
	}
	action := actionNoChange
	if guidance.Changed {
		action = actionGuidanceUpdated
	}
	r.result.ManualActions = append(r.result.ManualActions, action)
	return nil
}

// planCommands returns the commands to run. A stale CLI is always followed
// by the blind wiring command; otherwise wiring runs only for known targets.
func planCommands(installPackage, stale bool, targets []string) ([][]string, error) {
	wire := stale || len(targets) > 0
	if !installPackage {
		if !wire {
			return nil, nil
		}
		return [][]string{wiringCommand(targets)}, nil
	}
	commands, err := CodeGraphCommandsForDetectorAndTargets(DetectorFunc(func(name string) (string, error) {
		return codeGraphPackageLookPath(name)
	}), targets)
	if err != nil {
		return nil, err
	}
	if !wire {
		commands = commands[:1]
	}
	return commands, nil
}

// runCommands runs the plan in order. When the CLI was missing, the first
// command must leave it available.
func (r *installRun) runCommands(commands [][]string, cliWasMissing bool) error {
	for i, command := range commands {
		text := strings.Join(command, " ")
		r.result.CommandsRun = append(r.result.CommandsRun, text)
		if err := r.runner.Run(command[0], command[1:]...); err != nil {
			return fmt.Errorf("run %q: %w", text, err)
		}
		if i == 0 && cliWasMissing {
			r.result.StatusAfter = r.detect()
			if r.result.StatusAfter.CLI != AvailabilityAvailable {
				return errors.New("CodeGraph package installation did not leave a runnable codegraph CLI available")
			}
		}
	}
	return nil
}

func (r *installRun) reportGapHint() {
	if r.gapHint != "" {
		r.result.ManualActions = append(r.result.ManualActions, r.gapHint)
	}
}

// rollback restores the snapshotted files and returns cause, extended with
// the restore failure when there is one.
func (r *installRun) rollback(cause error) error {
	r.reportGapHint()
	if err := restoreCodeGraphPaths(r.snapshots); err != nil {
		return fmt.Errorf("%w; rollback CodeGraph configuration: %v", cause, err)
	}
	return cause
}

// codeGraphTargets returns the target names of the selected compatible
// agents, sorted and without duplicates.
func codeGraphTargets(homeDir string) []string {
	reg, err := agents.NewDefaultRegistry()
	if err != nil {
		return nil
	}
	var targets []string
	for _, adapter := range selectedCompatibleAgents(reg, homeDir) {
		target := codeGraphCompatibilityTable[adapter.Agent()].Target
		if target != "" && !slices.Contains(targets, target) {
			targets = append(targets, target)
		}
	}
	slices.Sort(targets)
	return targets
}

// validateCodeGraphInstallStatus is the post-condition of an install: the
// CLI is available and every detected agent is configured.
func validateCodeGraphInstallStatus(status Status) error {
	if status.Tool != model.CommunityToolCodeGraph {
		return nil
	}
	if status.CLI != AvailabilityAvailable {
		return errors.New("CodeGraph install did not leave the codegraph CLI available")
	}
	var names []string
	for _, agent := range unconfiguredAgents(status) {
		names = append(names, agent.Name)
	}
	if len(names) > 0 {
		return fmt.Errorf("CodeGraph install did not configure detected supported agents: %s", strings.Join(names, ", "))
	}
	return nil
}
