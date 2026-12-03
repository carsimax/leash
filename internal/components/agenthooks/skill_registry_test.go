package agenthooks

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

const retiredRefresh = `lsh skill-registry refresh --quiet --no-gitignore --cwd "${CLAUDE_PROJECT_DIR:-$PWD}" || true`

func TestRetireSkillRegistryHookRemovesOnlyManagedEntry(t *testing.T) {
	adapter, err := agents.NewAdapter(model.AgentClaudeCode)
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	path := adapter.SettingsPath(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	seed := `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"echo keep"}]}],"UserPromptSubmit":[` +
		`{"matcher":"","hooks":[{"type":"command","command":` + mustJSON(t, retiredRefresh) + `}]},` +
		`{"matcher":"","hooks":[{"type":"command","command":"echo mine"},{"type":"command","command":` + mustJSON(t, retiredRefresh) + `}]},` +
		`{"matcher":"x","hooks":[{"type":"command","command":"lsh skill-registry refresh --quiet --cwd /elsewhere"}]}]}}`
	if err := os.WriteFile(path, []byte(seed), 0o644); err != nil {
		t.Fatal(err)
	}
	first, err := RetireSkillRegistryHook(home, adapter)
	if err != nil || !first.Changed {
		t.Fatalf("first retire: %+v %v", first, err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(after), "--no-gitignore") {
		t.Fatalf("retired refresh still present: %s", after)
	}
	for _, kept := range []string{"echo keep", "echo mine", "--cwd /elsewhere"} {
		if !strings.Contains(string(after), kept) {
			t.Fatalf("unrelated hook %q lost: %s", kept, after)
		}
	}
	second, err := RetireSkillRegistryHook(home, adapter)
	if err != nil || second.Changed {
		t.Fatalf("second retire: %+v %v", second, err)
	}
	if again, err := os.ReadFile(path); err != nil || string(again) != string(after) {
		t.Fatalf("repeat changed bytes: %v", err)
	}
}

func TestRetireSkillRegistryHookDropsEmptyEvent(t *testing.T) {
	adapter, _ := agents.NewAdapter(model.AgentClaudeCode)
	home := t.TempDir()
	path := adapter.SettingsPath(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	seed := `{"hooks":{"UserPromptSubmit":[{"matcher":"","hooks":[{"type":"command","command":` + mustJSON(t, retiredRefresh) + `}]}]}}`
	if err := os.WriteFile(path, []byte(seed), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := RetireSkillRegistryHook(home, adapter); err != nil || !got.Changed {
		t.Fatalf("retire: %+v %v", got, err)
	}
	after, _ := os.ReadFile(path)
	if strings.Contains(string(after), "UserPromptSubmit") {
		t.Fatalf("empty event kept: %s", after)
	}
}

func TestRetireSkillRegistryHookNeverCreatesSettings(t *testing.T) {
	adapter, _ := agents.NewAdapter(model.AgentClaudeCode)
	home := t.TempDir()
	got, err := RetireSkillRegistryHook(home, adapter)
	if err != nil || got.Changed {
		t.Fatalf("retire on missing settings: %+v %v", got, err)
	}
	if _, err := os.Stat(adapter.SettingsPath(home)); !os.IsNotExist(err) {
		t.Fatalf("settings created: %v", err)
	}
}

func TestRetireSkillRegistryHookRejectsSymlinkWithoutChangingTarget(t *testing.T) {
	adapter, _ := agents.NewAdapter(model.AgentClaudeCode)
	home := t.TempDir()
	path := adapter.SettingsPath(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "target.json")
	const sentinel = `{"hooks":{}}`
	if err := os.WriteFile(target, []byte(sentinel), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	if result, err := RetireSkillRegistryHook(home, adapter); err == nil || result.Changed {
		t.Fatalf("symlink accepted: %+v %v", result, err)
	}
	if after, err := os.ReadFile(target); err != nil || string(after) != sentinel {
		t.Fatalf("target changed: %q %v", after, err)
	}
}

func TestRetireSkillRegistryHookKeepsJSONCComments(t *testing.T) {
	adapter, _ := agents.NewAdapter(model.AgentClaudeCode)
	home := t.TempDir()
	path := adapter.SettingsPath(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	const prefix = "{\n  // Personal settings.\n  \"model\": \"opus\", /* by hand */\n"
	seed := prefix + "  \"hooks\": {\n    \"UserPromptSubmit\": [{\"matcher\": \"\", \"hooks\": [{\"type\": \"command\", \"command\": " + mustJSON(t, retiredRefresh) + "}]}, {\"matcher\": \"\", \"hooks\": [{\"type\": \"command\", \"command\": \"echo mine\"}]}],\n  },\n}\n"
	if err := os.WriteFile(path, []byte(seed), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := RetireSkillRegistryHook(home, adapter); err != nil || !got.Changed {
		t.Fatalf("retire: %+v %v", got, err)
	}
	after, _ := os.ReadFile(path)
	if !strings.HasPrefix(string(after), prefix) || strings.Contains(string(after), "--no-gitignore") || !strings.Contains(string(after), "echo mine") {
		t.Fatalf("JSONC result wrong:\n%s", after)
	}
	if again, err := RetireSkillRegistryHook(home, adapter); err != nil || again.Changed {
		t.Fatalf("repeat: %+v %v", again, err)
	}
}

func writeRetireSeed(t *testing.T, seed string) (home, path string, adapter agents.Adapter) {
	t.Helper()
	adapter, err := agents.NewAdapter(model.AgentClaudeCode)
	if err != nil {
		t.Fatal(err)
	}
	home = t.TempDir()
	path = adapter.SettingsPath(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(seed), 0o644); err != nil {
		t.Fatal(err)
	}
	return home, path, adapter
}

func TestRetireSkillRegistryHookKeepsThirdPartyHookInSameGroup(t *testing.T) {
	seed := `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"echo keep"}]}],"UserPromptSubmit":[` +
		`{"matcher":"","hooks":[{"type":"command","command":` + mustJSON(t, retiredRefresh) + `},{"type":"command","command":"thirdparty-tool notify"}]},` +
		`{"matcher":"","hooks":[{"type":"command","command":"echo mine"}]}]}}`
	home, path, adapter := writeRetireSeed(t, seed)
	if got, err := RetireSkillRegistryHook(home, adapter); err != nil || !got.Changed {
		t.Fatalf("retire: %+v %v", got, err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"echo keep"}]}],"UserPromptSubmit":[` +
		`{"matcher":"","hooks":[{"type":"command","command":"thirdparty-tool notify"}]},` +
		`{"matcher":"","hooks":[{"type":"command","command":"echo mine"}]}]}}`
	var gotDoc, wantDoc any
	if err := json.Unmarshal(after, &gotDoc); err != nil {
		t.Fatalf("result not JSON: %v: %s", err, after)
	}
	if err := json.Unmarshal([]byte(want), &wantDoc); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gotDoc, wantDoc) {
		t.Fatalf("settings mismatch:\n got %s\nwant %s", after, want)
	}
}

func TestRetireSkillRegistryHookRemovesPWDVariant(t *testing.T) {
	const older = `lsh skill-registry refresh --quiet --no-gitignore --cwd "$PWD" || true`
	seed := `{"hooks":{"UserPromptSubmit":[{"matcher":"","hooks":[{"type":"command","command":` + mustJSON(t, older) + `},{"type":"command","command":"echo mine"}]}]}}`
	home, path, adapter := writeRetireSeed(t, seed)
	if got, err := RetireSkillRegistryHook(home, adapter); err != nil || !got.Changed {
		t.Fatalf("retire: %+v %v", got, err)
	}
	after, _ := os.ReadFile(path)
	if strings.Contains(string(after), "skill-registry") || !strings.Contains(string(after), "echo mine") {
		t.Fatalf("older variant not retired cleanly: %s", after)
	}
}

func TestRetireSkillRegistryHookLeavesHandEditedCommandUntouched(t *testing.T) {
	const edited = `lsh skill-registry refresh --quiet --cwd "$PWD" || true`
	seed := `{"hooks":{"UserPromptSubmit":[{"matcher":"","hooks":[{"type":"command","command":` + mustJSON(t, edited) + `}]}]}}`
	home, path, adapter := writeRetireSeed(t, seed)
	got, err := RetireSkillRegistryHook(home, adapter)
	if err != nil || got.Changed {
		t.Fatalf("retire: %+v %v", got, err)
	}
	if after, err := os.ReadFile(path); err != nil || string(after) != seed {
		t.Fatalf("hand-edited hook modified: %q %v", after, err)
	}
}
