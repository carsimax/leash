package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
)

const (
	frozenLineageTracked   = "internal/frozen.go"
	frozenLineageUntracked = "docs/frozen-input.txt"
	frozenLineageDrift     = "docs/live-drift.txt"
	frozenLineageSource    = "package frozen\n\nfunc Value() int { return 1 }\n"
	frozenLineageChanged   = "package frozen\n\nfunc Value() int { return 2 }\n"
)

// frozenLineageStatusCapability is the eight-flag STATUS surface shared with
// other units; steps reference this var directly.
var frozenLineageStatusCapability = &Capability{
	Verb: []string{"review", "status"},
	Flags: []string{"--cwd", "--contract", "--agent", "--lineage", "--next-transition", "--untracked-scope",
		"--expected-untracked-inventory", "--intended-untracked"},
}

// b6FrozenBindingMembers are the STATUS members that must survive live drift
// byte for byte, in the order they are checked.
var b6FrozenBindingMembers = []string{"authority", "frozen", "target_identity", "projection", "next_transition"}

func frozenLineageResumeJourneys() []Journey {
	return []Journey{{
		ID:     "j90-explicit-frozen-reviewing-lineage-resumes-after-drift",
		Title:  "Explicit frozen reviewing lineage resumes its pending slot after live workspace drift",
		Source: "issue #2016: explicit compact-v2 selection resumes only immutable pending review input, never live workspace drift",
		Review: reviewOptedIn,
		Steps: []Step{
			{Name: "fixture: repository", Fixture: baseRepo},
			{
				Name:     "clear any clone-local review override (a clone may only ever assert off)",
				Requires: modeCapability,
				Args:     productArgs("review", "mode", "enable", "--scope", "clone", "--json"),
			},
			{
				Name:      "v2 Claude Code frozen review resumes after tracked and intended-untracked drift",
				Requires:  frozenLineageStatusCapability,
				Composite: exerciseFrozenLineageResume,
			},
		},
	}}
}

// frozenAuthorityInventory snapshots the review transaction store of the
// repository's common git directory without invoking the product. The count
// is the number of top-level store entries.
func frozenAuthorityInventory(r *journeyRun) ([]byte, int, error) {
	commonDir, err := gitOut(r.sandbox, r.sandbox.Repo, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return nil, 0, err
	}
	store := filepath.Join(strings.TrimSpace(commonDir), "lsh", "review-transactions", "v2")
	entries, err := os.ReadDir(store)
	if err != nil {
		return nil, 0, err
	}
	var snapshot bytes.Buffer
	walkErr := filepath.WalkDir(store, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("authority inventory contains symlink %q", path)
		}
		if entry.IsDir() || entry.Name() == "LOCK" {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(store, path)
		if err != nil {
			return err
		}
		snapshot.WriteString(relative + "\n" + strconv.Itoa(len(content)) + "\n")
		snapshot.Write(content)
		return nil
	})
	return snapshot.Bytes(), len(entries), walkErr
}

// frozenLineageStatus runs one v2 Claude Code STATUS read and returns it both
// decoded and as raw members.
func frozenLineageStatus(r *journeyRun, lineage string, selectors ...string) (statusEnvelope, map[string]json.RawMessage, error) {
	argv := []string{"review", "status", "--cwd", r.sandbox.Repo, "--contract", reviewContractV2,
		"--agent", "claude-code", "--next-transition"}
	if lineage != "" {
		argv = append(argv, "--lineage", lineage)
	}
	argv = append(argv, selectors...)
	observation := r.run(argv, false)
	if observation.ExitCode != 0 {
		return statusEnvelope{}, nil, fmt.Errorf("STATUS exited %d: %s", observation.ExitCode, firstLine(observation.Stderr))
	}
	raw := []byte(strings.TrimSpace(observation.Stdout))
	var envelope statusEnvelope
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return envelope, nil, fmt.Errorf("parse STATUS: %w", err)
	}
	var members map[string]json.RawMessage
	if err := json.Unmarshal(raw, &members); err != nil {
		return envelope, nil, fmt.Errorf("parse complete STATUS: %w", err)
	}
	return envelope, members, nil
}

// frozenLineageSelectedStatus reads STATUS once to learn the untracked
// inventory token, then again selecting the intended untracked paths.
func frozenLineageSelectedStatus(r *journeyRun, lineage string, intended ...string) (statusEnvelope, map[string]json.RawMessage, error) {
	first, _, err := frozenLineageStatus(r, lineage)
	if err != nil {
		return statusEnvelope{}, nil, err
	}
	if first.NextTransition.Kind != "collect" || first.NextTransition.ReasonCode != "intended_untracked_selection_required" {
		return statusEnvelope{}, nil, fmt.Errorf("STATUS did not collect intended untracked selection: %+v", first.NextTransition)
	}
	return frozenLineageStatus(r, lineage, b6UntrackedSelectors(first.argument("expected_untracked_inventory"), intended...)...)
}

func b6UntrackedSelectors(inventory string, intended ...string) []string {
	selectors := []string{"--untracked-scope=select", "--expected-untracked-inventory=" + inventory}
	for _, path := range intended {
		selectors = append(selectors, "--intended-untracked="+path)
	}
	return selectors
}

func requireFrozenReviewerBinding(status statusEnvelope, document map[string]json.RawMessage, lineage string) error {
	authority, transition := status.Authority, status.NextTransition
	if authority.LineageID != lineage || authority.State != "reviewing" || authority.Revision == "" ||
		status.TargetIdentity == "" || transition.Kind != "collect" ||
		transition.ReasonCode != "reviewer_results_required" || len(transition.Collect.Inputs) != 1 {
		return fmt.Errorf("frozen reviewer STATUS = authority=%+v target=%q transition=%+v", status.Authority, status.TargetIdentity, status.NextTransition)
	}

	input := transition.Collect.Inputs[0]
	if input.Name != "reviewer_result" || input.CaptureOperation != "review.capture-result" ||
		input.ArtifactSubject.SubjectHash == "" || len(status.paths()) != 2 ||
		status.argument("lineage") != lineage || status.argument("target") != status.TargetIdentity ||
		status.argument("expected-revision") != authority.Revision || status.argument("lens") == "" ||
		status.argument("order") != "0" || status.argument("repository-context") == "" {
		return fmt.Errorf("frozen reviewer collect binding = %+v", input)
	}

	for _, member := range b6FrozenBindingMembers {
		if _, present := document[member]; !present {
			return fmt.Errorf("frozen reviewer STATUS omitted %s", member)
		}
	}

	var frozen struct {
		Tier                 string `json:"tier"`
		OriginalChangedLines int    `json:"original_changed_lines"`
		CorrectionBudget     int    `json:"correction_budget"`
	}
	var projection struct {
		BaseTree               string   `json:"base_tree"`
		InitialReviewTree      string   `json:"initial_review_tree"`
		CurrentCandidateTree   string   `json:"current_candidate_tree"`
		Paths                  []string `json:"paths"`
		IntendedUntracked      []string `json:"intended_untracked"`
		IntendedUntrackedProof string   `json:"intended_untracked_proof"`
	}
	err := json.Unmarshal(document["frozen"], &frozen)
	if err == nil {
		err = json.Unmarshal(document["projection"], &projection)
	}
	if err != nil || frozen.Tier != "medium" || frozen.OriginalChangedLines <= 0 || frozen.CorrectionBudget <= 0 ||
		projection.BaseTree == "" || projection.InitialReviewTree == "" || projection.CurrentCandidateTree == "" ||
		projection.IntendedUntrackedProof == "" || len(projection.Paths) != 2 ||
		!reflect.DeepEqual(projection.IntendedUntracked, []string{frozenLineageUntracked}) {
		return fmt.Errorf("frozen authority/projection binding = frozen=%+v projection=%+v", frozen, projection)
	}
	return nil
}

func requireSameFrozenBinding(before, after map[string]json.RawMessage) error {
	for _, member := range b6FrozenBindingMembers {
		if !bytes.Equal(before[member], after[member]) {
			return fmt.Errorf("live drift changed frozen %s binding", member)
		}
	}
	return nil
}

func captureFrozenReviewerResult(r *journeyRun, status statusEnvelope) error {
	subject := ""
	if inputs := status.NextTransition.Collect.Inputs; len(inputs) > 0 {
		subject = inputs[0].ArtifactSubject.SubjectHash
	}
	payload, err := synthesizeReviewerResult(subject, status.paths())
	if err != nil {
		return err
	}
	path, err := writeScratch(r.sandbox, "frozen-reviewer.json", payload)
	if err != nil {
		return err
	}
	observation := r.run([]string{"review", "capture-result", "--cwd", r.sandbox.Repo,
		"--lineage", status.argument("lineage"), "--target", status.argument("target"),
		"--expected-revision", status.argument("expected-revision"),
		"--lens", status.argument("lens"), "--order", status.argument("order"), "--input", path}, true)
	if observation.ExitCode != 0 {
		return fmt.Errorf("capture frozen result exited %d: %s", observation.ExitCode, firstLine(observation.Stderr))
	}
	return nil
}

// startFrozenLineageWithConsent runs the printed START with relayed consent
// granted and remembers the lineage it created.
func startFrozenLineageWithConsent(r *journeyRun, status statusEnvelope) error {
	command := status.NextTransition.Execute.Command
	words, err := printedCommandArguments(command)
	if err != nil {
		return err
	}
	granted := false
	for index, word := range words {
		if word == "--consent=relay" {
			words[index] = "--consent=granted"
			granted = true
		}
	}
	if !granted {
		return fmt.Errorf("printed START did not request consent: %q", command)
	}
	observation := r.run(words, false)
	if observation.ExitCode != 0 || rememberLineage(r.sandbox, observation) != nil || r.sandbox.Lineage == "" {
		return fmt.Errorf("granted printed START = exit %d lineage %q: %s", observation.ExitCode, r.sandbox.Lineage, firstLine(observation.Stderr))
	}
	return nil
}

// b6DriftFrozenWorkspace stages a changed tracked file and adds an untracked
// drift file.
func b6DriftFrozenWorkspace(sandbox *Sandbox) error {
	if err := b6StageFrozenSource(sandbox, frozenLineageChanged); err != nil {
		return err
	}
	return sandbox.write(filepath.Join(sandbox.Repo, frozenLineageDrift), "live drift\n")
}

func b6StageFrozenSource(sandbox *Sandbox, content string) error {
	if err := sandbox.write(filepath.Join(sandbox.Repo, frozenLineageTracked), content); err != nil {
		return err
	}
	return sandbox.git(sandbox.Repo, "add", "--", frozenLineageTracked)
}

func b6CollectsIntendedSelection(status statusEnvelope) bool {
	return status.NextTransition.Kind == "collect" && status.NextTransition.ReasonCode == "intended_untracked_selection_required"
}

func b6ExecutesOperation(status statusEnvelope, operation string) bool {
	return status.NextTransition.Kind == "execute" && status.NextTransition.Execute.Operation == operation
}

func exerciseFrozenLineageResume(r *journeyRun) error {
	sandbox := r.sandbox

	if err := b6StageFrozenSource(sandbox, frozenLineageSource); err != nil {
		return err
	}
	if err := sandbox.write(filepath.Join(sandbox.Repo, frozenLineageUntracked), "frozen\n"); err != nil {
		return err
	}

	initial, _, err := frozenLineageStatus(r, "")
	if err != nil || !b6CollectsIntendedSelection(initial) {
		return fmt.Errorf("initial selectorless STATUS = %+v, %v", initial.NextTransition, err)
	}
	initialInventory := initial.argument("expected_untracked_inventory")

	selected, _, err := frozenLineageSelectedStatus(r, "", frozenLineageUntracked)
	if err != nil || !b6ExecutesOperation(selected, "review.start") {
		return fmt.Errorf("selected v2 Claude Code START = %+v, %v", selected.NextTransition, err)
	}
	if err := startFrozenLineageWithConsent(r, selected); err != nil {
		return err
	}
	lineage := sandbox.Lineage

	pending, beforeDocument, err := frozenLineageStatus(r, lineage)
	if err != nil {
		return err
	}
	if err := requireFrozenReviewerBinding(pending, beforeDocument, lineage); err != nil {
		return err
	}
	beforeStore, beforeCount, err := frozenAuthorityInventory(r)
	if err != nil {
		return err
	}

	if err := b6DriftFrozenWorkspace(sandbox); err != nil {
		return err
	}
	drifted, _, err := frozenLineageStatus(r, "")
	if err != nil || !b6CollectsIntendedSelection(drifted) {
		return fmt.Errorf("drifted selectorless STATUS = %+v, %v", drifted.NextTransition, err)
	}

	resumed, afterDocument, err := frozenLineageStatus(r, lineage)
	if err != nil {
		return err
	}
	if err := requireFrozenReviewerBinding(resumed, afterDocument, lineage); err != nil {
		return err
	}
	if err := requireSameFrozenBinding(beforeDocument, afterDocument); err != nil {
		return err
	}
	afterStore, afterCount, err := frozenAuthorityInventory(r)
	if err != nil || afterCount != beforeCount || !bytes.Equal(beforeStore, afterStore) {
		return fmt.Errorf("read-only frozen STATUS mutated authority inventory: count %d/%d err=%v", beforeCount, afterCount, err)
	}

	if err := captureFrozenReviewerResult(r, resumed); err != nil {
		return err
	}
	occupied, _, err := frozenLineageStatus(r, lineage)
	if err != nil {
		return err
	}
	if occupied.NextTransition.Kind != "stop" || occupied.NextTransition.ReasonCode != "native_stop_required" {
		return fmt.Errorf("drifted occupied frozen status = %+v", occupied.NextTransition)
	}
	refused := r.run([]string{"review", "finalize", "--cwd", sandbox.Repo, "--lineage", lineage, "--captured-results=true"}, false)
	if refused.ExitCode == 0 {
		return fmt.Errorf("drifted frozen finalize must refuse, got exit 0")
	}

	if err := b6StageFrozenSource(sandbox, frozenLineageSource); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(sandbox.Repo, frozenLineageDrift)); err != nil {
		return err
	}
	restored, _, err := frozenLineageStatus(r, lineage, b6UntrackedSelectors(initialInventory, frozenLineageUntracked)...)
	if err != nil || !b6ExecutesOperation(restored, "review.finalize") {
		return fmt.Errorf("restored frozen finalize = %+v, %v", restored.NextTransition, err)
	}
	finalized, err := runPrintedTransition(r, restored)
	if err != nil || finalized.ExitCode != 0 {
		return fmt.Errorf("finalize captured result = %+v, %v", finalized, err)
	}

	evidence, _, err := frozenLineageSelectedStatus(r, lineage, frozenLineageUntracked)
	if err != nil || evidence.NextTransition.Kind != "collect" || evidence.NextTransition.ReasonCode != "verification_evidence_required" {
		return fmt.Errorf("frozen verification evidence = %+v, %v", evidence.NextTransition, err)
	}
	evidencePath, err := writeScratch(sandbox, "frozen-evidence.txt", []byte("focused verification passed\n"))
	if err != nil {
		return err
	}
	captured := r.run([]string{"review", "capture-evidence", "--cwd", sandbox.Repo,
		"--lineage", evidence.argument("lineage"), "--target", evidence.argument("target"),
		"--expected-revision", evidence.argument("expected-revision"),
		"--outcome", "passed", "--input", evidencePath}, false)
	if captured.ExitCode != 0 {
		return fmt.Errorf("capture frozen evidence exited %d: %s", captured.ExitCode, firstLine(captured.Stderr))
	}

	approval, _, err := frozenLineageSelectedStatus(r, lineage, frozenLineageUntracked)
	if err != nil || !b6ExecutesOperation(approval, "review.finalize") {
		return fmt.Errorf("frozen approval finalize = %+v, %v", approval.NextTransition, err)
	}
	approved, err := runPrintedTransition(r, approval)
	if err != nil || approved.ExitCode != 0 {
		return fmt.Errorf("finalize frozen evidence = %+v, %v", approved, err)
	}

	if err := b6DriftFrozenWorkspace(sandbox); err != nil {
		return err
	}
	applicability, document, err := frozenLineageSelectedStatus(r, lineage, frozenLineageUntracked, frozenLineageDrift)
	if err != nil {
		return err
	}
	var receipt struct {
		Status string `json:"status"`
	}
	_ = json.Unmarshal(document["receipt"], &receipt)
	if receipt.Status != "not_applicable" || !b6ExecutesOperation(applicability, "review.start") ||
		applicability.executeArgument("lineage") == lineage {
		return fmt.Errorf("drifted receipt applicability = %+v receipt=%q err=%v", applicability.NextTransition, receipt.Status, err)
	}

	delivery := r.run([]string{"review", "validate", "--cwd", sandbox.Repo, "--lineage", lineage, "--gate", "post-apply"}, false)
	if delivery.ExitCode == 0 {
		return fmt.Errorf("drifted delivery was authorized: %s", strings.TrimSpace(delivery.Stdout))
	}
	return nil
}
