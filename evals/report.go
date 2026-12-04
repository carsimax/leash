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
	// NA maps a side to the reason the scenario does not apply to it. Such a
	// side has no runs and shows n/a in the report.
	NA map[string]string `json:"n_a,omitempty"`
}

// SideInfo records what a side ran: the revision it was built from, and in
// product mode the product, its package versions, the model and the mode.
type SideInfo struct {
	Rev      string            `json:"rev,omitempty"`
	SHA      string            `json:"sha,omitempty"`
	Product  string            `json:"product,omitempty"`
	Versions map[string]string `json:"versions,omitempty"`
	Model    string            `json:"model,omitempty"`
	Mode     string            `json:"orchestrator_mode,omitempty"`
}

// Results is the content of results.json.
type Results struct {
	// Compare is "products" for a product comparison and empty for the
	// revision comparison, whose results.json stays as it was.
	Compare   string              `json:"compare,omitempty"`
	StartedAt time.Time           `json:"started_at"`
	Model     string              `json:"model"`
	MaxTurns  int                 `json:"max_turns"`
	Runs      int                 `json:"runs"`
	Mode      string              `json:"orchestrator_mode"`
	Sides     map[string]SideInfo `json:"sides"`
	Scenarios []ScenarioResult    `json:"scenarios"`
}

// knownSides is the column order: revision sides, then product sides.
var knownSides = []string{"baseline", "candidate", sideLeash, sideGentleShell}

// sideOrder lists the sides present in the results, in knownSides order.
func (r *Results) sideOrder() []string {
	var sides []string
	for _, s := range knownSides {
		if _, ok := r.Sides[s]; ok {
			sides = append(sides, s)
		}
	}
	var rest []string
	for s := range r.Sides {
		if !contains(knownSides, s) {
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
	if r.Compare == compareProducts {
		fmt.Fprintf(&b, "# Behavior eval results: %s\n\n", strings.Join(sides, " vs "))
		fmt.Fprintf(&b, "Model `%s` on both products, max turns %d, runs per scenario and product %d.\n\n", r.Model, r.MaxTurns, r.Runs)
		for _, s := range sides {
			fmt.Fprintf(&b, "- %s: %s\n", s, productLine(r.Sides[s]))
		}
	} else {
		fmt.Fprintf(&b, "# Behavior eval results\n\n")
		fmt.Fprintf(&b, "Model `%s`, max turns %d, runs per scenario and side %d, orchestrator mode `%s`.\n\n", r.Model, r.MaxTurns, r.Runs, r.Mode)
		for _, s := range sides {
			fmt.Fprintf(&b, "- %s: `%s` (%s)\n", s, r.Sides[s].Rev, r.Sides[s].SHA)
		}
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
	var errs, nas []string
	for _, sc := range r.Scenarios {
		fmt.Fprintf(&b, "| %s |", sc.ID)
		for _, s := range sides {
			if why, na := sc.NA[s]; na {
				b.WriteString(" n/a |")
				nas = append(nas, fmt.Sprintf("- %s / %s: %s", sc.ID, s, why))
				continue
			}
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
	if len(nas) > 0 {
		b.WriteString("\nNot applicable (n/a, not counted in the totals):\n\n")
		b.WriteString(strings.Join(nas, "\n"))
		b.WriteString("\n")
	}
	if len(errs) > 0 {
		b.WriteString("\nSessions that ended in an error (counted as not passed):\n\n")
		b.WriteString(strings.Join(errs, "\n"))
		b.WriteString("\n")
	}
	return b.String()
}

// productLine describes one product side: revision, package versions, model
// and orchestrator mode, whichever are recorded.
func productLine(si SideInfo) string {
	var parts []string
	if si.Rev != "" {
		parts = append(parts, fmt.Sprintf("`%s` (%s)", si.Rev, si.SHA))
	}
	names := make([]string, 0, len(si.Versions))
	for name := range si.Versions {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		parts = append(parts, fmt.Sprintf("`%s` %s", name, si.Versions[name]))
	}
	if si.Model != "" {
		parts = append(parts, fmt.Sprintf("model `%s`", si.Model))
	}
	if si.Mode != "" {
		parts = append(parts, fmt.Sprintf("orchestrator mode `%s`", si.Mode))
	}
	return strings.Join(parts, ", ")
}
