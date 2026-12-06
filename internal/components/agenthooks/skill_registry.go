package agenthooks

import (
	"fmt"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
)

const promptSubmitEvent = "UserPromptSubmit"

// retiredRefreshCommands are the per-prompt skill-registry refresh commands
// earlier releases installed.
var retiredRefreshCommands = map[string]bool{
	`lsh skill-registry refresh --quiet --no-gitignore --cwd "${CLAUDE_PROJECT_DIR:-$PWD}" || true`: true,
	`lsh skill-registry refresh --quiet --no-gitignore --cwd "$PWD" || true`:                        true,
}

// RetireSkillRegistryHook removes the retired skill-registry refresh hook
// from the Claude Code settings file.
func RetireSkillRegistryHook(homeDir string, adapter agents.Adapter) (Result, error) {
	path := claudeSettingsPath(homeDir, adapter)
	if path == "" {
		return Result{}, nil
	}
	doc, parseErr, err := loadSettings(path)
	if err != nil || doc.missing {
		return Result{}, err
	}
	if parseErr != nil {
		return Result{}, fmt.Errorf("parse hook settings %q: %w", path, parseErr)
	}

	hooks, ok := doc.root["hooks"].(map[string]any)
	if !ok {
		return doc.unchanged(), nil
	}
	groups, ok := hooks[promptSubmitEvent].([]any)
	if !ok {
		return doc.unchanged(), nil
	}
	kept, dropped := withoutRetiredRefresh(groups)
	if !dropped {
		return doc.unchanged(), nil
	}
	if len(kept) == 0 {
		delete(hooks, promptSubmitEvent)
	} else {
		hooks[promptSubmitEvent] = kept
	}

	content, rewriteErr, err := doc.encode(hooks)
	if err != nil {
		return Result{}, err
	}
	if rewriteErr != nil {
		return Result{}, fmt.Errorf("rewrite hook settings %q: %w", path, rewriteErr)
	}
	return doc.save(content)
}

// withoutRetiredRefresh drops the retired commands from the groups, and the
// groups they leave without hooks.
func withoutRetiredRefresh(groups []any) (kept []any, dropped bool) {
	for _, group := range groups {
		hooks, ok := hooksOf(group)
		if !ok {
			kept = append(kept, group)
			continue
		}
		remaining := make([]any, 0, len(hooks))
		for _, hook := range hooks {
			if command, ok := commandOf(hook); ok && retiredRefreshCommands[command] {
				dropped = true
				continue
			}
			remaining = append(remaining, hook)
		}
		if len(remaining) == 0 {
			if len(hooks) == 0 {
				kept = append(kept, group)
			}
			continue
		}
		group.(map[string]any)["hooks"] = remaining
		kept = append(kept, group)
	}
	return kept, dropped
}
