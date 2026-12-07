package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

func TestReviewCaptureRefuterMaterializeRefusesCompletePromptOverRuntimeBudget(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "runtime-budget-quotes.txt", strings.Repeat("\"", 180000)+"\n", 0o644)
	started := startFacadeReview(t, repo)
	ctx := context.Background()
	store, err := reviewtransaction.CompactAuthoritativeStore(ctx, repo, started.LineageID)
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
		ID:                "R3-001",
		Location:          "runtime-budget-quotes.txt:1",
		Severity:          "CRITICAL",
		Claim:             "candidate failure",
		ProofRefs:         []string{"runtime-budget-quotes.txt:1 candidate-specific proof"},
		EvidenceClass:     reviewtransaction.EvidenceInferential,
		CausalDisposition: reviewtransaction.CausalBehaviorActivated,
	}}
	path := filepath.Join(t.TempDir(), "result.json")
	writeReviewCLIJSON(t, path, result)

	var discard bytes.Buffer
	args := []string{"--cwd", repo, "--lineage", started.LineageID, "--target", record.State.InitialSnapshot.Identity, "--lens", lens, "--order", "0", "--input", path}
	if err := RunReviewCaptureResult(args, &discard); err != nil {
		var lensErr *reviewLensContextError
		if !errors.As(err, &lensErr) || lensErr.Code != "lens_context_budget_exceeded" {
			t.Fatalf("capture-result = %v, want success or a lens_context_budget_exceeded refusal", err)
		}
	}

	record, err = store.Load()
	if err != nil {
		t.Fatal(err)
	}
	_, err = reviewProviderNewRefuterRequest(ctx, repo, store.Dir, record.State, record.State.CapturePhaseRevision)
	var lensErr *reviewLensContextError
	if !errors.As(err, &lensErr) || lensErr.Code != "lens_context_budget_exceeded" {
		t.Fatalf("refuter request = %v, want lens_context_budget_exceeded", err)
	}
	if !strings.Contains(lensErr.Error(), "split the candidate") {
		t.Fatalf("refuter budget refusal does not tell the operator to split the candidate: %s", lensErr)
	}
}

func TestReviewProviderMaterializeEvidenceSummarizesGeneratedPaths(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeGeneratedSummaryCandidateFixture(t, repo)
	ctx := context.Background()
	snapshot, err := reviewtransaction.SnapshotBuilder{Repo: repo}.Build(ctx, reviewtransaction.Target{Kind: reviewtransaction.TargetCurrentChanges, IntendedUntracked: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	evidence, err := reviewProviderMaterializeEvidence(ctx, repo, "claude-code", snapshot)
	if err != nil {
		t.Fatalf("materialize evidence: %v", err)
	}
	byPath := map[string]string{}
	for _, item := range evidence {
		byPath[item.Path] = item.Content
	}

	golden, ok := byPath["internal/render/testdata/golden/rendered.golden"]
	if !ok {
		t.Fatal("generated golden is missing from the materialized evidence")
	}
	var summary map[string]any
	if err := json.Unmarshal([]byte(golden), &summary); err != nil {
		t.Fatalf("generated golden evidence is not a JSON summary: %v\n%s", err, golden)
	}
	if summary["generated"] != true || summary["content_omitted"] != true {
		t.Fatalf("generated golden summary = %v, want generated and content_omitted", summary)
	}

	for _, lock := range []struct{ path, marker string }{
		{"go.sum", "+new dependency line"},
		{"web/package-lock.json", "+package-lock line"},
	} {
		content := byPath[lock.path]
		if !strings.Contains(content, "diff --git") || !strings.Contains(content, lock.marker) {
			t.Fatalf("lockfile %q evidence is not its patch:\n%s", lock.path, content)
		}
	}
	token, ok := byPath["internal/auth/token.go"]
	if !ok || !strings.Contains(token, "+func Token() string") {
		t.Fatalf("authored source evidence is missing its patch:\n%s", token)
	}
}
