package permissions

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
)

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

func claudeAdapter() agents.Adapter { return claude.NewAdapter() }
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
					"ask": []any{"Bash(git push *)"}, "defaultMode": "auto",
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

func TestInjectClaudeCodeUsesAutoMode(t *testing.T) {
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
	if !ok || mode != "auto" {
		t.Fatalf("expected defaultMode=auto, got %q", mode)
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
    "defaultMode": "bypassPermissions"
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

	// The previously installed bypassPermissions is upgraded to leash's default.
	mode, _ := perms["defaultMode"].(string)
	if mode != "auto" {
		t.Errorf("expected defaultMode=auto after overlay, got %q", mode)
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

func TestInjectClaudeCodeDefaultModeOwnership(t *testing.T) {
	tests := []struct {
		name     string
		seed     string
		wantMode string
	}{
		{"missing key gets auto", `{"permissions":{"allow":["Read(a)"]}}`, "auto"},
		{"missing key with deny gets auto", `{"permissions":{"deny":[]}}`, "auto"},
		{"legacy bypassPermissions upgraded", `{"permissions":{"defaultMode":"bypassPermissions"}}`, "auto"},
		{"legacy bypassPermissions upgraded with deny", `{"permissions":{"defaultMode":"bypassPermissions","deny":[]}}`, "auto"},
		{"hand-set acceptEdits kept", `{"permissions":{"defaultMode":"acceptEdits"}}`, "acceptEdits"},
		{"hand-set plan kept with deny", `{"permissions":{"defaultMode":"plan","deny":["Read(x)"]}}`, "plan"},
		{"hand-set default kept", `{"permissions":{"defaultMode":"default"}}`, "default"},
		{"hand-set dontAsk kept", `{"permissions":{"defaultMode":"dontAsk"}}`, "dontAsk"},
		{"hand-set manual kept", `{"permissions":{"defaultMode":"manual"}}`, "manual"},
		{"hand-set auto kept with stale deny", `{"permissions":{"defaultMode":"auto","deny":["Read(.ssh/*)"]}}`, "auto"},
		{"comment inside permissions keeps hand-set mode", "{\n \"permissions\": {\n  // mine\n  \"defaultMode\": \"plan\"\n }\n}", "plan"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			path := filepath.Join(home, ".claude", "settings.json")
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(tt.seed), 0o644); err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 2; i++ {
				result, err := Inject(home, claudeAdapter())
				if err != nil {
					t.Fatal(err)
				}
				if i == 1 && result.Changed {
					t.Fatalf("second injection changed the file")
				}
			}
			content, _ := os.ReadFile(path)
			var settings map[string]any
			if err := json.Unmarshal(content, &settings); err != nil {
				t.Fatal(err)
			}
			perms, _ := settings["permissions"].(map[string]any)
			if perms["defaultMode"] != tt.wantMode {
				t.Fatalf("defaultMode = %v, want %q:\n%s", perms["defaultMode"], tt.wantMode, content)
			}
		})
	}
}
