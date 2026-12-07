package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"

	rt "github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// Predecessor fixtures for the recovery tests: authorities that ended
// invalidated or escalated, ready for a successor lineage.

// k17LoadAuthority opens the compact store of lineage and loads its record.
func k17LoadAuthority(t *testing.T, repo, lineage string) (rt.CompactStore, rt.CompactRecord) {
	t.Helper()
	store, err := rt.CompactAuthoritativeStore(context.Background(), repo, lineage)
	if err != nil {
		t.Fatalf("open compact store for %q: %v", lineage, err)
	}
	record, err := store.Load()
	if err != nil {
		t.Fatalf("load compact authority %q: %v", lineage, err)
	}
	return store, record
}

// k17RegressionFinding is the blocking finding the escalation fixtures pin
// to one line of tracked.txt.
func k17RegressionFinding(location string) facadeFinding {
	return facadeFinding{
		Location:          location,
		Severity:          "CRITICAL",
		Claim:             "candidate regression",
		ProofRefs:         []string{"differential test fails only on candidate"},
		EvidenceClass:     rt.EvidenceDeterministic,
		CausalDisposition: rt.CausalIntroduced,
	}
}

// k17CaptureEveryLens captures one reviewer result per selected lens; only
// the first lens reports the given finding.
func k17CaptureEveryLens(t *testing.T, repo string, started ReviewFacadeStartResult, first facadeFinding) {
	t.Helper()
	for order := range started.SelectedLenses {
		findings := []facadeFinding{}
		if order == 0 {
			findings = append(findings, first)
		}
		captureCLIReviewerResultWithFindings(t, repo, started, order, findings, &bytes.Buffer{})
	}
}

// k17FailedValidatorPayload is a targeted-validator verdict bound to request
// in which the original criterion still fails while the correction itself
// introduced no regression.
func k17FailedValidatorPayload(t *testing.T, request rt.TargetedValidationRequest) []byte {
	t.Helper()
	payload, err := json.Marshal(facadeValidationResult{
		TargetedValidationRequestHash: request.RequestHash,
		CorrectionTargetIdentity:      request.CorrectionTargetIdentity,
		OriginalCriteria: facadeValidationCheck{
			Passed:   false,
			Evidence: []string{"the exact corrected candidate still fails the original criterion"},
		},
		CorrectionRegression: facadeValidationCheck{
			Passed:   true,
			Evidence: []string{"the bounded correction introduced no unrelated regression"},
		},
		FollowUps: []rt.FollowUp{},
	})
	if err != nil {
		t.Fatalf("marshal failed validator payload: %v", err)
	}
	return payload
}

// k17EscalateThroughValidator builds the targeted-validation request of the
// open correction, has the stubbed claude-code provider answer it with the
// payload that makeVerdict returns, and captures that verdict.
func k17EscalateThroughValidator(t *testing.T, repo, lineage string, makeVerdict func(rt.TargetedValidationRequest) []byte) {
	t.Helper()
	_, open := k17LoadAuthority(t, repo, lineage)
	revision := open.State.CapturePhaseRevision
	request, err := rt.BuildTargetedValidationRequest(context.Background(), repo, open.State, revision)
	if err != nil {
		t.Fatalf("build targeted validation request: %v", err)
	}
	stubClaudeProviderResult(t, makeVerdict(request))
	args := []string{
		"--cwd", repo, "--lineage", lineage,
		"--target", request.CorrectionTargetIdentity,
		"--expected-revision", revision,
		"--request-hash", request.RequestHash,
		"--agent", "claude-code", "--execute=true",
	}
	if err := RunReviewCaptureValidation(args, io.Discard); err != nil {
		t.Fatalf("capture rejected targeted validator: %v", err)
	}
}

// invalidatedRecoverySelfDerivationPredecessor builds a reviewing authority
// over a prose-only candidate and invalidates it. The caller owns HOME.
func invalidatedRecoverySelfDerivationPredecessor(t *testing.T, lineage string) (string, rt.CompactRecord) {
	t.Helper()
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "docs/predecessor.md", "# predecessor\n\nplain prose, no executable content.\n", 0o644)
	if err := runLegacyFacadeStartForTest(t, []string{"--cwd", repo, "--lineage", lineage}, io.Discard); err != nil {
		t.Fatalf("start predecessor %q: %v", lineage, err)
	}
	_, predecessor := k17LoadAuthority(t, repo, lineage)
	invalidate := []string{
		"--cwd", repo, "--lineage", lineage,
		"--expected-revision", predecessor.Revision,
		"--reason", "operator abandoned",
	}
	if err := RunReviewInvalidate(invalidate, io.Discard); err != nil {
		t.Fatalf("invalidate predecessor %q: %v", lineage, err)
	}
	_, invalidated := k17LoadAuthority(t, repo, lineage)
	if invalidated.State.State != rt.StateInvalidated {
		t.Fatalf("predecessor fixture did not reach StateInvalidated: %s", invalidated.State.State)
	}
	return repo, invalidated
}

// escalateReviewForRecovery takes a started review whose tracked.txt was
// rewritten, admits one regression at tracked.txt:5, plans a one-line
// correction, applies it, and has the targeted validator report that the
// original criterion still fails. The caller checks the resulting state.
func escalateReviewForRecovery(t *testing.T, repo string, started ReviewFacadeStartResult) {
	t.Helper()
	k17CaptureEveryLens(t, repo, started, k17RegressionFinding("tracked.txt:5"))
	captureCorrectionPlanFromCurrentStatus(t, repo, started.LineageID, 1)
	k17WriteRepoFile(t, repo, "tracked.txt", "base\none\ntwo\nthree\nfixed\n")
	k17EscalateThroughValidator(t, repo, started.LineageID, func(request rt.TargetedValidationRequest) []byte {
		var verdict facadeValidationResult
		if err := json.Unmarshal(providerTargetedValidationPayload(t, request), &verdict); err != nil {
			t.Fatalf("decode provider targeted validation payload: %v", err)
		}
		verdict.OriginalCriteria.Passed = false
		payload, err := json.Marshal(verdict)
		if err != nil {
			t.Fatalf("marshal failing targeted validation payload: %v", err)
		}
		return payload
	})
}

// k17LegacyStart runs the test-only legacy START and decodes its result.
func k17LegacyStart(t *testing.T, args []string) ReviewFacadeStartResult {
	t.Helper()
	payload, err := runLegacyFacadeStartForTestBytes(t, args)
	if err != nil {
		t.Fatalf("legacy START %q: %v", args, err)
	}
	var started ReviewFacadeStartResult
	decodeStrictReviewJSON(t, payload, &started)
	return started
}

// escalatedCurrentChangesRecoveryFixture returns a fresh repository holding
// an escalated current-changes authority, the base commit it started from
// and the escalated record.
func escalatedCurrentChangesRecoveryFixture(t *testing.T, lineage string) (string, string, rt.CompactRecord) {
	t.Helper()
	repo := initReviewCLIRepo(t)
	baseRef := strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", "HEAD"))
	k17WriteRepoFile(t, repo, "tracked.txt", "base\none\ntwo\nthree\nfour\n")
	started := k17LegacyStart(t, []string{"--cwd", repo, "--lineage", lineage})
	k17CaptureEveryLens(t, repo, started, k17RegressionFinding("tracked.txt:5"))
	captureCorrectionPlanFromCurrentStatus(t, repo, lineage, 1)
	k17WriteRepoFile(t, repo, "tracked.txt", "base\none\ntwo\nthree\nfixed\n")
	k17EscalateThroughValidator(t, repo, lineage, func(request rt.TargetedValidationRequest) []byte {
		return k17FailedValidatorPayload(t, request)
	})

	_, record := k17LoadAuthority(t, repo, lineage)
	if record.State.State != rt.StateEscalated || record.State.InitialSnapshot.Kind != rt.TargetCurrentChanges {
		t.Fatalf("predecessor fixture did not reach an escalated current-changes authority: state=%s kind=%s",
			record.State.State, record.State.InitialSnapshot.Kind)
	}
	return repo, baseRef, record
}

// escalatedBaseDiffRecoveryFixture escalates a committed-only base-diff
// review of repo against baseRef and returns the escalated record.
func escalatedBaseDiffRecoveryFixture(t *testing.T, repo, lineage, baseRef string) rt.CompactRecord {
	t.Helper()
	started := k17LegacyStart(t, []string{"--cwd", repo, "--lineage", lineage, "--base-ref", baseRef, "--committed-only"})
	k17CaptureEveryLens(t, repo, started, k17RegressionFinding("tracked.txt:1"))
	captureCorrectionPlanFromCurrentStatus(t, repo, lineage, 1)
	k17WriteRepoFile(t, repo, "tracked.txt", "corrected candidate\n")
	k17EscalateThroughValidator(t, repo, lineage, func(request rt.TargetedValidationRequest) []byte {
		return k17FailedValidatorPayload(t, request)
	})

	_, record := k17LoadAuthority(t, repo, lineage)
	if record.State.State != rt.StateEscalated || record.State.InitialSnapshot.Kind != rt.TargetBaseDiff {
		t.Fatalf("base-diff predecessor did not reach escalated state: state=%s kind=%s",
			record.State.State, record.State.InitialSnapshot.Kind)
	}
	return record
}

// reviewRecoverBaseDiffSuccessorIdentity computes the identity of the target
// the CLI builds for a --base-ref/--committed-only recovery of repo.
func reviewRecoverBaseDiffSuccessorIdentity(t *testing.T, repo, baseRef string) string {
	t.Helper()
	ctx := context.Background()
	builder := rt.SnapshotBuilder{Repo: repo}
	untracked, err := builder.DiscoverUnignoredUntracked(ctx)
	if err != nil {
		t.Fatalf("discover untracked paths for the base-diff successor: %v", err)
	}
	snapshot, err := builder.Build(ctx, rt.Target{
		Kind:              rt.TargetBaseDiff,
		BaseRef:           baseRef,
		Projection:        rt.ProjectionWorkspace,
		IntendedUntracked: untracked,
	})
	if err != nil {
		t.Fatalf("build the base-diff successor target: %v", err)
	}
	return snapshot.Identity
}
