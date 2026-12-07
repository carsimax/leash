package main

// Issue 1800 (under #3587): an active lineage whose correction is still
// pre-plan leaves through an exact, audited abandon, after which a fresh review
// is required and delivery falls back to ordinary unmanaged policy.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const issue1800Lineage = "issue-1800-pre-plan-abandon"

// issue1800Authority is the subset of the persisted state the journey reads.
type issue1800Authority struct {
	CorrectionBudget        int  `json:"correction_budget"`
	ProposedCorrectionLines *int `json:"proposed_correction_lines"`
	InitialSnapshot         struct {
		Identity string `json:"identity"`
	} `json:"initial_snapshot"`
}

func issue1800Journeys() []Journey {
	steps := b7SharedOpening()
	steps = append(steps,
		Step{Name: "fixture: stage candidate", Fixture: stageWaveCandidate},
		Step{
			Name:     "start product-created compact review with an exact active lineage",
			Requires: startNamedCapability,
			Args:     productArgs("review", "start", "--lineage", issue1800Lineage),
		},
		Step{
			Name:     "capture candidate finding and the full selected lens set for the exact active lineage",
			Requires: captureResultCapability,
			Composite: func(r *journeyRun) error {
				return captureExactSelectedReviewerSlots(r, issue1800Lineage, true)
			},
		},
		Step{Name: "freeze the pre-plan correction authority", Requires: statusCapability, Composite: prepareIssue1800Authority},
		Step{Name: "fixture: edit the frozen path to budget plus one", Fixture: applyIssue1800PrePlanEdit},
		Step{Name: "STATUS remains correction-plan-required", Requires: statusCapability, Composite: proveIssue1800PrePlanStatus},
		Step{Name: "forged and stale bindings refuse without mutation", Requires: abandonCapability, Composite: rejectIssue1800AbandonDecoys},
		Step{Name: "exact native abandon preserves audited provenance", Requires: abandonCapability, Composite: abandonIssue1800Authority},
		Step{
			Name:      "fresh selectorless review is required while delivery returns unmanaged ordinary policy",
			Requires:  validateCapability,
			Composite: proveIssue1800FreshReviewRequired,
		},
	)
	return []Journey{{
		ID:     "j91-audited-abandon-preplan-over-budget-correction",
		Title:  "#3587: an exact active-lineage pre-plan correction abandons audibly and requires a fresh review",
		Source: "issue #1800 D1800 under #3587: exact audited abandon is the supported pre-plan exit for an active lineage",
		Review: reviewOptedIn,
		Steps:  steps,
	}}
}

// issue1800State reads the lineage's raw state file, locating it through its
// own git call, and decodes the state member.
func issue1800State(r *journeyRun) ([]byte, issue1800Authority, error) {
	var authority issue1800Authority
	common, err := gitOut(r.sandbox, r.sandbox.Repo, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return nil, authority, err
	}
	path := filepath.Join(strings.TrimSpace(common), "lsh", "review-transactions", "v2", issue1800Lineage, "review-state.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, authority, err
	}
	var envelope struct {
		State issue1800Authority `json:"state"`
	}
	err = json.Unmarshal(raw, &envelope)
	return raw, envelope.State, err
}

// issue1800Entry returns the lineage's row of plain review status.
func issue1800Entry(r *journeyRun) (authorityEntry, error) {
	status, err := proveStoreStatus(r.sandbox)
	if err != nil {
		return authorityEntry{}, err
	}
	for _, listed := range status.Entries {
		if listed.LineageID == issue1800Lineage {
			return authorityEntry{
				LineageID:        listed.LineageID,
				State:            listed.State,
				Revision:         listed.Revision,
				SnapshotIdentity: listed.SnapshotIdentity,
				DiscardedWork:    listed.DiscardedWork,
			}, nil
		}
	}
	return authorityEntry{}, fmt.Errorf("native inventory omits %q", issue1800Lineage)
}

// prepareIssue1800Authority freezes the pre-plan correction authority in
// scratch once status, state and inventory agree on it.
func prepareIssue1800Authority(r *journeyRun) error {
	status, statusErr := readCorrectionStatusForContract(r, issue1800Lineage, reviewContractV2)
	raw, state, stateErr := issue1800State(r)
	entry, entryErr := issue1800Entry(r)

	frozen := statusErr == nil && stateErr == nil && entryErr == nil &&
		status.Authority != nil && status.Authority.State == "correction_required" &&
		status.NextTransition != nil && status.NextTransition.Kind == "collect" &&
		status.NextTransition.ReasonCode == "correction_plan_required" &&
		state.CorrectionBudget > 0 && state.ProposedCorrectionLines == nil &&
		len(status.Projection.Paths) == 1 && status.Projection.Paths[0] == "candidate.go" &&
		entry.Revision == status.Authority.Revision &&
		entry.SnapshotIdentity == state.InitialSnapshot.Identity
	if !frozen {
		return fmt.Errorf("pre-plan authority = status:%+v state:%+v errors:%v/%v/%v", status, state, statusErr, stateErr, entryErr)
	}
	scratch := r.sandbox.Scratch
	scratch["issue1800-budget"] = strconv.Itoa(state.CorrectionBudget)
	scratch["issue1800-state"] = string(raw)
	scratch["issue1800-lineage"] = entry.LineageID
	scratch["issue1800-revision"] = entry.Revision
	scratch["issue1800-snapshot"] = entry.SnapshotIdentity
	return nil
}

// applyIssue1800PrePlanEdit grows candidate.go to one line over the frozen
// correction budget and proves git counts exactly that.
func applyIssue1800PrePlanEdit(sandbox *Sandbox) error {
	rawBudget := sandbox.Scratch["issue1800-budget"]
	budget, err := strconv.Atoi(rawBudget)
	if err != nil || budget < 1 {
		return fmt.Errorf("correction budget = %q, %v", rawBudget, err)
	}
	var source strings.Builder
	source.WriteString("package candidate\n\n")
	for line := 1; line < budget; line++ {
		source.WriteString("// pre-plan correction detail\n")
	}
	source.WriteString("func value() int { return 2 }\n")
	if err := sandbox.write(filepath.Join(sandbox.Repo, "candidate.go"), source.String()); err != nil {
		return err
	}

	numstat, gitErr := gitOut(sandbox, sandbox.Repo, "diff", "--numstat")
	fields := strings.Fields(numstat)
	if gitErr != nil || len(fields) != 3 || fields[2] != "candidate.go" {
		return fmt.Errorf("pre-plan correction numstat = %q, %v", numstat, gitErr)
	}
	added, addedErr := strconv.Atoi(fields[0])
	removed, removedErr := strconv.Atoi(fields[1])
	if addedErr != nil || removedErr != nil || added+removed != budget+1 {
		return fmt.Errorf("pre-plan correction lines = %d+%d, want %d: %v/%v", added, removed, budget+1, addedErr, removedErr)
	}
	return nil
}

// proveIssue1800PrePlanStatus shows the over-budget edit leaves the authority
// untouched and remembers the store and candidate bytes for later steps.
func proveIssue1800PrePlanStatus(r *journeyRun) error {
	observation := r.run(productArgsFor(r, "review", "status", "--contract", reviewContractV2, "--next-transition", "--lineage", issue1800Lineage), false)
	raw, state, stateErr := issue1800State(r)
	entry, entryErr := issue1800Entry(r)
	store, _, storeErr := frozenAuthorityInventory(r)
	candidate, candidateErr := os.ReadFile(filepath.Join(r.sandbox.Repo, "candidate.go"))

	held := observation.ExitCode != 0 && strings.Contains(observation.Stdout, "operation_failed") &&
		stateErr == nil && entryErr == nil && storeErr == nil && candidateErr == nil &&
		state.ProposedCorrectionLines == nil &&
		string(raw) == r.sandbox.Scratch["issue1800-state"] &&
		entry.Revision == r.sandbox.Scratch["issue1800-revision"]
	if !held {
		return fmt.Errorf("pre-plan drift response = exit=%d stdout=%q state=%+v errors=%v/%v/%v/%v",
			observation.ExitCode, observation.Stdout, state, stateErr, entryErr, storeErr, candidateErr)
	}
	r.sandbox.Scratch["issue1800-store"] = string(store)
	r.sandbox.Scratch["issue1800-candidate"] = string(candidate)
	return nil
}

// issue1800Unchanged compares the authority, the active inventory and the
// candidate with the bytes frozen in scratch.
func issue1800Unchanged(r *journeyRun) error {
	scratch := r.sandbox.Scratch
	checks := []struct {
		name string
		read func() ([]byte, error)
		want string
	}{
		{"authority", func() ([]byte, error) {
			raw, _, err := issue1800State(r)
			return raw, err
		}, scratch["issue1800-state"]},
		{"active authority inventory", func() ([]byte, error) {
			store, _, err := frozenAuthorityInventory(r)
			return store, err
		}, scratch["issue1800-store"]},
		{"candidate source", func() ([]byte, error) {
			return os.ReadFile(filepath.Join(r.sandbox.Repo, "candidate.go"))
		}, scratch["issue1800-candidate"]},
	}
	for _, check := range checks {
		current, err := check.read()
		if err != nil || string(current) != check.want {
			return fmt.Errorf("%s changed after abandoned authorization: %v", check.name, err)
		}
	}
	return nil
}

// b7Issue1800Exact reads the lineage's status row and the exact abandon argv.
func b7Issue1800Exact(r *journeyRun) (authorityEntry, []string, error, error) {
	entry, entryErr := issue1800Entry(r)
	argv, argvErr := abandonArgs("issue1800-lineage", "issue1800-revision", "issue1800-snapshot", "")(r.sandbox)
	return entry, argv, entryErr, argvErr
}

// rejectIssue1800AbandonDecoys runs a forged and a stale abandon and proves
// both refuse without touching anything.
func rejectIssue1800AbandonDecoys(r *journeyRun) error {
	entry, exact, entryErr, argvErr := b7Issue1800Exact(r)
	if entryErr != nil || argvErr != nil {
		return fmt.Errorf("assemble native abandon authorization: %v %v", entryErr, argvErr)
	}
	last := len(exact) - 1

	forged := append([]string(nil), exact...)
	forged[last] = strings.Replace(forged[last], "actor=bench", "actor=forged", 1)

	staleRevision := b7StaleRevision(entry.Revision)
	stale := append([]string(nil), exact...)
	stale[7] = staleRevision
	stale[last] = renderAbandonAuthorization(authorityEntry{
		LineageID:        entry.LineageID,
		Revision:         staleRevision,
		SnapshotIdentity: entry.SnapshotIdentity,
		DiscardedWork:    entry.DiscardedWork,
	}, "bench", "operator_disposition")

	for _, decoy := range []struct {
		name string
		argv []string
	}{{"forged", forged}, {"stale", stale}} {
		observation := r.run(decoy.argv, false)
		if observation.ExitCode == 0 || strings.Contains(observation.Stdout, "quarantine_path") {
			return fmt.Errorf("%s abandon authorization succeeded", decoy.name)
		}
		if err := issue1800Unchanged(r); err != nil {
			return fmt.Errorf("%s decoy: %w", decoy.name, err)
		}
	}
	return nil
}

// b7StaleRevision changes a revision's last character to 0, or to 1 when it
// already ends in 0.
func b7StaleRevision(revision string) string {
	if revision == "" {
		return "0"
	}
	head, tail := revision[:len(revision)-1], revision[len(revision)-1:]
	if tail == "0" {
		return head + "1"
	}
	return head + "0"
}

// abandonIssue1800Authority runs the exact abandon and proves it quarantined
// the authority with its audited provenance.
func abandonIssue1800Authority(r *journeyRun) error {
	entry, exact, entryErr, argvErr := b7Issue1800Exact(r)
	if entryErr != nil || argvErr != nil {
		return fmt.Errorf("assemble exact abandon authorization: %v %v", entryErr, argvErr)
	}
	observation := r.run(exact, false)
	var result struct {
		Operation string `json:"operation"`
		Record    struct {
			LineageID      string `json:"lineage_id"`
			Reason         string `json:"reason"`
			Actor          string `json:"actor"`
			QuarantinePath string `json:"quarantine_path"`
			Abandonment    struct {
				Schema           string                 `json:"schema"`
				LineageID        string                 `json:"lineage_id"`
				Revision         string                 `json:"revision"`
				SnapshotIdentity string                 `json:"snapshot_identity"`
				DiscardedWork    authorityDiscardedWork `json:"discarded_work"`
			} `json:"abandonment"`
		} `json:"record"`
	}
	decodeErr := json.Unmarshal([]byte(strings.TrimSpace(observation.Stdout)), &result)
	record := result.Record
	abandonment := record.Abandonment
	audited := observation.ExitCode == 0 && decodeErr == nil &&
		result.Operation == "review/abandon" &&
		record.LineageID == entry.LineageID &&
		record.Reason == "operator_disposition" &&
		record.Actor == "bench" &&
		record.QuarantinePath != "" &&
		abandonment.Schema == "lsh.review-abandon-authorization/v2" &&
		abandonment.LineageID == entry.LineageID &&
		abandonment.Revision == entry.Revision &&
		abandonment.SnapshotIdentity == entry.SnapshotIdentity &&
		strings.Join(abandonment.DiscardedWork.CapturedLensResults, "\x00") == strings.Join(entry.DiscardedWork.CapturedLensResults, "\x00") &&
		abandonment.DiscardedWork.FindingsPresent == entry.DiscardedWork.FindingsPresent &&
		abandonment.DiscardedWork.EvidenceRecordsPresent == entry.DiscardedWork.EvidenceRecordsPresent
	if !audited {
		return fmt.Errorf("exact abandon result = exit %d record=%+v", observation.ExitCode, record)
	}

	residue, residueErr := os.ReadFile(filepath.Join(record.QuarantinePath, "residue", "review-state.json"))
	candidate, candidateErr := os.ReadFile(filepath.Join(r.sandbox.Repo, "candidate.go"))
	if residueErr != nil || candidateErr != nil ||
		!bytes.Equal(residue, []byte(r.sandbox.Scratch["issue1800-state"])) ||
		!bytes.Equal(candidate, []byte(r.sandbox.Scratch["issue1800-candidate"])) {
		return fmt.Errorf("abandon did not preserve quarantined authority or candidate bytes: %v/%v", residueErr, candidateErr)
	}

	status, err := proveStoreStatus(r.sandbox)
	if err != nil {
		return err
	}
	for _, listed := range status.Entries {
		if listed.LineageID == issue1800Lineage {
			return errors.New("abandoned authority remains active")
		}
	}
	return nil
}

// proveIssue1800FreshReviewRequired shows that after the abandon a fresh
// review must start and the post-apply gate is ordinary unmanaged policy.
func proveIssue1800FreshReviewRequired(r *journeyRun) error {
	status, statusErr := readCorrectionStatusForContract(r, "", reviewContractV2)
	gate := r.run([]string{"review", "validate", "--cwd", r.sandbox.Repo, "--gate", "post-apply"}, false)

	next := status.NextTransition
	fresh := statusErr == nil && status.Receipt.Status == "not_applicable" && status.Authority == nil &&
		next != nil && next.Kind == "execute" && next.Execute != nil && next.Execute.Operation == "review.start"
	if !fresh {
		return fmt.Errorf("post-abandon fresh selectorless status=%+v", status)
	}
	if err := requireUnmanagedShippedGate(gate, "post-apply"); err != nil {
		return fmt.Errorf("post-abandon ordinary delivery: %w", err)
	}
	return nil
}
