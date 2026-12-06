package agents

import (
	"path/filepath"
	"strings"
)

// JSONSettingsPath returns adapter's native settings path when its extension
// is .json or .jsonc in any letter case, and the empty string otherwise.
func JSONSettingsPath(homeDir string, adapter Adapter) string {
	path := adapter.SettingsPath(homeDir)
	switch strings.ToLower(filepath.Ext(path)) {
	case ".json", ".jsonc":
		return path
	default:
		return ""
	}
}
