package main

// coreJourneyReviewModes is the explicit review stance of every core journey
// ID the corpus has ever declared. Journeys() stamps each live journey from
// this table, so the inline Review a journey literal carries does not count.
// Many keys name journeys that were retired or removed; they stay listed.
var coreJourneyReviewModes = map[string]ReviewPrecondition{
	"j3565-skill-registry-dot-cwd":                                         reviewUntouched,
	"j01-docs-happy-path":                                                  reviewOptedIn,
	"j03-kill-switch":                                                      reviewUntouched,
	"j04-size-does-not-escalate":                                           reviewOptedIn,
	"j05-gate-without-any-review":                                          reviewOptedIn,
	"j06-pre-push-after-publication":                                       reviewOptedIn,
	"j07-disabled-with-stale-receipts":                                     reviewOptedIn,
	"j08-finalize-without-reviewer-results":                                reviewOptedIn,
	"j09-finalize-without-evidence":                                        reviewOptedIn,
	"j10-invalid-flag-combination":                                         reviewOptedIn,
	"j100-pre-push-unqualified-selector-ignores-unreachable-remote":        reviewOptedIn,
	"j101-zero-path-base-diff-stops-before-start":                          reviewOptedIn,
	"j102-status-stops-oversized-lens-context":                             reviewOptedIn,
	"j104-repository-context-survives-fresh-process":                       reviewOptedIn,
	"j105-compiled-provider-capture-retries-same-binding":                  reviewOptedIn,
	"j11-unborn-head":                                                      reviewOptedIn,
	"j111-approved-transaction-burns-and-shipped-gates-are-unmanaged":      reviewOptedIn,
	"j114-last-reviewer-capture-closes-and-burns":                          reviewOptedIn,
	"j12-rejected-capture-then-recapture":                                  reviewOptedIn,
	"j13-next-transition-runs-verbatim":                                    reviewOptedIn,
	"j14-abandon-needs-a-hand-built-token":                                 reviewOptedIn,
	"j15-linked-worktree":                                                  reviewOptedIn,
	"j16-detached-head":                                                    reviewOptedIn,
	"j17-bare-repository":                                                  reviewOptedIn,
	"j18-space-and-non-ascii-path":                                         reviewOptedIn,
	"j19-submodule-gitlink":                                                reviewOptedIn,
	"j20-symlink-candidate":                                                reviewOptedIn,
	"j21-mode-only-change":                                                 reviewOptedIn,
	"j22-pure-rename":                                                      reviewOptedIn,
	"j23-deletion-only":                                                    reviewOptedIn,
	"j24-empty-file":                                                       reviewOptedIn,
	"j25-no-trailing-newline":                                              reviewOptedIn,
	"j26-crlf-content":                                                     reviewOptedIn,
	"j27-merge-in-progress":                                                reviewOptedIn,
	"j28-rebase-in-progress":                                               reviewOptedIn,
	"j29-cherry-pick-in-progress":                                          reviewOptedIn,
	"j30-kill-switch-flipped-mid-review":                                   reviewOptedIn,
	"j31-nonsense-mode-value":                                              reviewUntouched,
	"j32-recovery-of-a-recovery":                                           reviewOptedIn,
	"j33-escalate-then-recover":                                            reviewOptedIn,
	"j34-abandon-then-start-again":                                         reviewOptedIn,
	"j35-correction-budget-exactly-zero":                                   reviewOptedIn,
	"j36-contract-right-name-wrong-version":                                reviewOptedIn,
	"j43-recovery-guard-rails-as-an-operator-meets-them":                   reviewOptedIn,
	"j44-corrected-current-changes-delivery":                               reviewOptedIn,
	"j45-completed-final-verification-retry":                               reviewOptedIn,
	"j46-correction-required-staged-recovery":                              reviewOptedIn,
	"j48-recovered-workspace-preserves-full-candidate-scope":               reviewOptedIn,
	"j50-candidate-decline-denies-generically-then-disabled":               reviewUntouched,
	"j59-current-status-and-start-ignore-sibling-worktree-transaction":     reviewOptedIn,
	"j61-pre-pr-multi-segment-delivery-denies-without-composition":         reviewOptedIn,
	"j65-selectorless-committed-correction-continuation":                   reviewOptedIn,
	"j66-v5-capture-evidence-descriptors-execute":                          reviewOptedIn,
	"j67-v5-capture-evidence-correction-descriptor-executes":               reviewOptedIn,
	"j72-direct-review-start-refuses-empty-candidate":                      reviewOptedIn,
	"j76-scope-changed-four-lens-successor":                                reviewOptedIn,
	"j77-capture-result-input-preflight-is-read-only":                      reviewOptedIn,
	"j78-lens-finding-id-prefix-discovery":                                 reviewOptedIn,
	"j82-reviewed-superset-pre-push-allows-unpublished-subset":             reviewOptedIn,
	"j83-pre-pr-moving-advertised-base-binds-merge-base":                   reviewOptedIn,
	"j85-review-parse-refusals-are-preflight":                              reviewOptedIn,
	"j86-approved-base-diff-local-parent-merge-preserves-approved-receipt": reviewOptedIn,
	"j89-staged-validation-is-informational-and-unmanaged":                 reviewOptedIn,
	"j90-explicit-frozen-reviewing-lineage-resumes-after-drift":            reviewOptedIn,
	"j91-audited-abandon-preplan-over-budget-correction":                   reviewOptedIn,
	"j92-released-compact-history-quarantines-without-compatibility":       reviewOptedIn,
	"j94-escalated-changed-scope-negotiates-recovery":                      reviewOptedIn,
	"j95-targeted-validator-inspects-provider-bound-corrected-tree":        reviewOptedIn,
	"j97-pre-push-preserves-ls-remote-failure":                             reviewOptedIn,
	"j99-issue-2906-finalize-missing-contract":                             reviewOptedIn,
	"j119-global-review-mode-status-reports-persisted-source":              reviewUntouched,
	"j120-welcome-tui-runs-under-a-real-tty":                               reviewUntouched,
	"j122-global-review-mode-from-non-git-cwd":                             reviewUntouched,
	"j125-claude-code-stop-hook-reminds-once-per-candidate":                reviewOptedIn,
	"j2995-selector-scoped-historical-disposition-quarantine":              reviewOptedIn,
}

// declareCoreJourneyReviewModes replaces each journey's Review with the value
// the table declares for its ID. An ID the table does not know ends up with
// the undeclared (empty) mode, which corpus validation rejects. The slice is
// modified in place and returned.
func declareCoreJourneyReviewModes(journeys []Journey) []Journey {
	for i := range journeys {
		journeys[i].Review = coreJourneyReviewModes[journeys[i].ID]
	}
	return journeys
}

// declareAxisJourneyReviewMode gives every journey the axis's review mode, in
// place, and returns the same slice.
func declareAxisJourneyReviewMode(journeys []Journey, review ReviewPrecondition) []Journey {
	for i := range journeys {
		journeys[i].Review = review
	}
	return journeys
}
