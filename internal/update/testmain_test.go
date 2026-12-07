package update

import (
	"os"
	"os/exec"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/testsupport"
)

// TestMain keeps the package away from the developer's gh CLI and ambient
// GitHub tokens, and from a channel override in the environment.
func TestMain(m *testing.M) {
	if err := os.Unsetenv("LSH_CHANNEL"); err != nil {
		panic(err)
	}
	ghLookPath = func(string) (string, error) { return "", exec.ErrNotFound }
	if err := os.Setenv("GITHUB_TOKEN", "local-test-token"); err != nil {
		panic(err)
	}
	if err := os.Setenv("GH_TOKEN", ""); err != nil {
		panic(err)
	}

	code := m.Run()
	testsupport.Cleanup()
	os.Exit(code)
}
