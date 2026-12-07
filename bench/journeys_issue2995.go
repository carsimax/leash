package main

// Issue 2995: two historical authority entries each get their own
// selector-scoped repair exit, so one can be quarantined while its sibling
// stays inspectable.

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	issue2995ApprovedLineage  = "review-a39b858db5f00bbb"
	issue2995EscalatedLineage = "review-a3118da0f4a4c425"
	issue2995ApprovedDigest   = "sha256:4aea6869248009c585d31c93647ab9feb1873e611beff4b5da26e89681c4edc1"
	issue2995EscalatedDigest  = "sha256:2c24d72820ddcae29676278db30fc5399e0a066db879f24bf0b57c246b5a9a5a"
	issue2995Class            = "retired_compact_snapshot_identity"
)

// The two v2.2.0 records; testdata/issue2995/PROVENANCE.md documents them.
//
//go:embed testdata/issue2995/released-v2.2.0-approved-review-state.json
var issue2995ApprovedRecord []byte

//go:embed testdata/issue2995/released-v2.2.0-escalated-review-state.json
var issue2995EscalatedRecord []byte

var (
	issue2995RepairPreflightSelectorCapability = &Capability{
		Verb:  []string{"review", "repair"},
		Flags: []string{"--cwd", "--preflight", "--successor-lineage", "--successor-revision"},
	}
	issue2995RepairDispositionSelectorExecuteCapability = &Capability{
		Verb:  []string{"review", "repair"},
		Flags: []string{"--cwd", "--plan-digest", "--inventory-revision", "--actor", "--reason", "--authorization", "--successor-lineage", "--successor-revision"},
	}
)

func issue2995Journeys() []Journey {
	steps := b7SharedOpening()
	steps = append(steps,
		Step{Name: "fixture: stage unrelated current target", Fixture: stageProse("", "issue2995-current")},
		Step{Name: "fixture: replay exact released v2.2.0 authority bytes", Fixture: issue2995HistoricalFixtures},
		Step{
			Name:     "inspect-authority offers one per-entry exit per historical entry",
			Requires: inspectAuthorityCapability,
			Args:     productArgs("review", "inspect-authority"),
			After:    inspectionAssertion("two-historical inspection", requireIssue2995Inspection),
		},
		Step{
			Name:     "selectorless preflight mints no plan but surfaces both selectors",
			Requires: repairPreflightCapability,
			Args:     productArgs("review", "repair", "--preflight"),
			After:    requireIssue2995SelectorsSurfaced,
		},
		Step{Name: "selector-scoped preflight mints exactly one entry's plan", Requires: issue2995RepairPreflightSelectorCapability, Composite: issue2995SelectorPreflight},
		Step{Name: "authorized selector-scoped repair quarantines exactly once", Requires: issue2995RepairDispositionSelectorExecuteCapability, Composite: issue2995Execute},
		Step{
			Name:     "sibling historical entry remains inspectable after the scoped repair",
			Requires: inspectAuthorityCapability,
			Args:     productArgs("review", "inspect-authority"),
			After:    inspectionAssertion("post-repair inspection", requireIssue2995SiblingInspection),
		},
	)
	return []Journey{{
		ID:     "j2995-selector-scoped-historical-disposition-quarantine",
		Title:  "Two historical authority entries expose per-entry selector-scoped repair exits",
		Source: "issue #2995",
		Review: reviewOptedIn,
		Steps:  steps,
	}}
}

// issue2995HistoricalFixtures replays the approved then the escalated record,
// each only when its bytes hash to its pinned digest.
func issue2995HistoricalFixtures(sandbox *Sandbox) error {
	records := []struct {
		lineage, digest string
		payload         []byte
	}{
		{issue2995ApprovedLineage, issue2995ApprovedDigest, issue2995ApprovedRecord},
		{issue2995EscalatedLineage, issue2995EscalatedDigest, issue2995EscalatedRecord},
	}
	for _, record := range records {
		if b7RecordDigest(record.payload) != record.digest {
			return fmt.Errorf("released fixture for %s digest drifted from its PROVENANCE pin", record.lineage)
		}
		if err := b7WriteRecord(sandbox, record.lineage, record.payload); err != nil {
			return err
		}
	}
	return nil
}

// b7Issue2995Order is the lineage order the product reports: escalated first.
func b7Issue2995Order() [2][2]string {
	return [2][2]string{
		{issue2995EscalatedLineage, issue2995EscalatedDigest},
		{issue2995ApprovedLineage, issue2995ApprovedDigest},
	}
}

// requireIssue2995Inspection needs both entries outdated, each with its own
// repair exit, escalated first.
func requireIssue2995Inspection(report storeInspection) error {
	order := b7Issue2995Order()
	diagnostics := report.EntryDiagnostics
	if len(diagnostics) != 2 {
		return fmt.Errorf("two-historical inspection diagnostics = %+v", diagnostics)
	}
	for index, want := range order {
		if diagnostics[index].LineageID != want[0] || diagnostics[index].Problem != "outdated_compact_state" {
			return fmt.Errorf("two-historical inspection diagnostics = %+v", diagnostics)
		}
	}
	exits := report.SanctionedExits
	if len(exits) != 2 {
		return fmt.Errorf("two-historical inspection sanctioned exits = %+v", exits)
	}
	for index, want := range order {
		if exits[index].LineageID != want[0] || exits[index].Operation != "review repair" {
			return fmt.Errorf("two-historical inspection sanctioned exits = %+v", exits)
		}
	}
	return nil
}

// requireIssue2995SelectorsSurfaced needs a selectorless preflight that mints
// no plan but names both historical entries, and remembers both selectors.
func requireIssue2995SelectorsSurfaced(sandbox *Sandbox, observation Observation) error {
	var result dispositionRepairResult
	if err := decodeWaveObservation(observation, &result, "review repair --preflight two-historical shape"); err != nil {
		return err
	}
	if result.DispositionProviderInputs != nil || len(result.DispositionSelectors) != 2 {
		return fmt.Errorf("review repair --preflight did not surface two per-entry historical selectors: %+v", result)
	}
	order := b7Issue2995Order()
	for index, want := range order {
		selector := result.DispositionSelectors[index]
		if selector.PredecessorLineageID != "" || selector.PredecessorExpectedRevision != "" {
			return fmt.Errorf("historical selector %d carries predecessor identity: %+v", index, selector)
		}
		if selector.SuccessorLineageID != want[0] || selector.SuccessorExpectedRevision != want[1] {
			return fmt.Errorf("historical selector %d = %+v, want %s bound to %s", index, selector, want[0], want[1])
		}
	}
	sandbox.Scratch[scratchDispositionSelector] = strings.Join([]string{"", "", order[0][0], order[0][1]}, "\n")
	sandbox.Scratch[scratchDispositionRemainingSelector] = strings.Join([]string{"", "", order[1][0], order[1][1]}, "\n")
	return nil
}

// issue2995SelectedSelector splits the remembered selector into its four
// fields: empty predecessor lineage and revision, then successor ones.
func issue2995SelectedSelector(sandbox *Sandbox) ([]string, error) {
	value, err := scratchValue(sandbox, scratchDispositionSelector)
	if err != nil {
		return nil, err
	}
	fields := strings.Split(value, "\n")
	if len(fields) != 4 || fields[0] != "" || fields[1] != "" || fields[2] == "" || fields[3] == "" {
		return nil, errors.New("j2995 retained an incomplete historical selector")
	}
	return fields, nil
}

// issue2995SelectorPreflight mints the selected entry's plan, then proves a
// stale selector revision is refused.
func issue2995SelectorPreflight(r *journeyRun) error {
	fields, err := issue2995SelectedSelector(r.sandbox)
	if err != nil {
		return err
	}
	scoped := r.run(productArgsFor(r, "review", "repair", "--preflight", "--successor-lineage", fields[2], "--successor-revision", fields[3]), false)
	var result dispositionRepairResult
	decodeErr := json.Unmarshal([]byte(scoped.Stdout), &result)
	if scoped.ExitCode != 0 || decodeErr != nil || result.DispositionProviderInputs == nil || len(result.DispositionSelectors) != 0 {
		return fmt.Errorf("selector-scoped preflight did not mint exactly one entry's plan: %d / %s / %s", scoped.ExitCode, scoped.Stdout, scoped.Stderr)
	}
	r.sandbox.Scratch[scratchDispositionPlanDigest] = result.DispositionProviderInputs.PlanDigest
	r.sandbox.Scratch[scratchDispositionInventoryRevision] = result.DispositionProviderInputs.AuthorityInventoryRevision

	stale := r.run(productArgsFor(r, "review", "repair", "--preflight", "--successor-lineage", fields[2], "--successor-revision", strings.Repeat("0", 64)), false)
	if stale.ExitCode == 0 || !strings.Contains(stale.Stderr, "no longer matches") {
		return fmt.Errorf("stale historical selector = %d / %s", stale.ExitCode, stale.Stderr)
	}
	return nil
}

// issue2995Execute runs the selector-scoped repair twice and proves only the
// selected entry was quarantined, with its exact released bytes.
func issue2995Execute(r *journeyRun) error {
	sandbox := r.sandbox
	fields, err := issue2995SelectedSelector(sandbox)
	if err != nil {
		return err
	}
	remaining := strings.Split(sandbox.Scratch[scratchDispositionRemainingSelector], "\n")
	plan := sandbox.Scratch[scratchDispositionPlanDigest]
	inventory := sandbox.Scratch[scratchDispositionInventoryRevision]
	binding, err := dispositionRepositoryBinding(sandbox)
	if err != nil {
		return err
	}
	const reason = "quarantine released historical entry"
	argv := []string{
		"review", "repair", "--cwd", sandbox.Repo,
		"--plan-digest", plan,
		"--inventory-revision", inventory,
		"--actor", "bench",
		"--reason", reason,
		"--authorization", dispositionAuthorization(binding, plan, inventory, "bench", reason, issue2995Class),
		"--successor-lineage", fields[2],
		"--successor-revision", fields[3],
	}
	for attempt := 0; attempt < 2; attempt++ {
		observation := r.run(argv, false)
		var result dispositionRepairResult
		decodeErr := json.Unmarshal([]byte(observation.Stdout), &result)
		execution := result.DispositionExecution
		if observation.ExitCode != 0 || decodeErr != nil || execution == nil || execution.Status != "committed" || execution.LineageID != fields[2] {
			return fmt.Errorf("selector-scoped historical repair attempt %d = %d / %s / %s", attempt, observation.ExitCode, observation.Stdout, observation.Stderr)
		}
	}

	selected, err := storeStatePath(sandbox, fields[2])
	if err != nil {
		return err
	}
	if _, statErr := os.Stat(selected); !errors.Is(statErr, os.ErrNotExist) {
		return fmt.Errorf("selected historical entry remains active: %v", statErr)
	}
	sibling, err := storeStatePath(sandbox, remaining[2])
	if err != nil {
		return err
	}
	siblingBytes, readErr := os.ReadFile(sibling)
	if readErr != nil || !bytes.Equal(siblingBytes, issue2995ApprovedRecord) {
		return errors.New("selector-scoped repair changed the sibling historical entry")
	}
	base, err := reviewTransactionsBase(sandbox)
	if err != nil {
		return err
	}
	quarantine := filepath.Join(base, "quarantine")
	entries, readErr := os.ReadDir(quarantine)
	if readErr != nil || len(entries) != 1 {
		return fmt.Errorf("selector-scoped repair quarantine inventory = %v (%v), want exactly one entry after replay", entries, readErr)
	}
	preserved, readErr := os.ReadFile(filepath.Join(quarantine, entries[0].Name(), "residue", "review-state.json"))
	if readErr != nil || !bytes.Equal(preserved, issue2995EscalatedRecord) {
		return errors.New("quarantine did not preserve the selected entry's exact released bytes")
	}
	return nil
}

// requireIssue2995SiblingInspection needs only the approved entry left, still
// outdated and still offered its repair exit.
func requireIssue2995SiblingInspection(report storeInspection) error {
	diagnostics := report.EntryDiagnostics
	if len(diagnostics) != 1 || diagnostics[0].LineageID != issue2995ApprovedLineage || diagnostics[0].Problem != "outdated_compact_state" {
		return fmt.Errorf("post-repair inspection diagnostics = %+v", diagnostics)
	}
	exits := report.SanctionedExits
	if len(exits) != 1 || exits[0].LineageID != issue2995ApprovedLineage || exits[0].Operation != "review repair" {
		return fmt.Errorf("post-repair inspection sanctioned exits = %+v", exits)
	}
	return nil
}
