package main

import (
	"fmt"
	"path/filepath"
)

// Journey j89 (#3587): after a zero-lens review burns its terminal event, no
// staged index is authorized by validation; every pre-commit run is
// informational and unmanaged.

const stagedDeliveryLineage = "staged-validation-terminal-burn"

var stagedDeliveryPaths = []string{"docs/alpha.md", "docs/bravo.md"}

func stagedDeliveryJourneys() []Journey {
	gate := func(name string) Step {
		return Step{
			Name:     name,
			Requires: validateCapability,
			Args:     productArgs("review", "validate", "--gate", "pre-commit"),
			After: func(_ *Sandbox, observation Observation) error {
				return requireUnmanagedShippedGate(observation, "pre-commit")
			},
		}
	}
	return []Journey{{
		ID:     "j89-staged-validation-is-informational-and-unmanaged",
		Title:  "#3587: staged validation is informational and unmanaged after the terminal burn",
		Source: "#3587 replaces staged receipt reuse with a terminal event; no staged validation authorizes delivery",
		Review: reviewOptedIn,
		Steps: []Step{
			{Name: "fixture: repository", Fixture: baseRepo},
			{Name: "fixture: add a second tracked delivery path", Fixture: prepareWorkspaceDeliveryBaseline},
			{Name: "fixture: two-path workspace candidate staged", Fixture: stageWorkspaceDeliveryCandidate},
			{Name: "review the staged workspace candidate; zero lenses expose acknowledgement at START before burn", Requires: startNamedCapability,
				Args: productArgs("review", "start", "--lineage", stagedDeliveryLineage)},
			{Name: "the zero-lens terminal event leaves no staged authority", Requires: statusCapability, Composite: func(r *journeyRun) error {
				return requireAtomicLineageAcknowledged(r, stagedDeliveryLineage)
			}},
			{Name: "fixture: empty index after the terminal burn", Fixture: unstageWorkspaceDeliveryCandidate},
			gate("empty index pre-commit validation remains informational and unmanaged"),
			{Name: "fixture: only one formerly reviewed path staged", Fixture: stageWorkspaceDeliverySubset},
			gate("partial index pre-commit validation remains informational and unmanaged"),
			{Name: "fixture: a different two-path index", Fixture: stageDifferentWorkspaceDeliveryCandidate},
			gate("different index pre-commit validation remains informational and unmanaged"),
		},
	}}
}

// b8WriteRepoFile writes one repository-relative file.
func b8WriteRepoFile(sandbox *Sandbox, path, content string) error {
	return sandbox.write(filepath.Join(sandbox.Repo, path), content)
}

// b8GitAdd stages paths in Repo.
func b8GitAdd(sandbox *Sandbox, paths ...string) error {
	return sandbox.git(sandbox.Repo, append([]string{"add", "--"}, paths...)...)
}

// prepareWorkspaceDeliveryBaseline commits baseline versions of both
// delivery paths.
func prepareWorkspaceDeliveryBaseline(sandbox *Sandbox) error {
	if err := b8WriteRepoFile(sandbox, stagedDeliveryPaths[0], "baseline alpha\n"); err != nil {
		return err
	}
	if err := b8WriteRepoFile(sandbox, stagedDeliveryPaths[1], "baseline bravo\n"); err != nil {
		return err
	}
	if err := b8GitAdd(sandbox, stagedDeliveryPaths...); err != nil {
		return err
	}
	return sandbox.git(sandbox.Repo, "commit", "-qm", "fixture: add tracked delivery baseline")
}

// stageWorkspaceDeliveryCandidate stages new content for both paths and
// proves the index holds exactly them.
func stageWorkspaceDeliveryCandidate(sandbox *Sandbox) error {
	if err := b8WriteRepoFile(sandbox, stagedDeliveryPaths[0], "# Alpha\n"); err != nil {
		return err
	}
	if err := b8WriteRepoFile(sandbox, stagedDeliveryPaths[1], "# Bravo\n"); err != nil {
		return err
	}
	if err := b8GitAdd(sandbox, stagedDeliveryPaths...); err != nil {
		return err
	}
	staged, err := gitOut(sandbox, sandbox.Repo, "diff", "--cached", "--name-only")
	if err != nil || staged != stagedDeliveryPaths[0]+"\n"+stagedDeliveryPaths[1] {
		return fmt.Errorf("staged workspace candidate paths = %q, %v", staged, err)
	}
	return nil
}

// unstageWorkspaceDeliveryCandidate resets the index to the baseline while
// the worktree keeps the candidate.
func unstageWorkspaceDeliveryCandidate(sandbox *Sandbox) error {
	return sandbox.git(sandbox.Repo, append([]string{"reset", "--"}, stagedDeliveryPaths...)...)
}

func stageWorkspaceDeliverySubset(sandbox *Sandbox) error {
	return b8GitAdd(sandbox, stagedDeliveryPaths[0])
}

// stageDifferentWorkspaceDeliveryCandidate stages bravo's candidate and an
// alpha that differs from both the worktree and the reviewed candidate.
func stageDifferentWorkspaceDeliveryCandidate(sandbox *Sandbox) error {
	if err := b8GitAdd(sandbox, stagedDeliveryPaths[1]); err != nil {
		return err
	}
	if err := b8WriteRepoFile(sandbox, stagedDeliveryPaths[0], "# different index\n"); err != nil {
		return err
	}
	if err := b8GitAdd(sandbox, stagedDeliveryPaths[0]); err != nil {
		return err
	}
	return b8WriteRepoFile(sandbox, stagedDeliveryPaths[0], "# Alpha\n")
}
