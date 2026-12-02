package cli

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// TestReviewInvalidateRefusalIsIdempotentForApprovedLineage supersedes
// TestReviewInvalidateReplaysCompletedApprovedInvalidation: the refusal is a
// pure function of the request (no write, no derivation), so calling it
// twice in a row for the identical approved lineage still produces
// byte-identical output -- the replay-stability claim survives even though
// there is no longer a completed write to replay against.
func TestReviewInvalidateRefusalIsIdempotentForApprovedLineage(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "approved.md", "approved\n", 0o644)
	historical := seedHistoricalCompatibilityApprovedCompactReceipt(t, repo, "invalidate-approved-replay", reviewtransaction.Target{
		Kind: reviewtransaction.TargetCurrentChanges, Projection: reviewtransaction.ProjectionWorkspace, IntendedUntracked: []string{},
	})
	args := []string{
		"invalidate", "--cwd", repo, "--lineage", historical.Record.State.LineageID,
		"--expected-revision", historical.Record.Revision, "--gate", string(reviewtransaction.GatePostApply),
	}

	var first bytes.Buffer
	firstErr := RunReview(args, &first)
	var second bytes.Buffer
	secondErr := RunReview(args, &second)
	if firstErr == nil || secondErr == nil || firstErr.Error() != secondErr.Error() {
		t.Fatalf("CLI refusal replay changed: first=%v second=%v", firstErr, secondErr)
	}
	if first.String() != second.String() {
		t.Fatalf("CLI replay output changed:\nfirst: %s\nsecond: %s", first.String(), second.String())
	}
}

func compactRevision(t *testing.T, store reviewtransaction.CompactStore) string {
	t.Helper()
	record, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	return record.Revision
}

func readLegacyAuthorityTree(t *testing.T, root string) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	if err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		payload, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files[relative] = payload
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return files
}
