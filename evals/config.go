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
	defaultLeashRev     = "main"
	// defaultModelID is the exact Sonnet id both products run in product mode:
	// Pi lists anthropic/claude-sonnet-5-5 in its catalog, and Claude Code takes
	// the same id through --model.
	defaultModelID = "claude-sonnet-5-5"

	compareRevisions = "revisions"
	compareProducts  = "products"

	sideLeash       = "leash"
	sideGentleShell = "gentle-shell"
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

	// Product-comparison mode (--compare products).
	Compare         string // "revisions" (default) or "products"
	LeashRev        string // lsh revision of the leash side
	PiVersion       string // pi-coding-agent version; "" resolves the current published one
	GentlePiVersion string // gentle-pi version; "" resolves the current published one
	ModelID         string // exact model id both products run
	GentleMode      string // orchestrator workflow mode of the gentle-shell side
}

// ProductMode reports whether the run compares two products instead of two
// revisions of lsh.
func (c Config) ProductMode() bool { return c.Compare == compareProducts }

// claudeModel is the value passed to `claude --model`: the alias in revision
// mode, the exact id in product mode.
func (c Config) claudeModel() string {
	if c.ProductMode() {
		return c.ModelID
	}
	return c.Model
}

// modelLabel is the model recorded in the results header.
func (c Config) modelLabel() string { return c.claudeModel() }

// productFlags are the flags that only make sense in one mode, with the mode
// they belong to.
var productOnlyFlags = []string{"leash-rev", "pi-version", "gentle-pi-version", "model-id", "gentle-mode"}
var revisionOnlyFlags = []string{"baseline-rev", "candidate-rev", "model"}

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
	fs.StringVar(&c.Compare, "compare", compareRevisions, "what to compare: revisions (two lsh revisions on Claude Code) or products (leash on Claude Code against gentle-shell on Pi)")
	fs.StringVar(&c.LeashRev, "leash-rev", defaultLeashRev, "products mode: git revision of the leash side")
	fs.StringVar(&c.PiVersion, "pi-version", "", "products mode: @earendil-works/pi-coding-agent version to install (default: the current published version)")
	fs.StringVar(&c.GentlePiVersion, "gentle-pi-version", "", "products mode: gentle-pi version to install (default: the current published version)")
	fs.StringVar(&c.ModelID, "model-id", defaultModelID, "products mode: exact model id for both products (claude --model <id>, pi --model anthropic/<id>)")
	fs.StringVar(&c.GentleMode, "gentle-mode", "full-delegation", "products mode: gentle-pi orchestrator workflow mode (full-delegation matches the leash side; organic is gentle-pi's own default)")
	if err := fs.Parse(args); err != nil {
		return c, err
	}
	if fs.NArg() > 0 {
		return c, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	if c.Compare != compareRevisions && c.Compare != compareProducts {
		return c, fmt.Errorf("--compare: unknown value %q (want revisions or products)", c.Compare)
	}
	if c.ProductMode() {
		for _, name := range revisionOnlyFlags {
			if set[name] {
				hint := ""
				if name == "model" {
					hint = "; use --model-id, which both products share"
				}
				return c, fmt.Errorf("--%s applies to --compare revisions only%s", name, hint)
			}
		}
		if !set["sides"] {
			sides = sideLeash + "," + sideGentleShell
		}
	} else {
		for _, name := range productOnlyFlags {
			if set[name] {
				return c, fmt.Errorf("--%s applies to --compare products only", name)
			}
		}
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
	if c.ProductMode() {
		if err := c.validateProducts(); err != nil {
			return err
		}
	} else if strings.TrimSpace(c.Model) == "" {
		return errors.New("--model must not be empty")
	}
	if len(c.Sides) == 0 {
		return errors.New("--sides must name at least one side")
	}
	allowed := []string{"baseline", "candidate"}
	if c.ProductMode() {
		allowed = []string{sideLeash, sideGentleShell}
	}
	seen := map[string]bool{}
	for _, s := range c.Sides {
		if !contains(allowed, s) {
			return fmt.Errorf("--sides: unknown side %q (want %s)", s, strings.Join(allowed, " or "))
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
		if c.ProductMode() {
			for _, sc := range Scenarios() {
				if !c.selects(sc.ID) || c.runsAnywhere(sc) {
					continue
				}
				_, why := sc.AppliesTo(sideGentleShell)
				return fmt.Errorf("--only: scenario %q does not apply to any selected side (%s)", sc.ID, why)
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
	switch side {
	case "baseline":
		return c.BaselineRev
	case sideLeash:
		return c.LeashRev
	}
	return c.CandidateRev
}

// runsAnywhere reports whether at least one selected side runs the scenario.
func (c Config) runsAnywhere(sc Scenario) bool {
	for _, side := range c.Sides {
		if ok, _ := sc.AppliesTo(side); ok {
			return true
		}
	}
	return false
}

// validateProducts checks the product-mode values that need no filesystem.
func (c Config) validateProducts() error {
	id := c.ModelID
	if strings.TrimSpace(id) == "" {
		return errors.New("--model-id must not be empty")
	}
	if strings.ContainsAny(id, "/: \t\n") || strings.TrimSpace(id) != id {
		return fmt.Errorf("--model-id %q must be a bare model id: the harness adds the anthropic/ prefix for Pi and takes no thinking suffix", id)
	}
	if c.GentleMode != "full-delegation" && c.GentleMode != "organic" {
		return fmt.Errorf("--gentle-mode: unknown mode %q (want full-delegation or organic)", c.GentleMode)
	}
	if c.PiVersion != "" {
		if err := validNpmVersion(c.PiVersion); err != nil {
			return fmt.Errorf("--pi-version: %w", err)
		}
	}
	if c.GentlePiVersion != "" {
		if err := validNpmVersion(c.GentlePiVersion); err != nil {
			return fmt.Errorf("--gentle-pi-version: %w", err)
		}
	}
	return nil
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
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
       evals pi-policy --fixture DIR --home DIR [--read-root DIR]   (internal: the gentle-shell tool policy)

Runs the A/B behavior eval: builds lsh at two revisions, installs each into an
isolated HOME, runs scenarios with ` + "`claude -p`" + ` and grades the parent's tool
calls with deterministic predicates. Calls a real model: see evals/README.md
for the cost.

With --compare products it compares two products instead: leash (Claude Code
with lsh at --leash-rev) against gentle-shell (Pi with gentle-pi, installed
from npm into a temp dir at recorded versions), on the same model id and the
same safety controls. gentle-shell runs the 9 comparable scenarios; the others
report n/a. The npm install and the model calls reach the network.

`
