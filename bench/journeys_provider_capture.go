package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Journey j105: a compiled Claude provider capture that fails on transport
// leaves the exact pending binding in place, and the retry against that same
// binding closes the review.

const providerCaptureRetryLineage = "compiled-provider-capture-retry"

var (
	providerCaptureRetryStatusCapability = &Capability{
		Verb:  []string{"review", "status"},
		Flags: []string{"--cwd", "--contract", "--agent", "--lineage", "--next-transition"},
	}
	providerCaptureRetryCapability = &Capability{
		Verb:  []string{"review", "capture-result"},
		Flags: []string{"--agent", "--repository-context", "--expected-revision", "--lineage", "--target", "--lens", "--order"},
	}
)

// b8ProviderAttemptsKey is the Scratch slot holding the launcher's attempts
// file path.
const b8ProviderAttemptsKey = "provider-capture-attempts"

// b8FakeClaudeLauncher fails its first invocation and afterwards answers the
// first prompt line's subject_hash (the greedy sed takes a line's last one).
const b8FakeClaudeLauncher = `#!/bin/sh
set -eu
prompt="$0.prompt"
attempts="$0.attempts"
cat > "$prompt"
attempt=0
if [ -f "$attempts" ]; then attempt=$(cat "$attempts"); fi
attempt=$((attempt + 1))
printf '%s\n' "$attempt" > "$attempts"
if [ "$attempt" -eq 1 ]; then exit 1; fi
subject=$(sed -n 's/.*"subject_hash":"\([^"]*\)".*/\1/p' "$prompt" | head -n 1)
test -n "$subject"
printf '{"subject_hash":"%s","inspection":{"status":"completed","paths":["candidate.go"]},"findings":[],"evidence":["inspected the complete frozen candidate"]}\n' "$subject"
`

func providerCaptureRetryJourneys() []Journey {
	return []Journey{{
		ID:     "j105-compiled-provider-capture-retries-same-binding",
		Title:  "Compiled provider capture retries the same pending binding after a transport failure",
		Source: "issue #3138: Go owns provider capture binding and retry lifecycle",
		Review: reviewOptedIn,
		Steps: []Step{
			{Name: "fixture: isolated Claude provider fake", Fixture: providerCaptureRetryFixture},
			{Name: "fixture: stage candidate", Fixture: stageWaveCandidate},
			{Name: "negotiate and start the Claude provider review", Requires: providerCaptureRetryStatusCapability, Composite: startProviderCaptureRetry},
			{Name: "failed provider capture preserves the exact pending binding and its retry closes", Requires: providerCaptureRetryCapability, Composite: retryProviderCapture},
			{Name: "the final provider capture awaits exact acknowledgement before it burns the completed lineage", Requires: statusCapability, Composite: func(r *journeyRun) error {
				return requireAtomicLineageAcknowledged(r, providerCaptureRetryLineage, "--agent", "claude-code")
			}},
		},
	}}
}

// providerCaptureRetryFixture installs the fake claude launcher first on PATH
// and records where it counts its attempts.
func providerCaptureRetryFixture(sandbox *Sandbox) error {
	if err := baseRepo(sandbox); err != nil {
		return err
	}
	dir := filepath.Join(sandbox.Root, "provider-bin")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	launcher := filepath.Join(dir, "claude")
	if err := os.WriteFile(launcher, []byte(b8FakeClaudeLauncher), 0o755); err != nil {
		return err
	}
	if err := os.Chmod(launcher, 0o755); err != nil {
		return err
	}
	sandbox.PathOverride = dir
	if sandbox.Scratch == nil {
		sandbox.Scratch = map[string]string{}
	}
	sandbox.Scratch[b8ProviderAttemptsKey] = launcher + ".attempts"
	return nil
}

// providerCaptureRetryStatus reads the Claude-bound STATUS and returns the
// exact bytes of its single pending collect input, or nil without one.
func providerCaptureRetryStatus(r *journeyRun) (statusEnvelope, json.RawMessage, error) {
	var status statusEnvelope
	observation := r.run([]string{"review", "status", "--cwd", r.sandbox.Repo, "--contract", reviewContractV2,
		"--agent", "claude-code", "--lineage", providerCaptureRetryLineage, "--next-transition"}, false)
	if observation.ExitCode != 0 {
		return status, nil, fmt.Errorf("provider STATUS exited %d: %s", observation.ExitCode, firstLine(observation.Stderr))
	}
	if err := json.Unmarshal([]byte(observation.Stdout), &status); err != nil {
		return status, nil, fmt.Errorf("decode provider STATUS: %v", err)
	}
	var exact struct {
		NextTransition struct {
			Collect struct {
				Inputs []json.RawMessage `json:"inputs"`
			} `json:"collect"`
		} `json:"next_transition"`
	}
	if err := json.Unmarshal([]byte(observation.Stdout), &exact); err != nil {
		return status, nil, fmt.Errorf("decode exact provider STATUS binding: %v", err)
	}
	if inputs := exact.NextTransition.Collect.Inputs; len(inputs) == 1 {
		return status, inputs[0], nil
	}
	return status, nil, nil
}

// startProviderCaptureRetry runs the negotiated START with consent granted
// and the Claude agent binding it must already carry.
func startProviderCaptureRetry(r *journeyRun) error {
	status, _, err := providerCaptureRetryStatus(r)
	if err != nil {
		return err
	}
	if status.NextTransition.Kind != "execute" || status.NextTransition.Execute.Operation != "review.start" {
		return fmt.Errorf("provider START transition = %+v", status.NextTransition)
	}
	argv, err := printedCommandArguments(status.NextTransition.Execute.Command)
	if err != nil {
		return err
	}
	consented, agent := false, false
	for index, word := range argv {
		switch word {
		case "--consent=relay":
			argv[index] = "--consent=granted"
			consented = true
		case "--agent=claude-code":
			agent = true
		}
	}
	if !consented || !agent {
		return fmt.Errorf("provider START did not carry the negotiated Claude binding: %v", argv)
	}
	observation := r.run(append(argv, "--focus", "reliability"), false)
	if observation.ExitCode != 0 {
		return fmt.Errorf("provider START failed: %s", firstLine(observation.Stderr))
	}
	return nil
}

// providerCaptureRetryArguments builds the capture-result argv from the single
// reviewer_result binding STATUS offers.
func providerCaptureRetryArguments(status statusEnvelope) ([]string, error) {
	next := status.NextTransition
	bound := next.Kind == "collect" && len(next.Collect.Inputs) == 1 && next.Collect.Inputs[0].Name == "reviewer_result" &&
		status.argument("lineage") == providerCaptureRetryLineage
	names := []string{"repository-context", "expected-revision", "target", "lens", "order"}
	for _, name := range names {
		if status.argument(name) == "" {
			bound = false
		}
	}
	if !bound {
		return nil, fmt.Errorf("provider capture binding = %+v", next)
	}
	return []string{"review", "capture-result", "--agent", "claude-code",
		"--repository-context", status.argument("repository-context"),
		"--expected-revision", status.argument("expected-revision"),
		"--lineage", status.argument("lineage"),
		"--target", status.argument("target"),
		"--lens", status.argument("lens"),
		"--order", status.argument("order"),
	}, nil
}

// b8ReadAttempts returns the launcher's attempt counter file.
func b8ReadAttempts(sandbox *Sandbox) (string, error) {
	raw, err := os.ReadFile(sandbox.Scratch[b8ProviderAttemptsKey])
	return string(raw), err
}

// retryProviderCapture fails the first capture through the fake launcher,
// proves the pending binding is byte-identical afterwards, retries it and
// requires the pending acknowledgement.
func retryProviderCapture(r *journeyRun) error {
	before, beforeRaw, err := providerCaptureRetryStatus(r)
	if err != nil {
		return err
	}
	argv, err := providerCaptureRetryArguments(before)
	if err != nil {
		return err
	}
	if beforeRaw == nil {
		return fmt.Errorf("provider capture has no pending binding: %+v", before.NextTransition)
	}

	first := r.run(argv, true)
	if first.ExitCode == 0 {
		return fmt.Errorf("first provider capture unexpectedly succeeded: %s", first.Stdout)
	}
	if attempts, err := b8ReadAttempts(r.sandbox); err != nil || attempts != "1\n" {
		return fmt.Errorf("failed provider capture attempts = %q, %v; want first invocation", attempts, err)
	}

	after, afterRaw, err := providerCaptureRetryStatus(r)
	if err != nil {
		return err
	}
	if afterRaw == nil {
		return fmt.Errorf("provider retry has no pending binding: %+v", after.NextTransition)
	}
	if !bytes.Equal(beforeRaw, afterRaw) {
		return fmt.Errorf("failed provider capture changed the pending binding:\nbefore=%s\nafter=%s", beforeRaw, afterRaw)
	}

	second := r.run(argv, true)
	if second.ExitCode != 0 {
		return fmt.Errorf("valid provider result bound to the exact pending subject failed: %s", firstLine(second.Stderr))
	}
	if attempts, err := b8ReadAttempts(r.sandbox); err != nil || attempts != "2\n" {
		return fmt.Errorf("provider retry attempts = %q, %v; want two adapter invocations", attempts, err)
	}

	final, _, err := providerCaptureRetryStatus(r)
	next := final.NextTransition
	if err != nil || final.Authority.LineageID != providerCaptureRetryLineage || final.Authority.State != "approved" ||
		next.Kind != "execute" || next.Execute.Operation != "review.acknowledge-approved" ||
		next.ReasonCode != "approved_acknowledgement_required" {
		return fmt.Errorf("provider retry did not expose pending acknowledgement after its final capture: authority=%+v transition=%+v err=%v",
			final.Authority, next, err)
	}
	return nil
}
