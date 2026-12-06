package engram

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

const (
	engramServerName      = "engram"
	engramPluginKey       = "engram@engram"
	protocolSectionID     = "engram-protocol"
	homebrewCellarSegment = "/Cellar/engram/"
)

// engramServerArgs are the arguments every written server entry carries.
var engramServerArgs = []string{"mcp", "--tools=agent"}

// stableEngramPaths are the Homebrew links that survive an upgrade.
var stableEngramPaths = []string{"/opt/homebrew/bin/engram", "/usr/local/bin/engram"}

// InjectionResult reports whether an injection changed anything and which
// files it covered.
type InjectionResult struct {
	Changed bool
	Files   []string
}

// InjectOptions parameterizes an injection.
type InjectOptions struct {
	// Version is the installed Engram version line; it selects the slim or
	// the full protocol.
	Version string
}

// EngramLookPath finds the engram binary when the server command is chosen.
var EngramLookPath = exec.LookPath

// Seams of the injector.
var (
	// osReadFile is how the injector reads configuration and prompt files.
	osReadFile = os.ReadFile

	// engramCommandResolves reports whether a command name or path can be
	// started.
	engramCommandResolves = func(cmd string) bool {
		_, err := exec.LookPath(cmd)
		return err == nil
	}
)

// SetLookPathForTest makes EngramLookPath answer result, or fail with errMsg
// when that is not empty, for the duration of the test.
func SetLookPathForTest(t interface {
	Helper()
	Cleanup(func())
}, result string, errMsg string) {
	t.Helper()
	previous := EngramLookPath
	EngramLookPath = func(string) (string, error) {
		if errMsg != "" {
			return "", errors.New(errMsg)
		}
		return result, nil
	}
	t.Cleanup(func() { EngramLookPath = previous })
}

// Inject is InjectWithOptions without options.
func Inject(homeDir string, adapter agents.Adapter) (InjectionResult, error) {
	return InjectWithOptions(homeDir, adapter, InjectOptions{})
}

// InjectWithOptions registers the engram MCP server and delivers the memory
// protocol at user scope. Nothing already written is undone when a later
// step fails.
func InjectWithOptions(homeDir string, adapter agents.Adapter, opts InjectOptions) (InjectionResult, error) {
	if !adapter.SupportsMCP() {
		return InjectionResult{}, nil
	}
	if adapter.Agent() == model.AgentClaudeCode {
		return injectClaudeUserScope(homeDir, adapter, opts)
	}
	return injectServerFileAndPrompt(homeDir, adapter, opts)
}

// InjectWorkspaceWithOptions registers the server and delivers the protocol
// inside a workspace directory.
func InjectWorkspaceWithOptions(workspaceDir string, adapter agents.Adapter, opts InjectOptions) (InjectionResult, error) {
	if !adapter.SupportsMCP() {
		return InjectionResult{}, nil
	}
	return injectServerFileAndPrompt(workspaceDir, adapter, opts)
}

// --- Claude Code, user scope ---

func injectClaudeUserScope(homeDir string, adapter agents.Adapter, opts InjectOptions) (InjectionResult, error) {
	var result InjectionResult
	// The plugin already provides the server; a second registration would
	// expose every tool twice.
	if !claudeEngramPluginEnabled(homeDir) {
		changed, path, err := registerClaudeServer(homeDir)
		if err != nil {
			return InjectionResult{}, err
		}
		result.Changed = changed
		result.Files = append(result.Files, path)
	}
	if !adapter.SupportsSystemPrompt() {
		return result, nil
	}

	changed, files, err := deliverClaudeEngramRule(homeDir, protocolFor(adapter.Agent(), opts))
	if err != nil {
		return InjectionResult{}, err
	}
	result.Changed = result.Changed || changed
	result.Files = append(result.Files, files...)

	// The protocol used to live in CLAUDE.md as a marker block.
	changed, path, err := claude.RemovePromptSections(homeDir, protocolSectionID)
	if err != nil {
		return InjectionResult{}, err
	}
	if changed {
		result.Changed = true
		result.Files = append(result.Files, path)
	}
	return result, nil
}

func registerClaudeServer(homeDir string) (bool, string, error) {
	overlay, err := json.Marshal(map[string]any{
		"mcpServers": map[string]any{
			engramServerName: map[string]any{
				"command": claudeRegistryCommand(homeDir),
				"args":    engramServerArgs,
			},
		},
	})
	if err != nil {
		return false, "", err
	}
	written, path, err := claude.MergeUserConfig(homeDir, overlay)
	return written.Changed, path, err
}

// claudeRegistryCommand keeps the command already registered, whatever it
// is, except a versioned Homebrew path.
func claudeRegistryCommand(homeDir string) string {
	if data, err := osReadFile(claude.UserConfigPath(homeDir)); err == nil {
		if document, err := filemerge.UnmarshalJSONObject(data); err == nil {
			servers, _ := document["mcpServers"].(map[string]any)
			server, _ := servers[engramServerName].(map[string]any)
			if command := recordedCommand(server); command != "" && !isVersionedHomebrewPath(command) {
				return command
			}
		}
	}
	return preferredStableEngramCommand()
}

// recordedCommand returns a server entry's command: a string, or the first
// element of a string array.
func recordedCommand(server map[string]any) string {
	switch command := server["command"].(type) {
	case string:
		return command
	case []any:
		if len(command) > 0 {
			first, _ := command[0].(string)
			return first
		}
	}
	return ""
}

// isVersionedHomebrewPath recognizes a path into the Homebrew Cellar, which
// stops existing when the formula is upgraded.
func isVersionedHomebrewPath(command string) bool {
	return strings.Contains(command, homebrewCellarSegment) && filepath.Base(command) == engramBinaryName
}

// preferredStableEngramCommand chooses the command for a new server entry:
// the caller's binary, a stable Homebrew link, or the bare name.
func preferredStableEngramCommand() string {
	if binary, ok := CallerBinary(); ok {
		return binary
	}
	if found, err := EngramLookPath(engramBinaryName); err == nil {
		for _, stable := range stableEngramPaths {
			if found == stable {
				return found
			}
		}
	}
	return engramBinaryName
}

// deliverClaudeEngramRule writes the protocol as the Engram rule file when
// Engram is configured for Claude Code, and removes the rule otherwise. It
// returns the rule path whenever the rule exists or was removed.
func deliverClaudeEngramRule(homeDir, protocol string) (bool, []string, error) {
	if !ClaudeEngramConfigured(homeDir) {
		removed, err := claude.RemoveRule(homeDir, claude.RuleEngram)
		if err != nil || !removed {
			return false, nil, err
		}
		return true, []string{claude.RulePath(homeDir, claude.RuleEngram)}, nil
	}
	written, path, err := claude.WriteRule(homeDir, claude.RuleEngram, protocol)
	if err != nil {
		return false, nil, err
	}
	return written.Changed, []string{path}, nil
}

// ClaudeEngramConfigured reports whether Claude Code has Engram: the plugin
// is enabled or the user config registers the server. Both files must be
// strict JSON.
func ClaudeEngramConfigured(homeDir string) bool {
	if claudeEngramPluginEnabled(homeDir) {
		return true
	}
	var config struct {
		MCPServers map[string]json.RawMessage `json:"mcpServers"`
	}
	if !readStrictJSON(claude.UserConfigPath(homeDir), &config) {
		return false
	}
	_, registered := config.MCPServers[engramServerName]
	return registered
}

func claudeEngramPluginEnabled(homeDir string) bool {
	var settings struct {
		EnabledPlugins map[string]any `json:"enabledPlugins"`
	}
	if !readStrictJSON(filepath.Join(claude.ConfigPath(homeDir), "settings.json"), &settings) {
		return false
	}
	return settings.EnabledPlugins[engramPluginKey] == true
}

func readStrictJSON(path string, into any) bool {
	data, err := osReadFile(path)
	return err == nil && json.Unmarshal(data, into) == nil
}

// --- server file and prompt block ---

// injectServerFileAndPrompt writes the server as its own file and the
// protocol as a marker block in the prompt file, both under dir.
func injectServerFileAndPrompt(dir string, adapter agents.Adapter, opts InjectOptions) (InjectionResult, error) {
	var result InjectionResult
	serverPath := adapter.MCPConfigPath(dir, engramServerName)
	changed, err := writeServerFile(serverPath)
	if err != nil {
		return InjectionResult{}, err
	}
	result.Changed = changed
	result.Files = append(result.Files, serverPath)
	if !adapter.SupportsSystemPrompt() {
		return result, nil
	}

	promptPath := adapter.SystemPromptFile(dir)
	changed, err = writeProtocolBlock(promptPath, protocolFor(adapter.Agent(), opts))
	if err != nil {
		return InjectionResult{}, err
	}
	result.Changed = result.Changed || changed
	result.Files = append(result.Files, promptPath)
	return result, nil
}

// writeServerFile writes the server entry with only command and args. An
// Engram command already in the file is kept.
func writeServerFile(path string) (bool, error) {
	content, err := json.MarshalIndent(map[string]any{
		"command": serverFileCommand(path),
		"args":    engramServerArgs,
	}, "", "  ")
	if err != nil {
		return false, err
	}
	written, err := filemerge.WriteFileAtomic(path, append(content, '\n'), 0o644)
	return written.Changed, err
}

func serverFileCommand(path string) string {
	if data, err := osReadFile(path); err == nil {
		if server, err := filemerge.UnmarshalJSONObject(data); err == nil {
			command := recordedCommand(server)
			if filepath.Base(command) == engramBinaryName && !isVersionedHomebrewPath(command) {
				return command
			}
		}
	}
	return preferredStableEngramCommand()
}

func writeProtocolBlock(path, protocol string) (bool, error) {
	existing, err := osReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, fmt.Errorf("read file %q: %w", path, err)
	}
	text := filemerge.InjectMarkdownSection(string(existing), protocolSectionID, protocol)
	written, err := filemerge.WriteFileAtomic(path, []byte(text), 0o644)
	return written.Changed, err
}
