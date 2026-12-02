package reviewtransaction

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRemoveLegacyReviewStoreDeletesOnlyTheGentleAIStore(t *testing.T) {
	common := t.TempDir()
	for _, dir := range []string{"gentle-ai/review-transactions", "lsh/review-transactions", "hooks"} {
		if err := os.MkdirAll(filepath.Join(common, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := removeLegacyReviewStore(common); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(common, "gentle-ai")); !os.IsNotExist(err) {
		t.Fatalf("legacy store still exists: %v", err)
	}
	for _, kept := range []string{"lsh/review-transactions", "hooks"} {
		if _, err := os.Stat(filepath.Join(common, kept)); err != nil {
			t.Fatalf("%s removed: %v", kept, err)
		}
	}
	if err := removeLegacyReviewStore(common); err != nil {
		t.Fatalf("second run: %v", err)
	}
}
