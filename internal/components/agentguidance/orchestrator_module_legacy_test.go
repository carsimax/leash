package agentguidance

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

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
	_, routing, err := renderPromptSections(model.AgentClaudeCode, options)
	if err != nil {
		return Result{}, err
	}
	routing = InjectRemoteAuthorization(routing)

	configDir := filepath.Join(home, ".claude")
	bundle := legacyModuleBundle(filepath.Join(configDir, "lsh", "orchestrator"))
	merge := func(existing string) string {
		existing = injectOrchestratorSection(existing, bundle.core)
		return filemerge.InjectMarkdownSection(existing, RoutingSectionID, routing)
	}
	return commitOrchestratorCoreAt(configDir, filepath.Join(configDir, "CLAUDE.md"), merge, bundle.modules)
}

// orchestratorModule is one module file of the old layout.
type orchestratorModule struct{ name, file, content string }

// orchestratorModuleBundle is the old layout: a core that points at its
// module files.
type orchestratorModuleBundle struct {
	core    string
	modules []orchestratorModule
}

const testModuleDir = "~/.claude/lsh/orchestrator"

func fakeModuleContract(model.AgentID) (ReviewContract, error) {
	return ReviewContract{
		BeforeStopCodes: "Fake native review execution contract for module tests.",
		StopCodes:       "### Fake stop reason codes",
		AfterStopCodes:  "## Fake contract tail",
	}, nil
}

// legacyModuleBundle stands in for the five modules the old install wrote and
// the core that pointed at them under moduleDir. Only the file names, the
// ownership ledger and the pointers matter to the retirement, not the prose.
func legacyModuleBundle(moduleDir string) orchestratorModuleBundle {
	bundle := orchestratorModuleBundle{core: "# Legacy orchestrator core\n"}
	for _, name := range []string{"delegation", "verification", "maintenance", "writer", "skills"} {
		file := orchestratorModuleFile(name)
		bundle.core += "\nOn demand: read `" + moduleDir + "/" + file + "`.\n"
		bundle.modules = append(bundle.modules, orchestratorModule{name: name, file: file, content: "# Legacy " + name + " module\n\nlegacy body\n"})
	}
	return bundle
}

func buildClaudeTestModules(*testing.T) orchestratorModuleBundle {
	return legacyModuleBundle(testModuleDir)
}
