package update

import (
	"strings"
	"testing"
)

func TestWindowsUpgradeContainsNoRemoteBinaryOrScriptPath(t *testing.T) {
	for name, content := range map[string]string{
		"strategy.go":     readRepositoryFile(t, "internal", "update", "upgrade", "strategy.go"),
		"instructions.go": readRepositoryFile(t, "internal", "update", "instructions.go"),
	} {
		for _, forbidden := range []string{"Install-ViaBinary", "_windows_", "scripts/install.ps1", "ExecutionPolicy", "checksumsUrl"} {
			if strings.Contains(content, forbidden) {
				t.Errorf("%s retains forbidden Windows distribution path %q", name, forbidden)
			}
		}
	}
}
