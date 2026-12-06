// Package legacypilot lays down the Claude layout an install made before the
// rules and skills delivery: the single-file CLAUDE.md, five orchestrator
// module files and their ownership ledger. Tests of sync and uninstall use it
// to have something to migrate.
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

// ModuleFiles are the module files Install writes.
var ModuleFiles = []string{
	"orchestrator-delegation.md", "orchestrator-verification.md", "orchestrator-maintenance.md",
	"orchestrator-writer.md", "orchestrator-skills.md",
}

// LedgerName is the ownership ledger beside the module files.
const LedgerName = ".lsh-orchestrator-module-ownership.json"

// Install writes the legacy layout under home, keeping the text CLAUDE.md
// already holds. Calling it again repairs edited modules and a damaged ledger.
func Install(home string) error {
	options := agentguidance.RoutingOptions{ReviewContract: reviewassets.ReviewContractFor}
	if _, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, options); err != nil {
		return err
	}
	dir := filepath.Join(home, ".claude", "lsh", "orchestrator")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	hashes := map[string]string{}
	for _, name := range ModuleFiles {
		content := []byte("# legacy " + name + "\n")
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o644); err != nil {
			return err
		}
		hashes[name] = managedownership.Hash(content)
	}
	// Encoded from a map, so "files" comes before "version".
	ledger, err := json.MarshalIndent(map[string]any{"version": managedownership.Version, "files": hashes}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, LedgerName), append(ledger, '\n'), 0o644)
}
