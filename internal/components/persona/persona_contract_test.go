package persona_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/persona"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

// Contract tests for docs/specs/go/components-persona.md. They use only the
// exported API and assert asset-derived content by comparing against the
// embedded asset, never against sentences.

const (
	contractOpen  = "<!-- lsh:persona -->"
	contractClose = "<!-- /lsh:persona -->"

	contractSettingsFresh = "{\n  \"outputStyle\": \"Neutral\"\n}\n"
)

// contractAdapter is a configurable agents.Adapter. Relative fields are joined
// to the directory the function under test passes in; an empty field yields "".
type contractAdapter struct {
	agent        model.AgentID
	systemPrompt bool
	outputStyles bool
	strategy     model.SystemPromptStrategy
	promptFile   string
	styleDir     string
	settings     string
}

func (a contractAdapter) rel(home, p string) string {
	if p == "" {
		return ""
	}
	return filepath.Join(home, p)
}

func (a contractAdapter) Agent() model.AgentID    { return a.agent }
func (a contractAdapter) Tier() model.SupportTier { return model.TierFull }
func (a contractAdapter) Detect(context.Context, string) (bool, string, string, bool, error) {
	return false, "", "", false, nil
}
func (a contractAdapter) InstallCommand(system.PlatformProfile) ([][]string, error) {
	return nil, nil
}
func (a contractAdapter) GlobalConfigDir(home string) string  { return home }
func (a contractAdapter) SystemPromptDir(home string) string  { return home }
func (a contractAdapter) SystemPromptFile(home string) string { return a.rel(home, a.promptFile) }
func (a contractAdapter) SkillsDir(string) string             { return "" }
func (a contractAdapter) SettingsPath(home string) string     { return a.rel(home, a.settings) }
func (a contractAdapter) SystemPromptStrategy() model.SystemPromptStrategy {
	return a.strategy
}
func (a contractAdapter) MCPStrategy() model.MCPStrategy      { return model.StrategySeparateMCPFiles }
func (a contractAdapter) MCPConfigPath(string, string) string { return "" }
func (a contractAdapter) SupportsOutputStyles() bool          { return a.outputStyles }
func (a contractAdapter) OutputStyleDir(home string) string   { return a.rel(home, a.styleDir) }
func (a contractAdapter) SupportsSlashCommands() bool         { return false }
func (a contractAdapter) CommandsDir(string) string           { return "" }
func (a contractAdapter) SupportsSubAgents() bool             { return false }
func (a contractAdapter) SubAgentsDir(string) string          { return "" }
func (a contractAdapter) EmbeddedSubAgentsDir() string        { return "" }
func (a contractAdapter) SupportsSkills() bool                { return false }
func (a contractAdapter) SupportsSystemPrompt() bool          { return a.systemPrompt }
func (a contractAdapter) SupportsMCP() bool                   { return false }
func contractClaude() agents.Adapter                          { return claude.NewAdapter() }
func contractRulePath(home string) string {
	return filepath.Join(home, ".claude", "rules", "lsh-commits.md")
}
func contractPromptPath(home string) string { return filepath.Join(home, ".claude", "CLAUDE.md") }
func contractStylePath(home string) string {
	return filepath.Join(home, ".claude", "output-styles", "neutral.md")
}
func contractSettingsPath(home string) string { return filepath.Join(home, ".claude", "settings.json") }
func contractBlock(body string) string {
	return contractOpen + "\n" + contractLF(body) + contractClose + "\n"
}
func contractAsset(t *testing.T, name string) string { t.Helper(); return assets.MustRead(name) }
func contractWant(t *testing.T, got, want []string, what string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s = %q, want %q", what, got, want)
	}
}

func contractLF(s string) string {
	if !strings.HasSuffix(s, "\n") {
		return s + "\n"
	}
	return s
}

func contractHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	return home
}

func contractRead(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(raw)
}

func contractWrite(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func contractAbsent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("%s should not exist (lstat err = %v)", path, err)
	}
}

func contractMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Fatalf("mode of %s = %o, want %o", path, got, want)
	}
}

type injectFunc func(string, agents.Adapter, model.PersonaID) (persona.InjectionResult, error)

func TestContractResourcePlan(t *testing.T) {
	plan := persona.ResourcePlanFor(model.PersonaNeutral)
	style, ok := plan.OutputStyle()
	want := persona.OutputStyle{Name: "Neutral", File: "neutral.md", AssetPath: "claude/output-style-neutral.md"}
	if !ok || style != want {
		t.Fatalf("OutputStyle() = %+v, %v; want %+v, true", style, ok, want)
	}
	if _, err := assets.Read(style.AssetPath); err != nil {
		t.Fatalf("style asset %q is not embedded: %v", style.AssetPath, err)
	}
	dir := filepath.Join("some", "dir")
	paths := plan.OutputStylePaths(dir)
	file := filepath.Join(dir, "neutral.md")
	if paths.Write != file || !reflect.DeepEqual(paths.Backup, []string{file}) {
		t.Fatalf("OutputStylePaths(%q) = %+v", dir, paths)
	}
	if got := plan.OutputStylePaths(""); got.Write != "" || got.Backup != nil {
		t.Fatalf("OutputStylePaths(\"\") = %+v, want zero value", got)
	}

	for _, id := range []model.PersonaID{"", "custom", "Neutral", "gentleman"} {
		other := persona.ResourcePlanFor(id)
		if style, ok := other.OutputStyle(); ok || style != (persona.OutputStyle{}) {
			t.Fatalf("ResourcePlanFor(%q).OutputStyle() = %+v, %v; want zero, false", id, style, ok)
		}
		if got := other.OutputStylePaths(dir); got.Write != "" || got.Backup != nil {
			t.Fatalf("ResourcePlanFor(%q).OutputStylePaths = %+v, want zero value", id, got)
		}
	}
}

func TestContractClaudeUserScopeFreshInstall(t *testing.T) {
	for name, inject := range map[string]injectFunc{"Inject": persona.Inject, "InjectForSync": persona.InjectForSync} {
		t.Run(name, func(t *testing.T) {
			home := contractHome(t)
			res, err := inject(home, contractClaude(), model.PersonaNeutral)
			if err != nil {
				t.Fatal(err)
			}
			wantFiles := []string{contractRulePath(home), contractStylePath(home), contractSettingsPath(home)}
			if !res.Changed || res.Warnings != nil {
				t.Fatalf("result = %+v, want Changed and no warnings", res)
			}
			contractWant(t, res.Files, wantFiles, "Files")

			if got, want := contractRead(t, contractRulePath(home)), contractLF(contractAsset(t, "claude/rule-commits.md")); got != want {
				t.Fatalf("rule file = %q, want the embedded rule with one final newline", got)
			}
			if got := contractRead(t, contractStylePath(home)); got != contractAsset(t, "claude/output-style-neutral.md") {
				t.Fatal("output style file differs from the embedded asset")
			}
			if got := contractRead(t, contractSettingsPath(home)); got != contractSettingsFresh {
				t.Fatalf("settings = %q, want %q", got, contractSettingsFresh)
			}
			for _, path := range wantFiles {
				contractMode(t, path, 0o644)
			}
			contractAbsent(t, contractPromptPath(home))

			again, err := inject(home, contractClaude(), model.PersonaNeutral)
			if err != nil {
				t.Fatal(err)
			}
			if again.Changed || again.Warnings != nil {
				t.Fatalf("second run = %+v, want unchanged", again)
			}
			contractWant(t, again.Files, wantFiles, "second run Files")
		})
	}
}

func TestContractClaudeUserScopeRetiresPromptBlock(t *testing.T) {
	other := "<!-- lsh:engram -->\nkeep me\n<!-- /lsh:engram -->\n"
	cases := []struct {
		name, before, after string
		stripped            bool
	}{
		{"block between user text", "intro\n\n" + contractBlock("old persona") + "\n" + other, "intro\n\n" + other, true},
		{"only the block", contractBlock("old persona"), "", true},
		{"no block", "intro\n\n" + other, "intro\n\n" + other, false},
		{"empty file", "", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := contractHome(t)
			contractWrite(t, contractPromptPath(home), tc.before, 0o600)
			res, err := persona.Inject(home, contractClaude(), model.PersonaNeutral)
			if err != nil {
				t.Fatal(err)
			}
			want := []string{contractRulePath(home)}
			if tc.stripped {
				want = append(want, contractPromptPath(home))
			}
			want = append(want, contractStylePath(home), contractSettingsPath(home))
			contractWant(t, res.Files, want, "Files")
			if got := contractRead(t, contractPromptPath(home)); got != tc.after {
				t.Fatalf("prompt = %q, want %q", got, tc.after)
			}
			contractMode(t, contractPromptPath(home), 0o600)

			again, err := persona.Inject(home, contractClaude(), model.PersonaNeutral)
			if err != nil {
				t.Fatal(err)
			}
			if again.Changed {
				t.Fatal("second run reported a change")
			}
			contractWant(t, again.Files, []string{contractRulePath(home), contractStylePath(home), contractSettingsPath(home)}, "second run Files")
		})
	}
}

func TestContractClaudeWorkspaceScopeWritesBlock(t *testing.T) {
	for name, inject := range map[string]injectFunc{"InjectWorkspace": persona.InjectWorkspace, "InjectForSyncWorkspace": persona.InjectForSyncWorkspace} {
		t.Run(name, func(t *testing.T) {
			ws := contractHome(t)
			contractWrite(t, contractPromptPath(ws), "# Mine\n\n"+contractBlock("stale")+"\ntail\n", 0o644)
			res, err := inject(ws, contractClaude(), model.PersonaNeutral)
			if err != nil {
				t.Fatal(err)
			}
			if !res.Changed || res.Warnings != nil {
				t.Fatalf("result = %+v", res)
			}
			wantFiles := []string{contractPromptPath(ws), contractStylePath(ws), contractSettingsPath(ws)}
			contractWant(t, res.Files, wantFiles, "Files")
			want := "# Mine\n\n" + contractBlock(contractAsset(t, "claude/persona-neutral-residual.md")) + "\ntail\n"
			if got := contractRead(t, contractPromptPath(ws)); got != want {
				t.Fatalf("prompt = %q, want %q", got, want)
			}
			contractAbsent(t, filepath.Join(ws, ".claude", "rules"))

			again, err := inject(ws, contractClaude(), model.PersonaNeutral)
			if err != nil {
				t.Fatal(err)
			}
			if again.Changed {
				t.Fatal("second run reported a change")
			}
			contractWant(t, again.Files, wantFiles, "second run Files")
		})
	}

	t.Run("creates the prompt file", func(t *testing.T) {
		ws := contractHome(t)
		if _, err := persona.InjectWorkspace(ws, contractClaude(), model.PersonaNeutral); err != nil {
			t.Fatal(err)
		}
		if got, want := contractRead(t, contractPromptPath(ws)), contractBlock(contractAsset(t, "claude/persona-neutral-residual.md")); got != want {
			t.Fatalf("prompt = %q, want %q", got, want)
		}
		contractMode(t, contractPromptPath(ws), 0o644)
	})
}

func TestContractPersonaWithoutOutputStyle(t *testing.T) {
	for _, id := range []model.PersonaID{"", "custom"} {
		t.Run("user/"+string(id), func(t *testing.T) {
			home := contractHome(t)
			res, err := persona.Inject(home, contractClaude(), id)
			if err != nil {
				t.Fatal(err)
			}
			contractWant(t, res.Files, []string{contractRulePath(home)}, "Files")
			if !res.Changed {
				t.Fatal("Changed = false")
			}
			contractAbsent(t, contractStylePath(home))
			contractAbsent(t, contractSettingsPath(home))
		})
		t.Run("workspace/"+string(id), func(t *testing.T) {
			ws := contractHome(t)
			res, err := persona.InjectWorkspace(ws, contractClaude(), id)
			if err != nil {
				t.Fatal(err)
			}
			contractWant(t, res.Files, []string{contractPromptPath(ws)}, "Files")
			contractAbsent(t, contractStylePath(ws))
			contractAbsent(t, contractSettingsPath(ws))
		})
	}
}

func TestContractAdapterWithoutSystemPromptIsNoOp(t *testing.T) {
	home := contractHome(t)
	adapter := contractAdapter{agent: model.AgentClaudeCode, outputStyles: true, promptFile: "P.md", styleDir: "styles", settings: "settings.json"}
	for name, inject := range map[string]injectFunc{
		"Inject": persona.Inject, "InjectWorkspace": persona.InjectWorkspace,
		"InjectForSync": persona.InjectForSync, "InjectForSyncWorkspace": persona.InjectForSyncWorkspace,
	} {
		res, err := inject(home, adapter, model.PersonaNeutral)
		if err != nil || res.Changed || res.Files != nil || res.Warnings != nil {
			t.Fatalf("%s = %+v, %v; want zero result", name, res, err)
		}
	}
	entries, err := os.ReadDir(home)
	if err != nil || len(entries) != 0 {
		t.Fatalf("home has %d entries (err %v), want none", len(entries), err)
	}
}

func TestContractGenericAdapterBranches(t *testing.T) {
	generic := contractBlock(assets.MustRead("generic/persona-neutral.md"))
	cases := []struct {
		name      string
		adapter   contractAdapter
		userScope bool
		wantFiles []string
		prompt    bool
	}{
		{
			name:      "no output styles",
			adapter:   contractAdapter{agent: "other", systemPrompt: true, promptFile: "P.md", styleDir: "styles", settings: "settings.json"},
			userScope: true, wantFiles: []string{"P.md"}, prompt: true,
		},
		{
			name:      "output styles on a non-Claude agent, user scope",
			adapter:   contractAdapter{agent: "other", systemPrompt: true, outputStyles: true, promptFile: "P.md", styleDir: "styles", settings: "settings.json"},
			userScope: true, wantFiles: []string{"P.md", "styles/neutral.md", "settings.json"}, prompt: true,
		},
		{
			name:      "Claude identity without output styles, user scope",
			adapter:   contractAdapter{agent: model.AgentClaudeCode, systemPrompt: true, promptFile: "P.md", styleDir: "styles", settings: "settings.json"},
			userScope: true, wantFiles: []string{"P.md"}, prompt: true,
		},
		{
			name:      "empty output style directory",
			adapter:   contractAdapter{agent: "other", systemPrompt: true, outputStyles: true, promptFile: "P.md", settings: "settings.json"},
			userScope: false, wantFiles: []string{"P.md", "settings.json"}, prompt: true,
		},
		{
			name:      "empty settings path",
			adapter:   contractAdapter{agent: "other", systemPrompt: true, outputStyles: true, promptFile: "P.md", styleDir: "styles"},
			userScope: false, wantFiles: []string{"P.md", "styles/neutral.md"}, prompt: true,
		},
		{
			name:      "other prompt strategy",
			adapter:   contractAdapter{agent: "other", systemPrompt: true, outputStyles: true, strategy: model.SystemPromptStrategy(1), promptFile: "P.md", styleDir: "styles", settings: "settings.json"},
			userScope: false, wantFiles: []string{"styles/neutral.md", "settings.json"}, prompt: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := contractHome(t)
			inject := persona.InjectWorkspace
			if tc.userScope {
				inject = persona.Inject
			}
			res, err := inject(home, tc.adapter, model.PersonaNeutral)
			if err != nil {
				t.Fatal(err)
			}
			want := make([]string, 0, len(tc.wantFiles))
			for _, rel := range tc.wantFiles {
				want = append(want, filepath.Join(home, filepath.FromSlash(rel)))
			}
			contractWant(t, res.Files, want, "Files")
			if tc.prompt {
				if got := contractRead(t, filepath.Join(home, "P.md")); got != generic {
					t.Fatalf("prompt = %q, want the generic persona block", got)
				}
			} else {
				contractAbsent(t, filepath.Join(home, "P.md"))
			}
			contractAbsent(t, filepath.Join(home, ".claude"))
			entries, err := os.ReadDir(home)
			if err != nil {
				t.Fatal(err)
			}
			roots := map[string]bool{}
			for _, rel := range tc.wantFiles {
				roots[strings.Split(rel, "/")[0]] = true
			}
			if len(entries) != len(roots) {
				t.Fatalf("home holds %d entries, want %d (%v)", len(entries), len(roots), roots)
			}
		})
	}
}

func TestContractClaudeWorkspaceUsesResidualAndGenericStaysGeneric(t *testing.T) {
	residual := assets.MustRead("claude/persona-neutral-residual.md")
	generic := assets.MustRead("generic/persona-neutral.md")
	if residual == generic {
		t.Skip("assets are identical; the dispatch is not observable")
	}
	ws := contractHome(t)
	// The residual asset is selected by agent identity plus output-style
	// support, not by the concrete adapter type.
	adapter := contractAdapter{agent: model.AgentClaudeCode, systemPrompt: true, outputStyles: true, promptFile: "P.md"}
	if _, err := persona.InjectWorkspace(ws, adapter, "custom"); err != nil {
		t.Fatal(err)
	}
	if got := contractRead(t, filepath.Join(ws, "P.md")); got != contractBlock(residual) {
		t.Fatalf("prompt = %q, want the residual block", got)
	}
}

func TestContractSettingsMergeKeepsUserDocument(t *testing.T) {
	home := contractHome(t)
	before := "// mine\n{\n\t\"model\": \"opus\", // keep\n\t\"outputStyle\": \"Other\",\n\t\"zeta\": [1, 2]\n}\n"
	after := "// mine\n{\n\t\"model\": \"opus\", // keep\n\t\"outputStyle\": \"Neutral\",\n\t\"zeta\": [1, 2]\n}\n"
	contractWrite(t, contractSettingsPath(home), before, 0o600)
	res, err := persona.Inject(home, contractClaude(), model.PersonaNeutral)
	if err != nil {
		t.Fatal(err)
	}
	if res.Warnings != nil {
		t.Fatalf("Warnings = %q, want none", res.Warnings)
	}
	if got := contractRead(t, contractSettingsPath(home)); got != after {
		t.Fatalf("settings = %q, want %q", got, after)
	}
	contractMode(t, contractSettingsPath(home), 0o600)

	t.Run("absent key is appended", func(t *testing.T) {
		home := contractHome(t)
		contractWrite(t, contractSettingsPath(home), "{\n  \"model\": \"opus\" // keep\n}\n", 0o644)
		if _, err := persona.Inject(home, contractClaude(), model.PersonaNeutral); err != nil {
			t.Fatal(err)
		}
		want := "{\n  \"model\": \"opus\", // keep\n  \"outputStyle\": \"Neutral\"\n}\n"
		if got := contractRead(t, contractSettingsPath(home)); got != want {
			t.Fatalf("settings = %q, want %q", got, want)
		}
	})
}

func TestContractSettingsFallbackWarnsAndNormalizes(t *testing.T) {
	const refusal = "refuse to merge JSONC settings; resolve duplicate keys and retry: "
	cases := []struct {
		name, before, after, cause string
	}{
		{
			name:   "duplicate keys",
			before: "{\"a\":1,\"a\":2} // c\n",
			after:  "{\n  \"a\": 2,\n  \"outputStyle\": \"Neutral\"\n}\n",
			cause:  refusal + "duplicate JSON key \"a\"",
		},
		{
			name:   "unparseable strict JSON document is replaced",
			before: "{not json\n",
			after:  contractSettingsFresh,
			cause:  refusal + "invalid character",
		},
		{
			name:   "truncated strict JSON document is replaced",
			before: "{\"a\": ",
			after:  contractSettingsFresh,
			cause:  refusal + "EOF",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := contractHome(t)
			path := contractSettingsPath(home)
			contractWrite(t, path, tc.before, 0o644)
			res, err := persona.Inject(home, contractClaude(), model.PersonaNeutral)
			if err != nil {
				t.Fatal(err)
			}
			prefix := "comments in " + path + " could not be preserved (" + tc.cause
			if len(res.Warnings) != 1 || !strings.HasPrefix(res.Warnings[0], prefix) ||
				!strings.HasSuffix(res.Warnings[0], "); the file was normalized to strict JSON") {
				t.Fatalf("Warnings = %q, want one warning starting with %q", res.Warnings, prefix)
			}
			if got := contractRead(t, path); got != tc.after {
				t.Fatalf("settings = %q, want %q", got, tc.after)
			}
			if !res.Changed || res.Files[len(res.Files)-1] != path {
				t.Fatalf("result = %+v", res)
			}
		})
	}
}

// A settings path ending in .jsonc has no strict fallback. A document whose
// refusal text mentions "invalid character" is left untouched with no error,
// yet the warning (whose text claims a normalization) is still emitted; a
// truncated document, whose refusal ends in "EOF", fails the call instead.
// Pinned as-is.
func TestContractMalformedJSONCSettings(t *testing.T) {
	adapter := contractAdapter{agent: "other", systemPrompt: true, outputStyles: true, strategy: model.SystemPromptStrategy(1), styleDir: "styles", settings: "settings.jsonc"}

	t.Run("invalid character is tolerated", func(t *testing.T) {
		home := contractHome(t)
		path := filepath.Join(home, "settings.jsonc")
		contractWrite(t, path, "{not json\n", 0o644)
		res, err := persona.Inject(home, adapter, model.PersonaNeutral)
		if err != nil {
			t.Fatal(err)
		}
		contractWant(t, res.Files, []string{filepath.Join(home, "styles", "neutral.md"), path}, "Files")
		if len(res.Warnings) != 1 || !strings.HasPrefix(res.Warnings[0], "comments in "+path+" could not be preserved (") ||
			!strings.HasSuffix(res.Warnings[0], "); the file was normalized to strict JSON") {
			t.Fatalf("Warnings = %q", res.Warnings)
		}
		if got := contractRead(t, path); got != "{not json\n" {
			t.Fatalf("settings = %q, want untouched", got)
		}
		again, err := persona.Inject(home, adapter, model.PersonaNeutral)
		if err != nil || again.Changed || len(again.Warnings) != 1 {
			t.Fatalf("second run = %+v, %v; want unchanged with the warning repeated", again, err)
		}
	})

	t.Run("truncated document is an error", func(t *testing.T) {
		home := contractHome(t)
		path := filepath.Join(home, "settings.jsonc")
		contractWrite(t, path, "{\"a\": ", 0o644)
		res, err := persona.Inject(home, adapter, model.PersonaNeutral)
		want := "refuse to merge JSONC settings; resolve duplicate keys and retry: EOF"
		if err == nil || err.Error() != want {
			t.Fatalf("error = %v, want %q", err, want)
		}
		if res.Files != nil || res.Changed || res.Warnings != nil {
			t.Fatalf("result = %+v, want zero value", res)
		}
		if got := contractRead(t, path); got != "{\"a\": " {
			t.Fatalf("settings = %q, want untouched", got)
		}
	})
}

func TestContractSymlinkedSettingsAreRefusedAfterEarlierWrites(t *testing.T) {
	home := contractHome(t)
	path := contractSettingsPath(home)
	target := filepath.Join(home, "dotfiles", "settings.json")
	contractWrite(t, target, "{\"model\":\"opus\"}\n", 0o644)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	res, err := persona.Inject(home, contractClaude(), model.PersonaNeutral)
	want := "read existing file \"" + path + "\": refusing to read symlink \"" + path + "\""
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %q", err, want)
	}
	if res.Changed || res.Files != nil || res.Warnings != nil {
		t.Fatalf("result = %+v, want zero value", res)
	}
	if got := contractRead(t, target); got != "{\"model\":\"opus\"}\n" {
		t.Fatalf("symlink target changed: %q", got)
	}
	if link, err := os.Readlink(path); err != nil || link != target {
		t.Fatalf("symlink changed: %q, %v", link, err)
	}
	// No rollback: the steps that ran before the failure stay on disk.
	for _, earlier := range []string{contractRulePath(home), contractStylePath(home)} {
		if _, err := os.Stat(earlier); err != nil {
			t.Fatalf("%s should have been written before the failure: %v", earlier, err)
		}
	}
}

func TestContractReadErrors(t *testing.T) {
	t.Run("settings path is a directory", func(t *testing.T) {
		home := contractHome(t)
		path := contractSettingsPath(home)
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
		res, err := persona.Inject(home, contractClaude(), model.PersonaNeutral)
		if err == nil || !strings.HasPrefix(err.Error(), "read json file \""+path+"\": ") {
			t.Fatalf("error = %v, want read json file prefix", err)
		}
		if res.Files != nil || res.Changed {
			t.Fatalf("result = %+v, want zero value", res)
		}
	})

	t.Run("prompt path is a directory", func(t *testing.T) {
		ws := contractHome(t)
		path := contractPromptPath(ws)
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
		res, err := persona.InjectWorkspace(ws, contractClaude(), model.PersonaNeutral)
		if err == nil || !strings.HasPrefix(err.Error(), "read file \""+path+"\": ") {
			t.Fatalf("error = %v, want read file prefix", err)
		}
		if res.Files != nil || res.Changed {
			t.Fatalf("result = %+v, want zero value", res)
		}
		contractAbsent(t, contractStylePath(ws))
		contractAbsent(t, contractSettingsPath(ws))
	})

	t.Run("user scope prompt path is a directory", func(t *testing.T) {
		home := contractHome(t)
		path := contractPromptPath(home)
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
		_, err := persona.Inject(home, contractClaude(), model.PersonaNeutral)
		if err == nil || !strings.HasPrefix(err.Error(), "read file \""+path+"\": ") {
			t.Fatalf("error = %v, want read file prefix", err)
		}
		// The rule file is written before the prompt is inspected.
		if _, statErr := os.Stat(contractRulePath(home)); statErr != nil {
			t.Fatalf("rule file missing: %v", statErr)
		}
		contractAbsent(t, contractStylePath(home))
		contractAbsent(t, contractSettingsPath(home))
	})

	t.Run("rules directory is a file", func(t *testing.T) {
		home := contractHome(t)
		contractWrite(t, filepath.Join(home, ".claude", "rules"), "x", 0o644)
		res, err := persona.Inject(home, contractClaude(), model.PersonaNeutral)
		if err == nil {
			t.Fatal("error = nil")
		}
		if res.Files != nil || res.Changed {
			t.Fatalf("result = %+v, want zero value", res)
		}
		contractAbsent(t, contractStylePath(home))
		contractAbsent(t, contractSettingsPath(home))
		if got := contractRead(t, filepath.Join(home, ".claude", "rules")); got != "x" {
			t.Fatalf("blocking file changed: %q", got)
		}
	})
}

func TestContractRepairsDriftedManagedFiles(t *testing.T) {
	home := contractHome(t)
	if _, err := persona.Inject(home, contractClaude(), model.PersonaNeutral); err != nil {
		t.Fatal(err)
	}
	contractWrite(t, contractStylePath(home), "edited", 0o600)
	if err := os.Chmod(contractStylePath(home), 0o600); err != nil {
		t.Fatal(err)
	}
	contractWrite(t, contractRulePath(home), "edited", 0o644)
	res, err := persona.InjectForSync(home, contractClaude(), model.PersonaNeutral)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Changed {
		t.Fatal("Changed = false after drift")
	}
	if got := contractRead(t, contractStylePath(home)); got != assets.MustRead("claude/output-style-neutral.md") {
		t.Fatal("output style was not restored")
	}
	// An existing file keeps its mode.
	contractMode(t, contractStylePath(home), 0o600)
	if got := contractRead(t, contractRulePath(home)); got != contractLF(assets.MustRead("claude/rule-commits.md")) {
		t.Fatal("rule file was not restored")
	}
}
