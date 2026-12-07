package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

var recoveryInvalidateCapability = &Capability{Verb: []string{"review", "invalidate"}, Flags: []string{"--cwd", "--lineage", "--expected-revision", "--gate"}}

// recoveryGateResult is the part of a gate answer the guard-rail walk reads.
type recoveryGateResult struct {
	Result  string `json:"result"`
	Allowed bool   `json:"allowed"`
}

// recoveryPostApplyAllows asks the post-apply gate through an uncounted
// read-back and reports whether it allows.
func recoveryPostApplyAllows(sandbox *Sandbox) bool {
	observation := sandbox.readBack("review", "validate", "--cwd", sandbox.Repo, "--gate", "post-apply")
	var gate recoveryGateResult
	if err := json.Unmarshal([]byte(strings.TrimSpace(observation.Stdout)), &gate); err != nil {
		return false
	}
	return gate.Allowed && gate.Result == "allow"
}

// recoveryWalkIntoGuardRails tries two recoveries of healthy approved
// authority and proves neither disturbed it.
func recoveryWalkIntoGuardRails(r *journeyRun) error {
	head, err := b4ReadAuthority(r)
	if err != nil {
		return err
	}
	if len(head.Entries) != 1 || head.Entries[0].State != "approved" {
		return fmt.Errorf("expected exactly one approved lineage, got %+v", head.Entries)
	}
	if !recoveryPostApplyAllows(r.sandbox) {
		return fmt.Errorf("fixture claims healthy approved authority but its post-apply gate does not allow")
	}
	approved := head.Entries[0]
	for _, disposition := range []string{"scope_changed", "invalidated"} {
		r.run(b4RecoverArgs(r, approved.LineageID, approved.Revision, "review-unwanted-successor", disposition), false)
	}
	if !recoveryPostApplyAllows(r.sandbox) {
		return fmt.Errorf("two refused operations left the approved authority no longer allowing")
	}
	return nil
}

// recoveryInvalidateHealthyApproved aims an invalidation at the remembered
// approved lineage.
func recoveryInvalidateHealthyApproved(sandbox *Sandbox) ([]string, error) {
	if strings.TrimSpace(sandbox.Lineage) == "" || strings.TrimSpace(sandbox.Revision) == "" {
		return nil, fmt.Errorf("no lineage recorded to invalidate: lineage %q revision %q", sandbox.Lineage, sandbox.Revision)
	}
	return []string{"review", "invalidate", "--lineage", sandbox.Lineage, "--expected-revision", sandbox.Revision, "--gate", "post-apply", "--cwd", sandbox.Repo}, nil
}

// recoveryProveApprovalSurvived proves the refused invalidation left the
// approval allowing.
func recoveryProveApprovalSurvived(r *journeyRun) error {
	if !recoveryPostApplyAllows(r.sandbox) {
		return fmt.Errorf("a refused invalidation left the approved authority no longer allowing")
	}
	return nil
}

// reviewRecoveryJourneys walks an operator into the recovery guard rails
// around healthy approved authority and out through the one exit that works.
func reviewRecoveryJourneys() []Journey {
	return []Journey{{
		ID:     "j43-recovery-guard-rails-as-an-operator-meets-them",
		Title:  "Three correct refusals around healthy approved authority, and the one exit that works",
		Source: "shape 4 (a correct refusal that names nothing runnable) + community deadlock report",
		Review: reviewOptedIn,
		Steps: []Step{
			b4FixtureStep("fixture: repo", baseRepo),
			b4FixtureStep("fixture: stage docs", stageProse("", "healthy")),
			b4StartStep("review start"),
			b4FinalizeStep("review finalize"),
			{Name: "walk into the recovery guard rails", Requires: recoverCapability, Composite: recoveryWalkIntoGuardRails},
			{Name: "invalidate the healthy approved authority", Requires: recoveryInvalidateCapability, Args: recoveryInvalidateHealthyApproved},
			{Name: "the refused invalidation changed nothing", Composite: recoveryProveApprovalSurvived},
			b4FixtureStep("fixture: change the candidate, which is what all three asked for", stageProse("", "changed")),
			{Name: "recover, following exactly what the gate then names", Requires: recoverCapability, Composite: recoverScopeChangeRoundTrip("review-guardrail-successor")},
		},
	}}
}
