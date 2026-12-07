package main

import (
	"encoding/json"
	"fmt"
)

// Journey j114: the last admitted reviewer capture of a clean four-lens review
// reduces to a terminal last-event closure with pending acknowledgement.

const issue3587Lineage = "issue-3587-last-event-closure"

// b8LastEventClosureSchema marks the capture output that ends the lens loop.
const b8LastEventClosureSchema = "lsh.review-last-event-closure/v1"

// b8MaxReviewerRounds bounds how many lenses the composite captures.
const b8MaxReviewerRounds = 8

func issue3587Journeys() []Journey {
	return []Journey{{
		ID:     "j114-last-reviewer-capture-closes-and-burns",
		Title:  "The last admitted reviewer capture closes a clean 4R review with pending acknowledgement",
		Source: "issue #3797: FINALIZE is not a public phase; exact acknowledgement is the only approved terminal continuation",
		Review: reviewOptedIn,
		Steps: []Step{
			{Name: "fixture: repository", Fixture: baseRepo},
			{Name: "fixture: staged high-risk candidate", Fixture: stageAuthCode},
			{Name: "start exact high-risk lineage", Requires: startNamedCapability, Args: productArgs("review", "start", "--lineage", issue3587Lineage)},
			{Name: "capture every lens; the final capture reduces and emits acknowledgement", Requires: captureResultCapability, Composite: captureIssue3587LensesAndClose},
			{Name: "no review authority survives the exact acknowledgement", Requires: statusCapability, Composite: func(r *journeyRun) error {
				return requireAtomicLineageAcknowledged(r, issue3587Lineage)
			}},
		},
	}}
}

// captureIssue3587LensesAndClose captures one offered reviewer_result per
// round until a capture reports the terminal last-event closure.
func captureIssue3587LensesAndClose(r *journeyRun) error {
	for round := 0; round < b8MaxReviewerRounds; round++ {
		status, err := readStatusFor(r, "--lineage", issue3587Lineage)
		if err != nil {
			return err
		}
		next := status.NextTransition
		if next.Kind != "collect" || len(next.Collect.Inputs) == 0 || next.Collect.Inputs[0].Name != "reviewer_result" {
			return fmt.Errorf("reviewer capture round %d offered %+v", round, next)
		}
		payload, err := synthesizeReviewerResult(next.Collect.Inputs[0].ArtifactSubject.SubjectHash, status.paths())
		if err != nil {
			return err
		}
		input, err := writeScratch(r.sandbox, fmt.Sprintf("issue-3587-reviewer-%d.json", round), payload)
		if err != nil {
			return err
		}
		observation := r.run([]string{"review", "capture-result", "--cwd", r.sandbox.Repo,
			"--lineage", status.argument("lineage"),
			"--target", status.argument("target"),
			"--expected-revision", status.argument("expected-revision"),
			"--lens", status.argument("lens"),
			"--order", status.argument("order"),
			"--input", input,
		}, true)
		if observation.ExitCode != 0 {
			return fmt.Errorf("capture reviewer round %d: %s", round, firstLine(observation.Stderr))
		}
		var closure struct {
			Schema    string `json:"schema"`
			Operation string `json:"operation"`
			LineageID string `json:"lineage_id"`
			State     string `json:"state"`
		}
		if err := json.Unmarshal([]byte(observation.Stdout), &closure); err != nil {
			return fmt.Errorf("decode reviewer capture round %d: %w", round, err)
		}
		if closure.Schema != b8LastEventClosureSchema {
			continue
		}
		if closure.Operation != "review/capture-result" || closure.LineageID != issue3587Lineage || closure.State != "approved" {
			return fmt.Errorf("terminal reviewer capture = %+v", closure)
		}
		return nil
	}
	return fmt.Errorf("reviewer captures never produced terminal last-event closure")
}
