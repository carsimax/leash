package agentguidance

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// #5256 U2a covered the Claude global module option of the routing injector.
// That option now delivers rules and skills (see claude_global_delivery_test.go);
// what remains here is its planned path set and the transaction that retires
// the old module layout.

var claudeModuleOptions = RoutingOptions{ClaudeGlobalModules: true, ReviewContract: fakeModuleContract}

// plannedClaudeModulePaths is the legacy module plan of a Claude config
// directory: the core, every known module name and the ledger.
func plannedClaudeModulePaths(configDir string) []string {
	dir := filepath.Join(configDir, "lsh", "orchestrator")
	paths := []string{filepath.Join(configDir, "CLAUDE.md")}
	for _, name := range orchestratorModuleNames {
		paths = append(paths, filepath.Join(dir, orchestratorModuleFile(name)))
	}
	return append(paths, filepath.Join(dir, orchestratorModuleLedgerName))
}

func TestClaudeModuleDeliveryPlansEveryPathBeforeWriting(t *testing.T) {
	home := t.TempDir()
	paths, err := RoutingPathsWithOptions(home, model.AgentClaudeCode, claudeModuleOptions)
	legacy := plannedClaudeModulePaths(filepath.Join(home, ".claude"))
	want := append(slices.Clone(legacy), claudeGlobalPaths(home)...)
	if err != nil || len(legacy) != 10 || len(want) != 10+3+9 || !reflect.DeepEqual(paths, want) {
		t.Fatalf("RoutingPathsWithOptions = %v, %v; want the planned paths %v", paths, err, want)
	}
	if entries, err := os.ReadDir(home); err != nil || len(entries) != 0 {
		t.Fatalf("planning touched the disk: %d entries, %v", len(entries), err)
	}
	if _, err := RoutingPathsWithOptions("relative-home", model.AgentClaudeCode, claudeModuleOptions); !errors.Is(err, ErrInvalidTarget) {
		t.Fatalf("relative target error = %v, want ErrInvalidTarget", err)
	}
}

func TestClaudeModuleDeliveryLeavesDefaultMonolithic(t *testing.T) {
	home := t.TempDir()
	corePath := filepath.Join(home, ".claude", "CLAUDE.md")
	result, err := InjectRoutingWithOptions(home, model.AgentClaudeCode, RoutingOptions{ReviewContract: fakeModuleContract})
	if err != nil || !reflect.DeepEqual(result.Files, []string{corePath}) {
		t.Fatalf("default inject = %+v, %v; want only %s", result, err, corePath)
	}
	public, err := RenderOrchestratorWithSource(model.AgentClaudeCode, fakeModuleContract)
	if err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(corePath); err != nil || !strings.Contains(string(data), strings.TrimSpace(public)) {
		t.Fatalf("default core lacks the public monolith: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(home, ".claude", "lsh")); !os.IsNotExist(err) {
		t.Fatalf("default inject created module storage: %v", err)
	}
}

func TestOrchestratorCoreTransactionReportsRetiredModule(t *testing.T) {
	f := newCoreTransactionFixture(t)
	result, err := commitOrchestratorCoreAt(f.configDir, f.corePath, f.merge, f.bundle.modules)
	if err != nil || !slices.Contains(result.Files, f.unusedPath) {
		t.Fatalf("commit = %+v, %v; want the retired %s reported", result, err, f.unusedPath)
	}
	if _, err := os.Lstat(f.unusedPath); !os.IsNotExist(err) {
		t.Fatalf("retired module still present: %v", err)
	}
	planned := plannedClaudeModulePaths(f.configDir)
	for _, file := range result.Files {
		if !slices.Contains(planned, file) {
			t.Fatalf("reported %s outside the planned paths %v", file, planned)
		}
	}
}
