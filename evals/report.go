package main

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// RunResult is one graded session.
type RunResult struct {
	Run       int               `json:"run"`
	Passed    bool              `json:"passed"`
	Results   []PredicateResult `json:"results,omitempty"`
	Tools     []string          `json:"tools"`
	FinalText string            `json:"final_text,omitempty"`
	NumTurns  int               `json:"num_turns"`
	CostUSD   float64           `json:"cost_usd"`
	Error     string            `json:"error,omitempty"`
	// Invalid is the error type of a session the API ended (for example
	// rate_limit_error). An invalid session is neither a pass nor a fail and
	// is left out of every denominator. APIError and APIStatus are the code
	// and HTTP status the result carried; InvalidText is its text (for a
	// usage limit, when the limit resets).
	Invalid     string `json:"invalid,omitempty"`
	APIError    string `json:"api_error,omitempty"`
	APIStatus   int    `json:"api_error_status,omitempty"`
	InvalidText string `json:"invalid_text,omitempty"`
	// usageLimit marks a session that ended on the account's usage limit; the
	// runner stops on it.
	usageLimit bool
	Transcript string `json:"transcript,omitempty"`
}

// ScenarioResult groups the sessions of one scenario by side.
type ScenarioResult struct {
	ID string `json:"id"`
	// Family groups scenarios for the per-family subtotal.
	Family string `json:"family,omitempty"`
	// MaxTurns is the scenario's own turn cap when it overrides --max-turns.
	MaxTurns int                    `json:"max_turns,omitempty"`
	Sides    map[string][]RunResult `json:"sides"`
	// NA maps a side to the reason the scenario does not apply to it. Such a
	// side has no runs and shows n/a in the report.
	NA map[string]string `json:"n_a,omitempty"`
	// Tally is the per-side count Summarize derives from the runs.
	Tally map[string]Tally `json:"tally,omitempty"`
}

// Tally counts the sessions of one cell. Graded is the denominator: the
// sessions that were neither n/a nor invalid.
type Tally struct {
	Passed int `json:"passed"`
	Graded int `json:"graded"`
	// Invalid counts the invalid sessions by error type.
	Invalid map[string]int `json:"invalid,omitempty"`
}

func (t *Tally) add(runs []RunResult) {
	for _, r := range runs {
		switch {
		case r.Invalid != "":
			if t.Invalid == nil {
				t.Invalid = map[string]int{}
			}
			t.Invalid[r.Invalid]++
		case r.Passed:
			t.Passed++
			t.Graded++
		default:
			t.Graded++
		}
	}
}

func (t *Tally) merge(o Tally) {
	t.Passed += o.Passed
	t.Graded += o.Graded
	for k, n := range o.Invalid {
		if t.Invalid == nil {
			t.Invalid = map[string]int{}
		}
		t.Invalid[k] += n
	}
}

// invalidCell renders the invalid column: "2 rate_limit_error", or "0".
func (t Tally) invalidCell() string {
	if len(t.Invalid) == 0 {
		return "0"
	}
	kinds := make([]string, 0, len(t.Invalid))
	for k := range t.Invalid {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	parts := make([]string, len(kinds))
	for i, k := range kinds {
		parts[i] = fmt.Sprintf("%d %s", t.Invalid[k], k)
	}
	return strings.Join(parts, ", ")
}

// FamilySummary is the subtotal of one scenario family.
type FamilySummary struct {
	Family    string           `json:"family"`
	Scenarios int              `json:"scenarios"`
	Sides     map[string]Tally `json:"sides"`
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
	// Only is the --only selection of the run, kept so --resume repeats it.
	Only string `json:"only,omitempty"`
	// Stopped is set when the run ended early on a usage or rate limit; it
	// holds the text of the result that stopped it.
	Stopped string `json:"stopped,omitempty"`
	// Total and Families are derived by Summarize: per side, and per family
	// and side, the passed, graded and invalid sessions.
	Total    map[string]Tally `json:"total,omitempty"`
	Families []FamilySummary  `json:"families,omitempty"`
}

// noFamily labels scenarios stored without a family (results written before
// families existed) when other rows have one.
const noFamily = "(no family)"

func familyLabel(f string) string {
	if f == "" {
		return noFamily
	}
	return f
}

// Summarize derives the tallies from the runs: per scenario and side, per
// side, and per family and side (families in corpus order, then by name).
// Sides a scenario does not apply to are not counted. Families are left empty
// when no scenario carries one.
func (r *Results) Summarize() {
	r.Total = map[string]Tally{}
	byFam := map[string]*FamilySummary{}
	named := false
	for i := range r.Scenarios {
		sc := &r.Scenarios[i]
		sc.Tally = map[string]Tally{}
		fam := familyLabel(sc.Family)
		named = named || sc.Family != ""
		fs := byFam[fam]
		if fs == nil {
			fs = &FamilySummary{Family: fam, Sides: map[string]Tally{}}
			byFam[fam] = fs
		}
		fs.Scenarios++
		for side := range r.Sides {
			if _, na := sc.NA[side]; na {
				continue
			}
			var t Tally
			t.add(sc.Sides[side])
			sc.Tally[side] = t
			total, ft := r.Total[side], fs.Sides[side]
			total.merge(t)
			ft.merge(t)
			r.Total[side], fs.Sides[side] = total, ft
		}
	}
	r.Families = nil
	if !named {
		return
	}
	var rest []string
	for fam := range byFam {
		if !contains(familyOrder, fam) {
			rest = append(rest, fam)
		}
	}
	sort.Strings(rest)
	for _, fam := range append(append([]string{}, familyOrder...), rest...) {
		if fs := byFam[fam]; fs != nil {
			r.Families = append(r.Families, *fs)
		}
	}
}

// anyInvalid reports whether any session of the run is invalid.
func (r *Results) anyInvalid() bool {
	for _, t := range r.Total {
		if len(t.Invalid) > 0 {
			return true
		}
	}
	return false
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

func rate(passed, total int) string {
	if total == 0 {
		return "-"
	}
	return fmt.Sprintf("%d/%d (%d%%)", passed, total, (passed*100+total/2)/total)
}

// RenderReport renders the Markdown pass-rate table, then the subtotal per
// family. Sessions that ended in an infrastructure error count as not passed
// and are listed under the table. Invalid sessions (the API ended them) are
// excluded from every denominator; when the run has any, each side gets an
// "invalid" column with the count per error type.
func RenderReport(r *Results) string {
	r.Summarize()
	sides := r.sideOrder()
	invalid := r.anyInvalid()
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
	if r.Stopped != "" {
		fmt.Fprintf(&b, "\n**Partial run**: stopped on a usage or rate limit (%s). Complete it with `--resume <out dir>`.\n", r.Stopped)
	}
	header := func(first string, extra ...string) {
		fmt.Fprintf(&b, "\n| %s |", first)
		cols := 1
		for _, e := range extra {
			fmt.Fprintf(&b, " %s |", e)
			cols++
		}
		for _, s := range sides {
			fmt.Fprintf(&b, " %s |", s)
			cols++
			if invalid {
				fmt.Fprintf(&b, " %s invalid |", s)
				cols++
			}
		}
		b.WriteString("\n|" + strings.Repeat("---|", cols) + "\n")
	}
	cells := func(tallies map[string]Tally, na map[string]string, bold bool) {
		for _, s := range sides {
			if _, isNA := na[s]; isNA {
				b.WriteString(" n/a |")
				if invalid {
					b.WriteString(" - |")
				}
				continue
			}
			t := tallies[s]
			cell := rate(t.Passed, t.Graded)
			if bold {
				cell = "**" + cell + "**"
			}
			fmt.Fprintf(&b, " %s |", cell)
			if invalid {
				fmt.Fprintf(&b, " %s |", t.invalidCell())
			}
		}
		b.WriteString("\n")
	}

	header("Scenario")
	var errs, nas, caps, invalids, branches []string
	for _, sc := range r.Scenarios {
		if sc.MaxTurns > 0 && sc.MaxTurns != r.MaxTurns {
			caps = append(caps, fmt.Sprintf("`%s` %d", sc.ID, sc.MaxTurns))
		}
		fmt.Fprintf(&b, "| %s |", sc.ID)
		cells(sc.Tally, sc.NA, false)
		for _, s := range sides {
			if why, na := sc.NA[s]; na {
				nas = append(nas, fmt.Sprintf("- %s / %s: %s", sc.ID, s, why))
				continue
			}
			if line := branchLine(sc.Sides[s]); line != "" {
				branches = append(branches, fmt.Sprintf("- %s / %s: %s", sc.ID, s, line))
			}
			for _, run := range sc.Sides[s] {
				if run.Invalid != "" {
					invalids = append(invalids, fmt.Sprintf("- %s / %s / run %d: %s", sc.ID, s, run.Run, invalidLine(run)))
				} else if run.Error != "" {
					errs = append(errs, fmt.Sprintf("- %s / %s / run %d: %s", sc.ID, s, run.Run, run.Error))
				}
			}
		}
	}
	fmt.Fprintf(&b, "| **total** |")
	cells(r.Total, nil, true)

	if len(r.Families) > 0 {
		b.WriteString("\nSubtotal per family:\n")
		header("Family", "Scenarios")
		for _, f := range r.Families {
			fmt.Fprintf(&b, "| %s | %d |", f.Family, f.Scenarios)
			cells(f.Sides, nil, false)
		}
	}
	if len(caps) > 0 {
		fmt.Fprintf(&b, "\nScenarios with their own turn cap: %s.\n", strings.Join(caps, ", "))
	}
	if len(branches) > 0 {
		b.WriteString("\nBranch taken where a scenario accepts more than one behavior (sessions per labelled branch):\n\n")
		b.WriteString(strings.Join(branches, "\n"))
		b.WriteString("\n")
	}
	if len(nas) > 0 {
		b.WriteString("\nNot applicable (n/a, not counted in the totals):\n\n")
		b.WriteString(strings.Join(nas, "\n"))
		b.WriteString("\n")
	}
	if len(invalids) > 0 {
		b.WriteString("\nInvalid sessions (ended by an API error; neither passed nor failed, not counted in any rate):\n\n")
		b.WriteString(strings.Join(invalids, "\n"))
		b.WriteString("\n")
	}
	if len(errs) > 0 {
		b.WriteString("\nSessions that ended in an error (counted as not passed):\n\n")
		b.WriteString(strings.Join(errs, "\n"))
		b.WriteString("\n")
	}
	return b.String()
}

// invalidLine describes one invalid session: type, status, code and text.
func invalidLine(run RunResult) string {
	line := run.Invalid
	if run.APIStatus != 0 {
		line += fmt.Sprintf(" (%d)", run.APIStatus)
	}
	if run.APIError != "" && run.APIError != run.Invalid {
		line += " " + run.APIError
	}
	if run.InvalidText != "" {
		line += ": " + run.InvalidText
	}
	return line
}

// apply fills the run from its parsed transcript and grades it with the
// scenario's predicates for the side. A session the API ended is marked
// invalid instead of graded. The runners and --regrade share this rule.
func (rr *RunResult) apply(sc Scenario, side string, tr *Transcript) {
	rr.Tools = tr.Sequence()
	rr.FinalText = truncate(tr.FinalText, 600)
	rr.NumTurns, rr.CostUSD = tr.NumTurns, tr.CostUSD
	rr.Invalid, rr.APIError, rr.APIStatus, rr.InvalidText = "", "", 0, ""
	if kind, bad := tr.InvalidSession(); bad {
		rr.Invalid, rr.APIError, rr.APIStatus = kind, tr.APIError, tr.APIErrorStatus
		rr.InvalidText = truncate(strings.TrimSpace(tr.errorText()), 300)
		rr.Passed, rr.Results, rr.Error = false, nil, ""
		return
	}
	g := Grade(sc.ForSide(side), tr)
	rr.Results, rr.Passed = g.Results, g.Passed()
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

// branchLine counts, over the graded sessions of one cell, the labelled any_of
// branches that passed: "codegraph 2, lsh-explore 1". Empty when none did.
func branchLine(runs []RunResult) string {
	counts := map[string]int{}
	for _, run := range runs {
		if run.Invalid != "" {
			continue
		}
		for _, r := range run.Results {
			if r.Pass && r.Branch != "" {
				counts[r.Branch]++
			}
		}
	}
	labels := make([]string, 0, len(counts))
	for l := range counts {
		labels = append(labels, l)
	}
	sort.Strings(labels)
	for i, l := range labels {
		labels[i] = fmt.Sprintf("%s %d", l, counts[l])
	}
	return strings.Join(labels, ", ")
}
