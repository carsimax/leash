package reviewtransaction

import (
	"slices"
	"testing"
)

func TestCompatTargetProjectionsCompatible(t *testing.T) {
	rows := []struct {
		name               string
		existingKind       TargetKind
		existingProjection Projection
		requestedKind      TargetKind
		requestedProj      Projection
		want               bool
	}{
		{"exact projection remains compatible", TargetCurrentChanges, ProjectionStaged, TargetCurrentChanges, ProjectionStaged, true},
		{"workspace alias accepts default workspace", TargetCurrentChanges, ProjectionWorkspace, TargetCurrentChanges, "", true},
		{"default workspace alias accepts workspace", TargetBaseWorkspaceOverlay, "", TargetBaseWorkspaceOverlay, ProjectionWorkspace, true},
		{"staged current changes accepts workspace current changes", TargetCurrentChanges, ProjectionStaged, TargetCurrentChanges, ProjectionWorkspace, true},
		{"workspace current changes accepts staged current changes", TargetCurrentChanges, ProjectionWorkspace, TargetCurrentChanges, ProjectionStaged, true},
		{"staged base diff accepts workspace base diff", TargetBaseDiff, ProjectionStaged, TargetBaseDiff, ProjectionWorkspace, true},
		{"workspace base diff accepts staged base diff", TargetBaseDiff, ProjectionWorkspace, TargetBaseDiff, ProjectionStaged, true},
		{"staged current changes accepts workspace base diff", TargetCurrentChanges, ProjectionStaged, TargetBaseDiff, ProjectionWorkspace, true},
		{"workspace base diff accepts staged current changes", TargetBaseDiff, ProjectionWorkspace, TargetCurrentChanges, ProjectionStaged, true},
		{"staged overlay does not accept workspace base diff", TargetBaseWorkspaceOverlay, ProjectionStaged, TargetBaseDiff, ProjectionWorkspace, false},
		{"staged current changes does not accept workspace fix diff", TargetCurrentChanges, ProjectionStaged, TargetFixDiff, ProjectionWorkspace, false},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			got := compactTargetProjectionsCompatible(row.existingKind, row.existingProjection, row.requestedKind, row.requestedProj)
			if got != row.want {
				t.Fatalf("compactTargetProjectionsCompatible(%q, %q, %q, %q) = %t, want %t",
					row.existingKind, row.existingProjection, row.requestedKind, row.requestedProj, got, row.want)
			}
		})
	}
}

// compatProjectionFixture builds the validated state and the start request
// that replaces its initial snapshot with live.
func compatProjectionFixture(live func(base Snapshot) Snapshot) (CompactState, CompactState, Snapshot) {
	emptyProof := hashCanonical("lsh.intended-untracked/v1")
	paths := []string{"tracked.go"}
	base := Snapshot{
		Kind:                   TargetCurrentChanges,
		Projection:             ProjectionStaged,
		BaseTree:               "base",
		CandidateTree:          "candidate",
		Paths:                  paths,
		PathsDigest:            digestPaths(paths),
		IntendedUntracked:      []string{},
		IntendedUntrackedProof: emptyProof,
	}
	state := CompactState{
		InitialSnapshot: base,
		CurrentSnapshot: base,
		GenesisPaths:    slices.Clone(base.Paths),
	}
	liveSnapshot := live(base)
	requested := state
	requested.InitialSnapshot = liveSnapshot
	return state, requested, liveSnapshot
}

func TestCompatProjectionGovernancePredicates(t *testing.T) {
	state, requested, live := compatProjectionFixture(func(base Snapshot) Snapshot {
		return Snapshot{
			Kind:                   TargetBaseDiff,
			Projection:             ProjectionWorkspace,
			BaseTree:               base.BaseTree,
			CandidateTree:          base.CandidateTree,
			PathsDigest:            base.PathsDigest,
			Paths:                  slices.Clone(base.Paths),
			IntendedUntracked:      slices.Clone(base.IntendedUntracked),
			IntendedUntrackedProof: base.IntendedUntrackedProof,
		}
	})
	if !compactStartDeliveryScopeMatches(state, requested) {
		t.Fatalf("compactStartDeliveryScopeMatches = false, want true across compatible projections")
	}
	if !compactLiveTargetMatchesValidatedSnapshot(state, live, true) {
		t.Fatalf("compactLiveTargetMatchesValidatedSnapshot(require current) = false, want true")
	}
}

func TestCompatDiscoveryExactCandidateIgnoresIntendedUntracked(t *testing.T) {
	state, requested, live := compatProjectionFixture(func(base Snapshot) Snapshot {
		return Snapshot{
			Kind:                   TargetBaseDiff,
			Projection:             ProjectionWorkspace,
			BaseTree:               base.BaseTree,
			CandidateTree:          base.CandidateTree,
			PathsDigest:            base.PathsDigest,
			Paths:                  slices.Clone(base.Paths),
			IntendedUntracked:      []string{"draft.md"},
			IntendedUntrackedProof: "different-proof",
		}
	})
	if compactStartDeliveryScopeMatches(state, requested) {
		t.Fatalf("compactStartDeliveryScopeMatches = true, want false when the intended-untracked side band differs")
	}
	if !compactLiveTargetMatchesValidatedSnapshot(state, live, true) {
		t.Fatalf("compactLiveTargetMatchesValidatedSnapshot(require current) = false, want true")
	}
	if compactLiveTargetMatchesValidatedSnapshot(state, live, false) {
		t.Fatalf("compactLiveTargetMatchesValidatedSnapshot(without current) = true, want false")
	}
}
