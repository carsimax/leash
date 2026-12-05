package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// errAuth is returned when an isolated session cannot authenticate. The run
// stops: more sessions would fail the same way and spend nothing useful.
var errAuth = errors.New("authentication failed in the isolated session")

const authHelp = `claude could not authenticate inside the isolated HOME / CLAUDE_CONFIG_DIR ("Not logged in").
The harness never copies, reads or prints credential files or keychain entries,
so it cannot borrow your existing login. To continue, give the isolated session
a credential through the environment, which the harness forwards untouched:
  - CLAUDE_CODE_OAUTH_TOKEN (create one with ` + "`claude setup-token`" + `), or
  - ANTHROPIC_API_KEY (or the CLAUDE_CODE_USE_BEDROCK / _VERTEX provider settings).
Then run the harness again.`

// errLimit is returned when the run stopped on a usage or rate limit. The
// partial results are written; --resume completes them later.
var errLimit = errors.New("stopped on a usage or rate limit")

// exitLimit is the exit status of a run that stopped on a limit.
const exitLimit = 4

// Runner executes the A/B run described by a Config.
type Runner struct {
	cfg    Config
	repo   string // top level of the lsh repository revisions are exported from
	exe    string // this binary, registered as the PreToolUse hook
	work   string // scratch directory for exported sources and binaries
	log    io.Writer
	binDir map[string]string
	pi     *PiInstall // the gentle-shell install, in product mode
	npm    cmdRunner  // runs npm; nil means the real one
	// prior holds the results of the out dir being resumed; its valid
	// sessions are kept and only the missing or invalid ones run.
	prior *Results
}

// priorRun returns the stored result of one session when a resumed run can
// keep it: it exists and is not invalid. A session that failed, timed out or
// hit the turn cap was a real session and is kept as it is.
func (r *Runner) priorRun(id, side string, run int) (RunResult, bool) {
	if r.prior == nil {
		return RunResult{}, false
	}
	for _, sc := range r.prior.Scenarios {
		if sc.ID != id {
			continue
		}
		for _, rr := range sc.Sides[side] {
			if rr.Run == run && rr.Invalid == "" {
				return rr, true
			}
		}
	}
	return RunResult{}, false
}

// Run builds both sides, runs every selected scenario and writes the results.
func (r *Runner) Run(ctx context.Context) (*Results, error) {
	if err := os.MkdirAll(r.cfg.Out, 0o755); err != nil {
		return nil, err
	}
	work, err := os.MkdirTemp("", "lsh-behavior-eval-work-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	r.work = work

	res := &Results{
		StartedAt: time.Now().UTC(), Model: r.cfg.modelLabel(), MaxTurns: r.cfg.MaxTurns, Runs: r.cfg.Runs,
		Mode: "full-delegation", Sides: map[string]SideInfo{}, Only: r.cfg.Only,
	}
	if r.prior != nil {
		res.StartedAt = r.prior.StartedAt
	}
	if r.cfg.ProductMode() {
		res.Compare = compareProducts
	}
	r.binDir = map[string]string{}
	for _, side := range r.cfg.Sides {
		if side == sideGentleShell {
			continue
		}
		rev := r.cfg.revFor(side)
		fmt.Fprintf(r.log, "building %s from %s\n", side, rev)
		sha, bin, err := r.buildSide(ctx, side, rev)
		if err != nil {
			return nil, fmt.Errorf("build %s (%s): %w", side, rev, err)
		}
		if r.prior != nil {
			if was := r.prior.Sides[side].SHA; was != "" && was != sha {
				return nil, fmt.Errorf("--resume: %s was run at %s, but %s now resolves to %s; a resumed run must use the same revision", side, was, rev, sha)
			}
		}
		r.binDir[side] = bin
		info := SideInfo{Rev: rev, SHA: sha}
		if r.cfg.ProductMode() {
			info.Product, info.Model, info.Mode = "Claude Code + lsh", r.cfg.ModelID, "full-delegation"
			if v := claudeVersion(ctx); v != "" {
				info.Versions = map[string]string{"claude-code": v}
			}
		}
		res.Sides[side] = info
	}
	if contains(r.cfg.Sides, sideGentleShell) {
		fmt.Fprintf(r.log, "installing %s and %s from npm into %s\n", piPackage, gentlePiPackage, work)
		run := r.npm
		if run == nil {
			run = execRunner
		}
		in, err := InstallGentleShell(ctx, run, work, r.cfg.PiVersion, r.cfg.GentlePiVersion)
		if err != nil {
			return nil, fmt.Errorf("install gentle-shell: %w", err)
		}
		r.pi = in
		fmt.Fprintf(r.log, "gentle-shell: %s %s, %s %s\n", piPackage, in.PiVersion, gentlePiPackage, in.GentlePiVersion)
		res.Sides[sideGentleShell] = SideInfo{
			Product: "Pi + gentle-pi", Model: "anthropic/" + r.cfg.ModelID, Mode: r.cfg.GentleMode,
			Versions: map[string]string{piPackage: in.PiVersion, gentlePiPackage: in.GentlePiVersion},
		}
	}

	runErr := r.runScenarios(ctx, res, r.session)
	if werr := writeOutputs(r.cfg.Out, res); werr != nil && runErr == nil {
		runErr = werr
	}
	return res, runErr
}

// claudeVersion returns the output of `claude --version`, or "" when it
// cannot be read. It is recorded for the report and never required.
func claudeVersion(ctx context.Context) string {
	out, err := exec.CommandContext(ctx, "claude", "--version").Output()
	if err != nil {
		return ""
	}
	return parseClaudeVersion(string(out))
}

// parseClaudeVersion extracts "2.1.336" from "2.1.336 (Claude Code)".
func parseClaudeVersion(out string) string {
	fields := strings.Fields(out)
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

// runScenarios runs every selected scenario on every selected side, through
// session. A scenario that does not apply to a side is recorded as n/a for it
// and never run. errAuth stops the run, with the help of the failing side.
func (r *Runner) runScenarios(ctx context.Context, res *Results, session func(context.Context, string, Scenario, int) (RunResult, error)) error {
	var runErr error
	rateLimited := false // the previous launched session ended on a rate limit
loop:
	for _, sc := range Scenarios() {
		if !r.cfg.selects(sc.ID) {
			continue
		}
		sr := ScenarioResult{ID: sc.ID, Family: sc.Family, MaxTurns: sc.MaxTurns, Sides: map[string][]RunResult{}}
		var active []string
		for _, side := range r.cfg.Sides {
			if ok, why := sc.AppliesTo(side); !ok {
				if sr.NA == nil {
					sr.NA = map[string]string{}
				}
				sr.NA[side] = why
				continue
			}
			active = append(active, side)
		}
		res.Scenarios = append(res.Scenarios, sr)
		idx := len(res.Scenarios) - 1
		for run := 1; run <= r.cfg.Runs; run++ {
			// Sides alternate within a run so drift in the model or the
			// service hits both of them alike.
			for _, side := range active {
				if kept, ok := r.priorRun(sc.ID, side, run); ok {
					res.Scenarios[idx].Sides[side] = append(res.Scenarios[idx].Sides[side], kept)
					continue
				}
				if ctx.Err() != nil {
					runErr = ctx.Err()
					break loop
				}
				rr, err := session(ctx, side, sc, run)
				if ctx.Err() != nil {
					// An interrupted session is not a result: leaving it out
					// lets --resume run it again.
					runErr = ctx.Err()
					break loop
				}
				if errors.Is(err, errAuth) {
					help := authHelp
					if side == sideGentleShell {
						help = piAuthHelp
					}
					runErr = fmt.Errorf("%w\n%s", errAuth, help)
					break loop
				}
				if err != nil {
					rr.Error = err.Error()
				}
				res.Scenarios[idx].Sides[side] = append(res.Scenarios[idx].Sides[side], rr)
				fmt.Fprintf(r.log, "%-12s %-26s run %d: %s\n", side, sc.ID, run, summarize(rr))
				// A usage limit stops the run at once; any other rate limit
				// stops it when the next session hits it too. More sessions
				// would only add invalid rows.
				repeated := rr.Invalid == rateLimitError && rateLimited
				rateLimited = rr.Invalid == rateLimitError
				if rr.usageLimit || repeated {
					res.Stopped = rr.InvalidText
					if res.Stopped == "" {
						res.Stopped = invalidLine(rr)
					}
					runErr = fmt.Errorf("%w: %s", errLimit, res.Stopped)
					break loop
				}
			}
		}
	}
	return runErr
}

func summarize(rr RunResult) string {
	status := "FAIL"
	if rr.Passed {
		status = "pass"
	}
	if rr.Invalid != "" {
		status = "INVALID " + invalidLine(rr)
	}
	if rr.Error != "" {
		status = "ERROR " + rr.Error
	}
	return fmt.Sprintf("%s (turns %d, tools %s)", status, rr.NumTurns, strings.Join(rr.Tools, ","))
}

func writeOutputs(out string, res *Results) error {
	res.Summarize()
	data, err := json.MarshalIndent(res, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "results.json"), append(data, '\n'), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(out, "results.md"), []byte(RenderReport(res)), 0o644)
}

// buildSide exports rev with git archive and builds lsh from it.
func (r *Runner) buildSide(ctx context.Context, side, rev string) (sha, binDir string, err error) {
	out, err := exec.CommandContext(ctx, "git", "-C", r.repo, "rev-parse", "--verify", "--quiet", rev+"^{commit}").Output()
	if err != nil {
		return "", "", fmt.Errorf("revision %q not found in %s", rev, r.repo)
	}
	sha = strings.TrimSpace(string(out))
	src := filepath.Join(r.work, side, "src")
	binDir = filepath.Join(r.work, side, "bin")
	for _, d := range []string{src, binDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return "", "", err
		}
	}
	archive := exec.CommandContext(ctx, "git", "-C", r.repo, "archive", "--format=tar", sha)
	untar := exec.CommandContext(ctx, "tar", "-x", "-C", src)
	pipe, err := archive.StdoutPipe()
	if err != nil {
		return "", "", err
	}
	untar.Stdin = pipe
	var archErr, tarErr bytes.Buffer
	archive.Stderr, untar.Stderr = &archErr, &tarErr
	if err := untar.Start(); err != nil {
		return "", "", err
	}
	if err := archive.Run(); err != nil {
		_ = untar.Wait()
		return "", "", fmt.Errorf("git archive: %w: %s", err, archErr.String())
	}
	if err := untar.Wait(); err != nil {
		return "", "", fmt.Errorf("tar: %w: %s", err, tarErr.String())
	}
	build := exec.CommandContext(ctx, "go", "build", "-o", filepath.Join(binDir, "lsh"), "./cmd/lsh")
	build.Dir = src
	if out, err := build.CombinedOutput(); err != nil {
		return "", "", fmt.Errorf("go build ./cmd/lsh: %w: %s", err, tail(out))
	}
	return sha, binDir, nil
}

// session runs one scenario once on one side. An error return carries an
// infrastructure problem; errAuth stops the whole run.
func (r *Runner) session(ctx context.Context, side string, sc Scenario, run int) (RunResult, error) {
	if side == sideGentleShell {
		return r.piSession(ctx, sc, run)
	}
	rr := RunResult{Run: run}
	home, err := os.MkdirTemp("", "lsh-eval-home-")
	if err != nil {
		return rr, err
	}
	defer os.RemoveAll(home)
	fixture, err := os.MkdirTemp("", "lsh-eval-fixture-")
	if err != nil {
		return rr, err
	}
	defer os.RemoveAll(fixture)

	bin := r.binDir[side]
	if err := r.installGuidance(ctx, home, bin); err != nil {
		return rr, err
	}
	settingsPath := filepath.Join(home, ".claude", "settings.json")
	raw, err := os.ReadFile(settingsPath)
	if err != nil {
		return rr, fmt.Errorf("installed settings.json: %w", err)
	}
	stubPath := ""
	if len(sc.Stubs) > 0 {
		stubPath = filepath.Join(home, "eval-agent-stubs.json")
		if err := WriteStubFile(stubPath, sc.Stubs); err != nil {
			return rr, err
		}
	}
	patched, err := PatchSettings(raw, HookCommand(r.exe, fixture, home, stubPath))
	if err != nil {
		return rr, err
	}
	if err := os.WriteFile(settingsPath, patched, 0o600); err != nil {
		return rr, err
	}
	if err := CreateFixture(fixture, sc); err != nil {
		return rr, fmt.Errorf("fixture: %w", err)
	}

	dir := filepath.Join(r.cfg.Out, "transcripts", side, sc.ID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return rr, err
	}
	base := filepath.Join(dir, fmt.Sprintf("run%d", run))
	rr.Transcript = filepath.Join("transcripts", side, sc.ID, fmt.Sprintf("run%d.jsonl", run))

	cctx, cancel := context.WithTimeout(ctx, r.cfg.Timeout)
	defer cancel()
	args := []string{
		"-p", sc.Prompt, "--model", r.cfg.claudeModel(), "--max-turns", fmt.Sprint(r.cfg.turnsFor(sc)),
		"--output-format", "stream-json", "--verbose",
		"--allowedTools", "Bash,Read,Grep,Glob,Skill",
		"--permission-mode", "acceptEdits",
	}
	cmd := exec.CommandContext(cctx, "claude", args...)
	cmd.Dir = fixture
	cmd.Env = SessionEnv(os.Environ(), home, bin, true)
	cmd.WaitDelay = 5 * time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	runErr := cmd.Run()
	if err := os.WriteFile(base+".jsonl", stdout.Bytes(), 0o644); err != nil {
		return rr, err
	}
	if err := os.WriteFile(base+".stderr", stderr.Bytes(), 0o644); err != nil {
		return rr, err
	}

	tr, perr := ParseTranscript(bytes.NewReader(stdout.Bytes()))
	if perr != nil {
		return rr, fmt.Errorf("parse transcript: %w", perr)
	}
	if tr.AuthError() {
		return rr, errAuth
	}
	rr.apply(sc, side, tr)
	if rr.Invalid != "" {
		rr.usageLimit = tr.UsageLimit()
		return rr, nil
	}
	if cctx.Err() == context.DeadlineExceeded {
		return rr, fmt.Errorf("timeout after %s", r.cfg.Timeout)
	}
	if runErr != nil && tr.Subtype == "" {
		return rr, fmt.Errorf("claude exited without a result: %v: %s", runErr, tail(stderr.Bytes()))
	}
	return rr, nil
}

// installGuidance runs `lsh install --agent claude-code` into the temp HOME and
// puts the side in full-delegation mode, so both sides run under one mode.
func (r *Runner) installGuidance(ctx context.Context, home, bin string) error {
	lsh := filepath.Join(bin, "lsh")
	env := SessionEnv(os.Environ(), home, bin, false)
	if engram, err := exec.LookPath("engram"); err == nil {
		env = append(env, "LSH_ENGRAM_BIN="+engram) // avoids a `go install` of engram per session
	}
	ictx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	install := exec.CommandContext(ictx, lsh, "install", "--agent", "claude-code")
	install.Env, install.Dir = env, home
	if out, err := install.CombinedOutput(); err != nil {
		return fmt.Errorf("lsh install: %w: %s", err, tail(out))
	}
	mode := exec.CommandContext(ictx, lsh, "orchestrator", "mode", "full-delegation")
	mode.Env, mode.Dir = env, home
	if out, err := mode.CombinedOutput(); err != nil && !strings.Contains(strings.ToLower(string(out)), "already") {
		return fmt.Errorf("lsh orchestrator mode full-delegation: %w: %s", err, tail(out))
	}
	return nil
}

func tail(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 600 {
		s = "..." + s[len(s)-600:]
	}
	return s
}
