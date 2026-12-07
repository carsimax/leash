package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// lensContextBudgetInspector is an inspector over a fixed frozen context; the
// block assembly under test reads evidence only through deps.inspect.
type lensContextBudgetInspector struct {
	frozen reviewtransaction.FrozenCandidateContext
}

func (inspector lensContextBudgetInspector) FrozenCandidateContext() reviewtransaction.FrozenCandidateContext {
	return inspector.frozen
}

func (lensContextBudgetInspector) Inspect(context.Context, string, int, string) ([]byte, error) {
	return nil, nil
}

func (lensContextBudgetInspector) Close() error {
	return nil
}

// k16EmptyPatchInspect answers every patch inspection with no bytes and
// delegates the other operations to the inspector.
func k16EmptyPatchInspect(ctx context.Context, inspector reviewLensCandidateInspector, operation string, pathIndex int, side string) ([]byte, error) {
	if operation == "patch" {
		return nil, nil
	}
	return inspector.Inspect(ctx, operation, pathIndex, side)
}

func TestReviewLensContextRefusesEmptyPatchForContentChangingPath(t *testing.T) {
	reviewEnabledHome(t)
	_, args, _, _ := newCandidateInspectionReview(t, "candidate\n", true)
	lens := k16FlagValue(t, args, "--lens")
	deps := reviewLensContextDependencies()
	deps.inspect = k16EmptyPatchInspect

	block, err := runReviewLensContext(lensContextArgv(args, lens), io.Discard, deps)
	if err == nil || !strings.Contains(err.Error(), "lens_context_empty_patch") {
		t.Fatalf("lens-context error = %v, want lens_context_empty_patch", err)
	}
	if len(block) != 0 {
		t.Fatalf("refused lens-context returned %d bytes", len(block))
	}
}

func TestReviewLensContextCarriesAggregateDeadline(t *testing.T) {
	reviewEnabledHome(t)
	_, args, _, _ := newCandidateInspectionReview(t, "candidate\n", true)
	lens := k16FlagValue(t, args, "--lens")
	deps := reviewLensContextDependencies()
	deps.timeout = 0

	block, err := runReviewLensContext(lensContextArgv(args, lens), io.Discard, deps)
	if err == nil || !strings.Contains(err.Error(), "lens_context_deadline_exceeded") {
		t.Fatalf("lens-context error = %v, want lens_context_deadline_exceeded", err)
	}
	if len(block) != 0 {
		t.Fatalf("expired lens-context returned %d bytes", len(block))
	}
	want := "lens_context_deadline_exceeded: provider-owned reviewer lens context was not produced; " + reviewLensContextDeadlineAction
	if err.Error() != want {
		t.Fatalf("deadline error = %q, want %q", err.Error(), want)
	}
	for _, part := range []string{
		"execute the returned transition once",
		"if the same lens slot reaches the same deadline again",
		"split the candidate into a chained sequence of smaller reviewable commits",
		reviewNextTransitionRefreshCommand,
	} {
		if !strings.Contains(err.Error(), part) {
			t.Fatalf("deadline error does not contain %q: %s", part, err)
		}
	}
}

func TestReviewLensContextRecoveryGuidanceRefreshesThenExecutesNextTransition(t *testing.T) {
	cases := []struct {
		name    string
		action  string
		command string
	}{
		{"evidence capacity", reviewLensContextBudgetAction, reviewNextTransitionRefreshCommand},
		{"start capacity", reviewLensContextStartBudgetAction, reviewLensContextStartBudgetRefreshCommand},
		{"deadline", reviewLensContextDeadlineAction, reviewNextTransitionRefreshCommand},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, want := range []string{tc.command, "refresh the exact native next transition", "execute the returned transition"} {
				if !strings.Contains(tc.action, want) {
					t.Fatalf("action does not contain %q: %s", want, tc.action)
				}
			}
			if strings.Contains(tc.action, "start a review") {
				t.Fatalf("action tells the operator to start a review: %s", tc.action)
			}
		})
	}
}

func TestReviewLensContextCleanupClassifiesCleanupFailureIndependentlyOfOperationContext(t *testing.T) {
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	expired, cancelExpired := context.WithTimeout(context.Background(), 0)
	defer cancelExpired()

	cases := []struct {
		name     string
		ctx      context.Context
		closeErr error
	}{
		{"canceled", canceled, errors.New("close canceled inspector")},
		{"deadline exceeded", expired, errors.New("close expired inspector")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := reviewLensContextCleanup(tc.ctx, "reviewer context", nil, func() error { return tc.closeErr })
			if result != "" {
				t.Fatalf("cleanup kept the result %q", result)
			}
			var lensErr *reviewLensContextError
			if !errors.As(err, &lensErr) || lensErr.Code != "lens_context_inspection_failed" {
				t.Fatalf("cleanup error = %v, want lens_context_inspection_failed", err)
			}
			if !errors.Is(err, tc.closeErr) {
				t.Fatalf("cleanup error %v does not wrap the close error", err)
			}
		})
	}
}

func TestReviewLensContextCallersFailClosedOnInspectorCleanupFailure(t *testing.T) {
	reviewEnabledHome(t)
	cleanupErr := errors.New("close inspector")

	callers := []struct {
		name string
		call func(t *testing.T, deps reviewLensContextDeps, repo, handle, lens string, binding reviewtransaction.ReviewRepositoryContextBinding, lensArgs []string) (bool, error)
	}{
		{"lens context", func(t *testing.T, deps reviewLensContextDeps, repo, _, _ string, _ reviewtransaction.ReviewRepositoryContextBinding, lensArgs []string) (bool, error) {
			payload, err := runReviewLensContext(append([]string{"--cwd", repo}, lensArgs...), io.Discard, deps)
			return payload == nil, err
		}},
		{"provider materialization", func(t *testing.T, deps reviewLensContextDeps, repo, handle, lens string, binding reviewtransaction.ReviewRepositoryContextBinding, _ []string) (bool, error) {
			request, err := reviewProviderMaterialize(context.Background(), deps, repo, handle, lens, binding)
			zero := request.Store.Dir == "" &&
				request.Binding == reviewLensContextBinding{} &&
				request.Subject == reviewtransaction.ArtifactSubject{} &&
				len(request.Invocation.Prompt()) == 0
			return zero, err
		}},
	}
	for _, caller := range callers {
		for _, operation := range []bool{false, true} {
			t.Run(caller.name, func(t *testing.T) {
				repo, args, _, _ := newCandidateInspectionReview(t, "candidate\n", true)
				handle := k16FlagValue(t, args, "--repository-context")
				lens := k16FlagValue(t, args, "--lens")
				binding := reviewtransaction.ReviewRepositoryContextBinding{
					LineageID:      k16FlagValue(t, args, "--lineage"),
					TargetIdentity: k16FlagValue(t, args, "--target"),
					Revision:       k16FlagValue(t, args, "--expected-revision"),
				}
				lensArgs := []string{
					"--cwd", repo, "--repository-context", handle, "--lens", lens,
					"--lineage", binding.LineageID, "--target", binding.TargetIdentity, "--expected-revision", binding.Revision,
				}

				deps := reviewLensContextDependencies()
				deps.close = func(inspector reviewLensCandidateInspector) error {
					if err := inspector.Close(); err != nil {
						return err
					}
					return cleanupErr
				}
				if operation {
					deps.inspect = k16EmptyPatchInspect
				}

				zero, err := caller.call(t, deps, repo, handle, lens, binding, lensArgs)
				if !zero {
					t.Fatal("cleanup did not zero the result")
				}
				if operation {
					var lensErr *reviewLensContextError
					if !errors.As(err, &lensErr) || lensErr.Code != "lens_context_empty_patch" {
						t.Fatalf("error = %v, want lens_context_empty_patch", err)
					}
				}
				if !errors.Is(err, cleanupErr) {
					t.Fatalf("error %v does not carry the cleanup failure", err)
				}
			})
		}
	}
}

func TestReviewProviderRefuterRolePromptRequiresObservableHarm(t *testing.T) {
	refuter, err := reviewProviderRoleContractFor(reviewProviderRoleRefuter)
	if err != nil {
		t.Fatal(err)
	}
	for _, runtime := range []string{"claude-code"} {
		prompt, err := reviewProviderRolePrompt(refuter, runtimeBudgetRolePromptRequest(""), runtime)
		if err != nil {
			t.Fatalf("refuter prompt for %s: %v", runtime, err)
		}
		for _, want := range []string{
			"must also name its observable harm",
			"is not harm by itself and is at most WARNING",
			"at most WARNING unless the finding also shows a concrete violation of the requested behavior or a regression on input or state that was valid at the baseline.",
			"is a regression even when nothing prohibited it",
			"ignoring an explicit option or argument while reporting success",
			"it demonstrates no observable harm",
			"Inconclusive is not a severity downgrade: it still opens a correction",
			"only when the supplied evidence cannot decide",
		} {
			if !strings.Contains(string(prompt), want) {
				t.Fatalf("%s refuter prompt does not contain %q", runtime, want)
			}
		}
	}
}

func TestReviewLensContextBudgetProbeReportsFailureInsteadOfUnderBudget(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeLensContextPathFixture(t, repo, 4)
	started := runNegotiatedReviewStart(t, repo, "budget-probe-failure")
	ctx := context.Background()
	store, err := reviewtransaction.CompactAuthoritativeStore(ctx, repo, started.LineageID)
	if err != nil {
		t.Fatal(err)
	}
	record, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if reviewLensContextStatusBudgetExhausted(ctx, repo, record.State, record.Revision, "") {
		t.Fatal("a small candidate reports an exhausted lens-context budget")
	}

	cases := []struct {
		name    string
		depsFor func(reviewLensContextDeps) reviewLensContextDeps
	}{
		{"candidate preparation fails", func(deps reviewLensContextDeps) reviewLensContextDeps {
			deps.prepare = func(reviewtransaction.SnapshotBuilder, context.Context, reviewtransaction.Snapshot) (reviewLensCandidateInspector, error) {
				return nil, errors.New("frozen trees are unreachable")
			}
			return deps
		}},
		{"repository context is unreachable", func(deps reviewLensContextDeps) reviewLensContextDeps {
			deps.timeout = time.Nanosecond
			return deps
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			outcome, err := reviewLensContextBudgetProbe(ctx, tc.depsFor(reviewLensContextDependencies()), repo, record.State, record.Revision, "")
			if err == nil {
				t.Fatal("budget probe reported no failure")
			}
			if outcome != reviewLensContextUnproven {
				t.Fatalf("budget probe outcome = %v, want unproven", outcome)
			}
		})
	}
}

func TestLensContextBlockOnTheCapStaysWithinTheCap(t *testing.T) {
	runtime := "claude-code"
	budget := reviewLensContextRuntimeBudget(runtime)
	frozen := reviewtransaction.FrozenCandidateContext{
		BaseTree:            "sha256:base",
		CandidateTree:       "sha256:candidate",
		ChangedPathManifest: []reviewtransaction.ChangedPathManifestEntry{{Path: "alpha.go"}},
	}
	deps := reviewLensContextDeps{
		inspect: func(_ context.Context, _ reviewLensCandidateInspector, operation string, _ int, _ string) ([]byte, error) {
			switch operation {
			case "name-status":
				return []byte("M\talpha.go\n"), nil
			case "numstat":
				return []byte("1\t0\talpha.go\n"), nil
			}
			return nil, fmt.Errorf("unexpected inspection %q", operation)
		},
	}
	binding := reviewLensContextBinding{
		Lineage:           "lineage",
		Target:            "sha256:target",
		Lens:              "review-reliability",
		Order:             0,
		Revision:          "sha256:revision",
		RepositoryContext: "rctx2_handle",
		SubjectHash:       "sha256:subject",
	}
	ctx := context.Background()
	build := func(n int) ([]byte, error) {
		patch := []byte("+" + strings.Repeat("a", n-1))
		scoped := deps
		scoped.inspect = func(ctx context.Context, inspector reviewLensCandidateInspector, operation string, index int, side string) ([]byte, error) {
			if operation == "patch" {
				return patch, nil
			}
			return deps.inspect(ctx, inspector, operation, index, side)
		}
		return reviewLensContextBlock(ctx, scoped, lensContextBudgetInspector{frozen: frozen}, binding, reviewtransaction.ArtifactSubject{SubjectHash: "sha256:subject"}, frozen, runtime)
	}

	low, high := 1, budget
	for low < high {
		probe := (low + high + 1) / 2
		if _, err := build(probe); err != nil {
			high = probe - 1
		} else {
			low = probe
		}
	}
	block, err := build(low)
	if err != nil {
		t.Fatalf("largest admitted patch of %d bytes no longer builds: %v", low, err)
	}
	if !strings.HasSuffix(string(block), "LSH_REVIEW_CONTEXT_END\n") {
		t.Fatal("block on the cap does not end with the context terminator")
	}
	if len(block) > budget {
		t.Fatalf("block on the cap is %d bytes, %d over the %d byte budget (terminator line is %d bytes)", len(block), len(block)-budget, budget, len(reviewLensContextTerminator)+1)
	}
}
