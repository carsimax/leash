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
	"strconv"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// k15DefaultAdmittedEvidence is the evidence line an admitted reviewer result
// carries unless the caller supplies its own.
const k15DefaultAdmittedEvidence = "inspection: reviewed every frozen candidate path"

// k15CLICaptureEvidence is the evidence line of results written through the
// capture preflight.
const k15CLICaptureEvidence = "inspected the complete frozen candidate scope named by the capture binding"

// newArtifactReview starts a compact review over one candidate file. With high
// set the candidate is a new service-token.ts file (high risk, four lenses);
// otherwise tracked.txt changes (medium risk, one lens). HOME is left alone.
func newArtifactReview(t *testing.T, high bool) (string, ReviewFacadeStartResult, reviewtransaction.CompactStore, reviewtransaction.CompactRecord) {
	t.Helper()
	repo := initReviewCLIRepo(t)
	name := "tracked.txt"
	if high {
		name = "service-token.ts"
	}
	writeReviewStartCandidate(t, repo, name, "candidate\n", 0o644)
	started := startFacadeReview(t, repo)
	store, _ := reviewtransaction.CompactAuthoritativeStore(context.Background(), repo, started.LineageID)
	record, err := store.Load()
	if err != nil {
		t.Fatalf("load started compact authority: %v", err)
	}
	return repo, started, store, record
}

// admittedReviewerResultForTest builds a clean reviewer result bound to the
// artifact subject of one lens slot of the record's capture phase.
func admittedReviewerResultForTest(t *testing.T, repo string, record reviewtransaction.CompactRecord, lens string, order int) facadeReviewerResult {
	t.Helper()
	frozen, err := reviewtransaction.SnapshotBuilder{Repo: repo}.FrozenCandidateContext(context.Background(), record.State.InitialSnapshot)
	if err != nil {
		t.Fatalf("freeze candidate context: %v", err)
	}
	subject, err := reviewtransaction.NewArtifactSubject(record.State, record.State.CapturePhaseRevision, frozen, lens, order, "")
	if err != nil {
		t.Fatalf("derive artifact subject: %v", err)
	}
	paths := make([]string, 0, len(frozen.ChangedPathManifest))
	for _, entry := range frozen.ChangedPathManifest {
		paths = append(paths, entry.Path)
	}
	return facadeReviewerResult{
		SubjectHash: subject.SubjectHash,
		Inspection: reviewtransaction.ArtifactInspection{
			Status: reviewtransaction.ArtifactInspectionCompleted,
			Paths:  paths,
		},
		Findings: []facadeFinding{},
		Evidence: []string{k15DefaultAdmittedEvidence},
	}
}

// admittedReviewerPayloadForTest marshals admittedReviewerResultForTest with
// the given evidence (or the default line when none is given).
func admittedReviewerPayloadForTest(t *testing.T, repo string, record reviewtransaction.CompactRecord, lens string, order int, evidence ...string) []byte {
	t.Helper()
	result := admittedReviewerResultForTest(t, repo, record, lens, order)
	if len(evidence) == 0 {
		evidence = []string{k15DefaultAdmittedEvidence}
	}
	result.Evidence = evidence
	payload, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("marshal admitted reviewer result: %v", err)
	}
	return payload
}

// assertArtifactRevision fails unless the stored record still has revision.
func assertArtifactRevision(t *testing.T, store reviewtransaction.CompactStore, revision string) {
	t.Helper()
	record, err := store.Load()
	if err != nil {
		t.Fatalf("load compact authority: %v", err)
	}
	if record.Revision != revision {
		t.Fatalf("artifact input failure mutated authority: revision %q, want %q", record.Revision, revision)
	}
}

// assertApprovedCompactAuthorityBurned burns any pending approved
// acknowledgement of the store and then requires every trace of the lineage
// to be gone.
func assertApprovedCompactAuthorityBurned(t *testing.T, store reviewtransaction.CompactStore, lineage string) {
	t.Helper()
	base := filepath.Dir(filepath.Dir(store.Dir))
	if record, err := store.Load(); err == nil {
		if ack, pending := reviewtransaction.PendingApprovedCompactAcknowledgement(record); pending {
			repo := filepath.Dir(filepath.Dir(filepath.Dir(base)))
			args := []string{
				"acknowledge-approved", "--cwd", repo,
				"--lineage", ack.LineageID,
				"--target", ack.TargetIdentity,
				"--expected-revision", ack.ExpectedRevision,
				"--token", ack.Token,
			}
			if err := RunReview(args, io.Discard); err != nil {
				t.Fatalf("acknowledge pending approved authority: %v", err)
			}
		}
	}
	for _, path := range []string{
		filepath.Join(base, "v2", lineage),
		filepath.Join(base, "effect-markers", "v1", lineage),
		filepath.Join(base, "incidents", lineage),
	} {
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("approved compact authority survived at %s: %v", path, err)
		}
	}
}

// assertApprovedAcknowledgementTransition checks the exact acknowledgement
// execution bound to one approved revision.
func assertApprovedAcknowledgementTransition(t *testing.T, transition *ReviewTransitionExecution, repo, lineage, target, revision string) {
	t.Helper()
	if transition == nil {
		t.Fatal("approved acknowledgement transition is missing")
	}
	if transition.Operation != "review.acknowledge-approved" {
		t.Fatalf("acknowledgement operation = %q", transition.Operation)
	}
	if transition.Binding.LineageID != lineage || transition.Binding.TargetIdentity != target || transition.Binding.Revision != revision {
		t.Fatalf("acknowledgement binding = %+v, want lineage %q target %q revision %q", transition.Binding, lineage, target, revision)
	}
	if len(transition.Arguments) != 5 {
		t.Fatalf("acknowledgement arguments = %+v, want 5", transition.Arguments)
	}
	expected := []ReviewTransitionArgument{
		{Name: "cwd", Value: repo},
		{Name: "lineage", Value: lineage},
		{Name: "target", Value: target},
		{Name: "expected-revision", Value: revision},
	}
	for index, want := range expected {
		got := transition.Arguments[index]
		if got.Name != want.Name || got.Value != want.Value {
			t.Fatalf("acknowledgement argument %d = %+v, want %+v", index, got, want)
		}
		if got.Token != reviewTransitionArgumentToken(want) {
			t.Fatalf("acknowledgement argument %d token = %q, want %q", index, got.Token, reviewTransitionArgumentToken(want))
		}
	}
	token := transition.Arguments[4]
	if token.Name != "token" || len(token.Value) != 64 || token.Token != reviewTransitionArgumentToken(token) {
		t.Fatalf("acknowledgement token argument = %+v", token)
	}
}

// captureCleanCLIReviewerResult captures a finding-free result for one lens.
func captureCleanCLIReviewerResult(t *testing.T, repo string, started ReviewFacadeStartResult, order int, stdout *bytes.Buffer) {
	t.Helper()
	captureCLIReviewerResultWithFindings(t, repo, started, order, []facadeFinding{}, stdout)
}

// captureCLIReviewerResultWithFindings captures a result carrying findings
// for one lens through capture-result.
func captureCLIReviewerResultWithFindings(t *testing.T, repo string, started ReviewFacadeStartResult, order int, findings []facadeFinding, stdout *bytes.Buffer) {
	t.Helper()
	args := k15CLIReviewerCaptureArgs(t, repo, started, order, findings)
	if err := RunReviewCaptureResult(args, stdout); err != nil {
		t.Fatalf("capture-result for lens %q: %v\n%s", started.SelectedLenses[order], err, stdout.String())
	}
}

// providerCorrectionReadyWithoutVerificationEvidence leaves a one-lens review
// with a planned and applied correction that awaits targeted validation.
func providerCorrectionReadyWithoutVerificationEvidence(t *testing.T, startArgs ...string) (string, string, reviewtransaction.TargetedValidationRequest) {
	t.Helper()
	return k15ProviderCorrectionReadyWithFindings(t, nil, startArgs...)
}

// writeZeroLensDocumentationCandidate writes a 129-line ordinary markdown
// file that START closes approved with zero lenses.
func writeZeroLensDocumentationCandidate(t *testing.T, repo string) {
	t.Helper()
	writeReviewStartCandidate(t, repo, "docs/ordinary-guide.md", k15OrdinaryDocumentation(), 0o644)
}

// k15OrdinaryDocumentation is the 129-line low-risk documentation text.
func k15OrdinaryDocumentation() string {
	lines := make([]string, 0, 129)
	for index := 1; index <= 129; index++ {
		lines = append(lines, fmt.Sprintf("ordinary documentation line %03d", index))
	}
	return strings.Join(lines, "\n") + "\n"
}

// k15CLIReviewerCaptureArgs preflights one lens slot, writes a reviewer result
// bound to its subject and returns the capture arguments that submit it.
func k15CLIReviewerCaptureArgs(t *testing.T, repo string, started ReviewFacadeStartResult, order int, findings []facadeFinding) []string {
	t.Helper()
	lens := started.SelectedLenses[order]
	binding := []string{
		"--cwd", repo,
		"--lineage", started.LineageID,
		"--target", started.TargetIdentity,
		"--lens", lens,
		"--order", strconv.Itoa(order),
	}
	preflightArgs := append(append([]string{}, binding...), "--preflight")
	var preflightOut bytes.Buffer
	if err := RunReviewCaptureResult(preflightArgs, &preflightOut); err != nil {
		t.Fatalf("capture-result --preflight for lens %q: %v\n%s", lens, err, preflightOut.String())
	}
	var preflight reviewCapturePreflightResult
	if err := json.Unmarshal(preflightOut.Bytes(), &preflight); err != nil {
		t.Fatalf("decode capture preflight for lens %q: %v\n%s", lens, err, preflightOut.String())
	}
	paths := make([]string, 0, len(preflight.ChangedPathManifest))
	for _, entry := range preflight.ChangedPathManifest {
		paths = append(paths, entry.Path)
	}
	path := filepath.Join(t.TempDir(), fmt.Sprintf("reviewer-%d.json", order))
	writeReviewCLIJSON(t, path, facadeReviewerResult{
		SubjectHash: preflight.ArtifactSubject.SubjectHash,
		Inspection: reviewtransaction.ArtifactInspection{
			Status: reviewtransaction.ArtifactInspectionCompleted,
			Paths:  paths,
		},
		Findings: findings,
		Evidence: []string{k15CLICaptureEvidence},
	})
	return append(append([]string{}, binding...), "--input", path)
}

// k15ProviderCorrectionReadyWithFindings drives a one-lens review through a
// severe finding, refuter corroboration, a two-line correction plan and the
// applied correction, then returns the targeted validation request.
func k15ProviderCorrectionReadyWithFindings(t *testing.T, extra []facadeFinding, startArgs ...string) (string, string, reviewtransaction.TargetedValidationRequest) {
	t.Helper()
	repo := initReviewCLIRepo(t)
	trackedPath := filepath.Join(repo, "tracked.txt")
	if err := os.WriteFile(trackedPath, []byte("base\none\ntwo\nthree\nfour\n"), 0o644); err != nil {
		t.Fatalf("write candidate: %v", err)
	}
	started := runNegotiatedReviewStartWith(t, repo, "provider-targeted-validator-no-evidence", startArgs...)
	legacy := ReviewFacadeStartResult{
		LineageID:      started.LineageID,
		TargetIdentity: started.RepositoryContext.TargetIdentity,
		SelectedLenses: started.SelectedLenses,
	}
	findings := append([]facadeFinding{{
		Location:          "tracked.txt:5",
		Severity:          "CRITICAL",
		Claim:             "terminal value is incorrect",
		ProofRefs:         []string{"tracked.txt:5 changed hunk"},
		EvidenceClass:     reviewtransaction.EvidenceDeterministic,
		CausalDisposition: reviewtransaction.CausalIntroduced,
	}}, extra...)
	args := k15CLIReviewerCaptureArgs(t, repo, legacy, 0, findings)
	var captured bytes.Buffer
	if err := RunReviewCaptureResult(args, &captured); err != nil {
		t.Fatalf("capture severe finding: %v\n%s", err, captured.String())
	}
	corroborateRefuterClaimsForTest(t, repo, started.LineageID)

	store, err := reviewtransaction.CompactAuthoritativeStore(context.Background(), repo, started.LineageID)
	if err != nil {
		t.Fatalf("open compact store: %v", err)
	}
	record, err := store.Load()
	if err != nil {
		t.Fatalf("load correction authority: %v", err)
	}
	plan, err := reviewtransaction.BuildCorrectionPlanRequest(record.State, record.State.CapturePhaseRevision)
	if err != nil {
		t.Fatalf("build correction plan request: %v", err)
	}
	var planned bytes.Buffer
	if err := RunReviewCaptureCorrectionPlan([]string{
		"--cwd", repo,
		"--lineage", started.LineageID,
		"--target", plan.TargetIdentity,
		"--expected-revision", record.State.CapturePhaseRevision,
		"--request-hash", plan.RequestHash,
		"--correction-lines", "2",
	}, &planned); err != nil {
		t.Fatalf("capture correction plan: %v\n%s", err, planned.String())
	}
	if err := os.WriteFile(trackedPath, []byte("base\none\ntwo\nthree\nfixed\n"), 0o644); err != nil {
		t.Fatalf("write correction: %v", err)
	}

	store, err = reviewtransaction.CompactAuthoritativeStore(context.Background(), repo, started.LineageID)
	if err != nil {
		t.Fatalf("reopen compact store: %v", err)
	}
	record, err = store.Load()
	if err != nil {
		t.Fatalf("load corrected authority: %v", err)
	}
	request, err := reviewtransaction.BuildTargetedValidationRequest(context.Background(), repo, record.State, record.State.CapturePhaseRevision)
	if err != nil {
		t.Fatalf("build targeted validation request: %v", err)
	}
	return repo, started.LineageID, request
}
