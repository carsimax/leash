package update

import (
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

// LshManualUpdateHint is the only way lsh is updated: this fork is
// built from source, so neither the update check nor `upgrade` touches it.
const LshManualUpdateHint = "git pull && go build -o lsh ./cmd/lsh"

// updateHint returns a platform-specific instruction string for updating the given tool.
func updateHint(tool ToolInfo, profile system.PlatformProfile) string {
	switch tool.Name {
	case "engram":
		return engramHint(profile)
	default:
		return ""
	}
}

func engramHint(_ system.PlatformProfile) string {
	if hint := homebrewManagedHint("engram"); hint != "" {
		return hint
	}
	return "lsh upgrade (downloads pre-built binary)"
}

// homebrewManagedHint returns the Homebrew warning when tool resolves to a
// Homebrew-managed binary; lsh neither upgrades it nor runs brew.
func homebrewManagedHint(tool string) string {
	if path, err := lookPath(tool); err == nil && system.IsHomebrewManagedPath(path) {
		return system.HomebrewManagedWarning(tool)
	}
	return ""
}
