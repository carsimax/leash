package cli

import (
	"strings"
	"testing"
)

// committedRangeReviewRepo has one commit above origin/main and a clean
// workspace.
func committedRangeReviewRepo(t *testing.T) string {
	t.Helper()
	repo := initReviewCLIRepo(t)
	k13BareOrigin(t, repo)
	writeReviewStartCandidate(t, repo, "tracked.txt", "base\ncommitted\n", 0o644)
	runReviewCLIGit(t, repo, "add", "tracked.txt")
	runReviewCLIGit(t, repo, "commit", "-qm", "committed candidate")
	return repo
}

// crissCrossReviewRepo has HEAD (branch x) and origin/main (branch y) merged
// into each other, so they share two merge bases.
func crissCrossReviewRepo(t *testing.T) string {
	t.Helper()
	repo := initReviewCLIRepo(t)
	base := k13Git(t, repo, "rev-parse", "HEAD")

	runReviewCLIGit(t, repo, "checkout", "-q", "-b", "x")
	writeReviewStartCandidate(t, repo, "x.txt", "x\n", 0o644)
	runReviewCLIGit(t, repo, "add", "x.txt")
	runReviewCLIGit(t, repo, "commit", "-qm", "x")
	xCommit := k13Git(t, repo, "rev-parse", "HEAD")

	runReviewCLIGit(t, repo, "checkout", "-q", "-b", "y", base)
	writeReviewStartCandidate(t, repo, "y.txt", "y\n", 0o644)
	runReviewCLIGit(t, repo, "add", "y.txt")
	runReviewCLIGit(t, repo, "commit", "-qm", "y")
	yCommit := k13Git(t, repo, "rev-parse", "HEAD")

	runReviewCLIGit(t, repo, "checkout", "-q", "x")
	runReviewCLIGit(t, repo, "merge", "-q", "--no-ff", "-m", "merge y into x", yCommit)
	runReviewCLIGit(t, repo, "checkout", "-q", "y")
	runReviewCLIGit(t, repo, "merge", "-q", "--no-ff", "-m", "merge x into y", xCommit)

	origin := t.TempDir()
	runReviewCLIGit(t, origin, "init", "--bare", "-q")
	runReviewCLIGit(t, repo, "remote", "add", "origin", origin)
	runReviewCLIGit(t, repo, "push", "-q", "origin", "y:refs/heads/main")
	runReviewCLIGit(t, repo, "fetch", "-q", "origin")
	runReviewCLIGit(t, repo, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	runReviewCLIGit(t, repo, "checkout", "-q", "x")

	if bases := strings.Fields(runReviewCLIGit(t, repo, "merge-base", "--all", "HEAD", "refs/remotes/origin/main")); len(bases) != 2 {
		t.Fatalf("criss-cross fixture has merge bases %v, want 2", bases)
	}
	return repo
}

// k13AgentStatus runs negotiated STATUS for the claude-code agent with extra
// selectors; it must succeed. It returns the decoded status and raw output.
func k13AgentStatus(t *testing.T, repo string, extra ...string) (ReviewTargetStatusResult, []byte) {
	t.Helper()
	args := append([]string{"status", "--cwd", repo, "--contract", ReviewIntegrationContractV2, "--agent", "claude-code", "--next-transition"}, extra...)
	output, err := k13RunStatus(args...)
	if err != nil {
		t.Fatalf("agent STATUS: %v\n%s", err, output)
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, output, &status)
	return status, output
}

// Issue #4924: an explicit commit id is echoed verbatim in START; an explicit
// symbolic ref falls back to the frozen base tree.
func TestNegotiatedStatusExplicitBaseRefPreservesCommitForStart(t *testing.T) {
	reviewEnabledHome(t)
	repo := committedRangeReviewRepo(t)
	baseCommit := k13Git(t, repo, "rev-parse", "refs/remotes/origin/main")
	baseTree := k13Git(t, repo, "rev-parse", baseCommit+"^{tree}")
	if baseCommit == baseTree {
		t.Fatal("fixture commit and tree must differ")
	}

	cases := []struct{ name, baseRef, want string }{
		{"explicit commit id is echoed verbatim", baseCommit, baseCommit},
		{"explicit symbolic ref keeps the frozen base tree", "origin/main", baseTree},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, _ := k13AgentStatus(t, repo, "--base-ref", tc.baseRef, "--committed-only")
			if status.Projection.BaseTree != baseTree {
				t.Fatalf("projection base tree = %q, want %q", status.Projection.BaseTree, baseTree)
			}
			if status.NextTransition == nil || status.NextTransition.Execute == nil || status.NextTransition.Execute.Operation != "review.start" {
				t.Fatalf("next transition = %#v, want review.start", status.NextTransition)
			}
			execute := status.NextTransition.Execute
			arguments, err := reviewTransitionArgumentMap(execute.Arguments, execute.Operation)
			if err != nil {
				t.Fatalf("argument map: %v", err)
			}
			if arguments["base-ref"] != tc.want {
				t.Fatalf("base-ref = %q, want %q", arguments["base-ref"], tc.want)
			}
			if arguments["committed-only"] != "true" {
				t.Fatalf("committed-only = %q, want true", arguments["committed-only"])
			}
		})
	}
}

func TestNegotiatedStatusDerivedCommittedRangePayloadValidatesAgainstPublishedSchema(t *testing.T) {
	reviewEnabledHome(t)
	repo := committedRangeReviewRepo(t)
	expectedBase := k13Git(t, repo, "merge-base", "HEAD", "refs/remotes/origin/main")

	status, output := k13AgentStatus(t, repo)
	if status.Projection.Kind != "base-diff" || len(status.Projection.Paths) == 0 {
		t.Fatalf("projection = %#v, want the effective committed range", status.Projection)
	}
	next := status.NextTransition
	if next == nil || next.Kind != reviewNextTransitionExecute || next.ReasonCode != "fresh_target_ready" || next.Execute == nil {
		t.Fatalf("next transition = %#v, want execute/fresh_target_ready", next)
	}
	arguments, err := reviewTransitionArgumentMap(next.Execute.Arguments, next.Execute.Operation)
	if err != nil {
		t.Fatalf("argument map: %v", err)
	}
	if arguments["target"] != status.TargetIdentity || next.Execute.Binding.TargetIdentity != status.TargetIdentity {
		t.Fatalf("target = %q, binding = %q, want %q", arguments["target"], next.Execute.Binding.TargetIdentity, status.TargetIdentity)
	}
	if arguments["base-ref"] != expectedBase {
		t.Fatalf("base-ref = %q, want merge base %q", arguments["base-ref"], expectedBase)
	}
	if arguments["committed-only"] != "true" {
		t.Fatalf("committed-only = %q, want true", arguments["committed-only"])
	}
	if arguments["base-ref"] == status.Projection.BaseTree {
		t.Fatalf("base-ref %q is the base tree, not the commit", arguments["base-ref"])
	}
	validatePublishedReviewSchema(t, compileWholeNativeStatusSchema(t, "status-v9.schema.json"), output)
}

func TestNegotiatedStatusAmbiguousCommittedRangeFallsBackToCollect(t *testing.T) {
	cases := []struct {
		name    string
		arrange func(*testing.T) string
	}{
		{"no origin/HEAD", initReviewCLIRepo},
		{"empty committed range", func(t *testing.T) string {
			repo := initReviewCLIRepo(t)
			k13BareOrigin(t, repo)
			return repo
		}},
		{"origin/HEAD names a missing branch", func(t *testing.T) string {
			repo := initReviewCLIRepo(t)
			runReviewCLIGit(t, repo, "remote", "add", "origin", t.TempDir())
			runReviewCLIGit(t, repo, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/does-not-exist")
			return repo
		}},
		{"criss-cross merge bases", crissCrossReviewRepo},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reviewEnabledHome(t)
			repo := tc.arrange(t)
			status, output := k13AgentStatus(t, repo)
			next := status.NextTransition
			if next == nil || next.Kind != reviewNextTransitionCollect || next.ReasonCode != "empty_candidate_base_ref_required" {
				t.Fatalf("next transition = %#v, want collect/empty_candidate_base_ref_required", next)
			}
			if next.Execute != nil {
				t.Fatalf("ambiguous range still offers a command: %#v", next.Execute)
			}
			validatePublishedReviewSchema(t, compileWholeNativeStatusSchema(t, "status-v9.schema.json"), output)
		})
	}
}
