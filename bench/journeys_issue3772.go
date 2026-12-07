package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

// issue3772ModeStatus is an After check on `review mode ... --json`: the
// operation must match and the persisted global source must be reported.
// Only a status answer has its scope checked.
func issue3772ModeStatus(operation, source, global string) func(*Sandbox, Observation) error {
	return func(_ *Sandbox, observation Observation) error {
		if observation.ExitCode != 0 {
			return fmt.Errorf("review mode %s exited %d: %s", operation, observation.ExitCode, firstLine(observation.Stderr, observation.Stdout))
		}
		var answer struct {
			Operation string `json:"operation"`
			Scope     string `json:"scope"`
			Status    struct {
				Effective string `json:"effective"`
				Source    string `json:"source"`
				Global    string `json:"global"`
			} `json:"status"`
		}
		if err := json.Unmarshal([]byte(strings.TrimSpace(observation.Stdout)), &answer); err != nil {
			return fmt.Errorf("parse review mode %s JSON: %w", operation, err)
		}
		mismatch := answer.Operation != operation ||
			(operation == "status" && answer.Scope != "both") ||
			answer.Status.Effective != global ||
			answer.Status.Source != source ||
			answer.Status.Global != global
		if mismatch {
			return fmt.Errorf("review mode %s = operation=%q scope=%q effective=%q source=%q global=%q, want operation=%q source=%q global/effective=%q",
				operation, answer.Operation, answer.Scope, answer.Status.Effective, answer.Status.Source, answer.Status.Global,
				operation, source, global)
		}
		return nil
	}
}

// issue3772Journeys proves global mode status reports its persisted source
// across fresh processes.
func issue3772Journeys() []Journey {
	return []Journey{{
		ID:     "j119-global-review-mode-status-reports-persisted-source",
		Title:  "#3772: global review mode status reports persisted source across fresh processes",
		Source: "#3772: status must truthfully expose the persisted global source after enable and disable",
		Review: reviewUntouched,
		Steps: []Step{
			b4FixtureStep("fixture: repository", baseRepo),
			{Name: "enable global review mode", Requires: modeCapability, Args: productArgs("review", "mode", "enable", "--scope", "global", "--json"),
				After: issue3772ModeStatus("enable", "global", "on")},
			{Name: "fresh status reports enabled global source", Requires: modeCapability, Args: productArgs("review", "mode", "status", "--json"),
				After: issue3772ModeStatus("status", "global", "on")},
			{Name: "disable global review mode", Requires: modeCapability, Args: productArgs("review", "mode", "disable", "--scope", "global", "--json"),
				After: issue3772ModeStatus("disable", "global", "off")},
			{Name: "fresh status reports disabled global source", Requires: modeCapability, Args: productArgs("review", "mode", "status", "--json"),
				After: issue3772ModeStatus("status", "global", "off")},
		},
	}}
}
