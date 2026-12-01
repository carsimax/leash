package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// piRefuterReview builds a reviewing authority whose one captured lens carries
// a severe inferential finding, so the transaction-wide refuter batch is
// required before terminal closure.
func piRefuterReview(t *testing.T) (string, reviewtransaction.CompactStore, reviewtransaction.CompactRecord, string) {
	t.Helper()
	repo, started, store, record := newArtifactReview(t, false)
	result := admittedReviewerResultForTest(t, repo, record, record.State.SelectedLenses[0], 0)
	result.Findings = []facadeFinding{{
		ID: "R3-001", Location: "tracked.txt:1", Severity: "CRITICAL", Claim: "candidate failure",
		ProofRefs: []string{"tracked.txt:1 candidate-specific proof"}, EvidenceClass: reviewtransaction.EvidenceInferential,
		CausalDisposition: reviewtransaction.CausalBehaviorActivated,
	}}
	input := filepath.Join(t.TempDir(), "result.json")
	writeReviewCLIJSON(t, input, result)
	if err := RunReviewCaptureResult([]string{
		"--cwd", repo, "--lineage", started.LineageID, "--target", record.State.InitialSnapshot.Identity,
		"--lens", record.State.SelectedLenses[0], "--order", "0", "--input", input,
	}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	updated, loadErr := store.Load()
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	record = updated
	handle, err := reviewtransaction.DeriveReviewRepositoryContextHandle(t.Context(), repo, reviewtransaction.ReviewRepositoryContextBinding{
		LineageID: record.State.LineageID, TargetIdentity: record.State.InitialSnapshot.Identity, Revision: record.State.CapturePhaseRevision,
	})
	if err != nil {
		t.Fatal(err)
	}
	return repo, store, record, handle
}

func piRefuterBinding(repo string, record reviewtransaction.CompactRecord, handle string) []string {
	return []string{
		"--cwd", repo,
		"--repository-context", handle, "--lineage", record.State.LineageID,
		"--target", record.State.InitialSnapshot.Identity, "--expected-revision", record.State.CapturePhaseRevision,
	}
}

func piRefuterRawResult(t *testing.T, repo string, store reviewtransaction.CompactStore, record reviewtransaction.CompactRecord) []byte {
	t.Helper()
	request, err := reviewProviderNewRefuterRequest(t.Context(), repo, store.Dir, record.State, record.State.CapturePhaseRevision)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(facadeRefuterResult{RequestHash: request.RequestHash, Results: []facadeRefuterOutcome{{
		FindingID: "R3-001", Outcome: reviewtransaction.OutcomeCorroborated, ProofRefs: []string{"independent reproduction"},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestLastCleanReviewerCaptureNeverStrandsARefuterSlot(t *testing.T) {
	reviewEnabledHome(t)
	repo, started, store, record := newArtifactReview(t, false)
	input := filepath.Join(t.TempDir(), "result.json")
	if err := os.WriteFile(input, admittedReviewerPayloadForTest(t, repo, record, record.State.SelectedLenses[0], 0), 0o600); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := RunReviewCaptureResult([]string{
		"--cwd", repo, "--lineage", started.LineageID, "--target", record.State.InitialSnapshot.Identity,
		"--lens", record.State.SelectedLenses[0], "--order", "0", "--input", input,
	}, &output); err != nil {
		t.Fatal(err)
	}
	var terminal reviewLastEventClosureResult
	decodeStrictReviewJSON(t, output.Bytes(), &terminal)
	if terminal.Operation != "review/capture-result" || terminal.State != reviewtransaction.StateApproved {
		t.Fatalf("clean terminal capture = %#v", terminal)
	}
	assertApprovedCompactAuthorityBurned(t, store, started.LineageID)
}

// TestReviewCaptureRefuterMaterializeRefusesCompletePromptOverRuntimeBudget
// pins the complete-prompt half of the approved runtime input policy: the
// evidence loop bounds raw patch bytes, but serializing the request into the
// role prompt JSON-escapes every content byte (one raw quote character
// doubles) and adds the instruction and result schema wrappers, so a request
// whose raw evidence fits the budget can still produce a complete prompt over
// the same approved cap. Materialization must refuse with the typed budget
// refusal before any adapter is invoked, and the refusal must name the
// split-candidate resolution.
func TestReviewCaptureRefuterMaterializeRefusesCompletePromptOverRuntimeBudget(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	// Raw patch bytes stay under the evidence budget; JSON escaping doubles
	// every quote character, so the serialized prompt cannot fit.
	writeReviewStartCandidate(t, repo, "runtime-budget-quotes.txt", strings.Repeat(`"`, 180_000)+"\n", 0o644)
	started := startFacadeReview(t, repo)
	store, err := reviewtransaction.CompactAuthoritativeStore(context.Background(), repo, started.LineageID)
	if err != nil {
		t.Fatal(err)
	}
	record, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	lens := record.State.SelectedLenses[0]
	result := admittedReviewerResultForTest(t, repo, record, lens, 0)
	result.Findings = []facadeFinding{{
		ID: "R3-001", Location: "runtime-budget-quotes.txt:1", Severity: "CRITICAL", Claim: "candidate failure",
		ProofRefs: []string{"runtime-budget-quotes.txt:1 candidate-specific proof"}, EvidenceClass: reviewtransaction.EvidenceInferential,
		CausalDisposition: reviewtransaction.CausalBehaviorActivated,
	}}
	input := filepath.Join(t.TempDir(), "result.json")
	writeReviewCLIJSON(t, input, result)
	captureErr := RunReviewCaptureResult([]string{
		"--cwd", repo, "--lineage", started.LineageID, "--target", record.State.InitialSnapshot.Identity,
		"--lens", lens, "--order", "0", "--input", input,
	}, &bytes.Buffer{})
	var captureRefusal *reviewLensContextError
	if captureErr != nil && (!errors.As(captureErr, &captureRefusal) || captureRefusal.Code != "lens_context_budget_exceeded") {
		t.Fatal(captureErr)
	}
	updated, loadErr := store.Load()
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	record = updated
	// The closure that renders the refuter collect input materializes the
	// refuter request too, so the capture step may already carry the refusal;
	// the explicit materialization call must carry it regardless.
	_, err = reviewProviderNewRefuterRequest(t.Context(), repo, store.Dir, record.State, record.State.CapturePhaseRevision)
	var refusal *reviewLensContextError
	if !errors.As(err, &refusal) || refusal.Code != "lens_context_budget_exceeded" {
		t.Fatalf("complete refuter prompt over the approved runtime cap materialized without the typed budget refusal: %v", err)
	}
	if !strings.Contains(refusal.Error(), "split the candidate") {
		t.Fatalf("budget refusal does not name the split-candidate resolution: %v", refusal)
	}
}

func recordHasAdmittedRole(state reviewtransaction.CompactState, role reviewtransaction.CompactRole) bool {
	for _, entry := range state.AdmittedRoleResults {
		if entry.Role == role {
			return true
		}
	}
	return false
}

// Roles receive exactly the evidence policy a lens uses: full dependency-lock
// patches and metadata-only nonsemantic generated outputs.
func TestReviewProviderMaterializeEvidenceSummarizesGeneratedPaths(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeGeneratedSummaryCandidateFixture(t, repo)
	snapshot, err := (reviewtransaction.SnapshotBuilder{Repo: repo}).Build(context.Background(), reviewtransaction.Target{
		Kind: reviewtransaction.TargetCurrentChanges, IntendedUntracked: []string{},
	})
	if err != nil {
		t.Fatal(err)
	}
	evidence, err := reviewProviderMaterializeEvidence(context.Background(), repo, "claude-code", snapshot)
	if err != nil {
		t.Fatalf("materialize evidence: %v", err)
	}
	byPath := make(map[string]string, len(evidence))
	for _, item := range evidence {
		byPath[item.Path] = item.Content
	}
	for _, generated := range []string{"internal/render/testdata/golden/rendered.golden"} {
		content, ok := byPath[generated]
		if !ok {
			t.Fatalf("generated path %q is missing from refuter evidence", generated)
		}
		var summary map[string]any
		if err := json.Unmarshal([]byte(content), &summary); err != nil {
			t.Fatalf("generated path %q carries content hunks instead of a metadata summary: %v\n%s", generated, err, content)
		}
		if summary["generated"] != true || summary["content_omitted"] != true {
			t.Fatalf("generated path %q summary is not marked generated and omitted: %s", generated, content)
		}
	}
	for _, lock := range []struct{ path, marker string }{
		{"go.sum", "+new dependency line"},
		{"web/package-lock.json", "+package-lock line"},
	} {
		if !strings.Contains(byPath[lock.path], "diff --git") || !strings.Contains(byPath[lock.path], lock.marker) {
			t.Fatalf("role evidence lost dependency lock patch %q", lock.path)
		}
	}
	authored, ok := byPath["internal/auth/token.go"]
	if !ok || !strings.Contains(authored, "+func Token() string") {
		t.Fatalf("authored path lost its complete patch: %q", authored)
	}
}
