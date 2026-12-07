package app

import (
	"bytes"
	"context"
	"errors"
	"os"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

// setupMockHome makes home the user's home directory for the rest of the
// test. Both HOME and USERPROFILE are redirected; at cleanup each gets back
// the value it held before (an unset variable comes back empty).
func setupMockHome(t *testing.T, home string) {
	t.Helper()
	previous := map[string]string{
		"HOME":        os.Getenv("HOME"),
		"USERPROFILE": os.Getenv("USERPROFILE"),
	}
	for key := range previous {
		os.Setenv(key, home)
	}
	t.Cleanup(func() {
		for key, value := range previous {
			os.Setenv(key, value)
		}
	})
}

// k9Swap replaces the package seam at target with value and puts the
// original back when the test ends.
func k9Swap[T any](t *testing.T, target *T, value T) {
	t.Helper()
	original := *target
	*target = value
	t.Cleanup(func() { *target = original })
}

// k9AssumeInteractiveTTY makes every file descriptor look like a terminal
// until the test ends.
func k9AssumeInteractiveTTY(t *testing.T) {
	t.Helper()
	k9Swap(t, &isattyFn, func(uintptr) bool { return true })
}

// k9PlatformOK lets the platform check pass for the rest of the test.
func k9PlatformOK(t *testing.T) {
	t.Helper()
	k9Swap(t, &ensureCurrentOSSupported, func() error { return nil })
}

// k9PlatformFails makes the platform check fail with msg.
func k9PlatformFails(t *testing.T, msg string) {
	t.Helper()
	k9Swap(t, &ensureCurrentOSSupported, func() error { return errors.New(msg) })
}

// k9Detection makes system detection answer result and err.
func k9Detection(t *testing.T, result system.DetectionResult, err error) {
	t.Helper()
	k9Swap(t, &detectSystem, func(context.Context) (system.DetectionResult, error) { return result, err })
}

// k9SupportedDetection is a detection result for a supported host.
func k9SupportedDetection() system.DetectionResult {
	return system.DetectionResult{System: system.SystemInfo{Supported: true}}
}

// k9Run calls RunArgs with a fresh buffer and returns what it printed.
func k9Run(args ...string) (string, error) {
	var out bytes.Buffer
	err := RunArgs(args, &out)
	return out.String(), err
}
