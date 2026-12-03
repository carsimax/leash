package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/guard"
)

// ExitError asks the process to exit with Code. Message is printed by the
// caller of the process only when non-empty.
type ExitError struct {
	Code    int
	Message string
}

func (e *ExitError) Error() string { return e.Message }

const (
	floorSchema       = "lsh.floor-guard/v1"
	maxFloorUntracked = 1 << 20
)

type floorReport struct {
	Schema   string               `json:"schema"`
	Status   string               `json:"status"`
	Error    string               `json:"error,omitempty"`
	Findings []guard.FloorFinding `json:"findings"`
}

// runGuardFloor implements `lsh guard floor`: read-only; exit 0 clean, 1
// findings, 2 could not run (never clean on a failure).
func runGuardFloor(args []string, stdout, stderr io.Writer) error {
	cwd, baseRef, asJSON := ".", "HEAD", false
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--json":
			asJSON = true
		case a == "--cwd" || a == "--base-ref":
			if i+1 >= len(args) {
				return floorFail(stdout, stderr, asJSON, fmt.Errorf("%s needs a value; usage: lsh guard floor [--cwd <repo>] [--base-ref <ref>] [--json]", a))
			}
			i++
			if a == "--cwd" {
				cwd = args[i]
			} else {
				baseRef = args[i]
			}
		case strings.HasPrefix(a, "--cwd="):
			cwd = strings.TrimPrefix(a, "--cwd=")
		case strings.HasPrefix(a, "--base-ref="):
			baseRef = strings.TrimPrefix(a, "--base-ref=")
		default:
			return floorFail(stdout, stderr, asJSON, fmt.Errorf("unknown argument %q; usage: lsh guard floor [--cwd <repo>] [--base-ref <ref>] [--json]", a))
		}
	}
	findings, err := collectFloorFindings(cwd, baseRef)
	if err != nil {
		return floorFail(stdout, stderr, asJSON, err)
	}
	status := "clean"
	if len(findings) > 0 {
		status = "findings"
	}
	if asJSON {
		if findings == nil {
			findings = []guard.FloorFinding{}
		}
		if err := json.NewEncoder(stdout).Encode(floorReport{Schema: floorSchema, Status: status, Findings: findings}); err != nil {
			return &ExitError{Code: 2, Message: "lsh guard floor: " + err.Error()}
		}
	} else if len(findings) == 0 {
		_, _ = fmt.Fprintln(stdout, "floor guard: clean")
	} else {
		for _, f := range findings {
			loc := f.Path
			if f.Line > 0 {
				loc = fmt.Sprintf("%s:%d", f.Path, f.Line)
			}
			_, _ = fmt.Fprintf(stdout, "%s %s: %s\n", loc, f.Rule, f.Text)
		}
		noun := "findings"
		if len(findings) == 1 {
			noun = "finding"
		}
		_, _ = fmt.Fprintf(stdout, "floor guard: %d %s\n", len(findings), noun)
	}
	if len(findings) > 0 {
		return &ExitError{Code: 1}
	}
	return nil
}

func floorFail(stdout, stderr io.Writer, asJSON bool, err error) error {
	msg := "lsh guard floor: " + err.Error()
	if asJSON {
		_ = json.NewEncoder(stdout).Encode(floorReport{Schema: floorSchema, Status: "error", Error: err.Error(), Findings: []guard.FloorFinding{}})
	}
	_, _ = fmt.Fprintln(stderr, msg)
	return &ExitError{Code: 2}
}

func floorGit(dir string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "core.quotepath=false"}, args...)...)
	var errb bytes.Buffer
	cmd.Stderr = &errb
	out, err := cmd.Output()
	if err != nil {
		detail := strings.TrimSpace(errb.String())
		if detail == "" {
			detail = err.Error()
		}
		return nil, fmt.Errorf("git %s: %s; run `lsh guard floor` inside a git repository", args[0], detail)
	}
	return out, nil
}

func collectFloorFindings(cwd, baseRef string) ([]guard.FloorFinding, error) {
	if strings.HasPrefix(baseRef, "-") || baseRef == "" {
		return nil, fmt.Errorf("invalid --base-ref %q; pass a commit, for example `lsh guard floor --base-ref HEAD`", baseRef)
	}
	topOut, err := floorGit(cwd, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, err
	}
	top := strings.TrimSpace(string(topOut))
	if _, err := floorGit(top, "rev-parse", "--verify", "--quiet", baseRef+"^{commit}"); err != nil {
		return nil, fmt.Errorf("base ref %q does not resolve to a commit; pass an existing one, for example `lsh guard floor --base-ref HEAD`", baseRef)
	}
	diff, err := floorGit(top, "diff", "--no-color", "--unified=0", "--no-renames", baseRef, "--")
	if err != nil {
		return nil, err
	}
	files := guard.ParseFloorDiff(string(diff))
	list, err := floorGit(top, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, err
	}
	for _, p := range strings.Split(string(list), "\x00") {
		if p == "" {
			continue
		}
		full := filepath.Join(top, p)
		info, err := os.Lstat(full)
		if err != nil || !info.Mode().IsRegular() || info.Size() > maxFloorUntracked {
			continue
		}
		data, err := os.ReadFile(full)
		if err != nil {
			return nil, fmt.Errorf("read untracked %s: %w", p, err)
		}
		if bytes.IndexByte(data, 0) >= 0 {
			continue
		}
		files = append(files, guard.UntrackedFloorFile(filepath.ToSlash(p), string(data)))
	}
	return guard.FloorFindings(files), nil
}
