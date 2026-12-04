package engram

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
)

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Break: reporting configured from the wrong file or key (settings.json mcpServers, a
// differently named server, a disabled plugin), or ignoring the plugin route.
func TestClaudeEngramConfigured(t *testing.T) {
	cases := []struct {
		name     string
		userCfg  string
		settings string
		want     bool
	}{
		{"nothing installed", "", "", false},
		{"unrelated MCP server only", `{"mcpServers":{"codegraph":{"command":"codegraph"}}}`, "", false},
		{"engram MCP server in the user registry", `{"mcpServers":{"engram":{"command":"engram"}}}`, "", true},
		{"engram plugin enabled", "", `{"enabledPlugins":{"engram@engram":true}}`, true},
		{"engram plugin disabled", "", `{"enabledPlugins":{"engram@engram":false}}`, false},
		{"malformed user registry", `{not json`, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			if tc.userCfg != "" {
				writeTestFile(t, claude.UserConfigPath(home), tc.userCfg)
			}
			if tc.settings != "" {
				writeTestFile(t, filepath.Join(home, ".claude", "settings.json"), tc.settings)
			}
			if got := ClaudeEngramConfigured(home); got != tc.want {
				t.Fatalf("ClaudeEngramConfigured() = %v, want %v", got, tc.want)
			}
		})
	}
}

// Break: writing the always-loaded rule when Engram is not configured, or leaving a
// stale rule behind after the tool went away.
func TestDeliverClaudeEngramRuleFollowsConfiguration(t *testing.T) {
	t.Run("not configured writes nothing", func(t *testing.T) {
		home := t.TempDir()
		changed, files, err := deliverClaudeEngramRule(home, "protocol")
		if err != nil || changed || len(files) != 0 {
			t.Fatalf("deliver = %v, %v, %v; want a no-op", changed, files, err)
		}
		if _, err := os.Stat(claude.RulePath(home, claude.RuleEngram)); !os.IsNotExist(err) {
			t.Fatalf("rule written without Engram configured: %v", err)
		}
	})
	t.Run("not configured retires a stale rule", func(t *testing.T) {
		home := t.TempDir()
		writeTestFile(t, claude.RulePath(home, claude.RuleEngram), "old\n")
		changed, files, err := deliverClaudeEngramRule(home, "protocol")
		if err != nil || !changed || len(files) != 1 || files[0] != claude.RulePath(home, claude.RuleEngram) {
			t.Fatalf("deliver = %v, %v, %v", changed, files, err)
		}
		if _, err := os.Stat(claude.RulePath(home, claude.RuleEngram)); !os.IsNotExist(err) {
			t.Fatalf("stale rule kept: %v", err)
		}
	})
	t.Run("configured writes the protocol", func(t *testing.T) {
		home := t.TempDir()
		writeTestFile(t, claude.UserConfigPath(home), `{"mcpServers":{"engram":{"command":"engram"}}}`)
		changed, files, err := deliverClaudeEngramRule(home, "protocol")
		if err != nil || !changed || len(files) != 1 {
			t.Fatalf("deliver = %v, %v, %v", changed, files, err)
		}
		got, err := os.ReadFile(claude.RulePath(home, claude.RuleEngram))
		if err != nil || string(got) != "protocol\n" {
			t.Fatalf("rule = %q, %v", got, err)
		}
	})
}
