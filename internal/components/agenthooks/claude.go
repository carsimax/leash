package agenthooks

import (
	"fmt"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
)

// Commands of the managed hooks the doctor looks for.
const (
	GuardPreToolCommand  = "lsh guard pre-tool"
	GuardPostToolCommand = "lsh guard post-tool"
	GuardPromptCommand   = "lsh guard prompt"
	SessionStartCommand  = "lsh session start"
	SessionEndCommand    = "lsh session end"
)

const (
	sessionStartMatcher = "startup|resume|clear|compact"
	guardToolMatcher    = "Bash|Read|Edit|Write|MultiEdit|NotebookEdit|Grep|Glob|LS|Agent|Task"
)

// managedHook is one hook lsh keeps in the settings file.
type managedHook struct {
	event   string
	matcher string
	command string
	timeout int
}

func retainedHooks(adapter agents.Adapter) []managedHook {
	stopHook := "lsh review stop-hook --agent " + string(adapter.Agent())
	return []managedHook{
		{"Stop", "", stopHook, 60},
		{"SessionStart", sessionStartMatcher, stopHook, 30},
		{"SessionStart", sessionStartMatcher, SessionStartCommand, 30},
		{"SessionEnd", "", SessionEndCommand, 10},
		{"PreToolUse", guardToolMatcher, GuardPreToolCommand, 10},
		{"PostToolUse", "", GuardPostToolCommand, 10},
		{"UserPromptSubmit", "", GuardPromptCommand, 10},
	}
}

// InstallRetainedClaudeHooks adds the managed hooks to the Claude Code
// settings file, keeping every other hook and setting.
func InstallRetainedClaudeHooks(homeDir string, adapter agents.Adapter) (Result, error) {
	path := claudeSettingsPath(homeDir, adapter)
	if path == "" {
		return Result{}, nil
	}
	doc, parseErr, err := loadSettings(path)
	if err != nil {
		return Result{}, err
	}
	if parseErr != nil {
		return Result{}, fmt.Errorf("parse Claude settings %q: %w", path, parseErr)
	}

	hooks := map[string]any{}
	if existing, present := doc.root["hooks"]; present {
		object, ok := existing.(map[string]any)
		if !ok {
			return Result{}, fmt.Errorf("Claude settings %q has unsupported hooks shape: want object", path)
		}
		hooks = object
	}

	changed := false
	for _, hook := range retainedHooks(adapter) {
		groups, ok := hooks[hook.event].([]any)
		if _, present := hooks[hook.event]; present && !ok {
			return Result{}, fmt.Errorf("Claude settings %q has unsupported hooks.%s shape: want array", path, hook.event)
		}
		updated, hookChanged := hook.ensureIn(groups)
		if hookChanged {
			hooks[hook.event] = updated
			changed = true
		}
	}
	if !changed {
		return doc.unchanged(), nil
	}

	content, rewriteErr, err := doc.encode(hooks)
	if err != nil {
		return Result{}, err
	}
	if rewriteErr != nil {
		return Result{}, fmt.Errorf("rewrite Claude settings %q: %w", path, rewriteErr)
	}
	return doc.save(content)
}

// ensureIn makes the event's groups hold the hook under its matcher. The
// first group that already runs the command only has its matcher refreshed.
func (h managedHook) ensureIn(groups []any) ([]any, bool) {
	for _, group := range groups {
		if !groupRuns(group, h.command) {
			continue
		}
		object := group.(map[string]any)
		if current, ok := object["matcher"].(string); ok && current == h.matcher {
			return groups, false
		}
		object["matcher"] = h.matcher
		return groups, true
	}
	return append(groups, map[string]any{
		"matcher": h.matcher,
		"hooks": []any{map[string]any{
			"type":    "command",
			"command": h.command,
			"timeout": h.timeout,
		}},
	}), true
}

func groupRuns(group any, command string) bool {
	hooks, ok := hooksOf(group)
	if !ok {
		return false
	}
	for _, hook := range hooks {
		if current, ok := commandOf(hook); ok && current == command {
			return true
		}
	}
	return false
}
