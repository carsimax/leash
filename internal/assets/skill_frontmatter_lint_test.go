package assets

import (
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"testing"
	"unicode/utf8"
)

// skillFrontmatter holds the fields the lint reads from a SKILL.md header.
type skillFrontmatter struct {
	name           string
	description    string
	descriptionRaw string
	keys           []string
}

var allowedSkillFrontmatterKeys = map[string]bool{
	"name":                     true,
	"description":              true,
	"license":                  true,
	"metadata":                 true,
	"version":                  true,
	"user-invocable":           true,
	"disable-model-invocation": true,
}

const (
	skillDescriptionBudget = 160
	// lsh-bench copies its description byte for byte from an external source.
	lshBenchSkillPath        = "skills/lsh-bench/SKILL.md"
	lshBenchDescriptionLimit = 194
)

func embeddedSkillPaths(t *testing.T) []string {
	t.Helper()
	var paths []string
	err := fs.WalkDir(FS, "skills", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(path, "/SKILL.md") {
			paths = append(paths, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk embedded skills: %v", err)
	}
	if len(paths) == 0 {
		t.Fatal("no embedded SKILL.md files found")
	}
	sort.Strings(paths)
	return paths
}

// stripFrontmatterQuotes drops one matching pair of surrounding quotes.
func stripFrontmatterQuotes(s string) string {
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		return s[1 : len(s)-1]
	}
	return s
}

func isFrontmatterQuoted(s string) bool {
	return len(s) >= 2 && (s[0] == '\'' || s[0] == '"') && s[len(s)-1] == s[0]
}

func isIndentedOrEmpty(line string) bool {
	return line == "" || line[0] == ' ' || line[0] == '\t'
}

// parseSkillFrontmatter is a small line parser for the top-level keys of a
// SKILL.md header; it needs no YAML dependency.
func parseSkillFrontmatter(content string) (skillFrontmatter, error) {
	var fm skillFrontmatter

	for strings.HasPrefix(strings.TrimSpace(content), "<!-- section:model-") {
		end := strings.Index(content, "-->")
		if end < 0 {
			break
		}
		content = strings.TrimLeft(content[end+len("-->"):], "\r\n")
	}

	if !strings.HasPrefix(content, "---\n") && !strings.HasPrefix(content, "---\r\n") {
		return fm, errors.New("file does not start with `---`")
	}
	rest := strings.TrimPrefix(content, "---\n")
	rest = strings.TrimPrefix(rest, "---\r\n")
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return fm, errors.New("missing closing `---`")
	}

	lines := strings.Split(rest[:end], "\n")
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if isIndentedOrEmpty(line) {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			return fm, fmt.Errorf("malformed line (no colon): %s", line)
		}
		value = strings.TrimSpace(value)
		fm.keys = append(fm.keys, key)
		switch key {
		case "name":
			fm.name = stripFrontmatterQuotes(value)
		case "description":
			fm.descriptionRaw = value
			if strings.HasPrefix(value, ">") || strings.HasPrefix(value, "|") {
				var pieces []string
				for i+1 < len(lines) && isIndentedOrEmpty(lines[i+1]) {
					i++
					pieces = append(pieces, strings.TrimSpace(lines[i]))
				}
				fm.description = strings.TrimSpace(strings.Join(pieces, " "))
			} else {
				fm.description = stripFrontmatterQuotes(value)
			}
		}
	}

	if fm.name == "" {
		return fm, errors.New("missing required `name:` field")
	}
	if fm.descriptionRaw == "" && fm.description == "" {
		return fm, errors.New("missing required `description:` field")
	}
	return fm, nil
}

func TestSkillFrontmatterIsLintClean(t *testing.T) {
	for _, path := range embeddedSkillPaths(t) {
		t.Run(path, func(t *testing.T) {
			fm, err := parseSkillFrontmatter(MustRead(path))
			if err != nil {
				t.Fatalf("extract frontmatter: %v", err)
			}

			expected := ""
			if segments := strings.Split(path, "/"); len(segments) >= 2 {
				expected = segments[len(segments)-2]
			}
			if fm.name != expected {
				t.Errorf("name = %q, want %q (must match directory basename)", fm.name, expected)
			}

			if strings.HasPrefix(fm.descriptionRaw, ">") || strings.HasPrefix(fm.descriptionRaw, "|") {
				t.Errorf("description uses block scalar (`%s`); must be a quoted single-line scalar", fm.descriptionRaw[:1])
			}
			if !isFrontmatterQuoted(fm.descriptionRaw) {
				t.Errorf("description must be quoted to stay YAML-safe; got raw value: %q", fm.descriptionRaw)
			}
			if strings.Contains(fm.description, "\n") {
				t.Errorf("description spans multiple lines; must be a single line. got: %q", fm.description)
			}

			budget := skillDescriptionBudget
			if path == lshBenchSkillPath {
				budget = lshBenchDescriptionLimit
			}
			if n := utf8.RuneCountInString(fm.description); n > budget {
				t.Errorf("description length = %d chars, want <=%d for Claude Code budget: %q", n, budget, fm.description)
			}

			if !strings.Contains(fm.description, "Trigger:") {
				t.Errorf("description must contain `Trigger:` substring; got: %q", fm.description)
			}

			for _, key := range fm.keys {
				if !allowedSkillFrontmatterKeys[key] {
					t.Errorf("non-standard top-level frontmatter key %q (allowed: name, description, license, metadata, version, user-invocable, disable-model-invocation)", key)
				}
			}
		})
	}
}
