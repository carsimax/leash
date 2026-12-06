package skillregistry_test

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/skillregistry"
)

// Contract tests for docs/specs/go/skillregistry.md, written against the
// exported API only.

func contractDirs(t *testing.T) (cwd, home string) {
	t.Helper()
	root := t.TempDir()
	cwd = filepath.Join(root, "work", "proj")
	home = filepath.Join(root, "home")
	for _, dir := range []string{cwd, home} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", home)
	return cwd, home
}

func contractPut(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func contractSkill(t *testing.T, root, dir, name, desc string) string {
	t.Helper()
	return contractPut(t, filepath.Join(root, filepath.FromSlash(dir), "SKILL.md"), "---\nname: "+name+"\ndescription: "+desc+"\n---\nbody\n")
}

func contractGet(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(raw)
}

func contractGone(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("%s should not exist (lstat err = %v)", path, err)
	}
}

func contractEntries(t *testing.T, got, want []skillregistry.SkillEntry) {
	t.Helper()
	if len(got) == 0 && len(want) == 0 {
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("entries =\n%+v\nwant\n%+v", got, want)
	}
}

func TestContractConstants(t *testing.T) {
	if skillregistry.RegistryRelPath != ".atl/skill-registry.md" || skillregistry.CacheRelPath != ".atl/.skill-registry.cache.json" {
		t.Fatalf("paths = %q, %q", skillregistry.RegistryRelPath, skillregistry.CacheRelPath)
	}
	for got, want := range map[skillregistry.SkipReason]string{
		skillregistry.SkipNone:            "",
		skillregistry.SkipFilesystemRoot:  "filesystem-root",
		skillregistry.SkipHomeDirectory:   "home-directory",
		skillregistry.SkipNoProjectMarker: "no-project-marker",
	} {
		if string(got) != want {
			t.Errorf("skip reason %q, want %q", got, want)
		}
	}
}

func TestContractSkillDirs(t *testing.T) {
	home := filepath.Join("h", "ome")
	wantUser := []string{
		filepath.Join(home, ".pi", "agent", "skills"),
		filepath.Join(home, ".config", "agents", "skills"),
		filepath.Join(home, ".agents", "skills"),
		filepath.Join(home, ".claude", "skills"),
	}
	if got := skillregistry.UserSkillDirs(home); !reflect.DeepEqual(got, wantUser) {
		t.Fatalf("UserSkillDirs = %q, want %q", got, wantUser)
	}
	cwd := filepath.Join("w", "proj")
	wantProject := []string{
		filepath.Join(cwd, "skills"),
		filepath.Join(cwd, ".claude", "skills"),
		filepath.Join(cwd, ".pi", "skills"),
		filepath.Join(cwd, ".agent", "skills"),
		filepath.Join(cwd, ".agents", "skills"),
		filepath.Join(cwd, ".atl", "skills"),
	}
	if got := skillregistry.ProjectSkillDirs(cwd); !reflect.DeepEqual(got, wantProject) {
		t.Fatalf("ProjectSkillDirs = %q, want %q", got, wantProject)
	}
}

func TestContractRefreshSkip(t *testing.T) {
	cwd, home := contractDirs(t)
	root := filepath.VolumeName(cwd) + string(filepath.Separator)

	check := func(name, dir, homeDir string, want skillregistry.SkipReason) {
		t.Helper()
		if got := skillregistry.RefreshSkip(dir, homeDir); got != want {
			t.Fatalf("%s: RefreshSkip(%q, %q) = %q, want %q", name, dir, homeDir, got, want)
		}
	}

	check("root", root, home, skillregistry.SkipFilesystemRoot)
	check("root spelled with dots", filepath.Join(cwd, "..", "..", "..", "..", "..", "..", "..", "..", "..", "..", "..", ".."), home, skillregistry.SkipFilesystemRoot)
	check("root beats home", root, root, skillregistry.SkipFilesystemRoot)
	// Pinned as-is: the two relative spellings of "here" are their own
	// lexical parent and are reported as the filesystem root.
	check("dot", ".", home, skillregistry.SkipFilesystemRoot)
	check("empty", "", home, skillregistry.SkipFilesystemRoot)

	check("no marker", cwd, home, skillregistry.SkipNoProjectMarker)
	check("missing directory", filepath.Join(cwd, "nope"), home, skillregistry.SkipNoProjectMarker)

	// Markers in the home directory never make it a project.
	if err := os.MkdirAll(filepath.Join(home, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".atl"), 0o755); err != nil {
		t.Fatal(err)
	}
	check("home", home, home, skillregistry.SkipHomeDirectory)
	check("home, unclean spellings", home+string(filepath.Separator)+".", filepath.Join(home, "x", ".."), skillregistry.SkipHomeDirectory)
	check("child of home with marker", contractMarker(t, filepath.Join(home, "repo"), ".git", "dir"), home, skillregistry.SkipNone)

	markers := []struct{ name, rel, kind string }{
		{".git directory", ".git", "dir"},
		{".git file", ".git", "file"},
		{".git dangling symlink", ".git", "dangling"},
		{".atl directory", ".atl", "dir"},
		{"skills", "skills", "dir"},
		{".claude/skills", ".claude/skills", "dir"},
		{".pi/skills", ".pi/skills", "dir"},
		{".agent/skills", ".agent/skills", "dir"},
		{".agents/skills", ".agents/skills", "dir"},
		{".atl/skills", ".atl/skills", "dir"},
		{"skills symlinked to a directory", "skills", "dirlink"},
	}
	for i, m := range markers {
		dir := contractMarker(t, filepath.Join(cwd, fmt.Sprintf("m%d", i)), m.rel, m.kind)
		check(m.name, dir, home, skillregistry.SkipNone)
	}

	nonMarkers := []struct{ name, rel, kind string }{
		{".atl file", ".atl", "file"},
		{"skills file", "skills", "file"},
		{".claude without skills", ".claude", "dir"},
		{".github", ".github", "dir"},
		{"go.mod", "go.mod", "file"},
		{"skills dangling symlink", "skills", "dangling"},
	}
	for i, m := range nonMarkers {
		dir := contractMarker(t, filepath.Join(cwd, fmt.Sprintf("n%d", i)), m.rel, m.kind)
		check(m.name, dir, home, skillregistry.SkipNoProjectMarker)
	}

	// The check never writes.
	contractGone(t, filepath.Join(cwd, ".atl"))
}

func contractMarker(t *testing.T, dir, rel, kind string) string {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	var err error
	switch kind {
	case "dir":
		err = os.MkdirAll(path, 0o755)
	case "file":
		err = os.WriteFile(path, []byte("x"), 0o644)
	case "dangling":
		err = os.Symlink(filepath.Join(dir, "does-not-exist"), path)
	case "dirlink":
		target := filepath.Join(dir, "real-target")
		if err = os.MkdirAll(target, 0o755); err == nil {
			err = os.Symlink(target, path)
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestContractScopeForPath(t *testing.T) {
	sep := string(filepath.Separator)
	cwd := sep + filepath.Join("w", "proj")
	cases := []struct {
		path, want string
	}{
		{filepath.Join(cwd, "skills", "a", "SKILL.md"), "project"},
		{filepath.Join(cwd, "x"), "project"},
		{filepath.Join(cwd, "..hidden", "SKILL.md"), "project"},
		{cwd + sep + "a" + sep + ".." + sep + "b", "project"},
		{cwd, "user"},
		{cwd + sep, "user"},
		{filepath.Dir(cwd), "user"},
		{cwd + "-sibling" + sep + "SKILL.md", "user"},
		{sep + filepath.Join("home", ".claude", "skills", "a", "SKILL.md"), "user"},
		{cwd + sep + ".." + sep + "other", "user"},
		{filepath.Join("relative", "SKILL.md"), "user"},
	}
	for _, tc := range cases {
		if got := skillregistry.ScopeForPath(cwd, tc.path); got != tc.want {
			t.Errorf("ScopeForPath(%q, %q) = %q, want %q", cwd, tc.path, got, tc.want)
		}
	}
	// Both relative: compared lexically, without a working directory.
	if got := skillregistry.ScopeForPath("proj", filepath.Join("proj", "skills", "a")); got != "project" {
		t.Errorf("relative pair = %q, want project", got)
	}
	if got := skillregistry.ScopeForPath(cwd+sep+"."+sep, filepath.Join(cwd, "x")); got != "project" {
		t.Errorf("unclean cwd = %q, want project", got)
	}
}

const contractRegistryTail = "\n## Loading protocol\n\n" +
	"1. Match task context and target files against the index's `Trigger / description` column.\n" +
	"2. Pass only the matching `Path` values to the subagent under `## Skills to load before work`.\n" +
	"3. Instruct the subagent to read those exact `SKILL.md` files before reading, writing, reviewing, testing, or creating artifacts.\n" +
	"4. If no matching skill exists, proceed without project skill injection and report `skill_resolution: none`.\n"

func contractRegistry(project string, sources, rows []string) string {
	var b strings.Builder
	b.WriteString("# Skill Registry — " + project + "\n\n")
	b.WriteString("<!-- Shared disk skill registry; generated by lsh. -->\n\n")
	b.WriteString("## Sources scanned\n\n")
	for _, src := range sources {
		b.WriteString("- " + src + "\n")
	}
	b.WriteString("\n## Contract\n\n")
	b.WriteString("**Delegator use only.** This disk index is not a summary. Pass exact `SKILL.md` paths to subagents.\n\n")
	b.WriteString("`SKILL.md` remains the source of truth. Do not inject generated summaries or compact rules by default; pass paths so subagents load the full runtime contract and preserve author intent.\n\n")
	b.WriteString("## Skills\n\n")
	b.WriteString("| Skill | Trigger / description | Scope | Path |\n")
	b.WriteString("| --- | --- | --- | --- |\n")
	for _, row := range rows {
		b.WriteString(row + "\n")
	}
	b.WriteString(contractRegistryTail)
	return b.String()
}

func TestContractRenderRegistry(t *testing.T) {
	sep := string(filepath.Separator)
	cwd := sep + filepath.Join("w", "my proj")
	inside := filepath.Join(cwd, "skills", "a", "SKILL.md")
	outside := sep + filepath.Join("home", ".claude", "skills", "b", "SKILL.md")

	t.Run("rows keep the given order and carry their scope", func(t *testing.T) {
		got := skillregistry.RenderRegistry(cwd, []string{"skills", sep + "abs" + sep + "dir"}, []skillregistry.SkillEntry{
			{Name: "zeta", Path: inside, Description: "Use when Z"},
			{Name: "alpha", Path: outside, Description: "Use when A"},
		})
		want := contractRegistry("my proj", []string{"skills", sep + "abs" + sep + "dir"}, []string{
			"| `zeta` | Use when Z | project | `" + inside + "` |",
			"| `alpha` | Use when A | user | `" + outside + "` |",
		})
		if got != want {
			t.Fatalf("registry =\n%s\nwant\n%s", got, want)
		}
	})

	t.Run("no sources and no entries", func(t *testing.T) {
		got := skillregistry.RenderRegistry(cwd, nil, nil)
		if want := contractRegistry("my proj", nil, nil); got != want {
			t.Fatalf("registry =\n%s\nwant\n%s", got, want)
		}
		if !strings.Contains(got, "## Sources scanned\n\n\n## Contract\n") || !strings.Contains(got, "| --- | --- | --- | --- |\n\n## Loading protocol\n") {
			t.Fatalf("empty sections are not laid out as specified:\n%s", got)
		}
		if !strings.HasSuffix(got, "`skill_resolution: none`.\n") || strings.HasSuffix(got, "\n\n") {
			t.Fatal("registry must end in exactly one newline")
		}
	})

	t.Run("cells are escaped", func(t *testing.T) {
		got := skillregistry.RenderRegistry(cwd, nil, []skillregistry.SkillEntry{
			{Name: " a|b ", Path: " " + outside + "|x\ny ", Description: " one\ntwo | three "},
			{Name: "", Path: "", Description: " \n "},
		})
		want := contractRegistry("my proj", nil, []string{
			"| `a\\|b` | one two \\| three | user | `" + outside + "\\|x y` |",
			"| `—` | — | user | `—` |",
		})
		if got != want {
			t.Fatalf("registry =\n%s\nwant\n%s", got, want)
		}
	})

	t.Run("title is the last element of cwd as given", func(t *testing.T) {
		for cwd, project := range map[string]string{"rel" + sep + "name": "name", sep + "trailing" + sep: "trailing", ".": ".", sep: sep} {
			got := skillregistry.RenderRegistry(cwd, nil, nil)
			if !strings.HasPrefix(got, "# Skill Registry — "+project+"\n\n<!-- ") {
				t.Errorf("cwd %q: registry starts with %q", cwd, strings.SplitN(got, "\n", 2)[0])
			}
		}
	})
}

func TestContractLoadSkillFrontmatter(t *testing.T) {
	cases := []struct {
		name, source       string
		wantName, wantDesc string
	}{
		{"plain", "---\nname: alpha\ndescription: Use when A\n---\nbody\n", "alpha", "Use when A"},
		{"no space after colon, extra spaces", "---\nname:alpha\ndescription:   spaced    out   \n---\n", "alpha", "spaced out"},
		{"double quotes", "---\nname: \"alpha\"\ndescription: \"Use: when\"\n---\n", "alpha", "Use: when"},
		{"single quotes", "---\nname: 'alpha'\ndescription: 'it''s'\n---\n", "alpha", "it''s"},
		{"mismatched quotes stay", "---\nname: alpha\ndescription: \"open'\n---\n", "alpha", "\"open'"},
		{"lone quote stays", "---\nname: alpha\ndescription: \"\n---\n", "alpha", "\""},
		{"empty quotes", "---\nname: alpha\ndescription: \"\"\n---\n", "alpha", ""},
		{"value containing a colon", "---\nname: alpha\ndescription: a: b # c\n---\n", "alpha", "a: b # c"},
		{"CRLF", "---\r\nname: alpha\r\ndescription: Use when A\r\n---\r\nbody\r\n", "alpha", "Use when A"},
		{"lone CR", "---\rname: alpha\rdescription: Use when A\r---\r", "alpha", "Use when A"},
		{"folded block", "---\nname: alpha\ndescription: >\n  first line\n  second   line\n\n  after blank\nlicense: MIT\n---\n", "alpha", "first line second line after blank"},
		{"literal block", "---\nname: alpha\ndescription: |\n\tfirst\n\tsecond\n---\n", "alpha", "first second"},
		{"strip indicators", "---\ndescription: >-\n  a\n  b\nname: |-\n  alpha\n---\n", "alpha", "a b"},
		{"block ends at the first unindented line", "---\ndescription: >\n  kept\nnot kept\n  nor this\nname: alpha\n---\n", "alpha", "kept"},
		{"unsupported indicator is literal", "---\nname: alpha\ndescription: >+\n  ignored\n---\n", "alpha", ">+"},
		{"plain continuation lines are ignored", "---\nname: alpha\ndescription: first\n  second\n---\n", "alpha", "first"},
		{"indented keys are ignored", "---\nmetadata:\n  name: inner\n  description: inner\nname: alpha\n---\n", "alpha", ""},
		{"last occurrence wins", "---\nname: first\nname: alpha\ndescription: one\ndescription: two\n---\n", "alpha", "two"},
		{"other keys are ignored", "---\nname: alpha\nlicense: MIT\nallowed-tools: x\ndescription: d\n---\n", "alpha", "d"},
		{"keys are case-sensitive", "---\nName: other\nname: alpha\nDescription: no\n---\n", "alpha", ""},
		{"closing fence needs only the three dashes", "---\nname: alpha\n---and more\ndescription: late\n", "alpha", ""},
		{"closing fence at end of file", "---\nname: alpha\ndescription: d\n---", "alpha", "d"},
		{"body is not read", "---\nname: alpha\n---\ndescription: from body\n", "alpha", ""},

		{"no frontmatter", "# Title\nname: other\n", "dirname", ""},
		{"empty file", "", "dirname", ""},
		{"unterminated frontmatter", "---\nname: other\ndescription: d\n", "dirname", ""},
		{"leading blank line", "\n---\nname: other\n---\n", "dirname", ""},
		{"byte order mark", "\xEF\xBB\xBF---\nname: other\n---\n", "dirname", ""},
		{"fence with trailing space", "--- \nname: other\n---\n", "dirname", ""},
		{"missing name", "---\ndescription: only\n---\n", "dirname", "only"},
		{"blank name", "---\nname:   \ndescription: d\n---\n", "dirname", "d"},
		{"empty quoted name", "---\nname: \"\"\ndescription: d\n---\n", "dirname", "d"},
		// Pinned as-is: a fence pair with nothing between is not recognized.
		{"empty frontmatter", "---\n---\nname: other\n", "dirname", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			file := contractPut(t, filepath.Join(t.TempDir(), "dirname", "SKILL.md"), tc.source)
			entry, ok := skillregistry.LoadSkill(file)
			want := skillregistry.SkillEntry{Name: tc.wantName, Path: file, Description: tc.wantDesc}
			if !ok || entry != want {
				t.Fatalf("LoadSkill = %+v, %v; want %+v, true", entry, ok, want)
			}
		})
	}
}

func TestContractLoadSkillRejections(t *testing.T) {
	root := t.TempDir()
	zero := skillregistry.SkillEntry{}

	if entry, ok := skillregistry.LoadSkill(filepath.Join(root, "missing", "SKILL.md")); ok || entry != zero {
		t.Fatalf("missing file = %+v, %v", entry, ok)
	}
	if err := os.MkdirAll(filepath.Join(root, "isdir", "SKILL.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	if entry, ok := skillregistry.LoadSkill(filepath.Join(root, "isdir", "SKILL.md")); ok || entry != zero {
		t.Fatalf("directory = %+v, %v", entry, ok)
	}

	excluded := []struct{ dir, name string }{
		{"fine", "sdd-apply"},
		{"fine", "sdd-"},
		{"fine", "skill-registry"},
		{"fine", "_shared"},
		{"sdd-init", ""},
		{"skill-registry", ""},
		{"_shared", ""},
	}
	for i, tc := range excluded {
		source := "---\ndescription: d\n---\n"
		if tc.name != "" {
			source = "---\nname: " + tc.name + "\ndescription: d\n---\n"
		}
		file := contractPut(t, filepath.Join(root, fmt.Sprint(i), tc.dir, "SKILL.md"), source)
		if entry, ok := skillregistry.LoadSkill(file); ok || entry != zero {
			t.Fatalf("dir %q name %q = %+v, %v; want excluded", tc.dir, tc.name, entry, ok)
		}
	}

	// The frontmatter name decides, not the directory; near misses load.
	allowed := []struct{ dir, name, want string }{
		{"sdd-init", "renamed", "renamed"},
		{"fine", "sdd", "sdd"},
		{"fine", "my-sdd-thing", "my-sdd-thing"},
		{"fine", "SDD-x", "SDD-x"},
		{"fine", "skill-registry-extra", "skill-registry-extra"},
		{"fine", "shared", "shared"},
	}
	for i, tc := range allowed {
		file := contractPut(t, filepath.Join(root, "ok", fmt.Sprint(i), tc.dir, "SKILL.md"), "---\nname: "+tc.name+"\n---\n")
		entry, ok := skillregistry.LoadSkill(file)
		if !ok || entry.Name != tc.want || entry.Path != file {
			t.Fatalf("dir %q name %q = %+v, %v; want loaded as %q", tc.dir, tc.name, entry, ok, tc.want)
		}
	}

	// The file name itself is not checked and the path is returned as given.
	other := contractPut(t, filepath.Join(root, "any", "README.txt"), "---\nname: readme\n---\n")
	rel, err := filepath.Rel(mustGetwd(t), other)
	if err == nil {
		if entry, ok := skillregistry.LoadSkill(rel); !ok || entry.Path != rel || entry.Name != "readme" {
			t.Fatalf("relative path = %+v, %v", entry, ok)
		}
	}
}

func mustGetwd(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return wd
}

func TestContractListDiscovery(t *testing.T) {
	t.Run("nothing to scan", func(t *testing.T) {
		cwd, home := contractDirs(t)
		if got := skillregistry.List(cwd, home); len(got) != 0 {
			t.Fatalf("List = %+v, want none", got)
		}
		if got := skillregistry.List(filepath.Join(cwd, "missing"), filepath.Join(home, "missing")); len(got) != 0 {
			t.Fatalf("List(missing dirs) = %+v, want none", got)
		}
		contractGone(t, filepath.Join(cwd, ".atl"))
	})

	t.Run("layout rules inside one root", func(t *testing.T) {
		cwd, home := contractDirs(t)
		root := filepath.Join(cwd, "skills")
		direct := contractSkill(t, root, "direct", "direct", "d")
		nested := contractSkill(t, root, "category/nested", "nested", "n")
		// Ignored: below a direct skill, two levels below a category, a loose
		// file, excluded directory names, a category behind a symlink.
		contractSkill(t, root, "direct/inner", "inner-of-direct", "x")
		contractSkill(t, root, "category/group/deep", "too-deep", "x")
		contractPut(t, filepath.Join(root, "SKILL.md"), "---\nname: at-root\n---\n")
		contractPut(t, filepath.Join(root, "loose.md"), "---\nname: loose\n---\n")
		contractSkill(t, root, "_shared", "from-shared-dir", "x")
		contractSkill(t, root, "skill-registry", "from-registry-dir", "x")
		contractSkill(t, root, "sdd-apply", "from-sdd-dir", "x")
		contractSkill(t, root, "category/sdd-nested", "from-nested-sdd-dir", "x")
		contractSkill(t, root, "_shared/inside", "inside-excluded-category", "x")
		contractSkill(t, root, "category/by-name", "sdd-by-name", "x")
		if err := os.MkdirAll(filepath.Join(root, "category", "isdir", "SKILL.md"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(root, "empty-category"), 0o755); err != nil {
			t.Fatal(err)
		}

		outside := filepath.Join(filepath.Dir(cwd), "outside")
		linkedSkill := contractSkill(t, outside, "linked-skill", "linked-direct", "l")
		contractSkill(t, outside, "linked-category/member", "behind-linked-category", "x")
		contractSkill(t, outside, "linked-member", "behind-linked-member", "x")
		for link, target := range map[string]string{
			filepath.Join(root, "via-link"):                filepath.Dir(linkedSkill),
			filepath.Join(root, "linked-category"):         filepath.Join(outside, "linked-category"),
			filepath.Join(root, "category", "linked-memb"): filepath.Join(outside, "linked-member"),
			filepath.Join(root, "dangling"):                filepath.Join(outside, "nope"),
		} {
			if err := os.Symlink(target, link); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
		}

		contractEntries(t, skillregistry.List(cwd, home), []skillregistry.SkillEntry{
			{Name: "direct", Path: direct, Description: "d"},
			// Reported through the link, not the resolved target.
			{Name: "linked-direct", Path: filepath.Join(root, "via-link", "SKILL.md"), Description: "l"},
			{Name: "nested", Path: nested, Description: "n"},
		})
	})

	t.Run("result is sorted by name and deduplicated", func(t *testing.T) {
		cwd, home := contractDirs(t)
		// Same name inside one root: a direct skill precedes a nested one even
		// when its path sorts later; among direct skills the lower path wins.
		directZ := contractSkill(t, filepath.Join(cwd, "skills"), "zzz", "dup-in-root", "direct")
		contractSkill(t, filepath.Join(cwd, "skills"), "aaa/member", "dup-in-root", "nested")
		lowPath := contractSkill(t, filepath.Join(cwd, "skills"), "foo-bar", "dup-direct", "foo-bar")
		contractSkill(t, filepath.Join(cwd, "skills"), "foo", "dup-direct", "foo")
		// Same name in two project roots: the earlier root wins.
		firstRoot := contractSkill(t, filepath.Join(cwd, ".claude", "skills"), "p", "dup-project", "claude")
		contractSkill(t, filepath.Join(cwd, ".atl", "skills"), "p", "dup-project", "atl")
		// Project beats user, whatever the root order.
		project := contractSkill(t, filepath.Join(cwd, ".atl", "skills"), "u", "dup-scope", "project")
		contractSkill(t, filepath.Join(home, ".pi", "agent", "skills"), "u", "dup-scope", "user")
		// Same name in two user roots: the earlier root wins.
		contractSkill(t, filepath.Join(home, ".claude", "skills"), "g", "dup-user", "claude")
		firstUser := contractSkill(t, filepath.Join(home, ".config", "agents", "skills"), "g", "dup-user", "config")
		upper := contractSkill(t, filepath.Join(home, ".agents", "skills"), "upper", "Zed", "byte order")
		// A directory without a frontmatter name takes the directory name.
		byDir := contractPut(t, filepath.Join(home, ".claude", "skills", "by-dir", "SKILL.md"), "no frontmatter\n")

		contractEntries(t, skillregistry.List(cwd, home), []skillregistry.SkillEntry{
			{Name: "Zed", Path: upper, Description: "byte order"},
			{Name: "by-dir", Path: byDir, Description: ""},
			{Name: "dup-direct", Path: lowPath, Description: "foo-bar"},
			{Name: "dup-in-root", Path: directZ, Description: "direct"},
			{Name: "dup-project", Path: firstRoot, Description: "claude"},
			{Name: "dup-scope", Path: project, Description: "project"},
			{Name: "dup-user", Path: firstUser, Description: "config"},
		})
		contractGone(t, filepath.Join(cwd, ".atl", "skill-registry.md"))
	})

	t.Run("relative directories are resolved against the working directory", func(t *testing.T) {
		cwd, home := contractDirs(t)
		skill := contractSkill(t, filepath.Join(cwd, "skills"), "a", "a", "d")
		t.Chdir(filepath.Dir(cwd))
		got := skillregistry.List(filepath.Base(cwd), home)
		if len(got) != 1 || got[0].Name != "a" || !filepath.IsAbs(got[0].Path) || !sameFile(t, got[0].Path, skill) {
			t.Fatalf("List = %+v, want one absolute entry for %s", got, skill)
		}
	})
}

func sameFile(t *testing.T, a, b string) bool {
	t.Helper()
	ai, errA := os.Stat(a)
	bi, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(ai, bi)
}

func TestContractRegenerate(t *testing.T) {
	cwd, home := contractDirs(t)
	projectSkill := contractSkill(t, filepath.Join(cwd, ".claude", "skills"), "beta", "beta", "Use | when B")
	userSkill := contractSkill(t, filepath.Join(home, ".agents", "skills"), "alpha", "alpha", "Use when A")
	if err := os.MkdirAll(filepath.Join(home, ".claude", "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	registry := filepath.Join(cwd, ".atl", "skill-registry.md")
	cache := filepath.Join(cwd, ".atl", ".skill-registry.cache.json")

	res, err := skillregistry.Regenerate(cwd, home, false)
	if err != nil {
		t.Fatal(err)
	}
	want := skillregistry.Result{Regenerated: true, SkillCount: 2, Reason: "content-changed", Registry: registry, Cache: cache}
	if res != want {
		t.Fatalf("result = %+v, want %+v", res, want)
	}
	// Sources: existing roots only, project roots first, inside cwd shown
	// relative and outside shown absolute.
	wantRegistry := contractRegistry("proj",
		[]string{filepath.Join(".claude", "skills"), filepath.Join(home, ".agents", "skills"), filepath.Join(home, ".claude", "skills")},
		[]string{
			"| `alpha` | Use when A | user | `" + userSkill + "` |",
			"| `beta` | Use \\| when B | project | `" + projectSkill + "` |",
		})
	if got := contractGet(t, registry); got != wantRegistry {
		t.Fatalf("registry =\n%s\nwant\n%s", got, wantRegistry)
	}
	wantCache := fmt.Sprintf("{\"schema\":1,\"registry_sha256\":\"%x\"}\n", sha256.Sum256([]byte(wantRegistry)))
	if got := contractGet(t, cache); got != wantCache {
		t.Fatalf("cache = %q, want %q", got, wantCache)
	}
	for path, mode := range map[string]os.FileMode{registry: 0o644, cache: 0o644, filepath.Dir(registry): 0o755} {
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != mode {
			t.Fatalf("mode of %s = %v, %v; want %o", path, info.Mode().Perm(), err, mode)
		}
	}
	if got := skillregistry.RenderRegistry(cwd, []string{filepath.Join(".claude", "skills"), filepath.Join(home, ".agents", "skills"), filepath.Join(home, ".claude", "skills")}, skillregistry.List(cwd, home)); got != wantRegistry {
		t.Fatal("the registry file is not RenderRegistry over List")
	}
	// .gitignore is a separate, explicit step.
	contractGone(t, filepath.Join(cwd, ".gitignore"))

	t.Run("unchanged, with or without force", func(t *testing.T) {
		before, err := os.Stat(registry)
		if err != nil {
			t.Fatal(err)
		}
		for _, force := range []bool{false, true} {
			res, err := skillregistry.Regenerate(cwd, home, force)
			unchanged := skillregistry.Result{SkillCount: 2, Reason: "unchanged", Registry: registry, Cache: cache}
			if err != nil || res != unchanged {
				t.Fatalf("force=%v: result = %+v, %v; want %+v", force, res, err, unchanged)
			}
		}
		after, err := os.Stat(registry)
		if err != nil || !os.SameFile(before, after) || !before.ModTime().Equal(after.ModTime()) {
			t.Fatal("an identical registry was rewritten")
		}
	})

	t.Run("cache is repaired without reporting a regeneration", func(t *testing.T) {
		for _, damage := range []func() error{
			func() error { return os.Remove(cache) },
			func() error { return os.WriteFile(cache, []byte("{}"), 0o644) },
		} {
			if err := damage(); err != nil {
				t.Fatal(err)
			}
			res, err := skillregistry.Regenerate(cwd, home, false)
			if err != nil || res.Regenerated || res.Reason != "unchanged" {
				t.Fatalf("result = %+v, %v", res, err)
			}
			if got := contractGet(t, cache); got != wantCache {
				t.Fatalf("cache = %q, want %q", got, wantCache)
			}
		}
	})

	t.Run("registry is compared by content, not by cache", func(t *testing.T) {
		if err := os.WriteFile(registry, []byte("tampered\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		res, err := skillregistry.Regenerate(cwd, home, false)
		if err != nil || !res.Regenerated || res.Reason != "content-changed" {
			t.Fatalf("result = %+v, %v", res, err)
		}
		if got := contractGet(t, registry); got != wantRegistry {
			t.Fatal("registry was not restored")
		}
	})

	t.Run("a description edit regenerates", func(t *testing.T) {
		contractSkill(t, filepath.Join(home, ".agents", "skills"), "alpha", "alpha", "Use when A2")
		res, err := skillregistry.Regenerate(cwd, home, false)
		if err != nil || !res.Regenerated || res.SkillCount != 2 {
			t.Fatalf("result = %+v, %v", res, err)
		}
		got := contractGet(t, registry)
		if !strings.Contains(got, "| `alpha` | Use when A2 | user |") {
			t.Fatalf("registry =\n%s", got)
		}
		if want := fmt.Sprintf("{\"schema\":1,\"registry_sha256\":\"%x\"}\n", sha256.Sum256([]byte(got))); contractGet(t, cache) != want {
			t.Fatal("cache does not describe the new registry")
		}
	})
}

func TestContractRegenerateWithoutSkillsAndRelativeDirs(t *testing.T) {
	cwd, home := contractDirs(t)
	t.Chdir(filepath.Dir(cwd))
	res, err := skillregistry.Regenerate("proj", filepath.Join("..", "home"), false)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Regenerated || res.SkillCount != 0 || res.Reason != "content-changed" {
		t.Fatalf("result = %+v", res)
	}
	if !filepath.IsAbs(res.Registry) || !filepath.IsAbs(res.Cache) ||
		filepath.Base(res.Registry) != "skill-registry.md" || filepath.Base(res.Cache) != ".skill-registry.cache.json" ||
		filepath.Dir(res.Registry) != filepath.Dir(res.Cache) || filepath.Base(filepath.Dir(res.Registry)) != ".atl" {
		t.Fatalf("paths = %q, %q", res.Registry, res.Cache)
	}
	// Only .atl/ existed as nothing else: it is not a source (its skills
	// subdirectory is absent), so the source list is empty.
	if got, want := contractGet(t, filepath.Join(cwd, ".atl", "skill-registry.md")), contractRegistry("proj", nil, nil); got != want {
		t.Fatalf("registry =\n%s\nwant\n%s", got, want)
	}
	_ = home
}

func TestContractRegenerateErrors(t *testing.T) {
	t.Run(".atl is a file", func(t *testing.T) {
		cwd, home := contractDirs(t)
		contractPut(t, filepath.Join(cwd, ".atl"), "x")
		res, err := skillregistry.Regenerate(cwd, home, false)
		if err == nil || !strings.HasPrefix(err.Error(), "create .atl directory: ") {
			t.Fatalf("error = %v", err)
		}
		if res != (skillregistry.Result{}) {
			t.Fatalf("result = %+v, want zero value", res)
		}
		if contractGet(t, filepath.Join(cwd, ".atl")) != "x" {
			t.Fatal("blocking file changed")
		}
	})

	t.Run("registry path is a directory", func(t *testing.T) {
		cwd, home := contractDirs(t)
		if err := os.MkdirAll(filepath.Join(cwd, ".atl", "skill-registry.md"), 0o755); err != nil {
			t.Fatal(err)
		}
		res, err := skillregistry.Regenerate(cwd, home, false)
		if err == nil || !strings.HasPrefix(err.Error(), "write registry: ") {
			t.Fatalf("error = %v", err)
		}
		if res != (skillregistry.Result{}) {
			t.Fatalf("result = %+v, want zero value", res)
		}
		contractGone(t, filepath.Join(cwd, ".atl", ".skill-registry.cache.json"))
	})

	t.Run("cache path is a directory", func(t *testing.T) {
		cwd, home := contractDirs(t)
		if err := os.MkdirAll(filepath.Join(cwd, ".atl", ".skill-registry.cache.json"), 0o755); err != nil {
			t.Fatal(err)
		}
		res, err := skillregistry.Regenerate(cwd, home, false)
		if err == nil || !strings.HasPrefix(err.Error(), "write registry cache: ") {
			t.Fatalf("error = %v", err)
		}
		if res != (skillregistry.Result{}) {
			t.Fatalf("result = %+v, want zero value", res)
		}
		// The registry is published before the cache and is not rolled back.
		if got, want := contractGet(t, filepath.Join(cwd, ".atl", "skill-registry.md")), contractRegistry("proj", nil, nil); got != want {
			t.Fatalf("registry =\n%s", got)
		}
	})
}

func TestContractEnsureATLIgnored(t *testing.T) {
	const header = "# Local AI runtime state\n"
	cases := []struct {
		name, before, after string
	}{
		{"empty file", "", header + ".atl/\n"},
		{"appends after a final newline", "node_modules/\n", "node_modules/\n" + header + ".atl/\n"},
		{"adds the missing final newline", "node_modules/", "node_modules/\n" + header + ".atl/\n"},
		{"existing header is not repeated", "# Local AI runtime state\n.codegraph/\n", "# Local AI runtime state\n.codegraph/\n.atl/\n"},
		{"older header counts too", "x\n# Local Pi runtime state\n.pi/\n", "x\n# Local Pi runtime state\n.pi/\n.atl/\n"},
		{"header text anywhere counts", "foo # Local AI runtime state bar", "foo # Local AI runtime state bar\n.atl/\n"},
		{"already ignored with slash", "a\n.atl/\nb\n", "a\n.atl/\nb\n"},
		{"already ignored without slash", ".atl", ".atl"},
		{"already ignored, padded, CRLF", "a\r\n  .atl/\t\r\nb\r\n", "a\r\n  .atl/\t\r\nb\r\n"},
		{"anchored pattern is not recognized", "/.atl/\n", "/.atl/\n" + header + ".atl/\n"},
		{"wildcard pattern is not recognized", ".atl/*\n", ".atl/*\n" + header + ".atl/\n"},
		{"negation is not recognized", "!.atl/\n", "!.atl/\n" + header + ".atl/\n"},
		{"comment is not recognized", "# .atl/\n", "# .atl/\n" + header + ".atl/\n"},
		{"CRLF file gets LF additions", "a\r\n", "a\r\n" + header + ".atl/\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cwd, _ := contractDirs(t)
			path := filepath.Join(cwd, ".gitignore")
			if err := os.WriteFile(path, []byte(tc.before), 0o600); err != nil {
				t.Fatal(err)
			}
			before, _ := os.Stat(path)
			if err := skillregistry.EnsureATLIgnored(cwd); err != nil {
				t.Fatal(err)
			}
			if got := contractGet(t, path); got != tc.after {
				t.Fatalf(".gitignore = %q, want %q", got, tc.after)
			}
			after, _ := os.Stat(path)
			if after.Mode().Perm() != 0o600 {
				t.Fatalf("mode = %v, want the existing 0600 kept", after.Mode().Perm())
			}
			if tc.before == tc.after && !os.SameFile(before, after) {
				t.Fatal("an already ignoring file was rewritten")
			}
			if err := skillregistry.EnsureATLIgnored(cwd); err != nil {
				t.Fatal(err)
			}
			if got := contractGet(t, path); got != tc.after {
				t.Fatalf("second call changed .gitignore to %q", got)
			}
		})
	}

	t.Run("creates the file", func(t *testing.T) {
		cwd, _ := contractDirs(t)
		if err := skillregistry.EnsureATLIgnored(cwd); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(cwd, ".gitignore")
		if got := contractGet(t, path); got != header+".atl/\n" {
			t.Fatalf(".gitignore = %q", got)
		}
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o644 {
			t.Fatalf("mode = %v, %v; want 0644", info.Mode().Perm(), err)
		}
		contractGone(t, filepath.Join(cwd, ".atl"))
	})

	// Pinned as-is: a missing directory is created to hold the new file.
	t.Run("creates a missing directory", func(t *testing.T) {
		cwd, _ := contractDirs(t)
		dir := filepath.Join(cwd, "not", "yet")
		if err := skillregistry.EnsureATLIgnored(dir); err != nil {
			t.Fatal(err)
		}
		if got := contractGet(t, filepath.Join(dir, ".gitignore")); got != header+".atl/\n" {
			t.Fatalf(".gitignore = %q", got)
		}
	})

	t.Run("read error", func(t *testing.T) {
		cwd, _ := contractDirs(t)
		if err := os.Mkdir(filepath.Join(cwd, ".gitignore"), 0o755); err != nil {
			t.Fatal(err)
		}
		err := skillregistry.EnsureATLIgnored(cwd)
		if err == nil || !strings.HasPrefix(err.Error(), "read .gitignore: ") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("symlinked .gitignore", func(t *testing.T) {
		cwd, _ := contractDirs(t)
		path := filepath.Join(cwd, ".gitignore")
		target := contractPut(t, filepath.Join(cwd, "real-ignore"), "a\n")
		if err := os.Symlink(target, path); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		err := skillregistry.EnsureATLIgnored(cwd)
		want := "write .gitignore: read existing file \"" + path + "\": refusing to read symlink \"" + path + "\""
		if err == nil || err.Error() != want {
			t.Fatalf("error = %v, want %q", err, want)
		}
		if contractGet(t, target) != "a\n" {
			t.Fatal("symlink target changed")
		}
		// A target that already ignores .atl is read through the link.
		if err := os.WriteFile(target, []byte(".atl/\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := skillregistry.EnsureATLIgnored(cwd); err != nil {
			t.Fatalf("already ignored through the link: %v", err)
		}
	})
}
