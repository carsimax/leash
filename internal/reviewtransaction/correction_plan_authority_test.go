package reviewtransaction

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// BuildCorrectionPlanRequest projects exactly the fix set admitted compact
// authority produced. It never rewrites outcomes and it tells a request
// contract refusal apart from an authority refusal.

// planFinding is one row of the correction plan fixture: a finding, its
// classification class and proof.
type planFinding struct {
	id, location, claim, proof string
	class                      EvidenceClass
}

var (
	planFindingCorroborated = planFinding{"R3-001", "tracked.txt:2", "candidate exposes the wrong behavior", "reproduced candidate failure", EvidenceDeterministic}
	planFindingInconclusive = planFinding{"R3-002", "tracked.txt:3", "candidate worsens the behavior", "candidate-specific interpretation", EvidenceInferential}
	planFindingRefuted      = planFinding{"R3-003", "tracked.txt:4", "candidate breaks the behavior", "candidate-specific interpretation", EvidenceInferential}
)

// planAuthority starts a reviewing authority over a fixed candidate, captures
// one lens result with rows and the refuter outcomes, and returns the
// completed in-memory state with its store. The completed state is persisted
// only when persist is true.
func planAuthority(t *testing.T, repo, lineage string, prepare func(CompactState) CompactState, rows []planFinding, outcomes []EvidenceResult, persist bool) (CompactState, CompactStore) {
	t.Helper()
	writeSnapshotFile(t, repo, "tracked.txt", "base\none\ntwo\nthree\nwrong\n")
	state := prepare(newCompactTestState(t, repo, lineage))
	if len(state.SelectedLenses) == 0 {
		t.Fatalf("fixture %q selected no lens", lineage)
	}
	state, store := startReviewingCompactAuthority(t, repo, state)
	lens := state.SelectedLenses[0]

	findings := make([]Finding, 0, len(rows))
	classifications := make([]FindingEvidence, 0, len(rows))
	for _, row := range rows {
		findings = append(findings, Finding{
			ID:                row.id,
			Lens:              lens,
			Location:          row.location,
			Severity:          "CRITICAL",
			Claim:             row.claim,
			ProofRefs:         []string{row.proof},
			EvidenceClass:     row.class,
			CausalDisposition: CausalIntroduced,
		})
		classifications = append(classifications, FindingEvidence{
			FindingID: row.id,
			Class:     row.class,
			Causality: CausalIntroduced,
			Proof:     row.proof,
		})
	}
	next, record := captureAndCompleteCompactReview(t, store, state, CompactReviewInput{
		LensResults: []LensResult{{
			Lens:     lens,
			Findings: findings,
			Evidence: []string{"inspected the complete frozen candidate scope"},
		}},
		Classifications: classifications,
		RefuterOutcomes: outcomes,
	})
	if next.State != StateCorrectionRequired {
		t.Fatalf("completed state = %q, want %q", next.State, StateCorrectionRequired)
	}
	if persist {
		if _, err := store.Replace(record.Revision, "review/complete-review", next); err != nil {
			t.Fatalf("persist completed review: %v", err)
		}
	}
	return next, store
}

// mixedOutcomeAuthorityFrom persists an authority with one corroborated, one
// inconclusive and one refuted finding; the fix set is R3-001 and R3-002.
func mixedOutcomeAuthorityFrom(t *testing.T, repo, lineage string, prepare func(CompactState) CompactState) (CompactState, CompactStore) {
	t.Helper()
	state, store := planAuthority(t, repo, lineage, prepare,
		[]planFinding{planFindingCorroborated, planFindingInconclusive, planFindingRefuted},
		[]EvidenceResult{
			{FindingID: "R3-002", Outcome: OutcomeInconclusive, Proof: "could not disprove"},
			{FindingID: "R3-003", Outcome: OutcomeRefuted, Proof: "disproved on the base tree"},
		}, true)
	if !slices.Equal(state.FixFindingIDs, []string{"R3-001", "R3-002"}) {
		t.Fatalf("fix finding ids = %v, want [R3-001 R3-002]", state.FixFindingIDs)
	}
	return state, store
}

func mixedOutcomeAuthority(t *testing.T, repo, lineage string) (CompactState, CompactStore) {
	t.Helper()
	return mixedOutcomeAuthorityFrom(t, repo, lineage, keepCompactState)
}

func keepCompactState(state CompactState) CompactState { return state }

func requireViewOutcome(t *testing.T, state CompactState, id string, want EvidenceOutcome) {
	t.Helper()
	view, err := state.CompactReviewView()
	if err != nil {
		t.Fatalf("review view: %v", err)
	}
	if got := view.Outcomes[id]; got != want {
		t.Fatalf("outcome of %s = %q, want %q", id, got, want)
	}
}

func TestCorrectionPlanAcceptsCompactAuthorizedInconclusiveFindings(t *testing.T) {
	t.Run("mixed corroborated and inconclusive findings", func(t *testing.T) {
		state, store := mixedOutcomeAuthority(t, initSnapshotRepo(t), "correction-plan-mixed")
		request, err := BuildCorrectionPlanRequest(state, state.CapturePhaseRevision)
		if err != nil {
			t.Fatalf("build request: %v", err)
		}
		if !slices.Equal(request.FixFindingIDs, []string{"R3-001", "R3-002"}) {
			t.Fatalf("fix finding ids = %v", request.FixFindingIDs)
		}
		if len(request.Findings) != 2 || request.Findings[0].ID != "R3-001" || request.Findings[1].ID != "R3-002" {
			t.Fatalf("findings = %#v", request.Findings)
		}
		if request.Findings[1].EvidenceClass != EvidenceInferential || request.Findings[1].CausalDisposition != CausalIntroduced {
			t.Fatalf("inconclusive finding = %#v", request.Findings[1])
		}
		if err := ValidateCorrectionPlanRequest(request); err != nil {
			t.Fatalf("validate request: %v", err)
		}
		requireViewOutcome(t, state, "R3-002", OutcomeInconclusive)
		requireViewOutcome(t, state, "R3-001", OutcomeCorroborated)

		reloaded, err := store.Load()
		if err != nil {
			t.Fatalf("reload: %v", err)
		}
		again, err := BuildCorrectionPlanRequest(reloaded.State, reloaded.State.CapturePhaseRevision)
		if err != nil {
			t.Fatalf("build from reloaded state: %v", err)
		}
		if !reflect.DeepEqual(again, request) {
			t.Fatal("request from the persisted state differs")
		}
		if len(reloaded.State.CorrectionAttempts) != 0 || reloaded.State.CumulativeCorrectionLines != 0 {
			t.Fatal("building a plan request recorded a correction attempt")
		}
	})

	t.Run("inconclusive-only findings keep bounded correction available", func(t *testing.T) {
		state, _ := planAuthority(t, initSnapshotRepo(t), "correction-plan-inconclusive-only", keepCompactState,
			[]planFinding{planFindingInconclusive},
			[]EvidenceResult{{FindingID: "R3-002", Outcome: OutcomeInconclusive, Proof: "could not disprove"}}, false)
		request, err := BuildCorrectionPlanRequest(state, state.CapturePhaseRevision)
		if err != nil {
			t.Fatalf("build request: %v", err)
		}
		if !slices.Equal(request.FixFindingIDs, []string{"R3-002"}) || len(request.Findings) != 1 {
			t.Fatalf("request fix set = %v with %d findings", request.FixFindingIDs, len(request.Findings))
		}
		requireViewOutcome(t, state, "R3-002", OutcomeInconclusive)
	})

	t.Run("corroborated-only findings keep existing behavior", func(t *testing.T) {
		state, _ := planAuthority(t, initSnapshotRepo(t), "correction-plan-corroborated-only", keepCompactState,
			[]planFinding{planFindingCorroborated}, nil, false)
		request, err := BuildCorrectionPlanRequest(state, state.CapturePhaseRevision)
		if err != nil {
			t.Fatalf("build request: %v", err)
		}
		if !slices.Equal(request.FixFindingIDs, []string{"R3-001"}) || len(request.Findings) != 1 {
			t.Fatalf("request fix set = %v with %d findings", request.FixFindingIDs, len(request.Findings))
		}
	})

	t.Run("refuted findings stay excluded and injected IDs are rejected", func(t *testing.T) {
		state, _ := mixedOutcomeAuthority(t, initSnapshotRepo(t), "correction-plan-refuted-excluded")
		for _, injected := range []string{"R3-003", "R3-999"} {
			forged := state
			forged.FixFindingIDs = append(slices.Clone(state.FixFindingIDs), injected)
			_, err := BuildCorrectionPlanRequest(forged, forged.CapturePhaseRevision)
			if err == nil || !strings.Contains(err.Error(), "not satisfied by admitted compact authority") {
				t.Fatalf("injected %s: error = %v", injected, err)
			}
		}
	})
}

func TestCorrectionPlanClassifiesUnbuildableRequestApartFromAuthority(t *testing.T) {
	state, _ := mixedOutcomeAuthority(t, initSnapshotRepo(t), "correction-plan-unbuildable")

	t.Run("request contract refusal: zero frozen budget", func(t *testing.T) {
		zero, _ := mixedOutcomeAuthorityFrom(t, initSnapshotRepo(t), "correction-plan-zero-budget", func(state CompactState) CompactState {
			state.OriginalChangedLines = 0
			state.CorrectionBudget = 0
			return state
		})
		if err := zero.Validate(); err != nil {
			t.Fatalf("zero-budget state does not validate: %v", err)
		}
		_, err := BuildCorrectionPlanRequest(zero, zero.CapturePhaseRevision)
		if err == nil || err.Error() != "correction plan request budget is invalid" {
			t.Fatalf("error = %v", err)
		}
		if !errors.Is(err, ErrCorrectionPlanRequestUnbuildable) {
			t.Fatal("budget refusal is not classified as unbuildable")
		}
	})

	emptyFixSet := state
	emptyFixSet.FixFindingIDs = []string{}
	outsideAuthority := state
	outsideAuthority.FixFindingIDs = append(slices.Clone(state.FixFindingIDs), "R3-003")
	cases := []struct {
		name     string
		state    CompactState
		revision string
		want     string
	}{
		{"stale capture phase", state, "sha256:" + strings.Repeat("0", 64), "correction plan request requires the exact compact capture phase"},
		{"empty fix set", emptyFixSet, emptyFixSet.CapturePhaseRevision, "correction plan request requires an available compact correction"},
		{"fix set outside admitted authority", outsideAuthority, outsideAuthority.CapturePhaseRevision, "correction plan request findings are not satisfied by admitted compact authority"},
	}
	for _, tc := range cases {
		t.Run("authority refusal: "+tc.name, func(t *testing.T) {
			_, err := BuildCorrectionPlanRequest(tc.state, tc.revision)
			if err == nil || err.Error() != tc.want {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
			if errors.Is(err, ErrCorrectionPlanRequestUnbuildable) {
				t.Fatal("authority refusal is classified as unbuildable")
			}
		})
	}

	if _, err := BuildCorrectionPlanRequest(state, state.CapturePhaseRevision); err != nil {
		t.Fatalf("build from the unmodified state: %v", err)
	}
}
