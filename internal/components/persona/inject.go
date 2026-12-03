package persona

import (
	"fmt"
	"os"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

type InjectionResult struct {
	Changed bool
	Files   []string
	// Warnings lists non-fatal conditions the caller should surface once, such
	// as a settings file whose comments could not be preserved.
	Warnings []string
}

// outputStyleOverlayJSON is the settings.json overlay to enable the selected
// managed Claude Code output style.
func outputStyleOverlayJSON(name string) []byte {
	return []byte(fmt.Sprintf("{\n  \"outputStyle\": %q\n}\n", name))
}

// Inject writes the marker-bound persona block in the agent's prompt file and
// the Claude Code output-style file plus its settings overlay.
func Inject(homeDir string, adapter agents.Adapter, persona model.PersonaID) (InjectionResult, error) {
	return injectInternal(homeDir, adapter, persona, true)
}

// InjectWorkspace is Inject for workspace scope: the persona block stays in
// the workspace prompt file for every agent, because the Claude global
// always-on rules live under the user's home, not the workspace.
func InjectWorkspace(workspaceDir string, adapter agents.Adapter, persona model.PersonaID) (InjectionResult, error) {
	return injectInternal(workspaceDir, adapter, persona, false)
}

// InjectForSync regenerates the persona assets that `lsh sync` manages;
// it is the same write as Inject.
func InjectForSync(homeDir string, adapter agents.Adapter, persona model.PersonaID) (InjectionResult, error) {
	return injectInternal(homeDir, adapter, persona, true)
}

// InjectForSyncWorkspace is InjectForSync for workspace scope (see InjectWorkspace).
func InjectForSyncWorkspace(workspaceDir string, adapter agents.Adapter, persona model.PersonaID) (InjectionResult, error) {
	return injectInternal(workspaceDir, adapter, persona, false)
}

func injectInternal(homeDir string, adapter agents.Adapter, persona model.PersonaID, userScope bool) (InjectionResult, error) {
	if !adapter.SupportsSystemPrompt() {
		return InjectionResult{}, nil
	}
	files := make([]string, 0, 3)
	changed := false
	var warnings []string

	content := personaContent(adapter.Agent(), residualChannel(adapter))

	// 1. Inject persona content based on system prompt strategy.
	//
	// Claude Code user scope covers tone, length and verification discipline
	// through the managed output style, so the CLAUDE.md persona block is
	// retired: the legacy block is migrated out and the only directive the
	// style does not carry (the commit attribution rule) lands in the
	// lsh-owned rule file ~/.claude/rules/lsh-commits.md.
	switch {
	case userScope && adapter.Agent() == model.AgentClaudeCode && adapter.SupportsOutputStyles():
		ruleWrite, rulePath, err := claude.WriteRule(homeDir, claude.RuleCommits, assets.MustRead("claude/rule-commits.md"))
		if err != nil {
			return InjectionResult{}, err
		}
		changed = changed || ruleWrite.Changed
		files = append(files, rulePath)

		stripped, promptPath, err := claude.RemovePromptSections(homeDir, "persona")
		if err != nil {
			return InjectionResult{}, err
		}
		if stripped {
			changed = true
			files = append(files, promptPath)
		}
	case adapter.SystemPromptStrategy() == model.StrategyMarkdownSections:
		promptPath := adapter.SystemPromptFile(homeDir)
		existing, err := readFileOrEmpty(promptPath)
		if err != nil {
			return InjectionResult{}, err
		}

		updated := filemerge.InjectMarkdownSection(existing, "persona", content)

		writeResult, err := filemerge.WriteFileAtomic(promptPath, []byte(updated), 0o644)
		if err != nil {
			return InjectionResult{}, err
		}
		changed = changed || writeResult.Changed
		files = append(files, promptPath)
	}

	// 3. Write the selected managed output style. The backup/verify callers
	// derive their paths from this same plan.
	plan := ResourcePlanFor(persona)
	style, selectedStyle := plan.OutputStyle()
	if adapter.SupportsOutputStyles() {
		stylePaths := plan.OutputStylePaths(adapter.OutputStyleDir(homeDir))
		if selectedStyle && stylePaths.Write != "" {
			styleResult, err := filemerge.WriteFileAtomic(stylePaths.Write, []byte(assets.MustRead(style.AssetPath)), 0o644)
			if err != nil {
				return InjectionResult{}, err
			}
			changed = changed || styleResult.Changed
			files = append(files, stylePaths.Write)
		}

		settingsPath := adapter.SettingsPath(homeDir)
		if selectedStyle && settingsPath != "" {
			var fallback error
			settingsResult, err := mergeJSONFileToleratingMalformed(settingsPath, outputStyleOverlayJSON(style.Name), &fallback)
			if err != nil {
				return InjectionResult{}, err
			}
			if fallback != nil {
				warnings = append(warnings, filemerge.CommentsNotPreservedWarning(settingsPath, fallback))
			}
			changed = changed || settingsResult.Changed
			files = append(files, settingsPath)
		}

	}

	return InjectionResult{Changed: changed, Files: files, Warnings: warnings}, nil
}

// residualChannel reports whether the adapter already delivers tone/language/
// philosophy content through an active output-style channel that loads every
// session, making the system-prompt persona section redundant for that content.
func residualChannel(adapter agents.Adapter) bool {
	return adapter.SupportsOutputStyles()
}

// personaContent returns the neutral persona asset for the given agent.
func personaContent(agent model.AgentID, residualContentAvailable bool) string {
	if residualContentAvailable && agent == model.AgentClaudeCode {
		return assets.MustRead("claude/persona-neutral-residual.md")
	}
	return assets.MustRead("generic/persona-neutral.md")
}

// mergeJSONFile merges overlay into the settings at path, normalizing the
// document to strict JSON.
func mergeJSONFile(path string, overlay []byte, fallback *error) (filemerge.WriteResult, error) {
	baseJSON, err := osReadFile(path)
	if err != nil {
		return filemerge.WriteResult{}, err
	}
	// Prefer the comment-preserving merge so a JSONC settings file keeps its
	// other members byte-for-byte; documents it refuses fall back to the strict merge.
	merged, err := filemerge.MergeJSONCObjects(baseJSON, overlay)
	if err != nil {
		*fallback = err
		merged, err = filemerge.MergeJSONObjectsForPath(path, baseJSON, overlay)
	}
	if err != nil {
		return filemerge.WriteResult{}, err
	}
	return filemerge.WriteFileAtomic(path, merged, filemerge.ExistingFileMode(path, 0o644))
}

func mergeJSONFileToleratingMalformed(path string, overlay []byte, fallback *error) (filemerge.WriteResult, error) {
	result, err := mergeJSONFile(path, overlay, fallback)
	if err == nil {
		return result, nil
	}
	if strings.Contains(err.Error(), "invalid character") || strings.Contains(err.Error(), "unexpected end of JSON") {
		return filemerge.WriteResult{}, nil
	}
	return filemerge.WriteResult{}, err
}

var osReadFile = func(path string) ([]byte, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read json file %q: %w", path, err)
	}

	return content, nil
}

func readFileOrEmpty(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", fmt.Errorf("read file %q: %w", path, err)
	}
	return string(data), nil
}
