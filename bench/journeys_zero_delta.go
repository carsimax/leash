package main

import (
	"fmt"
	"strings"
)

// assertStderrContains is an After check that requires substr on stderr.
func assertStderrContains(substr string) func(*Sandbox, Observation) error {
	return func(_ *Sandbox, observation Observation) error {
		if strings.Contains(observation.Stderr, substr) {
			return nil
		}
		return fmt.Errorf("expected stderr to contain %q, got: %s", substr, observation.Stderr)
	}
}

// requireZeroPathBaseDiffStop reads committed-only STATUS with HEAD as its
// own base and requires the typed empty-root bootstrap STOP.
func requireZeroPathBaseDiffStop(run *journeyRun) error {
	base, err := gitOut(run.sandbox, run.sandbox.Repo, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	status, err := readStatusForContract(run, reviewContractV2, "--base-ref", base, "--committed-only")
	if err != nil {
		return err
	}
	transition := status.NextTransition
	stops := status.Projection.BaseTree == status.Projection.CurrentCandidateTree &&
		len(status.Projection.Paths) == 0 &&
		transition.Kind == "stop" &&
		transition.ReasonCode == "empty_base_diff_bootstrap_required" &&
		transition.Execute.Operation == "" &&
		transition.Execute.Command == "" &&
		len(transition.Collect.Inputs) == 0 &&
		status.Authority.LineageID == ""
	if !stops {
		return fmt.Errorf("zero-path committed base-diff status = %#v", status)
	}
	return nil
}

// zeroDeltaJourneys covers candidates that carry no change at all.
func zeroDeltaJourneys() []Journey {
	return []Journey{
		{
			ID:     "j72-direct-review-start-refuses-empty-candidate",
			Title:  "Direct (non-negotiated) `review start` on a clean, fully-committed worktree refuses instead of minting a zero-delta receipt",
			Source: "issue #2586: a plain `review start` (no --contract) on a clean worktree used to create a lineage and finalize an approved receipt that inspected nothing; the empty-candidate refusal was previously negotiated-route-only",
			Review: reviewOptedIn,
			Steps: []Step{
				b4FixtureStep("fixture: repo", baseRepo),
				{Name: "direct review start on a clean worktree refuses, naming --base-ref", Requires: startCapability, Args: productArgs("review", "start"),
					After: assertStderrContains("--base-ref"), AbortOnBlock: true},
			},
		},
		{
			ID:     "j101-zero-path-base-diff-stops-before-start",
			Title:  "Committed-only STATUS stops an empty base-diff instead of offering a START that preflight rejects",
			Source: "issue #3102: #1641's authorized empty-root bootstrap reaches a base-diff whose selected base can equal the candidate; STATUS must return typed STOP, not fresh_target_ready",
			Review: reviewOptedIn,
			Steps: []Step{
				b4FixtureStep("fixture: root-commit repository", baseRepo),
				{Name: "committed-only STATUS with the root as base returns the empty-root bootstrap STOP", Requires: statusCapability, Composite: requireZeroPathBaseDiffStop},
			},
		},
	}
}
