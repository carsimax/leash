package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/guard"
)

// stubGuardEvaluate replaces the rule engine so the output shape is pinned
// independently of the ported rules; it returns the captured input.
func stubGuardEvaluate(t *testing.T, d guard.Decision) *guard.Input {
	t.Helper()
	var got guard.Input
	prev := guardEvaluate
	guardEvaluate = func(in guard.Input) guard.Decision { got = in; return d }
	t.Cleanup(func() { guardEvaluate = prev })
	return &got
}

func runGuardTest(t *testing.T, args []string, stdin string) (string, string, error) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	err := runGuard(args, strings.NewReader(stdin), &stdout, &stderr)
	return stdout.String(), stderr.String(), err
}

const guardTestPayload = `{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"echo hi"},"cwd":"/repo","agent_id":"sub-1","permission_mode":"bypassPermissions"}`

func TestGuardPreToolPrintsDecisionJSON(t *testing.T) {
	for _, action := range []guard.Action{guard.Deny, guard.Ask} {
		t.Run(string(action), func(t *testing.T) {
			got := stubGuardEvaluate(t, guard.Decision{Action: action, Reason: "lsh safety policy blocked x. Ask the user for an explicit safer plan."})
			stdout, stderr, err := runGuardTest(t, []string{"pre-tool"}, guardTestPayload)
			if err != nil || stderr != "" {
				t.Fatalf("err=%v stderr=%q", err, stderr)
			}
			var out struct {
				HookSpecificOutput map[string]string `json:"hookSpecificOutput"`
			}
			if err := json.Unmarshal([]byte(stdout), &out); err != nil {
				t.Fatalf("stdout %q: %v", stdout, err)
			}
			want := map[string]string{
				"hookEventName":            "PreToolUse",
				"permissionDecision":       string(action),
				"permissionDecisionReason": "lsh safety policy blocked x. Ask the user for an explicit safer plan.",
			}
			if len(out.HookSpecificOutput) != 3 {
				t.Fatalf("unexpected fields: %s", stdout)
			}
			for k, v := range want {
				if out.HookSpecificOutput[k] != v {
					t.Fatalf("%s = %q, want %q", k, out.HookSpecificOutput[k], v)
				}
			}
			if got.ToolName != "Bash" || got.Cwd != "/repo" || got.AgentID != "sub-1" || got.ToolInput["command"] != "echo hi" {
				t.Fatalf("input not decoded: %+v", *got)
			}
		})
	}
}

func TestGuardPreToolSensitiveReadAsksWithRealEvaluator(t *testing.T) {
	stdout, stderr, err := runGuardTest(t, []string{"pre-tool"}, `{"tool_name":"Read","tool_input":{"file_path":"/repo/.env"},"cwd":"/repo"}`)
	if err != nil || stderr != "" {
		t.Fatalf("err=%v stderr=%q", err, stderr)
	}
	var out struct {
		HookSpecificOutput map[string]string `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(stdout), &out); err != nil {
		t.Fatalf("stdout %q: %v", stdout, err)
	}
	want := map[string]string{
		"hookEventName":            "PreToolUse",
		"permissionDecision":       "ask",
		"permissionDecisionReason": "lsh safety policy requires confirmation to access sensitive path: /repo/.env",
	}
	if len(out.HookSpecificOutput) != len(want) {
		t.Fatalf("unexpected fields: %s", stdout)
	}
	for k, v := range want {
		if out.HookSpecificOutput[k] != v {
			t.Fatalf("%s = %q, want %q", k, out.HookSpecificOutput[k], v)
		}
	}
}

func TestGuardPreToolAllowPrintsNothing(t *testing.T) {
	// Real evaluator: a harmless command has no opinion whatever the rules are.
	stdout, stderr, err := runGuardTest(t, []string{"pre-tool"}, `{"tool_name":"Bash","tool_input":{"command":"echo hello"},"cwd":"/repo"}`)
	if err != nil || stdout != "" || stderr != "" {
		t.Fatalf("stdout=%q stderr=%q err=%v", stdout, stderr, err)
	}
}

func TestGuardPreToolMalformedStdinFailsOpen(t *testing.T) {
	stubGuardEvaluate(t, guard.Decision{Action: guard.Deny, Reason: "must not be reached"})
	stdout, stderr, err := runGuardTest(t, []string{"pre-tool"}, "{not json")
	if err != nil || stdout != "" {
		t.Fatalf("stdout=%q err=%v", stdout, err)
	}
	if !strings.HasPrefix(stderr, "lsh guard: ") || strings.Count(stderr, "\n") != 1 {
		t.Fatalf("stderr = %q, want one line starting with 'lsh guard: '", stderr)
	}
}

func TestGuardRejectsOtherSubcommands(t *testing.T) {
	for _, args := range [][]string{nil, {"bogus"}, {"pre-tool", "extra"}} {
		if _, _, err := runGuardTest(t, args, ""); err == nil || !strings.Contains(err.Error(), "usage: lsh guard pre-tool") {
			t.Fatalf("args %v: err = %v", args, err)
		}
	}
}

// A panicking rule must fail open: Claude Code treats a non-zero exit 2 (a Go
// panic) as a blocking error.
func TestGuardPanicFailsOpen(t *testing.T) {
	prev := guardEvaluate
	guardEvaluate = func(guard.Input) guard.Decision { panic("rule bug") }
	t.Cleanup(func() { guardEvaluate = prev })
	stdout, stderr, err := runGuardTest(t, []string{"pre-tool"}, `{"tool_name":"Bash","tool_input":{"command":"ls"}}`)
	if err != nil || stdout != "" || !strings.Contains(stderr, "lsh guard:") {
		t.Fatalf("want fail-open, got err=%v stdout=%q stderr=%q", err, stdout, stderr)
	}
}

func TestGuardDispatchesSignalSubcommands(t *testing.T) {
	for _, sub := range []string{"post-tool", "prompt"} {
		if _, _, err := runGuardTest(t, []string{sub}, `{}`); err != nil {
			t.Fatalf("lsh guard %s: %v", sub, err)
		}
	}
}

// Full delegation is the only mode, so the guard denies the primary session's
// edits whatever the state file holds, the retired organic value included.
func TestGuardPreToolEnforcesFullDelegationForEveryStoredMode(t *testing.T) {
	const payload = `{"tool_name":"Edit","tool_input":{"file_path":"/repo/main.go"},"cwd":"/repo"}`
	for _, tt := range []struct {
		name, state string
		deny        bool
	}{
		{"no state file defaults to full delegation", "", true},
		{"empty mode is full delegation", `{}`, true},
		{"retired organic value", `{"orchestrator_mode":"organic"}`, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			if tt.state != "" {
				if err := os.MkdirAll(filepath.Join(home, ".lsh"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(home, ".lsh", "state.json"), []byte(tt.state), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			stdout, stderr, err := runGuardTest(t, []string{"pre-tool"}, payload)
			if err != nil || stderr != "" {
				t.Fatalf("err=%v stderr=%q", err, stderr)
			}
			if got := strings.Contains(stdout, `"permissionDecision":"deny"`); got != tt.deny {
				t.Fatalf("deny=%v want %v: %s", got, tt.deny, stdout)
			}
		})
	}
}

// Break: the shrink check unwired from the pre-tool command, or its Ask not
// rendered as a permissionDecision.
func TestGuardPreToolShrinkAsksWithRealEvaluator(t *testing.T) {
	cwd := t.TempDir()
	doc := filepath.Join(cwd, "lsh", "tasks", "feat.md")
	if err := os.MkdirAll(filepath.Dir(doc), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "# f\n\n## Specs\n- a\n\n## Tasks\n- b\n\n## Log\n- c\n"
	if err := os.WriteFile(doc, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]any{
		"tool_name": "Write", "cwd": cwd,
		"tool_input": map[string]any{"file_path": doc, "content": "x\n"},
	})
	stdout, stderr, err := runGuardTest(t, []string{"pre-tool"}, string(payload))
	if err != nil || stderr != "" {
		t.Fatalf("err=%v stderr=%q", err, stderr)
	}
	var out struct {
		HookSpecificOutput map[string]string `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(stdout), &out); err != nil {
		t.Fatalf("stdout %q: %v", stdout, err)
	}
	h := out.HookSpecificOutput
	if h["permissionDecision"] != "ask" || !strings.Contains(h["permissionDecisionReason"], "feat.md") ||
		!strings.Contains(h["permissionDecisionReason"], "10 lines") {
		t.Fatalf("unexpected output: %s", stdout)
	}
}
