package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// k13RelativePathPattern is the relative-path pattern published by
// v1/schemas/projection.schema.json. It uses lookaheads, which RE2 cannot
// compile, so the test engine evaluates it by hand.
const k13RelativePathPattern = "^(?!/)(?!.*(?:^|/)\\.\\.(?:/|$)).+$"

// k13ContractRoot resolves the published review-integration tree from the
// package directory.
func k13ContractRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", "contracts", "review-integration"))
	if err != nil {
		t.Fatalf("resolve contract root: %v", err)
	}
	return root
}

// k13ContractURL is the canonical identifier of one published schema file.
func k13ContractURL(version, name string) string {
	return "https://lsh.dev/contracts/review-integration/" + version + "/schemas/" + name
}

// k13ReadJSONDocument reads a published JSON file and decodes it leniently.
func k13ReadJSONDocument(t *testing.T, path string) map[string]any {
	t.Helper()
	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var document map[string]any
	if err := json.Unmarshal(payload, &document); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return document
}

// reviewSchemaRegexp adapts a published schema pattern to the jsonschema
// Regexp interface. A nil re means the pattern is the hand-evaluated
// relative-path pattern.
type reviewSchemaRegexp struct {
	pattern string
	re      *regexp.Regexp
}

func (r reviewSchemaRegexp) String() string { return r.pattern }

func (r reviewSchemaRegexp) MatchString(value string) bool {
	if r.re != nil {
		return r.re.MatchString(value)
	}
	if value == "" || strings.HasPrefix(value, "/") || strings.Contains(value, "\n") {
		return false
	}
	for _, segment := range strings.Split(value, "/") {
		if segment == ".." {
			return false
		}
	}
	return true
}

// reviewSchemaRegexpEngine compiles published patterns with RE2, except the
// relative-path pattern, which it evaluates without a regular expression.
func reviewSchemaRegexpEngine(pattern string) (jsonschema.Regexp, error) {
	if pattern == k13RelativePathPattern {
		return reviewSchemaRegexp{pattern: pattern}, nil
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, err
	}
	return reviewSchemaRegexp{pattern: pattern, re: re}, nil
}

// compileWholeNativeStatusSchema registers every v1 and v2 published schema
// and compiles the v2 schema name (which may carry a JSON pointer fragment).
func compileWholeNativeStatusSchema(t *testing.T, name string) *jsonschema.Schema {
	t.Helper()
	root := k13ContractRoot(t)
	compiler := jsonschema.NewCompiler()
	compiler.UseRegexpEngine(reviewSchemaRegexpEngine)
	for _, version := range []string{"v1", "v2"} {
		paths, err := filepath.Glob(filepath.Join(root, version, "schemas", "*.schema.json"))
		if err != nil {
			t.Fatalf("list %s schemas: %v", version, err)
		}
		for _, path := range paths {
			document := k13ReadJSONDocument(t, path)
			id, ok := document["$id"].(string)
			if !ok {
				t.Fatalf("%s has no string $id", path)
			}
			if err := compiler.AddResource(id, document); err != nil {
				t.Fatalf("register %s: %v", path, err)
			}
		}
	}
	schema, err := compiler.Compile(k13ContractURL("v2", name))
	if err != nil {
		t.Fatalf("compile v2/%s: %v", name, err)
	}
	return schema
}

// validateAgainstPublishedStatusNextTransitionSchema validates payload against
// the $defs.next_transition subtree of one published status schema, without
// compiling the status envelope's projection property.
func validateAgainstPublishedStatusNextTransitionSchema(t *testing.T, version, schemaFile string, payload []byte) {
	t.Helper()
	root := k13ContractRoot(t)
	status := k13ReadJSONDocument(t, filepath.Join(root, version, "schemas", schemaFile))
	defs, ok := status["$defs"].(map[string]any)
	if !ok {
		t.Fatalf("%s has no $defs object", schemaFile)
	}
	nextTransition, ok := defs["next_transition"].(map[string]any)
	if !ok {
		t.Fatalf("%s $defs.next_transition is missing or not an object", schemaFile)
	}

	location := k13ContractURL(version, "_test-next-transition.schema.json")
	synthetic := map[string]any{
		"$schema": status["$schema"],
		"$id":     location,
		"$defs":   defs,
	}
	for key, value := range nextTransition {
		synthetic[key] = value
	}

	compiler := jsonschema.NewCompiler()
	register := func(v, name string, reduce bool) {
		document := k13ReadJSONDocument(t, filepath.Join(root, v, "schemas", name))
		if reduce {
			document = map[string]any{
				"$schema": document["$schema"],
				"$id":     document["$id"],
				"$defs":   document["$defs"],
			}
		}
		if err := compiler.AddResource(k13ContractURL(v, name), document); err != nil {
			t.Fatalf("register %s/%s: %v", v, name, err)
		}
	}
	register("v1", "status-v2.schema.json", true)
	for _, name := range []string{
		"transition-execution.schema.json",
		"targeted-validation-request.schema.json",
		"correction-plan-request.schema.json",
		"artifact-subject.schema.json",
		"start-v2.schema.json",
	} {
		register("v1", name, false)
	}
	if version == "v2" {
		for _, name := range []string{
			"artifact-subject.schema.json",
			"start.schema.json",
			"transition-binding.schema.json",
			"transition-execution.schema.json",
		} {
			register("v2", name, false)
		}
	}
	if err := compiler.AddResource(location, synthetic); err != nil {
		t.Fatalf("register synthetic next_transition schema: %v", err)
	}
	schema, err := compiler.Compile(location)
	if err != nil {
		t.Fatalf("compile next_transition of %s: %v", schemaFile, err)
	}
	var instance any
	if err := json.Unmarshal(payload, &instance); err != nil {
		t.Fatalf("decode emitted transition: %v", err)
	}
	if err := schema.Validate(instance); err != nil {
		t.Fatalf("published next_transition schema (%s) rejected the emitted transition: %v", schemaFile, err)
	}
}

// validateAgainstPublishedNextTransitionSchemaV2 checks the v1 status-v2
// next_transition definition.
func validateAgainstPublishedNextTransitionSchemaV2(t *testing.T, payload []byte) {
	t.Helper()
	validateAgainstPublishedStatusNextTransitionSchema(t, "v1", "status-v2.schema.json", payload)
}

// validateAgainstPublishedNextTransitionSchemaV5 checks the v2 status-v5
// next_transition definition.
func validateAgainstPublishedNextTransitionSchemaV5(t *testing.T, payload []byte) {
	t.Helper()
	validateAgainstPublishedStatusNextTransitionSchema(t, "v2", "status-v5.schema.json", payload)
}
