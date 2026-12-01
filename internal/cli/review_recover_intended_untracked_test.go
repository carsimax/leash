package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// escalatedIntendedUntrackedRecoveryFixture is the #3159 predecessor: an
// escalated current-changes authority whose frozen snapshot carries two
// explicitly declared intended-untracked paths alongside a tracked change.
func escalatedIntendedUntrackedRecoveryFixture(t *testing.T, lineage string) (string, reviewtransaction.CompactRecord) {
	t.Helper()
	repo := initReviewCLIRepo(t)
	if err := os.WriteFile(filepath.Join(repo, "tracked.txt"), []byte("base\none\ntwo\nthree\nfour\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"notes-a.txt", "notes-b.txt"} {
		if err := os.WriteFile(filepath.Join(repo, name), []byte("untracked but explicitly selected\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_, digest, err := (reviewtransaction.SnapshotBuilder{Repo: repo}).IntendedUntrackedInventory(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	startedBytes, err := runLegacyFacadeStartForTestBytes(t, []string{"--cwd", repo, "--lineage", lineage,
		"--untracked-scope=select", "--expected-untracked-inventory=" + digest,
		"--intended-untracked", "notes-a.txt", "--intended-untracked", "notes-b.txt"})
	if err != nil {
		t.Fatal(err)
	}
	var started ReviewFacadeStartResult
	decodeStrictReviewJSON(t, startedBytes, &started)
	escalateReviewForRecovery(t, repo, started)
	store, err := reviewtransaction.CompactAuthoritativeStore(context.Background(), repo, lineage)
	if err != nil {
		t.Fatal(err)
	}
	predecessor, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if predecessor.State.State != reviewtransaction.StateEscalated ||
		len(predecessor.State.InitialSnapshot.IntendedUntracked) != 2 {
		t.Fatalf("fixture did not reach an escalated authority carrying the declared selection: %#v", predecessor.State.InitialSnapshot)
	}
	return repo, predecessor
}

// escalateReviewForRecovery reaches the surviving recovery predecessor through
// reviewer capture, a status-bound correction plan, and a captured validator.
func escalateReviewForRecovery(t *testing.T, repo string, started ReviewFacadeStartResult) {
	t.Helper()
	for order := range started.SelectedLenses {
		findings := []facadeFinding{}
		if order == 0 {
			findings = []facadeFinding{{
				Location: "tracked.txt:5", Severity: "CRITICAL", Claim: "candidate regression",
				ProofRefs:     []string{"differential test fails only on candidate"},
				EvidenceClass: reviewtransaction.EvidenceDeterministic, CausalDisposition: reviewtransaction.CausalIntroduced,
			}}
		}
		captureCLIReviewerResultWithFindings(t, repo, started, order, findings, &bytes.Buffer{})
	}
	captureCorrectionPlanFromCurrentStatus(t, repo, started.LineageID, 1)
	if err := os.WriteFile(filepath.Join(repo, "tracked.txt"), []byte("base\none\ntwo\nthree\nfixed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := reviewtransaction.CompactAuthoritativeStore(context.Background(), repo, started.LineageID)
	if err != nil {
		t.Fatal(err)
	}
	record, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	request, err := reviewtransaction.BuildTargetedValidationRequest(context.Background(), repo, record.State, record.State.CapturePhaseRevision)
	if err != nil {
		t.Fatal(err)
	}
	var validation facadeValidationResult
	if err := json.Unmarshal(providerTargetedValidationPayload(t, request), &validation); err != nil {
		t.Fatal(err)
	}
	validation.OriginalCriteria.Passed = false
	payload, err := json.Marshal(validation)
	if err != nil {
		t.Fatal(err)
	}
	stubClaudeProviderResult(t, payload)
	if err := RunReviewCaptureValidation([]string{
		"--cwd", repo, "--lineage", started.LineageID, "--target", request.CorrectionTargetIdentity,
		"--expected-revision", record.State.CapturePhaseRevision, "--request-hash", request.RequestHash,
		"--agent", string(model.AgentClaudeCode), "--execute=true",
	}, io.Discard); err != nil {
		t.Fatalf("capture rejected targeted validator: %v", err)
	}
}
