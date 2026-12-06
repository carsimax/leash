package app

import (
	"runtime/debug"
	"strings"
)

// DefaultVersion is the release version a plain build reports.
const DefaultVersion = "1.0.2"

// devVersion is the placeholder that asks ResolveVersion to consult the build
// information.
const devVersion = "dev"

// Version is the running version. cmd/lsh assigns it before Run.
var Version = devVersion

// buildInfoReader is replaced by tests.
var buildInfoReader = debug.ReadBuildInfo

// ResolveVersion returns the version given at build time, or, for the "dev"
// placeholder, the main module version recorded in the binary when there is
// one.
func ResolveVersion(ldflagsVersion string) string {
	if ldflagsVersion != devVersion {
		return ldflagsVersion
	}
	info, ok := buildInfoReader()
	if !ok || info == nil {
		return devVersion
	}
	moduleVersion := info.Main.Version
	if moduleVersion == "" || moduleVersion == "(devel)" {
		return devVersion
	}
	return strings.TrimPrefix(moduleVersion, "v")
}
