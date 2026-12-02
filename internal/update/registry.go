package update

import (
	"path/filepath"
)

// Tools is the static registry of managed tools that can be checked for updates.
// gentle-ai itself is deliberately absent: it is a source build updated with
// GentleAIManualUpdateHint.
//
// InstallMethod controls which upgrade strategy the executor uses:
//   - InstallBinary: downloaded binary from GitHub Releases
//
// A tool resolving to a Homebrew-managed binary is never upgraded: the
// executor reports a `brew uninstall` warning instead.
var Tools = []ToolInfo{
	{
		Name:              "engram",
		Owner:             "Gentleman-Programming",
		Repo:              "engram",
		DetectCmd:         []string{"engram", "version"},
		VersionPrefix:     "v",
		ReleaseTagPattern: `^v[0-9]+\.[0-9]+\.[0-9]+$`,
		// engram: release binary download on every platform.
		InstallMethod: InstallBinary,
		// FallbackPaths covers ~/.local/bin when it is not yet in PATH: the binary
		// installer places engram there when /usr/local/bin is not writable, and
		// the current process does not see PATH changes until a new shell starts.
		FallbackPaths: func(homeDir string) []string {
			if homeDir == "" {
				return nil
			}
			return []string{filepath.Join(homeDir, ".local", "bin", "engram")}
		},
	},
}
