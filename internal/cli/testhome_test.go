package cli

import (
	"io"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// installTestHome binds the install seams to a temporary home with no agent
// binaries on PATH and a no-op command runner.
func installTestHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	// GGA resolves its Windows config from APPDATA, not osUserHomeDir.
	t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))
	oldHome, oldRun, oldLookPath := osUserHomeDir, runCommand, cmdLookPath
	osUserHomeDir = func() (string, error) { return home, nil }
	runCommand = func(string, ...string) error { return nil }
	cmdLookPath = missingBinaryLookPath
	t.Cleanup(func() {
		osUserHomeDir, runCommand, cmdLookPath = oldHome, oldRun, oldLookPath
	})
	return home
}

// setTestHome keeps config resolution bound to the test home on Windows,
// where os.UserHomeDir reads USERPROFILE rather than HOME.
func setTestHome(t *testing.T, home string) {
	t.Helper()
	t.Setenv("HOME", home)
	if runtime.GOOS == "windows" {
		t.Setenv("USERPROFILE", home)
	}
}

// noInputRead fails the test if anything reads from it: it stands for a stdin
// that must stay unread when policy forbids sending.
type noInputRead struct{ t *testing.T }

func (r noInputRead) Read([]byte) (int, error) {
	r.t.Fatal("read event without permission")
	return 0, io.EOF
}

// assertReviewAuthorityUnchanged proves a refused or read-only review step left
// the compact authority record exactly as it was.
func assertReviewAuthorityUnchanged(t *testing.T, repo, lineage string, store reviewtransaction.CompactStore, before reviewtransaction.CompactRecord) {
	t.Helper()
	_, after, err := discoverCompactFacadeReview(t.Context(), repo, lineage, false)
	if err != nil {
		t.Fatal(err)
	}
	if store.Dir == "" || !reflect.DeepEqual(before, after) {
		t.Fatalf("review step mutated review authority: before=%#v after=%#v", before, after)
	}
}
