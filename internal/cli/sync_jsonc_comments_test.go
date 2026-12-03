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

func TestRunSyncKeepsEveryCommentInClaudeSettingsAndIsIdempotent(t *testing.T) {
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
	comments := []string{"// Personal settings.", "/* chosen by hand */", "// zeta stays first"}
	settings := filepath.Join(home, ".claude", "settings.json")
	mustWriteFile(t, settings, []byte("{\n  // Personal settings.\n  \"zeta\": 1, // zeta stays first\n  \"model\": \"opus\", /* chosen by hand */\n  \"alpha\": true\n}\n"))

	args := []string{"--agents", "claude-code", "--include-permissions"}
	if _, err := RunSync(args); err != nil {
		t.Fatalf("first RunSync() error = %v", err)
	}
	first, err := os.ReadFile(settings)
	if err != nil {
		t.Fatal(err)
	}
	for _, comment := range comments {
		if !strings.Contains(string(first), comment) {
			t.Fatalf("sync dropped comment %q:\n%s", comment, first)
		}
	}
	if !strings.Contains(string(first), "bypassPermissions") {
		t.Fatalf("sync did not apply permissions:\n%s", first)
	}
	if strings.Index(string(first), `"zeta"`) > strings.Index(string(first), `"model"`) || strings.Index(string(first), `"model"`) > strings.Index(string(first), `"alpha"`) {
		t.Fatalf("sync re-sorted keys:\n%s", first)
	}

	if _, err := RunSync(args); err != nil {
		t.Fatalf("second RunSync() error = %v", err)
	}
	second, _ := os.ReadFile(settings)
	if string(second) != string(first) {
		t.Fatalf("second sync not byte-identical:\n%s\n---\n%s", first, second)
	}
}
