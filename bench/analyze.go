package main

import "strings"

const b1ObservedModelRunNote = "NOT a measurement: the agent's model calls never cross the process boundary. This counts `review capture-result` invocations (one per lens run, plus recaptures) as a stand-in."

// analyzeSession runs a recorded session through the same classifier and
// accumulator as driven mode. An observed session never fails.
func analyzeSession(records []SessionRecord) JourneyResult {
	result := JourneyResult{
		ID:     "observed-session",
		Title:  "Observed agent session",
		Source: "recorded through the lsh-bench shim",
		Status: StatusCompleted,
	}
	tally := newAccumulator()
	for _, session := range records {
		o := Observation{
			Args:           session.Argv,
			ExitCode:       session.ExitCode,
			Stdout:         session.Stdout,
			Stderr:         session.Stderr,
			StdoutCaptured: session.StdoutCaptured,
			StderrCaptured: session.StderrCaptured,
		}
		step := joinArgs(session.Argv)
		record := tally.observe(step, o, session.GitCalls, false)
		tally.records = append(tally.records, record)
		result.Commands = append(result.Commands, record)
		if record.Unsupported {
			result.UnsupportedSteps = append(result.UnsupportedSteps, step)
		}
	}
	result.Metrics = tally.metrics(b1ObservedModelRunNote)
	return result
}

// joinArgs joins argv with single spaces, keeping empty arguments.
func joinArgs(args []string) string {
	return strings.Join(args, " ")
}
