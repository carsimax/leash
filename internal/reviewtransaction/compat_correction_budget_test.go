package reviewtransaction

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

// compatBudgetSnapshot builds a current-changes snapshot in a fresh repo whose
// only change appends `lines` lines to tracked.txt.
func compatBudgetSnapshot(t *testing.T, lines int) Snapshot {
	t.Helper()
	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "tracked.txt", "base\n"+strings.Repeat("line\n", lines))
	snapshot, err := SnapshotBuilder{Repo: repo}.Build(context.Background(), Target{
		Kind:              TargetCurrentChanges,
		IntendedUntracked: []string{},
	})
	if err != nil {
		t.Fatalf("build snapshot with %d lines: %v", lines, err)
	}
	return snapshot
}

// compatBudgetState is the hand-built reviewing state the budget tests share.
func compatBudgetState(lineage, policyHash string, initial, current Snapshot, genesis []string, lines, budget int, policy string) CompactState {
	return CompactState{
		Schema:                 CompactStateSchema,
		LineageID:              lineage,
		Generation:             1,
		State:                  StateReviewing,
		InitialSnapshot:        initial,
		CurrentSnapshot:        current,
		GenesisPaths:           genesis,
		PolicyHash:             policyHash,
		RiskLevel:              RiskHigh,
		SelectedLenses:         supportedLenses,
		OriginalChangedLines:   lines,
		CorrectionBudget:       budget,
		CorrectionBudgetPolicy: policy,
		AdmittedRoleResults:    []CompactAdmittedRoleResult{},
		FixFindingIDs:          []string{},
		FixDeltaHash:           EmptyFixDeltaHash,
	}
}

func TestCompatFloorTwoBudgetGrantsOneLineReplacement(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "tracked.txt", "candidate\n")
	builder := SnapshotBuilder{Repo: repo}
	snapshot, err := builder.Build(ctx, Target{Kind: TargetCurrentChanges, IntendedUntracked: []string{}})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	risk, lines, err := builder.ClassifySnapshotRisk(ctx, snapshot)
	if err != nil {
		t.Fatalf("ClassifySnapshotRisk: %v", err)
	}
	legacy, err := CorrectionBudget(lines)
	if err != nil {
		t.Fatalf("CorrectionBudget(%d): %v", lines, err)
	}
	var lenses []string
	switch risk {
	case RiskMedium:
		lenses = []string{LensReliability}
	case RiskHigh:
		lenses = slices.Clone(supportedLenses)
	default:
		lenses = []string{}
	}
	const lineage = "floor-two-one-line"
	state, err := NewCompactState(Start{
		LineageID:            lineage,
		Mode:                 ModeOrdinaryBounded,
		Generation:           1,
		Snapshot:             snapshot,
		PolicyHash:           hash("a"),
		RiskLevel:            risk,
		SelectedLenses:       lenses,
		OriginalChangedLines: &lines,
	})
	if err != nil {
		t.Fatalf("NewCompactState: %v", err)
	}
	if state.CorrectionBudget < 2 {
		t.Errorf("CorrectionBudget = %d, want at least 2", state.CorrectionBudget)
	}
	if state.CorrectionBudget < legacy {
		t.Errorf("CorrectionBudget = %d, want at least the legacy %d", state.CorrectionBudget, legacy)
	}
	if state.CorrectionBudgetPolicy != "floor_two" {
		t.Errorf("CorrectionBudgetPolicy = %q, want floor_two", state.CorrectionBudgetPolicy)
	}
	if err := state.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}

	store, err := CompactAuthoritativeStore(ctx, repo, lineage)
	if err != nil {
		t.Fatalf("CompactAuthoritativeStore: %v", err)
	}
	revision, err := store.Replace("", "review/start", state)
	if err != nil {
		t.Fatalf("Replace: %v", err)
	}
	stored, err := os.ReadFile(store.StatePath())
	if err != nil {
		t.Fatalf("read state file: %v", err)
	}
	loaded, err := store.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded.Revision != revision {
		t.Fatalf("loaded revision = %q, want %q", loaded.Revision, revision)
	}
	if loaded.State.CorrectionBudgetPolicy != "floor_two" {
		t.Fatalf("loaded policy = %q, want floor_two", loaded.State.CorrectionBudgetPolicy)
	}
	if !bytes.Contains(stored, []byte(`"correction_budget_policy": "floor_two"`)) {
		t.Fatalf("state file does not record the floor_two policy:\n%s", stored)
	}
}

func TestCompatFloorTwoBudgetPreservesLegacyValidation(t *testing.T) {
	rows := []struct {
		name    string
		lines   int
		budget  int
		wantErr bool
	}{
		{"one-line historical budget one", 1, 1, false},
		{"two-line historical budget one", 2, 1, false},
		{"five-line historical budget three", 5, 3, false},
		{"one-line historical budget two is not legacy", 1, 2, true},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			state := compatBudgetState("legacy-budget-lineage", hash("b"),
				compatBudgetSnapshot(t, row.lines), compatBudgetSnapshot(t, row.lines),
				[]string{"tracked.txt"}, row.lines, row.budget, "")
			err := state.Validate()
			if row.wantErr && err == nil {
				t.Fatalf("Validate accepted budget %d for %d historical lines", row.budget, row.lines)
			}
			if !row.wantErr && err != nil {
				t.Fatalf("Validate rejected legacy budget %d for %d lines: %v", row.budget, row.lines, err)
			}
		})
	}
}

func TestCompatFloorTwoBudgetRejectsUnknownPolicy(t *testing.T) {
	state := compatBudgetState("unknown-policy-lineage", hash("c"),
		compatBudgetSnapshot(t, 4), compatBudgetSnapshot(t, 4),
		[]string{"tracked.txt"}, 4, 2, "floor_three")
	err := state.Validate()
	if err == nil || !strings.Contains(err.Error(), "policy") {
		t.Fatalf("Validate error = %v, want one naming the policy", err)
	}
}

func TestCompatSuccessorRejectsBudgetPolicyDrift(t *testing.T) {
	snapshot := compatBudgetSnapshot(t, 4)
	legacy, err := CorrectionBudget(4)
	if err != nil {
		t.Fatalf("CorrectionBudget(4): %v", err)
	}
	floorTwo, err := CompactCorrectionBudget(4)
	if err != nil {
		t.Fatalf("CompactCorrectionBudget(4): %v", err)
	}
	if legacy != floorTwo {
		t.Fatalf("test setup budgets differ: legacy %d, floor two %d", legacy, floorTwo)
	}
	previous := compatBudgetState("policy-immutable", hash("policy-immutable"),
		snapshot, snapshot, slices.Clone(snapshot.Paths), 4, floorTwo, CorrectionBudgetPolicyFloorTwo)
	for _, policy := range []string{"", "floor_three"} {
		next := previous
		next.State = StateCorrectionRequired
		next.CorrectionBudgetPolicy = policy
		err := validateCompactSuccessor("sha256:"+strings.Repeat("a", 64), previous, next, "review/complete-review")
		if !errors.Is(err, ErrInvalidSuccessor) {
			t.Fatalf("policy drift to %q: error = %v, want ErrInvalidSuccessor", policy, err)
		}
	}
}

func TestCompatPolicylessPersistencePreservesBytes(t *testing.T) {
	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "tracked.txt", "candidate\n")
	const lineage = "historical-policyless-round-trip"
	state := newCompactTestState(t, repo, lineage)
	budget, err := CorrectionBudget(state.OriginalChangedLines)
	if err != nil {
		t.Fatalf("CorrectionBudget(%d): %v", state.OriginalChangedLines, err)
	}
	state.CorrectionBudget = budget
	state.CorrectionBudgetPolicy = ""
	if err := state.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	store, err := CompactAuthoritativeStore(context.Background(), repo, lineage)
	if err != nil {
		t.Fatalf("CompactAuthoritativeStore: %v", err)
	}
	revision, err := store.Replace("", "review/start", state)
	if err != nil {
		t.Fatalf("Replace: %v", err)
	}
	before, err := os.ReadFile(store.StatePath())
	if err != nil {
		t.Fatalf("read state file: %v", err)
	}
	loaded, err := store.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	after, err := os.ReadFile(store.StatePath())
	if err != nil {
		t.Fatalf("re-read state file: %v", err)
	}
	if loaded.Revision != revision {
		t.Fatalf("loaded revision = %q, want %q", loaded.Revision, revision)
	}
	if loaded.State.CorrectionBudgetPolicy != "" {
		t.Fatalf("loaded policy = %q, want empty", loaded.State.CorrectionBudgetPolicy)
	}
	if !bytes.Equal(before, after) {
		t.Fatalf("loading rewrote the policy-less state file")
	}
}

func TestCompatOneLineReplacementAccounting(t *testing.T) {
	budget, err := CompactCorrectionBudget(1)
	if err != nil {
		t.Fatalf("CompactCorrectionBudget(1): %v", err)
	}
	if budget < 2 {
		t.Fatalf("CompactCorrectionBudget(1) = %d, want at least 2", budget)
	}
	const replacement = 1 + 1 // one addition plus one deletion
	if replacement > budget {
		t.Fatalf("a one-line replacement (%d changed lines) exceeds the budget %d", replacement, budget)
	}
}

func TestCompatCompactCorrectionBudgetBoundaries(t *testing.T) {
	rows := []struct{ original, want int }{
		{0, 0}, {1, 2}, {2, 2}, {3, 2}, {4, 2}, {5, 3}, {6, 3}, {7, 4}, {8, 4},
		{196, 98}, {399, 200}, {400, 200}, {401, 200}, {867, 200},
	}
	for _, row := range rows {
		t.Run(fmt.Sprint(row.original), func(t *testing.T) {
			got, err := CompactCorrectionBudget(row.original)
			if err != nil {
				t.Fatalf("CompactCorrectionBudget(%d): %v", row.original, err)
			}
			if got != row.want {
				t.Fatalf("CompactCorrectionBudget(%d) = %d, want %d", row.original, got, row.want)
			}
		})
	}
	if _, err := CompactCorrectionBudget(-1); err == nil {
		t.Fatalf("CompactCorrectionBudget(-1) succeeded, want an error")
	}
}
