package engram

import (
	"os"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
)

func TestInjectClaudeRuleSwitchesFullToSlimOnVersionChange(t *testing.T) {
	home := t.TempDir()
	mockEngramLookPath(t, "/opt/homebrew/bin/engram", "")
	nl := func(s string) string {
		if strings.HasSuffix(s, "\n") {
			return s
		}
		return s + "\n"
	}
	for _, tc := range []struct{ version, want string }{
		{"engram 1.0.0", nl(protocolFull())},
		{"engram 3.7.2", nl(protocolSlim())},
	} {
		if _, err := InjectWithOptions(home, claudeAdapter(), InjectOptions{Version: tc.version}); err != nil {
			t.Fatalf("%s: %v", tc.version, err)
		}
		got, err := os.ReadFile(claude.RulePath(home, claude.RuleEngram))
		if err != nil || string(got) != tc.want {
			t.Fatalf("%s: rule mismatch (err=%v, %d vs %d bytes)", tc.version, err, len(got), len(tc.want))
		}
		if prompt, err := os.ReadFile((&claude.Adapter{}).SystemPromptFile(home)); err == nil && strings.Contains(string(prompt), "engram-protocol") {
			t.Fatalf("%s: CLAUDE.md holds a protocol marker", tc.version)
		}
	}
}
