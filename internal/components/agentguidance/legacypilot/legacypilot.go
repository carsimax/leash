// Package legacypilot lays down, for tests only, the user-global Claude layout
// that releases before the rules and skills delivery installed: a CLAUDE.md
// with the managed orchestrator and routing blocks, five on-demand module files
// under ~/.claude/lsh/orchestrator and their ownership ledger. Sync and
// uninstall still have to migrate or retire it, so their tests need it. Nothing
// outside tests imports this package.
package legacypilot

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/reviewassets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/managedownership"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// ModuleFiles are the module file names the old install wrote.
var ModuleFiles = []string{
	"orchestrator-delegation.md", "orchestrator-verification.md", "orchestrator-maintenance.md",
	"orchestrator-writer.md", "orchestrator-skills.md",
}

// LedgerName is the ownership ledger file name next to the modules.
const LedgerName = ".lsh-orchestrator-module-ownership.json"

// Install writes the legacy layout under home. Text already in
// ~/.claude/CLAUDE.md outside the managed blocks is kept.
func Install(home string) error {
	if _, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, agentguidance.RoutingOptions{
		ReviewContract: reviewassets.ReviewExecutionContractFor,
	}); err != nil {
		return err
	}
	dir := filepath.Join(home, ".claude", "lsh", "orchestrator")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	owned := map[string]string{}
	for _, name := range ModuleFiles {
		content := []byte("# legacy " + name + "\n")
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o644); err != nil {
			return err
		}
		owned[name] = managedownership.Hash(content)
	}
	ledger, err := json.MarshalIndent(map[string]any{"version": managedownership.Version, "files": owned}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, LedgerName), append(ledger, '\n'), 0o644)
}
