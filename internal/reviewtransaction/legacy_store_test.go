package reviewtransaction

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRemoveLegacyReviewStoreDeletesOnlyTheGentleAIStore(t *testing.T) {
	common := t.TempDir()
	for _, dir := range []string{"gentle-ai/review-transactions", "lsh/review-transactions", "hooks"} {
		if err := os.MkdirAll(filepath.Join(common, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	removeLegacyReviewStore(common)
	if _, err := os.Lstat(filepath.Join(common, "gentle-ai")); !os.IsNotExist(err) {
		t.Fatalf("legacy store still exists: %v", err)
	}
	for _, kept := range []string{"lsh/review-transactions", "hooks"} {
		if _, err := os.Stat(filepath.Join(common, kept)); err != nil {
			t.Fatalf("%s removed: %v", kept, err)
		}
	}
	removeLegacyReviewStore(common)
}

func TestRemoveLegacyReviewStoreWarnsInsteadOfFailing(t *testing.T) {
	common := t.TempDir()
	legacy := filepath.Join(common, "gentle-ai", "review-transactions")
	if err := os.MkdirAll(legacy, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "state.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(legacy, 0o555); err != nil { // the file inside cannot be unlinked
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(legacy, 0o755) })
	var warnings strings.Builder
	previous := legacyStoreWarnings
	legacyStoreWarnings = &warnings
	t.Cleanup(func() { legacyStoreWarnings = previous })

	removeLegacyReviewStore(common)

	if !strings.Contains(warnings.String(), "legacy gentle-ai review store") {
		t.Fatalf("warning = %q, want a notice about the legacy store", warnings.String())
	}
}
