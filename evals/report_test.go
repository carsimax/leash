package main

import (
	"strings"
	"testing"
)

func TestRenderReportPassRates(t *testing.T) {
	res := &Results{
		Model: "sonnet", MaxTurns: 8, Runs: 3, Mode: "full-delegation",
		Sides: map[string]SideInfo{
			"candidate": {Rev: "lsh-v1.0", SHA: "bbb"},
			"baseline":  {Rev: "629c37ecf", SHA: "aaa"},
		},
		Scenarios: []ScenarioResult{
			{ID: "one", Sides: map[string][]RunResult{
				"baseline":  {{Run: 1, Passed: true}, {Run: 2, Passed: true}, {Run: 3}},
				"candidate": {{Run: 1, Passed: true}, {Run: 2, Passed: true}, {Run: 3, Passed: true}},
			}},
			{ID: "two", Sides: map[string][]RunResult{
				"baseline":  {{Run: 1}, {Run: 2}, {Run: 3, Error: "timeout after 10m0s"}},
				"candidate": {{Run: 1, Passed: true}, {Run: 2}, {Run: 3}},
			}},
		},
	}
	got := RenderReport(res)
	for _, want := range []string{
		"| Scenario | baseline | candidate |",
		"| one | 2/3 (67%) | 3/3 (100%) |",
		"| two | 0/3 (0%) | 1/3 (33%) |",
		"| **total** | **2/6 (33%)** | **4/6 (67%)** |",
		"- two / baseline / run 3: timeout after 10m0s",
		"- baseline: `629c37ecf` (aaa)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("report lacks %q:\n%s", want, got)
		}
	}
	if strings.Index(got, "| baseline") > strings.Index(got, "candidate |") {
		t.Errorf("baseline column must come before candidate:\n%s", got)
	}
}

func TestRenderReportSingleSide(t *testing.T) {
	res := &Results{
		Sides:     map[string]SideInfo{"candidate": {Rev: "lsh-v1.0", SHA: "bbb"}},
		Scenarios: []ScenarioResult{{ID: "one", Sides: map[string][]RunResult{"candidate": {{Run: 1, Passed: true}}}}},
	}
	got := RenderReport(res)
	if !strings.Contains(got, "| Scenario | candidate |") || strings.Contains(got, "baseline |") {
		t.Errorf("single-side report wrong:\n%s", got)
	}
	if !strings.Contains(got, "| one | 1/1 (100%) |") {
		t.Errorf("missing row:\n%s", got)
	}
}
