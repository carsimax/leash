package reviewtransaction

import (
	"bytes"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// RecoverCompactAuthority with the scope-changed disposition creates a fresh,
// auditable successor only for a real path expansion or a pure genesis
// contraction, and only under an exact maintainer authorization.

// recoveryAuthorizationFixture is an independent oracle for the plain
// recovery authorization binding. It does not call production code.
func recoveryAuthorizationFixture(request CompactRecoveryRequest) string {
	return strings.Join([]string{
		"lsh.review-recovery-authorization/v1",
		"predecessor_lineage=" + request.PredecessorLineageID,
		"predecessor_revision=" + request.ExpectedPredecessorRevision,
		"target_identity=" + request.Successor.InitialSnapshot.Identity,
		"actor=" + strings.TrimSpace(request.Actor),
		"reason=" + strings.TrimSpace(request.Reason),
	}, "\n")
}

// correctionScopeRecoveryFixture persists a correction_required predecessor
// (generation 1, genesis [tracked.txt], one lens) in a fresh repository.
func correctionScopeRecoveryFixture(t *testing.T, lineage string) (string, CompactState, CompactStore, CompactRecord) {
	t.Helper()
	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "tracked.txt", "base\none\ntwo\nthree\nwrong\n")
	state, store, record := correctionRequiredCompactAuthority(t, repo, lineage)
	return repo, state, store, record
}

// correctionContractionRecoveryFixture is correctionScopeRecoveryFixture with
// deleted.txt also changed, so genesis is [deleted.txt, tracked.txt].
func correctionContractionRecoveryFixture(t *testing.T, lineage string) (string, CompactState, CompactStore, CompactRecord) {
	t.Helper()
	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "tracked.txt", "base\none\ntwo\nthree\nwrong\n")
	writeSnapshotFile(t, repo, "deleted.txt", "accidentally frozen generated noise\n")
	state, store, record := correctionRequiredCompactAuthority(t, repo, lineage)
	return repo, state, store, record
}

func readScopeState(t *testing.T, store CompactStore) []byte {
	t.Helper()
	data, err := os.ReadFile(store.StatePath())
	if err != nil {
		t.Fatalf("read %s: %v", store.StatePath(), err)
	}
	return data
}

// scopeRecoveryRequest builds a scope-changed request with its exact
// authorization.
func scopeRecoveryRequest(predecessor CompactState, record CompactRecord, successor CompactState, reason string, at time.Time) CompactRecoveryRequest {
	request := CompactRecoveryRequest{
		PredecessorLineageID:        predecessor.LineageID,
		ExpectedPredecessorRevision: record.Revision,
		Successor:                   successor,
		Disposition:                 RecoveryScopeChanged,
		Reason:                      reason,
		Actor:                       "maintainer",
		RecoveredAt:                 at,
	}
	request.MaintainerAuthorization = recoveryAuthorizationFixture(request)
	return request
}

func requireRecoverError(t *testing.T, repo string, request CompactRecoveryRequest, want string) {
	t.Helper()
	_, err := RecoverCompactAuthority(t.Context(), repo, request)
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("recover error = %v, want %q", err, want)
	}
}

// requireFreshSuccessor checks the common shape of a recovered successor and
// that an exact replay returns the same record.
func requireFreshSuccessor(t *testing.T, repo string, request CompactRecoveryRequest, predecessor CompactState) CompactRecord {
	t.Helper()
	recovered, err := RecoverCompactAuthority(t.Context(), repo, request)
	if err != nil {
		t.Fatalf("recover: %v", err)
	}
	if recovered.State.Recovery == nil || recovered.State.Recovery.MaintainerAuthorization != request.MaintainerAuthorization {
		t.Fatalf("recovery provenance = %#v", recovered.State.Recovery)
	}
	if recovered.State.Generation != predecessor.Generation+1 {
		t.Fatalf("generation = %d, want %d", recovered.State.Generation, predecessor.Generation+1)
	}
	if !compactPristineReviewing(recovered.State) {
		t.Fatalf("successor is not pristine reviewing: %q", recovered.State.State)
	}
	replayed, err := RecoverCompactAuthority(t.Context(), repo, request)
	if err != nil {
		t.Fatalf("replay recover: %v", err)
	}
	if replayed.Revision != recovered.Revision || !compactStateEqual(replayed.State, recovered.State) {
		t.Fatal("replay produced a different successor")
	}
	return recovered
}

func TestRecoveryScopeCreatesFreshAuditableSuccessor(t *testing.T) {
	repo, predecessor, store, record := correctionScopeRecoveryFixture(t, "correction-scope-predecessor")
	stateBefore := readScopeState(t, store)

	writeSnapshotFile(t, repo, "process_helper.go", "package processhelper\n")
	successor := newCompactTestStateWithIntended(t, repo, "correction-scope-successor", []string{"process_helper.go"})
	successor.Generation = predecessor.Generation + 1
	request := scopeRecoveryRequest(predecessor, record, successor, "correction requires a process helper",
		time.Date(2026, 7, 16, 15, 0, 0, 0, time.UTC))

	recovered := requireFreshSuccessor(t, repo, request, predecessor)
	if recovered.State.RiskLevel != successor.RiskLevel ||
		recovered.State.OriginalChangedLines != successor.OriginalChangedLines ||
		recovered.State.CorrectionBudget != successor.CorrectionBudget {
		t.Fatalf("successor sizing changed: %q/%d/%d", recovered.State.RiskLevel, recovered.State.OriginalChangedLines, recovered.State.CorrectionBudget)
	}
	if !equalStrings(recovered.State.GenesisPaths, successor.GenesisPaths) {
		t.Fatalf("genesis = %v, want %v", recovered.State.GenesisPaths, successor.GenesisPaths)
	}
	if len(recovered.State.CorrectionAttempts) != 0 || recovered.State.CumulativeCorrectionLines != 0 {
		t.Fatal("successor inherited correction spending")
	}

	fork := newCompactTestStateWithIntended(t, repo, "correction-scope-fork", []string{"process_helper.go"})
	fork.Generation = predecessor.Generation + 1
	forked := request
	forked.Successor = fork
	requireRecoverError(t, repo, forked, "already has successor")

	if !bytes.Equal(readScopeState(t, store), stateBefore) {
		t.Fatal("recovery changed the predecessor bytes")
	}
}

func TestRecoveryScopeRejectsInvalidRequests(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*CompactRecoveryRequest, CompactState)
		want   string
	}{
		{"missing authorization", func(r *CompactRecoveryRequest, _ CompactState) { r.MaintainerAuthorization = "" }, "maintainer authorization"},
		{"free-form authorization", func(r *CompactRecoveryRequest, _ CompactState) { r.MaintainerAuthorization = "authorized" }, "authorization binding"},
		{"wrong target authorization", func(r *CompactRecoveryRequest, _ CompactState) {
			r.MaintainerAuthorization = strings.Replace(r.MaintainerAuthorization, r.Successor.InitialSnapshot.Identity, hash("wrong"), 1)
		}, "authorization binding"},
		{"wrong revision", func(r *CompactRecoveryRequest, _ CompactState) { r.ExpectedPredecessorRevision = hash("wrong") }, "expected predecessor revision"},
		{"same lineage", func(r *CompactRecoveryRequest, predecessor CompactState) {
			r.Successor.LineageID = predecessor.LineageID
		}, "distinct successor"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo, predecessor, _, record := correctionScopeRecoveryFixture(t, "correction-invalid-predecessor")
			writeSnapshotFile(t, repo, "new_helper.go", "package newhelper\n")
			successor := newCompactTestStateWithIntended(t, repo, "correction-invalid-successor", []string{"new_helper.go"})
			successor.Generation = predecessor.Generation + 1
			request := scopeRecoveryRequest(predecessor, record, successor, "scope expanded", time.Time{})
			tc.mutate(&request, predecessor)
			requireRecoverError(t, repo, request, tc.want)
		})
	}

	t.Run("no outside-genesis path", func(t *testing.T) {
		repo, predecessor, _, record := correctionScopeRecoveryFixture(t, "correction-byte-predecessor")
		writeSnapshotFile(t, repo, "tracked.txt", "byte-only correction\n")
		successor := newCompactTestState(t, repo, "correction-byte-successor")
		successor.Generation = predecessor.Generation + 1
		request := scopeRecoveryRequest(predecessor, record, successor, "only bytes changed", time.Time{})
		requireRecoverError(t, repo, request, "path expansion")
	})
}

// The edge-validation test below relies on this one: a historical free-form
// authorization stays loadable.
func TestRecoveryScopeGraphLoadsHistoricalFreeFormAuthorizationWithoutRewrite(t *testing.T) {
	repo, predecessor, _, record := correctionScopeRecoveryFixture(t, "correction-graph-predecessor")
	writeSnapshotFile(t, repo, "historical-helper.go", "package helper\n")
	successor := newCompactTestStateWithIntended(t, repo, "correction-graph-successor", []string{"historical-helper.go"})
	successor.Generation = predecessor.Generation + 1
	successor.Recovery = &CompactRecoveryProvenance{
		PredecessorLineageID:    predecessor.LineageID,
		PredecessorRevision:     record.Revision,
		Disposition:             RecoveryScopeChanged,
		Reason:                  "historical reset",
		Actor:                   "maintainer",
		MaintainerAuthorization: "approved issue #1257",
		RecoveredAt:             time.Now().UTC(),
	}
	_, payload, err := makeCompactRecord(successor)
	if err != nil {
		t.Fatalf("make record: %v", err)
	}
	successorStore, err := CompactAuthoritativeStore(t.Context(), repo, successor.LineageID)
	if err != nil {
		t.Fatalf("open successor store: %v", err)
	}
	if err := os.MkdirAll(successorStore.Dir, 0o755); err != nil {
		t.Fatalf("create successor dir: %v", err)
	}
	if err := os.WriteFile(successorStore.StatePath(), payload, 0o644); err != nil {
		t.Fatalf("write successor: %v", err)
	}

	leaves, err := CompactAuthorityLeaves(t.Context(), repo)
	if err != nil {
		t.Fatalf("authority leaves: %v", err)
	}
	if len(leaves) != 1 {
		t.Fatalf("leaves = %d, want 1", len(leaves))
	}
	if !bytes.Equal(readScopeState(t, successorStore), payload) {
		t.Fatal("loading the graph rewrote the historical successor")
	}
}

func TestRecoveryScopeAcceptsPureGenesisContraction(t *testing.T) {
	repo, predecessor, store, record := correctionContractionRecoveryFixture(t, "contraction-predecessor")
	stateBefore := readScopeState(t, store)
	writeSnapshotFile(t, repo, "deleted.txt", "delete me\n")

	successor := newCompactTestState(t, repo, "contraction-successor")
	if !slices.Equal(successor.InitialSnapshot.Paths, []string{"tracked.txt"}) || len(predecessor.GenesisPaths) != 2 {
		t.Fatalf("fixture paths %v, predecessor genesis %v", successor.InitialSnapshot.Paths, predecessor.GenesisPaths)
	}
	successor.Generation = predecessor.Generation + 1
	request := scopeRecoveryRequest(predecessor, record, successor, "remove accidentally frozen generated paths",
		time.Date(2026, 7, 18, 12, 0, 0, 0, time.UTC))

	recovered := requireFreshSuccessor(t, repo, request, predecessor)
	if !slices.Equal(recovered.State.GenesisPaths, []string{"tracked.txt"}) {
		t.Fatalf("genesis = %v, want [tracked.txt]", recovered.State.GenesisPaths)
	}
	if !bytes.Equal(readScopeState(t, store), stateBefore) {
		t.Fatal("recovery changed the predecessor bytes")
	}
}

func TestRecoveryScopeStatusAdvertisesRecoverForPureContraction(t *testing.T) {
	repo, predecessor, _, _ := correctionContractionRecoveryFixture(t, "contraction-start-predecessor")
	writeSnapshotFile(t, repo, "deleted.txt", "delete me\n")
	status, err := AssessTargetStatus(t.Context(), repo, TargetStatusRequest{
		Target:    Target{Kind: TargetCurrentChanges, IntendedUntracked: []string{}},
		LineageID: predecessor.LineageID,
	})
	if err != nil {
		t.Fatalf("assess status: %v", err)
	}
	if status.Action != TargetStatusActionRecover {
		t.Fatalf("action = %q, want recover", status.Action)
	}
	if status.Replayability != ReplayabilityManualActionRequired {
		t.Fatalf("replayability = %q", status.Replayability)
	}
}

func TestRecoveryScopeContractionGuards(t *testing.T) {
	setup := func(t *testing.T, prefix string) (string, CompactState, CompactRecord, CompactState) {
		t.Helper()
		repo, predecessor, _, record := correctionContractionRecoveryFixture(t, prefix+"-predecessor")
		writeSnapshotFile(t, repo, "deleted.txt", "delete me\n")
		successor := newCompactTestState(t, repo, prefix+"-successor")
		successor.Generation = predecessor.Generation + 1
		return repo, predecessor, record, successor
	}

	t.Run("missing authorization", func(t *testing.T) {
		repo, predecessor, record, successor := setup(t, "contraction-noauth")
		request := scopeRecoveryRequest(predecessor, record, successor, "contract scope", time.Time{})
		request.MaintainerAuthorization = ""
		requireRecoverError(t, repo, request, "maintainer authorization")
	})
	t.Run("mismatched authorization", func(t *testing.T) {
		repo, predecessor, record, successor := setup(t, "contraction-badauth")
		request := scopeRecoveryRequest(predecessor, record, successor, "contract scope", time.Time{})
		request.MaintainerAuthorization = strings.Replace(request.MaintainerAuthorization, successor.InitialSnapshot.Identity, hash("wrong"), 1)
		requireRecoverError(t, repo, request, "authorization binding")
	})
	t.Run("empty live diff", func(t *testing.T) {
		repo, predecessor, _, record := correctionContractionRecoveryFixture(t, "contraction-empty-predecessor")
		writeSnapshotFile(t, repo, "deleted.txt", "delete me\n")
		writeSnapshotFile(t, repo, "tracked.txt", "base\n")
		snapshot, err := SnapshotBuilder{Repo: repo}.Build(t.Context(), Target{Kind: TargetCurrentChanges, IntendedUntracked: []string{}})
		if err != nil {
			t.Fatalf("build snapshot: %v", err)
		}
		if len(snapshot.Paths) != 0 {
			t.Fatalf("live diff paths = %v, want none", snapshot.Paths)
		}
		zero := 0
		successor, err := NewCompactState(Start{
			LineageID:            "contraction-empty-successor",
			Mode:                 ModeOrdinaryBounded,
			Generation:           predecessor.Generation + 1,
			Snapshot:             snapshot,
			PolicyHash:           hash("1"),
			RiskLevel:            RiskLow,
			SelectedLenses:       []string{},
			OriginalChangedLines: &zero,
		})
		if err != nil {
			// Refusing to build an empty successor already fails closed.
			return
		}
		request := scopeRecoveryRequest(predecessor, record, successor, "empty diff", time.Time{})
		requireRecoverError(t, repo, request, "path expansion")
	})
}

func TestRecoveryScopeContractsGenesisPaths(t *testing.T) {
	predecessor := CompactState{GenesisPaths: []string{"a.go", "b.go", "c.go"}}
	cases := []struct {
		name string
		live []string
		want bool
	}{
		{"strict subset", []string{"a.go", "c.go"}, true},
		{"single retained path", []string{"b.go"}, true},
		{"equal set", []string{"a.go", "b.go", "c.go"}, false},
		{"empty live diff", []string{}, false},
		{"disjoint paths", []string{"x.go", "y.go"}, false},
		{"superset", []string{"a.go", "b.go", "c.go", "d.go"}, false},
		{"overlap with outside path", []string{"a.go", "x.go"}, false},
		{"non-canonical live paths", []string{"c.go", "a.go"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := compactRecoveryContractsGenesisPaths(predecessor, Snapshot{Paths: tc.live}); got != tc.want {
				t.Fatalf("contracts(%v) = %v, want %v", tc.live, got, tc.want)
			}
		})
	}
	nonCanonical := CompactState{GenesisPaths: []string{"b.go", "a.go"}}
	if compactRecoveryContractsGenesisPaths(nonCanonical, Snapshot{Paths: []string{"a.go"}}) {
		t.Fatal("non-canonical genesis counted as a contraction")
	}
}

func TestRecoveryScopeAddsGenesisPath(t *testing.T) {
	// Expansion means the live scope overlaps genesis and reaches past it. A
	// live scope disjoint from genesis is unrelated work, for example another
	// worktree of the same repository.
	predecessor := CompactState{GenesisPaths: []string{"a.go", "b.go", "c.go"}}
	cases := []struct {
		name string
		live []string
		want bool
	}{
		{"superset", []string{"a.go", "b.go", "c.go", "d.go"}, true},
		{"overlap reaching outside genesis", []string{"a.go", "x.go"}, true},
		{"disjoint paths", []string{"x.go", "y.go"}, false},
		{"equal set", []string{"a.go", "b.go", "c.go"}, false},
		{"strict subset", []string{"a.go", "c.go"}, false},
		{"empty live diff", []string{}, false},
		{"non-canonical live paths", []string{"x.go", "a.go"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := compactRecoveryAddsGenesisPath(predecessor, Snapshot{Paths: tc.live}); got != tc.want {
				t.Fatalf("adds(%v) = %v, want %v", tc.live, got, tc.want)
			}
		})
	}
	nonCanonical := CompactState{GenesisPaths: []string{"b.go", "a.go"}}
	if compactRecoveryAddsGenesisPath(nonCanonical, Snapshot{Paths: []string{"a.go", "x.go"}}) {
		t.Fatal("non-canonical genesis counted as an expansion")
	}
	if compactRecoveryAddsGenesisPath(CompactState{}, Snapshot{Paths: []string{"x.go"}}) {
		t.Fatal("empty genesis counted as an expansion")
	}
}

func TestRecoveryScopeCorrectionLineageDoesNotCaptureDisjointCandidate(t *testing.T) {
	repo, predecessor, store, _ := correctionScopeRecoveryFixture(t, "review-correction-disjoint")
	ctx := t.Context()
	writeSnapshotFile(t, repo, "tracked.txt", "base\n")
	writeSnapshotFile(t, repo, "unrelated.go", "package unrelated\n")
	target := Target{Kind: TargetCurrentChanges, IntendedUntracked: []string{"unrelated.go"}}
	requested := newCompactFixtureStateForTarget(t, repo, "review-correction-disjoint-new", target)
	if !slices.Equal(requested.InitialSnapshot.Paths, []string{"unrelated.go"}) {
		t.Fatalf("requested paths = %v", requested.InitialSnapshot.Paths)
	}
	if requested.InitialSnapshot.BaseTree != predecessor.InitialSnapshot.BaseTree {
		t.Fatal("fixture base trees differ")
	}

	started, err := createAtomicCompactAuthority(t, ctx, repo, requested)
	if err != nil {
		t.Fatalf("atomic start: %v", err)
	}
	if started.Replayed {
		t.Fatal("disjoint start replayed an existing authority")
	}
	if started.Record.State.LineageID != requested.LineageID {
		t.Fatalf("started lineage = %q, want %q", started.Record.State.LineageID, requested.LineageID)
	}
	if started.Record.State.InitialSnapshot.Identity != requested.InitialSnapshot.Identity {
		t.Fatal("started identity differs from the request")
	}
	reloaded, err := store.Load()
	if err != nil {
		t.Fatalf("reload predecessor: %v", err)
	}
	if reloaded.State.State != StateCorrectionRequired || reloaded.State.Generation != predecessor.Generation {
		t.Fatalf("predecessor became %q generation %d", reloaded.State.State, reloaded.State.Generation)
	}
}

func TestRecoveryScopeSuppliedAuthorizationBinds(t *testing.T) {
	const (
		lineage   = "pred"
		revision  = "sha256:rev"
		identity  = "sha256:target"
		successor = "succ"
		actor     = "maintainer"
		reason    = "scope expanded"
	)
	cases := []struct {
		name          string
		authorization string
		want          bool
	}{
		{"exact plain binding", compactRecoveryAuthorizationBinding(lineage, revision, identity, actor, reason), true},
		{"exact successor-bound binding", compactApprovedStagedScopeRecoveryAuthorizationBinding(lineage, revision, identity, successor, actor, reason), true},
		{"release scope sentinel", ReleaseScopeRecoveryAuthorization, true},
		{"wrong target identity", compactRecoveryAuthorizationBinding(lineage, revision, "sha256:other", actor, reason), false},
		{"wrong actor", compactRecoveryAuthorizationBinding(lineage, revision, identity, "someone else", reason), false},
		{"free-form prose", "approved out of band", false},
		{"empty", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := compactRecoverySuppliedAuthorizationBinds(tc.authorization, lineage, revision, identity, successor, actor, reason)
			if got != tc.want {
				t.Fatalf("binds = %v, want %v", got, tc.want)
			}
		})
	}
}

// A schema-prefixed authorization that binds other content is refused, while
// historical free-form text (see the graph-loading test above) is tolerated.
func TestRecoveryScopeEdgeValidationRefusesForgedSchemaAuthorization(t *testing.T) {
	repo, predecessor, _, record := correctionScopeRecoveryFixture(t, "correction-replay")
	writeSnapshotFile(t, repo, "expanded.txt", "a newly scoped path\n")
	successor := newCompactTestStateWithIntended(t, repo, "correction-replay-successor", []string{"expanded.txt"})
	successor.Generation = predecessor.Generation + 1
	const actor, reason = "maintainer", "scope expanded"
	successor.Recovery = &CompactRecoveryProvenance{
		PredecessorLineageID: predecessor.LineageID,
		PredecessorRevision:  record.Revision,
		Disposition:          RecoveryScopeChanged,
		Reason:               reason,
		Actor:                actor,
		RecoveredAt:          time.Date(2026, 7, 24, 9, 0, 0, 0, time.UTC),
		MaintainerAuthorization: compactRecoveryAuthorizationBinding(predecessor.LineageID, record.Revision,
			"sha256:"+strings.Repeat("0", 64), actor, reason),
	}
	err := validateCompactRecoveryEdge(record, successor)
	if err == nil || !strings.Contains(err.Error(), "authorization binding") {
		t.Fatalf("edge error = %v, want authorization binding", err)
	}
	successor.Recovery.MaintainerAuthorization = "approved issue #1257"
	if err := validateCompactRecoveryEdge(record, successor); err != nil {
		t.Fatalf("free-form historical authorization refused: %v", err)
	}
}
