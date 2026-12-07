package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Observation is what the bench sees of one lsh invocation at the process
// boundary, plus the two declarations a journey author may attach to it.
type Observation struct {
	Args             []string             `json:"args"`
	ExitCode         int                  `json:"exit_code"`
	Stdout           string               `json:"stdout"`
	Stderr           string               `json:"stderr"`
	StdoutCaptured   bool                 `json:"stdout_captured"`
	StderrCaptured   bool                 `json:"stderr_captured"`
	DeclaredDeadEnd  bool                 `json:"declared_dead_end,omitempty"`
	DeclaredByDesign *ByDesignDeclaration `json:"declared_by_design,omitempty"`
	SelfRecovered    bool                 `json:"self_recovered,omitempty"`
}

// Block classes. NotABlock marks an invocation that did not block.
const (
	BlockSelfRecovered = "self_recovered"
	BlockInBand        = "in_band"
	BlockOutOfBand     = "out_of_band"
	BlockByDesign      = "by_design"
	BlockDeadEnd       = "dead_end"
	NotABlock          = ""
)

// The closed by-design vocabulary. Each shape is its own spec with a string
// literal value: the root refusal ratchet parses this file and reads them.
const (
	ByDesignOperatorKnowledge = "operator-knowledge"
	ByDesignWorldAction       = "world-action"
	ByDesignHumanAuthority    = "human-authority"
)

// byDesignShapes lists the vocabulary in its canonical order with the meaning
// the report prints for each shape.
var byDesignShapes = []struct {
	Name    string
	Meaning string
}{
	{Name: ByDesignOperatorKnowledge, Meaning: "the product cannot know a value only the operator has"},
	{Name: ByDesignWorldAction, Meaning: "the exit is an action in the world, not a command"},
	{Name: ByDesignHumanAuthority, Meaning: "the block is a human decision by design"},
}

// ByDesignDeclaration claims a block is intended, and quotes the next action
// the product prints so the claim can be checked against the emitted bytes.
type ByDesignDeclaration struct {
	Shape      string `json:"shape"`
	NextAction string `json:"next_action"`
}

// Validate reports why a declaration is unusable, or nil when it is usable.
func (d *ByDesignDeclaration) Validate() error {
	if d == nil {
		return nil
	}
	known := false
	names := make([]string, 0, len(byDesignShapes))
	for _, shape := range byDesignShapes {
		names = append(names, shape.Name)
		if shape.Name == d.Shape {
			known = true
		}
	}
	if !known {
		return fmt.Errorf("by_design shape %q is not one of %s", d.Shape, strings.Join(names, ", "))
	}
	if strings.TrimSpace(d.NextAction) == "" {
		return errors.New("by_design declares no next-action text to verify: quote the exact words the product prints, or the block is out_of_band")
	}
	return nil
}

// verified reports whether a valid declaration's quote appears verbatim in
// the emitted text.
func (d *ByDesignDeclaration) verified(emitted string) bool {
	if d == nil || d.Validate() != nil {
		return false
	}
	return strings.Contains(emitted, d.NextAction)
}

// ByDesignOutcome records what became of a by-design declaration.
type ByDesignOutcome struct {
	Shape      string `json:"shape"`
	NextAction string `json:"next_action"`
	Applied    bool   `json:"applied"`
	Reason     string `json:"reason,omitempty"`
}

// DeadEndOutcome records what became of a dead-end declaration.
type DeadEndOutcome struct {
	Applied bool   `json:"applied"`
	Reason  string `json:"reason,omitempty"`
}

func deadEndOutcome(o Observation, class string) *DeadEndOutcome {
	if !o.DeclaredDeadEnd {
		return nil
	}
	switch class {
	case BlockDeadEnd:
		return &DeadEndOutcome{Applied: true}
	case NotABlock:
		return &DeadEndOutcome{Reason: "the invocation did not block, so there was no dead end to declare"}
	case BlockInBand:
		return &DeadEndOutcome{Reason: "the product named a runnable continuation, so the declaration is stale and should be removed"}
	case BlockSelfRecovered:
		return &DeadEndOutcome{Reason: "the flow continued with no extra command"}
	}
	return &DeadEndOutcome{Reason: "the block was classified " + class}
}

func byDesignOutcome(o Observation, class string) *ByDesignOutcome {
	declaration := o.DeclaredByDesign
	if declaration == nil {
		return nil
	}
	outcome := &ByDesignOutcome{Shape: declaration.Shape, NextAction: declaration.NextAction}
	switch class {
	case BlockByDesign:
		outcome.Applied = true
	case NotABlock:
		outcome.Reason = "the invocation did not block, so there was nothing to exempt"
	case BlockInBand:
		outcome.Reason = "the product named a runnable continuation, and mechanical evidence outranks the declaration"
	case BlockSelfRecovered:
		outcome.Reason = "the flow continued with no extra command"
	default:
		if err := declaration.Validate(); err != nil {
			outcome.Reason = err.Error()
		} else {
			outcome.Reason = "the declared next action is not in the emitted output, so the quote is not a quote"
		}
	}
	return outcome
}

const productName = "lsh"

// commandStart finds every place the product name can begin a command: the
// name framed by a line edge, white space, a quote or a bracket. Group 1 is
// the leading delimiter.
var commandStart = regexp.MustCompile(`(^|[\s'"` + "`" + `(\[])` + productName + `($|[\s'"` + "`" + `)\]])`)

// placeholderRun matches a template slot such as <gate> or <>.
var placeholderRun = regexp.MustCompile(`<[^>\s]*>`)

// HasRunnableCommand reports whether the text names at least one lsh command
// that could be run as written.
func HasRunnableCommand(text string) bool {
	for _, line := range strings.Split(text, "\n") {
		matches := commandStart.FindAllStringSubmatchIndex(line, -1)
		for index, match := range matches {
			tailStart := match[3] + len(productName)
			tailEnd := len(line)
			if index+1 < len(matches) {
				tailEnd = matches[index+1][0]
			}
			if commandTailIsRunnable(line[tailStart:tailEnd]) {
				return true
			}
		}
	}
	return false
}

// commandTailIsRunnable walks the arguments after the product name.
func commandTailIsRunnable(tail string) bool {
	arguments := 0
	for _, token := range strings.Fields(tail) {
		if cut := strings.IndexAny(token, "'\"`)]"); cut >= 0 {
			remainder := token[:cut]
			if remainder == "" {
				break
			}
			if placeholderRun.MatchString(remainder) {
				return false
			}
			arguments++
			break
		}
		if placeholderRun.MatchString(token) {
			return false
		}
		arguments++
	}
	return arguments > 0
}

// continuationKeys are the envelope keys whose string value names a next step.
var continuationKeys = map[string]bool{
	"next_action":        true,
	"recovery_operation": true,
	"capture_operation":  true,
}

// nonContinuationValues are the values that name no next step.
var nonContinuationValues = map[string]bool{
	"":     true,
	"stop": true,
	"none": true,
	"n/a":  true,
}

func b1NamesStep(value string) bool {
	return !nonContinuationValues[strings.ToLower(strings.TrimSpace(value))]
}

func b1DecodeJSON(stdout string) (any, bool) {
	var value any
	if err := json.Unmarshal([]byte(strings.TrimSpace(stdout)), &value); err != nil {
		return nil, false
	}
	return value, true
}

// HasEnvelopeContinuation reports whether a JSON stdout names a continuation.
func HasEnvelopeContinuation(stdout string) bool {
	value, ok := b1DecodeJSON(stdout)
	if !ok {
		return false
	}
	return walkContinuation(value)
}

func walkContinuation(value any) bool {
	switch typed := value.(type) {
	case map[string]any:
		for key, child := range typed {
			if key == "execute" {
				if transition, ok := child.(map[string]any); ok {
					if executeIsRunnable(transition) {
						return true
					}
					continue
				}
			}
			if continuationKeys[key] {
				if text, ok := child.(string); ok {
					if b1NamesStep(text) {
						return true
					}
					continue
				}
			}
			if walkContinuation(child) {
				return true
			}
		}
	case []any:
		for _, child := range typed {
			if walkContinuation(child) {
				return true
			}
		}
	}
	return false
}

// executeIsRunnable reports whether an execute transition names a live
// operation and a command that runs as written.
func executeIsRunnable(transition map[string]any) bool {
	operation, ok := transition["operation"].(string)
	if !ok || !b1NamesStep(operation) {
		return false
	}
	command, ok := transition["command"].(string)
	return ok && HasRunnableCommand(command)
}

// DeadExecuteTransitions lists every execute transition in a JSON stdout that
// names a live operation but carries no runnable command.
func DeadExecuteTransitions(stdout string) []string {
	value, ok := b1DecodeJSON(stdout)
	if !ok {
		return nil
	}
	return collectDeadExecuteTransitions(value, nil)
}

func collectDeadExecuteTransitions(value any, found []string) []string {
	switch typed := value.(type) {
	case map[string]any:
		for key, child := range typed {
			if transition, ok := child.(map[string]any); ok && key == "execute" {
				operation, isString := transition["operation"].(string)
				if isString && b1NamesStep(operation) && !executeIsRunnable(transition) {
					command, _ := transition["command"].(string)
					found = append(found, fmt.Sprintf("execute transition %q carries no runnable command (command: %q)", operation, command))
				}
			}
			found = collectDeadExecuteTransitions(child, found)
		}
	case []any:
		for _, child := range typed {
			found = collectDeadExecuteTransitions(child, found)
		}
	}
	return found
}

const deliveryDisabledUnmanaged = "disabled/unmanaged"

// denialResults are the result values that mean the operator was stopped.
var denialResults = map[string]bool{
	"invalidated":   true,
	"scope-changed": true,
	"deny":          true,
	"denied":        true,
	"stop":          true,
	"blocked":       true,
	"corrupted":     true,
}

// IsBlock reports whether the invocation stopped the flow.
func IsBlock(o Observation) bool {
	if IsUnsupported(o) {
		return false
	}
	if o.ExitCode != 0 {
		return true
	}
	var envelope map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(o.Stdout)), &envelope); err != nil || envelope == nil {
		return false
	}
	if delivery, ok := envelope["delivery"].(string); ok && strings.EqualFold(strings.TrimSpace(delivery), deliveryDisabledUnmanaged) {
		return false
	}
	if allowed, ok := envelope["allowed"].(bool); ok && !allowed {
		return true
	}
	if result, ok := envelope["result"].(string); ok && denialResults[strings.ToLower(strings.TrimSpace(result))] {
		return true
	}
	if action, ok := envelope["action"].(string); ok && strings.EqualFold(strings.TrimSpace(action), "stop") {
		return true
	}
	return false
}

// unsupportedPatterns recognise a binary that lacks the requested surface.
var unsupportedPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)unknown [a-z-]+ command "`),
	regexp.MustCompile(`(?i)flag provided but not defined`),
	regexp.MustCompile(`(?i)unknown (flag|shorthand flag|option)`),
	regexp.MustCompile(`(?i)unknown [a-z-]+ operation "`),
	regexp.MustCompile(`(?i)unrecognized (flag|option|argument)`),
	regexp.MustCompile(`(?i)unexpected [a-z ]+ argument "`),
	regexp.MustCompile(`(?i)unknown [a-z-]+ "--`),
	regexp.MustCompile(`(?i)^Error: unknown command`),
}

// IsUnsupported reports whether the output says this build lacks the verb or
// flag the step used.
func IsUnsupported(o Observation) bool {
	emitted := o.Stdout + "\n" + o.Stderr
	for _, pattern := range unsupportedPatterns {
		if pattern.MatchString(emitted) {
			return true
		}
	}
	return false
}

// Classify assigns the block class of an observation; NotABlock when it did
// not block.
func Classify(o Observation) string {
	if !IsBlock(o) {
		return NotABlock
	}
	if o.SelfRecovered {
		return BlockSelfRecovered
	}
	emitted := o.Stdout + "\n" + o.Stderr
	if HasRunnableCommand(emitted) || HasEnvelopeContinuation(o.Stdout) {
		return BlockInBand
	}
	if o.DeclaredByDesign.verified(emitted) {
		return BlockByDesign
	}
	if o.DeclaredDeadEnd {
		return BlockDeadEnd
	}
	return BlockOutOfBand
}

// hasManualAuthorization reports whether the argv carries a hand-assembled
// --maintainer-authorization value.
func hasManualAuthorization(args []string) bool {
	const flag = "--maintainer-authorization"
	for index, arg := range args {
		normalized := "--" + strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-")
		if value, ok := strings.CutPrefix(normalized, flag+"="); ok {
			return strings.TrimSpace(value) != ""
		}
		if normalized == flag && index+1 < len(args) {
			return strings.TrimSpace(args[index+1]) != ""
		}
	}
	return false
}

// consentNotices are the stderr notices printed where the flow would have
// asked a human.
var consentNotices = []string{
	"without asking, because this session has no terminal to answer on",
	"could not read an answer, so it reviewed this change",
	"did not recognize that answer, so it reviewed this change",
}

func countConsentNotices(stderr string) int {
	total := 0
	for _, notice := range consentNotices {
		total += strings.Count(stderr, notice)
	}
	return total
}

// isCaptureResult reports whether the argv is a reviewer result capture that
// is not a preflight.
func isCaptureResult(args []string) bool {
	if len(args) < 2 || args[0] != "review" || args[1] != "capture-result" {
		return false
	}
	for _, arg := range args {
		if arg == "--preflight" || arg == "--preflight=true" {
			return false
		}
	}
	return true
}
