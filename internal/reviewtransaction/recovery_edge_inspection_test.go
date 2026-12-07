package reviewtransaction

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// InspectCompactRecoveryEdges is a deterministic, read-only and cancellable
// report of every recovery edge and every entry that fails to load. All of
// its record reads go through loadCompactRecoveryRecords.

var inspectionRecoveredAt = time.Date(2026, 7, 21, 12, 0, 0, 0, time.UTC)

// inspectionRecoveryPair writes an escalated predecessor and a successor that
// recovers it. Unless unchanged, the successor sees a new tracked.txt. An
// empty authorization means the exact binding for the edge.
func inspectionRecoveryPair(t *testing.T, repo, prefix string, unchanged bool, authorization string) (CompactRecord, CompactStore, CompactRecord, CompactStore) {
	t.Helper()
	state := correctedCompactTestState(t, repo, prefix+"-predecessor")
	state.State = StateEscalated
	predecessorStore, err := CompactAuthoritativeStore(t.Context(), repo, state.LineageID)
	if err != nil {
		t.Fatalf("open predecessor store: %v", err)
	}
	predecessor := writeCompactFixtureRecord(t, predecessorStore, state)
	if !unchanged {
		writeSnapshotFile(t, repo, "tracked.txt", prefix+" successor\n")
	}
	successor, successorStore := inspectionRecoverySuccessor(t, repo, predecessor, prefix+"-successor", authorization)
	return predecessor, predecessorStore, successor, successorStore
}

// inspectionRecoverySuccessor writes lineage as an escalated-disposition
// recovery of predecessor.
func inspectionRecoverySuccessor(t *testing.T, repo string, predecessor CompactRecord, lineage, authorization string) (CompactRecord, CompactStore) {
	t.Helper()
	state := newCompactTestState(t, repo, lineage)
	state.Generation = predecessor.State.Generation + 1
	const actor, reason = "maintainer@example.com", "retry"
	if authorization == "" {
		authorization = compactRecoveryAuthorizationBinding(predecessor.State.LineageID, predecessor.Revision,
			state.InitialSnapshot.Identity, actor, reason)
	}
	state.Recovery = &CompactRecoveryProvenance{
		PredecessorLineageID:    predecessor.State.LineageID,
		PredecessorRevision:     predecessor.Revision,
		Disposition:             RecoveryEscalated,
		Reason:                  reason,
		Actor:                   actor,
		RecoveredAt:             inspectionRecoveredAt,
		MaintainerAuthorization: authorization,
	}
	store, err := CompactAuthoritativeStore(t.Context(), repo, lineage)
	if err != nil {
		t.Fatalf("open successor store: %v", err)
	}
	return writeCompactFixtureRecord(t, store, state), store
}

// inspectionRecoveryCycle writes two lineages that name each other as
// predecessor.
func inspectionRecoveryCycle(t *testing.T, repo string) {
	t.Helper()
	for _, pair := range [][3]string{{"cycle-a", "cycle-b", hash("a")}, {"cycle-b", "cycle-a", hash("b")}} {
		state := newCompactTestState(t, repo, pair[0])
		state.Recovery = &CompactRecoveryProvenance{
			PredecessorLineageID: pair[1],
			PredecessorRevision:  pair[2],
			Disposition:          RecoveryInvalidated,
			Reason:               "cycle fixture",
			Actor:                "maintainer@example.com",
			RecoveredAt:          inspectionRecoveredAt,
		}
		store, err := CompactAuthoritativeStore(t.Context(), repo, pair[0])
		if err != nil {
			t.Fatalf("open %s store: %v", pair[0], err)
		}
		writeCompactFixtureRecord(t, store, state)
	}
}

func inspectionReadState(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func inspectionEdge(t *testing.T, report CompactRecoveryInspectionReport, successor string) CompactRecoveryEdgeInspection {
	t.Helper()
	for _, edge := range report.Edges {
		if edge.SuccessorLineageID == successor {
			return edge
		}
	}
	t.Fatalf("edge %q was omitted", successor)
	return CompactRecoveryEdgeInspection{}
}

func inspectionNoError(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// cancelAfterContext reports cancellation once Err has been asked remaining
// times.
type cancelAfterContext struct {
	context.Context
	remaining int
}

func (ctx *cancelAfterContext) Err() error {
	if ctx.remaining == 0 {
		return context.Canceled
	}
	ctx.remaining--
	return nil
}

func TestRecoveryEdgeInspection(t *testing.T) {
	t.Run("empty authority", func(t *testing.T) {
		report, err := InspectCompactRecoveryEdges(t.Context(), initSnapshotRepo(t))
		inspectionNoError(t, err)
		if !report.Complete || !report.Valid {
			t.Fatalf("empty report complete=%v valid=%v", report.Complete, report.Valid)
		}
		if report.Edges == nil || report.EntryDiagnostics == nil {
			t.Fatal("empty report has nil lists")
		}
		if report.Totals != (CompactRecoveryInspectionTotals{}) {
			t.Fatalf("totals = %+v, want zero", report.Totals)
		}
	})

	t.Run("all decodable edges and entry failures", func(t *testing.T) {
		repo := initSnapshotRepo(t)
		ctx := t.Context()
		_, _, _, validStore := inspectionRecoveryPair(t, repo, "a-valid", false, "")
		inspectionRecoveryPair(t, repo, "b-unchanged", true, "")
		inspectionRecoveryPair(t, repo, "c-malformed", false, "legacy approval")
		_, danglingStore, _, _ := inspectionRecoveryPair(t, repo, "d-dangling", false, "")
		if err := os.RemoveAll(danglingStore.Dir); err != nil {
			t.Fatalf("remove dangling predecessor: %v", err)
		}
		forkRoot, _, _, _ := inspectionRecoveryPair(t, repo, "e-fork", false, "")
		writeSnapshotFile(t, repo, "tracked.txt", "fork sibling\n")
		inspectionRecoverySuccessor(t, repo, forkRoot, "e-fork-sibling", "")
		inspectionRecoveryCycle(t, repo)

		base, _, err := reviewAuthorityRoot(ctx, repo)
		inspectionNoError(t, err)
		brokenDir := filepath.Join(base, "v2", "broken-entry")
		if err := os.MkdirAll(brokenDir, 0o755); err != nil {
			t.Fatalf("create broken entry: %v", err)
		}
		const secretPath = "/private/secret/logical/path"
		broken := newCompactTestState(t, repo, "broken-entry")
		broken.GenesisPaths = []string{secretPath}
		_, payload, err := makeCompactRecord(broken)
		inspectionNoError(t, err)
		brokenPath := filepath.Join(brokenDir, compactStateFileName)
		if err := os.WriteFile(brokenPath, payload, 0o644); err != nil {
			t.Fatalf("write broken entry: %v", err)
		}
		before := inspectionReadState(t, validStore.StatePath()) + inspectionReadState(t, brokenPath)

		first, err := InspectCompactRecoveryEdges(ctx, repo)
		inspectionNoError(t, err)
		second, err := InspectCompactRecoveryEdges(ctx, repo)
		inspectionNoError(t, err)
		if !reflect.DeepEqual(first, second) {
			t.Fatal("two inspections differ")
		}
		firstJSON, err := json.Marshal(first)
		inspectionNoError(t, err)
		secondJSON, err := json.Marshal(second)
		inspectionNoError(t, err)
		if !bytes.Equal(firstJSON, secondJSON) {
			t.Fatal("two inspections encode differently")
		}
		if after := inspectionReadState(t, validStore.StatePath()) + inspectionReadState(t, brokenPath); after != before {
			t.Fatal("inspection changed stored bytes")
		}

		wantTotals := CompactRecoveryInspectionTotals{
			CompactEntries: 13, LoadedEntries: 12, Edges: 8, ValidEdges: 1, InvalidEdges: 7, EntryDiagnostics: 1,
		}
		if first.Totals != wantTotals {
			t.Fatalf("totals = %+v, want %+v", first.Totals, wantTotals)
		}
		if first.Complete || first.Valid {
			t.Fatalf("report complete=%v valid=%v, want both false", first.Complete, first.Valid)
		}
		if len(first.EntryDiagnostics) != 1 {
			t.Fatalf("diagnostics = %#v", first.EntryDiagnostics)
		}
		if diagnostic := first.EntryDiagnostics[0]; diagnostic.LineageID != "broken-entry" || diagnostic.Problem != compactInspectionEntryMalformed {
			t.Fatalf("diagnostic = %#v", diagnostic)
		}
		for _, leaked := range []string{"legacy approval", secretPath} {
			if strings.Contains(string(firstJSON), leaked) {
				t.Fatalf("report leaks %q", leaked)
			}
		}

		cases := []struct {
			successor string
			valid     bool
			anomaly   string
			problems  []string
		}{
			{"a-valid-successor", true, "", nil},
			{"b-unchanged-successor", false, compactRecoveryEdgeUnchangedTarget, nil},
			{"c-malformed-successor", false, compactRecoveryEdgeMalformedAuthorization, nil},
			{"d-dangling-successor", false, "", []string{"missing predecessor"}},
			{"e-fork-successor", false, "", []string{"recovery fork"}},
			{"e-fork-sibling", false, "", []string{"recovery fork"}},
			{"cycle-a", false, "", []string{"recovery cycle", "recovery predecessor revision mismatch"}},
			{"cycle-b", false, "", []string{"recovery cycle", "recovery predecessor revision mismatch"}},
		}
		for _, tc := range cases {
			edge := inspectionEdge(t, first, tc.successor)
			if edge.Valid != tc.valid {
				t.Fatalf("%s valid = %v, want %v (%#v)", tc.successor, edge.Valid, tc.valid, edge)
			}
			if tc.anomaly != "" && !slices.Contains(edge.AnomalyClasses, tc.anomaly) {
				t.Fatalf("%s anomalies = %v, want %q", tc.successor, edge.AnomalyClasses, tc.anomaly)
			}
			for _, problem := range tc.problems {
				if !slices.ContainsFunc(edge.Problems, func(got string) bool { return strings.Contains(got, problem) }) {
					t.Fatalf("%s problems = %v, want %q", tc.successor, edge.Problems, problem)
				}
			}
		}
	})
}

func TestRecoveryEdgeLoaderIsTheSingleSeam(t *testing.T) {
	repo := initSnapshotRepo(t)
	ctx := t.Context()
	forgedRecoveryPair(t, repo, "seam", "seam target\n")

	original := loadCompactRecoveryRecords
	t.Cleanup(func() { loadCompactRecoveryRecords = original })
	var reports []CompactRecoveryInspectionReport
	var sizes []int
	loadCompactRecoveryRecords = func(ctx context.Context, repo string) (CompactRecoveryInspectionReport, map[string]CompactRecord, error) {
		report, records, err := original(ctx, repo)
		reports = append(reports, report)
		sizes = append(sizes, len(records))
		return report, records, err
	}

	_, err := InspectCompactRecoveryEdges(ctx, repo)
	inspectionNoError(t, err)
	_, err = deriveAuthorityDispositionPlanAtRepo(ctx, repo, "maintainer@example.com", "quarantine forged recovery authorization")
	inspectionNoError(t, err)

	if len(reports) != 2 {
		t.Fatalf("seam calls = %d, want 2", len(reports))
	}
	first, err := json.Marshal(reports[0])
	inspectionNoError(t, err)
	second, err := json.Marshal(reports[1])
	inspectionNoError(t, err)
	if !bytes.Equal(first, second) {
		t.Fatal("the two callers saw different reports")
	}
	if sizes[0] != sizes[1] {
		t.Fatalf("record counts = %v", sizes)
	}
}

func TestRecoveryEdgeMaintenanceHoldLoaderAgreesWithSeam(t *testing.T) {
	repo := initSnapshotRepo(t)
	ctx := t.Context()
	forgedRecoveryPair(t, repo, "agreement", "agreement target\n")
	inspectionRecoveryPair(t, repo, "agreement-pristine", false, "")
	root, err := SnapshotBuilder{Repo: repo}.ResolveRepositoryRoot(ctx)
	inspectionNoError(t, err)

	ordinary, ordinaryRecords, err := loadCompactRecoveryRecords(ctx, root)
	inspectionNoError(t, err)
	held, heldRecords, err := loadCompactRecoveryRecordsUnderMaintenanceHold(ctx, root)
	inspectionNoError(t, err)

	ordinaryJSON, err := json.Marshal(ordinary)
	inspectionNoError(t, err)
	heldJSON, err := json.Marshal(held)
	inspectionNoError(t, err)
	if !bytes.Equal(ordinaryJSON, heldJSON) {
		t.Fatal("loaders report differently")
	}
	if len(ordinary.Edges) == 0 {
		t.Fatal("fixture produced no edge; the comparison proves nothing")
	}
	if len(ordinaryRecords) != len(heldRecords) {
		t.Fatalf("record counts = %d and %d", len(ordinaryRecords), len(heldRecords))
	}
	for lineage, record := range ordinaryRecords {
		other, ok := heldRecords[lineage]
		if !ok {
			t.Fatalf("held loader lacks %q", lineage)
		}
		want, err := json.Marshal(record)
		inspectionNoError(t, err)
		got, err := json.Marshal(other)
		inspectionNoError(t, err)
		if !bytes.Equal(want, got) {
			t.Fatalf("record %q differs between loaders", lineage)
		}
	}
}

func TestRecoveryEdgeInspectionHonorsCancellation(t *testing.T) {
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := InspectCompactRecoveryEdges(cancelled, initSnapshotRepo(t)); !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}

	cases := []struct {
		name  string
		after int
		edges []CompactRecoveryEdgeInspection
		mark  func(context.Context, []CompactRecoveryEdgeInspection) error
	}{
		{
			name:  "fork sibling marking",
			after: 3,
			edges: []CompactRecoveryEdgeInspection{
				{PredecessorLineageID: "root", SuccessorLineageID: "a", Valid: true},
				{PredecessorLineageID: "root", SuccessorLineageID: "b", Valid: true},
			},
			mark: markCompactRecoveryForks,
		},
		{
			name:  "cycle participant marking",
			after: 6,
			edges: []CompactRecoveryEdgeInspection{
				{PredecessorLineageID: "b", SuccessorLineageID: "a", Valid: true},
				{PredecessorLineageID: "a", SuccessorLineageID: "b", Valid: true},
			},
			mark: markCompactRecoveryCycles,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			edges := slices.Clone(tc.edges)
			err := tc.mark(&cancelAfterContext{Context: t.Context(), remaining: tc.after}, edges)
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("error = %v, want context.Canceled", err)
			}
			for _, edge := range edges {
				if !edge.Valid || len(edge.Problems) != 0 {
					t.Fatalf("cancelled marking changed edge %#v", edge)
				}
			}
		})
	}

	err := sortCompactInspection(&cancelAfterContext{Context: t.Context(), remaining: 1}, []string{"c", "b", "a"}, cmp.Compare[string])
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("sort error = %v, want context.Canceled", err)
	}
}
