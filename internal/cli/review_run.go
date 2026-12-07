package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// ReviewRunSchema identifies the one document `lsh review run` prints.
const ReviewRunSchema = "lsh.review-run/v1"

// reviewRunTransitionLimit bounds how many provider transitions one run follows.
const reviewRunTransitionLimit = 24

// reviewRunDispatch runs one provider operation and returns its stdout.
// Tests replace it; the default (set in init to avoid an initialization
// cycle through RunReview) runs the operation in process.
var reviewRunDispatch func(context.Context, []string) ([]byte, error)

func init() {
	reviewRunDispatch = r9DispatchInProcess
}

func r9DispatchInProcess(_ context.Context, args []string) ([]byte, error) {
	var out bytes.Buffer
	err := RunReview(args, &out)
	return out.Bytes(), err
}

const (
	reviewRunOutcomeClosed            = "closed"
	reviewRunOutcomeNotDue            = "not-due"
	reviewRunOutcomeConsentRequired   = "consent-required"
	reviewRunOutcomeInputRequired     = "input-required"
	reviewRunOutcomeSelectionRequired = "selection-required"
	reviewRunOutcomeStopped           = "stopped"
	reviewRunOutcomeRepeatedCapture   = "repeated-capture"
	reviewRunOutcomeHandoff           = "handoff"
	reviewRunOutcomeTransitionLimit   = "transition-limit"
	reviewRunOutcomeBlocked           = "blocked"
	reviewRunOutcomeBindingDrift      = "binding-drift"
)

// reviewRunCauseLimit caps the bytes of one recorded capture failure cause.
const reviewRunCauseLimit = 500

const (
	r9RunDetails              = "Drive one native review in one call: assess, then follow only the provider's next_transition (start, status, concurrent captures, acknowledge) and print one lsh.review-run/v1 JSON result. Consent is never answered here: a consent-required outcome carries the provider envelope unchanged; run the human's chosen invocation, then resume with --lineage."
	r9RunConsentResumeMessage = "nothing was persisted and no lineage exists yet: run the human's chosen invocation, then resume with `lsh review run --lineage <lineage_id from its output>`"
	r9ExternalSelectPrefix    = "external.select_"
	r9OperationStart          = "review.start"
	r9OperationStatus         = "review.status"
	r9OperationAcknowledge    = "review.acknowledge-approved"
	r9AcknowledgedBurned      = "burned"
	r9StatusVerb              = "status"
)

type ReviewRunResult struct {
	Schema         string             `json:"schema"`
	Outcome        string             `json:"outcome"`
	ReasonCode     string             `json:"reason_code,omitempty"`
	Message        string             `json:"message,omitempty"`
	LineageID      string             `json:"lineage_id,omitempty"`
	TargetIdentity string             `json:"target_identity,omitempty"`
	Result         json.RawMessage    `json:"result,omitempty"`
	Failures       []reviewRunFailure `json:"failures,omitempty"`
	Steps          []reviewRunStep    `json:"steps"`
}

type reviewRunFailure struct {
	Operation string `json:"operation"`
	Cause     string `json:"cause"`
}

type reviewRunStep struct {
	Operation string `json:"operation"`
	ElapsedMS int64  `json:"elapsed_ms"`
	Failed    bool   `json:"failed,omitempty"`
}

// reviewRunEnvelope is the part of any provider output the runner routes on.
type reviewRunEnvelope struct {
	Schema             string                     `json:"schema"`
	Action             string                     `json:"action"`
	LineageID          string                     `json:"lineage_id"`
	TargetIdentity     string                     `json:"target_identity"`
	Authority          json.RawMessage            `json:"authority"`
	NextTransition     *ReviewNextTransition      `json:"next_transition"`
	StatusContinuation *ReviewTransitionExecution `json:"status_continuation"`
}

// authorityLineage is the lineage of an object-shaped authority member.
func (envelope reviewRunEnvelope) authorityLineage() string {
	var authority struct {
		LineageID string `json:"lineage_id"`
	}
	if json.Unmarshal(envelope.Authority, &authority) != nil {
		return ""
	}
	return authority.LineageID
}

type r9RunOptions struct {
	cwd, agent, baseRef, lenses, lensesReason, lineage, escalateItem, escalateReason string
}

// RunReviewRun is `lsh review run`.
func RunReviewRun(args []string, stdout io.Writer) error {
	flags := newReviewFlagSet("review run", stdout, r9RunDetails)
	var options r9RunOptions
	flags.StringVar(&options.cwd, "cwd", ".", "repository path")
	flags.StringVar(&options.agent, "agent", string(model.AgentClaudeCode), "runtime identity carried on the lifecycle")
	flags.StringVar(&options.baseRef, "base-ref", "", "optional base revision for a committed-only review")
	committedOnly := flags.Bool("committed-only", false, "acknowledge that --base-ref selects committed-only scope")
	flags.StringVar(&options.lenses, "lenses", "", "lenses to select at START (comma separated)")
	flags.StringVar(&options.lensesReason, "lenses-reason", "", "one-line reason for --lenses")
	flags.StringVar(&options.lineage, "lineage", "", "resume an existing transaction (after the human ran the chosen consent invocation)")
	flags.StringVar(&options.escalateItem, "escalate-item", "", "raise the candidate to high risk citing one item (1-6)")
	flags.StringVar(&options.escalateReason, "escalate-reason", "", "one-line reason for --escalate-item")
	consent := flags.String("consent", "", "refused: this command never answers consent")
	if err := parseReviewFlags(flags, args); err != nil {
		return err
	}
	if reviewHelpRequested(args) {
		return nil
	}
	if flags.NArg() > 0 {
		return r9RunRefusal(fmt.Sprintf("unexpected review run argument %q", flags.Arg(0)))
	}
	if reviewFlagProvided(args, "--consent") || *consent != "" {
		return reviewPreflightError(errors.New("review run never answers consent: when it returns consent-required, show the provider envelope to the human, run the selected invocation yourself, then resume with `lsh review run --lineage <id>`"))
	}
	if (options.baseRef != "") != *committedOnly {
		return r9RunRefusal("--base-ref and --committed-only must be supplied together")
	}
	if (options.lenses != "") != (options.lensesReason != "") {
		return r9RunRefusal("--lenses and --lenses-reason must be supplied together")
	}
	if (options.escalateItem != "") != (options.escalateReason != "") {
		return r9RunRefusal("--escalate-item and --escalate-reason must be supplied together")
	}
	if options.lineage != "" && (options.lenses != "" || options.escalateItem != "") {
		return r9RunRefusal("--lenses and --escalate-item apply to a fresh review; an existing lineage keeps its frozen choices")
	}
	runner := &reviewRunner{ctx: context.Background(), options: options, boundLineage: options.lineage, slots: map[string]r9SlotState{}}
	return encodeReviewJSON(stdout, runner.run())
}

func r9RunRefusal(text string) error {
	return reviewPreflightError(fmt.Errorf("%s; run `lsh review run --help` for the closed command form", text))
}

// r9SlotState is what one run remembers about a capture slot.
type r9SlotState int

const (
	r9SlotFresh r9SlotState = iota
	r9SlotFailedOnce
	r9SlotExhausted
)

// reviewRunner holds the state of one `review run`.
type reviewRunner struct {
	ctx          context.Context
	options      r9RunOptions
	started      bool
	boundLineage string
	boundTarget  string
	steps        []reviewRunStep
	failures     []reviewRunFailure
	slots        map[string]r9SlotState
}

// r9Call is one provider output and its error.
type r9Call struct {
	out []byte
	err error
}

func (runner *reviewRunner) run() ReviewRunResult {
	var current r9Call
	if runner.options.lineage != "" {
		current = runner.call(runner.boundStatusArgs())
	} else {
		next, result, done := runner.assess()
		if done {
			return result
		}
		current = runner.call(next)
	}
	for range reviewRunTransitionLimit {
		next, result, done := runner.follow(current)
		if done {
			return result
		}
		current = next
	}
	return runner.finish(reviewRunOutcomeTransitionLimit, "", current.out, nil)
}

// call dispatches one operation and records its step.
func (runner *reviewRunner) call(args []string) r9Call {
	started := time.Now()
	out, err := reviewRunDispatch(runner.ctx, args)
	runner.steps = append(runner.steps, reviewRunStep{Operation: args[0], ElapsedMS: time.Since(started).Milliseconds()})
	return r9Call{out: out, err: err}
}

func (runner *reviewRunner) boundStatusArgs() []string {
	args := []string{r9StatusVerb, "--cwd=" + runner.options.cwd, "--contract=" + ReviewIntegrationContractV2,
		"--agent=" + runner.options.agent, "--next-transition=true"}
	if runner.boundLineage != "" {
		args = append(args, "--lineage="+runner.boundLineage)
	}
	return append(args, runner.baseRefArgs()...)
}

func (runner *reviewRunner) baseRefArgs() []string {
	if runner.options.baseRef == "" {
		return nil
	}
	return []string{"--base-ref=" + runner.options.baseRef, "--committed-only=true"}
}

// assess runs the assessment and returns the first STATUS call, or the
// finished result when the run ends here.
func (runner *reviewRunner) assess() ([]string, ReviewRunResult, bool) {
	args := []string{"assess", "--cwd=" + runner.options.cwd, "--agent=" + runner.options.agent, "--json=true"}
	args = append(args, runner.baseRefArgs()...)
	if runner.options.escalateItem != "" {
		args = append(args, "--escalate-item="+runner.options.escalateItem, "--escalate-reason="+runner.options.escalateReason)
	}
	current := runner.call(args)
	if current.err != nil {
		return nil, runner.finish(reviewRunOutcomeBlocked, "", current.out, current.err), true
	}
	var assessment ReviewAssessmentResult
	if json.Unmarshal(bytes.TrimSpace(current.out), &assessment) != nil || assessment.Schema != ReviewAssessmentSchema {
		return nil, runner.finish(reviewRunOutcomeBlocked, "", current.out, nil), true
	}
	if !assessment.ReviewDue {
		return nil, runner.finish(reviewRunOutcomeNotDue, assessment.ReviewDueReason, current.out, nil), true
	}
	if assessment.NextTransition == nil {
		// refusal:by-design operator-knowledge: the provider broke its own assessment invariant; the printed result carries the evidence
		return nil, runner.finish(reviewRunOutcomeBlocked, "", current.out, errors.New("assessment is due but returned no next_transition")), true
	}
	tokens, ok := reviewRunTokens(assessment.NextTransition.Arguments)
	if !ok {
		// refusal:by-design operator-knowledge: the provider broke its own assessment invariant; the printed result carries the evidence
		return nil, runner.finish(reviewRunOutcomeBlocked, "", current.out, errors.New("assessment next_transition carries an argument without a token")), true
	}
	next := append([]string{r9StatusVerb}, tokens...)
	if runner.options.lenses != "" {
		next = append(next, "--lenses="+runner.options.lenses, "--lenses-reason="+runner.options.lensesReason)
	}
	return next, ReviewRunResult{}, false
}

// follow routes one provider output: it either finishes the run or makes the
// next call(s) and returns the output to route next.
func (runner *reviewRunner) follow(current r9Call) (r9Call, ReviewRunResult, bool) {
	trimmed := bytes.TrimSpace(current.out)
	if current.err != nil && !json.Valid(trimmed) {
		return r9Call{}, runner.finish(reviewRunOutcomeBlocked, "", current.out, current.err), true
	}
	var envelope reviewRunEnvelope
	if err := json.Unmarshal(trimmed, &envelope); err != nil {
		return r9Call{}, runner.finish(reviewRunOutcomeBlocked, "", current.out, err), true
	}
	if current.err != nil || envelope.Schema == ReviewIntegrationFailureSchemaV2 {
		return r9Call{}, runner.finish(reviewRunOutcomeBlocked, "", current.out, current.err), true
	}
	if envelope.Schema == ReviewIntegrationConsentSchemaV3 || envelope.Action == reviewConsentActionRequired {
		result := runner.finish(reviewRunOutcomeConsentRequired, "", current.out, nil)
		result.TargetIdentity = envelope.TargetIdentity
		result.Message = r9RunConsentResumeMessage
		return r9Call{}, result, true
	}
	if !runner.bind(envelope) {
		return r9Call{}, runner.finish(reviewRunOutcomeBindingDrift, "", current.out, nil), true
	}
	transition := envelope.NextTransition
	if transition == nil {
		// refusal:by-design operator-knowledge: the provider broke its own routing invariant; the printed result carries the evidence
		return r9Call{}, runner.finish(reviewRunOutcomeBlocked, "", current.out, errors.New("provider returned no next_transition")), true
	}
	switch transition.Kind {
	case reviewNextTransitionStop:
		return r9Call{}, runner.finish(reviewRunOutcomeStopped, transition.ReasonCode, current.out, nil), true
	case reviewNextTransitionExecute:
		return runner.execute(transition, current.out)
	case reviewNextTransitionCollect:
		return runner.collect(transition, current.out)
	default:
		// refusal:by-design operator-knowledge: the provider offered a transition kind this runner does not know; the printed result carries the evidence
		return r9Call{}, runner.finish(reviewRunOutcomeBlocked, "", current.out, fmt.Errorf("unknown next_transition kind %q", transition.Kind)), true
	}
}

// bind records the offered lineage and target, and reports false when either
// differs from one already bound.
func (runner *reviewRunner) bind(envelope reviewRunEnvelope) bool {
	lineage := envelope.LineageID
	if lineage == "" {
		lineage = envelope.authorityLineage()
	}
	if lineage != "" {
		if runner.boundLineage != "" && runner.boundLineage != lineage {
			return false
		}
		runner.boundLineage = lineage
	}
	if target := envelope.TargetIdentity; target != "" {
		if runner.boundTarget != "" && runner.boundTarget != target {
			return false
		}
		runner.boundTarget = target
	}
	return true
}

func (runner *reviewRunner) execute(transition *ReviewNextTransition, details []byte) (r9Call, ReviewRunResult, bool) {
	execution := transition.Execute
	if execution == nil {
		// refusal:by-design operator-knowledge: the provider broke its own routing invariant; the printed result carries the evidence
		return r9Call{}, runner.finish(reviewRunOutcomeBlocked, "", details, errors.New("execute transition has no execute body")), true
	}
	handoff := func() (r9Call, ReviewRunResult, bool) {
		return r9Call{}, runner.finish(reviewRunOutcomeHandoff, "", details, nil), true
	}
	tokens, complete := reviewRunTokens(execution.Arguments)
	verb, known := reviewTransitionCommandVerb(execution.Operation)
	if !complete || !known {
		return handoff()
	}
	args := append([]string{verb}, tokens...)
	switch execution.Operation {
	case r9OperationStart:
		if runner.started || runner.boundLineage != "" {
			return handoff()
		}
		runner.started = true
		return runner.call(args), ReviewRunResult{}, false
	case r9OperationStatus:
		return runner.call(args), ReviewRunResult{}, false
	case r9OperationAcknowledge:
		return runner.acknowledge(args, details)
	default:
		return handoff()
	}
}

func (runner *reviewRunner) acknowledge(args []string, details []byte) (r9Call, ReviewRunResult, bool) {
	if runner.boundLineage == "" || runner.boundTarget == "" {
		// refusal:by-design operator-knowledge: the provider offered closure before binding the review; the printed result carries the evidence
		return r9Call{}, runner.finish(reviewRunOutcomeBlocked, "", details, errors.New("acknowledgement offered before a lineage and target were bound")), true
	}
	current := runner.call(args)
	var acknowledged reviewAcknowledgedResult
	decodeErr := json.Unmarshal(bytes.TrimSpace(current.out), &acknowledged)
	if current.err == nil && decodeErr == nil && acknowledged.Schema == reviewAcknowledgedSchema && acknowledged.Authority == r9AcknowledgedBurned &&
		acknowledged.LineageID == runner.boundLineage && acknowledged.TargetIdentity == runner.boundTarget {
		return r9Call{}, runner.finish(reviewRunOutcomeClosed, "", current.out, nil), true
	}
	return r9Call{}, runner.finish(reviewRunOutcomeBlocked, "", current.out, current.err), true
}

// r9Slot is one native capture of a collect transition.
type r9Slot struct {
	key  string
	args []string
}

func (runner *reviewRunner) collect(transition *ReviewNextTransition, details []byte) (r9Call, ReviewRunResult, bool) {
	stop := func(outcome string) (r9Call, ReviewRunResult, bool) {
		return r9Call{}, runner.finish(outcome, "", details, nil), true
	}
	if transition.CorrectionRequest != nil || transition.Collect == nil || len(transition.Collect.Inputs) == 0 {
		return stop(reviewRunOutcomeInputRequired)
	}
	var slots []r9Slot
	for _, input := range transition.Collect.Inputs {
		operation := input.CaptureOperation
		switch {
		case operation == reviewCaptureResultCaptureOperation || operation == reviewCaptureRefuterCaptureOperation || operation == reviewCaptureValidationCaptureOperation:
			tokens, complete := reviewRunTokens(input.Arguments)
			verb, native := reviewNativeCaptureVerb(operation)
			if !complete || len(tokens) == 0 || !native {
				return stop(reviewRunOutcomeHandoff)
			}
			key := operation + "\x00" + strings.Join(tokens, "\x00")
			slots = append(slots, r9Slot{key: key, args: append([]string{verb}, tokens...)})
		case operation == reviewCaptureCorrectionPlanOperation || operation == reviewCaptureUnachievableCaptureOperation:
			return stop(reviewRunOutcomeInputRequired)
		case strings.HasPrefix(operation, r9ExternalSelectPrefix):
			return stop(reviewRunOutcomeSelectionRequired)
		default:
			return stop(reviewRunOutcomeHandoff)
		}
	}
	seen := make(map[string]bool, len(slots))
	for _, slot := range slots {
		if seen[slot.key] || runner.slots[slot.key] == r9SlotExhausted {
			return stop(reviewRunOutcomeRepeatedCapture)
		}
		seen[slot.key] = true
	}
	continuation := runner.captureAll(slots)
	if continuation != nil && continuation.Operation == r9OperationStatus {
		if tokens, complete := reviewRunTokens(continuation.Arguments); complete {
			return runner.call(append([]string{r9StatusVerb}, tokens...)), ReviewRunResult{}, false
		}
	}
	return runner.call(runner.boundStatusArgs()), ReviewRunResult{}, false
}

// captureAll runs every slot concurrently, records steps, failures and slot
// history in slot order, and returns the last offered status continuation.
func (runner *reviewRunner) captureAll(slots []r9Slot) *ReviewTransitionExecution {
	calls := make([]r9Call, len(slots))
	elapsed := make([]time.Duration, len(slots))
	var group sync.WaitGroup
	for index, slot := range slots {
		group.Add(1)
		go func() {
			defer group.Done()
			started := time.Now()
			out, err := reviewRunDispatch(runner.ctx, slot.args)
			calls[index] = r9Call{out: out, err: err}
			elapsed[index] = time.Since(started)
		}()
	}
	group.Wait()

	var continuation *ReviewTransitionExecution
	for index, slot := range slots {
		current := calls[index]
		failed := reviewRunIsFailure(current)
		runner.steps = append(runner.steps, reviewRunStep{Operation: slot.args[0], ElapsedMS: elapsed[index].Milliseconds(), Failed: failed})
		if failed {
			runner.failures = append(runner.failures, reviewRunFailure{Operation: slot.args[0], Cause: reviewRunCause(current)})
		}
		if failed && runner.slots[slot.key] == r9SlotFresh {
			runner.slots[slot.key] = r9SlotFailedOnce
		} else {
			runner.slots[slot.key] = r9SlotExhausted
		}
		if failed {
			continue
		}
		var envelope reviewRunEnvelope
		if json.Unmarshal(bytes.TrimSpace(current.out), &envelope) == nil && envelope.StatusContinuation != nil {
			continuation = envelope.StatusContinuation
		}
	}
	return continuation
}

// reviewRunIsFailure: the call errored or printed a failure envelope.
func reviewRunIsFailure(current r9Call) bool {
	if current.err != nil {
		return true
	}
	var envelope struct {
		Schema string `json:"schema"`
	}
	return json.Unmarshal(bytes.TrimSpace(current.out), &envelope) == nil && envelope.Schema == ReviewIntegrationFailureSchemaV2
}

// reviewRunCause is the error text, else the trimmed output, capped.
func reviewRunCause(current r9Call) string {
	cause := string(bytes.TrimSpace(current.out))
	if current.err != nil {
		cause = current.err.Error()
	}
	if len(cause) > reviewRunCauseLimit {
		cause = cause[:reviewRunCauseLimit] + "..."
	}
	return cause
}

// reviewRunTokens returns the argv tokens, and false when any argument lacks one.
func reviewRunTokens(arguments []ReviewTransitionArgument) ([]string, bool) {
	tokens := make([]string, 0, len(arguments))
	for _, argument := range arguments {
		if argument.Token == "" {
			return nil, false
		}
		tokens = append(tokens, argument.Token)
	}
	return tokens, true
}

// finish builds the printed result from the deciding output and the run state.
func (runner *reviewRunner) finish(outcome, reasonCode string, details []byte, err error) ReviewRunResult {
	result := ReviewRunResult{
		Schema:         ReviewRunSchema,
		Outcome:        outcome,
		ReasonCode:     reasonCode,
		LineageID:      runner.boundLineage,
		TargetIdentity: runner.boundTarget,
		Failures:       runner.failures,
		Steps:          runner.steps,
	}
	trimmed := bytes.TrimSpace(details)
	if json.Valid(trimmed) {
		result.Result = json.RawMessage(trimmed)
	} else if len(trimmed) > 0 {
		result.Message = string(trimmed)
	}
	if err != nil {
		result.Message = err.Error()
	}
	return result
}
