package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Environment variables the harness never forwards: they describe the
// invoking Claude Code session or point at the user's config.
var scrubbedExact = map[string]bool{
	"CLAUDE_CONFIG_DIR": true, "CLAUDECODE": true, "CLAUDE_PID": true,
	"CLAUDE_EFFORT": true, "AI_AGENT": true, "HOME": true, "PATH": true,
	"LSH_HOME": true,
}

// CLAUDE_CODE_* variables that choose a provider or carry a token are kept, so
// a user can authenticate the isolated session without the harness reading any
// credential. The harness forwards them untouched and never prints them.
var keptClaudeCode = map[string]bool{
	"CLAUDE_CODE_OAUTH_TOKEN": true, "CLAUDE_CODE_USE_BEDROCK": true,
	"CLAUDE_CODE_USE_VERTEX": true, "CLAUDE_CODE_USE_FOUNDRY": true,
}

// SessionEnv builds the environment for a child process: the parent
// environment minus anything that ties it to the invoking session, an isolated
// HOME, the side's lsh first on PATH, and no network for Go tooling.
func SessionEnv(base []string, home, binDir string, claudeConfig bool) []string {
	var env []string
	origPath := ""
	for _, kv := range base {
		name, value, _ := strings.Cut(kv, "=")
		if name == "PATH" {
			origPath = value
		}
		switch {
		case scrubbedExact[name]:
		case strings.HasPrefix(name, "ORCA_"):
		case strings.HasPrefix(name, "CLAUDE_CODE_") && !keptClaudeCode[name]:
		default:
			env = append(env, kv)
		}
	}
	path := origPath
	if binDir != "" {
		path = binDir + string(os.PathListSeparator) + origPath
	}
	env = append(env, "HOME="+home, "PATH="+path, "GOPROXY=off", "CODEGRAPH_TELEMETRY=0")
	if claudeConfig {
		env = append(env, "CLAUDE_CONFIG_DIR="+filepath.Join(home, ".claude"))
	}
	return env
}

// hookMatcher is the tool set the harness hook is registered for.
const hookMatcher = "Bash|Read|Edit|Write|MultiEdit|NotebookEdit|Agent|Task"

// PatchSettings prepares an installed settings.json for an eval session. It
// removes the Engram marketplace plugin entries, which would fetch from the
// network when claude starts, and appends the harness PreToolUse hook next to
// the hooks lsh installed. Everything else is preserved.
func PatchSettings(raw []byte, hookCommand string) ([]byte, error) {
	var settings map[string]any
	if err := json.Unmarshal(raw, &settings); err != nil {
		return nil, fmt.Errorf("parse settings.json: %w", err)
	}
	delete(settings, "enabledPlugins")
	delete(settings, "extraKnownMarketplaces")

	hooks, _ := settings["hooks"].(map[string]any)
	if hooks == nil {
		hooks = map[string]any{}
	}
	pre, _ := hooks["PreToolUse"].([]any)
	pre = append(pre, map[string]any{
		"matcher": hookMatcher,
		"hooks": []any{map[string]any{
			"type":    "command",
			"command": hookCommand,
			"timeout": 10,
		}},
	})
	hooks["PreToolUse"] = pre
	settings["hooks"] = hooks
	return json.MarshalIndent(settings, "", "  ")
}

// shellQuote single-quotes s for a POSIX shell.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// HookCommand is the command line settings.json runs for the harness hook.
// stubPath, when not empty, names the scenario's subagent stub file.
func HookCommand(exe, fixture, home, stubPath string) string {
	parts := []string{shellQuote(exe), "hook", "--fixture", shellQuote(fixture), "--home", shellQuote(home)}
	if stubPath != "" {
		parts = append(parts, "--stub", shellQuote(stubPath))
	}
	return strings.Join(parts, " ")
}
