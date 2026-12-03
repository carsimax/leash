package agenthooks

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

func mustJSON(t *testing.T, value string) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestClaudeRetainedHooksPreserveExistingEvents(t *testing.T) {
	adapter, err := agents.NewAdapter(model.AgentClaudeCode)
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	path := adapter.SettingsPath(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	seed := `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"echo keep"}]}],"Stop":[{"matcher":"","hooks":[{"type":"command","command":"echo existing stop"}]}],"SessionStart":[{"matcher":"startup","hooks":[{"type":"command","command":"echo existing session-start"}]}]}}`
	if err := os.WriteFile(path, []byte(seed), 0o644); err != nil {
		t.Fatal(err)
	}
	first, err := InstallRetainedClaudeHooks(home, adapter)
	if err != nil || !first.Changed {
		t.Fatalf("first install: %+v %v", first, err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"echo keep", "echo existing stop", "echo existing session-start"} {
		if !strings.Contains(string(before), expected) {
			t.Fatalf("existing hook %q lost: %s", expected, before)
		}
	}
	for _, tc := range []struct {
		command string
		count   int
	}{{"lsh review stop-hook --agent claude-code", 2}, {`"matcher": "startup|resume|clear|compact"`, 2}, {"lsh session start", 1}, {"lsh session end", 1}} {
		if strings.Count(string(before), tc.command) != tc.count {
			t.Fatalf("%q count = %d, want %d", tc.command, strings.Count(string(before), tc.command), tc.count)
		}
	}
	second, err := InstallRetainedClaudeHooks(home, adapter)
	if err != nil || second.Changed {
		t.Fatalf("second install: %+v %v", second, err)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(after, before) {
		t.Fatalf("repeat changed bytes: %v", err)
	}
}

func TestClaudeRetainedHooksRejectMalformedSchemaWithoutWrite(t *testing.T) {
	adapter, err := agents.NewAdapter(model.AgentClaudeCode)
	if err != nil {
		t.Fatal(err)
	}
	for _, seed := range []string{`{"hooks":{"Stop":{}}}`, `{"hooks":{"SessionStart":{}}}`, `{"hooks":[]}`, `{"hooks":`} {
		t.Run(seed, func(t *testing.T) {
			home := t.TempDir()
			path := adapter.SettingsPath(home)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(seed), 0o644); err != nil {
				t.Fatal(err)
			}
			if result, err := InstallRetainedClaudeHooks(home, adapter); err == nil || result.Changed {
				t.Fatalf("invalid settings accepted: %+v %v", result, err)
			}
			if after, err := os.ReadFile(path); err != nil || string(after) != seed {
				t.Fatalf("invalid settings changed: %q %v", after, err)
			}
		})
	}
}

func TestClaudeRetainedHooksRejectsNonRegularPath(t *testing.T) {
	adapter, err := agents.NewAdapter(model.AgentClaudeCode)
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	path := adapter.SettingsPath(home)
	if err := os.MkdirAll(path, 0755); err != nil {
		t.Fatal(err)
	}
	if result, err := InstallRetainedClaudeHooks(home, adapter); err == nil || result.Changed {
		t.Fatalf("non-regular path accepted: %+v %v", result, err)
	}
}

func TestClaudeRetainedHooksWithoutSDD(t *testing.T) {
	adapter, err := agents.NewAdapter(model.AgentClaudeCode)
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	path := adapter.SettingsPath(home)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	original := []byte(`{"hooks":{"Stop":[{"matcher":"","hooks":[{"type":"command","command":"echo keep"}]}]}}`)
	if err := os.WriteFile(path, original, 0644); err != nil {
		t.Fatal(err)
	}
	first, err := InstallRetainedClaudeHooks(home, adapter)
	if err != nil || !first.Changed {
		t.Fatalf("first: %+v %v", first, err)
	}
	want := []byte("{\n  \"hooks\": {\n    \"PostToolUse\": [\n      {\n        \"hooks\": [\n          {\n            \"command\": \"lsh guard post-tool\",\n            \"timeout\": 10,\n            \"type\": \"command\"\n          }\n        ],\n        \"matcher\": \"\"\n      }\n    ],\n    \"PreToolUse\": [\n      {\n        \"hooks\": [\n          {\n            \"command\": \"lsh guard pre-tool\",\n            \"timeout\": 10,\n            \"type\": \"command\"\n          }\n        ],\n        \"matcher\": \"Bash|Read|Edit|Write|MultiEdit|NotebookEdit|Grep|Glob|LS|Agent|Task\"\n      }\n    ],\n    \"SessionEnd\": [\n      {\n        \"hooks\": [\n          {\n            \"command\": \"lsh session end\",\n            \"timeout\": 10,\n            \"type\": \"command\"\n          }\n        ],\n        \"matcher\": \"\"\n      }\n    ],\n    \"SessionStart\": [\n      {\n        \"hooks\": [\n          {\n            \"command\": \"lsh review stop-hook --agent claude-code\",\n            \"timeout\": 30,\n            \"type\": \"command\"\n          }\n        ],\n        \"matcher\": \"startup|resume|clear|compact\"\n      },\n      {\n        \"hooks\": [\n          {\n            \"command\": \"lsh session start\",\n            \"timeout\": 30,\n            \"type\": \"command\"\n          }\n        ],\n        \"matcher\": \"startup|resume|clear|compact\"\n      }\n    ],\n    \"Stop\": [\n      {\n        \"hooks\": [\n          {\n            \"command\": \"echo keep\",\n            \"type\": \"command\"\n          }\n        ],\n        \"matcher\": \"\"\n      },\n      {\n        \"hooks\": [\n          {\n            \"command\": \"lsh review stop-hook --agent claude-code\",\n            \"timeout\": 60,\n            \"type\": \"command\"\n          }\n        ],\n        \"matcher\": \"\"\n      }\n    ],\n    \"UserPromptSubmit\": [\n      {\n        \"hooks\": [\n          {\n            \"command\": \"lsh guard prompt\",\n            \"timeout\": 10,\n            \"type\": \"command\"\n          }\n        ],\n        \"matcher\": \"\"\n      }\n    ]\n  }\n}\n")
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("byte mismatch:\n%s", got)
	}
	for _, expected := range []struct {
		command string
		count   int
	}{{"lsh review stop-hook --agent claude-code", 2}, {`"matcher": "startup|resume|clear|compact"`, 2}, {"lsh session start", 1}, {"lsh session end", 1}} {
		if strings.Count(string(got), expected.command) != expected.count {
			t.Fatalf("%q count = %d, want %d", expected.command, strings.Count(string(got), expected.command), expected.count)
		}
	}
	second, err := InstallRetainedClaudeHooks(home, adapter)
	if err != nil || second.Changed {
		t.Fatalf("second: %+v %v", second, err)
	}
	got, err = os.ReadFile(path)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("idempotent bytes: %v", err)
	}
}

func userStopEntry() string {
	return `{"matcher":"","hooks":[{"type":"command","command":"user-stop"}]}`
}

func installHooksTest(t *testing.T, settings string) (string, string, Result) {
	t.Helper()
	home := t.TempDir()
	adapter, err := agents.NewAdapter(model.AgentClaudeCode)
	if err != nil {
		t.Fatal(err)
	}
	path := adapter.SettingsPath(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(settings), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := InstallRetainedClaudeHooks(home, adapter)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return home, string(data), res
}

func TestClaudeRetainedHooksKeepPreexistingEmpties(t *testing.T) {
	settings := `{"hooks":{"Notification":[],"PostToolUse":[{"matcher":"x","hooks":[]},{"matcher":"nohooks"}],"Stop":[` + userStopEntry() + `]}}`
	for i := 0; i < 30; i++ {
		_, out, _ := installHooksTest(t, settings)
		var root struct {
			Hooks map[string][]map[string]any `json:"hooks"`
		}
		if err := json.Unmarshal([]byte(out), &root); err != nil {
			t.Fatal(err)
		}
		if n, ok := root.Hooks["Notification"]; !ok || len(n) != 0 {
			t.Fatalf("iteration %d: Notification lost:\n%s", i, out)
		}
		if post := root.Hooks["PostToolUse"]; len(post) != 3 || post[0]["matcher"] != "x" || post[1]["matcher"] != "nohooks" {
			t.Fatalf("iteration %d: PostToolUse entries lost:\n%s", i, out)
		}
	}
}

func TestClaudeRetainedHooksRefuseJSONCCommentInHooks(t *testing.T) {
	settings := "{\n  \"hooks\": {\n    // note\n    \"Stop\": [" + userStopEntry() + "]\n  }\n}\n"
	home := t.TempDir()
	adapter, _ := agents.NewAdapter(model.AgentClaudeCode)
	path := adapter.SettingsPath(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(settings), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallRetainedClaudeHooks(home, adapter); err == nil {
		t.Fatal("want error")
	}
	got, _ := os.ReadFile(path)
	if string(got) != settings {
		t.Fatalf("file changed:\n%s", got)
	}
}

func TestClaudeRetainedHooksInstallGuardPreToolUse(t *testing.T) {
	user := `{"matcher":"Bash","hooks":[{"type":"command","command":"echo keep"}]}`
	home, got, first := installHooksTest(t, `{"hooks":{"PreToolUse":[`+user+`]}}`)
	if !first.Changed {
		t.Fatalf("first install did not change: %+v", first)
	}
	var root struct {
		Hooks map[string][]struct {
			Matcher string
			Hooks   []struct {
				Command string
				Timeout int
			}
		}
	}
	if err := json.Unmarshal([]byte(got), &root); err != nil {
		t.Fatal(err)
	}
	pre := root.Hooks["PreToolUse"]
	if len(pre) != 2 || pre[0].Hooks[0].Command != "echo keep" {
		t.Fatalf("user PreToolUse hook not preserved first: %s", got)
	}
	g := pre[1]
	if g.Matcher != "Bash|Read|Edit|Write|MultiEdit|NotebookEdit|Grep|Glob|LS|Agent|Task" || g.Hooks[0].Command != "lsh guard pre-tool" || g.Hooks[0].Timeout != 10 {
		t.Fatalf("guard entry = %+v", g)
	}
	adapter, _ := agents.NewAdapter(model.AgentClaudeCode)
	second, err := InstallRetainedClaudeHooks(home, adapter)
	if err != nil || second.Changed {
		t.Fatalf("second install: %+v %v", second, err)
	}
	after, _ := os.ReadFile(adapter.SettingsPath(home))
	if string(after) != got || strings.Count(string(after), "lsh guard pre-tool") != 1 {
		t.Fatalf("not idempotent: %s", after)
	}
}

func TestClaudeRetainedHooksInstallODDSignalHooks(t *testing.T) {
	_, got, _ := installHooksTest(t, `{}`)
	var root struct {
		Hooks map[string][]struct {
			Matcher string
			Hooks   []struct{ Command string }
		}
	}
	if err := json.Unmarshal([]byte(got), &root); err != nil {
		t.Fatal(err)
	}
	for event, command := range map[string]string{"PostToolUse": "lsh guard post-tool", "UserPromptSubmit": "lsh guard prompt"} {
		list := root.Hooks[event]
		if len(list) != 1 || list[0].Hooks[0].Command != command {
			t.Fatalf("%s = %+v, want one %q entry", event, list, command)
		}
	}
}

// A sync after an upgrade rewrites the managed guard matcher in place instead
// of adding a second entry.
func TestClaudeRetainedHooksRefreshOlderGuardMatcher(t *testing.T) {
	old := `{"matcher":"Bash|Read","hooks":[{"type":"command","command":"lsh guard pre-tool","timeout":10}]}`
	_, got, first := installHooksTest(t, `{"hooks":{"PreToolUse":[`+old+`]}}`)
	if !first.Changed || strings.Count(got, "lsh guard pre-tool") != 1 ||
		!strings.Contains(got, `"Bash|Read|Edit|Write|MultiEdit|NotebookEdit|Grep|Glob|LS|Agent|Task"`) {
		t.Fatalf("older matcher not refreshed in place: %s", got)
	}
}
