package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestCorruptStatusPreservesAuthority(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeAtomicStartDocumentationCandidate(t, repo)
	const lineage = "corrupt-status"
	writeAtomicStartCorruptSibling(t, repo, "v2", lineage)
	path := filepath.Join(reviewCLIAuthorityRoot(t, repo), "v2", lineage, "review-state.json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, selected := range []bool{false, true} {
		var output bytes.Buffer
		args := []string{"status", "--contract", ReviewIntegrationContractV2, "--next-transition", "--cwd", repo}
		if selected {
			args = append(args, "--lineage", lineage)
		}
		if err := RunReview(args, &output); err != nil {
			t.Fatal(err)
		}
		validatePublishedReviewSchema(t, compileWholePublishedReviewSchema(t, "v2", "status-v9.schema.json"), output.Bytes())
		after, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(before, after) {
			t.Fatal("STATUS changed corrupt authority bytes")
		}
	}
}
