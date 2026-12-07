package cli

import (
	"fmt"
	"regexp"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// reviewNarrationTier grades how a statement reaches the human: tier A is
// read in the ordinary flow, tier C only when a review stops.
type reviewNarrationTier string

const (
	reviewNarrationTierA reviewNarrationTier = "A"
	reviewNarrationTierC reviewNarrationTier = "C"
)

// reviewNarrationEmission is one registered human-facing statement.
type reviewNarrationEmission struct {
	ID        string
	Tier      reviewNarrationTier
	Statement string
}

// The clone-scoped way out of receipt-driven review, with the caveat that
// must accompany it wherever it is named.
const (
	reviewModeDisableCloneCommand = "lsh review mode disable --scope clone --cwd <repo>"
	reviewModeDisableCloneCaveat  = "(omitting --scope disables it for every repository on the machine)"
)

const (
	r5NarrationDisableClone      = "run `" + reviewModeDisableCloneCommand + "` " + reviewModeDisableCloneCaveat
	r5NarrationDeliverOrdinarily = r5NarrationDisableClone + " to deliver under ordinary repository policy instead."
	r5NarrationDefectDelivery    = "If you just want your work delivered, " + r5NarrationDisableClone +
		" so ordinary repository policy (hooks, tests, CI) decides instead; nothing is silently approved."
	r5NarrationDefectReport   = " To get this review itself fixed, report the defect with this run's details."
	r5NarrationNextTransition = "`lsh review status --cwd <repo> --contract lsh.review-integration/v2 --agent " + reviewUndeclaredRuntimeIdentitySlot + " --next-transition`"
)

// reviewStopReasonNarration is the statement each stop code shows the human.
var reviewStopReasonNarration = map[string]string{
	"acknowledged_boundary_reaches_head": "The reviewed boundary advances on acknowledgement and reaches HEAD: every commit since the boundary was empty, so nothing unreviewed remains. Continue working; any new commit re-derives a fresh candidate and `lsh review status --cwd <repo> --contract lsh.review-integration/v2 --agent <agent> --next-transition` offers it.",

	"acknowledged_predecessor_passive_delta": "This committed range only adds passive content (documentation or notes) to a candidate that was already approved and acknowledged, so there is nothing new to review. No review action is required and no review authority was created; delivery follows ordinary repository policy. Any non-passive change is offered for review again. Only when deliberately requesting a new independent review, use `lsh review start`.",

	"captured_artifacts_unverifiable": "A previously captured review result failed verification, so this review cannot continue on its own. Ask a maintainer to inspect the review record directly, or " + r5NarrationDeliverOrdinarily,

	"captured_result_selection_unavailable": "This run reached a state that should never happen: every review result it expected was already present. This is a product defect, not something to retry. " + r5NarrationDefectDelivery + r5NarrationDefectReport,

	"corrected_candidate_unavailable": "For a committed-only review, commit the bounded correction (or amend its commit); unrelated tracked worktree edits are ignored. The accepted correction forecast cannot be captured again. Change the candidate content so it differs from the frozen original, then re-run " + r5NarrationNextTransition + ". That is the right path when the review found real defects. If instead the reviewers were given the wrong input and their findings describe content that was never the candidate, a maintainer can quarantine those results and reopen their lenses over the same frozen content: run `lsh review reopen-results --prepare --cwd <repo> --lineage <id> --expected-revision <revision> --target <target> --reason <reason> --actor <actor> --quarantine-lens <lens>` (repeat `--quarantine-lens` per affected lens) and follow its output.",

	reviewCorrectionContextBudgetCode: reviewCorrectionContextBudgetAction(reviewtransaction.CompactAbandonEligibility{Eligible: true, Revision: "<revision>", SnapshotIdentity: "<target>"}, "<repo>", "<id>"),

	"correction_request_unavailable": "This review's stored record is valid, but lsh cannot build a correction request from it: the frozen correction budget is invalid or an accepted finding is not actionable, so this review cannot plan its correction. If this stop includes a release continuation, it prints the binding template for an explicitly maintainer-authorized manual abandonment. Never invent authorization or abandon automatically. Without a continuation, ask a maintainer to inspect the authority. Release does not correct or approve this review. This is a product defect, not something to retry. " + r5NarrationDefectDelivery + r5NarrationDefectReport,

	"corrupted_or_unverifiable_authority": "This review's stored record cannot be trusted as-is, and it cannot be repaired automatically. Ask a maintainer to inspect it directly, or " + r5NarrationDeliverOrdinarily,

	"empty_base_diff_bootstrap_required": "This selected committed base has no changes to review. If you are following the authorized first-publication bootstrap, a maintainer must first insert an empty root below the content commit. Then run `lsh review status --cwd <repo> --contract lsh.review-integration/v2 --agent " + reviewUndeclaredRuntimeIdentitySlot + " --next-transition --base-ref <empty-root> --committed-only`.",

	"lens_context_budget_exceeded": "This frozen candidate cannot fit complete reviewer evidence without truncation, so this review stops before an inspection result. Reduce the candidate scope or target identity, then run `lsh review start` for that new candidate; or " + r5NarrationDeliverOrdinarily,

	"managed_assets_outdated": "This installation's reviewer assets no longer match this version of lsh, so this operation is refused before it changes anything. The refusal names both asset versions, the one the last sync recorded and the one this binary carries; if they still differ after a sync that completed successfully (a failed or partial sync can leave the recorded one unchanged), that sync ran a different `lsh` binary than the one refusing. Run the exact sync command the refusal carries: `lsh sync` when a capture or `lsh review repair` was refused, which syncs every agent, or " +
		"`lsh sync --agent " + reviewUndeclaredRuntimeIdentitySlot + "` when STATUS or START was refused for that runtime. Then re-run " + r5NarrationNextTransition + ".",

	"manual_intervention_required": "This review reached a state lsh does not recognize. This is a product defect. " + r5NarrationDefectDelivery + " To get this review itself fixed, ask a maintainer to review it and report the defect.",

	"missing_authority_binding": "This run reached a state that should never happen: it lost track of the record it needs to continue. This is a product defect, not something to retry. " + r5NarrationDefectDelivery + r5NarrationDefectReport,

	"native_stop_required": "This review is stuck at an escalated state that is not yet eligible to continue. Ask a maintainer to review it before doing anything else, or " + r5NarrationDeliverOrdinarily,

	"recovery_scope_unchanged": "Change the candidate so it targets something different from what is already on record, then retry the recovery, or " + r5NarrationDeliverOrdinarily,

	"review_disabled": "Review mode is disabled. Run `lsh review mode status --cwd <repo> --json` to inspect the deciding scope; STATUS renders the exact scoped enable command for this request.",

	"staged_workspace_overlay_recovery_unavailable": "Pass `--lineage <id>` to continue the review you already started, or drop `--workspace-overlay` and run `lsh review start --projection staged` to start fresh.",

	"target_already_acknowledged": "This exact target was already acknowledged and its review authority was burned. No further review action is required; delivery follows ordinary repository policy. Changed targets remain eligible for review. Only when deliberately requesting a new independent review, use `lsh review start`; do not automatically restart this consumed target.",

	"unachievable_lens_slot": "A reviewer could not be completed for this candidate under current conditions, and every selected reviewer is required, so this review cannot finish as scoped. If that failure was transient, run `lsh review capture-unachievable` again with the same binding and `--withdraw=true` so this review re-offers the same reviewer. If it is not transient, reduce the candidate scope and start a new review with `lsh review start`, or " + r5NarrationDeliverOrdinarily,
}

// reviewConsentPromptNarration is the console consent vocabulary, sharing
// the constants the prompt and the relayed question are built from.
var reviewConsentPromptNarration = map[string]string{
	"headline":          r5ReviewConsentHeadline,
	"value":             r5ReviewConsentValue,
	"answers":           r5ReviewConsentAnswers,
	"off_path":          r5ReviewConsentOffPathNote + "\n",
	"question":          r5ReviewConsentQuestion,
	"medium_reason":     reviewConsentMediumReason,
	"skipped_notice":    reviewConsentSkippedNotice,
	"unreadable_notice": r5ReviewConsentUnreadableNotice,
	"unknown_notice":    r5ReviewConsentUnknownNotice,
	"declined_notice":   r5ReviewConsentDeclinedNotice,
}

// reviewNarrationRegistry indexes every registered statement by ID.
var reviewNarrationRegistry = r5BuildReviewNarrationRegistry()

func r5BuildReviewNarrationRegistry() map[string]reviewNarrationEmission {
	registry := map[string]reviewNarrationEmission{}
	add := func(id string, tier reviewNarrationTier, statement string) {
		registry[id] = reviewNarrationEmission{ID: id, Tier: tier, Statement: statement}
	}
	for code, statement := range reviewStopReasonNarration {
		add("stop:"+code, reviewNarrationTierC, statement)
	}
	for name, statement := range reviewConsentPromptNarration {
		add("consent:"+name, reviewNarrationTierA, statement)
	}
	add("escalation:accounting", reviewNarrationTierA,
		fmt.Sprintf(reviewtransaction.EscalationAccountingReasonTemplate, "budget_exceeded", 10, 0, 10))
	add("defect_report:tool_fault", reviewNarrationTierC,
		"This is a tool-internal fault, not something you did."+reviewToolFaultDefectClause("<path>"))
	return registry
}

// Words and phrases a statement must not use outside code spans.
var (
	reviewNarrationBannedVocabulary         = []string{"lineage", "ordinal", "cas", "facade", "receipt", "revision", "digest"}
	reviewNarrationBannedUncertaintyPhrases = []string{"i'll figure", "i don't know", "look into", "not sure", "try to"}
)

var r5NarrationCodeSpan = regexp.MustCompile("`[^`]*`")

// reviewNarrationStripCodeSpans replaces each backtick-delimited span with a
// single space.
func reviewNarrationStripCodeSpans(text string) string {
	return r5NarrationCodeSpan.ReplaceAllString(text, " ")
}

// r5NarrationWordPatterns caches compiled word patterns. It is not locked:
// only sequential tests call the helper.
var r5NarrationWordPatterns = map[string]*regexp.Regexp{}

// reviewNarrationContainsWord reports whether word occurs in lowered as a
// whole word.
func reviewNarrationContainsWord(lowered, word string) bool {
	pattern, ok := r5NarrationWordPatterns[word]
	if !ok {
		pattern = regexp.MustCompile(`\b` + regexp.QuoteMeta(word) + `\b`)
		r5NarrationWordPatterns[word] = pattern
	}
	return pattern.MatchString(lowered)
}
