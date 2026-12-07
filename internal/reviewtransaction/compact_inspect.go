package reviewtransaction

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
)

// CompactRecoveryInspectionReport is the read-only view of every compact
// entry and every recovery edge between them.
type CompactRecoveryInspectionReport struct {
	Complete         bool                             `json:"complete"`
	Valid            bool                             `json:"valid"`
	Totals           CompactRecoveryInspectionTotals  `json:"totals"`
	Edges            []CompactRecoveryEdgeInspection  `json:"edges"`
	EntryDiagnostics []CompactRecoveryEntryDiagnostic `json:"entry_diagnostics"`
	historical       map[string]historicalCompactForensicRecord
}

// CompactRecoveryInspectionTotals counts what the inspection saw.
type CompactRecoveryInspectionTotals struct {
	CompactEntries   int `json:"compact_entries"`
	LoadedEntries    int `json:"loaded_entries"`
	Edges            int `json:"edges"`
	ValidEdges       int `json:"valid_edges"`
	InvalidEdges     int `json:"invalid_edges"`
	EntryDiagnostics int `json:"entry_diagnostics"`
}

// CompactRecoveryEdgeInspection describes one recovery edge. It holds only
// facts recorded in the two records, never live-store observations.
type CompactRecoveryEdgeInspection struct {
	PredecessorLineageID        string   `json:"predecessor_lineage_id"`
	RecordedPredecessorRevision string   `json:"recorded_predecessor_revision"`
	ObservedPredecessorRevision string   `json:"observed_predecessor_revision"`
	SuccessorLineageID          string   `json:"successor_lineage_id"`
	SuccessorRevision           string   `json:"successor_revision"`
	Valid                       bool     `json:"valid"`
	AnomalyClasses              []string `json:"anomaly_classes"`
	Problems                    []string `json:"problems"`
	NonReconcilableReason       string   `json:"non_reconcilable_reason,omitempty"`
}

// CompactRecoveryEntryDiagnostic names one compact entry that could not be
// loaded, or one unexpected item of the authority root.
type CompactRecoveryEntryDiagnostic struct {
	LineageID string `json:"lineage_id"`
	Problem   string `json:"problem"`
}

// CompactRecoverySanctionedExit is the one operator action that can clear an
// invalid edge, or the reason none applies.
type CompactRecoverySanctionedExit struct {
	SuccessorLineageID string `json:"successor_lineage_id"`
	Operation          string `json:"operation,omitempty"`
	Blocked            string `json:"blocked,omitempty"`
}

// The operations a sanctioned exit can name.
const (
	CompactRecoveryEdgeExitAbandon = "review abandon"
	CompactRecoveryEdgeExitRepair  = "review repair"
)

const (
	compactInspectionEntryMissing    = "missing_compact_state"
	compactInspectionEntryUnreadable = "unreadable_compact_state"
	compactInspectionEntryMalformed  = "malformed_compact_state"
	compactInspectionEntryOutdated   = "outdated_compact_state"
	compactInspectionEntryUnexpected = "unexpected_authority_root_entry"
)

const (
	ttEdgeProblemMissingPredecessor = "missing predecessor"
	ttEdgeProblemFork               = "recovery fork"
	ttEdgeProblemCycle              = "recovery cycle"
)

// loadCompactRecoveryRecords is the single loader of compact records for
// inspection. It is a variable so tests can prove nothing else loads them.
var loadCompactRecoveryRecords = func(ctx context.Context, repo string) (CompactRecoveryInspectionReport, map[string]CompactRecord, error) {
	report := CompactRecoveryInspectionReport{
		Complete:         true,
		Valid:            true,
		Edges:            []CompactRecoveryEdgeInspection{},
		EntryDiagnostics: []CompactRecoveryEntryDiagnostic{},
		historical:       map[string]historicalCompactForensicRecord{},
	}
	base, repositoryRoot, err := reviewAuthorityRoot(ctx, repo)
	if err != nil {
		return report, nil, err
	}
	if err := ensureNoPreparedCompactBatchReconciliation(base); err != nil {
		return report, nil, err
	}
	root := filepath.Join(base, "v2")
	entries, err := os.ReadDir(root)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return report, map[string]CompactRecord{}, nil
		}
		return report, nil, fmt.Errorf("inspect compact authority v2 root: %w", err)
	}
	records := map[string]CompactRecord{}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return report, records, err
		}
		name := entry.Name()
		if !entry.IsDir() {
			if name != "LOCK" {
				report.EntryDiagnostics = append(report.EntryDiagnostics, CompactRecoveryEntryDiagnostic{LineageID: name, Problem: compactInspectionEntryUnexpected})
			}
			continue
		}
		report.Totals.CompactEntries++
		store := CompactStore{
			Dir:                 filepath.Join(root, name),
			lineageID:           name,
			repo:                repositoryRoot,
			lockPath:            filepath.Join(root, "LOCK"),
			maintenanceLockPath: compactMaintenanceLockPath(base),
		}
		record, err := store.Load()
		if err != nil {
			if payload, readErr := os.ReadFile(store.StatePath()); readErr == nil {
				if forensic, ok := forensicHistoricalCompactRecord(payload, name); ok {
					report.historical[name] = forensic
				}
			}
			report.EntryDiagnostics = append(report.EntryDiagnostics, CompactRecoveryEntryDiagnostic{LineageID: name, Problem: compactRecoveryEntryProblem(err)})
			continue
		}
		report.Totals.LoadedEntries++
		records[record.State.LineageID] = record
	}
	report, err = inspectCompactRecoveryRecordSet(ctx, records, report)
	return report, records, err
}

// InspectCompactRecoveryEdges classifies every recovery edge of the compact
// authority store, read-only.
func InspectCompactRecoveryEdges(ctx context.Context, repo string) (CompactRecoveryInspectionReport, error) {
	report, _, err := loadCompactRecoveryRecords(ctx, repo)
	return report, err
}

func compactRecoveryEntryProblem(err error) string {
	if errors.Is(err, os.ErrNotExist) {
		return compactInspectionEntryMissing
	}
	var pathErr *os.PathError
	if errors.As(err, &pathErr) {
		return compactInspectionEntryUnreadable
	}
	var semantic *CompactSemanticStateError
	if errors.As(err, &semantic) && semantic.OutdatedIdentity {
		return compactInspectionEntryOutdated
	}
	return compactInspectionEntryMalformed
}

// inspectCompactRecoveryRecordSet builds and classifies the recovery edges of
// records and finishes the report's totals.
func inspectCompactRecoveryRecordSet(ctx context.Context, records map[string]CompactRecord, report CompactRecoveryInspectionReport) (CompactRecoveryInspectionReport, error) {
	names := make([]string, 0, len(records))
	for name := range records {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return report, err
		}
		successor := records[name]
		provenance := successor.State.Recovery
		if provenance == nil {
			continue
		}
		edge := CompactRecoveryEdgeInspection{
			PredecessorLineageID:        provenance.PredecessorLineageID,
			RecordedPredecessorRevision: provenance.PredecessorRevision,
			SuccessorLineageID:          name,
			SuccessorRevision:           successor.Revision,
			Valid:                       true,
			AnomalyClasses:              []string{},
			Problems:                    []string{},
		}
		predecessor, ok := records[provenance.PredecessorLineageID]
		if !ok {
			edge.Valid = false
			edge.Problems = append(edge.Problems, ttEdgeProblemMissingPredecessor)
		} else {
			edge.ObservedPredecessorRevision = predecessor.Revision
			classification := classifyCompactRecoveryEdgeAnomalies(predecessor, successor)
			edge.Valid = classification.Valid
			edge.AnomalyClasses = append(edge.AnomalyClasses, classification.Anomalies...)
			if classification.ValidationError != nil {
				edge.Problems = append(edge.Problems, classification.ValidationError.Error())
			}
			if classification.NonReconcilableError != nil {
				edge.NonReconcilableReason = classification.NonReconcilableError.Error()
			}
		}
		report.Edges = append(report.Edges, edge)
	}
	if err := sortCompactInspection(ctx, report.Edges, func(a, b CompactRecoveryEdgeInspection) int {
		return cmp.Or(
			cmp.Compare(a.PredecessorLineageID, b.PredecessorLineageID),
			cmp.Compare(a.RecordedPredecessorRevision, b.RecordedPredecessorRevision),
			cmp.Compare(a.SuccessorLineageID, b.SuccessorLineageID),
			cmp.Compare(a.SuccessorRevision, b.SuccessorRevision),
		)
	}); err != nil {
		return report, err
	}
	if err := markCompactRecoveryForks(ctx, report.Edges); err != nil {
		return report, err
	}
	if err := markCompactRecoveryCycles(ctx, report.Edges); err != nil {
		return report, err
	}
	if err := sortCompactInspection(ctx, report.EntryDiagnostics, func(a, b CompactRecoveryEntryDiagnostic) int {
		return cmp.Or(cmp.Compare(a.LineageID, b.LineageID), cmp.Compare(a.Problem, b.Problem))
	}); err != nil {
		return report, err
	}
	report.Complete = len(report.EntryDiagnostics) == 0
	report.Valid = report.Complete
	report.Totals.Edges = len(report.Edges)
	report.Totals.EntryDiagnostics = len(report.EntryDiagnostics)
	report.Totals.ValidEdges = 0
	report.Totals.InvalidEdges = 0
	for index := range report.Edges {
		if err := ctx.Err(); err != nil {
			return report, err
		}
		edge := &report.Edges[index]
		if err := sortCompactInspection(ctx, edge.Problems, cmp.Compare[string]); err != nil {
			return report, err
		}
		if edge.Valid {
			report.Totals.ValidEdges++
		} else {
			report.Totals.InvalidEdges++
			report.Valid = false
		}
	}
	return report, nil
}

// markCompactRecoveryForks invalidates every edge whose predecessor has more
// than one successor.
func markCompactRecoveryForks(ctx context.Context, edges []CompactRecoveryEdgeInspection) error {
	counts := map[string]int{}
	for _, edge := range edges {
		if err := ctx.Err(); err != nil {
			return err
		}
		counts[edge.PredecessorLineageID]++
	}
	marked := []int{}
	for index := range edges {
		if err := ctx.Err(); err != nil {
			return err
		}
		if counts[edges[index].PredecessorLineageID] > 1 {
			marked = append(marked, index)
		}
	}
	return ttApplyEdgeProblem(ctx, edges, marked, ttEdgeProblemFork)
}

// ttApplyEdgeProblem invalidates the marked edges only when the pass that
// chose them finished uncanceled, so a canceled pass leaves edges untouched.
func ttApplyEdgeProblem(ctx context.Context, edges []CompactRecoveryEdgeInspection, marked []int, problem string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, index := range marked {
		edges[index].Valid = false
		edges[index].Problems = append(edges[index].Problems, problem)
	}
	return nil
}

// markCompactRecoveryCycles invalidates the edges of every recovery cycle,
// once per cycle, leaving tails that lead into a cycle untouched.
func markCompactRecoveryCycles(ctx context.Context, edges []CompactRecoveryEdgeInspection) error {
	bySuccessor := map[string]int{}
	for index, edge := range edges {
		if err := ctx.Err(); err != nil {
			return err
		}
		bySuccessor[edge.SuccessorLineageID] = index
	}
	visited := make([]bool, len(edges))
	marked := []int{}
	for start := range edges {
		if err := ctx.Err(); err != nil {
			return err
		}
		if visited[start] {
			continue
		}
		path := []int{}
		position := map[int]int{}
		current := start
		for {
			if err := ctx.Err(); err != nil {
				return err
			}
			if visited[current] {
				break
			}
			if at, onPath := position[current]; onPath {
				marked = append(marked, path[at:]...)
				break
			}
			position[current] = len(path)
			path = append(path, current)
			next, ok := bySuccessor[edges[current].PredecessorLineageID]
			if !ok {
				break
			}
			current = next
		}
		for _, member := range path {
			visited[member] = true
		}
	}
	return ttApplyEdgeProblem(ctx, edges, marked, ttEdgeProblemCycle)
}

// sortCompactInspection sorts values, giving up as soon as ctx is done.
func sortCompactInspection[T any](ctx context.Context, values []T, compare func(T, T) int) error {
	slices.SortFunc(values, func(a, b T) int {
		if ctx.Err() != nil {
			return 0
		}
		return compare(a, b)
	})
	return ctx.Err()
}

// SanctionedCompactRecoveryExits names, read-only, the operator action that
// can clear each invalid edge of report.
func SanctionedCompactRecoveryExits(ctx context.Context, repo string, report CompactRecoveryInspectionReport) ([]CompactRecoverySanctionedExit, error) {
	exits := []CompactRecoverySanctionedExit{}
	root, err := SnapshotBuilder{Repo: repo}.ResolveRepositoryRoot(ctx)
	if err != nil {
		return nil, err
	}
	historical := historicalDispositionExitLineages(report)
	for _, lineage := range historical {
		exits = append(exits, CompactRecoverySanctionedExit{SuccessorLineageID: lineage, Operation: CompactRecoveryEdgeExitRepair})
	}
	if plan, err := deriveAuthorityDispositionPlanAtRepo(ctx, repo, "", ""); err == nil &&
		admitClosureDisposition(plan) == nil &&
		plan.AnomalyClass == compactHistoricalSnapshotIdentityClass &&
		len(historical) == 0 && len(plan.SeedSet) > 0 {
		exits = append(exits, CompactRecoverySanctionedExit{SuccessorLineageID: plan.SeedSet[0], Operation: CompactRecoveryEdgeExitRepair})
	}
	for _, edge := range report.Edges {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if edge.Valid {
			continue
		}
		eligibility, err := InspectCompactPristineAbandonment(ctx, root, edge.SuccessorLineageID)
		if err != nil {
			return nil, err
		}
		exit := CompactRecoverySanctionedExit{SuccessorLineageID: edge.SuccessorLineageID}
		if eligibility.Eligible {
			exit.Operation = CompactRecoveryEdgeExitAbandon
		} else {
			exit.Blocked = "the successor entry no longer exists in the review authority store, so there is nothing for `review abandon` to quarantine; re-run the inspection for the current state"
		}
		exits = append(exits, exit)
	}
	return exits, nil
}

// historicalDispositionExitLineages returns the outdated lineages a repair can
// retire, but only when every entry diagnostic is such a lineage.
func historicalDispositionExitLineages(report CompactRecoveryInspectionReport) []string {
	if len(report.historical) == 0 || len(report.historical) != len(report.EntryDiagnostics) {
		return nil
	}
	lineages := []string{}
	for _, diagnostic := range report.EntryDiagnostics {
		if diagnostic.Problem != compactInspectionEntryOutdated {
			return nil
		}
		if _, ok := report.historical[diagnostic.LineageID]; !ok {
			return nil
		}
		if !historicalLineageEdgeReferenced(report, diagnostic.LineageID) {
			lineages = append(lineages, diagnostic.LineageID)
		}
	}
	sort.Strings(lineages)
	return lineages
}

func historicalLineageEdgeReferenced(report CompactRecoveryInspectionReport, lineage string) bool {
	for _, edge := range report.Edges {
		if edge.PredecessorLineageID == lineage || edge.SuccessorLineageID == lineage {
			return true
		}
	}
	return false
}
