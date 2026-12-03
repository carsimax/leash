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

// A workspace sync must not install the permission mode: defaultMode is a
// global setting, so the workspace settings file gets none and the home
// settings file stays byte-identical.
func TestRunSyncWorkspaceScopeLeavesDefaultModeAlone(t *testing.T) {
	home := installTestHome(t)
	workspace := t.TempDir()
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
	homeSettings := filepath.Join(home, ".claude", "settings.json")
	mustWriteFile(t, homeSettings, []byte(`{"permissions":{"defaultMode":"bypassPermissions"}}`+"\n"))
	before, err := os.ReadFile(homeSettings)
	if err != nil {
		t.Fatal(err)
	}

	t.Chdir(workspace)
	if _, err := RunSync([]string{"--agents", "claude-code", "--scope", "workspace", "--include-permissions"}); err != nil {
		t.Fatalf("RunSync() error = %v", err)
	}

	after, err := os.ReadFile(homeSettings)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatalf("home settings changed by workspace sync:\n%s\n---\n%s", before, after)
	}
	ws, err := os.ReadFile(filepath.Join(workspace, ".claude", "settings.json"))
	if err != nil {
		if !os.IsNotExist(err) {
			t.Fatal(err)
		}
		return
	}
	if strings.Contains(string(ws), "defaultMode") {
		t.Fatalf("workspace settings gained defaultMode:\n%s", ws)
	}
}
