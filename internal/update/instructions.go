package update

import (
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

// GentleAIManualUpdateHint is the only way gentle-ai is updated: this fork is
// built from source, so neither the update check nor `upgrade` touches it.
const GentleAIManualUpdateHint = "git pull && go build -o gentle-ai ./cmd/gentle-ai"

// updateHint returns a platform-specific instruction string for updating the given tool.
func updateHint(tool ToolInfo, profile system.PlatformProfile) string {
	switch tool.Name {
	case "engram":
		return engramHint(profile)
	case "gga":
		return ggaHint(profile)
	default:
		return ""
	}
}

func engramHint(_ system.PlatformProfile) string {
	if hint := homebrewManagedHint("engram"); hint != "" {
		return hint
	}
	return "gentle-ai upgrade (downloads pre-built binary)"
}

func ggaHint(_ system.PlatformProfile) string {
	if hint := homebrewManagedHint("gga"); hint != "" {
		return hint
	}
	return "gentle-ai upgrade (git clone + install.sh), or see https://github.com/Gentleman-Programming/gentleman-guardian-angel"
}

// homebrewManagedHint returns the Homebrew warning when tool resolves to a
// Homebrew-managed binary; gentle-ai neither upgrades it nor runs brew.
func homebrewManagedHint(tool string) string {
	if path, err := lookPath(tool); err == nil && system.IsHomebrewManagedPath(path) {
		return system.HomebrewManagedWarning(tool)
	}
	return ""
}
