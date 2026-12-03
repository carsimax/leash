package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"text/tabwriter"
)

// TaskStats aggregates every run of one task in a results directory.
type TaskStats struct {
	Task       string
	Runs       int
	Passed     int
	Total      int
	Failed     map[string]int // expectation name -> runs that failed it
	CostUSD    float64        // mean
	Tokens     float64        // mean, all counters
	Turns      float64        // mean
	DurationS  float64        // mean
	ParentEdit float64        // mean main-thread edits
	Writers    float64        // mean lsh-work launches
}

// PassRate is the share of satisfied expectations (0 when none ran).
func (s TaskStats) PassRate() float64 {
	if s.Total == 0 {
		return 0
	}
	return float64(s.Passed) / float64(s.Total)
}

// LoadResults reads every per-run JSON in dir.
func LoadResults(dir string) ([]RunResult, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	var out []RunResult
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		var r RunResult
		if err := json.Unmarshal(data, &r); err != nil || r.Task == "" {
			continue
		}
		out = append(out, r)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s: no run results found", dir)
	}
	return out, nil
}

// ResultsVariant labels the variant of a results directory: the variant of its
// first run, with "mixed" when runs disagree.
func ResultsVariant(results []RunResult) string {
	label := ""
	for i, r := range results {
		l := r.Variant.Label()
		if i == 0 {
			label = l
		} else if l != label {
			return "mixed"
		}
	}
	return label
}

// Aggregate groups results per task, sorted by task id.
func Aggregate(results []RunResult) []TaskStats {
	by := map[string]*TaskStats{}
	for _, r := range results {
		s := by[r.Task]
		if s == nil {
			s = &TaskStats{Task: r.Task, Failed: map[string]int{}}
			by[r.Task] = s
		}
		s.Runs++
		for _, e := range r.Expectations {
			s.Total++
			if e.Pass {
				s.Passed++
			} else {
				s.Failed[e.Name]++
			}
		}
		s.CostUSD += r.Metrics.CostUSD
		s.Tokens += float64(r.Metrics.Usage.Total())
		s.Turns += float64(r.Metrics.NumTurns)
		s.DurationS += float64(r.Metrics.DurationMS) / 1000
		s.ParentEdit += float64(r.Metrics.ParentEdits)
		s.Writers += float64(r.Metrics.Launches["lsh-work"])
	}
	var out []TaskStats
	for _, s := range by {
		n := float64(s.Runs)
		s.CostUSD /= n
		s.Tokens /= n
		s.Turns /= n
		s.DurationS /= n
		s.ParentEdit /= n
		s.Writers /= n
		out = append(out, *s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Task < out[j].Task })
	return out
}

func totals(stats []TaskStats) TaskStats {
	t := TaskStats{Task: "TOTAL"}
	for _, s := range stats {
		n := float64(s.Runs)
		t.Runs += s.Runs
		t.Passed += s.Passed
		t.Total += s.Total
		t.CostUSD += s.CostUSD * n
		t.Tokens += s.Tokens * n
		t.Turns += s.Turns * n
		t.DurationS += s.DurationS * n
	}
	if t.Runs > 0 {
		n := float64(t.Runs)
		t.CostUSD /= n
		t.Tokens /= n
		t.Turns /= n
		t.DurationS /= n
	}
	return t
}

func failedList(s TaskStats) string {
	if len(s.Failed) == 0 {
		return "-"
	}
	var names []string
	for n, c := range s.Failed {
		names = append(names, fmt.Sprintf("%s(x%d)", n, c))
	}
	sort.Strings(names)
	return strings.Join(names, ",")
}

func pct(s TaskStats) string { return fmt.Sprintf("%.0f%%", s.PassRate()*100) }

// PrintReport prints the per-task table for one results directory.
func PrintReport(w io.Writer, stats []TaskStats) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "TASK\tRUNS\tEXPECT\tFAILED\tCOST($)\tTOKENS\tTURNS\tDUR(s)")
	for _, s := range append(append([]TaskStats{}, stats...), totals(stats)) {
		fmt.Fprintf(tw, "%s\t%d\t%s (%d/%d)\t%s\t%.3f\t%.0f\t%.1f\t%.0f\n",
			s.Task, s.Runs, pct(s), s.Passed, s.Total, failedList(s), s.CostUSD, s.Tokens, s.Turns, s.DurationS)
	}
	tw.Flush()
}

func delta(base, cand float64, format string) string {
	d := cand - base
	sign := "+"
	if d < 0 {
		sign = ""
	}
	return fmt.Sprintf("%s -> %s (%s"+format+")", fmt.Sprintf(format, base), fmt.Sprintf(format, cand), sign, d)
}

// PrintDiff prints baseline vs candidate side by side. Tasks present in only
// one side are shown with the missing side blank.
func PrintDiff(w io.Writer, base, cand []TaskStats) {
	bi := map[string]TaskStats{}
	ci := map[string]TaskStats{}
	names := map[string]bool{}
	for _, s := range base {
		bi[s.Task] = s
		names[s.Task] = true
	}
	for _, s := range cand {
		ci[s.Task] = s
		names[s.Task] = true
	}
	var order []string
	for n := range names {
		order = append(order, n)
	}
	sort.Strings(order)
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "TASK\tEXPECT base -> cand\tCOST($) base -> cand\tTOKENS base -> cand\tTURNS base -> cand")
	row := func(name string, b, c TaskStats, hasB, hasC bool) {
		if !hasB || !hasC {
			fmt.Fprintf(tw, "%s\t(only in %s)\t\t\t\n", name, map[bool]string{true: "baseline", false: "candidate"}[hasB])
			return
		}
		fmt.Fprintf(tw, "%s\t%s -> %s\t%s\t%s\t%s\n", name, pct(b), pct(c),
			delta(b.CostUSD, c.CostUSD, "%.3f"), delta(b.Tokens, c.Tokens, "%.0f"), delta(b.Turns, c.Turns, "%.1f"))
	}
	for _, n := range order {
		b, hasB := bi[n]
		c, hasC := ci[n]
		row(n, b, c, hasB, hasC)
	}
	row("TOTAL", totals(base), totals(cand), len(base) > 0, len(cand) > 0)
	tw.Flush()
}
