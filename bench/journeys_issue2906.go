package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Journey j99 (#2906): FINALIZE asked for action outputs without --contract is
// refused as input validation, without touching the repository.

var finalizeActionEligibilityPreflightCapability = &Capability{
	Verb:  []string{"review", "finalize"},
	Flags: []string{"--action-eligibility", "--next-transition", "--contract", "--cwd"},
}

func issue2906Journeys() []Journey {
	return []Journey{{
		ID:     "j99-issue-2906-finalize-missing-contract",
		Title:  "FINALIZE action outputs without a contract are preflight refusals",
		Source: "#2906: missing FINALIZE --contract is input validation, not an unknown outcome",
		Review: reviewOptedIn,
		Steps: []Step{
			{Name: "fixture: repo", Fixture: baseRepo},
			{Name: "action eligibility and next transition require a contract", Requires: finalizeActionEligibilityPreflightCapability, Composite: assertIssue2906MissingContractPreflight},
		},
	}}
}

// b8RepositorySnapshot captures what the preflight must leave unchanged.
type b8RepositorySnapshot struct {
	status, head string
}

func b8SnapshotRepository(sandbox *Sandbox, name, when string) (b8RepositorySnapshot, error) {
	status, err := gitOut(sandbox, sandbox.Repo, "status", "--porcelain=v1")
	if err != nil {
		return b8RepositorySnapshot{}, fmt.Errorf("%s inspect repository %s invocation: %w", name, when, err)
	}
	head, err := gitOut(sandbox, sandbox.Repo, "rev-parse", "HEAD")
	if err != nil {
		return b8RepositorySnapshot{}, fmt.Errorf("%s inspect repository head %s invocation: %w", name, when, err)
	}
	return b8RepositorySnapshot{status: status, head: head}, nil
}

// assertIssue2906MissingContractPreflight runs each flag combination in its
// own fresh sandbox under the journey root. Every case directory is removed
// only when the composite returns.
func assertIssue2906MissingContractPreflight(r *journeyRun) error {
	const diagnostic = "Error: --action-eligibility and --next-transition require --contract " + reviewContractV2
	cases := []struct {
		name  string
		flags []string
	}{
		{"action eligibility only", []string{"--action-eligibility"}},
		{"next transition only", []string{"--next-transition"}},
		{"both outputs", []string{"--action-eligibility", "--next-transition"}},
	}
	for _, c := range cases {
		caseRoot, err := os.MkdirTemp(r.sandbox.Root, "issue2906-missing-contract-")
		if err != nil {
			return fmt.Errorf("%s create isolated sandbox: %w", c.name, err)
		}
		defer os.RemoveAll(caseRoot)
		sandbox, err := newSandbox(r.sandbox.Binary, caseRoot)
		if err != nil {
			return fmt.Errorf("%s create isolated sandbox: %w", c.name, err)
		}
		if err := baseRepo(sandbox); err != nil {
			return fmt.Errorf("%s create isolated repository: %w", c.name, err)
		}
		before, err := b8SnapshotRepository(sandbox, c.name, "before")
		if err != nil {
			return err
		}
		caseRun := &journeyRun{sandbox: sandbox, probe: newCapabilityProbe(sandbox), accumulator: r.accumulator, step: r.step}
		argv := append(append([]string{"review", "finalize"}, c.flags...), "--cwd", sandbox.Repo)
		observation := caseRun.run(argv, false)

		if observation.ExitCode == 0 {
			return fmt.Errorf("%s accepted missing --contract", c.name)
		}
		if !strings.Contains(observation.Stderr, diagnostic) {
			return fmt.Errorf("%s diagnostic = %q, want %q", c.name, strings.TrimSpace(observation.Stderr), diagnostic)
		}
		combined := observation.Stdout + observation.Stderr
		if strings.Contains(combined, "operation_outcome_unknown") || strings.Contains(combined, "defect report") {
			return fmt.Errorf("%s emitted generic fault or defect-report text", c.name)
		}
		after, err := b8SnapshotRepository(sandbox, c.name, "after")
		if err != nil {
			return err
		}
		if after != before {
			return fmt.Errorf("%s mutated repository: status %q -> %q, HEAD %q -> %q", c.name, before.status, after.status, before.head, after.head)
		}
		authority := filepath.Join(sandbox.Repo, ".git", "lsh")
		if _, err := os.Stat(authority); err == nil {
			return fmt.Errorf("%s created authority state: %v", c.name, err)
		}
		if _, err := os.Stat(filepath.Join(authority, "defect-reports")); err == nil {
			return fmt.Errorf("%s wrote defect reports", c.name)
		}
	}
	return nil
}
