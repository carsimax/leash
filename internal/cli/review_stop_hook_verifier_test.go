package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTranscript(t *testing.T, entries ...map[string]any) string {
	t.Helper()
	var b bytes.Buffer
	for _, e := range entries {
		line, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		b.Write(line)
		b.WriteByte('\n')
	}
	path := filepath.Join(t.TempDir(), "transcript.jsonl")
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func userPrompt(text string) map[string]any {
	return map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": text}}
}

func assistantText(text string) map[string]any {
	return map[string]any{"type": "assistant", "message": map[string]any{"role": "assistant", "content": []any{map[string]any{"type": "text", "text": text}}}}
}

func assistantAgent(subagentType string) map[string]any {
	return map[string]any{"type": "assistant", "message": map[string]any{"role": "assistant", "content": []any{
		map[string]any{"type": "tool_use", "name": "Agent", "input": map[string]any{"subagent_type": subagentType, "prompt": "x"}},
	}}}
}

func runStopWithTranscript(t *testing.T, transcript string, active bool) string {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	payload, _ := json.Marshal(map[string]any{
		"session_id": "s1", "transcript_path": transcript, "cwd": t.TempDir(),
		"hook_event_name": "Stop", "stop_hook_active": active,
	})
	var stdout, stderr bytes.Buffer
	if err := runReviewStopHook([]string{"--agent", "claude-code"}, bytes.NewReader(payload), &stdout, &stderr); err != nil {
		t.Fatalf("stop hook: %v (stderr %s)", err, stderr.String())
	}
	return stdout.String()
}

func TestStopHookRemindsVerifierAfterDeclaredRisk(t *testing.T) {
	transcript := writeTranscript(t,
		userPrompt("fix it"),
		assistantText("Done.\n\nRisk: item 2 (guard rules)"),
	)
	out := runStopWithTranscript(t, transcript, false)
	var got map[string]string
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("want one JSON reminder, got %q", out)
	}
	if got["decision"] != "block" || !strings.Contains(got["reason"], "Verification reminder") ||
		!strings.Contains(got["reason"], "`Risk: item 2`") || !strings.Contains(got["reason"], "`lsh-verify`") {
		t.Fatalf("unexpected reminder: %v", got)
	}
}

func TestStopHookVerifierReminderSilentCases(t *testing.T) {
	cases := map[string][]map[string]any{
		"verifier launched": {userPrompt("fix it"), assistantAgent("lsh-verify"), assistantText("Risk: item 2 (x)")},
		"risk none":         {userPrompt("fix it"), assistantText("Risk: none")},
		"risk in an earlier prompt only": {
			userPrompt("first"), assistantText("Risk: item 3 (x)"), userPrompt("second"), assistantText("ok"),
		},
		"mention inside a sentence": {userPrompt("fix it"), assistantText("Do not write Risk: item 3 here")},
	}
	for name, entries := range cases {
		t.Run(name, func(t *testing.T) {
			if out := runStopWithTranscript(t, writeTranscript(t, entries...), false); out != "" {
				t.Fatalf("want silence, got %q", out)
			}
		})
	}
	t.Run("continuation", func(t *testing.T) {
		transcript := writeTranscript(t, userPrompt("fix it"), assistantText("Risk: item 2 (x)"))
		if out := runStopWithTranscript(t, transcript, true); out != "" {
			t.Fatalf("stop_hook_active must stay silent, got %q", out)
		}
	})
}

// A prompt sent as text parts also starts a new prompt.
func TestStopHookVerifierReminderTextPartsPrompt(t *testing.T) {
	partsPrompt := map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": []any{map[string]any{"type": "text", "text": "next"}}}}
	transcript := writeTranscript(t,
		userPrompt("go"), assistantAgent("lsh-verify"), assistantText("x"),
		partsPrompt, assistantText("Risk: item 2 (x)"),
	)
	if out := runStopWithTranscript(t, transcript, false); !strings.Contains(out, "Verification reminder") {
		t.Fatalf("want a reminder for the new prompt, got %q", out)
	}
}

// The verifier reminder joins the review reminder instead of delaying it.
func TestStopHookVerifierReminderKeepsReviewReminder(t *testing.T) {
	var buf strings.Builder
	review := `{"schema":"s","decision":"block","reason":"review now"}` + "\n"
	if err := writeStopHookOutput(&buf, "verify first", review); err != nil {
		t.Fatal(err)
	}
	var got map[string]string
	if err := json.Unmarshal([]byte(buf.String()), &got); err != nil {
		t.Fatalf("want one JSON object, got %q", buf.String())
	}
	if got["decision"] != "block" || got["reason"] != "verify first\n\nreview now" || got["schema"] != "s" {
		t.Fatalf("unexpected merge: %v", got)
	}
}
