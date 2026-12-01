package cli

import (
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

// Claude Code is the only agent leash manages: every other agent ID, however
// it was named by an older release, is an unsupported --agent value.
func TestRetiredAgentIDsAreRejected(t *testing.T) {
	for _, id := range []string{
		"cursor", "kiro-ide", "kimi", "qwen-code", "windsurf", "kilocode",
		"vscode-copilot", "github-copilot-cli", "openclaw", "trae-ide", "hermes", "conductor",
	} {
		want := `unsupported agent "` + id + `" (valid: claude-code)`
		t.Run(id, func(t *testing.T) {
			if _, err := asAgentIDs([]string{id}); err == nil || err.Error() != want {
				t.Fatalf("asAgentIDs(%q) error = %v, want %q", id, err, want)
			}
			if _, err := NormalizeInstallFlags(InstallFlags{Agents: []string{id}}, system.DetectionResult{}); err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("NormalizeInstallFlags(--agent %s) error = %v, want it to contain %q", id, err, want)
			}
		})
	}
}

func TestClaudeCodeAgentIDIsAccepted(t *testing.T) {
	ids, err := asAgentIDs([]string{"claude-code"})
	if err != nil || len(ids) != 1 || string(ids[0]) != "claude-code" {
		t.Fatalf("asAgentIDs(claude-code) = %v, %v", ids, err)
	}
}
