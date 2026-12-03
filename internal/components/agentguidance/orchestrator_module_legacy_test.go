package agentguidance

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// The user-global Claude install no longer writes orchestrator modules: the
// guidance moved to rules and skills, and sync retires the module files. What
// stays in production is only the retirement of an old install. These helpers
// reproduce the old install, so the retirement and the ledger and ownership
// rules it relies on are still exercised against the layout it removes.

// prepareOrchestratorModuleInstall plans installing modules under configDir.
func prepareOrchestratorModuleInstall(configDir string, modules []orchestratorModule) (*orchestratorModuleInstall, error) {
	return prepareObservedOrchestratorModuleInstall(configDir, modules, func(string) {})
}

// prepareObservedOrchestratorModuleInstall calls observed after it checks the
// ledger or a module path and before the journal captures it, so tests can
// change a file inside that window.
func prepareObservedOrchestratorModuleInstall(configDir string, modules []orchestratorModule, observed func(path string)) (*orchestratorModuleInstall, error) {
	desired, err := desiredOrchestratorModules(modules)
	if err != nil {
		return nil, err
	}
	return prepareDesiredOrchestratorModules(configDir, desired, observed)
}

// desiredOrchestratorModules maps each module file name to its bytes, rejecting
// an empty set and any unknown, misnamed, empty or duplicate module.
func desiredOrchestratorModules(modules []orchestratorModule) (map[string][]byte, error) {
	if len(modules) == 0 {
		return nil, errors.New("no orchestrator modules to install")
	}
	desired := make(map[string][]byte, len(modules))
	for _, module := range modules {
		file := orchestratorModuleFile(module.name)
		_, duplicate := desired[file]
		if !slices.Contains(orchestratorModuleNames, module.name) || module.file != file || duplicate || strings.TrimSpace(module.content) == "" {
			return nil, fmt.Errorf("invalid orchestrator module %q (%s)", module.name, module.file)
		}
		desired[file] = []byte(module.content)
	}
	return desired, nil
}

// commitOrchestratorCoreAt merges the orchestrator into corePath under
// configDir and installs modules beside it: stage the modules, publish the
// merged core, then retire unused owned modules and write the ledger.
func commitOrchestratorCoreAt(configDir, corePath string, merge guidanceMerge, modules []orchestratorModule) (Result, error) {
	return commitObservedOrchestratorCoreAt(configDir, corePath, merge, modules, func() error { return nil })
}

// commitObservedOrchestratorCoreAt calls published right after the core write
// and before finalize; an error from it is handled like a core write that
// failed after publication, so tests can drive the rollback.
func commitObservedOrchestratorCoreAt(configDir, corePath string, merge guidanceMerge, modules []orchestratorModule, published func() error) (Result, error) {
	return commitPreparedOrchestratorCoreAt(configDir, corePath, merge, func() (*orchestratorModuleInstall, error) {
		return prepareOrchestratorModuleInstall(configDir, modules)
	}, published)
}

// injectLegacyClaudePilot installs the core plus on-demand modules that the
// user-global Claude install wrote before the rules and skills delivery.
func injectLegacyClaudePilot(home string, options RoutingOptions) (Result, error) {
	agent := model.AgentClaudeCode
	rendered, err := RenderRoutingMode(agent, options.FullDelegation)
	if err != nil {
		return Result{}, err
	}
	rendered += "\n\n### Claude ODD worker assignments\n\nUse the selected role’s values as native Agent `model` and `effort` for ODD, not review. Omit `effort` for `default` or when Agent lacks it (requires Claude Code 2.1.292+). The installed `lsh-explore`, `lsh-work` and `lsh-verify` agents set their own `model` and `effort` in frontmatter, so this table documents the installed defaults.\n\n" +
		model.RenderClaudeODDAssignments(options.ClaudeModelAssignments, options.ClaudePhaseAssignments)
	rendered = InjectRemoteAuthorization(rendered)

	configDir := filepath.Join(home, ".claude")
	moduleDir := filepath.Join(configDir, "lsh", "orchestrator")
	bundle, err := buildOrchestratorModulesMode(agent, options.ReviewContract, moduleDir, options.FullDelegation)
	if err != nil {
		return Result{}, err
	}
	merge := func(existing string) string {
		existing = injectOrchestratorSection(existing, bundle.core)
		return filemerge.InjectMarkdownSection(existing, RoutingSectionID, rendered)
	}
	return commitOrchestratorCoreAt(configDir, filepath.Join(configDir, "CLAUDE.md"), merge, bundle.modules)
}
