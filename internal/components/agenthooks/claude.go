package agenthooks

import (
	"fmt"
	"os"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// InstallRetainedClaudeHooks installs review hooks independently of SDD.
func InstallRetainedClaudeHooks(homeDir string, adapter agents.Adapter) (Result, error) {
	if adapter.Agent() != model.AgentClaudeCode {
		return Result{}, nil
	}
	path := adapter.SettingsPath(homeDir)
	if path == "" {
		return Result{}, nil
	}
	var data []byte
	info, err := os.Lstat(path)
	if err != nil && !os.IsNotExist(err) {
		return Result{}, err
	}
	if err == nil {
		if !info.Mode().IsRegular() {
			return Result{}, fmt.Errorf("hook settings %q is not a regular file", path)
		}
		if data, err = os.ReadFile(path); err != nil {
			return Result{}, err
		}
	}
	root, err := decodeHookSettings(data)
	if err != nil {
		return Result{}, fmt.Errorf("parse Claude settings %q: %w", path, err)
	}
	raw, exists := root["hooks"]
	hooks, ok := raw.(map[string]any)
	if exists && !ok {
		return Result{}, fmt.Errorf("Claude settings %q has unsupported hooks shape: want object", path)
	}
	if !ok {
		hooks = map[string]any{}
	}
	command := fmt.Sprintf("lsh review stop-hook --agent %s", adapter.Agent())
	entries := []struct {
		key, matcher, command string
		timeout               int
		async                 bool
	}{
		{"Stop", "", command, 60, false},
		{"SessionStart", "startup|resume|clear|compact", command, 30, false},
		{"SessionStart", "startup|resume|clear|compact", SessionStartCommand, 30, false},
		{"SessionEnd", "", SessionEndCommand, 10, false},
		{"PreToolUse", "Bash|Read|Edit|Write|MultiEdit|NotebookEdit|Grep|Glob|LS|Agent|Task", GuardPreToolCommand, 10, false},
		{"PostToolUse", "", GuardPostToolCommand, 10, false},
		{"UserPromptSubmit", "", GuardPromptCommand, 10, false},
	}
	changed := false
	for _, e := range entries {
		raw, exists := hooks[e.key]
		list, ok := raw.([]any)
		if exists && !ok {
			return Result{}, fmt.Errorf("Claude settings %q has unsupported hooks.%s shape: want array", path, e.key)
		}
		if entry := claudeHookEntryWith(list, e.command); entry != nil {
			// Refresh a managed entry written by an older leash in place.
			if entry["matcher"] != e.matcher {
				entry["matcher"] = e.matcher
				changed = true
			}
			continue
		}
		hook := map[string]any{"type": "command", "command": e.command, "timeout": e.timeout}
		if e.async {
			hook["async"] = true
		}
		hooks[e.key] = append(list, map[string]any{"matcher": e.matcher, "hooks": []any{hook}})
		changed = true
	}
	if !changed {
		return Result{Files: []string{path}}, nil
	}
	out, err := encodeHookSettings(data, root, hooks)
	if err != nil {
		return Result{}, fmt.Errorf("rewrite Claude settings %q: %w", path, err)
	}
	wr, err := filemerge.WriteFileAtomic(path, out, 0644)
	if err != nil {
		return Result{}, err
	}
	return Result{Changed: wr.Changed, Files: []string{path}}, nil
}

// GuardPreToolCommand is the PreToolUse guard command; uninstall removes the same string.
const (
	GuardPreToolCommand  = "lsh guard pre-tool"
	GuardPostToolCommand = "lsh guard post-tool"
	GuardPromptCommand   = "lsh guard prompt"
	SessionStartCommand  = "lsh session start"
	SessionEndCommand    = "lsh session end"
)

// claudeHookEntryWith returns the matcher entry that runs command, or nil.
func claudeHookEntryWith(entries []any, command string) map[string]any {
	for _, entry := range entries {
		item, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		hooks, ok := item["hooks"].([]any)
		if !ok {
			continue
		}
		for _, hook := range hooks {
			h, ok := hook.(map[string]any)
			if ok && h["command"] == command {
				return item
			}
		}
	}
	return nil
}
