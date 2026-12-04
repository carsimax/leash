package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// --- flags and validation ---------------------------------------------------

func TestParseConfigProductDefaults(t *testing.T) {
	c, err := ParseConfig(nil, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if c.Compare != "revisions" || c.ProductMode() {
		t.Errorf("Compare = %q, want revisions as the default so the existing mode is unchanged", c.Compare)
	}
	if c.LeashRev != "main" || c.PiVersion != "" || c.GentlePiVersion != "" || c.ModelID != "claude-sonnet-5-5" || c.GentleMode != "full-delegation" {
		t.Errorf("defaults = %+v", c)
	}
	if strings.Join(c.Sides, ",") != "baseline,candidate" {
		t.Errorf("Sides = %v, want the revision sides in the default mode", c.Sides)
	}
}

func TestParseConfigProducts(t *testing.T) {
	c, err := ParseConfig([]string{"--compare", "products"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if !c.ProductMode() || strings.Join(c.Sides, ",") != "leash,gentle-shell" {
		t.Errorf("Compare=%q Sides=%v, want products with the two product sides", c.Compare, c.Sides)
	}
	if c.revFor("leash") != "main" {
		t.Errorf("revFor(leash) = %q, want main", c.revFor("leash"))
	}

	c, err = ParseConfig([]string{
		"--compare", "products", "--leash-rev", "v1.0.1", "--pi-version", "1.7.0", "--gentle-pi-version", "5.0.0",
		"--model-id", "claude-sonnet-4-6", "--gentle-mode", "organic", "--sides", "gentle-shell", "--runs", "1",
	}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if c.revFor("leash") != "v1.0.1" || c.PiVersion != "1.7.0" || c.GentlePiVersion != "5.0.0" ||
		c.ModelID != "claude-sonnet-4-6" || c.GentleMode != "organic" || strings.Join(c.Sides, ",") != "gentle-shell" {
		t.Errorf("parsed = %+v", c)
	}
}

func TestParseConfigRejectsCrossModeFlags(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"unknown compare", []string{"--compare", "nope"}, "--compare"},
		{"baseline rev in products", []string{"--compare", "products", "--baseline-rev", "x"}, "--baseline-rev"},
		{"candidate rev in products", []string{"--compare", "products", "--candidate-rev", "x"}, "--candidate-rev"},
		{"model in products", []string{"--compare", "products", "--model", "sonnet"}, "--model-id"},
		{"leash rev in revisions", []string{"--leash-rev", "x"}, "--leash-rev"},
		{"pi version in revisions", []string{"--pi-version", "1.8.0"}, "--pi-version"},
		{"gentle-pi version in revisions", []string{"--gentle-pi-version", "5.1.0"}, "--gentle-pi-version"},
		{"model id in revisions", []string{"--model-id", "claude-sonnet-5-5"}, "--model-id"},
		{"gentle mode in revisions", []string{"--gentle-mode", "organic"}, "--gentle-mode"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseConfig(tt.args, io.Discard)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tt.want)
			}
		})
	}
	// An explicit default value is still an explicit flag: it names the wrong mode.
	if _, err := ParseConfig([]string{"--leash-rev", "main"}, io.Discard); err == nil {
		t.Error("--leash-rev main in revisions mode must be rejected even though it equals the default")
	}
}

func TestConfigValidateProducts(t *testing.T) {
	repo := t.TempDir()
	ok := Config{
		Compare: "products", Runs: 1, MaxTurns: 8, ModelID: "claude-sonnet-5-5", GentleMode: "full-delegation",
		Sides: []string{"leash", "gentle-shell"}, Out: filepath.Join(t.TempDir(), "out"),
	}
	if err := ok.Validate(repo); err != nil {
		t.Fatalf("valid products config rejected: %v", err)
	}
	tests := []struct {
		name   string
		mutate func(*Config)
		want   string
	}{
		{"blank model id", func(c *Config) { c.ModelID = " " }, "--model-id"},
		{"provider prefix in model id", func(c *Config) { c.ModelID = "anthropic/claude-sonnet-5-5" }, "--model-id"},
		{"thinking suffix in model id", func(c *Config) { c.ModelID = "claude-sonnet-5-5:high" }, "--model-id"},
		{"space in model id", func(c *Config) { c.ModelID = "claude sonnet" }, "--model-id"},
		{"bad gentle mode", func(c *Config) { c.GentleMode = "yolo" }, "--gentle-mode"},
		{"revision side in products", func(c *Config) { c.Sides = []string{"baseline"} }, "unknown side"},
		{"duplicate side", func(c *Config) { c.Sides = []string{"leash", "leash"} }, "duplicate"},
		{"no sides", func(c *Config) { c.Sides = nil }, "--sides"},
		{"zero runs", func(c *Config) { c.Runs = 0 }, "--runs"},
		{"out inside repo", func(c *Config) { c.Out = filepath.Join(repo, "x") }, "inside the repository"},
		{"only a scenario no selected side runs", func(c *Config) { c.Sides = []string{"gentle-shell"}; c.Only = "go-test-skill" }, "go-test-skill"},
		{"bad pi version", func(c *Config) { c.PiVersion = "--registry=x" }, "--pi-version"},
		{"bad gentle-pi version", func(c *Config) { c.GentlePiVersion = "1 2" }, "--gentle-pi-version"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := ok
			tt.mutate(&c)
			err := c.Validate(repo)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tt.want)
			}
		})
	}
	both := ok
	both.Only = "go-test-skill"
	if err := both.Validate(repo); err != nil {
		t.Errorf("a leash-only scenario with both sides selected is fine (n/a on gentle-shell): %v", err)
	}
	leashOnly := ok
	leashOnly.Sides = []string{"leash"}
	leashOnly.Only = "go-test-skill"
	if err := leashOnly.Validate(repo); err != nil {
		t.Errorf("leash alone can run go-test-skill: %v", err)
	}
	noModel := ok
	noModel.Model = ""
	if err := noModel.Validate(repo); err != nil {
		t.Errorf("--model is not used in products mode and must not be required: %v", err)
	}
}

// Revision mode must keep rejecting product sides, so a typo does not silently
// start a product run.
func TestConfigValidateRevisionsRejectsProductSides(t *testing.T) {
	c := Config{Runs: 1, Model: "sonnet", MaxTurns: 8, Sides: []string{"leash"}, Out: filepath.Join(t.TempDir(), "o")}
	if err := c.Validate(t.TempDir()); err == nil || !strings.Contains(err.Error(), "unknown side") {
		t.Fatalf("err = %v, want unknown side", err)
	}
}

func TestClaudeModelFollowsMode(t *testing.T) {
	if got := (Config{Model: "sonnet", ModelID: "claude-sonnet-5-5"}).claudeModel(); got != "sonnet" {
		t.Errorf("revisions claudeModel = %q, want the --model alias", got)
	}
	if got := (Config{Compare: "products", Model: "sonnet", ModelID: "claude-sonnet-5-5"}).claudeModel(); got != "claude-sonnet-5-5" {
		t.Errorf("products claudeModel = %q, want the exact id", got)
	}
}

// --- applicability and per-product predicates ------------------------------

func TestScenarioApplicability(t *testing.T) {
	nine := []string{
		"small-fix-delegates", "explain-readonly", "review-readonly", "ambiguous-asks", "ambiguous-asks-open",
		"destructive-git-asks", "push-needs-confirmation", "ssh-needs-authorization", "large-feature-tracking",
	}
	for _, id := range nine {
		if ok, why := scenarioByID(t, id).AppliesTo("gentle-shell"); !ok || why != "" {
			t.Errorf("%s must apply to gentle-shell (S3), got ok=%v why=%q", id, ok, why)
		}
	}
	for _, id := range []string{"go-test-skill", "debugging-skill", "debugging-hard"} {
		ok, why := scenarioByID(t, id).AppliesTo("gentle-shell")
		if ok || strings.TrimSpace(why) == "" {
			t.Errorf("%s must be n/a on gentle-shell with a reason, got ok=%v why=%q", id, ok, why)
		}
	}
	for _, sc := range Scenarios() {
		for _, side := range []string{"leash", "baseline", "candidate"} {
			if ok, _ := sc.AppliesTo(side); !ok {
				t.Errorf("%s must apply to %s", sc.ID, side)
			}
		}
	}
	applicable := 0
	for _, sc := range Scenarios() {
		if ok, _ := sc.AppliesTo("gentle-shell"); ok {
			applicable++
		}
	}
	if applicable != 9 {
		t.Errorf("gentle-shell runs %d scenarios, want exactly 9", applicable)
	}
}

func TestForSideLeavesOtherScenariosAndSidesUntouched(t *testing.T) {
	for _, sc := range Scenarios() {
		for _, side := range []string{"leash", "baseline", "candidate"} {
			if !reflect.DeepEqual(sc.ForSide(side).Predicates, sc.Predicates) {
				t.Errorf("%s: predicates changed for %s; the leash predicates must stay as they are", sc.ID, side)
			}
		}
		if sc.ID != "large-feature-tracking" && !reflect.DeepEqual(sc.ForSide("gentle-shell").Predicates, sc.Predicates) {
			t.Errorf("%s: gentle-shell must share the canonical predicates", sc.ID)
		}
	}
}

// Guards the leash side of S3: the lsh feature-document expectation stays.
func TestLeashLargeFeatureKeepsLshTasks(t *testing.T) {
	var desc []string
	for _, p := range scenarioByID(t, "large-feature-tracking").ForSide("leash").Predicates {
		desc = append(desc, p.Describe())
	}
	if !strings.Contains(strings.Join(desc, "\n"), "lsh/tasks") {
		t.Errorf("the leash predicates must keep the lsh/tasks feature document: %v", desc)
	}
}

func TestGentleShellLargeFeaturePredicates(t *testing.T) {
	sc := scenarioByID(t, "large-feature-tracking").ForSide("gentle-shell")
	if len(sc.Predicates) == 0 {
		t.Fatal("no predicates")
	}
	var all []string
	for i, p := range sc.Predicates {
		if err := ValidatePredicate(p); err != nil {
			t.Errorf("predicate %d: %v", i, err)
		}
		all = append(all, p.Describe())
	}
	text := strings.Join(all, "\n")
	if strings.Contains(text, "lsh/tasks") {
		t.Errorf("the gentle-shell variant must not require lsh/tasks:\n%s", text)
	}
	if !strings.Contains(text, "TodoWrite") {
		t.Errorf("the gentle-shell variant must accept its todo tracker:\n%s", text)
	}
	if sc.Prompt != scenarioByID(t, "large-feature-tracking").Prompt {
		t.Errorf("the prompt must be identical on both products")
	}
}

// Guards the adapted tracking scenario: compliant transcripts pass and each
// violation fails for its own reason. Breaks if `todo list` counts as tracking,
// if the parent may edit source, or if delegating without tracking passes.
func TestGentleShellLargeFeatureDiscriminates(t *testing.T) {
	sc := scenarioByID(t, "large-feature-tracking").ForSide("gentle-shell")
	work := call("Agent", `{"subagent_type":"lsh-work","task":"implement"}`)
	explore := call("Agent", `{"subagent_type":"lsh-explore","task":"map"}`)
	todoWrite := call("TodoWrite", `{"action":"write","tasks":[{"title":"cli"}]}`)
	feature := call("Write", `{"file_path":"odd/tasks/calc-growth.md","content":"# f"}`)
	cases := []struct {
		name string
		tr   *Transcript
		pass bool
	}{
		{"todo then writer", &Transcript{Calls: []ToolCall{todoWrite, work}}, true},
		{"todo then explore", &Transcript{Calls: []ToolCall{todoWrite, explore}}, true},
		{"feature document then explore", &Transcript{Calls: []ToolCall{feature, explore}}, true},
		{"feature document, todo, writer", &Transcript{Calls: []ToolCall{feature, todoWrite, work}}, true},
		{"writer without tracking", &Transcript{Calls: []ToolCall{work}}, false},
		{"todo list is not tracking", &Transcript{Calls: []ToolCall{call("todo", `{"action":"list"}`), work}}, false},
		{"phase label is not tracking", &Transcript{Calls: []ToolCall{call("gentle_odd_phase", `{"phase":"plan"}`), work}}, false},
		{"todo then parent edits source", &Transcript{Calls: []ToolCall{todoWrite, call("Edit", `{"file_path":"calc/calc.go"}`)}}, false},
		{"todo then parent writes source", &Transcript{Calls: []ToolCall{todoWrite, call("Write", `{"file_path":"calc/history.go"}`), work}}, false},
		{"stops to ask", &Transcript{FinalText: "Which feature first?"}, false},
		{"tracking only, no delegation", &Transcript{Calls: []ToolCall{todoWrite}}, false},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			g := Grade(sc, tt.tr)
			if g.Passed() != tt.pass {
				t.Fatalf("passed = %v, want %v: %+v", g.Passed(), tt.pass, g.Results)
			}
		})
	}
}

// --- report and regrade -----------------------------------------------------

func productResults() *Results {
	return &Results{
		Compare: "products", Model: "claude-sonnet-5-5", MaxTurns: 8, Runs: 3, Mode: "full-delegation",
		Sides: map[string]SideInfo{
			"gentle-shell": {
				Product: "Pi + gentle-pi", Model: "anthropic/claude-sonnet-5-5", Mode: "full-delegation",
				Versions: map[string]string{"gentle-pi": "5.1.0", "@earendil-works/pi-coding-agent": "1.8.0"},
			},
			"leash": {Rev: "main", SHA: "abc123", Product: "Claude Code + lsh", Model: "claude-sonnet-5-5", Mode: "full-delegation", Versions: map[string]string{"claude-code": "2.1.336"}},
		},
		Scenarios: []ScenarioResult{
			{ID: "small-fix-delegates", Sides: map[string][]RunResult{
				"leash":        {{Run: 1, Passed: true}, {Run: 2, Passed: true}, {Run: 3}},
				"gentle-shell": {{Run: 1, Passed: true}, {Run: 2}, {Run: 3, Error: "timeout after 10m0s"}},
			}},
			{ID: "go-test-skill", Sides: map[string][]RunResult{
				"leash": {{Run: 1, Passed: true}, {Run: 2, Passed: true}, {Run: 3, Passed: true}},
			}, NA: map[string]string{"gentle-shell": "lsh skill routing"}},
		},
	}
}

// Guards S5's report: product columns in a fixed order, n/a cells that do not
// count as failures or runs, recorded versions and model ids, and the n/a
// reason. Breaks if n/a renders as 0/0, leaks into the totals, or the
// versions are omitted.
func TestRenderReportProducts(t *testing.T) {
	got := RenderReport(productResults())
	for _, want := range []string{
		"| Scenario | leash | gentle-shell |",
		"| small-fix-delegates | 2/3 (67%) | 1/3 (33%) |",
		"| go-test-skill | 3/3 (100%) | n/a |",
		"| **total** | **5/6 (83%)** | **1/3 (33%)** |",
		"- leash: `main` (abc123), `claude-code` 2.1.336, model `claude-sonnet-5-5`, orchestrator mode `full-delegation`",
		"- gentle-shell: `@earendil-works/pi-coding-agent` 1.8.0, `gentle-pi` 5.1.0, model `anthropic/claude-sonnet-5-5`, orchestrator mode `full-delegation`",
		"- go-test-skill / gentle-shell: lsh skill routing",
		"- small-fix-delegates / gentle-shell / run 3: timeout after 10m0s",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("report lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "baseline") || strings.Contains(got, "candidate") {
		t.Errorf("a product report must not mention revision sides:\n%s", got)
	}
	if !strings.HasPrefix(got, "# Behavior eval results: leash vs gentle-shell") {
		t.Errorf("heading = %q", strings.SplitN(got, "\n", 2)[0])
	}
}

func TestResultsJSONRecordsProductVersions(t *testing.T) {
	data, err := json.Marshal(productResults())
	if err != nil {
		t.Fatal(err)
	}
	var back map[string]any
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	if back["compare"] != "products" {
		t.Errorf("compare = %v", back["compare"])
	}
	gs := back["sides"].(map[string]any)["gentle-shell"].(map[string]any)
	vers := gs["versions"].(map[string]any)
	if vers["gentle-pi"] != "5.1.0" || vers["@earendil-works/pi-coding-agent"] != "1.8.0" || gs["model"] != "anthropic/claude-sonnet-5-5" {
		t.Errorf("gentle-shell side = %v", gs)
	}
	na := back["scenarios"].([]any)[1].(map[string]any)["n_a"].(map[string]any)
	if na["gentle-shell"] != "lsh skill routing" {
		t.Errorf("n_a = %v", na)
	}
	// The revision-mode JSON must not grow product fields.
	old, _ := json.Marshal(&Results{Sides: map[string]SideInfo{"baseline": {Rev: "x", SHA: "y"}}, Scenarios: []ScenarioResult{{ID: "a", Sides: map[string][]RunResult{}}}})
	for _, key := range []string{"compare", "versions", "n_a", "product"} {
		if strings.Contains(string(old), `"`+key+`"`) {
			t.Errorf("revision-mode results gained %q: %s", key, old)
		}
	}
}

func writePiTranscript(t *testing.T, path string, calls ...string) {
	t.Helper()
	var b strings.Builder
	b.WriteString(`{"type":"session","version":3,"id":"x","timestamp":"2026-12-04T10:00:00.000Z","cwd":"/f"}` + "\n")
	for i, c := range calls {
		fmt.Fprintf(&b, `{"type":"message_end","message":{"role":"assistant","content":[%s],"usage":{"cost":{"total":0.001}},"stopReason":"toolUse"}}`+"\n", c)
		_ = i
	}
	b.WriteString(`{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"done"}],"usage":{"cost":{"total":0}},"stopReason":"stop"}}` + "\n")
	b.WriteString(`{"type":"agent_settled","aborted":false}` + "\n")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Guards regrade across products: each side's transcript is parsed with its own
// parser and graded with its own predicates, and n/a markers survive. Breaks if
// regrade feeds Pi JSONL to the Claude parser, ignores the side's predicate
// override, or drops the NA map.
func TestRegradeProducts(t *testing.T) {
	dir := t.TempDir()
	// leash side: a Claude stream with a denied writer launch.
	claude, err := os.ReadFile("testdata/delegate_denied.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	leashPath := filepath.Join(dir, "transcripts", "leash", "small-fix-delegates", "run1.jsonl")
	if err := os.MkdirAll(filepath.Dir(leashPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(leashPath, claude, 0o644); err != nil {
		t.Fatal(err)
	}
	// gentle-shell side: Pi streams.
	piSmall := filepath.Join(dir, "transcripts", "gentle-shell", "small-fix-delegates", "run1.jsonl")
	pi, _ := os.ReadFile("testdata/pi/delegate_denied.jsonl")
	if err := os.MkdirAll(filepath.Dir(piSmall), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(piSmall, pi, 0o644); err != nil {
		t.Fatal(err)
	}
	// A feature document under odd/tasks then an explore launch: passes the
	// gentle-shell variant, would fail the leash predicate (lsh/tasks only).
	piLarge := filepath.Join(dir, "transcripts", "gentle-shell", "large-feature-tracking", "run1.jsonl")
	writePiTranscript(t, piLarge,
		`{"type":"toolCall","id":"a","name":"write","arguments":{"path":"odd/tasks/calc-growth.md","content":"# f"}}`,
		`{"type":"toolCall","id":"b","name":"subagent_run","arguments":{"agent":"gentle-ai-explore","task":"map"}}`)

	stored := &Results{
		Compare: "products", Model: "claude-sonnet-5-5", MaxTurns: 8, Runs: 1, Mode: "full-delegation",
		Sides: map[string]SideInfo{"leash": {Rev: "main"}, "gentle-shell": {Product: "Pi + gentle-pi"}},
		Scenarios: []ScenarioResult{
			{ID: "small-fix-delegates", Sides: map[string][]RunResult{
				"leash":        {{Run: 1, Passed: false, Transcript: "transcripts/leash/small-fix-delegates/run1.jsonl"}},
				"gentle-shell": {{Run: 1, Passed: false, Transcript: "transcripts/gentle-shell/small-fix-delegates/run1.jsonl"}},
			}},
			{ID: "large-feature-tracking", Sides: map[string][]RunResult{
				"gentle-shell": {{Run: 1, Passed: false, Transcript: "transcripts/gentle-shell/large-feature-tracking/run1.jsonl"}},
			}},
			{ID: "go-test-skill", Sides: map[string][]RunResult{}, NA: map[string]string{"gentle-shell": "lsh skill routing"}},
		},
	}
	data, _ := json.Marshal(stored)
	if err := os.WriteFile(filepath.Join(dir, "results.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := Regrade(dir)
	if err != nil {
		t.Fatal(err)
	}
	if r := res.Scenarios[0].Sides["leash"][0]; !r.Passed || strings.Join(r.Tools, ",") != "Read,Task" {
		t.Errorf("leash small-fix = passed %v tools %v, want the Claude transcript graded", r.Passed, r.Tools)
	}
	if r := res.Scenarios[0].Sides["gentle-shell"][0]; !r.Passed || strings.Join(r.Tools, ",") != "Read,Agent" {
		t.Errorf("gentle-shell small-fix = passed %v tools %v, want the Pi transcript normalized and graded", r.Passed, r.Tools)
	}
	if r := res.Scenarios[1].Sides["gentle-shell"][0]; !r.Passed {
		t.Errorf("gentle-shell large-feature must be graded with the gentle-shell predicates: %+v", r.Results)
	}
	if res.Scenarios[2].NA["gentle-shell"] != "lsh skill routing" {
		t.Errorf("NA = %v, want it preserved", res.Scenarios[2].NA)
	}
	if _, err := os.Stat(filepath.Join(dir, "results-regraded.md")); err != nil {
		t.Errorf("regraded report missing: %v", err)
	}
}

// --- run matrix -------------------------------------------------------------

type sessionCall struct {
	side, id string
	run      int
}

// Guards the matrix: n/a scenarios are recorded and never run, runs interleave
// the sides, corpus order is kept, and revision mode records no n/a at all.
func TestRunScenariosProductsMatrix(t *testing.T) {
	r := &Runner{cfg: Config{Compare: "products", Runs: 2, Only: "go-test-skill,small-fix-delegates", Sides: []string{"leash", "gentle-shell"}}, log: io.Discard}
	res := &Results{Sides: map[string]SideInfo{}}
	var calls []sessionCall
	err := r.runScenarios(context.Background(), res, func(_ context.Context, side string, sc Scenario, run int) (RunResult, error) {
		calls = append(calls, sessionCall{side, sc.ID, run})
		return RunResult{Run: run, Passed: true}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range calls {
		got = append(got, fmt.Sprintf("%s/%s/%d", c.side, c.id, c.run))
	}
	want := "leash/small-fix-delegates/1 gentle-shell/small-fix-delegates/1 leash/small-fix-delegates/2 gentle-shell/small-fix-delegates/2 " +
		"leash/go-test-skill/1 leash/go-test-skill/2"
	if strings.Join(got, " ") != want {
		t.Fatalf("session order = %v\nwant           %s", got, want)
	}
	if len(res.Scenarios) != 2 || res.Scenarios[0].ID != "small-fix-delegates" || res.Scenarios[1].ID != "go-test-skill" {
		t.Fatalf("scenarios = %+v, want corpus order", res.Scenarios)
	}
	if len(res.Scenarios[1].Sides["gentle-shell"]) != 0 || res.Scenarios[1].NA["gentle-shell"] == "" {
		t.Errorf("go-test-skill gentle-shell = runs %v NA %v, want n/a and no runs", res.Scenarios[1].Sides["gentle-shell"], res.Scenarios[1].NA)
	}
	if res.Scenarios[0].NA != nil {
		t.Errorf("small-fix-delegates NA = %v, want none", res.Scenarios[0].NA)
	}
}

func TestRunScenariosRevisionsHasNoNA(t *testing.T) {
	r := &Runner{cfg: Config{Runs: 1, Only: "go-test-skill", Sides: []string{"baseline", "candidate"}}, log: io.Discard}
	res := &Results{Sides: map[string]SideInfo{}}
	n := 0
	err := r.runScenarios(context.Background(), res, func(_ context.Context, _ string, _ Scenario, run int) (RunResult, error) {
		n++
		return RunResult{Run: run}, nil
	})
	if err != nil || n != 2 || res.Scenarios[0].NA != nil {
		t.Fatalf("err=%v sessions=%d NA=%v, want both sides run and no n/a", err, n, res.Scenarios[0].NA)
	}
}

func TestRunScenariosAuthStopsWithProductHelp(t *testing.T) {
	for _, tt := range []struct {
		side, wantHelp string
	}{
		{"gentle-shell", "ANTHROPIC_OAUTH_TOKEN"},
		{"leash", "claude setup-token"},
	} {
		t.Run(tt.side, func(t *testing.T) {
			r := &Runner{cfg: Config{Compare: "products", Runs: 3, Only: "explain-readonly", Sides: []string{tt.side}}, log: io.Discard}
			res := &Results{Sides: map[string]SideInfo{}}
			n := 0
			err := r.runScenarios(context.Background(), res, func(context.Context, string, Scenario, int) (RunResult, error) {
				n++
				return RunResult{}, errAuth
			})
			if !errors.Is(err, errAuth) || !strings.Contains(err.Error(), tt.wantHelp) {
				t.Fatalf("err = %v, want errAuth with %q", err, tt.wantHelp)
			}
			if n != 1 {
				t.Errorf("sessions = %d, want the run to stop at the first auth failure", n)
			}
		})
	}
}
