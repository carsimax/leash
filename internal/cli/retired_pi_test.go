package cli

import (
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/catalog"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

func TestRetiredPiAgentIsRejectedLikeAnyUnsupportedAgent(t *testing.T) {
	_, err := NormalizeInstallFlags(InstallFlags{Agents: []string{"pi"}}, system.DetectionResult{})
	if err == nil {
		t.Fatal("NormalizeInstallFlags(--agent pi) error = nil, want the unsupported-agent rejection")
	}
	msg := err.Error()
	if !strings.HasPrefix(msg, `unsupported agent "pi" (valid: `) {
		t.Fatalf("error = %q, want prefix %q", msg, `unsupported agent "pi" (valid: `)
	}
	valid := strings.TrimSuffix(strings.TrimPrefix(msg, `unsupported agent "pi" (valid: `), ")")
	for _, id := range strings.Split(valid, ", ") {
		if id == "pi" {
			t.Fatalf("error = %q, want pi absent from the valid agents", msg)
		}
	}
	for _, agent := range catalog.AllAgents() {
		if string(agent.ID) == "pi" {
			t.Fatal("catalog still lists pi")
		}
	}
}

func TestRetiredPiFlagsAreRejectedByInstallAndSync(t *testing.T) {
	for _, flag := range []string{"--pi-background-subagents=on", "--pi-exclude-package=npm:gentle-pi"} {
		name := strings.TrimPrefix(strings.SplitN(flag, "=", 2)[0], "--")
		want := "flag provided but not defined: -" + name
		if _, err := ParseInstallFlags([]string{flag}); err == nil || err.Error() != want {
			t.Fatalf("ParseInstallFlags(%q) error = %v, want %q", flag, err, want)
		}
		if _, err := ParseSyncFlags([]string{flag}); err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Fatalf("ParseSyncFlags(%q) error = %v, want prefix %q", flag, err, want)
		}
	}
}
