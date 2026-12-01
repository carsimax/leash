package communitytool

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
)

// Regression coverage: the CodeGraph injectors discovered
// agents purely from the filesystem, so Cursor merely existing on the
// machine was enough to have their prompt files rewritten on every sync.

// selectOnlyClaudeWithCursorPresent builds the reported environment:
// two agents installed on disk, only Claude Code selected in Gentle AI.
func selectOnlyClaudeWithCursorPresent(t *testing.T) (home, claudeDir, cursorPrompt string) {
	t.Helper()
	home = t.TempDir()

	claudeDir = filepath.Join(home, ".claude")
	cursorPrompt = filepath.Join(home, ".cursor", "rules", "gentle-ai.mdc")

	mustWrite(t, filepath.Join(claudeDir, "settings.json"), "{}\n")
	mustWrite(t, cursorPrompt, "user cursor rules\n")
	if err := state.Write(home, state.InstallState{
		InstalledAgents: []string{string(model.AgentClaudeCode)},
	}); err != nil {
		t.Fatalf("state.Write: %v", err)
	}
	return home, claudeDir, cursorPrompt
}

func TestInjectCodeGraphGuidanceSkipsUnselectedAgents(t *testing.T) {
	home, claudeDir, cursorPrompt := selectOnlyClaudeWithCursorPresent(t)

	result, err := InjectCodeGraphGuidance(home)
	if err != nil {
		t.Fatalf("InjectCodeGraphGuidance() error = %v", err)
	}
	for _, path := range result.Files {
		if !strings.HasPrefix(path, claudeDir+string(filepath.Separator)) {
			t.Errorf("InjectCodeGraphGuidance() touched unselected agent file %q", path)
		}
	}

	for _, path := range []string{cursorPrompt} {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("ReadFile(%q): %v", path, err)
		}
		if strings.Contains(string(content), "## CodeGraph") {
			t.Errorf("guidance was injected into unselected agent %q:\n%s", path, content)
		}
	}
}

// TestCodeGraphPathSetsSplitWriteScopeFromBackupScope pins the asymmetry: we
// WRITE only to selected agents but BACK UP every detected one, because the
// third-party installer can reach files we never meant to write and rollback
// must still restore them.
func TestCodeGraphPathSetsSplitWriteScopeFromBackupScope(t *testing.T) {
	home, _, cursorPrompt := selectOnlyClaudeWithCursorPresent(t)

	for _, unwanted := range []string{cursorPrompt} {
		if slices.Contains(CodeGraphGuidancePaths(home), unwanted) {
			t.Errorf("CodeGraphGuidancePaths() must not write unselected %q", unwanted)
		}
	}

	managed := CodeGraphManagedPaths(home)
	for _, wanted := range []string{cursorPrompt} {
		if !slices.Contains(managed, wanted) {
			t.Errorf("CodeGraphManagedPaths() = %v, must still back up detected %q", managed, wanted)
		}
	}
}
