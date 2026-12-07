package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// Bounds the runtime-budget fixtures must sit between. They are restated on
// purpose so a moved production bound cannot silently move the fixtures.
const (
	reviewRuntimeBudgetTestCapBytes     = 200 << 10
	reviewRuntimeBudgetTestCeilingBytes = reviewtransaction.MaxFrozenCandidateDiffBytes
)

// lensContextArgv copies the lens-context flags out of a capture or inspect
// binding (first occurrence wins) and appends the lens. The binding's --order
// is never copied.
func lensContextArgv(args []string, lens string) []string {
	argv := []string{}
	for _, name := range []string{"--cwd", "--repository-context", "--lineage", "--target", "--expected-revision"} {
		index := slices.Index(args, name)
		if index < 0 || index == len(args)-1 {
			continue
		}
		argv = append(argv, name, args[index+1])
	}
	return append(argv, "--lens", lens)
}

// lensContextBlock runs the lens-context verb for the binding and lens and
// returns the printed reviewer block.
func lensContextBlock(t *testing.T, args []string, lens string) string {
	t.Helper()
	var out bytes.Buffer
	if err := RunReview(append([]string{"lens-context"}, lensContextArgv(args, lens)...), &out); err != nil {
		t.Fatalf("lens-context %s: %v", lens, err)
	}
	return out.String()
}

// writeOverByteBudgetLensContextCandidate writes two new files whose combined
// patch exceeds the absolute lens-context byte ceiling.
func writeOverByteBudgetLensContextCandidate(t *testing.T, repo string) {
	t.Helper()
	body := strings.Repeat("oversized evidence line\n", 100000)
	writeReviewStartCandidate(t, repo, "bulk-one.txt", body, 0o644)
	writeReviewStartCandidate(t, repo, "bulk-two.txt", body, 0o644)
}

// writeGeneratedSummaryCandidateFixture builds a candidate mixing dependency
// locks, a generated golden file and one authored source file.
func writeGeneratedSummaryCandidateFixture(t *testing.T, repo string) {
	t.Helper()
	base := strings.Repeat("base dependency line\n", 100)
	writeReviewStartCandidate(t, repo, "go.sum", base, 0o644)
	runReviewCLIGit(t, repo, "commit", "-qm", "base generated lockfile")
	writeReviewStartCandidate(t, repo, "go.sum", base+"new dependency line\n", 0o644)
	writeReviewStartCandidate(t, repo, "web/package-lock.json", strings.Repeat("package-lock line\n", 200), 0o644)
	writeReviewStartCandidate(t, repo, "internal/render/testdata/golden/rendered.golden", "generated golden bytes\n", 0o644)
	writeReviewStartCandidate(t, repo, "internal/auth/token.go", "package auth\n\nfunc Token() string { return \"candidate\" }\n", 0o644)
}

// runGeneratedSummaryLensContext starts a negotiated review for lineage and
// returns the reviewer block of its first selected lens.
func runGeneratedSummaryLensContext(t *testing.T, repo, lineage string) string {
	t.Helper()
	started := runNegotiatedReviewStart(t, repo, lineage)
	if len(started.SelectedLenses) == 0 {
		t.Fatal("generated-summary fixture selected no lenses")
	}
	if started.RepositoryContext == nil {
		t.Fatal("generated-summary START returned no repository context")
	}
	return lensContextBlock(t, []string{
		"--cwd", repo,
		"--repository-context", started.RepositoryContext.Handle,
		"--lineage", started.LineageID,
		"--target", started.RepositoryContext.TargetIdentity,
		"--expected-revision", started.RepositoryContext.Revision,
	}, started.SelectedLenses[0])
}

// lensContextPreflight decodes the one-line capture context (line two) of a
// reviewer block.
func lensContextPreflight(t *testing.T, block string) map[string]any {
	t.Helper()
	lines := strings.SplitN(block, "\n", 3)
	if len(lines) < 2 || !strings.HasPrefix(lines[1], "LSH_REVIEW_CONTEXT ") {
		t.Fatal("block is missing the capture context line")
	}
	var preflight map[string]any
	if err := json.Unmarshal([]byte(strings.TrimPrefix(lines[1], "LSH_REVIEW_CONTEXT ")), &preflight); err != nil {
		t.Fatalf("capture context is not one-line JSON: %v", err)
	}
	return preflight
}

// lensContextManifestIndex returns the changed-path manifest index of path in
// the block's capture context.
func lensContextManifestIndex(t *testing.T, block, path string) int {
	t.Helper()
	manifest, _ := lensContextPreflight(t, block)["changed_path_manifest"].([]any)
	for index, raw := range manifest {
		entry, _ := raw.(map[string]any)
		if entry["path"] == path {
			return index
		}
	}
	t.Fatalf("changed-path manifest is missing %q", path)
	return -1
}

// lensContextGeneratedSection returns the body of the generated summary
// section for path, if the block carries one.
func lensContextGeneratedSection(block, path string) (string, bool) {
	for _, line := range strings.Split(block, "\n") {
		if !strings.HasPrefix(line, "LSH_REVIEW_GENERATED ") || !strings.HasSuffix(line, " "+path) {
			continue
		}
		open := "\n" + line + "\n"
		start := strings.Index(block, open)
		if start < 0 {
			return "", false
		}
		rest := block[start+len(open):]
		end := strings.Index(rest, "\nLSH_REVIEW_GENERATED_END\n")
		if end < 0 {
			return "", false
		}
		return rest[:end], true
	}
	return "", false
}

// lensContextSection returns the body between header and its _END marker.
func lensContextSection(block, header string) (string, bool) {
	open := "\n" + header + "\n"
	start := strings.Index(block, open)
	if start < 0 {
		return "", false
	}
	rest := block[start+len(open):]
	end := strings.Index(rest, "\n"+header+"_END\n")
	if end < 0 {
		return "", false
	}
	return rest[:end], true
}

// startCompactAuthorityWithoutFacadeChecks persists reviewing authority for
// the current workspace changes while bypassing the facade's pre-create
// budget refusals, the shape an upgraded lineage can have.
func startCompactAuthorityWithoutFacadeChecks(t *testing.T, repo, lineage string) reviewtransaction.CompactRecord {
	t.Helper()
	ctx := context.Background()
	target := reviewtransaction.Target{Kind: reviewtransaction.TargetCurrentChanges, Projection: reviewtransaction.ProjectionWorkspace, IntendedUntracked: []string{}}
	builder := reviewtransaction.SnapshotBuilder{Repo: repo}
	snapshot, err := builder.Build(ctx, target)
	if err != nil {
		t.Fatal(err)
	}
	assessment, err := builder.AssessSnapshotRisk(ctx, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	lenses, err := facadeSelectedLenses(assessment, "reliability")
	if err != nil {
		t.Fatal(err)
	}
	if len(lenses) == 0 {
		t.Fatalf("fixture selected no lenses; assessment = %+v", assessment)
	}
	request, err := prepareReviewFacadeCompactAtomicStart(ctx, repo, lineage, "", target, snapshot, assessment, assessment.ChangedLines, lenses, "")
	if err != nil {
		t.Fatal(err)
	}
	started, err := runReviewFacadeCompactAtomicStart(ctx, repo, request)
	if err != nil {
		t.Fatal(err)
	}
	return started.Record
}

// deriveLensContextHandle derives the repository-context handle of the
// record's capture phase.
func deriveLensContextHandle(t *testing.T, repo string, record reviewtransaction.CompactRecord) string {
	t.Helper()
	handle, err := reviewtransaction.DeriveReviewRepositoryContextHandle(context.Background(), repo, reviewtransaction.ReviewRepositoryContextBinding{
		LineageID:      record.State.LineageID,
		TargetIdentity: record.State.InitialSnapshot.Identity,
		Revision:       record.State.CapturePhaseRevision,
	})
	if err != nil {
		t.Fatal(err)
	}
	return handle
}

// k16FlagValue returns the value after the first name in args.
func k16FlagValue(t *testing.T, args []string, name string) string {
	t.Helper()
	index := slices.Index(args, name)
	if index < 0 || index == len(args)-1 {
		t.Fatalf("binding %v omits %s", args, name)
	}
	return args[index+1]
}

// k16Porcelain returns the porcelain v2 status, untracked files included.
func k16Porcelain(t *testing.T, repo string) string {
	t.Helper()
	return runReviewCLIGit(t, repo, "status", "--porcelain=v2", "--untracked-files=all")
}

// k16LensContextArgs builds a full lens-context command line.
func k16LensContextArgs(repo, handle, lineage, target, revision, lens string) []string {
	return []string{"lens-context", "--cwd", repo, "--repository-context", handle, "--lineage", lineage, "--target", target, "--expected-revision", revision, "--lens", lens}
}

// k16RunNegotiatedStart runs a bound negotiated START and returns its stdout
// and error.
func k16RunNegotiatedStart(t *testing.T, repo, lineage string, extra ...string) ([]byte, error) {
	t.Helper()
	args := append([]string{"start", "--contract", ReviewIntegrationContractV2, "--cwd", repo, "--lineage", lineage}, extra...)
	var output bytes.Buffer
	err := RunReview(boundNegotiatedStartArgs(t, args), &output)
	return output.Bytes(), err
}

// k16RequireBudgetStartRefusal requires a typed lens-context budget refusal
// raised before any authority mutation; full also pins the code and the stop.
func k16RequireBudgetStartRefusal(t *testing.T, err error, full bool) ReviewIntegrationFailure {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), "lens_context_budget_exceeded") {
		t.Fatalf("START error = %v, want lens_context_budget_exceeded", err)
	}
	var typed *ReviewIntegrationFailureError
	if !errors.As(err, &typed) {
		t.Fatalf("START error %T is not a typed integration failure: %v", err, err)
	}
	failure := typed.Failure
	if failure.MutationOutcome != ReviewMutationNotStarted || failure.Phase != "preflight" {
		t.Fatalf("START refusal = %+v, want not_started at preflight", failure)
	}
	if full && (failure.NextAction != "stop" || failure.Code != "lens_context_budget_exceeded") {
		t.Fatalf("START refusal = %+v, want code lens_context_budget_exceeded with next action stop", failure)
	}
	return failure
}

// writeRuntimeBudgetCandidate writes lines evidence lines to name and returns
// the file size.
func writeRuntimeBudgetCandidate(t *testing.T, repo, name string, lines int) int64 {
	t.Helper()
	writeReviewStartCandidate(t, repo, name, strings.Repeat("runtime budget evidence line\n", lines), 0o644)
	info, err := os.Stat(filepath.Join(repo, name))
	if err != nil {
		t.Fatal(err)
	}
	return info.Size()
}

// writeRuntimeBudgetOverCandidate writes a candidate above the runtime cap but
// below the absolute ceiling.
func writeRuntimeBudgetOverCandidate(t *testing.T, repo string) int64 {
	t.Helper()
	size := writeRuntimeBudgetCandidate(t, repo, "runtime-budget-over.txt", 14000)
	if size <= reviewRuntimeBudgetTestCapBytes || size >= reviewRuntimeBudgetTestCeilingBytes {
		t.Fatalf("over-budget fixture is %d bytes; it must sit over %d and under %d", size, reviewRuntimeBudgetTestCapBytes, reviewRuntimeBudgetTestCeilingBytes)
	}
	return size
}
