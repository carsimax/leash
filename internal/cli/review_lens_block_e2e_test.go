package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// writeLensContextPathFixture writes paths small, new Go packages, one per
// directory.
func writeLensContextPathFixture(t *testing.T, repo string, paths int) {
	t.Helper()
	for index := 0; index < paths; index++ {
		name := fmt.Sprintf("internal/candidate/path%02d/source.go", index)
		content := fmt.Sprintf("package path%d\n\nfunc Exported%d() bool { return true }\n", index, index)
		writeReviewStartCandidate(t, repo, name, content, 0o644)
	}
}

// generatedSummaryMetadata is the JSON line that opens a generated summary
// section. Unknown keys are ignored.
type generatedSummaryMetadata struct {
	Path           string `json:"path"`
	Status         string `json:"status"`
	Additions      int    `json:"additions"`
	Deletions      int    `json:"deletions"`
	OldObjectID    string `json:"old_object_id"`
	NewObjectID    string `json:"new_object_id"`
	ContentOmitted bool   `json:"content_omitted"`
}

type generatedSummaryExpectation struct {
	path               string
	status             string
	additions          int
	deletions          int
	requireNewObjectID bool
}

func k16IsObjectID(id string) bool {
	return len(id) == 40 || len(id) == 64
}

// assertGeneratedSummary checks that path is summarized, not patched.
func assertGeneratedSummary(t *testing.T, block string, want generatedSummaryExpectation) {
	t.Helper()
	section, ok := lensContextGeneratedSection(block, want.path)
	if !ok {
		t.Fatalf("block carries no generated summary for %q:\n%s", want.path, block)
	}
	first, _, _ := strings.Cut(section, "\n")
	var meta generatedSummaryMetadata
	if err := json.Unmarshal([]byte(first), &meta); err != nil {
		t.Fatalf("generated summary metadata for %q is not JSON: %v\n%s", want.path, err, first)
	}
	if meta.Path != want.path || meta.Status != want.status || meta.Additions != want.additions || meta.Deletions != want.deletions {
		t.Fatalf("generated summary = %+v, want %+v", meta, want)
	}
	if !k16IsObjectID(meta.OldObjectID) {
		t.Fatalf("old object id %q is not a full object id", meta.OldObjectID)
	}
	if want.requireNewObjectID && !k16IsObjectID(meta.NewObjectID) {
		t.Fatalf("new object id %q is not a full object id", meta.NewObjectID)
	}
	if !meta.ContentOmitted {
		t.Fatalf("generated summary for %q does not mark its content omitted", want.path)
	}
	if !strings.Contains(section, "did not receive and did not examine") {
		t.Fatalf("generated summary for %q does not state the content was unexamined:\n%s", want.path, section)
	}
	patch := fmt.Sprintf("LSH_REVIEW_PATCH %d %s\n", lensContextManifestIndex(t, block, want.path), want.path)
	if strings.Contains(block, patch) {
		t.Fatalf("generated path %q still carries its patch", want.path)
	}
}

// replaceArgValue returns a copy of args whose value after the first name is
// value. A missing flag leaves the copy unchanged.
func replaceArgValue(args []string, name, value string) []string {
	out := append([]string{}, args...)
	if index := slices.Index(out, name); index >= 0 && index < len(out)-1 {
		out[index+1] = value
	}
	return out
}

func TestReviewLensContextEmitsFinishedReviewerBlockFromTwoTokens(t *testing.T) {
	reviewEnabledHome(t)
	repo, args, record, _ := newCandidateInspectionReview(t, "candidate\n", true)
	handle := k16FlagValue(t, args, "--repository-context")
	lens := k16FlagValue(t, args, "--lens")

	block := lensContextBlock(t, args, lens)
	lines := strings.SplitN(block, "\n", 3)
	if len(lines) < 3 {
		t.Fatalf("lens context is not a multi-line block:\n%s", block)
	}

	if !strings.HasPrefix(lines[0], "LSH_REVIEW_BINDING ") {
		t.Fatalf("line 1 = %q, want the binding line", lines[0])
	}
	decoder := json.NewDecoder(strings.NewReader(strings.TrimPrefix(lines[0], "LSH_REVIEW_BINDING ")))
	decoder.UseNumber()
	var binding map[string]any
	if err := decoder.Decode(&binding); err != nil {
		t.Fatalf("binding is not one-line JSON: %v", err)
	}
	keys := make([]string, 0, len(binding))
	for key := range binding {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	wantKeys := []string{"lens", "lineage", "order", "repository_context", "revision", "subject_hash", "target"}
	if !reflect.DeepEqual(keys, wantKeys) {
		t.Fatalf("binding keys = %v, want %v", keys, wantKeys)
	}
	if _, ok := binding["order"].(json.Number); !ok {
		t.Fatalf("binding order = %#v, want a JSON number", binding["order"])
	}
	if binding["lens"] != lens || binding["repository_context"] != handle {
		t.Fatalf("binding = %v, want lens %q and repository context %q", binding, lens, handle)
	}

	if !strings.HasPrefix(lines[1], "LSH_REVIEW_CONTEXT ") {
		t.Fatalf("line 2 = %q, want the capture context line", lines[1])
	}
	var preflight map[string]any
	if err := json.Unmarshal([]byte(strings.TrimPrefix(lines[1], "LSH_REVIEW_CONTEXT ")), &preflight); err != nil {
		t.Fatal(err)
	}
	if preflight["schema"] != "lsh.review-capture-preflight/v1" {
		t.Fatalf("capture context schema = %v", preflight["schema"])
	}
	if _, ok := preflight["repository_root"]; ok {
		t.Fatal("capture context discloses repository_root")
	}
	subject, ok := preflight["artifact_subject"].(map[string]any)
	if !ok {
		t.Fatalf("capture context artifact_subject = %#v", preflight["artifact_subject"])
	}
	if subject["subject_hash"] != binding["subject_hash"] {
		t.Fatalf("capture subject hash %v differs from binding %v", subject["subject_hash"], binding["subject_hash"])
	}
	revision, _ := subject["authority_revision"].(string)

	inspection := []string{
		"--cwd", repo, "--repository-context", handle, "--expected-revision", revision,
		"--lineage", record.State.LineageID, "--target", record.State.InitialSnapshot.Identity,
		"--lens", lens, "--order", "0",
	}
	inspect := func(extra ...string) string {
		t.Helper()
		var expected bytes.Buffer
		argv := append(append([]string{"inspect-candidate"}, inspection...), extra...)
		if err := RunReview(argv, &expected); err != nil {
			t.Fatalf("inspect-candidate %v: %v", extra, err)
		}
		return strings.TrimSpace(expected.String())
	}
	for _, section := range []struct{ header, operation string }{
		{"LSH_REVIEW_NAME_STATUS", "name-status"},
		{"LSH_REVIEW_NUMSTAT", "numstat"},
	} {
		want := section.header + "\n" + inspect("--operation", section.operation) + "\n" + section.header + "_END\n"
		if !strings.Contains(block, want) {
			t.Fatalf("block does not carry the %s inspection verbatim:\nwant %q\nblock:\n%s", section.operation, want, block)
		}
	}

	manifest, _ := preflight["changed_path_manifest"].([]any)
	if len(manifest) == 0 {
		t.Fatal("capture context has an empty changed-path manifest")
	}
	for index, raw := range manifest {
		entry, _ := raw.(map[string]any)
		path, _ := entry["path"].(string)
		want := fmt.Sprintf("LSH_REVIEW_PATCH %d %s\n", index, path) + inspect("--operation", "patch", "--path-index", fmt.Sprint(index)) + "\nLSH_REVIEW_PATCH_END\n"
		if !strings.Contains(block, want) {
			t.Fatalf("block does not carry the frozen patch of %q verbatim", path)
		}
	}
	if !strings.HasSuffix(block, "LSH_REVIEW_CONTEXT_END\n") {
		t.Fatal("block does not end with the context terminator")
	}
}

func TestReviewLensContextRefusesUnboundInput(t *testing.T) {
	reviewEnabledHome(t)
	_, args, _, _ := newCandidateInspectionReview(t, "candidate\n", true)
	lens := k16FlagValue(t, args, "--lens")

	withoutLens := lensContextArgv(args, "")
	withoutLens = withoutLens[:len(withoutLens)-2]
	cases := []struct {
		name string
		argv []string
		want string
	}{
		{"missing lens", append([]string{"lens-context"}, withoutLens...), "requires the exact provider-issued"},
		{"missing context", []string{"lens-context", "--lens", lens}, "requires the exact provider-issued"},
		{"malformed context", append([]string{"lens-context"}, lensContextArgv(replaceArgValue(args, "--repository-context", "not-a-handle"), lens)...), "rctx2_binding_unusable"},
		{"unknown context", append([]string{"lens-context"}, lensContextArgv(replaceArgValue(args, "--repository-context", "rctx1_"+strings.Repeat("0", 64)), lens)...), "rctx2_binding_unusable"},
		{"unselected lens", append([]string{"lens-context"}, lensContextArgv(args, "review-nonexistent")...), "lens_context_lens_not_selected"},
		{"positional", append(append([]string{"lens-context"}, lensContextArgv(args, lens)...), "HEAD"), "requires the exact provider-issued"},
		{"unknown flag", append(append([]string{"lens-context"}, lensContextArgv(args, lens)...), "--order", "0"), "flag provided but not defined"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var output bytes.Buffer
			err := RunReview(tc.argv, &output)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("lens-context %v error = %v, want it to contain %q", tc.argv, err, tc.want)
			}
			if strings.Contains(output.String(), "LSH_REVIEW_") {
				t.Fatalf("refused lens-context printed a block:\n%s", output.String())
			}
		})
	}
}

func TestNegotiatedStartRefusesOverBudgetCandidateWithoutPersistingAuthority(t *testing.T) {
	home := reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeOverByteBudgetLensContextCandidate(t, repo)
	root := reviewCLIAuthorityRoot(t, repo)
	authorityBefore := snapshotAuthorityTree(t, root)
	homeBefore := readLegacyAuthorityTree(t, home)

	output, err := k16RunNegotiatedStart(t, repo, "lens-context-budget")
	failure := k16RequireBudgetStartRefusal(t, err, true)
	if !strings.Contains(err.Error(), "no review authority was created") {
		t.Fatalf("START error = %v, want it to say no authority was created", err)
	}
	for _, want := range []string{"chained sequence of smaller reviewable commits", "lsh review status"} {
		if !strings.Contains(failure.Cause, want) {
			t.Fatalf("refusal cause = %q, want it to contain %q", failure.Cause, want)
		}
	}
	if strings.Contains(string(output), "LSH_REVIEW_") {
		t.Fatalf("refused START printed a reviewer block:\n%s", output)
	}
	if got := snapshotAuthorityTree(t, root); got != authorityBefore {
		t.Fatal("refused START changed the review authority tree")
	}
	if got := readLegacyAuthorityTree(t, home); !reflect.DeepEqual(got, homeBefore) {
		t.Fatal("refused START changed HOME")
	}
}

func TestNegotiatedStartRefusesOverBudgetDependencyLocks(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	body := strings.Repeat("oversized dependency evidence\n", 80000)
	writeReviewStartCandidate(t, repo, "package-lock.json", body, 0o644)
	writeReviewStartCandidate(t, repo, "nested/package-lock.json", body, 0o644)
	before := k16Porcelain(t, repo)

	output, err := k16RunNegotiatedStart(t, repo, "lock-budget")
	var failure *ReviewIntegrationFailureError
	if !errors.As(err, &failure) || failure.Failure.Code != "lens_context_budget_exceeded" || failure.Failure.MutationOutcome != ReviewMutationNotStarted {
		t.Fatalf("oversized dependency locks must refuse before authority creation: %v", err)
	}
	if strings.Contains(string(output), "LSH_REVIEW_") {
		t.Fatalf("refused START printed a reviewer block:\n%s", output)
	}
	if after := k16Porcelain(t, repo); after != before {
		t.Fatalf("refused START changed the worktree:\nbefore %q\nafter  %q", before, after)
	}
}

func TestNegotiatedStatusStopsDeterministicLensContextBudgetWithoutMutation(t *testing.T) {
	home := reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeOverByteBudgetLensContextCandidate(t, repo)
	record := startCompactAuthorityWithoutFacadeChecks(t, repo, "lens-context-status-budget")
	handle := deriveLensContextHandle(t, repo, record)
	root := reviewCLIAuthorityRoot(t, repo)
	before := readLegacyAuthorityTree(t, root)
	homeBefore := readLegacyAuthorityTree(t, home)
	worktreeBefore := k16Porcelain(t, repo)
	assertUnchanged := func(step string) {
		t.Helper()
		if !reflect.DeepEqual(readLegacyAuthorityTree(t, root), before) {
			t.Fatalf("%s changed the review authority tree", step)
		}
		if !reflect.DeepEqual(readLegacyAuthorityTree(t, home), homeBefore) {
			t.Fatalf("%s changed HOME", step)
		}
	}

	var ctxOut bytes.Buffer
	err := RunReview(k16LensContextArgs(repo, handle, record.State.LineageID, record.State.InitialSnapshot.Identity, record.State.CapturePhaseRevision, record.State.SelectedLenses[0]), &ctxOut)
	if err == nil || !strings.Contains(err.Error(), "lens_context_budget_exceeded") {
		t.Fatalf("lens-context error = %v, want lens_context_budget_exceeded", err)
	}
	if ctxOut.Len() != 0 {
		t.Fatalf("refused lens-context printed output:\n%s", ctxOut.String())
	}
	assertUnchanged("refused lens-context")

	status := explicitFrozenReviewingStatus(t, repo, record.State.LineageID)
	if status.Action != reviewtransaction.TargetStatusActionStop {
		t.Fatalf("status action = %q, want stop", status.Action)
	}
	next := status.NextTransition
	if next == nil || next.Kind != reviewNextTransitionStop || next.ReasonCode != "lens_context_budget_exceeded" || next.Execute != nil || next.Collect != nil {
		t.Fatalf("next transition = %+v, want a bare budget stop", next)
	}
	if status.Forecast == nil || status.Forecast.Horizon != ForecastHorizonTerminal {
		t.Fatalf("forecast = %+v, want a terminal horizon", status.Forecast)
	}
	if status.Authority == nil || status.Authority.Revision != record.Revision || status.Authority.State != reviewtransaction.StateReviewing {
		t.Fatalf("authority = %+v, want revision %q reviewing", status.Authority, record.Revision)
	}
	if status.Frozen == nil || status.Frozen.CorrectionBudget != record.State.CorrectionBudget {
		t.Fatalf("frozen = %+v, want correction budget %d", status.Frozen, record.State.CorrectionBudget)
	}

	assertUnchanged("budget STATUS")
	if after := k16Porcelain(t, repo); after != worktreeBefore {
		t.Fatalf("budget STATUS changed the worktree:\nbefore %q\nafter  %q", worktreeBefore, after)
	}
}

func TestNegotiatedStatusReoffersEmptyReviewerResultWithoutBudgetTerminal(t *testing.T) {
	reviewModeHome(t)
	repo, started, _, record := newArtifactReview(t, false)
	path := filepath.Join(t.TempDir(), "empty-reviewer-result.json")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	args := []string{"--cwd", repo, "--lineage", started.LineageID, "--target", record.State.InitialSnapshot.Identity, "--lens", record.State.SelectedLenses[0], "--order", "0", "--input", path}
	if err := RunReviewCaptureResult(args, io.Discard); err == nil {
		t.Fatal("capture of an empty reviewer result succeeded")
	}

	status := explicitFrozenReviewingStatus(t, repo, started.LineageID)
	next := status.NextTransition
	if next == nil || next.Kind != reviewNextTransitionCollect || next.ReasonCode != "reviewer_results_required" {
		t.Fatalf("next transition = %+v, want the reviewer result collect", next)
	}
	if next.Collect == nil || len(next.Collect.Inputs) != 1 || next.Collect.Inputs[0].Name != "reviewer_result" {
		t.Fatalf("collect = %+v, want exactly one reviewer_result input", next.Collect)
	}
}

func TestReviewLensContextDependencyLocksKeepFrozenPatches(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	paths := []string{"package-lock.json", "nested/npm-shrinkwrap.json", "pnpm-lock.yaml", "yarn.lock", "go.sum", "Cargo.lock"}
	for _, path := range paths {
		writeReviewStartCandidate(t, repo, path, "base dependency marker\n", 0o644)
	}
	runReviewCLIGit(t, repo, "commit", "-qm", "base dependency locks")
	for _, path := range paths {
		writeReviewStartCandidate(t, repo, path, "candidate dependency marker\n", 0o644)
	}

	started := runNegotiatedReviewStart(t, repo, "dependency-lock-evidence")
	for _, path := range paths {
		writeReviewStartCandidate(t, repo, path, "live dependency marker\n", 0o644)
	}

	block := lensContextBlock(t, []string{
		"--cwd", repo,
		"--repository-context", started.RepositoryContext.Handle,
		"--lineage", started.LineageID,
		"--target", started.RepositoryContext.TargetIdentity,
		"--expected-revision", started.RepositoryContext.Revision,
	}, started.SelectedLenses[0])

	for _, path := range paths {
		header := fmt.Sprintf("LSH_REVIEW_PATCH %d %s", lensContextManifestIndex(t, block, path), path)
		_, rest, found := strings.Cut(block, header+"\n")
		if !found {
			t.Fatalf("dependency lock %q lost its full frozen patch", path)
		}
		patch, _, found := strings.Cut(rest, "\nLSH_REVIEW_PATCH_END\n")
		if !found {
			t.Fatalf("dependency lock %q patch is not terminated", path)
		}
		if !strings.Contains(patch, "-base dependency marker") || !strings.Contains(patch, "+candidate dependency marker") {
			t.Fatalf("dependency lock %q patch is not the frozen change:\n%s", path, patch)
		}
		if strings.Contains(patch, "live dependency marker") {
			t.Fatalf("dependency lock %q patch leaked live bytes:\n%s", path, patch)
		}
		if _, ok := lensContextGeneratedSection(block, path); ok {
			t.Fatalf("dependency lock %q was summarized instead of patched", path)
		}
	}

	manifest, _ := lensContextPreflight(t, block)["changed_path_manifest"].([]any)
	for _, raw := range manifest {
		entry, _ := raw.(map[string]any)
		if entry["generated"] != true {
			t.Fatalf("manifest entry %v is not marked generated", entry)
		}
	}
}

func TestReviewLensContextSummarizesGeneratedPathsAndOmitsTheirPatches(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeGeneratedSummaryCandidateFixture(t, repo)
	block := runGeneratedSummaryLensContext(t, repo, "generated-summary")

	golden := "internal/render/testdata/golden/rendered.golden"
	t.Run(golden, func(t *testing.T) {
		assertGeneratedSummary(t, block, generatedSummaryExpectation{path: golden, status: "A", additions: 1, deletions: 0, requireNewObjectID: true})
	})

	for _, lock := range []struct{ path, marker string }{
		{"go.sum", "+new dependency line"},
		{"web/package-lock.json", "+package-lock line"},
	} {
		header := fmt.Sprintf("LSH_REVIEW_PATCH %d %s\n", lensContextManifestIndex(t, block, lock.path), lock.path)
		if !strings.Contains(block, header) || !strings.Contains(block, lock.marker) {
			t.Fatalf("lockfile %q lost its patch or marker %q", lock.path, lock.marker)
		}
	}
	token := "internal/auth/token.go"
	if header := fmt.Sprintf("LSH_REVIEW_PATCH %d %s\n", lensContextManifestIndex(t, block, token), token); !strings.Contains(block, header) || !strings.Contains(block, "+func Token() string") {
		t.Fatalf("authored path %q lost its patch", token)
	}

	manifest, _ := lensContextPreflight(t, block)["changed_path_manifest"].([]any)
	for _, raw := range manifest {
		entry, _ := raw.(map[string]any)
		generated, _ := entry["generated"].(bool)
		if want := entry["path"] != token; generated != want {
			t.Fatalf("manifest entry %v generated = %t, want %t", entry, generated, want)
		}
	}

	instruction, ok := lensContextSection(block, "LSH_REVIEW_INSTRUCTION")
	if !ok {
		t.Fatal("block has no reviewer instruction")
	}
	for _, want := range []string{"generated", "content hunks"} {
		if !strings.Contains(instruction, want) {
			t.Fatalf("instruction does not mention %q:\n%s", want, instruction)
		}
	}
	if strings.Contains(instruction, "changed paths are present in full") {
		t.Fatalf("instruction still claims every changed path is present in full:\n%s", instruction)
	}
}

func TestReviewLensContextGeneratedSummaryKeepsDeletionEvidenceAndNearMissPatches(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "yarn.lock", strings.Repeat("yarn dependency line\n", 80), 0o644)
	runReviewCLIGit(t, repo, "commit", "-qm", "base yarn lockfile")
	runReviewCLIGit(t, repo, "rm", "-q", "--", "yarn.lock")
	writeReviewStartCandidate(t, repo, "tools/go.mod", "module example.com/tools\n\ngo 1.22\n", 0o644)
	writeReviewStartCandidate(t, repo, "docs/yarn.lock.example", "# authored example, not a lockfile\n", 0o644)

	block := runGeneratedSummaryLensContext(t, repo, "generated-summary-deletion")

	if header := fmt.Sprintf("LSH_REVIEW_PATCH %d yarn.lock\n", lensContextManifestIndex(t, block, "yarn.lock")); !strings.Contains(block, header) {
		t.Fatal("deleted lockfile lost its patch")
	}
	if !strings.Contains(block, "deleted file mode") {
		t.Fatal("deleted lockfile patch does not show the deletion")
	}
	if got := strings.Count(block, "-yarn dependency line\n"); got != 80 {
		t.Fatalf("deleted lockfile patch carries %d removed lines, want 80", got)
	}
	for _, path := range []string{"tools/go.mod", "docs/yarn.lock.example"} {
		if _, ok := lensContextGeneratedSection(block, path); ok {
			t.Fatalf("near-miss path %q was summarized as generated", path)
		}
		if header := fmt.Sprintf("LSH_REVIEW_PATCH %d %s\n", lensContextManifestIndex(t, block, path), path); !strings.Contains(block, header) {
			t.Fatalf("near-miss path %q lost its patch", path)
		}
	}
}

func TestReviewLensContextAfterCollectionClosesNamesTheFindingsSurface(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	started := startHighRiskCLIReview(t, repo)
	for order := 0; order < 3; order++ {
		var discard bytes.Buffer
		captureCleanCLIReviewerResult(t, repo, started, order, &discard)
	}
	var discard bytes.Buffer
	captureCLIReviewerResultWithFindings(t, repo, started, 3, []facadeFinding{{
		ID:                "R3-001",
		Location:          "internal/auth/session.go:4",
		Severity:          "CRITICAL",
		Claim:             "the candidate introduces an observable authentication failure",
		ProofRefs:         []string{"the changed line deterministically causes the reproduced failure"},
		EvidenceClass:     reviewtransaction.EvidenceDeterministic,
		CausalDisposition: reviewtransaction.CausalIntroduced,
	}}, &discard)
	corroborateRefuterClaimsForTest(t, repo, started.LineageID)

	ctx := context.Background()
	store, err := reviewtransaction.CompactAuthoritativeStore(ctx, repo, started.LineageID)
	if err != nil {
		t.Fatal(err)
	}
	record, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if record.State.State != reviewtransaction.StateCorrectionRequired {
		t.Fatalf("state = %q, want correction_required", record.State.State)
	}
	handle, err := reviewtransaction.DeriveReviewRepositoryContextHandle(ctx, repo, reviewtransaction.ReviewRepositoryContextBinding{
		LineageID:      started.LineageID,
		TargetIdentity: started.TargetIdentity,
		Revision:       record.State.CapturePhaseRevision,
	})
	if err != nil {
		t.Fatal(err)
	}

	err = RunReview(k16LensContextArgs(repo, handle, started.LineageID, started.TargetIdentity, record.State.CapturePhaseRevision, started.SelectedLenses[0]), io.Discard)
	var lensErr *reviewLensContextError
	if !errors.As(err, &lensErr) || lensErr.Code != "lens_context_unavailable_after_collection" {
		t.Fatalf("lens-context after collection = %v, want lens_context_unavailable_after_collection", err)
	}
	for _, want := range []string{"next_transition.correction_request.findings", reviewNextTransitionRefreshCommand} {
		if !strings.Contains(lensErr.Action, want) {
			t.Fatalf("action %q does not name %q", lensErr.Action, want)
		}
	}
}

func TestReviewLensContextLeavesRepositoryUntouched(t *testing.T) {
	reviewEnabledHome(t)
	repo, args, _, _ := newCandidateInspectionReview(t, "candidate\n", true)
	lens := k16FlagValue(t, args, "--lens")
	state := func() [2]string {
		return [2]string{k16Porcelain(t, repo), runReviewCLIGit(t, repo, "rev-parse", "HEAD")}
	}
	before := state()
	lensContextBlock(t, args, lens)
	if after := state(); after != before {
		t.Fatalf("lens-context changed the repository:\nbefore %q\nafter  %q", before, after)
	}
}

func TestReviewLensContextIsEphemeralAndDoesNotPersistDeliveryState(t *testing.T) {
	reviewEnabledHome(t)
	repo, args, record, _ := newCandidateInspectionReview(t, "candidate\n", true)
	lens := k16FlagValue(t, args, "--lens")
	store, err := reviewtransaction.CompactAuthoritativeStore(context.Background(), repo, record.State.LineageID)
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(store.StatePath())
	if err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := RunReview(append([]string{"lens-context"}, lensContextArgv(args, lens)...), &out); err != nil {
		t.Fatal(err)
	}
	if out.Len() == 0 {
		t.Fatal("lens-context printed nothing")
	}
	after, err := os.ReadFile(store.StatePath())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after, before) {
		t.Fatal("lens-context rewrote the compact authority state")
	}
	if _, err := os.Stat(filepath.Join(store.Dir, "lens-contexts")); !os.IsNotExist(err) {
		t.Fatalf("lens-context persisted delivery state: %v", err)
	}
}

func TestReviewLensContextStandsAloneAsTheReviewerInstruction(t *testing.T) {
	reviewEnabledHome(t)
	_, args, record, _ := newCandidateInspectionReview(t, "candidate\n", true)
	for _, lens := range record.State.SelectedLenses {
		t.Run(lens, func(t *testing.T) {
			block := lensContextBlock(t, args, lens)
			instruction, ok := lensContextSection(block, "LSH_REVIEW_INSTRUCTION")
			if !ok {
				t.Fatal("block has no reviewer instruction")
			}
			title, focus, ok := reviewtransaction.LensMandate(lens)
			if !ok {
				t.Fatalf("lens %q has no mandate", lens)
			}
			for _, want := range []string{
				title, focus,
				"complete and only",
				"working tree",
				"complete unique unordered set",
				"path:line or path:start-end",
				"exactly as it appears in the changed-path manifest",
				"host:port",
				"validated against the frozen repository",
				"entirely within lines this candidate changed",
				"one unchanged context line in the span",
				"never reproduce that token",
				"describe it in words and cite the manifest file and line",
			} {
				if !strings.Contains(instruction, want) {
					t.Fatalf("instruction does not contain %q:\n%s", want, instruction)
				}
			}
			if strings.Contains(instruction, "subject_hash") {
				t.Fatalf("instruction mentions subject_hash:\n%s", instruction)
			}
			schema, ok := lensContextSection(block, "LSH_REVIEW_RESULT_SCHEMA")
			if !ok {
				t.Fatal("block has no result schema")
			}
			if strings.TrimSpace(schema) != strings.TrimSpace(reviewtransaction.ReviewerResultSchema) {
				t.Fatalf("result schema differs from the published reviewer schema:\n%s", schema)
			}
			if strings.Index(block, "LSH_REVIEW_INSTRUCTION") > strings.Index(block, "LSH_REVIEW_NAME_STATUS") {
				t.Fatal("instruction appears after the evidence")
			}
			if !strings.HasSuffix(block, "LSH_REVIEW_CONTEXT_END\n") {
				t.Fatal("block does not end with the context terminator")
			}
		})
	}
}

func TestReviewLensContextInstructionAppliesSeverityRules(t *testing.T) {
	reviewEnabledHome(t)
	_, args, _, _ := newCandidateInspectionReview(t, "candidate\n", true)
	block := lensContextBlock(t, args, k16FlagValue(t, args, "--lens"))
	instruction, ok := lensContextSection(block, "LSH_REVIEW_INSTRUCTION")
	if !ok {
		t.Fatal("block has no reviewer instruction")
	}
	for _, want := range []string{
		"must be caused by this change",
		"does not already happen at the baseline",
		"reachable with realistic input",
		"was not asked to change",
		"out-of-domain values",
		"at most WARNING",
		"ignoring an explicit option or argument while reporting success",
		"unrequested changes to existing command output or messages",
		"must also name its observable harm",
		"a concrete violation of the requested behavior",
		"a regression on input or state that was valid at the baseline",
		"is not harm by itself and is at most WARNING",
		"at most WARNING unless the finding also shows a concrete violation of the requested behavior or a regression on input or state that was valid at the baseline.",
		"is a regression even when nothing prohibited it",
		"is not a regression merely because its results differ from the baseline",
	} {
		if !strings.Contains(instruction, want) {
			t.Fatalf("instruction does not contain %q:\n%s", want, instruction)
		}
	}
}

func TestNegotiatedStartLeavesNoAuthorityStatusCanOnlyRefuse(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeLensContextPathFixture(t, repo, 60)
	started := runNegotiatedReviewStart(t, repo, "large-candidate-reviewable")
	if len(started.SelectedLenses) == 0 {
		t.Fatal("START selected no lenses")
	}
	status := explicitFrozenReviewingStatus(t, repo, started.LineageID)
	if status.NextTransition == nil || status.NextTransition.Kind == reviewNextTransitionStop {
		t.Fatalf("next transition = %+v, want a non-stop transition", status.NextTransition)
	}
}

func TestReviewLensContextAdmitsManyPathsFarUnderByteBudget(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeLensContextPathFixture(t, repo, 33)
	started := runNegotiatedReviewStart(t, repo, "lens-context-small-paths")
	var output bytes.Buffer
	argv := k16LensContextArgs(repo, started.RepositoryContext.Handle, started.LineageID, started.RepositoryContext.TargetIdentity, started.RepositoryContext.Revision, started.SelectedLenses[0])
	if err := RunReview(argv, &output); err != nil {
		t.Fatal(err)
	}
	if output.Len() > reviewLensContextByteBudget/8 {
		t.Fatalf("33-path reviewer block = %d bytes, want at most %d", output.Len(), reviewLensContextByteBudget/8)
	}
	t.Logf("33-path reviewer block = %d bytes of the %d byte budget", output.Len(), reviewLensContextByteBudget)
}
