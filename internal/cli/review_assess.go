package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

const (
	ReviewAssessmentSchema   = "lsh.review-assessment/v1"
	ReviewAssessmentSchemaID = "https://lsh.dev/contracts/review-integration/v2/schemas/assess.schema.json"

	reviewAssessDueReasonHighRisk        = "high_risk"
	reviewAssessDueReasonPassive         = "passive"
	reviewAssessDueReasonUnderBudget     = "under_budget"
	reviewAssessDueReasonAlreadyReviewed = "already_reviewed"

	reviewAssessEscalationReasonCode = "agent_escalation"
)

// r3AssessPublic* are the public tier names assess reports.
const (
	r3AssessPublicPassive = "passive"
	r3AssessPublicMedium  = "medium"
	r3AssessPublicHigh    = "high"
)

// reviewAssessHighRiskItems labels the high-risk items an agent may cite
// with --escalate-item.
var reviewAssessHighRiskItems = map[int]string{
	1: "data or irreversible effects",
	2: "security",
	3: "contracts others consume",
	4: "concurrency",
	5: "delivery or environment",
	6: "no test would catch a regression",
}

// ReviewAssessmentResult is the lsh.review-assessment/v1 document.
type ReviewAssessmentResult struct {
	Schema          string                          `json:"schema"`
	Risk            string                          `json:"risk"`
	Reasons         []ReviewAssessmentReason        `json:"reasons"`
	ChangedPaths    int                             `json:"changed_paths"`
	ChangedLines    int                             `json:"changed_lines"`
	Candidate       ReviewAssessmentCandidate       `json:"candidate"`
	ReviewDue       bool                            `json:"review_due"`
	ReviewDueReason string                          `json:"review_due_reason"`
	NextTransition  *ReviewAssessmentNextTransition `json:"next_transition,omitempty"`
}

// ReviewAssessmentReason is one public risk reason.
type ReviewAssessmentReason struct {
	Code   string `json:"code"`
	Path   string `json:"path,omitempty"`
	Detail string `json:"detail,omitempty"`
}

// ReviewAssessmentCandidate names the candidate that was assessed.
type ReviewAssessmentCandidate struct {
	Kind     string `json:"kind"`
	BaseRef  string `json:"base_ref,omitempty"`
	Consumed bool   `json:"consumed"`
}

// ReviewAssessmentNextTransition is the STATUS preflight to run when a
// review is due.
type ReviewAssessmentNextTransition struct {
	Operation string                     `json:"operation"`
	Command   string                     `json:"command"`
	Arguments []ReviewTransitionArgument `json:"arguments"`
}

// RunReviewAssess prints the read-only risk assessment START would use for
// the current candidate.
func RunReviewAssess(args []string, stdout io.Writer) error {
	ctx := reviewtransaction.WithGitIdentityMemo(context.Background())
	failClosed := reviewFlagProvided(args, "--json")
	failKind := string(reviewtransaction.TargetCurrentChanges)
	failBaseRef := ""
	fail := func(err error) error {
		if failClosed {
			_ = encodeReviewJSON(stdout, r3AssessFailClosedEnvelope(err, failKind, failBaseRef))
		}
		return err
	}

	flags := newReviewFlagSet("review assess", stdout, "Print the read-only candidate risk assessment review start would use to select lenses, without creating any review authority.")
	agent := flags.String("agent", "", "optional generated runtime identity to carry on next_transition; assessment does not require reviewer dispatch")
	baseRefFlag := flags.String("base-ref", "", "optional base revision for an immutable base-to-HEAD assessment")
	committedOnly := flags.Bool("committed-only", false, "acknowledge that --base-ref excludes dirty tracked changes")
	cwd := flags.String("cwd", ".", "repository path")
	escalateItem := flags.String("escalate-item", "", "raise the risk to high by citing one high-risk item (1-6); never lowers a tier")
	escalateReason := flags.String("escalate-reason", "", "one-line reason for --escalate-item")
	var untrackedScope, expectedInventory reviewSingleValueFlag
	var intendedUntracked reviewRepeatedPathFlag
	flags.Var(&expectedInventory, "expected-untracked-inventory", "sha256 inventory digest from review status")
	flags.Var(&intendedUntracked, "intended-untracked", "repo-relative untracked path to include; repeat for each path")
	jsonOutput := flags.Bool("json", false, "print the "+ReviewAssessmentSchema+" envelope as JSON instead of human-readable text")
	flags.Var(&untrackedScope, "untracked-scope", "explicit untracked scope: exclude or select")

	if err := parseReviewFlags(flags, args); err != nil {
		return fail(err)
	}
	if reviewHelpRequested(args) {
		return nil
	}
	if flags.NArg() > 0 {
		return fail(reviewPreflightError(fmt.Errorf("unexpected review assess argument %q; run `lsh review assess --help` for the closed command form", flags.Arg(0))))
	}
	escalation, err := parseReviewAssessEscalation(args, *escalateItem, *escalateReason)
	if err != nil {
		return fail(reviewPreflightError(err))
	}
	baseRef := strings.TrimSpace(*baseRefFlag)
	if baseRef != "" {
		failKind = string(reviewtransaction.TargetBaseDiff)
		failBaseRef = baseRef
	}
	var runtime model.AgentID
	if strings.TrimSpace(*agent) != "" {
		accepted, err := reviewRuntimeWithImmutableTransport(*agent)
		if err != nil {
			return fail(reviewPreflightRefusal(reviewImmutableTransportUnsupportedReason, err))
		}
		runtime = accepted
	}

	root, err := reviewtransaction.PrepareReviewRepositoryRoot(ctx, *cwd)
	if err != nil {
		return fail(fmt.Errorf("review assess: resolve repository root: %w", err))
	}
	builder := reviewtransaction.SnapshotBuilder{Repo: root}
	target := reviewtransaction.Target{
		Kind:              reviewtransaction.TargetCurrentChanges,
		Projection:        reviewtransaction.ProjectionWorkspace,
		IntendedUntracked: []string{},
	}
	if baseRef != "" {
		target.Kind = reviewtransaction.TargetBaseDiff
		target.BaseRef = baseRef
		dirty, err := builder.HasDirtyTrackedChanges(ctx)
		if err != nil {
			return fail(fmt.Errorf("review assess: detect dirty tracked changes: %w", err))
		}
		if dirty && !*committedOnly {
			return fail(reviewPreflightError(fmt.Errorf("review assess with --base-ref omits dirty tracked changes; rerun `lsh review assess --base-ref %s --committed-only` to acknowledge committed-only scope", baseRef)))
		}
	}

	scope, err := intendedUntrackedScopeForTarget(ctx, builder, untrackedScope, intendedUntracked, expectedInventory, reviewIntendedUntrackedInventoryCommand, "lsh review assess")
	if err != nil {
		return fail(reviewPreflightError(err))
	}
	if scope.NeedsSelection {
		return fail(reviewPreflightError(intendedUntrackedSelectionRequired(scope, reviewIntendedUntrackedInventoryCommand, "lsh review assess")))
	}
	target.IntendedUntracked = scope.Intended

	snapshot, err := builder.Build(ctx, target)
	if err != nil {
		return fail(fmt.Errorf("review assess could not build the candidate; correct --cwd or --base-ref and retry with `lsh review assess --help`: %w", err))
	}
	if reviewStartEmptyCandidateScope(snapshot) {
		return fail(reviewPreflightError(errors.New("the review assess candidate has no pending changes; already-committed work can be assessed by rerunning `lsh review assess --base-ref <commit>` naming the base to compare against")))
	}
	assessment, err := builder.AssessSnapshotRisk(ctx, snapshot)
	if err != nil {
		return fail(fmt.Errorf("review assess could not classify the candidate; retry with `lsh review assess --help` or a narrower --base-ref: %w", err))
	}
	publicRisk, err := reviewAssessPublicRisk(assessment.Level)
	if err != nil {
		return fail(err)
	}
	risk, reasons := escalateReviewAssessRisk(publicRisk, reviewAssessmentReasons(assessment.Reasons), escalation)

	consumed, err := reviewtransaction.CompactTargetConsumed(ctx, root, snapshot.Identity)
	if err != nil {
		return fail(fmt.Errorf("review assess could not read terminal consumption evidence; retry with `lsh review assess --help`: %w", err))
	}
	alreadyReviewed := consumed
	if !consumed {
		if acknowledged, ackErr := reviewtransaction.AcknowledgedPassivePredecessor(ctx, root, snapshot); ackErr == nil && acknowledged {
			alreadyReviewed = true
		}
	}
	due, dueReason := reviewAssessDue(alreadyReviewed, risk, assessment.ChangedLines)
	result := ReviewAssessmentResult{
		Schema:          ReviewAssessmentSchema,
		Risk:            risk,
		Reasons:         reasons,
		ChangedPaths:    len(snapshot.Paths),
		ChangedLines:    assessment.ChangedLines,
		Candidate:       ReviewAssessmentCandidate{Kind: string(snapshot.Kind), BaseRef: baseRef, Consumed: consumed},
		ReviewDue:       due,
		ReviewDueReason: dueReason,
	}
	if due {
		result.NextTransition = reviewAssessNextTransitionFor(root, runtime, baseRef)
	}
	if *jsonOutput {
		return encodeReviewJSON(stdout, result)
	}
	return writeReviewAssessmentHuman(stdout, result)
}

// r3AssessFailClosedEnvelope is the high-risk, review-due document JSON
// callers receive whenever assess cannot answer.
func r3AssessFailClosedEnvelope(err error, kind, baseRef string) ReviewAssessmentResult {
	return ReviewAssessmentResult{
		Schema:          ReviewAssessmentSchema,
		Risk:            r3AssessPublicHigh,
		Reasons:         []ReviewAssessmentReason{{Code: "unassessable", Detail: reviewScrubDefectReportField(err.Error())}},
		Candidate:       ReviewAssessmentCandidate{Kind: kind, BaseRef: baseRef},
		ReviewDue:       true,
		ReviewDueReason: reviewAssessDueReasonHighRisk,
	}
}

func reviewAssessPublicRisk(level reviewtransaction.RiskLevel) (string, error) {
	switch level {
	case reviewtransaction.RiskLow:
		return r3AssessPublicPassive, nil
	case reviewtransaction.RiskMedium:
		return r3AssessPublicMedium, nil
	case reviewtransaction.RiskHigh:
		return r3AssessPublicHigh, nil
	}
	return "", fmt.Errorf("review assess computed an unsupported risk level %q; this is a defect in lsh itself, not a request error -- file it and retry with lsh review assess --help", level)
}

func reviewAssessmentReasons(reasons []reviewtransaction.RiskReason) []ReviewAssessmentReason {
	public := make([]ReviewAssessmentReason, 0, len(reasons))
	for _, reason := range reasons {
		var details []string
		if reason.Signal != "" {
			details = append(details, "signal: "+string(reason.Signal))
		}
		if reason.OldMode != "" || reason.NewMode != "" {
			details = append(details, "mode "+reason.OldMode+" -> "+reason.NewMode)
		}
		public = append(public, ReviewAssessmentReason{
			Code:   string(reason.Code),
			Path:   reason.Path,
			Detail: strings.Join(details, "; "),
		})
	}
	return public
}

// reviewAssessDue decides whether review is due. changedLines is accepted
// but does not influence the answer.
func reviewAssessDue(consumed bool, publicRisk string, changedLines int) (bool, string) {
	switch {
	case consumed:
		return false, reviewAssessDueReasonAlreadyReviewed
	case publicRisk == r3AssessPublicHigh:
		return true, reviewAssessDueReasonHighRisk
	case publicRisk == r3AssessPublicMedium:
		return false, reviewAssessDueReasonUnderBudget
	}
	return false, reviewAssessDueReasonPassive
}

// escalateReviewAssessRisk raises a passive or medium tier to high and
// appends the escalation reason; any other tier is kept as is.
func escalateReviewAssessRisk(publicRisk string, reasons []ReviewAssessmentReason, escalation *reviewtransaction.CompactAgentEscalation) (string, []ReviewAssessmentReason) {
	if escalation == nil {
		return publicRisk, reasons
	}
	if publicRisk == r3AssessPublicPassive || publicRisk == r3AssessPublicMedium {
		publicRisk = r3AssessPublicHigh
	}
	return publicRisk, append(reasons, ReviewAssessmentReason{
		Code:   reviewAssessEscalationReasonCode,
		Detail: fmt.Sprintf("item %d (%s): %s", escalation.Item, reviewAssessHighRiskItems[escalation.Item], escalation.Reason),
	})
}

func reviewAssessNextTransitionFor(root string, runtime model.AgentID, baseRef string) *ReviewAssessmentNextTransition {
	arguments := []ReviewTransitionArgument{
		{Name: "cwd", Value: root},
		{Name: "contract", Value: ReviewIntegrationContractV2},
	}
	if runtime != "" {
		arguments = append(arguments, ReviewTransitionArgument{Name: "agent", Value: string(runtime)})
	}
	arguments = append(arguments, ReviewTransitionArgument{Name: "next-transition", Value: "true"})
	if baseRef != "" {
		arguments = append(arguments,
			ReviewTransitionArgument{Name: "base-ref", Value: baseRef},
			ReviewTransitionArgument{Name: "committed-only", Value: "true"},
		)
	}
	tokenized := reviewTokenizedTransitionArguments(arguments)
	return &ReviewAssessmentNextTransition{
		Operation: "review.status",
		Command:   reviewTransitionCommandLine("review.status", tokenized),
		Arguments: tokenized,
	}
}

func writeReviewAssessmentHuman(stdout io.Writer, result ReviewAssessmentResult) error {
	var text strings.Builder
	fmt.Fprintf(&text, "Risk: %s\n", result.Risk)
	text.WriteString("Candidate: " + result.Candidate.Kind)
	if result.Candidate.BaseRef != "" {
		text.WriteString(" (base-ref " + result.Candidate.BaseRef + ")")
	}
	text.WriteString("\n")
	fmt.Fprintf(&text, "Changed paths: %d\nChanged lines: %d\n", result.ChangedPaths, result.ChangedLines)
	due := "no"
	if result.ReviewDue {
		due = "yes"
	}
	fmt.Fprintf(&text, "review due: %s (%s)", due, result.ReviewDueReason)
	if result.NextTransition != nil {
		text.WriteString(" -> " + result.NextTransition.Command)
	}
	text.WriteString("\n")
	if len(result.Reasons) > 0 {
		text.WriteString("Reasons:\n")
		for _, reason := range result.Reasons {
			text.WriteString("  - " + reason.Code)
			if reason.Path != "" {
				text.WriteString(" (" + reason.Path + ")")
			}
			if reason.Detail != "" {
				text.WriteString(": " + reason.Detail)
			}
			text.WriteString("\n")
		}
	}
	_, err := io.WriteString(stdout, text.String())
	return err
}
