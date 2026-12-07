package uninstall

import (
	"os"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/testenv"
)

// TestMain strips inherited lsh overrides before any test of this binary runs,
// the external uninstall_test contract tests included (this file is in the
// internal package, so it governs both). The uninstall service and its tests
// call state.Read and state.Write, and an inherited LSH_HOME would redirect
// them, and the backup root, into the developer's real state. LSH_ENGRAM_BIN
// would point the code at a real Engram binary, and XDG_CONFIG_HOME could pull
// config resolution away from the test's temporary home. A test that needs one
// of them sets it afterwards with t.Setenv.
func TestMain(m *testing.M) {
	testenv.Isolate()
	os.Exit(m.Run())
}
