// Package agenthooks owns runtime hook installation independent of optional components.
package agenthooks

import (
	"fmt"
	"os"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

type Result struct {
	Changed bool
	Files   []string
}

// retiredSkillRegistryCommands are the exact UserPromptSubmit commands older
// leash versions installed. The per-prompt refresh wrote .atl/ into every
// project, so sync now removes it; the session-start hook renders the table in
// memory instead.
var retiredSkillRegistryCommands = []string{
	`lsh skill-registry refresh --quiet --no-gitignore --cwd "${CLAUDE_PROJECT_DIR:-$PWD}" || true`,
	`lsh skill-registry refresh --quiet --no-gitignore --cwd "$PWD" || true`,
}

func retiredSkillRegistryCommand(command string) bool {
	for _, retired := range retiredSkillRegistryCommands {
		if command == retired {
			return true
		}
	}
	return false
}

// RetireSkillRegistryHook removes the retired per-prompt skill-registry refresh
// from Claude settings. Only the exact commands leash installed are removed;
// every other hook stays, and a missing file or a clean file is left untouched.
func RetireSkillRegistryHook(homeDir string, adapter agents.Adapter) (Result, error) {
	if adapter.Agent() != model.AgentClaudeCode {
		return Result{}, nil
	}
	path := adapter.SettingsPath(homeDir)
	if path == "" {
		return Result{}, nil
	}
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return Result{}, nil
	}
	if err != nil {
		return Result{}, err
	}
	if !info.Mode().IsRegular() {
		return Result{}, fmt.Errorf("hook settings %q is not a regular file", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Result{}, err
	}
	root, err := decodeHookSettings(data)
	if err != nil {
		return Result{}, fmt.Errorf("parse hook settings %q: %w", path, err)
	}
	hooks, ok := root["hooks"].(map[string]any)
	if !ok {
		return Result{Files: []string{path}}, nil
	}
	const event = "UserPromptSubmit"
	entries, ok := hooks[event].([]any)
	if !ok {
		return Result{Files: []string{path}}, nil
	}
	changed := false
	kept := make([]any, 0, len(entries))
	for _, entry := range entries {
		item, ok := entry.(map[string]any)
		list, hasList := item["hooks"].([]any)
		if !ok || !hasList {
			kept = append(kept, entry)
			continue
		}
		keptHooks := make([]any, 0, len(list))
		for _, hook := range list {
			h, ok := hook.(map[string]any)
			if command, _ := h["command"].(string); ok && retiredSkillRegistryCommand(command) {
				changed = true
				continue
			}
			keptHooks = append(keptHooks, hook)
		}
		if len(keptHooks) == 0 {
			continue
		}
		item["hooks"] = keptHooks
		kept = append(kept, item)
	}
	if !changed {
		return Result{Files: []string{path}}, nil
	}
	if len(kept) == 0 {
		delete(hooks, event)
	} else {
		hooks[event] = kept
	}
	out, err := encodeHookSettings(data, root, hooks)
	if err != nil {
		return Result{}, fmt.Errorf("rewrite hook settings %q: %w", path, err)
	}
	wr, err := filemerge.WriteFileAtomic(path, out, 0o644)
	if err != nil {
		return Result{}, err
	}
	return Result{Changed: wr.Changed, Files: []string{path}}, nil
}
