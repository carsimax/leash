package reviewerprovider_test

import (
	"bytes"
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

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewerprovider"
)

// contractFixedArguments is the argument vector every reviewer launch starts
// with, up to and including the --system-prompt flag; the system prompt text
// that follows it is prose and is only required to be one non-empty argument.
var contractFixedArguments = []string{
	"--print", "--output-format", "text", "--tools", "",
	"--permission-mode", "dontAsk", "--no-session-persistence",
	"--setting-sources", "",
	"--system-prompt",
}

func contractSHA(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

func TestContractConstants(t *testing.T) {
	if reviewerprovider.RoleLens != "lens" || reviewerprovider.RoleRefuter != "refuter" || reviewerprovider.RoleTargetedValidator != "targeted-validator" {
		t.Fatalf("roles = %q %q %q", reviewerprovider.RoleLens, reviewerprovider.RoleRefuter, reviewerprovider.RoleTargetedValidator)
	}
	if reviewerprovider.TransportCapability != "lsh.provider-transport/v1" {
		t.Fatalf("TransportCapability = %q", reviewerprovider.TransportCapability)
	}
	if reviewerprovider.ApprovedRuntimeContextBudget != 204800 {
		t.Fatalf("ApprovedRuntimeContextBudget = %d, want 204800", reviewerprovider.ApprovedRuntimeContextBudget)
	}
}

func TestContractRuntimeContextBudgetIsTheSameForEveryIdentity(t *testing.T) {
	for _, agent := range []model.AgentID{"claude-code", "", "Claude-Code", "opencode", " claude-code"} {
		if got := reviewerprovider.RuntimeContextBudget(agent); got != 204800 {
			t.Errorf("RuntimeContextBudget(%q) = %d, want 204800", agent, got)
		}
	}
}

func TestContractRuntimeRegistry(t *testing.T) {
	identities := reviewerprovider.RegisteredRuntimeIdentities()
	if !reflect.DeepEqual(identities, []string{"claude-code"}) {
		t.Fatalf("RegisteredRuntimeIdentities() = %v", identities)
	}
	identities[0] = "mutated"
	if again := reviewerprovider.RegisteredRuntimeIdentities(); !reflect.DeepEqual(again, []string{"claude-code"}) {
		t.Fatalf("RegisteredRuntimeIdentities() shares its backing array: %v", again)
	}
	if reviewerprovider.RegisteredRuntime("mutated") {
		t.Fatal("mutating the returned slice registered a runtime")
	}

	for agent, want := range map[model.AgentID]bool{
		"claude-code": true, "": false, "Claude-Code": false, "claude-code ": false, " claude-code": false, "claude": false, "opencode": false,
	} {
		if got := reviewerprovider.RegisteredRuntime(agent); got != want {
			t.Errorf("RegisteredRuntime(%q) = %v, want %v", agent, got, want)
		}
		if got := reviewerprovider.CapturesInProcess(agent); got != want {
			t.Errorf("CapturesInProcess(%q) = %v, want %v", agent, got, want)
		}
	}
}

func TestContractRefuterProbeNoteAndInstruction(t *testing.T) {
	for agent, want := range map[model.AgentID]string{
		"claude-code": "probe unavailable on claude-code",
		"other":       "probe unavailable on other",
		"":            "probe unavailable on an unspecified runtime",
		" ":           "probe unavailable on  ",
	} {
		if got := reviewerprovider.RefuterProbeUnavailableNote(agent); got != want {
			t.Errorf("RefuterProbeUnavailableNote(%q) = %q, want %q", agent, got, want)
		}
		instruction := reviewerprovider.RefuterProbeInstruction(agent)
		if !strings.Contains(instruction, `"`+want+`"`) {
			t.Errorf("RefuterProbeInstruction(%q) = %q, want the quoted note %q", agent, instruction, want)
		}
		if !strings.Contains(instruction, "proof_refs") || strings.Contains(instruction, "\n") {
			t.Errorf("RefuterProbeInstruction(%q) = %q, want one paragraph naming proof_refs", agent, instruction)
		}
	}
}

func TestContractRoleContracts(t *testing.T) {
	want := []struct {
		role                               reviewerprovider.Role
		request, result, slot, schema      string
		instruction                        bool
		schemaDigest                       string
		schemaTitle                        string
		schemaRequired                     []string
		schemaIsOneLine, schemaHasExamples bool
	}{
		{
			role: reviewerprovider.RoleLens, request: "lsh.review-lens-context/v1",
			result: "https://lsh.dev/schema/review/reviewer/v1", slot: "selected-lens", schema: reviewerprovider.LensResultSchema,
			schemaDigest: "7f8f9059980e7d929fad6608d3703e51668e9d3b59b4568cd7b81bfc6a3f51c5", schemaTitle: "lsh reviewer result",
			schemaRequired: []string{"inspection", "findings", "evidence"}, schemaHasExamples: true,
		},
		{
			role: reviewerprovider.RoleRefuter, request: "lsh.review-provider-refuter-request/v1",
			result: "https://lsh.dev/schema/review/refuter/v1", slot: "transaction-refuter-batch", schema: reviewerprovider.RefuterResultSchema,
			instruction: true, schemaDigest: "4e1e205afa596c825f3073942654a9bce18e9132a0be833ca7814d07288603a7", schemaTitle: "lsh refuter result",
			schemaRequired: []string{"refuter_request_hash", "results"}, schemaIsOneLine: true, schemaHasExamples: true,
		},
		{
			role: reviewerprovider.RoleTargetedValidator, request: "lsh.review-targeted-validation-request/v1",
			result: "https://lsh.dev/schema/review/validator/v1", slot: "correction-targeted-validator", schema: reviewerprovider.TargetedValidatorResultSchema,
			instruction: true, schemaDigest: "7271f667b058dd45c90a6643297a87370587c57fcf4ea79b17615755833bbd77", schemaTitle: "lsh targeted validator result",
			schemaRequired:  []string{"targeted_validation_request_hash", "correction_target_identity", "original_criteria", "correction_regression", "follow_ups"},
			schemaIsOneLine: true, schemaHasExamples: true,
		},
	}

	contracts := reviewerprovider.Contracts()
	if len(contracts) != len(want) {
		t.Fatalf("Contracts() has %d entries, want %d", len(contracts), len(want))
	}
	for index, expected := range want {
		contract := contracts[index]
		if contract.Role != expected.role || contract.ID != string(expected.role) {
			t.Fatalf("contract %d = role %q id %q, want %q", index, contract.Role, contract.ID, expected.role)
		}
		if contract.RequestSchemaID != expected.request || contract.ResultSchemaID != expected.result || contract.StorageSlot != expected.slot {
			t.Errorf("%s: request %q result %q slot %q", expected.role, contract.RequestSchemaID, contract.ResultSchemaID, contract.StorageSlot)
		}
		if !reflect.DeepEqual(contract.RequiredCapabilities, []string{"lsh.provider-transport/v1"}) {
			t.Errorf("%s: RequiredCapabilities = %v", expected.role, contract.RequiredCapabilities)
		}
		if contract.ResultLimit != 4194304 {
			t.Errorf("%s: ResultLimit = %d, want 4194304", expected.role, contract.ResultLimit)
		}
		if string(contract.ResultSchema) != expected.schema {
			t.Errorf("%s: ResultSchema differs from its exported constant", expected.role)
		}
		if got := contract.PromptInstruction != ""; got != expected.instruction {
			t.Errorf("%s: has a prompt instruction = %v, want %v", expected.role, got, expected.instruction)
		}

		if got := contractSHA(expected.schema); got != expected.schemaDigest {
			t.Errorf("%s: result schema sha256 = %s, want %s (the schema bytes are a published wire format)", expected.role, got, expected.schemaDigest)
		}
		if got := !strings.Contains(expected.schema, "\n"); got != expected.schemaIsOneLine {
			t.Errorf("%s: schema is one line = %v, want %v", expected.role, got, expected.schemaIsOneLine)
		}
		var document struct {
			Schema               string            `json:"$schema"`
			ID                   string            `json:"$id"`
			Title                string            `json:"title"`
			Type                 string            `json:"type"`
			AdditionalProperties *bool             `json:"additionalProperties"`
			Required             []string          `json:"required"`
			Examples             []json.RawMessage `json:"examples"`
		}
		if err := json.Unmarshal([]byte(expected.schema), &document); err != nil {
			t.Fatalf("%s: schema is not JSON: %v", expected.role, err)
		}
		if document.Schema != "https://json-schema.org/draft/2020-12/schema" || document.ID != expected.result ||
			document.Title != expected.schemaTitle || document.Type != "object" ||
			document.AdditionalProperties == nil || *document.AdditionalProperties {
			t.Errorf("%s: schema header = %+v", expected.role, document)
		}
		if !reflect.DeepEqual(document.Required, expected.schemaRequired) {
			t.Errorf("%s: schema required = %v, want %v", expected.role, document.Required, expected.schemaRequired)
		}
		if got := len(document.Examples) > 0; got != expected.schemaHasExamples {
			t.Errorf("%s: schema has examples = %v", expected.role, got)
		}

		found, err := reviewerprovider.ContractFor(expected.role)
		if err != nil || !reflect.DeepEqual(found, contract) {
			t.Errorf("ContractFor(%q) = %+v, %v; want the Contracts() entry", expected.role, found.ID, err)
		}
	}
}

func TestContractRefuterInstructionEmbedsSeverityRules(t *testing.T) {
	if reviewerprovider.SeverityRules == "" || strings.Contains(reviewerprovider.SeverityRules, "\n") {
		t.Fatalf("SeverityRules must be one non-empty paragraph, got %q", reviewerprovider.SeverityRules)
	}
	refuter, err := reviewerprovider.ContractFor(reviewerprovider.RoleRefuter)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(refuter.PromptInstruction, reviewerprovider.SeverityRules) != 1 {
		t.Fatal("the refuter instruction must carry SeverityRules verbatim, once")
	}
	if !strings.Contains(refuter.PromptInstruction, "\n\n"+reviewerprovider.SeverityRules) {
		t.Fatal("SeverityRules must open the refuter instruction's second paragraph")
	}
	validator, err := reviewerprovider.ContractFor(reviewerprovider.RoleTargetedValidator)
	if err != nil {
		t.Fatal(err)
	}
	// The command recipe is syntax another command parses, not prose.
	for _, token := range []string{
		"lsh review inspect-candidate --purpose targeted-validation",
		"--lineage <validation_request.lineage_id>",
		"--expected-revision <validation_request.expected_revision>",
		"--target <validation_request.correction_target_identity>",
		"--request-hash <validation_request.request_hash>",
		"--repository-context <repository_context>",
		"--operation <name-status|numstat|stat|patch|object>",
		"--path-index <n>", "--side base|candidate", "`--lens`", "`--order`",
		"targeted_validation_request_hash", "correction_target_identity", "original_criteria", "correction_regression", "follow_ups",
		"inspection.status", "inspection.reason", `"unavailable"`,
	} {
		if !strings.Contains(validator.PromptInstruction, token) {
			t.Errorf("targeted validator instruction lacks %q", token)
		}
	}
}

func TestContractContractsReturnsIndependentCopies(t *testing.T) {
	first := reviewerprovider.Contracts()
	for index := range first {
		first[index].ResultSchema[0] = 'X'
		first[index].RequiredCapabilities[0] = "mutated"
		first[index].ID = "mutated"
	}
	one, err := reviewerprovider.ContractFor(reviewerprovider.RoleLens)
	if err != nil {
		t.Fatal(err)
	}
	one.ResultSchema[1] = 'Y'
	one.RequiredCapabilities[0] = "mutated too"

	for _, contract := range reviewerprovider.Contracts() {
		if contract.ID != string(contract.Role) || contract.ResultSchema[0] != '{' ||
			!reflect.DeepEqual(contract.RequiredCapabilities, []string{reviewerprovider.TransportCapability}) {
			t.Fatalf("a caller's mutation reached the registry: %q %q %v", contract.ID, contract.ResultSchema[:2], contract.RequiredCapabilities)
		}
	}
	if string(reviewerprovider.Contracts()[0].ResultSchema) != reviewerprovider.LensResultSchema {
		t.Fatal("the lens schema changed after a caller mutated a copy")
	}
}

func TestContractContractForUnknownRole(t *testing.T) {
	for role, message := range map[reviewerprovider.Role]string{
		"":         `unsupported reviewer provider role ""`,
		"Lens":     `unsupported reviewer provider role "Lens"`,
		"reviewer": `unsupported reviewer provider role "reviewer"`,
	} {
		contract, err := reviewerprovider.ContractFor(role)
		if err == nil || err.Error() != message {
			t.Errorf("ContractFor(%q) error = %v, want %q", role, err, message)
		}
		if !reflect.DeepEqual(contract, reviewerprovider.Contract{}) {
			t.Errorf("ContractFor(%q) = %+v, want the zero contract", role, contract)
		}
	}
}

func TestContractInvocationCopiesAtEveryBoundary(t *testing.T) {
	var zero reviewerprovider.Invocation
	if got := zero.Prompt(); len(got) != 0 {
		t.Fatalf("zero Invocation prompt = %q", got)
	}
	if got := reviewerprovider.NewInvocation(nil).Prompt(); len(got) != 0 {
		t.Fatalf("NewInvocation(nil) prompt = %q", got)
	}

	source := []byte("first\x00\xff")
	original := reviewerprovider.NewInvocation(source)
	source[0] = 'X'

	replacement := []byte("second")
	derived := original.WithPrompt(replacement)
	replacement[0] = 'X'

	if got := original.Prompt(); !bytes.Equal(got, []byte("first\x00\xff")) {
		t.Fatalf("original prompt = %q after WithPrompt and caller mutation", got)
	}
	if got := derived.Prompt(); !bytes.Equal(got, []byte("second")) {
		t.Fatalf("derived prompt = %q", got)
	}
	leaked := derived.Prompt()
	leaked[0] = 'Y'
	if got := derived.Prompt(); !bytes.Equal(got, []byte("second")) {
		t.Fatalf("Prompt() exposed the stored bytes: %q", got)
	}
	if got := original.WithPrompt(nil).Prompt(); len(got) != 0 {
		t.Fatalf("WithPrompt(nil) prompt = %q", got)
	}
}

// contractStub writes an executable named claude that records its argument
// vector (one argument per line), working directory, the number of entries in
// that directory and its stdin under record, then runs body.
func contractStub(t *testing.T, body string) (binary, record string) {
	t.Helper()
	record = t.TempDir()
	binary = filepath.Join(t.TempDir(), "claude")
	script := "#!/bin/sh\n" +
		"for a in \"$@\"; do printf '%s\\n' \"$a\"; done > '" + record + "/arguments'\n" +
		"pwd -P > '" + record + "/cwd'\n" +
		"set -- * .[!.]*\n" +
		"for entry in \"$@\"; do [ -e \"$entry\" ] && printf 'x' ; done > '" + record + "/entries'\n" +
		"/bin/cat > '" + record + "/stdin'\n" +
		body + "\n"
	if err := os.WriteFile(binary, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	// The scratch directory is created under the process temp directory.
	t.Setenv("TMPDIR", t.TempDir())
	return binary, record
}

func contractRecord(t *testing.T, record, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(record, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func contractArguments(t *testing.T, record string) []string {
	t.Helper()
	return strings.Split(strings.TrimSuffix(contractRecord(t, record, "arguments"), "\n"), "\n")
}

func TestContractNewClaudeAdapterDefaults(t *testing.T) {
	adapter := reviewerprovider.NewClaudeAdapter()
	if adapter == nil || adapter.LookPath == nil || adapter.Model != "" || adapter.Effort != "" {
		t.Fatalf("NewClaudeAdapter() = %+v", adapter)
	}
	var _ reviewerprovider.Adapter = adapter
}

func TestContractClaudeAdapterLookupFailure(t *testing.T) {
	cause := errors.New("no such binary")
	var asked []string
	adapter := &reviewerprovider.ClaudeAdapter{LookPath: func(name string) (string, error) {
		asked = append(asked, name)
		return "", cause
	}}
	raw, err := adapter.Review(context.Background(), reviewerprovider.NewInvocation([]byte("prompt")))
	if raw != nil || err == nil || err.Error() != "claude reviewer transport unavailable: no such binary" || !errors.Is(err, cause) {
		t.Fatalf("Review() = %q, %v", raw, err)
	}
	if !reflect.DeepEqual(asked, []string{"claude"}) {
		t.Fatalf("LookPath was asked for %v, want one lookup of \"claude\"", asked)
	}
}

func TestContractClaudeAdapterLaunch(t *testing.T) {
	binary, record := contractStub(t, `printf 'raw\000out\377\n  '`)
	adapter := &reviewerprovider.ClaudeAdapter{LookPath: func(string) (string, error) { return binary, nil }}
	prompt := []byte("provider prompt\nsecond line\x00")

	raw, err := adapter.Review(context.Background(), reviewerprovider.NewInvocation(prompt))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw, []byte("raw\x00out\xff\n  ")) {
		t.Fatalf("Review() = %q, want the child's stdout byte for byte", raw)
	}
	if got := contractRecord(t, record, "stdin"); got != string(prompt) {
		t.Fatalf("child stdin = %q, want the prompt", got)
	}

	arguments := contractArguments(t, record)
	if len(arguments) != len(contractFixedArguments)+1 || !reflect.DeepEqual(arguments[:len(contractFixedArguments)], contractFixedArguments) {
		t.Fatalf("arguments = %q, want %q plus the system prompt", arguments, contractFixedArguments)
	}
	if strings.TrimSpace(arguments[len(arguments)-1]) == "" {
		t.Fatal("the system prompt argument is empty")
	}
	for _, argument := range arguments {
		if strings.Contains(argument, "provider prompt") || argument == "--bare" {
			t.Fatalf("arguments = %q carry the prompt or --bare", arguments)
		}
	}

	scratch := strings.TrimSpace(contractRecord(t, record, "cwd"))
	temp, err := filepath.EvalSymlinks(os.Getenv("TMPDIR"))
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(scratch) != temp || !strings.HasPrefix(filepath.Base(scratch), "lsh-claude-reviewer-") {
		t.Fatalf("child working directory = %q, want lsh-claude-reviewer-* under %q", scratch, temp)
	}
	if got := contractRecord(t, record, "entries"); got != "" {
		t.Fatalf("scratch directory held %d entries at launch, want none", len(got))
	}
	if _, err := os.Lstat(scratch); !os.IsNotExist(err) {
		t.Fatalf("scratch directory after Review: %v, want removed", err)
	}
}

func TestContractClaudeAdapterModelAndEffortArguments(t *testing.T) {
	for _, tc := range []struct {
		name   string
		model  model.ClaudeModelAlias
		effort model.ClaudeEffort
		want   []string
	}{
		{"no model", "", model.ClaudeEffortHigh, nil},
		{"unknown model", "gpt", model.ClaudeEffortHigh, nil},
		{"model only", model.ClaudeModelSonnet, model.ClaudeEffortDefault, []string{"--model", "sonnet"}},
		{"model and effort", model.ClaudeModelOpus, model.ClaudeEffortHigh, []string{"--model", "opus", "--effort", "high"}},
		{"unknown effort", model.ClaudeModelHaiku, "extreme", []string{"--model", "haiku"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			binary, record := contractStub(t, "")
			adapter := &reviewerprovider.ClaudeAdapter{
				LookPath: func(string) (string, error) { return binary, nil },
				Model:    tc.model, Effort: tc.effort,
			}
			raw, err := adapter.Review(context.Background(), reviewerprovider.NewInvocation([]byte("p")))
			if err != nil {
				t.Fatal(err)
			}
			if len(raw) != 0 {
				t.Fatalf("Review() = %q, want no bytes from a silent child", raw)
			}
			arguments := contractArguments(t, record)
			tail := arguments[len(contractFixedArguments)+1:]
			if len(tail) == 0 {
				tail = nil
			}
			if !reflect.DeepEqual(tail, tc.want) {
				t.Fatalf("arguments after the system prompt = %q, want %q", tail, tc.want)
			}
		})
	}
}

func TestContractClaudeAdapterZeroValueResolvesClaudeFromPath(t *testing.T) {
	binary, record := contractStub(t, "printf found")
	t.Setenv("PATH", filepath.Dir(binary))
	raw, err := (&reviewerprovider.ClaudeAdapter{}).Review(context.Background(), reviewerprovider.NewInvocation([]byte("p")))
	if err != nil || string(raw) != "found" {
		t.Fatalf("Review() = %q, %v", raw, err)
	}
	if got := contractRecord(t, record, "stdin"); got != "p" {
		t.Fatalf("child stdin = %q", got)
	}
}

func TestContractClaudeAdapterFailureDetail(t *testing.T) {
	long := strings.Repeat("a", 600)
	for _, tc := range []struct {
		name, body, want string
	}{
		{"stderr is used unchanged", `printf ' two\n lines \n' >&2; printf 'ignored'; exit 3`,
			"claude reviewer transport failed: exit status 3:  two\n lines \n"},
		{"blank stderr falls back to the first stdout line", `printf ' \n\t' >&2; printf '\n  Not   logged\tin \nsecond line\n'; exit 1`,
			"claude reviewer transport failed: exit status 1: Not logged in"},
		{"nothing printed", `exit 7`, "claude reviewer transport failed: exit status 7: "},
		{"long stdout line is cut at 512 bytes", `printf '` + long + `'; exit 1`,
			"claude reviewer transport failed: exit status 1: " + strings.Repeat("a", 512)},
		{"a rune split by the cut is dropped", `printf '` + strings.Repeat("a", 511) + `é'; exit 1`,
			"claude reviewer transport failed: exit status 1: " + strings.Repeat("a", 511)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			binary, _ := contractStub(t, tc.body)
			adapter := &reviewerprovider.ClaudeAdapter{LookPath: func(string) (string, error) { return binary, nil }}
			raw, err := adapter.Review(context.Background(), reviewerprovider.NewInvocation([]byte("p")))
			if raw != nil || err == nil || err.Error() != tc.want {
				t.Fatalf("Review() = %q, %q; want %q", raw, err, tc.want)
			}
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatalf("the transport failure does not wrap the process error: %v", err)
			}
			entries, readErr := os.ReadDir(os.Getenv("TMPDIR"))
			if readErr != nil || len(entries) != 0 {
				t.Fatalf("scratch left behind after a failure: %v, %v", entries, readErr)
			}
		})
	}
}

func TestContractClaudeAdapterUnlaunchableBinary(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	missing := filepath.Join(t.TempDir(), "claude")
	adapter := &reviewerprovider.ClaudeAdapter{LookPath: func(string) (string, error) { return missing, nil }}
	raw, err := adapter.Review(context.Background(), reviewerprovider.NewInvocation([]byte("p")))
	if raw != nil || err == nil || !strings.HasPrefix(err.Error(), "claude reviewer transport failed: ") || !strings.HasSuffix(err.Error(), ": ") {
		t.Fatalf("Review() = %q, %v; want a transport failure with an empty detail", raw, err)
	}
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("error %v does not wrap the launch failure", err)
	}
}
