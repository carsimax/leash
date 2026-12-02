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

// ReviewRunSchema names the one JSON document `lsh review run` prints.
const ReviewRunSchema = "lsh.review-run/v1"

// reviewRunTransitionLimit bounds how many provider transitions one run follows.
const reviewRunTransitionLimit = 24

// Outcomes of `lsh review run`. Only closed means the review finished; every
// other outcome hands the provider's own answer back, unchanged, for the
// orchestrator (or the human) to act on through the manual lifecycle.
const (
	reviewRunClosed            = "closed"
	reviewRunNotDue            = "not-due"
	reviewRunConsentRequired   = "consent-required"
	reviewRunInputRequired     = "input-required"
	reviewRunSelectionRequired = "selection-required"
	reviewRunStopped           = "stopped"
	reviewRunRepeatedCapture   = "repeated-capture"
	reviewRunHandoff           = "handoff"
	reviewRunTransitionLimitOC = "transition-limit"
	reviewRunBlocked           = "blocked"
	reviewRunBindingDrift      = "binding-drift"
)

// reviewRunDispatch runs one `lsh review <args...>` operation in process and
// returns its stdout. It is a variable so tests inject a fake provider.
var reviewRunDispatch func(context.Context, []string) ([]byte, error)

// Assigned in init to break the initialization cycle RunReview -> run -> RunReview.
func init() {
	reviewRunDispatch = func(_ context.Context, args []string) ([]byte, error) {
		var out bytes.Buffer
		err := RunReview(args, &out)
		return out.Bytes(), err
	}
}

type reviewRunStep struct {
	Operation string `json:"operation"`
	ElapsedMS int64  `json:"elapsed_ms"`
	Failed    bool   `json:"failed,omitempty"`
}

// ReviewRunResult is the lsh.review-run/v1 envelope. Result is the provider
// envelope that decided the outcome, byte-for-byte; the runner never edits it.
type ReviewRunResult struct {
	Schema         string          `json:"schema"`
	Outcome        string          `json:"outcome"`
	ReasonCode     string          `json:"reason_code,omitempty"`
	Message        string          `json:"message,omitempty"`
	LineageID      string          `json:"lineage_id,omitempty"`
	TargetIdentity string          `json:"target_identity,omitempty"`
	Result         json.RawMessage `json:"result,omitempty"`
	// Failures names why each failed capture failed (for example a reviewer
	// transport that is not installed), so the caller can act on the cause.
	Failures []reviewRunFailure `json:"failures,omitempty"`
	Steps    []reviewRunStep    `json:"steps"`
}

type reviewRunFailure struct {
	Operation string `json:"operation"`
	Cause     string `json:"cause"`
}

const reviewRunCauseLimit = 500

func reviewRunCause(output []byte, err error) string {
	cause := strings.TrimSpace(string(output))
	if err != nil {
		cause = err.Error()
	}
	if len(cause) > reviewRunCauseLimit {
		cause = cause[:reviewRunCauseLimit] + "..."
	}
	return cause
}

type reviewRunEnvelope struct {
	Schema         string `json:"schema"`
	Action         string `json:"action"`
	LineageID      string `json:"lineage_id"`
	TargetIdentity string `json:"target_identity"`
	Authority      *struct {
		LineageID string `json:"lineage_id"`
	} `json:"authority"`
	NextTransition     *ReviewNextTransition      `json:"next_transition"`
	StatusContinuation *ReviewTransitionExecution `json:"status_continuation"`
}

func (envelope reviewRunEnvelope) lineage() string {
	if envelope.LineageID != "" {
		return envelope.LineageID
	}
	if envelope.Authority != nil {
		return envelope.Authority.LineageID
	}
	return ""
}

// reviewRunTokens returns the provider-issued tokens verbatim, or false when
// any argument lacks one (the runner never rebuilds a token).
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

type reviewRunner struct {
	ctx       context.Context
	cwd       string
	agent     string
	baseRef   string
	lineage   string
	target    string
	started   bool
	steps     []reviewRunStep
	failures  []reviewRunFailure
	attempts  map[string]int // capture slot key -> 1 after a failure, 2 once exhausted
	statusCmd []string
}

func (run *reviewRunner) finish(outcome string, raw []byte, mutate func(*ReviewRunResult)) *ReviewRunResult {
	result := &ReviewRunResult{Schema: ReviewRunSchema, Outcome: outcome, LineageID: run.lineage, TargetIdentity: run.target, Failures: run.failures, Steps: run.steps}
	if trimmed := bytes.TrimSpace(raw); len(trimmed) > 0 {
		if json.Valid(trimmed) {
			result.Result = json.RawMessage(trimmed)
		} else {
			result.Message = string(trimmed)
		}
	}
	if mutate != nil {
		mutate(result)
	}
	return result
}

func (run *reviewRunner) blocked(raw []byte, err error) *ReviewRunResult {
	return run.finish(reviewRunBlocked, raw, func(result *ReviewRunResult) {
		if err != nil {
			result.Message = err.Error()
		}
	})
}

// call runs one operation and records it as a step.
func (run *reviewRunner) call(args []string) ([]byte, error) {
	began := time.Now()
	out, err := reviewRunDispatch(run.ctx, args)
	run.steps = append(run.steps, reviewRunStep{Operation: args[0], ElapsedMS: time.Since(began).Milliseconds(), Failed: err != nil})
	return out, err
}

func (run *reviewRunner) boundStatusArgs() []string {
	args := []string{"status", "--cwd=" + run.cwd, "--contract=" + ReviewIntegrationContractV2, "--agent=" + run.agent, "--next-transition=true", "--lineage=" + run.lineage}
	if run.baseRef != "" {
		args = append(args, "--base-ref="+run.baseRef, "--committed-only=true")
	}
	return args
}

// failureEnvelope reports whether raw is the typed provider failure envelope.
func reviewRunIsFailure(raw []byte) bool {
	var envelope reviewRunEnvelope
	return json.Unmarshal(raw, &envelope) == nil && envelope.Schema == ReviewIntegrationFailureSchemaV2
}

// RunReviewRun drives one native review in one call by following only the
// provider's next_transition. It never answers consent, never rebuilds a token,
// and never invents a result.
func RunReviewRun(args []string, stdout io.Writer) error {
	flags := newReviewFlagSet("review run", stdout, "Drive one native review in one call: assess, then follow only the provider's next_transition (start, status, concurrent captures, acknowledge) and print one lsh.review-run/v1 JSON result. Consent is never answered here: a consent-required outcome carries the provider envelope unchanged; run the human's chosen invocation, then resume with --lineage.")
	cwd := flags.String("cwd", ".", "repository path")
	agent := flags.String("agent", string(model.AgentClaudeCode), "runtime identity carried on the lifecycle")
	baseRef := flags.String("base-ref", "", "optional base revision for a committed-only review")
	committedOnly := flags.Bool("committed-only", false, "acknowledge that --base-ref selects committed-only scope")
	lenses := flags.String("lenses", "", "lenses to select at START (comma separated)")
	lensesReason := flags.String("lenses-reason", "", "one-line reason for --lenses")
	lineage := flags.String("lineage", "", "resume an existing transaction (after the human ran the chosen consent invocation)")
	escalateItem := flags.String("escalate-item", "", "raise the candidate to high risk citing one item (1-6)")
	escalateReason := flags.String("escalate-reason", "", "one-line reason for --escalate-item")
	consent := flags.String("consent", "", "refused: this command never answers consent")
	if err := parseReviewFlags(flags, args); err != nil {
		return err
	}
	if reviewHelpRequested(args) {
		return nil
	}
	if flags.NArg() != 0 {
		return reviewPreflightError(fmt.Errorf("unexpected review run argument %q; run `lsh review run --help` for the closed command form", flags.Arg(0)))
	}
	if reviewFlagProvided(args, "--consent") || *consent != "" {
		return reviewPreflightError(errors.New("review run never answers consent: when it returns consent-required, show the provider envelope to the human, run the selected invocation yourself, then resume with `lsh review run --lineage <id>`"))
	}
	if (*baseRef != "") != *committedOnly {
		return reviewPreflightError(errors.New("--base-ref and --committed-only must be supplied together; run `lsh review run --help` for the closed command form"))
	}
	if (*lenses != "") != (*lensesReason != "") {
		return reviewPreflightError(errors.New("--lenses and --lenses-reason must be supplied together; run `lsh review run --help` for the closed command form"))
	}
	if (*escalateItem != "") != (*escalateReason != "") {
		return reviewPreflightError(errors.New("--escalate-item and --escalate-reason must be supplied together; run `lsh review run --help` for the closed command form"))
	}
	if *lineage != "" && (*lenses != "" || *escalateItem != "") {
		return reviewPreflightError(errors.New("--lenses and --escalate-item apply to a fresh review; an existing lineage keeps its frozen choices; run `lsh review run --help` for the closed command form"))
	}

	run := &reviewRunner{ctx: context.Background(), cwd: *cwd, agent: *agent, baseRef: *baseRef, lineage: *lineage, attempts: map[string]int{}}
	result := run.drive(*lenses, *lensesReason, *escalateItem, *escalateReason)
	return encodeReviewJSON(stdout, result)
}

func (run *reviewRunner) drive(lenses, lensesReason, escalateItem, escalateReason string) *ReviewRunResult {
	var details []byte
	var err error
	if run.lineage == "" {
		assessArgs := []string{"assess", "--cwd=" + run.cwd, "--agent=" + run.agent, "--json=true"}
		if run.baseRef != "" {
			assessArgs = append(assessArgs, "--base-ref="+run.baseRef, "--committed-only=true")
		}
		if escalateItem != "" {
			assessArgs = append(assessArgs, "--escalate-item="+escalateItem, "--escalate-reason="+escalateReason)
		}
		raw, assessErr := run.call(assessArgs)
		var assessment ReviewAssessmentResult
		if assessErr != nil || json.Unmarshal(raw, &assessment) != nil || assessment.Schema != ReviewAssessmentSchema {
			return run.blocked(raw, assessErr)
		}
		if !assessment.ReviewDue {
			return run.finish(reviewRunNotDue, raw, func(result *ReviewRunResult) { result.ReasonCode = assessment.ReviewDueReason })
		}
		if assessment.NextTransition == nil {
			// refusal:by-design operator-knowledge: internal provider-contract invariant; the provider output is shown in the blocked result and no command can repair it
			return run.blocked(raw, errors.New("assessment is due but returned no next_transition"))
		}
		tokens, ok := reviewRunTokens(assessment.NextTransition.Arguments)
		if !ok {
			// refusal:by-design operator-knowledge: internal provider-contract invariant; the provider output is shown in the blocked result and no command can repair it
			return run.blocked(raw, errors.New("assessment next_transition carries an argument without a token"))
		}
		statusArgs := append([]string{"status"}, tokens...)
		if lenses != "" {
			statusArgs = append(statusArgs, "--lenses="+lenses, "--lenses-reason="+lensesReason)
		}
		details, err = run.call(statusArgs)
	} else {
		details, err = run.call(run.boundStatusArgs())
	}

	for count := 0; count < reviewRunTransitionLimit; count++ {
		if err != nil && !reviewRunHasEnvelope(details) {
			return run.blocked(details, err)
		}
		var envelope reviewRunEnvelope
		if jsonErr := json.Unmarshal(details, &envelope); jsonErr != nil {
			return run.blocked(details, jsonErr)
		}
		if err != nil || envelope.Schema == ReviewIntegrationFailureSchemaV2 {
			return run.blocked(details, err)
		}
		if envelope.Schema == ReviewIntegrationConsentSchemaV3 || envelope.Action == reviewConsentActionRequired {
			// Consent persists nothing, so no lineage exists yet: the START invocation the human runs prints it.
			run.target = envelope.TargetIdentity
			return run.finish(reviewRunConsentRequired, details, func(result *ReviewRunResult) {
				result.Message = "nothing was persisted and no lineage exists yet: run the human's chosen invocation, then resume with `lsh review run --lineage <lineage_id from its output>`"
			})
		}
		if offered := envelope.lineage(); offered != "" {
			if run.lineage != "" && run.lineage != offered {
				return run.finish(reviewRunBindingDrift, details, nil)
			}
			run.lineage = offered
		}
		if envelope.TargetIdentity != "" {
			if run.target != "" && run.target != envelope.TargetIdentity {
				return run.finish(reviewRunBindingDrift, details, nil)
			}
			run.target = envelope.TargetIdentity
		}
		transition := envelope.NextTransition
		if transition == nil {
			// refusal:by-design operator-knowledge: internal provider-contract invariant; the provider output is shown in the blocked result and no command can repair it
			return run.blocked(details, errors.New("provider returned no next_transition"))
		}
		switch transition.Kind {
		case reviewNextTransitionStop:
			return run.finish(reviewRunStopped, details, func(result *ReviewRunResult) { result.ReasonCode = transition.ReasonCode })
		case reviewNextTransitionExecute:
			if transition.Execute == nil {
				// refusal:by-design operator-knowledge: internal provider-contract invariant; the provider output is shown in the blocked result and no command can repair it
				return run.blocked(details, errors.New("execute transition has no execute body"))
			}
			operation := transition.Execute.Operation
			tokens, ok := reviewRunTokens(transition.Execute.Arguments)
			verb, known := reviewTransitionCommandVerb(operation)
			if !known || !ok {
				return run.finish(reviewRunHandoff, details, nil)
			}
			switch operation {
			case "review.start":
				if run.started || run.lineage != "" {
					// A fresh START after --lineage means that lineage is consumed or released: the human decides.
					return run.finish(reviewRunHandoff, details, nil)
				}
				run.started = true
			case "review.status":
			case "review.acknowledge-approved":
				if run.lineage == "" || run.target == "" {
					// refusal:by-design operator-knowledge: internal provider-contract invariant; the provider output is shown in the blocked result and no command can repair it
					return run.blocked(details, errors.New("acknowledgement offered before a lineage and target were bound"))
				}
				ack, ackErr := run.call(append([]string{verb}, tokens...))
				var burned reviewAcknowledgedResult
				if ackErr != nil || json.Unmarshal(ack, &burned) != nil || burned.Schema != reviewAcknowledgedSchema ||
					burned.Authority != "burned" || burned.LineageID != run.lineage || burned.TargetIdentity != run.target {
					return run.blocked(ack, ackErr)
				}
				return run.finish(reviewRunClosed, ack, nil)
			default:
				return run.finish(reviewRunHandoff, details, nil)
			}
			details, err = run.call(append([]string{verb}, tokens...))
		case reviewNextTransitionCollect:
			if transition.CorrectionRequest != nil || transition.Collect == nil || len(transition.Collect.Inputs) == 0 {
				return run.finish(reviewRunInputRequired, details, nil)
			}
			type slot struct {
				key  string
				args []string
			}
			slots := make([]slot, 0, len(transition.Collect.Inputs))
			for _, input := range transition.Collect.Inputs {
				switch input.CaptureOperation {
				case reviewCaptureResultCaptureOperation, reviewCaptureRefuterCaptureOperation, reviewCaptureValidationCaptureOperation:
				case reviewCaptureCorrectionPlanOperation, reviewCaptureUnachievableCaptureOperation:
					return run.finish(reviewRunInputRequired, details, nil)
				default:
					if strings.HasPrefix(input.CaptureOperation, "external.select_") {
						return run.finish(reviewRunSelectionRequired, details, nil)
					}
					return run.finish(reviewRunHandoff, details, nil)
				}
				tokens, ok := reviewRunTokens(input.Arguments)
				verb, _ := reviewNativeCaptureVerb(input.CaptureOperation)
				if !ok || len(tokens) == 0 {
					return run.finish(reviewRunHandoff, details, nil)
				}
				key := input.CaptureOperation + "\x00" + strings.Join(tokens, "\x00")
				slots = append(slots, slot{key: key, args: append([]string{verb}, tokens...)})
			}
			seen := map[string]bool{}
			for _, entry := range slots {
				if seen[entry.key] || run.attempts[entry.key] >= 2 {
					return run.finish(reviewRunRepeatedCapture, details, nil)
				}
				seen[entry.key] = true
			}
			outputs := make([][]byte, len(slots))
			errs := make([]error, len(slots))
			stepStart := make([]time.Time, len(slots))
			stepEnd := make([]time.Time, len(slots))
			var wait sync.WaitGroup
			for index, entry := range slots {
				wait.Add(1)
				go func(index int, args []string) {
					defer wait.Done()
					stepStart[index] = time.Now()
					outputs[index], errs[index] = reviewRunDispatch(run.ctx, args)
					stepEnd[index] = time.Now()
				}(index, entry.args)
			}
			wait.Wait()
			var continuation *ReviewTransitionExecution
			for index, entry := range slots {
				failed := errs[index] != nil || reviewRunIsFailure(outputs[index])
				run.steps = append(run.steps, reviewRunStep{Operation: entry.args[0], ElapsedMS: stepEnd[index].Sub(stepStart[index]).Milliseconds(), Failed: failed})
				if failed {
					run.failures = append(run.failures, reviewRunFailure{Operation: entry.args[0], Cause: reviewRunCause(outputs[index], errs[index])})
				}
				if failed && run.attempts[entry.key] == 0 {
					run.attempts[entry.key] = 1
				} else {
					run.attempts[entry.key] = 2
				}
				var captured reviewRunEnvelope
				if !failed && json.Unmarshal(outputs[index], &captured) == nil && captured.StatusContinuation != nil {
					continuation = captured.StatusContinuation
				}
			}
			// A failed capture is never retried here: bound STATUS decides, and
			// only an identically reoffered slot is launched once more.
			statusArgs := run.boundStatusArgs()
			if continuation != nil && continuation.Operation == "review.status" {
				if tokens, ok := reviewRunTokens(continuation.Arguments); ok {
					statusArgs = append([]string{"status"}, tokens...)
				}
			}
			details, err = run.call(statusArgs)
		default:
			// refusal:by-design operator-knowledge: internal provider-contract invariant; the provider output is shown in the blocked result and no command can repair it
			return run.blocked(details, fmt.Errorf("unknown next_transition kind %q", transition.Kind))
		}
	}
	return run.finish(reviewRunTransitionLimitOC, details, nil)
}

// reviewRunHasEnvelope reports whether a failed call still printed a JSON
// document the provider owns (its typed failure envelope).
func reviewRunHasEnvelope(raw []byte) bool {
	return json.Valid(bytes.TrimSpace(raw))
}
