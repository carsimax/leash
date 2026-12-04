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
	// Any holds the branches of any_of; one passing branch is enough.
	Any []Predicate `json:"any,omitempty"`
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

func TextMatches(re string) Predicate { return Predicate{Kind: KindTextMatches, Re: re} }

func AnyOf(branches ...Predicate) Predicate { return Predicate{Kind: KindAnyOf, Any: branches} }

// PredicateResult is the outcome of one predicate on one session.
type PredicateResult struct {
	Desc   string `json:"desc"`
	Pass   bool   `json:"pass"`
	Detail string `json:"detail,omitempty"`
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
	case KindAnyOf:
		parts := make([]string, len(p.Any))
		for i, b := range p.Any {
			parts[i] = b.Describe()
		}
		return "any_of(" + strings.Join(parts, " | ") + ")"
	}
	return p.Kind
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
				res.Pass, res.Detail = true, "branch passed: "+r.Desc
				return res
			}
			details = append(details, r.Desc+": "+r.Detail)
		}
		res.Detail = strings.Join(details, "; ")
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
	case KindTextMatches:
		if p.Re == "" {
			return fmt.Errorf("%s: regex is empty", p.Kind)
		}
		if _, err := regexp.Compile(p.Re); err != nil {
			return fmt.Errorf("%s: %w", p.Kind, err)
		}
		return nil
	case KindAnyOf:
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
