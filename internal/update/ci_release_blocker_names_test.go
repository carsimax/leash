package update

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Every Test* named in ci.yml (release-blocker lists and -run selectors) must
// exist; otherwise the Windows lane fails with "Missing ... tests".
func TestCIWorkflowNamedTestsExist(t *testing.T) {
	ci := readRepositoryFile(t, ".github", "workflows", "ci.yml")
	named := map[string]bool{}
	for _, m := range regexp.MustCompile(`'(Test\w+)'`).FindAllStringSubmatch(ci, -1) {
		named[m[1]] = true
	}
	for _, m := range regexp.MustCompile(`'\^\(([\w|]+)\)\$'`).FindAllStringSubmatch(ci, -1) {
		for _, n := range strings.Split(m[1], "|") {
			named[n] = true
		}
	}
	if len(named) == 0 {
		t.Fatal("no Test* names found in ci.yml")
	}
	root := filepath.Join("..", "..")
	defs := regexp.MustCompile(`(?m)^func (Test\w+)\(`)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == ".git" || d.Name() == "node_modules") {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, "_test.go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, m := range defs.FindAllSubmatch(data, -1) {
			delete(named, string(m[1]))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for n := range named {
		t.Errorf("ci.yml names %s but no such test function exists", n)
	}
}

func readRepositoryFile(t *testing.T, path ...string) string {
	t.Helper()
	parts := append([]string{"..", ".."}, path...)
	data, err := os.ReadFile(filepath.Join(parts...))
	if err != nil {
		t.Fatalf("read %s: %v", filepath.Join(path...), err)
	}
	return string(data)
}
