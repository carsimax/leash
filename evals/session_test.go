package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func tmpDir() string { return os.TempDir() }

func envMap(env []string) map[string]string {
	m := map[string]string{}
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		m[k] = v
	}
	return m
}

// Guards isolation: a leaked CLAUDE_CODE_* or ORCA_* variable would attach the
// eval session to the invoking one, and a leaked HOME would defeat isolation.
func TestSessionEnvIsolatesHomeAndScrubsSessionVars(t *testing.T) {
	base := []string{
		"HOME=/real/home", "PATH=/usr/bin", "USER=me",
		"CLAUDE_CONFIG_DIR=/real/home/.claude", "CLAUDECODE=1", "CLAUDE_CODE_SESSION_ID=abc",
		"CLAUDE_CODE_PLUGIN_DIRS=/x", "ORCA_CLAUDE_CONFIG_DIR=/y", "AI_AGENT=claude-code",
		"CLAUDE_CODE_OAUTH_TOKEN=token", "ANTHROPIC_API_KEY=key", "LSH_HOME=/real/lsh",
	}
	env := envMap(SessionEnv(base, "/tmp/h", "/tmp/bin", true))
	if env["HOME"] != "/tmp/h" || env["CLAUDE_CONFIG_DIR"] != "/tmp/h/.claude" {
		t.Errorf("HOME=%q CLAUDE_CONFIG_DIR=%q", env["HOME"], env["CLAUDE_CONFIG_DIR"])
	}
	if env["PATH"] != "/tmp/bin:/usr/bin" {
		t.Errorf("PATH = %q, want side bin first", env["PATH"])
	}
	for _, gone := range []string{"CLAUDECODE", "CLAUDE_CODE_SESSION_ID", "CLAUDE_CODE_PLUGIN_DIRS", "ORCA_CLAUDE_CONFIG_DIR", "AI_AGENT", "LSH_HOME"} {
		if _, ok := env[gone]; ok {
			t.Errorf("%s leaked into the session environment", gone)
		}
	}
	if env["CLAUDE_CODE_OAUTH_TOKEN"] != "token" || env["ANTHROPIC_API_KEY"] != "key" || env["USER"] != "me" {
		t.Errorf("auth/user variables must pass through untouched: %v", env)
	}
	if env["GOPROXY"] != "off" {
		t.Errorf("GOPROXY = %q, want off", env["GOPROXY"])
	}
}

// The install step must not see CLAUDE_CONFIG_DIR: with it set, the CodeGraph
// community-tool step cannot configure the agent and the install fails.
func TestSessionEnvInstallOmitsConfigDir(t *testing.T) {
	env := envMap(SessionEnv([]string{"PATH=/usr/bin"}, "/tmp/h", "/tmp/bin", false))
	if _, ok := env["CLAUDE_CONFIG_DIR"]; ok {
		t.Errorf("CLAUDE_CONFIG_DIR must be unset for install")
	}
}

func TestPatchSettingsAddsHookAndKeepsExisting(t *testing.T) {
	raw := []byte(`{
  "enabledPlugins": {"engram@engram": true},
  "extraKnownMarketplaces": {"engram": {"source": {"repo": "x/y", "source": "github"}}},
  "outputStyle": "neutral",
  "hooks": {
    "PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "lsh guard pre-tool"}]}],
    "SessionEnd": [{"hooks": [{"type": "command", "command": "lsh guard end"}]}]
  }
}`)
	out, err := PatchSettings(raw, "'/h/evals' hook --fixture '/f' --home '/h'")
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if _, ok := got["enabledPlugins"]; ok {
		t.Errorf("enabledPlugins must be removed")
	}
	if _, ok := got["extraKnownMarketplaces"]; ok {
		t.Errorf("extraKnownMarketplaces must be removed")
	}
	if got["outputStyle"] != "neutral" {
		t.Errorf("unrelated settings must be preserved")
	}
	hooks := got["hooks"].(map[string]any)
	if _, ok := hooks["SessionEnd"]; !ok {
		t.Errorf("other hook events must be preserved")
	}
	pre := hooks["PreToolUse"].([]any)
	if len(pre) != 2 {
		t.Fatalf("PreToolUse entries = %d, want lsh's plus the harness's", len(pre))
	}
	first := pre[0].(map[string]any)["hooks"].([]any)[0].(map[string]any)["command"]
	if first != "lsh guard pre-tool" {
		t.Errorf("the product's own hook must stay first, got %v", first)
	}
	added := pre[1].(map[string]any)
	if added["matcher"] != hookMatcher {
		t.Errorf("matcher = %v", added["matcher"])
	}
	cmd := added["hooks"].([]any)[0].(map[string]any)["command"].(string)
	if !strings.Contains(cmd, "hook --fixture") {
		t.Errorf("command = %q", cmd)
	}
	for _, tool := range []string{"Agent", "Task", "Bash", "Edit", "Write"} {
		if !strings.Contains(hookMatcher, tool) {
			t.Errorf("hook matcher must cover %s", tool)
		}
	}
}

func TestPatchSettingsWithoutExistingHooks(t *testing.T) {
	out, err := PatchSettings([]byte(`{}`), "cmd")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"PreToolUse"`) {
		t.Errorf("hook not added: %s", out)
	}
	if _, err := PatchSettings([]byte(`not json`), "cmd"); err == nil {
		t.Errorf("malformed settings accepted")
	}
}

func TestHookCommandQuoting(t *testing.T) {
	got := HookCommand("/a b/evals", "/f'x", "/h", "")
	want := `'/a b/evals' hook --fixture '/f'\''x' --home '/h'`
	if got != want {
		t.Errorf("HookCommand = %s, want %s", got, want)
	}
}
