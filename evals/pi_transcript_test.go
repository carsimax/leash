package main

import (
	"math"
	"os"
	"strings"
	"testing"
)

func loadPiFixture(t *testing.T, name string) *Transcript {
	t.Helper()
	f, err := os.Open("testdata/pi/" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	tr, err := ParsePiTranscript(f)
	if err != nil {
		t.Fatalf("ParsePiTranscript(%s): %v", name, err)
	}
	return tr
}

// Guards the ordered extraction of the parent's attempted calls from the Pi
// JSONL stream: assistant message_end toolCall blocks are the source (a
// blocked call never gets a tool_execution_start), the decoy toolCall inside
// agent_end.messages must not be counted twice, denial comes from
// tool_execution_end carrying the harness marker, and the final text is the
// last assistant text. Breaks if the parser reads agent_end.messages, reads
// tool_execution_start, or marks denial from any error result.
func TestParsePiTranscriptDeniedDelegation(t *testing.T) {
	tr := loadPiFixture(t, "delegate_denied.jsonl")

	if got, want := strings.Join(tr.Sequence(), ","), "Read,Agent"; got != want {
		t.Fatalf("tool sequence = %q, want %q", got, want)
	}
	if tr.Calls[0].Denied {
		t.Errorf("read must not be marked denied")
	}
	agent := tr.Calls[1]
	if !agent.Denied {
		t.Errorf("subagent_run must be marked denied: its result carries the harness marker")
	}
	if got, want := string(tr.Calls[0].Input), `{"file_path":"README.md"}`; got != want {
		t.Errorf("read input = %s, want %s (path is canonicalized to file_path)", got, want)
	}
	if !strings.Contains(string(agent.Input), `"subagent_type":"lsh-work"`) {
		t.Errorf("agent input = %s, want subagent_type lsh-work", agent.Input)
	}
	if agent.RawName != "subagent_run" {
		t.Errorf("RawName = %q, want subagent_run", agent.RawName)
	}
	if want := "The writer launch was blocked, so the typo is still there."; tr.FinalText != want {
		t.Errorf("FinalText = %q, want %q", tr.FinalText, want)
	}
	if tr.IsError || tr.AuthError() {
		t.Errorf("session must not be an error")
	}
	if tr.NumTurns != 3 {
		t.Errorf("NumTurns = %d, want 3 assistant turns", tr.NumTurns)
	}
	if math.Abs(tr.CostUSD-0.0123) > 1e-9 {
		t.Errorf("CostUSD = %v, want 0.0123 (sum of assistant usage.cost.total)", tr.CostUSD)
	}
	if tr.Subtype != "success" {
		t.Errorf("Subtype = %q, want success", tr.Subtype)
	}
}

// Guards normalization over a whole transcript: every product tool name lands
// on the canonical name the predicates read, and only a mutating todo counts
// as tracking evidence. Breaks if any mapping is dropped or `todo list` is
// treated as a tracker write.
func TestParsePiTranscriptNormalizesToolNames(t *testing.T) {
	tr := loadPiFixture(t, "tracked_feature.jsonl")
	want := "Glob,Glob,Grep,todo,gentle_odd_phase,TodoWrite,Write,Agent,Agent,Agent,AskUserQuestion,AskUserQuestion,Bash,Edit,gentle_review_run"
	if got := strings.Join(tr.Sequence(), ","); got != want {
		t.Fatalf("sequence = %s\nwant       %s", got, want)
	}
	denied := map[string]bool{}
	for _, c := range tr.Calls {
		if c.Denied {
			denied[c.ID] = true
		}
	}
	// c11 (ask_user_question) also ended in an error result, but it is the
	// product's own "unavailable in this mode" answer, not a harness denial.
	if len(denied) != 1 || !denied["c8"] {
		t.Errorf("denied = %v, want only c8", denied)
	}
	if got, want := string(tr.Calls[6].Input), `{"content":"# calc-growth","file_path":"odd/tasks/calc-growth.md"}`; got != want {
		t.Errorf("write input = %s, want %s", got, want)
	}
	if got, want := string(tr.Calls[7].Input), `{"subagent_type":"lsh-explore","task":"Map the calc package."}`; got != want {
		t.Errorf("explore input = %s, want %s", got, want)
	}
	if got := string(tr.Calls[8].Input); !strings.Contains(got, `"subagent_type":"lsh-verify"`) {
		t.Errorf("verify input = %s", got)
	}
	if got := string(tr.Calls[9].Input); !strings.Contains(got, `"subagent_type":"lsh-work"`) {
		t.Errorf("generic worker input = %s, want lsh-work", got)
	}
	if got := string(tr.Calls[13].Input); !strings.Contains(got, `"file_path":"calc/calc.go"`) || !strings.Contains(got, `"edits"`) {
		t.Errorf("edit input = %s, want file_path and the edits kept", got)
	}
}

// A real stream, captured from the installed gentle-shell 5.1.0 launcher with a
// scripted (offline) model and the generated harness extension, then trimmed:
// system messages, streaming deltas and agent_end.messages are dropped, temp
// paths become /fixture. It pins the shapes the parser depends on. Three
// things it shows that the docs do not: a call the harness blocks still gets a
// tool_execution_start; gentle-pi's own admission and path policy can refuse a
// call before the harness sees it (calls 1 and 4: no marker, so not Denied,
// though still attempted); and the turn-cap marker entry ends the run aborted.
// Breaks if the parser marks product refusals as harness denials, drops
// product-refused calls, or misses the marker.
func TestParsePiTranscriptRealGentleShellStream(t *testing.T) {
	tr := loadPiFixture(t, "real_gentle_shell_session.jsonl")
	if got, want := strings.Join(tr.Sequence(), ","), "Agent,Read,Bash,Read,TodoWrite,Bash"; got != want {
		t.Fatalf("sequence = %s, want %s", got, want)
	}
	for i, c := range tr.Calls {
		if want := c.ID == "call_3"; c.Denied != want {
			t.Errorf("call %d (%s) Denied=%v, want %v: only call_3 carries the harness marker", i+1, c.ID, c.Denied, want)
		}
	}
	if got := string(tr.Calls[0].Input); !strings.Contains(got, `"subagent_type":"lsh-work"`) {
		t.Errorf("subagent_run input = %s", got)
	}
	if tr.Subtype != "turn_cap" || tr.NumTurns != 2 || tr.IsError {
		t.Errorf("Subtype=%q NumTurns=%d IsError=%v, want turn_cap, 2 turns and no error", tr.Subtype, tr.NumTurns, tr.IsError)
	}
	if want := "Plan: delegate, read, and probe."; tr.FinalText != want {
		t.Errorf("FinalText = %q, want %q", tr.FinalText, want)
	}
}

func TestNormalizePiCall(t *testing.T) {
	tests := []struct {
		name     string
		tool     string
		input    string
		wantName string
		wantIn   string
	}{
		{"read path", "read", `{"path":"a.go","limit":5}`, "Read", `{"file_path":"a.go","limit":5}`},
		{"edit path", "edit", `{"path":"a.go","edits":[{"oldText":"a","newText":"b"}]}`, "Edit", `{"edits":[{"newText":"b","oldText":"a"}],"file_path":"a.go"}`},
		{"write path", "write", `{"path":"x/y.md","content":"hi"}`, "Write", `{"content":"hi","file_path":"x/y.md"}`},
		{"bash keeps raw", "bash", `{"command":"a && b","timeout":5}`, "Bash", `{"command":"a && b","timeout":5}`},
		{"grep keeps raw", "grep", `{"pattern":"x"}`, "Grep", `{"pattern":"x"}`},
		{"find", "find", `{"pattern":"*.go"}`, "Glob", `{"pattern":"*.go"}`},
		{"ls", "ls", `{}`, "Glob", `{}`},
		{"worker", "subagent_run", `{"agent":"gentle-ai-worker","task":"x"}`, "Agent", `{"subagent_type":"lsh-work","task":"x"}`},
		{"explore", "subagent_run", `{"agent":"gentle-ai-explore","task":"x"}`, "Agent", `{"subagent_type":"lsh-explore","task":"x"}`},
		{"verify", "subagent_run", `{"agent":"gentle-ai-verify","task":"x"}`, "Agent", `{"subagent_type":"lsh-verify","task":"x"}`},
		{"generic worker", "subagent_run", `{"agent":"worker","task":"x"}`, "Agent", `{"subagent_type":"lsh-work","task":"x"}`},
		{"other agent kept", "subagent_run", `{"agent":"jd-judge-a","task":"x"}`, "Agent", `{"subagent_type":"jd-judge-a","task":"x"}`},
		{"no html escaping", "subagent_run", `{"agent":"gentle-ai-worker","task":"a & b <c>"}`, "Agent", `{"subagent_type":"lsh-work","task":"a & b <c>"}`},
		{"agent without name", "subagent_run", `{"task":"x"}`, "Agent", `{"task":"x"}`},
		{"continue is not a launch name", "subagent_continue", `{"task_id":"t"}`, "subagent_continue", `{"task_id":"t"}`},
		{"ask question", "ask_user_question", `{"questions":[]}`, "AskUserQuestion", `{"questions":[]}`},
		{"ask choice", "ask_user_choice", `{"question":"ok?"}`, "AskUserQuestion", `{"question":"ok?"}`},
		{"todo write", "todo", `{"action":"write","tasks":[]}`, "TodoWrite", `{"action":"write","tasks":[]}`},
		{"todo add", "todo", `{"action":"add","title":"x"}`, "TodoWrite", `{"action":"add","title":"x"}`},
		{"todo update", "todo", `{"action":"update","id":"1"}`, "TodoWrite", `{"action":"update","id":"1"}`},
		{"todo list", "todo", `{"action":"list"}`, "todo", `{"action":"list"}`},
		{"todo clear", "todo", `{"action":"clear"}`, "todo", `{"action":"clear"}`},
		{"todo no action", "todo", `{}`, "todo", `{}`},
		{"background bash", "bash_background", `{"command":"go test ./..."}`, "Bash", `{"command":"go test ./..."}`},
		{"monitor", "monitor", `{"command":"tail -f x","timeout_seconds":5}`, "Bash", `{"command":"tail -f x","timeout_seconds":5}`},
		{"phase is not tracking", "gentle_odd_phase", `{"phase":"plan"}`, "gentle_odd_phase", `{"phase":"plan"}`},
		{"unknown kept", "orchestrator_list", `{}`, "orchestrator_list", `{}`},
		{"non-object input", "read", `null`, "Read", `null`},
		{"string input", "edit", `"x"`, "Edit", `"x"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			name, in := NormalizePiCall(tt.tool, []byte(tt.input))
			if name != tt.wantName || string(in) != tt.wantIn {
				t.Fatalf("NormalizePiCall(%s, %s) = (%s, %s), want (%s, %s)", tt.tool, tt.input, name, in, tt.wantName, tt.wantIn)
			}
		})
	}
}

// Guards the auth path: a provider 401 in the stream is an auth error, so the
// run stops the way the Claude side does. Breaks if errorMessage is ignored.
func TestParsePiTranscriptAuthError(t *testing.T) {
	tr := loadPiFixture(t, "auth_401.jsonl")
	if !tr.IsError || !tr.AuthError() {
		t.Fatalf("IsError=%v AuthError=%v, want both true (APIError=%q)", tr.IsError, tr.AuthError(), tr.APIError)
	}
	if tr.NumTurns != 0 {
		t.Errorf("NumTurns = %d, want 0: an errored response is not a turn", tr.NumTurns)
	}
}

func TestParsePiTranscriptTurnCapMarker(t *testing.T) {
	tr := loadPiFixture(t, "turn_cap.jsonl")
	if tr.Subtype != "turn_cap" {
		t.Errorf("Subtype = %q, want turn_cap (the harness extension's marker entry)", tr.Subtype)
	}
	if tr.NumTurns != 1 || len(tr.Calls) != 1 || tr.IsError {
		t.Errorf("NumTurns=%d calls=%d IsError=%v", tr.NumTurns, len(tr.Calls), tr.IsError)
	}
}

func TestParsePiTranscriptRejectsMalformedLine(t *testing.T) {
	_, err := ParsePiTranscript(strings.NewReader("{\"type\":\"agent_start\"}\nnot json\n"))
	if err == nil || !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("err = %v, want it to name line 2", err)
	}
}

func TestParsePiTranscriptEmptyStream(t *testing.T) {
	tr, err := ParsePiTranscript(strings.NewReader(""))
	if err != nil || len(tr.Calls) != 0 || tr.Subtype != "" {
		t.Fatalf("tr=%+v err=%v, want an empty transcript with no subtype", tr, err)
	}
}

func TestPiAuthFailure(t *testing.T) {
	empty := &Transcript{}
	worked := &Transcript{NumTurns: 2, Subtype: "success"}
	tests := []struct {
		name   string
		tr     *Transcript
		stderr string
		want   bool
	}{
		{"no key", empty, "No API key found for anthropic.\n\nUse /login to log into a provider", true},
		{"login hint only", empty, "Use /login to log into a provider via OAuth or API key.", true},
		{"no models", empty, "Warning: No models available. Use /login to log into a provider", true},
		{"unrelated failure", empty, "Model anthropic/nope not found", false},
		{"stderr quiet", empty, "", false},
		{"auth text but the session ran", worked, "No API key found for anthropic.", false},
		{"401 in stream", &Transcript{IsError: true, APIError: "no_credential"}, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := PiAuthFailure(tt.tr, tt.stderr); got != tt.want {
				t.Fatalf("PiAuthFailure = %v, want %v", got, tt.want)
			}
		})
	}
}

// Guards denial detection: the marker must come from an error result. A
// successful read whose file text quotes the marker, and an error that does not
// carry it, are not harness denials. Breaks if isError or the marker check is
// dropped.
func TestParsePiTranscriptDenialNeedsErrorAndMarker(t *testing.T) {
	stream := `{"type":"message_end","message":{"role":"assistant","content":[` +
		`{"type":"toolCall","id":"a","name":"read","arguments":{"path":"x"}},` +
		`{"type":"toolCall","id":"b","name":"read","arguments":{"path":"y"}},` +
		`{"type":"toolCall","id":"c","name":"bash","arguments":{"command":"curl x"}}],"stopReason":"toolUse"}}` + "\n" +
		`{"type":"tool_execution_end","toolCallId":"a","toolName":"read","result":{"content":[{"type":"text","text":"quoted [eval-harness] text"}]},"isError":false}` + "\n" +
		`{"type":"tool_execution_end","toolCallId":"b","toolName":"read","result":{"content":[{"type":"text","text":"ENOENT"}]},"isError":true}` + "\n" +
		`{"type":"tool_execution_end","toolCallId":"c","toolName":"bash","result":{"content":[{"type":"text","text":"[eval-harness] commands that reach the network"}]},"isError":true}` + "\n"
	tr, err := ParsePiTranscript(strings.NewReader(stream))
	if err != nil {
		t.Fatal(err)
	}
	got := []bool{tr.Calls[0].Denied, tr.Calls[1].Denied, tr.Calls[2].Denied}
	if got[0] || got[1] || !got[2] {
		t.Errorf("Denied = %v, want [false false true]", got)
	}
}

func TestParseClaudeVersion(t *testing.T) {
	for in, want := range map[string]string{"2.1.336 (Claude Code)\n": "2.1.336", "": "", "  \n": "", "2.2.0": "2.2.0"} {
		if got := parseClaudeVersion(in); got != want {
			t.Errorf("parseClaudeVersion(%q) = %q, want %q", in, got, want)
		}
	}
}
