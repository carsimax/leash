package organicruntime_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Environment variables that tell a re-executed copy of this test binary
// which role it plays. The lsh binary reads none of them.
const (
	organicActorRoleEnvironment    = "LSH_ORGANIC_ACTOR_ROLE"
	organicActorRepoEnvironment    = "LSH_ORGANIC_ACTOR_REPO"
	organicActorPathEnvironment    = "LSH_ORGANIC_ACTOR_PATH"
	organicActorBodyEnvironment    = "LSH_ORGANIC_ACTOR_BODY"
	organicActorMessageEnvironment = "LSH_ORGANIC_ACTOR_MESSAGE"
	organicActorBinaryEnvironment  = "LSH_ORGANIC_ACTOR_BINARY"
	organicTestBinaryEnvironment   = "LSH_ORGANIC_TEST_BINARY"

	organicProviderCaptureFakeAgentEnvironment      = "LSH_ORGANIC_PROVIDER_CAPTURE_FAKE_AGENT"
	organicProviderCaptureFakePayloadEnvironment    = "LSH_ORGANIC_PROVIDER_CAPTURE_FAKE_PAYLOAD"
	organicProviderCaptureFakeFailureEnvironment    = "LSH_ORGANIC_PROVIDER_CAPTURE_FAKE_FAILURE"
	organicProviderCaptureFakeInvocationEnvironment = "LSH_ORGANIC_PROVIDER_CAPTURE_FAKE_INVOCATION"
)

// Actor roles and the markers an actor prints once its commit exists.
const (
	organicActorRoleDirect      = "direct"
	organicActorRoleDelegated   = "delegated"
	organicDirectActorMarker    = "ORGANIC_DIRECT_CANDIDATE_COMMITTED"
	organicDelegatedActorMarker = "ORGANIC_DELEGATED_CANDIDATE_COMMITTED"
)

// Wire vocabulary pinned literally: an end-to-end test asserts what the
// product emits instead of importing the product's own constants.
const (
	organicRiskLow                 = "low"
	organicRiskMedium              = "medium"
	organicRiskHigh                = "high"
	organicStateApproved           = "approved"
	organicStateCorrectionRequired = "correction_required"
	organicGateSchema              = "lsh.review-gate-result/v1"
	organicModeSchema              = "lsh.review-mode/v1"
	organicGateAllow               = "allow"
	organicModeOff                 = "off"
	organicModeOn                  = "on"
	k8ReviewContract               = "lsh.review-integration/v2"
)

// Time limits for every child process the package starts.
const (
	organicLocalTimeout     = 90 * time.Second
	organicSetupTimeout     = 5 * time.Minute
	organicCommandWaitDelay = 10 * time.Second
)

// organicBinary is the lsh binary every journey drives: either the one this
// package built once in TestMain or the one named by LSH_ORGANIC_TEST_BINARY.
var organicBinary string

// k8CaptureInvocation is what the provider-capture fake records about the
// call lsh made to it.
type k8CaptureInvocation struct {
	Agent             string   `json:"agent"`
	Failure           bool     `json:"failure"`
	Payload           string   `json:"payload"`
	Arguments         []string `json:"arguments"`
	OutputLastMessage string   `json:"output_last_message"`
}

// TestMain picks this process's role. A re-executed copy of the test binary
// acts as the provider-capture fake or as an implementing actor; otherwise
// it prepares the lsh binary and runs the tests.
func TestMain(m *testing.M) {
	os.Exit(k8MainCode(m))
}

func k8MainCode(m *testing.M) int {
	if agent := strings.TrimSpace(os.Getenv(organicProviderCaptureFakeAgentEnvironment)); agent != "" {
		return runOrganicProviderCaptureFake(agent)
	}
	if role := strings.TrimSpace(os.Getenv(organicActorRoleEnvironment)); role != "" {
		return runOrganicActor(role)
	}
	if supplied := strings.TrimSpace(os.Getenv(organicTestBinaryEnvironment)); supplied != "" {
		resolved, err := exec.LookPath(supplied)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s=%q does not resolve to an executable: %v\n", organicTestBinaryEnvironment, supplied, err)
			return 1
		}
		organicBinary = resolved
		return m.Run()
	}

	workspace, err := os.MkdirTemp("", "organic-e2e-binary")
	if err != nil {
		fmt.Fprintf(os.Stderr, "create organic binary workspace: %v\n", err)
		return 1
	}
	defer os.RemoveAll(workspace)
	built, err := buildOrganicBinary(workspace)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	organicBinary = built
	return m.Run()
}

// runOrganicActor stands in for an agent that implements a change: it edits
// one file and commits it from its own process.
func runOrganicActor(role string) int {
	repo := os.Getenv(organicActorRepoEnvironment)
	path := os.Getenv(organicActorPathEnvironment)
	body := os.Getenv(organicActorBodyEnvironment)
	message := os.Getenv(organicActorMessageEnvironment)
	if repo == "" || path == "" || message == "" {
		fmt.Fprintln(os.Stderr, "organic actor requires repository, path, and message")
		return 1
	}

	marker := organicDirectActorMarker
	if role == organicActorRoleDelegated {
		marker = organicDelegatedActorMarker
		if err := assertOrganicDelegatedWorkerStaysInRoute(repo); err != nil {
			fmt.Fprintf(os.Stderr, "delegated actor escalated its own route: %v\n", err)
			return 1
		}
	}

	target := filepath.Join(repo, path)
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "organic actor mkdir: %v\n", err)
		return 1
	}
	if err := os.WriteFile(target, []byte(body), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "organic actor write: %v\n", err)
		return 1
	}
	for _, step := range [][]string{{"add", "--", path}, {"commit", "-q", "-m", message}} {
		if _, err := organicGitOutput(context.Background(), repo, step...); err != nil {
			fmt.Fprintf(os.Stderr, "organic actor git: %v\n", err)
			return 1
		}
	}
	fmt.Print(marker)
	return 0
}

// assertOrganicDelegatedWorkerStaysInRoute lets a delegated actor observe
// review authority without changing it: it only reads the review mode.
func assertOrganicDelegatedWorkerStaysInRoute(repo string) error {
	binary := os.Getenv(organicActorBinaryEnvironment)
	if binary == "" {
		return errors.New("delegated actor has no lsh binary to observe authority with")
	}
	ctx, cancel := context.WithTimeout(context.Background(), organicLocalTimeout)
	defer cancel()
	cmd := organicCommandContext(ctx, binary, "review", "mode", "status", "--cwd", repo, "--json")
	cmd.Env = os.Environ()
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("read review mode: %w", err)
	}
	var mode k8ModeResult
	if err := json.Unmarshal(out, &mode); err != nil {
		return fmt.Errorf("decode review mode: %w", err)
	}
	if mode.Schema != organicModeSchema || mode.Operation != "status" {
		return fmt.Errorf("delegated actor read an unexpected authority projection %#v", mode)
	}
	return nil
}

// runOrganicProviderCaptureFake answers lsh's provider call when this binary
// sits on PATH as the agent executable, recording how it was called.
func runOrganicProviderCaptureFake(agent string) int {
	if _, err := io.Copy(io.Discard, os.Stdin); err != nil {
		return 1
	}
	record := k8CaptureInvocation{
		Agent:     agent,
		Failure:   os.Getenv(organicProviderCaptureFakeFailureEnvironment) == "true",
		Payload:   os.Getenv(organicProviderCaptureFakePayloadEnvironment),
		Arguments: os.Args[1:],
	}
	for i, argument := range record.Arguments {
		if argument != "--output-last-message" {
			continue
		}
		if i+1 < len(record.Arguments) {
			record.OutputLastMessage = record.Arguments[i+1]
		}
		break
	}
	encoded, err := json.Marshal(record)
	if err != nil {
		return 1
	}
	if err := os.WriteFile(os.Getenv(organicProviderCaptureFakeInvocationEnvironment), encoded, 0o600); err != nil {
		return 1
	}

	switch {
	case record.Failure, record.Payload == "":
		return 1
	case agent == "claude-code":
		if _, err := os.Stdout.WriteString(record.Payload); err != nil {
			return 1
		}
		return 0
	default:
		return 1
	}
}

// organicModuleRoot is the repository root, two levels above this file.
func organicModuleRoot() (string, error) {
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		return "", errors.New("resolve the organic test source")
	}
	return filepath.Join(filepath.Dir(source), "..", ".."), nil
}

// buildOrganicBinary compiles ./cmd/lsh once for the whole package run.
func buildOrganicBinary(workspace string) (string, error) {
	root, err := organicModuleRoot()
	if err != nil {
		return "", err
	}
	output := filepath.Join(workspace, "lsh")
	ctx, cancel := context.WithTimeout(context.Background(), organicSetupTimeout)
	defer cancel()
	cmd := organicCommandContext(ctx, "go", "build", "-trimpath", "-o", output, "./cmd/lsh")
	cmd.Dir = root
	cmd.Env = os.Environ()
	if combined, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("build the lsh test binary: %w\n%s", err, combined)
	}
	info, err := os.Stat(output)
	if err == nil && !info.Mode().IsRegular() {
		err = fmt.Errorf("mode %v is not a regular file", info.Mode())
	}
	if err != nil {
		return "", fmt.Errorf("built lsh binary %q is unusable: %w", output, err)
	}
	return output, nil
}

// organicCommandContext creates every child process of the package, so a
// child that ignores cancellation cannot hold its pipes open forever.
func organicCommandContext(ctx context.Context, name string, arguments ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, arguments...)
	cmd.WaitDelay = organicCommandWaitDelay
	return cmd
}
