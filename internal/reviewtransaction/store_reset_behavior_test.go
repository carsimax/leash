package reviewtransaction

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Behavior of SurveyReviewStore (a preview that mutates nothing) and
// ResetReviewStore (staged removal under the exclusive maintenance lease) over
// the review store root <git-common-dir>/lsh.

// k25RequireGone fails unless path is absent.
func k25RequireGone(t *testing.T, path, format string, args ...any) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf(format, append(args, err)...)
	}
}

// k25RequirePresent fails unless path can be stat'ed.
func k25RequirePresent(t *testing.T, path, format string, args ...any) {
	t.Helper()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf(format, append(args, err)...)
	}
}

// k25LineageRecord is the path of a lineage's compact state record.
func k25LineageRecord(root, lineage string) string {
	return filepath.Join(root, "review-transactions", "v2", lineage, "review-state.json")
}

// k25RenameFailing returns a rename seam that fails with message when match
// accepts the call and otherwise renames for real.
func k25RenameFailing(match func(oldpath, newpath string) bool, message string) func(string, string) error {
	return func(oldpath, newpath string) error {
		if match(oldpath, newpath) {
			return errors.New(message)
		}
		return os.Rename(oldpath, newpath)
	}
}

func k25SourceNamed(name string) func(string, string) bool {
	return func(oldpath, _ string) bool { return filepath.Base(oldpath) == name }
}

func k25DestinationNamed(name string) func(string, string) bool {
	return func(_, newpath string) bool { return filepath.Base(newpath) == name }
}

// k25StubStrandingRename fails staging view-b's admin directory and then fails
// moving view-a's admin directory back.
func k25StubStrandingRename(t *testing.T) {
	t.Helper()
	stubStoreResetRename(t, func(oldpath, newpath string) error {
		switch {
		case filepath.Base(newpath) == "worktrees-view-b":
			return errors.New("simulated staging failure")
		case filepath.Base(oldpath) == "worktrees-view-a":
			return errors.New("simulated restore failure")
		}
		return os.Rename(oldpath, newpath)
	})
}

// k25RequireNoStagingResidue fails if root holds a staging directory.
func k25RequireNoStagingResidue(t *testing.T, root, format string) {
	t.Helper()
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), storeResetStagingPrefix) {
			t.Fatalf(format, entry.Name())
		}
	}
}

// k25RequireGitdir fails unless <admin>/gitdir points back at <view>/.git.
func k25RequireGitdir(t *testing.T, admin, view, readFormat, valueFormat string, label ...any) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(admin, "gitdir"))
	if err != nil {
		t.Fatalf(readFormat, append(label, err)...)
	}
	got, want := strings.TrimSpace(string(data)), filepath.Join(view, ".git")
	if got != want {
		t.Fatalf(valueFormat, append(label, got, want)...)
	}
}

func TestSurveyReviewStoreReportsEveryCategoryWithoutMutating(t *testing.T) {
	repo := initSnapshotRepo(t)
	root := storeResetLshRoot(t, repo)
	seedStoreResetLineage(t, repo, "review-settled", StateApproved)
	view := filepath.Join(root, "candidate-views", "1a09d6f9", "README.md")
	identity := filepath.Join(root, "reviews", "IDENTITY")
	writeStoreResetFile(t, view, "checkout\n")
	writeStoreResetFile(t, identity, "{}\n")
	seedStoreResetKillSwitch(t, repo)

	report, err := SurveyReviewStore(context.Background(), repo, StoreResetRequest{})
	if err != nil {
		t.Fatalf("survey: %v", err)
	}
	if report.Operation != StoreResetPreview {
		t.Fatalf("operation = %q, want %q", report.Operation, StoreResetPreview)
	}
	if report.Schema != StoreResetReportSchema {
		t.Fatalf("schema = %q", report.Schema)
	}
	for _, name := range []string{"candidate-views", "review-transactions/v2"} {
		entry := storeResetEntryByName(t, report.Removable, name)
		if !entry.Present || entry.Files <= 0 || entry.Bytes <= 0 {
			t.Fatalf("removable %q = %#v, want a present non-empty category", name, entry)
		}
		if entry.Removed {
			t.Fatalf("survey reported %q as removed", name)
		}
	}
	if report.RemovedFiles != 0 || report.RemovedBytes != 0 {
		t.Fatalf("survey reported removals: %d files / %d bytes", report.RemovedFiles, report.RemovedBytes)
	}
	for _, path := range []string{view, identity, k25LineageRecord(root, "review-settled")} {
		k25RequirePresent(t, path, "survey mutated the store: %v")
	}
}

func TestSurveyReviewStoreCreatesNoStateOnACleanClone(t *testing.T) {
	repo := initSnapshotRepo(t)
	report, err := SurveyReviewStore(context.Background(), repo, StoreResetRequest{})
	if err != nil {
		t.Fatalf("survey: %v", err)
	}
	if report.RemovedFiles != 0 || len(report.InFlight) != 0 {
		t.Fatalf("clean clone report = %#v", report)
	}
	for _, entry := range report.Removable {
		if entry.Present {
			t.Fatalf("clean clone reported %q present", entry.Name)
		}
	}
	k25RequireGone(t, storeResetLshRoot(t, repo), "survey created review state: %v")
}

func TestResetReviewStoreRefusesWhileLineagesAreInFlight(t *testing.T) {
	repo := initSnapshotRepo(t)
	root := storeResetLshRoot(t, repo)
	seedStoreResetLineage(t, repo, "review-settled", StateApproved)
	seedStoreResetLineage(t, repo, "review-active", StateReviewing)
	seedStoreResetLineage(t, repo, "review-correcting", StateCorrectionRequired)

	report, err := ResetReviewStore(context.Background(), repo, StoreResetRequest{})
	var refusal *StoreResetInFlightError
	if !errors.As(err, &refusal) {
		t.Fatalf("reset with in-flight lineages = %v, want a typed refusal", err)
	}
	if len(refusal.Lineages) != 2 {
		t.Fatalf("refusal listed %#v, want both in-flight lineages", refusal.Lineages)
	}
	text := err.Error()
	for _, lineage := range []string{"review-active", "review-correcting"} {
		if !strings.Contains(text, lineage) {
			t.Fatalf("refusal does not name %q: %v", lineage, err)
		}
	}
	if strings.Contains(text, "review-settled") {
		t.Fatalf("refusal named a settled lineage: %v", err)
	}
	if !strings.Contains(text, "--include-in-flight") {
		t.Fatalf("refusal does not name the override flag: %v", err)
	}
	if report.RemovedFiles != 0 || report.RemovedBytes != 0 {
		t.Fatalf("refused reset still removed %d files", report.RemovedFiles)
	}
	// A refusal removes nothing, not even the settled lineage.
	for _, lineage := range []string{"review-settled", "review-active", "review-correcting"} {
		k25RequirePresent(t, k25LineageRecord(root, lineage), "refused reset removed %q: %v", lineage)
	}
}

// A record the reset cannot parse might be an open review, so it fails closed.
func TestResetReviewStoreUnreadableLineageCountsAsInFlight(t *testing.T) {
	repo := initSnapshotRepo(t)
	writeStoreResetFile(t, k25LineageRecord(storeResetLshRoot(t, repo), "review-damaged"), "{not json\n")

	_, err := ResetReviewStore(context.Background(), repo, StoreResetRequest{})
	var refusal *StoreResetInFlightError
	if !errors.As(err, &refusal) {
		t.Fatalf("reset over an unreadable record = %v, want a typed refusal", err)
	}
	if len(refusal.Lineages) != 1 || refusal.Lineages[0].Unreadable == "" {
		t.Fatalf("unreadable lineage = %#v, want it reported as unreadable", refusal.Lineages)
	}
}

func TestResetReviewStoreRemovesSettledLineagesWithoutAnOverride(t *testing.T) {
	repo := initSnapshotRepo(t)
	root := storeResetLshRoot(t, repo)
	seedStoreResetLineage(t, repo, "review-approved", StateApproved)
	seedStoreResetLineage(t, repo, "review-escalated", StateEscalated)
	seedStoreResetLineage(t, repo, "review-invalidated", StateInvalidated)
	writeStoreResetFile(t, filepath.Join(root, "review-transactions", "quarantine", "review-old-1", "reclaim-record.json"), "{}\n")
	writeStoreResetFile(t, filepath.Join(root, "review-transactions", "effect-markers", "v1", "marker.json"), "{}\n")
	writeStoreResetFile(t, filepath.Join(root, "candidate-views", "abc", "file.txt"), "checkout\n")

	report, err := ResetReviewStore(context.Background(), repo, StoreResetRequest{})
	if err != nil {
		t.Fatalf("reset: %v", err)
	}
	if !report.Complete {
		t.Fatalf("reset reported incomplete: %#v", report)
	}
	if report.Operation != StoreResetApplied {
		t.Fatalf("operation = %q", report.Operation)
	}
	if report.RemovedFiles <= 0 || report.RemovedBytes <= 0 {
		t.Fatalf("reset removed nothing: %#v", report)
	}
	for _, name := range []string{
		"review-transactions/v2",
		"review-transactions/quarantine",
		"review-transactions/effect-markers",
		"candidate-views",
	} {
		if entry := storeResetEntryByName(t, report.Removable, name); !entry.Removed {
			t.Fatalf("category %q was not removed: %#v", name, entry)
		}
	}
	for _, dir := range []string{
		filepath.Join(root, "review-transactions", "v2"),
		filepath.Join(root, "review-transactions", "quarantine"),
		filepath.Join(root, "candidate-views"),
	} {
		k25RequireGone(t, dir, "%s survived the reset: %v", dir)
	}
}

func TestResetReviewStoreOverrideRemovesInFlightLineages(t *testing.T) {
	repo := initSnapshotRepo(t)
	seedStoreResetLineage(t, repo, "review-active", StateReviewing)

	report, err := ResetReviewStore(context.Background(), repo, StoreResetRequest{IncludeInFlight: true})
	if err != nil {
		t.Fatalf("override reset: %v", err)
	}
	if len(report.InFlight) != 1 {
		t.Fatalf("override report still has to name what it destroyed: %#v", report.InFlight)
	}
	k25RequireGone(t, filepath.Join(storeResetLshRoot(t, repo), "review-transactions", "v2"),
		"override reset kept the in-flight lineage: %v")
}

// The pre-#2882 mirror lives inside review-transactions/, so removing that
// directory wholesale would turn reviews back on for a user who switched them
// off. The allowlist exists for this case.
func TestResetReviewStorePreservesTheKillSwitchInBothLocations(t *testing.T) {
	repo := initSnapshotRepo(t)
	current, legacy := seedStoreResetKillSwitch(t, repo)
	seedStoreResetLineage(t, repo, "review-approved", StateApproved)

	if _, err := ResetReviewStore(context.Background(), repo, StoreResetRequest{}); err != nil {
		t.Fatalf("reset: %v", err)
	}
	for _, path := range []string{current, legacy} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("reset destroyed the kill switch at %s: %v", path, err)
		}
		if !strings.Contains(string(data), `"mode":"off"`) {
			t.Fatalf("kill switch at %s changed: %s", path, data)
		}
	}
}

func TestResetReviewStorePreservesEverythingItDoesNotOwn(t *testing.T) {
	repo := initSnapshotRepo(t)
	root := storeResetLshRoot(t, repo)
	seedStoreResetLineage(t, repo, "review-approved", StateApproved)
	preserved := map[string]string{
		"sdd-runtime":      filepath.Join(root, "sdd-runtime", "v1", "some-change", "HEAD"),
		"defect-reports":   filepath.Join(root, "defect-reports", "operation-outcome-unknown-00ff.md"),
		"review-artifacts": filepath.Join(root, "review-artifacts", "issue-1107", "notes.md"),
	}
	for _, path := range preserved {
		writeStoreResetFile(t, path, "keep me\n")
	}
	unrecognized := []string{
		filepath.Join(root, "some-future-feature", "state.json"),
		filepath.Join(root, "review-transactions", "v3", "state.json"),
	}
	for _, path := range unrecognized {
		writeStoreResetFile(t, path, "{}\n")
	}

	report, err := ResetReviewStore(context.Background(), repo, StoreResetRequest{})
	if err != nil {
		t.Fatalf("reset: %v", err)
	}
	for name, path := range preserved {
		k25RequirePresent(t, path, "reset removed preserved category %q: %v", name)
		if storeResetEntryByName(t, report.Preserved, name).Reason == "" {
			t.Fatalf("preserved category %q carries no reason", name)
		}
	}
	for _, path := range unrecognized {
		k25RequirePresent(t, path, "reset removed an unrecognized path %s: %v", path)
	}
	for _, name := range []string{"some-future-feature", "review-transactions/v3"} {
		if !storeResetEntryByName(t, report.Unrecognized, name).Present {
			t.Fatalf("unrecognized path %q was not reported", name)
		}
	}
}

func TestResetReviewStoreRemovesCandidateViewWorktreeAdminDirs(t *testing.T) {
	repo := initSnapshotRepo(t)
	root := storeResetLshRoot(t, repo)
	commonDir := filepath.Dir(root)
	view := filepath.Join(root, "candidate-views", "1a09d6f9")
	admin := filepath.Join(commonDir, "worktrees", "1a09d6f9")
	writeStoreResetFile(t, filepath.Join(view, "README.md"), "checkout\n")
	writeStoreResetFile(t, filepath.Join(view, ".git"), "gitdir: "+admin+"\n")
	writeStoreResetFile(t, filepath.Join(admin, "gitdir"), filepath.Join(view, ".git")+"\n")
	foreign := filepath.Join(commonDir, "worktrees", "alans-branch", "gitdir")
	writeStoreResetFile(t, foreign, filepath.Join(repo, "..", "alans-branch", ".git")+"\n")

	if _, err := ResetReviewStore(context.Background(), repo, StoreResetRequest{}); err != nil {
		t.Fatalf("reset: %v", err)
	}
	k25RequireGone(t, view, "candidate view survived: %v")
	k25RequireGone(t, admin, "candidate view admin directory survived: %v")
	k25RequirePresent(t, foreign, "reset pruned an unrelated worktree: %v")
}

// The adapter writes candidate views read-only, and a plain RemoveAll fails on
// them.
func TestResetReviewStoreRemovesReadOnlyCandidateViews(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root ignores the permission bits this test depends on")
	}
	repo := initSnapshotRepo(t)
	view := filepath.Join(storeResetLshRoot(t, repo), "candidate-views", "read-only-view")
	writeStoreResetFile(t, filepath.Join(view, "nested", "file.txt"), "frozen\n")
	for _, dir := range []string{filepath.Join(view, "nested"), view} {
		if err := os.Chmod(dir, 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	}

	report, err := ResetReviewStore(context.Background(), repo, StoreResetRequest{})
	if err != nil {
		t.Fatalf("reset over a read-only candidate view: %v", err)
	}
	if !report.Complete {
		t.Fatalf("reset reported incomplete: %#v", report.Removable)
	}
	k25RequireGone(t, view, "read-only candidate view survived: %v")
}

func TestResetReviewStoreReportsPartialFailureHonestly(t *testing.T) {
	repo := initSnapshotRepo(t)
	root := storeResetLshRoot(t, repo)
	seedStoreResetLineage(t, repo, "review-approved", StateApproved)
	identity := filepath.Join(root, "reviews", "IDENTITY")
	writeStoreResetFile(t, identity, "{}\n")
	stubStoreResetRename(t, k25RenameFailing(k25SourceNamed("reviews"), "simulated rename failure"))

	report, err := ResetReviewStore(context.Background(), repo, StoreResetRequest{IncludeAdapterReviews: true})
	if err == nil {
		t.Fatal("a partial reset reported success")
	}
	if report.Complete {
		t.Fatalf("a partial reset reported Complete: %#v", report)
	}
	reviews := storeResetEntryByName(t, report.Removable, "reviews")
	if reviews.Removed {
		t.Fatalf("the failed category counted as removed: %#v", reviews)
	}
	if reviews.Skipped == "" || !strings.Contains(reviews.Skipped, "simulated rename failure") {
		t.Fatalf("the failed category does not carry its reason: %#v", reviews)
	}
	// Only what actually went away is counted.
	lineages := storeResetEntryByName(t, report.Removable, "review-transactions/v2")
	if !lineages.Removed || report.RemovedBytes != lineages.Bytes {
		t.Fatalf("partial reset byte accounting = %d, want %d", report.RemovedBytes, lineages.Bytes)
	}
	k25RequirePresent(t, identity, "the failed category was destroyed anyway: %v")
}

func TestResetReviewStoreLeavesNoStagingResidue(t *testing.T) {
	repo := initSnapshotRepo(t)
	seedStoreResetLineage(t, repo, "review-approved", StateApproved)
	if _, err := ResetReviewStore(context.Background(), repo, StoreResetRequest{}); err != nil {
		t.Fatalf("reset: %v", err)
	}
	k25RequireNoStagingResidue(t, storeResetLshRoot(t, repo), "reset left staging residue %q")
}

// A live review holds the shared side of the maintenance lease before it opens
// a per-lineage store. A reset that classified lineages before winning the
// exclusive lease would decide from a picture another process can still change,
// and since removal renames whole categories it could destroy a review started
// in that window while reporting none open. The lease seam serves only as a
// barrier: both a correct and an incorrect ordering pass through it, so the new
// lineage appears strictly after anything decided without the lease and
// strictly before the lease is free.
func TestResetReviewStoreClassifiesLineagesUnderTheMaintenanceLease(t *testing.T) {
	repo := initSnapshotRepo(t)
	root := storeResetLshRoot(t, repo)
	seedStoreResetLineageAt(t, root, "review-approved", StateApproved)

	shared, err := acquireMaintenanceLock(context.Background(), filepath.Join(root, "REVIEW-MAINTENANCE.lock"), maintenanceShared)
	if err != nil {
		t.Fatalf("hold the shared maintenance lease: %v", err)
	}
	held := true
	defer func() {
		if held {
			_ = shared.Release()
		}
	}()

	acquire := storeResetAcquireLease
	asked := make(chan struct{})
	stubStoreResetAcquireLease(t, func(ctx context.Context, repo string) (*MaintenanceLock, error) {
		close(asked)
		return acquire(ctx, repo)
	})

	type outcome struct {
		report StoreResetReport
		err    error
	}
	done := make(chan outcome, 1)
	go func() {
		report, err := ResetReviewStore(context.Background(), repo, StoreResetRequest{})
		done <- outcome{report, err}
	}()

	<-asked
	seedStoreResetLineageAt(t, root, "review-active", StateReviewing)
	held = false
	if err := shared.Release(); err != nil {
		t.Fatalf("release the shared maintenance lease: %v", err)
	}

	var result outcome
	select {
	case result = <-done:
	case <-time.After(60 * time.Second):
		t.Fatal("reset never returned")
	}

	var refusal *StoreResetInFlightError
	if !errors.As(result.err, &refusal) {
		t.Fatalf("reset racing a review that started before the lease = %v, want a typed refusal", result.err)
	}
	if len(refusal.Lineages) != 1 || refusal.Lineages[0].LineageID != "review-active" {
		t.Fatalf("refusal named %#v, want the lineage created inside the window", refusal.Lineages)
	}
	if result.report.RemovedFiles != 0 || result.report.RemovedBytes != 0 {
		t.Fatalf("the refused reset removed %d file(s)", result.report.RemovedFiles)
	}
	for _, lineage := range []string{"review-approved", "review-active"} {
		k25RequirePresent(t, k25LineageRecord(root, lineage), "the reset destroyed %q: %v", lineage)
	}
}

func TestResetReviewStoreReleasesTheLeaseAfterRefusing(t *testing.T) {
	repo := initSnapshotRepo(t)
	seedStoreResetLineage(t, repo, "review-active", StateReviewing)
	if _, err := ResetReviewStore(context.Background(), repo, StoreResetRequest{}); err == nil {
		t.Fatal("reset with an in-flight lineage reported success")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	lease, err := AcquireReviewMaintenanceExclusive(ctx, repo)
	if err != nil {
		t.Fatalf("the refusal kept the maintenance lease: %v", err)
	}
	if err := lease.Release(); err != nil {
		t.Fatal(err)
	}
}

// Detaching a worktree registration cannot be undone by deleting files, so a
// category that fails to move must keep both its checkout and its registration:
// the report calls it skipped, which means untouched.
func TestResetReviewStoreRestoresWorktreeAdminDirsWhenTheCategoryCannotMove(t *testing.T) {
	repo := initSnapshotRepo(t)
	view, admin := seedStoreResetCandidateView(t, repo, "1a09d6f9")
	stubStoreResetRename(t, k25RenameFailing(k25SourceNamed("candidate-views"), "simulated rename failure"))

	report, err := ResetReviewStore(context.Background(), repo, StoreResetRequest{})
	var incomplete *StoreResetIncompleteError
	if !errors.As(err, &incomplete) {
		t.Fatalf("reset over an unmovable category = %v, want a typed incomplete run", err)
	}
	entry := storeResetEntryByName(t, report.Removable, "candidate-views")
	if entry.Removed {
		t.Fatalf("the unmovable category counted as removed: %#v", entry)
	}
	if !strings.Contains(entry.Skipped, "simulated rename failure") {
		t.Fatalf("the unmovable category does not carry its reason: %#v", entry)
	}
	if strings.Contains(entry.Skipped, "could not be restored") {
		t.Fatalf("the restore itself failed: %#v", entry)
	}
	k25RequirePresent(t, filepath.Join(view, "README.md"), "the skipped candidate view lost its contents: %v")
	k25RequireGitdir(t, admin, view,
		"the skipped candidate view lost its worktree registration: %v",
		"restored gitdir = %q, want %q")
	k25RequireNoStagingResidue(t, storeResetLshRoot(t, repo), "the failed run left staging residue %q")
}

func TestResetReviewStoreRestoresWorktreeAdminDirsWhenStagingHalfSucceeds(t *testing.T) {
	repo := initSnapshotRepo(t)
	views := map[string][2]string{}
	for _, name := range []string{"view-a", "view-b"} {
		view, admin := seedStoreResetCandidateView(t, repo, name)
		views[name] = [2]string{view, admin}
	}
	stubStoreResetRename(t, k25RenameFailing(k25DestinationNamed("worktrees-view-b"), "simulated staging failure"))

	report, err := ResetReviewStore(context.Background(), repo, StoreResetRequest{})
	var incomplete *StoreResetIncompleteError
	if !errors.As(err, &incomplete) {
		t.Fatalf("reset over a half-staged category = %v, want a typed incomplete run", err)
	}
	entry := storeResetEntryByName(t, report.Removable, "candidate-views")
	if entry.Removed || !strings.Contains(entry.Skipped, "simulated staging failure") {
		t.Fatalf("the half-staged category = %#v", entry)
	}
	for name, paths := range views {
		view, admin := paths[0], paths[1]
		k25RequirePresent(t, filepath.Join(view, "README.md"), "candidate view %s lost its contents: %v", name)
		k25RequireGitdir(t, admin, view,
			"candidate view %s lost its worktree registration: %v",
			"restored gitdir for %s = %q, want %q", name)
	}
}

// When the category is skipped its admin directories have already moved into
// the staging directory that is about to be deleted, and moving one back can
// fail too. Deleting staging would then destroy the registration of a checkout
// still on disk and reported as spared: the bytes must survive and the report
// must point at them.
func TestResetReviewStoreKeepsWorktreeAdminDirsItCouldNotRestore(t *testing.T) {
	repo := initSnapshotRepo(t)
	root := storeResetLshRoot(t, repo)
	viewA, adminA := seedStoreResetCandidateView(t, repo, "view-a")
	_, adminB := seedStoreResetCandidateView(t, repo, "view-b")
	k25StubStrandingRename(t)

	report, err := ResetReviewStore(context.Background(), repo, StoreResetRequest{})
	var incomplete *StoreResetIncompleteError
	if !errors.As(err, &incomplete) {
		t.Fatalf("reset over an unrestorable registration = %v, want a typed incomplete run", err)
	}
	entry := storeResetEntryByName(t, report.Removable, "candidate-views")
	if entry.Removed || !strings.Contains(entry.Skipped, "could not be restored") {
		t.Fatalf("the skipped category does not admit the failed restore: %#v", entry)
	}
	if len(report.UnrestoredAdminDirs) != 1 {
		t.Fatalf("unrestored registrations = %#v, want exactly the one that failed", report.UnrestoredAdminDirs)
	}
	stranded := report.UnrestoredAdminDirs[0]
	if stranded.Original != adminA {
		t.Fatalf("unrestored registration names %q, want %q", stranded.Original, adminA)
	}
	if report.Residue == "" || !strings.HasPrefix(stranded.Staged, report.Residue) {
		t.Fatalf("staged registration %q is not reported under residue %q", stranded.Staged, report.Residue)
	}
	k25RequireGitdir(t, stranded.Staged, viewA,
		"the unrestored registration was destroyed with the staging directory: %v",
		"stranded gitdir = %q, want %q")
	k25RequirePresent(t, filepath.Join(adminB, "gitdir"), "the restorable registration was not put back: %v")
	k25RequirePresent(t, filepath.Join(viewA, "README.md"), "the skipped candidate view lost its contents: %v")
	if report.Complete {
		t.Fatalf("a run that stranded a registration reported Complete: %#v", report)
	}
	if prefix := filepath.Join(root, storeResetStagingPrefix); !strings.HasPrefix(report.Residue, prefix) {
		t.Fatalf("residue %q is not the staging directory under %q", report.Residue, root)
	}
}

// Keeping what could not be restored must not turn into keeping everything.
func TestResetReviewStoreStillClearsStagingAroundAnUnrestorableRegistration(t *testing.T) {
	repo := initSnapshotRepo(t)
	root := storeResetLshRoot(t, repo)
	seedStoreResetLineage(t, repo, "review-approved", StateApproved)
	seedStoreResetCandidateView(t, repo, "view-a")
	seedStoreResetCandidateView(t, repo, "view-b")
	k25StubStrandingRename(t)

	report, err := ResetReviewStore(context.Background(), repo, StoreResetRequest{})
	if err == nil {
		t.Fatal("a run that stranded a registration reported success")
	}
	k25RequireGone(t, filepath.Join(root, "review-transactions", "v2"), "the removable category survived: %v")
	entries, err := os.ReadDir(report.Residue)
	if err != nil {
		t.Fatalf("read the kept staging directory: %v", err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	if len(names) != 1 || names[0] != "worktrees-view-a" {
		t.Fatalf("staging kept %v, want only the registration that could not be restored", names)
	}
}

// Admin directories move into staging with their category, so their bytes
// belong on both sides of the subtraction; counting them on the residual side
// only once printed a negative size after a failed deletion.
func TestResetReviewStoreNeverReportsNegativeFreedBytes(t *testing.T) {
	repo := initSnapshotRepo(t)
	seedStoreResetCandidateView(t, repo, "view-a")
	stubStoreResetRemoveTree(t, func(string) error { return errors.New("simulated device failure") })

	report, err := ResetReviewStore(context.Background(), repo, StoreResetRequest{})
	var incomplete *StoreResetIncompleteError
	if !errors.As(err, &incomplete) {
		t.Fatalf("reset whose staging survived = %v, want a typed incomplete run", err)
	}
	if report.RemovedBytes < 0 {
		t.Fatalf("freed bytes = %d, want never less than nothing", report.RemovedBytes)
	}
	if report.RemovedBytes != 0 {
		t.Fatalf("freed bytes = %d, want 0: nothing left the disk", report.RemovedBytes)
	}
	if report.Residue == "" || report.Complete {
		t.Fatalf("a run whose staging survived = residue %q complete %v", report.Residue, report.Complete)
	}
}

func TestResetReviewStoreCountsWorktreeAdminBytesAsFreed(t *testing.T) {
	repo := initSnapshotRepo(t)
	view, admin := seedStoreResetCandidateView(t, repo, "view-a")
	// Measured rather than hard-coded: both sizes include the temp path.
	_, viewBytes := storeResetUsage(view)
	_, adminBytes := storeResetUsage(admin)
	if adminBytes == 0 {
		t.Fatal("the fixture registration is empty; the assertion below would prove nothing")
	}

	report, err := ResetReviewStore(context.Background(), repo, StoreResetRequest{})
	if err != nil {
		t.Fatalf("reset: %v", err)
	}
	if want := viewBytes + adminBytes; report.RemovedBytes != want {
		t.Fatalf("freed bytes = %d, want %d (candidate view %d + its registration %d)", report.RemovedBytes, want, viewBytes, adminBytes)
	}
}

// reviews/ is written by a host adapter. The exclusive lease does not cover it
// and lineage classification reads only review-transactions/v2, so a default
// run that removed it could destroy a live review while reporting none open.
func TestSurveyReviewStoreWithholdsTheAdapterReviewStore(t *testing.T) {
	repo := initSnapshotRepo(t)
	root := storeResetLshRoot(t, repo)
	writeStoreResetFile(t, filepath.Join(root, "reviews", "IDENTITY"), "{}\n")

	report, err := SurveyReviewStore(context.Background(), repo, StoreResetRequest{})
	if err != nil {
		t.Fatalf("survey: %v", err)
	}
	for _, entry := range report.Removable {
		if entry.Name == "reviews" {
			t.Fatalf("a default survey offers to remove the adapter review store: %#v", entry)
		}
	}
	withheld := storeResetEntryByName(t, report.Preserved, "reviews")
	if !withheld.Present || withheld.Files <= 0 {
		t.Fatalf("the withheld category was not measured: %#v", withheld)
	}
	if !strings.Contains(withheld.Reason, "--include-adapter-reviews") {
		t.Fatalf("the withheld category does not name its override: %q", withheld.Reason)
	}
	lease, err := maintenanceLockPathForStoreLock(filepath.Join(root, "reviews", "graph-v1", "objects", "aa"))
	if err != nil {
		t.Fatalf("resolve a lease path under the adapter review store: %v", err)
	}
	if lease != "" {
		t.Fatalf("the maintenance lease covers %q after all; the withholding reason is stale", lease)
	}
}

func TestResetReviewStoreSparesTheAdapterReviewStoreByDefault(t *testing.T) {
	repo := initSnapshotRepo(t)
	root := storeResetLshRoot(t, repo)
	seedStoreResetLineage(t, repo, "review-approved", StateApproved)
	adapterFiles := []string{
		filepath.Join(root, "reviews", "IDENTITY"),
		filepath.Join(root, "reviews", "graph-v1", "objects", "aa", "record.json"),
	}
	for _, path := range adapterFiles {
		writeStoreResetFile(t, path, "{}\n")
	}

	report, err := ResetReviewStore(context.Background(), repo, StoreResetRequest{})
	if err != nil {
		t.Fatalf("reset: %v", err)
	}
	if !report.Complete {
		t.Fatalf("sparing an opt-in category made the run incomplete: %#v", report)
	}
	for _, path := range adapterFiles {
		k25RequirePresent(t, path, "a default reset destroyed the adapter review store at %s: %v", path)
	}
	k25RequireGone(t, filepath.Join(root, "review-transactions", "v2"),
		"sparing reviews/ also spared the categories this command does cover: %v")
}

func TestResetReviewStoreRemovesTheAdapterReviewStoreWhenAsked(t *testing.T) {
	repo := initSnapshotRepo(t)
	root := storeResetLshRoot(t, repo)
	writeStoreResetFile(t, filepath.Join(root, "reviews", "IDENTITY"), "{}\n")

	report, err := ResetReviewStore(context.Background(), repo, StoreResetRequest{IncludeAdapterReviews: true})
	if err != nil {
		t.Fatalf("opted-in reset: %v", err)
	}
	if entry := storeResetEntryByName(t, report.Removable, "reviews"); !entry.Removed {
		t.Fatalf("the opted-in category was not removed: %#v", entry)
	}
	k25RequireGone(t, filepath.Join(root, "reviews"), "the opted-in category survived: %v")
}

// The refusal returns before any staging directory exists; calling it a
// reset would describe a removal that tried and failed every category.
func TestResetReviewStoreRefusalIsNotReportedAsAnAttempt(t *testing.T) {
	repo := initSnapshotRepo(t)
	seedStoreResetLineage(t, repo, "review-active", StateReviewing)

	report, err := ResetReviewStore(context.Background(), repo, StoreResetRequest{})
	var refusal *StoreResetInFlightError
	if !errors.As(err, &refusal) {
		t.Fatalf("reset with an in-flight lineage = %v, want a typed refusal", err)
	}
	if report.Operation != StoreResetPreview {
		t.Fatalf("refused run reported operation %q, want %q", report.Operation, StoreResetPreview)
	}
	for _, entry := range report.Removable {
		if entry.Skipped != "" || entry.Removed {
			t.Fatalf("a refusal reported per-category outcomes: %#v", entry)
		}
	}
}

// storeResetLockTimeout is only the context deadline of the acquisition; the
// acquisition applies the shorter maintenanceLockTimeout itself, and that is
// what a contended lease expires on.
func TestResetReviewStoreLeaseDeadlineTracksTheRealBound(t *testing.T) {
	if want := maintenanceLockTimeout + storeResetIdentitySlack; storeResetLockTimeout != want {
		t.Fatalf("storeResetLockTimeout = %s, want the real lease bound %s plus its documented identity slack %s",
			storeResetLockTimeout, maintenanceLockTimeout, storeResetIdentitySlack)
	}
	if storeResetLockTimeout <= maintenanceLockTimeout {
		t.Fatalf("storeResetLockTimeout = %s must exceed the lease bound %s, or a slow identity probe cancels an uncontended lease",
			storeResetLockTimeout, maintenanceLockTimeout)
	}

	repo := initSnapshotRepo(t)
	root := storeResetLshRoot(t, repo)
	seedStoreResetLineageAt(t, root, "review-approved", StateApproved)

	ctx, cancel := context.WithTimeout(context.Background(), storeResetLockTimeout)
	defer cancel()
	exclusive, err := acquireMaintenanceLock(ctx, filepath.Join(root, "REVIEW-MAINTENANCE.lock"), maintenanceExclusive)
	if err != nil {
		t.Fatalf("hold the exclusive maintenance lease: %v", err)
	}
	defer func() { _ = exclusive.Release() }()

	started := time.Now()
	_, err = ResetReviewStore(context.Background(), repo, StoreResetRequest{})
	elapsed := time.Since(started)
	if err == nil {
		t.Fatal("a reset that never won the lease reported success")
	}
	if elapsed >= storeResetLockTimeout {
		t.Fatalf("contended reset waited %s, so the context deadline bounded it, not the lease bound %s", elapsed, maintenanceLockTimeout)
	}
	k25RequirePresent(t, k25LineageRecord(root, "review-approved"), "a reset that never won the lease still removed state: %v")
}

// The usage counts are taken at different moments on a tree other processes
// can touch, so the difference can invert; the printed value never goes
// below zero.
func TestReviewStoreResetFreedBytesNeverGoesNegative(t *testing.T) {
	for _, tc := range []struct {
		name                   string
		staged, residual, want int64
	}{
		{"everything went away", 4096, 0, 4096},
		{"some of it survived", 4096, 1024, 3072},
		{"all of it survived", 4096, 4096, 0},
		{"more survived than was staged", 4096, 8192, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := storeResetFreedBytes(tc.staged, tc.residual); got != tc.want {
				t.Fatalf("storeResetFreedBytes(%d, %d) = %d, want %d", tc.staged, tc.residual, got, tc.want)
			}
		})
	}
}
