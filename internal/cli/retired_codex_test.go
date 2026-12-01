package cli

import (
	"sort"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/catalog"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

func TestRetiredCodexAgentIsRejectedLikeAnyUnsupportedAgent(t *testing.T) {
	names := make([]string, 0)
	for _, agent := range catalog.AllAgents() {
		if string(agent.ID) == "codex" {
			t.Fatal("catalog still lists codex")
		}
		names = append(names, string(agent.ID))
	}
	sort.Strings(names)
	want := `unsupported agent "codex" (valid: ` + strings.Join(names, ", ") + `)`

	if _, err := NormalizeInstallFlags(InstallFlags{Agents: []string{"codex"}}, system.DetectionResult{}); err == nil || err.Error() != want {
		t.Fatalf("NormalizeInstallFlags(--agent codex) error = %v, want %q", err, want)
	}
	if _, err := RunSync([]string{"--agents", "codex", "--dry-run"}); err == nil || err.Error() != want {
		t.Fatalf("RunSync(--agents codex) error = %v, want %q", err, want)
	}
	if _, err := RunInstall([]string{"--agent", "codex", "--component", "engram"}, macOSDetectionResult()); err == nil || err.Error() != want {
		t.Fatalf("RunInstall(--agent codex) error = %v, want %q", err, want)
	}
}

func TestRetiredCodexTelemetryRuntimeVerbIsRejected(t *testing.T) {
	err := runTelemetryRuntimeInput([]string{"codex", "--json"}, &strings.Builder{}, strings.NewReader("{}"))
	want := "usage: gentle-ai telemetry runtime <send|claude> --json (bounded aggregate or hook on stdin)"
	if err == nil || err.Error() != want {
		t.Fatalf("runTelemetryRuntimeInput(codex) error = %v, want %q", err, want)
	}
}
