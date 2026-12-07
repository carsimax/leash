package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Lineage names of the three delivered pre-PR segments.
const (
	prePRMultiSegmentFirst  = "wave-five-pre-pr-multi-segment-first"
	prePRMultiSegmentSecond = "wave-five-pre-pr-multi-segment-second"
	prePRMultiSegmentThird  = "wave-five-pre-pr-multi-segment-third"
)

// requirePrePRMultiSegmentDenialNamesRunnableNextStep requires the pre-PR
// gate over several delivered segments to deny as receipt_ambiguous and to
// name `lsh review start` as the next step.
func requirePrePRMultiSegmentDenialNamesRunnableNextStep(_ *Sandbox, observation Observation) error {
	if observation.ExitCode == 0 {
		return fmt.Errorf("multi-segment pre-PR delivery unexpectedly allowed without composition:\n%s", observation.Stdout)
	}
	var gate waveGateResult
	if err := json.Unmarshal([]byte(strings.TrimSpace(observation.Stdout)), &gate); err != nil {
		return fmt.Errorf("parse multi-segment pre-PR denial: %w (stderr: %s)", err, firstLine(observation.Stderr))
	}
	if gate.Allowed || gate.Result != "invalidated" {
		return fmt.Errorf("multi-segment pre-PR delivery = %+v, want a denied (invalidated) result", gate)
	}
	denial := gate.Context.Denial
	if denial == nil || denial.Code != "receipt_ambiguous" {
		return fmt.Errorf("multi-segment pre-PR denial code = %+v, want receipt_ambiguous", denial)
	}
	if !strings.Contains(gate.Reason, "lsh review start") {
		return fmt.Errorf("multi-segment pre-PR denial reason = %q, want it to name the runnable next step (lsh review start)", gate.Reason)
	}
	return nil
}

// waveFiveJourneys covers pre-PR delivery of several approved segments.
func waveFiveJourneys() []Journey {
	steps := []Step{b4FixtureStep("fixture: repo with remote", baseRepoWithRemote)}
	segments := []struct{ label, lineage, word string }{
		{"first", prePRMultiSegmentFirst, "one"},
		{"second", prePRMultiSegmentSecond, "two"},
		{"third", prePRMultiSegmentThird, "three"},
	}
	for _, segment := range segments {
		steps = append(steps,
			b4FixtureStep("fixture: stage "+segment.label+" segment", stageDocs("wave-five-segment-"+segment.word)),
			Step{Name: "review " + segment.label + " segment", Requires: startNamedCapability, Args: productArgs("review", "start", "--lineage", segment.lineage)},
			Step{Name: "approve " + segment.label + " segment", Requires: finalizeCapability, Args: productArgs("review", "finalize", "--lineage", segment.lineage)},
			b4FixtureStep("fixture: commit "+segment.label+" segment", commitStaged("docs: wave five segment "+segment.word)),
		)
	}
	steps = append(steps, Step{
		Name:     "three delivered segments deny without composition",
		Requires: validateCapability,
		Args:     productArgs("review", "validate", "--gate", "pre-pr", "--base-ref", "origin/main"),
		After:    requirePrePRMultiSegmentDenialNamesRunnableNextStep,
	})
	return []Journey{{
		ID:     "j61-pre-pr-multi-segment-delivery-denies-without-composition",
		Title:  "Pre-PR multi-segment delivery composition used to rescue now denies, naming a runnable next step",
		Source: "Wave 5 Slice 5 (design decision 1: DELETED edges: EvaluateCompactPrePRChain)",
		Review: reviewOptedIn,
		Steps:  steps,
	}}
}
