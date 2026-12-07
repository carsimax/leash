package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
)

const captureResultDryRunLineage = "capture-result-dry-run"

func captureResultDryRunJourneys() []Journey {
	return []Journey{{
		ID:     "j77-capture-result-input-preflight-is-read-only",
		Title:  "#3417: capture-result preflight validates an exact active-lineage admission without persistence",
		Source: "issue #2630 under #3417: preflight validates the exact active lineage, revision, target, and reviewer input without persistence",
		Review: reviewOptedIn,
		Steps: []Step{
			{Name: "fixture: repo", Fixture: baseRepo},
			{Name: "fixture: stage ordinary code", Fixture: stageOrdinaryCode},
			{
				Name:     "review start with an exact active lineage",
				Requires: startNamedCapability,
				Args:     productArgs("review", "start", "--lineage", captureResultDryRunLineage),
				After:    rememberLineage,
			},
			{
				Name:      "exact active-lineage dry-run admission then real capture",
				Requires:  captureResultCapability,
				Composite: exerciseCaptureResultDryRun,
			},
		},
	}}
}

// readCaptureResultDryRunStatus reads the lineage's STATUS both as an envelope
// and as a generic document, so a later read can be compared byte for value.
func readCaptureResultDryRunStatus(r *journeyRun, lineage string) (statusEnvelope, any, error) {
	observation := r.run([]string{"review", "status", "--cwd", r.sandbox.Repo, "--contract", reviewContractV2,
		"--next-transition", "--lineage", lineage}, false)
	raw := []byte(strings.TrimSpace(observation.Stdout))
	var envelope statusEnvelope
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return envelope, nil, fmt.Errorf("parse review status: %w (stderr: %s)", err, firstLine(observation.Stderr))
	}
	var document any
	if err := json.Unmarshal(raw, &document); err != nil {
		return envelope, nil, fmt.Errorf("parse complete review status: %w", err)
	}
	return envelope, document, nil
}

func exerciseCaptureResultDryRun(r *journeyRun) error {
	envelope, before, err := readCaptureResultDryRunStatus(r, captureResultDryRunLineage)
	if err != nil {
		return err
	}
	transition := envelope.NextTransition
	if transition.Kind != "collect" || transition.Collect.Inputs[0].Name != "reviewer_result" {
		return errors.New("expected a reviewer-result collect transition")
	}
	subject := transition.Collect.Inputs[0].ArtifactSubject.SubjectHash

	gitBefore, err := gitOut(r.sandbox, r.sandbox.Repo, "status", "--porcelain=v1")
	if err != nil {
		return err
	}

	lineage := envelope.argument("lineage")
	lens := envelope.argument("lens")
	order := envelope.argument("order")
	preflight := []string{"review", "capture-result", "--cwd", r.sandbox.Repo,
		"--lineage", lineage, "--target", envelope.argument("target"),
		"--expected-revision", envelope.argument("expected-revision"),
		"--lens", lens, "--order", order, "--preflight"}
	withInput := func(argv []string, path string) []string {
		return append(append([]string{}, argv...), "--input", path)
	}

	invalid, err := synthesizeReviewerResult(subject, []string{})
	if err != nil {
		return err
	}
	invalidPath, err := writeScratch(r.sandbox, "dry-run-invalid.json", invalid)
	if err != nil {
		return err
	}
	if r.run(withInput(preflight, invalidPath), false).ExitCode == 0 {
		return errors.New("invalid dry-run reviewer result was accepted")
	}

	valid, err := synthesizeReviewerResult(subject, envelope.paths())
	if err != nil {
		return err
	}
	validPath, err := writeScratch(r.sandbox, "dry-run-valid.json", valid)
	if err != nil {
		return err
	}
	accepted := r.run(withInput(preflight, validPath), false)
	if accepted.ExitCode != 0 {
		return fmt.Errorf("valid dry run failed: %s", firstLine(accepted.Stderr))
	}
	var response map[string]any
	if err := json.Unmarshal([]byte(accepted.Stdout), &response); err != nil {
		return fmt.Errorf("decode dry-run response: %w", err)
	}
	selectedOrder, err := strconv.Atoi(order)
	if err != nil {
		return fmt.Errorf("decode collect order: %w", err)
	}
	expected := map[string]any{
		"schema":             "lsh.review-capture-result-dry-run/v1",
		"operation":          "review/capture-result",
		"validation":         "accepted",
		"lineage_id":         lineage,
		"lens":               lens,
		"selected_order":     float64(selectedOrder),
		"subject_hash":       subject,
		"admission_decision": "completed",
	}
	if !reflect.DeepEqual(response, expected) {
		return fmt.Errorf("unexpected dry-run response: %#v", response)
	}

	gitAfter, err := gitOut(r.sandbox, r.sandbox.Repo, "status", "--porcelain=v1")
	if err != nil {
		return err
	}
	if gitAfter != gitBefore {
		return fmt.Errorf("dry run changed Git state: before %q, after %q", gitBefore, gitAfter)
	}
	_, after, err := readCaptureResultDryRunStatus(r, captureResultDryRunLineage)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(before, after) {
		return errors.New("dry run changed the public status envelope")
	}

	// The real capture is the dry run without its trailing --preflight.
	captured := r.run(withInput(preflight[:len(preflight)-1], validPath), true)
	if captured.ExitCode != 0 {
		return fmt.Errorf("real capture after dry run failed: %s", firstLine(captured.Stderr))
	}
	advanced, err := readAtomicReviewStatus(r, captureResultDryRunLineage)
	if err != nil {
		return err
	}
	if advanced.NextTransition.Kind == "collect" && advanced.argument("lens") == lens && advanced.argument("order") == order {
		return errors.New("real capture did not persist and advance the collect binding")
	}
	return nil
}
