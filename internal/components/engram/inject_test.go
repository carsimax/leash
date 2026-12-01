package engram

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/hermes"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/openclaw"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/qwen"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/vscode"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

// assumeEngramCommandsResolveForTest lets fixtures keep fixed command paths
// such as /usr/local/bin/engram that do not exist on the test host.
func assumeEngramCommandsResolveForTest(t *testing.T) {
	t.Helper()
	orig := engramCommandResolves
	engramCommandResolves = func(string) bool { return true }
	t.Cleanup(func() { engramCommandResolves = orig })
}

// ─── #1635 A: concurrency drift guards on classify and rollback ─────────────

func TestEngramSelectedSettingsPreservePrivateMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "opencode.jsonc")
	if err := os.WriteFile(path, []byte("{\"mcp\":{}}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := mergeJSONFile(path, []byte(`{"mcp":{"engram":{"type":"local"}}}`)); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		return // POSIX permission bits are not preserved on Windows.
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("settings mode = %v, error = %v; want 0600", info, err)
	}
}

// The selected-settings refusal is OpenCode-only; the shared merge helper keeps
// the base writer behavior for other agents' dotfiles-managed (symlinked) files.
func TestSharedMergeKeepsBaseWriterBehaviorForSymlinkedSettings(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "dotfiles.json")
	settings := filepath.Join(dir, "settings.json")
	original := []byte("{\"mcpServers\":{}}\n")
	if err := os.WriteFile(target, original, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, settings); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	_, err := mergeJSONFile(settings, []byte(`{"mcpServers":{"engram":{"command":"engram"}}}`))
	if err == nil || !strings.Contains(err.Error(), "refusing to read symlink") || strings.Contains(err.Error(), "select a regular settings file") {
		t.Fatalf("mergeJSONFile() error = %v; want base writer symlink error, not the OpenCode refusal", err)
	}
	if link, err := os.Readlink(settings); err != nil || link != target {
		t.Fatalf("settings symlink changed: %q, %v", link, err)
	}
	if got, err := os.ReadFile(target); err != nil || !bytes.Equal(got, original) {
		t.Fatalf("settings target changed: %q, %v", got, err)
	}
}

func claudeAdapter() agents.Adapter { return claude.NewAdapter() }

func hermesAdapter() agents.Adapter   { return hermes.NewAdapter() }
func qwenAdapter() agents.Adapter     { return qwen.NewAdapter() }
func openclawAdapter() agents.Adapter { return openclaw.NewAdapter() }

// assertArgsHaveToolsAgent is a shared helper that validates a JSON file
// contains the MCP "engram" entry with --tools=agent in args.
func assertArgsHaveToolsAgent(t *testing.T, path string) {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%q) error = %v", path, err)
	}
	text := string(content)
	if !strings.Contains(text, `"--tools=agent"`) {
		t.Fatalf("file %q missing --tools=agent in args; got:\n%s", path, text)
	}
}

func TestInjectClaudeWritesUserRegistryPreservingUnrelatedData(t *testing.T) {
	home := t.TempDir()
	mockEngramLookPath(t, "/opt/homebrew/bin/engram", "")
	registryPath := claude.UserConfigPath(home)
	seed := []byte(`{"oauthAccount":{"emailAddress":"user@example.com"},"projects":{"/repo":{"allowedTools":[]}},"mcpServers":{"codegraph":{"command":"codegraph"}}}`)
	if err := os.WriteFile(registryPath, seed, 0o644); err != nil {
		t.Fatalf("WriteFile(user registry) error = %v", err)
	}

	result, err := Inject(home, claudeAdapter())
	if err != nil {
		t.Fatalf("Inject() error = %v", err)
	}
	if !result.Changed {
		t.Fatalf("Inject() changed = false")
	}

	registry := readJSONFile(t, registryPath)
	assertNestedString(t, registry, "user@example.com", "oauthAccount", "emailAddress")
	assertNestedString(t, registry, "codegraph", "mcpServers", "codegraph", "command")
	assertNestedString(t, registry, "/opt/homebrew/bin/engram", "mcpServers", "engram", "command")
	assertNestedStrings(t, registry, []string{"mcp", "--tools=agent"}, "mcpServers", "engram", "args")
	if info, statErr := os.Stat(registryPath); statErr != nil {
		t.Fatalf("Stat(user registry) error = %v", statErr)
	} else if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("user registry mode = %o; want 0600", info.Mode().Perm())
	}
	legacyPath := filepath.Join(home, ".claude", "mcp", "engram.json")
	if _, statErr := os.Stat(legacyPath); !os.IsNotExist(statErr) {
		t.Fatalf("fresh injection must not create legacy config %q; stat error = %v", legacyPath, statErr)
	}
}

func TestInjectClaudeRefusesCorruptUserRegistryWithoutMutation(t *testing.T) {
	home := t.TempDir()
	registryPath := claude.UserConfigPath(home)
	corrupt := []byte("{ not json")
	if err := os.WriteFile(registryPath, corrupt, 0o600); err != nil {
		t.Fatalf("WriteFile(corrupt registry) error = %v", err)
	}

	if _, err := Inject(home, claudeAdapter()); err == nil {
		t.Fatal("Inject() error = nil; want corrupt registry refusal")
	}
	after, err := os.ReadFile(registryPath)
	if err != nil {
		t.Fatalf("ReadFile(corrupt registry) error = %v", err)
	}
	if !bytes.Equal(after, corrupt) {
		t.Fatalf("corrupt registry mutated: got %q, want %q", after, corrupt)
	}
}

func TestInjectClaudeWritesProtocolSection(t *testing.T) {
	home := t.TempDir()

	_, err := Inject(home, claudeAdapter())
	if err != nil {
		t.Fatalf("Inject() error = %v", err)
	}

	claudeMDPath := filepath.Join(home, ".claude", "CLAUDE.md")
	content, err := os.ReadFile(claudeMDPath)
	if err != nil {
		t.Fatalf("ReadFile(CLAUDE.md) error = %v", err)
	}

	text := string(content)
	if !strings.Contains(text, "<!-- gentle-ai:engram-protocol -->") {
		t.Fatal("CLAUDE.md missing open marker for engram-protocol")
	}
	if !strings.Contains(text, "<!-- /gentle-ai:engram-protocol -->") {
		t.Fatal("CLAUDE.md missing close marker for engram-protocol")
	}
	// Real content check.
	if !strings.Contains(text, "mem_save") {
		t.Fatal("CLAUDE.md missing real engram protocol content (expected 'mem_save')")
	}
	if !strings.Contains(text, "needs_review") {
		t.Fatal("CLAUDE.md missing memory lifecycle stale-context rule (expected 'needs_review')")
	}
}

func TestInjectClaudeIsIdempotent(t *testing.T) {
	home := t.TempDir()

	first, err := Inject(home, claudeAdapter())
	if err != nil {
		t.Fatalf("Inject() first error = %v", err)
	}
	if !first.Changed {
		t.Fatalf("Inject() first changed = false")
	}
	registryPath := claude.UserConfigPath(home)
	afterFirst, err := os.ReadFile(registryPath)
	if err != nil {
		t.Fatalf("ReadFile(user registry after first injection) error = %v", err)
	}

	second, err := Inject(home, claudeAdapter())
	if err != nil {
		t.Fatalf("Inject() second error = %v", err)
	}
	if second.Changed {
		t.Fatalf("Inject() second changed = true")
	}
	afterSecond, err := os.ReadFile(registryPath)
	if err != nil {
		t.Fatalf("ReadFile(user registry after second injection) error = %v", err)
	}
	if !bytes.Equal(afterFirst, afterSecond) {
		t.Fatal("second injection must leave the user registry byte-identical")
	}
}

func TestInjectCursorMergesEngramToSettings(t *testing.T) {
	home := t.TempDir()

	cursorAdapter, err := agents.NewAdapter("cursor")
	if err != nil {
		t.Fatalf("NewAdapter(cursor) error = %v", err)
	}

	result, injectErr := Inject(home, cursorAdapter)
	if injectErr != nil {
		t.Fatalf("Inject(cursor) error = %v", injectErr)
	}

	// Cursor uses MCPConfigFile strategy — engram gets merged into mcp.json.
	if !result.Changed {
		t.Fatalf("Inject(cursor) changed = false")
	}
}

func TestInjectCursorWithMalformedMCPJsonRecovery(t *testing.T) {
	// Real Windows users may have a ~/.cursor/mcp.json that starts with non-JSON
	// content (e.g. "allow: all" or just "a"). The installer should recover by
	// treating the broken file as {} and proceeding with the overlay merge.
	home := t.TempDir()

	cursorAdapter, err := agents.NewAdapter("cursor")
	if err != nil {
		t.Fatalf("NewAdapter(cursor) error = %v", err)
	}

	// Pre-create ~/.cursor/mcp.json with invalid (non-JSON) content.
	mcpPath := cursorAdapter.MCPConfigPath(home, "engram")
	if err := os.MkdirAll(filepath.Dir(mcpPath), 0o755); err != nil {
		t.Fatalf("MkdirAll error = %v", err)
	}
	if err := os.WriteFile(mcpPath, []byte("allow: all"), 0o644); err != nil {
		t.Fatalf("WriteFile(malformed mcp.json) error = %v", err)
	}

	result, injectErr := Inject(home, cursorAdapter)
	if injectErr != nil {
		t.Fatalf("Inject(cursor) with malformed mcp.json error = %v; want nil (should recover)", injectErr)
	}
	if !result.Changed {
		t.Fatalf("Inject(cursor) changed = false; want true")
	}

	content, err := os.ReadFile(mcpPath)
	if err != nil {
		t.Fatalf("ReadFile(mcp.json) error = %v", err)
	}

	text := string(content)
	if !strings.Contains(text, `"mcpServers"`) {
		t.Fatalf("mcp.json missing mcpServers key after recovery; got:\n%s", text)
	}
	if !strings.Contains(text, `"engram"`) {
		t.Fatalf("mcp.json missing engram server after recovery; got:\n%s", text)
	}
}

func TestInjectVSCodeMergesEngramToMCPConfigFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))
	adapter := vscode.NewAdapter()

	result, err := Inject(home, adapter)
	if err != nil {
		t.Fatalf("Inject(vscode) error = %v", err)
	}
	if !result.Changed {
		t.Fatalf("Inject(vscode) changed = false")
	}

	mcpPath := adapter.MCPConfigPath(home, "engram")
	content, err := os.ReadFile(mcpPath)
	if err != nil {
		t.Fatalf("ReadFile(mcp.json) error = %v", err)
	}

	text := string(content)
	if !strings.Contains(text, `"servers"`) {
		t.Fatal("mcp.json missing servers key")
	}
	if !strings.Contains(text, `"engram"`) {
		t.Fatal("mcp.json missing engram server")
	}
	if !strings.Contains(text, `"mcp"`) {
		t.Fatal("mcp.json missing engram args mcp")
	}
	if strings.Contains(text, `"mcpServers"`) {
		t.Fatal("mcp.json should use 'servers' key, not 'mcpServers'")
	}
	// RED: VS Code overlay must include --tools=agent
	assertArgsHaveToolsAgent(t, mcpPath)
}

func TestStableEngramCommandRecognizesLinuxbrewPath(t *testing.T) {
	SetLookPathForTest(t, "/home/linuxbrew/.linuxbrew/bin/engram", "")

	if !isStableHomebrewEngramPath("/home/linuxbrew/.linuxbrew/bin/engram") {
		t.Fatalf("Linuxbrew stable path must be recognized as a stable Homebrew engram path")
	}
	if got := preferredStableEngramCommand(); got != "/home/linuxbrew/.linuxbrew/bin/engram" {
		t.Fatalf("preferredStableEngramCommand() = %q, want the Linuxbrew stable path", got)
	}

	// Standard agents resolve the
	// stable command through stableEngramCommandForMergedConfig when no prior
	// config exists — the Linuxbrew stable path must be preserved there too.
	home := t.TempDir()
	got := stableEngramCommandForMergedConfig(filepath.Join(home, "missing", "mcp_config.json"), model.AgentCursor)
	if got != "/home/linuxbrew/.linuxbrew/bin/engram" {
		t.Fatalf("stableEngramCommandForMergedConfig(cursor) = %q, want the Linuxbrew stable path", got)
	}
}

// ─── Engram setup absolute path preservation tests ────────────────────────────

// TestInjectClaudePreservesAbsoluteCommandFromEngramSetup verifies that when
// `engram setup claude-code` has already written an absolute-path command to
// the managed legacy file, Inject() migrates it into Claude's user registry.
func TestInjectClaudePreservesAbsoluteCommandFromEngramSetup(t *testing.T) {
	home := t.TempDir()

	// Simulate what `engram setup claude-code` writes on v1.10.3+:
	// an absolute path as the command value.
	absPath := "/opt/homebrew/bin/engram"
	mcpPath := filepath.Join(home, ".claude", "mcp", "engram.json")
	if err := os.MkdirAll(filepath.Dir(mcpPath), 0o755); err != nil {
		t.Fatalf("MkdirAll error = %v", err)
	}
	setupContent := []byte(`{
  "command": "/opt/homebrew/bin/engram",
  "args": ["mcp", "--tools=agent"]
}
`)
	if err := os.WriteFile(mcpPath, setupContent, 0o644); err != nil {
		t.Fatalf("WriteFile(engram.json) error = %v", err)
	}

	// Now run Inject — should NOT overwrite the absolute command.
	_, err := Inject(home, claudeAdapter())
	if err != nil {
		t.Fatalf("Inject() error = %v", err)
	}

	registryPath := claude.UserConfigPath(home)
	content, err := os.ReadFile(registryPath)
	if err != nil {
		t.Fatalf("ReadFile(user registry) error = %v", err)
	}

	text := string(content)
	if !strings.Contains(text, absPath) {
		t.Fatalf("Inject() overwrote absolute command path; want %q preserved, got:\n%s", absPath, text)
	}
	assertArgsHaveToolsAgent(t, registryPath)
	if _, statErr := os.Stat(mcpPath); !os.IsNotExist(statErr) {
		t.Fatalf("managed legacy file must be removed after migration; stat error = %v", statErr)
	}
	if _, statErr := os.Lstat(filepath.Dir(mcpPath)); !os.IsNotExist(statErr) {
		t.Fatalf("empty managed legacy directory must be removed; stat error = %v", statErr)
	}
}

// TestInjectClaudeSkipsMCPServersEngramWhenPluginEnabled reproduces issue
// #4188: gentle-ai sync must not add mcpServers.engram to ~/.claude.json
// when the Engram plugin is already enabled via
// ~/.claude/settings.json's enabledPlugins["engram@engram"], because the
// plugin already exposes the same 18 tools under a different prefix.
func TestInjectClaudeSkipsMCPServersEngramWhenPluginEnabled(t *testing.T) {
	home := t.TempDir()
	mockEngramLookPath(t, "/opt/homebrew/bin/engram", "")
	writeClaudeEngramPluginEnabled(t, home)

	registryPath := claude.UserConfigPath(home)
	registrySeed := []byte(`{"mcpServers":{"context7":{"command":"npx"}}}`)
	if err := os.WriteFile(registryPath, registrySeed, 0o644); err != nil {
		t.Fatal(err)
	}

	// Repeated syncs must leave the user registry byte-for-byte unchanged.
	for run := 1; run <= 2; run++ {
		if _, err := Inject(home, claudeAdapter()); err != nil {
			t.Fatalf("Inject() run %d error = %v", run, err)
		}
		if got, err := os.ReadFile(registryPath); err != nil || !bytes.Equal(got, registrySeed) {
			t.Fatalf("Inject() run %d changed registry: got=%q error=%v", run, got, err)
		}
	}

	registry := readJSONFile(t, registryPath)
	mcpServers, _ := registry["mcpServers"].(map[string]any)
	if _, exists := mcpServers["engram"]; exists {
		t.Fatalf("mcpServers.engram must not be added when the Engram plugin is enabled; registry = %#v", registry)
	}
	assertNestedString(t, registry, "npx", "mcpServers", "context7", "command")
}

// TestInjectClaudePreservesIdenticalManualRegistrationsWhenPluginEnabled
// verifies that sync never infers ownership from an Engram registration's
// shape. A user can author exactly the same registry and legacy entries that
// gentle-ai would write, so plugin detection must only suppress new writes.
func TestInjectClaudePreservesIdenticalManualRegistrationsWhenPluginEnabled(t *testing.T) {
	home := t.TempDir()
	mockEngramLookPath(t, "/opt/homebrew/bin/engram", "")
	writeClaudeEngramPluginEnabled(t, home)

	registryPath := claude.UserConfigPath(home)
	registrySeed := []byte(`{"mcpServers":{"context7":{"command":"npx"},"engram":{"command":"/opt/homebrew/bin/engram","args":["mcp","--tools=agent"]}}}`)
	if err := os.WriteFile(registryPath, registrySeed, 0o644); err != nil {
		t.Fatal(err)
	}
	legacyPath := filepath.Join(home, ".claude", "mcp", "engram.json")
	legacySeed := []byte(`{"command":"/opt/homebrew/bin/engram","args":["mcp","--tools=agent"]}`)
	if err := os.MkdirAll(filepath.Dir(legacyPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacyPath, legacySeed, 0o644); err != nil {
		t.Fatal(err)
	}

	for run := 1; run <= 2; run++ {
		if _, err := Inject(home, claudeAdapter()); err != nil {
			t.Fatalf("Inject() run %d error = %v", run, err)
		}
	}
	if got, err := os.ReadFile(registryPath); err != nil || !bytes.Equal(got, registrySeed) {
		t.Fatalf("manual registry changed: got=%q error=%v", got, err)
	}
	if got, err := os.ReadFile(legacyPath); err != nil || !bytes.Equal(got, legacySeed) {
		t.Fatalf("manual legacy config changed: got=%q error=%v", got, err)
	}
}

// TestInjectClaudePreservesUserAuthoredMCPServersEngramWhenPluginEnabled
// verifies that plugin detection only suppresses new direct registration and
// never alters an existing customized mcpServers.engram entry.
func TestInjectClaudePreservesUserAuthoredMCPServersEngramWhenPluginEnabled(t *testing.T) {
	home := t.TempDir()
	mockEngramLookPath(t, "/opt/homebrew/bin/engram", "")
	writeClaudeEngramPluginEnabled(t, home)

	registryPath := claude.UserConfigPath(home)
	seed := `{"mcpServers":{"engram":{"command":"/custom/path/engram","args":["mcp","--tools=agent"],"env":{"FOO":"bar"}}}}`
	if err := os.WriteFile(registryPath, []byte(seed), 0o644); err != nil {
		t.Fatal(err)
	}

	// Inject() also bootstraps CLAUDE.md's protocol section on a fresh
	// tempdir, so overall Changed being true here is expected and not the
	// behavior under test; only the registry content matters (issue #4188).
	if _, err := Inject(home, claudeAdapter()); err != nil {
		t.Fatalf("Inject() error = %v", err)
	}

	registry := readJSONFile(t, registryPath)
	assertNestedString(t, registry, "/custom/path/engram", "mcpServers", "engram", "command")
	assertNestedString(t, registry, "bar", "mcpServers", "engram", "env", "FOO")
}

func TestInjectClaudeUsesDirectMCPWhenPluginIsNotEnabled(t *testing.T) {
	for _, tt := range []struct {
		name     string
		settings string
	}{
		{name: "plugin disabled", settings: `{"enabledPlugins":{"engram@engram":false}}`},
		{name: "malformed settings", settings: `{not-json`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			mockEngramLookPath(t, "/opt/homebrew/bin/engram", "")
			settingsPath := filepath.Join(home, ".claude", "settings.json")
			if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(settingsPath, []byte(tt.settings), 0o644); err != nil {
				t.Fatal(err)
			}

			if _, err := Inject(home, claudeAdapter()); err != nil {
				t.Fatalf("Inject() error = %v", err)
			}
			registry := readJSONFile(t, claude.UserConfigPath(home))
			assertNestedString(t, registry, "/opt/homebrew/bin/engram", "mcpServers", "engram", "command")
		})
	}
}

func TestInjectClaudePreservesMalformedRegistryWhenPluginEnabled(t *testing.T) {
	home := t.TempDir()
	writeClaudeEngramPluginEnabled(t, home)
	registryPath := claude.UserConfigPath(home)
	registrySeed := []byte(`{not-json`)
	if err := os.WriteFile(registryPath, registrySeed, 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := Inject(home, claudeAdapter()); err != nil {
		t.Fatalf("Inject() error = %v", err)
	}
	if got, err := os.ReadFile(registryPath); err != nil || !bytes.Equal(got, registrySeed) {
		t.Fatalf("malformed user registry changed: got=%q error=%v", got, err)
	}
}

func writeClaudeEngramPluginEnabled(t *testing.T, home string) {
	t.Helper()
	settingsPath := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settingsPath, []byte(`{"enabledPlugins":{"engram@engram":true}}`), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestInjectClaudePreservesManagedLegacyParentLayouts(t *testing.T) {
	for _, symlinkParent := range []bool{true, false} {
		name := "non-empty real parent"
		if symlinkParent {
			name = "symlink parent"
		}
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			parent := filepath.Join(home, ".claude", "mcp")
			actualParent := parent
			if symlinkParent {
				actualParent = t.TempDir()
				if err := os.MkdirAll(filepath.Dir(parent), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(actualParent, parent); err != nil {
					t.Fatal(err)
				}
			} else if err := os.MkdirAll(parent, 0o755); err != nil {
				t.Fatal(err)
			}
			legacy := filepath.Join(actualParent, "engram.json")
			custom := filepath.Join(actualParent, "custom.json")
			customBytes := []byte(`{"command":"custom"}`)
			if err := os.WriteFile(legacy, []byte(`{"command":"/usr/local/bin/engram","args":["mcp","--tools=agent"]}`), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(custom, customBytes, 0o640); err != nil {
				t.Fatal(err)
			}

			if _, err := Inject(home, claudeAdapter()); err != nil {
				t.Fatalf("Inject() error = %v", err)
			}
			info, err := os.Lstat(parent)
			if err != nil || symlinkParent != (info.Mode()&os.ModeSymlink != 0) {
				t.Fatalf("legacy parent changed unsafely: info=%v error=%v", info, err)
			}
			if got, err := os.ReadFile(custom); err != nil || !bytes.Equal(got, customBytes) {
				t.Fatalf("custom sibling changed: got=%q error=%v", got, err)
			}
		})
	}
}

// TestInjectClaudeReportsLegacyRemovalWhenParentPruneFails pins that the
// removal of the managed legacy Engram config is reported even when the empty
// parent directory cannot be pruned: the file is already gone, so the repair
// must not be reported as a no-op mutation.
func TestInjectClaudeReportsLegacyRemovalWhenParentPruneFails(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("directory permission failures are not portable to Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root bypasses directory permissions")
	}
	home := t.TempDir()
	parent := filepath.Join(home, ".claude", "mcp")
	if err := os.MkdirAll(parent, 0o755); err != nil {
		t.Fatalf("MkdirAll(%q) error = %v", parent, err)
	}
	legacy := filepath.Join(parent, "engram.json")
	if err := os.WriteFile(legacy, []byte(`{"command":"/usr/local/bin/engram","args":["mcp","--tools=agent"]}`), 0o644); err != nil {
		t.Fatalf("WriteFile(%q) error = %v", legacy, err)
	}
	// Deleting the managed file needs write+execute on its parent; reading that
	// leftover directory afterwards to prune it is what fails here.
	if err := os.Chmod(parent, 0o333); err != nil {
		t.Fatalf("Chmod(%q) error = %v", parent, err)
	}
	t.Cleanup(func() { _ = os.Chmod(parent, 0o755) })

	result, err := Inject(home, claudeAdapter())
	if err == nil {
		t.Fatal("Inject() error = nil; want the unprunable legacy parent reported")
	}
	if _, statErr := os.Stat(legacy); !os.IsNotExist(statErr) {
		t.Fatalf("managed legacy config %q must be deleted; stat error = %v", legacy, statErr)
	}
	if !result.Changed {
		t.Fatal("Inject() changed = false; want the landed legacy removal reported alongside the prune error")
	}
	if !strings.Contains(strings.Join(result.Files, "\n"), legacy) {
		t.Fatalf("Inject() files = %v; want the removed legacy config %q reported", result.Files, legacy)
	}
}

// TestInjectClaudeReportsLegacyRemovalAndPrunesEmptyParent pins the existing
// success path: the managed legacy config is removed, its now-empty parent is
// pruned, and the removed file is reported.
func TestInjectClaudeReportsLegacyRemovalAndPrunesEmptyParent(t *testing.T) {
	home := t.TempDir()
	parent := filepath.Join(home, ".claude", "mcp")
	if err := os.MkdirAll(parent, 0o755); err != nil {
		t.Fatalf("MkdirAll(%q) error = %v", parent, err)
	}
	legacy := filepath.Join(parent, "engram.json")
	if err := os.WriteFile(legacy, []byte(`{"command":"/usr/local/bin/engram","args":["mcp","--tools=agent"]}`), 0o644); err != nil {
		t.Fatalf("WriteFile(%q) error = %v", legacy, err)
	}

	result, err := Inject(home, claudeAdapter())
	if err != nil {
		t.Fatalf("Inject() error = %v", err)
	}
	if !result.Changed {
		t.Fatal("Inject() changed = false; want the legacy cleanup reported")
	}
	if _, statErr := os.Stat(legacy); !os.IsNotExist(statErr) {
		t.Fatalf("managed legacy config %q must be removed; stat error = %v", legacy, statErr)
	}
	if _, statErr := os.Stat(parent); !os.IsNotExist(statErr) {
		t.Fatalf("empty legacy parent %q must be pruned; stat error = %v", parent, statErr)
	}
	if !strings.Contains(strings.Join(result.Files, "\n"), legacy) {
		t.Fatalf("Inject() files = %v; want the removed legacy config %q reported", result.Files, legacy)
	}
}

// TestInjectClaudePreservesAbsoluteCommandIsIdempotent verifies that calling
// Inject() twice when an absolute-path engram.json already exists does not
// cause repeated writes (idempotency).
func TestInjectClaudePreservesAbsoluteCommandIsIdempotent(t *testing.T) {
	home := t.TempDir()

	absPath := "/usr/local/bin/engram"
	mcpPath := filepath.Join(home, ".claude", "mcp", "engram.json")
	if err := os.MkdirAll(filepath.Dir(mcpPath), 0o755); err != nil {
		t.Fatalf("MkdirAll error = %v", err)
	}
	setupContent := []byte(`{
  "command": "/usr/local/bin/engram",
  "args": ["mcp", "--tools=agent"]
}
`)
	if err := os.WriteFile(mcpPath, setupContent, 0o644); err != nil {
		t.Fatalf("WriteFile(engram.json) error = %v", err)
	}

	first, err := Inject(home, claudeAdapter())
	if err != nil {
		t.Fatalf("Inject() first error = %v", err)
	}

	second, err := Inject(home, claudeAdapter())
	if err != nil {
		t.Fatalf("Inject() second error = %v", err)
	}
	if second.Changed {
		t.Fatalf("Inject() second changed = true after absolute-path setup; want idempotent (no change)")
	}

	// Absolute path must still be present in the supported registry.
	content, err := os.ReadFile(claude.UserConfigPath(home))
	if err != nil {
		t.Fatalf("ReadFile(user registry) error = %v", err)
	}
	if !strings.Contains(string(content), absPath) {
		t.Fatalf("absolute command path %q was lost after second Inject(); got:\n%s", absPath, string(content))
	}
	_ = first // first result not the focus of this test
}

func TestInjectClaudePreservesUnmanagedLegacyShapes(t *testing.T) {
	tests := []struct {
		name    string
		content []byte
	}{
		{"command array", []byte(`{"command":["/usr/local/bin/engram"],"args":["mcp","--tools=agent"]}`)},
		{"bare args", []byte(`{"command":"/usr/local/bin/engram","args":["mcp"]}`)},
		{"extra semantics", []byte(`{"command":"/usr/local/bin/engram","args":["mcp","--tools=agent"],"env":{"CUSTOM":"1"}}`)},
		{"custom command", []byte(`{"command":"custom-engram","args":["mcp","--tools=agent"]}`)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			legacyPath := filepath.Join(home, ".claude", "mcp", "engram.json")
			if err := os.MkdirAll(filepath.Dir(legacyPath), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(legacyPath, tt.content, 0o640); err != nil {
				t.Fatal(err)
			}
			if _, err := Inject(home, claudeAdapter()); err != nil {
				t.Fatalf("Inject() error = %v", err)
			}
			got, err := os.ReadFile(legacyPath)
			if err != nil || !bytes.Equal(got, tt.content) {
				t.Fatalf("unmanaged legacy config changed: got=%q error=%v", got, err)
			}
		})
	}
}

func TestInjectClaudeMigratesCellarCommandToStablePath(t *testing.T) {
	home := t.TempDir()

	mockEngramLookPath(t, "/usr/local/bin/engram", "")

	mcpPath := filepath.Join(home, ".claude", "mcp", "engram.json")
	if err := os.MkdirAll(filepath.Dir(mcpPath), 0o755); err != nil {
		t.Fatalf("MkdirAll error = %v", err)
	}
	setupContent := []byte(`{
  "command": "/usr/local/Cellar/engram/1.14.1/bin/engram",
  "args": ["mcp", "--tools=agent"]
}
`)
	if err := os.WriteFile(mcpPath, setupContent, 0o644); err != nil {
		t.Fatalf("WriteFile(engram.json) error = %v", err)
	}

	result, err := Inject(home, claudeAdapter())
	if err != nil {
		t.Fatalf("Inject() error = %v", err)
	}
	if !result.Changed {
		t.Fatalf("Inject() changed = false; expected Cellar command migration")
	}

	registryPath := claude.UserConfigPath(home)
	content, err := os.ReadFile(registryPath)
	if err != nil {
		t.Fatalf("ReadFile(user registry) error = %v", err)
	}
	text := string(content)
	if strings.Contains(text, "/Cellar/") {
		t.Fatalf("engram.json still contains versioned Homebrew Cellar path; got:\n%s", text)
	}
	if !strings.Contains(text, "/usr/local/bin/engram") {
		t.Fatalf("engram.json did not migrate to stable Homebrew symlink; got:\n%s", text)
	}
	assertArgsHaveToolsAgent(t, registryPath)
}

// ─── Codex multi-agent config injection tests ────────────────────────────────

// ─── Absolute path resolution tests ──────────────────────────────────────────

// mockEngramLookPath sets EngramLookPath to a mock and restores it after the test.
func mockEngramLookPath(t *testing.T, result string, errMsg string) {
	t.Helper()
	orig := EngramLookPath
	EngramLookPath = func(string) (string, error) {
		if errMsg != "" {
			return "", fmt.Errorf("%s", errMsg)
		}
		return result, nil
	}
	t.Cleanup(func() { EngramLookPath = orig })
}

func writeFile(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll(%q) error = %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile(%q) error = %v", path, err)
	}
}

func readJSONFile(t *testing.T, path string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%q) error = %v", path, err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("Unmarshal(%q) error = %v; content:\n%s", path, err, raw)
	}
	return parsed
}

func nestedValue(t *testing.T, root map[string]any, path ...string) (any, bool) {
	t.Helper()
	var current any = root
	for _, key := range path {
		object, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		current, ok = object[key]
		if !ok {
			return nil, false
		}
	}
	return current, true
}

func assertNestedString(t *testing.T, root map[string]any, want string, path ...string) {
	t.Helper()
	got, ok := nestedValue(t, root, path...)
	if !ok {
		t.Fatalf("missing JSON path %v in %#v", path, root)
	}
	if got != want {
		t.Fatalf("JSON path %v = %#v, want %q", path, got, want)
	}
}

func assertNestedStrings(t *testing.T, root map[string]any, want []string, path ...string) {
	t.Helper()
	got, ok := nestedValue(t, root, path...)
	if !ok {
		t.Fatalf("missing JSON path %v in %#v", path, root)
	}
	items, ok := got.([]any)
	if !ok {
		t.Fatalf("JSON path %v = %#v, want string array", path, got)
	}
	if len(items) != len(want) {
		t.Fatalf("JSON path %v length = %d, want %d (%#v)", path, len(items), len(want), got)
	}
	for i, wantItem := range want {
		if items[i] != wantItem {
			t.Fatalf("JSON path %v[%d] = %#v, want %q", path, i, items[i], wantItem)
		}
	}
}

func assertNestedMissing(t *testing.T, root map[string]any, path ...string) {
	t.Helper()
	if got, ok := nestedValue(t, root, path...); ok {
		t.Fatalf("JSON path %v present = %#v, want missing", path, got)
	}
}

// TestEngramInjectUsesAbsolutePathWhenAvailable verifies that when engram is
// resolvable on PATH, its absolute path is written into the MCP config file
// for agents that use StrategyMCPConfigFile (e.g. Windsurf).
func TestEngramInjectUsesAbsolutePathWhenAvailable(t *testing.T) {
	home := t.TempDir()

	absPath := "/usr/local/bin/engram"
	mockEngramLookPath(t, absPath, "")

	windsurfAdapter, err := agents.NewAdapter("windsurf")
	if err != nil {
		t.Fatalf("NewAdapter(windsurf) error = %v", err)
	}

	result, injectErr := Inject(home, windsurfAdapter)
	if injectErr != nil {
		t.Fatalf("Inject(windsurf) error = %v", injectErr)
	}
	if !result.Changed {
		t.Fatalf("Inject(windsurf) changed = false")
	}

	mcpPath := windsurfAdapter.MCPConfigPath(home, "engram")
	content, readErr := os.ReadFile(mcpPath)
	if readErr != nil {
		t.Fatalf("ReadFile(%q) error = %v", mcpPath, readErr)
	}

	// Parse and validate the command field contains the absolute path.
	var parsed map[string]any
	if err := json.Unmarshal(content, &parsed); err != nil {
		t.Fatalf("Unmarshal(%q) error = %v", mcpPath, err)
	}

	mcpServersRaw, ok := parsed["mcpServers"]
	if !ok {
		t.Fatalf("mcp_config.json missing mcpServers key; got:\n%s", content)
	}
	mcpServers, ok := mcpServersRaw.(map[string]any)
	if !ok {
		t.Fatalf("mcpServers has unexpected type: %T", mcpServersRaw)
	}
	engramServerRaw, ok := mcpServers["engram"]
	if !ok {
		t.Fatalf("mcpServers missing engram entry; got:\n%s", content)
	}
	engramServer, ok := engramServerRaw.(map[string]any)
	if !ok {
		t.Fatalf("engram server has unexpected type: %T", engramServerRaw)
	}

	cmd, _ := engramServer["command"].(string)
	if cmd != absPath {
		t.Fatalf("mcp_config.json command = %q, want absolute path %q", cmd, absPath)
	}
}

// TestEngramInjectFallsBackToRelativeWhenNotFound verifies that when engram
// cannot be resolved on PATH, the config falls back to the relative "engram"
// command string.
func TestEngramInjectFallsBackToRelativeWhenNotFound(t *testing.T) {
	home := t.TempDir()

	mockEngramLookPath(t, "", "not found")

	windsurfAdapter, err := agents.NewAdapter("windsurf")
	if err != nil {
		t.Fatalf("NewAdapter(windsurf) error = %v", err)
	}

	result, injectErr := Inject(home, windsurfAdapter)
	if injectErr != nil {
		t.Fatalf("Inject(windsurf) error = %v", injectErr)
	}
	if !result.Changed {
		t.Fatalf("Inject(windsurf) changed = false")
	}

	mcpPath := windsurfAdapter.MCPConfigPath(home, "engram")
	content, readErr := os.ReadFile(mcpPath)
	if readErr != nil {
		t.Fatalf("ReadFile(%q) error = %v", mcpPath, readErr)
	}

	text := string(content)
	if !strings.Contains(text, `"command": "engram"`) {
		t.Fatalf("mcp_config.json should use relative fallback 'engram'; got:\n%s", text)
	}
}

func TestQwenEngramIdempotency(t *testing.T) {
	orig := EngramLookPath
	t.Cleanup(func() { EngramLookPath = orig })

	homeDir := t.TempDir()
	adapter := qwenAdapter()
	settingsPath := adapter.SettingsPath(homeDir)

	if err := os.MkdirAll(filepath.Dir(settingsPath), 0755); err != nil {
		t.Fatal(err)
	}

	EngramLookPath = func(string) (string, error) {
		return "", os.ErrNotExist
	}

	_, err := Inject(homeDir, adapter)
	if err != nil {
		t.Fatalf("First injection failed: %v", err)
	}

	content1, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatal(err)
	}

	// Simulate engram being found later (e.g. after go install or manual install)
	absPath := "/usr/local/bin/engram"
	EngramLookPath = func(string) (string, error) {
		return absPath, nil
	}

	_, err = Inject(homeDir, adapter)
	if err != nil {
		t.Fatalf("Second injection failed: %v", err)
	}

	content2, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatal(err)
	}

	if string(content1) != string(content2) {
		t.Errorf("Idempotency failure! Settings changed between runs despite engram command being stable-relative.\nRun 1:\n%s\nRun 2:\n%s", string(content1), string(content2))
	}
}

func TestInjectOpenClawMergesEngramIntoMCPServersPreservingStdioAndRemoteFields(t *testing.T) {
	mockEngramLookPath(t, "engram", "")

	home := t.TempDir()
	adapter := openclawAdapter()
	configPath := adapter.SettingsPath(home)
	if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}

	existing := `{
  "mcp": {
    "sessionIdleTtlMs": 120000,
    "servers": {
      "filesystem": {
        "command": "npx",
        "args": ["-y", "@modelcontextprotocol/server-filesystem"],
        "env": {"ROOT": "/workspace"},
        "unknownStdioField": true
      },
      "linear": {
        "url": "https://mcp.linear.app/sse",
        "transport": "sse",
        "headers": {"Authorization": "Bearer existing-token"},
        "unknownRemoteField": "preserve-me"
      }
    }
  },
  "theme": "kanagawa"
}`
	if err := os.WriteFile(configPath, []byte(existing), 0o644); err != nil {
		t.Fatalf("WriteFile(openclaw.json) error = %v", err)
	}

	result, err := Inject(home, adapter)
	if err != nil {
		t.Fatalf("Inject(openclaw) error = %v", err)
	}
	if !result.Changed {
		t.Fatal("Inject(openclaw) changed = false")
	}

	content, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("ReadFile(openclaw.json) error = %v", err)
	}
	root := unmarshalObjectForTest(t, content)
	mcp := objectAtForTest(t, root, "mcp")
	if got := mcp["sessionIdleTtlMs"]; got != float64(120000) {
		t.Fatalf("mcp.sessionIdleTtlMs = %v, want preserved 120000", got)
	}
	servers := objectAtForTest(t, mcp, "servers")

	filesystem := objectAtForTest(t, servers, "filesystem")
	if got := filesystem["command"]; got != "npx" {
		t.Fatalf("filesystem.command = %v, want npx", got)
	}
	if got := filesystem["unknownStdioField"]; got != true {
		t.Fatalf("filesystem.unknownStdioField = %v, want true", got)
	}
	args, ok := filesystem["args"].([]any)
	if !ok || len(args) != 2 || args[1] != "@modelcontextprotocol/server-filesystem" {
		t.Fatalf("filesystem.args = %#v, want preserved stdio args", filesystem["args"])
	}

	linear := objectAtForTest(t, servers, "linear")
	if got := linear["url"]; got != "https://mcp.linear.app/sse" {
		t.Fatalf("linear.url = %v, want preserved remote url", got)
	}
	if got := linear["transport"]; got != "sse" {
		t.Fatalf("linear.transport = %v, want sse", got)
	}
	headers := objectAtForTest(t, linear, "headers")
	if got := headers["Authorization"]; got != "Bearer existing-token" {
		t.Fatalf("linear Authorization header = %v, want preserved token", got)
	}
	if got := linear["unknownRemoteField"]; got != "preserve-me" {
		t.Fatalf("linear.unknownRemoteField = %v, want preserve-me", got)
	}

	engram := objectAtForTest(t, servers, "engram")
	if got := engram["command"]; got != "engram" {
		t.Fatalf("engram.command = %v, want engram", got)
	}
	engramArgs, ok := engram["args"].([]any)
	if !ok || len(engramArgs) != 2 || engramArgs[0] != "mcp" || engramArgs[1] != "--tools=agent" {
		t.Fatalf("engram.args = %#v, want [mcp --tools=agent]", engram["args"])
	}
	if _, hasMCPServers := root["mcpServers"]; hasMCPServers {
		t.Fatal("OpenClaw config must use mcp.servers, not top-level mcpServers")
	}
}

func TestInjectOpenClawHandlesJSON5ConfigAndMissingConfigPath(t *testing.T) {
	t.Run("preserves JSON5 compatible config content as normalized JSON", func(t *testing.T) {
		home := t.TempDir()
		adapter := openclawAdapter()
		configPath := adapter.SettingsPath(home)
		if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
			t.Fatalf("MkdirAll() error = %v", err)
		}

		existing := `{
  // OpenClaw user config with JSON5-style comments.
  "ui": {
    "theme": "kanagawa", // trailing comma survives via normalization
  },
  "mcp": {
    "servers": {
      "remoteDocs": {
        "url": "https://docs.example/mcp",
        "transport": "http",
      },
    },
  },
}`
		if err := os.WriteFile(configPath, []byte(existing), 0o644); err != nil {
			t.Fatalf("WriteFile(openclaw.json) error = %v", err)
		}

		if _, err := Inject(home, adapter); err != nil {
			t.Fatalf("Inject(openclaw) error = %v", err)
		}

		content, err := os.ReadFile(configPath)
		if err != nil {
			t.Fatalf("ReadFile(openclaw.json) error = %v", err)
		}
		root := unmarshalObjectForTest(t, content)
		ui := objectAtForTest(t, root, "ui")
		if got := ui["theme"]; got != "kanagawa" {
			t.Fatalf("ui.theme = %v, want preserved kanagawa", got)
		}
		servers := objectAtForTest(t, objectAtForTest(t, root, "mcp"), "servers")
		remoteDocs := objectAtForTest(t, servers, "remoteDocs")
		if got := remoteDocs["transport"]; got != "http" {
			t.Fatalf("remoteDocs.transport = %v, want preserved http", got)
		}
		if _, ok := servers["engram"]; !ok {
			t.Fatal("mcp.servers.engram missing after JSON5 merge")
		}
	})

	t.Run("creates canonical OpenClaw config when missing", func(t *testing.T) {
		home := t.TempDir()
		adapter := openclawAdapter()
		configPath := filepath.Join(home, ".openclaw", "openclaw.json")

		if _, err := os.Stat(configPath); !os.IsNotExist(err) {
			t.Fatalf("expected missing OpenClaw config before inject, got err=%v", err)
		}
		if _, err := Inject(home, adapter); err != nil {
			t.Fatalf("Inject(openclaw) error = %v", err)
		}
		content, err := os.ReadFile(configPath)
		if err != nil {
			t.Fatalf("ReadFile(created openclaw.json) error = %v", err)
		}
		servers := objectAtForTest(t, objectAtForTest(t, unmarshalObjectForTest(t, content), "mcp"), "servers")
		if _, ok := servers["engram"]; !ok {
			t.Fatal("created OpenClaw config missing mcp.servers.engram")
		}
	})
}

func TestInjectOpenClawWritesEngramProtocolToWorkspaceAgentsOnly(t *testing.T) {
	workspace := t.TempDir()
	adapter := openclawAdapter()
	toolsPath := filepath.Join(workspace, "TOOLS.md")
	if err := os.WriteFile(toolsPath, []byte("# Tool guidance\n\nUser-owned tool notes.\n"), 0o644); err != nil {
		t.Fatalf("WriteFile(TOOLS.md) error = %v", err)
	}

	first, err := Inject(workspace, adapter)
	if err != nil {
		t.Fatalf("Inject(openclaw) first error = %v", err)
	}
	if !first.Changed {
		t.Fatal("Inject(openclaw) first changed = false")
	}

	agentsPath := filepath.Join(workspace, "AGENTS.md")
	agentsContent, err := os.ReadFile(agentsPath)
	if err != nil {
		t.Fatalf("ReadFile(AGENTS.md) error = %v", err)
	}
	agentsText := string(agentsContent)
	for _, want := range []string{
		"<!-- gentle-ai:engram-protocol -->",
		"<!-- /gentle-ai:engram-protocol -->",
		"mem_save",
	} {
		if !strings.Contains(agentsText, want) {
			t.Fatalf("OpenClaw AGENTS.md missing Engram protocol content %q; got:\n%s", want, agentsText)
		}
	}
	if _, err := os.Stat(filepath.Join(workspace, ".openclaw", "AGENTS.md")); !os.IsNotExist(err) {
		t.Fatalf("OpenClaw Engram injection must not write global .openclaw/AGENTS.md; stat err=%v", err)
	}

	toolsContent, err := os.ReadFile(toolsPath)
	if err != nil {
		t.Fatalf("ReadFile(TOOLS.md) error = %v", err)
	}
	toolsText := string(toolsContent)
	if strings.Contains(toolsText, "gentle-ai:engram-protocol") || strings.Contains(toolsText, "mem_save") {
		t.Fatalf("TOOLS.md must not receive Engram protocol sections; got:\n%s", toolsText)
	}
	if !strings.Contains(toolsText, "User-owned tool notes.") {
		t.Fatalf("TOOLS.md user content was modified; got:\n%s", toolsText)
	}

	second, err := Inject(workspace, adapter)
	if err != nil {
		t.Fatalf("Inject(openclaw) second error = %v", err)
	}
	if second.Changed {
		t.Fatal("OpenClaw Engram injection should be idempotent")
	}
	updated, err := os.ReadFile(agentsPath)
	if err != nil {
		t.Fatalf("ReadFile(AGENTS.md) second error = %v", err)
	}
	if count := strings.Count(string(updated), "<!-- gentle-ai:engram-protocol -->"); count != 1 {
		t.Fatalf("AGENTS.md has %d Engram protocol markers, want exactly 1", count)
	}
}

func TestInjectOpenClawRejectsAmbiguousWorkspacePath(t *testing.T) {
	cwd := t.TempDir()
	t.Chdir(cwd)

	result, err := Inject("", openclawAdapter())
	if err == nil {
		t.Fatalf("Inject(openclaw, empty workspace) error = nil, want deterministic ambiguity error; result=%+v", result)
	}
	if _, statErr := os.Stat(filepath.Join(cwd, ".openclaw", "openclaw.json")); !os.IsNotExist(statErr) {
		t.Fatalf("ambiguous OpenClaw workspace must not create relative config; stat err=%v", statErr)
	}
	if _, statErr := os.Stat(filepath.Join(cwd, "AGENTS.md")); !os.IsNotExist(statErr) {
		t.Fatalf("ambiguous OpenClaw workspace must not create relative AGENTS.md; stat err=%v", statErr)
	}
}

func unmarshalObjectForTest(t *testing.T, content []byte) map[string]any {
	t.Helper()
	var root map[string]any
	if err := json.Unmarshal(content, &root); err != nil {
		t.Fatalf("Unmarshal JSON error = %v; content:\n%s", err, content)
	}
	return root
}

func objectAtForTest(t *testing.T, root map[string]any, key string) map[string]any {
	t.Helper()
	value, ok := root[key]
	if !ok {
		t.Fatalf("missing object key %q in %#v", key, root)
	}
	object, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("key %q has type %T, want object", key, value)
	}
	return object
}

// TestInjectEngramHermesYAMLOverlay verifies that Inject writes the engram MCP
// server block under mcp_servers: in ~/.hermes/config.yaml (StrategyMergeIntoYAML),
// and that a second call is idempotent (Changed=false).
func TestInjectEngramHermesYAMLOverlay(t *testing.T) {
	home := t.TempDir()
	SetLookPathForTest(t, "engram", "")

	result, err := Inject(home, hermesAdapter())
	if err != nil {
		t.Fatalf("Inject(hermes) error = %v", err)
	}
	if !result.Changed {
		t.Fatal("Inject(hermes) first run: changed = false, want true")
	}

	configPath := filepath.Join(system.HermesConfigDir(home), "config.yaml")
	content, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("ReadFile(config.yaml) error = %v", err)
	}
	text := string(content)

	if !strings.Contains(text, "mcp_servers:") {
		t.Fatal("config.yaml missing mcp_servers: key")
	}
	if !strings.Contains(text, "  engram:") {
		t.Fatal("config.yaml missing engram: entry under mcp_servers:")
	}
	if !strings.Contains(text, "--tools=agent") {
		t.Fatal("config.yaml missing --tools=agent in engram args")
	}

	// Second call must be idempotent.
	second, err := Inject(home, hermesAdapter())
	if err != nil {
		t.Fatalf("Inject(hermes) second error = %v", err)
	}
	if second.Changed {
		t.Fatal("Inject(hermes) second run changed = true (not idempotent)")
	}
}

// TestEngramYAMLCommandRecoveryCustomPath verifies that a custom absolute
// engram command already in config.yaml is preserved (not clobbered) on re-run.
func TestEngramYAMLCommandRecoveryCustomPath(t *testing.T) {
	home := t.TempDir()
	SetLookPathForTest(t, "engram", "")

	configPath := filepath.Join(system.HermesConfigDir(home), "config.yaml")
	if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}

	// Write a config.yaml with a custom absolute engram command.
	prior := "mcp_servers:\n  engram:\n    command: /custom/path/engram\n    args:\n      - mcp\n      - --tools=agent\n"
	if err := os.WriteFile(configPath, []byte(prior), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	_, err := Inject(home, hermesAdapter())
	if err != nil {
		t.Fatalf("Inject(hermes) error = %v", err)
	}

	content, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	text := string(content)
	if !strings.Contains(text, "/custom/path/engram") {
		t.Fatalf("config.yaml clobbered custom engram command; got:\n%s", text)
	}
}

// TestEngramYAMLCommandRecoveryVersionedCellar verifies that a versioned Homebrew
// cellar path is stabilized to the bare "engram" command on re-run.
func TestEngramYAMLCommandRecoveryVersionedCellar(t *testing.T) {
	home := t.TempDir()
	SetLookPathForTest(t, "engram", "")

	configPath := filepath.Join(system.HermesConfigDir(home), "config.yaml")
	if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}

	// Write a config.yaml with a versioned Cellar engram path.
	prior := "mcp_servers:\n  engram:\n    command: /opt/homebrew/Cellar/engram/1.2.3/bin/engram\n    args:\n      - mcp\n      - --tools=agent\n"
	if err := os.WriteFile(configPath, []byte(prior), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	_, err := Inject(home, hermesAdapter())
	if err != nil {
		t.Fatalf("Inject(hermes) error = %v", err)
	}

	content, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	text := string(content)
	// Versioned cellar path must be stabilized — the versioned path should not remain.
	if strings.Contains(text, "/Cellar/engram/") {
		t.Fatalf("config.yaml retained versioned Cellar path after stabilization; got:\n%s", text)
	}
	// And it must be stabilized to the bare "engram" command.
	if !strings.Contains(text, "command: engram") {
		t.Fatalf("config.yaml did not stabilize to bare \"engram\" command; got:\n%s", text)
	}
}

// TestEngramYAMLCommandRecoveryAbsent verifies that when no prior engram entry
// exists in config.yaml, the stable "engram" fallback is written.
func TestEngramYAMLCommandRecoveryAbsent(t *testing.T) {
	home := t.TempDir()
	SetLookPathForTest(t, "engram", "")

	result, err := Inject(home, hermesAdapter())
	if err != nil {
		t.Fatalf("Inject(hermes) error = %v", err)
	}
	if !result.Changed {
		t.Fatal("Inject(hermes) changed = false")
	}

	configPath := filepath.Join(system.HermesConfigDir(home), "config.yaml")
	content, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	text := string(content)
	if !strings.Contains(text, "command: engram") {
		t.Fatalf("expected 'command: engram' fallback when no prior entry; got:\n%s", text)
	}
}

// TestEngramYAMLCommandRecoveryListShape verifies that a YAML list-shaped command
// (command: - /path/engram) has its first element recovered correctly.
func TestEngramYAMLCommandRecoveryListShape(t *testing.T) {
	home := t.TempDir()
	SetLookPathForTest(t, "engram", "")

	configPath := filepath.Join(system.HermesConfigDir(home), "config.yaml")
	if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}

	// Write a config.yaml with command as a YAML list.
	prior := "mcp_servers:\n  engram:\n    command:\n      - /absolute/path/engram\n    args:\n      - mcp\n      - --tools=agent\n"
	if err := os.WriteFile(configPath, []byte(prior), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	_, err := Inject(home, hermesAdapter())
	if err != nil {
		t.Fatalf("Inject(hermes) error = %v", err)
	}

	content, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	text := string(content)
	// The list first element (/absolute/path/engram) should be recovered and preserved.
	if !strings.Contains(text, "/absolute/path/engram") {
		t.Fatalf("list-shaped command first element not recovered; got:\n%s", text)
	}
}

// ---------------------------------------------------------------------------
// Decision 1 per-adapter slim/full selection matrix (16 adapters).
// ---------------------------------------------------------------------------

// aboveFloorVersion is a version comfortably above the v1.4.0 gate (matches
// the live evidence cited in design.md Decision 1: engram 1.18.0).
const aboveFloorVersion = "1.18.0"

// TestProtocolForSelectsSlimOrFullPerDecision1Matrix is the 16-row table test
// required by task 1.2: Claude Code -> slim (gated on engram >= v1.4.0), all
// other adapters with a setup slug or system-prompt surface -> full. Pi is
// covered separately below since it never renders protocol text at all
// (existing MCP-only precedent, unchanged by this change).
func TestProtocolForSelectsSlimOrFullPerDecision1Matrix(t *testing.T) {
	tests := []struct {
		agent    model.AgentID
		wantSlim bool
	}{
		{model.AgentClaudeCode, true},
		{model.AgentKilocode, false},
		{model.AgentWindsurf, false},
		{model.AgentQwenCode, false},
		{model.AgentCursor, false},
		{model.AgentVSCodeCopilot, false},
		{model.AgentKiroIDE, false},
		{model.AgentKimi, false},
		{model.AgentTrae, false},
		{model.AgentHermes, false},
		{model.AgentGitHubCopilotCLI, false},
		{model.AgentOpenClaw, false},
	}

	if len(tests) != 12 {
		t.Fatalf("expected 12 adapters in the Decision 1 matrix, got %d", len(tests))
	}

	slim := protocolSlim()
	full := protocolFull()

	for _, tt := range tests {
		t.Run(string(tt.agent), func(t *testing.T) {
			got := protocolFor(tt.agent, InjectOptions{Version: aboveFloorVersion})
			want := full
			if tt.wantSlim {
				want = slim
			}
			if got != want {
				gotKind, wantKind := "full", "full"
				if got == slim {
					gotKind = "slim"
				}
				if tt.wantSlim {
					wantKind = "slim"
				}
				t.Fatalf("protocolFor(%s, above-floor version) = %s section, want %s section", tt.agent, gotKind, wantKind)
			}
		})
	}
}

func TestProtocolForVersionGateBoundary(t *testing.T) {
	tests := []struct {
		name     string
		version  string
		wantSlim bool
	}{
		{"below floor", "1.3.9", false},
		{"unknown/unparseable version", "not-a-version", false},
		{"empty version (VerifyVersion failed)", "", false},
		{"exact floor v1.4.0 (inclusive boundary)", "1.4.0", true},
		{"above floor", aboveFloorVersion, true},
	}

	slim := protocolSlim()
	full := protocolFull()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := protocolFor(model.AgentClaudeCode, InjectOptions{Version: tt.version})
			want := full
			if tt.wantSlim {
				want = slim
			}
			if got != want {
				t.Fatalf("protocolFor(claude-code, version=%q) did not match expected section (wantSlim=%v)", tt.version, tt.wantSlim)
			}
		})
	}
}

// TestInjectWithOptionsThreadsVersionIntoClaudeSlimSelection is the
// integration-level counterpart of the boundary test above: it exercises the
// full InjectWithOptions -> CLAUDE.md write path and asserts the rendered
// section flips from full to slim once InjectOptions.Version crosses the
// v1.4.0 floor.
func TestInjectWithOptionsThreadsVersionIntoClaudeSlimSelection(t *testing.T) {
	belowFloorHome := t.TempDir()
	if _, err := InjectWithOptions(belowFloorHome, claudeAdapter(), InjectOptions{Version: "1.3.9"}); err != nil {
		t.Fatalf("InjectWithOptions(claude, below floor) error = %v", err)
	}
	belowContent, err := os.ReadFile(filepath.Join(belowFloorHome, ".claude", "CLAUDE.md"))
	if err != nil {
		t.Fatalf("ReadFile(CLAUDE.md) error = %v", err)
	}
	if !strings.Contains(string(belowContent), "needs_review") {
		t.Fatal("below-floor version must render the FULL section (expected 'needs_review' from full text)")
	}

	aboveFloorHome := t.TempDir()
	if _, err := InjectWithOptions(aboveFloorHome, claudeAdapter(), InjectOptions{Version: aboveFloorVersion}); err != nil {
		t.Fatalf("InjectWithOptions(claude, above floor) error = %v", err)
	}
	aboveContent, err := os.ReadFile(filepath.Join(aboveFloorHome, ".claude", "CLAUDE.md"))
	if err != nil {
		t.Fatalf("ReadFile(CLAUDE.md) error = %v", err)
	}
	if strings.Contains(string(aboveContent), "needs_review") {
		t.Fatal("above-floor version must render the SLIM section (must not contain full-only 'needs_review' text)")
	}
	if !strings.Contains(string(aboveContent), "SessionStart hook") {
		t.Fatal("above-floor version must render the SLIM section with its pointer to the full protocol location")
	}
}

// TestInjectWithOptionsReInjectConvergesFullToSlimAndBack is the spec
// scenario "Re-inject converges to target state" (Idempotent injection and
// clean uninstall across upgrades): a previously-injected full section MUST
// converge to slim (and vice versa) via the existing marker-based mechanism
// when the target verdict changes across two Inject calls, without
// duplicating or corrupting markers.
func TestInjectWithOptionsReInjectConvergesFullToSlimAndBack(t *testing.T) {
	home := t.TempDir()
	claudeMDPath := filepath.Join(home, ".claude", "CLAUDE.md")

	// 1. Full (below-floor / unknown version — safe default).
	if _, err := InjectWithOptions(home, claudeAdapter(), InjectOptions{}); err != nil {
		t.Fatalf("InjectWithOptions(full) error = %v", err)
	}
	afterFull, err := os.ReadFile(claudeMDPath)
	if err != nil {
		t.Fatalf("ReadFile(CLAUDE.md) error = %v", err)
	}
	if !strings.Contains(string(afterFull), "needs_review") {
		t.Fatalf("expected FULL section after first inject; got:\n%s", afterFull)
	}
	if n := strings.Count(string(afterFull), "<!-- gentle-ai:engram-protocol -->"); n != 1 {
		t.Fatalf("expected exactly 1 open marker after first inject, got %d", n)
	}

	// 2. Re-inject with an above-floor version — MUST converge to slim, in
	// place, no duplicate markers.
	if _, err := InjectWithOptions(home, claudeAdapter(), InjectOptions{Version: aboveFloorVersion}); err != nil {
		t.Fatalf("InjectWithOptions(slim) error = %v", err)
	}
	afterSlim, err := os.ReadFile(claudeMDPath)
	if err != nil {
		t.Fatalf("ReadFile(CLAUDE.md) error = %v", err)
	}
	if strings.Contains(string(afterSlim), "needs_review") {
		t.Fatalf("expected SLIM section after re-inject with above-floor version; got:\n%s", afterSlim)
	}
	if !strings.Contains(string(afterSlim), "SessionStart hook") {
		t.Fatalf("expected SLIM pointer content after re-inject; got:\n%s", afterSlim)
	}
	if n := strings.Count(string(afterSlim), "<!-- gentle-ai:engram-protocol -->"); n != 1 {
		t.Fatalf("expected exactly 1 open marker after re-inject to slim (no duplication), got %d", n)
	}
	if n := strings.Count(string(afterSlim), "<!-- /gentle-ai:engram-protocol -->"); n != 1 {
		t.Fatalf("expected exactly 1 close marker after re-inject to slim (no duplication), got %d", n)
	}

	// 3. Re-inject back to full — MUST converge back, still no duplication.
	if _, err := InjectWithOptions(home, claudeAdapter(), InjectOptions{}); err != nil {
		t.Fatalf("InjectWithOptions(back to full) error = %v", err)
	}
	afterBackToFull, err := os.ReadFile(claudeMDPath)
	if err != nil {
		t.Fatalf("ReadFile(CLAUDE.md) error = %v", err)
	}
	if !strings.Contains(string(afterBackToFull), "needs_review") {
		t.Fatalf("expected FULL section after re-inject back to full; got:\n%s", afterBackToFull)
	}
	if n := strings.Count(string(afterBackToFull), "<!-- gentle-ai:engram-protocol -->"); n != 1 {
		t.Fatalf("expected exactly 1 open marker after re-inject back to full (no duplication), got %d", n)
	}
}
