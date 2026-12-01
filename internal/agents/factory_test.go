package agents

import (
	"errors"
	"reflect"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

func TestDefaultRegistrySupportedAgentsMatchesFactoryAgents(t *testing.T) {
	registry, err := NewDefaultRegistry()
	if err != nil {
		t.Fatalf("NewDefaultRegistry() returned error: %v", err)
	}

	want := []model.AgentID{
		model.AgentClaudeCode,
	}

	if got := registry.SupportedAgents(); !reflect.DeepEqual(got, want) {
		t.Fatalf("SupportedAgents() = %v, want %v", got, want)
	}
}

// TestFactoryRejectsRetiredAgents pins that Claude Code is the only agent the
// factory builds: every retired agent ID is an unsupported agent.
func TestFactoryRejectsRetiredAgents(t *testing.T) {
	for _, id := range []string{
		"cursor", "kiro-ide", "kimi", "qwen-code", "windsurf", "kilocode",
		"vscode-copilot", "github-copilot-cli", "openclaw", "trae-ide", "hermes", "conductor",
		"openclaw-beta",
	} {
		t.Run(id, func(t *testing.T) {
			_, err := NewAdapter(model.AgentID(id))
			if err == nil {
				t.Fatalf("NewAdapter(%q) expected unsupported agent error", id)
			}
			if !errors.Is(err, ErrAgentNotSupported) {
				t.Fatalf("NewAdapter(%q) error = %v, want ErrAgentNotSupported", id, err)
			}
		})
	}
}

// TestScanConfigsAgreesWithAdapterGlobalConfigDir pins scan-vs-adapter agreement:
// every registered adapter's GlobalConfigDir must match the path reported by ScanConfigs.
func TestScanConfigsAgreesWithAdapterGlobalConfigDir(t *testing.T) {
	home := t.TempDir()
	cfg := make(map[string]string)
	for _, c := range system.ScanConfigs(home) {
		cfg[c.Agent] = c.Path
	}
	reg, _ := NewDefaultRegistry()
	for _, id := range reg.SupportedAgents() {
		if a, ok := reg.Get(id); ok && cfg[string(id)] != a.GlobalConfigDir(home) {
			t.Errorf("agent %q: ScanConfigs=%q, want %q", id, cfg[string(id)], a.GlobalConfigDir(home))
		}
	}
}
