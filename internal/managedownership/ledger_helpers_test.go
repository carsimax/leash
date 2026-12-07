package managedownership_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/managedownership"
)

// abcHash is the lowercase hex SHA-256 digest of the string "abc".
const abcHash = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"

// emptyLedger returns a current-version ledger with a non-nil, empty file map.
func emptyLedger() managedownership.Ledger {
	return managedownership.Ledger{Version: managedownership.Version, Files: map[string]string{}}
}

// writeLedger stores body as ledger.json in a fresh temp directory and returns its path.
func writeLedger(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ledger.json")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write ledger fixture: %v", err)
	}
	return path
}
