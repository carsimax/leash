package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeRun(t *testing.T, dir, name string, r RunResult) {
	t.Helper()
	data, _ := json.Marshal(r)
	if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func run(task string, cost float64, tokens int, pass ...bool) RunResult {
	r := RunResult{Task: task, Metrics: Metrics{CostUSD: cost, NumTurns: 4, DurationMS: 2000, Usage: Usage{Output: tokens}}}
	for _, p := range pass {
		name := "writer"
		if !p {
			name = "parent_edits"
		}
		r.Expectations = append(r.Expectations, ExpectResult{Name: name, Pass: p})
	}
	return r
}

func TestAggregate(t *testing.T) {
	stats := Aggregate([]RunResult{
		run("a", 1.0, 100, true, true),
		run("a", 3.0, 300, true, false),
		run("b", 2.0, 50, true),
	})
	if len(stats) != 2 || stats[0].Task != "a" {
		t.Fatalf("stats = %+v", stats)
	}
	a := stats[0]
	if a.Runs != 2 || a.Passed != 3 || a.Total != 4 || a.CostUSD != 2.0 || a.Tokens != 200 || a.Failed["parent_edits"] != 1 {
		t.Errorf("a = %+v", a)
	}
	if got := a.PassRate(); got != 0.75 {
		t.Errorf("pass rate = %v", got)
	}
}

func TestReportCommand(t *testing.T) {
	base, cand := t.TempDir(), t.TempDir()
	writeRun(t, base, "a-1.json", run("a", 2.0, 200, true, false))
	writeRun(t, base, "meta.json", RunResult{}) // not a run result: ignored
	writeRun(t, cand, "a-1.json", run("a", 1.0, 100, true, true))

	var out, errb bytes.Buffer
	if code := realMain([]string{"report", base}, &out, &errb); code != 0 {
		t.Fatalf("code %d: %s", code, errb.String())
	}
	for _, want := range []string{"TASK", "a", "50% (1/2)", "parent_edits(x1)", "TOTAL", "2.000"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("report lacks %q:\n%s", want, out.String())
		}
	}

	out.Reset()
	if code := realMain([]string{"report", base, cand}, &out, &errb); code != 0 {
		t.Fatalf("code %d: %s", code, errb.String())
	}
	for _, want := range []string{"50% -> 100%", "2.000 -> 1.000 (-1.000)", "200 -> 100 (-100)"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("diff lacks %q:\n%s", want, out.String())
		}
	}
}

func TestReportErrors(t *testing.T) {
	var out, errb bytes.Buffer
	if code := realMain([]string{"report", t.TempDir()}, &out, &errb); code != 1 {
		t.Errorf("empty dir: code %d", code)
	}
	if code := realMain([]string{"report"}, &out, &errb); code != 2 {
		t.Errorf("no args: code %d", code)
	}
	if code := realMain([]string{"bogus"}, &out, &errb); code != 2 {
		t.Errorf("unknown: code %d", code)
	}
}

func TestPrepareWorkDirCopiesFixtureAndCommits(t *testing.T) {
	dir, err := PrepareWorkDir("tasks/small-bugfix/fixture")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	if _, err := os.Stat(filepath.Join(dir, "window.go")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		t.Fatal(err)
	}
}

func TestReportShowsVariant(t *testing.T) {
	base, cand := t.TempDir(), t.TempDir()
	a := run("a", 2.0, 200, true)
	writeRun(t, base, "a-1.json", a)
	b := run("a", 1.0, 100, true)
	b.Variant = Variant{OmitClaudeMd: true, ExtraRules: []string{"variants/forward-conventions.md"}}
	writeRun(t, cand, "a-1.json", b)

	var out, errb bytes.Buffer
	if code := realMain([]string{"report", cand}, &out, &errb); code != 0 {
		t.Fatalf("code %d: %s", code, errb.String())
	}
	if !strings.Contains(out.String(), "variant: --omit-claude-md --extra-rule variants/forward-conventions.md") {
		t.Errorf("single report lacks variant:\n%s", out.String())
	}
	out.Reset()
	if code := realMain([]string{"report", base, cand}, &out, &errb); code != 0 {
		t.Fatalf("code %d: %s", code, errb.String())
	}
	for _, want := range []string{"base variant: default (no variant flags)", "cand variant: --omit-claude-md"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("diff report lacks %q:\n%s", want, out.String())
		}
	}
}
