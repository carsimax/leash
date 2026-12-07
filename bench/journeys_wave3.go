package main

// Wave-three journey (a selectorless STATUS and START in one worktree must
// ignore a sibling worktree's transaction) and the compact atomic review
// helpers that the atomic review journeys reuse: STATUS reads, printed START
// with consent, reviewer slot captures and approved acknowledgement.

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	atomicSiblingBindingKey = "atomic-sibling-binding"
	atomicBurnInitialKey    = "atomic-burn-initial-binding"
)

var atomicReviewStatusCapability = &Capability{
	Verb:  []string{"review", "status"},
	Flags: []string{"--cwd", "--contract", "--lineage", "--next-transition"},
}

type atomicReviewStartResult struct {
	Action         string   `json:"action"`
	LineageID      string   `json:"lineage_id"`
	State          string   `json:"state"`
	SelectedLenses []string `json:"selected_lenses"`
}

// b5CanonicalLenses is the selected lens set, in capture order.
var b5CanonicalLenses = []string{"review-risk", "review-resilience", "review-readability", "review-reliability"}

const b5CanonicalReviewerEvidence = "inspected the complete frozen candidate scope named by the capture binding"

// ---------------------------------------------------------------------------
// STATUS and START
// ---------------------------------------------------------------------------

func readAtomicReviewStatus(r *journeyRun, lineage string) (statusEnvelope, error) {
	return readAtomicReviewStatusAt(r, r.sandbox.Repo, lineage)
}

func readAtomicReviewStatusAt(r *journeyRun, cwd, lineage string, selectors ...string) (statusEnvelope, error) {
	args := []string{"review", "status", "--contract", reviewContractV2, "--next-transition", "--cwd", cwd}
	if lineage != "" {
		args = append(args, "--lineage", lineage)
	}
	args = append(args, selectors...)
	observation := r.runAt(cwd, args, false)
	var status statusEnvelope
	if observation.ExitCode != 0 {
		return status, fmt.Errorf("atomic STATUS exited %d: %s", observation.ExitCode, firstLine(observation.Stderr))
	}
	if err := json.Unmarshal([]byte(observation.Stdout), &status); err != nil {
		return status, fmt.Errorf("parse atomic STATUS: %w", err)
	}
	return status, nil
}

func decodeAtomicReviewStart(observation Observation, wantLineage string) (atomicReviewStartResult, error) {
	var started atomicReviewStartResult
	if err := json.Unmarshal([]byte(observation.Stdout), &started); err != nil {
		return started, fmt.Errorf("parse atomic START: %w", err)
	}
	if started.Action != "created" || started.LineageID != wantLineage || started.State != "reviewing" {
		return started, fmt.Errorf("atomic START = %+v, want created reviewing lineage %q", started, wantLineage)
	}
	return started, nil
}

// resolveAtomicStartConsentAt passes a created START through, and answers a
// consent relay by running its first granted invocation as printed.
func resolveAtomicStartConsentAt(r *journeyRun, cwd string, status statusEnvelope, relay Observation) (Observation, error) {
	var head struct {
		Action string `json:"action"`
	}
	if err := json.Unmarshal([]byte(relay.Stdout), &head); err != nil {
		return Observation{}, fmt.Errorf("parse printed START response: %w", err)
	}
	switch head.Action {
	case "created":
		return relay, nil
	case "consent_required":
	default:
		return Observation{}, fmt.Errorf("printed START action = %q, want created or consent_required", head.Action)
	}
	var consent waveConsentResult
	if err := json.Unmarshal([]byte(relay.Stdout), &consent); err != nil {
		return Observation{}, fmt.Errorf("parse START consent relay: %w", err)
	}
	grant := ""
	for _, choice := range consent.Choices {
		if choice.Answer == "granted" {
			grant = choice.Invocation
			break
		}
	}
	if consent.TargetIdentity != status.TargetIdentity || grant == "" {
		return Observation{}, fmt.Errorf("START consent did not bind the selectorless target: %+v", consent)
	}
	args, err := waveReviewInvocationArgs(grant)
	if err != nil {
		return Observation{}, err
	}
	granted := r.runAt(cwd, args, false)
	if granted.ExitCode != 0 {
		return Observation{}, fmt.Errorf("emitted START consent grant exited %d: %s", granted.ExitCode, firstLine(granted.Stderr))
	}
	return granted, nil
}

func startAtomicTransactionFromSelectorlessStatus(r *journeyRun, forbiddenLineages ...string) (string, error) {
	return startAtomicTransactionFromSelectorlessStatusAt(r, r.sandbox.Repo, forbiddenLineages...)
}

// startAtomicTransactionFromSelectorlessStatusAt derives a fresh compact
// transaction from a selectorless STATUS in cwd and starts it as printed.
func startAtomicTransactionFromSelectorlessStatusAt(r *journeyRun, cwd string, forbiddenLineages ...string) (string, error) {
	status, err := readAtomicReviewStatusAt(r, cwd, "")
	if err != nil {
		return "", err
	}
	transition := status.NextTransition
	lineage := status.executeArgument("lineage")
	if transition.Kind != "execute" || transition.Execute.Operation != "review.start" || lineage == "" {
		return "", fmt.Errorf("selectorless STATUS = %+v, want a runnable START with a derived lineage", transition)
	}
	if status.Authority.LineageID != "" || status.Authority.State != "" {
		return "", fmt.Errorf("selectorless STATUS reused active authority instead of deriving a fresh compact transaction: %+v", status.Authority)
	}
	for _, forbidden := range forbiddenLineages {
		if forbidden != "" && (forbidden == status.Authority.LineageID || forbidden == lineage) {
			return "", fmt.Errorf("selectorless STATUS reused forbidden lineage %q: authority=%+v transition=%+v", forbidden, status.Authority, transition)
		}
	}
	if status.executeArgument("expected-untracked-inventory") != "" || status.executeArgument("intended-untracked") != "" {
		return "", fmt.Errorf("selectorless STATUS unexpectedly reused untracked selection inventory: %+v", transition.Execute.Arguments)
	}
	started, err := runPrintedTransitionAt(r, cwd, status)
	if err != nil {
		return "", err
	}
	if started.ExitCode != 0 {
		return "", fmt.Errorf("printed selectorless START exited %d: %s", started.ExitCode, firstLine(started.Stderr))
	}
	result, err := resolveAtomicStartConsentAt(r, cwd, status, started)
	if err != nil {
		return "", err
	}
	if _, err := decodeAtomicReviewStart(result, lineage); err != nil {
		return "", err
	}
	return lineage, nil
}

func proveCurrentStatusAndStartIgnoreSiblingWorktree(r *journeyRun) error {
	linked := r.sandbox.Scratch["atomic-sibling-worktree"]
	if linked == "" {
		return errors.New("atomic sibling worktree fixture did not record its path")
	}
	sibling, err := startAtomicTransactionFromSelectorlessStatusAt(r, linked)
	if err != nil {
		return fmt.Errorf("start sibling transaction from its selectorless STATUS: %w", err)
	}
	r.sandbox.Scratch[atomicSiblingBindingKey] = sibling
	current, err := startAtomicTransactionFromSelectorlessStatus(r, sibling)
	if err != nil {
		return fmt.Errorf("start current worktree from its selectorless STATUS: %w", err)
	}
	status, err := readAtomicReviewStatus(r, current)
	if err != nil {
		return err
	}
	if status.Authority.LineageID != current || status.Authority.State != "reviewing" {
		return fmt.Errorf("explicit current-worktree STATUS = authority=%+v, want independent current reviewing transaction", status.Authority)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Fixtures
// ---------------------------------------------------------------------------

func stageAtomicSiblingWorktrees(sandbox *Sandbox) error {
	linked := filepath.Join(sandbox.Root, "atomic-sibling-worktree")
	if err := sandbox.git(sandbox.Repo, "worktree", "add", "--detach", linked, "HEAD"); err != nil {
		return err
	}
	const session = "internal/auth/session.go"
	for _, tree := range []string{sandbox.Repo, linked} {
		if err := sandbox.write(filepath.Join(tree, session), "package auth\n\nfunc CheckToken(token string) bool { return token != \"\" }\n"); err != nil {
			return err
		}
		if err := sandbox.git(tree, "add", "--", session); err != nil {
			return err
		}
	}
	sandbox.Scratch["atomic-sibling-worktree"] = linked
	return nil
}

func stageAtomicHighRiskCorrectionCandidate(sandbox *Sandbox) error {
	if err := stageCaptureEvidenceDescriptorCorrection(sandbox); err != nil {
		return err
	}
	const script = "scripts/atomic-review.sh"
	if err := sandbox.write(filepath.Join(sandbox.Repo, script), "#!/bin/sh\nprintf '%s\\n' atomic-review\n"); err != nil {
		return err
	}
	return sandbox.git(sandbox.Repo, "add", "--", script)
}

// ---------------------------------------------------------------------------
// Reviewer captures
// ---------------------------------------------------------------------------

// b5SlotBinding is the capture binding a reviewer-result slot publishes.
type b5SlotBinding struct {
	Lineage, Target, Revision, Lens, Order string
}

// b5ReviewerPayload is the reviewer result for one slot: the blocking finding
// when asked for, otherwise the synthesized clean result.
func b5ReviewerPayload(withFinding bool, subjectHash string, paths []string) ([]byte, error) {
	if withFinding {
		return b5BlockingReviewerPayload(subjectHash, paths)
	}
	return synthesizeReviewerResult(subjectHash, paths)
}

func captureAtomicReviewerSlotsWithTerminalVerifier(r *journeyRun, lineageID string, includeCorrectableFinding bool, verifyTerminal func(Observation, []string) error) error {
	var lenses []string
	var last Observation
	for capture := 0; capture < 4; capture++ {
		status, err := readAtomicReviewStatus(r, lineageID)
		if err != nil {
			return err
		}
		transition := status.NextTransition
		if transition.Kind != "collect" || transition.ReasonCode != "reviewer_results_required" || len(transition.Collect.Inputs) == 0 {
			return fmt.Errorf("atomic capture %d STATUS = %+v, want a reviewer-result slot", capture, transition)
		}
		input := transition.Collect.Inputs[0]
		values := map[string]string{}
		for _, argument := range input.Arguments {
			values[argument.Name] = argument.Value
		}
		binding := b5SlotBinding{values["lineage"], values["target"], values["expected-revision"], values["lens"], values["order"]}
		if binding.Lineage != lineageID || binding.Target == "" || binding.Revision == "" || binding.Lens == "" || binding.Order == "" {
			return fmt.Errorf("atomic capture %d binding = %+v", capture, input)
		}
		lenses = append(lenses, binding.Lens)
		payload, err := b5ReviewerPayload(capture == 0 && includeCorrectableFinding, input.ArtifactSubject.SubjectHash, status.paths())
		if err != nil {
			return err
		}
		path, err := writeScratch(r.sandbox, "atomic-reviewer-"+strconv.Itoa(capture)+".json", payload)
		if err != nil {
			return err
		}
		last = r.run(b5CaptureResultArgs(r, binding.Lineage, binding.Target, binding.Revision, binding.Lens, binding.Order, path), true)
		if last.ExitCode != 0 {
			return fmt.Errorf("capture atomic reviewer slot %d: %s", capture, firstLine(last.Stderr))
		}
	}
	if verifyTerminal != nil {
		return verifyTerminal(last, lenses)
	}
	return nil
}

func requireAtomicLastCaptureReviewerResults(observation Observation, lenses []string) error {
	var closure struct {
		Schema          string          `json:"schema"`
		State           string          `json:"state"`
		Acknowledgement json.RawMessage `json:"acknowledgement"`
		ReviewerResults []struct {
			Lens       string            `json:"lens"`
			Findings   []json.RawMessage `json:"findings"`
			Evidence   []string          `json:"evidence"`
			ResultHash string            `json:"result_hash"`
		} `json:"reviewer_results"`
	}
	if err := json.Unmarshal([]byte(observation.Stdout), &closure); err != nil {
		return fmt.Errorf("decode final reviewer capture closure: %w", err)
	}
	canonical := b5CanonicalLenses
	if closure.Schema != "lsh.review-last-event-closure/v1" || closure.State != "approved" || len(closure.Acknowledgement) == 0 ||
		len(lenses) != len(canonical) || len(closure.ReviewerResults) != len(canonical) {
		return fmt.Errorf("final reviewer capture closure = %+v, want approved acknowledgement with every canonical selected-lens result", closure)
	}
	for index, result := range closure.ReviewerResults {
		hash := result.ResultHash
		ok := lenses[index] == canonical[index] && result.Lens == canonical[index] && len(result.Findings) == 0 &&
			len(result.Evidence) == 1 && result.Evidence[0] == b5CanonicalReviewerEvidence &&
			strings.HasPrefix(hash, "sha256:") && len(hash) == len("sha256:")+64
		if !ok {
			return fmt.Errorf("final reviewer result %d = %+v, want the canonical selected-lens readback", index, result)
		}
	}
	return nil
}

// b5SelectedSlotBindings validates every reviewer slot a STATUS publishes and
// returns their bindings in order.
func b5SelectedSlotBindings(status statusEnvelope, lineageID string) ([]b5SlotBinding, error) {
	bindings := []b5SlotBinding{}
	for index, input := range status.NextTransition.Collect.Inputs {
		var binding b5SlotBinding
		for _, argument := range input.Arguments {
			switch argument.Name {
			case "lineage":
				binding.Lineage = argument.Value
			case "target":
				binding.Target = argument.Value
			case "expected-revision":
				binding.Revision = argument.Value
			case "lens":
				binding.Lens = argument.Value
			case "order":
				binding.Order = argument.Value
			}
		}
		valid := input.Name == "reviewer_result" && input.CaptureOperation == "review.capture-result" &&
			input.ArtifactSubject.SubjectHash != "" && binding.Lineage == lineageID &&
			binding.Target != "" && binding.Revision != "" && binding.Lens != "" && binding.Order == strconv.Itoa(index)
		if !valid {
			return nil, fmt.Errorf("selected reviewer slot %d = %+v", index, input)
		}
		bindings = append(bindings, binding)
	}
	return bindings, nil
}

func captureExactSelectedReviewerSlots(r *journeyRun, lineageID string, includeCorrectableFinding bool) error {
	status, err := readAtomicReviewStatus(r, lineageID)
	if err != nil {
		return err
	}
	transition := status.NextTransition
	if status.Authority.LineageID != lineageID || status.Authority.State != "reviewing" || transition.Kind != "collect" ||
		transition.ReasonCode != "reviewer_results_required" || len(transition.Collect.Inputs) == 0 {
		return fmt.Errorf("exact active STATUS = authority=%+v transition=%+v, want selected reviewer slots", status.Authority, transition)
	}
	expected, err := b5SelectedSlotBindings(status, lineageID)
	if err != nil {
		return err
	}
	var last Observation
	for capture := range expected {
		current, err := readAtomicReviewStatus(r, lineageID)
		if err != nil {
			return err
		}
		remaining, err := b5SelectedSlotBindings(current, lineageID)
		if err != nil || len(remaining) != len(expected)-capture {
			return fmt.Errorf("selected reviewer slots after %d captures = %+v, %v", capture, current.NextTransition, err)
		}
		for index, binding := range remaining {
			if want := expected[capture+index]; binding != want {
				return fmt.Errorf("selected reviewer slot order changed after %d captures: got=%+v want=%+v", capture, binding, want)
			}
		}
		slot := remaining[0]
		subject := current.NextTransition.Collect.Inputs[0].ArtifactSubject.SubjectHash
		payload, err := b5ReviewerPayload(capture == 0 && includeCorrectableFinding, subject, current.paths())
		if err != nil {
			return err
		}
		path, err := writeScratch(r.sandbox, "exact-selected-reviewer-"+strconv.Itoa(capture)+".json", payload)
		if err != nil {
			return err
		}
		last = r.run(b5CaptureResultArgs(r, slot.Lineage, slot.Target, slot.Revision, slot.Lens, slot.Order, path), true)
		if last.ExitCode != 0 {
			return fmt.Errorf("capture selected reviewer slot %d: %s", capture, firstLine(last.Stderr))
		}
	}
	if includeCorrectableFinding {
		continued, ok, err := correctionStatusFromLastEventCapture(r, last)
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("final selected reviewer capture did not carry correction status continuation")
		}
		next := continued.NextTransition
		inputs := next.Collect.Inputs
		advanced := continued.Authority.LineageID == lineageID && continued.Authority.State == "correction_required" &&
			next.Kind == "collect" && next.ReasonCode == "correction_plan_required" && len(inputs) == 1 &&
			inputs[0].Name == "correction_lines" && inputs[0].CaptureOperation == "review.capture-correction-plan"
		if !advanced {
			return fmt.Errorf("full selected lens set did not advance to its correction-plan capture: authority=%+v transition=%+v", continued.Authority, next)
		}
		return rememberCorrectionStatusContinuation(r, lineageID, continued)
	}
	pending, err := readAtomicReviewStatus(r, lineageID)
	if err != nil {
		return err
	}
	next := pending.NextTransition
	exposed := pending.Authority.LineageID == lineageID && pending.Authority.State == "approved" && next.Kind == "execute" &&
		next.ReasonCode == "approved_acknowledgement_required" && next.Execute.Operation == "review.acknowledge-approved"
	if !exposed {
		return fmt.Errorf("clean full selected lens set did not expose pending acknowledgement: authority=%+v transition=%+v", pending.Authority, next)
	}
	_, err = atomicAcknowledgementTokens(pending, lineageID)
	return err
}

// ---------------------------------------------------------------------------
// Approved acknowledgement
// ---------------------------------------------------------------------------

func atomicAcknowledgementTokens(status statusEnvelope, lineageID string) ([]string, error) {
	execute := status.NextTransition.Execute
	arguments := execute.Arguments
	if len(arguments) != 5 {
		return nil, fmt.Errorf("acknowledgement arguments = %v, want five ordered values", arguments)
	}
	names := []string{"cwd", "lineage", "target", "expected-revision", "token"}
	tokens := make([]string, 0, len(arguments))
	for index, argument := range arguments {
		if argument.Name != names[index] || argument.Value == "" || argument.Token == "" {
			return nil, fmt.Errorf("acknowledgement argument %d = %+v, want %q", index, argument, names[index])
		}
		tokens = append(tokens, argument.Token)
	}
	if arguments[1].Value != lineageID || arguments[2].Value != status.TargetIdentity ||
		arguments[3].Value != status.Authority.Revision || len(arguments[4].Value) != 64 {
		return nil, fmt.Errorf("acknowledgement binding does not match pending authority: authority=%+v target=%q execute=%+v",
			status.Authority, status.TargetIdentity, execute)
	}
	return tokens, nil
}

func sameAtomicAcknowledgement(want, got statusEnvelope) error {
	wantNext, gotNext := want.NextTransition, got.NextTransition
	same := want.Authority == got.Authority && wantNext.Kind == gotNext.Kind && wantNext.ReasonCode == gotNext.ReasonCode &&
		wantNext.Execute.Operation == gotNext.Execute.Operation && wantNext.Execute.Command == gotNext.Execute.Command &&
		len(wantNext.Execute.Arguments) == len(gotNext.Execute.Arguments)
	if !same {
		return fmt.Errorf("restarted acknowledgement = authority=%+v transition=%+v, want authority=%+v transition=%+v",
			got.Authority, gotNext, want.Authority, wantNext)
	}
	for index, argument := range gotNext.Execute.Arguments {
		if expected := wantNext.Execute.Arguments[index]; argument != expected {
			return fmt.Errorf("restarted acknowledgement argument %d = %+v, want %+v", index, argument, expected)
		}
	}
	return nil
}

func requireAtomicLineageAcknowledged(r *journeyRun, lineageID string, selectors ...string) error {
	read := func() (statusEnvelope, error) {
		return readAtomicReviewStatusAt(r, r.sandbox.Repo, lineageID, selectors...)
	}
	first, err := read()
	if err != nil {
		return err
	}
	next := first.NextTransition
	pending := first.Authority.LineageID == lineageID && first.Authority.State == "approved" && first.Authority.Revision != "" &&
		next.Kind == "execute" && next.ReasonCode == "approved_acknowledgement_required" &&
		next.Execute.Operation == "review.acknowledge-approved"
	if !pending {
		return fmt.Errorf("pending approved STATUS = authority=%+v transition=%+v", first.Authority, next)
	}
	tokens, err := atomicAcknowledgementTokens(first, lineageID)
	if err != nil {
		return err
	}
	restarted, err := read()
	if err != nil {
		return err
	}
	if err := sameAtomicAcknowledgement(first, restarted); err != nil {
		return err
	}

	// A deliberately wrong token must be refused without touching the
	// pending continuation.
	wrong := strings.Repeat("0", 64)
	if first.executeArgument("token") == wrong {
		wrong = strings.Repeat("1", 64)
	}
	wrongArgs := append([]string{"review", "acknowledge-approved"}, tokens[:4]...)
	wrongArgs = append(wrongArgs, "--token="+wrong)
	if refused := r.run(wrongArgs, false); refused.ExitCode == 0 {
		return fmt.Errorf("wrong acknowledgement binding unexpectedly succeeded: %s", refused.Stdout)
	}
	after, err := read()
	if err != nil {
		return err
	}
	if err := sameAtomicAcknowledgement(first, after); err != nil {
		return fmt.Errorf("wrong acknowledgement mutated the pending continuation: %w", err)
	}

	acknowledged, err := runPrintedTransition(r, restarted)
	if err != nil {
		return err
	}
	if acknowledged.ExitCode != 0 {
		return fmt.Errorf("exact acknowledgement failed: %s", firstLine(acknowledged.Stderr))
	}
	replayed, err := runPrintedTransition(r, restarted)
	if err != nil {
		return err
	}
	if replayed.ExitCode == 0 {
		return fmt.Errorf("replayed acknowledgement unexpectedly succeeded: %s", replayed.Stdout)
	}

	inventory := r.run(productArgsFor(r, "review", "status"), false)
	var head authorityHead
	if err := json.Unmarshal([]byte(strings.TrimSpace(inventory.Stdout)), &head); err != nil {
		return fmt.Errorf("parse acknowledged lineage inventory: %w", err)
	}
	for _, entry := range head.Entries {
		if entry.LineageID == lineageID {
			return fmt.Errorf("acknowledged lineage %q remained durable: %+v", lineageID, entry)
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Journeys
// ---------------------------------------------------------------------------

func waveThreeJourneys() []Journey {
	return []Journey{{
		ID:     "j59-current-status-and-start-ignore-sibling-worktree-transaction",
		Title:  "#3587: selectorless current STATUS and START ignore an unrelated sibling worktree transaction",
		Source: "#3587: compact atomic review is bound to the selected worktree and candidate, never ambient sibling authority",
		Review: reviewOptedIn,
		Steps: []Step{
			{Name: "fixture: repository", Fixture: baseRepo},
			{Name: "fixture: sibling worktree stages the same candidate independently", Fixture: stageAtomicSiblingWorktrees},
			{
				Name:      "selectorless STATUS and current-worktree START ignore the sibling worktree transaction",
				Requires:  atomicReviewStatusCapability,
				Composite: proveCurrentStatusAndStartIgnoreSiblingWorktree,
			},
		},
	}}
}
