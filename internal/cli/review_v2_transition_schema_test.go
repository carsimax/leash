package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	jsonschema "github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

const (
	reviewV2BindingSchema               = "transition-binding.schema.json"
	reviewV2ExecutionSchema             = "transition-execution.schema.json"
	reviewV2AcknowledgementRef          = "transition-execution.schema.json#/$defs/approved_acknowledgement_execution"
	reviewV2ExecutionRef                = "transition-execution.schema.json"
	reviewV2LastEventStatusExecutionRef = "transition-execution.schema.json#/$defs/last_event_status_execution"
	reviewV2StartStatusExecutionRef     = "transition-execution.schema.json#/$defs/start_status_execution"
)

// reviewV2SchemaDirectory is the packaged v2 schema directory.
func reviewV2SchemaDirectory(t *testing.T) string {
	t.Helper()
	return filepath.Join("..", "..", "contracts", "review-integration", "v2", "schemas")
}

// readReviewV2SchemaDocument decodes one schema document of root.
func readReviewV2SchemaDocument(t *testing.T, root, name string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatalf("decode %s: %v", name, err)
	}
	return document
}

func reviewV2SchemaObject(t *testing.T, value any, label string) map[string]any {
	t.Helper()
	object, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("%s = %#v, want object", label, value)
	}
	return object
}

func reviewV2SchemaRef(t *testing.T, value any, label string) string {
	t.Helper()
	ref, ok := reviewV2SchemaObject(t, value, label)["$ref"].(string)
	if !ok {
		t.Fatalf("%s has no string $ref: %#v", label, value)
	}
	return ref
}

// reviewV2SchemaRefs collects every string $ref of a decoded schema, depth first.
func reviewV2SchemaRefs(value any) []string {
	var refs []string
	switch node := value.(type) {
	case map[string]any:
		if ref, ok := node["$ref"].(string); ok {
			refs = append(refs, ref)
		}
		for _, child := range node {
			refs = append(refs, reviewV2SchemaRefs(child)...)
		}
	case []any:
		for _, child := range node {
			refs = append(refs, reviewV2SchemaRefs(child)...)
		}
	}
	return refs
}

func reviewV2ExecutionDocument(t *testing.T, execution *ReviewTransitionExecution) map[string]any {
	t.Helper()
	data, err := json.Marshal(execution)
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	return document
}

func validateReviewV2Execution(t *testing.T, schema *jsonschema.Schema, execution *ReviewTransitionExecution) {
	t.Helper()
	document := reviewV2ExecutionDocument(t, execution)
	if err := schema.Validate(document); err != nil {
		t.Fatalf("transition execution schema rejected provider payload: %v\n%#v", err, document)
	}
}

// reviewV2StringList converts a decoded JSON array of strings without failing.
func reviewV2StringList(value any) []string {
	items, ok := value.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		text, ok := item.(string)
		if !ok {
			return nil
		}
		out = append(out, text)
	}
	return out
}

func TestV2TransitionSchemasStayLocalSharedAndPackaged(t *testing.T) {
	root := reviewV2SchemaDirectory(t)
	names := []string{
		reviewV2BindingSchema,
		reviewV2ExecutionSchema,
		"start.schema.json",
		"start-v4.schema.json",
		"status.schema.json",
		"status-v4.schema.json",
		"status-v5.schema.json",
		"last-event-closure.schema.json",
	}
	documents := map[string]map[string]any{}
	for _, name := range names {
		documents[name] = readReviewV2SchemaDocument(t, root, name)
	}

	for _, want := range []struct{ name, id string }{
		{reviewV2BindingSchema, "https://lsh.dev/contracts/review-integration/v2/schemas/transition-binding.schema.json"},
		{reviewV2ExecutionSchema, "https://lsh.dev/contracts/review-integration/v2/schemas/transition-execution.schema.json"},
	} {
		if got := documents[want.name]["$id"]; got != want.id {
			t.Fatalf("%s id = %#v, want %q", want.name, got, want.id)
		}
	}

	executionDefs := reviewV2SchemaObject(t, documents[reviewV2ExecutionSchema]["$defs"], "transition-execution.schema.json $defs")
	standard := reviewV2SchemaObject(t, executionDefs["standard_execution"], "standard execution")
	standardProps := reviewV2SchemaObject(t, standard["properties"], "standard execution properties")
	if got := reviewV2SchemaRef(t, standardProps["binding"], "standard execution binding"); got != reviewV2BindingSchema {
		t.Fatalf("standard execution binding ref = %q, want %q", got, reviewV2BindingSchema)
	}

	startProps := reviewV2SchemaObject(t, documents["start.schema.json"]["properties"], "START properties")
	if got := reviewV2SchemaRef(t, startProps["acknowledgement"], "START acknowledgement"); got != reviewV2AcknowledgementRef {
		t.Fatalf("START acknowledgement ref = %q, want %q", got, reviewV2AcknowledgementRef)
	}

	startV4Props := reviewV2SchemaObject(t, documents["start-v4.schema.json"]["properties"], "START v4 properties")
	if got := reviewV2SchemaRef(t, startV4Props["acknowledgement"], "START v4 acknowledgement"); got != reviewV2AcknowledgementRef {
		t.Fatalf("START v4 acknowledgement ref = %q, want %q", got, reviewV2AcknowledgementRef)
	}
	startV4Next := reviewV2SchemaObject(t, startV4Props["next_transition"], "START v4 next_transition")
	startV4NextProps := reviewV2SchemaObject(t, startV4Next["properties"], "START v4 next_transition properties")
	if got := reviewV2SchemaRef(t, startV4NextProps["execute"], "START v4 execute"); got != reviewV2StartStatusExecutionRef {
		t.Fatalf("START v4 execute ref = %q, want %q", got, reviewV2StartStatusExecutionRef)
	}

	for _, name := range []string{"status.schema.json", "status-v4.schema.json", "status-v5.schema.json"} {
		defs := reviewV2SchemaObject(t, documents[name]["$defs"], name+" $defs")
		next := reviewV2SchemaObject(t, defs["next_transition"], name+" next_transition")
		nextProps := reviewV2SchemaObject(t, next["properties"], name+" next_transition properties")
		if got := reviewV2SchemaRef(t, nextProps["execute"], name+" execute"); got != reviewV2ExecutionRef {
			t.Fatalf("%s execute ref = %q, want %q", name, got, reviewV2ExecutionRef)
		}
	}

	closureProps := reviewV2SchemaObject(t, documents["last-event-closure.schema.json"]["properties"], "last-event closure properties")
	if got := reviewV2SchemaRef(t, closureProps["status_continuation"], "last-event status continuation"); got != reviewV2LastEventStatusExecutionRef {
		t.Fatalf("last-event status continuation ref = %q, want %q", got, reviewV2LastEventStatusExecutionRef)
	}
	operation := reviewV2SchemaObject(t, closureProps["operation"], "last-event closure operation")
	operations := schemaStringArray(t, operation["enum"])
	wantOperations := []string{"review/capture-result", "review.capture-correction-plan", "review.capture-refuter", "review/capture-validation"}
	if !reflect.DeepEqual(operations, wantOperations) {
		t.Fatalf("last-event closure operation vocabulary = %v, want the exact production operation spellings", operations)
	}
	if got := reviewV2SchemaRef(t, closureProps["acknowledgement"], "last-event acknowledgement"); got != reviewV2AcknowledgementRef {
		t.Fatalf("last-event acknowledgement ref = %q, want %q", got, reviewV2AcknowledgementRef)
	}
	reviewerResults := reviewV2SchemaObject(t, closureProps["reviewer_results"], "last-event reviewer results")
	if reviewerResults["type"] != "array" || reviewerResults["minItems"] != float64(0) {
		t.Fatalf("last-event reviewer_results = %#v, want an empty-capable canonical array", reviewerResults)
	}
	items := reviewV2SchemaObject(t, reviewerResults["items"], "last-event reviewer result items")
	if items["additionalProperties"] != false || !reflect.DeepEqual(reviewV2StringList(items["required"]), []string{"lens", "findings", "evidence", "result_hash"}) {
		t.Fatalf("last-event reviewer result item = %#v, want the strict canonical shape", items)
	}
	itemProps := reviewV2SchemaObject(t, items["properties"], "last-event reviewer result properties")
	findings := reviewV2SchemaObject(t, itemProps["findings"], "last-event reviewer findings")
	findingItems := reviewV2SchemaObject(t, findings["items"], "last-event reviewer finding items")
	findingProps := reviewV2SchemaObject(t, findingItems["properties"], "last-event reviewer finding properties")
	disposition := reviewV2SchemaObject(t, findingProps["causal_disposition"], "last-event causal disposition")
	dispositions := schemaStringArray(t, disposition["enum"])
	if !reflect.DeepEqual(dispositions, []string{"introduced", "behavior-activated", "worsened", "pre-existing", "base-only", "unknown"}) {
		t.Fatalf("last-event causal dispositions = %v, want canonical wire spellings", dispositions)
	}

	for _, name := range []string{"start.schema.json", "start-v4.schema.json", "status-v5.schema.json"} {
		defs := reviewV2SchemaObject(t, documents[name]["$defs"], name+" $defs")
		if _, divergent := defs["acknowledgement_execution"]; divergent {
			t.Fatalf("%s retains a divergent acknowledgement definition", name)
		}
	}

	for _, name := range names {
		for _, ref := range reviewV2SchemaRefs(documents[name]) {
			if strings.HasPrefix(ref, "http://") || strings.HasPrefix(ref, "https://") {
				t.Fatalf("%s has an external ref %q", name, ref)
			}
			refPath, _, _ := strings.Cut(ref, "#")
			if refPath == "" {
				continue
			}
			target := filepath.Clean(filepath.Join(root, filepath.Dir(name), refPath))
			if _, err := os.Stat(target); err != nil {
				t.Fatalf("%s local ref %q does not resolve offline: %v", name, ref, err)
			}
			if !strings.HasPrefix(refPath, "transition-") {
				continue
			}
			rel, err := filepath.Rel(root, target)
			if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				t.Fatalf("%s shared transition ref %q escapes the packaged v2 schema directory", name, ref)
			}
		}
	}

	for _, name := range []string{reviewV2BindingSchema, reviewV2ExecutionSchema} {
		if compileWholePublishedReviewSchema(t, "v2", name) == nil {
			t.Fatalf("compiled %s is nil", name)
		}
	}
}

func TestV2TransitionSchemasAcceptProviderPayloadsAndRejectDrift(t *testing.T) {
	executionSchema := compileWholePublishedReviewSchema(t, "v2", reviewV2ExecutionSchema)
	reviewEnabledHome(t)

	// Preflight: an unbound STATUS hands back an executable START.
	preflightRepo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, preflightRepo, "docs/preflight.md", "# Candidate\n", 0o644)
	var preflightOut bytes.Buffer
	if err := RunReview([]string{"status", "--cwd", preflightRepo, "--contract", ReviewIntegrationContractV2, "--next-transition"}, &preflightOut); err != nil {
		t.Fatalf("preflight STATUS: %v\n%s", err, preflightOut.String())
	}
	var preflight ReviewTargetStatusResult
	decodeStrictReviewJSON(t, preflightOut.Bytes(), &preflight)
	next := preflight.NextTransition
	if next == nil || next.Execute == nil || next.Execute.Operation != "review.start" {
		t.Fatalf("preflight transition = %#v, want executable START", next)
	}
	validateReviewV2Execution(t, executionSchema, next.Execute)

	// An approved START carries its pending acknowledgement.
	approvedRepo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, approvedRepo, "docs/approved.md", "# Approved\n", 0o644)
	var startOut bytes.Buffer
	startArgs := boundNegotiatedStartArgs(t, []string{"start", "--cwd", approvedRepo, "--contract", ReviewIntegrationContractV2, "--lineage", "transition-schema-start"})
	if err := RunReview(startArgs, &startOut); err != nil {
		t.Fatalf("approved START: %v\n%s", err, startOut.String())
	}
	validatePublishedReviewSchema(t, compileWholePublishedReviewSchema(t, "v2", "start-v4.schema.json"), startOut.Bytes())
	var started ReviewIntegrationStartResult
	decodeStrictReviewJSON(t, startOut.Bytes(), &started)
	if started.Acknowledgement == nil || started.State != reviewtransaction.StateApproved || started.Action != "closed" {
		t.Fatalf("approved START = %#v, want pending acknowledgement", started)
	}
	validateReviewV2Execution(t, executionSchema, started.Acknowledgement)

	// STATUS on that approved lineage hands back the same acknowledgement.
	var statusOut bytes.Buffer
	if err := RunReview([]string{"status", "--cwd", approvedRepo, "--lineage", started.LineageID, "--contract", ReviewIntegrationContractV2, "--next-transition"}, &statusOut); err != nil {
		t.Fatalf("approved STATUS: %v\n%s", err, statusOut.String())
	}
	validatePublishedReviewSchema(t, compileWholeNativeStatusSchema(t, "status-v9.schema.json"), statusOut.Bytes())
	escalated := decodeJSONObjectCopy(t, statusOut.Bytes())
	escalated["escalation"] = map[string]any{"cause": "unresolved_severe_findings", "finding_ids": []any{}}
	if err := compileWholeNativeStatusSchema(t, "status-v9.schema.json").Validate(escalated); err == nil {
		t.Fatal("status-v9 schema accepted escalation on approved authority")
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, statusOut.Bytes(), &status)
	next = status.NextTransition
	if next == nil || next.Execute == nil || next.ReasonCode != "approved_acknowledgement_required" {
		t.Fatalf("approved STATUS transition = %#v", next)
	}
	if !reflect.DeepEqual(started.Acknowledgement, next.Execute) {
		t.Fatalf("START acknowledgement = %#v, STATUS acknowledgement = %#v", started.Acknowledgement, next.Execute)
	}
	validateReviewV2Execution(t, executionSchema, next.Execute)
	for _, name := range []string{"status.schema.json", "status-v4.schema.json", "status-v5.schema.json"} {
		payload, err := json.Marshal(status.NextTransition)
		if err != nil {
			t.Fatal(err)
		}
		validateAgainstPublishedStatusNextTransitionSchema(t, "v2", name, payload)
	}

	// A last-event closure after clean lens captures carries the acknowledgement too.
	closureRepo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, closureRepo, "candidate.go", "package candidate\n\nfunc value() int { return 1 }\n", 0o644)
	closureStart := runNegotiatedReviewStart(t, closureRepo, "transition-schema-closure")
	if closureStart.RepositoryContext == nil {
		t.Fatalf("closure START = %#v, want a repository context", closureStart)
	}
	facadeStart := ReviewFacadeStartResult{
		LineageID:      closureStart.LineageID,
		TargetIdentity: closureStart.RepositoryContext.TargetIdentity,
		SelectedLenses: closureStart.SelectedLenses,
	}
	var closureOut bytes.Buffer
	for order := range closureStart.SelectedLenses {
		out := &bytes.Buffer{}
		if order == len(closureStart.SelectedLenses)-1 {
			out = &closureOut
		}
		captureCleanCLIReviewerResult(t, closureRepo, facadeStart, order, out)
	}
	validatePublishedReviewSchema(t, compileWholePublishedReviewSchema(t, "v2", "last-event-closure.schema.json"), closureOut.Bytes())
	var closure reviewLastEventClosureResult
	decodeStrictReviewJSON(t, closureOut.Bytes(), &closure)
	if closure.Acknowledgement == nil || closure.State != reviewtransaction.StateApproved {
		t.Fatalf("last-event closure = %#v, want pending acknowledgement", closure)
	}
	validateReviewV2Execution(t, executionSchema, closure.Acknowledgement)
	var closureStatusOut bytes.Buffer
	if err := RunReview([]string{"status", "--cwd", closureRepo, "--lineage", closureStart.LineageID, "--contract", ReviewIntegrationContractV2, "--next-transition"}, &closureStatusOut); err != nil {
		t.Fatalf("last-event STATUS: %v\n%s", err, closureStatusOut.String())
	}
	var closureStatus ReviewTargetStatusResult
	decodeStrictReviewJSON(t, closureStatusOut.Bytes(), &closureStatus)
	next = closureStatus.NextTransition
	if next == nil || !reflect.DeepEqual(closure.Acknowledgement, next.Execute) {
		t.Fatalf("last-event acknowledgement = %#v, STATUS acknowledgement = %#v", closure.Acknowledgement, next)
	}

	drift := []struct {
		name   string
		mutate func(document map[string]any)
	}{
		{"malformed binding", func(document map[string]any) {
			document["binding"].(map[string]any)["target_identity"] = "sha256:invalid"
		}},
		{"wrong acknowledgement token", func(document map[string]any) {
			document["arguments"].([]any)[4].(map[string]any)["value"] = "invalid"
		}},
		{"wrong approved precondition", func(document map[string]any) {
			document["preconditions"].([]any)[0].(map[string]any)["value"] = "reviewing"
		}},
		{"unknown acknowledgement field", func(document map[string]any) {
			document["unexpected"] = true
		}},
	}
	for _, tc := range drift {
		t.Run(tc.name, func(t *testing.T) {
			document := reviewV2ExecutionDocument(t, closure.Acknowledgement)
			tc.mutate(document)
			if err := executionSchema.Validate(document); err == nil {
				t.Fatalf("transition execution schema accepted %s: %#v", tc.name, document)
			}
		})
	}
}

func TestV2LastEventStatusContinuationHasItsOwnStrictExecutionShape(t *testing.T) {
	schema := compileWholePublishedReviewSchema(t, "v2", "last-event-closure.schema.json")
	revision := "sha256:" + strings.Repeat("a", 64)
	continuation := reviewCorrectionStatusContinuation("/frozen/repository", reviewtransaction.CompactState{
		LineageID: "last-event-status",
		InitialSnapshot: reviewtransaction.Snapshot{
			Kind:     reviewtransaction.TargetCurrentChanges,
			Identity: revision,
		},
	}, revision, "")
	if continuation == nil {
		t.Fatal("last-event correction continuation was not constructed")
	}
	statusContinuation := reviewV2ExecutionDocument(t, continuation)
	document := map[string]any{
		"schema":              reviewLastEventClosureSchema,
		"operation":           "review/capture-result",
		"lineage_id":          "last-event-status",
		"state":               string(reviewtransaction.StateCorrectionRequired),
		"action":              "candidate-caused severe findings require one bounded correction",
		"status_continuation": statusContinuation,
		"store_revision":      revision,
	}
	if err := schema.Validate(document); err != nil {
		t.Fatalf("strict last-event closure rejected the production status continuation: %v\n%#v", err, document)
	}
	statusContinuation["operation"] = "review.start"
	if err := schema.Validate(document); err == nil {
		t.Fatalf("last-event closure accepted a non-status continuation: %#v", document)
	}
}
