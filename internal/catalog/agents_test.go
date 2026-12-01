package catalog

import (
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

func TestAllAgentsIsClaudeCodeOnly(t *testing.T) {
	agents := AllAgents()
	if len(agents) != 1 {
		t.Fatalf("AllAgents() = %v, want only claude-code", agents)
	}

	claude := agents[0]
	if claude.ID != model.AgentClaudeCode || claude.Name != "Claude Code" || claude.Tier != model.TierFull || claude.ConfigPath != "~/.claude" {
		t.Fatalf("AllAgents()[0] = %+v, want the Claude Code entry", claude)
	}
}

func TestIsSupportedAgentRejectsRetiredAgents(t *testing.T) {
	if !IsSupportedAgent(model.AgentClaudeCode) {
		t.Fatalf("IsSupportedAgent(%q) = false, want true", model.AgentClaudeCode)
	}
	for _, id := range []string{
		"cursor", "kiro-ide", "kimi", "qwen-code", "windsurf", "kilocode",
		"vscode-copilot", "github-copilot-cli", "openclaw", "trae-ide", "hermes", "conductor",
	} {
		if IsSupportedAgent(model.AgentID(id)) {
			t.Fatalf("IsSupportedAgent(%q) = true, want false", id)
		}
	}
}
