package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime/debug"
	"slices"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
	jsonschema "github.com/santhosh-tekuri/jsonschema/v6"
)

const capabilityFixtureExecutable = "gentle-ai capability fixture\n"

func TestReviewCapabilitiesV23ArtifactRemainsReadable(t *testing.T) {
	fixture, err := os.ReadFile(filepath.Join("..", "..", "contracts", "review-integration", "v2", "fixtures", "capabilities-v2.3.fixture.json"))
	if err != nil {
		t.Fatal(err)
	}
	var got ReviewCapabilitiesResult
	if err := json.Unmarshal(fixture, &got); err != nil {
		t.Fatal(err)
	}
	if got.Bootstrap == nil || strings.Contains(got.Bootstrap.Command, " --agent ") {
		t.Fatalf("v2.3 capability bootstrap must not declare an unavailable runtime identity: %#v", got.Bootstrap)
	}
	if got.Schema != ReviewIntegrationCapabilitiesSchemaV23 || got.Protocol != (ReviewCapabilitiesProtocol{Major: 2, Minor: 3}) ||
		got.Bootstrap == nil || got.Bootstrap.Command != reviewNextTransitionRefreshCommand {
		t.Fatalf("v2.3 capabilities artifact surface = %#v", got)
	}
	if !slices.Contains(got.Schemas, ReviewIntegrationStartSchemaV4) || slices.Contains(got.Schemas, ReviewIntegrationStartSchemaV3) {
		t.Fatalf("v2.3 capabilities must advertise start/v4 instead of start/v3: %v", got.Schemas)
	}
	schema := validateReviewCapabilitiesSchema(t, "capabilities-v2.3.schema.json", ReviewIntegrationCapabilitiesSchemaIDV23, fixture)
	var malformed map[string]any
	if err := json.Unmarshal(fixture, &malformed); err != nil {
		t.Fatal(err)
	}
	features := malformed["features"].(map[string]any)
	optional := features["optional"].([]any)
	optional[0].(map[string]any)["requires"] = []any{"unknown_required_feature"}
	if err := schema.Validate(malformed); err == nil {
		t.Fatal("v2.3 schema accepted an unknown required feature")
	}
}

// TestReviewCapabilitiesV26AdvertisementIsCurrent pins the additive v2.6
// surface that advertises provider-owned OpenCode lens tasks through status/v8.
func TestReviewCapabilitiesV26AdvertisementIsCurrent(t *testing.T) {
	var output bytes.Buffer
	if err := RunReview([]string{"capabilities", "--contract", ReviewIntegrationContractV2}, &output); err != nil {
		t.Fatal(err)
	}
	var got ReviewCapabilitiesResult
	if err := json.Unmarshal(output.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Schema != ReviewIntegrationCapabilitiesSchemaV26 || got.Protocol != (ReviewCapabilitiesProtocol{Major: 2, Minor: 6}) ||
		!slices.Contains(got.Schemas, ReviewIntegrationStatusSchemaV5) || !slices.Contains(got.Schemas, ReviewIntegrationStatusSchemaV6) ||
		!slices.Contains(got.Schemas, ReviewIntegrationStatusSchemaV7) || !slices.Contains(got.Schemas, ReviewIntegrationStatusSchemaV8) ||
		!slices.Contains(got.Schemas, "gentle-ai.review-intended-untracked-selection/v1") || !slices.Contains(got.Schemas, ReviewIntegrationStartSchema) || !slices.Contains(got.Schemas, ReviewIntegrationConsentSchemaV3) ||
		slices.Contains(got.Schemas, ReviewIntegrationCapabilitiesSchemaV23) || slices.Contains(got.Schemas, ReviewIntegrationCapabilitiesSchemaV24) || slices.Contains(got.Schemas, ReviewIntegrationCapabilitiesSchemaV25) {
		t.Fatalf("current v2 capabilities advertisement = %#v", got)
	}
	validateReviewCapabilitiesSchema(t, "capabilities-v2.6.schema.json", ReviewIntegrationCapabilitiesSchemaIDV26, output.Bytes())
}

// Legacy v1 is unsupported: capabilities v2.6 no longer announces it -- no
// legacy_v1_target_scoped_read_only mandatory feature, modes is only
// compact-v2, and there is no legacy_window. Negotiating v1 is refused.
func TestReviewCapabilitiesV26DoesNotAnnounceLegacyV1(t *testing.T) {
	var output bytes.Buffer
	if err := RunReview([]string{"capabilities", "--contract", ReviewIntegrationContractV2}, &output); err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := json.Unmarshal(output.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	compatibility, _ := raw["compatibility"].(map[string]any)
	if _, present := compatibility["legacy_window"]; present {
		t.Fatalf("v2.6 still announces legacy_window: %#v", compatibility)
	}
	if !reflect.DeepEqual(compatibility["modes"], []any{"compact-v2"}) {
		t.Fatalf("v2.6 modes = %#v, want [compact-v2]", compatibility["modes"])
	}
	var got ReviewCapabilitiesResult
	if err := json.Unmarshal(output.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	for _, feature := range append(append([]ReviewCapabilityFeature{}, got.Features.Mandatory...), got.Features.Optional...) {
		if feature.Name == "legacy_v1_target_scoped_read_only" {
			t.Fatalf("v2.6 still announces %s", feature.Name)
		}
	}
	if len(got.Features.Mandatory) != 6 {
		t.Fatalf("v2.6 mandatory features = %#v", got.Features.Mandatory)
	}
	if strings.Contains(output.String(), "legacy-v1") || strings.Contains(output.String(), "legacy_v1") {
		t.Fatalf("v2.6 output mentions legacy v1:\n%s", output.String())
	}
	if err := got.Validate(); err != nil {
		t.Fatal(err)
	}
	schema := validateReviewCapabilitiesSchema(t, "capabilities-v2.6.schema.json", ReviewIntegrationCapabilitiesSchemaIDV26, output.Bytes())
	// The published v2.6 schema, corrected in place, no longer admits the
	// legacy announcement either.
	compatibility["legacy_window"] = map[string]any{"mode": "legacy-v1", "state": "active", "read_only": true, "deprecation_started": true, "removal": "not-scheduled", "minimum_compatibility_releases": 1}
	if err := schema.Validate(raw); err == nil {
		t.Fatal("capabilities v2.6 schema accepted a legacy_window")
	}
	delete(compatibility, "legacy_window")
	compatibility["modes"] = []any{"compact-v2", "legacy-v1"}
	if err := schema.Validate(raw); err == nil {
		t.Fatal("capabilities v2.6 schema accepted the legacy-v1 mode")
	}

	var v1 bytes.Buffer
	if err := RunReview([]string{"capabilities", "--contract", "gentle-ai.review-integration/v1"}, &v1); err == nil || decodeReviewIntegrationFailure(t, v1.Bytes()).Code != "unsupported_contract" {
		t.Fatalf("v1 capabilities error = %v, want an unsupported_contract envelope:\n%s", err, v1.String())
	}
	if err := RunReviewCapabilities([]string{"--contract", "gentle-ai.review-integration/v1"}, io.Discard); err == nil || !strings.Contains(err.Error(), "--contract "+ReviewIntegrationContractV2) {
		t.Fatalf("v1 capabilities error = %v, want a refusal naming v2", err)
	}
}

func TestReviewCapabilitiesV22ArtifactRemainsReadable(t *testing.T) {
	fixture, err := os.ReadFile(filepath.Join("..", "..", "contracts", "review-integration", "v2", "fixtures", "capabilities-v2.2.fixture.json"))
	if err != nil {
		t.Fatal(err)
	}
	var identity struct {
		Schema   string                     `json:"schema"`
		Protocol ReviewCapabilitiesProtocol `json:"protocol"`
	}
	if err := json.Unmarshal(fixture, &identity); err != nil {
		t.Fatal(err)
	}
	if identity.Schema != ReviewIntegrationCapabilitiesSchemaV22 || identity.Protocol != (ReviewCapabilitiesProtocol{Major: 2, Minor: 2}) {
		t.Fatalf("v2.2 capabilities identity = %#v", identity)
	}
	validateReviewCapabilitiesSchema(t, "capabilities-v2.2.schema.json", ReviewIntegrationCapabilitiesSchemaIDV22, fixture)
}

func TestReviewCapabilitiesV21ArtifactRemainsReadable(t *testing.T) {
	fixture, err := os.ReadFile(filepath.Join("..", "..", "contracts", "review-integration", "v2", "fixtures", "capabilities-v2.1.fixture.json"))
	if err != nil {
		t.Fatal(err)
	}
	var identity struct {
		Schema   string                     `json:"schema"`
		Protocol ReviewCapabilitiesProtocol `json:"protocol"`
	}
	if err := json.Unmarshal(fixture, &identity); err != nil {
		t.Fatal(err)
	}
	if identity.Schema != ReviewIntegrationCapabilitiesSchemaV21 || identity.Protocol != (ReviewCapabilitiesProtocol{Major: 2, Minor: 1}) {
		t.Fatalf("v2.1 capabilities identity = %#v", identity)
	}
	validateReviewCapabilitiesSchema(t, "capabilities-v2.1.schema.json", ReviewIntegrationCapabilitiesSchemaIDV21, fixture)
}

func validateReviewCapabilitiesSchema(t *testing.T, name, id string, fixture []byte) *jsonschema.Schema {
	t.Helper()
	root := filepath.Join("..", "..", "contracts", "review-integration")
	v14, err := os.ReadFile(filepath.Join(root, "v1", "schemas", "capabilities-v1.4.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	v23, err := os.ReadFile(filepath.Join(root, "v2", "schemas", "capabilities-v2.3.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	capabilities, err := os.ReadFile(filepath.Join(root, "v2", "schemas", name))
	if err != nil {
		t.Fatal(err)
	}
	compiler := jsonschema.NewCompiler()
	for uri, payload := range map[string][]byte{
		"https://gentle-ai.dev/contracts/review-integration/v1/schemas/capabilities-v1.4.schema.json": v14,
		"https://gentle-ai.dev/contracts/review-integration/v2/schemas/capabilities-v2.3.schema.json": v23,
		id: capabilities,
	} {
		var document any
		if err := json.Unmarshal(payload, &document); err != nil {
			t.Fatal(err)
		}
		if err := compiler.AddResource(uri, document); err != nil {
			t.Fatal(err)
		}
	}
	schema, err := compiler.Compile(id)
	if err != nil {
		t.Fatal(err)
	}
	var document any
	if err := json.Unmarshal(fixture, &document); err != nil {
		t.Fatal(err)
	}
	if err := schema.Validate(document); err != nil {
		t.Fatalf("%s rejected fixture: %v", name, err)
	}
	return schema
}

func TestReviewCapabilitiesContractValidationIsExactAndReadOnly(t *testing.T) {
	tests := []struct {
		name     string
		contract string
		wantErr  bool
	}{
		{name: "native Git", contract: ReviewIntegrationContractV2},
		{name: "retired v1", contract: "gentle-ai.review-integration/v1", wantErr: true},
		{name: "empty", contract: "", wantErr: true},
		{name: "future major", contract: "gentle-ai.review-integration/v3", wantErr: true},
		{name: "surrounding whitespace", contract: " " + ReviewIntegrationContractV2, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := validateReviewIntegrationContract(tt.contract); (err != nil) != tt.wantErr {
				t.Fatalf("validateReviewIntegrationContract(%q) error = %v, wantErr %t", tt.contract, err, tt.wantErr)
			}
		})
	}
	outside := t.TempDir()
	var output bytes.Buffer
	err := RunReview([]string{"capabilities", "--contract", ReviewIntegrationContractV2}, &output)
	if err != nil {
		t.Fatal(err)
	}
	var nativeGit ReviewCapabilitiesResult
	if err := json.Unmarshal(output.Bytes(), &nativeGit); err != nil || nativeGit.Contract != ReviewIntegrationContractV2 || nativeGit.Schema != ReviewIntegrationCapabilitiesSchemaV26 {
		t.Fatalf("native Git capabilities = %#v, %v", nativeGit, err)
	}
	entries, readErr := os.ReadDir(outside)
	if readErr != nil || len(entries) != 0 {
		t.Fatalf("unsupported capability request mutated directory: %v, %v", entries, readErr)
	}
}

func TestReviewCapabilitiesAdvertisesOnlyNativeSurface(t *testing.T) {
	executable := filepath.Join(t.TempDir(), "gentle-ai-fixture")
	if err := os.WriteFile(executable, []byte(capabilityFixtureExecutable), 0o755); err != nil {
		t.Fatal(err)
	}
	restore := stubReviewCapabilityIdentity(t, executable)
	defer restore()
	var output bytes.Buffer
	if err := RunReviewCapabilities([]string{"--contract", ReviewIntegrationContractV2}, &output); err != nil {
		t.Fatal(err)
	}
	var result ReviewCapabilitiesResult
	if err := json.Unmarshal(output.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	wantOperations := []string{
		"review.capabilities", "review.repair", "review.start", "review.status", "review.validate",
	}
	wantGates := []string{"post-apply", "pre-commit", "pre-push", "pre-pr", "release"}
	wantProjections := []string{"staged", "workspace"}
	if !slices.Equal(result.Operations, wantOperations) || !slices.Equal(result.Gates, wantGates) || !slices.Equal(result.Projections, wantProjections) {
		t.Fatalf("capability surface = operations %v gates %v projections %v", result.Operations, result.Gates, result.Projections)
	}
	if !slices.Contains(result.Schemas, reviewResultArtifactSchema) || !slices.Contains(result.Schemas, ReviewIntegrationOperationSchemaV2) || !slices.Contains(result.Schemas, ReviewIntegrationStartSchema) || !slices.Contains(result.Schemas, ReviewIntegrationStatusSchemaV5) || !slices.Contains(result.Schemas, ReviewIntegrationProjectionSchema) || !slices.Contains(result.Schemas, ReviewIntegrationRepairSchemaV2) || !slices.Contains(result.Schemas, reviewtransaction.AuthorityRepairAssessmentSchema) {
		t.Fatalf("capability schemas do not advertise the negotiated provider surface: %v", result.Schemas)
	}
	if result.Bootstrap == nil || result.Bootstrap.Command != "gentle-ai review status --cwd <repo> --contract gentle-ai.review-integration/v2 --next-transition" ||
		result.Bootstrap.RequiredFeature != "native_next_transition" || result.Bootstrap.UnsupportedOutcome != "unsupported-capability" || !result.Bootstrap.ParentOnly ||
		len(result.Bootstrap.TargetSelectorVariants) != 4 {
		t.Fatalf("capability bootstrap = %#v", result.Bootstrap)
	}
	if slices.Contains(result.Operations, "review.capture_result") {
		t.Fatal("headless capture-result was advertised as a negotiated repository operation")
	}
	if result.Executable.Evidence != "self-reported" || result.Executable.Verification != "compare-with-published-manifest" || result.Executable.SHA256 != "sha256:dcc846103b16d365eaeeb9d7f289c23fc4f2897f23def1cb3fe7f05557b64705" {
		t.Fatalf("executable identity = %#v", result.Executable)
	}
	var document any
	if err := json.Unmarshal(output.Bytes(), &document); err != nil {
		t.Fatal(err)
	}
	forbidden := map[string]struct{}{"model": {}, "provider": {}, "profile": {}, "cwd": {}, "repository": {}, "store_path": {}, "executable_path": {}}
	if field := findCapabilityForbiddenField(document, forbidden); field != "" {
		t.Fatalf("capabilities exposed forbidden field %q", field)
	}
}

func stubReviewCapabilityIdentity(t *testing.T, executable string) func() {
	t.Helper()
	previousVersion := AppVersion
	previousExecutable := reviewCapabilitiesExecutablePath
	previousBuildInfo := reviewCapabilitiesBuildInfoReader
	AppVersion = "2.1.7-test"
	reviewCapabilitiesExecutablePath = func() (string, error) { return executable, nil }
	reviewCapabilitiesBuildInfoReader = func() (*debug.BuildInfo, bool) {
		return &debug.BuildInfo{
			GoVersion: "go1.25.10",
			Main:      debug.Module{Path: "github.com/gentleman-programming/gentle-ai/v3", Version: "v2.1.7"},
			Settings: []debug.BuildSetting{
				{Key: "vcs", Value: "git"},
				{Key: "vcs.revision", Value: "0123456789abcdef0123456789abcdef01234567"},
				{Key: "vcs.time", Value: "2026-07-15T18:00:00Z"},
				{Key: "vcs.modified", Value: "false"},
			},
		}, true
	}
	return func() {
		AppVersion = previousVersion
		reviewCapabilitiesExecutablePath = previousExecutable
		reviewCapabilitiesBuildInfoReader = previousBuildInfo
	}
}

func findCapabilityForbiddenField(value any, forbidden map[string]struct{}) string {
	switch typed := value.(type) {
	case map[string]any:
		for key, child := range typed {
			if _, found := forbidden[strings.ToLower(key)]; found {
				return key
			}
			if found := findCapabilityForbiddenField(child, forbidden); found != "" {
				return found
			}
		}
	case []any:
		for _, child := range typed {
			if found := findCapabilityForbiddenField(child, forbidden); found != "" {
				return found
			}
		}
	}
	return ""
}

func TestReviewCapabilitiesFeatureRequirementsAreExplicit(t *testing.T) {
	executable := filepath.Join(t.TempDir(), "gentle-ai-fixture")
	if err := os.WriteFile(executable, []byte(capabilityFixtureExecutable), 0o755); err != nil {
		t.Fatal(err)
	}
	restore := stubReviewCapabilityIdentity(t, executable)
	defer restore()
	result, err := buildReviewCapabilities()
	if err != nil {
		t.Fatal(err)
	}
	wantMandatory := []ReviewCapabilityFeature{
		{Name: "compact_v2_authority", Supported: true, Requires: []string{}},
		{Name: "immutable_snapshot", Supported: true, Requires: []string{}},
		{Name: "repository_independent_capabilities", Supported: true, Requires: []string{}},
		{Name: "restart_safe_projection", Supported: true, Requires: []string{"target_scoped_status"}},
		{Name: "target_scoped_status", Supported: true, Requires: []string{"repository_independent_capabilities"}},
		{Name: "uniform_failure_envelope", Supported: true, Requires: []string{"repository_independent_capabilities"}},
	}
	wantOptional := []ReviewCapabilityFeature{
		{Name: "base_ref_workspace_overlay", Supported: true, Requires: []string{"immutable_snapshot", "restart_safe_projection"}},
		{Name: "bounded_process_waits", Supported: true, Requires: []string{"uniform_failure_envelope"}},
		{Name: "classified_authority_repair", Supported: true, Requires: []string{"native_next_transition", "uniform_failure_envelope"}},
		{Name: "native_frozen_candidate_context", Supported: true, Requires: []string{"immutable_snapshot"}},
		{Name: "native_low_risk_verification", Supported: true, Requires: []string{"compact_v2_authority"}},
		{Name: "native_next_transition", Supported: true, Requires: []string{"target_scoped_status"}},
		{Name: "opaque_repository_context", Supported: true, Requires: []string{"compact_v2_authority", "native_next_transition"}},
		{Name: "provider_artifact_admission", Supported: true, Requires: []string{"compact_v2_authority", "native_frozen_candidate_context", "opaque_repository_context"}},
		{Name: "provider_targeted_validation_request", Supported: true, Requires: []string{"compact_v2_authority", "native_next_transition"}},
		{Name: "recovered_correction_evidence", Supported: true, Requires: []string{"compact_v2_authority", "provider_targeted_validation_request"}},
		{Name: "risk_reasons", Supported: true, Requires: []string{"repository_independent_capabilities"}},
		{Name: "scope_change_diagnostics", Supported: true, Requires: []string{"uniform_failure_envelope"}},
		{Name: "start_agent_escalation", Supported: true, Requires: []string{"risk_reasons"}},
		{Name: "start_lens_selection", Supported: true, Requires: []string{"start_options_preflight"}},
		{Name: "start_options_preflight", Supported: true, Requires: []string{"native_next_transition", "start_agent_escalation", "start_request_context"}},
		{Name: "start_request_context", Supported: true, Requires: []string{"compact_v2_authority"}},
		{Name: "validating_result_reopen", Supported: true, Requires: []string{"compact_v2_authority", "provider_artifact_admission"}},
		{Name: "provider_bound_native_git_context", Supported: true, Requires: []string{"native_frozen_candidate_context", "opaque_repository_context", "provider_artifact_admission"}},
		{Name: "provider_submission_descriptors", Supported: true, Requires: []string{"native_next_transition", "opaque_repository_context", "provider_targeted_validation_request"}},
	}
	if !reflect.DeepEqual(result.Features.Mandatory, wantMandatory) || !reflect.DeepEqual(result.Features.Optional, wantOptional) {
		t.Fatalf("feature requirements = %#v", result.Features)
	}
	result.Features.Optional = result.Features.Optional[3:4]
	if err := result.Validate(); err == nil {
		t.Fatal("capabilities accepted an incomplete optional feature surface")
	}
}

func TestReviewIntegrationDocumentationMatchesRuntimeContract(t *testing.T) {
	payload, err := os.ReadFile(filepath.Join("..", "..", "docs", "review-integration.md"))
	if err != nil {
		t.Fatal(err)
	}
	document := string(payload)
	for _, required := range []string{
		"`stop`", "`legacy_v1_read_only`", "`mutation_outcome`", "`not_started`", "`unknown`", "`committed`",
		"retry and replay disabled", "Historical `ordinary_4r` legacy status omits `frozen`",
		"START, BIND-SDD, invalidation, and direct append",
		"`native_frozen_candidate_context`", "`base_tree`", "`candidate_tree`", "`changed_path_manifest`",
		"`opaque_repository_context`", "`provider_targeted_validation_request`",
		"`provider_artifact_admission`", "`validating_result_reopen`", "`recovered_correction_evidence`",
		"`artifact_subjects`", "`subject_hash`", "`admission_decision: completed`",
		"`native_low_risk_verification`", "`selected_lenses: []`", "`receipt_scope_changed`",
		"25-second aggregate budget", "120-second budget", "180-second budget", "one-second wait delay",
		"Persistent compact `LOCK` JSON is advisory diagnostics", "`context.scope_change`", "`review.recover`",
	} {
		if !strings.Contains(document, required) {
			t.Fatalf("review integration documentation is missing %q", required)
		}
	}
	for _, stale := range []string{"five strict JSON Schemas", "nine strict JSON Schemas", "ten strict JSON Schemas", "sixteen strict JSON Schemas", "eighteen strict JSON Schemas", "twenty strict JSON Schemas", "twenty-two strict JSON Schemas", "eleven deterministic conformance fixtures", "eighteen deterministic conformance fixtures", "nineteen deterministic conformance fixtures", "twenty-one deterministic conformance fixtures", "twenty-four deterministic conformance fixtures", "twenty-six deterministic conformance fixtures"} {
		if strings.Contains(document, stale) {
			t.Fatalf("review integration documentation retains stale claim %q", stale)
		}
	}
}

func TestReviewIntegrationDocumentationMatchesPublishedArtifactInventory(t *testing.T) {
	document := readReviewIntegrationDoc(t)
	for _, inventory := range []struct {
		directory string
		claim     string
	}{
		{directory: "schemas", claim: "strict JSON Schemas"},
		{directory: "fixtures", claim: "deterministic conformance fixtures"},
	} {
		path := filepath.Join("..", "..", "contracts", "review-integration", "v1", inventory.directory)
		entries, err := os.ReadDir(path)
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		for _, entry := range entries {
			if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
				t.Fatalf("published %s inventory contains unexpected entry %q", inventory.directory, entry.Name())
			}
			count++
		}
		want := fmt.Sprintf("%d %s", count, inventory.claim)
		if !strings.Contains(document, want) {
			t.Fatalf("review integration documentation is missing published inventory claim %q", want)
		}
	}
}
