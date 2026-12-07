package reviewtransaction

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

// Characterization tests for unit T5 (docs/specs/go/reviewtransaction-t5.md):
// targeted_validation_request.go, corrected_inspection.go and
// correction_plan_request.go. The verification contract this unit also
// covered was unreachable from the CLI and has been deleted.

func contractT5SHA(digit string) string { return "sha256:" + strings.Repeat(digit, 64) }

func contractT5Tree(digit string) string { return strings.Repeat(digit, 40) }

func contractT5JSON(t *testing.T, value any) string {
	t.Helper()
	payload, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(payload)
}

func contractT5Same(t *testing.T, label, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s:\n got: %s\nwant: %s", label, got, want)
	}
}

func contractT5ErrText(t *testing.T, label string, err error, want string) {
	t.Helper()
	if err == nil {
		t.Errorf("%s: got nil error, want %q", label, want)
		return
	}
	if err.Error() != want {
		t.Errorf("%s:\n got: %q\nwant: %q", label, err.Error(), want)
	}
}

func TestContractT5Constants(t *testing.T) {
	got := []string{
		TargetedValidationRequestSchema, TargetedValidationRequestSchemaID,
		CorrectionPlanRequestSchema, CorrectionPlanRequestSchemaID,
		ErrCorrectionPlanRequestUnbuildable.Error(),
	}
	want := []string{
		"lsh.review-targeted-validation-request/v1",
		"https://lsh.dev/contracts/review-integration/v1/schemas/targeted-validation-request.schema.json",
		"lsh.review-correction-plan-request/v1",
		"https://lsh.dev/contracts/review-integration/v1/schemas/correction-plan-request.schema.json",
		"correction plan request cannot be built from admitted authority",
	}
	if !reflect.DeepEqual(got, want) {
		for index := range want {
			if index < len(got) && got[index] != want[index] {
				t.Errorf("constant %d = %q, want %q", index, got[index], want[index])
			}
		}
	}
}

func contractT5Finding(id string) Finding {
	return Finding{ID: id, Lens: "risk", Location: id + ".go:1", Severity: "BLOCKER", Claim: "claim " + id, ProofRefs: []string{id + ".go:1"}}
}

func contractT5Targeted(legacy bool) TargetedValidationRequest {
	request := TargetedValidationRequest{
		Schema: TargetedValidationRequestSchema, LineageID: "lineage-one", ExpectedRevision: contractT5SHA("1"),
		TargetIdentity: contractT5SHA("2"), FixFindingIDs: []string{"f1", "f2"},
		Projection: ProjectionWorkspace, CorrectionCandidateTree: contractT5Tree("b"),
		CorrectionTargetIdentity: contractT5SHA("3"), CorrectionPaths: []string{"a.go", "b/c.go"},
		CorrectionPathsDigest: contractT5PathsDigest,
	}
	if !legacy {
		request.PolicyContent = "policy text"
		request.FixFindings = []Finding{contractT5Finding("f1"), contractT5Finding("f2")}
		request.FixClassifications = []FindingEvidence{
			{FindingID: "f1", Severity: "BLOCKER", Class: EvidenceDeterministic, Causality: CausalIntroduced, Proof: "proof one"},
			{FindingID: "f2", Class: EvidenceInferential, Proof: "proof two"},
		}
	}
	request.RequestHash = targetedValidationRequestHash(request)
	return request
}

func TestContractT5TargetedValidationRequestFormat(t *testing.T) {
	full := contractT5Targeted(false)
	contractT5Same(t, "full hash", full.RequestHash, contractT5TargetedHash)
	contractT5Same(t, "full JSON", contractT5JSON(t, full),
		`{"schema":"lsh.review-targeted-validation-request/v1","request_hash":"`+contractT5TargetedHash+`","lineage_id":"lineage-one","expected_revision":"sha256:1111111111111111111111111111111111111111111111111111111111111111","target_identity":"sha256:2222222222222222222222222222222222222222222222222222222222222222","fix_finding_ids":["f1","f2"],"policy_content":"policy text","fix_findings":[{"id":"f1","lens":"risk","location":"f1.go:1","severity":"BLOCKER","claim":"claim f1","proof_refs":["f1.go:1"]},{"id":"f2","lens":"risk","location":"f2.go:1","severity":"BLOCKER","claim":"claim f2","proof_refs":["f2.go:1"]}],"fix_classifications":[{"finding_id":"f1","severity":"BLOCKER","class":"deterministic","causal_disposition":"introduced","proof":"proof one"},{"finding_id":"f2","class":"inferential","proof":"proof two"}],"projection":"workspace","correction_candidate_tree":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","correction_target_identity":"sha256:3333333333333333333333333333333333333333333333333333333333333333","correction_paths":["a.go","b/c.go"],"correction_paths_digest":"`+contractT5PathsDigest+`"}`)
	legacy := contractT5Targeted(true)
	contractT5Same(t, "legacy hash", legacy.RequestHash, contractT5TargetedLegacyHash)
	contractT5Same(t, "legacy JSON", contractT5JSON(t, legacy),
		`{"schema":"lsh.review-targeted-validation-request/v1","request_hash":"`+contractT5TargetedLegacyHash+`","lineage_id":"lineage-one","expected_revision":"sha256:1111111111111111111111111111111111111111111111111111111111111111","target_identity":"sha256:2222222222222222222222222222222222222222222222222222222222222222","fix_finding_ids":["f1","f2"],"policy_content":"","fix_findings":null,"fix_classifications":null,"projection":"workspace","correction_candidate_tree":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","correction_target_identity":"sha256:3333333333333333333333333333333333333333333333333333333333333333","correction_paths":["a.go","b/c.go"],"correction_paths_digest":"`+contractT5PathsDigest+`"}`)
	// The hash preimage omits empty policy/findings/classifications and the hash itself.
	preimage := `{"schema":"lsh.review-targeted-validation-request/v1","lineage_id":"lineage-one","expected_revision":"sha256:1111111111111111111111111111111111111111111111111111111111111111","target_identity":"sha256:2222222222222222222222222222222222222222222222222222222222222222","fix_finding_ids":["f1","f2"],"projection":"workspace","correction_candidate_tree":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","correction_target_identity":"sha256:3333333333333333333333333333333333333333333333333333333333333333","correction_paths":["a.go","b/c.go"],"correction_paths_digest":"` + contractT5PathsDigest + `"}`
	sum := sha256.Sum256(append([]byte("lsh.review-targeted-validation-request/v1\x00"), preimage...))
	contractT5Same(t, "legacy hash construction", "sha256:"+hex.EncodeToString(sum[:]), contractT5TargetedLegacyHash)
	// Paths digest: "lsh.paths/v1\x00" then <decimal length>\x00<path>\x00 per path.
	pathsSum := sha256.Sum256([]byte("lsh.paths/v1\x004\x00a.go\x006\x00b/c.go\x00"))
	contractT5Same(t, "paths digest construction", "sha256:"+hex.EncodeToString(pathsSum[:]), contractT5PathsDigest)

	var decoded TargetedValidationRequest
	if err := json.Unmarshal([]byte(contractT5JSON(t, legacy)), &decoded); err != nil {
		t.Fatal(err)
	}
	if err := ValidateTargetedValidationRequest(decoded); err != nil {
		t.Errorf("decoded legacy request: %v", err)
	}
	if err := ValidateTargetedValidationRequest(full); err != nil {
		t.Errorf("full request: %v", err)
	}
	staged := contractT5Targeted(false)
	staged.Projection = ProjectionStaged
	staged.RequestHash = targetedValidationRequestHash(staged)
	if err := ValidateTargetedValidationRequest(staged); err != nil {
		t.Errorf("staged request: %v", err)
	}
}

func TestContractT5TargetedValidationRequestValidation(t *testing.T) {
	const (
		identity  = "targeted validation request identity is incomplete"
		content   = "targeted validation request content binding is incomplete"
		ids       = "targeted validation request finding IDs are not canonical"
		paths     = "targeted validation request correction paths do not match their digest"
		causalCov = "targeted validation request causal evidence does not cover every fix finding"
		causalOrd = "targeted validation request causal evidence is not ordered by fix finding IDs"
	)
	cases := []struct {
		name   string
		legacy bool
		mutate func(*TargetedValidationRequest)
		rehash bool
		want   string
	}{
		{"schema", false, func(r *TargetedValidationRequest) { r.Schema = "x" }, false, identity},
		{"lineage", false, func(r *TargetedValidationRequest) { r.LineageID = "Lineage" }, false, identity},
		{"hash shape", false, func(r *TargetedValidationRequest) { r.RequestHash = "" }, false, content},
		{"revision", false, func(r *TargetedValidationRequest) { r.ExpectedRevision = "x" }, false, content},
		{"target", false, func(r *TargetedValidationRequest) { r.TargetIdentity = "x" }, false, content},
		{"correction target", false, func(r *TargetedValidationRequest) { r.CorrectionTargetIdentity = "x" }, false, content},
		{"paths digest shape", false, func(r *TargetedValidationRequest) { r.CorrectionPathsDigest = "x" }, false, content},
		{"tree", false, func(r *TargetedValidationRequest) { r.CorrectionCandidateTree = "x" }, false, "targeted validation request candidate tree is invalid"},
		{"empty projection", false, func(r *TargetedValidationRequest) { r.Projection = "" }, false, "targeted validation request projection is invalid"},
		{"no ids", false, func(r *TargetedValidationRequest) { r.FixFindingIDs = []string{} }, false, ids},
		{"unsorted ids", false, func(r *TargetedValidationRequest) { r.FixFindingIDs = []string{"f2", "f1"} }, false, ids},
		{"padded id", false, func(r *TargetedValidationRequest) { r.FixFindingIDs = []string{" f1", "f2"} }, false, ids},
		{"duplicate id", false, func(r *TargetedValidationRequest) { r.FixFindingIDs = []string{"f1", "f1"} }, false, ids},
		{"no paths", false, func(r *TargetedValidationRequest) { r.CorrectionPaths = []string{} }, false, paths},
		{"unsorted paths", false, func(r *TargetedValidationRequest) { r.CorrectionPaths = []string{"b/c.go", "a.go"} }, false, paths},
		{"digest mismatch", false, func(r *TargetedValidationRequest) { r.CorrectionPaths = []string{"a.go"} }, false, paths},
		{"dot path", false, func(r *TargetedValidationRequest) {
			r.CorrectionPaths = []string{"./a.go"}
			r.CorrectionPathsDigest = contractT5DotPathDigest
		}, false, "targeted validation request correction path is not repository-relative"},
		{"missing classification", false, func(r *TargetedValidationRequest) { r.FixClassifications = r.FixClassifications[:1] }, false, causalCov},
		{"policy only", true, func(r *TargetedValidationRequest) { r.PolicyContent = "p" }, false, causalCov},
		{"empty findings slice", true, func(r *TargetedValidationRequest) { r.FixFindings = []Finding{} }, false, causalCov},
		{"misordered", false, func(r *TargetedValidationRequest) {
			r.FixFindings = []Finding{r.FixFindings[1], r.FixFindings[0]}
		}, false, causalOrd},
		{"classification id", false, func(r *TargetedValidationRequest) {
			r.FixClassifications = append([]FindingEvidence(nil), r.FixClassifications...)
			r.FixClassifications[1].FindingID = "f3"
		}, false, causalOrd},
		{"tampered", false, func(r *TargetedValidationRequest) { r.PolicyContent = "other" }, false, "targeted validation request hash does not match its binding"},
	}
	for _, tc := range cases {
		request := contractT5Targeted(tc.legacy)
		tc.mutate(&request)
		if tc.rehash {
			request.RequestHash = targetedValidationRequestHash(request)
		}
		contractT5ErrText(t, tc.name, ValidateTargetedValidationRequest(request), tc.want)
	}
	_, err := ResolveCorrectedCandidateInspection(context.Background(), t.TempDir(), "rctx1:anything", TargetedValidationRequest{})
	contractT5ErrText(t, "inspection invalid request", err, "corrected candidate inspection request is invalid")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := BuildTargetedValidationRequest(ctx, t.TempDir(), CompactState{}, ""); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled BuildTargetedValidationRequest = %v", err)
	}
	if _, err := BuildTargetedValidationRequestFromSnapshot(ctx, t.TempDir(), CompactState{}, "", Snapshot{}); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled BuildTargetedValidationRequestFromSnapshot = %v", err)
	}
}

func contractT5PlanRequest() CorrectionPlanRequest {
	request := CorrectionPlanRequest{
		Schema: CorrectionPlanRequestSchema, LineageID: "lineage-one", ExpectedRevision: contractT5SHA("1"),
		TargetIdentity: contractT5SHA("2"), CorrectionBudget: 40, FixFindingIDs: []string{"f1"},
		Findings: []CorrectionPlanFinding{{
			ID: "f1", Lens: "risk", Location: "a.go:1", Severity: "BLOCKER", Claim: "claim",
			ProofRefs: []string{"a.go:1"}, Evidence: "evidence", EvidenceClass: EvidenceDeterministic,
			CausalDisposition: CausalIntroduced,
		}},
	}
	request.RequestHash = correctionPlanRequestHash(request)
	return request
}

func TestContractT5CorrectionPlanRequest(t *testing.T) {
	request := contractT5PlanRequest()
	contractT5Same(t, "plan request JSON", contractT5JSON(t, request),
		`{"schema":"lsh.review-correction-plan-request/v1","request_hash":"`+contractT5PlanRequestHash+`","lineage_id":"lineage-one","expected_revision":"sha256:1111111111111111111111111111111111111111111111111111111111111111","target_identity":"sha256:2222222222222222222222222222222222222222222222222222222222222222","correction_budget":40,"fix_finding_ids":["f1"],"findings":[{"id":"f1","lens":"risk","location":"a.go:1","severity":"BLOCKER","claim":"claim","proof_refs":["a.go:1"],"evidence":"evidence","evidence_class":"deterministic","causal_disposition":"introduced"}]}`)
	preimage := `{"schema":"lsh.review-correction-plan-request/v1","lineage_id":"lineage-one","expected_revision":"sha256:1111111111111111111111111111111111111111111111111111111111111111","target_identity":"sha256:2222222222222222222222222222222222222222222222222222222222222222","correction_budget":40,"fix_finding_ids":["f1"],"findings":[{"id":"f1","lens":"risk","location":"a.go:1","severity":"BLOCKER","claim":"claim","proof_refs":["a.go:1"],"evidence":"evidence","evidence_class":"deterministic","causal_disposition":"introduced"}]}`
	sum := sha256.Sum256(append([]byte("lsh.review-correction-plan-request/v1\x00"), preimage...))
	contractT5Same(t, "plan request hash construction", "sha256:"+hex.EncodeToString(sum[:]), contractT5PlanRequestHash)
	if err := ValidateCorrectionPlanRequest(request); err != nil {
		t.Fatalf("valid plan request: %v", err)
	}
	const (
		identity   = "correction plan request identity is incomplete"
		budget     = "correction plan request budget is invalid"
		ids        = "correction plan request finding IDs are not canonical"
		actionable = "correction plan request contains a non-actionable finding"
	)
	accepted := []func(*CorrectionPlanRequest){
		func(r *CorrectionPlanRequest) { r.CorrectionBudget = 200 },
		func(r *CorrectionPlanRequest) { r.CorrectionBudget = 1 },
		func(r *CorrectionPlanRequest) { r.Findings[0].Severity = "WARNING" },
		func(r *CorrectionPlanRequest) { r.Findings[0].Lens = "style" },
		func(r *CorrectionPlanRequest) { r.Findings[0].EvidenceClass = EvidenceInsufficient },
		func(r *CorrectionPlanRequest) { r.Findings[0].CausalDisposition = CausalBehaviorActivated },
		func(r *CorrectionPlanRequest) { r.Findings[0].CausalDisposition = CausalWorsened },
	}
	for index, mutate := range accepted {
		value := contractT5PlanRequest()
		mutate(&value)
		value.RequestHash = correctionPlanRequestHash(value)
		if err := ValidateCorrectionPlanRequest(value); err != nil {
			t.Errorf("accepted row %d: %v", index, err)
		}
	}
	cases := []struct {
		name   string
		mutate func(*CorrectionPlanRequest)
		want   string
	}{
		{"schema", func(r *CorrectionPlanRequest) { r.Schema = "x" }, identity},
		{"lineage", func(r *CorrectionPlanRequest) { r.LineageID = "a--b" }, identity},
		{"hash", func(r *CorrectionPlanRequest) { r.RequestHash = "" }, identity},
		{"revision", func(r *CorrectionPlanRequest) { r.ExpectedRevision = "" }, identity},
		{"target", func(r *CorrectionPlanRequest) { r.TargetIdentity = "" }, identity},
		{"budget zero", func(r *CorrectionPlanRequest) { r.CorrectionBudget = 0 }, budget},
		{"budget over", func(r *CorrectionPlanRequest) { r.CorrectionBudget = 201 }, budget},
		{"no ids", func(r *CorrectionPlanRequest) { r.FixFindingIDs = nil }, ids},
		{"count", func(r *CorrectionPlanRequest) { r.FixFindingIDs = []string{"f1", "f2"} }, ids},
		{"unsorted", func(r *CorrectionPlanRequest) {
			r.FixFindingIDs = []string{"f2", "f1"}
			r.Findings = append(r.Findings, r.Findings[0])
		}, ids},
		{"id mismatch", func(r *CorrectionPlanRequest) { r.Findings[0].ID = "f9" }, actionable},
		{"severity", func(r *CorrectionPlanRequest) { r.Findings[0].Severity = "INFO" }, actionable},
		{"lens", func(r *CorrectionPlanRequest) { r.Findings[0].Lens = " " }, actionable},
		{"no proof", func(r *CorrectionPlanRequest) { r.Findings[0].ProofRefs = nil }, actionable},
		{"placeholder proof", func(r *CorrectionPlanRequest) { r.Findings[0].ProofRefs = []string{"N/A"} }, actionable},
		{"placeholder evidence", func(r *CorrectionPlanRequest) { r.Findings[0].Evidence = "TBD" }, actionable},
		{"class", func(r *CorrectionPlanRequest) { r.Findings[0].EvidenceClass = "" }, actionable},
		{"causality", func(r *CorrectionPlanRequest) { r.Findings[0].CausalDisposition = CausalPreExisting }, actionable},
		{"tampered", func(r *CorrectionPlanRequest) { r.Findings[0].Claim = "other" }, "correction plan request hash does not match its binding"},
	}
	for _, tc := range cases {
		value := contractT5PlanRequest()
		tc.mutate(&value)
		contractT5ErrText(t, tc.name, ValidateCorrectionPlanRequest(value), tc.want)
	}

	_, err := BuildCorrectionPlanRequest(CompactState{}, "x")
	contractT5ErrText(t, "build revision", err, "correction plan request requires the exact compact capture phase")
	_, err = BuildCorrectionPlanRequest(CompactState{}, "")
	contractT5ErrText(t, "build state", err, "correction plan request requires an available compact correction")
	_, err = BuildCorrectionPlanRequest(CompactState{State: StateCorrectionRequired}, "")
	contractT5ErrText(t, "build no findings", err, "correction plan request requires an available compact correction")
	_, err = BuildCorrectionPlanRequest(CompactState{State: StateCorrectionRequired, FixFindingIDs: []string{"b", "a"}}, "")
	contractT5ErrText(t, "build unsorted", err, "correction plan request finding IDs are not canonical")
	if errors.Is(err, ErrCorrectionPlanRequestUnbuildable) {
		t.Error("an authority refusal must not be classified unbuildable")
	}

	cause := errors.New("correction plan request budget is invalid")
	wrapped := correctionPlanRequestUnbuildableError{cause: cause}
	if wrapped.Error() != cause.Error() || !errors.Is(wrapped, ErrCorrectionPlanRequestUnbuildable) || !errors.Is(wrapped, cause) {
		t.Errorf("unbuildable error = %q", wrapped.Error())
	}
}

func TestContractT5ErrorTypes(t *testing.T) {
	cause := errors.New("context missing")
	contextErr := &CorrectedCandidateInspectionRepositoryContextError{cause: cause}
	if contextErr.Error() != "context missing" || !errors.Is(contextErr, cause) || errors.Unwrap(contextErr) != cause {
		t.Errorf("context error = %q", contextErr.Error())
	}
}

const (
	contractT5PathsDigest        = "sha256:2da66b13de259216e025084ae584e69bedbeff1dfc29cf0b49680273eec3db31"
	contractT5DotPathDigest      = "sha256:810409fd259731a7d144644f69ba786ece1e4185073c48d0d5264743c9ab501b"
	contractT5TargetedHash       = "sha256:7cb914c97703c035a1260a70c8b2ef829d7592b82cf108132a82b25153270571"
	contractT5TargetedLegacyHash = "sha256:29583a723c246a69703464e012464f3c311d4e651cd8bd888662fb5bd4805567"
	contractT5PlanRequestHash    = "sha256:bf46e36cfdcabb9c4762fd8eae84daf089a77a62fa771208638def6197862b75"
)
