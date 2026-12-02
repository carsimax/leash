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

// themeManifest lists the Claude Code custom themes lsh installs. The
// "theme" key of settings.json is never written: the user selects a theme.
var themeManifest = map[model.AgentID][]string{
	model.AgentClaudeCode: {"leash-dark.json", "leash-light.json"},
}

// ThemeFileNames lists the theme files the installer may write for a runtime.
func ThemeFileNames(agent model.AgentID) []string {
	return append([]string(nil), themeManifest[agent]...)
}

// ThemesDir is the custom themes directory for a runtime under home.
func ThemesDir(adapter agents.Adapter, home string) string {
	return filepath.Join(adapter.GlobalConfigDir(home), "themes")
}

// InstallThemes writes the embedded theme files and reports only real changes.
func InstallThemes(home string, adapter agents.Adapter) (InstallResult, error) {
	names := themeManifest[adapter.Agent()]
	if len(names) == 0 {
		return InstallResult{}, nil
	}
	dir := ThemesDir(adapter, home)
	desired := make(map[string]string, len(names))
	for _, name := range names {
		content, err := assets.Read("claude/themes/" + name)
		if err != nil {
			return InstallResult{}, fmt.Errorf("read theme %s: %w", name, err)
		}
		desired[name] = content
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return InstallResult{}, fmt.Errorf("create themes directory: %w", err)
	}
	journal := mutationjournal.New(dir)
	result := InstallResult{}
	for _, name := range names {
		path := filepath.Join(dir, name)
		if err := journal.Validate(path); err != nil {
			return InstallResult{}, err
		}
		if err := journal.Capture(path); err != nil {
			return InstallResult{}, fmt.Errorf("capture theme %s: %w", name, err)
		}
		data, exists, err := nativeFile(path)
		if err != nil {
			return InstallResult{}, err
		}
		if exists && string(data) == desired[name] {
			continue
		}
		if _, err := journal.WriteWithMode(path, []byte(desired[name]), 0o644); err != nil {
			return InstallResult{}, joinRestore(fmt.Errorf("write theme %s: %w", name, err), journal)
		}
		result.Changed = true
		result.Files = append(result.Files, path)
	}
	return result, nil
}

func joinRestore(err error, journal *mutationjournal.Journal) error {
	if rerr := journal.Restore(); rerr != nil {
		return fmt.Errorf("%w (restore failed: %v)", err, rerr)
	}
	return err
}
