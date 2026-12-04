package communitytool

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

const (
	codeGraphGuidanceSectionID   = "codegraph-guidance"
	legacyCodeGraphGuidanceStart = "<!-- CODEGRAPH_START -->"
	legacyCodeGraphGuidanceEnd   = "<!-- CODEGRAPH_END -->"
	upstreamCodeGraphSkipPhrase  = "If there is no `.codegraph/` directory, skip CodeGraph entirely"
	upstreamCodeGraphOrderPhrase = "BEFORE grep/find or reading files"
)

// GuidanceInjectionResult describes the managed agent-instruction updates made
// when the CodeGraph community tool is enabled.
type GuidanceInjectionResult struct {
	Changed bool
	Files   []string
}

// CodeGraphGuidanceMarkdown is the shared instruction block injected into every
// detected supported agent when the CodeGraph community tool is selected.
func CodeGraphGuidanceMarkdown() string {
	return strings.Join([]string{
		"## CodeGraph",
		"",
		"For structural questions (repo map, architecture, call flow, dependencies, references, impact), reach for CodeGraph before broad Read or Grep, because its index answers them in fewer calls. Use `codegraph_explore` with `projectPath`; when MCP tools are absent, use the read-only `codegraph` CLI (`status`, `query`, `explore`, `node`, `files`, `callers`, `callees`, `impact`, `affected`). CLI reads do not auto-sync, so run `codegraph sync -q <project-root>` first and again after edits; if `codegraph sync` fails, the index is not current.",
		"",
		"- Initialize once, without asking, when `<project-root>/.codegraph/` is missing in a real git project root (the working directory; check its `.git`): run `lsh codegraph init --cwd <project-root>`. Do not run it in `$HOME`, temp or non-project directories, do not `git init` just for this, and do not swap the init target for an enclosing repository or retry against the parent. `lsh codegraph` is only for `init`.",
		"- A worktree that needs CodeGraph goes under the home directory at `<repo-parent>/<repo-name>-worktrees/<worktree-name>`, not under `/tmp`, and has its own `.codegraph/` index; do not copy or symlink one.",
		"- Do not run `codegraph uninit`, `install`, `uninstall` or `upgrade`; the one lifecycle command to use is `codegraph index`, and only to recover a corrupted index.",
		"- Fall back to Read/Grep/Glob only after init or use fails, and say so briefly.",
	}, "\n")
}

// InjectCodeGraphGuidanceIfSelected is the central community-tool hook for
// agent guidance. It is a no-op unless CodeGraph is among the selected tools.
func InjectCodeGraphGuidanceIfSelected(homeDir string, selected []model.CommunityToolID) (GuidanceInjectionResult, error) {
	if !slices.Contains(selected, model.CommunityToolCodeGraph) {
		return GuidanceInjectionResult{}, nil
	}
	return InjectCodeGraphGuidance(homeDir)
}

// RefreshCodeGraphGuidanceIfConfigured refreshes CodeGraph guidance during
// managed sync flows without requiring persisted Community Tools selection.
//
// It is deliberately conservative: guidance is refreshed only when the
// CodeGraph CLI is available and at least one detected supported agent already
// has CodeGraph wiring or a managed guidance marker. This prevents normal sync
// from introducing CodeGraph prompts for users who never installed/enabled it.
func RefreshCodeGraphGuidanceIfConfigured(homeDir string, detector Detector) (GuidanceInjectionResult, bool, error) {
	if !HasConfiguredCodeGraph(homeDir, detector) && !hasAvailableCodeGraphGuidance(homeDir, detector) {
		return GuidanceInjectionResult{}, false, nil
	}

	result, err := InjectCodeGraphGuidance(homeDir)
	return result, true, err
}

func hasAvailableCodeGraphGuidance(homeDir string, detector Detector) bool {
	status := DetectStatus(model.CommunityToolCodeGraph, homeDir, detector)
	return status.CLI == AvailabilityAvailable && HasAnyCodeGraphGuidance(homeDir)
}

func HasConfiguredCodeGraph(homeDir string, detector Detector) bool {
	status := DetectStatus(model.CommunityToolCodeGraph, homeDir, detector)
	if status.CLI != AvailabilityAvailable {
		return false
	}
	for _, agent := range status.Agents {
		if agent.Detected && agent.Configured {
			return true
		}
	}
	return hasDetectedCodeGraphToolWiring(homeDir)
}

func HasLegacyCodeGraphGuidance(homeDir string) bool {
	for _, path := range CodeGraphGuidancePaths(homeDir) {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if containsLegacyCodeGraphGuidance(string(data)) {
			return true
		}
	}
	return false
}

func HasAnyCodeGraphGuidance(homeDir string) bool {
	return HasManagedCodeGraphGuidance(homeDir) || HasLegacyCodeGraphGuidance(homeDir)
}

func HasManagedCodeGraphGuidance(homeDir string) bool {
	if hasClaudeCodeGraphRule(homeDir) {
		return true
	}
	for _, path := range CodeGraphGuidancePaths(homeDir) {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if strings.Contains(string(data), "<!-- lsh:"+codeGraphGuidanceSectionID+" -->") {
			return true
		}
	}
	return false
}

func CleanLegacyCodeGraphGuidance(homeDir string) (GuidanceInjectionResult, error) {
	result := GuidanceInjectionResult{}
	for _, path := range CodeGraphGuidancePaths(homeDir) {
		existing, err := readTextFileOrEmpty(path)
		if err != nil {
			return result, err
		}
		cleaned := stripLegacyCodeGraphGuidance(existing)
		if cleaned == existing {
			continue
		}

		writeResult, err := filemerge.WriteFileAtomic(path, []byte(cleaned), 0o644)
		if err != nil {
			return result, err
		}
		result.Changed = result.Changed || writeResult.Changed
		if writeResult.Changed {
			result.Files = append(result.Files, path)
		}
	}
	return result, nil
}

// InjectCodeGraphGuidance writes the shared CodeGraph lifecycle guidance to the
// supported agents the user selected at install time.
//
// agents.DiscoverSelected intersects the persisted selection with existing
// config directories, keeping the original property — standalone Community
// Tools setup never creates configs for tools the user does not use — while
// also honouring the selection, so guidance never lands in an IDE the user
// declined. Installs predating state persistence have no
// selection to honour, and there guidance still reaches every detected agent.
func InjectCodeGraphGuidance(homeDir string) (GuidanceInjectionResult, error) {
	reg, err := agents.NewDefaultRegistry()
	if err != nil {
		return GuidanceInjectionResult{}, err
	}

	installed := agents.DiscoverSelected(reg, homeDir)
	result := GuidanceInjectionResult{}
	for _, installedAgent := range installed {
		adapter, ok := reg.Get(installedAgent.ID)
		if !ok || !isCodeGraphCompatibleAgent(installedAgent.ID) || !adapter.SupportsSystemPrompt() {
			continue
		}

		file, changed, err := injectCodeGraphGuidanceForAgent(homeDir, adapter)
		if err != nil {
			return result, fmt.Errorf("inject CodeGraph guidance for %s: %w", installedAgent.ID, err)
		}
		if file == "" {
			continue
		}
		result.Changed = result.Changed || changed
		result.Files = append(result.Files, file)
	}

	return result, nil
}

// CodeGraphGuidancePaths returns the system prompt files that the CodeGraph
// guidance injector and the legacy-guidance cleaner may WRITE, scoped to the
// selected supported agents.
func CodeGraphGuidancePaths(homeDir string) []string {
	reg, err := agents.NewDefaultRegistry()
	if err != nil {
		return nil
	}
	return codeGraphGuidancePathsFor(reg, homeDir, agents.DiscoverSelected(reg, homeDir))
}

// codeGraphGuidancePathsFor resolves guidance paths for a given agent set, so
// the write and backup scopes share one resolution.
func codeGraphGuidancePathsFor(reg *agents.Registry, homeDir string, installed []agents.InstalledAgent) []string {
	paths := make([]string, 0, len(installed))
	for _, installedAgent := range installed {
		adapter, ok := reg.Get(installedAgent.ID)
		if !ok || !isCodeGraphCompatibleAgent(installedAgent.ID) || !adapter.SupportsSystemPrompt() {
			continue
		}
		path := adapter.SystemPromptFile(homeDir)
		if strings.TrimSpace(path) != "" {
			paths = append(paths, path)
		}
	}
	return paths
}

// CodeGraphManagedPaths returns every file CodeGraph setup or managed guidance
// may update, for every DETECTED agent. Sync and install use it purely as the
// backup and changed-file accounting set. It is deliberately broader than the
// write set: what we back up must cover what the third-party installer might
// touch, not only what we intend to write — its blind-install path passes no
// --target and picks its own agents.
func CodeGraphManagedPaths(homeDir string) []string {
	reg, err := agents.NewDefaultRegistry()
	if err != nil {
		return nil
	}

	detected := agents.DiscoverInstalled(reg, homeDir)
	paths := codeGraphGuidancePathsFor(reg, homeDir, detected)
	for _, installedAgent := range detected {
		adapter, ok := reg.Get(installedAgent.ID)
		if !ok || !isCodeGraphCompatibleAgent(installedAgent.ID) {
			continue
		}
		paths = append(paths, codeGraphToolWiringPaths(homeDir, adapter)...)
		if installedAgent.ID == model.AgentClaudeCode {
			paths = append(paths, claude.RulePath(homeDir, claude.RuleCodeGraph))
		}
	}

	seen := make(map[string]struct{}, len(paths))
	managed := make([]string, 0, len(paths))
	for _, path := range paths {
		if strings.TrimSpace(path) == "" {
			continue
		}
		if _, exists := seen[path]; exists {
			continue
		}
		seen[path] = struct{}{}
		managed = append(managed, path)
	}
	slices.Sort(managed)
	return managed
}

func injectCodeGraphGuidanceForAgent(homeDir string, adapter agents.Adapter) (string, bool, error) {
	promptPath := adapter.SystemPromptFile(homeDir)
	if strings.TrimSpace(promptPath) == "" {
		return "", false, nil
	}

	existing, err := readTextFileOrEmpty(promptPath)
	if err != nil {
		return "", false, err
	}
	cleaned := stripLegacyCodeGraphGuidance(existing)
	if adapter.Agent() == model.AgentClaudeCode {
		return injectClaudeCodeGraphRule(homeDir, promptPath, existing, cleaned)
	}
	updated := filemerge.InjectMarkdownSection(cleaned, codeGraphGuidanceSectionID, CodeGraphGuidanceMarkdown())

	writeResult, err := filemerge.WriteFileAtomic(promptPath, []byte(updated), 0o644)
	if err != nil {
		return "", false, err
	}
	return promptPath, writeResult.Changed, nil
}

// injectClaudeCodeGraphRule delivers the guidance to Claude Code as the
// lsh-owned rule file ~/.claude/rules/lsh-codegraph.md and migrates the managed
// block (and legacy upstream blocks) out of CLAUDE.md. A missing CLAUDE.md is
// never created.
func injectClaudeCodeGraphRule(homeDir, promptPath, existing, cleaned string) (string, bool, error) {
	changed := false
	updated := filemerge.InjectMarkdownSection(cleaned, codeGraphGuidanceSectionID, "")
	if updated != existing {
		res, err := filemerge.WriteFileAtomic(promptPath, []byte(updated), 0o644)
		if err != nil {
			return "", false, err
		}
		changed = res.Changed
	}
	ruleRes, _, err := claude.WriteRule(homeDir, claude.RuleCodeGraph, CodeGraphGuidanceMarkdown())
	if err != nil {
		return "", false, err
	}
	return promptPath, changed || ruleRes.Changed, nil
}

// RemoveClaudeCodeGraphRule deletes the lsh-owned CodeGraph rule file (and the
// rules directory when that leaves it empty). It reports whether a file was
// removed.
func RemoveClaudeCodeGraphRule(homeDir string) (bool, error) {
	return claude.RemoveRule(homeDir, claude.RuleCodeGraph)
}

func hasClaudeCodeGraphRule(homeDir string) bool {
	_, err := os.Stat(claude.RulePath(homeDir, claude.RuleCodeGraph))
	return err == nil
}

func readTextFileOrEmpty(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err == nil {
		return string(data), nil
	}
	if os.IsNotExist(err) {
		return "", nil
	}
	return "", fmt.Errorf("read %q: %w", path, err)
}

func containsLegacyCodeGraphGuidance(content string) bool {
	return strings.Contains(content, legacyCodeGraphGuidanceStart) ||
		strings.Contains(content, legacyCodeGraphGuidanceEnd) ||
		containsUnmarkedUpstreamCodeGraphGuidance(content)
}

func stripLegacyCodeGraphGuidance(content string) string {
	for {
		startIdx := strings.Index(content, legacyCodeGraphGuidanceStart)
		if startIdx < 0 {
			break
		}

		searchFrom := startIdx + len(legacyCodeGraphGuidanceStart)
		relEndIdx := strings.Index(content[searchFrom:], legacyCodeGraphGuidanceEnd)
		if relEndIdx < 0 {
			content = content[:startIdx] + content[searchFrom:]
			continue
		}

		endIdx := searchFrom + relEndIdx
		before := strings.TrimRight(content[:startIdx], "\r\n")
		after := strings.TrimLeft(content[endIdx+len(legacyCodeGraphGuidanceEnd):], "\r\n")

		switch {
		case before == "":
			content = after
		case after == "":
			content = before
		default:
			content = before + "\n\n" + after
		}
	}

	content = strings.ReplaceAll(content, legacyCodeGraphGuidanceStart, "")
	content = strings.ReplaceAll(content, legacyCodeGraphGuidanceEnd, "")
	for strings.Contains(content, "\n\n\n") {
		content = strings.ReplaceAll(content, "\n\n\n", "\n\n")
	}
	return stripUnmarkedUpstreamCodeGraphGuidance(content)
}

func containsUnmarkedUpstreamCodeGraphGuidance(content string) bool {
	return findUnmarkedUpstreamCodeGraphGuidanceStart(content) >= 0
}

func stripUnmarkedUpstreamCodeGraphGuidance(content string) string {
	for {
		startIdx := findUnmarkedUpstreamCodeGraphGuidanceStart(content)
		if startIdx < 0 {
			return collapseBlankLines(content)
		}

		endIdx := findNextMarkdownHeading(content, startIdx+len("## CodeGraph"))
		if endIdx < 0 {
			endIdx = len(content)
		}
		cleanedSection, changed := stripKnownUpstreamCodeGraphLines(content[startIdx:endIdx])
		if !changed {
			return collapseBlankLines(content)
		}
		if cleanedSection != "" {
			after := content[endIdx:]
			if after != "" && !strings.HasSuffix(cleanedSection, "\n") && !strings.HasPrefix(after, "\n") {
				cleanedSection += "\n"
			}
			content = content[:startIdx] + cleanedSection + after
			continue
		}

		before := strings.TrimRight(content[:startIdx], "\r\n")
		after := strings.TrimLeft(content[endIdx:], "\r\n")
		switch {
		case before == "":
			content = after
		case after == "":
			content = before
		default:
			content = before + "\n\n" + after
		}
	}
}

func stripKnownUpstreamCodeGraphLines(section string) (string, bool) {
	lines := strings.Split(section, "\n")
	remove := make([]bool, len(lines))
	changed := false
	for idx, line := range lines {
		if isKnownUpstreamCodeGraphLine(line) {
			remove[idx] = true
			changed = true
		}
	}
	if !changed {
		return section, false
	}
	for idx, line := range lines {
		if strings.TrimSpace(line) != "" {
			continue
		}
		if (idx > 0 && remove[idx-1]) || (idx+1 < len(remove) && remove[idx+1]) {
			remove[idx] = true
		}
	}

	kept := make([]string, 0, len(lines))
	for idx, line := range lines {
		if remove[idx] {
			continue
		}
		kept = append(kept, line)
	}

	manualLines := trimBlankLines(kept[1:])
	if len(manualLines) == 0 {
		return "", true
	}
	return "## CodeGraph\n\n" + strings.Join(manualLines, "\n"), true
}

func trimBlankLines(lines []string) []string {
	start := 0
	for start < len(lines) && strings.TrimSpace(lines[start]) == "" {
		start++
	}
	end := len(lines)
	for end > start && strings.TrimSpace(lines[end-1]) == "" {
		end--
	}
	return lines[start:end]
}

func isKnownUpstreamCodeGraphLine(line string) bool {
	trimmed := strings.TrimSpace(line)
	return isKnownUpstreamCodeGraphIntroLine(trimmed) ||
		strings.HasPrefix(trimmed, "- **MCP tool** (when available): `codegraph_explore` answers most code questions in one call") ||
		strings.HasPrefix(trimmed, "- **Shell** (always works): `codegraph explore ") ||
		isKnownUpstreamCodeGraphSkipLine(trimmed)
}

func isKnownUpstreamCodeGraphIntroLine(line string) bool {
	return strings.HasPrefix(line, "In repositories indexed by CodeGraph") &&
		strings.Contains(line, upstreamCodeGraphOrderPhrase)
}

func isKnownUpstreamCodeGraphSkipLine(line string) bool {
	return strings.HasPrefix(line, upstreamCodeGraphSkipPhrase)
}

func findUnmarkedUpstreamCodeGraphGuidanceStart(content string) int {
	searchFrom := 0
	for {
		relStart := strings.Index(content[searchFrom:], "## CodeGraph")
		if relStart < 0 {
			return -1
		}
		startIdx := searchFrom + relStart
		endIdx := findNextMarkdownHeading(content, startIdx+len("## CodeGraph"))
		if endIdx < 0 {
			endIdx = len(content)
		}
		section := content[startIdx:endIdx]
		if containsKnownUpstreamCodeGraphDuplicate(section) {
			return startIdx
		}
		searchFrom = startIdx + len("## CodeGraph")
	}
}

func containsKnownUpstreamCodeGraphDuplicate(section string) bool {
	hasIntro := false
	hasSkip := false
	for _, line := range strings.Split(section, "\n") {
		trimmed := strings.TrimSpace(line)
		hasIntro = hasIntro || isKnownUpstreamCodeGraphIntroLine(trimmed)
		hasSkip = hasSkip || isKnownUpstreamCodeGraphSkipLine(trimmed)
	}
	return hasIntro && hasSkip
}

func findNextMarkdownHeading(content string, from int) int {
	for from < len(content) {
		relNewline := strings.IndexByte(content[from:], '\n')
		if relNewline < 0 {
			return -1
		}
		lineStart := from + relNewline + 1
		lineEnd := len(content)
		if relNext := strings.IndexByte(content[lineStart:], '\n'); relNext >= 0 {
			lineEnd = lineStart + relNext
		}
		if strings.HasPrefix(strings.TrimSpace(content[lineStart:lineEnd]), "#") {
			return lineStart
		}
		from = lineStart
	}
	return -1
}

func collapseBlankLines(content string) string {
	for strings.Contains(content, "\n\n\n") {
		content = strings.ReplaceAll(content, "\n\n\n", "\n\n")
	}
	return content
}

// hasCodeGraphGuidanceFor reports guidance for the agent: the system prompt
// file, plus the lsh-owned rule file for Claude Code.
func hasCodeGraphGuidanceFor(homeDir string, adapter agents.Adapter, path string) bool {
	if adapter.Agent() == model.AgentClaudeCode && hasClaudeCodeGraphRule(homeDir) {
		return true
	}
	return hasCodeGraphGuidance(path)
}

func hasCodeGraphGuidance(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	content := strings.ToLower(string(data))
	return strings.Contains(content, "lsh:"+codeGraphGuidanceSectionID) ||
		(strings.Contains(content, "codegraph") && strings.Contains(content, "lsh codegraph init --cwd <project-root>"))
}

func codeGraphGuidancePath(homeDir string, adapter agents.Adapter) string {
	path := adapter.SystemPromptFile(homeDir)
	if strings.TrimSpace(path) != "" {
		return path
	}
	return filepath.Join(adapter.GlobalConfigDir(homeDir), "AGENTS.md")
}
