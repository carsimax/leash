package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

func k19ReclaimArgs(repo string) []string {
	return []string{"reclaim", "--cwd", repo, "--lineage", "reclaim-audit", "--reason", "interrupted store write residue", "--actor", "maintainer@example.com"}
}

// k19IncompleteStoreResidue creates a lineage directory with no state file in
// the repository's authority store and returns it.
func k19IncompleteStoreResidue(t *testing.T, repo, lineage string) string {
	t.Helper()
	common := strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", "--path-format=absolute", "--git-common-dir"))
	dir := filepath.Join(filepath.Clean(common), "lsh", "review-transactions", "v2", lineage)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func k19StageStartCandidate(t *testing.T, repo string) {
	t.Helper()
	path := filepath.Join(repo, "docs", "start.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("start\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runReviewCLIGit(t, repo, "add", "docs/start.md")
}

func TestAuthorityInventoryReportsIncompleteStoreEntry(t *testing.T) {
	repo := initReviewCLIRepo(t)
	k19IncompleteStoreResidue(t, repo, "reclaim-audit")
	report, err := reviewtransaction.InventoryAuthority(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range report.Entries {
		if entry.LineageID == "reclaim-audit" {
			if entry.Status != reviewtransaction.AuthorityStatusIncomplete {
				t.Fatalf("the incomplete store entry lost its distinct classification: %+v", entry)
			}
			return
		}
	}
	t.Fatalf("the incomplete store entry lost its distinct classification: %+v", report.Entries)
}

func TestReviewReclaimQuarantinesResidue(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	residue := k19IncompleteStoreResidue(t, repo, "reclaim-audit")

	var out bytes.Buffer
	if err := RunReview(k19ReclaimArgs(repo), &out); err != nil {
		t.Fatalf("review reclaim: %v", err)
	}
	var result ReviewReclaimResult
	decodeStrictReviewJSON(t, out.Bytes(), &result)
	if result.Operation != "review/reclaim" || result.Record.LineageID != "reclaim-audit" || result.Record.QuarantinePath == "" {
		t.Fatalf("review reclaim result = %+v", result)
	}
	if _, err := os.Stat(residue); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("reclaimed residue still present: %v", err)
	}
	if _, err := os.Stat(filepath.Join(result.Record.QuarantinePath, "reclaim-record.json")); err != nil {
		t.Fatalf("reclaim audit record missing: %v", err)
	}
}

func TestReviewStartSucceedsDespiteIncompleteStoreResidue(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	k19IncompleteStoreResidue(t, repo, "reclaim-audit")
	k19StageStartCandidate(t, repo)

	var out bytes.Buffer
	if err := RunReviewFacadeStart([]string{"--cwd", repo, "--lineage", "review-reclaim-start"}, &out); err != nil {
		t.Fatalf("review start with incomplete residue present: %v", err)
	}
}

func TestReviewReclaimClearsEnumeratedResidueThatNeverBlockedStart(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	residue := k19IncompleteStoreResidue(t, repo, "reclaim-audit")
	stray := filepath.Join(residue, "stray.tmp")
	if err := os.WriteFile(stray, []byte("stray\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	k19StageStartCandidate(t, repo)
	startArgs := []string{"--cwd", repo, "--lineage", "review-reclaim-start"}

	var out bytes.Buffer
	if err := RunReviewFacadeStart(startArgs, &out); err != nil {
		t.Fatalf("enumerated residue blocked an unrelated start: %v", err)
	}
	if _, err := os.Stat(stray); err != nil {
		t.Fatalf("the start consumed or cleaned the residue it should have ignored: %v", err)
	}
	var started ReviewFacadeStartResult
	decodeStrictReviewJSON(t, out.Bytes(), &started)
	store, err := reviewtransaction.CompactAuthoritativeStore(t.Context(), repo, started.LineageID)
	if err != nil {
		t.Fatal(err)
	}
	if started.Acknowledgement == nil {
		t.Fatalf("zero-lens reclaim start omitted acknowledgement: %s", out.String())
	}
	assertApprovedAcknowledgementTransition(t, started.Acknowledgement, repo, started.LineageID, started.TargetIdentity, started.Acknowledgement.Binding.Revision)
	assertApprovedCompactAuthorityBurned(t, store, started.LineageID)

	var reclaimed bytes.Buffer
	if err := RunReview(k19ReclaimArgs(repo), &reclaimed); err != nil {
		t.Fatalf("reclaim enumerated residue: %v", err)
	}
	out.Reset()
	if err := RunReviewFacadeStart(startArgs, &out); err != nil {
		t.Fatalf("review start after reclaim: %v", err)
	}
}
