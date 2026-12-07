package cli

import (
	"fmt"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agenthooks"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/communitytool"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/reviewassets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// nativeReviewAgentStep installs the native review agents of one agent and,
// in the global scope, its status line.
type nativeReviewAgentStep struct {
	id           string
	homeDir      string
	workspaceDir string
	agent        model.AgentID
	scope        InstallScope
	selection    model.Selection
	changedFiles *[]string
	state        *runtimeState
}

func (s nativeReviewAgentStep) ID() string { return s.id }

func (s nativeReviewAgentStep) Run() error {
	adapter, err := agents.NewAdapter(s.agent)
	if err != nil {
		return fmt.Errorf("create adapter for %q: %w", s.agent, err)
	}
	target := componentInjectionDirScoped(s.homeDir, s.workspaceDir, s.scope, adapter)
	installed, err := reviewassets.InstallNativeAgents(target, adapter, reviewassets.InstallOptions{
		ClaudeModelAssignments:    s.selection.ClaudeModelAssignments,
		ClaudePhaseAssignments:    s.selection.ClaudePhaseAssignments,
		CodeGraphGuidanceMarkdown: nativeReviewCodeGraphGuidanceMarkdown(s.homeDir, s.selection.CommunityTools),
		SkipThemes:                s.scope != ScopeGlobal,
	})
	if err != nil {
		return fmt.Errorf("install native review agents for %q: %w", s.agent, err)
	}
	recordChangedFiles(s.changedFiles, installed.Changed, installed.Files)
	for _, path := range installed.Skipped {
		s.state.addNativeReviewAction(nativeReviewPreservedAction(path))
	}
	if s.scope != ScopeGlobal {
		return nil
	}
	statusLine, err := reviewassets.InstallStatusLine(target, adapter)
	if err != nil {
		return fmt.Errorf("install status line for %q: %w", s.agent, err)
	}
	recordChangedFiles(s.changedFiles, statusLine.Changed, statusLine.Files)
	return nil
}

// nativeReviewCodeGraphGuidanceMarkdown is the CodeGraph guidance rendered
// into the native review agents: only when CodeGraph is selected.
func nativeReviewCodeGraphGuidanceMarkdown(_ string, selected []model.CommunityToolID) string {
	for _, tool := range selected {
		if tool == model.CommunityToolCodeGraph {
			return communitytool.CodeGraphGuidanceMarkdown()
		}
	}
	return ""
}

// nativeReviewPreservedAction is the manual action for a native review agent
// file lsh left alone because it cannot prove it owns it.
func nativeReviewPreservedAction(path string) string {
	return "Native review agent " + path + " was preserved, not updated: ownership cannot be verified (missing ledger entry or differing recorded hash). " +
		"This does not mean you customized the file. Keeping it unchanged is valid. " +
		"To opt into management, back up this file and verify the backup, remove only this warned file, " +
		"then rerun your existing lsh install or lsh sync command with the same runtime, scope, and model choices. " +
		"See docs/rollback.md for per-file recovery. lsh will not adopt or delete it automatically."
}

// agentRoutingGuidanceStep installs the retained Claude hooks and the
// routing guidance of one agent.
type agentRoutingGuidanceStep struct {
	claudeModels  map[string]model.ClaudeModelAlias
	claudePhases  map[string]model.ClaudePhaseAssignment
	promptOnly    bool
	id            string
	agent         model.AgentID
	homeDir       string
	workspaceDir  string
	scope         InstallScope
	claudeModules bool
	changedFiles  *[]string
}

func (s agentRoutingGuidanceStep) ID() string { return s.id }

func (s agentRoutingGuidanceStep) Run() error {
	adapter, err := agents.NewAdapter(s.agent)
	if err != nil {
		return fmt.Errorf("create adapter for %q: %w", s.agent, err)
	}
	// Resolved before any write, so a refused delivery changes nothing.
	options, err := scopedRoutingGuidanceOptions(s.homeDir, s.workspaceDir, s.scope, adapter, s.claudeModules)
	if err != nil {
		return err
	}
	if !s.promptOnly {
		if err := s.installHooks(adapter); err != nil {
			return err
		}
	}
	if !adapter.SupportsSystemPrompt() {
		return nil
	}
	if s.agent == model.AgentClaudeCode {
		options.ClaudeModelAssignments = s.claudeModels
		options.ClaudePhaseAssignments = s.claudePhases
	}
	routed, err := agentguidance.InjectRoutingWithOptions(routingGuidanceDir(s.homeDir, s.workspaceDir, s.scope, adapter), s.agent, options)
	if err != nil {
		return fmt.Errorf("inject routing guidance for %q: %w", s.agent, err)
	}
	recordChangedFiles(s.changedFiles, routed.Changed, routed.Files)
	return nil
}

// installHooks installs the retained Claude hooks and retires the
// skill-registry hook in the scoped Claude settings.
func (s agentRoutingGuidanceStep) installHooks(adapter agents.Adapter) error {
	hookRoot := s.homeDir
	if s.agent == model.AgentClaudeCode {
		hookRoot = ResolveAgentConfigDir(s.scope, s.homeDir, s.workspaceDir)
	}
	hooks, err := agenthooks.InstallRetainedClaudeHooks(hookRoot, adapter)
	if err != nil {
		return fmt.Errorf("install retained Claude hooks for %q: %w", s.agent, err)
	}
	recordChangedFiles(s.changedFiles, hooks.Changed, hooks.Files)
	retired, err := agenthooks.RetireSkillRegistryHook(hookRoot, adapter)
	if err != nil {
		return fmt.Errorf("retire skill-registry hook for %q: %w", s.agent, err)
	}
	recordChangedFiles(s.changedFiles, retired.Changed, retired.Files)
	return nil
}

// communityToolInstallStep installs one selected community tool.
type communityToolInstallStep struct {
	id                  string
	tool                model.CommunityToolID
	workspaceDir        string
	homeDir             string
	agents              []model.AgentID
	state               *runtimeState
	forceCommunityTools bool
}

func (s communityToolInstallStep) ID() string { return s.id }

func (s communityToolInstallStep) Run() error {
	runner := communitytool.RunnerFunc(func(name string, args ...string) error { return runCommand(name, args...) })
	detector := communitytool.DetectorFunc(func(name string) (string, error) { return cmdLookPath(name) })
	var err error
	if s.forceCommunityTools {
		options := communitytool.InstallOptions{HomeDir: s.homeDir, ForceCommunityTools: true}
		_, err = installCommunityToolWithOptions(s.tool, s.workspaceDir, options, runner, detector)
	} else {
		_, err = installCommunityToolWithHome(s.tool, s.workspaceDir, s.homeDir, runner, detector)
	}
	if err != nil {
		return fmt.Errorf("install community tool %q: %w", s.tool, err)
	}
	return nil
}

// recordChangedFiles appends files to changed when a write changed them.
func recordChangedFiles(changed *[]string, didChange bool, files []string) {
	if changed == nil || !didChange {
		return
	}
	*changed = append(*changed, files...)
}

// publishedGuidanceStep has fields only: no methods and no user.
type publishedGuidanceStep struct {
	id     string
	paths  []string
	before map[string]syncFileSnapshot
}
