package reviewassets

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/mutationjournal"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

const (
	// StatusLineFileName is the script's name inside the config directory.
	StatusLineFileName = "lsh-statusline.sh"
	// StatusLineCommand is the statusLine command that marks the setting as
	// installed by lsh.
	StatusLineCommand = "bash ~/.claude/lsh-statusline.sh"

	statusLineAsset      = "claude/statusline/lsh-statusline.sh"
	statusLineKey        = "statusLine"
	statusLineTypeKey    = "type"
	statusLineCommandKey = "command"
	statusLineType       = "command"
)

// StatusLineSupported reports whether agent has a status line to install.
func StatusLineSupported(agent model.AgentID) bool {
	return agent == model.AgentClaudeCode
}

// StatusLineScriptPath returns where the status line script is installed.
func StatusLineScriptPath(adapter agents.Adapter, home string) string {
	return filepath.Join(adapter.GlobalConfigDir(home), StatusLineFileName)
}

// InstallStatusLine writes the status line script and points the statusLine
// setting at it, replacing whatever value the setting had. Either both
// changes land or neither does.
func InstallStatusLine(home string, adapter agents.Adapter) (InstallResult, error) {
	if !StatusLineSupported(adapter.Agent()) {
		return InstallResult{}, nil
	}
	script, err := assets.Read(statusLineAsset)
	if err != nil {
		return InstallResult{}, fmt.Errorf("read status line script: %w", err)
	}
	configDir := adapter.GlobalConfigDir(home)
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		return InstallResult{}, fmt.Errorf("create config directory: %w", err)
	}

	scriptPath := StatusLineScriptPath(adapter, home)
	settingsPath := adapter.SettingsPath(home)
	journal := mutationjournal.New(configDir)
	for _, path := range []string{scriptPath, settingsPath} {
		if err := journal.Validate(path); err != nil {
			return InstallResult{}, err
		}
		if err := journal.Capture(path); err != nil {
			return InstallResult{}, fmt.Errorf("capture %s: %w", path, err)
		}
	}

	result, err := applyStatusLine(journal, scriptPath, script, settingsPath)
	if err != nil {
		return InstallResult{}, restoreAfter(err, journal.Restore)
	}
	return result, nil
}

func applyStatusLine(journal *mutationjournal.Journal, scriptPath, script, settingsPath string) (InstallResult, error) {
	var result InstallResult
	changed, err := writeStatusLineScript(journal, scriptPath, script)
	if err != nil {
		return result, err
	}
	if changed {
		result.Files = append(result.Files, scriptPath)
	}
	changed, err = pointSettingsAtStatusLine(journal, settingsPath)
	if err != nil {
		return result, err
	}
	if changed {
		result.Files = append(result.Files, settingsPath)
	}
	result.Changed = len(result.Files) > 0
	return result, nil
}

func writeStatusLineScript(journal *mutationjournal.Journal, path, script string) (bool, error) {
	current, exists, err := probeFile(path)
	if err != nil {
		return false, err
	}
	if exists && string(current) == script {
		return false, nil
	}
	if _, err := journal.WriteWithMode(path, []byte(script), 0o755); err != nil {
		return false, fmt.Errorf("write status line script: %w", err)
	}
	return true, nil
}

// pointSettingsAtStatusLine sets statusLine to the lsh object unless the
// document already holds exactly that. Other members and comments are kept.
func pointSettingsAtStatusLine(journal *mutationjournal.Journal, path string) (bool, error) {
	current, _, err := probeFile(path)
	if err != nil {
		return false, err
	}
	// A document that does not parse is left to the merge below to refuse.
	if document, err := filemerge.UnmarshalJSONObject(current); err == nil && holdsInstalledStatusLine(document) {
		return false, nil
	}
	overlay, err := json.Marshal(map[string]any{
		statusLineKey: map[string]any{
			"__replace__": map[string]any{statusLineTypeKey: statusLineType, statusLineCommandKey: StatusLineCommand},
		},
	})
	if err != nil {
		return false, fmt.Errorf("set statusLine in %s: %w", path, err)
	}
	merged, err := filemerge.MergeJSONCObjects(current, overlay)
	if err != nil {
		return false, fmt.Errorf("set statusLine in %s: %w", path, err)
	}
	if _, err := journal.WriteWithMode(path, merged, filemerge.ExistingFileMode(path, 0o644)); err != nil {
		return false, fmt.Errorf("write settings: %w", err)
	}
	return true, nil
}

// holdsInstalledStatusLine reports whether statusLine is exactly the object
// InstallStatusLine writes. Extra members make it someone else's.
func holdsInstalledStatusLine(document map[string]any) bool {
	statusLine, ok := document[statusLineKey].(map[string]any)
	return ok && len(statusLine) == 2 &&
		statusLine[statusLineTypeKey] == statusLineType &&
		statusLine[statusLineCommandKey] == StatusLineCommand
}

// RemoveStatusLineSetting returns the settings document without its
// statusLine member when that member runs the lsh command, whatever else the
// member holds. Any other document is returned as it came.
func RemoveStatusLineSetting(raw []byte) ([]byte, bool, error) {
	document, err := filemerge.UnmarshalJSONObject(raw)
	if err != nil {
		return raw, false, err
	}
	statusLine, ok := document[statusLineKey].(map[string]any)
	if !ok || statusLine[statusLineCommandKey] != StatusLineCommand {
		return raw, false, nil
	}
	edited, kept, err := filemerge.RemoveJSONCMembers(raw, []string{statusLineKey}, statusLineMemberNames(statusLine), true)
	if err != nil {
		return raw, false, err
	}
	if len(kept) > 0 {
		return raw, false, fmt.Errorf("refuse to remove statusLine members %v spelled with escapes or holding comments; remove the lsh status line yourself", kept)
	}
	return edited, true, nil
}

// statusLineMemberNames lists the members of a statusLine object in a stable
// order: type and command first, as lsh writes them, then the rest sorted.
func statusLineMemberNames(statusLine map[string]any) []string {
	var names, others []string
	for _, known := range []string{statusLineTypeKey, statusLineCommandKey} {
		if _, ok := statusLine[known]; ok {
			names = append(names, known)
		}
	}
	for name := range statusLine {
		if name != statusLineTypeKey && name != statusLineCommandKey {
			others = append(others, name)
		}
	}
	sort.Strings(others)
	return append(names, others...)
}
