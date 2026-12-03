package reviewassets

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/mutationjournal"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// NativeAgentManifest is an explicit allowlist: never enumerate the embedded agents directory.
//
// Review lenses and the refuter run as `claude -p` reviewers configured by the
// saved review role assignments, so no review-* agent files ship.
var NativeAgentManifest = map[model.AgentID][]string{
	model.AgentClaudeCode: {"lsh-explore.md", "lsh-fix.md", "lsh-verify.md", "lsh-work.md", "lsh-judge-a.md", "lsh-judge-b.md"},
}

// retiredNativeAgents lists agent files an older install wrote and the
// installer now removes when the ownership ledger proves they are unmodified.
var retiredNativeAgents = map[model.AgentID][]string{
	model.AgentClaudeCode: {"review-readability.md", "review-refuter.md", "review-reliability.md", "review-resilience.md", "review-risk.md"},
}

// NativeAgentsSupported reports whether the native agent installer handles a
// runtime.
func NativeAgentsSupported(agent model.AgentID) bool {
	_, installs := NativeAgentManifest[agent]
	return installs
}

// NativeAgentFileNames lists every agent file the installer may write or
// remove for a runtime (retired agents included), so a caller can snapshot all
// of them before it runs.
func NativeAgentFileNames(agent model.AgentID) []string {
	return append(append([]string(nil), NativeAgentManifest[agent]...), retiredNativeAgents[agent]...)
}

type InstallOptions struct {
	ClaudeModelAssignments    map[string]model.ClaudeModelAlias
	ClaudePhaseAssignments    map[string]model.ClaudePhaseAssignment
	CodeGraphGuidanceMarkdown string
	// SkipThemes leaves custom themes alone: Claude Code loads them only from the global config.
	SkipThemes bool
}
type InstallResult struct {
	Changed bool
	Files   []string
	Skipped []string
}

var engramToolPlaceholder = regexp.MustCompile(`\{\{ENGRAM_TOOL_PREFIX\}\}([A-Za-z0-9_]+)`)

type claudeModelResolver interface {
	ClaudeModelID(model.ClaudeModelAlias) string
}

// InstallNativeAgents installs the ODD worker and Judgment Day native agents and
// retires the review agents older installs wrote.
// It never removes legacy SDD files or user-owned agents.
func InstallNativeAgents(home string, adapter agents.Adapter, opts InstallOptions) (InstallResult, error) {
	if !NativeAgentsSupported(adapter.Agent()) {
		return InstallResult{}, fmt.Errorf("unsupported native agent runtime: %s", adapter.Agent())
	}
	names := NativeAgentManifest[adapter.Agent()]
	dir := adapter.SubAgentsDir(home)
	if dir == "" {
		return InstallResult{}, fmt.Errorf("empty native agents directory")
	}
	// Render all inputs before touching the target so missing embedded assets do not partially install.
	rendered := make(map[string]string, len(names))
	for _, name := range names {
		content, err := renderNativeAgent(adapter, name, opts)
		if err != nil {
			return InstallResult{}, err
		}
		rendered[name] = content
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return InstallResult{}, fmt.Errorf("create native agents directory: %w", err)
	}
	ledgerFile := ledgerPath(dir)
	journal := mutationjournal.New(dir)
	// The ledger is captured first; no agent mutation may precede its snapshot.
	if err := journal.Capture(ledgerFile); err != nil {
		return InstallResult{}, fmt.Errorf("capture ownership ledger: %w", err)
	}
	retired := retiredNativeAgents[adapter.Agent()]
	ledger, ledgerExists, err := readOwnership(ledgerFile, append(append([]string(nil), names...), retired...))
	if err != nil {
		return InstallResult{}, err
	}
	type candidate struct {
		name, path    string
		data          []byte
		exists, owned bool
	}
	candidates := make([]candidate, 0, len(names))
	result := InstallResult{}
	for _, name := range names {
		path := filepath.Join(dir, name)
		if err := journal.Validate(path); err != nil {
			return result, err
		}
		if err := journal.Capture(path); err != nil {
			return result, fmt.Errorf("capture native agent %s: %w", name, err)
		}
		data, exists, err := nativeFile(path)
		if err != nil {
			return result, err
		}
		expected, known := ledger.Files[name]
		owned := exists && known && installedHash(data) == expected
		if exists && !owned {
			result.Skipped = append(result.Skipped, path)
		}
		candidates = append(candidates, candidate{name: name, path: path, data: data, exists: exists, owned: owned})
	}
	rollback := func(err error) (InstallResult, error) {
		return InstallResult{Skipped: result.Skipped}, errors.Join(err, journal.Restore())
	}
	// A legacy installation with every candidate skipped has no owned bytes
	// to record. Do not create a ledger merely because it was absent.
	ledgerChanged := false
	for _, c := range candidates {
		if c.exists && !c.owned {
			continue
		}
		desired := []byte(rendered[c.name])
		if !c.exists || string(c.data) != string(desired) {
			if _, err := journal.WriteWithMode(c.path, desired, 0o644); err != nil {
				return rollback(fmt.Errorf("write native agent %s: %w", c.name, err))
			}
			result.Changed = true
			result.Files = append(result.Files, c.path)
		}
		// Hash the bytes at the installed destination rather than the template.
		actual, err := os.ReadFile(c.path)
		if err != nil {
			return rollback(fmt.Errorf("read installed agent %s: %w", c.name, err))
		}
		if string(actual) != string(desired) {
			return rollback(fmt.Errorf("native agent changed after write: %s", c.path))
		}
		hash := installedHash(actual)
		if ledger.Files[c.name] != hash {
			ledger.Files[c.name] = hash
			ledgerChanged = true
		}
	}
	// Retire agents the installer no longer ships: remove a file only while it
	// still matches the hash this installer recorded, keep user-edited copies,
	// and stop tracking the name either way.
	for _, name := range retired {
		path := filepath.Join(dir, name)
		expected, known := ledger.Files[name]
		if !known {
			continue
		}
		if err := journal.Validate(path); err != nil {
			return rollback(err)
		}
		if err := journal.Capture(path); err != nil {
			return rollback(fmt.Errorf("capture retired native agent %s: %w", name, err))
		}
		data, exists, err := nativeFile(path)
		if err != nil {
			return rollback(err)
		}
		if exists && installedHash(data) == expected {
			if _, err := journal.Remove(path); err != nil {
				return rollback(fmt.Errorf("remove retired native agent %s: %w", name, err))
			}
			result.Changed = true
			result.Files = append(result.Files, path)
		}
		delete(ledger.Files, name)
		ledgerChanged = true
	}
	if ledgerChanged && len(ledger.Files) == 0 && ledgerExists {
		// Every entry belonged to a retired agent: an empty ledger owns nothing.
		if _, err := journal.Remove(ledgerFile); err != nil {
			return rollback(fmt.Errorf("remove ownership ledger: %w", err))
		}
		result.Changed = true
		result.Files = append(result.Files, ledgerFile)
	} else if ledgerChanged {
		encoded, err := json.MarshalIndent(ledger, "", "  ")
		if err != nil {
			return rollback(fmt.Errorf("encode ownership ledger: %w", err))
		}
		encoded = append(encoded, '\n')
		if _, err := journal.WriteWithMode(ledgerFile, encoded, 0o644); err != nil {
			return rollback(fmt.Errorf("write ownership ledger: %w", err))
		}
		result.Changed = true
		result.Files = append(result.Files, ledgerFile)
	}
	if opts.SkipThemes {
		return result, nil
	}
	themes, err := InstallThemes(home, adapter)
	if err != nil {
		return rollback(err)
	}
	result.Changed = result.Changed || themes.Changed
	result.Files = append(result.Files, themes.Files...)
	return result, nil
}

// renderNativeAgent renders one embedded native agent for adapter exactly as
// the installer writes it.
func renderNativeAgent(adapter agents.Adapter, name string, opts InstallOptions) (string, error) {
	path := adapter.EmbeddedSubAgentsDir() + "/" + name
	source, err := assets.Read(path)
	if err != nil {
		return "", fmt.Errorf("read native agent %s: %w", path, err)
	}
	content := source
	if strings.HasPrefix(name, "lsh-judge-") {
		content = replaceJudgmentSection(content, JudgmentDayReviewerContract())
	}
	phase := strings.TrimSuffix(name, ".md")
	if cmr, ok := adapter.(claudeModelResolver); ok {
		assignment := model.ResolveClaudeAssignment(opts.ClaudeModelAssignments, opts.ClaudePhaseAssignments, phase)
		content = strings.ReplaceAll(content, "{{CLAUDE_MODEL}}", cmr.ClaudeModelID(assignment.Model))
		effort := ""
		if assignment.Effort != model.ClaudeEffortDefault && model.ClaudeEffortAllowedForModel(assignment.Model, assignment.Effort) {
			effort = "effort: " + string(assignment.Effort)
		}
		if effort == "" {
			content = strings.ReplaceAll(content, "{{CLAUDE_EFFORT_FRONTMATTER}}\r\n", "")
			content = strings.ReplaceAll(content, "{{CLAUDE_EFFORT_FRONTMATTER}}\n", "")
		}
		content = strings.ReplaceAll(content, "{{CLAUDE_EFFORT_FRONTMATTER}}", effort)
	}
	content = engramToolPlaceholder.ReplaceAllString(content, "mcp__engram__$1, mcp__plugin_engram_engram__$1")
	if filepath.Ext(name) == ".md" {
		content = InjectCodeGraphToolGrant(content, adapter.Agent(), opts.CodeGraphGuidanceMarkdown)
		if strings.TrimSpace(opts.CodeGraphGuidanceMarkdown) != "" {
			content = filemerge.InjectMarkdownSection(content, "codegraph-guidance", opts.CodeGraphGuidanceMarkdown)
		}
		content = filemerge.InjectMarkdownSection(content, "agent-language-contract", strings.TrimSpace(assets.MustRead("generic/agent-language-contract.md")))
		content = agentguidance.InjectRemoteAuthorization(content)
	}
	return content, nil
}

func replaceJudgmentSection(content, body string) string {
	const heading = "## Review ledger contract"
	start := strings.Index(content, heading)
	if start < 0 {
		return content
	}
	return strings.TrimRight(content[:start], "\n") + "\n\n" + heading + "\n\n" + body + "\n\n"
}
