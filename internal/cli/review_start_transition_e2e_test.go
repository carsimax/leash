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

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// Expected START transition argument names per target shape.
var (
	startTransitionWorkspaceNames = []string{"cwd", "contract", "target", "target-evidence", "projection", "lineage", "consent"}
	startTransitionBaseDiffNames  = []string{"cwd", "contract", "target", "target-evidence", "projection", "base-ref", "committed-only", "lineage", "consent"}
	startTransitionOverlayNames   = []string{"cwd", "contract", "target", "target-evidence", "projection", "base-ref", "workspace-overlay", "lineage", "consent"}
)

var zeroSHA256Target = "sha256:" + strings.Repeat("0", 64)

func negotiatedStartStatus(t *testing.T, repo string, selectors ...string) ReviewTargetStatusResult {
	t.Helper()
	return negotiatedStartStatusForContract(t, repo, ReviewIntegrationContractV2, selectors...)
}

// assertStartTransition checks the argument names, the target precondition
// and the absence of an unsupported base-tree argument.
func assertStartTransition(t *testing.T, status ReviewTargetStatusResult, names []string) {
	t.Helper()
	execution := status.NextTransition.Execute
	got := make([]string, 0, len(execution.Arguments))
	for _, argument := range execution.Arguments {
		if argument.Name == "base-tree" {
			t.Fatal("START transition emitted unsupported base-tree")
		}
		got = append(got, argument.Name)
	}
	if !reflect.DeepEqual(got, names) {
		t.Fatalf("START transition arguments = %v, want %v", got, names)
	}
	want := []ReviewTransitionArgument{{Name: "target_identity", Value: status.TargetIdentity}}
	if !reflect.DeepEqual(execution.Preconditions, want) {
		t.Fatalf("START transition preconditions = %#v, want %#v", execution.Preconditions, want)
	}
}

func TestNegotiatedStatusStartLineageSelection(t *testing.T) {
	cases := []struct {
		name      string
		lineage   string
		successor string
		wantExact bool
	}{
		{name: "explicit free lineage", lineage: "status-start-free", wantExact: true},
		{name: "free recovery successor", lineage: "status-start-predecessor", successor: "status-start-successor", wantExact: true},
		{name: "no explicit lineage"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reviewEnabledHome(t)
			repo := initReviewCLIRepo(t)
			writeReviewStartCandidate(t, repo, "tracked.txt", "candidate\n", 0o644)
			var selectors []string
			if tc.lineage != "" {
				selectors = append(selectors, "--lineage", tc.lineage)
			}
			if tc.successor != "" {
				selectors = append(selectors, "--recovery-successor-lineage", tc.successor)
			}
			status := negotiatedStartStatus(t, repo, selectors...)
			got := startTransitionArgumentValue(t, status, "lineage")
			derived, err := reviewAtomicStartLineage(t.Context(), repo, status.TargetIdentity)
			if err != nil {
				t.Fatalf("derive lineage: %v", err)
			}
			want := derived
			if tc.wantExact {
				want = tc.lineage
				if tc.successor != "" {
					want = tc.successor
				}
			}
			if got != want || status.NextTransition.Execute.Binding.LineageID != want {
				t.Fatalf("transition lineage = %q, binding = %q, want %q", got, status.NextTransition.Execute.Binding.LineageID, want)
			}
			started := executeStartTransition(t, repo, status)
			if started.LineageID != want || negotiatedStartTarget(started) != status.TargetIdentity {
				t.Fatalf("started lineage %q target %q, want %q / %q", started.LineageID, negotiatedStartTarget(started), want, status.TargetIdentity)
			}
		})
	}
}

func TestStatusStartTransitionPreservesFrozenTarget(t *testing.T) {
	reviewEnabledHome(t)

	t.Run("workspace and explicit lineage", func(t *testing.T) {
		repo := initReviewCLIRepo(t)
		writeReviewStartCandidate(t, repo, "tracked.txt", "workspace\n", 0o644)
		status := negotiatedStartStatus(t, repo, "--lineage", "status-start-workspace")
		assertStartTransition(t, status, startTransitionWorkspaceNames)
		started := executeStartTransition(t, repo, status)
		if negotiatedStartTarget(started) != status.TargetIdentity || started.LineageID != "status-start-workspace" {
			t.Fatalf("started = %q/%q", negotiatedStartTarget(started), started.LineageID)
		}
	})

	t.Run("symbolic base movement", func(t *testing.T) {
		repo := initReviewCLIRepo(t)
		runReviewCLIGit(t, repo, "branch", "moving-base", "HEAD")
		writeReviewStartCandidate(t, repo, "tracked.txt", "committed\n", 0o644)
		runReviewCLIGit(t, repo, "add", "tracked.txt")
		runReviewCLIGit(t, repo, "commit", "-qm", "candidate")
		status := negotiatedStartStatus(t, repo, "--base-ref", "moving-base", "--committed-only")
		assertStartTransition(t, status, startTransitionBaseDiffNames)
		if value := startTransitionArgumentValue(t, status, "committed-only"); value != "true" {
			t.Fatalf("committed-only = %q", value)
		}
		if value := startTransitionArgumentValue(t, status, "base-ref"); value != status.Projection.BaseTree {
			t.Fatalf("base-ref = %q, want frozen tree %q", value, status.Projection.BaseTree)
		}
		runReviewCLIGit(t, repo, "update-ref", "refs/heads/moving-base", "HEAD")
		started := executeStartTransition(t, repo, status)
		if negotiatedStartTarget(started) != status.TargetIdentity {
			t.Fatalf("started target %q, want %q", negotiatedStartTarget(started), status.TargetIdentity)
		}
	})

	t.Run("workspace overlay", func(t *testing.T) {
		repo := initReviewCLIRepo(t)
		base := strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", "HEAD^{tree}"))
		writeReviewStartCandidate(t, repo, "committed.txt", "committed\n", 0o644)
		runReviewCLIGit(t, repo, "add", "committed.txt")
		runReviewCLIGit(t, repo, "commit", "-qm", "candidate")
		writeReviewStartCandidate(t, repo, "tracked.txt", "overlay\n", 0o644)
		status := negotiatedStartStatus(t, repo, "--base-tree", base, "--workspace-overlay")
		assertStartTransition(t, status, startTransitionOverlayNames)
		started := executeStartTransition(t, repo, status)
		if started.TargetIdentity != status.TargetIdentity || started.TargetMode != reviewtransaction.TargetBaseWorkspaceOverlay {
			t.Fatalf("started target %q mode %q", started.TargetIdentity, started.TargetMode)
		}
	})

	t.Run("staged unborn", func(t *testing.T) {
		repo := t.TempDir()
		runReviewCLIGit(t, repo, "init", "-q")
		runReviewCLIGit(t, repo, "config", "user.email", "test@example.com")
		runReviewCLIGit(t, repo, "config", "user.name", "Test")
		writeReviewStartCandidate(t, repo, "first.txt", "first\n", 0o644)
		runReviewCLIGit(t, repo, "add", "first.txt")
		status := negotiatedStartStatus(t, repo, "--projection", "staged")
		assertStartTransition(t, status, startTransitionWorkspaceNames)
		started := executeStartTransition(t, repo, status)
		if negotiatedStartTarget(started) != status.TargetIdentity || started.Projection != reviewtransaction.ProjectionStaged {
			t.Fatalf("started target %q projection %q", negotiatedStartTarget(started), started.Projection)
		}
	})
}

func TestNegotiatedStatusStartReplayCanonicalBaseDiffStaged(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "tracked.txt", "committed\n", 0o644)
	runReviewCLIGit(t, repo, "add", "tracked.txt")
	runReviewCLIGit(t, repo, "commit", "-qm", "candidate")

	status := negotiatedStartStatus(t, repo, "--base-ref", "HEAD~1", "--committed-only", "--projection", "staged")
	if status.Projection.Projection != reviewtransaction.ProjectionWorkspace {
		t.Fatalf("committed-only projection = %q, want workspace", status.Projection.Projection)
	}
	assertStartTransition(t, status, startTransitionBaseDiffNames)
	if value := startTransitionArgumentValue(t, status, "projection"); value != string(reviewtransaction.ProjectionWorkspace) {
		t.Fatalf("projection argument = %q", value)
	}
	started := executeStartTransition(t, repo, status)
	if negotiatedStartTarget(started) != status.TargetIdentity {
		t.Fatalf("started target %q, want %q", negotiatedStartTarget(started), status.TargetIdentity)
	}
}

func TestNegotiatedStatusInterpretsCommittedOnlyValue(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	contracted := []string{"--contract", ReviewIntegrationContractV2, "--next-transition", "--cwd", repo}
	with := func(extra ...string) []string {
		return append(append([]string(nil), contracted...), extra...)
	}

	cases := []struct {
		name string
		args []string
		want string
	}{
		{name: "true without base", args: with("--committed-only"), want: "--committed-only requires --base-ref"},
		{name: "false without base", args: with("--committed-only=false")},
		{name: "false without contract", args: []string{"--cwd", repo, "--committed-only=false"}, want: reviewStatusTargetSelectorsRequireContractReason},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := RunReviewStatus(tc.args, io.Discard)
			if tc.want == "" {
				if err != nil {
					t.Fatalf("STATUS failed: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("STATUS error = %v, want %q", err, tc.want)
			}
		})
	}

	t.Run("omitted with base preserves compatibility", func(t *testing.T) {
		if err := RunReviewStatus(with("--base-ref", "HEAD"), io.Discard); err != nil {
			t.Fatalf("STATUS failed: %v", err)
		}
	})

	t.Run("false with base refuses like START", func(t *testing.T) {
		if err := RunReviewStatus(with("--base-ref", "HEAD", "--committed-only=false"), io.Discard); err == nil {
			t.Fatal("STATUS accepted --committed-only=false with --base-ref")
		}
		err := RunReviewFacadeStart([]string{
			"--contract", ReviewIntegrationContractV2, "--cwd", repo, "--target", zeroSHA256Target,
			"--projection", "workspace", "--base-ref", "HEAD", "--committed-only=false",
		}, io.Discard)
		if err == nil {
			t.Fatal("START accepted --committed-only=false with --base-ref")
		}
	})
}

func TestNegotiatedV2FreshStatusIncludesExactConsentRelay(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "scripts/deploy.sh", "echo deploy\n", 0o644)

	status := negotiatedStartStatusForContract(t, repo, ReviewIntegrationContractV2, "--lineage", "status-v2-consent-relay")
	assertStartTransition(t, status, startTransitionWorkspaceNames)
	execution := status.NextTransition.Execute
	wantConsent := ReviewTransitionArgument{Name: "consent", Value: "relay", Token: "--consent=relay"}
	if last := execution.Arguments[len(execution.Arguments)-1]; last != wantConsent {
		t.Fatalf("last argument = %#v, want %#v", last, wantConsent)
	}
	wantCommand := "lsh review start " + reviewTransitionShellWord("--cwd="+repo) +
		" --contract=lsh.review-integration/v2" +
		" --target=" + status.TargetIdentity +
		" --target-evidence=" + reviewStatusTargetEvidenceToken(status) +
		" --projection=workspace" +
		" --lineage=status-v2-consent-relay" +
		" --consent=relay"
	if execution.Command != wantCommand {
		t.Fatalf("command = %q\nwant      %q", execution.Command, wantCommand)
	}
	if err := status.Validate(); err != nil {
		t.Fatalf("validate status: %v", err)
	}

	invalid := status
	next := *status.NextTransition
	invalidExecution := *next.Execute
	invalidExecution.Arguments = append([]ReviewTransitionArgument(nil), execution.Arguments[:len(execution.Arguments)-1]...)
	next.Execute = &invalidExecution
	invalid.NextTransition = &next
	if err := invalid.Validate(); err == nil {
		t.Fatal("status without the consent relay argument validated")
	}
}

func TestNegotiatedStartRejectsIncompleteBindingsWithoutAuthority(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "tracked.txt", "candidate\n", 0o644)
	status := negotiatedStartStatus(t, repo)

	v0 := "--contract=lsh.review-integration/v2"
	v1 := "--cwd=" + repo
	v2 := "--target=" + status.TargetIdentity
	v3 := "--projection=workspace"
	v4 := "--lineage=invalid-start-binding"
	valid := []string{v0, v1, v2, v3, v4}
	other := zeroSHA256Target
	plus := func(extra ...string) []string {
		return append(append([]string(nil), valid...), extra...)
	}

	cases := []struct {
		name string
		args []string
		want string
	}{
		{name: "missing target", args: []string{v0, v1, v3, v4}},
		{name: "missing contract", args: []string{v1, v2, v3, v4}},
		{name: "missing projection", args: []string{v0, v1, v2, v4}},
		{name: "mixed contract aliases", args: append([]string{"-contract=unsupported"}, valid...), want: "repeats --contract"},
		{name: "mixed target aliases", args: plus("-target=" + other), want: "repeats --target"},
		{name: "mixed projection aliases", args: plus("-projection=staged"), want: "repeats --projection"},
		{name: "mixed lineage aliases", args: plus("-lineage=other-lineage"), want: "repeats --lineage"},
		{name: "mixed base-ref aliases", args: plus("--base-ref=HEAD", "-base-ref=HEAD^"), want: "repeats --base-ref"},
		{name: "mixed committed-only aliases", args: plus("--committed-only=true", "-committed-only=false"), want: "repeats --committed-only"},
		{name: "mixed workspace-overlay aliases", args: plus("--workspace-overlay=true", "-workspace-overlay=false"), want: "repeats --workspace-overlay"},
		{name: "malformed target", args: []string{v0, v1, "--target=not-a-target", v3, v4}},
		{name: "malformed lineage", args: []string{v0, v1, v2, v3, "--lineage=Not_Canonical"}},
		{name: "mismatched target", args: []string{v0, v1, "--target=" + other, v3, v4}},
		{name: "partial base diff", args: plus("--base-ref=HEAD")},
		{name: "partial overlay", args: plus("--workspace-overlay")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := RunReviewFacadeStart(tc.args, io.Discard)
			if err == nil {
				t.Fatalf("START accepted %v", tc.args)
			}
			if tc.want != "" && !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("START error = %v, want %q", err, tc.want)
			}
			assertNoReviewAuthority(t, repo)
		})
	}

	t.Run("failure envelope preserves lineage", func(t *testing.T) {
		var output bytes.Buffer
		args := append(append([]string{"start"}, valid...), "-target="+other)
		if err := RunReview(args, &output); err == nil {
			t.Fatalf("START accepted %v", args)
		}
		failure := decodeReviewIntegrationFailure(t, output.Bytes())
		if failure.LineageID != "invalid-start-binding" || failure.MutationOutcome != ReviewMutationNotStarted {
			t.Fatalf("failure lineage %q outcome %q", failure.LineageID, failure.MutationOutcome)
		}
	})
}

func TestLegacyStartPreservesDuplicateNonBindingFlags(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "tracked.txt", "candidate\n", 0o644)
	err := RunReviewFacadeStart([]string{
		"--cwd", repo, "--cwd", repo,
		"--policy=", "--policy=",
		"--focus=risk", "--focus=reliability",
		"--trace=", "--trace=",
		"--lineage", "legacy-duplicate-flags",
	}, io.Discard)
	if err != nil {
		t.Fatalf("direct START rejected repeated non-binding flags: %v", err)
	}
}

func TestNegotiatedStartRevalidatesFrozenTargetBeforeCreate(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "tracked.txt", "candidate\n", 0o644)
	status := negotiatedStartStatus(t, repo, "--lineage", "start-live-revalidation")
	root := reviewCLIAuthorityRoot(t, repo)
	before := snapshotAuthorityTree(t, root)

	original := renderReviewStartFrozenCandidateContext
	t.Cleanup(func() { renderReviewStartFrozenCandidateContext = original })
	renderReviewStartFrozenCandidateContext = func(ctx context.Context, builder reviewtransaction.SnapshotBuilder, snapshot reviewtransaction.Snapshot) (reviewtransaction.FrozenCandidateContext, error) {
		rendered, err := original(ctx, builder, snapshot)
		if err != nil {
			return rendered, err
		}
		// Move the candidate after the frozen context was rendered.
		if writeErr := os.WriteFile(filepath.Join(repo, "tracked.txt"), []byte("drifted\n"), 0o644); writeErr != nil {
			return rendered, writeErr
		}
		return rendered, nil
	}

	var output bytes.Buffer
	if err := RunReview(transitionStartArgs(repo, status), &output); err == nil {
		t.Fatalf("START accepted a drifted candidate: %s", output.String())
	}
	failure := decodeReviewIntegrationFailure(t, output.Bytes())
	if failure.Phase != "preflight" || failure.Code != reviewPreflightStaleTargetCode ||
		failure.MutationOutcome != ReviewMutationNotStarted || failure.AuthorityApplicability != "not_evaluated" {
		t.Fatalf("failure = %#v", failure)
	}
	if after := snapshotAuthorityTree(t, root); after != before {
		t.Fatal("refused START changed authority storage")
	}
}

func TestStatusRejectsNonCanonicalStartTransition(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "tracked.txt", "candidate\n", 0o644)
	valid := negotiatedStartStatus(t, repo)

	mutations := []func(*ReviewTransitionExecution){
		func(execution *ReviewTransitionExecution) { execution.Arguments = execution.Arguments[1:] },
		func(execution *ReviewTransitionExecution) {
			execution.Arguments = append(execution.Arguments, ReviewTransitionArgument{Name: "base-tree", Value: valid.Projection.BaseTree})
		},
		func(execution *ReviewTransitionExecution) {
			execution.Preconditions[0].Value = zeroSHA256Target
		},
	}
	for index, mutate := range mutations {
		invalid := valid
		next := *valid.NextTransition
		execution := *next.Execute
		execution.Arguments = append([]ReviewTransitionArgument(nil), valid.NextTransition.Execute.Arguments...)
		execution.Preconditions = append([]ReviewTransitionArgument(nil), valid.NextTransition.Execute.Preconditions...)
		mutate(&execution)
		next.Execute = &execution
		invalid.NextTransition = &next
		if err := invalid.Validate(); err == nil {
			t.Fatalf("mutation %d validated", index)
		}
	}

	valid.intendedUntracked = reviewIntendedUntrackedScope{Declared: true, Digest: "untracked", Intended: []string{"note--cwd.txt"}}
	lineage, err := reviewAtomicStartLineage(context.Background(), repo, valid.TargetIdentity)
	if err != nil {
		t.Fatalf("derive lineage: %v", err)
	}
	execution := valid.NextTransition.Execute
	if execution.Binding.LineageID != lineage || execution.Binding.TargetIdentity != valid.TargetIdentity {
		t.Fatalf("binding = %#v, want lineage %q target %q", execution.Binding, lineage, valid.TargetIdentity)
	}
	execution.Arguments = reviewTokenizedTransitionArguments(reviewStartArguments(valid, lineage, "", valid.intendedUntracked))
	execution.Command = reviewTransitionCommandLine(execution.Operation, execution.Arguments)
	if err := valid.Validate(); err != nil {
		t.Fatalf("rebuilt transition with a --cwd-looking value: %v", err)
	}
}
