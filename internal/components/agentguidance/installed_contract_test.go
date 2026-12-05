package agentguidance_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/reviewassets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// These tests describe the installed orchestrator prompt without quoting its
// prose: which files exist, their shape and size, how they refer to each other,
// and that a render is stable. They hold for any wording.

var installedRuleNames = []string{"lsh-orchestrator.md", "lsh-odd.md", "lsh-safety.md"}

var installedSkillNames = []string{
	"lsh-review-lifecycle", "lsh-review-stop-codes", "lsh-verification", "lsh-writer-handoff",
	"lsh-skill-discovery", "lsh-maintenance-workflows", "lsh-blocking-prompts",
	"lsh-odd-reference", "lsh-odd-feature-tracking",
}

func installedGlobalOptions() agentguidance.RoutingOptions {
	return agentguidance.RoutingOptions{ClaudeGlobalModules: true, ReviewContract: reviewassets.ReviewContractFor}
}

func mustReadFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// installGlobalClaude runs the user-global delivery into a fresh home and
// returns every file under it, keyed by its path relative to ~/.claude.
func installGlobalClaude(t *testing.T) (home string, files map[string]string) {
	t.Helper()
	home = t.TempDir()
	if _, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, installedGlobalOptions()); err != nil {
		t.Fatal(err)
	}
	return home, readTree(t, filepath.Join(home, ".claude"))
}

// installWorkspaceClaude runs the workspace-scope delivery into a fresh
// directory and returns the prompt file it wrote, which holds only the two
// managed sections.
func installWorkspaceClaude(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	options := agentguidance.RoutingOptions{ReviewContract: reviewassets.ReviewContractFor}
	if _, err := agentguidance.InjectRoutingWithOptions(dir, model.AgentClaudeCode, options); err != nil {
		t.Fatal(err)
	}
	files := readTree(t, filepath.Join(dir, ".claude"))
	if len(files) != 1 || files["CLAUDE.md"] == "" {
		t.Fatalf("workspace delivery wrote %v, want only CLAUDE.md", sortedKeys(files))
	}
	return files["CLAUDE.md"]
}

func readTree(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = mustReadFile(t, path)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func sortedKeys(files map[string]string) []string {
	keys := make([]string, 0, len(files))
	for key := range files {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func rulePath(name string) string  { return "rules/" + name }
func skillPath(name string) string { return "skills/" + name + "/SKILL.md" }

var skillFrontmatter = regexp.MustCompile(`(?s)\A---\nname: ([^\n]+)\ndescription: ("[^\n]*")\n---\n\n(.+)\z`)

// splitSkill returns the name, description and body of an installed SKILL.md.
func splitSkill(t *testing.T, path, content string) (name, description, body string) {
	t.Helper()
	match := skillFrontmatter.FindStringSubmatch(content)
	if match == nil {
		t.Fatalf("%s has no name and description frontmatter followed by a body", path)
	}
	if err := json.Unmarshal([]byte(match[2]), &description); err != nil {
		t.Fatalf("%s description is not a quoted string: %v", path, err)
	}
	return match[1], description, match[3]
}

// --- transitional byte-identity golden --------------------------------------

// The golden pins the bytes of the twelve installed files and of the
// workspace-scope prompt file while the assembly code is replaced. It is
// removed when the prose is rewritten. Regenerate with:
//
//	go test ./internal/components/agentguidance -run '^TestInstalledBytesMatchTransitionalGolden$' -update-installed
const installedDigestsFile = "testdata/installed-sha256.json"

var updateInstalled = flag.Bool("update-installed", false, "rewrite the transitional digests of the installed orchestrator files")

func TestInstalledBytesMatchTransitionalGolden(t *testing.T) {
	_, files := installGlobalClaude(t)
	digests := map[string]string{}
	for path, content := range files {
		sum := sha256.Sum256([]byte(content))
		digests["global/"+path] = hex.EncodeToString(sum[:])
	}
	sum := sha256.Sum256([]byte(installWorkspaceClaude(t)))
	digests["workspace/CLAUDE.md"] = hex.EncodeToString(sum[:])

	if *updateInstalled {
		encoded, err := json.MarshalIndent(digests, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(installedDigestsFile, append(encoded, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	var want map[string]string
	if err := json.Unmarshal([]byte(mustReadFile(t, installedDigestsFile)), &want); err != nil {
		t.Fatalf("decode %s: %v", installedDigestsFile, err)
	}
	if len(want) != len(digests) {
		t.Errorf("%s pins %d files, the delivery wrote %d", installedDigestsFile, len(want), len(digests))
	}
	for path, got := range digests {
		if want[path] != got {
			t.Errorf("%s sha256 = %s, golden %s", path, got, want[path])
		}
	}
}

// --- file set and shape ------------------------------------------------------

func TestInstalledFileSetAndFrontmatterShape(t *testing.T) {
	_, files := installGlobalClaude(t)
	var want []string
	for _, name := range installedRuleNames {
		want = append(want, rulePath(name))
	}
	for _, name := range installedSkillNames {
		want = append(want, skillPath(name))
	}
	sort.Strings(want)
	if got := sortedKeys(files); !slices.Equal(got, want) {
		t.Fatalf("installed files = %v, want %v", got, want)
	}
	if got := agentguidance.ClaudeGlobalRuleNames(); !slices.Equal(got, installedRuleNames) {
		t.Errorf("ClaudeGlobalRuleNames() = %v, want %v", got, installedRuleNames)
	}
	if got := agentguidance.ClaudeGlobalSkillNames(); !slices.Equal(got, installedSkillNames) {
		t.Errorf("ClaudeGlobalSkillNames() = %v, want %v", got, installedSkillNames)
	}
	for _, name := range installedRuleNames {
		content := files[rulePath(name)]
		if strings.HasPrefix(content, "---") {
			t.Errorf("rule %s has frontmatter; an always-loaded rule has none", name)
		}
		if strings.TrimSpace(content) == "" || !strings.HasSuffix(content, "\n") || strings.HasSuffix(content, "\n\n") {
			t.Errorf("rule %s must be non-empty and end with exactly one newline", name)
		}
	}
	for _, name := range installedSkillNames {
		gotName, description, body := splitSkill(t, name, files[skillPath(name)])
		if gotName != name {
			t.Errorf("skill %s frontmatter name = %q", name, gotName)
		}
		if strings.TrimSpace(description) == "" || len(description) > 1536 {
			t.Errorf("skill %s description is %d characters, want 1 to 1536", name, len(description))
		}
		if len(body) > 20000 {
			t.Errorf("skill %s body is %d bytes, over the 20000 byte budget", name, len(body))
		}
		if !strings.HasSuffix(body, "\n") || strings.HasSuffix(body, "\n\n") {
			t.Errorf("skill %s must end with exactly one newline", name)
		}
	}
}

// Markers that belong to authoring or assembly never reach an installed file.
var authoringMarkers = []string{"{{", "}}", "<!-- b:", "lsh-orchestrator-fragment:", "lsh-orchestrator-section:"}

func TestInstalledFilesCarryNoPlaceholderOrAuthoringMarker(t *testing.T) {
	_, files := installGlobalClaude(t)
	files["workspace CLAUDE.md"] = installWorkspaceClaude(t)
	for path, content := range files {
		for _, marker := range authoringMarkers {
			if strings.Contains(content, marker) {
				t.Errorf("%s contains %q", path, marker)
			}
		}
	}
}

// --- size ratchets -----------------------------------------------------------

// installedCeilings records the size of each installed file. A file may only
// shrink: growing fails, and shrinking fails until the row is lowered to the
// new size, so the table never drifts above the text.
var installedCeilings = map[string]struct{ words, lines int }{
	"rules/lsh-orchestrator.md":                 {1683, 124},
	"rules/lsh-odd.md":                          {2256, 74},
	"rules/lsh-safety.md":                       {286, 12},
	"skills/lsh-review-lifecycle/SKILL.md":      {2012, 117},
	"skills/lsh-review-stop-codes/SKILL.md":     {718, 28},
	"skills/lsh-verification/SKILL.md":          {1447, 54},
	"skills/lsh-writer-handoff/SKILL.md":        {845, 55},
	"skills/lsh-skill-discovery/SKILL.md":       {452, 34},
	"skills/lsh-maintenance-workflows/SKILL.md": {227, 26},
	"skills/lsh-blocking-prompts/SKILL.md":      {469, 31},
	"skills/lsh-odd-reference/SKILL.md":         {1272, 18},
	"skills/lsh-odd-feature-tracking/SKILL.md":  {1325, 19},
}

func TestInstalledFileSizesOnlyGoDown(t *testing.T) {
	_, files := installGlobalClaude(t)
	if len(files) != len(installedCeilings) {
		t.Errorf("ceilings cover %d files, the delivery wrote %d", len(installedCeilings), len(files))
	}
	for path, content := range files {
		ceiling, ok := installedCeilings[path]
		if !ok {
			t.Errorf("%s has no ceiling", path)
			continue
		}
		words, lines := len(strings.Fields(content)), strings.Count(content, "\n")
		switch {
		case words > ceiling.words || lines > ceiling.lines:
			t.Errorf("%s grew to %d words and %d lines, over its ceiling of %d and %d", path, words, lines, ceiling.words, ceiling.lines)
		case words < ceiling.words || lines < ceiling.lines:
			t.Errorf("%s shrank to %d words and %d lines; lower its ceiling from %d and %d", path, words, lines, ceiling.words, ceiling.lines)
		}
	}
}

// emphasisBaseline is the number of all-capitals words outside code that the
// rules and skills carry today, acronyms included. It may only go down.
const emphasisBaseline = 26

var (
	codeFence    = regexp.MustCompile("(?s)```.*?```")
	codeSpan     = regexp.MustCompile("`[^`\n]*`")
	capitalsWord = regexp.MustCompile(`\b[A-Z]{3,}\b`)
)

// knownAcronyms are capitals that name something and are not emphasis.
var knownAcronyms = map[string]bool{
	"ODD": true, "RED": true, "GREEN": true, "TODO": true, "TODOs": true, "CLI": true, "API": true, "JSON": true,
	"URL": true, "URLs": true, "START": true, "OFF": true, "PRs": true, "SHA": true, "TTY": true, "HEAD": true,
}

func emphasisWords(content string) []string {
	prose := codeSpan.ReplaceAllString(codeFence.ReplaceAllString(content, ""), "")
	var found []string
	for _, word := range capitalsWord.FindAllString(prose, -1) {
		if !knownAcronyms[word] {
			found = append(found, word)
		}
	}
	return found
}

func TestInstalledEmphasisOnlyGoesDown(t *testing.T) {
	_, files := installGlobalClaude(t)
	var found []string
	for _, path := range sortedKeys(files) {
		for _, word := range emphasisWords(files[path]) {
			found = append(found, path+": "+word)
		}
	}
	switch {
	case len(found) > emphasisBaseline:
		t.Errorf("%d all-capitals words outside code, baseline %d:\n%s", len(found), emphasisBaseline, strings.Join(found, "\n"))
	case len(found) < emphasisBaseline:
		t.Errorf("all-capitals words went down to %d; lower emphasisBaseline from %d", len(found), emphasisBaseline)
	}
}

// --- cross references --------------------------------------------------------

var tickedLSHName = regexp.MustCompile("`(lsh-[a-z0-9-]+(?:\\.md)?)`")

// knownLSHNames is everything a backticked `lsh-...` token may name: a
// generated skill, an installed rule, a named agent or a bundled skill.
func knownLSHNames(t *testing.T) map[string]bool {
	t.Helper()
	known := map[string]bool{}
	for _, name := range installedSkillNames {
		known[name] = true
	}
	for _, name := range installedRuleNames {
		known[name] = true
	}
	for _, dir := range []string{"claude/agents", "skills"} {
		entries, err := fs.ReadDir(assets.FS, dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			known[strings.TrimSuffix(entry.Name(), ".md")] = true
		}
	}
	return known
}

func TestEveryLSHNameInARuleOrSkillExists(t *testing.T) {
	_, files := installGlobalClaude(t)
	known := knownLSHNames(t)
	for _, path := range sortedKeys(files) {
		for _, match := range tickedLSHName.FindAllStringSubmatch(files[path], -1) {
			if !known[match[1]] {
				t.Errorf("%s names `%s`, which is no installed skill, rule or agent", path, match[1])
			}
		}
	}
}

// indexEntries counts the lines of the two authored rules that index a skill:
// a line that ends with the backticked skill name, or a list item that opens
// with it. A mention inside a sentence is not an index entry.
func indexEntries(files map[string]string, skill string) int {
	ticked := "`" + skill + "`"
	count := 0
	for _, rule := range []string{"lsh-orchestrator.md", "lsh-odd.md"} {
		for _, line := range strings.Split(files[rulePath(rule)], "\n") {
			line = strings.TrimSpace(line)
			if strings.HasSuffix(strings.TrimRight(line, "."), ticked) || strings.HasPrefix(strings.TrimLeft(line, "-* "), ticked) {
				count++
			}
		}
	}
	return count
}

func TestEveryGeneratedSkillIsIndexedExactlyOnce(t *testing.T) {
	_, files := installGlobalClaude(t)
	for _, skill := range installedSkillNames {
		if got := indexEntries(files, skill); got != 1 {
			t.Errorf("skill %s has %d index entries across the rules, want exactly 1", skill, got)
		}
	}
}

// --- render stability --------------------------------------------------------

func TestInstalledRenderIsDeterministic(t *testing.T) {
	_, first := installGlobalClaude(t)
	_, second := installGlobalClaude(t)
	for path := range first {
		if first[path] != second[path] {
			t.Errorf("%s differs between two installs", path)
		}
	}
	if installWorkspaceClaude(t) != installWorkspaceClaude(t) {
		t.Error("the workspace prompt file differs between two installs")
	}
}

func TestSecondGlobalSyncChangesNothing(t *testing.T) {
	home, before := installGlobalClaude(t)
	result, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, installedGlobalOptions())
	if err != nil {
		t.Fatal(err)
	}
	if result.Changed || len(result.Files) != 0 {
		t.Errorf("second sync = %+v, want no change", result)
	}
	after := readTree(t, filepath.Join(home, ".claude"))
	if !slices.Equal(sortedKeys(before), sortedKeys(after)) {
		t.Fatalf("second sync changed the file set: %v", sortedKeys(after))
	}
	for path := range before {
		if before[path] != after[path] {
			t.Errorf("second sync rewrote %s", path)
		}
	}
}

func TestSecondWorkspaceSyncChangesNothing(t *testing.T) {
	dir := t.TempDir()
	options := agentguidance.RoutingOptions{ReviewContract: reviewassets.ReviewContractFor}
	if _, err := agentguidance.InjectRoutingWithOptions(dir, model.AgentClaudeCode, options); err != nil {
		t.Fatal(err)
	}
	result, err := agentguidance.InjectRoutingWithOptions(dir, model.AgentClaudeCode, options)
	if err != nil || result.Changed {
		t.Errorf("second workspace sync = %+v, %v; want no change", result, err)
	}
}

// workspaceOnlyInRules is how many body lines of the global delivery the
// workspace prompt file lacks today. It may only go down.
const workspaceOnlyInRules = 1

// The workspace scope has no skills, so its one prompt file carries the body
// of every rule and skill. Headings and lines that point at another installed
// file are layout, not body.
func TestWorkspacePromptCarriesEveryBody(t *testing.T) {
	_, files := installGlobalClaude(t)
	workspace := map[string]bool{}
	for _, line := range strings.Split(installWorkspaceClaude(t), "\n") {
		workspace[strings.TrimSpace(line)] = true
	}
	var missing []string
	for _, path := range sortedKeys(files) {
		body := files[path]
		if strings.HasPrefix(path, "skills/") {
			_, _, body = splitSkill(t, path, body)
		}
		for _, line := range strings.Split(body, "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") || tickedLSHName.MatchString(line) && pointsAtInstalledFile(line) {
				continue
			}
			if !workspace[line] {
				missing = append(missing, path+": "+line)
			}
		}
	}
	switch {
	case len(missing) > workspaceOnlyInRules:
		t.Errorf("%d body lines are missing from the workspace prompt, allowed %d:\n%s", len(missing), workspaceOnlyInRules, strings.Join(missing, "\n"))
	case len(missing) < workspaceOnlyInRules:
		t.Errorf("missing lines went down to %d; lower workspaceOnlyInRules from %d", len(missing), workspaceOnlyInRules)
	}
}

func pointsAtInstalledFile(line string) bool {
	for _, match := range tickedLSHName.FindAllStringSubmatch(line, -1) {
		if slices.Contains(installedSkillNames, match[1]) || slices.Contains(installedRuleNames, match[1]) {
			return true
		}
	}
	return false
}
