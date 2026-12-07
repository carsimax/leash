package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Live journeys that now carry the evidence of retired pre-#3417 journeys.
const (
	b6ReplacementBurn       = "j111-approved-transaction-burns-and-shipped-gates-are-unmanaged"
	b6ReplacementLastReview = "j114-last-reviewer-capture-closes-and-burns"
	b6ReplacementSibling    = "j59-current-status-and-start-ignore-sibling-worktree-transaction"
	b6ReplacementUntracked  = "j110-untracked-terminal-burn-and-unmanaged-staged-validation"
)

// Scratch key holding the target identity of the transaction j111 started.
const b6AtomicBurnTargetKey = "atomic-burn-target-identity"

// retiredAtomicJourneyReplacements maps each retired journey ID to the live
// journey whose evidence supersedes it. Journeys() drops every key.
var retiredAtomicJourneyReplacements = map[string]string{
	// #3417 receipt, gate and recovery journeys.
	"j01-docs-happy-path":                                                  b6ReplacementBurn,
	"j06-pre-push-after-publication":                                       b6ReplacementBurn,
	"j07-disabled-with-stale-receipts":                                     b6ReplacementBurn,
	"j32-recovery-of-a-recovery":                                           b6ReplacementBurn,
	"j33-escalate-then-recover":                                            b6ReplacementBurn,
	"j43-recovery-guard-rails-as-an-operator-meets-them":                   b6ReplacementBurn,
	"j44-corrected-current-changes-delivery":                               b6ReplacementBurn,
	"j45-completed-final-verification-retry":                               b6ReplacementBurn,
	"j46-correction-required-staged-recovery":                              b6ReplacementBurn,
	"j48-recovered-workspace-preserves-full-candidate-scope":               b6ReplacementBurn,
	"j50-candidate-decline-denies-generically-then-disabled":               b6ReplacementBurn,
	"j61-pre-pr-multi-segment-delivery-denies-without-composition":         b6ReplacementBurn,
	"j65-selectorless-committed-correction-continuation":                   b6ReplacementBurn,
	"j76-scope-changed-four-lens-successor":                                b6ReplacementBurn,
	"j82-reviewed-superset-pre-push-allows-unpublished-subset":             b6ReplacementBurn,
	"j83-pre-pr-moving-advertised-base-binds-merge-base":                   b6ReplacementBurn,
	"j86-approved-base-diff-local-parent-merge-preserves-approved-receipt": b6ReplacementBurn,
	"j90-explicit-frozen-reviewing-lineage-resumes-after-drift":            b6ReplacementBurn,
	"j94-escalated-changed-scope-negotiates-recovery":                      b6ReplacementBurn,
	"j97-pre-push-preserves-ls-remote-failure":                             b6ReplacementBurn,
	"j100-pre-push-unqualified-selector-ignores-unreachable-remote":        b6ReplacementBurn,
	"j03-kill-switch":                                                    b6ReplacementBurn,
	"j04-size-does-not-escalate":                                         b6ReplacementBurn,
	"j30-kill-switch-flipped-mid-review":                                 b6ReplacementBurn,
	"j35-correction-budget-exactly-zero":                                 b6ReplacementBurn,
	"j67-v5-capture-evidence-correction-descriptor-executes":             b6ReplacementBurn,
	"j91-audited-abandon-preplan-over-budget-correction":                 b6ReplacementBurn,
	"j95-targeted-validator-inspects-provider-bound-corrected-tree":      b6ReplacementBurn,
	"j47-disabled-mode-archives-discovered-scope-changed-authority":      b6ReplacementBurn,
	"j49-status-without-cwd-honors-kill-switch":                          b6ReplacementBurn,
	"j96-sdd-same-parent-repository-edit-authority":                      b6ReplacementBurn,
	"j107-sdd-approved-active-change-allows-shared-openspec-scaffolding": b6ReplacementBurn,
	"j128-historical-verification-does-not-block-apply":                  b6ReplacementBurn,
	"j108-sdd-post-review-verify-report-is-natively-bound":               b6ReplacementBurn,
	"j109-sdd-legacy-post-review-report-requires-current-attestation":    b6ReplacementBurn,

	// #3587 FINALIZE, evidence and retry journeys; #3587 removed the public
	// path they exercised.
	"j08-finalize-without-reviewer-results":       b6ReplacementLastReview,
	"j09-finalize-without-evidence":               b6ReplacementLastReview,
	"j16-detached-head":                           b6ReplacementLastReview,
	"j18-space-and-non-ascii-path":                b6ReplacementLastReview,
	"j19-submodule-gitlink":                       b6ReplacementLastReview,
	"j20-symlink-candidate":                       b6ReplacementLastReview,
	"j21-mode-only-change":                        b6ReplacementLastReview,
	"j22-pure-rename":                             b6ReplacementLastReview,
	"j23-deletion-only":                           b6ReplacementLastReview,
	"j24-empty-file":                              b6ReplacementLastReview,
	"j25-no-trailing-newline":                     b6ReplacementLastReview,
	"j26-crlf-content":                            b6ReplacementLastReview,
	"j27-merge-in-progress":                       b6ReplacementLastReview,
	"j28-rebase-in-progress":                      b6ReplacementLastReview,
	"j29-cherry-pick-in-progress":                 b6ReplacementLastReview,
	"j66-v5-capture-evidence-descriptors-execute": b6ReplacementLastReview,
	"j85-review-parse-refusals-are-preflight":     b6ReplacementLastReview,
	"j99-issue-2906-finalize-missing-contract":    b6ReplacementLastReview,

	"j15-linked-worktree":                  b6ReplacementSibling,
	"j98-sdd-flat-root-spec-is-discovered": b6ReplacementSibling,

	"j11-unborn-head": b6ReplacementUntracked,
}

// removeRetiredAtomicJourneys returns a fresh slice of the journeys whose ID
// is not retired, keeping their order. The input is left untouched.
func removeRetiredAtomicJourneys(journeys []Journey) []Journey {
	live := make([]Journey, 0, len(journeys))
	for _, journey := range journeys {
		if _, retired := retiredAtomicJourneyReplacements[journey.ID]; retired {
			continue
		}
		live = append(live, journey)
	}
	return live
}

// requirePendingApproval checks a FINALIZE response that burned the
// transaction: approved, an action mentioning a burn, and no receipt path.
func requirePendingApproval(lineage string) func(*Sandbox, Observation) error {
	return func(_ *Sandbox, observation Observation) error {
		var approval struct {
			Action      string `json:"action"`
			LineageID   string `json:"lineage_id"`
			State       string `json:"state"`
			ReceiptPath string `json:"receipt_path"`
		}
		if err := json.Unmarshal([]byte(observation.Stdout), &approval); err != nil {
			return fmt.Errorf("parse burned approval: %w", err)
		}
		burned := strings.Contains(strings.ToLower(approval.Action), "burn")
		if approval.LineageID != lineage || approval.State != "approved" || !burned || approval.ReceiptPath != "" {
			return fmt.Errorf("burned approval = %+v, want approved #3417 terminal action without a receipt path", approval)
		}
		return nil
	}
}

// requireUnmanagedShippedGate checks that a shipped delivery gate answered
// informationally and named nothing that could decide delivery.
func requireUnmanagedShippedGate(observation Observation, wantGate string) error {
	var gate struct {
		Result   string         `json:"result"`
		Allowed  bool           `json:"allowed"`
		Delivery string         `json:"delivery"`
		Context  map[string]any `json:"context"`
	}
	if err := json.Unmarshal([]byte(observation.Stdout), &gate); err != nil {
		return fmt.Errorf("parse informational shipped gate: %w", err)
	}
	named, _ := gate.Context["gate"].(string)
	if observation.ExitCode != 0 || gate.Result != "invalidated" || gate.Allowed || gate.Delivery != "unmanaged" ||
		len(gate.Context) != 1 || named != wantGate {
		return fmt.Errorf("shipped gate = exit %d payload=%+v, want informational unmanaged %s", observation.ExitCode, gate, wantGate)
	}
	lowered := strings.ToLower(observation.Stdout)
	for _, word := range []string{"receipt", "lineage", "approval"} {
		if strings.Contains(lowered, word) {
			return fmt.Errorf("shipped unmanaged gate retained deciding %q: %s", word, observation.Stdout)
		}
	}
	return nil
}

func atomicReviewJourneys() []Journey {
	return []Journey{{
		ID:     b6ReplacementBurn,
		Title:  "#3797/#4453/#4405: initial printed START and canonical reviewer results end in acknowledgement; unchanged selectorless STATUS is terminal",
		Source: "#3797 compact binding and #4453 terminal readback preserve canonical results before acknowledgement; #4405 replaces automatic post-burn START with target_already_acknowledged for the exact unchanged target. Explicit START is only for an intentionally independent review; delivery gates remain informational and unmanaged",
		Steps: []Step{
			{Name: "fixture: repository", Fixture: baseRepo},
			{Name: "fixture: high-risk candidate", Fixture: stageAtomicHighRiskCorrectionCandidate},
			{
				Name:      "selectorless STATUS renders and executes the initial printed START",
				Requires:  atomicReviewStatusCapability,
				Composite: startAtomicBurnFromSelectorlessStatus,
			},
			{
				Name:      "capture every exact four-lens result; the last response exposes canonical results before acknowledgement",
				Requires:  captureResultCapability,
				Composite: captureAtomicBurnReviewerSlots,
			},
			{
				Name:     "the exact acknowledgement leaves no reusable authority, receipt, or evidence",
				Requires: statusCapability,
				Composite: func(r *journeyRun) error {
					return requireAtomicLineageAcknowledged(r, r.sandbox.Lineage)
				},
			},
			{
				Name:      "all shipped gates are informational, non-deciding, and unmanaged",
				Requires:  validateCapability,
				Composite: requireAllUnmanagedShippedGates,
			},
			{
				Name:      "repeat selectorless STATUS for the exact unchanged target: terminal STOP target_already_acknowledged without START",
				Requires:  atomicReviewStatusCapability,
				Composite: requireAtomicBurnSelectorlessStatusTerminal,
			},
		},
	}}
}

// b6SetScratch records a scratch value, creating the map on first use.
func b6SetScratch(sandbox *Sandbox, key, value string) {
	if sandbox.Scratch == nil {
		sandbox.Scratch = map[string]string{}
	}
	sandbox.Scratch[key] = value
}

func atomicBurnLineageFor(r *journeyRun) (string, error) {
	if r.sandbox.Lineage == "" {
		return "", errors.New("atomic burn journey has no selectorless START lineage")
	}
	return r.sandbox.Lineage, nil
}

func startAtomicBurnFromSelectorlessStatus(r *journeyRun) error {
	lineage, err := startAtomicTransactionFromSelectorlessStatus(r)
	if err != nil {
		return fmt.Errorf("initial selectorless START: %w", err)
	}
	r.sandbox.Lineage = lineage
	b6SetScratch(r.sandbox, atomicBurnInitialKey, lineage)

	started, err := readAtomicReviewStatus(r, lineage)
	if err != nil {
		return err
	}
	if started.TargetIdentity == "" {
		return errors.New("initial transaction has no target identity")
	}
	b6SetScratch(r.sandbox, b6AtomicBurnTargetKey, started.TargetIdentity)
	return requireExplicitAtomicFourLensStatusFor(r, lineage)
}

func requireExplicitAtomicFourLensStatusFor(r *journeyRun, lineage string) error {
	status, err := readAtomicReviewStatus(r, lineage)
	if err != nil {
		return err
	}
	transition := status.NextTransition
	if status.Authority.LineageID != lineage || status.Authority.State != "reviewing" ||
		transition.Kind != "collect" || transition.ReasonCode != "reviewer_results_required" ||
		len(transition.Collect.Inputs) != 4 {
		return fmt.Errorf("post-burn STATUS = authority=%+v transition=%+v, want a new active four-lens transaction", status.Authority, status.NextTransition)
	}
	return nil
}

func captureAtomicBurnReviewerSlots(r *journeyRun) error {
	lineage, err := atomicBurnLineageFor(r)
	if err != nil {
		return err
	}
	return captureAtomicReviewerSlotsWithTerminalVerifier(r, lineage, false, requireAtomicLastCaptureReviewerResults)
}

func requireAllUnmanagedShippedGates(r *journeyRun) error {
	for _, gate := range []string{"post-apply", "pre-commit", "pre-push", "pre-pr", "release"} {
		observation := r.run(productArgsFor(r, "review", "validate", "--gate", gate), false)
		if err := requireUnmanagedShippedGate(observation, gate); err != nil {
			return err
		}
	}
	return nil
}

func requireAtomicBurnSelectorlessStatusTerminal(r *journeyRun) error {
	binding := r.sandbox.Scratch[atomicBurnInitialKey]
	target := r.sandbox.Scratch[b6AtomicBurnTargetKey]
	if binding == "" || target == "" {
		return errors.New("atomic burn journey did not record the burned selectorless binding and target")
	}
	status, err := readAtomicReviewStatus(r, "")
	if err != nil {
		return err
	}
	transition := status.NextTransition
	terminal := status.TargetIdentity == target &&
		transition.Kind == "stop" && transition.ReasonCode == "target_already_acknowledged" &&
		status.Authority.LineageID == "" && status.Authority.State == "" && status.Authority.Revision == "" &&
		transition.Execute.Operation == "" && transition.Execute.Command == "" && len(transition.Execute.Arguments) == 0 &&
		len(transition.Collect.Inputs) == 0 && transition.Continuation == nil
	if !terminal {
		return fmt.Errorf("selectorless STATUS after burn = %+v, want authority-free terminal target_already_acknowledged for %q without START", status, target)
	}
	return nil
}
