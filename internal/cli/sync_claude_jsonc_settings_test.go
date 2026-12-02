package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/backup"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
)

func TestRunSyncAddsClaudeHooksToJSONCSettings(t *testing.T) {
	home := installTestHome(t)
	restoreBackupHome := backup.UserHomeDirFn
	backup.UserHomeDirFn = func() (string, error) { return home, nil }
	t.Cleanup(func() { backup.UserHomeDirFn = restoreBackupHome })
	if err := state.Write(home, state.InstallState{
		InstalledAgents:     []string{string(model.AgentClaudeCode)},
		SelectionConfigured: true,
		Persona:             "neutral",
	}); err != nil {
		t.Fatalf("state.Write() error = %v", err)
	}
	const userText = "{\n  // Personal settings.\n  \"model\": \"opus\", /* chosen by hand */\n"
	settings := filepath.Join(home, ".claude", "settings.json")
	mustWriteFile(t, settings, []byte(userText+"}\n"))

	if _, err := RunSync([]string{"--agents", "claude-code"}); err != nil {
		t.Fatalf("RunSync() over JSONC Claude settings error = %v", err)
	}

	data, err := os.ReadFile(settings)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data), userText) {
		t.Fatalf("sync did not preserve the JSONC settings text:\n%s", data)
	}
	for _, command := range []string{"gentle-ai review stop-hook --agent claude-code", "gentle-ai skill-registry refresh"} {
		if !strings.Contains(string(data), command) {
			t.Fatalf("sync did not install hook %q:\n%s", command, data)
		}
	}
}

func TestRunSyncRemovesLegacyTelemetryHooksFromJSONCSettings(t *testing.T) {
	home := installTestHome(t)
	restoreBackupHome := backup.UserHomeDirFn
	backup.UserHomeDirFn = func() (string, error) { return home, nil }
	t.Cleanup(func() { backup.UserHomeDirFn = restoreBackupHome })
	if err := state.Write(home, state.InstallState{
		InstalledAgents:     []string{string(model.AgentClaudeCode)},
		SelectionConfigured: true,
		Persona:             "neutral",
	}); err != nil {
		t.Fatalf("state.Write() error = %v", err)
	}
	settings := filepath.Join(home, ".claude", "settings.json")
	mustWriteFile(t, settings, []byte("{\n  // mine\n  \"hooks\": {\"SubagentStop\": [{\"matcher\":\"\",\"hooks\":[{\"type\":\"command\",\"command\":\"gentle-ai telemetry runtime claude --json\"}]}]}\n}\n"))

	if _, err := RunSync([]string{"--agents", "claude-code"}); err != nil {
		t.Fatalf("RunSync() error = %v", err)
	}
	data, err := os.ReadFile(settings)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "telemetry") || !strings.Contains(string(data), "// mine") {
		t.Fatalf("sync did not remove legacy hook or lost comment:\n%s", data)
	}
}

func TestRunSyncRemovesLegacyThemeLeftoversOnly(t *testing.T) {
	home := installTestHome(t)
	restoreBackupHome := backup.UserHomeDirFn
	backup.UserHomeDirFn = func() (string, error) { return home, nil }
	t.Cleanup(func() { backup.UserHomeDirFn = restoreBackupHome })
	if err := state.Write(home, state.InstallState{
		InstalledAgents:     []string{string(model.AgentClaudeCode)},
		SelectionConfigured: true,
		Persona:             "neutral",
	}); err != nil {
		t.Fatalf("state.Write() error = %v", err)
	}
	settings := filepath.Join(home, ".claude", "settings.json")
	mustWriteFile(t, settings, []byte("{\n  // mine\n  \"model\": \"opus\",\n  \"theme\": \"gentleman\"\n}\n"))
	themes := filepath.Join(home, ".claude", "themes")
	managed := "{\n  \"name\": \"gentleman\",\n  \"base\": \"dark\",\n  \"overrides\": {\n    \"briefLabelYou\": \"#DCA561\",\n    \"chromeYellow\": \"#DCA561\",\n    \"diffAdded\": \"#3F4A2D\",\n    \"diffAddedWord\": \"#76946A\",\n    \"diffRemoved\": \"#5C3838\",\n    \"diffRemovedWord\": \"#C34043\",\n    \"rainbow_yellow\": \"#DCA561\",\n    \"yellow_FOR_SUBAGENTS_ONLY\": \"#DCA561\"\n  }\n}\n"
	mustWriteFile(t, filepath.Join(themes, "gentleman.json"), []byte(managed))
	mustWriteFile(t, filepath.Join(themes, "gentleman-cute.json"), []byte(`{"name":"mine"}`))

	if _, err := RunSync([]string{"--agents", "claude-code"}); err != nil {
		t.Fatalf("RunSync() error = %v", err)
	}
	data, err := os.ReadFile(settings)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), `"theme"`) || !strings.Contains(string(data), "// mine") || !strings.Contains(string(data), `"model": "opus"`) {
		t.Fatalf("sync did not remove only the theme key:\n%s", data)
	}
	if _, err := os.Stat(filepath.Join(themes, "gentleman.json")); !os.IsNotExist(err) {
		t.Fatalf("managed theme file should be removed: %v", err)
	}
	if kept, err := os.ReadFile(filepath.Join(themes, "gentleman-cute.json")); err != nil || string(kept) != `{"name":"mine"}` {
		t.Fatalf("modified theme file must be kept: %q, %v", kept, err)
	}
}
