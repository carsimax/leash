package agentguidance

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
)

// Budgets Claude Code puts on a skill file.
const (
	maxSkillBodyBytes        = 20000
	maxSkillDescriptionChars = 1536
)

const skillFileName = "SKILL.md"

// claudeGlobalFile is one rendered file of the user-global delivery.
type claudeGlobalFile struct{ name, content string }

// claudeGlobalFiles is the user-global delivery: rules by file name, skills by
// skill name with the whole SKILL.md as content.
type claudeGlobalFiles struct {
	rules  []claudeGlobalFile
	skills []claudeGlobalFile
}

// ClaudeGlobalRuleNames returns the rule files the user-global delivery owns,
// in delivery order.
func ClaudeGlobalRuleNames() []string {
	return []string{claude.RuleOrchestrator, claude.RuleODD, claude.RuleSafety}
}

// ClaudeGlobalSkillNames returns the skills the user-global delivery owns, in
// delivery order.
func ClaudeGlobalSkillNames() []string {
	return []string{
		"lsh-review-lifecycle",
		"lsh-review-stop-codes",
		"lsh-verification",
		"lsh-writer-handoff",
		"lsh-skill-discovery",
		"lsh-maintenance-workflows",
		"lsh-blocking-prompts",
		"lsh-odd-reference",
		"lsh-odd-feature-tracking",
	}
}

// claudeGlobalPaths returns the rule paths and then the skill paths under
// homeDir.
func claudeGlobalPaths(homeDir string) []string {
	var paths []string
	for _, name := range ClaudeGlobalRuleNames() {
		paths = append(paths, claude.RulePath(homeDir, name))
	}
	for _, name := range ClaudeGlobalSkillNames() {
		paths = append(paths, claudeSkillPath(homeDir, name))
	}
	return paths
}

func claudeSkillPath(homeDir, skill string) string {
	return filepath.Join((&claude.Adapter{}).SkillsDir(homeDir), skill, skillFileName)
}

// buildClaudeGlobalFiles renders the two authored rules, the safety rule and
// every skill. A skill that does not meet the budgets fails the build.
func buildClaudeGlobalFiles(renderer promptRenderer) (claudeGlobalFiles, error) {
	var files claudeGlobalFiles
	for _, name := range []string{claude.RuleOrchestrator, claude.RuleODD} {
		content, err := renderer.render("rules/" + name)
		if err != nil {
			return claudeGlobalFiles{}, err
		}
		files.rules = append(files.rules, claudeGlobalFile{name: name, content: content})
	}
	files.rules = append(files.rules, claudeGlobalFile{name: claude.RuleSafety, content: InjectRemoteAuthorization("")})

	for _, name := range ClaudeGlobalSkillNames() {
		content, err := renderer.render("skills/" + name + ".md")
		if err != nil {
			return claudeGlobalFiles{}, err
		}
		if _, err := skillBody(name, content); err != nil {
			return claudeGlobalFiles{}, err
		}
		files.skills = append(files.skills, claudeGlobalFile{name: name, content: content})
	}
	return files, nil
}

// deliverClaudeGlobal writes the rules and skills under homeDir, takes the
// single-file sections out of CLAUDE.md and retires the module layout of an
// older install. The retirement is planned before the first write, so a
// ledger it cannot trust stops the delivery with nothing changed. Later
// failures return what was written so far; the caller owns the rollback.
func deliverClaudeGlobal(homeDir string, files claudeGlobalFiles) (Result, error) {
	retirement, err := planLegacyModuleRetirement(homeDir)
	if err != nil {
		return Result{}, err
	}

	var changed []string
	result := func() Result { return Result{Changed: len(changed) > 0, Files: changed} }

	for _, rule := range files.rules {
		written, path, err := claude.WriteRule(homeDir, rule.name, rule.content)
		if err != nil {
			return result(), fmt.Errorf("write rule %q: %w", rule.name, err)
		}
		if written.Changed {
			changed = append(changed, path)
		}
	}
	for _, skill := range files.skills {
		path := claudeSkillPath(homeDir, skill.name)
		written, err := filemerge.WriteFileAtomic(path, []byte(skill.content), promptFileMode)
		if err != nil {
			return result(), fmt.Errorf("write skill %q: %w", skill.name, err)
		}
		if written.Changed {
			changed = append(changed, path)
		}
	}

	migrated, promptPath, err := claude.RemovePromptSections(homeDir, OrchestratorSectionID, RoutingSectionID, remoteAuthorizationSectionID)
	if err != nil {
		return result(), fmt.Errorf("migrate orchestrator blocks out of CLAUDE.md: %w", err)
	}
	if migrated {
		changed = append(changed, promptPath)
	}

	retired, err := retirement.run()
	changed = append(changed, retired...)
	return result(), err
}

// legacyModuleRetirement removes the module files and ledger an older install
// left behind. The zero value, for a home without a ledger, does nothing.
type legacyModuleRetirement struct {
	layout claudeModuleLayout
	plan   *orchestratorModuleInstall
}

func planLegacyModuleRetirement(homeDir string) (legacyModuleRetirement, error) {
	layout, present, err := probeClaudeModuleLedger(homeDir)
	if err != nil || !present {
		return legacyModuleRetirement{}, err
	}
	plan, err := prepareOrchestratorModuleRemoval(layout.configDir)
	if err != nil {
		return legacyModuleRetirement{}, err
	}
	return legacyModuleRetirement{layout: layout, plan: plan}, nil
}

// run removes what the plan owns and returns the removed paths. The emptied
// module directory and its parent go too; while they hold a file the user
// keeps, they stay.
func (r legacyModuleRetirement) run() ([]string, error) {
	if r.plan == nil {
		return nil, nil
	}
	if err := r.plan.stage(); err != nil {
		return nil, err
	}
	if err := r.plan.finalize(); err != nil {
		return nil, errors.Join(fmt.Errorf("retire legacy orchestrator modules: %w", err), r.plan.restore())
	}
	// A plain remove only succeeds on an empty directory, which is the wish.
	_ = os.Remove(r.layout.moduleDir)
	_ = os.Remove(filepath.Dir(r.layout.moduleDir))
	return r.plan.removedFiles(), nil
}
