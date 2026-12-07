package reviewtransaction

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/pathquote"
)

// ReviewAuthorityStatusSchema identifies the authority inventory report.
const ReviewAuthorityStatusSchema = "lsh.review-authority-status/v1"

// AuthorityStatus is the inventory status of one entry or of the whole store.
type AuthorityStatus string

// AuthorityVersion names the store format an entry belongs to.
type AuthorityVersion string

// AuthorityLockStatus classifies the evidence found at a store lock.
type AuthorityLockStatus string

const (
	AuthorityStatusClean       AuthorityStatus = "clean"
	AuthorityStatusActive      AuthorityStatus = "active"
	AuthorityStatusApproved    AuthorityStatus = "approved"
	AuthorityStatusEscalated   AuthorityStatus = "escalated"
	AuthorityStatusInvalid     AuthorityStatus = "invalid"
	AuthorityStatusInvalidated AuthorityStatus = "invalidated"
	AuthorityStatusIncomplete  AuthorityStatus = "incomplete-store-entry"
	AuthorityStatusReset       AuthorityStatus = "reset-in-progress"
	AuthorityStatusSuperseded  AuthorityStatus = "superseded"
	AuthorityStatusRecovered   AuthorityStatus = "recovered"
)

// AuthorityVersionCompact is the compact (v2) store format.
const AuthorityVersionCompact AuthorityVersion = "compact-v2"

const (
	AuthorityLockOwned     AuthorityLockStatus = "owned"
	AuthorityLockReleased  AuthorityLockStatus = "released"
	AuthorityLockAmbiguous AuthorityLockStatus = "ambiguous"
)

// AuthorityInventoryEntry is one lineage directory of the authority store.
type AuthorityInventoryEntry struct {
	Version          AuthorityVersion             `json:"version"`
	LineageID        string                       `json:"lineage_id,omitempty"`
	Path             string                       `json:"path"`
	Status           AuthorityStatus              `json:"status"`
	State            State                        `json:"state,omitempty"`
	Revision         string                       `json:"revision,omitempty"`
	SnapshotIdentity string                       `json:"snapshot_identity,omitempty"`
	DiscardedWork    *CompactDiscardedWorkSummary `json:"discarded_work,omitempty"`
	ChainIdentity    string                       `json:"chain_identity,omitempty"`
	Recovery         *CompactRecoveryProvenance   `json:"recovery,omitempty"`
	Problems         []string                     `json:"problems"`
	compact          *CompactRecord
}

// AuthorityLockEvidence is what a non-blocking probe found at one lock file.
type AuthorityLockEvidence struct {
	Version   AuthorityVersion    `json:"version"`
	LineageID string              `json:"lineage_id,omitempty"`
	Path      string              `json:"path"`
	Status    AuthorityLockStatus `json:"status"`
	Owner     *storeLockOwner     `json:"owner,omitempty"`
	Problem   string              `json:"problem,omitempty"`
}

// AuthorityInventoryDiagnostic is one repository-scope or quarantined finding.
type AuthorityInventoryDiagnostic struct {
	Path    string `json:"path"`
	Problem string `json:"problem"`
}

// AuthorityStatusReport is the `review status` authority inventory.
type AuthorityStatusReport struct {
	Schema        string                         `json:"schema"`
	Operation     string                         `json:"operation"`
	Repository    string                         `json:"repository"`
	Complete      bool                           `json:"complete"`
	Authoritative bool                           `json:"authoritative"`
	Status        AuthorityStatus                `json:"status"`
	Entries       []AuthorityInventoryEntry      `json:"entries"`
	Locks         []AuthorityLockEvidence        `json:"locks"`
	Diagnostics   []AuthorityInventoryDiagnostic `json:"diagnostics"`
}

// probeExistingStoreLock tries a non-blocking exclusive lock; tests replace it.
var probeExistingStoreLock = tryLockFile

// authorityVersionInventory is what one version root contributed.
type authorityVersionInventory struct {
	entries     []AuthorityInventoryEntry
	locks       []AuthorityLockEvidence
	diagnostics []AuthorityInventoryDiagnostic
	complete    bool
}

// InventoryAuthority lists every review authority entry of repo. It never
// creates directories, holds no lock and repairs nothing.
func InventoryAuthority(ctx context.Context, repo string) (AuthorityStatusReport, error) {
	base, repositoryRoot, err := reviewAuthorityRoot(ctx, repo)
	if err != nil {
		return AuthorityStatusReport{}, err
	}
	report := AuthorityStatusReport{
		Schema:        ReviewAuthorityStatusSchema,
		Operation:     "review/status",
		Repository:    repositoryRoot,
		Complete:      true,
		Authoritative: true,
		Status:        AuthorityStatusClean,
		Entries:       []AuthorityInventoryEntry{},
		Locks:         []AuthorityLockEvidence{},
		Diagnostics:   []AuthorityInventoryDiagnostic{},
	}
	if _, err := os.Stat(base); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return report, nil
		}
		report.Complete = false
		report.Authoritative = false
		report.Status = AuthorityStatusInvalid
		report.Diagnostics = append(report.Diagnostics, AuthorityInventoryDiagnostic{Path: base, Problem: "inspect review authority root: " + err.Error()})
		return report, nil
	}
	if ensureNoPreparedCompactBatchReconciliation(base) != nil {
		report.Complete = false
		report.Authoritative = false
		report.Status = AuthorityStatusInvalid
		report.Diagnostics = append(report.Diagnostics, AuthorityInventoryDiagnostic{
			Path:    compactBatchReconcileMarkerPath(base),
			Problem: ErrCompactBatchReconcilePrepared.Error(),
		})
	}
	version := inventoryVersion(ctx, repositoryRoot, base, "v2", AuthorityVersionCompact)
	report.Entries = append(report.Entries, version.entries...)
	report.Locks = append(report.Locks, version.locks...)
	report.Diagnostics = append(report.Diagnostics, version.diagnostics...)
	if !version.complete {
		report.Complete = false
	}
	for _, lock := range report.Locks {
		if lock.Status == AuthorityLockAmbiguous {
			report.Complete = false
		}
	}
	markCompactGraph(&report)
	sortAuthorityReport(&report)
	report.Authoritative = report.Complete
	switch {
	case len(report.Entries) == 0 && report.Complete:
		report.Status = AuthorityStatusClean
	case !report.Complete:
		report.Status = AuthorityStatusInvalid
	case len(report.Entries) == 1:
		report.Status = report.Entries[0].Status
	default:
		report.Status = AuthorityStatusActive
	}
	return report, nil
}

// InventoryAuthorityForLineage narrows the inventory to one lineage.
func InventoryAuthorityForLineage(ctx context.Context, repo, lineageID string) (AuthorityStatusReport, error) {
	if err := validateLineageID(lineageID); err != nil {
		return AuthorityStatusReport{}, err
	}
	report, err := InventoryAuthority(ctx, repo)
	if err != nil {
		return AuthorityStatusReport{}, err
	}
	var entries []AuthorityInventoryEntry
	for _, entry := range report.Entries {
		if entry.LineageID == lineageID {
			entries = append(entries, entry)
		}
	}
	if len(entries) == 0 {
		// refusal:by-design operator-knowledge: only the operator knows which lineage they meant to inspect
		return AuthorityStatusReport{}, fmt.Errorf("review authority inventory contains no entries for lineage %q", lineageID)
	}
	var locks []AuthorityLockEvidence
	for _, lock := range report.Locks {
		if lock.LineageID == lineageID || lock.LineageID == "" {
			locks = append(locks, lock)
		}
	}
	report.Entries = entries
	report.Locks = locks
	switch {
	case len(entries) == 1:
		report.Status = entries[0].Status
	case len(entries) == 0 && report.Complete:
		report.Status = AuthorityStatusClean
	case !report.Complete:
		report.Status = AuthorityStatusInvalid
	default:
		report.Status = AuthorityStatusActive
	}
	return report, nil
}

func inventoryVersion(ctx context.Context, repositoryRoot, base, name string, version AuthorityVersion) authorityVersionInventory {
	inventory := authorityVersionInventory{complete: true}
	root := filepath.Join(base, name)
	items, err := os.ReadDir(root)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			inventoryVersionProblem(&inventory, root, err.Error())
		}
		return inventory
	}
	if evidence, exists := inventoryLock(version, "", filepath.Join(root, "LOCK")); exists {
		inventory.locks = append(inventory.locks, evidence)
	}
	for _, item := range items {
		path := filepath.Join(root, item.Name())
		if !item.IsDir() {
			if item.Name() == "LOCK" {
				continue
			}
			inventoryUnexpected(&inventory, path, "unexpected authority-root entry")
			continue
		}
		if validateLineageID(item.Name()) != nil {
			inventoryUnexpected(&inventory, path, "authority directory is not a canonical lineage identifier")
			continue
		}
		entry, diagnostic, quarantined := inventoryLineage(ctx, repositoryRoot, version, path, item.Name())
		if quarantined {
			inventory.diagnostics = append(inventory.diagnostics, diagnostic)
			continue
		}
		inventory.entries = append(inventory.entries, entry)
	}
	return inventory
}

func inventoryVersionProblem(inventory *authorityVersionInventory, path, problem string) {
	inventory.complete = false
	inventory.diagnostics = append(inventory.diagnostics, AuthorityInventoryDiagnostic{Path: path, Problem: problem})
}

func inventoryUnexpected(inventory *authorityVersionInventory, path, problem string) {
	inventoryVersionProblem(inventory, path, problem)
}

// inventoryLineage describes one lineage directory. The boolean reports a
// semantic quarantine: no entry, only the returned diagnostic.
func inventoryLineage(ctx context.Context, repositoryRoot string, version AuthorityVersion, path, lineage string) (AuthorityInventoryEntry, AuthorityInventoryDiagnostic, bool) {
	entry := AuthorityInventoryEntry{Version: version, LineageID: lineage, Path: path, Problems: []string{}}
	items, err := os.ReadDir(path)
	if err != nil {
		entry.Status = AuthorityStatusInvalid
		entry.Problems = []string{err.Error()}
		return entry, AuthorityInventoryDiagnostic{}, false
	}
	residue := false
	for _, item := range items {
		if strings.HasPrefix(item.Name(), ".atomic-") {
			residue = true
			entry.Status = AuthorityStatusReset
			entry.Problems = append(entry.Problems, "interrupted atomic authority write residue: "+item.Name())
		}
	}
	if residue {
		return entry, AuthorityInventoryDiagnostic{}, false
	}
	if _, err := os.Stat(filepath.Join(path, compactStateFileName)); errors.Is(err, os.ErrNotExist) && !compactStoreHoldsAuthority(items) {
		entry.Status = AuthorityStatusIncomplete
		entry.Problems = []string{fmt.Sprintf("compact store entry has no review-state.json and no authoritative artifacts; declare it lost and quarantine it with lsh review abandon --cwd %s --lineage %s",
			pathquote.Quote(repositoryRoot), lineage)}
		return entry, AuthorityInventoryDiagnostic{}, false
	}
	store := CompactStore{Dir: path, lineageID: lineage, repo: repositoryRoot}
	record, err := store.LoadContext(ctx)
	if err != nil {
		if _, quarantinable := compactLineageQuarantinable(err); quarantinable {
			return AuthorityInventoryEntry{}, AuthorityInventoryDiagnostic{Path: path, Problem: "quarantined-semantic-lineage: " + err.Error()}, true
		}
		entry.Status = AuthorityStatusInvalid
		entry.Problems = []string{compactUnreadableEntryProblem(lineage, err)}
		return entry, AuthorityInventoryDiagnostic{}, false
	}
	entry.Revision = record.Revision
	entry.State = record.State.State
	entry.Recovery = record.State.Recovery
	entry.SnapshotIdentity = record.State.InitialSnapshot.Identity
	if summary, err := compactDiscardedWorkSummary(ctx, store, record); err != nil {
		entry.Status = AuthorityStatusInvalid
		entry.Problems = []string{"inspect discarded work: " + err.Error()}
	} else {
		entry.DiscardedWork = &summary
	}
	entry.compact = &record
	if entry.Status != AuthorityStatusInvalid {
		entry.Status = authorityStatusForState(record.State.State)
	}
	return entry, AuthorityInventoryDiagnostic{}, false
}

func compactUnreadableEntryProblem(lineage string, cause error) string {
	return fmt.Sprintf("%s. Lineage %q alone cannot be read and every other lineage is unaffected; see this entry's own diagnosis and sanctioned exits with `lsh review inspect-authority`",
		cause.Error(), lineage)
}

func authorityStatusForState(state State) AuthorityStatus {
	switch state {
	case StateApproved:
		return AuthorityStatusApproved
	case StateEscalated:
		return AuthorityStatusEscalated
	case StateInvalidated:
		return AuthorityStatusInvalidated
	default:
		return AuthorityStatusActive
	}
}

// inventoryLock probes an existing lock file without creating or writing it.
// The boolean is false only when the file does not exist.
func inventoryLock(version AuthorityVersion, lineage, path string) (AuthorityLockEvidence, bool) {
	evidence := AuthorityLockEvidence{Version: version, LineageID: lineage, Path: path}
	ambiguous := func(problem string) (AuthorityLockEvidence, bool) {
		evidence.Status = AuthorityLockAmbiguous
		evidence.Problem = problem
		return evidence, true
	}
	file, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return AuthorityLockEvidence{}, false
		}
		return ambiguous("open existing lock inode: " + err.Error())
	}
	defer file.Close()
	acquired, err := probeExistingStoreLock(file)
	if err != nil {
		return ambiguous("probe existing lock inode: " + err.Error())
	}
	if !acquired {
		evidence.Status = AuthorityLockOwned
		return evidence, true
	}
	problem := ttLockOwnerProblem(file)
	if unlockErr := unlockFile(file); unlockErr != nil && problem == "" {
		problem = "release existing lock probe: " + unlockErr.Error()
	}
	if problem != "" {
		return ambiguous(problem)
	}
	evidence.Status = AuthorityLockReleased
	return evidence, true
}

// ttLockOwnerProblem validates the owner metadata of a probed lock file; an
// empty file is a released lock and yields no problem.
func ttLockOwnerProblem(file *os.File) string {
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "parse lock owner: " + err.Error()
	}
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	var owner storeLockOwner
	if err := decoder.Decode(&owner); err != nil {
		if errors.Is(err, io.EOF) {
			return ""
		}
		return "parse lock owner: " + err.Error()
	}
	var extra json.RawMessage
	if !errors.Is(decoder.Decode(&extra), io.EOF) {
		return "lock owner has multiple JSON values"
	}
	if owner.Schema != storeLockSchema || strings.TrimSpace(owner.OwnerID) == "" || strings.TrimSpace(owner.Host) == "" ||
		owner.PID <= 0 || owner.AcquiredAt.IsZero() {
		return "lock owner metadata is incomplete or invalid"
	}
	return ""
}

// markCompactGraph applies the recovery graph to the inventory: recovered and
// superseded entries, forks and cycles.
func markCompactGraph(report *AuthorityStatusReport) {
	entries := report.Entries
	index := map[string]int{}
	for position, entry := range entries {
		if entry.Version != AuthorityVersionCompact {
			continue
		}
		switch entry.Status {
		case AuthorityStatusReset, AuthorityStatusIncomplete, AuthorityStatusInvalid:
			continue
		}
		index[entry.LineageID] = position
	}
	ttInvalidate := func(position int, problem string) {
		entries[position].Status = AuthorityStatusInvalid
		entries[position].Problems = append(entries[position].Problems, problem)
	}
	children := map[string][]int{}
	for position := range entries {
		entry := entries[position]
		if entry.Version != AuthorityVersionCompact || entry.Recovery == nil ||
			entry.Status == AuthorityStatusInvalid || entry.Status == AuthorityStatusReset {
			continue
		}
		predecessor := entry.Recovery.PredecessorLineageID
		at, indexed := index[predecessor]
		if !indexed || entries[at].compact == nil || entry.compact == nil {
			ttInvalidate(position, "recovery predecessor is missing")
			continue
		}
		if err := validateCompactRecoveryEdge(*entries[at].compact, entry.compact.State); err != nil {
			ttInvalidate(position, "invalid recovery edge: "+err.Error())
			continue
		}
		entries[position].Status = AuthorityStatusRecovered
		children[predecessor] = append(children[predecessor], position)
	}
	parents := make([]string, 0, len(children))
	for parent := range children {
		parents = append(parents, parent)
	}
	sort.Strings(parents)
	for _, parent := range parents {
		kids := children[parent]
		if len(kids) > 1 {
			for _, kid := range kids {
				ttInvalidate(kid, "recovery graph forks from "+parent)
			}
			continue
		}
		if at, indexed := index[parent]; indexed && entries[at].Status != AuthorityStatusInvalid {
			entries[at].Status = AuthorityStatusSuperseded
		}
	}
	starts := make([]string, 0, len(index))
	for lineage := range index {
		starts = append(starts, lineage)
	}
	sort.Strings(starts)
	for _, start := range starts {
		seen := map[string]bool{}
		walk := []string{}
		current := start
		for {
			if seen[current] {
				for _, member := range walk {
					ttInvalidate(index[member], "recovery graph contains a cycle")
				}
				break
			}
			seen[current] = true
			walk = append(walk, current)
			recovery := entries[index[current]].Recovery
			if recovery == nil {
				break
			}
			next := recovery.PredecessorLineageID
			if _, indexed := index[next]; !indexed {
				break
			}
			current = next
		}
	}
}

// sortAuthorityReport puts every list of the report in its canonical order.
func sortAuthorityReport(report *AuthorityStatusReport) {
	sort.SliceStable(report.Entries, func(i, j int) bool {
		a, b := report.Entries[i], report.Entries[j]
		if a.LineageID != b.LineageID {
			return a.LineageID < b.LineageID
		}
		return a.Version < b.Version
	})
	sort.SliceStable(report.Locks, func(i, j int) bool { return report.Locks[i].Path < report.Locks[j].Path })
	sort.SliceStable(report.Diagnostics, func(i, j int) bool { return report.Diagnostics[i].Path < report.Diagnostics[j].Path })
	for index := range report.Entries {
		sort.Strings(report.Entries[index].Problems)
	}
}
