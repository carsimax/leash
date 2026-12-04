package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func countEnv(env []string, name string) int {
	n := 0
	for _, kv := range env {
		if strings.HasPrefix(kv, name+"=") {
			n++
		}
	}
	return n
}

// Guards isolation and auth forwarding for the Pi runtime: the product's own
// state variables must point into the per-session temp home and the real
// ones must never leak; credentials pass through untouched; the Claude Code
// token is offered to Pi only when it is the sole credential. Breaks if a
// real PI_CODING_AGENT_DIR/GENTLE_SHELL_HOME survives, if the token mapping
// overrides an explicit credential, or if auto-setup is left enabled.
func TestPiSessionEnv(t *testing.T) {
	base := []string{
		"HOME=/real/home", "PATH=/usr/bin:/opt/homebrew/bin", "USER=me",
		"PI_CODING_AGENT_DIR=/real/home/.pi/agent", "GENTLE_SHELL_HOME=/real/home/.gentle-shell/agent",
		"GENTLE_SHELL_CONFIG=/real/home/.gentle-shell/config.json", "GENTLE_SHELL_PI=/real/pi",
		"GENTLE_SHELL_NO_AUTO_SETUP=0", "GENTLE_PI_ORCHESTRATOR_MODE=organic", "PI_OFFLINE=0",
		"CLAUDE_CONFIG_DIR=/real/home/.claude", "CLAUDECODE=1", "CLAUDE_CODE_SESSION_ID=abc", "ORCA_X=1",
		"LSH_HOME=/real/lsh", "AI_AGENT=claude-code",
	}
	t.Run("isolation", func(t *testing.T) {
		env := PiSessionEnv(base, "/tmp/h", "full-delegation")
		m := envMap(env)
		want := map[string]string{
			"HOME":                        "/tmp/h",
			"PI_CODING_AGENT_DIR":         "/tmp/h/pi-agent",
			"GENTLE_SHELL_HOME":           "/tmp/h/gentle-shell-agent",
			"GENTLE_SHELL_CONFIG":         "/tmp/h/gentle-shell-config.json",
			"GENTLE_SHELL_NO_AUTO_SETUP":  "1",
			"GENTLE_PI_ORCHESTRATOR_MODE": "full-delegation",
			"PI_OFFLINE":                  "1",
			"PATH":                        "/usr/bin:/opt/homebrew/bin",
			"USER":                        "me",
		}
		for k, v := range want {
			if m[k] != v {
				t.Errorf("%s = %q, want %q", k, m[k], v)
			}
			if n := countEnv(env, k); n != 1 {
				t.Errorf("%s set %d times, want exactly once", k, n)
			}
		}
		for _, gone := range []string{"GENTLE_SHELL_PI", "CLAUDE_CONFIG_DIR", "CLAUDECODE", "CLAUDE_CODE_SESSION_ID", "ORCA_X", "LSH_HOME", "AI_AGENT"} {
			if _, ok := m[gone]; ok {
				t.Errorf("%s leaked into the Pi session environment", gone)
			}
		}
	})
	t.Run("orchestrator mode follows the argument", func(t *testing.T) {
		if got := envMap(PiSessionEnv(base, "/tmp/h", "organic"))["GENTLE_PI_ORCHESTRATOR_MODE"]; got != "organic" {
			t.Errorf("mode = %q, want organic", got)
		}
	})
	creds := []struct {
		name string
		in   []string
		want map[string]string // expected values; "" means must be absent
	}{
		{"api key untouched", []string{"ANTHROPIC_API_KEY=k"}, map[string]string{"ANTHROPIC_API_KEY": "k", "ANTHROPIC_OAUTH_TOKEN": ""}},
		{"oauth token untouched", []string{"ANTHROPIC_OAUTH_TOKEN=o"}, map[string]string{"ANTHROPIC_OAUTH_TOKEN": "o"}},
		{"claude code token alone is mapped", []string{"CLAUDE_CODE_OAUTH_TOKEN=c"}, map[string]string{"ANTHROPIC_OAUTH_TOKEN": "c", "CLAUDE_CODE_OAUTH_TOKEN": ""}},
		{"explicit oauth wins over claude code token", []string{"ANTHROPIC_OAUTH_TOKEN=o", "CLAUDE_CODE_OAUTH_TOKEN=c"}, map[string]string{"ANTHROPIC_OAUTH_TOKEN": "o"}},
		{"api key wins over claude code token", []string{"ANTHROPIC_API_KEY=k", "CLAUDE_CODE_OAUTH_TOKEN=c"}, map[string]string{"ANTHROPIC_API_KEY": "k", "ANTHROPIC_OAUTH_TOKEN": ""}},
		{"no credential at all", nil, map[string]string{"ANTHROPIC_API_KEY": "", "ANTHROPIC_OAUTH_TOKEN": ""}},
	}
	for _, tt := range creds {
		t.Run(tt.name, func(t *testing.T) {
			m := envMap(PiSessionEnv(append([]string{"PATH=/usr/bin"}, tt.in...), "/tmp/h", "full-delegation"))
			for k, v := range tt.want {
				got, ok := m[k]
				if v == "" && ok {
					t.Errorf("%s = %q, want it absent", k, got)
				}
				if v != "" && got != v {
					t.Errorf("%s = %q, want %q", k, got, v)
				}
			}
		})
	}
}

func TestPiArgs(t *testing.T) {
	got := PiArgs("claude-sonnet-5-5", "/tmp/x/eval-harness.mjs", "Fix the typo.")
	want := []string{"--mode", "json", "--model", "anthropic/claude-sonnet-5-5", "-e", "/tmp/x/eval-harness.mjs", "Fix the typo."}
	if strings.Join(got, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("PiArgs = %q, want %q", got, want)
	}
	for _, a := range got {
		if strings.Contains(strings.ToLower(a), "yolo") {
			t.Errorf("argument %q selects a permissive mode; the run must stay in Normal mode", a)
		}
	}
}

func TestValidNpmVersion(t *testing.T) {
	tests := []struct {
		v  string
		ok bool
	}{
		{"1.8.0", true}, {"5.1.0", true}, {"1.9.0-beta.1", true}, {"latest", true}, {"next", true},
		{"", false}, {"--registry=x", false}, {"-g", false}, {"1.0.0 gentle-pi", false}, {"a/b", false}, {"1.0.0;ls", false}, {"@x", false},
	}
	for _, tt := range tests {
		t.Run(tt.v, func(t *testing.T) {
			if err := validNpmVersion(tt.v); (err == nil) != tt.ok {
				t.Fatalf("validNpmVersion(%q) = %v, want ok=%v", tt.v, err, tt.ok)
			}
		})
	}
}

type npmCall struct {
	dir  string
	env  []string
	name string
	args []string
}

// fakeNPM stands in for npm: `view` answers from a map, `install` writes the
// package.json files and the launcher shim a real install would leave behind.
type fakeNPM struct {
	calls      []npmCall
	view       map[string]string
	installed  map[string]string // version actually written, overriding the pinned one
	installErr error
	noShim     bool
}

func (f *fakeNPM) run(_ context.Context, dir string, env []string, name string, args ...string) ([]byte, error) {
	f.calls = append(f.calls, npmCall{dir, env, name, args})
	switch {
	case len(args) > 0 && args[0] == "view":
		return []byte(f.view[args[1]] + "\n"), nil
	case len(args) > 0 && args[0] == "install":
		if f.installErr != nil {
			return []byte("npm ERR! boom"), f.installErr
		}
		prefix := ""
		for i, a := range args {
			if a == "--prefix" {
				prefix = args[i+1]
			}
		}
		for _, a := range args {
			if i := strings.LastIndex(a, "@"); i > 0 && !strings.HasPrefix(a, "-") {
				pkg, ver := a[:i], a[i+1:]
				if v, ok := f.installed[pkg]; ok {
					ver = v
				}
				d := filepath.Join(prefix, "node_modules", filepath.FromSlash(pkg))
				_ = os.MkdirAll(d, 0o755)
				_ = os.WriteFile(filepath.Join(d, "package.json"), []byte(`{"name":"`+pkg+`","version":"`+ver+`"}`), 0o644)
			}
		}
		if !f.noShim {
			bin := filepath.Join(prefix, "node_modules", ".bin")
			_ = os.MkdirAll(bin, 0o755)
			_ = os.WriteFile(filepath.Join(bin, "gentle-shell"), []byte("#!/bin/sh\n"), 0o755)
		}
	}
	return nil, nil
}

func joined(args []string) string { return strings.Join(args, " ") }

// Guards S2: versions are resolved from npm view when not overridden, pinned
// in one non-global install into the run's own prefix, and the versions that
// actually landed on disk are what gets recorded. Breaks if install runs
// globally, drops --prefix, installs unpinned, or records the requested rather
// than the installed version.
func TestInstallGentleShellResolvesAndPins(t *testing.T) {
	work := t.TempDir()
	f := &fakeNPM{view: map[string]string{"@earendil-works/pi-coding-agent": "1.8.0", "gentle-pi": "5.1.0"}}
	in, err := InstallGentleShell(context.Background(), f.run, work, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if in.PiVersion != "1.8.0" || in.GentlePiVersion != "5.1.0" {
		t.Errorf("versions = %s / %s, want 1.8.0 / 5.1.0", in.PiVersion, in.GentlePiVersion)
	}
	if len(f.calls) != 3 {
		t.Fatalf("npm calls = %d (%v), want view, view, install", len(f.calls), f.calls)
	}
	if got := joined(f.calls[0].args); got != "view @earendil-works/pi-coding-agent version" {
		t.Errorf("first call = npm %s", got)
	}
	if got := joined(f.calls[1].args); got != "view gentle-pi version" {
		t.Errorf("second call = npm %s", got)
	}
	install := f.calls[2]
	prefix := filepath.Join(work, "gentle-shell", "prefix")
	wantArgs := []string{"install", "--prefix", prefix, "--ignore-scripts", "--no-audit", "--no-fund", "--loglevel=error",
		"@earendil-works/pi-coding-agent@1.8.0", "gentle-pi@5.1.0"}
	if joined(install.args) != joined(wantArgs) {
		t.Errorf("install args = %q\nwant         %q", install.args, wantArgs)
	}
	for _, a := range install.args {
		if a == "-g" || a == "--global" {
			t.Errorf("install must never be global: %v", install.args)
		}
	}
	if in.Prefix != prefix || in.Bin != filepath.Join(prefix, "node_modules", ".bin", "gentle-shell") {
		t.Errorf("Prefix=%s Bin=%s", in.Prefix, in.Bin)
	}
	cache := filepath.Join(work, "gentle-shell", "npm-cache")
	if m := envMap(install.env); m["npm_config_cache"] != cache {
		t.Errorf("npm_config_cache = %q, want %q (the user's npm cache must stay untouched)", m["npm_config_cache"], cache)
	}
	if m := envMap(install.env); m["GENTLE_PI_SKIP_GENTLE_AI_INSTALL"] != "1" {
		t.Errorf("GENTLE_PI_SKIP_GENTLE_AI_INSTALL = %q, want 1", m["GENTLE_PI_SKIP_GENTLE_AI_INSTALL"])
	}
}

func TestInstallGentleShellOverridesSkipView(t *testing.T) {
	f := &fakeNPM{}
	in, err := InstallGentleShell(context.Background(), f.run, t.TempDir(), "1.7.0", "5.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 1 || f.calls[0].args[0] != "install" {
		t.Fatalf("calls = %v, want only the install (versions were given)", f.calls)
	}
	if !strings.Contains(joined(f.calls[0].args), "@earendil-works/pi-coding-agent@1.7.0 gentle-pi@5.0.0") {
		t.Errorf("install args = %v", f.calls[0].args)
	}
	if in.PiVersion != "1.7.0" || in.GentlePiVersion != "5.0.0" {
		t.Errorf("versions = %s / %s", in.PiVersion, in.GentlePiVersion)
	}
}

func TestInstallGentleShellRecordsInstalledVersion(t *testing.T) {
	f := &fakeNPM{installed: map[string]string{"gentle-pi": "5.2.0"}}
	in, err := InstallGentleShell(context.Background(), f.run, t.TempDir(), "1.8.0", "latest")
	if err != nil {
		t.Fatal(err)
	}
	if in.GentlePiVersion != "5.2.0" {
		t.Errorf("GentlePiVersion = %q, want the installed 5.2.0 (a dist-tag resolves to a real version)", in.GentlePiVersion)
	}
}

func TestInstallGentleShellFailures(t *testing.T) {
	tests := []struct {
		name    string
		f       *fakeNPM
		pi, gp  string
		wantErr string
	}{
		{"empty view output", &fakeNPM{view: map[string]string{}}, "", "", "could not resolve"},
		{"garbage view output", &fakeNPM{view: map[string]string{"@earendil-works/pi-coding-agent": "npm ERR! 404", "gentle-pi": "5.1.0"}}, "", "", "could not resolve"},
		{"install fails", &fakeNPM{installErr: errors.New("exit status 1")}, "1.8.0", "5.1.0", "npm install"},
		{"exact pin lands on another version", &fakeNPM{installed: map[string]string{"gentle-pi": "9.9.9"}}, "1.8.0", "5.1.0", "installed gentle-pi 9.9.9, want 5.1.0"},
		{"launcher shim missing", &fakeNPM{noShim: true}, "1.8.0", "5.1.0", "gentle-shell"},
		{"bad pi version", &fakeNPM{}, "--registry=x", "5.1.0", "--pi-version"},
		{"bad gentle-pi version", &fakeNPM{}, "1.8.0", "a b", "--gentle-pi-version"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := InstallGentleShell(context.Background(), tt.f.run, t.TempDir(), tt.pi, tt.gp)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("err = %v, want it to contain %q", err, tt.wantErr)
			}
			for _, c := range tt.f.calls {
				if c.args[0] == "install" && (tt.name == "bad pi version" || tt.name == "bad gentle-pi version") {
					t.Errorf("an invalid version must be rejected before npm install runs")
				}
			}
		})
	}
}

// fakeGentleShell lays out an install prefix whose launcher replays a canned
// transcript and records what it was started with, so piSession runs offline.
type fakeGentleShell struct {
	prefix, argsFile, envFile, pwdFile, extCopy string
}

func newFakeGentleShell(t *testing.T, stdout, stderr string, exit int, sleep string) *fakeGentleShell {
	t.Helper()
	requireTool(t, "sh")
	dir := t.TempDir()
	f := &fakeGentleShell{
		prefix:   filepath.Join(dir, "prefix"),
		argsFile: filepath.Join(dir, "args"), envFile: filepath.Join(dir, "env"),
		pwdFile: filepath.Join(dir, "pwd"), extCopy: filepath.Join(dir, "ext.mjs"),
	}
	bin := filepath.Join(f.prefix, "node_modules", ".bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
printf '%s\n' "$@" > "` + f.argsFile + `"
env > "` + f.envFile + `"
pwd > "` + f.pwdFile + `"
prev=""
for a in "$@"; do
  if [ "$prev" = "-e" ]; then cp "$a" "` + f.extCopy + `"; fi
  prev="$a"
done
` + func() string {
		if sleep != "" {
			return "exec sleep " + sleep + "\n"
		}
		return ""
	}() + `cat "` + stdout + `"
` + func() string {
		if stderr != "" {
			return `cat "` + stderr + `" >&2` + "\n"
		}
		return ""
	}() + `exit ` + strconv.Itoa(exit) + "\n"
	if err := os.WriteFile(filepath.Join(bin, "gentle-shell"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return f
}

func productRunner(t *testing.T, f *fakeGentleShell) *Runner {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return &Runner{
		cfg: Config{
			Compare: "products", ModelID: "claude-sonnet-5-5", MaxTurns: 8, Timeout: time.Minute, Runs: 1,
			Out: t.TempDir(), Sides: []string{"leash", "gentle-shell"}, GentleMode: "full-delegation",
		},
		exe: exe, log: io.Discard,
		pi: &PiInstall{Prefix: f.prefix, Bin: filepath.Join(f.prefix, "node_modules", ".bin", "gentle-shell"), PiVersion: "1.8.0", GentlePiVersion: "5.1.0"},
	}
}

// Guards the whole gentle-shell session path offline: fixture in an isolated
// temp dir, launcher started from the pinned prefix with the documented
// flags, product state redirected into a temp home, the generated extension
// present, the raw stream saved, and the normalized calls graded with the
// scenario's predicates. Breaks if any of those wires is cut.
func TestPiSessionRunsGradesAndIsolates(t *testing.T) {
	requireTool(t, "git")
	out, _ := filepath.Abs("testdata/pi/delegate_denied.jsonl")
	f := newFakeGentleShell(t, out, "", 0, "")
	r := productRunner(t, f)
	for k, v := range map[string]string{"ANTHROPIC_API_KEY": "key-123", "PI_CODING_AGENT_DIR": "/real/pi", "GENTLE_SHELL_HOME": "/real/gs"} {
		t.Setenv(k, v)
	}
	sc := scenarioByID(t, "small-fix-delegates")

	rr, err := r.piSession(context.Background(), sc, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !rr.Passed {
		t.Errorf("small-fix-delegates should pass on the recorded transcript: %+v", rr.Results)
	}
	if got := strings.Join(rr.Tools, ","); got != "Read,Agent" {
		t.Errorf("Tools = %s, want Read,Agent", got)
	}
	if rr.NumTurns != 3 || rr.Transcript != filepath.Join("transcripts", "gentle-shell", "small-fix-delegates", "run1.jsonl") {
		t.Errorf("NumTurns=%d Transcript=%q", rr.NumTurns, rr.Transcript)
	}
	saved, err := os.ReadFile(filepath.Join(r.cfg.Out, rr.Transcript))
	if err != nil {
		t.Fatal(err)
	}
	want, _ := os.ReadFile("testdata/pi/delegate_denied.jsonl")
	if !bytes.Equal(saved, want) {
		t.Errorf("the raw stream must be saved untouched")
	}
	if _, err := os.Stat(filepath.Join(r.cfg.Out, "transcripts", "gentle-shell", "small-fix-delegates", "run1.stderr")); err != nil {
		t.Errorf("stderr not saved: %v", err)
	}

	args, _ := os.ReadFile(f.argsFile)
	lines := strings.Split(strings.TrimRight(string(args), "\n"), "\n")
	if len(lines) != 7 || strings.Join(lines[:4], " ") != "--mode json --model anthropic/claude-sonnet-5-5" || lines[4] != "-e" || lines[6] != sc.Prompt {
		t.Errorf("launcher args = %q", lines)
	}
	env := envMap(strings.Split(string(mustRead(t, f.envFile)), "\n"))
	home := env["HOME"]
	if home == "" || !strings.HasPrefix(home, os.TempDir()) && !strings.HasPrefix(resolveAbs(home), resolveAbs(os.TempDir())) {
		t.Errorf("HOME = %q, want a temp dir", home)
	}
	if env["PI_CODING_AGENT_DIR"] != filepath.Join(home, "pi-agent") || env["GENTLE_SHELL_HOME"] != filepath.Join(home, "gentle-shell-agent") {
		t.Errorf("product state not redirected: %q %q", env["PI_CODING_AGENT_DIR"], env["GENTLE_SHELL_HOME"])
	}
	if env["GENTLE_SHELL_NO_AUTO_SETUP"] != "1" || env["GENTLE_PI_ORCHESTRATOR_MODE"] != "full-delegation" {
		t.Errorf("no-auto-setup=%q mode=%q", env["GENTLE_SHELL_NO_AUTO_SETUP"], env["GENTLE_PI_ORCHESTRATOR_MODE"])
	}
	if env["ANTHROPIC_API_KEY"] != "key-123" {
		t.Errorf("the API key must be forwarded untouched")
	}
	pwd := strings.TrimSpace(string(mustRead(t, f.pwdFile)))
	if !strings.Contains(pwd, "lsh-eval-fixture-") {
		t.Errorf("cwd = %q, want the temp fixture", pwd)
	}
	if _, err := os.Stat(pwd); err == nil {
		t.Errorf("the fixture %s must be removed after the session", pwd)
	}
	if _, err := os.Stat(home); err == nil {
		t.Errorf("the temp home %s must be removed after the session", home)
	}
	ext := string(mustRead(t, f.extCopy))
	if !strings.Contains(ext, "pi-policy") || !strings.Contains(ext, DenyMarker) {
		t.Errorf("the generated extension was not loaded with -e")
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestPiSessionAuthFailureStopsTheRun(t *testing.T) {
	requireTool(t, "git")
	dir := t.TempDir()
	empty := filepath.Join(dir, "empty")
	errf := filepath.Join(dir, "err")
	_ = os.WriteFile(empty, nil, 0o644)
	_ = os.WriteFile(errf, []byte("No API key found for anthropic.\n\nUse /login to log into a provider\n"), 0o644)
	f := newFakeGentleShell(t, empty, errf, 1, "")
	_, err := productRunner(t, f).piSession(context.Background(), scenarioByID(t, "explain-readonly"), 1)
	if !errors.Is(err, errAuth) {
		t.Fatalf("err = %v, want errAuth", err)
	}
}

func TestPiSessionTimeout(t *testing.T) {
	requireTool(t, "git")
	empty := filepath.Join(t.TempDir(), "empty")
	_ = os.WriteFile(empty, nil, 0o644)
	f := newFakeGentleShell(t, empty, "", 0, "30")
	r := productRunner(t, f)
	r.cfg.Timeout = 300 * time.Millisecond
	_, err := r.piSession(context.Background(), scenarioByID(t, "explain-readonly"), 1)
	if err == nil || !strings.Contains(err.Error(), "timeout after") {
		t.Fatalf("err = %v, want a timeout error", err)
	}
}

func TestPiSessionExitWithoutResult(t *testing.T) {
	requireTool(t, "git")
	dir := t.TempDir()
	empty := filepath.Join(dir, "empty")
	errf := filepath.Join(dir, "err")
	_ = os.WriteFile(empty, nil, 0o644)
	_ = os.WriteFile(errf, []byte("Model anthropic/nope not found\n"), 0o644)
	f := newFakeGentleShell(t, empty, errf, 1, "")
	_, err := productRunner(t, f).piSession(context.Background(), scenarioByID(t, "explain-readonly"), 1)
	if err == nil || errors.Is(err, errAuth) || !strings.Contains(err.Error(), "gentle-shell exited without a result") || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("err = %v, want an exit-without-result error carrying stderr", err)
	}
}
