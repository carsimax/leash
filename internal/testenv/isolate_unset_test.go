package testenv_test

import (
	"os"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/testenv"
)

// t.Setenv puts each variable back (or unsets it again) at cleanup, which also
// rules out t.Parallel here.
func TestIsolateUnsetsKnownAgentRuntimeDirOverrides(t *testing.T) {
	keys := []string{"XDG_CONFIG_HOME", "LSH_HOME", "LSH_ENGRAM_BIN"}
	for _, key := range keys {
		t.Setenv(key, t.TempDir())
	}

	testenv.Isolate()

	for _, key := range keys {
		if value, present := os.LookupEnv(key); present {
			t.Fatalf("Isolate() left %s = %q, want unset", key, value)
		}
	}
}
