package reviewtransaction

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// Characterization tests for unit T8 (docs/specs/go/reviewtransaction-t8.md):
// compact_result_reopen.go, compact_recovered_evidence.go,
// compact_target_relation.go, compact_unachievable_lens.go,
// compact_terminal_consumption.go, compact_burn.go, candidate_decline.go,
// acknowledged_predecessor.go, frozen_candidate_context.go.

func contractT8SHA(digit string) string { return "sha256:" + strings.Repeat(digit, 64) }

func contractT8Err(err error) string {
	if err == nil {
		return "<nil>"
	}
	return err.Error()
}

func contractT8Same(t *testing.T, label, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s:\n got: %s\nwant: %s", label, got, want)
	}
}

func contractT8JSON(t *testing.T, value any) string {
	t.Helper()
	payload, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(payload)
}

func contractT8Plain(payload string) string {
	sum := sha256.Sum256([]byte(payload))
	return hex.EncodeToString(sum[:])
}

func contractT8Domain(domain string, payload []byte) string {
	sum := sha256.Sum256(append(append([]byte(domain), 0), payload...))
	return "sha256:" + hex.EncodeToString(sum[:])
}

type contractT8Reader struct{ fail bool }

func (reader contractT8Reader) Read(buffer []byte) (int, error) {
	if reader.fail {
		return 0, errors.New("entropy unavailable")
	}
	for index := range buffer {
		buffer[index] = byte(index)
	}
	return len(buffer), nil
}

func TestContractT8Constants(t *testing.T) {
	for _, tc := range []struct{ name, got, want string }{
		{"AdmittedReviewerResultSchema", AdmittedReviewerResultSchema, "lsh.review-admitted-result/v2"},
		{"CompactResultReopenOperation", CompactResultReopenOperation, "review/reopen-results"},
		{"compactResultReopenAuthorizationSchema", compactResultReopenAuthorizationSchema, "lsh.review-result-reopen-authorization/v1"},
		{"compactTerminalConsumptionSchema", compactTerminalConsumptionSchema, "lsh.review-terminal-consumption/v1"},
		{"CandidateDeclineAuthorizationSchema", CandidateDeclineAuthorizationSchema, "lsh.review-candidate-decline/v1"},
		{"candidateDeclineDigestDomain", candidateDeclineDigestDomain, "lsh.review-candidate-decline-digest/v1"},
		{"CandidatePathAdded", string(CandidatePathAdded), "A"},
		{"CandidatePathDeleted", string(CandidatePathDeleted), "D"},
		{"CandidatePathModified", string(CandidatePathModified), "M"},
		{"CandidatePathTypeChanged", string(CandidatePathTypeChanged), "T"},
		{"compactTargetSame", string(compactTargetSame), "same"},
		{"compactTargetCompatibleAdvance", string(compactTargetCompatibleAdvance), "compatible-advance"},
		{"compactTargetProvableContraction", string(compactTargetProvableContraction), "provable-contraction"},
		{"compactTargetChangedScope", string(compactTargetChangedScope), "changed-scope"},
		{"compactTargetUnsafe", string(compactTargetUnsafe), "unsafe"},
		{"compactPathsSame", string(compactPathsSame), "same"},
		{"compactPathsContraction", string(compactPathsContraction), "contraction"},
		{"compactPathsOverlap", string(compactPathsOverlap), "overlap"},
		{"compactPathsDisjoint", string(compactPathsDisjoint), "disjoint"},
		{"compactPathsInvalid", string(compactPathsInvalid), "invalid"},
		{"ErrApprovedAcknowledgementAuthorityAbsent", ErrApprovedAcknowledgementAuthorityAbsent.Error(), "approved acknowledgement names no live compact authority; it was already acknowledged and burned, and no further lifecycle operation applies to it"},
		{"ErrCandidateDeclineCorrupt", ErrCandidateDeclineCorrupt.Error(), "candidate decline authorization is corrupt"},
	} {
		contractT8Same(t, tc.name, tc.got, tc.want)
	}
	if compactReviewerResultSizeLimit != 4<<20 || MaxFrozenCandidateDiffBytes != 4<<20 || maxFrozenCandidateManifestBytes != 4<<20 {
		t.Fatalf("size bounds = %d %d %d", compactReviewerResultSizeLimit, MaxFrozenCandidateDiffBytes, maxFrozenCandidateManifestBytes)
	}
	if compactApprovedAcknowledgementTokenBytes != 32 {
		t.Fatalf("token bytes = %d", compactApprovedAcknowledgementTokenBytes)
	}
	if compactAcknowledgementRandomReader != rand.Reader {
		t.Fatal("compactAcknowledgementRandomReader default is not crypto/rand.Reader")
	}
}

func TestContractT8ReopenAuthorizationBinding(t *testing.T) {
	request := CompactResultReopenRequest{
		LineageID: "review-a", ExpectedRevision: contractT8SHA("1"), TargetIdentity: contractT8SHA("2"),
		Reason: "  wrong input \n", Actor: "\tmaintainer ", QuarantineLenses: []string{"ignored"},
		MaintainerAuthorization: "ignored",
	}
	removed := []CompactResultReopenReference{
		{Role: CompactRoleLens, Lens: LensRisk, TargetIdentity: contractT8SHA("2"), CapturePhaseRevision: contractT8SHA("3"), ArtifactDigest: contractT8SHA("4"), ResultHash: contractT8SHA("5")},
		{Role: CompactRoleRefuter, TargetIdentity: contractT8SHA("2"), CapturePhaseRevision: contractT8SHA("3"), RequestHash: contractT8SHA("6"), ArtifactDigest: contractT8SHA("7")},
	}
	got := CompactResultReopenAuthorization("/repo", request, []string{LensRisk, LensReliability}, removed)
	want := "lsh.review-result-reopen-authorization/v1" +
		"\nrepository=/repo" +
		"\nlineage=review-a" +
		"\nrevision=" + contractT8SHA("1") +
		"\ntarget_identity=" + contractT8SHA("2") +
		"\nquarantine_lenses=review-risk,review-reliability" +
		"\nremoved=lens:review-risk:0:" + contractT8SHA("2") + ":" + contractT8SHA("3") + "::" + contractT8SHA("4") + ":" + contractT8SHA("5") +
		",refuter::0:" + contractT8SHA("2") + ":" + contractT8SHA("3") + ":" + contractT8SHA("6") + ":" + contractT8SHA("7") + ":" +
		"\nactor=maintainer" +
		"\nreason=wrong input"
	contractT8Same(t, "authorization", got, want)
	empty := CompactResultReopenAuthorization("", CompactResultReopenRequest{}, nil, nil)
	contractT8Same(t, "empty authorization", empty, "lsh.review-result-reopen-authorization/v1\nrepository=\nlineage=\nrevision=\ntarget_identity=\nquarantine_lenses=\nremoved=\nactor=\nreason=")
}

func TestContractT8ReopenJSONShapes(t *testing.T) {
	reference := CompactResultReopenReference{Role: CompactRoleRefuter, TargetIdentity: "t", CapturePhaseRevision: "p", ArtifactDigest: "d"}
	contractT8Same(t, "minimal reference", contractT8JSON(t, reference), `{"role":"refuter","target_identity":"t","capture_phase_revision":"p","artifact_digest":"d"}`)
	full := CompactResultReopenReference{Role: CompactRoleLens, Lens: "l", SelectedOrder: 2, TargetIdentity: "t", CapturePhaseRevision: "p", RequestHash: "q", ArtifactDigest: "d", ResultHash: "r"}
	contractT8Same(t, "full reference", contractT8JSON(t, full), `{"role":"lens","lens":"l","selected_order":2,"target_identity":"t","capture_phase_revision":"p","request_hash":"q","artifact_digest":"d","result_hash":"r"}`)
	contractT8Same(t, "plan", contractT8JSON(t, CompactResultReopenPlan{}), `{"lineage_id":"","revision":"","target_identity":"","quarantine_lenses":null,"removed":null,"required_maintainer_authorization":""}`)
	contractT8Same(t, "record", contractT8JSON(t, CompactResultReopenRecord{}), `{"lineage_id":"","previous_revision":"","revision":"","state":"","removed":null,"replayed":false}`)

	admitted := []CompactAdmittedRoleResult{{
		Role: CompactRoleLens, Lens: "l", SelectedOrder: 1, TargetIdentity: "t", CapturePhaseRevision: "p",
		RequestHash: "q", ArtifactDigest: "d", ResultHash: "r", Value: json.RawMessage(`{"x":1}`),
	}}
	references := compactResultReopenReferences(admitted)
	if !reflect.DeepEqual(references, []CompactResultReopenReference{{Role: CompactRoleLens, Lens: "l", SelectedOrder: 1, TargetIdentity: "t", CapturePhaseRevision: "p", RequestHash: "q", ArtifactDigest: "d", ResultHash: "r"}}) {
		t.Fatalf("references = %#v", references)
	}
	if got := compactResultReopenReferences(nil); got == nil || len(got) != 0 {
		t.Fatalf("nil removed references = %#v, want empty non-nil", got)
	}
	if !equalCompactResultReopenReferences(nil, []CompactResultReopenReference{}) ||
		equalCompactResultReopenReferences(references, nil) ||
		equalCompactResultReopenReferences(references, []CompactResultReopenReference{{Role: CompactRoleLens}}) {
		t.Fatal("equalCompactResultReopenReferences is not element-wise equality")
	}
}

func TestContractT8ReopenRequestValidation(t *testing.T) {
	valid := CompactResultReopenRequest{LineageID: "review-a", ExpectedRevision: contractT8SHA("1"), TargetIdentity: contractT8SHA("2"), Reason: "r", Actor: "a"}
	const binding = "review reopen-results requires lineage, exact revision, target identity, reason, and actor"
	cases := []struct {
		name   string
		mutate func(*CompactResultReopenRequest)
		apply  bool
		want   string
	}{
		{"valid prepare", func(*CompactResultReopenRequest) {}, false, "<nil>"},
		{"lineage first", func(r *CompactResultReopenRequest) { r.LineageID, r.Reason = "Bad", "" }, false, "lineage_id must be a canonical lowercase kebab-case identifier of at most 128 bytes"},
		{"uppercase revision", func(r *CompactResultReopenRequest) { r.ExpectedRevision = strings.ToUpper(r.ExpectedRevision) }, false, binding},
		{"target", func(r *CompactResultReopenRequest) { r.TargetIdentity = "x" }, false, binding},
		{"blank reason", func(r *CompactResultReopenRequest) { r.Reason = " \t" }, false, binding},
		{"blank actor", func(r *CompactResultReopenRequest) { r.Actor = "\n" }, false, binding},
		{"apply without authorization", func(*CompactResultReopenRequest) {}, true, "review reopen-results requires the exact maintainer authorization emitted by --prepare"},
		{"apply blank authorization", func(r *CompactResultReopenRequest) { r.MaintainerAuthorization = "  " }, true, "review reopen-results requires the exact maintainer authorization emitted by --prepare"},
		{"apply with authorization", func(r *CompactResultReopenRequest) { r.MaintainerAuthorization = "x" }, true, "<nil>"},
	}
	for _, tc := range cases {
		request := valid
		tc.mutate(&request)
		contractT8Same(t, tc.name, contractT8Err(validateCompactResultReopenRequest(request, tc.apply)), tc.want)
	}
	// Argument refusals run before any repository access.
	missing := filepath.Join(t.TempDir(), "missing")
	_, err := PrepareCompactResultReopen(context.Background(), missing, CompactResultReopenRequest{})
	contractT8Same(t, "prepare argument refusal", contractT8Err(err), "lineage_id must be a canonical lowercase kebab-case identifier of at most 128 bytes")
	_, err = ReopenCompactReviewerResults(context.Background(), missing, valid)
	contractT8Same(t, "apply argument refusal", contractT8Err(err), "review reopen-results requires the exact maintainer authorization emitted by --prepare")
}

func TestContractT8ReopenQuarantineSelectionAndEligibility(t *testing.T) {
	state := CompactState{SelectedLenses: []string{LensRisk, LensReadability, LensReliability}}
	got, err := canonicalReopenQuarantineLenses(state, []string{LensReliability, LensRisk})
	if err != nil || !reflect.DeepEqual(got, []string{LensRisk, LensReliability}) {
		t.Fatalf("canonical lenses = %v, %v", got, err)
	}
	for _, tc := range []struct {
		lenses []string
		want   string
	}{
		{nil, "review reopen-results requires at least one --quarantine-lens"},
		{[]string{" review-risk"}, `review reopen-results --quarantine-lens " review-risk" does not name one unique selected lens`},
		{[]string{LensResilience}, `review reopen-results --quarantine-lens "review-resilience" does not name one unique selected lens`},
		{[]string{LensRisk, LensRisk}, `review reopen-results --quarantine-lens "review-risk" does not name one unique selected lens`},
		{[]string{"risk"}, `review reopen-results --quarantine-lens "risk" does not name one unique selected lens`},
	} {
		_, err := canonicalReopenQuarantineLenses(state, tc.lenses)
		contractT8Same(t, fmt.Sprint(tc.lenses), contractT8Err(err), tc.want)
	}

	audit := func(selected string, lenses ...string) string {
		got, err := compactResultReopenAuditQuarantineLenses(state, CompactResultReopen{SelectedLens: selected, QuarantineLenses: lenses})
		if err != nil {
			return err.Error()
		}
		return strings.Join(got, ",")
	}
	contractT8Same(t, "audit empty", audit(""), "reviewer result reopen audit omits its quarantine selection")
	contractT8Same(t, "audit singular", audit(LensReliability), LensReliability)
	contractT8Same(t, "audit singular unknown", audit(LensResilience), `review reopen-results --quarantine-lens "review-resilience" does not name one unique selected lens`)
	contractT8Same(t, "audit mixed", audit(LensRisk, LensRisk), "reviewer result reopen audit mixes singular and set quarantine selections")
	contractT8Same(t, "audit set", audit("", LensRisk, LensReliability), "review-risk,review-reliability")
	contractT8Same(t, "audit non-canonical", audit("", LensReliability, LensRisk), "reviewer result reopen audit quarantine selection is not canonical")
	contractT8Same(t, "audit unknown", audit("", LensResilience), "reviewer result reopen audit quarantine selection is not canonical")

	snapshot := Snapshot{Identity: contractT8SHA("1"), Paths: []string{"a"}}
	base := CompactState{State: StateValidating, InitialSnapshot: snapshot, CurrentSnapshot: snapshot}
	one := 1
	check := ValidationCheck{}
	for _, tc := range []struct {
		name   string
		mutate func(*CompactState)
		want   bool
	}{
		{"validating", func(*CompactState) {}, true},
		{"correction required", func(s *CompactState) { s.State = StateCorrectionRequired }, true},
		{"correction required with fix ids", func(s *CompactState) { s.State, s.FixFindingIDs = StateCorrectionRequired, []string{"R1-a"} }, true},
		{"validating with fix ids", func(s *CompactState) { s.FixFindingIDs = []string{"R1-a"} }, false},
		{"validating with proposed lines", func(s *CompactState) { s.ProposedCorrectionLines = &one }, false},
		{"reviewing", func(s *CompactState) { s.State = StateReviewing }, false},
		{"approved", func(s *CompactState) { s.State = StateApproved }, false},
		{"escalated", func(s *CompactState) { s.State = StateEscalated }, false},
		{"moved current snapshot", func(s *CompactState) { s.CurrentSnapshot.Identity = contractT8SHA("2") }, false},
		{"correction attempt", func(s *CompactState) { s.CorrectionAttempts = []CompactCorrectionAttempt{{}} }, false},
		{"actual lines", func(s *CompactState) { s.ActualCorrectionLines = &one }, false},
		{"original criteria", func(s *CompactState) { s.OriginalCriteria = &check }, false},
		{"correction regression", func(s *CompactState) { s.CorrectionRegression = &check }, false},
		{"evidence hash", func(s *CompactState) { s.EvidenceHash = contractT8SHA("3") }, false},
	} {
		state := base
		tc.mutate(&state)
		if got := compactResultReopenStateEligible(state); got != tc.want {
			t.Errorf("eligible(%s) = %v, want %v", tc.name, got, tc.want)
		}
	}

	for _, tc := range []struct {
		provided, expected string
		want               bool
	}{
		{"", LensRisk, true}, {LensRisk, LensRisk, true}, {"risk", LensRisk, true},
		{"resilience", LensResilience, true}, {"readability", LensReadability, true}, {"reliability", LensReliability, true},
		{"risk", LensReliability, false}, {"Risk", LensRisk, false}, {"review-risk", LensReliability, false}, {"bogus", "", true},
	} {
		if got := compactProviderLensMatches(tc.provided, tc.expected); got != tc.want {
			t.Errorf("compactProviderLensMatches(%q, %q) = %v, want %v", tc.provided, tc.expected, got, tc.want)
		}
	}

	record := CompactRecord{Revision: contractT8SHA("a"), State: base}
	_, err = buildCompactResultReopenPlan("/repo", record, CompactResultReopenRequest{ExpectedRevision: contractT8SHA("b")})
	if !errors.Is(err, ErrConcurrentUpdate) {
		t.Fatalf("stale plan error %v does not match ErrConcurrentUpdate", err)
	}
	contractT8Same(t, "stale plan", contractT8Err(err), fmt.Sprintf("review transaction changed concurrently: expected compact revision %q, current %q", contractT8SHA("b"), contractT8SHA("a")))
	_, err = buildCompactResultReopenPlan("/repo", record, CompactResultReopenRequest{ExpectedRevision: contractT8SHA("a"), TargetIdentity: contractT8SHA("9")})
	contractT8Same(t, "wrong target plan", contractT8Err(err), "review reopen-results requires an uncorrected validating or correction-required authority on the exact frozen target")
}

// TestContractT8ReopenLifecycleBindsRecordRevision pins that a reopen is keyed
// by the record revision (the CAS token), not the capture-phase revision.
func TestContractT8ReopenLifecycleBindsRecordRevision(t *testing.T) {
	repo, store, state := highRiskCaptureAuthority(t, "contract-t8-reopen")
	for order := range state.SelectedLenses {
		captureCompactLens(t, store, state, order)
	}
	record := requireCompactRoleCount(t, store, len(state.SelectedLenses))
	if err := store.CaptureAdmittedRefuterResult(t.Context(), CompactAdmittedRefuterResultRequest{
		ExpectedRevision: record.State.CapturePhaseRevision, TargetIdentity: record.State.InitialSnapshot.Identity,
		RequestHash: hash("b"), Payload: []byte(`{"results":[]}`),
	}); err != nil {
		t.Fatal(err)
	}
	before := requireCompactRoleCount(t, store, len(state.SelectedLenses)+1)
	state = before.State
	view, err := state.CompactReviewView()
	if err != nil {
		t.Fatal(err)
	}
	if err := state.CompleteReview(CompactReviewInput{LensResults: view.LensResults, RefuterOutcomes: view.RefuterOutcomes}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Replace(before.Revision, "review/complete-review", state); err != nil {
		t.Fatal(err)
	}
	before, err = store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if before.Revision == before.State.CapturePhaseRevision {
		t.Fatal("fixture cannot distinguish record and capture-phase revisions")
	}
	_, root, err := reviewAuthorityRoot(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}

	request := CompactResultReopenRequest{
		LineageID: state.LineageID, ExpectedRevision: before.State.CapturePhaseRevision, TargetIdentity: state.InitialSnapshot.Identity,
		Reason: " reviewer input was wrong ", Actor: " maintainer ", QuarantineLenses: []string{LensReliability},
	}
	if _, err := PrepareCompactResultReopen(t.Context(), repo, request); !errors.Is(err, ErrConcurrentUpdate) {
		t.Fatalf("prepare keyed by capture phase = %v, want ErrConcurrentUpdate", err)
	}
	request.ExpectedRevision = before.Revision
	plan, err := PrepareCompactResultReopen(t.Context(), repo, request)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Revision != before.Revision || plan.LineageID != state.LineageID || plan.TargetIdentity != state.InitialSnapshot.Identity ||
		!reflect.DeepEqual(plan.QuarantineLenses, []string{LensReliability}) || len(plan.Removed) != 2 ||
		plan.Removed[0].Role != CompactRoleLens || plan.Removed[0].Lens != LensReliability || plan.Removed[0].SelectedOrder != 3 ||
		plan.Removed[1].Role != CompactRoleRefuter || plan.Removed[1].RequestHash != hash("b") {
		t.Fatalf("plan = %#v", plan)
	}
	contractT8Same(t, "required authorization", plan.RequiredMaintainerAuthorization, CompactResultReopenAuthorization(root, request, plan.QuarantineLenses, plan.Removed))
	if after, err := store.Load(); err != nil || after.Revision != before.Revision {
		t.Fatalf("prepare mutated authority: %v", err)
	}

	request.MaintainerAuthorization = plan.RequiredMaintainerAuthorization + "x"
	_, err = ReopenCompactReviewerResults(t.Context(), repo, request)
	contractT8Same(t, "wrong authorization", contractT8Err(err), "review reopen-results requires the exact maintainer authorization binding emitted by --prepare (schema lsh.review-result-reopen-authorization/v1)")

	request.MaintainerAuthorization = plan.RequiredMaintainerAuthorization
	request.ReopenedAt = time.Date(2026, 1, 2, 3, 4, 5, 0, time.FixedZone("plus-one", 3600))
	reopened, err := ReopenCompactReviewerResults(t.Context(), repo, request)
	if err != nil {
		t.Fatal(err)
	}
	after, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if reopened.LineageID != state.LineageID || reopened.PreviousRevision != before.Revision || reopened.Revision != after.Revision ||
		reopened.State != StateReviewing || reopened.Replayed || !reflect.DeepEqual(reopened.Removed, plan.Removed) {
		t.Fatalf("reopen record = %#v", reopened)
	}
	audits := after.State.ResultReopens
	if len(audits) != 1 {
		t.Fatalf("audits = %#v", audits)
	}
	audit := audits[0]
	if audit.PreviousRevision != before.Revision || audit.TargetIdentity != state.InitialSnapshot.Identity || audit.SelectedLens != "" ||
		!reflect.DeepEqual(audit.QuarantineLenses, []string{LensReliability}) || !reflect.DeepEqual(audit.Removed, plan.Removed) ||
		audit.Reason != "reviewer input was wrong" || audit.Actor != "maintainer" ||
		!audit.ReopenedAt.Equal(request.ReopenedAt) || audit.ReopenedAt.Location() != time.UTC ||
		audit.MaintainerAuthorization != plan.RequiredMaintainerAuthorization {
		t.Fatalf("audit = %#v", audit)
	}
	if after.State.State != StateReviewing || after.State.CapturePhaseRevision == before.State.CapturePhaseRevision {
		t.Fatalf("reopen did not advance the capture phase: %#v", after.State)
	}

	replayed, err := ReopenCompactReviewerResults(t.Context(), repo, request)
	if err != nil || !replayed.Replayed || replayed.Revision != after.Revision || replayed.PreviousRevision != before.Revision ||
		replayed.State != after.State.State || replayed.LineageID != state.LineageID || !reflect.DeepEqual(replayed.Removed, plan.Removed) {
		t.Fatalf("replay = %#v, %v", replayed, err)
	}
	// A different timestamp does not break the replay match.
	request.ReopenedAt = time.Time{}
	if replayed, err := ReopenCompactReviewerResults(t.Context(), repo, request); err != nil || !replayed.Replayed {
		t.Fatalf("replay with another timestamp = %#v, %v", replayed, err)
	}
}

func contractT8References() []CompactRecoveredEvidenceReference {
	return []CompactRecoveredEvidenceReference{
		{Role: CompactRoleLens, Lens: LensRisk, SelectedOrder: 0, TargetIdentity: contractT8SHA("1"), CapturePhaseRevision: contractT8SHA("2"), ArtifactDigest: contractT8SHA("3")},
		{Role: CompactRoleLens, Lens: LensReliability, SelectedOrder: 1, TargetIdentity: contractT8SHA("1"), CapturePhaseRevision: contractT8SHA("2"), ArtifactDigest: contractT8SHA("4")},
		{Role: CompactRoleRefuter, TargetIdentity: contractT8SHA("1"), CapturePhaseRevision: contractT8SHA("2"), RequestHash: contractT8SHA("5"), ArtifactDigest: contractT8SHA("6")},
		{Role: CompactRoleTargetedValidator, TargetIdentity: contractT8SHA("7"), CapturePhaseRevision: contractT8SHA("2"), RequestHash: contractT8SHA("8"), ArtifactDigest: contractT8SHA("9")},
	}
}

func TestContractT8RecoveredEvidenceReferenceShape(t *testing.T) {
	lenses := []string{LensRisk, LensReliability}
	if err := validateCompactRecoveredEvidenceReferenceShape(lenses, contractT8References()); err != nil {
		t.Fatalf("valid references refused: %v", err)
	}
	withoutRefuter := slices.Delete(contractT8References(), 2, 3)
	if err := validateCompactRecoveredEvidenceReferenceShape(lenses, withoutRefuter); err != nil {
		t.Fatalf("references without a refuter refused: %v", err)
	}
	cases := []struct {
		name   string
		mutate func([]CompactRecoveredEvidenceReference) []CompactRecoveredEvidenceReference
		want   string
	}{
		{"unsupported role", func(r []CompactRecoveredEvidenceReference) []CompactRecoveredEvidenceReference {
			r[2].Role = "verifier"
			return r
		}, "recovered evidence reference has an unsupported role"},
		{"validator before refuter", func(r []CompactRecoveredEvidenceReference) []CompactRecoveredEvidenceReference {
			r[2], r[3] = r[3], r[2]
			return r
		}, "recovered evidence references are not canonically ordered"},
		{"lens orders descending", func(r []CompactRecoveredEvidenceReference) []CompactRecoveredEvidenceReference {
			r[0], r[1] = r[1], r[0]
			return r
		}, "recovered evidence references are not canonically ordered"},
		{"repeated lens order", func(r []CompactRecoveredEvidenceReference) []CompactRecoveredEvidenceReference {
			r[1] = r[0]
			return r
		}, "recovered evidence references are not canonically ordered"},
		{"invalid target", func(r []CompactRecoveredEvidenceReference) []CompactRecoveredEvidenceReference {
			r[0].TargetIdentity = "x"
			return r
		}, "recovered evidence reference binding is invalid"},
		{"invalid request hash", func(r []CompactRecoveredEvidenceReference) []CompactRecoveredEvidenceReference {
			r[2].RequestHash = "x"
			return r
		}, "recovered evidence reference binding is invalid"},
		{"lens with request hash", func(r []CompactRecoveredEvidenceReference) []CompactRecoveredEvidenceReference {
			r[0].RequestHash = contractT8SHA("e")
			return r
		}, "recovered evidence lens reference is invalid"},
		{"lens name for another order", func(r []CompactRecoveredEvidenceReference) []CompactRecoveredEvidenceReference {
			r[1].Lens = LensRisk
			return r
		}, "recovered evidence lens reference is invalid"},
		{"lens order out of range", func(r []CompactRecoveredEvidenceReference) []CompactRecoveredEvidenceReference {
			r[1].SelectedOrder = 2
			return r
		}, "recovered evidence lens reference is invalid"},
		{"refuter with lens", func(r []CompactRecoveredEvidenceReference) []CompactRecoveredEvidenceReference {
			r[2].Lens = LensRisk
			return r
		}, "recovered evidence non-lens reference is invalid"},
		{"validator without request", func(r []CompactRecoveredEvidenceReference) []CompactRecoveredEvidenceReference {
			r[3].RequestHash = ""
			return r
		}, "recovered evidence non-lens reference is invalid"},
		{"repeated refuter tuple", func(r []CompactRecoveredEvidenceReference) []CompactRecoveredEvidenceReference {
			dup := r[2]
			dup.ArtifactDigest = contractT8SHA("f")
			return append(r[:3], dup, r[3])
		}, "recovered evidence reference repeats an admitted role tuple"},
		{"missing lens", func(r []CompactRecoveredEvidenceReference) []CompactRecoveredEvidenceReference {
			return r[1:]
		}, "recovered evidence references do not cover the review and targeted validator"},
		{"two validators", func(r []CompactRecoveredEvidenceReference) []CompactRecoveredEvidenceReference {
			second := r[3]
			second.RequestHash = contractT8SHA("e")
			return append(r, second)
		}, "recovered evidence references do not cover the review and targeted validator"},
		{"empty", func([]CompactRecoveredEvidenceReference) []CompactRecoveredEvidenceReference { return nil }, "recovered evidence references do not cover the review and targeted validator"},
	}
	for _, tc := range cases {
		contractT8Same(t, tc.name, contractT8Err(validateCompactRecoveredEvidenceReferenceShape(lenses, tc.mutate(contractT8References()))), tc.want)
	}
}

func TestContractT8RecoveredEvidencePredicates(t *testing.T) {
	admitted := CompactAdmittedRoleResult{
		Role: CompactRoleLens, Lens: LensRisk, TargetIdentity: contractT8SHA("1"), CapturePhaseRevision: contractT8SHA("2"),
		ArtifactDigest: contractT8SHA("3"), ResultHash: contractT8SHA("4"), Value: json.RawMessage(`{}`),
	}
	state := CompactState{AdmittedRoleResults: []CompactAdmittedRoleResult{admitted}}
	references := compactRecoveredEvidenceReferences(state)
	if !reflect.DeepEqual(references, []CompactRecoveredEvidenceReference{{Role: CompactRoleLens, Lens: LensRisk, TargetIdentity: contractT8SHA("1"), CapturePhaseRevision: contractT8SHA("2"), ArtifactDigest: contractT8SHA("3")}}) {
		t.Fatalf("references = %#v", references)
	}
	if got := compactRecoveredEvidenceReferences(CompactState{}); got == nil || len(got) != 0 {
		t.Fatalf("empty references = %#v", got)
	}
	if state.IsAccountingOnlyAdmittedRoleResult(admitted) || !compactAdmittedRoleResultCanSatisfyActiveCapture(state, admitted) {
		t.Fatal("a state without recovery evidence treated a value as accounting-only")
	}
	state.Recovery = &CompactRecoveryProvenance{}
	if state.IsAccountingOnlyAdmittedRoleResult(admitted) {
		t.Fatal("recovery without evidence treated a value as accounting-only")
	}
	state.Recovery.Evidence = &CompactRecoveredEvidence{AdmittedRoleReferences: references}
	if !state.IsAccountingOnlyAdmittedRoleResult(admitted) || compactAdmittedRoleResultCanSatisfyActiveCapture(state, admitted) {
		t.Fatal("referenced value is not accounting-only")
	}
	// ResultHash and Value are not part of the match.
	changed := admitted
	changed.ResultHash, changed.Value = contractT8SHA("e"), nil
	if !state.IsAccountingOnlyAdmittedRoleResult(changed) {
		t.Fatal("result hash or value took part in the accounting-only match")
	}
	for name, mutate := range map[string]func(*CompactAdmittedRoleResult){
		"role":   func(a *CompactAdmittedRoleResult) { a.Role = CompactRoleRefuter },
		"lens":   func(a *CompactAdmittedRoleResult) { a.Lens = LensReliability },
		"order":  func(a *CompactAdmittedRoleResult) { a.SelectedOrder = 1 },
		"target": func(a *CompactAdmittedRoleResult) { a.TargetIdentity = contractT8SHA("e") },
		"phase":  func(a *CompactAdmittedRoleResult) { a.CapturePhaseRevision = contractT8SHA("e") },
		"req":    func(a *CompactAdmittedRoleResult) { a.RequestHash = contractT8SHA("e") },
		"digest": func(a *CompactAdmittedRoleResult) { a.ArtifactDigest = contractT8SHA("e") },
	} {
		value := admitted
		mutate(&value)
		if state.IsAccountingOnlyAdmittedRoleResult(value) {
			t.Errorf("a value differing in %s matched a recovered reference", name)
		}
	}

	scope := CompactState{
		PolicyHash: "p", RiskLevel: RiskHigh, SelectedLenses: []string{LensRisk}, GenesisPaths: []string{"a"},
		InitialSnapshot: Snapshot{Projection: ProjectionWorkspace, IntendedUntracked: []string{"u"}},
		CurrentSnapshot: Snapshot{CandidateTree: tree("c")},
	}
	successor := CompactState{
		PolicyHash: "p", RiskLevel: RiskHigh, SelectedLenses: []string{LensRisk}, GenesisPaths: []string{"a"},
		InitialSnapshot: Snapshot{Projection: ProjectionWorkspace, IntendedUntracked: []string{"u"}, CandidateTree: tree("c")},
	}
	if !compactRecoveredEvidenceScopeMatches(scope, successor) {
		t.Fatal("matching scope refused")
	}
	successor.InitialSnapshot.Projection = ""
	if compactRecoveredEvidenceScopeMatches(scope, successor) {
		t.Fatal("scope match normalized an empty projection")
	}
	if compactAccountingOnlyEscalation(CompactState{State: StateValidating}) || compactAccountingOnlyEscalation(CompactState{State: StateEscalated}) {
		t.Fatal("non-accounting state recognized as accounting-only escalation")
	}
	_, ok, err := deriveCompactRecoveredEvidence(context.Background(), filepath.Join(t.TempDir(), "missing"), CompactStore{}, CompactRecord{}, CompactState{})
	if ok || err != nil {
		t.Fatalf("ineligible derivation = %v, %v; want silent not-applicable", ok, err)
	}
	contractT8Same(t, "ineligible edge", contractT8Err(validateCompactRecoveredEvidenceEdge(CompactRecord{}, CompactState{})), "recovered evidence is not eligible for this predecessor and successor")
}

func TestContractT8RecoveredEvidenceRebuildBindsCapturePhase(t *testing.T) {
	predecessor, evidence, request := accountingRecoveryReferenceFixture(t)
	if !compactAccountingOnlyEscalation(predecessor) {
		t.Fatal("fixture is not an accounting-only escalation")
	}
	rebuilt, err := rebuildCompactRecoveredTargetedValidationRequest(predecessor, evidence)
	if err != nil {
		t.Fatal(err)
	}
	if rebuilt.RequestHash != request.RequestHash || rebuilt.ExpectedRevision != predecessor.CapturePhaseRevision {
		t.Fatalf("rebuilt request = %#v", rebuilt)
	}

	stale := cloneCompactRecoveredEvidence(evidence)
	stale.PredecessorTargetIdentity = contractT8SHA("e")
	contractT8Same(t, "wrong predecessor target", contractT8Err(validateCompactRecoveredEvidenceReferences(predecessor, stale)), "recovered evidence does not reference every admitted predecessor result")
	stale = cloneCompactRecoveredEvidence(evidence)
	stale.AdmittedRoleReferences = stale.AdmittedRoleReferences[:len(stale.AdmittedRoleReferences)-1]
	contractT8Same(t, "missing reference", contractT8Err(validateCompactRecoveredEvidenceReferences(predecessor, stale)), "recovered evidence does not reference every admitted predecessor result")
	stale = cloneCompactRecoveredEvidence(evidence)
	stale.AdmittedRoleReferences[0].ArtifactDigest = contractT8SHA("e")
	contractT8Same(t, "stale digest", contractT8Err(validateCompactRecoveredEvidenceReferences(predecessor, stale)), "recovered evidence reference is stale, unordered, duplicated, or unknown")
	invalid := predecessor
	invalid.LineageID = "Bad"
	contractT8Same(t, "invalid predecessor", contractT8Err(validateCompactRecoveredEvidenceReferences(invalid, evidence)), "recovered evidence predecessor is invalid")

	moved := predecessor
	moved.AdmittedRoleResults = cloneCompactAdmittedRoleResults(predecessor.AdmittedRoleResults)
	moved.CapturePhaseRevision = contractT8SHA("e")
	for index := range moved.AdmittedRoleResults {
		moved.AdmittedRoleResults[index].CapturePhaseRevision = contractT8SHA("e")
	}
	movedEvidence := cloneCompactRecoveredEvidence(evidence)
	movedEvidence.AdmittedRoleReferences = compactRecoveredEvidenceReferences(moved)
	if _, err := rebuildCompactRecoveredTargetedValidationRequest(moved, movedEvidence); err == nil {
		t.Fatal("rebuild accepted a request whose capture phase no longer derives the admitted request hash")
	}

	successor := predecessor
	successor.Recovery = &CompactRecoveryProvenance{}
	successor.AdmittedRoleResults = nil
	successor.CorrectionAttempts = []CompactCorrectionAttempt{{}}
	successor.CumulativeCorrectionLines, successor.EvidenceHash = 9, contractT8SHA("e")
	importCompactRecoveredEvidence(&successor, predecessor, evidence)
	attempt := predecessor.CorrectionAttempts[0]
	if successor.State != StateValidating || !snapshotsEqual(successor.CurrentSnapshot, successor.InitialSnapshot) ||
		!reflect.DeepEqual(successor.AdmittedRoleResults, predecessor.AdmittedRoleResults) ||
		*successor.ProposedCorrectionLines != attempt.ProposedLines || *successor.ActualCorrectionLines != evidence.NativeCorrectionLines ||
		successor.FixDeltaHash != attempt.FixDeltaHash || *successor.OriginalCriteria != attempt.OriginalCriteria ||
		*successor.CorrectionRegression != attempt.CorrectionRegression || successor.EvidenceHash != "" ||
		successor.CorrectionAttempts != nil || successor.CumulativeCorrectionLines != 0 ||
		!reflect.DeepEqual(*successor.Recovery.Evidence, evidence) || !equalStrings(successor.FixFindingIDs, predecessor.FixFindingIDs) {
		t.Fatalf("imported successor = %#v", successor)
	}
	for _, admitted := range successor.AdmittedRoleResults {
		if !successor.IsAccountingOnlyAdmittedRoleResult(admitted) {
			t.Fatalf("imported value %#v is an active capture slot", admitted)
		}
	}
	if err := validateCompactRecoveredEvidenceReferencesInSuccessor(successor, evidence); err != nil {
		t.Fatalf("imported successor references: %v", err)
	}
	short := successor
	short.AdmittedRoleResults = successor.AdmittedRoleResults[1:]
	contractT8Same(t, "successor count", contractT8Err(validateCompactRecoveredEvidenceReferencesInSuccessor(short, evidence)), "recovered evidence does not retain exactly one admitted entry per reference")
}

func TestContractT8TargetRelationEdges(t *testing.T) {
	for _, tc := range []struct {
		genesis, live []string
		want          compactPathSetRelation
	}{
		{[]string{"a", "b"}, []string{"a", "b"}, compactPathsSame},
		{[]string{}, []string{}, compactPathsSame},
		{nil, []string{}, compactPathsSame},
		{[]string{"a", "b"}, []string{"a"}, compactPathsContraction},
		{[]string{"a", "b"}, []string{}, compactPathsDisjoint},
		{[]string{"a"}, []string{"a", "b"}, compactPathsOverlap},
		{[]string{"a", "b"}, []string{"b", "c"}, compactPathsOverlap},
		{[]string{"a"}, []string{"b"}, compactPathsDisjoint},
		{[]string{}, []string{"a"}, compactPathsDisjoint},
		{[]string{"b", "a"}, []string{"a"}, compactPathsInvalid},
		{[]string{"a"}, []string{"b", "a"}, compactPathsInvalid},
		{[]string{"a", "a"}, []string{"a"}, compactPathsInvalid},
		{[]string{"./a"}, []string{"a"}, compactPathsInvalid},
	} {
		if got := classifyCompactPathSetRelation(tc.genesis, tc.live); got != tc.want {
			t.Errorf("path relation(%v, %v) = %q, want %q", tc.genesis, tc.live, got, tc.want)
		}
	}

	frozen := Snapshot{Kind: TargetCurrentChanges, BaseTree: tree("1"), CandidateTree: tree("2"), Paths: []string{"a"}}
	live := func(kind TargetKind, projection Projection, baseTree, candidateTree string, paths ...string) Snapshot {
		return Snapshot{Kind: kind, Projection: projection, BaseTree: baseTree, CandidateTree: candidateTree, Paths: paths}
	}
	explicit := compactTargetRelationEvidence{ExplicitScopeChange: true}
	for _, tc := range []struct {
		name     string
		live     Snapshot
		evidence compactTargetRelationEvidence
		want     compactTargetRelation
	}{
		{"empty projection is workspace", live(TargetCurrentChanges, ProjectionWorkspace, tree("1"), tree("2"), "a"), compactTargetRelationEvidence{}, compactTargetRelation{compactTargetSame, compactPathsSame}},
		{"current changes to base diff", live(TargetBaseDiff, "", tree("1"), tree("2"), "a"), compactTargetRelationEvidence{}, compactTargetRelation{compactTargetSame, compactPathsSame}},
		{"incompatible kind", live(TargetExactRevision, "", tree("1"), tree("2"), "a"), compactTargetRelationEvidence{}, compactTargetRelation{compactTargetUnsafe, compactPathsSame}},
		{"incompatible kind without substantive change", live(TargetExactRevision, "", tree("1"), tree("2"), "a"), explicit, compactTargetRelation{compactTargetUnsafe, compactPathsSame}},
		{"incompatible kind with substantive change", live(TargetExactRevision, "", tree("1"), tree("3"), "a"), explicit, compactTargetRelation{compactTargetChangedScope, compactPathsSame}},
		{"same candidate disjoint paths", live(TargetCurrentChanges, "", tree("1"), tree("2"), "b"), compactTargetRelationEvidence{}, compactTargetRelation{compactTargetChangedScope, compactPathsDisjoint}},
		{"disjoint new candidate", live(TargetCurrentChanges, "", tree("1"), tree("3"), "b"), compactTargetRelationEvidence{}, compactTargetRelation{compactTargetUnsafe, compactPathsDisjoint}},
		{"explicit disjoint new candidate", live(TargetCurrentChanges, "", tree("1"), tree("3"), "b"), explicit, compactTargetRelation{compactTargetChangedScope, compactPathsDisjoint}},
		{"non-canonical live paths", live(TargetCurrentChanges, "", tree("1"), tree("2"), "b", "a"), explicit, compactTargetRelation{compactTargetUnsafe, compactPathsInvalid}},
	} {
		got := classifyCompactTargetRelation(frozen, tc.live, frozen.Paths, tc.evidence)
		if got != tc.want {
			t.Errorf("%s: relation = %#v, want %#v", tc.name, got, tc.want)
		}
	}
}

func TestContractT8UnachievableLensBindsCapturePhase(t *testing.T) {
	var nilContext context.Context
	store := CompactStore{}
	request := CompactUnachievableLensAttemptRequest{}
	_, err := store.RecordUnachievableLensAttempt(nilContext, request)
	contractT8Same(t, "record nil context", contractT8Err(err), "unachievable lens attempt context is nil")
	_, err = store.WithdrawUnachievableLensAttempt(nilContext, CompactUnachievableLensWithdrawalRequest{})
	contractT8Same(t, "withdraw nil context", contractT8Err(err), "unachievable lens withdrawal context is nil")
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := store.RecordUnachievableLensAttempt(cancelled, request); !errors.Is(err, context.Canceled) {
		t.Fatalf("record cancelled = %v", err)
	}
	if _, err := store.WithdrawUnachievableLensAttempt(cancelled, CompactUnachievableLensWithdrawalRequest{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("withdraw cancelled = %v", err)
	}
	valid := CompactUnachievableLensAttemptRequest{ExpectedRevision: contractT8SHA("1"), TargetIdentity: contractT8SHA("2"), Lens: LensRisk, SubjectHash: contractT8SHA("3"), Reason: "r"}
	for name, mutate := range map[string]func(*CompactUnachievableLensAttemptRequest){
		"negative order": func(r *CompactUnachievableLensAttemptRequest) { r.SelectedOrder = -1 },
		"blank lens":     func(r *CompactUnachievableLensAttemptRequest) { r.Lens = " " },
		"revision":       func(r *CompactUnachievableLensAttemptRequest) { r.ExpectedRevision = "x" },
		"target":         func(r *CompactUnachievableLensAttemptRequest) { r.TargetIdentity = "x" },
		"subject":        func(r *CompactUnachievableLensAttemptRequest) { r.SubjectHash = "x" },
		"blank reason":   func(r *CompactUnachievableLensAttemptRequest) { r.Reason = "\t" },
	} {
		value := valid
		mutate(&value)
		_, err := store.RecordUnachievableLensAttempt(context.Background(), value)
		contractT8Same(t, name, contractT8Err(err), "unachievable lens attempt requires a valid binding and reason")
	}
	_, err = store.WithdrawUnachievableLensAttempt(context.Background(), CompactUnachievableLensWithdrawalRequest{ExpectedRevision: contractT8SHA("1"), TargetIdentity: contractT8SHA("2")})
	contractT8Same(t, "withdraw binding", contractT8Err(err), "unachievable lens withdrawal requires a valid binding")

	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "tracked.txt", "candidate\n")
	state, live := startReviewingCompactAuthority(t, repo, newUnachievableLensFixtureState(t, repo, "contract-t8-unachievable"))
	before, err := live.Load()
	if err != nil {
		t.Fatal(err)
	}
	if before.Revision == state.CapturePhaseRevision {
		t.Fatal("fixture cannot distinguish record and capture-phase revisions")
	}
	const mismatch = "unachievable lens attempt does not match the current reviewing authority; refresh the binding with lsh review status --cwd <repo> --contract lsh.review-integration/v2 --next-transition"
	bound := CompactUnachievableLensAttemptRequest{
		ExpectedRevision: before.Revision, TargetIdentity: state.InitialSnapshot.Identity, Lens: state.SelectedLenses[1],
		SelectedOrder: 1, SubjectHash: contractT8SHA("a"), Reason: "  relay_bound ", Detail: "  42s \n",
	}
	_, err = live.RecordUnachievableLensAttempt(context.Background(), bound)
	contractT8Same(t, "record revision as binding", contractT8Err(err), mismatch)
	bound.ExpectedRevision = state.CapturePhaseRevision
	for name, mutate := range map[string]func(*CompactUnachievableLensAttemptRequest){
		"order out of range": func(r *CompactUnachievableLensAttemptRequest) { r.SelectedOrder = len(state.SelectedLenses) },
		"lens for order":     func(r *CompactUnachievableLensAttemptRequest) { r.Lens = state.SelectedLenses[0] },
		"target":             func(r *CompactUnachievableLensAttemptRequest) { r.TargetIdentity = contractT8SHA("f") },
	} {
		value := bound
		mutate(&value)
		_, err := live.RecordUnachievableLensAttempt(context.Background(), value)
		contractT8Same(t, name, contractT8Err(err), mismatch)
	}
	recorded, err := live.RecordUnachievableLensAttempt(context.Background(), bound)
	if err != nil || !recorded {
		t.Fatalf("record = %v, %v", recorded, err)
	}
	after, err := live.Load()
	if err != nil {
		t.Fatal(err)
	}
	if after.Revision == before.Revision || after.State.CapturePhaseRevision != before.State.CapturePhaseRevision {
		t.Fatalf("record changed revisions: record %s -> %s, phase %s -> %s", before.Revision, after.Revision, before.State.CapturePhaseRevision, after.State.CapturePhaseRevision)
	}
	want := []CompactUnachievableLensAttempt{{
		CapturePhaseRevision: state.CapturePhaseRevision, TargetIdentity: state.InitialSnapshot.Identity, Lens: state.SelectedLenses[1],
		SelectedOrder: 1, SubjectHash: contractT8SHA("a"), Reason: "relay_bound", Detail: "42s",
	}}
	if !reflect.DeepEqual(after.State.UnachievableLensAttempts, want) {
		t.Fatalf("attempts = %#v", after.State.UnachievableLensAttempts)
	}
	// The replay comparison uses the untrimmed detail of the request against
	// the trimmed stored detail, so a padded detail never replays.
	_, err = live.RecordUnachievableLensAttempt(context.Background(), bound)
	contractT8Same(t, "padded detail replay", contractT8Err(err), "a different unachievable declaration already exists for this lens slot; refresh the negotiated collection with lsh review status --cwd <repo> --contract lsh.review-integration/v2 --next-transition")
	exact := bound
	exact.Reason, exact.Detail = "relay_bound", "42s"
	if recorded, err := live.RecordUnachievableLensAttempt(context.Background(), exact); err != nil || recorded {
		t.Fatalf("exact replay = %v, %v", recorded, err)
	}
	padded := exact
	padded.Reason = " relay_bound\n"
	if recorded, err := live.RecordUnachievableLensAttempt(context.Background(), padded); err != nil || recorded {
		t.Fatalf("replay with a padded reason = %v, %v", recorded, err)
	}
	if replayed, err := live.Load(); err != nil || replayed.Revision != after.Revision {
		t.Fatalf("replay mutated authority: %v", err)
	}

	withdrawal := CompactUnachievableLensWithdrawalRequest{ExpectedRevision: after.Revision, TargetIdentity: state.InitialSnapshot.Identity, SubjectHash: contractT8SHA("a")}
	_, err = live.WithdrawUnachievableLensAttempt(context.Background(), withdrawal)
	contractT8Same(t, "withdraw by record revision", contractT8Err(err), "unachievable lens withdrawal does not match the current reviewing authority; refresh the binding with lsh review status --cwd <repo> --contract lsh.review-integration/v2 --next-transition")
	withdrawal.ExpectedRevision = state.CapturePhaseRevision
	unknown := withdrawal
	unknown.SubjectHash = contractT8SHA("b")
	if removed, err := live.WithdrawUnachievableLensAttempt(context.Background(), unknown); err != nil || removed {
		t.Fatalf("unknown withdrawal = %v, %v", removed, err)
	}
	removed, err := live.WithdrawUnachievableLensAttempt(context.Background(), withdrawal)
	if err != nil || !removed {
		t.Fatalf("withdraw = %v, %v", removed, err)
	}
	final, err := live.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(final.State.UnachievableLensAttempts) != 0 || final.Revision == after.Revision || final.State.CapturePhaseRevision != state.CapturePhaseRevision {
		t.Fatalf("withdrawal result: %#v", final)
	}
}

func TestContractT8TerminalConsumptionFormat(t *testing.T) {
	contractT8Same(t, "repository digest", compactTerminalRepository("/r"), "sha256:"+contractT8Plain("/r"))
	contractT8Same(t, "repository literal", compactTerminalRepository("/r"), "sha256:6588117f7b5162325520a43670f6b2f80d50e9aa09f820f57274904a22ddfaf2")
	key := contractT8Plain("sha256:" + contractT8Plain("/r") + "\n" + contractT8SHA("a"))
	contractT8Same(t, "path", compactTerminalConsumptionPath("/b", "/r", contractT8SHA("a")), "/b/terminal-consumption/v1/"+key+".json")
	contractT8Same(t, "path literal", compactTerminalConsumptionPath("/b", "/r", contractT8SHA("a")), "/b/terminal-consumption/v1/5a1e845fbeb883a047207e9dfb7524cef0f8bf581168e2fb7f4f9c19175e7c78.json")

	base := t.TempDir()
	record := CompactRecord{Revision: contractT8SHA("9"), State: CompactState{
		LineageID: "review-a", CurrentSnapshot: Snapshot{Identity: contractT8SHA("c")}, InitialSnapshot: Snapshot{Identity: contractT8SHA("d")},
	}}
	if err := prepareCompactTerminalConsumption(base, "/r", record); err != nil {
		t.Fatal(err)
	}
	path := compactTerminalConsumptionPath(base, "/r", contractT8SHA("c"))
	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	contractT8Same(t, "payload", string(payload), `{"schema":"lsh.review-terminal-consumption/v1","repository":"`+compactTerminalRepository("/r")+`","target":"`+contractT8SHA("c")+`","lineage":"review-a"}`)
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o644 {
		t.Fatalf("payload mode = %v, %v", info, err)
	}
	if consumed, err := compactTargetConsumedAtRoot(base, "/r", contractT8SHA("c")); err != nil || !consumed {
		t.Fatalf("consumed = %v, %v", consumed, err)
	}
}

func TestContractT8TerminalConsumptionReader(t *testing.T) {
	const root = "/repo"
	target := contractT8SHA("c")
	const invalid = "invalid terminal consumption evidence"
	const foreign = "terminal consumption evidence does not bind this repository and target"
	fact := func(schema, repository, tgt, lineage string) string {
		return fmt.Sprintf(`{"schema":%q,"repository":%q,"target":%q,"lineage":%q}`, schema, repository, tgt, lineage)
	}
	good := fact(compactTerminalConsumptionSchema, compactTerminalRepository(root), target, "review-a")
	cases := []struct {
		name  string
		setup func(t *testing.T, base, path string)
		want  string
	}{
		{"missing", func(*testing.T, string, string) {}, "false <nil>"},
		{"consumed", func(t *testing.T, _, path string) { contractT8Write(t, path, good) }, "true <nil>"},
		{"unknown fields accepted", func(t *testing.T, _, path string) {
			contractT8Write(t, path, strings.TrimSuffix(good, "}")+`,"extra":1}`)
		}, "true <nil>"},
		{"exactly 4096 bytes", func(t *testing.T, _, path string) { contractT8Write(t, path, good+strings.Repeat(" ", 4096-len(good))) }, "true <nil>"},
		{"4097 bytes", func(t *testing.T, _, path string) { contractT8Write(t, path, good+strings.Repeat(" ", 4097-len(good))) }, "false " + invalid},
		{"directory", func(t *testing.T, _, path string) {
			if err := os.MkdirAll(path, 0o755); err != nil {
				t.Fatal(err)
			}
		}, "false " + invalid},
		{"symlink", func(t *testing.T, base, path string) {
			contractT8Write(t, filepath.Join(base, "real.json"), good)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join(base, "real.json"), path); err != nil {
				t.Fatal(err)
			}
		}, "false " + invalid},
		{"not json", func(t *testing.T, _, path string) { contractT8Write(t, path, "{") }, "false " + foreign},
		{"schema", func(t *testing.T, _, path string) {
			contractT8Write(t, path, fact("lsh.review-terminal-consumption/v2", compactTerminalRepository(root), target, "review-a"))
		}, "false " + foreign},
		{"repository", func(t *testing.T, _, path string) {
			contractT8Write(t, path, fact(compactTerminalConsumptionSchema, compactTerminalRepository("/other"), target, "review-a"))
		}, "false " + foreign},
		{"target", func(t *testing.T, _, path string) {
			contractT8Write(t, path, fact(compactTerminalConsumptionSchema, compactTerminalRepository(root), contractT8SHA("d"), "review-a"))
		}, "false " + foreign},
		{"lineage", func(t *testing.T, _, path string) {
			contractT8Write(t, path, fact(compactTerminalConsumptionSchema, compactTerminalRepository(root), target, "Review"))
		}, "false " + foreign},
		{"live lineage directory", func(t *testing.T, base, path string) {
			contractT8Write(t, path, good)
			if err := os.MkdirAll(filepath.Join(base, "v2", "review-a"), 0o755); err != nil {
				t.Fatal(err)
			}
		}, "false <nil>"},
		{"live lineage file", func(t *testing.T, base, path string) {
			contractT8Write(t, path, good)
			contractT8Write(t, filepath.Join(base, "v2", "review-a"), "")
		}, "false <nil>"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			base := t.TempDir()
			path := compactTerminalConsumptionPath(base, root, target)
			tc.setup(t, base, path)
			consumed, err := compactTargetConsumedAtRoot(base, root, target)
			contractT8Same(t, tc.name, fmt.Sprintf("%v %s", consumed, contractT8Err(err)), tc.want)
		})
	}
	t.Run("lineage lookup error", func(t *testing.T) {
		base := t.TempDir()
		contractT8Write(t, compactTerminalConsumptionPath(base, root, target), good)
		contractT8Write(t, filepath.Join(base, "v2"), "blocking file")
		consumed, err := compactTargetConsumedAtRoot(base, root, target)
		if consumed || err == nil || err.Error() == foreign {
			t.Fatalf("lineage lookup error = %v, %v", consumed, err)
		}
	})
	_, err := CompactTargetConsumed(context.Background(), filepath.Join(t.TempDir(), "missing"), "sha256:ABC")
	contractT8Same(t, "invalid target", contractT8Err(err), "terminal consumption requires a canonical target identity")
}

func contractT8Write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func contractT8SwapRandom(t *testing.T, reader io.Reader) {
	t.Helper()
	previous := compactAcknowledgementRandomReader
	compactAcknowledgementRandomReader = reader
	t.Cleanup(func() { compactAcknowledgementRandomReader = previous })
}

func TestContractT8AcknowledgementToken(t *testing.T) {
	lower := strings.Repeat("0a", 32)
	for _, tc := range []struct {
		token string
		want  bool
	}{
		{lower, true},
		{strings.ToUpper(lower), false},
		{lower[:63], false},
		{lower + "0", false},
		{strings.Repeat("zz", 32), false},
		{"", false},
	} {
		if got := validCompactAcknowledgementToken(tc.token); got != tc.want {
			t.Errorf("validCompactAcknowledgementToken(%q) = %v, want %v", tc.token, got, tc.want)
		}
	}
	contractT8SwapRandom(t, contractT8Reader{})
	token, err := newCompactApprovedAcknowledgementToken()
	contractT8Same(t, "deterministic token", token+" "+contractT8Err(err), "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f <nil>")
	compactAcknowledgementRandomReader = contractT8Reader{fail: true}
	_, err = newCompactApprovedAcknowledgementToken()
	contractT8Same(t, "random failure", contractT8Err(err), "read approved acknowledgement randomness: entropy unavailable")
	compactAcknowledgementRandomReader = bytes.NewReader(make([]byte, 31))
	_, err = newCompactApprovedAcknowledgementToken()
	contractT8Same(t, "short random", contractT8Err(err), "read approved acknowledgement randomness: unexpected EOF")

	record := CompactRecord{Revision: contractT8SHA("9"), State: CompactState{
		LineageID: "review-a", State: StateApproved, ApprovedAckToken: lower,
		CurrentSnapshot: Snapshot{Identity: contractT8SHA("c")}, InitialSnapshot: Snapshot{Identity: contractT8SHA("d")},
	}}
	pending, ok := PendingApprovedCompactAcknowledgement(record)
	if !ok || pending != (ApprovedCompactAcknowledgement{LineageID: "review-a", TargetIdentity: contractT8SHA("c"), ExpectedRevision: contractT8SHA("9"), Token: lower}) {
		t.Fatalf("pending = %#v, %v", pending, ok)
	}
	for name, mutate := range map[string]func(*CompactRecord){
		"not approved":  func(r *CompactRecord) { r.State.State = StateEscalated },
		"no token":      func(r *CompactRecord) { r.State.ApprovedAckToken = "" },
		"invalid token": func(r *CompactRecord) { r.State.ApprovedAckToken = strings.ToUpper(lower) },
	} {
		value := record
		mutate(&value)
		if got, ok := PendingApprovedCompactAcknowledgement(value); ok || got != (ApprovedCompactAcknowledgement{}) {
			t.Errorf("%s pending = %#v, %v", name, got, ok)
		}
	}

	// The successor refusal precedes any entropy read.
	compactAcknowledgementRandomReader = contractT8Reader{fail: true}
	for _, next := range []CompactState{{State: StateValidating}, {State: StateApproved, ApprovedAckToken: lower}} {
		_, err := CommitApprovedCompactAcknowledgement(context.Background(), CompactStore{}, contractT8SHA("1"), "op", next)
		contractT8Same(t, "commit refusal", contractT8Err(err), "approved acknowledgement commit requires a tokenless approved successor")
	}
	_, err = CommitApprovedCompactAcknowledgement(context.Background(), CompactStore{}, contractT8SHA("1"), "op", CompactState{State: StateApproved})
	contractT8Same(t, "commit entropy failure", contractT8Err(err), "read approved acknowledgement randomness: entropy unavailable")
}

func TestContractT8BurnErrorTypes(t *testing.T) {
	state := &ReviewAuthorityBurnStateError{LineageID: "review-a", Version: "v2", State: "reviewing", Required: "approved"}
	contractT8Same(t, "state error", state.Error(), `review authority burn refused for v2 lineage "review-a": state "reviewing" is not "approved"`)
	cause := errors.New("disk full")
	incomplete := &ReviewAuthorityBurnIncompleteError{LineageID: "review-a", Residue: []string{"/a", "/b"}, Cause: cause}
	contractT8Same(t, "incomplete error", incomplete.Error(), `review authority burn for lineage "review-a" is incomplete: owned residue remains at /a, /b: disk full`)
	if !errors.Is(incomplete, cause) || incomplete.Unwrap() != cause {
		t.Fatal("incomplete error does not unwrap to its cause")
	}
	contractT8Same(t, "nil cause", (&ReviewAuthorityBurnIncompleteError{LineageID: "x"}).Error(), `review authority burn for lineage "x" is incomplete: owned residue remains at : <nil>`)
}

func TestContractT8AcknowledgeRefusals(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	token := strings.Repeat("ab", 32)
	for _, tc := range []struct {
		name                              string
		lineage, target, revision, secret string
		want                              string
	}{
		{"lineage first", "Bad", "x", "x", "x", "lineage_id must be a canonical lowercase kebab-case identifier of at most 128 bytes"},
		{"target", "review-a", "x", contractT8SHA("1"), "x", "approved acknowledgement requires canonical target and live compact revision"},
		{"revision", "review-a", contractT8SHA("1"), "x", "x", "approved acknowledgement requires canonical target and live compact revision"},
		{"token", "review-a", contractT8SHA("1"), contractT8SHA("2"), strings.ToUpper(token), "approved acknowledgement token is malformed"},
	} {
		err := AcknowledgeApprovedCompactAuthority(context.Background(), missing, tc.lineage, tc.target, tc.revision, tc.secret)
		contractT8Same(t, tc.name, contractT8Err(err), tc.want)
	}
	if _, err := os.Lstat(missing); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("argument refusal touched the repository path")
	}

	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "tracked.txt", "candidate\n")
	base, _, err := reviewAuthorityRoot(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	err = AcknowledgeApprovedCompactAuthority(context.Background(), repo, "contract-t8-absent", contractT8SHA("1"), contractT8SHA("2"), token)
	if err != ErrApprovedAcknowledgementAuthorityAbsent {
		t.Fatalf("absent authority = %v", err)
	}
	// The refusal still created the version lock and the maintenance lease file.
	for _, path := range []string{filepath.Join(base, "v2", "LOCK"), filepath.Join(filepath.Dir(base), "REVIEW-MAINTENANCE.lock")} {
		if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() || info.Size() != 0 {
			t.Fatalf("%s after refusal: %v, %v", path, info, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(base, "terminal-consumption")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("absent refusal wrote consumption evidence")
	}

	state, store := startReviewingCompactAuthority(t, repo, newCompactTestState(t, repo, "contract-t8-reviewing"))
	record, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	err = AcknowledgeApprovedCompactAuthority(context.Background(), repo, state.LineageID, state.CurrentSnapshot.Identity, state.CapturePhaseRevision, token)
	var conflict *CompactRevisionConflictError
	if !errors.As(err, &conflict) || conflict.LineageID != state.LineageID || conflict.Expected != state.CapturePhaseRevision || conflict.Current != record.Revision {
		t.Fatalf("capture-phase revision binding = %v", err)
	}
	err = AcknowledgeApprovedCompactAuthority(context.Background(), repo, state.LineageID, state.CurrentSnapshot.Identity, record.Revision, token)
	var burnState *ReviewAuthorityBurnStateError
	if !errors.As(err, &burnState) || *burnState != (ReviewAuthorityBurnStateError{LineageID: state.LineageID, Version: "v2", State: "reviewing", Required: "approved"}) {
		t.Fatalf("reviewing authority = %v", err)
	}
	if after, err := store.Load(); err != nil || after.Revision != record.Revision {
		t.Fatalf("refusal mutated authority: %v", err)
	}
}

func TestContractT8AcknowledgeBurnLayout(t *testing.T) {
	ctx := context.Background()
	repo, base, store, ack := approvedCompactAcknowledgementFixture(t, "contract-t8-burn")
	if !validCompactAcknowledgementToken(ack.Token) || ack.TraceOutcome != nil {
		t.Fatalf("acknowledgement = %#v", ack)
	}
	record, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if record.Revision != ack.ExpectedRevision || record.State.ApprovedAckToken != ack.Token || ack.TargetIdentity != record.State.CurrentSnapshot.Identity {
		t.Fatalf("committed record does not own the acknowledgement: %#v", record.State)
	}
	_, root, err := reviewAuthorityRoot(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(base, "effect-markers", "v1", ack.LineageID)
	contractT8Write(t, filepath.Join(marker, "m"), "x")

	err = AcknowledgeApprovedCompactAuthority(ctx, repo, ack.LineageID, contractT8SHA("f"), ack.ExpectedRevision, ack.Token)
	contractT8Same(t, "wrong target", contractT8Err(err), "approved acknowledgement target does not match active compact authority")
	err = AcknowledgeApprovedCompactAuthority(ctx, repo, ack.LineageID, ack.TargetIdentity, ack.ExpectedRevision, strings.Repeat("0", 64))
	contractT8Same(t, "wrong token", contractT8Err(err), "approved acknowledgement token does not match active compact authority")

	// A removal failure keeps the authority, but the consumption fact is
	// already published (inert while the lineage directory exists).
	previous := storeResetRemoveTree
	t.Cleanup(func() { storeResetRemoveTree = previous })
	storeResetRemoveTree = func(string) error { return errors.New("injected removal failure") }
	err = AcknowledgeApprovedCompactAuthority(ctx, repo, ack.LineageID, ack.TargetIdentity, ack.ExpectedRevision, ack.Token)
	var incomplete *ReviewAuthorityBurnIncompleteError
	if !errors.As(err, &incomplete) || !reflect.DeepEqual(incomplete.Residue, []string{marker}) || contractT8Err(incomplete.Cause) != "injected removal failure" {
		t.Fatalf("removal failure = %v", err)
	}
	consumption := compactTerminalConsumptionPath(base, root, ack.TargetIdentity)
	if _, err := os.Lstat(consumption); err != nil {
		t.Fatalf("consumption fact not published before the burn: %v", err)
	}
	if consumed, err := CompactTargetConsumed(ctx, repo, ack.TargetIdentity); err != nil || consumed {
		t.Fatalf("live authority read as consumed: %v, %v", consumed, err)
	}
	storeResetRemoveTree = func(path string) error {
		if path == store.Dir {
			return nil
		}
		return os.RemoveAll(path)
	}
	err = AcknowledgeApprovedCompactAuthority(ctx, repo, ack.LineageID, ack.TargetIdentity, ack.ExpectedRevision, ack.Token)
	if !errors.As(err, &incomplete) || !reflect.DeepEqual(incomplete.Residue, []string{store.Dir}) || contractT8Err(incomplete.Cause) != "owned burn path remains after deletion" {
		t.Fatalf("remaining authority = %v", err)
	}
	if _, err := os.Lstat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("effect marker survived its removal")
	}
	storeResetRemoveTree = previous

	if err := AcknowledgeApprovedCompactAuthority(ctx, repo, ack.LineageID, ack.TargetIdentity, ack.ExpectedRevision, ack.Token); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(store.Dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("authority directory survived the burn")
	}
	if _, err := os.Lstat(filepath.Join(base, "v2", "LOCK")); err != nil {
		t.Fatalf("version lock removed: %v", err)
	}
	payload, err := os.ReadFile(consumption)
	if err != nil {
		t.Fatal(err)
	}
	contractT8Same(t, "consumption payload", string(payload), `{"schema":"lsh.review-terminal-consumption/v1","repository":"`+compactTerminalRepository(root)+`","target":"`+ack.TargetIdentity+`","lineage":"`+ack.LineageID+`"}`)
	if consumed, err := CompactTargetConsumed(ctx, repo, ack.TargetIdentity); err != nil || !consumed {
		t.Fatalf("burned target consumed = %v, %v", consumed, err)
	}
	if err := AcknowledgeApprovedCompactAuthority(ctx, repo, ack.LineageID, ack.TargetIdentity, ack.ExpectedRevision, ack.Token); err != ErrApprovedAcknowledgementAuthorityAbsent {
		t.Fatalf("replay = %v", err)
	}
}

func TestContractT8CandidateDecline(t *testing.T) {
	authorization := CandidateDeclineAuthorization{Schema: CandidateDeclineAuthorizationSchema, AuthorizationRef: "ignored"}
	digest, err := candidateDeclineDigest(authorization)
	if err != nil {
		t.Fatal(err)
	}
	cleared := authorization
	cleared.AuthorizationRef = ""
	preimage, err := json.Marshal(cleared)
	if err != nil {
		t.Fatal(err)
	}
	contractT8Same(t, "independent digest", digest, contractT8Domain("lsh.review-candidate-decline-digest/v1", preimage))
	contractT8Same(t, "digest literal", digest, "sha256:e557497905e40aeccc3e138e72a6098bd42d9aba09d5959aa25464adf2a4a3ef")
	if !strings.HasPrefix(string(preimage), `{"schema":"lsh.review-candidate-decline/v1","snapshot":{`) || !strings.HasSuffix(string(preimage), `},"authorization_ref":""}`) {
		t.Fatalf("pre-image = %s", preimage)
	}

	contractT8Same(t, "schema", contractT8Err(CandidateDeclineAuthorization{Schema: "x"}.validate()), "invalid candidate decline authorization schema")
	err = CandidateDeclineAuthorization{Schema: CandidateDeclineAuthorizationSchema}.validate()
	if err == nil || !strings.HasPrefix(err.Error(), "invalid candidate decline snapshot: ") {
		t.Fatalf("snapshot refusal = %v", err)
	}

	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "tracked.txt", "declined candidate\n")
	snapshot, err := (SnapshotBuilder{Repo: repo}).Build(context.Background(), Target{Kind: TargetCurrentChanges, Projection: ProjectionWorkspace, IntendedUntracked: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	valid := CandidateDeclineAuthorization{Schema: CandidateDeclineAuthorizationSchema, Snapshot: snapshot}
	valid.AuthorizationRef, err = candidateDeclineDigest(valid)
	if err != nil {
		t.Fatal(err)
	}
	bad := valid
	bad.AuthorizationRef = "x"
	contractT8Same(t, "ref shape", contractT8Err(bad.validate()), "invalid candidate decline authorization ref")
	bad.AuthorizationRef = contractT8SHA("0")
	contractT8Same(t, "ref mismatch", contractT8Err(bad.validate()), "candidate decline authorization ref does not match canonical content")
	_, err = canonicalCandidateDeclinePayload(bad)
	contractT8Same(t, "canonical payload of invalid", contractT8Err(err), "candidate decline authorization ref does not match canonical content")

	payload, err := canonicalCandidateDeclinePayload(valid)
	if err != nil {
		t.Fatal(err)
	}
	compact, _ := json.Marshal(valid)
	if string(payload) != string(compact)+"\n" {
		t.Fatal("canonical payload is not compact JSON plus LF")
	}
	if _, err := parseCandidateDeclineAuthorization(payload); err != nil {
		t.Fatal(err)
	}
	_, err = parseCandidateDeclineAuthorization(compact)
	contractT8Same(t, "missing LF", contractT8Err(err), "candidate decline authorization is not canonical")
	var indented bytes.Buffer
	if err := json.Indent(&indented, compact, "", "  "); err != nil {
		t.Fatal(err)
	}
	_, err = parseCandidateDeclineAuthorization(append(indented.Bytes(), '\n'))
	contractT8Same(t, "indented", contractT8Err(err), "candidate decline authorization is not canonical")
	extra := strings.TrimSuffix(string(compact), "}") + `,"extra":1}` + "\n"
	if _, err := parseCandidateDeclineAuthorization([]byte(extra)); err == nil {
		t.Fatal("parser accepted an unknown field")
	}
	_, err = parseCandidateDeclineAuthorization([]byte(strings.Replace(string(payload), CandidateDeclineAuthorizationSchema, "lsh.review-candidate-decline/v2", 1)))
	contractT8Same(t, "parsed schema", contractT8Err(err), "invalid candidate decline authorization schema")
}

func TestContractT8AcknowledgedBoundary(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	for name, live := range map[string]Snapshot{
		"current changes":    {Kind: TargetCurrentChanges, Paths: []string{"a"}},
		"intended untracked": {Kind: TargetBaseDiff, Paths: []string{"a"}, IntendedUntracked: []string{"a"}},
		"no paths":           {Kind: TargetBaseDiff},
	} {
		boundary, ok, err := AcknowledgedBoundaryCommit(context.Background(), missing, live)
		if ok || err != nil || !reflect.DeepEqual(boundary, AcknowledgedBoundary{}) {
			t.Errorf("%s = %#v, %v, %v", name, boundary, ok, err)
		}
		if passive, err := AcknowledgedPassivePredecessor(context.Background(), missing, live); passive || err != nil {
			t.Errorf("%s passive = %v, %v", name, passive, err)
		}
	}

	repo, baseCommit := acknowledgedPredecessorFixture(t)
	featureCommit := strings.TrimSpace(gitSnapshot(t, repo, "rev-parse", "HEAD"))
	featureTree := strings.TrimSpace(gitSnapshot(t, repo, "rev-parse", "HEAD^{tree}"))
	commitSnapshotFile(t, repo, "lsh/tasks/feature.md", "# Feature\n")
	live := buildCommittedRange(t, repo, baseCommit)
	boundary, ok, err := AcknowledgedBoundaryCommit(context.Background(), repo, live)
	if err != nil || !ok || !reflect.DeepEqual(boundary, AcknowledgedBoundary{Commit: featureCommit, Tree: featureTree, DeltaPaths: []string{"lsh/tasks/feature.md"}, Passive: true}) {
		t.Fatalf("boundary = %#v, %v, %v", boundary, ok, err)
	}

	commitSnapshotFile(t, repo, "feature.go", "package feature\n\nfunc Run() { panic(1) }\n")
	if boundary, ok, err := AcknowledgedBoundaryCommit(context.Background(), repo, live); ok || err != nil || !reflect.DeepEqual(boundary, AcknowledgedBoundary{}) {
		t.Fatalf("stale live tree = %#v, %v, %v", boundary, ok, err)
	}
	live = buildCommittedRange(t, repo, baseCommit)
	boundary, ok, err = AcknowledgedBoundaryCommit(context.Background(), repo, live)
	if err != nil || !ok || boundary.Commit != featureCommit || boundary.Passive || !reflect.DeepEqual(boundary.DeltaPaths, []string{"feature.go", "lsh/tasks/feature.md"}) {
		t.Fatalf("non-passive boundary = %#v, %v, %v", boundary, ok, err)
	}
}

func TestContractT8AcknowledgedBoundaryEmptyDelta(t *testing.T) {
	repo, baseCommit := acknowledgedPredecessorFixture(t)
	featureCommit := strings.TrimSpace(gitSnapshot(t, repo, "rev-parse", "HEAD"))
	gitSnapshot(t, repo, "commit", "-q", "--allow-empty", "-m", "empty")
	live := buildCommittedRange(t, repo, baseCommit)
	boundary, ok, err := AcknowledgedBoundaryCommit(context.Background(), repo, live)
	if err != nil || !ok || boundary.Commit != featureCommit || boundary.DeltaPaths != nil || boundary.Passive {
		t.Fatalf("empty delta boundary = %#v, %v, %v", boundary, ok, err)
	}
	// The passive predicate reports false when the boundary already reaches the
	// live content.
	if passive, err := AcknowledgedPassivePredecessor(context.Background(), repo, live); passive || err != nil {
		t.Fatalf("empty delta passive = %v, %v", passive, err)
	}
}

func TestContractT8ManifestValidation(t *testing.T) {
	entry := func(path string, status CandidatePathStatus, oldMode, newMode string, flags ...string) ChangedPathManifestEntry {
		value := ChangedPathManifestEntry{Path: path, Status: status, OldMode: oldMode, NewMode: newMode}
		for _, flag := range flags {
			switch flag {
			case "deleted":
				value.Deleted = true
			case "type":
				value.TypeChanged = true
			case "mode":
				value.ModeOnly = true
			}
		}
		return value
	}
	for _, tc := range []struct {
		entry ChangedPathManifestEntry
		want  string
	}{
		{entry("a", CandidatePathAdded, "000000", "100644"), "<nil>"},
		{entry("a", CandidatePathDeleted, "100644", "000000", "deleted"), "<nil>"},
		{entry("a", CandidatePathModified, "100644", "100755", "mode"), "<nil>"},
		{entry("a", CandidatePathTypeChanged, "100644", "120000", "type"), "<nil>"},
		{entry("", CandidatePathAdded, "000000", "100644"), `invalid frozen candidate manifest entry for ""`},
		{entry("a", CandidatePathAdded, "00000", "100644"), `invalid frozen candidate manifest entry for "a"`},
		{entry("a", CandidatePathAdded, "100644", "100644"), `invalid added frozen candidate manifest entry for "a"`},
		{entry("a", CandidatePathAdded, "000000", "100644", "mode"), `invalid added frozen candidate manifest entry for "a"`},
		{entry("a", CandidatePathDeleted, "100644", "000000"), `invalid deleted frozen candidate manifest entry for "a"`},
		{entry("a", CandidatePathModified, "000000", "100644"), `invalid modified frozen candidate manifest entry for "a"`},
		{entry("a", CandidatePathModified, "100644", "100644", "type"), `invalid modified frozen candidate manifest entry for "a"`},
		{entry("a", CandidatePathTypeChanged, "100644", "120000"), `invalid type-changed frozen candidate manifest entry for "a"`},
		{entry("a", CandidatePathTypeChanged, "100644", "120000", "type", "mode"), `invalid type-changed frozen candidate manifest entry for "a"`},
		{entry("a", "R", "100644", "100644"), `unsupported frozen candidate status "R" for "a"`},
	} {
		contractT8Same(t, fmt.Sprintf("%#v", tc.entry), contractT8Err(validateChangedPathManifestEntry(tc.entry)), tc.want)
	}
	contractT8Same(t, "nil manifest", contractT8Err(ValidateChangedPathManifest(nil)), "frozen candidate changed-path manifest is missing")
	contractT8Same(t, "empty manifest", contractT8Err(ValidateChangedPathManifest([]ChangedPathManifestEntry{})), "<nil>")
	added := func(path string) ChangedPathManifestEntry { return entry(path, CandidatePathAdded, "000000", "100644") }
	contractT8Same(t, "unsorted", contractT8Err(ValidateChangedPathManifest([]ChangedPathManifestEntry{added("b"), added("a")})), "frozen candidate changed-path manifest is not canonical")
	contractT8Same(t, "duplicate", contractT8Err(ValidateChangedPathManifest([]ChangedPathManifestEntry{added("a"), added("a")})), "frozen candidate changed-path manifest is not canonical")
	contractT8Same(t, "entry first", contractT8Err(ValidateChangedPathManifest([]ChangedPathManifestEntry{added("b"), entry("a", "X", "000000", "100644")})), `unsupported frozen candidate status "X" for "a"`)

	for path, want := range map[string]bool{
		"./go.sum": true, "a/Cargo.lock": true, "pnpm-lock.yaml": true, "GO.SUM": false, "go.sum/": true, "yarn.lock.bak": false,
	} {
		if got := IsDependencyLockCandidatePath(path); got != want {
			t.Errorf("IsDependencyLockCandidatePath(%q) = %v, want %v", path, got, want)
		}
	}

	manifest := []ChangedPathManifestEntry{
		entry("new.go", CandidatePathAdded, "000000", "100644"), entry("old.go", CandidatePathDeleted, "100644", "000000", "deleted"),
		entry("kept.go", CandidatePathModified, "100644", "100644"),
	}
	partners := renamePartnersFromManifest(map[string]renamePairInfo{
		"old.go":  {partner: "new.go"},
		"kept.go": {partner: "new.go"},
		"new.go":  {partner: "old.go"},
	}, manifest)
	if !reflect.DeepEqual(partners, map[string]string{"old.go": "new.go", "new.go": "old.go"}) {
		t.Fatalf("partners = %#v", partners)
	}
	if got := renamePartnersFromManifest(nil, manifest); got == nil || len(got) != 0 {
		t.Fatalf("nil pairs = %#v", got)
	}
}

func TestContractT8InspectorArgumentRefusals(t *testing.T) {
	ctx := context.Background()
	var nilInspector *PreparedCandidateInspector
	_, err := nilInspector.Inspect(ctx, "name-status", -1, "")
	contractT8Same(t, "nil inspector", contractT8Err(err), "prepared candidate inspector is closed")
	if err := nilInspector.Close(); err != nil {
		t.Fatal(err)
	}
	inspector := &PreparedCandidateInspector{frozen: FrozenCandidateContext{ChangedPathManifest: []ChangedPathManifestEntry{{Path: "a"}}}}
	for _, tc := range []struct {
		operation string
		index     int
		side      string
		want      string
	}{
		{"name-status", 0, "", "candidate inspection operation requires its exact canonical path index"},
		{"numstat", 0, "", "candidate inspection operation requires its exact canonical path index"},
		{"stat", -1, "", "candidate inspection operation requires its exact canonical path index"},
		{"patch", 1, "", "candidate inspection operation requires its exact canonical path index"},
		{"object", -1, "base", "candidate inspection operation requires its exact canonical path index"},
		{"object", 0, "", "candidate object inspection requires side base or candidate"},
		{"object", 0, "Base", "candidate object inspection requires side base or candidate"},
		{"patch", 0, "base", "candidate inspection side is valid only for object content"},
		{"name-status", -1, "candidate", "candidate inspection side is valid only for object content"},
		{"tree", -1, "", `unknown candidate inspection operation "tree"`},
		{"", -1, "", `unknown candidate inspection operation ""`},
		{"tree", 0, "", "candidate inspection operation requires its exact canonical path index"},
	} {
		_, err := inspector.Inspect(ctx, tc.operation, tc.index, tc.side)
		contractT8Same(t, fmt.Sprintf("%s/%d/%s", tc.operation, tc.index, tc.side), contractT8Err(err), tc.want)
	}
	if inspector.inspectionCache != nil {
		t.Fatal("refused inspections populated the cache")
	}
	if err := inspector.Close(); err != nil || !inspector.closed {
		t.Fatalf("close without cleanup = %v", err)
	}
	_, err = inspector.Inspect(ctx, "name-status", -1, "")
	contractT8Same(t, "closed", contractT8Err(err), "prepared candidate inspector is closed")

	frozen := FrozenCandidateContext{
		ChangedPathManifest: []ChangedPathManifestEntry{{Path: "a"}, {Path: "b"}, {Path: "c"}},
		pathObjectIDs:       []frozenCandidatePathObjectIDs{{"o1", "n1"}, {"", "n2"}, {"o3", "n3"}, {"o4", "n4"}},
	}
	for _, tc := range []struct {
		index int
		want  string
	}{{0, "o1 n1 true"}, {1, "  false"}, {2, "o3 n3 true"}, {3, "  false"}, {-1, "  false"}} {
		oldID, newID, ok := frozen.CandidatePathObjectIDs(tc.index)
		contractT8Same(t, fmt.Sprint("object ids ", tc.index), fmt.Sprintf("%s %s %v", oldID, newID, ok), tc.want)
	}
	if _, _, ok := (FrozenCandidateContext{ChangedPathManifest: frozen.ChangedPathManifest}).CandidatePathObjectIDs(0); ok {
		t.Fatal("a hand-built context reported object ids")
	}

	owner := &PreparedCandidateInspector{frozen: frozen}
	copied := owner.FrozenCandidateContext()
	copied.ChangedPathManifest[0].Path = "mutated"
	copied.pathObjectIDs[0].oldObjectID = "mutated"
	if owner.frozen.ChangedPathManifest[0].Path != "a" || owner.frozen.pathObjectIDs[0].oldObjectID != "o1" {
		t.Fatal("FrozenCandidateContext shares slices with the inspector")
	}
}

func TestContractT8InspectorGitArgvAndIsolation(t *testing.T) {
	requireSnapshotGit(t)
	resetGitObjectFormatCapabilityCache(t)
	repo, snapshot := preparedCandidateSnapshot(t)
	inspector, err := (SnapshotBuilder{Repo: repo}).PrepareCandidateInspector(t.Context(), snapshot)
	if err != nil {
		t.Fatal(err)
	}
	frozen := inspector.FrozenCandidateContext()
	if len(frozen.ChangedPathManifest) != 2 || frozen.ChangedPathManifest[0].Path != "one.txt" {
		t.Fatalf("manifest = %#v", frozen.ChangedPathManifest)
	}
	for index := range frozen.ChangedPathManifest {
		if oldID, newID, ok := frozen.CandidatePathObjectIDs(index); !ok || len(oldID) != 40 || len(newID) != 40 {
			t.Fatalf("object ids %d = %q %q %v", index, oldID, newID, ok)
		}
	}

	isolation := inspector.isolation
	if len(isolation) != 8 {
		t.Fatalf("isolation = %v", isolation)
	}
	gitDir := strings.TrimPrefix(isolation[0], "GIT_DIR=")
	for index, prefix := range []string{"GIT_DIR=", "GIT_OBJECT_DIRECTORY=", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_SYSTEM=", "GIT_CONFIG_GLOBAL=", "GIT_CONFIG_COUNT=0", "GIT_ATTR_NOSYSTEM=1", "LANG=C"} {
		if !strings.HasPrefix(isolation[index], prefix) {
			t.Fatalf("isolation[%d] = %q, want prefix %q", index, isolation[index], prefix)
		}
	}
	if !strings.HasPrefix(filepath.Base(gitDir), ".lsh-frozen-git-") || filepath.Base(filepath.Dir(gitDir)) != ".git" ||
		!strings.HasSuffix(isolation[1], string(filepath.Separator)+filepath.Join(".git", "objects")) {
		t.Fatalf("isolated git dir %q, objects %q", gitDir, isolation[1])
	}
	for index, prefix := range map[int]string{3: "git-iso-system-", 4: "git-iso-global-"} {
		path := isolation[index][strings.Index(isolation[index], "=")+1:]
		if filepath.Dir(path) != gitDir || !strings.HasPrefix(filepath.Base(path), prefix) {
			t.Fatalf("isolation[%d] = %q", index, isolation[index])
		}
	}
	if filepath.Dir(inspector.attributesFile) != gitDir || !strings.HasPrefix(filepath.Base(inspector.attributesFile), "git-iso-attrs-") {
		t.Fatalf("attributes file = %q", inspector.attributesFile)
	}
	for name, want := range map[string]string{
		"HEAD":   "ref: refs/heads/frozen-context\n",
		"config": "[core]\n\trepositoryFormatVersion = 0\n\tbare = true\n",
	} {
		payload, err := os.ReadFile(filepath.Join(gitDir, name))
		info, statErr := os.Stat(filepath.Join(gitDir, name))
		if err != nil || statErr != nil || string(payload) != want || info.Mode().Perm() != 0o600 {
			t.Fatalf("%s = %q (%v), %v", name, payload, info, err)
		}
	}
	for _, name := range []string{"objects", "refs"} {
		if info, err := os.Stat(filepath.Join(gitDir, name)); err != nil || !info.IsDir() || info.Mode().Perm() != 0o700 {
			t.Fatalf("%s = %v, %v", name, info, err)
		}
	}

	var commands []*exec.Cmd
	original := gitCommandContext
	gitCommandContext = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		command := original(ctx, name, args...)
		commands = append(commands, command)
		return command
	}
	t.Cleanup(func() { gitCommandContext = original })
	common := []string{"--no-pager", "-c", "color.ui=false", "-c", "core.attributesFile=" + inspector.attributesFile, "-c", "diff.external="}
	base, candidate := frozen.BaseTree, frozen.CandidateTree
	for _, tc := range []struct {
		operation string
		index     int
		side      string
		want      []string
	}{
		{"name-status", -1, "", []string{"diff", "--name-status", "--text", "--no-ext-diff", "--no-textconv", "--no-renames", "--ignore-submodules=none", base, candidate, "--"}},
		{"numstat", -1, "", []string{"diff", "--numstat", "--text", "--no-ext-diff", "--no-textconv", "--no-renames", "--ignore-submodules=none", base, candidate, "--"}},
		{"stat", 1, "", []string{"diff", "--stat", "--text", "--no-ext-diff", "--no-textconv", "--no-renames", "--ignore-submodules=none", base, candidate, "--", ":(literal)two.txt"}},
		{"patch", 0, "", []string{"diff", "--patch", "--full-index", "--no-color", "--no-ext-diff", "--no-textconv", "--no-renames", "--diff-algorithm=myers", "--no-indent-heuristic", "--unified=3", "--ignore-submodules=none", base, candidate, "--", ":(literal)one.txt"}},
		{"object", 0, "base", []string{"cat-file", "-p", base + ":one.txt"}},
		{"object", 0, "candidate", []string{"cat-file", "-p", candidate + ":one.txt"}},
	} {
		commands = nil
		payload, err := inspector.Inspect(t.Context(), tc.operation, tc.index, tc.side)
		if err != nil {
			t.Fatalf("%s: %v", tc.operation, err)
		}
		if len(commands) != 1 {
			t.Fatalf("%s spawned %d commands", tc.operation, len(commands))
		}
		args := commands[0].Args
		if !reflect.DeepEqual(args[:4], []string{"git", "--no-replace-objects", "-C", repo}) {
			t.Fatalf("%s prefix = %v", tc.operation, args[:4])
		}
		if got, want := args[4:], append(append([]string(nil), common...), tc.want...); !reflect.DeepEqual(got, want) {
			t.Fatalf("%s argv:\n got %q\nwant %q", tc.operation, got, want)
		}
		for _, variable := range isolation {
			if !slices.Contains(commands[0].Env, variable) {
				t.Fatalf("%s environment lacks %q", tc.operation, variable)
			}
		}
		// A repeat is served from the cache as a private copy.
		commands = nil
		if len(payload) > 0 {
			payload[0] ^= 0xff
		}
		again, err := inspector.Inspect(t.Context(), tc.operation, tc.index, tc.side)
		if err != nil || len(commands) != 0 {
			t.Fatalf("%s repeat: %v, %d commands", tc.operation, err, len(commands))
		}
		if len(payload) > 0 && again[0] == payload[0] {
			t.Fatalf("%s cache returned a shared buffer", tc.operation)
		}
	}
	if object, err := inspector.Inspect(t.Context(), "object", 1, "candidate"); err != nil || string(object) != "candidate two.txt\n" {
		t.Fatalf("object content = %q, %v", object, err)
	}
	if err := inspector.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(gitDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("Close did not remove the isolated Git directory")
	}
	if err := inspector.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestContractT8ReAdmitStoredLensEnvelope(t *testing.T) {
	repo, store, state := highRiskCaptureAuthority(t, "contract-t8-readmit")
	captureCompactLens(t, store, state, 0)
	record := requireCompactRoleCount(t, store, 1)
	envelope, err := decodeCompactAdmittedReviewerValue(record.State.AdmittedRoleResults[0].Value)
	if err != nil {
		t.Fatal(err)
	}
	if envelope.Schema != AdmittedReviewerResultSchema {
		t.Fatalf("stored envelope schema = %q", envelope.Schema)
	}
	frozen, err := (SnapshotBuilder{Repo: repo}).FrozenCandidateContext(t.Context(), record.State.InitialSnapshot)
	if err != nil {
		t.Fatal(err)
	}
	result, ok := reAdmitCompactReviewerResult(t.Context(), envelope, envelope.Subject, frozen)
	if !ok || result.Lens != envelope.Subject.Lens || result.Findings == nil || result.Evidence == nil {
		t.Fatalf("re-admission = %#v, %v", result, ok)
	}
	var provider compactProviderReviewerResult
	if err := json.Unmarshal(envelope.Result, &provider); err != nil {
		t.Fatal(err)
	}
	canonical, err := json.Marshal(provider)
	if err != nil {
		t.Fatal(err)
	}
	if envelope.Admission.CanonicalSHA256 != "sha256:"+contractT8Plain(string(canonical)+"\n") {
		t.Fatal("stored canonical digest is not the plain digest of the re-marshalled result plus LF")
	}
	tampered := func(mutate func(*compactAdmittedReviewerResult)) bool {
		value := envelope
		value.Result = append(json.RawMessage(nil), envelope.Result...)
		mutate(&value)
		_, ok := reAdmitCompactReviewerResult(t.Context(), value, envelope.Subject, frozen)
		return ok
	}
	for name, mutate := range map[string]func(*compactAdmittedReviewerResult){
		"unknown field": func(v *compactAdmittedReviewerResult) {
			v.Result = json.RawMessage(strings.TrimSuffix(string(v.Result), "}") + `,"extra":1}`)
		},
		"trailing value": func(v *compactAdmittedReviewerResult) { v.Result = append(v.Result, []byte(" {}")...) },
		"null findings": func(v *compactAdmittedReviewerResult) {
			v.Result = json.RawMessage(strings.Replace(string(v.Result), `"findings":[]`, `"findings":null`, 1))
		},
		"null evidence": func(v *compactAdmittedReviewerResult) {
			v.Result = json.RawMessage(strings.Replace(string(v.Result), `"evidence":[`, `"evidence":null,"x":[`, 1))
		},
		"canonical digest": func(v *compactAdmittedReviewerResult) { v.Admission.CanonicalSHA256 = contractT8SHA("e") },
		"result hash":      func(v *compactAdmittedReviewerResult) { v.Admission.ResultHash = contractT8SHA("e") },
	} {
		if tampered(mutate) {
			t.Errorf("re-admission accepted a tampered envelope (%s)", name)
		}
	}
	foreign := envelope.Subject
	foreign.Lens = LensReliability
	if _, ok := reAdmitCompactReviewerResult(t.Context(), envelope, foreign, frozen); ok {
		t.Fatal("re-admission accepted an envelope for another lens")
	}
}
