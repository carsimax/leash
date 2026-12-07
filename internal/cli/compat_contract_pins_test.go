package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// schemaStringArray converts a decoded JSON array of strings, in order.
func schemaStringArray(t *testing.T, value any) []string {
	t.Helper()
	array, ok := value.([]any)
	if !ok {
		t.Fatal("schema value is not an array")
	}
	out := make([]string, 0, len(array))
	for _, element := range array {
		text, ok := element.(string)
		if !ok {
			t.Fatal("schema array value is not a string")
		}
		out = append(out, text)
	}
	return out
}

// compatAssertPinnedDigests requires every listed file under the contract
// version to keep its released SHA-256.
func compatAssertPinnedDigests(t *testing.T, version string, pins map[string]string) {
	t.Helper()
	for path, want := range pins {
		raw, err := os.ReadFile(compatContractPath(version, filepath.FromSlash(path)))
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		sum := sha256.Sum256(raw)
		if got := hex.EncodeToString(sum[:]); got != want {
			t.Fatalf("%s digest = %s, want %s", path, got, want)
		}
	}
}

func TestReviewProviderArtifactV1ContractsArePinned(t *testing.T) {
	compatAssertPinnedDigests(t, "v1", map[string]string{
		"schemas/admitted-result.schema.json":      "16865b959c6fefe7da538ee8b0f628d6fcd99b77c398f5d60f0165670468343e",
		"schemas/artifact-subject.schema.json":     "6c2fb21dfd6f75597495b3ceb3830c47e5e48a530618d3ab7cada1e77d290668",
		"schemas/capabilities-v1.4.schema.json":    "7520624f3674b8bb633e2b2c7c8accdac3d5adeb7f2b53dc6b90858fcb80f2be",
		"schemas/start-v2.schema.json":             "37462d3acc9ae469ad36895fff581a52b985283c6cab79de6cca5ffbbf8d6899",
		"schemas/status-v2.schema.json":            "44f471775d6c43d9003f6d44956681d9042985434f1e0ebecc580a16c661be34",
		"schemas/transition-execution.schema.json": "0b4cb34d06ffb38c24e0099f68d157d314f84eed13ec41a09d2a3ac624095a63",
	})
}

func TestReviewProviderArtifactV20ContractsArePinned(t *testing.T) {
	compatAssertPinnedDigests(t, "v2", map[string]string{
		"fixtures/capabilities.fixture.json": "b34e7cdcb55325f3ca622a806a548b700a5e948953e8c8cd02e1d783863949fe",
		"fixtures/consent.fixture.json":      "4d703ba0e0801a6d3e100f11246e395927a13f03950f8d1fa02af87ad9047fd4",
		"fixtures/status.fixture.json":       "485e36383e1bed7e328729df3496fd9dd123a37cd1957b4e6f027a40996754f7",
		"schemas/capabilities.schema.json":   "8e085dcf04ebbe18942f3267d90afaed3ae31f7e8589f6cb8f8f44ca2480fec5",
		"schemas/consent.schema.json":        "d448d9d74ea0cad0588bf45c40a5e16fbb4635503e217cb0c13e08cad8958eef",
		"schemas/status.schema.json":         "c3536bd0e9cf680c7f558b79d4c2f8568777877375949f2ca486393576cad3e9",
	})
}

func TestReviewProviderArtifactV21ContractsArePinned(t *testing.T) {
	compatAssertPinnedDigests(t, "v2", map[string]string{
		"fixtures/capabilities-v2.1.fixture.json": "56c40bf9f9a1b111d258b5ef56881cbcb566402077b840195125a914cb787d33",
		"fixtures/consent-v3.fixture.json":        "aa120370720852872ee1ab801275bf72235328def7f4c29b710fa5a2876a3f9b",
		"schemas/capabilities-v2.1.schema.json":   "417af059ba9b025dbc9991537398f489c1310aa7f593490fa8c26edf20515d1e",
		"schemas/consent-v3.schema.json":          "d3e23f0a7813dffcf568567af13cf99732fac3590a103d80b9a64b2694f36390",
		"schemas/status.schema.json":              "c3536bd0e9cf680c7f558b79d4c2f8568777877375949f2ca486393576cad3e9",
	})
}

func TestReviewProviderArtifactV25StatusContractsArePinned(t *testing.T) {
	compatAssertPinnedDigests(t, "v2", map[string]string{
		"fixtures/status-v5.fixture.json": "500c5230568eb18428f0435823a93648039f17742786a88efd19392e7271957f",
		"schemas/start.schema.json":       "ab186ec04ff9d3233850b83303a94c3da6925a8880e0cdba95f6d9e4013be921",
		"schemas/status-v5.schema.json":   "fee1361119ff576c4a0cca7f4fd4c1e1390cbaa11f2c8d966050bd88f9223cda",
	})
}

func TestReviewProviderArtifactV23StartContractsArePinned(t *testing.T) {
	compatAssertPinnedDigests(t, "v2", map[string]string{
		"fixtures/capabilities-v2.3.fixture.json": "b8ca7e284e43aa24bb26f4e6166fd1bb1793888692d8dc67dd6ce5cdf6f90d91",
		"fixtures/start-v4.fixture.json":          "14d3a880e82264054804db5bc01a2a9b5c29641c83d6dfb6775e06764ff88894",
		"schemas/capabilities-v2.3.schema.json":   "9e5000bee30a1487a782dd6eae256253fa9e5aa2e13fbe04cd878af055688b69",
		"schemas/start-v4.schema.json":            "898cae477d35a78e58cf54d80960c255491dde492a0d08bbb5a2e4c40fa8f280",
	})
}

func TestReviewProviderArtifactV24IntendedUntrackedContractsArePinned(t *testing.T) {
	compatAssertPinnedDigests(t, "v2", map[string]string{
		"schemas/capabilities-v2.4.schema.json":            "775a85d48e8a0ab07d651b425f642345adb9d5023754e358bee866e8829db836",
		"schemas/intended-untracked-selection.schema.json": "9b588cb8768a0249d283efffcdfdfc130b6c5baed453c7f46fc664aeecd851fe",
		"schemas/status-v6.schema.json":                    "5353f0ccc898b48890d28a8cc0490f0e161db7e5738386f144e0c3de7cc265d4",
	})
}

func TestReviewProviderArtifactConformanceSchemasArePinned(t *testing.T) {
	compatAssertPinnedDigests(t, "v2", map[string]string{
		"schemas/gate-result.schema.json":          "af11e9bb9823c8a1b42f31fa560e6c92e8762467bd920257ccfd468e6d967666",
		"schemas/last-event-closure.schema.json":   "2b51e0852df33466968fcdd6671cc9eebdbd8562ed4bb00210fae80df8dfee17",
		"schemas/transition-execution.schema.json": "7908de50cb092454bf5068b2181826a2af26b53196e7ac133e456d03f3f87f2e",
	})
}

func TestReviewProviderArtifactStatusV7ContractsArePinned(t *testing.T) {
	compatAssertPinnedDigests(t, "v2", map[string]string{
		"schemas/status-v7.schema.json":         "b40b38504f0f0fed8c2ef4b143d477be6cbbe8f18fe11f534e23b1cafb167fd4",
		"schemas/capabilities-v2.5.schema.json": "ae3db0e483dd293a15d9af0579ff8c4b3660ece57bc6e71791db5c0d454ad7fb",
	})
}

// compatReadSchemaObject decodes one published schema file as an object.
func compatReadSchemaObject(t *testing.T, version, name string) map[string]any {
	t.Helper()
	var document map[string]any
	if err := json.Unmarshal(compatReadContract(t, version, "schemas", name), &document); err != nil {
		t.Fatalf("decode %s/%s: %v", version, name, err)
	}
	return document
}

// compatAssertStrictSchemaHeader requires the 2020-12 dialect, the given $id
// and a closed root object.
func compatAssertStrictSchemaHeader(t *testing.T, prefix string, document map[string]any, id string) {
	t.Helper()
	if got := document["$schema"]; got != "https://json-schema.org/draft/2020-12/schema" {
		t.Fatalf("%s: $schema = %#v", prefix, got)
	}
	if got := document["$id"]; got != id {
		t.Fatalf("%s: $id = %#v, want %q", prefix, got, id)
	}
	if got, ok := document["additionalProperties"].(bool); !ok || got {
		t.Fatalf("%s: additionalProperties = %#v, want false", prefix, document["additionalProperties"])
	}
}

// compatSchemaPath walks object keys and array indexes (ints) of a decoded
// schema and fails when a step is missing.
func compatSchemaPath(t *testing.T, root any, steps ...any) any {
	t.Helper()
	current := root
	for i, step := range steps {
		switch key := step.(type) {
		case string:
			object, ok := current.(map[string]any)
			if !ok {
				t.Fatalf("schema path %v: step %d is not an object", steps, i)
			}
			current, ok = object[key]
			if !ok {
				t.Fatalf("schema path %v: key %q missing", steps, key)
			}
		case int:
			array, ok := current.([]any)
			if !ok || key >= len(array) {
				t.Fatalf("schema path %v: step %d is not an array with index %d", steps, i, key)
			}
			current = array[key]
		}
	}
	return current
}

func compatRequireContainsAll(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	for _, item := range want {
		if !slices.Contains(got, item) {
			t.Fatalf("%s = %v, missing %q", what, got, item)
		}
	}
}

func TestReviewProviderArtifactSchemasAreStrictAndBound(t *testing.T) {
	v1Headers := []struct {
		file string
		id   string
	}{
		{"artifact-subject.schema.json", compatContractURL("v1", "artifact-subject.schema.json")},
		{"admitted-result.schema.json", compatContractURL("v1", "admitted-result.schema.json")},
		{"correction-plan-request.schema.json", reviewtransaction.CorrectionPlanRequestSchemaID},
		{"result-artifact-v2.schema.json", compatContractURL("v1", "result-artifact-v2.schema.json")},
		{"start-v2.schema.json", compatContractURL("v1", "start-v2.schema.json")},
		{"status-v2.schema.json", compatContractURL("v1", "status-v2.schema.json")},
		{"transition-execution.schema.json", compatContractURL("v1", "transition-execution.schema.json")},
		{"authority-repair-assessment.schema.json", reviewtransaction.AuthorityRepairAssessmentSchemaID},
		{"repair.schema.json", compatContractURL("v1", "repair.schema.json")},
	}
	v1 := map[string]map[string]any{}
	for _, row := range v1Headers {
		document := compatReadSchemaObject(t, "v1", row.file)
		compatAssertStrictSchemaHeader(t, "v1 "+row.file+" header", document, row.id)
		v1[row.file] = document
	}

	resultArtifact := v1["result-artifact-v2.schema.json"]
	compatRequireContainsAll(t, "result-artifact-v2 required", schemaStringArray(t, resultArtifact["required"]), "subject_hash", "admission_decision")
	if resultArtifact["oneOf"] == nil {
		t.Fatal("result-artifact-v2 lost its top-level oneOf")
	}

	startV2 := v1["start-v2.schema.json"]
	compatRequireContainsAll(t, "start-v2 required", schemaStringArray(t, startV2["required"]), "artifact_subjects")
	compatRequireContainsAll(t, "start-v2 risk reason codes",
		schemaStringArray(t, compatSchemaPath(t, startV2, "$defs", "risk_reason", "properties", "code", "enum")),
		string(reviewtransaction.RiskReasonProcessBoundary), string(reviewtransaction.RiskReasonProcessScanLimit))
	compatRequireContainsAll(t, "start-v2 states",
		schemaStringArray(t, compatSchemaPath(t, startV2, "properties", "state", "enum")),
		string(reviewtransaction.StateCorrectionRequired), string(reviewtransaction.StateValidating))

	transitionV1 := v1["transition-execution.schema.json"]
	compatRequireContainsAll(t, "v1 transition artifact required",
		schemaStringArray(t, compatSchemaPath(t, transitionV1, "$defs", "transition_artifact", "required")),
		"subject_hash", "admission_decision")
	if got := compatSchemaPath(t, transitionV1, "$defs", "transition_artifact", "properties", "schema", "const"); got != reviewResultArtifactSchema {
		t.Fatalf("v1 transition artifact schema const = %#v, want %q", got, reviewResultArtifactSchema)
	}
	if got := compatSchemaPath(t, transitionV1, "$defs", "transition_artifact", "properties", "admission_decision", "const"); got != string(reviewtransaction.ArtifactAdmissionCompleted) {
		t.Fatalf("v1 transition artifact admission_decision const = %#v", got)
	}

	statusV2 := v1["status-v2.schema.json"]
	compatRequireContainsAll(t, "v1 status-v2 transition input then.required",
		schemaStringArray(t, compatSchemaPath(t, statusV2, "$defs", "transition_input", "allOf", 1, "then", "required")),
		"artifact_subject", "candidate_diff", "changed_path_manifest")
	v1Inputs := compatObject(t, compatSchemaPath(t, statusV2, "$defs", "transition_input", "properties"), "v1 transition_input properties")
	if got := compatSchemaPath(t, v1Inputs, "artifact_subject", "$ref"); got != "artifact-subject.schema.json" {
		t.Fatalf("v1 artifact_subject $ref = %#v", got)
	}
	if _, ok := v1Inputs["candidate_diff"]; !ok {
		t.Fatal("v1 transition input lost candidate_diff")
	}
	for _, absent := range []string{"base_tree", "candidate_tree"} {
		if _, ok := v1Inputs[absent]; ok {
			t.Fatalf("v1 transition input gained %s", absent)
		}
	}
	if got := compatSchemaPath(t, v1Inputs, "changed_path_manifest", "type"); got != "array" {
		t.Fatalf("v1 changed_path_manifest type = %#v, want array", got)
	}

	v2Headers := []struct {
		file string
		id   string
	}{
		{"artifact-subject.schema.json", compatContractURL("v2", "artifact-subject.schema.json")},
		{"admitted-result.schema.json", compatContractURL("v2", "admitted-result.schema.json")},
		{"start.schema.json", ReviewIntegrationStartSchemaIDV3},
		{"start-v4.schema.json", ReviewIntegrationStartSchemaIDV4},
		{"status.schema.json", ReviewIntegrationStatusSchemaIDV3},
		{"status-v4.schema.json", ReviewIntegrationStatusSchemaIDV4},
		{"status-v5.schema.json", ReviewIntegrationStatusSchemaIDV5},
		{"status-v6.schema.json", ReviewIntegrationStatusSchemaIDV6},
		{"status-v7.schema.json", ReviewIntegrationStatusSchemaIDV7},
		{"status-v8.schema.json", ReviewIntegrationStatusSchemaIDV8},
		{"status-v9.schema.json", ReviewIntegrationStatusSchemaIDV9},
		{"capabilities.schema.json", ReviewIntegrationCapabilitiesSchemaIDV2},
		{"capabilities-v2.1.schema.json", ReviewIntegrationCapabilitiesSchemaIDV21},
		{"capabilities-v2.2.schema.json", ReviewIntegrationCapabilitiesSchemaIDV22},
		{"capabilities-v2.3.schema.json", ReviewIntegrationCapabilitiesSchemaIDV23},
		{"capabilities-v2.4.schema.json", ReviewIntegrationCapabilitiesSchemaIDV24},
		{"capabilities-v2.5.schema.json", ReviewIntegrationCapabilitiesSchemaIDV25},
		{"capabilities-v2.6.schema.json", ReviewIntegrationCapabilitiesSchemaIDV26},
		{"intended-untracked-selection.schema.json", compatContractURL("v2", "intended-untracked-selection.schema.json")},
		{"consent.schema.json", ReviewIntegrationConsentSchemaIDV2},
		{"consent-v3.schema.json", ReviewIntegrationConsentSchemaIDV3},
		{"failure.schema.json", ReviewIntegrationFailureSchemaIDV2},
		{"operation.schema.json", ReviewIntegrationOperationSchemaIDV2},
		{"repair.schema.json", ReviewIntegrationRepairSchemaIDV2},
		{"gate-result.schema.json", compatContractURL("v2", "gate-result.schema.json")},
		{"last-event-closure.schema.json", compatContractURL("v2", "last-event-closure.schema.json")},
	}
	var statusV3 map[string]any
	for _, row := range v2Headers {
		document := compatReadSchemaObject(t, "v2", row.file)
		compatAssertStrictSchemaHeader(t, "v2 "+row.file+" header", document, row.id)
		if row.file == "status.schema.json" {
			statusV3 = document
		}
	}

	compatRequireContainsAll(t, "v2 status transition input then.required",
		schemaStringArray(t, compatSchemaPath(t, statusV3, "$defs", "transition_input", "allOf", 1, "then", "required")),
		"artifact_subject", "base_tree", "candidate_tree", "changed_path_manifest")
	v2Inputs := compatObject(t, compatSchemaPath(t, statusV3, "$defs", "transition_input", "properties"), "v2 transition_input properties")
	if _, ok := v2Inputs["candidate_diff"]; ok {
		t.Fatal("v2 transition input still carries candidate_diff")
	}
	for _, present := range []string{"base_tree", "candidate_tree"} {
		if _, ok := v2Inputs[present]; !ok {
			t.Fatalf("v2 transition input lost %s", present)
		}
	}
}

func TestReviewProviderArtifactV2FixturesValidate(t *testing.T) {
	decode := func(t *testing.T, name string, target any) {
		t.Helper()
		if err := json.Unmarshal(compatReadContract(t, "v2", "fixtures", name), target); err != nil {
			t.Fatalf("decode %s: %v", name, err)
		}
	}

	var start ReviewIntegrationStartResult
	decode(t, "start.fixture.json", &start)
	if err := start.Validate(); err != nil {
		t.Fatalf("start.fixture.json Validate: %v", err)
	}

	var startV4 ReviewIntegrationStartResult
	decode(t, "start-v4.fixture.json", &startV4)
	if err := startV4.Validate(); err != nil {
		t.Fatalf("start-v4.fixture.json Validate: %v", err)
	}
	if startV4.NextTransition == nil || startV4.NextTransition.Execute == nil {
		t.Fatal("start-v4.fixture.json carries no executable next transition")
	}
	if got := startV4.NextTransition.Execute.Operation; got != "review.status" {
		t.Fatalf("start-v4 next transition operation = %q, want review.status", got)
	}

	for _, name := range []string{"status.fixture.json", "status-v5.fixture.json"} {
		var status ReviewTargetStatusResult
		decode(t, name, &status)
		if err := status.Validate(); err != nil {
			t.Fatalf("%s Validate: %v", name, err)
		}
	}

	var consent ReviewIntegrationConsentResult
	decode(t, "consent.fixture.json", &consent)
	if err := consent.Validate(); err != nil {
		t.Fatalf("consent.fixture.json Validate: %v", err)
	}

	var consentV3 ReviewIntegrationConsentResult
	decode(t, "consent-v3.fixture.json", &consentV3)
	if err := consentV3.Validate(); err != nil {
		t.Fatalf("consent-v3.fixture.json Validate: %v", err)
	}
	if consentV3.Agent != "claude-code" {
		t.Fatalf("consent-v3 agent = %q, want claude-code", consentV3.Agent)
	}
}
