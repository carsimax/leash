package communitytool

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

const (
	guidanceSectionID  = "codegraph-guidance"
	guidanceMarkerName = "lsh:" + guidanceSectionID
	guidanceOpenMarker = "<!-- " + guidanceMarkerName + " -->"
	guidanceInitCall   = "lsh codegraph init --cwd <project-root>"

	legacyStartMarker = "<!-- CODEGRAPH_START -->"
	legacyEndMarker   = "<!-- CODEGRAPH_END -->"

	// Text of the section the upstream installer writes without markers.
	upstreamHeading     = "## CodeGraph"
	upstreamIntroPrefix = "In repositories indexed by CodeGraph"
	upstreamIntroPhrase = "BEFORE grep/find or reading files"
	upstreamSkipPrefix  = "If there is no `.codegraph/` directory, skip CodeGraph entirely"
	upstreamMCPPrefix   = "- **MCP tool** (when available): `codegraph_explore` answers most code questions in one call"
	upstreamShellPrefix = "- **Shell** (always works): `codegraph explore "
)

// GuidanceInjectionResult reports whether guidance delivery changed anything
// and which prompt files it covered.
type GuidanceInjectionResult struct {
	Changed bool
	Files   []string
}

// CodeGraphGuidanceMarkdown returns the guidance lsh gives agents about
// CodeGraph, without a final newline. It says only what the CodeGraph MCP
// server's own instructions leave out.
func CodeGraphGuidanceMarkdown() string {
	return strings.Join([]string{
		"## CodeGraph",
		"",
		"For structural questions (repo map, architecture, call flow, dependencies, references, impact), reach for CodeGraph before broad Read or Grep, because its index answers them in fewer calls. Use `codegraph_explore` with `projectPath`; when MCP tools are absent, use the read-only `codegraph` CLI (`status`, `query`, `explore`, `node`, `files`, `callers`, `callees`, `impact`, `affected`). CLI reads do not auto-sync, so run `codegraph sync -q <project-root>` first and again after edits; if `codegraph sync` fails, the index is not current.",
		"",
		"- Initialize once, without asking, when `<project-root>/.codegraph/` is missing in a real git project root (the working directory; check its `.git`): run `" + guidanceInitCall + "`. Do not run it in `$HOME`, temp or non-project directories, do not `git init` just for this, and do not swap the init target for an enclosing repository or retry against the parent. `lsh codegraph` is only for `init`.",
		"- A worktree that needs CodeGraph goes under the home directory at `<repo-parent>/<repo-name>-worktrees/<worktree-name>`, not under `/tmp`, and has its own `.codegraph/` index; do not copy or symlink one.",
		"- Do not run `codegraph uninit`, `install`, `uninstall` or `upgrade`; the one lifecycle command to use is `codegraph index`, and only to recover a corrupted index.",
		"- Fall back to Read/Grep/Glob only after init or use fails, and say so briefly.",
	}, "\n")
}

// --- paths ---

// CodeGraphGuidancePaths returns the prompt files of the selected agents:
// the files guidance delivery and cleaning may rewrite.
func CodeGraphGuidancePaths(homeDir string) []string {
	reg, err := agents.NewDefaultRegistry()
	if err != nil {
		return nil
	}
	var paths []string
	for _, adapter := range selectedCompatibleAgents(reg, homeDir) {
		if adapter.SupportsSystemPrompt() {
			paths = append(paths, adapter.SystemPromptFile(homeDir))
		}
	}
	return paths
}

// CodeGraphManagedPaths returns every file an install may touch, for backup.
// It covers all detected agents whatever the recorded selection says,
// because the upstream installer does not know about the selection.
func CodeGraphManagedPaths(homeDir string) []string {
	reg, err := agents.NewDefaultRegistry()
	if err != nil {
		return nil
	}
	var paths []string
	for _, adapter := range compatibleAgents(reg, agents.DiscoverInstalled(reg, homeDir)) {
		paths = append(paths, codeGraphCompatibilityTable[adapter.Agent()].OwnedPaths(homeDir, adapter)...)
		if adapter.Agent() == model.AgentClaudeCode {
			paths = append(paths, claude.RulePath(homeDir, claude.RuleCodeGraph))
		}
	}
	paths = slices.DeleteFunc(paths, func(path string) bool { return strings.TrimSpace(path) == "" })
	slices.Sort(paths)
	return slices.Compact(paths)
}

// --- predicates ---

// HasManagedCodeGraphGuidance reports whether lsh guidance is installed: the
// Claude rule file exists, or a selected agent's prompt carries the block.
func HasManagedCodeGraphGuidance(homeDir string) bool {
	if claudeRuleExists(homeDir) {
		return true
	}
	return anyGuidanceFile(homeDir, func(text string) bool {
		return strings.Contains(text, guidanceOpenMarker)
	})
}

// HasLegacyCodeGraphGuidance reports whether a selected agent's prompt still
// holds guidance written by the upstream installer.
func HasLegacyCodeGraphGuidance(homeDir string) bool {
	return anyGuidanceFile(homeDir, func(text string) bool {
		return strings.Contains(text, legacyStartMarker) ||
			strings.Contains(text, legacyEndMarker) ||
			removeUpstreamSections(text) != text
	})
}

// HasAnyCodeGraphGuidance reports managed or legacy guidance.
func HasAnyCodeGraphGuidance(homeDir string) bool {
	return HasManagedCodeGraphGuidance(homeDir) || HasLegacyCodeGraphGuidance(homeDir)
}

func anyGuidanceFile(homeDir string, match func(text string) bool) bool {
	for _, path := range CodeGraphGuidancePaths(homeDir) {
		if data, err := os.ReadFile(path); err == nil && match(string(data)) {
			return true
		}
	}
	return false
}

func claudeRuleExists(homeDir string) bool {
	_, err := os.Stat(claude.RulePath(homeDir, claude.RuleCodeGraph))
	return err == nil
}

// hasCodeGraphGuidance is the status check: the agent has been told about
// CodeGraph by the rule file or by its prompt file.
func hasCodeGraphGuidance(homeDir string, adapter agents.Adapter) bool {
	if adapter.Agent() == model.AgentClaudeCode && claudeRuleExists(homeDir) {
		return true
	}
	data, err := os.ReadFile(adapter.SystemPromptFile(homeDir))
	if err != nil {
		return false
	}
	text := strings.ToLower(string(data))
	return strings.Contains(text, guidanceMarkerName) ||
		strings.Contains(text, "codegraph") && strings.Contains(text, guidanceInitCall)
}

// --- delivery ---

// InjectCodeGraphGuidanceIfSelected delivers the guidance when CodeGraph is
// among the selected tools.
func InjectCodeGraphGuidanceIfSelected(homeDir string, selected []model.CommunityToolID) (GuidanceInjectionResult, error) {
	if !slices.Contains(selected, model.CommunityToolCodeGraph) {
		return GuidanceInjectionResult{}, nil
	}
	return InjectCodeGraphGuidance(homeDir)
}

// RefreshCodeGraphGuidanceIfConfigured delivers the guidance when CodeGraph
// is in use: it is configured, or its CLI is available and some guidance is
// already present. The second result says whether delivery was attempted.
func RefreshCodeGraphGuidanceIfConfigured(homeDir string, detector Detector) (GuidanceInjectionResult, bool, error) {
	if !HasConfiguredCodeGraph(homeDir, detector) {
		cli := DetectStatus(model.CommunityToolCodeGraph, homeDir, detector).CLI
		if cli != AvailabilityAvailable || !HasAnyCodeGraphGuidance(homeDir) {
			return GuidanceInjectionResult{}, false, nil
		}
	}
	result, err := InjectCodeGraphGuidance(homeDir)
	return result, true, err
}

// InjectCodeGraphGuidance delivers the guidance to every selected agent and
// removes older guidance from its prompt file. Files names the prompt files,
// also for Claude Code, whose guidance goes to a rule file.
func InjectCodeGraphGuidance(homeDir string) (GuidanceInjectionResult, error) {
	var result GuidanceInjectionResult
	reg, err := agents.NewDefaultRegistry()
	if err != nil {
		return result, nil
	}
	for _, adapter := range selectedCompatibleAgents(reg, homeDir) {
		if !adapter.SupportsSystemPrompt() {
			continue
		}
		changed, err := injectGuidanceFor(homeDir, adapter)
		if err != nil {
			return result, fmt.Errorf("inject CodeGraph guidance for %s: %w", adapter.Agent(), err)
		}
		result.Changed = result.Changed || changed
		result.Files = append(result.Files, adapter.SystemPromptFile(homeDir))
	}
	return result, nil
}

func injectGuidanceFor(homeDir string, adapter agents.Adapter) (bool, error) {
	path := adapter.SystemPromptFile(homeDir)
	original, err := readPrompt(path)
	if err != nil {
		return false, err
	}
	text := cleanLegacyGuidance(original)
	if adapter.Agent() != model.AgentClaudeCode {
		text = filemerge.InjectMarkdownSection(text, guidanceSectionID, CodeGraphGuidanceMarkdown())
		return writePromptIfChanged(path, original, text)
	}

	text = filemerge.InjectMarkdownSection(text, guidanceSectionID, "")
	promptChanged, err := writePromptIfChanged(path, original, text)
	if err != nil {
		return false, err
	}
	rule, _, err := claude.WriteRule(homeDir, claude.RuleCodeGraph, CodeGraphGuidanceMarkdown())
	if err != nil {
		return promptChanged, err
	}
	return promptChanged || rule.Changed, nil
}

// CleanLegacyCodeGraphGuidance removes upstream-written guidance from the
// selected agents' prompt files. Files lists the files it rewrote.
func CleanLegacyCodeGraphGuidance(homeDir string) (GuidanceInjectionResult, error) {
	var result GuidanceInjectionResult
	for _, path := range CodeGraphGuidancePaths(homeDir) {
		original, err := readPrompt(path)
		if err != nil {
			return result, err
		}
		changed, err := writePromptIfChanged(path, original, cleanLegacyGuidance(original))
		if err != nil {
			return result, err
		}
		if changed {
			result.Changed = true
			result.Files = append(result.Files, path)
		}
	}
	return result, nil
}

// RemoveClaudeCodeGraphRule removes the Claude Code rule file and reports
// whether it was there.
func RemoveClaudeCodeGraphRule(homeDir string) (bool, error) {
	return claude.RemoveRule(homeDir, claude.RuleCodeGraph)
}

// readPrompt returns the prompt text; a missing file reads as empty.
func readPrompt(path string) (string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read %q: %w", path, err)
	}
	return string(data), nil
}

func writePromptIfChanged(path, original, text string) (bool, error) {
	if text == original {
		return false, nil
	}
	written, err := filemerge.WriteFileAtomic(path, []byte(text), 0o644)
	return written.Changed, err
}

// --- legacy cleaning ---

var blankLineRun = regexp.MustCompile(`\n{3,}`)

// cleanLegacyGuidance removes the upstream marker blocks and unmarked
// upstream sections from a prompt text. Runs of blank lines anywhere in the
// text are reduced to one blank line.
func cleanLegacyGuidance(text string) string {
	text = removeLegacyMarkerBlocks(text)
	text = collapseBlankLines(text)
	text = removeUpstreamSections(text)
	return collapseBlankLines(text)
}

func collapseBlankLines(text string) string {
	return blankLineRun.ReplaceAllString(text, "\n\n")
}

func removeLegacyMarkerBlocks(text string) string {
	for {
		start := strings.Index(text, legacyStartMarker)
		if start < 0 {
			break
		}
		rest := text[start+len(legacyStartMarker):]
		end := strings.Index(rest, legacyEndMarker)
		if end < 0 {
			text = text[:start] + rest
			continue
		}
		text = joinAroundCut(text[:start], rest[end+len(legacyEndMarker):])
	}
	text = strings.ReplaceAll(text, legacyStartMarker, "")
	return strings.ReplaceAll(text, legacyEndMarker, "")
}

// joinAroundCut joins the text before and after a removed block with one
// blank line, or returns the part that is not empty.
func joinAroundCut(before, after string) string {
	before = strings.TrimRight(before, "\r\n")
	after = strings.TrimLeft(after, "\r\n")
	if before == "" || after == "" {
		return before + after
	}
	return before + "\n\n" + after
}

// removeUpstreamSections takes the upstream installer's lines out of every
// "## CodeGraph" section that holds both its intro and its skip line. Lines
// the user added to such a section stay.
func removeUpstreamSections(text string) string {
	searchFrom := 0
	for {
		offset := strings.Index(text[searchFrom:], upstreamHeading)
		if offset < 0 {
			return text
		}
		start := searchFrom + offset
		end := start + sectionLength(text[start:])
		replacement, isUpstream := rewriteUpstreamSection(text[start:end])
		switch {
		case !isUpstream:
			searchFrom = start + len(upstreamHeading)
		case replacement == "":
			before := strings.TrimRight(text[:start], "\r\n")
			text = joinAroundCut(before, text[end:])
			searchFrom = len(before)
		default:
			text = text[:start] + replacement + text[end:]
			searchFrom = start + len(replacement)
		}
	}
}

// sectionLength returns how far a section that starts at the beginning of
// text runs: up to the next line that opens with "#", or to the end.
func sectionLength(text string) int {
	offset := 0
	for {
		newline := strings.IndexByte(text[offset:], '\n')
		if newline < 0 {
			return len(text)
		}
		offset += newline + 1
		if strings.HasPrefix(strings.TrimLeft(text[offset:], " \t\r"), "#") {
			return offset
		}
	}
}

// rewriteUpstreamSection returns what is left of an upstream section: the
// heading and the user's own lines, or "" when only the heading remains. The
// second result is false when the section is not an upstream one.
func rewriteUpstreamSection(section string) (string, bool) {
	heading, body, _ := strings.Cut(section, "\n")
	lines := strings.Split(body, "\n")
	if !slices.ContainsFunc(lines, isUpstreamIntro) || !slices.ContainsFunc(lines, isUpstreamSkip) {
		return "", false
	}

	removed := make([]bool, len(lines))
	for i, line := range lines {
		removed[i] = isUpstreamLine(line)
	}
	var kept []string
	for i, line := range lines {
		if removed[i] {
			continue
		}
		besideRemoved := i > 0 && removed[i-1] || i+1 < len(lines) && removed[i+1]
		if isBlank(line) && besideRemoved {
			continue
		}
		kept = append(kept, line)
	}
	kept = trimBlankEdges(kept)
	if len(kept) == 0 {
		return "", true
	}
	return strings.TrimRight(heading, " \t\r") + "\n\n" + strings.Join(kept, "\n") + "\n", true
}

func isBlank(line string) bool { return strings.TrimSpace(line) == "" }

func isUpstreamIntro(line string) bool {
	line = strings.TrimSpace(line)
	return strings.HasPrefix(line, upstreamIntroPrefix) && strings.Contains(line, upstreamIntroPhrase)
}

func isUpstreamSkip(line string) bool {
	return strings.HasPrefix(strings.TrimSpace(line), upstreamSkipPrefix)
}

func isUpstreamLine(line string) bool {
	trimmed := strings.TrimSpace(line)
	return isUpstreamIntro(line) || isUpstreamSkip(line) ||
		strings.HasPrefix(trimmed, upstreamMCPPrefix) || strings.HasPrefix(trimmed, upstreamShellPrefix)
}

func trimBlankEdges(lines []string) []string {
	for len(lines) > 0 && isBlank(lines[0]) {
		lines = lines[1:]
	}
	for len(lines) > 0 && isBlank(lines[len(lines)-1]) {
		lines = lines[:len(lines)-1]
	}
	return lines
}
