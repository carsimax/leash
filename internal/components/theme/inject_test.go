package theme

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/hermes"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/kimi"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

func claudeAdapter() agents.Adapter { return claude.NewAdapter() }

func TestInjectMergesThemeOverlayIntoAdapterSettings(t *testing.T) {
	home := t.TempDir()
	settingsPath := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
		t.Fatalf("MkdirAll(settings dir) error = %v", err)
	}
	if err := os.WriteFile(settingsPath, []byte("{\n  \"permissions\": {\n    \"allow\": [\"Bash(go test ./...)\"]\n  },\n  \"theme\": \"existing-theme\"\n}\n"), 0o644); err != nil {
		t.Fatalf("WriteFile(settings) error = %v", err)
	}

	first, err := Inject(home, claudeAdapter())
	if err != nil {
		t.Fatalf("Inject() first error = %v", err)
	}
	if !first.Changed {
		t.Fatalf("Inject() first changed = false")
	}

	second, err := Inject(home, claudeAdapter())
	if err != nil {
		t.Fatalf("Inject() second error = %v", err)
	}
	if second.Changed {
		t.Fatalf("Inject() second changed = true")
	}

	if len(first.Files) != 1 || first.Files[0] != settingsPath {
		t.Fatalf("files = %#v, want only %q", first.Files, settingsPath)
	}

	data, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatalf("ReadFile(settings) error = %v", err)
	}
	var root struct {
		Permissions map[string][]string `json:"permissions"`
		Theme       string              `json:"theme"`
	}
	if err := json.Unmarshal(data, &root); err != nil {
		t.Fatalf("Unmarshal(settings) error = %v", err)
	}
	if root.Theme != "gentleman" {
		t.Fatalf("theme = %q, want gentleman", root.Theme)
	}
	if got := root.Permissions["allow"]; len(got) != 1 || got[0] != "Bash(go test ./...)" {
		t.Fatalf("permissions.allow = %#v, want preserved existing permission", got)
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", "themes", "gentleman.json")); !os.IsNotExist(err) {
		t.Fatalf("Inject() should not write Claude custom theme file; stat error = %v", err)
	}
}

func TestInjectCreatesAdapterSettingsWhenMissing(t *testing.T) {
	home := t.TempDir()

	result, err := Inject(home, claudeAdapter())
	if err != nil {
		t.Fatalf("Inject() error = %v", err)
	}

	settingsPath := filepath.Join(home, ".claude", "settings.json")
	if !result.Changed {
		t.Fatalf("Inject() changed = false")
	}
	if len(result.Files) != 1 || result.Files[0] != settingsPath {
		t.Fatalf("files = %#v, want only %q", result.Files, settingsPath)
	}

	data, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatalf("ReadFile(settings) error = %v", err)
	}
	var root struct {
		Theme string `json:"theme"`
	}
	if err := json.Unmarshal(data, &root); err != nil {
		t.Fatalf("Unmarshal(settings) error = %v", err)
	}
	if root.Theme != "gentleman" {
		t.Fatalf("theme = %q, want gentleman", root.Theme)
	}
}

// TestInjectLeavesNonJSONNativeSettingsUntouched covers #1829: valid native
// TOML/YAML settings are not JSON targets, so Inject neither rewrites them nor
// creates a JSON fixture when they are missing.
func TestInjectLeavesNonJSONNativeSettingsUntouched(t *testing.T) {
	tests := []struct {
		name     string
		adapter  agents.Adapter
		settings string
		content  string
	}{
		{name: "kimi legacy", adapter: kimi.NewAdapter(), settings: ".kimi/config.toml", content: "default_model = \"k2\"\n"},
		{name: "kimi current", adapter: kimi.NewAdapter(), settings: ".kimi-code/config.toml", content: "[models.k2]\nprovider = \"moonshot\"\n"},
		{name: "hermes", adapter: hermes.NewAdapter(), settings: ".hermes/config.yaml", content: "providers:\n  - name: hermes\n"},
		{name: "hermes missing", adapter: hermes.NewAdapter(), settings: ".hermes/config.yaml"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			settingsPath := filepath.Join(home, tt.settings)
			if tt.content != "" {
				if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(settingsPath, []byte(tt.content), 0o600); err != nil {
					t.Fatal(err)
				}
			}

			result, err := Inject(home, tt.adapter)
			if err != nil || result.Changed || len(result.Files) != 0 {
				t.Fatalf("Inject() = %#v, %v; want a no-op without reported files", result, err)
			}
			if tt.content == "" {
				if _, err := os.Stat(settingsPath); !os.IsNotExist(err) {
					t.Fatalf("Inject() created %s; stat error = %v", settingsPath, err)
				}
				return
			}
			got, err := os.ReadFile(settingsPath)
			if err != nil || string(got) != tt.content {
				t.Fatalf("native settings = %q, %v; want bytes preserved", got, err)
			}
			wantMode := os.FileMode(0o600)
			if runtime.GOOS == "windows" {
				wantMode = 0o666 // Windows reports only the read-only attribute.
			}
			if info, err := os.Stat(settingsPath); err != nil || info.Mode().Perm() != wantMode {
				t.Fatalf("native settings mode = %v, %v; want %v", info, err, wantMode)
			}
		})
	}
}

// TestInjectSkipsAdapterWithoutGentlemanTheme covers #4775: the overlay selects
// a theme by name, so it only belongs on adapters that register "gentleman"
// (Claude Code and OpenCode). Sync still owns
// one contract for every adapter: the settings file exists afterwards, so a
// missing file is created without a theme key while an existing one is left
// byte-for-byte untouched. Kimi reads TOML settings, which stay untouched too.
func TestInjectSkipsAdapterWithoutGentlemanTheme(t *testing.T) {
	tests := []struct {
		name        string
		adapter     agents.Adapter
		seed        string
		wantCreated bool
	}{
		{name: "kimi toml", adapter: kimi.NewAdapter(), seed: "[settings]\ntheme = \"user-theme\"\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			jsonPath := agents.JSONSettingsPath(home, tt.adapter)
			if tt.seed != "" {
				seedPath := tt.adapter.SettingsPath(home)
				if err := os.MkdirAll(filepath.Dir(seedPath), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(seedPath, []byte(tt.seed), 0o600); err != nil {
					t.Fatal(err)
				}
			}

			first, err := Inject(home, tt.adapter)
			if err != nil {
				t.Fatalf("Inject() error = %v", err)
			}
			if tt.wantCreated {
				// Sync verification requires the adapter's settings file to exist
				// after a sync even when the adapter has no theme assets.
				if !first.Changed || len(first.Files) != 1 || first.Files[0] != jsonPath {
					t.Fatalf("Inject() = %#v, want the created settings file %q reported", first, jsonPath)
				}
				got, err := os.ReadFile(jsonPath)
				if err != nil {
					t.Fatalf("ReadFile(%s) error = %v", jsonPath, err)
				}
				if strings.Contains(string(got), "theme") {
					t.Fatalf("created settings contain a theme key: %q", got)
				}
				if strings.TrimSpace(string(got)) != "{}" {
					t.Fatalf("created settings = %q, want an empty JSON object", got)
				}
			} else {
				if first.Changed || len(first.Files) != 0 {
					t.Fatalf("Inject() = %#v, want a no-op without reported files", first)
				}
			}
			if tt.seed != "" {
				seedPath := tt.adapter.SettingsPath(home)
				if got, err := os.ReadFile(seedPath); err != nil || string(got) != tt.seed {
					t.Fatalf("settings = %q, %v; want bytes preserved as %q", got, err, tt.seed)
				}
			}

			second, err := Inject(home, tt.adapter)
			if err != nil || second.Changed || len(second.Files) != 0 {
				t.Fatalf("Inject() second = %#v, %v; want a no-op on re-run", second, err)
			}
		})
	}
}

func TestInjectVisualThemesIsIdempotentForClaude(t *testing.T) {
	home := t.TempDir()

	first, err := InjectVisualThemes(home, claudeAdapter())
	if err != nil {
		t.Fatalf("InjectVisualThemes() first error = %v", err)
	}
	if !first.Changed {
		t.Fatalf("InjectVisualThemes() first changed = false")
	}

	second, err := InjectVisualThemes(home, claudeAdapter())
	if err != nil {
		t.Fatalf("InjectVisualThemes() second error = %v", err)
	}
	if second.Changed {
		t.Fatalf("InjectVisualThemes() second changed = true")
	}

	path := filepath.Join(home, ".claude", "themes", "gentleman.json")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected Claude theme file %q: %v", path, err)
	}
}

func TestInjectVisualThemesSkipsUnsupportedAdapter(t *testing.T) {
	home := t.TempDir()
	adapter, _ := agents.NewAdapter(model.AgentGeminiCLI)

	result, err := InjectVisualThemes(home, adapter)
	if err != nil {
		t.Fatalf("InjectVisualThemes() error = %v", err)
	}
	if result.Changed || len(result.Files) != 0 {
		t.Fatalf("InjectVisualThemes() = %#v, want no-op for unsupported adapter", result)
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", "themes", "gentleman.json")); !os.IsNotExist(err) {
		t.Fatalf("InjectVisualThemes() should not write Claude files for Gemini; stat error = %v", err)
	}
}

func TestInjectVisualThemesPreservesGentlemanClaudeTheme(t *testing.T) {
	home := t.TempDir()

	result, err := InjectVisualThemes(home, claudeAdapter())
	if err != nil {
		t.Fatalf("InjectVisualThemes() error = %v", err)
	}

	themePath := filepath.Join(home, ".claude", "themes", "gentleman.json")
	if len(result.Files) != 2 || result.Files[0] != themePath {
		t.Fatalf("files = %#v, want Gentleman first at %q", result.Files, themePath)
	}

	data, err := os.ReadFile(themePath)
	if err != nil {
		t.Fatalf("ReadFile(theme) error = %v", err)
	}

	var root struct {
		Name      string            `json:"name"`
		Base      string            `json:"base"`
		Overrides map[string]string `json:"overrides"`
	}
	if err := json.Unmarshal(data, &root); err != nil {
		t.Fatalf("Unmarshal(theme) error = %v", err)
	}

	if root.Name != "gentleman" || root.Base != "dark" {
		t.Fatalf("theme identity = %q/%q, want gentleman/dark", root.Name, root.Base)
	}
	expected := map[string]string{
		"diffAdded":                 "#3F4A2D",
		"diffRemoved":               "#5C3838",
		"diffAddedWord":             "#76946A",
		"diffRemovedWord":           "#C34043",
		"chromeYellow":              "#DCA561",
		"briefLabelYou":             "#DCA561",
		"rainbow_yellow":            "#DCA561",
		"yellow_FOR_SUBAGENTS_ONLY": "#DCA561",
	}
	for key, want := range expected {
		if root.Overrides[key] != want {
			t.Fatalf("override %s = %q, want %q", key, root.Overrides[key], want)
		}
	}
	for _, forbidden := range []string{"markdown", "syntax", "keyword", "string"} {
		if _, ok := root.Overrides[forbidden]; ok {
			t.Fatalf("theme contains forbidden non-Claude theme key %q", forbidden)
		}
	}
}

const (
	gentlemanClaudeFixture = `{"name":"gentleman","base":"dark","overrides":{"diffAdded":"#3F4A2D","diffRemoved":"#5C3838","diffAddedWord":"#76946A","diffRemovedWord":"#C34043","chromeYellow":"#DCA561","briefLabelYou":"#DCA561","rainbow_yellow":"#DCA561","yellow_FOR_SUBAGENTS_ONLY":"#DCA561"}}`
	cuteClaudeFixture      = `{"name":"Gentleman Cute","base":"dark","overrides":{"claude":"#F095C8","claudeShimmer":"#FFB1DD","text":"#F6EFF3","inactive":"#A78E9B","subtle":"#76616B","suggestion":"#FFB1DD","permission":"#F095C8","promptBorder":"#F095C8","planMode":"#A9C7EE","autoAccept":"#FF81CC","bashBorder":"#E0C27A","remember":"#E0C27A","success":"#B4E7C7","merged":"#B4E7C7","error":"#FF718F","warning":"#F2B86D","diffAdded":"#1A2420","diffRemoved":"#2D151F","diffAddedWord":"#2D5A45","diffRemovedWord":"#7A2948","userMessageBackground":"#241822","userMessageBackgroundHover":"#342230","selectionBg":"#563040","memoryBackgroundColor":"#1A1218","bashMessageBackgroundColor":"#151316"}}`
)

func TestInjectVisualThemesWritesExpectedAssets(t *testing.T) {
	home, xdg := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", xdg)
	for _, adapter := range []agents.Adapter{claudeAdapter()} {
		settings := adapter.SettingsPath(home)
		if err := os.MkdirAll(filepath.Dir(settings), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(settings, []byte(`{"theme":"user-selected"}`), 0o644); err != nil {
			t.Fatal(err)
		}
		first, err := InjectVisualThemes(home, adapter)
		if err != nil || !first.Changed {
			t.Fatalf("first injection = %#v, %v", first, err)
		}
		if second, err := InjectVisualThemes(home, adapter); err != nil || second.Changed {
			t.Fatalf("second injection = %#v, %v", second, err)
		}
		if got, err := os.ReadFile(settings); err != nil || string(got) != `{"theme":"user-selected"}` {
			t.Fatalf("settings changed = %q, %v", got, err)
		}
	}
	for _, tt := range []struct {
		path, fixture string
		value         any
	}{
		{filepath.Join(home, ".claude", "themes", "gentleman.json"), gentlemanClaudeFixture, &claudeTheme{}},
		{filepath.Join(home, ".claude", "themes", "gentleman-cute.json"), cuteClaudeFixture, &claudeTheme{}},
	} {
		got, err := os.ReadFile(tt.path)
		if err != nil || !bytes.Equal(got, indentedJSON(t, tt.fixture, tt.value)) {
			t.Fatalf("%s bytes mismatch: %v", tt.path, err)
		}
	}
	cute := gentlemanCuteClaudeTheme
	for _, key := range []string{"background", "backgroundFullscreen", "backgroundUser", "backgroundHover", "backgroundSelection", "backgroundMemory", "backgroundBash", "shimmer"} {
		if _, exists := cute.Overrides[key]; exists {
			t.Fatalf("Claude Cute contains invalid override %q", key)
		}
	}
}

func indentedJSON(t *testing.T, fixture string, value any) []byte {
	t.Helper()
	if err := json.Unmarshal([]byte(fixture), value); err != nil {
		t.Fatal(err)
	}
	result, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return append(result, '\n')
}

func TestInjectClaudeSymlinkedSettingsKeepBaseWriterBehavior(t *testing.T) {
	home := t.TempDir()
	adapter := claudeAdapter()
	settings := adapter.SettingsPath(home)
	target := filepath.Join(home, "dotfiles", "settings.json")
	before := []byte("{\"theme\":\"old\"}\n")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(settings), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, before, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, settings); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	result, err := Inject(home, adapter)
	if err == nil || !strings.Contains(err.Error(), "refusing to read symlink") || strings.Contains(err.Error(), "select a regular settings file") {
		t.Fatalf("Inject() = %#v, %v; want base writer symlink error, not a selected-settings refusal", result, err)
	}
	if link, err := os.Readlink(settings); err != nil || link != target {
		t.Fatalf("settings symlink changed: %q, %v", link, err)
	}
	if got, err := os.ReadFile(target); err != nil || !bytes.Equal(got, before) {
		t.Fatalf("target bytes = %q, %v; want %q", got, err, before)
	}
}
