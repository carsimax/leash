package reviewassets

import (
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

const (
	modelPlaceholder  = "{{CLAUDE_MODEL}}"
	effortPlaceholder = "{{CLAUDE_EFFORT_FRONTMATTER}}"
	markdownSuffix    = ".md"

	codeGraphSectionID     = "codegraph-guidance"
	languageSectionID      = "agent-language-contract"
	languageContractAsset  = "generic/agent-language-contract.md"
	engramToolReplacement  = "mcp__engram__${1}, mcp__plugin_engram_engram__${1}"
	engramToolPlaceholder  = `\{\{ENGRAM_TOOL_PREFIX\}\}([A-Za-z0-9_]+)`
	effortFrontmatterLabel = "effort: "
)

// engramTool matches one Engram tool reference in an agent template. Each is
// granted under both names the server can be registered with: the user-scope
// MCP server and the plugin.
var engramTool = regexp.MustCompile(engramToolPlaceholder)

// claudeModelResolver is the optional adapter method that turns a model alias
// into the identifier the runtime expects.
type claudeModelResolver interface {
	ClaudeModelID(model.ClaudeModelAlias) string
}

// renderNativeAgent returns the exact bytes the installer writes for the
// embedded agent template name.
func renderNativeAgent(adapter agents.Adapter, name string, opts InstallOptions) (string, error) {
	source := path.Join(adapter.EmbeddedSubAgentsDir(), name)
	content, err := assets.Read(source)
	if err != nil {
		return "", fmt.Errorf("read native agent %s: %w", source, err)
	}
	if resolver, ok := adapter.(claudeModelResolver); ok {
		content = renderModel(content, resolver, strings.TrimSuffix(name, markdownSuffix), opts)
	}
	content = engramTool.ReplaceAllString(content, engramToolReplacement)
	if strings.HasSuffix(name, markdownSuffix) {
		content = renderManagedSections(content, adapter.Agent(), opts.CodeGraphGuidanceMarkdown)
	}
	return content, nil
}

// renderModel fills the model and effort frontmatter for role. Without an
// effort to state, the placeholder's whole line goes, so the frontmatter
// keeps no blank line.
func renderModel(content string, resolver claudeModelResolver, role string, opts InstallOptions) string {
	assignment := model.ResolveClaudeAssignment(opts.ClaudeModelAssignments, opts.ClaudePhaseAssignments, role)
	content = strings.ReplaceAll(content, modelPlaceholder, resolver.ClaudeModelID(assignment.Model))

	effort := ""
	if assignment.Effort != model.ClaudeEffortDefault && model.ClaudeEffortAllowedForModel(assignment.Model, assignment.Effort) {
		effort = effortFrontmatterLabel + string(assignment.Effort)
	}
	if effort == "" {
		content = strings.ReplaceAll(content, effortPlaceholder+"\r\n", "")
		content = strings.ReplaceAll(content, effortPlaceholder+"\n", "")
	}
	return strings.ReplaceAll(content, effortPlaceholder, effort)
}

// renderManagedSections appends the managed blocks of a Markdown agent in
// their fixed order: CodeGraph guidance (with its tool grant), the language
// contract, the remote authorization boundary.
func renderManagedSections(content string, agent model.AgentID, guidance string) string {
	content = InjectCodeGraphToolGrant(content, agent, guidance)
	if strings.TrimSpace(guidance) != "" {
		content = filemerge.InjectMarkdownSection(content, codeGraphSectionID, guidance)
	}
	language := strings.TrimSpace(assets.MustRead(languageContractAsset))
	content = filemerge.InjectMarkdownSection(content, languageSectionID, language)
	return agentguidance.InjectRemoteAuthorization(content)
}
