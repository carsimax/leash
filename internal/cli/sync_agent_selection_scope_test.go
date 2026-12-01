package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
)

// Regression test for issue. The reported machine had Windsurf and Cursor
// installed but selected only OpenCode. Because the CodeGraph sync steps
// discovered agents from the filesystem rather than the persisted selection,
// every sync rewrote ~/.codeium/windsurf/memories/global_rules.md and ~/.cursor/rules/gentle-ai.mdc.
func TestSyncNeverWritesOutsideSelectedAgents(t *testing.T) {
	home := t.TempDir()

	opencodeDir := filepath.Join(home, ".config", "opencode")
	windsurfPrompt := filepath.Join(home, ".codeium", "windsurf", "memories", "global_rules.md")
	cursorPrompt := filepath.Join(home, ".cursor", "rules", "gentle-ai.mdc")

	// OpenCode is selected and already has effective CodeGraph MCP wiring, so
	// the reconcile path stays quiet and no installer subprocess is spawned.
	mustWriteFile(t, filepath.Join(opencodeDir, "opencode.json"), []byte(`{
  "mcp": {
    "codegraph": {
      "type": "local",
      "enabled": true,
      "command": ["codegraph", "serve", "--mcp"]
    }
  }
}`))
	// A managed guidance marker makes CodeGraph report as configured.
	mustWriteFile(t, filepath.Join(opencodeDir, "AGENTS.md"),
		[]byte("<!-- gentle-ai:codegraph-guidance -->\nstale\n<!-- /gentle-ai:codegraph-guidance -->\n"))

	// Windsurf and Cursor exist on the machine but were never selected.
	windsurfBefore := "user windsurf instructions\n"
	cursorBefore := "user cursor rules\n"
	mustWriteFile(t, windsurfPrompt, []byte(windsurfBefore))
	mustWriteFile(t, cursorPrompt, []byte(cursorBefore))

	if err := state.Write(home, state.InstallState{
		InstalledAgents: []string{string(model.AgentClaudeCode)},
		Persona:         string(model.PersonaNeutral),
	}); err != nil {
		t.Fatalf("seed state: %v", err)
	}

	origLookPath := cmdLookPath
	cmdLookPath = func(string) (string, error) { return "/bin/codegraph", nil }
	t.Cleanup(func() { cmdLookPath = origLookPath })

	result, err := RunSyncWithSelection(home, model.Selection{
		Agents:         []model.AgentID{model.AgentClaudeCode},
		CommunityTools: []model.CommunityToolID{model.CommunityToolCodeGraph},
		Persona:        model.PersonaNeutral,
	})
	if err != nil {
		t.Fatalf("RunSyncWithSelection() error = %v", err)
	}
	for _, path := range result.ChangedFiles {
		if strings.Contains(path, string(filepath.Separator)+".codeium"+string(filepath.Separator)) ||
			strings.Contains(path, string(filepath.Separator)+".cursor"+string(filepath.Separator)) {
			t.Errorf("sync reported a change in an unselected agent: %q", path)
		}
	}

	for path, want := range map[string]string{windsurfPrompt: windsurfBefore, cursorPrompt: cursorBefore} {
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("ReadFile(%q): %v", path, err)
		}
		if string(got) != want {
			t.Errorf("sync rewrote unselected agent file %q:\n--- got ---\n%s\n--- want ---\n%s", path, got, want)
		}
	}
}
