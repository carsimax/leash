package cli

import (
	"os"
	"strings"
	"testing"
)

// Every stop reason code review_next_transition.go emits has exactly one
// disposition: terminal, or continuable by the caller. That disposition must
// agree with whether the code's row in the docs table and in the shipped
// ledger contract opens with the literal "Terminal".

const reviewStopTerminalPrefix = "Terminal"

type reviewStopDisposition struct {
	Terminal      bool
	Justification string
	// ToolFault applies to terminal codes only: true when reaching the stop
	// proves a code defect (an invariant violation), false for a legitimate
	// terminal outcome. It stays nil for caller-continuable codes.
	ToolFault *bool
}

func reviewStopFault(value bool) *bool { return &value }

var reviewStopInvariantClassification = map[string]reviewStopDisposition{
	"acknowledged_predecessor_passive_delta": {
		Terminal:      true,
		ToolFault:     reviewStopFault(false),
		Justification: "The range only adds passive content to a candidate that is already acknowledged, so delivery follows the ordinary policy.",
	},
	"target_already_acknowledged": {
		Terminal:      true,
		ToolFault:     reviewStopFault(false),
		Justification: "The exact target was already acknowledged and its authority is spent; a changed target remains eligible.",
	},
	"captured_artifacts_unverifiable": {
		Terminal:      true,
		ToolFault:     reviewStopFault(false),
		Justification: "A captured artifact failed inspection, which is a data-integrity finding a maintainer has to inspect in the store.",
	},
	"captured_result_selection_unavailable": {
		Terminal:      true,
		ToolFault:     reviewStopFault(true),
		Justification: "Reaching this stop with every lens already captured is an internal invariant violation.",
	},
	"corrected_candidate_unavailable": {
		Justification: "The caller changes the candidate so it differs from the frozen original and reruns STATUS.",
	},
	"empty_base_diff_bootstrap_required": {
		Terminal:      true,
		ToolFault:     reviewStopFault(false),
		Justification: "The selected committed base yields no paths; only an external bootstrap or another history shape can help.",
	},
	"lens_context_budget_exceeded": {
		Terminal:      true,
		ToolFault:     reviewStopFault(false),
		Justification: "The frozen reviewer evidence cannot fit the budget; a smaller candidate has to start a new review.",
	},
	"acknowledged_boundary_reaches_head": {
		Justification: "The acknowledged boundary already reached HEAD; a new commit is offered again.",
	},
	"correction_context_budget_exceeded": {
		Justification: "The caller can run `review abandon` as the exit.",
	},
	"managed_assets_outdated": {
		Justification: "The stop names the `lsh sync` command to run, after which STATUS offers START again.",
	},
	"correction_request_unavailable": {
		Justification: "It is continuable through a manual abandonment that a maintainer authorizes.",
	},
	"corrupted_or_unverifiable_authority": {
		Terminal:      true,
		ToolFault:     reviewStopFault(false),
		Justification: "The repair preflight classified the authority as unsupported, so a maintainer has to inspect it.",
	},
	"manual_intervention_required": {
		Terminal:      true,
		ToolFault:     reviewStopFault(true),
		Justification: "This is the default branch of the authority-state switch, reached only by an unmodeled state.",
	},
	"missing_authority_binding": {
		Terminal:      true,
		ToolFault:     reviewStopFault(true),
		Justification: "A current target with no resolved binding is an internal invariant violation.",
	},
	"native_stop_required": {
		Terminal:      true,
		ToolFault:     reviewStopFault(false),
		Justification: "The escalated lineage is genuinely stuck and needs a maintainer review.",
	},
	"recovery_scope_unchanged": {
		Justification: "The caller changes the candidate's target identity and retries the scoped recover.",
	},
	"staged_workspace_overlay_recovery_unavailable": {
		Terminal:      true,
		ToolFault:     reviewStopFault(false),
		Justification: "A fresh target has no lineage to recover; the row names `--lineage` or dropping the overlay.",
	},
	"unachievable_lens_slot": {
		Justification: "`lsh review capture-unachievable … --withdraw=true` retracts the slot on the same lineage.",
	},
	"review_disabled": {
		Justification: "The caller runs `lsh review mode enable` and then reruns the STATUS command.",
	},
}

func TestReviewStopInvariantReasonCodesAreClassified(t *testing.T) {
	t.Parallel()
	source, err := os.ReadFile("review_next_transition.go")
	if err != nil {
		t.Fatal(err)
	}
	matches := reviewStopTransitionCallRegexp.FindAllStringSubmatch(string(source), -1)
	if len(matches) == 0 {
		t.Fatal("found no reviewStopTransition(\"...\") call sites in review_next_transition.go; the extraction regexp is stale")
	}
	emitted := map[string]bool{}
	for _, match := range matches {
		emitted[match[1]] = true
	}
	for code := range emitted {
		disposition, ok := reviewStopInvariantClassification[code]
		if !ok {
			t.Errorf("reason code %q is emitted by review_next_transition.go but has no entry in reviewStopInvariantClassification — classify it terminal (with a justification agreeing with the docs table) or fix it via a routing branch", code)
			continue
		}
		if disposition.Justification == "" {
			t.Errorf("reason code %q has an empty Justification in reviewStopInvariantClassification", code)
		}
	}
	for code := range reviewStopInvariantClassification {
		if !emitted[code] {
			t.Errorf("reviewStopInvariantClassification classifies reason code %q, which review_next_transition.go no longer emits — remove its entry (it was fixed by routing, not by exemption)", code)
		}
	}
}

func TestReviewStopInvariantTerminalClassificationAgreesWithDocs(t *testing.T) {
	t.Parallel()
	docs, err := os.ReadFile("../../docs/review-integration.md")
	if err != nil {
		t.Fatal(err)
	}
	section := reviewStopReasonDocsSection(t, string(docs))
	rows := reviewStopReasonDocsContinuations(t, section)
	if len(rows) == 0 {
		t.Fatal("found no codes in the \"Continue after a stop reason code\" table in docs/review-integration.md; the table heading or row shape moved")
	}
	for code, disposition := range reviewStopInvariantClassification {
		continuation, ok := rows[code]
		if !ok {
			t.Errorf("reason code %q has no docs row to cross-check (TestEveryReviewStopReasonCodeHasADocsContinuation should already have caught this)", code)
			continue
		}
		terminalRow := strings.HasPrefix(continuation, reviewStopTerminalPrefix)
		if disposition.Terminal != terminalRow {
			word := "does not"
			if terminalRow {
				word = "does"
			}
			t.Errorf("reason code %q classified Terminal=%v here, but its docs/review-integration.md row %s open with the literal %q marker — a code whose docs row names a concrete command must not be classified terminal, and a code whose docs row is genuinely terminal must not be classified caller-continuable", code, disposition.Terminal, word, reviewStopTerminalPrefix)
		}
	}
}

func TestReviewStopInvariantTerminalClassificationAgreesWithShippedContract(t *testing.T) {
	contract, err := os.ReadFile("../../internal/assets/skills/_shared/review-ledger-contract.md")
	if err != nil {
		t.Fatal(err)
	}
	rows := reviewStopReasonDocsContinuations(t, string(contract))
	if len(rows) == 0 {
		t.Fatal("found no stop-reason codes in the shipped review-ledger contract; the table shape moved")
	}
	for code := range rows {
		if _, ok := reviewStopInvariantClassification[code]; !ok {
			t.Errorf("shipped contract row %q is not a classified emittable code; a row nothing emits misroutes consumers", code)
		}
	}
	for code, disposition := range reviewStopInvariantClassification {
		row, ok := rows[code]
		if !ok {
			t.Errorf("classified code %q has no row in the shipped contract; a consumer receiving this stop cannot route it", code)
			continue
		}
		first80 := row[:min(80, len(row))]
		terminalRow := strings.HasPrefix(row, reviewStopTerminalPrefix)
		switch {
		case disposition.Terminal && !terminalRow:
			t.Errorf("code %q is classified terminal but its shipped row carries no %q marker: %q", code, reviewStopTerminalPrefix, first80)
		case !disposition.Terminal && terminalRow:
			t.Errorf("code %q is caller-continuable but its shipped row opens with %q: %q", code, reviewStopTerminalPrefix, first80)
		}
	}
}

func TestReviewStopInvariantToolFaultColumnIsWellFormed(t *testing.T) {
	t.Parallel()
	for code, disposition := range reviewStopInvariantClassification {
		if disposition.Terminal && disposition.ToolFault == nil {
			t.Errorf("reason code %q is terminal but has no ToolFault classification (task 5.1 requires every terminal-proof row to get one of the two values)", code)
		}
		if !disposition.Terminal && disposition.ToolFault != nil {
			t.Errorf("reason code %q is caller-continuable, so ToolFault does not apply and must stay nil, got %v", code, *disposition.ToolFault)
		}
	}
}
