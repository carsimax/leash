package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const (
	findingIDPrefixScratchKey = "finding-id-prefix:"
	findingIDPrefixLineage    = "finding-id-prefix-discovery"
)

const b6LastEventClosureSchema = "lsh.review-last-event-closure/v1"

// b6CanonicalFindingPrefixes is the lens to finding-ID prefix table review
// start must disclose.
var b6CanonicalFindingPrefixes = map[string]string{
	"review-risk":        "R1-",
	"review-readability": "R2-",
	"review-reliability": "R3-",
	"review-resilience":  "R4-",
}

func findingIDPrefixJourneys() []Journey {
	return []Journey{{
		ID:     "j78-lens-finding-id-prefix-discovery",
		Title:  "#3587: an exact active-lineage reviewer discovers lens finding-ID prefixes before native admission",
		Source: "issue #1844 under #3587: exact active-lineage STATUS binds every discovered finding-ID prefix before native admission",
		Review: reviewOptedIn,
		Steps: []Step{
			{Name: "fixture: repo", Fixture: baseRepo},
			{Name: "fixture: stage high-risk code", Fixture: stageAuthCode},
			{
				Name:     "review start with an exact active lineage discloses canonical prefixes",
				Requires: startNamedCapability,
				Args:     productArgs("review", "start", "--lineage", findingIDPrefixLineage),
				After:    rememberFindingIDPrefixes,
			},
			{
				Name:     "capture explicit IDs from the exact active-lineage STATUS prefixes",
				Requires: captureResultCapability,
				Composite: func(r *journeyRun) error {
					return captureDisclosedFindingIDPrefixes(r, findingIDPrefixLineage)
				},
			},
		},
	}}
}

// rememberFindingIDPrefixes checks the review start result and stores each
// lens's disclosed prefix in the scratch as soon as it is accepted.
func rememberFindingIDPrefixes(sandbox *Sandbox, observation Observation) error {
	if observation.ExitCode != 0 {
		return fmt.Errorf("review start exited %d: %s", observation.ExitCode, firstLine(observation.Stderr))
	}
	if err := rememberLineage(sandbox, observation); err != nil {
		return err
	}
	if sandbox.Lineage != findingIDPrefixLineage {
		return fmt.Errorf("review start lineage = %q, want exact active lineage %q", sandbox.Lineage, findingIDPrefixLineage)
	}
	var started struct {
		LensBindings []struct {
			Lens            string `json:"lens"`
			FindingIDPrefix string `json:"finding_id_prefix"`
		} `json:"lens_bindings"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(observation.Stdout)), &started); err != nil {
		return fmt.Errorf("parse review start: %w", err)
	}
	if len(started.LensBindings) != len(b6CanonicalFindingPrefixes) {
		return fmt.Errorf("review start lens bindings = %#v, want all four canonical mappings", started.LensBindings)
	}
	seen := map[string]bool{}
	for _, binding := range started.LensBindings {
		canonical, known := b6CanonicalFindingPrefixes[binding.Lens]
		if !known || binding.FindingIDPrefix != canonical || seen[binding.Lens] {
			return fmt.Errorf("review start lens binding = %#v, want unique canonical mapping", binding)
		}
		seen[binding.Lens] = true
		b6SetScratch(sandbox, findingIDPrefixScratchKey+binding.Lens, binding.FindingIDPrefix)
	}
	return nil
}

// b6MappedReviewerPayload is a reviewer result carrying one warning whose ID
// uses the lens's disclosed prefix.
func b6MappedReviewerPayload(prefix string, round int, subject string, paths []string) ([]byte, error) {
	location := paths[0] + ":1"
	return json.Marshal(map[string]any{
		"evidence": []string{"inspected the complete frozen candidate scope named by the capture binding"},
		"findings": []any{map[string]any{
			"claim":      "the mapped finding ID reaches native admission",
			"id":         prefix + "bench-" + strconv.Itoa(round+1),
			"location":   location,
			"proof_refs": []string{location},
			"severity":   "WARNING",
		}},
		"inspection":   map[string]any{"paths": paths, "status": "completed"},
		"subject_hash": subject,
	})
}

// captureDisclosedFindingIDPrefixes captures every published reviewer slot
// with an ID built from its disclosed prefix; the fourth capture must close
// the transaction, which is then acknowledged.
func captureDisclosedFindingIDPrefixes(r *journeyRun, lineage string) error {
	const rounds = 4
	for round := 0; round < rounds; round++ {
		status, err := readAtomicReviewStatus(r, lineage)
		if err != nil {
			return err
		}
		inputs := status.NextTransition.Collect.Inputs
		if status.Authority.LineageID != lineage || status.NextTransition.Kind != "collect" ||
			len(inputs) == 0 || inputs[0].Name != "reviewer_result" {
			return fmt.Errorf("capture round %d did not publish a reviewer-result collection", round+1)
		}

		lens := status.argument("lens")
		prefix := r.sandbox.Scratch[findingIDPrefixScratchKey+lens]
		if prefix == "" {
			return fmt.Errorf("capture lens %q has no prefix disclosed by review start", lens)
		}
		paths := status.paths()
		if len(paths) == 0 {
			return fmt.Errorf("capture lens %q has no frozen inspection paths", lens)
		}
		payload, err := b6MappedReviewerPayload(prefix, round, inputs[0].ArtifactSubject.SubjectHash, paths)
		if err != nil {
			return err
		}
		path, err := writeScratch(r.sandbox, fmt.Sprintf("mapped-reviewer-%d.json", round), payload)
		if err != nil {
			return err
		}
		observation := r.run([]string{"review", "capture-result", "--cwd", r.sandbox.Repo,
			"--lineage", status.argument("lineage"), "--target", status.argument("target"),
			"--expected-revision", status.argument("expected-revision"),
			"--lens", lens, "--order", status.argument("order"), "--input", path}, true)
		if observation.ExitCode != 0 {
			return fmt.Errorf("capture mapped ID for %q exited %d: %s", lens, observation.ExitCode, firstLine(observation.Stderr))
		}

		var result struct {
			Schema            string `json:"schema"`
			Operation         string `json:"operation"`
			LineageID         string `json:"lineage_id"`
			State             string `json:"state"`
			AdmissionDecision string `json:"admission_decision"`
		}
		if err := json.Unmarshal([]byte(strings.TrimSpace(observation.Stdout)), &result); err != nil {
			return fmt.Errorf("decode mapped-ID capture for %q: %w", lens, err)
		}
		if result.Schema == b6LastEventClosureSchema {
			if round != rounds-1 || result.Operation != "review/capture-result" || result.LineageID != lineage || result.State != "approved" {
				return fmt.Errorf("terminal mapped-ID acknowledgement capture for %q = %+v", lens, result)
			}
			return requireAtomicLineageAcknowledged(r, lineage)
		}
		if result.AdmissionDecision != "completed" {
			return fmt.Errorf("capture mapped ID for %q = %q; want an admitted result or terminal closure", lens, observation.Stdout)
		}
	}
	return errors.New("mapped finding-ID captures never produced terminal last-event closure")
}
