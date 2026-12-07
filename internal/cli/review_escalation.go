package cli

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// reviewEscalationFault names why an --escalate-item/--escalate-reason pair
// was refused.
type reviewEscalationFault int

const (
	reviewEscalationValid reviewEscalationFault = iota
	reviewEscalationUnpaired
	reviewEscalationBadItem
	reviewEscalationBadReason
)

// reviewLensSelectionRerun is the runnable form every lens selection refusal
// points back to.
const reviewLensSelectionRerun = "rerun `lsh review start --lenses <risk,resilience,readability,reliability> --lenses-reason <text>`"

// r3CanonicalLenses is the fixed order selected lenses are reported in.
var r3CanonicalLenses = []string{"review-risk", "review-resilience", "review-readability", "review-reliability"}

// reviewLensSelection is an agent-chosen lens set with its justification.
type reviewLensSelection struct {
	Lenses []string
	Reason string
}

// reviewFlagProvided reports whether flag was passed in args. The first
// argument that is the flag itself or `flag=value` decides; a value of
// exactly "false" or "0" means not provided.
func reviewFlagProvided(args []string, flag string) bool {
	for _, arg := range args {
		if arg == flag {
			return true
		}
		if value, found := strings.CutPrefix(arg, flag+"="); found {
			return value != "false" && value != "0"
		}
	}
	return false
}

func reviewEscalationFromFlags(args []string, item, reason string) (*reviewtransaction.CompactAgentEscalation, reviewEscalationFault) {
	itemGiven := reviewFlagProvided(args, "--escalate-item") || strings.TrimSpace(item) != ""
	reasonGiven := reviewFlagProvided(args, "--escalate-reason") || reason != ""
	if !itemGiven && !reasonGiven {
		return nil, reviewEscalationValid
	}
	if itemGiven != reasonGiven {
		return nil, reviewEscalationUnpaired
	}
	number, err := strconv.Atoi(strings.TrimSpace(item))
	if err != nil {
		return nil, reviewEscalationBadItem
	}
	if _, known := reviewAssessHighRiskItems[number]; !known {
		return nil, reviewEscalationBadItem
	}
	trimmed := strings.TrimSpace(reason)
	if trimmed == "" || len(trimmed) > reviewtransaction.AgentEscalationReasonMax {
		return nil, reviewEscalationBadReason
	}
	return &reviewtransaction.CompactAgentEscalation{Item: number, Reason: reason}, reviewEscalationValid
}

func parseReviewAssessEscalation(args []string, item, reason string) (*reviewtransaction.CompactAgentEscalation, error) {
	escalation, fault := reviewEscalationFromFlags(args, item, reason)
	switch fault {
	case reviewEscalationUnpaired:
		return nil, errors.New("review assess --escalate-item and --escalate-reason must be passed together; rerun `lsh review assess --escalate-item <1-6> --escalate-reason <text>`")
	case reviewEscalationBadItem:
		return nil, fmt.Errorf("review assess --escalate-item %q must be an integer from 1 to 6 naming a high-risk item; rerun `lsh review assess --escalate-item <1-6> --escalate-reason <text>`", item)
	case reviewEscalationBadReason:
		return nil, fmt.Errorf("review assess --escalate-reason must be non-empty and at most %d characters; rerun `lsh review assess --escalate-item <1-6> --escalate-reason <text>` with a one-line reason", reviewtransaction.AgentEscalationReasonMax)
	}
	return escalation, nil
}

func parseReviewStartEscalation(args []string, item, reason string) (*reviewtransaction.CompactAgentEscalation, error) {
	escalation, fault := reviewEscalationFromFlags(args, item, reason)
	switch fault {
	case reviewEscalationUnpaired:
		return nil, errors.New("review start --escalate-item and --escalate-reason must be passed together; rerun `lsh review start --escalate-item <1-6> --escalate-reason <text>`")
	case reviewEscalationBadItem:
		return nil, fmt.Errorf("review start --escalate-item %q must be an integer from 1 to 6 naming a high-risk item; rerun `lsh review start --escalate-item <1-6> --escalate-reason <text>`", item)
	case reviewEscalationBadReason:
		return nil, fmt.Errorf("review start --escalate-reason must be non-empty and at most %d characters; rerun `lsh review start --escalate-item <1-6> --escalate-reason <text>` with a one-line reason", reviewtransaction.AgentEscalationReasonMax)
	}
	return escalation, nil
}

// escalateReviewStartAssessment raises START's assessment to high and puts
// the escalation reason first.
func escalateReviewStartAssessment(assessment reviewtransaction.RiskAssessment, escalation *reviewtransaction.CompactAgentEscalation) reviewtransaction.RiskAssessment {
	if escalation == nil {
		return assessment
	}
	escalated := assessment
	escalated.Level = reviewtransaction.RiskHigh
	escalated.DominantLens = ""
	escalated.Reasons = append([]reviewtransaction.RiskReason{{
		Code:   reviewtransaction.RiskReasonAgentEscalation,
		Signal: reviewtransaction.SignalAgentEscalation,
	}}, assessment.Reasons...)
	return escalated
}

func reviewEscalationFollowUpArguments(escalation *reviewtransaction.CompactAgentEscalation) string {
	if escalation == nil {
		return ""
	}
	return fmt.Sprintf(" --escalate-item %d --escalate-reason %s", escalation.Item, reviewTransitionShellWord(escalation.Reason))
}

func parseReviewStartLensSelection(args []string, lenses, reason string) (*reviewLensSelection, error) {
	lensesGiven := reviewFlagProvided(args, "--lenses") || strings.TrimSpace(lenses) != ""
	reasonGiven := reviewFlagProvided(args, "--lenses-reason") || reason != ""
	if !lensesGiven && !reasonGiven {
		return nil, nil
	}
	if lensesGiven != reasonGiven {
		return nil, errors.New("review start --lenses and --lenses-reason must be passed together; " + reviewLensSelectionRerun)
	}
	if reviewFlagProvided(args, "--focus") {
		return nil, errors.New("review start --lenses replaces --focus; omit --focus and " + reviewLensSelectionRerun)
	}
	seen := map[string]bool{}
	selected := make([]string, 0, len(r3CanonicalLenses))
	for _, name := range strings.Split(lenses, ",") {
		canonical, known := reviewtransaction.ReviewLensFor(name)
		if !known {
			return nil, fmt.Errorf("review start --lenses names unknown lens %q; %s", strings.TrimSpace(name), reviewLensSelectionRerun)
		}
		if seen[canonical] {
			return nil, fmt.Errorf("review start --lenses repeats lens %q; %s", canonical, reviewLensSelectionRerun)
		}
		seen[canonical] = true
		selected = append(selected, canonical)
	}
	ordered := reviewCanonicalLensOrder(selected)
	if err := reviewtransaction.ValidateLensSelectionReason(reason); err != nil {
		return nil, fmt.Errorf("review start --lenses-reason must be non-empty and at most %d characters; %s with a one-line reason", reviewtransaction.LensSelectionReasonMax, reviewLensSelectionRerun)
	}
	return &reviewLensSelection{Lenses: ordered, Reason: reason}, nil
}

func reviewCanonicalLensOrder(lenses []string) []string {
	ordered := make([]string, 0, len(lenses))
	for _, canonical := range r3CanonicalLenses {
		for _, lens := range lenses {
			if lens == canonical {
				ordered = append(ordered, lens)
			}
		}
	}
	return ordered
}

func reviewLensSelectionFollowUpArguments(selection *reviewLensSelection) string {
	if selection == nil {
		return ""
	}
	return " --lenses " + reviewTransitionShellWord(strings.Join(selection.Lenses, ",")) +
		" --lenses-reason " + reviewTransitionShellWord(selection.Reason)
}

func reviewLensSelectionReason(selection *reviewLensSelection) string {
	if selection == nil {
		return ""
	}
	return selection.Reason
}
