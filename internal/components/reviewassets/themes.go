package reviewassets

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/mutationjournal"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

const (
	themesDirName     = "themes"
	embeddedThemesDir = "claude/themes/"
)

var claudeThemeFiles = []string{"leash-dark.json", "leash-light.json"}

// ThemeFileNames returns a fresh list of the theme files installed for agent.
func ThemeFileNames(agent model.AgentID) []string {
	if agent != model.AgentClaudeCode {
		return nil
	}
	return append([]string(nil), claudeThemeFiles...)
}

// ThemesDir returns the directory the theme files are installed into.
func ThemesDir(adapter agents.Adapter, home string) string {
	return filepath.Join(adapter.GlobalConfigDir(home), themesDirName)
}

// InstallThemes copies the embedded themes into the themes directory. There
// is no ownership record for themes: a file that differs from the embedded
// one is overwritten. The theme setting is never written.
func InstallThemes(home string, adapter agents.Adapter) (InstallResult, error) {
	names := ThemeFileNames(adapter.Agent())
	if len(names) == 0 {
		return InstallResult{}, nil
	}
	contents := make([]string, len(names))
	for i, name := range names {
		content, err := assets.Read(embeddedThemesDir + name)
		if err != nil {
			return InstallResult{}, fmt.Errorf("read theme %s: %w", name, err)
		}
		contents[i] = content
	}

	dir := ThemesDir(adapter, home)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return InstallResult{}, fmt.Errorf("create themes directory: %w", err)
	}
	journal := mutationjournal.New(dir)
	var result InstallResult
	for i, name := range names {
		path := filepath.Join(dir, name)
		// A path that cannot be examined ends the install without undoing
		// the themes already written by this call.
		if err := journal.Validate(path); err != nil {
			return InstallResult{}, err
		}
		if err := journal.Capture(path); err != nil {
			return InstallResult{}, fmt.Errorf("capture theme %s: %w", name, err)
		}
		current, exists, err := probeFile(path)
		if err != nil {
			return InstallResult{}, err
		}
		if exists && string(current) == contents[i] {
			continue
		}
		if _, err := journal.WriteWithMode(path, []byte(contents[i]), 0o644); err != nil {
			return InstallResult{}, restoreAfter(fmt.Errorf("write theme %s: %w", name, err), journal.Restore)
		}
		result.Changed = true
		result.Files = append(result.Files, path)
	}
	return result, nil
}
