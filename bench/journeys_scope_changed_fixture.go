package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

const (
	scopeChangedFixturePredecessor = "issue-2618-high-risk-predecessor"
	scopeChangedFixtureSuccessor   = "issue-2618-scope-changed-successor"
)

// scopeChangedFixtureLenses is the four-lens set in canonical order.
var scopeChangedFixtureLenses = []string{"review-risk", "review-resilience", "review-readability", "review-reliability"}

var scopeChangedFixtureCaptureCapability = &Capability{
	Verb:  []string{"review", "capture-result"},
	Flags: []string{"--repository-context", "--lineage", "--target", "--expected-revision", "--lens", "--order", "--input"},
}

const b6ScopeChangedPredecessorTargetKey = "scope-changed-fixture-predecessor-target"

// scopeChangedFixtureBinding is one reviewer capture slot as STATUS publishes it.
type scopeChangedFixtureBinding struct {
	lens     string
	subject  string
	context  string
	lineage  string
	target   string
	revision string
	order    string
	paths    []string
}

func (b scopeChangedFixtureBinding) equals(other scopeChangedFixtureBinding) bool {
	return b.lens == other.lens && b.subject == other.subject && b.context == other.context &&
		b.lineage == other.lineage && b.target == other.target && b.revision == other.revision &&
		b.order == other.order && b6SameStrings(b.paths, other.paths)
}

func scopeChangedFixtureJourneys() []Journey {
	predecessor, successor := scopeChangedFixturePredecessor, scopeChangedFixtureSuccessor
	return []Journey{{
		ID:     "j76-scope-changed-four-lens-successor",
		Title:  "Scope-changed high-risk successor: all four exact lens slots admit and reach approval",
		Source: "issue #2618: a bounded correction recovery must not strand resilience or readability capture slots",
		Review: reviewOptedIn,
		Steps: []Step{
			{Name: "fixture: repository", Fixture: baseRepo},
			{Name: "fixture: stage high-risk auth candidate", Fixture: stageAuthCode},
			{
				Name:     "start original high-risk four-lens review",
				Requires: startNamedCapability,
				Args:     productArgs("review", "start", "--lineage", predecessor),
			},
			{
				Name:      "capture three critical findings and the fourth original lens",
				Requires:  scopeChangedFixtureCaptureCapability,
				Composite: captureScopeChangedFixturePredecessor,
			},
			{
				Name:     "finalize original review into correction-required",
				Requires: finalizeResultsCapability,
				Args:     productArgs("review", "finalize", "--lineage", predecessor, "--captured-results=true"),
				After:    requireReviewState("correction_required", predecessor),
			},
			{
				Name:     "forecast one bounded correction",
				Requires: finalizeCorrectionCapability,
				Args:     productArgs("review", "finalize", "--lineage", predecessor, "--correction-lines", "2"),
				After:    requireReviewState("correction_required", predecessor),
			},
			{Name: "fixture: apply bounded correction and expand its scope", Fixture: applyScopeChangedFixtureCorrection},
			{
				Name:      "recover scope-changed successor",
				Requires:  recoverCapability,
				Composite: recoverScopeChangedFixtureSuccessor,
			},
			{
				Name:      "reject malformed and unbound successor output without consuming its slot",
				Requires:  scopeChangedFixtureCaptureCapability,
				Composite: rejectScopeChangedFixtureNegativeControls,
			},
			{
				Name:      "capture all four exact successor slots",
				Requires:  scopeChangedFixtureCaptureCapability,
				Composite: captureScopeChangedFixtureSuccessor,
			},
			{
				Name:     "finalize successor reviewer results",
				Requires: finalizeResultsCapability,
				Args:     productArgs("review", "finalize", "--lineage", successor, "--captured-results=true"),
				After:    requireReviewState("validating", successor),
			},
			{
				Name:     "capture successor verification evidence",
				Requires: captureEvidenceCapability,
				Composite: func(r *journeyRun) error {
					return captureFinalEvidenceFor(r, "--lineage", successor)
				},
			},
			{
				Name:     "approve the recovered successor",
				Requires: finalizeEvidenceCapability,
				Args:     productArgs("review", "finalize", "--lineage", successor, "--captured-evidence=true"),
				After:    requireReviewState("approved", successor),
			},
			{
				Name:     "terminal post-apply gate allows successor",
				Requires: validateCapability,
				Args:     productArgs("review", "validate", "--lineage", successor, "--gate", "post-apply"),
			},
		},
	}}
}

func scopeChangedFixtureStatus(r *journeyRun, lineage string) (statusEnvelope, error) {
	return readStatusForContract(r, reviewContractV2, "--lineage", lineage)
}

func scopeChangedFixtureBindingKey(kind, lens string) string {
	return "scope-changed-fixture-" + kind + "-" + lens
}

// scopeChangedFixtureNextBinding returns the complete capture slot STATUS
// publishes for wantLens.
func scopeChangedFixtureNextBinding(r *journeyRun, lineage, wantLens string) (scopeChangedFixtureBinding, error) {
	status, err := scopeChangedFixtureStatus(r, lineage)
	if err != nil {
		return scopeChangedFixtureBinding{}, err
	}
	inputs := status.NextTransition.Collect.Inputs
	if status.Authority.LineageID != lineage || status.Authority.State != "reviewing" ||
		status.NextTransition.Kind != "collect" || len(inputs) == 0 {
		return scopeChangedFixtureBinding{}, fmt.Errorf("%s does not offer reviewing capture slots: %+v", lineage, status)
	}
	for _, input := range inputs {
		if input.Name != "reviewer_result" || input.CaptureOperation != "review.capture-result" {
			continue
		}
		binding := scopeChangedFixtureBinding{subject: input.ArtifactSubject.SubjectHash, paths: status.paths()}
		for _, argument := range input.Arguments {
			switch argument.Name {
			case "lens":
				binding.lens = argument.Value
			case "repository-context":
				binding.context = argument.Value
			case "lineage":
				binding.lineage = argument.Value
			case "target":
				binding.target = argument.Value
			case "expected-revision":
				binding.revision = argument.Value
			case "order":
				binding.order = argument.Value
			}
		}
		if binding.lens != wantLens {
			continue
		}
		complete := binding.subject != "" && binding.context != "" && binding.target != "" &&
			binding.revision != "" && binding.order != "" && binding.lineage == lineage && len(binding.paths) > 0
		if !complete {
			return scopeChangedFixtureBinding{}, fmt.Errorf("%s capture binding = %+v, want complete exact %q slot", lineage, input, wantLens)
		}
		return binding, nil
	}
	return scopeChangedFixtureBinding{}, fmt.Errorf("%s does not offer exact %q capture slot", lineage, wantLens)
}

func requireScopeChangedFixtureFourLensSlots(envelope statusEnvelope) error {
	inputs := envelope.NextTransition.Collect.Inputs
	if len(inputs) != len(scopeChangedFixtureLenses) {
		return fmt.Errorf("high-risk status publishes %d reviewer slots, want %d", len(inputs), len(scopeChangedFixtureLenses))
	}
	canonical := map[string]bool{}
	for _, lens := range scopeChangedFixtureLenses {
		canonical[lens] = true
	}
	seen := map[string]bool{}
	for _, input := range inputs {
		lens := ""
		for _, argument := range input.Arguments {
			if argument.Name == "lens" {
				lens = argument.Value
			}
		}
		if !canonical[lens] || seen[lens] || input.Name != "reviewer_result" || input.CaptureOperation != "review.capture-result" {
			return fmt.Errorf("high-risk capture slot = %+v, want each canonical lens exactly once", input)
		}
		seen[lens] = true
	}
	return nil
}

// scopeChangedFixturePayload builds a reviewer result for the binding's
// subject, optionally carrying one critical finding.
func scopeChangedFixturePayload(binding scopeChangedFixtureBinding, lensForm string, paths []string, critical bool) ([]byte, error) {
	findings := []any{}
	if critical {
		findings = append(findings, map[string]any{
			"causal_disposition": "introduced",
			"claim":              "the reviewed authentication path accepts an unsafe token",
			"evidence_class":     "deterministic",
			"location":           "internal/auth/session.go:5",
			"proof_refs":         []string{"internal/auth/session.go:5"},
			"severity":           "CRITICAL",
		})
	}
	return json.Marshal(map[string]any{
		"evidence":     []string{"inspected the complete frozen candidate scope named by the capture binding"},
		"findings":     findings,
		"inspection":   map[string]any{"paths": paths, "status": "completed"},
		"lens":         lensForm,
		"subject_hash": binding.subject,
	})
}

func captureScopeChangedFixtureResult(r *journeyRun, binding scopeChangedFixtureBinding, payload []byte, name string) (Observation, error) {
	path, err := writeScratch(r.sandbox, name, payload)
	if err != nil {
		return Observation{}, err
	}
	return r.run([]string{"review", "capture-result",
		"--repository-context", binding.context, "--lineage", binding.lineage, "--target", binding.target,
		"--expected-revision", binding.revision, "--lens", binding.lens, "--order", binding.order,
		"--input", path}, true), nil
}

func requireScopeChangedFixtureCapture(observation Observation) error {
	if observation.ExitCode != 0 {
		return fmt.Errorf("capture successor slot: %s", firstLine(observation.Stderr))
	}
	var result struct {
		AdmissionDecision string `json:"admission_decision"`
	}
	err := json.Unmarshal([]byte(strings.TrimSpace(observation.Stdout)), &result)
	if err != nil || result.AdmissionDecision != "completed" {
		return fmt.Errorf("capture successor slot result = %q, %v; want completed", observation.Stdout, err)
	}
	return nil
}

// b6CaptureScopeChangedSlot writes one payload for the binding and requires
// the capture to be admitted.
func b6CaptureScopeChangedSlot(r *journeyRun, binding scopeChangedFixtureBinding, lensForm string, critical bool, name string) error {
	payload, err := scopeChangedFixturePayload(binding, lensForm, binding.paths, critical)
	if err != nil {
		return err
	}
	observation, err := captureScopeChangedFixtureResult(r, binding, payload, name)
	if err != nil {
		return err
	}
	return requireScopeChangedFixtureCapture(observation)
}

// b6RequireFourScopeChangedSlots re-reads STATUS and checks all four lenses
// are published.
func b6RequireFourScopeChangedSlots(r *journeyRun, lineage string) error {
	status, err := scopeChangedFixtureStatus(r, lineage)
	if err != nil {
		return err
	}
	return requireScopeChangedFixtureFourLensSlots(status)
}

func captureScopeChangedFixturePredecessor(r *journeyRun) error {
	lineage := scopeChangedFixturePredecessor
	for index, lens := range scopeChangedFixtureLenses {
		binding, err := scopeChangedFixtureNextBinding(r, lineage, lens)
		if err != nil {
			return err
		}
		if index == 0 {
			if err := b6RequireFourScopeChangedSlots(r, lineage); err != nil {
				return err
			}
			b6SetScratch(r.sandbox, b6ScopeChangedPredecessorTargetKey, binding.target)
		}
		b6SetScratch(r.sandbox, scopeChangedFixtureBindingKey("predecessor-subject", lens), binding.subject)
		b6SetScratch(r.sandbox, scopeChangedFixtureBindingKey("predecessor-context", lens), binding.context)
		if err := b6CaptureScopeChangedSlot(r, binding, lens, index < 3, fmt.Sprintf("predecessor-%d.json", index)); err != nil {
			return err
		}
	}
	return nil
}

func applyScopeChangedFixtureCorrection(sandbox *Sandbox) error {
	files := []struct{ path, content string }{
		{"internal/auth/session.go", "package auth\n\n// CheckToken reports whether a session token is long enough.\nfunc CheckToken(token string) bool {\n\treturn len(token) >= 16\n}\n"},
		{"internal/auth/policy.go", "package auth\n\nconst minimumTokenLength = 16\n"},
	}
	for _, file := range files {
		if err := sandbox.write(filepath.Join(sandbox.Repo, filepath.FromSlash(file.path)), file.content); err != nil {
			return err
		}
	}
	if err := sandbox.git(sandbox.Repo, "add", "--", files[0].path, files[1].path); err != nil {
		return err
	}
	staged, err := gitOut(sandbox, sandbox.Repo, "diff", "--cached", "--name-only")
	if err != nil || staged != "internal/auth/policy.go\ninternal/auth/session.go" {
		return fmt.Errorf("scope-changed correction paths = %q, %v", staged, err)
	}
	return nil
}

func recoverScopeChangedFixtureSuccessor(r *journeyRun) error {
	status, err := scopeChangedFixtureStatus(r, scopeChangedFixturePredecessor)
	if err != nil {
		return err
	}
	if status.Authority.LineageID != scopeChangedFixturePredecessor || status.Authority.State != "correction_required" {
		return fmt.Errorf("scope-changed recovery predecessor = %+v", status.Authority)
	}
	observation := r.run(productArgsFor(r, "review", "recover",
		"--predecessor-lineage", scopeChangedFixturePredecessor,
		"--expected-predecessor-revision", status.Authority.Revision,
		"--successor-lineage", scopeChangedFixtureSuccessor,
		"--disposition", "scope_changed"), false)
	result, err := decodeWaveOperation(observation, "scope-changed fixture recovery")
	if err != nil || result.LineageID != scopeChangedFixtureSuccessor || result.State != "reviewing" ||
		result.TargetIdentity == r.sandbox.Scratch[b6ScopeChangedPredecessorTargetKey] {
		return fmt.Errorf("scope-changed fixture successor = %+v, %v", result, err)
	}
	return nil
}

func assertScopeChangedFixtureSlotUnconsumed(r *journeyRun, lineage string, want scopeChangedFixtureBinding) error {
	got, err := scopeChangedFixtureNextBinding(r, lineage, want.lens)
	if err != nil {
		return err
	}
	if !got.equals(want) {
		return fmt.Errorf("rejected %s capture consumed or changed its slot: got %+v, want %+v", lineage, got, want)
	}
	return nil
}

// rejectScopeChangedFixtureNegativeControls submits a malformed and an
// unbound successor result and proves neither consumes the slot.
func rejectScopeChangedFixtureNegativeControls(r *journeyRun) error {
	lineage := scopeChangedFixtureSuccessor
	binding, err := scopeChangedFixtureNextBinding(r, lineage, "review-risk")
	if err != nil {
		return err
	}

	malformed, err := captureScopeChangedFixtureResult(r, binding, []byte("{"), "malformed-successor.json")
	if err != nil {
		return err
	}
	if malformed.ExitCode == 0 || !strings.Contains(malformed.Stderr, "incomplete") || strings.Contains(malformed.Stderr, "out_of_scope") {
		return fmt.Errorf("malformed successor output = exit %d stderr %q; want incomplete, not out_of_scope", malformed.ExitCode, malformed.Stderr)
	}
	if err := assertScopeChangedFixtureSlotUnconsumed(r, lineage, binding); err != nil {
		return err
	}

	foreign := binding
	foreign.subject = "sha256:" + strings.Repeat("0", 64)
	payload, err := scopeChangedFixturePayload(foreign, binding.lens, binding.paths, false)
	if err != nil {
		return err
	}
	unbound, err := captureScopeChangedFixtureResult(r, binding, payload, "unbound-successor.json")
	if err != nil {
		return err
	}
	if unbound.ExitCode == 0 || !strings.Contains(unbound.Stderr, "binding_mismatch") || strings.Contains(unbound.Stderr, "out_of_scope") {
		return fmt.Errorf("unbound successor output = exit %d stderr %q; want binding_mismatch, not out_of_scope", unbound.ExitCode, unbound.Stderr)
	}
	return assertScopeChangedFixtureSlotUnconsumed(r, lineage, binding)
}

// b6SuccessorLensForm is the lens name the successor payload declares: the
// short form for resilience and readability, the full name otherwise.
func b6SuccessorLensForm(lens string) string {
	switch lens {
	case "review-resilience":
		return "resilience"
	case "review-readability":
		return "readability"
	}
	return lens
}

func captureScopeChangedFixtureSuccessor(r *journeyRun) error {
	lineage := scopeChangedFixtureSuccessor
	for index, lens := range scopeChangedFixtureLenses {
		binding, err := scopeChangedFixtureNextBinding(r, lineage, lens)
		if err != nil {
			return err
		}
		if index == 0 {
			if err := b6RequireFourScopeChangedSlots(r, lineage); err != nil {
				return err
			}
		}
		if binding.subject == r.sandbox.Scratch[scopeChangedFixtureBindingKey("predecessor-subject", lens)] ||
			binding.context == r.sandbox.Scratch[scopeChangedFixtureBindingKey("predecessor-context", lens)] {
			return fmt.Errorf("successor %s binding did not receive new subject and repository context", lens)
		}
		if err := b6CaptureScopeChangedSlot(r, binding, b6SuccessorLensForm(lens), false, fmt.Sprintf("successor-%d.json", index)); err != nil {
			return err
		}
	}
	return nil
}
