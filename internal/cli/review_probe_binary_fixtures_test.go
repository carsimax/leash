package cli

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/testsupport"
)

// buildReviewProbeBinary compiles the lsh command once per test process and
// returns the path of the resulting executable.
func buildReviewProbeBinary(t *testing.T) string {
	t.Helper()
	binary, output, err := testsupport.Build(filepath.Join("..", ".."), "./cmd/lsh", "-buildvcs=false")
	if err != nil {
		t.Fatalf("build CLI: %v\n%s", err, output)
	}
	return binary
}

// invokeReviewProbe runs `<binary> review <args...>` inside repo with the
// test's environment and reports stdout, stderr and the exit code. A non-zero
// exit is returned to the caller; only a process that never ran is fatal.
func invokeReviewProbe(t *testing.T, binary, repo string, args ...string) ([]byte, string, int) {
	t.Helper()
	command := exec.CommandContext(t.Context(), binary, append([]string{"review"}, args...)...)
	command.Dir = repo
	command.Env = os.Environ()
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	runErr := command.Run()
	if runErr != nil {
		var exitErr *exec.ExitError
		if !errors.As(runErr, &exitErr) || command.ProcessState == nil {
			t.Fatalf("run review %q: %v", args, runErr)
		}
	}
	return stdout.Bytes(), stderr.String(), command.ProcessState.ExitCode()
}
