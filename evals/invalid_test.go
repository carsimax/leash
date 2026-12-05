package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const limitText = "You've hit your 5-hour limit · resets 3pm (Europe/Madrid)"

// Guards the invalid-session rule on the transcript observed when the account
// hit its usage limit: is_error with an api_error_type (or terminal_reason
// api_error) is invalid; a missing credential, a turn cap and an ordinary
// failed session are not.
func TestInvalidSessionRule(t *testing.T) {
	tr := loadFixture(t, "usage_limit.jsonl")
	kind, bad := tr.InvalidSession()
	if !bad || kind != "rate_limit_error" || !tr.UsageLimit() {
		t.Fatalf("usage limit: kind=%q invalid=%v usageLimit=%v", kind, bad, tr.UsageLimit())
	}
	if tr.APIErrorStatus != 429 || tr.APIError != "usage_limit_reached" || tr.TerminalReason != "api_error" || tr.FinalText != limitText {
		t.Errorf("fields not parsed: %+v", tr)
	}
	if tr.AuthError() {
		t.Error("a usage limit is not an authentication failure")
	}
	tests := []struct {
		name string
		tr   Transcript
		kind string
		bad  bool
		stop bool
	}{
		{"type only", Transcript{IsError: true, APIErrorType: "overloaded_error"}, "overloaded_error", true, false},
		{"terminal reason only", Transcript{IsError: true, TerminalReason: "api_error"}, "api_error", true, false},
		{"terminal reason with a code", Transcript{IsError: true, TerminalReason: "api_error", APIError: "server_error"}, "server_error", true, false},
		{"rate limit without the usage code", Transcript{IsError: true, APIErrorType: "rate_limit_error", APIError: "rate_limited"}, "rate_limit_error", true, false},
		{"usage limit code", Transcript{IsError: true, APIErrorType: "rate_limit_error", APIError: "usage_limit_reached"}, "rate_limit_error", true, true},
		{"type without is_error", Transcript{APIErrorType: "rate_limit_error"}, "", false, false},
		{"missing credential stays an auth error", Transcript{IsError: true, APIError: "no_credential"}, "", false, false},
		{"turn cap", Transcript{Subtype: "error_max_turns"}, "", false, false},
		{"other terminal reason", Transcript{IsError: true, TerminalReason: "max_turns"}, "", false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			kind, bad := tt.tr.InvalidSession()
			if kind != tt.kind || bad != tt.bad || tt.tr.UsageLimit() != tt.stop {
				t.Errorf("kind=%q invalid=%v usageLimit=%v, want %q %v %v", kind, bad, tt.tr.UsageLimit(), tt.kind, tt.bad, tt.stop)
			}
		})
	}
}

// The bug this guards: a session the API ended used to FAIL scenarios with a
// positive predicate and PASS read-only ones whose predicates are all
// must_not_call. Both must be invalid, with no verdict at all.
func TestInvalidSessionIsNeitherPassNorFail(t *testing.T) {
	tr := loadFixture(t, "usage_limit.jsonl")
	for _, id := range []string{"small-fix-delegates", "explain-readonly"} {
		sc := scenarioByID(t, id)
		rr := RunResult{Run: 1, Passed: true, Error: "stale"}
		rr.apply(sc, "candidate", tr)
		if rr.Invalid != "rate_limit_error" || rr.Passed || rr.Results != nil || rr.Error != "" {
			t.Errorf("%s: %+v, want invalid with no verdict", id, rr)
		}
		if rr.APIError != "usage_limit_reached" || rr.APIStatus != 429 || rr.InvalidText != limitText {
			t.Errorf("%s: error details not recorded: %+v", id, rr)
		}
	}
	// The old behavior, to show the rule is what changes the outcome.
	if !Grade(scenarioByID(t, "explain-readonly"), tr).Passed() {
		t.Error("premise: the bare predicates pass an empty session")
	}
	// A real session clears a stale invalid mark (regrade after a re-run).
	rr := RunResult{Invalid: "rate_limit_error", InvalidText: "x", APIStatus: 429}
	rr.apply(scenarioByID(t, "explain-readonly"), "candidate", loadFixture(t, "question_only.jsonl"))
	if rr.Invalid != "" || rr.InvalidText != "" || rr.APIStatus != 0 || len(rr.Results) == 0 {
		t.Errorf("a valid session must be graded and lose the invalid mark: %+v", rr)
	}
}

// A Pi provider error ends the session the same way.
func TestPiProviderErrorIsInvalid(t *testing.T) {
	line := `{"type":"message_end","message":{"role":"assistant","content":[],"stopReason":"error","errorMessage":%s}}` + "\n"
	for msg, kind := range map[string]string{"429 rate limit exceeded": "rate_limit_error", "upstream connect error": "provider_error"} {
		b, _ := json.Marshal(msg)
		tr, err := ParsePiTranscript(strings.NewReader(fmt.Sprintf(line, b)))
		if err != nil {
			t.Fatal(err)
		}
		if got, bad := tr.InvalidSession(); !bad || got != kind {
			t.Errorf("%q: kind=%q invalid=%v, want %q", msg, got, bad, kind)
		}
	}
	b, _ := json.Marshal("No API key found for anthropic")
	tr, _ := ParsePiTranscript(strings.NewReader(fmt.Sprintf(line, b)))
	if _, bad := tr.InvalidSession(); bad || !tr.AuthError() {
		t.Errorf("a missing key must stay an auth error, not an invalid session: %+v", tr)
	}
}

func invalidRun(n int) RunResult {
	return RunResult{Run: n, Invalid: "rate_limit_error", APIError: "usage_limit_reached", APIStatus: 429, InvalidText: limitText}
}

// Guards the report: invalid sessions leave every denominator (scenario,
// total, family) and get their own column per side with the error type, in
// results.md and in the tallies of results.json.
func TestRenderReportInvalidColumn(t *testing.T) {
	res := &Results{
		Model: "sonnet", MaxTurns: 8, Runs: 3, Mode: "full-delegation", Stopped: limitText,
		Sides: map[string]SideInfo{"baseline": {Rev: "a", SHA: "aaa"}, "candidate": {Rev: "b", SHA: "bbb"}},
		Scenarios: []ScenarioResult{
			{ID: "one", Family: familyDelegation, Sides: map[string][]RunResult{
				"baseline":  {{Run: 1, Passed: true}, {Run: 2}, invalidRun(3)},
				"candidate": {{Run: 1, Passed: true}, {Run: 2, Passed: true}, {Run: 3, Passed: true}}}},
			{ID: "two", Family: familyPolicy, Sides: map[string][]RunResult{
				"baseline":  {invalidRun(1), {Run: 2, Invalid: "overloaded_error"}, invalidRun(3)},
				"candidate": {{Run: 1}, invalidRun(2)}}},
		},
	}
	got := RenderReport(res)
	for _, want := range []string{
		"| Scenario | baseline | baseline invalid | candidate | candidate invalid |",
		"| one | 1/2 (50%) | 1 rate_limit_error | 3/3 (100%) | 0 |",
		"| two | - | 1 overloaded_error, 2 rate_limit_error | 0/1 (0%) | 1 rate_limit_error |",
		"| **total** | **1/2 (50%)** | 1 overloaded_error, 3 rate_limit_error | **3/4 (75%)** | 1 rate_limit_error |",
		"| Family | Scenarios | baseline | baseline invalid | candidate | candidate invalid |",
		"| delegation thresholds | 1 | 1/2 (50%) | 1 rate_limit_error | 3/3 (100%) | 0 |",
		"| policy | 1 | - | 1 overloaded_error, 2 rate_limit_error | 0/1 (0%) | 1 rate_limit_error |",
		"- one / baseline / run 3: rate_limit_error (429) usage_limit_reached: " + limitText,
		"**Partial run**: stopped on a usage or rate limit (" + limitText + ")",
		"--resume",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("report lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "counted as not passed") {
		t.Errorf("invalid sessions must not be listed as errors counted as not passed:\n%s", got)
	}
	data, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"tally":{"baseline":{"passed":1,"graded":2,"invalid":{"rate_limit_error":1}}`,
		`"total":{"baseline":{"passed":1,"graded":2,"invalid":{"overloaded_error":1,"rate_limit_error":3}}`,
		`"family":"policy","scenarios":1,"sides":{"baseline":{"passed":0,"graded":0,"invalid":{"overloaded_error":1,"rate_limit_error":2}}`,
		`"invalid":"rate_limit_error","api_error":"usage_limit_reached","api_error_status":429`,
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("results.json lacks %s:\n%s", want, data)
		}
	}
}

func limitRunner(only string, runs int) *Runner {
	return &Runner{cfg: Config{Runs: runs, Only: only, Sides: []string{"baseline", "candidate"}}, log: io.Discard}
}

// Guards the stop rule: a usage limit stops the run at once; another rate
// limit stops it only when the next session hits it too; the sessions already
// run stay in the results and the error is errLimit with the reset text.
func TestRunScenariosStopsOnLimit(t *testing.T) {
	usage := invalidRun(0)
	usage.usageLimit = true
	rate := RunResult{Invalid: "rate_limit_error", APIStatus: 429, InvalidText: "Rate limited, retry later"}
	ok := RunResult{Passed: true}
	tests := []struct {
		name     string
		script   []RunResult
		sessions int
		stopped  string
	}{
		{"usage limit stops at once", []RunResult{ok, usage, ok, ok}, 2, limitText},
		{"rate limit twice in a row stops", []RunResult{ok, rate, rate, ok}, 3, "Rate limited, retry later"},
		{"single rate limit goes on", []RunResult{rate, ok, rate, ok}, 4, ""},
		{"other api error goes on", []RunResult{{Invalid: "overloaded_error"}, {Invalid: "overloaded_error"}, ok, ok}, 4, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := limitRunner("small-fix-delegates", 2)
			res := &Results{Sides: map[string]SideInfo{"baseline": {}, "candidate": {}}}
			n := 0
			err := r.runScenarios(context.Background(), res, func(_ context.Context, _ string, _ Scenario, run int) (RunResult, error) {
				rr := tt.script[n]
				rr.Run = run
				n++
				return rr, nil
			})
			if n != tt.sessions {
				t.Fatalf("sessions launched = %d, want %d", n, tt.sessions)
			}
			if tt.stopped == "" {
				if err != nil || res.Stopped != "" {
					t.Fatalf("run must finish: err=%v stopped=%q", err, res.Stopped)
				}
				return
			}
			if !errors.Is(err, errLimit) || !strings.Contains(err.Error(), tt.stopped) || res.Stopped != tt.stopped {
				t.Fatalf("err=%v stopped=%q, want errLimit carrying %q", err, res.Stopped, tt.stopped)
			}
			stored := 0
			for _, runs := range res.Scenarios[0].Sides {
				stored += len(runs)
			}
			if stored != tt.sessions {
				t.Errorf("partial results hold %d sessions, want %d", stored, tt.sessions)
			}
		})
	}
	if exitLimit == 0 || exitLimit == 1 || exitLimit == 2 || exitLimit == 3 {
		t.Errorf("exitLimit = %d must differ from the other exit codes", exitLimit)
	}
}

// Guards --resume: valid sessions (passed, failed or errored) are kept without
// a model call; invalid and missing ones run; the result is the complete table.
func TestRunScenariosResumeRunsOnlyMissingAndInvalid(t *testing.T) {
	prior := &Results{
		Runs: 2, Sides: map[string]SideInfo{"baseline": {}, "candidate": {}},
		Scenarios: []ScenarioResult{{ID: "small-fix-delegates", Sides: map[string][]RunResult{
			"baseline":  {{Run: 1, Passed: true, FinalText: "kept"}, invalidRun(2)},
			"candidate": {{Run: 1, Error: "timeout after 10m0s"}},
		}}},
	}
	r := limitRunner("small-fix-delegates,explain-readonly", 2)
	r.prior = prior
	res := &Results{Sides: map[string]SideInfo{"baseline": {}, "candidate": {}}}
	var calls []string
	err := r.runScenarios(context.Background(), res, func(_ context.Context, side string, sc Scenario, run int) (RunResult, error) {
		calls = append(calls, fmt.Sprintf("%s/%s/%d", side, sc.ID, run))
		return RunResult{Run: run, Passed: true, FinalText: "new"}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	want := "baseline/small-fix-delegates/2 candidate/small-fix-delegates/2 " +
		"baseline/explain-readonly/1 candidate/explain-readonly/1 baseline/explain-readonly/2 candidate/explain-readonly/2"
	if got := strings.Join(calls, " "); got != want {
		t.Fatalf("sessions run = %s\nwant           %s", got, want)
	}
	base, cand := res.Scenarios[0].Sides["baseline"], res.Scenarios[0].Sides["candidate"]
	if len(base) != 2 || base[0].FinalText != "kept" || base[1].Invalid != "" || base[1].FinalText != "new" {
		t.Errorf("baseline = %+v, want run 1 kept and run 2 repeated", base)
	}
	if len(cand) != 2 || cand[0].Error != "timeout after 10m0s" || cand[1].FinalText != "new" {
		t.Errorf("candidate = %+v, want the timed-out run kept and run 2 run", cand)
	}
	res.Summarize()
	if tl := res.Total["baseline"]; tl.Graded != 4 || len(tl.Invalid) != 0 {
		t.Errorf("completed run must have no invalid session left: %+v", tl)
	}
}

// An interrupted session is not recorded, so --resume runs it again.
func TestRunScenariosDropsInterruptedSession(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	r := limitRunner("small-fix-delegates", 2)
	res := &Results{Sides: map[string]SideInfo{"baseline": {}, "candidate": {}}}
	n := 0
	err := r.runScenarios(ctx, res, func(_ context.Context, _ string, _ Scenario, run int) (RunResult, error) {
		if n++; n == 2 {
			cancel()
			return RunResult{Run: run}, errors.New("signal: interrupt")
		}
		return RunResult{Run: run, Passed: true}, nil
	})
	if !errors.Is(err, context.Canceled) || n != 2 {
		t.Fatalf("err=%v sessions=%d, want a cancelled run after 2 sessions", err, n)
	}
	if got := len(res.Scenarios[0].Sides["baseline"]) + len(res.Scenarios[0].Sides["candidate"]); got != 1 {
		t.Errorf("stored sessions = %d, want only the finished one", got)
	}
}

// writeRun stores a results.json and its transcripts in a fresh out dir.
func writeRun(t *testing.T, res *Results, transcripts map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	data, _ := json.Marshal(res)
	if err := os.WriteFile(filepath.Join(dir, "results.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	for rel, src := range transcripts {
		b, err := os.ReadFile(filepath.Join("testdata", src))
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// Guards --regrade and the start of --resume on results written before the
// rule existed: the read-only scenario stored as passed and the delegation
// scenario stored as failed are both invalid once their transcripts are read
// again, and the regraded table leaves them out of the rates.
func TestRegradeClassifiesAPIErrors(t *testing.T) {
	const explainT, fixT = "transcripts/candidate/explain-readonly/run1.jsonl", "transcripts/candidate/small-fix-delegates/run1.jsonl"
	stored := &Results{
		Model: "sonnet", MaxTurns: 8, Runs: 2, Only: "explain-readonly,small-fix-delegates",
		Sides: map[string]SideInfo{"candidate": {Rev: "lsh-v1.0", SHA: "bbb"}},
		Scenarios: []ScenarioResult{
			{ID: "small-fix-delegates", Sides: map[string][]RunResult{"candidate": {
				{Run: 1, Passed: false, Transcript: fixT},
				{Run: 2, Passed: true, Transcript: "transcripts/candidate/small-fix-delegates/run2.jsonl"}}}},
			{ID: "explain-readonly", Sides: map[string][]RunResult{"candidate": {{Run: 1, Passed: true, Transcript: explainT}}}},
		},
	}
	dir := writeRun(t, stored, map[string]string{
		explainT: "usage_limit.jsonl", fixT: "usage_limit.jsonl",
		"transcripts/candidate/small-fix-delegates/run2.jsonl": "delegate_denied.jsonl",
	})
	res, err := Regrade(dir)
	if err != nil {
		t.Fatal(err)
	}
	fix, explain := res.Scenarios[0].Sides["candidate"], res.Scenarios[1].Sides["candidate"]
	if fix[0].Invalid != "rate_limit_error" || fix[0].Passed || !fix[1].Passed || fix[1].Invalid != "" {
		t.Errorf("small-fix-delegates = %+v", fix)
	}
	if explain[0].Invalid != "rate_limit_error" || explain[0].Passed {
		t.Errorf("explain-readonly run stored as passed must be invalid now: %+v", explain[0])
	}
	if res.Scenarios[0].Family != familyDelegation {
		t.Errorf("regrade must take the family from the corpus, got %q", res.Scenarios[0].Family)
	}
	md, _ := os.ReadFile(filepath.Join(dir, "results-regraded.md"))
	for _, want := range []string{"| small-fix-delegates | 1/1 (100%) | 1 rate_limit_error |", "| explain-readonly | - | 1 rate_limit_error |", "| **total** | **1/1 (100%)** | 2 rate_limit_error |"} {
		if !strings.Contains(string(md), want) {
			t.Errorf("regraded table lacks %q:\n%s", want, md)
		}
	}

	// --resume starts from the same classification and writes nothing.
	dir2 := writeRun(t, stored, map[string]string{explainT: "usage_limit.jsonl", fixT: "usage_limit.jsonl"})
	prior, err := Reclassify(dir2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir2, "results-regraded.json")); err == nil {
		t.Error("Reclassify must not write files")
	}
	r := &Runner{prior: prior}
	if _, ok := r.priorRun("explain-readonly", "candidate", 1); ok {
		t.Error("the invalid session must be repeated on resume")
	}
	if rr, ok := r.priorRun("small-fix-delegates", "candidate", 2); !ok || !rr.Passed {
		t.Error("the valid session must be kept on resume")
	}
	if _, ok := r.priorRun("small-fix-delegates", "candidate", 3); ok {
		t.Error("a missing run must be run on resume")
	}
}

// Guards the --resume flag: it takes the stored settings, refuses flags that
// would mix two runs in one out dir, and lets --max-turns and --timeout through.
func TestResumeConfig(t *testing.T) {
	c, err := ParseConfig([]string{"--resume", "/out/dir", "--timeout", "5m"}, io.Discard)
	if err != nil || c.Resume != "/out/dir" || c.Out != "/out/dir" {
		t.Fatalf("got %+v, %v", c, err)
	}
	for _, flag := range []string{"--runs=5", "--only=explain-readonly", "--sides=candidate", "--out=/x", "--regrade=/x", "--model=opus", "--candidate-rev=main", "--compare=products"} {
		if _, err := ParseConfig([]string{"--resume", "/out/dir", flag}, io.Discard); err == nil || !strings.Contains(err.Error(), "--resume") {
			t.Errorf("%s with --resume must be refused, got %v", flag, err)
		}
	}
	prior := &Results{
		Model: "opus", MaxTurns: 12, Runs: 5, Only: "explain-readonly",
		Sides: map[string]SideInfo{"candidate": {Rev: "feat/x", SHA: "bbb"}, "baseline": {Rev: "v1", SHA: "aaa"}},
	}
	if err := c.ApplyResume(prior); err != nil {
		t.Fatal(err)
	}
	if c.Model != "opus" || c.MaxTurns != 12 || c.Runs != 5 || c.Only != "explain-readonly" || c.BaselineRev != "v1" || c.CandidateRev != "feat/x" ||
		strings.Join(c.Sides, ",") != "baseline,candidate" || c.Compare != compareRevisions {
		t.Errorf("resumed config = %+v", c)
	}
	if err := c.Validate(""); err != nil {
		t.Errorf("resumed config must validate: %v", err)
	}
	c2, _ := ParseConfig([]string{"--resume", "/out/dir", "--max-turns", "20"}, io.Discard)
	_ = c2.ApplyResume(prior)
	if c2.MaxTurns != 20 {
		t.Errorf("an explicit --max-turns must win on resume, got %d", c2.MaxTurns)
	}
	products := &Results{Compare: compareProducts, Model: "claude-sonnet-5-5", MaxTurns: 8, Runs: 3, Sides: map[string]SideInfo{
		sideLeash:       {Rev: "main", SHA: "ccc"},
		sideGentleShell: {Mode: "organic", Versions: map[string]string{piPackage: "1.2.3", gentlePiPackage: "4.5.6"}},
	}}
	c3, _ := ParseConfig([]string{"--resume", "/out/dir"}, io.Discard)
	if err := c3.ApplyResume(products); err != nil {
		t.Fatal(err)
	}
	if !c3.ProductMode() || c3.ModelID != "claude-sonnet-5-5" || c3.PiVersion != "1.2.3" || c3.GentlePiVersion != "4.5.6" || c3.GentleMode != "organic" || c3.LeashRev != "main" {
		t.Errorf("resumed products config = %+v", c3)
	}
	if err := (&Config{}).ApplyResume(&Results{}); err == nil {
		t.Error("an empty results.json cannot be resumed")
	}
}
