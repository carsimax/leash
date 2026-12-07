package app_test

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// componentPackages returns the names of the directories under
// internal/components that hold at least one Go file.
func componentPackages(t *testing.T) map[string]bool {
	t.Helper()
	root := filepath.Join("..", "components")
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("read %s: %v", root, err)
	}
	packages := map[string]bool{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		matches, err := filepath.Glob(filepath.Join(root, entry.Name(), "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		if len(matches) > 0 {
			packages[entry.Name()] = true
		}
	}
	return packages
}

// architectureTree reads the names listed under the `  components/` entry of
// docs/architecture.md.
func architectureTree(t *testing.T, content string) []string {
	t.Helper()
	var names []string
	inTree := false
	for _, line := range strings.Split(content, "\n") {
		if !inTree {
			if strings.HasPrefix(line, "  components/") {
				inTree = true
			}
			continue
		}
		if strings.TrimSpace(line) == "" {
			continue
		}
		if !strings.HasPrefix(line, "    ") {
			break
		}
		fields := strings.Fields(line)
		if !strings.HasSuffix(fields[0], "/") {
			t.Errorf("docs/architecture.md components tree: unrecognized entry %q", strings.TrimSpace(line))
			continue
		}
		for _, field := range fields {
			if !strings.HasSuffix(field, "/") {
				break
			}
			names = append(names, strings.TrimSuffix(field, "/"))
		}
	}
	if !inTree {
		t.Fatal("docs/architecture.md: `  components/` tree entry not found")
	}
	return names
}

var componentMapReference = regexp.MustCompile("internal/components/([^\\s/`'\"()\\[\\]|,;:*<>]+)")

func mapReferences(content string) []string {
	var refs []string
	for _, match := range componentMapReference.FindAllStringSubmatch(content, -1) {
		name := strings.TrimRight(match[1], ".")
		if name == "" {
			continue
		}
		refs = append(refs, name)
	}
	return refs
}

func diffPackages(listed []string, actual map[string]bool, checkMissing bool) (missing, invented []string) {
	seen := map[string]bool{}
	for _, name := range listed {
		seen[name] = true
		if !actual[name] {
			invented = append(invented, name)
		}
	}
	if checkMissing {
		for name := range actual {
			if !seen[name] {
				missing = append(missing, name)
			}
		}
	}
	sort.Strings(missing)
	sort.Strings(invented)
	return missing, invented
}

func readComponentDoc(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(data)
}

func TestComponentTreesMatchPackages(t *testing.T) {
	actual := componentPackages(t)

	tree := architectureTree(t, readComponentDoc(t, "docs/architecture.md"))
	missing, invented := diffPackages(tree, actual, true)
	if len(missing) > 0 || len(invented) > 0 {
		t.Errorf("docs/architecture.md components tree drifted from internal/components\nmissing: %v\ninvented: %v", missing, invented)
	}

	refs := mapReferences(readComponentDoc(t, "docs/codebase/repository-map.md"))
	if len(refs) == 0 {
		t.Fatal("docs/codebase/repository-map.md: no internal/components/<package>/ references found; update the parser if the format changed")
	}
	_, invented = diffPackages(refs, actual, false)
	if len(invented) > 0 {
		t.Errorf("docs/codebase/repository-map.md names packages missing from internal/components\ninvented: %v", invented)
	}
}

func TestComponentParsersReportInventedNamesOfAnyShape(t *testing.T) {
	actual := map[string]bool{"communitytool": true, "engram": true}

	tree := strings.Join([]string{
		"  components/              Per-component logic",
		"    engram/  ghost-pkg/",
		"    Ghost.Pkg/             Invented",
		"",
		"    ghost/                 After a blank line",
		"  skillregistry/",
	}, "\n") + "\n"
	_, invented := diffPackages(architectureTree(t, tree), actual, true)
	if got := strings.Join(invented, ","); got != "Ghost.Pkg,ghost,ghost-pkg" {
		t.Fatalf("architecture tree invented = %q, want %q", got, "Ghost.Pkg,ghost,ghost-pkg")
	}

	repoMap := strings.Join([]string{
		"| `internal/components/communitytool/` | ok |",
		"| `internal/components/ghost-pkg/` | x |",
		"| `internal/components/ghost` | x |",
		"See internal/components/engram/README.md and internal/components/Ghost.",
		"| `internal/components/` | root |",
	}, "\n") + "\n"
	refs := mapReferences(repoMap)
	if got := strings.Join(refs, ","); got != "communitytool,ghost-pkg,ghost,engram,Ghost" {
		t.Fatalf("repositoryMapReferences = %q, want %q", got, "communitytool,ghost-pkg,ghost,engram,Ghost")
	}
	_, invented = diffPackages(refs, actual, false)
	if got := strings.Join(invented, ","); got != "Ghost,ghost,ghost-pkg" {
		t.Fatalf("repository map invented = %q, want %q", got, "Ghost,ghost,ghost-pkg")
	}
}

func TestArchitectureComponentTreeParsesOnlyComponents(t *testing.T) {
	content := strings.Join([]string{
		"internal/",
		"  catalog/                 Registry (agents, skills/)",
		"  components/              Per-component logic",
		"    engram/  skills/",
		"    filemerge/             Marker-based install/inject merging",
		"    ghost_pkg/             Invented",
		"  skillregistry/           Refresh",
		"    nested/",
	}, "\n") + "\n"

	listed := architectureTree(t, content)
	if got := strings.Join(listed, ","); got != "engram,skills,filemerge,ghost_pkg" {
		t.Fatalf("architectureComponentTree = %q, want %q", got, "engram,skills,filemerge,ghost_pkg")
	}

	missing, invented := diffPackages(listed, map[string]bool{"engram": true, "skills": true, "uninstall": true}, true)
	if strings.Join(missing, ",") != "uninstall" || strings.Join(invented, ",") != "filemerge,ghost_pkg" {
		t.Fatalf("diffPackages missing=%v invented=%v, want [uninstall] [filemerge ghost_pkg]", missing, invented)
	}
}
