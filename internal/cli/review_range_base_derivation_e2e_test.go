package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// k18PlainCommit writes path with contents without the start helper, stages
// it by name and commits it with message.
func k18PlainCommit(t *testing.T, repo, path, contents, message string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(repo, path), []byte(contents), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	runReviewCLIGit(t, repo, "add", path)
	runReviewCLIGit(t, repo, "commit", "-qm", message)
}

// k18TrimmedGit runs git in repo and trims its output.
func k18TrimmedGit(t *testing.T, repo string, args ...string) string {
	t.Helper()
	return strings.TrimSpace(runReviewCLIGit(t, repo, args...))
}

// k18TrunkIntegrationSplitRepo builds the #4639 layout: origin/HEAD names a
// default branch left at the base commit while two commits land on an
// integration branch, develop, where HEAD stays. The caller enables review.
func k18TrunkIntegrationSplitRepo(t *testing.T) (string, string) {
	t.Helper()
	repo := initReviewCLIRepo(t)
	defaultBranch := k18TrimmedGit(t, repo, "symbolic-ref", "--short", "HEAD")
	runReviewCLIGit(t, repo, "checkout", "-qb", "develop")
	k18PlainCommit(t, repo, "integration.md", "integration work\n", "integration work one")
	k18PlainCommit(t, repo, "integration-two.md", "integration work two\n", "integration work two")
	develop := k18TrimmedGit(t, repo, "rev-parse", "refs/heads/develop")
	runReviewCLIGit(t, repo, "update-ref", "refs/remotes/origin/"+defaultBranch, defaultBranch)
	runReviewCLIGit(t, repo, "update-ref", "refs/remotes/origin/develop", develop)
	runReviewCLIGit(t, repo, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/"+defaultBranch)
	return repo, develop
}

// k18CommitFeatureWork adds the change under review as feature.txt.
func k18CommitFeatureWork(t *testing.T, repo string) {
	t.Helper()
	k18PlainCommit(t, repo, "feature.txt", "the change under review\n", "feature work")
}

// k18RequireDerivedStart requires the selectorless STATUS to offer a
// review.start execute transition and returns it.
func k18RequireDerivedStart(t *testing.T, repo, failure string) ReviewTargetStatusResult {
	t.Helper()
	status := derivedRangeTerminalStatus(t, repo)
	if status.NextTransition == nil || status.NextTransition.Execute == nil || status.NextTransition.Execute.Operation != "review.start" {
		t.Fatalf("%s: %s", failure, k18JSON(status.NextTransition))
	}
	return status
}

// k18StartArguments maps the offered START arguments by name.
func k18StartArguments(t *testing.T, status ReviewTargetStatusResult) map[string]string {
	t.Helper()
	execute := status.NextTransition.Execute
	arguments, err := reviewTransitionArgumentMap(execute.Arguments, execute.Operation)
	if err != nil {
		t.Fatalf("START argument map: %v", err)
	}
	return arguments
}

// TestNextTransitionCommittedRangeBasePrefersBranchUpstream checks that a
// feature branch tracking develop derives its range from develop (#4639).
func TestNextTransitionCommittedRangeBasePrefersBranchUpstream(t *testing.T) {
	reviewEnabledHome(t)
	repo, develop := k18TrunkIntegrationSplitRepo(t)
	runReviewCLIGit(t, repo, "checkout", "-qb", "feature")
	k18CommitFeatureWork(t, repo)
	runReviewCLIGit(t, repo, "config", "remote.origin.fetch", "+refs/heads/*:refs/remotes/origin/*")
	runReviewCLIGit(t, repo, "config", "branch.feature.remote", "origin")
	runReviewCLIGit(t, repo, "config", "branch.feature.merge", "refs/heads/develop")

	status := k18RequireDerivedStart(t, repo, "no derived committed-range START for the tracked feature branch")
	if got := k18StartArguments(t, status)["base-ref"]; got != develop {
		t.Fatalf("derived START base-ref = %s, want the merge-base with the branch's upstream (integration tip %s); a base on the stale default branch spans unrelated merged work (issue #4639)", got, develop)
	}
}

// TestNextTransitionCommittedRangeBaseRetainsDefaultBranchForLevelUpstream
// checks that a branch level with its upstream still gets an executable START
// from the default-branch derivation (#4412).
func TestNextTransitionCommittedRangeBaseRetainsDefaultBranchForLevelUpstream(t *testing.T) {
	reviewEnabledHome(t)
	repo, _ := k18TrunkIntegrationSplitRepo(t)
	runReviewCLIGit(t, repo, "checkout", "-qb", "feature")
	k18CommitFeatureWork(t, repo)
	feature := k18TrimmedGit(t, repo, "rev-parse", "refs/heads/feature")
	runReviewCLIGit(t, repo, "update-ref", "refs/remotes/origin/feature", feature)
	runReviewCLIGit(t, repo, "config", "branch.feature.remote", "origin")
	runReviewCLIGit(t, repo, "config", "branch.feature.merge", "refs/heads/feature")

	status := k18RequireDerivedStart(t, repo, "level-upstream branch lost the derived committed-range START (must not regress #4412)")
	if k18StartArguments(t, status)["base-ref"] == "" {
		t.Fatalf("derived START carries no base-ref: %s", k18JSON(status.NextTransition))
	}
}

// TestNextTransitionCommittedRangeBaseCrissCrossUpstreamKeepsDefaultBranch
// checks that an upstream with several merge-bases leaves the default-branch
// derivation in charge.
func TestNextTransitionCommittedRangeBaseCrissCrossUpstreamKeepsDefaultBranch(t *testing.T) {
	reviewEnabledHome(t)
	repo, _ := k18TrunkIntegrationSplitRepo(t)
	runReviewCLIGit(t, repo, "checkout", "-qb", "side")
	k18PlainCommit(t, repo, "side.txt", "side\n", "side work")
	runReviewCLIGit(t, repo, "checkout", "develop")
	k18PlainCommit(t, repo, "develop-side.txt", "develop side\n", "develop side work")
	preMerge := k18TrimmedGit(t, repo, "rev-parse", "develop")
	runReviewCLIGit(t, repo, "merge", "--no-ff", "-qm", "merge side into develop", "side")
	runReviewCLIGit(t, repo, "checkout", "side")
	runReviewCLIGit(t, repo, "merge", "--no-ff", "-qm", "merge pre-merge develop into side", preMerge)
	runReviewCLIGit(t, repo, "checkout", "-B", "feature", "side")
	k18CommitFeatureWork(t, repo)

	bases := k18TrimmedGit(t, repo, "merge-base", "--all", "HEAD", "develop")
	if len(strings.Split(bases, "\n")) != 2 {
		t.Fatalf("fixture is not criss-cross: merge-base --all returned %q", bases)
	}
	runReviewCLIGit(t, repo, "config", "remote.origin.fetch", "+refs/heads/*:refs/remotes/origin/*")
	runReviewCLIGit(t, repo, "update-ref", "refs/remotes/origin/develop", "develop")
	runReviewCLIGit(t, repo, "config", "branch.feature.remote", "origin")
	runReviewCLIGit(t, repo, "config", "branch.feature.merge", "refs/heads/develop")

	k18RequireDerivedStart(t, repo, "criss-cross upstream lost the derived committed-range START (must keep the default-branch derivation)")
}

// TestNextTransitionCommittedRangeBaseStaleFork covers a fork whose own
// default branch is stale: the upstream fork point wins only when it is in
// HEAD's history and subsumes the origin range.
func TestNextTransitionCommittedRangeBaseStaleFork(t *testing.T) {
	const (
		originRef   = "refs/remotes/origin/main"
		upstreamRef = "refs/remotes/upstream/main"
	)
	rows := []string{
		"fresh_upstream",
		"shorter_incomparable_range",
		"upstream_not_in_head",
		"reverted_upstream_format",
		"chained_tips",
		"incomparable_tips",
	}
	for _, name := range rows {
		t.Run(name, func(t *testing.T) {
			reviewEnabledHome(t)
			repo := initReviewCLIRepo(t)
			runReviewCLIGit(t, repo, "branch", "-M", "main")
			commit := func(file, contents string) {
				t.Helper()
				writeReviewStartCandidate(t, repo, file, contents, 0o644)
				runReviewCLIGit(t, repo, "add", file)
				runReviewCLIGit(t, repo, "commit", "-qm", file)
			}
			rev := func(ref string) string {
				t.Helper()
				return k18TrimmedGit(t, repo, "rev-parse", ref)
			}

			if name == "reverted_upstream_format" {
				commit("format.txt", "base\n")
			}
			root := rev("HEAD")
			if name == "shorter_incomparable_range" {
				commit("fork-default.txt", "fork-only default work\n")
			}
			origin := rev("HEAD")

			runReviewCLIGit(t, repo, "remote", "add", "origin", "origin.git")
			runReviewCLIGit(t, repo, "remote", "add", "upstream", "upstream.git")
			runReviewCLIGit(t, repo, "update-ref", originRef, origin)
			runReviewCLIGit(t, repo, "symbolic-ref", "refs/remotes/origin/HEAD", originRef)

			runReviewCLIGit(t, repo, "switch", "-qc", "upstream-default", root)
			for i := 1; i <= 12; i++ {
				commit("upstream.txt", "upstream change "+strconv.Itoa(i)+"\n")
			}
			switch name {
			case "reverted_upstream_format":
				commit("tracked.txt", "    base\n")
				commit("format.txt", "    base\n")
			case "chained_tips":
				commit("tracked.txt", "    base\n")
				runReviewCLIGit(t, repo, "remote", "add", "mirror", "mirror.git")
				runReviewCLIGit(t, repo, "update-ref", "refs/remotes/mirror/main", "HEAD")
				commit("tracked.txt", "base\n")
			case "incomparable_tips":
				commit("upstream-extra.txt", "extra upstream path\n")
			}
			upstream := rev("HEAD")
			runReviewCLIGit(t, repo, "update-ref", upstreamRef, upstream)

			runReviewCLIGit(t, repo, "switch", "-qc", "feature", "--no-track", upstreamRef)
			if name == "chained_tips" {
				commit("tracked.txt", "base\nthe change under review\n")
			} else {
				commit("feature.txt", "the change under review\n")
			}

			want := upstream
			switch name {
			case "shorter_incomparable_range":
				runReviewCLIGit(t, repo, "merge", "--no-ff", "-qm", "merge fork default", origin)
				if got := k18TrimmedGit(t, repo, "merge-base", origin, upstream); got != root {
					t.Fatalf("fixture merge-base = %s, want common root %s", got, root)
				}
				upstreamCount := len(strings.Fields(runReviewCLIGit(t, repo, "rev-list", upstream+"..HEAD")))
				originCount := len(strings.Fields(runReviewCLIGit(t, repo, "rev-list", origin+"..HEAD")))
				if upstreamCount >= originCount {
					t.Fatalf("fixture upstream has %d commits to review, want fewer than origin's %d", upstreamCount, originCount)
				}
				want = origin
			case "upstream_not_in_head":
				runReviewCLIGit(t, repo, "switch", "-q", "upstream-default")
				commit("upstream.txt", "upstream moved after the fork point\n")
				runReviewCLIGit(t, repo, "update-ref", upstreamRef, "HEAD")
				runReviewCLIGit(t, repo, "switch", "-q", "feature")
				want = origin
			case "reverted_upstream_format":
				runReviewCLIGit(t, repo, "revert", "--no-commit", origin+".."+upstream)
				runReviewCLIGit(t, repo, "commit", "-qm", "revert upstream changes")
			case "incomparable_tips":
				mirror := "mirror　copy"
				runReviewCLIGit(t, repo, "switch", "-qc", "mirror-default", origin)
				commit("mirror.txt", "independent mirror path\n")
				runReviewCLIGit(t, repo, "remote", "add", mirror, "mirror.git")
				runReviewCLIGit(t, repo, "update-ref", "refs/remotes/"+mirror+"/main", "HEAD")
				runReviewCLIGit(t, repo, "switch", "-q", "feature")
				runReviewCLIGit(t, repo, "merge", "--no-ff", "-qm", "merge mirror default", "mirror-default")
				want = origin
			}

			runReviewCLIGit(t, repo, "update-ref", "refs/remotes/origin/feature", "HEAD")
			runReviewCLIGit(t, repo, "branch", "--set-upstream-to=origin/feature")

			status := k18RequireDerivedStart(t, repo, "selectorless STATUS did not offer START")
			if value := startTransitionArgumentValue(t, status, "committed-only"); value != "true" {
				t.Errorf("offered START committed-only = %s, want true", value)
			}
			if got := startTransitionArgumentValue(t, status, "base-ref"); got != want {
				t.Errorf("offered START base-ref = %s, want %s (origin %s, upstream fork point %s)", got, want, origin, upstream)
			}
			if name == "reverted_upstream_format" {
				wantPaths := []string{"feature.txt", "format.txt", "tracked.txt", "upstream.txt"}
				if !slices.Equal(status.Projection.Paths, wantPaths) {
					t.Errorf("reverted upstream paths = %v, want %v", status.Projection.Paths, wantPaths)
				}
			}
			if name == "fresh_upstream" {
				explicit := negotiatedStartStatusForContract(t, repo, ReviewIntegrationContractV2, "--base-ref", originRef, "--committed-only")
				wantTree := rev(originRef + "^{tree}")
				if got := startTransitionArgumentValue(t, explicit, "base-ref"); got != wantTree {
					t.Errorf("explicit START base-ref = %s, want the selected tree %s", got, wantTree)
				}
			}
		})
	}
}
