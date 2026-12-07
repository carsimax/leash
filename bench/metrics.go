package main

import (
	"sort"
	"strings"
)

// How a dimension's value was obtained.
const (
	DerivedMeasured     = "measured"
	DerivedProxy        = "proxy"
	DerivedUnobservable = "unobservable"
)

// Dimension is one friction number. A nil Value means it could not be
// observed; it is never reported as zero.
type Dimension struct {
	Value      *int   `json:"value"`
	Derivation string `json:"derivation"`
	Note       string `json:"note,omitempty"`
}

func measured(value int) Dimension {
	return Dimension{Value: &value, Derivation: DerivedMeasured}
}

func measuredNote(value int, note string) Dimension {
	return Dimension{Value: &value, Derivation: DerivedMeasured, Note: note}
}

func proxy(value int, note string) Dimension {
	return Dimension{Value: &value, Derivation: DerivedProxy, Note: note}
}

func unobservable(note string) Dimension {
	return Dimension{Derivation: DerivedUnobservable, Note: note}
}

// BlockCounts splits blocks by class.
type BlockCounts struct {
	SelfRecovered int `json:"self_recovered"`
	InBand        int `json:"in_band"`
	OutOfBand     int `json:"out_of_band"`
	ByDesign      int `json:"by_design"`
	DeadEnd       int `json:"dead_end"`
}

// Total is the number of blocks of every class.
func (b BlockCounts) Total() int {
	return b.SelfRecovered + b.InBand + b.OutOfBand + b.ByDesign + b.DeadEnd
}

// MetricSet holds the friction dimensions of one journey or of a total.
type MetricSet struct {
	HumanPrompts         Dimension   `json:"human_prompts"`
	ManualTokens         Dimension   `json:"manual_tokens"`
	CommandsToCompletion Dimension   `json:"commands_to_completion"`
	Blocks               BlockCounts `json:"blocks"`
	BlocksDerivation     string      `json:"blocks_derivation"`
	RecoveryRoundTrips   Dimension   `json:"recovery_round_trips"`
	ModelRuns            Dimension   `json:"model_runs"`
	HumanSurfaceBytes    Dimension   `json:"human_surface_bytes"`
	GitSubprocesses      Dimension   `json:"git_subprocesses"`
}

// CommandRecord is what the results file keeps of one invocation.
type CommandRecord struct {
	Sequence    int              `json:"sequence"`
	Step        string           `json:"step,omitempty"`
	Args        []string         `json:"args"`
	ExitCode    int              `json:"exit_code"`
	StderrBytes int              `json:"stderr_bytes"`
	StdoutBytes int              `json:"stdout_bytes"`
	Block       string           `json:"block,omitempty"`
	ByDesign    *ByDesignOutcome `json:"by_design,omitempty"`
	DeadEnd     *DeadEndOutcome  `json:"dead_end,omitempty"`
	Unsupported bool             `json:"unsupported,omitempty"`
	ModelRun    bool             `json:"model_run,omitempty"`
	ManualToken bool             `json:"manual_token,omitempty"`
	Prompts     int              `json:"prompts,omitempty"`
	GitCalls    *int             `json:"git_calls,omitempty"`
	Message     string           `json:"message,omitempty"`
}

// Journey statuses.
const (
	StatusCompleted   = "completed"
	StatusUnsupported = "unsupported"
	StatusFailed      = "failed"
)

// JourneyResult is the outcome of one journey.
type JourneyResult struct {
	ID               string          `json:"id"`
	Title            string          `json:"title"`
	Axis             string          `json:"axis,omitempty"`
	Source           string          `json:"source,omitempty"`
	Status           string          `json:"status"`
	UnsupportedSteps []string        `json:"unsupported_steps,omitempty"`
	FailureReason    string          `json:"failure_reason,omitempty"`
	Metrics          MetricSet       `json:"metrics"`
	Commands         []CommandRecord `json:"commands"`
}

// Results is the lsh-bench.results/v1 document.
type Results struct {
	Schema              string          `json:"schema"`
	Mode                string          `json:"mode"`
	Binary              string          `json:"binary"`
	BinaryVersion       string          `json:"binary_version"`
	RequestedSelectors  []string        `json:"requested_selectors,omitempty"`
	ResolvedIDs         *[]string       `json:"resolved_ids,omitempty"`
	RunStatus           string          `json:"run_status,omitempty"`
	FailureReason       string          `json:"failure_reason,omitempty"`
	Journeys            []JourneyResult `json:"journeys"`
	Totals              MetricSet       `json:"totals"`
	JourneysCounted     int             `json:"journeys_counted"`
	JourneysUnsupported int             `json:"journeys_unsupported"`
	JourneysFailed      int             `json:"journeys_failed"`
	CoreJourneys        int             `json:"core_journeys,omitempty"`
	Axes                []AxisRecord    `json:"axes,omitempty"`
	Notes               []string        `json:"notes,omitempty"`
}

// Run modes and the results schema name.
const (
	ModeDriven    = "driven"
	ModeObserved  = "observed"
	ResultsSchema = "lsh-bench.results/v1"
)

// accumulator gathers the counters of one journey, one invocation at a time.
type accumulator struct {
	commands           int
	prompts            int
	manualTokens       int
	modelRuns          int
	surfaceBytes       int
	stderrCaptured     bool
	gitCalls           int
	gitObserved        bool
	blocks             BlockCounts
	recoveryRoundTrips int
	pendingBlock       int
	blockPending       bool
	records            []CommandRecord
	deadTransitions    []string
}

func newAccumulator() *accumulator {
	return &accumulator{stderrCaptured: true}
}

const b1UnsupportedReason = "this build lacks that CLI surface, so the step recorded `unsupported` rather than a block"

// observe counts one invocation and returns its record. The caller appends
// the record to a.records.
func (a *accumulator) observe(step string, o Observation, gitCalls *int, modelRun bool) CommandRecord {
	a.commands++
	record := CommandRecord{
		Sequence:    a.commands,
		Step:        step,
		Args:        o.Args,
		ExitCode:    o.ExitCode,
		StdoutBytes: len(o.Stdout),
		StderrBytes: len(o.Stderr),
		GitCalls:    gitCalls,
	}
	if o.StderrCaptured {
		a.surfaceBytes += len(o.Stderr)
		notices := countConsentNotices(o.Stderr)
		a.prompts += notices
		record.Prompts = notices
	} else {
		a.stderrCaptured = false
		record.StderrBytes = 0
	}
	if hasManualAuthorization(o.Args) {
		a.manualTokens++
		record.ManualToken = true
	}
	if modelRun || isCaptureResult(o.Args) {
		a.modelRuns++
		record.ModelRun = true
	}
	if gitCalls != nil {
		a.gitCalls += *gitCalls
		a.gitObserved = true
	}
	for _, entry := range DeadExecuteTransitions(o.Stdout) {
		a.deadTransitions = append(a.deadTransitions, step+": "+entry)
	}

	if IsUnsupported(o) {
		record.Unsupported = true
		record.Message = blockMessage(o)
		if outcome := byDesignOutcome(o, NotABlock); outcome != nil {
			outcome.Reason = b1UnsupportedReason
			record.ByDesign = outcome
		}
		if outcome := deadEndOutcome(o, NotABlock); outcome != nil {
			outcome.Reason = b1UnsupportedReason
			record.DeadEnd = outcome
		}
		return record
	}

	class := Classify(o)
	record.Block = class
	record.ByDesign = byDesignOutcome(o, class)
	record.DeadEnd = deadEndOutcome(o, class)
	if class != NotABlock {
		record.Message = blockMessage(o)
		switch class {
		case BlockSelfRecovered:
			a.blocks.SelfRecovered++
		case BlockInBand:
			a.blocks.InBand++
		case BlockOutOfBand:
			a.blocks.OutOfBand++
		case BlockByDesign:
			a.blocks.ByDesign++
		case BlockDeadEnd:
			a.blocks.DeadEnd++
		}
		if class != BlockSelfRecovered && !a.blockPending {
			a.blockPending = true
			a.pendingBlock = a.commands
		}
		return record
	}
	if a.blockPending {
		a.recoveryRoundTrips += a.commands - a.pendingBlock
		a.blockPending = false
	}
	return record
}

// metrics turns the counters into a MetricSet. A non-empty modelRunNote marks
// model_runs as a proxy.
func (a *accumulator) metrics(modelRunNote string) MetricSet {
	set := MetricSet{
		HumanPrompts:         measuredNote(a.prompts, "non-TTY run: counts the consent-skipped stderr notice, i.e. times the flow WOULD have asked a human"),
		ManualTokens:         measuredNote(a.manualTokens, "invocations carrying a hand-assembled --maintainer-authorization value"),
		CommandsToCompletion: measured(a.commands),
		Blocks:               a.blocks,
		BlocksDerivation:     DerivedMeasured,
		RecoveryRoundTrips:   measured(a.recoveryRoundTrips),
		ModelRuns:            measured(a.modelRuns),
	}
	if modelRunNote != "" {
		set.ModelRuns = proxy(a.modelRuns, modelRunNote)
	}
	if a.stderrCaptured {
		set.HumanSurfaceBytes = measured(a.surfaceBytes)
	} else {
		set.HumanSurfaceBytes = unobservable("stderr was a terminal for at least one invocation and was passed through untouched rather than teed")
	}
	if a.gitObserved {
		set.GitSubprocesses = measuredNote(a.gitCalls, "informational, not one of the seven dimensions: GIT_TRACE built-in lines; a lower bound if the build ever uses an in-process git")
	} else {
		set.GitSubprocesses = unobservable("GIT_TRACE was not under this mode's control")
	}
	return set
}

// blockMessage picks the one line stored with a block.
func blockMessage(o Observation) string {
	if line := firstLine(o.Stderr); line != "" && line != "{" {
		return line
	}
	result, hasResult := envelopeString(o.Stdout, "result")
	reason, hasReason := envelopeString(o.Stdout, "reason")
	switch {
	case hasResult && hasReason:
		return result + ": " + reason
	case hasResult:
		return result
	case hasReason:
		return reason
	}
	if line := firstLine(o.Stdout); line != "" {
		return line
	}
	if !o.StdoutCaptured || !o.StderrCaptured {
		return "(output not captured: the stream was a character device and was passed through untouched)"
	}
	return "(no message emitted)"
}

const b1MessageLimit = 240

// firstLine returns the first non-empty line among the candidates, cut to
// 240 bytes.
func firstLine(candidates ...string) string {
	for _, candidate := range candidates {
		for _, line := range splitLines(candidate) {
			if line == "" {
				continue
			}
			if len(line) > b1MessageLimit {
				line = line[:b1MessageLimit]
			}
			return line
		}
	}
	return ""
}

// splitLines splits text on newlines rune by rune, so invalid UTF-8 comes out
// as U+FFFD, and trims each line.
func splitLines(text string) []string {
	var lines []string
	var current strings.Builder
	for _, r := range text {
		if r == '\n' {
			lines = append(lines, trimSpace(current.String()))
			current.Reset()
			continue
		}
		current.WriteRune(r)
	}
	return append(lines, trimSpace(current.String()))
}

// trimSpace removes ASCII space, tab and carriage return from both ends.
func trimSpace(line string) string {
	return strings.Trim(line, " \t\r")
}

// addDimension adds a journey value to a running total; null values are
// skipped.
func addDimension(total *Dimension, value Dimension) {
	if total.Value == nil || value.Value == nil {
		return
	}
	sum := *total.Value + *value.Value
	total.Value = &sum
}

// aggregate sums the journeys that count and reports how many were counted,
// unsupported and failed.
func aggregate(journeys []JourneyResult) (MetricSet, int, int, int) {
	totals := MetricSet{
		HumanPrompts:         measured(0),
		ManualTokens:         measured(0),
		CommandsToCompletion: measured(0),
		BlocksDerivation:     DerivedMeasured,
		RecoveryRoundTrips:   measured(0),
		ModelRuns:            measured(0),
		HumanSurfaceBytes:    measured(0),
		GitSubprocesses:      measured(0),
	}
	counted, unsupported, failed := 0, 0, 0
	proxyNote := ""
	surfaceNull, gitNull := false, false
	for _, journey := range journeys {
		switch journey.Status {
		case StatusUnsupported:
			unsupported++
			continue
		case StatusFailed:
			failed++
			continue
		}
		counted++
		set := journey.Metrics
		addDimension(&totals.HumanPrompts, set.HumanPrompts)
		addDimension(&totals.ManualTokens, set.ManualTokens)
		addDimension(&totals.CommandsToCompletion, set.CommandsToCompletion)
		addDimension(&totals.RecoveryRoundTrips, set.RecoveryRoundTrips)
		addDimension(&totals.ModelRuns, set.ModelRuns)
		totals.Blocks.SelfRecovered += set.Blocks.SelfRecovered
		totals.Blocks.InBand += set.Blocks.InBand
		totals.Blocks.OutOfBand += set.Blocks.OutOfBand
		totals.Blocks.ByDesign += set.Blocks.ByDesign
		totals.Blocks.DeadEnd += set.Blocks.DeadEnd
		if set.ModelRuns.Derivation == DerivedProxy {
			proxyNote = set.ModelRuns.Note
		}
		if set.HumanSurfaceBytes.Value == nil {
			surfaceNull = true
		} else {
			addDimension(&totals.HumanSurfaceBytes, set.HumanSurfaceBytes)
		}
		if set.GitSubprocesses.Value == nil {
			gitNull = true
		} else {
			addDimension(&totals.GitSubprocesses, set.GitSubprocesses)
		}
	}
	if proxyNote != "" {
		totals.ModelRuns = proxy(*totals.ModelRuns.Value, proxyNote)
	}
	if surfaceNull {
		totals.HumanSurfaceBytes = unobservable("at least one journey could not capture stderr")
	}
	if gitNull {
		totals.GitSubprocesses = unobservable("at least one journey could not observe git invocations")
	}
	return totals, counted, unsupported, failed
}

// sortJourneys orders journeys by axis (core first) and then by ID, keeping
// the input order of equal pairs.
func sortJourneys(journeys []JourneyResult) {
	sort.SliceStable(journeys, func(i, j int) bool {
		if journeys[i].Axis != journeys[j].Axis {
			return journeys[i].Axis < journeys[j].Axis
		}
		return journeys[i].ID < journeys[j].ID
	})
}
