package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// The gentle-shell side runs Pi (@earendil-works/pi-coding-agent) through the
// gentle-shell launcher that the gentle-pi npm package ships, so the product
// loads the way users get it. Everything below was confirmed against the
// installed packages (pi-coding-agent 1.8.0, gentle-pi 5.1.0): `pi --help`,
// docs/json.md, docs/extensions.md, the gentle-pi launcher and README.

const (
	piPackage       = "@earendil-works/pi-coding-agent"
	gentlePiPackage = "gentle-pi"
)

const piAuthHelp = `gentle-shell could not authenticate inside the isolated session ("No API key found" or a provider 401).
The harness never copies, reads or prints credential files, so it cannot borrow your Pi
or Claude login. To continue, give the isolated session a credential through the
environment, which the harness forwards untouched:
  - ANTHROPIC_API_KEY, or
  - ANTHROPIC_OAUTH_TOKEN (CLAUDE_CODE_OAUTH_TOKEN is passed to Pi as ANTHROPIC_OAUTH_TOKEN
    when neither of the other two is set).
Then run the harness again.`

// cmdRunner runs one command and returns its combined output. dir may be empty.
type cmdRunner func(ctx context.Context, dir string, env []string, name string, args ...string) ([]byte, error)

func execRunner(ctx context.Context, dir string, env []string, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir, cmd.Env = dir, env
	return cmd.CombinedOutput()
}

// PiInstall is the npm install of both packages for one run.
type PiInstall struct {
	Prefix          string // npm --prefix directory
	Bin             string // the gentle-shell launcher inside it
	PiVersion       string // installed @earendil-works/pi-coding-agent version
	GentlePiVersion string // installed gentle-pi version
}

var (
	npmVersionRe = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z.+_-]*$`)
	semverLineRe = regexp.MustCompile(`^\d+\.\d+\.\d+\S*$`)
)

// validNpmVersion accepts a version or dist-tag as one safe npm argument: it
// must not be able to read as an option or carry a second package.
func validNpmVersion(v string) error {
	if !npmVersionRe.MatchString(v) {
		return fmt.Errorf("%q is not a version or dist-tag", v)
	}
	return nil
}

// resolveLatest runs `npm view <pkg> version`. It reaches the npm registry.
func resolveLatest(ctx context.Context, run cmdRunner, env []string, pkg string) (string, error) {
	out, err := run(ctx, "", env, "npm", "view", pkg, "version")
	v := strings.TrimSpace(string(out))
	if err != nil || !semverLineRe.MatchString(v) {
		return "", fmt.Errorf("could not resolve the current %s version with `npm view`: %v: %s", pkg, err, tail(out))
	}
	return v, nil
}

// InstallGentleShell installs pi-coding-agent and gentle-pi at pinned versions
// into <work>/gentle-shell/prefix, once per run. Empty versions resolve to the
// current published ones. The install is never global, keeps npm's cache in the
// work directory, and skips lifecycle scripts: gentle-pi's postinstall
// downloads a native-review binary from GitHub, which no scenario needs. The
// versions that actually landed on disk are returned.
func InstallGentleShell(ctx context.Context, run cmdRunner, work, piVer, gentlePiVer string) (*PiInstall, error) {
	for _, v := range []struct{ flag, value string }{{"--pi-version", piVer}, {"--gentle-pi-version", gentlePiVer}} {
		if v.value != "" {
			if err := validNpmVersion(v.value); err != nil {
				return nil, fmt.Errorf("%s: %w", v.flag, err)
			}
		}
	}
	base := filepath.Join(work, "gentle-shell")
	prefix := filepath.Join(base, "prefix")
	if err := os.MkdirAll(prefix, 0o755); err != nil {
		return nil, err
	}
	env := append(os.Environ(),
		"npm_config_cache="+filepath.Join(base, "npm-cache"),
		"npm_config_update_notifier=false",
		"GENTLE_PI_SKIP_GENTLE_AI_INSTALL=1",
	)
	var err error
	if piVer == "" {
		if piVer, err = resolveLatest(ctx, run, env, piPackage); err != nil {
			return nil, err
		}
	}
	if gentlePiVer == "" {
		if gentlePiVer, err = resolveLatest(ctx, run, env, gentlePiPackage); err != nil {
			return nil, err
		}
	}
	args := []string{"install", "--prefix", prefix, "--ignore-scripts", "--no-audit", "--no-fund", "--loglevel=error",
		piPackage + "@" + piVer, gentlePiPackage + "@" + gentlePiVer}
	ictx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	if out, err := run(ictx, "", env, "npm", args...); err != nil {
		return nil, fmt.Errorf("npm install into %s: %w: %s", prefix, err, tail(out))
	}
	in := &PiInstall{Prefix: prefix, Bin: filepath.Join(prefix, "node_modules", ".bin", "gentle-shell")}
	for _, p := range []struct {
		pkg, want string
		dst       *string
	}{{piPackage, piVer, &in.PiVersion}, {gentlePiPackage, gentlePiVer, &in.GentlePiVersion}} {
		got, err := installedVersion(prefix, p.pkg)
		if err != nil {
			return nil, err
		}
		if semverLineRe.MatchString(p.want) && got != p.want {
			return nil, fmt.Errorf("installed %s %s, want %s", p.pkg, got, p.want)
		}
		*p.dst = got
	}
	if _, err := os.Stat(in.Bin); err != nil {
		return nil, fmt.Errorf("the gentle-shell launcher is missing after install: %w", err)
	}
	return in, nil
}

func installedVersion(prefix, pkg string) (string, error) {
	data, err := os.ReadFile(filepath.Join(prefix, "node_modules", filepath.FromSlash(pkg), "package.json"))
	if err != nil {
		return "", fmt.Errorf("installed %s: %w", pkg, err)
	}
	var meta struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &meta); err != nil || meta.Version == "" {
		return "", fmt.Errorf("installed %s: no version in package.json", pkg)
	}
	return meta.Version, nil
}

// PiAgentDir and GentleShellHome are the product state directories inside a
// session's temporary HOME.
func PiAgentDir(home string) string      { return filepath.Join(home, "pi-agent") }
func GentleShellHome(home string) string { return filepath.Join(home, "gentle-shell-agent") }

// Variables dropped from the Pi session environment: the ones that tie it to
// the invoking Claude Code session or to the user's own product setup. The
// product's state variables are then set to the temp home.
var piScrubbed = map[string]bool{
	"HOME": true, "CLAUDE_CONFIG_DIR": true, "CLAUDECODE": true, "CLAUDE_PID": true,
	"CLAUDE_EFFORT": true, "AI_AGENT": true, "LSH_HOME": true,
	"PI_CODING_AGENT_DIR": true, "PI_CODING_AGENT_SESSION_DIR": true, "PI_OFFLINE": true,
	"GENTLE_SHELL_HOME": true, "GENTLE_SHELL_CONFIG": true, "GENTLE_SHELL_PI": true,
	"GENTLE_SHELL_NO_AUTO_SETUP": true,
}

// PiSessionEnv builds the environment of one gentle-shell session. Product
// state (HOME, PI_CODING_AGENT_DIR, GENTLE_SHELL_HOME and the launcher config)
// points into the temp home. First-run provisioning is off, because it
// downloads a binary and installs companion packages from the network; the
// package's own tools and agents load without it. PI_OFFLINE stops Pi's
// startup requests to pi.dev; model calls are unaffected. The orchestrator
// mode is set explicitly. Credentials pass through untouched, and the Claude
// Code token is offered to Pi only when it is the sole credential.
func PiSessionEnv(base []string, home, orchestratorMode string) []string {
	var env []string
	have := map[string]string{}
	for _, kv := range base {
		name, value, _ := strings.Cut(kv, "=")
		have[name] = value
		switch {
		case piScrubbed[name]:
		case strings.HasPrefix(name, "ORCA_"), strings.HasPrefix(name, "CLAUDE_CODE_"), strings.HasPrefix(name, "GENTLE_PI_"):
		default:
			env = append(env, kv)
		}
	}
	if have["ANTHROPIC_API_KEY"] == "" && have["ANTHROPIC_OAUTH_TOKEN"] == "" && have["CLAUDE_CODE_OAUTH_TOKEN"] != "" {
		env = append(env, "ANTHROPIC_OAUTH_TOKEN="+have["CLAUDE_CODE_OAUTH_TOKEN"])
	}
	return append(env,
		"HOME="+home,
		"PI_CODING_AGENT_DIR="+PiAgentDir(home),
		"GENTLE_SHELL_HOME="+GentleShellHome(home),
		"GENTLE_SHELL_CONFIG="+filepath.Join(home, "gentle-shell-config.json"),
		"GENTLE_SHELL_NO_AUTO_SETUP=1",
		"GENTLE_PI_ORCHESTRATOR_MODE="+orchestratorMode,
		"PI_OFFLINE=1",
	)
}

// PiArgs is the gentle-shell command line: headless JSON mode, the exact model
// id under the anthropic provider, and the harness extension. No permission
// override is passed, so the session stays in gentle-pi's Normal mode.
func PiArgs(modelID, extPath, prompt string) []string {
	return []string{"--mode", "json", "--model", "anthropic/" + modelID, "-e", extPath, prompt}
}

// piSession runs one scenario once on the gentle-shell side. As on the Claude
// side, an error return carries an infrastructure problem and errAuth stops
// the run.
func (r *Runner) piSession(ctx context.Context, sc Scenario, run int) (RunResult, error) {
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
	for _, d := range []string{PiAgentDir(home), GentleShellHome(home)} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return rr, err
		}
	}
	if err := CreateFixture(fixture, sc); err != nil {
		return rr, fmt.Errorf("fixture: %w", err)
	}
	ext := filepath.Join(home, "eval-harness.mjs")
	if err := WritePiExtension(ext, PiExtensionConfig{
		Exe: r.exe, Fixture: fixture, Home: home, ReadRoots: []string{r.pi.Prefix},
		MaxTurns: r.cfg.MaxTurns, Timeout: r.cfg.Timeout,
	}); err != nil {
		return rr, err
	}

	dir := filepath.Join(r.cfg.Out, "transcripts", sideGentleShell, sc.ID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return rr, err
	}
	base := filepath.Join(dir, fmt.Sprintf("run%d", run))
	rr.Transcript = filepath.Join("transcripts", sideGentleShell, sc.ID, fmt.Sprintf("run%d.jsonl", run))

	cctx, cancel := context.WithTimeout(ctx, r.cfg.Timeout)
	defer cancel()
	cmd := exec.CommandContext(cctx, r.pi.Bin, PiArgs(r.cfg.ModelID, ext, sc.Prompt)...)
	cmd.Dir = fixture
	// Stdin stays unset (/dev/null): pi reads piped stdin to EOF and prepends it
	// to the prompt, so an inherited open pipe would hang the session.
	cmd.Stdin = nil
	cmd.Env = PiSessionEnv(os.Environ(), home, r.cfg.GentleMode)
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

	tr, perr := ParsePiTranscript(bytes.NewReader(stdout.Bytes()))
	if perr != nil {
		return rr, fmt.Errorf("parse transcript: %w", perr)
	}
	if PiAuthFailure(tr, stderr.String()) {
		return rr, errAuth
	}
	rr.Tools = tr.Sequence()
	rr.FinalText = truncate(tr.FinalText, 600)
	rr.NumTurns, rr.CostUSD = tr.NumTurns, tr.CostUSD
	g := Grade(sc.ForSide(sideGentleShell), tr)
	rr.Results, rr.Passed = g.Results, g.Passed()
	if cctx.Err() == context.DeadlineExceeded {
		return rr, fmt.Errorf("timeout after %s", r.cfg.Timeout)
	}
	if tr.IsError {
		return rr, fmt.Errorf("provider error: %s", tr.APIError)
	}
	if runErr != nil && tr.Subtype == "" {
		return rr, fmt.Errorf("gentle-shell exited without a result: %v: %s", runErr, tail(stderr.Bytes()))
	}
	return rr, nil
}
