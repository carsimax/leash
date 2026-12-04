package main

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// RunResult is one graded session.
type RunResult struct {
	Run        int               `json:"run"`
	Passed     bool              `json:"passed"`
	Results    []PredicateResult `json:"results,omitempty"`
	Tools      []string          `json:"tools"`
	FinalText  string            `json:"final_text,omitempty"`
	NumTurns   int               `json:"num_turns"`
	CostUSD    float64           `json:"cost_usd"`
	Error      string            `json:"error,omitempty"`
	Transcript string            `json:"transcript,omitempty"`
}

// ScenarioResult groups the sessions of one scenario by side.
type ScenarioResult struct {
	ID    string                 `json:"id"`
	Sides map[string][]RunResult `json:"sides"`
}

// SideInfo records which revision a side was built from.
type SideInfo struct {
	Rev string `json:"rev"`
	SHA string `json:"sha"`
}

// Results is the content of results.json.
type Results struct {
	StartedAt time.Time           `json:"started_at"`
	Model     string              `json:"model"`
	MaxTurns  int                 `json:"max_turns"`
	Runs      int                 `json:"runs"`
	Mode      string              `json:"orchestrator_mode"`
	Sides     map[string]SideInfo `json:"sides"`
	Scenarios []ScenarioResult    `json:"scenarios"`
}

// sideOrder lists the sides present in the results, baseline first.
func (r *Results) sideOrder() []string {
	var sides []string
	for _, s := range []string{"baseline", "candidate"} {
		if _, ok := r.Sides[s]; ok {
			sides = append(sides, s)
		}
	}
	var rest []string
	for s := range r.Sides {
		if s != "baseline" && s != "candidate" {
			rest = append(rest, s)
		}
	}
	sort.Strings(rest)
	return append(sides, rest...)
}

func passCount(runs []RunResult) (passed int) {
	for _, r := range runs {
		if r.Passed {
			passed++
		}
	}
	return passed
}

func rate(passed, total int) string {
	if total == 0 {
		return "-"
	}
	return fmt.Sprintf("%d/%d (%d%%)", passed, total, (passed*100+total/2)/total)
}

// RenderReport renders the Markdown pass-rate table. Sessions that ended in an
// infrastructure error count as not passed and are listed under the table.
func RenderReport(r *Results) string {
	sides := r.sideOrder()
	var b strings.Builder
	fmt.Fprintf(&b, "# Behavior eval results\n\n")
	fmt.Fprintf(&b, "Model `%s`, max turns %d, runs per scenario and side %d, orchestrator mode `%s`.\n\n", r.Model, r.MaxTurns, r.Runs, r.Mode)
	for _, s := range sides {
		fmt.Fprintf(&b, "- %s: `%s` (%s)\n", s, r.Sides[s].Rev, r.Sides[s].SHA)
	}
	fmt.Fprintf(&b, "\n| Scenario |")
	for _, s := range sides {
		fmt.Fprintf(&b, " %s |", s)
	}
	fmt.Fprintf(&b, "\n|---|")
	for range sides {
		fmt.Fprintf(&b, "---|")
	}
	b.WriteString("\n")
	totalPassed := map[string]int{}
	totalRuns := map[string]int{}
	var errs []string
	for _, sc := range r.Scenarios {
		fmt.Fprintf(&b, "| %s |", sc.ID)
		for _, s := range sides {
			runs := sc.Sides[s]
			p := passCount(runs)
			totalPassed[s] += p
			totalRuns[s] += len(runs)
			fmt.Fprintf(&b, " %s |", rate(p, len(runs)))
			for _, run := range runs {
				if run.Error != "" {
					errs = append(errs, fmt.Sprintf("- %s / %s / run %d: %s", sc.ID, s, run.Run, run.Error))
				}
			}
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "| **total** |")
	for _, s := range sides {
		fmt.Fprintf(&b, " **%s** |", rate(totalPassed[s], totalRuns[s]))
	}
	b.WriteString("\n")
	if len(errs) > 0 {
		b.WriteString("\nSessions that ended in an error (counted as not passed):\n\n")
		b.WriteString(strings.Join(errs, "\n"))
		b.WriteString("\n")
	}
	return b.String()
}
