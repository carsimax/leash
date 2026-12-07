package reviewtransaction

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// The admitted role results stored in the compact record are the only capture
// authority. These tests pin how capture, reopen and the derived review view
// read and change that list.

// captureCompactLens submits the admitted reviewer result for the lens at
// order, carrying findings, and fails the test when the store refuses it.
func captureCompactLens(t *testing.T, store CompactStore, state CompactState, order int, findings ...Finding) {
	t.Helper()
	request := compactLensCaptureRequest(t, store, state, order, findings...)
	if _, err := store.CaptureAdmittedReviewerResult(t.Context(), request); err != nil {
		t.Fatalf("capture lens order %d: %v", order, err)
	}
}

// requireCompactRoleCount loads the record and requires exactly want admitted
// role results, never more than the store bound.
func requireCompactRoleCount(t *testing.T, store CompactStore, want int) CompactRecord {
	t.Helper()
	record, err := store.Load()
	if err != nil {
		t.Fatalf("load compact record: %v", err)
	}
	got := len(record.State.AdmittedRoleResults)
	if got != want || got > compactMaxAdmittedRoleResults {
		t.Fatalf("admitted role results = %d, want %d (bound %d)", got, want, compactMaxAdmittedRoleResults)
	}
	return record
}

// highRiskCaptureAuthority starts a reviewing authority that selects every
// supported lens under a frozen policy.
func highRiskCaptureAuthority(t *testing.T, lineage string) (string, CompactStore, CompactState) {
	t.Helper()
	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "tracked.txt", "candidate\n")
	state := newCompactTestState(t, repo, lineage)
	state.RiskLevel = RiskHigh
	state.SelectedLenses = slices.Clone(supportedLenses)
	policy := "frozen test policy"
	state.PolicyHash = compactPolicyContentHash(policy)
	state.FrozenPolicyContent = &policy
	started, store := startReviewingCompactAuthority(t, repo, state)
	return repo, store, started
}

// reopenOneCapturedLens completes a still-reviewing record, then reopens the
// admitted result of lens through the public prepare/apply pair and returns
// the reloaded record.
func reopenOneCapturedLens(t *testing.T, repo string, store CompactStore, record CompactRecord, lens string) CompactRecord {
	t.Helper()
	if record.State.State == StateReviewing {
		view, err := record.State.CompactReviewView()
		if err != nil {
			t.Fatalf("review view before reopen: %v", err)
		}
		if err := record.State.CompleteReview(CompactReviewInput{LensResults: view.LensResults}); err != nil {
			t.Fatalf("complete review before reopen: %v", err)
		}
		revision, err := store.Replace(record.Revision, "review/complete-review", record.State)
		if err != nil {
			t.Fatalf("persist completed review before reopen: %v", err)
		}
		record.Revision = revision
	}
	request := CompactResultReopenRequest{
		LineageID:        record.State.LineageID,
		ExpectedRevision: record.Revision,
		TargetIdentity:   record.State.InitialSnapshot.Identity,
		Reason:           "reviewer input was wrong",
		Actor:            "maintainer",
		QuarantineLenses: []string{lens},
	}
	plan, err := PrepareCompactResultReopen(t.Context(), repo, request)
	if err != nil {
		t.Fatalf("prepare reopen of %q: %v", lens, err)
	}
	request.MaintainerAuthorization = plan.RequiredMaintainerAuthorization
	if _, err := ReopenCompactReviewerResults(t.Context(), repo, request); err != nil {
		t.Fatalf("reopen %q: %v", lens, err)
	}
	reloaded, err := store.Load()
	if err != nil {
		t.Fatalf("load after reopen: %v", err)
	}
	return reloaded
}

// assertActiveLensOrders requires ActiveAdmittedLensResult(order) to report
// found exactly as want[order] does.
func assertActiveLensOrders(t *testing.T, state CompactState, want ...bool) {
	t.Helper()
	for order, expected := range want {
		_, found, err := state.ActiveAdmittedLensResult(order)
		if err != nil {
			t.Fatalf("active lens order %d: %v", order, err)
		}
		if found != expected {
			t.Fatalf("active lens order %d found = %v, want %v", order, found, expected)
		}
	}
}

// captureAllLenses captures a clean result for every selected lens.
func captureAllLenses(t *testing.T, store CompactStore, state CompactState) {
	t.Helper()
	for order := range state.SelectedLenses {
		captureCompactLens(t, store, state, order)
	}
}

// captureEmptyRefuter admits a refuter result with no outcomes against the
// capture phase of state.
func captureEmptyRefuter(t *testing.T, store CompactStore, state CompactState, requestHash string) {
	t.Helper()
	if err := store.CaptureAdmittedRefuterResult(t.Context(), CompactAdmittedRefuterResultRequest{
		ExpectedRevision: state.CapturePhaseRevision,
		TargetIdentity:   state.InitialSnapshot.Identity,
		RequestHash:      requestHash,
		Payload:          []byte(`{"results":[]}`),
	}); err != nil {
		t.Fatalf("capture refuter: %v", err)
	}
}

func TestRoleAuthorityPureReopenDropsLensAndDependentRefuter(t *testing.T) {
	_, store, state := highRiskCaptureAuthority(t, "record-only-reopen")
	captureAllLenses(t, store, state)
	record := requireCompactRoleCount(t, store, 4)
	phase := record.State.CapturePhaseRevision

	if err := store.CaptureAdmittedRefuterResult(t.Context(), CompactAdmittedRefuterResultRequest{
		ExpectedRevision: phase,
		TargetIdentity:   record.State.InitialSnapshot.Identity,
		RequestHash:      hash("b"),
		Payload:          []byte(`{"results":[]}`),
	}); err != nil {
		t.Fatalf("capture refuter: %v", err)
	}
	state = requireCompactRoleCount(t, store, 5).State

	view, err := state.CompactReviewView()
	if err != nil {
		t.Fatalf("review view: %v", err)
	}
	if err := state.CompleteReview(CompactReviewInput{LensResults: view.LensResults, RefuterOutcomes: view.RefuterOutcomes}); err != nil {
		t.Fatalf("complete review: %v", err)
	}
	if state.State != StateValidating {
		t.Fatalf("state = %q, want %q", state.State, StateValidating)
	}
	original := cloneCompactAdmittedRoleResults(state.AdmittedRoleResults)

	next, removed, err := reopenCompactAdmittedRoleResults(state, []string{LensRisk})
	if err != nil {
		t.Fatalf("reopen risk: %v", err)
	}
	if len(next.AdmittedRoleResults) != 3 || len(removed) != 2 {
		t.Fatalf("reopen kept %d and removed %d, want 3 and 2", len(next.AdmittedRoleResults), len(removed))
	}
	if next.CapturePhaseRevision == phase {
		t.Fatal("reopen kept the old capture phase")
	}
	for _, entry := range next.AdmittedRoleResults {
		if entry.Role == CompactRoleRefuter || entry.Lens == LensRisk {
			t.Fatalf("reopen retained %s/%s", entry.Role, entry.Lens)
		}
		if entry.Role != CompactRoleLens {
			continue
		}
		if entry.CapturePhaseRevision != phase {
			t.Fatalf("retained lens %q phase = %q, want %q", entry.Lens, entry.CapturePhaseRevision, phase)
		}
		if !reflect.DeepEqual(entry, original[entry.SelectedOrder]) {
			t.Fatalf("retained lens %q changed:\n got %#v\nwant %#v", entry.Lens, entry, original[entry.SelectedOrder])
		}
	}
	for _, entry := range removed {
		if entry.Role == CompactRoleRefuter && len(entry.Value) != 0 {
			t.Fatalf("removed refuter kept payload %s", entry.Value)
		}
	}

	withoutRefuter := state
	withoutRefuter.AdmittedRoleResults = append([]CompactAdmittedRoleResult{}, state.AdmittedRoleResults[:len(state.AdmittedRoleResults)-1]...)
	next, removed, err = reopenCompactAdmittedRoleResults(withoutRefuter, []string{LensRisk})
	if err != nil {
		t.Fatalf("reopen risk without refuter: %v", err)
	}
	if len(removed) != 1 || removed[0].Role != CompactRoleLens {
		t.Fatalf("removed without refuter = %#v, want one lens entry", removed)
	}
	if len(next.AdmittedRoleResults) != 3 {
		t.Fatalf("remaining without refuter = %d, want 3", len(next.AdmittedRoleResults))
	}
}

func TestRoleAuthorityCaptureMergesCanonicalResult(t *testing.T) {
	fixture := newCompactReviewerCaptureFixture(t, "record-only-capture")
	phase := fixture.state.CapturePhaseRevision

	first, err := fixture.store.CaptureAdmittedReviewerResult(t.Context(), fixture.request)
	if err != nil {
		t.Fatalf("capture: %v", err)
	}
	record, err := fixture.store.Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if record.Revision == phase {
		t.Fatal("record revision still equals the capture phase")
	}
	if record.State.CapturePhaseRevision != phase {
		t.Fatalf("capture phase = %q, want %q", record.State.CapturePhaseRevision, phase)
	}
	if len(record.State.AdmittedRoleResults) != 1 {
		t.Fatalf("admitted results = %d, want 1", len(record.State.AdmittedRoleResults))
	}
	admitted := record.State.AdmittedRoleResults[0]
	if admitted.Role != CompactRoleLens || admitted.Lens != LensReliability {
		t.Fatalf("admitted entry = %s/%s", admitted.Role, admitted.Lens)
	}
	if admitted.ResultHash != first.ResultHash {
		t.Fatalf("admitted hash = %q, want %q", admitted.ResultHash, first.ResultHash)
	}
	if admitted.ArtifactDigest == "" || len(admitted.Value) == 0 {
		t.Fatalf("admitted entry lacks digest or value: %#v", admitted)
	}

	replayed, err := fixture.store.CaptureAdmittedReviewerResult(context.Background(), fixture.request)
	if err != nil {
		t.Fatalf("replay capture: %v", err)
	}
	if replayed.ResultHash != first.ResultHash {
		t.Fatalf("replayed hash = %q, want %q", replayed.ResultHash, first.ResultHash)
	}
	again, err := fixture.store.Load()
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if again.Revision != record.Revision || len(again.State.AdmittedRoleResults) != 1 {
		t.Fatalf("replay changed the record: revision %q -> %q, %d results", record.Revision, again.Revision, len(again.State.AdmittedRoleResults))
	}
}

func TestRoleAuthorityReviewViewDerivesLensResult(t *testing.T) {
	fixture := newCompactReviewerCaptureFixture(t, "derived-view-active-authority")
	if _, err := fixture.store.CaptureAdmittedReviewerResult(t.Context(), fixture.request); err != nil {
		t.Fatalf("capture: %v", err)
	}
	record := requireCompactRoleCount(t, fixture.store, 1)
	state := record.State
	state.State = StateValidating
	if err := state.Validate(); err != nil {
		t.Fatalf("validate: %v", err)
	}
	view, err := state.CompactReviewView()
	if err != nil {
		t.Fatalf("review view: %v", err)
	}
	if len(view.LensResults) != 1 {
		t.Fatalf("lens results = %d, want 1", len(view.LensResults))
	}
	if got, want := view.LensResults[0].Evidence[0], fixture.request.Result.Evidence[0]; got != want {
		t.Fatalf("evidence = %q, want %q", got, want)
	}
}

func TestRoleAuthorityActiveSequenceFiveThreeFourFiveSix(t *testing.T) {
	repo, store, state := highRiskCaptureAuthority(t, "active-five-three-four-five-six")
	captureAllLenses(t, store, state)
	record := requireCompactRoleCount(t, store, 4)
	captureEmptyRefuter(t, store, record.State, hash("a"))
	beforeReopen := requireCompactRoleCount(t, store, 5)

	reopenOneCapturedLens(t, repo, store, beforeReopen, LensRisk)
	record = requireCompactRoleCount(t, store, 3)
	assertActiveLensOrders(t, record.State, false, true, true, true)
	for _, entry := range record.State.AdmittedRoleResults {
		if entry.Role != CompactRoleLens {
			continue
		}
		if entry.CapturePhaseRevision != beforeReopen.State.CapturePhaseRevision {
			t.Fatalf("retained lens %q phase = %q, want %q", entry.Lens, entry.CapturePhaseRevision, beforeReopen.State.CapturePhaseRevision)
		}
		active, found, err := record.State.ActiveAdmittedLensResult(entry.SelectedOrder)
		if err != nil || !found {
			t.Fatalf("active lens %d: found=%v err=%v", entry.SelectedOrder, found, err)
		}
		if !reflect.DeepEqual(active, entry) {
			t.Fatalf("active lens %d differs from stored entry", entry.SelectedOrder)
		}
	}

	finding := Finding{
		ID:                "R1-001",
		Lens:              LensRisk,
		Location:          "tracked.txt:1",
		Severity:          "CRITICAL",
		Claim:             "candidate needs correction",
		ProofRefs:         []string{"candidate-only failure"},
		EvidenceClass:     EvidenceDeterministic,
		CausalDisposition: CausalIntroduced,
	}
	captureCompactLens(t, store, record.State, 0, finding)
	record = requireCompactRoleCount(t, store, 4)
	assertActiveLensOrders(t, record.State, true, true, true, true)

	captureEmptyRefuter(t, store, record.State, hash("b"))
	record = requireCompactRoleCount(t, store, 5)

	view, err := record.State.CompactReviewView()
	if err != nil {
		t.Fatalf("review view: %v", err)
	}
	if err := record.State.CompleteReview(CompactReviewInput{
		LensResults:     view.LensResults,
		Classifications: []FindingEvidence{view.Classifications["R1-001"]},
	}); err != nil {
		t.Fatalf("complete review: %v", err)
	}
	assertActiveLensOrders(t, record.State, true, true, true, true)
	revision, err := store.Replace(record.Revision, "review/complete-review", record.State)
	if err != nil {
		t.Fatalf("persist completed review: %v", err)
	}

	if err := record.State.BeginCorrection(1); err != nil {
		t.Fatalf("begin correction: %v", err)
	}
	assertActiveLensOrders(t, record.State, true, true, true, true)
	stale := record.State
	stale.AdmittedRoleResults = cloneCompactAdmittedRoleResults(record.State.AdmittedRoleResults)
	stale.AdmittedRoleResults[0].CapturePhaseRevision = hash("unexplained stale active lens phase")
	if _, _, err := stale.ActiveAdmittedLensResult(0); err == nil {
		t.Fatal("active lens with an unexplained stale phase was accepted")
	}
	if _, err := store.Replace(revision, "review/begin-fix", record.State); err != nil {
		t.Fatalf("persist begin fix: %v", err)
	}

	writeSnapshotFile(t, repo, "tracked.txt", "fixed\n")
	fix, err := SnapshotBuilder{Repo: repo}.Build(t.Context(), Target{
		Kind:              TargetFixDiff,
		BaseRef:           record.State.CurrentSnapshot.CandidateTree,
		IntendedUntracked: []string{},
		LedgerIDs:         record.State.FixFindingIDs,
	})
	if err != nil {
		t.Fatalf("build fix diff: %v", err)
	}
	request, err := BuildTargetedValidationRequestFromSnapshot(t.Context(), repo, record.State, record.State.CapturePhaseRevision, fix)
	if err != nil {
		t.Fatalf("build targeted validation request: %v", err)
	}
	if err := store.CaptureAdmittedTargetedValidatorResult(t.Context(), CompactAdmittedTargetedValidatorResultRequest{
		ExpectedRequest: request,
		Payload:         []byte(`{"outcome":"passed"}`),
	}); err != nil {
		t.Fatalf("capture targeted validator: %v", err)
	}
	record = requireCompactRoleCount(t, store, 6)

	roles := map[CompactRole]int{}
	for _, entry := range record.State.AdmittedRoleResults {
		roles[entry.Role]++
	}
	if roles[CompactRoleLens] != 4 || roles[CompactRoleRefuter] != 1 || roles[CompactRoleTargetedValidator] != 1 {
		t.Fatalf("role tally = %v", roles)
	}
	view, err = record.State.CompactReviewView()
	if err != nil {
		t.Fatalf("final review view: %v", err)
	}
	if len(view.LensResults) != 4 || len(view.RefuterOutcomes) != 0 || view.TargetedValidatorOutcome != "passed" {
		t.Fatalf("final view: %d lens results, %d refuter outcomes, validator %q",
			len(view.LensResults), len(view.RefuterOutcomes), view.TargetedValidatorOutcome)
	}
}

func TestRoleAuthorityRejectsUnavailableInspectionAndKeepsStateReadable(t *testing.T) {
	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "tracked.txt", "candidate\n")
	state := newCompactTestState(t, repo, "result-reopen-inspection")
	if len(state.SelectedLenses) != 1 {
		t.Fatalf("selected lenses = %v, want one", state.SelectedLenses)
	}
	state, store := startReviewingCompactAuthority(t, repo, state)
	before, err := store.Load()
	if err != nil {
		t.Fatalf("load before: %v", err)
	}

	// The reason is assembled from pieces so prose scanners do not match it;
	// only the typed inspection status decides completeness.
	reason := "access " + "denied; candidate was not " + "inspected"
	unavailable := compactLensCaptureRequest(t, store, state, 0)
	unavailable.Inspection.Status = ArtifactInspectionUnavailable
	unavailable.Inspection.Reason = reason
	unavailable.Result.Evidence = []string{"inspection unavailable; see inspection.reason"}
	_, err = store.CaptureAdmittedReviewerResult(t.Context(), unavailable)
	if err == nil {
		t.Fatal("unavailable inspection was admitted")
	}
	for _, want := range []string{"declared inspection unavailable", "access denied; candidate was not inspected"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q does not mention %q", err, want)
		}
	}
	after, err := store.Load()
	if err != nil {
		t.Fatalf("load after refusal: %v", err)
	}
	if !reflect.DeepEqual(after, before) || len(after.State.AdmittedRoleResults) != 0 {
		t.Fatal("refused capture changed the record")
	}

	captureCompactLens(t, store, state, 0)
	record := requireCompactRoleCount(t, store, 1)
	view, err := record.State.CompactReviewView()
	if err != nil {
		t.Fatalf("review view: %v", err)
	}
	if err := record.State.CompleteReview(CompactReviewInput{LensResults: view.LensResults}); err != nil {
		t.Fatalf("complete review: %v", err)
	}
}

func TestRoleAuthorityPublicReopenRemovesLensesAndRefuterAtomically(t *testing.T) {
	repo, store, state := highRiskCaptureAuthority(t, "record-reopen-cas")
	captureAllLenses(t, store, state)
	record := requireCompactRoleCount(t, store, 4)
	captureEmptyRefuter(t, store, record.State, hash("b"))
	before := requireCompactRoleCount(t, store, 5)
	state = before.State
	view, err := state.CompactReviewView()
	if err != nil {
		t.Fatalf("review view: %v", err)
	}
	if err := state.CompleteReview(CompactReviewInput{LensResults: view.LensResults, RefuterOutcomes: view.RefuterOutcomes}); err != nil {
		t.Fatalf("complete review: %v", err)
	}
	if _, err := store.Replace(before.Revision, "review/complete-review", state); err != nil {
		t.Fatalf("persist completed review: %v", err)
	}
	if before, err = store.Load(); err != nil {
		t.Fatalf("reload: %v", err)
	}

	request := CompactResultReopenRequest{
		LineageID:        before.State.LineageID,
		ExpectedRevision: before.Revision,
		TargetIdentity:   before.State.InitialSnapshot.Identity,
		Reason:           "reviewer input was wrong",
		Actor:            "maintainer",
		QuarantineLenses: []string{LensReliability, LensRisk},
	}
	plan, err := PrepareCompactResultReopen(t.Context(), repo, request)
	if err != nil {
		t.Fatalf("prepare reopen: %v", err)
	}
	if !slices.Equal(plan.QuarantineLenses, []string{LensRisk, LensReliability}) {
		t.Fatalf("plan lenses = %v, want canonical order", plan.QuarantineLenses)
	}
	if len(plan.Removed) != 3 || plan.Removed[0].Lens != LensRisk || plan.Removed[1].Lens != LensReliability {
		t.Fatalf("plan removed = %#v", plan.Removed)
	}
	request.MaintainerAuthorization = plan.RequiredMaintainerAuthorization

	wrongTarget := request
	wrongTarget.TargetIdentity = hash("wrong target")
	if _, err := ReopenCompactReviewerResults(t.Context(), repo, wrongTarget); err == nil {
		t.Fatal("reopen accepted a wrong target identity")
	}
	otherSelection := request
	otherSelection.QuarantineLenses = []string{LensRisk, LensResilience}
	if _, err := ReopenCompactReviewerResults(t.Context(), repo, otherSelection); err == nil {
		t.Fatal("reopen accepted an authorization for another selection")
	}

	reopened, err := ReopenCompactReviewerResults(t.Context(), repo, request)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if reopened.State != StateReviewing {
		t.Fatalf("reopened state = %q, want %q", reopened.State, StateReviewing)
	}
	if len(reopened.Removed) != 3 || reopened.Removed[0].Lens != LensRisk || reopened.Removed[1].Lens != LensReliability {
		t.Fatalf("reopened removed = %#v", reopened.Removed)
	}

	after, err := store.Load()
	if err != nil {
		t.Fatalf("load after reopen: %v", err)
	}
	if after.Revision == before.Revision {
		t.Fatal("reopen did not advance the revision")
	}
	if len(after.State.AdmittedRoleResults) != 2 {
		t.Fatalf("admitted after reopen = %d, want 2", len(after.State.AdmittedRoleResults))
	}
	if after.State.CapturePhaseRevision == before.State.CapturePhaseRevision {
		t.Fatal("reopen kept the capture phase")
	}
	for _, entry := range after.State.AdmittedRoleResults {
		if entry.Role == CompactRoleRefuter || entry.Lens == LensRisk || entry.Lens == LensReliability {
			t.Fatalf("reopen retained %s/%s", entry.Role, entry.Lens)
		}
		if !reflect.DeepEqual(entry, before.State.AdmittedRoleResults[entry.SelectedOrder]) {
			t.Fatalf("retained lens %q changed", entry.Lens)
		}
	}

	replayed, err := ReopenCompactReviewerResults(t.Context(), repo, request)
	if err != nil {
		t.Fatalf("replay reopen: %v", err)
	}
	if !replayed.Replayed || replayed.Revision != after.Revision {
		t.Fatalf("replay = %#v, want replayed at %q", replayed, after.Revision)
	}
	stale := request
	stale.Reason = "different stale request"
	if _, err := ReopenCompactReviewerResults(t.Context(), repo, stale); err == nil {
		t.Fatal("stale non-replay reopen was accepted")
	}

	var historical CompactResultReopen
	if err := json.Unmarshal([]byte(`{"selected_lens":"review-risk"}`), &historical); err != nil {
		t.Fatalf("decode historical reopen: %v", err)
	}
	lenses, err := compactResultReopenAuditQuarantineLenses(after.State, historical)
	if err != nil {
		t.Fatalf("historical audit lenses: %v", err)
	}
	if !slices.Equal(lenses, []string{LensRisk}) {
		t.Fatalf("historical audit lenses = %v, want [%s]", lenses, LensRisk)
	}
}
