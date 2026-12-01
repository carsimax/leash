package cli

import (
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/catalog"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

func TestRetiredOpenCodeAgentIsRejectedLikeAnyUnsupportedAgent(t *testing.T) {
	_, err := NormalizeInstallFlags(InstallFlags{Agents: []string{"opencode"}}, system.DetectionResult{})
	if err == nil {
		t.Fatal("NormalizeInstallFlags(--agent opencode) error = nil, want the unsupported-agent rejection")
	}
	msg := err.Error()
	if !strings.HasPrefix(msg, `unsupported agent "opencode" (valid: `) {
		t.Fatalf("error = %q, want prefix %q", msg, `unsupported agent "opencode" (valid: `)
	}
	valid := strings.TrimSuffix(strings.TrimPrefix(msg, `unsupported agent "opencode" (valid: `), ")")
	for _, id := range strings.Split(valid, ", ") {
		if id == "opencode" {
			t.Fatalf("error = %q, want opencode absent from the valid agents", msg)
		}
	}
	for _, agent := range catalog.AllAgents() {
		if string(agent.ID) == "opencode" {
			t.Fatal("catalog still lists opencode")
		}
	}
}

func TestRetiredOpenCodeBackgroundFlagIsRejectedByInstallAndSync(t *testing.T) {
	const flag = "--opencode-background-subagents=on"
	want := "flag provided but not defined: -opencode-background-subagents"
	if _, err := ParseInstallFlags([]string{flag}); err == nil || err.Error() != want {
		t.Fatalf("ParseInstallFlags(%q) error = %v, want %q", flag, err, want)
	}
	if _, err := ParseSyncFlags([]string{flag}); err == nil || !strings.HasPrefix(err.Error(), want) {
		t.Fatalf("ParseSyncFlags(%q) error = %v, want prefix %q", flag, err, want)
	}
}

func TestRetiredOpenCodeAgentIsRejectedBySync(t *testing.T) {
	if _, err := RunSync([]string{"--agents", "opencode", "--dry-run"}); err == nil || !strings.HasPrefix(err.Error(), `unsupported agent "opencode" (valid: `) {
		t.Fatalf("RunSync(--agents opencode) error = %v, want the unsupported-agent rejection", err)
	}
}
