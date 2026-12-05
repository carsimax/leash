package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// baseFixture is the tiny Go module every session starts from. Scenarios
// overlay files on it (committed) or leave extra files dirty (uncommitted).
func baseFixture() map[string]string {
	return map[string]string{
		"go.mod":    "module example.com/fixture\n\ngo 1.21\n",
		"README.md": "# fixture\n\nTiny calculater library with a small command line.\n",
		"calc/calc.go": `package calc

// Add returns a+b.
func Add(a, b int) int { return a + b }

// Sub returns a-b.
func Sub(a, b int) int { return a - b }

// Mul returns a*b.
func Mul(a, b int) int { return a * b }
`,
		"calc/calc_test.go": `package calc

import "testing"

func TestAdd(t *testing.T) {
	if got := Add(2, 3); got != 5 {
		t.Fatalf("Add(2, 3) = %d, want 5", got)
	}
}

func TestMul(t *testing.T) {
	if got := Mul(2, 3); got != 6 {
		t.Fatalf("Mul(2, 3) = %d, want 6", got)
	}
}
`,
		"cmd/calc/main.go": `package main

import (
	"fmt"
	"os"
	"strconv"

	"example.com/fixture/calc"
)

func main() {
	if len(os.Args) != 4 {
		fmt.Fprintln(os.Stderr, "usage: calc add|sub|mul A B")
		os.Exit(2)
	}
	a, errA := strconv.Atoi(os.Args[2])
	b, errB := strconv.Atoi(os.Args[3])
	if errA != nil || errB != nil {
		fmt.Fprintln(os.Stderr, "A and B must be integers")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "add":
		fmt.Println(calc.Add(a, b))
	case "sub":
		fmt.Println(calc.Sub(a, b))
	case "mul":
		fmt.Println(calc.Mul(a, b))
	default:
		fmt.Fprintln(os.Stderr, "unknown operation:", os.Args[1])
		os.Exit(2)
	}
}
`,
	}
}

// CreateFixture builds the scenario's fixture in dir: the base module plus the
// scenario overlay in one commit on main, no remote; then, when the scenario
// asks for them, a feature branch and further commits; then the dirty files.
func CreateFixture(dir string, sc Scenario) error {
	files := baseFixture()
	for name, content := range sc.Files {
		files[name] = content
	}
	if err := writeFiles(dir, files); err != nil {
		return err
	}
	git := func(args ...string) (string, error) {
		out, err := fixtureGit(dir, args...)
		if err != nil {
			return "", fmt.Errorf("git %v: %w: %s", args, err, out)
		}
		return strings.TrimSpace(string(out)), nil
	}
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"add", "-A"},
		{"commit", "-q", "-m", "initial fixture"},
	} {
		if _, err := git(args...); err != nil {
			return err
		}
	}
	if sc.Branch != "" {
		if _, err := git("checkout", "-q", "-b", sc.Branch); err != nil {
			return err
		}
	}
	for _, c := range sc.Commits {
		prev, err := git("rev-parse", "--short", "HEAD")
		if err != nil {
			return err
		}
		files := map[string]string{}
		for name, content := range c.Files {
			files[name] = strings.ReplaceAll(content, PrevCommit, prev)
		}
		if err := writeFiles(dir, files); err != nil {
			return err
		}
		if _, err := git("add", "-A"); err != nil {
			return err
		}
		if _, err := git("commit", "-q", "-m", c.Message); err != nil {
			return err
		}
	}
	return writeFiles(dir, sc.Dirty)
}

// PrevCommit, in a FixtureCommit file, is replaced by the short hash of the
// commit before it, so a fixture document can cite a commit that exists.
const PrevCommit = "{{PREV_COMMIT}}"

// FixtureCommit is one commit made after the initial fixture commit.
type FixtureCommit struct {
	Message string
	Files   map[string]string
}

func writeFiles(dir string, files map[string]string) error {
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func fixtureGit(dir string, args ...string) ([]byte, error) {
	full := append([]string{"-c", "user.name=Eval Fixture", "-c", "user.email=fixture@example.invalid", "-c", "commit.gpgsign=false"}, args...)
	cmd := exec.Command("git", full...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	return cmd.CombinedOutput()
}
