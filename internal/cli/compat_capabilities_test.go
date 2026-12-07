package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// compatCapabilityExecutableContent is the byte content of the fake
// executable whose digest the capabilities advertisement self-reports.
const compatCapabilityExecutableContent = "lsh capability fixture\n"

// compatCapabilityExecutableSHA256 is the SHA-256 of
// compatCapabilityExecutableContent.
const compatCapabilityExecutableSHA256 = "791761388a9a3359bda389087bde52a99c00d1b192c2dc1778d9a4a94548fb50"

// compatStartInputFeatures are the optional START inputs callers detect.
var compatStartInputFeatures = []ReviewCapabilityFeature{
	{Name: "start_agent_escalation", Supported: true, Requires: []string{"risk_reasons"}},
	{Name: "start_request_context", Supported: true, Requires: []string{"compact_v2_authority"}},
}

// compatStartPreflightFeature advertises the STATUS preflight of START options.
var compatStartPreflightFeature = ReviewCapabilityFeature{
	Name:      "start_options_preflight",
	Supported: true,
	Requires:  []string{"native_next_transition", "start_agent_escalation", "start_request_context"},
}

// compatStartLensSelectionFeature advertises caller-selected lenses.
var compatStartLensSelectionFeature = ReviewCapabilityFeature{
	Name:      "start_lens_selection",
	Supported: true,
	Requires:  []string{"start_options_preflight"},
}

// compatValidateCapabilitiesSchema compiles one published capabilities schema
// (with the two schemas every capabilities schema may reference) and requires
// the fixture to validate. It uses the default regexp engine on purpose.
func compatValidateCapabilitiesSchema(t *testing.T, name, id string, fixture []byte) *jsonschema.Schema {
	t.Helper()
	type resource struct {
		path string
		url  string
	}
	resources := []resource{
		{path: compatContractPath("v1", "schemas", "capabilities-v1.4.schema.json"), url: compatContractURL("v1", "capabilities-v1.4.schema.json")},
	}
	const v23 = "capabilities-v2.3.schema.json"
	if name != v23 {
		resources = append(resources, resource{path: compatContractPath("v2", "schemas", v23), url: compatContractURL("v2", v23)})
	}
	resources = append(resources, resource{path: compatContractPath("v2", "schemas", name), url: id})

	compiler := jsonschema.NewCompiler()
	for _, res := range resources {
		raw, err := os.ReadFile(res.path)
		if err != nil {
			t.Fatalf("read %s: %v", res.path, err)
		}
		var document any
		if err := json.Unmarshal(raw, &document); err != nil {
			t.Fatalf("decode %s: %v", res.path, err)
		}
		if err := compiler.AddResource(res.url, document); err != nil {
			t.Fatalf("add schema resource %s: %v", res.url, err)
		}
	}
	schema, err := compiler.Compile(id)
	if err != nil {
		t.Fatalf("compile %s: %v", id, err)
	}
	var instance any
	if err := json.Unmarshal(fixture, &instance); err != nil {
		t.Fatalf("decode %s fixture: %v", name, err)
	}
	if err := schema.Validate(instance); err != nil {
		t.Fatalf("%s rejected fixture: %v", name, err)
	}
	return schema
}

// compatStubCapabilityIdentity pins the self-reported build and executable
// identity for the duration of the test.
func compatStubCapabilityIdentity(t *testing.T, executable string) {
	t.Helper()
	savedVersion := AppVersion
	savedPath := reviewCapabilitiesExecutablePath
	savedBuildInfo := reviewCapabilitiesBuildInfoReader
	t.Cleanup(func() {
		AppVersion = savedVersion
		reviewCapabilitiesExecutablePath = savedPath
		reviewCapabilitiesBuildInfoReader = savedBuildInfo
	})
	AppVersion = "2.1.7-test"
	reviewCapabilitiesExecutablePath = func() (string, error) { return executable, nil }
	reviewCapabilitiesBuildInfoReader = func() (*debug.BuildInfo, bool) {
		return &debug.BuildInfo{
			GoVersion: "go1.25.10",
			Main: debug.Module{
				Path:    "github.com/gentleman-programming/gentle-ai/v3",
				Version: "v2.1.7",
			},
			Settings: []debug.BuildSetting{
				{Key: "vcs", Value: "git"},
				{Key: "vcs.revision", Value: "0123456789abcdef0123456789abcdef01234567"},
				{Key: "vcs.time", Value: "2026-07-15T18:00:00Z"},
				{Key: "vcs.modified", Value: "false"},
			},
		}, true
	}
}

// compatWriteCapabilityExecutable writes the fixture executable and stubs the
// capability identity to point at it.
func compatWriteCapabilityExecutable(t *testing.T) {
	t.Helper()
	executable := filepath.Join(t.TempDir(), "lsh-fixture")
	if err := os.WriteFile(executable, []byte(compatCapabilityExecutableContent), 0o755); err != nil {
		t.Fatalf("write capability executable: %v", err)
	}
	compatStubCapabilityIdentity(t, executable)
}

// findCapabilityForbiddenField walks a decoded JSON value and returns the
// first object key (as written) whose lowercase form is forbidden, or "".
func findCapabilityForbiddenField(value any, forbidden map[string]struct{}) string {
	switch typed := value.(type) {
	case map[string]any:
		for key, child := range typed {
			if _, banned := forbidden[strings.ToLower(key)]; banned {
				return key
			}
			if found := findCapabilityForbiddenField(child, forbidden); found != "" {
				return found
			}
		}
	case []any:
		for _, element := range typed {
			if found := findCapabilityForbiddenField(element, forbidden); found != "" {
				return found
			}
		}
	}
	return ""
}

// compatRunCapabilities runs the negotiated capabilities command and returns
// its output bytes.
func compatRunCapabilities(t *testing.T) []byte {
	t.Helper()
	var stdout bytes.Buffer
	if err := RunReview([]string{"capabilities", "--contract", ReviewIntegrationContractV2}, &stdout); err != nil {
		t.Fatalf("review capabilities: %v\n%s", err, stdout.String())
	}
	return stdout.Bytes()
}

func compatReadContract(t *testing.T, version string, parts ...string) []byte {
	t.Helper()
	path := compatContractPath(version, parts...)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return raw
}

func compatObject(t *testing.T, value any, what string) map[string]any {
	t.Helper()
	object, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("%s is not a JSON object: %#v", what, value)
	}
	return object
}

func compatArray(t *testing.T, value any, what string) []any {
	t.Helper()
	array, ok := value.([]any)
	if !ok {
		t.Fatalf("%s is not a JSON array: %#v", what, value)
	}
	return array
}

func TestReviewCapabilitiesV23ArtifactRemainsReadable(t *testing.T) {
	fixture := compatReadContract(t, "v2", "fixtures", "capabilities-v2.3.fixture.json")
	var result ReviewCapabilitiesResult
	if err := json.Unmarshal(fixture, &result); err != nil {
		t.Fatalf("decode v2.3 capabilities fixture: %v", err)
	}
	if result.Bootstrap == nil {
		t.Fatal("v2.3 fixture has no bootstrap")
	}
	if strings.Contains(result.Bootstrap.Command, " --agent ") {
		t.Fatalf("v2.3 bootstrap command names an agent: %q", result.Bootstrap.Command)
	}
	if result.Schema != ReviewIntegrationCapabilitiesSchemaV23 {
		t.Fatalf("schema = %q, want %q", result.Schema, ReviewIntegrationCapabilitiesSchemaV23)
	}
	if result.Protocol != (ReviewCapabilitiesProtocol{Major: 2, Minor: 3}) {
		t.Fatalf("protocol = %+v, want 2.3", result.Protocol)
	}
	if result.Bootstrap.Command != reviewNextTransitionRefreshCommand {
		t.Fatalf("bootstrap command = %q, want %q", result.Bootstrap.Command, reviewNextTransitionRefreshCommand)
	}
	if !slices.Contains(result.Schemas, "lsh.review-integration.start/v4") {
		t.Fatalf("v2.3 schemas omit start/v4: %v", result.Schemas)
	}
	if slices.Contains(result.Schemas, "lsh.review-integration.start/v3") {
		t.Fatalf("v2.3 schemas still list start/v3: %v", result.Schemas)
	}

	schema := compatValidateCapabilitiesSchema(t, "capabilities-v2.3.schema.json", ReviewIntegrationCapabilitiesSchemaIDV23, fixture)

	var document map[string]any
	if err := json.Unmarshal(fixture, &document); err != nil {
		t.Fatalf("decode v2.3 fixture as object: %v", err)
	}
	features := compatObject(t, document["features"], "features")
	optional := compatArray(t, features["optional"], "features.optional")
	first := compatObject(t, optional[0], "features.optional[0]")
	first["requires"] = []any{"unknown_required_feature"}
	if err := schema.Validate(document); err == nil {
		t.Fatal("v2.3 schema accepted an unknown required feature")
	}
}

func TestReviewCapabilitiesV26AdvertisementIsCurrent(t *testing.T) {
	output := compatRunCapabilities(t)
	var result ReviewCapabilitiesResult
	if err := json.Unmarshal(output, &result); err != nil {
		t.Fatalf("decode capabilities: %v", err)
	}
	if result.Schema != ReviewIntegrationCapabilitiesSchemaV26 {
		t.Fatalf("schema = %q, want %q", result.Schema, ReviewIntegrationCapabilitiesSchemaV26)
	}
	if result.Protocol != (ReviewCapabilitiesProtocol{Major: 2, Minor: 6}) {
		t.Fatalf("protocol = %+v, want 2.6", result.Protocol)
	}
	for _, want := range []string{
		"lsh.review-integration.status/v5",
		"lsh.review-integration.status/v6",
		"lsh.review-integration.status/v7",
		"lsh.review-integration.status/v8",
		"lsh.review-intended-untracked-selection/v1",
		"lsh.review-integration.start/v4",
		"lsh.review-integration.consent/v3",
	} {
		if !slices.Contains(result.Schemas, want) {
			t.Fatalf("capabilities schemas omit %q: %v", want, result.Schemas)
		}
	}
	for _, stale := range []string{
		ReviewIntegrationCapabilitiesSchemaV23,
		ReviewIntegrationCapabilitiesSchemaV24,
		ReviewIntegrationCapabilitiesSchemaV25,
	} {
		if slices.Contains(result.Schemas, stale) {
			t.Fatalf("capabilities schemas still list %q", stale)
		}
	}
	compatValidateCapabilitiesSchema(t, "capabilities-v2.6.schema.json", ReviewIntegrationCapabilitiesSchemaIDV26, output)
}

func TestReviewCapabilitiesV26DoesNotAnnounceLegacyV1(t *testing.T) {
	output := compatRunCapabilities(t)
	var raw map[string]any
	if err := json.Unmarshal(output, &raw); err != nil {
		t.Fatalf("decode capabilities as object: %v", err)
	}
	compatibility := compatObject(t, raw["compatibility"], "compatibility")
	if _, present := compatibility["legacy_window"]; present {
		t.Fatal("compatibility still announces a legacy window")
	}
	if !reflect.DeepEqual(compatibility["modes"], []any{"compact-v2"}) {
		t.Fatalf("compatibility.modes = %#v, want [compact-v2]", compatibility["modes"])
	}

	var result ReviewCapabilitiesResult
	if err := json.Unmarshal(output, &result); err != nil {
		t.Fatalf("decode capabilities: %v", err)
	}
	for _, feature := range append(slices.Clone(result.Features.Mandatory), result.Features.Optional...) {
		if feature.Name == "legacy_v1_target_scoped_read_only" {
			t.Fatal("capabilities still announce legacy_v1_target_scoped_read_only")
		}
	}
	if got := len(result.Features.Mandatory); got != 6 {
		t.Fatalf("mandatory feature count = %d, want 6", got)
	}
	for _, needle := range []string{"legacy-v1", "legacy_v1"} {
		if bytes.Contains(output, []byte(needle)) {
			t.Fatalf("capabilities output mentions %q", needle)
		}
	}
	if err := result.Validate(); err != nil {
		t.Fatalf("capabilities Validate: %v", err)
	}

	schema := compatValidateCapabilitiesSchema(t, "capabilities-v2.6.schema.json", ReviewIntegrationCapabilitiesSchemaIDV26, output)

	compatibility["legacy_window"] = map[string]any{
		"mode":                           "legacy-v1",
		"state":                          "active",
		"read_only":                      true,
		"deprecation_started":            true,
		"removal":                        "not-scheduled",
		"minimum_compatibility_releases": 1,
	}
	if err := schema.Validate(raw); err == nil {
		t.Fatal("v2.6 schema accepted a legacy window")
	}
	delete(compatibility, "legacy_window")
	compatibility["modes"] = []any{"compact-v2", "legacy-v1"}
	if err := schema.Validate(raw); err == nil {
		t.Fatal("v2.6 schema accepted the legacy-v1 mode")
	}

	var refused bytes.Buffer
	err := RunReview([]string{"capabilities", "--contract", "lsh.review-integration/v1"}, &refused)
	if err == nil {
		t.Fatal("review capabilities negotiated the retired v1 contract")
	}
	if failure := decodeReviewIntegrationFailure(t, refused.Bytes()); failure.Code != "unsupported_contract" {
		t.Fatalf("v1 negotiation failure code = %q, want unsupported_contract", failure.Code)
	}

	err = RunReviewCapabilities([]string{"--contract", "lsh.review-integration/v1"}, io.Discard)
	if err == nil {
		t.Fatal("RunReviewCapabilities accepted the retired v1 contract")
	}
	if !strings.Contains(err.Error(), "--contract lsh.review-integration/v2") {
		t.Fatalf("v1 refusal does not point at v2: %v", err)
	}
}

func TestReviewCapabilitiesV22ArtifactRemainsReadable(t *testing.T) {
	compatAssertHistoricalCapabilitiesArtifact(t, "capabilities-v2.2.fixture.json", ReviewIntegrationCapabilitiesSchemaV22, 2,
		"capabilities-v2.2.schema.json", ReviewIntegrationCapabilitiesSchemaIDV22)
}

func TestReviewCapabilitiesV21ArtifactRemainsReadable(t *testing.T) {
	compatAssertHistoricalCapabilitiesArtifact(t, "capabilities-v2.1.fixture.json", ReviewIntegrationCapabilitiesSchemaV21, 1,
		"capabilities-v2.1.schema.json", ReviewIntegrationCapabilitiesSchemaIDV21)
}

// compatAssertHistoricalCapabilitiesArtifact decodes only the schema and
// protocol of a released fixture and validates it against its own schema.
func compatAssertHistoricalCapabilitiesArtifact(t *testing.T, fixtureName, wantSchema string, wantMinor int, schemaName, schemaID string) {
	t.Helper()
	fixture := compatReadContract(t, "v2", "fixtures", fixtureName)
	var header struct {
		Schema   string                     `json:"schema"`
		Protocol ReviewCapabilitiesProtocol `json:"protocol"`
	}
	if err := json.Unmarshal(fixture, &header); err != nil {
		t.Fatalf("decode %s: %v", fixtureName, err)
	}
	if header.Schema != wantSchema {
		t.Fatalf("%s schema = %q, want %q", fixtureName, header.Schema, wantSchema)
	}
	if want := (ReviewCapabilitiesProtocol{Major: 2, Minor: wantMinor}); header.Protocol != want {
		t.Fatalf("%s protocol = %+v, want %+v", fixtureName, header.Protocol, want)
	}
	compatValidateCapabilitiesSchema(t, schemaName, schemaID, fixture)
}

func TestReviewCapabilitiesContractValidationIsExactAndReadOnly(t *testing.T) {
	rows := []struct {
		name     string
		contract string
		wantErr  bool
	}{
		{name: "native Git", contract: "lsh.review-integration/v2", wantErr: false},
		{name: "retired v1", contract: "lsh.review-integration/v1", wantErr: true},
		{name: "empty", contract: "", wantErr: true},
		{name: "future major", contract: "lsh.review-integration/v3", wantErr: true},
		{name: "surrounding whitespace", contract: " lsh.review-integration/v2", wantErr: true},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			err := validateReviewIntegrationContract(row.contract)
			if (err != nil) != row.wantErr {
				t.Fatalf("validateReviewIntegrationContract(%q) error = %v, want error %v", row.contract, err, row.wantErr)
			}
		})
	}

	outside := t.TempDir()
	output := compatRunCapabilities(t)
	var result ReviewCapabilitiesResult
	if err := json.Unmarshal(output, &result); err != nil {
		t.Fatalf("decode capabilities: %v", err)
	}
	if result.Contract != ReviewIntegrationContractV2 {
		t.Fatalf("contract = %q, want %q", result.Contract, ReviewIntegrationContractV2)
	}
	if result.Schema != ReviewIntegrationCapabilitiesSchemaV26 {
		t.Fatalf("schema = %q, want %q", result.Schema, ReviewIntegrationCapabilitiesSchemaV26)
	}
	entries, err := os.ReadDir(outside)
	if err != nil {
		t.Fatalf("read outside directory: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("capabilities wrote %d entries into an unrelated directory", len(entries))
	}
}

func TestReviewCapabilitiesAdvertisesOnlyNativeSurface(t *testing.T) {
	compatWriteCapabilityExecutable(t)
	var stdout bytes.Buffer
	if err := RunReviewCapabilities([]string{"--contract", ReviewIntegrationContractV2}, &stdout); err != nil {
		t.Fatalf("review capabilities: %v", err)
	}
	var result ReviewCapabilitiesResult
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("decode capabilities: %v", err)
	}

	exact := []struct {
		what string
		got  []string
		want []string
	}{
		{"operations", result.Operations, []string{"review.capabilities", "review.repair", "review.start", "review.status", "review.validate"}},
		{"gates", result.Gates, []string{"post-apply", "pre-commit", "pre-push", "pre-pr", "release"}},
		{"projections", result.Projections, []string{"staged", "workspace"}},
	}
	for _, check := range exact {
		if !slices.Equal(check.got, check.want) {
			t.Fatalf("%s = %v, want %v", check.what, check.got, check.want)
		}
	}
	for _, want := range []string{
		"lsh.review-result-artifact/v2",
		"lsh.review-integration.operation/v2",
		"lsh.review-integration.start/v4",
		"lsh.review-integration.status/v5",
		"lsh.review-integration.projection/v1",
		"lsh.review-integration.repair/v2",
		"lsh.review-authority-repair-assessment/v1",
	} {
		if !slices.Contains(result.Schemas, want) {
			t.Fatalf("schemas omit %q: %v", want, result.Schemas)
		}
	}

	bootstrap := result.Bootstrap
	if bootstrap == nil {
		t.Fatal("capabilities carry no bootstrap")
	}
	if want := "lsh review status --cwd <repo> --contract lsh.review-integration/v2 --next-transition"; bootstrap.Command != want {
		t.Fatalf("bootstrap command = %q, want %q", bootstrap.Command, want)
	}
	if bootstrap.RequiredFeature != "native_next_transition" {
		t.Fatalf("bootstrap required feature = %q", bootstrap.RequiredFeature)
	}
	if bootstrap.UnsupportedOutcome != "unsupported-capability" {
		t.Fatalf("bootstrap unsupported outcome = %q", bootstrap.UnsupportedOutcome)
	}
	if !bootstrap.ParentOnly {
		t.Fatal("bootstrap is not parent-only")
	}
	if got := len(bootstrap.TargetSelectorVariants); got != 4 {
		t.Fatalf("bootstrap target selector variants = %d, want 4", got)
	}
	if slices.Contains(result.Operations, "review.capture_result") {
		t.Fatal("operations advertise review.capture_result")
	}

	if result.Executable.Evidence != "self-reported" {
		t.Fatalf("executable evidence = %q", result.Executable.Evidence)
	}
	if result.Executable.Verification != "compare-with-published-manifest" {
		t.Fatalf("executable verification = %q", result.Executable.Verification)
	}
	if want := "sha256:" + compatCapabilityExecutableSHA256; result.Executable.SHA256 != want {
		t.Fatalf("executable sha256 = %q, want %q", result.Executable.SHA256, want)
	}

	var decoded any
	if err := json.Unmarshal(stdout.Bytes(), &decoded); err != nil {
		t.Fatalf("decode capabilities as JSON value: %v", err)
	}
	forbidden := map[string]struct{}{}
	for _, name := range []string{"model", "provider", "profile", "cwd", "repository", "store_path", "executable_path"} {
		forbidden[name] = struct{}{}
	}
	if field := findCapabilityForbiddenField(decoded, forbidden); field != "" {
		t.Fatalf("capabilities expose forbidden field %q", field)
	}
}

func TestReviewCapabilitiesFeatureRequirementsAreExplicit(t *testing.T) {
	compatWriteCapabilityExecutable(t)
	result, err := buildReviewCapabilities()
	if err != nil {
		t.Fatalf("buildReviewCapabilities: %v", err)
	}
	feature := func(name string, requires ...string) ReviewCapabilityFeature {
		if requires == nil {
			requires = []string{}
		}
		return ReviewCapabilityFeature{Name: name, Supported: true, Requires: requires}
	}
	wantMandatory := []ReviewCapabilityFeature{
		feature("compact_v2_authority"),
		feature("immutable_snapshot"),
		feature("repository_independent_capabilities"),
		feature("restart_safe_projection", "target_scoped_status"),
		feature("target_scoped_status", "repository_independent_capabilities"),
		feature("uniform_failure_envelope", "repository_independent_capabilities"),
	}
	if !reflect.DeepEqual(result.Features.Mandatory, wantMandatory) {
		t.Fatalf("mandatory features = %#v\nwant %#v", result.Features.Mandatory, wantMandatory)
	}
	wantOptional := []ReviewCapabilityFeature{
		feature("base_ref_workspace_overlay", "immutable_snapshot", "restart_safe_projection"),
		feature("bounded_process_waits", "uniform_failure_envelope"),
		feature("classified_authority_repair", "native_next_transition", "uniform_failure_envelope"),
		feature("native_frozen_candidate_context", "immutable_snapshot"),
		feature("native_low_risk_verification", "compact_v2_authority"),
		feature("native_next_transition", "target_scoped_status"),
		feature("opaque_repository_context", "compact_v2_authority", "native_next_transition"),
		feature("provider_artifact_admission", "compact_v2_authority", "native_frozen_candidate_context", "opaque_repository_context"),
		feature("provider_targeted_validation_request", "compact_v2_authority", "native_next_transition"),
		feature("recovered_correction_evidence", "compact_v2_authority", "provider_targeted_validation_request"),
		feature("risk_reasons", "repository_independent_capabilities"),
		feature("scope_change_diagnostics", "uniform_failure_envelope"),
		feature("start_agent_escalation", "risk_reasons"),
		feature("start_lens_selection", "start_options_preflight"),
		feature("start_options_preflight", "native_next_transition", "start_agent_escalation", "start_request_context"),
		feature("start_request_context", "compact_v2_authority"),
		feature("validating_result_reopen", "compact_v2_authority", "provider_artifact_admission"),
		feature("provider_bound_native_git_context", "native_frozen_candidate_context", "opaque_repository_context", "provider_artifact_admission"),
		feature("provider_submission_descriptors", "native_next_transition", "opaque_repository_context", "provider_targeted_validation_request"),
	}
	if !reflect.DeepEqual(result.Features.Optional, wantOptional) {
		t.Fatalf("optional features = %#v\nwant %#v", result.Features.Optional, wantOptional)
	}

	result.Features.Optional = result.Features.Optional[3:4]
	if err := result.Validate(); err == nil {
		t.Fatal("Validate accepted an incomplete optional feature surface")
	}
}

func TestReviewIntegrationDocumentationMatchesRuntimeContract(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "docs", "review-integration.md"))
	if err != nil {
		t.Fatalf("read review integration doc: %v", err)
	}
	doc := string(raw)
	required := []string{
		"`stop`",
		"`native_frozen_candidate_context`",
		"`base_tree`",
		"`candidate_tree`",
		"`changed_path_manifest`",
		"`opaque_repository_context`",
		"`provider_targeted_validation_request`",
		"`provider_artifact_admission`",
		"`validating_result_reopen`",
		"`recovered_correction_evidence`",
		"`artifact_subjects`",
		"`subject_hash`",
		"`admission_decision: completed`",
		"`native_low_risk_verification`",
		"`selected_lenses: []`",
		"`receipt_scope_changed`",
		"25-second aggregate budget",
		"120-second budget",
		"180-second budget",
		"one-second wait delay",
		"Persistent compact `LOCK` JSON is advisory diagnostics",
		"`context.scope_change`",
		"`review.recover`",
	}
	for _, want := range required {
		if !strings.Contains(doc, want) {
			t.Fatalf("review integration doc is missing %q", want)
		}
	}
	stale := []string{
		"five strict JSON Schemas",
		"nine strict JSON Schemas",
		"ten strict JSON Schemas",
		"sixteen strict JSON Schemas",
		"eighteen strict JSON Schemas",
		"twenty strict JSON Schemas",
		"twenty-two strict JSON Schemas",
		"eleven deterministic conformance fixtures",
		"eighteen deterministic conformance fixtures",
		"nineteen deterministic conformance fixtures",
		"twenty-one deterministic conformance fixtures",
		"twenty-four deterministic conformance fixtures",
		"twenty-six deterministic conformance fixtures",
	}
	for _, claim := range stale {
		if strings.Contains(doc, claim) {
			t.Fatalf("review integration doc still carries stale claim %q", claim)
		}
	}
}

func TestReviewIntegrationDocumentationMatchesPublishedArtifactInventory(t *testing.T) {
	doc := readReviewIntegrationDoc(t)
	inventory := []struct {
		directory string
		claim     string
	}{
		{directory: "schemas", claim: "strict JSON Schemas"},
	}
	for _, row := range inventory {
		dir := compatContractPath("v1", row.directory)
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("list %s: %v", dir, err)
		}
		count := 0
		for _, entry := range entries {
			if !entry.Type().IsRegular() || filepath.Ext(entry.Name()) != ".json" {
				t.Fatalf("published %s inventory contains unexpected entry %s", row.directory, entry.Name())
			}
			count++
		}
		want := strconv.Itoa(count) + " " + row.claim
		if !strings.Contains(doc, want) {
			t.Fatalf("review integration doc does not state %q", want)
		}
	}
}

func TestReviewCapabilitiesAdvertiseStartRequestContextAndEscalation(t *testing.T) {
	rows := []struct {
		name          string
		contract      string
		schemaName    string
		schemaID      string
		historicalLen int
	}{
		{
			name:          "v2.6",
			contract:      ReviewIntegrationContractV2,
			schemaName:    "capabilities-v2.6.schema.json",
			schemaID:      ReviewIntegrationCapabilitiesSchemaIDV26,
			historicalLen: 15,
		},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			var stdout bytes.Buffer
			if err := RunReview([]string{"capabilities", "--contract", row.contract}, &stdout); err != nil {
				t.Fatalf("review capabilities: %v", err)
			}
			output := stdout.Bytes()
			var result ReviewCapabilitiesResult
			decodeStrictReviewJSON(t, output, &result)

			wanted := append(slices.Clone(compatStartInputFeatures), compatStartPreflightFeature, compatStartLensSelectionFeature)
			for _, want := range wanted {
				found := false
				for _, got := range result.Features.Optional {
					if got.Name == want.Name && got.Supported == want.Supported && slices.Equal(got.Requires, want.Requires) {
						found = true
						break
					}
				}
				if !found {
					t.Fatalf("optional features do not advertise %+v", want)
				}
			}

			schema := compatValidateCapabilitiesSchema(t, row.schemaName, row.schemaID, output)
			var document map[string]any
			if err := json.Unmarshal(output, &document); err != nil {
				t.Fatalf("decode capabilities as object: %v", err)
			}
			features := compatObject(t, document["features"], "features")
			current := compatArray(t, features["optional"], "features.optional")
			if len(current) != 19 {
				t.Fatalf("optional feature count = %d, want 19", len(current))
			}

			historical := []struct {
				removed []string
				length  int
			}{
				{removed: []string{"start_lens_selection"}, length: 18},
				{removed: []string{"start_lens_selection", "start_options_preflight"}, length: 17},
				{removed: []string{"start_lens_selection", "start_options_preflight", "start_request_context", "start_agent_escalation"}, length: row.historicalLen},
			}
			for _, past := range historical {
				kept := make([]any, 0, len(current))
				for _, element := range current {
					name, _ := compatObject(t, element, "optional feature")["name"].(string)
					if slices.Contains(past.removed, name) {
						continue
					}
					kept = append(kept, element)
				}
				if len(kept) != past.length {
					t.Fatalf("without %v: %d optional features, want %d", past.removed, len(kept), past.length)
				}
				features["optional"] = kept
				if err := schema.Validate(document); err != nil {
					t.Fatalf("schema rejected historical advertisement without %v: %v", past.removed, err)
				}
			}

			extended := append(slices.Clone(current), map[string]any{
				"name":      "start_options_preflight_v2",
				"supported": true,
				"requires":  []any{},
			})
			features["optional"] = extended
			if err := schema.Validate(document); err == nil {
				t.Fatal("schema accepted an unknown optional feature name")
			}
		})
	}
}

func TestReviewCapabilitiesOlderV2AdvertisementsKeepTheirExactFeatureCount(t *testing.T) {
	fixture := compatReadContract(t, "v2", "fixtures", "capabilities-v2.3.fixture.json")
	schema := compatValidateCapabilitiesSchema(t, "capabilities-v2.3.schema.json", ReviewIntegrationCapabilitiesSchemaIDV23, fixture)

	var document map[string]any
	if err := json.Unmarshal(fixture, &document); err != nil {
		t.Fatalf("decode v2.3 fixture as object: %v", err)
	}
	features := compatObject(t, document["features"], "features")
	original := compatArray(t, features["optional"], "features.optional")
	if len(original) != 15 {
		t.Fatalf("v2.3 optional feature count = %d, want 15", len(original))
	}

	added := append(slices.Clone(compatStartInputFeatures), compatStartPreflightFeature)
	for _, feature := range added {
		features["optional"] = append(slices.Clone(original), map[string]any{
			"name":      feature.Name,
			"supported": true,
			"requires":  []any{feature.Requires[0]},
		})
		if err := schema.Validate(document); err == nil {
			t.Fatalf("v2.3 schema accepted a sixteenth optional feature %q", feature.Name)
		}
	}

	for _, name := range []string{"capabilities-v2.4.schema.json", "capabilities-v2.5.schema.json"} {
		var published map[string]any
		if err := json.Unmarshal(compatReadContract(t, "v2", "schemas", name), &published); err != nil {
			t.Fatalf("decode %s: %v", name, err)
		}
		properties := compatObject(t, published["properties"], name+" properties")
		featuresSchema := compatObject(t, properties["features"], name+" properties.features")
		if ref := featuresSchema["$ref"]; ref != "capabilities-v2.3.schema.json#/properties/features" {
			t.Fatalf("%s properties.features.$ref = %#v", name, ref)
		}
	}
}
