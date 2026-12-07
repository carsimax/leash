package main

import (
	"strings"
	"testing"
)

func TestRunnableCommandPhrasings(t *testing.T) {
	cases := []struct {
		text string
		want bool
	}{
		{"capture it first with `lsh review capture-evidence`, then", true},
		{`rerun with "lsh review start --projection staged"`, true},
		{"run lsh review mode disable to turn reviews off", true},
		{"validate delivery with lsh review validate --gate <gate>", false},
		// Pinned as-is: the product name followed by any word passes the
		// grammar, so this prose counts as a command.
		{"lsh could not read an answer", true},
		{"reported by lsh", false},
		{"review finalize requires all 4 original reviewer result(s)", false},
		{"run lsh review status --json or lsh review repair --lineage <id>", true},
	}
	for _, c := range cases {
		if got := HasRunnableCommand(c.text); got != c.want {
			t.Errorf("HasRunnableCommand(%q) = %v, want %v", c.text, got, c.want)
		}
	}
}

func TestEnvelopeContinuationThroughNextTransition(t *testing.T) {
	cases := []struct {
		stdout string
		want   bool
	}{
		{`{"next_transition":{"kind":"collect","collect":{"inputs":[{"capture_operation":"review.capture-result"}]}}}`, true},
		{`{"next_transition":{"kind":"execute","execute":{"operation":"review.finalize","command":"lsh review finalize --lineage=review-1"}}}`, true},
		{`{"next_transition":{"kind":"execute","execute":{"operation":"review.recover"}}}`, false},
		{`{"next_transition":{"kind":"execute","execute":{"operation":"review.recover","command":""}}}`, false},
		{`{"next_transition":{"kind":"execute","execute":{"operation":"review.validate","command":"lsh review validate --gate <gate>"}}}`, false},
		{`{"next_transition":{"kind":"execute","execute":{"operation":"review.status","command":"lsh"}}}`, false},
		{`{"next_transition":{"kind":"execute","execute":{"operation":"","command":"lsh review status --cwd=."}}}`, false},
		// A continuation key nested inside a dead execute does not rescue it.
		{`{"next_transition":{"kind":"execute","execute":{"operation":"review.recover","binding":{"recovery_operation":"review.recover"}}}}`, false},
		{`{"next_action":"review.repair"}`, true},
		{`{"context":{"recovery_operation":"review.recover"}}`, true},
		{`{"next_action":"stop"}`, false},
		{`{"next_action":""}`, false},
		// action is not a continuation key.
		{`{"action":"explicit-maintainer-action"}`, false},
		{`Error: something went wrong`, false},
	}
	for _, c := range cases {
		if got := HasEnvelopeContinuation(c.stdout); got != c.want {
			t.Errorf("HasEnvelopeContinuation(%s) = %v, want %v", c.stdout, got, c.want)
		}
	}
}

// t1FailedObservation is an exit-1 observation with both streams captured.
func t1FailedObservation(stderr string) Observation {
	return Observation{ExitCode: 1, Stderr: stderr, StdoutCaptured: true, StderrCaptured: true}
}

func TestNamedRunnableCommandOutranksByDesign(t *testing.T) {
	observation := t1FailedObservation("Error: nothing to review; run the same command again from a checkout, or rerun lsh review start --projection staged")
	observation.DeclaredByDesign = &ByDesignDeclaration{Shape: ByDesignOperatorKnowledge, NextAction: "run the same command again from a checkout"}
	class := Classify(observation)
	if class != BlockInBand {
		t.Fatalf("Classify = %q, want %q", class, BlockInBand)
	}
	outcome := byDesignOutcome(observation, BlockInBand)
	if outcome == nil {
		t.Fatal("byDesignOutcome = nil")
	}
	if outcome.Applied {
		t.Error("outcome applied, want not applied")
	}
	const want = "the product named a runnable continuation, and mechanical evidence outranks the declaration"
	if outcome.Reason != want {
		t.Errorf("reason = %q, want %q", outcome.Reason, want)
	}
}

func TestUnrecognisedShapeNeverBuysTheExemption(t *testing.T) {
	// A corpus error can only make a block look worse.
	observation := t1FailedObservation("Error: do the thing")
	observation.DeclaredByDesign = &ByDesignDeclaration{Shape: "because-i-said-so", NextAction: "do the thing"}
	if got := Classify(observation); got != BlockOutOfBand {
		t.Errorf("Classify = %q, want %q", got, BlockOutOfBand)
	}
}

func TestSelfRecoveredOutranksANamedCommand(t *testing.T) {
	observation := Observation{ExitCode: 1, Stderr: "Error: rerun lsh review start", SelfRecovered: true}
	if got := Classify(observation); got != BlockSelfRecovered {
		t.Errorf("Classify = %q, want %q", got, BlockSelfRecovered)
	}
}

func TestArgvProbeSpellings(t *testing.T) {
	authorization := []struct {
		args []string
		want bool
	}{
		{[]string{"review", "abandon", "--maintainer-authorization", "schema\nlineage=x"}, true},
		{[]string{"review", "abandon", "--maintainer-authorization=schema\nlineage=x"}, true},
		{[]string{"review", "abandon", "-maintainer-authorization", "token"}, true},
		{[]string{"review", "abandon", "--maintainer-authorization", "  "}, false},
		{[]string{"review", "abandon", "--lineage", "x"}, false},
		{[]string{"review", "abandon", "--maintainer-authorization"}, false},
	}
	for _, c := range authorization {
		if got := hasManualAuthorization(c.args); got != c.want {
			t.Errorf("hasManualAuthorization(%q) = %v, want %v", c.args, got, c.want)
		}
	}
	capture := []struct {
		args []string
		want bool
	}{
		{[]string{"review", "capture-result", "--lens", "review-risk", "--input", "r.json"}, true},
		{[]string{"review", "capture-result", "--preflight", "--lens", "review-risk"}, false},
		{[]string{"review", "capture-evidence", "--input", "e.txt"}, false},
	}
	for _, c := range capture {
		if got := isCaptureResult(c.args); got != c.want {
			t.Errorf("isCaptureResult(%q) = %v, want %v", c.args, got, c.want)
		}
	}
}

func TestStaleDeadEndDeclarationIsReported(t *testing.T) {
	observation := Observation{
		ExitCode:        1,
		Stderr:          "review abandon refused: capture the diagnosis with `lsh review inspect-authority --cwd \"/repo\"` and escalate that report",
		DeclaredDeadEnd: true,
	}
	class := Classify(observation)
	if class != BlockInBand {
		t.Fatalf("Classify = %q, want %q: a named continuation beats the declaration", class, BlockInBand)
	}
	outcome := deadEndOutcome(observation, class)
	if outcome == nil {
		t.Fatal("deadEndOutcome = nil")
	}
	if outcome.Applied {
		t.Error("outcome applied, want not applied")
	}
	if !strings.Contains(outcome.Reason, "stale") {
		t.Errorf("reason %q does not say stale", outcome.Reason)
	}
	const want = "the product named a runnable continuation, so the declaration is stale and should be removed"
	if outcome.Reason != want {
		t.Errorf("reason = %q, want %q", outcome.Reason, want)
	}
}
