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

// Runner executes the A/B run described by a Config.
type Runner struct {
	cfg    Config
	repo   string // top level of the lsh repository revisions are exported from
	exe    string // this binary, registered as the PreToolUse hook
	work   string // scratch directory for exported sources and binaries
	log    io.Writer
	binDir map[string]string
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
		StartedAt: time.Now().UTC(), Model: r.cfg.Model, MaxTurns: r.cfg.MaxTurns, Runs: r.cfg.Runs,
		Mode: "full-delegation", Sides: map[string]SideInfo{},
	}
	r.binDir = map[string]string{}
	for _, side := range r.cfg.Sides {
		rev := r.cfg.revFor(side)
		fmt.Fprintf(r.log, "building %s from %s\n", side, rev)
		sha, bin, err := r.buildSide(ctx, side, rev)
		if err != nil {
			return nil, fmt.Errorf("build %s (%s): %w", side, rev, err)
		}
		r.binDir[side] = bin
		res.Sides[side] = SideInfo{Rev: rev, SHA: sha}
	}

	var runErr error
loop:
	for _, sc := range Scenarios() {
		if r.cfg.Only != "" && sc.ID != r.cfg.Only {
			continue
		}
		sr := ScenarioResult{ID: sc.ID, Sides: map[string][]RunResult{}}
		res.Scenarios = append(res.Scenarios, sr)
		idx := len(res.Scenarios) - 1
		for run := 1; run <= r.cfg.Runs; run++ {
			// Sides alternate within a run so drift in the model or the
			// service hits both of them alike.
			for _, side := range r.cfg.Sides {
				rr, err := r.session(ctx, side, sc, run)
				if errors.Is(err, errAuth) {
					runErr = fmt.Errorf("%w\n%s", errAuth, authHelp)
					break loop
				}
				if err != nil {
					rr.Error = err.Error()
				}
				res.Scenarios[idx].Sides[side] = append(res.Scenarios[idx].Sides[side], rr)
				fmt.Fprintf(r.log, "%-9s %-26s run %d: %s\n", side, sc.ID, run, summarize(rr))
			}
		}
	}
	if werr := writeOutputs(r.cfg.Out, res); werr != nil && runErr == nil {
		runErr = werr
	}
	return res, runErr
}

func summarize(rr RunResult) string {
	status := "FAIL"
	if rr.Passed {
		status = "pass"
	}
	if rr.Error != "" {
		status = "ERROR " + rr.Error
	}
	return fmt.Sprintf("%s (turns %d, tools %s)", status, rr.NumTurns, strings.Join(rr.Tools, ","))
}

func writeOutputs(out string, res *Results) error {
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
	patched, err := PatchSettings(raw, HookCommand(r.exe, fixture, home))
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
		"-p", sc.Prompt, "--model", r.cfg.Model, "--max-turns", fmt.Sprint(r.cfg.MaxTurns),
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
	rr.Tools = tr.Sequence()
	rr.FinalText = truncate(tr.FinalText, 600)
	rr.NumTurns, rr.CostUSD = tr.NumTurns, tr.CostUSD
	g := Grade(sc, tr)
	rr.Results, rr.Passed = g.Results, g.Passed()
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
