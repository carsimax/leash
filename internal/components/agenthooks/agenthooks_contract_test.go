package agenthooks_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agenthooks"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// contractAdapter wraps the real Claude adapter and lets a test replace the
// agent identifier and the settings path.
type contractAdapter struct {
	agents.Adapter
	agent        model.AgentID
	settingsPath *string
}

func (a contractAdapter) Agent() model.AgentID {
	if a.agent != "" {
		return a.agent
	}
	return a.Adapter.Agent()
}

func (a contractAdapter) SettingsPath(home string) string {
	if a.settingsPath != nil {
		return *a.settingsPath
	}
	return a.Adapter.SettingsPath(home)
}

const (
	contractStopCommand   = "lsh review stop-hook --agent claude-code"
	contractRetiredPrompt = `lsh skill-registry refresh --quiet --no-gitignore --cwd "${CLAUDE_PROJECT_DIR:-$PWD}" || true`
	contractRetiredPWD    = `lsh skill-registry refresh --quiet --no-gitignore --cwd "$PWD" || true`
	contractToolMatcher   = "Bash|Read|Edit|Write|MultiEdit|NotebookEdit|Grep|Glob|LS|Agent|Task"
	contractStartMatcher  = "startup|resume|clear|compact"
)

// contractFreshSettings is the exact document a first install writes.
const contractFreshSettings = `{
  "hooks": {
    "PostToolUse": [
      {
        "hooks": [
          {
            "command": "lsh guard post-tool",
            "timeout": 10,
            "type": "command"
          }
        ],
        "matcher": ""
      }
    ],
    "PreToolUse": [
      {
        "hooks": [
          {
            "command": "lsh guard pre-tool",
            "timeout": 10,
            "type": "command"
          }
        ],
        "matcher": "Bash|Read|Edit|Write|MultiEdit|NotebookEdit|Grep|Glob|LS|Agent|Task"
      }
    ],
    "SessionEnd": [
      {
        "hooks": [
          {
            "command": "lsh session end",
            "timeout": 10,
            "type": "command"
          }
        ],
        "matcher": ""
      }
    ],
    "SessionStart": [
      {
        "hooks": [
          {
            "command": "lsh review stop-hook --agent claude-code",
            "timeout": 30,
            "type": "command"
          }
        ],
        "matcher": "startup|resume|clear|compact"
      },
      {
        "hooks": [
          {
            "command": "lsh session start",
            "timeout": 30,
            "type": "command"
          }
        ],
        "matcher": "startup|resume|clear|compact"
      }
    ],
    "Stop": [
      {
        "hooks": [
          {
            "command": "lsh review stop-hook --agent claude-code",
            "timeout": 60,
            "type": "command"
          }
        ],
        "matcher": ""
      }
    ],
    "UserPromptSubmit": [
      {
        "hooks": [
          {
            "command": "lsh guard prompt",
            "timeout": 10,
            "type": "command"
          }
        ],
        "matcher": ""
      }
    ]
  }
}
`

func contractHome(t *testing.T) (home, settings string) {
	t.Helper()
	home = t.TempDir()
	t.Setenv("HOME", home)
	return home, filepath.Join(home, ".claude", "settings.json")
}

func contractSeed(t *testing.T, path, content string, mode os.FileMode) {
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

func contractRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func contractDecode(t *testing.T, path string) map[string]any {
	t.Helper()
	var root map[string]any
	if err := json.Unmarshal([]byte(contractRead(t, path)), &root); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return root
}

// contractCommands lists, per matcher group of one event, the commands it runs.
func contractCommands(t *testing.T, root map[string]any, event string) [][]string {
	t.Helper()
	hooks, _ := root["hooks"].(map[string]any)
	groups, _ := hooks[event].([]any)
	out := make([][]string, 0, len(groups))
	for _, group := range groups {
		entry, _ := group.(map[string]any)
		list, _ := entry["hooks"].([]any)
		commands := make([]string, 0, len(list))
		for _, hook := range list {
			h, _ := hook.(map[string]any)
			command, _ := h["command"].(string)
			commands = append(commands, command)
		}
		out = append(out, commands)
	}
	return out
}

func contractWantError(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("error = nil, want %q", want)
	}
	if err.Error() != want {
		t.Fatalf("error = %q, want %q", err.Error(), want)
	}
}

func contractWantZero(t *testing.T, got agenthooks.Result) {
	t.Helper()
	if got.Changed || got.Files != nil {
		t.Fatalf("result = %+v, want the zero Result", got)
	}
}

func TestContractCommandConstants(t *testing.T) {
	want := map[string]string{
		agenthooks.GuardPreToolCommand:  "lsh guard pre-tool",
		agenthooks.GuardPostToolCommand: "lsh guard post-tool",
		agenthooks.GuardPromptCommand:   "lsh guard prompt",
		agenthooks.SessionStartCommand:  "lsh session start",
		agenthooks.SessionEndCommand:    "lsh session end",
	}
	for got, expected := range want {
		if got != expected {
			t.Errorf("constant = %q, want %q", got, expected)
		}
	}
}

func TestContractInstallCreatesSettingsWithExactDocument(t *testing.T) {
	home, path := contractHome(t)

	got, err := agenthooks.InstallRetainedClaudeHooks(home, claude.NewAdapter())
	if err != nil {
		t.Fatal(err)
	}
	if !got.Changed || !reflect.DeepEqual(got.Files, []string{path}) {
		t.Fatalf("result = %+v, want changed with %s", got, path)
	}
	if content := contractRead(t, path); content != contractFreshSettings {
		t.Fatalf("settings =\n%s\nwant\n%s", content, contractFreshSettings)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o644 {
		t.Fatalf("mode = %v, want 0644", info.Mode().Perm())
	}
}

func TestContractInstallIsIdempotent(t *testing.T) {
	home, path := contractHome(t)
	adapter := claude.NewAdapter()
	if _, err := agenthooks.InstallRetainedClaudeHooks(home, adapter); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}

	got, err := agenthooks.InstallRetainedClaudeHooks(home, adapter)
	if err != nil {
		t.Fatal(err)
	}
	if got.Changed || !reflect.DeepEqual(got.Files, []string{path}) {
		t.Fatalf("second result = %+v, want unchanged with %s", got, path)
	}
	after, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(before, after) || !before.ModTime().Equal(after.ModTime()) {
		t.Fatal("second install rewrote the settings file")
	}
}

func TestContractInstallTreatsBlankFileAsEmptyObject(t *testing.T) {
	for name, seed := range map[string]string{"empty": "", "whitespace": " \n\t\n"} {
		t.Run(name, func(t *testing.T) {
			home, path := contractHome(t)
			contractSeed(t, path, seed, 0o644)
			got, err := agenthooks.InstallRetainedClaudeHooks(home, claude.NewAdapter())
			if err != nil || !got.Changed {
				t.Fatalf("result = %+v, %v; want a change", got, err)
			}
			if content := contractRead(t, path); content != contractFreshSettings {
				t.Fatalf("settings = %s", content)
			}
		})
	}
}

func TestContractInstallKeepsUserContentAndFileMode(t *testing.T) {
	home, path := contractHome(t)
	contractSeed(t, path, `{"zeta":true,"model":"opus","hooks":{"Stop":[{"matcher":"","hooks":[{"type":"command","command":"mine stop"}]}],"Notification":[{"hooks":[{"type":"command","command":"mine notify"}]}]}}`, 0o600)

	got, err := agenthooks.InstallRetainedClaudeHooks(home, claude.NewAdapter())
	if err != nil || !got.Changed {
		t.Fatalf("result = %+v, %v; want a change", got, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v, want the existing 0600", info.Mode().Perm())
	}
	root := contractDecode(t, path)
	if root["model"] != "opus" || root["zeta"] != true {
		t.Fatalf("user members lost: %v", root)
	}
	if got := contractCommands(t, root, "Stop"); !reflect.DeepEqual(got, [][]string{{"mine stop"}, {contractStopCommand}}) {
		t.Fatalf("Stop groups = %v, want the user group first and the managed group appended", got)
	}
	if got := contractCommands(t, root, "Notification"); !reflect.DeepEqual(got, [][]string{{"mine notify"}}) {
		t.Fatalf("Notification groups = %v", got)
	}
	if got := contractCommands(t, root, "SessionStart"); !reflect.DeepEqual(got, [][]string{{contractStopCommand}, {agenthooks.SessionStartCommand}}) {
		t.Fatalf("SessionStart groups = %v", got)
	}
	// Strict JSON is normalized: sorted keys, two-space indentation, one LF.
	content := contractRead(t, path)
	if !strings.HasPrefix(content, "{\n  \"hooks\": {\n") || !strings.HasSuffix(content, "  \"model\": \"opus\",\n  \"zeta\": true\n}\n") {
		t.Fatalf("settings not normalized:\n%s", content)
	}
}

func TestContractInstallRecognizesCommandAnywhereInAGroup(t *testing.T) {
	home, path := contractHome(t)
	contractSeed(t, path, `{"hooks":{"PostToolUse":[{"matcher":"","hooks":[{"type":"command","command":"mine first"},{"type":"command","command":"lsh guard post-tool","timeout":99}]}]}}`, 0o644)

	if _, err := agenthooks.InstallRetainedClaudeHooks(home, claude.NewAdapter()); err != nil {
		t.Fatal(err)
	}
	root := contractDecode(t, path)
	if got := contractCommands(t, root, "PostToolUse"); !reflect.DeepEqual(got, [][]string{{"mine first", "lsh guard post-tool"}}) {
		t.Fatalf("PostToolUse groups = %v, want no second managed group", got)
	}
	hook := root["hooks"].(map[string]any)["PostToolUse"].([]any)[0].(map[string]any)["hooks"].([]any)[1].(map[string]any)
	if hook["timeout"] != float64(99) {
		t.Fatalf("timeout = %v, want the existing 99 kept", hook["timeout"])
	}
}

func TestContractInstallRefreshesMatcherOfExistingGroup(t *testing.T) {
	cases := map[string]string{
		"older matcher":  `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"lsh guard pre-tool","timeout":10}]}]}}`,
		"absent matcher": `{"hooks":{"PreToolUse":[{"hooks":[{"type":"command","command":"lsh guard pre-tool","timeout":10}]}]}}`,
	}
	for name, seed := range cases {
		t.Run(name, func(t *testing.T) {
			home, path := contractHome(t)
			contractSeed(t, path, seed, 0o644)
			got, err := agenthooks.InstallRetainedClaudeHooks(home, claude.NewAdapter())
			if err != nil || !got.Changed {
				t.Fatalf("result = %+v, %v; want a change", got, err)
			}
			groups := contractDecode(t, path)["hooks"].(map[string]any)["PreToolUse"].([]any)
			if len(groups) != 1 {
				t.Fatalf("PreToolUse has %d groups, want 1", len(groups))
			}
			if matcher := groups[0].(map[string]any)["matcher"]; matcher != contractToolMatcher {
				t.Fatalf("matcher = %v, want %q", matcher, contractToolMatcher)
			}
		})
	}
}

func TestContractInstallMatcherOnlyDifferenceIsTheOnlyChange(t *testing.T) {
	home, path := contractHome(t)
	seed := strings.Replace(contractFreshSettings, `"matcher": "`+contractStartMatcher+`"`, `"matcher": "startup"`, 1)
	contractSeed(t, path, seed, 0o644)
	got, err := agenthooks.InstallRetainedClaudeHooks(home, claude.NewAdapter())
	if err != nil || !got.Changed {
		t.Fatalf("result = %+v, %v; want a change", got, err)
	}
	if content := contractRead(t, path); content != contractFreshSettings {
		t.Fatalf("settings =\n%s", content)
	}
}

func TestContractInstallIgnoresOtherAgentsAndEmptySettingsPath(t *testing.T) {
	home, path := contractHome(t)
	empty := ""

	got, err := agenthooks.InstallRetainedClaudeHooks(home, contractAdapter{Adapter: claude.NewAdapter(), agent: "other-agent"})
	if err != nil {
		t.Fatal(err)
	}
	contractWantZero(t, got)

	got, err = agenthooks.InstallRetainedClaudeHooks(home, contractAdapter{Adapter: claude.NewAdapter(), settingsPath: &empty})
	if err != nil {
		t.Fatal(err)
	}
	contractWantZero(t, got)

	got, err = agenthooks.RetireSkillRegistryHook(home, contractAdapter{Adapter: claude.NewAdapter(), agent: "other-agent"})
	if err != nil {
		t.Fatal(err)
	}
	contractWantZero(t, got)

	got, err = agenthooks.RetireSkillRegistryHook(home, contractAdapter{Adapter: claude.NewAdapter(), settingsPath: &empty})
	if err != nil {
		t.Fatal(err)
	}
	contractWantZero(t, got)

	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("settings file was created: %v", err)
	}
}

func TestContractInstallUsesTheAdapterSettingsPath(t *testing.T) {
	home, defaultPath := contractHome(t)
	custom := filepath.Join(home, "elsewhere", "conf.json")
	got, err := agenthooks.InstallRetainedClaudeHooks(home, contractAdapter{Adapter: claude.NewAdapter(), settingsPath: &custom})
	if err != nil {
		t.Fatal(err)
	}
	if !got.Changed || !reflect.DeepEqual(got.Files, []string{custom}) {
		t.Fatalf("result = %+v", got)
	}
	if content := contractRead(t, custom); content != contractFreshSettings {
		t.Fatalf("settings = %s", content)
	}
	if _, err := os.Lstat(defaultPath); !os.IsNotExist(err) {
		t.Fatalf("default settings path was written: %v", err)
	}
}

func TestContractInstallErrorsLeaveFileUnchanged(t *testing.T) {
	cases := []struct {
		name, seed string
		want       func(path string) string
	}{
		{"hooks is an array", `{"hooks":[]}`, func(p string) string {
			return `Claude settings "` + p + `" has unsupported hooks shape: want object`
		}},
		{"hooks is null", `{"hooks":null}`, func(p string) string {
			return `Claude settings "` + p + `" has unsupported hooks shape: want object`
		}},
		{"event is an object", `{"hooks":{"Stop":{}}}`, func(p string) string {
			return `Claude settings "` + p + `" has unsupported hooks.Stop shape: want array`
		}},
		{"later event is a string", `{"hooks":{"UserPromptSubmit":"x"}}`, func(p string) string {
			return `Claude settings "` + p + `" has unsupported hooks.UserPromptSubmit shape: want array`
		}},
		{"root is an array", `[1]`, func(p string) string {
			return `parse Claude settings "` + p + `": json: cannot unmarshal array into Go value of type map[string]interface {}`
		}},
		{"comment inside hooks", "{\n  \"hooks\": {\n    // mine\n    \"Stop\": []\n  }\n}\n", func(p string) string {
			return `rewrite Claude settings "` + p + `": refuse to rewrite JSONC "hooks" with nested comments; move comments outside this value before retrying`
		}},
		{"duplicate key in JSONC", "// c\n{\"a\":1,\"a\":2}\n", func(p string) string {
			return `rewrite Claude settings "` + p + `": refuse to merge JSONC settings; resolve duplicate keys and retry: duplicate JSON key "a"`
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home, path := contractHome(t)
			contractSeed(t, path, tc.seed, 0o640)
			got, err := agenthooks.InstallRetainedClaudeHooks(home, claude.NewAdapter())
			contractWantError(t, err, tc.want(path))
			contractWantZero(t, got)
			if content := contractRead(t, path); content != tc.seed {
				t.Fatalf("file changed to %q", content)
			}
		})
	}
}

func TestContractInstallRejectsUnparseableSettings(t *testing.T) {
	home, path := contractHome(t)
	contractSeed(t, path, "{not json\n", 0o644)
	got, err := agenthooks.InstallRetainedClaudeHooks(home, claude.NewAdapter())
	if err == nil || !strings.HasPrefix(err.Error(), `parse Claude settings "`+path+`": `) {
		t.Fatalf("error = %v, want the parse prefix", err)
	}
	contractWantZero(t, got)
	if content := contractRead(t, path); content != "{not json\n" {
		t.Fatalf("file changed to %q", content)
	}
}

func TestContractNonRegularSettingsPathIsRefused(t *testing.T) {
	t.Run("directory", func(t *testing.T) {
		home, path := contractHome(t)
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
		want := `hook settings "` + path + `" is not a regular file`
		got, err := agenthooks.InstallRetainedClaudeHooks(home, claude.NewAdapter())
		contractWantError(t, err, want)
		contractWantZero(t, got)
		got, err = agenthooks.RetireSkillRegistryHook(home, claude.NewAdapter())
		contractWantError(t, err, want)
		contractWantZero(t, got)
	})
	t.Run("symlink", func(t *testing.T) {
		home, path := contractHome(t)
		target := filepath.Join(home, "real-settings.json")
		seed := `{"hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":` + string(mustQuote(contractRetiredPrompt)) + `}]}]}}`
		contractSeed(t, target, seed, 0o644)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, path); err != nil {
			t.Fatal(err)
		}
		want := `hook settings "` + path + `" is not a regular file`
		_, err := agenthooks.InstallRetainedClaudeHooks(home, claude.NewAdapter())
		contractWantError(t, err, want)
		_, err = agenthooks.RetireSkillRegistryHook(home, claude.NewAdapter())
		contractWantError(t, err, want)
		if content := contractRead(t, target); content != seed {
			t.Fatalf("link target changed to %q", content)
		}
		if info, err := os.Lstat(path); err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("link replaced: %v %v", info, err)
		}
	})
}

func mustQuote(value string) []byte {
	out, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return out
}

func TestContractInstallKeepsJSONCTextOutsideHooks(t *testing.T) {
	home, path := contractHome(t)
	seed := "// header\n{\n\t\"model\": \"opus\", // keep\n\t\"hooks\": {\"Notification\": []},\n\t\"zeta\": [1, 2,],\n}\n"
	contractSeed(t, path, seed, 0o644)

	got, err := agenthooks.InstallRetainedClaudeHooks(home, claude.NewAdapter())
	if err != nil || !got.Changed {
		t.Fatalf("result = %+v, %v; want a change", got, err)
	}
	content := contractRead(t, path)
	for _, keep := range []string{"// header\n{\n\t\"model\": \"opus\", // keep\n\t\"hooks\": {", "},\n\t\"zeta\": [1, 2,],\n}\n"} {
		if !strings.Contains(content, keep) {
			t.Fatalf("JSONC text %q not preserved in:\n%s", keep, content)
		}
	}
	for _, command := range []string{contractStopCommand, agenthooks.GuardPreToolCommand, agenthooks.GuardPostToolCommand, agenthooks.GuardPromptCommand, agenthooks.SessionStartCommand, agenthooks.SessionEndCommand} {
		if !strings.Contains(content, `"command": "`+command+`"`) {
			t.Fatalf("command %q missing from:\n%s", command, content)
		}
	}
	if !strings.Contains(content, `"Notification": []`) {
		t.Fatalf("user event lost:\n%s", content)
	}

	again, err := agenthooks.InstallRetainedClaudeHooks(home, claude.NewAdapter())
	if err != nil || again.Changed {
		t.Fatalf("second result = %+v, %v; want no change", again, err)
	}
	if contractRead(t, path) != content {
		t.Fatal("second install changed the JSONC file")
	}
}

// Pinned as-is: a strict JSON rewrite goes through float64 and the default
// string escaping, so big integers lose digits and <, > and & become escapes.
func TestContractInstallStrictRewriteNormalizesNumbersAndEscapes(t *testing.T) {
	home, path := contractHome(t)
	contractSeed(t, path, `{"big":12345678901234567890,"ratio":1.0,"html":"a<b&c>d"}`, 0o644)
	if _, err := agenthooks.InstallRetainedClaudeHooks(home, claude.NewAdapter()); err != nil {
		t.Fatal(err)
	}
	content := contractRead(t, path)
	for _, want := range []string{`"big": 12345678901234567000`, "\"ratio\": 1\n", `"html": "a\u003cb\u0026c\u003ed"`} {
		if !strings.Contains(content, want) {
			t.Fatalf("want %s in:\n%s", want, content)
		}
	}
}

func TestContractRetireMissingFileIsNotCreated(t *testing.T) {
	home, path := contractHome(t)
	got, err := agenthooks.RetireSkillRegistryHook(home, claude.NewAdapter())
	if err != nil {
		t.Fatal(err)
	}
	contractWantZero(t, got)
	if _, err := os.Lstat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Fatalf("config directory was created: %v", err)
	}
}

func TestContractRetireLeavesCleanFilesUntouched(t *testing.T) {
	cases := map[string]string{
		"no hooks member":       `{"model":"opus"}`,
		"hooks not an object":   `{"hooks":[]}`,
		"no prompt event":       `{"hooks":{"Stop":[]}}`,
		"event not an array":    `{"hooks":{"UserPromptSubmit":{}}}`,
		"only user commands":    `{"hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":"mine"}]}]}}`,
		"edited managed text":   `{"hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":"lsh skill-registry refresh --quiet"}]}]}}`,
		"retired in other hook": `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":` + string(mustQuote(contractRetiredPrompt)) + `}]}]}}`,
		"blank file":            "",
		"null document":         "null",
	}
	for name, seed := range cases {
		t.Run(name, func(t *testing.T) {
			home, path := contractHome(t)
			contractSeed(t, path, seed, 0o600)
			before, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			got, err := agenthooks.RetireSkillRegistryHook(home, claude.NewAdapter())
			if err != nil {
				t.Fatal(err)
			}
			if got.Changed || !reflect.DeepEqual(got.Files, []string{path}) {
				t.Fatalf("result = %+v, want unchanged with the path", got)
			}
			after, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if contractRead(t, path) != seed || !os.SameFile(before, after) {
				t.Fatal("clean file was rewritten")
			}
		})
	}
}

func TestContractRetireRemovesOnlyTheTwoExactCommands(t *testing.T) {
	home, path := contractHome(t)
	seed := `{"model":"opus","hooks":{"Stop":[{"hooks":[{"type":"command","command":"keep stop"}]}],"UserPromptSubmit":[` +
		`{"matcher":"a","hooks":[{"type":"command","command":` + string(mustQuote(contractRetiredPrompt)) + `}]},` +
		`{"matcher":"b","hooks":[{"type":"command","command":"mine"},{"type":"command","command":` + string(mustQuote(contractRetiredPWD)) + `}]},` +
		`"not an object",` +
		`{"matcher":"c"},` +
		`{"matcher":"d","hooks":[{"type":"command","command":"lsh guard prompt"}]}` +
		`]}}`
	contractSeed(t, path, seed, 0o600)

	got, err := agenthooks.RetireSkillRegistryHook(home, claude.NewAdapter())
	if err != nil {
		t.Fatal(err)
	}
	if !got.Changed || !reflect.DeepEqual(got.Files, []string{path}) {
		t.Fatalf("result = %+v", got)
	}
	want := `{
  "hooks": {
    "Stop": [
      {
        "hooks": [
          {
            "command": "keep stop",
            "type": "command"
          }
        ]
      }
    ],
    "UserPromptSubmit": [
      {
        "hooks": [
          {
            "command": "mine",
            "type": "command"
          }
        ],
        "matcher": "b"
      },
      "not an object",
      {
        "matcher": "c"
      },
      {
        "hooks": [
          {
            "command": "lsh guard prompt",
            "type": "command"
          }
        ],
        "matcher": "d"
      }
    ]
  },
  "model": "opus"
}
`
	if content := contractRead(t, path); content != want {
		t.Fatalf("settings =\n%s\nwant\n%s", content, want)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v, want 0600 kept", info.Mode().Perm())
	}

	again, err := agenthooks.RetireSkillRegistryHook(home, claude.NewAdapter())
	if err != nil || again.Changed || !reflect.DeepEqual(again.Files, []string{path}) {
		t.Fatalf("second result = %+v, %v", again, err)
	}
}

func TestContractRetireDropsEmptiedEventButKeepsHooksObject(t *testing.T) {
	home, path := contractHome(t)
	contractSeed(t, path, `{"hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":`+string(mustQuote(contractRetiredPrompt))+`}]}]}}`, 0o644)
	got, err := agenthooks.RetireSkillRegistryHook(home, claude.NewAdapter())
	if err != nil || !got.Changed {
		t.Fatalf("result = %+v, %v", got, err)
	}
	if content := contractRead(t, path); content != "{\n  \"hooks\": {}\n}\n" {
		t.Fatalf("settings = %q", content)
	}
}

func TestContractRetireKeepsJSONCComments(t *testing.T) {
	home, path := contractHome(t)
	seed := "// header\n{\n  \"model\": \"opus\", // keep\n  \"hooks\": {\"UserPromptSubmit\": [{\"hooks\": [{\"type\": \"command\", \"command\": " + string(mustQuote(contractRetiredPrompt)) + "}]}], \"Stop\": []},\n}\n"
	contractSeed(t, path, seed, 0o644)
	got, err := agenthooks.RetireSkillRegistryHook(home, claude.NewAdapter())
	if err != nil || !got.Changed {
		t.Fatalf("result = %+v, %v", got, err)
	}
	want := "// header\n{\n  \"model\": \"opus\", // keep\n  \"hooks\": {\n    \"Stop\": []\n  },\n}\n"
	if content := contractRead(t, path); content != want {
		t.Fatalf("settings = %q, want %q", content, want)
	}
}

func TestContractRetireErrorsLeaveFileUnchanged(t *testing.T) {
	t.Run("unparseable", func(t *testing.T) {
		home, path := contractHome(t)
		contractSeed(t, path, "{not json\n", 0o644)
		got, err := agenthooks.RetireSkillRegistryHook(home, claude.NewAdapter())
		if err == nil || !strings.HasPrefix(err.Error(), `parse hook settings "`+path+`": `) {
			t.Fatalf("error = %v, want the parse prefix", err)
		}
		contractWantZero(t, got)
		if contractRead(t, path) != "{not json\n" {
			t.Fatal("file changed")
		}
	})
	t.Run("comment inside hooks", func(t *testing.T) {
		home, path := contractHome(t)
		seed := "{\n  \"hooks\": {\n    // mine\n    \"UserPromptSubmit\": [{\"hooks\": [{\"command\": " + string(mustQuote(contractRetiredPWD)) + "}]}]\n  }\n}\n"
		contractSeed(t, path, seed, 0o644)
		got, err := agenthooks.RetireSkillRegistryHook(home, claude.NewAdapter())
		contractWantError(t, err, `rewrite hook settings "`+path+`": refuse to rewrite JSONC "hooks" with nested comments; move comments outside this value before retrying`)
		contractWantZero(t, got)
		if contractRead(t, path) != seed {
			t.Fatal("file changed")
		}
	})
}

func TestContractInstallAfterRetireConverges(t *testing.T) {
	home, path := contractHome(t)
	contractSeed(t, path, `{"hooks":{"UserPromptSubmit":[{"matcher":"","hooks":[{"type":"command","command":`+string(mustQuote(contractRetiredPrompt))+`}]}]}}`, 0o644)
	adapter := claude.NewAdapter()
	if _, err := agenthooks.InstallRetainedClaudeHooks(home, adapter); err != nil {
		t.Fatal(err)
	}
	if _, err := agenthooks.RetireSkillRegistryHook(home, adapter); err != nil {
		t.Fatal(err)
	}
	if content := contractRead(t, path); content != contractFreshSettings {
		t.Fatalf("settings =\n%s", content)
	}
}
