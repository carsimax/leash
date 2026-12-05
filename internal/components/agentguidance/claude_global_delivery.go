package agentguidance

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// The user-global Claude delivery installs the orchestrator prompt as
// lsh-owned files: always-on rules (~/.claude/rules/lsh-*.md, loaded at launch
// like CLAUDE.md) and on-demand skills (~/.claude/skills/lsh-*/SKILL.md). Each
// file is one authored asset, rendered; earlier releases kept the same text as
// marker blocks in ~/.claude/CLAUDE.md and module files, which sync retires.

const (
	skillReviewLifecycle    = "lsh-review-lifecycle"
	skillReviewStopCodes    = "lsh-review-stop-codes"
	skillVerification       = "lsh-verification"
	skillWriterHandoff      = "lsh-writer-handoff"
	skillSkillDiscovery     = "lsh-skill-discovery"
	skillMaintenance        = "lsh-maintenance-workflows"
	skillBlockingPrompts    = "lsh-blocking-prompts"
	skillODDReference       = "lsh-odd-reference"
	skillODDFeatureTracking = "lsh-odd-feature-tracking"

	// maxSkillBodyBytes is the budget of one skill body (about 5,000 tokens).
	maxSkillBodyBytes = 20000
	// maxSkillDescriptionChars is Claude Code's description limit.
	maxSkillDescriptionChars = 1536
)

// claudeGlobalSkillNames is the installed skill layout, in a stable order.
var claudeGlobalSkillNames = []string{
	skillReviewLifecycle, skillReviewStopCodes, skillVerification, skillWriterHandoff,
	skillSkillDiscovery, skillMaintenance, skillBlockingPrompts, skillODDReference, skillODDFeatureTracking,
}

// claudeGlobalRuleNames is the rule layout the orchestrator and routing own.
var claudeGlobalRuleNames = []string{claude.RuleOrchestrator, claude.RuleODD, claude.RuleSafety}

// ClaudeGlobalSkillNames lists the skill directories under ~/.claude/skills
// the user-global Claude delivery owns, for uninstall.
func ClaudeGlobalSkillNames() []string { return append([]string(nil), claudeGlobalSkillNames...) }

// ClaudeGlobalRuleNames lists the rule files under ~/.claude/rules the
// orchestrator and routing delivery owns, for uninstall.
func ClaudeGlobalRuleNames() []string { return append([]string(nil), claudeGlobalRuleNames...) }

type claudeGlobalFile struct{ name, content string }

// claudeGlobalFiles is the rendered user-global Claude delivery.
type claudeGlobalFiles struct {
	rules  []claudeGlobalFile // file name under ~/.claude/rules; the two authored rules first
	skills []claudeGlobalFile // skill name; content is the complete SKILL.md
}

// buildClaudeGlobalFiles renders every rule and skill. The remote
// authorization boundary is a rule of its own, from its shared asset.
func buildClaudeGlobalFiles(renderer promptRenderer) (claudeGlobalFiles, error) {
	var files claudeGlobalFiles
	for _, name := range []string{claude.RuleOrchestrator, claude.RuleODD} {
		content, err := renderer.render("rules/" + name)
		if err != nil {
			return claudeGlobalFiles{}, err
		}
		files.rules = append(files.rules, claudeGlobalFile{name, content})
	}
	files.rules = append(files.rules, claudeGlobalFile{claude.RuleSafety, InjectRemoteAuthorization("")})
	for _, name := range claudeGlobalSkillNames {
		content, err := renderer.render("skills/" + name + ".md")
		if err != nil {
			return claudeGlobalFiles{}, err
		}
		if _, err := skillBody(name, content); err != nil {
			return claudeGlobalFiles{}, err
		}
		files.skills = append(files.skills, claudeGlobalFile{name, content})
	}
	return files, nil
}

// claudeGlobalPaths lists, without touching the disk, every file the
// user-global Claude delivery may change under homeDir: the rules, the skills
// and the legacy module files and ledger it retires. CLAUDE.md is separate.
func claudeGlobalPaths(homeDir string) []string {
	var paths []string
	for _, name := range claudeGlobalRuleNames {
		paths = append(paths, claude.RulePath(homeDir, name))
	}
	skillsDir := (&claude.Adapter{}).SkillsDir(homeDir)
	for _, name := range claudeGlobalSkillNames {
		paths = append(paths, filepath.Join(skillsDir, name, "SKILL.md"))
	}
	return paths
}

// commitClaudeGlobalFiles writes the rules and skills, then migrates the old
// delivery: the orchestrator and routing blocks leave CLAUDE.md (user text
// around them stays) and the legacy module files and ledger are retired. The
// replacements exist before anything is removed. Install and sync snapshot
// every path of the delivery, so a failure rolls back with the run.
func commitClaudeGlobalFiles(homeDir string, files claudeGlobalFiles) (Result, error) {
	adapter, err := agents.NewAdapter(model.AgentClaudeCode)
	if err != nil {
		return Result{}, err
	}
	// An unreadable or malformed legacy ledger refuses the whole delivery
	// before any file is written.
	retire, err := planLegacyClaudeModuleRetirement(homeDir)
	if err != nil {
		return Result{}, err
	}
	var result Result
	record := func(changed bool, path string) {
		if changed {
			result.Changed = true
			result.Files = append(result.Files, path)
		}
	}
	for _, rule := range files.rules {
		written, path, err := claude.WriteRule(homeDir, rule.name, rule.content)
		if err != nil {
			return result, fmt.Errorf("write rule %q: %w", rule.name, err)
		}
		record(written.Changed, path)
	}
	for _, skill := range files.skills {
		path := filepath.Join(adapter.SkillsDir(homeDir), skill.name, "SKILL.md")
		written, err := filemerge.WriteFileAtomic(path, []byte(skill.content), 0o644)
		if err != nil {
			return result, fmt.Errorf("write skill %q: %w", skill.name, err)
		}
		record(written.Changed, path)
	}

	changed, path, err := claude.RemovePromptSections(homeDir, OrchestratorSectionID, RoutingSectionID, "remote-authorization")
	if err != nil {
		return result, fmt.Errorf("migrate orchestrator blocks out of CLAUDE.md: %w", err)
	}
	record(changed, path)

	retired, err := retire()
	result.Changed = result.Changed || len(retired) > 0
	result.Files = append(result.Files, retired...)
	return result, err
}

// planLegacyClaudeModuleRetirement preflights retiring the hash-owned module
// files under ~/.claude/lsh/orchestrator and their ledger, when the ledger
// exists, and returns the step that performs it and reports the paths it
// changed. Modified or unowned files stay.
func planLegacyClaudeModuleRetirement(homeDir string) (func() ([]string, error), error) {
	configDir, _, present, err := globalModuleLedger(homeDir, model.AgentClaudeCode)
	if err != nil {
		return nil, err
	}
	if !present {
		return func() ([]string, error) { return nil, nil }, nil
	}
	plan, err := prepareOrchestratorModuleRemoval(configDir)
	if err != nil {
		return nil, err
	}
	return func() ([]string, error) {
		if err := plan.stage(); err != nil {
			return nil, err
		}
		if err := plan.finalize(); err != nil {
			return nil, errors.Join(fmt.Errorf("retire legacy orchestrator modules: %w", err), plan.restore())
		}
		// The directories the modules lived in go away only when empty; an
		// edited module the retirement kept leaves them in place.
		moduleDir := filepath.Dir(plan.ledgerPath)
		_ = os.Remove(moduleDir)
		_ = os.Remove(filepath.Dir(moduleDir))
		return append(append([]string(nil), plan.retire...), plan.ledgerPath), nil
	}, nil
}
