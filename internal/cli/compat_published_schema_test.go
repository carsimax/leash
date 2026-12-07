package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// compatContractRoot is the published review-integration tree, relative to
// this package directory.
var compatContractRoot = filepath.Join("..", "..", "contracts", "review-integration")

// compatContractPath joins a path under one published contract version.
func compatContractPath(version string, parts ...string) string {
	return filepath.Join(append([]string{compatContractRoot, version}, parts...)...)
}

// compatContractURL is the canonical location of a published schema file.
func compatContractURL(version, file string) string {
	return "https://lsh.dev/contracts/review-integration/" + version + "/schemas/" + file
}

// compileWholePublishedReviewSchema registers every published JSON schema of
// v1 (and of version, when different) under its canonical file URL and
// compiles the named schema of version.
func compileWholePublishedReviewSchema(t *testing.T, version, name string) *jsonschema.Schema {
	t.Helper()
	compiler := jsonschema.NewCompiler()
	compiler.UseRegexpEngine(reviewSchemaRegexpEngine)
	versions := []string{"v1"}
	if version != "v1" {
		versions = append(versions, version)
	}
	for _, v := range versions {
		dir := compatContractPath(v, "schemas")
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("list %s: %v", dir, err)
		}
		for _, entry := range entries {
			if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
				continue
			}
			path := filepath.Join(dir, entry.Name())
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read %s: %v", path, err)
			}
			var document any
			if err := json.Unmarshal(raw, &document); err != nil {
				t.Fatalf("decode %s: %v", path, err)
			}
			if err := compiler.AddResource(compatContractURL(v, entry.Name()), document); err != nil {
				t.Fatalf("register %s: %v", path, err)
			}
		}
	}
	schema, err := compiler.Compile(compatContractURL(version, name))
	if err != nil {
		t.Fatalf("compile %s/%s: %v", version, name, err)
	}
	return schema
}

// validatePublishedReviewSchema requires payload to satisfy schema.
func validatePublishedReviewSchema(t *testing.T, schema *jsonschema.Schema, payload []byte) {
	t.Helper()
	var instance any
	if err := json.Unmarshal(payload, &instance); err != nil {
		t.Fatalf("decode payload for schema validation: %v\n%s", err, payload)
	}
	if err := schema.Validate(instance); err != nil {
		t.Fatalf("payload violates published schema: %v\n%s", err, payload)
	}
}

// decodeJSONObjectCopy decodes payload into a fresh object on every call, so
// callers may mutate the result freely.
func decodeJSONObjectCopy(t *testing.T, payload []byte) map[string]any {
	t.Helper()
	var object map[string]any
	if err := json.Unmarshal(payload, &object); err != nil {
		t.Fatalf("decode JSON object: %v\n%s", err, payload)
	}
	return object
}

func compatRequireSchemaRejects(t *testing.T, schema *jsonschema.Schema, document any, what string) {
	t.Helper()
	if err := schema.Validate(document); err == nil {
		t.Fatalf("published schema accepted %s", what)
	}
}

func compatRequireSchemaAccepts(t *testing.T, schema *jsonschema.Schema, document any, what string) {
	t.Helper()
	if err := schema.Validate(document); err != nil {
		t.Fatalf("published schema rejected %s: %v", what, err)
	}
}

func TestLowRiskStartBurnsUnderPublishedStatusContract(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	lineage := startLowRiskFacadeReview(t, repo)
	store, err := reviewtransaction.CompactAuthoritativeStore(t.Context(), repo, lineage)
	if err != nil {
		t.Fatalf("open compact store: %v", err)
	}
	assertApprovedCompactAuthorityBurned(t, store, lineage)

	var stdout bytes.Buffer
	if err := RunReview([]string{"validate", "--cwd", repo, "--contract", ReviewIntegrationContractV2, "--gate", "pre-commit"}, &stdout); err != nil {
		t.Fatalf("validate after burned low-risk start: %v\n%s", err, stdout.String())
	}
	var result ReviewIntegrationOperationResult
	decodeStrictReviewJSON(t, stdout.Bytes(), &result)
	if err := result.Validate(); err != nil {
		t.Fatalf("validate result: %v", err)
	}
}

func TestPublishedLastEventClosureSchemaAcceptsApprovedTerminalCapture(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "candidate.go", "package candidate\n\nfunc value() int { return 1 }\n", 0o644)
	started := runNegotiatedReviewStart(t, repo, "published-approved-terminal-closure")
	if started.RepositoryContext == nil {
		t.Fatal("negotiated start returned no repository context")
	}
	facade := ReviewFacadeStartResult{
		LineageID:      started.LineageID,
		TargetIdentity: started.RepositoryContext.TargetIdentity,
		SelectedLenses: started.SelectedLenses,
	}
	var final bytes.Buffer
	for order := range started.SelectedLenses {
		dst := &bytes.Buffer{}
		if order == len(started.SelectedLenses)-1 {
			dst = &final
		}
		captureCleanCLIReviewerResult(t, repo, facade, order, dst)
	}

	schema := compileWholePublishedReviewSchema(t, "v2", "last-event-closure.schema.json")
	output := final.Bytes()
	validatePublishedReviewSchema(t, schema, output)

	document := decodeJSONObjectCopy(t, output)
	results, ok := document["reviewer_results"].([]any)
	if !ok {
		t.Fatalf("reviewer_results is not an array: %#v", document["reviewer_results"])
	}
	if len(results) != len(started.SelectedLenses) {
		t.Fatalf("reviewer_results length = %d, want %d", len(results), len(started.SelectedLenses))
	}

	empty := decodeJSONObjectCopy(t, output)
	empty["reviewer_results"] = []any{}
	compatRequireSchemaAccepts(t, schema, empty, "an empty reviewer_results array")

	missing := decodeJSONObjectCopy(t, output)
	delete(missing, "reviewer_results")
	compatRequireSchemaRejects(t, schema, missing, "a closure without reviewer_results")

	escalated := decodeJSONObjectCopy(t, output)
	escalated["escalation"] = map[string]any{"cause": "unresolved_severe_findings", "finding_ids": []any{}}
	compatRequireSchemaRejects(t, schema, escalated, "an approved closure carrying an escalation")
}

func TestPublishedReviewAcknowledgedSchemaValidatesBurnEnvelope(t *testing.T) {
	var buf bytes.Buffer
	err := encodeReviewJSON(&buf, reviewAcknowledgedResult{
		Schema:           "lsh.review-acknowledged/v1",
		Operation:        "review/acknowledge-approved",
		Action:           "acknowledged",
		LineageID:        "review-0123456789abcdef",
		TargetIdentity:   "sha256:" + strings.Repeat("a", 64),
		ConsumedRevision: "sha256:" + strings.Repeat("b", 64),
		Authority:        "burned",
	})
	if err != nil {
		t.Fatalf("encode acknowledged envelope: %v", err)
	}
	schema := compileWholePublishedReviewSchema(t, "v2", "review-acknowledged.schema.json")
	validatePublishedReviewSchema(t, schema, buf.Bytes())

	active := decodeJSONObjectCopy(t, buf.Bytes())
	active["authority"] = "active"
	compatRequireSchemaRejects(t, schema, active, "an acknowledgement whose authority is still active")

	unconsumed := decodeJSONObjectCopy(t, buf.Bytes())
	delete(unconsumed, "consumed_revision")
	compatRequireSchemaRejects(t, schema, unconsumed, "an acknowledgement without consumed_revision")
}

// compatMultilineCommands are continuation commands that span two lines; one
// splits on LF, the other on CR after an escaped Windows path.
var compatMultilineCommands = []string{
	"'/tmp/gentle\nai' sync --agent claude-code",
	"\"C:\\\\gentle\r-ai.exe\" sync --agent claude-code",
}

func TestManagedAssetsContinuationSchemaRuleIsExercised(t *testing.T) {
	home := reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "docs/schema-rule.md", "# Candidate\n", 0o644)
	staleManagedReviewerAssets(t, home)

	// failure.schema.json: continuation exists only for managed_assets_outdated.
	var failureOut bytes.Buffer
	startArgs := boundNegotiatedStartArgs(t, []string{"start", "--contract", ReviewIntegrationContractV2, "--cwd", repo, "--agent", "claude-code", "--consent", "granted"})
	if err := RunReview(startArgs, &failureOut); err == nil {
		t.Fatalf("start succeeded with stale managed reviewer assets:\n%s", failureOut.String())
	}
	failureSchema := compileWholePublishedReviewSchema(t, "v2", "failure.schema.json")
	failurePayload := failureOut.Bytes()
	failure := decodeJSONObjectCopy(t, failurePayload)
	if failure["code"] != "managed_assets_outdated" {
		t.Fatalf("failure code = %#v, want managed_assets_outdated", failure["code"])
	}
	if _, ok := failure["continuation"]; !ok {
		t.Fatal("managed_assets_outdated failure carries no continuation")
	}
	validatePublishedReviewSchema(t, failureSchema, failurePayload)

	withoutContinuation := decodeJSONObjectCopy(t, failurePayload)
	delete(withoutContinuation, "continuation")
	compatRequireSchemaRejects(t, failureSchema, withoutContinuation, "managed_assets_outdated without continuation")

	otherCode := decodeJSONObjectCopy(t, failurePayload)
	otherCode["code"] = "invalid_request"
	compatRequireSchemaRejects(t, failureSchema, otherCode, "a continuation on invalid_request")

	for _, command := range compatMultilineCommands {
		multiline := decodeJSONObjectCopy(t, failurePayload)
		multiline["continuation"].(map[string]any)["command"] = command
		compatRequireSchemaRejects(t, failureSchema, multiline, "a multi-line failure continuation command")
	}

	// status-v9.schema.json: a dedicated stop branch for the same reason code.
	var statusOut bytes.Buffer
	if err := RunReview([]string{"status", "--cwd", repo, "--contract", ReviewIntegrationContractV2, "--agent", "claude-code", "--next-transition"}, &statusOut); err != nil {
		t.Fatalf("status with stale managed reviewer assets: %v\n%s", err, statusOut.String())
	}
	statusV9 := compileWholeNativeStatusSchema(t, "status-v9.schema.json")
	statusPayload := statusOut.Bytes()
	status := decodeJSONObjectCopy(t, statusPayload)
	next, ok := status["next_transition"].(map[string]any)
	if !ok {
		t.Fatalf("next_transition is not an object: %#v", status["next_transition"])
	}
	if next["kind"] != "stop" || next["reason_code"] != "managed_assets_outdated" {
		t.Fatalf("next_transition = %#v, want a managed_assets_outdated stop", next)
	}
	if _, ok := next["continuation"]; !ok {
		t.Fatal("managed_assets_outdated stop carries no continuation")
	}
	validatePublishedReviewSchema(t, statusV9, statusPayload)

	stopWithout := decodeJSONObjectCopy(t, statusPayload)
	delete(stopWithout["next_transition"].(map[string]any), "continuation")
	compatRequireSchemaRejects(t, statusV9, stopWithout, "a managed_assets_outdated stop without continuation")

	otherReason := decodeJSONObjectCopy(t, statusPayload)
	otherReason["next_transition"].(map[string]any)["reason_code"] = "review_disabled"
	compatRequireSchemaRejects(t, statusV9, otherReason, "a continuation on a review_disabled stop")

	for _, command := range compatMultilineCommands {
		multiline := decodeJSONObjectCopy(t, statusPayload)
		continuation := multiline["next_transition"].(map[string]any)["continuation"].(map[string]any)
		continuation["command"] = command
		compatRequireSchemaRejects(t, statusV9, multiline, "a multi-line stop continuation command")
	}
}

func TestSelectorlessUntrackedCollectValidatesAgainstPublishedSchema(t *testing.T) {
	if testing.Short() {
		t.Skip("requires git fixtures")
	}
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "docs/chosen.md", "# Chosen\n", 0o644)
	writeUndeclaredWorkspaceFile(t, repo, "docs/other.md", "# Other\n", 0o644)
	schema := compileWholeNativeStatusSchema(t, "status-v9.schema.json")

	var withAgent bytes.Buffer
	if err := RunReviewStatus([]string{"--contract", ReviewIntegrationContractV2, "--next-transition", "--cwd", repo, "--agent", "claude-code"}, &withAgent); err != nil {
		t.Fatalf("status with runtime agent: %v\n%s", err, withAgent.String())
	}
	validatePublishedReviewSchema(t, schema, withAgent.Bytes())

	var agentless bytes.Buffer
	if err := RunReviewStatus([]string{"--contract", ReviewIntegrationContractV2, "--next-transition", "--cwd", repo}, &agentless); err != nil {
		t.Fatalf("status without runtime agent: %v\n%s", err, agentless.String())
	}
	validatePublishedReviewSchema(t, schema, agentless.Bytes())
	if bytes.Contains(agentless.Bytes(), []byte(`"submission"`)) {
		t.Fatalf("agentless collect carries a submission:\n%s", agentless.String())
	}
}

func TestV9ReleaseSchemaMatchesGoBoundaryRejections(t *testing.T) {
	fixture := compatReadContract(t, "v2", "fixtures", "status-v5.fixture.json")
	schema := compileWholeNativeStatusSchema(t, "status-v9.schema.json")
	cases := []struct {
		name    string
		command string
		detail  string
	}{
		{name: "escaped carriage return", command: "lsh review abandon --cwd \"a\\\rb\"", detail: "manual release"},
		{name: "Unicode blank detail", command: "lsh review abandon --cwd /repo", detail: "\u00a0"},
	}
	for _, reason := range []string{"correction_request_unavailable", "correction_context_budget_exceeded"} {
		for _, tc := range cases {
			t.Run(reason+"/"+tc.name, func(t *testing.T) {
				continuation := &ReviewStopContinuation{Operation: "abandon", Command: tc.command, Detail: tc.detail}
				if err := validateCorrectionReleaseContinuation(continuation); err == nil {
					t.Fatal("Go validator unexpectedly accepted boundary input")
				}
				document := decodeJSONObjectCopy(t, fixture)
				document["schema"] = "lsh.review-integration.status/v9"
				delete(document, "forecast")
				document["next_transition"] = map[string]any{
					"kind":        "stop",
					"reason_code": reason,
					"continuation": map[string]any{
						"operation": "abandon",
						"command":   tc.command,
						"detail":    tc.detail,
					},
				}
				compatRequireSchemaRejects(t, schema, document, "a release continuation Go refuses")
			})
		}
	}
}
