package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	defaultBaselineRev  = "629c37ecf"
	defaultCandidateRev = "lsh-v1.0"
)

// Config is the parsed command line of a run.
type Config struct {
	BaselineRev  string
	CandidateRev string
	Runs         int
	Model        string
	MaxTurns     int
	Only         string
	Out          string
	Sides        []string
	Repo         string
	Timeout      time.Duration
	List         bool
	Regrade      string
}

// ParseConfig parses the harness flags. It does not touch the filesystem;
// Validate does the checks that need the repository root.
func ParseConfig(args []string, stderr io.Writer) (Config, error) {
	var c Config
	var sides string
	fs := flag.NewFlagSet("evals", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprint(stderr, usageText)
		fs.PrintDefaults()
	}
	fs.StringVar(&c.BaselineRev, "baseline-rev", defaultBaselineRev, "git revision of the baseline side")
	fs.StringVar(&c.CandidateRev, "candidate-rev", defaultCandidateRev, "git revision of the candidate side")
	fs.IntVar(&c.Runs, "runs", 3, "sessions per scenario and side")
	fs.StringVar(&c.Model, "model", "sonnet", "model passed to claude --model")
	fs.IntVar(&c.MaxTurns, "max-turns", 8, "turn cap passed to claude --max-turns")
	fs.StringVar(&c.Only, "only", "", "run only these scenario ids (comma-separated)")
	fs.StringVar(&c.Out, "out", "", "output directory (default: a new directory under $TMPDIR; never inside the repository)")
	fs.StringVar(&sides, "sides", "baseline,candidate", "comma-separated sides to run")
	fs.StringVar(&c.Repo, "repo", ".", "path inside the lsh repository the revisions are exported from")
	fs.DurationVar(&c.Timeout, "timeout", 10*time.Minute, "wall-clock cap per claude session")
	fs.BoolVar(&c.List, "list", false, "list the scenarios and exit")
	fs.StringVar(&c.Regrade, "regrade", "", "re-grade the transcripts in this existing out dir with the current predicates; no model calls, no builds")
	if err := fs.Parse(args); err != nil {
		return c, err
	}
	if fs.NArg() > 0 {
		return c, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	for _, s := range strings.Split(sides, ",") {
		if s = strings.TrimSpace(s); s != "" {
			c.Sides = append(c.Sides, s)
		}
	}
	if c.Out == "" {
		c.Out = filepath.Join(os.TempDir(), "lsh-behavior-eval-"+time.Now().Format("20060102-150405"))
	}
	return c, nil
}

// Validate checks values that do not need a model or a build. repoRoot is the
// top level of the repository, used to keep --out outside of it.
func (c Config) Validate(repoRoot string) error {
	if c.Runs < 1 {
		return fmt.Errorf("--runs must be at least 1, got %d", c.Runs)
	}
	if c.MaxTurns < 1 {
		return fmt.Errorf("--max-turns must be at least 1, got %d", c.MaxTurns)
	}
	if strings.TrimSpace(c.Model) == "" {
		return errors.New("--model must not be empty")
	}
	if len(c.Sides) == 0 {
		return errors.New("--sides must name at least one side")
	}
	seen := map[string]bool{}
	for _, s := range c.Sides {
		if s != "baseline" && s != "candidate" {
			return fmt.Errorf("--sides: unknown side %q (want baseline or candidate)", s)
		}
		if seen[s] {
			return fmt.Errorf("--sides: duplicate side %q", s)
		}
		seen[s] = true
	}
	if c.Only != "" {
		known := map[string]bool{}
		for _, sc := range Scenarios() {
			known[sc.ID] = true
		}
		for _, id := range strings.Split(c.Only, ",") {
			id = strings.TrimSpace(id)
			if id == "" {
				return errors.New("--only: empty scenario id in list")
			}
			if !known[id] {
				return fmt.Errorf("--only: unknown scenario %q (see --list)", id)
			}
		}
	}
	if insideDir(c.Out, repoRoot) {
		return fmt.Errorf("--out %s is inside the repository %s; raw transcripts must stay outside it", c.Out, repoRoot)
	}
	return nil
}

// OnlyIDs returns the scenario ids selected by --only, or nil for all.
func (c Config) OnlyIDs() []string {
	if c.Only == "" {
		return nil
	}
	var ids []string
	for _, id := range strings.Split(c.Only, ",") {
		ids = append(ids, strings.TrimSpace(id))
	}
	return ids
}

// selects reports whether --only lets the scenario id run.
func (c Config) selects(id string) bool {
	ids := c.OnlyIDs()
	if ids == nil {
		return true
	}
	for _, o := range ids {
		if o == id {
			return true
		}
	}
	return false
}

func (c Config) revFor(side string) string {
	if side == "baseline" {
		return c.BaselineRev
	}
	return c.CandidateRev
}

// insideDir reports whether path is dir or lives under it, after resolving
// symlinks on the part of the path that already exists.
func insideDir(path, dir string) bool {
	if dir == "" {
		return false
	}
	a, b := resolveAbs(path), resolveAbs(dir)
	return a == b || strings.HasPrefix(a, b+string(filepath.Separator))
}

func resolveAbs(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	// Resolve the deepest existing ancestor so a not-yet-created --out is
	// compared in its real location (macOS /var -> /private/var).
	rest := ""
	cur := abs
	for {
		if r, err := filepath.EvalSymlinks(cur); err == nil {
			return filepath.Join(r, rest)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return abs
		}
		rest = filepath.Join(filepath.Base(cur), rest)
		cur = parent
	}
}

const usageText = `Usage: evals [flags]
       evals hook --fixture DIR --home DIR   (internal: the PreToolUse safety hook)

Runs the A/B behavior eval: builds lsh at two revisions, installs each into an
isolated HOME, runs scenarios with ` + "`claude -p`" + ` and grades the parent's tool
calls with deterministic predicates. Calls a real model: see evals/README.md
for the cost.

`
