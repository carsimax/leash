package agentguidance

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/mutationjournal"
)

// guidanceMerge returns the new content of the core prompt file given the
// content it holds now ("" when it does not exist).
type guidanceMerge func(existing string) string

// commitPreparedOrchestratorCoreAt publishes a merged core prompt file
// together with a module plan: stage the modules, write the core, call
// published, finalize the modules. The core goes first on the way back too:
// when it cannot be restored, the modules it may now point at stay.
//
// Files of the result always lists the core and every path of the plan.
func commitPreparedOrchestratorCoreAt(configDir, corePath string, merge guidanceMerge, prepare func() (*orchestratorModuleInstall, error), published func() error) (Result, error) {
	if !filepath.IsAbs(configDir) {
		return Result{}, fmt.Errorf("orchestrator core config directory %q is not absolute", configDir)
	}
	if !filepath.IsAbs(corePath) || filepath.Dir(filepath.Clean(corePath)) != filepath.Clean(configDir) {
		return Result{}, fmt.Errorf("orchestrator core path %q is outside config directory %q", corePath, configDir)
	}

	core := mutationjournal.New(configDir)
	before, err := captureFile(core, corePath)
	if err != nil {
		return Result{}, fmt.Errorf("capture orchestrator core: %w", err)
	}
	merged := merge(string(before))

	plan, err := prepare()
	if err != nil {
		return Result{}, err
	}
	files := append([]string{corePath}, plan.plannedFiles()...)

	publish := func() error {
		if err := plan.stage(); err != nil {
			return err
		}
		if _, err := core.WriteWithMode(corePath, []byte(merged), promptFileMode); err != nil {
			return fmt.Errorf("publish orchestrator core: %w", err)
		}
		if err := published(); err != nil {
			return err
		}
		return plan.finalize()
	}
	if err := publish(); err != nil {
		return rollbackOrchestratorCore(core, plan, files, err)
	}
	changed := before == nil || string(before) != merged || plan.changes()
	return Result{Changed: changed, Files: files}, nil
}

// rollbackOrchestratorCore undoes a failed publication and returns its result.
// The result reports a change only when something could not be put back.
func rollbackOrchestratorCore(core *mutationjournal.Journal, plan *orchestratorModuleInstall, files []string, cause error) (Result, error) {
	if err := core.Restore(); err != nil {
		return Result{Changed: true, Files: files},
			errors.Join(cause, fmt.Errorf("restore orchestrator core; modules not rolled back: %w", err))
	}
	if err := plan.restore(); err != nil {
		return Result{Changed: true, Files: files},
			errors.Join(cause, fmt.Errorf("restore orchestrator modules: %w", err))
	}
	return Result{Files: files}, cause
}
