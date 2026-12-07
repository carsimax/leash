package main

import (
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
)

// dimensionRow is one line of the report: how to read its value out of a
// metric set, and when the whole row is not measured at all.
type dimensionRow struct {
	Label          string
	Value          func(MetricSet) (int, bool, string) // value, present, derivation
	Unmeasured     func(Results) bool
	UnmeasuredNote string
}

// b2DimensionValue reads a nullable dimension.
func b2DimensionValue(pick func(MetricSet) Dimension) func(MetricSet) (int, bool, string) {
	return func(set MetricSet) (int, bool, string) {
		dimension := pick(set)
		if dimension.Value == nil {
			return 0, false, dimension.Derivation
		}
		return *dimension.Value, true, dimension.Derivation
	}
}

// b2BlockValue reads a block count, which is always present.
func b2BlockValue(pick func(BlockCounts) int) func(MetricSet) (int, bool, string) {
	return func(set MetricSet) (int, bool, string) {
		return pick(set.Blocks), true, set.BlocksDerivation
	}
}

func dimensionRows() []dimensionRow {
	return []dimensionRow{
		{Label: "1 human_prompts", Value: b2DimensionValue(func(m MetricSet) Dimension { return m.HumanPrompts })},
		{Label: "2 manual_tokens", Value: b2DimensionValue(func(m MetricSet) Dimension { return m.ManualTokens })},
		{Label: "3 commands_to_completion", Value: b2DimensionValue(func(m MetricSet) Dimension { return m.CommandsToCompletion })},
		{Label: "4 blocks (total)", Value: b2BlockValue(func(b BlockCounts) int { return b.Total() })},
		{Label: "4a   self_recovered", Value: b2BlockValue(func(b BlockCounts) int { return b.SelfRecovered })},
		{Label: "4b   in_band", Value: b2BlockValue(func(b BlockCounts) int { return b.InBand })},
		{Label: "4c   out_of_band", Value: b2BlockValue(func(b BlockCounts) int { return b.OutOfBand })},
		{Label: "4d   by_design", Value: b2BlockValue(func(b BlockCounts) int { return b.ByDesign })},
		{
			Label:          "4e   dead_end",
			Value:          b2BlockValue(func(b BlockCounts) int { return b.DeadEnd }),
			Unmeasured:     deadEndUnexercised,
			UnmeasuredNote: "n/a because no journey in this run declared a dead end; an unexercised 0 would read as a measured absence",
		},
		{Label: "5 recovery_round_trips", Value: b2DimensionValue(func(m MetricSet) Dimension { return m.RecoveryRoundTrips })},
		{Label: "6 model_runs", Value: b2DimensionValue(func(m MetricSet) Dimension { return m.ModelRuns })},
		{Label: "7 human_surface_bytes", Value: b2DimensionValue(func(m MetricSet) Dimension { return m.HumanSurfaceBytes })},
		{Label: "- git_subprocesses (info)", Value: b2DimensionValue(func(m MetricSet) Dimension { return m.GitSubprocesses })},
	}
}

// b2ShortLabels maps a label's last word to its table header.
var b2ShortLabels = map[string]string{
	"human_prompts":          "prompt",
	"manual_tokens":          "token",
	"commands_to_completion": "cmds",
	"self_recovered":         "self",
	"in_band":                "in",
	"out_of_band":            "out",
	"by_design":              "design",
	"dead_end":               "dead",
	"recovery_round_trips":   "recov",
	"model_runs":             "model",
	"human_surface_bytes":    "stderrB",
}

// shortLabel is the table header of a dimension label.
func shortLabel(label string) string {
	fields := strings.Fields(label)
	if len(fields) < 2 {
		return label
	}
	if strings.HasPrefix(label, "4 ") {
		return "blk"
	}
	if short, ok := b2ShortLabels[fields[len(fields)-1]]; ok {
		return short
	}
	return "git"
}

// deadEndUnexercised is true when no command carries a dead-end outcome.
func deadEndUnexercised(results Results) bool {
	for _, journey := range results.Journeys {
		for _, command := range journey.Commands {
			if command.DeadEnd != nil {
				return false
			}
		}
	}
	return true
}

// cell is one journey's value for one row.
func cell(journey JourneyResult, row dimensionRow) string {
	switch journey.Status {
	case StatusUnsupported:
		return "unsup"
	case StatusFailed:
		return "fail"
	}
	value, present, _ := row.Value(journey.Metrics)
	return format(value, present)
}

func format(value int, present bool) string {
	if !present {
		return "null"
	}
	return strconv.Itoa(value)
}

// axisColumn is the axis cell of a journey row.
func axisColumn(journey JourneyResult) string {
	if journey.Axis == "" {
		return "core"
	}
	return journey.Axis
}

func b2BlackBox(blackBox bool) string {
	if blackBox {
		return "black-box"
	}
	return "NOT black-box"
}

// writeRunReport prints the human-readable report of one results file.
func writeRunReport(out io.Writer, results Results) {
	fmt.Fprintf(out, "lsh-bench — %s mode\n", results.Mode)
	fmt.Fprintf(out, "binary : %s\n", results.Binary)
	if results.BinaryVersion != "" {
		fmt.Fprintf(out, "version: %s\n", results.BinaryVersion)
	}
	fmt.Fprintf(out, "journeys: %d completed, %d unsupported, %d failed\n",
		results.JourneysCounted, results.JourneysUnsupported, results.JourneysFailed)
	if results.Mode == ModeDriven {
		writeCorpusProvenance(out, results)
	}
	fmt.Fprintln(out)

	rows := dimensionRows()
	unmeasured := make([]bool, len(rows))
	for i, row := range rows {
		unmeasured[i] = row.Unmeasured != nil && row.Unmeasured(results)
	}
	withAxes := len(results.Axes) > 0

	header := []string{"journey", "status"}
	for _, row := range rows {
		header = append(header, shortLabel(row.Label))
	}
	if withAxes {
		header = append(header, "axis")
	}
	table := [][]string{header}
	for _, journey := range results.Journeys {
		line := []string{journey.ID, journey.Status}
		for i, row := range rows {
			if unmeasured[i] && journey.Status == StatusCompleted {
				line = append(line, "n/a")
			} else {
				line = append(line, cell(journey, row))
			}
		}
		if withAxes {
			line = append(line, axisColumn(journey))
		}
		table = append(table, line)
	}
	total := []string{"TOTAL (completed only)", ""}
	for i, row := range rows {
		if unmeasured[i] {
			total = append(total, "n/a")
		} else {
			value, present, _ := row.Value(results.Totals)
			total = append(total, format(value, present))
		}
	}
	if withAxes {
		total = append(total, "")
	}
	table = append(table, total)
	renderTable(out, table)

	fmt.Fprint(out, "\nDimension legend\n")
	for i, row := range rows {
		_, _, derivation := row.Value(results.Totals)
		if unmeasured[i] {
			derivation += "; " + row.UnmeasuredNote
		}
		fmt.Fprintf(out, "  %-26s %s\n", row.Label, derivation)
	}

	b2WriteBlocksSection(out, results)
	writeByDesignSection(out, results)
	writeDeadEndSection(out, results)
	if withAxes {
		writeAxisSection(out, results)
	}
	for _, note := range results.Notes {
		fmt.Fprintf(out, "\nnote: %s\n", note)
	}
}

// writeCorpusProvenance says what corpus a driven run measured.
func writeCorpusProvenance(out io.Writer, results Results) {
	fmt.Fprintf(out, "corpus  : %d core journeys, black-box (the harness drives the binary and nothing else)\n", results.CoreJourneys)
	if len(results.Axes) == 0 {
		available := "none registered in this build"
		if names := axisNames(); len(names) > 0 {
			available = "available: " + strings.Join(names, ", ")
		}
		fmt.Fprintf(out, "axes    : none selected (%s; add one with --axis)\n", available)
		return
	}
	for _, axis := range results.Axes {
		fmt.Fprintf(out, "axis    : %s — %d journeys, %s\n", axis.Name, len(axis.JourneyIDs), b2BlackBox(axis.BlackBox))
	}
}

// b2WriteBlocksSection lists every journey that did not simply complete
// clean, with its unsupported steps, failure and blocked commands.
func b2WriteBlocksSection(out io.Writer, results Results) {
	var listed []JourneyResult
	for _, journey := range results.Journeys {
		if journey.Status != StatusCompleted || journey.Metrics.Blocks.Total() > 0 {
			listed = append(listed, journey)
		}
	}
	if len(listed) == 0 {
		return
	}
	fmt.Fprint(out, "\nBlocks and unsupported steps\n")
	for _, journey := range listed {
		fmt.Fprintf(out, "  %s (%s)\n", journey.ID, journey.Status)
		for _, step := range journey.UnsupportedSteps {
			fmt.Fprintf(out, "      unsupported: %s\n", step)
		}
		if journey.FailureReason != "" {
			fmt.Fprintf(out, "      failed: %s\n", journey.FailureReason)
		}
		for _, command := range journey.Commands {
			if command.Block == "" {
				continue
			}
			fmt.Fprintf(out, "      %-13s %s\n", command.Block, command.Step)
			fmt.Fprintf(out, "%s%s\n", strings.Repeat(" ", 20), command.Message)
		}
	}
}

// b2DeclaredCommand is one command that carries a declaration outcome.
type b2DeclaredCommand struct {
	journey string
	command CommandRecord
}

func b2CountedAs(block string) string {
	if block == "" {
		return "not a block"
	}
	return block
}

func writeByDesignSection(out io.Writer, results Results) {
	var applied, stale []b2DeclaredCommand
	for _, journey := range results.Journeys {
		for _, command := range journey.Commands {
			if command.ByDesign == nil {
				continue
			}
			entry := b2DeclaredCommand{journey: journey.ID, command: command}
			if command.ByDesign.Applied {
				applied = append(applied, entry)
			} else {
				stale = append(stale, entry)
			}
		}
	}
	if len(applied) == 0 && len(stale) == 0 {
		return
	}
	fmt.Fprint(out, "\nBy-design blocks (declared exemptions from out_of_band)\n"+
		"  Each one is a block the corpus declares CORRECT: a refusal for which no\n"+
		"  runnable command can honestly exist, because naming one would name a dead\n"+
		"  end. They are counted in `4d by_design` instead of `4c out_of_band`; they\n"+
		"  are still blocks and still inside the block total. The exemption costs a\n"+
		"  shape from a closed vocabulary and an exact quote of the product's own\n"+
		"  next-action text, verified present in the bytes it emitted. Read the quote:\n"+
		"  if it no longer tells the operator what to do, this is a defect wearing an\n"+
		"  exemption, and that is the failure mode this class introduces.\n")
	for _, entry := range applied {
		outcome := entry.command.ByDesign
		fmt.Fprintf(out, "    %s  %s\n", entry.journey, entry.command.Step)
		fmt.Fprintf(out, "        shape: %s (%s)\n", outcome.Shape, shapeMeaning(outcome.Shape))
		fmt.Fprintf(out, "        verified next action: %q\n", outcome.NextAction)
	}
	if len(stale) == 0 {
		return
	}
	fmt.Fprint(out, "  Declared but NOT applied — stale declarations, counted as the class they\n"+
		"  really are. A declaration is a claim about what the product prints, and\n"+
		"  these claims failed:\n")
	for _, entry := range stale {
		fmt.Fprintf(out, "    %s  %s\n", entry.journey, entry.command.Step)
		fmt.Fprintf(out, "        counted as: %s\n", b2CountedAs(entry.command.Block))
		fmt.Fprintf(out, "        reason: %s\n", entry.command.ByDesign.Reason)
	}
}

func writeDeadEndSection(out io.Writer, results Results) {
	var applied, stale []b2DeclaredCommand
	for _, journey := range results.Journeys {
		for _, command := range journey.Commands {
			if command.DeadEnd == nil {
				continue
			}
			entry := b2DeclaredCommand{journey: journey.ID, command: command}
			if command.DeadEnd.Applied {
				applied = append(applied, entry)
			} else {
				stale = append(stale, entry)
			}
		}
	}
	if len(applied) == 0 && len(stale) == 0 {
		return
	}
	fmt.Fprint(out, "\nDead-end declarations\n")
	for _, entry := range applied {
		fmt.Fprintf(out, "    %s  %s\n", entry.journey, entry.command.Step)
		fmt.Fprint(out, "        applied: no advertised operation admits this shape\n")
	}
	for _, entry := range stale {
		fmt.Fprintf(out, "    %s  %s\n", entry.journey, entry.command.Step)
		fmt.Fprintf(out, "        STALE, counted as: %s\n", b2CountedAs(entry.command.Block))
		fmt.Fprintf(out, "        reason: %s\n", entry.command.DeadEnd.Reason)
	}
}

func writeAxisSection(out io.Writer, results Results) {
	fmt.Fprint(out, "\nOpt-in axes in this run\n"+
		"  The core corpus above is black-box: it drives the binary through the process\n"+
		"  boundary and touches nothing else, which is what lets it measure any build.\n"+
		"  An axis is opt-in because it does not. Each one declares what it costs.\n")
	for _, axis := range results.Axes {
		fmt.Fprintf(out, "\n    %s — %s\n", axis.Name, axis.Title)
		fmt.Fprintf(out, "      property: %s\n", b2BlackBox(axis.BlackBox))
		for _, property := range axis.Properties {
			fmt.Fprintf(out, "      - %s\n", property)
		}
		fmt.Fprintf(out, "      journeys: %s\n", strings.Join(axis.JourneyIDs, ", "))
	}
}

// shapeMeaning explains a by-design shape name.
func shapeMeaning(name string) string {
	for _, shape := range byDesignShapes {
		if shape.Name == name {
			return shape.Meaning
		}
	}
	return "unrecognised shape"
}

// renderTable prints rows as space-aligned columns, the first row being the
// header. Widths are byte lengths over the header's columns.
func renderTable(out io.Writer, rows [][]string) {
	if len(rows) == 0 {
		return
	}
	widths := make([]int, len(rows[0]))
	for _, row := range rows {
		for i := range widths {
			if i < len(row) && len(row[i]) > widths[i] {
				widths[i] = len(row[i])
			}
		}
	}
	for index, row := range rows {
		padded := make([]string, len(row))
		for i, value := range row {
			padded[i] = value + strings.Repeat(" ", widths[i]-len(value))
		}
		fmt.Fprint(out, strings.TrimRight("  "+strings.Join(padded, "  "), " ")+"\n")
		if index == 0 {
			rules := make([]string, len(widths))
			for i, width := range widths {
				rules[i] = strings.Repeat("-", width)
			}
			fmt.Fprint(out, "  "+strings.Join(rules, "  ")+"\n")
		}
	}
}

// CompareReport is the lsh-bench.comparison/v1 document.
type CompareReport struct {
	Schema             string           `json:"schema"`
	Mode               string           `json:"mode"`
	Before             string           `json:"before"`
	After              string           `json:"after"`
	ComparableJourneys []string         `json:"comparable_journeys"`
	ExcludedJourneys   []string         `json:"excluded_journeys,omitempty"`
	Dimensions         []CompareRow     `json:"dimensions"`
	Journeys           []CompareJourney `json:"journeys"`
	Notes              []string         `json:"notes,omitempty"`
}

// CompareRow is one dimension's totals on both sides.
type CompareRow struct {
	Dimension  string `json:"dimension"`
	Before     *int   `json:"before"`
	After      *int   `json:"after"`
	Delta      *int   `json:"delta"`
	Derivation string `json:"derivation"`
}

// CompareJourney is one journey's cells on both sides.
type CompareJourney struct {
	ID           string            `json:"id"`
	BeforeStatus string            `json:"before_status"`
	AfterStatus  string            `json:"after_status"`
	Cells        map[string]string `json:"cells"`
}

// byID indexes journeys by ID; a later duplicate wins.
func byID(journeys []JourneyResult) map[string]JourneyResult {
	index := make(map[string]JourneyResult, len(journeys))
	for _, journey := range journeys {
		index[journey.ID] = journey
	}
	return index
}

// journeyCell is a comparison cell, or absent when the run lacks the journey.
func journeyCell(journey JourneyResult, present bool, row dimensionRow) string {
	if !present {
		return "absent"
	}
	return cell(journey, row)
}

// buildComparison totals only the journeys that completed in both runs.
func buildComparison(before, after Results) CompareReport {
	report := CompareReport{
		Schema: "lsh-bench.comparison/v1",
		Mode:   before.Mode,
		Before: before.Binary,
		After:  after.Binary,
	}
	beforeIndex, afterIndex := byID(before.Journeys), byID(after.Journeys)

	var beforeSubset, afterSubset []JourneyResult
	for _, journey := range after.Journeys {
		previous, ok := beforeIndex[journey.ID]
		if !ok || previous.Status != StatusCompleted || journey.Status != StatusCompleted {
			report.ExcludedJourneys = append(report.ExcludedJourneys, journey.ID)
			continue
		}
		report.ComparableJourneys = append(report.ComparableJourneys, journey.ID)
		beforeSubset = append(beforeSubset, previous)
		afterSubset = append(afterSubset, journey)
	}
	beforeTotals, _, _, _ := aggregate(beforeSubset)
	afterTotals, _, _, _ := aggregate(afterSubset)

	rows := dimensionRows()
	for _, row := range rows {
		beforeValue, beforePresent, beforeDerivation := row.Value(beforeTotals)
		afterValue, afterPresent, afterDerivation := row.Value(afterTotals)
		compared := CompareRow{Dimension: strings.TrimSpace(row.Label), Derivation: beforeDerivation}
		if beforeDerivation == DerivedProxy || afterDerivation == DerivedProxy {
			compared.Derivation = DerivedProxy
		}
		if beforePresent {
			compared.Before = &beforeValue
		}
		if afterPresent {
			compared.After = &afterValue
		}
		if beforePresent && afterPresent {
			delta := afterValue - beforeValue
			compared.Delta = &delta
		}
		report.Dimensions = append(report.Dimensions, compared)
	}

	var ids []string
	seen := map[string]bool{}
	for _, journeys := range [][]JourneyResult{before.Journeys, after.Journeys} {
		for _, journey := range journeys {
			if !seen[journey.ID] {
				seen[journey.ID] = true
				ids = append(ids, journey.ID)
			}
		}
	}
	sort.Strings(ids)
	for _, id := range ids {
		previous, inBefore := beforeIndex[id]
		current, inAfter := afterIndex[id]
		entry := CompareJourney{ID: id, BeforeStatus: "absent", AfterStatus: "absent", Cells: map[string]string{}}
		if inBefore {
			entry.BeforeStatus = previous.Status
		}
		if inAfter {
			entry.AfterStatus = current.Status
		}
		for _, row := range rows {
			entry.Cells[strings.TrimSpace(row.Label)] = journeyCell(previous, inBefore, row) + " -> " + journeyCell(current, inAfter, row)
		}
		report.Journeys = append(report.Journeys, entry)
	}

	sort.Strings(report.ExcludedJourneys)
	report.Notes = []string{
		"Dimension totals cover only the journeys that completed in BOTH runs; summing different populations would produce a meaningless delta.",
		"No composite friction score is emitted: a single number can improve while dead ends increase.",
		"`unsup` means the binary lacks that CLI surface. It is never counted as 0 and never included in totals.",
	}
	return report
}

func optional(value *int) string {
	if value == nil {
		return "null"
	}
	return strconv.Itoa(*value)
}

func signed(value *int) string {
	if value == nil {
		return "n/a"
	}
	if *value > 0 {
		return "+" + strconv.Itoa(*value)
	}
	return strconv.Itoa(*value)
}

// writeCompareReport prints the comparison as text.
func writeCompareReport(out io.Writer, report CompareReport) {
	fmt.Fprintf(out, "lsh-bench comparison — %s mode\n", report.Mode)
	fmt.Fprintf(out, "before: %s\n", report.Before)
	fmt.Fprintf(out, "after : %s\n", report.After)
	fmt.Fprintf(out, "comparable journeys (completed in both): %d\n", len(report.ComparableJourneys))
	if len(report.ExcludedJourneys) > 0 {
		fmt.Fprintf(out, "excluded from the totals: %s\n", strings.Join(report.ExcludedJourneys, ", "))
	}
	fmt.Fprintln(out)

	dimensions := [][]string{{"dimension", "before", "after", "delta", "derivation"}}
	for _, row := range report.Dimensions {
		dimensions = append(dimensions, []string{row.Dimension, optional(row.Before), optional(row.After), signed(row.Delta), row.Derivation})
	}
	renderTable(out, dimensions)

	fmt.Fprint(out, "\nPer-journey breakdown (before -> after)\n")
	rows := dimensionRows()
	header := []string{"journey", "status"}
	for _, row := range rows {
		header = append(header, shortLabel(row.Label))
	}
	journeys := [][]string{header}
	for _, journey := range report.Journeys {
		line := []string{journey.ID, journey.BeforeStatus + "->" + journey.AfterStatus}
		for _, row := range rows {
			line = append(line, journey.Cells[strings.TrimSpace(row.Label)])
		}
		journeys = append(journeys, line)
	}
	renderTable(out, journeys)

	for _, note := range report.Notes {
		fmt.Fprintf(out, "\nnote: %s\n", note)
	}
}
