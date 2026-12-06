package update

import "path/filepath"

// Tools is the registry of managed tools, in check order.
var Tools = []ToolInfo{
	{
		Name:              "engram",
		Owner:             "Gentleman-Programming",
		Repo:              "engram",
		DetectCmd:         []string{"engram", "version"},
		VersionPrefix:     "v",
		ReleaseTagPattern: `^v[0-9]+\.[0-9]+\.[0-9]+$`,
		InstallMethod:     InstallBinary,
		FallbackPaths:     engramFallbackPaths,
	},
}

// engramFallbackPaths is where lsh installs engram, for a PATH that has not
// picked the directory up yet.
func engramFallbackPaths(homeDir string) []string {
	if homeDir == "" {
		return nil
	}
	return []string{filepath.Join(homeDir, ".local", "bin", "engram")}
}
