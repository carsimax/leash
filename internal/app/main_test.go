package app

import (
	"fmt"
	"os"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/testenv"
)

// TestMain gives every test a throwaway HOME: RunArgs migrates a legacy
// install under the real home directory, which tests must never touch.
func TestMain(m *testing.M) {
	testenv.Isolate()
	home, err := os.MkdirTemp("", "lsh-app-test-home-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Setenv("HOME", home)
	code := m.Run()
	os.RemoveAll(home)
	os.Exit(code)
}
