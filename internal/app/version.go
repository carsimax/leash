package app

import (
	"runtime/debug"
	"strings"
)

// buildInfoReader is swappable for testing — prevents reading real BuildInfo in tests.
var buildInfoReader = debug.ReadBuildInfo

// DefaultVersion is the leash release version reported by a plain build.
const DefaultVersion = "1.0.2"

// ResolveVersion determines the effective version string.
// Priority: ldflags override > debug.BuildInfo.Main.Version > "dev".
//
// Any ldflagsVersion other than "dev" (including DefaultVersion, which main
// uses when no ldflags override is given) is returned as is and BuildInfo is
// never consulted. The "dev" sentinel falls back to BuildInfo.Main.Version
// (e.g. "v1.8.3", or "(devel)" for untagged builds).
func ResolveVersion(ldflagsVersion string) string {
	if ldflagsVersion != "dev" {
		return ldflagsVersion
	}

	info, ok := buildInfoReader()
	if !ok {
		return "dev"
	}

	v := info.Main.Version
	if v == "" || v == "(devel)" {
		return "dev"
	}

	return strings.TrimPrefix(v, "v")
}
