package reviewassets

import (
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

const (
	codeGraphToolGrant = "mcp__codegraph__codegraph_explore"
	toolsKey           = "tools:"
	frontmatterFence   = "\n---\n"
)

// InjectCodeGraphToolGrant adds the CodeGraph explore tool to the tools
// allowlist in the frontmatter of a Claude Code agent, when there is guidance
// telling the agent to use it. Everything before the first "---" line that
// follows a newline counts as frontmatter, and only the first tools line is
// considered. An agent with an empty allowlist stays tool-free.
func InjectCodeGraphToolGrant(prompt string, agentID model.AgentID, guidance string) string {
	if strings.TrimSpace(guidance) == "" || agentID != model.AgentClaudeCode {
		return prompt
	}
	fence := strings.Index(prompt, frontmatterFence)
	if fence < 0 {
		return prompt
	}
	lines := strings.Split(prompt[:fence], "\n")
	for i, line := range lines {
		value, isTools := strings.CutPrefix(line, toolsKey)
		if !isTools {
			continue
		}
		value = strings.TrimSpace(value)
		if value == "" || value == "[]" || strings.Contains(line, codeGraphToolGrant) {
			return prompt
		}
		lines[i] = line + ", " + codeGraphToolGrant
		return strings.Join(lines, "\n") + prompt[fence:]
	}
	return prompt
}
