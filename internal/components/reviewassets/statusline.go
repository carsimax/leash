package reviewassets

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/mutationjournal"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// StatusLineFileName is the managed status line script lsh installs for Claude Code.
const StatusLineFileName = "lsh-statusline.sh"

// StatusLineCommand is the settings.json statusLine command that runs the script.
const StatusLineCommand = "bash ~/.claude/" + StatusLineFileName

// StatusLineSupported reports whether lsh manages a status line for the runtime.
func StatusLineSupported(agent model.AgentID) bool { return agent == model.AgentClaudeCode }

// StatusLineScriptPath is where the script is installed under home.
func StatusLineScriptPath(adapter agents.Adapter, home string) string {
	return filepath.Join(adapter.GlobalConfigDir(home), StatusLineFileName)
}

// InstallStatusLine writes the embedded script and points settings.json
// statusLine at it, replacing any previous value. Every other settings key,
// comment and the file mode are kept; only real changes are reported.
func InstallStatusLine(home string, adapter agents.Adapter) (InstallResult, error) {
	if !StatusLineSupported(adapter.Agent()) {
		return InstallResult{}, nil
	}
	content, err := assets.Read("claude/statusline/" + StatusLineFileName)
	if err != nil {
		return InstallResult{}, fmt.Errorf("read status line script: %w", err)
	}
	dir := adapter.GlobalConfigDir(home)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return InstallResult{}, fmt.Errorf("create config directory: %w", err)
	}
	journal := mutationjournal.New(dir)
	script := StatusLineScriptPath(adapter, home)
	settings := adapter.SettingsPath(home)
	result := InstallResult{}
	fail := func(err error) (InstallResult, error) { return InstallResult{}, joinRestore(err, journal) }

	for _, path := range []string{script, settings} {
		if err := journal.Validate(path); err != nil {
			return InstallResult{}, err
		}
		if err := journal.Capture(path); err != nil {
			return InstallResult{}, fmt.Errorf("capture %s: %w", path, err)
		}
	}
	data, exists, err := nativeFile(script)
	if err != nil {
		return InstallResult{}, err
	}
	if !exists || string(data) != content {
		if _, err := journal.WriteWithMode(script, []byte(content), 0o755); err != nil {
			return fail(fmt.Errorf("write status line script: %w", err))
		}
		result.Changed = true
		result.Files = append(result.Files, script)
	}

	base, _, err := nativeFile(settings)
	if err != nil {
		return fail(err)
	}
	if statusLineOwned(base) {
		return result, nil
	}
	overlay, err := json.Marshal(map[string]any{"statusLine": map[string]any{"__replace__": map[string]any{
		"type": "command", "command": StatusLineCommand,
	}}})
	if err != nil {
		return fail(err)
	}
	merged, err := filemerge.MergeJSONCObjects(base, overlay)
	if err != nil {
		return fail(fmt.Errorf("set statusLine in %s: %w", settings, err))
	}
	mode := filemerge.ExistingFileMode(settings, 0o644)
	if _, err := journal.WriteWithMode(settings, merged, mode); err != nil {
		return fail(fmt.Errorf("write settings: %w", err))
	}
	result.Changed = true
	result.Files = append(result.Files, settings)
	return result, nil
}

// statusLineOwned reports whether settings already carry the lsh statusLine.
func statusLineOwned(raw []byte) bool {
	root, err := filemerge.UnmarshalJSONObject(raw)
	if err != nil {
		return false
	}
	line, ok := root["statusLine"].(map[string]any)
	return ok && len(line) == 2 && line["type"] == "command" && line["command"] == StatusLineCommand
}

// RemoveStatusLineSetting drops the statusLine member only while it still
// runs the lsh script; a foreign statusLine is left untouched.
func RemoveStatusLineSetting(raw []byte) ([]byte, bool, error) {
	root, err := filemerge.UnmarshalJSONObject(raw)
	if err != nil {
		return raw, false, err
	}
	line, ok := root["statusLine"].(map[string]any)
	if !ok || line["command"] != StatusLineCommand {
		return raw, false, nil
	}
	names := make([]string, 0, len(line))
	for name := range line {
		names = append(names, name)
	}
	updated, kept, err := filemerge.RemoveJSONCMembers(raw, []string{"statusLine"}, names, true)
	if err != nil {
		return raw, false, err
	}
	if len(kept) > 0 {
		return raw, false, fmt.Errorf("refuse to remove statusLine members %v spelled with escapes or holding comments; remove the lsh status line yourself", kept)
	}
	return updated, true, nil
}
