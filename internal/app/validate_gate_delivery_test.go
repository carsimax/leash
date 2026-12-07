package app

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// k9Gates are the delivery gates review validate answers, in order.
var k9Gates = []string{"post-apply", "pre-commit", "pre-push", "pre-pr", "release"}

// k9Contracts are the negotiated integration contracts. The slash in the
// name nests the subtest one level deeper.
var k9Contracts = []string{"lsh.review-integration/v2"}

// k9GateEnv isolates HOME, the Go cache and the temp dir for one test and
// returns the new home.
func k9GateEnv(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("GOCACHE", filepath.Join(home, "go-cache"))
	tmp := filepath.Join(home, "tmp")
	t.Setenv("TMPDIR", tmp)
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		t.Fatal(err)
	}
	return home
}

// k9EmptyRepository creates a git repository with no commit and no upstream.
func k9EmptyRepository(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	if out, err := exec.Command("git", "init", "--quiet", repo).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	return repo
}

// k9GateSchema compiles the published gate result schema.
func k9GateSchema(t *testing.T) *jsonschema.Schema {
	t.Helper()
	raw, err := os.ReadFile("../../contracts/review-integration/v2/schemas/gate-result.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	id, _ := doc["$id"].(string)
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource(id, doc); err != nil {
		t.Fatal(err)
	}
	schema, err := compiler.Compile(id)
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// k9SchemaCheck parses payload for the schema library and validates it.
// A parse failure is fatal; the validation error is returned.
func k9SchemaCheck(t *testing.T, schema *jsonschema.Schema, payload []byte) error {
	t.Helper()
	instance, err := jsonschema.UnmarshalJSON(bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	return schema.Validate(instance)
}

// k9SetReviewMode turns review enforcement on or off for repo.
func k9SetReviewMode(t *testing.T, repo, mode string) {
	t.Helper()
	if out, err := k9Run("review", "mode", mode, "--scope", "global", "--cwd", repo); err != nil {
		t.Fatalf("review mode %s: %v\n%s", mode, err, out)
	}
}

// k9Validate runs a plain review validate for gate.
func k9Validate(repo, gate string) (string, error) {
	return k9Run("review", "validate", "--cwd", repo, "--gate", gate)
}

// k9NegotiatedValidate runs review validate through a negotiated contract.
func k9NegotiatedValidate(repo, contract, gate string) (string, error) {
	return k9Run("review", "validate", "--contract", contract, "--cwd", repo, "--gate", gate)
}

// k9Envelope is the negotiated wrapper around a gate result.
type k9Envelope struct {
	Schema    string          `json:"schema"`
	Contract  string          `json:"contract"`
	Operation string          `json:"operation"`
	Result    json.RawMessage `json:"result"`
}

// k9DecodeMap decodes payload into a generic object.
func k9DecodeMap(t *testing.T, payload []byte) map[string]any {
	t.Helper()
	var decoded map[string]any
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatal(err)
	}
	return decoded
}

// k9OnlyGateContext reports whether context is an object holding exactly the
// gate.
func k9OnlyGateContext(context any, gate string) bool {
	object, ok := context.(map[string]any)
	return ok && len(object) == 1 && object["gate"] == gate
}

func TestRunArgsReviewValidateEnabledUsesUnmanagedDeliveryForEveryGate(t *testing.T) {
	k9GateEnv(t)
	repo := k9EmptyRepository(t)
	if out, err := k9Run("review", "mode", "enable", "--scope", "global", "--cwd", repo); err != nil {
		t.Fatalf("enable receipt-driven development: %v\n%s", err, out)
	}

	const reason = "review enforcement is enabled but no review authority governs this candidate, so delivery follows ordinary repository policy"
	forbidden := []string{`"result":"allow"`, `"allowed":true`, "approved", "receipt", "lineage", "receipt_governed", "disabled"}

	for _, gate := range k9Gates {
		t.Run(gate, func(t *testing.T) {
			out, err := k9Validate(repo, gate)
			if err != nil {
				t.Fatalf("review validate --gate %s: %v\n%s", gate, err, out)
			}
			var result struct {
				Schema   string         `json:"schema"`
				Result   string         `json:"result"`
				Allowed  bool           `json:"allowed"`
				Action   string         `json:"action"`
				Reason   string         `json:"reason"`
				Context  map[string]any `json:"context"`
				Delivery string         `json:"delivery"`
			}
			if err := json.Unmarshal([]byte(out), &result); err != nil {
				t.Fatalf("decode output: %v", err)
			}
			if result.Schema != "lsh.review-gate-result/v1" || result.Result != "invalidated" || result.Allowed ||
				result.Action != "repository-policy" || result.Delivery != "unmanaged" {
				t.Fatalf("non-deciding gate result = %+v\n%s", result, out)
			}
			if result.Reason != reason {
				t.Fatalf("gate reason = %q", result.Reason)
			}
			if len(result.Context) != 1 || result.Context["gate"] != gate {
				t.Fatalf("gate context = %v, want only gate %s", result.Context, gate)
			}

			compact := strings.NewReplacer(" ", "", "\n", "", "\t", "", "\r", "").Replace(strings.ToLower(out))
			for _, word := range forbidden {
				if strings.Contains(compact, word) {
					t.Fatalf("enabled unmanaged output contains forbidden %s:\n%s", word, out)
				}
			}
		})
	}
}

func TestRunArgsReviewValidateNonDecidingNegotiatedAndLegacyRoutes(t *testing.T) {
	k9GateEnv(t)
	repo := k9EmptyRepository(t)
	k9SetReviewMode(t, repo, "enable")

	for _, contract := range k9Contracts {
		t.Run(contract, func(t *testing.T) {
			out, err := k9NegotiatedValidate(repo, contract, "pre-commit")
			if err != nil {
				t.Fatalf("negotiated review validate: %v\n%s", err, out)
			}
			var envelope k9Envelope
			if err := json.Unmarshal([]byte(out), &envelope); err != nil {
				t.Fatal(err)
			}
			if envelope.Contract != contract || envelope.Operation != "review.validate" {
				t.Fatalf("negotiated envelope = %+v", envelope)
			}
			result := k9DecodeMap(t, envelope.Result)
			if result["delivery"] != "unmanaged" || result["action"] != "repository-policy" || result["allowed"] != false {
				t.Fatalf("negotiated gate result = %s", envelope.Result)
			}
		})
	}

	k9SetReviewMode(t, repo, "disable")
	out, err := k9Validate(repo, "pre-commit")
	if err != nil {
		t.Fatalf("disabled review validate: %v\n%s", err, out)
	}
	result := k9DecodeMap(t, []byte(out))
	if result["delivery"] != "disabled/unmanaged" || result["allowed"] != false || result["result"] == "allow" {
		t.Fatalf("disabled non-deciding result = %s", out)
	}
}

func TestRunArgsReviewValidateDoesNotReadOrMutateAuthority(t *testing.T) {
	k9GateEnv(t)
	repo := k9EmptyRepository(t)
	k9SetReviewMode(t, repo, "enable")

	invoke := func() []byte {
		out, err := k9Validate(repo, "pre-push")
		if err != nil {
			t.Fatalf("pre-push without an upstream: %v\n%s", err, out)
		}
		return []byte(out)
	}

	baseline := invoke()

	const residue = "interrupted authority lock residue\n"
	store := filepath.Join(repo, ".git", "lsh", "review-transactions", "v2")
	if err := os.MkdirAll(store, 0o755); err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(store, "LOCK")
	if err := os.WriteFile(lock, []byte(residue), 0o600); err != nil {
		t.Fatal(err)
	}

	if withResidue := invoke(); !bytes.Equal(withResidue, baseline) {
		t.Fatalf("authority residue changed non-deciding gate output:\nbaseline:\n%s\nresidue:\n%s", baseline, withResidue)
	}
	got, err := os.ReadFile(lock)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != residue {
		t.Fatalf("review validate mutated authority residue: %q", got)
	}
}

func TestRunArgsReviewValidateAllGatesRoutesAgreeAndMatchPublishedSchema(t *testing.T) {
	k9GateEnv(t)
	repo := k9EmptyRepository(t)
	k9SetReviewMode(t, repo, "enable")
	schema := k9GateSchema(t)

	for _, gate := range k9Gates {
		t.Run(gate, func(t *testing.T) {
			out, err := k9Validate(repo, gate)
			if err != nil {
				t.Fatalf("plain review validate: %v\n%s", err, out)
			}
			if err := k9SchemaCheck(t, schema, []byte(out)); err != nil {
				t.Fatalf("published gate schema rejected result: %v\n%s", err, out)
			}
			var want map[string]any
			if err := json.Unmarshal([]byte(out), &want); err != nil {
				t.Fatalf("decode gate result: %v\n%s", err, out)
			}
			if gate == "pre-push" && want["delivery"] != "unmanaged" {
				t.Fatalf("empty/no-upstream pre-push result = %s", out)
			}

			for _, contract := range k9Contracts {
				t.Run(contract, func(t *testing.T) {
					out, err := k9NegotiatedValidate(repo, contract, gate)
					if err != nil {
						t.Fatalf("negotiated review validate: %v\n%s", err, out)
					}
					var envelope k9Envelope
					if err := json.Unmarshal([]byte(out), &envelope); err != nil {
						t.Fatal(err)
					}
					if envelope.Contract != contract || envelope.Operation != "review.validate" {
						t.Fatalf("negotiated review validate envelope = %+v", envelope)
					}
					if err := k9SchemaCheck(t, schema, envelope.Result); err != nil {
						t.Fatalf("published gate schema rejected result: %v\n%s", err, envelope.Result)
					}
					if got := k9DecodeMap(t, envelope.Result); !reflect.DeepEqual(got, want) {
						t.Fatalf("negotiated %s result = %v, want %v", contract, got, want)
					}
				})
			}
		})
	}
}

func TestRunArgsReviewValidateDisabledAllGatesAreByteStable(t *testing.T) {
	k9GateEnv(t)
	repo := k9EmptyRepository(t)
	k9SetReviewMode(t, repo, "disable")
	schema := k9GateSchema(t)

	for _, gate := range k9Gates {
		t.Run(gate, func(t *testing.T) {
			var outputs [2]string
			for i := range outputs {
				out, err := k9Validate(repo, gate)
				if err != nil {
					t.Fatalf("disabled review validate: %v\n%s", err, out)
				}
				outputs[i] = out
			}
			if outputs[0] != outputs[1] {
				t.Fatalf("disabled gate output changed:\nfirst:\n%s\nsecond:\n%s", outputs[0], outputs[1])
			}
			if err := k9SchemaCheck(t, schema, []byte(outputs[0])); err != nil {
				t.Fatalf("published gate schema rejected disabled result: %v\n%s", err, outputs[0])
			}
			result := k9DecodeMap(t, []byte(outputs[0]))
			if result["delivery"] != "disabled/unmanaged" || result["allowed"] != false || result["result"] == "allow" ||
				!k9OnlyGateContext(result["context"], gate) {
				t.Fatalf("disabled result = %s", outputs[0])
			}
		})
	}
}
