package cli

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// reviewStartPreflightOptions are the START options a STATUS validated and
// renders into the fresh review.start vector it offers.
type reviewStartPreflightOptions struct {
	RequestContextPath string
	Escalation         *reviewtransaction.CompactAgentEscalation
	LensSelection      *reviewLensSelection
}

// r2StartOptionNames are the START options STATUS preflights, in rendering
// order.
var r2StartOptionNames = []string{"request-context", "escalate-item", "escalate-reason", "lenses", "lenses-reason"}

func (options reviewStartPreflightOptions) declared() bool {
	return options.RequestContextPath != "" || options.Escalation != nil || options.LensSelection != nil
}

// arguments renders the declared options in their fixed order.
func (options reviewStartPreflightOptions) arguments() []ReviewTransitionArgument {
	arguments := []ReviewTransitionArgument{}
	if options.RequestContextPath != "" {
		arguments = append(arguments, ReviewTransitionArgument{Name: "request-context", Value: options.RequestContextPath})
	}
	if options.Escalation != nil {
		arguments = append(arguments,
			ReviewTransitionArgument{Name: "escalate-item", Value: strconv.Itoa(options.Escalation.Item)},
			ReviewTransitionArgument{Name: "escalate-reason", Value: options.Escalation.Reason})
	}
	if options.LensSelection != nil {
		arguments = append(arguments,
			ReviewTransitionArgument{Name: "lenses", Value: strings.Join(options.LensSelection.Lenses, ",")},
			ReviewTransitionArgument{Name: "lenses-reason", Value: options.LensSelection.Reason})
	}
	return arguments
}

// r2StatusStartOptionCounts counts each START option on the STATUS command
// line. Counting stops at the first non-flag argument or "--"; a known
// value-taking flag written without "=" consumes the next argument.
func r2StatusStartOptionCounts(args []string) map[string]int {
	shape := reviewIntegrationOperationFlagShape("review.status")
	options := map[string]bool{}
	for _, name := range r2StartOptionNames {
		options[name] = true
	}
	counts := map[string]int{}
	for index := 0; index < len(args); index++ {
		argument := args[index]
		if argument == "--" || !strings.HasPrefix(argument, "-") || argument == "-" {
			break
		}
		name, _, inline := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(argument, "-"), "-"), "=")
		if options[name] {
			counts[name]++
		}
		kind, known := shape[name]
		takesValue := options[name] || (known && kind != reviewIntegrationBoolFlag)
		if takesValue && !inline {
			index++
		}
	}
	return counts
}

// reviewStatusStartOptionsDeclared reports whether any START option appears
// on the STATUS command line.
func reviewStatusStartOptionsDeclared(args []string) bool {
	return len(r2StatusStartOptionCounts(args)) > 0
}

// r2StatusStartRerun is the STATUS command a preflight refusal names.
func r2StatusStartRerun(contract string) string {
	return "`lsh review status --contract " + contract + " --next-transition`"
}

// parseReviewStatusStartOptions validates the START options exactly as START
// would, without creating authority.
func parseReviewStatusStartOptions(args []string, nextTransition bool, contract, requestContextSource, item, reason, lenses, lensesReason string) (reviewStartPreflightOptions, error) {
	counts := r2StatusStartOptionCounts(args)
	if len(counts) == 0 {
		return reviewStartPreflightOptions{}, nil
	}
	if !nextTransition {
		return reviewStartPreflightOptions{}, fmt.Errorf("review status --request-context, --escalate-item, --escalate-reason, --lenses, and --lenses-reason preflight the fresh START a next transition renders, so they require --next-transition; rerun `lsh review status --contract %s --next-transition` with them", contract)
	}
	for _, name := range r2StartOptionNames {
		if counts[name] > 1 {
			return reviewStartPreflightOptions{}, fmt.Errorf("review status repeats --%s", name) // refusal:by-design operator-knowledge: only the caller knows which single value it meant to preflight
		}
	}
	var options reviewStartPreflightOptions
	if counts["request-context"] > 0 {
		path, err := r2PreflightRequestContext(requestContextSource)
		if err != nil {
			return reviewStartPreflightOptions{}, err
		}
		options.RequestContextPath = path
	}
	escalation, err := r2PreflightEscalation(args, contract, item, reason)
	if err != nil {
		return reviewStartPreflightOptions{}, err
	}
	options.Escalation = escalation
	selection, err := parseReviewStartLensSelection(args, lenses, lensesReason)
	if err != nil {
		return reviewStartPreflightOptions{}, errors.New(r2StatusLensRefusal(err.Error(), contract))
	}
	options.LensSelection = selection
	return options, nil
}

func r2PreflightRequestContext(source string) (string, error) {
	if strings.TrimSpace(source) == "" {
		return "", errors.New("review status --request-context requires the path of a request file") // refusal:by-design operator-knowledge: only the caller knows which request file the candidate was built for
	}
	path, err := filepath.Abs(source)
	if err != nil {
		return "", fmt.Errorf("review status --request-context names a file START cannot freeze: %w", err)
	}
	if _, err := reviewRequestContextContent(path); err != nil {
		return "", fmt.Errorf("review status --request-context names a file START cannot freeze: %w", err)
	}
	return path, nil
}

func r2PreflightEscalation(args []string, contract, item, reason string) (*reviewtransaction.CompactAgentEscalation, error) {
	escalation, fault := reviewEscalationFromFlags(args, item, reason)
	switch fault {
	case reviewEscalationUnpaired:
		return nil, fmt.Errorf("review status --escalate-item and --escalate-reason must be passed together; rerun `lsh review status --contract %s --next-transition --escalate-item <1-6> --escalate-reason <text>`", contract)
	case reviewEscalationBadItem:
		return nil, fmt.Errorf("review status --escalate-item %q must be an integer from 1 to 6 naming a high-risk item; rerun `lsh review status --contract %s --next-transition --escalate-item <1-6> --escalate-reason <text>`", strings.TrimSpace(item), contract)
	case reviewEscalationBadReason:
		return nil, fmt.Errorf("review status --escalate-reason must be non-empty and at most %d characters; rerun `lsh review status --contract %s --next-transition --escalate-item <1-6> --escalate-reason <text>` with a one-line reason", reviewtransaction.AgentEscalationReasonMax, contract)
	}
	return escalation, nil
}

// r2StatusLensRefusal rewords a START lens refusal so it names the STATUS
// command that preflighted it.
func r2StatusLensRefusal(message, contract string) string {
	message = strings.ReplaceAll(message, "lsh review start", "lsh review status --contract "+contract+" --next-transition")
	return strings.ReplaceAll(message, "review start ", "review status ")
}

// reviewStatusStartOptionsUnapplied refuses declared START options when the
// next transition is not the fresh START they preflight.
func reviewStatusStartOptionsUnapplied(options reviewStartPreflightOptions, transition *ReviewNextTransition, contract string) error {
	if !options.declared() {
		return nil
	}
	if transition != nil && transition.Kind == reviewNextTransitionExecute && transition.Execute != nil && transition.Execute.Operation == "review.start" {
		return nil
	}
	kind, reason := "none", "none"
	if transition != nil {
		kind, reason = transition.Kind, transition.ReasonCode
	}
	return fmt.Errorf("review status --request-context, --escalate-item, and --escalate-reason only preflight a fresh START, but the next transition is %s %q; rerun %s without them and follow its transition, then pass them again to the STATUS that offers review.start", kind, reason, r2StatusStartRerun(contract))
}
