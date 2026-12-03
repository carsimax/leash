package claude

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
)

// Names of the lsh-owned always-on rule files under ~/.claude/rules. Claude
// Code loads every rules/*.md without a `paths:` frontmatter at launch, like
// CLAUDE.md, so each file carries guidance that used to live in a marker block.
const (
	RuleEngram    = "lsh-engram.md"
	RuleCodeGraph = "lsh-codegraph.md"
	RuleCommits   = "lsh-commits.md"
	// The orchestrator and routing guidance: coordinator role, ODD protocol
	// and the remote authorization boundary.
	RuleOrchestrator = "lsh-orchestrator.md"
	RuleODD          = "lsh-odd.md"
	RuleSafety       = "lsh-safety.md"
)

// RulesDir returns ~/.claude/rules.
func (a *Adapter) RulesDir(homeDir string) string {
	return RulesDir(homeDir)
}

// RulesDir returns the Claude Code user rules directory for homeDir.
func RulesDir(homeDir string) string {
	return filepath.Join(homeDir, ".claude", "rules")
}

// RulePath returns the path of the named lsh-owned rule file.
func RulePath(homeDir, name string) string {
	return filepath.Join(RulesDir(homeDir), name)
}

// RuleBody renders content as a rule file body: exactly what a marker block
// holds between its markers (content plus one trailing newline).
func RuleBody(content string) []byte {
	if content == "" || content[len(content)-1] != '\n' {
		content += "\n"
	}
	return []byte(content)
}

// WriteRule writes the named lsh-owned rule file atomically. Callers declare
// RulePath as a backup target so the write is covered by the install/sync
// snapshot and rollback.
func WriteRule(homeDir, name, content string) (filemerge.WriteResult, string, error) {
	path := RulePath(homeDir, name)
	result, err := filemerge.WriteFileAtomic(path, RuleBody(content), 0o644)
	return result, path, err
}

// RemoveRule deletes the named rule file when it exists, then removes the
// rules directory only if that left it empty.
func RemoveRule(homeDir, name string) (changed bool, err error) {
	path := RulePath(homeDir, name)
	if rmErr := os.Remove(path); rmErr == nil {
		changed = true
	} else if !os.IsNotExist(rmErr) {
		return false, fmt.Errorf("remove rule %q: %w", path, rmErr)
	}
	// os.Remove refuses a non-empty directory, which is the intended guard.
	_ = os.Remove(RulesDir(homeDir))
	return changed, nil
}

// RemovePromptSections migrates marker blocks out of CLAUDE.md: it removes the
// named lsh marker sections through the shared filemerge helper, leaving all
// other bytes untouched. A missing CLAUDE.md is never created. changed reports
// whether the file was rewritten.
func RemovePromptSections(homeDir string, sectionIDs ...string) (changed bool, path string, err error) {
	path = (&Adapter{}).SystemPromptFile(homeDir)
	raw, readErr := os.ReadFile(path)
	if readErr != nil {
		if os.IsNotExist(readErr) {
			return false, path, nil
		}
		return false, path, fmt.Errorf("read file %q: %w", path, readErr)
	}
	updated := string(raw)
	for _, id := range sectionIDs {
		updated = filemerge.InjectMarkdownSection(updated, id, "")
	}
	if updated == string(raw) {
		return false, path, nil
	}
	res, err := filemerge.WriteFileAtomic(path, []byte(updated), 0o644)
	return res.Changed, path, err
}
