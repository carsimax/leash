package reviewtransaction

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// Characterization tests for unit T1 (docs/specs/go/reviewtransaction-t1.md):
// compact.go, compact_gate.go, compact_recovery_binding.go,
// compact_recovery_commit_walk.go. Only compact.go carries declarations; the
// other three files hold a bare package clause.

func contractT1SHA(digit string) string { return "sha256:" + strings.Repeat(digit, 64) }

func contractT1Err(err error) string {
	if err == nil {
		return "<nil>"
	}
	return err.Error()
}

func contractT1Same(t *testing.T, label, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s:\n got: %s\nwant: %s", label, got, want)
	}
}

func contractT1JSON(t *testing.T, value any) string {
	t.Helper()
	payload, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(payload)
}

func contractT1Domain(domain string, payload []byte) string {
	sum := sha256.Sum256(append(append([]byte(domain), 0), payload...))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func contractT1Plain(payload []byte) string {
	sum := sha256.Sum256(payload)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// contractT1Snapshot is a fully literal snapshot whose identity matches the
// current identity formula, so compact validation accepts it without Git.
func contractT1Snapshot() Snapshot {
	paths := []string{"internal/a.go"}
	snapshot := Snapshot{
		Kind: TargetCurrentChanges, BaseTree: strings.Repeat("a", 40), CandidateTree: strings.Repeat("b", 40),
		PathsDigest: digestPaths(paths), IntendedUntracked: []string{}, IntendedUntrackedProof: contractT1SHA("5"),
		Paths: paths,
	}
	snapshot.Identity = snapshotIdentityForProjection(snapshot.Kind, snapshot.Projection, snapshot.BaseTree, snapshot.CandidateTree,
		snapshot.PathsDigest, snapshot.IntendedUntrackedProof, snapshot.IntendedUntracked, snapshot.LedgerIDs)
	return snapshot
}

func contractT1Start(risk RiskLevel, lenses []string) Start {
	policy := "policy\n"
	lines := 3
	return Start{
		LineageID: "contract-t1", Mode: ModeOrdinaryBounded, Generation: 1, Snapshot: contractT1Snapshot(),
		PolicyHash: compactPolicyContentHash(policy), PolicyContent: &policy, RiskLevel: risk, SelectedLenses: lenses,
		OriginalChangedLines: &lines,
	}
}

func contractT1State(t *testing.T, risk RiskLevel, lenses []string) CompactState {
	t.Helper()
	state, err := NewCompactState(contractT1Start(risk, lenses))
	if err != nil {
		t.Fatal(err)
	}
	return state
}

// contractT1Approved drives the literal low-risk authority (no lenses)
// through the clean path: reviewing -> validating -> approved.
func contractT1Approved(t *testing.T) CompactState {
	t.Helper()
	state := contractT1State(t, RiskLow, nil)
	if err := state.CompleteReview(CompactReviewInput{}); err != nil {
		t.Fatal(err)
	}
	if err := state.CloseCleanReviewOnLastEvent(); err != nil {
		t.Fatal(err)
	}
	return state
}

func contractT1JSONKeys(t *testing.T, payload []byte) []string {
	t.Helper()
	decoder := json.NewDecoder(bytes.NewReader(payload))
	if _, err := decoder.Token(); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, token.(string))
		var skip json.RawMessage
		if err := decoder.Decode(&skip); err != nil {
			t.Fatal(err)
		}
	}
	return keys
}

func TestContractT1Constants(t *testing.T) {
	for _, tc := range []struct{ name, got, want string }{
		{"CompactStateSchema", CompactStateSchema, "lsh.review-state/v2"},
		{"NativeLowRiskVerificationDomain", NativeLowRiskVerificationDomain, "lsh.native-low-risk-verification/v1"},
		{"CompactRecoveredEvidenceSchema", CompactRecoveredEvidenceSchema, "lsh.review-recovered-evidence/v1"},
		{"StateCorrectionRequired", string(StateCorrectionRequired), "correction_required"},
		{"StateValidating", string(StateValidating), "validating"},
		{"CorrectionBudgetPolicyFloorTwo", CorrectionBudgetPolicyFloorTwo, "floor_two"},
		{"CompactRoleLens", string(CompactRoleLens), "lens"},
		{"CompactRoleRefuter", string(CompactRoleRefuter), "refuter"},
		{"CompactRoleTargetedValidator", string(CompactRoleTargetedValidator), "targeted_validator"},
		{"compactTargetedValidatorAttemptInconclusive", compactTargetedValidatorAttemptInconclusive, "inconclusive"},
		{"RecoveryScopeChanged", string(RecoveryScopeChanged), "scope_changed"},
		{"RecoveryInvalidated", string(RecoveryInvalidated), "invalidated"},
		{"RecoveryEscalated", string(RecoveryEscalated), "escalated"},
		{"CompactEscalationCauseBudgetExceeded", CompactEscalationCauseBudgetExceeded, "budget_exceeded"},
		{"CompactEscalationCauseOriginalCriteriaFailed", CompactEscalationCauseOriginalCriteriaFailed, "original_criteria_failed"},
		{"CompactEscalationCauseCorrectionRegressionFailed", CompactEscalationCauseCorrectionRegressionFailed, "correction_regression_failed"},
		{"FindingLocationExpectedPathAndLine", string(FindingLocationExpectedPathAndLine), "expected_path_and_line"},
		{"FindingLocationLineNotInteger", string(FindingLocationLineNotInteger), "line_suffix_not_integer"},
		{"FindingLocationLineNotPositive", string(FindingLocationLineNotPositive), "line_must_be_positive"},
		{"FindingLocationLineOverflowsInteger", string(FindingLocationLineOverflowsInteger), "line_overflows_integer"},
		{"FindingLocationRangeNotAscending", string(FindingLocationRangeNotAscending), "range_must_be_ascending"},
		{"FindingLocationPathNotRelative", string(FindingLocationPathNotRelative), "path_must_be_repository_relative"},
		{"FindingLocationPathNotCanonical", string(FindingLocationPathNotCanonical), "path_must_be_canonical"},
	} {
		contractT1Same(t, tc.name, tc.got, tc.want)
	}
	for _, tc := range []struct {
		name      string
		got, want int
	}{
		{"MaxCompactCorrectionAttempts", MaxCompactCorrectionAttempts, 1},
		{"historicalCompactCorrectionAttempts", historicalCompactCorrectionAttempts, 3},
		{"maxCompactTargetedValidatorAttempts", maxCompactTargetedValidatorAttempts, 3},
		{"AgentEscalationReasonMax", AgentEscalationReasonMax, 500},
		{"LensSelectionReasonMax", LensSelectionReasonMax, 500},
	} {
		if tc.got != tc.want {
			t.Errorf("%s = %d, want %d", tc.name, tc.got, tc.want)
		}
	}
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{"ErrCompactCorrectionConsumed", ErrCompactCorrectionConsumed, "ordinary compact correction already consumed"},
		{"ErrCompactTargetedValidatorAttemptsExhausted", ErrCompactTargetedValidatorAttemptsExhausted, "targeted validator exhausted its three inconclusive attempts"},
		{"ErrInvalidFindingLocation", ErrInvalidFindingLocation, "invalid reviewer finding location; correct it to repository/path:<positive-line> or repository/path:<positive-start>-<positive-end> before running lsh review capture-result again"},
		{"errCompactSnapshotIdentityMismatch", errCompactSnapshotIdentityMismatch, "compact snapshot identity does not match its metadata"},
		{"errCompactRetiredAdmittedLensView", errCompactRetiredAdmittedLensView, "post-review compact state requires every selected admitted lens result"},
		{"errCompactRetiredFixFindingView", errCompactRetiredFixFindingView, "compact fix finding IDs must match the admitted review view"},
		{"errCompactRetiredApprovedEvidence", errCompactRetiredApprovedEvidence, "approved clean compact state requires admitted review evidence"},
		{"errCompactRetiredReopenAudit", errCompactRetiredReopenAudit, "reviewer result reopen audit record is incomplete"},
		{"errCompactRetiredRecoveryDisposition", errCompactRetiredRecoveryDisposition, "compact recovery disposition is invalid"},
	} {
		contractT1Same(t, tc.name, contractT1Err(tc.err), tc.want)
	}
}

func TestContractT1ErrorTypes(t *testing.T) {
	contractT1Same(t, "frozen policy unavailable",
		(&CompactFrozenPolicyUnavailableError{LineageID: "l", PolicyHash: "p"}).Error(),
		`compact lineage "l" has policy hash "p" but no frozen policy content; start a new review authority before targeted validation`)
	contractT1Same(t, "frozen policy integrity",
		(&CompactFrozenPolicyIntegrityError{LineageID: "l", PolicyHash: "p"}).Error(),
		`compact lineage "l" frozen policy content does not match policy hash "p"`)
	contractT1Same(t, "semantic state",
		(&CompactSemanticStateError{LineageID: "l", State: StateApproved, Problem: "broken"}).Error(),
		`compact lineage "l" semantic state "approved" is invalid: broken`)
	budget := &CorrectionBudgetExceededError{Actual: 5, Remaining: 2}
	contractT1Same(t, "budget exceeded", budget.Error(), "actual correction is 5 changed lines, exceeding the remaining budget of 2")
	if !IsCorrectionBudgetExceeded(fmt.Errorf("wrap: %w", budget)) || IsCorrectionBudgetExceeded(errors.New("actual correction is 5 changed lines")) {
		t.Error("IsCorrectionBudgetExceeded does not follow errors.As")
	}
	location := &FindingLocationError{Location: "a.go:0", Reason: FindingLocationLineNotPositive}
	contractT1Same(t, "location error", location.Error(), ErrInvalidFindingLocation.Error()+": line_must_be_positive")
	if !errors.Is(location, ErrInvalidFindingLocation) || location.Unwrap() != ErrInvalidFindingLocation {
		t.Error("FindingLocationError does not unwrap to ErrInvalidFindingLocation")
	}
	semantic := &CompactSemanticStateError{LineageID: "l"}
	if got, ok := compactLineageQuarantinable(fmt.Errorf("load: %w", semantic)); !ok || got != semantic {
		t.Errorf("quarantinable wrapped semantic = %v %v", got, ok)
	}
	if got, ok := compactLineageQuarantinable(errors.New(semantic.Error())); ok || got != nil {
		t.Errorf("quarantinable plain error = %v %v", got, ok)
	}
}

func TestContractT1StateJSONLayout(t *testing.T) {
	state := contractT1State(t, RiskLow, nil)
	payload, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := contractT1JSON(t, contractT1Snapshot())
	want := `{"schema":"lsh.review-state/v2","lineage_id":"contract-t1","generation":1,"state":"reviewing",` +
		`"initial_snapshot":` + snapshot + `,"current_snapshot":` + snapshot + `,"genesis_paths":["internal/a.go"],` +
		`"policy_hash":"` + compactPolicyContentHash("policy\n") + `","frozen_policy_content":"policy\n",` +
		`"risk_level":"low","selected_lenses":[],"original_changed_lines":3,"correction_budget":2,` +
		`"correction_budget_policy":"floor_two","fix_finding_ids":[],"fix_delta_hash":"` + EmptyFixDeltaHash + `",` +
		`"capture_phase_revision":"` + state.CapturePhaseRevision + `"}`
	contractT1Same(t, "minimal state JSON", string(payload), want)

	record, _, err := makeCompactRecord(state)
	if err != nil {
		t.Fatal(err)
	}
	contractT1Same(t, "record revision pre-image", record.Revision, contractT1Domain("lsh.review-state/v2", payload))

	proposed, actual := 1, 1
	check := ValidationCheck{}
	full := state
	full.CorrectionAddedPaths = []string{"x"}
	full.RequestContextHash, full.FrozenRequestContext = contractT1SHA("6"), new(string)
	full.AgentEscalation = &CompactAgentEscalation{Item: 1, Reason: "r"}
	full.LensSelectionReason = "why"
	full.HistoricalLensResults, full.HistoricalFindings = &compactHistoricalEmptyArray{}, &compactHistoricalEmptyArray{}
	full.HistoricalClassifications, full.HistoricalOutcomes = &compactHistoricalEmptyObject{}, &compactHistoricalEmptyObject{}
	full.HistoricalFollowUps = &compactHistoricalEmptyArray{}
	full.ProposedCorrectionLines, full.ActualCorrectionLines = &proposed, &actual
	full.OriginalCriteria, full.CorrectionRegression = &check, &check
	full.EvidenceHash, full.InvalidationReason = "e", "i"
	full.InvalidationEvidence = &CompactInvalidationEvidence{}
	full.Recovery = &CompactRecoveryProvenance{}
	full.CorrectionAttempts = []CompactCorrectionAttempt{{}}
	full.CumulativeCorrectionLines = 1
	full.ResultReopens = []CompactResultReopen{{}}
	full.ReviewerContextLevel = "x"
	full.CapturePhaseEpoch = 1
	full.AdmittedRoleResults = []CompactAdmittedRoleResult{{}}
	full.TargetedValidatorAttempts = []CompactTargetedValidatorAttempt{{}}
	full.UnachievableLensAttempts = []CompactUnachievableLensAttempt{{}}
	full.ApprovedAckToken = "t"
	full.InitialAtomicStart = &CompactAtomicStartBinding{}
	full.RuntimeAgent = "claude-code"
	payload, err = json.Marshal(full)
	if err != nil {
		t.Fatal(err)
	}
	keys := strings.Join(contractT1JSONKeys(t, payload), ",")
	contractT1Same(t, "full state key order", keys,
		"schema,lineage_id,generation,state,initial_snapshot,current_snapshot,genesis_paths,correction_added_paths,policy_hash,"+
			"frozen_policy_content,request_context_hash,frozen_request_context,risk_level,selected_lenses,original_changed_lines,"+
			"correction_budget,correction_budget_policy,agent_escalation,lens_selection_reason,lens_results,findings,classifications,"+
			"outcomes,fix_finding_ids,follow_ups,proposed_correction_lines,actual_correction_lines,fix_delta_hash,original_criteria,"+
			"correction_regression,evidence_hash,invalidation_reason,invalidation_evidence,recovery,correction_attempts,"+
			"cumulative_correction_lines,result_reopens,reviewer_context_level,capture_phase_revision,capture_phase_epoch,"+
			"admitted_role_results,targeted_validator_attempts,unachievable_lens_attempts,approved_ack_token,initial_atomic_start,runtime_agent")

	for _, tc := range []struct {
		name  string
		value any
		want  string
	}{
		{"admitted role result", CompactAdmittedRoleResult{}, `{"role":"","target_identity":"","capture_phase_revision":"","artifact_digest":"","value":null}`},
		{"admitted role result full", CompactAdmittedRoleResult{Role: CompactRoleLens, Lens: "l", SelectedOrder: 1, TargetIdentity: "t", CapturePhaseRevision: "p", RequestHash: "q", ArtifactDigest: "d", ResultHash: "r", Value: json.RawMessage(`{}`)},
			`{"role":"lens","lens":"l","selected_order":1,"target_identity":"t","capture_phase_revision":"p","request_hash":"q","artifact_digest":"d","result_hash":"r","value":{}}`},
		{"targeted validator attempt", CompactTargetedValidatorAttempt{}, `{"capture_phase_revision":"","target_identity":"","request_hash":"","attempt_digest":"","outcome":""}`},
		{"unachievable attempt", CompactUnachievableLensAttempt{}, `{"capture_phase_revision":"","target_identity":"","lens":"","selected_order":0,"subject_hash":"","reason":""}`},
		{"unachievable attempt detail", CompactUnachievableLensAttempt{Detail: "d"}, `{"capture_phase_revision":"","target_identity":"","lens":"","selected_order":0,"subject_hash":"","reason":"","detail":"d"}`},
		{"atomic start binding", CompactAtomicStartBinding{},
			`{"lineage_id":"","worktree_identity":"","target_identity":"","selector":` + contractT1JSON(t, Target{}) + `,"policy_hash":"","tier":"","selected_lenses":null,"original_changed_lines":0,"correction_budget":0,"correction_budget_policy":""}`},
		{"agent escalation", CompactAgentEscalation{Item: 2, Reason: "r"}, `{"item":2,"reason":"r"}`},
		{"result reopen", CompactResultReopen{},
			`{"previous_revision":"","target_identity":"","removed":null,"reason":"","actor":"","reopened_at":"0001-01-01T00:00:00Z","maintainer_authorization":""}`},
		{"correction attempt", CompactCorrectionAttempt{},
			`{"snapshot":` + contractT1JSON(t, Snapshot{}) + `,"proposed_lines":0,"actual_lines":0,"fix_delta_hash":"","original_criteria":` + contractT1JSON(t, ValidationCheck{}) + `,"correction_regression":` + contractT1JSON(t, ValidationCheck{}) + `}`},
		{"invalidation evidence", CompactInvalidationEvidence{}, `{"gate":"","reason":"","context":` + contractT1JSON(t, GateContext{}) + `}`},
		{"recovery provenance", CompactRecoveryProvenance{},
			`{"predecessor_lineage_id":"","predecessor_revision":"","disposition":"","reason":"","actor":"","recovered_at":"0001-01-01T00:00:00Z"}`},
		{"recovered evidence", CompactRecoveredEvidence{},
			`{"schema":"","relation":"","path_relation":"","predecessor_target_identity":"","native_correction_lines":0,"admitted_role_references":null}`},
		{"recovered evidence reference", CompactRecoveredEvidenceReference{},
			`{"role":"","target_identity":"","capture_phase_revision":"","artifact_digest":""}`},
	} {
		contractT1Same(t, tc.name, contractT1JSON(t, tc.value), tc.want)
	}
}

func TestContractT1HistoricalProjections(t *testing.T) {
	contractT1Same(t, "zero array", contractT1JSON(t, compactHistoricalEmptyArray{}), `[]`)
	contractT1Same(t, "zero object", contractT1JSON(t, compactHistoricalEmptyObject{}), `{}`)
	var array compactHistoricalEmptyArray
	if err := array.UnmarshalJSON([]byte("[ ]")); err != nil {
		t.Fatal(err)
	}
	raw, _ := array.MarshalJSON()
	contractT1Same(t, "array keeps raw bytes", string(raw), "[ ]")
	var object compactHistoricalEmptyObject
	if err := object.UnmarshalJSON([]byte("{\n}")); err != nil {
		t.Fatal(err)
	}
	raw, _ = object.MarshalJSON()
	contractT1Same(t, "object keeps raw bytes", string(raw), "{\n}")
	for _, payload := range []string{`[1]`, `{}`, `"x"`} {
		contractT1Same(t, "array refuses "+payload, contractT1Err(new(compactHistoricalEmptyArray).UnmarshalJSON([]byte(payload))), `json: unknown field "lens_results"`)
	}
	for _, payload := range []string{`{"a":1}`, `[]`} {
		contractT1Same(t, "object refuses "+payload, contractT1Err(new(compactHistoricalEmptyObject).UnmarshalJSON([]byte(payload))), `json: unknown field "classifications"`)
	}
	// Oddity: a direct null passes both checks (it decodes to an empty
	// value) and is kept as raw "null"; inside CompactState a null leaves the
	// pointer nil before UnmarshalJSON runs.
	var nullArray compactHistoricalEmptyArray
	if err := nullArray.UnmarshalJSON([]byte("null")); err != nil {
		t.Fatal(err)
	}
	raw, _ = nullArray.MarshalJSON()
	contractT1Same(t, "array null", string(raw), "null")
	var nullObject compactHistoricalEmptyObject
	if err := nullObject.UnmarshalJSON([]byte("null")); err != nil {
		t.Fatal(err)
	}
	raw, _ = nullObject.MarshalJSON()
	contractT1Same(t, "object null", string(raw), "null")
	var nulled CompactState
	if err := json.Unmarshal([]byte(`{"lens_results":null}`), &nulled); err != nil || nulled.HistoricalLensResults != nil {
		t.Errorf("null projection in state = %v %#v", err, nulled.HistoricalLensResults)
	}
	// Every retired array field reports the lens_results text, every retired
	// object field the classifications text.
	for _, field := range []string{"lens_results", "findings", "follow_ups"} {
		var state CompactState
		err := json.Unmarshal([]byte(`{"`+field+`":[{}]}`), &state)
		if err == nil || !strings.Contains(err.Error(), `json: unknown field "lens_results"`) {
			t.Errorf("non-empty %s = %v", field, err)
		}
	}
	for _, field := range []string{"classifications", "outcomes"} {
		var state CompactState
		err := json.Unmarshal([]byte(`{"`+field+`":{"a":1}}`), &state)
		if err == nil || !strings.Contains(err.Error(), `json: unknown field "classifications"`) {
			t.Errorf("non-empty %s = %v", field, err)
		}
	}
	var state CompactState
	if err := json.Unmarshal([]byte(`{"lens_results":[],"outcomes":{}}`), &state); err != nil ||
		state.HistoricalLensResults == nil || state.HistoricalOutcomes == nil || state.HistoricalFindings != nil {
		t.Fatalf("empty projections = %v %#v", err, state)
	}
	contractT1Same(t, "empty projections round trip", contractT1JSON(t, struct {
		A *compactHistoricalEmptyArray  `json:"a"`
		O *compactHistoricalEmptyObject `json:"o"`
	}{state.HistoricalLensResults, state.HistoricalOutcomes}), `{"a":[],"o":{}}`)
}

func TestContractT1CapturePhasePreimage(t *testing.T) {
	state := contractT1State(t, RiskMedium, []string{LensReliability})
	snapshot := state.InitialSnapshot
	preimage := `{"schema":"lsh.review-state/v2","lineage_id":"contract-t1","generation":1,"target_identity":"` + snapshot.Identity +
		`","base_tree":"` + snapshot.BaseTree + `","candidate_tree":"` + snapshot.CandidateTree + `","paths_digest":"` + snapshot.PathsDigest +
		`","policy_hash":"` + state.PolicyHash + `","risk_level":"medium","selected_lenses":["review-reliability"],"genesis_paths":["internal/a.go"],` +
		`"correction_budget":2,"correction_budget_policy":"floor_two","phase_state":"reviewing","phase_epoch":0,"current_target":"` + snapshot.Identity +
		`","fix_finding_ids":null,"admitted_digests":[]}`
	contractT1Same(t, "P0", state.CapturePhaseRevision, contractT1Domain("lsh.review-capture-phase/v1", []byte(preimage)))

	// Empty copied lists marshal as null in the pre-image (append to nil).
	low := contractT1State(t, RiskLow, nil)
	low.GenesisPaths, low.InitialSnapshot.Paths, low.CurrentSnapshot.Paths = []string{}, []string{}, []string{}
	lowPreimage := `{"schema":"lsh.review-state/v2","lineage_id":"contract-t1","generation":1,"target_identity":"` + snapshot.Identity +
		`","base_tree":"` + snapshot.BaseTree + `","candidate_tree":"` + snapshot.CandidateTree + `","paths_digest":"` + snapshot.PathsDigest +
		`","policy_hash":"` + state.PolicyHash + `","risk_level":"low","selected_lenses":null,"genesis_paths":null,` +
		`"correction_budget":2,"correction_budget_policy":"floor_two","phase_state":"reviewing","phase_epoch":0,"current_target":"` + snapshot.Identity +
		`","fix_finding_ids":null,"admitted_digests":[]}`
	lowPhase, err := deriveCompactCapturePhaseRevision(low)
	if err != nil {
		t.Fatal(err)
	}
	contractT1Same(t, "P0 with empty lists", lowPhase, contractT1Domain("lsh.review-capture-phase/v1", []byte(lowPreimage)))

	// Optional members appear only when set, in declaration order.
	proposed := 1
	withAll := state
	withAll.RequestContextHash = contractT1SHA("6")
	withAll.InitialAtomicStart = &CompactAtomicStartBinding{WorktreeIdentity: contractT1SHA("7")}
	withAll.ProposedCorrectionLines = &proposed
	withAll.AgentEscalation = &CompactAgentEscalation{Item: 3, Reason: "r"}
	withAll.LensSelectionReason = "why"
	withAll.CapturePhaseEpoch = 2
	preimage = `{"schema":"lsh.review-state/v2","lineage_id":"contract-t1","generation":1,"target_identity":"` + snapshot.Identity +
		`","base_tree":"` + snapshot.BaseTree + `","candidate_tree":"` + snapshot.CandidateTree + `","paths_digest":"` + snapshot.PathsDigest +
		`","policy_hash":"` + state.PolicyHash + `","request_context_hash":"` + contractT1SHA("6") + `","risk_level":"medium","selected_lenses":["review-reliability"],"genesis_paths":["internal/a.go"],` +
		`"correction_budget":2,"correction_budget_policy":"floor_two","worktree_identity":"` + contractT1SHA("7") + `","phase_state":"reviewing","phase_epoch":2,"current_target":"` + snapshot.Identity +
		`","fix_finding_ids":null,"proposed_correction_lines":1,"admitted_digests":[],"agent_escalation":{"item":3,"reason":"r"},"lens_selection_reason":"why"}`
	phase, err := deriveCompactCapturePhaseRevision(withAll)
	if err != nil {
		t.Fatal(err)
	}
	contractT1Same(t, "P with optional members", phase, contractT1Domain("lsh.review-capture-phase/v1", []byte(preimage)))

	// Admitted digests: always empty while reviewing; otherwise role:digest
	// for every value that can satisfy active capture, in record order.
	admitted := []CompactAdmittedRoleResult{
		{Role: CompactRoleLens, ArtifactDigest: contractT1SHA("8")},
		{Role: CompactRoleRefuter, ArtifactDigest: contractT1SHA("9")},
	}
	reviewing := state
	reviewing.AdmittedRoleResults = admitted
	if got := compactCapturePhaseAdmittedDigests(reviewing); got == nil || len(got) != 0 {
		t.Errorf("reviewing admitted digests = %#v", got)
	}
	validating := reviewing
	validating.State = StateValidating
	contractT1Same(t, "validating admitted digests", strings.Join(compactCapturePhaseAdmittedDigests(validating), ","),
		"lens:"+contractT1SHA("8")+",refuter:"+contractT1SHA("9"))

	// advanceCapturePhase increments the epoch and re-derives from the whole
	// current state; the record revision is not an input.
	advanced := state
	if err := advanced.advanceCapturePhase(); err != nil {
		t.Fatal(err)
	}
	expected := state
	expected.CapturePhaseEpoch = 1
	want, _ := deriveCompactCapturePhaseRevision(expected)
	if advanced.CapturePhaseEpoch != 1 || advanced.CapturePhaseRevision != want || want == state.CapturePhaseRevision {
		t.Errorf("advance = %d %s", advanced.CapturePhaseEpoch, advanced.CapturePhaseRevision)
	}
	// Known lens phases: one per epoch 0..CapturePhaseEpoch, recomputed as a
	// pristine reviewing phase.
	corrected := advanced
	corrected.State = StateCorrectionRequired
	corrected.FixFindingIDs = []string{"F"}
	if !compactAdmittedLensCapturePhaseIsKnown(corrected, state.CapturePhaseRevision) ||
		!compactAdmittedLensCapturePhaseIsKnown(corrected, advanced.CapturePhaseRevision) ||
		compactAdmittedLensCapturePhaseIsKnown(state, advanced.CapturePhaseRevision) ||
		compactAdmittedLensCapturePhaseIsKnown(corrected, contractT1SHA("1")) {
		t.Error("known lens capture phases do not follow epochs 0..CapturePhaseEpoch")
	}
}

func TestContractT1PlainDigests(t *testing.T) {
	const empty = "sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	contractT1Same(t, "preserved payload empty", compactPreservedPayloadDigest(nil), empty)
	contractT1Same(t, "policy content empty", compactPolicyContentHash(""), empty)
	contractT1Same(t, "preserved payload", compactPreservedPayloadDigest([]byte("{}\n")), contractT1Plain([]byte("{}\n")))
	contractT1Same(t, "policy content", compactPolicyContentHash("policy\n"), contractT1Plain([]byte("policy\n")))
	view, err := contractT1State(t, RiskLow, nil).CompactReviewView()
	if err != nil {
		t.Fatal(err)
	}
	contractT1Same(t, "review evidence hash", compactReviewEvidenceHash(view), contractT1Domain("lsh.review-recovered-evidence/v1/review",
		[]byte(`{"lens_results":[],"findings":[],"classifications":{},"outcomes":{},"fix_finding_ids":[],"follow_ups":[]}`)))
}

func TestContractT1NewCompactStateRefusals(t *testing.T) {
	bad := func(mutate func(*Start)) Start {
		start := contractT1Start(RiskLow, nil)
		mutate(&start)
		return start
	}
	other := "other"
	for _, tc := range []struct {
		name  string
		start Start
		want  string
	}{
		{"mode", bad(func(s *Start) { s.Mode = "native"; s.OriginalChangedLines = nil }), "compact reviews require ordinary_bounded mode"},
		{"lines", bad(func(s *Start) { s.OriginalChangedLines = nil; s.LineageID = "" }), "compact reviews require repository-derived original changed lines"},
		{"lineage", bad(func(s *Start) { s.LineageID = "Bad"; s.Generation = 0 }), "lineage_id must be a canonical lowercase kebab-case identifier of at most 128 bytes"},
		{"generation", bad(func(s *Start) { s.Generation = 0; s.PolicyHash = "x" }), "generation must be positive"},
		{"snapshot", bad(func(s *Start) { s.Snapshot.Paths = nil; s.PolicyHash = "x" }), "snapshot path lists must be explicit arrays"},
		{"policy hash", bad(func(s *Start) { s.PolicyHash = strings.ToUpper(s.PolicyHash) }), "policy_hash must be a lowercase SHA-256 identity"},
		{"policy content", bad(func(s *Start) { s.PolicyContent = &other }), "frozen policy content does not match policy_hash"},
		{"lenses", bad(func(s *Start) { s.SelectedLenses = []string{LensRisk} }), "ordinary_bounded low risk requires exactly 0 selected lenses"},
		{"reason blank", bad(func(s *Start) { s.LensSelectionReason = " " }), "compact lens selection requires a non-empty bounded reason"},
		{"reason on low", bad(func(s *Start) { s.LensSelectionReason = "why" }), `an agent lens selection needs a medium or high risk review, not "low"`},
		{"negative lines", bad(func(s *Start) { lines := -1; s.OriginalChangedLines = &lines }), "original changed lines cannot be negative"},
	} {
		_, err := NewCompactState(tc.start)
		contractT1Same(t, tc.name, contractT1Err(err), tc.want)
	}

	// An agent reason replaces the tier-count rule: a medium state may carry
	// two lenses when a reason is given.
	start := contractT1Start(RiskMedium, []string{LensRisk, LensReliability})
	start.LensSelectionReason = "why"
	state, err := NewCompactState(start)
	if err != nil || state.LensSelectionReason != "why" || strings.Join(state.SelectedLenses, ",") != LensRisk+","+LensReliability {
		t.Fatalf("agent selection = %v %#v", err, state.SelectedLenses)
	}

	start = contractT1Start(RiskLow, nil)
	start.PolicyContent = nil
	start.RuntimeAgent = "claude-code"
	state, err = NewCompactState(start)
	if err != nil {
		t.Fatal(err)
	}
	if state.FrozenPolicyContent != nil || state.RuntimeAgent != "claude-code" || state.State != StateReviewing ||
		state.CorrectionBudget != 2 || state.CorrectionBudgetPolicy != CorrectionBudgetPolicyFloorTwo ||
		state.AdmittedRoleResults == nil || len(state.AdmittedRoleResults) != 0 || state.FixFindingIDs == nil ||
		state.FixDeltaHash != EmptyFixDeltaHash || state.CapturePhaseEpoch != 0 || state.InitialAtomicStart != nil ||
		state.SelectedLenses == nil || !snapshotsEqual(state.CurrentSnapshot, state.InitialSnapshot) {
		t.Fatalf("new state = %#v", state)
	}
	start.Snapshot.Paths[0] = "internal/a.go"
	if &state.GenesisPaths[0] == &start.Snapshot.Paths[0] {
		t.Error("genesis paths alias the start snapshot")
	}
}

func TestContractT1ExpectedBudget(t *testing.T) {
	for _, tc := range []struct {
		lines  int
		policy string
		want   string
	}{
		{0, CorrectionBudgetPolicyFloorTwo, "0"},
		{1, CorrectionBudgetPolicyFloorTwo, "2"},
		{3, CorrectionBudgetPolicyFloorTwo, "2"},
		{7, CorrectionBudgetPolicyFloorTwo, "4"},
		{1, "", "1"},
		{3, "", "2"},
		{-1, "", "original changed lines cannot be negative"},
		{1, "floor_three", "compact correction budget policy is unrecognized"},
	} {
		budget, err := CompactExpectedBudget(tc.lines, tc.policy)
		got := fmt.Sprint(budget)
		if err != nil {
			got = err.Error()
		}
		contractT1Same(t, fmt.Sprintf("budget %d %q", tc.lines, tc.policy), got, tc.want)
	}
}

func TestContractT1EscalationAndSelectionReason(t *testing.T) {
	const escalationText = "compact agent escalation requires an item from 1 to 6 and a non-empty bounded reason"
	for _, tc := range []struct {
		escalation CompactAgentEscalation
		want       string
	}{
		{CompactAgentEscalation{Item: 1, Reason: "r"}, "<nil>"},
		{CompactAgentEscalation{Item: 6, Reason: strings.Repeat("x", 500)}, "<nil>"},
		{CompactAgentEscalation{Item: 0, Reason: "r"}, escalationText},
		{CompactAgentEscalation{Item: 7, Reason: "r"}, escalationText},
		{CompactAgentEscalation{Item: 1, Reason: " \t"}, escalationText},
		{CompactAgentEscalation{Item: 1, Reason: strings.Repeat("x", 501)}, escalationText},
	} {
		contractT1Same(t, fmt.Sprintf("escalation %d/%d", tc.escalation.Item, len(tc.escalation.Reason)), contractT1Err(tc.escalation.Validate()), tc.want)
	}
	const reasonText = "compact lens selection requires a non-empty bounded reason"
	contractT1Same(t, "reason 500", contractT1Err(ValidateLensSelectionReason(strings.Repeat("x", 500))), "<nil>")
	contractT1Same(t, "reason 501", contractT1Err(ValidateLensSelectionReason(strings.Repeat("x", 501))), reasonText)
	contractT1Same(t, "reason blank", contractT1Err(ValidateLensSelectionReason("\n")), reasonText)
	if !equalCompactAgentEscalation(nil, nil) || equalCompactAgentEscalation(&CompactAgentEscalation{}, nil) ||
		!equalCompactAgentEscalation(&CompactAgentEscalation{Item: 1, Reason: "r"}, &CompactAgentEscalation{Item: 1, Reason: "r"}) {
		t.Error("equalCompactAgentEscalation is not nil-aware value equality")
	}
}

func contractT1Binding(state CompactState) CompactAtomicStartBinding {
	return CompactAtomicStartBinding{
		LineageID: state.LineageID, WorktreeIdentity: contractT1SHA("7"), TargetIdentity: state.InitialSnapshot.Identity,
		Selector:   Target{Kind: state.InitialSnapshot.Kind, IntendedUntracked: []string{}, LedgerIDs: []string{}},
		PolicyHash: state.PolicyHash, Tier: state.RiskLevel, SelectedLenses: append([]string(nil), state.SelectedLenses...),
		OriginalChangedLines: state.OriginalChangedLines, CorrectionBudget: state.CorrectionBudget,
		CorrectionBudgetPolicy: state.CorrectionBudgetPolicy,
	}
}

func TestContractT1AtomicStartBinding(t *testing.T) {
	state := contractT1State(t, RiskMedium, []string{LensReliability})
	valid := contractT1Binding(state)
	if err := valid.Validate(); err != nil {
		t.Fatal(err)
	}
	other := "x"
	for _, tc := range []struct {
		name   string
		mutate func(*CompactAtomicStartBinding)
		want   string
	}{
		{"lineage", func(b *CompactAtomicStartBinding) { b.LineageID = ""; b.WorktreeIdentity = "" }, "lineage_id must be a canonical lowercase kebab-case identifier of at most 128 bytes"},
		{"worktree", func(b *CompactAtomicStartBinding) { b.WorktreeIdentity = ""; b.TargetIdentity = "" }, "compact atomic START requires a canonical worktree identity"},
		{"target", func(b *CompactAtomicStartBinding) { b.TargetIdentity = ""; b.PolicyHash = "" }, "compact atomic START requires a canonical target identity"},
		{"policy", func(b *CompactAtomicStartBinding) { b.PolicyHash = "" }, "compact atomic START requires a canonical policy hash"},
		{"request", func(b *CompactAtomicStartBinding) { b.RequestContextHash = other }, "compact atomic START request context hash must be canonical"},
		{"escalation", func(b *CompactAtomicStartBinding) { b.AgentEscalation = &CompactAgentEscalation{} }, "compact agent escalation requires an item from 1 to 6 and a non-empty bounded reason"},
		{"selection reason", func(b *CompactAtomicStartBinding) { b.LensSelectionReason = " " }, "compact lens selection requires a non-empty bounded reason"},
		{"selector kind", func(b *CompactAtomicStartBinding) { b.Selector.Kind = "other" }, `unsupported compact atomic START target kind "other"`},
		{"selector projection", func(b *CompactAtomicStartBinding) { b.Selector.Projection = ProjectionWorkspace }, "compact atomic START selector must be canonical"},
		{"selector nil lists", func(b *CompactAtomicStartBinding) { b.Selector.IntendedUntracked = nil }, "<nil>"},
		{"selector padded ref", func(b *CompactAtomicStartBinding) { b.Selector.BaseRef = " main" }, "compact atomic START selector values must be canonical"},
		{"tier", func(b *CompactAtomicStartBinding) { b.Tier = "" }, "compact atomic START tier must be a native risk classification"},
		{"lenses", func(b *CompactAtomicStartBinding) { b.SelectedLenses = []string{LensReliability, LensReliability} }, "compact atomic START selected lenses must be canonical and unique"},
		{"negative", func(b *CompactAtomicStartBinding) { b.CorrectionBudget = -1 }, "compact atomic START changed lines and correction budget cannot be negative"},
		{"budget policy", func(b *CompactAtomicStartBinding) { b.CorrectionBudgetPolicy = "x" }, "compact atomic START correction budget policy is unsupported"},
	} {
		binding := cloneCompactAtomicStartBinding(valid)
		tc.mutate(&binding)
		contractT1Same(t, tc.name, contractT1Err(binding.Validate()), tc.want)
	}

	// Mismatch field names, in check order.
	for _, tc := range []struct {
		mutate func(*CompactAtomicStartBinding)
		want   string
	}{
		{func(b *CompactAtomicStartBinding) {}, ""},
		{func(b *CompactAtomicStartBinding) { b.LineageID = "x"; b.WorktreeIdentity = "y" }, "lineage_id"},
		{func(b *CompactAtomicStartBinding) { b.WorktreeIdentity = "y"; b.TargetIdentity = "z" }, "worktree_identity"},
		{func(b *CompactAtomicStartBinding) { b.TargetIdentity = "z"; b.Tier = "" }, "target_identity"},
		{func(b *CompactAtomicStartBinding) { b.Selector.BaseRef = "main" }, "selector"},
		{func(b *CompactAtomicStartBinding) { b.PolicyHash = "p" }, "policy_hash"},
		{func(b *CompactAtomicStartBinding) { b.RequestContextHash = "q" }, "request_context_hash"},
		{func(b *CompactAtomicStartBinding) { b.AgentEscalation = &CompactAgentEscalation{} }, "agent_escalation"},
		{func(b *CompactAtomicStartBinding) { b.LensSelectionReason = "r" }, "lens_selection_reason"},
		{func(b *CompactAtomicStartBinding) { b.Tier = RiskHigh }, "tier"},
		{func(b *CompactAtomicStartBinding) { b.SelectedLenses = nil }, "selected_lenses"},
		{func(b *CompactAtomicStartBinding) { b.OriginalChangedLines = 9 }, "original_changed_lines"},
		{func(b *CompactAtomicStartBinding) { b.CorrectionBudget = 9 }, "correction_budget"},
		{func(b *CompactAtomicStartBinding) { b.CorrectionBudgetPolicy = "" }, "correction_budget_policy"},
	} {
		requested := cloneCompactAtomicStartBinding(valid)
		tc.mutate(&requested)
		contractT1Same(t, "mismatch "+tc.want, compactAtomicStartMismatch(valid, requested), tc.want)
	}
	// The state comparison never reads the worktree identity and compares the
	// selector only by kind, projection, intended paths and ledger IDs.
	binding := cloneCompactAtomicStartBinding(valid)
	binding.WorktreeIdentity, binding.Selector.BaseRef, binding.Selector.Revision = contractT1SHA("8"), "main", "HEAD"
	contractT1Same(t, "state mismatch ignores worktree and refs", binding.mismatchState(state), "")
	binding.Selector.LedgerIDs = []string{"F"}
	contractT1Same(t, "state mismatch selector", binding.mismatchState(state), "selector")

	clone := cloneCompactAtomicStartBinding(valid)
	if !equalCompactAtomicStartBinding(nil, nil) || equalCompactAtomicStartBinding(&valid, nil) ||
		equalCompactAtomicStartBinding(&valid, &binding) || !equalCompactAtomicStartBinding(&valid, &clone) {
		t.Error("equalCompactAtomicStartBinding is not nil-aware mismatch equality")
	}
	clone.SelectedLenses[0] = "x"
	if valid.SelectedLenses[0] == "x" {
		t.Error("clone shares the selected lenses")
	}

	// A stored binding is checked by Validate: structural errors are wrapped,
	// a disagreement names the first mismatching field.
	bound := state
	bound.InitialAtomicStart = &valid
	if err := bound.Validate(); err != nil {
		t.Fatal(err)
	}
	broken := cloneCompactAtomicStartBinding(valid)
	broken.WorktreeIdentity = ""
	bound.InitialAtomicStart = &broken
	contractT1Same(t, "stored binding invalid", contractT1Err(bound.Validate()), "compact initial atomic START binding: compact atomic START requires a canonical worktree identity")
	broken = cloneCompactAtomicStartBinding(valid)
	broken.OriginalChangedLines = 9
	bound.InitialAtomicStart = &broken
	contractT1Same(t, "stored binding mismatch", contractT1Err(bound.Validate()), "compact initial atomic START binding does not match state at original_changed_lines")
}

func TestContractT1ValidateRefusals(t *testing.T) {
	base := contractT1State(t, RiskMedium, []string{LensReliability})
	recovery := func() *CompactRecoveryProvenance {
		return &CompactRecoveryProvenance{
			PredecessorLineageID: "contract-t1-old", PredecessorRevision: contractT1SHA("1"), Disposition: RecoveryScopeChanged,
			Reason: "r", Actor: "a", RecoveredAt: time.Unix(1, 0).UTC(),
		}
	}
	other := "other"
	upper := strings.ToUpper(contractT1SHA("a"))
	for _, tc := range []struct {
		name   string
		mutate func(*CompactState)
		want   string
	}{
		{"valid", func(s *CompactState) {}, "<nil>"},
		{"schema", func(s *CompactState) { s.Schema = "lsh.review-state/v1"; s.LineageID = "" }, "unsupported compact review state schema"},
		{"lineage", func(s *CompactState) { s.LineageID = ""; s.Generation = 0 }, "lineage_id must be a canonical lowercase kebab-case identifier of at most 128 bytes"},
		{"generation", func(s *CompactState) { s.Generation = 0 }, "compact review state requires a positive generation"},
		{"recovery self", func(s *CompactState) { s.Recovery = recovery(); s.Recovery.PredecessorLineageID = s.LineageID }, "compact recovery provenance is incomplete or invalid"},
		{"recovery blank actor", func(s *CompactState) { s.Recovery = recovery(); s.Recovery.Actor = " " }, "compact recovery provenance is incomplete or invalid"},
		{"recovery zero time", func(s *CompactState) { s.Recovery = recovery(); s.Recovery.RecoveredAt = time.Time{} }, "compact recovery provenance is incomplete or invalid"},
		{"recovery escalated", func(s *CompactState) { s.Recovery = recovery(); s.Recovery.Disposition = RecoveryEscalated }, "escalated recovery requires maintainer authorization"},
		{"recovery retired", func(s *CompactState) { s.Recovery = recovery(); s.Recovery.Disposition = "final_verification_retry" }, "compact recovery disposition is invalid"},
		{"recovery evidence", func(s *CompactState) { s.Recovery = recovery(); s.Recovery.Evidence = &CompactRecoveredEvidence{} }, "only escalated recovery may carry predecessor evidence"},
		{"recovery accounting", func(s *CompactState) { s.Recovery = recovery(); s.Recovery.ConsumedCorrectionLines = 1 }, "compact recovery correction accounting is invalid"},
		{"recovery accounting attempts", func(s *CompactState) { s.Recovery = recovery(); s.Recovery.ConsumedCorrectionAttempts = 2 }, "compact recovery correction accounting is invalid"},
		{"recovery accounting invalidated", func(s *CompactState) {
			s.Recovery = recovery()
			s.Recovery.Disposition, s.Recovery.ConsumedCorrectionAttempts = RecoveryInvalidated, 1
		}, "only scope-changed recovery may preserve consumed correction accounting"},
		{"reopen audit", func(s *CompactState) { s.ResultReopens = []CompactResultReopen{{}} }, "reviewer result reopen audit record is incomplete"},
		{"evidence outside invalidated", func(s *CompactState) { s.InvalidationEvidence = &CompactInvalidationEvidence{} }, "only an invalidated compact state may contain invalidation evidence"},
		{"initial snapshot", func(s *CompactState) { s.InitialSnapshot.Paths = nil }, "initial snapshot: snapshot path lists must be explicit arrays"},
		{"current snapshot", func(s *CompactState) { s.CurrentSnapshot.Kind = "" }, "current snapshot: snapshot requires kind, base_tree, and candidate_tree"},
		{"initial metadata", func(s *CompactState) { s.InitialSnapshot.PathsDigest = contractT1SHA("1") }, "initial snapshot: compact snapshot paths and digest are inconsistent"},
		{"current identity", func(s *CompactState) { s.CurrentSnapshot.Identity = contractT1SHA("1") }, "current snapshot: compact snapshot identity does not match its metadata"},
		{"intended not canonical", func(s *CompactState) {
			s.InitialSnapshot.IntendedUntracked = []string{"b", "a"}
		}, "initial snapshot: compact snapshot intended-untracked paths are not canonical"},
		{"genesis", func(s *CompactState) { s.GenesisPaths = []string{"internal/b.go"} }, "compact genesis paths must exactly match the canonical initial scope"},
		{"policy hash", func(s *CompactState) { s.PolicyHash = upper; s.FrozenPolicyContent = nil }, "compact policy and fix delta hashes must be lowercase SHA-256 identities"},
		{"frozen policy", func(s *CompactState) { s.FrozenPolicyContent = &other }, "compact frozen policy content does not match policy_hash"},
		{"request without content", func(s *CompactState) { s.RequestContextHash = contractT1SHA("1") }, "compact frozen request context does not match request_context_hash"},
		{"request content without hash", func(s *CompactState) { s.FrozenRequestContext = &other }, "compact frozen request context does not match request_context_hash"},
		{"selection reason", func(s *CompactState) { s.LensSelectionReason = strings.Repeat("x", 501) }, "compact lens selection requires a non-empty bounded reason"},
		{"escalation below high", func(s *CompactState) { s.AgentEscalation = &CompactAgentEscalation{Item: 1, Reason: "r"} }, "compact agent escalation requires a high-risk authority"},
		{"lenses", func(s *CompactState) { s.SelectedLenses = []string{LensRisk, LensReliability} }, "compact selected lenses are invalid"},
		{"budget", func(s *CompactState) { s.CorrectionBudget = 1 }, "compact correction budget does not match original changed lines"},
		{"budget policy", func(s *CompactState) { s.CorrectionBudgetPolicy = "x" }, "compact correction budget policy is unrecognized"},
		{"historical budget", func(s *CompactState) { s.OriginalChangedLines, s.CorrectionBudgetPolicy = 1, "" }, "compact correction budget does not match original changed lines"},
		{"floor two budget", func(s *CompactState) { s.OriginalChangedLines = 1 }, "<nil>"},
		{"phase", func(s *CompactState) { s.CapturePhaseRevision = upper }, "compact capture phase revision is invalid"},
		{"empty phase", func(s *CompactState) { s.CapturePhaseRevision = "" }, "<nil>"},
		{"epoch", func(s *CompactState) { s.CapturePhaseEpoch = -1 }, "compact capture phase epoch is invalid"},
		{"admitted role", func(s *CompactState) { s.AdmittedRoleResults = []CompactAdmittedRoleResult{{Role: "x"}} }, "compact admitted role result has an unsupported role"},
		{"admitted order", func(s *CompactState) {
			s.AdmittedRoleResults = []CompactAdmittedRoleResult{{Role: CompactRoleRefuter}, {Role: CompactRoleLens}}
		}, "compact admitted role result has an invalid authority binding"},
		{"validator attempts", func(s *CompactState) {
			s.TargetedValidatorAttempts = []CompactTargetedValidatorAttempt{{}}
		}, "compact targeted validator attempts require an open correction phase"},
		{"validator attempt count", func(s *CompactState) {
			s.TargetedValidatorAttempts = make([]CompactTargetedValidatorAttempt, 4)
		}, "compact targeted validator has more than three attempts"},
		{"unachievable count", func(s *CompactState) {
			s.UnachievableLensAttempts = make([]CompactUnachievableLensAttempt, 2)
		}, "compact unachievable lens attempts exceed the selected lens count"},
		{"unachievable binding", func(s *CompactState) {
			s.UnachievableLensAttempts = []CompactUnachievableLensAttempt{{}}
		}, "compact unachievable lens attempt is not bound to the current reviewing phase"},
		{"fix finding nil", func(s *CompactState) { s.FixFindingIDs = nil }, "compact fix finding IDs must be explicit"},
		{"fix finding canonical", func(s *CompactState) { s.FixFindingIDs = []string{"b", "a"} }, "compact fix finding IDs must be canonical"},
		{"reviewing post-review", func(s *CompactState) { s.FixFindingIDs = []string{"F"} }, "reviewing compact state contains post-review data"},
		{"reviewing evidence hash", func(s *CompactState) { s.EvidenceHash = contractT1SHA("1") }, "reviewing compact state contains post-review data"},
		{"reviewing reason", func(s *CompactState) { s.InvalidationReason = "r" }, "reviewing compact state cannot contain an invalidation reason"},
		{"unknown state", func(s *CompactState) { s.State = "paused" }, `invalid compact review state "paused"`},
		{"invalidated blank", func(s *CompactState) { s.State = StateInvalidated }, "invalidated compact state must retain only a pristine reviewing authority and reason"},
		{"invalidated", func(s *CompactState) { s.State, s.InvalidationReason = StateInvalidated, "r" }, "<nil>"},
		{"correction required", func(s *CompactState) { s.State = StateCorrectionRequired }, "correction-required compact state is incomplete"},
		{"validating", func(s *CompactState) { s.State = StateValidating }, "validating compact state is incomplete"},
		{"approved", func(s *CompactState) { s.State = StateApproved }, "post-review compact state requires every selected admitted lens result"},
		{"escalated", func(s *CompactState) { s.State = StateEscalated }, "post-review compact state requires every selected admitted lens result"},
		{"ack token outside approved", func(s *CompactState) { s.ApprovedAckToken = "x" }, "compact acknowledgement token requires approved authority state"},
		{"forecast", func(s *CompactState) { zero := 0; s.ProposedCorrectionLines = &zero }, "reviewing compact state contains post-review data"},
	} {
		state := base
		state.SelectedLenses = append([]string(nil), base.SelectedLenses...)
		state.InitialSnapshot.Paths = append([]string(nil), base.InitialSnapshot.Paths...)
		tc.mutate(&state)
		contractT1Same(t, tc.name, contractT1Err(state.Validate()), tc.want)
	}
}

func TestContractT1PostLifecycleTail(t *testing.T) {
	state := contractT1State(t, RiskLow, nil)
	zero, over, negative := 0, 3, -1
	for _, tc := range []struct {
		name   string
		mutate func(*CompactState)
		want   string
	}{
		{"forecast not positive", func(s *CompactState) { s.ProposedCorrectionLines = &zero }, "compact correction forecast must be positive"},
		{"forecast over budget", func(s *CompactState) { s.ProposedCorrectionLines = &over }, "only a terminally escalated compact state may retain an over-budget forecast"},
		{"actual negative", func(s *CompactState) { s.ActualCorrectionLines = &negative }, "compact actual correction lines must be within the frozen budget"},
		{"actual over", func(s *CompactState) { s.ActualCorrectionLines = &over }, "compact actual correction lines must be within the frozen budget"},
		{"cumulative without attempts", func(s *CompactState) { s.CumulativeCorrectionLines = 1 }, "compact cumulative correction lines require persisted attempts"},
		{"uncorrected forecast", func(s *CompactState) { one := 1; s.ProposedCorrectionLines = &one }, "compact correction forecast requires pending causal correction"},
		{"causal bypass", func(s *CompactState) { s.FixFindingIDs = []string{"F"} }, "candidate-causal compact findings cannot bypass correction"},
		{"completed correction", func(s *CompactState) { s.FixDeltaHash = contractT1SHA("1") }, "completed compact correction requires causal findings and a post-correction state"},
		{"token outside approved", func(s *CompactState) { s.ApprovedAckToken = "x" }, "compact acknowledgement token requires approved authority state"},
		{"malformed token", func(s *CompactState) { s.State, s.ApprovedAckToken = StateApproved, "x" }, "approved compact acknowledgement token is malformed"},
	} {
		mutated := state
		tc.mutate(&mutated)
		contractT1Same(t, tc.name, contractT1Err(validateCompactPostLifecycleState(mutated)), tc.want)
	}
}

func TestContractT1CleanLifecycle(t *testing.T) {
	state := contractT1State(t, RiskLow, nil)
	reviewingPhase := state.CapturePhaseRevision

	if err := state.CloseCleanReviewOnLastEvent(); contractT1Err(err) != "last review event closure requires a clean validating review" {
		t.Errorf("close from reviewing = %v", err)
	}
	if err := state.CompleteReview(CompactReviewInput{LensResults: []LensResult{{}}}); contractT1Err(err) != "compact review requires all 0 selected lens results" {
		t.Errorf("complete with extra lens = %v", err)
	}
	if err := state.CompleteReview(CompactReviewInput{}); err != nil {
		t.Fatal(err)
	}
	if state.State != StateValidating || state.CapturePhaseRevision != reviewingPhase || state.CapturePhaseEpoch != 0 || state.FixFindingIDs == nil {
		t.Fatalf("clean complete = %q %s %d", state.State, state.CapturePhaseRevision, state.CapturePhaseEpoch)
	}
	if err := state.CompleteReview(CompactReviewInput{}); contractT1Err(err) != `cannot complete review from compact state "validating"` {
		t.Errorf("second complete = %v", err)
	}
	if err := state.Invalidate("r"); contractT1Err(err) != "only a pristine reviewing compact authority may be invalidated" {
		t.Errorf("invalidate validating = %v", err)
	}
	if err := state.CloseCleanReviewOnLastEvent(); err != nil {
		t.Fatal(err)
	}
	view, _ := state.CompactReviewView()
	if state.State != StateApproved || state.EvidenceHash != compactReviewEvidenceHash(view) || state.CapturePhaseRevision != reviewingPhase {
		t.Fatalf("approved = %#v", state)
	}
	tampered := state
	tampered.EvidenceHash = contractT1SHA("1")
	contractT1Same(t, "approved evidence", contractT1Err(tampered.Validate()), "approved clean compact state requires admitted review evidence")

	reviewing := contractT1State(t, RiskLow, nil)
	contractT1Same(t, "invalidate blank", contractT1Err(reviewing.Invalidate(" \n")), "invalidation reason is required")
	reviewing.UnachievableLensAttempts = []CompactUnachievableLensAttempt{{}}
	contractT1Same(t, "invalidate non-pristine", contractT1Err(reviewing.Invalidate("r")), "only a pristine reviewing compact authority may be invalidated")
	reviewing.UnachievableLensAttempts = nil
	if err := reviewing.Invalidate("  stale target \n"); err != nil {
		t.Fatal(err)
	}
	if reviewing.State != StateInvalidated || reviewing.InvalidationReason != "stale target" || reviewing.Validate() != nil {
		t.Fatalf("invalidated = %q %q %v", reviewing.State, reviewing.InvalidationReason, reviewing.Validate())
	}
}

func TestContractT1InvalidationEvidenceRoundTrip(t *testing.T) {
	approved := contractT1Approved(t)
	record, _, err := makeCompactRecord(approved)
	if err != nil {
		t.Fatal(err)
	}
	context := GateContext{
		Gate: GatePreCommit, LineageID: approved.LineageID, Generation: approved.Generation, StoreRevision: record.Revision,
		GenesisRevision: contractT1SHA("1"), ChainIdentity: contractT1SHA("2"), BundleDigest: contractT1SHA("3"),
		BaseTree: approved.InitialSnapshot.BaseTree, CandidateTree: approved.InitialSnapshot.CandidateTree,
		PathsDigest: approved.InitialSnapshot.PathsDigest, FixDeltaHash: approved.FixDeltaHash, PolicyHash: approved.PolicyHash,
		LedgerHash: approved.LedgerHash(), EvidenceHash: approved.EvidenceHash,
	}
	invalidated := approved
	invalidated.State, invalidated.InvalidationReason = StateInvalidated, "gate drift"
	invalidated.InvalidationEvidence = &CompactInvalidationEvidence{Gate: GatePreCommit, Reason: "gate drift", Context: context}
	if err := invalidated.Validate(); err != nil {
		t.Fatalf("bound invalidation evidence: %v", err)
	}
	for _, tc := range []struct {
		name   string
		mutate func(*CompactState)
		want   string
	}{
		{"store revision", func(s *CompactState) { s.InvalidationEvidence.Context.StoreRevision = contractT1SHA("9") }, "approved compact invalidation evidence does not bind its predecessor revision"},
		{"reason", func(s *CompactState) { s.InvalidationReason = "other" }, "approved compact invalidation evidence is incomplete or invalid"},
		{"gate", func(s *CompactState) { s.InvalidationEvidence.Gate = GatePrePush }, "approved compact invalidation evidence is incomplete or invalid"},
		{"generation", func(s *CompactState) { s.InvalidationEvidence.Context.Generation = 2 }, "approved compact invalidation evidence is incomplete or invalid"},
		{"context does not parse", func(s *CompactState) { s.InvalidationEvidence.Context.GenesisRevision = "" }, "approved compact invalidation evidence is incomplete or invalid"},
		// Optional diagnostics that parse back equal are accepted.
		{"diagnostics", func(s *CompactState) {
			s.InvalidationEvidence.Context.ScopeChange = &GateScopeChangeDiagnostics{DifferingPaths: []string{}}
		}, "<nil>"},
		// A context that parses but does not round-trip to the same value:
		// invalid UTF-8 is rewritten by the encoder.
		{"round trip", func(s *CompactState) {
			s.InvalidationEvidence.Context.ScopeChange = &GateScopeChangeDiagnostics{RecoveryOperation: "\xff"}
		}, "approved compact invalidation evidence is incomplete or invalid"},
		{"blank reason skips the evidence check", func(s *CompactState) { s.InvalidationReason = " " }, "invalidated compact state must retain only a pristine reviewing authority and reason"},
	} {
		mutated := invalidated
		evidence := *invalidated.InvalidationEvidence
		mutated.InvalidationEvidence = &evidence
		tc.mutate(&mutated)
		contractT1Same(t, tc.name, contractT1Err(mutated.Validate()), tc.want)
	}
}

func TestContractT1LedgersAndExit(t *testing.T) {
	state := contractT1State(t, RiskMedium, []string{LensReliability})
	attempt := CompactUnachievableLensAttempt{
		CapturePhaseRevision: state.CapturePhaseRevision, TargetIdentity: state.InitialSnapshot.Identity,
		Lens: LensReliability, SelectedOrder: 0, SubjectHash: contractT1SHA("4"), Reason: "relay bound",
	}
	bound := state
	bound.UnachievableLensAttempts = []CompactUnachievableLensAttempt{attempt}
	if err := bound.Validate(); err != nil {
		t.Fatalf("bound unachievable attempt: %v", err)
	}
	const notBound = "compact unachievable lens attempt is not bound to the current reviewing phase"
	for _, tc := range []struct {
		name   string
		mutate func(*CompactUnachievableLensAttempt)
	}{
		{"phase", func(a *CompactUnachievableLensAttempt) { a.CapturePhaseRevision = contractT1SHA("1") }},
		{"target", func(a *CompactUnachievableLensAttempt) { a.TargetIdentity = contractT1SHA("1") }},
		{"subject", func(a *CompactUnachievableLensAttempt) { a.SubjectHash = "x" }},
		{"order", func(a *CompactUnachievableLensAttempt) { a.SelectedOrder = 1 }},
		{"lens", func(a *CompactUnachievableLensAttempt) { a.Lens = LensRisk }},
		{"reason", func(a *CompactUnachievableLensAttempt) { a.Reason = " " }},
	} {
		mutated := attempt
		tc.mutate(&mutated)
		copy := state
		copy.UnachievableLensAttempts = []CompactUnachievableLensAttempt{mutated}
		contractT1Same(t, "unachievable "+tc.name, contractT1Err(copy.Validate()), notBound)
	}
	high := contractT1State(t, RiskHigh, append([]string(nil), supportedLenses...))
	first := attempt
	first.CapturePhaseRevision, first.Lens, first.SelectedOrder = high.CapturePhaseRevision, high.SelectedLenses[3], 3
	high.UnachievableLensAttempts = []CompactUnachievableLensAttempt{first, first}
	contractT1Same(t, "unachievable repeat", contractT1Err(high.Validate()), "compact unachievable lens attempt order repeats")

	// Leaving reviewing clears the unachievable ledger; staying keeps it.
	setCompactStateExit(&bound, StateReviewing)
	if len(bound.UnachievableLensAttempts) != 1 {
		t.Error("staying in reviewing cleared the unachievable ledger")
	}
	for _, next := range []State{StateValidating, StateCorrectionRequired, StateApproved, StateEscalated, StateInvalidated} {
		exited := bound
		setCompactStateExit(&exited, next)
		if exited.State != next || exited.UnachievableLensAttempts != nil {
			t.Errorf("exit to %q = %q %#v", next, exited.State, exited.UnachievableLensAttempts)
		}
	}

	// Targeted validator attempts need an open correction phase.
	one := 1
	correction := state
	correction.State, correction.ProposedCorrectionLines = StateCorrectionRequired, &one
	valid := CompactTargetedValidatorAttempt{CapturePhaseRevision: correction.CapturePhaseRevision, TargetIdentity: contractT1SHA("1"),
		RequestHash: contractT1SHA("2"), AttemptDigest: contractT1SHA("3"), Outcome: "inconclusive"}
	for _, tc := range []struct {
		name     string
		attempts []CompactTargetedValidatorAttempt
		want     string
	}{
		{"bound", []CompactTargetedValidatorAttempt{valid}, "<nil>"},
		{"outcome", []CompactTargetedValidatorAttempt{{CapturePhaseRevision: valid.CapturePhaseRevision, TargetIdentity: valid.TargetIdentity, RequestHash: valid.RequestHash, AttemptDigest: valid.AttemptDigest, Outcome: "passed"}}, "compact targeted validator attempt is not bound to the current correction phase"},
		{"repeat", []CompactTargetedValidatorAttempt{valid, valid}, "compact targeted validator attempt digest repeats"},
	} {
		copy := correction
		copy.TargetedValidatorAttempts = tc.attempts
		contractT1Same(t, "validator "+tc.name, contractT1Err(validateCompactTargetedValidatorAttempts(copy)), tc.want)
	}
}

func TestContractT1CorrectionRefusals(t *testing.T) {
	state := contractT1State(t, RiskLow, nil)
	contractT1Same(t, "begin from reviewing", contractT1Err(state.BeginCorrection(1)), `cannot begin correction from compact state "reviewing"`)
	contractT1Same(t, "complete from reviewing", contractT1Err(state.CompleteCorrection(Snapshot{}, 0, ScopedValidationResult{})), `cannot complete correction from compact state "reviewing"`)
	contractT1Same(t, "verification with two snapshots", contractT1Err(state.CompleteCorrectionVerification(Snapshot{}, 0, ScopedValidationResult{}, Snapshot{}, Snapshot{})),
		"compact correction accepts at most one complete candidate snapshot")
	contractT1Same(t, "verification from reviewing", contractT1Err(state.CompleteCorrectionVerification(Snapshot{}, 0, ScopedValidationResult{})), `cannot complete correction from compact state "reviewing"`)
	if state.State != StateReviewing {
		t.Error("a refused verification changed the state")
	}

	consumed := state
	consumed.CorrectionAttempts = []CompactCorrectionAttempt{{}}
	if !consumed.CorrectionAttemptConsumed() || state.CorrectionAttemptConsumed() {
		t.Error("CorrectionAttemptConsumed does not count persisted attempts")
	}
	recovered := state
	recovered.Recovery = &CompactRecoveryProvenance{ConsumedCorrectionAttempts: 1}
	if !recovered.CorrectionAttemptConsumed() {
		t.Error("CorrectionAttemptConsumed does not count recovered attempts")
	}
	if !errors.Is(recovered.BeginCorrection(1), ErrCompactCorrectionConsumed) || !errors.Is(recovered.CompleteCorrection(Snapshot{}, 0, ScopedValidationResult{}), ErrCompactCorrectionConsumed) {
		t.Error("consumed correction is not checked first")
	}

	repo := initSnapshotRepo(t)
	required, _, _ := correctionRequiredCompactAuthority(t, repo, "contract-t1-correction")
	phase, epoch := required.CapturePhaseRevision, required.CapturePhaseEpoch
	contractT1Same(t, "begin zero", contractT1Err(required.BeginCorrection(0)), "compact correction requires a positive changed-line forecast")
	err := required.BeginCorrection(required.CorrectionBudget + 1)
	var budget *CorrectionBudgetExceededError
	if !errors.As(err, &budget) || budget.Actual != required.CorrectionBudget+1 || budget.Remaining != required.CorrectionBudget {
		t.Fatalf("over budget = %v", err)
	}
	if required.ProposedCorrectionLines != nil || required.CapturePhaseRevision != phase {
		t.Fatal("a refused forecast changed the state")
	}
	contractT1Same(t, "complete before begin", contractT1Err(required.CompleteCorrection(Snapshot{}, 0, ScopedValidationResult{})), `cannot complete correction from compact state "correction_required"`)
	if err := required.BeginCorrection(1); err != nil {
		t.Fatal(err)
	}
	if *required.ProposedCorrectionLines != 1 || required.CapturePhaseEpoch != epoch+1 || required.CapturePhaseRevision == phase ||
		required.TargetedValidatorAttempts == nil || len(required.TargetedValidatorAttempts) != 0 {
		t.Fatalf("begin = %#v", required)
	}
	contractT1Same(t, "begin twice", contractT1Err(required.BeginCorrection(1)), `cannot begin correction from compact state "correction_required"`)
	contractT1Same(t, "unbound snapshot", contractT1Err(required.CompleteCorrection(Snapshot{Kind: TargetFixDiff}, 0, ScopedValidationResult{})),
		"compact correction snapshot is not bound to the reviewed candidate, projection, and causal findings")
	unchanged := Snapshot{Kind: TargetFixDiff, BaseTree: required.CurrentSnapshot.CandidateTree, CandidateTree: required.CurrentSnapshot.CandidateTree, LedgerIDs: required.FixFindingIDs}
	contractT1Same(t, "unchanged tree", contractT1Err(required.CompleteCorrection(unchanged, 0, ScopedValidationResult{})), "compact correction has an unchanged candidate tree")
}

func TestContractT1FrozenInputs(t *testing.T) {
	state := contractT1State(t, RiskLow, nil)
	policy, err := state.FrozenPolicyForTargetedValidation()
	if err != nil || policy != "policy\n" {
		t.Fatalf("frozen policy = %q %v", policy, err)
	}
	historical := state
	historical.FrozenPolicyContent = nil
	_, err = historical.FrozenPolicyForTargetedValidation()
	var unavailable *CompactFrozenPolicyUnavailableError
	if !errors.As(err, &unavailable) || unavailable.LineageID != state.LineageID || unavailable.PolicyHash != state.PolicyHash {
		t.Errorf("historical policy = %v", err)
	}
	other := "other"
	tampered := state
	tampered.FrozenPolicyContent = &other
	_, err = tampered.FrozenPolicyForTargetedValidation()
	var integrity *CompactFrozenPolicyIntegrityError
	if !errors.As(err, &integrity) {
		t.Errorf("tampered policy = %v", err)
	}
	empty := ""
	emptyPolicy := state
	emptyPolicy.FrozenPolicyContent, emptyPolicy.PolicyHash = &empty, compactPolicyContentHash("")
	if got, err := emptyPolicy.FrozenPolicyForTargetedValidation(); err != nil || got != "" {
		t.Errorf("empty frozen policy = %q %v", got, err)
	}

	contractT1Same(t, "empty request", contractT1Err(state.FreezeRequestContext("")), "compact request context must not be empty")
	if err := state.FreezeRequestContext("S1\n"); err != nil {
		t.Fatal(err)
	}
	contractT1Same(t, "request twice", contractT1Err(state.FreezeRequestContext("S1\n")), "compact request context is already frozen")
	half := contractT1State(t, RiskLow, nil)
	half.FrozenRequestContext = &other
	contractT1Same(t, "request content only", contractT1Err(half.FreezeRequestContext("S1\n")), "compact request context is already frozen")

	high := contractT1State(t, RiskHigh, append([]string(nil), supportedLenses...))
	contractT1Same(t, "escalation invalid", contractT1Err(high.FreezeAgentEscalation(CompactAgentEscalation{})), "compact agent escalation requires an item from 1 to 6 and a non-empty bounded reason")
	low := contractT1State(t, RiskLow, nil)
	contractT1Same(t, "escalation on low", contractT1Err(low.FreezeAgentEscalation(CompactAgentEscalation{Item: 1, Reason: "r"})), "compact agent escalation requires a high-risk authority")
	if err := high.FreezeAgentEscalation(CompactAgentEscalation{Item: 1, Reason: "r"}); err != nil {
		t.Fatal(err)
	}
	contractT1Same(t, "escalation twice", contractT1Err(high.FreezeAgentEscalation(CompactAgentEscalation{Item: 2, Reason: "r"})), "compact agent escalation is already frozen")
	want, _ := deriveCompactCapturePhaseRevision(high)
	if high.CapturePhaseRevision != want || high.CapturePhaseEpoch != 0 {
		t.Error("freezing re-derives the phase without advancing the epoch")
	}
}

func TestContractT1FindingLocation(t *testing.T) {
	for _, tc := range []struct {
		location string
		want     string
	}{
		{"internal/a.go:3", "internal/a.go 3-3"},
		{"internal/a.go:3-9", "internal/a.go 3-9"},
		{"a:b.go:2", "a:b.go 2-2"},
		{"a.go", "expected_path_and_line"},
		{":3", "expected_path_and_line"},
		{"a.go:", "expected_path_and_line"},
		{"a.go:-3", "line_must_be_positive"},
		{"a.go:-", "line_must_be_positive"},
		{"a.go:1-2-3", "line_suffix_not_integer"},
		{"a.go:x", "line_suffix_not_integer"},
		{"a.go:+3", "line_suffix_not_integer"},
		{"a.go:3-", "line_suffix_not_integer"},
		{"a.go:0", "line_must_be_positive"},
		{"a.go:1-0", "line_must_be_positive"},
		{"a.go:99999999999999999999", "line_overflows_integer"},
		{"a.go:9223372036854775808", "line_overflows_integer"},
		{"a.go:5-3", "range_must_be_ascending"},
		{"C:/a.go:1", "path_must_be_repository_relative"},
		{"/a.go:1", "path_must_be_canonical"},
		{"./a.go:1", "path_must_be_canonical"},
		{"a/../b.go:1", "path_must_be_canonical"},
		{"x:/a.go:1", "path_must_be_repository_relative"},
		{"1:/a.go:1", "path_must_be_canonical"},
	} {
		location, err := parseFindingLocation(tc.location)
		got := fmt.Sprintf("%s %d-%d", location.Path, location.StartLine, location.EndLine)
		if err != nil {
			var typed *FindingLocationError
			if !errors.As(err, &typed) || typed.Location != tc.location {
				t.Errorf("%q error = %#v", tc.location, err)
			}
			got = string(typed.Reason)
		}
		contractT1Same(t, tc.location, got, tc.want)
	}
	if !findingLocationHasPositiveLines(findingLocation{StartLine: 1, EndLine: 1}) || findingLocationHasPositiveLines(findingLocation{StartLine: 0, EndLine: 1}) ||
		findingLocationHasPositiveLines(findingLocation{StartLine: 1, EndLine: 0}) {
		t.Error("findingLocationHasPositiveLines is not a >=1 check on both ends")
	}
}

func TestContractT1ViewAndAccessors(t *testing.T) {
	state := contractT1State(t, RiskMedium, []string{LensReliability})
	view, err := state.CompactReviewView()
	if err != nil {
		t.Fatal(err)
	}
	contractT1Same(t, "empty view", contractT1JSON(t, view),
		`{"LensResults":[],"Findings":[],"Classifications":{},"Outcomes":{},"FixFindingIDs":[],"FollowUps":[],"RefuterOutcomes":[],"TargetedValidatorOutcome":""}`)
	contractT1Same(t, "empty ledger hash", state.LedgerHash(), EmptyFixDeltaHash)
	if value, found := state.AdmittedRoleResult(CompactRoleLens, state.CapturePhaseRevision, state.InitialSnapshot.Identity, ""); found || value != nil {
		t.Error("an empty authority returned an admitted value")
	}
	for _, order := range []int{-1, 1} {
		if entry, found, err := state.ActiveAdmittedLensResult(order); found || err != nil || entry.Role != "" {
			t.Errorf("out-of-range order %d = %v %v", order, found, err)
		}
	}
	if _, found, err := state.ActiveAdmittedLensResult(0); found || err != nil {
		t.Errorf("unadmitted order = %v %v", found, err)
	}
	broken := state
	broken.Generation = 0
	contractT1Same(t, "active lens validates first", func() string { _, _, err := broken.ActiveAdmittedLensResult(0); return contractT1Err(err) }(),
		"validate active admitted lens result: compact review state requires a positive generation")
	broken = state
	broken.AdmittedRoleResults = []CompactAdmittedRoleResult{{Role: CompactRoleLens}}
	contractT1Same(t, "view binding", func() string { _, err := broken.CompactReviewView(); return contractT1Err(err) }(),
		"compact review view: role value does not match its authority binding")
	contractT1Same(t, "ledger hash on broken view", broken.LedgerHash(), EmptyFixDeltaHash)

	contractT1Same(t, "reopen from reviewing", func() string {
		_, _, err := reopenCompactAdmittedRoleResults(state, []string{LensReliability})
		return contractT1Err(err)
	}(),
		"review reopen-results requires an uncorrected authority and selected lens")
	validating := state
	validating.State = StateValidating
	for _, tc := range []struct {
		lenses []string
		want   string
	}{
		{nil, "review reopen-results requires a selected lens"},
		{[]string{LensRisk}, "review reopen-results requires a canonical selected lens set"},
		{[]string{LensReliability, LensReliability}, "review reopen-results requires a canonical selected lens set"},
		{[]string{LensReliability}, "review reopen-results selected lens is not admitted in the active capture batch"},
	} {
		_, _, err := reopenCompactAdmittedRoleResults(validating, tc.lenses)
		contractT1Same(t, fmt.Sprintf("reopen %v", tc.lenses), contractT1Err(err), tc.want)
	}
}

func TestContractT1EqualityAndClones(t *testing.T) {
	state := contractT1State(t, RiskLow, nil)
	sparse := state
	sparse.SelectedLenses, sparse.FixFindingIDs, sparse.AdmittedRoleResults = nil, nil, nil
	sparse.InitialSnapshot.IntendedUntracked, sparse.CurrentSnapshot.LedgerIDs = nil, []string{}
	dense := state
	dense.TargetedValidatorAttempts, dense.UnachievableLensAttempts, dense.ResultReopens = []CompactTargetedValidatorAttempt{}, []CompactUnachievableLensAttempt{}, []CompactResultReopen{}
	if !compactStateEqual(sparse, dense) {
		t.Error("compactStateEqual distinguishes nil from empty lists")
	}
	dense.GenesisPaths = []string{"x"}
	if compactStateEqual(sparse, dense) {
		t.Error("compactStateEqual ignored a real difference")
	}

	if cloneCompactAdmittedRoleResults(nil) != nil {
		t.Error("clone of nil admitted results is not nil")
	}
	values := []CompactAdmittedRoleResult{{Value: json.RawMessage(`{}`)}}
	cloned := cloneCompactAdmittedRoleResults(values)
	cloned[0].Value[0] = '['
	if string(values[0].Value) != `{}` {
		t.Error("cloned admitted value shares bytes")
	}
	withBinding := state
	binding := contractT1Binding(state)
	withBinding.InitialAtomicStart, withBinding.AdmittedRoleResults = &binding, values
	copied := cloneCompactStateInitialAtomicStart(withBinding)
	if copied.InitialAtomicStart == withBinding.InitialAtomicStart || &copied.AdmittedRoleResults[0] == &values[0] {
		t.Error("cloneCompactStateInitialAtomicStart shares the binding or the admitted values")
	}
	roundTrip, err := cloneCompactStateValue(state)
	if err != nil || contractT1JSON(t, roundTrip) != contractT1JSON(t, state) || roundTrip.FrozenPolicyContent == state.FrozenPolicyContent {
		t.Errorf("JSON clone = %v", err)
	}
}

func TestContractT1EscalationAccounting(t *testing.T) {
	state := contractT1State(t, RiskLow, nil)
	contractT1Same(t, "reviewing", fmt.Sprintf("%+v", state.EscalationAccounting()), "{Cause: Spent:0 Remaining:2 Total:2}")
	over := state
	over.CumulativeCorrectionLines = 5
	contractT1Same(t, "clamped", fmt.Sprintf("%+v", over.EscalationAccounting()), "{Cause: Spent:5 Remaining:0 Total:2}")
	recovered := state
	recovered.Recovery = &CompactRecoveryProvenance{ConsumedCorrectionLines: 1}
	contractT1Same(t, "recovered lines", fmt.Sprintf("%+v", recovered.EscalationAccounting()), "{Cause: Spent:1 Remaining:1 Total:2}")
	forecast := 3
	escalated := state
	escalated.State, escalated.ProposedCorrectionLines = StateEscalated, &forecast
	contractT1Same(t, "forecast over budget", fmt.Sprintf("%+v", escalated.EscalationAccounting()), "{Cause:budget_exceeded Spent:3 Remaining:0 Total:2}")
	failed := state
	failed.State = StateEscalated
	failed.OriginalCriteria, failed.CorrectionRegression = &ValidationCheck{Passed: true}, &ValidationCheck{}
	contractT1Same(t, "regression failed", fmt.Sprintf("%+v", failed.EscalationAccounting()), "{Cause:correction_regression_failed Spent:0 Remaining:2 Total:2}")
	failed.OriginalCriteria = &ValidationCheck{}
	contractT1Same(t, "criteria failed first", fmt.Sprintf("%+v", failed.EscalationAccounting()), "{Cause:original_criteria_failed Spent:0 Remaining:2 Total:2}")
}

func TestContractT1EmptyFiles(t *testing.T) {
	for _, name := range []string{"compact_gate.go", "compact_recovery_binding.go", "compact_recovery_commit_walk.go"} {
		payload, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		contractT1Same(t, name, string(payload), "package reviewtransaction\n")
	}
}

func contractT1Admitted(state CompactState, role CompactRole) CompactAdmittedRoleResult {
	entry := CompactAdmittedRoleResult{
		Role: role, TargetIdentity: state.InitialSnapshot.Identity, CapturePhaseRevision: state.CapturePhaseRevision,
		ArtifactDigest: compactPreservedPayloadDigest([]byte("{}\n")), Value: json.RawMessage(`{ }`),
	}
	switch role {
	case CompactRoleLens:
		entry.Lens, entry.ResultHash = state.SelectedLenses[0], contractT1SHA("2")
	default:
		entry.RequestHash = contractT1SHA("3")
	}
	return entry
}

func TestContractT1AdmittedValueRefusals(t *testing.T) {
	state := contractT1State(t, RiskMedium, []string{LensReliability})
	lens, refuter, validator := contractT1Admitted(state, CompactRoleLens), contractT1Admitted(state, CompactRoleRefuter), contractT1Admitted(state, CompactRoleTargetedValidator)
	with := func(mutate func(*CompactAdmittedRoleResult), base CompactAdmittedRoleResult) CompactAdmittedRoleResult {
		mutate(&base)
		return base
	}
	for _, tc := range []struct {
		name    string
		entries []CompactAdmittedRoleResult
		want    string
	}{
		{"lens order repeats", []CompactAdmittedRoleResult{lens, lens}, "compact admitted role results are not canonically ordered"},
		{"lens request hash", []CompactAdmittedRoleResult{with(func(e *CompactAdmittedRoleResult) { e.RequestHash = contractT1SHA("3") }, lens)}, "compact admitted lens result does not match a unique selected lens"},
		{"lens without result hash", []CompactAdmittedRoleResult{with(func(e *CompactAdmittedRoleResult) { e.ResultHash = "" }, lens)}, "compact admitted lens result does not match a unique selected lens"},
		{"request hash", []CompactAdmittedRoleResult{with(func(e *CompactAdmittedRoleResult) { e.RequestHash = "x" }, refuter)}, "compact admitted role result request hash is invalid"},
		{"result hash", []CompactAdmittedRoleResult{with(func(e *CompactAdmittedRoleResult) { e.ResultHash = "x" }, lens)}, "compact admitted role result hash is invalid"},
		{"digest", []CompactAdmittedRoleResult{with(func(e *CompactAdmittedRoleResult) { e.ArtifactDigest = contractT1SHA("1") }, lens)}, "compact admitted role result value does not match its artifact digest"},
		{"empty value", []CompactAdmittedRoleResult{with(func(e *CompactAdmittedRoleResult) { e.Value = nil }, lens)}, "compact admitted role result value does not match its artifact digest"},
		{"refuter lens", []CompactAdmittedRoleResult{with(func(e *CompactAdmittedRoleResult) { e.Lens = LensReliability }, refuter)}, "compact admitted refuter result has an invalid role tuple"},
		{"refuter target", []CompactAdmittedRoleResult{with(func(e *CompactAdmittedRoleResult) { e.TargetIdentity = contractT1SHA("1") }, refuter)}, "compact admitted refuter result has an invalid role tuple"},
		{"validator request", []CompactAdmittedRoleResult{with(func(e *CompactAdmittedRoleResult) { e.RequestHash = "" }, validator)}, "compact admitted targeted validator result has an invalid role tuple"},
		{"validator repeats", []CompactAdmittedRoleResult{validator, validator}, "compact admitted role result repeats its role request tuple"},
		{"too many", []CompactAdmittedRoleResult{lens, refuter, validator, validator, validator, validator, validator}, "compact review state has more than six admitted role values"},
	} {
		copy := state
		copy.AdmittedRoleResults = tc.entries
		contractT1Same(t, tc.name, contractT1Err(validateCompactAdmittedRoleResults(copy)), tc.want)
	}
	// A different target is accepted for the validator tuple.
	copy := state
	copy.AdmittedRoleResults = []CompactAdmittedRoleResult{with(func(e *CompactAdmittedRoleResult) { e.TargetIdentity = contractT1SHA("1") }, validator)}
	contractT1Same(t, "validator foreign target", contractT1Err(validateCompactAdmittedRoleResults(copy)), "<nil>")

	view := func(entries ...CompactAdmittedRoleResult) string {
		copy := state
		copy.AdmittedRoleResults = entries
		_, err := copy.CompactReviewView()
		return contractT1Err(err)
	}
	decodable := refuter
	decodable.Value = json.RawMessage(`{"results":[]}`)
	decodable.ArtifactDigest = compactPreservedPayloadDigest([]byte("{\"results\":[]}\n"))
	contractT1Same(t, "view refuter only", view(decodable), "<nil>")
	contractT1Same(t, "view order", view(decodable, lens), "compact review view: active roles are not canonically ordered")
	contractT1Same(t, "view second refuter", view(decodable, decodable), "compact review view: refuter tuple is ambiguous or mismatched")
	contractT1Same(t, "view lens tuple", view(with(func(e *CompactAdmittedRoleResult) { e.CapturePhaseRevision = contractT1SHA("1") }, lens)),
		"compact review view: lens tuple does not match the active authority")
	contractT1Same(t, "view lens envelope", view(lens), "compact review view: lens envelope does not bind its active tuple")
	contractT1Same(t, "view refuter value", view(refuter), "decode active admitted refuter: admitted refuter value is invalid")
	contractT1Same(t, "view validator phase", view(with(func(e *CompactAdmittedRoleResult) { e.CapturePhaseRevision = contractT1SHA("1") }, validator)),
		"compact review view: targeted-validator tuple is ambiguous or mismatched")

	// The unachievable ledger is refused outside reviewing before any binding.
	validating := state
	validating.State = StateValidating
	validating.UnachievableLensAttempts = []CompactUnachievableLensAttempt{{}}
	contractT1Same(t, "unachievable outside reviewing", contractT1Err(validateCompactUnachievableLensAttempts(validating)),
		"compact unachievable lens attempts require an active reviewing phase")
}

func TestContractT1ReopenAudit(t *testing.T) {
	state := contractT1State(t, RiskMedium, []string{LensReliability})
	lensRef := CompactResultReopenReference{Role: CompactRoleLens, Lens: LensReliability, TargetIdentity: state.InitialSnapshot.Identity,
		CapturePhaseRevision: contractT1SHA("1"), ArtifactDigest: contractT1SHA("2"), ResultHash: contractT1SHA("3")}
	refuterRef := CompactResultReopenReference{Role: CompactRoleRefuter, TargetIdentity: state.InitialSnapshot.Identity,
		CapturePhaseRevision: contractT1SHA("1"), ArtifactDigest: contractT1SHA("4"), RequestHash: contractT1SHA("5")}
	audit := CompactResultReopen{PreviousRevision: contractT1SHA("6"), TargetIdentity: state.InitialSnapshot.Identity,
		QuarantineLenses: []string{LensReliability}, Reason: "r", Actor: "a", ReopenedAt: time.Unix(1, 0).UTC(), MaintainerAuthorization: "m"}
	for _, tc := range []struct {
		name    string
		mutate  func(*CompactResultReopen)
		removed []CompactResultReopenReference
		want    string
	}{
		{"lens only", func(*CompactResultReopen) {}, []CompactResultReopenReference{lensRef}, "<nil>"},
		{"lens and refuter", func(*CompactResultReopen) {}, []CompactResultReopenReference{lensRef, refuterRef}, "<nil>"},
		{"singular selection", func(a *CompactResultReopen) { a.QuarantineLenses, a.SelectedLens = nil, LensReliability }, []CompactResultReopenReference{lensRef}, "<nil>"},
		{"missing", func(*CompactResultReopen) {}, nil, "reviewer result reopen audit record is incomplete"},
		{"no selection", func(a *CompactResultReopen) { a.QuarantineLenses = nil }, []CompactResultReopenReference{lensRef}, "reviewer result reopen audit record is incomplete"},
		{"blank authorization", func(a *CompactResultReopen) { a.MaintainerAuthorization = " " }, []CompactResultReopenReference{lensRef}, "reviewer result reopen audit record is incomplete"},
		{"foreign target", func(a *CompactResultReopen) { a.TargetIdentity = contractT1SHA("9") }, []CompactResultReopenReference{lensRef}, "reviewer result reopen audit record is incomplete"},
		{"lens reference", func(*CompactResultReopen) {}, []CompactResultReopenReference{refuterRef}, "reviewer result reopen selected lens reference is invalid"},
		{"refuter reference", func(*CompactResultReopen) {}, []CompactResultReopenReference{lensRef, lensRef}, "reviewer result reopen refuter reference is invalid"},
		{"cardinality", func(*CompactResultReopen) {}, []CompactResultReopenReference{lensRef, refuterRef, refuterRef}, "reviewer result reopen audit has an invalid selected/dependent cardinality"},
	} {
		entry := audit
		entry.Removed = tc.removed
		tc.mutate(&entry)
		copy := state
		copy.ResultReopens = []CompactResultReopen{entry}
		contractT1Same(t, tc.name, contractT1Err(validateCompactResultReopens(copy)), tc.want)
	}
}
