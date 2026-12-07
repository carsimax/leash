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
	"strings"
	"testing"
)

// Characterization tests for unit T5 (docs/specs/go/reviewtransaction-t5.md):
// verification_contract.go, verification_convergence.go,
// targeted_validation_request.go, corrected_inspection.go and
// correction_plan_request.go.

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

func contractT5Subject(candidate string) VerificationSubject {
	return VerificationSubject{
		Kind: TargetCurrentChanges, BaseTree: contractT5Tree("a"), CandidateTree: contractT5Tree(candidate),
		PathsDigest: contractT5SHA("c"), SnapshotIdentity: contractT5SHA(candidate),
	}
}

func contractT5Obligations() []VerificationObligation {
	return []VerificationObligation{
		{ID: "lint", RequirementRef: contractT5SHA("1"), ArgvRef: contractT5SHA("2"), CapabilityRef: "shell", Cost: VerificationCostQuick},
		{ID: "build", RequirementRef: contractT5SHA("3"), ArgvRef: contractT5SHA("4"), CapabilityRef: "go:build", Cost: VerificationCostLong, MandatoryGlobal: true},
	}
}

func contractT5Registry(t *testing.T) VerificationPlanRegistry {
	t.Helper()
	registry, err := NewVerificationPlanRegistry(contractT5SHA("e"), []string{"tools/check.txt", "ci/run.txt"}, contractT5Obligations())
	if err != nil {
		t.Fatalf("NewVerificationPlanRegistry: %v", err)
	}
	return registry
}

func contractT5Applicability(t *testing.T, subject VerificationSubject, registry VerificationPlanRegistry, decision VerificationApplicabilityValue) VerificationApplicability {
	t.Helper()
	value := VerificationApplicability{
		Schema: VerificationApplicabilitySchema, ClassifierVersion: VerificationClassifierVersion,
		Subject: subject, PolicyHash: registry.PolicyHash, RegistryDigest: registry.Digest,
		Decision: decision, EvidenceRefs: []string{},
	}
	switch decision {
	case VerificationApplicable:
		value.ContentActivity = VerificationContentActive
		value.Reasons = []VerificationApplicabilityReason{{Code: VerificationReasonActiveSource, Path: "main.go"}}
	case VerificationNotApplicable:
		value.ContentActivity = VerificationContentPassive
		value.Reasons = []VerificationApplicabilityReason{{Code: VerificationReasonPassiveDocument, Path: "README.md"}}
	default:
		value.ContentActivity = VerificationContentUnknown
		value.Reasons = []VerificationApplicabilityReason{{Code: VerificationReasonUnknownContent}}
	}
	return contractT5Seal(t, value)
}

func contractT5Seal(t *testing.T, value VerificationApplicability) VerificationApplicability {
	t.Helper()
	digest, err := verificationApplicabilityDigest(value)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	value.Digest = digest
	return value
}

func TestContractT5Constants(t *testing.T) {
	got := []string{
		VerificationApplicabilitySchema, VerificationPlanRegistrySchema, VerificationPlanSchema,
		VerificationResultRefSchema, CorrectionImpactClosureSchema, VerificationClassifierVersion,
		TargetedValidationRequestSchema, TargetedValidationRequestSchemaID,
		CorrectionPlanRequestSchema, CorrectionPlanRequestSchemaID,
		string(VerificationApplicable), string(VerificationNotApplicable), string(VerificationUnknown),
		string(VerificationContentPassive), string(VerificationContentActive), string(VerificationContentUnknown),
		string(VerificationReasonPassiveDocument), string(VerificationReasonPassiveImage),
		string(VerificationReasonActiveSource), string(VerificationReasonActiveConfig),
		string(VerificationReasonActiveMDX), string(VerificationReasonActiveOperational),
		string(VerificationReasonActiveRegistryPath), string(VerificationReasonMixedContent),
		string(VerificationReasonUnknownBinary), string(VerificationReasonUnknownContent),
		string(VerificationReasonUnknownMode), string(VerificationReasonUnknownModeChange),
		string(VerificationReasonUnknownSubmodule), string(VerificationReasonUnknownSymlink),
		string(VerificationCostQuick), string(VerificationCostLong), string(VerificationCostVeryLong), string(VerificationCostUnknown),
		string(VerificationMutationReadOnly), string(VerificationMutationDestructive),
		string(VerificationPermissionOrdinary), string(VerificationPermissionSensitive),
		string(VerificationDecisionRejected), string(VerificationDecisionRecordNotApplicable),
		string(VerificationDecisionRecordEvidenceGap), string(VerificationDecisionAutoRun),
		string(VerificationDecisionFrozenPlanConsent), string(VerificationDecisionImmediateAuthorization),
		string(VerificationAggregateNotRequired), string(VerificationAggregateComplete), string(VerificationAggregateFailed),
		string(VerificationAggregatePartial), string(VerificationAggregateUnavailable),
		ErrVerificationDimensionMissing.Error(), ErrVerificationDimensionUnsupported.Error(),
		ErrVerificationAuthorizationStale.Error(), ErrVerificationSubjectMutated.Error(),
		ErrCorrectionPlanRequestUnbuildable.Error(),
	}
	want := []string{
		"lsh.verification-applicability/v1", "lsh.verification-plan-registry/v1", "lsh.verification-plan/v1",
		"lsh.verification-result-ref/v1", "lsh.correction-impact-closure/v1", "lsh.verification-classifier/v1",
		"lsh.review-targeted-validation-request/v1",
		"https://lsh.dev/contracts/review-integration/v1/schemas/targeted-validation-request.schema.json",
		"lsh.review-correction-plan-request/v1",
		"https://lsh.dev/contracts/review-integration/v1/schemas/correction-plan-request.schema.json",
		"applicable", "not_applicable", "unknown",
		"passive", "active", "unknown",
		"passive_document", "passive_image", "active_source", "active_configuration", "active_mdx",
		"active_operational_document", "active_registry_path", "mixed_content", "unknown_binary",
		"unknown_content", "unknown_mode", "unknown_mode_change", "unknown_submodule", "unknown_symlink",
		"quick", "long", "very_long", "unknown",
		"read_only", "destructive", "ordinary", "permission_sensitive",
		"rejected", "record_not_applicable", "record_evidence_gap", "auto_run", "frozen_plan_consent", "immediate_authorization",
		"not_required", "complete", "failed", "partial", "unavailable",
		"verification effect dimension is missing", "verification effect dimension is unsupported",
		"verification authorization does not bind the exact frozen plan",
		"verification subject mutated during final verification",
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

func TestContractT5EffectProfileValidation(t *testing.T) {
	valid := VerificationEffectProfile{
		Applicability: VerificationApplicable, Cost: VerificationCostQuick,
		MutationEffect: VerificationMutationReadOnly, PermissionEffect: VerificationPermissionOrdinary,
	}
	cases := []struct {
		name   string
		mutate func(*VerificationEffectProfile)
		want   string
		is     error
	}{
		{"missing applicability", func(p *VerificationEffectProfile) { p.Applicability = "" }, "verification effect dimension is missing: applicability", ErrVerificationDimensionMissing},
		{"bad applicability", func(p *VerificationEffectProfile) { p.Applicability = "maybe" }, `verification effect dimension is unsupported: applicability "maybe"`, ErrVerificationDimensionUnsupported},
		{"missing cost", func(p *VerificationEffectProfile) { p.Cost = "" }, "verification effect dimension is missing: cost", ErrVerificationDimensionMissing},
		{"bad cost", func(p *VerificationEffectProfile) { p.Cost = "slow" }, `verification effect dimension is unsupported: cost "slow"`, ErrVerificationDimensionUnsupported},
		{"missing mutation", func(p *VerificationEffectProfile) { p.MutationEffect = "" }, "verification effect dimension is missing: mutation effect", ErrVerificationDimensionMissing},
		{"bad mutation", func(p *VerificationEffectProfile) { p.MutationEffect = "write" }, `verification effect dimension is unsupported: mutation effect "write"`, ErrVerificationDimensionUnsupported},
		{"missing permission", func(p *VerificationEffectProfile) { p.PermissionEffect = "" }, "verification effect dimension is missing: permission effect", ErrVerificationDimensionMissing},
		{"bad permission", func(p *VerificationEffectProfile) { p.PermissionEffect = "root" }, `verification effect dimension is unsupported: permission effect "root"`, ErrVerificationDimensionUnsupported},
		{"first missing wins", func(p *VerificationEffectProfile) { p.Cost = ""; p.PermissionEffect = "" }, "verification effect dimension is missing: cost", ErrVerificationDimensionMissing},
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid profile: %v", err)
	}
	for _, tc := range cases {
		profile := valid
		tc.mutate(&profile)
		err := profile.Validate()
		contractT5ErrText(t, tc.name, err, tc.want)
		if !errors.Is(err, tc.is) {
			t.Errorf("%s: errors.Is(%v) false", tc.name, tc.is)
		}
		gate, gateErr := ResolveVerificationGate(profile)
		contractT5ErrText(t, tc.name+" gate", gateErr, "resolve verification gate: "+tc.want)
		if !errors.Is(gateErr, tc.is) {
			t.Errorf("%s: gate error does not wrap %v", tc.name, tc.is)
		}
		if gate != (VerificationGate{Decision: VerificationDecisionRejected, RequiresFrozenPlanConsent: true, RequiresImmediateAuthorization: true}) || gate.AllowsAutomaticRun() {
			t.Errorf("%s: rejected gate = %+v", tc.name, gate)
		}
	}
	if got := contractT5JSON(t, valid); got != `{"applicability":"applicable","cost":"quick","mutation_effect":"read_only","permission_effect":"ordinary"}` {
		t.Errorf("profile JSON = %s", got)
	}
	gate, _ := ResolveVerificationGate(VerificationEffectProfile{Applicability: VerificationApplicable, Cost: VerificationCostLong, MutationEffect: VerificationMutationDestructive, PermissionEffect: VerificationPermissionOrdinary})
	contractT5Same(t, "gate JSON", contractT5JSON(t, gate), `{"decision":"immediate_authorization","requires_frozen_plan_consent":true,"requires_immediate_authorization":true}`)
}

func TestContractT5GateDecisionTable(t *testing.T) {
	// Key: applicability/cost/mutation/permission. Value: decision, consent, authorization.
	type outcome struct {
		decision VerificationDecision
		consent  bool
		auth     bool
	}
	gap := outcome{VerificationDecisionRecordEvidenceGap, false, false}
	notApplicable := outcome{VerificationDecisionRecordNotApplicable, false, false}
	table := map[string]outcome{}
	for _, cost := range []string{"quick", "long", "very_long", "unknown"} {
		for _, mutation := range []string{"read_only", "destructive"} {
			for _, permission := range []string{"ordinary", "permission_sensitive"} {
				table["not_applicable/"+cost+"/"+mutation+"/"+permission] = notApplicable
				table["unknown/"+cost+"/"+mutation+"/"+permission] = gap
				table["applicable/unknown/"+mutation+"/"+permission] = gap
			}
		}
	}
	table["applicable/quick/read_only/ordinary"] = outcome{VerificationDecisionAutoRun, false, false}
	table["applicable/quick/destructive/ordinary"] = outcome{VerificationDecisionImmediateAuthorization, false, true}
	table["applicable/quick/read_only/permission_sensitive"] = outcome{VerificationDecisionImmediateAuthorization, false, true}
	table["applicable/quick/destructive/permission_sensitive"] = outcome{VerificationDecisionImmediateAuthorization, false, true}
	for _, cost := range []string{"long", "very_long"} {
		table["applicable/"+cost+"/read_only/ordinary"] = outcome{VerificationDecisionFrozenPlanConsent, true, false}
		table["applicable/"+cost+"/destructive/ordinary"] = outcome{VerificationDecisionImmediateAuthorization, true, true}
		table["applicable/"+cost+"/read_only/permission_sensitive"] = outcome{VerificationDecisionImmediateAuthorization, true, true}
		table["applicable/"+cost+"/destructive/permission_sensitive"] = outcome{VerificationDecisionImmediateAuthorization, true, true}
	}
	if len(table) != 48 {
		t.Fatalf("table has %d rows, want 48", len(table))
	}
	for key, want := range table {
		parts := strings.Split(key, "/")
		gate, err := ResolveVerificationGate(VerificationEffectProfile{
			Applicability: VerificationApplicabilityValue(parts[0]), Cost: VerificationCost(parts[1]),
			MutationEffect: VerificationMutationEffect(parts[2]), PermissionEffect: VerificationPermissionEffect(parts[3]),
		})
		if err != nil {
			t.Errorf("%s: %v", key, err)
			continue
		}
		got := outcome{gate.Decision, gate.RequiresFrozenPlanConsent, gate.RequiresImmediateAuthorization}
		if got != want {
			t.Errorf("%s: got %+v, want %+v", key, got, want)
		}
		if gate.AllowsAutomaticRun() != (key == "applicable/quick/read_only/ordinary") {
			t.Errorf("%s: AllowsAutomaticRun = %v", key, gate.AllowsAutomaticRun())
		}
	}
	// AllowsAutomaticRun requires the decision and both gates open.
	for _, gate := range []VerificationGate{
		{Decision: VerificationDecisionAutoRun, RequiresFrozenPlanConsent: true},
		{Decision: VerificationDecisionAutoRun, RequiresImmediateAuthorization: true},
		{Decision: VerificationDecisionFrozenPlanConsent},
	} {
		if gate.AllowsAutomaticRun() {
			t.Errorf("AllowsAutomaticRun(%+v) = true", gate)
		}
	}
}

func TestContractT5AggregateVerificationCost(t *testing.T) {
	ob := func(costs ...VerificationCost) []VerificationObligation {
		result := make([]VerificationObligation, len(costs))
		for index, cost := range costs {
			result[index].Cost = cost
		}
		return result
	}
	cases := []struct {
		in   []VerificationObligation
		want VerificationCost
	}{
		{nil, VerificationCostUnknown},
		{ob(), VerificationCostUnknown},
		{ob(VerificationCostQuick), VerificationCostQuick},
		{ob(VerificationCostQuick, VerificationCostLong), VerificationCostLong},
		{ob(VerificationCostVeryLong, VerificationCostLong, VerificationCostQuick), VerificationCostVeryLong},
		{ob(VerificationCostQuick, VerificationCostUnknown, VerificationCostVeryLong), VerificationCostUnknown},
		{ob(VerificationCostQuick, ""), VerificationCostUnknown},
		{ob("slow"), VerificationCostUnknown},
	}
	for index, tc := range cases {
		if got := AggregateVerificationCost(tc.in); got != tc.want {
			t.Errorf("case %d: got %q, want %q", index, got, tc.want)
		}
	}
}

func TestContractT5SubjectFormatAndValidation(t *testing.T) {
	subject := contractT5Subject("b")
	contractT5Same(t, "subject JSON", contractT5JSON(t, subject),
		`{"kind":"current-changes","base_tree":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","candidate_tree":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","paths_digest":"sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc","snapshot_identity":"sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}`)
	staged := subject
	staged.Projection, staged.UnbornHead, staged.Kind = ProjectionStaged, true, TargetBaseDiff
	contractT5Same(t, "staged subject JSON", contractT5JSON(t, staged),
		`{"kind":"base-diff","projection":"staged","unborn_head":true,"base_tree":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","candidate_tree":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","paths_digest":"sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc","snapshot_identity":"sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}`)
	var decoded VerificationSubject
	if err := json.Unmarshal([]byte(`{"kind":"fix-diff","base_tree":"`+contractT5Tree("a")+`","candidate_tree":"`+strings.Repeat("b", 64)+`","paths_digest":"`+contractT5SHA("c")+`","snapshot_identity":"`+contractT5SHA("d")+`","extra":1}`), &decoded); err != nil {
		t.Fatal(err)
	}
	if err := decoded.Validate(); err != nil {
		t.Errorf("decoded fix-diff subject with 64-hex tree and unknown field: %v", err)
	}
	for _, kind := range []TargetKind{TargetCurrentChanges, TargetBaseDiff, TargetBaseWorkspaceOverlay, TargetExactRevision, TargetFixDiff} {
		value := subject
		value.Kind = kind
		if err := value.Validate(); err != nil {
			t.Errorf("kind %q: %v", kind, err)
		}
	}
	cases := []struct {
		name   string
		mutate func(*VerificationSubject)
		want   string
	}{
		{"kind", func(s *VerificationSubject) { s.Kind = "branch" }, `verification subject has unsupported target kind "branch"`},
		{"empty kind", func(s *VerificationSubject) { s.Kind = "" }, `verification subject has unsupported target kind ""`},
		{"bad projection", func(s *VerificationSubject) { s.Projection = "index" }, `verification subject: unsupported projection "index"`},
		{"workspace spelled", func(s *VerificationSubject) { s.Projection = ProjectionWorkspace }, "verification subject projection must use its canonical representation"},
		{"short tree", func(s *VerificationSubject) { s.BaseTree = "abc" }, "verification subject requires valid base and candidate Git trees"},
		{"zero tree", func(s *VerificationSubject) { s.CandidateTree = contractT5Tree("0") }, "verification subject requires valid base and candidate Git trees"},
		{"upper tree", func(s *VerificationSubject) { s.CandidateTree = contractT5Tree("B") }, "verification subject requires valid base and candidate Git trees"},
		{"bare digest", func(s *VerificationSubject) { s.PathsDigest = strings.Repeat("c", 64) }, "verification subject requires lowercase SHA-256 path and snapshot identities"},
		{"upper digest", func(s *VerificationSubject) { s.SnapshotIdentity = "sha256:" + strings.Repeat("D", 64) }, "verification subject requires lowercase SHA-256 path and snapshot identities"},
	}
	for _, tc := range cases {
		value := subject
		tc.mutate(&value)
		contractT5ErrText(t, tc.name, value.Validate(), tc.want)
	}
	fromSnapshot, err := VerificationSubjectFromSnapshot(Snapshot{
		Kind: TargetBaseDiff, Projection: ProjectionStaged, UnbornHead: true, BaseTree: contractT5Tree("a"),
		CandidateTree: contractT5Tree("b"), PathsDigest: contractT5SHA("c"), Identity: contractT5SHA("d"),
		Paths: []string{"x"}, LedgerIDs: []string{"f1"}, IntendedUntracked: []string{"y"}, GeneratedPathInterpretation: "anything",
	})
	if err != nil {
		t.Fatal(err)
	}
	if fromSnapshot != (VerificationSubject{Kind: TargetBaseDiff, Projection: ProjectionStaged, UnbornHead: true, BaseTree: contractT5Tree("a"), CandidateTree: contractT5Tree("b"), PathsDigest: contractT5SHA("c"), SnapshotIdentity: contractT5SHA("d")}) {
		t.Errorf("VerificationSubjectFromSnapshot = %+v", fromSnapshot)
	}
	_, err = VerificationSubjectFromSnapshot(Snapshot{Kind: TargetCurrentChanges, Projection: ProjectionWorkspace})
	contractT5ErrText(t, "from snapshot workspace", err, "verification subject projection must use its canonical representation")
}

func TestContractT5RegistryFormatDigestAndValidation(t *testing.T) {
	registry := contractT5Registry(t)
	contractT5Same(t, "registry JSON", contractT5JSON(t, registry),
		`{"schema":"lsh.verification-plan-registry/v1","policy_hash":"sha256:eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee","operational_paths":["ci/run.txt","tools/check.txt"],"obligations":[{"id":"build","requirement_ref":"sha256:3333333333333333333333333333333333333333333333333333333333333333","argv_ref":"sha256:4444444444444444444444444444444444444444444444444444444444444444","capability_ref":"go:build","cost":"long","mandatory_global":true},{"id":"lint","requirement_ref":"sha256:1111111111111111111111111111111111111111111111111111111111111111","argv_ref":"sha256:2222222222222222222222222222222222222222222222222222222222222222","capability_ref":"shell","cost":"quick"}],"digest":"`+contractT5RegistryDigest+`"}`)
	if digest, _ := verificationRegistryDigest(registry); digest != contractT5RegistryDigest {
		t.Errorf("verificationRegistryDigest = %s", digest)
	}
	// The digest is SHA-256 over domain || 0x00 || JSON(record with digest "").
	unsealed := registry
	unsealed.Digest = ""
	sum := sha256.Sum256(append([]byte("lsh.verification-plan-registry-digest/v1\x00"), contractT5JSON(t, unsealed)...))
	contractT5Same(t, "registry digest construction", "sha256:"+hex.EncodeToString(sum[:]), contractT5RegistryDigest)
	empty, err := NewVerificationPlanRegistry(contractT5SHA("e"), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	contractT5Same(t, "empty registry JSON", contractT5JSON(t, empty),
		`{"schema":"lsh.verification-plan-registry/v1","policy_hash":"sha256:eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee","operational_paths":[],"obligations":[],"digest":"`+contractT5EmptyRegistryDigest+`"}`)

	_, err = NewVerificationPlanRegistry(contractT5SHA("e"), []string{"a", "a"}, nil)
	contractT5ErrText(t, "duplicate path", err, `canonical registry paths: duplicate intended-untracked path "a"`)
	_, err = NewVerificationPlanRegistry(contractT5SHA("e"), []string{"./a"}, nil)
	contractT5ErrText(t, "dot path", err, `canonical registry paths: logical path is not canonical: "./a"`)
	_, err = NewVerificationPlanRegistry(contractT5SHA("e"), []string{"/a"}, nil)
	contractT5ErrText(t, "absolute path", err, `canonical registry paths: invalid logical path "/a"`)
	_, err = NewVerificationPlanRegistry("sha256:x", nil, nil)
	contractT5ErrText(t, "policy", err, "unsupported verification registry schema or policy binding")
	duplicate := contractT5Obligations()
	duplicate[1].ID = "lint"
	_, err = NewVerificationPlanRegistry(contractT5SHA("e"), nil, duplicate)
	contractT5ErrText(t, "duplicate obligation", err, "verification registry obligations must be sorted with unique IDs")

	obligationCases := []struct {
		name   string
		mutate func(*VerificationObligation)
		want   string
	}{
		{"empty id", func(o *VerificationObligation) { o.ID = "" }, "verification obligation 0: verification obligation requires canonical ID and capability refs"},
		{"upper id", func(o *VerificationObligation) { o.ID = "Lint" }, "verification obligation 0: verification obligation requires canonical ID and capability refs"},
		{"leading dash", func(o *VerificationObligation) { o.ID = "-lint" }, "verification obligation 0: verification obligation requires canonical ID and capability refs"},
		{"space", func(o *VerificationObligation) { o.CapabilityRef = "go build" }, "verification obligation 0: verification obligation requires canonical ID and capability refs"},
		{"too long", func(o *VerificationObligation) { o.ID = strings.Repeat("a", 161) }, "verification obligation 0: verification obligation requires canonical ID and capability refs"},
		{"requirement", func(o *VerificationObligation) { o.RequirementRef = "x" }, "verification obligation 0: verification obligation requires exact requirement and argv SHA-256 refs"},
		{"argv", func(o *VerificationObligation) { o.ArgvRef = "" }, "verification obligation 0: verification obligation requires exact requirement and argv SHA-256 refs"},
		{"cost", func(o *VerificationObligation) { o.Cost = "" }, `verification obligation 0: unsupported verification cost ""`},
	}
	for _, tc := range obligationCases {
		obligation := contractT5Obligations()[0]
		tc.mutate(&obligation)
		_, err := NewVerificationPlanRegistry(contractT5SHA("e"), nil, []VerificationObligation{obligation})
		contractT5ErrText(t, tc.name, err, tc.want)
	}
	okID := contractT5Obligations()[0]
	okID.ID, okID.CapabilityRef, okID.Cost = strings.Repeat("a", 160), "0a.b_c-d/e:f", VerificationCostUnknown
	if _, err := NewVerificationPlanRegistry(contractT5SHA("e"), nil, []VerificationObligation{okID}); err != nil {
		t.Errorf("160-byte ID and full alphabet: %v", err)
	}

	validateCases := []struct {
		name   string
		mutate func(*VerificationPlanRegistry)
		want   string
	}{
		{"schema", func(r *VerificationPlanRegistry) { r.Schema = "lsh.verification-plan-registry/v2" }, "unsupported verification registry schema or policy binding"},
		{"nil paths", func(r *VerificationPlanRegistry) { r.OperationalPaths = nil }, "verification registry operational paths must be an explicit array"},
		{"unsorted paths", func(r *VerificationPlanRegistry) { r.OperationalPaths = []string{"z", "a"} }, "verification registry operational paths must be canonical"},
		{"nil obligations", func(r *VerificationPlanRegistry) { r.Obligations = nil }, "verification registry obligations must be an explicit array"},
		{"unsorted obligations", func(r *VerificationPlanRegistry) {
			r.Obligations = []VerificationObligation{r.Obligations[1], r.Obligations[0]}
		}, "verification registry obligations must be sorted with unique IDs"},
		{"digest", func(r *VerificationPlanRegistry) { r.Digest = contractT5SHA("0") }, "verification registry digest does not match its canonical content"},
	}
	for _, tc := range validateCases {
		value := contractT5Registry(t)
		value.OperationalPaths = append([]string(nil), value.OperationalPaths...)
		value.Obligations = append([]VerificationObligation(nil), value.Obligations...)
		tc.mutate(&value)
		contractT5ErrText(t, tc.name, value.Validate(), tc.want)
	}
	var decoded VerificationPlanRegistry
	if err := json.Unmarshal([]byte(contractT5JSON(t, registry)), &decoded); err != nil || decoded.Validate() != nil {
		t.Errorf("round trip registry: %v %v", err, decoded.Validate())
	}
}

func TestContractT5ApplicabilityFormatDigestAndValidation(t *testing.T) {
	registry := contractT5Registry(t)
	applicable := contractT5Applicability(t, contractT5Subject("b"), registry, VerificationApplicable)
	contractT5Same(t, "applicability JSON", contractT5JSON(t, applicable),
		`{"schema":"lsh.verification-applicability/v1","classifier_version":"lsh.verification-classifier/v1","subject":{"kind":"current-changes","base_tree":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","candidate_tree":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","paths_digest":"sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc","snapshot_identity":"sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"},"policy_hash":"sha256:eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee","registry_digest":"`+contractT5RegistryDigest+`","decision":"applicable","content_activity":"active","reasons":[{"code":"active_source","path":"main.go"}],"evidence_refs":[],"digest":"`+contractT5ApplicabilityDigest+`"}`)
	if err := applicable.Validate(); err != nil {
		t.Fatalf("valid applicability: %v", err)
	}
	unsealed := applicable
	unsealed.Digest = ""
	sum := sha256.Sum256(append([]byte("lsh.verification-applicability-digest/v1\x00"), contractT5JSON(t, unsealed)...))
	contractT5Same(t, "applicability digest construction", "sha256:"+hex.EncodeToString(sum[:]), contractT5ApplicabilityDigest)
	unknown := contractT5Applicability(t, contractT5Subject("b"), registry, VerificationUnknown)
	contractT5Same(t, "unknown reasons JSON", contractT5JSON(t, unknown.Reasons), `[{"code":"unknown_content"}]`)
	contractT5Same(t, "unknown digest", unknown.Digest, contractT5UnknownApplicabilityDigest)

	reason := func(code VerificationApplicabilityReasonCode, path string) VerificationApplicabilityReason {
		return VerificationApplicabilityReason{Code: code, Path: path}
	}
	passive := reason(VerificationReasonPassiveDocument, "README.md")
	active := reason(VerificationReasonActiveSource, "main.go")
	unknownReason := reason(VerificationReasonUnknownBinary, "blob.dat")
	mixed := reason(VerificationReasonMixedContent, "")
	valid := []struct {
		decision VerificationApplicabilityValue
		activity VerificationContentActivity
		reasons  []VerificationApplicabilityReason
	}{
		{VerificationNotApplicable, VerificationContentPassive, []VerificationApplicabilityReason{passive}},
		{VerificationApplicable, VerificationContentActive, []VerificationApplicabilityReason{active}},
		{VerificationApplicable, VerificationContentActive, []VerificationApplicabilityReason{active, mixed, passive}},
		{VerificationUnknown, VerificationContentUnknown, []VerificationApplicabilityReason{unknownReason}},
		{VerificationUnknown, VerificationContentUnknown, []VerificationApplicabilityReason{passive, reason(VerificationReasonUnknownContent, "notes.txt")}},
		{VerificationUnknown, VerificationContentUnknown, []VerificationApplicabilityReason{active, mixed, passive, unknownReason}},
	}
	for index, tc := range valid {
		value := applicable
		value.Decision, value.ContentActivity, value.Reasons = tc.decision, tc.activity, tc.reasons
		if err := contractT5Seal(t, value).Validate(); err != nil {
			t.Errorf("valid row %d: %v", index, err)
		}
	}
	cases := []struct {
		name   string
		mutate func(*VerificationApplicability)
		want   string
	}{
		{"schema", func(a *VerificationApplicability) { a.Schema = "x" }, "unsupported verification applicability schema or classifier"},
		{"classifier", func(a *VerificationApplicability) { a.ClassifierVersion = "lsh.verification-classifier/v2" }, "unsupported verification applicability schema or classifier"},
		{"subject", func(a *VerificationApplicability) { a.Subject.Kind = "x" }, `verification subject has unsupported target kind "x"`},
		{"policy", func(a *VerificationApplicability) { a.PolicyHash = "" }, "verification applicability requires policy and registry SHA-256 bindings"},
		{"registry", func(a *VerificationApplicability) { a.RegistryDigest = "sha256:" }, "verification applicability requires policy and registry SHA-256 bindings"},
		{"no reasons", func(a *VerificationApplicability) { a.Reasons = nil }, "verification applicability reasons must be non-empty and canonical"},
		{"unsorted reasons", func(a *VerificationApplicability) { a.Reasons = []VerificationApplicabilityReason{passive, active} }, "verification applicability reasons must be non-empty and canonical"},
		{"duplicate reasons", func(a *VerificationApplicability) { a.Reasons = []VerificationApplicabilityReason{active, active} }, "verification applicability reasons must be non-empty and canonical"},
		{"path not canonical", func(a *VerificationApplicability) {
			a.Reasons = []VerificationApplicabilityReason{reason(VerificationReasonActiveSource, "./main.go")}
		}, "verification applicability reasons must be non-empty and canonical"},
		{"unknown code", func(a *VerificationApplicability) {
			a.Reasons = []VerificationApplicabilityReason{reason("weird", "a")}
		}, `invalid verification applicability reason reviewtransaction.VerificationApplicabilityReason{Code:"weird", Path:"a"}`},
		{"active without path", func(a *VerificationApplicability) {
			a.Reasons = []VerificationApplicabilityReason{reason(VerificationReasonActiveSource, "")}
		}, `invalid verification applicability reason reviewtransaction.VerificationApplicabilityReason{Code:"active_source", Path:""}`},
		{"mixed with path", func(a *VerificationApplicability) {
			a.Reasons = []VerificationApplicabilityReason{active, reason(VerificationReasonMixedContent, "x")}
		}, `invalid verification applicability reason reviewtransaction.VerificationApplicabilityReason{Code:"mixed_content", Path:"x"}`},
		{"nil evidence", func(a *VerificationApplicability) { a.EvidenceRefs = nil }, "verification applicability evidence refs must be canonical lowercase SHA-256 identities"},
		{"unsorted evidence", func(a *VerificationApplicability) { a.EvidenceRefs = []string{contractT5SHA("2"), contractT5SHA("1")} }, "verification applicability evidence refs must be canonical lowercase SHA-256 identities"},
		{"not applicable active", func(a *VerificationApplicability) {
			a.Decision, a.ContentActivity = VerificationNotApplicable, VerificationContentPassive
		}, "not-applicable verification must bind passive content"},
		{"not applicable wrong activity", func(a *VerificationApplicability) {
			a.Decision, a.ContentActivity, a.Reasons = VerificationNotApplicable, VerificationContentActive, []VerificationApplicabilityReason{passive}
		}, "not-applicable verification must bind passive content"},
		{"applicable passive only", func(a *VerificationApplicability) { a.Reasons = []VerificationApplicabilityReason{passive} }, "applicable verification must bind active content"},
		{"applicable mixed missing", func(a *VerificationApplicability) { a.Reasons = []VerificationApplicabilityReason{active, passive} }, "applicable verification must bind active content"},
		{"applicable mixed alone", func(a *VerificationApplicability) { a.Reasons = []VerificationApplicabilityReason{active, mixed} }, "applicable verification must bind active content"},
		{"applicable with unknown", func(a *VerificationApplicability) {
			a.Reasons = []VerificationApplicabilityReason{active, unknownReason}
		}, "applicable verification must bind active content"},
		{"unknown without unknown", func(a *VerificationApplicability) {
			a.Decision, a.ContentActivity = VerificationUnknown, VerificationContentUnknown
		}, "unknown verification applicability must bind unknown content"},
		{"unknown missing mixed", func(a *VerificationApplicability) {
			a.Decision, a.ContentActivity, a.Reasons = VerificationUnknown, VerificationContentUnknown, []VerificationApplicabilityReason{active, passive, unknownReason}
		}, "unknown verification applicability must bind unknown content"},
		{"decision", func(a *VerificationApplicability) { a.Decision = "maybe" }, `unsupported verification applicability "maybe"`},
		{"digest", func(a *VerificationApplicability) { a.Digest = contractT5SHA("0") }, "verification applicability digest does not match its canonical content"},
	}
	for _, tc := range cases {
		value := applicable
		tc.mutate(&value)
		contractT5ErrText(t, tc.name, value.Validate(), tc.want)
	}
}

func contractT5Plan(t *testing.T, applicability VerificationApplicability, registry VerificationPlanRegistry) VerificationPlan {
	t.Helper()
	plan, err := BuildVerificationPlan(applicability, registry)
	if err != nil {
		t.Fatalf("BuildVerificationPlan: %v", err)
	}
	return plan
}

func contractT5Reseal(t *testing.T, plan VerificationPlan) VerificationPlan {
	t.Helper()
	digest, err := verificationPlanDigest(plan)
	if err != nil {
		t.Fatal(err)
	}
	plan.Digest = digest
	return plan
}

func TestContractT5PlanFormatDigestAndValidation(t *testing.T) {
	registry := contractT5Registry(t)
	applicable := contractT5Applicability(t, contractT5Subject("b"), registry, VerificationApplicable)
	plan := contractT5Plan(t, applicable, registry)
	contractT5Same(t, "plan JSON", contractT5JSON(t, plan),
		`{"schema":"lsh.verification-plan/v1","subject":{"kind":"current-changes","base_tree":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","candidate_tree":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","paths_digest":"sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc","snapshot_identity":"sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"},"policy_hash":"sha256:eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee","registry_digest":"`+contractT5RegistryDigest+`","applicability_digest":"`+contractT5ApplicabilityDigest+`","applicability":"applicable","obligations":[{"id":"build","requirement_ref":"sha256:3333333333333333333333333333333333333333333333333333333333333333","argv_ref":"sha256:4444444444444444444444444444444444444444444444444444444444444444","capability_ref":"go:build","cost":"long","mandatory_global":true},{"id":"lint","requirement_ref":"sha256:1111111111111111111111111111111111111111111111111111111111111111","argv_ref":"sha256:2222222222222222222222222222222222222222222222222222222222222222","capability_ref":"shell","cost":"quick"}],"digest":"`+contractT5PlanDigest+`"}`)
	unsealed := plan
	unsealed.Digest = ""
	sum := sha256.Sum256(append([]byte("lsh.verification-plan-digest/v1\x00"), contractT5JSON(t, unsealed)...))
	contractT5Same(t, "plan digest construction", "sha256:"+hex.EncodeToString(sum[:]), contractT5PlanDigest)
	unknownPlan := contractT5Plan(t, contractT5Applicability(t, contractT5Subject("b"), registry, VerificationUnknown), registry)
	contractT5Same(t, "unknown plan obligations", contractT5JSON(t, unknownPlan.Obligations), `[]`)
	contractT5Same(t, "unknown plan digest", unknownPlan.Digest, contractT5UnknownPlanDigest)
	notApplicablePlan := contractT5Plan(t, contractT5Applicability(t, contractT5Subject("b"), registry, VerificationNotApplicable), registry)
	contractT5Same(t, "not-applicable plan obligations", contractT5JSON(t, notApplicablePlan.Obligations), `[]`)

	empty, err := NewVerificationPlanRegistry(contractT5SHA("e"), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = BuildVerificationPlan(contractT5Applicability(t, contractT5Subject("b"), empty, VerificationApplicable), empty)
	contractT5ErrText(t, "empty applicable registry", err, "applicable verification requires at least one exact obligation")
	if _, err := BuildVerificationPlan(contractT5Applicability(t, contractT5Subject("b"), empty, VerificationNotApplicable), empty); err != nil {
		t.Errorf("not-applicable plan on empty registry: %v", err)
	}
	_, err = BuildVerificationPlan(applicable, empty)
	contractT5ErrText(t, "bindings differ", err, "verification applicability and registry bindings differ")
	broken := applicable
	broken.Digest = ""
	_, err = BuildVerificationPlan(broken, registry)
	contractT5ErrText(t, "applicability first", err, "verification applicability digest does not match its canonical content")

	cases := []struct {
		name   string
		mutate func(*VerificationPlan)
		reseal bool
		want   string
	}{
		{"schema", func(p *VerificationPlan) { p.Schema = "x" }, false, "unsupported verification plan schema"},
		{"subject", func(p *VerificationPlan) { p.Subject.BaseTree = "" }, false, "verification subject requires valid base and candidate Git trees"},
		{"bindings", func(p *VerificationPlan) { p.ApplicabilityDigest = "x" }, false, "verification plan requires exact policy, registry, and applicability bindings"},
		{"nil obligations", func(p *VerificationPlan) { p.Obligations = nil }, false, "verification plan obligations must be an explicit array"},
		{"empty applicable", func(p *VerificationPlan) { p.Obligations = []VerificationObligation{} }, false, "applicable verification plan requires obligations"},
		{"unknown with work", func(p *VerificationPlan) { p.Applicability = VerificationUnknown }, false, "non-executable verification applicability cannot carry obligations"},
		{"bad applicability", func(p *VerificationPlan) { p.Applicability = "x" }, false, `unsupported verification plan applicability "x"`},
		{"bad obligation", func(p *VerificationPlan) {
			p.Obligations = []VerificationObligation{{ID: "x"}}
		}, false, "verification plan obligation 0: verification obligation requires canonical ID and capability refs"},
		{"unsorted", func(p *VerificationPlan) {
			p.Obligations = []VerificationObligation{p.Obligations[1], p.Obligations[0]}
		}, false, "verification plan obligations must be sorted with unique IDs"},
		{"digest", func(p *VerificationPlan) { p.Digest = contractT5SHA("0") }, false, "verification plan digest does not match its canonical content"},
		{"other subject", func(p *VerificationPlan) { p.Subject = contractT5Subject("d") }, true, "verification plan does not bind the exact applicability and registry"},
		{"subset", func(p *VerificationPlan) { p.Obligations = p.Obligations[:1] }, true, "verification plan must contain the complete owner-issued registry"},
		{"altered obligation", func(p *VerificationPlan) {
			p.Obligations = append([]VerificationObligation(nil), p.Obligations...)
			p.Obligations[0].MandatoryGlobal = false
		}, true, `verification plan obligation "build" is not the exact registry obligation`},
	}
	for _, tc := range cases {
		value := plan
		value.Obligations = append([]VerificationObligation(nil), plan.Obligations...)
		tc.mutate(&value)
		if tc.reseal {
			value = contractT5Reseal(t, value)
		}
		contractT5ErrText(t, tc.name, ValidateVerificationPlan(applicable, registry, value), tc.want)
	}
	contractT5ErrText(t, "registry checked before plan", ValidateVerificationPlan(applicable, VerificationPlanRegistry{}, VerificationPlan{}), "unsupported verification registry schema or policy binding")
}

func contractT5Result(plan VerificationPlan, aggregate VerificationAggregate, completed ...string) VerificationResultRef {
	if completed == nil {
		completed = []string{}
	}
	return VerificationResultRef{
		Schema: VerificationResultRefSchema, ResultRef: contractT5SHA("f"), Subject: plan.Subject,
		PolicyHash: plan.PolicyHash, PlanDigest: plan.Digest, ApplicabilityDigest: plan.ApplicabilityDigest,
		Aggregate: aggregate, CompletedObligations: completed, EvidenceRefs: []string{contractT5SHA("9")},
	}
}

func TestContractT5ResultRefFormatAndRules(t *testing.T) {
	registry := contractT5Registry(t)
	applicability := contractT5Applicability(t, contractT5Subject("b"), registry, VerificationApplicable)
	plan := contractT5Plan(t, applicability, registry)
	notApplicability := contractT5Applicability(t, contractT5Subject("b"), registry, VerificationNotApplicable)
	notPlan := contractT5Plan(t, notApplicability, registry)
	unknownApplicability := contractT5Applicability(t, contractT5Subject("b"), registry, VerificationUnknown)
	unknownPlan := contractT5Plan(t, unknownApplicability, registry)

	complete := contractT5Result(plan, VerificationAggregateComplete, "build", "lint")
	contractT5Same(t, "result JSON", contractT5JSON(t, complete),
		`{"schema":"lsh.verification-result-ref/v1","result_ref":"sha256:ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff","subject":{"kind":"current-changes","base_tree":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","candidate_tree":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","paths_digest":"sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc","snapshot_identity":"sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"},"policy_hash":"sha256:eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee","plan_digest":"`+contractT5PlanDigest+`","applicability_digest":"`+contractT5ApplicabilityDigest+`","aggregate":"complete","completed_obligations":["build","lint"],"evidence_refs":["sha256:9999999999999999999999999999999999999999999999999999999999999999"]}`)

	structural := []struct {
		name   string
		mutate func(*VerificationResultRef)
		want   string
	}{
		{"schema", func(r *VerificationResultRef) { r.Schema = "x" }, "unsupported verification result-ref schema or immutable result ref"},
		{"result ref", func(r *VerificationResultRef) { r.ResultRef = "f" }, "unsupported verification result-ref schema or immutable result ref"},
		{"subject", func(r *VerificationResultRef) { r.Subject.PathsDigest = "" }, "verification subject requires lowercase SHA-256 path and snapshot identities"},
		{"plan digest", func(r *VerificationResultRef) { r.PlanDigest = "" }, "verification result ref requires exact policy, plan, and applicability bindings"},
		{"nil completed", func(r *VerificationResultRef) { r.CompletedObligations = nil }, "verification result ref arrays must be canonical"},
		{"unsorted completed", func(r *VerificationResultRef) { r.CompletedObligations = []string{"lint", "build"} }, "verification result ref arrays must be canonical"},
		{"nil evidence", func(r *VerificationResultRef) { r.EvidenceRefs = nil }, "verification result ref arrays must be canonical"},
		{"aggregate", func(r *VerificationResultRef) { r.Aggregate = "done" }, `unsupported verification aggregate "done"`},
	}
	for _, tc := range structural {
		value := complete
		tc.mutate(&value)
		contractT5ErrText(t, tc.name, value.Validate(), tc.want)
	}
	rules := []struct {
		name          string
		applicability VerificationApplicability
		plan          VerificationPlan
		result        VerificationResultRef
		want          string
	}{
		{"complete", applicability, plan, complete, ""},
		{"partial subset", applicability, plan, contractT5Result(plan, VerificationAggregatePartial, "lint"), ""},
		{"failed empty", applicability, plan, contractT5Result(plan, VerificationAggregateFailed), ""},
		{"unavailable", applicability, plan, contractT5Result(plan, VerificationAggregateUnavailable), ""},
		{"not required", notApplicability, notPlan, contractT5Result(notPlan, VerificationAggregateNotRequired), ""},
		{"complete missing one", applicability, plan, contractT5Result(plan, VerificationAggregateComplete, "lint"), "complete verification must complete every planned obligation exactly"},
		{"unplanned", applicability, plan, contractT5Result(plan, VerificationAggregatePartial, "deploy"), `verification result completed unplanned obligation "deploy"`},
		{"not required on applicable", applicability, plan, contractT5Result(plan, VerificationAggregateNotRequired), "not-required verification requires a native not-applicable empty plan"},
		{"not required on unknown", unknownApplicability, unknownPlan, contractT5Result(unknownPlan, VerificationAggregateNotRequired), "not-required verification requires a native not-applicable empty plan"},
		{"complete on not applicable", notApplicability, notPlan, contractT5Result(notPlan, VerificationAggregateComplete), "complete verification requires a native applicable plan"},
		{"failed on unknown", unknownApplicability, unknownPlan, contractT5Result(unknownPlan, VerificationAggregateFailed), "unknown or not-applicable verification cannot publish an execution result"},
		{"partial on not applicable", notApplicability, notPlan, contractT5Result(notPlan, VerificationAggregatePartial), "unknown or not-applicable verification cannot publish an execution result"},
		{"other plan", applicability, plan, contractT5Result(notPlan, VerificationAggregateComplete, "build", "lint"), "verification result ref does not bind the exact plan subject and policy"},
	}
	for _, tc := range rules {
		err := ValidateVerificationResultRef(tc.applicability, registry, tc.plan, tc.result)
		if tc.want == "" {
			if err != nil {
				t.Errorf("%s: %v", tc.name, err)
			}
			continue
		}
		contractT5ErrText(t, tc.name, err, tc.want)
	}
}

func TestContractT5CorrectionImpactClosure(t *testing.T) {
	registry := contractT5Registry(t)
	originalApplicability := contractT5Applicability(t, contractT5Subject("b"), registry, VerificationApplicable)
	originalPlan := contractT5Plan(t, originalApplicability, registry)
	correctedApplicability := contractT5Applicability(t, contractT5Subject("d"), registry, VerificationApplicable)
	correctedPlan := contractT5Plan(t, correctedApplicability, registry)
	result := contractT5Result(correctedPlan, VerificationAggregateComplete, "build", "lint")
	closure, err := BuildCorrectionImpactClosure(originalApplicability, registry, originalPlan, correctedApplicability, registry, correctedPlan, result)
	if err != nil {
		t.Fatalf("BuildCorrectionImpactClosure: %v", err)
	}
	got := contractT5JSON(t, closure)
	resultJSON := contractT5JSON(t, result)
	want := `{"schema":"lsh.correction-impact-closure/v1","original_subject":` + contractT5JSON(t, originalPlan.Subject) +
		`,"corrected_subject":` + contractT5JSON(t, correctedPlan.Subject) +
		`,"original_plan_digest":"` + contractT5PlanDigest + `","corrected_plan_digest":"` + contractT5CorrectedPlanDigest +
		`","original_policy_hash":"sha256:eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee","corrected_policy_hash":"sha256:eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee","original_registry_digest":"` + contractT5RegistryDigest +
		`","corrected_registry_digest":"` + contractT5RegistryDigest +
		`","affected_obligations":["build","lint"],"mandatory_global_obligations":["build"],"rerun_obligations":["build","lint"],"result":` + resultJSON +
		`,"digest":"` + contractT5ClosureDigest + `"}`
	contractT5Same(t, "closure JSON", got, want)
	if digest, _ := correctionImpactClosureDigest(closure); digest != contractT5ClosureDigest {
		t.Errorf("correctionImpactClosureDigest = %s", digest)
	}
	unsealed := closure
	unsealed.Digest = ""
	sum := sha256.Sum256(append([]byte("lsh.correction-impact-closure-digest/v1\x00"), contractT5JSON(t, unsealed)...))
	contractT5Same(t, "closure digest construction", "sha256:"+hex.EncodeToString(sum[:]), contractT5ClosureDigest)

	_, err = BuildCorrectionImpactClosure(originalApplicability, registry, originalPlan, originalApplicability, registry, originalPlan, contractT5Result(originalPlan, VerificationAggregateComplete, "build", "lint"))
	contractT5ErrText(t, "same subject", err, "correction-impact closure requires a changed immutable subject")
	_, err = BuildCorrectionImpactClosure(originalApplicability, registry, originalPlan, correctedApplicability, registry, correctedPlan, contractT5Result(correctedPlan, VerificationAggregateFailed))
	contractT5ErrText(t, "failed result", err, "applicable correction closure requires a complete result")

	notApplicability := contractT5Applicability(t, contractT5Subject("d"), registry, VerificationNotApplicable)
	notPlan := contractT5Plan(t, notApplicability, registry)
	notClosure, err := BuildCorrectionImpactClosure(originalApplicability, registry, originalPlan, notApplicability, registry, notPlan, contractT5Result(notPlan, VerificationAggregateNotRequired))
	if err != nil {
		t.Fatalf("not-applicable correction: %v", err)
	}
	contractT5Same(t, "not-applicable sets", contractT5JSON(t, []any{notClosure.AffectedObligations, notClosure.MandatoryGlobalObligations, notClosure.RerunObligations}), `[[],[],[]]`)

	smaller, err := NewVerificationPlanRegistry(contractT5SHA("e"), nil, contractT5Obligations()[1:])
	if err != nil {
		t.Fatal(err)
	}
	smallerApplicability := contractT5Applicability(t, contractT5Subject("d"), smaller, VerificationApplicable)
	smallerPlan := contractT5Plan(t, smallerApplicability, smaller)
	_, err = BuildCorrectionImpactClosure(originalApplicability, registry, originalPlan, smallerApplicability, smaller, smallerPlan, contractT5Result(smallerPlan, VerificationAggregateComplete, "build"))
	contractT5ErrText(t, "drops", err, `corrected verification plan drops original obligation "lint"`)

	unknownApplicability := contractT5Applicability(t, contractT5Subject("d"), registry, VerificationUnknown)
	unknownPlan := contractT5Plan(t, unknownApplicability, registry)
	unknownClosure := closure
	unknownClosure.CorrectedSubject, unknownClosure.CorrectedPlanDigest = unknownPlan.Subject, unknownPlan.Digest
	unknownClosure.AffectedObligations, unknownClosure.MandatoryGlobalObligations, unknownClosure.RerunObligations = []string{}, []string{}, []string{}
	contractT5ErrText(t, "unknown corrected", ValidateCorrectionImpactClosure(originalApplicability, registry, originalPlan, unknownApplicability, registry, unknownPlan, unknownClosure), "unknown corrected applicability cannot close a correction")

	cases := []struct {
		name   string
		mutate func(*CorrectionImpactClosure)
		want   string
	}{
		{"schema", func(c *CorrectionImpactClosure) { c.Schema = "x" }, "unsupported correction-impact closure schema"},
		{"binding", func(c *CorrectionImpactClosure) { c.OriginalPolicyHash = contractT5SHA("1") }, "correction-impact closure does not bind the exact plans"},
		{"nil set", func(c *CorrectionImpactClosure) { c.MandatoryGlobalObligations = nil }, "correction-impact obligation sets must be canonical"},
		{"rerun", func(c *CorrectionImpactClosure) { c.RerunObligations = []string{"build"} }, "correction-impact closure must rerun the exact conservative corrected plan"},
		{"mandatory", func(c *CorrectionImpactClosure) { c.MandatoryGlobalObligations = []string{} }, "correction-impact closure must rerun the exact conservative corrected plan"},
		{"result binding", func(c *CorrectionImpactClosure) { c.Result.ResultRef = "x" }, "unsupported verification result-ref schema or immutable result ref"},
		{"digest", func(c *CorrectionImpactClosure) { c.Digest = contractT5SHA("0") }, "correction-impact closure digest does not match its canonical content"},
	}
	for _, tc := range cases {
		value := closure
		tc.mutate(&value)
		contractT5ErrText(t, tc.name, ValidateCorrectionImpactClosure(originalApplicability, registry, originalPlan, correctedApplicability, registry, correctedPlan, value), tc.want)
	}
}

func contractT5Env(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_NAME", "Contract")
	t.Setenv("GIT_AUTHOR_EMAIL", "contract@example.invalid")
	t.Setenv("GIT_COMMITTER_NAME", "Contract")
	t.Setenv("GIT_COMMITTER_EMAIL", "contract@example.invalid")
	t.Setenv("GIT_AUTHOR_DATE", "2026-01-01T00:00:00Z")
	t.Setenv("GIT_COMMITTER_DATE", "2026-01-01T00:00:00Z")
}

func contractT5Git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, output)
	}
	return strings.TrimSpace(string(output))
}

func contractT5Write(t *testing.T, dir, name, content string, mode os.FileMode) {
	t.Helper()
	full := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(full, mode); err != nil {
		t.Fatal(err)
	}
}

// contractT5Repo commits base files, then applies candidate edits to the
// working tree (an empty string removes the file).
func contractT5Repo(t *testing.T, base, candidate map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	contractT5Git(t, dir, "init", "-q", "-b", "main")
	for name, content := range base {
		contractT5Write(t, dir, name, content, 0o644)
	}
	contractT5Git(t, dir, "add", "-A")
	contractT5Git(t, dir, "commit", "-q", "-m", "base")
	for name, content := range candidate {
		if content == "" {
			if err := os.Remove(filepath.Join(dir, filepath.FromSlash(name))); err != nil {
				t.Fatal(err)
			}
			continue
		}
		contractT5Write(t, dir, name, content, 0o644)
	}
	return dir
}

func contractT5Snapshot(t *testing.T, repo string) Snapshot {
	t.Helper()
	snapshot, err := (SnapshotBuilder{Repo: repo}).BuildStoredSnapshot(context.Background(), Target{Kind: TargetCurrentChanges, IntendedUntracked: []string{}})
	if err != nil {
		t.Fatalf("BuildStoredSnapshot: %v", err)
	}
	return snapshot
}

const contractT5PassiveSVG = `<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"><rect width="1" height="1"/></svg>`

func TestContractT5ClassifierReasonTable(t *testing.T) {
	contractT5Env(t)
	base := map[string]string{
		"README.md": "base\n", "README": "base\n", "deleted.md": "base\n",
		"docs/script.md": "base\n", "docs/import.md": "base\n", "docs/fenced.md": "base\n",
		"docs/open-fence.md": "base\n", "docs/handler.md": "base\n", "docs/template.md": "base\n",
		"docs/invalid.md": "base\n", "docs/include.rst": "base\n", "docs/include.adoc": "base\n",
		"docs/passthrough.adoc": "base\n",
		"logo.svg":              contractT5PassiveSVG, "script.svg": contractT5PassiveSVG, "handler.svg": contractT5PassiveSVG,
		"remote.svg": contractT5PassiveSVG, "anchor.svg": contractT5PassiveSVG, "notsvg.svg": contractT5PassiveSVG,
		"broken.svg": contractT5PassiveSVG,
		"page.mdx":   "# Title\n", "component.mdx": "# Title\n",
		"main.go": "package main\n", "styles.css": "a{}\n", "config.yaml": "a: 1\n",
		"ops/policy.md": "base\n", "AGENTS.md": "base\n",
		"photo.png": "\x89PNG\x00\x01", "image.webp": "a\n", "blob.dat": "\x00\x01\x02",
		"notes.txt": "base\n", "tools/check.txt": "base\n",
	}
	candidate := map[string]string{
		"README.md": "plain prose\n", "README": "changed\n", "deleted.md": "",
		"docs/script.md": "<script>x</script>\n", "docs/import.md": "Import the data first.\n",
		"docs/fenced.md": "```\n<script>\n```\n", "docs/open-fence.md": "```\nunterminated\n",
		"docs/handler.md": "x one = 1\n", "docs/template.md": "{{ name }}\n",
		"docs/invalid.md": "\xff\xfe text\n", "docs/include.rst": ".. include:: other.rst\n",
		"docs/include.adoc": "include::other.adoc[]\n", "docs/passthrough.adoc": "++++\n",
		"logo.svg":    `<svg xmlns="http://www.w3.org/2000/svg"><rect width="2" height="2"/></svg>`,
		"script.svg":  `<svg xmlns="http://www.w3.org/2000/svg"><script>x</script></svg>`,
		"handler.svg": `<svg xmlns="http://www.w3.org/2000/svg" onload="x()"></svg>`,
		"remote.svg":  `<svg xmlns="http://www.w3.org/2000/svg"><image href="https://example.invalid/a.png"/></svg>`,
		"anchor.svg":  `<svg xmlns="http://www.w3.org/2000/svg"><use href="#a"/></svg>`,
		"notsvg.svg":  `<html></html>`, "broken.svg": `<svg`,
		"page.mdx": "# Title\n\nMore prose.\n", "component.mdx": "import X from './x'\n\n<X />\n",
		"main.go": "package main\n\nfunc main() {}\n", "styles.css": "b{}\n", "config.yaml": "a: 2\n",
		"ops/policy.md": "changed\n", "AGENTS.md": "changed\n",
		"photo.png": "\x89PNG\x00\x02", "image.webp": "b\n", "blob.dat": "\x00\x01\x03",
		"notes.txt": "changed\n", "tools/check.txt": "changed\n",
	}
	repo := contractT5Repo(t, base, candidate)
	contractT5Write(t, repo, "run.sh", "echo run\n", 0o755)
	contractT5Write(t, repo, "tool.sh", "echo tool\n", 0o755)
	if err := os.Symlink("README.md", filepath.Join(repo, "link")); err != nil {
		t.Fatal(err)
	}
	contractT5Git(t, repo, "add", "run.sh", "tool.sh", "link")
	contractT5Git(t, repo, "commit", "-q", "-m", "modes")
	if err := os.Chmod(filepath.Join(repo, "run.sh"), 0o644); err != nil {
		t.Fatal(err)
	}
	contractT5Write(t, repo, "tool.sh", "echo changed\n", 0o755)
	if err := os.Remove(filepath.Join(repo, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("notes.txt", filepath.Join(repo, "link")); err != nil {
		t.Fatal(err)
	}
	snapshot := contractT5Snapshot(t, repo)

	registry, err := NewVerificationPlanRegistry(contractT5SHA("e"), []string{"tools/check.txt"}, contractT5Obligations())
	if err != nil {
		t.Fatal(err)
	}
	applicability, err := (SnapshotBuilder{Repo: repo}).ClassifyVerificationApplicability(context.Background(), snapshot, registry, []string{})
	if err != nil {
		t.Fatalf("ClassifyVerificationApplicability: %v", err)
	}
	gotCodes := map[string]VerificationApplicabilityReasonCode{}
	for _, reason := range applicability.Reasons {
		gotCodes[reason.Path] = reason.Code
	}
	want := map[string]VerificationApplicabilityReasonCode{
		"":          VerificationReasonMixedContent,
		"README.md": VerificationReasonPassiveDocument, "README": VerificationReasonPassiveDocument,
		"deleted.md": VerificationReasonPassiveDocument, "docs/script.md": VerificationReasonActiveSource,
		"docs/import.md": VerificationReasonActiveSource, "docs/fenced.md": VerificationReasonPassiveDocument,
		"docs/open-fence.md": VerificationReasonUnknownContent, "docs/handler.md": VerificationReasonActiveSource,
		"docs/template.md": VerificationReasonActiveSource, "docs/invalid.md": VerificationReasonUnknownContent,
		"docs/include.rst": VerificationReasonActiveSource, "docs/include.adoc": VerificationReasonActiveSource,
		"docs/passthrough.adoc": VerificationReasonActiveSource,
		"logo.svg":              VerificationReasonPassiveImage, "script.svg": VerificationReasonActiveSource,
		"handler.svg": VerificationReasonActiveSource, "remote.svg": VerificationReasonActiveSource,
		"anchor.svg": VerificationReasonPassiveImage, "notsvg.svg": VerificationReasonActiveSource,
		"broken.svg": VerificationReasonActiveSource,
		"page.mdx":   VerificationReasonPassiveDocument, "component.mdx": VerificationReasonActiveMDX,
		"main.go": VerificationReasonActiveSource, "styles.css": VerificationReasonActiveSource,
		"config.yaml": VerificationReasonActiveConfig, "ops/policy.md": VerificationReasonActiveOperational,
		"AGENTS.md": VerificationReasonActiveOperational, "photo.png": VerificationReasonPassiveImage,
		"image.webp": VerificationReasonPassiveImage, "blob.dat": VerificationReasonUnknownBinary,
		"notes.txt": VerificationReasonUnknownContent, "tools/check.txt": VerificationReasonActiveRegistryPath,
		"run.sh": VerificationReasonUnknownModeChange, "tool.sh": VerificationReasonUnknownMode,
		"link": VerificationReasonUnknownSymlink,
	}
	if !reflect.DeepEqual(gotCodes, want) {
		for path, code := range want {
			if gotCodes[path] != code {
				t.Errorf("%q: got %q, want %q", path, gotCodes[path], code)
			}
		}
		for path, code := range gotCodes {
			if _, ok := want[path]; !ok {
				t.Errorf("unexpected reason %q for %q", code, path)
			}
		}
	}
	if applicability.Decision != VerificationUnknown || applicability.ContentActivity != VerificationContentUnknown {
		t.Errorf("decision = %q/%q", applicability.Decision, applicability.ContentActivity)
	}
	if !contractT5ReasonsSorted(applicability.Reasons) {
		t.Errorf("reasons not sorted by code then path: %v", applicability.Reasons)
	}
	if err := applicability.Validate(); err != nil {
		t.Errorf("classified applicability does not validate: %v", err)
	}
}

func contractT5ReasonsSorted(reasons []VerificationApplicabilityReason) bool {
	for index := 1; index < len(reasons); index++ {
		left, right := reasons[index-1], reasons[index]
		if left.Code > right.Code || left.Code == right.Code && left.Path >= right.Path {
			return false
		}
	}
	return true
}

const (
	contractT5RegistryDigest             = "sha256:0667c38764fbe6f5ea74931486aabfefa1956b23f476b09a5c17d03e5162772d"
	contractT5EmptyRegistryDigest        = "sha256:9ff1ebc7f9d4e2ab7d1094bd4c501bccaa8eb377ead42ab40279d846cb259e5c"
	contractT5ApplicabilityDigest        = "sha256:65b37b96703d286f36c2ec8c0950b7a29dd0347fbeb506b0433ecb8995f8fd80"
	contractT5UnknownApplicabilityDigest = "sha256:01d05f591f33f6269d1b3644eda1e1f595289379bc3a652d3ff82348e390d146"
	contractT5PlanDigest                 = "sha256:a07286838ef48c99725745068616b25538677230d3ba14d37171704298d12401"
	contractT5UnknownPlanDigest          = "sha256:57f2f4a61110192bc4e2bbedba7cac5a9fe6457b4b63d597dd22ec608ac4d931"
	contractT5CorrectedPlanDigest        = "sha256:e9e3cd8174600e010cdb80d79b8c896ba6fedbcb4f11debdbf4da3b85acbe74e"
	contractT5ClosureDigest              = "sha256:baceab9bf511e4ba66029832ddf4b9a68cac8ec558572f940dbf11dacf6392e6"
)

func TestContractT5ClassifierDecisions(t *testing.T) {
	contractT5Env(t)
	registry, err := NewVerificationPlanRegistry(contractT5SHA("e"), []string{}, contractT5Obligations())
	if err != nil {
		t.Fatal(err)
	}
	classify := func(repo string, evidence []string) (VerificationApplicability, error) {
		return (SnapshotBuilder{Repo: repo}).ClassifyVerificationApplicability(context.Background(), contractT5Snapshot(t, repo), registry, evidence)
	}
	passiveRepo := contractT5Repo(t, map[string]string{"README.md": "base\n", "main.go": "package main\n"}, map[string]string{"README.md": "plain prose\n"})
	passive, err := classify(passiveRepo, []string{contractT5SHA("1"), contractT5SHA("2")})
	if err != nil {
		t.Fatal(err)
	}
	contractT5Same(t, "passive JSON", contractT5JSON(t, passive), contractT5PassiveClassification)

	mixedRepo := contractT5Repo(t, map[string]string{"README.md": "base\n", "main.go": "package main\n"}, map[string]string{"README.md": "plain prose\n", "main.go": "package main\n\n// x\n"})
	mixed, err := classify(mixedRepo, []string{})
	if err != nil {
		t.Fatal(err)
	}
	contractT5Same(t, "mixed reasons", contractT5JSON(t, []any{mixed.Decision, mixed.ContentActivity, mixed.Reasons}),
		`["applicable","active",[{"code":"active_source","path":"main.go"},{"code":"mixed_content"},{"code":"passive_document","path":"README.md"}]]`)

	cleanRepo := contractT5Repo(t, map[string]string{"README.md": "base\n"}, nil)
	clean, err := classify(cleanRepo, []string{})
	if err != nil {
		t.Fatal(err)
	}
	contractT5Same(t, "clean reasons", contractT5JSON(t, []any{clean.Decision, clean.ContentActivity, clean.Reasons}),
		`["unknown","unknown",[{"code":"unknown_content"}]]`)

	_, err = classify(passiveRepo, nil)
	contractT5ErrText(t, "nil evidence", err, "verification evidence refs must be canonical lowercase SHA-256 identities")
	_, err = classify(passiveRepo, []string{contractT5SHA("2"), contractT5SHA("1")})
	contractT5ErrText(t, "unsorted evidence", err, "verification evidence refs must be canonical lowercase SHA-256 identities")
	_, err = (SnapshotBuilder{Repo: passiveRepo}).ClassifyVerificationApplicability(context.Background(), contractT5Snapshot(t, passiveRepo), VerificationPlanRegistry{}, []string{})
	contractT5ErrText(t, "registry first", err, "unsupported verification registry schema or policy binding")
	stale := contractT5Snapshot(t, passiveRepo)
	stale.PathsDigest = contractT5SHA("0")
	_, err = (SnapshotBuilder{Repo: passiveRepo}).ClassifyVerificationApplicability(context.Background(), stale, registry, []string{})
	if err == nil || !strings.HasPrefix(err.Error(), "validate verification subject: ") {
		t.Errorf("stale snapshot error = %v", err)
	}
}

func TestContractT5ClassifyStatWithoutContent(t *testing.T) {
	registryPaths := map[string]struct{}{"ops/run.txt": {}}
	cases := []struct {
		stat     DiffStat
		activity VerificationContentActivity
		code     VerificationApplicabilityReasonCode
	}{
		{DiffStat{Path: "a.go", ModeOnly: true, OldMode: "100644", NewMode: "100755"}, VerificationContentUnknown, VerificationReasonUnknownModeChange},
		{DiffStat{Path: "a.go", OldMode: "120000", NewMode: "100644"}, VerificationContentUnknown, VerificationReasonUnknownSymlink},
		{DiffStat{Path: "vendor/x", NewMode: "160000"}, VerificationContentUnknown, VerificationReasonUnknownSubmodule},
		{DiffStat{Path: "a.go", OldMode: "100644", NewMode: "100755"}, VerificationContentUnknown, VerificationReasonUnknownMode},
		{DiffStat{Path: "ops/run.txt", OldMode: "100644", NewMode: "100644"}, VerificationContentActive, VerificationReasonActiveRegistryPath},
		{DiffStat{Path: "ops/run.txt", OldMode: "100755", NewMode: "100755"}, VerificationContentUnknown, VerificationReasonUnknownMode},
		{DiffStat{Path: "gen/out.txt", Generated: true}, VerificationContentActive, VerificationReasonActiveOperational},
		{DiffStat{Path: "docs/rules.txt"}, VerificationContentActive, VerificationReasonActiveOperational},
		{DiffStat{Path: "docs/Release-Policies.MD"}, VerificationContentActive, VerificationReasonActiveOperational},
		{DiffStat{Path: ".claude/notes.txt"}, VerificationContentActive, VerificationReasonActiveOperational},
		{DiffStat{Path: "package.json"}, VerificationContentActive, VerificationReasonActiveConfig},
		{DiffStat{Path: "deploy/.env.local"}, VerificationContentActive, VerificationReasonActiveConfig},
		{DiffStat{Path: "x.mdx", Binary: true}, VerificationContentUnknown, VerificationReasonUnknownBinary},
		{DiffStat{Path: "x.md", Binary: true}, VerificationContentUnknown, VerificationReasonUnknownBinary},
		{DiffStat{Path: "x.svg", Binary: true}, VerificationContentUnknown, VerificationReasonUnknownBinary},
		{DiffStat{Path: "x.PNG", Binary: true}, VerificationContentPassive, VerificationReasonPassiveImage},
		{DiffStat{Path: "x.avif"}, VerificationContentPassive, VerificationReasonPassiveImage},
		{DiffStat{Path: "x.go", Binary: true}, VerificationContentUnknown, VerificationReasonUnknownBinary},
		{DiffStat{Path: "x.TSX"}, VerificationContentActive, VerificationReasonActiveSource},
		{DiffStat{Path: "x.proto"}, VerificationContentActive, VerificationReasonActiveSource},
		{DiffStat{Path: "x.txt"}, VerificationContentUnknown, VerificationReasonUnknownContent},
		{DiffStat{Path: "Makefile.bak"}, VerificationContentUnknown, VerificationReasonUnknownContent},
	}
	for _, tc := range cases {
		activity, reason, err := (SnapshotBuilder{}).classifyVerificationStat(context.Background(), Snapshot{}, tc.stat, registryPaths, "", nil)
		if err != nil {
			t.Errorf("%+v: %v", tc.stat, err)
			continue
		}
		if activity != tc.activity || reason != (VerificationApplicabilityReason{Code: tc.code, Path: tc.stat.Path}) {
			t.Errorf("%+v: got %q %+v, want %q %q", tc.stat, activity, reason, tc.activity, tc.code)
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
	mutation := &VerificationSubjectMutationError{Expected: contractT5Subject("b"), Observed: contractT5Subject("d")}
	contractT5ErrText(t, "mutation", mutation,
		"verification subject mutated during final verification: expected sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb, observed sha256:dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd")
	if !errors.Is(mutation, ErrVerificationSubjectMutated) {
		t.Error("mutation error does not unwrap to ErrVerificationSubjectMutated")
	}
	var nilMutation *VerificationSubjectMutationError
	if nilMutation.Error() != "verification subject mutated during final verification" {
		t.Errorf("nil mutation error = %q", nilMutation.Error())
	}
	cause := errors.New("context missing")
	contextErr := &CorrectedCandidateInspectionRepositoryContextError{cause: cause}
	if contextErr.Error() != "context missing" || !errors.Is(contextErr, cause) || errors.Unwrap(contextErr) != cause {
		t.Errorf("context error = %q", contextErr.Error())
	}
}

func TestContractT5ResnapshotVerificationSubject(t *testing.T) {
	var nilContext context.Context
	_, err := ResnapshotVerificationSubject(nilContext, t.TempDir(), Snapshot{})
	contractT5ErrText(t, "nil context", err, "verification resnapshot context is nil")
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ResnapshotVerificationSubject(canceled, t.TempDir(), Snapshot{}); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled = %v", err)
	}

	contractT5Env(t)
	repo := contractT5Repo(t, map[string]string{"a.txt": "one\n"}, map[string]string{"a.txt": "two\n"})
	expected := contractT5Snapshot(t, repo)
	live, err := ResnapshotVerificationSubject(context.Background(), repo, expected)
	if err != nil || !reflect.DeepEqual(live, expected) {
		t.Fatalf("unchanged resnapshot = %+v, %v", live, err)
	}
	contractT5Write(t, repo, "a.txt", "three\n", 0o644)
	live, err = ResnapshotVerificationSubject(context.Background(), repo, expected)
	var mutation *VerificationSubjectMutationError
	if !errors.As(err, &mutation) || !errors.Is(err, ErrVerificationSubjectMutated) {
		t.Fatalf("mutated resnapshot error = %v", err)
	}
	if mutation.Expected.SnapshotIdentity != expected.Identity || mutation.Observed.SnapshotIdentity != live.Identity || live.Identity == expected.Identity {
		t.Errorf("mutation identities = %s -> %s (live %s)", mutation.Expected.SnapshotIdentity, mutation.Observed.SnapshotIdentity, live.Identity)
	}
	head := contractT5Git(t, repo, "rev-parse", "HEAD")
	exact, err := (SnapshotBuilder{Repo: repo}).BuildStoredSnapshot(context.Background(), Target{Kind: TargetExactRevision, Revision: head})
	if err != nil {
		t.Fatalf("exact snapshot: %v", err)
	}
	_, err = ResnapshotVerificationSubject(context.Background(), repo, exact)
	contractT5ErrText(t, "exact revision", err, `unsupported mutable verification subject kind "commit-range"`)
	stale := expected
	stale.PathsDigest = contractT5SHA("0")
	_, err = ResnapshotVerificationSubject(context.Background(), repo, stale)
	if err == nil || !strings.HasPrefix(err.Error(), "validate expected verification snapshot: ") {
		t.Errorf("stale expected error = %v", err)
	}
}

const (
	contractT5PathsDigest           = "sha256:2da66b13de259216e025084ae584e69bedbeff1dfc29cf0b49680273eec3db31"
	contractT5DotPathDigest         = "sha256:810409fd259731a7d144644f69ba786ece1e4185073c48d0d5264743c9ab501b"
	contractT5TargetedHash          = "sha256:7cb914c97703c035a1260a70c8b2ef829d7592b82cf108132a82b25153270571"
	contractT5TargetedLegacyHash    = "sha256:29583a723c246a69703464e012464f3c311d4e651cd8bd888662fb5bd4805567"
	contractT5PlanRequestHash       = "sha256:bf46e36cfdcabb9c4762fd8eae84daf089a77a62fa771208638def6197862b75"
	contractT5PassiveClassification = `{"schema":"lsh.verification-applicability/v1","classifier_version":"lsh.verification-classifier/v1","subject":{"kind":"current-changes","base_tree":"b3ea7d06842a260c5865aacdd6bc37d62b69265d","candidate_tree":"3ebfcf0811ee1c7463e34f8cce29e4ac3daf9216","paths_digest":"sha256:8c523da8b93f98b556799359f0dfd9281120d5838e7620e8ffd8beee5368ce5c","snapshot_identity":"sha256:10f12d2e779914add6d2e1ef8853617d0fabac0660d4fb544a76109353932fbd"},"policy_hash":"sha256:eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee","registry_digest":"sha256:0f9d44f4867265f7771dbad9a4064f3d96b610d5256d95c2198b21e089c6b31e","decision":"not_applicable","content_activity":"passive","reasons":[{"code":"passive_document","path":"README.md"}],"evidence_refs":["sha256:1111111111111111111111111111111111111111111111111111111111111111","sha256:2222222222222222222222222222222222222222222222222222222222222222"],"digest":"sha256:82fb9a85230d4964e636ba1cd47e013e7d664fa41ef3e8c939d0a649975b616e"}`
)
