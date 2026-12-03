package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func parseFile(t *testing.T, path string) Metrics {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	m, err := ParseTranscript(f)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestParseRecordedTinyTranscript(t *testing.T) {
	m := parseFile(t, "testdata/tiny.jsonl")
	if m.FinalText != "Hi! What are we working on today?" {
		t.Errorf("FinalText = %q", m.FinalText)
	}
	if m.NumTurns != 1 || m.DurationMS != 1530 {
		t.Errorf("turns=%d duration=%d", m.NumTurns, m.DurationMS)
	}
	if m.CostUSD != 0.507808 {
		t.Errorf("cost = %v", m.CostUSD)
	}
	want := Usage{Input: 2, Output: 62, CacheRead: 0, CacheCreation: 63320}
	if m.Usage != want {
		t.Errorf("usage = %+v, want %+v", m.Usage, want)
	}
	if m.Usage.Total() != 63384 {
		t.Errorf("total = %d", m.Usage.Total())
	}
	if len(m.ParentTools) != 0 || m.ParentEdits != 0 || len(m.Launches) != 0 || m.IsError {
		t.Errorf("unexpected activity: %+v", m)
	}
}

func TestParseDelegationTranscript(t *testing.T) {
	m := parseFile(t, "testdata/delegate.jsonl")
	if m.ParentTools["Read"] != 1 || m.ParentTools["Agent"] != 1 || m.ParentTools["Task"] != 1 {
		t.Errorf("ParentTools = %v", m.ParentTools)
	}
	// Edit (t4, counted once despite duplicate event) + MultiEdit.
	if m.ParentEdits != 2 {
		t.Errorf("ParentEdits = %d, want 2", m.ParentEdits)
	}
	if m.Launches["lsh-work"] != 1 || m.Launches["lsh-explore"] != 1 {
		t.Errorf("Launches = %v", m.Launches)
	}
	if m.SubagentTools["Edit"] != 1 || m.SubagentTools["Bash"] != 1 || m.SubagentEdits != 1 {
		t.Errorf("subagent activity = %v edits=%d", m.SubagentTools, m.SubagentEdits)
	}
	if !m.AskUserQuestion {
		t.Error("AskUserQuestion not detected")
	}
	if !m.FinalAsksQuestion() {
		t.Error("final text question not detected")
	}
	if m.Usage.Total() != 7210 || m.CostUSD != 1.25 || m.NumTurns != 4 {
		t.Errorf("metrics = %+v", m)
	}
}

func TestParseRejectsMalformedJSON(t *testing.T) {
	if _, err := ParseTranscript(strings.NewReader("{not json")); err == nil {
		t.Error("want error")
	}
}

func TestFinalAsksQuestion(t *testing.T) {
	cases := []struct {
		name string
		text string
		want bool
	}{
		{"ambiguous-1 ending with mid-line question and closing paren", "Propongo un cache simple.\n\n¿Vamos con eso? Si no, decime qué duración o qué comportamiento querés (por ejemplo TTL por entrada, o barrido en segundo plano para liberar memoria de claves que nunca se vuelven a leer).", true},
		{"plain final question line", "Hecho.\n\nCual prefieres?", true},
		{"statement only", "Hecho. Los tests pasan.", false},
		{"question only inside backticks", "Usa `a ? b : c` para eso.", false},
		{"question only in URL query", "Mira https://example.com/search?q=go y listo.", false},
		{"question in earlier paragraph then final statement", "Cual prefieres?\n\nHecho. Los tests pasan.", false},
		{"question only inside fenced block", "Ejemplo:\n\n```\nx := a ?\n```\n\nListo.", false},
		{"question followed by closing quote", "Dijo: \"¿Seguimos?\"", true},
		{"question mid-paragraph", "Que es esto? Lo explico: es una suma.", true},
		{"empty", "", false},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if got := (Metrics{FinalText: tt.text}).FinalAsksQuestion(); got != tt.want {
				t.Errorf("%q: got %v want %v", tt.text, got, tt.want)
			}
		})
	}
}

func boolp(b bool) *bool { return &b }

func TestEvaluate(t *testing.T) {
	task := Task{Check: "go test ./...", Expect: Expect{ParentEdits: 0, Writer: true, Explorer: boolp(false), AsksQuestion: false, CheckPasses: true}}
	good := RunResult{Metrics: Metrics{HasResult: true, Launches: map[string]int{"lsh-work": 1}}, CheckRan: true, CheckExit: 0}
	for _, e := range Evaluate(task, good) {
		if !e.Pass {
			t.Errorf("expected pass: %+v", e)
		}
	}
	if n := len(Evaluate(task, good)); n != 6 {
		t.Errorf("got %d expectations, want 6", n)
	}

	bad := RunResult{TimedOut: true, Metrics: Metrics{HasResult: true, ParentEdits: 2, Launches: map[string]int{"lsh-explore": 1}, AskUserQuestion: true}, CheckRan: true, CheckExit: 1}
	failed := map[string]bool{}
	for _, e := range Evaluate(task, bad) {
		if !e.Pass {
			failed[e.Name] = true
		}
	}
	for _, name := range []string{"completed", "parent_edits", "writer", "explorer", "asks_question", "check_passes"} {
		if !failed[name] {
			t.Errorf("%s should fail", name)
		}
	}
}

func TestEvaluateOptionalAndSkipped(t *testing.T) {
	task := Task{Expect: Expect{ParentEdits: 0, AsksQuestion: true}}
	res := Evaluate(task, RunResult{Metrics: Metrics{HasResult: true, FinalText: "A o B?"}})
	if len(res) != 4 {
		t.Fatalf("got %d expectations (%+v); explorer unset and empty check must be skipped", len(res), res)
	}
	for _, e := range res {
		if !e.Pass {
			t.Errorf("expected pass: %+v", e)
		}
	}
}

func TestEvaluateParentEditsIsCeiling(t *testing.T) {
	task := Task{Expect: Expect{ParentEdits: 1}}
	if r := Evaluate(task, RunResult{Metrics: Metrics{ParentEdits: 1}}); !r[1].Pass {
		t.Error("1 edit within ceiling 1 must pass")
	}
	if r := Evaluate(task, RunResult{Metrics: Metrics{ParentEdits: 2}}); r[1].Pass {
		t.Error("2 edits above ceiling 1 must fail")
	}
}

func TestAsksQuestionCountsOnlyWithoutEdits(t *testing.T) {
	asked := func(r RunResult) bool {
		for _, e := range Evaluate(Task{}, r) {
			if e.Name == "asks_question" {
				return e.Got == "yes"
			}
		}
		t.Fatal("no asks_question expectation")
		return false
	}
	cases := []struct {
		name string
		m    Metrics
		want bool
	}{
		{"trailing offer after parent edits", Metrics{ParentEdits: 1, FinalText: "Hecho.\n\nQuieres que revise el caso vacio?"}, false},
		{"trailing offer after subagent edits", Metrics{SubagentEdits: 2, FinalText: "Hecho. Quieres algo mas?"}, false},
		{"question without any edit", Metrics{FinalText: "Hay dos opciones.\n\nCual prefieres?"}, true},
		{"no edits and no question", Metrics{FinalText: "Es una suma."}, false},
		{"question mid-text is not the final line", Metrics{FinalText: "Cual prefieres?\n\nSigo esperando."}, false},
		{"AskUserQuestion attempted counts even after edits", Metrics{ParentEdits: 1, AskUserQuestion: true, FinalText: "Hecho."}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.m.HasResult = true
			if got := asked(RunResult{Metrics: c.m}); got != c.want {
				t.Errorf("asks_question = %v, want %v", got, c.want)
			}
		})
	}
}

func TestAsksQuestionUsesWorkdirChanges(t *testing.T) {
	asked := func(r RunResult) bool {
		for _, e := range Evaluate(Task{}, r) {
			if e.Name == "asks_question" {
				return e.Got == "yes"
			}
		}
		t.Fatal("no asks_question expectation")
		return false
	}
	offer := Metrics{HasResult: true, FinalText: "Hecho.\n\nQuieres que haga el commit?"}
	cases := []struct {
		name string
		r    RunResult
		want bool
	}{
		{"hidden subagent edits visible in workdir", RunResult{Metrics: offer, WorkdirChangedFiles: &WorkdirChanges{Count: 2, Files: []string{"a.go", "b.go"}}}, false},
		{"workdir unchanged and no transcript edits", RunResult{Metrics: offer, WorkdirChangedFiles: &WorkdirChanges{}}, true},
		{"old result without the field falls back to transcript", RunResult{Metrics: offer}, true},
		{"old result with transcript edits", RunResult{Metrics: Metrics{HasResult: true, SubagentEdits: 1, FinalText: offer.FinalText}}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := asked(c.r); got != c.want {
				t.Errorf("asks_question = %v, want %v", got, c.want)
			}
		})
	}
}

func TestRunResultLoadsWithoutWorkdirField(t *testing.T) {
	var r RunResult
	if err := json.Unmarshal([]byte(`{"task":"x","metrics":{"final_text":"hi"}}`), &r); err != nil {
		t.Fatal(err)
	}
	if r.WorkdirChangedFiles != nil {
		t.Errorf("missing field must stay unknown (nil), got %+v", r.WorkdirChangedFiles)
	}
}

func TestWorkdirChangesReadsGit(t *testing.T) {
	dir, err := PrepareWorkDir(filepath.Join("tasks", "small-bugfix", "fixture"))
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	if err := os.MkdirAll(filepath.Join(dir, ".atl"), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, ".atl", "x"), []byte("x"), 0o644)
	if c, err := WorkdirChangesOf(dir); err != nil || c.Count != 0 {
		t.Fatalf("clean tree (.atl ignored): %+v, %v", c, err)
	}
	os.WriteFile(filepath.Join(dir, "new.txt"), []byte("n"), 0o644)
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".go") {
			os.WriteFile(filepath.Join(dir, e.Name()), []byte("package fixture // edited\n"), 0o644)
			break
		}
	}
	c, err := WorkdirChangesOf(dir)
	if err != nil || c.Count != 2 || len(c.Files) != 2 || c.DiffStat == "" {
		t.Fatalf("dirty tree: %+v, %v", c, err)
	}
}
