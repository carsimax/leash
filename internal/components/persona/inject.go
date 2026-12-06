// Package persona installs the tone and working-rules guidance an agent
// loads every session: the commit rule (or a persona block in the prompt
// file), the output-style file and the setting that selects it.
package persona

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

const (
	sectionID           = "persona"
	commitRuleAsset     = "claude/rule-commits.md"
	residualBodyAsset   = "claude/persona-neutral-residual.md"
	genericBodyAsset    = "generic/persona-neutral.md"
	managedFileMode     = 0o644
	outputStyleSetting  = "outputStyle"
	malformedCharacter  = "invalid character"
	malformedTruncation = "unexpected end of JSON"
)

// InjectionResult reports the files a call handled and whether any changed.
type InjectionResult struct {
	Changed  bool
	Files    []string
	Warnings []string
}

type scope int

const (
	userScope scope = iota
	workspaceScope
)

// Inject installs the persona under the home directory homeDir.
func Inject(homeDir string, adapter agents.Adapter, persona model.PersonaID) (InjectionResult, error) {
	return inject(homeDir, adapter, persona, userScope)
}

// InjectForSync is Inject, kept as its own entry point for the sync command.
func InjectForSync(homeDir string, adapter agents.Adapter, persona model.PersonaID) (InjectionResult, error) {
	return inject(homeDir, adapter, persona, userScope)
}

// InjectWorkspace installs the persona under the workspace workspaceDir.
func InjectWorkspace(workspaceDir string, adapter agents.Adapter, persona model.PersonaID) (InjectionResult, error) {
	return inject(workspaceDir, adapter, persona, workspaceScope)
}

// InjectForSyncWorkspace is InjectWorkspace, kept as its own entry point for
// the sync command.
func InjectForSyncWorkspace(workspaceDir string, adapter agents.Adapter, persona model.PersonaID) (InjectionResult, error) {
	return inject(workspaceDir, adapter, persona, workspaceScope)
}

// inject runs the prompt, output-style and settings steps in order. A failed
// step returns the zero result; earlier steps stay on disk.
func inject(dir string, adapter agents.Adapter, persona model.PersonaID, at scope) (InjectionResult, error) {
	if !adapter.SupportsSystemPrompt() {
		return InjectionResult{}, nil
	}

	var result InjectionResult
	if err := result.writePrompt(dir, adapter, at); err != nil {
		return InjectionResult{}, err
	}
	if !adapter.SupportsOutputStyles() {
		return result, nil
	}
	style, ok := ResourcePlanFor(persona).OutputStyle()
	if !ok {
		return result, nil
	}
	if err := result.writeOutputStyle(dir, adapter, persona, style); err != nil {
		return InjectionResult{}, err
	}
	if err := result.selectOutputStyle(dir, adapter, style); err != nil {
		return InjectionResult{}, err
	}
	return result, nil
}

// record notes that path was handled and whether its bytes changed.
func (r *InjectionResult) record(path string, changed bool) {
	r.Files = append(r.Files, path)
	r.Changed = r.Changed || changed
}

func (r *InjectionResult) writePrompt(dir string, adapter agents.Adapter, at scope) error {
	switch {
	case at == userScope && adapter.Agent() == model.AgentClaudeCode && residualChannel(adapter):
		return r.writeCommitRule(dir)
	case adapter.SystemPromptStrategy() == model.StrategyMarkdownSections:
		return r.writePersonaBlock(dir, adapter)
	default:
		return nil
	}
}

// writeCommitRule writes the commit rule file and retires the persona block
// earlier releases kept in the prompt file.
func (r *InjectionResult) writeCommitRule(dir string) error {
	written, rulePath, err := claude.WriteRule(dir, claude.RuleCommits, assets.MustRead(commitRuleAsset))
	if err != nil {
		return err
	}
	r.record(rulePath, written.Changed)

	removed, promptPath, err := claude.RemovePromptSections(dir, sectionID)
	if err != nil {
		return err
	}
	if removed {
		r.record(promptPath, true)
	}
	return nil
}

// writePersonaBlock replaces or appends the persona block in the prompt file.
func (r *InjectionResult) writePersonaBlock(dir string, adapter agents.Adapter) error {
	path := adapter.SystemPromptFile(dir)
	existing, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read file %q: %w", path, err)
	}
	body := personaContent(adapter.Agent(), residualChannel(adapter))
	updated := filemerge.InjectMarkdownSection(string(existing), sectionID, body)
	written, err := filemerge.WriteFileAtomic(path, []byte(updated), managedFileMode)
	if err != nil {
		return err
	}
	r.record(path, written.Changed)
	return nil
}

func (r *InjectionResult) writeOutputStyle(dir string, adapter agents.Adapter, persona model.PersonaID, style OutputStyle) error {
	styleDir := adapter.OutputStyleDir(dir)
	if styleDir == "" {
		return nil
	}
	path := ResourcePlanFor(persona).OutputStylePaths(styleDir).Write
	written, err := filemerge.WriteFileAtomic(path, []byte(assets.MustRead(style.AssetPath)), managedFileMode)
	if err != nil {
		return err
	}
	r.record(path, written.Changed)
	return nil
}

// selectOutputStyle sets the outputStyle member of the settings file.
func (r *InjectionResult) selectOutputStyle(dir string, adapter agents.Adapter, style OutputStyle) error {
	path := adapter.SettingsPath(dir)
	if path == "" {
		return nil
	}
	overlay, err := json.MarshalIndent(map[string]string{outputStyleSetting: style.Name}, "", "  ")
	if err != nil {
		return err
	}
	var fallbackCause error
	written, err := mergeJSONFileToleratingMalformed(path, overlay, &fallbackCause)
	if err != nil {
		return err
	}
	if fallbackCause != nil {
		r.Warnings = append(r.Warnings, filemerge.CommentsNotPreservedWarning(path, fallbackCause))
	}
	r.record(path, written.Changed)
	return nil
}

// personaContent returns the persona block body: the residual text for
// Claude Code when the tone lives in an output style, the generic text
// otherwise.
func personaContent(agent model.AgentID, residualContentAvailable bool) string {
	if residualContentAvailable && agent == model.AgentClaudeCode {
		return assets.MustRead(residualBodyAsset)
	}
	return assets.MustRead(genericBodyAsset)
}

// residualChannel reports whether the adapter carries the tone in an output
// style, which leaves only the residual rules for the prompt.
func residualChannel(adapter agents.Adapter) bool {
	return adapter.SupportsOutputStyles()
}

// osReadFile reads a settings file; a missing file is an empty document.
var osReadFile = func(path string) ([]byte, error) {
	content, err := os.ReadFile(path)
	if err == nil || os.IsNotExist(err) {
		return content, nil
	}
	return nil, fmt.Errorf("read json file %q: %w", path, err)
}

// mergeJSONFileToleratingMalformed merges overlay into the settings file at
// path. A document the merge reports as malformed JSON is left untouched and
// the call succeeds with no change. When the comment-preserving merge
// refuses, its error is stored in *fallback and the merge for the path's
// extension is tried instead.
func mergeJSONFileToleratingMalformed(path string, overlay []byte, fallback *error) (filemerge.WriteResult, error) {
	written, err := mergeJSONFile(path, overlay, fallback)
	if err != nil && isMalformedJSON(err) {
		return filemerge.WriteResult{}, nil
	}
	return written, err
}

func mergeJSONFile(path string, overlay []byte, fallback *error) (filemerge.WriteResult, error) {
	base, err := osReadFile(path)
	if err != nil {
		return filemerge.WriteResult{}, err
	}
	merged, err := filemerge.MergeJSONCObjects(base, overlay)
	if err != nil {
		*fallback = err
		merged, err = filemerge.MergeJSONObjectsForPath(path, base, overlay)
		if err != nil {
			return filemerge.WriteResult{}, err
		}
	}
	return filemerge.WriteFileAtomic(path, merged, filemerge.ExistingFileMode(path, managedFileMode))
}

func isMalformedJSON(err error) bool {
	text := err.Error()
	return strings.Contains(text, malformedCharacter) || strings.Contains(text, malformedTruncation)
}
