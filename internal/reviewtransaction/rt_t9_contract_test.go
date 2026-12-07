package reviewtransaction

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/pathquote"
)

// Characterization tests for unit T9 (docs/specs/go/reviewtransaction-t9.md):
// authority_disposition_execute.go, authority_disposition_plan.go,
// authority_repair.go, compact_reclaim.go, compact_reconcile.go.

func contractT9SHA(digit string) string { return "sha256:" + strings.Repeat(digit, 64) }

func contractT9Same(t *testing.T, label, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s:\n got: %s\nwant: %s", label, got, want)
	}
}

func contractT9Err(err error) string {
	if err == nil {
		return "<nil>"
	}
	return err.Error()
}

func contractT9JSON(t *testing.T, value any) string {
	t.Helper()
	payload, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(payload)
}

func contractT9Dir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// contractT9Repo creates an empty Git repository with an isolated
// configuration and returns its canonical root.
func contractT9Repo(t *testing.T) string {
	t.Helper()
	home := contractT9Dir(t)
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	root := contractT9Dir(t)
	if output, err := exec.Command("git", "init", "-q", root).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, output)
	}
	return root
}

func contractT9Binding(common string) string {
	sum := sha256.Sum256([]byte("lsh.review-repository-binding/v1\n" + common))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func contractT9Digest(domain string, payload string) string {
	sum := sha256.Sum256([]byte(domain + "\x00" + payload))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func TestContractT9Constants(t *testing.T) {
	got := []string{
		AuthorityDispositionPlanSchema, AuthorityDispositionProofSchema, AuthorityDispositionClosureManifestSchema,
		authorityDispositionAuthorizationSchema, AuthorityDispositionAuthorizationSchema,
		compactContentMismatchedRecoveryAuthorizationClass, compactHistoricalSnapshotIdentityClass, RejectedValidatorDispositionClass,
		AuthorityRepairAssessmentSchema, AuthorityRepairAssessmentSchemaID, AuthorityRepairAuthorizationSchema,
		string(AuthorityRepairUnsupported), string(AuthorityRepairAmbiguous), string(AuthorityRepairConflicting), string(AuthorityRepairTruncated),
		CompactReclaimRecordSchema, CompactReclaimPrepared, CompactReclaimCommitted,
		compactReclaimPhasePrepared, compactReclaimPhaseRenamed, compactReclaimPhaseCommitted,
		compactRecoveryEdgeUnchangedTarget, compactRecoveryEdgeMalformedAuthorization, compactCombinedRecoveryAnomalies,
	}
	want := []string{
		"lsh.review-authority-disposition-plan/v1", "lsh.review-authority-disposition-proof/v1", "lsh.review-authority-disposition-closure-manifest/v1",
		"lsh.review-disposition-authorization/v1", "lsh.review-disposition-authorization/v1",
		"content_mismatched_recovery_authorization", "retired_compact_snapshot_identity", "rejected_targeted_validator_terminal",
		"lsh.review-authority-repair-assessment/v1", "https://lsh.dev/contracts/review-integration/v1/schemas/authority-repair-assessment.schema.json", "lsh.review-repair-authorization/v1",
		"unsupported", "ambiguous", "conflicting", "truncated",
		"lsh.review-reclaim-record/v1", "prepared", "committed",
		"prepared", "renamed", "committed",
		"unchanged_target", "malformed_recovery_authorization", "unchanged_target,malformed_recovery_authorization",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("constants = %q", got)
	}
	limits := []int{authorityRepairMaxLineages, authorityRepairMaxEvents, authorityRepairMaxEventBytes, authorityRepairMaxTotalBytes,
		authorityRepairMaxOperations, authorityRepairMaxProofReads, authorityRepairMaxProofReadBytes}
	if !reflect.DeepEqual(limits, []int{256, 1024, 1 << 20, 8 << 20, 1024, 5120, 24 << 20}) {
		t.Errorf("limits = %v", limits)
	}
	if !reflect.DeepEqual(authorityRepairSupportedOperations, []string{"review/complete-fix", "review/validate-fix"}) {
		t.Errorf("operations = %q", authorityRepairSupportedOperations)
	}
	sentinels := map[error]string{
		errAuthorityDispositionPlanNotDerivable: "authority disposition plan refused: anomaly classification is not closed",
		errAuthorityDispositionShape:            "authority disposition execution refused: closure shape is not admissible",
		errAuthorityRepairTruncated:             "authority repair assessment limit exceeded",
		errAuthorityRepairConcurrent:            "authority repair assessment changed during proof",
	}
	for err, message := range sentinels {
		contractT9Same(t, "sentinel", err.Error(), message)
	}
}

func contractT9Plan() AuthorityDispositionPlan {
	return AuthorityDispositionPlan{
		Schema: AuthorityDispositionPlanSchema, RepositoryBinding: contractT9SHA("1"),
		AuthorityInventoryRevision: contractT9SHA("2"), AnomalyClass: compactContentMismatchedRecoveryAuthorizationClass,
		SeedSet: []string{"seed"}, Closure: []string{"child", "seed"},
		ExpectedRevisions: map[string]string{"seed": contractT9SHA("3"), "child": contractT9SHA("4")},
		Actor:             "maintainer", Reason: "repair",
	}
}

func TestContractT9Digests(t *testing.T) {
	digest, err := authorityDispositionDigest("domain/v1", map[string]string{"b": "2", "a": "1"})
	if err != nil {
		t.Fatal(err)
	}
	contractT9Same(t, "generic digest", digest, contractT9Digest("domain/v1", `{"a":"1","b":"2"}`))
	contractT9Same(t, "generic digest literal", digest, "sha256:24bc42e740aaa64b3eaf1322d4eac021abf91188760b6a204d897d33f2729edc")

	plan := contractT9Plan()
	planDigest, err := authorityDispositionPlanDigest(plan)
	if err != nil {
		t.Fatal(err)
	}
	preimage := `{"schema":"lsh.review-authority-disposition-plan/v1","repository_id":"` + contractT9SHA("1") +
		`","authority_inventory_revision":"` + contractT9SHA("2") + `","anomaly_class":"content_mismatched_recovery_authorization",` +
		`"ordered_seed_set":["seed"],"ordered_closure":["child","seed"],"expected_revisions":{"child":"` + contractT9SHA("4") + `","seed":"` + contractT9SHA("3") + `"}}`
	contractT9Same(t, "plan digest construction", planDigest, contractT9Digest("lsh.review-disposition-plan-digest/v1", preimage))
	contractT9Same(t, "plan digest literal", planDigest, "sha256:53586dcc10f22014908d4b6e57e5a08a117b78778bba26af9e3416a0eab57f91")

	varied := plan
	varied.Actor, varied.Reason, varied.Authorization, varied.PlanDigest = "other", "other", "x", contractT9SHA("f")
	if again, _ := authorityDispositionPlanDigest(varied); again != planDigest {
		t.Error("plan digest depends on actor, reason, authorization or plan_digest")
	}
	selected := plan
	selected.Selector = &AuthorityDispositionSelector{SuccessorLineageID: "seed", SuccessorExpectedRevision: contractT9SHA("3")}
	selectedDigest, _ := authorityDispositionPlanDigest(selected)
	selectedPreimage := strings.Replace(preimage, `,"ordered_seed_set"`,
		`,"selector":{"predecessor_lineage_id":"","predecessor_expected_revision":"","successor_lineage_id":"seed","successor_expected_revision":"`+contractT9SHA("3")+`"},"ordered_seed_set"`, 1)
	contractT9Same(t, "selected plan digest", selectedDigest, contractT9Digest("lsh.review-disposition-plan-digest/v1", selectedPreimage))
	contractT9Same(t, "selected plan digest literal", selectedDigest, "sha256:d6939a534c6664ced7568c009f5f76ed4040b6755e2d50bfc6be848fa6da49ac")
	nilSlices := plan
	nilSlices.SeedSet, nilSlices.Closure, nilSlices.ExpectedRevisions = nil, nil, nil
	nilDigest, _ := authorityDispositionPlanDigest(nilSlices)
	contractT9Same(t, "nil plan digest", nilDigest, contractT9Digest("lsh.review-disposition-plan-digest/v1",
		`{"schema":"lsh.review-authority-disposition-plan/v1","repository_id":"`+contractT9SHA("1")+`","authority_inventory_revision":"`+contractT9SHA("2")+
			`","anomaly_class":"content_mismatched_recovery_authorization","ordered_seed_set":null,"ordered_closure":null,"expected_revisions":null}`))

	inventory, err := authorityInventoryRevision(
		map[string]CompactRecord{"b": {Revision: contractT9SHA("5")}, "a": {Revision: contractT9SHA("6")}},
		map[string]historicalCompactForensicRecord{"c": {RawDigest: contractT9SHA("7")}, "a": {RawDigest: contractT9SHA("8")}},
	)
	if err != nil {
		t.Fatal(err)
	}
	contractT9Same(t, "inventory", inventory, contractT9Digest("lsh.review-authority-inventory-revision/v1",
		`{"a":"`+contractT9SHA("8")+`","b":"`+contractT9SHA("5")+`","c":"`+contractT9SHA("7")+`"}`))
	contractT9Same(t, "inventory literal", inventory, "sha256:1f43571be22487f00f7ca410ba510017df7e1822a6f328cca26de82cb9e0d46f")
	empty, _ := authorityInventoryRevision(nil, nil)
	contractT9Same(t, "empty inventory", empty, contractT9Digest("lsh.review-authority-inventory-revision/v1", `{}`))
	contractT9Same(t, "empty inventory literal", empty, "sha256:f9ffda21259e4da5378c0e4e009dd25fde4371af531b6a9cf097801ff8c2e92d")

	plan.PlanDigest = planDigest
	contractT9Same(t, "authorization binding", authorityDispositionAuthorizationBinding(plan),
		"lsh.review-disposition-authorization/v1\nschema=lsh.review-authority-disposition-plan/v1\nrepository="+contractT9SHA("1")+
			"\nclass=content_mismatched_recovery_authorization\nplan_digest="+planDigest+"\ninventory_revision="+contractT9SHA("2")+
			"\nactor=maintainer\nreason=repair")
	plan.Authorization = authorityDispositionAuthorizationBinding(plan)
	if err := validateAuthorityDispositionAuthorization(plan, contractT9SHA("2")); err != nil {
		t.Errorf("valid authorization = %v", err)
	}
	err = validateAuthorityDispositionAuthorization(plan, contractT9SHA("9"))
	contractT9Same(t, "drift", contractT9Err(err), fmt.Sprintf("review transaction changed concurrently: authority inventory revision drifted from %q to %q", contractT9SHA("2"), contractT9SHA("9")))
	if !errors.Is(err, ErrConcurrentUpdate) {
		t.Error("drift does not wrap ErrConcurrentUpdate")
	}
	forged := plan
	forged.Authorization += "\n"
	contractT9Same(t, "forged", contractT9Err(validateAuthorityDispositionAuthorization(forged, contractT9SHA("2"))),
		"authority disposition plan refused: authorization does not bind to plan_digest and authority_inventory_revision")
	forged = plan
	forged.Actor = "someone else"
	if validateAuthorityDispositionAuthorization(forged, contractT9SHA("2")) == nil {
		t.Error("authorization ignores the actor")
	}
}

func TestContractT9RecordFormats(t *testing.T) {
	plan := contractT9Plan()
	plan.PlanDigest = contractT9SHA("a")
	contractT9Same(t, "plan JSON", contractT9JSON(t, plan),
		`{"schema":"lsh.review-authority-disposition-plan/v1","repository_id":"`+contractT9SHA("1")+`","authority_inventory_revision":"`+contractT9SHA("2")+
			`","anomaly_class":"content_mismatched_recovery_authorization","ordered_seed_set":["seed"],"ordered_closure":["child","seed"],`+
			`"expected_revisions":{"child":"`+contractT9SHA("4")+`","seed":"`+contractT9SHA("3")+`"},"plan_digest":"`+contractT9SHA("a")+
			`","actor":"maintainer","reason":"repair","authorization":""}`)
	plan.Selector = &AuthorityDispositionSelector{"p", contractT9SHA("5"), "s", contractT9SHA("6")}
	if !strings.Contains(contractT9JSON(t, plan), `"anomaly_class":"content_mismatched_recovery_authorization","selector":{"predecessor_lineage_id":"p","predecessor_expected_revision":"`+contractT9SHA("5")+`","successor_lineage_id":"s","successor_expected_revision":"`+contractT9SHA("6")+`"},"ordered_seed_set"`) {
		t.Errorf("selector JSON = %s", contractT9JSON(t, plan))
	}
	proof := AuthorityDispositionProof{
		Schema: AuthorityDispositionProofSchema, PlanDigest: contractT9SHA("a"), AuthorityInventoryRevision: contractT9SHA("2"),
		AnomalyClass: RejectedValidatorDispositionClass, SeedSet: []string{"s"}, Closure: []string{"s"},
		ExpectedRevisions: map[string]string{"s": contractT9SHA("3")}, AuthorizationSHA256: contractT9SHA("b"),
	}
	contractT9Same(t, "proof JSON", contractT9JSON(t, proof),
		`{"schema":"lsh.review-authority-disposition-proof/v1","plan_digest":"`+contractT9SHA("a")+`","authority_inventory_revision":"`+contractT9SHA("2")+
			`","anomaly_class":"rejected_targeted_validator_terminal","ordered_seed_set":["s"],"ordered_closure":["s"],"expected_revisions":{"s":"`+contractT9SHA("3")+
			`"},"authorization_sha256":"`+contractT9SHA("b")+`"}`)

	dir := contractT9Dir(t)
	manifest := AuthorityDispositionClosureManifest{Schema: AuthorityDispositionClosureManifestSchema, PlanDigest: contractT9SHA("a"),
		AuthorityInventoryRevision: contractT9SHA("2"), AnomalyClass: "c", OrderedClosure: []string{"x", "s"}, Disposed: []string{"x", "s"}}
	if err := writeAuthorityDispositionClosureManifest(dir, manifest); err != nil {
		t.Fatal(err)
	}
	payload, _ := os.ReadFile(filepath.Join(dir, "closure-manifest.json"))
	contractT9Same(t, "manifest file", string(payload), "{\n  \"schema\": \"lsh.review-authority-disposition-closure-manifest/v1\",\n  \"plan_digest\": \""+contractT9SHA("a")+
		"\",\n  \"authority_inventory_revision\": \""+contractT9SHA("2")+"\",\n  \"anomaly_class\": \"c\",\n  \"ordered_closure\": [\n    \"x\",\n    \"s\"\n  ],\n  \"disposed\": [\n    \"x\",\n    \"s\"\n  ]\n}\n")
	if info, _ := os.Stat(filepath.Join(dir, "closure-manifest.json")); info.Mode().Perm() != 0o644 {
		t.Errorf("manifest mode = %o", info.Mode().Perm())
	}

	record := CompactReclaimRecord{
		Schema: CompactReclaimRecordSchema, Status: CompactReclaimCommitted, LineageID: "l", Reason: "r", Actor: "a",
		ReclaimedAt: time.Date(2026, 1, 2, 3, 4, 5, 6, time.UTC), SourcePath: "/s", QuarantinePath: dir, Residue: []string{},
	}
	if err := persistCompactReclaimRecord(record); err != nil {
		t.Fatal(err)
	}
	payload, _ = os.ReadFile(filepath.Join(dir, "reclaim-record.json"))
	contractT9Same(t, "reclaim record file", string(payload), "{\n  \"schema\": \"lsh.review-reclaim-record/v1\",\n  \"status\": \"committed\",\n  \"lineage_id\": \"l\",\n  \"reason\": \"r\",\n  \"actor\": \"a\",\n  \"reclaimed_at\": \"2026-01-02T03:04:05.000000006Z\",\n  \"source_path\": \"/s\",\n  \"quarantine_path\": \""+dir+"\",\n  \"residue\": []\n}\n")
	record.Residue = nil
	if !strings.HasSuffix(contractT9JSON(t, record), `,"residue":null}`) {
		t.Errorf("nil residue = %s", contractT9JSON(t, record))
	}

	// Legacy proofs are opaque JSON: decoded and re-encoded without
	// interpretation, compacted by the encoder.
	legacy := `{"schema":"lsh.review-reclaim-record/v1","status":"committed","lineage_id":"l","reason":"r","actor":"a","reclaimed_at":"2026-01-02T03:04:05Z","source_path":"/s","quarantine_path":"/q","residue":["x"],` +
		`"malformed_legacy_freeze":{ "a" : 1 },"legacy_alias_repair":[1, 2],"classified_authority_repair":"x","legacy_fix_scope_quarantine":null,"unknown_field":true}`
	var decoded CompactReclaimRecord
	if err := json.Unmarshal([]byte(legacy), &decoded); err != nil {
		t.Fatal(err)
	}
	contractT9Same(t, "legacy round trip", contractT9JSON(t, decoded),
		`{"schema":"lsh.review-reclaim-record/v1","status":"committed","lineage_id":"l","reason":"r","actor":"a","reclaimed_at":"2026-01-02T03:04:05Z","source_path":"/s","quarantine_path":"/q","residue":["x"],`+
			`"malformed_legacy_freeze":{"a":1},"legacy_alias_repair":[1,2],"classified_authority_repair":"x","legacy_fix_scope_quarantine":null}`)
	full := CompactReclaimRecord{
		InvalidRecoveryEdge:            &CompactInvalidRecoveryEdgeProof{"p", "pr", "sr", "e"},
		MalformedRecoveryAuthorization: &CompactMalformedRecoveryAuthorizationProof{"p", "pr", "sr", "h", "e"},
		AuthorityDisposition:           &proof,
	}
	encoded := contractT9JSON(t, full)
	for _, fragment := range []string{
		`"residue":null,"invalid_recovery_edge":{"predecessor_lineage_id":"p","predecessor_revision":"pr","successor_revision":"sr","validation_error":"e"},`,
		`"malformed_recovery_authorization":{"predecessor_lineage_id":"p","predecessor_revision":"pr","successor_revision":"sr","recorded_authorization_sha256":"h","validation_error":"e"},`,
		`,"authority_disposition":{"schema":"lsh.review-authority-disposition-proof/v1",`,
	} {
		if !strings.Contains(encoded, fragment) {
			t.Errorf("record JSON lacks %s:\n%s", fragment, encoded)
		}
	}
}

func TestContractT9ClosureAndAdmission(t *testing.T) {
	report := CompactRecoveryInspectionReport{Edges: []CompactRecoveryEdgeInspection{
		{PredecessorLineageID: "root", SuccessorLineageID: "b"},
		{PredecessorLineageID: "root", SuccessorLineageID: "a"},
		{PredecessorLineageID: "a", SuccessorLineageID: "c"},
		{PredecessorLineageID: "b", SuccessorLineageID: "c"},
		{PredecessorLineageID: "c", SuccessorLineageID: "root"},
		{PredecessorLineageID: "x", SuccessorLineageID: "y"},
	}}
	closures := map[string][]string{
		"root":  {"c", "a", "b", "root"},
		"a":     {"b", "root", "c", "a"},
		"y":     {"y"},
		"ghost": {"ghost"},
	}
	for seed, want := range closures {
		if got := authorityDispositionClosure(report, seed); !reflect.DeepEqual(got, want) {
			t.Errorf("closure(%s) = %q, want %q", seed, got, want)
		}
	}
	shapes := []struct {
		seeds   []string
		closure []string
		ok      bool
	}{
		{[]string{"s"}, []string{"s"}, true},
		{[]string{"s"}, []string{"a", "b", "s"}, true},
		{[]string{"s"}, []string{"s", "a"}, false},
		{[]string{"s"}, nil, false},
		{nil, []string{"s"}, false},
		{[]string{"s", "t"}, []string{"t", "s"}, false},
	}
	for _, tc := range shapes {
		err := admitClosureDisposition(AuthorityDispositionPlan{SeedSet: tc.seeds, Closure: tc.closure})
		if (err == nil) != tc.ok || (err != nil && !errors.Is(err, errAuthorityDispositionShape)) {
			t.Errorf("admit(%q, %q) = %v", tc.seeds, tc.closure, err)
		}
		if exported := AdmitAuthorityDispositionClosure(AuthorityDispositionPlan{SeedSet: tc.seeds, Closure: tc.closure}); contractT9Err(exported) != contractT9Err(err) {
			t.Error("exported admission differs")
		}
	}
	contractT9Same(t, "shape message", contractT9Err(admitClosureDisposition(AuthorityDispositionPlan{SeedSet: []string{"s"}, Closure: []string{"s", "a"}})),
		"authority disposition execution refused: closure shape is not admissible: closure has 2 member(s) and does not end with the sole seed; an unclassifiable or malformed multi-lineage shape (#1656) needs a maintainer's diagnosis, with no delivery-date commitment")
}

func TestContractT9Selectors(t *testing.T) {
	historical := []struct {
		selector AuthorityDispositionSelector
		want     bool
	}{
		{AuthorityDispositionSelector{SuccessorLineageID: "s"}, true},
		{AuthorityDispositionSelector{SuccessorLineageID: "s", SuccessorExpectedRevision: "r"}, true},
		{AuthorityDispositionSelector{PredecessorLineageID: "p", SuccessorLineageID: "s"}, false},
		{AuthorityDispositionSelector{PredecessorExpectedRevision: "r", SuccessorLineageID: "s"}, false},
		{AuthorityDispositionSelector{SuccessorExpectedRevision: "r"}, false},
	}
	for _, tc := range historical {
		if isHistoricalDispositionSelector(tc.selector) != tc.want {
			t.Errorf("isHistorical(%+v)", tc.selector)
		}
	}
	report := CompactRecoveryInspectionReport{historical: map[string]historicalCompactForensicRecord{
		"zeta": {RawDigest: contractT9SHA("1")}, "alpha": {RawDigest: contractT9SHA("2")},
	}}
	contractT9Same(t, "historical selectors", contractT9JSON(t, historicalDispositionSelectors(report)),
		`[{"predecessor_lineage_id":"","predecessor_expected_revision":"","successor_lineage_id":"alpha","successor_expected_revision":"`+contractT9SHA("2")+
			`"},{"predecessor_lineage_id":"","predecessor_expected_revision":"","successor_lineage_id":"zeta","successor_expected_revision":"`+contractT9SHA("1")+`"}]`)
	contractT9Same(t, "no historical selectors", contractT9JSON(t, historicalDispositionSelectors(CompactRecoveryInspectionReport{})), `[]`)
	edges, err := authorityDispositionSelectors(CompactRecoveryInspectionReport{Edges: []CompactRecoveryEdgeInspection{
		{PredecessorLineageID: "p", SuccessorLineageID: "s", Valid: true},
		{PredecessorLineageID: "p", SuccessorLineageID: "missing"},
	}}, map[string]CompactRecord{"p": {}, "s": {}})
	if err != nil || edges == nil || len(edges) != 0 {
		t.Errorf("edge selectors = %#v, %v", edges, err)
	}
	classification := classifyCompactRecoveryEdgeAnomalies(CompactRecord{}, CompactRecord{})
	if classification.Valid || classification.Anomalies != nil || classification.DispositionClass != "" || classification.RecordedAuthorizationSHA256 != "" ||
		contractT9Err(classification.ValidationError) != "recovery successor does not name its predecessor" ||
		contractT9Err(classification.NonReconcilableError) != "recovery edge fails outside the unchanged-target class and the pre-contract authorization class: recovery successor does not name its predecessor" {
		t.Errorf("classification = %+v", classification)
	}

	eligible := []struct {
		label  string
		report CompactRecoveryInspectionReport
		want   bool
	}{
		{"single outdated", CompactRecoveryInspectionReport{historical: map[string]historicalCompactForensicRecord{"h": {}},
			EntryDiagnostics: []CompactRecoveryEntryDiagnostic{{"h", compactInspectionEntryOutdated}}}, true},
		{"malformed", CompactRecoveryInspectionReport{historical: map[string]historicalCompactForensicRecord{"h": {}},
			EntryDiagnostics: []CompactRecoveryEntryDiagnostic{{"h", "malformed_compact_state"}}}, false},
		{"other lineage", CompactRecoveryInspectionReport{historical: map[string]historicalCompactForensicRecord{"h": {}},
			EntryDiagnostics: []CompactRecoveryEntryDiagnostic{{"g", compactInspectionEntryOutdated}}}, false},
		{"sibling diagnostic", CompactRecoveryInspectionReport{historical: map[string]historicalCompactForensicRecord{"h": {}},
			EntryDiagnostics: []CompactRecoveryEntryDiagnostic{{"h", compactInspectionEntryOutdated}, {"g", "missing_compact_state"}}}, false},
		{"edge referenced", CompactRecoveryInspectionReport{historical: map[string]historicalCompactForensicRecord{"h": {}},
			EntryDiagnostics: []CompactRecoveryEntryDiagnostic{{"h", compactInspectionEntryOutdated}},
			Edges:            []CompactRecoveryEdgeInspection{{PredecessorLineageID: "h", SuccessorLineageID: "s"}}}, false},
	}
	for _, tc := range eligible {
		if _, _, ok := historicalAuthorityDispositionPlanRecord(tc.report); ok != tc.want {
			t.Errorf("historical eligibility %s = %v", tc.label, ok)
		}
	}
}

func contractT9HistoricalReport() CompactRecoveryInspectionReport {
	return CompactRecoveryInspectionReport{
		Complete: false, Edges: []CompactRecoveryEdgeInspection{}, historical: map[string]historicalCompactForensicRecord{"old": {RawDigest: contractT9SHA("7")}},
		EntryDiagnostics: []CompactRecoveryEntryDiagnostic{{"old", compactInspectionEntryOutdated}},
	}
}

func TestContractT9DerivePlan(t *testing.T) {
	binding := contractT9SHA("1")
	records := map[string]CompactRecord{"live": {Revision: contractT9SHA("5")}}
	report := contractT9HistoricalReport()

	plan, err := deriveAuthorityDispositionPlan(report, records, binding, " actor ", "\treason\n")
	if err != nil {
		t.Fatal(err)
	}
	inventory, _ := authorityInventoryRevision(records, report.historical)
	want := AuthorityDispositionPlan{Schema: AuthorityDispositionPlanSchema, RepositoryBinding: binding, AuthorityInventoryRevision: inventory,
		AnomalyClass: "retired_compact_snapshot_identity", SeedSet: []string{"old"}, Closure: []string{"old"},
		ExpectedRevisions: map[string]string{"old": contractT9SHA("7")}, Actor: "actor", Reason: "reason"}
	want.PlanDigest, _ = authorityDispositionPlanDigest(want)
	if !reflect.DeepEqual(plan, want) {
		t.Errorf("selectorless historical plan = %+v", plan)
	}
	contractT9Same(t, "historical plan digest literal", plan.PlanDigest, "sha256:388f67bfa4849785a351e392885c4b8aa02b651a29d53fcf3fe25bbbd63a823e")
	contractT9Same(t, "historical inventory literal", plan.AuthorityInventoryRevision, "sha256:354bc4cb54f570456dd1547f1e779ae0eab555c9f05d7d06ba72ce2da25dba4a")

	selector := AuthorityDispositionSelector{SuccessorLineageID: "old", SuccessorExpectedRevision: contractT9SHA("7")}
	selected, err := deriveAuthorityDispositionPlan(report, records, binding, "", "", selector)
	if err != nil || selected.Selector == nil || *selected.Selector != selector || selected.AnomalyClass != "retired_compact_snapshot_identity" ||
		selected.PlanDigest == plan.PlanDigest || selected.Actor != "" {
		t.Errorf("selected historical plan = %+v, %v", selected, err)
	}
	contractT9Same(t, "selected historical digest literal", selected.PlanDigest, "sha256:163e431fadce44bc4cb52bedd53152bc4f02c4cad9c79173cb25a7d059914b5b")

	notDerivable := "authority disposition plan refused: anomaly classification is not closed: "
	refusals := []struct {
		label string
		err   error
		want  string
	}{
		{"two selectors", func() error {
			_, err := deriveAuthorityDispositionPlan(report, records, binding, "", "", selector, selector)
			return err
		}(), notDerivable + "multiple exact content-mismatch selectors supplied"},
		{"no anomaly", func() error {
			_, err := deriveAuthorityDispositionPlan(CompactRecoveryInspectionReport{}, records, binding, "", "")
			return err
		}(), notDerivable + "found 0 closed content-mismatch edge(s), want exactly 1 or an exact selector"},
		{"stale historical", func() error {
			_, err := deriveAuthorityDispositionPlan(report, records, binding, "", "", AuthorityDispositionSelector{SuccessorLineageID: "old", SuccessorExpectedRevision: contractT9SHA("8")})
			return err
		}(), `review transaction changed concurrently: exact historical selector no longer matches the inspected entry "old"`},
		{"diagnosed entry", func() error {
			damaged := CompactRecoveryInspectionReport{EntryDiagnostics: []CompactRecoveryEntryDiagnostic{{"gone", "malformed_compact_state"}}}
			_, err := deriveAuthorityDispositionPlan(damaged, records, binding, "", "", AuthorityDispositionSelector{SuccessorLineageID: "gone"})
			return err
		}(), notDerivable + `exact historical selector names malformed_compact_state entry "gone"; only an outdated historical entry admits this plan`},
		{"absent entry", func() error {
			_, err := deriveAuthorityDispositionPlan(report, records, binding, "", "", AuthorityDispositionSelector{SuccessorLineageID: "ghost"})
			return err
		}(), notDerivable + `exact historical selector names lineage "ghost", which carries no authority entry in this store`},
		{"loadable entry (direct call)", func() error {
			_, err := historicalDispositionPlanForSelector(report, records, binding, "", "", AuthorityDispositionSelector{SuccessorLineageID: "live"})
			return err
		}(), notDerivable + `exact historical selector names loadable operational authority "live"; this plan is scoped to outdated historical entries`},
		{"referenced historical", func() error {
			referenced := contractT9HistoricalReport()
			referenced.Edges = []CompactRecoveryEdgeInspection{{PredecessorLineageID: "old", SuccessorLineageID: "live", Valid: true}}
			_, err := deriveAuthorityDispositionPlan(referenced, records, binding, "", "", selector)
			return err
		}(), notDerivable + `exact historical selector names entry "old", which retained recovery edge old -> live still references; resolve that edge before any per-entry disposition`},
		{"edge selector not in graph", func() error {
			_, err := deriveAuthorityDispositionPlan(report, records, binding, "", "", AuthorityDispositionSelector{PredecessorLineageID: "p", SuccessorLineageID: "s"})
			return err
		}(), `review transaction changed concurrently: exact content-mismatch selector no longer matches the inspected graph`},
		{"rejected validator incomplete", func() error {
			_, err := deriveAuthorityDispositionPlan(report, records, binding, "", "", AuthorityDispositionSelector{SuccessorLineageID: "live", SuccessorExpectedRevision: contractT9SHA("5")})
			return err
		}(), notDerivable + `rejected-validator disposition of "live" requires complete canonical authority`},
		{"rejected validator stale", func() error {
			_, err := deriveAuthorityDispositionPlan(CompactRecoveryInspectionReport{Complete: true}, records, binding, "", "", AuthorityDispositionSelector{SuccessorLineageID: "live"})
			return err
		}(), `review transaction changed concurrently: exact rejected-validator selector no longer matches "live"`},
		{"rejected validator not terminal", func() error {
			_, err := deriveAuthorityDispositionPlan(CompactRecoveryInspectionReport{Complete: true}, records, binding, "", "", AuthorityDispositionSelector{SuccessorLineageID: "live", SuccessorExpectedRevision: contractT9SHA("5")})
			return err
		}(), notDerivable + `selected authority "live" is not an isolated consumed rejected-validator terminal`},
	}
	for _, tc := range refusals {
		contractT9Same(t, tc.label, contractT9Err(tc.err), tc.want)
	}
}

func TestContractT9RepositoryRoot(t *testing.T) {
	repo := contractT9Repo(t)
	common := filepath.Join(repo, ".git")
	base, binding, err := authorityRepairRoot(repo)
	if err != nil || base != filepath.Join(common, "lsh", "review-transactions") || binding != contractT9Binding(common) {
		t.Errorf("root = %q %q %v", base, binding, err)
	}
	contractT9Same(t, "binding literal", contractT9Binding("/repo/.git"), "sha256:7da41b8aebc53050504e9acba2297f75e5aecf98f6474ebe97e9a8ccea8ce2b1")

	gitDir := filepath.Join(common, "worktrees", "w")
	if err := os.MkdirAll(gitDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gitDir, "commondir"), []byte("../..\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	worktree := contractT9Dir(t)
	write := func(payload string) {
		if err := os.WriteFile(filepath.Join(worktree, ".git"), []byte(payload), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("gitdir: " + gitDir + "\n")
	if wtBase, wtBinding, err := authorityRepairRoot(worktree); err != nil || wtBase != base || wtBinding != binding {
		t.Errorf("worktree root = %q %q %v", wtBase, wtBinding, err)
	}
	relative, _ := filepath.Rel(worktree, gitDir)
	write("gitdir: " + relative)
	if wtBase, _, err := authorityRepairRoot(worktree); err != nil || wtBase != base {
		t.Errorf("relative gitdir = %q %v", wtBase, err)
	}
	invalid := []struct {
		payload string
		want    string
	}{
		{"gitdir: " + gitDir + "\r\n", "repository worktree metadata is invalid"},
		{"gitdir:" + gitDir, "repository worktree metadata is invalid"},
		{"gitdir: " + gitDir + "\nextra\n", "repository worktree metadata is invalid"},
		{"gitdir: " + gitDir + strings.Repeat("/", 4100), "repository worktree metadata is invalid"},
	}
	for _, tc := range invalid {
		write(tc.payload)
		_, _, err := authorityRepairRoot(worktree)
		contractT9Same(t, "worktree "+tc.payload[:10], contractT9Err(err), tc.want)
	}
	write("gitdir: " + gitDir)
	for payload, want := range map[string]string{
		"\n":        "repository common-directory metadata is invalid",
		"../..\r\n": "repository common-directory metadata is invalid",
		"a\nb\n":    "repository common-directory metadata is invalid",
	} {
		if err := os.WriteFile(filepath.Join(gitDir, "commondir"), []byte(payload), 0o644); err != nil {
			t.Fatal(err)
		}
		_, _, err := authorityRepairRoot(worktree)
		contractT9Same(t, "commondir", contractT9Err(err), want)
	}
	file := filepath.Join(worktree, "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gitDir, "commondir"), []byte(file), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _, err = authorityRepairRoot(worktree)
	contractT9Same(t, "common not a directory", contractT9Err(err), "repository common directory is invalid")
	if _, _, err := authorityRepairRoot(contractT9Dir(t)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("no .git = %v", err)
	}
}

func TestContractT9AssessmentValidation(t *testing.T) {
	unsupported := UnsupportedAuthorityRepairAssessment()
	contractT9Same(t, "unsupported JSON", contractT9JSON(t, unsupported),
		`{"schema":"lsh.review-authority-repair-assessment/v1","status":"unsupported","counts":{"lineages":0,"compact_lineages":0,"legacy_lineages":0,"events":0,"bytes":0,"eligible_candidates":0,"unsupported_lineages":0,"conflicts":0},"supported_operations":["review/complete-fix","review/validate-fix"],"authorization_schema":"lsh.review-repair-authorization/v1"}`)
	unsupported.SupportedOperations[0] = "mutated"
	if UnsupportedAuthorityRepairAssessment().SupportedOperations[0] != "review/complete-fix" {
		t.Error("supported operations alias the package list")
	}
	mutate := func(change func(*AuthorityRepairAssessment)) string {
		assessment := UnsupportedAuthorityRepairAssessment()
		change(&assessment)
		return contractT9Err(assessment.Validate())
	}
	cases := []struct {
		got, want string
	}{
		{mutate(func(a *AuthorityRepairAssessment) {}), "<nil>"},
		{mutate(func(a *AuthorityRepairAssessment) { a.Schema = "x" }), "authority repair assessment identity is invalid"},
		{mutate(func(a *AuthorityRepairAssessment) { a.AuthorizationSchema = "x" }), "authority repair assessment identity is invalid"},
		{mutate(func(a *AuthorityRepairAssessment) { a.SupportedOperations = nil }), "authority repair assessment identity is invalid"},
		{mutate(func(a *AuthorityRepairAssessment) { a.Counts.Bytes = -1 }), "authority repair assessment count is invalid"},
		{mutate(func(a *AuthorityRepairAssessment) { a.Counts.Lineages, a.Counts.CompactLineages = 257, 257 }), "authority repair assessment count exceeds its bound"},
		{mutate(func(a *AuthorityRepairAssessment) { a.Counts.Events = 1025 }), "authority repair assessment count exceeds its bound"},
		{mutate(func(a *AuthorityRepairAssessment) { a.Counts.Bytes = 8<<20 + 1 }), "authority repair assessment count exceeds its bound"},
		{mutate(func(a *AuthorityRepairAssessment) { a.Counts.UnsupportedLineages = 1025 }), "authority repair assessment count exceeds its bound"},
		{mutate(func(a *AuthorityRepairAssessment) { a.Counts.Conflicts = 1025 }), "authority repair assessment count exceeds its bound"},
		{mutate(func(a *AuthorityRepairAssessment) { a.Counts.Lineages = 1 }), "authority repair assessment count exceeds its bound"},
		{mutate(func(a *AuthorityRepairAssessment) { a.Counts.EligibleCandidates = 1 }), "authority repair assessment count exceeds its bound"},
		{mutate(func(a *AuthorityRepairAssessment) {
			a.Counts.Lineages, a.Counts.LegacyLineages, a.Counts.EligibleCandidates = 2, 2, 2
		}), "<nil>"},
		{mutate(func(a *AuthorityRepairAssessment) { a.Status = "eligible" }), "authority repair assessment status is invalid"},
		{mutate(func(a *AuthorityRepairAssessment) { a.Status = AuthorityRepairAmbiguous }), "<nil>"},
		{mutate(func(a *AuthorityRepairAssessment) { a.Status = AuthorityRepairConflicting }), "<nil>"},
		{mutate(func(a *AuthorityRepairAssessment) { a.Class = "x" }), "stopped authority repair assessment contains an executable candidate"},
		{mutate(func(a *AuthorityRepairAssessment) { a.RepositoryBinding = "x" }), "stopped authority repair assessment contains an executable candidate"},
		{mutate(func(a *AuthorityRepairAssessment) { a.Candidate = &AuthorityRepairCandidate{} }), "stopped authority repair assessment contains an executable candidate"},
		{mutate(func(a *AuthorityRepairAssessment) { a.Status = AuthorityRepairTruncated }), "truncated authority repair assessment is missing its scan bound"},
		{mutate(func(a *AuthorityRepairAssessment) {
			a.Status, a.Truncated, a.TruncationCap, a.TruncationScanned = AuthorityRepairTruncated, true, 256, 0
		}), "truncated authority repair assessment is missing its scan bound"},
		{mutate(func(a *AuthorityRepairAssessment) {
			a.Status, a.Truncated, a.TruncationCap, a.TruncationScanned = AuthorityRepairTruncated, true, 256, 1
		}), "<nil>"},
		{mutate(func(a *AuthorityRepairAssessment) { a.TruncationScanned = 1 }), "authority repair assessment truncation fields require a truncated status"},
		{mutate(func(a *AuthorityRepairAssessment) { a.Truncated = true }), "authority repair assessment truncation fields require a truncated status"},
	}
	for index, tc := range cases {
		contractT9Same(t, fmt.Sprintf("validate %d", index), tc.got, tc.want)
	}
	truncated := UnsupportedAuthorityRepairAssessment()
	truncated.Status, truncated.Truncated, truncated.TruncationCap, truncated.TruncationScanned = AuthorityRepairTruncated, true, 256, 257
	if !strings.HasSuffix(contractT9JSON(t, truncated), `"authorization_schema":"lsh.review-repair-authorization/v1","truncated":true,"truncation_cap":256,"truncation_scanned":257}`) {
		t.Errorf("truncated JSON = %s", contractT9JSON(t, truncated))
	}
	candidate := AuthorityRepairCandidate{LineageID: "l", Revision: "r", ChainIdentity: "c", EventCount: 1, AliasEventCount: 2, Operations: []string{"o"}}
	contractT9Same(t, "candidate JSON", contractT9JSON(t, candidate),
		`{"lineage_id":"l","revision":"r","chain_identity":"c","event_count":1,"alias_event_count":2,"operations":["o"]}`)
}

func TestContractT9AssessmentScan(t *testing.T) {
	repo := contractT9Repo(t)
	ctx := context.Background()
	assessment, err := AssessAuthorityRepair(ctx, repo)
	if err != nil || !reflect.DeepEqual(assessment, UnsupportedAuthorityRepairAssessment()) {
		t.Errorf("fresh repository = %+v, %v", assessment, err)
	}
	if _, err := os.Stat(filepath.Join(repo, ".git", "lsh")); !os.IsNotExist(err) {
		t.Error("assessment created state")
	}
	base := filepath.Join(repo, ".git", "lsh", "review-transactions")
	v2 := filepath.Join(base, "v2")
	mustMkdir := func(path string) {
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite := func(path, payload string) {
		mustMkdir(filepath.Dir(path))
		if err := os.WriteFile(path, []byte(payload), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustMkdir(base)
	if assessment, err := AssessAuthorityRepairAtRepositoryRoot(ctx, repo); err != nil || !reflect.DeepEqual(assessment, UnsupportedAuthorityRepairAssessment()) {
		t.Errorf("empty base = %+v, %v", assessment, err)
	}
	mustWrite(filepath.Join(v2, "LOCK"), "")
	mustMkdir(filepath.Join(v2, "Bad_Name"))
	mustWrite(filepath.Join(v2, "stray-file"), "x")
	mustMkdir(filepath.Join(v2, "empty-lineage"))
	mustWrite(filepath.Join(v2, "residue-lineage", ".atomic-1"), "x")
	mustWrite(filepath.Join(v2, "broken-lineage", "review-state.json"), "garbage!")
	assessment, err = AssessAuthorityRepairAtRepositoryRoot(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	contractT9Same(t, "scan counts", contractT9JSON(t, assessment.Counts),
		`{"lineages":3,"compact_lineages":3,"legacy_lineages":0,"events":0,"bytes":8,"eligible_candidates":0,"unsupported_lineages":5,"conflicts":0}`)
	if assessment.Status != AuthorityRepairUnsupported {
		t.Errorf("status = %q", assessment.Status)
	}
	mustWrite(filepath.Join(base, "batch-reconcile-journal.json"), "{}")
	lockPath := filepath.Join(repo, ".git", "lsh", "REVIEW-MAINTENANCE.lock")
	mustWrite(lockPath, "")
	holder, err := os.OpenFile(lockPath, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Close()
	if locked, err := tryLockFile(holder); !locked || err != nil {
		t.Fatalf("hold maintenance lock = %v, %v", locked, err)
	}
	assessment, err = AssessAuthorityRepairAtRepositoryRoot(ctx, repo)
	if err != nil || assessment.Status != AuthorityRepairConflicting || assessment.Counts.Conflicts != 2 {
		t.Errorf("conflicts = %+v, %v", assessment, err)
	}
	if owned, err := assessAuthorityRepairAtRepositoryRoot(ctx, repo, true); err != nil || owned.Counts.Conflicts != 1 {
		t.Errorf("maintenance-owned scan = %+v, %v", owned.Counts, err)
	}
	_ = unlockFile(holder)

	for index := 0; index < 256; index++ {
		mustMkdir(filepath.Join(v2, fmt.Sprintf("bulk-%03d", index)))
	}
	assessment, err = AssessAuthorityRepairAtRepositoryRoot(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	contractT9Same(t, "truncated", contractT9JSON(t, assessment),
		`{"schema":"lsh.review-authority-repair-assessment/v1","status":"truncated","counts":{"lineages":0,"compact_lineages":0,"legacy_lineages":0,"events":0,"bytes":0,"eligible_candidates":0,"unsupported_lineages":0,"conflicts":1},"supported_operations":["review/complete-fix","review/validate-fix"],"authorization_schema":"lsh.review-repair-authorization/v1","truncated":true,"truncation_cap":256,"truncation_scanned":257}`)
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := AssessAuthorityRepairAtRepositoryRoot(cancelled, repo); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled = %v", err)
	}
}

func TestContractT9QuarantineRoot(t *testing.T) {
	common := contractT9Dir(t)
	base := filepath.Join(common, "lsh", "review-transactions")
	quarantine := filepath.Join(base, "quarantine")
	if err := ensureCanonicalReviewQuarantineRoot(base, quarantine); err != nil {
		t.Errorf("absent components = %v", err)
	}
	contractT9Same(t, "wrong base", contractT9Err(ensureCanonicalReviewQuarantineRoot(filepath.Join(common, "x", "y"), filepath.Join(common, "x", "y", "quarantine"))),
		"review quarantine refused noncanonical authority root")
	contractT9Same(t, "wrong quarantine", contractT9Err(ensureCanonicalReviewQuarantineRoot(base, filepath.Join(base, "q"))),
		"review quarantine refused noncanonical authority root")
	if err := os.MkdirAll(filepath.Join(common, "elsewhere"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(common, "elsewhere"), filepath.Join(common, "lsh")); err != nil {
		t.Fatal(err)
	}
	contractT9Same(t, "symlinked component", contractT9Err(ensureCanonicalReviewQuarantineRoot(base, quarantine)),
		`review quarantine refused unsafe authority root component "lsh"`)
	if err := os.Remove(filepath.Join(common, "lsh")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(base, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(quarantine, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	contractT9Same(t, "file component", contractT9Err(ensureCanonicalReviewQuarantineRoot(base, quarantine)),
		`review quarantine refused unsafe authority root component "quarantine"`)
	linked := filepath.Join(contractT9Dir(t), "common")
	if err := os.Symlink(common, linked); err != nil {
		t.Fatal(err)
	}
	linkedBase := filepath.Join(linked, "lsh", "review-transactions")
	contractT9Same(t, "noncanonical component", contractT9Err(ensureCanonicalReviewQuarantineRoot(linkedBase, filepath.Join(linkedBase, "quarantine"))),
		`review quarantine refused noncanonical authority root component "lsh"`)

	dir := contractT9Dir(t)
	if exists, err := canonicalPreparedQuarantineDirectory(filepath.Join(dir, "missing")); exists || err != nil {
		t.Errorf("missing = %v, %v", exists, err)
	}
	if exists, err := canonicalPreparedQuarantineDirectory(dir); !exists || err != nil {
		t.Errorf("directory = %v, %v", exists, err)
	}
	if err := os.Symlink(dir, filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	unsafe := "authority disposition execution refused unsafe source or residue directory; run `lsh review inspect-authority` and escalate the report"
	for _, path := range []string{filepath.Join(dir, "link"), dir + "/./", filepath.Join(linked, "lsh")} {
		_, err := canonicalPreparedQuarantineDirectory(path)
		contractT9Same(t, "unsafe prepared "+path, contractT9Err(err), unsafe)
	}
}

func contractT9WriteRecord(t *testing.T, quarantineRoot, name string, record CompactReclaimRecord) string {
	t.Helper()
	dir := filepath.Join(quarantineRoot, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	record.QuarantinePath = dir
	if err := persistCompactReclaimRecord(record); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestContractT9DispositionDiscovery(t *testing.T) {
	common := contractT9Dir(t)
	base := filepath.Join(common, "lsh", "review-transactions")
	quarantine := filepath.Join(base, "quarantine")
	ctx := context.Background()
	if record, found, err := discoverAuthorityDispositionRecord(ctx, base, "seed", contractT9SHA("a")); found || err != nil || record.Schema != "" {
		t.Errorf("no quarantine = %+v %v %v", record, found, err)
	}
	proof := &AuthorityDispositionProof{Schema: AuthorityDispositionProofSchema, PlanDigest: contractT9SHA("a"), Closure: []string{"seed"}}
	committed := CompactReclaimRecord{Schema: CompactReclaimRecordSchema, Status: CompactReclaimCommitted, LineageID: "seed", AuthorityDisposition: proof}
	contractT9WriteRecord(t, quarantine, "seed-other", CompactReclaimRecord{LineageID: "seed", AuthorityDisposition: &AuthorityDispositionProof{PlanDigest: contractT9SHA("b")}})
	contractT9WriteRecord(t, quarantine, "seed-extra-1", CompactReclaimRecord{LineageID: "seed-extra", AuthorityDisposition: proof})
	contractT9WriteRecord(t, quarantine, "seed-plain", CompactReclaimRecord{LineageID: "seed"})
	first := contractT9WriteRecord(t, quarantine, "seed-1", committed)
	record, found, err := discoverAuthorityDispositionRecord(ctx, base, "seed", contractT9SHA("a"))
	if !found || err != nil || record.QuarantinePath != first || record.Status != CompactReclaimCommitted {
		t.Errorf("committed = %+v %v %v", record, found, err)
	}
	contractT9WriteRecord(t, quarantine, "seed-2", committed)
	_, _, err = discoverAuthorityDispositionRecord(ctx, base, "seed", contractT9SHA("a"))
	contractT9Same(t, "duplicate", contractT9Err(err), "authority disposition execution refused: duplicate quarantine records for the same plan digest; run `lsh review inspect-authority` and escalate the report")
	if err := os.WriteFile(filepath.Join(quarantine, "seed-2", "reclaim-record.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _, err = discoverAuthorityDispositionRecord(ctx, base, "seed", contractT9SHA("a"))
	contractT9Same(t, "undecodable", contractT9Err(err), "decode authority disposition quarantine record: unexpected end of JSON input")
	if err := os.RemoveAll(filepath.Join(quarantine, "seed-2")); err != nil {
		t.Fatal(err)
	}

	// A prepared record resumes: the source moves into residue/ and the
	// record is rewritten as committed.
	source := filepath.Join(base, "v2", "member")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "payload"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	prepared := CompactReclaimRecord{Schema: CompactReclaimRecordSchema, Status: CompactReclaimPrepared, LineageID: "member", SourcePath: source,
		AuthorityDisposition: &AuthorityDispositionProof{PlanDigest: contractT9SHA("c")}}
	preparedDir := contractT9WriteRecord(t, quarantine, "member-1", prepared)
	var phases []string
	previousHook := compactReclaimPhaseHook
	compactReclaimPhaseHook = func(ctx context.Context, phase string, _ CompactReclaimRecord) error {
		phases = append(phases, phase)
		return ctx.Err()
	}
	t.Cleanup(func() { compactReclaimPhaseHook = previousHook })
	resumed, found, err := discoverAuthorityDispositionRecord(ctx, base, "member", contractT9SHA("c"))
	if !found || err != nil || resumed.Status != CompactReclaimCommitted || !reflect.DeepEqual(phases, []string{"renamed", "committed"}) {
		t.Errorf("resume = %+v %v %v %q", resumed, found, err, phases)
	}
	if payload, err := os.ReadFile(filepath.Join(preparedDir, "residue", "payload")); err != nil || string(payload) != "x" {
		t.Errorf("residue = %q %v", payload, err)
	}
	var stored CompactReclaimRecord
	payload, _ := os.ReadFile(filepath.Join(preparedDir, "reclaim-record.json"))
	if err := json.Unmarshal(payload, &stored); err != nil || stored.Status != CompactReclaimCommitted {
		t.Errorf("stored = %+v %v", stored, err)
	}
	// Both source and residue present is ambiguous; neither present resumes
	// straight to committed.
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	prepared.QuarantinePath = preparedDir
	_, err = resumeAuthorityDispositionRecord(ctx, prepared)
	contractT9Same(t, "ambiguous", contractT9Err(err), "authority disposition execution refused: ambiguous prepared residue state; run `lsh review inspect-authority` and escalate the report")

	// Digest-mismatch refusals name the most concrete artifact available.
	contractT9Same(t, "unreadable root", contractT9Err(authorityDispositionResumeDigestMismatchRefusal(filepath.Join(common, "none"), "seed", "member", "D")),
		`authority disposition execution refused: closure member "member" is missing from the authority store with no matching quarantine record for plan_digest "D"; escalate — resume never attempts a narrowing re-derivation`)
	contractT9Same(t, "member directory", contractT9Err(authorityDispositionResumeDigestMismatchRefusal(base, "seed", "member", "D")),
		fmt.Sprintf(`authority disposition execution refused: closure member "member" was already quarantined under a different plan_digest than "D"; inspect %s and escalate — resume never attempts a narrowing re-derivation`, preparedDir))
	if err := os.WriteFile(filepath.Join(first, "closure-manifest.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	contractT9Same(t, "seed manifest", contractT9Err(authorityDispositionResumeDigestMismatchRefusal(base, "seed", "member", "D")),
		fmt.Sprintf(`authority disposition execution refused: closure member "member" was already quarantined under a different plan_digest than "D"; inspect %s and escalate — resume never attempts a narrowing re-derivation`, filepath.Join(first, "closure-manifest.json")))
	contractT9Same(t, "nothing found", contractT9Err(authorityDispositionResumeDigestMismatchRefusal(base, "nobody", "ghost", "D")),
		`authority disposition execution refused: closure member "ghost" is missing from the authority store with no matching quarantine record for plan_digest "D"; escalate — resume never attempts a narrowing re-derivation`)
	if !quarantineDirectoryLineageMatches(quarantine, "seed-1", "seed") || quarantineDirectoryLineageMatches(quarantine, "seed-extra-1", "seed") ||
		quarantineDirectoryLineageMatches(quarantine, "none", "seed") {
		t.Error("lineage match by record")
	}
	members := authorityDispositionClosureMembers(CompactReclaimRecord{LineageID: "s", AuthorityDisposition: &AuthorityDispositionProof{Closure: []string{"a", "s"}}})
	if !reflect.DeepEqual(members, map[string]bool{"a": true, "s": true}) {
		t.Errorf("members = %v", members)
	}
	_, err = readBackAuthorityDisposition(ctx, "/r o", CompactReclaimRecord{Status: CompactReclaimPrepared}, nil)
	contractT9Same(t, "readback", contractT9Err(err), "authority disposition execution refused: readback observed a non-committed record; run `lsh review inspect-authority --cwd \"/r o\"` and escalate the report")
}

func TestContractT9DispositionEntryPoints(t *testing.T) {
	repo := contractT9Repo(t)
	ctx := context.Background()
	_, binding, err := authorityRepairRoot(repo)
	if err != nil {
		t.Fatal(err)
	}
	notDerivable := "authority disposition plan refused: anomaly classification is not closed: "
	_, err = DeriveAuthorityDispositionPlanAtRepo(ctx, repo, "a", "r")
	contractT9Same(t, "derive empty", contractT9Err(err), notDerivable+"found 0 closed content-mismatch edge(s), want exactly 1 or an exact selector")
	selectors, err := ListAuthorityDispositionSelectorsAtRepo(ctx, repo)
	if err != nil || selectors == nil || len(selectors) != 0 {
		t.Errorf("selectors = %#v, %v", selectors, err)
	}
	_, err = RepairAuthorityDisposition(ctx, repo, "d", "i", "a", "r", "z", AuthorityDispositionSelector{}, AuthorityDispositionSelector{})
	contractT9Same(t, "two selectors", contractT9Err(err), notDerivable+"multiple exact selectors supplied")
	_, err = RepairAuthorityDisposition(ctx, repo, "d", "i", "a", "r", "z")
	contractT9Same(t, "repair empty", contractT9Err(err), notDerivable+"found 0 closed content-mismatch edge(s), want exactly 1 or an exact selector")

	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := executeAuthorityDisposition(cancelled, repo, contractT9Plan()); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled execute = %v", err)
	}
	bad := contractT9Plan()
	bad.Closure = []string{"seed", "child"}
	if _, err := executeAuthorityDisposition(ctx, repo, bad); !errors.Is(err, errAuthorityDispositionShape) {
		t.Errorf("shape = %v", err)
	}
	_, err = executeAuthorityDisposition(ctx, repo, contractT9Plan())
	contractT9Same(t, "foreign binding", contractT9Err(err), "authority disposition execution refused: plan is bound to a different repository")

	// Resume reconstructs the plan from a committed member's proof.
	quarantine := filepath.Join(repo, ".git", "lsh", "review-transactions", "quarantine")
	selector := AuthorityDispositionSelector{SuccessorLineageID: "seed", SuccessorExpectedRevision: contractT9SHA("3")}
	proof := &AuthorityDispositionProof{Schema: AuthorityDispositionProofSchema, PlanDigest: contractT9SHA("d"), AuthorityInventoryRevision: contractT9SHA("2"),
		AnomalyClass: "class", Selector: &selector, SeedSet: []string{"seed"}, Closure: []string{"seed"}, ExpectedRevisions: map[string]string{"seed": contractT9SHA("3")}}
	contractT9WriteRecord(t, quarantine, "seed-1", CompactReclaimRecord{Schema: CompactReclaimRecordSchema, Status: CompactReclaimCommitted, LineageID: "seed", AuthorityDisposition: proof})
	if err := os.WriteFile(filepath.Join(quarantine, "stray"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(quarantine, "unreadable-1"), 0o755); err != nil {
		t.Fatal(err)
	}
	plan, found, err := reconstructAuthorityDispositionPlanForResume(ctx, repo, contractT9SHA("d"), " now ", " why ")
	want := AuthorityDispositionPlan{Schema: AuthorityDispositionPlanSchema, RepositoryBinding: binding, AuthorityInventoryRevision: contractT9SHA("2"),
		AnomalyClass: "class", Selector: &selector, SeedSet: []string{"seed"}, Closure: []string{"seed"},
		ExpectedRevisions: map[string]string{"seed": contractT9SHA("3")}, PlanDigest: contractT9SHA("d"), Actor: "now", Reason: "why"}
	if !found || err != nil || !reflect.DeepEqual(plan, want) {
		t.Errorf("reconstructed = %+v %v %v", plan, found, err)
	}
	if _, found, err := reconstructAuthorityDispositionPlanForResume(ctx, repo, contractT9SHA("e"), "", ""); found || err != nil {
		t.Errorf("other digest = %v %v", found, err)
	}
	_, err = RepairAuthorityDisposition(ctx, repo, contractT9SHA("d"), "", "a", "r", "z", AuthorityDispositionSelector{SuccessorLineageID: "other"})
	contractT9Same(t, "selector mismatch on resume", contractT9Err(err), "review transaction changed concurrently: submitted exact selector does not match the in-progress plan")
}

func TestContractT9Reclaim(t *testing.T) {
	repo := contractT9Repo(t)
	ctx := context.Background()
	base := filepath.Join(repo, ".git", "lsh", "review-transactions")
	v2 := filepath.Join(base, "v2")
	_, err := ReclaimIncompleteCompactStore(ctx, repo, CompactReclaimRequest{LineageID: "Bad", Reason: "r", Actor: "a"})
	contractT9Same(t, "lineage", contractT9Err(err), "lineage_id must be a canonical lowercase kebab-case identifier of at most 128 bytes")
	_, err = ReclaimIncompleteCompactStore(ctx, repo, CompactReclaimRequest{LineageID: "lin", Reason: " ", Actor: "a"})
	contractT9Same(t, "reason", contractT9Err(err), "review reclaim requires a non-empty reason and actor")
	_, err = ReclaimIncompleteCompactStore(ctx, repo, CompactReclaimRequest{LineageID: "lin", Reason: "r", Actor: "a"})
	if err == nil || !strings.HasPrefix(err.Error(), "inspect reclaim target: open "+filepath.Join(v2, "lin")+": ") {
		t.Errorf("missing target = %v", err)
	}

	entry := filepath.Join(v2, "lin")
	if err := os.MkdirAll(filepath.Join(entry, "zdir"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"b.tmp", "a.tmp"} {
		if err := os.WriteFile(filepath.Join(entry, name), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	at := time.Date(2026, 3, 4, 5, 6, 7, 0, time.FixedZone("X", 3600))
	record, err := ReclaimIncompleteCompactStore(ctx, repo, CompactReclaimRequest{LineageID: "lin", Reason: " why ", Actor: " who ", ReclaimedAt: at})
	if err != nil {
		t.Fatal(err)
	}
	quarantineRoot := filepath.Join(base, "quarantine")
	if !regexp.MustCompile(`^lin-[0-9]+$`).MatchString(filepath.Base(record.QuarantinePath)) || filepath.Dir(record.QuarantinePath) != quarantineRoot {
		t.Errorf("quarantine path = %s", record.QuarantinePath)
	}
	want := CompactReclaimRecord{Schema: CompactReclaimRecordSchema, Status: CompactReclaimCommitted, LineageID: "lin", Reason: "why", Actor: "who",
		ReclaimedAt: at.UTC(), SourcePath: entry, QuarantinePath: record.QuarantinePath, Residue: []string{"a.tmp", "b.tmp", "zdir"}}
	if !reflect.DeepEqual(record, want) {
		t.Errorf("record = %+v", record)
	}
	payload, _ := os.ReadFile(filepath.Join(record.QuarantinePath, "reclaim-record.json"))
	expected, _ := json.MarshalIndent(want, "", "  ")
	contractT9Same(t, "persisted record", string(payload), string(expected)+"\n")
	if _, err := os.Stat(entry); !os.IsNotExist(err) {
		t.Error("source entry survived")
	}
	if moved, _ := os.ReadFile(filepath.Join(record.QuarantinePath, "residue", "a.tmp")); string(moved) != "a.tmp" {
		t.Error("residue not moved")
	}
	for path, mode := range map[string]os.FileMode{quarantineRoot: 0o755, record.QuarantinePath: 0o700, filepath.Join(record.QuarantinePath, "reclaim-record.json"): 0o644} {
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != mode {
			t.Errorf("mode %s = %v", path, info.Mode().Perm())
		}
	}

	// Authority artifacts refuse, naming the abandonment that applies.
	for _, artifact := range []string{"review-state.json", "review-receipt.json", "finalize-attempt-journal.json", ".atomic-x"} {
		if !compactAuthoritativeArtifact(artifact) {
			t.Errorf("%s is not authoritative", artifact)
		}
	}
	for _, other := range []string{"review-state.json.bak", "LOCK", "atomic-x", ""} {
		if compactAuthoritativeArtifact(other) {
			t.Errorf("%s is authoritative", other)
		}
	}
	held := filepath.Join(v2, "held")
	if err := os.MkdirAll(held, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(held, "review-state.json"), []byte("garbage"), 0o644); err != nil {
		t.Fatal(err)
	}
	items, _ := os.ReadDir(held)
	if !compactStoreHoldsAuthority(items) || compactStoreHoldsAuthority(nil) {
		t.Error("compactStoreHoldsAuthority")
	}
	_, err = ReclaimIncompleteCompactStore(ctx, repo, CompactReclaimRequest{LineageID: "held", Reason: "r", Actor: "a"})
	eligibility, eligibilityErr := InspectCompactPristineAbandonment(ctx, repo, "held")
	refused := `review reclaim refused: store entry "held" holds authoritative artifact "review-state.json", and reclaim only quarantines entries that never held authority.`
	if eligibilityErr != nil || !eligibility.Eligible {
		t.Fatalf("eligibility = %+v, %v", eligibility, eligibilityErr)
	}
	contractT9Same(t, "refusal", contractT9Err(err), refused+" `lsh review abandon` declares it lost and quarantines it whole: "+compactAbandonCommandText(repo, "held", eligibility))
	contractT9Same(t, "ineligible refusal", contractT9Err(compactReclaimAuthorityRefusal(ctx, repo, "Bad", "x")),
		`review reclaim refused: store entry "Bad" holds authoritative artifact "x", and reclaim only quarantines entries that never held authority. Capture the complete machine-readable diagnosis with `+
			"`lsh review inspect-authority --cwd "+pathquote.Quote(repo)+"` and escalate that report")
	command := compactAbandonCommandText("/r", "lin", CompactAbandonEligibility{Revision: contractT9SHA("1")})
	contractT9Same(t, "abandon command", command,
		"`lsh review abandon --cwd \"/r\" --lineage \"lin\" --expected-revision \""+contractT9SHA("1")+"\" --reason \"operator_disposition\" --actor \"<actor>\" --maintainer-authorization \"<maintainer-authorization>\"`;"+
			" the abandonment moves the entry (and every entry listed in the binding) into the audited quarantine and rewrites nothing, so the recorded bytes survive exactly as persisted."+
			" --maintainer-authorization is exactly these lines, joined by LF, with no trailing newline, using the same --actor:\n"+
			CompactAbandonEligibility{Revision: contractT9SHA("1")}.Authorization("lin", "<actor>", "operator_disposition"))
}

func TestContractT9QuarantinePhases(t *testing.T) {
	repo := contractT9Repo(t)
	ctx := context.Background()
	base, _, err := reviewAuthorityRoot(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	quarantineRoot := filepath.Join(base, "quarantine")
	makeEntry := func(name string) string {
		dir := filepath.Join(base, "v2", name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	boom := errors.New("boom")
	previousHook, previousRename, previousPersist := compactReclaimPhaseHook, reclaimQuarantineResidue, persistReclaimRecord
	t.Cleanup(func() {
		compactReclaimPhaseHook, reclaimQuarantineResidue, persistReclaimRecord = previousHook, previousRename, previousPersist
	})
	start := CompactReclaimRecord{Schema: CompactReclaimRecordSchema, Status: CompactReclaimPrepared, LineageID: "one"}

	compactReclaimPhaseHook = func(_ context.Context, phase string, _ CompactReclaimRecord) error {
		if phase == compactReclaimPhasePrepared {
			return boom
		}
		return nil
	}
	dir := makeEntry("one")
	record, err := quarantineCompactStoreEntry(ctx, base, dir, start)
	if contractT9Err(err) != "reclaim prepared before residue mutation: boom" || record.Status != CompactReclaimPrepared || record.QuarantinePath == "" {
		t.Errorf("prepared hook = %+v, %v", record, err)
	}
	if _, statErr := os.Stat(dir); statErr != nil {
		t.Error("residue moved before the prepared hook passed")
	}

	compactReclaimPhaseHook = previousHook
	reclaimQuarantineResidue = func(string, string) error { return boom }
	record, err = quarantineCompactStoreEntry(ctx, base, dir, start)
	contractT9Same(t, "rename failure", contractT9Err(err), "reclaim was prepared at "+record.QuarantinePath+" but quarantining the residue failed: boom")
	reclaimQuarantineResidue = previousRename

	persistReclaimRecord = func(CompactReclaimRecord) error { return boom }
	before, _ := os.ReadDir(quarantineRoot)
	record, err = quarantineCompactStoreEntry(ctx, base, dir, start)
	after, _ := os.ReadDir(quarantineRoot)
	if !errors.Is(err, boom) || record.Schema != "" || len(after) != len(before) {
		t.Errorf("unprepared failure = %+v, %v (%d -> %d)", record, err, len(before), len(after))
	}
	calls := 0
	persistReclaimRecord = func(record CompactReclaimRecord) error {
		calls++
		if calls == 2 {
			return boom
		}
		return persistCompactReclaimRecord(record)
	}
	record, err = quarantineCompactStoreEntry(ctx, base, dir, start)
	contractT9Same(t, "commit failure", contractT9Err(err), "residue was quarantined at "+record.QuarantinePath+" but the reclaim audit record could not be marked committed: boom")
	if record.Status != CompactReclaimPrepared {
		t.Errorf("commit failure status = %q", record.Status)
	}
	persistReclaimRecord = previousPersist
	compactReclaimPhaseHook = func(_ context.Context, phase string, _ CompactReclaimRecord) error {
		if phase == compactReclaimPhaseCommitted {
			return boom
		}
		return nil
	}
	record, err = quarantineCompactStoreEntry(ctx, base, makeEntry("two"), CompactReclaimRecord{LineageID: "two"})
	if contractT9Err(err) != "reclaim audit committed before readback: boom" || record.Status != CompactReclaimCommitted {
		t.Errorf("committed hook = %+v, %v", record, err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if record, err := quarantineCompactStoreEntry(cancelled, base, makeEntry("three"), start); !errors.Is(err, context.Canceled) || record.Schema != "" {
		t.Errorf("cancelled = %+v, %v", record, err)
	}
}
