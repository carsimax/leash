package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// k19TargetedInspectionReview prepares a correction awaiting targeted
// validation and returns the provider-issued targeted inspection binding.
func k19TargetedInspectionReview(t *testing.T) (string, []string, reviewtransaction.TargetedValidationRequest, reviewtransaction.CompactStore, int) {
	t.Helper()
	reviewEnabledHome(t)
	repo, lineage, request := providerCorrectionReadyWithoutVerificationEvidence(t)
	store, err := reviewtransaction.CompactAuthoritativeStore(context.Background(), repo, lineage)
	if err != nil {
		t.Fatal(err)
	}
	handle, err := reviewtransaction.DeriveReviewRepositoryContextHandle(context.Background(), repo, reviewtransaction.ReviewRepositoryContextBinding{
		LineageID:      request.LineageID,
		TargetIdentity: request.CorrectionTargetIdentity,
		Revision:       request.ExpectedRevision,
	})
	if err != nil {
		t.Fatal(err)
	}
	index := slices.Index(request.CorrectionPaths, "tracked.txt")
	if index < 0 {
		t.Fatalf("corrected target manifest omits tracked.txt: %v", request.CorrectionPaths)
	}
	args := []string{
		"--cwd", repo,
		"--repository-context", handle,
		"--expected-revision", request.ExpectedRevision,
		"--lineage", request.LineageID,
		"--target", request.CorrectionTargetIdentity,
		"--purpose", reviewTargetedValidationPurpose,
		"--request-hash", request.RequestHash,
	}
	return repo, args, request, store, index
}

func k19WithArgument(t *testing.T, args []string, name, value string) []string {
	t.Helper()
	out := slices.Clone(args)
	i := slices.Index(out, name)
	if i < 0 || i+1 >= len(out) {
		t.Fatalf("inspection arguments omit %s: %q", name, args)
	}
	out[i+1] = value
	return out
}

func k19WithoutArgument(args []string, name string) []string {
	out := slices.Clone(args)
	if i := slices.Index(out, name); i >= 0 {
		end := min(i+2, len(out))
		out = append(out[:i], out[end:]...)
	}
	return out
}

func k19Plus(args []string, extra ...string) []string {
	return append(slices.Clone(args), extra...)
}

// k19FailingInspectionDeps resolves and discovers fixed values, except that
// the named phase blocks until its context ends and returns that error.
func k19FailingInspectionDeps(repo string, record reviewtransaction.CompactRecord, phase string) reviewInspectCandidateDeps {
	deps := reviewInspectCandidateDependencies()
	deps.resolve = func(context.Context, string, string, reviewtransaction.ReviewRepositoryContextBinding) (string, error) {
		return repo, nil
	}
	deps.discover = func(context.Context, string, string, bool) (reviewtransaction.CompactStore, reviewtransaction.CompactRecord, error) {
		return reviewtransaction.CompactStore{}, record, nil
	}
	switch phase {
	case "resolver":
		deps.resolve = func(ctx context.Context, _, _ string, _ reviewtransaction.ReviewRepositoryContextBinding) (string, error) {
			<-ctx.Done()
			return "", ctx.Err()
		}
	case "discovery":
		deps.discover = func(ctx context.Context, _, _ string, _ bool) (reviewtransaction.CompactStore, reviewtransaction.CompactRecord, error) {
			<-ctx.Done()
			return reviewtransaction.CompactStore{}, reviewtransaction.CompactRecord{}, ctx.Err()
		}
	case "inspector":
		deps.inspect = func(_ reviewtransaction.SnapshotBuilder, ctx context.Context, _ reviewtransaction.Snapshot, _ string, _ int, _ string) ([]byte, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		}
	}
	return deps
}

func k19CanceledOperationContext(context.Context, time.Duration) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx, func() {}
}

func TestReviewInspectCandidateReadsOnlyBoundFrozenTrees(t *testing.T) {
	reviewEnabledHome(t)
	repo, args, _, index := newCandidateInspectionReview(t, "candidate\n", true)
	pathIndex := strconv.Itoa(index)

	attributes := filepath.ToSlash(filepath.Join(repo, "hostile attributes"))
	writeReviewStartCandidate(t, repo, "hostile attributes", "tracked.txt binary\n", 0o644)
	writeReviewStartCandidate(t, repo, "hostile.gitconfig",
		"[core]\n\tattributesFile = "+attributes+"\n[diff]\n\texternal = false\n\talgorithm = patience\n\tcontext = 0\n", 0o644)
	gitconfig := filepath.Join(repo, "hostile.gitconfig")
	t.Setenv("GIT_CONFIG_GLOBAL", gitconfig)
	t.Setenv("GIT_CONFIG_SYSTEM", gitconfig)
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "diff.noprefix")
	t.Setenv("GIT_CONFIG_VALUE_0", "true")
	t.Setenv("GIT_DIFF_OPTS", "--unified=0")
	t.Setenv("GIT_ATTR_SOURCE", "HEAD")
	runReviewCLIGit(t, repo, "config", "core.attributesFile", attributes)
	runReviewCLIGit(t, repo, "config", "diff.external", "false")

	snapshot := func() string {
		return runReviewCLIGit(t, repo, "status", "--porcelain=v2", "--untracked-files=all") + runReviewCLIGit(t, repo, "rev-parse", "HEAD")
	}
	before := snapshot()

	for _, row := range []struct {
		name  string
		extra []string
		want  string
	}{
		{"name-status", []string{"--operation", "name-status"}, "A\tdrive name 'quote';$.txt\nM\ttracked.txt\n"},
		{"numstat", []string{"--operation", "numstat"}, "1\t0\tdrive name 'quote';$.txt\n1\t1\ttracked.txt\n"},
		{"stat", []string{"--operation", "stat", "--path-index", pathIndex}, " tracked.txt | 2 +-\n 1 file changed, 1 insertion(+), 1 deletion(-)\n"},
		{"patch", []string{"--operation", "patch", "--path-index", pathIndex}, "diff --git a/tracked.txt b/tracked.txt\nindex df967b96a579e45a18b8251732d16804b2e56a55..02e8acdcc44da4d68465994d590e44bcab3296b2 100644\n--- a/tracked.txt\n+++ b/tracked.txt\n@@ -1 +1 @@\n-base\n+candidate\n"},
		{"object-base", []string{"--operation", "object", "--path-index", pathIndex, "--side", "base"}, "base\n"},
		{"object-candidate", []string{"--operation", "object", "--path-index", pathIndex, "--side", "candidate"}, "candidate\n"},
	} {
		var out bytes.Buffer
		argv := append([]string{"inspect-candidate"}, k19Plus(args, row.extra...)...)
		if err := RunReview(argv, &out); err != nil {
			t.Fatalf("%s: %v", row.name, err)
		}
		if out.String() != row.want {
			t.Fatalf("%s output mismatch\ngot: %q\nwant: %q", row.name, out.String(), row.want)
		}
	}

	if after := snapshot(); after != before {
		t.Fatalf("inspection mutated worktree, index, or HEAD: before=%q after=%q", before, after)
	}
}

func TestReviewInspectCandidateCarriesAggregateDeadlineAndCancels(t *testing.T) {
	reviewEnabledHome(t)
	repo, args, record, _ := newCandidateInspectionReview(t, "candidate\n", true)
	args = k19Plus(args, "--operation", "name-status")

	configurations := []struct {
		want  error
		apply func(*reviewInspectCandidateDeps)
	}{
		{context.DeadlineExceeded, func(deps *reviewInspectCandidateDeps) { deps.timeout = 0 }},
		{context.Canceled, func(deps *reviewInspectCandidateDeps) { deps.operationContext = k19CanceledOperationContext }},
	}
	for _, configuration := range configurations {
		for _, phase := range []string{"resolver", "discovery", "inspector"} {
			t.Run(configuration.want.Error()+"/"+phase, func(t *testing.T) {
				deps := k19FailingInspectionDeps(repo, record, phase)
				configuration.apply(&deps)
				_, err := runReviewInspectCandidate(args, io.Discard, deps)
				if !errors.Is(err, configuration.want) {
					t.Fatalf("%v %s error = %T %v", configuration.want, phase, err, err)
				}
			})
		}
	}

	independent := errors.New("independent provider refusal")
	deps := k19FailingInspectionDeps(repo, record, "discovery")
	deps.timeout = 0
	deps.discover = func(ctx context.Context, _, _ string, _ bool) (reviewtransaction.CompactStore, reviewtransaction.CompactRecord, error) {
		<-ctx.Done()
		return reviewtransaction.CompactStore{}, reviewtransaction.CompactRecord{}, independent
	}
	_, err := runReviewInspectCandidate(args, io.Discard, deps)
	if !errors.Is(err, independent) || errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("independent error was masked: %T %v", err, err)
	}
}

func TestReviewInspectCandidateRejectsUnboundInput(t *testing.T) {
	reviewEnabledHome(t)
	var help bytes.Buffer
	if err := RunReview([]string{"inspect-candidate", "--help"}, &help); err != nil {
		t.Fatal(err)
	}
	const forms = "Global form: --operation name-status|numstat\nPath form: --operation stat|patch --path-index <n>\nObject form: --operation object --path-index <n> --side base|candidate"
	if !strings.Contains(help.String(), forms) {
		t.Fatalf("inspect-candidate help omits closed forms:\n%s", help.String())
	}

	_, valid, _, index := newCandidateInspectionReview(t, "candidate\n", true)
	valid = k19Plus(valid, "--operation", "name-status")
	pathIndex := strconv.Itoa(index)
	zero := k19SHA("0")

	for _, row := range []struct {
		name string
		argv []string
		want string
	}{
		{"unknown operation", k19Plus(valid, "--operation", "show"), "unknown candidate inspection operation"},
		{"unknown flag", k19Plus(valid, "--operation", "patch", "--path-index", pathIndex, "--binary"), "flag provided but not defined"},
		{"positional", k19Plus(valid, "--operation", "name-status", "HEAD"), "requires the exact provider-issued"},
		{"global with selector", k19Plus(valid, "--operation", "name-status", "--path-index", pathIndex), "global candidate inspection"},
		{"path operation without selector", k19Plus(valid, "--operation", "patch"), "path candidate inspection"},
		{"patch with side", k19Plus(valid, "--operation", "patch", "--path-index", pathIndex, "--side", "base"), "path candidate inspection"},
		{"object without side", k19Plus(valid, "--operation", "object", "--path-index", pathIndex), "object candidate inspection"},
		{"invalid side", k19Plus(valid, "--operation", "object", "--path-index", pathIndex, "--side", "worktree"), "object candidate inspection"},
		{"out of range selector", k19Plus(valid, "--operation", "patch", "--path-index", "99"), "exact canonical path index"},
		{"wrong context", k19WithArgument(t, valid, "--repository-context", "rctx1_"+strings.Repeat("0", 64)), "rctx2_binding_unusable"},
		{"stale binding", k19WithArgument(t, valid, "--expected-revision", zero), "rctx2_binding_unusable"},
		{"wrong lineage", k19WithArgument(t, valid, "--lineage", "wrong-lineage"), "rctx2_binding_unusable"},
		{"wrong target", k19WithArgument(t, valid, "--target", zero), "rctx2_binding_unusable"},
		{"wrong binding", k19WithArgument(t, valid, "--lens", "review-risk"), "binding does not match"},
		{"wrong order", k19WithArgument(t, valid, "--order", "99"), "binding does not match"},
	} {
		t.Run(row.name, func(t *testing.T) {
			err := RunReviewInspectCandidate(row.argv, io.Discard)
			if err == nil || !strings.Contains(err.Error(), row.want) {
				t.Fatalf("invalid request error = %v, want %s", err, row.want)
			}
		})
	}
}

func TestReviewInspectCandidateRejectsOversizedObject(t *testing.T) {
	reviewEnabledHome(t)
	_, args, _, index := newCandidateInspectionReview(t, strings.Repeat("x", reviewtransaction.MaxFrozenCandidateDiffBytes+1), false)
	err := RunReviewInspectCandidate(k19Plus(args, "--operation", "object", "--path-index", strconv.Itoa(index), "--side", "candidate"), io.Discard)
	if err == nil || !strings.Contains(err.Error(), "byte limit") {
		t.Fatalf("oversized object error = %v", err)
	}
}

func TestReviewInspectCandidateInspectsProviderBoundCorrectedTree(t *testing.T) {
	_, args, request, store, index := k19TargetedInspectionReview(t)
	record, err := store.Load()
	if err != nil || record.State.State != reviewtransaction.StateCorrectionRequired ||
		record.State.CapturePhaseRevision != request.ExpectedRevision || record.State.CorrectionAttemptConsumed() {
		t.Fatalf("corrected inspection must use current unconsumed correction authority: %v %+v", err, record.State)
	}
	before := readReviewOperationFile(t, store.StatePath())
	t.Chdir(t.TempDir())

	var out bytes.Buffer
	if err := RunReviewInspectCandidate(k19Plus(args, "--operation", "object", "--path-index", strconv.Itoa(index), "--side", "candidate"), &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != "base\none\ntwo\nthree\nfixed\n" {
		t.Fatalf("corrected immutable inspection = %q", out.String())
	}
	if after, err := os.ReadFile(store.StatePath()); err != nil || !bytes.Equal(after, before) {
		t.Fatal("inspection changed authority bytes")
	}
}

func TestReviewInspectCandidateDoesNotRequireRetiredVerificationEvidence(t *testing.T) {
	repo, args, request, _, _ := k19TargetedInspectionReview(t)
	handle := rctx2ReviewRepositoryContextForTest(t, repo, reviewtransaction.ReviewRepositoryContextBinding{
		LineageID:      request.LineageID,
		TargetIdentity: request.CorrectionTargetIdentity,
		Revision:       request.ExpectedRevision,
	})
	args = replaceReviewContextArgument(t, args, handle)

	var out bytes.Buffer
	if err := RunReviewInspectCandidate(k19Plus(args, "--operation", "name-status"), &out); err != nil {
		t.Fatalf("frozen corrected inspection depends on retired verification evidence: %v", err)
	}
	if out.Len() == 0 {
		t.Fatal("frozen corrected inspection returned no name-status output")
	}
}

func TestReviewInspectCandidateRejectsTargetedBindingDecoys(t *testing.T) {
	reviewEnabledHome(t)
	_, lens, _, _ := newCandidateInspectionReview(t, "candidate\n", false)
	_, targeted, request, _, _ := k19TargetedInspectionReview(t)
	targeted = k19Plus(targeted, "--operation", "name-status")
	lens = k19Plus(lens, "--operation", "name-status", "--request-hash", request.RequestHash)
	lensContext := lens[slices.Index(lens, "--repository-context")+1]
	zero := k19SHA("0")

	for _, row := range []struct {
		name string
		argv []string
		want string
	}{
		{"missing context", k19WithoutArgument(targeted, "--repository-context"), "requires the exact provider-issued"},
		{"forged context", k19WithArgument(t, targeted, "--repository-context", "rctx1_"+strings.Repeat("0", 64)), "rctx2_binding_unusable"},
		{"original lens context", k19WithArgument(t, targeted, "--repository-context", lensContext), "rctx2_binding_unusable"},
		{"stale revision", k19WithArgument(t, targeted, "--expected-revision", zero), "rctx2_binding_unusable"},
		{"forged target", k19WithArgument(t, targeted, "--target", zero), "rctx2_binding_unusable"},
		{"forged request hash", k19WithArgument(t, targeted, "--request-hash", zero), "request hash does not match authority"},
		{"lens supplied", k19Plus(targeted, "--lens", "review-risk"), "does not accept --lens or --order"},
		{"order supplied", k19Plus(targeted, "--order", "0"), "does not accept --lens or --order"},
		{"targeted-only hash on lens mode", lens, "request hash is valid only"},
	} {
		t.Run(row.name, func(t *testing.T) {
			err := RunReviewInspectCandidate(row.argv, io.Discard)
			if err == nil || !strings.Contains(err.Error(), row.want) {
				t.Fatalf("targeted inspection error = %v, want %s", err, row.want)
			}
		})
	}
}
