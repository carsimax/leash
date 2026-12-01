package update

import (
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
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

func TestHintsWarnWhenToolResolvesIntoCellar(t *testing.T) {
	orig := lookPath
	t.Cleanup(func() { lookPath = orig })
	lookPath = func(name string) (string, error) { return "/usr/local/Cellar/" + name + "/1/bin/" + name, nil }
	profile := system.PlatformProfile{OS: "darwin", Supported: true}
	for tool, hint := range map[string]string{"engram": engramHint(profile), "gga": ggaHint(profile)} {
		if !strings.Contains(hint, "brew uninstall "+tool) {
			t.Errorf("%sHint = %q, want it to contain `brew uninstall %s`", tool, hint, tool)
		}
	}
}
