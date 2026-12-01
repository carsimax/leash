package testenv_test

import (
	"os"
	"testing"
)

// isolateSentinelSubprocessEnv triggers the sentinel-check stand-in in
// isolate_xdg_test.go, re-executing this test binary before any test runs.
const isolateSentinelSubprocessEnv = "GENTLE_AI_TESTENV_ISOLATE_SUBPROCESS"

func TestMain(m *testing.M) {
	if os.Getenv(isolateSentinelSubprocessEnv) == "xdg" {
		runOpenCodeSentinelSubprocess()
	}
	os.Exit(m.Run())
}
