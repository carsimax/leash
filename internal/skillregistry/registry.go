// Package skillregistry builds a project's skill registry: a Markdown index
// of the skills found in the project's and the user's skill directories.
package skillregistry

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
)

const (
	RegistryRelPath = ".atl/skill-registry.md"
	CacheRelPath    = ".atl/.skill-registry.cache.json"
)

const (
	atlDirName    = ".atl"
	skillFileName = "SKILL.md"
	projectScope  = "project"
	userScope     = "user"
	emptyCell     = "—"

	gitignoreName      = ".gitignore"
	gitignoreEntry     = ".atl/"
	gitignoreHeading   = "# Local AI runtime state"
	gitignorePiHeading = "# Local Pi runtime state"
)

// SkillEntry is one discovered skill: its name, the path of its SKILL.md and
// the description from its frontmatter.
type SkillEntry struct {
	Name        string
	Path        string
	Description string
}

// Result reports what Regenerate wrote.
type Result struct {
	Regenerated bool
	SkillCount  int
	Reason      string
	Registry    string
	Cache       string
}

// UserSkillDirs returns the user-level skill directories under home, in
// precedence order.
func UserSkillDirs(home string) []string {
	return []string{
		filepath.Join(home, ".pi", "agent", "skills"),
		filepath.Join(home, ".config", "agents", "skills"),
		filepath.Join(home, ".agents", "skills"),
		filepath.Join(home, ".claude", "skills"),
	}
}

// ProjectSkillDirs returns the project-level skill directories under cwd, in
// precedence order.
func ProjectSkillDirs(cwd string) []string {
	return []string{
		filepath.Join(cwd, "skills"),
		filepath.Join(cwd, ".claude", "skills"),
		filepath.Join(cwd, ".pi", "skills"),
		filepath.Join(cwd, ".agent", "skills"),
		filepath.Join(cwd, ".agents", "skills"),
		filepath.Join(cwd, atlDirName, "skills"),
	}
}

// Regenerate scans the skill directories and writes the registry and its
// cache file under cwd/.atl. Every call scans and compares bytes; force
// changes nothing.
func Regenerate(cwd, home string, force bool) (Result, error) {
	cwd, err := filepath.Abs(cwd)
	if err != nil {
		return Result{}, fmt.Errorf("resolve cwd: %w", err)
	}
	home, err = filepath.Abs(home)
	if err != nil {
		return Result{}, fmt.Errorf("resolve home: %w", err)
	}

	roots := skillRoots(cwd, home)
	entries := discover(cwd, roots)
	registry := RenderRegistry(cwd, displaySources(cwd, roots), entries)

	if err := os.MkdirAll(filepath.Join(cwd, atlDirName), 0o755); err != nil {
		return Result{}, fmt.Errorf("create .atl directory: %w", err)
	}
	registryPath := filepath.Join(cwd, RegistryRelPath)
	written, err := filemerge.WriteFileAtomic(registryPath, []byte(registry), 0o644)
	if err != nil {
		return Result{}, fmt.Errorf("write registry: %w", err)
	}
	cachePath := filepath.Join(cwd, CacheRelPath)
	if _, err := filemerge.WriteFileAtomic(cachePath, []byte(cacheDocument(registry)), 0o644); err != nil {
		return Result{}, fmt.Errorf("write registry cache: %w", err)
	}

	reason := "unchanged"
	if written.Changed {
		reason = "content-changed"
	}
	return Result{
		Regenerated: written.Changed,
		SkillCount:  len(entries),
		Reason:      reason,
		Registry:    registryPath,
		Cache:       cachePath,
	}, nil
}

// cacheDocument records the digest of the registry text.
func cacheDocument(registry string) string {
	return fmt.Sprintf("{\"schema\":1,\"registry_sha256\":\"%x\"}\n", sha256.Sum256([]byte(registry)))
}

// displaySources shows each root relative to cwd when it lies inside cwd.
func displaySources(cwd string, roots []string) []string {
	sources := make([]string, 0, len(roots))
	for _, root := range roots {
		if rel, err := filepath.Rel(cwd, root); err == nil && ScopeForPath(cwd, root) == projectScope {
			root = rel
		}
		sources = append(sources, root)
	}
	return sources
}

// List returns the skills visible from cwd, one per name, sorted by name.
func List(cwd, home string) []SkillEntry {
	cwd, err := filepath.Abs(cwd)
	if err != nil {
		return nil
	}
	home, err = filepath.Abs(home)
	if err != nil {
		return nil
	}
	return discover(cwd, skillRoots(cwd, home))
}

// skillRoots returns the existing skill directories, project ones first,
// each listed once.
func skillRoots(cwd, home string) []string {
	var roots []string
	seen := map[string]bool{}
	for _, dir := range append(ProjectSkillDirs(cwd), UserSkillDirs(home)...) {
		dir = filepath.Clean(dir)
		if seen[dir] {
			continue
		}
		seen[dir] = true
		if !isDir(dir) {
			continue
		}
		if _, err := os.ReadDir(dir); err != nil {
			continue
		}
		roots = append(roots, dir)
	}
	return roots
}

// discover loads the skills below roots, keeps one entry per name and sorts
// the result by name.
func discover(cwd string, roots []string) []SkillEntry {
	var entries []SkillEntry
	for _, root := range roots {
		for _, file := range skillFilesIn(root) {
			if entry, ok := LoadSkill(file); ok {
				entries = append(entries, entry)
			}
		}
	}
	entries = onePerName(cwd, entries)
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name < entries[j].Name })
	return entries
}

// skillFilesIn returns the SKILL.md files of root: those of its skill
// directories, then those one level below a category directory. Each group
// is sorted by path.
func skillFilesIn(root string) []string {
	children, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var direct, nested []string
	for _, child := range children {
		dir := filepath.Join(root, child.Name())
		if isExcluded(child.Name()) || !isDir(dir) {
			continue
		}
		if file, ok := skillFileIn(dir); ok {
			direct = append(direct, file)
			continue
		}
		if child.IsDir() {
			nested = append(nested, categorySkillFiles(dir)...)
		}
	}
	sort.Strings(direct)
	sort.Strings(nested)
	return append(direct, nested...)
}

// categorySkillFiles returns the SKILL.md files of the real directories
// directly inside category. Symlinks are not followed here.
func categorySkillFiles(category string) []string {
	children, err := os.ReadDir(category)
	if err != nil {
		return nil
	}
	var files []string
	for _, child := range children {
		if !child.IsDir() || isExcluded(child.Name()) {
			continue
		}
		if file, ok := skillFileIn(filepath.Join(category, child.Name())); ok {
			files = append(files, file)
		}
	}
	return files
}

// skillFileIn returns dir's SKILL.md when dir has such an entry that is not
// a directory.
func skillFileIn(dir string) (string, bool) {
	file := filepath.Join(dir, skillFileName)
	info, err := os.Stat(file)
	if err != nil || info.IsDir() {
		return "", false
	}
	return file, true
}

// onePerName keeps, for each name, the first project entry, or the first
// entry when no project entry has that name. Order of first appearance is
// kept.
func onePerName(cwd string, entries []SkillEntry) []SkillEntry {
	position := map[string]int{}
	var winners []SkillEntry
	for _, entry := range entries {
		at, seen := position[entry.Name]
		if !seen {
			position[entry.Name] = len(winners)
			winners = append(winners, entry)
			continue
		}
		if ScopeForPath(cwd, winners[at].Path) != projectScope && ScopeForPath(cwd, entry.Path) == projectScope {
			winners[at] = entry
		}
	}
	return winners
}

// isExcluded reports whether a directory or skill name is left out of the
// registry: the shared references, the registry skill itself and the retired
// sdd-* family.
func isExcluded(name string) bool {
	return name == "_shared" || name == "skill-registry" || strings.HasPrefix(name, "sdd-")
}

// ScopeForPath returns "project" when path lies strictly inside cwd and
// "user" otherwise. The comparison is lexical.
func ScopeForPath(cwd, path string) string {
	rel, err := filepath.Rel(filepath.Clean(cwd), filepath.Clean(path))
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return userScope
	}
	return projectScope
}

// LoadSkill reads the SKILL.md at file. A skill without a frontmatter name
// takes the name of its directory. It reports false for an unreadable file
// and for an excluded name.
func LoadSkill(file string) (SkillEntry, bool) {
	content, err := os.ReadFile(file)
	if err != nil {
		return SkillEntry{}, false
	}
	name, description := parseFrontmatter(string(content))
	if strings.TrimSpace(name) == "" {
		name = filepath.Base(filepath.Dir(file))
	}
	if isExcluded(name) {
		return SkillEntry{}, false
	}
	return SkillEntry{Name: name, Path: file, Description: description}, true
}

var (
	frontmatterMember = regexp.MustCompile(`^([A-Za-z0-9_]+):(.*)$`)
	lineEndings       = strings.NewReplacer("\r\n", "\n", "\r", "\n")
)

const frontmatterFence = "---"

// parseFrontmatter returns the name and description members of the leading
// frontmatter block of source. This is a reduced reading, not YAML: only
// top-level "key: value" lines, folded or literal blocks and one pair of
// surrounding quotes are understood.
func parseFrontmatter(source string) (name, description string) {
	lines, ok := frontmatterLines(source)
	if !ok {
		return "", ""
	}
	for i := 0; i < len(lines); i++ {
		member := frontmatterMember.FindStringSubmatch(lines[i])
		if member == nil {
			continue
		}
		value := strings.TrimSpace(member[2])
		if isBlockIndicator(value) {
			var consumed int
			value, consumed = blockValue(lines[i+1:])
			i += consumed
		} else {
			value = unquote(value)
		}
		switch member[1] {
		case "name":
			name = value
		case "description":
			description = value
		}
	}
	return name, strings.Join(strings.Fields(description), " ")
}

// frontmatterLines returns the lines between the opening fence at the start
// of source and the first later line that starts with a fence.
func frontmatterLines(source string) ([]string, bool) {
	text := lineEndings.Replace(source)
	opening := frontmatterFence + "\n"
	if !strings.HasPrefix(text, opening) {
		return nil, false
	}
	body := text[len(opening):]
	end := strings.Index(body, "\n"+frontmatterFence)
	if end < 0 {
		return nil, false
	}
	return strings.Split(body[:end], "\n"), true
}

func isBlockIndicator(value string) bool {
	switch value {
	case ">", "|", ">-", "|-":
		return true
	}
	return false
}

// blockValue joins the blank and indented lines at the start of lines with
// single spaces and returns how many lines it took.
func blockValue(lines []string) (value string, consumed int) {
	var pieces []string
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" && !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
			break
		}
		pieces = append(pieces, trimmed)
	}
	return strings.Join(pieces, " "), len(pieces)
}

// unquote removes one pair of matching quotes around value.
func unquote(value string) string {
	if len(value) < 2 {
		return value
	}
	first, last := value[0], value[len(value)-1]
	if first == last && (first == '"' || first == '\'') {
		return value[1 : len(value)-1]
	}
	return value
}

// RenderRegistry returns the registry text for the given sources and
// entries, in the order given.
func RenderRegistry(cwd string, sources []string, entries []SkillEntry) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Skill Registry — %s\n\n", filepath.Base(cwd))
	b.WriteString("<!-- Shared disk skill registry; generated by lsh. -->\n\n")
	b.WriteString("## Sources scanned\n\n")
	for _, source := range sources {
		fmt.Fprintf(&b, "- %s\n", source)
	}
	b.WriteString("\n## Contract\n\n")
	b.WriteString("**Delegator use only.** This disk index is not a summary. Pass exact `SKILL.md` paths to subagents.\n\n")
	b.WriteString("`SKILL.md` remains the source of truth. Do not inject generated summaries or compact rules by default; pass paths so subagents load the full runtime contract and preserve author intent.\n\n")
	b.WriteString("## Skills\n\n")
	b.WriteString("| Skill | Trigger / description | Scope | Path |\n")
	b.WriteString("| --- | --- | --- | --- |\n")
	for _, entry := range entries {
		fmt.Fprintf(&b, "| `%s` | %s | %s | `%s` |\n",
			tableCell(entry.Name), tableCell(entry.Description), tableCell(ScopeForPath(cwd, entry.Path)), tableCell(entry.Path))
	}
	b.WriteString("\n## Loading protocol\n\n")
	b.WriteString("1. Match task context and target files against the index's `Trigger / description` column.\n")
	b.WriteString("2. Pass only the matching `Path` values to the subagent under `## Skills to load before work`.\n")
	b.WriteString("3. Instruct the subagent to read those exact `SKILL.md` files before reading, writing, reviewing, testing, or creating artifacts.\n")
	b.WriteString("4. If no matching skill exists, proceed without project skill injection and report `skill_resolution: none`.\n")
	return b.String()
}

// tableCell makes value safe for one Markdown table cell.
func tableCell(value string) string {
	value = strings.ReplaceAll(value, "\n", " ")
	value = strings.ReplaceAll(value, "|", `\|`)
	value = strings.TrimSpace(value)
	if value == "" {
		return emptyCell
	}
	return value
}

// EnsureATLIgnored adds .atl/ to cwd's .gitignore unless a line already
// names it.
func EnsureATLIgnored(cwd string) error {
	path := filepath.Join(cwd, gitignoreName)
	content, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read .gitignore: %w", err)
	}
	existing := string(content)
	for _, line := range strings.Split(existing, "\n") {
		if line = strings.TrimSpace(line); line == ".atl" || line == gitignoreEntry {
			return nil
		}
	}

	var b strings.Builder
	b.WriteString(existing)
	if existing != "" && !strings.HasSuffix(existing, "\n") {
		b.WriteString("\n")
	}
	if !strings.Contains(existing, gitignoreHeading) && !strings.Contains(existing, gitignorePiHeading) {
		b.WriteString(gitignoreHeading + "\n")
	}
	b.WriteString(gitignoreEntry + "\n")
	if _, err := filemerge.WriteFileAtomic(path, []byte(b.String()), 0o644); err != nil {
		return fmt.Errorf("write .gitignore: %w", err)
	}
	return nil
}
