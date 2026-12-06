package agentguidance

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// claudeModuleLayout is where the module layout of one Claude config lives.
type claudeModuleLayout struct {
	configDir, corePath, moduleDir, ledgerPath string
}

// resolveClaudeModuleLayout checks that the adapter gives an absolute config
// directory with the prompt file directly in it, which a relative home does
// not.
func resolveClaudeModuleLayout(adapter agents.Adapter, homeDir string) (claudeModuleLayout, error) {
	configDir := adapter.GlobalConfigDir(homeDir)
	if !filepath.IsAbs(configDir) {
		return claudeModuleLayout{}, fmt.Errorf("%w: %s global modules need an absolute config dir, got %q", ErrInvalidTarget, model.AgentClaudeCode, configDir)
	}
	corePath := adapter.SystemPromptFile(homeDir)
	if !filepath.IsAbs(corePath) || filepath.Dir(filepath.Clean(corePath)) != filepath.Clean(configDir) {
		return claudeModuleLayout{}, fmt.Errorf("%w: %s global module core %q is outside config dir %q", ErrInvalidTarget, model.AgentClaudeCode, corePath, configDir)
	}
	moduleDir := orchestratorModuleDir(configDir)
	return claudeModuleLayout{
		configDir:  configDir,
		corePath:   corePath,
		moduleDir:  moduleDir,
		ledgerPath: filepath.Join(moduleDir, orchestratorModuleLedgerName),
	}, nil
}

// paths lists the core, every known module file and the ledger.
func (l claudeModuleLayout) paths() []string {
	paths := []string{l.corePath}
	for _, file := range orchestratorModuleFiles() {
		paths = append(paths, filepath.Join(l.moduleDir, file))
	}
	return append(paths, l.ledgerPath)
}

// probeClaudeModuleLedger reports whether homeDir holds a module ledger. Only
// its presence counts; the content is validated when the modules are retired.
// A user file where a module directory would be means there is none.
func probeClaudeModuleLedger(homeDir string) (claudeModuleLayout, bool, error) {
	adapter, err := agents.NewAdapter(model.AgentClaudeCode)
	if err != nil {
		return claudeModuleLayout{}, false, err
	}
	layout, err := resolveClaudeModuleLayout(adapter, homeDir)
	if err != nil {
		return claudeModuleLayout{}, false, err
	}
	switch _, err := os.Lstat(layout.ledgerPath); {
	case err == nil:
		return layout, true, nil
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, syscall.ENOTDIR):
		return layout, false, nil
	default:
		return claudeModuleLayout{}, false, fmt.Errorf("stat orchestrator module ledger: %w", err)
	}
}

// ClaudeGlobalModulePaths returns the paths retiring the module layout under
// homeDir may change, or nil when there is no ledger and so nothing to retire.
func ClaudeGlobalModulePaths(homeDir string) ([]string, error) {
	layout, present, err := probeClaudeModuleLedger(homeDir)
	if err != nil || !present {
		return nil, err
	}
	return layout.paths(), nil
}

// RetireClaudeGlobalModules takes a Claude config back from the module layout
// to the single-file one: the orchestrator section of CLAUDE.md gets the whole
// orchestrator again, and the module files the ledger owns go, with the
// ledger. Without a ledger it does nothing and does not call contract.
func RetireClaudeGlobalModules(homeDir string, contract ReviewContractSource) (Result, error) {
	layout, present, err := probeClaudeModuleLedger(homeDir)
	if err != nil || !present {
		return Result{}, err
	}
	monolith, err := RenderOrchestratorWithSource(model.AgentClaudeCode, contract)
	if err != nil {
		return Result{}, err
	}
	merge := func(existing string) string { return injectOrchestratorSection(existing, monolith) }
	prepare := func() (*orchestratorModuleInstall, error) {
		return prepareOrchestratorModuleRemoval(layout.configDir)
	}
	return commitPreparedOrchestratorCoreAt(layout.configDir, layout.corePath, merge, prepare, func() error { return nil })
}
