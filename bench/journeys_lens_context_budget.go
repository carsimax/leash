package main

import (
	"fmt"
	"path/filepath"
	"strings"
)

// lensContextBudgetCandidatePaths is how many oversized files the candidate
// stages.
const lensContextBudgetCandidatePaths = 2

// oversizedLensContextCandidate stages files whose combined reviewer evidence
// exceeds the native context budget.
func oversizedLensContextCandidate(sandbox *Sandbox) error {
	content := strings.Repeat("oversized evidence line\n", 100000)
	for index := 0; index < lensContextBudgetCandidatePaths; index++ {
		path := filepath.Join(sandbox.Repo, "candidate", fmt.Sprintf("bulk-%02d.txt", index))
		if err := sandbox.write(path, content); err != nil {
			return err
		}
		if err := sandbox.git(sandbox.Repo, "add", "--", path); err != nil {
			return err
		}
	}
	return nil
}

// stopOversizedLensContextReview follows STATUS to its START, grants the
// consent it relays, requires START to refuse by naming the budget, and
// proves STATUS still offers START with no authority behind it.
func stopOversizedLensContextReview(r *journeyRun) error {
	status, err := readStatusForContract(r, reviewContractV2)
	if err != nil {
		return err
	}
	if status.NextTransition.Kind != "execute" || status.NextTransition.Execute.Operation != "review.start" {
		return fmt.Errorf("oversized candidate START transition = %+v", status.NextTransition)
	}
	command := status.NextTransition.Execute.Command
	argv, err := printedCommandArguments(command)
	if err != nil {
		return err
	}
	granted := 0
	for index, word := range argv {
		if word == "--consent=relay" {
			argv[index] = "--consent=granted"
			granted++
		}
	}
	if granted == 0 {
		return fmt.Errorf("oversized candidate START did not request consent: %q", command)
	}
	start := r.run(argv, false)
	if start.ExitCode == 0 {
		return fmt.Errorf("oversized candidate START succeeded and left authority STATUS could only refuse: %s", firstLine(start.Stdout))
	}
	if !strings.Contains(start.Stdout+start.Stderr, "lens_context_budget_exceeded") {
		return fmt.Errorf("oversized candidate START refused without naming its budget: %s", firstLine(start.Stderr))
	}
	after, err := readStatusForContract(r, reviewContractV2)
	if err != nil {
		return err
	}
	if after.Authority.LineageID != "" || after.NextTransition.Kind != "execute" || after.NextTransition.Execute.Operation != "review.start" {
		return fmt.Errorf("refused oversized candidate STATUS = authority=%+v transition=%+v", after.Authority, after.NextTransition)
	}
	return nil
}

// lensContextBudgetJourneys covers a frozen candidate too large to review.
func lensContextBudgetJourneys() []Journey {
	return []Journey{{
		ID:     "j102-status-stops-oversized-lens-context",
		Title:  "An unrepresentable immutable reviewer context is refused by START instead of becoming a dead lineage",
		Source: "issues #2773 and #3367: a frozen candidate whose complete reviewer evidence exceeds the native budget must be refused before any authority is created",
		Review: reviewOptedIn,
		Steps: []Step{
			b4FixtureStep("fixture: repository", baseRepo),
			b4FixtureStep("fixture: staged reviewer evidence beyond the byte budget", oversizedLensContextCandidate),
			{Name: "clear any clone-local review override (a clone may only ever assert off)", Requires: modeCapability, Args: productArgs("review", "mode", "enable", "--scope", "clone", "--json")},
			{Name: "negotiated START refuses the oversized frozen reviewer context without persisting authority", Requires: frozenLineageStatusCapability, Composite: stopOversizedLensContextReview},
		},
	}}
}
