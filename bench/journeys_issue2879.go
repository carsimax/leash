package main

// Issue 2879: compact authority written by a released build is not read for
// compatibility; it is quarantined, exactly once, through a repair plan bound
// to this repository, while forged, stale and impossible records are refused.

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
	issue2879Lineage = "review-f8708016a901b4ff"
	issue2879Digest  = "sha256:7adf81305d031f928d9898c03be98d5e942132bfc98d209ee99f6fe3dd008259"
	issue2879Class   = "retired_compact_snapshot_identity"
)

// issue2879ReleasedRecord holds the exact review-state.json bytes a v2.2.4
// release wrote, taken from asset lsh_2.2.4_linux_amd64.tar.gz (SHA-256
// a6de9f21999fad2b22fed87e267bbb222782505b7316457bcb9af5e5a2217809).
//
//go:embed testdata/issue2879/released-v2.2.4-review-state.json
var issue2879ReleasedRecord []byte

func issue2879Journeys() []Journey {
	steps := b7SharedOpening()
	steps = append(steps,
		Step{Name: "fixture: stage unrelated current target", Fixture: stageProse("", "issue2879-current")},
		Step{Name: "fixture: replay exact released v2.2.4 authority bytes", Fixture: issue2879HistoricalFixture},
		Step{Name: "unrelated malformed entry blocks historical preflight", Requires: repairPreflightCapability, Composite: issue2879Plan},
		Step{
			Name:     "inspect historical authority offers repair",
			Requires: inspectAuthorityCapability,
			Args:     productArgs("review", "inspect-authority"),
			After:    inspectionAssertion("historical inspection", requireIssue2879HistoricalInspection),
		},
		Step{
			Name:     "preflight binds historical repair",
			Requires: repairPreflightCapability,
			Args:     productArgs("review", "repair", "--preflight"),
			After:    requireDispositionPlanEligible,
		},
		Step{Name: "forged and stale repair bindings refuse unchanged", Requires: repairDispositionExecuteCapability, Composite: issue2879Refuse},
		Step{Name: "authorized repair quarantines exactly once", Requires: repairDispositionExecuteCapability, Composite: issue2879Execute},
		Step{
			Name:     "unrelated current target remains routable",
			Requires: startNamedCapability,
			Args:     productArgs("review", "start", "--lineage", "issue2879-current"),
		},
		Step{Name: "decoy impossible identity remains ineligible", Requires: repairPreflightCapability, Composite: issue2879Decoy},
	)
	return []Journey{{
		ID:     "j92-released-compact-history-quarantines-without-compatibility",
		Title:  "Released compact history is quarantined through the bound repair plan",
		Source: "issue #2879 D-2879",
		Review: reviewOptedIn,
		Steps:  steps,
	}}
}

// issue2879HistoricalFixture replays the released record into the store,
// provided its bytes still hash to the pinned digest.
func issue2879HistoricalFixture(sandbox *Sandbox) error {
	if b7RecordDigest(issue2879ReleasedRecord) != issue2879Digest {
		return errors.New("released fixture digest drifted")
	}
	return b7WriteRecord(sandbox, issue2879Lineage, issue2879ReleasedRecord)
}

// issue2879Plan proves a malformed unrelated entry keeps the historical
// preflight from minting a plan, then removes that entry.
func issue2879Plan(r *journeyRun) error {
	sandbox := r.sandbox
	historical, historicalErr := storeStatePath(sandbox, issue2879Lineage)
	unrelated, unrelatedErr := storeStatePath(sandbox, "z-unrelated")
	if historicalErr != nil || unrelatedErr != nil {
		return errors.New("prepare unrelated malformed authority")
	}
	if err := os.MkdirAll(filepath.Dir(unrelated), 0o755); err != nil {
		return errors.New("prepare unrelated malformed authority")
	}
	if err := os.WriteFile(unrelated, []byte("{\n"), 0o644); err != nil {
		return errors.New("prepare unrelated malformed authority")
	}

	inspect := r.run(productArgsFor(r, "review", "inspect-authority"), false)
	preflight := r.run(productArgsFor(r, "review", "repair", "--preflight"), false)
	var report storeInspection
	reportErr := json.Unmarshal([]byte(inspect.Stdout), &report)
	var plan dispositionRepairResult
	planErr := json.Unmarshal([]byte(preflight.Stdout), &plan)
	historicalBytes, historicalReadErr := os.ReadFile(historical)
	unrelatedBytes, unrelatedReadErr := os.ReadFile(unrelated)

	diagnostics := report.EntryDiagnostics
	blocked := inspect.ExitCode == 0 && reportErr == nil && len(diagnostics) == 2 &&
		diagnostics[0].LineageID == issue2879Lineage && diagnostics[0].Problem == "outdated_compact_state" &&
		diagnostics[1].LineageID == "z-unrelated" && diagnostics[1].Problem == "malformed_compact_state" &&
		preflight.ExitCode == 0 && planErr == nil && plan.DispositionProviderInputs == nil &&
		historicalReadErr == nil && bytes.Equal(historicalBytes, issue2879ReleasedRecord) &&
		unrelatedReadErr == nil && string(unrelatedBytes) == "{\n"
	if !blocked {
		return errors.New("unrelated malformed authority produced a historical disposition plan")
	}
	return os.RemoveAll(filepath.Dir(unrelated))
}

// requireIssue2879HistoricalInspection needs the historical entry reported
// outdated with a single sanctioned repair exit.
func requireIssue2879HistoricalInspection(report storeInspection) error {
	diagnostics, exits := report.EntryDiagnostics, report.SanctionedExits
	if len(diagnostics) != 1 || diagnostics[0].LineageID != issue2879Lineage || diagnostics[0].Problem != "outdated_compact_state" ||
		len(exits) != 1 || exits[0].LineageID != issue2879Lineage || exits[0].Operation != "review repair" {
		return fmt.Errorf("historical inspection = %+v", report)
	}
	return nil
}

// issue2879Args is the `review repair` execute argv.
func issue2879Args(sandbox *Sandbox, plan, inventory, reason, authorization string) []string {
	return []string{
		"review", "repair", "--cwd", sandbox.Repo,
		"--plan-digest", plan,
		"--inventory-revision", inventory,
		"--actor", "bench",
		"--reason", reason,
		"--authorization", authorization,
	}
}

// issue2879Refuse runs three mis-bound repairs and proves each is refused
// without touching the authority or creating quarantine residue.
func issue2879Refuse(r *journeyRun) error {
	sandbox := r.sandbox
	historical, err := storeStatePath(sandbox, issue2879Lineage)
	if err != nil {
		return errors.New("prepare repair refusals")
	}
	original, err := os.ReadFile(historical)
	if err != nil {
		return errors.New("prepare repair refusals")
	}
	base, err := reviewTransactionsBase(sandbox)
	if err != nil {
		return errors.New("prepare repair refusals")
	}
	binding, err := dispositionRepositoryBinding(sandbox)
	if err != nil {
		return errors.New("prepare repair refusals")
	}

	plan := sandbox.Scratch[scratchDispositionPlanDigest]
	inventory := sandbox.Scratch[scratchDispositionInventoryRevision]
	const reason = "quarantine released historical record"
	attempts := []struct{ inventory, authorizedReason string }{
		{inventory, "forged authorization"},
		{inventory + "0", reason},
		{inventory, "stale authorization"},
	}
	for _, attempt := range attempts {
		authorization := dispositionAuthorization(binding, plan, attempt.inventory, "bench", attempt.authorizedReason, issue2879Class)
		observation := r.run(issue2879Args(sandbox, plan, attempt.inventory, reason, authorization), false)
		current, readErr := os.ReadFile(historical)
		if observation.ExitCode == 0 || readErr != nil || !bytes.Equal(current, original) {
			return fmt.Errorf("refused repair %q changed active authority", attempt.authorizedReason)
		}
		if _, statErr := os.Stat(filepath.Join(base, "quarantine")); !errors.Is(statErr, os.ErrNotExist) {
			return fmt.Errorf("refused repair %q created quarantine residue", attempt.authorizedReason)
		}
	}
	return nil
}

// issue2879Execute runs the bound repair twice and proves the record was
// quarantined once with its exact bytes and no receipt.
func issue2879Execute(r *journeyRun) error {
	sandbox := r.sandbox
	plan := sandbox.Scratch[scratchDispositionPlanDigest]
	inventory := sandbox.Scratch[scratchDispositionInventoryRevision]
	const reason = "quarantine released historical record"
	binding, err := dispositionRepositoryBinding(sandbox)
	if err != nil {
		return err
	}
	argv := issue2879Args(sandbox, plan, inventory, reason, dispositionAuthorization(binding, plan, inventory, "bench", reason, issue2879Class))
	for attempt := 0; attempt < 2; attempt++ {
		observation := r.run(argv, false)
		var result dispositionRepairResult
		decodeErr := json.Unmarshal([]byte(observation.Stdout), &result)
		if observation.ExitCode != 0 || decodeErr != nil || result.DispositionExecution == nil || result.DispositionExecution.Status != "committed" {
			return fmt.Errorf("historical repair replay %d = %s", attempt, observation.Stdout)
		}
	}

	historical, err := storeStatePath(sandbox, issue2879Lineage)
	if err != nil {
		return err
	}
	if _, statErr := os.Stat(historical); !errors.Is(statErr, os.ErrNotExist) {
		return errors.New("historical authority remains active")
	}
	base, err := reviewTransactionsBase(sandbox)
	if err != nil {
		return err
	}
	quarantine := filepath.Join(base, "quarantine")
	entries, err := os.ReadDir(quarantine)
	if err != nil || len(entries) != 1 {
		return errors.New("historical quarantine missing")
	}
	residue := filepath.Join(quarantine, entries[0].Name(), "residue")
	preserved, err := os.ReadFile(filepath.Join(residue, "review-state.json"))
	if err != nil || !bytes.Equal(preserved, issue2879ReleasedRecord) {
		return errors.New("historical quarantine did not preserve original bytes")
	}
	if _, statErr := os.Stat(filepath.Join(residue, "review-receipt.json")); !errors.Is(statErr, os.ErrNotExist) {
		return errors.New("historical repair created a receipt")
	}
	status := r.run(productArgsFor(r, "review", "status"), false)
	if status.ExitCode != 0 || strings.Contains(status.Stdout, issue2879Lineage) {
		return fmt.Errorf("status after historical repair = %s", status.Stdout)
	}
	return nil
}

// issue2879Decoy writes a checksum-valid record whose snapshot identities are
// impossible and proves the product treats it as malformed, not historical.
func issue2879Decoy(r *journeyRun) error {
	sandbox := r.sandbox
	if err := b7WriteRecord(sandbox, issue2879Lineage, issue2879ReleasedRecord); err != nil {
		return errors.New("write checksum-valid historical decoy")
	}
	path, err := storeStatePath(sandbox, issue2879Lineage)
	if err != nil {
		return errors.New("write checksum-valid historical decoy")
	}
	record, err := loadStoreRecord(path)
	if err != nil {
		return err
	}
	impossible := "sha256:" + strings.Repeat("0", 64)
	for _, key := range []string{"initial_snapshot", "current_snapshot"} {
		snapshot, found := orderedMember(record.state, key)
		if !found || !setOrderedMember(snapshot, "identity", impossible) {
			return errors.New("cannot forge impossible snapshot identity")
		}
	}
	if _, err := record.save(); err != nil {
		return err
	}

	before, beforeErr := os.ReadFile(path)
	inspect := r.run(productArgsFor(r, "review", "inspect-authority"), false)
	preflight := r.run(productArgsFor(r, "review", "repair", "--preflight"), false)
	after, afterErr := os.ReadFile(path)

	var report storeInspection
	reportErr := json.Unmarshal([]byte(inspect.Stdout), &report)
	var plan dispositionRepairResult
	planErr := json.Unmarshal([]byte(preflight.Stdout), &plan)
	diagnostics := report.EntryDiagnostics
	ineligible := inspect.ExitCode == 0 && reportErr == nil && len(diagnostics) == 1 &&
		diagnostics[0].LineageID == issue2879Lineage && diagnostics[0].Problem == "malformed_compact_state" &&
		len(report.SanctionedExits) == 0 &&
		preflight.ExitCode == 0 && planErr == nil && plan.DispositionProviderInputs == nil &&
		beforeErr == nil && afterErr == nil && bytes.Equal(before, after)
	if !ineligible {
		return errors.New("checksum-valid impossible identity received historical treatment")
	}
	return nil
}
