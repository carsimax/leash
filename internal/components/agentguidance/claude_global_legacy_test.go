package agentguidance_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

const legacyLedgerName = ".lsh-orchestrator-module-ownership.json"

func installLegacyModules(t *testing.T, configDir string, files map[string]string) {
	t.Helper()
	if err := agentguidance.InstallLegacyClaudeModules(configDir, files); err != nil {
		t.Fatal(err)
	}
}

func TestClaudeGlobalDeliveryRetiresLegacyModulesAndLedger(t *testing.T) {
	home := t.TempDir()
	configDir := filepath.Join(home, ".claude")
	dir := filepath.Join(configDir, "lsh", "orchestrator")
	installLegacyModules(t, configDir, map[string]string{
		"orchestrator-writer.md": "# writer\n",
		"orchestrator-skills.md": "# skills\n",
	})
	if _, err := os.Stat(filepath.Join(dir, legacyLedgerName)); err != nil {
		t.Fatalf("setup: no ledger: %v", err)
	}

	result, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, globalClaudeOptions(true))
	if err != nil || !result.Changed {
		t.Fatalf("inject = %+v, %v; want changed", result, err)
	}
	for _, name := range []string{"orchestrator-writer.md", "orchestrator-skills.md", legacyLedgerName} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Errorf("legacy %s still exists: %v", name, err)
		}
	}
	again, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, globalClaudeOptions(true))
	if err != nil || again.Changed {
		t.Fatalf("second inject = %+v, %v; want unchanged", again, err)
	}
}

func TestClaudeGlobalDeliveryKeepsEditedLegacyModule(t *testing.T) {
	home := t.TempDir()
	configDir := filepath.Join(home, ".claude")
	dir := filepath.Join(configDir, "lsh", "orchestrator")
	installLegacyModules(t, configDir, map[string]string{"orchestrator-writer.md": "# writer\n"})
	edited := filepath.Join(dir, "orchestrator-writer.md")
	if err := os.WriteFile(edited, []byte("# writer\nmy own edit\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, globalClaudeOptions(true)); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(edited)
	if err != nil || !strings.Contains(string(data), "my own edit") {
		t.Fatalf("edited legacy module was not preserved: %q, %v", data, err)
	}
}

func TestClaudeGlobalDeliveryRefusesMalformedLedgerBeforeAnyWrite(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".claude", "lsh", "orchestrator")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, legacyLedgerName), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, globalClaudeOptions(true)); err == nil {
		t.Fatal("inject over a malformed ledger error = nil, want a refusal")
	}
	for _, rel := range []string{"rules", "skills", "CLAUDE.md"} {
		if _, err := os.Lstat(filepath.Join(home, ".claude", rel)); !os.IsNotExist(err) {
			t.Errorf("refused delivery wrote %s: %v", rel, err)
		}
	}
	if data, err := os.ReadFile(filepath.Join(dir, legacyLedgerName)); err != nil || string(data) != "{not json" {
		t.Errorf("malformed ledger changed: %q, %v", data, err)
	}
}
