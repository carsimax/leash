package reviewtransaction

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestCompactRecordActiveShapeOmitsResultDispositionsAndDigestsStably(t *testing.T) {
	repo := initSnapshotRepo(t)
	record := CompactRecord{
		Schema:   compactRecordSchema,
		Revision: hash("active-compact-record"),
		State:    newCompactTestState(t, repo, "active-compact-record"),
	}
	// Should a ResultDispositions field ever come back, populate it so the
	// key check below notices it in the encoded record.
	if field := reflect.ValueOf(&record.State).Elem().FieldByName("ResultDispositions"); field.IsValid() && field.Kind() == reflect.Slice {
		field.Set(reflect.MakeSlice(field.Type(), 1, 1))
	}
	payload, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		State map[string]json.RawMessage `json:"state"`
	}
	if err := json.Unmarshal(payload, &envelope); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"lens_results", "findings", "classifications", "outcomes", "follow_ups", "result_dispositions"} {
		if _, present := envelope.State[key]; present {
			t.Errorf("active compact state encodes retired key %q", key)
		}
	}
	const want = "sha256:ca3d163bab055381827226140568f3bef7eaac187cebd76878e0b63e9e442356"
	if got := compactPreservedPayloadDigest([]byte("{}\n")); got != want {
		t.Fatalf("preserved payload digest = %q, want %q", got, want)
	}
}

func TestCompactHistoricalFailedValidatorNeedsLocalAttempt(t *testing.T) {
	state := CompactState{
		State:    StateCorrectionRequired,
		Recovery: &CompactRecoveryProvenance{ConsumedCorrectionAttempts: MaxCompactCorrectionAttempts},
	}
	if compactHistoricalFailedValidator(state) {
		t.Fatal("recovery accounting alone was treated as a historical failed validator")
	}
}

func TestCompactCapturePhaseDerivedBeforeRecordCreation(t *testing.T) {
	repo := initSnapshotRepo(t)
	state := newCompactTestState(t, repo, "capture-phase-before-record")
	if !validSHA256(state.CapturePhaseRevision) {
		t.Fatalf("capture phase revision %q is not a sha256 digest", state.CapturePhaseRevision)
	}
	cleared := state
	cleared.CapturePhaseRevision = ""
	derived, err := deriveCompactCapturePhaseRevision(cleared)
	if err != nil {
		t.Fatal(err)
	}
	if derived != state.CapturePhaseRevision {
		t.Fatalf("derived capture phase %q, want %q", derived, state.CapturePhaseRevision)
	}
	record, _, err := makeCompactRecord(state)
	if err != nil {
		t.Fatal(err)
	}
	if record.Revision == state.CapturePhaseRevision {
		t.Fatal("record revision equals the capture phase revision")
	}
}

func TestCompactCapturePhaseBindsAtomicStartWorktree(t *testing.T) {
	repo := initSnapshotRepo(t)
	state := newCompactTestState(t, repo, "capture-phase-worktree")
	state.InitialAtomicStart = &CompactAtomicStartBinding{
		LineageID:              state.LineageID,
		WorktreeIdentity:       hash("worktree-one"),
		TargetIdentity:         state.InitialSnapshot.Identity,
		Selector:               Target{Kind: state.InitialSnapshot.Kind},
		PolicyHash:             state.PolicyHash,
		Tier:                   state.RiskLevel,
		SelectedLenses:         append([]string{}, state.SelectedLenses...),
		OriginalChangedLines:   state.OriginalChangedLines,
		CorrectionBudget:       state.CorrectionBudget,
		CorrectionBudgetPolicy: state.CorrectionBudgetPolicy,
	}
	first, err := deriveCompactCapturePhaseRevision(state)
	if err != nil {
		t.Fatal(err)
	}
	state.InitialAtomicStart.WorktreeIdentity = hash("worktree-two")
	second, err := deriveCompactCapturePhaseRevision(state)
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("capture phase ignores the atomic START worktree identity")
	}
}

func TestCompactRecordBoundsRefuseOneOverTheLimit(t *testing.T) {
	entry := CompactAdmittedRoleResult{Value: json.RawMessage("{}")}
	tooMany := make([]CompactAdmittedRoleResult, compactMaxAdmittedRoleResults+1)
	for index := range tooMany {
		tooMany[index] = entry
	}
	if err := validateCompactRoleResultBounds(tooMany); err == nil {
		t.Error("role result count above the maximum was accepted")
	}
	oversized := CompactAdmittedRoleResult{Value: make(json.RawMessage, compactReviewerResultSizeLimit+1)}
	if err := validateCompactRoleResultBounds([]CompactAdmittedRoleResult{oversized}); err == nil {
		t.Error("role result value above the size limit was accepted")
	}
	repo := initSnapshotRepo(t)
	state := newCompactTestState(t, repo, "compact-non-role-bound")
	state.InvalidationReason = strings.Repeat("x", compactNonRoleStateSizeLimit)
	if err := validateCompactNonRoleStateBounds(state); err == nil {
		t.Error("non-role state above the size limit was accepted")
	}
	if err := validateCompactRecordWritePayload(make([]byte, compactRecordSizeLimit+1)); err == nil {
		t.Error("record payload above the size limit was accepted")
	}
}

func TestCompactTargetedValidatorAttemptLedgerReplaysAndRefusesFourth(t *testing.T) {
	repo, _, _, store := targetedValidationRequestFixture(t, "targeted-validator-attempt-ledger", true)
	record, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	fix, err := SnapshotBuilder{Repo: repo}.Build(t.Context(), Target{
		Kind:              TargetFixDiff,
		Projection:        record.State.InitialSnapshot.Projection,
		BaseRef:           record.State.CurrentSnapshot.CandidateTree,
		IntendedUntracked: record.State.InitialSnapshot.IntendedUntracked,
		LedgerIDs:         record.State.FixFindingIDs,
	})
	if err != nil {
		t.Fatal(err)
	}
	request, err := BuildTargetedValidationRequestFromSnapshot(t.Context(), repo, record.State, record.State.CapturePhaseRevision, fix)
	if err != nil {
		t.Fatal(err)
	}
	for _, digest := range []string{hash("a"), hash("b"), hash("c")} {
		replayed, err := store.RecordInconclusiveTargetedValidatorAttempt(t.Context(), request, digest)
		if err != nil {
			t.Fatalf("attempt %s: %v", digest, err)
		}
		if replayed {
			t.Fatalf("first record of attempt %s reported a replay", digest)
		}
	}
	restarted, err := CompactAuthoritativeStore(t.Context(), repo, record.State.LineageID)
	if err != nil {
		t.Fatal(err)
	}
	replayed, err := restarted.RecordInconclusiveTargetedValidatorAttempt(t.Context(), request, hash("c"))
	if err != nil {
		t.Fatal(err)
	}
	if !replayed {
		t.Fatal("repeated attempt after restart was not reported as a replay")
	}
	after, err := restarted.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := len(after.State.TargetedValidatorAttempts); got != 3 {
		t.Fatalf("attempt ledger holds %d entries, want 3", got)
	}
	if _, err := store.RecordInconclusiveTargetedValidatorAttempt(t.Context(), request, hash("d")); !errors.Is(err, ErrCompactTargetedValidatorAttemptsExhausted) {
		t.Fatalf("fourth attempt error = %v, want ErrCompactTargetedValidatorAttemptsExhausted", err)
	}
	final, err := restarted.Load()
	if err != nil {
		t.Fatal(err)
	}
	if final.Revision != after.Revision || len(final.State.TargetedValidatorAttempts) != 3 {
		t.Fatalf("refused attempt mutated the record: revision %q -> %q, attempts %d", after.Revision, final.Revision, len(final.State.TargetedValidatorAttempts))
	}
}

func TestCompactStateValidatesCanonicalAdmittedLensBindings(t *testing.T) {
	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "tracked.txt", "candidate\n")
	state, store := startReviewingCompactAuthority(t, repo, newCompactTestState(t, repo, "canonical-admitted-lens-bindings"))
	captureCompactLens(t, store, state, 0)
	record := requireCompactRoleCount(t, store, 1)
	if err := record.State.Validate(); err != nil {
		t.Fatalf("canonical admitted lens rejected: %v", err)
	}
	record.State.AdmittedRoleResults = append(record.State.AdmittedRoleResults, record.State.AdmittedRoleResults[0])
	if err := record.State.Validate(); err == nil {
		t.Fatal("duplicate admitted lens tuple was accepted")
	}
}

// openUnstartedTraceStore builds a fresh compact state and opens its store
// without persisting anything.
func openUnstartedTraceStore(t *testing.T, lineage string) (CompactStore, CompactState) {
	t.Helper()
	repo := initSnapshotRepo(t)
	state := newCompactTestState(t, repo, lineage)
	store, err := CompactAuthoritativeStore(t.Context(), repo, state.LineageID)
	if err != nil {
		t.Fatal(err)
	}
	return store, state
}

func TestCompactReplaceCommitsAndReportsUnwritableTrace(t *testing.T) {
	store, state := openUnstartedTraceStore(t, "compact-trace-unwritable-commits-and-reports")
	var outcome CompactTraceOutcome
	store.TracePath = t.TempDir()
	store.TraceOutcome = &outcome
	var warned []string
	original := compactTraceWarn
	t.Cleanup(func() { compactTraceWarn = original })
	compactTraceWarn = func(operation, _ string, _ error) { warned = append(warned, operation) }

	revision, err := store.Replace("", "review/start", state)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(store.StatePath()); err != nil {
		t.Fatalf("state was not committed: %v", err)
	}
	if outcome.Persisted || outcome.ErrorClass == "" {
		t.Fatalf("trace outcome = %+v, want a failed persistence with an error class", outcome)
	}
	if outcome.Revision != revision || outcome.Operation != "review/start" {
		t.Fatalf("trace outcome = %+v, want revision %q and operation review/start", outcome, revision)
	}
	if outcome.Identity() == "" {
		t.Fatal("trace outcome has no identity")
	}
	if len(warned) != 0 {
		t.Fatalf("stderr warning fired despite a projected outcome: %v", warned)
	}
}

func TestCompactReplaceWarnsWithoutTraceOutcome(t *testing.T) {
	store, state := openUnstartedTraceStore(t, "compact-trace-unwritable-warns-without-outcome")
	store.TracePath = t.TempDir()
	var warned []string
	original := compactTraceWarn
	t.Cleanup(func() { compactTraceWarn = original })
	compactTraceWarn = func(operation, path string, err error) {
		if path != store.TracePath || err == nil {
			t.Errorf("warning for path %q with error %v, want path %q and an error", path, err, store.TracePath)
		}
		warned = append(warned, operation)
	}

	if _, err := store.Replace("", "review/start", state); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(store.StatePath()); err != nil {
		t.Fatalf("state was not committed: %v", err)
	}
	if !reflect.DeepEqual(warned, []string{"review/start"}) {
		t.Fatalf("warnings = %v, want [review/start]", warned)
	}
}

func TestCompactReplaceCommitsAndReportsPersistedTrace(t *testing.T) {
	store, state := openUnstartedTraceStore(t, "compact-trace-writable-commits-and-reports")
	var outcome CompactTraceOutcome
	store.TracePath = filepath.Join(t.TempDir(), "trace.jsonl")
	store.TraceOutcome = &outcome

	revision, err := store.Replace("", "review/start", state)
	if err != nil {
		t.Fatal(err)
	}
	if !outcome.Persisted || outcome.ErrorClass != "" || outcome.Revision != revision || outcome.Operation != "review/start" {
		t.Fatalf("trace outcome = %+v, want persisted review/start at %q", outcome, revision)
	}
	trace, err := os.ReadFile(store.TracePath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(trace), `"review/start"`) {
		t.Fatalf("trace does not name the operation: %s", trace)
	}
}

func TestCompactReplaceCommitsWithoutTrace(t *testing.T) {
	store, state := openUnstartedTraceStore(t, "compact-trace-absent-commits-normally")
	if _, err := store.Replace("", "review/start", state); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(store.StatePath()); err != nil {
		t.Fatalf("state was not committed: %v", err)
	}
}

func TestCompactSuccessorPinsRequestContextAndAgentEscalation(t *testing.T) {
	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "tracked.txt", "candidate\n")
	previous := newCompactFixtureStateForTarget(t, repo, "successor-pins-request", Target{Kind: TargetCurrentChanges, IntendedUntracked: []string{}})
	previous.RiskLevel = RiskHigh
	previous.SelectedLenses = append([]string{}, supportedLenses...)
	if err := previous.FreezeRequestContext("S1 budget set --year rejects years before 2000.\n"); err != nil {
		t.Fatal(err)
	}
	if err := previous.FreezeAgentEscalation(CompactAgentEscalation{Item: 2, Reason: "token parsing changed"}); err != nil {
		t.Fatal(err)
	}
	other := "S1 a different request.\n"
	mutations := map[string]func(*CompactState){
		"request replaced": func(next *CompactState) {
			next.RequestContextHash = compactPolicyContentHash(other)
			next.FrozenRequestContext = &other
		},
		"request dropped": func(next *CompactState) {
			next.RequestContextHash = ""
			next.FrozenRequestContext = nil
		},
		"escalation replaced": func(next *CompactState) {
			next.AgentEscalation = &CompactAgentEscalation{Item: 3, Reason: "token parsing changed"}
		},
		"escalation dropped": func(next *CompactState) {
			next.AgentEscalation = nil
		},
	}
	previousRevision := "sha256:" + strings.Repeat("a", 64)
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			next := previous
			mutate(&next)
			err := validateCompactSuccessor(previousRevision, previous, next, "review/complete-review")
			if !errors.Is(err, ErrInvalidSuccessor) || !strings.Contains(err.Error(), "immutable") {
				t.Fatalf("successor error = %v, want ErrInvalidSuccessor naming immutable", err)
			}
		})
	}
}
