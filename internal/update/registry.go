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
//   - InstallScript: the project's install.sh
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
	{
		Name:          "gga",
		Owner:         "Gentleman-Programming",
		Repo:          "gentleman-guardian-angel",
		DetectCmd:     []string{"gga", "--version"},
		VersionPrefix: "v",
		// gga: git clone + install.sh.
		// GGA does not publish pre-built release binary assets — only source archives.
		// Using InstallScript runs curl | bash via the project's install.sh.
		InstallMethod: InstallScript,
		// FallbackPaths covers the install.sh locations (~/.local/bin/gga and
		// ~/bin/gga), which may not be in PATH immediately after install.
		FallbackPaths: func(homeDir string) []string {
			if homeDir == "" {
				return nil
			}
			return []string{
				filepath.Join(homeDir, ".local", "bin", "gga"),
				filepath.Join(homeDir, "bin", "gga"),
			}
		},
	},
}
