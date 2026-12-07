package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// The tests in this file pin the B2 unit contract (runner, main and report)
// as stated in docs/specs/go/bench-b2.md. They cover what the older tests
// around the unit (main_test, runner_test, report_test, report_dead_end_test,
// metrics_test) leave open. None of them runs a real lsh: product binaries
// are /bin/sh stubs. Tests that swap os.Stdout or os.Stderr must not run in
// parallel.

func contractB2Int(value int) *int { return &value }

// contractB2Stub writes an executable /bin/sh script and returns its path.
func contractB2Stub(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "lsh-stub")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// contractB2Streams swaps os.Stdout and os.Stderr for pipes while fn runs and
// returns what each received.
func contractB2Streams(t *testing.T, fn func()) (string, string) {
	t.Helper()
	outReader, outWriter, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	errReader, errWriter, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	savedOut, savedErr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = outWriter, errWriter
	var wait sync.WaitGroup
	var stdout, stderr []byte
	wait.Add(2)
	go func() { defer wait.Done(); stdout, _ = io.ReadAll(outReader) }()
	go func() { defer wait.Done(); stderr, _ = io.ReadAll(errReader) }()
	defer func() { os.Stdout, os.Stderr = savedOut, savedErr }()
	fn()
	_ = outWriter.Close()
	_ = errWriter.Close()
	wait.Wait()
	os.Stdout, os.Stderr = savedOut, savedErr
	return string(stdout), string(stderr)
}

// contractB2WithAxes replaces the registered axes for one test.
func contractB2WithAxes(t *testing.T, axes []Axis) {
	t.Helper()
	saved := registeredAxes
	registeredAxes = axes
	t.Cleanup(func() { registeredAxes = saved })
}

func contractB2ReadResults(t *testing.T, path string) Results {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var results Results
	if err := json.Unmarshal(content, &results); err != nil {
		t.Fatal(err)
	}
	return results
}

func contractB2Indented(t *testing.T, value any) string {
	t.Helper()
	encoded, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded) + "\n"
}

func contractB2Report(results Results) string {
	var buffer bytes.Buffer
	writeRunReport(&buffer, results)
	return buffer.String()
}

const contractB2Usage = `lsh-bench — friction benchmark for the lsh review lifecycle

  run      lsh-bench run --binary <path> --out results.json
           Drive the built-in journey corpus against a binary (driven mode).
           --axis <name>[,<name>] adds an opt-in axis to the black-box core.

  record   lsh-bench record --binary <path> --out session.jsonl
           Print the PATH line that records a real agent session (observed mode).

  analyze  lsh-bench analyze --session session.jsonl --out results.json
           Compute the same dimensions from a recorded session.

  compare  lsh-bench compare --before a.json --after b.json
           Per-dimension table. Refuses to compare driven against observed.

It does not measure wall-clock time, real model tokens, or a composite score.
`

// TestContractB2MainHelperProcess is re-executed as a child by contractB2Main
// so main() can call os.Exit. It does nothing in an ordinary run.
func TestContractB2MainHelperProcess(t *testing.T) {
	raw := os.Getenv("CONTRACT_B2_MAIN_ARGS")
	if raw == "" {
		return
	}
	var args []string
	if err := json.Unmarshal([]byte(raw), &args); err != nil {
		os.Exit(99)
	}
	os.Args = append([]string{"lsh-bench"}, args...)
	main()
	os.Exit(0)
}

func contractB2Main(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	encoded, _ := json.Marshal(args)
	cmd := exec.Command(os.Args[0], "-test.run=^TestContractB2MainHelperProcess$")
	cmd.Env = append(os.Environ(), "CONTRACT_B2_MAIN_ARGS="+string(encoded))
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		code = exitErr.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return stdout.String(), stderr.String(), code
}

func TestContractB2Constants(t *testing.T) {
	if ttyTimeout != 10*time.Second || ttyOverallTimeout != 2*time.Minute || ttyCleanupGrace != 250*time.Millisecond {
		t.Fatalf("tty budgets = %v / %v / %v", ttyTimeout, ttyOverallTimeout, ttyCleanupGrace)
	}
	if errTTYWaitCleanupTimeout.Error() != "TTY wait cleanup timed out" {
		t.Fatalf("errTTYWaitCleanupTimeout = %q", errTTYWaitCleanupTimeout)
	}
	if reviewPreconditionUndeclared != "" || reviewOptedIn != "opted-in" || reviewUntouched != "untouched" {
		t.Fatalf("review preconditions = %q %q %q", reviewPreconditionUndeclared, reviewOptedIn, reviewUntouched)
	}
}

func TestContractB2MainDispatchAndFlagErrors(t *testing.T) {
	if testing.Short() {
		t.Skip("re-executes the test binary")
	}
	for _, tt := range []struct {
		args       []string
		wantCode   int
		wantStderr string
	}{
		{nil, 2, contractB2Usage},
		{[]string{"help"}, 0, contractB2Usage},
		{[]string{"-h"}, 0, contractB2Usage},
		{[]string{"--help"}, 0, contractB2Usage},
		{[]string{"nope"}, 2, "unknown mode \"nope\"\n\n" + contractB2Usage},
		{[]string{"run"}, 2, "run requires --binary\n"},
		{[]string{"record"}, 2, "record requires --binary\n"},
		{[]string{"analyze"}, 2, "analyze requires --session\n"},
		{[]string{"compare", "--before", "a.json"}, 2, "compare requires --before and --after\n"},
		{[]string{"__shim"}, 126, "lsh-bench shim: missing --real or --log\n"},
		{[]string{"record", "-h"}, 0, "Usage of record:\n  -binary string\n    \tpath to the real lsh binary the shim delegates to\n  -out string\n    \twhere the shim appends recorded invocations (default \"session.jsonl\")\n"},
		{[]string{"analyze", "-h"}, 0, "Usage of analyze:\n  -out string\n    \twhere to write the machine-readable results (default \"results-observed.json\")\n  -session string\n    \trecorded session JSONL\n"},
		{[]string{"compare", "-h"}, 0, "Usage of compare:\n  -after string\n    \tresults JSON from the after binary\n  -before string\n    \tresults JSON from the before binary\n  -out string\n    \toptional machine-readable comparison JSON\n"},
		{[]string{"run", "-h"}, 0, "Usage of run:\n  -axis all\n    \tcomma-separated opt-in axes to add to the core corpus, or all (default: none). Registered: " + strings.Join(axisNames(), ", ") + "\n  -binary string\n    \tpath to the lsh binary to drive\n  -only string\n    \tcomma-separated journey ids to run (default: all)\n  -out string\n    \twhere to write the machine-readable results (default \"results.json\")\n"},
	} {
		stdout, stderr, code := contractB2Main(t, tt.args...)
		if code != tt.wantCode || stderr != tt.wantStderr || stdout != "" {
			t.Errorf("lsh-bench %q: exit %d, stdout %q, stderr %q; want exit %d, empty stdout, stderr %q", tt.args, code, stdout, stderr, tt.wantCode, tt.wantStderr)
		}
	}
	_, stderr, code := contractB2Main(t, "run", "-bogus")
	if code != 2 || !strings.HasPrefix(stderr, "flag provided but not defined: -bogus\nUsage of run:\n") {
		t.Errorf("run -bogus: exit %d, stderr %q", code, stderr)
	}
}

func TestContractB2RunArgumentErrors(t *testing.T) {
	stub := contractB2Stub(t, `echo "$*" >> "$0.log"; echo "lsh 1"`)
	none := func() []Journey { t.Fatal("journeys loaded before the binary was accepted"); return nil }
	for _, tt := range []struct {
		args       []string
		executable bool
		want       string
	}{
		{[]string{"--binary", "  "}, true, "run requires --binary\n"},
		{[]string{"--binary", "rel/lsh"}, false, "cannot execute binary \"rel/lsh\"\n"},
	} {
		var code int
		stdout, stderr := contractB2Streams(t, func() {
			code = commandRunWith(tt.args, func(string) bool { return tt.executable }, none)
		})
		if code != 2 || stdout != "" || stderr != tt.want {
			t.Errorf("run %q: exit %d, stdout %q, stderr %q; want 2 and %q", tt.args, code, stdout, stderr, tt.want)
		}
	}

	contractB2WithAxes(t, []Axis{{Name: "alpha", Journeys: func() []Journey { return nil }}})
	_, axisErr := selectAxes("zzz")
	var code int
	stdout, stderr := contractB2Streams(t, func() {
		code = commandRunWith([]string{"--binary", stub, "--axis", "zzz"}, executable, func() []Journey { return nil })
	})
	if code != 2 || stdout != "" || stderr != axisErr.Error()+"\n" {
		t.Errorf("unknown axis: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}

	// The corpus is validated before the binary is ever run, even under
	// --only, and before the results file is written.
	out := filepath.Join(t.TempDir(), "results.json")
	broken := func() []Journey { return []Journey{{ID: "j-broken"}} }
	stdout, stderr = contractB2Streams(t, func() {
		code = commandRunWith([]string{"--binary", stub, "--out", out, "--only", "other"}, executable, broken)
	})
	want := validateCorpus(broken()).Error() + "\n"
	if code != 2 || stdout != "" || stderr != want {
		t.Errorf("corpus error: exit %d, stdout %q, stderr %q; want %q", code, stdout, stderr, want)
	}
	if _, err := os.Stat(out); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("results file written for a corpus error: %v", err)
	}
	if _, err := os.Stat(stub + ".log"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("binary ran before corpus validation: %v", err)
	}
}

func TestContractB2RunEmptySelectionWritesADiagnosticEnvelope(t *testing.T) {
	contractB2WithAxes(t, nil)
	stub := contractB2Stub(t, `echo "$*" >> "$0.log"; printf '  lsh 9.9  \n'; echo noise >&2`)
	out := filepath.Join(t.TempDir(), "results.json")
	journeys := func() []Journey {
		return []Journey{{ID: "known", Review: reviewUntouched, Steps: []Step{{Name: "s", Args: func(*Sandbox) ([]string, error) { return []string{"x"}, nil }}}}}
	}
	var code int
	// The binary path is made absolute and cleaned.
	messy := filepath.Join(filepath.Dir(stub), "sub", "..", filepath.Base(stub))
	stdout, stderr := contractB2Streams(t, func() {
		code = commandRunWith([]string{"--binary", messy, "--out", out, "--only", " zz , ,yy"}, executable, journeys)
	})
	if code != 1 || stdout != "" || stderr != "no journeys matched --only selectors: zz, yy\n" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	empty := []string{}
	want := Results{
		Schema: ResultsSchema, Mode: ModeDriven, Binary: stub, BinaryVersion: "lsh 9.9",
		RequestedSelectors: []string{"zz", "yy"}, ResolvedIDs: &empty,
		RunStatus: "failed", FailureReason: "empty_selected_population",
	}
	content, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != contractB2Indented(t, want) {
		t.Fatalf("results file =\n%s\nwant\n%s", content, contractB2Indented(t, want))
	}
	calls, _ := os.ReadFile(stub + ".log")
	if string(calls) != "--version\n" {
		t.Fatalf("binary calls = %q, want only --version", calls)
	}
}

func TestContractB2RunWritesResultsReportAndExitCode(t *testing.T) {
	contractB2WithAxes(t, nil)
	stub := contractB2Stub(t, `if [ "$1" = --version ]; then echo "lsh 2"; exit 0; fi; echo ok`)
	journeys := func() []Journey {
		return []Journey{
			{ID: "b-two", Title: "B", Source: "src", Review: reviewUntouched, Steps: []Step{{
				Name:    "invoke",
				Fixture: func(s *Sandbox) error { return os.MkdirAll(s.Repo, 0o755) },
				Args:    func(*Sandbox) ([]string, error) { return []string{"status"}, nil },
			}}},
			{ID: "a-one", Title: "A", Review: reviewUntouched, Steps: []Step{{
				Name: "broken",
				Args: func(*Sandbox) ([]string, error) { return nil, errors.New("boom") },
			}}},
		}
	}
	out := filepath.Join(t.TempDir(), "results.json")
	var code int
	stdout, stderr := contractB2Streams(t, func() {
		code = commandRunWith([]string{"--binary", stub, "--out", out}, executable, journeys)
	})
	results := contractB2ReadResults(t, out)
	wantStderr := "running b-two ...\nrunning a-one ...\n\nwrote " + out + "\n" +
		"1 journey(s) FAILED: the run measured nothing for those rows, so it exits nonzero rather than letting a gate read it as success. The results file above still holds everything that was observed.\n"
	if code != 1 || stderr != wantStderr {
		t.Fatalf("exit %d, stderr %q; want 1 and %q", code, stderr, wantStderr)
	}
	if stdout != contractB2Report(results) {
		t.Fatalf("stdout is not writeRunReport of the written results:\n%s", stdout)
	}
	if results.Schema != ResultsSchema || results.Mode != ModeDriven || results.Binary != stub || results.BinaryVersion != "lsh 2" {
		t.Fatalf("identity = %q %q %q %q", results.Schema, results.Mode, results.Binary, results.BinaryVersion)
	}
	if len(results.Journeys) != 2 || results.Journeys[0].ID != "a-one" || results.Journeys[1].ID != "b-two" {
		t.Fatalf("journeys not sorted: %+v", results.Journeys)
	}
	if results.Journeys[0].FailureReason != `step "broken": boom` || results.Journeys[1].Source != "src" || results.Journeys[1].Axis != "" {
		t.Fatalf("journey rows = %+v", results.Journeys)
	}
	if results.CoreJourneys != 2 || results.JourneysCounted != 1 || results.JourneysFailed != 1 || results.RequestedSelectors != nil || results.ResolvedIDs != nil || results.RunStatus != "" || results.Axes != nil {
		t.Fatalf("counters = %+v", results)
	}
	wantNotes := []string{
		"Driven mode: every journey ran in a fresh temp dir with its own HOME, XDG_*, throwaway git repo and local bare remote.",
		"That HOME is a fresh install, so receipt-driven development defaults to ON without persisting a preference. Every journey declares its own precondition: one that reviews explicitly enables it first through `lsh review mode enable --scope global`, uncounted; one whose subject is the switch leaves the mode untouched.",
		"Reviewer results were synthesized from the binary's own collect envelope. No model was called.",
		"No wall-clock timing is measured or reported.",
		"by_design is a carve-out from out_of_band, not a subtraction from it: those blocks are still blocks and still in the total. Every one is listed with its declared shape and the verified quote of the product's own next-action text.",
	}
	if !reflect.DeepEqual(results.Notes, wantNotes) {
		t.Fatalf("notes = %q", results.Notes)
	}

	// A matching --only records no selectors and exits 0.
	stdout, stderr = contractB2Streams(t, func() {
		code = commandRunWith([]string{"--binary", stub, "--out", out, "--only", "b-two"}, executable, journeys)
	})
	results = contractB2ReadResults(t, out)
	if code != 0 || stderr != "running b-two ...\n\nwrote "+out+"\n" || len(results.Journeys) != 1 || results.RequestedSelectors != nil || results.ResolvedIDs != nil || results.CoreJourneys != 1 {
		t.Fatalf("--only b-two: exit %d, stderr %q, results %+v", code, stderr, results)
	}
	_ = stdout

	// A results file that cannot be written exits 1 after the journeys ran.
	stdout, stderr = contractB2Streams(t, func() {
		code = commandRunWith([]string{"--binary", stub, "--out", filepath.Join(t.TempDir(), "missing", "r.json"), "--only", "b-two"}, executable, journeys)
	})
	if code != 1 || stdout != "" || !strings.HasPrefix(stderr, "running b-two ...\nwrite results: open ") {
		t.Fatalf("unwritable out: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestContractB2RunRecordsAxisProvenance(t *testing.T) {
	stub := contractB2Stub(t, `echo ok`)
	step := Step{Name: "s", Fixture: func(s *Sandbox) error { return os.MkdirAll(s.Repo, 0o755) }, Args: func(*Sandbox) ([]string, error) { return []string{"x"}, nil }}
	contractB2WithAxes(t, []Axis{{
		Name: "zeta", Title: "Zeta axis", BlackBox: false, Properties: []string{"p1"}, Review: reviewUntouched,
		Journeys: func() []Journey { return []Journey{{ID: "z-1", Review: reviewUntouched, Steps: []Step{step}}} },
	}})
	core := func() []Journey { return []Journey{{ID: "c-1", Review: reviewUntouched, Steps: []Step{step}}} }
	out := filepath.Join(t.TempDir(), "results.json")
	var code int
	contractB2Streams(t, func() {
		code = commandRunWith([]string{"--binary", stub, "--out", out, "--axis", "zeta", "--only", "z-1"}, executable, core)
	})
	results := contractB2ReadResults(t, out)
	if code != 0 || results.CoreJourneys != 0 || len(results.Journeys) != 1 || results.Journeys[0].Axis != "zeta" {
		t.Fatalf("exit %d, results %+v", code, results)
	}
	wantAxes := []AxisRecord{{Name: "zeta", Title: "Zeta axis", Properties: []string{"p1"}, JourneyIDs: []string{"z-1"}}}
	if !reflect.DeepEqual(results.Axes, wantAxes) {
		t.Fatalf("axes = %+v", results.Axes)
	}
	// An axis that contributes nothing under --only is still recorded, with
	// no journey ids.
	contractB2Streams(t, func() {
		code = commandRunWith([]string{"--binary", stub, "--out", out, "--axis", "zeta", "--only", "c-1"}, executable, core)
	})
	content, _ := os.ReadFile(out)
	results = contractB2ReadResults(t, out)
	if code != 0 || results.CoreJourneys != 1 || len(results.Axes) != 1 || !strings.Contains(string(content), `"journey_ids": null`) {
		t.Fatalf("exit %d, results %s", code, content)
	}
}

func TestContractB2RecordAndShimCommands(t *testing.T) {
	var code int
	_, stderr := contractB2Streams(t, func() { code = commandRecord([]string{"--binary", " "}) })
	if code != 2 || stderr != "record requires --binary\n" {
		t.Fatalf("blank binary: %d %q", code, stderr)
	}
	missing := filepath.Join(t.TempDir(), "missing")
	_, stderr = contractB2Streams(t, func() { code = commandRecord([]string{"--binary", missing}) })
	if code != 1 || stderr != "record: real binary: stat "+missing+": no such file or directory\n" {
		t.Fatalf("missing binary: %d %q", code, stderr)
	}
	stub := contractB2Stub(t, `printf '%s|' "$@"; exit 3`)
	session := filepath.Join(t.TempDir(), "session.jsonl")
	stdout, _ := contractB2Streams(t, func() { code = commandRecord([]string{"--binary", stub, "--out", session}) })
	if code != 0 || !strings.HasPrefix(stdout, "Recording shim ready.\n") {
		t.Fatalf("record: %d %q", code, stdout)
	}

	for _, args := range [][]string{{}, {"--real", stub}, {"--log", session}, {"--log", session, "--real"}, {"--real=" + stub, "--log", session}} {
		_, stderr = contractB2Streams(t, func() { code = commandShim(args) })
		if code != 126 || stderr != "lsh-bench shim: missing --real or --log\n" {
			t.Fatalf("shim %q: %d %q", args, code, stderr)
		}
	}
	// Unknown arguments before -- are ignored; everything after the first --
	// is forwarded verbatim, flags included.
	stdout, _ = contractB2Streams(t, func() {
		code = commandShim([]string{"--ignored", "--real", stub, "x", "--log", session, "--", "a", "--real", "--", "b c"})
	})
	if code != 3 || stdout != "a|--real|--|b c|" {
		t.Fatalf("shim passthrough: exit %d, stdout %q", code, stdout)
	}
	records, err := readSession(session)
	if err != nil || len(records) != 1 || !reflect.DeepEqual(records[0].Argv, []string{"a", "--real", "--", "b c"}) || records[0].ExitCode != 3 {
		t.Fatalf("session = %+v, %v", records, err)
	}
	// With no -- nothing is forwarded.
	stdout, _ = contractB2Streams(t, func() { code = commandShim([]string{"--real", stub, "--log", session, "a"}) })
	if code != 3 || stdout != "|" {
		t.Fatalf("shim without --: exit %d, stdout %q", code, stdout)
	}
}

func TestContractB2AnalyzeCommand(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	var code int
	_, stderr := contractB2Streams(t, func() { code = commandAnalyze([]string{"--session", "  "}) })
	if code != 2 || stderr != "analyze requires --session\n" {
		t.Fatalf("blank session: %d %q", code, stderr)
	}
	_, stderr = contractB2Streams(t, func() { code = commandAnalyze([]string{"--session", "absent.jsonl"}) })
	if code != 1 || stderr != "analyze: open absent.jsonl: no such file or directory\n" {
		t.Fatalf("missing session: %d %q", code, stderr)
	}
	if err := os.WriteFile("empty.jsonl", []byte("\n\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, stderr = contractB2Streams(t, func() { code = commandAnalyze([]string{"--session", "empty.jsonl"}) })
	if code != 1 || stderr != "analyze: session contains no recorded invocations\n" {
		t.Fatalf("empty session: %d %q", code, stderr)
	}
	line := `{"sequence":0,"timestamp_nanos":5,"argv":["review","status"],"cwd":"/r","exit_code":1,"stdout":"","stderr":"denied\n","stdout_captured":true,"stderr_captured":true,"envelope":""}` + "\n"
	if err := os.WriteFile("s.jsonl", []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, stderr := contractB2Streams(t, func() { code = commandAnalyze([]string{"--session", "s.jsonl"}) })
	if code != 0 || stderr != "\nwrote results-observed.json\n" {
		t.Fatalf("analyze: %d %q", code, stderr)
	}
	results := contractB2ReadResults(t, filepath.Join(dir, "results-observed.json"))
	records, _ := readSession("s.jsonl")
	want := Results{Schema: ResultsSchema, Mode: ModeObserved, Binary: "s.jsonl", Journeys: []JourneyResult{analyzeSession(records)}}
	want.Totals, want.JourneysCounted, want.JourneysUnsupported, want.JourneysFailed = aggregate(want.Journeys)
	want.Notes = []string{
		"Observed mode: dimensions are computed from what a real agent session actually invoked.",
		"model_runs is a PROXY here, not a measurement: the agent's model calls never cross the process boundary.",
		"human_prompts counts the consent-skipped notice, i.e. times the tool WOULD have asked; an agent session has no TTY.",
		"blocks and recovery_round_trips are exact: the invocation sequence is what happened.",
		"out_of_band counts every block whose output named no runnable command, including ones that are correct behaviour: a refusal while reviews are switched off, and the disabled/unmanaged delivery report that exits 0. Read each block's message before treating the count as a defect count.",
	}
	content, _ := os.ReadFile("results-observed.json")
	if string(content) != contractB2Indented(t, want) {
		t.Fatalf("observed results =\n%s", content)
	}
	if stdout != contractB2Report(results) {
		t.Fatalf("stdout is not the run report:\n%s", stdout)
	}
	_, stderr = contractB2Streams(t, func() {
		code = commandAnalyze([]string{"--session", "s.jsonl", "--out", filepath.Join("no", "such", "dir.json")})
	})
	if code != 1 || !strings.HasPrefix(stderr, "write results: open no/such/dir.json: ") {
		t.Fatalf("unwritable out: %d %q", code, stderr)
	}
}

func TestContractB2CompareCommand(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	driven := write("driven.json", `{"mode":"driven","binary":"/a","journeys":[]}`)
	driven2 := write("driven2.json", `{"mode":"driven","binary":"/b"}`)
	observed := write("observed.json", `{"mode":"observed"}`)
	modeless := write("modeless.json", `{"schema":"x"}`)
	broken := write("broken.json", `{`)
	missing := filepath.Join(dir, "missing.json")
	for _, tt := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"--before", driven}, 2, "compare requires --before and --after\n"},
		{[]string{"--before", missing, "--after", driven}, 1, "compare: open " + missing + ": no such file or directory\n"},
		{[]string{"--before", driven, "--after", modeless}, 1, "compare: " + modeless + ": results carry no mode\n"},
		{[]string{"--before", broken, "--after", driven}, 1, "compare: " + broken + ": unexpected end of JSON input\n"},
		{[]string{"--before", driven, "--after", observed}, 2, "refusing to compare driven mode against observed mode: they measure different populations.\n" +
			"A driven run executes a fixed corpus; an observed run captures whatever one agent happened to do.\n" +
			"Compare driven against driven, or observed against observed.\n"},
		{[]string{"--before", driven, "--after", driven2, "--out", filepath.Join(dir, "no", "c.json")}, 1, "write comparison: open " + filepath.Join(dir, "no", "c.json") + ": no such file or directory\n"},
	} {
		var code int
		stdout, stderr := contractB2Streams(t, func() { code = commandCompare(tt.args) })
		if code != tt.code || stdout != "" || stderr != tt.want {
			t.Errorf("compare %q: exit %d, stdout %q, stderr %q; want %d %q", tt.args, code, stdout, stderr, tt.code, tt.want)
		}
	}
	out := filepath.Join(dir, "cmp.json")
	var code int
	stdout, stderr := contractB2Streams(t, func() { code = commandCompare([]string{"--before", driven, "--after", driven2, "--out", out}) })
	before, _ := readResults(driven)
	after, _ := readResults(driven2)
	report := buildComparison(before, after)
	var text bytes.Buffer
	writeCompareReport(&text, report)
	content, _ := os.ReadFile(out)
	if code != 0 || stderr != "" || stdout != text.String() || string(content) != contractB2Indented(t, report) {
		t.Fatalf("compare: exit %d, stderr %q, stdout %q, file %s", code, stderr, stdout, content)
	}
}

func TestContractB2WriteJSONReadResultsAndExecutable(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "v.json")
	if err := writeJSON(path, map[string]any{"b": 1, "a": []int{1}}); err != nil {
		t.Fatal(err)
	}
	content, _ := os.ReadFile(path)
	info, _ := os.Stat(path)
	if string(content) != "{\n  \"a\": [\n    1\n  ],\n  \"b\": 1\n}\n" || info.Mode().Perm() != 0o644 {
		t.Fatalf("writeJSON = %q, mode %v", content, info.Mode())
	}
	if err := writeJSON(path, func() {}); err == nil {
		t.Fatal("writeJSON accepted an unencodable value")
	}
	if _, err := readResults(filepath.Join(dir, "absent")); err == nil || err.Error() != "open "+filepath.Join(dir, "absent")+": no such file or directory" {
		t.Fatalf("readResults missing = %v", err)
	}
	if executable(dir) || executable(filepath.Join(dir, "absent")) {
		t.Fatal("a directory or a missing path is executable")
	}
	only := filepath.Join(dir, "owner-exec")
	_ = os.WriteFile(only, nil, 0o100)
	if !executable(only) {
		t.Fatal("any execute bit should count")
	}
	if got := binaryVersion(contractB2Stub(t, `echo err >&2; printf '\n  lsh 1.2 \n\n'`)); got != "lsh 1.2" {
		t.Fatalf("binaryVersion = %q", got)
	}
	if got := binaryVersion(contractB2Stub(t, `echo lsh; exit 1`)); got != "" {
		t.Fatalf("binaryVersion of a failing binary = %q", got)
	}
	if got := binaryVersion(filepath.Join(dir, "absent")); got != "" {
		t.Fatalf("binaryVersion of a missing binary = %q", got)
	}
	if runExitCode(Results{RunStatus: "failed"}) != 1 || runExitCode(Results{RunStatus: "other", JourneysUnsupported: 3}) != 0 {
		t.Fatal("runExitCode")
	}
	if got := requestedJourneyIDs(" a, ,b ,"); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("requestedJourneyIDs = %q", got)
	}
	if got := requestedJourneyIDs(""); got == nil || len(got) != 0 {
		t.Fatalf("requestedJourneyIDs(\"\") = %#v, want an empty non-nil slice", got)
	}
}

func TestContractB2NewSandboxLayout(t *testing.T) {
	root := t.TempDir()
	sandbox, err := newSandbox("/bin/lsh", root)
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "home")
	if sandbox.Binary != "/bin/lsh" || sandbox.Root != root || sandbox.Home != home || sandbox.Repo != filepath.Join(home, "demo") ||
		sandbox.TracePath != filepath.Join(root, "git-trace.log") || sandbox.Remote != "" || sandbox.Scratch == nil || len(sandbox.Scratch) != 0 ||
		sandbox.PathOverride != "" || sandbox.LoginShell != "" || sandbox.BenchCrashAtPhase != "" || sandbox.UnavailableProcessTemp != "" {
		t.Fatalf("sandbox = %+v", sandbox)
	}
	for _, dir := range []string{home, filepath.Join(root, "tmp"), filepath.Join(home, ".config"), filepath.Join(home, ".cache"), filepath.Join(home, ".local", "share"), filepath.Join(home, ".local", "state")} {
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			t.Fatalf("%s not created: %v", dir, err)
		}
	}
	for _, absent := range []string{sandbox.Repo, sandbox.TracePath} {
		if _, err := os.Stat(absent); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s exists after newSandbox", absent)
		}
	}
	file := filepath.Join(root, "file")
	_ = os.WriteFile(file, nil, 0o644)
	if _, err := newSandbox("x", file); err == nil {
		t.Fatal("newSandbox under a regular file succeeded")
	}
}

func TestContractB2SandboxEnvExactOrder(t *testing.T) {
	t.Setenv("PATH", "/contract/b2/bin")
	root := "/r"
	sandbox := &Sandbox{Root: root, Home: "/r/home", TracePath: "/r/git-trace.log"}
	base := []string{
		"PATH=/contract/b2/bin",
		"HOME=/r/home",
		"USERPROFILE=/r/home",
		"XDG_CONFIG_HOME=/r/home/.config",
		"XDG_CACHE_HOME=/r/home/.cache",
		"XDG_DATA_HOME=/r/home/.local/share",
		"XDG_STATE_HOME=/r/home/.local/state",
		"TMP=/r/tmp",
		"TEMP=/r/tmp",
		"TMPDIR=/r/tmp",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_TERMINAL_PROMPT=0",
		"GIT_TRACE=/r/git-trace.log",
		"NO_COLOR=1",
		"TERM=dumb",
		"LANG=C",
	}
	if got := sandbox.env(); !reflect.DeepEqual(got, base) {
		t.Fatalf("env =\n%q\nwant\n%q", got, base)
	}
	sandbox.PathOverride = "/over"
	sandbox.LoginShell = "/bin/zsh"
	sandbox.BenchCrashAtPhase = "phase:lineage"
	sandbox.UnavailableProcessTemp = "/gone"
	want := append([]string{"PATH=/over:/contract/b2/bin"}, base[1:]...)
	want = append(want, "SHELL=/bin/zsh", "LSH_BENCH_CRASH_AT_PHASE=phase:lineage", "TEMP=/gone", "TMP=/gone", "TMPDIR=/gone")
	if got := sandbox.env(); !reflect.DeepEqual(got, want) {
		t.Fatalf("env with overrides =\n%q\nwant\n%q", got, want)
	}
}

// The child sees only the sandbox environment: nothing is inherited except
// PATH, and later duplicates win.
func TestContractB2ChildSeesOnlyTheSandboxEnvironment(t *testing.T) {
	t.Setenv("CONTRACT_B2_LEAK", "1")
	sandbox := contractB2Sandbox(t, `exec /usr/bin/env`)
	sandbox.UnavailableProcessTemp = "/gone"
	observation := sandbox.invoke(nil)
	got := []string{}
	for _, line := range strings.Split(strings.TrimSpace(observation.Stdout), "\n") {
		key, _, _ := strings.Cut(line, "=")
		switch key {
		case "PWD", "OLDPWD", "SHLVL", "_":
			continue // added by /bin/sh itself
		}
		got = append(got, line)
	}
	want := map[string]string{}
	keys := []string{}
	for _, entry := range sandbox.env() {
		key, _, _ := strings.Cut(entry, "=")
		if _, seen := want[key]; !seen {
			keys = append(keys, key)
		}
		want[key] = entry
	}
	expected := []string{}
	for _, key := range keys {
		expected = append(expected, want[key])
	}
	sort.Strings(got)
	sort.Strings(expected)
	if !reflect.DeepEqual(got, expected) {
		t.Fatalf("child env =\n%q\nwant\n%q", got, expected)
	}
}

// contractB2Sandbox is a sandbox whose binary is a /bin/sh stub and whose
// repository exists.
func contractB2Sandbox(t *testing.T, body string) *Sandbox {
	t.Helper()
	root := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	sandbox, err := newSandbox(contractB2Stub(t, body), root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(sandbox.Repo, 0o755); err != nil {
		t.Fatal(err)
	}
	return sandbox
}

func TestContractB2SandboxGitInitRepoAndWrite(t *testing.T) {
	sandbox := contractB2Sandbox(t, `exit 0`)
	repo := filepath.Join(sandbox.Root, "nested", "repo")
	if err := sandbox.initRepo(repo); err != nil {
		t.Fatal(err)
	}
	ignore, _ := os.ReadFile(filepath.Join(repo, ".gitignore"))
	if string(ignore) != ".claude/\n.lsh/\n" {
		t.Fatalf(".gitignore = %q", ignore)
	}
	for key, want := range map[string]string{"user.email": "bench@example.invalid", "user.name": "Bench", "commit.gpgsign": "false"} {
		out, err := exec.Command("git", "-C", repo, "config", "--local", key).Output()
		if err != nil || strings.TrimSpace(string(out)) != want {
			t.Fatalf("git config %s = %q, %v", key, out, err)
		}
	}
	if out, _ := exec.Command("git", "-C", repo, "symbolic-ref", "HEAD").Output(); strings.TrimSpace(string(out)) != "refs/heads/main" {
		t.Fatalf("HEAD = %q", out)
	}
	// Fixture git is never traced.
	if _, err := os.Stat(sandbox.TracePath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Sandbox.git wrote the trace file: %v", err)
	}
	err := sandbox.git(repo, "no-such-subcommand", "x")
	var exitErr *exec.ExitError
	if err == nil || !errors.As(err, &exitErr) || !strings.HasPrefix(err.Error(), "git no-such-subcommand x: exit status 1: git: 'no-such-subcommand' is not a git command") {
		t.Fatalf("git error = %v", err)
	}
	target := filepath.Join(sandbox.Root, "a", "b", "c.txt")
	if err := sandbox.write(target, "body"); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(target)
	content, _ := os.ReadFile(target)
	if string(content) != "body" || info.Mode().Perm() != 0o644 {
		t.Fatalf("write = %q %v", content, info.Mode())
	}
}

func TestContractB2GitCallsSinceCountsOnlyNewTraceLines(t *testing.T) {
	sandbox := contractB2Sandbox(t, `exit 0`)
	if got := sandbox.gitCallsSince(); got == nil || *got != 0 {
		t.Fatalf("missing trace = %v, want 0", got)
	}
	appendTrace := func(text string) {
		file, err := os.OpenFile(sandbox.TracePath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = file.WriteString(text)
		_ = file.Close()
	}
	appendTrace("12:00 trace: built-in: git status\nnoise\n12:00 trace: exec: git log\ntrace: run_command: git x\ntrace: built-in: git rev-parse\n")
	if got := sandbox.gitCallsSince(); got == nil || *got != 3 {
		t.Fatalf("first read = %v, want 3", got)
	}
	if got := sandbox.gitCallsSince(); got == nil || *got != 0 {
		t.Fatalf("unchanged trace = %v, want 0", got)
	}
	appendTrace("trace: exec: git push\n")
	if got := sandbox.gitCallsSince(); got == nil || *got != 1 {
		t.Fatalf("appended read = %v, want 1", got)
	}
	file := filepath.Join(sandbox.Root, "plain")
	_ = os.WriteFile(file, nil, 0o644)
	sandbox.TracePath = filepath.Join(file, "trace.log")
	if got := sandbox.gitCallsSince(); got != nil {
		t.Fatalf("unreadable trace = %v, want nil", *got)
	}

	// A counted invocation is traced to TracePath; the count is charged to it.
	counted := contractB2Sandbox(t, `printf 'trace: built-in: git a\ntrace: exec: git b\n' >> "$GIT_TRACE"`)
	counted.invoke([]string{"x"})
	if got := counted.gitCallsSince(); got == nil || *got != 2 {
		t.Fatalf("counted invocation = %v, want 2", got)
	}
}

func TestContractB2InvokeObservations(t *testing.T) {
	sandbox := contractB2Sandbox(t, `printf 'args=%s|' "$@"; printf 'cwd=%s|' "$(pwd -P)"; printf 'stdin='; cat; printf '|trace=%s' "$GIT_TRACE"; echo oops >&2; exit 7`)
	args := []string{"a", "b c"}
	observation := sandbox.invoke(args)
	want := Observation{Args: args, ExitCode: 7, Stdout: "args=a|args=b c|cwd=" + sandbox.Repo + "|stdin=|trace=" + sandbox.TracePath, Stderr: "oops\n", StdoutCaptured: true, StderrCaptured: true}
	if !reflect.DeepEqual(observation, want) {
		t.Fatalf("invoke =\n%+v\nwant\n%+v", observation, want)
	}
	observation = sandbox.invokeWithStdin([]string{"x"}, "payload")
	if !strings.Contains(observation.Stdout, "stdin=payload|") {
		t.Fatalf("invokeWithStdin stdout = %q", observation.Stdout)
	}
	observation = sandbox.invokeAt(sandbox.Root, []string{"x"})
	if !strings.Contains(observation.Stdout, "cwd="+sandbox.Root+"|") {
		t.Fatalf("invokeAt stdout = %q", observation.Stdout)
	}
	observation = sandbox.readBackAt(sandbox.Root, "y")
	if !reflect.DeepEqual(observation.Args, []string{"y"}) || observation.Stdout != "args=y|cwd="+sandbox.Root+"|stdin=|trace=" || observation.ExitCode != 7 || !observation.StdoutCaptured || !observation.StderrCaptured {
		t.Fatalf("readBackAt = %+v", observation)
	}
	missing := filepath.Join(sandbox.Root, "absent")
	sandbox.Binary = missing
	observation = sandbox.invoke([]string{"z"})
	if observation.ExitCode != -1 || observation.Stdout != "" || observation.Stderr != "\nbench: fork/exec "+missing+": no such file or directory" || !observation.StderrCaptured {
		t.Fatalf("start failure = %+v", observation)
	}
	observation = sandbox.readBack("z")
	if observation.ExitCode != -1 || observation.Stderr != "\nbench: fork/exec "+missing+": no such file or directory" {
		t.Fatalf("readBack start failure = %+v", observation)
	}
}

// contractB2Terminal is a scripted terminal: Read returns the chunks in
// order (then readErr, or blocks until Close when block is set), Close
// unblocks pending reads and returns closeErr.
type contractB2Terminal struct {
	mu       sync.Mutex
	chunks   []string
	block    bool
	readErr  error
	closeErr error
	closed   chan struct{}
	once     sync.Once
	written  bytes.Buffer
}

func contractB2NewTerminal(block bool, chunks ...string) *contractB2Terminal {
	return &contractB2Terminal{chunks: chunks, block: block, readErr: io.EOF, closed: make(chan struct{})}
}

func (terminal *contractB2Terminal) Read(p []byte) (int, error) {
	terminal.mu.Lock()
	if len(terminal.chunks) > 0 {
		chunk := terminal.chunks[0]
		terminal.chunks = terminal.chunks[1:]
		terminal.mu.Unlock()
		return copy(p, chunk), nil
	}
	terminal.mu.Unlock()
	if terminal.block {
		<-terminal.closed
		return 0, os.ErrClosed
	}
	return 0, terminal.readErr
}

func (terminal *contractB2Terminal) Write(p []byte) (int, error) {
	terminal.mu.Lock()
	defer terminal.mu.Unlock()
	return terminal.written.Write(p)
}

func (terminal *contractB2Terminal) Close() error {
	terminal.once.Do(func() { close(terminal.closed) })
	return terminal.closeErr
}

func TestContractB2RunTTYTranscriptAndExitCodes(t *testing.T) {
	terminal := contractB2NewTerminal(false, "abc\n", "rest")
	observation, err := runTTYWithDeadlines(&exec.Cmd{}, terminal, []string{"welcome"}, func(reader *bufio.Reader, writer io.WriteCloser) error {
		if line, err := reader.ReadString('\n'); err != nil || line != "abc\n" {
			return errors.New("bad line")
		}
		_, err := io.WriteString(writer, "q")
		return err
	}, time.Second, time.Minute, func(context.Context, *exec.Cmd) error { return nil })
	want := Observation{Args: []string{"welcome"}, Stdout: "abc\nrest", StdoutCaptured: true, StderrCaptured: true}
	if err != nil || !reflect.DeepEqual(observation, want) || terminal.written.String() != "q" {
		t.Fatalf("observation = %+v, err %v, written %q", observation, err, terminal.written.String())
	}

	// A wait error that is not an exit status becomes exit -1 with a bench
	// message on stderr; a benign drain error and a benign close are dropped.
	failure := errors.New("boom")
	terminal = contractB2NewTerminal(false, "x")
	terminal.readErr = errors.New("read /dev/ptmx: input/output error")
	terminal.closeErr = os.ErrClosed
	observation, err = runTTYWithDeadlines(&exec.Cmd{}, terminal, nil, func(*bufio.Reader, io.WriteCloser) error { return nil },
		time.Second, time.Minute, func(context.Context, *exec.Cmd) error { return failure })
	if !errors.Is(err, failure) || observation.ExitCode != -1 || observation.Stderr != "bench: boom" || observation.Stdout != "x" {
		t.Fatalf("wait failure: %+v, %v", observation, err)
	}
	if err.Error() != "boom" {
		t.Fatalf("joined error = %q, want only the wait failure", err)
	}

	// A wait that reports cancellation first is treated as a timeout.
	terminal = contractB2NewTerminal(true)
	observation, err = runTTYWithDeadlines(&exec.Cmd{}, terminal, nil, func(reader *bufio.Reader, _ io.WriteCloser) error {
		_, err := reader.ReadByte()
		return err
	}, time.Second, time.Minute, func(context.Context, *exec.Cmd) error { return context.Canceled })
	if !errors.Is(err, context.Canceled) || observation.ExitCode != -1 || observation.Stderr != "bench: context canceled" {
		t.Fatalf("cancelled wait: %+v, %v", observation, err)
	}

	// A real exit status is reported without a bench message.
	cmd := exec.Command("/bin/sh", "-c", "exit 4")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	observation, err = runTTYWithDeadlines(cmd, contractB2NewTerminal(false), nil, func(*bufio.Reader, io.WriteCloser) error { return nil },
		time.Second, time.Minute, func(context.Context, *exec.Cmd) error { return cmd.Wait() })
	if observation.ExitCode != 4 || observation.Stderr != "" || err == nil {
		t.Fatalf("exit status: %+v, %v", observation, err)
	}

	// A failed exchange kills the child; the kill shows as exit -1 with no
	// bench message.
	cmd = exec.Command("/bin/sleep", "30")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	exchangeFailure := errors.New("exchange failed")
	observation, err = runTTYWithDeadlines(cmd, contractB2NewTerminal(false), nil, func(*bufio.Reader, io.WriteCloser) error { return exchangeFailure },
		10*time.Second, time.Minute, func(context.Context, *exec.Cmd) error { return cmd.Wait() })
	if !errors.Is(err, exchangeFailure) || observation.ExitCode != -1 || observation.Stderr != "" || time.Since(started) > 5*time.Second {
		t.Fatalf("exchange failure: %+v, %v", observation, err)
	}
}

func TestContractB2RunTTYBudgetsAndCleanup(t *testing.T) {
	// Inactivity: the error names the budget, unwraps to DeadlineExceeded,
	// and a wait that then returns nil still reports exit 0.
	terminal := contractB2NewTerminal(true)
	_, err := runTTYWithDeadlines(&exec.Cmd{}, terminal, nil, func(reader *bufio.Reader, _ io.WriteCloser) error {
		_, err := reader.ReadByte()
		return err
	}, 100*time.Millisecond, time.Minute, func(context.Context, *exec.Cmd) error { <-terminal.closed; return nil })
	if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "no PTY output for 100ms: context deadline exceeded") {
		t.Fatalf("inactivity error = %v", err)
	}

	// Overall cap.
	terminal = contractB2NewTerminal(true)
	slow := &contractB2SlowReader{terminal: terminal, delay: 10 * time.Millisecond, chunk: "tick "}
	observation, err := runTTYWithDeadlines(&exec.Cmd{}, slow, nil, func(reader *bufio.Reader, _ io.WriteCloser) error {
		_, err := reader.ReadString('\n')
		return err
	}, 5*time.Second, 200*time.Millisecond, func(context.Context, *exec.Cmd) error { <-terminal.closed; return nil })
	if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "TTY exchange exceeded its overall 200ms budget: context deadline exceeded") {
		t.Fatalf("overall error = %v", err)
	}
	if observation.ExitCode != 0 || !strings.HasPrefix(observation.Stdout, "tick ") {
		t.Fatalf("overall observation = %+v", observation)
	}

	// A wait that never returns after the budget fires is abandoned after the
	// cleanup grace and reported as a cleanup timeout.
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	started := time.Now()
	observation, err = runTTYWithDeadlines(&exec.Cmd{}, contractB2NewTerminal(false), nil, func(*bufio.Reader, io.WriteCloser) error { return nil },
		100*time.Millisecond, time.Minute, func(context.Context, *exec.Cmd) error { <-release; return nil })
	if !errors.Is(err, errTTYWaitCleanupTimeout) || !errors.Is(err, context.DeadlineExceeded) || observation.ExitCode != -1 || observation.Stderr != "bench: TTY wait cleanup timed out" {
		t.Fatalf("cleanup timeout: %+v, %v", observation, err)
	}
	if elapsed := time.Since(started); elapsed < 300*time.Millisecond || elapsed > 3*time.Second {
		t.Fatalf("cleanup timeout took %v, want inactivity plus the cleanup grace", elapsed)
	}
}

// contractB2SlowReader yields chunk every delay until the terminal closes.
type contractB2SlowReader struct {
	terminal *contractB2Terminal
	delay    time.Duration
	chunk    string
}

func (r *contractB2SlowReader) Read(p []byte) (int, error) {
	select {
	case <-time.After(r.delay):
		return copy(p, r.chunk), nil
	case <-r.terminal.closed:
		return 0, os.ErrClosed
	}
}
func (r *contractB2SlowReader) Write(p []byte) (int, error) { return len(p), nil }
func (r *contractB2SlowReader) Close() error                { return r.terminal.Close() }

func TestContractB2InvokeTTYAndJourneyRunRecords(t *testing.T) {
	sandbox := contractB2Sandbox(t, `printf 'hello %s\n' "$1"; printf 'trace: exec: git x\n' >> "$GIT_TRACE"`)
	accumulator := newAccumulator()
	run := &journeyRun{sandbox: sandbox, probe: newCapabilityProbe(sandbox), accumulator: accumulator, step: "tty step"}
	observation, err := run.runTTY([]string{"pty"}, true, func(reader *bufio.Reader, _ io.WriteCloser) error {
		line, err := reader.ReadString('\n')
		if err == nil && line != "hello pty\r\n" {
			return errors.New("unexpected line " + line)
		}
		return err
	})
	if err != nil || observation.ExitCode != 0 || !strings.HasPrefix(observation.Stdout, "hello pty\r\n") || observation.Stderr != "" || !observation.StderrCaptured {
		t.Fatalf("runTTY = %+v, %v", observation, err)
	}
	run.step = "plain step"
	run.run([]string{"a"}, false)
	run.runAt(sandbox.Root, []string{"b"}, true)
	if len(accumulator.records) != 3 {
		t.Fatalf("records = %+v", accumulator.records)
	}
	for i, want := range []struct {
		step  string
		model bool
	}{{"tty step", true}, {"plain step", false}, {"plain step", true}} {
		record := accumulator.records[i]
		if record.Sequence != i+1 || record.Step != want.step || record.ModelRun != want.model || record.GitCalls == nil || *record.GitCalls != 1 {
			t.Fatalf("record %d = %+v", i, record)
		}
	}

	sandbox.Binary = filepath.Join(sandbox.Root, "absent")
	observation, err = sandbox.invokeTTY(sandbox.Repo, []string{"w"}, func(*bufio.Reader, io.WriteCloser) error { return nil })
	if err == nil || observation.ExitCode != -1 || observation.Stdout != "" || observation.Stderr != "bench: "+err.Error() || !strings.HasPrefix(observation.Stderr, "bench: fork/exec ") {
		t.Fatalf("invokeTTY start failure = %+v, %v", observation, err)
	}
}

func TestContractB2CapabilityProbe(t *testing.T) {
	sandbox := contractB2Sandbox(t, `
echo "$*|$GIT_TRACE" >> "$0.log"
case "$*" in
  "review start --help") echo "Usage: review start --cwd-path --json" ;;
  "legacy --help") echo "Error: unknown legacy command \"x\"" >&2; exit 2 ;;
  "probe ok"*) echo "Error: requires --cwd" >&2; exit 1 ;;
  "probe bad"*) echo "flag provided but not defined: -z" >&2; exit 2 ;;
esac`)
	probe := newCapabilityProbe(sandbox)
	for _, tt := range []struct {
		capability *Capability
		supported  bool
		reason     string
	}{
		{nil, true, ""},
		{&Capability{Verb: []string{"review", "start"}, Flags: []string{"--cwd", "--json"}}, true, ""},
		{&Capability{Verb: []string{"review", "start"}, Flags: []string{"--json", "--lineage"}}, false, "flag not present: review start --lineage"},
		{&Capability{Verb: []string{"legacy"}, Flags: []string{"--x"}}, false, "verb not present: legacy"},
		{&Capability{Verb: []string{"ignored"}, Probe: []string{"probe", "ok", "--z"}}, true, ""},
		{&Capability{Probe: []string{"probe", "bad", "--z"}}, false, "surface not present: probe bad --z"},
	} {
		supported, reason := probe.supported(tt.capability)
		if supported != tt.supported || reason != tt.reason {
			t.Errorf("supported(%+v) = %v %q, want %v %q", tt.capability, supported, reason, tt.supported, tt.reason)
		}
	}
	// Answers are cached per verb and per probe argv.
	probe.supported(&Capability{Verb: []string{"review", "start"}, Flags: []string{"--cwd"}})
	probe.supported(&Capability{Probe: []string{"probe", "bad", "--z"}})
	log, _ := os.ReadFile(sandbox.Binary + ".log")
	want := "review start --help|" + sandbox.TracePath + "\n" +
		"legacy --help|" + sandbox.TracePath + "\n" +
		"probe ok --z|\n" +
		"probe bad --z|\n"
	if string(log) != want {
		t.Fatalf("probe invocations =\n%s\nwant\n%s", log, want)
	}
	// Help probes run in the repository; a missing repository reads as a
	// missing flag, not a missing verb.
	_ = os.RemoveAll(sandbox.Repo)
	if supported, reason := newCapabilityProbe(sandbox).supported(&Capability{Verb: []string{"review", "start"}, Flags: []string{"--json"}}); supported || reason != "flag not present: review start --json" {
		t.Fatalf("missing repo = %v %q", supported, reason)
	}
}

func TestContractB2ValidateCorpusMessages(t *testing.T) {
	args := func(*Sandbox) ([]string, error) { return nil, nil }
	good := &ByDesignDeclaration{Shape: ByDesignWorldAction, NextAction: "do it"}
	if err := validateCorpus(nil); err != nil {
		t.Fatalf("empty corpus = %v", err)
	}
	if err := validateCorpus([]Journey{{ID: "ok", Review: reviewOptedIn, Steps: []Step{{Name: "s", Args: args, ByDesign: good}, {Name: "d", Args: args, DeadEnd: true}}}}); err != nil {
		t.Fatalf("valid corpus = %v", err)
	}
	err := validateCorpus([]Journey{
		{ID: "j1", Steps: []Step{{Name: "s1", Args: args, ByDesign: &ByDesignDeclaration{Shape: "nope", NextAction: "x"}}}},
		{ID: "j2", Review: "maybe", Steps: []Step{
			{Name: "both", Args: args, ByDesign: good, DeadEnd: true},
			{Name: "composite", ByDesign: &ByDesignDeclaration{Shape: ByDesignWorldAction}, DeadEnd: true},
		}},
		{ID: "j3", Review: reviewUntouched},
	})
	want := "corpus declaration errors:\n" +
		"  j1: declares no review precondition, so whether it measures the review lifecycle at all would be inherited from the product's default instead of stated (set Review: reviewOptedIn or Review: reviewUntouched)\n" +
		"  j1 / s1: by_design shape \"nope\" is not one of operator-knowledge, world-action, human-authority\n" +
		"  j2: declares an unrecognised review precondition maybe\n" +
		"  j2 / both: declares both by_design and dead_end, which are opposite claims: dead_end says there is no next action, by_design says the product already named one\n" +
		"  j2 / composite: by_design declares no next-action text to verify: quote the exact words the product prints, or the block is out_of_band\n" +
		"  j2 / composite: declares both by_design and dead_end, which are opposite claims: dead_end says there is no next action, by_design says the product already named one\n" +
		"  j2 / composite: declares by_design on a step that issues no invocation of its own, where the declaration never reaches the classifier\n" +
		"  j2 / composite: declares dead_end on a step that issues no invocation of its own, where the declaration never reaches the classifier"
	if err == nil || err.Error() != want {
		t.Fatalf("validateCorpus =\n%v\nwant\n%s", err, want)
	}
}

func TestContractB2ReviewPreconditionFailures(t *testing.T) {
	journey := Journey{ID: "jp", Review: reviewOptedIn, Steps: []Step{{Name: "never", Args: func(*Sandbox) ([]string, error) { return []string{"x"}, nil }}}}
	for _, tt := range []struct {
		script string
		want   string
	}{
		{`echo 'unknown review command "mode"' >&2; exit 2`, "review precondition: this build has no `review mode enable --scope global` surface to opt in with"},
		{`printf '  nope \n' >&2; exit 3`, "review precondition: review mode enable --scope global exited 3: nope"},
		{`printf ' {"x":1} \n'`, `review precondition: review mode enable --scope global printed no status.effective: {"x":1}`},
		{`printf '{"status":{"effective":"off"}}'`, `review precondition: review mode enable --scope global left the switch "off", so this journey would measure a flow with reviews off`},
	} {
		result := runJourney(contractB2Stub(t, tt.script), journey)
		if result.Status != StatusFailed || result.FailureReason != tt.want || result.Commands != nil || !reflect.DeepEqual(result.Metrics, MetricSet{}) || result.ID != "jp" {
			t.Errorf("precondition %q: %+v", tt.script, result)
		}
	}
	// The opt-in runs from its own fresh repository, untraced and uncounted.
	stub := contractB2Stub(t, `echo "$*|$(pwd -P)|$GIT_TRACE|$(git rev-parse --is-inside-work-tree 2>&1)" >> "$0.log"; printf '{"status":{"effective":"on"}}'`)
	result := runJourney(stub, Journey{ID: "jq", Review: reviewOptedIn, Steps: []Step{{Name: "fixture", Fixture: func(s *Sandbox) error { return os.MkdirAll(s.Repo, 0o755) }}}})
	log, _ := os.ReadFile(stub + ".log")
	fields := strings.Split(strings.TrimSpace(string(log)), "|")
	if result.Status != StatusCompleted || len(result.Commands) != 0 || len(fields) != 4 || fields[0] != "review mode enable --scope global --json" ||
		!strings.HasSuffix(fields[1], "/review-opt-in") || fields[2] != "" || fields[3] != "true" {
		t.Fatalf("opt-in = %+v, log %q", result, log)
	}
}

func TestContractB2RunJourneyStepSemantics(t *testing.T) {
	stub := contractB2Stub(t, `
echo "$*" >> "$0.log"
case "$1" in
  stdin) cat ;;
  block) echo "denied here" >&2; exit 1 ;;
  unsupported) echo "flag provided but not defined: -x" >&2; exit 2 ;;
  dead) printf '{"execute":{"operation":"go","command":""}}' ;;
  git) printf 'trace: built-in: git a\ntrace: exec: git b\n' >> "$GIT_TRACE" ;;
esac
case "$*" in
  "has --help") echo "--flag" ;;
esac
exit 0`)
	mkRepo := func(s *Sandbox) error { return os.MkdirAll(s.Repo, 0o755) }
	argv := func(words ...string) func(*Sandbox) ([]string, error) {
		return func(*Sandbox) ([]string, error) { return words, nil }
	}
	boom := errors.New("boom")
	calls := func() []string {
		content, _ := os.ReadFile(stub + ".log")
		_ = os.Remove(stub + ".log")
		text := strings.TrimSpace(string(content))
		if text == "" {
			return nil
		}
		return strings.Split(text, "\n")
	}
	type check func(t *testing.T, result JourneyResult, invoked []string)
	for _, tt := range []struct {
		name  string
		steps []Step
		check check
	}{
		{"skip ends the journey unsupported", []Step{
			{Name: "repo", Fixture: mkRepo, Skip: func(*Sandbox) string { return "" }},
			{Name: "skipped", Skip: func(*Sandbox) string { return "no network" }, Args: argv("never")},
			{Name: "after", Args: argv("never")},
		}, func(t *testing.T, r JourneyResult, invoked []string) {
			if r.Status != StatusUnsupported || !reflect.DeepEqual(r.UnsupportedSteps, []string{"skipped (no network)"}) || invoked != nil {
				t.Fatalf("%+v %q", r, invoked)
			}
		}},
		{"fixture error fails", []Step{{Name: "fx", Fixture: func(*Sandbox) error { return boom }, Args: argv("never")}},
			func(t *testing.T, r JourneyResult, invoked []string) {
				if r.Status != StatusFailed || r.FailureReason != `fixture "fx": boom` || invoked != nil {
					t.Fatalf("%+v %q", r, invoked)
				}
			}},
		{"fixture runs before the probe; a fixture-only unsupported step continues", []Step{
			{Name: "repo", Fixture: mkRepo, Requires: &Capability{Verb: []string{"has"}, Flags: []string{"--missing"}}},
			{Name: "next", Args: argv("plain")},
		}, func(t *testing.T, r JourneyResult, invoked []string) {
			if r.Status != StatusUnsupported || !reflect.DeepEqual(r.UnsupportedSteps, []string{"repo (flag not present: has --missing)"}) ||
				!reflect.DeepEqual(invoked, []string{"has --help", "plain"}) || len(r.Commands) != 1 {
				t.Fatalf("%+v %q", r, invoked)
			}
		}},
		{"an unsupported step with args ends the journey", []Step{
			{Name: "repo", Fixture: mkRepo},
			{Name: "needs", Requires: &Capability{Verb: []string{"has"}, Flags: []string{"--flag"}}, Args: argv("plain")},
			{Name: "missing", Requires: &Capability{Probe: []string{"unsupported"}}, Args: argv("never")},
			{Name: "after", Args: argv("never")},
		}, func(t *testing.T, r JourneyResult, invoked []string) {
			if r.Status != StatusUnsupported || !reflect.DeepEqual(r.UnsupportedSteps, []string{"missing (surface not present: unsupported)"}) ||
				!reflect.DeepEqual(invoked, []string{"has --help", "plain", "unsupported"}) || len(r.Commands) != 1 {
				t.Fatalf("%+v %q", r, invoked)
			}
		}},
		{"composite reports its own invocations and errors", []Step{
			{Name: "repo", Fixture: mkRepo},
			{Name: "comp", Composite: func(run *journeyRun) error {
				if run.step != "comp" {
					return errors.New("step not set")
				}
				run.run([]string{"plain"}, true)
				return boom
			}, Args: argv("never")},
			{Name: "after", Args: argv("never")},
		}, func(t *testing.T, r JourneyResult, invoked []string) {
			if r.Status != StatusFailed || r.FailureReason != `step "comp": boom` || len(r.Commands) != 1 || r.Commands[0].Step != "comp" || !r.Commands[0].ModelRun ||
				!reflect.DeepEqual(invoked, []string{"plain"}) {
				t.Fatalf("%+v %q", r, invoked)
			}
		}},
		{"args error fails", []Step{{Name: "repo", Fixture: mkRepo}, {Name: "bad", Args: func(*Sandbox) ([]string, error) { return nil, boom }}},
			func(t *testing.T, r JourneyResult, invoked []string) {
				if r.Status != StatusFailed || r.FailureReason != `step "bad": boom` {
					t.Fatalf("%+v", r)
				}
			}},
		{"runtime rejection ends unsupported before After", []Step{
			{Name: "repo", Fixture: mkRepo},
			{Name: "rej", Args: argv("unsupported"), After: func(*Sandbox, Observation) error { return boom }},
			{Name: "after", Args: argv("never")},
		}, func(t *testing.T, r JourneyResult, invoked []string) {
			if r.Status != StatusUnsupported || !reflect.DeepEqual(r.UnsupportedSteps, []string{"rej (rejected at runtime)"}) || len(r.Commands) != 1 || !r.Commands[0].Unsupported {
				t.Fatalf("%+v", r)
			}
		}},
		{"after error fails", []Step{{Name: "repo", Fixture: mkRepo}, {Name: "chk", Args: argv("plain"), After: func(_ *Sandbox, o Observation) error {
			if o.ExitCode != 0 {
				return errors.New("bad observation")
			}
			return boom
		}}}, func(t *testing.T, r JourneyResult, invoked []string) {
			if r.Status != StatusFailed || r.FailureReason != `step "chk" after: boom` {
				t.Fatalf("%+v", r)
			}
		}},
		{"abort on block ends the journey completed", []Step{
			{Name: "repo", Fixture: mkRepo},
			{Name: "ok", Args: argv("plain"), AbortOnBlock: true},
			{Name: "blk", Args: argv("block"), AbortOnBlock: true, DeadEnd: true},
			{Name: "after", Args: argv("never")},
		}, func(t *testing.T, r JourneyResult, invoked []string) {
			if r.Status != StatusCompleted || len(r.Commands) != 2 || r.Commands[1].Block != BlockDeadEnd || r.Commands[1].DeadEnd == nil || !r.Commands[1].DeadEnd.Applied ||
				r.Commands[1].Message != "denied here" || r.Metrics.Blocks.DeadEnd != 1 {
				t.Fatalf("%+v", r)
			}
		}},
		{"stdin, model run, by-design and git calls reach the record", []Step{
			{Name: "repo", Fixture: mkRepo},
			{Name: "in", Args: argv("stdin"), Stdin: "payload", ModelRun: true},
			{Name: "bd", Args: argv("block"), ByDesign: &ByDesignDeclaration{Shape: ByDesignHumanAuthority, NextAction: "denied here"}},
			{Name: "g", Args: argv("git")},
		}, func(t *testing.T, r JourneyResult, invoked []string) {
			if r.Status != StatusCompleted || len(r.Commands) != 3 || r.Commands[0].StdoutBytes != len("payload") || !r.Commands[0].ModelRun ||
				r.Commands[1].Block != BlockByDesign || r.Commands[1].ByDesign == nil || !r.Commands[1].ByDesign.Applied ||
				r.Commands[2].GitCalls == nil || *r.Commands[2].GitCalls != 2 || r.Metrics.GitSubprocesses.Value == nil || *r.Metrics.GitSubprocesses.Value != 2 ||
				r.Metrics.ModelRuns.Derivation != DerivedMeasured || *r.Metrics.ModelRuns.Value != 1 {
				t.Fatalf("%+v", r)
			}
		}},
		{"a dead execute transition fails a completed or unsupported journey", []Step{
			{Name: "repo", Fixture: mkRepo, Requires: &Capability{Verb: []string{"has"}, Flags: []string{"--missing"}}},
			{Name: "d", Args: argv("dead")},
		}, func(t *testing.T, r JourneyResult, invoked []string) {
			if r.Status != StatusFailed || r.FailureReason != `d: execute transition "go" carries no runnable command (command: "")` || len(r.UnsupportedSteps) != 1 {
				t.Fatalf("%+v", r)
			}
		}},
		{"an earlier failure keeps its own reason", []Step{
			{Name: "repo", Fixture: mkRepo},
			{Name: "d", Args: argv("dead"), After: func(*Sandbox, Observation) error { return boom }},
		}, func(t *testing.T, r JourneyResult, invoked []string) {
			if r.Status != StatusFailed || r.FailureReason != `step "d" after: boom` {
				t.Fatalf("%+v", r)
			}
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_ = calls()
			result := runJourney(stub, Journey{ID: "j-x", Title: "T", Source: "S", Review: reviewUntouched, Steps: tt.steps})
			if result.ID != "j-x" || result.Title != "T" || result.Source != "S" || result.Axis != "" {
				t.Fatalf("identity = %+v", result)
			}
			// The metrics are the accumulator's, with no model-run note.
			if count := result.Metrics.CommandsToCompletion.Value; count == nil || *count != len(result.Commands) || result.Metrics.ModelRuns.Derivation != DerivedMeasured {
				t.Fatalf("metrics = %+v", result.Metrics)
			}
			tt.check(t, result, calls())
		})
	}
}

func TestContractB2RunJourneySandboxLifecycle(t *testing.T) {
	stub := contractB2Stub(t, `exit 0`)
	var root, home string
	result := runJourney(stub, Journey{ID: "j-life", Review: reviewUntouched, Steps: []Step{{Name: "inspect", Fixture: func(s *Sandbox) error {
		root, home = s.Root, s.Home
		if resolved, err := filepath.EvalSymlinks(s.Root); err != nil || resolved != s.Root {
			return errors.New("root is not canonical")
		}
		if !strings.HasPrefix(filepath.Base(s.Root), "lsh-bench-j-life-") || s.Binary != stub {
			return errors.New("unexpected root or binary " + s.Root)
		}
		return nil
	}}}})
	if result.Status != StatusCompleted || result.Commands != nil || root == "" || home != filepath.Join(root, "home") {
		t.Fatalf("result = %+v", result)
	}
	if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("sandbox root survived the journey: %v", err)
	}
	empty := newAccumulator().metrics("")
	if !reflect.DeepEqual(result.Metrics, empty) {
		t.Fatalf("metrics of a journey with no commands = %+v", result.Metrics)
	}
}

func TestContractB2EnvelopeString(t *testing.T) {
	for _, tt := range []struct {
		stdout string
		path   []string
		value  string
		ok     bool
	}{
		{` {"a":{"b":"x"}} `, []string{"a", "b"}, "x", true},
		{`{"a":""}`, []string{"a"}, "", true},
		{`"top"`, nil, "top", true},
		{`{"a":1}`, []string{"a"}, "", false},
		{`{"a":{"b":"x"}}`, []string{"a", "c"}, "", false},
		{`{"a":["x"]}`, []string{"a", "0"}, "", false},
		{`{"a":"x"} trailing`, []string{"a"}, "", false},
		{``, []string{"a"}, "", false},
	} {
		value, ok := envelopeString(tt.stdout, tt.path...)
		if value != tt.value || ok != tt.ok {
			t.Errorf("envelopeString(%q, %q) = %q %v", tt.stdout, tt.path, value, ok)
		}
	}
}

func TestContractB2DimensionRowsAndCells(t *testing.T) {
	rows := dimensionRows()
	labels, shorts := []string{}, []string{}
	for _, row := range rows {
		labels = append(labels, row.Label)
		shorts = append(shorts, shortLabel(row.Label))
		if (row.Unmeasured != nil) != (row.Label == "4e   dead_end") {
			t.Fatalf("Unmeasured set on %q", row.Label)
		}
	}
	wantLabels := []string{"1 human_prompts", "2 manual_tokens", "3 commands_to_completion", "4 blocks (total)", "4a   self_recovered", "4b   in_band", "4c   out_of_band", "4d   by_design", "4e   dead_end", "5 recovery_round_trips", "6 model_runs", "7 human_surface_bytes", "- git_subprocesses (info)"}
	wantShorts := []string{"prompt", "token", "cmds", "blk", "self", "in", "out", "design", "dead", "recov", "model", "stderrB", "git"}
	if !reflect.DeepEqual(labels, wantLabels) || !reflect.DeepEqual(shorts, wantShorts) {
		t.Fatalf("labels %q shorts %q", labels, shorts)
	}
	if rows[8].UnmeasuredNote != "n/a because no journey in this run declared a dead end; an unexercised 0 would read as a measured absence" {
		t.Fatalf("dead_end note = %q", rows[8].UnmeasuredNote)
	}
	if shortLabel("x") != "x" || shortLabel("9 other") != "git" {
		t.Fatal("shortLabel fallbacks")
	}
	set := MetricSet{HumanPrompts: measured(3), HumanSurfaceBytes: unobservable("n"), Blocks: BlockCounts{InBand: 2, DeadEnd: 1}, BlocksDerivation: "bd"}
	if value, present, derivation := rows[0].Value(set); value != 3 || !present || derivation != DerivedMeasured {
		t.Fatal("human_prompts value")
	}
	if value, present, derivation := rows[11].Value(set); value != 0 || present || derivation != DerivedUnobservable {
		t.Fatal("null value")
	}
	if value, present, derivation := rows[3].Value(set); value != 3 || !present || derivation != "bd" {
		t.Fatal("block total")
	}
	for status, want := range map[string]string{StatusUnsupported: "unsup", StatusFailed: "fail", StatusCompleted: "3", "weird": "3", "": "3"} {
		if got := cell(JourneyResult{Status: status, Metrics: set}, rows[0]); got != want {
			t.Errorf("cell(%q) = %q, want %q", status, got, want)
		}
	}
	if got := cell(JourneyResult{Status: StatusCompleted, Metrics: set}, rows[11]); got != "null" {
		t.Errorf("null cell = %q", got)
	}
	if optional(nil) != "null" || optional(contractB2Int(-2)) != "-2" || signed(nil) != "n/a" || signed(contractB2Int(0)) != "0" || signed(contractB2Int(5)) != "+5" || signed(contractB2Int(-5)) != "-5" {
		t.Fatal("optional/signed")
	}
	if shapeMeaning(ByDesignWorldAction) != "the exit is an action in the world, not a command" || shapeMeaning("x") != "unrecognised shape" {
		t.Fatal("shapeMeaning")
	}
	if !deadEndUnexercised(Results{}) || deadEndUnexercised(Results{Journeys: []JourneyResult{{Commands: []CommandRecord{{DeadEnd: &DeadEndOutcome{}}}}}}) {
		t.Fatal("deadEndUnexercised")
	}
}

func TestContractB2RenderTable(t *testing.T) {
	var buffer bytes.Buffer
	renderTable(&buffer, nil)
	renderTable(&buffer, [][]string{{"a", "bbb", "c"}, {"long", "", "x"}, {"z", "y", ""}, {"short"}})
	// Widths come from every row, including a short one; trailing blanks
	// are trimmed.
	want := "  a      bbb  c\n" +
		"  -----  ---  -\n" +
		"  long        x\n" +
		"  z      y\n" +
		"  short\n"
	if buffer.String() != want {
		t.Fatalf("renderTable =\n%q\nwant\n%q", buffer.String(), want)
	}
}

func contractB2ReportResults() Results {
	git := 4
	journeys := []JourneyResult{
		{ID: "j1", Status: StatusCompleted, Metrics: MetricSet{
			HumanPrompts: measured(0), ManualTokens: measured(1), CommandsToCompletion: measured(3),
			Blocks: BlockCounts{OutOfBand: 1, ByDesign: 1}, BlocksDerivation: DerivedMeasured,
			RecoveryRoundTrips: measured(2), ModelRuns: proxy(1, "pn"), HumanSurfaceBytes: unobservable("u"), GitSubprocesses: measured(git),
		}, Commands: []CommandRecord{
			{Sequence: 1, Step: "start", Block: BlockOutOfBand, Message: "refused"},
			{Sequence: 2, Step: "ok"},
			{Sequence: 3, Step: "gate", Block: BlockByDesign, Message: "ask a human", ByDesign: &ByDesignOutcome{Shape: ByDesignHumanAuthority, NextAction: "ask a human", Applied: true}},
			{Sequence: 4, Step: "stale", ByDesign: &ByDesignOutcome{Shape: "odd", NextAction: "x", Reason: "the invocation did not block, so there was nothing to exempt"}},
			{Sequence: 5, Step: "dead", DeadEnd: &DeadEndOutcome{Reason: "the flow continued with no extra command"}, Block: BlockSelfRecovered, Message: "m"},
		}},
		{ID: "j2-long-name", Axis: "zeta", Status: StatusUnsupported, UnsupportedSteps: []string{"s (verb not present: x)"}},
		{ID: "j3", Status: StatusFailed, FailureReason: "boom"},
	}
	results := Results{Schema: ResultsSchema, Mode: ModeDriven, Binary: "/bin/lsh", BinaryVersion: "lsh 1", Journeys: journeys, CoreJourneys: 2,
		Axes:  []AxisRecord{{Name: "zeta", Title: "Zeta", BlackBox: false, Properties: []string{"p1", "p2"}, JourneyIDs: []string{"j2-long-name"}}},
		Notes: []string{"first note", "second"}}
	results.Totals, results.JourneysCounted, results.JourneysUnsupported, results.JourneysFailed = aggregate(journeys)
	return results
}

func contractB2CompareBefore() Results {
	return Results{Mode: ModeDriven, Binary: "/before", Journeys: []JourneyResult{
		{ID: "a", Status: StatusCompleted, Metrics: MetricSet{HumanPrompts: measured(2), CommandsToCompletion: measured(5), ModelRuns: proxy(1, "n"), HumanSurfaceBytes: measured(10), GitSubprocesses: measured(1), ManualTokens: measured(0), RecoveryRoundTrips: measured(0), Blocks: BlockCounts{InBand: 1}, BlocksDerivation: DerivedMeasured}},
		{ID: "b", Status: StatusCompleted},
		{ID: "c", Status: StatusCompleted},
	}}
}

func contractB2CompareAfter() Results {
	return Results{Mode: ModeDriven, Binary: "/after", Journeys: []JourneyResult{
		{ID: "d", Status: StatusCompleted},
		{ID: "a", Status: StatusCompleted, Metrics: MetricSet{HumanPrompts: measured(1), CommandsToCompletion: measured(7), ModelRuns: measured(1), HumanSurfaceBytes: unobservable("u"), GitSubprocesses: measured(1), ManualTokens: measured(0), RecoveryRoundTrips: measured(1), Blocks: BlockCounts{OutOfBand: 2}, BlocksDerivation: DerivedMeasured}},
		{ID: "c", Status: StatusUnsupported},
	}}
}

func contractB2MinimalResults() Results {
	journeys := []JourneyResult{{ID: "only", Status: StatusCompleted, Metrics: newAccumulator().metrics("")}}
	results := Results{Mode: ModeDriven, Binary: "/b", Journeys: journeys, CoreJourneys: 1}
	results.Totals, results.JourneysCounted, results.JourneysUnsupported, results.JourneysFailed = aggregate(journeys)
	return results
}

// Golden texts below use %BQ% for a backquote.

const contractB2GoldenRun = `lsh-bench — driven mode
binary : /bin/lsh
version: lsh 1
journeys: 1 completed, 1 unsupported, 1 failed
corpus  : 2 core journeys, black-box (the harness drives the binary and nothing else)
axis    : zeta — 1 journeys, NOT black-box

  journey                 status       prompt  token  cmds   blk    self   in     out    design  dead   recov  model  stderrB  git    axis
  ----------------------  -----------  ------  -----  -----  -----  -----  -----  -----  ------  -----  -----  -----  -------  -----  ----
  j1                      completed    0       1      3      2      0      0      1      1       0      2      1      null     4      core
  j2-long-name            unsupported  unsup   unsup  unsup  unsup  unsup  unsup  unsup  unsup   unsup  unsup  unsup  unsup    unsup  zeta
  j3                      failed       fail    fail   fail   fail   fail   fail   fail   fail    fail   fail   fail   fail     fail   core
  TOTAL (completed only)               0       1      3      2      0      0      1      1       0      2      1      null     4

Dimension legend
  1 human_prompts            measured
  2 manual_tokens            measured
  3 commands_to_completion   measured
  4 blocks (total)           measured
  4a   self_recovered        measured
  4b   in_band               measured
  4c   out_of_band           measured
  4d   by_design             measured
  4e   dead_end              measured
  5 recovery_round_trips     measured
  6 model_runs               proxy
  7 human_surface_bytes      unobservable
  - git_subprocesses (info)  measured

Blocks and unsupported steps
  j1 (completed)
      out_of_band   start
                    refused
      by_design     gate
                    ask a human
      self_recovered dead
                    m
  j2-long-name (unsupported)
      unsupported: s (verb not present: x)
  j3 (failed)
      failed: boom

By-design blocks (declared exemptions from out_of_band)
  Each one is a block the corpus declares CORRECT: a refusal for which no
  runnable command can honestly exist, because naming one would name a dead
  end. They are counted in %BQ%4d by_design%BQ% instead of %BQ%4c out_of_band%BQ%; they
  are still blocks and still inside the block total. The exemption costs a
  shape from a closed vocabulary and an exact quote of the product's own
  next-action text, verified present in the bytes it emitted. Read the quote:
  if it no longer tells the operator what to do, this is a defect wearing an
  exemption, and that is the failure mode this class introduces.
    j1  gate
        shape: human-authority (the block is a human decision by design)
        verified next action: "ask a human"
  Declared but NOT applied — stale declarations, counted as the class they
  really are. A declaration is a claim about what the product prints, and
  these claims failed:
    j1  stale
        counted as: not a block
        reason: the invocation did not block, so there was nothing to exempt

Dead-end declarations
    j1  dead
        STALE, counted as: self_recovered
        reason: the flow continued with no extra command

Opt-in axes in this run
  The core corpus above is black-box: it drives the binary through the process
  boundary and touches nothing else, which is what lets it measure any build.
  An axis is opt-in because it does not. Each one declares what it costs.

    zeta — Zeta
      property: NOT black-box
      - p1
      - p2
      journeys: j2-long-name

note: first note

note: second
`

const contractB2GoldenMinimal = `lsh-bench — driven mode
binary : /b
journeys: 1 completed, 0 unsupported, 0 failed
corpus  : 1 core journeys, black-box (the harness drives the binary and nothing else)
axes    : none selected (none registered in this build; add one with --axis)

  journey                 status     prompt  token  cmds  blk  self  in  out  design  dead  recov  model  stderrB  git
  ----------------------  ---------  ------  -----  ----  ---  ----  --  ---  ------  ----  -----  -----  -------  ----
  only                    completed  0       0      0     0    0     0   0    0       n/a   0      0      0        null
  TOTAL (completed only)             0       0      0     0    0     0   0    0       n/a   0      0      0        null

Dimension legend
  1 human_prompts            measured
  2 manual_tokens            measured
  3 commands_to_completion   measured
  4 blocks (total)           measured
  4a   self_recovered        measured
  4b   in_band               measured
  4c   out_of_band           measured
  4d   by_design             measured
  4e   dead_end              measured; n/a because no journey in this run declared a dead end; an unexercised 0 would read as a measured absence
  5 recovery_round_trips     measured
  6 model_runs               measured
  7 human_surface_bytes      measured
  - git_subprocesses (info)  unobservable
`

const contractB2GoldenCompareText = `lsh-bench comparison — driven mode
before: /before
after : /after
comparable journeys (completed in both): 1
excluded from the totals: c, d

  dimension                  before  after  delta  derivation
  -------------------------  ------  -----  -----  ----------
  1 human_prompts            2       1      -1     measured
  2 manual_tokens            0       0      0      measured
  3 commands_to_completion   5       7      +2     measured
  4 blocks (total)           1       2      +1     measured
  4a   self_recovered        0       0      0      measured
  4b   in_band               1       0      -1     measured
  4c   out_of_band           0       2      +2     measured
  4d   by_design             0       0      0      measured
  4e   dead_end              0       0      0      measured
  5 recovery_round_trips     0       1      +1     measured
  6 model_runs               1       1      0      proxy
  7 human_surface_bytes      10      null   n/a    measured
  - git_subprocesses (info)  1       1      0      measured

Per-journey breakdown (before -> after)
  journey  status                  prompt          token           cmds            blk          self         in           out          design       dead         recov           model           stderrB         git
  -------  ----------------------  --------------  --------------  --------------  -----------  -----------  -----------  -----------  -----------  -----------  --------------  --------------  --------------  --------------
  a        completed->completed    2 -> 1          0 -> 0          5 -> 7          1 -> 2       0 -> 0       1 -> 0       0 -> 2       0 -> 0       0 -> 0       0 -> 1          1 -> 1          10 -> null      1 -> 1
  b        completed->absent       null -> absent  null -> absent  null -> absent  0 -> absent  0 -> absent  0 -> absent  0 -> absent  0 -> absent  0 -> absent  null -> absent  null -> absent  null -> absent  null -> absent
  c        completed->unsupported  null -> unsup   null -> unsup   null -> unsup   0 -> unsup   0 -> unsup   0 -> unsup   0 -> unsup   0 -> unsup   0 -> unsup   null -> unsup   null -> unsup   null -> unsup   null -> unsup
  d        absent->completed       absent -> null  absent -> null  absent -> null  absent -> 0  absent -> 0  absent -> 0  absent -> 0  absent -> 0  absent -> 0  absent -> null  absent -> null  absent -> null  absent -> null

note: Dimension totals cover only the journeys that completed in BOTH runs; summing different populations would produce a meaningless delta.

note: No composite friction score is emitted: a single number can improve while dead ends increase.

note: %BQ%unsup%BQ% means the binary lacks that CLI surface. It is never counted as 0 and never included in totals.
`

const contractB2GoldenCompareJSON = `{
  "schema": "lsh-bench.comparison/v1",
  "mode": "driven",
  "before": "/before",
  "after": "/after",
  "comparable_journeys": [
    "a"
  ],
  "excluded_journeys": [
    "c",
    "d"
  ],
  "dimensions": [
    {
      "dimension": "1 human_prompts",
      "before": 2,
      "after": 1,
      "delta": -1,
      "derivation": "measured"
    },
    {
      "dimension": "2 manual_tokens",
      "before": 0,
      "after": 0,
      "delta": 0,
      "derivation": "measured"
    },
    {
      "dimension": "3 commands_to_completion",
      "before": 5,
      "after": 7,
      "delta": 2,
      "derivation": "measured"
    },
    {
      "dimension": "4 blocks (total)",
      "before": 1,
      "after": 2,
      "delta": 1,
      "derivation": "measured"
    },
    {
      "dimension": "4a   self_recovered",
      "before": 0,
      "after": 0,
      "delta": 0,
      "derivation": "measured"
    },
    {
      "dimension": "4b   in_band",
      "before": 1,
      "after": 0,
      "delta": -1,
      "derivation": "measured"
    },
    {
      "dimension": "4c   out_of_band",
      "before": 0,
      "after": 2,
      "delta": 2,
      "derivation": "measured"
    },
    {
      "dimension": "4d   by_design",
      "before": 0,
      "after": 0,
      "delta": 0,
      "derivation": "measured"
    },
    {
      "dimension": "4e   dead_end",
      "before": 0,
      "after": 0,
      "delta": 0,
      "derivation": "measured"
    },
    {
      "dimension": "5 recovery_round_trips",
      "before": 0,
      "after": 1,
      "delta": 1,
      "derivation": "measured"
    },
    {
      "dimension": "6 model_runs",
      "before": 1,
      "after": 1,
      "delta": 0,
      "derivation": "proxy"
    },
    {
      "dimension": "7 human_surface_bytes",
      "before": 10,
      "after": null,
      "delta": null,
      "derivation": "measured"
    },
    {
      "dimension": "- git_subprocesses (info)",
      "before": 1,
      "after": 1,
      "delta": 0,
      "derivation": "measured"
    }
  ],
  "journeys": [
    {
      "id": "a",
      "before_status": "completed",
      "after_status": "completed",
      "cells": {
        "- git_subprocesses (info)": "1 -\u003e 1",
        "1 human_prompts": "2 -\u003e 1",
        "2 manual_tokens": "0 -\u003e 0",
        "3 commands_to_completion": "5 -\u003e 7",
        "4 blocks (total)": "1 -\u003e 2",
        "4a   self_recovered": "0 -\u003e 0",
        "4b   in_band": "1 -\u003e 0",
        "4c   out_of_band": "0 -\u003e 2",
        "4d   by_design": "0 -\u003e 0",
        "4e   dead_end": "0 -\u003e 0",
        "5 recovery_round_trips": "0 -\u003e 1",
        "6 model_runs": "1 -\u003e 1",
        "7 human_surface_bytes": "10 -\u003e null"
      }
    },
    {
      "id": "b",
      "before_status": "completed",
      "after_status": "absent",
      "cells": {
        "- git_subprocesses (info)": "null -\u003e absent",
        "1 human_prompts": "null -\u003e absent",
        "2 manual_tokens": "null -\u003e absent",
        "3 commands_to_completion": "null -\u003e absent",
        "4 blocks (total)": "0 -\u003e absent",
        "4a   self_recovered": "0 -\u003e absent",
        "4b   in_band": "0 -\u003e absent",
        "4c   out_of_band": "0 -\u003e absent",
        "4d   by_design": "0 -\u003e absent",
        "4e   dead_end": "0 -\u003e absent",
        "5 recovery_round_trips": "null -\u003e absent",
        "6 model_runs": "null -\u003e absent",
        "7 human_surface_bytes": "null -\u003e absent"
      }
    },
    {
      "id": "c",
      "before_status": "completed",
      "after_status": "unsupported",
      "cells": {
        "- git_subprocesses (info)": "null -\u003e unsup",
        "1 human_prompts": "null -\u003e unsup",
        "2 manual_tokens": "null -\u003e unsup",
        "3 commands_to_completion": "null -\u003e unsup",
        "4 blocks (total)": "0 -\u003e unsup",
        "4a   self_recovered": "0 -\u003e unsup",
        "4b   in_band": "0 -\u003e unsup",
        "4c   out_of_band": "0 -\u003e unsup",
        "4d   by_design": "0 -\u003e unsup",
        "4e   dead_end": "0 -\u003e unsup",
        "5 recovery_round_trips": "null -\u003e unsup",
        "6 model_runs": "null -\u003e unsup",
        "7 human_surface_bytes": "null -\u003e unsup"
      }
    },
    {
      "id": "d",
      "before_status": "absent",
      "after_status": "completed",
      "cells": {
        "- git_subprocesses (info)": "absent -\u003e null",
        "1 human_prompts": "absent -\u003e null",
        "2 manual_tokens": "absent -\u003e null",
        "3 commands_to_completion": "absent -\u003e null",
        "4 blocks (total)": "absent -\u003e 0",
        "4a   self_recovered": "absent -\u003e 0",
        "4b   in_band": "absent -\u003e 0",
        "4c   out_of_band": "absent -\u003e 0",
        "4d   by_design": "absent -\u003e 0",
        "4e   dead_end": "absent -\u003e 0",
        "5 recovery_round_trips": "absent -\u003e null",
        "6 model_runs": "absent -\u003e null",
        "7 human_surface_bytes": "absent -\u003e null"
      }
    }
  ],
  "notes": [
    "Dimension totals cover only the journeys that completed in BOTH runs; summing different populations would produce a meaningless delta.",
    "No composite friction score is emitted: a single number can improve while dead ends increase.",
    "%BQ%unsup%BQ% means the binary lacks that CLI surface. It is never counted as 0 and never included in totals."
  ]
}
`

func contractB2Golden(text string) string { return strings.ReplaceAll(text, "%BQ%", "`") }

// TestContractB2RunReportGolden pins the whole run report: header,
// provenance, the table with its axis column, the legend, the blocks,
// by-design, dead-end and axis sections, and the notes.
func TestContractB2RunReportGolden(t *testing.T) {
	contractB2WithAxes(t, nil)
	if got := contractB2Report(contractB2ReportResults()); got != contractB2Golden(contractB2GoldenRun) {
		t.Fatalf("run report =\n%s\nwant\n%s", got, contractB2Golden(contractB2GoldenRun))
	}
	if got := contractB2Report(contractB2MinimalResults()); got != contractB2Golden(contractB2GoldenMinimal) {
		t.Fatalf("minimal run report =\n%s\nwant\n%s", got, contractB2Golden(contractB2GoldenMinimal))
	}
	// Provenance names the axes registered in this build, sorted, when none
	// was selected; observed mode prints no provenance at all.
	contractB2WithAxes(t, []Axis{{Name: "beta"}, {Name: "alpha"}})
	got := contractB2Report(contractB2MinimalResults())
	if !strings.Contains(got, "\naxes    : none selected (available: alpha, beta; add one with --axis)\n\n") {
		t.Fatalf("provenance with registered axes:\n%s", got)
	}
	observed := contractB2MinimalResults()
	observed.Mode = ModeObserved
	observed.BinaryVersion = ""
	got = contractB2Report(observed)
	if !strings.HasPrefix(got, "lsh-bench — observed mode\nbinary : /b\njourneys: 1 completed, 0 unsupported, 0 failed\n\n  journey ") {
		t.Fatalf("observed header:\n%s", got)
	}
}

func TestContractB2CompareGolden(t *testing.T) {
	report := buildComparison(contractB2CompareBefore(), contractB2CompareAfter())
	if got := contractB2Indented(t, report); got != contractB2Golden(contractB2GoldenCompareJSON) {
		t.Fatalf("comparison JSON =\n%s", got)
	}
	var buffer bytes.Buffer
	writeCompareReport(&buffer, report)
	if buffer.String() != contractB2Golden(contractB2GoldenCompareText) {
		t.Fatalf("comparison text =\n%s", buffer.String())
	}
	// Two empty runs: every dimension compares measured zeros, nothing is
	// comparable, and the lists that have no omitempty print null.
	empty := buildComparison(Results{Mode: "m", Binary: "x"}, Results{Mode: "other", Binary: "y"})
	encoded := contractB2Indented(t, empty)
	if empty.Mode != "m" || !strings.Contains(encoded, "\"comparable_journeys\": null,\n  \"dimensions\": [") ||
		strings.Contains(encoded, "excluded_journeys") || !strings.Contains(encoded, "\"journeys\": null,\n  \"notes\": [") || len(empty.Dimensions) != 13 {
		t.Fatalf("empty comparison =\n%s", encoded)
	}
	for _, row := range empty.Dimensions {
		if row.Before == nil || *row.Before != 0 || row.Delta == nil || *row.Delta != 0 || row.Derivation != DerivedMeasured {
			t.Fatalf("empty row = %+v", row)
		}
	}
	buffer.Reset()
	writeCompareReport(&buffer, empty)
	if !strings.HasPrefix(buffer.String(), "lsh-bench comparison — m mode\nbefore: x\nafter : y\ncomparable journeys (completed in both): 0\n\n  dimension ") {
		t.Fatalf("empty comparison text:\n%s", buffer.String())
	}
}
