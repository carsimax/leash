package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// setupDanglingClaudeFixture builds a sandbox home whose ~/.claude is a
// symlink to symlinkTarget (or to a missing directory when empty) and whose
// state file holds statePayload.
func setupDanglingClaudeFixture(t *testing.T, statePayload, symlinkTarget string) (homeDir, configDir, targetPath string) {
	t.Helper()
	homeDir = t.TempDir()
	if err := os.MkdirAll(filepath.Join(homeDir, ".lsh"), 0o755); err != nil {
		t.Fatal(err)
	}
	targetPath = symlinkTarget
	if targetPath == "" {
		targetPath = filepath.Join(t.TempDir(), "missing-claude-config")
	}
	configDir = filepath.Join(homeDir, ".claude")
	if err := os.Symlink(targetPath, configDir); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := os.WriteFile(filepath.Join(homeDir, ".lsh", "state.json"), []byte(statePayload), 0o644); err != nil {
		t.Fatal(err)
	}
	return homeDir, configDir, targetPath
}

// k23DoctorStubs replaces the doctor seams a full run touches. It returns a
// pointer to the number of PATH snapshots taken.
func k23DoctorStubs(t *testing.T, home string) *int {
	t.Helper()
	look, free, get, dirs, userHome, executable := lookPathFn, availableBytesFn, httpGetFn, pathDirsFn, osUserHomeDirDoctor, osExecutableDoctor
	t.Cleanup(func() {
		lookPathFn, availableBytesFn, httpGetFn, pathDirsFn = look, free, get, dirs
		osUserHomeDirDoctor, osExecutableDoctor = userHome, executable
	})
	snapshots := 0
	lookPathFn = func(name string) (string, error) { return "/usr/local/bin/" + name, nil }
	availableBytesFn = func(string) (int64, error) { return 1 << 30, nil }
	httpGetFn = func(string, time.Duration) (int, error) { return http.StatusOK, nil }
	pathDirsFn = func() []string {
		snapshots++
		return []string{"/usr/local/bin"}
	}
	osUserHomeDirDoctor = func() (string, error) { return home, nil }
	osExecutableDoctor = func() (string, error) { return "/usr/local/bin/lsh", nil }
	return &snapshots
}

// k23SnapshotLink records the state bytes and the link target so a run can
// be shown to have left both alone.
func k23SnapshotLink(t *testing.T, home, configDir string) ([]byte, string) {
	t.Helper()
	state, err := os.ReadFile(filepath.Join(home, ".lsh", "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	target, err := os.Readlink(configDir)
	if err != nil {
		t.Fatal(err)
	}
	return state, target
}

func k23AssertLinkUntouched(t *testing.T, home, configDir, missing string, state []byte, target string) {
	t.Helper()
	after, err := os.ReadFile(filepath.Join(home, ".lsh", "state.json"))
	if err != nil || !bytes.Equal(after, state) {
		t.Fatalf("state file changed: %q (%v), want %q", after, err, state)
	}
	info, err := os.Lstat(configDir)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("config dir is no longer a symlink: %v, %v", info, err)
	}
	if now, err := os.Readlink(configDir); err != nil || now != target {
		t.Fatalf("link target = %q (%v), want %q", now, err, target)
	}
	if _, err := os.Stat(missing); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing target was created: %v", err)
	}
}

func TestCheckStateJSON_AgentConfigDirSymlinkLoop(t *testing.T) {
	home, _, _ := setupDanglingClaudeFixture(t, `{"installed_agents":["claude-code"]}`, ".claude")
	result := checkStateJSON(home)
	if result.Status != CheckStatusWarn || !strings.Contains(result.Detail, "could not be inspected") ||
		strings.Contains(result.Detail, "dangling symlinks") {
		t.Fatalf("symlink loop check = %#v", result)
	}
}

func TestCheckEngramReachable_ExplicitHTTP_OK(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()
	t.Setenv(engramHealthEnvVar, server.URL)

	result := checkEngramReachable(context.Background(), "", nil)
	if result.Status != CheckStatusPass || !strings.Contains(result.Detail, server.URL) {
		t.Fatalf("explicit HTTP probe = %#v", result)
	}
}

func TestCheckEngramReachable_ExplicitHTTP_NonSuccessStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()
	t.Setenv(engramHealthEnvVar, server.URL)

	if result := checkEngramReachable(context.Background(), "", nil); result.Status != CheckStatusWarn {
		t.Fatalf("explicit HTTP probe of a 503 = %#v", result)
	}
}

func TestCheckEngramReachable_ExplicitHTTP_ConnectionRefused(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	closedURL := server.URL
	server.Close()
	t.Setenv(engramHealthEnvVar, closedURL)

	result := checkEngramReachable(context.Background(), "", nil)
	if result.Status != CheckStatusFail || result.Remedy == nil || !strings.Contains(result.Detail, "ENGRAM_BASE_URL") {
		t.Fatalf("explicit HTTP probe of a closed port = %#v", result)
	}
}

func TestCheckEngramReachable_WhitespaceBaseURLUsesStdio(t *testing.T) {
	t.Setenv(engramHealthEnvVar, " \t\n ")
	setStdioProbeForTest(t, nil)
	home, agents := doctorStdioConfig(t)
	original := httpGetFn
	t.Cleanup(func() { httpGetFn = original })
	requests := 0
	httpGetFn = func(string, time.Duration) (int, error) {
		requests++
		return 0, errors.New("http probe must not run")
	}

	result := checkEngramReachable(context.Background(), home, agents)
	if result.Status != CheckStatusPass || requests != 0 {
		t.Fatalf("whitespace base URL = %#v after %d HTTP requests", result, requests)
	}
}

func TestRunDoctor_IntegrationAllMocked(t *testing.T) {
	stubDoctorToolProbe(t)
	home := t.TempDir()
	for _, dir := range []string{".lsh", ".claude"} {
		if err := os.MkdirAll(filepath.Join(home, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(home, ".lsh", "state.json"), []byte(`{"installed_agents":["claude-code"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	configPath := writeDoctorEngramConfig(t, home, "engram", []string{"mcp", "--tools=agent"})
	snapshots := k23DoctorStubs(t, home)
	t.Setenv(engramHealthEnvVar, "")
	setStdioProbeForTest(t, nil)

	var out bytes.Buffer
	if err := RunDoctor(context.Background(), &out); err != nil {
		t.Fatalf("RunDoctor: %v", err)
	}

	row := func(name, detail string) string { return fmt.Sprintf("  [ok]  %-31s%s\n", name, detail) }
	want := "lsh doctor — system health check\n" +
		"=======================================\n\n" +
		row("tool:lsh", "lsh found at /usr/local/bin/lsh; invoked executable: /usr/local/bin/lsh (version "+AppVersion+")") +
		row("tool:engram", "engram found at /usr/local/bin/engram") +
		row("tool:claude", "claude found at /usr/local/bin/claude") +
		row("state:json", "state file OK — 1 agent(s) installed: claude-code") +
		row("installed:asset_version", "no installed binary version recorded in state file — check skipped") +
		row("engram:reachable", "engram MCP (stdio) answered the initialize handshake for persisted configuration: "+configPath) +
		row("disk:space", "1024 MB free on "+filepath.Join(home, ".lsh")+" filesystem") +
		"\nSummary: 7 passed, 0 failed, 0 warnings\n" +
		"Status:  healthy\n"
	got := out.String()
	if !strings.HasPrefix(got, want) {
		t.Fatalf("doctor report =\n%s\nwant prefix\n%s", got, want)
	}
	if !strings.Contains(got[len(want):], "Claude status") {
		t.Fatalf("doctor report has no Claude status section after the summary:\n%s", got)
	}
	if *snapshots != 1 {
		t.Fatalf("PATH snapshots = %d, want 1", *snapshots)
	}
}

func TestRunDoctor_DanglingConfigSymlinkIsReadOnly(t *testing.T) {
	stubDoctorToolProbe(t)
	home, configDir, missing := setupDanglingClaudeFixture(t, `{"installed_agents":["claude-code"]}`, "")
	state, target := k23SnapshotLink(t, home, configDir)
	k23DoctorStubs(t, home)
	t.Setenv(engramHealthEnvVar, "https://engram.example.test")

	var out bytes.Buffer
	if err := RunDoctor(context.Background(), &out); err != nil {
		t.Fatalf("RunDoctor: %v", err)
	}
	report := out.String()
	if strings.Contains(report, "lsh sync") || !strings.Contains(report, configDir) ||
		!strings.Contains(report, "inspect") || !strings.Contains(report, "lsh doctor") {
		t.Fatalf("dangling symlink report =\n%s", report)
	}
	k23AssertLinkUntouched(t, home, configDir, missing, state, target)
	if _, err := os.Stat(filepath.Join(home, ".lsh", "backups")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("doctor created a backups folder: %v", err)
	}
}

func TestDoctorSyncDisagreement_RealCLIBoundary(t *testing.T) {
	home, configDir, missing := setupDanglingClaudeFixture(t, `{"installed_agents":["claude-code"]}`, "")
	state, target := k23SnapshotLink(t, home, configDir)
	if _, err := os.Stat(configDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("dangling config dir stat = %v, want not-exist", err)
	}
	if check := checkStateJSON(home); check.Status != CheckStatusWarn || check.Remedy != nil {
		t.Fatalf("doctor state check = %#v, want a warning without remedy", check)
	}

	setSyncTestHome(t, home)
	result, err := RunSync([]string{"--agents", "claude-code"})
	if err == nil {
		t.Fatal("sync accepted the dangling managed path doctor reports")
	}
	if result.FilesChanged != 0 || len(result.ChangedFiles) != 0 {
		t.Fatalf("refused sync changed files: %d %v", result.FilesChanged, result.ChangedFiles)
	}
	k23AssertLinkUntouched(t, home, configDir, missing, state, target)
}

// stubDoctorToolProbe makes every doctor tool execution probe succeed for the
// rest of the test. Tests that plant fake binaries to check resolution and
// shadowing use it so they do not also have to make those fakes runnable.
func stubDoctorToolProbe(t *testing.T) {
	t.Helper()
	saved := doctorToolProbeFn
	doctorToolProbeFn = func(context.Context, string, string) error { return nil }
	t.Cleanup(func() { doctorToolProbeFn = saved })
}
