// Package system reports what the installer needs to know about the machine
// it runs on and makes the few process-level adjustments it needs. It never
// installs anything and never runs brew.
package system

import (
	"errors"
	"fmt"
	"runtime"
)

// EngramBinEnv names the environment variable through which a caller supplies
// its own Engram binary. When it is set, no tool is probed.
const EngramBinEnv = "LSH_ENGRAM_BIN"

// ErrUnsupportedOS is wrapped by every platform guard failure.
var ErrUnsupportedOS = errors.New("unsupported operating system")

const supportedOS = "darwin"

// IsSupportedOS reports whether goos is macOS.
func IsSupportedOS(goos string) bool {
	return goos == supportedOS
}

// EnsureCurrentOSSupported checks the OS this binary was built for.
func EnsureCurrentOSSupported() error {
	return EnsureSupportedOS(runtime.GOOS)
}

// EnsureSupportedOS returns an error wrapping ErrUnsupportedOS unless goos is
// macOS.
func EnsureSupportedOS(goos string) error {
	if IsSupportedOS(goos) {
		return nil
	}
	return fmt.Errorf("%w: only macOS is supported (detected %s)", ErrUnsupportedOS, goos)
}

// EnsureSupportedPlatform checks profile.OS. The Supported flag is not
// consulted.
func EnsureSupportedPlatform(profile PlatformProfile) error {
	return EnsureSupportedOS(profile.OS)
}
