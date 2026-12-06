package update

import "github.com/gentleman-programming/gentle-ai/v5/internal/system"

// LshManualUpdateHint is how this source-built fork is updated.
const LshManualUpdateHint = "git pull && go install ./cmd/lsh"

const engramUpgradeHint = "lsh upgrade (downloads pre-built binary)"

// updateHint tells the user how to update tool; empty for a tool lsh has no
// advice for.
func updateHint(tool ToolInfo, profile system.PlatformProfile) string {
	if tool.Name == "engram" {
		return engramHint(profile)
	}
	return ""
}

// engramHint points at `lsh upgrade`, unless Homebrew owns the engram on
// PATH, which lsh never replaces.
func engramHint(_ system.PlatformProfile) string {
	if path, err := lookPath("engram"); err == nil && system.IsHomebrewManagedPath(path) {
		return system.HomebrewManagedWarning("engram")
	}
	return engramUpgradeHint
}
