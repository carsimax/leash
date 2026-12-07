package reviewtransaction

import "testing"

// EscalationAccounting and EscalationEvidence explain why a correction
// escalated and how much of the frozen budget it spent.

// accountingOnlyEscalatedState returns an escalated in-memory state whose
// correction checks both passed but whose cumulative correction lines (2)
// exceed a frozen budget of 1. The store keeps a reviewing record whose lens
// results were re-captured under that smaller budget.
func accountingOnlyEscalatedState(t *testing.T, repo, lineage string) CompactState {
	t.Helper()
	state, fix := pendingCompactCorrection(t, repo, lineage)
	fixHash := FixDeltaHashForSnapshot(fix)
	validation := bindTargetedValidationForTest(ScopedValidationResult{
		LedgerIDs:            state.FixFindingIDs,
		FixCausedFindings:    []Finding{},
		FollowUps:            []FollowUp{},
		OriginalCriteria:     ValidationCheck{EvidenceHash: hash("2"), FixDeltaHash: fixHash, Passed: true},
		CorrectionRegression: ValidationCheck{EvidenceHash: hash("3"), FixDeltaHash: fixHash, Passed: true},
	}, fix)
	if err := state.CompleteCorrection(fix, 2, validation); err != nil {
		t.Fatalf("complete correction: %v", err)
	}
	state.State = StateEscalated
	view, err := state.CompactReviewView()
	if err != nil {
		t.Fatalf("review view: %v", err)
	}

	legacy := state
	legacy.State = StateReviewing
	legacy.CurrentSnapshot = legacy.InitialSnapshot
	legacy.OriginalChangedLines = 1
	legacy.CorrectionBudget = 1
	legacy.CorrectionBudgetPolicy = ""
	legacy.FixFindingIDs = []string{}
	legacy.ProposedCorrectionLines = nil
	legacy.ActualCorrectionLines = nil
	legacy.FixDeltaHash = EmptyFixDeltaHash
	legacy.OriginalCriteria = nil
	legacy.CorrectionRegression = nil
	legacy.EvidenceHash = ""
	legacy.CorrectionAttempts = nil
	legacy.CumulativeCorrectionLines = 0
	legacy.AdmittedRoleResults = []CompactAdmittedRoleResult{}
	legacy.CapturePhaseEpoch = 0
	phase, err := deriveCompactCapturePhaseRevision(legacy)
	if err != nil {
		t.Fatalf("derive legacy capture phase: %v", err)
	}
	legacy.CapturePhaseRevision = phase

	store, err := CompactAuthoritativeStore(t.Context(), repo, legacy.LineageID)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	writeCompactFixtureRecord(t, store, legacy)
	for order := range legacy.SelectedLenses {
		captureCompactLens(t, store, legacy, order, view.LensResults[order].Findings...)
	}
	captured, err := store.Load()
	if err != nil {
		t.Fatalf("load re-captured record: %v", err)
	}

	state.OriginalChangedLines = 1
	state.CorrectionBudget = 1
	state.CorrectionBudgetPolicy = ""
	state.AdmittedRoleResults = captured.State.AdmittedRoleResults
	state.CapturePhaseRevision = captured.State.CapturePhaseRevision
	state.CapturePhaseEpoch = captured.State.CapturePhaseEpoch
	if err := state.Validate(); err != nil {
		t.Fatalf("validate escalated state: %v", err)
	}
	return state
}

// completedCorrectionWithChecks completes the pending correction of lineage
// with one line and the given check outcomes.
func completedCorrectionWithChecks(t *testing.T, lineage string, originalPassed, regressionPassed bool) CompactState {
	t.Helper()
	state, fix := pendingCompactCorrection(t, initSnapshotRepo(t), lineage)
	fixHash := FixDeltaHashForSnapshot(fix)
	validation := bindTargetedValidationForTest(ScopedValidationResult{
		LedgerIDs:            state.FixFindingIDs,
		FixCausedFindings:    []Finding{},
		FollowUps:            []FollowUp{},
		OriginalCriteria:     ValidationCheck{EvidenceHash: hash("2"), FixDeltaHash: fixHash, Passed: originalPassed},
		CorrectionRegression: ValidationCheck{EvidenceHash: hash("3"), FixDeltaHash: fixHash, Passed: regressionPassed},
	}, fix)
	if err := state.CompleteCorrection(fix, 1, validation); err != nil {
		t.Fatalf("complete correction: %v", err)
	}
	if state.State != StateEscalated {
		t.Fatalf("state = %q, want %q", state.State, StateEscalated)
	}
	return state
}

func TestCorrectionEscalationAccountingBudgetExceeded(t *testing.T) {
	state := accountingOnlyEscalatedState(t, initSnapshotRepo(t), "escalation-accounting-budget")
	accounting := state.EscalationAccounting()
	if accounting.Cause != CompactEscalationCauseBudgetExceeded {
		t.Fatalf("cause = %q, want %q", accounting.Cause, CompactEscalationCauseBudgetExceeded)
	}
	if accounting.Total != state.CorrectionBudget || accounting.Spent != state.CumulativeCorrectionLines {
		t.Fatalf("accounting = %+v, budget %d cumulative %d", accounting, state.CorrectionBudget, state.CumulativeCorrectionLines)
	}
	if accounting.Spent <= accounting.Total {
		t.Fatalf("fixture did not overspend: %+v", accounting)
	}
	if accounting.Remaining != 0 {
		t.Fatalf("remaining = %d, want clamped 0", accounting.Remaining)
	}

	state.CorrectionBudget = state.CumulativeCorrectionLines
	proposed := 1
	state.ProposedCorrectionLines = &proposed
	state.ActualCorrectionLines = nil
	evidence := state.EscalationEvidence()
	if evidence == nil {
		t.Fatal("escalation evidence is nil")
	}
	if evidence.Cause != "correction_budget_exceeded" {
		t.Fatalf("evidence cause = %q", evidence.Cause)
	}
	if evidence.FindingIDs == nil {
		t.Fatal("evidence finding ids are nil")
	}
}

func TestCorrectionEscalationAccountingOriginalCriteriaFailed(t *testing.T) {
	state := completedCorrectionWithChecks(t, "escalation-accounting-original-criteria", false, true)
	accounting := state.EscalationAccounting()
	if accounting.Cause != CompactEscalationCauseOriginalCriteriaFailed {
		t.Fatalf("cause = %q", accounting.Cause)
	}
	if accounting.Spent != 1 || accounting.Total != state.CorrectionBudget {
		t.Fatalf("accounting = %+v, budget %d", accounting, state.CorrectionBudget)
	}
	if accounting.Remaining != accounting.Total-accounting.Spent || accounting.Remaining <= 0 {
		t.Fatalf("remaining = %d, want positive %d", accounting.Remaining, accounting.Total-accounting.Spent)
	}
}

func TestCorrectionEscalationAccountingRegressionFailed(t *testing.T) {
	state := completedCorrectionWithChecks(t, "escalation-accounting-regression", true, false)
	if cause := state.EscalationAccounting().Cause; cause != CompactEscalationCauseCorrectionRegressionFailed {
		t.Fatalf("cause = %q, want %q", cause, CompactEscalationCauseCorrectionRegressionFailed)
	}
}

func TestCorrectionBeginRefusesForecastBeyondFrozenBudget(t *testing.T) {
	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "tracked.txt", "base\none\ntwo\nthree\nwrong\n")
	state, _, _ := correctionRequiredCompactAuthority(t, repo, "escalation-accounting-forecast")
	err := state.BeginCorrection(state.CorrectionBudget + 1)
	if err == nil || !IsCorrectionBudgetExceeded(err) {
		t.Fatalf("begin correction error = %v, want budget exceeded", err)
	}
	if state.State != StateCorrectionRequired {
		t.Fatalf("state = %q, want %q", state.State, StateCorrectionRequired)
	}
	if state.ProposedCorrectionLines != nil || state.ActualCorrectionLines != nil || state.CumulativeCorrectionLines != 0 {
		t.Fatalf("refused forecast mutated the state: proposed=%v actual=%v cumulative=%d",
			state.ProposedCorrectionLines, state.ActualCorrectionLines, state.CumulativeCorrectionLines)
	}
}

func TestCorrectionEscalationAccountingNotEscalatedHasNoCause(t *testing.T) {
	state, _ := pendingCompactCorrection(t, initSnapshotRepo(t), "escalation-accounting-not-escalated")
	accounting := state.EscalationAccounting()
	if accounting.Cause != "" {
		t.Fatalf("cause = %q, want none", accounting.Cause)
	}
	if accounting.Spent != state.CumulativeCorrectionLines || accounting.Total != state.CorrectionBudget {
		t.Fatalf("accounting = %+v, cumulative %d budget %d", accounting, state.CumulativeCorrectionLines, state.CorrectionBudget)
	}
}
