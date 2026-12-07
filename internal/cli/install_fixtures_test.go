package cli

import (
	"path/filepath"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

// RunInstall prepares and runs an install from raw arguments in one call.
// Production code always reuses a prepared plan; this convenience exists for
// tests only.
func RunInstall(args []string, detection system.DetectionResult) (InstallResult, error) {
	prepared, err := PrepareInstall(args, detection)
	if err != nil {
		return InstallResult{}, err
	}
	return RunPreparedInstall(prepared, detection)
}

// stubEngramLookPath turns Engram setup off and makes `engram` resolve to a
// path under home that is never executed, so the Engram component only merges
// its settings. Every other binary keeps the previous lookup.
func stubEngramLookPath(t *testing.T, home string) {
	t.Helper()
	t.Setenv("LSH_ENGRAM_SETUP_MODE", "off")
	fake := filepath.Join(home, "test-engram-not-executed")
	previous := cmdLookPath
	cmdLookPath = func(name string) (string, error) {
		if name == "engram" {
			return fake, nil
		}
		return previous(name)
	}
	t.Cleanup(func() { cmdLookPath = previous })
}
