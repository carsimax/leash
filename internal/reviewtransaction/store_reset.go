package reviewtransaction

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const StoreResetReportSchema = "lsh.review-store-reset/v1"

const (
	StoreResetPreview = "preview"
	StoreResetApplied = "reset"
)

// storeResetIdentitySlack is the time allowed for resolving the repository
// identity on top of the lease wait itself.
const storeResetIdentitySlack = 8 * time.Second

const storeResetStagingPrefix = ".store-reset-"

// storeResetLockTimeout is fixed at package initialization from the default
// lease bound.
var storeResetLockTimeout = maintenanceLockTimeout + storeResetIdentitySlack

// Seams replaced by tests.
var (
	storeResetRename       = os.Rename
	storeResetRemoveTree   = os.RemoveAll
	storeResetAcquireLease = AcquireReviewMaintenanceExclusive
)

// StoreResetEntry describes one category of the review store root.
type StoreResetEntry struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Reason  string `json:"reason"`
	Present bool   `json:"present"`
	Files   int    `json:"files"`
	Bytes   int64  `json:"bytes"`
	Removed bool   `json:"removed"`
	Skipped string `json:"skipped,omitempty"`
}

// StoreResetLineage is a compact lineage that has not reached a terminal state.
type StoreResetLineage struct {
	LineageID  string `json:"lineage_id"`
	State      State  `json:"state,omitempty"`
	Unreadable string `json:"unreadable,omitempty"`
}

// StoreResetReport is the result of a survey or of a reset run.
type StoreResetReport struct {
	Schema              string                         `json:"schema"`
	Operation           string                         `json:"operation"`
	Repository          string                         `json:"repository"`
	StoreRoot           string                         `json:"store_root"`
	Removable           []StoreResetEntry              `json:"removable"`
	Preserved           []StoreResetEntry              `json:"preserved"`
	Unrecognized        []StoreResetEntry              `json:"unrecognized"`
	InFlight            []StoreResetLineage            `json:"in_flight"`
	Settled             int                            `json:"settled_lineages"`
	RemovedFiles        int                            `json:"removed_files"`
	RemovedBytes        int64                          `json:"removed_bytes"`
	Residue             string                         `json:"residue,omitempty"`
	UnrestoredAdminDirs []StoreResetUnrestoredAdminDir `json:"unrestored_admin_dirs,omitempty"`
	Complete            bool                           `json:"complete"`
}

// StoreResetUnrestoredAdminDir names a worktree administrative directory that
// was moved into staging and could not be moved back.
type StoreResetUnrestoredAdminDir struct {
	Original string `json:"original"`
	Staged   string `json:"staged"`
}

// StoreResetRequest carries the opt-ins of a reset.
type StoreResetRequest struct {
	IncludeInFlight       bool
	IncludeAdapterReviews bool
}

type storeResetTarget struct {
	name           string
	parts          []string
	reason         string
	candidateViews bool
	optIn          bool
	withheldReason string
}

type storeResetStagedAdminDir struct{ original, staged string }

type storeResetStateRecord struct {
	State struct {
		LineageID string `json:"lineage_id"`
		State     State  `json:"state"`
	} `json:"state"`
}

// storeResetRemovableTargets is the inclusion list, in report order.
var storeResetRemovableTargets = []storeResetTarget{
	{
		name:           "candidate-views",
		parts:          []string{"candidate-views"},
		reason:         "per-candidate repository checkouts materialized for reviewer inspection; regenerated on demand and the largest consumer of disk",
		candidateViews: true,
	},
	{
		name:   "review-transactions/v1",
		parts:  []string{"review-transactions", "v1"},
		reason: "legacy per-lineage authority event chains; read-only in current builds",
	},
	{
		name:   "review-transactions/v2",
		parts:  []string{"review-transactions", "v2"},
		reason: "compact per-lineage authority records, receipts, and captured reviewer results",
	},
	{
		name:   "review-transactions/quarantine",
		parts:  []string{"review-transactions", "quarantine"},
		reason: "audited residue of lineages already discarded by reclaim or abandon",
	},
	{
		name:   "review-transactions/effect-markers",
		parts:  []string{"review-transactions", "effect-markers"},
		reason: "per-lineage delivery idempotence markers; meaningless once their lineage is gone",
	},
	{
		name:           "reviews",
		parts:          []string{"reviews"},
		reason:         "review graph store written by a host adapter, outside this command's lease and in-flight coverage; removed only because --include-adapter-reviews was given",
		optIn:          true,
		withheldReason: "review graph store a host adapter writes and this command cannot vouch for: REVIEW-MAINTENANCE.lock does not cover it and the in-flight refusal never reads it, so a default run cannot tell a dead graph from a live review; pass --include-adapter-reviews to remove it anyway",
	},
}

// storeResetPreservedTargets is the exclusion list, in report order.
var storeResetPreservedTargets = []storeResetTarget{
	{
		name:   "review-mode",
		parts:  []string{"review-mode"},
		reason: "the receipt-driven-development kill switch and its consent latch: a user preference, not lineage state",
	},
	{
		name:   "review-transactions/rar-authority",
		parts:  []string{"review-transactions", "rar-authority"},
		reason: "holds the pre-#2882 copy of that same kill switch; no longer read or written, kept because it records a user decision",
	},
	{
		name:   "sdd-runtime",
		parts:  []string{"sdd-runtime"},
		reason: "legacy attempt state keyed by change name rather than by review lineage; removing it would lose in-flight attempts",
	},
	{
		name:   "defect-reports",
		parts:  []string{"defect-reports"},
		reason: "diagnostic reports that may not have been filed upstream yet; evidence this command cannot regenerate",
	},
	{
		name:   "review-artifacts",
		parts:  []string{"review-artifacts"},
		reason: "no lsh code writes or reads this path, so its contents were placed by hand; a reset never removes what the product did not create",
	},
	{
		name:   "REVIEW-MAINTENANCE.lock",
		parts:  []string{"REVIEW-MAINTENANCE.lock"},
		reason: "the advisory maintenance lease this operation itself holds; it carries no lineage state and is recreated on demand",
	},
}

const (
	slStagingResidueReason = "staging residue from an interrupted review store reset"
	slUncoveredReason      = "not covered by this command's inclusion or exclusion list"
)

// StoreResetInFlightError refuses a reset while lineages are still open.
type StoreResetInFlightError struct {
	Repository string
	Lineages   []StoreResetLineage
}

func (e *StoreResetInFlightError) Error() string {
	described := make([]string, 0, len(e.Lineages))
	for _, lineage := range e.Lineages {
		if lineage.Unreadable != "" {
			described = append(described, fmt.Sprintf("%s (unreadable: %s)", lineage.LineageID, lineage.Unreadable))
			continue
		}
		described = append(described, fmt.Sprintf("%s (%s)", lineage.LineageID, lineage.State))
	}
	return fmt.Sprintf("review store reset refused: %d review(s) have not reached a terminal state: %s; finish or abandon them, or run `lsh review store-reset --cwd %s --confirm --include-in-flight` to remove them anyway",
		len(e.Lineages), strings.Join(described, ", "), e.Repository)
}

// StoreResetIncompleteError reports a reset that could not finish everything.
type StoreResetIncompleteError struct {
	Skipped []StoreResetEntry
	Residue string
}

func (e *StoreResetIncompleteError) Error() string {
	if len(e.Skipped) == 0 && e.Residue != "" {
		return fmt.Sprintf("review store reset removed every category but could not delete its staging directory %s; the bytes are not reclaimed until it is removed", e.Residue)
	}
	parts := make([]string, 0, len(e.Skipped))
	for _, entry := range e.Skipped {
		parts = append(parts, fmt.Sprintf("%s (%s)", entry.Name, entry.Skipped))
	}
	suffix := ""
	if e.Residue != "" {
		suffix = fmt.Sprintf("; state this run moved aside is parked in %s", e.Residue)
	}
	return fmt.Sprintf("review store reset was incomplete: %s%s", strings.Join(parts, "; "), suffix)
}

// storeResetRoot resolves the store root (<git-common-dir>/lsh) and the
// repository root for any directory inside a worktree.
func storeResetRoot(ctx context.Context, repo string) (string, string, error) {
	lease, err := OpenRepositoryIdentityLease(ctx, repo)
	if err != nil {
		return "", "", err
	}
	identity := lease.Identity()
	return filepath.Join(identity.GitCommonDir, "lsh"), identity.RepositoryRoot, nil
}

// SurveyReviewStore previews what a reset would remove. It only reads.
func SurveyReviewStore(ctx context.Context, repo string, request StoreResetRequest) (StoreResetReport, error) {
	report, _, err := surveyReviewStore(ctx, repo, request)
	return report, err
}

func surveyReviewStore(ctx context.Context, repo string, request StoreResetRequest) (StoreResetReport, string, error) {
	if err := ctx.Err(); err != nil {
		return StoreResetReport{}, "", err
	}
	root, repository, err := storeResetRoot(ctx, repo)
	if err != nil {
		return StoreResetReport{}, "", err
	}
	report := StoreResetReport{
		Schema:       StoreResetReportSchema,
		Operation:    StoreResetPreview,
		Repository:   repository,
		StoreRoot:    root,
		Removable:    []StoreResetEntry{},
		Preserved:    []StoreResetEntry{},
		Unrecognized: []StoreResetEntry{},
		InFlight:     []StoreResetLineage{},
		Complete:     true,
	}
	var withheld []StoreResetEntry
	for _, target := range storeResetRemovableTargets {
		if target.optIn && !storeResetOptedIn(target, request) {
			spared := target
			spared.reason = target.withheldReason
			withheld = append(withheld, storeResetMeasure(root, spared))
			continue
		}
		report.Removable = append(report.Removable, storeResetMeasure(root, target))
	}
	for _, target := range storeResetPreservedTargets {
		report.Preserved = append(report.Preserved, storeResetMeasure(root, target))
	}
	report.Preserved = append(report.Preserved, withheld...)
	report.Unrecognized = storeResetUnrecognized(root)
	inFlight, settled, err := storeResetLineages(root)
	report.InFlight = inFlight
	report.Settled = settled
	if err != nil {
		return report, root, err
	}
	return report, root, nil
}

// storeResetOptedIn reports whether the request opts into an opt-in target.
// Only the adapter review store has an opt-in.
func storeResetOptedIn(target storeResetTarget, request StoreResetRequest) bool {
	return target.name == "reviews" && request.IncludeAdapterReviews
}

// storeResetMeasure measures one target without following a symlink at it.
func storeResetMeasure(root string, target storeResetTarget) StoreResetEntry {
	entry := StoreResetEntry{
		Name:   target.name,
		Path:   strings.Join(target.parts, "/"),
		Reason: target.reason,
	}
	path := filepath.Join(append([]string{root}, target.parts...)...)
	info, err := os.Lstat(path)
	if err != nil {
		return entry
	}
	entry.Present = true
	if !info.IsDir() {
		entry.Files = 1
		entry.Bytes = info.Size()
		return entry
	}
	entry.Files, entry.Bytes = storeResetUsage(path)
	return entry
}

// storeResetUsage counts every non-directory entry below path and sums the
// sizes of regular files. Errors are ignored.
func storeResetUsage(path string) (files int, bytes int64) {
	_ = filepath.WalkDir(path, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil || entry == nil || entry.IsDir() {
			return nil
		}
		files++
		if entry.Type().IsRegular() {
			if info, infoErr := entry.Info(); infoErr == nil {
				bytes += info.Size()
			}
		}
		return nil
	})
	return files, bytes
}

// storeResetUnrecognized lists root entries no target claims, sorted by name.
func storeResetUnrecognized(root string) []StoreResetEntry {
	found := []StoreResetEntry{}
	entries, err := os.ReadDir(root)
	if err != nil {
		return found
	}
	known := map[string]bool{}
	claimedChildren := map[string]bool{}
	for _, target := range append(append([]storeResetTarget{}, storeResetRemovableTargets...), storeResetPreservedTargets...) {
		switch {
		case len(target.parts) == 1:
			known[target.parts[0]] = true
		case len(target.parts) == 2 && target.parts[0] == "review-transactions":
			claimedChildren[target.parts[1]] = true
		}
	}
	for _, entry := range entries {
		name := entry.Name()
		switch {
		case strings.HasPrefix(name, storeResetStagingPrefix):
			found = append(found, storeResetUnrecognizedEntry(root, name, slStagingResidueReason))
		case known[name]:
		case name == "review-transactions":
			children, err := os.ReadDir(filepath.Join(root, name))
			if err != nil {
				continue
			}
			for _, child := range children {
				if claimedChildren[child.Name()] {
					continue
				}
				found = append(found, storeResetUnrecognizedEntry(root, name+"/"+child.Name(), slUncoveredReason))
			}
		default:
			found = append(found, storeResetUnrecognizedEntry(root, name, slUncoveredReason))
		}
	}
	sort.Slice(found, func(i, j int) bool { return found[i].Name < found[j].Name })
	return found
}

func storeResetUnrecognizedEntry(root, slashPath, reason string) StoreResetEntry {
	files, bytes := storeResetUsage(filepath.Join(root, filepath.FromSlash(slashPath)))
	return StoreResetEntry{
		Name:    slashPath,
		Path:    slashPath,
		Reason:  reason,
		Present: true,
		Files:   files,
		Bytes:   bytes,
	}
}

// storeResetLineages classifies every compact v2 lineage as settled or in
// flight. An unreadable record counts as in flight.
func storeResetLineages(root string) ([]StoreResetLineage, int, error) {
	inFlight := []StoreResetLineage{}
	base := filepath.Join(root, "review-transactions", "v2")
	entries, err := os.ReadDir(base)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return inFlight, 0, nil
		}
		return inFlight, 0, fmt.Errorf("read compact review authority: %w", err)
	}
	settled := 0
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		id := entry.Name()
		payload, err := os.ReadFile(filepath.Join(base, id, compactStateFileName))
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				settled++
				continue
			}
			inFlight = append(inFlight, StoreResetLineage{LineageID: id, Unreadable: err.Error()})
			continue
		}
		var record storeResetStateRecord
		if err := json.Unmarshal(payload, &record); err != nil {
			inFlight = append(inFlight, StoreResetLineage{LineageID: id, Unreadable: "state record does not parse"})
			continue
		}
		if record.State.State == "" {
			inFlight = append(inFlight, StoreResetLineage{LineageID: id, Unreadable: "state record names no state"})
			continue
		}
		switch authorityStatusForState(record.State.State) {
		case AuthorityStatusApproved, AuthorityStatusEscalated, AuthorityStatusInvalidated:
			settled++
		default:
			inFlight = append(inFlight, StoreResetLineage{LineageID: id, State: record.State.State})
		}
	}
	sort.Slice(inFlight, func(i, j int) bool { return inFlight[i].LineageID < inFlight[j].LineageID })
	return inFlight, settled, nil
}

// ResetReviewStore removes the removable categories under the exclusive
// maintenance lease, refusing while lineages are in flight unless asked.
func ResetReviewStore(ctx context.Context, repo string, request StoreResetRequest) (StoreResetReport, error) {
	lockCtx, cancel := context.WithTimeout(ctx, storeResetLockTimeout)
	defer cancel()
	lease, err := storeResetAcquireLease(lockCtx, repo)
	if err != nil {
		return StoreResetReport{}, fmt.Errorf("acquire review maintenance lease: %w", err)
	}
	defer func() { _ = lease.Release() }()

	report, root, err := surveyReviewStore(ctx, repo, request)
	if err != nil {
		return report, err
	}
	if len(report.InFlight) > 0 && !request.IncludeInFlight {
		report.Complete = false
		return report, &StoreResetInFlightError{Repository: report.Repository, Lineages: report.InFlight}
	}
	report.Operation = StoreResetApplied
	return storeResetExecute(ctx, report, root)
}

// storeResetExecute moves every present removable category into one staging
// directory and then deletes it.
func storeResetExecute(ctx context.Context, report StoreResetReport, root string) (StoreResetReport, error) {
	staging, err := os.MkdirTemp(root, storeResetStagingPrefix)
	if err != nil {
		report.Complete = false
		return report, fmt.Errorf("create review store reset staging directory: %w", err)
	}
	var stranded []storeResetStagedAdminDir
	var stagedBytes int64
	for i := range report.Removable {
		entry := &report.Removable[i]
		if err := ctx.Err(); err != nil {
			report.Complete = false
			return report, err
		}
		if !entry.Present {
			continue
		}
		source := filepath.Join(root, filepath.FromSlash(entry.Path))
		var admins []storeResetStagedAdminDir
		if slIsCandidateViews(entry.Name) {
			staged, stageErr := storeResetStageCandidateViewAdminDirs(root, source, staging)
			if stageErr != nil {
				unrestored, restoreErr := storeResetRestoreAdminDirs(staged)
				stranded = append(stranded, unrestored...)
				entry.Skipped = storeResetSkipReason(stageErr, restoreErr)
				report.Complete = false
				continue
			}
			admins = staged
		}
		undoRelax := func() {}
		if slIsCandidateViews(entry.Name) {
			undoRelax = storeResetRelaxForRename(source)
		}
		target := filepath.Join(staging, strings.ReplaceAll(entry.Path, "/", "-"))
		if err := storeResetRename(source, target); err != nil {
			undoRelax()
			unrestored, restoreErr := storeResetRestoreAdminDirs(admins)
			stranded = append(stranded, unrestored...)
			entry.Skipped = storeResetSkipReason(err, restoreErr)
			report.Complete = false
			continue
		}
		entry.Removed = true
		report.RemovedFiles += entry.Files
		stagedBytes += entry.Bytes + storeResetStagedAdminBytes(admins)
	}
	_ = SyncReviewDirectory(root)
	report.UnrestoredAdminDirs = storeResetUnrestoredAdminDirs(stranded)

	if err := storeResetRemoveStaging(staging, stranded); err != nil {
		report.RemovedBytes = storeResetFreedBytes(stagedBytes, storeResetResidualBytes(staging, stranded))
		report.Residue = staging
		report.Complete = false
		return report, &StoreResetIncompleteError{Skipped: storeResetSkipped(report.Removable), Residue: staging}
	}
	report.RemovedBytes = storeResetFreedBytes(stagedBytes, 0)
	if len(stranded) > 0 {
		report.Residue = staging
	}
	if !report.Complete {
		return report, &StoreResetIncompleteError{Skipped: storeResetSkipped(report.Removable), Residue: report.Residue}
	}
	return report, nil
}

// slIsCandidateViews reports whether the named removable target is the
// candidate views category.
func slIsCandidateViews(name string) bool {
	for _, target := range storeResetRemovableTargets {
		if target.name == name {
			return target.candidateViews
		}
	}
	return false
}

// storeResetStagedAdminBytes sums the usage of administrative directories
// already sitting in staging.
func storeResetStagedAdminBytes(staged []storeResetStagedAdminDir) int64 {
	var total int64
	for _, dir := range staged {
		_, bytes := storeResetUsage(dir.staged)
		total += bytes
	}
	return total
}

func storeResetSkipped(entries []StoreResetEntry) []StoreResetEntry {
	var skipped []StoreResetEntry
	for _, entry := range entries {
		if entry.Skipped != "" {
			skipped = append(skipped, entry)
		}
	}
	return skipped
}

// storeResetStageCandidateViewAdminDirs moves the Git worktree administrative
// directory of every candidate view into staging, but only when that
// directory registers the view. On failure it returns what it moved so far.
func storeResetStageCandidateViewAdminDirs(root, views, staging string) ([]storeResetStagedAdminDir, error) {
	entries, err := os.ReadDir(views)
	if err != nil {
		return nil, err
	}
	var staged []storeResetStagedAdminDir
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		admin := filepath.Join(filepath.Dir(root), "worktrees", name)
		if !storeResetAdminDirBelongsTo(admin, filepath.Join(views, name)) {
			continue
		}
		target := filepath.Join(staging, "worktrees-"+name)
		if err := storeResetRename(admin, target); err != nil {
			return staged, fmt.Errorf("stage worktree administrative directory for candidate view %q: %w", name, err)
		}
		staged = append(staged, storeResetStagedAdminDir{original: admin, staged: target})
	}
	return staged, nil
}

// storeResetAdminDirBelongsTo reports whether admin's gitdir file names
// <view>/.git.
func storeResetAdminDirBelongsTo(admin, view string) bool {
	payload, err := os.ReadFile(filepath.Join(admin, "gitdir"))
	if err != nil {
		return false
	}
	return filepath.Clean(strings.TrimSpace(string(payload))) == filepath.Clean(filepath.Join(view, ".git"))
}

// storeResetRestoreAdminDirs moves staged administrative directories back and
// returns the ones that could not be moved.
func storeResetRestoreAdminDirs(staged []storeResetStagedAdminDir) ([]storeResetStagedAdminDir, error) {
	var failed []storeResetStagedAdminDir
	var errs []error
	for _, dir := range staged {
		if err := storeResetRename(dir.staged, dir.original); err != nil {
			failed = append(failed, dir)
			errs = append(errs, err)
		}
	}
	return failed, errors.Join(errs...)
}

func storeResetSkipReason(cause, restore error) string {
	if restore == nil {
		return cause.Error()
	}
	return fmt.Sprintf("%v; and the worktree administrative directories moved aside for it could not be restored: %v", cause, restore)
}

// storeResetRelaxForRename grants the owner write access to a directory so it
// can be renamed, and returns the function that puts the old mode back.
func storeResetRelaxForRename(path string) func() {
	noop := func() {}
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0o200 != 0 {
		return noop
	}
	original := info.Mode()
	if err := os.Chmod(path, original|0o700); err != nil {
		return noop
	}
	return func() { _ = os.Chmod(path, original) }
}

func storeResetUnrestoredAdminDirs(stranded []storeResetStagedAdminDir) []StoreResetUnrestoredAdminDir {
	if len(stranded) == 0 {
		return nil
	}
	out := make([]StoreResetUnrestoredAdminDir, 0, len(stranded))
	for _, dir := range stranded {
		out = append(out, StoreResetUnrestoredAdminDir{Original: dir.original, Staged: dir.staged})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Original < out[j].Original })
	return out
}

// storeResetRemoveStaging deletes the staging directory, or only its children
// that are not kept when some administrative directories must survive.
func storeResetRemoveStaging(staging string, keep []storeResetStagedAdminDir) error {
	if len(keep) == 0 {
		return storeResetRemoveAll(staging)
	}
	entries, err := os.ReadDir(staging)
	if err != nil {
		return err
	}
	kept := storeResetKeptPaths(keep)
	var errs []error
	for _, entry := range entries {
		child := filepath.Clean(filepath.Join(staging, entry.Name()))
		if kept[child] {
			continue
		}
		if err := storeResetRemoveAll(child); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func storeResetKeptPaths(keep []storeResetStagedAdminDir) map[string]bool {
	kept := make(map[string]bool, len(keep))
	for _, dir := range keep {
		kept[filepath.Clean(dir.staged)] = true
	}
	return kept
}

// storeResetRemoveAll deletes a tree, retrying once after granting owner
// write access when the first attempt hit a permission error.
func storeResetRemoveAll(path string) error {
	err := storeResetRemoveTree(path)
	if err == nil || !errors.Is(err, os.ErrPermission) {
		return err
	}
	if makeErr := storeResetMakeWritable(path); makeErr != nil {
		return err
	}
	return storeResetRemoveTree(path)
}

// storeResetMakeWritable adds owner rwx to every directory of the tree that
// lacks owner write access.
func storeResetMakeWritable(path string) error {
	return filepath.WalkDir(path, func(current string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Mode().Perm()&0o200 != 0 {
			return nil
		}
		return os.Chmod(current, info.Mode()|0o700)
	})
}

// storeResetResidualBytes measures what is still in staging apart from the
// kept administrative directories.
func storeResetResidualBytes(staging string, keep []storeResetStagedAdminDir) int64 {
	entries, err := os.ReadDir(staging)
	if err != nil {
		_, bytes := storeResetUsage(staging)
		return bytes
	}
	kept := storeResetKeptPaths(keep)
	var total int64
	for _, entry := range entries {
		child := filepath.Clean(filepath.Join(staging, entry.Name()))
		if kept[child] {
			continue
		}
		_, bytes := storeResetUsage(child)
		total += bytes
	}
	return total
}

func storeResetFreedBytes(staged, residual int64) int64 {
	if freed := staged - residual; freed > 0 {
		return freed
	}
	return 0
}
