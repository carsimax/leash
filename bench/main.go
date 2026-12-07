// Command lsh-bench measures the friction of the lsh review lifecycle, either
// by driving a fixed journey corpus against a binary or by analysing a
// recorded agent session.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const b2UsageText = `lsh-bench — friction benchmark for the lsh review lifecycle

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

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch mode := os.Args[1]; mode {
	case "run":
		os.Exit(commandRun(os.Args[2:]))
	case "compare":
		os.Exit(commandCompare(os.Args[2:]))
	case "record":
		os.Exit(commandRecord(os.Args[2:]))
	case "analyze":
		os.Exit(commandAnalyze(os.Args[2:]))
	case "__shim":
		os.Exit(commandShim(os.Args[2:]))
	case "-h", "--help", "help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown mode %q\n\n", mode)
		usage()
		os.Exit(2)
	}
}

// usage prints the overview to stderr.
func usage() { fmt.Fprint(os.Stderr, b2UsageText) }

func commandRun(args []string) int { return commandRunWith(args, executable, Journeys) }

// commandRunWith is the driven mode, with the executable check and the core
// corpus injected.
func commandRunWith(args []string, isExecutable func(string) bool, journeys func() []Journey) int {
	flags := flag.NewFlagSet("run", flag.ExitOnError)
	binary := flags.String("binary", "", "path to the lsh binary to drive")
	out := flags.String("out", "results.json", "where to write the machine-readable results")
	only := flags.String("only", "", "comma-separated journey ids to run (default: all)")
	axisFlag := flags.String("axis", "", "comma-separated opt-in axes to add to the core corpus, or `all` (default: none). Registered: "+strings.Join(axisNames(), ", "))
	_ = flags.Parse(args)

	if strings.TrimSpace(*binary) == "" {
		fmt.Fprintln(os.Stderr, "run requires --binary")
		return 2
	}
	resolved, err := filepath.Abs(*binary)
	if err != nil || !isExecutable(resolved) {
		fmt.Fprintf(os.Stderr, "cannot execute binary %q\n", *binary)
		return 2
	}
	axes, err := selectAxes(*axisFlag)
	if err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		return 2
	}

	// Validate the whole planned corpus before anything runs.
	core := journeys()
	if err := validateAxes(axes, core); err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		return 2
	}
	planned := append([]Journey{}, core...)
	for _, axis := range axes {
		planned = append(planned, axis.Journeys()...)
	}
	if err := validateCorpus(planned); err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		return 2
	}

	requested := requestedJourneyIDs(*only)
	selected := map[string]bool{}
	for _, id := range requested {
		selected[id] = true
	}
	resolvedIDs := []string{}
	for _, journey := range planned {
		if selected[journey.ID] {
			resolvedIDs = append(resolvedIDs, journey.ID)
		}
	}
	wanted := func(id string) bool { return len(requested) == 0 || selected[id] }

	results := Results{Schema: ResultsSchema, Mode: ModeDriven, Binary: resolved, BinaryVersion: binaryVersion(resolved)}

	if len(requested) > 0 && len(resolvedIDs) == 0 {
		results.RequestedSelectors = requested
		results.ResolvedIDs = &resolvedIDs
		results.RunStatus = "failed"
		results.FailureReason = "empty_selected_population"
		if err := writeJSON(*out, results); err != nil {
			fmt.Fprintf(os.Stderr, "write results: %v\n", err)
			return 1
		}
		fmt.Fprintln(os.Stderr, "no journeys matched --only selectors: "+strings.Join(requested, ", "))
		return runExitCode(results)
	}

	runOne := func(journey Journey, axis string) {
		fmt.Fprintf(os.Stderr, "running %s ...\n", journey.ID)
		result := runJourney(resolved, journey)
		result.Axis = axis
		results.Journeys = append(results.Journeys, result)
	}
	for _, journey := range core {
		if wanted(journey.ID) {
			runOne(journey, "")
			results.CoreJourneys++
		}
	}
	for _, axis := range axes {
		var contributed []Journey
		for _, journey := range axis.Journeys() {
			if wanted(journey.ID) {
				runOne(journey, axis.Name)
				contributed = append(contributed, journey)
			}
		}
		results.Axes = append(results.Axes, axisRecord(axis, contributed))
	}

	sortJourneys(results.Journeys)
	results.Totals, results.JourneysCounted, results.JourneysUnsupported, results.JourneysFailed = aggregate(results.Journeys)
	results.Notes = []string{
		"Driven mode: every journey ran in a fresh temp dir with its own HOME, XDG_*, throwaway git repo and local bare remote.",
		"That HOME is a fresh install, so receipt-driven development defaults to ON without persisting a preference. Every journey declares its own precondition: one that reviews explicitly enables it first through `lsh review mode enable --scope global`, uncounted; one whose subject is the switch leaves the mode untouched.",
		"Reviewer results were synthesized from the binary's own collect envelope. No model was called.",
		"No wall-clock timing is measured or reported.",
		"by_design is a carve-out from out_of_band, not a subtraction from it: those blocks are still blocks and still in the total. Every one is listed with its declared shape and the verified quote of the product's own next-action text.",
	}

	if err := writeJSON(*out, results); err != nil {
		fmt.Fprintf(os.Stderr, "write results: %v\n", err)
		return 1
	}
	writeRunReport(os.Stdout, results)
	fmt.Fprintf(os.Stderr, "\nwrote %s\n", *out)
	if runExitCode(results) != 0 {
		fmt.Fprintf(os.Stderr, "%d journey(s) FAILED: the run measured nothing for those rows, so it exits nonzero rather than letting a gate read it as success. The results file above still holds everything that was observed.\n", results.JourneysFailed)
		return 1
	}
	return 0
}

// requestedJourneyIDs splits an --only value into its non-empty selectors.
func requestedJourneyIDs(value string) []string {
	ids := []string{}
	for _, part := range strings.Split(value, ",") {
		if id := strings.TrimSpace(part); id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

// runExitCode fails closed: a failed run or any failed journey exits 1.
func runExitCode(results Results) int {
	if results.RunStatus == "failed" || results.JourneysFailed > 0 {
		return 1
	}
	return 0
}

// executable reports whether path is a file with any execute bit set.
func executable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir() && info.Mode()&0o111 != 0
}

// binaryVersion is the trimmed stdout of `<path> --version`, or "".
func binaryVersion(path string) string {
	output, err := exec.Command(path, "--version").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(output))
}

func commandRecord(args []string) int {
	flags := flag.NewFlagSet("record", flag.ExitOnError)
	binary := flags.String("binary", "", "path to the real lsh binary the shim delegates to")
	out := flags.String("out", "session.jsonl", "where the shim appends recorded invocations")
	_ = flags.Parse(args)
	if strings.TrimSpace(*binary) == "" {
		fmt.Fprintln(os.Stderr, "record requires --binary")
		return 2
	}
	if err := setupRecording(*binary, *out); err != nil {
		fmt.Fprintf(os.Stderr, "record: %v\n", err)
		return 1
	}
	return 0
}

// commandShim is the hidden entry point the recording shim calls.
func commandShim(args []string) int {
	var realBinary, logPath string
	forwarded := []string{}
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--real":
			if i+1 < len(args) {
				i++
				realBinary = args[i]
			}
		case "--log":
			if i+1 < len(args) {
				i++
				logPath = args[i]
			}
		case "--":
			forwarded = append(forwarded, args[i+1:]...)
			i = len(args)
		}
	}
	if realBinary == "" || logPath == "" {
		fmt.Fprintln(os.Stderr, "lsh-bench shim: missing --real or --log")
		return 126
	}
	return runShim(realBinary, logPath, forwarded)
}

func commandAnalyze(args []string) int {
	flags := flag.NewFlagSet("analyze", flag.ExitOnError)
	session := flags.String("session", "", "recorded session JSONL")
	out := flags.String("out", "results-observed.json", "where to write the machine-readable results")
	_ = flags.Parse(args)
	if strings.TrimSpace(*session) == "" {
		fmt.Fprintln(os.Stderr, "analyze requires --session")
		return 2
	}
	records, err := readSession(*session)
	if err != nil {
		fmt.Fprintf(os.Stderr, "analyze: %v\n", err)
		return 1
	}
	results := Results{
		Schema:   ResultsSchema,
		Mode:     ModeObserved,
		Binary:   *session,
		Journeys: []JourneyResult{analyzeSession(records)},
	}
	results.Totals, results.JourneysCounted, results.JourneysUnsupported, results.JourneysFailed = aggregate(results.Journeys)
	results.Notes = []string{
		"Observed mode: dimensions are computed from what a real agent session actually invoked.",
		"model_runs is a PROXY here, not a measurement: the agent's model calls never cross the process boundary.",
		"human_prompts counts the consent-skipped notice, i.e. times the tool WOULD have asked; an agent session has no TTY.",
		"blocks and recovery_round_trips are exact: the invocation sequence is what happened.",
		"out_of_band counts every block whose output named no runnable command, including ones that are correct behaviour: a refusal while reviews are switched off, and the disabled/unmanaged delivery report that exits 0. Read each block's message before treating the count as a defect count.",
	}
	if err := writeJSON(*out, results); err != nil {
		fmt.Fprintf(os.Stderr, "write results: %v\n", err)
		return 1
	}
	writeRunReport(os.Stdout, results)
	fmt.Fprintf(os.Stderr, "\nwrote %s\n", *out)
	return 0
}

func commandCompare(args []string) int {
	flags := flag.NewFlagSet("compare", flag.ExitOnError)
	beforePath := flags.String("before", "", "results JSON from the before binary")
	afterPath := flags.String("after", "", "results JSON from the after binary")
	out := flags.String("out", "", "optional machine-readable comparison JSON")
	_ = flags.Parse(args)
	if strings.TrimSpace(*beforePath) == "" || strings.TrimSpace(*afterPath) == "" {
		fmt.Fprintln(os.Stderr, "compare requires --before and --after")
		return 2
	}
	before, err := readResults(*beforePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "compare: %v\n", err)
		return 1
	}
	after, err := readResults(*afterPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "compare: %v\n", err)
		return 1
	}
	if before.Mode != after.Mode {
		fmt.Fprintf(os.Stderr, "refusing to compare %s mode against %s mode: they measure different populations.\n", before.Mode, after.Mode)
		fmt.Fprintln(os.Stderr, "A driven run executes a fixed corpus; an observed run captures whatever one agent happened to do.")
		fmt.Fprintln(os.Stderr, "Compare driven against driven, or observed against observed.")
		return 2
	}
	report := buildComparison(before, after)
	if strings.TrimSpace(*out) != "" {
		if err := writeJSON(*out, report); err != nil {
			fmt.Fprintf(os.Stderr, "write comparison: %v\n", err)
			return 1
		}
	}
	writeCompareReport(os.Stdout, report)
	return 0
}

// readResults loads a results file and insists it names its mode.
func readResults(path string) (Results, error) {
	var results Results
	content, err := os.ReadFile(path)
	if err != nil {
		return results, err
	}
	if err := json.Unmarshal(content, &results); err != nil {
		return results, fmt.Errorf("%s: %w", path, err)
	}
	if results.Mode == "" {
		return results, fmt.Errorf("%s: results carry no mode", path)
	}
	return results, nil
}

// writeJSON writes value as indented JSON with a trailing newline.
func writeJSON(path string, value any) error {
	encoded, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(encoded, '\n'), 0o644)
}
