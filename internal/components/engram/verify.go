package engram

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// lookPath finds engram on PATH for VerifyInstalled.
var lookPath = exec.LookPath

// runVersionCommand runs `<command> version` and returns stdout.
var runVersionCommand = func(ctx context.Context, command string) ([]byte, error) {
	return runEngramCommand(ctx, command, "version")
}

// VerifyInstalled checks that an Engram binary is available: the caller's
// binary when one is named, otherwise engram on PATH.
func VerifyInstalled() error {
	if _, ok := CallerBinary(); ok {
		return ValidateCallerBinary()
	}
	if _, err := lookPath(engramBinaryName); err != nil {
		return fmt.Errorf("engram binary not found in PATH: %w", err)
	}
	return nil
}

// VerifyVersion returns the version line of the caller's binary, or of
// engram on PATH.
func VerifyVersion() (string, error) {
	if binary, ok := CallerBinary(); ok {
		return VerifyVersionCommand(binary)
	}
	return VerifyVersionCommand(engramBinaryName)
}

// VerifyVersionCommand returns the trimmed output of `<command> version`.
func VerifyVersionCommand(command string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), commandProbeTimeout)
	defer cancel()
	output, err := runVersionCommand(ctx, command)
	if err != nil {
		return "", fmt.Errorf("engram version command failed: %w", err)
	}
	version := strings.TrimSpace(string(output))
	if version == "" {
		return "", errors.New("engram version returned empty output")
	}
	return version, nil
}

// SetVersionForTest makes the version command answer version for the test.
func SetVersionForTest(t interface {
	Helper()
	Cleanup(func())
}, version string) {
	t.Helper()
	CountVersionCallsForTest(t, version)
}

// CountVersionCallsForTest makes the version command answer version for the
// test and returns the number of times it was asked.
func CountVersionCallsForTest(t interface {
	Helper()
	Cleanup(func())
}, version string) *int {
	t.Helper()
	calls := new(int)
	previous := runVersionCommand
	runVersionCommand = func(context.Context, string) ([]byte, error) {
		*calls++
		return []byte(version), nil
	}
	t.Cleanup(func() { runVersionCommand = previous })
	return calls
}
