package agentguidance

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// RoutingSectionID names the managed section of the single-file delivery that
// holds the routing text.
const RoutingSectionID = "agent-routing"

// ErrInvalidTarget reports a target directory the delivery cannot write into.
var ErrInvalidTarget = errors.New("invalid routing guidance target directory")

// promptFileMode is the mode of a prompt, rule or skill file this package
// creates; an existing file keeps its own.
const promptFileMode fs.FileMode = 0o644

// Result reports what a delivery did. Files lists the paths it concerns; which
// paths that is depends on the delivery.
type Result struct {
	Changed bool
	Files   []string
}

// RoutingOptions selects the delivery and supplies what the renderer cannot
// know by itself.
type RoutingOptions struct {
	ReviewContract         ReviewContractSource
	ClaudeModelAssignments map[string]model.ClaudeModelAlias
	ClaudePhaseAssignments map[string]model.ClaudePhaseAssignment
	// ClaudeGlobalModules delivers rules and skills of their own under the
	// user's Claude config instead of two sections in the prompt file.
	ClaudeGlobalModules bool
}

// InjectRoutingWithOptions delivers the orchestrator prompt of agent under
// targetDir. The prompt is rendered before the target is looked at, so a
// render failure never leaves a partial write.
func InjectRoutingWithOptions(targetDir string, agent model.AgentID, options RoutingOptions) (Result, error) {
	renderer, err := newPromptRenderer(agent, options)
	if err != nil {
		return Result{}, err
	}
	adapter, err := routingAdapter(targetDir, agent)
	if err != nil {
		return Result{}, err
	}
	if !deliversClaudeGlobal(agent, options) {
		promptPath, err := singleFilePromptPath(adapter, targetDir, agent)
		if err != nil {
			return Result{}, err
		}
		return injectPromptSections(promptPath, agent, options)
	}
	if _, err := resolveClaudeModuleLayout(adapter, targetDir); err != nil {
		return Result{}, err
	}
	files, err := buildClaudeGlobalFiles(renderer)
	if err != nil {
		return Result{}, err
	}
	return deliverClaudeGlobal(targetDir, files)
}

// RoutingPathsWithOptions returns every path InjectRoutingWithOptions may
// write for the same arguments. It reads no option but the delivery switch and
// never touches the disk.
func RoutingPathsWithOptions(targetDir string, agent model.AgentID, options RoutingOptions) ([]string, error) {
	adapter, err := routingAdapter(targetDir, agent)
	if err != nil {
		return nil, err
	}
	if !deliversClaudeGlobal(agent, options) {
		promptPath, err := singleFilePromptPath(adapter, targetDir, agent)
		if err != nil {
			return nil, err
		}
		return []string{promptPath}, nil
	}
	layout, err := resolveClaudeModuleLayout(adapter, targetDir)
	if err != nil {
		return nil, err
	}
	return append(layout.paths(), claudeGlobalPaths(targetDir)...), nil
}

func deliversClaudeGlobal(agent model.AgentID, options RoutingOptions) bool {
	return agent == model.AgentClaudeCode && options.ClaudeGlobalModules
}

// routingAdapter refuses a blank target and returns the adapter of agent.
func routingAdapter(targetDir string, agent model.AgentID) (agents.Adapter, error) {
	if strings.TrimSpace(targetDir) == "" {
		return nil, fmt.Errorf("%w: %q", ErrInvalidTarget, targetDir)
	}
	adapter, err := agents.NewAdapter(agent)
	if err != nil {
		return nil, fmt.Errorf("resolve routing guidance adapter for %q: %w", agent, err)
	}
	return adapter, nil
}

func singleFilePromptPath(adapter agents.Adapter, targetDir string, agent model.AgentID) (string, error) {
	promptPath := adapter.SystemPromptFile(targetDir)
	if strings.TrimSpace(promptPath) == "" {
		return "", fmt.Errorf("%w: adapter %q exposes no system prompt file", ErrInvalidTarget, agent)
	}
	return promptPath, nil
}

// injectPromptSections is the single-file delivery: the orchestrator and
// routing sections, the second one carrying the remote authorization block,
// merged into the prompt file around whatever the user wrote there.
func injectPromptSections(promptPath string, agent model.AgentID, options RoutingOptions) (Result, error) {
	orchestrator, routing, err := renderPromptSections(agent, options)
	if err != nil {
		return Result{}, err
	}
	routing = InjectRemoteAuthorization(routing)

	existing, err := os.ReadFile(promptPath)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Result{}, fmt.Errorf("read file %q: %w", promptPath, err)
	}
	merged := filemerge.InjectMarkdownSection(injectOrchestratorSection(string(existing), orchestrator), RoutingSectionID, routing)

	written, err := filemerge.WriteFileAtomic(promptPath, []byte(merged), filemerge.ExistingFileMode(promptPath, promptFileMode))
	if err != nil {
		return Result{}, err
	}
	return Result{Changed: written.Changed, Files: []string{promptPath}}, nil
}
