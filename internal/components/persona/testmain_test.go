package persona

import (
	"os"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/testenv"
)

// TestMain strips inherited lsh overrides before any test of this binary runs,
// the external persona_test contract tests included (this file is in the
// internal package, so it governs both). An inherited LSH_HOME would send
// state and backups into the developer's real lsh folder, LSH_ENGRAM_BIN would
// point the code at a real Engram binary, and XDG_CONFIG_HOME could pull
// config resolution away from the test's temporary home. A test that needs one
// of them sets it afterwards with t.Setenv.
func TestMain(m *testing.M) {
	testenv.Isolate()
	os.Exit(m.Run())
}
