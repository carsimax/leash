package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/backup"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

// compatClaudeCommandSkillCollisions lists Claude command names that also
// exist as a skill directory.
func compatClaudeCommandSkillCollisions(t *testing.T, home string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(home, ".claude", "commands"))
	if err != nil {
		t.Fatalf("ReadDir(~/.claude/commands): %v", err)
	}
	var collisions []string
	for _, entry := range entries {
		name := strings.TrimSuffix(entry.Name(), ".md")
		info, err := os.Stat(filepath.Join(home, ".claude", "skills", name))
		if err == nil && info.IsDir() {
			collisions = append(collisions, name)
		}
	}
	return collisions
}

func TestRunInstallRejectsRetiredSDDCommands(t *testing.T) {
	home := installTestHome(t)
	if _, err := RunInstall([]string{"--agents", "claude-code", "--components", "sdd"}, system.DetectionResult{}); err == nil {
		t.Fatal("install accepted a retired SDD component")
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", "commands", "gentle-sdd-init.md")); !os.IsNotExist(err) {
		t.Fatalf("retired SDD command exists after refused install: %v", err)
	}
}

func TestRunSyncPreservesUserEditedLegacyClaudeCommandWithoutReinstallingSDD(t *testing.T) {
	home := installTestHome(t)
	savedHomeDir := backup.UserHomeDirFn
	backup.UserHomeDirFn = func() (string, error) { return home, nil }
	t.Cleanup(func() { backup.UserHomeDirFn = savedHomeDir })

	err := state.Write(home, state.InstallState{
		InstalledAgents:     []string{string(model.AgentClaudeCode)},
		SelectionConfigured: true,
		Components:          []model.ComponentID{model.ComponentSDD},
		Persona:             "neutral",
	})
	if err != nil {
		t.Fatalf("write install state: %v", err)
	}

	const legacyContent = "# user-edited former SDD command\n"
	commands := filepath.Join(home, ".claude", "commands")
	legacy := filepath.Join(commands, "sdd-init.md")
	custom := filepath.Join(commands, "my-command.md")
	mustWriteFile(t, legacy, []byte(legacyContent))
	mustWriteFile(t, custom, []byte("keep"))

	result, err := RunSync([]string{"--agents", "claude-code"})
	if err != nil {
		t.Fatalf("sync: %v", err)
	}

	got, err := os.ReadFile(legacy)
	if err != nil {
		t.Fatalf("read legacy command after sync: %v", err)
	}
	if string(got) != legacyContent {
		t.Fatalf("legacy command = %q, want %q", got, legacyContent)
	}
	if containsPath(result.ChangedFiles, legacy) {
		t.Errorf("sync reported the user-edited legacy command as changed")
	}
	if _, err := os.Stat(filepath.Join(commands, "gentle-sdd-init.md")); !os.IsNotExist(err) {
		t.Errorf("sync reinstalled a retired SDD command: %v", err)
	}
	if _, err := os.Stat(custom); err != nil {
		t.Errorf("sync removed the user's custom command: %v", err)
	}
	if collisions := compatClaudeCommandSkillCollisions(t, home); len(collisions) != 0 {
		t.Fatalf("Claude commands collide with skills: %v", collisions)
	}
}
