package reviewtransaction

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewerprovider"
)

// Characterization tests for unit T6 (docs/specs/go/reviewtransaction-t6.md):
// transaction.go, receipt.go, gate.go, prepr.go, ledger.go, incident.go,
// receipt_ref.go, reviewer_envelope.go, reviewer_context_level.go,
// reviewer_context_markers.go, native_request.go, publication_range.go.

func contractT6SHA(digit string) string { return "sha256:" + strings.Repeat(digit, 64) }

func contractT6Tree(digit string) string { return strings.Repeat(digit, 40) }

func contractT6Same(t *testing.T, label, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s:\n got: %s\nwant: %s", label, got, want)
	}
}

func contractT6Err(err error) string {
	if err == nil {
		return "<nil>"
	}
	return err.Error()
}

func contractT6JSON(t *testing.T, value any) string {
	t.Helper()
	payload, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(payload)
}

// contractT6Plain is "sha256:" + hex(SHA-256(payload)) with no domain prefix.
func contractT6Plain(payload string) string {
	sum := sha256.Sum256([]byte(payload))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func contractT6Finding() Finding {
	return Finding{ID: "R1-001", Lens: "risk", Location: "a.go:1", Severity: "WARNING", Claim: "c", ProofRefs: []string{"a.go:1"}}
}

func TestContractT6Constants(t *testing.T) {
	for _, pair := range [][2]string{
		{TransactionSchema, "lsh.review-transaction/v1"},
		{ReceiptSchema, "lsh.review-receipt/v1"},
		{LedgerSchema, "lsh.review-ledger/v1"},
		{CanonicalEmptyLedger, `{"schema":"lsh.review-ledger/v1","findings":[]}`},
		{GateRequestSchema, "lsh.review-gate-request/v1"},
		{string(ModeOrdinary4R), "ordinary_4r"},
		{string(ModeOrdinaryBounded), "ordinary_bounded"},
		{LensRisk, "review-risk"}, {LensResilience, "review-resilience"},
		{LensReadability, "review-readability"}, {LensReliability, "review-reliability"},
		{string(StateUnreviewed), "unreviewed"}, {string(StateReviewing), "reviewing"},
		{string(StateFindingsFrozen), "findings_frozen"}, {string(StateEvidenceClassified), "evidence_classified"},
		{string(StateFixRequired), "fix_required"}, {string(StateFixing), "fixing"},
		{string(StateFixValidating), "fix_validating"}, {string(StateReadyFinalVerification), "ready_final_verification"},
		{string(StateFinalVerifying), "final_verifying"}, {string(StateApproved), "approved"},
		{string(StateEscalated), "escalated"}, {string(StateInvalidated), "invalidated"},
		{string(EvidenceDeterministic), "deterministic"}, {string(EvidenceInferential), "inferential"},
		{string(EvidenceInsufficient), "insufficient"},
		{string(CausalIntroduced), "introduced"}, {string(CausalBehaviorActivated), "behavior-activated"},
		{string(CausalWorsened), "worsened"}, {string(CausalPreExisting), "pre-existing"},
		{string(CausalBaseOnly), "base-only"}, {string(CausalUnknown), "unknown"},
		{string(OutcomeCorroborated), "corroborated"}, {string(OutcomeRefuted), "refuted"},
		{string(OutcomeInconclusive), "inconclusive"}, {string(OutcomeInfo), "info"},
		{string(TerminalApproved), "approved"}, {string(TerminalEscalated), "escalated"},
		{string(PublicationStateSealed), "sealed"}, {string(EvidenceFreshnessCurrent), "current"},
		{string(GateAllow), "allow"}, {string(GateScopeChanged), "scope-changed"},
		{string(GateInvalidated), "invalidated"}, {string(GateEscalated), "escalated"},
		{string(GatePostApply), "post-apply"}, {string(GatePreCommit), "pre-commit"},
		{string(GatePrePush), "pre-push"}, {string(GatePrePR), "pre-pr"}, {string(GateRelease), "release"},
		{string(ExternalEvidenceNone), ""}, {string(ExternalEvidenceInvalidating), "invalidating"},
		{string(ExternalEvidenceEscalating), "escalating"},
		{RecoveryScopeCommittedBaseDiff, "committed-base-diff"},
		{string(PrePRBoundaryExplicit), "explicit"}, {string(PrePRBoundaryPublicationDefault), "publication-default"},
		{string(PrePRBoundaryEmptyRemoteBootstrap), "empty-remote-bootstrap"},
		{baseAdvanceCompatibleStatus, "base-advanced-compatible"},
		{baseAdvanceCompatibleLocalStatus, "base-advanced-compatible-local"},
		{currentChangesBoundaryCompatibleStatus, "current-changes-boundary-compatible"},
		{currentChangesBoundaryCIStatus, "not-required"},
		{shellUnsafeBoundaryRefCharacters, "|&;<>()$`\\\"'*?[]{}!"},
		{EscalationAccountingReasonTemplate, "compact review authority is escalated (%s): spent %d, remaining %d, total %d correction lines"},
		{ReviewerBindingMarker, "LSH_REVIEW_BINDING"}, {ReviewerContextMarker, "LSH_REVIEW_CONTEXT"},
		{ReviewerContextTerminator, "LSH_REVIEW_CONTEXT_END"},
		{string(ReviewerContextLevelProviderCommand), "provider_command"},
		{string(ReviewerContextLevelRuntimeInterception), "runtime_interception"},
		{string(ReviewerContextLevelProviderContract), "provider_contract"},
		{EmptyFixDeltaHash, "sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"},
		{gitTreePattern.String(), `^(?:[0-9a-f]{40}|[0-9a-f]{64})$`},
		{errCommandLikeBoundaryRef.Error(), "boundary ref must be a structured ref, not a command"},
		{ErrMalformedAdvertisedRemoteOutput.Error(), "malformed advertised remote output"},
		{ErrReviewedDeliveryNotOneCommit.Error(), "reviewed delivery is not exactly one commit from its reviewed base"},
	} {
		contractT6Same(t, "constant", pair[0], pair[1])
	}
	if ReviewerResultSchema != reviewerprovider.LensResultSchema {
		t.Error("ReviewerResultSchema must be the reviewerprovider lens result schema")
	}
	if !reflect.DeepEqual(supportedLenses, []string{"review-risk", "review-resilience", "review-readability", "review-reliability"}) {
		t.Errorf("supportedLenses = %v", supportedLenses)
	}
	for lens, prefix := range map[string]string{"review-risk": "R1-", "review-readability": "R2-", "review-reliability": "R3-", "review-resilience": "R4-", "risk": "", "": ""} {
		contractT6Same(t, "prefix "+lens, FindingIDPrefixForLens(lens), prefix)
	}
	if len(findingIDPrefixByLens) != 4 {
		t.Errorf("findingIDPrefixByLens has %d entries", len(findingIDPrefixByLens))
	}
}

func TestContractT6JSONShapes(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value any
		want  string
	}{
		{"counters zero", Counters{}, `{"full_reviews":0,"refuter_batches":0,"fix_batches":0,"scoped_fix_validations":0,"final_verifications":0}`},
		{"counters lens", Counters{RiskExecutions: 1, ResilienceExecutions: 2, ReadabilityExecutions: 3, ReliabilityExecutions: 4},
			`{"full_reviews":0,"refuter_batches":0,"fix_batches":0,"scoped_fix_validations":0,"final_verifications":0,"risk_executions":1,"resilience_executions":2,"readability_executions":3,"reliability_executions":4}`},
		{"finding zero", Finding{}, `{"id":""}`},
		{"finding full", Finding{ID: "i", Lens: "l", Location: "o", Severity: "s", Claim: "c", ProofRefs: []string{"p"}, EvidenceClass: "e", CausalDisposition: "d"},
			`{"id":"i","lens":"l","location":"o","severity":"s","claim":"c","proof_refs":["p"],"evidence_class":"e","causal_disposition":"d"}`},
		{"lens result zero", LensResult{}, `{"lens":"","findings":null,"evidence":null,"result_hash":""}`},
		{"scoped zero", ScopedValidationResult{},
			`{"ledger_ids":null,"approved":false,"fix_caused_findings":null,"original_criteria":{"evidence_hash":"","fix_delta_hash":"","passed":false},"correction_regression":{"evidence_hash":"","fix_delta_hash":"","passed":false},"follow_ups":null}`},
		{"scoped binding", ScopedValidationResult{TargetedValidationRequestHash: "a", CorrectionTargetIdentity: "b"},
			`{"ledger_ids":null,"approved":false,"fix_caused_findings":null,"original_criteria":{"evidence_hash":"","fix_delta_hash":"","passed":false},"correction_regression":{"evidence_hash":"","fix_delta_hash":"","passed":false},"follow_ups":null,"targeted_validation_request_hash":"a","correction_target_identity":"b"}`},
		{"follow-up", FollowUp{}, `{"observation":"","proof_refs":null}`},
		{"regression", Regression{}, `{"location":"","claim":"","proof_refs":null}`},
		{"regression id", Regression{ID: "x"}, `{"id":"x","location":"","claim":"","proof_refs":null}`},
		{"finding evidence", FindingEvidence{}, `{"finding_id":"","class":"","proof":""}`},
		{"finding evidence full", FindingEvidence{FindingID: "f", Severity: "s", Class: "c", Causality: "u", Proof: "p"},
			`{"finding_id":"f","severity":"s","class":"c","causal_disposition":"u","proof":"p"}`},
		{"refuter claim", RefuterClaim{}, `{"finding_id":"","snapshot_identity":"","proof":""}`},
		{"refuter claim text", RefuterClaim{Claim: "x"}, `{"finding_id":"","snapshot_identity":"","proof":"","claim":"x"}`},
		{"evidence route", EvidenceRoute{}, `{"refuter_claims":null,"auto_fix_finding_ids":null}`},
		{"evidence result", EvidenceResult{}, `{"finding_id":"","outcome":"","proof":""}`},
		{"transaction zero", Transaction{legacyCausality: true, legacyCorrectionBudget: true},
			`{"schema":"","lineage_id":"","mode":"","generation":0,"state":"","snapshot":{"kind":"","base_tree":"","candidate_tree":"","paths_digest":"","intended_untracked":null,"intended_untracked_proof":"","paths":null,"identity":""},"base_tree":"","paths_digest":"","initial_review_tree":"","final_candidate_tree":"","fix_delta_hash":"","policy_hash":"","ledger_hash":"","ledger_findings_hash":"","evidence_hash":"","counters":{"full_reviews":0,"refuter_batches":0,"fix_batches":0,"scoped_fix_validations":0,"final_verifications":0},"findings":null,"classifications":null,"outcomes":null,"fix_finding_ids":null,"pending_refuter_ids":null,"fix_caused_findings":null,"follow_ups":null}`},
		{"receipt zero", Receipt{},
			`{"schema":"","lineage_id":"","mode":"","generation":0,"base_tree":"","initial_review_tree":"","final_candidate_tree":"","paths_digest":"","fix_delta_hash":"","policy_hash":"","ledger_hash":"","evidence_hash":"","counters":{"full_reviews":0,"refuter_batches":0,"fix_batches":0,"scoped_fix_validations":0,"final_verifications":0},"terminal_state":""}`},
		{"release evidence", ReleaseEvidence{},
			`{"release_tree":"","configuration_hash":"","generated_artifact_hash":"","provenance_hash":"","publication_boundary_hash":"","publication_state":"","evidence_freshness_hash":"","evidence_freshness_state":""}`},
		{"gate context zero", GateContext{},
			`{"gate":"","lineage_id":"","generation":0,"base_tree":"","candidate_tree":"","paths_digest":"","fix_delta_hash":"","policy_hash":"","ledger_hash":"","evidence_hash":"","base_relationship_valid":false}`},
		{"gate context optional", GateContext{StoreRevision: "s", GenesisRevision: "g", ChainIdentity: "c", BundleDigest: "b", ExternalEvidence: "x", ReceiptBaseTree: "r",
			BaseAdvance: &BaseAdvanceCompatibility{}, Release: &ReleaseEvidence{}, PrePRBoundary: &PrePRBoundarySelection{}, Denial: &GateDenial{}, ScopeChange: &GateScopeChangeDiagnostics{}, BaseMismatch: &GateBaseMismatchDiagnostics{}},
			`{"gate":"","lineage_id":"","generation":0,"store_revision":"s","genesis_revision":"g","chain_identity":"c","bundle_digest":"b","base_tree":"","candidate_tree":"","paths_digest":"","fix_delta_hash":"","policy_hash":"","ledger_hash":"","evidence_hash":"","base_relationship_valid":false,"external_evidence":"x","receipt_base_tree":"r",` +
				`"base_advanced_compatible":{"status":"","compatible":false,"old_base_tree":"","new_base_tree":"","original_patch_identity":"","delivered_patch_identity":"","delivered_paths_digest":"","base_advance_paths_digest":"","paths_disjoint":false,"merged_result_tree":"","ci_attestation_artifact_hash":"","ci_attestation_issuer":"","ci_status":""},` +
				`"release":{"release_tree":"","configuration_hash":"","generated_artifact_hash":"","provenance_hash":"","publication_boundary_hash":"","publication_state":"","evidence_freshness_hash":"","evidence_freshness_state":""},` +
				`"pre_pr_boundary":{"source":"","selector":"","commit":"","merge_base":""},"denial":{"stage":"","code":""},` +
				`"scope_change":{"expected":{"base_tree":"","candidate_tree":"","paths_digest":"","paths":null},"actual":{"base_tree":"","candidate_tree":"","paths_digest":"","paths":null},"differing_paths":null,"differing_path_count":0,"differing_paths_digest":"","predecessor_lineage_id":"","predecessor_revision":"","recovery_operation":"","recovery_required_inputs":null},` +
				`"base_mismatch":{"expected":"","actual":""}}`},
		{"scope change optional", GateScopeChangeDiagnostics{RecoveryScope: "s", RecoveryBaseRef: "b", RecoveryDerivedInputs: []string{"reason"}},
			`{"expected":{"base_tree":"","candidate_tree":"","paths_digest":"","paths":null},"actual":{"base_tree":"","candidate_tree":"","paths_digest":"","paths":null},"differing_paths":null,"differing_path_count":0,"differing_paths_digest":"","predecessor_lineage_id":"","predecessor_revision":"","recovery_operation":"","recovery_required_inputs":null,"recovery_scope":"s","recovery_base_ref":"b","recovery_derived_inputs":["reason"]}`},
		{"boundary full", PrePRBoundarySelection{Remote: "r", RemoteRef: "f", RemoteIdentity: "i"},
			`{"source":"","selector":"","commit":"","merge_base":"","remote":"r","remote_ref":"f","remote_identity":"i"}`},
		{"gate request zero", GateRequest{preimages: &gateArtifactPreimages{}},
			`{"schema":"","gate":"","target":{"kind":"","intended_untracked":null},"store_revision":"","genesis_revision":"","chain_identity":"","bundle_digest":"","policy_artifact":"","ledger_artifact":"","evidence_artifact":""}`},
		{"pre-pr request", PrePRRequest{}, `{"ci_attestation_artifact":""}`},
		{"push request", PushRequest{},
			`{"boundary":{"source":"","selector":"","commit":"","merge_base":""},"merge_base":"","push_remote":"","push_remote_identity":""}`},
		{"release request", ReleaseRequest{},
			`{"revision":"","configuration_artifact":"","generated_artifact":"","provenance_artifact":"","publication_boundary_artifact":"","publication_state":"","evidence_freshness_artifact":"","evidence_freshness_state":""}`},
		{"native evaluation", NativeGateEvaluation{Cause: errors.New("x"), Contended: true, Next: &GateNextStep{}},
			`{"Result":"","Reason":"","Context":{"gate":"","lineage_id":"","generation":0,"base_tree":"","candidate_tree":"","paths_digest":"","fix_delta_hash":"","policy_hash":"","ledger_hash":"","evidence_hash":"","base_relationship_valid":false},"next":{"reason_code":""}}`},
		{"next step", GateNextStep{Transition: "t", ReasonCode: "r"}, `{"transition":"t","reason_code":"r"}`},
		{"incident target", IncidentTarget{}, `{"code_tree":"","config_hash":"","generated_artifacts_hash":"","provenance_hash":""}`},
		{"reviewer result", ReviewerResult{}, `{"subject_hash":"","inspection":{"status":"","paths":null},"findings":null,"evidence":null}`},
		{"reviewer result lens", ReviewerResult{Lens: "risk"}, `{"subject_hash":"","inspection":{"status":"","paths":null},"lens":"risk","findings":null,"evidence":null}`},
	} {
		contractT6Same(t, tc.name, contractT6JSON(t, tc.value), tc.want)
	}
}

func TestContractT6Digests(t *testing.T) {
	contractT6Same(t, "empty fix delta", EmptyFixDeltaHash, contractT6Plain(""))

	result := LensResult{Lens: "review-risk", Findings: []Finding{contractT6Finding()}, Evidence: []string{"ran go test"}, ResultHash: "ignored"}
	preimage := `{"lens":"review-risk","findings":[{"id":"R1-001","lens":"risk","location":"a.go:1","severity":"WARNING","claim":"c","proof_refs":["a.go:1"]}],"evidence":["ran go test"]}`
	contractT6Same(t, "lens hash recompute", LensResultHash(result), contractT6Plain("lsh.lens-result/v1\x00"+preimage))
	contractT6Same(t, "lens hash literal", LensResultHash(result), "sha256:f1551cac7d783bd4650b32ddd85722f2b1399ee71a6851a98ae3ff2a429a69b2")
	contractT6Same(t, "lens hash empty findings", LensResultHash(LensResult{Lens: "review-risk", Findings: []Finding{}, Evidence: []string{"e"}}),
		"sha256:de63bc754d5a5fbd07e37f993476bc189807dbc5dba579b403202dde2afddb6f")
	if LensResultHash(LensResult{Lens: "review-risk", Evidence: []string{"e"}}) == LensResultHash(LensResult{Lens: "review-risk", Findings: []Finding{}, Evidence: []string{"e"}}) {
		t.Error("nil and empty findings must hash differently (null versus [])")
	}

	snapshot := Snapshot{Kind: TargetBaseDiff, BaseTree: contractT6Tree("1"), CandidateTree: contractT6Tree("2"), PathsDigest: contractT6SHA("3"), IntendedUntrackedProof: contractT6SHA("4")}
	contractT6Same(t, "fix delta no ledger", FixDeltaHashForSnapshot(snapshot), "sha256:9dabf41d781e3ce6b3a9db5e951c0b23b8a99391e9538d6dad78e060051677e7")
	lp := func(value string) string { return strconv.Itoa(len(value)) + "\x00" + value + "\x00" }
	base := "lsh.fix-delta/v1\x00" + lp(snapshot.BaseTree) + lp(snapshot.CandidateTree) + lp(snapshot.PathsDigest) + lp(snapshot.IntendedUntrackedProof)
	contractT6Same(t, "fix delta recompute", FixDeltaHashForSnapshot(snapshot), contractT6Plain(base))
	snapshot.LedgerIDs = []string{"R1-001", "R2-001"}
	contractT6Same(t, "fix delta ledger", FixDeltaHashForSnapshot(snapshot), "sha256:12a38418763f74e5ecb6bebc42218e6e4ac382e1695285d91a7dadaa9ee738b8")
	contractT6Same(t, "fix delta ledger recompute", FixDeltaHashForSnapshot(snapshot), contractT6Plain(base+lp("R1-001")+lp("R2-001")))
	other := snapshot
	other.Kind, other.Identity, other.Paths, other.IntendedUntracked, other.Projection, other.UnbornHead = TargetFixDiff, contractT6SHA("9"), []string{"x"}, []string{"y"}, ProjectionStaged, true
	contractT6Same(t, "fix delta ignores identity, kind, paths", FixDeltaHashForSnapshot(other), FixDeltaHashForSnapshot(snapshot))
	contractT6Same(t, "fix delta zero", FixDeltaHashForSnapshot(Snapshot{}), "sha256:c5e2eb8be6e51ba97b952705067589b229308778ff34d65e02c3ca243e239872")
}

func TestContractT6CanonicalLensResult(t *testing.T) {
	input := LensResult{
		Lens: " review-risk ",
		Findings: []Finding{
			{Location: " a.go:1 ", Severity: " warning ", Claim: " c ", ProofRefs: []string{" a.go:1 "}},
			{ID: " own ", Lens: "review-risk", Location: "b.go:2", Severity: "suggestion", Claim: "d", ProofRefs: []string{"b.go:2"}},
			{Lens: " risk ", Location: "c.go:3", Severity: "BLOCKER", Claim: "e", ProofRefs: []string{"c.go:3"}, EvidenceClass: EvidenceDeterministic, CausalDisposition: CausalIntroduced},
		},
		Evidence: []string{" ran go test "},
	}
	got, err := CanonicalCompactLensResult(input)
	if err != nil {
		t.Fatal(err)
	}
	if got.Lens != "review-risk" || got.Evidence[0] != "ran go test" {
		t.Errorf("lens/evidence = %q %q", got.Lens, got.Evidence)
	}
	want := []Finding{
		{ID: "R1-001", Lens: "risk", Location: "a.go:1", Severity: "WARNING", Claim: "c", ProofRefs: []string{"a.go:1"}},
		{ID: "own", Lens: "risk", Location: "b.go:2", Severity: "SUGGESTION", Claim: "d", ProofRefs: []string{"b.go:2"}},
		{ID: "R1-003", Lens: "risk", Location: "c.go:3", Severity: "BLOCKER", Claim: "e", ProofRefs: []string{"c.go:3"}, EvidenceClass: EvidenceDeterministic, CausalDisposition: CausalIntroduced},
	}
	if !reflect.DeepEqual(got.Findings, want) {
		t.Errorf("findings = %#v", got.Findings)
	}
	contractT6Same(t, "result hash", got.ResultHash, LensResultHash(got))
	if input.Findings[0].ProofRefs[0] != " a.go:1 " || input.Findings[0].ID != "" {
		t.Error("canonicalization must not mutate the caller's findings")
	}
	again := got
	if _, err := CanonicalCompactLensResult(again); err != nil {
		t.Errorf("a matching result_hash must be accepted: %v", err)
	}
	again.ResultHash = contractT6SHA("0")
	contractT6Same(t, "hash mismatch", contractT6Err(func() error { _, err := CanonicalCompactLensResult(again); return err }()),
		"lens result_hash does not match canonical structured result content")
	reliability, err := CanonicalCompactLensResult(LensResult{Lens: LensResilience, Findings: []Finding{{Location: "a", Severity: "WARNING", Claim: "c", ProofRefs: []string{"p"}}}, Evidence: []string{"e"}})
	if err != nil || reliability.Findings[0].ID != "R4-001" || reliability.Findings[0].Lens != "resilience" {
		t.Errorf("resilience defaults = %#v, %v", reliability.Findings, err)
	}

	severe := LensResult{Lens: LensRisk, Findings: []Finding{{Severity: "critical", Claim: "c", ProofRefs: []string{"p"}}}, Evidence: []string{"e"}}
	compact, err := CanonicalCompactLensResult(severe)
	if err != nil || compact.Findings[0].Location != "" || compact.Findings[0].Severity != "CRITICAL" {
		t.Errorf("compact severe without location = %#v, %v", compact.Findings, err)
	}
	_, err = canonicalLensResult(severe, false)
	contractT6Same(t, "strict severe without location", contractT6Err(err), "lens result finding[0]: id, lens, location, severity, and neutral claim are required")
	warning := severe
	warning.Findings = []Finding{{Severity: "warning", Claim: "c", ProofRefs: []string{"p"}}}
	_, err = CanonicalCompactLensResult(warning)
	contractT6Same(t, "compact warning without location", contractT6Err(err), "lens result finding[0]: id, lens, location, severity, and neutral claim are required")

	valid := Finding{Location: "a", Severity: "WARNING", Claim: "c", ProofRefs: []string{"p"}}
	with := func(mutate func(*Finding)) []Finding {
		finding := valid
		mutate(&finding)
		return []Finding{valid, finding}
	}
	for _, tc := range []struct {
		name   string
		result LensResult
		want   string
	}{
		{"unknown lens", LensResult{Lens: " risk ", Findings: []Finding{}, Evidence: []string{"e"}}, `unknown review lens "risk"`},
		{"nil findings", LensResult{Lens: LensRisk, Evidence: []string{"e"}}, "lens result requires explicit findings and concrete evidence"},
		{"nil evidence", LensResult{Lens: LensRisk, Findings: []Finding{}}, "lens result requires explicit findings and concrete evidence"},
		{"empty evidence", LensResult{Lens: LensRisk, Findings: []Finding{}, Evidence: []string{}}, "lens result requires explicit findings and concrete evidence"},
		{"evidence class", LensResult{Lens: LensRisk, Findings: with(func(f *Finding) { f.EvidenceClass = "proven"; f.Claim = "" }), Evidence: []string{"e"}},
			`lens result finding[1] has unsupported evidence class "proven"`},
		{"causal", LensResult{Lens: LensRisk, Findings: with(func(f *Finding) { f.CausalDisposition = "caused" }), Evidence: []string{"e"}},
			`lens result finding[1] has unsupported causal disposition "caused"`},
		{"no proof", LensResult{Lens: LensRisk, Findings: with(func(f *Finding) { f.ProofRefs = nil }), Evidence: []string{"e"}},
			"lens result finding[1]: at least one proof reference is required"},
		{"severity", LensResult{Lens: LensRisk, Findings: with(func(f *Finding) { f.Severity = "info" }), Evidence: []string{"e"}},
			"lens result finding[1]: severity must be BLOCKER, CRITICAL, WARNING, or SUGGESTION"},
		{"proof placeholder", LensResult{Lens: LensRisk, Findings: with(func(f *Finding) { f.ProofRefs = []string{"p", " TBD "} }), Evidence: []string{"e"}},
			"lens result finding[1]: proof references must be concrete"},
		{"foreign lens", LensResult{Lens: LensRisk, Findings: with(func(f *Finding) { f.Lens = "review-readability" }), Evidence: []string{"e"}},
			`lens result finding[1] is not bound to "review-risk"`},
		{"unknown finding lens", LensResult{Lens: LensRisk, Findings: with(func(f *Finding) { f.Lens = "bogus" }), Evidence: []string{"e"}},
			`lens result finding[1] is not bound to "review-risk"`},
		{"evidence placeholder", LensResult{Lens: LensRisk, Findings: []Finding{}, Evidence: []string{"e", "N/A"}}, "lens result evidence[1] must be concrete"},
	} {
		_, err := CanonicalCompactLensResult(tc.result)
		contractT6Same(t, tc.name, contractT6Err(err), tc.want)
	}
}

func TestContractT6StructuredFinding(t *testing.T) {
	for _, value := range []string{"", "  ", "n/a", "NA", "None", "todo", "TBD", "pass", "Passed", "SUCCESS", "placeholder", " none "} {
		if isConcreteEvidence(value) {
			t.Errorf("isConcreteEvidence(%q) = true", value)
		}
	}
	for _, value := range []string{"x", "passes", "n/a.", "nothing"} {
		if !isConcreteEvidence(value) {
			t.Errorf("isConcreteEvidence(%q) = false", value)
		}
	}
	valid := Finding{ID: "i", Lens: "l", Location: "o", Severity: "WARNING", Claim: "c", ProofRefs: []string{"p"}}
	if err := validateStructuredFinding(valid); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		mutate func(*Finding)
		want   string
	}{
		{func(f *Finding) { f.ID = " " }, "id, lens, location, severity, and neutral claim are required"},
		{func(f *Finding) { f.Claim = ""; f.ProofRefs = nil }, "id, lens, location, severity, and neutral claim are required"},
		{func(f *Finding) { f.ProofRefs = []string{}; f.Severity = "bad" }, "at least one proof reference is required"},
		{func(f *Finding) { f.Severity = "warning"; f.ProofRefs = []string{"none"} }, "severity must be BLOCKER, CRITICAL, WARNING, or SUGGESTION"},
		{func(f *Finding) { f.ProofRefs = []string{"p", ""} }, "proof references must be concrete"},
	} {
		finding := valid
		tc.mutate(&finding)
		contractT6Same(t, "structured finding", contractT6Err(validateStructuredFinding(finding)), tc.want)
	}
}

func TestContractT6TargetedValidation(t *testing.T) {
	fix := contractT6SHA("f")
	check := ValidationCheck{EvidenceHash: contractT6SHA("e"), FixDeltaHash: fix}
	ok := ScopedValidationResult{OriginalCriteria: check, CorrectionRegression: check}
	if err := validateTargetedValidation(ok, fix); err != nil {
		t.Fatal(err)
	}
	bound := ok
	bound.TargetedValidationRequestHash, bound.CorrectionTargetIdentity = contractT6SHA("1"), contractT6SHA("2")
	if err := validateTargetedValidation(bound, fix); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		mutate func(*ScopedValidationResult)
		want   string
	}{
		{"original evidence", func(r *ScopedValidationResult) { r.OriginalCriteria.EvidenceHash = "x" }, "original criteria check requires SHA-256 evidence and fix-delta identities"},
		{"regression fix", func(r *ScopedValidationResult) { r.CorrectionRegression.FixDeltaHash = "" }, "correction regression check requires SHA-256 evidence and fix-delta identities"},
		{"original stale", func(r *ScopedValidationResult) { r.OriginalCriteria.FixDeltaHash = contractT6SHA("0") }, "original criteria check is stale for the immutable fix delta"},
		{"regression stale", func(r *ScopedValidationResult) { r.CorrectionRegression.FixDeltaHash = contractT6SHA("0") }, "correction regression check is stale for the immutable fix delta"},
		{"partial request", func(r *ScopedValidationResult) { r.TargetedValidationRequestHash = contractT6SHA("1") }, "targeted validation request binding is partial"},
		{"partial target", func(r *ScopedValidationResult) { r.CorrectionTargetIdentity = "x" }, "targeted validation request binding is partial"},
		{"invalid", func(r *ScopedValidationResult) {
			r.TargetedValidationRequestHash, r.CorrectionTargetIdentity = contractT6SHA("1"), "x"
		}, "targeted validation request binding is invalid"},
	} {
		result := ok
		tc.mutate(&result)
		contractT6Same(t, tc.name, contractT6Err(validateTargetedValidation(result, fix)), tc.want)
	}
	failed := ok
	failed.OriginalCriteria.Passed, failed.Approved = false, false
	if err := validateTargetedValidation(failed, fix); err != nil {
		t.Errorf("passed flags are not checked: %v", err)
	}
}

func TestContractT6SnapshotKinds(t *testing.T) {
	valid := Snapshot{Kind: TargetCurrentChanges, BaseTree: contractT6Tree("1"), CandidateTree: contractT6Tree("2"), PathsDigest: contractT6SHA("3"),
		IntendedUntracked: []string{}, IntendedUntrackedProof: contractT6SHA("4"), Paths: []string{}, Identity: contractT6SHA("5")}
	if err := validateCompactSnapshot(valid); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		mutate func(*Snapshot)
		want   string
	}{
		{"workspace spelled", func(s *Snapshot) { s.Projection = ProjectionWorkspace }, "snapshot projection is unsupported or non-canonical"},
		{"unknown projection", func(s *Snapshot) { s.Projection = "index" }, "snapshot projection is unsupported or non-canonical"},
		{"staged exact revision", func(s *Snapshot) { s.Projection, s.Kind = ProjectionStaged, TargetExactRevision }, "staged snapshot projection kind is unsupported"},
		{"staged untracked", func(s *Snapshot) { s.Projection, s.IntendedUntracked = ProjectionStaged, []string{"a"} }, "staged snapshot projection cannot contain intended-untracked paths"},
		{"no kind", func(s *Snapshot) { s.Kind = "" }, "snapshot requires kind, base_tree, and candidate_tree"},
		{"zero tree", func(s *Snapshot) { s.BaseTree = strings.Repeat("0", 40) }, "snapshot requires kind, base_tree, and candidate_tree"},
		{"upper tree", func(s *Snapshot) { s.CandidateTree = strings.Repeat("A", 40) }, "snapshot requires kind, base_tree, and candidate_tree"},
		{"identity", func(s *Snapshot) { s.Identity = "" }, "snapshot digests must be lowercase SHA-256 identities"},
		{"nil paths", func(s *Snapshot) { s.Paths = nil }, "snapshot path lists must be explicit arrays"},
		{"nil untracked", func(s *Snapshot) { s.IntendedUntracked = nil }, "snapshot path lists must be explicit arrays"},
	} {
		snapshot := valid
		tc.mutate(&snapshot)
		contractT6Same(t, tc.name, contractT6Err(validateCompactSnapshot(snapshot)), tc.want)
	}
	for _, kind := range []TargetKind{TargetCurrentChanges, TargetBaseDiff, TargetFixDiff, TargetBaseWorkspaceOverlay} {
		snapshot := valid
		snapshot.Projection, snapshot.Kind = ProjectionStaged, kind
		if err := validateCompactSnapshot(snapshot); err != nil {
			t.Errorf("staged %s: %v", kind, err)
		}
	}
	overlay := valid
	overlay.Projection, overlay.Kind = ProjectionStaged, TargetBaseWorkspaceOverlay
	contractT6Same(t, "strict overlay", contractT6Err(validateSnapshotKinds(overlay, false)), "staged snapshot projection kind is unsupported")
	free := valid
	free.Kind = "anything"
	if err := validateCompactSnapshot(free); err != nil {
		t.Errorf("a workspace kind is not checked for membership: %v", err)
	}
}

func TestContractT6LensSelection(t *testing.T) {
	all := []string{LensRisk, LensResilience, LensReadability, LensReliability}
	if got, err := validateSelectedLenses(ModeOrdinary4R, "", nil); got != nil || err != nil {
		t.Errorf("4r = %v, %v", got, err)
	}
	if got, err := validateSelectedLenses(ModeOrdinaryBounded, RiskLow, nil); err != nil || got == nil || len(got) != 0 {
		t.Errorf("low = %#v, %v", got, err)
	}
	if got, err := validateSelectedLenses(ModeOrdinaryBounded, RiskHigh, all); err != nil || !reflect.DeepEqual(got, all) {
		t.Errorf("high = %v, %v", got, err)
	}
	for _, tc := range []struct {
		mode   Mode
		risk   RiskLevel
		lenses []string
		want   string
	}{
		{ModeOrdinary4R, RiskLow, nil, "selected lenses require ordinary_bounded mode"},
		{"", "", []string{LensRisk}, "selected lenses require ordinary_bounded mode"},
		{ModeOrdinaryBounded, "", nil, "ordinary_bounded requires a native low, medium, or high risk classification"},
		{ModeOrdinaryBounded, RiskLow, []string{LensRisk}, "ordinary_bounded low risk requires exactly 0 selected lenses"},
		{ModeOrdinaryBounded, RiskMedium, nil, "ordinary_bounded medium risk requires exactly 1 selected lenses"},
		{ModeOrdinaryBounded, RiskHigh, all[:3], "ordinary_bounded high risk requires exactly 4 selected lenses"},
		{ModeOrdinaryBounded, RiskMedium, []string{" review-risk"}, `unknown review lens " review-risk"`},
		{ModeOrdinaryBounded, RiskMedium, []string{"risk"}, `unknown review lens "risk"`},
		{ModeOrdinaryBounded, RiskHigh, []string{LensRisk, LensReadability, LensResilience, LensReliability}, "the full selected lens set must use canonical 4R order"},
		{ModeOrdinaryBounded, RiskHigh, []string{LensRisk, LensRisk, LensRisk, LensRisk}, "the full selected lens set must use canonical 4R order"},
	} {
		_, err := validateSelectedLenses(tc.mode, tc.risk, tc.lenses)
		contractT6Same(t, "selected lenses", contractT6Err(err), tc.want)
	}

	if got, err := validateAgentSelectedLenses(RiskMedium, []string{LensRisk, LensReliability}); err != nil || !reflect.DeepEqual(got, []string{LensRisk, LensReliability}) {
		t.Errorf("agent = %v, %v", got, err)
	}
	for _, tc := range []struct {
		risk   RiskLevel
		lenses []string
		want   string
	}{
		{RiskLow, []string{LensRisk}, `an agent lens selection needs a medium or high risk review, not "low"`},
		{"", []string{LensRisk}, `an agent lens selection needs a medium or high risk review, not ""`},
		{RiskHigh, nil, "an agent lens selection names one to four lenses"},
		{RiskHigh, append(append([]string{}, all...), LensRisk), "an agent lens selection names one to four lenses"},
		{RiskHigh, []string{LensResilience, LensRisk}, `agent-selected lens "review-risk" is unknown, repeated, or out of canonical 4R order`},
		{RiskHigh, []string{LensRisk, LensRisk}, `agent-selected lens "review-risk" is unknown, repeated, or out of canonical 4R order`},
		{RiskMedium, []string{"risk"}, `agent-selected lens "risk" is unknown, repeated, or out of canonical 4R order`},
	} {
		contractT6Same(t, "agent lenses", contractT6Err(ValidateAgentSelectedLenses(tc.risk, tc.lenses)), tc.want)
	}
}

func TestContractT6Helpers(t *testing.T) {
	if stringIndex([]string{"a", "b", "a"}, "a") != 0 || stringIndex(nil, "a") != -1 || stringIndex([]string{"a", "b"}, "b") != 1 {
		t.Error("stringIndex")
	}
	if !reflect.DeepEqual(stringSet([]string{"a", "a", "b"}), map[string]struct{}{"a": {}, "b": {}}) || len(stringSet(nil)) != 0 || stringSet(nil) == nil {
		t.Error("stringSet")
	}
	if !hasStringIntersection([]string{"a", "b"}, []string{"c", "b"}) || hasStringIntersection(nil, []string{"a"}) || hasStringIntersection([]string{"a"}, nil) {
		t.Error("hasStringIntersection")
	}
	if !equalStrings(nil, []string{}) || equalStrings([]string{"a"}, []string{"b"}) || equalStrings([]string{"a"}, []string{"a", "a"}) || !equalStrings([]string{"a", "b"}, []string{"a", "b"}) {
		t.Error("equalStrings")
	}
	for severity, want := range map[string][2]bool{"BLOCKER": {true, true}, "CRITICAL": {true, true}, "WARNING": {true, false}, "SUGGESTION": {true, false}, "critical": {false, false}, "": {false, false}} {
		if isSupportedSeverity(severity) != want[0] || isSevereSeverity(severity) != want[1] {
			t.Errorf("severity %q", severity)
		}
	}
	if !isSupportedLens(LensRisk) || isSupportedLens("risk") || isSupportedLens(" review-risk") {
		t.Error("isSupportedLens accepts only the long form exactly")
	}
	if !isPublishedReviewerFindingLens("risk") || !isPublishedReviewerFindingLens(LensRisk) || isPublishedReviewerFindingLens("") || isPublishedReviewerFindingLens("Risk") {
		t.Error("isPublishedReviewerFindingLens")
	}
	for _, class := range []EvidenceClass{EvidenceDeterministic, EvidenceInferential, EvidenceInsufficient} {
		if !isSupportedEvidenceClass(class) {
			t.Errorf("class %q", class)
		}
	}
	if isSupportedEvidenceClass("") || isSupportedCausalDisposition("") || isSupportedCausalDisposition("Introduced") {
		t.Error("empty or differently cased vocabulary must be unsupported")
	}
	for _, disposition := range []CausalDisposition{CausalIntroduced, CausalBehaviorActivated, CausalWorsened, CausalPreExisting, CausalBaseOnly, CausalUnknown} {
		if !isSupportedCausalDisposition(disposition) {
			t.Errorf("disposition %q", disposition)
		}
	}
	finding := Finding{ID: "R1-001", Claim: "  ", ProofRefs: []string{"a", "b"}}
	followUp := causalFollowUp(finding, "b")
	if !reflect.DeepEqual(followUp, FollowUp{Observation: "R1-001", ProofRefs: []string{"a", "b"}}) {
		t.Errorf("follow-up = %#v", followUp)
	}
	followUp = causalFollowUp(Finding{ID: "x", Claim: " claim "}, "p")
	if !reflect.DeepEqual(followUp, FollowUp{Observation: "claim", ProofRefs: []string{"p"}}) {
		t.Errorf("follow-up = %#v", followUp)
	}
	followUp.ProofRefs[0] = "changed"
	if finding.ProofRefs[0] != "a" {
		t.Error("follow-up must copy the proof references")
	}
	transaction := Transaction{}
	for _, id := range []string{"R3-001", "R1-001", "R3-001", "R2-001"} {
		transaction.addFixFinding(id)
	}
	if !reflect.DeepEqual(transaction.FixFindingIDs, []string{"R1-001", "R2-001", "R3-001"}) {
		t.Errorf("addFixFinding = %v", transaction.FixFindingIDs)
	}
	for _, state := range []State{StateInvalidated, StateCorrectionRequired, StateApproved, StateEscalated} {
		if !reflect.DeepEqual(RecoverySelfDerivedInputs(state), []string{"reason", "actor"}) {
			t.Errorf("RecoverySelfDerivedInputs(%q)", state)
		}
	}
	for _, state := range []State{StateReviewing, StateValidating, "", StateFixing} {
		if RecoverySelfDerivedInputs(state) != nil {
			t.Errorf("RecoverySelfDerivedInputs(%q) must be nil", state)
		}
	}
	first := RecoverySelfDerivedInputs(StateApproved)
	first[0] = "changed"
	if RecoverySelfDerivedInputs(StateApproved)[0] != "reason" {
		t.Error("RecoverySelfDerivedInputs must return a fresh slice")
	}
}

func TestContractT6Identities(t *testing.T) {
	for value, want := range map[string]bool{
		contractT6SHA("a"): true, contractT6SHA("0"): true,
		"sha256:" + strings.Repeat("A", 64): false, "SHA256:" + strings.Repeat("a", 64): false,
		contractT6SHA("a")[:70]: false, contractT6SHA("a") + "a": false, "sha256:" + strings.Repeat("g", 64): false, "": false,
	} {
		if validSHA256(value) != want {
			t.Errorf("validSHA256(%q) = %v", value, !want)
		}
	}
	for value, want := range map[string]bool{
		contractT6Tree("a"): true, strings.Repeat("b", 64): true, strings.Repeat("0", 40): false, strings.Repeat("0", 64): false,
		strings.Repeat("0", 39) + "1": true, strings.Repeat("a", 41): false, strings.Repeat("A", 40): false, strings.Repeat("a", 39): false, "": false,
	} {
		if validGitTree(value) != want {
			t.Errorf("validGitTree(%q) = %v", value, !want)
		}
	}
	target := IncidentTarget{CodeTree: contractT6Tree("1"), ConfigHash: contractT6SHA("2"), GeneratedArtifactsHash: contractT6SHA("3"), ProvenanceHash: contractT6SHA("4")}
	if !validIncidentTarget(target) {
		t.Error("valid incident target refused")
	}
	for _, mutate := range []func(*IncidentTarget){
		func(v *IncidentTarget) { v.CodeTree = contractT6SHA("1") },
		func(v *IncidentTarget) { v.ConfigHash = "" },
		func(v *IncidentTarget) { v.GeneratedArtifactsHash = contractT6Tree("3") },
		func(v *IncidentTarget) { v.ProvenanceHash = "x" },
	} {
		candidate := target
		mutate(&candidate)
		if validIncidentTarget(candidate) {
			t.Errorf("incident target %#v accepted", candidate)
		}
	}
}

func contractT6Release() ReleaseEvidence {
	return ReleaseEvidence{ReleaseTree: contractT6Tree("1"), ConfigurationHash: contractT6SHA("2"), GeneratedArtifactHash: contractT6SHA("3"), ProvenanceHash: contractT6SHA("4"),
		PublicationBoundaryHash: contractT6SHA("5"), PublicationState: PublicationStateSealed, EvidenceFreshnessHash: contractT6SHA("6"), EvidenceFreshnessState: EvidenceFreshnessCurrent}
}

func TestContractT6ReleaseEvidence(t *testing.T) {
	if err := validateReleaseEvidence(contractT6Release()); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		mutate func(*ReleaseEvidence)
		want   string
	}{
		{func(r *ReleaseEvidence) { r.ReleaseTree = ""; r.PublicationState = "" }, "release evidence requires an immutable release tree"},
		{func(r *ReleaseEvidence) { r.EvidenceFreshnessHash = "x"; r.PublicationState = "" }, "release evidence hashes must be lowercase SHA-256 identities"},
		{func(r *ReleaseEvidence) { r.ConfigurationHash = contractT6Tree("2") }, "release evidence hashes must be lowercase SHA-256 identities"},
		{func(r *ReleaseEvidence) { r.PublicationState = "open"; r.EvidenceFreshnessState = "" }, "release publication boundary must be sealed"},
		{func(r *ReleaseEvidence) { r.EvidenceFreshnessState = "stale" }, "release evidence must be current"},
	} {
		release := contractT6Release()
		tc.mutate(&release)
		contractT6Same(t, "release", contractT6Err(validateReleaseEvidence(release)), tc.want)
	}
}

func contractT6BaseAdvance(status string) BaseAdvanceCompatibility {
	proof := BaseAdvanceCompatibility{Status: status, Compatible: true, OriginalMergeBaseTree: contractT6Tree("1"), NewBaseTree: contractT6Tree("2"),
		OriginalPatchIdentity: contractT6SHA("3"), DeliveredPatchIdentity: contractT6SHA("3"), DeliveredPathsDigest: contractT6SHA("4"),
		BaseAdvancePathsDigest: contractT6SHA("5"), PathsDisjoint: true, MergedResultTree: contractT6Tree("6")}
	if status == baseAdvanceCompatibleStatus {
		proof.CIAttestationArtifactHash, proof.CIAttestationIssuer, proof.CIStatus = contractT6SHA("7"), "ci", "success"
	} else {
		proof.CIStatus = currentChangesBoundaryCIStatus
	}
	return proof
}

func TestContractT6BaseAdvance(t *testing.T) {
	statuses := []string{baseAdvanceCompatibleStatus, baseAdvanceCompatibleLocalStatus, currentChangesBoundaryCompatibleStatus}
	for _, status := range statuses {
		if !contractT6BaseAdvance(status).valid() {
			t.Errorf("%s must be valid", status)
		}
	}
	for name, mutate := range map[string]func(*BaseAdvanceCompatibility){
		"unknown status":   func(p *BaseAdvanceCompatibility) { p.Status = "compatible" },
		"not compatible":   func(p *BaseAdvanceCompatibility) { p.Compatible = false },
		"old base":         func(p *BaseAdvanceCompatibility) { p.OriginalMergeBaseTree = "" },
		"new base":         func(p *BaseAdvanceCompatibility) { p.NewBaseTree = contractT6SHA("2") },
		"patch differs":    func(p *BaseAdvanceCompatibility) { p.DeliveredPatchIdentity = contractT6SHA("8") },
		"patch invalid":    func(p *BaseAdvanceCompatibility) { p.OriginalPatchIdentity, p.DeliveredPatchIdentity = "x", "x" },
		"delivered paths":  func(p *BaseAdvanceCompatibility) { p.DeliveredPathsDigest = "" },
		"advance paths":    func(p *BaseAdvanceCompatibility) { p.BaseAdvancePathsDigest = "" },
		"overlap":          func(p *BaseAdvanceCompatibility) { p.PathsDisjoint = false },
		"merged":           func(p *BaseAdvanceCompatibility) { p.MergedResultTree = strings.Repeat("0", 40) },
		"local with ci":    func(p *BaseAdvanceCompatibility) { p.CIAttestationIssuer = "ci" },
		"local ci success": func(p *BaseAdvanceCompatibility) { p.CIStatus = "success" },
	} {
		proof := contractT6BaseAdvance(baseAdvanceCompatibleLocalStatus)
		mutate(&proof)
		if proof.valid() {
			t.Errorf("%s accepted", name)
		}
	}
	for name, mutate := range map[string]func(*BaseAdvanceCompatibility){
		"ci hash":   func(p *BaseAdvanceCompatibility) { p.CIAttestationArtifactHash = "" },
		"ci issuer": func(p *BaseAdvanceCompatibility) { p.CIAttestationIssuer = " " },
		"ci status": func(p *BaseAdvanceCompatibility) { p.CIStatus = "passed" },
	} {
		proof := contractT6BaseAdvance(baseAdvanceCompatibleStatus)
		mutate(&proof)
		if proof.valid() {
			t.Errorf("attested %s accepted", name)
		}
	}
	want := map[GateKind][]bool{
		GatePrePR:     {true, true, true},
		GatePreCommit: {false, true, false},
		GatePrePush:   {false, true, false},
		GatePostApply: {false, false, false},
		GateRelease:   {false, false, false},
		"":            {false, false, false},
	}
	for gate, allowed := range want {
		for index, status := range statuses {
			if baseAdvanceStatusAllowedForGate(gate, status) != allowed[index] {
				t.Errorf("baseAdvanceStatusAllowedForGate(%q, %q) = %v", gate, status, !allowed[index])
			}
		}
	}
}

func contractT6GateContext() GateContext {
	return GateContext{Gate: GatePreCommit, LineageID: "contract-t6", Generation: 1,
		StoreRevision: contractT6SHA("1"), GenesisRevision: contractT6SHA("2"), ChainIdentity: contractT6SHA("3"), BundleDigest: contractT6SHA("4"),
		BaseTree: contractT6Tree("a"), CandidateTree: contractT6Tree("b"), PathsDigest: contractT6SHA("5"), FixDeltaHash: contractT6SHA("6"),
		PolicyHash: contractT6SHA("7"), LedgerHash: contractT6SHA("8"), EvidenceHash: contractT6SHA("9")}
}

func contractT6Parse(t *testing.T, context GateContext) error {
	t.Helper()
	parsed, err := ParseGateContext([]byte(contractT6JSON(t, context)))
	if err == nil && !reflect.DeepEqual(parsed, context) {
		t.Errorf("round trip changed the context: %#v", parsed)
	}
	return err
}

func TestContractT6ParseGateContext(t *testing.T) {
	if err := contractT6Parse(t, contractT6GateContext()); err != nil {
		t.Fatal(err)
	}
	full := contractT6GateContext()
	full.Gate = GatePrePR
	full.ExternalEvidence = ExternalEvidenceEscalating
	full.ReceiptBaseTree = contractT6Tree("c")
	advance := contractT6BaseAdvance(baseAdvanceCompatibleStatus)
	full.BaseAdvance = &advance
	release := contractT6Release()
	full.Release = &release
	full.PrePRBoundary = &PrePRBoundarySelection{Source: PrePRBoundaryExplicit, Selector: "origin/main", Commit: contractT6Tree("d"), MergeBase: contractT6Tree("e")}
	full.Denial = &GateDenial{Stage: "binding", Code: "base-mismatch"}
	full.BaseMismatch = &GateBaseMismatchDiagnostics{Expected: contractT6Tree("f"), Actual: full.BaseTree}
	full.ScopeChange = &GateScopeChangeDiagnostics{RecoveryOperation: "anything"}
	if err := contractT6Parse(t, full); err != nil {
		t.Fatalf("full context: %v", err)
	}
	odd := contractT6GateContext()
	odd.Gate = "not-a-gate"
	if err := contractT6Parse(t, odd); err != nil {
		t.Errorf("the gate value is not validated: %v", err)
	}
	unavailable := contractT6GateContext()
	unavailable.Gate = GatePrePR
	unavailable.PrePRBoundary = &PrePRBoundarySelection{Source: PrePRBoundaryPublicationDefault, Selector: "refs/heads/main"}
	unavailable.Denial = &GateDenial{Stage: "boundary-selection", Code: "unavailable"}
	if err := contractT6Parse(t, unavailable); err != nil {
		t.Errorf("an unavailable boundary is admitted: %v", err)
	}

	payload := contractT6JSON(t, contractT6GateContext())
	for _, tc := range []struct {
		name    string
		payload string
		want    string
	}{
		{"empty", "", "EOF"},
		{"unknown field", strings.Replace(payload, `{"gate"`, `{"extra":1,"gate"`, 1), `json: unknown field "extra"`},
		{"second value", payload + " {}", "multiple JSON values in review gate context"},
		{"trailing garbage", payload + " x", "multiple JSON values in review gate context"},
		{"trailing space", payload + " \n", "<nil>"},
	} {
		_, err := ParseGateContext([]byte(tc.payload))
		contractT6Same(t, tc.name, contractT6Err(err), tc.want)
	}

	const required = "gate context requires lineage, generation, base tree, and candidate tree"
	const hashes = "gate context hashes must be lowercase SHA-256 identities"
	const advanceText = "gate context contains invalid compatible base advance evidence"
	const boundaryText = "gate context contains invalid pre-PR boundary evidence"
	const mismatchText = "gate context contains invalid base mismatch evidence"
	for _, tc := range []struct {
		name   string
		mutate func(*GateContext)
		want   string
	}{
		{"lineage", func(c *GateContext) { c.LineageID = "Bad" }, required},
		{"generation", func(c *GateContext) { c.Generation = 0; c.StoreRevision = "" }, required},
		{"base", func(c *GateContext) { c.BaseTree = "" }, required},
		{"candidate", func(c *GateContext) { c.CandidateTree = contractT6SHA("1") }, required},
		{"store revision omitted", func(c *GateContext) { c.StoreRevision = "" }, hashes},
		{"bundle omitted", func(c *GateContext) { c.BundleDigest = "" }, hashes},
		{"evidence", func(c *GateContext) { c.EvidenceHash = "x" }, hashes},
		{"release", func(c *GateContext) { r := contractT6Release(); r.EvidenceFreshnessState = ""; c.Release = &r }, "release evidence must be current"},
		{"advance invalid", func(c *GateContext) {
			a := contractT6BaseAdvance(baseAdvanceCompatibleLocalStatus)
			a.Compatible = false
			c.BaseAdvance = &a
		}, advanceText},
		{"advance gate", func(c *GateContext) { a := contractT6BaseAdvance(baseAdvanceCompatibleStatus); c.BaseAdvance = &a }, advanceText},
		{"boundary gate", func(c *GateContext) {
			c.PrePRBoundary = &PrePRBoundarySelection{Source: PrePRBoundaryExplicit, Selector: "s", Commit: contractT6Tree("d"), MergeBase: contractT6Tree("e")}
		}, boundaryText},
		{"boundary commit", func(c *GateContext) {
			c.Gate, c.PrePRBoundary = GatePrePR, &PrePRBoundarySelection{Source: PrePRBoundaryExplicit, Selector: "s", MergeBase: contractT6Tree("e")}
		}, boundaryText},
		{"boundary selector", func(c *GateContext) {
			c.Gate, c.PrePRBoundary = GatePrePR, &PrePRBoundarySelection{Source: PrePRBoundaryExplicit, Selector: " ", Commit: contractT6Tree("d"), MergeBase: contractT6Tree("e")}
		}, boundaryText},
		{"boundary bootstrap source", func(c *GateContext) {
			c.Gate, c.PrePRBoundary = GatePrePR, &PrePRBoundarySelection{Source: PrePRBoundaryEmptyRemoteBootstrap, Selector: "s", Commit: contractT6Tree("d"), MergeBase: contractT6Tree("e")}
		}, boundaryText},
		{"unavailable with merge base", func(c *GateContext) {
			c.Gate, c.PrePRBoundary = GatePrePR, &PrePRBoundarySelection{Source: PrePRBoundaryExplicit, Selector: "s", MergeBase: contractT6Tree("e")}
			c.Denial = &GateDenial{Stage: "boundary-selection", Code: "unavailable"}
		}, boundaryText},
		{"denial blank", func(c *GateContext) { c.Denial = &GateDenial{Stage: "s", Code: " "} }, "gate context denial requires stage and code"},
		{"receipt base equal", func(c *GateContext) { c.ReceiptBaseTree = c.BaseTree }, "gate context reviewed base tree must be a distinct tree identity"},
		{"receipt base invalid", func(c *GateContext) { c.ReceiptBaseTree = "x" }, "gate context reviewed base tree must be a distinct tree identity"},
		{"mismatch without denial", func(c *GateContext) {
			c.BaseMismatch = &GateBaseMismatchDiagnostics{Expected: contractT6Tree("f"), Actual: c.BaseTree}
		}, mismatchText},
		{"mismatch code", func(c *GateContext) {
			c.Denial = &GateDenial{Stage: "s", Code: "other"}
			c.BaseMismatch = &GateBaseMismatchDiagnostics{Expected: contractT6Tree("f"), Actual: c.BaseTree}
		}, mismatchText},
		{"mismatch actual", func(c *GateContext) {
			c.Denial = &GateDenial{Stage: "s", Code: "base-mismatch"}
			c.BaseMismatch = &GateBaseMismatchDiagnostics{Expected: contractT6Tree("f"), Actual: contractT6Tree("e")}
		}, mismatchText},
		{"mismatch equal", func(c *GateContext) {
			c.Denial = &GateDenial{Stage: "s", Code: "base-mismatch"}
			c.BaseMismatch = &GateBaseMismatchDiagnostics{Expected: c.BaseTree, Actual: c.BaseTree}
		}, mismatchText},
		{"external", func(c *GateContext) { c.ExternalEvidence = "maybe" }, `invalid external evidence disposition "maybe"`},
	} {
		context := contractT6GateContext()
		tc.mutate(&context)
		contractT6Same(t, tc.name, contractT6Err(contractT6Parse(t, context)), tc.want)
	}
}

func TestContractT6Ledger(t *testing.T) {
	_, err := CanonicalLedger(nil)
	contractT6Same(t, "nil", contractT6Err(err), "ledger requires an explicit findings array")
	empty, err := CanonicalLedger([]Finding{})
	if err != nil {
		t.Fatal(err)
	}
	contractT6Same(t, "empty", string(empty), CanonicalEmptyLedger)
	finding := contractT6Finding()
	finding.EvidenceClass, finding.CausalDisposition = EvidenceDeterministic, CausalIntroduced
	ledger, err := CanonicalLedger([]Finding{finding, {ID: "R2-001"}})
	if err != nil {
		t.Fatal(err)
	}
	contractT6Same(t, "projection", string(ledger),
		`{"schema":"lsh.review-ledger/v1","findings":[{"id":"R1-001","lens":"risk","location":"a.go:1","severity":"WARNING","claim":"c","proof_refs":["a.go:1"]},{"id":"R2-001"}]}`)
	envelope := contractT6JSON(t, ledgerEnvelope{Schema: LedgerSchema, Findings: []Finding{finding}})
	if !strings.Contains(envelope, `"evidence_class"`) {
		t.Errorf("ledgerEnvelope keeps the full finding: %s", envelope)
	}
	if ledgerProjection(nil) != nil || ledgerProjection([]Finding{}) == nil {
		t.Error("ledgerProjection keeps nil and empty apart")
	}
}

func TestContractT6ErrorTypes(t *testing.T) {
	var nilErr *GateTargetResolutionError
	contractT6Same(t, "nil resolution", nilErr.Error(), "review gate target resolution failed")
	if nilErr.Unwrap() != nil {
		t.Error("nil Unwrap")
	}
	contractT6Same(t, "empty resolution", (&GateTargetResolutionError{RequiredInput: "x"}).Error(), "review gate target resolution failed")
	typed := baseRefTargetResolutionError("message text")
	var resolution *GateTargetResolutionError
	if !errors.As(typed, &resolution) || resolution.RequiredInput != "base_ref" || resolution.Err == nil || typed.Error() != "message text" || errors.Unwrap(typed) != resolution.Err {
		t.Errorf("baseRefTargetResolutionError = %#v", typed)
	}
	fetch := &GateRemoteFetchRequiredError{Remote: "origin"}
	contractT6Same(t, "fetch", fetch.Error(), "advertised base commit is not available locally; fetch before validation")
	contractT6Same(t, "fetch nil", (*GateRemoteFetchRequiredError)(nil).Error(), "advertised base commit is not available locally; fetch before validation")
	malformed := &GitAdvertisedRemoteOutputError{Remote: "origin", Ref: "main", Output: "a\tb"}
	contractT6Same(t, "malformed", malformed.Error(), `git ls-remote --heads origin main returned malformed advertised remote output: "a\tb"`)
	if !errors.Is(malformed, ErrMalformedAdvertisedRemoteOutput) {
		t.Error("malformed output must match its sentinel")
	}
	shape := &reviewerResultShapeError{decision: ArtifactAdmissionIncomplete, message: "m"}
	contractT6Same(t, "shape", shape.Error(), "m")
	for _, value := range []string{strings.Repeat("a", 512), "refs/heads/feature:x", "origin/main", "@", "a+b,c%d_e"} {
		if err := validateBoundaryRefSelector("n", value); err != nil {
			t.Errorf("validateBoundaryRefSelector(%q) = %v", value, err)
		}
	}
	for _, value := range []string{"", " main", strings.Repeat("a", 513), "ma\tin", "mañana", "a!b", "-x", "a..b", "a@{1}", "a\\b"} {
		err := validateBoundaryRefSelector("the name", value)
		contractT6Same(t, "selector "+value, contractT6Err(err), "boundary ref must be a structured ref, not a command: the name")
		if !errors.Is(err, errCommandLikeBoundaryRef) {
			t.Errorf("selector %q must wrap the sentinel", value)
		}
	}
}

func TestContractT6RepositoryLocationIdentity(t *testing.T) {
	requireSnapshotGit(t)
	repo := initSnapshotRepo(t)
	ctx := context.Background()
	for _, tc := range []struct{ value, normalized string }{
		{"https://GitHub.com/Org/Repo.git", "github.com/Org/Repo"},
		{"https://user@GitHub.com/Org/Repo/", "github.com/Org/Repo"},
		{"git@GitHub.com:Org/Repo.git", "github.com/Org/Repo"},
		{"GitHub.com:Org/Repo", "github.com/Org/Repo"},
		{"ssh://git@Host:22/org/repo.git", "host:22/org/repo"},
		{"file:///srv/repo.git", "/srv/repo"},
		{"/srv/repo.git/", "/srv/repo"},
		{"/srv/./x/../repo.git", "/srv/./x/../repo"},
		{"../remote.git", filepath.Join(filepath.Dir(repo), "remote")},
		{"sub/remote", filepath.Join(repo, "sub", "remote")},
	} {
		got, err := repositoryLocationIdentity(ctx, repo, tc.value)
		if err != nil {
			t.Fatalf("%s: %v", tc.value, err)
		}
		contractT6Same(t, tc.value, got, contractT6Plain(tc.normalized))
	}
	got, _ := repositoryLocationIdentity(ctx, repo, "https://GitHub.com/Org/Repo.git")
	contractT6Same(t, "literal", got, "sha256:ef2e624169930ae6546141dce21994413743e96b0decd9dba9bb703edb6728d5")
	outside := canonicalTempDir(t)
	_, err := repositoryLocationIdentity(ctx, outside, "relative/path")
	contractT6Same(t, "relative outside a repository", contractT6Err(err), "publication remote identity cannot be derived")
	if got, err := repositoryLocationIdentity(ctx, outside, "/srv/repo.git"); err != nil || got != "sha256:203fce37fbfc82f3bd7cd983ce20b2e7db8ad25ee40b8382c9345c1ae1d6407d" {
		t.Errorf("absolute outside a repository = %s, %v", got, err)
	}
}

func contractT6Git(t *testing.T, repo string, args ...string) string {
	t.Helper()
	full := append([]string{"-C", repo, "-c", "user.name=Contract", "-c", "user.email=contract@example.com"}, args...)
	output, err := exec.Command("git", full...).Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(string(output))
}

func TestContractT6PublicationRemote(t *testing.T) {
	requireSnapshotGit(t)
	repo := initSnapshotRepo(t)
	ctx := context.Background()
	check := func(label, remote string, configured bool) {
		t.Helper()
		gotRemote, gotConfigured, err := publicationRemote(ctx, repo)
		if gotRemote != remote || gotConfigured != configured || err != nil {
			t.Errorf("%s: publicationRemote = %q %v %v", label, gotRemote, gotConfigured, err)
		}
		if gotConfigured2, err := publicationRemoteConfigured(ctx, repo); gotConfigured2 != configured || err != nil {
			t.Errorf("%s: publicationRemoteConfigured = %v %v", label, gotConfigured2, err)
		}
	}
	branch := contractT6Git(t, repo, "symbolic-ref", "--short", "HEAD")
	check("nothing", "", false)
	contractT6Git(t, repo, "config", "remote.origin.url", "/srv/origin.git")
	check("origin url", "origin", true)
	contractT6Git(t, repo, "config", "branch."+branch+".remote", "tracking")
	check("branch remote", "tracking", true)
	contractT6Git(t, repo, "config", "remote.pushDefault", "default")
	check("push default", "default", true)
	contractT6Git(t, repo, "config", "branch."+branch+".pushRemote", "pushing")
	check("branch push remote", "pushing", true)
	contractT6Git(t, repo, "checkout", "-q", "--detach")
	check("detached head skips branch keys", "default", true)

	_, err := remoteRepositoryIdentity(ctx, repo, "missing")
	var gitErr *GitCommandError
	if !errors.As(err, &gitErr) {
		t.Errorf("a missing remote URL returns the Git error: %v", err)
	}
	contractT6Git(t, repo, "config", "remote.blank.url", " ")
	_, err = remoteRepositoryIdentity(ctx, repo, "blank")
	contractT6Same(t, "blank url", contractT6Err(err), "publication remote URL is not configured")
	identity, err := pushRepositoryIdentity(ctx, repo, "origin")
	if err != nil || identity != contractT6Plain("/srv/origin") {
		t.Errorf("push identity without pushurl = %s, %v", identity, err)
	}
	contractT6Git(t, repo, "config", "remote.origin.pushurl", "git@Example.com:org/repo.git")
	identity, err = pushRepositoryIdentity(ctx, repo, "origin")
	if err != nil || identity != contractT6Plain("example.com/org/repo") {
		t.Errorf("push identity with pushurl = %s, %v", identity, err)
	}
}

// contractT6Remote creates a repository with a bare "origin" whose main
// branch and default HEAD point at the repository's base commit.
func contractT6Remote(t *testing.T) (repo, bare, head string) {
	t.Helper()
	repo = initSnapshotRepo(t)
	bare = filepath.Join(canonicalTempDir(t), "remote.git")
	contractT6Git(t, filepath.Dir(bare), "init", "-q", "--bare", bare)
	contractT6Git(t, bare, "symbolic-ref", "HEAD", "refs/heads/main")
	contractT6Git(t, repo, "remote", "add", "origin", bare)
	contractT6Git(t, repo, "push", "-q", "origin", "HEAD:refs/heads/main")
	head = contractT6Git(t, repo, "rev-parse", "HEAD")
	return repo, bare, head
}

func TestContractT6PrePRBoundary(t *testing.T) {
	requireSnapshotGit(t)
	ctx := context.Background()
	repo, bare, head := contractT6Remote(t)
	remoteIdentity := contractT6Plain(strings.TrimSuffix(bare, ".git"))

	selection, err := selectPrePRBoundary(ctx, repo, "")
	want := PrePRBoundarySelection{Source: PrePRBoundaryPublicationDefault, Selector: "refs/heads/main", Commit: head, MergeBase: head, Remote: "origin", RemoteRef: "refs/heads/main", RemoteIdentity: remoteIdentity}
	if err != nil || !reflect.DeepEqual(selection, want) {
		t.Errorf("default selection = %#v, %v", selection, err)
	}
	for _, selector := range []string{"origin/main", " main "} {
		selection, err = selectPrePRBoundary(ctx, repo, selector)
		want := PrePRBoundarySelection{Source: PrePRBoundaryExplicit, Selector: strings.TrimSpace(selector), Commit: head, MergeBase: head, Remote: "origin", RemoteRef: "refs/heads/main", RemoteIdentity: remoteIdentity}
		if err != nil || !reflect.DeepEqual(selection, want) {
			t.Errorf("explicit %q = %#v, %v", selector, selection, err)
		}
	}

	target, request, err := BuildPrePRTarget(ctx, repo, "origin/main", "ci.json", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(target, Target{Kind: TargetBaseDiff, BaseRef: head}) || request.CIAttestationArtifact != "ci.json" || request.PushRemote != "origin" ||
		request.PushRemoteIdentity != remoteIdentity || request.Boundary == nil || request.Boundary.Selector != "origin/main" {
		t.Errorf("BuildPrePRTarget = %#v %#v", target, request)
	}
	untracked := []string{"new.txt"}
	target, _, _ = BuildPrePRTarget(ctx, repo, "", "", untracked)
	untracked[0] = "changed"
	if !reflect.DeepEqual(target.IntendedUntracked, []string{"new.txt"}) {
		t.Errorf("intended untracked must be copied: %v", target.IntendedUntracked)
	}

	baseRefText := func(err error) string {
		var typed *GateTargetResolutionError
		if !errors.As(err, &typed) || typed.RequiredInput != "base_ref" {
			return "untyped: " + contractT6Err(err)
		}
		return typed.Error()
	}
	_, err = selectPrePRBoundary(ctx, repo, "/abs/ref")
	contractT6Same(t, "absolute", contractT6Err(err), "explicit pre-PR base selector must not be an absolute path")
	_, err = selectPrePRBoundary(ctx, repo, "main;rm")
	contractT6Same(t, "command-like", contractT6Err(err), "boundary ref must be a structured ref, not a command: pre-PR base selector")
	_, err = selectPrePRBoundary(ctx, repo, head)
	contractT6Same(t, "tree selector", baseRefText(err), `explicit pre-PR base "`+head+`" must name an advertised remote branch; pass --base-ref <remote>/<branch>`)
	_, err = selectPrePRBoundary(ctx, repo, "origin/absent")
	contractT6Same(t, "absent", baseRefText(err), `explicit pre-PR base "origin/absent" is missing or ambiguous on advertised remote branches; pass --base-ref <remote>/<branch>`)
	_, err = selectPrePRBoundary(ctx, repo, "nobody/main")
	contractT6Same(t, "unknown remote prefix", baseRefText(err), `explicit pre-PR base "nobody/main" is missing or ambiguous on advertised remote branches; pass --base-ref <remote>/<branch>`)

	tree := contractT6Git(t, repo, "rev-parse", "HEAD^{tree}")
	ahead := contractT6Git(t, bare, "commit-tree", tree, "-p", "refs/heads/main", "-m", "ahead")
	contractT6Git(t, bare, "update-ref", "refs/heads/ahead", ahead)
	_, err = selectPrePRBoundary(ctx, repo, "origin/ahead")
	var fetch *GateRemoteFetchRequiredError
	if !errors.As(err, &fetch) || fetch.Remote != "origin" {
		t.Errorf("remote-only commit = %v", err)
	}
	contractT6Git(t, bare, "symbolic-ref", "HEAD", "refs/heads/ahead")
	_, err = selectPrePRBoundary(ctx, repo, "")
	if !errors.As(err, &fetch) || fetch.Remote != "origin" {
		t.Errorf("remote-only default branch = %v", err)
	}
	contractT6Git(t, bare, "symbolic-ref", "HEAD", "refs/heads/main")
	contractT6Git(t, repo, "push", "-q", "origin", "HEAD:refs/heads/x/refs/heads/main")
	_, err = selectPrePRBoundary(ctx, repo, "")
	var multiline *GitAdvertisedRemoteOutputError
	if !errors.As(err, &multiline) || multiline.Ref != "refs/heads/main" || multiline.Output != head+"\trefs/heads/main\n"+head+"\trefs/heads/x/refs/heads/main" {
		t.Errorf("tail-matching default branch = %v", err)
	}
	contractT6Git(t, bare, "update-ref", "-d", "refs/heads/x/refs/heads/main")
	orphan := contractT6Git(t, repo, "commit-tree", tree, "-m", "orphan")
	contractT6Git(t, repo, "push", "-q", "origin", orphan+":refs/heads/orphan")
	_, err = selectPrePRBoundary(ctx, repo, "origin/orphan")
	contractT6Same(t, "no merge base", baseRefText(err), "untyped: publication base has 0 merge bases; pass --base-ref <remote>/<branch>")

	contractT6Git(t, repo, "push", "-q", "origin", "HEAD:refs/heads/team/main")
	_, err = selectPrePRBoundary(ctx, repo, "main")
	var malformed *GitAdvertisedRemoteOutputError
	if !errors.As(err, &malformed) || malformed.Remote != "origin" || malformed.Ref != "main" || malformed.Output != head+"\trefs/heads/team/main" {
		t.Errorf("tail-matching branch = %v", err)
	}
	contractT6Git(t, bare, "update-ref", "-d", "refs/heads/team/main")

	contractT6Git(t, repo, "remote", "add", "upstream", bare)
	_, err = selectPrePRBoundary(ctx, repo, "main")
	contractT6Same(t, "ambiguous", baseRefText(err), `explicit pre-PR base "main" is missing or ambiguous on advertised remote branches; pass --base-ref <remote>/<branch>`)
	if selection, err := selectPrePRBoundary(ctx, repo, "upstream/main"); err != nil || selection.Remote != "upstream" || selection.Selector != "upstream/main" {
		t.Errorf("prefixed remote = %#v, %v", selection, err)
	}

	contractT6Git(t, bare, "symbolic-ref", "HEAD", "refs/heads/gone")
	_, err = selectPrePRBoundary(ctx, repo, "")
	contractT6Same(t, "default branch missing", baseRefText(err), "publication target default branch is unavailable; pass --base-ref <remote>/<branch>")

	lonely := initSnapshotRepo(t)
	_, err = selectPrePRBoundary(ctx, lonely, "")
	contractT6Same(t, "no remote", baseRefText(err), "publication target remote is not configured; pass --base-ref <remote>/<branch>")
	commit, err := resolveCommit(ctx, lonely, " HEAD ")
	if err != nil || !validGitTree(commit) {
		t.Errorf("resolveCommit = %q, %v", commit, err)
	}
	if _, err := resolveCommit(ctx, lonely, "HEAD^{tree}"); err == nil {
		t.Error("resolveCommit must refuse a non-commit")
	}

	contractT6Git(t, lonely, "config", "remote.origin.url", filepath.Join(canonicalTempDir(t), "missing.git"))
	_, err = selectPrePRBoundary(ctx, lonely, "")
	var gitErr *GitCommandError
	if !strings.HasPrefix(contractT6Err(err), "query publication target default branch: ") || !errors.As(err, &gitErr) {
		t.Errorf("unreachable default remote = %v", err)
	}
	_, err = selectPrePRBoundary(ctx, lonely, "origin/main")
	if !errors.As(err, &gitErr) || strings.HasPrefix(contractT6Err(err), "query") {
		t.Errorf("unreachable prefixed remote returns the raw Git error: %v", err)
	}
	_, err = selectPrePRBoundary(ctx, lonely, "main")
	if !errors.As(err, &gitErr) || errors.Unwrap(err) != nil {
		t.Errorf("unreachable remote for a bare branch returns the joined Git errors: %v", err)
	}
	if joined, ok := err.(interface{ Unwrap() []error }); !ok || len(joined.Unwrap()) != 1 {
		t.Errorf("bare branch error must be an errors.Join of one failure: %T", err)
	}
}

func TestContractT6CanonicalizeReviewerResult(t *testing.T) {
	result, err := CanonicalizeReviewerResult([]byte(`{"subject_hash":"anything","inspection":{"status":"odd","paths":["x"]},"lens":"risk",`+
		`"findings":[{"location":" a.go:1 ","severity":"warning","claim":"c","proof_refs":["a.go:1"]},{"id":"R1-own","lens":"review-risk","location":"b","severity":"SUGGESTION","claim":"d","proof_refs":["b"]}],"evidence":[" ran tests "]}`), LensRisk)
	if err != nil {
		t.Fatal(err)
	}
	want := ReviewerResult{SubjectHash: "anything", Inspection: ArtifactInspection{Status: "odd", Paths: []string{"x"}}, Lens: LensRisk,
		Findings: []Finding{
			{ID: "R1-001", Lens: "risk", Location: "a.go:1", Severity: "WARNING", Claim: "c", ProofRefs: []string{"a.go:1"}},
			{ID: "R1-own", Lens: "risk", Location: "b", Severity: "SUGGESTION", Claim: "d", ProofRefs: []string{"b"}},
		}, Evidence: []string{"ran tests"}}
	if !reflect.DeepEqual(result, want) {
		t.Errorf("result = %#v", result)
	}
	if result, err := CanonicalizeReviewerResult([]byte(`{"findings":[],"evidence":["e"]}`), LensReliability); err != nil || result.Lens != LensReliability {
		t.Errorf("an omitted lens takes the expected lens: %#v, %v", result, err)
	}

	valid := `{"location":"a","severity":"WARNING","claim":"c","proof_refs":["p"]`
	shape := func(err error) string {
		var typed *reviewerResultShapeError
		if !errors.As(err, &typed) {
			return "untyped: " + contractT6Err(err)
		}
		return string(typed.decision) + ": " + typed.message
	}
	for _, tc := range []struct {
		name, payload, lens, want string
	}{
		{"array", `[]`, LensRisk, "untyped: reviewer result does not match the required schema fields"},
		{"two objects", `{"findings":[],"evidence":["e"]} {}`, LensRisk, "untyped: reviewer result does not match the required schema fields"},
		{"unknown field", `{"findings":[],"evidence":["e"],"extra":1}`, LensRisk, `untyped: decode reviewer result: json: unknown field "extra"`},
		{"missing evidence", `{"findings":[]}`, LensRisk, "untyped: reviewer result requires explicit findings and evidence arrays"},
		{"null findings", `{"findings":null,"evidence":[]}`, LensRisk, "untyped: reviewer result requires explicit findings and evidence arrays"},
		{"foreign lens", `{"lens":"review-resilience","findings":[],"evidence":["e"]}`, LensRisk, "untyped: reviewer result does not report the required selected-lens binding"},
		{"null lens", `{"lens":null,"findings":[],"evidence":["e"]}`, LensRisk, "untyped: reviewer result does not report the required selected-lens binding"},
		{"finding lens", `{"findings":[{"lens":"Risk"}],"evidence":["e"]}`, LensRisk, "untyped: reviewer result finding[0] has an invalid explicit lens"},
		{"empty evidence", `{"findings":[],"evidence":[]}`, LensRisk, "untyped: lens result requires explicit findings and concrete evidence"},
		{"unsupported expected", `{"findings":[],"evidence":["e"]}`, "risk", `untyped: unknown review lens "risk"`},
		{"padded expected", `{"findings":[],"evidence":["e"]}`, " review-risk", "binding_mismatch: reviewer result is not bound to the selected lens"},
		{"id schema", `{"findings":[{"id":"X-1",` + valid[1:] + `}],"evidence":["e"]}`, LensRisk, "binding_mismatch: reviewer finding ID does not match the native ASCII schema"},
		{"id prefix", `{"findings":[{"id":"R2-1",` + valid[1:] + `}],"evidence":["e"]}`, LensRisk, "binding_mismatch: reviewer finding ID is not bound to the selected lens: expected_prefix=R1- received_id=R2-1"},
		{"severe", `{"findings":[{"location":"a","severity":"critical","claim":"c","proof_refs":["p"],"evidence_class":"deterministic"}],"evidence":["e"]}`, LensRisk,
			"incomplete: severe reviewer finding requires supported evidence_class and causal_disposition"},
	} {
		_, err := CanonicalizeReviewerResult([]byte(tc.payload), tc.lens)
		contractT6Same(t, tc.name, shape(err), tc.want)
	}
}

func TestContractT6LensMandates(t *testing.T) {
	want := map[string][2]string{
		LensRisk:        {"R1 Risk", "Inspect security, authorization, data exposure or loss, unsafe input handling, secrets, and dependency vulnerabilities. Require backend enforcement and concrete exploit or scanner evidence; do not report hypothetical risk without a reachable impact."},
		LensResilience:  {"R4 Resilience", "Inspect failure handling, rollback or fix-forward behavior, retry safety, graceful degradation, observability, latency, and load. Require a concrete production failure mode or measured impact; do not report generic operational speculation."},
		LensReadability: {"R2 Readability", "Inspect maintainability defects that obscure behavior: misleading names, duplicated or dead logic, unexplained business constants, unsafe complexity, and missing change context. Report style only when it hides a concrete defect or makes the change unsafe to maintain."},
		LensReliability: {"R3 Reliability", "Inspect behavior, tests, boundaries, invalid inputs, failure paths, determinism, and regressions. Require externally observable assertions at the cheapest useful test level; report missing coverage only when it leaves candidate behavior unproved."},
	}
	for lens, texts := range want {
		title, focus, ok := LensMandate(lens)
		if !ok {
			t.Fatalf("%s: no mandate", lens)
		}
		contractT6Same(t, lens+" title", title, texts[0])
		contractT6Same(t, lens+" focus", focus, texts[1])
	}
	for _, lens := range []string{"risk", "", "review-other"} {
		if title, focus, ok := LensMandate(lens); ok || title != "" || focus != "" {
			t.Errorf("LensMandate(%q) must fail closed", lens)
		}
	}
	if len(lensMandates) != 4 {
		t.Errorf("lensMandates has %d entries", len(lensMandates))
	}
}

func TestContractT6EmptyFiles(t *testing.T) {
	for _, name := range []string{"receipt_ref.go", "native_request.go", "publication_range.go"} {
		payload, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		contractT6Same(t, name, string(payload), "package reviewtransaction\n")
	}
}
