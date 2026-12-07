package upgrade

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
	"github.com/gentleman-programming/gentle-ai/v5/internal/testenv"
)

// TestMain keeps upgrade tests off the real PATH and away from the live engram
// release: the download seam returns a path in a scratch directory instead.
func TestMain(m *testing.M) {
	testenv.Isolate()
	if err := os.Unsetenv("LSH_CHANNEL"); err != nil {
		panic(err)
	}
	toolLookPath = func(string) (string, error) { return "", exec.ErrNotFound }

	scratch, err := os.MkdirTemp("", "upgrade-test-engram-*")
	if err != nil {
		panic(err)
	}
	engramDownloadFn = func(system.PlatformProfile) (string, error) {
		return filepath.Join(scratch, "engram"), nil
	}

	code := m.Run()
	_ = os.RemoveAll(scratch)
	os.Exit(code)
}
