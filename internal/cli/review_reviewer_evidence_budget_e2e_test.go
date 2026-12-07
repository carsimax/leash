package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// writeRuntimeBudgetUnderCandidate writes a candidate well under the runtime
// cap (116,000 bytes).
func writeRuntimeBudgetUnderCandidate(t *testing.T, repo string) int64 {
	t.Helper()
	return writeRuntimeBudgetCandidate(t, repo, "runtime-budget-under.txt", 4000)
}

// writeRuntimeBudgetManyPathCandidate writes paths files that are each small
// but together sit between the runtime cap and the ceiling.
func writeRuntimeBudgetManyPathCandidate(t *testing.T, repo string, paths int) int64 {
	t.Helper()
	body := strings.Repeat("runtime budget evidence line\n", 200)
	var total int64
	for index := 0; index < paths; index++ {
		name := fmt.Sprintf("docs/plan-%02d.md", index)
		if index < 13 {
			name = fmt.Sprintf("internal/plan%02d/plan.go", index)
		}
		writeReviewStartCandidate(t, repo, name, body, 0o644)
		info, err := os.Stat(filepath.Join(repo, name))
		if err != nil {
			t.Fatal(err)
		}
		total += info.Size()
	}
	if total <= reviewRuntimeBudgetTestCapBytes || total >= reviewRuntimeBudgetTestCeilingBytes {
		t.Fatalf("many-path fixture is %d bytes; it must sit over %d and under %d", total, reviewRuntimeBudgetTestCapBytes, reviewRuntimeBudgetTestCeilingBytes)
	}
	return total
}

// writeRuntimeBudgetEscapedCandidate writes raw bytes under the cap whose JSON
// escaping pushes them over it.
func writeRuntimeBudgetEscapedCandidate(t *testing.T, repo string) int64 {
	t.Helper()
	name := "runtime-budget-escaped.txt"
	writeReviewStartCandidate(t, repo, name, strings.Repeat(strings.Repeat("\"", 28)+"\n", 5000), 0o644)
	info, err := os.Stat(filepath.Join(repo, name))
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() >= reviewRuntimeBudgetTestCapBytes {
		t.Fatalf("escaped fixture is %d raw bytes; it must stay under %d", info.Size(), reviewRuntimeBudgetTestCapBytes)
	}
	return info.Size()
}

// requireStartLensBudgetRefusal requires that START refused on the lens
// budget, printed exactly its typed failure, and never asked for consent.
func requireStartLensBudgetRefusal(t *testing.T, err error, stdout []byte) ReviewIntegrationFailure {
	t.Helper()
	if bytes.Contains(stdout, []byte(`"consent_required"`)) {
		question := decodeConsentQuestion(t, stdout)
		t.Fatalf("START requested consent before refusing: schema=%s blocking=%t risk=%s error=%v", question.Schema, question.Blocking, question.RiskLevel, err)
	}
	var failure *ReviewIntegrationFailureError
	if !errors.As(err, &failure) {
		t.Fatalf("START = %v, want a typed budget refusal", err)
	}
	var envelope ReviewIntegrationFailure
	decodeStrictReviewJSON(t, stdout, &envelope)
	if !reflect.DeepEqual(envelope, failure.Failure) {
		t.Fatalf("printed refusal %+v differs from the returned failure %+v", envelope, failure.Failure)
	}
	if envelope.Code != "lens_context_budget_exceeded" ||
		envelope.MutationOutcome != ReviewMutationNotStarted ||
		envelope.Phase != "preflight" ||
		envelope.NextAction != "stop" ||
		envelope.AuthorityApplicability != "not_evaluated" {
		t.Fatalf("START refusal = %+v, want a not_started preflight budget stop", envelope)
	}
	t.Logf("START refused with %s (%s)", envelope.Code, envelope.MutationOutcome)
	return envelope
}

// k16AuthorityAndHomeGuard snapshots the authority tree and HOME and returns
// a check that both are unchanged.
func k16AuthorityAndHomeGuard(t *testing.T, repo, home string) func() {
	t.Helper()
	root := reviewCLIAuthorityRoot(t, repo)
	authorityBefore := snapshotAuthorityTree(t, root)
	homeBefore := readLegacyAuthorityTree(t, home)
	return func() {
		t.Helper()
		if snapshotAuthorityTree(t, root) != authorityBefore {
			t.Fatal("refused START changed the review authority tree")
		}
		if !reflect.DeepEqual(readLegacyAuthorityTree(t, home), homeBefore) {
			t.Fatal("refused START changed HOME")
		}
	}
}

func TestNegotiatedStartRuntimeBudgetRefusesOver200KiBCandidateWithoutAuthority(t *testing.T) {
	home := reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeRuntimeBudgetOverCandidate(t, repo)
	unchanged := k16AuthorityAndHomeGuard(t, repo, home)

	output, err := k16RunNegotiatedStart(t, repo, "runtime-budget-start")
	k16RequireBudgetStartRefusal(t, err, true)
	if !strings.Contains(err.Error(), "no review authority was created") {
		t.Fatalf("START error = %v, want it to say no authority was created", err)
	}
	if strings.Contains(string(output), "LSH_REVIEW_") {
		t.Fatalf("refused START printed a reviewer block:\n%s", output)
	}
	unchanged()
}

func TestNegotiatedStatusRuntimeBudgetClassifiesLegacyOverBudgetLineage(t *testing.T) {
	home := reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeRuntimeBudgetOverCandidate(t, repo)
	record := startCompactAuthorityWithoutFacadeChecks(t, repo, "runtime-budget-status-legacy")
	handle := deriveLensContextHandle(t, repo, record)
	root := reviewCLIAuthorityRoot(t, repo)
	before := readLegacyAuthorityTree(t, root)
	homeBefore := readLegacyAuthorityTree(t, home)
	assertUnchanged := func(step string) {
		t.Helper()
		if !reflect.DeepEqual(readLegacyAuthorityTree(t, root), before) {
			t.Fatalf("%s changed the review authority tree", step)
		}
		if !reflect.DeepEqual(readLegacyAuthorityTree(t, home), homeBefore) {
			t.Fatalf("%s changed HOME", step)
		}
	}

	var stdout bytes.Buffer
	err := RunReview(k16LensContextArgs(repo, handle, record.State.LineageID, record.State.InitialSnapshot.Identity, record.State.CapturePhaseRevision, record.State.SelectedLenses[0]), &stdout)
	if err == nil || !strings.Contains(err.Error(), "lens_context_budget_exceeded") {
		t.Fatalf("lens-context error = %v, want lens_context_budget_exceeded", err)
	}
	if stdout.Len() != 0 {
		t.Fatalf("refused lens-context printed output:\n%s", stdout.String())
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
	assertUnchanged("budget STATUS")
}

func TestNegotiatedStartRuntimeBudgetAdmitsCandidateUnder200KiB(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeRuntimeBudgetUnderCandidate(t, repo)
	started := runNegotiatedReviewStart(t, repo, "runtime-budget-under")
	var output bytes.Buffer
	argv := k16LensContextArgs(repo, started.RepositoryContext.Handle, started.LineageID, started.RepositoryContext.TargetIdentity, started.RepositoryContext.Revision, started.SelectedLenses[0])
	if err := RunReview(argv, &output); err != nil {
		t.Fatal(err)
	}
	if output.Len() == 0 || output.Len() > 204800 {
		t.Fatalf("reviewer block = %d bytes, want 1 to 204800", output.Len())
	}
}

func TestNegotiatedStartRuntimeBudgetRefusesManySmallPathsInAggregate(t *testing.T) {
	home := reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeRuntimeBudgetManyPathCandidate(t, repo, 84)
	unchanged := k16AuthorityAndHomeGuard(t, repo, home)

	_, err := k16RunNegotiatedStart(t, repo, "runtime-budget-many-paths")
	k16RequireBudgetStartRefusal(t, err, false)
	unchanged()
}

func TestNegotiatedStartAdmitsGeneratedDominatedCandidateEveryRoleCanMaterialize(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	golden := "testdata/golden/review-runtime.golden"
	writeReviewStartCandidate(t, repo, golden, strings.Repeat("generated fixture entry with opaque content that is irrelevant to authored review evidence\n", 5000), 0o644)
	writeReviewStartCandidate(t, repo, "internal/auth/token.go", "package auth\n\nfunc Token() string { return \"candidate\" }\n", 0o644)
	info, err := os.Stat(filepath.Join(repo, golden))
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() <= 204800 {
		t.Fatalf("generated golden is %d bytes; it must exceed the runtime budget", info.Size())
	}

	started := runNegotiatedReviewStart(t, repo, "runtime-budget-generated")
	if len(started.SelectedLenses) == 0 {
		t.Fatal("START selected no lenses")
	}

	ctx := context.Background()
	snapshot, err := reviewtransaction.SnapshotBuilder{Repo: repo}.Build(ctx, reviewtransaction.Target{Kind: reviewtransaction.TargetCurrentChanges, IntendedUntracked: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	evidence, err := reviewProviderMaterializeEvidence(ctx, repo, "claude-code", snapshot)
	if err != nil {
		t.Fatalf("materialize evidence: %v", err)
	}
	total := 0
	for _, item := range evidence {
		total += len(item.Path) + len(item.Content)
	}
	if total > 204800 {
		t.Fatalf("materialized evidence is %d bytes, over the 204800 byte runtime budget", total)
	}
}

func TestNegotiatedStartRuntimeBudgetRefusesEscapedOverBudgetCandidate(t *testing.T) {
	home := reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeRuntimeBudgetEscapedCandidate(t, repo)
	unchanged := k16AuthorityAndHomeGuard(t, repo, home)

	_, err := k16RunNegotiatedStart(t, repo, "runtime-budget-escaped")
	k16RequireBudgetStartRefusal(t, err, true)
	unchanged()
}

func TestNegotiatedStartRuntimeBudgetRefusesOverBudgetFrozenPolicy(t *testing.T) {
	home := reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeRuntimeBudgetCandidate(t, repo, "runtime-budget-policy.txt", 200)
	policy := filepath.Join(t.TempDir(), "policy.md")
	if err := os.WriteFile(policy, []byte(strings.Repeat("frozen review policy line\n", 5000)), 0o644); err != nil {
		t.Fatal(err)
	}
	unchanged := k16AuthorityAndHomeGuard(t, repo, home)

	_, err := k16RunNegotiatedStart(t, repo, "runtime-budget-policy", "--policy", policy)
	k16RequireBudgetStartRefusal(t, err, false)
	unchanged()
}

func TestCommittedStartChecksLensBudgetBeforeConsent(t *testing.T) {
	home := reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	base := strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", "HEAD"))
	writeRuntimeBudgetOverCandidate(t, repo)
	runReviewCLIGit(t, repo, "commit", "-qm", "large committed change")
	writeReviewStartCandidate(t, repo, "scripts/deploy.sh", "echo deploy\n", 0o644)
	runReviewCLIGit(t, repo, "commit", "-qm", "high-risk committed change")

	args := boundNegotiatedStartArgs(t, []string{"start", "--contract", ReviewIntegrationContractV2, "--cwd", repo, "--base-ref", base, "--lineage", "review-budget-before-consent"})
	store := filepath.Dir(reviewCLIAuthorityRoot(t, repo))

	for _, mode := range []string{"relay", "granted", "interactive"} {
		t.Run(mode, func(t *testing.T) {
			startArgs := append([]string{}, args...)
			if mode != "interactive" {
				startArgs = append(startArgs, "--consent", mode)
			}
			console := stubReviewConsole(t, mode == "interactive", "1\n")
			stderr := captureReviewProcessStderr(t)
			storeBefore := snapshotAuthorityTree(t, store)
			homeBefore := snapshotAuthorityTree(t, home)

			var stdout bytes.Buffer
			err := RunReview(startArgs, &stdout)
			if text := stderr(); text != "" {
				t.Errorf("over-budget START wrote to stderr: %s", text)
			}
			if console.Len() != 0 {
				t.Errorf("over-budget START prompted the console: %s", console.String())
			}
			if snapshotAuthorityTree(t, store) != storeBefore || snapshotAuthorityTree(t, home) != homeBefore {
				t.Errorf("over-budget START wrote review state")
			} else {
				t.Log("over-budget START left review state and HOME untouched")
			}

			envelope := requireStartLensBudgetRefusal(t, err, stdout.Bytes())
			if mode != "relay" {
				return
			}

			_, rest, found := strings.Cut(envelope.Cause, "by running `")
			command, _, closed := strings.Cut(rest, "`")
			want := "lsh review status --contract " + ReviewIntegrationContractV2 + " --next-transition --base-ref HEAD~1 --committed-only"
			if !found || !closed || command != want {
				t.Fatalf("refusal cause %q does not name the refresh command %q", envelope.Cause, want)
			}
			t.Chdir(repo)
			words, err := SplitPrintedCommandWords(command)
			if err != nil {
				t.Fatal(err)
			}
			var statusOut bytes.Buffer
			if err := RunReview(words[2:], &statusOut); err != nil {
				t.Fatalf("printed refresh command failed: %v", err)
			}
			var status ReviewTargetStatusResult
			decodeStrictReviewJSON(t, statusOut.Bytes(), &status)
			if status.NextTransition == nil || status.NextTransition.Execute == nil {
				t.Fatalf("refreshed status next transition = %+v, want an executable transition", status.NextTransition)
			}

			questionOut := runConsentRelayStart(t, invocationArgs(t, status.NextTransition.Execute.Command))
			question := decodeConsentQuestion(t, questionOut.Bytes())
			if err := question.Validate(); err != nil {
				t.Fatalf("consent question is invalid: %v", err)
			}
			if question.Action != "consent_required" || !question.Blocking || question.ChangedFiles != 1 {
				t.Fatalf("consent question = %+v, want a blocking consent_required over one file", question)
			}
			if console.Len() != 0 || snapshotAuthorityTree(t, store) != storeBefore || snapshotAuthorityTree(t, home) != homeBefore {
				t.Fatal("refresh and consent relay wrote review state or prompted the console")
			}
		})
	}
}

func TestLiveStartChecksLensBudgetBeforeConsent(t *testing.T) {
	cases := []struct {
		name       string
		projection string
		xy         string
	}{
		{"staged", "staged", "M."},
		{"unstaged", "workspace", ".M"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := reviewEnabledHome(t)
			repo := initReviewCLIRepo(t)
			size := writeRuntimeBudgetCandidate(t, repo, "tracked.txt", 14000)
			if size <= reviewRuntimeBudgetTestCapBytes || size >= reviewRuntimeBudgetTestCeilingBytes {
				t.Fatalf("tracked fixture is %d bytes; it must sit over %d and under %d", size, reviewRuntimeBudgetTestCapBytes, reviewRuntimeBudgetTestCeilingBytes)
			}
			if tc.name == "staged" {
				runReviewCLIGit(t, repo, "add", "--", "tracked.txt")
			}
			args := boundNegotiatedStartArgs(t, []string{"start", "--contract", ReviewIntegrationContractV2, "--cwd", repo, "--projection", tc.projection, "--lineage", "review-live-budget-before-consent", "--consent", "relay"})

			console := stubReviewConsole(t, true, "1\n")
			stderr := captureReviewProcessStderr(t)
			store := filepath.Dir(reviewCLIAuthorityRoot(t, repo))
			storeBefore := snapshotAuthorityTree(t, store)
			homeBefore := snapshotAuthorityTree(t, home)

			status := func() string {
				return runReviewCLIGit(t, repo, "--no-optional-locks", "status", "--porcelain=v2", "--untracked-files=all")
			}
			fileHashes := func() string {
				return runReviewCLIGit(t, repo, "hash-object", "--no-filters", "--", ".git/index", ".git/HEAD", "tracked.txt")
			}
			statusBefore := status()
			if !strings.HasPrefix(statusBefore, "1 "+tc.xy+" ") || strings.Count(statusBefore, "\n") != 1 {
				t.Fatalf("fixture status = %q, want one %s entry", statusBefore, tc.xy)
			}
			// write-tree may store a cache tree in the index, so the index is
			// hashed only after it ran.
			treeBefore := runReviewCLIGit(t, repo, "write-tree")
			headBefore := runReviewCLIGit(t, repo, "rev-parse", "HEAD")
			hashesBefore := fileHashes()

			var stdout bytes.Buffer
			err := RunReview(args, &stdout)
			if text := stderr(); text != "" {
				t.Errorf("over-budget START wrote to stderr: %s", text)
			}
			if console.Len() != 0 {
				t.Errorf("over-budget START prompted the console: %s", console.String())
			}
			if snapshotAuthorityTree(t, store) != storeBefore || snapshotAuthorityTree(t, home) != homeBefore {
				t.Errorf("over-budget START wrote review state")
			}
			if got := fileHashes(); got != hashesBefore {
				t.Errorf("file hashes changed:\nbefore %s\nafter  %s", hashesBefore, got)
			}
			if got := status(); got != statusBefore {
				t.Errorf("status changed:\nbefore %q\nafter  %q", statusBefore, got)
			}
			if got := runReviewCLIGit(t, repo, "write-tree"); got != treeBefore {
				t.Errorf("index tree changed: %s -> %s", treeBefore, got)
			}
			if got := runReviewCLIGit(t, repo, "rev-parse", "HEAD"); got != headBefore {
				t.Errorf("HEAD changed: %s -> %s", headBefore, got)
			}

			requireStartLensBudgetRefusal(t, err, stdout.Bytes())
		})
	}
}
