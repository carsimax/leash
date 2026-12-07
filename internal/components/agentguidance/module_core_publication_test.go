package agentguidance

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// The core transaction stages the modules, publishes the merged CLAUDE.md,
// calls the published hook, then finalizes (retire and ledger). A failure
// restores the core before the modules.

const coreTransactionUserCore = "# My rules\n\nprefix text\n\n<!-- lsh:orchestrator -->\nold monolith\n<!-- /lsh:orchestrator -->\n\nsuffix text\n"

var errCoreTransactionInjected = errors.New("injected failure after core publication")

// coreTransactionFixture is a Claude config dir holding a user core with an
// old managed block, one owned module the bundle still wants and one owned
// module it no longer wants.
type coreTransactionFixture struct {
	configDir  string
	corePath   string
	ledgerPath string
	ledger     string
	unusedPath string
	bundle     orchestratorModuleBundle
}

func newCoreTransactionFixture(t *testing.T) coreTransactionFixture {
	t.Helper()
	bundle := buildClaudeTestModules(t)
	configDir := filepath.Join(t.TempDir(), "claude")
	dir := filepath.Join(configDir, "lsh", "orchestrator")
	corePath := filepath.Join(configDir, "CLAUDE.md")
	writeModuleTestFile(t, corePath, coreTransactionUserCore, 0o600)

	referenced := bundle.modules[0].file
	var unused string
	for _, name := range orchestratorModuleNames {
		if !slices.ContainsFunc(bundle.modules, func(m orchestratorModule) bool { return m.name == name }) {
			unused = orchestratorModuleFile(name)
			break
		}
	}
	unusedPath := filepath.Join(dir, unused)
	writeModuleTestFile(t, filepath.Join(dir, referenced), "old referenced\n", 0o644)
	writeModuleTestFile(t, unusedPath, "old unused\n", 0o644)

	ledger := moduleLedgerJSON(map[string]string{
		referenced: k26Hash("old referenced\n"),
		unused:     k26Hash("old unused\n"),
	})
	ledgerPath := k26LedgerPath(dir)
	writeModuleTestFile(t, ledgerPath, ledger, 0o644)

	return coreTransactionFixture{
		configDir:  configDir,
		corePath:   corePath,
		ledgerPath: ledgerPath,
		ledger:     ledger,
		unusedPath: unusedPath,
		bundle:     bundle,
	}
}

func (f coreTransactionFixture) merge(existing string) string {
	return injectOrchestratorSection(existing, f.bundle.core)
}

func (f coreTransactionFixture) mergedCore() string {
	return f.merge(coreTransactionUserCore)
}

func (f coreTransactionFixture) k26Commit(published func() error) (Result, error) {
	return commitObservedOrchestratorCoreAt(f.configDir, f.corePath, f.merge, f.bundle.modules, published)
}

// k26AssertOldModuleState checks that finalize has not run: the old ledger and
// the unused owned module are still in place.
func k26AssertOldModuleState(t *testing.T, f coreTransactionFixture) {
	t.Helper()
	assertModuleFile(t, f.ledgerPath, f.ledger, 0o644)
	assertModuleFile(t, f.unusedPath, "old unused\n", 0o644)
}

func TestOrchestratorCoreTransactionPublishesCoreThenFinalizesModules(t *testing.T) {
	f := newCoreTransactionFixture(t)
	result, err := f.k26Commit(func() error {
		assertModuleFile(t, f.corePath, f.mergedCore(), 0o600)
		k26AssertOldModuleState(t, f)
		return nil
	})
	if err != nil || !result.Changed || !slices.Contains(result.Files, f.corePath) {
		t.Fatalf("commit = %+v, %v; want changed core", result, err)
	}

	merged := f.mergedCore()
	if !strings.HasPrefix(merged, "# My rules\n\nprefix text\n\n<!-- lsh:orchestrator -->\n") ||
		!strings.HasSuffix(merged, "<!-- /lsh:orchestrator -->\n\nsuffix text\n") ||
		strings.Contains(merged, "old monolith") ||
		!strings.Contains(merged, strings.TrimSpace(f.bundle.core)) {
		t.Fatalf("merged core does not replace the managed block in place:\n%s", merged)
	}

	assertModuleFile(t, f.corePath, merged, 0o600)
	dir := filepath.Dir(f.ledgerPath)
	for _, module := range f.bundle.modules {
		assertModuleFile(t, filepath.Join(dir, module.file), module.content, 0o644)
	}
	assertModuleFile(t, f.ledgerPath, moduleLedgerJSON(moduleHashes(f.bundle.modules)), 0o644)
	if _, err := os.Lstat(f.unusedPath); !os.IsNotExist(err) {
		t.Fatalf("unused owned module after finalize: %v, want retired", err)
	}
}

func TestOrchestratorCoreTransactionRestoresCoreThenModules(t *testing.T) {
	f := newCoreTransactionFixture(t)
	before := snapshotModuleTree(t, f.configDir)

	result, err := f.k26Commit(func() error {
		assertModuleFile(t, f.corePath, f.mergedCore(), 0o600)
		return errCoreTransactionInjected
	})
	if !errors.Is(err, errCoreTransactionInjected) || result.Changed {
		t.Fatalf("commit = %+v, %v; want unchanged result with the injected error", result, err)
	}
	if after := snapshotModuleTree(t, f.configDir); !reflect.DeepEqual(after, before) {
		t.Fatalf("config dir after rollback:\n%v\nwant:\n%v", after, before)
	}
}

func TestOrchestratorCoreTransactionKeepsModulesWhenCoreRestoreConflicts(t *testing.T) {
	f := newCoreTransactionFixture(t)
	const userEdit = "user edit during install\n"

	result, err := f.k26Commit(func() error {
		if err := os.WriteFile(f.corePath, []byte(userEdit), 0o600); err != nil {
			t.Fatal(err)
		}
		return errCoreTransactionInjected
	})
	if !errors.Is(err, errCoreTransactionInjected) || !strings.Contains(err.Error(), "mutation journal conflict") || !result.Changed {
		t.Fatalf("commit = %+v, %v; want changed result joining the injected error and the core conflict", result, err)
	}

	assertModuleFile(t, f.corePath, userEdit, 0o600)
	// The concurrent core may point at the new modules, so they stay.
	dir := filepath.Dir(f.ledgerPath)
	for _, module := range f.bundle.modules {
		assertModuleFile(t, filepath.Join(dir, module.file), module.content, 0o644)
	}
	// Finalize never ran: the old ledger and unused module stay for the core
	// that was replaced.
	k26AssertOldModuleState(t, f)
}
