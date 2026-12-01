package cli

import (
	"context"
	"testing"

	runtimeopencode "github.com/gentleman-programming/gentle-ai/v5/internal/opencode"
)

func stubOpenCodeReviewRuntimeVersion(t *testing.T, version, declaration string) {
	t.Helper()
	t.Setenv(openCodeRelayContractEnvironment, declaration)
	old := runtimeopencode.VersionRunnerOverride
	t.Cleanup(func() { runtimeopencode.VersionRunnerOverride = old })
	freshOpenCodeRuntimeProbe(t)
	runtimeopencode.VersionRunnerOverride = func(context.Context, runtimeopencode.Command) (runtimeopencode.CommandOutput, error) {
		return runtimeopencode.CommandOutput{Stdout: []byte(version)}, nil
	}
}
