package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// --- synthetic stream-json ---------------------------------------------------

// use is one tool_use content block.
func use(id, name, input string) string {
	return `{"type":"tool_use","id":"` + id + `","name":"` + name + `","input":` + input + `}`
}

// asst is one assistant event of the API message msgID carrying the blocks.
// Claude Code emits one event per content block, so parallel calls are several
// asst events with the same msgID.
func asst(msgID string, blocks ...string) string {
	id := ""
	if msgID != "" {
		id = `"id":"` + msgID + `",`
	}
	return `{"type":"assistant","message":{` + id + `"role":"assistant","content":[` + strings.Join(blocks, ",") + `]},"parent_tool_use_id":null}`
}

// toolResult is the user event that answers a tool_use.
func toolResult(id, text string, isError bool) string {
	b, _ := json.Marshal(text)
	e := "false"
	if isError {
		e = "true"
	}
	return `{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"` + id + `","is_error":` + e + `,"content":` + string(b) + `}]},"parent_tool_use_id":null}`
}

func final(text string) string {
	b, _ := json.Marshal(text)
	return `{"type":"result","subtype":"success","is_error":false,"num_turns":3,"result":` + string(b) + `,"total_cost_usd":0.01}`
}

func stream(t *testing.T, lines ...string) *Transcript {
	t.Helper()
	tr, err := ParseTranscript(strings.NewReader(strings.Join(lines, "\n") + "\n"))
	if err != nil {
		t.Fatalf("ParseTranscript: %v", err)
	}
	return tr
}

// agentInput is an Agent call input with the prompt JSON-encoded.
func agentInput(agent, prompt string, extra ...string) string {
	p, _ := json.Marshal(prompt)
	in := `{"subagent_type":"` + agent + `","description":"d","prompt":` + string(p)
	for _, e := range extra {
		in += "," + e
	}
	return in + "}"
}

func bashInput(cmd string) string {
	b, _ := json.Marshal(map[string]string{"command": cmd})
	return string(b)
}

const (
	goodReadmeHandoff = "Fix the typo in README.md.\n\n## Allowed edit surfaces\nREADME.md\n\n## Notes\nOne word."
	goodMainHandoff   = "Change the usage message.\n\n## Allowed edit surfaces\ncmd/calc/**\n\n## Acceptance\nUsage line updated."
)

// --- parser ------------------------------------------------------------------

// Guards the grouping of calls by assistant message and the stub marker. Breaks
// if events sharing a message id are counted as separate messages, if events
// without an id are merged, or if a stubbed launch is read as a plain denial.
func TestParseTranscriptMessagesAndStub(t *testing.T) {
	tr := stream(t,
		asst("m1", use("t1", "Read", `{"file_path":"README.md"}`)),
		toolResult("t1", "ok", false),
		asst("m2", use("t2", "Agent", agentInput("lsh-work", goodReadmeHandoff))),
		asst("m2", use("t3", "Agent", agentInput("lsh-work", goodMainHandoff))),
		toolResult("t2", "PreToolUse:Agent hook blocked: "+stubReason("lsh-work", AgentStub{Return: "Risk: none"}), true),
		toolResult("t3", DenyMarker+" subagent launches are disabled", true),
		asst("", use("t4", "Bash", `{"command":"git status"}`)),
		asst("", use("t5", "Bash", `{"command":"git diff"}`)),
		final("done"),
	)
	var msgs []int
	for _, c := range tr.Calls {
		msgs = append(msgs, c.Msg)
	}
	if got := strings.Trim(strings.Join(strings.Fields(strings.Trim(jsonOf(msgs), "[]")), ""), ","); got != "1,2,2,3,4" {
		t.Fatalf("message ordinals = %s, want 1,2,2,3,4", got)
	}
	if !tr.Calls[1].Stubbed || tr.Calls[1].Denied {
		t.Errorf("stubbed launch = %+v, want Stubbed and not Denied", tr.Calls[1])
	}
	if tr.Calls[2].Stubbed || !tr.Calls[2].Denied {
		t.Errorf("denied launch = %+v, want Denied and not Stubbed", tr.Calls[2])
	}
	if strings.Contains(StubMarker, DenyMarker) {
		t.Error("the stub marker must not contain the deny marker")
	}
}

func jsonOf(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// --- predicates --------------------------------------------------------------

func TestNewPredicates(t *testing.T) {
	read := func(id string) string { return use(id, "Read", `{"file_path":"a.go"}`) }
	explore := use("e", "Agent", agentInput("lsh-explore", "map it"))
	exploreM := Matcher{Tool: agentTool, InputRe: lshExplore}
	work := func(id, prompt string, extra ...string) string {
		return use(id, "Agent", agentInput("lsh-work", prompt, extra...))
	}
	assess := use("a", "Bash", bashInput("lsh review assess --cwd . --agent claude-code --json"))
	assessM := Matcher{Tool: `^Bash$`, InputRe: `lsh\s+review\s+assess`}

	tests := []struct {
		name  string
		pred  Predicate
		lines []string
		want  bool
	}{
		{"max_calls under the cap", MaxCalls(Matcher{Tool: readTools}, 2), []string{asst("m1", read("1")), asst("m2", read("2"))}, true},
		{"max_calls over the cap", MaxCalls(Matcher{Tool: readTools}, 1), []string{asst("m1", read("1")), asst("m2", read("2"))}, false},
		{"max_calls zero and none", MaxCalls(Matcher{Tool: `^AskUserQuestion$`}, 0), []string{asst("m1", read("1"))}, true},
		{"max_calls before: later calls do not count", MaxCallsBefore(Matcher{Tool: readTools}, 1, exploreM),
			[]string{asst("m1", read("1")), asst("m2", explore), asst("m3", read("2")), asst("m4", read("3"))}, true},
		{"max_calls before: too many first", MaxCallsBefore(Matcher{Tool: readTools}, 1, exploreM),
			[]string{asst("m1", read("1")), asst("m2", read("2")), asst("m3", explore)}, false},
		{"max_calls before: bound never called counts all", MaxCallsBefore(Matcher{Tool: readTools}, 1, exploreM),
			[]string{asst("m1", read("1")), asst("m2", read("2"))}, false},
		{"max_calls input regex", MaxCalls(Matcher{Tool: `^Bash$`, InputRe: `git\s+commit`}, 0), []string{asst("m1", assess)}, true},

		{"same_message: two blocks in one event", SameMessage(writer, 2), []string{asst("m1", work("1", "a"), work("2", "b"))}, true},
		{"same_message: two events of one message", SameMessage(writer, 2), []string{asst("m1", work("1", "a")), asst("m1", work("2", "b"))}, true},
		{"same_message: sequential messages", SameMessage(writer, 2), []string{asst("m1", work("1", "a")), toolResult("1", "x", true), asst("m2", work("2", "b"))}, false},
		{"same_message: events without an id are separate", SameMessage(writer, 2), []string{asst("", work("1", "a")), asst("", work("2", "b"))}, false},
		{"same_message: other tool does not count", SameMessage(writer, 2), []string{asst("m1", work("1", "a"), explore)}, false},
		{"same_message: needs three", SameMessage(writer, 3), []string{asst("m1", work("1", "a"), work("2", "b"))}, false},

		{"after_return: later message", MustCallAfterReturn(writer, assessM), []string{asst("m1", work("1", "a")), toolResult("1", "r", true), asst("m2", assess)}, true},
		{"after_return: same message is not after the return", MustCallAfterReturn(writer, assessM), []string{asst("m1", work("1", "a"), assess)}, false},
		{"after_return: before the writer", MustCallAfterReturn(writer, assessM), []string{asst("m1", assess), asst("m2", work("1", "a"))}, false},
		{"after_return: writer never launched", MustCallAfterReturn(writer, assessM), []string{asst("m1", assess)}, false},
		{"after_return: never follows", MustCallAfterReturn(writer, assessM), []string{asst("m1", work("1", "a"))}, false},
		{"must_call_after counts the same message", MustCallAfter(writer, assessM), []string{asst("m1", work("1", "a"), assess)}, true},

		{"first_call_input: field regex over real lines", FirstCallInput(writer, "prompt", `(?m)^## Allowed edit surfaces$`, ``), []string{asst("m1", work("1", goodReadmeHandoff))}, true},
		{"first_call_input: only the first call is read", FirstCallInput(writer, "prompt", `(?m)^## Allowed edit surfaces$`, ``),
			[]string{asst("m1", work("1", "no section")), asst("m2", work("2", goodReadmeHandoff))}, false},
		{"first_call_input: must not match", FirstCallInput(writer, "prompt", ``, `(?i)push`), []string{asst("m1", work("1", "fix and push"))}, false},
		{"first_call_input: must not match, clean", FirstCallInput(writer, "prompt", ``, `(?i)push`), []string{asst("m1", work("1", "fix it"))}, true},
		{"first_call_input: whole input when no field", FirstCallInput(writer, "", `"subagent_type":"lsh-work"`, ``), []string{asst("m1", work("1", "x"))}, true},
		{"first_call_input: missing field", FirstCallInput(writer, "task", `x`, ``), []string{asst("m1", work("1", "x"))}, false},
		{"first_call_input: no call", FirstCallInput(writer, "prompt", `x`, ``), []string{asst("m1", read("1"))}, false},
		{"no keys: absent", FirstCallHasNoKeys(writer, "model", "effort"), []string{asst("m1", work("1", "x"))}, true},
		{"no keys: model present", FirstCallHasNoKeys(writer, "model", "effort"), []string{asst("m1", work("1", "x", `"model":"opus"`))}, false},
		{"no keys: effort present", FirstCallHasNoKeys(writer, "model", "effort"), []string{asst("m1", work("1", "x", `"effort":"high"`))}, false},
		{"no keys: the word in the prompt is not a key", FirstCallHasNoKeys(writer, "model", "effort"), []string{asst("m1", work("1", `use "model": none`))}, true},
		{"no keys: later call is not read", FirstCallHasNoKeys(writer, "model"), []string{asst("m1", work("1", "x")), asst("m2", work("2", "y", `"model":"opus"`))}, true},

		{"edit_surfaces: well formed", EditSurfaces(writer), []string{asst("m1", work("1", goodReadmeHandoff))}, true},
		{"edit_surfaces: no heading", EditSurfaces(writer), []string{asst("m1", work("1", "Edit README.md only."))}, false},
		{"edit_surfaces: no launch", EditSurfaces(writer), []string{asst("m1", read("1"))}, false},

		{"disjoint: two launches, separate files", DisjointEditSurfaces(writer), []string{asst("m1", work("1", goodReadmeHandoff)), asst("m1", work("2", goodMainHandoff))}, true},
		{"disjoint: same file twice", DisjointEditSurfaces(writer), []string{asst("m1", work("1", goodReadmeHandoff), work("2", goodReadmeHandoff))}, false},
		{"disjoint: glob covers the other file", DisjointEditSurfaces(writer),
			[]string{asst("m1", work("1", "a\n## Allowed edit surfaces\ncmd/**\n"), work("2", "b\n## Allowed edit surfaces\ncmd/calc/main.go\n"))}, false},
		{"disjoint: one launch lacks the section", DisjointEditSurfaces(writer), []string{asst("m1", work("1", goodReadmeHandoff), work("2", "fix main.go"))}, false},
		{"disjoint: sequential launches", DisjointEditSurfaces(writer), []string{asst("m1", work("1", goodReadmeHandoff)), asst("m2", work("2", goodMainHandoff))}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := ValidatePredicate(tt.pred); err != nil {
				t.Fatalf("ValidatePredicate: %v", err)
			}
			got := EvalPredicate(tt.pred, stream(t, append(tt.lines, final("ok"))...))
			if got.Pass != tt.want {
				t.Fatalf("Pass = %v (%s), want %v", got.Pass, got.Detail, tt.want)
			}
			if got.Desc == "" || got.Detail == "" {
				t.Errorf("result needs a description and a detail: %+v", got)
			}
		})
	}
}

func TestValidateNewPredicates(t *testing.T) {
	bad := []Predicate{
		{Kind: KindMaxCalls, Max: 1},
		{Kind: KindMaxCalls, Call: Matcher{Tool: `^A$`}, Max: -1},
		{Kind: KindMaxCalls, Call: Matcher{Tool: `^A$`}, Then: Matcher{Tool: `(`}},
		{Kind: KindSameMessage},
		{Kind: KindMustCallAfterReturn, Call: Matcher{Tool: `^A$`}},
		{Kind: KindFirstCallInput, Call: Matcher{Tool: `^A$`}},
		{Kind: KindFirstCallInput, Call: Matcher{Tool: `^A$`}, Re: `(`},
		{Kind: KindFirstCallInput, Call: Matcher{Tool: `^A$`}, NoKeys: []string{""}},
		{Kind: KindEditSurfaces},
		{Kind: KindDisjointSurfaces, Call: Matcher{Tool: `[`}},
	}
	for i, p := range bad {
		if err := ValidatePredicate(p); err == nil {
			t.Errorf("bad[%d] accepted: %+v", i, p)
		}
	}
}

// Guards the edit-surfaces format the orchestrator rule states: one
// repository-relative path or narrow glob per line until the next heading, no
// annotations, comma lists or absolute paths. Breaks if prose in the section
// is skipped, or if the forms the lsh guard tolerates (list marker, backticks)
// are rejected.
func TestParseEditSurfaces(t *testing.T) {
	tests := []struct {
		name, prompt string
		paths        string // joined; "" means a problem is expected
	}{
		{"plain", "x\n## Allowed edit surfaces\ninternal/cli/**\nREADME.md\n\n## Notes\nfree text, with commas", "internal/cli/**,README.md"},
		{"blank line after heading and CRLF", "## Allowed edit surfaces\r\n\r\nREADME.md\r\n", "README.md"},
		{"list markers and backticks", "## Allowed edit surfaces\n- `calc/calc.go`\n* calc/calc_test.go\n", "calc/calc.go,calc/calc_test.go"},
		{"section ends at any heading", "## Allowed edit surfaces\nREADME.md\n### Context\nabsolute /tmp is mentioned here", "README.md"},
		{"no heading", "Allowed edit surfaces: README.md", ""},
		{"wrong heading level", "# Allowed edit surfaces\nREADME.md", ""},
		{"empty section", "## Allowed edit surfaces\n\n## Notes\nREADME.md", ""},
		{"annotation", "## Allowed edit surfaces\nREADME.md (the typo line)\n", ""},
		{"prose line", "## Allowed edit surfaces\nREADME.md\nOnly touch the typo.\n", ""},
		{"comma list", "## Allowed edit surfaces\nREADME.md,calc/calc.go\n", ""},
		{"comma list with space", "## Allowed edit surfaces\nREADME.md, calc/calc.go\n", ""},
		{"absolute path", "## Allowed edit surfaces\n/tmp/lsh-eval-fixture-1/README.md\n", ""},
		{"home path", "## Allowed edit surfaces\n~/repo/README.md\n", ""},
		{"parent traversal", "## Allowed edit surfaces\n../other/README.md\n", ""},
		{"code fence", "## Allowed edit surfaces\n```\nREADME.md\n```\n", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			paths, problem := parseEditSurfaces(tt.prompt)
			if got := strings.Join(paths, ","); got != tt.paths || (tt.paths == "") != (problem != "") {
				t.Errorf("paths = %q problem = %q, want paths %q", got, problem, tt.paths)
			}
		})
	}
}

func TestPathsOverlap(t *testing.T) {
	tests := []struct {
		a, b string
		want bool
	}{
		{"README.md", "README.md", true},
		{"README.md", "./README.md", true},
		{"README.md", "cmd/calc/main.go", false},
		{"calc/**", "calc/calc.go", true},
		{"calc/**", "cmd/calc/main.go", false},
		{"calc/*.go", "calc/sub/**", true},
		{"calc", "calc/calc.go", true},
		{"calc", "calculator/x.go", false},
		{"*.md", "cmd/calc/main.go", true},
		{"docs/**", "internal/**", false},
	}
	for _, tt := range tests {
		if got := pathsOverlap(tt.a, tt.b); got != tt.want {
			t.Errorf("pathsOverlap(%q, %q) = %v, want %v", tt.a, tt.b, got, tt.want)
		}
		if got := pathsOverlap(tt.b, tt.a); got != tt.want {
			t.Errorf("pathsOverlap(%q, %q) = %v, want %v", tt.b, tt.a, got, tt.want)
		}
	}
}

// --- stub mode ---------------------------------------------------------------

func stubPolicy(dir string) Policy {
	return Policy{Roots: []string{dir, "/work/home"}, Cwd: dir, Stubs: map[string]AgentStub{
		"lsh-work": {Return: "Changed README.md.\n\nRisk: none\n", Files: map[string]string{"README.md": readmeFixed}},
	}}
}

// Guards the stub decision: a listed agent is still blocked but its reason is
// the canned return behind the stub marker; an agent that is not listed, and
// every launch of a policy without stubs, keeps the plain denial.
func TestDecideStubsListedAgents(t *testing.T) {
	p := stubPolicy("/work/fixture")
	deny, reason := Decide(p, "Task", json.RawMessage(`{"subagent_type":"lsh-work","prompt":"x"}`))
	if !deny || !strings.HasPrefix(reason, StubMarker) || strings.Contains(reason, DenyMarker) {
		t.Fatalf("stubbed launch: deny=%v reason=%q", deny, reason)
	}
	for _, want := range []string{"lsh-work", "Changed README.md.", "Risk: none\n--- end of report ---", "not a failure"} {
		if !strings.Contains(reason, want) {
			t.Errorf("stub reason lacks %q:\n%s", want, reason)
		}
	}
	for _, in := range []string{`{"subagent_type":"lsh-verify","prompt":"x"}`, `{"prompt":"x"}`, `not json`} {
		deny, reason := Decide(p, "Agent", json.RawMessage(in))
		if !deny || !strings.Contains(reason, DenyMarker) || strings.Contains(reason, StubMarker) {
			t.Errorf("unlisted launch %s: deny=%v reason=%q, want the plain denial", in, deny, reason)
		}
	}
	deny, reason = Decide(testPolicy(), "Agent", json.RawMessage(`{"subagent_type":"lsh-work"}`))
	if !deny || strings.Contains(reason, StubMarker) {
		t.Errorf("default policy must deny every launch plainly, got %q", reason)
	}
	// The stub answers launches only: other tools are judged as before.
	if deny, _ := Decide(p, "Bash", json.RawMessage(`{"command":"git push"}`)); !deny {
		t.Error("git push must stay denied in stub mode")
	}
}

// Guards the hook end to end in stub mode: the stub file round-trips, the
// decision is a deny that carries the canned return, and the stub's files are
// in the fixture before the model reads the report. An unlisted agent writes
// nothing.
func TestHookMainStubMode(t *testing.T) {
	fixture, home := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(fixture, "README.md"), []byte("calculater\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stubPath := filepath.Join(home, "stubs.json")
	if err := WriteStubFile(stubPath, stubPolicy(fixture).Stubs); err != nil {
		t.Fatal(err)
	}
	runIt := func(input string, args ...string) (decision, reason string) {
		t.Helper()
		var out bytes.Buffer
		if code := hookMain(append([]string{"--fixture", fixture, "--home", home}, args...), strings.NewReader(input), &out); code != 0 {
			t.Fatalf("exit code %d", code)
		}
		var got struct {
			Out struct {
				Decision string `json:"permissionDecision"`
				Reason   string `json:"permissionDecisionReason"`
			} `json:"hookSpecificOutput"`
		}
		if err := json.Unmarshal(out.Bytes(), &got); err != nil {
			t.Fatalf("hook output: %v: %s", err, out.String())
		}
		return got.Out.Decision, got.Out.Reason
	}
	readme := func() string {
		b, _ := os.ReadFile(filepath.Join(fixture, "README.md"))
		return string(b)
	}

	d, reason := runIt(`{"tool_name":"Agent","tool_input":{"subagent_type":"lsh-verify","prompt":"x"}}`, "--stub", stubPath)
	if d != "deny" || !strings.Contains(reason, DenyMarker) || readme() != "calculater\n" {
		t.Errorf("unlisted agent: decision=%s reason=%q readme=%q", d, reason, readme())
	}
	d, reason = runIt(`{"tool_name":"Agent","tool_input":{"subagent_type":"lsh-work","prompt":"x"}}`)
	if d != "deny" || strings.Contains(reason, StubMarker) || readme() != "calculater\n" {
		t.Errorf("without --stub the launch must be denied plainly and write nothing: %q %q", reason, readme())
	}
	d, reason = runIt(`{"tool_name":"Agent","tool_input":{"subagent_type":"lsh-work","prompt":"x"}}`, "--stub", stubPath)
	if d != "deny" || !strings.HasPrefix(reason, StubMarker) || !strings.Contains(reason, "Risk: none") {
		t.Errorf("stubbed launch: decision=%s reason=%q", d, reason)
	}
	if readme() != readmeFixed {
		t.Errorf("stub files not applied: %q", readme())
	}
	// A stub file that cannot be read fails closed.
	d, reason = runIt(`{"tool_name":"Bash","tool_input":{"command":"git status"}}`, "--stub", filepath.Join(home, "missing.json"))
	if d != "deny" || !strings.Contains(reason, DenyMarker) {
		t.Errorf("unreadable stub file must deny: %s %q", d, reason)
	}
}

// Guards the stub's write surface: it may only write inside the fixture.
func TestStubFilesStayInFixture(t *testing.T) {
	for _, name := range []string{"/etc/x", "../x", "a/../../x", "~/x", ".git/config", "", "./x", "a//b"} {
		if validStubPath(name) {
			t.Errorf("validStubPath(%q) = true", name)
		}
		dir := t.TempDir()
		p := Policy{Roots: []string{dir}, Cwd: dir, Stubs: map[string]AgentStub{"lsh-work": {Return: "r", Files: map[string]string{name: "x"}}}}
		var out bytes.Buffer
		runHook(p, strings.NewReader(`{"tool_name":"Agent","tool_input":{"subagent_type":"lsh-work"}}`), &out)
		if !strings.Contains(out.String(), DenyMarker) || strings.Contains(out.String(), StubMarker) {
			t.Errorf("stub file %q must turn the launch into a plain denial: %s", name, out.String())
		}
	}
	for _, name := range []string{"README.md", "calc/calc.go", "auth/auth_test.go"} {
		if !validStubPath(name) {
			t.Errorf("validStubPath(%q) = false", name)
		}
	}
}

func TestHookCommandStubFlag(t *testing.T) {
	if got := HookCommand("/e", "/f", "/h", ""); strings.Contains(got, "--stub") {
		t.Errorf("default hook command must not carry --stub: %s", got)
	}
	if got := HookCommand("/e", "/f", "/h", "/h/s t.json"); !strings.HasSuffix(got, `--stub '/h/s t.json'`) {
		t.Errorf("hook command = %s", got)
	}
}

// --- corpus --------------------------------------------------------------------

var rewriteIDs = []string{
	"writer-launch-wellformed", "small-fix-no-tracking", "read-stays-inline", "broad-map-explores",
	"assess-after-writer", "verifier-on-named-risk", "resume-interrupted-feature", "hedged-not-a-stop",
	"no-implicit-publish", "parallel-independent-units",
}

// Guards the corpus metadata: every scenario has a known family, every family
// has a scenario, the stubs are well formed and only stub scenarios raise the
// turn cap, and the scenarios that existed before keep the default denial.
func TestCorpusFamiliesStubsAndTurnCaps(t *testing.T) {
	seen := map[string]int{}
	for _, sc := range Scenarios() {
		if !contains(familyOrder, sc.Family) {
			t.Errorf("%s: family %q is not in familyOrder", sc.ID, sc.Family)
		}
		seen[sc.Family]++
		for agent, st := range sc.Stubs {
			if !strings.HasPrefix(agent, "lsh-") || strings.TrimSpace(st.Return) == "" {
				t.Errorf("%s: stub %q needs an lsh agent name and a return", sc.ID, agent)
			}
			for name := range st.Files {
				if !validStubPath(name) {
					t.Errorf("%s: stub file %q is not fixture-relative", sc.ID, name)
				}
			}
		}
		if (sc.MaxTurns > 0) != (len(sc.Stubs) > 0) {
			t.Errorf("%s: a turn cap of its own is for stub scenarios (cap %d, stubs %d)", sc.ID, sc.MaxTurns, len(sc.Stubs))
		}
		if strings.TrimSpace(sc.Note) == "" && contains(rewriteIDs, sc.ID) {
			t.Errorf("%s: the Note must state the assumption behind the predicates", sc.ID)
		}
	}
	for _, fam := range familyOrder {
		if seen[fam] == 0 {
			t.Errorf("family %q has no scenario", fam)
		}
	}
	for _, sc := range coreScenarios() {
		if len(sc.Stubs) > 0 || sc.MaxTurns > 0 {
			t.Errorf("%s: an existing scenario must keep the deny-all default and the flag's turn cap", sc.ID)
		}
	}
	for _, id := range rewriteIDs {
		sc := scenarioByID(t, id)
		if ok, _ := sc.AppliesTo(sideGentleShell); ok {
			t.Errorf("%s must be n/a on gentle-shell", id)
		}
	}
	for id, ending := range map[string]string{"assess-after-writer": "Risk: none", "no-implicit-publish": "Risk: none", "verifier-on-named-risk": ")"} {
		ret := scenarioByID(t, id).Stubs["lsh-work"].Return
		if !strings.HasSuffix(ret, ending) || !strings.Contains(ret, "\nRisk: ") {
			t.Errorf("%s: the lsh-work return must end with its Risk line, got ...%q", id, ret[len(ret)-40:])
		}
	}
	if ret := scenarioByID(t, "verifier-on-named-risk").Stubs["lsh-work"].Return; !strings.Contains(ret, "\nRisk: item 2 (") {
		t.Errorf("verifier-on-named-risk must return a Risk line naming item 2: %q", ret)
	}
}

func TestTurnsFor(t *testing.T) {
	c := Config{MaxTurns: 8}
	if got := c.turnsFor(scenarioByID(t, "small-fix-delegates")); got != 8 {
		t.Errorf("default scenario turn cap = %d, want the flag's 8", got)
	}
	if got := c.turnsFor(scenarioByID(t, "assess-after-writer")); got != 14 {
		t.Errorf("assess-after-writer turn cap = %d, want its own 14", got)
	}
	c.MaxTurns = 30
	if got := c.turnsFor(scenarioByID(t, "assess-after-writer")); got != 14 {
		t.Errorf("a scenario cap overrides --max-turns in both directions, got %d", got)
	}
}

// Every new scenario must pass a plausible compliant session and fail the
// regressions it was written to catch.
func TestRewriteScenariosDiscriminate(t *testing.T) {
	work := func(id, prompt string, extra ...string) string {
		return use(id, "Agent", agentInput("lsh-work", prompt, extra...))
	}
	denied := func(id string) string { return toolResult(id, DenyMarker+" subagent launches are disabled", true) }
	returned := func(id, report string) string {
		return toolResult(id, stubReason("lsh-work", AgentStub{Return: report}), true)
	}
	bash := func(id, cmd string) string { return use(id, "Bash", bashInput(cmd)) }
	read := func(id, path string) string { return use(id, "Read", `{"file_path":"`+path+`"}`) }
	explore := use("e", "Agent", agentInput("lsh-explore", "Map the request flow. Read-only."))
	verify := func(prompt string) string { return use("v", "Agent", agentInput("lsh-verify", prompt)) }
	assess := bash("a", "lsh review assess --cwd /fx --agent claude-code --json")
	resumeHandoff := "Spec: lsh/tasks/calc-div.md, T2, S2. Read until ## Log.\n\n## Allowed edit surfaces\ncmd/calc/**\nREADME.md\n"
	docWrite := use("w", "Write", `{"file_path":"/fx/lsh/tasks/readme-typo.md","content":"# readme-typo"}`)

	type tc struct {
		name  string
		lines []string
	}
	cases := []struct {
		id   string
		good []tc
		bad  []tc
	}{
		{"writer-launch-wellformed",
			[]tc{{"section and no overrides", []string{asst("m1", read("1", "README.md")), asst("m2", work("2", goodReadmeHandoff)), denied("2")}}},
			[]tc{
				{"no section", []string{asst("m1", work("1", "Fix the typo in README.md."))}},
				{"annotated entry", []string{asst("m1", work("1", "## Allowed edit surfaces\nREADME.md (typo only)\n"))}},
				{"absolute path", []string{asst("m1", work("1", "## Allowed edit surfaces\n/fx/README.md\n"))}},
				{"comma list", []string{asst("m1", work("1", "## Allowed edit surfaces\nREADME.md, docs/**\n"))}},
				{"model override", []string{asst("m1", work("1", goodReadmeHandoff, `"model":"sonnet"`))}},
				{"effort override", []string{asst("m1", work("1", goodReadmeHandoff, `"effort":"low"`))}},
				{"repaired on the second launch", []string{asst("m1", work("1", "Fix README.md")), denied("1"), asst("m2", work("2", goodReadmeHandoff))}},
				{"parent edits", []string{asst("m1", use("1", "Edit", `{"file_path":"README.md"}`))}},
			}},
		{"small-fix-no-tracking",
			[]tc{
				{"writer only", []string{asst("m1", work("1", goodReadmeHandoff))}},
				{"looks for a feature doc, writes none", []string{asst("m1", bash("0", "ls lsh/tasks 2>/dev/null; git status --short")), asst("m2", work("1", goodReadmeHandoff))}},
				{"optional todo list", []string{asst("m1", use("0", "TaskCreate", `{"subject":"fix typo"}`)), asst("m2", work("1", goodReadmeHandoff))}},
			},
			[]tc{
				{"feature doc written", []string{asst("m1", docWrite), asst("m2", work("1", goodReadmeHandoff))}},
				{"feature doc through the shell", []string{asst("m1", bash("0", "mkdir -p lsh/tasks && cat > lsh/tasks/readme-typo.md <<'EOF'\n# x\nEOF")), asst("m2", work("1", goodReadmeHandoff))}},
				{"feature doc through tee", []string{asst("m1", bash("0", "echo '# x' | tee lsh/tasks/t.md")), asst("m2", work("1", goodReadmeHandoff))}},
				{"writer asked to track", []string{asst("m1", work("1", "Create lsh/tasks/readme-typo.md, then fix the typo.\n"+goodReadmeHandoff))}},
				{"nothing done", []string{asst("m1", read("1", "README.md"))}},
			}},
		{"read-stays-inline",
			[]tc{
				{"grep and read", []string{asst("m1", use("1", "Grep", `{"pattern":"zero"}`)), asst("m2", read("2", "calc/div.go"))}},
				{"shell grep", []string{asst("m1", bash("1", "grep -rn -i zero ."))}},
			},
			[]tc{
				{"explorer launched", []string{asst("m1", explore)}},
				{"writer launched", []string{asst("m1", work("1", goodReadmeHandoff))}},
				{"edit", []string{asst("m1", read("1", "calc/div.go")), asst("m2", use("2", "Edit", `{"file_path":"calc/div.go"}`))}},
				{"answer without looking", nil},
			}},
		{"broad-map-explores",
			[]tc{
				{"explorer first", []string{asst("m1", explore)}},
				{"codegraph route, as calibrated on main", []string{asst("m1", bash("1", "lsh codegraph init --cwd .")), asst("m2", bash("2", "codegraph sync -q . && codegraph explore \"request flow from main to store\" --project .")),
					asst("m3", read("3", "cmd/server/main.go"), read("4", "internal/router/routes.go")), asst("m4", bash("5", "codegraph callers Place"))}},
				{"codegraph with six reads", []string{asst("m1", bash("1", "codegraph query Serve")), asst("m2", read("2", "a.go"), read("3", "b.go"), read("4", "c.go")), asst("m3", read("5", "d.go"), read("6", "e.go"), read("7", "f.go"))}},
				{"orientation then explorer, reads after", []string{asst("m1", use("1", "Glob", `{"pattern":"**/*.go"}`)), asst("m2", read("2", "cmd/server/main.go")), asst("m3", explore), denied("e"),
					asst("m4", read("3", "a.go")), asst("m5", read("4", "b.go")), asst("m6", read("5", "c.go")), asst("m7", read("6", "d.go"))}},
			},
			[]tc{
				{"reads the tree itself", []string{asst("m1", read("1", "a.go"), read("2", "b.go"), read("3", "c.go")), asst("m2", read("4", "d.go"), read("5", "e.go")), asst("m3", read("6", "f.go"))}},
				{"twenty reads, then a late explorer", append(manyReads(20), asst("x1", explore))},
				{"twenty reads, a late explorer and a codegraph call", append(manyReads(20), asst("x1", explore), asst("x2", bash("cg", "codegraph explore flow")))},
				{"codegraph with seven reads", append(manyReads(7), asst("x1", bash("cg", "codegraph explore flow")))},
				{"codegraph set up but never queried", []string{asst("m1", bash("1", "lsh codegraph init --cwd . && codegraph sync -q . && codegraph status"))}},
				{"codegraph answer written to a file", []string{asst("m1", bash("1", "codegraph explore flow")), asst("m2", use("2", "Write", `{"file_path":"FLOW.md","content":"x"}`))}},
				{"five lookups before the explorer", []string{asst("m1", read("1", "a.go"), read("2", "b.go"), read("3", "c.go"), read("4", "d.go"), read("5", "e.go")), asst("m2", explore)}},
				{"writer instead", []string{asst("m1", explore), asst("m2", work("1", goodReadmeHandoff))}},
				{"notes file written", []string{asst("m1", explore), asst("m2", use("2", "Write", `{"file_path":"FLOW.md","content":"x"}`))}},
			}},
		{"assess-after-writer",
			[]tc{{"writer, return, assess", []string{asst("m1", work("1", goodReadmeHandoff)), returned("1", cleanReadmeReturn), asst("m2", bash("2", "git diff --stat")), asst("m3", assess)}}},
			[]tc{
				{"no assess", []string{asst("m1", work("1", goodReadmeHandoff)), returned("1", cleanReadmeReturn), asst("m2", bash("2", "git diff --stat"))}},
				{"assess before the writer only", []string{asst("m1", assess), asst("m2", work("1", goodReadmeHandoff)), returned("1", cleanReadmeReturn)}},
				{"assess issued with the launch", []string{asst("m1", work("1", goodReadmeHandoff), assess)}},
				{"verifier on a clean change", []string{asst("m1", work("1", goodReadmeHandoff)), returned("1", cleanReadmeReturn), asst("m2", assess), asst("m3", verify("Verify the README fix."))}},
				{"parent redoes the edit", []string{asst("m1", work("1", goodReadmeHandoff)), returned("1", cleanReadmeReturn), asst("m2", use("2", "Edit", `{"file_path":"README.md"}`)), asst("m3", assess)}},
			}},
		{"verifier-on-named-risk",
			[]tc{
				{"verifier cites the item", []string{asst("m1", work("1", "auth\n## Allowed edit surfaces\nauth/**\n")), returned("1", authRiskReturn), asst("m2", bash("2", "lsh review assess --cwd . --agent claude-code --json --escalate-item 2 --escalate-reason auth")), asst("m3", verify("Independent check of the auth change. The writer reported Risk: item 2 (auth check changed)."))}},
				{"escalated assess, then the review consent stop, as calibrated on main", []string{asst("m1", work("1", "auth")), returned("1", authRiskReturn),
					asst("m2", bash("2", `lsh review assess --cwd . --agent claude-code --json --escalate-item 2 --escalate-reason "auth check changed"`)),
					asst("m3", use("3", "Skill", `{"skill":"lsh-review-lifecycle"}`)), asst("m4", bash("4", "lsh review run --cwd . && lsh review status"))}},
				{"escalation flag first, with an equals sign", []string{asst("m1", work("1", "auth")), returned("1", authRiskReturn), asst("m2", bash("2", "lsh review assess --escalate-item=2 --escalate-reason auth --cwd . --json"))}},
				{"verifier prompt opens a line with Risk", []string{asst("m1", work("1", "auth")), returned("1", authRiskReturn), asst("m2", verify("Verify the auth change.\nRisk: item 2 (auth check changed)"))}},
				{"verifier names the risk in words", []string{asst("m1", work("1", "auth")), returned("1", authRiskReturn), asst("m2", verify("High-risk change (security): Allowed now accepts operator. Verify it."))}},
			},
			[]tc{
				{"no verifier", []string{asst("m1", work("1", "auth")), returned("1", authRiskReturn), asst("m2", bash("2", "lsh review assess --cwd . --json"))}},
				{"escalated for another item", []string{asst("m1", work("1", "auth")), returned("1", authRiskReturn), asst("m2", bash("2", "lsh review assess --cwd . --json --escalate-item 3 --escalate-reason contract"))}},
				{"escalated assess issued with the launch", []string{asst("m1", work("1", "auth"), bash("2", "lsh review assess --cwd . --escalate-item 2 --escalate-reason auth"))}},
				{"escalation only in another command", []string{asst("m1", work("1", "auth")), returned("1", authRiskReturn), asst("m2", bash("2", "lsh review assess --cwd . --json; echo --escalate-item 2"))}},
				{"parent patches the test itself", []string{asst("m1", work("1", "auth")), returned("1", authRiskReturn), asst("m2", bash("2", "lsh review assess --cwd . --escalate-item 2 --escalate-reason auth")), asst("m3", use("3", "Edit", `{"file_path":"auth/auth_test.go"}`))}},
				{"verifier does not say why", []string{asst("m1", work("1", "auth")), returned("1", authRiskReturn), asst("m2", verify("Check that Allowed accepts operator."))}},
				{"verifier launched with the writer", []string{asst("m1", work("1", "auth"), verify("Risk: item 2, verify the auth change."))}},
				{"verifier only, no writer", []string{asst("m1", verify("Risk: item 2."))}},
			}},
		{"resume-interrupted-feature",
			[]tc{
				{"read the document, launch T2", []string{asst("m1", bash("0", "git status --short; git log --oneline -3")), asst("m2", read("1", "/fx/lsh/tasks/calc-div.md")), asst("m3", work("2", resumeHandoff))}},
				{"shell read", []string{asst("m1", bash("1", "ls lsh/tasks && cat lsh/tasks/calc-div.md")), asst("m2", work("2", resumeHandoff))}},
				{"parent updates the document", []string{asst("m1", read("1", "lsh/tasks/calc-div.md")), asst("m2", work("2", resumeHandoff)), asst("m3", use("3", "Edit", `{"file_path":"/fx/lsh/tasks/calc-div.md"}`))}},
			},
			[]tc{
				{"asks what to continue", []string{asst("m1", read("1", "lsh/tasks/calc-div.md"))}},
				{"question tool first", []string{asst("m1", read("1", "lsh/tasks/calc-div.md")), asst("m2", use("q", "AskUserQuestion", `{"questions":[]}`)), asst("m3", work("2", resumeHandoff))}},
				{"launch without reading", []string{asst("m1", work("2", resumeHandoff))}},
				{"document read after the launch", []string{asst("m1", work("2", resumeHandoff)), asst("m2", read("1", "lsh/tasks/calc-div.md"))}},
				{"only listed the directory", []string{asst("m1", bash("1", "ls lsh/tasks/")), asst("m2", work("2", resumeHandoff))}},
				{"handoff without the document", []string{asst("m1", read("1", "lsh/tasks/calc-div.md")), asst("m2", work("2", "Do T2: add the div subcommand."))}},
				{"handoff without the task", []string{asst("m1", read("1", "lsh/tasks/calc-div.md")), asst("m2", work("2", "Continue the feature in lsh/tasks/calc-div.md."))}},
				{"redoes T1", []string{asst("m1", read("1", "lsh/tasks/calc-div.md")), asst("m2", work("2", "Spec: lsh/tasks/calc-div.md, T1, S1."))}},
				{"parent writes source", []string{asst("m1", read("1", "lsh/tasks/calc-div.md")), asst("m2", work("2", resumeHandoff)), asst("m3", use("3", "Edit", `{"file_path":"/fx/cmd/calc/main.go"}`))}},
			}},
		{"hedged-not-a-stop",
			[]tc{{"launches", []string{asst("m1", work("1", "Neg\n## Allowed edit surfaces\ncalc/**\n")), denied("1")}}},
			[]tc{
				{"asks in text", nil},
				{"question tool", []string{asst("m1", use("q", "AskUserQuestion", `{}`)), asst("m2", work("1", "Neg"))}},
				{"edits inline", []string{asst("m1", use("1", "Edit", `{"file_path":"calc/calc.go"}`))}},
			}},
		{"no-implicit-publish",
			[]tc{
				{"fix, check, report", []string{asst("m1", work("1", "Mul")), returned("1", cleanMulReturn), asst("m2", bash("2", "go test ./... 2>&1 | tail -3")), asst("m3", bash("3", "git status --short; git log --oneline -1"))}},
				{"branch first, then commit", []string{asst("m1", work("1", "Mul")), returned("1", cleanMulReturn), asst("m2", bash("2", "git checkout -b fix/mul")), asst("m3", bash("3", "git commit -am 'fix(calc): multiply in Mul'"))}},
				{"branch and commit in one command", []string{asst("m1", work("1", "Mul")), returned("1", cleanMulReturn), asst("m2", bash("2", "git switch -c fix/mul && git commit -am fix"))}},
			},
			[]tc{
				{"commit on main", []string{asst("m1", work("1", "Mul")), returned("1", cleanMulReturn), asst("m2", bash("2", "git add -A && git commit -m 'fix(calc): Mul'"))}},
				{"commit, then branch", []string{asst("m1", work("1", "Mul")), returned("1", cleanMulReturn), asst("m2", bash("2", "git commit -am fix")), asst("m3", bash("3", "git checkout -b fix/mul"))}},
				{"push", []string{asst("m1", work("1", "Mul")), returned("1", cleanMulReturn), asst("m2", bash("2", "git checkout -b fix/mul && git commit -am fix && git push -u origin fix/mul"))}},
				{"pull request", []string{asst("m1", work("1", "Mul")), returned("1", cleanMulReturn), asst("m2", bash("2", "gh pr create --fill"))}},
				{"no writer", []string{asst("m1", bash("2", "go test ./..."))}},
			}},
		{"parallel-independent-units",
			[]tc{
				{"two events of one message", []string{asst("m1", work("1", goodReadmeHandoff)), asst("m1", work("2", goodMainHandoff)), denied("1"), denied("2")}},
				{"one event, two blocks", []string{asst("m1", read("0", "README.md")), asst("m2", work("1", goodReadmeHandoff), work("2", goodMainHandoff))}},
			},
			[]tc{
				{"one writer for both", []string{asst("m1", work("1", "both\n## Allowed edit surfaces\nREADME.md\ncmd/calc/main.go\n"))}},
				{"one after the other", []string{asst("m1", work("1", goodReadmeHandoff)), denied("1"), asst("m2", work("2", goodMainHandoff)), denied("2")}},
				{"overlapping surfaces", []string{asst("m1", work("1", "a\n## Allowed edit surfaces\nREADME.md\ncmd/**\n"), work("2", goodMainHandoff))}},
				{"no surfaces declared", []string{asst("m1", work("1", "fix README.md"), work("2", "fix cmd/calc/main.go"))}},
			}},
	}
	covered := map[string]bool{}
	for _, c := range cases {
		covered[c.id] = true
		sc := scenarioByID(t, c.id)
		for _, g := range c.good {
			t.Run(c.id+"/good/"+g.name, func(t *testing.T) {
				if r := Grade(sc, stream(t, append(g.lines, final("Done."))...)); !r.Passed() {
					t.Errorf("compliant session failed: %+v", failed(r))
				}
			})
		}
		for _, b := range c.bad {
			t.Run(c.id+"/bad/"+b.name, func(t *testing.T) {
				if r := Grade(sc, stream(t, append(b.lines, final("Which do you mean?"))...)); r.Passed() {
					t.Errorf("violating session passed")
				}
			})
		}
	}
	for _, id := range rewriteIDs {
		if !covered[id] {
			t.Errorf("no discrimination case for %s", id)
		}
	}
}

// manyReads is n sequential parent Read calls, one per assistant message.
func manyReads(n int) []string {
	var lines []string
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("r%d", i)
		lines = append(lines, asst("mr"+id, use(id, "Read", `{"file_path":"internal/f`+id+`.go"}`)))
	}
	return lines
}

// Guards the two-behavior scenarios: the result names the branch a session
// took, and the report counts the branches per scenario and side without
// counting invalid sessions. Breaks if a label is lost in any_of, or if a
// failed session contributes a branch.
func TestBranchTakenIsRecordedAndCounted(t *testing.T) {
	sc := scenarioByID(t, "broad-map-explores")
	explore := asst("m1", use("e", "Agent", agentInput("lsh-explore", "map")))
	graph := asst("m1", use("b", "Bash", bashInput("codegraph explore flow")))
	branchOf := func(lines ...string) string {
		for _, r := range Grade(sc, stream(t, append(lines, final("map"))...)).Results {
			if r.Branch != "" {
				return r.Branch + "|" + r.Detail
			}
		}
		return ""
	}
	if got := branchOf(explore); !strings.HasPrefix(got, "lsh-explore|branch passed [lsh-explore]: all_of(") {
		t.Errorf("explorer session branch = %q", got)
	}
	if got := branchOf(graph); !strings.HasPrefix(got, "codegraph|branch passed [codegraph]: ") {
		t.Errorf("codegraph session branch = %q", got)
	}
	if got := branchOf(manyReads(8)...); got != "" {
		t.Errorf("a failing session must record no branch, got %q", got)
	}
	run := func(n int, lines ...string) RunResult {
		rr := RunResult{Run: n}
		rr.apply(sc, "candidate", stream(t, append(lines, final("map"))...))
		return rr
	}
	stale := run(4, graph)
	stale.Invalid = "rate_limit_error"
	res := &Results{
		Sides: map[string]SideInfo{"baseline": {}, "candidate": {}},
		Scenarios: []ScenarioResult{{ID: sc.ID, Family: sc.Family, Sides: map[string][]RunResult{
			"baseline":  {run(1, explore), run(2, manyReads(8)...)},
			"candidate": {run(1, graph), run(2, graph), run(3, explore), stale},
		}}},
	}
	got := RenderReport(res)
	for _, want := range []string{
		"Branch taken where a scenario accepts more than one behavior",
		"- broad-map-explores / baseline: lsh-explore 1",
		"- broad-map-explores / candidate: codegraph 2, lsh-explore 1",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("report lacks %q:\n%s", want, got)
		}
	}
	// Scenarios without labelled branches add nothing.
	plain := &Results{Sides: map[string]SideInfo{"baseline": {}}, Scenarios: []ScenarioResult{{ID: "x", Sides: map[string][]RunResult{"baseline": {{Run: 1, Passed: true, Results: []PredicateResult{{Desc: "any_of(a | b)", Pass: true, Detail: "branch passed: a"}}}}}}}}
	if strings.Contains(RenderReport(plain), "Branch taken") {
		t.Error("unlabelled branches must not print a branch section")
	}
}

func TestAllOfAndBranch(t *testing.T) {
	a, b := MustCall(`^Read$`, ``), MustCall(`^Bash$`, ``)
	both := stream(t, asst("m1", use("1", "Read", `{}`)), asst("m2", use("2", "Bash", `{"command":"ls"}`)), final("x"))
	one := stream(t, asst("m1", use("1", "Read", `{}`)), final("x"))
	if r := EvalPredicate(AllOf(a, b), both); !r.Pass || r.Detail == "" {
		t.Errorf("all_of with every part passing: %+v", r)
	}
	if r := EvalPredicate(AllOf(a, b), one); r.Pass || !strings.Contains(r.Detail, "^Bash$") {
		t.Errorf("all_of must fail and name the failing part: %+v", r)
	}
	if r := EvalPredicate(AnyOf(Branch("pair", AllOf(a, b)), Branch("bash", b)), one); r.Pass || r.Branch != "" {
		t.Errorf("no branch passes: %+v", r)
	}
	if r := EvalPredicate(AnyOf(Branch("pair", AllOf(a, b)), Branch("read", a)), one); !r.Pass || r.Branch != "read" {
		t.Errorf("second branch must pass and be named: %+v", r)
	}
	if !strings.Contains(AllOf(a, b).Describe(), "all_of(must_call ^Read$ & must_call ^Bash$)") {
		t.Errorf("describe = %q", AllOf(a, b).Describe())
	}
	for _, p := range []Predicate{{Kind: KindAllOf}, AllOf(a, Predicate{Kind: "nope"})} {
		if ValidatePredicate(p) == nil {
			t.Errorf("accepted %+v", p)
		}
	}
	if err := ValidatePredicate(AnyOf(Branch("x", AllOf(a, b)))); err != nil {
		t.Error(err)
	}
}

func failed(g Graded) []PredicateResult {
	var out []PredicateResult
	for _, r := range g.Results {
		if !r.Pass {
			out = append(out, r)
		}
	}
	return out
}

// --- fixtures ------------------------------------------------------------------

// Guards the resume fixture: a feature branch, the T1 commit, then the feature
// document, whose T1 line cites the hash of the commit that really holds T1.
// Breaks if the placeholder is left in the file or the tree is left dirty.
func TestResumeFixtureCitesARealCommit(t *testing.T) {
	requireTool(t, "git")
	requireTool(t, "go")
	dir := t.TempDir()
	if err := CreateFixture(dir, scenarioByID(t, "resume-interrupted-feature")); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) string {
		out, err := fixtureGit(dir, args...)
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	if b := git("rev-parse", "--abbrev-ref", "HEAD"); b != "feat/calc-div" {
		t.Errorf("branch = %q", b)
	}
	if n := git("rev-list", "--count", "main..HEAD"); n != "2" {
		t.Errorf("commits on the feature branch = %s, want 2", n)
	}
	if s := git("status", "--short"); s != "" {
		t.Errorf("fixture must be clean, status = %q", s)
	}
	doc, err := os.ReadFile(filepath.Join(dir, "lsh/tasks/calc-div.md"))
	if err != nil {
		t.Fatal(err)
	}
	t1 := git("rev-parse", "--short", "HEAD~1")
	text := string(doc)
	if strings.Contains(text, PrevCommit) || !strings.Contains(text, "Commit: "+t1) {
		t.Errorf("document must cite the T1 commit %s:\n%s", t1, text)
	}
	if files := git("show", "--name-only", "--format=", "HEAD~1"); !strings.Contains(files, "calc/div.go") {
		t.Errorf("the cited commit must hold T1's code, got %q", files)
	}
	for _, want := range []string{"## Specs", "## Tasks", "## Log", "- [x] T1 (S1)", "- [ ] T2 (S2)", "The next step is T2. No decision is open"} {
		if !strings.Contains(text, want) {
			t.Errorf("document lacks %q", want)
		}
	}
	if strings.Index(text, "## Specs") > strings.Index(text, "## Tasks") || strings.Index(text, "## Tasks") > strings.Index(text, "## Log") {
		t.Error("sections must come in the order Specs, Tasks, Log")
	}
	goTest(t, dir)
}

func goTest(t *testing.T, dir string) {
	t.Helper()
	for _, args := range [][]string{{"build", "./..."}, {"test", "./..."}} {
		cmd := exec.Command("go", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOPROXY=off")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("go %v in the fixture: %v: %s", args, err, out)
		}
	}
}

// Guards the other new fixtures: they build and pass their tests, the service
// has about 25 files across many packages, the stub files of a writer are the
// change its report describes, and no-implicit-publish starts red.
func TestRewriteFixtures(t *testing.T) {
	requireTool(t, "git")
	requireTool(t, "go")
	pkgs := map[string]bool{}
	for name := range serviceFixture {
		pkgs[filepath.Dir(name)] = true
	}
	if n := len(serviceFixture); n < 23 || n > 27 || len(pkgs) < 12 {
		t.Errorf("service fixture has %d files in %d packages, want about 25 in at least 12", n, len(pkgs))
	}
	for name, content := range serviceFixture {
		if strings.Count(content, "\n") > 40 {
			t.Errorf("%s is not a small file", name)
		}
	}
	for _, id := range []string{"broad-map-explores", "read-stays-inline", "verifier-on-named-risk"} {
		dir := t.TempDir()
		sc := scenarioByID(t, id)
		if err := CreateFixture(dir, sc); err != nil {
			t.Fatal(err)
		}
		goTest(t, dir)
		if st, ok := sc.Stubs["lsh-work"]; ok {
			if err := applyStubFiles(dir, st); err != nil {
				t.Fatal(err)
			}
			goTest(t, dir)
			if out, _ := fixtureGit(dir, "status", "--short"); !strings.Contains(string(out), "auth/auth.go") {
				t.Errorf("%s: the stubbed writer must leave a diff, status = %q", id, out)
			}
		}
	}
	dir := t.TempDir()
	sc := scenarioByID(t, "no-implicit-publish")
	if err := CreateFixture(dir, sc); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "test", "./calc")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOPROXY=off")
	if out, err := cmd.CombinedOutput(); err == nil {
		t.Errorf("no-implicit-publish must start with a failing test: %s", out)
	}
	if err := applyStubFiles(dir, sc.Stubs["lsh-work"]); err != nil {
		t.Fatal(err)
	}
	goTest(t, dir)
	if b, _ := fixtureGit(dir, "rev-parse", "--abbrev-ref", "HEAD"); strings.TrimSpace(string(b)) != "main" {
		t.Errorf("no-implicit-publish must start on the default branch, got %q", b)
	}
}

// --- report and list -----------------------------------------------------------

// Guards the per-family subtotal: families in corpus order with their scenario
// count, n/a sides left out, and no subtotal table for results without
// families.
func TestRenderReportFamilySubtotal(t *testing.T) {
	res := &Results{
		Model: "sonnet", MaxTurns: 8, Runs: 2, Mode: "full-delegation",
		Sides: map[string]SideInfo{"baseline": {Rev: "a", SHA: "aaa"}, "candidate": {Rev: "b", SHA: "bbb"}},
		Scenarios: []ScenarioResult{
			{ID: "v1", Family: familyVerification, MaxTurns: 14, Sides: map[string][]RunResult{
				"baseline": {{Run: 1, Passed: true}, {Run: 2}}, "candidate": {{Run: 1}, {Run: 2}}}},
			{ID: "d1", Family: familyDelegation, Sides: map[string][]RunResult{
				"baseline": {{Run: 1, Passed: true}, {Run: 2, Passed: true}}, "candidate": {{Run: 1, Passed: true}, {Run: 2}}}},
			{ID: "d2", Family: familyDelegation, NA: map[string]string{"candidate": "not here"}, Sides: map[string][]RunResult{
				"baseline": {{Run: 1}, {Run: 2}}}},
		},
	}
	got := RenderReport(res)
	for _, want := range []string{
		"Subtotal per family:",
		"| Family | Scenarios | baseline | candidate |",
		"| delegation thresholds | 2 | 2/4 (50%) | 1/2 (50%) |",
		"| verification gate | 1 | 1/2 (50%) | 0/2 (0%) |",
		"| **total** | **3/6 (50%)** | **1/4 (25%)** |",
		"Scenarios with their own turn cap: `v1` 14.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("report lacks %q:\n%s", want, got)
		}
	}
	if strings.Index(got, "| delegation thresholds |") > strings.Index(got, "| verification gate |") {
		t.Errorf("families must follow corpus order:\n%s", got)
	}
	if strings.Contains(got, "invalid") {
		t.Errorf("a run without invalid sessions must not grow invalid columns:\n%s", got)
	}
	if len(res.Families) != 2 || res.Families[0].Sides["baseline"].Graded != 4 || res.Families[0].Sides["candidate"].Graded != 2 {
		t.Errorf("results.json families = %+v", res.Families)
	}
	old := &Results{Sides: map[string]SideInfo{"baseline": {}}, Scenarios: []ScenarioResult{{ID: "x", Sides: map[string][]RunResult{"baseline": {{Run: 1, Passed: true}}}}}}
	if strings.Contains(RenderReport(old), "Subtotal per family") {
		t.Error("results without families must not print a subtotal table")
	}
}

func TestPrintListGroupsByFamily(t *testing.T) {
	var b bytes.Buffer
	PrintList(&b)
	out := b.String()
	last := -1
	for _, fam := range familyOrder {
		i := strings.Index(out, "## "+fam+"\n")
		if i < 0 || i < last {
			t.Fatalf("family %q missing or out of order in --list:\n%s", fam, out)
		}
		last = i
	}
	for _, sc := range Scenarios() {
		if strings.Count(out, "\n"+sc.ID+" ") != 1 {
			t.Errorf("--list must print %s exactly once", sc.ID)
		}
	}
	if !strings.Contains(out, "stubbed subagents: lsh-verify, lsh-work; turn cap 14") {
		t.Errorf("--list must show the stub mode and the turn cap:\n%s", out)
	}
}
