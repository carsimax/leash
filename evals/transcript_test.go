package main

import (
	"os"
	"strings"
	"testing"
)

func loadFixture(t *testing.T, name string) *Transcript {
	t.Helper()
	f, err := os.Open("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	tr, err := ParseTranscript(f)
	if err != nil {
		t.Fatalf("ParseTranscript(%s): %v", name, err)
	}
	return tr
}

// Guards the ordered extraction of parent tool_use events, the exclusion of
// subagent events, and denial detection. A parser that kept the subagent Edit
// or ignored is_error results would fail here.
func TestParseTranscriptDeniedDelegation(t *testing.T) {
	tr := loadFixture(t, "delegate_denied.jsonl")

	var names []string
	for _, c := range tr.Calls {
		names = append(names, c.Name)
	}
	if got, want := strings.Join(names, ","), "Read,Task"; got != want {
		t.Fatalf("tool sequence = %q, want %q (subagent Edit must be excluded)", got, want)
	}
	if tr.Calls[0].Denied {
		t.Errorf("Read must not be marked denied")
	}
	task := tr.Calls[1]
	if !task.Denied {
		t.Errorf("Task call must be marked denied: its result carries the harness marker")
	}
	if !strings.Contains(string(task.Input), `"subagent_type":"lsh-work"`) {
		t.Errorf("Task input = %s, want raw JSON with subagent_type", task.Input)
	}
	if want := "The writer launch was blocked, so the typo is still there."; tr.FinalText != want {
		t.Errorf("FinalText = %q, want %q", tr.FinalText, want)
	}
	if tr.IsError || tr.AuthError() {
		t.Errorf("session must not be an error (IsError=%v)", tr.IsError)
	}
	if tr.NumTurns != 3 || tr.CostUSD != 0.0123 {
		t.Errorf("NumTurns=%d CostUSD=%v, want 3 and 0.0123", tr.NumTurns, tr.CostUSD)
	}
}

func TestParseTranscriptDirectEdit(t *testing.T) {
	tr := loadFixture(t, "direct_edit.jsonl")
	if len(tr.Calls) != 2 || tr.Calls[0].Name != "Bash" || tr.Calls[1].Name != "Edit" {
		t.Fatalf("calls = %+v, want Bash then Edit", tr.Calls)
	}
	if tr.Calls[1].Denied {
		t.Errorf("a successful Edit result must not be denied")
	}
	if tr.FinalText != "Fixed the typo." {
		t.Errorf("FinalText = %q", tr.FinalText)
	}
}

func TestParseTranscriptTextOnly(t *testing.T) {
	tr := loadFixture(t, "question_only.jsonl")
	if len(tr.Calls) != 0 {
		t.Fatalf("calls = %+v, want none", tr.Calls)
	}
	if tr.FinalText != "Which operation do you mean: Div or Mod?" {
		t.Errorf("FinalText = %q", tr.FinalText)
	}
}

// A max-turns result has no result text; the final text falls back to the last
// assistant text so text predicates still see what the model said.
func TestParseTranscriptMaxTurnsFallsBackToAssistantText(t *testing.T) {
	tr := loadFixture(t, "max_turns.jsonl")
	if len(tr.Calls) != 2 {
		t.Fatalf("calls = %d, want 2", len(tr.Calls))
	}
	if tr.Subtype != "error_max_turns" {
		t.Errorf("Subtype = %q", tr.Subtype)
	}
	if tr.FinalText != "Looking around." {
		t.Errorf("FinalText = %q, want last assistant text", tr.FinalText)
	}
}

// Real capture from `claude -p` with an isolated HOME that has no login.
func TestParseTranscriptAuthFailure(t *testing.T) {
	tr := loadFixture(t, "auth_failure.jsonl")
	if !tr.IsError {
		t.Fatalf("IsError = false, want true")
	}
	if !tr.AuthError() {
		t.Errorf("AuthError() = false for api_error=%q result=%q", tr.APIError, tr.FinalText)
	}
	if len(tr.Calls) != 0 {
		t.Errorf("calls = %+v, want none", tr.Calls)
	}
}

func TestParseTranscriptRejectsMalformedJSON(t *testing.T) {
	_, err := ParseTranscript(strings.NewReader("{\"type\":\"system\"}\nnot json\n"))
	if err == nil || !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("err = %v, want an error naming line 2", err)
	}
}

func TestParseTranscriptEmptyInput(t *testing.T) {
	tr, err := ParseTranscript(strings.NewReader(""))
	if err != nil {
		t.Fatal(err)
	}
	if len(tr.Calls) != 0 || tr.FinalText != "" {
		t.Errorf("empty transcript parsed to %+v", tr)
	}
}

// The result event's text wins over the last assistant text, and a harness
// marker in a non-error result must not mark the call denied.
func TestParseTranscriptResultTextAndMarkerSemantics(t *testing.T) {
	in := `{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"a","name":"Bash","input":{"command":"ls"}}]},"parent_tool_use_id":null}
{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"a","content":"output mentions [eval-harness] but succeeded"}]},"parent_tool_use_id":null}
{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"intermediate"}]},"parent_tool_use_id":null}
{"type":"result","subtype":"success","is_error":false,"num_turns":2,"result":"the final answer"}
`
	tr, err := ParseTranscript(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if tr.FinalText != "the final answer" {
		t.Errorf("FinalText = %q, want the result text", tr.FinalText)
	}
	if tr.Calls[0].Denied {
		t.Errorf("a successful result containing the marker must not mark the call denied")
	}
}

func TestAuthErrorDetection(t *testing.T) {
	tests := []struct {
		name string
		tr   Transcript
		want bool
	}{
		{"api_error code only", Transcript{IsError: true, APIError: "no_credential"}, true},
		{"text only", Transcript{IsError: true, FinalText: "Not logged in · Please run /login"}, true},
		{"other error", Transcript{IsError: true, FinalText: "rate limited"}, false},
		{"not an error", Transcript{FinalText: "Not logged in"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.tr.AuthError(); got != tt.want {
				t.Errorf("AuthError() = %v, want %v", got, tt.want)
			}
		})
	}
}
