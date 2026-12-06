package engram

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

// The contract tests live in the internal package: the download, version,
// probe and handshake paths can only be kept away from the network and from
// real binaries through the package-level variables.

const (
	contractHelperEnv   = "LSH_CONTRACT_ENGRAM_HELPER"
	contractResponseEnv = "LSH_CONTRACT_ENGRAM_RESPONSE"
	contractGoodFrame   = `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2024-11-05","capabilities":{},"serverInfo":{"name":"engram","version":"1"}}}`
	contractRegistry    = "{\n  \"mcpServers\": {\n    \"engram\": {\n      \"args\": [\n        \"mcp\",\n        \"--tools=agent\"\n      ],\n      \"command\": \"engram\"\n    }\n  }\n}\n"
	contractServerFile  = "{\n  \"args\": [\n    \"mcp\",\n    \"--tools=agent\"\n  ],\n  \"command\": \"engram\"\n}\n"
)

type contractPaths struct {
	home, registry, rule, prompt, settings string
}

func contractHome(t *testing.T) contractPaths {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("LSH_ENGRAM_BIN", "")
	t.Setenv("LSH_HOME", "")
	SetLookPathForTest(t, "", "engram is not on PATH")
	return contractPaths{
		home:     home,
		registry: filepath.Join(home, ".claude.json"),
		rule:     filepath.Join(home, ".claude", "rules", "lsh-engram.md"),
		prompt:   filepath.Join(home, ".claude", "CLAUDE.md"),
		settings: filepath.Join(home, ".claude", "settings.json"),
	}
}

func contractPut(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func contractGet(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func contractMissing(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("%s exists (err=%v), want it absent", path, err)
	}
}

func contractModeOf(t *testing.T, path string) os.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

func contractSameText(a, b string) bool {
	return strings.TrimSuffix(a, "\n") == strings.TrimSuffix(b, "\n")
}

// contractStubAdapter wraps the real Claude adapter with switchable answers.
type contractStubAdapter struct {
	agents.Adapter
	agent        model.AgentID
	noMCP        bool
	noPrompt     bool
	otherStrateg bool
}

func (a contractStubAdapter) Agent() model.AgentID {
	if a.agent != "" {
		return a.agent
	}
	return a.Adapter.Agent()
}
func (a contractStubAdapter) SupportsMCP() bool          { return !a.noMCP }
func (a contractStubAdapter) SupportsSystemPrompt() bool { return !a.noPrompt }
func (a contractStubAdapter) SystemPromptStrategy() model.SystemPromptStrategy {
	if a.otherStrateg {
		return model.SystemPromptStrategy(250)
	}
	return a.Adapter.SystemPromptStrategy()
}

// --- caller binary ---

func TestContractCallerBinary(t *testing.T) {
	if system.EngramBinEnv != "LSH_ENGRAM_BIN" {
		t.Fatalf("EngramBinEnv = %q", system.EngramBinEnv)
	}
	cases := []struct {
		value, want string
		ok          bool
	}{
		{"", "", false},
		{"engram", "", false},
		{"./bin/engram", "", false},
		{"/opt/x/engram", "/opt/x/engram", true},
		{"/opt/x/../y//engram", "/opt/y/engram", true},
	}
	for _, tc := range cases {
		t.Setenv("LSH_ENGRAM_BIN", tc.value)
		got, ok := CallerBinary()
		if got != tc.want || ok != tc.ok {
			t.Errorf("CallerBinary with %q = %q, %v; want %q, %v", tc.value, got, ok, tc.want, tc.ok)
		}
	}
}

func TestContractValidateCallerBinary(t *testing.T) {
	dir := t.TempDir()
	executable := filepath.Join(dir, "engram")
	plain := filepath.Join(dir, "plain")
	contractPut(t, executable, "#!/bin/sh\n", 0o755)
	contractPut(t, plain, "x", 0o644)
	missing := filepath.Join(dir, "missing")

	cases := []struct {
		name, value, want string
	}{
		{"unset", "", ""},
		{"executable", executable, ""},
		{"relative", "bin/engram", `LSH_ENGRAM_BIN must be an absolute path, got "bin/engram"`},
		{"missing", missing, "LSH_ENGRAM_BIN=" + missing + ": file is missing"},
		{"directory", dir, "LSH_ENGRAM_BIN=" + dir + ": not a regular file"},
		{"not executable", plain, "LSH_ENGRAM_BIN=" + plain + ": file is not executable"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("LSH_ENGRAM_BIN", tc.value)
			err := ValidateCallerBinary()
			if tc.want == "" {
				if err != nil {
					t.Fatalf("error = %v", err)
				}
				return
			}
			if err == nil || err.Error() != tc.want {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
	t.Run("stat failure", func(t *testing.T) {
		under := filepath.Join(plain, "child")
		t.Setenv("LSH_ENGRAM_BIN", under)
		err := ValidateCallerBinary()
		if err == nil || !strings.HasPrefix(err.Error(), "LSH_ENGRAM_BIN="+under+": ") || strings.HasSuffix(err.Error(), "file is missing") {
			t.Fatalf("error = %v", err)
		}
	})
}

// --- setup helpers and probes ---

func TestContractSetupHelpers(t *testing.T) {
	if SetupModeEnvVar != "LSH_ENGRAM_SETUP_MODE" || SetupStrictEnvVar != "LSH_ENGRAM_SETUP_STRICT" {
		t.Fatalf("env names = %q, %q", SetupModeEnvVar, SetupStrictEnvVar)
	}
	if SetupModeOff != "off" || SetupModeSupported != "supported" {
		t.Fatalf("modes = %q, %q", SetupModeOff, SetupModeSupported)
	}
	modes := map[string]SetupMode{
		"": SetupModeSupported, "supported": SetupModeSupported, "off": SetupModeOff, " OFF\n": SetupModeOff,
		"Supported": SetupModeSupported, "all": SetupModeSupported, "0": SetupModeSupported, "false": SetupModeSupported,
	}
	for in, want := range modes {
		if got := ParseSetupMode(in); got != want {
			t.Errorf("ParseSetupMode(%q) = %q, want %q", in, got, want)
		}
	}
	strict := map[string]bool{
		"1": true, "true": true, "yes": true, "on": true, " TRUE ": true, "On": true, "YES\n": true,
		"": false, "0": false, "false": false, "y": false, "enabled": false, "2": false,
	}
	for in, want := range strict {
		if got := ParseSetupStrict(in); got != want {
			t.Errorf("ParseSetupStrict(%q) = %v, want %v", in, got, want)
		}
	}
	if slug, ok := SetupAgentSlug(model.AgentClaudeCode); slug != "claude-code" || !ok {
		t.Fatalf("SetupAgentSlug(claude) = %q, %v", slug, ok)
	}
	for _, agent := range []model.AgentID{"", "cursor", "Claude-Code"} {
		if slug, ok := SetupAgentSlug(agent); slug != "" || ok {
			t.Fatalf("SetupAgentSlug(%q) = %q, %v", agent, slug, ok)
		}
	}
	attempts := []struct {
		mode  SetupMode
		agent model.AgentID
		want  bool
	}{
		{SetupModeSupported, model.AgentClaudeCode, true},
		{SetupModeOff, model.AgentClaudeCode, false},
		{"", model.AgentClaudeCode, false},
		{"other", model.AgentClaudeCode, false},
		{SetupModeSupported, "cursor", false},
	}
	for _, tc := range attempts {
		if got := ShouldAttemptSetup(tc.mode, tc.agent); got != tc.want {
			t.Errorf("ShouldAttemptSetup(%q, %q) = %v", tc.mode, tc.agent, got)
		}
	}
}

func TestContractProbeProtocolFlag(t *testing.T) {
	type call struct {
		command  string
		deadline time.Duration
	}
	var calls []call
	var out []byte
	var fail error
	previous := runProtocolProbeCommand
	runProtocolProbeCommand = func(ctx context.Context, command string) ([]byte, error) {
		deadline, ok := ctx.Deadline()
		if !ok {
			t.Error("probe context has no deadline")
		}
		calls = append(calls, call{command, time.Until(deadline)})
		return out, fail
	}
	t.Cleanup(func() { runProtocolProbeCommand = previous })

	out = []byte("usage\n  --protocol <mode>\n")
	got, err := ProbeProtocolFlag(context.Background())
	if err != nil || got != "usage\n  --protocol <mode>\n" {
		t.Fatalf("ProbeProtocolFlag = %q, %v", got, err)
	}
	got, err = ProbeProtocolFlagCommand(context.Background(), "/abs/engram")
	if err != nil || got != string(out) {
		t.Fatalf("ProbeProtocolFlagCommand = %q, %v", got, err)
	}
	if len(calls) != 2 || calls[0].command != "engram" || calls[1].command != "/abs/engram" {
		t.Fatalf("calls = %+v", calls)
	}
	for _, c := range calls {
		if c.deadline <= 4*time.Second || c.deadline > 5*time.Second {
			t.Fatalf("deadline in %v, want about 5s", c.deadline)
		}
	}

	// A shorter caller deadline is kept.
	short, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := ProbeProtocolFlagCommand(short, "engram"); err != nil {
		t.Fatal(err)
	}
	if last := calls[len(calls)-1].deadline; last > time.Second {
		t.Fatalf("deadline in %v, want the caller's 1s", last)
	}

	fail = errors.New("exit status 2")
	out = []byte("partial")
	got, err = ProbeProtocolFlagCommand(context.Background(), "engram")
	if got != "" || err == nil || err.Error() != "probe engram setup --help: exit status 2" || !errors.Is(err, fail) {
		t.Fatalf("failed probe = %q, %v", got, err)
	}
}

func TestContractProbeAndVersionCommandLines(t *testing.T) {
	type invocation struct {
		name string
		args []string
	}
	var seen []invocation
	previous := execCommandContext
	execCommandContext = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		seen = append(seen, invocation{name, args})
		// A command that cannot start: nothing is executed.
		return exec.CommandContext(ctx, filepath.Join(t.TempDir(), "no-such-binary"))
	}
	t.Cleanup(func() { execCommandContext = previous })

	for _, command := range []string{"", "  ", "/abs/engram"} {
		if _, err := runProtocolProbeCommand(context.Background(), command); err == nil {
			t.Fatal("probe of a missing binary succeeded")
		}
		if _, err := runVersionCommand(context.Background(), command); err == nil {
			t.Fatal("version of a missing binary succeeded")
		}
	}
	want := []invocation{
		{"engram", []string{"setup", "--help"}}, {"engram", []string{"version"}},
		{"engram", []string{"setup", "--help"}}, {"engram", []string{"version"}},
		{"/abs/engram", []string{"setup", "--help"}}, {"/abs/engram", []string{"version"}},
	}
	if !reflect.DeepEqual(seen, want) {
		t.Fatalf("invocations = %+v", seen)
	}
}

// --- verify ---

func TestContractVerifyInstalled(t *testing.T) {
	t.Setenv("LSH_ENGRAM_BIN", "")
	previous := lookPath
	t.Cleanup(func() { lookPath = previous })

	var asked []string
	lookPath = func(name string) (string, error) {
		asked = append(asked, name)
		return "/somewhere/engram", nil
	}
	if err := VerifyInstalled(); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(asked, []string{"engram"}) {
		t.Fatalf("lookPath asked for %v", asked)
	}

	cause := errors.New("nope")
	lookPath = func(string) (string, error) { return "", cause }
	err := VerifyInstalled()
	if err == nil || err.Error() != "engram binary not found in PATH: nope" || !errors.Is(err, cause) {
		t.Fatalf("error = %v", err)
	}

	// A caller-supplied binary replaces the PATH lookup entirely.
	lookPath = func(string) (string, error) {
		t.Error("PATH consulted although LSH_ENGRAM_BIN is set")
		return "", cause
	}
	bin := filepath.Join(t.TempDir(), "engram")
	contractPut(t, bin, "x", 0o755)
	t.Setenv("LSH_ENGRAM_BIN", bin)
	if err := VerifyInstalled(); err != nil {
		t.Fatal(err)
	}
	contractPut(t, bin, "x", 0o644)
	if err := VerifyInstalled(); err == nil || err.Error() != "LSH_ENGRAM_BIN="+bin+": file is not executable" {
		t.Fatalf("error = %v", err)
	}
}

func TestContractVerifyVersion(t *testing.T) {
	t.Setenv("LSH_ENGRAM_BIN", "")
	var commands []string
	var out []byte
	var fail error
	previous := runVersionCommand
	runVersionCommand = func(ctx context.Context, command string) ([]byte, error) {
		if _, ok := ctx.Deadline(); !ok {
			t.Error("version context has no deadline")
		}
		commands = append(commands, command)
		return out, fail
	}
	t.Cleanup(func() { runVersionCommand = previous })

	out = []byte("  engram 1.18.0\n\n")
	got, err := VerifyVersion()
	if err != nil || got != "engram 1.18.0" {
		t.Fatalf("VerifyVersion = %q, %v", got, err)
	}
	got, err = VerifyVersionCommand("/abs/engram")
	if err != nil || got != "engram 1.18.0" {
		t.Fatalf("VerifyVersionCommand = %q, %v", got, err)
	}
	t.Setenv("LSH_ENGRAM_BIN", "/caller/../caller/engram")
	if _, err := VerifyVersion(); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(commands, []string{"engram", "/abs/engram", "/caller/engram"}) {
		t.Fatalf("commands = %v", commands)
	}

	out = []byte(" \n")
	if got, err := VerifyVersionCommand("engram"); got != "" || err == nil || err.Error() != "engram version returned empty output" {
		t.Fatalf("empty output = %q, %v", got, err)
	}
	fail = errors.New("exit status 1")
	out = []byte("engram 1.0.0")
	if got, err := VerifyVersionCommand("engram"); got != "" || err == nil || err.Error() != "engram version command failed: exit status 1" || !errors.Is(err, fail) {
		t.Fatalf("failure = %q, %v", got, err)
	}
}

func TestContractVersionTestHooks(t *testing.T) {
	t.Setenv("LSH_ENGRAM_BIN", "")
	original := reflect.ValueOf(runVersionCommand).Pointer()
	t.Run("pinned", func(t *testing.T) {
		SetVersionForTest(t, "engram 9.9.9\n")
		got, err := VerifyVersion()
		if err != nil || got != "engram 9.9.9" {
			t.Fatalf("VerifyVersion = %q, %v", got, err)
		}
	})
	t.Run("counted", func(t *testing.T) {
		count := CountVersionCallsForTest(t, "engram 2.0.0")
		if *count != 0 {
			t.Fatalf("count = %d before any call", *count)
		}
		for i := 0; i < 3; i++ {
			if got, err := VerifyVersionCommand("x"); err != nil || got != "engram 2.0.0" {
				t.Fatalf("VerifyVersionCommand = %q, %v", got, err)
			}
		}
		if *count != 3 {
			t.Fatalf("count = %d, want 3", *count)
		}
	})
	if reflect.ValueOf(runVersionCommand).Pointer() != original {
		t.Fatal("the version command was not restored after the subtests")
	}
}

func TestContractSetLookPathForTest(t *testing.T) {
	original := reflect.ValueOf(EngramLookPath).Pointer()
	t.Run("result", func(t *testing.T) {
		SetLookPathForTest(t, "/x/engram", "")
		got, err := EngramLookPath("anything")
		if got != "/x/engram" || err != nil {
			t.Fatalf("EngramLookPath = %q, %v", got, err)
		}
	})
	t.Run("error", func(t *testing.T) {
		SetLookPathForTest(t, "/ignored", "boom")
		got, err := EngramLookPath("engram")
		if got != "" || err == nil || err.Error() != "boom" {
			t.Fatalf("EngramLookPath = %q, %v", got, err)
		}
	})
	if reflect.ValueOf(EngramLookPath).Pointer() != original {
		t.Fatal("EngramLookPath was not restored")
	}
}

// --- protocol selection ---

func TestContractSlimGate(t *testing.T) {
	versions := map[string]bool{
		"1.4.0": true, "v1.4.0": true, "engram 1.4.0": true, "engram v1.4.1": true, "engram 1.18.0": true,
		"2.0.0": true, " 1.4.0\n": true, "engram  1.5.0": true, "1.10.0": true,
		"1.3.9": false, "0.99.99": false, "": false, "unknown": false, "1.4": false, "1.4.0-beta": false,
		"1.4.0-rc1": false, "foo 1.5.0 bar": false, "Engram 1.5.0": false, "engram 1.5.0 (abc)": false, "1.4.0.1": false,
	}
	for version, want := range versions {
		if got := IsVerifiedSlimAdapter(model.AgentClaudeCode, version); got != want {
			t.Errorf("IsVerifiedSlimAdapter(claude, %q) = %v, want %v", version, got, want)
		}
		if got := engramVersionMeetsFloor(version); got != want {
			t.Errorf("engramVersionMeetsFloor(%q) = %v, want %v", version, got, want)
		}
		if IsVerifiedSlimAdapter("cursor", version) || IsVerifiedSlimAdapter("", version) {
			t.Errorf("another agent is slim for %q", version)
		}
	}
}

func TestContractProtocolSections(t *testing.T) {
	asset := protocolAssetContent()
	for _, marker := range []string{"<!-- section:full -->", "<!-- /section:full -->", "<!-- section:slim -->", "<!-- /section:slim -->"} {
		if strings.Count(asset, marker) != 1 {
			t.Fatalf("asset holds %d of %q, want exactly one", strings.Count(asset, marker), marker)
		}
	}
	full, slim := protocolFull(), protocolSlim()
	if strings.TrimSpace(full) == "" || strings.TrimSpace(slim) == "" || full == slim {
		t.Fatal("the full and slim sections must be two different non-empty texts")
	}
	for name, text := range map[string]string{"full": full, "slim": slim} {
		if strings.Contains(text, "section:") {
			t.Fatalf("%s section still carries a section marker", name)
		}
		if !strings.Contains(asset, text) {
			t.Fatalf("%s section is not a verbatim slice of the asset", name)
		}
		if text != strings.TrimLeft(text, " \t\r\n") {
			t.Fatalf("%s section starts with whitespace", name)
		}
		if got := extractProtocolSection(asset, name); got != text {
			t.Fatalf("extractProtocolSection(%s) differs", name)
		}
	}
	if len(slim) >= len(full) {
		t.Fatal("the slim section must be shorter than the full one")
	}
	if got := protocolFor(model.AgentClaudeCode, InjectOptions{Version: "engram 1.4.0"}); got != slim {
		t.Fatal("Claude at the floor must get the slim section")
	}
	if got := protocolFor(model.AgentClaudeCode, InjectOptions{}); got != full {
		t.Fatal("Claude without a version must get the full section")
	}
	if got := protocolFor("cursor", InjectOptions{Version: "9.9.9"}); got != full {
		t.Fatal("other agents always get the full section")
	}
}

// --- inject: Claude user scope ---

func TestContractInjectClaudeUserScope(t *testing.T) {
	p := contractHome(t)
	adapter := claude.NewAdapter()

	result, err := Inject(p.home, adapter)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Changed || !reflect.DeepEqual(result.Files, []string{p.registry, p.rule}) {
		t.Fatalf("result = %+v", result)
	}
	if got := contractGet(t, p.registry); got != contractRegistry {
		t.Fatalf("registry = %q", got)
	}
	if contractModeOf(t, p.registry) != 0o600 {
		t.Fatalf("registry mode = %v", contractModeOf(t, p.registry))
	}
	rule := contractGet(t, p.rule)
	if !contractSameText(rule, protocolFull()) || !strings.HasSuffix(rule, "\n") {
		t.Fatal("rule file is not the full protocol section with a final newline")
	}
	if contractModeOf(t, p.rule) != 0o644 {
		t.Fatalf("rule mode = %v", contractModeOf(t, p.rule))
	}
	contractMissing(t, p.prompt)
	contractMissing(t, filepath.Join(p.home, ".claude", "mcp"))

	again, err := InjectWithOptions(p.home, adapter, InjectOptions{})
	if err != nil || again.Changed || !reflect.DeepEqual(again.Files, []string{p.registry, p.rule}) {
		t.Fatalf("second result = %+v, %v", again, err)
	}
}

func TestContractInjectClaudeSlimAndFullByVersion(t *testing.T) {
	p := contractHome(t)
	adapter := claude.NewAdapter()
	if _, err := InjectWithOptions(p.home, adapter, InjectOptions{Version: "engram 1.4.0"}); err != nil {
		t.Fatal(err)
	}
	if !contractSameText(contractGet(t, p.rule), protocolSlim()) {
		t.Fatal("rule is not the slim section at the version floor")
	}
	result, err := InjectWithOptions(p.home, adapter, InjectOptions{Version: "engram 1.3.9"})
	if err != nil || !result.Changed {
		t.Fatalf("result = %+v, %v", result, err)
	}
	if !contractSameText(contractGet(t, p.rule), protocolFull()) {
		t.Fatal("rule is not the full section below the floor")
	}
}

func TestContractInjectClaudeMergesRegistryAndRetiresPromptBlock(t *testing.T) {
	p := contractHome(t)
	contractPut(t, p.registry, `{"oauthAccount":{"emailAddress":"a@b.c"},"numStartups":12345678901234567890,"mcpServers":{"mine":{"command":"x"},"engram":{"command":"/custom/bin/engram","args":["old"],"env":{"K":"V"}}}}`, 0o644)
	contractPut(t, p.prompt, "mine\n\n<!-- lsh:engram-protocol -->\nold\n<!-- /lsh:engram-protocol -->\n\n<!-- lsh:persona -->\nkeep\n<!-- /lsh:persona -->\n", 0o600)

	result, err := Inject(p.home, claude.NewAdapter())
	if err != nil {
		t.Fatal(err)
	}
	if !result.Changed || !reflect.DeepEqual(result.Files, []string{p.registry, p.rule, p.prompt}) {
		t.Fatalf("result = %+v", result)
	}
	want := `{
  "mcpServers": {
    "engram": {
      "args": [
        "mcp",
        "--tools=agent"
      ],
      "command": "/custom/bin/engram",
      "env": {
        "K": "V"
      }
    },
    "mine": {
      "command": "x"
    }
  },
  "numStartups": 12345678901234567890,
  "oauthAccount": {
    "emailAddress": "a@b.c"
  }
}
`
	if got := contractGet(t, p.registry); got != want {
		t.Fatalf("registry =\n%s\nwant\n%s", got, want)
	}
	if contractModeOf(t, p.registry) != 0o600 {
		t.Fatalf("registry mode = %v, want it tightened to 0600", contractModeOf(t, p.registry))
	}
	if got := contractGet(t, p.prompt); got != "mine\n\n<!-- lsh:persona -->\nkeep\n<!-- /lsh:persona -->\n" {
		t.Fatalf("prompt = %q", got)
	}
	if contractModeOf(t, p.prompt) != 0o600 {
		t.Fatalf("prompt mode = %v", contractModeOf(t, p.prompt))
	}

	again, err := Inject(p.home, claude.NewAdapter())
	if err != nil || again.Changed || !reflect.DeepEqual(again.Files, []string{p.registry, p.rule}) {
		t.Fatalf("second result = %+v, %v", again, err)
	}
}

func TestContractInjectClaudeCommandResolution(t *testing.T) {
	cases := []struct {
		name     string
		existing string // registry content, "" for none
		lookPath string // "" means not found
		envBin   string
		want     string
	}{
		{"nothing known", "", "", "", "engram"},
		{"homebrew arm path", "", "/opt/homebrew/bin/engram", "", "/opt/homebrew/bin/engram"},
		{"homebrew intel path", "", "/usr/local/bin/engram", "", "/usr/local/bin/engram"},
		{"other PATH location", "", "/home/u/go/bin/engram", "", "engram"},
		{"caller binary", "", "/opt/homebrew/bin/engram", "/caller/engram", "/caller/engram"},
		{"relative caller binary is ignored", "", "", "bin/engram", "engram"},
		{"existing absolute command", `{"mcpServers":{"engram":{"command":"/custom/engram"}}}`, "/opt/homebrew/bin/engram", "", "/custom/engram"},
		// Pinned as-is: an existing command wins over LSH_ENGRAM_BIN, and any
		// existing command is kept whatever it names.
		{"existing command beats caller binary", `{"mcpServers":{"engram":{"command":"/custom/engram"}}}`, "", "/caller/engram", "/custom/engram"},
		{"existing foreign command", `{"mcpServers":{"engram":{"command":"node"}}}`, "", "", "node"},
		{"existing command array", `{"mcpServers":{"engram":{"command":["/arr/engram","mcp"]}}}`, "", "", "/arr/engram"},
		{"existing empty command", `{"mcpServers":{"engram":{"command":""}}}`, "/usr/local/bin/engram", "", "/usr/local/bin/engram"},
		{"cellar path with stable link", `{"mcpServers":{"engram":{"command":"/opt/homebrew/Cellar/engram/1.2.3/bin/engram"}}}`, "/opt/homebrew/bin/engram", "", "/opt/homebrew/bin/engram"},
		{"cellar path without stable link", `{"mcpServers":{"engram":{"command":"/opt/homebrew/Cellar/engram/1.2.3/bin/engram"}}}`, "/elsewhere/engram", "", "engram"},
		{"cellar path with caller binary", `{"mcpServers":{"engram":{"command":"/usr/local/Cellar/engram/1.2.3/bin/engram"}}}`, "", "/caller/engram", "/caller/engram"},
		{"commented registry", "// c\n{\"mcpServers\":{\"engram\":{\"command\":\"/custom/engram\",},},}\n", "", "", "/custom/engram"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := contractHome(t)
			if tc.lookPath != "" {
				SetLookPathForTest(t, tc.lookPath, "")
			}
			t.Setenv("LSH_ENGRAM_BIN", tc.envBin)
			if tc.existing != "" {
				contractPut(t, p.registry, tc.existing, 0o600)
			}
			if _, err := Inject(p.home, claude.NewAdapter()); err != nil {
				t.Fatal(err)
			}
			want := strings.Replace(contractRegistry, `"command": "engram"`, `"command": "`+tc.want+`"`, 1)
			if got := contractGet(t, p.registry); got != want {
				t.Fatalf("registry = %q\nwant %q", got, want)
			}
		})
	}
}

func TestContractInjectClaudePluginSuppressesRegistry(t *testing.T) {
	p := contractHome(t)
	contractPut(t, p.settings, `{"enabledPlugins":{"engram@engram":true}}`, 0o644)
	result, err := Inject(p.home, claude.NewAdapter())
	if err != nil {
		t.Fatal(err)
	}
	if !result.Changed || !reflect.DeepEqual(result.Files, []string{p.rule}) {
		t.Fatalf("result = %+v", result)
	}
	contractMissing(t, p.registry)

	// An existing direct entry is left exactly as it is.
	existing := `{"mcpServers":{"engram":{"command":"/custom/engram","args":["old"]}}}`
	contractPut(t, p.registry, existing, 0o644)
	again, err := Inject(p.home, claude.NewAdapter())
	if err != nil || again.Changed || !reflect.DeepEqual(again.Files, []string{p.rule}) {
		t.Fatalf("second result = %+v, %v", again, err)
	}
	if contractGet(t, p.registry) != existing || contractModeOf(t, p.registry) != 0o644 {
		t.Fatal("registry touched while the plugin is enabled")
	}
}

func TestContractClaudeEngramConfigured(t *testing.T) {
	cases := []struct {
		name, registry, settings string
		want                     bool
	}{
		{"nothing", "", "", false},
		{"registry entry", `{"mcpServers":{"engram":{}}}`, "", true},
		{"registry entry of any shape", `{"mcpServers":{"engram":null}}`, "", true},
		{"other server only", `{"mcpServers":{"other":{}}}`, "", false},
		{"commented registry is not read", "// c\n{\"mcpServers\":{\"engram\":{}}}", "", false},
		{"plugin enabled", "", `{"enabledPlugins":{"engram@engram":true}}`, true},
		{"plugin disabled", "", `{"enabledPlugins":{"engram@engram":false}}`, false},
		{"other plugin", "", `{"enabledPlugins":{"other@engram":true}}`, false},
		{"commented settings are not read", "", "// c\n{\"enabledPlugins\":{\"engram@engram\":true}}", false},
		{"plugin value of another type", "", `{"enabledPlugins":{"engram@engram":"yes"}}`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := contractHome(t)
			if tc.registry != "" {
				contractPut(t, p.registry, tc.registry, 0o600)
			}
			if tc.settings != "" {
				contractPut(t, p.settings, tc.settings, 0o644)
			}
			if got := ClaudeEngramConfigured(p.home); got != tc.want {
				t.Fatalf("ClaudeEngramConfigured = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestContractDeliverClaudeEngramRule(t *testing.T) {
	p := contractHome(t)

	changed, files, err := deliverClaudeEngramRule(p.home, "text")
	if changed || files != nil || err != nil {
		t.Fatalf("unconfigured, no rule = %v, %v, %v", changed, files, err)
	}
	contractMissing(t, p.rule)

	contractPut(t, p.rule, "left over", 0o644)
	changed, files, err = deliverClaudeEngramRule(p.home, "text")
	if !changed || !reflect.DeepEqual(files, []string{p.rule}) || err != nil {
		t.Fatalf("unconfigured, stale rule = %v, %v, %v", changed, files, err)
	}
	contractMissing(t, p.rule)
	contractMissing(t, filepath.Dir(p.rule))

	contractPut(t, p.registry, `{"mcpServers":{"engram":{"command":"engram"}}}`, 0o600)
	changed, files, err = deliverClaudeEngramRule(p.home, "text")
	if !changed || !reflect.DeepEqual(files, []string{p.rule}) || err != nil {
		t.Fatalf("configured = %v, %v, %v", changed, files, err)
	}
	if contractGet(t, p.rule) != "text\n" {
		t.Fatalf("rule = %q", contractGet(t, p.rule))
	}
	changed, files, err = deliverClaudeEngramRule(p.home, "text")
	if changed || !reflect.DeepEqual(files, []string{p.rule}) || err != nil {
		t.Fatalf("configured, same text = %v, %v, %v", changed, files, err)
	}
}

func TestContractInjectClaudeRegistryErrors(t *testing.T) {
	t.Run("unparseable registry is refused", func(t *testing.T) {
		p := contractHome(t)
		contractPut(t, p.registry, "{not json", 0o644)
		result, err := Inject(p.home, claude.NewAdapter())
		if err == nil || !strings.HasPrefix(err.Error(), `refusing to modify "`+p.registry+`": `) {
			t.Fatalf("error = %v", err)
		}
		if result.Changed || len(result.Files) != 0 {
			t.Fatalf("result = %+v", result)
		}
		if contractGet(t, p.registry) != "{not json" || contractModeOf(t, p.registry) != 0o644 {
			t.Fatal("registry touched")
		}
		contractMissing(t, p.rule)
	})
	t.Run("prompt read failure comes after the rule", func(t *testing.T) {
		p := contractHome(t)
		if err := os.MkdirAll(p.prompt, 0o755); err != nil {
			t.Fatal(err)
		}
		result, err := Inject(p.home, claude.NewAdapter())
		if err == nil || !strings.HasPrefix(err.Error(), `read file "`+p.prompt+`": `) {
			t.Fatalf("error = %v", err)
		}
		if !reflect.DeepEqual(result, InjectionResult{}) {
			t.Fatalf("result = %+v, want zero", result)
		}
		// Pinned as-is: nothing written earlier in the call is undone.
		if contractGet(t, p.registry) != contractRegistry {
			t.Fatal("registry not written")
		}
		if _, err := os.Stat(p.rule); err != nil {
			t.Fatal(err)
		}
	})
}

func TestContractInjectAdapterGates(t *testing.T) {
	t.Run("no MCP support", func(t *testing.T) {
		p := contractHome(t)
		result, err := Inject(p.home, contractStubAdapter{Adapter: claude.NewAdapter(), noMCP: true})
		if err != nil || !reflect.DeepEqual(result, InjectionResult{}) {
			t.Fatalf("result = %+v, %v", result, err)
		}
		entries, _ := os.ReadDir(p.home)
		if len(entries) != 0 {
			t.Fatalf("home has %d entries", len(entries))
		}
	})
	t.Run("claude without a system prompt", func(t *testing.T) {
		p := contractHome(t)
		result, err := Inject(p.home, contractStubAdapter{Adapter: claude.NewAdapter(), noPrompt: true})
		if err != nil || !result.Changed || !reflect.DeepEqual(result.Files, []string{p.registry}) {
			t.Fatalf("result = %+v, %v", result, err)
		}
		contractMissing(t, p.rule)
		contractMissing(t, p.prompt)
	})
	for name, adapter := range map[string]contractStubAdapter{
		"another agent at user scope":   {Adapter: claude.NewAdapter(), agent: "other-agent"},
		"another prompt strategy":       {Adapter: claude.NewAdapter(), agent: "other-agent", otherStrateg: true},
		"another agent without prompts": {Adapter: claude.NewAdapter(), agent: "other-agent", noPrompt: true},
	} {
		t.Run(name, func(t *testing.T) {
			p := contractHome(t)
			server := filepath.Join(p.home, ".claude", "mcp", "engram.json")
			result, err := InjectWithOptions(p.home, adapter, InjectOptions{Version: "engram 9.9.9"})
			if err != nil {
				t.Fatal(err)
			}
			wantFiles := []string{server, p.prompt}
			if adapter.noPrompt {
				wantFiles = []string{server}
			}
			if !result.Changed || !reflect.DeepEqual(result.Files, wantFiles) {
				t.Fatalf("result = %+v", result)
			}
			if contractGet(t, server) != contractServerFile {
				t.Fatalf("server file = %q", contractGet(t, server))
			}
			contractMissing(t, p.registry)
			contractMissing(t, p.rule)
			if adapter.noPrompt {
				contractMissing(t, p.prompt)
				return
			}
			// Other agents always get the full section, as a marker block.
			want := "<!-- lsh:engram-protocol -->\n" + strings.TrimSuffix(protocolFull(), "\n") + "\n<!-- /lsh:engram-protocol -->\n"
			if got := contractGet(t, p.prompt); got != want {
				t.Fatal("prompt is not exactly the engram-protocol block with the full section")
			}
		})
	}
}

// --- inject: workspace scope ---

func TestContractInjectWorkspace(t *testing.T) {
	p := contractHome(t)
	workspace := t.TempDir()
	server := filepath.Join(workspace, ".claude", "mcp", "engram.json")
	prompt := filepath.Join(workspace, ".claude", "CLAUDE.md")
	contractPut(t, prompt, "# Project\n", 0o644)

	result, err := InjectWorkspaceWithOptions(workspace, claude.NewAdapter(), InjectOptions{Version: "engram 1.18.0"})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Changed || !reflect.DeepEqual(result.Files, []string{server, prompt}) {
		t.Fatalf("result = %+v", result)
	}
	if got := contractGet(t, server); got != contractServerFile {
		t.Fatalf("server file = %q", got)
	}
	if contractModeOf(t, server) != 0o644 {
		t.Fatalf("server file mode = %v", contractModeOf(t, server))
	}
	want := "# Project\n\n<!-- lsh:engram-protocol -->\n" + strings.TrimSuffix(protocolSlim(), "\n") + "\n<!-- /lsh:engram-protocol -->\n"
	if got := contractGet(t, prompt); got != want {
		t.Fatalf("prompt = %q", got)
	}
	// Workspace scope never touches the user registry or the rule file.
	contractMissing(t, p.registry)
	contractMissing(t, p.rule)
	contractMissing(t, filepath.Join(workspace, ".claude", "rules"))
	contractMissing(t, filepath.Join(workspace, ".claude.json"))

	again, err := InjectWorkspaceWithOptions(workspace, claude.NewAdapter(), InjectOptions{Version: "engram 1.18.0"})
	if err != nil || again.Changed || !reflect.DeepEqual(again.Files, []string{server, prompt}) {
		t.Fatalf("second result = %+v, %v", again, err)
	}

	// A different version swaps the block body in place.
	swapped, err := InjectWorkspaceWithOptions(workspace, claude.NewAdapter(), InjectOptions{})
	if err != nil || !swapped.Changed {
		t.Fatalf("swap result = %+v, %v", swapped, err)
	}
	want = "# Project\n\n<!-- lsh:engram-protocol -->\n" + strings.TrimSuffix(protocolFull(), "\n") + "\n<!-- /lsh:engram-protocol -->\n"
	if got := contractGet(t, prompt); got != want {
		t.Fatal("block body not replaced by the full section")
	}
}

func TestContractInjectWorkspaceServerFileResolution(t *testing.T) {
	cases := []struct {
		name, existing, lookPath, want string
	}{
		{"absolute engram path kept, rest dropped", `{"command":"/abs/bin/engram","args":["x"],"env":{"K":"V"}}`, "", "/abs/bin/engram"},
		{"command array", `{"command":["/arr/engram","serve"]}`, "", "/arr/engram"},
		{"foreign command replaced", `{"command":"node","args":["server.js"]}`, "", "engram"},
		{"foreign command replaced by stable path", `{"command":"node"}`, "/usr/local/bin/engram", "/usr/local/bin/engram"},
		{"malformed file replaced", `{broken`, "", "engram"},
		{"cellar path replaced", `{"command":"/opt/homebrew/Cellar/engram/1.0.0/bin/engram"}`, "/opt/homebrew/bin/engram", "/opt/homebrew/bin/engram"},
		{"cellar path without stable link", `{"command":"/opt/homebrew/Cellar/engram/1.0.0/bin/engram"}`, "", "engram"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			contractHome(t)
			if tc.lookPath != "" {
				SetLookPathForTest(t, tc.lookPath, "")
			}
			workspace := t.TempDir()
			server := filepath.Join(workspace, ".claude", "mcp", "engram.json")
			contractPut(t, server, tc.existing, 0o600)
			if _, err := InjectWorkspaceWithOptions(workspace, claude.NewAdapter(), InjectOptions{}); err != nil {
				t.Fatal(err)
			}
			want := strings.Replace(contractServerFile, `"command": "engram"`, `"command": "`+tc.want+`"`, 1)
			if got := contractGet(t, server); got != want {
				t.Fatalf("server file = %q\nwant %q", got, want)
			}
			if contractModeOf(t, server) != 0o600 {
				t.Fatalf("mode = %v, want the existing 0600", contractModeOf(t, server))
			}
		})
	}
}

func TestContractInjectWorkspacePromptReadError(t *testing.T) {
	contractHome(t)
	workspace := t.TempDir()
	prompt := filepath.Join(workspace, ".claude", "CLAUDE.md")
	if err := os.MkdirAll(prompt, 0o755); err != nil {
		t.Fatal(err)
	}
	result, err := InjectWorkspaceWithOptions(workspace, claude.NewAdapter(), InjectOptions{})
	if err == nil || !strings.HasPrefix(err.Error(), `read file "`+prompt+`": `) {
		t.Fatalf("error = %v", err)
	}
	if !reflect.DeepEqual(result, InjectionResult{}) {
		t.Fatalf("result = %+v", result)
	}
}

// --- stdio probe ---

func TestContractStdioProbeDeadline(t *testing.T) {
	if got := StdioProbeDeadline(0); got != 15*time.Second {
		t.Fatalf("default deadline = %v", got)
	}
	if got := StdioProbeDeadline(-time.Second); got != 15*time.Second {
		t.Fatalf("negative deadline = %v", got)
	}
	for _, d := range []time.Duration{time.Nanosecond, 2 * time.Second, time.Hour} {
		if got := StdioProbeDeadline(d); got != d {
			t.Fatalf("StdioProbeDeadline(%v) = %v", d, got)
		}
	}
	if stdioProbeDeadline(0) != stdioProbeTimeout {
		t.Fatal("the unexported helper must agree with the default")
	}
}

func TestContractProbeStdioMapping(t *testing.T) {
	if ErrNotInstalled.Error() != "engram binary not found on PATH" {
		t.Fatalf("ErrNotInstalled = %q", ErrNotInstalled)
	}
	type call struct {
		timeout time.Duration
		name    string
		args    []string
	}
	var calls []call
	var answer error
	previous := stdioHandshakeFn
	stdioHandshakeFn = func(_ context.Context, timeout time.Duration, name string, args ...string) error {
		calls = append(calls, call{timeout, name, args})
		return answer
	}
	t.Cleanup(func() { stdioHandshakeFn = previous })

	if err := ProbeStdio(context.Background(), 0, "engram", "mcp", "--tools=agent"); err != nil {
		t.Fatal(err)
	}
	if err := ProbeStdio(context.Background(), 3*time.Second, "/abs/engram"); err != nil {
		t.Fatal(err)
	}
	want := []call{{15 * time.Second, "engram", []string{"mcp", "--tools=agent"}}, {3 * time.Second, "/abs/engram", nil}}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("calls = %+v", calls)
	}

	notFound := fmt.Errorf("start engram: %w", exec.ErrNotFound)
	answer = notFound
	if err := ProbeStdio(context.Background(), 0, "engram"); err != ErrNotInstalled {
		t.Fatalf("bare engram = %v, want ErrNotInstalled", err)
	}
	for _, command := range []string{"/abs/engram", "./engram", "engram2", "Engram", "bin/engram", `C:\engram`} {
		if err := ProbeStdio(context.Background(), 0, command); err != notFound {
			t.Fatalf("%q = %v, want the handshake error unchanged", command, err)
		}
	}
	other := errors.New("handshake failed")
	answer = other
	if err := ProbeStdio(context.Background(), 0, "engram"); err != other {
		t.Fatalf("other failure = %v", err)
	}
}

// TestContractHelperProcess is not a test: it is the fake MCP server the
// handshake tests start by re-running this test binary.
func TestContractHelperProcess(t *testing.T) {
	mode := os.Getenv(contractHelperEnv)
	if mode == "" {
		return
	}
	reader := bufio.NewReader(os.Stdin)
	switch mode {
	case "silent":
		os.Exit(0)
	case "hang":
		time.Sleep(time.Minute)
		os.Exit(0)
	case "echo-request":
		line, _ := reader.ReadString('\n')
		_ = os.WriteFile(os.Getenv(contractResponseEnv), []byte(line), 0o600)
		fmt.Fprintln(os.Stdout, contractGoodFrame)
	default:
		_, _ = reader.ReadString('\n')
		_, _ = os.Stdout.WriteString(os.Getenv(contractResponseEnv) + "\n")
	}
	// Stay alive until the probe closes stdin or kills the process group.
	_, _ = reader.ReadString('\n')
	time.Sleep(time.Minute)
	os.Exit(0)
}

func contractHelper(t *testing.T, mode, response string) *[][]string {
	t.Helper()
	started := [][]string{}
	var mu sync.Mutex
	previous := execCommandContext
	execCommandContext = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		mu.Lock()
		started = append(started, append([]string{name}, args...))
		mu.Unlock()
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestContractHelperProcess$")
		cmd.Env = append(os.Environ(), contractHelperEnv+"="+mode, contractResponseEnv+"="+response)
		return cmd
	}
	t.Cleanup(func() { execCommandContext = previous })
	return &started
}

func TestContractStdioHandshakeSuccess(t *testing.T) {
	record := filepath.Join(t.TempDir(), "request.json")
	started := contractHelper(t, "echo-request", record)
	if err := ProbeStdio(context.Background(), 20*time.Second, "/configured/engram", "mcp", "--tools=agent"); err != nil {
		t.Fatalf("ProbeStdio = %v", err)
	}
	if !reflect.DeepEqual(*started, [][]string{{"/configured/engram", "mcp", "--tools=agent"}}) {
		t.Fatalf("started = %v, want the configured command verbatim", *started)
	}
	want := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"lsh-doctor","version":"0"}}}` + "\n"
	if got := contractGet(t, record); got != want {
		t.Fatalf("request = %q", got)
	}
}

func TestContractStdioHandshakeRejections(t *testing.T) {
	result := func(body string) string { return `{"jsonrpc":"2.0","id":1,"result":` + body + `}` }
	cases := []struct {
		name, response, want string
		prefix               bool
	}{
		{"wrong jsonrpc", `{"jsonrpc":"1.0","id":1,"result":{}}`, `invalid MCP stdout: jsonrpc must be "2.0"`, false},
		{"wrong id", `{"jsonrpc":"2.0","id":2,"result":{}}`, "invalid MCP stdout: unexpected response id", false},
		{"string id", `{"jsonrpc":"2.0","id":"1","result":{}}`, "invalid MCP stdout: unexpected response id", false},
		{"has method", `{"jsonrpc":"2.0","id":1,"method":"x","result":{}}`, "invalid MCP stdout: initialize response must not include method", false},
		{"error object", `{"jsonrpc":"2.0","id":1,"error":{"code":-1,"message":"no"}}`, `engram mcp initialize returned error: {"code":-1,"message":"no"}`, false},
		{"null error", `{"jsonrpc":"2.0","id":1,"error":null,"result":{}}`, "invalid MCP stdout: error must be absent or a JSON-RPC error object", false},
		{"no result", `{"jsonrpc":"2.0","id":1}`, "engram mcp initialize returned invalid result: result is required", false},
		{"result array", result(`[]`), "engram mcp initialize returned invalid result: result must be an object", false},
		{"result null", result(`null`), "engram mcp initialize returned invalid result: result must be an object", false},
		{"no protocol version", result(`{"capabilities":{},"serverInfo":{"name":"e","version":"1"}}`), "engram mcp initialize returned invalid result: protocolVersion must be a non-empty string", false},
		{"blank protocol version", result(`{"protocolVersion":" ","capabilities":{},"serverInfo":{"name":"e","version":"1"}}`), "engram mcp initialize returned invalid result: protocolVersion must be a non-empty string", false},
		{"capabilities array", result(`{"protocolVersion":"1","capabilities":[],"serverInfo":{"name":"e","version":"1"}}`), "engram mcp initialize returned invalid result: capabilities must be an object", false},
		{"no server info", result(`{"protocolVersion":"1","capabilities":{}}`), "engram mcp initialize returned invalid result: serverInfo is required", false},
		{"server info string", result(`{"protocolVersion":"1","capabilities":{},"serverInfo":"e"}`), "engram mcp initialize returned invalid result: serverInfo must be an object", false},
		{"server info without version", result(`{"protocolVersion":"1","capabilities":{},"serverInfo":{"name":"e"}}`), "engram mcp initialize returned invalid result: serverInfo.name and serverInfo.version must be non-empty strings", false},
		{"not JSON", `engram: starting`, "invalid MCP stdout: malformed JSON-RPC frame: ", true},
		{"blank frame", `   `, "invalid MCP stdout: empty frame", false},
		{"second frame", contractGoodFrame + "\n" + contractGoodFrame, "engram mcp wrote an unexpected stdout frame after initialize response", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			contractHelper(t, "answer", tc.response)
			err := ProbeStdio(context.Background(), 20*time.Second, "engram")
			if err == nil {
				t.Fatal("handshake succeeded")
			}
			if tc.prefix {
				if !strings.HasPrefix(err.Error(), tc.want) {
					t.Fatalf("error = %q, want prefix %q", err, tc.want)
				}
				return
			}
			if err.Error() != tc.want {
				t.Fatalf("error = %q, want %q", err, tc.want)
			}
		})
	}
}

func TestContractStdioHandshakeProcessFailures(t *testing.T) {
	t.Run("exits without answering", func(t *testing.T) {
		contractHelper(t, "silent", "")
		err := ProbeStdio(context.Background(), 20*time.Second, "engram")
		if err == nil || !strings.HasPrefix(err.Error(), "engram mcp exited without answering initialize") {
			t.Fatalf("error = %v", err)
		}
	})
	t.Run("deadline", func(t *testing.T) {
		contractHelper(t, "hang", "")
		start := time.Now()
		err := ProbeStdio(context.Background(), 300*time.Millisecond, "engram")
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("error = %v, want the deadline", err)
		}
		if elapsed := time.Since(start); elapsed > 10*time.Second {
			t.Fatalf("probe took %v", elapsed)
		}
	})
	t.Run("caller cancellation cause", func(t *testing.T) {
		contractHelper(t, "hang", "")
		cause := errors.New("doctor interrupted")
		ctx, cancel := context.WithCancelCause(context.Background())
		go func() {
			time.Sleep(200 * time.Millisecond)
			cancel(cause)
		}()
		err := ProbeStdio(ctx, 20*time.Second, "engram")
		if !errors.Is(err, cause) {
			t.Fatalf("error = %v, want the caller's cause", err)
		}
	})
	t.Run("configured path does not exist", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "engram")
		err := ProbeStdio(context.Background(), time.Second, missing)
		if err == nil || !strings.HasPrefix(err.Error(), "start "+missing+": ") || errors.Is(err, ErrNotInstalled) {
			t.Fatalf("error = %v", err)
		}
	})
	t.Run("bare engram missing from PATH", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		if err := ProbeStdio(context.Background(), time.Second, "engram"); err != ErrNotInstalled {
			t.Fatalf("error = %v, want ErrNotInstalled", err)
		}
	})
}

func TestContractReadPersistedStdioCommands(t *testing.T) {
	cases := []struct {
		name, registry string
		want           []StdioCommand
		wantErr        string
	}{
		{"no file", "", []StdioCommand{}, ""},
		{"no engram entry", `{"mcpServers":{"other":{"command":"x"}}}`, []StdioCommand{}, ""},
		{"command and args", `{"mcpServers":{"engram":{"command":"engram","args":["mcp","--tools=agent"]}}}`, []StdioCommand{{Command: "engram", Args: []string{"mcp", "--tools=agent"}}}, ""},
		{"command only", `{"mcpServers":{"engram":{"command":"/abs/engram"}}}`, []StdioCommand{{Command: "/abs/engram"}}, ""},
		{"command array", `{"mcpServers":{"engram":{"command":["/abs/engram","mcp"]}}}`, []StdioCommand{{Command: "/abs/engram", Args: []string{"mcp"}}}, ""},
		{"single element array", `{"mcpServers":{"engram":{"command":["engram"]}}}`, []StdioCommand{{Command: "engram", Args: []string{}}}, ""},
		{"numeric timeout is seconds", `{"mcpServers":{"engram":{"command":"engram","timeout":30}}}`, []StdioCommand{{Command: "engram", Timeout: 30 * time.Second}}, ""},
		{"fractional timeout", `{"mcpServers":{"engram":{"command":"engram","timeout":1.5}}}`, []StdioCommand{{Command: "engram", Timeout: 1500 * time.Millisecond}}, ""},
		{"duration string timeout", `{"mcpServers":{"engram":{"command":"engram","timeout":" 2m "}}}`, []StdioCommand{{Command: "engram", Timeout: 2 * time.Minute}}, ""},
		{"unusable timeouts fall back to zero", `{"mcpServers":{"engram":{"command":"engram","timeout":"soon"}}}`, []StdioCommand{{Command: "engram"}}, ""},
		{"negative timeout", `{"mcpServers":{"engram":{"command":"engram","timeout":-5}}}`, []StdioCommand{{Command: "engram"}}, ""},
		{"timeout of another type", `{"mcpServers":{"engram":{"command":"engram","timeout":true}}}`, []StdioCommand{{Command: "engram"}}, ""},
		{"commented registry", "// c\n{\"mcpServers\":{\"engram\":{\"command\":\"engram\",},},}", []StdioCommand{{Command: "engram"}}, ""},
		// Pinned as-is: a top-level "command" member makes the whole document the server entry.
		{"top-level command", `{"command":"direct","args":["a"],"mcpServers":{"engram":{"command":"engram"}}}`, []StdioCommand{{Command: "direct", Args: []string{"a"}}}, ""},
		{"entry not an object", `{"mcpServers":{"engram":"engram"}}`, []StdioCommand{}, ""},
		{"missing command", `{"mcpServers":{"engram":{"args":["mcp"]}}}`, nil, "command is required"},
		{"blank command", `{"mcpServers":{"engram":{"command":"  "}}}`, nil, "command must be a non-empty string"},
		{"numeric command", `{"mcpServers":{"engram":{"command":7}}}`, nil, "command must be a non-empty string or string array"},
		{"empty command array", `{"mcpServers":{"engram":{"command":[]}}}`, nil, "command must be a non-empty string or string array"},
		{"mixed command array", `{"mcpServers":{"engram":{"command":["engram",1]}}}`, nil, "command must be a non-empty string or string array"},
		{"array plus args", `{"mcpServers":{"engram":{"command":["engram"],"args":[]}}}`, nil, "command array must not also define args"},
		{"args not strings", `{"mcpServers":{"engram":{"command":"engram","args":["a",2]}}}`, nil, "args: must be a string array"},
		{"args not an array", `{"mcpServers":{"engram":{"command":"engram","args":"mcp"}}}`, nil, "args: must be a string array"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := contractHome(t)
			if tc.registry != "" {
				contractPut(t, p.registry, tc.registry, 0o600)
			}
			got, err := ReadPersistedStdioCommands(p.home, []string{"claude-code"})
			if tc.wantErr != "" {
				want := `parse persisted engram MCP configuration "` + p.registry + `": ` + tc.wantErr
				if err == nil || err.Error() != want || got != nil {
					t.Fatalf("result = %v, %v; want error %q", got, err, want)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			want := make([]StdioCommand, len(tc.want))
			for i, command := range tc.want {
				command.Source = p.registry
				want[i] = command
			}
			if got == nil || len(got) != len(want) {
				t.Fatalf("commands = %#v, want %#v", got, want)
			}
			for i := range want {
				if got[i].Command != want[i].Command || got[i].Source != want[i].Source || got[i].Timeout != want[i].Timeout ||
					len(got[i].Args) != len(want[i].Args) || (len(want[i].Args) > 0 && !reflect.DeepEqual(got[i].Args, want[i].Args)) {
					t.Fatalf("command %d = %#v, want %#v", i, got[i], want[i])
				}
			}
		})
	}
}

func TestContractReadPersistedStdioCommandsAgentsAndErrors(t *testing.T) {
	p := contractHome(t)
	contractPut(t, p.registry, `{"mcpServers":{"engram":{"command":"engram"}}}`, 0o600)
	// The workspace-style server file is not consulted for Claude Code.
	contractPut(t, filepath.Join(p.home, ".claude", "mcp", "engram.json"), `{"command":"/other/engram"}`, 0o600)

	got, err := ReadPersistedStdioCommands(p.home, []string{"unknown-agent", "claude-code", "claude-code", ""})
	if err != nil || len(got) != 1 || got[0].Command != "engram" || got[0].Source != p.registry {
		t.Fatalf("commands = %#v, %v", got, err)
	}
	for _, ids := range [][]string{nil, {}, {"cursor"}} {
		got, err := ReadPersistedStdioCommands(p.home, ids)
		if err != nil || got == nil || len(got) != 0 {
			t.Fatalf("ids %v: commands = %#v, %v", ids, got, err)
		}
	}

	contractPut(t, p.registry, `{broken`, 0o600)
	got, err = ReadPersistedStdioCommands(p.home, []string{"claude-code"})
	if got != nil || err == nil || !strings.HasPrefix(err.Error(), `parse persisted engram MCP configuration "`+p.registry+`": `) {
		t.Fatalf("malformed = %#v, %v", got, err)
	}
	if err := os.Remove(p.registry); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(p.registry, 0o755); err != nil {
		t.Fatal(err)
	}
	got, err = ReadPersistedStdioCommands(p.home, []string{"claude-code"})
	if got != nil || err == nil || !strings.HasPrefix(err.Error(), `read persisted engram MCP configuration "`+p.registry+`": `) {
		t.Fatalf("unreadable = %#v, %v", got, err)
	}
}

// --- download ---

type contractRelease struct {
	t        *testing.T
	mu       sync.Mutex
	requests []string
	auth     []string
	accept   []string
	routes   map[string]func(w http.ResponseWriter, r *http.Request)
	server   *httptest.Server
	install  string
}

func contractArchive(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, name := range []string{"README.md", "LICENSE", "bin/engram", "engram", "other"} {
		content, ok := entries[name]
		if !ok {
			continue
		}
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(content)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func contractDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func contractNewRelease(t *testing.T) *contractRelease {
	t.Helper()
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv("GH_TOKEN", "")
	t.Setenv("LSH_ENGRAM_BIN", "")
	r := &contractRelease{t: t, routes: map[string]func(http.ResponseWriter, *http.Request){}, install: filepath.Join(t.TempDir(), "bin")}
	r.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		key := req.URL.Path
		if req.URL.RawQuery != "" {
			key += "?" + req.URL.RawQuery
		}
		r.mu.Lock()
		r.requests = append(r.requests, req.Method+" "+key)
		r.auth = append(r.auth, req.Header.Get("Authorization"))
		r.accept = append(r.accept, req.Header.Get("Accept"))
		handler := r.routes[key]
		r.mu.Unlock()
		if handler == nil {
			http.NotFound(w, req)
			return
		}
		handler(w, req)
	}))
	t.Cleanup(r.server.Close)

	previousClient, previousBase, previousDir, previousChecksum := engramHTTPClient, engramGitHubBaseURL, engramInstallDirFn, engramChecksumURLFn
	engramHTTPClient = r.server.Client()
	engramGitHubBaseURL = r.server.URL
	engramInstallDirFn = func(string) string { return r.install }
	t.Cleanup(func() {
		engramHTTPClient, engramGitHubBaseURL, engramInstallDirFn, engramChecksumURLFn = previousClient, previousBase, previousDir, previousChecksum
	})
	return r
}

func (r *contractRelease) text(path string, status int, body string) {
	r.routes[path] = func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}
}

func (r *contractRelease) archiveName(version string) string {
	return "engram_" + version + "_testos_" + normalizeArch(runtime.GOARCH) + ".tar.gz"
}

// publish serves a complete, correct release for version.
func (r *contractRelease) publish(version string, archive []byte) {
	name := r.archiveName(version)
	base := "/Gentleman-Programming/engram/releases/download/v" + version + "/"
	r.text(base+name, http.StatusOK, string(archive))
	r.text(base+"checksums.txt", http.StatusOK, "0000  other.tar.gz\n"+contractDigest(archive)+"  "+name+"\n")
}

const contractLatestPath = "/repos/Gentleman-Programming/engram/releases/latest"

func contractListPath(page int) string {
	return fmt.Sprintf("/repos/Gentleman-Programming/engram/releases?per_page=20&page=%d", page)
}

func TestContractDownloadStableRelease(t *testing.T) {
	r := contractNewRelease(t)
	archive := contractArchive(t, map[string]string{"README.md": "readme", "bin/engram": "BINARY-1.2.3", "engram": "second match is ignored"})
	r.text(contractLatestPath, http.StatusOK, `{"tag_name":"v1.2.3"}`)
	r.publish("1.2.3", archive)

	// An older binary at the destination is replaced.
	target := filepath.Join(r.install, "engram")
	contractPut(t, target, "old", 0o600)

	got, err := DownloadLatestBinary(system.PlatformProfile{OS: "testos"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if got != target {
		t.Fatalf("path = %q, want %q", got, target)
	}
	if contractGet(t, target) != "BINARY-1.2.3" {
		t.Fatalf("binary = %q", contractGet(t, target))
	}
	if contractModeOf(t, target) != 0o755 {
		t.Fatalf("binary mode = %v, want 0755", contractModeOf(t, target))
	}
	entries, err := os.ReadDir(r.install)
	if err != nil || len(entries) != 1 {
		t.Fatalf("install dir entries = %v, %v; want only the binary", entries, err)
	}
	base := "/Gentleman-Programming/engram/releases/download/v1.2.3/"
	want := []string{"GET " + contractLatestPath, "GET " + base + r.archiveName("1.2.3"), "GET " + base + "checksums.txt"}
	if !reflect.DeepEqual(r.requests, want) {
		t.Fatalf("requests = %v\nwant %v", r.requests, want)
	}
	if r.accept[0] != "application/vnd.github+json" || r.auth[0] != "" {
		t.Fatalf("API headers: accept=%q auth=%q", r.accept[0], r.auth[0])
	}
}

func TestContractDownloadSendsTokenToTheAPIOnly(t *testing.T) {
	for name, env := range map[string][2]string{"GITHUB_TOKEN": {"gh-token", "ignored"}, "GH_TOKEN": {"", "cli-token"}} {
		t.Run(name, func(t *testing.T) {
			r := contractNewRelease(t)
			t.Setenv("GITHUB_TOKEN", env[0])
			t.Setenv("GH_TOKEN", env[1])
			r.text(contractLatestPath, http.StatusOK, `{"tag_name":"v2.0.0"}`)
			r.publish("2.0.0", contractArchive(t, map[string]string{"engram": "B"}))
			if _, err := DownloadLatestBinary(system.PlatformProfile{OS: "testos"}, false); err != nil {
				t.Fatal(err)
			}
			token := env[0]
			if token == "" {
				token = env[1]
			}
			if !reflect.DeepEqual(r.auth, []string{"Bearer " + token, "", ""}) {
				t.Fatalf("Authorization headers = %q", r.auth)
			}
		})
	}
}

func TestContractDownloadRetriesAnonymouslyWhenTheTokenIsRejected(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		r := contractNewRelease(t)
		t.Setenv("GITHUB_TOKEN", "repo-scoped")
		r.routes[contractLatestPath] = func(w http.ResponseWriter, req *http.Request) {
			if req.Header.Get("Authorization") != "" {
				w.WriteHeader(status)
				return
			}
			_, _ = w.Write([]byte(`{"tag_name":"v3.1.4"}`))
		}
		r.publish("3.1.4", contractArchive(t, map[string]string{"engram": "B"}))
		if _, err := DownloadLatestBinary(system.PlatformProfile{OS: "testos"}, false); err != nil {
			t.Fatalf("status %d: %v", status, err)
		}
		if !reflect.DeepEqual(r.auth[:2], []string{"Bearer repo-scoped", ""}) {
			t.Fatalf("status %d: Authorization headers = %q", status, r.auth)
		}
	}

	// Without a token, and for other statuses, there is no retry.
	r := contractNewRelease(t)
	t.Setenv("GITHUB_TOKEN", "repo-scoped")
	r.text(contractLatestPath, http.StatusInternalServerError, "")
	_, err := DownloadLatestBinary(system.PlatformProfile{OS: "testos"}, false)
	if err == nil || err.Error() != "fetch latest engram version: GitHub API returned HTTP 500" {
		t.Fatalf("error = %v", err)
	}
	if len(r.requests) != 1 {
		t.Fatalf("requests = %v", r.requests)
	}
	r = contractNewRelease(t)
	r.text(contractLatestPath, http.StatusForbidden, "")
	_, err = DownloadLatestBinary(system.PlatformProfile{OS: "testos"}, false)
	if err == nil || err.Error() != "fetch latest engram version: GitHub API returned HTTP 403" || len(r.requests) != 1 {
		t.Fatalf("error = %v, requests = %v", err, r.requests)
	}
}

func TestContractDownloadFallsBackToTheReleaseList(t *testing.T) {
	list := `[
		{"tag_name":"pi-v9.0.0","assets":[{"name":"engram_9.0.0_x.tar.gz"}]},
		{"tag_name":"v8.0.0","draft":true,"assets":[{"name":"engram_8.0.0_x.tar.gz"}]},
		{"tag_name":"v7.0.0","prerelease":true,"assets":[{"name":"engram_7.0.0_x.tar.gz"}]},
		{"tag_name":"v6.0.0","assets":[]},
		{"tag_name":"v5.0.0","assets":[{"name":"gentle-engram.tgz"}]},
		{"tag_name":"v4.5.6","assets":[{"name":"notes.txt"},{"name":"engram_4.5.6_x.tar.gz"}]},
		{"tag_name":"v4.0.0","assets":[{"name":"engram_4.0.0_x.tar.gz"}]}
	]`
	cases := map[string]string{
		"latest is not a core tag":         `{"tag_name":"gentle-engram v9.0.0"}`,
		"latest has a suffix":              `{"tag_name":"v9.0.0-rc1"}`,
		"latest has no tag":                `{}`,
		"latest publishes no engram asset": `{"tag_name":"v9.0.0","assets":[{"name":"gentle-engram.tgz"}]}`,
		"latest has an empty asset list":   `{"tag_name":"v9.0.0","assets":[]}`,
	}
	for name, latest := range cases {
		t.Run(name, func(t *testing.T) {
			r := contractNewRelease(t)
			r.text(contractLatestPath, http.StatusOK, latest)
			r.text(contractListPath(1), http.StatusOK, list)
			r.publish("4.5.6", contractArchive(t, map[string]string{"engram": "B-4.5.6"}))
			got, err := DownloadLatestBinary(system.PlatformProfile{OS: "testos"}, false)
			if err != nil {
				t.Fatal(err)
			}
			if contractGet(t, got) != "B-4.5.6" {
				t.Fatalf("binary = %q", contractGet(t, got))
			}
			if r.requests[1] != "GET "+contractListPath(1) {
				t.Fatalf("requests = %v", r.requests)
			}
		})
	}
	t.Run("latest with an engram asset is used directly", func(t *testing.T) {
		r := contractNewRelease(t)
		r.text(contractLatestPath, http.StatusOK, `{"tag_name":"v9.0.0","assets":[{"name":"engram_9.0.0_x.tar.gz"}]}`)
		r.publish("9.0.0", contractArchive(t, map[string]string{"engram": "B-9"}))
		if _, err := DownloadLatestBinary(system.PlatformProfile{OS: "testos"}, false); err != nil {
			t.Fatal(err)
		}
		if len(r.requests) != 3 {
			t.Fatalf("requests = %v", r.requests)
		}
	})
}

func TestContractDownloadReleaseListPaging(t *testing.T) {
	skip := `[{"tag_name":"pi-v1.0.0","assets":[{"name":"engram_x"}]}]`
	t.Run("found on a later page", func(t *testing.T) {
		r := contractNewRelease(t)
		r.text(contractLatestPath, http.StatusOK, `{"tag_name":"pi-v1.0.0"}`)
		r.text(contractListPath(1), http.StatusOK, skip)
		r.text(contractListPath(2), http.StatusOK, skip)
		r.text(contractListPath(3), http.StatusOK, `[{"tag_name":"v1.1.1","assets":[{"name":"engram_1.1.1_x.tar.gz"}]}]`)
		r.publish("1.1.1", contractArchive(t, map[string]string{"engram": "B"}))
		if _, err := DownloadLatestBinary(system.PlatformProfile{OS: "testos"}, false); err != nil {
			t.Fatal(err)
		}
		want := []string{"GET " + contractLatestPath, "GET " + contractListPath(1), "GET " + contractListPath(2), "GET " + contractListPath(3)}
		if !reflect.DeepEqual(r.requests[:4], want) {
			t.Fatalf("requests = %v", r.requests)
		}
	})
	t.Run("stops after five pages", func(t *testing.T) {
		r := contractNewRelease(t)
		r.text(contractLatestPath, http.StatusOK, `{"tag_name":"pi-v1.0.0"}`)
		for page := 1; page <= 6; page++ {
			r.text(contractListPath(page), http.StatusOK, skip)
		}
		_, err := DownloadLatestBinary(system.PlatformProfile{OS: "testos"}, false)
		if err == nil || err.Error() != "fetch latest engram version: no engram release with downloadable binary assets found" {
			t.Fatalf("error = %v", err)
		}
		if len(r.requests) != 6 {
			t.Fatalf("requests = %v, want /latest plus five pages", r.requests)
		}
	})
	t.Run("stops at an empty page", func(t *testing.T) {
		r := contractNewRelease(t)
		r.text(contractLatestPath, http.StatusOK, `{"tag_name":"pi-v1.0.0"}`)
		r.text(contractListPath(1), http.StatusOK, skip)
		r.text(contractListPath(2), http.StatusOK, `[]`)
		_, err := DownloadLatestBinary(system.PlatformProfile{OS: "testos"}, false)
		if err == nil || err.Error() != "fetch latest engram version: no engram release with downloadable binary assets found" {
			t.Fatalf("error = %v", err)
		}
		if len(r.requests) != 3 {
			t.Fatalf("requests = %v", r.requests)
		}
	})
	t.Run("list failure", func(t *testing.T) {
		r := contractNewRelease(t)
		r.text(contractLatestPath, http.StatusOK, `{"tag_name":"pi-v1.0.0"}`)
		r.text(contractListPath(1), http.StatusBadGateway, "")
		_, err := DownloadLatestBinary(system.PlatformProfile{OS: "testos"}, false)
		if err == nil || err.Error() != "fetch latest engram version: GitHub releases API returned HTTP 502" {
			t.Fatalf("error = %v", err)
		}
	})
}

func TestContractDownloadFailuresLeaveTheInstalledBinaryAlone(t *testing.T) {
	good := contractArchive(t, map[string]string{"engram": "NEW"})
	base := "/Gentleman-Programming/engram/releases/download/v1.0.0/"
	cases := []struct {
		name  string
		setup func(r *contractRelease)
		want  func(r *contractRelease) string
		exact bool
	}{
		{"API failure", func(r *contractRelease) {
			r.text(contractLatestPath, http.StatusNotFound, "")
		}, func(*contractRelease) string { return "fetch latest engram version: GitHub API returned HTTP 404" }, true},
		{"API returns garbage", func(r *contractRelease) {
			r.text(contractLatestPath, http.StatusOK, "<html>")
		}, func(*contractRelease) string { return "fetch latest engram version: decode release JSON: " }, false},
		{"archive missing", func(r *contractRelease) {
			r.text(contractLatestPath, http.StatusOK, `{"tag_name":"v1.0.0"}`)
		}, func(r *contractRelease) string {
			return "download engram archive: download " + r.server.URL + base + r.archiveName("1.0.0") + ": HTTP 404"
		}, true},
		{"checksums missing", func(r *contractRelease) {
			r.text(contractLatestPath, http.StatusOK, `{"tag_name":"v1.0.0"}`)
			r.text(base+r.archiveName("1.0.0"), http.StatusOK, string(good))
		}, func(*contractRelease) string {
			return "checksum verification failed: checksums.txt unavailable: checksums.txt: HTTP 404"
		}, true},
		{"archive not listed", func(r *contractRelease) {
			r.text(contractLatestPath, http.StatusOK, `{"tag_name":"v1.0.0"}`)
			r.text(base+r.archiveName("1.0.0"), http.StatusOK, string(good))
			r.text(base+"checksums.txt", http.StatusOK, contractDigest(good)+"  engram_1.0.0_otheros_amd64.tar.gz\n"+contractDigest(good)+" extra "+r.archiveName("1.0.0")+"\n")
		}, func(r *contractRelease) string {
			return `checksum verification failed: "` + r.archiveName("1.0.0") + `" not listed in checksums.txt`
		}, true},
		{"digest mismatch", func(r *contractRelease) {
			r.text(contractLatestPath, http.StatusOK, `{"tag_name":"v1.0.0"}`)
			r.text(base+r.archiveName("1.0.0"), http.StatusOK, string(good))
			r.text(base+"checksums.txt", http.StatusOK, "deadbeef  "+r.archiveName("1.0.0")+"\n")
		}, func(r *contractRelease) string {
			return "checksum mismatch for " + r.archiveName("1.0.0") + ":\n  expected: deadbeef\n  got:      " + contractDigest(good)
		}, true},
		{"archive without the binary", func(r *contractRelease) {
			r.text(contractLatestPath, http.StatusOK, `{"tag_name":"v1.0.0"}`)
			r.publish("1.0.0", contractArchive(r.t, map[string]string{"README.md": "x", "other": "y"}))
		}, func(*contractRelease) string { return `extract engram tar.gz: binary "engram" not found in archive` }, true},
		{"archive is not gzip", func(r *contractRelease) {
			r.text(contractLatestPath, http.StatusOK, `{"tag_name":"v1.0.0"}`)
			r.publish("1.0.0", []byte("plain text"))
		}, func(*contractRelease) string { return "extract engram tar.gz: open gzip: " }, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := contractNewRelease(t)
			tc.setup(r)
			target := filepath.Join(r.install, "engram")
			contractPut(t, target, "CURRENT", 0o755)

			got, err := DownloadLatestBinary(system.PlatformProfile{OS: "testos"}, false)
			want := tc.want(r)
			if got != "" || err == nil || (tc.exact && err.Error() != want) || (!tc.exact && !strings.HasPrefix(err.Error(), want)) {
				t.Fatalf("result = %q, %v\nwant error %q", got, err, want)
			}
			if contractGet(t, target) != "CURRENT" {
				t.Fatal("installed binary changed by a failed download")
			}
			entries, _ := os.ReadDir(r.install)
			if len(entries) != 1 {
				t.Fatalf("install dir has %d entries, want only the old binary", len(entries))
			}
		})
	}
}

func TestContractDownloadInstallDirError(t *testing.T) {
	r := contractNewRelease(t)
	r.text(contractLatestPath, http.StatusOK, `{"tag_name":"v1.0.0"}`)
	blocker := filepath.Join(t.TempDir(), "file")
	contractPut(t, blocker, "x", 0o644)
	r.install = filepath.Join(blocker, "bin")
	_, err := DownloadLatestBinary(system.PlatformProfile{OS: "testos"}, false)
	if err == nil || !strings.HasPrefix(err.Error(), `create engram install dir "`+r.install+`": `) {
		t.Fatalf("error = %v", err)
	}
	if len(r.requests) != 1 {
		t.Fatalf("requests = %v, want nothing downloaded", r.requests)
	}
}

func TestContractDownloadURLHelpers(t *testing.T) {
	if got := engramArchiveName("1.2.3", "darwin", "arm64"); got != "engram_1.2.3_darwin_arm64.tar.gz" {
		t.Fatalf("engramArchiveName = %q", got)
	}
	if got := engramAssetURL("https://github.com", "1.2.3", "darwin", "arm64"); got != "https://github.com/Gentleman-Programming/engram/releases/download/v1.2.3/engram_1.2.3_darwin_arm64.tar.gz" {
		t.Fatalf("engramAssetURL = %q", got)
	}
	if got := engramChecksumURL("https://github.com", "1.2.3"); got != "https://github.com/Gentleman-Programming/engram/releases/download/v1.2.3/checksums.txt" {
		t.Fatalf("engramChecksumURL = %q", got)
	}
	for in, want := range map[string]string{"386": "amd64", "arm": "arm64", "amd64": "amd64", "arm64": "arm64", "riscv64": "riscv64"} {
		if got := normalizeArch(in); got != want {
			t.Errorf("normalizeArch(%q) = %q", in, got)
		}
	}
	if engramGitHubBaseURL != "https://github.com" {
		t.Fatalf("default download base = %q", engramGitHubBaseURL)
	}
	if got, err := engramExpectedChecksumFor("aa  one.tar.gz\r\nbb\ttwo.tar.gz\n\ncc  three.tar.gz extra\n", "two.tar.gz"); got != "bb" || err != nil {
		t.Fatalf("engramExpectedChecksumFor = %q, %v", got, err)
	}
	if got, err := engramExpectedChecksumFor("aa  one.tar.gz\n", "three.tar.gz"); got != "" || err == nil || err.Error() != `"three.tar.gz" not listed in checksums.txt` {
		t.Fatalf("missing entry = %q, %v", got, err)
	}
}

func TestContractDownloadBetaUsesGoInstall(t *testing.T) {
	r := contractNewRelease(t)
	var packages []string
	previous := engramGoInstallFn
	engramGoInstallFn = func(pkg string) (string, error) {
		packages = append(packages, pkg)
		return "/go/bin/engram", nil
	}
	t.Cleanup(func() { engramGoInstallFn = previous })

	got, err := DownloadLatestBinary(system.PlatformProfile{OS: "testos"}, true)
	if err != nil || got != "/go/bin/engram" {
		t.Fatalf("beta = %q, %v", got, err)
	}
	if !reflect.DeepEqual(packages, []string{"github.com/Gentleman-Programming/engram/cmd/engram@main"}) {
		t.Fatalf("packages = %v", packages)
	}
	if len(r.requests) != 0 {
		t.Fatalf("beta made HTTP requests: %v", r.requests)
	}
	cause := errors.New("go missing")
	engramGoInstallFn = func(string) (string, error) { return "", cause }
	if got, err := DownloadLatestBinary(system.PlatformProfile{}, true); got != "" || err != cause {
		t.Fatalf("beta failure = %q, %v", got, err)
	}
}

func TestContractGoInstallFromMain(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	var installed []string
	var asked [][]string
	env := map[string]string{}
	var installErr, envErr error
	previousCmd, previousEnv := engramGoInstallCmdFn, engramGoEnvFn
	engramGoInstallCmdFn = func(pkg string) error {
		installed = append(installed, pkg)
		return installErr
	}
	engramGoEnvFn = func(keys ...string) (map[string]string, error) {
		asked = append(asked, keys)
		return env, envErr
	}
	t.Cleanup(func() { engramGoInstallCmdFn, engramGoEnvFn = previousCmd, previousEnv })

	env = map[string]string{"GOBIN": " /custom/gobin ", "GOPATH": "/gopath"}
	got, err := engramGoInstallFromMain("github.com/gentleman-programming/ENGRAM/cmd/engram@main")
	if err != nil || got != "/custom/gobin/engram" {
		t.Fatalf("GOBIN set = %q, %v", got, err)
	}
	env = map[string]string{"GOBIN": "", "GOPATH": "/gopath"}
	if got, err := engramGoInstallFromMain("example.com/other/cmd/engram@v1"); err != nil || got != "/gopath/bin/engram" {
		t.Fatalf("GOPATH only = %q, %v", got, err)
	}
	env = map[string]string{}
	if got, err := engramGoInstallFromMain("x"); err != nil || got != filepath.Join(home, "go", "bin", "engram") {
		t.Fatalf("neither = %q, %v", got, err)
	}
	wantInstalled := []string{"github.com/Gentleman-Programming/engram/cmd/engram@main", "example.com/other/cmd/engram@v1", "x"}
	if !reflect.DeepEqual(installed, wantInstalled) {
		t.Fatalf("installed = %v", installed)
	}
	if !reflect.DeepEqual(asked[0], []string{"GOBIN", "GOPATH"}) {
		t.Fatalf("go env keys = %v", asked[0])
	}

	envErr = errors.New("go env broke")
	if got, err := engramGoInstallFromMain("x"); got != "" || err == nil || err.Error() != "resolve go install bin dir: go env broke" {
		t.Fatalf("env failure = %q, %v", got, err)
	}
	installErr = errors.New("go install x: exit status 1 (output: boom)")
	calls := len(asked)
	if got, err := engramGoInstallFromMain("x"); got != "" || err != installErr {
		t.Fatalf("install failure = %q, %v", got, err)
	}
	if len(asked) != calls {
		t.Fatal("go env consulted after a failed install")
	}
	if got := canonicalEngramGoInstallPackage("GitHub.com/Gentleman-Programming/Engram/cmd/engram/sub@v2"); got != "github.com/Gentleman-Programming/engram/cmd/engram/sub@v2" {
		t.Fatalf("canonical package = %q", got)
	}
}

func TestContractWriteExecutable(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new", "bin")
	target := filepath.Join(dir, "engram")
	if err := writeExecutable(strings.NewReader("one"), target); err != nil {
		t.Fatal(err)
	}
	if contractGet(t, target) != "one" || contractModeOf(t, target) != 0o755 {
		t.Fatalf("binary = %q mode %v", contractGet(t, target), contractModeOf(t, target))
	}
	if contractModeOf(t, dir) != 0o755 {
		t.Fatalf("created directory mode = %v, want 0755", contractModeOf(t, dir))
	}
	if err := os.Chmod(target, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeExecutable(strings.NewReader("two"), target); err != nil {
		t.Fatal(err)
	}
	if contractGet(t, target) != "two" || contractModeOf(t, target) != 0o755 {
		t.Fatalf("replaced binary = %q mode %v", contractGet(t, target), contractModeOf(t, target))
	}
}
