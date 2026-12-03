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
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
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
// The legacy default set is complete only once they are anchored, so anchoring
// must come first and the anchored rules then move from deny to ask.
func TestInjectClaudeCodeAnchorsStaleHomeDenyRules(t *testing.T) {
	stale := strings.NewReplacer(
		`"Read(~/.ssh/**)"`, `"Read(.ssh/*)"`, `"Edit(~/.ssh/**)"`, `"Edit(.ssh/*)"`,
		`"Read(~/.credentials/**)"`, `"Read(.credentials/*)"`, `"Edit(~/.credentials/**)"`, `"Edit(.credentials/*)"`,
		`"Read(~/Library/Keychains/**)"`, `"Read(Library/Keychains/*)"`, `"Edit(~/Library/Keychains/**)"`, `"Edit(Library/Keychains/*)"`,
		`"Read(~/.aws/credentials)"`, `"Read(.aws/credentials)"`, `"Edit(~/.aws/credentials)"`, `"Edit(.aws/credentials)"`,
		`"Read(~/.config/gh/hosts.yml)"`, `"Read(.config/gh/hosts.yml)"`, `"Edit(~/.config/gh/hosts.yml)"`, `"Edit(.config/gh/hosts.yml)"`,
	).Replace(legacyDenyList)
	seed := `{"permissions":{"deny":` + stale[:len(stale)-1] + `,"Read(custom/**)"]}}`
	perms, _ := injectSeedTwice(t, seed)
	wantDeny, wantAsk := defaultOverlayLists(t)
	wantDeny = append(wantDeny, "Read(custom/**)")
	if !reflect.DeepEqual(perms["deny"], wantDeny) {
		t.Errorf("deny = %#v; want %#v", perms["deny"], wantDeny)
	}
	if !reflect.DeepEqual(perms["ask"], wantAsk) {
		t.Errorf("ask = %#v; want %#v", perms["ask"], wantAsk)
	}
}

// A stale rule and its anchored twin collapse to one entry. The deny list is not
// the whole legacy default set, so it stays in deny.
func TestInjectClaudeCodeStaleAndAnchoredTwinCollapse(t *testing.T) {
	perms, _ := injectSeedTwice(t, `{"permissions":{"deny":["Read(.ssh/*)","Read(~/.ssh/**)"],"ask":[]}}`)
	if want := []any{"Read(~/.ssh/**)"}; !reflect.DeepEqual(perms["deny"], want) {
		t.Errorf("deny = %#v; want %#v", perms["deny"], want)
	}
	if !reflect.DeepEqual(perms["ask"], []any{}) {
		t.Errorf("ask = %#v; want the user's empty list", perms["ask"])
	}
}

// A default rule the user deliberately keeps in deny is not part of the legacy
// full set, so it is never moved.
func TestInjectClaudeCodeKeepsDeliberateDefaultRuleInDeny(t *testing.T) {
	seed := `{"permissions":{"defaultMode":"auto","deny":["Bash(rm -rf /)","Read(.env)"],"ask":["Bash(git push *)"]}}`
	perms, _ := injectSeedTwice(t, seed)
	if want := []any{"Bash(rm -rf /)", "Read(.env)"}; !reflect.DeepEqual(perms["deny"], want) {
		t.Errorf("deny = %#v; want %#v", perms["deny"], want)
	}
	if want := []any{"Bash(git push *)"}; !reflect.DeepEqual(perms["ask"], want) {
		t.Errorf("ask = %#v; want %#v", perms["ask"], want)
	}
}

func TestInjectClaudeCodeMigrationKeepsExistingAskAndAddsOnlyMoved(t *testing.T) {
	seed := `{"permissions":{"deny":` + legacyDenyList + `,"ask":["Bash(git push *)","Edit(~/.ssh/**)"]}}`
	perms, _ := injectSeedTwice(t, seed)
	wantDeny, defaultAsk := defaultOverlayLists(t)
	if !reflect.DeepEqual(perms["deny"], wantDeny) {
		t.Errorf("deny = %#v; want %#v", perms["deny"], wantDeny)
	}
	// The user's entries keep their place; the rule already in ask is not
	// duplicated; the other 19 moved rules follow in deny order.
	want := []any{"Bash(git push *)", "Edit(~/.ssh/**)"}
	for _, rule := range defaultAsk {
		if rule != "Edit(~/.ssh/**)" {
			want = append(want, rule)
		}
	}
	if !reflect.DeepEqual(perms["ask"], want) {
		t.Errorf("ask = %#v; want %#v", perms["ask"], want)
	}
}

func TestInjectClaudeCodeSeedsMissingAskNextToExistingDeny(t *testing.T) {
	perms, _ := injectSeedTwice(t, `{"permissions":{"deny":["Bash(rm -rf /)","Read(.env)"]}}`)
	_, wantAsk := defaultOverlayLists(t)
	if want := []any{"Bash(rm -rf /)", "Read(.env)"}; !reflect.DeepEqual(perms["deny"], want) {
		t.Errorf("deny = %#v; want the user's list untouched %#v", perms["deny"], want)
	}
	if !reflect.DeepEqual(perms["ask"], wantAsk) {
		t.Errorf("ask = %#v; want defaults %#v", perms["ask"], wantAsk)
	}
}

func TestInjectClaudeCodeMigrationPreservesJSONCComments(t *testing.T) {
	seed := "// mine\n{\n  \"zeta\": 1, // keep\n  \"permissions\": {\"deny\": " + legacyDenyList[:len(legacyDenyList)-1] + ", \"Read(custom/**)\"]}\n}\n"
	perms, content := injectSeedTwice(t, seed)
	text := string(content)
	for _, want := range []string{"// mine", "// keep", `"zeta": 1`} {
		if !strings.Contains(text, want) {
			t.Fatalf("settings lost %q:\n%s", want, text)
		}
	}
	wantDeny, wantAsk := defaultOverlayLists(t)
	wantDeny = append(wantDeny, "Read(custom/**)")
	if !reflect.DeepEqual(perms["deny"], wantDeny) {
		t.Errorf("deny = %#v; want %#v", perms["deny"], wantDeny)
	}
	if !reflect.DeepEqual(perms["ask"], wantAsk) {
		t.Errorf("ask = %#v; want %#v", perms["ask"], wantAsk)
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

func TestInjectAddsEnvToAskList(t *testing.T) {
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

	askList, ok := permissionsNode["ask"].([]any)
	if !ok {
		t.Fatalf("ask list missing or invalid: %#v", permissionsNode["ask"])
	}

	for _, entry := range askList {
		if value, ok := entry.(string); ok && value == "Read(.env)" {
			return
		}
	}

	t.Fatalf("ask list missing explicit .env rule: %#v", askList)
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

// TestInjectClaudeCodeSensitivePathsAsk verifies that the default sensitive-path
// rules are in the ask list and that only the Bash rules stay in deny.
func TestInjectClaudeCodeSensitivePathsAsk(t *testing.T) {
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

	askList, _ := permissionsNode["ask"].([]any)
	askSet := make(map[string]bool, len(askList))
	for _, entry := range askList {
		if v, ok := entry.(string); ok {
			askSet[v] = true
		}
	}
	for _, pattern := range sensitivePatterns {
		t.Run(pattern, func(t *testing.T) {
			if !askSet[pattern] {
				t.Errorf("ask list missing pattern %q; got: %v", pattern, askList)
			}
		})
	}
	if len(askList) != 20 {
		t.Errorf("ask list has %d rules, want 20: %v", len(askList), askList)
	}
	wantDeny := []any{"Bash(rm -rf /)", "Bash(sudo rm -rf /)", "Bash(rm -rf ~)", "Bash(sudo rm -rf ~)"}
	if !reflect.DeepEqual(permissionsNode["deny"], wantDeny) {
		t.Errorf("deny = %#v; want only the Bash rules %#v", permissionsNode["deny"], wantDeny)
	}
}

// TestInjectClaudeCodeDefaultRulesApplied ensures that the default deny
// rules (including sensitive paths) are written into settings.json even when
// a pre-existing permissions block is already present with other top-level keys.
func TestInjectClaudeCodeDefaultRulesApplied(t *testing.T) {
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

	askList, ok := perms["ask"].([]any)
	if !ok {
		t.Fatalf("ask list missing")
	}

	askSet := make(map[string]bool, len(askList))
	for _, entry := range askList {
		if v, ok := entry.(string); ok {
			askSet[v] = true
		}
	}

	// Sensitive-path rules must be present after overlay application.
	for _, rule := range []string{"Read(~/.ssh/**)", "Read(**/*.pem)", "Read(**/*.key)"} {
		if !askSet[rule] {
			t.Errorf("default ask rule %q was not present; got: %v", rule, askList)
		}
	}
	if denyList, _ := perms["deny"].([]any); len(denyList) != 4 {
		t.Errorf("deny = %v; want the four Bash rules", denyList)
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

// legacyDenyList is the 24-rule deny list earlier releases installed.
const legacyDenyList = `["Bash(rm -rf /)","Bash(sudo rm -rf /)","Bash(rm -rf ~)","Bash(sudo rm -rf ~)",` +
	`"Read(.env)","Read(.env.*)","Edit(.env)","Edit(.env.*)","Read(~/.ssh/**)","Edit(~/.ssh/**)",` +
	`"Read(~/.credentials/**)","Edit(~/.credentials/**)","Read(~/Library/Keychains/**)","Edit(~/Library/Keychains/**)",` +
	`"Read(~/.aws/credentials)","Edit(~/.aws/credentials)","Read(~/.config/gh/hosts.yml)","Edit(~/.config/gh/hosts.yml)",` +
	`"Read(**/*.pem)","Edit(**/*.pem)","Read(**/*.key)","Edit(**/*.key)","Read(**/secrets/*)","Edit(**/secrets/*)"]`

func defaultOverlayLists(t *testing.T) (deny, ask []any) {
	t.Helper()
	var defaults struct {
		Permissions struct {
			Deny []any `json:"deny"`
			Ask  []any `json:"ask"`
		} `json:"permissions"`
	}
	if err := json.Unmarshal(claudeCodeOverlayJSON, &defaults); err != nil {
		t.Fatal(err)
	}
	return defaults.Permissions.Deny, defaults.Permissions.Ask
}

// injectSeedTwice injects into a settings file holding seed, asserts the second
// run is a byte-identical no-op, and returns the resulting permissions object.
func injectSeedTwice(t *testing.T, seed string) (permissions map[string]any, content []byte) {
	t.Helper()
	home := t.TempDir()
	path := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if seed != "" {
		if err := os.WriteFile(path, []byte(seed), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Inject(home, claudeAdapter()); err != nil {
		t.Fatal(err)
	}
	content, _ = os.ReadFile(path)
	second, err := Inject(home, claudeAdapter())
	if err != nil {
		t.Fatal(err)
	}
	if again, _ := os.ReadFile(path); second.Changed || string(again) != string(content) {
		t.Fatalf("second injection not a byte-identical no-op:\n%s\n---\n%s", content, again)
	}
	settings, err := filemerge.UnmarshalJSONObject(content)
	if err != nil {
		t.Fatalf("invalid settings: %v\n%s", err, content)
	}
	permissions, _ = settings["permissions"].(map[string]any)
	return permissions, content
}

func TestInjectClaudeCodeFreshInstallSplitsDenyAndAsk(t *testing.T) {
	perms, _ := injectSeedTwice(t, "")
	wantDeny, wantAsk := defaultOverlayLists(t)
	if len(wantDeny) != 4 || len(wantAsk) != 20 {
		t.Fatalf("overlay has %d deny and %d ask rules, want 4 and 20", len(wantDeny), len(wantAsk))
	}
	if !reflect.DeepEqual(perms["deny"], wantDeny) || !reflect.DeepEqual(perms["ask"], wantAsk) {
		t.Fatalf("permissions = %#v", perms)
	}
}

func TestInjectClaudeCodeMigratesLegacyDenyToAsk(t *testing.T) {
	seed := `{"permissions":{"defaultMode":"bypassPermissions","deny":` + legacyDenyList[:len(legacyDenyList)-1] + `,"Read(~/private/**)"]}}`
	perms, _ := injectSeedTwice(t, seed)
	wantDeny, wantAsk := defaultOverlayLists(t)
	wantDeny = append(wantDeny, "Read(~/private/**)")
	if !reflect.DeepEqual(perms["deny"], wantDeny) {
		t.Errorf("deny = %#v; want %#v", perms["deny"], wantDeny)
	}
	if !reflect.DeepEqual(perms["ask"], wantAsk) {
		t.Errorf("ask = %#v; want %#v", perms["ask"], wantAsk)
	}
	if perms["defaultMode"] != "auto" {
		t.Errorf("defaultMode = %v, want auto", perms["defaultMode"])
	}
}

func TestInjectClaudeCodeExistingEmptyListsAreUntouched(t *testing.T) {
	perms, _ := injectSeedTwice(t, `{"permissions":{"deny":[],"ask":[]}}`)
	if !reflect.DeepEqual(perms["deny"], []any{}) || !reflect.DeepEqual(perms["ask"], []any{}) {
		t.Fatalf("user lists changed: %#v", perms)
	}
}

func TestInjectClaudeCodeSeedsMissingDenyNextToExistingAsk(t *testing.T) {
	perms, _ := injectSeedTwice(t, `{"permissions":{"ask":["Bash(git push *)"]}}`)
	wantDeny, _ := defaultOverlayLists(t)
	if !reflect.DeepEqual(perms["deny"], wantDeny) {
		t.Errorf("deny = %#v; want %#v", perms["deny"], wantDeny)
	}
	if want := []any{"Bash(git push *)"}; !reflect.DeepEqual(perms["ask"], want) {
		t.Errorf("ask = %#v; want the user's list untouched %#v", perms["ask"], want)
	}
}
