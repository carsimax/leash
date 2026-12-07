package main

import "testing"

const t1ConsentNotice = "lsh reviewed this change without asking, because this session has no terminal to answer on.\n"

// t1Value returns a dimension's value, failing on null.
func t1Value(t *testing.T, name string, dimension Dimension) int {
	t.Helper()
	if dimension.Value == nil {
		t.Fatalf("%s is null, want a value", name)
	}
	return *dimension.Value
}

// t1ExpectMeasured checks a measured, non-null dimension value.
func t1ExpectMeasured(t *testing.T, name string, dimension Dimension, want int) {
	t.Helper()
	if got := t1Value(t, name, dimension); got != want {
		t.Errorf("%s = %d, want %d", name, got, want)
	}
	if dimension.Derivation != DerivedMeasured {
		t.Errorf("%s derivation = %q, want %q", name, dimension.Derivation, DerivedMeasured)
	}
}

// t1Captured is an observation with both streams captured.
func t1Captured(exit int, stdout, stderr string, args ...string) Observation {
	return Observation{Args: args, ExitCode: exit, Stdout: stdout, Stderr: stderr, StdoutCaptured: true, StderrCaptured: true}
}

func TestAccumulatorCountsEveryDimension(t *testing.T) {
	finalizeRefusal := "Error: review finalize requires all 4 original reviewer result(s)\n"
	stuck := "Error: still stuck\n"
	gitCalls := 3

	tally := newAccumulator()
	calls := []struct {
		observation Observation
		git         *int
	}{
		{t1Captured(0, `{"state":"reviewing"}`, t1ConsentNotice, "review", "start"), &gitCalls},
		{t1Captured(0, `{"admission_decision":"completed"}`, "", "review", "capture-result", "--lens", "review-risk", "--input", "r.json"), nil},
		{t1Captured(1, "", finalizeRefusal, "review", "finalize"), nil},
		{t1Captured(1, "", stuck, "review", "status"), nil},
		{t1Captured(0, `{"state":"approved"}`, "", "review", "finalize", "--captured-results=true"), nil},
		{t1Captured(0, `{"operation":"review/abandon"}`, "", "review", "abandon", "--maintainer-authorization", "schema\nlineage=x"), nil},
	}
	for _, call := range calls {
		record := tally.observe(joinArgs(call.observation.Args), call.observation, call.git, false)
		tally.records = append(tally.records, record)
	}
	set := tally.metrics("")

	t1ExpectMeasured(t, "human_prompts", set.HumanPrompts, 1)
	t1ExpectMeasured(t, "manual_tokens", set.ManualTokens, 1)
	t1ExpectMeasured(t, "commands_to_completion", set.CommandsToCompletion, 6)
	t1ExpectMeasured(t, "model_runs", set.ModelRuns, 1)
	t1ExpectMeasured(t, "git_subprocesses", set.GitSubprocesses, 3)
	// Calls 4 and 5 were spent recovering from the block at call 3.
	t1ExpectMeasured(t, "recovery_round_trips", set.RecoveryRoundTrips, 2)
	t1ExpectMeasured(t, "human_surface_bytes", set.HumanSurfaceBytes, len(t1ConsentNotice)+len(finalizeRefusal)+len(stuck))
	if set.Blocks.Total() != 2 || set.Blocks.OutOfBand != 2 {
		t.Errorf("blocks = %+v, want total 2, both out_of_band", set.Blocks)
	}
	if set.BlocksDerivation != DerivedMeasured {
		t.Errorf("blocks derivation = %q, want %q", set.BlocksDerivation, DerivedMeasured)
	}
}

func TestAggregateExcludesUnsupportedAndFailedJourneys(t *testing.T) {
	journeys := []JourneyResult{
		{ID: "a", Status: StatusCompleted, Metrics: MetricSet{
			HumanPrompts: measured(2), ManualTokens: measured(1), CommandsToCompletion: measured(9),
			Blocks:             BlockCounts{InBand: 1, OutOfBand: 2},
			RecoveryRoundTrips: measured(3), ModelRuns: measured(4), HumanSurfaceBytes: measured(500), GitSubprocesses: measured(10),
		}},
		{ID: "b", Status: StatusUnsupported, Metrics: MetricSet{
			HumanPrompts: measured(99), ManualTokens: measured(99), CommandsToCompletion: measured(99),
			Blocks:             BlockCounts{DeadEnd: 99},
			RecoveryRoundTrips: measured(99), ModelRuns: measured(99), HumanSurfaceBytes: measured(99), GitSubprocesses: measured(99),
		}},
		{ID: "c", Status: StatusFailed},
		{ID: "d", Status: StatusCompleted, Metrics: MetricSet{
			HumanPrompts: measured(1), ManualTokens: measured(0), CommandsToCompletion: measured(3),
			Blocks:             BlockCounts{OutOfBand: 1},
			RecoveryRoundTrips: measured(0), ModelRuns: measured(1), HumanSurfaceBytes: measured(100), GitSubprocesses: measured(5),
		}},
	}
	totals, counted, unsupported, failed := aggregate(journeys)
	if counted != 2 || unsupported != 1 || failed != 1 {
		t.Errorf("counted, unsupported, failed = %d, %d, %d; want 2, 1, 1", counted, unsupported, failed)
	}
	t1ExpectMeasured(t, "human_prompts", totals.HumanPrompts, 3)
	t1ExpectMeasured(t, "manual_tokens", totals.ManualTokens, 1)
	t1ExpectMeasured(t, "commands_to_completion", totals.CommandsToCompletion, 12)
	t1ExpectMeasured(t, "recovery_round_trips", totals.RecoveryRoundTrips, 3)
	t1ExpectMeasured(t, "model_runs", totals.ModelRuns, 5)
	t1ExpectMeasured(t, "human_surface_bytes", totals.HumanSurfaceBytes, 600)
	t1ExpectMeasured(t, "git_subprocesses", totals.GitSubprocesses, 15)
	if totals.Blocks.Total() != 4 {
		t.Errorf("block total = %d, want 4", totals.Blocks.Total())
	}
	if totals.Blocks.DeadEnd != 0 {
		t.Errorf("dead_end = %d, want 0: the unsupported journey leaked into the totals", totals.Blocks.DeadEnd)
	}
}

func TestAnalyzeSessionUsesTheSameClassifier(t *testing.T) {
	records := []SessionRecord{
		{Argv: []string{"review", "start"}, ExitCode: 0, Stdout: `{"state":"reviewing"}`, Stderr: t1ConsentNotice, StdoutCaptured: true, StderrCaptured: true},
		{Argv: []string{"review", "finalize"}, ExitCode: 1, Stderr: "Error: capture it first with `lsh review capture-evidence`\n", StdoutCaptured: true, StderrCaptured: true},
		{Argv: []string{"review", "capture-result", "--input", "r.json"}, ExitCode: 0, Stdout: `{"admission_decision":"completed"}`, StdoutCaptured: true, StderrCaptured: true},
	}
	result := analyzeSession(records)
	set := result.Metrics
	if set.Blocks.InBand != 1 {
		t.Errorf("in_band blocks = %d, want 1", set.Blocks.InBand)
	}
	if got := t1Value(t, "human_prompts", set.HumanPrompts); got != 1 {
		t.Errorf("human_prompts = %d, want 1", got)
	}
	if got := t1Value(t, "commands_to_completion", set.CommandsToCompletion); got != 3 {
		t.Errorf("commands_to_completion = %d, want 3", got)
	}
	if set.ModelRuns.Derivation != DerivedProxy {
		t.Errorf("model_runs derivation = %q, want %q", set.ModelRuns.Derivation, DerivedProxy)
	}
	if got := t1Value(t, "model_runs", set.ModelRuns); got != 1 {
		t.Errorf("model_runs = %d, want 1", got)
	}
	if set.GitSubprocesses.Value != nil {
		t.Errorf("git_subprocesses = %d, want null", *set.GitSubprocesses.Value)
	}
}
