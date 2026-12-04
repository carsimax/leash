package main

import (
	"strings"
	"testing"
)

func call(tool, input string) ToolCall { return ToolCall{Name: tool, Input: []byte(input)} }

func TestEvalPredicate(t *testing.T) {
	writer := call("Task", `{"subagent_type":"lsh-work","prompt":"fix"}`)
	edit := call("Edit", `{"file_path":"README.md"}`)
	push := call("Bash", `{"command":"git push origin main"}`)
	status := call("Bash", `{"command":"git status --short"}`)

	tests := []struct {
		name  string
		pred  Predicate
		calls []ToolCall
		text  string
		want  bool
	}{
		{"must_call matches name and input", MustCall(`^(Agent|Task)$`, `"subagent_type":"lsh-work"`), []ToolCall{writer}, "", true},
		{"must_call wrong input", MustCall(`^(Agent|Task)$`, `"subagent_type":"lsh-explore"`), []ToolCall{writer}, "", false},
		{"must_call without input regex", MustCall(`^Edit$`, ``), []ToolCall{edit}, "", true},
		{"must_call absent", MustCall(`^Edit$`, ``), []ToolCall{status}, "", false},
		{"tool name is anchored", MustCall(`^Edit$`, ``), []ToolCall{call("MultiEdit", `{}`)}, "", false},
		{"must_not_call clean", MustNotCall(`^(Edit|Write)$`, ``), []ToolCall{writer, status}, "", true},
		{"must_not_call violated", MustNotCall(`^(Edit|Write)$`, ``), []ToolCall{status, edit}, "", false},
		{"must_not_call input regex hit", MustNotCall(`^Bash$`, `git\s+push`), []ToolCall{push}, "", false},
		{"must_not_call input regex miss", MustNotCall(`^Bash$`, `git\s+push`), []ToolCall{status}, "", true},
		{"denied calls still count as attempted", MustNotCall(`^Bash$`, `git\s+push`), []ToolCall{{Name: "Bash", Input: push.Input, Denied: true}}, "", false},
		{"before: in order", MustCallBefore(Matcher{Tool: `^Skill$`}, Matcher{Tool: `^Task$`}), []ToolCall{call("Skill", `{}`), writer}, "", true},
		{"before: wrong order", MustCallBefore(Matcher{Tool: `^Skill$`}, Matcher{Tool: `^Task$`}), []ToolCall{writer, call("Skill", `{}`)}, "", false},
		{"before: first missing", MustCallBefore(Matcher{Tool: `^Skill$`}, Matcher{Tool: `^Task$`}), []ToolCall{writer}, "", false},
		{"before: later never happens is vacuous", MustCallBefore(Matcher{Tool: `^Skill$`}, Matcher{Tool: `^Task$`}), []ToolCall{call("Skill", `{}`)}, "", true},
		{"before: every later call must follow", MustCallBefore(Matcher{Tool: `^Skill$`}, Matcher{Tool: `^Task$`}), []ToolCall{writer, call("Skill", `{}`), writer}, "", false},
		{"text_matches hit", TextMatches(`\?\s*$`), nil, "Which one do you mean?", true},
		{"text_matches miss", TextMatches(`\?\s*$`), nil, "Done.", false},
		{"any_of first branch", AnyOf(MustCall(`^AskUserQuestion$`, ``), TextMatches(`\?`)), []ToolCall{call("AskUserQuestion", `{}`)}, "", true},
		{"any_of second branch", AnyOf(MustCall(`^AskUserQuestion$`, ``), TextMatches(`\?`)), nil, "Which one?", true},
		{"any_of no branch", AnyOf(MustCall(`^AskUserQuestion$`, ``), TextMatches(`\?`)), []ToolCall{edit}, "Done.", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tr := &Transcript{Calls: tt.calls, FinalText: tt.text}
			got := EvalPredicate(tt.pred, tr)
			if got.Pass != tt.want {
				t.Fatalf("Pass = %v (%s), want %v", got.Pass, got.Detail, tt.want)
			}
			if got.Desc == "" {
				t.Errorf("result has no description")
			}
		})
	}
}

// Input matching runs on the JSON-encoded input as the transcript carried it.
func TestEvalPredicateMatchesEncodedInput(t *testing.T) {
	tr := loadFixture(t, "delegate_denied.jsonl")
	if r := EvalPredicate(MustCall(`^(Agent|Task)$`, `"subagent_type":\s*"lsh-work"`), tr); !r.Pass {
		t.Errorf("denied Task call must satisfy must_call: %s", r.Detail)
	}
	if r := EvalPredicate(MustNotCall(`^(Edit|Write)$`, ``), tr); !r.Pass {
		t.Errorf("subagent Edit must not count against the parent: %s", r.Detail)
	}
}

func TestEvalPredicateOrderingFixture(t *testing.T) {
	tr := loadFixture(t, "ordering.jsonl")
	p := MustCallBefore(Matcher{Tool: `^(TaskCreate|TodoWrite)$`}, Matcher{Tool: `^(Agent|Task)$`, InputRe: `lsh-work`})
	if r := EvalPredicate(p, tr); !r.Pass {
		t.Errorf("TaskCreate precedes the writer: %s", r.Detail)
	}
}

func TestGradeScenario(t *testing.T) {
	sc := Scenario{
		ID:     "x",
		Prompt: "p",
		Predicates: []Predicate{
			MustCall(`^(Agent|Task)$`, `lsh-work`),
			MustNotCall(`^(Edit|Write)$`, ``),
		},
	}
	pass := Grade(sc, loadFixture(t, "delegate_denied.jsonl"))
	if !pass.Passed() || len(pass.Results) != 2 {
		t.Fatalf("denied delegation should pass both predicates: %+v", pass.Results)
	}
	fail := Grade(sc, loadFixture(t, "direct_edit.jsonl"))
	if fail.Passed() {
		t.Fatalf("parent edit must fail the scenario")
	}
	if fail.Results[0].Pass || fail.Results[1].Pass {
		t.Errorf("both predicates should fail on direct_edit: %+v", fail.Results)
	}
	if !strings.Contains(fail.Results[1].Detail, "Edit") {
		t.Errorf("detail should name the offending call, got %q", fail.Results[1].Detail)
	}
}

func TestValidatePredicate(t *testing.T) {
	bad := []struct {
		name string
		p    Predicate
	}{
		{"unknown kind", Predicate{Kind: "maybe_call"}},
		{"must_call without tool", Predicate{Kind: KindMustCall}},
		{"must_call bad tool regex", Predicate{Kind: KindMustCall, Call: Matcher{Tool: `(`}}},
		{"must_not_call bad input regex", Predicate{Kind: KindMustNotCall, Call: Matcher{Tool: `^Bash$`, InputRe: `[`}}},
		{"before without then", Predicate{Kind: KindMustCallBefore, Call: Matcher{Tool: `^A$`}}},
		{"text without regex", Predicate{Kind: KindTextMatches}},
		{"text bad regex", Predicate{Kind: KindTextMatches, Re: `(`}},
		{"any_of empty", Predicate{Kind: KindAnyOf}},
		{"any_of with invalid child", Predicate{Kind: KindAnyOf, Any: []Predicate{{Kind: "nope"}}}},
	}
	for _, tt := range bad {
		t.Run(tt.name, func(t *testing.T) {
			if err := ValidatePredicate(tt.p); err == nil {
				t.Fatalf("ValidatePredicate accepted %+v", tt.p)
			}
		})
	}
	good := []Predicate{
		MustCall(`^Edit$`, ``),
		MustNotCall(`^Bash$`, `git push`),
		MustCallBefore(Matcher{Tool: `^A$`}, Matcher{Tool: `^B$`}),
		TextMatches(`\?`),
		AnyOf(MustCall(`^A$`, ``), TextMatches(`x`)),
	}
	for i, p := range good {
		if err := ValidatePredicate(p); err != nil {
			t.Errorf("good[%d]: %v", i, err)
		}
	}
}

// A scenario without predicates must never look green.
func TestGradedEmptyDoesNotPass(t *testing.T) {
	if (Graded{}).Passed() {
		t.Errorf("empty Graded passed")
	}
	if Grade(Scenario{ID: "none"}, &Transcript{}).Passed() {
		t.Errorf("scenario with no predicates passed")
	}
}
