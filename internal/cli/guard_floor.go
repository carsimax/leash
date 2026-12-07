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

// ExitError ends the process with Code, printing Message on stderr when it is
// not empty.
type ExitError struct {
	Code    int
	Message string
}

func (e *ExitError) Error() string {
	return e.Message
}

const (
	floorSchema          = "lsh.floor-guard/v1"
	floorUsage           = "usage: lsh guard floor [--cwd <repo>] [--base-ref <ref>] [--json]"
	floorUntrackedLimit  = 1 << 20
	floorExitFindings    = 1
	floorExitCouldNotRun = 2
)

type floorOptions struct {
	cwd     string
	baseRef string
	json    bool
}

type floorReport struct {
	Schema   string               `json:"schema"`
	Status   string               `json:"status"`
	Error    string               `json:"error,omitempty"`
	Findings []guard.FloorFinding `json:"findings"`
}

// runGuardFloor reports weakened checks in the working tree against a base
// ref. It never writes to the repository.
func runGuardFloor(args []string, stdout, stderr io.Writer) error {
	opts, err := parseFloorArgs(args)
	if err == nil {
		err = validateFloorBaseRef(opts.baseRef)
	}
	var findings []guard.FloorFinding
	if err == nil {
		findings, err = collectFloorFindings(opts.cwd, opts.baseRef)
	}
	if err != nil {
		return reportFloorFailure(stdout, stderr, opts.json, err)
	}
	if opts.json {
		return writeFloorJSON(stdout, findings)
	}
	writeFloorText(stdout, findings)
	if len(findings) > 0 {
		return &ExitError{Code: floorExitFindings}
	}
	return nil
}

// parseFloorArgs reads the arguments left to right. On an error the options
// keep what was parsed so far, so --json counts only when it came first.
func parseFloorArgs(args []string) (floorOptions, error) {
	opts := floorOptions{cwd: ".", baseRef: "HEAD"}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--json":
			opts.json = true
		case arg == "--cwd" || arg == "--base-ref":
			if i+1 >= len(args) {
				return opts, fmt.Errorf("%s needs a value; %s", arg, floorUsage)
			}
			i++
			opts.setValue(arg, args[i])
		case strings.HasPrefix(arg, "--cwd="):
			opts.setValue("--cwd", strings.TrimPrefix(arg, "--cwd="))
		case strings.HasPrefix(arg, "--base-ref="):
			opts.setValue("--base-ref", strings.TrimPrefix(arg, "--base-ref="))
		default:
			return opts, fmt.Errorf("unknown argument %q; %s", arg, floorUsage)
		}
	}
	return opts, nil
}

func (o *floorOptions) setValue(flagName, value string) {
	if flagName == "--cwd" {
		o.cwd = value
		return
	}
	o.baseRef = value
}

func validateFloorBaseRef(ref string) error {
	if ref == "" || strings.HasPrefix(ref, "-") {
		return fmt.Errorf("invalid --base-ref %q; pass a commit, for example `lsh guard floor --base-ref HEAD`", ref)
	}
	return nil
}

func collectFloorFindings(cwd, baseRef string) ([]guard.FloorFinding, error) {
	top, err := floorGit(cwd, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, err
	}
	top = strings.TrimSpace(top)
	if _, err := floorGit(top, "rev-parse", "--verify", "--quiet", baseRef+"^{commit}"); err != nil {
		return nil, fmt.Errorf("base ref %q does not resolve to a commit; pass an existing one, for example `lsh guard floor --base-ref HEAD`", baseRef)
	}
	diff, err := floorGit(top, "diff", "--no-color", "--unified=0", "--no-renames", baseRef, "--")
	if err != nil {
		return nil, err
	}
	files := guard.ParseFloorDiff(diff)

	untracked, err := floorGit(top, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, err
	}
	for _, name := range strings.Split(untracked, "\x00") {
		if name == "" {
			continue
		}
		content, ok, err := readUntrackedFloorFile(top, name)
		if err != nil {
			return nil, err
		}
		if ok {
			files = append(files, guard.UntrackedFloorFile(filepath.ToSlash(name), content))
		}
	}
	return guard.FloorFindings(files), nil
}

// readUntrackedFloorFile reads one untracked file. Missing files, anything
// but a regular file, files over the size limit and binary files are skipped.
func readUntrackedFloorFile(top, name string) (string, bool, error) {
	path := filepath.Join(top, name)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > floorUntrackedLimit {
		return "", false, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false, fmt.Errorf("read untracked %s: %w", name, err)
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return "", false, nil
	}
	return string(data), true, nil
}

// floorGit runs one read-only git query in dir and returns its stdout.
func floorGit(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "core.quotepath=false"}, args...)...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		cause := strings.TrimSpace(stderr.String())
		if cause == "" {
			cause = err.Error()
		}
		return "", fmt.Errorf("git %s: %s; run `lsh guard floor` inside a git repository", args[0], cause)
	}
	return stdout.String(), nil
}

func reportFloorFailure(stdout, stderr io.Writer, asJSON bool, err error) error {
	_, _ = fmt.Fprintf(stderr, "lsh guard floor: %s\n", err)
	if asJSON {
		_ = json.NewEncoder(stdout).Encode(floorReport{
			Schema:   floorSchema,
			Status:   "error",
			Error:    err.Error(),
			Findings: []guard.FloorFinding{},
		})
	}
	return &ExitError{Code: floorExitCouldNotRun}
}

func writeFloorJSON(stdout io.Writer, findings []guard.FloorFinding) error {
	report := floorReport{Schema: floorSchema, Status: "clean", Findings: []guard.FloorFinding{}}
	if len(findings) > 0 {
		report.Status = "findings"
		report.Findings = findings
	}
	if err := json.NewEncoder(stdout).Encode(report); err != nil {
		return &ExitError{Code: floorExitCouldNotRun, Message: "lsh guard floor: " + err.Error()}
	}
	if len(findings) > 0 {
		return &ExitError{Code: floorExitFindings}
	}
	return nil
}

func writeFloorText(stdout io.Writer, findings []guard.FloorFinding) {
	if len(findings) == 0 {
		_, _ = fmt.Fprintln(stdout, "floor guard: clean")
		return
	}
	for _, finding := range findings {
		location := finding.Path
		if finding.Line > 0 {
			location = fmt.Sprintf("%s:%d", finding.Path, finding.Line)
		}
		_, _ = fmt.Fprintf(stdout, "%s %s: %s\n", location, finding.Rule, finding.Text)
	}
	noun := "findings"
	if len(findings) == 1 {
		noun = "finding"
	}
	_, _ = fmt.Fprintf(stdout, "floor guard: %d %s\n", len(findings), noun)
}
