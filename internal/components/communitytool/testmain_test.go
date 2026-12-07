package communitytool

import (
	"errors"
	"os"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/testenv"
)

// TestMain isolates the package from the developer's environment: no ambient
// runtime-dir overrides, no real npm or pnpm lookups through PATH.
func TestMain(m *testing.M) {
	testenv.Isolate()

	codeGraphPackageLookPath = func(name string) (string, error) {
		if name == "npm" {
			return "/bin/npm", nil
		}
		return "", errors.New("not found")
	}
	codeGraphPnpmGlobalBin = func() (string, error) { return "/bin", nil }
	codeGraphCLIUsable = func(string) bool { return true }

	os.Exit(m.Run())
}
