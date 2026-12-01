package cli

import (
	"sort"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/catalog"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

func TestRetiredGeminiAndAntigravityAreRejectedLikeAnyUnsupportedAgent(t *testing.T) {
	names := make([]string, 0)
	for _, agent := range catalog.AllAgents() {
		if id := string(agent.ID); id == "gemini-cli" || id == "antigravity" {
			t.Fatalf("catalog still lists %s", id)
		}
		names = append(names, string(agent.ID))
	}
	sort.Strings(names)

	for _, retired := range []string{"gemini-cli", "antigravity"} {
		want := `unsupported agent "` + retired + `" (valid: ` + strings.Join(names, ", ") + `)`
		if _, err := NormalizeInstallFlags(InstallFlags{Agents: []string{retired}}, system.DetectionResult{}); err == nil || err.Error() != want {
			t.Fatalf("NormalizeInstallFlags(--agent %s) error = %v, want %q", retired, err, want)
		}
		if _, err := RunSync([]string{"--agents", retired, "--dry-run"}); err == nil || err.Error() != want {
			t.Fatalf("RunSync(--agents %s) error = %v, want %q", retired, err, want)
		}
		if _, err := RunInstall([]string{"--agent", retired, "--component", "engram"}, macOSDetectionResult()); err == nil || err.Error() != want {
			t.Fatalf("RunInstall(--agent %s) error = %v, want %q", retired, err, want)
		}
	}
}
