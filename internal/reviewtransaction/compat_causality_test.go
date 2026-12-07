package reviewtransaction

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
)

// compatPersistHistoricalCompletedState completes a review with one
// in-genesis finding and writes the record straight to disk, bypassing
// Replace, the way an older release left it.
func compatPersistHistoricalCompletedState(t *testing.T, repo, lineage string) (CompactStore, CompactRecord, []byte) {
	t.Helper()
	state := newCompactTestState(t, repo, lineage)
	state, store := startReviewingCompactAuthority(t, repo, state)
	finding := Finding{
		ID:                "R3-001",
		Lens:              "reliability",
		Location:          "tracked.txt:1",
		Severity:          "CRITICAL",
		Claim:             "observable failure",
		ProofRefs:         []string{"candidate failure"},
		EvidenceClass:     EvidenceDeterministic,
		CausalDisposition: CausalIntroduced,
	}
	state, _ = captureAndCompleteCompactReview(t, store, state, CompactReviewInput{
		LensResults: []LensResult{{
			Lens:     LensReliability,
			Findings: []Finding{finding},
			Evidence: []string{"reviewed exact candidate"},
		}},
		Classifications: []FindingEvidence{{
			FindingID: "R3-001",
			Class:     EvidenceDeterministic,
			Causality: CausalIntroduced,
			Proof:     "candidate failure",
		}},
	})
	record, payload, err := makeCompactRecord(state)
	if err != nil {
		t.Fatalf("build historical record: %v", err)
	}
	if err := writeAtomic(store.StatePath(), payload, 0o644); err != nil {
		t.Fatalf("write historical record: %v", err)
	}
	return store, record, payload
}

// compatMustMarshal encodes value as compact JSON or fails the test.
func compatMustMarshal(t *testing.T, value any) []byte {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("encode %T: %v", value, err)
	}
	return encoded
}

func TestCompatReviewBoundsCandidateCausalityToGenesis(t *testing.T) {
	type branch int
	const (
		refusedAtCapture branch = iota
		needsRefuter
		completes
	)
	rows := []struct {
		name         string
		location     string
		causality    CausalDisposition
		class        EvidenceClass
		branch       branch
		refuter      []EvidenceResult
		wantState    State
		wantCausal   CausalDisposition
		wantOutcome  EvidenceOutcome
		wantFix      bool
		wantFollowUp bool
	}{
		{name: "missing location", location: "", causality: CausalIntroduced, class: EvidenceDeterministic, branch: refusedAtCapture},
		{name: "malformed location", location: "tracked.txt", causality: CausalBehaviorActivated, class: EvidenceDeterministic, branch: refusedAtCapture},
		{name: "absolute location", location: "/tracked.txt:1", causality: CausalWorsened, class: EvidenceDeterministic, branch: refusedAtCapture},
		{name: "windows absolute location", location: "C:/tracked.txt:1", causality: CausalWorsened, class: EvidenceDeterministic, branch: refusedAtCapture},
		{name: "traversal location", location: "../tracked.txt:1", causality: CausalIntroduced, class: EvidenceDeterministic, branch: refusedAtCapture},
		{name: "outside genesis", location: "legacy/unsafe.go:5", causality: CausalBehaviorActivated, class: EvidenceDeterministic, branch: refusedAtCapture},
		{
			name: "in genesis introduced", location: "tracked.txt:1", causality: CausalIntroduced, class: EvidenceDeterministic, branch: completes,
			wantState: StateCorrectionRequired, wantCausal: CausalIntroduced, wantOutcome: OutcomeCorroborated, wantFix: true,
		},
		{name: "pre-existing remains follow-up", location: "legacy/unsafe.go:5", causality: CausalPreExisting, class: EvidenceDeterministic, branch: refusedAtCapture},
		{name: "base-only remains follow-up", location: "legacy/unsafe.go:5", causality: CausalBaseOnly, class: EvidenceDeterministic, branch: refusedAtCapture},
		{
			name: "explicit unknown remains escalated", location: "tracked.txt:1", causality: CausalUnknown, class: EvidenceDeterministic, branch: completes,
			wantState: StateEscalated, wantCausal: CausalUnknown, wantOutcome: OutcomeInconclusive,
		},
		{name: "in genesis inferential requires refuter", location: "tracked.txt:1", causality: CausalIntroduced, class: EvidenceInferential, branch: needsRefuter},
		{
			name: "in genesis inferential uses one refuter", location: "tracked.txt:1", causality: CausalIntroduced, class: EvidenceInferential, branch: completes,
			refuter:   []EvidenceResult{{FindingID: "R3-001", Outcome: OutcomeCorroborated, Proof: "independent reproduction"}},
			wantState: StateCorrectionRequired, wantCausal: CausalIntroduced, wantOutcome: OutcomeCorroborated, wantFix: true,
		},
		{
			name: "in genesis inferential refuter inconclusive routes to correction", location: "tracked.txt:1", causality: CausalIntroduced, class: EvidenceInferential, branch: completes,
			refuter:   []EvidenceResult{{FindingID: "R3-001", Outcome: OutcomeInconclusive, Proof: "could not disprove"}},
			wantState: StateCorrectionRequired, wantCausal: CausalIntroduced, wantOutcome: OutcomeInconclusive, wantFix: true,
		},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			repo := initSnapshotRepo(t)
			writeSnapshotFile(t, repo, "tracked.txt", "candidate\n")
			state := newCompactTestState(t, repo, "causal-scope")
			state, store := startReviewingCompactAuthority(t, repo, state)
			finding := Finding{
				ID:                "R3-001",
				Lens:              "reliability",
				Location:          row.location,
				Severity:          "CRITICAL",
				Claim:             "observable failure",
				ProofRefs:         []string{"defect reproduced"},
				EvidenceClass:     row.class,
				CausalDisposition: row.causality,
			}

			switch row.branch {
			case refusedAtCapture:
				request := compactLensCaptureRequest(t, store, state, 0, finding)
				if _, err := store.CaptureAdmittedReviewerResult(t.Context(), request); err == nil {
					t.Fatalf("capture accepted out-of-scope location %q", row.location)
				}
				record := requireCompactRoleCount(t, store, 0)
				if record.State.CapturePhaseRevision != state.CapturePhaseRevision {
					t.Fatalf("refused capture moved the capture phase: %q, want %q",
						record.State.CapturePhaseRevision, state.CapturePhaseRevision)
				}
			case needsRefuter:
				captureCompactLens(t, store, state, 0, finding)
				record := requireCompactRoleCount(t, store, 1)
				view, err := record.State.CompactReviewView()
				if err != nil {
					t.Fatalf("CompactReviewView: %v", err)
				}
				if err := record.State.CompleteReview(CompactReviewInput{LensResults: view.LensResults}); err == nil {
					t.Fatalf("an inferential finding completed without a refuter")
				}
			case completes:
				state, _ = captureAndCompleteCompactReview(t, store, state, CompactReviewInput{
					LensResults: []LensResult{{
						Lens:     LensReliability,
						Findings: []Finding{finding},
						Evidence: []string{"reviewed exact candidate"},
					}},
					Classifications: []FindingEvidence{{
						FindingID: "R3-001",
						Class:     row.class,
						Causality: row.causality,
						Proof:     "defect reproduced",
					}},
					RefuterOutcomes: row.refuter,
				})
				view, err := state.CompactReviewView()
				if err != nil {
					t.Fatalf("CompactReviewView: %v", err)
				}
				if state.State != row.wantState {
					t.Errorf("state = %q, want %q", state.State, row.wantState)
				}
				if got := view.Classifications["R3-001"].Causality; got != row.wantCausal {
					t.Errorf("causality = %q, want %q", got, row.wantCausal)
				}
				if got := view.Outcomes["R3-001"]; got != row.wantOutcome {
					t.Errorf("outcome = %q, want %q", got, row.wantOutcome)
				}
				if got := len(state.FixFindingIDs) == 1; got != row.wantFix {
					t.Errorf("fix scheduled = %t (ids %v), want %t", got, state.FixFindingIDs, row.wantFix)
				}
				if got := len(view.FollowUps) == 1; got != row.wantFollowUp {
					t.Errorf("follow-up recorded = %t (%d follow-ups), want %t", got, len(view.FollowUps), row.wantFollowUp)
				}
			}
		})
	}
}

func TestCompatReviewViewDowngradesUnadmittedCausality(t *testing.T) {
	fixture := newCompactReviewerCaptureFixture(t, "derived-view-admission-causality")
	if _, err := fixture.store.CaptureAdmittedReviewerResult(t.Context(), fixture.request); err != nil {
		t.Fatalf("CaptureAdmittedReviewerResult: %v", err)
	}
	record := requireCompactRoleCount(t, fixture.store, 1)
	state := record.State
	entry := state.AdmittedRoleResults[0]
	var envelope compactAdmittedReviewerResult
	if err := json.Unmarshal(entry.Value, &envelope); err != nil {
		t.Fatalf("decode admitted envelope: %v", err)
	}

	finding := Finding{
		ID:                "R3-001",
		Lens:              LensReliability,
		Location:          "internal/a.go:1",
		Severity:          "CRITICAL",
		Claim:             "candidate defect",
		ProofRefs:         []string{"internal/a.go:1"},
		EvidenceClass:     EvidenceDeterministic,
		CausalDisposition: CausalIntroduced,
	}
	result, err := CanonicalCompactLensResult(LensResult{
		Lens:     LensReliability,
		Findings: []Finding{finding},
		Evidence: []string{"internal/a.go:1 inspected"},
	})
	if err != nil {
		t.Fatalf("CanonicalCompactLensResult: %v", err)
	}
	payload := compatMustMarshal(t, compactProviderReviewerResult{
		SubjectHash: envelope.Subject.SubjectHash,
		Inspection:  fixture.request.Inspection,
		Lens:        result.Lens,
		Findings:    result.Findings,
		Evidence:    result.Evidence,
	})
	envelope.Result = payload
	envelope.Admission.ResultHash = result.ResultHash
	rawDigest := payloadSHA256(append(append([]byte(nil), payload...), '\n'))
	envelope.Admission.RawSHA256 = rawDigest
	envelope.Admission.CanonicalSHA256 = rawDigest
	envelope.Admission.CandidateCausalFindingIDs = []string{}
	entry.Value = compatMustMarshal(t, envelope)
	entry.ArtifactDigest = compactPreservedPayloadDigest(append(append([]byte(nil), entry.Value...), '\n'))
	entry.ResultHash = result.ResultHash
	state.AdmittedRoleResults = []CompactAdmittedRoleResult{entry}

	view, err := state.CompactReviewView()
	if err != nil {
		t.Fatalf("CompactReviewView: %v", err)
	}
	if got := view.Classifications["R3-001"].Causality; got != CausalUnknown {
		t.Fatalf("causality = %q, want %q for a finding admission did not record", got, CausalUnknown)
	}
	if got := view.Outcomes["R3-001"]; got != OutcomeInconclusive {
		t.Fatalf("outcome = %q, want %q", got, OutcomeInconclusive)
	}
	if len(view.FixFindingIDs) != 0 {
		t.Fatalf("fix finding ids = %v, want none", view.FixFindingIDs)
	}
}

func TestCompatStoreLoadsHistoricalCausalityWithoutRewrite(t *testing.T) {
	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "tracked.txt", "candidate\n")
	store, record, payload := compatPersistHistoricalCompletedState(t, repo, "historical-causal-scope")
	loaded, loadErr := store.Load()
	after, readErr := os.ReadFile(store.StatePath())
	if loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}
	if readErr != nil {
		t.Fatalf("re-read state file: %v", readErr)
	}
	if !bytes.Equal(after, payload) {
		t.Fatalf("loading rewrote the historical record")
	}
	if loaded.Revision != record.Revision {
		t.Fatalf("loaded revision = %q, want %q", loaded.Revision, record.Revision)
	}
}
