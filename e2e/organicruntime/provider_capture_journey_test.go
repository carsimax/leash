package organicruntime_test

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// k8BindingNames are the collect-binding arguments a provider capture needs.
var k8BindingNames = []string{"lineage", "expected-revision", "target", "repository-context", "lens", "order", "subject-hash"}

// organicProviderStatus asks for the provider-facing status of a lineage;
// an empty lineage is passed through as an explicit empty value.
func organicProviderStatus(t *testing.T, h *organicHarness, lineage, agent string) k8ProviderStatus {
	t.Helper()
	payload := h.gentle("review", "status", "--cwd", h.repo.worktree, "--contract", k8ReviewContract,
		"--agent", agent, "--lineage", lineage, "--next-transition", "--projection", "workspace")
	var status k8ProviderStatus
	if err := json.Unmarshal(payload, &status); err != nil {
		t.Fatalf("decode provider status: %v\n%s", err, payload)
	}
	return status
}

// organicProviderStart follows the START transition a provider is offered.
func organicProviderStart(t *testing.T, h *organicHarness, lineage, agent string) organicStartResult {
	t.Helper()
	status := organicProviderStatus(t, h, lineage, agent)
	if status.NextTransition == nil || status.NextTransition.Execute == nil {
		t.Fatalf("provider START transition = %#v", status.NextTransition)
	}
	execute := status.NextTransition.Execute
	stdout, stderr, err := h.gentleAllowFailure("review", "start", "--cwd", h.repo.worktree,
		"--contract", k8ReviewContract, "--target", execute.argument("target"),
		"--projection", execute.argument("projection"), "--lineage", lineage, "--agent", agent,
		"--consent", "granted", "--focus", "reliability")
	if err != nil {
		t.Fatalf("provider START: %v\nstdout:\n%s\nstderr:\n%s", err, stdout, stderr)
	}
	var started organicStartResult
	if err := json.Unmarshal([]byte(stdout), &started); err != nil {
		t.Fatalf("decode provider START: %v\n%s", err, stdout)
	}
	return started
}

// organicProviderBinding reads the single pending reviewer binding.
func organicProviderBinding(t *testing.T, status k8ProviderStatus) map[string]string {
	t.Helper()
	next := status.NextTransition
	if next == nil || next.Collect == nil || len(next.Collect.Inputs) == 0 {
		t.Fatalf("provider collect transition = %#v", next)
	}
	bindings := make([]map[string]string, 0, len(next.Collect.Inputs))
	for i, input := range next.Collect.Inputs {
		binding := make(map[string]string, len(input.Arguments))
		for _, argument := range input.Arguments {
			binding[argument.Name] = argument.Value
		}
		for _, name := range k8BindingNames {
			if binding[name] == "" {
				t.Fatalf("provider collect binding[%d] missing %q: %#v", i, name, binding)
			}
		}
		bindings = append(bindings, binding)
	}
	if len(bindings) != 1 {
		t.Fatalf("provider collect bindings = %d, want one: %#v", len(bindings), bindings)
	}
	return bindings[0]
}

// k8CaptureFake is a copy of this test binary placed on PATH under the
// agent's executable name; TestMain turns it into the provider fake.
type k8CaptureFake struct {
	agent      string
	failure    bool
	payload    string
	invocation string
	env        []string
}

// organicWriteProviderCaptureFake installs the fake in dir. A nil binding
// selects failure mode, which prints nothing and exits non-zero.
func organicWriteProviderCaptureFake(t *testing.T, dir, binary, agent string, binding map[string]string, paths []string) k8CaptureFake {
	t.Helper()
	fake := k8CaptureFake{
		agent:      agent,
		failure:    binding == nil,
		invocation: filepath.Join(dir, "provider-capture-invocation.json"),
	}
	if !fake.failure {
		encoded, err := json.Marshal(map[string]any{
			"subject_hash": binding["subject-hash"],
			"inspection":   map[string]any{"status": "completed", "paths": paths},
			"findings":     []any{},
			"evidence":     []string{"inspected the complete frozen candidate"},
		})
		if err != nil {
			t.Fatal(err)
		}
		fake.payload = string(encoded) + "\n"
	}
	failure := "false"
	if fake.failure {
		failure = "true"
	}
	fake.env = []string{
		"PATH=" + dir + string(os.PathListSeparator) + os.Getenv("PATH"),
		organicProviderCaptureFakeAgentEnvironment + "=" + agent,
		organicProviderCaptureFakePayloadEnvironment + "=" + fake.payload,
		organicProviderCaptureFakeFailureEnvironment + "=" + failure,
		organicProviderCaptureFakeInvocationEnvironment + "=" + fake.invocation,
	}

	source, err := os.Open(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	target := filepath.Join(dir, binary)
	copied, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(copied, source); err != nil {
		copied.Close()
		t.Fatal(err)
	}
	if err := copied.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(target, 0o755); err != nil {
		t.Fatal(err)
	}
	return fake
}

// assertInvoked proves lsh really called the fake, the way the compiled
// adapter for the agent is meant to.
func (f k8CaptureFake) assertInvoked(t *testing.T) {
	t.Helper()
	data, err := os.ReadFile(f.invocation)
	if err != nil {
		t.Fatalf("provider capture fake was not invoked: %v", err)
	}
	var record k8CaptureInvocation
	if err := json.Unmarshal(data, &record); err != nil {
		t.Fatalf("decode provider capture fake invocation: %v\n%s", err, data)
	}
	if record.Agent != f.agent || record.Failure != f.failure {
		t.Fatalf("provider capture fake invocation = %#v, want agent=%q failure=%t", record, f.agent, f.failure)
	}
	if !f.failure && record.Payload != f.payload {
		t.Fatalf("provider capture fake payload = %q, want %q", record.Payload, f.payload)
	}
	switch f.agent {
	case "claude-code":
		if record.OutputLastMessage != "" {
			t.Fatalf("Claude fake received --output-last-message=%q", record.OutputLastMessage)
		}
	default:
		t.Fatalf("unsupported provider capture fake agent %q", f.agent)
	}
}

// k8RunProviderCapture runs capture-result for a binding with the fake
// first on PATH (the later PATH entry wins).
func k8RunProviderCapture(t *testing.T, h *organicHarness, agent string, binding map[string]string, fake k8CaptureFake) (string, string, error) {
	t.Helper()
	return runOrganicCommand(t, organicBinary, h.repo.worktree, slices.Concat(h.environment(), fake.env),
		"review", "capture-result", "--agent", agent,
		"--repository-context", binding["repository-context"],
		"--expected-revision", binding["expected-revision"],
		"--lineage", binding["lineage"],
		"--target", binding["target"],
		"--lens", binding["lens"],
		"--order", binding["order"])
}

type k8ProviderRow struct {
	name   string
	agent  string
	binary string
}

func TestNativeProviderCaptureResultCLIUsesCompiledAdapters(t *testing.T) {
	for _, row := range []k8ProviderRow{{name: "Claude", agent: "claude-code", binary: "claude"}} {
		t.Run(row.name, func(t *testing.T) {
			h := newOrganicHarness(t)
			const candidate = "internal/provider/candidate.go"
			h.writeFiles(map[string]string{candidate: "package provider\n\nfunc Value() int { return 1 }\n"})
			lineage := "provider-capture-" + row.agent

			started := organicProviderStart(t, h, lineage, row.agent)
			if len(started.SelectedLenses) != 1 {
				t.Fatalf("selected lenses = %v, want one", started.SelectedLenses)
			}
			binding := organicProviderBinding(t, organicProviderStatus(t, h, lineage, row.agent))
			fake := organicWriteProviderCaptureFake(t, t.TempDir(), row.binary, row.agent, binding, []string{candidate})

			stdout, stderr, err := k8RunProviderCapture(t, h, row.agent, binding, fake)
			fake.assertInvoked(t)
			if err != nil {
				t.Fatalf("provider capture: %v\nstdout:\n%s\nstderr:\n%s", err, stdout, stderr)
			}
			var finalized organicFinalizeResult
			if err := json.Unmarshal([]byte(stdout), &finalized); err != nil {
				t.Fatalf("decode terminal provider capture: %v\n%s", err, stdout)
			}
			if finalized.Operation != "review/capture-result" || finalized.State != organicStateApproved {
				t.Fatalf("provider capture did not close the clean review: %#v", finalized)
			}
			h.assertReviewAcknowledgedAndBurned(lineage, finalized)
		})
	}
}

func TestNativeProviderCaptureFailureReoffersTheSameBinding(t *testing.T) {
	for _, row := range []k8ProviderRow{{name: "claude-code", agent: "claude-code", binary: "claude"}} {
		t.Run(row.name, func(t *testing.T) {
			h := newOrganicHarness(t)
			h.writeFiles(map[string]string{"internal/provider/failure.go": "package provider\n\nfunc Failure() int { return 1 }\n"})
			lineage := "provider-failure-" + row.agent
			organicProviderStart(t, h, lineage, row.agent)
			before := organicProviderBinding(t, organicProviderStatus(t, h, lineage, row.agent))

			fake := organicWriteProviderCaptureFake(t, t.TempDir(), row.binary, row.agent, nil, nil)
			_, _, err := k8RunProviderCapture(t, h, row.agent, before, fake)
			fake.assertInvoked(t)
			if err == nil {
				t.Fatal("provider transport failure unexpectedly captured a result")
			}

			after := organicProviderBinding(t, organicProviderStatus(t, h, lineage, row.agent))
			for _, name := range k8BindingNames {
				if before[name] != after[name] {
					t.Fatalf("failure changed pending %s: before=%q after=%q", name, before[name], after[name])
				}
			}
		})
	}
}
