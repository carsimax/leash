package cli

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	rt "github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// escalatedRecoveryFixture builds a completed (not closed) review with one
// CRITICAL finding, then leaves a staged successor and a different unstaged
// workspace. It returns the repo, the predecessor record and the STATUS of the
// staged projection.
func escalatedRecoveryFixture(t *testing.T, lineage string) (string, rt.CompactRecord, ReviewTargetStatusResult) {
	t.Helper()
	repo := initReviewCLIRepo(t)
	tracked := filepath.Join(repo, "tracked.txt")
	if err := os.WriteFile(tracked, []byte("candidate\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := runLegacyFacadeStartForTest(t, []string{"--cwd", repo, "--lineage", lineage}, io.Discard); err != nil {
		t.Fatalf("legacy START: %v", err)
	}
	store, _ := rt.CompactAuthoritativeStore(context.Background(), repo, lineage)
	record, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	finding := rt.Finding{
		ID:                "R3-001",
		Lens:              "reliability",
		Location:          "tracked.txt:1",
		Severity:          "CRITICAL",
		Claim:             "observable failure",
		ProofRefs:         []string{"reproduced"},
		EvidenceClass:     rt.EvidenceDeterministic,
		CausalDisposition: rt.CausalUnknown,
	}
	record = captureCompactTestReview(t, repo, store, record, map[int][]rt.Finding{0: {finding}})
	state := record.State
	view, err := state.CompactReviewView()
	if err != nil {
		t.Fatal(err)
	}
	if err := state.CompleteReview(compactReviewInputFromView(view)); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Replace(record.Revision, "review/complete-review", state); err != nil {
		t.Fatal(err)
	}
	predecessor, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(tracked, []byte("staged successor\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runReviewCLIGit(t, repo, "add", "tracked.txt")
	if err := os.WriteFile(tracked, []byte("unstaged divergence\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := RunReviewStatus([]string{"--contract", ReviewIntegrationContractV2, "--cwd", repo, "--projection", "staged"}, &out); err != nil {
		t.Fatalf("staged STATUS: %v\n%s", err, out.String())
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, out.Bytes(), &status)
	return repo, predecessor, status
}

// escalatedRecoveryArgs are the recover arguments shared by the projection tests.
func escalatedRecoveryArgs(repo string, predecessor rt.CompactRecord, successor, reason, actor string) []string {
	return []string{
		"--cwd", repo,
		"--predecessor-lineage", predecessor.State.LineageID,
		"--expected-predecessor-revision", predecessor.Revision,
		"--successor-lineage", successor,
		"--disposition", "escalated",
		"--reason", reason,
		"--actor", actor,
	}
}

// assertSuccessorNotPersisted requires that lineage has no state file.
func assertSuccessorNotPersisted(t *testing.T, repo, lineage string) {
	t.Helper()
	store, _ := rt.CompactAuthoritativeStore(context.Background(), repo, lineage)
	if _, err := os.Stat(store.StatePath()); !os.IsNotExist(err) {
		t.Fatalf("successor %s state exists or is unreadable: %v", lineage, err)
	}
}

func TestReviewRecoverRetainsWorkspaceOverlayBaseAndScope(t *testing.T) {
	reviewEnabledHome(t)
	repo, predecessor := approvedWorkspaceOverlayRecoveryPredecessor(t, "overlay-recovery-predecessor")
	args := []string{
		"--cwd", repo,
		"--predecessor-lineage", predecessor.State.LineageID,
		"--expected-predecessor-revision", predecessor.Revision,
		"--successor-lineage", "overlay-recovery-successor",
		"--disposition", "scope_changed",
		"--reason", "scope changed",
		"--actor", "maintainer",
	}
	if err := RunReviewRecover(args, io.Discard); err == nil || !strings.Contains(err.Error(), "scope has not changed") {
		t.Fatalf("recover with unchanged scope error = %v", err)
	}
	writeReviewStartCandidate(t, repo, "new.txt", "new scope\n", 0o644)
	var out bytes.Buffer
	if err := RunReviewRecover(args, &out); err != nil {
		t.Fatalf("recover after scope change: %v\n%s", err, out.String())
	}
	_, successor := loadReviewLineage(t, repo, "overlay-recovery-successor")
	got, was := successor.State.InitialSnapshot, predecessor.State.InitialSnapshot
	if got.Kind != rt.TargetBaseWorkspaceOverlay || got.BaseTree != was.BaseTree || got.Identity == was.Identity {
		t.Fatalf("successor snapshot %+v, predecessor %+v", got, was)
	}
	if want := []string{"committed.txt", "new.txt", "tracked.txt"}; !reflect.DeepEqual(got.Paths, want) {
		t.Fatalf("successor paths = %q, want %q", got.Paths, want)
	}
}

func TestReviewRecoverAdoptsExplicitWorkspaceOverlayBase(t *testing.T) {
	reviewEnabledHome(t)
	repo, predecessor := approvedWorkspaceOverlayRecoveryPredecessor(t, "overlay-explicit-base-predecessor")
	declaredBase := strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", "HEAD"))
	declaredBaseTree := strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", declaredBase+"^{tree}"))
	args := []string{
		"--cwd", repo,
		"--predecessor-lineage", predecessor.State.LineageID,
		"--expected-predecessor-revision", predecessor.Revision,
		"--successor-lineage", "overlay-explicit-base-successor",
		"--disposition", "scope_changed",
		"--reason", "base advanced",
		"--actor", "maintainer",
		"--base-ref", declaredBase,
	}
	var out bytes.Buffer
	if err := RunReviewRecover(args, &out); err != nil {
		t.Fatalf("recover with explicit base: %v\n%s", err, out.String())
	}
	_, successor := loadReviewLineage(t, repo, "overlay-explicit-base-successor")
	got, was := successor.State.InitialSnapshot, predecessor.State.InitialSnapshot
	if got.Kind != rt.TargetBaseWorkspaceOverlay {
		t.Fatalf("successor kind = %q, want overlay", got.Kind)
	}
	if got.BaseTree != declaredBaseTree || got.BaseTree == was.BaseTree {
		t.Fatalf("successor base tree %s, declared %s, predecessor %s", got.BaseTree, declaredBaseTree, was.BaseTree)
	}
	if got.Identity == was.Identity {
		t.Fatal("successor kept the predecessor identity")
	}
}

func TestReviewRecoverSelectsAuthorizedStagedProjection(t *testing.T) {
	reviewEnabledHome(t)
	repo, predecessor, status := escalatedRecoveryFixture(t, "staged-projection-success")
	const reason, actor = "select exact staged target", "maintainer"
	args := append(escalatedRecoveryArgs(repo, predecessor, "staged-projection-successor", reason, actor),
		"--projection", "staged",
		"--maintainer-authorization", reviewRecoveryAuthorization(predecessor.State.LineageID, predecessor.Revision, status.TargetIdentity, actor, reason),
	)
	var out bytes.Buffer
	if err := RunReviewRecover(args, &out); err != nil {
		t.Fatalf("staged recover: %v\n%s", err, out.String())
	}
	var result ReviewRecoverResult
	decodeStrictReviewJSON(t, out.Bytes(), &result)
	_, successor := loadReviewLineage(t, repo, result.LineageID)
	if successor.State.InitialSnapshot.Projection != rt.ProjectionStaged || successor.State.InitialSnapshot.Identity != status.TargetIdentity {
		t.Fatalf("successor snapshot %+v, want staged %s", successor.State.InitialSnapshot, status.TargetIdentity)
	}
}

func TestReviewRecoverProjectionFailuresDoNotMutateAuthority(t *testing.T) {
	reviewEnabledHome(t)
	const reason, actor = "select exact staged target", "maintainer"
	rows := []struct {
		name       string
		projection string
		correct    bool
		wantError  string
	}{
		{"omitted projection defaults to predecessor", "", true, "projection=workspace"},
		{"wrong authorization", "staged", false, "projection=staged"},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			slug := strings.ReplaceAll(row.name, " ", "-")
			repo, predecessor, status := escalatedRecoveryFixture(t, "staged-projection-"+slug)
			successor := "failed-" + slug
			authorization := "wrong"
			if row.correct {
				authorization = reviewRecoveryAuthorization(predecessor.State.LineageID, predecessor.Revision, status.TargetIdentity, actor, reason)
			}
			args := escalatedRecoveryArgs(repo, predecessor, successor, reason, actor)
			if row.projection != "" {
				args = append(args, "--projection", row.projection)
			}
			args = append(args, "--maintainer-authorization", authorization)
			err := RunReviewRecover(args, io.Discard)
			if err == nil {
				t.Fatal("recover succeeded")
			}
			if !strings.Contains(err.Error(), row.wantError) || strings.Contains(err.Error(), repo) {
				t.Fatalf("recover error = %q, want %q and no repository path", err, row.wantError)
			}
			assertSuccessorNotPersisted(t, repo, successor)
		})
	}
}

func TestReviewRecoverRejectsStagedIndexMutationBeforePersistence(t *testing.T) {
	reviewEnabledHome(t)
	repo, predecessor, status := escalatedRecoveryFixture(t, "staged-projection-race")
	const successor, reason, actor = "staged-projection-race-successor", "select exact staged target", "maintainer"
	args := append(escalatedRecoveryArgs(repo, predecessor, successor, reason, actor),
		"--maintainer-authorization", reviewRecoveryAuthorization(predecessor.State.LineageID, predecessor.Revision, status.TargetIdentity, actor, reason),
		"--projection", "staged",
	)
	original := reviewRecoverBeforePersist
	t.Cleanup(func() { reviewRecoverBeforePersist = original })
	reviewRecoverBeforePersist = func() {
		if err := os.WriteFile(filepath.Join(repo, "tracked.txt"), []byte("raced index\n"), 0o644); err != nil {
			t.Error(err)
			return
		}
		runReviewCLIGit(t, repo, "add", "tracked.txt")
	}
	err := RunReviewRecover(args, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "repository evidence") {
		t.Fatalf("raced recover error = %v, want repository evidence", err)
	}
	assertSuccessorNotPersisted(t, repo, successor)
}

func TestReviewRecoverHelpDocumentsProjectionAndCanonicalAuthorization(t *testing.T) {
	var out bytes.Buffer
	if err := RunReviewRecover([]string{"--help"}, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"--projection", "default: predecessor projection", "lsh.review-recovery-authorization/v1", "target_identity"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("recover help lacks %q:\n%s", want, out.String())
		}
	}
}

func TestReviewRecoverReleaseScopeExpandsMergedSliceToFirstParentDiff(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	mainBranch := strings.TrimSpace(runReviewCLIGit(t, repo, "branch", "--show-current"))
	runReviewCLIGit(t, repo, "checkout", "-qb", "release-candidate")
	workflow := filepath.Join(repo, ".github", "workflows", "release.yml")
	if err := os.MkdirAll(filepath.Dir(workflow), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(workflow, []byte("name: Release\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runReviewCLIGit(t, repo, "add", ".github/workflows/release.yml")
	runReviewCLIGit(t, repo, "commit", "-qm", "release workflow")
	if err := os.WriteFile(filepath.Join(repo, "tracked.txt"), []byte("reviewed slice\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	const predecessorLineage = "release-slice-predecessor"
	if err := runLegacyFacadeStartForTest(t, []string{"--cwd", repo, "--lineage", predecessorLineage}, io.Discard); err != nil {
		t.Fatalf("legacy START: %v", err)
	}
	store, record := loadReviewLineage(t, repo, predecessorLineage)
	record = captureCompactTestReview(t, repo, store, record, nil)
	state := record.State
	view, err := state.CompactReviewView()
	if err != nil {
		t.Fatal(err)
	}
	if err := state.CompleteReview(compactReviewInputFromView(view)); err != nil {
		t.Fatal(err)
	}
	if err := state.CloseCleanReviewOnLastEvent(); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Replace(record.Revision, "review/complete-review", state); err != nil {
		t.Fatal(err)
	}
	predecessor, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}

	runReviewCLIGit(t, repo, "add", "tracked.txt")
	runReviewCLIGit(t, repo, "commit", "-qm", "reviewed slice")
	runReviewCLIGit(t, repo, "checkout", "-q", mainBranch)
	runReviewCLIGit(t, repo, "merge", "--no-ff", "-qm", "release candidate", "release-candidate")
	mergedTree := strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", "HEAD^{tree}"))
	if mergedTree != predecessor.State.CurrentSnapshot.CandidateTree {
		t.Fatalf("merged tree %s != reviewed candidate tree %s", mergedTree, predecessor.State.CurrentSnapshot.CandidateTree)
	}

	args := []string{
		"--cwd", repo,
		"--predecessor-lineage", predecessorLineage,
		"--expected-predecessor-revision", predecessor.Revision,
		"--successor-lineage", "release-scope-successor",
		"--disposition", "scope_changed",
		"--reason", "prepare complete release scope",
		"--actor", "maintainer",
		"--release-scope",
	}
	withBase := append(append([]string(nil), args...), "--base-ref", "HEAD^1")
	if err := RunReviewRecover(withBase, io.Discard); err == nil || !strings.Contains(err.Error(), "cannot be combined") {
		t.Fatalf("release scope with base ref error = %v", err)
	}
	var out bytes.Buffer
	if err := RunReviewRecover(args, &out); err != nil {
		t.Fatalf("release scope recover: %v\n%s", err, out.String())
	}
	_, successor := loadReviewLineage(t, repo, "release-scope-successor")
	snapshot := successor.State.InitialSnapshot
	firstParentTree := strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", "HEAD^1^{tree}"))
	if snapshot.Kind != rt.TargetBaseDiff || snapshot.BaseTree != firstParentTree || snapshot.CandidateTree != mergedTree {
		t.Fatalf("release successor snapshot %+v", snapshot)
	}
	if want := []string{".github/workflows/release.yml", "tracked.txt"}; !reflect.DeepEqual(snapshot.Paths, want) {
		t.Fatalf("release paths = %q, want %q", snapshot.Paths, want)
	}
	if successor.State.RiskLevel != rt.RiskHigh || len(successor.State.SelectedLenses) != 4 {
		t.Fatalf("release successor risk %q with %d lenses", successor.State.RiskLevel, len(successor.State.SelectedLenses))
	}
}
