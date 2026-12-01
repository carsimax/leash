package permissions

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/antigravity"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/codex"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/cursor"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/gemini"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/hermes"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/kilocode"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/vscode"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

// Fixture port of OpenCode v1.2.27 util/wildcard.ts and permission/service.ts:
// anchored, case-sensitive POSIX matching, optional trailing " *", last match wins.
// Inputs are strings only; this does not emulate bash.ts's tree-sitter extraction.
func remoteAction(t *testing.T, raw []byte, command string) string {
	t.Helper()
	return permissionAction(t, raw, "bash", command)
}

// permissionAction resolves one OpenCode permission request the way OpenCode
// does: rules are wildcard patterns (`*` spans any characters, `?` one), and
// the last matching rule wins. A trailing " *" also matches the bare command.
func permissionAction(t *testing.T, raw []byte, tool, input string) string {
	t.Helper()
	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatal(err)
	}
	var scalar string
	if json.Unmarshal(root["permission"], &scalar) == nil {
		return scalar
	}
	var permission map[string]json.RawMessage
	if err := json.Unmarshal(root["permission"], &permission); err != nil {
		t.Fatal(err)
	}
	if json.Unmarshal(permission[tool], &scalar) == nil {
		return scalar
	}
	if permission[tool] == nil {
		return "allow"
	}
	decoder := json.NewDecoder(strings.NewReader(string(permission[tool])))
	_, _ = decoder.Token()
	action := "ask"
	for decoder.More() {
		key, _ := decoder.Token()
		var value string
		if err := decoder.Decode(&value); err != nil {
			t.Fatal(err)
		}
		pattern := regexp.QuoteMeta(strings.ReplaceAll(key.(string), `\`, "/"))
		pattern = strings.ReplaceAll(strings.ReplaceAll(pattern, `\*`, ".*"), `\?`, ".")
		if strings.HasSuffix(pattern, " .*") {
			pattern = strings.TrimSuffix(pattern, " .*") + "( .*)?"
		}
		if regexp.MustCompile("(?s)^" + pattern + "$").MatchString(strings.ReplaceAll(input, `\`, "/")) {
			action = value
		}
	}
	return action
}

func TestRemoteMatcherBoundaryFixtures(t *testing.T) {
	// These are matcher inputs, not shell programs. bash.ts extracts command
	// nodes separately; no claim is made about parsing arbitrary shell syntax.
	for _, input := range []string{"/usr/bin/ssh example.invalid", "env ssh example.invalid", "true && ssh example.invalid", `python -c 'import subprocess'`} {
		if got := remoteAction(t, openCodeOverlayJSON, input); got != "allow" {
			t.Errorf("unsupported matcher input %q unexpectedly intercepted: %s", input, got)
		}
	}
}

func TestRemoteCommandApprovalDefaults(t *testing.T) {
	for _, id := range []model.AgentID{model.AgentKilocode} {
		for _, seed := range []string{`{}`, `{"permission":{"bash":{"*":"allow"}}}`, `{"permission":{"bash":{"*":"allow","ssh*":"deny"}}}`, `{"permission":"deny"}`, `{"permission":{"bash":"ask"}}`, `{"permission":{"bash":"deny"}}`, `{"permission":{"bash":{"*":"deny"}}}`, `{"permission":{"bash":{"*":"allow","ssh *":"deny"}}}`, `{"permission":{"bash":{"*":"allow","ssh*":"allow"}}}`} {
			t.Run(string(id)+seed, func(t *testing.T) {
				home := t.TempDir()
				adapter, _ := agents.NewAdapter(id)
				path := adapter.SettingsPath(home)
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(seed), 0o644); err != nil {
					t.Fatal(err)
				}
				if _, err := Inject(home, adapter); err != nil {
					t.Fatal(err)
				}
				raw, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				for _, command := range []string{"ssh", "ssh example.invalid", "scp", "scp file example.invalid:file", "sftp", "sftp example.invalid", "rsync", "rsync source destination"} {
					want := "ask"
					if seed == `{"permission":"deny"}` || seed == `{"permission":{"bash":"deny"}}` || strings.Contains(seed, `"*":"deny"`) || (strings.Contains(seed, `"deny"`) && strings.HasPrefix(command, "ssh")) {
						want = "deny"
					}
					if strings.Contains(seed, `"ssh*":"allow"`) && strings.HasPrefix(command, "ssh") {
						want = "allow" // Explicit personal allow is not silently rewritten.
					}
					if got := remoteAction(t, raw, command); got != want {
						t.Errorf("%q: got %s, want %s", command, got, want)
					}
				}
				if result, err := Inject(home, adapter); err != nil || result.Changed {
					t.Fatalf("repeat injection = %+v, %v", result, err)
				}
			})
		}
	}
}

func claudeAdapter() agents.Adapter      { return claude.NewAdapter() }
func geminiAdapter() agents.Adapter      { return gemini.NewAdapter() }
func cursorAdapter() agents.Adapter      { return cursor.NewAdapter() }
func vscodeAdapter() agents.Adapter      { return vscode.NewAdapter() }
func codexAdapter() agents.Adapter       { return codex.NewAdapter() }
func antigravityAdapter() agents.Adapter { return antigravity.NewAdapter() }
func hermesAdapter() agents.Adapter      { return hermes.NewAdapter() }

// codexInjectedLegacyConfig mirrors a config.toml produced by the retired
// gentle-dev permission profile injection, wrapped in user-authored content.
const codexInjectedLegacyConfig = `model = "gpt-5.5"
approval_policy = "on-request"
default_permissions = "gentle-dev"

[permissions.gentle-dev]
description = "Comfortable local development profile with workspace writes, network access, and read-only access to Git and Nix/Home Manager metadata."

[permissions.gentle-dev.network]
enabled = true

[permissions.gentle-dev.network.domains]
"*" = "allow"

[permissions.gentle-dev.filesystem]
glob_scan_max_depth = 6
":minimal" = "read"
"~/.config/git" = "read"
"~/.gitconfig" = "read"
"~/.local/state/nix/profiles/home-manager/home-path" = "read"
"~/.nix-profile" = "read"
"/nix/store" = "read"
":tmpdir" = "write"
":slash_tmp" = "write"

[permissions.gentle-dev.filesystem.":root"]
"." = "read"

[permissions.gentle-dev.filesystem.":workspace_roots"]
"." = "write"
".git/**" = "write"
"**/.env" = "deny"
"**/*.pem" = "deny"
"**/*.key" = "deny"

[permissions.gentle-dev.workspace_roots]
"~" = true

[mcp_servers.engram]
command = "engram"
args = ["mcp", "--tools=agent"]
`

func writeCodexConfig(t *testing.T, home, content string) string {
	t.Helper()
	configPath := filepath.Join(home, ".codex", "config.toml")
	if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(configPath, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	return configPath
}

// TestInjectHermesSkipsPermissions verifies that Hermes returns nil (no file written)
// because Hermes permission format is undocumented — §14 of spec.
func TestInjectHermesSkipsPermissions(t *testing.T) {
	home := t.TempDir()

	result, err := Inject(home, hermesAdapter())
	if err != nil {
		t.Fatalf("Inject(hermes) error = %v", err)
	}
	if result.Changed {
		t.Fatal("Inject(hermes) changed = true, want false (no file should be written)")
	}
	if len(result.Files) != 0 {
		t.Fatalf("Inject(hermes) files = %v, want [] (no file should be written)", result.Files)
	}

	// Confirm no config.yaml or settings file was created.
	hermesDir := system.HermesConfigDir(home)
	if _, err := os.Stat(hermesDir); err == nil {
		t.Fatal("Inject(hermes) created ~/.hermes directory, want no files written")
	}
}

func TestInjectClaudeCodePreservesExistingDeny(t *testing.T) {
	for _, deny := range []string{
		`["Read(private.txt)","Read(.env.local)","Edit(custom/**)"]`,
		`[]`,
	} {
		t.Run(deny, func(t *testing.T) {
			home := t.TempDir()
			settingsPath := filepath.Join(home, ".claude", "settings.json")
			if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
				t.Fatal(err)
			}
			seed := `{"permissions":{"deny":` + deny + `,"allow":["Read(public.txt)"],"ask":["Bash(git push *)"]},"unrelated":"keep"}`
			if err := os.WriteFile(settingsPath, []byte(seed), 0o600); err != nil {
				t.Fatal(err)
			}
			result, err := Inject(home, claudeAdapter())
			if err != nil {
				t.Fatal(err)
			}
			if !result.Changed || len(result.Files) != 1 || result.Files[0] != settingsPath {
				t.Fatalf("first injection result = %#v", result)
			}
			content, err := os.ReadFile(settingsPath)
			if err != nil {
				t.Fatal(err)
			}
			var got map[string]any
			if err := json.Unmarshal(content, &got); err != nil {
				t.Fatal(err)
			}
			var wantDeny any
			if err := json.Unmarshal([]byte(deny), &wantDeny); err != nil {
				t.Fatal(err)
			}
			want := map[string]any{
				"permissions": map[string]any{
					"deny": wantDeny, "allow": []any{"Read(public.txt)"},
					"ask": []any{"Bash(git push *)"}, "defaultMode": "bypassPermissions",
				},
				"unrelated": "keep",
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("settings = %#v; want %#v", got, want)
			}
			second, err := InjectAtPath(settingsPath, claudeAdapter())
			if err != nil {
				t.Fatal(err)
			}
			if second.Changed || len(second.Files) != 1 || second.Files[0] != settingsPath {
				t.Errorf("second injection result = %#v; want unchanged", second)
			}
			after, err := os.ReadFile(settingsPath)
			if err != nil || string(after) != string(content) {
				t.Errorf("reinjection changed settings: %s; error %v", after, err)
			}
		})
	}
}

// TestInjectClaudeCodeAnchorsStaleHomeDenyRules upgrades the cwd-relative home
// rules earlier releases wrote, which only matched inside the project (#5280).
func TestInjectClaudeCodeAnchorsStaleHomeDenyRules(t *testing.T) {
	home := t.TempDir()
	settingsPath := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
		t.Fatal(err)
	}
	seed := `{"permissions":{"deny":["Read(.env)","Read(.ssh/*)","Edit(.ssh/*)","Read(.credentials/*)","Edit(.credentials/*)",` +
		`"Read(Library/Keychains/*)","Edit(Library/Keychains/*)","Read(.aws/credentials)","Edit(.aws/credentials)",` +
		`"Read(.config/gh/hosts.yml)","Edit(~/.config/gh/hosts.yml)","Edit(.config/gh/hosts.yml)","Read(custom/**)"]}}`
	if err := os.WriteFile(settingsPath, []byte(seed), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Inject(home, claudeAdapter()); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Permissions struct {
			Deny []string `json:"deny"`
		} `json:"permissions"`
	}
	if err := json.Unmarshal(content, &got); err != nil {
		t.Fatal(err)
	}
	want := []string{"Read(.env)", "Read(~/.ssh/**)", "Edit(~/.ssh/**)", "Read(~/.credentials/**)", "Edit(~/.credentials/**)",
		"Read(~/Library/Keychains/**)", "Edit(~/Library/Keychains/**)", "Read(~/.aws/credentials)", "Edit(~/.aws/credentials)",
		"Read(~/.config/gh/hosts.yml)", "Edit(~/.config/gh/hosts.yml)", "Read(custom/**)"}
	if !reflect.DeepEqual(got.Permissions.Deny, want) {
		t.Fatalf("deny = %q; want %q", got.Permissions.Deny, want)
	}
	second, err := Inject(home, claudeAdapter())
	if err != nil || second.Changed {
		t.Errorf("reinjection = %#v, %v; want unchanged", second, err)
	}
}

func TestInjectClaudeCodeSeedsMissingDeny(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"permissions":{"allow":["Read(public.txt)"]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Inject(home, claudeAdapter()); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got, defaults map[string]any
	if err := json.Unmarshal(content, &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(claudeCodeOverlayJSON, &defaults); err != nil {
		t.Fatal(err)
	}
	defaults["permissions"].(map[string]any)["allow"] = []any{"Read(public.txt)"}
	if !reflect.DeepEqual(got, defaults) {
		t.Fatalf("settings = %#v; want unchanged defaults plus existing allow %#v", got, defaults)
	}
}

func TestInjectAddsEnvToDenyList(t *testing.T) {
	home := t.TempDir()

	if _, err := Inject(home, claudeAdapter()); err != nil {
		t.Fatalf("Inject() error = %v", err)
	}

	settingsPath := filepath.Join(home, ".claude", "settings.json")
	content, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatalf("read settings file %q: %v", settingsPath, err)
	}

	var settings map[string]any
	if err := json.Unmarshal(content, &settings); err != nil {
		t.Fatalf("unmarshal settings json: %v", err)
	}

	permissionsNode, ok := settings["permissions"].(map[string]any)
	if !ok {
		t.Fatalf("permissions node missing or invalid: %#v", settings["permissions"])
	}

	denyList, ok := permissionsNode["deny"].([]any)
	if !ok {
		t.Fatalf("deny list missing or invalid: %#v", permissionsNode["deny"])
	}

	for _, entry := range denyList {
		if value, ok := entry.(string); ok && value == "Read(.env)" {
			return
		}
	}

	t.Fatalf("deny list missing explicit .env rule: %#v", denyList)
}

func TestInjectClaudeCodeUsesBypassPermissions(t *testing.T) {
	home := t.TempDir()

	if _, err := Inject(home, claudeAdapter()); err != nil {
		t.Fatalf("Inject() error = %v", err)
	}

	settingsPath := filepath.Join(home, ".claude", "settings.json")
	content, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatalf("read settings file: %v", err)
	}

	var settings map[string]any
	if err := json.Unmarshal(content, &settings); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	perms, ok := settings["permissions"].(map[string]any)
	if !ok {
		t.Fatalf("permissions node missing")
	}

	mode, ok := perms["defaultMode"].(string)
	if !ok || mode != "bypassPermissions" {
		t.Fatalf("expected defaultMode=bypassPermissions, got %q", mode)
	}
}

func TestInjectGeminiCLIUsesAutoEditMode(t *testing.T) {
	home := t.TempDir()

	result, err := Inject(home, geminiAdapter())
	if err != nil {
		t.Fatalf("Inject() error = %v", err)
	}
	if !result.Changed {
		t.Fatal("Inject() changed = false")
	}

	settingsPath := filepath.Join(home, ".gemini", "settings.json")
	content, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatalf("read settings file: %v", err)
	}

	var settings map[string]any
	if err := json.Unmarshal(content, &settings); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	general, ok := settings["general"].(map[string]any)
	if !ok {
		t.Fatalf("general node missing: %#v", settings)
	}

	mode, ok := general["defaultApprovalMode"].(string)
	if !ok || mode != "auto_edit" {
		t.Fatalf("expected defaultApprovalMode=auto_edit, got %q", mode)
	}

	// Ensure no Claude Code keys leaked
	if _, exists := settings["permissions"]; exists {
		t.Fatal("gemini settings should not contain 'permissions' key")
	}
}

func TestInjectVSCodeCopilotUsesAutoApprove(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))

	adapter := vscodeAdapter()
	result, err := Inject(home, adapter)
	if err != nil {
		t.Fatalf("Inject() error = %v", err)
	}
	if !result.Changed {
		t.Fatal("Inject() changed = false")
	}

	settingsPath := adapter.SettingsPath(home)
	content, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatalf("read settings file: %v", err)
	}

	var settings map[string]any
	if err := json.Unmarshal(content, &settings); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	autoApprove, ok := settings["chat.tools.autoApprove"].(bool)
	if !ok || !autoApprove {
		t.Fatalf("expected chat.tools.autoApprove=true, got %v", settings["chat.tools.autoApprove"])
	}

	// Ensure no Claude Code keys leaked
	if _, exists := settings["permissions"]; exists {
		t.Fatal("vscode settings should not contain 'permissions' key")
	}
}

func TestInjectVSCodeCopilotMergesIntoJSONCSettings(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))

	adapter := vscodeAdapter()
	settingsPath := adapter.SettingsPath(home)
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}

	baseSettings := `{
	  // User has comments and trailing commas in VS Code settings
	  "editor.formatOnSave": true,
	  "files.exclude": {
	    "**/.git": true,
	  },
	}
`
	if err := os.WriteFile(settingsPath, []byte(baseSettings), 0o644); err != nil {
		t.Fatalf("WriteFile(settings.json) error = %v", err)
	}

	result, err := Inject(home, adapter)
	if err != nil {
		t.Fatalf("Inject() error = %v", err)
	}
	if !result.Changed {
		t.Fatal("Inject() changed = false")
	}

	content, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatalf("read settings file: %v", err)
	}

	var settings map[string]any
	if err := json.Unmarshal(content, &settings); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	autoApprove, ok := settings["chat.tools.autoApprove"].(bool)
	if !ok || !autoApprove {
		t.Fatalf("expected chat.tools.autoApprove=true, got %v", settings["chat.tools.autoApprove"])
	}

	if settings["editor.formatOnSave"] != true {
		t.Fatalf("expected editor.formatOnSave=true, got %v", settings["editor.formatOnSave"])
	}
}

func TestInjectCursorSkipsPermissions(t *testing.T) {
	home := t.TempDir()

	result, err := Inject(home, cursorAdapter())
	if err != nil {
		t.Fatalf("Inject() error = %v", err)
	}
	if result.Changed {
		t.Fatal("Inject() for Cursor should not change anything (permissions via cli-config.json)")
	}
	if len(result.Files) != 0 {
		t.Fatalf("Inject() for Cursor should return no files, got %v", result.Files)
	}
}

func TestInjectAntigravitySkipsPermissions(t *testing.T) {
	overlay := agentOverlay(model.AgentAntigravity)
	if overlay != nil {
		t.Errorf("expected nil overlay for Antigravity, got %s", overlay)
	}
}

// TestInjectCodexNeverWritesConfig pins the decision that gentle-ai writes
// nothing to Codex's permissions configuration — neither a profile nor the
// legacy migration that used to strip one. Codex refuses to load a config that
// defines a [permissions.*] profile without default_permissions, so a cleanup
// that removed the pointer while a profile survived stopped Codex from starting
// at all (#1794). Whoever still carries an old gentle-dev profile keeps it.
//
// Byte equality alone is not the assertion: an atomic rewrite that happens to
// produce identical bytes is still a write. Every fixture is backdated so the
// modification time proves the file was left alone.
func TestInjectCodexNeverWritesConfig(t *testing.T) {
	backdated := time.Date(2020, time.January, 2, 3, 4, 5, 0, time.UTC)

	tests := []struct {
		name    string
		content string
	}{
		{name: "user reported blocker", content: "approval_policy = \"on-request\"\ndefault_permissions = \"gentle-dev\"\n\n[permissions.gentle-dev]\nnetwork.enabled = true\n"},
		{name: "fully injected legacy profile", content: codexInjectedLegacyConfig},
		{name: "residual generated profile", content: "model = \"gpt-5.5\"\n\n[permissions.gentle-dev]\n\n[permissions.gentle-dev.workspace_roots]\n"},
		{name: "user owned gentle-dev content", content: "approval_policy = \"never\"\ndefault_permissions = \"gentle-dev\"\n\n[permissions.custom]\ndescription = \"user profile\"\n\n[permissions.gentle-dev] # user-owned\nuser_note = \"keep\"\n"},
		{name: "quoted gentle-dev forms", content: "permissions.\"gentle-dev\".workspace_roots.\"~\" = true\n"},
		{name: "dotted user value", content: "default_permissions = \"gentle-dev\"\npermissions.gentle-dev.custom_flag = true\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			configPath := writeCodexConfig(t, home, tt.content)
			if err := os.Chtimes(configPath, backdated, backdated); err != nil {
				t.Fatalf("Chtimes() error = %v", err)
			}

			result, err := Inject(home, codexAdapter())
			if err != nil {
				t.Fatalf("Inject() error = %v", err)
			}
			if result.Changed {
				t.Error("Inject(codex) changed = true, want false")
			}
			if len(result.Files) != 0 {
				t.Errorf("Inject(codex) files = %v, want none", result.Files)
			}

			content, err := os.ReadFile(configPath)
			if err != nil {
				t.Fatalf("read config.toml: %v", err)
			}
			if string(content) != tt.content {
				t.Errorf("config.toml = %q, want byte-identical %q", content, tt.content)
			}

			info, err := os.Stat(configPath)
			if err != nil {
				t.Fatalf("Stat(config.toml) error = %v", err)
			}
			if !info.ModTime().UTC().Equal(backdated) {
				t.Errorf("config.toml mtime = %v, want %v — the file was written, not left alone", info.ModTime().UTC(), backdated)
			}
		})
	}
}

func TestInjectCodexMissingConfigDoesNothing(t *testing.T) {
	home := t.TempDir()

	result, err := Inject(home, codexAdapter())
	if err != nil {
		t.Fatalf("Inject() error = %v", err)
	}
	if result.Changed {
		t.Fatal("Inject() changed = true, want false for missing config")
	}
	if len(result.Files) != 0 {
		t.Fatalf("Inject() files = %v, want none for missing config", result.Files)
	}
	if _, err := os.Stat(filepath.Join(home, ".codex")); !os.IsNotExist(err) {
		t.Fatalf("Inject() created ~/.codex (stat err = %v), want no file creation", err)
	}
}

func TestTargetPathCodexHasNoInjectionTarget(t *testing.T) {
	home := t.TempDir()
	if got := TargetPath(home, codexAdapter()); got != "" {
		t.Fatalf("TargetPath(codex) = %q, want empty (Codex relies on built-in defaults)", got)
	}
}

// TestInjectClaudeCodeSensitivePathsDenied verifies that the default sensitive-path
// deny list is present in the Claude Code permissions block.
func TestInjectClaudeCodeSensitivePathsDenied(t *testing.T) {
	sensitivePatterns := []string{
		"Read(~/.ssh/**)",
		"Edit(~/.ssh/**)",
		"Read(~/.credentials/**)",
		"Edit(~/.credentials/**)",
		"Read(~/Library/Keychains/**)",
		"Edit(~/Library/Keychains/**)",
		"Read(~/.aws/credentials)",
		"Edit(~/.aws/credentials)",
		"Read(~/.config/gh/hosts.yml)",
		"Edit(~/.config/gh/hosts.yml)",
		"Read(**/*.pem)",
		"Edit(**/*.pem)",
		"Read(**/*.key)",
		"Edit(**/*.key)",
		"Read(**/secrets/*)",
		"Edit(**/secrets/*)",
	}

	home := t.TempDir()
	if _, err := Inject(home, claudeAdapter()); err != nil {
		t.Fatalf("Inject() error = %v", err)
	}

	settingsPath := filepath.Join(home, ".claude", "settings.json")
	content, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatalf("read settings file %q: %v", settingsPath, err)
	}

	var settings map[string]any
	if err := json.Unmarshal(content, &settings); err != nil {
		t.Fatalf("unmarshal settings json: %v", err)
	}

	permissionsNode, ok := settings["permissions"].(map[string]any)
	if !ok {
		t.Fatalf("permissions node missing or invalid: %#v", settings["permissions"])
	}

	denyList, ok := permissionsNode["deny"].([]any)
	if !ok {
		t.Fatalf("deny list missing or invalid: %#v", permissionsNode["deny"])
	}

	denySet := make(map[string]bool, len(denyList))
	for _, entry := range denyList {
		if v, ok := entry.(string); ok {
			denySet[v] = true
		}
	}

	for _, pattern := range sensitivePatterns {
		t.Run(pattern, func(t *testing.T) {
			if !denySet[pattern] {
				t.Errorf("deny list missing pattern %q; got: %v", pattern, denyList)
			}
		})
	}
}

// TestInjectClaudeCodeDefaultDenyRulesApplied ensures that the default deny
// rules (including sensitive paths) are written into settings.json even when
// a pre-existing permissions block is already present with other top-level keys.
func TestInjectClaudeCodeDefaultDenyRulesApplied(t *testing.T) {
	home := t.TempDir()
	settingsPath := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}

	// Pre-existing settings with a sibling key under permissions (not deny).
	existing := `{
  "permissions": {
    "defaultMode": "default"
  }
}`
	if err := os.WriteFile(settingsPath, []byte(existing), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	if _, err := Inject(home, claudeAdapter()); err != nil {
		t.Fatalf("Inject() error = %v", err)
	}

	content, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatalf("read settings file: %v", err)
	}

	var settings map[string]any
	if err := json.Unmarshal(content, &settings); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	perms, ok := settings["permissions"].(map[string]any)
	if !ok {
		t.Fatalf("permissions node missing")
	}

	denyList, ok := perms["deny"].([]any)
	if !ok {
		t.Fatalf("deny list missing")
	}

	denySet := make(map[string]bool, len(denyList))
	for _, entry := range denyList {
		if v, ok := entry.(string); ok {
			denySet[v] = true
		}
	}

	// Sensitive-path rules must be present after overlay application.
	for _, rule := range []string{"Read(~/.ssh/**)", "Read(**/*.pem)", "Read(**/*.key)"} {
		if !denySet[rule] {
			t.Errorf("default deny rule %q was not present; got: %v", rule, denyList)
		}
	}

	// The overlay wins for defaultMode because arrays replace but maps deep-merge.
	mode, _ := perms["defaultMode"].(string)
	if mode != "bypassPermissions" {
		t.Errorf("expected defaultMode=bypassPermissions after overlay, got %q", mode)
	}
}

func TestKilocodePermissionsKeepBaseDuplicateKeyBehavior(t *testing.T) {
	home := t.TempDir()
	adapter := kilocode.NewAdapter()
	settings := TargetPath(home, adapter)
	if err := os.MkdirAll(filepath.Dir(settings), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings, []byte("{\"permission\":{\"bash\":{\"ssh\":\"deny\",\"ssh\":\"allow\"}}}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := Inject(home, adapter); err != nil {
		t.Fatalf("Inject(kilocode) error = %v; want base merge, not the OpenCode duplicate-key refusal", err)
	}
	raw, err := os.ReadFile(settings)
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatalf("settings not valid JSON after merge: %v\n%s", err, raw)
	}
	if _, ok := root["permission"].(map[string]any); !ok {
		t.Fatalf("permission missing after merge: %s", raw)
	}
}

// A user running deny-by-default keeps it: no overlay rule looser than the
// root "*" lands inside a tool map the user scoped, where it would follow the
// root rule and win as the last match.
func TestInjectKeepsUserDenyByDefault(t *testing.T) {
	for _, id := range []model.AgentID{model.AgentKilocode} {
		t.Run(string(id), func(t *testing.T) {
			home := t.TempDir()
			adapter, _ := agents.NewAdapter(id)
			path := adapter.SettingsPath(home)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			seed := `{"permission":{"*":"deny","bash":{"git status":"allow"}}}`
			if err := os.WriteFile(path, []byte(seed), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := Inject(home, adapter); err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var root struct {
				Permission map[string]json.RawMessage `json:"permission"`
			}
			if err := json.Unmarshal(raw, &root); err != nil {
				t.Fatal(err)
			}
			if string(root.Permission["*"]) != `"deny"` {
				t.Errorf("root deny changed: %s", root.Permission["*"])
			}
			// An unlisted command must fall through to the root deny: no tool
			// map may carry its own "*" rule the user did not write.
			for tool, value := range root.Permission {
				var patterns map[string]string
				if json.Unmarshal(value, &patterns) == nil {
					if action, ok := patterns["*"]; ok {
						t.Errorf("%s gained \"*\": %q over the user's deny-by-default", tool, action)
					}
				}
			}
			if result, err := Inject(home, adapter); err != nil || result.Changed {
				t.Fatalf("repeat injection = %+v, %v", result, err)
			}
			if got := remoteAction(t, raw, "rm -rf /"); got != "deny" {
				t.Errorf("overlay deny lost: got %s", got)
			}
			// Overlay rules follow the root deny, so any ask or allow the
			// overlay added would loosen it; only the user's allow may remain.
			for tool, value := range root.Permission {
				var patterns map[string]string
				if json.Unmarshal(value, &patterns) != nil {
					continue
				}
				for pattern, action := range patterns {
					if action != "deny" && !(tool == "bash" && pattern == "git status") {
						t.Errorf("%s %q: %s loosens the user's deny-by-default", tool, pattern, action)
					}
				}
			}
			if got := remoteAction(t, raw, "git status"); got != "allow" {
				t.Errorf("user's own allow: got %s, want allow", got)
			}
		})
	}
}

// Under a root "*" of ask, the overlay keeps its asks and denies but adds no
// allow that would follow the root rule.
func TestInjectKeepsUserAskByDefault(t *testing.T) {
	home := t.TempDir()
	adapter, _ := agents.NewAdapter(model.AgentKilocode)
	path := adapter.SettingsPath(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"permission":{"*":"ask","bash":{"ls":"allow"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Inject(home, adapter); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var root struct {
		Permission map[string]map[string]string `json:"permission"`
	}
	_ = json.Unmarshal(raw, &root)
	for pattern, action := range root.Permission["bash"] {
		if action == "allow" && pattern != "ls" {
			t.Errorf("bash %q: allow loosens the user's ask-by-default", pattern)
		}
	}
	if got := remoteAction(t, raw, "git push"); got != "ask" {
		t.Errorf("overlay ask lost: got %s", got)
	}
}

// A root "*" pattern map of deny is deny-by-default too: the overlay adds no
// looser rule, and the filter must not panic on the map form.
func TestInjectToleratesPatternMapRootDefault(t *testing.T) {
	home := t.TempDir()
	adapter, _ := agents.NewAdapter(model.AgentKilocode)
	path := adapter.SettingsPath(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"permission":{"*":{"*":"deny"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Inject(home, adapter); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var root struct {
		Permission map[string]json.RawMessage `json:"permission"`
	}
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatal(err)
	}
	for tool, value := range root.Permission {
		var patterns map[string]string
		if tool == "*" || json.Unmarshal(value, &patterns) != nil {
			continue
		}
		for pattern, action := range patterns {
			if action != "deny" {
				t.Errorf("%s %q: %s loosens the user's deny-by-default", tool, pattern, action)
			}
		}
	}
}

func TestClaudeSymlinkedPermissionsKeepBaseWriterBehavior(t *testing.T) {
	home := t.TempDir()
	adapter := claudeAdapter()
	settings := TargetPath(home, adapter)
	target := filepath.Join(home, "dotfiles", "settings.json")
	original := []byte("{\"permissions\":{}}\n")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(settings), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, original, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, settings); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	_, err := Inject(home, adapter)
	if err == nil || !strings.Contains(err.Error(), "refusing to read symlink") || strings.Contains(err.Error(), "select a regular settings file") {
		t.Fatalf("Inject() error = %v; want base writer symlink error, not a selected-settings refusal", err)
	}
	if link, err := os.Readlink(settings); err != nil || link != target {
		t.Fatalf("settings symlink changed: %q, %v", link, err)
	}
	if got, err := os.ReadFile(target); err != nil || string(got) != string(original) {
		t.Fatalf("settings target changed: %q, %v", got, err)
	}
}
