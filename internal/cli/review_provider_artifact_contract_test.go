package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

func TestReviewProviderArtifactV1ContractsArePinned(t *testing.T) {
	root := filepath.Join("..", "..", "contracts", "review-integration", "v1")
	// issue #5255: v1 handle/repository_context patterns now admit both the
	// rctx2_ handle every current START/STATUS envelope emits and the historical
	// rctx1_ handle the Go transport still decodes. Deliberate, not drift.
	want := map[string]string{
		"schemas/admitted-result.schema.json":   "16865b959c6fefe7da538ee8b0f628d6fcd99b77c398f5d60f0165670468343e",
		"schemas/artifact-subject.schema.json":  "6c2fb21dfd6f75597495b3ceb3830c47e5e48a530618d3ab7cada1e77d290668",
		"schemas/capabilities-v1.4.schema.json": "7520624f3674b8bb633e2b2c7c8accdac3d5adeb7f2b53dc6b90858fcb80f2be",
		// Frozen v1 START artifacts do not project the v3 replay or retired
		// stale-burn fields.
		//
		// rdd-risk-gated S15: the risk reason enums admit the dangerous_sink
		// code and signal the classifier already publishes. Deliberate, not drift.
		//
		// rdd-risk-gated S14: the risk reason enums admit the agent_escalation
		// code and signal START publishes for --escalate-item. Deliberate, not drift.
		"schemas/start-v2.schema.json":             "37462d3acc9ae469ad36895fff581a52b985283c6cab79de6cca5ffbbf8d6899",
		"schemas/status-v2.schema.json":            "44f471775d6c43d9003f6d44956681d9042985434f1e0ebecc580a16c661be34",
		"schemas/transition-execution.schema.json": "0b4cb34d06ffb38c24e0099f68d157d314f84eed13ec41a09d2a3ac624095a63",
	}
	for name, expected := range want {
		payload, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256(payload)
		if actual := hex.EncodeToString(digest[:]); actual != expected {
			t.Fatalf("%s digest = %s, want %s", name, actual, expected)
		}
	}
}

func TestReviewProviderArtifactV20ContractsArePinned(t *testing.T) {
	root := filepath.Join("..", "..", "contracts", "review-integration", "v2")
	want := map[string]string{
		"fixtures/capabilities.fixture.json": "b34e7cdcb55325f3ca622a806a548b700a5e948953e8c8cd02e1d783863949fe",
		"fixtures/consent.fixture.json":      "4d703ba0e0801a6d3e100f11246e395927a13f03950f8d1fa02af87ad9047fd4",
		// issue #3922 / #4199 / gentle-pi#543: the native-git reviewer_result
		// collect input no longer inlines changed_path_manifest -- it is
		// already committed to by artifact_subject.changed_path_manifest_sha256
		// -- so this fixture legitimately dropped that array. Deliberate, not
		// drift.
		"fixtures/status.fixture.json":     "485e36383e1bed7e328729df3496fd9dd123a37cd1957b4e6f027a40996754f7",
		"schemas/capabilities.schema.json": "8e085dcf04ebbe18942f3267d90afaed3ae31f7e8589f6cb8f8f44ca2480fec5",
		"schemas/consent.schema.json":      "d448d9d74ea0cad0588bf45c40a5e16fbb4635503e217cb0c13e08cad8958eef",
		"schemas/status.schema.json":       "c3536bd0e9cf680c7f558b79d4c2f8568777877375949f2ca486393576cad3e9",
	}
	for name, expected := range want {
		payload, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256(payload)
		if actual := hex.EncodeToString(digest[:]); actual != expected {
			t.Fatalf("%s digest = %s, want %s", name, actual, expected)
		}
	}
}

func TestReviewProviderArtifactV21ContractsArePinned(t *testing.T) {
	root := filepath.Join("..", "..", "contracts", "review-integration", "v2")
	want := map[string]string{
		"fixtures/capabilities-v2.1.fixture.json": "56c40bf9f9a1b111d258b5ef56881cbcb566402077b840195125a914cb787d33",
		// issue #2659: consent-v3 embeds a freshly minted target_identity;
		// the purified identity domain legitimately changed that hash.
		// Deliberate, not drift.
		"fixtures/consent-v3.fixture.json":      "aa120370720852872ee1ab801275bf72235328def7f4c29b710fa5a2876a3f9b",
		"schemas/capabilities-v2.1.schema.json": "417af059ba9b025dbc9991537398f489c1310aa7f593490fa8c26edf20515d1e",
		// Cross-lane battery conformance fix: the schema pinned the choice
		// invocations to `--agent claude-code`, but the live emitter omits the
		// agent token when the caller declared no runtime (the pinned fixture
		// itself carries no --agent), and #2676 binds the declared runtime
		// (claude-code) when there is one. The schema now follows the emitter.
		// review-session-permission S1: the choices array also admits an optional
		// third `granted-session` choice (minItems 2, maxItems 3), emitted only
		// when a Claude Code session is resolved. Deliberate, not drift.
		// The agent enum is narrowed to claude-code, the only supported agent.
		// Deliberate, not drift.
		"schemas/consent-v3.schema.json": "d3e23f0a7813dffcf568567af13cf99732fac3590a103d80b9a64b2694f36390",
		"schemas/status.schema.json":     "c3536bd0e9cf680c7f558b79d4c2f8568777877375949f2ca486393576cad3e9",
	}
	for name, expected := range want {
		payload, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256(payload)
		if actual := hex.EncodeToString(digest[:]); actual != expected {
			t.Fatalf("%s digest = %s, want %s", name, actual, expected)
		}
	}
}

func TestReviewProviderArtifactV25StatusContractsArePinned(t *testing.T) {
	root := filepath.Join("..", "..", "contracts", "review-integration", "v2")
	want := map[string]string{
		"fixtures/status-v5.fixture.json": "500c5230568eb18428f0435823a93648039f17742786a88efd19392e7271957f",
		// Cross-lane battery conformance fix: live negotiated STATUS publishes
		// the top-level repository_context reference (review_status_contract.go's
		// ReviewTargetStatusResult, populated since the recovered-units merges),
		// which the schema did not admit; and targeted_validation_required also
		// arrives as the provider-task (external.run_provider_role) and pi
		// host-relay (review.capture-validation) shapes, which the schema
		// rejected as missing the generic submission; and the negotiated-route
		// disposition preview (ReviewRepairDispositionProviderInputs) is real
		// optional emitter output the strict schema must admit; and the pi
		// host-relay materialize path renders the reviewer_result collect
		// input with a capture-result submission descriptor, which the
		// submission oneOf and the no-submission allOf rule both rejected.
		// Deliberate, not drift.
		//
		// issue #3922 / #4199 / gentle-pi#543: the review.capture-result `then`
		// clause no longer requires changed_path_manifest -- it stays an
		// allowed property, but the native-git transport no longer needs to
		// inline it since artifact_subject.changed_path_manifest_sha256 already
		// commits to it. Deliberate, not drift.
		//
		// rdd-risk-gated S15: the risk reason enums admit the dangerous_sink
		// code and signal the classifier already publishes. Deliberate, not drift.
		//
		// rdd-risk-gated S14: the risk reason enums admit the agent_escalation
		// code and signal START publishes for --escalate-item. Deliberate, not drift.
		"schemas/start.schema.json":     "ab186ec04ff9d3233850b83303a94c3da6925a8880e0cdba95f6d9e4013be921",
		"schemas/status-v5.schema.json": "fee1361119ff576c4a0cca7f4fd4c1e1390cbaa11f2c8d966050bd88f9223cda",
	}
	for name, expected := range want {
		payload, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256(payload)
		if actual := hex.EncodeToString(digest[:]); actual != expected {
			t.Fatalf("%s digest = %s, want %s", name, actual, expected)
		}
	}
}

// TestReviewProviderArtifactV23StartContractsArePinned pins the artifacts the
// start/v4 continuation work first published (issue #3894): the start-v4
// envelope with its provider-issued reviewing STATUS re-entry, and the v2.3
// capabilities advertisement that names it.
func TestReviewProviderArtifactV23StartContractsArePinned(t *testing.T) {
	root := filepath.Join("..", "..", "contracts", "review-integration", "v2")
	want := map[string]string{
		"fixtures/capabilities-v2.3.fixture.json": "b8ca7e284e43aa24bb26f4e6166fd1bb1793888692d8dc67dd6ce5cdf6f90d91",
		"fixtures/start-v4.fixture.json":          "14d3a880e82264054804db5bc01a2a9b5c29641c83d6dfb6775e06764ff88894",
		// rdd-risk-gated S14 (A3): the feature_name enum admits
		// start_agent_escalation and start_request_context, which capabilities
		// v2.6 advertises for review start --escalate-item/--escalate-reason and
		// --request-context; the v2.3 optional count stays exactly 15, so v2.3
		// through v2.5 advertisements are unchanged. Deliberate, not drift.
		// rdd-risk-gated S17: the same enum admits start_options_preflight,
		// which capabilities v2.6 advertises for the STATUS preflight of those
		// two START inputs; the v2.3 optional count still stays exactly 15.
		// Deliberate, not drift.
		// verify-always-rdd-high S8: the same enum admits start_lens_selection,
		// which capabilities v2.6 advertises for START and STATUS --lenses;
		// the v2.3 optional count still stays exactly 15. Deliberate, not drift.
		"schemas/capabilities-v2.3.schema.json": "9e5000bee30a1487a782dd6eae256253fa9e5aa2e13fbe04cd878af055688b69",
		// rdd-risk-gated S15: the risk reason enums admit the dangerous_sink
		// code and signal the classifier already publishes. Deliberate, not drift.
		//
		// rdd-risk-gated S14: the risk reason enums admit the agent_escalation
		// code and signal START publishes for --escalate-item. Deliberate, not drift.
		//
		// issues #5136/#4516: the handle also admits the sealed rctx3 shape
		// OpenCode hosts receive; rctx1/rctx2 are unchanged. Deliberate, not
		// drift.
		"schemas/start-v4.schema.json": "898cae477d35a78e58cf54d80960c255491dde492a0d08bbb5a2e4c40fa8f280",
	}
	for name, expected := range want {
		payload, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256(payload)
		if actual := hex.EncodeToString(digest[:]); actual != expected {
			t.Fatalf("%s digest = %s, want %s", name, actual, expected)
		}
	}
}

func TestReviewProviderArtifactV24IntendedUntrackedContractsArePinned(t *testing.T) {
	root := filepath.Join("..", "..", "contracts", "review-integration", "v2")
	want := map[string]string{
		"schemas/capabilities-v2.4.schema.json": "775a85d48e8a0ab07d651b425f642345adb9d5023754e358bee866e8829db836",
		// Issue #4821: an absolute document ID restores sibling $ref resolution;
		// the wire envelope identity remains unchanged. Deliberate, not drift.
		//
		// Issue #4311: intended_untracked publishes the string representation the
		// sole implementation authority decodes (`[]string`, one repo-relative
		// path per entry), not the changed-path objects the schema used to
		// advertise. Deliberate, not drift.
		"schemas/intended-untracked-selection.schema.json": "9b588cb8768a0249d283efffcdfdfc130b6c5baed453c7f46fc664aeecd851fe",
		"schemas/status-v6.schema.json":                    "5353f0ccc898b48890d28a8cc0490f0e161db7e5738386f144e0c3de7cc265d4",
	}
	for name, expected := range want {
		payload, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256(payload)
		if actual := hex.EncodeToString(digest[:]); actual != expected {
			t.Fatalf("%s digest = %s, want %s", name, actual, expected)
		}
	}
}

// TestReviewProviderArtifactConformanceSchemasArePinned pins the schemas the
// cross-lane battery conformance work first published: the delivery gate
// result (lsh.review-gate-result/v1), among others.
func TestReviewProviderArtifactConformanceSchemasArePinned(t *testing.T) {
	root := filepath.Join("..", "..", "contracts", "review-integration", "v2")
	want := map[string]string{
		"schemas/gate-result.schema.json": "af11e9bb9823c8a1b42f31fa560e6c92e8762467bd920257ccfd468e6d967666",
		// issues #4223/#4226/#4453: last-event-closure publishes rejected
		// targeted-validator evidence, terminal escalation, and complete admitted
		// reviewer results before acknowledgement. Deliberate, not drift.
		"schemas/last-event-closure.schema.json": "2b51e0852df33466968fcdd6671cc9eebdbd8562ed4bb00210fae80df8dfee17",
		// issue #3894: start/v4 publishes the reviewing status continuation, so
		// transition-execution gains the start_status_execution definition it
		// references. Deliberate, not drift.
		// issue #3932: start_status_execution carries the opaque
		// repository-context row, so a foreign process cwd fails closed.
		// issues #5136/#4516: the repository-context row also admits the
		// sealed rctx3 shape.
		"schemas/transition-execution.schema.json": "7908de50cb092454bf5068b2181826a2af26b53196e7ac133e456d03f3f87f2e",
	}
	for name, expected := range want {
		payload, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256(payload)
		if actual := hex.EncodeToString(digest[:]); actual != expected {
			t.Fatalf("%s digest = %s, want %s", name, actual, expected)
		}
	}
}

// TestReviewProviderArtifactStatusV7ContractsArePinned pins the schemas issue
// #4040's fix first published: status/v7, which publishes
// eligible_untracked_inventory unconditionally at the top level, and
// capabilities-v2.5, which advertises status/v7 (design decision 5).
func TestReviewProviderArtifactStatusV7ContractsArePinned(t *testing.T) {
	root := filepath.Join("..", "..", "contracts", "review-integration", "v2")
	want := map[string]string{
		// issue #3928: the root action enum gained "collect" and "execute", the
		// v7 envelope's projection of a live transaction whose next_transition
		// is mandatory. Deliberate, not drift.
		//
		// issues #3299, #4170: a stale managed-asset digest now fails STATUS's
		// own preflight, before a START is ever offered, as a typed
		// managed_assets_outdated "stop" that carries the exact
		// candidate-preserving `lsh sync` continuation (see
		// failure.schema.json#/$defs/managed_assets_continuation). Deliberate,
		// not drift.
		// issue #3442: next_transition gained a third oneOf branch for the
		// unachievable_lens_slot stop, carrying one unachievable_lens_slots
		// entry per declared slot (lens, subject_hash, reason, and the exact
		// review.capture-unachievable --withdraw=true command), so a
		// restarted orchestrator that lost the pre-stop collect offer can
		// still recover the binding its withdraw needs. Deliberate, not drift.
		//
		// issue #4226: status/v7 documents the CompactEscalationEvidence contract
		// on terminal escalation. Deliberate, not drift.
		"schemas/status-v7.schema.json":         "b40b38504f0f0fed8c2ef4b143d477be6cbbe8f18fe11f534e23b1cafb167fd4",
		"schemas/capabilities-v2.5.schema.json": "ae3db0e483dd293a15d9af0579ff8c4b3660ece57bc6e71791db5c0d454ad7fb",
	}
	for name, expected := range want {
		payload, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256(payload)
		if actual := hex.EncodeToString(digest[:]); actual != expected {
			t.Fatalf("%s digest = %s, want %s", name, actual, expected)
		}
	}
}

// TestManagedAssetsContinuationSchemaRuleIsExercised is the RED-first proof
// for the corroborated review finding on #3299/#4170: failure.schema.json's
// if/then rule tying `continuation` to `code: managed_assets_outdated` (and
// forbidding it on every other code), and status-v9.schema.json's dedicated
// oneOf branch for the same reason code, were published without ever
// validating a real produced envelope against either rule in either
// direction. It exercises both published schemas against three shapes each:
// the real envelope a stale managed-asset digest produces (must pass), the
// same envelope with `continuation` stripped (must fail the rule), and the
// same envelope with `continuation` attached to an unrelated code/reason
// (must fail the rule).
func TestManagedAssetsContinuationSchemaRuleIsExercised(t *testing.T) {
	home, repo := reviewEnabledHome(t), initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "docs/schema-rule.md", "# Candidate\n", 0o644)
	staleManagedReviewerAssets(t, home)

	// --- failure.schema.json, exercised against the real START preflight failure ---
	var startOutput bytes.Buffer
	if err := RunReview(boundNegotiatedStartArgs(t, []string{
		"start", "--contract", ReviewIntegrationContractV2, "--cwd", repo, "--agent", "claude-code", "--consent", "granted",
	}), &startOutput); err == nil {
		t.Fatalf("stale managed assets START succeeded: %s", startOutput.String())
	}
	failureSchema := compileWholePublishedReviewSchema(t, "v2", "failure.schema.json")

	var failureDoc map[string]any
	if err := json.Unmarshal(startOutput.Bytes(), &failureDoc); err != nil {
		t.Fatal(err)
	}
	if failureDoc["code"] != "managed_assets_outdated" || failureDoc["continuation"] == nil {
		t.Fatalf("baseline stale managed assets failure = %#v", failureDoc)
	}

	// (a) the real envelope validates.
	validatePublishedReviewSchema(t, failureSchema, startOutput.Bytes())

	// (b) the same envelope with continuation removed must fail: the code
	// still claims managed_assets_outdated, and the rule requires it.
	withoutContinuation := decodeJSONObjectCopy(t, startOutput.Bytes())
	delete(withoutContinuation, "continuation")
	if err := failureSchema.Validate(withoutContinuation); err == nil {
		t.Fatal("failure.schema.json accepted a managed_assets_outdated code with no continuation")
	}

	// (c) the same continuation attached to an unrelated code must fail: the
	// rule's "else" branch forbids continuation on every other code.
	unrelatedCode := decodeJSONObjectCopy(t, startOutput.Bytes())
	unrelatedCode["code"] = "invalid_request"
	if err := failureSchema.Validate(unrelatedCode); err == nil {
		t.Fatal("failure.schema.json accepted a continuation on an unrelated failure code")
	}
	for _, command := range []string{
		"'/tmp/gentle\nai' sync --agent claude-code",
		"\"C:\\\\gentle\r-ai.exe\" sync --agent claude-code",
	} {
		multilineCommand := decodeJSONObjectCopy(t, startOutput.Bytes())
		multilineContinuation := multilineCommand["continuation"].(map[string]any)
		multilineContinuation["command"] = command
		if err := failureSchema.Validate(multilineCommand); err == nil {
			t.Fatalf("failure.schema.json accepted multiline continuation command %q", command)
		}
	}

	// --- status-v9.schema.json, exercised against the real STATUS stop transition ---
	var stopOutput bytes.Buffer
	if err := RunReview([]string{
		"status", "--cwd", repo, "--contract", ReviewIntegrationContractV2, "--agent", "claude-code", "--next-transition",
	}, &stopOutput); err != nil {
		t.Fatalf("stale managed assets STATUS: %v\n%s", err, stopOutput.String())
	}
	statusV9Schema := compileWholeNativeStatusSchema(t, "status-v9.schema.json")

	statusDoc := decodeJSONObjectCopy(t, stopOutput.Bytes())
	nextTransition, ok := statusDoc["next_transition"].(map[string]any)
	if !ok || nextTransition["kind"] != "stop" || nextTransition["reason_code"] != "managed_assets_outdated" || nextTransition["continuation"] == nil {
		t.Fatalf("baseline stale managed assets STATUS next_transition = %#v", statusDoc["next_transition"])
	}

	// (a) the real envelope validates.
	validatePublishedReviewSchema(t, statusV9Schema, stopOutput.Bytes())

	// (b) the same stop with continuation removed must fail: nothing else in
	// the oneOf admits a managed_assets_outdated stop without it.
	withoutStopContinuation := decodeJSONObjectCopy(t, stopOutput.Bytes())
	withoutTransition := decodeJSONObjectCopy(t, stopOutput.Bytes())["next_transition"].(map[string]any)
	delete(withoutTransition, "continuation")
	withoutStopContinuation["next_transition"] = withoutTransition
	if err := statusV9Schema.Validate(withoutStopContinuation); err == nil {
		t.Fatal("status-v9.schema.json accepted a managed_assets_outdated stop with no continuation")
	}

	// (c) the same continuation attached to an unrelated reason code (still a
	// stop, e.g. review_disabled) must fail both oneOf branches: the generic one
	// forbids the extra continuation property, and the dedicated one requires
	// reason_code const managed_assets_outdated.
	unrelatedReason := decodeJSONObjectCopy(t, stopOutput.Bytes())
	unrelatedTransition := decodeJSONObjectCopy(t, stopOutput.Bytes())["next_transition"].(map[string]any)
	unrelatedTransition["reason_code"] = "review_disabled"
	unrelatedReason["next_transition"] = unrelatedTransition
	if err := statusV9Schema.Validate(unrelatedReason); err == nil {
		t.Fatal("status-v9.schema.json accepted a continuation attached to an unrelated stop reason code")
	}
	for _, command := range []string{
		"'/tmp/gentle\nai' sync --agent claude-code",
		"\"C:\\\\gentle\r-ai.exe\" sync --agent claude-code",
	} {
		multilineCommand := decodeJSONObjectCopy(t, stopOutput.Bytes())
		multilineTransition := multilineCommand["next_transition"].(map[string]any)
		multilineContinuation := multilineTransition["continuation"].(map[string]any)
		multilineContinuation["command"] = command
		if err := statusV9Schema.Validate(multilineCommand); err == nil {
			t.Fatalf("status-v9.schema.json accepted multiline continuation command %q", command)
		}
	}
}

// decodeJSONObjectCopy decodes payload into a fresh map[string]any, so a
// caller can mutate one field without aliasing any other test's copy of the
// same bytes.
func decodeJSONObjectCopy(t *testing.T, payload []byte) map[string]any {
	t.Helper()
	var document map[string]any
	if err := json.Unmarshal(payload, &document); err != nil {
		t.Fatal(err)
	}
	return document
}

func TestReviewProviderArtifactSchemasAreStrictAndBound(t *testing.T) {
	root := filepath.Join("..", "..", "contracts", "review-integration", "v1", "schemas")
	tests := []struct {
		name string
		id   string
	}{
		{name: "artifact-subject.schema.json", id: "https://lsh.dev/contracts/review-integration/v1/schemas/artifact-subject.schema.json"},
		{name: "admitted-result.schema.json", id: "https://lsh.dev/contracts/review-integration/v1/schemas/admitted-result.schema.json"},
		{name: "correction-plan-request.schema.json", id: reviewtransaction.CorrectionPlanRequestSchemaID},
		{name: "result-artifact-v2.schema.json", id: "https://lsh.dev/contracts/review-integration/v1/schemas/result-artifact-v2.schema.json"},
		{name: "start-v2.schema.json", id: "https://lsh.dev/contracts/review-integration/v1/schemas/start-v2.schema.json"},
		{name: "status-v2.schema.json", id: "https://lsh.dev/contracts/review-integration/v1/schemas/status-v2.schema.json"},
		{name: "transition-execution.schema.json", id: "https://lsh.dev/contracts/review-integration/v1/schemas/transition-execution.schema.json"},
		{name: "authority-repair-assessment.schema.json", id: reviewtransaction.AuthorityRepairAssessmentSchemaID},
		{name: "repair.schema.json", id: "https://lsh.dev/contracts/review-integration/v1/schemas/repair.schema.json"},
	}
	documents := make(map[string]map[string]any, len(tests))
	for _, tt := range tests {
		payload, err := os.ReadFile(filepath.Join(root, tt.name))
		if err != nil {
			t.Fatal(err)
		}
		var schema map[string]any
		if err := json.Unmarshal(payload, &schema); err != nil {
			t.Fatal(err)
		}
		if schema["$schema"] != "https://json-schema.org/draft/2020-12/schema" || schema["$id"] != tt.id || schema["additionalProperties"] != false {
			t.Fatalf("%s header = %#v", tt.name, schema)
		}
		documents[tt.name] = schema
	}

	artifact := documents["result-artifact-v2.schema.json"]
	artifactRequired := schemaStringArray(t, artifact["required"])
	for _, field := range []string{"subject_hash", "admission_decision"} {
		if !slices.Contains(artifactRequired, field) {
			t.Fatalf("result artifact v2 omits required %q: %v", field, artifactRequired)
		}
	}
	if artifact["oneOf"] == nil {
		t.Fatal("result artifact v2 does not require exactly one provider-owned locator")
	}

	start := documents["start-v2.schema.json"]
	if !slices.Contains(schemaStringArray(t, start["required"]), "artifact_subjects") {
		t.Fatal("START v2 does not require provider-owned artifact subjects")
	}
	riskCodes := start["$defs"].(map[string]any)["risk_reason"].(map[string]any)["properties"].(map[string]any)["code"].(map[string]any)["enum"]
	codes := schemaStringArray(t, riskCodes)
	for _, code := range []string{string(reviewtransaction.RiskReasonProcessBoundary), string(reviewtransaction.RiskReasonProcessScanLimit)} {
		if !slices.Contains(codes, code) {
			t.Fatalf("START v2 rejects runtime risk reason %q: %v", code, codes)
		}
	}
	startStates := schemaStringArray(t, start["properties"].(map[string]any)["state"].(map[string]any)["enum"])
	for _, state := range []string{string(reviewtransaction.StateCorrectionRequired), string(reviewtransaction.StateValidating)} {
		if !slices.Contains(startStates, state) {
			t.Fatalf("START v2 rejects valid compact state %q: %v", state, startStates)
		}
	}

	status := documents["status-v2.schema.json"]
	transitionExecution := documents["transition-execution.schema.json"]
	transitionArtifact := transitionExecution["$defs"].(map[string]any)["transition_artifact"].(map[string]any)
	transitionRequired := schemaStringArray(t, transitionArtifact["required"])
	for _, field := range []string{"subject_hash", "admission_decision"} {
		if !slices.Contains(transitionRequired, field) {
			t.Fatalf("status v2 transition artifact omits %q: %v", field, transitionRequired)
		}
	}
	properties := transitionArtifact["properties"].(map[string]any)
	if properties["schema"].(map[string]any)["const"] != reviewResultArtifactSchema ||
		properties["admission_decision"].(map[string]any)["const"] != string(reviewtransaction.ArtifactAdmissionCompleted) {
		t.Fatalf("status v2 artifact identity = %#v", properties)
	}
	transitionInput := status["$defs"].(map[string]any)["transition_input"].(map[string]any)
	inputRules := transitionInput["allOf"].([]any)
	captureRule := inputRules[1].(map[string]any)
	captureThen := captureRule["then"].(map[string]any)
	for _, field := range []string{"artifact_subject", "candidate_diff", "changed_path_manifest"} {
		if !slices.Contains(schemaStringArray(t, captureThen["required"]), field) {
			t.Fatalf("legacy status v2 capture input omits required frozen context %q: %#v", field, captureThen)
		}
	}
	inputProperties := transitionInput["properties"].(map[string]any)
	if inputProperties["artifact_subject"].(map[string]any)["$ref"] != "artifact-subject.schema.json" ||
		inputProperties["candidate_diff"] == nil || inputProperties["base_tree"] != nil || inputProperties["candidate_tree"] != nil ||
		inputProperties["changed_path_manifest"].(map[string]any)["type"] != "array" {
		t.Fatalf("legacy status v2 capture input frozen context = %#v", inputProperties)
	}

	v2Root := filepath.Join("..", "..", "contracts", "review-integration", "v2", "schemas")
	v2Schemas := []struct {
		name string
		id   string
	}{
		{name: "artifact-subject.schema.json", id: "https://lsh.dev/contracts/review-integration/v2/schemas/artifact-subject.schema.json"},
		{name: "admitted-result.schema.json", id: "https://lsh.dev/contracts/review-integration/v2/schemas/admitted-result.schema.json"},
		{name: "start.schema.json", id: ReviewIntegrationStartSchemaIDV3},
		{name: "start-v4.schema.json", id: ReviewIntegrationStartSchemaIDV4},
		{name: "status.schema.json", id: ReviewIntegrationStatusSchemaIDV3},
		{name: "status-v4.schema.json", id: ReviewIntegrationStatusSchemaIDV4},
		{name: "status-v5.schema.json", id: ReviewIntegrationStatusSchemaIDV5},
		{name: "status-v6.schema.json", id: ReviewIntegrationStatusSchemaIDV6},
		{name: "status-v7.schema.json", id: ReviewIntegrationStatusSchemaIDV7},
		{name: "status-v8.schema.json", id: ReviewIntegrationStatusSchemaIDV8},
		{name: "status-v9.schema.json", id: ReviewIntegrationStatusSchemaIDV9},
		{name: "capabilities.schema.json", id: ReviewIntegrationCapabilitiesSchemaIDV2},
		{name: "capabilities-v2.1.schema.json", id: ReviewIntegrationCapabilitiesSchemaIDV21},
		{name: "capabilities-v2.2.schema.json", id: ReviewIntegrationCapabilitiesSchemaIDV22},
		{name: "capabilities-v2.3.schema.json", id: ReviewIntegrationCapabilitiesSchemaIDV23},
		{name: "capabilities-v2.4.schema.json", id: ReviewIntegrationCapabilitiesSchemaIDV24},
		{name: "capabilities-v2.5.schema.json", id: ReviewIntegrationCapabilitiesSchemaIDV25},
		{name: "capabilities-v2.6.schema.json", id: ReviewIntegrationCapabilitiesSchemaIDV26},
		{name: "intended-untracked-selection.schema.json", id: "https://lsh.dev/contracts/review-integration/v2/schemas/intended-untracked-selection.schema.json"},
		{name: "consent.schema.json", id: ReviewIntegrationConsentSchemaIDV2},
		{name: "consent-v3.schema.json", id: ReviewIntegrationConsentSchemaIDV3},
		{name: "failure.schema.json", id: ReviewIntegrationFailureSchemaIDV2},
		{name: "operation.schema.json", id: ReviewIntegrationOperationSchemaIDV2},
		{name: "repair.schema.json", id: ReviewIntegrationRepairSchemaIDV2},
		{name: "gate-result.schema.json", id: "https://lsh.dev/contracts/review-integration/v2/schemas/gate-result.schema.json"},
		{name: "last-event-closure.schema.json", id: "https://lsh.dev/contracts/review-integration/v2/schemas/last-event-closure.schema.json"},
	}
	v2Documents := make(map[string]map[string]any, len(v2Schemas))
	for _, tt := range v2Schemas {
		payload, err := os.ReadFile(filepath.Join(v2Root, tt.name))
		if err != nil {
			t.Fatal(err)
		}
		var schema map[string]any
		if err := json.Unmarshal(payload, &schema); err != nil {
			t.Fatal(err)
		}
		if schema["$schema"] != "https://json-schema.org/draft/2020-12/schema" || schema["$id"] != tt.id || schema["additionalProperties"] != false {
			t.Fatalf("v2 %s header = %#v", tt.name, schema)
		}
		v2Documents[tt.name] = schema
	}
	v2Input := v2Documents["status.schema.json"]["$defs"].(map[string]any)["transition_input"].(map[string]any)
	v2CaptureThen := v2Input["allOf"].([]any)[1].(map[string]any)["then"].(map[string]any)
	for _, field := range []string{"artifact_subject", "base_tree", "candidate_tree", "changed_path_manifest"} {
		if !slices.Contains(schemaStringArray(t, v2CaptureThen["required"]), field) {
			t.Fatalf("native Git status capture input omits %q: %#v", field, v2CaptureThen)
		}
	}
	v2Properties := v2Input["properties"].(map[string]any)
	if v2Properties["candidate_diff"] != nil || v2Properties["base_tree"] == nil || v2Properties["candidate_tree"] == nil {
		t.Fatalf("native Git status capture input = %#v", v2Properties)
	}
}

func TestReviewProviderArtifactV2FixturesValidate(t *testing.T) {
	root := filepath.Join("..", "..", "contracts", "review-integration", "v2", "fixtures")
	startPayload, err := os.ReadFile(filepath.Join(root, "start.fixture.json"))
	if err != nil {
		t.Fatal(err)
	}
	var start ReviewIntegrationStartResult
	if err := json.Unmarshal(startPayload, &start); err != nil {
		t.Fatal(err)
	}
	if err := start.Validate(); err != nil {
		t.Fatalf("v2 START fixture: %v", err)
	}
	startV4Payload, err := os.ReadFile(filepath.Join(root, "start-v4.fixture.json"))
	if err != nil {
		t.Fatal(err)
	}
	var startV4 ReviewIntegrationStartResult
	if err := json.Unmarshal(startV4Payload, &startV4); err != nil {
		t.Fatal(err)
	}
	if err := startV4.Validate(); err != nil {
		t.Fatalf("v4 START fixture: %v", err)
	}
	if startV4.NextTransition == nil || startV4.NextTransition.Execute == nil ||
		startV4.NextTransition.Execute.Operation != "review.status" {
		t.Fatalf("v4 START fixture continuation = %#v", startV4.NextTransition)
	}
	statusPayload, err := os.ReadFile(filepath.Join(root, "status.fixture.json"))
	if err != nil {
		t.Fatal(err)
	}
	var status ReviewTargetStatusResult
	if err := json.Unmarshal(statusPayload, &status); err != nil {
		t.Fatal(err)
	}
	if err := status.Validate(); err != nil {
		t.Fatalf("v2 STATUS fixture: %v", err)
	}
	v5StatusPayload, err := os.ReadFile(filepath.Join(root, "status-v5.fixture.json"))
	if err != nil {
		t.Fatal(err)
	}
	var v5Status ReviewTargetStatusResult
	if err := json.Unmarshal(v5StatusPayload, &v5Status); err != nil {
		t.Fatal(err)
	}
	if err := v5Status.Validate(); err != nil {
		t.Fatalf("v5 STATUS fixture: %v", err)
	}
	consentPayload, err := os.ReadFile(filepath.Join(root, "consent.fixture.json"))
	if err != nil {
		t.Fatal(err)
	}
	var consent ReviewIntegrationConsentResult
	if err := json.Unmarshal(consentPayload, &consent); err != nil {
		t.Fatal(err)
	}
	if err := consent.Validate(); err != nil {
		t.Fatalf("v2 consent fixture: %v", err)
	}
	consentV3Payload, err := os.ReadFile(filepath.Join(root, "consent-v3.fixture.json"))
	if err != nil {
		t.Fatal(err)
	}
	var consentV3 ReviewIntegrationConsentResult
	if err := json.Unmarshal(consentV3Payload, &consentV3); err != nil {
		t.Fatal(err)
	}
	if err := consentV3.Validate(); err != nil || consentV3.Agent != "claude-code" {
		t.Fatalf("v2.1 consent fixture: %#v, %v", consentV3, err)
	}
}

func schemaStringArray(t *testing.T, value any) []string {
	t.Helper()
	values, ok := value.([]any)
	if !ok {
		t.Fatalf("schema value is not an array: %#v", value)
	}
	result := make([]string, len(values))
	for index, value := range values {
		text, ok := value.(string)
		if !ok {
			t.Fatalf("schema array value is not a string: %#v", value)
		}
		result[index] = text
	}
	return result
}
