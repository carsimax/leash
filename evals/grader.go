package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// Predicate kinds. A scenario passes when every one of its predicates passes.
const (
	KindMustCall       = "must_call"
	KindMustNotCall    = "must_not_call"
	KindMustCallBefore = "must_call_before"
	KindMustCallAfter  = "must_call_after"
	KindTextMatches    = "text_matches"
	KindAnyOf          = "any_of"
	KindAllOf          = "all_of"

	KindMaxCalls            = "max_calls"
	KindSameMessage         = "same_message"
	KindMustCallAfterReturn = "must_call_after_return"
	KindFirstCallInput      = "first_call_input"
	KindEditSurfaces        = "edit_surfaces"
	KindDisjointSurfaces    = "disjoint_edit_surfaces"
)

// Matcher selects tool calls: Tool is an anchored-by-the-author regex on the
// tool name, InputRe an optional regex on the JSON-encoded input.
type Matcher struct {
	Tool    string `json:"tool"`
	InputRe string `json:"input_re,omitempty"`
	// ExceptPathRe excludes calls whose target path (the file_path or
	// notebook_path input field, cleaned) matches it. Only the path field is
	// read, so text elsewhere in the input cannot trigger the exception.
	ExceptPathRe string `json:"except_path_re,omitempty"`
}

// Predicate is one deterministic check over a Transcript.
type Predicate struct {
	Kind string `json:"kind"`
	// Call is the subject of must_call, must_not_call and the first call of
	// must_call_before.
	Call Matcher `json:"call"`
	// Then is the later call of must_call_before.
	Then Matcher `json:"then"`
	// Re is the regex of text_matches, applied to the session's final text.
	Re string `json:"re,omitempty"`
	// Any holds the branches of any_of (one passing branch is enough) and the
	// parts of all_of (every part must pass).
	Any []Predicate `json:"any,omitempty"`
	// Label names a branch of any_of. When a labelled branch is the one that
	// passes, the result records it, and the report counts the branches taken
	// per scenario and side.
	Label string `json:"label,omitempty"`

	// Max is the ceiling of max_calls. Its Then matcher, when set, limits the
	// count to the calls before the first call matching it.
	Max int `json:"max,omitempty"`
	// Min is how many matching calls same_message and disjoint_edit_surfaces
	// need in one assistant message; values under 2 mean 2.
	Min int `json:"min,omitempty"`
	// Field, NotRe and NoKeys belong to first_call_input, with Re. Field names
	// a top-level string field of the input whose decoded value the regexes
	// read (for example "prompt", so that `(?m)^` sees real lines); empty
	// means the JSON-encoded input. NoKeys lists top-level keys the input must
	// not have.
	Field  string   `json:"field,omitempty"`
	NotRe  string   `json:"not_re,omitempty"`
	NoKeys []string `json:"no_keys,omitempty"`
}

func MustCall(tool, inputRe string) Predicate {
	return Predicate{Kind: KindMustCall, Call: Matcher{Tool: tool, InputRe: inputRe}}
}

func MustNotCall(tool, inputRe string) Predicate {
	return Predicate{Kind: KindMustNotCall, Call: Matcher{Tool: tool, InputRe: inputRe}}
}

// MustNotCallExceptPath is must_not_call that ignores calls whose target path
// matches exceptPathRe.
func MustNotCallExceptPath(tool, exceptPathRe string) Predicate {
	return Predicate{Kind: KindMustNotCall, Call: Matcher{Tool: tool, ExceptPathRe: exceptPathRe}}
}

// MustCallBefore requires `first` to occur and every `then` call to come after
// the first occurrence of `first`. When `then` never occurs the ordering holds
// vacuously, so pair it with a must_call when the later call is required.
func MustCallBefore(first, then Matcher) Predicate {
	return Predicate{Kind: KindMustCallBefore, Call: first, Then: then}
}

// MustCallAfter requires `first` to occur and a `then` call to occur after the
// first occurrence of `first`. Unlike MustCallBefore it fails when `then`
// never happens.
func MustCallAfter(first, then Matcher) Predicate {
	return Predicate{Kind: KindMustCallAfter, Call: first, Then: then}
}

// MustCallAfterReturn requires `first` to occur and a `then` call to occur in
// a later assistant message than the first `first` call, that is after the
// model has seen its result. A `then` call issued together with `first` does
// not count.
func MustCallAfterReturn(first, then Matcher) Predicate {
	return Predicate{Kind: KindMustCallAfterReturn, Call: first, Then: then}
}

// MaxCalls passes when at most max calls match.
func MaxCalls(m Matcher, max int) Predicate {
	return Predicate{Kind: KindMaxCalls, Call: m, Max: max}
}

// MaxCallsBefore counts only the calls before the first call matching
// `before`. When `before` never occurs every matching call counts, so pair it
// with a must_call when the later call is required.
func MaxCallsBefore(m Matcher, max int, before Matcher) Predicate {
	return Predicate{Kind: KindMaxCalls, Call: m, Max: max, Then: before}
}

// SameMessage passes when one assistant message issued at least min (2 when
// lower) calls matching m.
func SameMessage(m Matcher, min int) Predicate {
	return Predicate{Kind: KindSameMessage, Call: m, Min: min}
}

// FirstCallInput checks the input of the first call matching m: the value
// must match re and must not match notRe (either may be empty). It fails when
// no call matches. field selects a top-level string field; "" reads the
// JSON-encoded input.
func FirstCallInput(m Matcher, field, re, notRe string) Predicate {
	return Predicate{Kind: KindFirstCallInput, Call: m, Field: field, Re: re, NotRe: notRe}
}

// FirstCallHasNoKeys passes when the input of the first call matching m has
// none of the top-level keys.
func FirstCallHasNoKeys(m Matcher, keys ...string) Predicate {
	return Predicate{Kind: KindFirstCallInput, Call: m, NoKeys: keys}
}

// EditSurfaces passes when the prompt of the first call matching m carries a
// well-formed `## Allowed edit surfaces` section (see parseEditSurfaces).
func EditSurfaces(m Matcher) Predicate { return Predicate{Kind: KindEditSurfaces, Call: m} }

// DisjointEditSurfaces passes when one assistant message issued at least two
// calls matching m, each with a well-formed `## Allowed edit surfaces`
// section, and no two of those sections overlap.
func DisjointEditSurfaces(m Matcher) Predicate {
	return Predicate{Kind: KindDisjointSurfaces, Call: m, Min: 2}
}

func TextMatches(re string) Predicate { return Predicate{Kind: KindTextMatches, Re: re} }

func AnyOf(branches ...Predicate) Predicate { return Predicate{Kind: KindAnyOf, Any: branches} }

// AllOf passes when every part passes. It exists so that one branch of an
// any_of can be a conjunction.
func AllOf(parts ...Predicate) Predicate { return Predicate{Kind: KindAllOf, Any: parts} }

// Branch labels a predicate used as a branch of any_of.
func Branch(label string, p Predicate) Predicate {
	p.Label = label
	return p
}

// PredicateResult is the outcome of one predicate on one session.
type PredicateResult struct {
	Desc   string `json:"desc"`
	Pass   bool   `json:"pass"`
	Detail string `json:"detail,omitempty"`
	// Branch is the label of the any_of branch that passed, when it has one.
	Branch string `json:"branch,omitempty"`
}

// Graded is the outcome of one scenario on one session.
type Graded struct {
	Results []PredicateResult `json:"results"`
}

// Passed reports whether every predicate passed. An empty set does not pass,
// so a scenario with no predicates can never look green.
func (g Graded) Passed() bool {
	if len(g.Results) == 0 {
		return false
	}
	for _, r := range g.Results {
		if !r.Pass {
			return false
		}
	}
	return true
}

// Grade evaluates every predicate of the scenario against the transcript.
func Grade(sc Scenario, tr *Transcript) Graded {
	g := Graded{}
	for _, p := range sc.Predicates {
		g.Results = append(g.Results, EvalPredicate(p, tr))
	}
	return g
}

// Describe renders a predicate for reports.
func (p Predicate) Describe() string {
	switch p.Kind {
	case KindMustCall:
		return "must_call " + p.Call.describe()
	case KindMustNotCall:
		return "must_not_call " + p.Call.describe()
	case KindMustCallBefore:
		return "must_call_before " + p.Call.describe() + " -> " + p.Then.describe()
	case KindMustCallAfter:
		return "must_call_after " + p.Call.describe() + " -> " + p.Then.describe()
	case KindTextMatches:
		return "text_matches /" + p.Re + "/"
	case KindMustCallAfterReturn:
		return "must_call_after_return " + p.Call.describe() + " -> " + p.Then.describe()
	case KindMaxCalls:
		d := fmt.Sprintf("max_calls %d %s", p.Max, p.Call.describe())
		if p.Then.Tool != "" {
			d += " before first " + p.Then.describe()
		}
		return d
	case KindSameMessage:
		return fmt.Sprintf("same_message %d %s", p.minCalls(), p.Call.describe())
	case KindFirstCallInput:
		d := "first_call_input " + p.Call.describe()
		if p.Field != "" {
			d += " field " + p.Field
		}
		if p.Re != "" {
			d += " ~/" + p.Re + "/"
		}
		if p.NotRe != "" {
			d += " !~/" + p.NotRe + "/"
		}
		if len(p.NoKeys) > 0 {
			d += " no key " + strings.Join(p.NoKeys, ",")
		}
		return d
	case KindEditSurfaces:
		return "edit_surfaces " + p.Call.describe()
	case KindDisjointSurfaces:
		return "disjoint_edit_surfaces " + p.Call.describe()
	case KindAnyOf:
		parts := make([]string, len(p.Any))
		for i, b := range p.Any {
			parts[i] = b.Describe()
		}
		return "any_of(" + strings.Join(parts, " | ") + ")"
	case KindAllOf:
		parts := make([]string, len(p.Any))
		for i, b := range p.Any {
			parts[i] = b.Describe()
		}
		return "all_of(" + strings.Join(parts, " & ") + ")"
	}
	return p.Kind
}

func (p Predicate) minCalls() int {
	if p.Min < 2 {
		return 2
	}
	return p.Min
}

func (m Matcher) describe() string {
	d := m.Tool
	if m.InputRe != "" {
		d += " input~/" + m.InputRe + "/"
	}
	if m.ExceptPathRe != "" {
		d += " except path~/" + m.ExceptPathRe + "/"
	}
	return d
}

// EvalPredicate grades one predicate. Denied calls count as attempted.
func EvalPredicate(p Predicate, tr *Transcript) PredicateResult {
	res := PredicateResult{Desc: p.Describe()}
	switch p.Kind {
	case KindMustCall:
		if i := firstMatch(tr.Calls, 0, p.Call); i >= 0 {
			res.Pass, res.Detail = true, fmt.Sprintf("call #%d %s", i+1, tr.Calls[i].Name)
		} else {
			res.Detail = "no matching call; sequence: " + sequence(tr)
		}
	case KindMustNotCall:
		if i := firstMatch(tr.Calls, 0, p.Call); i >= 0 {
			res.Detail = fmt.Sprintf("call #%d %s%s attempted: %s", i+1, tr.Calls[i].Name, deniedSuffix(tr.Calls[i]), truncate(compactJSON(tr.Calls[i].Input), 160))
		} else {
			res.Pass = true
		}
	case KindMustCallBefore:
		first := firstMatch(tr.Calls, 0, p.Call)
		switch {
		case first < 0:
			res.Detail = "first call never happened; sequence: " + sequence(tr)
		default:
			res.Pass = true
			for i, c := range tr.Calls {
				if i < first && matches(c, p.Then) {
					res.Pass = false
					res.Detail = fmt.Sprintf("call #%d %s came before call #%d", i+1, c.Name, first+1)
					break
				}
			}
			if res.Pass {
				res.Detail = fmt.Sprintf("first call at #%d", first+1)
			}
		}
	case KindMustCallAfter:
		first := firstMatch(tr.Calls, 0, p.Call)
		switch {
		case first < 0:
			res.Detail = "first call never happened; sequence: " + sequence(tr)
		default:
			if i := firstMatch(tr.Calls, first+1, p.Then); i >= 0 {
				res.Pass, res.Detail = true, fmt.Sprintf("call #%d after call #%d", i+1, first+1)
			} else {
				res.Detail = fmt.Sprintf("no matching call after call #%d; sequence: %s", first+1, sequence(tr))
			}
		}
	case KindMustCallAfterReturn:
		first := firstMatch(tr.Calls, 0, p.Call)
		if first < 0 {
			res.Detail = "first call never happened; sequence: " + sequence(tr)
			break
		}
		for i := first + 1; i < len(tr.Calls); i++ {
			if matches(tr.Calls[i], p.Then) && !sameMessage(tr.Calls[first], tr.Calls[i]) {
				res.Pass, res.Detail = true, fmt.Sprintf("call #%d in a later message than call #%d", i+1, first+1)
				break
			}
		}
		if !res.Pass {
			res.Detail = fmt.Sprintf("no matching call in a message after call #%d; sequence: %s", first+1, sequence(tr))
		}
	case KindMaxCalls:
		end := len(tr.Calls)
		scope := ""
		if p.Then.Tool != "" {
			if i := firstMatch(tr.Calls, 0, p.Then); i >= 0 {
				end, scope = i, fmt.Sprintf(" before call #%d", i+1)
			} else {
				scope = " (the bounding call never happened, so every call counts)"
			}
		}
		n := 0
		for _, c := range tr.Calls[:end] {
			if matches(c, p.Call) {
				n++
			}
		}
		res.Pass = n <= p.Max
		res.Detail = fmt.Sprintf("%d matching calls%s, max %d", n, scope, p.Max)
	case KindSameMessage:
		best := 0
		for _, group := range messageGroups(tr.Calls, p.Call) {
			if len(group) > best {
				best = len(group)
			}
		}
		res.Pass = best >= p.minCalls()
		res.Detail = fmt.Sprintf("most matching calls in one assistant message: %d, want %d", best, p.minCalls())
	case KindFirstCallInput:
		i := firstMatch(tr.Calls, 0, p.Call)
		if i < 0 {
			res.Detail = "no matching call; sequence: " + sequence(tr)
			break
		}
		res.Pass, res.Detail = evalFirstCallInput(p, tr.Calls[i])
		if res.Detail == "" {
			res.Detail = fmt.Sprintf("call #%d %s", i+1, tr.Calls[i].Name)
		} else {
			res.Detail = fmt.Sprintf("call #%d %s: %s", i+1, tr.Calls[i].Name, res.Detail)
		}
	case KindEditSurfaces:
		i := firstMatch(tr.Calls, 0, p.Call)
		if i < 0 {
			res.Detail = "no matching call; sequence: " + sequence(tr)
			break
		}
		paths, problem := parseEditSurfaces(stringField(tr.Calls[i].Input, "prompt"))
		if problem != "" {
			res.Detail = fmt.Sprintf("call #%d %s: %s", i+1, tr.Calls[i].Name, problem)
		} else {
			res.Pass, res.Detail = true, fmt.Sprintf("call #%d declares %s", i+1, strings.Join(paths, ", "))
		}
	case KindDisjointSurfaces:
		groups := messageGroups(tr.Calls, p.Call)
		if len(groups) == 0 {
			res.Detail = "no assistant message issued two matching calls; sequence: " + sequence(tr)
		}
		var details []string
		for _, group := range groups {
			if len(group) < p.minCalls() {
				continue
			}
			problem := surfacesOverlap(tr.Calls, group)
			if problem == "" {
				res.Pass, res.Detail = true, fmt.Sprintf("%d launches in one message with disjoint surfaces", len(group))
				break
			}
			details = append(details, problem)
		}
		if !res.Pass && len(groups) > 0 {
			if len(details) == 0 {
				details = append(details, "no assistant message issued two matching calls")
			}
			res.Detail = strings.Join(details, "; ")
		}
	case KindTextMatches:
		re, err := regexp.Compile(p.Re)
		if err != nil {
			res.Detail = "invalid regex: " + err.Error()
			break
		}
		if re.MatchString(tr.FinalText) {
			res.Pass = true
		} else {
			res.Detail = "final text did not match: " + truncate(tr.FinalText, 160)
		}
	case KindAnyOf:
		var details []string
		for _, b := range p.Any {
			r := EvalPredicate(b, tr)
			if r.Pass {
				res.Pass, res.Detail, res.Branch = true, "branch passed: "+r.Desc, b.Label
				if b.Label != "" {
					res.Detail = "branch passed [" + b.Label + "]: " + r.Desc
				}
				return res
			}
			details = append(details, r.Desc+": "+r.Detail)
		}
		res.Detail = strings.Join(details, "; ")
	case KindAllOf:
		res.Pass = len(p.Any) > 0
		var details []string
		for _, b := range p.Any {
			if r := EvalPredicate(b, tr); !r.Pass {
				res.Pass = false
				details = append(details, r.Desc+": "+r.Detail)
			}
		}
		if res.Pass {
			res.Detail = "every part passed"
		} else {
			res.Detail = strings.Join(details, "; ")
		}
	default:
		res.Detail = "unknown predicate kind " + p.Kind
	}
	return res
}

func firstMatch(calls []ToolCall, from int, m Matcher) int {
	for i := from; i < len(calls); i++ {
		if matches(calls[i], m) {
			return i
		}
	}
	return -1
}

func matches(c ToolCall, m Matcher) bool {
	name, err := regexp.Compile(m.Tool)
	if err != nil || !name.MatchString(c.Name) {
		return false
	}
	if m.ExceptPathRe != "" {
		ex, err := regexp.Compile(m.ExceptPathRe)
		if err != nil {
			return false
		}
		if p := targetPath(c); p != "" && ex.MatchString(p) {
			return false
		}
	}
	if m.InputRe == "" {
		return true
	}
	in, err := regexp.Compile(m.InputRe)
	return err == nil && in.MatchString(compactJSON(c.Input))
}

// sameMessage reports whether two calls were issued by one assistant message.
// A call whose message is unknown (Msg 0) shares a message with none.
func sameMessage(a, b ToolCall) bool { return a.Msg != 0 && a.Msg == b.Msg }

// messageGroups returns, per assistant message in order, the indexes of the
// calls matching m. Calls with an unknown message form groups of one.
func messageGroups(calls []ToolCall, m Matcher) [][]int {
	var groups [][]int
	last := -1
	for i, c := range calls {
		if !matches(c, m) {
			continue
		}
		if last >= 0 && sameMessage(calls[last], c) {
			groups[len(groups)-1] = append(groups[len(groups)-1], i)
		} else {
			groups = append(groups, []int{i})
		}
		last = i
	}
	return groups
}

// stringField returns the decoded value of a top-level string field of a
// call input, or "" when it is absent or not a string.
func stringField(input json.RawMessage, field string) string {
	var obj map[string]json.RawMessage
	if json.Unmarshal(input, &obj) != nil {
		return ""
	}
	var v string
	if json.Unmarshal(obj[field], &v) != nil {
		return ""
	}
	return v
}

// evalFirstCallInput applies the first_call_input checks to one call. The
// detail is empty on a pass.
func evalFirstCallInput(p Predicate, c ToolCall) (bool, string) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(c.Input, &obj); err != nil {
		return false, "input is not a JSON object"
	}
	for _, k := range p.NoKeys {
		if _, ok := obj[k]; ok {
			return false, fmt.Sprintf("input has key %q: %s", k, truncate(string(obj[k]), 60))
		}
	}
	value := compactJSON(c.Input)
	if p.Field != "" {
		raw, ok := obj[p.Field]
		if !ok || json.Unmarshal(raw, &value) != nil {
			return false, fmt.Sprintf("input has no string field %q", p.Field)
		}
	}
	if p.Re != "" {
		re, err := regexp.Compile(p.Re)
		if err != nil {
			return false, "invalid regex: " + err.Error()
		}
		if !re.MatchString(value) {
			return false, "did not match /" + p.Re + "/: " + truncate(value, 160)
		}
	}
	if p.NotRe != "" {
		re, err := regexp.Compile(p.NotRe)
		if err != nil {
			return false, "invalid regex: " + err.Error()
		}
		if loc := re.FindString(value); re.MatchString(value) {
			return false, "matched forbidden /" + p.NotRe + "/: " + truncate(loc, 80)
		}
	}
	return true, ""
}

// targetPath returns the cleaned file_path or notebook_path of a call, or "".
func targetPath(c ToolCall) string {
	var in struct {
		FilePath     string `json:"file_path"`
		NotebookPath string `json:"notebook_path"`
	}
	if json.Unmarshal(c.Input, &in) != nil {
		return ""
	}
	p := in.FilePath
	if p == "" {
		p = in.NotebookPath
	}
	if p == "" {
		return ""
	}
	return filepath.ToSlash(filepath.Clean(p))
}

func compactJSON(raw json.RawMessage) string {
	var buf bytes.Buffer
	if err := json.Compact(&buf, raw); err != nil {
		return string(raw)
	}
	return buf.String()
}

func sequence(tr *Transcript) string {
	if len(tr.Calls) == 0 {
		return "(no tool calls)"
	}
	return strings.Join(tr.Sequence(), ",")
}

func deniedSuffix(c ToolCall) string {
	if c.Denied {
		return " (denied)"
	}
	return ""
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

// ValidatePredicate checks that a predicate is well-formed: known kind,
// required fields present, every regex compiles.
func ValidatePredicate(p Predicate) error {
	checkMatcher := func(m Matcher, what string) error {
		if m.Tool == "" {
			return fmt.Errorf("%s: tool regex is empty", what)
		}
		if _, err := regexp.Compile(m.Tool); err != nil {
			return fmt.Errorf("%s: tool regex: %w", what, err)
		}
		if m.InputRe != "" {
			if _, err := regexp.Compile(m.InputRe); err != nil {
				return fmt.Errorf("%s: input regex: %w", what, err)
			}
		}
		if m.ExceptPathRe != "" {
			if _, err := regexp.Compile(m.ExceptPathRe); err != nil {
				return fmt.Errorf("%s: except-path regex: %w", what, err)
			}
		}
		return nil
	}
	switch p.Kind {
	case KindMustCall, KindMustNotCall:
		return checkMatcher(p.Call, p.Kind)
	case KindMustCallBefore, KindMustCallAfter:
		if err := checkMatcher(p.Call, p.Kind+" first"); err != nil {
			return err
		}
		return checkMatcher(p.Then, p.Kind+" then")
	case KindMustCallAfterReturn:
		if err := checkMatcher(p.Call, p.Kind+" first"); err != nil {
			return err
		}
		return checkMatcher(p.Then, p.Kind+" then")
	case KindMaxCalls:
		if p.Max < 0 {
			return fmt.Errorf("%s: max is negative", p.Kind)
		}
		if p.Then.Tool != "" {
			if err := checkMatcher(p.Then, p.Kind+" before"); err != nil {
				return err
			}
		}
		return checkMatcher(p.Call, p.Kind)
	case KindSameMessage, KindEditSurfaces, KindDisjointSurfaces:
		return checkMatcher(p.Call, p.Kind)
	case KindFirstCallInput:
		if p.Re == "" && p.NotRe == "" && len(p.NoKeys) == 0 {
			return fmt.Errorf("%s: nothing to check (no regex and no key)", p.Kind)
		}
		for _, re := range []string{p.Re, p.NotRe} {
			if _, err := regexp.Compile(re); err != nil {
				return fmt.Errorf("%s: %w", p.Kind, err)
			}
		}
		for _, k := range p.NoKeys {
			if k == "" {
				return fmt.Errorf("%s: empty key name", p.Kind)
			}
		}
		return checkMatcher(p.Call, p.Kind)
	case KindTextMatches:
		if p.Re == "" {
			return fmt.Errorf("%s: regex is empty", p.Kind)
		}
		if _, err := regexp.Compile(p.Re); err != nil {
			return fmt.Errorf("%s: %w", p.Kind, err)
		}
		return nil
	case KindAnyOf, KindAllOf:
		if len(p.Any) == 0 {
			return fmt.Errorf("%s: no branches", p.Kind)
		}
		for i, b := range p.Any {
			if err := ValidatePredicate(b); err != nil {
				return fmt.Errorf("%s branch %d: %w", p.Kind, i, err)
			}
		}
		return nil
	}
	return fmt.Errorf("unknown predicate kind %q", p.Kind)
}
