package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type signalOut struct {
	HookSpecificOutput struct {
		HookEventName     string `json:"hookEventName"`
		AdditionalContext string `json:"additionalContext"`
	} `json:"hookSpecificOutput"`
}

func runSignal(t *testing.T, fn func(r *bytes.Reader, o, e *bytes.Buffer) error, stdin string) (string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	if err := fn(bytes.NewReader([]byte(stdin)), &out, &errb); err != nil {
		t.Fatalf("must exit nil, got %v", err)
	}
	return out.String(), errb.String()
}

func postTool(t *testing.T, stdin string) (string, string) {
	return runSignal(t, func(r *bytes.Reader, o, e *bytes.Buffer) error { return runGuardPostTool(r, o, e) }, stdin)
}

func prompt(t *testing.T, stdin string) (string, string) {
	return runSignal(t, func(r *bytes.Reader, o, e *bytes.Buffer) error { return runGuardPrompt(r, o, e) }, stdin)
}

func readEvent(session, extra string) string {
	return `{"session_id":"` + session + `","cwd":"/tmp","tool_name":"Read","tool_input":{"file_path":"/x"},"tool_response":"ok"` + extra + `}`
}

func TestGuardPostToolExplorationNoticeShapeAndState(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for i := 1; i <= 3; i++ {
		if out, _ := postTool(t, readEvent("s1", "")); out != "" {
			t.Fatalf("lookup %d printed %q", i, out)
		}
	}
	out, _ := postTool(t, readEvent("s1", ""))
	var got signalOut
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("not JSON: %q", out)
	}
	if got.HookSpecificOutput.HookEventName != "PostToolUse" || !strings.Contains(got.HookSpecificOutput.AdditionalContext, "Exploration budget: 4 tracked lookups") {
		t.Fatalf("%+v", got)
	}
	if _, err := os.Stat(filepath.Join(home, ".lsh", "odd-signal", "s1.json")); err != nil {
		t.Fatal("state not written under temp HOME:", err)
	}
	if out, _ := postTool(t, readEvent("s1", "")); out != "" {
		t.Fatal("notice must be once per turn")
	}
	// the prompt hook starts a new turn
	prompt(t, `{"session_id":"s1","cwd":"`+home+`","prompt":"hi"}`)
	for i := 1; i <= 3; i++ {
		postTool(t, readEvent("s1", ""))
	}
	if out, _ := postTool(t, readEvent("s1", "")); out == "" {
		t.Fatal("budget must re-arm after a prompt")
	}
}

func TestGuardPostToolSubagentIsSilent(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for i := 0; i < 6; i++ {
		if out, _ := postTool(t, readEvent("s2", `,"agent_id":"a1"`)); out != "" {
			t.Fatalf("subagent printed %q", out)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".lsh", "odd-signal", "s2.json")); !os.IsNotExist(err) {
		t.Fatal("a subagent must not touch session state")
	}
}

func TestGuardPostToolBackstopFromTranscript(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	tr := filepath.Join(t.TempDir(), "t.jsonl")
	line := `{"type":"assistant","isSidechain":false,"message":{"usage":{"input_tokens":2,"cache_creation_input_tokens":1000,"cache_read_input_tokens":160000}}}` + "\n"
	if err := os.WriteFile(tr, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	out, _ := postTool(t, `{"session_id":"s3","transcript_path":"`+tr+`","tool_name":"Write","tool_response":"ok"}`)
	if !strings.Contains(out, "Context backstop: the parent context measures 161,002 tokens") {
		t.Fatal(out)
	}
	if out, _ := postTool(t, `{"session_id":"s3","transcript_path":"`+tr+`","tool_name":"Write","tool_response":"ok"}`); out != "" {
		t.Fatal("once per session crossing")
	}
}

func TestGuardPostToolAndPromptFailOpen(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, bad := range []string{"", "not json", `{"session_id":`, `{"tool_response":{"unterminated`} {
		if out, e := postTool(t, bad); out != "" || !strings.Contains(e, "ignoring unreadable hook payload") && bad != "" {
			t.Errorf("post %q: out=%q err=%q", bad, out, e)
		}
		if out, _ := prompt(t, bad); out != "" {
			t.Errorf("prompt %q printed %q", bad, out)
		}
	}
	// a payload with no usable session id still never fails
	if out, _ := postTool(t, `{"tool_name":"Read","tool_response":"x"}`); out != "" {
		t.Fatal(out)
	}
	if out, _ := postTool(t, `{"session_id":"../evil","tool_name":"Read"}`); out != "" {
		t.Fatal(out)
	}
}

func TestGuardPromptRecoversPanic(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	old := guardRDDStatus
	guardRDDStatus = func(string) (string, string) { panic("boom") }
	defer func() { guardRDDStatus = old }()
	out, e := prompt(t, `{"session_id":"p","cwd":"/tmp","prompt":"hi"}`)
	if out != "" || !strings.Contains(e, "panicked") {
		t.Fatalf("out=%q err=%q", out, e)
	}
}

func TestGuardPromptAddsRDDStatusLine(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	old := guardRDDStatus
	defer func() { guardRDDStatus = old }()
	for _, c := range []struct{ eff, src, want string }{
		{"on", "default", "Receipt-driven development: on (decided by default)"},
		{"", "", "Receipt-driven development: unknown (native status unavailable)"},
	} {
		guardRDDStatus = func(string) (string, string) { return c.eff, c.src }
		out, _ := prompt(t, `{"session_id":"s4","cwd":"/tmp","hook_event_name":"UserPromptSubmit","prompt":"hi"}`)
		var got signalOut
		if err := json.Unmarshal([]byte(out), &got); err != nil || got.HookSpecificOutput.HookEventName != "UserPromptSubmit" || got.HookSpecificOutput.AdditionalContext != c.want {
			t.Fatalf("%q %v", out, err)
		}
	}
}

func TestGuardPromptRealRDDStatusReturnsAStatusLine(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	out, _ := prompt(t, `{"session_id":"s5","cwd":"`+home+`","prompt":"hi"}`)
	if !strings.Contains(out, "Receipt-driven development: ") {
		t.Fatal(out)
	}
}
