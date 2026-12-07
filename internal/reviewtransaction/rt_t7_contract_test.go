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

// Characterization tests for unit T7 (docs/specs/go/reviewtransaction-t7.md):
// artifact_admission.go, artifact_subject.go, compact_reviewer_capture.go,
// advisory_disposition.go.

func contractT7SHA(digit string) string { return "sha256:" + strings.Repeat(digit, 64) }

func contractT7Tree(digit string) string { return strings.Repeat(digit, 40) }

func contractT7Same(t *testing.T, label, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s:\n got: %s\nwant: %s", label, got, want)
	}
}

func contractT7Err(err error) string {
	if err == nil {
		return "<nil>"
	}
	return err.Error()
}

func contractT7JSON(t *testing.T, value any) string {
	t.Helper()
	payload, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(payload)
}

// contractT7Digest recomputes a domain-separated digest independently:
// "sha256:" + hex(SHA-256(domain || 0x00 || payload)).
func contractT7Digest(domain, payload string) string {
	sum := sha256.Sum256([]byte(domain + "\x00" + payload))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func contractT7Compact(t *testing.T, value []byte) string {
	t.Helper()
	compacted, err := canonicalCompactRoleValue(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(compacted)
}

func contractT7Plain(payload string) string {
	sum := sha256.Sum256([]byte(payload))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func contractT7Manifest() []ChangedPathManifestEntry {
	return []ChangedPathManifestEntry{
		{Path: "internal/a.go", Status: CandidatePathModified, OldMode: "100644", NewMode: "100644"},
		{Path: "internal/b.go", Status: CandidatePathAdded, OldMode: "000000", NewMode: "100644"},
	}
}

// contractT7Subject is a hand-built subject whose hash is recomputed by the
// code under test.
func contractT7Subject(correction string) ArtifactSubject {
	subject := ArtifactSubject{
		Schema: ArtifactSubjectSchema, LineageID: "review-contract", AuthorityRevision: contractT7SHA("2"),
		TargetIdentity: contractT7SHA("3"), BaseTree: contractT7Tree("a"), CandidateTree: contractT7Tree("b"),
		ChangedPathManifestSHA256: contractT7SHA("4"), Lens: LensReliability, SelectedOrder: 1,
		CorrectionTargetIdentity: correction,
	}
	subject.SubjectHash = artifactSubjectHash(subject)
	return subject
}

func TestContractT7Constants(t *testing.T) {
	got := []string{
		ArtifactAdmissionSchema, ArtifactSubjectSchema,
		string(ArtifactAdmissionCompleted), string(ArtifactAdmissionIncomplete), string(ArtifactAdmissionAmbiguous),
		string(ArtifactAdmissionOutOfScope), string(ArtifactAdmissionBindingMismatch),
		string(ArtifactInspectionCompleted), string(ArtifactInspectionUnavailable),
		string(ValidationInspectionCompleted), string(ValidationInspectionUnavailable),
		string(EvidenceDerivationComplete), string(EvidenceDerivationDegraded),
		string(AdvisoryInformational), string(AdvisoryFollowUp), string(AdvisoryRefuted),
		artifactFindingID.String(), artifactAdmissionLocationSuffix.String(),
		ErrCapturedReviewerResultSlotConflict.Error(),
	}
	want := []string{
		"lsh.review-artifact-admission/v1", "lsh.review-artifact-subject/v2",
		"completed", "incomplete", "ambiguous", "out_of_scope", "binding_mismatch",
		"completed", "unavailable", "completed", "unavailable", "complete", "degraded",
		"informational", "follow_up", "refuted",
		`^R[1-4]-[A-Za-z0-9][A-Za-z0-9._-]*$`, `^[A-Za-z0-9+,.-]*$`,
		"captured reviewer result slot conflicts with different canonical bytes",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("constants = %q", got)
	}
	contractT7Same(t, "recapture continuation", artifactRecaptureContinuation,
		"the rejected admission did not consume the lens slot, so re-run the lens and invoke lsh review capture-result again on the same lineage")
	contractT7Same(t, "advisory statement", AdvisoryStatement,
		"This review is approved and its receipt stands. Every finding listed here is non-blocking: none opened a correction, none reopens this review, and no correction transition is offered for this candidate. Treat them as separate later work, never as a reason to re-run review on this candidate.")
	contractT7Same(t, "non-blocking statement", NonBlockingStatement,
		"Every finding listed here is non-blocking: it is not a finding to correct and not an unresolved finding that stopped this review, and it needs no correction in this review. A `follow_up` finding is separate later work; a `refuted` finding needs none.")
	if compactReviewerResultSizeLimit != 4<<20 || AdmittedReviewerResultSchema != "lsh.review-admitted-result/v2" {
		t.Errorf("borrowed constants = %d %q", compactReviewerResultSizeLimit, AdmittedReviewerResultSchema)
	}
}

func TestContractT7SubjectHash(t *testing.T) {
	subject := contractT7Subject("")
	preimage := `{"schema":"lsh.review-artifact-subject/v2","lineage_id":"review-contract","authority_revision":"` + contractT7SHA("2") +
		`","target_identity":"` + contractT7SHA("3") + `","base_tree":"` + contractT7Tree("a") + `","candidate_tree":"` + contractT7Tree("b") +
		`","changed_path_manifest_sha256":"` + contractT7SHA("4") + `","lens":"review-reliability","selected_order":1}`
	contractT7Same(t, "subject hash construction", subject.SubjectHash, contractT7Digest("lsh.review-artifact-subject/v2", preimage))
	contractT7Same(t, "subject hash literal", subject.SubjectHash, "sha256:116ad589503ad8e07dc52583de2333ef7bffa7544f07c8ce9521843fb7041202")

	corrected := contractT7Subject(contractT7SHA("5"))
	correctedPreimage := strings.TrimSuffix(preimage, "}") + `,"correction_target_identity":"` + contractT7SHA("5") + `"}`
	contractT7Same(t, "corrected subject hash", corrected.SubjectHash, contractT7Digest("lsh.review-artifact-subject/v2", correctedPreimage))
	contractT7Same(t, "corrected subject hash literal", corrected.SubjectHash, "sha256:5777e9c536ed3238322eb034a8197cfe7c75fe930cb5a5569a06ccd7f24d0a74")

	// subject_hash and candidate_diff_sha256 are not part of the preimage, and
	// the preimage uses the subject's own schema value.
	varied := subject
	varied.SubjectHash, varied.CandidateDiffSHA256 = contractT7SHA("f"), contractT7SHA("e")
	contractT7Same(t, "hash ignores subject_hash and candidate diff", artifactSubjectHash(varied), subject.SubjectHash)
	empty := subject
	empty.BaseTree, empty.CandidateTree, empty.Schema = "", "", "other"
	contractT7Same(t, "empty trees keep their keys", artifactSubjectHash(empty), contractT7Digest("lsh.review-artifact-subject/v2",
		strings.Replace(strings.Replace(preimage, `"base_tree":"`+contractT7Tree("a")+`","candidate_tree":"`+contractT7Tree("b")+`"`, `"base_tree":"","candidate_tree":""`, 1),
			`"schema":"lsh.review-artifact-subject/v2"`, `"schema":"other"`, 1)))

	contractT7Same(t, "subject JSON", contractT7JSON(t, subject),
		`{"schema":"lsh.review-artifact-subject/v2","subject_hash":"`+subject.SubjectHash+`","lineage_id":"review-contract","authority_revision":"`+contractT7SHA("2")+
			`","target_identity":"`+contractT7SHA("3")+`","base_tree":"`+contractT7Tree("a")+`","candidate_tree":"`+contractT7Tree("b")+
			`","changed_path_manifest_sha256":"`+contractT7SHA("4")+`","lens":"review-reliability","selected_order":1}`)
	if err := ValidateArtifactSubject(subject); err != nil {
		t.Errorf("valid subject = %v", err)
	}
	if err := ValidateArtifactSubject(corrected); err != nil {
		t.Errorf("valid corrected subject = %v", err)
	}

	cases := []struct {
		name   string
		mutate func(*ArtifactSubject)
		want   string
	}{
		{"lineage", func(s *ArtifactSubject) { s.LineageID = "Bad" }, "artifact subject identity is incomplete"},
		{"revision", func(s *ArtifactSubject) { s.AuthorityRevision = "sha256:x" }, "artifact subject identity is incomplete"},
		{"target", func(s *ArtifactSubject) { s.TargetIdentity = "" }, "artifact subject identity is incomplete"},
		{"manifest", func(s *ArtifactSubject) { s.ChangedPathManifestSHA256 = "" }, "artifact subject identity is incomplete"},
		{"lens", func(s *ArtifactSubject) { s.Lens = "reliability" }, "artifact subject identity is incomplete"},
		{"order", func(s *ArtifactSubject) { s.SelectedOrder = -1 }, "artifact subject identity is incomplete"},
		{"correction", func(s *ArtifactSubject) { s.CorrectionTargetIdentity = "x" }, "artifact subject identity is incomplete"},
		{"schema before trees", func(s *ArtifactSubject) { s.Schema, s.BaseTree = "lsh.review-artifact-subject/v1", "" }, "artifact subject schema is unsupported"},
		{"candidate diff", func(s *ArtifactSubject) { s.CandidateDiffSHA256 = contractT7SHA("6") }, "artifact subject tree identity is incomplete"},
		{"zero tree", func(s *ArtifactSubject) { s.BaseTree = contractT7Tree("0") }, "artifact subject tree identity is incomplete"},
		{"uppercase tree", func(s *ArtifactSubject) { s.CandidateTree = contractT7Tree("B") }, "artifact subject tree identity is incomplete"},
		{"hash shape", func(s *ArtifactSubject) { s.SubjectHash = "" }, "artifact subject hash does not match its binding"},
		{"hash mismatch", func(s *ArtifactSubject) { s.SelectedOrder = 0 }, "artifact subject hash does not match its binding"},
	}
	for _, tc := range cases {
		mutated := contractT7Subject("")
		tc.mutate(&mutated)
		contractT7Same(t, tc.name, contractT7Err(ValidateArtifactSubject(mutated)), tc.want)
	}
	sha256Tree := contractT7Subject("")
	sha256Tree.BaseTree, sha256Tree.CandidateTree = strings.Repeat("c", 64), strings.Repeat("d", 64)
	sha256Tree.SubjectHash = artifactSubjectHash(sha256Tree)
	if err := ValidateArtifactSubject(sha256Tree); err != nil {
		t.Errorf("64-hex trees = %v", err)
	}
}

func TestContractT7ManifestDigest(t *testing.T) {
	digest, err := ChangedPathManifestDigest(contractT7Manifest())
	if err != nil {
		t.Fatal(err)
	}
	payload := `[{"path":"internal/a.go","status":"M","old_mode":"100644","new_mode":"100644","deleted":false,"type_changed":false,"mode_only":false,"intended_untracked":false},` +
		`{"path":"internal/b.go","status":"A","old_mode":"000000","new_mode":"100644","deleted":false,"type_changed":false,"mode_only":false,"intended_untracked":false}]`
	contractT7Same(t, "manifest JSON", contractT7JSON(t, contractT7Manifest()), payload)
	contractT7Same(t, "manifest digest construction", digest, contractT7Digest("lsh.review-changed-path-manifest/v1", payload))
	contractT7Same(t, "manifest digest literal", digest, "sha256:a8eae5cb57b058bd4d8cee8822477d6d4f43c74e4787e8cff0c9bad45372d7c4")
	empty, err := ChangedPathManifestDigest([]ChangedPathManifestEntry{})
	if err != nil {
		t.Fatal(err)
	}
	contractT7Same(t, "empty manifest digest", empty, contractT7Digest("lsh.review-changed-path-manifest/v1", "[]"))
	contractT7Same(t, "empty manifest digest literal", empty, "sha256:71e8d93aae0e05fc570092b94f5b19beb06e964fc8ab4f2a26cb02f619d69d59")
	_, err = ChangedPathManifestDigest(nil)
	contractT7Same(t, "nil manifest", contractT7Err(err), "frozen candidate changed-path manifest is missing")
	unsorted := contractT7Manifest()
	unsorted[0], unsorted[1] = unsorted[1], unsorted[0]
	_, err = ChangedPathManifestDigest(unsorted)
	contractT7Same(t, "unsorted manifest", contractT7Err(err), "frozen candidate changed-path manifest is not canonical")
}

func contractT7State() (CompactState, FrozenCandidateContext) {
	state := CompactState{
		LineageID: "review-contract", SelectedLenses: []string{LensRisk, LensReliability},
		InitialSnapshot: Snapshot{Identity: contractT7SHA("3"), BaseTree: contractT7Tree("a"), CandidateTree: contractT7Tree("b"), Paths: []string{"internal/a.go", "internal/b.go"}},
	}
	frozen := FrozenCandidateContext{BaseTree: contractT7Tree("a"), CandidateTree: contractT7Tree("b"), ChangedPathManifest: contractT7Manifest()}
	return state, frozen
}

func TestContractT7NewArtifactSubject(t *testing.T) {
	state, frozen := contractT7State()
	manifestDigest, _ := ChangedPathManifestDigest(contractT7Manifest())
	subject, err := NewArtifactSubject(state, contractT7SHA("2"), frozen, LensReliability, 1, "")
	if err != nil {
		t.Fatal(err)
	}
	want := contractT7Subject("")
	want.ChangedPathManifestSHA256 = manifestDigest
	want.SubjectHash = artifactSubjectHash(want)
	if subject != want {
		t.Errorf("subject = %#v\nwant %#v", subject, want)
	}
	cases := []struct {
		name   string
		mutate func(*CompactState, *FrozenCandidateContext, *string, *string, *int, *string)
		want   string
	}{
		{"lineage", func(s *CompactState, _ *FrozenCandidateContext, _, _ *string, _ *int, _ *string) { s.LineageID = "" }, "artifact subject authority binding is incomplete"},
		{"revision", func(_ *CompactState, _ *FrozenCandidateContext, revision, _ *string, _ *int, _ *string) {
			*revision = "x"
		}, "artifact subject authority binding is incomplete"},
		{"snapshot identity", func(s *CompactState, _ *FrozenCandidateContext, _, _ *string, _ *int, _ *string) {
			s.InitialSnapshot.Identity = ""
		}, "artifact subject authority binding is incomplete"},
		{"order range", func(_ *CompactState, _ *FrozenCandidateContext, _, _ *string, order *int, _ *string) { *order = 2 }, "artifact subject does not bind a selected lens slot"},
		{"lens mismatch", func(_ *CompactState, _ *FrozenCandidateContext, _, lens *string, _ *int, _ *string) { *lens = LensRisk }, "artifact subject does not bind a selected lens slot"},
		{"unsupported lens", func(s *CompactState, _ *FrozenCandidateContext, _, lens *string, _ *int, _ *string) {
			s.SelectedLenses[1], *lens = "reliability", "reliability"
		}, "artifact subject does not bind a selected lens slot"},
		{"correction", func(_ *CompactState, _ *FrozenCandidateContext, _, _ *string, _ *int, correction *string) {
			*correction = "x"
		}, "artifact subject correction identity is invalid"},
		{"tree mismatch", func(_ *CompactState, f *FrozenCandidateContext, _, _ *string, _ *int, _ *string) {
			f.CandidateTree = contractT7Tree("c")
		}, "artifact subject trees do not match the frozen snapshot"},
		{"zero tree", func(s *CompactState, f *FrozenCandidateContext, _, _ *string, _ *int, _ *string) {
			s.InitialSnapshot.BaseTree, f.BaseTree = contractT7Tree("0"), contractT7Tree("0")
		}, "artifact subject trees do not match the frozen snapshot"},
		{"manifest invalid", func(_ *CompactState, f *FrozenCandidateContext, _, _ *string, _ *int, _ *string) {
			f.ChangedPathManifest = nil
		}, "frozen candidate changed-path manifest is missing"},
		{"paths mismatch", func(s *CompactState, _ *FrozenCandidateContext, _, _ *string, _ *int, _ *string) {
			s.InitialSnapshot.Paths = []string{"internal/a.go"}
		}, "artifact subject manifest does not match the frozen snapshot paths"},
	}
	for _, tc := range cases {
		state, frozen := contractT7State()
		revision, lens, order, correction := contractT7SHA("2"), LensReliability, 1, ""
		tc.mutate(&state, &frozen, &revision, &lens, &order, &correction)
		got, err := NewArtifactSubject(state, revision, frozen, lens, order, correction)
		contractT7Same(t, tc.name, contractT7Err(err), tc.want)
		if got != (ArtifactSubject{}) {
			t.Errorf("%s: subject = %#v, want zero", tc.name, got)
		}
	}
}

func contractT7Admission(subject ArtifactSubject) ArtifactAdmission {
	return ArtifactAdmission{
		Schema: ArtifactAdmissionSchema, Decision: ArtifactAdmissionCompleted, SubjectHash: subject.SubjectHash,
		RawSHA256: contractT7SHA("7"), CanonicalSHA256: contractT7SHA("8"), ResultHash: contractT7SHA("9"),
		CandidateCausalFindingIDs: []string{"R1-a", "R2-b"},
	}
}

func TestContractT7AdmissionValidate(t *testing.T) {
	subject := contractT7Subject("")
	admission := contractT7Admission(subject)
	if err := admission.Validate(subject, nil); err != nil {
		t.Fatalf("valid admission = %v", err)
	}
	contractT7Same(t, "admission JSON", contractT7JSON(t, admission),
		`{"schema":"lsh.review-artifact-admission/v1","decision":"completed","subject_hash":"`+subject.SubjectHash+`","raw_sha256":"`+contractT7SHA("7")+
			`","canonical_sha256":"`+contractT7SHA("8")+`","result_hash":"`+contractT7SHA("9")+`","candidate_causal_finding_ids":["R1-a","R2-b"]}`)
	contractT7Same(t, "rejected admission JSON", contractT7JSON(t, ArtifactAdmission{Decision: ArtifactAdmissionIncomplete, Diagnostic: "d",
		DowngradedCausalFindings: []ArtifactAdmissionCausalDowngrade{{FindingID: "R1-x", Reason: "unverified_location"}}}),
		`{"schema":"","decision":"incomplete","subject_hash":"","raw_sha256":"","canonical_sha256":"","candidate_causal_finding_ids":null,"downgraded_causal_findings":[{"finding_id":"R1-x","reason":"unverified_location"}],"diagnostic":"d"}`)

	canonical := []byte("{\"x\":1}\n")
	cases := []struct {
		name    string
		mutate  func(*ArtifactAdmission, *ArtifactSubject)
		payload []byte
		want    string
	}{
		{"schema", func(a *ArtifactAdmission, _ *ArtifactSubject) { a.Schema = "" }, nil, "artifact admission is not a completed binding"},
		{"decision", func(a *ArtifactAdmission, _ *ArtifactSubject) { a.Decision = ArtifactAdmissionIncomplete }, nil, "artifact admission is not a completed binding"},
		{"subject", func(a *ArtifactAdmission, _ *ArtifactSubject) { a.SubjectHash = contractT7SHA("1") }, nil, "artifact admission is not a completed binding"},
		{"raw", func(a *ArtifactAdmission, _ *ArtifactSubject) { a.RawSHA256 = "" }, nil, "artifact admission is not a completed binding"},
		{"result hash", func(a *ArtifactAdmission, _ *ArtifactSubject) { a.ResultHash = "" }, nil, "artifact admission is not a completed binding"},
		{"nil ids", func(a *ArtifactAdmission, _ *ArtifactSubject) { a.CandidateCausalFindingIDs = nil }, nil, "artifact admission is not a completed binding"},
		{"diagnostic", func(a *ArtifactAdmission, _ *ArtifactSubject) { a.Diagnostic = " x " }, nil, "artifact admission is not a completed binding"},
		{"unsorted ids", func(a *ArtifactAdmission, _ *ArtifactSubject) { a.CandidateCausalFindingIDs = []string{"R2-b", "R1-a"} }, nil, "artifact admission candidate-causal finding IDs are not canonical"},
		{"padded id", func(a *ArtifactAdmission, _ *ArtifactSubject) { a.CandidateCausalFindingIDs = []string{" R1-a"} }, nil, "artifact admission candidate-causal finding IDs are not canonical"},
		{"duplicate ids", func(a *ArtifactAdmission, _ *ArtifactSubject) { a.CandidateCausalFindingIDs = []string{"R1-a", "R1-a"} }, nil, "artifact admission candidate-causal finding IDs are not canonical"},
		{"id shape", func(a *ArtifactAdmission, _ *ArtifactSubject) { a.CandidateCausalFindingIDs = []string{"R5-a"} }, nil, "artifact admission candidate-causal finding ID is invalid"},
		{"downgrade reason", func(a *ArtifactAdmission, _ *ArtifactSubject) {
			a.DowngradedCausalFindings = []ArtifactAdmissionCausalDowngrade{{FindingID: "R3-c", Reason: "other"}}
		}, canonical, "artifact admission downgraded causal finding is invalid"},
		{"downgrade overlaps", func(a *ArtifactAdmission, _ *ArtifactSubject) {
			a.DowngradedCausalFindings = []ArtifactAdmissionCausalDowngrade{{FindingID: "R1-a", Reason: "unverified_location"}}
		}, canonical, "artifact admission downgraded causal finding is invalid"},
		{"downgrade order", func(a *ArtifactAdmission, _ *ArtifactSubject) {
			a.DowngradedCausalFindings = []ArtifactAdmissionCausalDowngrade{{FindingID: "R3-d", Reason: "unverified_location"}, {FindingID: "R3-c", Reason: "unverified_location"}}
		}, canonical, "artifact admission downgraded causal finding IDs are not canonical"},
		{"downgrade digest", func(a *ArtifactAdmission, _ *ArtifactSubject) {
			a.DowngradedCausalFindings = []ArtifactAdmissionCausalDowngrade{{FindingID: "R3-c", Reason: "unverified_location"}}
		}, canonical, "artifact admission canonical digest does not match the downgraded canonical payload"},
		{"downgrade digest ok", func(a *ArtifactAdmission, _ *ArtifactSubject) {
			a.DowngradedCausalFindings = []ArtifactAdmissionCausalDowngrade{{FindingID: "R3-c", Reason: "unverified_location"}}
			a.CanonicalSHA256 = contractT7Plain("{\"x\":1}\n")
		}, canonical, "<nil>"},
		{"subject last", func(a *ArtifactAdmission, s *ArtifactSubject) { s.Schema = "x"; a.SubjectHash = s.SubjectHash }, nil, "artifact subject schema is unsupported"},
	}
	for _, tc := range cases {
		candidateSubject := contractT7Subject("")
		candidate := contractT7Admission(candidateSubject)
		tc.mutate(&candidate, &candidateSubject)
		contractT7Same(t, tc.name, contractT7Err(candidate.Validate(candidateSubject, tc.payload)), tc.want)
	}
	empty := contractT7Admission(subject)
	empty.CandidateCausalFindingIDs = []string{}
	if err := empty.Validate(subject, nil); err != nil {
		t.Errorf("empty ids = %v", err)
	}
	contractT7Same(t, "payload digest", payloadSHA256(nil), "sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855")
	contractT7Same(t, "payload digest has no domain", payloadSHA256([]byte("x\n")), contractT7Plain("x\n"))
}

func TestContractT7AdmissionErrors(t *testing.T) {
	plain := &ArtifactAdmissionError{Admission: ArtifactAdmission{Decision: ArtifactAdmissionIncomplete, Diagnostic: "reviewer did not report completed candidate inspection"}}
	contractT7Same(t, "plain error", plain.Error(), "reviewer artifact admission incomplete: reviewer did not report completed candidate inspection")
	if plain.Unwrap() != nil {
		t.Error("plain error unwraps to a cause")
	}

	locationErr := &FindingLocationError{Location: "internal/a.go:0", Reason: FindingLocationLineNotPositive}
	err := NewArtifactLocationAdmissionError(" R3-001 ", "internal/a.go:0", locationErr)
	contractT7Same(t, "location error", contractT7Err(err),
		`reviewer artifact admission out_of_scope: reviewer finding location is invalid; admission_diagnostic={"code":"invalid_finding_location","finding_id":"R3-001","location":"internal/a.go:0","reason":"line_must_be_positive"}`)
	var admissionErr *ArtifactAdmissionError
	if !errors.As(err, &admissionErr) || admissionErr.Admission.Schema != "" || !errors.Is(err, locationErr) {
		t.Errorf("location error shape = %#v", admissionErr)
	}
	err = NewArtifactLocationAdmissionError("bad id", "internal/a.go:0", errors.New("other"))
	contractT7Same(t, "untyped location error", contractT7Err(err),
		`reviewer artifact admission out_of_scope: reviewer finding location is invalid; admission_diagnostic={"code":"invalid_finding_location","reason":"invalid_location"}`)

	coverage := []struct {
		missing, foreign int
		message, reason  string
	}{
		{2, 0, "reviewer inspection coverage: missing_frozen_manifest_paths=2", "missing_frozen_manifest_paths"},
		{0, 3, "reviewer inspection coverage: foreign_inspection_paths=3", "foreign_inspection_paths"},
		{2, 3, "reviewer inspection coverage: missing_and_foreign_inspection_paths=2", "missing_and_foreign_inspection_paths"},
		{0, 0, "reviewer inspection coverage: foreign_inspection_paths=0", "foreign_inspection_paths"},
	}
	for _, tc := range coverage {
		value := &InspectionCoverageError{MissingPathCount: tc.missing, ForeignPathCount: tc.foreign}
		contractT7Same(t, "coverage message", value.Error(), tc.message)
		contractT7Same(t, "coverage reason", value.reason(), tc.reason)
	}
	contractT7Same(t, "coverage diagnostic", contractT7JSON(t, inspectionCoverageDiagnostic(&InspectionCoverageError{MissingPathCount: 1, ForeignPathCount: 2})),
		`{"code":"inspection_coverage","reason":"missing_and_foreign_inspection_paths","missing_path_count":1,"foreign_path_count":2}`)

	manifest := contractT7Manifest()
	gotCoverage, err := validateCompleteInspectionCoverage([]string{"internal/b.go", "internal/a.go"}, manifest)
	if gotCoverage != nil || err != nil {
		t.Errorf("complete coverage = %v %v", gotCoverage, err)
	}
	gotCoverage, err = validateCompleteInspectionCoverage([]string{"internal/a.go", "x.go", "y.go"}, manifest)
	if gotCoverage == nil || gotCoverage.MissingPathCount != 1 || gotCoverage.ForeignPathCount != 2 || err == nil || err.Error() != gotCoverage.Error() {
		t.Errorf("partial coverage = %#v %v", gotCoverage, err)
	}
	gotCoverage, err = validateCompleteInspectionCoverage([]string{"internal/a.go", "internal/a.go"}, manifest)
	contractT7Same(t, "duplicate inspected", contractT7Err(err), `duplicate intended-untracked path "internal/a.go"`)
	if gotCoverage != nil {
		t.Error("duplicate inspected path returned coverage")
	}
	_, err = validateCompleteInspectionCoverage([]string{}, []ChangedPathManifestEntry{{Path: "a"}, {Path: "a"}})
	contractT7Same(t, "non-canonical manifest", contractT7Err(err), "frozen changed-path manifest is not canonical")
}

func TestContractT7FindingDiagnostics(t *testing.T) {
	cases := []struct {
		code, id, location, reason string
		want                       string
	}{
		{"invalid_finding_location", "R1-a", "a.go:0", "line_must_be_positive", `{"code":"invalid_finding_location","finding_id":"R1-a","location":"a.go:0","reason":"line_must_be_positive"}`},
		{"invalid_finding_location", "R1-a", "a.go:0", "other", `{"code":"invalid_finding_location","finding_id":"R1-a","reason":"other"}`},
		{"invalid_finding_location", "R1-a", "a.go:7", "line_must_be_positive", `{"code":"invalid_finding_location","finding_id":"R1-a","reason":"line_must_be_positive"}`},
		{"candidate_causality_unproven", "R1-a", " a.go:7-9 ", "line_not_changed_by_candidate", `{"code":"candidate_causality_unproven","finding_id":"R1-a","location":"a.go:7-9","reason":"line_not_changed_by_candidate"}`},
		{"candidate_causality_unproven", "R1-a", "a.go:7", "other", `{"code":"candidate_causality_unproven","finding_id":"R1-a","reason":"other"}`},
		{"candidate_causality_unproven", "R1-a", "a.go:0", "line_not_changed_by_candidate", `{"code":"candidate_causality_unproven","finding_id":"R1-a","reason":"line_not_changed_by_candidate"}`},
		{"proof_path_out_of_scope", "R1-a", "missing/old.go:3", "unknown_or_malformed_repository_path", `{"code":"proof_path_out_of_scope","finding_id":"R1-a","location":"missing/old.go:3","reason":"unknown_or_malformed_repository_path"}`},
		{"proof_path_out_of_scope", "R1-a", "/etc/passwd:3", "unknown_or_malformed_repository_path", `{"code":"proof_path_out_of_scope","finding_id":"R1-a","reason":"unknown_or_malformed_repository_path"}`},
		{"proof_path_out_of_scope", "R1-a", "a.go:3:4", "unknown_or_malformed_repository_path", `{"code":"proof_path_out_of_scope","finding_id":"R1-a","reason":"unknown_or_malformed_repository_path"}`},
		{"proof_path_out_of_scope", "R1-a", "a.go:3;", "unknown_or_malformed_repository_path", `{"code":"proof_path_out_of_scope","finding_id":"R1-a","reason":"unknown_or_malformed_repository_path"}`},
		{"other", "R1-a", "a.go:3", "x", `{"code":"other","finding_id":"R1-a","reason":"x"}`},
		{"candidate_causality_unclaimed_id", "R9-a", "", "id_not_self_claimed_by_finding", `{"code":"candidate_causality_unclaimed_id","reason":"id_not_self_claimed_by_finding"}`},
		{"x", "R1-" + strings.Repeat("a", 126), "", "r", `{"code":"x","reason":"r"}`},
		{"x", " R1-" + strings.Repeat("a", 125) + " ", "", "r", `{"code":"x","finding_id":"R1-` + strings.Repeat("a", 125) + `","reason":"r"}`},
	}
	for _, tc := range cases {
		contractT7Same(t, tc.code+" "+tc.location, contractT7JSON(t, findingAdmissionDiagnostic(tc.code, tc.id, tc.location, tc.reason)), tc.want)
	}
	long := strings.Repeat("a", 252) + ".go:1"
	contractT7Same(t, "location over 256 bytes", safeAdmissionLocation("proof_path_out_of_scope", long, "unknown_or_malformed_repository_path"), "")
	contractT7Same(t, "location control byte", safeAdmissionLocation("proof_path_out_of_scope", "a\tb.go:1", "unknown_or_malformed_repository_path"), "")

	contractT7Same(t, "generic citation cause", outOfScopeCitationCause("").Error(), "reviewer citation names an unknown or malformed repository path")
	contractT7Same(t, "named citation cause", outOfScopeCitationCause("x/y.go:3").Error(), `reviewer citation "x/y.go:3" names an unknown or malformed repository path`)
}

func TestContractT7CanonicalPayload(t *testing.T) {
	payload, err := CanonicalReviewerResultPayload(contractT7SHA("1"),
		ArtifactInspection{Status: ArtifactInspectionCompleted, Paths: []string{"b.go", "a.go"}, Reason: "dropped"},
		LensResult{Lens: LensRisk, Findings: []Finding{{ID: "R1-a", Severity: "WARNING"}}, Evidence: []string{"<e>"}, ResultHash: contractT7SHA("2")})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"subject_hash":"` + contractT7SHA("1") + `","inspection":{"status":"completed","paths":["a.go","b.go"]},"lens":"review-risk","findings":[{"id":"R1-a","severity":"WARNING"}],"evidence":["\u003ce\u003e"]}` + "\n"
	contractT7Same(t, "canonical payload", string(payload), want)
	contractT7Same(t, "canonical payload digest literal", payloadSHA256(payload), "sha256:b670f66aeb6e219d28d103c531ff25c32ab8d7b713dc7a1afeb55da950aa951d")
	empty, err := CanonicalReviewerResultPayload("", ArtifactInspection{}, LensResult{})
	if err != nil {
		t.Fatal(err)
	}
	contractT7Same(t, "empty payload", string(empty), `{"subject_hash":"","inspection":{"status":"","paths":[]},"findings":null,"evidence":null}`+"\n")
	_, err = CanonicalReviewerResultPayload("", ArtifactInspection{Paths: []string{"a", "a"}}, LensResult{})
	contractT7Same(t, "duplicate paths", contractT7Err(err), `duplicate intended-untracked path "a"`)
}

func TestContractT7ExtractObject(t *testing.T) {
	cases := []struct {
		name     string
		payload  string
		limit    int
		object   string
		decision ArtifactAdmissionDecision
		err      string
	}{
		{"zero limit", `{}`, 0, "", ArtifactAdmissionIncomplete, "reviewer payload is empty or exceeds the native bound"},
		{"empty", ``, 10, "", ArtifactAdmissionIncomplete, "reviewer payload is empty or exceeds the native bound"},
		{"over limit", `{"a":1}`, 6, "", ArtifactAdmissionIncomplete, "reviewer payload is empty or exceeds the native bound"},
		{"at limit", `{"a":1}`, 7, `{"a":1}`, ArtifactAdmissionCompleted, ""},
		{"no object", "abc", 10, "", ArtifactAdmissionIncomplete, "reviewer payload contains no complete JSON object: no object start was found in 3 bytes"},
		{"array only", `[1]`, 10, "", ArtifactAdmissionIncomplete, "reviewer payload contains no complete JSON object: no object start was found in 3 bytes"},
		{"invalid object skipped", `x {bad} {"a":[1]} y`, 100, `{"a":[1]}`, ArtifactAdmissionCompleted, ""},
		{"invalid only", `{bad}`, 100, "", ArtifactAdmissionIncomplete, "reviewer payload contains no complete JSON object: 1 object opened, 1 closed; 0 arrays opened, 0 closed; scan ended at byte 5"},
		{"unterminated after object", `{"a":1} {"b":[`, 100, "", ArtifactAdmissionIncomplete, "reviewer payload contains no complete JSON object: 2 objects opened, 1 closed; 1 array opened, 0 closed; scan ended at byte 14"},
		{"two objects", `{"a":1}{"b":2}`, 100, "", ArtifactAdmissionAmbiguous, "reviewer payload contains multiple JSON objects"},
		{"braces in strings", `{"a":"}{\"}"}`, 100, `{"a":"}{\"}"}`, ArtifactAdmissionCompleted, ""},
		{"tagged prose", "  <think>if x {</think>\n{\"a\":1}\n", 100, `{"a":1}`, ArtifactAdmissionCompleted, ""},
		{"tagged prose trailing text", "<think>if x {</think>{\"a\":1} done", 100, "", ArtifactAdmissionIncomplete, "reviewer payload contains no complete JSON object: 2 objects opened, 1 closed; 0 arrays opened, 0 closed; scan ended at byte 28"},
		{"uppercase tag", "<Think>if x {</Think>{\"a\":1}", 100, "", ArtifactAdmissionIncomplete, "reviewer payload contains no complete JSON object: 2 objects opened, 1 closed; 0 arrays opened, 0 closed; scan ended at byte 28"},
		{"brace after tag", "<think>ok</think>{\"a\":{", 100, "", ArtifactAdmissionIncomplete, "reviewer payload contains no complete JSON object: 2 objects opened, 0 closed; 0 arrays opened, 0 closed; scan ended at byte 23"},
		{"unclosed tag", "<think>if x {", 100, "", ArtifactAdmissionIncomplete, "reviewer payload contains no complete JSON object: 1 object opened, 0 closed; 0 arrays opened, 0 closed; scan ended at byte 13"},
	}
	for _, tc := range cases {
		object, decision, err := ExtractBoundedSingleJSONObject([]byte(tc.payload), tc.limit)
		contractT7Same(t, tc.name+" object", string(object), tc.object)
		contractT7Same(t, tc.name+" decision", string(decision), string(tc.decision))
		contractT7Same(t, tc.name+" error", strings.TrimPrefix(contractT7Err(err), "<nil>"), tc.err)
	}
	contractT7Same(t, "plural", pluralCount(0, "object")+"|"+pluralCount(1, "array")+"|"+pluralCount(2, "array"), "0 objects|1 array|2 arrays")
}

func TestContractT7ReferenceGrammar(t *testing.T) {
	tokens := artifactReferenceTokens("see (a.go:1), `b c:2` 'x' \"\" ` d.go:3")
	got := []string{}
	for _, token := range tokens {
		got = append(got, token.value+"|"+map[bool]string{true: "q", false: "u"}[token.quoted])
	}
	if !reflect.DeepEqual(got, []string{"see|u", "(a.go:1),|u", "b c:2|q", "x|q", "d.go:3|u"}) {
		t.Errorf("tokens = %q", got)
	}
	cases := []struct {
		token     string
		quoted    bool
		path      string
		malformed bool
	}{
		{"internal/a.go:7", false, "internal/a.go", false},
		{"(internal/a.go:7).", false, "internal/a.go", false},
		{"a.go:12", false, "a.go", false},
		{"Makefile:3", false, "", false},
		{"Makefile:3", true, "Makefile", false},
		{"status:500", false, "", false},
		{"127.0.0.1:8000", false, "", false},
		{"api.example.test:8000", false, "api.example.test", false},
		{"a.go:0", false, "", false},
		{"a.go:00", false, "", false},
		{"a.go:1-3", false, "", false},
		{"a.go:", false, "", false},
		{":3", false, "", false},
		{"https://x/a.go:3", false, "", false},
		{"./a.go:3", false, "", true},
		{"a//b.go:3", false, "", true},
		{"/abs/a.go:3", false, "", true},
	}
	for _, tc := range cases {
		path, malformed := artifactRepositoryPathReference(artifactReferenceToken{value: tc.token, quoted: tc.quoted})
		if path != tc.path || malformed != tc.malformed {
			t.Errorf("reference(%q, quoted=%t) = %q, %t; want %q, %t", tc.token, tc.quoted, path, malformed, tc.path, tc.malformed)
		}
	}

	known := map[string]bool{"internal/a.go": true, "pkg/unique.go": true}
	lookups := []string{}
	lookup := func(path string) (bool, error) { lookups = append(lookups, path); return known[path], nil }
	resolve := candidateBasenameResolver([]ChangedPathManifestEntry{{Path: "pkg/unique.go"}, {Path: "x/dup.go"}, {Path: "y/dup.go"}, {Path: "root.go"}})
	outsideCases := []struct {
		value, offender string
		outside         bool
	}{
		{"see internal/a.go:7 and status:500", "", false},
		{"see unique.go:4", "", false},
		{"see dup.go:4", "dup.go:4", true},
		{"see root.go:4", "root.go:4", true},
		{"see ./a.go:4 and missing.go:1", "./a.go:4", true},
		{"(missing/old.go:3)", "(missing/old.go:3)", true},
	}
	for _, tc := range outsideCases {
		outside, offender, err := referenceOutsideRepository(tc.value, lookup, resolve)
		if outside != tc.outside || offender != tc.offender || err != nil {
			t.Errorf("outside(%q) = %t, %q, %v", tc.value, outside, offender, err)
		}
	}
	lookups = lookups[:0]
	_, _, _ = referenceOutsideRepository("unique.go:1", lookup, resolve)
	if !reflect.DeepEqual(lookups, []string{"unique.go", "pkg/unique.go"}) {
		t.Errorf("lookup order = %q", lookups)
	}
	boom := errors.New("boom")
	if _, _, err := referenceOutsideRepository("a.go:1", func(string) (bool, error) { return false, boom }, resolve); err != boom {
		t.Errorf("lookup error = %v", err)
	}
	for name, want := range map[string]string{"unique.go": "pkg/unique.go|true", "dup.go": "|false", "root.go": "|false", "pkg/unique.go": "|false", "": "|false"} {
		resolved, unique, err := resolve(name)
		if resolved+"|"+map[bool]string{true: "true", false: "false"}[unique] != want || err != nil {
			t.Errorf("resolve(%q) = %q, %t, %v", name, resolved, unique, err)
		}
	}
}

func TestContractT7InspectionSignals(t *testing.T) {
	for _, phrase := range []string{
		"inspection blocked", "inspection was blocked", "access denied", "permission denied",
		"candidate unavailable", "candidate was unavailable", "immutable candidate unavailable",
		"could not inspect", "unable to inspect", "was not inspected", "not inspected",
		"could not be inspected", "cannot be inspected", "can not be inspected",
		"was not able to be inspected", "were not able to be inspected",
		"no candidate contents were available", "no candidate content was available",
		"read denied", "denied by filesystem", "cannot read diff", "cannot read manifest",
		"could not read the candidate", "unable to read the candidate",
	} {
		if !evidenceReportsUnavailableInspection("X " + strings.ToUpper(strings.ReplaceAll(phrase, " ", " \n\t ")) + " Y") {
			t.Errorf("phrase %q not recognized", phrase)
		}
	}
	for _, prose := range []string{"unavailable", "the fixture was unavailable", "inspected the tree", "accessdenied"} {
		if evidenceReportsUnavailableInspection(prose) {
			t.Errorf("prose %q recognized", prose)
		}
	}
	inconclusive, err := ValidationCheckInconclusive(&ValidationInspection{Status: "partial"}, []string{"could not inspect"})
	contractT7Same(t, "invalid validation status", contractT7Err(err),
		`targeted validator inspection.status "partial" is invalid; the only admitted values are "completed" and "unavailable"; rerun lsh review capture-validation --execute=true with a corrected result`)
	if inconclusive {
		t.Error("invalid status reported inconclusive")
	}
	if inconclusive, err := ValidationCheckInconclusive(&ValidationInspection{Status: ValidationInspectionCompleted}, []string{"could not inspect"}); inconclusive || err != nil {
		t.Errorf("typed completed status scanned evidence: %t %v", inconclusive, err)
	}
	if inconclusive, err := ValidationCheckInconclusive(nil, []string{"ok", "Permission  denied"}); !inconclusive || err != nil {
		t.Errorf("legacy evidence scan = %t %v", inconclusive, err)
	}
	if inconclusive, err := ValidationCheckInconclusive(nil, nil); inconclusive || err != nil {
		t.Errorf("legacy empty evidence = %t %v", inconclusive, err)
	}
	contractT7Same(t, "inspection JSON", contractT7JSON(t, ArtifactInspection{Status: ArtifactInspectionUnavailable, Reason: "r"}), `{"status":"unavailable","paths":null,"reason":"r"}`)
	contractT7Same(t, "validation inspection JSON", contractT7JSON(t, ValidationInspection{Status: ValidationInspectionCompleted}), `{"status":"completed"}`)
}

func TestContractT7RoleValues(t *testing.T) {
	value, err := canonicalCompactRoleValue([]byte(" { \"a\" : [ 1 , 2 ] }\n"))
	contractT7Same(t, "compact value", string(value)+"|"+contractT7Err(err), `{"a":[1,2]}|<nil>`)
	_, err = canonicalCompactRoleValue(nil)
	contractT7Same(t, "empty value", contractT7Err(err), "unexpected end of JSON input")

	refuter, err := decodeCompactAdmittedRefuterValue([]byte(`{"results":[{"finding_id":"R1-a","outcome":"refuted","proof":"p"}]}`))
	if err != nil || len(refuter) != 1 || refuter[0].Outcome != OutcomeRefuted {
		t.Errorf("refuter = %#v %v", refuter, err)
	}
	for _, payload := range []string{`{"results":null}`, `{}`, `{"results":[],"x":1}`, `{"results":[]} {}`, ``} {
		_, err := decodeCompactAdmittedRefuterValue([]byte(payload))
		contractT7Same(t, "refuter "+payload, contractT7Err(err), "admitted refuter value is invalid")
	}
	var target compactAdmittedRefuterValue
	// json.Compact already refuses a second top-level value, so the
	// "exactly one object" refusal is never the reported text.
	contractT7Same(t, "role extra object", contractT7Err(decodeCompactAdmittedRoleValue([]byte(`{"results":[]} {}`), &target)), "invalid character '{' after top-level value")
	contractT7Same(t, "role unknown field", contractT7Err(decodeCompactAdmittedRoleValue([]byte(`{"results":[],"x":1}`), &target)), `json: unknown field "x"`)
	var validator compactAdmittedTargetedValidatorValue
	contractT7Same(t, "role non-canonical order", contractT7Err(decodeCompactAdmittedRoleValue([]byte(`{"evidence":null,"outcome":"passed"}`), &validator)), "admitted role value is not canonical")

	passed, err := decodeCompactAdmittedTargetedValidatorValue([]byte(`{"outcome":"passed"}`))
	if err != nil || passed.Outcome != "passed" || passed.Evidence != nil {
		t.Errorf("validator = %#v %v", passed, err)
	}
	for _, payload := range []string{`{"outcome":"inconclusive"}`, `{"outcome":""}`, `{"outcome":"failed","evidence":null}`} {
		_, err := decodeCompactAdmittedTargetedValidatorValue([]byte(payload))
		contractT7Same(t, "validator "+payload, contractT7Err(err), "admitted targeted-validator value is invalid")
	}

	subject := contractT7Subject("")
	envelope := compactAdmittedReviewerResult{Schema: AdmittedReviewerResultSchema, Subject: subject, Admission: contractT7Admission(subject), Result: json.RawMessage(`{"x":1}`)}
	encoded := contractT7JSON(t, envelope)
	if !strings.HasPrefix(encoded, `{"schema":"lsh.review-admitted-result/v2","subject":{"schema":"lsh.review-artifact-subject/v2",`) ||
		!strings.HasSuffix(encoded, `"candidate_causal_finding_ids":["R1-a","R2-b"]},"result":{"x":1}}`) {
		t.Errorf("envelope JSON = %s", encoded)
	}
	decoded, err := decodeCompactAdmittedReviewerValue([]byte(encoded + "\n"))
	if err != nil || decoded.Subject != subject || string(decoded.Result) != `{"x":1}` {
		t.Errorf("envelope decode = %#v %v", decoded, err)
	}
	_, err = decodeCompactAdmittedReviewerValue([]byte(encoded + `{}`))
	contractT7Same(t, "envelope extra", contractT7Err(err), "invalid character '{' after top-level value")
	// A raw result is re-emitted verbatim, so only the envelope's own shape
	// (key order, escaping, omitted fields) can make it non-canonical.
	if _, err = decodeCompactAdmittedReviewerValue([]byte(strings.Replace(encoded, `"result":{"x":1}`, `"result":{"x":1.0}`, 1))); err != nil {
		t.Errorf("raw result number spelling = %v", err)
	}
	reordered := `{"subject":` + contractT7JSON(t, subject) + `,"schema":"lsh.review-admitted-result/v2","admission":` + contractT7JSON(t, envelope.Admission) + `,"result":{"x":1}}`
	_, err = decodeCompactAdmittedReviewerValue([]byte(reordered))
	contractT7Same(t, "envelope non-canonical", contractT7Err(err), "admitted reviewer value is not canonical")
	_, err = decodeCompactAdmittedReviewerValue([]byte(`{"schema":"s","extra":1}`))
	contractT7Same(t, "envelope unknown", contractT7Err(err), `json: unknown field "extra"`)
}

func contractT7Check(passed bool, evidence ...string) CompactTargetedValidatorCheckEvidence {
	return CompactTargetedValidatorCheckEvidence{Passed: passed, Evidence: evidence}
}

func TestContractT7CheckDigests(t *testing.T) {
	check := CompactTargetedValidatorCheckEvidence{Passed: false, Evidence: []string{"observed"},
		Regressions: []Regression{{Location: "a.go:1", Claim: "c", ProofRefs: []string{"p"}}}}
	payload := `{"passed":false,"evidence":["observed"],"regressions":[{"location":"a.go:1","claim":"c","proof_refs":["p"]}]}`
	contractT7Same(t, "check JSON", contractT7JSON(t, check), payload)
	evidence := CompactTargetedValidatorEvidence{OriginalCriteria: contractT7Check(true, "ok"), CorrectionRegression: check}
	original, regression := evidence.CheckDigests()
	contractT7Same(t, "original criteria digest", original, contractT7Digest("lsh.facade-original-criteria/v1", `{"passed":true,"evidence":["ok"]}`))
	contractT7Same(t, "original criteria literal", original, "sha256:4fa596ffeaf8dd3f95d8e681453a80734dd10c76ae5e4b058cc446eb51e8f841")
	contractT7Same(t, "correction regression digest", regression, contractT7Digest("lsh.facade-correction-regression/v1", payload))
	contractT7Same(t, "correction regression literal", regression, "sha256:3a3f6c9dbaf70a75c56ffd8616947fff944266d8ad31944804815c95d28da6f5")
	contractT7Same(t, "nil evidence digest", compactTargetedValidatorEvidenceHashForDomain("x", CompactTargetedValidatorCheckEvidence{}),
		contractT7Digest("lsh.facade-x/v1", `{"passed":false,"evidence":null}`))

	evidence.TargetedValidationRequestHash, evidence.CorrectionTargetIdentity, evidence.FollowUps = contractT7SHA("1"), contractT7SHA("2"), []FollowUp{}
	contractT7Same(t, "evidence JSON prefix", strings.SplitN(contractT7JSON(t, evidence), `,"original_criteria"`, 2)[0],
		`{"targeted_validation_request_hash":"`+contractT7SHA("1")+`","correction_target_identity":"`+contractT7SHA("2")+`"`)
	request := TargetedValidationRequest{RequestHash: contractT7SHA("1"), CorrectionTargetIdentity: contractT7SHA("2")}
	validation := ScopedValidationResult{FollowUps: []FollowUp{},
		OriginalCriteria:     ValidationCheck{Passed: true, EvidenceHash: original},
		CorrectionRegression: ValidationCheck{Passed: false, EvidenceHash: regression}}
	if err := evidence.Validate(request, validation); err != nil {
		t.Fatalf("valid evidence = %v", err)
	}
	const mismatch = "admitted targeted-validator evidence does not match its request and digests"
	cases := []struct {
		name   string
		mutate func(*CompactTargetedValidatorEvidence, *ScopedValidationResult)
		want   string
	}{
		{"request hash", func(e *CompactTargetedValidatorEvidence, _ *ScopedValidationResult) {
			e.TargetedValidationRequestHash = contractT7SHA("9")
		}, mismatch},
		{"target", func(e *CompactTargetedValidatorEvidence, _ *ScopedValidationResult) {
			e.CorrectionTargetIdentity = contractT7SHA("9")
		}, mismatch},
		{"passed", func(_ *CompactTargetedValidatorEvidence, v *ScopedValidationResult) {
			v.CorrectionRegression.Passed = true
		}, mismatch},
		{"nil follow-ups", func(e *CompactTargetedValidatorEvidence, v *ScopedValidationResult) {
			e.FollowUps, v.FollowUps = nil, nil
		}, mismatch},
		{"follow-ups differ", func(_ *CompactTargetedValidatorEvidence, v *ScopedValidationResult) {
			v.FollowUps = []FollowUp{{Observation: "o"}}
		}, mismatch},
		{"digest", func(_ *CompactTargetedValidatorEvidence, v *ScopedValidationResult) {
			v.OriginalCriteria.EvidenceHash = contractT7SHA("9")
		}, mismatch},
		{"empty evidence", func(e *CompactTargetedValidatorEvidence, v *ScopedValidationResult) {
			e.OriginalCriteria = contractT7Check(true)
			v.OriginalCriteria.EvidenceHash, _ = e.CheckDigests()
		}, "admitted targeted-validator evidence is empty"},
		{"blank evidence", func(e *CompactTargetedValidatorEvidence, v *ScopedValidationResult) {
			e.CorrectionRegression = contractT7Check(false, "x", " \t")
			_, v.CorrectionRegression.EvidenceHash = e.CheckDigests()
		}, "admitted targeted-validator evidence is not concrete"},
	}
	for _, tc := range cases {
		candidate, candidateValidation := evidence, validation
		tc.mutate(&candidate, &candidateValidation)
		contractT7Same(t, tc.name, contractT7Err(candidate.Validate(request, candidateValidation)), tc.want)
	}
	if targetedValidatorOutcome(ScopedValidationResult{OriginalCriteria: ValidationCheck{Passed: true}, CorrectionRegression: ValidationCheck{Passed: true}}) != "passed" ||
		targetedValidatorOutcome(ScopedValidationResult{OriginalCriteria: ValidationCheck{Passed: true}}) != "failed" {
		t.Error("targeted validator outcome mapping")
	}

	state := CompactState{AdmittedRoleResults: []CompactAdmittedRoleResult{
		{Role: CompactRoleTargetedValidator, CapturePhaseRevision: contractT7SHA("5"), TargetIdentity: contractT7SHA("2"), RequestHash: contractT7SHA("1"), Value: json.RawMessage(`{"outcome":"passed"}`)},
		{Role: CompactRoleTargetedValidator, CapturePhaseRevision: contractT7SHA("6"), TargetIdentity: contractT7SHA("2"), RequestHash: contractT7SHA("1"), Value: json.RawMessage(contractT7JSON(t, compactAdmittedTargetedValidatorValue{Outcome: "failed", Evidence: &evidence}))},
	}}
	_, found, err := state.AdmittedTargetedValidatorEvidence(contractT7SHA("7"), contractT7SHA("2"), contractT7SHA("1"))
	if found || err != nil {
		t.Errorf("absent evidence = %t %v", found, err)
	}
	_, found, err = state.AdmittedTargetedValidatorEvidence(contractT7SHA("5"), contractT7SHA("2"), contractT7SHA("1"))
	contractT7Same(t, "legacy evidence", contractT7Err(err)+"|"+map[bool]string{true: "found", false: "absent"}[found], "admitted targeted-validator value has no actionable evidence|found")
	got, found, err := state.AdmittedTargetedValidatorEvidence(contractT7SHA("6"), contractT7SHA("2"), contractT7SHA("1"))
	if !found || err != nil || !reflect.DeepEqual(got, evidence) {
		t.Errorf("evidence = %#v %t %v", got, found, err)
	}
}

func TestContractT7EscalationEvidence(t *testing.T) {
	if (CompactState{State: StateApproved}).EscalationEvidence() != nil {
		t.Error("non-escalated state has escalation evidence")
	}
	proposed := 3
	cases := []struct {
		name  string
		state CompactState
		want  string
	}{
		{"validator rejected", CompactState{State: StateEscalated, FixFindingIDs: []string{"R1-a"}, CorrectionBudget: 0, CumulativeCorrectionLines: 9,
			CorrectionAttempts: []CompactCorrectionAttempt{{OriginalCriteria: ValidationCheck{Passed: true}, CorrectionRegression: ValidationCheck{Passed: false}}}},
			`{"cause":"targeted_validator_rejected","finding_ids":["R1-a"]}`},
		{"budget cumulative", CompactState{State: StateEscalated, CorrectionBudget: 4, CumulativeCorrectionLines: 5,
			CorrectionAttempts: []CompactCorrectionAttempt{{OriginalCriteria: ValidationCheck{Passed: true}, CorrectionRegression: ValidationCheck{Passed: true}}}},
			`{"cause":"correction_budget_exceeded","finding_ids":[]}`},
		{"budget proposed", CompactState{State: StateEscalated, FixFindingIDs: []string{"R2-b"}, CorrectionBudget: 4, CumulativeCorrectionLines: 2, ProposedCorrectionLines: &proposed},
			`{"cause":"correction_budget_exceeded","finding_ids":["R2-b"]}`},
		{"fallback", CompactState{State: StateEscalated, CorrectionBudget: 4, CumulativeCorrectionLines: 4},
			`{"cause":"unresolved_severe_findings","finding_ids":[]}`},
	}
	for _, tc := range cases {
		contractT7Same(t, tc.name, contractT7JSON(t, tc.state.EscalationEvidence()), tc.want)
	}
	contractT7Same(t, "escalation JSON with outcomes", contractT7JSON(t, CompactEscalationEvidence{Cause: "c", FindingIDs: []string{"R1-a"},
		RefuterOutcomes: []EvidenceResult{{FindingID: "R1-a", Outcome: OutcomeRefuted, Proof: "p"}}}),
		`{"cause":"c","finding_ids":["R1-a"],"refuter_outcomes":[{"finding_id":"R1-a","outcome":"refuted","proof":"p"}]}`)
}

func TestContractT7AdvisoryProjection(t *testing.T) {
	dispositions := []struct {
		severity string
		outcome  EvidenceOutcome
		want     string
	}{
		{"WARNING", OutcomeInfo, "informational|true"},
		{"SUGGESTION", OutcomeInfo, "informational|true"},
		{"BLOCKER", OutcomeInfo, "follow_up|true"},
		{"CRITICAL", OutcomeInfo, "follow_up|true"},
		{"critical", OutcomeInfo, "informational|true"},
		{"WARNING", OutcomeRefuted, "refuted|true"},
		{"CRITICAL", OutcomeCorroborated, "|false"},
		{"CRITICAL", OutcomeInconclusive, "|false"},
		{"CRITICAL", "", "|false"},
	}
	for _, tc := range dispositions {
		disposition, ok := advisoryDisposition(Finding{Severity: tc.severity}, tc.outcome)
		contractT7Same(t, tc.severity+"/"+string(tc.outcome), string(disposition)+"|"+map[bool]string{true: "true", false: "false"}[ok], tc.want)
	}
	view := CompactReviewView{
		Findings: []Finding{
			{ID: "R2-b", Lens: "risk", Location: "a.go:1", Severity: "CRITICAL", Claim: "b", ProofRefs: []string{"p"}},
			{ID: "R1-a", Severity: "WARNING", Claim: "a"},
			{ID: "R3-c", Severity: "WARNING", Claim: "c"},
		},
		Outcomes:      map[string]EvidenceOutcome{"R2-b": OutcomeRefuted, "R1-a": OutcomeInfo, "R3-c": OutcomeInfo},
		FixFindingIDs: []string{"R3-c"},
	}
	selected := nonBlockingFindingsOf(view)
	contractT7Same(t, "selection JSON", contractT7JSON(t, selected),
		`[{"id":"R1-a","severity":"WARNING","disposition":"informational","claim":"a"},{"id":"R2-b","lens":"risk","location":"a.go:1","severity":"CRITICAL","disposition":"refuted","claim":"b"}]`)
	contractT7Same(t, "empty selection JSON", contractT7JSON(t, nonBlockingFindingsOf(CompactReviewView{})), `[]`)
	contractT7Same(t, "advisory finding JSON", contractT7JSON(t, AdvisoryFinding{ID: "R1-a", Severity: "WARNING", Disposition: AdvisoryInformational}),
		`{"id":"R1-a","severity":"WARNING","disposition":"informational"}`)
	contractT7Same(t, "advisory set JSON", contractT7JSON(t, AdvisoryFindingSet{Statement: "s"}), `{"statement":"s","findings":null}`)
	contractT7Same(t, "non-blocking set JSON", contractT7JSON(t, NonBlockingFindingSet{Statement: "s", Findings: []NonBlockingFinding{}}), `{"statement":"s","findings":[]}`)
	for _, state := range []State{StateReviewing, StateCorrectionRequired, StateEscalated, StateInvalidated} {
		if AdvisoryFindings(CompactState{State: state}) != nil || AdvisoryFindingSetFor(CompactState{State: state}) != nil {
			t.Errorf("advisory projection for %s", state)
		}
	}
	for _, state := range []State{StateReviewing, StateApproved, StateInvalidated} {
		if NonBlockingFindingSetFor(CompactState{State: state}) != nil {
			t.Errorf("non-blocking projection for %s", state)
		}
	}
}

func TestContractT7CaptureEnvelope(t *testing.T) {
	fixture := newCompactReviewerCaptureFixture(t, "contract-t7-capture")
	capture, err := fixture.store.CaptureAdmittedReviewerResult(t.Context(), fixture.request)
	if err != nil {
		t.Fatal(err)
	}
	record, err := fixture.store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(record.State.AdmittedRoleResults) != 1 {
		t.Fatalf("role results = %d", len(record.State.AdmittedRoleResults))
	}
	entry := record.State.AdmittedRoleResults[0]
	subject := fixture.request.ArtifactSubject
	payload, err := CanonicalReviewerResultPayload(subject.SubjectHash, fixture.request.Inspection, fixture.request.Result)
	if err != nil {
		t.Fatal(err)
	}
	canonical, err := CanonicalCompactLensResult(fixture.request.Result)
	if err != nil {
		t.Fatal(err)
	}
	admission := ArtifactAdmission{
		Schema: ArtifactAdmissionSchema, Decision: ArtifactAdmissionCompleted, SubjectHash: subject.SubjectHash,
		RawSHA256: contractT7Plain(string(fixture.request.RawPayload)), CanonicalSHA256: contractT7Plain(string(payload)),
		ResultHash: LensResultHash(canonical), CandidateCausalFindingIDs: []string{},
	}
	wantValue := `{"schema":"lsh.review-admitted-result/v2","subject":` + contractT7JSON(t, subject) + `,"admission":` + contractT7JSON(t, admission) +
		`,"result":` + strings.TrimSuffix(string(payload), "\n") + `}`
	// The record file is indented, so a loaded value carries indentation; the
	// identity is always taken over the compacted form.
	storedValue, err := canonicalCompactRoleValue(entry.Value)
	if err != nil {
		t.Fatal(err)
	}
	contractT7Same(t, "stored value", string(storedValue), wantValue)
	contractT7Same(t, "artifact digest", entry.ArtifactDigest, contractT7Plain(wantValue+"\n"))
	if entry.Role != CompactRoleLens || entry.Lens != subject.Lens || entry.SelectedOrder != 0 || entry.TargetIdentity != subject.TargetIdentity ||
		entry.CapturePhaseRevision != fixture.request.ExpectedRevision || entry.RequestHash != "" || entry.ResultHash != admission.ResultHash {
		t.Errorf("entry = %#v", entry)
	}
	if !reflect.DeepEqual(capture.Admission, admission) || capture.Subject != subject || !capture.Slot.Occupied ||
		string(capture.Slot.Payload) != wantValue+"\n" || capture.Slot.Digest != entry.ArtifactDigest || capture.ResultHash != admission.ResultHash {
		t.Errorf("capture = %#v", capture)
	}

	readback, err := compactAdmittedReviewerCaptureFromSlot(t.Context(), capture.Slot, fixture.request.FrozenContext, subject)
	if err != nil || !reflect.DeepEqual(readback.Admission, admission) {
		t.Errorf("readback = %#v %v", readback, err)
	}
	_, err = compactAdmittedReviewerCaptureFromSlot(t.Context(), CompactReviewerResultSlot{}, fixture.request.FrozenContext, subject)
	contractT7Same(t, "missing readback", contractT7Err(err), "admitted reviewer result readback is missing")
	_, err = compactAdmittedReviewerCaptureFromSlot(t.Context(), CompactReviewerResultSlot{Occupied: true, Payload: []byte("{}{}")}, fixture.request.FrozenContext, subject)
	contractT7Same(t, "undecodable readback", contractT7Err(err), "decode admitted reviewer result readback: invalid character '{' after top-level value")
	other := subject
	other.SelectedOrder = 3
	_, err = compactAdmittedReviewerCaptureFromSlot(t.Context(), capture.Slot, fixture.request.FrozenContext, other)
	contractT7Same(t, "foreign readback", contractT7Err(err), "admitted reviewer result readback does not match repository authority")

	conflicting := fixture.request
	conflicting.Result.Evidence = []string{"a different inspection of internal/a.go:1"}
	raw, _ := json.Marshal(compactProviderReviewerResult{SubjectHash: subject.SubjectHash, Inspection: conflicting.Inspection, Lens: subject.Lens, Findings: conflicting.Result.Findings, Evidence: conflicting.Result.Evidence})
	conflicting.RawPayload = append(raw, '\n')
	if _, err := fixture.store.CaptureAdmittedReviewerResult(t.Context(), conflicting); !errors.Is(err, ErrCapturedReviewerResultSlotConflict) {
		t.Errorf("conflicting capture = %v", err)
	}
	refuter := CompactAdmittedRefuterResultRequest{ExpectedRevision: record.State.CapturePhaseRevision, TargetIdentity: record.State.InitialSnapshot.Identity, RequestHash: contractT7SHA("b"), Payload: []byte(" {\"results\" : []} ")}
	if err := fixture.store.CaptureAdmittedRefuterResult(t.Context(), refuter); err != nil {
		t.Fatal(err)
	}
	merged, err := fixture.store.Load()
	if err != nil {
		t.Fatal(err)
	}
	refuterEntry := merged.State.AdmittedRoleResults[len(merged.State.AdmittedRoleResults)-1]
	if refuterEntry.Role != CompactRoleRefuter || contractT7Compact(t, refuterEntry.Value) != `{"results":[]}` || refuterEntry.ArtifactDigest != contractT7Plain("{\"results\":[]}\n") ||
		refuterEntry.RequestHash != refuter.RequestHash || refuterEntry.TargetIdentity != refuter.TargetIdentity || refuterEntry.Lens != "" || refuterEntry.ResultHash != "" {
		t.Errorf("refuter entry = %#v", refuterEntry)
	}
	refuter.Payload = []byte(`{"results":[{"finding_id":"R1-a","outcome":"refuted","proof":"p"}]}`)
	if err := fixture.store.CaptureAdmittedRefuterResult(t.Context(), refuter); !errors.Is(err, ErrCapturedReviewerResultSlotConflict) {
		t.Errorf("conflicting refuter = %v", err)
	}
	refuter.TargetIdentity, refuter.RequestHash = contractT7SHA("c"), contractT7SHA("d")
	contractT7Same(t, "refuter binding text replaced", contractT7Err(fixture.store.CaptureAdmittedRefuterResult(t.Context(), refuter)),
		"provider role capture binding does not match the current authority")
}

func TestContractT7CaptureRefusals(t *testing.T) {
	fixture := newCompactReviewerCaptureFixture(t, "contract-t7-refusals")
	cases := []struct {
		name   string
		ctx    context.Context
		mutate func(*CompactAdmittedReviewerResultRequest)
		want   string
	}{
		{"nil context", nil, func(*CompactAdmittedReviewerResultRequest) {}, "capture admitted reviewer result context is nil"},
		{"revision", t.Context(), func(r *CompactAdmittedReviewerResultRequest) { r.ExpectedRevision = "x" }, "capture admitted reviewer result requires an exact capture phase and target"},
		{"target", t.Context(), func(r *CompactAdmittedReviewerResultRequest) { r.TargetIdentity = contractT7SHA("9") }, "capture admitted reviewer result requires an exact capture phase and target"},
		{"subject", t.Context(), func(r *CompactAdmittedReviewerResultRequest) { r.ArtifactSubject.SubjectHash = contractT7SHA("9") }, "artifact subject hash does not match its binding"},
		{"lens", t.Context(), func(r *CompactAdmittedReviewerResultRequest) { r.Result.Lens = LensRisk }, "reviewer result does not bind the requested capture phase lens"},
		{"empty raw", t.Context(), func(r *CompactAdmittedReviewerResultRequest) { r.RawPayload = nil }, "raw reviewer result is empty or outside the native size bound"},
		{"oversized raw", t.Context(), func(r *CompactAdmittedReviewerResultRequest) { r.RawPayload = make([]byte, 4<<20+1) }, "raw reviewer result is empty or outside the native size bound"},
		{"inspection paths", t.Context(), func(r *CompactAdmittedReviewerResultRequest) { r.Inspection.Paths = []string{"a", "a"} }, `duplicate intended-untracked path "a"`},
		{"frozen context", t.Context(), func(r *CompactAdmittedReviewerResultRequest) { r.FrozenContext.ChangedPathManifest = nil }, "reviewer frozen context does not match repository authority"},
	}
	for _, tc := range cases {
		request := fixture.request
		request.Inspection.Paths = append([]string(nil), request.Inspection.Paths...)
		tc.mutate(&request)
		_, err := fixture.store.CaptureAdmittedReviewerResult(tc.ctx, request)
		contractT7Same(t, tc.name, contractT7Err(err), tc.want)
	}
	err := fixture.store.mergeAdmittedNonLensRoleResult(t.Context(), CompactRoleLens, contractT7SHA("1"), contractT7SHA("2"), contractT7SHA("3"), []byte("{}"), nil, func(CompactState) error { return nil }, nil)
	contractT7Same(t, "non-lens role", contractT7Err(err), "capture admitted provider role result requires an exact role, phase, target, request, and bounded payload")
	err = fixture.store.mergeAdmittedNonLensRoleResult(t.Context(), CompactRoleRefuter, contractT7SHA("1"), contractT7SHA("2"), contractT7SHA("3"), []byte("{}"), nil, nil, nil)
	contractT7Same(t, "nil validator", contractT7Err(err), "capture admitted provider role result requires an exact role, phase, target, request, and bounded payload")
	err = fixture.store.mergeAdmittedNonLensRoleResult(nil, CompactRoleRefuter, contractT7SHA("1"), contractT7SHA("2"), contractT7SHA("3"), []byte("{}"), nil, func(CompactState) error { return nil }, nil) //nolint:staticcheck // nil context is the pinned refusal
	contractT7Same(t, "nil merge context", contractT7Err(err), "capture admitted provider role result context is nil")
	err = fixture.store.mergeAdmittedNonLensRoleResult(t.Context(), CompactRoleRefuter, contractT7SHA("1"), contractT7SHA("2"), contractT7SHA("3"), []byte("{}"), nil, func(CompactState) error { return nil }, nil)
	contractT7Same(t, "stale phase", contractT7Err(err), "provider role capture binding does not match the current authority")

	_, _, err = fixture.store.ResolveAdmittedReviewerResult(nil, "", "", FrozenCandidateContext{}, ArtifactSubject{}) //nolint:staticcheck // nil context is the pinned refusal
	contractT7Same(t, "resolve nil context", contractT7Err(err), "resolve admitted reviewer result context is nil")
	_, _, err = fixture.store.ResolveAdmittedReviewerResult(t.Context(), fixture.request.ExpectedRevision, fixture.request.TargetIdentity, fixture.request.FrozenContext, ArtifactSubject{})
	contractT7Same(t, "resolve binding", contractT7Err(err), "resolve admitted reviewer result requires an exact revision and target")
	result, found, err := fixture.store.ResolveAdmittedReviewerResult(t.Context(), fixture.request.ExpectedRevision, fixture.request.TargetIdentity, fixture.request.FrozenContext, fixture.request.ArtifactSubject)
	if found || err != nil || !reflect.DeepEqual(result, LensResult{}) {
		t.Errorf("empty slot resolve = %#v %t %v", result, found, err)
	}
	stale := fixture.request.ArtifactSubject
	stale.SelectedOrder = 4
	_, _, err = fixture.store.ResolveAdmittedReviewerResult(t.Context(), fixture.request.ExpectedRevision, fixture.request.TargetIdentity, fixture.request.FrozenContext, stale)
	contractT7Same(t, "resolve stale", contractT7Err(err), "resolve binding does not match the current reviewing authority")

	_, err = RebuildAdmittedTargetedValidationRequest(fixture.state, fixture.state.CapturePhaseRevision)
	contractT7Same(t, "rebuild reviewing", contractT7Err(err), "admitted targeted-validator replay requires an escalated correction authority")
	replayed, err := fixture.store.RecordInconclusiveTargetedValidatorAttempt(nil, TargetedValidationRequest{}, "") //nolint:staticcheck // nil context is the pinned refusal
	contractT7Same(t, "attempt nil context", contractT7Err(err), "targeted validator attempt context is nil")
	if replayed {
		t.Error("nil context attempt reported replay")
	}
	_, err = fixture.store.RecordInconclusiveTargetedValidatorAttempt(t.Context(), TargetedValidationRequest{}, contractT7SHA("1"))
	contractT7Same(t, "attempt request", contractT7Err(err), "targeted validator attempt requires a valid request and digest")
	err = fixture.store.CaptureAdmittedTargetedValidatorResult(t.Context(), CompactAdmittedTargetedValidatorResultRequest{})
	contractT7Same(t, "validator request", contractT7Err(err), "targeted validation request identity is incomplete")
}

func TestContractT7AdmitArtifactDecisions(t *testing.T) {
	continuation := "; " + artifactRecaptureContinuation
	cases := []struct {
		name      string
		mutate    func(*ArtifactAdmissionRequest)
		decision  ArtifactAdmissionDecision
		message   string
		errorText string
	}{
		{"subject", func(r *ArtifactAdmissionRequest) { r.ExpectedSubject.Schema = "x" }, ArtifactAdmissionBindingMismatch, "artifact subject schema is unsupported", ""},
		{"raw payload", func(r *ArtifactAdmissionRequest) { r.RawPayload = nil }, ArtifactAdmissionIncomplete, "raw and canonical reviewer payloads are required", ""},
		{"canonical payload", func(r *ArtifactAdmissionRequest) { r.CanonicalPayload = []byte{} }, ArtifactAdmissionIncomplete, "raw and canonical reviewer payloads are required", ""},
		{"omitted subject", func(r *ArtifactAdmissionRequest) { r.CanonicalSubjectHash = "" }, ArtifactAdmissionIncomplete, "canonical reviewer result omitted the provider-owned artifact subject", ""},
		{"other subject", func(r *ArtifactAdmissionRequest) { r.CanonicalSubjectHash = contractT7SHA("9") }, ArtifactAdmissionBindingMismatch,
			"canonical reviewer result carries a different artifact subject: expected <SUBJECT>", ""},
		{"trees", func(r *ArtifactAdmissionRequest) { r.FrozenContext.BaseTree = contractT7Tree("a") }, ArtifactAdmissionBindingMismatch, "frozen candidate trees do not match the artifact subject", ""},
		{"manifest", func(r *ArtifactAdmissionRequest) { r.FrozenContext.ChangedPathManifest = nil }, ArtifactAdmissionBindingMismatch, "frozen changed-path manifest does not match the artifact subject", ""},
		{"unavailable without reason", func(r *ArtifactAdmissionRequest) {
			r.Inspection.Status, r.Inspection.Reason = ArtifactInspectionUnavailable, " "
		}, ArtifactAdmissionIncomplete,
			"reviewer declared inspection unavailable: no reason given" + continuation, ""},
		{"unavailable with reason", func(r *ArtifactAdmissionRequest) {
			r.Inspection.Status, r.Inspection.Reason = ArtifactInspectionUnavailable, " sandbox "
		}, ArtifactAdmissionIncomplete,
			"reviewer declared inspection unavailable: sandbox" + continuation, ""},
		{"status", func(r *ArtifactAdmissionRequest) { r.Inspection.Status = "Completed" }, ArtifactAdmissionIncomplete, "reviewer did not report completed candidate inspection", ""},
		{"duplicate inspection", func(r *ArtifactAdmissionRequest) { r.Inspection.Paths = []string{"internal/a.go", "internal/a.go"} }, ArtifactAdmissionOutOfScope,
			"reviewer inspection paths are not canonical candidate paths", ""},
		{"missing inspection", func(r *ArtifactAdmissionRequest) { r.Inspection.Paths = []string{"internal/b.go"} }, ArtifactAdmissionIncomplete,
			"reviewer inspection did not cover the complete frozen path manifest",
			`reviewer artifact admission incomplete: reviewer inspection did not cover the complete frozen path manifest; admission_diagnostic={"code":"inspection_coverage","reason":"missing_frozen_manifest_paths","missing_path_count":1}`},
		{"foreign inspection", func(r *ArtifactAdmissionRequest) { r.Inspection.Paths = []string{"internal/b.go", "x.go"} }, ArtifactAdmissionOutOfScope,
			"reviewer inspection includes paths outside the frozen candidate",
			`reviewer artifact admission out_of_scope: reviewer inspection includes paths outside the frozen candidate; admission_diagnostic={"code":"inspection_coverage","reason":"missing_and_foreign_inspection_paths","missing_path_count":1,"foreign_path_count":1}`},
		{"repository", func(r *ArtifactAdmissionRequest) { r.FrozenContext.repositoryRoot = "" }, ArtifactAdmissionBindingMismatch, "frozen repository path lookup is unavailable", ""},
		{"evidence backstop", func(r *ArtifactAdmissionRequest) { r.Result.Evidence = []string{"ok", "Permission denied"} }, ArtifactAdmissionIncomplete,
			`reviewer evidence reports the candidate could not be inspected even though inspection.status is "completed"; declare inspection.status: "unavailable" with a non-empty inspection.reason instead of describing the failure only in evidence: ` + artifactRecaptureContinuation, ""},
		{"location", func(r *ArtifactAdmissionRequest) { r.Result.Findings[0].Location = "internal/a.go:0" }, ArtifactAdmissionOutOfScope, "reviewer finding location is invalid",
			`reviewer artifact admission out_of_scope: reviewer finding location is invalid; admission_diagnostic={"code":"invalid_finding_location","finding_id":"R3-001","location":"internal/a.go:0","reason":"line_must_be_positive"}`},
		{"location outside", func(r *ArtifactAdmissionRequest) { r.Result.Findings[0].Location = "secret.go:1" }, ArtifactAdmissionOutOfScope, "reviewer finding location is outside the frozen candidate", ""},
		{"proof outside", func(r *ArtifactAdmissionRequest) { r.Result.Findings[0].ProofRefs = []string{"see missing/old.go:3"} }, ArtifactAdmissionOutOfScope,
			"reviewer proof references a path outside the frozen repository",
			`reviewer artifact admission out_of_scope: reviewer proof references a path outside the frozen repository; admission_diagnostic={"code":"proof_path_out_of_scope","finding_id":"R3-001","location":"missing/old.go:3","reason":"unknown_or_malformed_repository_path"}`},
		{"unclaimed id", func(r *ArtifactAdmissionRequest) { r.CandidateCausalFindingIDs = []string{"R3-001"} }, ArtifactAdmissionOutOfScope,
			"verified candidate-causal finding IDs are not a subset of the reviewer's self-claimed candidate-causal findings",
			`reviewer artifact admission out_of_scope: verified candidate-causal finding IDs are not a subset of the reviewer's self-claimed candidate-causal findings; admission_diagnostic={"code":"candidate_causality_unclaimed_id","finding_id":"R3-001","reason":"id_not_self_claimed_by_finding"}`},
		{"blank verified id", func(r *ArtifactAdmissionRequest) { r.CandidateCausalFindingIDs = []string{" "} }, ArtifactAdmissionIncomplete, "candidate-causal finding id must be non-empty", ""},
		{"degraded", func(r *ArtifactAdmissionRequest) {
			r.Result.Findings[0].Severity, r.Result.Findings[0].CausalDisposition, r.Result.Findings[0].EvidenceClass = "CRITICAL", CausalIntroduced, EvidenceDeterministic
			r.EvidenceDerivation = EvidenceDerivationDegraded
		}, ArtifactAdmissionOutOfScope,
			"candidate-causal findings cannot be downgraded because their changed-line evidence derivation is degraded: repository-derived changed-line evidence could not be fully resolved for this candidate" + continuation,
			`reviewer artifact admission out_of_scope: candidate-causal findings cannot be downgraded because their changed-line evidence derivation is degraded: repository-derived changed-line evidence could not be fully resolved for this candidate` + continuation +
				`; admission_diagnostic={"code":"candidate_causality_evidence_degraded","finding_id":"R3-001","reason":"evidence_derivation_degraded"}`},
	}
	for _, tc := range cases {
		_, _, request := admittedArtifactFixture(t)
		tc.mutate(&request)
		result, admission, err := AdmitArtifact(t.Context(), request)
		tc.message = strings.ReplaceAll(tc.message, "<SUBJECT>", request.ExpectedSubject.SubjectHash)
		contractT7Same(t, tc.name+" decision", string(admission.Decision), string(tc.decision))
		contractT7Same(t, tc.name+" diagnostic", admission.Diagnostic, tc.message)
		if tc.errorText != "" {
			contractT7Same(t, tc.name+" error", contractT7Err(err), tc.errorText)
		} else {
			contractT7Same(t, tc.name+" error", contractT7Err(err), "reviewer artifact admission "+string(tc.decision)+": "+tc.message)
		}
		if !reflect.DeepEqual(result, LensResult{}) || admission.Schema != ArtifactAdmissionSchema || admission.SubjectHash != request.ExpectedSubject.SubjectHash ||
			admission.RawSHA256 != payloadSHA256(request.RawPayload) || admission.CanonicalSHA256 != payloadSHA256(request.CanonicalPayload) ||
			admission.ResultHash != "" || admission.CandidateCausalFindingIDs != nil {
			t.Errorf("%s: refused admission = %#v", tc.name, admission)
		}
	}
	var admissionErr *ArtifactAdmissionError
	_, _, proof := admittedArtifactFixture(t)
	proof.Result.Findings[0].ProofRefs = []string{"see missing/old.go:3"}
	_, _, err := AdmitArtifact(t.Context(), proof)
	if !errors.As(err, &admissionErr) || contractT7Err(errors.Unwrap(err)) != `reviewer citation "missing/old.go:3" names an unknown or malformed repository path` {
		t.Errorf("proof cause = %v", errors.Unwrap(err))
	}

	// Downgrade: a severe self-claimed finding without verification is
	// admitted as causal-unknown and both hashes follow the rewritten result.
	_, _, request := admittedArtifactFixture(t)
	request.Result.Findings[0].Severity, request.Result.Findings[0].CausalDisposition, request.Result.Findings[0].EvidenceClass = "CRITICAL", CausalIntroduced, EvidenceDeterministic
	result, admission, err := AdmitArtifact(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	if result.Findings[0].CausalDisposition != CausalUnknown || request.Result.Findings[0].CausalDisposition != CausalIntroduced {
		t.Errorf("downgrade did not rewrite only the admitted copy: %#v", result.Findings[0])
	}
	payload, _ := CanonicalReviewerResultPayload(request.CanonicalSubjectHash, request.Inspection, result)
	if admission.ResultHash != LensResultHash(result) || result.ResultHash != admission.ResultHash || admission.CanonicalSHA256 != payloadSHA256(payload) ||
		!reflect.DeepEqual(admission.CandidateCausalFindingIDs, []string{}) ||
		!reflect.DeepEqual(admission.DowngradedCausalFindings, []ArtifactAdmissionCausalDowngrade{{FindingID: "R3-001", Reason: "unverified_location"}}) {
		t.Errorf("downgraded admission = %#v", admission)
	}
	if err := admission.Validate(request.ExpectedSubject, payload); err != nil {
		t.Errorf("downgraded admission validate = %v", err)
	}
	request.CandidateCausalFindingIDs = []string{" R3-001 "}
	_, verified, err := AdmitArtifact(t.Context(), request)
	if err != nil || !reflect.DeepEqual(verified.CandidateCausalFindingIDs, []string{"R3-001"}) || verified.DowngradedCausalFindings != nil ||
		verified.CanonicalSHA256 != payloadSHA256(request.CanonicalPayload) {
		t.Errorf("verified admission = %#v %v", verified, err)
	}
}
