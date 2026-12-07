package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

const codeGraphHelp = `lsh codegraph — Initialize a project's CodeGraph index

USAGE
  lsh codegraph init --cwd <project-root>

OPTIONS
  --cwd <project-root>  Existing Git project directory (required for initialization)
  --help, -h            Show this help without initializing an index

Running 'lsh codegraph' or 'lsh codegraph init' without arguments shows this help.
Only 'init --cwd <project-root>' is supported; other CodeGraph commands are not forwarded.
Initialization adds .codegraph/ to the worktree's local Git exclude file (never .gitignore)
so the index stays out of git status; a failure there is reported and initialization continues.
`

// codeGraphExcludeEntry is the line appended to the local exclude file.
const codeGraphExcludeEntry = ".codegraph/"

// Injection points of `lsh codegraph`.
var (
	codeGraphGitTopLevel = gitShowTopLevel
	codeGraphInit        = runDetachedCommand
	codeGraphUserHomeDir = os.UserHomeDir
	codeGraphTempDir     = os.TempDir
	codeGraphWarnings    = io.Writer(os.Stderr)
)

// RunCodeGraph runs `lsh codegraph`: help, or `init --cwd <project-root>`.
func RunCodeGraph(args []string, stdout io.Writer) error {
	if isCodeGraphHelp(args) {
		_, err := io.WriteString(stdout, codeGraphHelp)
		return err
	}
	if len(args) != 3 || args[0] != "init" || args[1] != "--cwd" || strings.TrimSpace(args[2]) == "" {
		return errors.New("usage: lsh codegraph init --cwd <project-root>")
	}
	return initCodeGraph(args[2], stdout)
}

func isCodeGraphHelp(args []string) bool {
	isHelpFlag := func(arg string) bool { return arg == "--help" || arg == "-h" }
	switch len(args) {
	case 0:
		return true
	case 1:
		return args[0] == "init" || isHelpFlag(args[0])
	case 2:
		return args[0] == "init" && isHelpFlag(args[1])
	}
	return false
}

func initCodeGraph(dir string, stdout io.Writer) error {
	root, err := vetCodeGraphRoot(dir)
	if err != nil {
		return err
	}
	if err := codeGraphInit("codegraph", "init", root); err != nil {
		return fmt.Errorf("initialize CodeGraph at %q: %w", root, err)
	}
	if err := excludeCodeGraphIndex(root); err != nil {
		fmt.Fprintf(codeGraphWarnings, "WARNING: could not exclude .codegraph/ from git locally: %v\n", err)
	}
	_, err = fmt.Fprintf(stdout, "CodeGraph initialized: %s\n", root)
	return err
}

// vetCodeGraphRoot accepts only the resolved root of a git work tree that
// is not a filesystem root, the home directory or inside the temporary
// directory.
func vetCodeGraphRoot(dir string) (string, error) {
	candidate, err := resolveCodeGraphPath(dir)
	if err != nil {
		return "", fmt.Errorf("resolve CodeGraph root %q: %w", dir, err)
	}
	if isUnsafeCodeGraphRoot(candidate) {
		return "", unsafeCodeGraphRoot(dir)
	}
	topLevel, err := codeGraphGitTopLevel(candidate)
	if err != nil {
		return "", fmt.Errorf("CodeGraph root %q is not a recognized project: %w", dir, err)
	}
	root, err := resolveCodeGraphPath(strings.TrimSpace(topLevel))
	if err != nil {
		return "", fmt.Errorf("resolve project root %q: %w", topLevel, err)
	}
	if root != candidate || isUnsafeCodeGraphRoot(root) {
		return "", unsafeCodeGraphRoot(dir)
	}
	return root, nil
}

func unsafeCodeGraphRoot(dir string) error {
	return fmt.Errorf("unsafe CodeGraph root %q", dir)
}

func resolveCodeGraphPath(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(absolute)
}

// resolvedOrGiven resolves symlinks in path, or returns it as given.
func resolvedOrGiven(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	return path
}

func isUnsafeCodeGraphRoot(path string) bool {
	if filepath.Dir(path) == path {
		return true
	}
	if home, err := codeGraphUserHomeDir(); err == nil && home != "" && path == resolvedOrGiven(home) {
		return true
	}
	if temp := codeGraphTempDir(); temp != "" {
		temp = strings.TrimSuffix(resolvedOrGiven(temp), string(filepath.Separator))
		if path == temp || strings.HasPrefix(path, temp+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// excludeCodeGraphIndex adds .codegraph/ to the local exclude file of the
// work tree rooted at root, unless an entry already excludes it.
func excludeCodeGraphIndex(root string) error {
	cmd := exec.Command("git", "-C", root, "rev-parse", "--is-inside-work-tree", "--show-toplevel", "--git-path", "info/exclude")
	system.EnsureCommandDir(cmd)
	output, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("resolve git exclude file: %w", err)
	}
	lines := strings.Split(strings.TrimSuffix(string(output), "\n"), "\n")
	if len(lines) != 3 || lines[0] != "true" {
		// refusal:by-design world-action: the directory has to become a git work tree first, which is a git action
		return fmt.Errorf("%q is not a git work tree", root)
	}
	if resolvedOrGiven(lines[1]) != root {
		// refusal:by-design world-action: only the work tree's own root may be excluded; an enclosing repository is left alone
		return fmt.Errorf("%q is not the git work tree root", root)
	}
	excludePath := lines[2]
	if !filepath.IsAbs(excludePath) {
		excludePath = filepath.Join(root, excludePath)
	}
	return appendCodeGraphExclude(excludePath)
}

func appendCodeGraphExclude(path string) error {
	current, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if excludesCodeGraph(current) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	entry := codeGraphExcludeEntry + "\n"
	if len(current) > 0 && !bytes.HasSuffix(current, []byte("\n")) {
		entry = "\n" + entry
	}
	if _, err := file.WriteString(entry); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}

func excludesCodeGraph(content []byte) bool {
	for _, line := range strings.Split(string(content), "\n") {
		switch strings.TrimSpace(line) {
		case ".codegraph", ".codegraph/", "/.codegraph", "/.codegraph/":
			return true
		}
	}
	return false
}

// gitShowTopLevel returns git's work tree root for path.
func gitShowTopLevel(path string) (string, error) {
	cmd := exec.Command("git", "-C", path, "rev-parse", "--show-toplevel")
	system.EnsureCommandDir(cmd)
	output, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}

// runDetachedCommand runs name with args and no stdio attached, from a
// working directory that exists.
func runDetachedCommand(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	system.EnsureCommandDir(cmd)
	return cmd.Run()
}
