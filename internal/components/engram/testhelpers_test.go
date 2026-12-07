package engram

import (
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
)

// claudeAdapter returns the Claude Code adapter used by engram tests.
func claudeAdapter() agents.Adapter {
	return claude.NewAdapter()
}
