package reviewassets_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/reviewassets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

type themeFile struct {
	Name      string            `json:"name"`
	Base      string            `json:"base"`
	Overrides map[string]string `json:"overrides"`
}

func TestInstallNativeAgentsWritesLeashThemes(t *testing.T) {
	home := t.TempDir()
	adapter, err := agents.NewAdapter(model.AgentClaudeCode)
	if err != nil {
		t.Fatal(err)
	}
	settings := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settings), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := reviewassets.InstallNativeAgents(home, adapter, reviewassets.InstallOptions{})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]struct{ name, base, claude, orange string }{
		"leash-dark.json":  {"Leash Dark", "dark", "#C15F3C", "#C15F3C"},
		"leash-light.json": {"Leash Light", "light", "#C15F3C", "#C15F3C"},
	}
	for file, w := range want {
		path := filepath.Join(home, ".claude", "themes", file)
		if !containsFile(res.Files, path) {
			t.Fatalf("result files %v lack %s", res.Files, path)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var th themeFile
		if err := json.Unmarshal(data, &th); err != nil {
			t.Fatalf("%s: invalid JSON: %v", file, err)
		}
		if th.Name != w.name || th.Base != w.base || th.Overrides["claude"] != w.claude || th.Overrides["orange_FOR_SUBAGENTS_ONLY"] != w.orange {
			t.Fatalf("%s: unexpected theme %+v", file, th)
		}
		for _, c := range []string{"red", "blue", "green", "yellow", "purple", "orange", "pink", "cyan"} {
			if th.Overrides[c+"_FOR_SUBAGENTS_ONLY"] == "" {
				t.Fatalf("%s: missing %s subagent token", file, c)
			}
		}
	}
	got, err := os.ReadFile(settings)
	if err != nil || strings.Contains(string(got), "theme") || string(got) != "{}\n" {
		t.Fatalf("settings.json changed: %q err=%v", got, err)
	}
	again, err := reviewassets.InstallNativeAgents(home, adapter, reviewassets.InstallOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if again.Changed || len(again.Files) != 0 {
		t.Fatalf("second install reported changes: %+v", again)
	}
}

func TestInstalledAgentsCarrySubagentColor(t *testing.T) {
	home := t.TempDir()
	adapter, err := agents.NewAdapter(model.AgentClaudeCode)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reviewassets.InstallNativeAgents(home, adapter, reviewassets.InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"lsh-work": "orange", "lsh-explore": "cyan", "lsh-verify": "green", "lsh-fix": "yellow",
		"lsh-judge-a": "purple", "lsh-judge-b": "pink", "review-risk": "red", "review-resilience": "yellow",
		"review-readability": "blue", "review-reliability": "green", "review-refuter": "purple",
	}
	for name, color := range want {
		data, err := os.ReadFile(filepath.Join(home, ".claude", "agents", name+".md"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), "\ncolor: "+color+"\n") {
			t.Fatalf("%s: missing color: %s", name, color)
		}
	}
}
