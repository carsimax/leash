package agentguidance

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/mutationjournal"
)

// #5256 U1b: the private transaction used by global modular routing and module
// retirement. It publishes the core before changing the modules it references.
//
// The core and the modules keep separate journals, both rooted at the runtime
// config directory, because a rollback must restore the core before touching
// any module: a core that cannot be restored may still reference the new
// modules, and one shared Restore would keep going and remove them.

// commitPreparedOrchestratorCoreAt is the transaction itself. prepare plans the
// module side once the core is captured: an install, or the removal that
// retires the pilot behind a monolithic core.
func commitPreparedOrchestratorCoreAt(configDir, corePath string, merge guidanceMerge, prepare func() (*orchestratorModuleInstall, error), published func() error) (Result, error) {
	if !filepath.IsAbs(configDir) {
		return Result{}, fmt.Errorf("orchestrator core config directory %q is not absolute", configDir)
	}
	if !filepath.IsAbs(corePath) || filepath.Dir(filepath.Clean(corePath)) != filepath.Clean(configDir) {
		return Result{}, fmt.Errorf("orchestrator core path %q is outside config directory %q", corePath, configDir)
	}
	core := mutationjournal.New(configDir)
	if err := core.Capture(corePath); err != nil {
		return Result{}, fmt.Errorf("capture orchestrator core: %w", err)
	}
	before := core.OwnedFile(corePath, "", false, false).Before
	existing := ""
	if before != nil {
		existing = *before
	}
	merged := merge(existing)

	install, err := prepare()
	if err != nil {
		return Result{}, err
	}
	files := []string{corePath}
	for _, write := range slices.Concat(install.writes, install.adopted) {
		files = append(files, write.path)
	}
	files = append(append(files, install.retire...), install.ledgerPath)

	rollback := func(cause error) (Result, error) {
		if err := core.Restore(); err != nil {
			return Result{Changed: true, Files: files}, errors.Join(cause,
				fmt.Errorf("restore orchestrator core; modules not rolled back: %w", err))
		}
		if err := install.restore(); err != nil {
			return Result{Changed: true, Files: files}, errors.Join(cause, fmt.Errorf("restore orchestrator modules: %w", err))
		}
		return Result{Files: files}, cause
	}

	if err := install.stage(); err != nil {
		return rollback(err)
	}
	if _, err := core.WriteWithMode(corePath, []byte(merged), 0o644); err != nil {
		return rollback(fmt.Errorf("publish orchestrator core: %w", err))
	}
	if err := published(); err != nil {
		return rollback(err)
	}
	if err := install.finalize(); err != nil {
		return rollback(err)
	}
	changed := before == nil || *before != merged || len(install.writes) > 0 || len(install.retire) > 0 || install.writeLedger
	return Result{Changed: changed, Files: files}, nil
}

// orchestratorCorePathsFor lists, without touching the disk, every file
// commitOrchestratorCoreAt may change under configDir: coreFile, each known
// module name, used or not, and the ledger. Backups must be planned from this
// list before the commit, never from its Result.
func orchestratorCorePathsFor(configDir, coreFile string) []string {
	dir := filepath.Join(configDir, "lsh", "orchestrator")
	paths := []string{filepath.Join(configDir, coreFile)}
	for _, name := range orchestratorModuleNames {
		paths = append(paths, filepath.Join(dir, orchestratorModuleFile(name)))
	}
	return append(paths, filepath.Join(dir, orchestratorModuleLedgerName))
}
