package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	rt "github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// assertNegotiatedStartFrozenContext requires that a negotiated START carries
// the frozen trees and manifest the authority's initial snapshot yields.
func assertNegotiatedStartFrozenContext(t *testing.T, repo string, result ReviewIntegrationStartResult) {
	t.Helper()
	if result.BaseTree == "" || result.CandidateTree == "" || result.ChangedPathManifest == nil {
		t.Fatalf("START lacks frozen context: base %q candidate %q manifest %v", result.BaseTree, result.CandidateTree, result.ChangedPathManifest)
	}
	_, record := loadReviewLineage(t, repo, result.LineageID)
	want, err := rt.SnapshotBuilder{Repo: repo}.FrozenCandidateContext(context.Background(), record.State.InitialSnapshot)
	if err != nil {
		t.Fatalf("rebuild frozen context: %v", err)
	}
	if result.BaseTree != want.BaseTree || result.CandidateTree != want.CandidateTree {
		t.Fatalf("START trees %s/%s, frozen %s/%s", result.BaseTree, result.CandidateTree, want.BaseTree, want.CandidateTree)
	}
	if !reflect.DeepEqual(*result.ChangedPathManifest, want.ChangedPathManifest) {
		t.Fatalf("START manifest %+v, frozen %+v", *result.ChangedPathManifest, want.ChangedPathManifest)
	}
}

// completeNegotiatedStartReview captures one reviewer result per selected
// lens. A clean review reports nothing and must burn the approved authority;
// otherwise the last lens reports one CRITICAL finding.
func completeNegotiatedStartReview(t *testing.T, repo string, started ReviewIntegrationStartResult, clean bool) {
	t.Helper()
	if started.RepositoryContext == nil {
		t.Fatal("START published no repository context")
	}
	handle := ReviewFacadeStartResult{
		LineageID:      started.LineageID,
		TargetIdentity: started.RepositoryContext.TargetIdentity,
		SelectedLenses: started.SelectedLenses,
	}
	for order := range started.SelectedLenses {
		findings := []facadeFinding{}
		if !clean && order == len(started.SelectedLenses)-1 {
			findings = []facadeFinding{{
				Location:          "tracked.txt:1",
				Severity:          "CRITICAL",
				Claim:             "candidate requires correction",
				ProofRefs:         []string{"tracked.txt:1 changed hunk"},
				EvidenceClass:     rt.EvidenceDeterministic,
				CausalDisposition: rt.CausalIntroduced,
			}}
		}
		captureCLIReviewerResultWithFindings(t, repo, handle, order, findings, &bytes.Buffer{})
	}
	if clean {
		store, err := rt.CompactAuthoritativeStore(context.Background(), repo, started.LineageID)
		if err != nil {
			t.Fatal(err)
		}
		assertApprovedCompactAuthorityBurned(t, store, started.LineageID)
	}
}

// forceReviewStartContextFailure makes rendering the frozen candidate context
// fail with forced until the returned function runs.
func forceReviewStartContextFailure(forced error) func() {
	original := renderReviewStartFrozenCandidateContext
	renderReviewStartFrozenCandidateContext = func(context.Context, rt.SnapshotBuilder, rt.Snapshot) (rt.FrozenCandidateContext, error) {
		return rt.FrozenCandidateContext{}, forced
	}
	return func() { renderReviewStartFrozenCandidateContext = original }
}

// runReviewCLIGitInput runs git in repo with input on stdin and returns the
// combined output.
func runReviewCLIGitInput(t *testing.T, repo string, input []byte, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
	cmd.Stdin = bytes.NewReader(input)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, output)
	}
	return string(output)
}

// installLargeReviewRepositoryHistory points HEAD at a one-line change of
// main.go over a base tree whose path listing exceeds 4 MiB. The index and the
// workspace stay as they were. It returns the base commit and one supporting path.
func installLargeReviewRepositoryHistory(t *testing.T, repo string) (string, string) {
	t.Helper()
	blob := func(contents string) string {
		return strings.TrimSpace(runReviewCLIGitInput(t, repo, []byte(contents), "hash-object", "-w", "--stdin"))
	}
	shared := blob("package inventory\n")
	baseMain := blob("package main\n\nfunc value() int { return 1 }\n")
	candidateMain := blob("package main\n\nfunc value() int { return 2 }\n")

	padding := strings.Repeat("x", 160)
	paths := make([]string, 24000)
	var inventory bytes.Buffer
	for index := range paths {
		paths[index] = fmt.Sprintf("inventory-%05d-%s.go", index, padding)
		fmt.Fprintf(&inventory, "100644 blob %s\t%s\x00", shared, paths[index])
	}
	tree := func(mainBlob string) string {
		input := append(append([]byte(nil), inventory.Bytes()...), []byte(fmt.Sprintf("100644 blob %s\tmain.go\x00", mainBlob))...)
		return strings.TrimSpace(runReviewCLIGitInput(t, repo, input, "mktree", "-z"))
	}
	baseTree := tree(baseMain)
	candidateTree := tree(candidateMain)
	baseCommit := strings.TrimSpace(runReviewCLIGit(t, repo, "commit-tree", baseTree, "-m", "large base tree"))
	candidateCommit := strings.TrimSpace(runReviewCLIGit(t, repo, "commit-tree", candidateTree, "-p", baseCommit, "-m", "tiny candidate"))
	runReviewCLIGit(t, repo, "update-ref", "HEAD", candidateCommit)

	listing := runReviewCLIGit(t, repo, "ls-tree", "-r", "-z", "--name-only", "--full-tree", baseTree)
	if len(listing) <= 4<<20 {
		t.Fatalf("base tree listing is %d bytes, want more than 4 MiB", len(listing))
	}
	return baseCommit, paths[0]
}

// assertPreNativeConflict checks the refusal a negotiated START returns when
// its request no longer matches the frozen authority of lineage.
func assertPreNativeConflict(t *testing.T, failure ReviewIntegrationFailure, lineage string) {
	t.Helper()
	if failure.Code != "atomic_start_conflict" || failure.Phase != "pre_native" || failure.MutationOutcome != ReviewMutationNotStarted ||
		failure.AuthorityApplicability != string(rt.TargetApplicabilityCurrent) || !failure.RetrySafe ||
		failure.Replayability != rt.ReplayabilityNotReplayable || failure.NextAction != "correct_request" || failure.LineageID != lineage {
		t.Fatalf("unexpected START conflict: %+v", failure)
	}
}

// runFailingBoundStart runs a bound negotiated START for lineage that must
// fail and returns its output.
func runFailingBoundStart(t *testing.T, repo, lineage string) []byte {
	t.Helper()
	var out bytes.Buffer
	args := boundNegotiatedStartArgs(t, []string{"start", "--contract", ReviewIntegrationContractV2, "--cwd", repo, "--lineage", lineage})
	if err := RunReview(args, &out); err == nil {
		t.Fatalf("START of %s succeeded:\n%s", lineage, out.String())
	}
	return out.Bytes()
}

func TestNegotiatedReviewStartContextIsFrozenWhileLegacyBytesStayPrivate(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "tracked.txt", "private tracked candidate\n", 0o644)
	writeReviewStartCandidate(t, repo, "private.txt", "private intended candidate\n", 0o644)
	const lineage = "review-start-private-context"

	var direct bytes.Buffer
	if err := RunReview([]string{"start", "--cwd", repo, "--lineage", lineage}, &direct); err != nil {
		t.Fatalf("direct START: %v\n%s", err, direct.String())
	}
	for _, private := range []string{"candidate_diff", "changed_path_manifest", "private tracked candidate", "private intended candidate"} {
		if strings.Contains(direct.String(), private) {
			t.Fatalf("direct START exposes %q:\n%s", private, direct.String())
		}
	}
	var legacy ReviewFacadeStartResult
	decodeStrictReviewJSON(t, direct.Bytes(), &legacy)
	var reencoded bytes.Buffer
	if err := encodeReviewJSON(&reencoded, legacy); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(reencoded.Bytes(), direct.Bytes()) {
		t.Fatalf("direct START is not the canonical legacy document:\n%s\nvs\n%s", reencoded.String(), direct.String())
	}

	replayed := runNegotiatedReviewStart(t, repo, lineage)
	if replayed.Action != "replayed" {
		t.Fatalf("negotiated START action = %q, want replayed", replayed.Action)
	}
	assertNegotiatedStartFrozenContext(t, repo, replayed)

	before := readReviewStateBytes(t, repo, lineage)
	manifest := append([]rt.ChangedPathManifestEntry(nil), *replayed.ChangedPathManifest...)
	encoded, err := json.Marshal(replayed)
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{"private tracked candidate", "private intended candidate"} {
		if strings.Contains(string(encoded), private) {
			t.Fatalf("negotiated START exposes %q", private)
		}
	}
	if len(manifest) != 2 || manifest[0].Path != "private.txt" || manifest[1].Path != "tracked.txt" || manifest[0].IntendedUntracked || manifest[1].IntendedUntracked {
		t.Fatalf("manifest = %+v", manifest)
	}

	writeReviewStartCandidate(t, repo, "tracked.txt", "mutated live workspace\n", 0o644)
	writeReviewStartCandidate(t, repo, "private.txt", "mutated private workspace\n", 0o644)
	scratch := t.TempDir()
	hostile := filepath.Join(scratch, "hostile-attributes")
	if err := os.WriteFile(hostile, []byte("*.txt binary\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	globalConfig := filepath.Join(scratch, "global.gitconfig")
	runReviewCLIGit(t, repo, "config", "--file", globalConfig, "core.attributesFile", hostile)
	t.Setenv("GIT_CONFIG_GLOBAL", globalConfig)
	runReviewCLIGit(t, repo, "config", "core.attributesFile", hostile)
	infoAttributes := filepath.Join(repo, ".git", "info", "attributes")
	if err := os.MkdirAll(filepath.Dir(infoAttributes), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(infoAttributes, []byte("*.txt binary\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	failure := decodeReviewIntegrationFailure(t, runFailingBoundStart(t, repo, lineage))
	assertPreNativeConflict(t, failure, lineage)
	if after := readReviewStateBytes(t, repo, lineage); !bytes.Equal(after, before) {
		t.Fatal("refused START rewrote the authority")
	}
}

func TestNegotiatedReviewStartContextCoversCreatedReuseAndRecovery(t *testing.T) {
	reviewEnabledHome(t)

	t.Run("created and closed-review restart", func(t *testing.T) {
		repo := initReviewCLIRepo(t)
		writeReviewStartCandidate(t, repo, "tracked.txt", "candidate\n", 0o644)
		const lineage = "review-start-context-reuse"
		created := runNegotiatedReviewStart(t, repo, lineage)
		if created.Action != "created" {
			t.Fatalf("first START action = %q, want created", created.Action)
		}
		assertNegotiatedStartFrozenContext(t, repo, created)
		completeNegotiatedStartReview(t, repo, created, true)

		recreated := runNegotiatedReviewStart(t, repo, lineage)
		if recreated.Action != "created" {
			t.Fatalf("restart action = %q, want created", recreated.Action)
		}
		if recreated.BaseTree != created.BaseTree || recreated.CandidateTree != created.CandidateTree ||
			!reflect.DeepEqual(recreated.ChangedPathManifest, created.ChangedPathManifest) {
			t.Fatalf("restart context differs: %+v vs %+v", recreated, created)
		}
	})

	t.Run("recovery selection", func(t *testing.T) {
		repo := initReviewCLIRepo(t)
		writeReviewStartCandidate(t, repo, "tracked.txt", "candidate before escalation\n", 0o644)
		const lineage = "review-start-context-recovery"
		created := runNegotiatedReviewStart(t, repo, lineage)
		completeNegotiatedStartReview(t, repo, created, false)
		before := readReviewStateBytes(t, repo, lineage)

		writeReviewStartCandidate(t, repo, "tracked.txt", "replacement target after escalation\n", 0o644)
		output := runFailingBoundStart(t, repo, lineage)
		validatePublishedReviewSchema(t, compileWholePublishedReviewSchema(t, "v2", "failure.schema.json"), output)
		assertPreNativeConflict(t, decodeReviewIntegrationFailure(t, output), lineage)
		if after := readReviewStateBytes(t, repo, lineage); !bytes.Equal(after, before) {
			t.Fatal("refused START rewrote the escalated authority")
		}
	})
}

func TestNegotiatedReviewStartLargeRepositoryUsesBoundedReferenceAdmission(t *testing.T) {
	reviewEnabledHome(t)
	if testing.Short() {
		t.Skip("uses real git commands and a repository tree larger than 4 MiB")
	}
	repo := initReviewCLIRepo(t)
	baseCommit, supportingPath := installLargeReviewRepositoryHistory(t, repo)
	const lineage = "review-start-large-repository"

	var out bytes.Buffer
	args := boundNegotiatedStartArgs(t, []string{"start", "--contract", ReviewIntegrationContractV2, "--cwd", repo, "--lineage", lineage, "--base-ref", baseCommit})
	if err := RunReview(args, &out); err != nil {
		t.Fatal(negotiatedReviewStartFailure(err, out.String()))
	}
	started := decodeNegotiatedReviewStart(t, out.Bytes())
	if started.Action != "created" || started.ChangedPathManifest == nil || len(*started.ChangedPathManifest) != 1 || (*started.ChangedPathManifest)[0].Path != "main.go" {
		t.Fatalf("large repository START = %q manifest %v", started.Action, started.ChangedPathManifest)
	}

	_, record := loadReviewLineage(t, repo, lineage)
	if len(record.State.SelectedLenses) == 0 {
		t.Fatal("large repository START selected no lens")
	}
	lens := record.State.SelectedLenses[0]
	result := admittedReviewerResultForTest(t, repo, record, lens, 0)
	input := filepath.Join(t.TempDir(), "reviewer.json")
	captureArgs := []string{"--cwd", repo, "--lineage", lineage, "--target", record.State.InitialSnapshot.Identity, "--lens", lens, "--order", "0", "--input", input}

	result.Findings = []facadeFinding{{
		ID:                "R3-001",
		Location:          "main.go:1",
		Severity:          "CRITICAL",
		Claim:             "candidate failure",
		ProofRefs:         []string{"fabricated proof: missing-inventory.go:1"},
		EvidenceClass:     rt.EvidenceInferential,
		CausalDisposition: rt.CausalBehaviorActivated,
	}}
	writeReviewCLIJSON(t, input, result)
	if err := RunReviewCaptureResult(captureArgs, io.Discard); err == nil || !strings.Contains(err.Error(), "outside the frozen repository") {
		t.Fatalf("fabricated proof capture error = %v", err)
	}

	result.Findings = []facadeFinding{}
	result.Evidence = []string{"supporting proof: " + supportingPath + ":1"}
	writeReviewCLIJSON(t, input, result)
	var captured bytes.Buffer
	if err := RunReviewCaptureResult(captureArgs, &captured); err != nil {
		t.Fatalf("supporting evidence capture: %v\n%s", err, captured.String())
	}
}

func TestNegotiatedReviewStartContextValidationDistinguishesMissingAndEmpty(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "tracked.txt", "candidate\n", 0o644)
	writeReviewStartCandidate(t, repo, "z.txt", "second candidate\n", 0o644)
	valid := runNegotiatedReviewStart(t, repo, "review-start-context-validation")

	copyManifest := func(result *ReviewIntegrationStartResult) []rt.ChangedPathManifestEntry {
		entries := append([]rt.ChangedPathManifestEntry(nil), *result.ChangedPathManifest...)
		result.ChangedPathManifest = &entries
		return entries
	}
	rows := []struct {
		name   string
		mutate func(*ReviewIntegrationStartResult)
	}{
		{"missing artifact subjects", func(r *ReviewIntegrationStartResult) { r.ArtifactSubjects = nil }},
		{"artifact subject mismatch", func(r *ReviewIntegrationStartResult) {
			r.ArtifactSubjects = append([]rt.ArtifactSubject(nil), r.ArtifactSubjects...)
			r.ArtifactSubjects[0].SubjectHash = "sha256:" + strings.Repeat("0", 64)
		}},
		{"missing base tree", func(r *ReviewIntegrationStartResult) { r.BaseTree = "" }},
		{"missing candidate tree", func(r *ReviewIntegrationStartResult) { r.CandidateTree = "" }},
		{"missing manifest", func(r *ReviewIntegrationStartResult) { r.ChangedPathManifest = nil }},
		{"manifest count mismatch", func(r *ReviewIntegrationStartResult) { r.ChangedPathManifest = &[]rt.ChangedPathManifestEntry{} }},
		{"noncanonical manifest", func(r *ReviewIntegrationStartResult) { copyManifest(r)[0].Path = "../outside.txt" }},
		{"manifest order mismatch", func(r *ReviewIntegrationStartResult) {
			entries := copyManifest(r)
			entries[0], entries[1] = entries[1], entries[0]
		}},
		{"manifest status flags mismatch", func(r *ReviewIntegrationStartResult) { copyManifest(r)[0].Deleted = true }},
		{"manifest mode mismatch", func(r *ReviewIntegrationStartResult) { copyManifest(r)[0].OldMode = "invalid" }},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			mutated := valid
			row.mutate(&mutated)
			if err := mutated.Validate(); err == nil {
				t.Fatal("mutated START envelope validated")
			}
		})
	}

	valid.ChangedPathManifest = &[]rt.ChangedPathManifestEntry{}
	valid.LensesRequired = false
	valid.RiskLevel = rt.RiskLow
	valid.SelectedLenses = []string{}
	valid.ArtifactSubjects = []rt.ArtifactSubject{}
	valid.ChangedFiles = 0
	valid.ChangedLines = 0
	valid.CorrectionBudget = 0
	valid.RiskReasons = []rt.RiskReason{{Code: rt.RiskReasonNonExecutableOnly}}
	if err := valid.Validate(); err != nil {
		t.Fatalf("present but empty context rejected: %v", err)
	}
}

func TestNegotiatedReviewStartContextFailureReportsTruthfulAuthorityProvenance(t *testing.T) {
	reviewEnabledHome(t)

	t.Run("new authority remains uncreated", func(t *testing.T) {
		repo := initReviewCLIRepo(t)
		writeReviewStartCandidate(t, repo, "tracked.txt", "candidate\n", 0o644)
		const lineage = "review-start-context-pre-native"
		t.Cleanup(forceReviewStartContextFailure(errors.New("forced pre-native context failure")))
		failure := decodeReviewIntegrationFailure(t, runFailingBoundStart(t, repo, lineage))
		if failure.Phase != "pre_native" || failure.MutationOutcome != ReviewMutationNotStarted || failure.RetrySafe ||
			failure.Replayability != rt.ReplayabilityManualActionRequired || failure.NextAction != "stop" || failure.LineageID != lineage {
			t.Fatalf("unexpected context failure: %+v", failure)
		}
		assertNoReviewAuthority(t, repo)
	})

	t.Run("existing authority remains selected and unchanged", func(t *testing.T) {
		repo := initReviewCLIRepo(t)
		writeReviewStartCandidate(t, repo, "tracked.txt", "candidate\n", 0o644)
		const existing, attempt = "review-start-context-existing", "review-start-context-attempt"
		if err := RunReview([]string{"start", "--cwd", repo, "--lineage", existing}, io.Discard); err != nil {
			t.Fatalf("direct START: %v", err)
		}
		before := readReviewStateBytes(t, repo, existing)
		t.Cleanup(forceReviewStartContextFailure(errors.New("forced existing-authority context failure")))
		failure := decodeReviewIntegrationFailure(t, runFailingBoundStart(t, repo, attempt))
		if failure.Phase != "pre_native" || failure.MutationOutcome != ReviewMutationNotStarted || failure.RetrySafe ||
			failure.AuthorityApplicability != "not_evaluated" || failure.Replayability != rt.ReplayabilityManualActionRequired ||
			failure.NextAction != "stop" || len(failure.RequiredInputs) != 0 || failure.LineageID != attempt {
			t.Fatalf("unexpected context failure: %+v", failure)
		}
		if after := readReviewStateBytes(t, repo, existing); !bytes.Equal(after, before) {
			t.Fatal("failed START rewrote the existing authority")
		}
		assertReviewLineageAbsent(t, repo, attempt)
	})
}
